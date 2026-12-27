// reward: gs experience tables and monster drops from the gs image (see reward.h).
#include "reward.h"
#include "gsimage.h"
#include <algorithm>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <map>
#include <strings.h>

namespace {

struct DropInfo {  // itemdataman::drop_item_info
  int tid, count, addonProc;
};
struct ItemDataHead {  // ItemData (packed)
  int tid;
  unsigned long total, mall, pile;
  int proc;
} __attribute__((packed));
static_assert(sizeof(ItemDataHead) == 32, "ItemData head");

const int kDropMax = 64;  // DropMananger: drop_item_info[64], money[64]

long (*LvlupExp)(unsigned char);
long (*LvlupSkillExp)(unsigned char);
unsigned char (*MaxOpenLevel)();
float (*ExpPunishment)(int);
float (*TaskExpFactor)(int);
float (*BindAdjust)(int);
float (*DropPunishment)(int);
float (*TeamExpAdjust)(int);
void* (*ItemManInstance)();
void* (*ItemBodyOf)(void*, int);
int (*GenFromTable)(void*, unsigned, float, DropInfo*, unsigned long, unsigned char, float, float, int, bool, float);
int (*GenFromMonster)(void*, int, float, DropInfo*, unsigned long, unsigned char, float, float, int, bool, float);
int (*GenFromConfig)(void*, unsigned, float, int, DropInfo*, unsigned long, unsigned char, float, float, int, bool, float);
bool (*GenMoney)(void*, unsigned, long*, unsigned long, unsigned long&, float, int, int);
void* (*GenerateItem)(void*, int, int*, void*, unsigned long);
void (*FreeItem)(void*);
const void* (*DataPtr)(void*, unsigned, int, int&);
int (*PickUpDelay)(int);
const int* g_cfg = nullptr;  // g_config (world_config)

bool g_ok = false, g_tried = false;

bool resolve() {
#define R(v, n) if (!(*(void**)&v = gsimage_sym(n))) { fprintf(stderr, "skillhost reward: gs symbol %s missing\n", n); return false; }
  R(LvlupExp, "_ZN14PlayerTemplate11GetLvlupExpEh");
  R(LvlupSkillExp, "_ZN14PlayerTemplate16GetLvlupSkillExpEh");
  R(MaxOpenLevel, "_ZN14PlayerTemplate15GetMaxOpenLevelEv");
  R(ExpPunishment, "_ZN14PlayerTemplate16GetExpPunishmentEi");
  R(TaskExpFactor, "_ZN14PlayerTemplate16GetTaskExpFactorEi");
  R(BindAdjust, "_Z18GetBindAdjustRatioi");
  R(DropPunishment, "_ZN14PlayerTemplate17GetDropPunishmentEi");
  R(TeamExpAdjust, "_ZN14PlayerTemplate16GetTeamExpAdjustEi");
  R(ItemManInstance, "_ZN11ItemManager11GetInstanceEv");
  R(ItemBodyOf, "_ZN11ItemManager11GetItemBodyEi");
  R(GenFromTable, "_ZN11itemdataman20GenItemFromDroptableEjfPNS_14drop_item_infoEmhffibf");
  R(GenFromMonster, "_ZN11itemdataman26generate_item_from_monsterEifPNS_14drop_item_infoEmhffibf");
  R(GenFromConfig, "_ZN11itemdataman17GenItemFromConfigEjfiPNS_14drop_item_infoEmhffibf");
  R(GenMoney, "_ZN11itemdataman27generate_money_from_monsterEjPlmRmfii");
  R(GenerateItem, "_ZN11ItemManager12GenerateItemER11itemdatamaniPiP12gen_item_argm");
  R(FreeItem, "_Z8FreeItemP8ItemData");
  R(PickUpDelay, "_Z17GetPickUpDelaySeci");
  R(DataPtr, "_ZN11itemdataman12get_data_ptrEj8ID_SPACER9DATA_TYPE");
  R(g_cfg, "g_config");
#undef R
  return true;
}

// DropMananger::CreateItemMatterList -> CreateItemMatter -> ItemMatterImpl::InitData
// (no bind) and EndInit (pick-up delay) for each generated entry.
void makeItems(const DropInfo* l, int n, Drop& out) {
  void* dm = items_dataman();
  for (int i = 0; i < n && i < kDropMax; i++) {
    if (l[i].tid <= 0) continue;
    int quality = 0;
    void* d = GenerateItem(dm, l[i].tid, &quality, nullptr, 0);
    if (!d) continue;
    ItemDataHead* h = (ItemDataHead*)d;
    unsigned long count = l[i].count > 0 ? (unsigned long)l[i].count : 1;
    h->total = h->pile < count ? h->pile : count;
    h->mall = 0;
    h->proc |= l[i].addonProc;
    DropItem it;
    it.quality = quality;
    it.delay = (unsigned char)PickUpDelay(quality);  // _pickup_delay_sec is a char
    if (it.delay == 0) it.delay = 1;
    it.item = items_from_data(d, 0);
    FreeItem(d);
    if (it.item.tid) out.items.push_back(it);
  }
}

// ItemBody::GetProfLimit(int& mask) (vtable slot 0x80): false = any profession.
bool profLimit(int tid, int& mask) {
  void* body = ItemBodyOf(ItemManInstance(), tid);
  if (!body) return false;
  auto fn = *(bool (**)(void*, int&))(*(char**)body + 0x80);
  return fn(body, mask);
}

struct WorldConf { int type = 0; int share = 0; WorldPK pk; };
std::map<int, WorldConf> g_worldConf;  // gs.conf [World_*] by tid

}  // namespace

bool reward_ready() {
  if (!g_tried) {
    g_tried = true;
    g_ok = items_pt_loaded() && resolve();
    if (!g_ok) fprintf(stderr, "skillhost reward: no gs level tables, kills give no experience and no drop\n");
  }
  return g_ok;
}

int64_t rw_lvlup_exp(int level) { return LvlupExp((unsigned char)level); }
int64_t rw_lvlup_skill_exp(int level) { return LvlupSkillExp((unsigned char)level); }
int rw_max_open_level() { return MaxOpenLevel(); }
int rw_level_limit() { return g_cfg[0x40 / 4]; }
float rw_exp_punishment(int levelDiff) { return ExpPunishment(levelDiff); }
float rw_task_exp_factor(int level) { return TaskExpFactor(level); }
float rw_team_exp_adjust(int n) { return TeamExpAdjust(n); }

// gs.conf [World_*]: tid, type, team_share_distance (WorldTemplate::InitWorldLimit)
void rw_load_worlds(const std::string& file) {
  FILE* f = fopen(file.c_str(), "r");
  if (!f) return;
  char line[1024];
  bool in = false;
  int tid = 0, tid2 = 0;  // tid2: the section is for the worlds tid..tid2
  WorldConf c;
  auto flush = [&]() {
    if (c.type == 5 || c.type == 12 || c.type == 13) c.pk.pk = 2;
    if (in && tid > 0)
      for (int t = tid; t == tid || t <= tid2; t++) g_worldConf[t] = c;
    tid = tid2 = 0;
    c = WorldConf();
  };
  while (fgets(line, sizeof line, f)) {
    std::string l = line;
    while (!l.empty() && (l.back() == '\n' || l.back() == '\r' || l.back() == ' ' || l.back() == '\t')) l.pop_back();
    size_t a = l.find_first_not_of(" \t");
    if (a == std::string::npos) continue;
    l = l.substr(a);
    if (l[0] == '[') {
      flush();
      in = l.size() > 7 && strncasecmp(l.c_str(), "[world_", 7) == 0;
      continue;
    }
    if (!in || l[0] == '#' || l[0] == ';') continue;
    size_t eq = l.find('=');
    if (eq == std::string::npos) continue;
    std::string k = l.substr(0, eq), v = l.substr(eq + 1);
    while (!k.empty() && (k.back() == ' ' || k.back() == '\t')) k.pop_back();
    size_t b = v.find_first_not_of(" \t");
    v = b == std::string::npos ? "" : v.substr(b);
    if (k == "tid") tid = atoi(v.c_str());
    else if (k == "tid2") tid2 = atoi(v.c_str());
    else if (k == "type") c.type = atoi(v.c_str());
    else if (k == "team_share_distance") c.share = atoi(v.c_str());
    else if (k == "force_attack") c.pk.force = atoi(v.c_str());
    else if (k == "is_arena") c.pk.arena = atoi(v.c_str()) != 0;
    else if (k == "limit") {
      for (size_t i = 0; i < v.size();) {
        size_t e = v.find(';', i);
        std::string t = v.substr(i, e == std::string::npos ? e : e - i);
        if (t == "pk-punish") c.pk.pk = 0;
        else if (t == "no-pk-punish") c.pk.pk = 2;
        else if (t == "pk-forbidden") c.pk.pk = 1;
        if (e == std::string::npos) break;
        i = e + 1;
      }
    }
  }
  flush();
  fclose(f);
}

float rw_team_share_distance(int worldTid) {
  auto it = g_worldConf.find(worldTid);
  int d = it == g_worldConf.end() ? 0 : it->second.share;
  return d ? (float)d : 60.f;  // InitWorldLimit: 0 -> 60
}

WorldPK rw_world_pk(int worldTid) {
  auto it = g_worldConf.find(worldTid);
  return it == g_worldConf.end() ? WorldPK() : it->second.pk;
}

bool rw_unique_world(int worldTid) {  // World::IsUniqueWorld: type 1
  auto it = g_worldConf.find(worldTid);
  return it != g_worldConf.end() && it->second.type == 1;
}

void rw_drop(int monsterTid, int ownerLevel, int ownerProf, int difficulty, bool teamInst, float bonus, Drop& out) {
  if (!reward_ready()) return;
  void* dm = items_dataman();
  // GenerateRewardForPlayer: drop punishment is set to 1.0; fatigue drop ratio 1.0
  // (RandUniform() <= 1.0 always); difficulty 0 outside instances, teamInst: a type 1
  // instance; no map owner.
  float bind = BindAdjust(0);  // task activity 0
  DropInfo l[kDropMax];
  memset(l, 0, sizeof l);
  int n = GenFromMonster(dm, monsterTid, bind, l, kDropMax, (unsigned char)ownerProf, bonus, 1.f, difficulty, teamInst, 1.f);
  if (n > 0) makeItems(l, n, out);
  memset(l, 0, sizeof l);  // ItemMatterFromConfig
  n = GenFromConfig(dm, (unsigned)monsterTid, bind, ownerLevel, l, kDropMax, (unsigned char)ownerProf, bonus, 1.f, difficulty, teamInst, 1.f);
  if (n > 0) makeItems(l, n, out);
  // PlayerMoneyMatter (fatigue money ratio 1.0)
  long money[kDropMax];
  unsigned long m = 0;
  if (GenMoney(dm, (unsigned)monsterTid, money, kDropMax, m, 1.f, difficulty, 1))
    for (unsigned long i = 0; i < m && i < (unsigned long)kDropMax; i++)
      if (money[i] > 0) out.money.push_back(money[i]);
  out.moneyDelay = (unsigned char)g_cfg[0x4c / 4];  // MoneyMatterImpl _pickup_delay_sec
  if (out.moneyDelay == 0) out.moneyDelay = 1;
}

void rw_table_drop(const std::vector<unsigned>& tables, int ownerProf, int difficulty, Drop& out,
                   std::vector<std::pair<int, int>>& got) {
  if (tables.empty() || !reward_ready()) return;
  DropInfo l[kDropMax];
  memset(l, 0, sizeof l);
  int n = 0;
  for (unsigned t : tables) {
    if (n >= kDropMax) break;
    int k = GenFromTable(items_dataman(), t, BindAdjust(0), l + n, (unsigned long)(kDropMax - n), (unsigned char)ownerProf,
                         0.f, 1.f, difficulty, false, 1.f);
    if (k > 0) n += k;
  }
  if (n <= 0) return;
  makeItems(l, n, out);
  for (int i = 0; i < n && i < kDropMax; i++)
    if (l[i].tid > 0 && l[i].count > 0) got.push_back({l[i].tid, (int)l[i].count});
}

// MineMatterImpl::PlayerGatherMine: GenItemFromDroptable(table, 0, list, 32 -
// n, 0, 0, 1, 0, false, 1) for each drop table, at most 32 entries.
// extra: bound items on top (HomeWorldManager::GetGiftbag).
void rw_mine_drop(const unsigned* tables, int n, const std::vector<std::pair<int, int>>& extra, Drop& out) {
  if (!reward_ready()) return;
  DropInfo l[32];
  memset(l, 0, sizeof l);
  int got = 0;
  for (auto& it : extra) {
    if (it.first <= 0 || it.second <= 0 || got >= 32) continue;
    l[got].tid = it.first;
    l[got].count = it.second;
    l[got++].addonProc = 0x10;
  }
  for (int i = 0; i < n && got < 32; i++) {
    if (!tables[i]) continue;
    int k = GenFromTable(items_dataman(), tables[i], 0.f, l + got, (unsigned long)(32 - got), 0, 0.f, 1.f, 0, false, 1.f);
    if (k > 0) got += k;
  }
  if (got > 0) makeItems(l, got, out);
}

bool rw_gen_item(int tid, int count, bool bind, int expire, ItemRec& out) {
  if (!reward_ready() || tid <= 0) return false;
  int quality = 0;
  void* d = GenerateItem(items_dataman(), tid, &quality, nullptr, 0);
  if (!d) return false;
  ItemDataHead* h = (ItemDataHead*)d;
  unsigned long n = count > 0 ? (unsigned long)count : 1;
  h->total = h->pile < n ? h->pile : n;
  h->mall = 0;
  if (bind) h->proc |= 0x10;  // bound (as gs PlayerImpl::DeliverItem binds task items)
  out = items_from_data(d, 0);
  FreeItem(d);
  if (expire > 0) out.expire = expire;
  return out.tid != 0;
}

// PlayerImpl::DeliverMail(int): the items of a SYSTEM_MAIL_CONFIG (5 x {tid,
// count} at 0x14), bound, at most a pile each. false: no such mail.
bool rw_mail_items(unsigned mail, std::vector<ItemRec>& out) {
  if (!reward_ready()) return false;
  int dt = 0;
  const unsigned char* d = (const unsigned char*)DataPtr(items_dataman(), mail, 4 /* ID_SPACE_CONFIG */, dt);
  if (!d || dt != 0x28) return false;
  for (int i = 0; i < 5; i++) {
    int tid, count;
    memcpy(&tid, d + 0x14 + 8 * i, 4);
    memcpy(&count, d + 0x18 + 8 * i, 4);
    ItemRec r;
    if (tid > 0 && count > 0 && rw_gen_item(tid, count, true, 0, r)) out.push_back(r);
  }
  return true;
}

// MakeItemEntry(Item&, GDB::itemdata const&) of an item with proc 0x20000000
// (Item::NeedInit: web, IWEB and event mails store only tid and count): a new
// item, bound, with the stored count, guid and an earlier expiry.
bool rw_init_item(const ItemRec& in, ItemRec& out) {
  if (!reward_ready() || (int)in.tid <= 0 || in.count <= 0) return false;
  void* d = GenerateItem(items_dataman(), (int)in.tid, nullptr, nullptr, 0);
  if (!d) return false;
  ItemDataHead* h = (ItemDataHead*)d;
  if (!h->pile) { FreeItem(d); return false; }
  int expire = 0;
  memcpy(&expire, (char*)d + 0x30, 4);
  h->proc |= 0x10;
  h->total = std::min<unsigned long>((unsigned long)std::max(1, in.count), h->pile);
  h->mall = (unsigned long)std::max(0, std::min(in.mall, (int)h->total));
  if (in.expire > 0 && in.expire < expire) memcpy((char*)d + 0x30, &in.expire, 4);
  memcpy((char*)d + 0x20, &in.guid, 8);
  out = items_from_data(d, in.index);
  FreeItem(d);
  return out.tid != 0;
}

// DropMananger::GenerateRewardForTeam: drop punishment of the highest and the
// lowest level (the smaller one), then DropTeamItemMatter (a unique world: one
// drop of the monster tables, profession 0, each item owned by a random member
// its profession limit allows; otherwise each member's own drop with its
// profession), DropTeamMemberItemMatter (ItemMatterFromConfig for each member)
// and TeamMoneyMatter (each member's money, generated for the team size).
void rw_team_drop(int monsterTid, int npcLevel, bool unique, int difficulty, bool teamInst,
                  const std::vector<TeamMember>& m,
                  std::map<int64_t, Drop>& out) {
  if (!reward_ready() || m.empty()) return;
  void* dm = items_dataman();
  int maxLvl = 0, minLvl = 200;
  for (auto& x : m) {
    if (x.level > maxLvl) maxLvl = x.level;
    if (x.level < minLvl) minLvl = x.level;
  }
  float punish = DropPunishment(maxLvl - npcLevel), p2 = DropPunishment(minLvl - npcLevel);
  if (punish > p2) punish = p2;
  DropInfo l[kDropMax];
  if (unique) {
    // the lowest task activity (all 0 here), at least 100
    memset(l, 0, sizeof l);
    int n = GenFromMonster(dm, monsterTid, BindAdjust(100), l, kDropMax, 0, 0.f, punish, difficulty, false, 1.f);
    for (int i = 0; i < n && i < kDropMax; i++) {
      if (l[i].tid <= 0) continue;
      // ItemMatterImpl::InitOwner(ids, profs, n): the members the item's
      // profession limit allows (all when none), one picked at random
      int mask = 0;
      bool lim = profLimit(l[i].tid, mask);
      std::vector<int64_t> c;
      for (auto& x : m)
        if (!lim || ((mask >> x.prof) & 1)) c.push_back(x.id);
      if (c.empty())
        for (auto& x : m) c.push_back(x.id);
      makeItems(l + i, 1, out[c[rand() % c.size()]]);
    }
  } else {
    for (auto& x : m) {
      memset(l, 0, sizeof l);
      int n = GenFromMonster(dm, monsterTid, BindAdjust(0), l, kDropMax, (unsigned char)x.prof, x.bonus, punish, difficulty, teamInst, 1.f);
      if (n > 0) makeItems(l, n, out[x.id]);
    }
  }
  for (auto& x : m) {
    memset(l, 0, sizeof l);
    int n = GenFromConfig(dm, (unsigned)monsterTid, BindAdjust(0), x.level, l, kDropMax, (unsigned char)x.prof, x.bonus, 1.f, difficulty, teamInst, 1.f);
    if (n > 0) makeItems(l, n, out[x.id]);
  }
  int moneyDelay = (unsigned char)g_cfg[0x4c / 4];  // as rw_drop
  if (moneyDelay == 0) moneyDelay = 1;
  for (auto& x : m) {
    long money[kDropMax];
    unsigned long k = 0;
    if (GenMoney(dm, (unsigned)monsterTid, money, kDropMax, k, 1.f, difficulty, (int)m.size()))
      for (unsigned long i = 0; i < k && i < (unsigned long)kDropMax; i++)
        if (money[i] > 0) out[x.id].money.push_back(money[i]);
  }
  for (auto& kv : out) kv.second.moneyDelay = moneyDelay;
}

void rw_boss_item(const BossReward::Item& it, Drop& out) {
  if (!reward_ready() || rand() % 1000000 >= it.chance * 10000) return;
  for (int left = it.count; left > 0 && out.items.size() < (size_t)kDropMax;) {
    int quality = 0;
    void* d = GenerateItem(items_dataman(), it.tid, &quality, nullptr, 0);
    if (!d) return;
    ItemDataHead* h = (ItemDataHead*)d;
    int n = (int)std::min<unsigned long>(std::max<unsigned long>(h->pile, 1), (unsigned long)left);
    h->total = n;
    h->mall = 0;
    if (it.bind) h->proc |= 0x10;
    DropItem r;
    r.quality = quality | 0x80;  // gogs mails what the owner did not pick up
    r.delay = std::max(1, (int)(unsigned char)PickUpDelay(quality));
    r.item = items_from_data(d, 0);
    FreeItem(d);
    if (!r.item.tid) return;
    out.items.push_back(r);
    left -= n;
  }
}

void rw_boss_money(uint32_t money, Drop& out) {
  if (!money || !reward_ready()) return;
  out.money.push_back(money);
  out.moneyDelay = std::max(1, (int)(unsigned char)g_cfg[0x4c / 4]);
}
