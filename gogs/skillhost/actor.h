// skillhost actors (our ActiveImpl) and the host helpers that host.cpp and
// buffs.cpp share.
#pragma once
#include "abi.h"
#include "items.h"
#include "reward.h"

#include <functional>
#include <array>
#include <cstdint>
#include <cstdio>
#include <deque>
#include <map>
#include <memory>
#include <random>
#include <vector>

extern int g_verbose;
#define LOGI(...) fprintf(stderr, __VA_ARGS__)
#define LOGV(...) do { if (g_verbose) fprintf(stderr, __VA_ARGS__); } while (0)

extern uint64_t g_now;  // ms since start, updated by the loop
extern std::mt19937 g_rng;

enum { XID_PLAYER = 1, XID_NPC = 2, XID_SUBOBJECT = 4 };

struct Cast {
  bool on = false;
  bool instant = false;
  SKILL::Data d;
  uint64_t due = 0;   // ms
  int next = 0;       // ms, gs session "next interval"
  int period = 0;     // ms
};

class BuffMan;  // buffs.cpp

// gs buff_t of BuffNotifier (one buff icon), as object_buff_notify sends it
#pragma pack(push, 1)
struct BuffIcon {
  uint16_t id;
  int16_t level;
  int32_t persist;  // seconds left (BuffNotifier::Update counts down)
  int32_t end;      // absolute end (Timer::GetSystemTime seconds), 0 = none
  int64_t sender;
};
#pragma pack(pop)
static_assert(sizeof(BuffIcon) == 20, "buff_t");

struct ActiveImpl {
  XID id;
  int world = 0;
  Vector3 pos{0, 0, 0};
  Vector3 dirv{0, 0, 1};
  unsigned char dir = 0;
  bool npc = false;
  bool monster = false;  // NPC that players may attack
  bool subobj = false;   // subobj.cpp: SubObject virtual actor (flag/zone/projectile)
  XID subOwner;          // subobj: real owner XID (attacker)
  bool subOwnerPlayer = false;  // subobj: owner is on the players' side
  int64_t subOwnerTeam = 0;     // subobj: owner's team id
  int tid = 0;
  uint16_t atkSkill = 0;   // NPC: MONSTER_CONFIG id_normal_attack (NPCTemplate normal_attack[0], level 1)
  float atkRange = 0;      // SkillInterface::NpcCastRange of it
  int pray[4] = {};        // NPC: MONSTER_CONFIG diverse_pray_time (normal attack perform times)
  float body = 0;          // gs Object body size: NPC MONSTER_CONFIG size * strong factor, player 0
  bool dead = false;
  int64_t master = 0;      // NPC: summoned by this player (gs MercenaryImpl leader), fights on its side
  int64_t onlyFor = 0;        // a monster of a story step: the only player it fights (gogs exclusive.go)
  int shareMode = 0;          // a monster called by a player (gogs questunit.go): 1 for his team, 2 for him, 3 for his guild
  int64_t shareMaster = 0, shareTeam = 0, shareLeague = 0;
  bool killToMaster = false;  // SUMMON_MONSTER_NPC_PACK_CONFIG link_kill_to_master: its damage counts for the master
  bool unhittable = false;    // monster: MONSTER_CONFIG can_be_attack 0, no enemy of the players, ...
  bool sided = false;         // monster: the three fields below are known (gogs npc_faction.go, op 0x25)
  bool mobHit = false;        // other monsters may hit it
  unsigned faction = 0, enemies = 0;  // its faction bits and GetFactionEnemy of them
  int64_t team = 0;           // player: team id (gogs op 0x17, gs player_team / Player+0x388)
  uint64_t combatUntil = 0;   // ms; gs combat timer: 10 heartbeats after a hit given or taken
  uint64_t rideOffAt = 0;     // ms: when gogs may be told again to take the player off his mount
  int sentHP = -1, sentMP = -1;  // last values sent to gogs
  alignas(16) unsigned char prop[4832];  // gs active_prop (ActiveImpl + 0x148)
  UESKILL::SkillInterface skill;
  XID target;
  std::map<int, uint64_t> cd;  // cooldown id -> ms when free
  uint64_t knockUntil = 0;     // KnockBackSession (marks 0 / 1): no second knock back meanwhile
  std::map<int, int> subCd;    // ActiveImpl::InsertSubCoolDown (skill id -> ms off its cooldown)
  Cast cast;
  std::deque<SKILL::Data> queued;
  std::map<uint16_t, uint8_t> extraSkills;   // active extra skills sent via player_extra_skill (52)
  std::map<uint16_t, uint8_t> servantSkills; // active + passive servant skills synced from growthhost (op 0x2E)
  std::map<uint16_t, uint8_t> servantLevels; // the same with the passive ones left out there: GetServantSkillLevel
  std::map<int, std::array<int, 6>> servantParams;  // servant -> Servant::Params; a summon has those of its servant only

  EquipCtx* eq = nullptr;  // player: gs equipment (items.cpp), nullptr without the gs item system

  // NPC: experience (NPCTemplate::BuildBaseProp basic exp, from gogs), exp_mode
  // and the damage list (NPCImpl::AddHurtEntry: player -> damage, level, team).
  std::vector<std::pair<uint16_t, uint32_t>> grow;  // properties of the progression systems (host.cpp setGrow)
  int leagueRank = 0, leagueSkillMax = 0;  // of a player in a guild; ObjectInterface::GetLeagueRank, GetLeagueSkillLevelMax
  bool leagueOwner = false;                // his guild owns a map
  float expBuffs = 0;                      // EnhanceExpIncRatio of the buffs
  int stageFrom = 0, stageTo = 0;          // levels that gain stageBonus more exp (the level of the server)
  float stageBonus = 0;
  int bloodPlus[5] = {};                   // PlayerBloodPerfusion: added to the damage of his five active skills
  int expMode = 0;
  struct Hurt { int64_t dmg = 0; int level = 0; int64_t team = 0; };
  std::map<int64_t, Hurt> hurt;

  // pvp.cpp: fights between players (gs PlayerPK, PlayerImpl + 0x25b8 / 0x48c8)
  struct Pk {
    char force = 0;             // C2S player_set_force_attack
    int value = 0;              // PK value (PlayerPK::PointToValue)
    int64_t league = 0;
    int invader = 0, combat = 0;                // seconds left
    int loginProtect = 0, deathProtect = 0;     // seconds left
    bool sanctuary = false;     // in a peace zone (as the client knows)
  } pk;

  // pvp.cpp: the war of the guilds (gogs leaguewar.go)
  struct War {
    bool fight = false;         // object state 0x800000 (SetLeagueWarFighting)
    bool scoring = false;       // object state 1 << 60: who kills him gets a point
    float owner = 0;            // his guild owns the map of this dungeon: the ratio on top (PlayerImpl + 0x4b04)
    unsigned feastTask = 0;     // the quest of the guild banquet and what its experience is multiplied with
    float feast = 1;
  } war;

  // side.cpp: gs BattlePlayerImpl (faction +0x4c74, enemy +0x4c70, SetStandardProp)
  struct Side {
    unsigned faction = 0, enemies = 0;  // 0: no side, the PK rules hold
    std::vector<std::pair<int, int>> std;  // offset in prop, what the standard level added there
  } side;

  // duel.cpp: gs PlayerDuel (+0x41e8) and DuelBuff
  struct Duel {
    int64_t target = 0;         // the opponent
    int mode = 0, secs = 0;     // 1 preparing, 2 fighting; seconds left
    int grace = 0;              // seconds after the end in which the two cannot hurt each other
    int ask = 0, askSecs = 0;   // 1 asked other for a duel, 2 answered yes; seconds left
    int64_t other = 0;
  } duel;

  // fury.cpp: rage, the guard bar of a boss, the button series
  struct Fury {
    uint64_t hitAt = 0, takenAt = 0;  // ms: the next hit given / taken that brings rage
    bool rageWaits = false;           // the state goes on after the invulnerability (PlayerImpl + 0x4ba4)
    bool calm = false;                // out of the fight since a heartbeat
    int64_t qteBoss = 0;              // player: in the series against this boss (PlayerImpl + 0x4958)
    int64_t qteNext = 0;              // it starts at the next flush
    bool boss = false;                // monster: MONSTER_CONFIG boss_type (NPCImpl + 0x270f)
    bool wasBroken = false;           // in this fight already (NPCImpl + 0x2710)
    uint64_t brokenUntil = 0;         // ms
    int64_t breaker = 0;              // the player whose hit did it (NPCImpl + 0x2810)
    int sent = 0, sentMax = 0, sentState = 0;
  } fury;

  // monster, gogs bosstune.go, 0: no limit
  int maxHit = 0;                      // the most HP one hit takes from it
  float playerMin = 0, playerMax = 0;  // percent of the full HP of a player its hit takes
  std::shared_ptr<const BossReward> reward;

  // buffs.cpp: gs BuffMan (ActiveImpl + 0x1438), BuffNotifier (+0x40),
  // active_seal (+0x1428) and the property updates ObjectInterface asked for
  BuffMan* buffs = nullptr;
  std::vector<BuffIcon> icons;
  bool iconsDirty = false;
  int visual[128] = {};
  bool visualDirty = false;
  signed char seal[16] = {};
  uint64_t sealState = 0;     // gs Object state bits of the seals (0xf0)
  int objImmune = 0;          // gs Object + 0xe8 (UpdateImmuneMask)
  short pendingUpd = 0;       // ObjectInterface _update_flag bits not applied yet
  bool propsDirty = false;    // send 0x85 / 0x8C at the next flush
  bool quiet = false;         // being deleted: no packets
  bool buffSaveDirty = false;            // buffs.cpp: the saved buffs changed (0x93)
  std::vector<unsigned char> buffSaved;  // last BuffMan::Save sent to gogs
  std::vector<unsigned char> skillSaved; // learn.cpp: last SkillInterface::Save gogs has
  bool sneak = false;         // ActiveImpl::IsSneakMode (players)
  // transform.cpp: gs ActiveImpl::ChangeShape (Object shape, ActiveImpl + 0xf0 / 0xf4 / 0xf8)
  int shape = 0, shapeType = 0;
  bool shapeForbid = false;   // BODY_TRANSFORM_CONFIG forbid_prof_skill (IsShapeForbidProfSkill)
  bool mutant = false;        // ActiveImpl + 0x10e: a MutantBuff is on
  float decayRatio = 0;       // buff decay (ActiveImpl + 0x2518..0x2524)
  int decayTime = 0, decayTimes = 0, decayTimeout = 0;

  ActiveImpl();
  ~ActiveImpl();
  unsigned char& level() { return prop[0]; }
  unsigned char& prof() { return prop[1]; }
  int64_t& exp() { return *(int64_t*)(prop + 8); }    // active_prop::Exp (NPC: the kill exp)
  int64_t& exp2() { return *(int64_t*)(prop + 16); }  // active_prop::Exp2 (stored exp)
  int& hp() { return *(int*)(prop + 24); }
  int& mp() { return *(int*)(prop + 28); }
  int& bp() { return *(int*)(prop + 32); }  // MP_TYPE 1: the guard bar of a boss
  int& rage() { return *(int*)(prop + 4816); }
  int& maxRage() { return *(int*)(prop + 4820); }
  unsigned char& rageState() { return prop[4824]; }
  int* base() { return (int*)(prop + 40); }
  int* cur() { return (int*)(prop + 404); }
  int maxHP() { return cur()[0]; }
  int maxMP() { return cur()[1]; }
  int maxBP() { return cur()[2]; }
  float curf(int off) { return *(float*)(prop + 404 + off); }
  // a gs ActiveImpl field at offset off (>= 0x148) inside active_prop
  template <class T> T& gsf(int off) { return *(T*)(prop + (off - 0x148)); }
};

extern std::map<int64_t, ActiveImpl*> g_actors;
ActiveImpl* findID(int64_t id);
void post_msg(std::function<void()> f);  // gs Game::SendMessage: after what runs now (host.cpp)
ActiveImpl* find(const XID& x);
bool strangers(ActiveImpl* a, ActiveImpl* b);  // host.cpp: one of them is there for another player only
bool monster_foe(const ActiveImpl* mon, const ActiveImpl* t);  // may a monster (or its SubObject) fight t
bool isEnemy(ActiveImpl* att, ActiveImpl* t);   // host.cpp: ActiveObject::IsEnemyObject, also for SubObjects
bool isFriend(ActiveImpl* att, ActiveImpl* t);

// ------------------------------------------------------------------ output to gogs
struct Out {
  std::vector<unsigned char> b;
  Out& u8(uint8_t v) { b.push_back(v); return *this; }
  Out& u16(uint16_t v) { return raw(&v, 2); }
  Out& i32(int32_t v) { return raw(&v, 4); }
  Out& u32(uint32_t v) { return raw(&v, 4); }
  Out& i64(int64_t v) { return raw(&v, 8); }
  Out& u64(uint64_t v) { return raw(&v, 8); }
  Out& f32(float v) { return raw(&v, 4); }
  Out& vec(const Vector3& v) { return f32(v.x).f32(v.y).f32(v.z); }
  Out& raw(const void* p, size_t n) { b.insert(b.end(), (const unsigned char*)p, (const unsigned char*)p + n); return *this; }
};

enum { S2C_AROUND = 0, S2C_SELF = 1, S2C_OTHERS = 2 };
void sendFrame(uint8_t op, const Out& o);
// S2C packet (u16 cmd + body) for gogs to deliver.
void sendS2C(int mode, const XID& actor, const Out& pkt);
// S2C packet broadcast to players near (world, x, z) via gogs frame 0x9A.
void sendS2CPos(int world, float x, float z, const Out& pkt);
void sendHP(ActiveImpl* a, const XID& attacker);
uint64_t host_now();  // ms since start
void sendProps(ActiveImpl* a);
void sendFullProps(ActiveImpl* a);
void updateProps(ActiveImpl* a);
void stopCast(ActiveImpl* a, bool interrupted = true, uint8_t reason = 0);  // SkillSession::EndSession (host.cpp)
void markCombat(ActiveImpl* t, const XID& att);
