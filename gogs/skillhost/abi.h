// ABI mirror of the gs types that libskill.so uses. Layouts and method
// signatures come from gs DWARF (gdb ptype /o). Only what skillhost calls or
// implements is declared; mangled names must match gs exactly.
#pragma once
#include <vector>
#include <cstdint>
#include <cstddef>

struct Vector3 {
  float x, y, z;
};

// gs XID has a user-provided copy ctor: non-trivial for calls, so it is
// passed and returned through memory. Keep that here.
struct XID {
  int type;
  int64_t id;
  XID() : type(-1), id(-1) {}
  XID(int t, int64_t i) : type(t), id(i) {}
  XID(const XID& o) : type(o.type), id(o.id) {}
  XID& operator=(const XID& o) { type = o.type; id = o.id; return *this; }
  bool operator==(const XID& o) const { return type == o.type && id == o.id; }
  bool operator<(const XID& o) const { return type < o.type || (type == o.type && id < o.id); }
};

struct attacker_info_t {
  XID attacker, aggro_attacker, master, subobject;  // 0,16,32,48
  unsigned char level, eff_level;                   // 64
  int gate_id, sid;                                 // 68
  Vector3 pos;                                      // 76
  unsigned char dir;                                // 88
  int64_t team_id, league_id;                       // 96,104
  bool league_freewar_state;                        // 112
  int npc_tid;                                      // 116
  float fatigue_money_ratio, fatigue_drop_ratio, body_size, break_addon_ratio;  // 120..
  int64_t exclusive_owner;                          // 136
  char exclusive_owner_type;                        // 144
  XID cur_target;                                   // 152
};
static_assert(sizeof(attacker_info_t) == 168, "attacker_info_t");

struct minor_param_t { int summon_cfg_tid; float range; int summon_ctrl_group_id; };

struct AttackMSG {
  uint16_t skill_id; unsigned char skill_level; char force_attack; char damage_type;  // 0
  XID target_id;            // 8
  XID target;               // 24
  Vector3 target_pos;       // 40
  unsigned char run_advance;  // 52
  float skill_modify[8];    // 56
  float skill_dmg_ratio, skill_final_dmg_ratio;  // 88
  int skill_dmg_value, skill_hit_rate;           // 96
  float skill_crit_rate, skill_crit_dmg_ratio, skill_rout_rate, skill_impale_rate, skill_rage_rate;  // 104
  int self_hp, self_mp;     // 124
  int attr_dmg_value[5];    // 132
  int aggro;                // 152
  uint16_t subobj_pid, subobj_rpid;  // 156
  char back_sensitive; unsigned char attack_stage; bool can_hit_air;  // 160
  float min_range;          // 164
  int affect_type;          // 168
  int subobj_go_path_damage_count, subobj_ret_path_damage_count;  // 172
  attacker_info_t ainfo;    // 184
  int damage_low, damage_high, hit;  // 352
  float crit_rate, crit_dmg_ratio;   // 364
  unsigned int target_faction;       // 372
  int pierce, luck_heal_rate, spec_damage, pvp_damage;  // 376
  float pvp_damage_ratio;            // 392
  int final_dmg_fade_ratio;          // 396
  int prop_dmg[5];                   // 400
  int master[5];                     // 420
  int direct_dmg_rate, rout, impale; // 440
  float rage_master;                 // 452
  int attack_master;                 // 456
  bool rage_state; unsigned char feedback_mask;  // 460
  int hit_add, subobj_max_coverage;  // 464
  float subobj_max_range, subobj_affect_radius, subobj_affect_length, subobj_affect_angle;  // 472
  bool destroy_subobject; char attacker_mode; short number; unsigned char bitflag;  // 488
  minor_param_t mp;                  // 496
  char skill_type;                   // 508
  float charge_time;                 // 512
  uint64_t vtick;                    // 520
};
static_assert(sizeof(AttackMSG) == 528, "AttackMSG");
static_assert(offsetof(AttackMSG, ainfo) == 184, "ainfo");
static_assert(offsetof(AttackMSG, damage_low) == 352, "damage_low");
static_assert(offsetof(AttackMSG, vtick) == 520, "vtick");

namespace SKILL {
struct Data {
  unsigned int id;          // 0
  char forceattack;         // 4
  char outlevel;            // 5
  short level;              // 6
  int stateindex, counter, cooltime, itemlocation, itemid, itemindex;  // 8..28
  XID target;               // 32
  Vector3 pos;              // 48
  Vector3 pos2;             // 60
  bool consumable;          // 72
  float cargs[2];           // 76
  char flag; bool buff_skill; char move_type; bool do_charge; bool canceled;  // 84..88
  float be_canceled_cost_ratio;  // 92
};
}  // namespace SKILL
static_assert(sizeof(SKILL::Data) == 96, "Data");

class ObjectInterface;
struct ActiveImpl;   // our Actor (opaque to libskill)
struct active_prop;  // 4832-byte buffer inside Actor
class base_wrapper;
struct Buff;
struct feedback_msg;
struct checkfeedback_msg;
enum MP_TYPE { MP_0 = 0 };
enum SKILL_MASK { SKILL_MASK_0 = 0 };

namespace UESKILL {
class Skill;
class Caster;
class SkillInterface {
 public:
  unsigned char raw[576];
  SkillInterface();
  ~SkillInterface();
  static bool Init();
  int LearnToLevel(uint16_t, unsigned char, ObjectInterface, bool);
  int InsertSkill(uint16_t, unsigned char, ObjectInterface, SKILL_MASK);
  void NpcLearnSkill(uint16_t, ObjectInterface, int);
  void PassiveSkillHandle(ObjectInterface&, int skill, int level, char undo);
  char PrepareSkill(SKILL::Data&, ObjectInterface&);
  char StartSkill(SKILL::Data&, ObjectInterface&, int&, int&);
  char Run(SKILL::Data&, ObjectInterface&, int&, int&);
  int OnSkillEnd(ObjectInterface&, bool);
  int InstantSkill(SKILL::Data&, ObjectInterface&);
  bool BeEnchanted(ObjectInterface&, const XID&, const Vector3&, AttackMSG&, bool);
  char CommonAttack(int, unsigned char, ObjectInterface&, const XID&);
  void Heartbeat(ObjectInterface, unsigned int);
  int GetSkillLevel(uint16_t) const;
  float GetSkillRange(uint16_t, ObjectInterface);
  float NpcCastRange(uint16_t, ObjectInterface, int);
  static char GetType(uint16_t);
  static bool IsInstant(uint16_t);
  static int GetSkillSelectType(uint16_t);  // 4: needs no target (gs IsNoSelect)
  static bool IsChannel(int);
  bool IsCasting() const;
  bool IsWait4StopCharge(ObjectInterface&, unsigned short);
  bool StopCharge(unsigned short);
  int DebugPrint();
  void Load(ObjectInterface&, base_wrapper&);
  void Save(base_wrapper&);
  void SaveForClient(base_wrapper&);
  void LoadInnateSkills(ObjectInterface&);
  void OnEnterScene(ObjectInterface&);
  void EventReset(ObjectInterface&);
  int Learn(uint16_t, ObjectInterface, bool, int);
  int CastRune(uint16_t, unsigned char, int, ObjectInterface);
  int GetCoolDownTime(uint16_t, unsigned char, ObjectInterface);
  float GetSkillMinRange(uint16_t, ObjectInterface);
  bool TestCoolTime(ObjectInterface&, int);
  int AddSkillBuff(ObjectInterface, unsigned short, bool, int);
  void ModifyImmuneMask(int, bool);
  int DelSkillBuff(ObjectInterface, unsigned short);
  bool HasBuff(unsigned short, ObjectInterface);
  int GetBuffLevel(ObjectInterface&, unsigned short) const;
  int Upgrade(int, unsigned int, ObjectInterface);  // equipment: enhance_skill_addon
  int Degrade(int, unsigned int, ObjectInterface);
  int RemoveSkill(uint16_t, ObjectInterface);       // equipment: enhance_skill_learn_addon
  int AddSkill(uint16_t, ObjectInterface, unsigned char, SKILL_MASK);  // TaskInterface::DeliverSkill
  std::vector<XID> TriggerSubobj(ObjectInterface&, AttackMSG&, const XID&, const Vector3&, const std::vector<XID>&);
  void RemoteCtrlSubobjectDisappeared(ObjectInterface&, int);
  void OnAteSubobj(ObjectInterface&, const XID&, const Vector3&, int);
};
}  // namespace UESKILL
static_assert(sizeof(UESKILL::SkillInterface) == 576, "SkillInterface");

// 16 bytes, user-provided copy ctor + dtor: passed by value through memory.
class ObjectInterface {
 public:
  ActiveImpl* _imp;
  short _update_flag;
  bool _sync_flag, _ignore_flag, _skip_flag;

  ObjectInterface(ActiveImpl* a) : _imp(a), _update_flag(0), _sync_flag(false), _ignore_flag(false), _skip_flag(false) {}
  // gs: the copy starts with no update / sync flags
  ObjectInterface(const ObjectInterface& o)
      : _imp(o._imp), _update_flag(0), _sync_flag(false), _ignore_flag(o._ignore_flag), _skip_flag(o._skip_flag) {}
  void SendClientExtraSkill(int skill, int level);  // player_extra_skill (52)
  ~ObjectInterface();
  // learn.cpp: the cost of learning a skill (SkillStub::CanLearn / DoLearnCost)
  int64_t GetMoney();
  void DecMoney(long amount, int reason, long arg);
  bool CheckItemAtBackpack(int tid, int count);
  int TakeOutItem(int tid, int count);
  // host.cpp: small gs ObjectInterface functions
  static Vector3& RotateVector(Vector3& v, float s, float c);
  int GetPropertyAttack(int i);
  void SendFightBubble(int64_t target, short bubble);
  void Sneak(bool on);
  void SetOverWhelmingMode(bool on, int secs);
  bool GetRageState() const;
  bool InQteState();
  void Transform(int id);  // transform.cpp: ActiveImpl::SkillChangeShape
  // host.cpp: what the two camps gathered, for the towers and soldiers of the camp war
  float GetCampRedWoodRatio();
  float GetCampRedMineRatio();
  float GetCampRedFruitRatio();
  float GetCampBlueWoodRatio();
  float GetCampBlueMineRatio();
  float GetCampBlueFruitRatio();
  // host.cpp: summons (gs ObjectInterface::CreateMinors: SUMMON_MONSTER_NPC_PACK_CONFIG id)
  void CreateMinors(unsigned int pack, std::vector<long>* out, bool atPos, const Vector3& pos, float height, float a);
  void VictimCreateMinors(const minor_param_t& p);
  int GetServantParam(int n, int servant) const;
  int GetServantSkillLevel(unsigned short skill) const;
  // subobj.cpp: SubObjects (gs ObjectInterface::CreateSubObject / SendTriggerSubobject / TriggerRemoteCtrlSubObject)
  bool CreateSubObject(int tid, const Vector3& pos, const Vector3& dir, float speed, const AttackMSG& atkMsg, int flag, int delayMs, int hitBackTid, const XID& target, float scale);
  void SendTriggerSubobject(long subobjId, unsigned short performId, unsigned short performTimeMs, const Vector3& pos, long targetId);
  void TriggerRemoteCtrlSubObject(const AttackMSG& atkMsg, const XID& target, const Vector3& pos);
  void SetFloat(bool on);
  void SetDying(bool on);
  void ModifyLeagueWarScore(int);
  void SetDart(int);
  void SetLeagueWarFighting(bool);
  void SetLeagueWarScoring(bool);

  struct RegionEnchant1Param { Vector3 pos; float radius; size_t max_count; bool exclude_self; int affect_type; int enemy_faction; char force_attack; unsigned int world_id; char target_type; XID target; };
  struct RegionEnchant2Param { Vector3 pos; float radius; float range; size_t max_count; bool exclude_self; int affect_type; int enemy_faction; char force_attack; };
  struct RegionEnchant3Param { Vector3 pos; float cos_half_angle; float radius; size_t max_count; bool exclude_self; int affect_type; int enemy_faction; char force_attack; };

  // implemented in impl.cpp
  static uint64_t GetTick();
  static float Rand();
  UESKILL::SkillInterface& GetSkillInterface();
  active_prop& GetProperty();
  const Vector3& GetPos();
  int GetDiversePrayTime(unsigned char) const;
  void AddAggro(const XID&, int, int);
  void AddAggroToEnemy(const XID&, int);
  void BeTaunted(const XID&, int);
  const XID& GetSelfID();
  const XID& GetID() const;
  int GetLevel();
  int GetProfession();
  int GetLeagueRank();
  int GetLeagueSkillLevelMax();
  bool IsMapOwnerLeague();
  int GetSkillPlus(int k);
  int GetBranch();
  int GetBranchMaskIdx();
  XID GetTarget();
  const Vector3& GetDirection();
  bool IsDead();
  bool IsPlayerClass() const;
  bool IsNpcClass() const;
  bool IsPetClass() const;
  unsigned int GetWorldID();
  float GetBodySize();
  float GetCollideRadius();
  bool QueryObject(const XID&, unsigned int&, Vector3&, float&, int&);
  bool QueryObjectPosition(const XID&, Vector3&) const;
  bool TestCoolDown(int);
  void SetCoolDown(int, int);
  void SubCoolDown(int id, int ms);
  void KnockBack(const Vector3& from, float dist, int ms, int height);
  void SkillMove(const Vector3& pos, char type, short ms, unsigned short, float height);
  void InsertSubCoolDown(int id, int ms);
  void RemoveSubCoolDown(int id);
  int GetSubCoolDown(int id);
  bool IsMoveStoped() const;
  float GetTerrainHeightAt(const Vector3&) const;
  bool IsWalkable(const Vector3&);
  bool GetValidPos(Vector3&, bool);
  bool GetMovePos(Vector3, Vector3&);
  void FillAttackMsg(const XID&, AttackMSG&);
  void Enchant(const XID&, AttackMSG&, int);
  bool IsInTeam();                                  // host.cpp: team (gogs op 0x17)
  bool IsInTeamInstance() const;                    // host.cpp: the world copy is a type 1 instance
  void TeamEnchant(AttackMSG&, float, bool, bool);  // host.cpp: gs PlayerImpl::SendMsgToTeam
  void RegionEnchant1(RegionEnchant1Param&, AttackMSG&, int);
  void RegionEnchant2(RegionEnchant2Param&, AttackMSG&, int);
  void RegionEnchant3(RegionEnchant3Param&, AttackMSG&, int);
  int DoDamage(const XID&, const AttackMSG&, int, bool, int, const Vector3&, const Vector3&);
  void DoEnchant(const XID&, const AttackMSG&, int, bool, char, int, const Vector3&);
  void BeHurt(const XID&, const attacker_info_t&, int, bool, char);
  void SendPerformSkill(unsigned short, unsigned char, unsigned char, unsigned short, unsigned char, unsigned char,
                        unsigned short, const XID*, unsigned short, unsigned char, unsigned short, unsigned short,
                        const Vector3&, float*, int);
  void OnSkillCast(unsigned short, const XID&);
  void SendAttackFeedBack(const XID&, int);
  void EnterCombatStateWhileAttack(const XID&);
  void EnterCombatStateWhileBeAttack(const XID&);
  bool IsCombatState();
  char GetCombatState();
  char GetForceAttack() const;
  int GetPropType() const;

  // buffs.cpp: BuffMan, BuffNotifier, active_seal, properties
  bool AddBuff(Buff*);
  bool RemoveBuff(int);
  void DispelBuff(int, int);
  void DispelBuff(int);
  bool ModifyBuff(int, int, void*, unsigned long);
  bool IsBuffExist(int);
  void BuffAdjustDamage(float&, const XID&, const AttackMSG&, int&);
  void AddBuff(unsigned short, short, long, int);
  void UpdateBuff(unsigned short, short, long, int);
  void RemoveBuff(unsigned short, short, long);
  void SyncBuffInfo();
  void IncVisualState(unsigned short);
  void DecVisualState(unsigned short, unsigned short);
  void SendBuffTakeEffect(long, unsigned short);
  void EnableBuffDecay(float, int);
  void DisableBuffDecay();
  bool IsEnableBuffDecay(float&, int&);
  int GetBuffDecayTimes();
  void IncreaseBuffDecayTimes();
  void DecreaseBuffDecayTimeout();
  float GetBuffDurationFadeRatio(unsigned long);
  void EnhanceBuffDurationFadeRatio(unsigned long, float);
  int GetBuffEvade();
  int GetImmuneMask();
  void UpdateImmuneMask(int);
  int GetEvade();
  int GetHPGen(unsigned long);
  void EnhanceHit(int);
  void EnhanceRout(int);
  void EnhanceBlock(int);
  void EnhanceEvade(int);
  void EnhanceMaxHP(int);
  void EnhanceSpeed(float);
  void EnhanceBelief(int);
  void EnhanceDamage(int);
  void EnhanceImpale(int);
  void EnhancePierce(int);
  void EnhanceAgility(int);
  void EnhanceDefense(int);
  void EnhanceCritRate(int);
  void EnhanceStrength(int);
  void EnhanceBuffEvade(int);
  void EnhanceFortitude(int);
  void EnhanceScaleMaxHP(int);
  void EnhanceScaleSpeed(int);
  void EnhanceScaleDamage(int);
  void EnhanceAttackMaster(int);
  void EnhanceAttackResist(int);
  void EnhanceConstitution(int);
  void EnhanceIntelligence(int);
  void EnhanceScaleDefense(int);
  void EnhanceImpairCritRate(int);
  void EnhancePVPDamageRatio(float);
  void EnhancePVPDefenseRatio(float);
  void EnhanceHPGen(unsigned long, int);
  void EnhanceMaster(unsigned long, int);
  void EnhanceResist(unsigned long, int);
  void EnhancePropDef(unsigned long, int);
  void EnhancePropDmg(unsigned long, int);
  void EnhanceHealAddonRatio(float, char);
  void EnhanceBreakAddonRatio(float);
  void EnhanceFinalDamageFadeRatio(int);
  void EnhanceExpIncRatio(float);
  void SetSpeedLimit(bool, bool, float);
  void Heal(const XID&, unsigned long, bool);
  void SetSilentSeal(bool);
  void SetRootSeal(bool);
  void SetIdleSeal(bool);
};
static_assert(sizeof(ObjectInterface) == 16, "ObjectInterface");
