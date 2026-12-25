// items: the gs item system from the gs image (see items.h).
//
// gs does at start (Game::Init): global constructors, itemdataman::load_data,
// InitAllAddon, ItemManager::InitFromDataMan, UpdateManager::ActivityUpdate,
// PlayerTemplate::Load. The same calls run here. A player's equipment lives in
// a gs Inventory owned by a gs ActiveImpl; its active_prop (offset 328) is the
// player's property block, copied in and out around each change.
#include "items.h"
#include "gsimage.h"
#include <sys/mman.h>
#include <unistd.h>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fstream>
#include <new>
#include <unordered_map>

namespace {

const size_t kActiveImplSize = 9512;  // sizeof(ActiveImpl) in gs
const size_t kPropOff = 328;          // ActiveImpl::active_prop
const size_t kPropSize = 4832;
const size_t kItemSize = 96;          // sizeof(Item)
const size_t kInvSize = 56;           // sizeof(Inventory)
const int kEquipSlots = 10;

struct DBItem {  // GDB::itemdata
  unsigned id;
  int location, index, total, mall, max;
  int64_t guid;
  int proc, expire, client_size;
  const void* data;
  unsigned size;
};
static_assert(sizeof(DBItem) == 64, "GDB::itemdata");
struct DBList { DBItem* list; size_t count; };

bool g_ready = false;
bool g_ptLoaded = false;  // PlayerTemplate (enhance level limits) loaded
void* g_dm = nullptr;     // Game::_dataman
uintptr_t g_vtMale[0x7e0 / 8], g_vtFemale[0x7e0 / 8];

template <class F> F sym(const char* n) { return (F)gsimage_sym(n); }

// gs functions used here
void (*ItemCtor)(void*);
void (*ItemDtor)(void*);
void (*ItemClear)(void*);
bool (*ItemInvalid)(const void*);
bool (*ItemIsEquipment)(void*);
bool (*ItemIsBind)(const void*);
void (*ItemBind)(void*);
bool (*ItemNeedBindOnEquip)(const void*);
void (*ItemBindOnEquip)(void*);
bool (*ItemCanActivate)(const void*, void*, void*);
void (*ItemActivate)(void*, unsigned short, void*, void*);
void (*ItemDeactivate)(void*, unsigned short, void*);
void (*InvCtor)(void*, unsigned char, unsigned long);
void (*InvDtor)(void*);
void (*InvSetOwner)(void*, void*);
void (*InvInitFromDB)(void*, const DBList*);
void* (*InvAt)(void*, unsigned short);
bool (*InvRemove)(void*, unsigned short, void*);
bool (*InvPut)(void*, unsigned short, void*);
void (*InvEquipData)(void*, unsigned*, unsigned*, void*);
void (*ConvertToDB)(DBItem*, const void*, int);
void (*ActiveCtor)(void*);
void (*ActiveDtor)(void*);
void* (*FirstDataPtr)(void*, int);
unsigned char (*EnhanceLvlMax)(unsigned char);
unsigned char* (*InlayEssence)(void*, unsigned long*);
unsigned (*EquipMask)(const void*);
void (*RstEnhanceLevel)(const void*, const void*, int);
void (*OctetsCtor)(void*);
void (*OctetsDtor)(void*);
void* (*OctetsBegin)(void*);
bool (*MakeEntry)(void*, const void*);  // MakeItemEntry(Item&, ItemData const&)
size_t (*OctetsSize)(const void*);
unsigned short (*Crc16)(const void*, int);

bool resolve() {
#define R(v, n) if (!(*(void**)&v = gsimage_sym(n))) { fprintf(stderr, "skillhost items: gs symbol %s missing\n", n); return false; }
  R(ItemCtor, "_ZN4ItemC1Ev"); R(ItemDtor, "_ZN4ItemD1Ev"); R(ItemClear, "_ZN4Item5ClearEv");
  R(ItemInvalid, "_ZNK4Item7InvalidEv"); R(ItemIsEquipment, "_ZN4Item11IsEquipmentEv");
  R(ItemIsBind, "_ZNK4Item6IsBindEv"); R(ItemBind, "_ZN4Item4BindEv");
  R(ItemNeedBindOnEquip, "_ZNK4Item15NeedBindOnEquipEv"); R(ItemBindOnEquip, "_ZN4Item11BindOnEquipEv");
  R(ItemCanActivate, "_ZNK4Item11CanActivateER9InventoryP10ActiveImpl");
  R(ItemActivate, "_ZN4Item8ActivateEtR9InventoryP10ActiveImpl");
  R(ItemDeactivate, "_ZN4Item10DeactivateEtP10ActiveImpl");
  R(InvCtor, "_ZN9InventoryC1Ehm"); R(InvDtor, "_ZN9InventoryD1Ev");
  R(InvSetOwner, "_ZN9Inventory8SetOwnerEP10ActiveImpl");
  R(InvInitFromDB, "_ZN9Inventory14InitFromDBDataERKN3GDB8itemlistE");
  R(InvAt, "_ZN9InventoryixEt");
  R(InvRemove, "_ZN9Inventory6RemoveEtR4Item"); R(InvPut, "_ZN9Inventory3PutEtR4Item");
  R(InvEquipData, "_ZN9Inventory16GetEquipmentDataERjS0_RN6UEBASE6octetsE");
  R(ConvertToDB, "_Z15ConvertToDBItemRN3GDB8itemdataERK4Itemi");
  R(ActiveCtor, "_ZN10ActiveImplC2Ev"); R(ActiveDtor, "_ZN10ActiveImplD2Ev");
  R(FirstDataPtr, "_ZN11itemdataman18get_first_data_ptrE9DATA_TYPE");
  R(EnhanceLvlMax, "_ZN14PlayerTemplate16GetEnhanceLvlMaxEh");
  R(InlayEssence, "_ZN9EquipItem15GetInlayEssenceEP4ItemPm");
  R(EquipMask, "_ZNK9EquipItem12GetEquipMaskEv");
  R(RstEnhanceLevel, "_ZNK9EquipItem15RstEnhanceLevelEPK4Itemi");
  R(OctetsCtor, "_ZN6UEBASE6octetsC1Ev"); R(OctetsDtor, "_ZN6UEBASE6octetsD1Ev");
  R(OctetsBegin, "_ZN6UEBASE6octets5beginEv"); R(OctetsSize, "_ZNK6UEBASE6octets4sizeEv");
  R(Crc16, "abase_crc16");
  R(MakeEntry, "_Z13MakeItemEntryR4ItemRK8ItemData");
#undef R
  return true;
}

// ItemBody virtual calls (EquipItem vtable slots)
void* body(void* item) { return *(void**)((char*)item + 72); }
template <class R, class... A> R vcall(void* obj, size_t slot, A... a) {
  return (*(R(**)(void*, A...))(*(char**)obj + slot))(obj, a...);
}
int itemTid(const void* item) { return *(const int*)item; }

// [Data] path + base_data of gs.conf
std::string dataBasePath() {
  std::ifstream f("gs.conf");
  std::string line, sec, path = "./config/", base = "data_base.bytes";
  auto trim = [](std::string s) {
    size_t a = s.find_first_not_of(" \t\r"), b = s.find_last_not_of(" \t\r");
    return a == std::string::npos ? std::string() : s.substr(a, b - a + 1);
  };
  while (std::getline(f, line)) {
    line = trim(line);
    if (line.empty() || line[0] == '#') continue;
    if (line[0] == '[') { sec = line; continue; }
    size_t eq = line.find('=');
    if (sec != "[Data]" || eq == std::string::npos) continue;
    std::string k = trim(line.substr(0, eq)), v = trim(line.substr(eq + 1));
    if (k == "path") path = v;
    if (k == "base_data") base = v;
  }
  if (!path.empty() && path.back() != '/') path += '/';
  return path + base;
}

ItemRec fromItem(const void* item, int index) {
  ItemRec r;
  // not Item::Invalid: gems and mount equipment have no ItemBody (ItemManager::
  // __InitFromDataMan makes none), they are still items to give and to drop
  if (*(const int*)item == -1) return r;
  DBItem d;
  memset(&d, 0, sizeof d);
  ConvertToDB(&d, item, index);
  r.tid = d.id; r.location = d.location; r.index = d.index; r.count = d.total; r.mall = d.mall; r.max = d.max;
  r.guid = d.guid; r.proc = d.proc; r.expire = d.expire; r.clientSize = d.client_size;
  if (d.data && d.size) r.data.assign((const unsigned char*)d.data, (const unsigned char*)d.data + d.size);
  return r;
}

DBItem toDB(const ItemRec& r, int index) {
  DBItem d;
  memset(&d, 0, sizeof d);
  d.id = r.tid; d.location = r.location; d.index = index; d.total = r.count; d.mall = r.mall; d.max = r.max;
  d.guid = r.guid; d.proc = r.proc; d.expire = r.expire; d.client_size = r.clientSize;
  d.data = r.data.empty() ? nullptr : r.data.data();
  d.size = (unsigned)r.data.size();
  return d;
}

// gs ASSERT_FAIL prints and returns 0, and the ASSERT macro then writes to
// that address (a crash on purpose). Here it returns a scratch int instead,
// so a failed gs check (for example data the gs folder lacks) is logged and
// skillhost goes on.
bool softAsserts() {
  unsigned char* f = (unsigned char*)gsimage_sym("ASSERT_FAIL");
  if (!f) return false;
  unsigned char* mov = f + 0x45;  // mov $0x0,%eax before leave/ret
  const unsigned char want[] = {0xb8, 0, 0, 0, 0, 0x48, 0x83, 0xc4, 0x28};
  if (memcmp(mov, want, sizeof want) != 0) return false;
  void* scratch = mmap(nullptr, 4096, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_32BIT, -1, 0);
  if (scratch == MAP_FAILED) return false;
  uintptr_t pg = (uintptr_t)mov & ~(uintptr_t)4095;
  if (mprotect((void*)pg, 8192, PROT_READ | PROT_WRITE | PROT_EXEC) != 0) return false;
  uint32_t a = (uint32_t)(uintptr_t)scratch;
  memcpy(mov + 1, &a, 4);
  mprotect((void*)pg, 8192, PROT_READ | PROT_EXEC);
  return true;
}

}  // namespace

struct EquipCtx {
  unsigned char* act = nullptr;      // gs ActiveImpl
  void* owner = nullptr;             // our ActiveImpl (host_equip_skill)
  unsigned char* prop = nullptr;     // the player's active_prop during items_load / items_equip
  alignas(16) unsigned char inv[kInvSize];  // gs Inventory, location 3
  bool invBuilt = false;
};

bool items_ready() { return g_ready; }

// ---- skill addons of the equipment act on the player itself
// enhance_skill_addon (Upgrade / Degrade 1 level) and enhance_skill_learn_addon
// (InsertSkill level 1 mask 2 / RemoveSkill) call SkillInterface at gs
// ActiveImpl + 0x21d8 with ObjectInterface(imp): here they go to the
// player's own SkillInterface (host_equip_skill), with the property block
// handed over both ways around the call.
static std::unordered_map<const void*, EquipCtx*>& actCtx() {
  static auto* m = new std::unordered_map<const void*, EquipCtx*>();
  return *m;
}
static int skillAddon(int op, const void* data, void* imp, const void* param) {
  auto it = actCtx().find(imp);
  if (it == actCtx().end() || !it->second->owner) return 0;
  EquipCtx* c = it->second;
  int skill = *(const int*)((const char*)data + 4);  // addon_data arg 0
  bool skip = param && *((const unsigned char*)param + 0x18);
  if (c->prop) memcpy(c->prop, c->act + kPropOff, kPropSize);
  host_equip_skill(c->owner, op, skill, skip);
  if (c->prop) memcpy(c->act + kPropOff, c->prop, kPropSize);
  return 0;
}
static int skillUp(void*, const void* d, void* imp, const void* p) { return skillAddon(0, d, imp, p); }
static int skillDown(void*, const void* d, void* imp, const void* p) { return skillAddon(1, d, imp, p); }
static int skillLearn(void*, const void* d, void* imp, const void* p) { return skillAddon(2, d, imp, p); }
static int skillForget(void*, const void* d, void* imp, const void* p) { return skillAddon(3, d, imp, p); }
static void hookSkillAddons() {
  struct { const char* sym; void* fn; } h[] = {
      {"_ZN19enhance_skill_addon8ActivateERK10addon_dataP10ActiveImplP11addon_param", (void*)skillUp},
      {"_ZN19enhance_skill_addon10DeactivateERK10addon_dataP10ActiveImplP11addon_param", (void*)skillDown},
      {"_ZN25enhance_skill_learn_addon8ActivateERK10addon_dataP10ActiveImplP11addon_param", (void*)skillLearn},
      {"_ZN25enhance_skill_learn_addon10DeactivateERK10addon_dataP10ActiveImplP11addon_param", (void*)skillForget},
  };
  for (auto& x : h) {
    uintptr_t a = (uintptr_t)gsimage_sym(x.sym);
    if (!a || !gs_hook(a, x.fn)) fprintf(stderr, "skillhost items: %s not hooked: equipment skills stay off\n", x.sym);
  }
}

bool items_init(const std::string& gsDir) {
  if (g_ready) return true;
  if (!resolve()) return false;
  if (!softAsserts()) fprintf(stderr, "skillhost items: gs ASSERT_FAIL not patched (a failed gs check crashes)\n");
  char old[4096];
  if (!getcwd(old, sizeof old)) old[0] = 0;
  if (chdir(gsDir.c_str()) != 0) {
    fprintf(stderr, "skillhost items: no gs folder %s\n", gsDir.c_str());
    return false;
  }
  // global constructors of gs, last first (__do_global_ctors_aux)
  uintptr_t* ctors = (uintptr_t*)gsimage_sym("__CTOR_LIST__");
  uintptr_t* end = (uintptr_t*)gsimage_sym("__CTOR_END__");
  bool ok = ctors && end;
  if (ok)
    for (uintptr_t* p = end - 1; p > ctors; p--)
      if (*p && *p != (uintptr_t)-1) ((void (*)())*p)();
  g_dm = gsimage_sym("_ZN4Game8_datamanE");
  if (ok && g_dm) sym<void* (*)(const char*)>("_ZN8UECOMMON4Conf11GetInstanceEPKc")("gs.conf");
  std::string db = dataBasePath();
  if (ok && (!g_dm || sym<int (*)(void*, const char*)>("_ZN11itemdataman9load_dataEPKc")(g_dm, db.c_str()) != 0)) {
    fprintf(stderr, "skillhost items: %s did not load\n", db.c_str());
    ok = false;
  }
  if (ok) sym<void (*)()>("_Z12InitAllAddonv")();
  if (ok && !sym<bool (*)(void*)>("_ZN11ItemManager15InitFromDataManER11itemdataman")(g_dm)) {
    fprintf(stderr, "skillhost items: ItemManager::InitFromDataMan failed\n");
    ok = false;
  }
  if (ok) {
    // PlayerTemplate needs the activity tables (AwardActivityManager)
    bool act = sym<bool (*)(int, int)>("_ZN13UpdateManager14ActivityUpdateE13TMPL_MGR_ENUMi")(0, 0);
    void** mgr = (void**)gsimage_sym("_ZN13UpdateManager12act_tmpl_mgrE");
    if (!act && mgr && !mgr[0]) {
      void* m = operator new(0x118);
      sym<void (*)(void*)>("_ZN20ActivityTemplManagerC1Ev")(m);
      mgr[0] = m;
      fprintf(stderr, "skillhost items: activity tables did not load (empty ones used)\n");
    }
    g_ptLoaded = sym<bool (*)(const char*, void*)>("_ZN14PlayerTemplate4LoadEPKcP11itemdataman")("gs.conf", g_dm);
    if (!g_ptLoaded) fprintf(stderr, "skillhost items: PlayerTemplate::Load failed: enhance level limits not checked\n");
  }
  if (old[0] && chdir(old) != 0) {}
  if (!ok) return false;
  // ActiveImpl vtable with IsObjectFemale (slot 0x280) for the player's gender
  const uintptr_t* vt = (const uintptr_t*)gsimage_sym("_ZTV10ActiveImpl");
  memcpy(g_vtMale, vt, sizeof g_vtMale);
  memcpy(g_vtFemale, vt, sizeof g_vtFemale);
  g_vtMale[2 + 0x280 / 8] = (uintptr_t) + [](void*) -> bool { return false; };
  g_vtFemale[2 + 0x280 / 8] = (uintptr_t) + [](void*) -> bool { return true; };
  hookSkillAddons();
  g_ready = true;
  fprintf(stderr, "skillhost items: gs item system ready (%s)\n", db.c_str());
  return true;
}

EquipCtx* items_new(bool female, void* owner) {
  if (!g_ready) return nullptr;
  EquipCtx* c = new EquipCtx();
  c->owner = owner;
  c->act = (unsigned char*)aligned_alloc(64, (kActiveImplSize + 63) / 64 * 64);
  memset(c->act, 0, kActiveImplSize);
  ActiveCtor(c->act);
  *(uintptr_t**)c->act = (female ? g_vtFemale : g_vtMale) + 2;
  actCtx()[c->act] = c;
  return c;
}

static void dropInv(EquipCtx* c) {
  if (c->invBuilt) InvDtor(c->inv);
  c->invBuilt = false;
}

void items_free(EquipCtx* c) {
  if (!c) return;
  c->owner = nullptr;  // the player goes: the addons deactivate on the gs imp only
  dropInv(c);
  actCtx().erase(c->act);
  *(const uintptr_t**)c->act = (const uintptr_t*)gsimage_sym("_ZTV10ActiveImpl") + 2;
  ActiveDtor(c->act);
  free(c->act);
  delete c;
}

// PlayerImpl::RefreshEquipment(true, false) without property_policy (the
// caller runs its own property update on the player).
static void refresh(EquipCtx* c) {
  for (int i = 0; i < kEquipSlots; i++) {
    void* it = InvAt(c->inv, (unsigned short)i);
    if (ItemInvalid(it)) continue;
    if (ItemCanActivate(it, c->inv, c->act)) ItemActivate(it, (unsigned short)i, c->inv, c->act);
    else ItemDeactivate(it, (unsigned short)i, c->act);
  }
}

void items_refresh(EquipCtx* c, unsigned char* prop) {
  if (!c || !c->invBuilt) return;
  memcpy(c->act + kPropOff, prop, kPropSize);
  c->prop = prop;
  refresh(c);
  memcpy(prop, c->act + kPropOff, kPropSize);
  c->prop = nullptr;
}

void items_load(EquipCtx* c, unsigned char* prop, const std::vector<ItemRec>& equipment) {
  if (!c) return;
  memcpy(c->act + kPropOff, prop, kPropSize);
  c->prop = prop;
  dropInv(c);
  memset(c->inv, 0, sizeof c->inv);
  InvCtor(c->inv, 3, kEquipSlots);
  InvSetOwner(c->inv, c->act);
  c->invBuilt = true;
  std::vector<DBItem> l;
  for (auto& r : equipment)
    if (r.tid && r.index >= 0 && r.index < kEquipSlots) l.push_back(toDB(r, r.index));
  DBList dl{l.data(), l.size()};
  InvInitFromDB(c->inv, &dl);
  refresh(c);
  memcpy(prop, c->act + kPropOff, kPropSize);
  c->prop = nullptr;
}

void items_reload(EquipCtx* c, unsigned char* prop, const std::vector<ItemRec>& equipment) {
  if (!c) return;
  if (c->invBuilt) {
    memcpy(c->act + kPropOff, prop, kPropSize);
    c->prop = prop;
    for (int i = 0; i < kEquipSlots; i++) {
      void* it = InvAt(c->inv, (unsigned short)i);
      if (!ItemInvalid(it)) ItemDeactivate(it, (unsigned short)i, c->act);
    }
    memcpy(prop, c->act + kPropOff, kPropSize);
    c->prop = nullptr;
  }
  items_load(c, prop, equipment);
}

// PlayerImpl::CheckCandDoEquipTransfer(eq, inv)
static bool checkTransfer(EquipCtx* c, void* bagItem, int eqIdx) {
  if (ItemInvalid(bagItem) || !ItemIsEquipment(bagItem)) return false;
  void* old = InvAt(c->inv, (unsigned short)eqIdx);
  if (ItemInvalid(old) && itemTid(old) == -1) return true;  // IsSlotEmpty
  if (ItemInvalid(old) || !ItemIsEquipment(old)) return false;
  if (!FirstDataPtr(g_dm, 0x1a)) return false;
  int enh = vcall<int>(body(old), 0x58, (const void*)old);  // EquipItem::GetEnhanceLevel
  unsigned char level = c->act[kPropOff];
  if (g_ptLoaded && EnhanceLvlMax(level) < enh) return false;
  void* bo = body(old);
  void* bn = body(bagItem);
  if (!bo || !bn || vcall<int>(bo, 0x30) != vcall<int>(bn, 0x30) || EquipMask(bo) != EquipMask(bn)) return false;
  unsigned char* gOld = InlayEssence(old, nullptr);
  unsigned char* gNew = InlayEssence(bagItem, nullptr);
  int gems = 0, holes = 0;
  for (int i = 0; gOld && i < gOld[0]; i++) if (*(int*)(gOld + 1 + 4 * i) > 0) gems++;
  for (int i = 0; gNew && i < gNew[0]; i++) if (*(int*)(gNew + 1 + 4 * i) <= 0) holes++;
  return holes >= gems;
}

EquipResult items_equip(EquipCtx* c, unsigned char* prop, const ItemRec& bagRec, int invIdx, int eqIdx) {
  EquipResult res;
  res.ret = 0x29;
  if (!c || !c->invBuilt || eqIdx < 0 || eqIdx >= kEquipSlots || invIdx < 0 || !bagRec.tid) return res;
  memcpy(c->act + kPropOff, prop, kPropSize);
  c->prop = prop;
  // the equip backpack slot as a gs Inventory (location 1)
  alignas(16) unsigned char bag[kInvSize];
  memset(bag, 0, sizeof bag);
  InvCtor(bag, 1, (unsigned long)invIdx + 1);
  InvSetOwner(bag, c->act);
  DBItem d = toDB(bagRec, invIdx);
  DBList dl{&d, 1};
  InvInitFromDB(bag, &dl);
  void* bagItem = InvAt(bag, (unsigned short)invIdx);
  void* old = InvAt(c->inv, (unsigned short)eqIdx);
  // PlayerImpl::CmdEquipItem: the item must fit the slot (Item equip_mask)
  bool ok = !ItemInvalid(bagItem) && (*(unsigned*)((char*)bagItem + 32) & (1u << eqIdx)) != 0;
  // PlayerImpl::DoEquipItem
  if (ok && body(bagItem) && !ItemCanActivate(bagItem, c->inv, c->act)) ok = false;
  if (ok && !checkTransfer(c, bagItem, eqIdx)) ok = false;
  if (ok) {
    // PlayerImpl::TransferEnhanceAndGem(eq, inv)
    if (!ItemInvalid(old) && ItemIsEquipment(old) && ItemIsEquipment(bagItem)) {
      int x = 0;
      ItemDeactivate(old, (unsigned short)eqIdx, c->act);
      int r = vcall<int>(body(old), 0xb0, old, bagItem, (void*)c->act, &x);  // EquipItem::TransferEnhanceAndGem
      if (r == 0 && !ItemIsBind(bagItem)) ItemBind(bagItem);
    }
    alignas(16) unsigned char a[kItemSize], b[kItemSize];
    ItemCtor(a);
    ItemCtor(b);
    InvRemove(bag, (unsigned short)invIdx, a);
    InvRemove(c->inv, (unsigned short)eqIdx, b);
    if (ItemIsEquipment(b) && body(b)) RstEnhanceLevel(body(b), b, 0);
    InvPut(c->inv, (unsigned short)eqIdx, a);
    InvPut(bag, (unsigned short)invIdx, b);
    ItemClear(a);
    ItemClear(b);
    ItemDtor(a);
    ItemDtor(b);
    refresh(c);
    // PlayerImpl::CmdEquipItem: bind on equip
    void* now = InvAt(c->inv, (unsigned short)eqIdx);
    if (ItemNeedBindOnEquip(now)) {
      ItemBindOnEquip(now);
      res.bound = true;
    }
    res.ret = 0;
    res.equipped = fromItem(now, eqIdx);
    res.unequipped = fromItem(InvAt(bag, (unsigned short)invIdx), invIdx);
    memcpy(prop, c->act + kPropOff, kPropSize);
  }
  InvDtor(bag);
  c->prop = nullptr;
  return res;
}

uint16_t items_equip_crc(EquipCtx* c, std::vector<unsigned char>* data) {
  if (!c || !c->invBuilt) return 0;
  unsigned a = 0, b = 0;
  alignas(16) unsigned char oct[64];
  memset(oct, 0, sizeof oct);
  OctetsCtor(oct);
  InvEquipData(c->inv, &a, &b, oct);
  size_t n = OctetsSize(oct);
  const unsigned char* p = (const unsigned char*)OctetsBegin(oct);
  uint16_t crc = (uint16_t)(Crc16(p, (int)n) ^ a);
  if (data) data->assign(p, p + n);
  OctetsDtor(oct);
  return crc;
}

void* items_dataman() { return g_ready ? g_dm : nullptr; }
bool items_pt_loaded() { return g_ready && g_ptLoaded; }

ItemRec items_from_data(const void* itemData, int index) {
  ItemRec r;
  if (!g_ready || !itemData) return r;
  alignas(16) unsigned char it[kItemSize];
  ItemCtor(it);
  if (MakeEntry(it, itemData)) r = fromItem(it, index);
  ItemClear(it);
  ItemDtor(it);
  return r;
}
