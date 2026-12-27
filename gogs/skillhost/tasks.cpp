// tasks: gs quests (libtask.so) for gogs. See tasks.h and ../docs/GOGS.md,
// section "Квести (libtask)".
//
// How it is wired:
// - libtask.so is linked like libskill.so. Its imports of gs functions get
//   stubs (gen_stubs.py) so that it loads; tasks_init then points its GOT
//   entries to the gs image (gsimage.cpp) for everything gs code may do here
//   (elementdataman, lua, the pool allocator, the quest-data-only methods of
//   TaskInterface) and leaves our own TaskInterface methods (below) in place.
// - gs TaskInterface methods that read or change the player (PlayerImpl) are
//   replaced in the gs image too (a jump at their entry), so the gs logic
//   that stays (GS_OnTaskCheckFinish, OnHeartbeat, ...) calls ours. The ones
//   we do not have return 0 (logged once with -v).
// - TaskInterface::_imp points to our TaskCtx instead of a gs PlayerImpl.
#include "tasks.h"
#include "gsimage.h"
#include "items.h"
#include "reward.h"

#include <dlfcn.h>
#include <elf.h>
#include <link.h>
#include <sys/mman.h>
#include <unistd.h>
#include <cstdarg>
#include <cstdio>
#include <algorithm>
#include <climits>
#include <cstdlib>
#include <cstring>
#include <ctime>
#include <map>
#include <tuple>
#include <strings.h>
#include <set>
#include <string>
#include <vector>

// ------------------------------------------------------------------ gs / libtask types
struct PlayerImpl;
struct ATaskTemplMan;
struct ATaskTempl;
struct ActiveTaskList;
struct ActiveTaskEntry;
struct FinishedTaskList;
struct TaskFinishCounterMap;
struct PlayerTaskData;
struct lua_State;
struct World;
struct UERegion;
struct special_award { unsigned id, param; };
struct MapPos { int map; float v[3]; };
struct TaskUnitSummonInfo { unsigned pack; float range; unsigned relatedTask; int map; float pos[3]; };
enum TaskEvent : int { TASK_EVENT_ACCEPT, TASK_EVENT_SUCCESS, TASK_EVENT_FAILED, TASK_EVENT_GIVEUP };
enum EGameXIDType : int { XID_PLAYER, XID_NPC_MONSTER, XID_MATTER };
enum FTaskFinishMethod : int {};
enum ReputationType : int { REPU_REGION = 0, REPU_LEAGUE = 1 };
enum ReputationIncrementalType : int {};

// gs TaskInterface (DWARF of gs): 24 bytes, _imp at 8. Only the methods we
// define are declared; their names must match the gs ones exactly.
struct TaskInterface {
  void* _vptr;
  PlayerImpl* _imp;
  int _task_check_timer;

  static void WriteLog(int64_t, int, const char*);
  static void WriteKeyLog(int64_t, int, const char*);
  static void WriteErrLog(int64_t, int, const char*);
  static bool IsCentralServer();

  PlayerTaskData* GetPlayerTaskData();
  lua_State* GetScriptEnv();
  bool IsDebugMode();
  unsigned GetCurTime();
  void Log(const char*);
  void FormatLog(unsigned, const char*);
  void GetSpecailAwardInfo(special_award*);
  void NotifyClient(const void*, size_t);
  void SendChannelMessage(unsigned, unsigned char, int);
  void SendChannelMessage(unsigned char, const char*);
  void SendSystemMail(unsigned);
  void ForceMove(unsigned);
  void SetReturnPoint(unsigned, const float*);
  void OnTaskEvent(TaskEvent, unsigned);
  bool IsDeliverLegal();
  bool IsDead();
  bool IsMale();
  bool IsFemale();
  bool IsMarried();
  bool IsGM();
  bool IsPlayerEquiping(int);
  int GetCurrentWorldTId();
  World* GetWorld();
  int GetPos(float*);
  unsigned GetCurrentLineId();
  unsigned short GetPlayerRenameTime();
  int64_t GetPlayerId();
  unsigned GetPlayerProf();
  unsigned GetPlayerLevel();
  void GetEquipList(int*);
  int GetVipLevel();
  int64_t GetMoneyAmount();
  int GetCash();
  int GetBindCash();
  int GetAllCash();
  int GetCreateTime();
  int GetServerOpenTime();
  int GetServerMergeTime();
  int GetRoleReturnTime();
  void UseCash(int, unsigned);
  void UseBindCash(int, unsigned);
  void UseBothCash(int, unsigned);
  bool HasSkill(unsigned);
  void DeliverSkill(unsigned, unsigned);
  unsigned GetSkillLev(unsigned);
  bool HasTitle(int);
  void GiveOneTitle(int);
  void TakeAwayTitle(int);
  void DeliverMoney(int64_t, unsigned, int64_t);
  void DeliverBindCash(unsigned, unsigned);
  void DeliverExperience(int64_t, unsigned, int64_t);
  unsigned GetItemCount(unsigned);
  void TakeAwayMoney(int64_t, unsigned);
  void StrictTakeAwayItem(unsigned, unsigned, unsigned);
  int TakeAwayItem(unsigned, unsigned, unsigned);
  void DeliverItem(unsigned, unsigned, bool, int, unsigned);
  int CreateInstance(int);
  unsigned GetUnitTemplID(int64_t, EGameXIDType);
  bool GetUnitPos(int64_t, EGameXIDType, MapPos&);
  void NotifyNPC_TaskStart(int64_t, int);
  void NotifyNPC_TaskFinish(int64_t, int, bool);
  void TransportTo(int, const float*, unsigned char);
  int GetTeamMemberNum();
  int GetTeamMemberTotalNum();
  bool IsInTeam();
  int64_t GetTeamId();
  bool IsCaptain();
  bool IsInLeague();
  int64_t GetLeagueID();
  int GetLeagueCaste();
  bool HasLeagueOwnMap();
  int GetMarryStatus();
  int GetIntimacy();
  void DeliverIntimacy(int);
  bool IsPlayerHugging();
  bool IsPlayerActiveHug();
  bool IsPlayerPassiveHug();
  int GetGlobalValue(int);
  void PutGlobalValue(int, int);
  void ModifyGlobalValue(int, int);
  int GetStageValue(int);
  void PutStageValue(int, int);
  void ModifyStageValue(int, int);
  void SetMonsterController(int, bool);
  void SummonMineNearPlayer(unsigned int);
  void DeliverBattleFieldTaskScore(int, int);
  void SummonUnit(const TaskUnitSummonInfo&, std::vector<int64_t>*);
  void UnsummonUnits(const std::vector<int64_t>&);
  void InsertWaitTimer(unsigned, unsigned, size_t);
  void TaskCountUpdate(int, int, int, int);
  // stage 3
  unsigned GetAchievementPoint();
  void DeliverAchievementPoint(unsigned, int64_t);
  int GetRegionReputation(ReputationType, int, ReputationIncrementalType);
  void DeliverRegionReputation(ReputationType, int, int, bool, int64_t);
  void SetRegionReputation(ReputationType, int, int, bool, int64_t);
  unsigned GetAdventureLevel() const;
  unsigned GetFightValue();
  int GetFaction() const;
  bool HasBuff(unsigned);
  unsigned GetBuffLev(unsigned);
  int GetBuffRemainTime(unsigned);
  void TakeAwayBuff(unsigned);
  void DeliverBuff(unsigned, unsigned);
  // the progression systems
  int GetPKValue();
  int GetWingNum();
  int GetGemLevel();
  bool CheckAwakeLucky(unsigned);
  int GetEnhanceLevel();
  int GetEquipSoulNum(unsigned, unsigned);
  bool CheckUnlockHorcrux(unsigned);
  int GetMinEnhanceLevel();
  bool HasCard(unsigned);
  int GetVital();
  int GetGemNum(unsigned);
  int GetMountNum() const;
  int GetWingLevel() const;
  int GetMountLevel() const;
  int GetServantNum(unsigned, unsigned) const;
  int GetMountEquipNum(int) const;
  bool IsServantUnlockShape(unsigned) const;
  int GetActivateServantNum() const;
  void DeliverVital(int, unsigned, int64_t);
  void TakeAwayVital(unsigned, unsigned);
  void DeliverPKValue(unsigned);
  void ResetPKValue();
};

struct World {
  bool IsRegionActive(UERegion*) const;
};
// libtask asks whether a region of the player's world is active (gs: the
// region's controller). gogs tells it for the maps without copies (op 0x2A); in
// a copy (a dungeon) every region is.
static std::map<std::pair<int, int>, bool> g_regionOn;  // map, region
void task_region_on(int map, int region, bool on) { g_regionOn[{map, region}] = on; }
static bool regionOn(int map, const unsigned char* region, bool unknown) {
  auto it = g_regionOn.find({map, *(const int*)(region + 0xc8)});  // UERegion::GetID
  return it == g_regionOn.end() ? unknown : it->second;
}
bool World::IsRegionActive(UERegion* r) const {
  return !r || regionOn(*(const int*)((const unsigned char*)this + 0x70), (const unsigned char*)r, true);
}

// Regions of a world (region.bytes of its map folder), for the quest zone
// checks: CheckRegion (deliver / finish "in region" conditions) goes through
// TaskInterface::GetWorld -> World::GetRegionMan (*(World+0xe0) + 0xb8) and
// World::GetWorldTID (World+0x70); reach-region targets through
// WorldTemplateManager::Get(world) + 0xb8. gs fills these when it loads the
// world (WorldTemplate::LoadRegion: UERegionMan::SetWorldTID + InitData).
// skillhost has no gs worlds: it keeps a stand-in World and WorldTemplate
// per world, with a real UERegionMan (gs code from the gs image) inside.
struct WorldTemplate;
struct WorldTemplateManager {
  WorldTemplate* Get(int);
};
WorldTemplate* task_world_templ(int world);
WorldTemplate* WorldTemplateManager::Get(int world) { return task_world_templ(world); }

// libtask entry points (taskserver.cpp)
bool OnTaskCheckAndDeliver(TaskInterface*, unsigned, long);
void OnClientNotify(TaskInterface*, const void*, unsigned long);
void OnTaskKillMonster(TaskInterface*, unsigned, unsigned);
void OnTaskTeamKillMonster(TaskInterface*, unsigned, unsigned);
void OnTaskGetItem(TaskInterface*, unsigned);
void OnTaskPlayerLevelUp(TaskInterface*);
bool OnTaskCheckAward(TaskInterface*, unsigned, long);
void OnTaskGiveUpOneTask(TaskInterface*, unsigned, bool);
void OnTaskManualTrig(TaskInterface*, unsigned);
void OnTaskMining(TaskInterface*, unsigned);
void OnTaskTeamMining(TaskInterface*, unsigned);
void OnTaskExchange(TaskInterface*, unsigned);
void OnTaskFinishInstance(TaskInterface*, unsigned, unsigned, unsigned);
void OnTaskGetAchievementPoint(TaskInterface*);
void OnTaskGetBuff(TaskInterface*, unsigned);
void OnTaskConsumeCash(TaskInterface*, unsigned);
void OnTaskMidas(TaskInterface*);
enum ETaskVarType : int;
void OnTaskVipLevelUp(TaskInterface*);
void OnTaskStageVar(TaskInterface*, ETaskVarType);  // 0: scene data
void OnTaskConsumeBindCash(TaskInterface*, unsigned);
void OnTaskLearnSkill(TaskInterface*, unsigned, unsigned);
void OnTaskPlayerEnterRegion(TaskInterface*, unsigned);
void OnTaskPlayerLeaveRegion(TaskInterface*, unsigned);
namespace TaskLogic {
enum EEventType : int {};
struct TaskEntryEvent {
  TaskEntryEvent(EEventType);
  unsigned char raw[40 - 0];  // gs: 40 bytes; +0xc the task id
};
void GS_OnTaskEntryEvent(TaskInterface*, const TaskEntryEvent&, FTaskFinishMethod);
void GS_OnTaskEntryRefreashEvent(TaskInterface*, unsigned);
}  // namespace TaskLogic

// ------------------------------------------------------------------ per player
struct TaskCtx {
  alignas(16) TaskInterface ti;
  alignas(16) unsigned char pt[48];  // gs player_task (PlayerTaskData + save buffer)
  bool ptBuilt = false;
  bool loaded = false;
  int64_t role = 0;
  TaskSnap snap;
  std::vector<unsigned char> out;  // actions
  uint16_t nout = 0;
  bool changed = false;  // task data may have changed: send it
  std::vector<unsigned char> lastSaved;
  struct Timer { unsigned task; uint64_t due; };
  std::vector<Timer> timers;
  // gs PlayerReputation (264 bytes), filled from the snapshot before each event
  alignas(16) unsigned char repu[272];
  bool repuOK = false;
  std::map<std::tuple<std::string, int64_t, int64_t>, int> facts;  // growFact: what growthhost knows
};

namespace {
std::map<int64_t, TaskCtx*> g_ctx;
bool g_ready = false;
lua_State* g_lua = nullptr;
std::map<int, int> g_global;  // GetGlobalValue (gs: Game common data)
std::map<int, std::map<int, int>> g_stage;  // world -> GetStageValue (gs: scene data of the player's world; gogs keeps it, op 0x1D)

// world regions (see WorldTemplateManager::Get above)
std::string g_gsDir;
std::map<int, std::string> g_worldPath;  // gs.conf [World_*] tid -> map folder
std::string g_mapRoot = "./config/", g_regionFile = "region.bytes";
struct WorldRegions {
  alignas(16) unsigned char world[0x200];  // gs World: tid at 0x70, WorldTemplate* at 0xe0
  alignas(16) unsigned char templ[0x400];  // gs WorldTemplate: UERegionMan (0x100 bytes) at 0xb8
};
std::map<int, WorldRegions*> g_worlds;

TaskCtx* ctxOf(const TaskInterface* t) { return (TaskCtx*)t->_imp; }
#define CTX ctxOf(this)

// gs image functions
template <class F> F gsfn(const char* n) { return (F)gsimage_sym(n); }
void (*PT_ctor)(void*);
void (*PT_dtor)(void*);
void (*PT_init)(void*, const void*, size_t);
const void* (*PT_save)(void*, unsigned*);
void (*PT_client)(void*, void*);
PlayerTaskData* (*PT_data)(void*);
void (*RW_ctor)(void*, size_t);
void (*RW_dtor)(void*);
void* (*RW_data)(void*);
size_t (*RW_size)(void*);
void (*TI_AfterLoad)(TaskInterface*);
void (*TI_EnterWorld)(TaskInterface*);
void (*TI_Heartbeat)(TaskInterface*, size_t);
void (*TI_BeforeSave)(TaskInterface*);
unsigned (*TI_FinishMask)(TaskInterface*);
ATaskTempl* (*TI_GetTempl)(unsigned);
void (*PR_ctor)(void*);
void (*PR_setList)(void*, const void*, size_t);
int (*PR_set)(void*, int, int);
int (*PR_get)(const void*, int);
void* (*PR_policy)();
void* g_tiVtbl = nullptr;

// ---- actions
void put(std::vector<unsigned char>& b, const void* p, size_t n) {
  b.insert(b.end(), (const unsigned char*)p, (const unsigned char*)p + n);
}
template <class T> void put(std::vector<unsigned char>& b, T v) { put(b, &v, sizeof v); }
void act(TaskCtx* c, uint8_t kind) {
  c->out.push_back(kind);
  c->nout++;
}
void putItemRec(std::vector<unsigned char>& b, const ItemRec& r) {
  put<uint32_t>(b, r.tid); put<int32_t>(b, r.location); put<int32_t>(b, r.index); put<int32_t>(b, r.count);
  put<int32_t>(b, r.mall); put<int32_t>(b, r.max); put<int64_t>(b, r.guid);
  put<int32_t>(b, r.proc); put<int32_t>(b, r.expire); put<int32_t>(b, r.clientSize);
  put<uint32_t>(b, (uint32_t)r.data.size()); put(b, r.data.data(), r.data.size());
}

// The quest data as gs saves it (GS_BeforeSaveData + player_task::SaveTaskData).
void saveData(TaskCtx* c, std::vector<unsigned char>& data) {
  if (TI_BeforeSave) TI_BeforeSave(&c->ti);
  unsigned n = 0;
  const void* p = PT_save(c->pt, &n);
  data.assign((const unsigned char*)p, (const unsigned char*)p + (p ? n : 0));
}

// After every event: the data when it changed, then the actions to gogs.
void flush(TaskCtx* c) {
  if (c->loaded) {
    std::vector<unsigned char> data;
    saveData(c, data);
    if (data != c->lastSaved) {
      act(c, TACT_DATA);
      put<uint32_t>(c->out, (uint32_t)data.size());
      put(c->out, data.data(), data.size());
      c->lastSaved.swap(data);
    }
  }
  if (c->nout) host_task_result(c->role, c->out, c->nout);
  c->out.clear();
  c->nout = 0;
}

TaskSnap::Item* findItem(TaskCtx* c, unsigned tid) {
  for (auto& it : c->snap.items)
    if (it.tid == tid && it.count) return &it;
  return nullptr;
}
}  // namespace

// ------------------------------------------------------------------ TaskInterface
void TaskInterface::WriteLog(int64_t role, int, const char* s) { host_log(true, "skillhost task %lld: %s\n", (long long)role, s ? s : ""); }
void TaskInterface::WriteKeyLog(int64_t role, int, const char* s) { host_log(true, "skillhost task %lld: %s\n", (long long)role, s ? s : ""); }
void TaskInterface::WriteErrLog(int64_t role, int, const char* s) { host_log(false, "skillhost task %lld error: %s\n", (long long)role, s ? s : ""); }
bool TaskInterface::IsCentralServer() { return false; }

PlayerTaskData* TaskInterface::GetPlayerTaskData() { return PT_data(CTX->pt); }
lua_State* TaskInterface::GetScriptEnv() { return g_lua; }
bool TaskInterface::IsDebugMode() { return false; }
unsigned TaskInterface::GetCurTime() { return (unsigned)time(nullptr); }
void TaskInterface::Log(const char* s) { host_log(true, "skillhost task %lld: %s\n", (long long)CTX->role, s ? s : ""); }
void TaskInterface::FormatLog(unsigned, const char* s) { Log(s); }
void TaskInterface::GetSpecailAwardInfo(special_award* a) { if (a) a->id = a->param = 0; }
// PlayerDispatcher::send_task_var_data: S2C task_var_data (116) = the buffer
void TaskInterface::NotifyClient(const void* p, size_t n) {
  std::vector<unsigned char> pkt;
  put<uint16_t>(pkt, 116);
  put(pkt, p, n);
  host_send_self(CTX->role, pkt.data(), pkt.size());
}
void TaskInterface::SendChannelMessage(unsigned, unsigned char ch, int) { host_log(true, "skillhost task %lld: channel message %u\n", (long long)CTX->role, ch); }
void TaskInterface::SendChannelMessage(unsigned char ch, const char*) { host_log(true, "skillhost task %lld: channel message %u\n", (long long)CTX->role, ch); }
void TaskInterface::SendSystemMail(unsigned id) {
  TaskCtx* c = CTX;
  std::vector<ItemRec> items;
  if (!rw_mail_items(id, items)) {
    host_log(false, "skillhost task %lld: no system mail %u\n", (long long)c->role, id);
    return;
  }
  act(c, TACT_MAIL);
  put<uint32_t>(c->out, id);
  put<uint8_t>(c->out, (uint8_t)items.size());
  for (auto& r : items) putItemRec(c->out, r);
}
void TaskInterface::ForceMove(unsigned path) {
  act(CTX, TACT_FLIGHT);
  put<int32_t>(CTX->out, (int)path);
}
void TaskInterface::SetReturnPoint(unsigned, const float*) {}

// gs TaskInterface::OnTaskEvent without its logs: a finished quest is an
// entry event 7 (finish method 0x200) and 0x2d (0x100) for the other quests.
void TaskInterface::OnTaskEvent(TaskEvent e, unsigned task) {
  if (e != TASK_EVENT_SUCCESS) return;
  unsigned mask = TI_FinishMask(this);
  if (mask & 0x200) {
    TaskLogic::TaskEntryEvent ev((TaskLogic::EEventType)7);
    memcpy(ev.raw + 0xc, &task, 4);
    TaskLogic::GS_OnTaskEntryEvent(this, ev, (FTaskFinishMethod)0x200);
  }
  if (mask & 0x100) {
    TaskLogic::TaskEntryEvent ev((TaskLogic::EEventType)0x2d);
    memcpy(ev.raw + 0xc, &task, 4);
    TaskLogic::GS_OnTaskEntryEvent(this, ev, (FTaskFinishMethod)0x100);
  }
}

// PlayerImpl::IsDeliverLegal: not dead; one bound to another or on a path move may
bool TaskInterface::IsDeliverLegal() { return !CTX->snap.dead && !host_player_dead(CTX->role); }
bool TaskInterface::IsDead() { return CTX->snap.dead || host_player_dead(CTX->role); }
bool TaskInterface::IsMale() { return !CTX->snap.female; }
bool TaskInterface::IsFemale() { return CTX->snap.female; }
bool TaskInterface::IsMarried() { return CTX->snap.spouse != 0; }
bool TaskInterface::IsGM() { return false; }
bool TaskInterface::IsPlayerEquiping(int tid) {
  for (uint32_t t : CTX->snap.equip)
    if (t && (int)t == tid) return true;
  return false;
}
int TaskInterface::GetCurrentWorldTId() { return CTX->snap.world; }
// the player's world: a stand-in gs World with the regions of its map
World* TaskInterface::GetWorld() {
  task_world_templ(CTX->snap.world);
  auto it = g_worlds.find(CTX->snap.world);
  if (it != g_worlds.end() && it->second) return (World*)it->second->world;
  static unsigned char none[0x200];
  *(int*)(none + 0x70) = -1;  // no world has this tid: no region check passes
  return (World*)none;
}
int TaskInterface::GetPos(float* p) {
  p[0] = CTX->snap.x; p[1] = CTX->snap.y; p[2] = CTX->snap.z;
  return CTX->snap.world;
}
unsigned TaskInterface::GetCurrentLineId() { return (unsigned)CTX->snap.line; }
unsigned short TaskInterface::GetPlayerRenameTime() { return (unsigned short)CTX->snap.renameTime; }
int64_t TaskInterface::GetPlayerId() { return CTX->role; }
unsigned TaskInterface::GetPlayerProf() { int p = host_player_prof(CTX->role); return p < 0 ? 0 : p; }
unsigned TaskInterface::GetPlayerLevel() { int l = host_player_level(CTX->role); return l < 0 ? 0 : l; }
// gs: int[32] zeroed, then the template ids of the 10 equipment slots
void TaskInterface::GetEquipList(int* l) {
  memset(l, 0, 32 * sizeof(int));
  for (int i = 0; i < 10; i++)
    if (CTX->snap.equip[i]) l[i] = (int)CTX->snap.equip[i];
}
int TaskInterface::GetVipLevel() { return CTX->snap.vip; }
int64_t TaskInterface::GetMoneyAmount() { return CTX->snap.money; }
int TaskInterface::GetCash() { return CTX->snap.cash; }
int TaskInterface::GetBindCash() { return CTX->snap.bindCash; }
int TaskInterface::GetAllCash() { return CTX->snap.cash + CTX->snap.bindCash; }
int TaskInterface::GetCreateTime() { return CTX->snap.createTime; }
int TaskInterface::GetServerOpenTime() { return 0; }
int TaskInterface::GetServerMergeTime() { return 0; }
int TaskInterface::GetRoleReturnTime() { return 0; }
void TaskInterface::UseCash(int n, unsigned task) {
  TaskCtx* c = CTX;
  if (n <= 0) return;
  c->snap.cash -= n;
  act(c, TACT_CASH);
  put<int32_t>(c->out, -n); put<int32_t>(c->out, 0); put<uint32_t>(c->out, task);
}
void TaskInterface::UseBindCash(int n, unsigned task) {
  TaskCtx* c = CTX;
  if (n <= 0) return;
  c->snap.bindCash -= n;
  act(c, TACT_CASH);
  put<int32_t>(c->out, 0); put<int32_t>(c->out, -n); put<uint32_t>(c->out, task);
}
// PlayerImpl::PlayerUseBothCash: bind cash first, then cash
void TaskInterface::UseBothCash(int n, unsigned task) {
  TaskCtx* c = CTX;
  if (n <= 0) return;
  int b = std::min(n, std::max(0, c->snap.bindCash));
  int m = n - b;
  c->snap.bindCash -= b;
  c->snap.cash -= m;
  act(c, TACT_CASH);
  put<int32_t>(c->out, -m); put<int32_t>(c->out, -b); put<uint32_t>(c->out, task);
}
bool TaskInterface::HasSkill(unsigned id) { return host_skill_level(CTX->role, id) > 0; }
// ---- the progression systems (mounts, wings, servants, runes, gems, vitality,
// PK value): growthhost has them. What a quest asks for the first time goes to
// gogs (TACT_FACT) and is 0 until the answer (TEV_FACT) is here; gogs sends it
// again when it changes. What a quest gives or takes goes there too (TACT_GS).
static void putName(std::vector<unsigned char>& b, const char* name) {
  size_t n = strlen(name);
  put<uint8_t>(b, (uint8_t)n);
  put(b, name, n);
}
static int growFact(TaskCtx* c, const char* name, int64_t a, int64_t b) {
  auto r = c->facts.insert({std::make_tuple(std::string(name), a, b), 0});
  if (r.second) {
    act(c, TACT_FACT);
    putName(c->out, name);
    put<int64_t>(c->out, a); put<int64_t>(c->out, b);
  }
  return r.first->second;
}
static void growCall(TaskCtx* c, const char* name, int64_t a, int64_t b, int64_t x) {
  act(c, TACT_GS);
  putName(c->out, name);
  put<int64_t>(c->out, a); put<int64_t>(c->out, b); put<int64_t>(c->out, x);
}
int TaskInterface::GetPKValue() { return growFact(CTX, "_ZN13TaskInterface10GetPKValueEv", 0, 0); }
int TaskInterface::GetWingNum() { return growFact(CTX, "_ZN13TaskInterface10GetWingNumEv", 0, 0); }
int TaskInterface::GetGemLevel() { return growFact(CTX, "_ZN13TaskInterface11GetGemLevelEv", 0, 0); }
bool TaskInterface::CheckAwakeLucky(unsigned a) { return growFact(CTX, "_ZN13TaskInterface15CheckAwakeLuckyEj", a, 0) != 0; }
int TaskInterface::GetEnhanceLevel() { return growFact(CTX, "_ZN13TaskInterface15GetEnhanceLevelEv", 0, 0); }
int TaskInterface::GetEquipSoulNum(unsigned a, unsigned b) { return growFact(CTX, "_ZN13TaskInterface15GetEquipSoulNumEjj", a, b); }
bool TaskInterface::CheckUnlockHorcrux(unsigned a) { return growFact(CTX, "_ZN13TaskInterface18CheckUnlockHorcruxEj", a, 0) != 0; }
int TaskInterface::GetMinEnhanceLevel() { return growFact(CTX, "_ZN13TaskInterface18GetMinEnhanceLevelEv", 0, 0); }
bool TaskInterface::HasCard(unsigned a) { return growFact(CTX, "_ZN13TaskInterface7HasCardEj", a, 0) != 0; }
int TaskInterface::GetVital() { return growFact(CTX, "_ZN13TaskInterface8GetVitalEv", 0, 0); }
int TaskInterface::GetGemNum(unsigned a) { return growFact(CTX, "_ZN13TaskInterface9GetGemNumEj", a, 0); }
int TaskInterface::GetMountNum() const { return growFact(CTX, "_ZNK13TaskInterface11GetMountNumEv", 0, 0); }
int TaskInterface::GetWingLevel() const { return growFact(CTX, "_ZNK13TaskInterface12GetWingLevelEv", 0, 0); }
int TaskInterface::GetMountLevel() const { return growFact(CTX, "_ZNK13TaskInterface13GetMountLevelEv", 0, 0); }
int TaskInterface::GetServantNum(unsigned a, unsigned b) const { return growFact(CTX, "_ZNK13TaskInterface13GetServantNumEjj", a, b); }
int TaskInterface::GetMountEquipNum(int a) const { return growFact(CTX, "_ZNK13TaskInterface16GetMountEquipNumEi", a, 0); }
bool TaskInterface::IsServantUnlockShape(unsigned a) const { return growFact(CTX, "_ZNK13TaskInterface20IsServantUnlockShapeEj", a, 0) != 0; }
int TaskInterface::GetActivateServantNum() const { return growFact(CTX, "_ZNK13TaskInterface21GetActivateServantNumEv", 0, 0); }
void TaskInterface::DeliverVital(int n, unsigned task, int64_t x) { growCall(CTX, "_ZN13TaskInterface12DeliverVitalEijl", n, task, x); }
void TaskInterface::TakeAwayVital(unsigned n, unsigned task) { growCall(CTX, "_ZN13TaskInterface13TakeAwayVitalEjj", n, task, 0); }
void TaskInterface::DeliverPKValue(unsigned n) { growCall(CTX, "_ZN13TaskInterface14DeliverPKValueEj", n, 0, 0); }
void TaskInterface::ResetPKValue() { growCall(CTX, "_ZN13TaskInterface12ResetPKValueEv", 0, 0, 0); }

unsigned TaskInterface::GetSkillLev(unsigned id) { return host_skill_level(CTX->role, id); }
// gs: SkillInterface::AddSkill(id, level 1) + learn_skill (learn.cpp); the level is not used
void TaskInterface::DeliverSkill(unsigned id, unsigned lvl) { learn_deliver(CTX->role, id); }
bool TaskInterface::HasTitle(int id) {
  for (int t : CTX->snap.titles)
    if (t == id) return true;
  return false;
}
void TaskInterface::GiveOneTitle(int id) {
  TaskCtx* c = CTX;
  if (HasTitle(id)) return;
  c->snap.titles.push_back(id);
  act(c, TACT_TITLE);
  put<int32_t>(c->out, id); put<uint8_t>(c->out, 1);
}
void TaskInterface::TakeAwayTitle(int id) {
  TaskCtx* c = CTX;
  auto& t = c->snap.titles;
  for (size_t i = 0; i < t.size(); i++)
    if (t[i] == id) {
      t.erase(t.begin() + i);
      act(c, TACT_TITLE);
      put<int32_t>(c->out, id); put<uint8_t>(c->out, 0);
      return;
    }
}
// gs: < 0 spends (PlayerImpl::__SpendMoney), else gains amount (* the
// FactorDropTemplateManager task factor, 1 without factor tables) for the
// player itself; another target (team share) is not done.
void TaskInterface::DeliverMoney(int64_t amount, unsigned task, int64_t target) {
  TaskCtx* c = CTX;
  if (amount == 0 || (target && target != c->role)) return;
  c->snap.money += amount;
  act(c, TACT_MONEY);
  put<int64_t>(c->out, amount); put<uint32_t>(c->out, task);
}
void TaskInterface::DeliverBindCash(unsigned n, unsigned task) {
  TaskCtx* c = CTX;
  if (!n) return;
  c->snap.bindCash += (int)n;
  act(c, TACT_CASH);
  put<int32_t>(c->out, 0); put<int32_t>(c->out, (int32_t)n); put<uint32_t>(c->out, task);
}
// PlayerImpl::ReceiveTaskExp -> ReceiveExp(change_reason 4, task)
void TaskInterface::DeliverExperience(int64_t exp, unsigned task, int64_t target) {
  TaskCtx* c = CTX;
  if (exp <= 0 || (target && target != c->role)) return;
  if (exp > 0x3fffffffffffffffLL) exp = 0x3fffffffffffffffLL;
  host_task_exp(c->role, exp, task);
}
unsigned TaskInterface::GetItemCount(unsigned tid) {
  unsigned n = 0;
  for (auto& it : CTX->snap.items)
    if (it.tid == tid) n += it.count;
  return n;
}
void TaskInterface::TakeAwayMoney(int64_t n, unsigned task) {
  TaskCtx* c = CTX;
  if (n <= 0) return;
  if (n > c->snap.money) n = c->snap.money;
  c->snap.money -= n;
  act(c, TACT_MONEY);
  put<int64_t>(c->out, -n); put<uint32_t>(c->out, task);
}
// gs: takes from the backpack of the item type, slot by slot, and returns
// how many it took.
int TaskInterface::TakeAwayItem(unsigned tid, unsigned count, unsigned task) {
  TaskCtx* c = CTX;
  unsigned left = count;
  while (left) {
    TaskSnap::Item* it = findItem(c, tid);
    if (!it) break;
    unsigned n = std::min(left, it->count);
    it->count -= n;
    left -= n;
  }
  unsigned took = count - left;
  if (took) {
    act(c, TACT_TAKE_ITEM);
    put<uint32_t>(c->out, tid); put<uint32_t>(c->out, took); put<uint32_t>(c->out, task);
  }
  return (int)took;
}
void TaskInterface::StrictTakeAwayItem(unsigned tid, unsigned count, unsigned task) {
  if (GetItemCount(tid) >= count) TakeAwayItem(tid, count, task);
}
// gs: Game::RequestCreateInstance(player, {tid}, XID(-1, 0), false): the
// same path as C2S create_instance; gogs does it (instance.go).
int TaskInterface::CreateInstance(int tid) {
  TaskCtx* c = CTX;
  act(c, TACT_CREATE_INSTANCE);
  put<int32_t>(c->out, tid);
  host_log(true, "skillhost task %lld: create instance %d\n", (long long)c->role, tid);
  return 0;
}
// gs: PlayerImpl::DeliverItem(tid, count, bind, expire, ...): GenerateItem,
// Bind, expire = now + expire, ObtainItem into the backpack of the type.
void TaskInterface::DeliverItem(unsigned tid, unsigned count, bool bind, int expire, unsigned task) {
  TaskCtx* c = CTX;
  if (!tid || !count) return;
  ItemRec r;
  if (!rw_gen_item((int)tid, (int)count, bind, expire > 0 ? (int)time(nullptr) + expire : 0, r)) {
    host_log(false, "skillhost task %lld: task %u item %u not generated\n", (long long)c->role, task, tid);
    return;
  }
  act(c, TACT_GIVE_ITEM);
  put<uint32_t>(c->out, task);
  putItemRec(c->out, r);
  bool found = false;
  for (auto& it : c->snap.items)
    if (it.tid == tid) { it.count += (uint32_t)r.count; found = true; break; }
  if (!found) c->snap.items.push_back({tid, (uint32_t)r.count, (uint8_t)r.location});
}
unsigned TaskInterface::GetUnitTemplID(int64_t id, EGameXIDType t) {
  TaskCtx* c = CTX;
  if (t == XID_PLAYER) return 0;
  return id && id == c->snap.npc ? c->snap.npcTid : 0;
}
bool TaskInterface::GetUnitPos(int64_t id, EGameXIDType t, MapPos& p) {
  TaskCtx* c = CTX;
  if (t == XID_PLAYER && id == c->role) {
    p.map = c->snap.world; p.v[0] = c->snap.x; p.v[1] = c->snap.y; p.v[2] = c->snap.z;
    return true;
  }
  if (!id || id != c->snap.npc) return false;
  p.map = c->snap.npcWorld; p.v[0] = c->snap.npcX; p.v[1] = c->snap.npcY; p.v[2] = c->snap.npcZ;
  return true;
}
void TaskInterface::NotifyNPC_TaskStart(int64_t, int) {}
void TaskInterface::NotifyNPC_TaskFinish(int64_t, int, bool) {}
void TaskInterface::TransportTo(int world, const float* pos, unsigned char dir) {
  TaskCtx* c = CTX;
  act(c, TACT_TRANSPORT);
  put<int32_t>(c->out, world); put<float>(c->out, pos[0]); put<float>(c->out, pos[1]); put<float>(c->out, pos[2]);
  put<uint8_t>(c->out, dir);
}
int TaskInterface::GetTeamMemberNum() { return 0; }
int TaskInterface::GetTeamMemberTotalNum() { return 0; }
// libtask asks for the team in _GS_CheckAcceptTeamEvent: a quest entry with
// the team flag counts only team events for a player in a team
bool TaskInterface::IsInTeam() { return host_player_team(CTX->role) != 0; }
int64_t TaskInterface::GetTeamId() { return host_player_team(CTX->role); }
bool TaskInterface::IsCaptain() { return false; }
bool TaskInterface::IsInLeague() { return CTX->snap.league != 0; }
int64_t TaskInterface::GetLeagueID() { return CTX->snap.league; }
int TaskInterface::GetLeagueCaste() { return CTX->snap.leagueCaste; }
bool TaskInterface::HasLeagueOwnMap() { return host_league_owner(CTX->role); }
int TaskInterface::GetMarryStatus() { return CTX->snap.marryStatus; }
int TaskInterface::GetIntimacy() { return CTX->snap.intimacy; }
// gs: PlayerImpl::DeliverIntimacy (gogs couple.go)
void TaskInterface::DeliverIntimacy(int n) {
  TaskCtx* c = CTX;
  act(c, TACT_INTIMACY);
  put<int32_t>(c->out, n);
}
// gs: PlayerBind types 1 and 2, not a shared mount
bool TaskInterface::IsPlayerHugging() { return CTX->snap.bind == 1 || CTX->snap.bind == 2; }
bool TaskInterface::IsPlayerActiveHug() { return CTX->snap.bind == 1; }
bool TaskInterface::IsPlayerPassiveHug() { return CTX->snap.bind == 2; }
int TaskInterface::GetGlobalValue(int k) { return g_global[k]; }
void TaskInterface::PutGlobalValue(int k, int v) { g_global[k] = v; }
void TaskInterface::ModifyGlobalValue(int k, int v) { g_global[k] += v; }
int TaskInterface::GetStageValue(int k) {
  auto w = g_stage.find(host_player_world(CTX->role));
  if (w == g_stage.end()) return 0;
  auto it = w->second.find(k);
  return it == w->second.end() ? 0 : it->second;
}
void TaskInterface::PutStageValue(int k, int v) {
  TaskCtx* c = CTX;
  g_stage[host_player_world(c->role)][k] = v;
  act(c, TACT_SCENE);
  put<int32_t>(c->out, k); put<int32_t>(c->out, v); put<uint8_t>(c->out, 0);
}
void TaskInterface::ModifyStageValue(int k, int v) {
  TaskCtx* c = CTX;
  g_stage[host_player_world(c->role)][k] += v;
  act(c, TACT_SCENE);
  put<int32_t>(c->out, k); put<int32_t>(c->out, v); put<uint8_t>(c->out, 1);
}
// gs: World::ActiveSpawn(world of the player, controller, on)
void TaskInterface::SetMonsterController(int cid, bool on) {
  TaskCtx* c = CTX;
  act(c, TACT_CONTROLLER);
  put<int32_t>(c->out, cid); put<uint8_t>(c->out, on);
}
// gs: ObjectInterface::CreateMines(SUMMON_MINE_PACK_CONFIG)
void TaskInterface::SummonMineNearPlayer(unsigned int pack) {
  TaskCtx* c = CTX;
  act(c, TACT_MINES);
  put<int32_t>(c->out, pack);
}
// gs: PlayerImpl::DeliverBattleScore (points of the two camps, gogs camp.go)
void TaskInterface::DeliverBattleFieldTaskScore(int what, int n) {
  TaskCtx* c = CTX;
  act(c, TACT_CAMP_SCORE);
  put<int32_t>(c->out, what); put<int32_t>(c->out, n);
}
// gs: ObjectInterface::CreateMinors, at the place (on that map only) or around
// the player; libtask keeps the ids of the units until the quest ends. gogs
// makes them after this call, so one name stands for all of them.
void TaskInterface::SummonUnit(const TaskUnitSummonInfo& u, std::vector<int64_t>* units) {
  static uint32_t seq = 0;
  TaskCtx* c = CTX;
  int64_t unit = ((int64_t)time(nullptr) << 20) | (++seq & 0xfffff);
  act(c, TACT_SUMMON);
  put<uint32_t>(c->out, u.pack);
  put<uint8_t>(c->out, u.map > 0);
  put<int32_t>(c->out, u.map);
  for (float v : u.pos) put<float>(c->out, v);
  put<float>(c->out, u.range);
  put<int64_t>(c->out, unit);
  if (units) units->push_back(unit);
}
void TaskInterface::UnsummonUnits(const std::vector<int64_t>& units) {
  if (units.empty()) return;
  TaskCtx* c = CTX;
  act(c, TACT_UNSUMMON);
  size_t n = std::min<size_t>(units.size(), 0xffff);
  put<uint16_t>(c->out, (uint16_t)n);
  for (size_t i = 0; i < n; i++) put<int64_t>(c->out, units[i]);
}
// gs: a timer on the player; when it fires, GS_OnTaskEntryRefreashEvent(task)
void TaskInterface::InsertWaitTimer(unsigned task, unsigned sec, size_t) {
  CTX->timers.push_back({task, host_now_ms() + (uint64_t)sec * 1000});
}
void TaskInterface::TaskCountUpdate(int, int, int, int) {}

// ---- stage 3: achievement points, reputation, fight value, faction, quest buffs

// PlayerImpl::ModifyAchievementPoint: SetAchievementPoint (cap 200000000),
// player_achievement_point (137), then OnTaskGetAchievementPoint. Another
// target (team share) is not done.
unsigned TaskInterface::GetAchievementPoint() { return CTX->snap.achievement; }
void TaskInterface::DeliverAchievementPoint(unsigned n, int64_t target) {
  TaskCtx* c = CTX;
  if (target && target != c->role) return;
  uint32_t old = c->snap.achievement;
  uint64_t v = (uint64_t)old + n;
  if (v > 200000000) v = 200000000;
  if ((uint32_t)v == old) return;
  c->snap.achievement = (uint32_t)v;
  act(c, TACT_ACHIEVE);
  put<uint32_t>(c->out, c->snap.achievement);
  OnTaskGetAchievementPoint(this);
}

// gs PlayerReputation from the snapshot's reputation_data (empty: the
// policy's start values, as PlayerReputation::SetReputationList with size 0).
// Needs the reputation table (PlayerReputation::policy, filled by
// ItemManager::InitFromDataMan): without the gs item system it is off.
static bool repuOn() {
  void* pol = PR_policy ? PR_policy() : nullptr;
  return pol && *(void**)pol;
}
static void repuFromSnap(TaskCtx* c) {
  c->repuOK = repuOn();
  if (!c->repuOK) return;
  memset(c->repu, 0, sizeof c->repu);
  PR_ctor(c->repu);
  if (c->snap.repu.size() == 264) PR_setList(c->repu, c->snap.repu.data(), 264);
  else PR_setList(c->repu, nullptr, 0);
}
static void repuChanged(TaskCtx* c, int id, int v, bool notify) {
  act(c, TACT_REPU);
  put<int32_t>(c->out, id); put<int32_t>(c->out, v); put<uint8_t>(c->out, notify ? 1 : 0);
  put<uint16_t>(c->out, 264);
  put(c->out, c->repu, 264);
  c->snap.repu.assign(c->repu, c->repu + 264);
}
// PlayerImpl::ChangeRegionReputation(id, delta, notify) without the side
// effects of ids 63 (VIP level), 60/61 (SendSyncRoleData) and 57.
static void repuChange(TaskCtx* c, int id, int delta, bool notify) {
  if (!c->repuOK || id < 0 || id > 63 || delta == 0) return;
  if (delta > 0 && c->snap.league == 0 && (id == 60 || id == 61)) return;  // !OI_IsLeagueMember
  if (delta < 0 && id == 49) return;
  int old = PR_get(c->repu, id);
  int v = PR_set(c->repu, id, old + delta);
  repuChanged(c, id, v, notify);
  if (id == 63 || id == 60 || id == 61 || id == 57)
    host_log(true, "skillhost task %lld: reputation %d side effect not done\n", (long long)c->role, id);
  int gained = v - old;
  int also = id == 54 ? 52 : id == 53 ? 51 : -1;  // gains of 54 / 53 also go to 52 / 51
  if (also >= 0 && delta > 0 && gained) {
    int o2 = PR_get(c->repu, also);
    repuChanged(c, also, PR_set(c->repu, also, o2 + gained), notify);
  }
}
int TaskInterface::GetRegionReputation(ReputationType t, int id, ReputationIncrementalType) {
  TaskCtx* c = CTX;
  if (t != REPU_REGION) {
    host_log(true, "skillhost task %lld: reputation type %d not done (0)\n", (long long)c->role, (int)t);
    return 0;
  }
  return c->repuOK && id >= 0 && id <= 63 ? PR_get(c->repu, id) : 0;
}
// gs PlayerImpl::GetAdventureLevel: the rank of the hero is reputation 62. The
// treasure map (quest 386) draws its next point among those of this rank and
// below; with no point to draw from it is always the first one.
unsigned TaskInterface::GetAdventureLevel() const {
  TaskCtx* c = CTX;
  return c->repuOK ? PR_get(c->repu, 62) : 0;
}
void TaskInterface::DeliverRegionReputation(ReputationType t, int id, int v, bool notify, int64_t target) {
  TaskCtx* c = CTX;
  if (target && target != c->role) return;
  if (t == REPU_LEAGUE) {
    act(c, TACT_LEAGUE_REPU);
    put<int32_t>(c->out, id); put<int32_t>(c->out, v);
    return;
  }
  if (t != REPU_REGION) {  // the other categories of the guild: no quest has them
    host_log(true, "skillhost task %lld: reputation type %d id %d +%d not done\n", (long long)c->role, (int)t, id, v);
    return;
  }
  repuChange(c, id, v, notify);
}
void TaskInterface::SetRegionReputation(ReputationType t, int id, int v, bool notify, int64_t target) {
  TaskCtx* c = CTX;
  if (target && target != c->role) return;
  if (t != REPU_REGION || !c->repuOK || id < 0 || id > 63) {
    host_log(true, "skillhost task %lld: set reputation type %d id %d not done\n", (long long)c->role, (int)t, id);
    return;
  }
  repuChange(c, id, v - PR_get(c->repu, id), notify);
}

// gs: PlayerFightValue::GetValue (the fight value gogs has: RoleDetail fight_value)
unsigned TaskInterface::GetFightValue() { return CTX->snap.fightValue; }
// gs: Player camp (base_info camp_index, 255 -> -1)
int TaskInterface::GetFaction() const { return ((TaskCtx*)_imp)->snap.faction; }

// Quest buffs are real buffs (buffs.cpp); gs TaskInterface: buff id = skill buff id + 0xfff.
bool TaskInterface::HasBuff(unsigned id) { return host_buff_exist(CTX->role, (int)id + 0xfff); }
unsigned TaskInterface::GetBuffLev(unsigned id) { return (unsigned)std::max(0, host_buff_level(CTX->role, (int)id + 0xfff)); }
int TaskInterface::GetBuffRemainTime(unsigned id) {
  if (!HasBuff(id)) return -1;
  return host_buff_time_left(CTX->role, (int)id + 0xfff);
}
void TaskInterface::TakeAwayBuff(unsigned id) { host_buff_remove(CTX->role, (int)id + 0xfff); }
// gs: SkillInterface::AddSkillBuff(player, id, false, 0); BuffMan's __RawAddBuff
// then calls OnTaskGetBuff (tasks_buff_event). The level is not used by gs.
void TaskInterface::DeliverBuff(unsigned id, unsigned) {
  if (!id) return;
  host_log(true, "skillhost task %lld: quest buff %u\n", (long long)CTX->role, id);
  host_buff_deliver(CTX->role, id);
}

// gs PlayerImpl::IsDeliverLegal, called by the gs TaskInterface logic with _imp.
static bool ourIsDeliverLegal(PlayerImpl* imp) {
  TaskCtx* c = (TaskCtx*)imp;
  return !c->snap.dead && !host_player_dead(c->role);
}

// ------------------------------------------------------------------ wiring
// Stubs from gen_stubs.py live in their own section; their bounds tell a stub
// from a real definition.
extern "C" char __start_skstubs[], __stop_skstubs[];
static bool isStub(void* p) { return p >= (void*)__start_skstubs && p < (void*)__stop_skstubs; }

// gs TaskInterface methods that only use quest data and other TaskInterface
// methods (checked in the disassembly): they run from the gs image. All other
// gs TaskInterface methods are ours or return 0.
static const char* kGsLogic[] = {
  "_ZN13TaskInterface11CalcFileMD5EPKcPh",
  "_ZN13TaskInterface14CanDeliverTaskEjb",
  "_ZN13TaskInterface19CheckCanDeliverTaskEjb",
  "_ZN13TaskInterface22ClearTaskFinishedCountEj",
  "_ZN13TaskInterface18DeliverBattleScoreEi",
  "_ZN13TaskInterface9DeliverSPEjl",
  "_ZN13TaskInterface19FindActiveTaskEntryEj",
  "_ZN13TaskInterface16GS_AfterLoadDataEv",
  "_ZN13TaskInterface17GS_BeforeSaveDataEv",
  "_ZN13TaskInterface18GS_CheckTaskFailedEv",
  "_ZN13TaskInterface21GS_OnPlayerEnterWorldEv",
  "_ZN13TaskInterface24GS_SetTaskFailedAndAwardEj",
  "_ZN13TaskInterface22GS_OnTaskCheckFastDelvEv",
  "_ZN13TaskInterface20GS_OnTaskCheckFinishEv",
  "_ZN13TaskInterface22GS_OnTaskCheckSlowDelvEv",
  "_ZN13TaskInterface19GS_OnTaskCheckStateEv",
  "_ZN13TaskInterface11OnHeartbeatEm",
  "_ZN13TaskInterface17GetActiveTaskListEv",
  "_ZN13TaskInterface20NotifyClientXidStateEP15ActiveTaskEntry",
  "_ZN13TaskInterface20NotifyClientDebugMsgEPKcj",
  "_ZN13TaskInterface19GetFinishMethodMaskEv",
  "_ZN13TaskInterface21GetFinishedCounterMapEv",
  "_ZN13TaskInterface19GetFinishedTaskListEv",
  "_ZN13TaskInterface19GetPacketEmptySoltsEv",
  "_ZN13TaskInterface13GetPacketSizeEv",
  "_ZN13TaskInterface20GetTaskFinishedCountEj",
  "_ZN13TaskInterface23GetTaskFinishedMaxCountEj",
  "_ZN13TaskInterface12GetTaskTemplEj",
  "_ZN13TaskInterface15GetTaskTemplManEv",
  "_ZN13TaskInterface7HasTaskEj",
  "_ZN13TaskInterface9IncDamageEj",
  "_ZN13TaskInterface14IncGainExpRateEf",
  "_ZN13TaskInterface16IncGainMoneyRateEf",
  "_ZN13TaskInterface8IncHpGenEjb",
  "_ZN13TaskInterface8IncMaxHpEj",
  "_ZN13TaskInterface16IncPKProtectTimeEf",
  "_ZN13TaskInterface11IncQTELevelEj",
  "_ZN13TaskInterface25IncreaseTaskFinishedCountEjj",
  "_ZN13TaskInterface12IsFailedWaitEj",
  "_ZN13TaskInterface17IsFinishedSuccessEj",
  "_ZN13TaskInterface14OnTaskCompleteEjj",
  "_ZN13TaskInterface16ReduceCheckTimerEv",
  "_ZN13TaskInterface12ResetPKValueEv",
  "_ZN13TaskInterface11SpeedUpMineEf",
  "_ZN13TaskInterface17SpeedUpStartMountEf",
  "_ZN13TaskInterface13GetLevExpCoefEjj",
  "_ZN13TaskInterface12GetMoneyCoefEjj",
  "_ZN13TaskInterface17GetElementDataPtrEj8ID_SPACER9DATA_TYPE",
  "_ZN13TaskInterface21GetInstanceCreateTaskEi",
  "_ZN13TaskInterface8TaskRandEi",
  "_ZN13TaskInterface13TaskRangeRandEii",
  "_ZN13TaskInterface13TaskRangeRandEff",
  "_ZN13TaskInterface14TaskRandSelectEPKfi",
  "_ZN13TaskInterface8UnitRandEv",
  "_ZN13TaskInterface15GlobalDailyRandEi",
  "_ZN13TaskInterface11IsRuneSkillEj",
  "_ZN13TaskInterface13GetCreateDaysEi",
};

namespace {
std::set<std::string> g_logic;

bool isTaskInterface(const char* s) {
  return strncmp(s, "_ZN13TaskInterface", 18) == 0 || strncmp(s, "_ZNK13TaskInterface", 19) == 0;
}

// Thunks near the gs image (below 4 GB) so a 5-byte jmp from gs code reaches them.
unsigned char* g_thunks = nullptr;
size_t g_thunkUsed = 0;
bool thunkPage() {
  if (!g_thunks) {
    void* m = mmap(nullptr, 1 << 16, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANONYMOUS | MAP_32BIT, -1, 0);
    if (m == MAP_FAILED) return false;
    g_thunks = (unsigned char*)m;
  }
  return true;
}
void* thunk(void* target) {
  if (!thunkPage() || g_thunkUsed + 16 > (1 << 16)) return nullptr;
  unsigned char* t = g_thunks + g_thunkUsed;
  g_thunkUsed += 16;
  t[0] = 0x48; t[1] = 0xb8; memcpy(t + 2, &target, 8);  // movabs $target, %rax
  t[10] = 0xff; t[11] = 0xe0;                           // jmp *%rax
  return t;
}

// "return 0" for a gs player method we do not have; logs its name once.
std::set<std::string> g_seen;
extern "C" void tasks_missing(const char* name) {
  if (g_seen.insert(name).second) host_log(true, "skillhost task: gs %s not done here (returns 0)\n", name);
}
void* missingThunk(const char* name) {
  char* n = strdup(name);
  void* logf = (void*)tasks_missing;
  // push rdi..r9 not needed: the result is 0 whatever the arguments
  unsigned char code[] = {
    0x48, 0x83, 0xec, 0x08,                               // sub $8, %rsp (align)
    0x48, 0xbf, 0, 0, 0, 0, 0, 0, 0, 0,                   // movabs $name, %rdi
    0x48, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0,                   // movabs $tasks_missing, %rax
    0xff, 0xd0,                                           // call *%rax
    0x48, 0x83, 0xc4, 0x08,                               // add $8, %rsp
    0x31, 0xc0, 0x31, 0xd2, 0x0f, 0x57, 0xc0,             // xor eax, edx; xorps xmm0
    0xc3};
  memcpy(code + 6, &n, 8);
  memcpy(code + 16, &logf, 8);
  if (!thunkPage()) return nullptr;
  size_t sz = (sizeof code + 15) & ~(size_t)15;
  if (!g_thunks || g_thunkUsed + sz > (1 << 16)) return nullptr;
  unsigned char* t = g_thunks + g_thunkUsed;
  g_thunkUsed += sz;
  memcpy(t, code, sizeof code);
  return t;
}

// jmp rel32 at the entry of a gs function
bool hookGs(uintptr_t fn, void* target) {
  void* t = thunk(target);
  if (!t) return false;
  int64_t rel = (int64_t)(uintptr_t)t - (int64_t)(fn + 5);
  if (rel > INT32_MAX || rel < INT32_MIN) return false;
  uintptr_t pg = fn & ~(uintptr_t)4095;
  if (mprotect((void*)pg, 8192, PROT_READ | PROT_WRITE | PROT_EXEC) != 0) return false;
  unsigned char* c = (unsigned char*)fn;
  c[0] = 0xe9;
  int32_t r = (int32_t)rel;
  memcpy(c + 1, &r, 4);
  mprotect((void*)pg, 8192, PROT_READ | PROT_EXEC);
  return true;
}

// Every gs TaskInterface method in the gs image: ours, gs logic, or "return 0".
int hookTaskInterface() {
  int n = 0;
  for (auto& kv : gsimage_all_syms()) {
    const std::string& s = kv.first;
    if (!isTaskInterface(s.c_str())) continue;
    if (s.find("C1E") != std::string::npos || s.find("C2E") != std::string::npos || s.find("D0E") != std::string::npos ||
        s.find("D1E") != std::string::npos || s.find("D2E") != std::string::npos)
      continue;
    if (s.find("InsertWaitTimer") != std::string::npos && s.find("WaitTimeCB") != std::string::npos) continue;
    if (s.find("forcemove_op") != std::string::npos || s.find("task_npc_param") != std::string::npos) {
      if (s.find("CreateNPC") == std::string::npos) continue;
    }
    if (g_logic.count(s)) continue;
    void* ours = dlsym(RTLD_DEFAULT, s.c_str());
    void* target = ours && !isStub(ours) ? ours : missingThunk(s.c_str());
    if (target && hookGs(kv.second, target)) n++;
  }
  if (uintptr_t a = (uintptr_t)gsimage_sym("_ZN10PlayerImpl14IsDeliverLegalEv")) hookGs(a, (void*)ourIsDeliverLegal);
  return n;
}

// libtask's GOT: a stub-resolved import that gs defines goes to the gs image
// (except gs TaskInterface methods that are not quest-data-only).
struct LibInfo { uintptr_t base = 0; const ElfW(Dyn)* dyn = nullptr; };
int findLib(dl_phdr_info* info, size_t, void* data) {
  auto* li = (LibInfo*)data;
  if (!info->dlpi_name || !strstr(info->dlpi_name, "libtask.so")) return 0;
  li->base = info->dlpi_addr;
  for (int i = 0; i < info->dlpi_phnum; i++)
    if (info->dlpi_phdr[i].p_type == PT_DYNAMIC) li->dyn = (const ElfW(Dyn)*)(info->dlpi_addr + info->dlpi_phdr[i].p_vaddr);
  return 1;
}

int patchLibtaskGot(int* missing) {
  LibInfo li;
  dl_iterate_phdr(findLib, &li);
  if (!li.dyn) return -1;
  const ElfW(Sym)* symtab = nullptr;
  const char* strtab = nullptr;
  const ElfW(Rela)* rela = nullptr; size_t relasz = 0;
  const ElfW(Rela)* jmprel = nullptr; size_t pltsz = 0;
  for (const ElfW(Dyn)* d = li.dyn; d->d_tag != DT_NULL; d++) {
    // glibc relocates these d_ptr values to absolute addresses
    switch (d->d_tag) {
      case DT_SYMTAB: symtab = (const ElfW(Sym)*)d->d_un.d_ptr; break;
      case DT_STRTAB: strtab = (const char*)d->d_un.d_ptr; break;
      case DT_RELA: rela = (const ElfW(Rela)*)d->d_un.d_ptr; break;
      case DT_RELASZ: relasz = d->d_un.d_val; break;
      case DT_JMPREL: jmprel = (const ElfW(Rela)*)d->d_un.d_ptr; break;
      case DT_PLTRELSZ: pltsz = d->d_un.d_val; break;
    }
  }
  auto fix = [&](const void* p) -> uintptr_t { uintptr_t v = (uintptr_t)p; return v && v < li.base ? v + li.base : v; };
  symtab = (const ElfW(Sym)*)fix(symtab); strtab = (const char*)fix(strtab);
  rela = (const ElfW(Rela)*)fix(rela); jmprel = (const ElfW(Rela)*)fix(jmprel);
  if (!symtab || !strtab) return -1;
  int n = 0;
  auto one = [&](const ElfW(Rela)& r) {
    unsigned type = ELF64_R_TYPE(r.r_info), si = ELF64_R_SYM(r.r_info);
    if (type != R_X86_64_JUMP_SLOT && type != R_X86_64_GLOB_DAT && type != R_X86_64_64) return;
    if (!si) return;
    const ElfW(Sym)& s = symtab[si];
    if (s.st_shndx != SHN_UNDEF) return;
    const char* name = strtab + s.st_name;
    void* bound = dlsym(RTLD_DEFAULT, name);
    if (bound && !isStub(bound)) return;  // ours, libstdc++, ...
    void* gs = gsimage_sym(name);
    if (!gs) { (*missing)++; return; }
    if (isTaskInterface(name) && !g_logic.count(name)) return;  // stays a stub (returns 0)
    uintptr_t* slot = (uintptr_t*)(li.base + r.r_offset);
    uintptr_t pg = (uintptr_t)slot & ~(uintptr_t)4095;
    mprotect((void*)pg, 4096, PROT_READ | PROT_WRITE);
    *slot = (uintptr_t)gs + (type == R_X86_64_64 ? r.r_addend : 0);
    n++;
  };
  for (size_t i = 0; rela && i < relasz / sizeof(ElfW(Rela)); i++) one(rela[i]);
  for (size_t i = 0; jmprel && i < pltsz / sizeof(ElfW(Rela)); i++) one(jmprel[i]);
  return n;
}

#define R(v, n) if (!(*(void**)&v = gsimage_sym(n))) { host_log(false, "skillhost tasks: gs symbol %s missing\n", n); return false; }
bool resolve() {
  R(PT_ctor, "_ZN11player_taskC1Ev");
  R(PT_dtor, "_ZN11player_taskD1Ev");
  R(PT_init, "_ZN11player_task12InitTaskDataEPKvm");
  R(PT_save, "_ZN11player_task12SaveTaskDataERj");
  R(PT_client, "_ZN11player_task13SaveForClientER12base_wrapper");
  R(PT_data, "_ZN11player_task8TaskDataEv");
  R(RW_ctor, "_ZN11raw_wrapperC1Em");
  R(RW_dtor, "_ZN11raw_wrapperD1Ev");
  R(RW_data, "_ZN11raw_wrapper4dataEv");
  R(RW_size, "_ZN11raw_wrapper4sizeEv");
  R(TI_AfterLoad, "_ZN13TaskInterface16GS_AfterLoadDataEv");
  R(TI_EnterWorld, "_ZN13TaskInterface21GS_OnPlayerEnterWorldEv");
  R(TI_Heartbeat, "_ZN13TaskInterface11OnHeartbeatEm");
  R(TI_BeforeSave, "_ZN13TaskInterface17GS_BeforeSaveDataEv");
  R(TI_FinishMask, "_ZN13TaskInterface19GetFinishMethodMaskEv");
  R(TI_GetTempl, "_ZN13TaskInterface12GetTaskTemplEj");
  R(PR_ctor, "_ZN16PlayerReputationC1Ev");
  R(PR_setList, "_ZN16PlayerReputation17SetReputationListEPKvm");
  R(PR_set, "_ZN16PlayerReputation13SetReputationEii");
  R(PR_get, "_ZNK16PlayerReputation13GetReputationEi");
  R(PR_policy, "_ZN16PlayerReputation6policy11GetInstanceEv");
  g_tiVtbl = gsimage_sym("_ZTV13TaskInterface");
  return true;
}
#undef R

std::string confValue(const std::string& file, const char* section, const char* key) {
  FILE* f = fopen(file.c_str(), "r");
  if (!f) return "";
  char line[1024];
  bool in = false;
  std::string want = std::string("[") + section + "]", out;
  while (fgets(line, sizeof line, f)) {
    std::string l = line;
    while (!l.empty() && (l.back() == '\n' || l.back() == '\r' || l.back() == ' ' || l.back() == '\t')) l.pop_back();
    size_t a = l.find_first_not_of(" \t");
    if (a == std::string::npos) continue;
    l = l.substr(a);
    if (l[0] == '[') { in = l.compare(0, want.size(), want) == 0; continue; }
    if (!in || l[0] == '#' || l[0] == ';') continue;
    size_t eq = l.find('=');
    if (eq == std::string::npos) continue;
    std::string k = l.substr(0, eq);
    while (!k.empty() && (k.back() == ' ' || k.back() == '\t')) k.pop_back();
    if (k != key) continue;
    std::string v = l.substr(eq + 1);
    size_t b = v.find_first_not_of(" \t");
    out = b == std::string::npos ? "" : v.substr(b);
    break;
  }
  fclose(f);
  return out;
}
}  // namespace

bool gs_hook(uintptr_t fn, void* target) { return hookGs(fn, target); }

// gs.conf [World_*] sections: tid -> path (map folder under root_path)
static void loadWorldPaths(const std::string& file) {
  FILE* f = fopen(file.c_str(), "r");
  if (!f) return;
  char line[1024];
  bool in = false;
  int tid = 0, tid2 = 0;
  std::string path;
  auto flush = [&]() {
    if (in && tid > 0 && tid2 > 0) {  // WorldTemplate::Register: worlds tid..tid2, folders c<tid-100>
      for (int t = tid; t <= tid2; t++) g_worldPath[t] = "c" + std::to_string(t - 100) + "/";
    } else if (in && tid > 0 && !path.empty()) {
      g_worldPath[tid] = path;
    }
    tid = tid2 = 0;
    path.clear();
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
    else if (k == "path") path = v;
  }
  flush();
  fclose(f);
}

// The stand-in WorldTemplate of a world with its regions loaded, made on the
// first ask (nullptr: unknown world or no gs region code).
WorldTemplate* task_world_templ(int world) {
  auto it = g_worlds.find(world);
  if (it != g_worlds.end()) return it->second ? (WorldTemplate*)it->second->templ : nullptr;
  auto pit = g_worldPath.find(world);
  static auto ctor = gsfn<void (*)(void*)>("_ZN11UERegionManC1Ev");
  static auto setTid = gsfn<void (*)(void*, int)>("_ZN11UERegionMan11SetWorldTIDEi");
  static auto initData = gsfn<bool (*)(void*, const char*)>("_ZN11UERegionMan8InitDataEPKc");
  if (pit == g_worldPath.end() || !ctor || !setTid || !initData) {
    g_worlds[world] = nullptr;
    return nullptr;
  }
  std::string file = g_mapRoot + pit->second;
  if (!file.empty() && file.back() != '/') file += '/';
  file += g_regionFile;
  if (file[0] != '/') file = g_gsDir + "/" + file;
  if (access(file.c_str(), R_OK) != 0) {
    host_log(false, "skillhost tasks: world %d: no %s, quest zone checks fail there\n", world, file.c_str());
    g_worlds[world] = nullptr;
    return nullptr;
  }
  auto* w = new WorldRegions();
  memset(w, 0, sizeof *w);
  void* man = w->templ + 0xb8;
  ctor(man);
  setTid(man, world);
  initData(man, file.c_str());
  memcpy(w->world + 0x70, &world, 4);
  void* tp = w->templ;
  memcpy(w->world + 0xe0, &tp, 8);
  g_worlds[world] = w;
  host_log(true, "skillhost tasks: world %d regions from %s\n", world, file.c_str());
  return (WorldTemplate*)w->templ;
}

int task_pk_regions(int worldTid, float x, float z) {
  if (worldTid <= 0 || !g_ready) return 0;
  WorldTemplate* wt = task_world_templ(worldTid);
  if (!wt) return 0;
  // UERegionMan begins with its UERegionSet; the regions of the map hold their
  // first state at +0xc (only 14 no-punish regions of instances have a controller)
  using Get = unsigned char* (*)(void*, float, float);
  static const Get get[3] = {gsfn<Get>("_ZN11UERegionSet18GetPKRegionByPointEff"),
                             gsfn<Get>("_ZN11UERegionSet25GetSanctuaryRegionByPointEff"),
                             gsfn<Get>("_ZN11UERegionSet22GetPKFreeRegionByPointEff")};
  void* set = (unsigned char*)wt + 0xb8;
  int bits = 0;
  for (int i = 0; i < 3; i++) {
    unsigned char* r = get[i] ? get[i](set, x, z) : nullptr;
    if (r && r[0xc]) bits |= 1 << i;
  }
  return bits;
}

// WorldRegion::IsLeagueWarZone: a zone of the war of the guilds that is on
bool task_war_zone(int worldTid, float x, float z) {
  if (worldTid <= 0 || !g_ready || g_regionOn.empty()) return false;
  WorldTemplate* wt = task_world_templ(worldTid);
  static const auto get = gsfn<unsigned char* (*)(void*, float, float)>("_ZN11UERegionSet25GetLeagueWarRegionByPointEff");
  if (!wt || !get) return false;
  unsigned char* r = get((unsigned char*)wt + 0xb8, x, z);
  return r && regionOn(worldTid, r, false);
}

// gs image WorldTemplateManager::Get(this, world) -> ours
static WorldTemplate* task_world_templ_thunk(void*, int world) { return task_world_templ(world); }

bool tasks_ready() { return g_ready; }

bool tasks_init(const std::string& gsDir) {
  if (g_ready) return true;
  if (!items_ready()) { host_log(false, "skillhost tasks: no gs item system, no quests\n"); return false; }
  if (!resolve()) return false;
  for (const char* s : kGsLogic) g_logic.insert(s);
  int missing = 0;
  int got = patchLibtaskGot(&missing);
  if (got < 0) { host_log(false, "skillhost tasks: libtask.so not found in the process\n"); return false; }
  int hooks = hookTaskInterface();
  char old[4096];
  if (!getcwd(old, sizeof old)) old[0] = 0;
  if (chdir(gsDir.c_str()) != 0) { host_log(false, "skillhost tasks: no gs folder %s\n", gsDir.c_str()); return false; }
  std::string path = confValue("gs.conf", "Data", "path"), file = confValue("gs.conf", "Data", "task_data");
  {
    char abs[4096];
    g_gsDir = getcwd(abs, sizeof abs) ? abs : gsDir;
    std::string r = confValue("gs.conf", "WorldConfig", "root_path"), f = confValue("gs.conf", "WorldConfig", "region_data");
    if (!r.empty()) g_mapRoot = r;
    if (!f.empty()) g_regionFile = f;
    loadWorldPaths("gs.conf");
    if (uintptr_t a = (uintptr_t)gsimage_sym("_ZN20WorldTemplateManager3GetEi")) hookGs(a, (void*)task_world_templ_thunk);
  }
  if (path.empty()) path = "./config/";
  if (file.empty()) file = "tasks.bytes";
  std::string taskData = path + file;
  // gs InitTaskSystem(path, itemdataman::GetElementDataMan(Game::GetDataMan()))
  bool ok = false;
  auto getDM = (void* (*)())gsimage_sym("_ZN4Game10GetDataManEv");
  auto getEDM = (void* (*)(void*))gsimage_sym("_ZN11itemdataman17GetElementDataManEv");
  auto inst = (ATaskTemplMan * (*)())dlsym(RTLD_DEFAULT, "_ZN13ATaskTemplMan11GetInstanceEv");
  auto init = (bool (*)(ATaskTemplMan*, void*, const char*))dlsym(RTLD_DEFAULT, "_ZN13ATaskTemplMan4InitEP14elementdatamanPKc");
  if (getDM && getEDM && inst && init) ok = init(inst(), getEDM(getDM()), taskData.c_str());
  if (!ok) host_log(false, "skillhost tasks: %s did not load\n", taskData.c_str());
  // the quest scripts: a lua state as gs lua_state_manager makes one, with
  // TaskScriptServer::Init(L, "config/taskscript/TaskEvent.lua")
  if (ok) {
    auto newstate = (lua_State * (*)())gsimage_sym("luaL_newstate");
    auto openlibs = (void (*)(lua_State*))gsimage_sym("luaL_openlibs");
    auto sinit = (bool (*)(lua_State*, const char*))dlsym(RTLD_DEFAULT, "_ZN16TaskScriptServer4InitEP9lua_StatePKc");
    if (newstate && openlibs && sinit) {
      g_lua = newstate();
      if (g_lua) {
        openlibs(g_lua);
        std::string script = path + "taskscript/TaskEvent.lua";
        if (!sinit(g_lua, script.c_str())) host_log(false, "skillhost tasks: %s did not load (script quests fail)\n", script.c_str());
      }
    }
  }
  if (old[0] && chdir(old) != 0) {}
  if (!ok) return false;
  g_ready = true;
  host_log(false, "skillhost tasks: quests ready (%s): libtask imports to gs %d (missing in gs %d), gs TaskInterface methods replaced %d\n",
           taskData.c_str(), got, missing, hooks);
  return true;
}

static TaskCtx* newCtx(int64_t role) {
  TaskCtx* c = new TaskCtx();
  memset(&c->ti, 0, sizeof c->ti);
  c->ti._vptr = g_tiVtbl ? (char*)g_tiVtbl + 16 : nullptr;
  c->ti._imp = (PlayerImpl*)c;
  c->role = role;
  memset(c->pt, 0, sizeof c->pt);
  PT_ctor(c->pt);
  c->ptBuilt = true;
  return c;
}

bool tasks_has(int64_t role) { return g_ctx.count(role) != 0; }

void tasks_drop(int64_t role) {
  auto it = g_ctx.find(role);
  if (it == g_ctx.end()) return;
  TaskCtx* c = it->second;
  if (c->ptBuilt) PT_dtor(c->pt);
  delete c;
  g_ctx.erase(it);
}

bool tasks_load(int64_t role, const unsigned char* data, size_t n, const TaskSnap& snap) {
  if (!g_ready) return false;
  tasks_drop(role);
  TaskCtx* c = newCtx(role);
  c->snap = snap;
  repuFromSnap(c);
  g_ctx[role] = c;
  // player_task::InitTaskData: LoadBin; a role without data starts empty
  static const unsigned char none[1] = {0};
  PT_init(c->pt, n ? data : none, n);
  TI_AfterLoad(&c->ti);
  // GS_AfterLoadData marks bad data with ReleaseAndSetInvalid: then nothing
  // is saved back (the role keeps what it has)
  // PlayerTaskData::GetGoodStateFlag returns bool& (this + 0x908)
  auto good = (unsigned char* (*)(PlayerTaskData*))dlsym(RTLD_DEFAULT, "_ZN14PlayerTaskData16GetGoodStateFlagEv");
  c->loaded = !good || *good(PT_data(c->pt)) != 0;
  saveData(c, c->lastSaved);
  if (!c->loaded) host_log(false, "skillhost tasks: role %lld quest data (%zu bytes) did not load, not saved\n", (long long)role, n);
  flush(c);
  return c->loaded;
}

int tasks_state(int64_t role, unsigned quest) {
  static auto has = gsfn<bool (*)(TaskInterface*, unsigned)>("_ZN13TaskInterface7HasTaskEj");
  static auto done = gsfn<bool (*)(TaskInterface*, unsigned)>("_ZN13TaskInterface17IsFinishedSuccessEj");
  auto it = g_ctx.find(role);
  if (it == g_ctx.end() || !it->second->loaded || !has || !done) return -1;
  TaskInterface* t = &it->second->ti;
  return (has(t, quest) ? 1 : 0) | (done(t, quest) ? 2 : 0);
}

bool tasks_client_data(int64_t role, std::vector<unsigned char>& pkt) {
  auto it = g_ctx.find(role);
  if (it == g_ctx.end()) return false;
  alignas(16) unsigned char rw[64];
  RW_ctor(rw, 0x2000);
  PT_client(it->second->pt, rw);
  pkt.clear();
  put<uint16_t>(pkt, 115);
  put(pkt, RW_data(rw), RW_size(rw));
  RW_dtor(rw);
  return true;
}

template <class T> static T arg(const unsigned char*& p, size_t& n) {
  T v{};
  if (n >= sizeof(T)) { memcpy(&v, p, sizeof(T)); p += sizeof(T); n -= sizeof(T); }
  else n = 0;
  return v;
}

static bool g_traceBeats = getenv("SKILLHOST_TRACE_BEATS") != nullptr;

void tasks_event(int64_t role, const TaskSnap& snap, int ev, const unsigned char* a, size_t n) {
  auto itc = g_ctx.find(role);
  if (itc == g_ctx.end()) return;
  TaskCtx* c = itc->second;
  if (&c->snap != &snap) c->snap = snap;
  repuFromSnap(c);
  TaskInterface* t = &c->ti;
  if (ev != TEV_HEARTBEAT || g_traceBeats) host_log(true, "skillhost task %lld: event %d (%zu bytes)\n", (long long)role, ev, n);
  switch (ev) {
    case TEV_HEARTBEAT: TI_Heartbeat(t, arg<uint32_t>(a, n)); break;
    case TEV_CLIENT: {
      uint32_t len = arg<uint32_t>(a, n);
      if (len <= n && len) OnClientNotify(t, a, len);
      break;
    }
    case TEV_KILL: {
      uint32_t tid = arg<uint32_t>(a, n), lvl = arg<uint32_t>(a, n);
      if (TI_FinishMask(t) & 1) OnTaskKillMonster(t, tid, lvl);
      break;
    }
    case TEV_TEAM_KILL: {  // PlayerImpl::MessageHandler team exp
      uint32_t tid = arg<uint32_t>(a, n), lvl = arg<uint32_t>(a, n);
      if (TI_FinishMask(t) & 1) OnTaskTeamKillMonster(t, tid, lvl);
      break;
    }
    case TEV_GET_ITEM: OnTaskGetItem(t, arg<uint32_t>(a, n)); break;
    case TEV_LEVEL_UP: OnTaskPlayerLevelUp(t); break;
    case TEV_ENTER_WORLD: TI_EnterWorld(t); break;
    case TEV_CHECK_DELIVER: {
      uint32_t task = arg<uint32_t>(a, n);
      int64_t npc = arg<int64_t>(a, n);
      bool ok = OnTaskCheckAndDeliver(t, task, npc);
      host_log(true, "skillhost task %lld: take quest %u at NPC %lld: %s\n", (long long)role, task, (long long)npc, ok ? "given" : "refused");
      break;
    }
    case TEV_CHECK_AWARD: {
      uint32_t task = arg<uint32_t>(a, n);
      int64_t npc = arg<int64_t>(a, n);
      OnTaskCheckAward(t, task, npc);
      break;
    }
    case TEV_GIVE_UP: OnTaskGiveUpOneTask(t, arg<uint32_t>(a, n), false); break;
    case TEV_MANUAL_TRIG: OnTaskManualTrig(t, arg<uint32_t>(a, n)); break;
    case TEV_MINING: OnTaskMining(t, arg<uint32_t>(a, n)); break;
    case TEV_TEAM_MINING: {  // PlayerImpl::MessageHandler MSG 0xb0
      uint32_t tid = arg<uint32_t>(a, n);
      if (TI_FinishMask(t) & 4) OnTaskTeamMining(t, tid);
      break;
    }
    case TEV_EXCHANGE: {
      // gs PlayerExchange::ExchangeItem after the checks and the payment (gogs):
      // DeliverItem(item_tid, item_count, is_bind, 0, ...), OnTaskExchange(id)
      uint32_t id = arg<uint32_t>(a, n), tid = arg<uint32_t>(a, n), cnt = arg<uint32_t>(a, n);
      bool bind = arg<uint8_t>(a, n) != 0;
      t->DeliverItem(tid, cnt, bind, 0, 0);
      OnTaskExchange(t, id);
      host_log(true, "skillhost task %lld: exchange %u: item %u x%u\n", (long long)role, id, tid, cnt);
      break;
    }
    case TEV_FINISH_INSTANCE: {
      // gs InstancePlayerImpl::DoInstanceGradeAward after the grade (gogs):
      // OnTaskFinishInstance(tid, grade, random register), then the
      // reputation (ChangeRegionReputation(id, delta, true)), the items
      // (DeliverItem(tid, count, bind 1, 0, ...)) and ReceiveInstExp.
      uint32_t tid = arg<uint32_t>(a, n), grade = arg<uint32_t>(a, n);
      unsigned rnd = arg<uint8_t>(a, n);
      int64_t exp = arg<int64_t>(a, n);
      OnTaskFinishInstance(t, tid, grade, rnd);
      for (unsigned i = 0, k = arg<uint8_t>(a, n); i < k; i++) {
        int32_t id = arg<int32_t>(a, n), d = arg<int32_t>(a, n);
        repuChange(c, id, d, true);
      }
      for (unsigned i = 0, k = arg<uint8_t>(a, n); i < k; i++) {
        uint32_t it = arg<uint32_t>(a, n), cnt = arg<uint32_t>(a, n);
        if (it && cnt) t->DeliverItem(it, cnt, true, 0, 0);
      }
      host_inst_exp(role, exp, (int)tid);
      host_log(true, "skillhost task %lld: instance %u finished, grade %u, exp %lld\n", (long long)role, tid, grade, (long long)exp);
      break;
    }
    case TEV_REPU: {
      int32_t id = arg<int32_t>(a, n), d = arg<int32_t>(a, n);
      repuChange(c, id, d, true);
      break;
    }
    case TEV_DELIVER: {
      uint32_t tid = arg<uint32_t>(a, n), cnt = arg<uint32_t>(a, n);
      bool bind = arg<uint8_t>(a, n) != 0;
      if (tid && cnt) t->DeliverItem(tid, cnt, bind, 0, 0);
      break;
    }
    case TEV_CASH: {
      uint32_t cash = arg<uint32_t>(a, n), bind = arg<uint32_t>(a, n);
      if (cash) OnTaskConsumeCash(t, cash);
      if (bind) OnTaskConsumeBindCash(t, bind);
      break;
    }
    case TEV_MIDAS:
      OnTaskMidas(t);
      break;
    case TEV_MAIL:
      t->SendSystemMail(arg<uint32_t>(a, n));
      break;
    case TEV_NAMED: {
      uint8_t len = arg<uint8_t>(a, n);
      if (n < len + 12u) break;
      std::string name((const char*)a, len);
      a += len;
      n -= len;
      uint32_t x = arg<uint32_t>(a, n), y = arg<uint32_t>(a, n), z = arg<uint32_t>(a, n);
      // only OnTask...(TaskInterface*, whole numbers)
      size_t p = name.find("P13TaskInterface");
      if (name.compare(0, 2, "_Z") != 0 || name.find("OnTask") == std::string::npos || p == std::string::npos) break;
      if (name.find_first_not_of("ijlmhatsbcv", p + 16) != std::string::npos) break;
      if (void* fn = dlsym(RTLD_DEFAULT, name.c_str())) ((void (*)(TaskInterface*, uint32_t, uint32_t, uint32_t))fn)(t, x, y, z);
      break;
    }
    case TEV_FACT: {
      uint8_t len = arg<uint8_t>(a, n);
      if (n < len + 20u) break;
      std::string name((const char*)a, len);
      a += len;
      n -= len;
      int64_t x = arg<int64_t>(a, n), y = arg<int64_t>(a, n);
      c->facts[std::make_tuple(name, x, y)] = arg<int32_t>(a, n);
      break;
    }
    case TEV_ACTIVE: {
      uint32_t task = arg<uint32_t>(a, n);
      static auto has = (int (*)(TaskInterface*, unsigned))gsimage_sym("_ZN13TaskInterface7HasTaskEj");
      act(c, TACT_ACTIVE);
      put<uint32_t>(c->out, task); put<uint8_t>(c->out, has && (has(t, task) & 0xff) != 0);
      break;
    }
    case TEV_VIP_UP:
      OnTaskVipLevelUp(t);
      break;
    case TEV_ENTER_REGION:
      OnTaskPlayerEnterRegion(t, arg<uint32_t>(a, n));
      break;
    case TEV_LEAVE_REGION:
      OnTaskPlayerLeaveRegion(t, arg<uint32_t>(a, n));
      break;
    case TEV_USE_ITEM: {
      // gs TaskDiceItem::IsItemCanUse + OnUse (the cooldown and the random
      // pick are done by gogs): every quest of the item must pass
      // CheckCanDeliverTask(task, true), else error 0x11; then
      // OnTaskCheckAndDeliver(chosen, 0), else 0x11.
      uint8_t where = arg<uint8_t>(a, n);
      uint16_t idx = arg<uint16_t>(a, n);
      uint32_t tid = arg<uint32_t>(a, n), chosen = arg<uint32_t>(a, n);
      unsigned cnt = arg<uint8_t>(a, n);
      static auto check = (int (*)(TaskInterface*, unsigned, bool))gsimage_sym("_ZN13TaskInterface19CheckCanDeliverTaskEjb");
      int32_t res = 0;
      for (unsigned i = 0; i < cnt; i++) {
        uint32_t task = arg<uint32_t>(a, n);
        if (task && (!check || check(t, task, true) != 0)) res = 0x11;
      }
      if (!res && !OnTaskCheckAndDeliver(t, chosen, 0)) res = 0x11;
      host_log(true, "skillhost task %lld: use item %u (quest %u): %d\n", (long long)role, tid, chosen, res);
      act(c, TACT_USE_ITEM);
      put<uint8_t>(c->out, where); put<uint16_t>(c->out, idx); put<uint32_t>(c->out, tid); put<int32_t>(c->out, res);
      break;
    }
    default: host_log(false, "skillhost tasks: unknown event %d\n", ev);
  }
  flush(c);
}

void tasks_event_last(int64_t role, int ev, const unsigned char* a, size_t n) {
  auto it = g_ctx.find(role);
  if (it == g_ctx.end()) return;
  TaskSnap snap = it->second->snap;
  tasks_event(role, snap, ev, a, n);
}

// BuffMan::__RawAddBuff / Modify for a player: OnTaskGetBuff(buff id)
void tasks_buff_event(int64_t role, unsigned id) {
  auto it = g_ctx.find(role);
  if (it == g_ctx.end() || !it->second->loaded) return;
  OnTaskGetBuff(&it->second->ti, id);
  flush(it->second);
}

// PlayerLearnSkill / BatchLearnSkill: OnTaskLearnSkill(skill, new level)
void tasks_learn_skill(int64_t role, unsigned skill, unsigned level) {
  auto it = g_ctx.find(role);
  if (it == g_ctx.end()) return;
  OnTaskLearnSkill(&it->second->ti, skill, level);
  flush(it->second);
}

void tasks_level_up(int64_t role) {
  auto it = g_ctx.find(role);
  if (it == g_ctx.end()) return;
  OnTaskPlayerLevelUp(&it->second->ti);
  flush(it->second);
}

void tasks_tick() {
  uint64_t now = host_now_ms();
  for (auto& kv : g_ctx) {
    TaskCtx* c = kv.second;
    if (c->timers.empty()) continue;
    bool any = false;
    for (size_t i = 0; i < c->timers.size();) {
      if (c->timers[i].due <= now) {
        unsigned task = c->timers[i].task;
        c->timers.erase(c->timers.begin() + i);
        TaskLogic::GS_OnTaskEntryRefreashEvent(&c->ti, task);
        any = true;
      } else {
        i++;
      }
    }
    if (any) flush(c);
  }
}

// the scene data of a world changed (gogs, op 0x1D); key 0: the world is gone
void task_scene(int world, int key, int value) {
  if (key == 0) {
    g_stage.erase(world);
    return;
  }
  g_stage[world][key] = value;
  for (auto& kv : g_ctx) {  // gs: WorldImpl::SendSceneDataUpdateMSG (0x85) to the players there
    TaskCtx* c = kv.second;
    if (!c->loaded || host_player_world(kv.first) != world) continue;
    OnTaskStageVar(&c->ti, (ETaskVarType)0);
    flush(c);
  }
}
