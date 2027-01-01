// skillhost: runs the original libskill.so (the skills of the C++ gs) for the
// Go gs line (gogs). gogs owns the world; it registers players and NPCs here,
// forwards casts, and gets back the gs S2C packets libskill produces
// (object_perform_skill, object_be_attacked, set_cooldown, skill_data ...),
// HP changes and deaths.
//
// libskill calls ~170 non-virtual ObjectInterface methods of gs. The ones that
// combat needs are implemented below on our own ActiveImpl; the rest are
// generated stubs (gen_stubs.py) that return 0. Property formulas come from
// the original gs machine code (gsimage.cpp maps the gs executable).
//
// Protocol (TCP, little endian): frame = u32 len, u8 op, payload[len-1].
#include "actor.h"
#include "buffs.h"
#include "gsimage.h"
#include "guard.h"
#include "items.h"
#include "learn.h"
#include "reward.h"
#include "pvp.h"
#include "side.h"
#include "duel.h"
#include "fury.h"
#include "subobj.h"
#include "tasks.h"
#include "world_terrain.h"
#include "wrapper.h"

#include <arpa/inet.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <sys/socket.h>
#include <unistd.h>
#include <signal.h>

#include <chrono>
#include <cmath>
#include <cstdio>
#include <cstdarg>
#include <cstdlib>
#include <cerrno>
#include <algorithm>
#include <cstring>
#include <deque>
#include <functional>
#include <iterator>
#include <list>
#include <map>
#include <new>
#include <random>
#include <set>
#include <string>
#include <vector>

// ------------------------------------------------------------------ logging
int g_verbose = 0;

extern "C" int ASSERT_FAIL(const char* expr, const char* file, int line) {
  fprintf(stderr, "skillhost: libskill ASSERT %s at %s:%d\n", expr, file, line);
  return 0;
}

void __ENABLE_SKPRINTF(bool);  // libskill: its own debug prints (__SKPRINTF)

extern "C" void stub_log(const char* name) {
  static std::set<std::string>* seen = new std::set<std::string>();
  if (seen->insert(name).second) LOGV("skillhost: stub %s\n", name);
}

// ------------------------------------------------------------------ PlayerTemplate
// gs PlayerTemplate::_instance (130688 bytes). libskill reads the profession
// skill data in it; gs fills it from data_base (CHARACTER_PROF_CONFIG). gogs
// sends the 3788-byte prof_data images (built the same way) in HELLO.
alignas(16) unsigned char PT[130688] __asm__("_ZN14PlayerTemplate9_instanceE");
static const int kProfData = 3728, kProfSize = 3788;

static void initPTContainers() {
  memset(PT, 0, sizeof PT);
  new (PT + 0) std::set<unsigned short>();                                         // blood_set
  for (int i = 0; i < 32; i++) new (PT + 48 + i * 16) std::list<int>();             // blood_rune_skills
  for (int i = 0; i < 64; i++) new (PT + 560 + i * 48) std::map<unsigned short, int>();  // rune_skill_branch
  new (PT + 3632) std::map<unsigned short, int>();                                  // skillid_type_map
  new (PT + 3680) std::map<int, int>();                                             // macro_skill_map
  *(int*)(PT + 130676) = 200;                                                       // _max_player_level
}

// With the gs item system, the gs image has its own PlayerTemplate filled by
// PlayerTemplate::Load (data_base and the profession xml: branch skill sets,
// rune and blood skills that gogs does not build). libskill then reads a copy
// of it: the containers element by element, the rest as it is.
static bool copyGsPT() {
  const unsigned char* g = items_pt_loaded() ? (const unsigned char*)gsimage_sym("_ZN14PlayerTemplate9_instanceE") : nullptr;
  if (!g) return false;
  *(std::set<unsigned short>*)(PT + 0) = *(const std::set<unsigned short>*)(g + 0);
  for (int i = 0; i < 32; i++) *(std::list<int>*)(PT + 48 + i * 16) = *(const std::list<int>*)(g + 48 + i * 16);
  for (int i = 0; i < 64; i++)
    *(std::map<unsigned short, int>*)(PT + 560 + i * 48) = *(const std::map<unsigned short, int>*)(g + 560 + i * 48);
  *(std::map<unsigned short, int>*)(PT + 3632) = *(const std::map<unsigned short, int>*)(g + 3632);
  *(std::map<int, int>*)(PT + 3680) = *(const std::map<int, int>*)(g + 3680);
  memcpy(PT + kProfData, g + kProfData, sizeof PT - kProfData);
  return true;
}

// ------------------------------------------------------------------ time
static uint64_t nowMs() {
  using namespace std::chrono;
  return duration_cast<milliseconds>(steady_clock::now().time_since_epoch()).count();
}
static uint64_t g_start = nowMs();
uint64_t g_now = 0;  // ms since start, updated by the loop
std::mt19937 g_rng(std::random_device{}());

// ------------------------------------------------------------------ gs code
typedef void (*prop_fn)(void*);
typedef char (*build_player_fn)(void* self, unsigned char prof, unsigned char level, void* ext, int* fv);
typedef char (*gen_hpmp_fn)(void* prop, bool combat);  // active_prop::GenHPandMP(bool)
static gen_hpmp_fn g_genHPMP = nullptr;
static std::vector<prop_fn> g_updPlayer, g_updNPC;
static build_player_fn g_buildPlayer = nullptr;
// The PlayerTemplate that _BuildPlayerProp reads: the gs one filled by
// PlayerTemplate::Load (profession base properties with walk/run/mount/fly
// speed) when the gs item system loaded, else ours (filled from gogs for
// libskill only: no speeds, the client then runs on the spot).
static void* buildPT() {
  static void* gsPT = nullptr;
  if (!gsPT && items_pt_loaded()) gsPT = gsimage_sym("_ZN14PlayerTemplate9_instanceE");
  return gsPT ? gsPT : (void*)PT;
}

static bool loadGsCode(const char* gs) {
  std::string err;
  if (!gsimage_load(gs, &err)) {
    LOGI("skillhost: gs image %s: %s\n", gs, err.c_str());
    return false;
  }
  auto f = [](const char* n) {
    void* p = gsimage_sym(n);
    if (!p) LOGI("skillhost: gs symbol %s missing\n", n);
    return (prop_fn)p;
  };
  // property_policy::UpdatePlayer / UpdateNPC without the ActiveImpl parts
  const char* common[] = {"_ZN15property_policy13UpdateMPHPGenEP11active_prop", "_ZN15property_policy14UpdateSpecPropEP11active_prop",
                          "_ZN15property_policy11UpdateSpeedEP11active_prop", "_ZN15property_policy12UpdateAttackEP11active_prop",
                          "_ZN15property_policy13UpdateDefenseEP11active_prop", "_ZN15property_policy10UpdateLifeEP11active_prop",
                          "_ZN15property_policy10UpdateManaEP11active_prop"};
  for (auto n : common) { g_updPlayer.push_back(f(n)); g_updNPC.push_back(f(n)); }
  g_updPlayer.push_back(f("_ZN15property_policy11UpdateAddonEP11active_prop"));
  g_updPlayer.push_back(f("_ZN15property_policy11UpdateBlockEP11active_prop"));
  g_updPlayer.push_back(f("_ZN15property_policy11UpdateBasicEP11active_prop"));
  g_buildPlayer = (build_player_fn)gsimage_sym("_ZNK14PlayerTemplate16_BuildPlayerPropEhhR11extend_propRi");
  g_genHPMP = (gen_hpmp_fn)gsimage_sym("_ZN11active_prop10GenHPandMPEb");
  if (!g_genHPMP) LOGI("skillhost: no active_prop::GenHPandMP, HP/MP do not regenerate\n");
  for (auto p : g_updPlayer) if (!p) return false;
  return g_buildPlayer != nullptr;
}

// ------------------------------------------------------------------ actors (actor.h)
std::map<int64_t, ActiveImpl*> g_actors;
ActiveImpl* findID(int64_t id) {
  auto it = g_actors.find(id);
  return it == g_actors.end() ? nullptr : it->second;
}
ActiveImpl* find(const XID& x) { return findID(x.id); }

static void delActor(int64_t id) {
  subobj_on_owner_remove(id);
  auto it = g_actors.find(id);
  if (it == g_actors.end()) return;
  if (it->second->npc) fury_gone(it->second);
  delete it->second;
  g_actors.erase(it);
}

// ------------------------------------------------------------------ output to gogs
static int g_client = -1;
static std::vector<unsigned char> g_wbuf;

void sendFrame(uint8_t op, const Out& o) {
  if (g_client < 0) return;
  uint32_t n = (uint32_t)o.b.size() + 1;
  g_wbuf.insert(g_wbuf.end(), (unsigned char*)&n, (unsigned char*)&n + 4);
  g_wbuf.push_back(op);
  g_wbuf.insert(g_wbuf.end(), o.b.begin(), o.b.end());
}

// S2C packet (u16 cmd + body) for gogs to deliver.
void sendS2CPos(int world, float x, float z, const Out& pkt) {
  Out o;
  o.i32(world).f32(x).f32(z).u32((uint32_t)pkt.b.size()).raw(pkt.b.data(), pkt.b.size());
  sendFrame(0x9A, o);
}
void sendS2C(int mode, const XID& actor, const Out& pkt) {
  if (actor.type == XID_SUBOBJECT) {
    if (ActiveImpl* s = subobj_find(actor.id)) sendS2CPos(s->world, s->pos.x, s->pos.z, pkt);
    return;
  }
  if (ActiveImpl* a = find(actor)) if (a->quiet) return;  // being removed
  Out o;
  o.u8(mode).i64(actor.id).u32((uint32_t)pkt.b.size()).raw(pkt.b.data(), pkt.b.size());
  sendFrame(0x82, o);
}
void sendHP(ActiveImpl* a, const XID& attacker) {
  Out o;
  o.i64(a->id.id).i32(a->hp()).i32(a->maxHP()).i64(attacker.id);
  sendFrame(0x83, o);
  a->sentHP = a->hp();
}
void sendProps(ActiveImpl* a) {
  if (a->quiet) return;
  Out o;
  o.i64(a->id.id).i32(a->hp()).i32(a->maxHP()).i32(a->mp()).i32(a->maxMP()).f32(a->curf(212)).f32(a->curf(216));
  sendFrame(0x85, o);
  a->sentHP = a->hp();
  a->sentMP = a->mp();
}

// ------------------------------------------------------------------ properties

// PlayerImpl::SetCombatStateWhileAttack / WhileBeAttack: combat timer 10 s
void markCombat(ActiveImpl* t, const XID& att) {
  t->combatUntil = g_now + 10000;
  if (ActiveImpl* a = find(att)) a->combatUntil = g_now + 10000;
}
void updateProps(ActiveImpl* a) {
  if (a->npc) memcpy(a->cur(), a->base(), 364);  // property_policy::UpdateNPCBaseProp
  for (auto f : a->npc ? g_updNPC : g_updPlayer) f(a->prop);
  if (a->hp() > a->maxHP()) a->hp() = a->maxHP();
  if (a->mp() > a->maxMP()) a->mp() = a->maxMP();
}

// ------------------------------------------------------------------ ObjectInterface
#define A (_imp)

uint64_t ObjectInterface::GetTick() { return g_now / 50; }
float ObjectInterface::Rand() { return std::uniform_real_distribution<float>(0.f, 1.f)(g_rng); }
UESKILL::SkillInterface& ObjectInterface::GetSkillInterface() { return A->skill; }
active_prop& ObjectInterface::GetProperty() { return *(active_prop*)A->prop; }
const Vector3& ObjectInterface::GetPos() { return A->pos; }
const XID& ObjectInterface::GetSelfID() { return A->id; }
const XID& ObjectInterface::GetID() const { return A->id; }
int ObjectInterface::GetLevel() { return A->level(); }
int ObjectInterface::GetProfession() { return A->prof(); }
int ObjectInterface::GetLeagueRank() { return A->leagueRank; }
int ObjectInterface::GetLeagueSkillLevelMax() { return A->leagueSkillMax; }
bool ObjectInterface::IsMapOwnerLeague() { return A->leagueOwner; }
// gs ActiveImpl::GetBranch = active_prop::Branch(): byte 2, 1 when it is not 1 or 2
int ObjectInterface::GetBranch() { int b = A->prop[2]; return b == 1 || b == 2 ? b : 1; }
// gs: players (profession - 1) * 2 + branch - 1, others 12
int ObjectInterface::GetBranchMaskIdx() { return A->npc ? 12 : (A->prof() - 1) * 2 + GetBranch() - 1; }
XID ObjectInterface::GetTarget() { return A->target; }
const Vector3& ObjectInterface::GetDirection() { return A->dirv; }
bool ObjectInterface::IsDead() { return A->dead || A->hp() <= 0; }
bool ObjectInterface::IsPlayerClass() const { return !A->npc && !A->subobj; }
int ObjectInterface::GetSkillPlus(int k) { return IsPlayerClass() && k >= 0 && k < 5 ? A->bloodPlus[k] : 0; }
bool ObjectInterface::IsNpcClass() const { return A->npc && !A->subobj; }
bool ObjectInterface::IsPetClass() const { return false; }
// gs ObjectInterface::RotateVector (static): x, z turned by sin s / cos c
Vector3& ObjectInterface::RotateVector(Vector3& v, float s, float c) {
  float x = v.x, z = v.z;
  v.x = x * c + z * s;
  v.z = z * c - x * s;
  return v;
}
// gs: active_prop::GetPropDmg(i), the element damage i (0..4)
int ObjectInterface::GetPropertyAttack(int i) { return i >= 0 && i <= 4 ? *(int*)(A->prop + 0x1c4 + 4 * i) : 0; }
// gs ActiveImpl::SendFightBubble: fight_bubble_notify (202) {i64 self, u8
// bubble} to the target when it is a player, else to the player itself
void ObjectInterface::SendFightBubble(int64_t target, short bubble) {
  ActiveImpl* t = findID(target);
  bool targetPlayer = t ? !t->npc : false;
  if (!targetPlayer && A->npc) return;
  Out p;
  p.u16(202).i64(A->id.id).u8((uint8_t)bubble);
  sendS2C(S2C_SELF, targetPlayer ? t->id : A->id, p);
}
// gs PlayerImpl::OI_Sneak (NPCs: nothing): sneak mode on / off; gogs hides
// the player from the others (0x97 {i64 id, u8 1, u8 on}). Not in the rage state.
void ObjectInterface::Sneak(bool on) {
  if (!actor_ours(A) || A->npc || A->sneak == on || (on && A->rageState())) return;
  A->sneak = on;
  Out o;
  o.i64(A->id.id).u8(1).u8(on ? 1 : 0);
  sendFrame(0x97, o);
}
// gs PlayerImpl::SetFloat (NPCs: nothing): object state 0x200000000 and
// player_enter_spec_state / player_leave_spec_state 1 (0x97 {i64 id, u8 2, u8 on})
void ObjectInterface::SetFloat(bool on) {
  if (!actor_ours(A) || A->npc) return;
  Out o;
  o.i64(A->id.id).u8(2).u8(on ? 1 : 0);
  sendFrame(0x97, o);
}
// gs PlayerImpl::SetDying (buffs 5 and 122 of monsters): object state
// 0x100000000 and player_enter_spec_state / player_leave_spec_state 0
// (0x97 {i64 id, u8 5, u8 on}); a friend cures it (cure.go).
void ObjectInterface::SetDying(bool on) {
  if (!actor_ours(A) || A->npc) return;
  Out o;
  o.i64(A->id.id).u8(5).u8(on ? 1 : 0);
  sendFrame(0x97, o);
}
// gs PlayerImpl::SetDart (buffs 377, 380, 381 of the Purgatory scouting and
// 667, 873, 877): a cart follows the player, -1 = no more
// (0xA4 {i64 id, u8 1, i32 FOLLOWING_CONFIG id}, cart.go).
void ObjectInterface::SetDart(int id) {
  if (!actor_ours(A) || A->npc) return;
  Out o;
  o.i64(A->id.id).u8(1).i32(id);
  sendFrame(0xA4, o);
}
// gs MountBuff::TranslateSendAttack / BeAttacked: a player who attacks somebody
// else or is attacked gets off his mount (MOUNT_CONFIG is_attacking_rideoff /
// is_attacked_rideoff, 1 for every mount). Once a second is enough: nobody gets
// on a mount in a fight. 0xA4 {i64 id, u8 2, i32 0}, mount.go.
static void rideOff(ActiveImpl* a) {
  if (!actor_ours(a) || a->npc || a->subobj || a->rideOffAt > g_now) return;
  a->rideOffAt = g_now + 1000;
  Out o;
  o.i64(a->id.id).u8(2).i32(0);
  sendFrame(0xA4, o);
}
static void rideOffAttack(ActiveImpl* a, const XID& target, const AttackMSG& m) {
  if (target.id != a->id.id && !((m.bitflag >> 5) & 1)) rideOff(a);
}
// The war of the guilds (pvp.cpp; gs: players only)
void ObjectInterface::SetLeagueWarFighting(bool on) {
  if (actor_ours(A) && !A->npc) pvp_war(A, false, on);
}
void ObjectInterface::SetLeagueWarScoring(bool on) {
  if (actor_ours(A) && !A->npc) pvp_war(A, true, on);
}
void ObjectInterface::ModifyLeagueWarScore(int n) {
  if (actor_ours(A) && !A->npc) pvp_war_score(A, n);
}
// The share of a camp in the wood, ore and fruit of both (gs Game::GetCampScoreInfo,
// op 0x2C): skills 1373-1378 and 1507-1512 make its generals, towers and
// soldiers stronger by it.
static int g_campRes[2][3];  // camp (red, blue), {wood, ore, fruit}
static float campRatio(int camp, int what) {
  int own = g_campRes[camp][what];
  return ((float)own + 0.001f) / ((float)(own + g_campRes[1 - camp][what]) + 0.1f);
}
float ObjectInterface::GetCampRedWoodRatio() { return campRatio(0, 0); }
float ObjectInterface::GetCampRedMineRatio() { return campRatio(0, 1); }
float ObjectInterface::GetCampRedFruitRatio() { return campRatio(0, 2); }
float ObjectInterface::GetCampBlueWoodRatio() { return campRatio(1, 0); }
float ObjectInterface::GetCampBlueMineRatio() { return campRatio(1, 1); }
float ObjectInterface::GetCampBlueFruitRatio() { return campRatio(1, 2); }

// The passive skills of servants that act in a fight: their buffs are triggers
// and auras. The rest only changes properties, those come from growthhost with
// the other progression systems (setGrow).
static bool servantRuns(unsigned skill) {
  switch (skill) {
    case 511: case 512: case 513: case 515: case 525: case 526: case 535: case 536: case 539: case 540:
    case 558: case 559: case 561: case 562: case 563: case 564: case 565: case 566: return true;
  }
  return (skill >= 2209 && skill <= 2213) || (skill >= 1908 && skill <= 1953);  // 1908..: full equipment of a servant
}
// gs PlayerImpl::GetServantParam (ServantManager) and MercenaryImpl::GetServantParam:
// what the servant gives to the numbers of its skills, n is 1..6.
int ObjectInterface::GetServantParam(int n, int servant) const {
  if (!actor_ours(A) || n < 1 || n > 6) return 0;
  auto it = A->servantParams.find(servant);
  return it == A->servantParams.end() ? 0 : it->second[n - 1];
}
// The level of a skill of the active servant, 0 without it.
int ObjectInterface::GetServantSkillLevel(unsigned short skill) const {
  if (!actor_ours(A)) return 0;
  auto it = A->servantLevels.find(skill);
  return it == A->servantLevels.end() ? 0 : it->second;
}
// gs ObjectInterface::CreateMinors(pack, ...): the summons of a skill
// (Skill::CreateMinors, SUMMON_MONSTER_NPC_PACK_CONFIG). gogs makes the NPCs
// (0x99 {i64 master, u32 pack, u8 at pos, vec pos}); libskill gets no ids
// back (its callers pass none). Players only: monsters do not cast these here.
void ObjectInterface::CreateMinors(unsigned int pack, std::vector<long>* out, bool atPos, const Vector3& pos, float, float) {
  if (!actor_ours(A) || A->npc || !pack) return;
  Out o;
  o.i64(A->id.id).u32(pack).u8(atPos ? 1 : 0).vec(pos);
  sendFrame(0x99, o);
  LOGV("skillhost: %lld summons pack %u\n", (long long)A->id.id, pack);
}
// gs ObjectInterface::VictimCreateMinors: calls CreateMinors at victim's pos with range.
void ObjectInterface::VictimCreateMinors(const minor_param_t& p) {
  if (!actor_ours(A) || p.summon_cfg_tid <= 0) return;
  Vector3 pos = GetPos();
  Out o;
  o.i64(A->id.id).u32((uint32_t)p.summon_cfg_tid).u8(1).vec(pos).f32(p.range);
  sendFrame(0x99, o);
  LOGV("skillhost: %lld victim summons pack %d (r=%.1f)\n", (long long)A->id.id, p.summon_cfg_tid, p.range);
}
// gs: NPCImpl::GetDiversePrayTime for NPCs (i <= 3), else 0
int ObjectInterface::GetDiversePrayTime(unsigned char i) const { return A->npc && i <= 3 ? A->pray[i] : 0; }
// Aggro (gogs keeps the aggro lists). SkillInterface::BeAttacked (damage) and
// BeCursed (debuffs) call AddAggro on the one hit: gs NPCImpl::AddNPCAggro
// adds it (delay ignored), PlayerImpl::AddNPCAggro does nothing.
// BeBlessed (heals, buffs) calls AddAggroToEnemy on the one helped: gs
// PlayerImpl sends the rage to every NPC that fights it. Taunt::TakeEffect
// calls BeTaunted (seconds) on the one taunted.
void ObjectInterface::AddAggro(const XID& who, int rage, int) {
  if (!rage || !A->npc || !who.id) return;
  Out o;
  o.i64(A->id.id).i64(who.id).i32(rage);
  sendFrame(0x87, o);
}
void ObjectInterface::AddAggroToEnemy(const XID& who, int rage) {
  if (rage <= 0 || A->npc || !who.id) return;
  Out o;
  o.i64(A->id.id).i64(who.id).i32(rage);
  sendFrame(0x88, o);
}
void ObjectInterface::BeTaunted(const XID& who, int sec) {
  if (!A->npc || !who.id) return;
  Out o;
  o.i64(A->id.id).i64(who.id).i32(sec);
  sendFrame(0x89, o);
}
unsigned int ObjectInterface::GetWorldID() { return A->world; }
float ObjectInterface::GetBodySize() { return A->body; }
float ObjectInterface::GetCollideRadius() { return GetBodySize(); }
bool ObjectInterface::QueryObject(const XID& x, unsigned int& w, Vector3& p, float& body, int& state) {
  ActiveImpl* t = find(x);
  if (!t) t = subobj_find(x.id);
  if (!t || t->world != A->world) {
    LOGV("skillhost: %lld query %lld: %s\n", (long long)A->id.id, (long long)x.id, t ? "other world" : "unknown");
    return false;
  }
  // Game::object_info: world_id, pos, body_size, state (MakeObjectInfo: 2 = zombie, else 1)
  w = t->world; p = t->pos; body = t->body; state = t->dead ? 2 : 1;
  return true;
}
bool ObjectInterface::QueryObjectPosition(const XID& x, Vector3& p) const {
  ActiveImpl* t = find(x);
  if (!t) t = subobj_find(x.id);
  if (!t || t->world != A->world) return false;
  p = t->pos;
  return true;
}
bool ObjectInterface::TestCoolDown(int id) {
  auto it = A->cd.find(id);
  return it == A->cd.end() || it->second <= g_now;
}
void ObjectInterface::SetCoolDown(int id, int ms) {
  A->cd[id] = g_now + ms;
  if (!A->npc) {  // Dispatcher::set_cooldown
    Out p;
    p.u16(54).u16((uint16_t)id).i32(ms);
    sendS2C(S2C_SELF, A->id, p);
  }
}
// PlayerImpl::SubCoolDown -> cd_manager::SubCoolDown: the cooldown ends ms
// sooner (or now), then set_cooldown with what is left; none running: nothing.
void ObjectInterface::SubCoolDown(int id, int ms) {
  auto it = A->cd.find(id);
  if (it == A->cd.end() || it->second <= g_now) return;
  int left = (int)(it->second - g_now);
  if (ms >= left) {
    A->cd.erase(it);
    left = 0;
  } else {
    it->second -= ms;
    left -= ms;
  }
  if (!A->npc) {
    Out p;
    p.u16(54).u16((uint16_t)id).i32(left);
    sendS2C(S2C_SELF, A->id, p);
  }
}
// ActiveImpl sub cooldowns (std::map<int, int>): libskill keeps them per skill
void ObjectInterface::InsertSubCoolDown(int id, int ms) { A->subCd[id] = ms; }
void ObjectInterface::RemoveSubCoolDown(int id) { A->subCd.erase(id); }
int ObjectInterface::GetSubCoolDown(int id) {
  auto it = A->subCd.find(id);
  return it == A->subCd.end() ? 0 : it->second;
}
// ---- moves by skills: Dispatcher::skill_move -> skill_move_notify (47)
// {i64 who, u16 ms, u8 type, f32 x, y, z, f32 height} to everyone around; the
// new place goes to gogs as 0x94 {i64 id, f32 x, y, z} (world / NPC grid).
static std::multimap<uint64_t, int64_t> g_knockEnds;  // NPCKnockbackSession ends: idle seal off
static void skillMoved(ActiveImpl* a, const Vector3& pos, int ms, int type, float height) {
  a->pos = pos;
  Out o;
  o.i64(a->id.id).vec(pos);
  sendFrame(0x94, o);
  if (type == 0x7f) return;
  Out p;
  p.u16(47).i64(a->id.id).u16((uint16_t)ms).u8((uint8_t)type).vec(pos).f32(height);
  sendS2C(S2C_AROUND, a->id, p);
}
static void sendCastError(ActiveImpl* a, const SKILL::Data& d, int r);
static void clearQueued(ActiveImpl* a, int reason = 2) {
  if (!a) return;
  if (!a->npc && reason > 0) {
    for (const auto& d : a->queued) sendCastError(a, d, reason);
  }
  a->queued.clear();
}

// ObjectInterface::SkillMove: StepMove to pos, ClearNextSession, notify
// unless type 0x7f; matches gs 0x5b70b2 (no duplicate world_get_move_pos).
void ObjectInterface::SkillMove(const Vector3& pos, char type, short ms, unsigned short, float height) {
  if (!actor_ours(A) || A->dead) return;
  clearQueued(A, 2);
  Vector3 to = pos;
  if (type != 0x7f) {
    world_snap_ground(A->world, to);
    if (world_is_start_solid(A->world, to)) {
      world_get_valid_pos(A->world, to, false);
      if (world_is_start_solid(A->world, to)) to = A->pos;
    }
  } else if (world_is_start_solid(A->world, to)) {
    world_snap_ground(A->world, to);
    if (world_is_start_solid(A->world, to)) to = A->pos;
  }
  skillMoved(A, to, ms, type, height);
}
// PlayerImpl / NPCImpl::KnockBack: dist metres along from - pos (own
// direction when from is the own place), notify type 0 with ms and height,
// then a session of ms: no second knock back, an NPC is idle meanwhile.
// Traces the way through terrain/convex hulls (world_get_move_pos).
void ObjectInterface::KnockBack(const Vector3& from, float dist, int ms, int height) {
  if (!actor_ours(A) || A->dead || A->knockUntil > g_now) return;
  Vector3 v{from.x - A->pos.x, 0, from.z - A->pos.z};
  float len2 = v.x * v.x + v.z * v.z;
  if (len2 < 1e-6f) {
    v = A->dirv;
    v.y = 0;
    len2 = v.x * v.x + v.z * v.z;
  }
  Vector3 to = A->pos;
  if (len2 > 1e-6f && dist > 0) {
    float k = dist / std::sqrt(len2);
    to.x += v.x * k;
    to.z += v.z * k;
  }
  Vector3 traced = A->pos;
  if (world_get_move_pos(A->world, A->pos, to, traced)) to = traced;
  else to = A->pos;
  A->knockUntil = g_now + (ms > 0 ? ms : 0);
  if (A->npc && ms > 0) {
    buffs_set_idle(A, true);
    g_knockEnds.emplace(A->knockUntil, A->id.id);
  }
  skillMoved(A, to, ms, 0, (float)height);
}
static void knockTick() {
  while (!g_knockEnds.empty() && g_knockEnds.begin()->first <= g_now) {
    int64_t id = g_knockEnds.begin()->second;
    g_knockEnds.erase(g_knockEnds.begin());
    if (ActiveImpl* a = findID(id)) buffs_set_idle(a, false);
  }
}
bool ObjectInterface::IsMoveStoped() const { return true; }
float ObjectInterface::GetTerrainHeightAt(const Vector3& p) const { return world_terrain_height(A->world, p); }
bool ObjectInterface::IsWalkable(const Vector3& p) { return world_is_walkable(A->world, p); }
bool ObjectInterface::GetValidPos(Vector3& p, bool large) { return world_get_valid_pos(A->world, p, large); }
bool ObjectInterface::GetMovePos(Vector3 p, Vector3& out) { return world_get_move_pos(A->world, A->pos, p, out); }
bool ObjectInterface::IsCombatState() { return A->combatUntil > g_now; }
char ObjectInterface::GetCombatState() { return A->combatUntil > g_now ? 1 : 0; }
char ObjectInterface::GetForceAttack() const { return pvp_force(A); }
int ObjectInterface::GetPropType() const {
  static const int tab[6][2] = {{2, 3}, {4, 1}, {1, 0}, {3, 4}, {0, 2}, {2, 1}};
  if (!actor_ours(A) || A->npc || A->subobj) return -1;
  int prof = A->prof();
  if (prof < 1 || prof > 6) return -1;
  int branch = A->prop[2];
  if (branch != 1 && branch != 2) branch = 1;
  return tab[prof - 1][branch - 1];
}

// ActiveImpl::FillAttackMsg (gs 0x51d39e); SubObjectImpl::FillAttackMsg (0x777014) is a no-op
void ObjectInterface::FillAttackMsg(const XID&, AttackMSG& m) {
  if (A->subobj) return;
  memset(&m, 0, sizeof m);
  int* c = A->cur();
  float* cf = (float*)c;
  m.ainfo.attacker = A->id;
  m.ainfo.level = A->level();
  m.ainfo.aggro_attacker = A->id;
  m.ainfo.master = XID();
  m.ainfo.team_id = A->npc ? 0 : A->team;
  m.ainfo.pos = A->pos;
  m.ainfo.dir = A->dir;
  m.target_faction = 1;  // GetEnemyFaction(): who may be hit is decided in deliver()
  m.attacker_mode = 0;
  pvp_fill(A, m);
  m.crit_rate = (float)c[260 / 4];
  m.pvp_damage = c[292 / 4];
  m.pvp_damage_ratio = cf[296 / 4];
  if (*(int*)(A->prop + 4644) > 0 || *(int*)(A->prop + 4648) > 0) m.feedback_mask |= 1;
  m.ainfo.break_addon_ratio = *(float*)(A->prop + 4656);
  m.hit = c[228 / 4];
  m.damage_low = c[236 / 4];
  m.damage_high = c[240 / 4];
  m.crit_dmg_ratio = cf[264 / 4];
  m.pierce = c[276 / 4];
  m.luck_heal_rate = c[88 / 4];
  m.direct_dmg_rate = c[280 / 4];
  m.spec_damage = c[248 / 4];
  m.final_dmg_fade_ratio = *(int*)(A->prop + 4800);
  m.rout = c[308 / 4];
  m.impale = c[316 / 4];
  m.rage_master = cf[352 / 4];
  m.attack_master = c[344 / 4];
  m.rage_state = A->prop[4824];
  for (int i = 0; i < 5; i++) { m.prop_dmg[i] = c[48 / 4 + i]; m.master[i] = c[92 / 4 + i]; }
}

// gs delivers enchant messages through the world; here directly or delayed.
struct Pending { uint64_t due; int64_t attacker; Vector3 pos; int64_t target; AttackMSG m; };
static std::list<Pending> g_pending;

struct PendingRegion {
  uint64_t due;
  int shape;  // 1 sphere, 2 cylinder, 3 cone
  int64_t attID;
  int world;
  Vector3 attPos;
  Vector3 origin;
  Vector3 p2;  // cylinder/cone dir (normalized xz)
  float radius;
  float range;
  float cosHalfAngle;
  int targetType;
  int64_t targetID;
  size_t maxCount;
  bool excludeSelf;
  int affect;
  AttackMSG m;
};
static std::vector<PendingRegion> g_pendingRegions;

// gs collect_condition.h dofilter (target side of TestEnchantRule and the
// region collect condition): affect_type bits say which kinds of object the
// skill may touch. 1 self, 2 teammate, 4 friend player, 8 enemy player,
// 0x10 friend NPC, 0x20 enemy NPC; pets, couple, master and specific NPC
// (0x80, 0x100, 0x400, 0x200, 0x40) do not exist here. Enemy/friend is
// ActiveObject::IsEnemyObject: never self, players vs monsters, players by the
// PK rules (pvp.cpp).
// Summons (NPCs with a master, gs MercenaryImpl: faction of the leader) are on
// the players' side: they hit monsters, monsters hit them.
static inline bool playerSide(const ActiveImpl* a) {
  return a->subobj ? a->subOwnerPlayer : (!a->npc || a->master != 0);
}
// the player behind an actor: itself, the owner of a SubObject, the master of a summon
static ActiveImpl* playerOf(ActiveImpl* a) {
  if (!a) return nullptr;
  if (a->subobj) return a->subOwnerPlayer ? playerOf(findID(a->subOwner.id)) : nullptr;
  if (!a->npc) return a;
  return a->master ? playerOf(findID(a->master)) : nullptr;
}
// NPCImpl::IsShareOwner: a monster that a player called is there for his side
static bool notShared(const ActiveImpl* mon, ActiveImpl* other) {
  if (!mon || !mon->shareMode) return false;
  ActiveImpl* p = playerOf(other);
  if (!p || p->id.id == mon->shareMaster) return false;
  if (mon->shareMode == 1) return !mon->shareTeam || p->team != mon->shareTeam;
  if (mon->shareMode == 3) return !mon->shareLeague || p->pk.league != mon->shareLeague;
  return true;
}
// an NPC with an exclusive owner (NPCImpl::GetExclusiveOwner type 2) is not for
// another player's side. ActiveImpl::TargetIsEnemyObject asks only the NPC that
// is hit (GetAttackRule bit 1): what the NPC does around itself reaches everybody
// there, so the bubbles of a hugging couple are for both.
bool strangers(ActiveImpl* a, ActiveImpl* b) {
  int64_t oa = 0, ob = 0;
  ActiveImpl* n = a->subobj ? findID(a->subOwner.id) : a;
  if (notShared(n, b) || notShared(b, a)) return true;
  if (n) oa = n->onlyFor;
  ob = b->onlyFor;
  if (oa == ob) return false;
  if (oa) return ob != 0;
  ActiveImpl* p = playerOf(a);
  return p && p->id.id != ob;
}
// ActiveImpl::TargetIsEnemyObject of a monster: the factions decide, for players
// (bit 0) and for other monsters.
bool monster_foe(const ActiveImpl* mon, const ActiveImpl* t) {
  bool player = playerSide(t);
  if (!mon || !mon->sided) return player && !t->unhittable;
  if (player) return !t->unhittable && (mon->enemies & side_faction(playerOf(const_cast<ActiveImpl*>(t))));
  return t->monster && t->mobHit && (mon->enemies & t->faction);
}
bool isEnemy(ActiveImpl* att, ActiveImpl* t) {
  if (t->subobj || t == att || strangers(att, t)) return false;
  if (att->subobj && t->id.id == att->subOwner.id) return false;
  if (!playerSide(att) && (att->subobj || att->monster)) return monster_foe(att->subobj ? findID(att->subOwner.id) : att, t);
  if (playerSide(att) && t->npc && !t->master) {  // side.cpp: a player of a side has other enemies
    if (ActiveImpl* a = playerOf(att); side_on(a)) return side_enemy_npc(a, t);
  }
  if (t->unhittable) return false;
  if (playerSide(att)) {
    if (t->npc && !t->master) return t->monster;
    ActiveImpl *a = playerOf(att), *b = playerOf(t);
    return a && b && pvp_enemy(a, b);
  }
  return !t->npc;  // other NPCs: players only
}
// the faction of an actor on a battlefield (side.cpp), 0: no side in it
static unsigned sideOf(ActiveImpl* a) {
  if (ActiveImpl* p = playerOf(a)) return p->side.faction;
  if (a->subobj) a = findID(a->subOwner.id);
  return a && a->monster ? a->faction : 0;
}
bool isFriend(ActiveImpl* att, ActiveImpl* t) {
  if (t->subobj || t == att) return false;
  if (t->sided && !t->mobHit) return false;  // NPCImpl::GetAttackRule bits 0, 1: nobody's friend
  if (strangers(att, t) || isEnemy(att, t)) return false;  // in the chaos war all have one side and are enemies
  if (!playerSide(att) && playerSide(t)) {  // a monster that has nothing against the players: its balls and flags are for them
    ActiveImpl* mon = att->subobj ? findID(att->subOwner.id) : att;
    return mon && mon->sided && !t->unhittable && !(mon->enemies & side_faction(playerOf(t)));
  }
  if (side_on(playerOf(att)) || side_on(playerOf(t))) return sideOf(att) == sideOf(t);
  return playerSide(att) == playerSide(t);
}
// teammates: players of the same team (gs PlayerImpl::IsMember)
static inline bool isTeammate(const ActiveImpl* a, const ActiveImpl* t) {
  int64_t aTeam = a->subobj ? a->subOwnerTeam : (a->npc ? 0 : a->team);
  int64_t aOwner = a->subobj ? a->subOwner.id : a->id.id;
  return a != t && !t->npc && !t->subobj && aOwner != t->id.id && aTeam != 0 && aTeam == t->team;
}
static bool dofilter(ActiveImpl* t, ActiveImpl* att, int affect) {
  if (!att || t->subobj) return false;
  if ((affect & 1) && (t == att || (att->subobj && t->id.id == att->subOwner.id))) return true;
  if ((affect & 2) && isTeammate(att, t)) return true;
  if (!t->npc) {
    if ((affect & 8) && isEnemy(att, t)) return true;
    if ((affect & 4) && isFriend(att, t)) return true;
  } else {
    if ((affect & 0x20) && isEnemy(att, t)) return true;
    if ((affect & 0x10) && isFriend(att, t)) return true;
  }
  return false;
}

static bool canHit(ActiveImpl* att, ActiveImpl* t, int affect) {
  if (!t || t->dead || t->world != att->world) return false;
  return dofilter(t, att, affect);
}

// ------------------------------------------------------------------ messages
// gs Game::SendMessage only puts a message into MsgQueueList: what a skill or a
// buff sends (0x24 enchant, 0x26 hurt, 0x28 attack feedback) counts after it is
// through, and what the handling of a message sends waits for the next 50 ms
// tick. Handled at once, a hit that sets off a buff that hits back goes deeper
// into the stack with every step, until a fight of ten players ends the process.
static std::vector<std::function<void()>> g_msgs;      // from a request or the tick: handled right after it
static std::vector<std::function<void()>> g_nextMsgs;  // from the handling of a message: the next tick
static bool g_inMsgs = false;
void post_msg(std::function<void()> f) {
  auto& q = g_inMsgs ? g_nextMsgs : g_msgs;
  // buffs that set off each other in a crowd: gs would choke on it, we drop the rest of the tick
  const size_t most = 20000;
  if (q.size() >= most) {
    static uint64_t last = 0;
    if (!last || g_now - last > 1000) LOGI("skillhost: more than %zu messages in a tick, the rest is dropped\n", most);
    last = g_now;
    return;
  }
  q.push_back(std::move(f));
}
// tick: also what the last messages sent
static void msgs_run(bool tick) {
  if (tick && !g_nextMsgs.empty()) {
    g_msgs.insert(g_msgs.begin(), std::make_move_iterator(g_nextMsgs.begin()), std::make_move_iterator(g_nextMsgs.end()));
    g_nextMsgs.clear();
  }
  if (g_msgs.empty()) return;
  std::vector<std::function<void()>> now;
  now.swap(g_msgs);
  g_inMsgs = true;
  for (auto& f : now) f();
  g_inMsgs = false;
  buffs_flush();
}

static bool g_pkFlag = false;  // the hit counts for the PK value (AttackMSG bit 3)
// A message 0x24 to t (ActiveImpl::MessageHandler), out of the queue only.
static void deliver(int64_t attackerID, const Vector3& apos, ActiveImpl* t, AttackMSG m) {
  if (!t || t->dead || m.target_faction == 0) return;
  ActiveImpl* src = findID(attackerID);
  if (!src) src = subobj_find(attackerID);
  if (!src) src = find(m.ainfo.attacker);
  if (!src || !dofilter(t, src, m.affect_type)) {  // ActiveImpl::TestEnchantRule
    LOGV("skillhost: %lld drops skill %u from %lld (affect 0x%x)\n", (long long)t->id.id, m.skill_id, (long long)attackerID, m.affect_type);
    return;
  }
  ActiveImpl* player = playerOf(src);
  if (player && !t->npc && !pvp_recv(player, t, m)) return;
  // ActiveImpl::HandleEnchantMsg
  bool flag = !(m.attacker_mode & 0x20) && ((m.bitflag >> 3) & 1);
  ObjectInterface toi(t);
  XID ax = src->id;
  buffs_translate_recv(t, ax, m);  // BuffMan::EF_TranslateRecvAttack
  bool was = g_pkFlag;
  g_pkFlag = flag && player && !t->npc;
  t->skill.BeEnchanted(toi, ax, apos, m, flag);
  g_pkFlag = was;
}

static void postEnchant(int64_t attackerID, const Vector3& apos, ActiveImpl* t, const AttackMSG& m) {
  post_msg([attackerID, apos, to = t->id.id, m] { deliver(attackerID, apos, findID(to), m); });
}

// gs tick rounding: 50 ms per tick (ms * 0.02f + 0.5f)
static inline int msToTicks(int ms) {
  return ms > 0 ? (int)((float)ms * 0.02f + 0.5f) : 0;
}
static inline int msToTickMs(int ms) {
  return msToTicks(ms) * 50;
}

static void enchantTo(ActiveImpl* att, ActiveImpl* t, AttackMSG& m, int delay) {
  if (!t || t->dead || t->world != att->world) return;
  int ticks = msToTicks(delay);
  if (ticks > 0 && ticks <= 0x13ff) {
    g_pending.push_back(Pending{g_now + (uint64_t)ticks * 50, att->id.id, att->pos, t->id.id, m});
    return;
  }
  postEnchant(att->id.id, att->pos, t, m);
}

void ObjectInterface::Enchant(const XID& target, AttackMSG& m, int delay) {
  LOGV("skillhost: %lld Enchant -> %lld skill %u delay %d\n", (long long)A->id.id, (long long)target.id, m.skill_id, delay);
  buffs_translate_send(A, target, m);  // BuffMan::EF_TranslateSendAttack
  rideOffAttack(A, target, m);
  enchantTo(A, find(target), m, delay);
}

static float dist2(const Vector3& a, const Vector3& b) {
  float dx = a.x - b.x, dy = a.y - b.y, dz = a.z - b.z;
  return dx * dx + dy * dy + dz * dz;
}

// ObjectInterface::IsInTeam / TeamEnchant (gs PlayerImpl::SendMsgToTeam):
// libskill P_SelfBall gives a team skill (affect teammates only: excludeSelf,
// self and teammates: not) to the members within range. gs: TranslateAttack,
// then player_team::SendMessage (others) / SendAllMessage (self too); a
// member gets it when it is on this line, in the same world and within range
// (noRange: wherever it is on the line).
bool ObjectInterface::IsInTeam() { return !A->npc && A->team != 0; }
bool ObjectInterface::IsInTeamInstance() const { return world_instance_type(A->world) == 1; }
void ObjectInterface::TeamEnchant(AttackMSG& m, float range, bool excludeSelf, bool noRange) {
  ActiveImpl* att = A;
  if (att->npc || !att->team) return;
  buffs_translate_send(att, XID(), m);  // PlayerImpl::TranslateAttack(XID(-1))
  rideOffAttack(att, XID(), m);
  float r2 = range * range;
  std::vector<ActiveImpl*> to;
  for (auto& kv : g_actors) {
    ActiveImpl* t = kv.second;
    if (t->npc || t->team != att->team || t->dead) continue;
    if (t == att) {
      if (!excludeSelf) to.push_back(t);
      continue;
    }
    if (!noRange && (t->world != att->world || dist2(t->pos, att->pos) > r2)) continue;
    to.push_back(t);
  }
  LOGV("skillhost: %lld TeamEnchant skill %u -> %zu members\n", (long long)att->id.id, m.skill_id, to.size());
  for (auto t : to) postEnchant(att->id.id, att->pos, t, m);
}

static void applyRegion(const PendingRegion& r) {
  ActiveImpl* att = findID(r.attID);
  if (!att) att = subobj_find(r.attID);  // what lies on the ground: circles, walls, bullets
  if (!att) att = find(r.m.ainfo.attacker);  // it is gone, the hit is still on its way
  if (!att || att->world != r.world) return;
  Vector3 center = r.origin;
  if (r.shape == 1 && r.targetType == 1) {
    ActiveImpl* tgt = findID(r.targetID);
    if (!tgt || tgt->world != r.world) return;
    center = tgt->pos;
  }
  float r2 = r.radius * r.radius;
  auto inside = [&](ActiveImpl* t) -> bool {
    if (r.shape == 1) {
      return dist2(t->pos, center) <= r2;
    }
    if (r.shape == 2) {
      float tx = t->pos.x - r.origin.x, tz = t->pos.z - r.origin.z;
      float along = tx * r.p2.x + tz * r.p2.z;
      if (along < 0 || along > r.range) return false;
      float side = tx * r.p2.z - tz * r.p2.x;
      return std::fabs(side) <= r.radius;
    }
    float tx = t->pos.x - r.origin.x, tz = t->pos.z - r.origin.z;
    float l2 = tx * tx + tz * tz;
    if (l2 > r2) return false;
    if (l2 < 1e-6f) return true;
    return (tx * r.p2.x + tz * r.p2.z) / std::sqrt(l2) >= r.cosHalfAngle;
  };
  std::vector<ActiveImpl*> hit;
  for (auto& kv : g_actors) {
    ActiveImpl* t = kv.second;
    if (r.excludeSelf && t == att) continue;
    if (!canHit(att, t, r.affect) || !inside(t)) continue;
    hit.push_back(t);
    if (r.maxCount && hit.size() >= r.maxCount) break;
  }
  for (auto t : hit) postEnchant(r.attID, r.attPos, t, r.m);
}

static void dispatchRegion(ActiveImpl* att, PendingRegion& r, AttackMSG& m, int delay) {
  buffs_translate_send(att, XID(), m);
  rideOffAttack(att, XID(), m);
  r.attID = att->id.id;
  r.world = att->world;
  r.attPos = att->pos;
  r.m = m;
  int ticks = msToTicks(delay);
  if (ticks > 0 && ticks <= 0x13ff) {
    r.due = g_now + (uint64_t)ticks * 50;
    g_pendingRegions.push_back(r);
    return;
  }
  applyRegion(r);
}

void ObjectInterface::RegionEnchant1(RegionEnchant1Param& p, AttackMSG& m, int d) {  // sphere
  PendingRegion r{};
  r.shape = 1;
  r.origin = p.pos;
  r.radius = p.radius;
  r.targetType = p.target_type;
  r.targetID = p.target.id;
  r.maxCount = p.max_count;
  r.excludeSelf = p.exclude_self;
  r.affect = p.affect_type;
  dispatchRegion(A, r, m, d);
}
void ObjectInterface::RegionEnchant2(RegionEnchant2Param& p, AttackMSG& m, int d) {  // cylinder self -> pos
  Vector3 s = A->pos;
  float dx = p.pos.x - s.x, dz = p.pos.z - s.z;
  float len = std::sqrt(dx * dx + dz * dz);
  float range = p.range > 0 ? p.range : len;
  if (len > 1e-4f) { dx /= len; dz /= len; } else { dx = A->dirv.x; dz = A->dirv.z; }
  PendingRegion r{};
  r.shape = 2;
  r.origin = s;
  r.p2 = Vector3{dx, 0, dz};
  r.radius = p.radius;
  r.range = range;
  r.maxCount = p.max_count;
  r.excludeSelf = p.exclude_self;
  r.affect = p.affect_type;
  dispatchRegion(A, r, m, d);
}
void ObjectInterface::RegionEnchant3(RegionEnchant3Param& p, AttackMSG& m, int d) {  // cone from self to pos
  Vector3 s = A->pos;
  float dx = p.pos.x - s.x, dz = p.pos.z - s.z;
  float len = std::sqrt(dx * dx + dz * dz);
  if (len > 1e-4f) { dx /= len; dz /= len; } else { dx = A->dirv.x; dz = A->dirv.z; }
  PendingRegion r{};
  r.shape = 3;
  r.origin = s;
  r.p2 = Vector3{dx, 0, dz};
  r.radius = p.radius;
  r.cosHalfAngle = p.cos_half_angle;
  r.maxCount = p.max_count;
  r.excludeSelf = p.exclude_self;
  r.affect = p.affect_type;
  dispatchRegion(A, r, m, d);
}

static void onKilled(ActiveImpl* npc);  // reward part below

// NPCImpl::OnAttacked / OnHurt -> AddHurtEntry: a player's damage on an NPC
static void addHurt(ActiveImpl* t, const XID& att, int dmg) {
  if (!t->npc || dmg <= 0) return;
  ActiveImpl* a = find(att);
  if (a && a->npc && a->master && a->killToMaster) a = findID(a->master);  // link_kill_to_master
  if (!a || a->npc) return;
  ActiveImpl::Hurt& h = t->hurt[a->id.id];
  h.dmg += dmg;
  h.level = a->level();
  h.team = a->team;  // hurt_entry team id: team damage goes together
}

static void die(ActiveImpl* t, const XID& killer) {
  if (t->dead) return;
  if (!t->npc) {
    ActiveImpl* k = playerOf(find(killer));
    if (duel_death(t, k)) return sendHP(t, killer);
    pvp_death(t, k, g_pkFlag);
  }
  buffs_before_death(t);
  fury_gone(t);
  t->dead = true;
  t->hp() = 0;
  stopCast(t);
  clearQueued(t, 2);
  Out o;
  o.i64(t->id.id).i64(killer.id);
  sendFrame(0x84, o);
  if (t->npc) onKilled(t);
}

// gogs bosstune.go, not in gs: a hit above the limit of a monster takes 85 to
// 100 percent of the limit, so that the numbers over its head still differ.
static int capHit(const ActiveImpl* t, int dmg) {
  if (t->maxHit <= 0 || dmg <= t->maxHit) return dmg;
  return std::max(1, t->maxHit - rand() % (t->maxHit / 100 * 15 + 1));
}
// The hits of such a monster on a player, by the full HP of the player: strong
// and weak ones feel it alike. A tick of a buff only has the upper limit.
static int hitOnPlayer(const XID& att, ActiveImpl* t, int dmg, bool tick) {
  if (t->npc || dmg <= 0) return dmg;
  const ActiveImpl* a = find(att);
  if (!a || !a->npc) return dmg;
  double hp = t->maxHP();
  if (a->playerMin > 0 && !tick) dmg = std::max(dmg, (int)(hp * a->playerMin / 100));
  if (a->playerMax > 0) dmg = std::min(dmg, std::max(1, (int)(hp * a->playerMax / 100)));
  return dmg;
}

// ActiveImpl::BeAttacked (gs 0x51dc3a): be_attacked packet, damage, death
int ObjectInterface::DoDamage(const XID& att, const AttackMSG& m, int dmg, bool crit, int flags, const Vector3&, const Vector3&) {
  ActiveImpl* t = A;
  if (t->dead) return 0;
  XID realAtt = (att.type == XID_SUBOBJECT) ? m.ainfo.attacker : att;
  dmg = hitOnPlayer(realAtt, t, capHit(t, dmg), false);  // before the packet, the buffs, the guard bar and the ranking
  markCombat(t, realAtt);
  if (invulnerable(t) || (dmg <= 0 && (flags & 2))) {  // bubbles: 8 immune, 2 dodged
    int bubble = invulnerable(t) ? 8 : 2;
    buffs_be_attacked(t, realAtt, m.ainfo, 0, crit, m.attacker_mode, flags);
    SendFightBubble(m.ainfo.attacker.id, bubble);
    return 0;
  }
  if (g_pkFlag && !t->npc) pvp_hit(playerOf(find(realAtt)), t, true);
  buffs_be_attacked(t, realAtt, m.ainfo, dmg, crit, m.attacker_mode, flags);  // BuffMan::EF_BeAttacked
  rideOff(t);
  fury_attacked(t, realAtt, m, dmg);
  if (dmg > 0) {
    Out p;
    p.u16(45).i64(att.id).i64(t->id.id).i32(dmg).u16(m.skill_id).u8(m.skill_level).i32(flags).u8(m.attack_stage);
    for (int i = 0; i < 8; i++) p.f32(m.skill_modify[i]);
    sendS2C(S2C_AROUND, t->id, p);
    t->hp() -= dmg;
    if (t->hp() < 0) t->hp() = 0;
    fury_flush(t, false);
    sendHP(t, realAtt);
  }
  LOGV("skillhost: %lld hit by %lld skill %u dmg %d crit %d hp %d\n", (long long)t->id.id, (long long)att.id, m.skill_id, dmg, crit, t->hp());
  addHurt(t, realAtt, dmg);
  if (t->hp() == 0) die(t, realAtt);
  return dmg;
}
void ObjectInterface::DoEnchant(const XID&, const AttackMSG&, int, bool, char, int, const Vector3&) {}
static void applyHurt(ActiveImpl* t, const XID& att, const attacker_info_t& ainfo, int dmg, bool flag);
// ActiveImpl::BeHurt only posts the hurt (message 0x26). libskill leaves 1 HP
// of what it sees (SubHP), so two hurts of one skill kill only when the second
// one still sees the HP before the first: skill 1523, by which a control
// monster ends its instance, is two times 90 %.
void ObjectInterface::BeHurt(const XID& att, const attacker_info_t& ainfo, int dmg, bool flag, char) {
  if (A->dead || dmg <= 0 || invulnerable(A)) return;
  post_msg([to = A->id.id, att, ainfo, dmg, flag] {
    if (ActiveImpl* t = findID(to)) applyHurt(t, att, ainfo, dmg, flag);
  });
}
static void applyHurt(ActiveImpl* t, const XID& att, const attacker_info_t& ainfo, int dmg, bool flag) {
  if (t->dead || dmg <= 0 || invulnerable(t)) return;
  XID realAtt = (att.type == XID_SUBOBJECT) ? ainfo.attacker : att;
  dmg = hitOnPlayer(realAtt, t, capHit(t, dmg), true);
  markCombat(t, realAtt);
  fury_hurt(t, realAtt, ainfo, dmg);
  // PlayerDispatcher::be_hurt / NPCDispatcher::be_hurt (S2C 46 object_be_hurt):
  //   flag=1 -> S2C_SELF to attacking player with victim id ("you hurt target")
  //   flag=0 -> S2C_SELF to victim player with attacker id ("you were hurt")
  // Never S2C_AROUND: bystanders interpret flag=0 as damage on themselves.
  if (ActiveImpl* ap = playerOf(find(realAtt)); ap && ap != t) {
    Out pa;
    pa.u16(46).i64(t->id.id).i32(dmg).u8(1);
    sendS2C(S2C_SELF, ap->id, pa);
  }
  if (!t->npc) {
    Out pv;
    pv.u16(46).i64(att.id).i32(dmg).u8(0);
    sendS2C(S2C_SELF, t->id, pv);
  }
  t->hp() -= dmg;
  if (t->hp() < 0) t->hp() = 0;
  fury_flush(t, false);
  sendHP(t, realAtt);
  addHurt(t, realAtt, dmg);
  if (t->hp() == 0) {  // a buff of an earlier hit carries its flag
    bool was = g_pkFlag;
    g_pkFlag = was || flag;
    die(t, realAtt);
    g_pkFlag = was;
  }
}
void ObjectInterface::SendPerformSkill(unsigned short skill, unsigned char lvl, unsigned char stage, unsigned short ptime,
                                       unsigned char byServer, unsigned char flag, unsigned short, const XID* targets,
                                       unsigned short faceDir, unsigned char cycle, unsigned short charge, unsigned short chargeMax,
                                       const Vector3& pos2, float* act, int n) {
  // Make<object_perform_skill>
  Out p;
  p.u16(42).i64(A->id.id).u16(skill).u8(lvl).u8(stage).u16(ptime).u8(byServer).u8(flag);
  p.i64(targets ? targets->id : 0);
  if (flag & 2) {
    Vector3 sp = A->pos;
    if (!A->npc && world_is_start_solid(A->world, sp)) world_snap_ground(A->world, sp);
    p.vec(sp);
  }
  if (flag & 4) p.u16(faceDir);
  if (flag & 8) p.u8(cycle);
  if (flag & 0x10) p.u16(charge).u16(chargeMax);
  if (flag & 0x20) p.vec(pos2);
  for (int i = 0; i < n; i++) p.f32(act[i]);
  sendS2C(S2C_AROUND, A->id, p);
}
void ObjectInterface::EnterCombatStateWhileAttack(const XID&) {}
void ObjectInterface::EnterCombatStateWhileBeAttack(const XID&) {}

// ------------------------------------------------------------------ casting (SkillSession)
static void sendCastError(ActiveImpl* a, const SKILL::Data& d, int r) {
  if (a->npc) return;
  Out p;
  p.u16(48).u16((uint16_t)d.id).u8((uint8_t)d.level).u8((uint8_t)r);  // can_not_cast_skill
  sendS2C(S2C_SELF, a->id, p);
}

static void endCast(ActiveImpl* a, bool interrupted = false, uint8_t reason = 0);

// PlayerTemplate::GetSkillType (gs 0x521c4d): PT + 3632 is skillid_type_map, default 4.
static int getSkillType(uint16_t id) {
  const auto& m = *(const std::map<unsigned short, int>*)(PT + 3632);
  auto it = m.find(id);
  return it != m.end() ? it->second : 4;
}
// SkillSession::Mutable + ActiveImpl::ComparePriority (gs 0x5371de, 0x51d108):
// channel skills and normal attacks (type 10) yield immediately to active skills (type <= 3).
static bool canInterruptCast(uint16_t curSkill, uint16_t nextSkill) {
  if (UESKILL::SkillInterface::IsChannel((int)curSkill)) return true;
  return getSkillType(curSkill) == 10 && getSkillType(nextSkill) <= 3;
}

static void runOnce(ActiveImpl* a) {
  Cast& c = a->cast;
  ObjectInterface oi(a);
  int x = -1, y = -1;
  char r = a->skill.Run(c.d, oi, x, y);
  LOGV("skillhost: %lld Run skill %u -> %d (%d,%d)\n", (long long)a->id.id, c.d.id, r, x, y);
  if (!c.on) return;  // died or silenced meanwhile
  if (r == 1) {       // SkillSession::RepeatSession: repeat after x ms, update next from y
    int xTicks = (int)(((float)x + 49.0f) * 0.02f + 0.5f);
    if (xTicks < 1) xTicks = 1;
    c.period = xTicks * 50;
    c.due = g_now + (uint64_t)c.period;
    c.next = y > 0 ? msToTickMs(y) : 0;
    return;
  }
  if (r == 0 && c.next > 0) {  // session timer still runs; update next from y (gs 0x537574)
    c.next = y > 0 ? msToTickMs(y) : 0;
    return;
  }
  endCast(a, r == 2, 0);
}

static int startCast(ActiveImpl* a, SKILL::Data d) {
  if (a->dead) {
    sendCastError(a, d, 2);
    return -1;
  }
  if (a->cast.on) {  // SkillSession::GetExclusiveMask replaces queued skill; Mutable interrupts immediately
    clearQueued(a, 2);
    if (!a->npc && canInterruptCast((uint16_t)a->cast.d.id, (uint16_t)d.id)) {
      stopCast(a, true, 0);
    } else {
      a->queued.push_back(d);
      return 0;
    }
  }
  ObjectInterface oi(a);
  char r = a->skill.PrepareSkill(d, oi);
  int x = 0, y = 0;
  if (r == 0) r = a->skill.StartSkill(d, oi, x, y);
  LOGV("skillhost: %lld cast %u lvl %d -> %d (%d,%d)\n", (long long)a->id.id, d.id, d.level, r, x, y);
  if (r != 0) {
    sendCastError(a, d, r);
    return r;
  }
  Cast& c = a->cast;
  c.on = true;
  c.d = d;
  if (x < 50) {  // SkillSession: shorter than a tick runs at once
    c.next = 0;
    runOnce(a);
    if (c.on) endCast(a);
    return 0;
  }
  int xMs = msToTickMs(x);
  if (xMs < 50) xMs = 50;
  c.due = g_now + (uint64_t)xMs;
  c.next = y > 0 ? msToTickMs(y) : 0;
  c.period = xMs;
  return 0;
}

// SkillSession::EndSession: SkillInterface::OnSkillEnd(oi, true) undoes what
// the performs changed (Skill::OnPerformEnd: the speed while casting, immune
// mask), whether the skill ran out or was cut (death, silent / idle seal).
void stopCast(ActiveImpl* a, bool interrupted, uint8_t reason) {
  if (!a->cast.on) return;
  uint16_t skill = (uint16_t)a->cast.d.id;
  a->cast.on = false;
  ObjectInterface oi(a);
  a->skill.OnSkillEnd(oi, true);
  if (!a->quiet) {
    // SkillSession::EndSession: skill_interrupted (43) or stop_skill (44)
    Out p;
    p.u16(interrupted ? 43 : 44).i64(a->id.id).u16(skill).u8(reason);
    sendS2C(S2C_AROUND, a->id, p);
  }
  qte_skill_end(a, skill);
}

static void endCast(ActiveImpl* a, bool interrupted, uint8_t reason) {
  stopCast(a, interrupted, reason);
  if (!a->queued.empty()) {
    SKILL::Data d = a->queued.front();
    a->queued.pop_front();
    startCast(a, d);
  }
}

static void tickCasts() {
  std::vector<ActiveImpl*> due;
  for (auto& kv : g_actors)
    if (kv.second->cast.on && kv.second->cast.due <= g_now) due.push_back(kv.second);
  for (auto a : due) {
    if (!a->cast.on) continue;
    Cast& c = a->cast;
    // SkillSession::OnTimer
    if (c.next > 0) {
      c.period = c.next;
      c.next = 1000;
    } else {
      c.next = 0;
    }
    c.due = g_now + (c.period > 0 ? c.period : 50);
    runOnce(a);
  }
  for (auto it = g_pending.begin(); it != g_pending.end();) {
    if (it->due <= g_now) {
      Pending p = *it;
      it = g_pending.erase(it);
      if (ActiveImpl* t = findID(p.target)) postEnchant(p.attacker, p.pos, t, p.m);
    } else {
      ++it;
    }
  }
  for (size_t i = 0; i < g_pendingRegions.size();) {
    if (g_pendingRegions[i].due <= g_now) {
      PendingRegion r = g_pendingRegions[i];
      g_pendingRegions[i] = g_pendingRegions.back();
      g_pendingRegions.pop_back();
      applyRegion(r);
    } else {
      ++i;
    }
  }
}

// ------------------------------------------------------------------ requests
struct In {
  const unsigned char* p;
  size_t n, off = 0;
  bool bad = false;
  In(const unsigned char* d, size_t l) : p(d), n(l) {}
  template <class T> T get() {
    T v{};
    if (off + sizeof(T) > n) { bad = true; return v; }
    memcpy(&v, p + off, sizeof(T));
    off += sizeof(T);
    return v;
  }
  Vector3 vec() { Vector3 v; v.x = get<float>(); v.y = get<float>(); v.z = get<float>(); return v; }
  const unsigned char* bytes(size_t l) {
    if (off + l > n) { bad = true; return nullptr; }
    const unsigned char* r = p + off;
    off += l;
    return r;
  }
};

static bool g_inited = false;

// item on the wire: i32 tid, location, index, count, mall, max, i64 guid,
// i32 proc, expire, client size, u32 data length, data (GDB::itemdata)
static ItemRec getItem(In& in) {
  ItemRec r;
  r.tid = in.get<uint32_t>();
  r.location = in.get<int32_t>(); r.index = in.get<int32_t>(); r.count = in.get<int32_t>();
  r.mall = in.get<int32_t>(); r.max = in.get<int32_t>(); r.guid = in.get<int64_t>();
  r.proc = in.get<int32_t>(); r.expire = in.get<int32_t>(); r.clientSize = in.get<int32_t>();
  uint32_t n = in.get<uint32_t>();
  const unsigned char* d = in.bytes(n);
  if (d) r.data.assign(d, d + n);
  return r;
}
static void putItem(Out& o, const ItemRec& r) {
  o.u32(r.tid).i32(r.location).i32(r.index).i32(r.count).i32(r.mall).i32(r.max).i64(r.guid);
  o.i32(r.proc).i32(r.expire).i32(r.clientSize).u32((uint32_t)r.data.size()).raw(r.data.data(), r.data.size());
}
// 0x8C: the player's properties (extend_prop _cur_prop, 364 bytes, for
// self_get_property) and the equipment crc (player_info equipCRC).
void sendFullProps(ActiveImpl* a) {
  Out o;
  o.i64(a->id.id).u16(a->eq ? items_equip_crc(a->eq, nullptr) : 0).raw(a->cur(), 364);
  sendFrame(0x8C, o);
}

// ------------------------------------------------------------------ reward
// Experience and drop for a kill, as gs NPCImpl::OnDeath -> DispatchExp /
// DropReward for players without a team (gogs has no teams). gs tables come
// from the gs image (reward.cpp); without them kills give nothing.

// 0x8D: {i64 role, i32 gained, u8 exp type (0 exp, 1 stored exp), f32 x, f32 z,
// i64 exp, i64 stored exp, u8 level, u8 levelled up}. gogs sends receive_exp,
// then player_exp, or level_up; after a level up 0x85 and 0x8C follow.
// Tail (optional for gogs): u8 receive_exp reason (2 kill, 4 task), i32 param (task id).
static std::set<int64_t> g_taskLevelUps;  // OnTaskPlayerLevelUp after the current call
static void sendExp(ActiveImpl* a, int64_t gained, int type, const Vector3& pos, bool up, int reason = 2, int param = 0) {
  Out o;
  o.i64(a->id.id).i32((int32_t)gained).u8((uint8_t)type).f32(pos.x).f32(pos.z);
  o.i64(a->exp()).i64(a->exp2()).u8(a->level()).u8(up ? 1 : 0);
  o.u8((uint8_t)reason).i32(param);
  sendFrame(0x8D, o);
  if (up) g_taskLevelUps.insert(a->id.id);
}

// PlayerImpl::IncExp2: stored experience
static void incExp2(ActiveImpl* a, int64_t n, const Vector3& pos, int reason = 2, int param = 0) {
  if (n <= 0) return;
  a->exp2() += n;
  sendExp(a, n, 1, pos, false, reason, param);
}

// PlayerImpl::LevelUp(false): one level when the experience is there.
static bool levelUp(ActiveImpl* a) {
  int lvl = a->level();
  if (lvl >= rw_max_open_level()) return false;
  if (rw_level_limit() && lvl >= rw_level_limit()) return false;
  int64_t need = rw_lvlup_exp(lvl);
  if (a->exp() < need) return false;
  if (rw_lvlup_skill_exp(lvl) > 0) return false;  // SkillInterface::GetExpenditure is 0 in gs
  if (a->prof() > 31 || lvl == 0 || lvl >= 200) return false;  // PlayerTemplate::_LevelUp
  a->exp() -= need;
  a->level() = (unsigned char)(lvl + 1);
  int fv = 0;
  g_buildPlayer(buildPT(), a->prof(), a->level(), a->base(), &fv);  // _BuildPlayerProp (base properties)
  if (!a->dead) {  // SetHP(GetMaxHP()) / SetMP before property_policy::UpdatePlayer, as gs
    a->hp() = a->maxHP();
    a->mp() = a->maxMP();
  }
  updateProps(a);
  LOGI("skillhost: player %lld level up to %d\n", (long long)a->id.id, a->level());
  return true;
}

// PlayerImpl::IncExp(exp, reason 2 = kill): with the buffs for exp and the
// bonus for the level of the server (stage false: it is in already). The double
// exp of an hour is not there (the client does not have it any more).
static void incExp(ActiveImpl* a, int64_t exp, const Vector3& pos, int reason = 2, int param = 0, bool stage = true) {
  // reward_ready() resolves the gs level tables on first use: a quest exp
  // award before the first kill came here with them unresolved (crash)
  if (exp <= 0 || !reward_ready()) return;
  if (a->expBuffs != 0) exp = (int64_t)((float)exp * (1.f + a->expBuffs));
  if (stage && reason != 0x16 && reason != 0x1a && a->stageBonus > 0 && a->level() >= a->stageFrom && a->level() <= a->stageTo)
    exp = (int64_t)((float)exp * (1.f + a->stageBonus));
  if (exp <= 0) return;
  if (reason == 2 && a->war.owner > 0) exp = (int64_t)((a->war.owner + 1.f) * (float)exp);  // the map of his guild
  int lvl = a->level();
  int64_t need = rw_lvlup_exp(lvl);
  int maxOpen = rw_max_open_level();
  if (lvl >= maxOpen && a->exp() >= need) {
    incExp2(a, (int64_t)((float)exp * 1.0f), pos, reason, param);  // * _exp2_inc_ratio (1.0)
    return;
  }
  int64_t over = 0;
  if (lvl == maxOpen && a->exp() + exp >= need) {
    over = a->exp() + exp - need;
    exp = need - a->exp();
  }
  a->exp() += exp;
  bool up = a->exp() >= need && levelUp(a);
  sendExp(a, exp, 0, pos, up, reason, param);
  if (up) {
    sendProps(a);
    sendFullProps(a);
  }
  if (over > 0) incExp2(a, (int64_t)((float)over * 1.0f), pos, reason, param);
}

// 0x8E: {i64 npc, i64 owner, i32 world, f32 x, y, z, f32 body, u16 n, n x {u32
// money, u8 delay}, u16 n, n x {u8 quality, u8 delay, item}}: the matters
// gogs puts around the corpse; the owner picks each up after its delay.
// The drop tables of the oracle maze's monster (DropMananger::PlayerItemMatter,
// IsApocalypseInstance); apocalypse_maze_drop tells the client each of them
// (CreateItemMatter). gs leaves a player in a team without these: done for both.
static void mazeDrop(ActiveImpl* npc, ActiveImpl* p, int difficulty, Drop& d) {
  std::vector<std::pair<int, int>> got;
  rw_table_drop(world_boss_drops(npc->world), p->prof(), difficulty, d, got);
  for (auto& g : got) {
    Out o;
    o.u16(379).i32(g.first).i32(g.second);  // apocalypse_maze_drop
    sendS2C(S2C_SELF, p->id, o);
  }
}

static void sendDrop(ActiveImpl* npc, int64_t owner, const Drop& d) {
  Out o;
  o.i64(npc->id.id).i64(owner).i32(npc->world).vec(npc->pos).f32(npc->body);
  o.u16((uint16_t)d.money.size());
  for (int64_t m : d.money) o.u32((uint32_t)m).u8((uint8_t)d.moneyDelay);
  o.u16((uint16_t)d.items.size());
  for (auto& it : d.items) {
    o.u8((uint8_t)it.quality).u8((uint8_t)it.delay);
    putItem(o, it.item);
  }
  sendFrame(0x8E, o);
}

// 0x14 {i64 mine, i64 owner, i32 world, f32 x, y, z, u8 n, n x u32 drop table,
// u8 m, m x {i32 item, i32 count}: bound items on top}: MineMatterImpl::PlayerGatherMine; the items go back as a drop (0x8E, body 0).
static void opMineDrop(In& in) {
  int64_t mine = in.get<int64_t>(), owner = in.get<int64_t>();
  int world = in.get<int32_t>();
  Vector3 pos = in.vec();
  uint8_t n = in.get<uint8_t>();
  unsigned tables[8] = {};
  for (int i = 0; i < n && !in.bad; i++) {
    unsigned t = in.get<uint32_t>();
    if (i < 8) tables[i] = t;
  }
  std::vector<std::pair<int, int>> extra;
  for (int m = in.get<uint8_t>(); m > 0 && !in.bad; m--) {
    int tid = in.get<int32_t>();
    extra.push_back({tid, in.get<int32_t>()});
  }
  if (in.bad) { LOGI("skillhost: bad mine drop\n"); return; }
  Drop d;
  rw_mine_drop(tables, n < 8 ? n : 8, extra, d);
  if (d.items.empty()) return;
  Out o;
  o.i64(mine).i64(owner).i32(world).vec(pos).f32(0.f);
  o.u16(0);
  o.u16((uint16_t)d.items.size());
  for (auto& it : d.items) {
    o.u8((uint8_t)it.quality).u8((uint8_t)it.delay);
    putItem(o, it.item);
  }
  sendFrame(0x8E, o);
}

// Team::CollectDispatchList: the members of a team on the world of at (the dead
// NPC, or the miner) within team_share_distance of it, not dead.
static std::vector<ActiveImpl*> teamInReach(ActiveImpl* at, int64_t team, float r2) {
  std::vector<ActiveImpl*> out;
  for (auto& kv : g_actors) {
    ActiveImpl* p = kv.second;
    if (p->npc || p->team != team || p->dead || p->world != at->world) continue;
    if (dist2(p->pos, at->pos) <= r2) out.push_back(p);
  }
  return out;
}

// gogs bosstune.go, not in gs: the reward of a monster (op 0x34). best: the
// players with the largest entry, a team or one. Who hit it and is somewhere
// else now gets the items by mail (gogs matterExpire).
static void bossReward(ActiveImpl* npc, const std::map<int64_t, ActiveImpl::Hurt>& hurt, const std::vector<int64_t>& best) {
  const BossReward& r = *npc->reward;
  std::vector<int64_t> to;
  if (r.who == 0) {
    for (auto& kv : hurt)
      if (kv.second.dmg > 0 && kv.second.dmg * 100.0 >= (double)npc->maxHP() * r.minDamage) to.push_back(kv.first);
  } else {
    to = best;
  }
  if (to.empty()) return;
  std::map<int64_t, Drop> drops;
  for (auto& it : r.items) {
    if (r.who == 2) rw_boss_item(it, drops[to[rand() % to.size()]]);
    else for (int64_t id : to) rw_boss_item(it, drops[id]);
  }
  for (int64_t id : to) {
    Drop& d = drops[id];
    rw_boss_money(r.money, d);
    if (!d.money.empty() || !d.items.empty()) sendDrop(npc, id, d);
    ActiveImpl* p = findID(id);
    int64_t e = p && !p->npc && r.exp > 0 ? (int64_t)((double)rw_lvlup_exp(p->level()) * r.exp / 100) : 0;
    if (e > 0) incExp(p, e, npc->pos);
    LOGV("skillhost: npc %lld tid %d reward for %lld: %zu items, %lld exp\n", (long long)npc->id.id, npc->tid, (long long)id,
         d.items.size(), (long long)e);
  }
}

static void onKilled(ActiveImpl* npc) {
  if (npc->hurt.empty()) return;
  std::map<int64_t, ActiveImpl::Hurt> hurt;
  hurt.swap(npc->hurt);  // ClearDamageList
  if (!reward_ready()) return;
  // NPCImpl::DispatchExp: share by damage over max(total, max HP); the damage of
  // a team's members makes one entry; the largest entry (a player or a team)
  // owns the drop
  int64_t total = 0, top = -1, ownerTeam = 0;
  std::map<int64_t, int64_t> teams;  // team -> damage of its members
  for (auto& kv : hurt) {
    total += kv.second.dmg;
    if (kv.second.team) teams[kv.second.team] += kv.second.dmg;
  }
  // the player with the largest damage of its own, in a team or not
  // (DispatchExp's fourth argument): gets the kill for quests below
  int64_t best = 0, bestID = 0;
  for (auto& kv : hurt)
    if (kv.second.dmg > best) { best = kv.second.dmg; bestID = kv.first; }
  ActiveImpl* owner = nullptr;
  for (auto& kv : hurt) {
    if (kv.second.team) continue;
    ActiveImpl* p = findID(kv.first);
    if (p && !p->npc && kv.second.dmg > top) { top = kv.second.dmg; owner = p; }
  }
  for (auto& kv : teams)
    if (kv.second > top) { top = kv.second; owner = nullptr; ownerTeam = kv.first; }
  if (total < npc->maxHP()) total = npc->maxHP();
  double ratio = 1.0 / (double)total;
  int64_t npcExp = npc->exp() > 0 ? npc->exp() : 0;
  for (auto& kv : hurt) {
    if (kv.second.team) continue;
    ActiveImpl* p = findID(kv.first);
    if (!p || p->npc || p->world != npc->world) continue;
    int64_t e = npc->expMode == 2 ? npcExp : (int64_t)(npcExp * ratio * kv.second.dmg + 0.5);
    if (dist2(p->pos, npc->pos) > 3600.f) continue;  // PlayerImpl::MessageHandler MSG_EXP: 60 m
    // PlayerImpl::ReceiveExp(msg_exp_t): level punishment or the task exp factor
    if (npc->expMode == 2) e = (int64_t)(e * rw_task_exp_factor(p->level()) / 100.0f + 0.5f);
    else e = (int64_t)(e * rw_exp_punishment(p->level() - npc->level()) + 0.5f);
    LOGV("skillhost: player %lld gets %lld exp for %lld (dmg %lld of %lld)\n", (long long)p->id.id, (long long)e,
         (long long)npc->id.id, (long long)kv.second.dmg, (long long)total);
    incExp(p, e, npc->pos);
  }
  // a team entry: TeamManager -> DropMananger::ReceiveExp. The damage of its
  // members within reach counts; the exp goes to the members within reach
  // (DropMananger::DispatchExp, team exp msg 0x16)
  int mapTid = world_map_tid(npc->world);  // an instance copy has its own world key
  int difficulty = world_instance_difficulty(npc->world);
  bool teamInst = world_instance_type(npc->world) == 1;
  float share = rw_team_share_distance(mapTid), r2 = share * share;
  std::map<int64_t, std::vector<ActiveImpl*>> reach;
  for (auto& t : teams) {
    std::vector<ActiveImpl*>& mem = reach[t.first] = teamInReach(npc, t.first, r2);
    int64_t inDmg = 0;
    for (auto& kv : hurt) {
      if (kv.second.team != t.first) continue;
      ActiveImpl* p = findID(kv.first);
      if (p && !p->npc && p->world == npc->world && dist2(p->pos, npc->pos) <= r2) inDmg += kv.second.dmg;
    }
    if (inDmg <= 0 || mem.empty()) continue;
    float exp = (float)npcExp;
    if (inDmg < total && npc->expMode != 2) exp = (float)(int)(exp * ((float)inDmg / (float)total) + 0.5f);
    int n = (int)mem.size();
    int64_t each;
    if (npc->expMode == 1) each = (int)(exp * rw_team_exp_adjust(n) + 0.5f);
    else if (npc->expMode == 2) each = (int64_t)exp;
    else each = (int)(exp * rw_team_exp_adjust(n) / (float)n + 0.5f);
    for (ActiveImpl* p : mem) {
      // PlayerImpl::MessageHandler team exp: the task exp factor or the level
      // punishment (no rounding here), then OnTaskTeamKillMonster
      int64_t e = each;
      if (npc->expMode == 2) e = (int64_t)(e * rw_task_exp_factor(p->level()) / 100.0f + 0.5f);
      else e = (int64_t)(e * rw_exp_punishment(p->level() - npc->level()));
      LOGV("skillhost: team %lld member %lld gets %lld exp for %lld (%d members, team dmg %lld of %lld, npc exp %lld mode %d, adjust %g)\n",
           (long long)t.first, (long long)p->id.id, (long long)e, (long long)npc->id.id, n, (long long)inDmg,
           (long long)total, (long long)npcExp, npc->expMode, rw_team_exp_adjust(n));
      incExp(p, e, npc->pos);
      if (npc->monster && npc->level() > 0 && tasks_has(p->id.id)) {
        uint32_t args[2] = {(uint32_t)npc->tid, (uint32_t)npc->level()};
        tasks_event_last(p->id.id, TEV_TEAM_KILL, (const unsigned char*)args, sizeof args);
      }
    }
  }
  // NPCImpl::OnDeath msg 0x29 -> OnTaskKillMonster(tid, level). In a team it
  // counts only for the quests without the team flag (libtask), so a kill is
  // never counted twice with TEV_TEAM_KILL.
  ActiveImpl* killer = findID(bestID);
  if (killer && !killer->npc && npc->monster && tasks_has(killer->id.id)) {
    uint32_t args[2] = {(uint32_t)npc->tid, (uint32_t)npc->level()};
    tasks_event_last(killer->id.id, TEV_KILL, (const unsigned char*)args, sizeof args);
  }
  if (!npc->monster) return;
  if (npc->reward) {
    std::vector<int64_t> best;
    if (ownerTeam) for (ActiveImpl* p : reach[ownerTeam]) best.push_back(p->id.id);
    else if (owner) best.push_back(owner->id.id);
    bossReward(npc, hurt, best);
    if (!npc->reward->ownDrop) return;
  }
  if (ownerTeam) {
    // NPCImpl::DropReward to the team -> DropMananger::GenerateRewardForTeam
    std::vector<TeamMember> tm;
    for (ActiveImpl* p : reach[ownerTeam]) tm.push_back(TeamMember{p->id.id, p->level(), p->prof(), p->war.owner});
    std::map<int64_t, Drop> drops;
    rw_team_drop(npc->tid, npc->level(), rw_unique_world(mapTid), difficulty, teamInst, tm, drops);
    if (!world_boss_drops(npc->world).empty())
      for (ActiveImpl* p : reach[ownerTeam]) mazeDrop(npc, p, difficulty, drops[p->id.id]);
    for (auto& kv : drops) {
      ActiveImpl* p = findID(kv.first);
      if (p && (!kv.second.money.empty() || !kv.second.items.empty())) sendDrop(npc, p->id.id, kv.second);
      LOGV("skillhost: npc %lld tid %d drops %zu money, %zu items for team %lld member %lld\n", (long long)npc->id.id,
           npc->tid, kv.second.money.size(), kv.second.items.size(), (long long)ownerTeam, (long long)kv.first);
    }
    return;
  }
  // NPCImpl::DropReward -> DropMananger::GenerateRewardForPlayer
  if (!owner) return;
  Drop d;
  rw_drop(npc->tid, hurt[owner->id.id].level ? hurt[owner->id.id].level : owner->level(), owner->prof(),
          difficulty, teamInst, owner->war.owner, d);
  mazeDrop(npc, owner, difficulty, d);
  if (!d.money.empty() || !d.items.empty()) sendDrop(npc, owner->id.id, d);
  LOGV("skillhost: npc %lld tid %d drops %zu money, %zu items for %lld\n", (long long)npc->id.id, npc->tid, d.money.size(),
       d.items.size(), (long long)owner->id.id);
}

static void setDir(ActiveImpl* a, unsigned char dir) {
  a->dir = dir;
  float ang = dir * (float)M_PI / 128.f;
  a->dirv = Vector3{std::cos(ang), 0, std::sin(ang)};
}

static void opHello(In& in) {
  uint32_t ver = in.get<uint32_t>();
  int n = in.get<uint8_t>();
  if (!g_inited) {
    initPTContainers();
    for (int i = 0; i < n && !in.bad; i++) {
      int prof = in.get<uint8_t>();
      uint16_t len = in.get<uint16_t>();
      const unsigned char* d = in.bytes(len);
      if (d && prof > 0 && prof < 32) memcpy(PT + kProfData + prof * kProfSize, d, std::min<int>(len, kProfSize));
    }
    if (copyGsPT()) LOGI("skillhost: libskill reads the gs PlayerTemplate\n");
    g_inited = UESKILL::SkillInterface::Init();
    LOGI("skillhost: proto %u, %d professions, libskill Init = %d\n", ver, n, g_inited);
  }
  Out o;
  o.u8(g_inited ? 1 : 0);
  sendFrame(0x81, o);
}

static void sendSkillData(ActiveImpl* a) {
  base_wrapper w;
  a->skill.SaveForClient(w);
  Out p;
  p.u16(40).raw(w.buf.data(), w.buf.size());  // Make<skill_data>: header + SaveForClient bytes
  sendS2C(S2C_SELF, a->id, p);
  // UEHostUserSkill.InitSkillMap clears mLearnedSkillDic; replay active extra skills.
  for (const auto& kv : a->extraSkills) {
    if (kv.second > 0) {
      Out ep;
      ep.u16(52).u16(kv.first).u8(kv.second);
      sendS2C(S2C_SELF, a->id, ep);
    }
  }
}

// Properties of the progression systems (mounts, wings, servants, runes,
// ranks ...), worked out by growthhost: u16 n, n x {u16 offset in active_prop,
// u32 value}: an int to add, or a float at the offsets of growFloat. What was
// added before is taken off first.
static bool growFloat(int off) {
  if (off >= 768 && off < 1920) {  // enh_param x3
    switch ((off - 768) % 384) {
      case 212: case 216: case 220: case 224: case 228: case 280: case 288: case 296: case 320: case 328: case 376: case 380: return true;
    }
    return false;
  }
  if (off < 4160) return (off - 1920) % 280 == 208;  // scale_enh_param x8: walk_speed
  return (off >= 4656 && off < 4788) || off == 4796;
}
static void growAdd(ActiveImpl* a, int sign) {
  for (auto& g : a->grow) {
    if (g.first < 768 || g.first > 4796) continue;
    if (growFloat(g.first)) {
      float f;
      memcpy(&f, &g.second, 4);
      *(float*)(a->prop + g.first) += sign * f;
    } else {
      *(int*)(a->prop + g.first) += sign * (int)g.second;
    }
  }
}
static void setGrow(ActiveImpl* a, In& in) {
  int n = in.get<uint16_t>();
  std::vector<std::pair<uint16_t, uint32_t>> l;
  for (int i = 0; i < n && !in.bad; i++) {
    uint16_t off = in.get<uint16_t>();
    uint32_t v = in.get<uint32_t>();
    l.push_back({off, v});
  }
  if (!in.bad && in.off + 3 <= in.n) {  // the guild (gogs league.go)
    a->leagueRank = in.get<uint8_t>();
    a->leagueSkillMax = in.get<uint8_t>();
    a->leagueOwner = in.get<uint8_t>() != 0;
  }
  if (!in.bad && in.off + 20 <= in.n)  // gogs blood_skill.go
    for (int& v : a->bloodPlus) v = in.get<int32_t>();
  if (!in.bad && in.off + 6 <= in.n) {  // the level of the server (gogs top_title.go)
    a->stageFrom = in.get<uint8_t>();
    a->stageTo = in.get<uint8_t>();
    a->stageBonus = in.get<float>();
  }
  if (in.bad) return;
  growAdd(a, -1);
  a->grow = l;
  growAdd(a, 1);
}

// 0x1F: a progression command changed the player: {i64 role, u8 what (1: the
// equipment follows as in ADD_PLAYER), u16 n, n x {u16 offset, u32 value}}.
static void opGrowth(In& in) {
  int64_t id = in.get<int64_t>();
  uint8_t what = in.get<uint8_t>();
  ActiveImpl* a = findID(id);
  if (what & 1) {
    in.get<uint8_t>();  // female: as it was
    int n = in.get<uint16_t>();
    std::vector<ItemRec> equipment;
    for (int i = 0; i < n && !in.bad; i++) equipment.push_back(getItem(in));
    if (!in.bad && a && !a->npc && a->eq) items_reload(a->eq, a->prop, equipment);
  }
  if (in.bad || !a || a->npc) return;
  setGrow(a, in);
  updateProps(a);
  sendProps(a);
  sendFullProps(a);
}

// The guild of the end of a setGrow part: the passive skills ask for it while
// they are loaded, before setGrow.
static void peekLeague(ActiveImpl* a, In in) {
  int n = in.get<uint16_t>();
  if (in.bad || !in.bytes(n * 6u) || in.off + 3 > in.n) return;
  a->leagueRank = in.get<uint8_t>();
  a->leagueSkillMax = in.get<uint8_t>();
  a->leagueOwner = in.get<uint8_t>() != 0;
}

// ActiveImpl::ActiveImpl: the share of a buff's time that stays, by kind of buff
// (+0x137c, 32 floats); with 0 every stun or slow is over after a second
static void freshProps(ActiveImpl* a) {
  for (int i = 0; i < 32; i++) a->gsf<float>(0x137c + 4 * i) = 1.f;
}
static void opAddPlayer(In& in) {
  int64_t id = in.get<int64_t>();
  int world = in.get<int32_t>();
  Vector3 pos = in.vec();
  unsigned char dir = in.get<uint8_t>();
  int prof = in.get<uint8_t>(), level = in.get<uint8_t>();
  int hp = in.get<int32_t>(), mp = in.get<int32_t>();
  uint32_t len = in.get<uint32_t>();
  const unsigned char* sk = in.bytes(len);
  // optional tail: u8 female, u16 n, n equipment items
  bool female = false, haveEq = false;
  std::vector<ItemRec> equipment;
  if (!in.bad && in.off + 3 <= in.n) {
    haveEq = true;
    female = in.get<uint8_t>() != 0;
    int n = in.get<uint16_t>();
    for (int i = 0; i < n && !in.bad; i++) equipment.push_back(getItem(in));
  }
  // optional tail after the equipment: i64 exp, i64 stored exp (reward)
  int64_t exp = 0, exp2 = 0;
  if (!in.bad && in.off + 16 <= in.n) { exp = in.get<int64_t>(); exp2 = in.get<int64_t>(); }
  // optional tail after exp: u32 n, n bytes RoleDetail.BuffData (BuffMan::Save)
  const unsigned char* bd = nullptr;
  uint32_t bdLen = 0;
  if (!in.bad && in.off + 4 <= in.n) { bdLen = in.get<uint32_t>(); bd = in.bytes(bdLen); }
  // optional tail after BuffData: u8 RoleDetail.Branch (active_prop::SetBranch)
  int branch = 0;
  if (!in.bad && in.off + 1 <= in.n) branch = in.get<uint8_t>();
  // optional tail after the branch: the progression systems (setGrow)
  if (in.bad || !g_inited) return;
  ActiveImpl::Pk pk;
  if (ActiveImpl* old = findID(id)) pk = old->pk;  // added again: the marks and the protection stay
  delActor(id);
  ActiveImpl* a = new ActiveImpl();
  a->pk = pk;
  if (in.off + 2 <= in.n) peekLeague(a, in);
  a->id = XID(XID_PLAYER, id);
  a->world = world; a->pos = pos; setDir(a, dir);
  a->level() = level; a->prof() = prof;
  a->prop[2] = (unsigned char)branch;
  a->exp() = exp; a->exp2() = exp2;
  int fv = 0;
  g_buildPlayer(buildPT(), prof, level, a->base(), &fv);  // PlayerTemplate::_BuildPlayerProp
  freshProps(a);
  *(float*)(a->prop + 4804) = 20.f;  // _max_run_speed
  *(float*)(a->prop + 4808) = 0.f;   // _min_run_speed
  updateProps(a);
  g_actors[id] = a;
  ObjectInterface oi(a);
  bool loaded = false;
  if (len > 0) {
    base_wrapper w;
    w.buf.assign(sk, sk + len);
    try {
      a->skill.Load(oi, w);
      loaded = true;
    } catch (...) {
      LOGI("skillhost: player %lld: skill data (%u bytes) failed to load\n", (long long)id, len);
    }
  }
  if (!loaded) a->skill.LoadInnateSkills(oi);
  {
    ObjectInterface quiet(a);  // InitSkillData: the passive skills take effect
    quiet._ignore_flag = true;
    a->skill.EventReset(quiet);
  }
  // PlayerImpl::Load: InitSkillData, then RefreshEquipment (the skill addons
  // of the equipment go to the skills just loaded)
  if (haveEq && items_ready()) {
    a->eq = items_new(female, a);
    items_load(a->eq, a->prop, equipment);  // PlayerImpl: Inventory load + RefreshEquipment
  }
  if (in.off + 2 <= in.n) setGrow(a, in);
  updateProps(a);
  a->hp() = hp > 0 ? hp : a->maxHP();
  if (hp < 0) { a->hp() = 0; a->dead = true; }  // re-registered while dead
  a->mp() = mp > 0 ? mp : a->maxMP();
  updateProps(a);
  fury_add(a);
  learn_mark_saved(a);                   // the skills as gogs has them (0x96 when they change)
  if (bdLen) {
    buffs_load(a, bd, bdLen);  // user_enter_world: BuffMan::Load after the skills
    buffs_enter_map(a, world_map_tid(a->world), false);
  }
  a->buffSaveDirty = true;               // gogs gets the buff set (0x93) on the next flush
  LOGI("skillhost: player %lld prof %d level %d hp %d/%d dmg %d-%d skills %u bytes\n", (long long)id, prof, level, a->hp(),
       a->maxHP(), a->cur()[236 / 4], a->cur()[240 / 4], len);
  sendProps(a);
  if (haveEq) sendFullProps(a);
  sendSkillData(a);
}

// Skill addons of the equipment (items.cpp) on the player's own skills:
// what enhance_skill_addon / enhance_skill_learn_addon do on the gs imp.
void host_equip_skill(void* owner, int op, int skill, bool skip) {
  ActiveImpl* a = (ActiveImpl*)owner;
  if (!actor_ours(a) || a->npc) return;
  ObjectInterface oi(a);
  oi._skip_flag = skip;
  int r = 0;
  switch (op) {
    case 0: r = a->skill.Upgrade(skill, 1, oi); break;
    case 1: r = a->skill.Degrade(skill, 1, oi); break;
    case 2: r = a->skill.InsertSkill((uint16_t)skill, 1, oi, (SKILL_MASK)2); break;
    case 3: r = a->skill.RemoveSkill((uint16_t)skill, oi); break;
  }
  static const char* names[] = {"upgrade", "degrade", "insert", "remove"};
  LOGV("skillhost: %lld equipment skill %s %d -> %d\n", (long long)a->id.id, names[op & 3], skill, r);
}
// PlayerDispatcher::player_extra_skill {u16 skill, u8 level} (InsertSkill /
// RemoveSkill). Also while the player is added: as in gs (PlayerImpl::Load),
// the skills of the equipment reach the client only this way, skill_data
// (SaveForClient) leaves them out.
void ObjectInterface::SendClientExtraSkill(int skill, int level) {
  if (!actor_ours(A) || A->npc) return;
  if (level > 0) A->extraSkills[(uint16_t)skill] = (uint8_t)level;
  else A->extraSkills.erase((uint16_t)skill);
  Out p;
  p.u16(52).u16((uint16_t)skill).u8((uint8_t)(level > 0 ? level : 0));
  sendS2C(S2C_SELF, A->id, p);
}

// 0x0C: PlayerImpl::CmdEquipItem(inv, eq) after gogs checked the slots and
// the player state: {i64 role, u16 inv, u16 eq, item} -> 0x8B {i64 role, u16
// inv, u16 eq, i32 ret (0 done, -1 no gs item system, else the gs error),
// u8 bound, u16 equipment crc, item now equipped, item now in the bag}, then
// 0x85 and 0x8C with the new properties.
static void opEquip(In& in) {
  int64_t id = in.get<int64_t>();
  int inv = in.get<uint16_t>(), eqIdx = in.get<uint16_t>();
  ItemRec item = getItem(in);
  if (in.bad) return;
  ActiveImpl* a = findID(id);
  EquipResult r;
  r.ret = 0x29;
  if (a && !a->npc && a->eq) r = items_equip(a->eq, a->prop, item, inv, eqIdx);
  else if (a && !a->npc) r.ret = -1;  // no gs item system: gogs swaps by itself
  Out o;
  o.i64(id).u16((uint16_t)inv).u16((uint16_t)eqIdx).i32(r.ret).u8(r.bound ? 1 : 0);
  o.u16(r.ret == 0 ? items_equip_crc(a->eq, nullptr) : 0);  // PlayerImpl::CalcEquipmentInfo
  putItem(o, r.equipped);
  putItem(o, r.unequipped);
  sendFrame(0x8B, o);
  if (r.ret == 0) {
    updateProps(a);  // property_policy::UpdatePlayer (RefreshEquipment(true, ...))
    LOGI("skillhost: player %lld equips %u in slot %d: hp %d/%d dmg %d-%d\n", (long long)id, r.equipped.tid, eqIdx, a->hp(),
         a->maxHP(), a->cur()[236 / 4], a->cur()[240 / 4]);
    sendProps(a);
    sendFullProps(a);
  }
}

// gs ModifyPropFromMaster (0x5ba9cc..0x5bad9e): copies selected fields from
// master->cur() (+0x2dc) into both npc->base() (+0x170) and npc->cur() (+0x2dc).
static void applySummonInherit(ActiveImpl* npc, ActiveImpl* master, uint32_t mask) {
  if (!npc || !master || !mask) return;
  const unsigned char* mc = (const unsigned char*)master->cur();
  unsigned char* nb = (unsigned char*)npc->base();
  unsigned char* nc = (unsigned char*)npc->cur();
  auto copyN = [&](int off, size_t n) {
    memcpy(nb + off, mc + off, n);
    memcpy(nc + off, mc + off, n);
  };
  if (mask & 0x00001) copyN(0xe4, 4);
  if (mask & 0x00002) copyN(0xe8, 4);
  if (mask & 0x00004) copyN(0x114, 4);
  if (mask & 0x00008) copyN(0x118, 4);
  if (mask & 0x00010) copyN(0xec, 4);
  if (mask & 0x00020) copyN(0xf0, 4);
  if (mask & 0x00040) copyN(0xf4, 4);
  if (mask & 0x00080) {
    copyN(0x00, 4);
    npc->hp() = npc->maxHP();
  }
  if (mask & 0x00100) copyN(0x100, 4);
  if (mask & 0x01000) copyN(0x104, 4);
  if (mask & 0x02000) copyN(0x10c, 4);
  if (mask & 0x04000) copyN(0x108, 4);
  if (mask & 0x08000) copyN(0x110, 4);
  if (mask & 0x10000) copyN(0x120, 4);
  if (mask & 0x20000) copyN(0x30, 0x14);
  if (mask & 0x80000) copyN(0x98, 0x3c);
}

static void opAddNPC(In& in) {
  int64_t id = in.get<int64_t>();
  int world = in.get<int32_t>();
  Vector3 pos = in.vec();
  unsigned char dir = in.get<uint8_t>();
  int tid = in.get<int32_t>();
  int level = in.get<uint8_t>();
  int hp = in.get<int32_t>();
  int monster = in.get<uint8_t>();
  uint16_t elen = in.get<uint16_t>();
  const unsigned char* ext = in.bytes(elen);
  if (in.bad || !g_inited) return;
  delActor(id);
  ActiveImpl* a = new ActiveImpl();
  a->id = XID(XID_NPC, id);
  a->npc = true; a->monster = monster != 0; a->tid = tid;
  a->world = world; a->pos = pos; setDir(a, dir);
  a->level() = level;
  memcpy(a->base(), ext, std::min<int>(elen, 364));
  // optional tail: normal attack skill, passive skill and its level
  int atk = 0, passive = 0, passiveLvl = 0;
  if (in.off + 12 <= in.n) { atk = in.get<int32_t>(); passive = in.get<int32_t>(); passiveLvl = in.get<int32_t>(); }
  int pray[4] = {};
  if (in.off + 16 <= in.n) for (int& v : pray) v = in.get<int32_t>();
  float body = 0;
  if (in.off + 4 <= in.n) body = in.get<float>();
  int64_t npcExp = 0;  // optional: i64 kill exp, u8 exp_mode (reward)
  int expMode = 0;
  if (in.off + 9 <= in.n) { npcExp = in.get<int64_t>(); expMode = in.get<uint8_t>(); }
  a->fury.boss = expMode & 0x80;  // MONSTER_CONFIG boss_type
  expMode &= 0x7f;
  uint32_t inheritMask = 0;
  if (in.off + 9 <= in.n) {  // summon: master (0: none), u8 bit 0 link_kill_to_master, bit 1 not attackable,
                             // bit 2: no summon, the id is the only player it fights,
                             // bit 3: no summon, the id called it; then u8 mode, i64 team, i64 guild
                             // bit 4: u32 summon_prop_inherit_mask follows
                             // bit 5: i32 summon_param_servant_id follows
    a->master = in.get<int64_t>();
    int f = in.get<uint8_t>();
    a->killToMaster = f & 1;
    a->unhittable = f & 2;
    if (f & 4) std::swap(a->onlyFor, a->master);
    if (f & 8) {
      std::swap(a->shareMaster, a->master);
      a->shareMode = in.get<uint8_t>();
      a->shareTeam = in.get<int64_t>();
      a->shareLeague = in.get<int64_t>();
    }
    if ((f & 16) && in.off + 4 <= in.n) inheritMask = in.get<uint32_t>();
    if (f & 32) {  // gs CreateMinor: the summon keeps the parameters its servant has now
      int servant = in.get<int32_t>();
      ActiveImpl* m = findID(a->master);
      if (m && !m->npc && m->servantParams.count(servant)) a->servantParams[servant] = m->servantParams[servant];
    }
  }
  freshProps(a);
  *(float*)(a->prop + 4804) = 20.f;
  updateProps(a);
  a->hp() = hp > 0 ? std::min(hp, a->maxHP()) : a->maxHP();
  a->mp() = a->maxMP();
  g_actors[id] = a;
  if (inheritMask && a->master) {
    applySummonInherit(a, findID(a->master), inheritMask);
    if (inheritMask & 0x80) sendProps(a);
  }
  memcpy(a->pray, pray, sizeof pray);
  a->exp() = npcExp > 0 ? npcExp : 0;
  a->expMode = expMode;
  a->body = body > 0 ? body : 0;
  ObjectInterface oi(a);
  if (passive > 0) a->skill.NpcLearnSkill((uint16_t)passive, oi, passiveLvl > 0 ? passiveLvl : 1);  // NPCSpawner::CreateMobBase
  if (atk > 0) {
    a->atkSkill = (uint16_t)atk;
    a->atkRange = a->skill.NpcCastRange(a->atkSkill, oi, 1);  // ActiveImpl::NPCSkillRange(id, level 1)
    Out o;
    o.i64(id).f32(a->atkRange);
    sendFrame(0x86, o);  // gogs chases up to this range
  }
  // optional: the copy of a player (gogs ladder.go): u32 n, active_prop of the
  // player (PLWorldManager::CreateLadderSceneStep2), u32 n, his skills
  if (in.off + 8 <= in.n) {
    uint32_t pn = in.get<uint32_t>();
    const unsigned char* props = in.bytes(pn);
    uint32_t sn = in.get<uint32_t>();
    const unsigned char* sk = in.bytes(sn);
    if (!in.bad && pn == sizeof a->prop) {
      if (sn > 0) {
        base_wrapper w;
        w.buf.assign(sk, sk + sn);
        ObjectInterface quiet(a);
        quiet._ignore_flag = true;
        // gs loads them into a player and moves them over: LearnPack asserts
        // on a profession of 0
        memcpy(a->prop, props, pn);
        a->npc = false;
        try {
          a->skill.Load(quiet, w);
        } catch (...) {
          LOGI("skillhost: npc %lld: skill data (%u bytes) failed to load\n", (long long)id, sn);
        }
        a->npc = true;
      }
      memcpy(a->prop, props, pn);  // the passive skills are in it already
      a->hp() = hp > 0 ? std::min(hp, a->maxHP()) : a->maxHP();
      a->mp() = a->maxMP();
    }
  }
  // optional: ObjectInterface::SetOverrideMaxHp, DmgHigh, DmgLow, Def (gogs
  // blood.go, BloodWorldImpl::CreateDefender)
  if (in.off + 16 <= in.n) {
    for (int off : {0x304, 0x400, 0x404, 0x40c}) *(int32_t*)(a->prop + off) = in.get<int32_t>();
    updateProps(a);
    a->hp() = a->maxHP();
  }
  fury_add(a);
  LOGV("skillhost: npc %lld tid %d level %d hp %d/%d\n", (long long)id, tid, level, a->hp(), a->maxHP());
}

static void opCast(In& in, bool instant) {
  int64_t id = in.get<int64_t>();
  SKILL::Data d;
  memset(&d, 0, sizeof d);
  ActiveImpl* a = findID(id);
  if (!instant) {
    d.id = in.get<uint16_t>();
    int64_t target = in.get<int64_t>();
    d.pos = in.vec();
    d.pos2 = in.vec();
    d.flag = in.get<int8_t>();
    ActiveImpl* t = findID(target);
    d.target = t ? t->id : XID(target ? XID_NPC : -1, target ? target : -1);
  } else {
    d.id = (uint16_t)in.get<int32_t>();
    d.pos = in.vec();
    d.forceattack = in.get<uint8_t>();
    int n = in.get<uint8_t>();
    int64_t first = 0;
    for (int i = 0; i < n; i++) { int64_t t = in.get<int64_t>(); if (i == 0) first = t; }
    ActiveImpl* t = findID(first);
    d.target = t ? t->id : XID();
  }
  if (in.bad || !a) return;
  if (buffs_dizzy(a)) { sendCastError(a, d, 2); return; }  // PlayerController: no commands while dizzy (stun / sleep seals)
  if (!qte_may_cast(a, d.id, d.target.id)) { sendCastError(a, d, 16); return; }
  d.level = (short)a->skill.GetSkillLevel((uint16_t)d.id);
  if (qte_in(a)) {
    d.level = instant ? 1 : (uint8_t)d.flag;  // SkillSession::SetLevel: how well he hit the buttons
  } else if (d.level <= 0) {
    sendCastError(a, d, 1);
    return;
  }
  if (!d.target.id || d.target.id == -1) d.target = a->target;
  if (instant) {
    ObjectInterface oi(a);
    int r = a->skill.InstantSkill(d, oi);
    if (r != 0) sendCastError(a, d, r);
    qte_skill_end(a, d.id);
    return;
  }
  startCast(a, d);
}

// PlayerAI::SelectSkill and TryCastSkill (robot.go): {i64 role, i64 target, u8
// 1: he runs after it, n * u16 skill, the best first} -> 0xA2 {i64 role, i64
// target, u8 which skill he cast (0xff none, 0xfe he is still busy), f32 how
// near the last one, the basic attack, wants him}.
static void opRobotCast(In& in) {
  int64_t role = in.get<int64_t>(), target = in.get<int64_t>();
  bool chase = in.get<uint8_t>() != 0;
  ActiveImpl *a = findID(role), *t = findID(target);
  if (in.bad || !a || a->npc) return;
  Out o;
  o.i64(role).i64(target);
  if (a->cast.on || buffs_dizzy(a)) {
    sendFrame(0xA2, o.u8(0xfe).f32(0));
    return;
  }
  if (!t || t->dead || t->world != a->world) {
    sendFrame(0xA2, o.u8(0xff).f32(0));
    return;
  }
  ObjectInterface oi(a);
  float dx = t->pos.x - a->pos.x, dz = t->pos.z - a->pos.z, dist = std::sqrt(dx * dx + dz * dz), near = 0;
  int cast = 0xff;
  for (int i = 0; in.n - in.off >= 2; i++) {
    uint16_t skill = in.get<uint16_t>();
    int level = skill ? a->skill.GetSkillLevel(skill) : 0;
    if (level <= 0) continue;
    float least = a->skill.GetSkillMinRange(skill, oi) + a->body + t->body;
    near = least;
    float range = chase ? least : a->skill.GetSkillRange(skill, oi) + a->body + t->body;
    if (cast != 0xff || range < dist || !a->skill.TestCoolTime(oi, skill)) continue;
    SKILL::Data d;
    memset(&d, 0, sizeof d);
    d.id = skill;
    d.level = (short)level;
    d.target = t->id;
    d.pos = a->pos;
    d.pos2 = t->pos;
    if (UESKILL::SkillInterface::IsInstant(skill)) {
      if (a->skill.InstantSkill(d, oi) != 0) continue;
    } else {
      startCast(a, d);
      if (!a->cast.on) continue;
    }
    cast = i;
  }
  sendFrame(0xA2, o.u8((uint8_t)cast).f32(near));
}

// Once a second: ActiveImpl heartbeat HP/MP regeneration (active_prop::GenHPandMP
// from the gs code, in or out of combat) and the changed values to gogs.
static void heartbeat() {
  for (auto& kv : g_actors) {
    ActiveImpl* a = kv.second;
    if (!a->npc) {
      pvp_heartbeat(a);
      duel_heartbeat(a);
    }
    if (a->dead) continue;
    buffs_heartbeat(a);
    if (a->dead) continue;
    fury_heartbeat(a);
    // PlayerImpl::OnHeartbeat: nothing comes back in the oracle maze
    if (g_genHPMP && (a->npc || world_instance_type(a->world) != kInstMaze)) g_genHPMP(a->prop, a->combatUntil > g_now);
    if (a->hp() != a->sentHP || a->mp() != a->sentMP) sendProps(a);
  }
}

// ------------------------------------------------------------------ quests (tasks.cpp)
uint64_t host_now() { return g_now; }
int host_player_world(int64_t role) { ActiveImpl* a = findID(role); return a && !a->npc ? a->world : 0; }
int host_player_level(int64_t role) { ActiveImpl* a = findID(role); return a && !a->npc ? a->level() : -1; }
int host_player_prof(int64_t role) { ActiveImpl* a = findID(role); return a && !a->npc ? a->prof() : -1; }
int64_t host_player_team(int64_t role) { ActiveImpl* a = findID(role); return a && !a->npc ? a->team : 0; }
bool host_player_dead(int64_t role) { ActiveImpl* a = findID(role); return a && a->dead; }
unsigned host_skill_level(int64_t role, unsigned skill) {
  ActiveImpl* a = findID(role);
  return a && skill <= 0xffff ? (unsigned)std::max(0, (int)a->skill.GetSkillLevel((uint16_t)skill)) : 0;
}
// PlayerImpl::ReceiveTaskExp -> ReceiveExp(change_reason 4, task id)
void host_task_exp(int64_t role, int64_t exp, unsigned task) {
  ActiveImpl* a = findID(role);
  if (!a || a->npc) return;
  if (task && task == a->war.feastTask) exp = (int64_t)(a->war.feast * (float)exp);  // LeagueBanquet::OnReceiveTaskExp
  incExp(a, exp, a->pos, 4, (int)task);
}
bool host_league_owner(int64_t role) { ActiveImpl* a = findID(role); return a && !a->npc && a->leagueOwner; }
// PlayerImpl::ReceiveInstExp -> ReceiveExp(change_reason 9, instance tid)
void host_inst_exp(int64_t role, int64_t exp, int tid) {
  ActiveImpl* a = findID(role);
  if (a && !a->npc && exp > 0) incExp(a, exp, a->pos, 9, tid);
}
void host_send_self(int64_t role, const void* pkt, size_t n) {
  Out p;
  p.raw(pkt, n);
  ActiveImpl* a = findID(role);
  if (a) sendS2C(S2C_SELF, a->id, p);
}
// 0x90 {i64 role, u16 n, actions (tasks.h TaskAct)}
void host_task_result(int64_t role, const std::vector<unsigned char>& actions, uint16_t count) {
  Out o;
  o.i64(role).u16(count).raw(actions.data(), actions.size());
  sendFrame(0x90, o);
}
void host_log(bool verbose, const char* fmt, ...) {
  if (verbose && !g_verbose) return;
  va_list ap;
  va_start(ap, fmt);
  vfprintf(stderr, fmt, ap);
  va_end(ap);
}
uint64_t host_now_ms() { return g_now; }

// snapshot on the wire: u8 female, u8 dead, i32 world, f32 x, y, z, i32 line,
// i64 money, i32 cash, i32 bind cash, i32 vip, i32 create time, i32 rename time,
// i64 spouse, i32 marry status, i64 league, i32 league caste, u16 n, n x {u32 tid,
// u32 count, u8 location}, 10 x u32 equipment tid, u16 n, n x i32 title,
// i64 npc, u32 npc tid, i32 npc world, f32 npc x, y, z, u32 achievement points,
// u32 fight value, i32 faction, u16 n, reputation_data, i32 intimacy, u8 bind.
static TaskSnap getSnap(In& in) {
  TaskSnap s;
  s.female = in.get<uint8_t>() != 0;
  s.dead = in.get<uint8_t>() != 0;
  s.world = in.get<int32_t>();
  s.x = in.get<float>(); s.y = in.get<float>(); s.z = in.get<float>();
  s.line = in.get<int32_t>();
  s.money = in.get<int64_t>();
  s.cash = in.get<int32_t>(); s.bindCash = in.get<int32_t>();
  s.vip = in.get<int32_t>();
  s.createTime = in.get<int32_t>(); s.renameTime = in.get<int32_t>();
  s.spouse = in.get<int64_t>(); s.marryStatus = in.get<int32_t>();
  s.league = in.get<int64_t>(); s.leagueCaste = in.get<int32_t>();
  uint16_t n = in.get<uint16_t>();
  for (uint16_t i = 0; i < n && !in.bad; i++) {
    TaskSnap::Item it;
    it.tid = in.get<uint32_t>(); it.count = in.get<uint32_t>(); it.loc = in.get<uint8_t>();
    s.items.push_back(it);
  }
  for (int i = 0; i < 10; i++) s.equip[i] = in.get<uint32_t>();
  n = in.get<uint16_t>();
  for (uint16_t i = 0; i < n && !in.bad; i++) s.titles.push_back(in.get<int32_t>());
  s.npc = in.get<int64_t>();
  s.npcTid = in.get<uint32_t>();
  s.npcWorld = in.get<int32_t>();
  s.npcX = in.get<float>(); s.npcY = in.get<float>(); s.npcZ = in.get<float>();
  s.achievement = in.get<uint32_t>();
  s.fightValue = in.get<uint32_t>();
  s.faction = in.get<int32_t>();
  n = in.get<uint16_t>();
  if (const unsigned char* r = in.bytes(n)) s.repu.assign(r, r + n);
  s.intimacy = in.get<int32_t>();
  s.bind = in.get<uint8_t>();
  return s;
}

static void taskLevelUps() {
  while (!g_taskLevelUps.empty()) {
    int64_t r = *g_taskLevelUps.begin();
    g_taskLevelUps.erase(g_taskLevelUps.begin());
    if (tasks_has(r)) tasks_level_up(r);
  }
}

// 0x10 {i64 role, u32 n, task data, snap} -> 0x91 {i64 role, u8 0 no quests / 1 loaded /
// 2 data did not load (gogs must not save it)}; then 0x90 with the data if it changed.
static void opTaskLoad(In& in) {
  int64_t role = in.get<int64_t>();
  uint32_t n = in.get<uint32_t>();
  const unsigned char* d = in.bytes(n);
  TaskSnap snap = getSnap(in);
  if (in.bad) { LOGI("skillhost: bad task load\n"); return; }
  uint8_t st = 0;
  if (tasks_ready()) st = tasks_load(role, d, n, snap) ? 1 : 2;
  Out o;
  o.i64(role).u8(st);
  sendFrame(0x91, o);
}

// 0x11 {i64 role, snap, u8 event, u32 n, args}
static void opTaskEvent(In& in) {
  int64_t role = in.get<int64_t>();
  TaskSnap snap = getSnap(in);
  int ev = in.get<uint8_t>();
  uint32_t n = in.get<uint32_t>();
  const unsigned char* a = in.bytes(n);
  if (in.bad) { LOGI("skillhost: bad task event\n"); return; }
  if (!tasks_has(role)) return;
  tasks_event(role, snap, ev, a, n);
  // MineMatter: TeamManager::GetDropOwnerList around the miner (the miner too),
  // each gets the team mining message
  ActiveImpl* miner = ev == TEV_MINING ? findID(role) : nullptr;
  if (miner && !miner->npc && miner->team) {
    float share = rw_team_share_distance(world_map_tid(miner->world));
    std::vector<int64_t> ids;
    for (ActiveImpl* m : teamInReach(miner, miner->team, share * share)) ids.push_back(m->id.id);
    for (int64_t id : ids) tasks_event_last(id, TEV_TEAM_MINING, a, n);
  }
  taskLevelUps();
}

static void handle(uint8_t op, In& in) {
  switch (op) {
    case 0x01: opHello(in); break;
    case 0x02: opAddPlayer(in); break;
    case 0x03: opAddNPC(in); break;
    case 0x14: opMineDrop(in); break;
    case 0x16: {  // learn_skill / batch_learn_skill (learn.h)
      LearnReq r;
      r.role = in.get<int64_t>();
      r.kind = in.get<uint8_t>();
      r.skill = in.get<uint16_t>();
      r.op = in.get<uint8_t>();
      r.flag = in.get<uint8_t>();
      r.money = in.get<int64_t>();
      int n = in.get<uint16_t>();
      for (int i = 0; i < n && !in.bad; i++) {
        uint32_t tid = in.get<uint32_t>(), count = in.get<uint32_t>();
        r.items.push_back({tid, count});
      }
      if (!in.bad && g_inited) learn_run(r);
      break;
    }
    case 0x17: {  // team: {i64 role, i64 team id (0: none)} (gs team_status -> player_team)
      int64_t id = in.get<int64_t>(), team = in.get<int64_t>();
      ActiveImpl* a = findID(id);
      if (in.bad || !a || a->npc) break;
      a->team = team;
      LOGV("skillhost: player %lld team %lld\n", (long long)id, (long long)team);
      break;
    }
    case 0x18: {  // instance worldKey -> mapTid mapping for terrain/collision lookup, u8 instance type, u8 difficulty (newer gogs)
      int worldKey = in.get<int32_t>(), mapTid = in.get<int32_t>();
      int type = in.n - in.off >= 1 ? in.get<uint8_t>() : 0;
      int diff = in.n - in.off >= 1 ? in.get<uint8_t>() : 0;
      if (!in.bad) world_set_map_tid(worldKey, mapTid, type, diff);
      // u8 n, n x u32: the drop tables of the oracle maze's monster (type 14)
      std::vector<unsigned> boss;
      for (int i = in.n - in.off >= 1 ? in.get<uint8_t>() : 0; i > 0 && !in.bad; i--)
        if (unsigned t = in.get<uint32_t>()) boss.push_back(t);
      if (!in.bad) world_set_boss_drops(worldKey, boss);
      break;
    }
    case 0x19: {  // stop_charge: {i64 role, u16 skill_id} (PlayerImpl::CmdStopCharge)
      int64_t id = in.get<int64_t>();
      uint16_t skill = in.get<uint16_t>();
      ActiveImpl* a = findID(id);
      if (!in.bad && a && !a->npc && !a->dead && a->cast.on && (uint16_t)a->cast.d.id == skill) {
        ObjectInterface oi(a);
        if (a->skill.IsWait4StopCharge(oi, skill) && a->skill.StopCharge(skill)) {
          if (a->cast.next > 0) {
            a->cast.period = a->cast.next;
            a->cast.next = 1000;
          } else {
            a->cast.next = 0;
          }
          a->cast.due = g_now + (uint64_t)(a->cast.period > 0 ? a->cast.period : 50);
          runOnce(a);
        }
      }
      break;
    }
    case 0x1A: {  // a stored item that still has to be made (Item::NeedInit): {i64 role, u8 loc, item}
      // -> 0x9B {i64 role, u8 loc, u8 ok, u32 tid, item}
      int64_t role = in.get<int64_t>();
      uint8_t loc = in.get<uint8_t>();
      ItemRec it = getItem(in), r;
      if (in.bad) break;
      bool ok = rw_init_item(it, r);
      Out o;
      o.i64(role).u8(loc).u8(ok ? 1 : 0).u32(it.tid);
      r.index = it.index;
      putItem(o, r);
      sendFrame(0x9B, o);
      break;
    }
    case 0x1B: {  // exp of a mail: {i64 role, i64 exp, u8 reason, i32 param} (player_get_exp_from_mail -> ReceiveExp); one more byte 1: the bonus for the level of the server is in it
      int64_t role = in.get<int64_t>(), exp = in.get<int64_t>();
      int reason = in.get<uint8_t>(), param = in.get<int32_t>();
      ActiveImpl* a = findID(role);
      bool with = !in.bad && in.off < in.n && in.get<uint8_t>() != 0;
      if (!in.bad && a && !a->npc && exp > 0) incExp(a, exp, a->pos, reason, param, !with);
      taskLevelUps();
      break;
    }
    case 0x1D: {  // scene data of a world for the quests: {i32 world, i32 key, i32 value} (key 0: world gone)
      int world = in.get<int32_t>(), key = in.get<int32_t>(), value = in.get<int32_t>();
      if (!in.bad) task_scene(world, key, value);
      break;
    }
    case 0x1C: {  // players may (not) hit a monster: {i64 id, u8 1: not} (faction, SetForbidBeSelected)
      int64_t id = in.get<int64_t>();
      bool no = in.get<uint8_t>() != 0;
      ActiveImpl* a = findID(id);
      if (!in.bad && a && a->npc) a->unhittable = no;
      break;
    }
    case 0x27: {  // a rune skill of a mine on its player: {i64 role, u16 skill, u8 level} (gogs mine.go)
      ActiveImpl* a = findID(in.get<int64_t>());
      uint16_t skill = in.get<uint16_t>();
      uint8_t level = in.get<uint8_t>();
      if (in.bad || !a || a->npc || a->dead) break;
      a->skill.CastRune(skill, level, 0, ObjectInterface(a));
      LOGV("skillhost: %lld gets skill %u lvl %u of a mine\n", (long long)a->id.id, skill, level);
      break;
    }
    case 0x28: {  // may he gather: {i64 role, i64 mine, u32 buff he needs, u32 buff he must not have} -> 0xA0 {i64 role, i64 mine, u8 ok}
      int64_t role = in.get<int64_t>(), mine = in.get<int64_t>();
      uint32_t need = in.get<uint32_t>(), excl = in.get<uint32_t>();
      if (in.bad) break;
      Out o;
      o.i64(role).i64(mine).u8((!need || host_skill_buff_level(role, need) > 0) && (!excl || host_skill_buff_level(role, excl) <= 0));
      sendFrame(0xA0, o);
      break;
    }
    case 0x25: {  // whose enemy a monster is: {i64 id, u32 faction, u32 enemies, u8 1: monsters may hit it} (npc_faction.go)
      ActiveImpl* a = findID(in.get<int64_t>());
      unsigned faction = in.get<uint32_t>(), enemies = in.get<uint32_t>();
      bool hit = in.get<uint8_t>() != 0;
      if (!in.bad && a && a->npc) a->sided = true, a->faction = faction, a->enemies = enemies, a->mobHit = hit;
      break;
    }
    case 0x1E: {  // a script's monster learns skills (script_LearnSkillToTemplateLevel): {i64 id, i32 level (0: only ask), i32 n, n * i32 skill}
      ActiveImpl* a = findID(in.get<int64_t>());
      int level = in.get<int32_t>(), n = in.get<int32_t>();
      for (int i = 0; i < n && !in.bad; i++) {
        int skill = in.get<int32_t>();
        if (in.bad || !a || !a->npc || skill <= 0 || skill > 0xffff) continue;
        ObjectInterface oi(a);
        if (level > 0) a->skill.NpcLearnSkill((uint16_t)skill, oi, level);
        Out o;  // {i32 skill, i32 cooldown ms, f32 range}: GetSkillCD, GetSkillDistance
        o.i32(skill).i32(a->skill.GetCoolDownTime((uint16_t)skill, 1, oi)).f32(a->skill.GetSkillMinRange((uint16_t)skill, oi));
        LOGV("skillhost: npc %lld skill %d cd %d range %.1f cast range %.1f\n", (long long)a->id.id, skill,
             a->skill.GetCoolDownTime((uint16_t)skill, 1, oi), a->skill.GetSkillMinRange((uint16_t)skill, oi), a->skill.NpcCastRange((uint16_t)skill, oi, 1));
        sendFrame(0x9C, o);
      }
      break;
    }
    case 0x2F: {  // BuffMan::ClearSpecBuff: {i64 id, u32 mask} (cure.go)
      ActiveImpl* a = findID(in.get<int64_t>());
      uint32_t mask = in.get<uint32_t>();
      if (!in.bad && a) buffs_clear_spec(a, (int)mask);
      break;
    }
    case 0x30: opRobotCast(in); break;
    case 0x31: {  // the way of a robot: {i64 role, vec to} -> 0xA3 {i64 role, u8 n, n * vec corner} (robot.go)
      ActiveImpl* a = findID(in.get<int64_t>());
      Vector3 to = in.vec();
      if (in.bad || !a) break;
      std::vector<Vector3> way = world_walk_path(a->world, a->pos, to);
      if (way.size() > 200) way.clear();
      Out o;
      o.i64(a->id.id).u8((uint8_t)way.size());
      for (const Vector3& p : way) o.vec(p);
      sendFrame(0xA3, o);
      break;
    }
    case 0x15: {  // a buff like the quest award DeliverBuff: {i64 role, u16 skill buff id, u8 1: not saved (oracle maze)}
      int64_t role = in.get<int64_t>();
      unsigned id = in.get<uint16_t>();
      bool keep = in.n - in.off < 1 || in.get<uint8_t>() != 1;
      if (!in.bad) host_buff_deliver(role, id, keep);
      break;
    }
    case 0x04: { int64_t id = in.get<int64_t>(); tasks_drop(id); delActor(id); break; }
    case 0x05: {
      int64_t id = in.get<int64_t>();
      int world = in.get<int32_t>();
      Vector3 pos = in.vec();
      unsigned char dir = in.get<uint8_t>();
      if (ActiveImpl* a = findID(id)) {
        bool came = a->world != world;
        a->world = world;
        a->pos = pos;
        setDir(a, dir);
        if (came && !a->npc) {
          buffs_enter_map(a, world_map_tid(world), true);
          pvp_enter(a);
        }
      }
      break;
    }
    case 0x06: {
      int64_t id = in.get<int64_t>(), t = in.get<int64_t>();
      if (ActiveImpl* a = findID(id)) {
        ActiveImpl* ta = findID(t);
        bool changed = a->target.id != (ta ? ta->id.id : 0);
        a->target = ta ? ta->id : XID();
        if (changed && ta) buffs_subscribe(a, ta);  // BuffNotifier::InsertSubscibe: the icons at once
      }
      break;
    }
    case 0x07: opCast(in, false); break;
    case 0x08: opCast(in, true); break;
    case 0x09: {  // revive: PlayerImpl::Resurrect, hp/mp = max * ratio + 0.5 (ratio <= 0: full)
      int64_t id = in.get<int64_t>();
      float ratio = in.get<float>();
      if (ratio <= 0 || ratio > 1) ratio = 1;
      bool keepMP = in.off < in.n && in.get<uint8_t>();  // gogs blood.go
      if (ActiveImpl* a = findID(id)) {
        a->dead = false;
        a->combatUntil = 0;
        a->hurt.clear();  // NPC back home: NPCImpl::ClearDamageList
        fury_home(a);
        stopCast(a);
        a->queued.clear();
        a->hp() = std::max(1, (int)(a->maxHP() * ratio + 0.5f));
        if (!keepMP) a->mp() = (int)(a->maxMP() * ratio + 0.5f);
        ObjectInterface oi(a);
        a->skill.EventReset(oi);
        sendProps(a);
      }
      break;
    }
    case 0x0A: {  // NPC attacks its target with its normal attack (NPCSkillSession)
      int64_t id = in.get<int64_t>(), t = in.get<int64_t>();
      ActiveImpl* a = findID(id);
      ActiveImpl* ta = findID(t);
      if (in.bad || !a || !ta || a->dead || ta->dead || !a->atkSkill || a->cast.on) break;
      if (buffs_idle(a) || buffs_dizzy(a)) break;  // idle seal: no attacks
      a->target = ta->id;
      SKILL::Data d;
      memset(&d, 0, sizeof d);
      d.id = a->atkSkill;
      d.level = 1;
      d.target = ta->id;
      d.pos = ta->pos;
      d.pos2 = ta->pos;
      if (UESKILL::SkillInterface::IsInstant(d.id)) {
        ObjectInterface oi(a);
        int r = a->skill.InstantSkill(d, oi);
        LOGV("skillhost: npc %lld instant %u -> %d\n", (long long)id, d.id, r);
      } else {
        startCast(a, d);
      }
      break;
    }
    case 0x0C: opEquip(in); break;
    case 0x1F: opGrowth(in); break;
    case 0x20: {  // pvp.h: {i64 role, i8 mode, i32 PK value, i64 league, i32 seconds as an invader, u8 1: just came}
      int64_t id = in.get<int64_t>();
      int force = in.get<int8_t>(), value = in.get<int32_t>();
      int64_t league = in.get<int64_t>();
      int invader = in.get<int32_t>();
      bool came = in.get<uint8_t>() != 0;
      ActiveImpl* a = findID(id);
      if (in.bad || !a || a->npc) break;
      pvp_set(a, force, value, league, invader);
      if (came) pvp_enter(a);
      break;
    }
    case 0x29: {  // side.h: {i64 role, u32 faction (0: none), u32 its enemies, i32 attack, i32 defence, i32 HP, i32 hit, i32 miss of the standard level, u8 1: full HP}
      ActiveImpl* a = findID(in.get<int64_t>());
      unsigned faction = in.get<uint32_t>(), enemies = in.get<uint32_t>();
      SideStd v;
      v.attack = in.get<int32_t>(), v.defend = in.get<int32_t>(), v.hp = in.get<int32_t>();
      v.hit = in.get<int32_t>(), v.miss = in.get<int32_t>();
      bool heal = in.get<uint8_t>() != 0;
      if (!in.bad && a && !a->npc) side_set(a, faction, enemies, v, heal);
      break;
    }
    case 0x2A: {  // which regions of a map are on: {i32 map, u16 n, n * {i32 region, u8 on}} (gogs region.go)
      int map = in.get<int32_t>(), n = in.get<uint16_t>();
      for (int i = 0; i < n && !in.bad; i++) {
        int region = in.get<int32_t>();
        bool on = in.get<uint8_t>() != 0;
        if (!in.bad) task_region_on(map, region, on);
      }
      break;
    }
    case 0x2B: {  // the guild of a player: {i64 role, u8 1: he came to a war zone, f32 owner ratio, u32 banquet quest, f32 its ratio} (gogs leaguewar.go)
      ActiveImpl* a = findID(in.get<int64_t>());
      bool came = in.get<uint8_t>() != 0;
      float owner = in.get<float>();
      unsigned task = in.get<uint32_t>();
      float feast = in.get<float>();
      if (in.bad || !a || a->npc) break;
      if (came) pvp_no_protect(a);
      a->war.owner = owner;
      a->war.feastTask = task;
      a->war.feast = feast;
      break;
    }
    case 0x2C: {  // what the two camps have: 2 * {i32 wood, i32 ore, i32 fruit} (gogs camp.go)
      int v[2][3];
      for (auto& camp : v)
        for (int& n : camp) n = in.get<int32_t>();
      if (!in.bad) memcpy(g_campRes, v, sizeof v);
      break;
    }
    case 0x2D: {  // the skill of a couple (PlayerImpl::LoadCoupleSkill): {i64 role, u16 skill, i32 level, 0: none} (gogs couple.go)
      ActiveImpl* a = findID(in.get<int64_t>());
      uint16_t skill = in.get<uint16_t>();
      int level = in.get<int32_t>();
      if (in.bad || !a || a->npc || !skill) break;
      ObjectInterface oi(a);
      int had = a->skill.GetSkillLevel(skill);
      a->skill.RemoveSkill(skill, oi);
      if (level > 0) a->skill.InsertSkill(skill, level, oi, (SKILL_MASK)2);
      LOGV("skillhost: %lld skill of the couple %u: %d -> %d\n", (long long)a->id.id, skill, had, a->skill.GetSkillLevel(skill));
      break;
    }
    case 0x2E: {  // active + passive servant skills from growthhost: {i64 role, u16 count, count * {u16 id, u8 lvl},
                  // u16 count, count * {i32 servant, 6 x i32 parameters}}
      ActiveImpl* a = findID(in.get<int64_t>());
      int n = in.get<uint16_t>();
      std::map<uint16_t, uint8_t> next, levels;
      for (int i = 0; i < n && !in.bad; i++) {
        uint16_t skill = in.get<uint16_t>();
        uint8_t lvl = in.get<uint8_t>();
        if (skill && lvl) levels[skill] = lvl;
        if (skill && lvl && (UESKILL::SkillInterface::GetType(skill) != 3 || servantRuns(skill))) next[skill] = lvl;
      }
      std::map<int, std::array<int, 6>> params;
      for (int i = in.get<uint16_t>(); i > 0 && !in.bad; i--) {
        auto& v = params[in.get<int32_t>()];
        for (int& x : v) x = in.get<int32_t>();
      }
      if (in.bad || !a || a->npc) break;
      a->servantLevels = std::move(levels);
      a->servantParams = std::move(params);
      ObjectInterface oi(a);
      for (const auto& kv : a->servantSkills) {
        auto it = next.find(kv.first);
        if (it != next.end() && it->second == kv.second) continue;
        if (servantRuns(kv.first)) a->skill.PassiveSkillHandle(oi, kv.first, kv.second, 1);
        else a->skill.RemoveSkill(kv.first, oi);
      }
      for (const auto& kv : next) {
        auto it = a->servantSkills.find(kv.first);
        if (it != a->servantSkills.end() && it->second == kv.second) continue;
        if (servantRuns(kv.first)) {
          a->skill.PassiveSkillHandle(oi, kv.first, kv.second, 0);
        } else {
          a->skill.RemoveSkill(kv.first, oi);
          a->skill.InsertSkill(kv.first, kv.second, oi, (SKILL_MASK)2);
        }
      }
      a->servantSkills = std::move(next);
      LOGV("skillhost: %lld synced %zu servant skills\n", (long long)a->id.id, a->servantSkills.size());
      break;
    }
    case 0x32: {  // fury.h: {i32 the full rage, i32 what a second takes away}
      int max = in.get<int32_t>(), perSec = in.get<int32_t>();
      if (!in.bad) rage_config(max, perSec);
      break;
    }
    case 0x33: {  // gogs bosstune.go: {i64 monster, i32 the most HP one hit takes from it, f32 least and f32 most
                  // percent of the full HP of a player one of its hits takes}, 0: no limit
      int64_t id = in.get<int64_t>();
      int most = in.get<int32_t>();
      float least = in.get<float>(), top = in.get<float>();
      ActiveImpl* a = findID(id);
      if (!in.bad && a && a->npc) a->maxHit = std::max(0, most), a->playerMin = least, a->playerMax = top;
      break;
    }
    case 0x34: {  // gogs bosstune.go: {i64 monster, u8 who, f32 min_damage, u8 own_drop, f32 exp, u32 money,
                  // u8 n, n x {i32 item, i32 count, f32 chance, u8 bind}}: its reward (BossReward)
      int64_t id = in.get<int64_t>();
      auto r = std::make_shared<BossReward>();
      r->who = in.get<uint8_t>();
      r->minDamage = in.get<float>();
      r->ownDrop = in.get<uint8_t>() != 0;
      r->exp = in.get<float>();
      r->money = in.get<uint32_t>();
      for (int n = in.get<uint8_t>(); n > 0 && !in.bad; n--) {
        BossReward::Item it;
        it.tid = in.get<int32_t>();
        it.count = in.get<int32_t>();
        it.chance = in.get<float>();
        it.bind = in.get<uint8_t>() != 0;
        r->items.push_back(it);
      }
      ActiveImpl* a = findID(id);
      if (!in.bad && a && a->npc) a->reward = r;
      break;
    }
    case 0x21: {  // duel.h: {i64 role, i64 target, u8 what, i32 param, i32 level required, i32 seconds}
      int64_t id = in.get<int64_t>(), target = in.get<int64_t>();
      int what = in.get<uint8_t>(), param = in.get<int32_t>(), level = in.get<int32_t>(), secs = in.get<int32_t>();
      ActiveImpl* a = findID(id);
      if (!in.bad && a && !a->npc) duel_ask(a, target, what, param, level, secs);
      break;
    }
    case 0x22: {  // {i64 id, u16 buff, u8 what}: gogs ladder.go
      int64_t id = in.get<int64_t>();
      unsigned buff = in.get<uint16_t>();
      int what = in.get<uint8_t>();
      if (!in.bad) host_skill_buff(id, buff, what);
      break;
    }
    case 0x10: opTaskLoad(in); break;
    case 0x11: opTaskEvent(in); break;
    case 0x12: {  // S2C task_data (115) for get_task_data
      int64_t role = in.get<int64_t>();
      std::vector<unsigned char> pkt;
      if (!in.bad && tasks_client_data(role, pkt)) host_send_self(role, pkt.data(), pkt.size());
      break;
    }
    case 0x23: {  // {i64 role, u16 n, n * u32 quest} -> 0x9E {i64 role, u16 n, n * {u32 quest, u8 state}} (gogs exclusive.go); a quest | 1 << 31 is a skill buff (region.go)
      int64_t role = in.get<int64_t>();
      int n = in.get<uint16_t>();
      std::vector<std::pair<uint32_t, uint8_t>> l;
      while (n-- > 0 && !in.bad) {
        uint32_t q = in.get<uint32_t>();
        int st = in.bad ? -1 : q & 0x80000000u ? host_skill_buff_level(role, (uint16_t)q) : tasks_state(role, q);
        if (st >= 0) l.emplace_back(q, (uint8_t)st);
      }
      if (in.bad || l.empty()) break;
      Out o;
      o.i64(role).u16((uint16_t)l.size());
      for (auto& e : l) o.u32(e.first).u8(e.second);
      sendFrame(0x9E, o);
      break;
    }
    case 0x24: {  // the ground for a jump: {i64 id, i32 world, vec pos} -> 0x9F {i64 id, f32 y}
      int64_t id = in.get<int64_t>();
      int world = in.get<int32_t>();
      Vector3 p;
      p.x = in.get<float>(); p.y = in.get<float>(); p.z = in.get<float>();
      if (in.bad) break;
      world_get_valid_pos(world, p, true);  // gs does not look at the answer: the client chose x, z
      Out o;
      o.i64(id).f32(p.y);
      sendFrame(0x9F, o);
      break;
    }
    case 0x13: tasks_drop(in.get<int64_t>()); break;
    case 0x0D: {  // properties for self_get_property
      ActiveImpl* a = findID(in.get<int64_t>());
      if (!in.bad && a && !a->npc) sendFullProps(a);
      break;
    }
    case 0x0B: {  // NPC casts a policy skill (ai_trigger op_skill -> SkillTask2 -> NPCSkillSession)
      int64_t id = in.get<int64_t>(), t = in.get<int64_t>();
      int skill = in.get<int32_t>(), level = in.get<int32_t>();
      ActiveImpl* a = findID(id);
      if (in.bad || !a) break;
      ActiveImpl* ta = t == id ? a : findID(t);
      Out o;
      o.i64(id).i32(skill);
      // SkillTask2::Execute, NPCSkillSession::StartSession: a skill that needs no
      // target is cast where the monster stands, whatever the target was (some
      // scripts pass their own template there).
      bool anywhere = skill > 0 && skill <= 0xffff && UESKILL::SkillInterface::GetSkillSelectType((uint16_t)skill) == 4;
      if (anywhere && (!ta || ta->dead)) ta = a;
      if (a->dead || !ta || ta->dead || skill <= 0 || skill > 0xffff) {
        o.i32(-3).f32(0);
        sendFrame(0x8A, o);
        break;
      }
      if (level <= 0) level = 1;
      ObjectInterface oi(a);
      // ActiveImpl::NPCSkillRange: NpcCastRange + both bodies (SkillTask2 chases until then)
      float range = a->skill.NpcCastRange((uint16_t)skill, oi, level) + a->body + (ta != a ? ta->body : 0);
      if (ta != a && !anywhere) {
        float dx = ta->pos.x - a->pos.x, dy = ta->pos.y - a->pos.y, dz = ta->pos.z - a->pos.z;
        if (dx * dx + dy * dy + dz * dz > range * range) {
          o.i32(-2).f32(range);
          sendFrame(0x8A, o);
          break;
        }
      }
      if (a->cast.on || buffs_silent(a) || buffs_dizzy(a)) {  // silent seal: no skills, try later
        o.i32(-1).f32(range);
        sendFrame(0x8A, o);
        break;
      }
      a->target = ta->id;
      SKILL::Data d;
      memset(&d, 0, sizeof d);
      d.id = (uint16_t)skill;
      d.level = (short)level;
      d.target = ta->id;
      d.pos = ta->pos;
      d.pos2 = ta->pos;
      int r;
      if (UESKILL::SkillInterface::IsInstant(d.id)) r = a->skill.InstantSkill(d, oi);
      else r = startCast(a, d);
      LOGV("skillhost: npc %lld policy skill %d lvl %d -> %lld: %d\n", (long long)id, skill, level, (long long)t, r);
      o.i32(r).f32(range);
      sendFrame(0x8A, o);
      break;
    }
    default: LOGI("skillhost: unknown op %u\n", op);
  }
}

// ------------------------------------------------------------------ main loop
static void dropClient() {
  if (g_client >= 0) close(g_client);
  g_client = -1;
  g_wbuf.clear();
  subobj_clear();
  for (auto& kv : g_actors) { tasks_drop(kv.first); delete kv.second; }
  g_actors.clear();
  g_pending.clear();
  g_pendingRegions.clear();
  g_msgs.clear();
  g_nextMsgs.clear();
  world_clear_maps();
  LOGI("skillhost: gogs disconnected, actors cleared\n");
}

int main(int argc, char** argv) {
  std::string listen = "127.0.0.1:29900", gs = "./gs";  // copies: the worker gets another command line
  bool single = false, skdebug = false, noItems = false, noTasks = false;
  for (int i = 1; i < argc; i++) {
    std::string a = argv[i];
    if (a == "-listen" && i + 1 < argc) listen = argv[++i];
    else if (a == "-gs" && i + 1 < argc) gs = argv[++i];
    else if (a == "-v") g_verbose = 1;
    else if (a == "-single") single = true;  // for a debugger: one process, nobody starts it again
    else if (a == "-skdebug") skdebug = true;
    else if (a == "-noitems") noItems = true;
    else if (a == "-notasks") noTasks = true;
    else { fprintf(stderr, "usage: skillhost [-listen 127.0.0.1:29900] [-gs path/to/gs] [-v] [-single] [-skdebug] [-noitems] [-notasks]\n"); return 2; }
  }
  if (!single) guard_start(argc, argv, listen);
  guard_crashlog();
  signal(SIGPIPE, SIG_IGN);
  if (!loadGsCode(gs.c_str())) return 1;
  std::string gsDir = gs;
  {
    size_t sl = gsDir.rfind('/');
    gsDir = sl == std::string::npos ? "." : gsDir.substr(0, sl ? sl : 1);
  }
  if (!noItems) {
    // gs item system from the folder of gs (gs.conf, config/): equipment properties
    if (!items_init(gsDir)) LOGI("skillhost: no gs item system, equipment gives no properties\n");
    else {
      rw_load_worlds(gsDir + "/gs.conf");
      subobj_init();
      if (!noTasks && !tasks_init(gsDir)) LOGI("skillhost: no quests\n");
    }
  }
  if (!world_init(gsDir)) LOGI("skillhost: no world terrain/collision data, skill moves use raw coordinates\n");
  __ENABLE_SKPRINTF(skdebug);  // PlayerTemplate::Load sets it from gs.conf
  std::string hp = listen;
  size_t colon = hp.rfind(':');
  sockaddr_in sa{};
  sa.sin_family = AF_INET;
  sa.sin_port = htons(atoi(hp.substr(colon + 1).c_str()));
  inet_pton(AF_INET, hp.substr(0, colon).c_str(), &sa.sin_addr);
  int ls = socket(AF_INET, SOCK_STREAM, 0);
  int one = 1;
  setsockopt(ls, SOL_SOCKET, SO_REUSEADDR, &one, sizeof one);
  if (bind(ls, (sockaddr*)&sa, sizeof sa) < 0 || ::listen(ls, 4) < 0) {
    perror("skillhost: listen");
    return 1;
  }
  LOGI("skillhost: listening on %s\n", listen.c_str());
  guard_ready();
  std::vector<unsigned char> rbuf;
  uint64_t nextTick = (nowMs() - g_start) + 50, nextBeat = (nowMs() - g_start) + 1000;
  for (;;) {
    pollfd fds[2];
    int nf = 0;
    fds[nf++] = pollfd{ls, POLLIN, 0};
    if (g_client >= 0) fds[nf++] = pollfd{g_client, (short)(POLLIN | (g_wbuf.empty() ? 0 : POLLOUT)), 0};
    uint64_t now = nowMs() - g_start;
    int waitMs = now < nextTick ? (int)std::min<uint64_t>(nextTick - now, 10) : 0;
    poll(fds, nf, waitMs);
    g_now = nowMs() - g_start;
    if (fds[0].revents & POLLIN) {
      int c = accept(ls, nullptr, nullptr);
      if (c >= 0) {
        if (g_client >= 0) dropClient();
        g_client = c;
        setsockopt(c, IPPROTO_TCP, TCP_NODELAY, &one, sizeof one);
        rbuf.clear();
        LOGI("skillhost: gogs connected\n");
      }
    }
    if (g_client >= 0 && nf > 1) {
      if (fds[1].revents & (POLLERR | POLLHUP)) { dropClient(); continue; }
      if (fds[1].revents & POLLIN) {
        unsigned char tmp[65536];
        ssize_t r = read(g_client, tmp, sizeof tmp);
        if (r <= 0) { dropClient(); continue; }
        rbuf.insert(rbuf.end(), tmp, tmp + r);
        size_t off = 0;
        while (rbuf.size() - off >= 5) {
          uint32_t n;
          memcpy(&n, rbuf.data() + off, 4);
          if (n == 0 || n > (64u << 20)) { dropClient(); break; }
          if (rbuf.size() - off - 4 < n) break;
          In in(rbuf.data() + off + 5, n - 1);
          handle(rbuf[off + 4], in);
          msgs_run(false);
          off += 4 + n;
        }
        buffs_flush();
        if (g_client >= 0) rbuf.erase(rbuf.begin(), rbuf.begin() + off);
      }
    }
    if (g_now >= nextTick) {
      nextTick = (g_now - nextTick > 250) ? (g_now + 50) : (nextTick + 50);
      tickCasts();
      subobj_tick();
      buffs_tick();
      knockTick();
      tasks_tick();
      taskLevelUps();
      buffs_flush();
      msgs_run(true);
    }
    if (g_now >= nextBeat) {
      nextBeat = (g_now - nextBeat > 2000) ? (g_now + 1000) : (nextBeat + 1000);
      heartbeat();
      buffs_flush();
      msgs_run(false);
    }
    if (g_client >= 0 && !g_wbuf.empty()) {
      ssize_t w = send(g_client, g_wbuf.data(), g_wbuf.size(), MSG_DONTWAIT | MSG_NOSIGNAL);
      if (w > 0) g_wbuf.erase(g_wbuf.begin(), g_wbuf.begin() + w);
      else if (w < 0 && errno != EAGAIN) dropClient();
    }
  }
}
