// Buffs (2026-12-17): gs BuffMan, BuffNotifier and active_seal for skillhost,
// written from the gs machine code (BuffMan::AddBuff 0x52d66a, __RawAddBuff,
// __RawDelBuff, OperationEnv, BuffOnTimer, __ScanTimeoutBuff, EF_*,
// BuffNotifier::Update / AddBuff / UpdateBuff / RemoveBuff, the
// ObjectInterface methods around them).
//
// The buffs themselves are libskill objects (Buff -> TimerBuff / SkillBuff ->
// UESKILL::SkillBuffN). libskill makes them through Substance::CreateInstance
// (ClassInfo registry, filled by libskill's static ClassInfo objects) and
// hands them to ObjectInterface::AddBuff(Buff*); their OnAttach / OnDetach
// change the properties (ObjectInterface::Enhance*), show icons
// (ObjectInterface::AddBuff(id, level, sender, time)), visual states and seals.
#include "buffs.h"
#include "fury.h"
#include "gsimage.h"
#include "wrapper.h"
#include "tasks.h"
#include "world_terrain.h"

#include <algorithm>
#include <climits>
#include <cstring>
#include <ctime>
#include <map>
#include <unordered_set>
#include <vector>

class Substance;

// ------------------------------------------------------------------ ClassInfo
// gs layout: +0x10 name, +0x18 guid, +0x20 creator, +0x28 base class, +0x30 1,
// +0x38 object size. libskill's own inline ClassInfo::CreateObject calls +0x20.
class ClassInfo {
 public:
  ClassInfo(const char* name, int guid, ClassInfo* base, Substance* (*create)(), unsigned long size);
  ~ClassInfo();
  static ClassInfo* GetRunTimeClass(int guid);
};

static std::map<int, ClassInfo*>& classes() {
  static auto* m = new std::map<int, ClassInfo*>();  // used by static constructors of libskill
  return *m;
}

ClassInfo::ClassInfo(const char* name, int guid, ClassInfo* base, Substance* (*create)(), unsigned long size) {
  char* p = (char*)this;
  *(const char**)(p + 0x10) = name;
  *(int*)(p + 0x18) = guid;
  *(void**)(p + 0x20) = (void*)create;
  *(ClassInfo**)(p + 0x28) = base;
  *(int*)(p + 0x30) = 1;
  *(unsigned long*)(p + 0x38) = size;
  if (guid != -1) classes()[guid] = this;
}
ClassInfo::~ClassInfo() {
  int guid = *(int*)((char*)this + 0x18);
  auto it = classes().find(guid);
  if (it != classes().end() && it->second == this) classes().erase(it);
}
ClassInfo* ClassInfo::GetRunTimeClass(int guid) {
  auto it = classes().find(guid);
  return it == classes().end() ? nullptr : it->second;
}

// CreateDerivedInstance<Buff>(guid): the buff id is the class guid
static Buff* createBuff(int guid) {
  ClassInfo* c = ClassInfo::GetRunTimeClass(guid);
  if (!c) return nullptr;
  auto create = *(Substance* (**)())((char*)c + 0x20);
  return create ? (Buff*)create() : nullptr;
}

// ------------------------------------------------------------------ Buff base
// gs Buff layout (libskill objects): vptr, +0x8 absolute timeout (seconds),
// +0xc end reason, +0x10 timer sequence, +0x14 attached, +0x15 dispelled,
// +0x16 deleted (the buff wants to go), +0x18 mask, +0x1c buff id (class
// guid), +0x20 sender, +0x28 ObjectInterface of the owner.
struct Buff {
  int GetTimeLeft();
  bool ResetTimeout();
  ClassInfo* GetRunTimeClass();
  void SetTimer(int ms);
};
struct BuffRaw {
  void** vt;
  int timeout;
  int endReason;
  int seq;
  bool attached, dispel, deleted;
  int mask;
  int id;
  int64_t sender;
  ObjectInterface oi;
};
static_assert(offsetof(BuffRaw, mask) == 0x18, "Buff mask");
static_assert(offsetof(BuffRaw, oi) == 0x28, "Buff oi");
static inline BuffRaw* R(Buff* b) { return (BuffRaw*)b; }

// virtual call by gs vtable offset (references pass as pointers)
template <class Ret, class... A>
static Ret vc(Buff* b, int off, A... a) {
  using F = Ret (*)(Buff*, A...);
  return ((F)(R(b)->vt[off / 8]))(b, a...);
}
enum {
  V_DELETE = 0x10, V_GETTYPEMASK = 0x38, V_GETPILENUM = 0x48, V_DECPILENUM = 0x50,
  V_SAVE = 0x18, V_LOAD = 0x20, V_ATTACH = 0xd0, V_DETACH = 0xe0, V_MODIFY = 0xe8, V_GETSCENE = 0x30, V_GETTIMEOUT = 0xf8, V_ONTIMER = 0x108,
};
// pools (BuffMan + 0x28 + 32 * i): event i goes to the buffs with mask bit i
enum {
  P_SEND_ATTACK, P_RECV_ATTACK, P_HEARTBEAT, P_ADJUST_DAMAGE, P_ATTACK_ENEMY, P_DAMAGE_ENEMY,
  P_BE_ATTACKED, P_BEFORE_DEATH, P_KILL_ENEMY, P_ADD_BUFF, P_ENEMY_DODGE, P_SWITCH_PROF,
  P_MOUNT_ON, P_MINING, P_CAST_SKILL, P_COUNT
};
static const int kPoolVfunc[P_COUNT] = {0x58, 0x60, 0x68, 0x70, 0x78, 0x88, 0x90, 0x98, 0xa8, 0xb0, 0x80, 0xa0, 0xb8, 0xc0, 0xc8};

static int nowSec() { return (int)time(nullptr); }  // UEBASE::Timer::GetSystemTime

static void attach(Buff* b) {
  if (!R(b)->attached) {
    vc<void>(b, V_ATTACH);
    R(b)->attached = true;
  }
}
static void detach(Buff* b) {
  if (R(b)->attached) {
    R(b)->attached = false;
    vc<void>(b, V_DETACH);
  }
}
static void release(Buff* b) {  // Buff::Release
  detach(b);
  vc<void>(b, V_DELETE);
}

extern char g_classBuff[] __asm__("_ZN4Buff11m_classBuffE");
ClassInfo* Buff::GetRunTimeClass() { return (ClassInfo*)g_classBuff; }
int Buff::GetTimeLeft() {
  BuffRaw* r = R(this);
  if (!r->timeout || !r->attached || r->deleted) return 0;
  return r->timeout - nowSec();
}
bool Buff::ResetTimeout() {
  BuffRaw* r = R(this);
  if (!r->timeout || !r->attached || r->deleted) return false;
  r->timeout = nowSec() + vc<int>(this, V_GETTIMEOUT);
  return true;
}

// Buff::SetTimer: MSG 0x7c to the owner after ms * 0.02 + 0.5 ticks (at most
// 0x13ff) -> ActiveImpl::MessageHandler -> BuffMan::BuffOnTimer(id, seq)
struct TimerEv { int64_t actor; int id; int seq; };
static std::multimap<uint64_t, TimerEv> g_timers;
static int g_seq = 0;
void Buff::SetTimer(int ms) {
  BuffRaw* r = R(this);
  r->seq = g_seq++;
  int ticks = (int)((float)ms * 0.02f + 0.5f);
  if (ticks > 0x13ff) ticks = 0x13ff;
  ActiveImpl* a = r->oi._imp;
  if (!a) return;
  g_timers.emplace(g_now + (uint64_t)ticks * 50, TimerEv{a->id.id, r->id, r->seq});
}

// ------------------------------------------------------------------ BuffMan
class BuffMan {
 public:
  explicit BuffMan(ActiveImpl* a) : owner(a) {}
  ActiveImpl* owner;
  std::multimap<int, Buff*> map;  // gs utl::static_multimap<int, Buff*> (+0x8)
  std::vector<Buff*> pool[P_COUNT];
  std::vector<Buff*> addQ, delQ;  // +0x208, +0x228
  int depth = 0;                  // +0x248 (OperationEnv)
  int nextTimeout = 0;            // +0x24c
  bool adding = false;            // the buffs added now are not for BuffData
  std::vector<Buff*> unsaved;     // those: they end with the stay in this world

  struct Env {
    BuffMan& m;
    explicit Env(BuffMan& x) : m(x) { ++m.depth; }
    ~Env() { if (--m.depth == 0) m.delayExecute(); }
  };

  using It = std::multimap<int, Buff*>::iterator;

  void forget(Buff* b) {
    unsaved.erase(std::remove(unsaved.begin(), unsaved.end(), b), unsaved.end());
    release(b);
  }
  void removeFromPool(Buff* b) {
    for (int i = 0; i < P_COUNT; i++) {
      if (!((R(b)->mask >> i) & 1)) continue;
      auto& v = pool[i];
      auto f = std::find(v.begin(), v.end(), b);
      if (f != v.end()) v.erase(f);
    }
  }
  void recordTimeout(int t) {
    if ((nextTimeout == 0 || nextTimeout > t) && t != 0) nextTimeout = t;
  }
  void rawAdd(Buff* b) {
    map.emplace(R(b)->id, b);
    if (adding) unsaved.push_back(b);
    for (int i = 0; i < P_COUNT; i++)
      if ((R(b)->mask >> i) & 1) pool[i].push_back(b);
    attach(b);
    int t = vc<int>(b, V_GETTIMEOUT);  // Buff::GetTimeout
    if (t > 0) {
      t += nowSec();
      R(b)->timeout = t;
      recordTimeout(t);
    }
    LOGV("skillhost: %lld buff %d added (mask 0x%x, %d s, sender %lld, props 0x%x)\n", (long long)owner->id.id, R(b)->id, R(b)->mask, t > 0 ? t - nowSec() : 0,
         (long long)R(b)->sender, (unsigned)(unsigned short)owner->pendingUpd);
    owner->buffSaveDirty = true;
    if (!owner->npc) tasks_buff_event(owner->id.id, (unsigned)R(b)->id);  // OnTaskGetBuff
  }
  void rawDel(Buff* b) {
    owner->buffSaveDirty = true;
    for (It it = map.lower_bound(R(b)->id); it != map.end() && it->first == R(b)->id; ++it) {
      if (it->second != b) continue;
      removeFromPool(b);
      forget(b);
      map.erase(it);
      return;
    }
    LOGI("skillhost: buff %d to delete not found\n", R(b)->id);
  }
  // OperationEnv::RemoveBuff(pair*&, reason)
  void removeEntry(It& it, int reason) {
    Buff* b = it->second;
    if (!R(b)->attached) { ++it; return; }
    R(b)->endReason = reason;
    LOGV("skillhost: %lld buff %d ends (reason %d)\n", (long long)owner->id.id, R(b)->id, reason);
    owner->buffSaveDirty = true;
    if (depth == 1) {
      removeFromPool(b);
      forget(b);
      it = map.erase(it);
      return;
    }
    detach(b);
    delQ.push_back(b);
    ++it;
  }
  // OperationEnv::RemoveBuff(Buff*, reason): always later
  void removeLater(Buff* b, int reason) {
    if (!R(b)->attached) return;
    R(b)->endReason = reason;
    detach(b);
    delQ.push_back(b);
  }
  // OperationEnv::DispelBuff(pair*&, int& num)
  void dispelEntry(It& it, int& num) {
    Buff* b = it->second;
    if (!R(b)->attached) { ++it; return; }
    int pile = vc<int>(b, V_GETPILENUM);
    if (num == 0 || num >= pile) {
      if (depth == 1) {
        removeFromPool(b);
        forget(b);
        it = map.erase(it);
        return;
      }
      detach(b);
      delQ.push_back(b);
    } else {
      vc<void>(b, V_DECPILENUM, (unsigned long)num);
    }
    ++it;
  }
  void envAdd(Buff* b) {  // OperationEnv::AddBuff
    if (depth == 1) rawAdd(b);
    else addQ.push_back(b);
    EF_AddBuff(R(b)->id);
  }
  void delayExecute() {
    if (!delQ.empty()) {
      ++depth;
      std::vector<Buff*> v;
      v.swap(delQ);
      for (Buff* b : v) rawDel(b);
      --depth;
    }
    if (!addQ.empty()) {
      std::vector<Buff*> v;
      v.swap(addQ);
      for (Buff* b : v) Add(b);
    }
  }

  // BuffMan::AddBuff: the mask of the new buff says what an existing one of
  // the same id does: 0x1000000 / 0x400000 replace it (same / other sender),
  // 0x2000000 / 0x800000 keep it and drop the new one.
  bool Add(Buff* b) {
    Env e(*this);
    int mask = R(b)->mask;
    int64_t sender = R(b)->sender;
    int id = R(b)->id;
    for (It it = map.lower_bound(id); it != map.end() && it->first == id;) {
      Buff* o = it->second;
      if (R(o)->sender == sender) {
        if (mask & 0x1000000) { removeEntry(it, 0); continue; }
        if ((mask & 0x2000000) && R(o)->attached) { vc<void>(b, V_DELETE); return false; }
      } else {
        if (mask & 0x400000) { removeEntry(it, 0); continue; }
        if ((mask & 0x800000) && R(o)->attached) { vc<void>(b, V_DELETE); return false; }
      }
      ++it;
    }
    envAdd(b);
    return true;
  }
  bool Remove(int id) {
    Env e(*this);
    bool any = false;
    for (It it = map.lower_bound(id); it != map.end() && it->first == id;) { any = true; removeEntry(it, 0); }
    return any;
  }
  bool Remove(Buff* b) {
    Env e(*this);
    for (It it = map.lower_bound(R(b)->id); it != map.end() && it->first == R(b)->id; ++it) {
      if (it->second == b) { removeEntry(it, 0); return true; }
    }
    return false;
  }
  void Dispel(int id, int num) {
    Env e(*this);
    It it = map.lower_bound(id);
    if (it == map.end() || it->first != id) return;
    do {
      R(it->second)->dispel = true;
      if (num == 0) removeEntry(it, 0);
      else dispelEntry(it, num);
    } while (it != map.end() && it->first == id && num > 0);
  }
  void DispelType(int typeMask) {
    Env e(*this);
    for (It it = map.begin(); it != map.end();) {
      if (vc<int>(it->second, V_GETTYPEMASK) & typeMask) {
        R(it->second)->dispel = true;
        removeEntry(it, 0);
      } else {
        ++it;
      }
    }
  }
  void ClearSpec(int mask) {
    Env e(*this);
    for (It it = map.begin(); it != map.end();) {
      if (R(it->second)->mask & mask) removeEntry(it, 0);
      else ++it;
    }
  }
  // buffs that belong to one map (the burning of the forest, the disguises of
  // the wars) end on any other
  void ClearScene(int tid) {
    Env e(*this);
    for (It it = map.begin(); it != map.end();) {
      int scene = vc<int>(it->second, V_GETSCENE);
      if (scene && scene != tid) removeEntry(it, 0);
      else ++it;
    }
  }
  bool Modify(int id, int type, void* data, unsigned long size) {
    It it = map.lower_bound(id);
    if (it == map.end() || it->first != id) return false;
    {
      Env e(*this);
      for (; it != map.end() && it->first == id; ++it) {
        Buff* b = it->second;
        if (!R(b)->attached) continue;
        vc<int>(b, V_MODIFY, type, data, size);
        if (R(b)->deleted) removeLater(b, 0);
      }
    }
    owner->buffSaveDirty = true;
    if (!owner->npc) tasks_buff_event(owner->id.id, (unsigned)id);
    return true;
  }
  bool Exist(int id) {
    for (It it = map.lower_bound(id); it != map.end() && it->first == id; ++it)
      if (R(it->second)->attached) return true;
    return false;
  }
  int Num(int id) {
    int n = 0;
    for (It it = map.lower_bound(id); it != map.end() && it->first == id; ++it) n++;
    return n;
  }
  int PileNum(int id) {
    int n = 0;
    for (It it = map.lower_bound(id); it != map.end() && it->first == id; ++it) n += vc<int>(it->second, V_GETPILENUM);
    return n;
  }
  int MaxLevel(int id) {
    int n = 0;
    for (It it = map.lower_bound(id); it != map.end() && it->first == id; ++it) n = std::max(n, vc<int>(it->second, V_GETPILENUM));
    return n;
  }
  int TimeLeft(int id) {
    It it = map.lower_bound(id);
    if (it == map.end() || it->first != id) return 0;
    return it->second->GetTimeLeft();
  }
  bool FindSender(int id, int64_t s, bool same) {
    for (It it = map.lower_bound(id); it != map.end() && it->first == id; ++it)
      if (R(it->second)->attached && (R(it->second)->sender == s) == same) return true;
    return false;
  }
  void OnTimer(int id, int seq) {  // BuffMan::BuffOnTimer
    Env e(*this);
    for (It it = map.lower_bound(id); it != map.end() && it->first == id; ++it) {
      if (R(it->second)->seq != seq) continue;
      if (vc<int>(it->second, V_ONTIMER) != 0) removeEntry(it, 2);
      return;
    }
  }
  void scanTimeout(int now) {
    Env e(*this);
    int next = INT_MAX;
    for (It it = map.begin(); it != map.end();) {
      int t = R(it->second)->timeout;
      if (t > 0 && next > t) next = t;
      if (t == 0 || t > now) { ++it; continue; }
      removeEntry(it, 1);
    }
    nextTimeout = next;
  }
  void Heartbeat(int tick) {
    EF(P_HEARTBEAT, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_HEARTBEAT], tick); });
    int now = nowSec();
    if (nextTimeout != 0 && nextTimeout <= now) scanTimeout(now);
    delayExecute();
  }

  // BuffMan::EF_*: the buffs of the pool; one that marked itself deleted
  // leaves the pool and goes
  template <class F>
  void EF(int p, F call) {
    Env e(*this);
    auto& v = pool[p];
    for (size_t i = 0; i < v.size();) {
      Buff* b = v[i];
      if (R(b)->attached) {
        call(b);
        if (R(b)->deleted) {
          R(b)->mask &= ~(1 << p);
          v.erase(v.begin() + i);
          removeLater(b, 0);
          continue;
        }
      }
      ++i;
    }
  }
  void EF_AddBuff(int id) { EF(P_ADD_BUFF, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_ADD_BUFF], id); }); }

  // actor removed: the buffs go without OnDetach (gs ~BuffMan -> Clear)
  // BuffMan::Save (gs 0x52e5e2): i32 2, u32 now, u32 n, n x {i32 id, u32 size,
  // Buff::Save}; only active buffs not yet run out, mask 0x100000 without 0x200000
  void Save(base_wrapper& w) {
    if (depth == 0) delayExecute();
    base_wrapper list;
    unsigned n = 0;
    for (auto& kv : map) {
      Buff* b = kv.second;
      if (!R(b)->attached || R(b)->deleted) continue;
      if (vc<int>(b, V_GETTIMEOUT) > 0 && b->GetTimeLeft() <= 0) continue;
      int mask = R(b)->mask;
      if (!(mask & 0x100000) || (mask & 0x200000)) continue;
      if (std::find(unsaved.begin(), unsaved.end(), b) != unsaved.end()) continue;
      list << (int)R(b)->id;
      base_wrapper one;
      vc<void>(b, V_SAVE, &one);
      list << (unsigned long)one.size();
      list.push_back(one.data(), one.size());
      n++;
    }
    w << (int)2 << (unsigned)nowSec() << n;
    if (n) w.push_back(list.data(), list.size());
  }
  // BuffMan::Load (gs 0x52e8d8) + __RawAddSavedBuff: the time offline does not
  // count unless mask 0x40000; buffs run out meanwhile are dropped.
  void Load(base_wrapper& w) {
    int ver = 0;
    unsigned saved = 0, n = 0;
    w >> ver;
    if (ver != 2) { LOGI("skillhost: %lld saved buffs version %d\n", (long long)owner->id.id, ver); return; }
    w >> saved >> n;
    try {
      loadList(w, saved, n);
    } catch (const char*) {
      LOGI("skillhost: %lld saved buffs cut short\n", (long long)owner->id.id);
    }
    owner->buffSaveDirty = true;  // gogs gets the set now (with this time)
  }
  void loadList(base_wrapper& w, unsigned saved, unsigned n) {
    for (unsigned i = 0; i < n && !w.is_eof(); i++) {
      int id = 0;
      unsigned size = 0;
      w >> id >> size;
      size_t start = w.offset();
      Buff* b = createBuff(id);
      if (!b) { LOGI("skillhost: %lld saved buff %d unknown\n", (long long)owner->id.id, id); w.shift((int)size); continue; }
      R(b)->id = id;
      R(b)->oi = ObjectInterface(owner);
      bool ok = vc<bool>(b, V_LOAD, &w);
      if (!ok) {
        w.shift((int)(start + size - w.offset()));
        vc<void>(b, V_DELETE);
        continue;
      }
      if (w.offset() != start + size) w.shift((int)(start + size - w.offset()));
      if (!(R(b)->mask & 0x40000) && vc<int>(b, V_GETTIMEOUT) > 0) R(b)->timeout += nowSec() - (int)saved;
      if (vc<int>(b, V_GETTIMEOUT) > 0 && b->GetTimeLeft() <= 0) { vc<void>(b, V_DELETE); continue; }
      map.emplace(id, b);  // __RawAddSavedBuff
      for (int k = 0; k < P_COUNT; k++)
        if ((R(b)->mask >> k) & 1) pool[k].push_back(b);
      vc<void>(b, V_ATTACH);
      recordTimeout(R(b)->timeout);
      LOGV("skillhost: %lld saved buff %d back (%d s left)\n", (long long)owner->id.id, id, b->GetTimeLeft());
    }
  }
  void Free() {
    for (auto& kv : map) vc<void>(kv.second, V_DELETE);
    map.clear();
    for (auto& v : pool) v.clear();
    addQ.clear();
    delQ.clear();
    unsaved.clear();
  }
};

// ------------------------------------------------------------------ notifier
static void sendIconsTo(ActiveImpl* a, const XID& to) {
  int now = nowSec();
  Out p;
  p.u16(50).i64(a->id.id).u16((uint16_t)a->icons.size());  // object_buff_notify
  for (BuffIcon ic : a->icons) {
    if (ic.end) ic.persist = std::max(ic.end - now, 0);
    p.raw(&ic, sizeof ic);
  }
  sendS2C(S2C_SELF, to, p);
}
// BuffNotifier::UpdateSubscibeList: to the player itself and whoever selected it
static void sendIcons(ActiveImpl* a) {
  a->iconsDirty = false;
  if (a->quiet) return;
  if (!a->npc) sendIconsTo(a, a->id);
  for (auto& kv : g_actors) {
    ActiveImpl* p = kv.second;
    if (p != a && !p->npc && p->target.id == a->id.id) sendIconsTo(a, p->id);
  }
}
// Dispatcher::update_visual_state: the visual states that are on, around
static void sendVisual(ActiveImpl* a) {
  a->visualDirty = false;
  if (a->quiet) return;
  std::vector<unsigned char> on;
  for (int i = 0; i < 128; i++)
    if (a->visual[i] > 0) on.push_back((unsigned char)i);
  Out p;
  p.u16(61).i64(a->id.id).u8((uint8_t)on.size()).raw(on.data(), on.size());
  sendS2C(S2C_AROUND, a->id, p);
}
static void notifierUpdate(ActiveImpl* a) {  // BuffNotifier::Update(imp, false)
  if (a->visualDirty) sendVisual(a);
  if (a->iconsDirty) sendIcons(a);
}

// ------------------------------------------------------------------ host side
// Our actors. libskill also gets ObjectInterfaces of gs ActiveImpls: the gs
// item system (items.cpp) activates equipment on a gs ActiveImpl of its own
// (EquipCtx), and libskill calls back ObjectInterface::RemoveBuff etc. with
// it. Those calls must not touch our fields: they do what the stubs did
// (nothing, 0), as before the buffs.
static std::unordered_set<const ActiveImpl*>& ours_set() {
  static auto* s = new std::unordered_set<const ActiveImpl*>();
  return *s;
}
static inline bool ours(const ActiveImpl* a) { return a && ours_set().count(a) != 0; }

ActiveImpl::ActiveImpl() { memset(prop, 0, sizeof prop); ours_set().insert(this); buffs_init(this); }
ActiveImpl::~ActiveImpl() {
  ours_set().erase(this);
  buffs_free(this);
  items_free(eq);
}

static void sendBuffSave(ActiveImpl* a);
bool actor_ours(const ActiveImpl* a) { return ours(a); }
void buffs_init(ActiveImpl* a) { a->buffs = new BuffMan(a); }
void buffs_free(ActiveImpl* a) {
  if (!a->buffs) return;
  a->quiet = true;
  a->buffs->Free();
  delete a->buffs;
  a->buffs = nullptr;
}
void buffs_heartbeat(ActiveImpl* a) {
  if (a->buffs) a->buffs->Heartbeat(1);
  notifierUpdate(a);
}
void buffs_tick() {
  while (!g_timers.empty() && g_timers.begin()->first <= g_now) {
    TimerEv ev = g_timers.begin()->second;
    g_timers.erase(g_timers.begin());
    ActiveImpl* a = findID(ev.actor);
    if (a && a->buffs) a->buffs->OnTimer(ev.id, ev.seq);
  }
}
// What ObjectInterface::~ObjectInterface does in gs (property_policy updates by
// the _update_flag bits, then the properties to the client), once per request
// or tick here: the Buff objects keep their own ObjectInterface for good.
void buffs_flush() {
  for (auto& kv : g_actors) {
    ActiveImpl* a = kv.second;
    if (a->pendingUpd) {
      LOGV("skillhost: %lld properties changed by buffs (0x%x)\n", (long long)a->id.id, (unsigned)(unsigned short)a->pendingUpd);
      a->pendingUpd = 0;
      updateProps(a);
      a->propsDirty = true;
    }
    if (a->propsDirty) {
      a->propsDirty = false;
      sendProps(a);
      if (!a->npc) sendFullProps(a);
    }
    notifierUpdate(a);
    fury_flush(a);
    if (a->buffSaveDirty) {
      a->buffSaveDirty = false;
      if (!a->npc && a->buffs) sendBuffSave(a);
    }
  }
}
// gogs keeps the last BuffMan::Save for RoleDetail.BuffData:
// 0x93 {i64 role, u32 n, n bytes} when it changed
static void sendBuffSave(ActiveImpl* a) {
  base_wrapper w;
  a->buffs->Save(w);
  std::vector<unsigned char> b((unsigned char*)w.data(), (unsigned char*)w.data() + w.size());
  // byte 4..8 is the save time: compare without it
  if (b.size() == a->buffSaved.size() && b.size() >= 8 && std::equal(b.begin() + 8, b.end(), a->buffSaved.begin() + 8)) return;
  a->buffSaved = b;
  Out o;
  o.i64(a->id.id).u32((uint32_t)b.size()).raw(b.data(), b.size());
  sendFrame(0x93, o);
}
void buffs_load(ActiveImpl* a, const unsigned char* p, size_t n) {
  if (!a->buffs || n < 12) return;
  base_wrapper w;
  w.buf.assign(p, p + n);
  a->buffs->Load(w);
}
void buffs_subscribe(ActiveImpl* who, ActiveImpl* target) {
  if (who && target && !who->npc && who != target) sendIconsTo(target, who->id);
}
void buffs_before_death(ActiveImpl* a) {
  if (!ours(a)) return;
  if (!a->buffs) return;
  a->buffs->EF(P_BEFORE_DEATH, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_BEFORE_DEATH]); });
  a->buffs->ClearSpec(0x20000);
}
void buffs_clear_spec(ActiveImpl* a, int mask) {
  if (ours(a) && a->buffs) a->buffs->ClearSpec(mask);
}
void buffs_enter_map(ActiveImpl* a, int mapTid, bool left) {
  if (!ours(a) || !a->buffs) return;
  if (left) a->buffs->ClearSpec(0x80000);
  a->buffs->ClearScene(mapTid);
}
void buffs_translate_send(ActiveImpl* a, const XID& target, AttackMSG& m) {
  if (!ours(a)) return;
  if (a->buffs) a->buffs->EF(P_SEND_ATTACK, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_SEND_ATTACK], &target, &m); });
}
void buffs_translate_recv(ActiveImpl* a, const XID& att, AttackMSG& m) {
  if (!ours(a)) return;
  if (a->buffs) a->buffs->EF(P_RECV_ATTACK, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_RECV_ATTACK], &att, &m); });
}
void buffs_be_attacked(ActiveImpl* a, const XID& att, const attacker_info_t& ai, int dmg, bool crit, char mode, int flags) {
  if (!ours(a)) return;
  if (a->buffs)
    a->buffs->EF(P_BE_ATTACKED, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_BE_ATTACKED], &att, &ai, dmg, crit, mode, flags); });
}
void buffs_cast_skill(ActiveImpl* a, unsigned short skill) {
  if (!ours(a)) return;
  if (a->buffs) a->buffs->EF(P_CAST_SKILL, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_CAST_SKILL], skill); });
}
enum { SEAL_SILENT = 0, SEAL_DIET = 1, SEAL_IDLE = 2, SEAL_DRIFT = 3, SEAL_FALL = 4, SEAL_MELEE = 5, SEAL_ROOT = 6 };
bool buffs_silent(ActiveImpl* a) { return ours(a) && a->seal[SEAL_SILENT] > 0; }
bool buffs_idle(ActiveImpl* a) { return ours(a) && a->seal[SEAL_IDLE] > 0; }
bool buffs_dizzy(ActiveImpl* a) {  // ActiveImpl::HaveDizzySealMode
  return ours(a) && (a->seal[SEAL_SILENT] > 0 || a->seal[SEAL_IDLE] > 0 || a->seal[SEAL_DRIFT] > 0 || a->seal[SEAL_FALL] > 0);
}

// task.cpp side (quest buffs): gs TaskInterface uses buff id + 0xfff
bool host_buff_exist(int64_t role, int id) { ActiveImpl* a = findID(role); return a && a->buffs && a->buffs->Exist(id); }
int host_buff_level(int64_t role, int id) { ActiveImpl* a = findID(role); return a && a->buffs ? a->buffs->MaxLevel(id) : 0; }
int host_buff_time_left(int64_t role, int id) { ActiveImpl* a = findID(role); return a && a->buffs ? a->buffs->TimeLeft(id) : 0; }
void host_buff_remove(int64_t role, int id) { if (ActiveImpl* a = findID(role)) if (a->buffs) a->buffs->Remove(id); }
void host_buff_deliver(int64_t role, unsigned id, bool keep) {
  ActiveImpl* a = findID(role);
  if (!a || a->npc) return;
  if (a->buffs) a->buffs->adding = !keep;
  int r = a->skill.AddSkillBuff(ObjectInterface(a), (unsigned short)id, false, 0);  // TaskInterface::DeliverBuff
  if (a->buffs) a->buffs->adding = false;
  LOGV("skillhost: %lld quest buff %u -> %d\n", (long long)role, id, r);
}
// gogs ladder.go: a skill buff of a player or an NPC on (what 0; not saved) or
// off (1), or the buff id off (2).
void host_skill_buff(int64_t id, unsigned buff, int what) {
  ActiveImpl* a = findID(id);
  if (!a || !a->buffs) return;
  if (what == 2) {
    a->buffs->Remove(buff);
  } else if (what == 1) {
    a->skill.DelSkillBuff(ObjectInterface(a), (unsigned short)buff);
  } else {
    a->buffs->adding = true;
    int r = a->skill.AddSkillBuff(ObjectInterface(a), (unsigned short)buff, false, 0);
    a->buffs->adding = false;
    LOGV("skillhost: %lld skill buff %u -> %d\n", (long long)id, buff, r);
  }
}
// EventRegion::IsEventReqSuc: the level of a skill buff + 1, 0 without it.
int host_skill_buff_level(int64_t id, unsigned buff) {
  ActiveImpl* a = findID(id);
  if (!a || !a->buffs) return -1;
  if (!a->skill.HasBuff((unsigned short)buff, ObjectInterface(a))) return 0;
  ObjectInterface o(a);
  return std::min(std::max(a->skill.GetBuffLevel(o, (unsigned short)buff), 0), 254) + 1;
}

// ------------------------------------------------------------------ ObjectInterface
#define A (_imp)
static inline void upd(ObjectInterface* oi, int flag) {
  oi->_update_flag |= (short)flag;
  oi->_imp->pendingUpd |= (short)flag;
}

ObjectInterface::~ObjectInterface() {
  if (ours(_imp) && (_update_flag & 0x1fff)) _imp->pendingUpd |= _update_flag;
}

bool ObjectInterface::AddBuff(Buff* b) {
  if (!ours(_imp)) return {};
  return A->buffs && A->buffs->Add(b); }
bool ObjectInterface::RemoveBuff(int id) {
  if (!ours(_imp)) return {};
  return A->buffs && A->buffs->Remove(id); }
void ObjectInterface::DispelBuff(int id, int num) {
  if (!ours(_imp)) return;
  if (A->buffs) A->buffs->Dispel(id, num); }
void ObjectInterface::DispelBuff(int typeMask) {
  if (!ours(_imp)) return;
  if (A->buffs) A->buffs->DispelType(typeMask); }
bool ObjectInterface::ModifyBuff(int id, int type, void* data, unsigned long size) {
  if (!ours(_imp)) return {};
  return A->buffs && A->buffs->Modify(id, type, data, size); }
bool ObjectInterface::IsBuffExist(int id) {
  if (!ours(_imp)) return {};
  return A->buffs && A->buffs->Exist(id); }
void ObjectInterface::BuffAdjustDamage(float& dmg, const XID& att, const AttackMSG& m, int& flags) {
  if (!ours(_imp)) return;
 
  if (A->buffs) A->buffs->EF(P_ADJUST_DAMAGE, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_ADJUST_DAMAGE], &dmg, &att, &m, &flags); });
}
void ObjectInterface::OnSkillCast(unsigned short skill, const XID&) {
  if (!ours(_imp)) return;
  buffs_cast_skill(A, skill); }

// gs ObjectInterface::SendAttackFeedBack -> MSG 0x28 to the attacker ->
// ActiveImpl::MessageHandler: 1 attack (EF_AttackEnemy, attack HP/MP steal at
// 5 %), 2 damage, 4 kill (target level? gs Object + 0xf0, NPC template id), 8 dodge
static void attackFeedBack(ActiveImpl* att, XID from, int flags, int lvl, int tid) {
  if (!att->buffs || att->dead) return;
  BuffMan* m = att->buffs;
  if (flags & 1) {
    m->EF(P_ATTACK_ENEMY, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_ATTACK_ENEMY], &from); });
    int hpSteal = att->gsf<int>(0x136c), mpSteal = att->gsf<int>(0x1370);
    if (hpSteal > 0 && std::uniform_real_distribution<double>(0, 1)(g_rng) < 0.05) {
      ObjectInterface aoi(att);
      aoi.Heal(att->id, (unsigned long)hpSteal, true);
    }
    if (mpSteal > 0 && std::uniform_real_distribution<double>(0, 1)(g_rng) < 0.05) {
      att->mp() = std::min(att->mp() + mpSteal, att->maxMP());  // ActiveImpl::IncMP
      att->propsDirty = true;
    }
  }
  if (flags & 2) m->EF(P_DAMAGE_ENEMY, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_DAMAGE_ENEMY], &from); });
  if (flags & 4) m->EF(P_KILL_ENEMY, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_KILL_ENEMY], &from, lvl, tid); });
  if (flags & 8) m->EF(P_ENEMY_DODGE, [&](Buff* b) { vc<void>(b, kPoolVfunc[P_ENEMY_DODGE], &from); });
}
void ObjectInterface::SendAttackFeedBack(const XID& to, int flags) {
  if (!ours(_imp)) return;
  ActiveImpl* att = find(to);
  if (!att) return;
  post_msg([to = att->id.id, from = A->id, flags, lvl = A->level(), tid = A->npc ? A->tid : 0] {
    if (ActiveImpl* att = findID(to)) attackFeedBack(att, from, flags, lvl, tid);
  });
}

// BuffNotifier icons
void ObjectInterface::AddBuff(unsigned short id, short lvl, long sender, int time) {
  if (!ours(_imp)) return;
 
  A->icons.push_back(BuffIcon{id, lvl, time, time > 0 ? nowSec() + time : 0, sender});
  A->iconsDirty = true;
}
void ObjectInterface::UpdateBuff(unsigned short id, short lvl, long sender, int time) {
  if (!ours(_imp)) return;
 
  for (BuffIcon& ic : A->icons) {
    if (ic.id != id || ic.sender != sender) continue;
    ic.level = lvl;
    ic.persist = time;
    ic.end = time > 0 ? nowSec() + time : 0;
    A->iconsDirty = true;
  }
}
void ObjectInterface::RemoveBuff(unsigned short id, short lvl, long sender) {
  if (!ours(_imp)) return;
 
  for (size_t i = 0; i < A->icons.size(); i++) {
    BuffIcon& ic = A->icons[i];
    if (ic.id == id && ic.sender == sender && ic.level == lvl) {
      A->icons.erase(A->icons.begin() + i);
      A->iconsDirty = true;
      break;
    }
  }
}
void ObjectInterface::SyncBuffInfo() {
  if (!ours(_imp)) return;
  notifierUpdate(A); }
void ObjectInterface::IncVisualState(unsigned short v) {
  if (!ours(_imp)) return;
 
  if (v > 127) return;
  if (++A->visual[v] == 1) A->visualDirty = true;
  if (A->visualDirty) sendVisual(A);
}
void ObjectInterface::DecVisualState(unsigned short v, unsigned short n) {
  if (!ours(_imp)) return;
 
  if (v > 127) return;
  A->visual[v] -= n;
  if (A->visual[v] < 0) A->visual[v] = 0;
  if (A->visual[v] == 0) A->visualDirty = true;
  if (A->visualDirty) sendVisual(A);
}
// ActiveImpl::SendBuffTakeEffect: object_buff_takeeffect to that player and to self
void ObjectInterface::SendBuffTakeEffect(long who, unsigned short buff) {
  if (!ours(_imp)) return;
 
  if (A->quiet) return;
  Out p;
  p.u16(51).i64(A->id.id).u16(buff);
  ActiveImpl* w = findID(who);
  if (w && !w->npc) sendS2C(S2C_SELF, w->id, p);
  if (!A->npc && w != A) sendS2C(S2C_SELF, A->id, p);
}

// buff decay (ActiveImpl + 0x2518..0x2524)
void ObjectInterface::EnableBuffDecay(float r, int t) {
  if (!ours(_imp)) return;
  A->decayRatio = r; A->decayTime = t; }
void ObjectInterface::DisableBuffDecay() {
  if (!ours(_imp)) return;
  A->decayRatio = 0; A->decayTime = 0; }
bool ObjectInterface::IsEnableBuffDecay(float& r, int& t) {
  if (!ours(_imp)) return {};
 
  r = A->decayRatio;
  t = A->decayTime;
  return A->decayRatio > 0 && A->decayTime > 0;
}
int ObjectInterface::GetBuffDecayTimes() {
  if (!ours(_imp)) return {};
  return A->decayTimes; }
void ObjectInterface::IncreaseBuffDecayTimes() {
  if (!ours(_imp)) return;
 
  A->decayTimes++;
  if (A->decayTimeout <= 0) A->decayTimeout = 6;
}
void ObjectInterface::DecreaseBuffDecayTimeout() {
  if (!ours(_imp)) return;
 
  if (A->decayTimeout <= 0) return;
  if (--A->decayTimeout == 0) A->decayTimes = 0;
}
float ObjectInterface::GetBuffDurationFadeRatio(unsigned long i) {
  if (!ours(_imp)) return {};
 
  if (i > 0x1f) return 0;
  float f = A->gsf<float>(0x137c + 4 * (int)i);
  if (f > 2.f) f = 2.f;
  if (f < 0.f) f = 0.f;
  return f;
}
void ObjectInterface::EnhanceBuffDurationFadeRatio(unsigned long i, float v) {
  if (!ours(_imp)) return;
 
  if (i <= 0x1f) A->gsf<float>(0x137c + 4 * (int)i) += v;
}
int ObjectInterface::GetBuffEvade() {
  if (!ours(_imp)) return {};
  return A->gsf<int>(0x13fc); }
int ObjectInterface::GetImmuneMask() {
  if (!ours(_imp)) return {};
  return A->gsf<int>(0x135c) | A->gsf<int>(0x1360); }
void ObjectInterface::UpdateImmuneMask(int m) {
  if (!ours(_imp)) return;
  A->objImmune = m; }
int ObjectInterface::GetEvade() {
  if (!ours(_imp)) return {};
  return A->gsf<int>(0x3c4); }
int ObjectInterface::GetHPGen(unsigned long i) {
  if (!ours(_imp)) return {};
  return i <= 1 ? A->gsf<int>(0x2ec + 4 * (int)i) : 0; }

// Enhance*: field (gs ActiveImpl offset) += v, property_policy update bits
#define ENH_I(name, off, flag) \
  void ObjectInterface::name(int v) { if (!ours(_imp)) return; A->gsf<int>(off) += v; upd(this, flag); LOGV("skillhost: %lld " #name " %d\n", (long long)A->id.id, v); }
#define ENH_I2(name, off1, off2, flag) \
  void ObjectInterface::name(int v) { if (!ours(_imp)) return; A->gsf<int>(off1) += v; A->gsf<int>(off2) += v; upd(this, flag); LOGV("skillhost: %lld " #name " %d\n", (long long)A->id.id, v); }
#define ENH_F(name, off, flag) \
  void ObjectInterface::name(float v) { if (!ours(_imp)) return; A->gsf<float>(off) += v; upd(this, flag); LOGV("skillhost: %lld " #name " %g\n", (long long)A->id.id, v); }
#define ENH_A(name, off, maxIdx, flag) \
  void ObjectInterface::name(unsigned long i, int v) { if (!ours(_imp) || i > maxIdx) return; A->gsf<int>(off + 4 * (int)i) += v; upd(this, flag); }

ENH_I(EnhanceHit, 0x530, 0x10)
ENH_I(EnhanceRout, 0x594, 0x800)
ENH_I(EnhanceBlock, 0x598, 0x800)
ENH_I(EnhanceEvade, 0x538, 0x8)
ENH_I(EnhanceMaxHP, 0x448, 0x1)
ENH_F(EnhanceSpeed, 0x520, 0x40)
ENH_I(EnhanceBelief, 0x5b0, 0x1000)
ENH_I2(EnhanceDamage, 0x540, 0x544, 0x10)
ENH_I(EnhanceImpale, 0x59c, 0x800)
ENH_I(EnhancePierce, 0x574, 0x20)
ENH_I(EnhanceAgility, 0x5a8, 0x1000)
ENH_I(EnhanceDefense, 0x550, 0x8)
ENH_I(EnhanceCritRate, 0x564, 0x20)
ENH_I(EnhanceStrength, 0x5a4, 0x1000)
ENH_I(EnhanceBuffEvade, 0x13fc, 0)
ENH_I(EnhanceFortitude, 0x5a0, 0x800)
ENH_I(EnhanceScaleMaxHP, 0x8c8, 0x1)
ENH_I(EnhanceScaleSpeed, 0x99c, 0x40)
ENH_I2(EnhanceScaleDamage, 0x9b4, 0x9b8, 0x400)
ENH_I(EnhanceAttackMaster, 0x5b8, 0x200)
ENH_I(EnhanceAttackResist, 0x5bc, 0x200)
ENH_I(EnhanceConstitution, 0x5b4, 0x1000)
ENH_I(EnhanceIntelligence, 0x5ac, 0x1000)
ENH_I(EnhanceScaleDefense, 0x9bc, 0x8)
ENH_I(EnhanceImpairCritRate, 0x56c, 0x20)
ENH_F(EnhancePVPDamageRatio, 0x888, 0x400)
ENH_F(EnhancePVPDefenseRatio, 0x890, 0x8)
ENH_A(EnhanceHPGen, 0x45c, 1ul, 0x4)
ENH_A(EnhanceMaster, 0x4e0, 0xeul, 0x100)
ENH_A(EnhanceResist, 0x4a4, 0xeul, 0x100)
ENH_A(EnhancePropDef, 0x490, 0xeul, 0x100)

// element damage; 11 = the element of the profession and branch (gs table 0xb13980)
void ObjectInterface::EnhancePropDmg(unsigned long i, int v) {
  if (!ours(_imp)) return;
 
  if (i == 11) {
    static const int tab[6][2] = {{2, 3}, {4, 1}, {1, 0}, {3, 4}, {0, 2}, {2, 1}};
    int prof = A->prof(), branch = GetBranch();
    if (branch <= 0) branch = 1;  // gogs has no branch yet
    if (prof == 0 || prof > 6 || branch > 2) return;
    i = (unsigned long)tab[prof - 1][branch - 1];
  }
  if (i > 0xe) return;
  A->gsf<int>(0x47c + 4 * (int)i) += v;
  upd(this, 0x100);
}
void ObjectInterface::EnhanceHealAddonRatio(float v, char both) {
  if (!ours(_imp)) return;
 
  A->gsf<float>(0x1404) += v;
  if (both) {
    A->gsf<float>(0x1414) += v;
    upd(this, 0x200);
  }
  if (A->gsf<float>(0x1404) < -1.f) A->gsf<float>(0x1404) = -1.f;
  if (A->gsf<float>(0x1414) < -1.f) A->gsf<float>(0x1414) = -1.f;
}
void ObjectInterface::EnhanceBreakAddonRatio(float v) {
  if (!ours(_imp)) return;
 
  A->gsf<float>(0x1378) += v;
  if (A->gsf<float>(0x1378) < 0.f) A->gsf<float>(0x1378) = 0.f;
}
void ObjectInterface::EnhanceFinalDamageFadeRatio(int v) {
  if (!ours(_imp)) return;
   // active_prop::IncFinalDamageFadeRatio
  int& f = *(int*)(A->prop + 0x12c0);
  f += v;
  if (f > 1000) f = 1000;
}
void ObjectInterface::EnhanceExpIncRatio(float v) {
  if (!ours(_imp)) return;
  A->expBuffs += v;  // host.cpp incExp
  LOGV("skillhost: %lld exp from buffs %+g = %g\n", (long long)A->id.id, v, A->expBuffs);
}
// max / min run speed (active_prop + 0x12c4 / 0x12c8); gs puts 15 back as the
// max, skillhost keeps its default 20 (opAddPlayer)
void ObjectInterface::SetSpeedLimit(bool isMax, bool on, float v) {
  if (!ours(_imp)) return;
 
  LOGV("skillhost: %lld SetSpeedLimit %d %d %g\n", (long long)A->id.id, isMax, on, v);
  if (isMax) A->gsf<float>(0x140c) = on ? v : 20.f;
  else A->gsf<float>(0x1410) = on ? v : 0.f;
  upd(this, 0x40);
}

// ActiveImpl::Heal through ObjectInterface::Heal: + heal addon, * (1 + heal
// addon ratio); player_be_healed to the healed, notify_healer to the healer
void ObjectInterface::Heal(const XID& healer, unsigned long amount, bool notify) {
  if (!ours(_imp)) return;
  if (world_instance_type(A->world) == kInstMaze) return;  // nothing heals in the oracle maze
  int64_t x = (int64_t)amount + A->gsf<int>(0x3fc);
  float f = (float)x + (float)x * A->gsf<float>(0x1404);
  int amt = f <= 0 ? 0 : f >= 2.0e9f ? 2000000000 : (int)f;
  if (A->dead || A->prop[4824]) return;  // zombie or rage state
  int healed = 0;
  if (A->hp() < A->maxHP()) {
    healed = std::min(amt, A->maxHP() - A->hp());
    A->hp() += healed;
  }
  if (healed) sendHP(A, XID(-1, 0));
  if (!notify || A->quiet) return;
  if (!A->npc) {
    Out p;
    p.u16(169).i64(healer.id).i32(healed);  // player_be_healed
    sendS2C(S2C_SELF, A->id, p);
  }
  ActiveImpl* h = find(healer);
  if (h && !h->npc && h != A) {
    Out p;
    p.u16(170).i64(A->id.id).i32(healed);  // notify_healer
    sendS2C(S2C_SELF, h->id, p);
  }
}

// active_seal: counters; the first one on / the last one off changes the
// object state (Object + 0xf0) and gogs sends self_notify_seal /
// self_dispel_seal / object_seal_change (0x92 {i64 id, u64 state, u64 bit, u8 on}).
static void setSeal(ActiveImpl* a, int idx, bool on, uint64_t bit) {
  signed char& c = a->seal[idx];
  bool was = c > 0;
  c += on ? 1 : -1;
  if (c < 0) c = 0;
  bool now = c > 0;
  if (was == now) return;
  if (now) a->sealState |= bit;
  else a->sealState &= ~bit;
  if (now && (idx == SEAL_SILENT || idx == SEAL_IDLE)) {  // ActiveImpl::OnSilent / OnIdle end the skill session
    stopCast(a);
    a->queued.clear();
  }
  if (a->quiet) return;
  Out o;
  o.i64(a->id.id).u64(a->sealState).u64(bit).u8(now ? 1 : 0);
  sendFrame(0x92, o);
}
void buffs_set_idle(ActiveImpl* a, bool on) {
  if (ours(a)) setSeal(a, SEAL_IDLE, on, 0x80000000ull);
}
void ObjectInterface::SetSilentSeal(bool on) {
  if (!ours(_imp)) return;
  setSeal(A, SEAL_SILENT, on, 0x20000000ull); }
void ObjectInterface::SetRootSeal(bool on) {
  if (!ours(_imp)) return;
  setSeal(A, SEAL_ROOT, on, 0x10000000ull); }
void ObjectInterface::SetIdleSeal(bool on) {
  if (!ours(_imp)) return;
  setSeal(A, SEAL_IDLE, on, 0x80000000ull); }
