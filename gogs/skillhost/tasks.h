#pragma once
// tasks: the quests of the original gs. libtask.so (the gs quest library,
// loaded as it is) does the quest logic; gs gives it the player through
// TaskInterface. Here TaskInterface is ours: the methods that read or change
// the player use the state gogs sends with every event (TaskSnap) and return
// what changed as actions; the methods that only work on the quest data run
// from the gs image. See ../docs/GOGS.md, section "Квести (libtask)".
#include <cstdint>
#include <string>
#include <vector>

// What gogs knows about the player, sent with every task event.
struct TaskSnap {
  bool female = false;
  bool dead = false;
  int world = 0;  // world tid
  float x = 0, y = 0, z = 0;
  int line = 0;
  int64_t money = 0;
  int cash = 0, bindCash = 0;
  int vip = 0;
  int createTime = 0;
  int renameTime = 0;
  int64_t spouse = 0;
  int marryStatus = 0;
  int64_t league = 0;
  int leagueCaste = 0;
  struct Item { uint32_t tid; uint32_t count; uint8_t loc; };
  std::vector<Item> items;       // backpacks (location 0, 1, 2)
  uint32_t equip[10] = {};       // equipment tids by slot (0: empty)
  std::vector<int> titles;
  // the NPC the event is about (service talk), for GetUnitTemplID / GetUnitPos
  int64_t npc = 0;
  uint32_t npcTid = 0;
  int npcWorld = 0;
  float npcX = 0, npcY = 0, npcZ = 0;
  // stage 3: RoleDetail achievement_point, fight_value, camp_index (255: none)
  // and reputation_data (PlayerReputation: i32[64] + 8 flag bytes; empty for
  // a new role)
  uint32_t achievement = 0;
  uint32_t fightValue = 0;
  int faction = -1;
  std::vector<unsigned char> repu;
  int intimacy = 0;  // of the couple (gogs couple.go)
  int bind = 0;      // 1 carries another player, 2 is carried, 3 and 4 share a mount (gogs bind.go)
};

// Task events (gogs -> skillhost op 0x11).
enum TaskEv {
  TEV_HEARTBEAT = 1,      // u32 tick: TaskInterface::OnHeartbeat (once a second)
  TEV_CLIENT = 2,         // u32 n, buf: C2S task_notify -> OnClientNotify
  TEV_KILL = 3,           // u32 tid, u32 level: OnTaskKillMonster
  TEV_GET_ITEM = 4,       // u32 tid: OnTaskGetItem
  TEV_LEVEL_UP = 5,       // OnTaskPlayerLevelUp
  TEV_ENTER_WORLD = 6,    // GS_OnPlayerEnterWorld
  TEV_CHECK_DELIVER = 7,  // u32 task, i64 npc: OnTaskCheckAndDeliver (NPC gives a task)
  TEV_CHECK_AWARD = 8,    // u32 task, i64 npc: OnTaskCheckAward (NPC takes a task back)
  TEV_GIVE_UP = 9,        // u32 task: OnTaskGiveUpOneTask
  TEV_MANUAL_TRIG = 10,   // u32 task: OnTaskManualTrig
  TEV_MINING = 11,        // u32 mine tid: OnTaskMining (a mine gathered)
  TEV_EXCHANGE = 12,      // u32 exchange id, u32 tid, u32 count, u8 bind: DeliverItem + OnTaskExchange
  TEV_USE_ITEM = 13,      // u8 where, u16 index, u32 tid, u32 chosen task, u8 n, n x u32 tasks: TaskDiceItem use
  TEV_FINISH_INSTANCE = 14,  // u32 tid, u32 grade, u8 random, i64 exp, u8 n, n x {i32 repu id, i32 delta},
                             // u8 m, m x {u32 item, u32 count}: InstancePlayerImpl::DoInstanceGradeAward
  TEV_TEAM_KILL = 15,     // u32 tid, u32 level: OnTaskTeamKillMonster (team exp of a kill)
  TEV_TEAM_MINING = 16,   // u32 mine tid: OnTaskTeamMining (a member within reach gathered a mine)
  TEV_REPU = 17,          // i32 id, i32 delta (0: only the new snapshot): ChangeRegionReputation(id, delta, true)
  TEV_DELIVER = 18,       // u32 item, u32 count, u8 bind: PlayerImpl::DeliverItem
  TEV_CASH = 19,          // u32 cash spent, u32 bind cash spent: OnTaskConsumeCash, OnTaskConsumeBindCash
  TEV_MIDAS = 20,         // money bought for crystals: OnTaskMidas
  TEV_VIP_UP = 21,        // a new VIP level: OnTaskVipLevelUp
  TEV_FACT = 24,          // u8 n, name of a TaskInterface function, i64 a, b, i32 value: the answer to TACT_FACT
  TEV_NAMED = 23,         // u8 n, name of an OnTask... function, u32 a, b, c: what growthhost saw gs call
  TEV_ACTIVE = 25,        // u32 task: does the player have it (the answer is TACT_ACTIVE)
  TEV_MAIL = 22,          // u32 mail: PlayerImpl::DeliverMail (the answer is TACT_MAIL)
  TEV_ENTER_REGION = 26,  // u32 region_id: OnTaskPlayerEnterRegion
  TEV_LEAVE_REGION = 27,  // u32 region_id: OnTaskPlayerLeaveRegion
};

// Actions (skillhost -> gogs, in 0x90 {i64 role, u16 n, actions}).
enum TaskAct {
  TACT_GIVE_ITEM = 1,   // u32 task, item (host.cpp wire format)
  TACT_TAKE_ITEM = 2,   // u32 tid, u32 count, u32 task
  TACT_MONEY = 3,       // i64 delta (+ gain, - spend), u32 task
  TACT_TRANSPORT = 4,   // i32 world, f32 x, y, z, u8 dir
  TACT_DATA = 5,        // u32 n, task data (RoleTask.TaskData, save it)
  TACT_TITLE = 6,       // i32 title, u8 1 give / 0 take away
  TACT_CASH = 7,        // i32 cash delta, i32 bind cash delta, u32 task
  TACT_MAIL = 8,        // u32 mail id, u8 n, n items (SendSystemMail)
  TACT_SKILL = 9,       // u32 skill, u32 level (DeliverSkill; no longer sent: learn.cpp learns it)
  TACT_REPU = 10,       // i32 id, i32 new value, u8 notify, u16 n, reputation_data after it
  TACT_ACHIEVE = 11,    // u32 achievement points now (DeliverAchievementPoint)
  TACT_USE_ITEM = 12,   // u8 where, u16 index, u32 tid, i32 result (0 used, else error_message code)
  TACT_CREATE_INSTANCE = 13,  // i32 instance tid (TaskInterface::CreateInstance)
  TACT_SCENE = 14,      // i32 key, i32 value, u8 1 add / 0 set (PutStageValue, ModifyStageValue)
  TACT_CONTROLLER = 15, // i32 controller, u8 on (SetMonsterController)
  TACT_GS = 17,         // u8 n, name of a gs TaskInterface function, i64 a, b, c: growthhost runs it
  TACT_FACT = 18,       // u8 n, name of a gs TaskInterface function, i64 a, b: gogs answers with TEV_FACT
  TACT_FLIGHT = 19,     // i32 NAVIGATE_MOVE_CONFIG (ForceMove)
  TACT_MINES = 16,      // i32 mine pack (SummonMineNearPlayer)
  TACT_SUMMON = 20,     // u32 summon pack, u8 at the place, i32 map, f32 x, y, z, f32 range, i64 unit (SummonUnit)
  TACT_UNSUMMON = 21,   // u16 n, n x i64 unit (UnsummonUnits)
  TACT_LEAGUE_REPU = 22,  // i32 id, i32 delta: OI_ModifyLeagueReputation of his guild
  TACT_INTIMACY = 24,     // i32 (DeliverIntimacy)
  TACT_ACTIVE = 25,       // u32 task, u8 the player has it
  TACT_CAMP_SCORE = 23,   // i32 what, i32 number (DeliverBattleFieldTaskScore)
};

// Calls into host.cpp (the player actor there).
enum { PKR_PUNISH = 1, PKR_SANCTUARY = 2, PKR_FREE = 4 };
void task_region_on(int map, int region, bool on);    // op 0x2A: a region with a controller went on or off
bool task_war_zone(int worldTid, float x, float z);   // a zone of the war of the guilds that is on
int task_pk_regions(int worldTid, float x, float z);  // PK regions of the map (region.bytes) at a point
void task_scene(int world, int key, int value);  // op 0x1D
int host_player_world(int64_t role);   // the world key of gogs, 0: no such player
int host_player_level(int64_t role);   // -1: no such player
int host_player_prof(int64_t role);
int64_t host_player_team(int64_t role);  // 0: in no team
bool host_player_dead(int64_t role);
bool host_league_owner(int64_t role);
unsigned host_skill_level(int64_t role, unsigned skill);
void host_task_exp(int64_t role, int64_t exp, unsigned task);  // ReceiveTaskExp (receive_exp reason 4)
void host_inst_exp(int64_t role, int64_t exp, int tid);       // ReceiveInstExp (receive_exp reason 9)
void host_send_self(int64_t role, const void* pkt, size_t n);  // S2C to the player (0x82 mode 1)
void host_task_result(int64_t role, const std::vector<unsigned char>& actions, uint16_t count);  // 0x90
void host_log(bool verbose, const char* fmt, ...);
// quest buffs (buffs.cpp); ids are BuffMan ids (skill buff id + 0xfff)
bool host_buff_exist(int64_t role, int id);
int host_buff_level(int64_t role, int id);
int host_buff_time_left(int64_t role, int id);
void host_buff_remove(int64_t role, int id);
void host_buff_deliver(int64_t role, unsigned skillBuffID, bool keep = true);  // SkillInterface::AddSkillBuff; keep false: not in BuffData
void host_skill_buff(int64_t id, unsigned buff, int what);  // gogs ladder.go
int host_skill_buff_level(int64_t id, unsigned buff);           // gogs region.go
uint64_t host_now_ms();
void learn_deliver(int64_t role, unsigned skill);  // learn.cpp: TaskInterface::DeliverSkill
void tasks_learn_skill(int64_t role, unsigned skill, unsigned level);  // OnTaskLearnSkill (learn.cpp)

// Loads libtask's quest templates (gs.conf [Data] task_data) and wires
// TaskInterface. Needs the gs item system (items_init) first. false: no quests.
bool tasks_init(const std::string& gsDir);
bool tasks_ready();

// The player's quest data (RoleTask.TaskData; empty for a new role) ->
// player_task::InitTaskData + GS_AfterLoadData. false: data did not load (the
// role keeps it, nothing is saved back).
bool tasks_load(int64_t role, const unsigned char* data, size_t n, const TaskSnap& snap);
void tasks_drop(int64_t role);
bool tasks_has(int64_t role);
int tasks_state(int64_t role, unsigned quest);  // bit 0 HasTask, bit 1 IsFinishedSuccess, -1: no quests loaded

// S2C task_data (115) for C2S get_task_data: PlayerTaskData::SaveForClient.
bool tasks_client_data(int64_t role, std::vector<unsigned char>& pkt);
// One event; the actions go to gogs (host_task_result) when there are any.
void tasks_event(int64_t role, const TaskSnap& snap, int ev, const unsigned char* args, size_t n);
// The same with the last snapshot gogs sent (events skillhost finds itself: kills).
void tasks_event_last(int64_t role, int ev, const unsigned char* a, size_t n);
// From skillhost itself (level up after task or kill exp): uses the last snapshot.
void tasks_buff_event(int64_t role, unsigned buffID);  // OnTaskGetBuff
void tasks_level_up(int64_t role);
// Wait timers (InsertWaitTimer), called from the main loop.
void tasks_tick();
