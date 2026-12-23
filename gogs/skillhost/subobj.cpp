// subobj.cpp: SubObject runtime for skillhost (banners/flags, ground AoE
// zones, traps, totems, projectiles) mirroring original gs SubObjectImpl and
// ActiveImpl::CreateSubObject / TriggerRemoteCtrlSubObject /
// SubobjectTemplateManager::Load.
#include "subobj.h"

#include "actor.h"
#include "gsimage.h"
#include "items.h"
#include "world_terrain.h"

#include <dlfcn.h>

#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <list>
#include <map>
#include <vector>

#ifndef M_PI
#define M_PI 3.14159265358979323846
#endif

// Matches gs .rodata MAX_SUBOBJECT_LIVING_MSTIME (0xb3fde0 = 0x0002bf20).
// Exporting it here prevents gen_stubs.py from generating a 0-filled stub.
extern "C" const int MAX_SUBOBJECT_LIVING_MSTIME = 180000;

namespace {

const int kIdSpaceConfig = 4;
const int kDataTypeSubObj = 0x42;  // 66: SUBOBJ_CONFIG
const float kMaxSpeed = 40.f;
const float kMaxAngleSpeed = 360.f;
const float kMaxRadius = 30.f;
const float kDefMaxDistance = 300.f;
const uint64_t kMaxJudgeTimes = 100;
const float kTickRate = 0.02f;       // 50ms tick
const int kMaxDelayTicks = 0x13ff;   // ActiveImpl::CreateSubObject

// Trigger types matching gs SubObjectImpl::Trigger / DetermineTarget.
enum TriggerType {
  TRG_TIMER = 0,
  TRG_COLLIDE = 1,
  TRG_REMOTE = 2,
  TRG_ARRIVE_DST = 3,
  TRG_ARRIVE_RET = 4,
};

struct SubobjTmpl {
  int tid = 0;
  int move_target_type = 0;    // 0=target, 1=owner, 2=pos/dir
  int move_type = 0;           // 0=none, 1=linear, 2=trace
  int move_perform_type = 0;   // 0=linear, 1=circle
  float init_speed = 0.f;
  float acceleration = 0.f;
  float min_speed = 0.f;
  float max_speed = 0.f;
  float stop_distance = 0.f;
  int behavier_when_stop = 0;  // 0=STAY, 1=TO_OWNER, 2=REFRESH_TARGET
  float back_delay = 0.f;      // ms
  float circle_angular_speed = 0.f;
  float circle_init_radius = 0.f;
  float circle_radius_inc_speed = 0.f;
  float circle_max_radius = 0.f;
  float circle_min_radius = 0.f;
  bool circle_ccw = false;     // raw +0x44 != 0 means counter-clockwise in gs Init()

  float collide_radius = 0.f;
  int collide_trigger_type = 0;     // bitmask: 1=friend, 2=enemy, 8=owner, 16=cur_target
  int collide_interval_ticks = 0;

  uint64_t timer_init_delay_ticks = 0;
  uint64_t timer_loop_interval_ticks = 0;

  int target_type[5] = {};  // 0=timer, 1=collide, 2=remote, 3=arrive_dst, 4=return_dst
  int process_id[5] = {};   // 0=timer, 1=collide, 2=remote, 3=arrive_dst, 4=return_dst
  int remote_skill_id = 0;

  uint64_t same_target_max = 0;
  int imitate_type = 0;
  uint64_t living_time_ms = 180000;
  float living_distance = 300.f;
  uint64_t living_count = 0;
  int disappear_node = 0;           // 0=NONE, 1=ARRIVE_DST, 2=ARRIVE_RET, 3=AFTER_COLLIDE, 4=AFTER_REMOTE
  bool disappear_with_master = false;
  int limit_type = 0;               // 1=reject when full, 2=replace oldest when full
  int limit_group = 0;
  int limit_count = 0;
};

struct SubObj {
  const SubobjTmpl* tmpl = nullptr;
  ActiveImpl act;
  AttackMSG atkMsg{};
  XID owner;
  XID traceTarget;
  int moveType = 0;
  float speed = 0.f;
  float accPerTick = 0.f;
  float speedPerTick = 0.f;
  float height = 0.f;
  Vector3 dirVec{0, 0, 1};
  Vector3 movePos{0, 0, 0};     // linear anchor / circle center
  Vector3 startPos{0, 0, 0};
  Vector3 ownerRetPos{0, 0, 0};
  float moveDist = 0.f;
  int hitBackTid = 0;

  // Circle motion
  float circleAngleSpeed = 0.f;
  float circleRadius = 0.f;
  float circleRadiusIncPerTick = 0.f;
  float circleSinStep = 0.f;
  float circleCosStep = 1.f;

  // Lifecycle & triggers
  uint64_t livingTicks = 0;
  uint64_t delayTicks = 0;
  uint64_t curDelayTicks = 0;
  bool waitingDelay = false;
  bool returning = false;
  bool arrivedOnce = false;
  bool stopped = false;
  bool dead = false;
  uint64_t ticks = 0;
  uint64_t moveTicks = 0;
  uint64_t lastTimerTick = 0;
  uint64_t triggerCount = 0;
  std::map<XID, uint64_t> collideTick;
  std::map<XID, uint64_t> hitCount;
  std::vector<XID> hitExclude;
  uint64_t bornOrder = 0;
};

struct PendingSubObj {
  uint64_t dueMs = 0;
  int64_t ownerId = 0;
  int tid = 0;
  Vector3 pos{};
  Vector3 dir{};
  float speed = 0.f;
  AttackMSG atkMsg{};
  int flag = 0;
  int hitBackTid = 0;
  XID target{};
  float scale = 0.f;
};

static std::map<int, SubobjTmpl> g_tmpls;
static std::map<int64_t, SubObj*> g_subobjs;
static std::list<PendingSubObj> g_pendingSubobjs;
static uint32_t g_nextIdx = 1;
static uint16_t g_nextSeq = 1;
static uint64_t g_nextOrder = 1;

static inline int32_t rdI32(const unsigned char* p, size_t off) {
  int32_t v;
  memcpy(&v, p + off, sizeof v);
  return v;
}
static inline float rdF32(const unsigned char* p, size_t off) {
  float v;
  memcpy(&v, p + off, sizeof v);
  return v;
}

static uint64_t msToTicks(float ms) {
  if (ms <= 0.f) return 0;
  return (uint64_t)(int)(ms * kTickRate + 0.5f);
}

static float horizDist2(const Vector3& a, const Vector3& b) {
  float dx = a.x - b.x;
  float dz = a.z - b.z;
  return dx * dx + dz * dz;
}

static bool normalizeXZ(Vector3& v) {
  v.y = 0.f;
  float l2 = v.x * v.x + v.z * v.z;
  if (l2 < 1e-8f) return false;
  float inv = 1.f / std::sqrt(l2);
  v.x *= inv;
  v.z *= inv;
  return true;
}

static unsigned char vecToDir(const Vector3& v) {
  float ang = std::atan2(v.z, v.x);
  if (ang < 0.f) ang += 2.f * (float)M_PI;
  int d = (int)(ang * 128.f / (float)M_PI + 0.5f);
  return (unsigned char)(d & 0xff);
}

static ActiveImpl* findAny(const XID& x) {
  if (x.id <= 0) return nullptr;
  if (x.type == XID_SUBOBJECT) return subobj_find(x.id);
  if (ActiveImpl* a = findID(x.id)) return a;
  return subobj_find(x.id);
}

static bool ownerPlayerSide(const SubObj* s) { return s->act.subOwnerPlayer; }

static bool isTargetEnemy(const SubObj* s, ActiveImpl* t) {
  if (!t || t->subobj || t->dead) return false;
  if (strangers(const_cast<ActiveImpl*>(&s->act), t)) return false;
  if (ownerPlayerSide(s)) return !t->unhittable && t->npc && t->monster && !t->master;
  return t->id.id != s->act.subOwner.id && monster_foe(findID(s->act.subOwner.id), t);
}

static bool isTargetFriend(const SubObj* s, ActiveImpl* t) {
  if (!t || t->subobj || t->dead) return false;
  if (t->id.id == s->act.subOwner.id || strangers(const_cast<ActiveImpl*>(&s->act), t)) return false;
  bool tPlayerSide = !t->npc || t->master != 0;
  return ownerPlayerSide(s) == tPlayerSide && !isTargetEnemy(s, t);
}

static bool checkCanTrigger(const SubObj* s, ActiveImpl* t) {
  int mask = s->tmpl->collide_trigger_type;
  if ((mask & 2) && isTargetEnemy(s, t)) return true;
  if ((mask & 1) && t->id.id != s->act.subOwner.id && isTargetFriend(s, t)) return true;
  if ((mask & 8) && t->id.id == s->act.subOwner.id) return true;
  if ((mask & 16) && t->id.id == s->atkMsg.target.id) return true;
  return false;
}

static void determineTarget(const SubObj* s, int trigType, XID& out) {
  if (trigType < 0 || trigType > 4) return;
  switch (s->tmpl->target_type[trigType]) {
    case 1:
      out = s->act.id;
      break;
    case 2:
      out = s->traceTarget;
      break;
    case 3:
      out = s->owner;
      break;
    default:
      break;
  }
}

static void updateHitMap(SubObj* s, const std::vector<XID>& hits) {
  if (s->tmpl->same_target_max == 0 || hits.empty()) return;
  for (const XID& x : hits) {
    s->hitCount[x] += 1;
  }
  s->hitExclude.clear();
  for (const auto& kv : s->hitCount) {
    if (kv.second >= s->tmpl->same_target_max) {
      s->hitExclude.push_back(kv.first);
    }
  }
}

static void sendEnterWorld(const SubObj* s) {
  Out p;
  p.u16(57);  // subobject_enter_world
  p.i64(s->act.id.id);
  p.u32((uint32_t)s->tmpl->tid);
  p.vec(s->act.pos);
  p.f32(s->height);
  p.u8(s->act.dir);
  p.f32(s->speed);
  p.i64(s->owner.id > 0 ? s->owner.id : 0);
  p.i64(s->traceTarget.id > 0 ? s->traceTarget.id : 0);
  p.f32(s->moveDist);
  p.i32((int32_t)s->curDelayTicks);
  uint8_t mask = 0;
  if (s->circleAngleSpeed > 0.f) mask |= 2;
  if (s->hitBackTid != 0) mask |= 4;
  p.u8(mask);
  if (mask & 2) {
    p.vec(s->movePos);
    p.f32(s->circleAngleSpeed);
  }
  if (mask & 4) {
    p.u32((uint32_t)s->hitBackTid);
  }
  sendS2CPos(s->act.world, s->act.pos.x, s->act.pos.z, p);
}

static void sendDisappear(const SubObj* s) {
  Out p;
  p.u16(16);  // object_disappear
  p.i64(s->act.id.id);
  sendS2CPos(s->act.world, s->act.pos.x, s->act.pos.z, p);
}

static void destroySubObj(SubObj* s) {
  if (!s) return;
  int64_t id = s->act.id.id;
  auto it = g_subobjs.find(id);
  if (it == g_subobjs.end() || it->second != s) return;
  sendDisappear(s);
  g_subobjs.erase(it);
  if (s->tmpl->process_id[TRG_REMOTE] != 0) {
    if (ActiveImpl* owner = findID(s->owner.id)) {
      if (!owner->dead) {
        ObjectInterface ooi(owner);
        owner->skill.RemoteCtrlSubobjectDisappeared(ooi, s->tmpl->tid);
      }
    }
  }
  delete s;
}

static void triggerSubObj(SubObj* s, int trigType, const XID& target, const Vector3& pos, const AttackMSG* extMsg) {
  if (!s || !s->tmpl || trigType < 0 || trigType > 4) return;
  int pid = s->tmpl->process_id[trigType];
  if (pid == 0) return;
  if (s->tmpl->living_count > 0 && s->triggerCount >= s->tmpl->living_count) return;
  ObjectInterface oi(&s->act);
  if (extMsg) {
    AttackMSG msg = *extMsg;
    msg.subobj_pid = (uint16_t)pid;
    std::vector<XID> hits = s->act.skill.TriggerSubobj(oi, msg, target, pos, s->hitExclude);
    updateHitMap(s, hits);
  } else {
    s->atkMsg.subobj_pid = (uint16_t)pid;
    if (s->returning) s->atkMsg.attack_stage = 1;
    else if (s->moveType == 2) s->atkMsg.attack_stage = 2;
    else s->atkMsg.attack_stage = 0;
    std::vector<XID> hits = s->act.skill.TriggerSubobj(oi, s->atkMsg, target, pos, s->hitExclude);
    updateHitMap(s, hits);
  }
  s->triggerCount++;
}

static bool matchesLimit(const SubObj* s, int64_t ownerId, const SubobjTmpl* tmpl) {
  if (s->owner.id != ownerId) return false;
  if (tmpl->limit_group != 0) return s->tmpl->limit_group == tmpl->limit_group;
  return s->tmpl->tid == tmpl->tid;
}

static void spawnSubObj(ActiveImpl* owner, int tid, const Vector3& pos, const Vector3& dir, float,
                        const AttackMSG& atkMsg, int, int hitBackTid, const XID& target, float) {
  if (!owner) return;
  auto tit = g_tmpls.find(tid);
  if (tit == g_tmpls.end()) {
    LOGV("skillhost subobj: unknown template %d\n", tid);
    return;
  }
  const SubobjTmpl* tmpl = &tit->second;

  // Enforce limit_type 1 (reject when full) / 2 (replace oldest when full).
  if (tmpl->limit_type == 1 || tmpl->limit_type == 2) {
    int count = 0;
    SubObj* oldest = nullptr;
    for (auto& kv : g_subobjs) {
      SubObj* cur = kv.second;
      if (!matchesLimit(cur, owner->id.id, tmpl)) continue;
      count++;
      if (!oldest || cur->bornOrder < oldest->bornOrder) oldest = cur;
    }
    if (tmpl->limit_count <= 0 && tmpl->limit_type == 2 && tmpl->limit_group != 0) {
      return;
    }
    if (count >= tmpl->limit_count) {
      if (tmpl->limit_type == 1) return;
      if (oldest) destroySubObj(oldest);
    }
  }

  int world = owner->world;
  Vector3 spawnPos = pos;
  Vector3 validPos = pos;
  if (!world_get_valid_pos(world, validPos, true)) {
    validPos.y = world_terrain_height(world, pos);
  }
  float height = 0.f;
  if (pos.y > validPos.y) {
    height = pos.y - validPos.y;
    spawnPos.y = pos.y;
  } else {
    spawnPos.y = validPos.y;
  }

  uint32_t idx = g_nextIdx++;
  if (g_nextIdx >= 0xffffffu) g_nextIdx = 1;
  uint16_t seq = g_nextSeq++;
  if (g_nextSeq == 0) g_nextSeq = 1;
  int64_t sid = (3LL << 56) | ((int64_t)(world & 0xffff) << 40) | ((int64_t)(seq & 0xffff) << 24) | (int64_t)(idx & 0xffffffu);

  SubObj* s = new SubObj();
  s->tmpl = tmpl;
  s->bornOrder = g_nextOrder++;
  s->owner = owner->id;
  s->hitBackTid = hitBackTid;
  s->height = height;
  s->moveType = tmpl->move_type;
  s->traceTarget = target;
  s->ownerRetPos = owner->pos;

  s->act.id = XID(XID_SUBOBJECT, sid);
  s->act.subobj = true;
  s->act.world = world;
  s->act.pos = spawnPos;
  s->act.body = tmpl->collide_radius;
  s->act.subOwner = atkMsg.ainfo.attacker.id > 0 ? atkMsg.ainfo.attacker : owner->id;
  if (owner->subobj) {
    s->act.subOwnerPlayer = owner->subOwnerPlayer;
    s->act.subOwnerTeam = owner->subOwnerTeam;
  } else {
    s->act.subOwnerPlayer = (!owner->npc || owner->master != 0);
    s->act.subOwnerTeam = owner->npc ? 0 : owner->team;
  }

  s->atkMsg = atkMsg;
  s->atkMsg.ainfo.subobject = s->act.id;
  if (s->atkMsg.ainfo.attacker.id <= 0) s->atkMsg.ainfo.attacker = s->act.subOwner;

  // Direction & initial motion (SubObjectImpl::Init 0x777306)
  Vector3 dirVec = dir;
  if (tmpl->move_target_type == 0) {
    if (ActiveImpl* t = findAny(s->traceTarget)) {
      dirVec = Vector3{t->pos.x - spawnPos.x, 0.f, t->pos.z - spawnPos.z};
    }
  } else if (tmpl->move_target_type == 1) {
    s->traceTarget = s->owner;
    dirVec = Vector3{owner->pos.x - spawnPos.x, 0.f, owner->pos.z - spawnPos.z};
  }
  if (!normalizeXZ(dirVec)) {
    dirVec = owner->dirv;
    if (!normalizeXZ(dirVec)) dirVec = Vector3{1.f, 0.f, 0.f};
  }
  s->dirVec = dirVec;
  s->act.dirv = dirVec;
  s->act.dir = vecToDir(dirVec);

  s->speed = tmpl->init_speed;
  s->accPerTick = tmpl->acceleration * kTickRate;
  s->speedPerTick = s->speed * kTickRate;
  s->movePos = spawnPos;
  s->startPos = spawnPos;

  if (tmpl->move_perform_type == 1) {
    s->circleAngleSpeed = tmpl->circle_angular_speed;
    float radPerTick = (s->circleAngleSpeed / 180.f) * (float)M_PI * kTickRate;
    if (tmpl->circle_ccw) radPerTick = -radPerTick;
    s->circleSinStep = std::sin(radPerTick);
    s->circleCosStep = std::cos(radPerTick);
    s->circleRadius = tmpl->circle_init_radius;
    s->circleRadiusIncPerTick = tmpl->circle_radius_inc_speed * kTickRate;
    s->act.pos.x = s->movePos.x - dirVec.x * s->circleRadius;
    s->act.pos.z = s->movePos.z - dirVec.z * s->circleRadius;
    s->act.pos.y = world_terrain_height(world, s->act.pos) + s->height;
  }

  s->livingTicks = msToTicks((float)tmpl->living_time_ms);
  s->delayTicks = msToTicks(tmpl->back_delay);

  g_subobjs[sid] = s;
  sendEnterWorld(s);
  LOGV("skillhost subobj: spawn sid=%lld tid=%d owner=%lld pos=(%.1f,%.1f,%.1f) life=%lluticks\n",
       (long long)sid, tid, (long long)s->owner.id, s->act.pos.x, s->act.pos.y, s->act.pos.z,
       (unsigned long long)s->livingTicks);
}

static void onArriveDst(SubObj* s, int curMoveType) {
  if (!s->arrivedOnce) {
    XID tgt;
    determineTarget(s, TRG_ARRIVE_DST, tgt);
    triggerSubObj(s, TRG_ARRIVE_DST, tgt, Vector3{0, 0, 0}, nullptr);
    if (s->tmpl->disappear_node == 1) {
      s->dead = true;
      return;
    }
  }
  if (curMoveType == 1) {
    s->moveTicks = 0;
    s->speed = s->tmpl->init_speed;
    s->accPerTick = s->tmpl->acceleration * kTickRate;
    s->speedPerTick = s->speed * kTickRate;
    s->startPos = s->movePos;
    if (s->tmpl->behavier_when_stop == 1) {
      s->moveType = 2;
      s->returning = true;
      s->traceTarget = s->owner;
      if (ActiveImpl* o = findAny(s->owner)) {
        Vector3 d{o->pos.x - s->act.pos.x, 0.f, o->pos.z - s->act.pos.z};
        if (normalizeXZ(d)) {
          s->dirVec = d;
          if (s->tmpl->move_perform_type == 0) {
            s->act.dirv = d;
            s->act.dir = vecToDir(d);
          }
        }
      }
    } else if (s->tmpl->behavier_when_stop == 2) {
      if (ActiveImpl* t = findAny(s->traceTarget)) {
        Vector3 d{t->pos.x - s->act.pos.x, 0.f, t->pos.z - s->act.pos.z};
        if (normalizeXZ(d)) {
          s->dirVec = d;
          if (s->tmpl->move_perform_type == 0) {
            s->act.dirv = d;
            s->act.dir = vecToDir(d);
          }
        }
      }
    } else {
      s->stopped = true;
    }
  } else if (curMoveType == 2) {
    if (s->tmpl->behavier_when_stop == 1) {
      s->traceTarget = s->owner;
    } else if (s->tmpl->behavier_when_stop != 2) {
      s->stopped = true;
    }
    s->arrivedOnce = true;
  }
  if (s->delayTicks > 0) {
    s->waitingDelay = true;
    s->curDelayTicks = 0;
  }
}

static void onArriveRet(SubObj* s) {
  XID tgt;
  determineTarget(s, TRG_ARRIVE_RET, tgt);
  triggerSubObj(s, TRG_ARRIVE_RET, tgt, Vector3{0, 0, 0}, nullptr);
  if (s->tmpl->disappear_node == 2) {
    s->dead = true;
  } else {
    s->stopped = true;
  }
}

static void doMove(SubObj* s) {
  if (s->waitingDelay) {
    if (s->curDelayTicks >= s->delayTicks) {
      s->curDelayTicks = 0;
      s->waitingDelay = false;
    } else {
      s->curDelayTicks++;
      return;
    }
  }
  s->moveTicks++;
  Vector3 delta{s->dirVec.x * s->speedPerTick, 0.f, s->dirVec.z * s->speedPerTick};
  s->movePos.x += delta.x;
  s->movePos.z += delta.z;
  s->moveDist += s->speedPerTick;
  Vector3 nextPos = s->movePos;
  if (s->tmpl->move_perform_type == 1) {
    if (s->circleRadiusIncPerTick != 0.f) {
      s->circleRadius += s->circleRadiusIncPerTick;
      if (s->circleRadius < s->tmpl->circle_min_radius) s->circleRadius = s->tmpl->circle_min_radius;
      if (s->circleRadius > s->tmpl->circle_max_radius) s->circleRadius = s->tmpl->circle_max_radius;
    }
    Vector3 rel{s->act.pos.x - s->movePos.x, 0.f, s->act.pos.z - s->movePos.z};
    if (normalizeXZ(rel)) {
      ObjectInterface::RotateVector(rel, s->circleSinStep, s->circleCosStep);
      nextPos.x = s->movePos.x + rel.x * s->circleRadius;
      nextPos.z = s->movePos.z + rel.z * s->circleRadius;
    }
  }
  nextPos.y = world_terrain_height(s->act.world, nextPos) + s->height;
  s->act.pos = nextPos;
}

static void checkCollision(SubObj* s) {
  if (s->tmpl->process_id[TRG_COLLIDE] == 0) return;
  float rBase = s->tmpl->collide_radius;
  std::vector<ActiveImpl*> candidates;
  candidates.reserve(8);
  for (auto& kv : g_actors) {
    ActiveImpl* t = kv.second;
    if (!t || t->subobj || t->dead || t->world != s->act.world) continue;
    float r = rBase + t->body;
    if (horizDist2(s->act.pos, t->pos) > r * r) continue;
    if (!checkCanTrigger(s, t)) continue;
    candidates.push_back(t);
  }
  for (ActiveImpl* t : candidates) {
    if (s->dead) break;
    if (t->dead) continue;
    auto it = s->collideTick.find(t->id);
    if (it != s->collideTick.end() && s->ticks - it->second < (uint64_t)s->tmpl->collide_interval_ticks) {
      continue;
    }
    s->collideTick[t->id] = s->ticks;
    XID tgt = t->id;
    determineTarget(s, TRG_COLLIDE, tgt);
    triggerSubObj(s, TRG_COLLIDE, tgt, Vector3{0, 0, 0}, nullptr);
    if (s->tmpl->disappear_node == 3) {
      s->dead = true;
      break;
    }
    if (s->tmpl->living_count > 0 && s->triggerCount >= s->tmpl->living_count) break;
  }
}

static void checkTiming(SubObj* s) {
  if (s->tmpl->process_id[TRG_TIMER] == 0) return;
  if (s->ticks < s->tmpl->timer_init_delay_ticks) return;
  if (s->lastTimerTick != 0 && s->ticks - s->lastTimerTick < s->tmpl->timer_loop_interval_ticks) return;
  XID tgt;
  determineTarget(s, TRG_TIMER, tgt);
  triggerSubObj(s, TRG_TIMER, tgt, Vector3{0, 0, 0}, nullptr);
  s->lastTimerTick = s->ticks;
}

static void stepSubObj(SubObj* s) {
  const SubobjTmpl* tmpl = s->tmpl;
  if (s->ticks > s->livingTicks || s->moveDist > tmpl->living_distance) {
    destroySubObj(s);
    return;
  }
  if (s->ticks > 0 && s->ticks % 20 == 0 && tmpl->disappear_with_master) {
    ActiveImpl* owner = findID(s->owner.id);
    if (!owner || owner->world != s->act.world) {
      destroySubObj(s);
      return;
    }
  }

  if (!s->stopped) {
    if (s->accPerTick != 0.f) {
      s->speed += s->accPerTick;
      if (s->speed < tmpl->min_speed) s->speed = tmpl->min_speed;
      if (s->speed > tmpl->max_speed) s->speed = tmpl->max_speed;
      s->speedPerTick = s->speed * kTickRate;
    }
    if (s->moveType == 1) {
      if (!s->returning) {
        float limit = tmpl->stop_distance + tmpl->collide_radius;
        if (horizDist2(s->startPos, s->movePos) >= limit * limit) {
          onArriveDst(s, 1);
          if (s->dead) { destroySubObj(s); return; }
        }
      }
      doMove(s);
      if (s->returning && !s->waitingDelay) {
        float colR = tmpl->collide_radius;
        float dist2 = horizDist2(s->movePos, s->ownerRetPos);
        if (dist2 < colR * colR) {
          onArriveRet(s);
          if (s->dead) { destroySubObj(s); return; }
        }
      }
    } else if (s->moveType == 2) {
      ActiveImpl* t = findAny(s->traceTarget);
      if (!t || t->world != s->act.world) {
        destroySubObj(s);
        return;
      }
      float r = t->body + tmpl->collide_radius + (s->returning ? 0.f : 0.f);
      float d2 = horizDist2(s->act.pos, t->pos);
      if (d2 >= r * r) {
        Vector3 d{t->pos.x - s->act.pos.x, 0.f, t->pos.z - s->act.pos.z};
        if (normalizeXZ(d)) {
          s->dirVec = d;
          if (tmpl->move_perform_type == 0) {
            s->act.dirv = d;
            s->act.dir = vecToDir(d);
          }
        }
        doMove(s);
      } else {
        if (!s->returning) onArriveDst(s, 2);
        if (tmpl->behavier_when_stop == 1) onArriveRet(s);
        if (s->dead) { destroySubObj(s); return; }
        if (!s->stopped) doMove(s);
      }
    } else {
      doMove(s);
    }
  }

  s->ticks++;
  checkCollision(s);
  if (!s->dead) checkTiming(s);
  if (s->dead || (tmpl->living_count > 0 && s->triggerCount >= tmpl->living_count)) {
    destroySubObj(s);
  }
}

}  // namespace

// ------------------------------------------------------------------ public API

bool subobj_init() {
  void* dm = items_dataman();
  if (!dm) {
    LOGI("skillhost subobj: no itemdataman, SubObjects disabled\n");
    return false;
  }
  using first_id_fn = unsigned (*)(void*, int, int&);
  using next_id_fn = unsigned (*)(void*, int, int&);
  using get_ptr_fn = const void* (*)(void*, unsigned, int, int&);
  auto firstId = (first_id_fn)gsimage_sym("_ZN11itemdataman17get_first_data_idE8ID_SPACER9DATA_TYPE");
  auto nextId = (next_id_fn)gsimage_sym("_ZN11itemdataman16get_next_data_idE8ID_SPACER9DATA_TYPE");
  auto getPtr = (get_ptr_fn)gsimage_sym("_ZN11itemdataman12get_data_ptrEj8ID_SPACER9DATA_TYPE");
  if (!firstId || !nextId || !getPtr) {
    LOGI("skillhost subobj: itemdataman symbols missing\n");
    return false;
  }

  // Optional: populate libskill's SubobjectTemplateManager process map at +0x30
  // so UESKILL::SkillFactory::SetReplacePID() succeeds during SkillInterface::Init().
  std::map<int, int>* procMap = nullptr;
  using get_inst_fn = void* (*)();
  if (auto getInst = (get_inst_fn)dlsym(RTLD_DEFAULT, "_ZN24SubobjectTemplateManager11GetInstanceEv")) {
    void* mgr = getInst();
    if (mgr) procMap = (std::map<int, int>*)((char*)mgr + 0x30);
  }

  int dt = 0;
  unsigned id = firstId(dm, kIdSpaceConfig, dt);
  while (id != 0) {
    if (dt == kDataTypeSubObj) {
      const unsigned char* p = (const unsigned char*)getPtr(dm, id, kIdSpaceConfig, dt);
      if (p && dt == kDataTypeSubObj) {
        SubobjTmpl t;
        t.tid = rdI32(p, 0x00);
        t.move_target_type = rdI32(p, 0x08);
        t.move_type = rdI32(p, 0x0c);
        t.move_perform_type = rdI32(p, 0x10);
        if (t.move_perform_type != 1) {
          t.init_speed = std::clamp(rdF32(p, 0x14), 0.f, kMaxSpeed);
          t.acceleration = rdF32(p, 0x18);
          float minS = rdF32(p, 0x1c);
          t.min_speed = (minS < 0.f || minS > t.init_speed) ? 0.f : minS;
          float maxS = rdF32(p, 0x20);
          t.max_speed = (maxS < t.init_speed || maxS <= 0.f || maxS > kMaxSpeed) ? kMaxSpeed : maxS;
        } else {
          t.circle_angular_speed = std::clamp(rdF32(p, 0x30), 0.f, kMaxAngleSpeed);
          t.circle_init_radius = std::clamp(rdF32(p, 0x34), 0.f, kMaxRadius);
          t.circle_radius_inc_speed = rdF32(p, 0x38);
          float minR = rdF32(p, 0x40);
          t.circle_min_radius = (minR < 0.f || minR > t.circle_init_radius) ? 0.f : minR;
          float maxR = rdF32(p, 0x3c);
          t.circle_max_radius = (maxR < t.circle_init_radius || maxR <= 0.f || maxR > kMaxRadius) ? kMaxRadius : maxR;
        }
        t.stop_distance = std::max(0.f, rdF32(p, 0x24));
        t.behavier_when_stop = rdI32(p, 0x28);
        t.back_delay = rdF32(p, 0x2c);
        t.circle_ccw = rdI32(p, 0x44) != 0;

        t.target_type[TRG_COLLIDE] = rdI32(p, 0x48);
        t.process_id[TRG_COLLIDE] = rdI32(p, 0x4c);
        t.collide_radius = rdF32(p, 0x50);
        t.collide_trigger_type = rdI32(p, 0x54);
        t.collide_interval_ticks = (int)msToTicks((float)rdI32(p, 0x58));

        t.target_type[TRG_TIMER] = rdI32(p, 0x5c);
        t.process_id[TRG_TIMER] = rdI32(p, 0x60);
        t.timer_init_delay_ticks = msToTicks((float)rdI32(p, 0x64));
        t.timer_loop_interval_ticks = msToTicks((float)rdI32(p, 0x68));

        t.target_type[TRG_ARRIVE_DST] = rdI32(p, 0x6c);
        t.process_id[TRG_ARRIVE_DST] = rdI32(p, 0x70);
        t.target_type[TRG_ARRIVE_RET] = rdI32(p, 0x74);
        t.process_id[TRG_ARRIVE_RET] = rdI32(p, 0x78);

        t.target_type[TRG_REMOTE] = rdI32(p, 0x7c);
        t.remote_skill_id = rdI32(p, 0x80);
        t.process_id[TRG_REMOTE] = rdI32(p, 0x84);

        t.same_target_max = (uint64_t)std::max(0, rdI32(p, 0x88));
        t.imitate_type = rdI32(p, 0xac);
        int lifeMs = rdI32(p, 0xd4);
        t.living_time_ms = (lifeMs <= 0 || lifeMs > MAX_SUBOBJECT_LIVING_MSTIME)
                               ? (uint64_t)MAX_SUBOBJECT_LIVING_MSTIME
                               : (uint64_t)lifeMs;
        float lifeDist = rdF32(p, 0xd8);
        t.living_distance = (lifeDist <= 0.f || lifeDist > kDefMaxDistance) ? kDefMaxDistance : lifeDist;
        int lifeCnt = rdI32(p, 0xdc);
        t.living_count = lifeCnt > 0 ? std::min<uint64_t>((uint64_t)lifeCnt, kMaxJudgeTimes) : 0;
        t.disappear_node = rdI32(p, 0xe0);
        t.disappear_with_master = rdI32(p, 0xe4) != 0;
        t.limit_type = rdI32(p, 0xe8);
        t.limit_group = rdI32(p, 0xec);
        t.limit_count = rdI32(p, 0xf0);

        g_tmpls[t.tid] = t;
        if (procMap && t.process_id[TRG_REMOTE] != 0 && procMap->find(t.remote_skill_id) == procMap->end()) {
          (*procMap)[t.remote_skill_id] = t.process_id[TRG_REMOTE];
        }
      }
    }
    id = nextId(dm, kIdSpaceConfig, dt);
  }
  LOGI("skillhost subobj: loaded %zu templates\n", g_tmpls.size());
  return true;
}

void subobj_tick() {
  for (auto it = g_pendingSubobjs.begin(); it != g_pendingSubobjs.end();) {
    if (it->dueMs <= g_now) {
      PendingSubObj p = *it;
      it = g_pendingSubobjs.erase(it);
      if (ActiveImpl* owner = findID(p.ownerId)) {
        if (!owner->dead) {
          spawnSubObj(owner, p.tid, p.pos, p.dir, p.speed, p.atkMsg, p.flag, p.hitBackTid, p.target, p.scale);
        }
      }
    } else {
      ++it;
    }
  }
  if (g_subobjs.empty()) return;
  std::vector<int64_t> ids;
  ids.reserve(g_subobjs.size());
  for (auto& kv : g_subobjs) ids.push_back(kv.first);
  for (int64_t id : ids) {
    auto it = g_subobjs.find(id);
    if (it == g_subobjs.end()) continue;
    stepSubObj(it->second);
  }
}

ActiveImpl* subobj_find(int64_t id) {
  auto it = g_subobjs.find(id);
  return it == g_subobjs.end() ? nullptr : &it->second->act;
}

void subobj_on_owner_remove(int64_t ownerId) {
  for (auto it = g_pendingSubobjs.begin(); it != g_pendingSubobjs.end();) {
    if (it->ownerId == ownerId) it = g_pendingSubobjs.erase(it);
    else ++it;
  }
  std::vector<int64_t> ids;
  for (auto& kv : g_subobjs) {
    if (kv.second->owner.id == ownerId && kv.second->tmpl->disappear_with_master) {
      ids.push_back(kv.first);
    }
  }
  for (int64_t id : ids) {
    auto it = g_subobjs.find(id);
    if (it != g_subobjs.end()) destroySubObj(it->second);
  }
}

void subobj_clear() {
  for (auto& kv : g_subobjs) delete kv.second;
  g_subobjs.clear();
  g_pendingSubobjs.clear();
}

// ------------------------------------------------------------------ ObjectInterface

bool ObjectInterface::CreateSubObject(int tid, const Vector3& pos, const Vector3& dir, float speed,
                                      const AttackMSG& atkMsg, int flag, int delayMs, int hitBackTid,
                                      const XID& target, float scale) {
  ActiveImpl* self = _imp;
  if (!self || self->quiet) return false;
  if (delayMs > 0) {
    int ticks = (int)(delayMs * kTickRate + 0.5f);
    if (ticks > 0 && ticks <= kMaxDelayTicks) {
      PendingSubObj p;
      p.dueMs = g_now + (uint64_t)delayMs;
      p.ownerId = self->subobj ? self->subOwner.id : self->id.id;
      p.tid = tid;
      p.pos = pos;
      p.dir = dir;
      p.speed = speed;
      p.atkMsg = atkMsg;
      p.flag = flag;
      p.hitBackTid = hitBackTid;
      p.target = target;
      p.scale = scale;
      g_pendingSubobjs.push_back(p);
      return true;
    }
  }
  ActiveImpl* owner = self->subobj ? findID(self->subOwner.id) : self;
  if (!owner) return false;
  spawnSubObj(owner, tid, pos, dir, speed, atkMsg, flag, hitBackTid, target, scale);
  return true;
}

void ObjectInterface::SendTriggerSubobject(long subobjId, unsigned short performId, unsigned short performTimeMs,
                                           const Vector3& pos, long targetId) {
  Out p;
  p.u16(49);  // subobject_take_effect
  p.i64((int64_t)subobjId).u16(performId).u16(performTimeMs).vec(pos).i64((int64_t)targetId);
  if (ActiveImpl* s = subobj_find((int64_t)subobjId)) {
    sendS2CPos(s->world, s->pos.x, s->pos.z, p);
  } else if (_imp) {
    sendS2CPos(_imp->world, _imp->pos.x, _imp->pos.z, p);
  }
}

void ObjectInterface::TriggerRemoteCtrlSubObject(const AttackMSG& atkMsg, const XID& target, const Vector3& pos) {
  ActiveImpl* self = _imp;
  if (!self || self->quiet) return;
  std::vector<int64_t> ids;
  for (auto& kv : g_subobjs) {
    if (kv.second->owner.id == self->id.id && kv.second->tmpl->process_id[TRG_REMOTE] != 0) {
      ids.push_back(kv.first);
    }
  }
  for (int64_t id : ids) {
    auto it = g_subobjs.find(id);
    if (it == g_subobjs.end()) continue;
    SubObj* s = it->second;
    AttackMSG msg = atkMsg;
    msg.ainfo.subobject = s->act.id;
    triggerSubObj(s, TRG_REMOTE, target, pos, &msg);
    if (s->tmpl->disappear_node == 4) destroySubObj(s);
  }
}
