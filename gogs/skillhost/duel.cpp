// Duels, written from the gs machine code (PlayerDuel, DuelBuff; 2026-12-23).
// A request lives 30 s, the reply is confirmed for 3 s, both prepare for 3 s,
// then they may hit each other wherever they are until one would die (it stays
// with 1 HP), the time is over, or they are more than 100 m apart. The PK
// rules do not see hits of the opponent.
#include "buffs.h"
#include "duel.h"
#include "pvp.h"
#include "reward.h"
#include "world_terrain.h"

namespace {

enum { NONE = 0, PREPARE = 1, FIGHT = 2 };
enum { ASK_REQUEST = 0, ASK_REPLY = 1 };  // op 0x21
enum { INFO_REQUEST = 0, INFO_ACCEPT = 1, INFO_REJECT = 2, INFO_TIMEOUT = 3 };  // duel_broadcast_info
enum { P_RECV = 191, P_REJECT, P_PREPARE, P_CANCEL, P_START, P_ELSE_START, P_RESULT, P_INFO, P_STOP };
const int kRequestSecs = 30, kConfirmSecs = 3, kPrepareSecs = 3, kGraceSecs = 3;
const float kFar2 = 10000.f;
int g_minLevel = 10, g_maxSecs = 300;

void one(ActiveImpl* a, int cmd, int64_t id) {
  Out p;
  p.u16(cmd).i64(id);
  sendS2C(S2C_SELF, a->id, p);
}
void error(ActiveImpl* a, int code) {
  Out p;
  p.u16(20).i32(code).u8(0);
  sendS2C(S2C_SELF, a->id, p);
}
void three(ActiveImpl* a, int cmd, int64_t x, int64_t y, int v) {
  Out p;
  p.u16(cmd).i64(x).i64(y).u8(v);
  sendS2C(S2C_AROUND, a->id, p);
}

ActiveImpl* player(int64_t id) {
  ActiveImpl* a = findID(id);
  return a && !a->npc && !a->subobj ? a : nullptr;
}
bool fighting(ActiveImpl* a) { return a->combatUntil > host_now(); }
bool unique(ActiveImpl* a) { return rw_unique_world(world_map_tid(a->world)); }

// PlayerDuel::ClearDuelMode; a started duel leaves 3 s in which the two cannot
// hurt each other any more (DuelBuff::OnModify)
void clear(ActiveImpl* a) {
  if (a->duel.mode == FIGHT) a->duel.grace = kGraceSecs;
  else a->duel.target = 0;
  a->duel.mode = NONE;
}

// MsgDuelStop: result 1: the other one lost
void stopped(ActiveImpl* a, int64_t from, bool won) {
  if (a->duel.mode == NONE || a->duel.target != from) return;
  three(a, P_RESULT, won ? a->id.id : from, won ? from : a->id.id, won);
  clear(a);
}

void start(ActiveImpl* a) {  // SetDuelStartMode, DuelBuff::OnAttach
  a->duel.mode = FIGHT;
  a->duel.secs = g_maxSecs;
  a->duel.grace = 0;
  pvp_no_protect(a);
  one(a, P_START, a->duel.target);
  Out p;
  p.u16(P_ELSE_START).i64(a->id.id);
  sendS2C(S2C_OTHERS, a->id, p);
}

void prepare(ActiveImpl* a, int64_t other) {
  a->duel.ask = 0;
  a->duel.target = other;
  a->duel.mode = PREPARE;
  a->duel.secs = kPrepareSecs;
  a->duel.grace = 0;
  Out p;
  p.u16(P_PREPARE).i64(other).i32(kPrepareSecs);
  sendS2C(S2C_SELF, a->id, p);
}

bool busy(ActiveImpl* a) { return a->duel.mode != NONE || a->duel.grace > 0; }

// MsgDuelReply: what the player that asked gets; 0: accepted
void replied(ActiveImpl* a, ActiveImpl* who, int reply) {
  bool asked = a->duel.ask == 1 && a->duel.other == who->id.id;
  if (reply) {
    if (!asked) return;
    a->duel.ask = 0;
    one(a, P_REJECT, who->id.id);
    three(a, P_INFO, who->id.id, a->id.id, INFO_REJECT);
    return;
  }
  if (!asked || busy(a) || fighting(a) || a->dead || a->world != who->world) {
    who->duel.ask = 0;
    error(who, 0x91);
    return;
  }
  prepare(a, who->id.id);
  prepare(who, a->id.id);
  three(a, P_INFO, who->id.id, a->id.id, INFO_ACCEPT);
}

}  // namespace

void duel_ask(ActiveImpl* a, int64_t target, int what, int param, int minLevel, int maxSecs) {
  if (minLevel > 0) g_minLevel = minLevel;
  if (maxSecs > 0) g_maxSecs = maxSecs;
  ActiveImpl* t = target == a->id.id ? nullptr : player(target);
  if (what == ASK_REQUEST) {
    if (fighting(a)) return error(a, 0x8a);
    if (!unique(a)) return error(a, 0x8c);
    if (a->duel.ask == 1) return error(a, 0x8e);
    if (a->duel.ask == 2 || busy(a) || a->dead) return error(a, 0x8f);
    if (a->level() < g_minLevel) return error(a, 0x90);
    if (!t || t->world != a->world) return error(a, 1);
    a->duel.ask = 1;
    a->duel.other = target;
    a->duel.askSecs = kRequestSecs;
    three(a, P_INFO, a->id.id, target, INFO_REQUEST);
    if (t->duel.ask == 2 || busy(t) || fighting(t) || t->dead) replied(a, t, 4);
    else one(t, P_RECV, a->id.id);
  } else if (what == ASK_REPLY) {
    if (fighting(a)) return error(a, 0x8b);
    if (!unique(a)) return error(a, 0x8d);
    if (!t) return error(a, 1);
    if (busy(a)) return error(a, 0x8f);
    if (a->duel.ask == 2 || param || a->level() < g_minLevel || a->dead) return replied(t, a, 2);
    a->duel.ask = 2;
    a->duel.other = target;
    a->duel.askSecs = kConfirmSecs;
    replied(t, a, 0);
  }
}

void duel_heartbeat(ActiveImpl* a) {
  ActiveImpl::Duel& d = a->duel;
  if (d.grace > 0 && --d.grace == 0) {  // DuelBuff::OnDetach
    d.target = 0;
    Out p;
    p.u16(P_STOP).i64(a->id.id);
    sendS2C(S2C_AROUND, a->id, p);
    buffs_clear_spec(a, 0x10000);
  }
  if (d.mode != NONE) {
    ActiveImpl* t = player(d.target);
    bool gone = !t || t->dead || t->world != a->world || t->duel.target != a->id.id || t->duel.mode == NONE;
    if (d.mode == PREPARE) {
      if (gone || a->dead) {
        int64_t other = d.target;
        clear(a);
        one(a, P_CANCEL, other);
      } else if (--d.secs <= 0) {
        start(a);
        start(t);
      }
    } else {
      float dx = t ? t->pos.x - a->pos.x : 0, dy = t ? t->pos.y - a->pos.y : 0, dz = t ? t->pos.z - a->pos.z : 0;
      if (--d.secs <= 0 || gone || dx * dx + dy * dy + dz * dz > kFar2) {
        int64_t other = d.target;
        if (t) stopped(t, a->id.id, false);
        stopped(a, other, false);
      }
    }
  }
  if (d.ask && --d.askSecs <= 0) {
    if (d.ask == 1) {
      one(a, P_REJECT, d.other);
      three(a, P_INFO, d.other, a->id.id, INFO_TIMEOUT);
    } else {
      error(a, 0x91);
    }
    d.ask = 0;
  }
}

bool duel_pair(ActiveImpl* att, ActiveImpl* t) {
  return att != t && t->duel.target == att->id.id && (t->duel.mode == FIGHT || t->duel.grace > 0);
}

bool duel_over(ActiveImpl* t) { return t->duel.grace > 0; }

bool duel_death(ActiveImpl* t, ActiveImpl* killer) {  // PlayerDuel::OnDeath
  bool lost = killer && duel_pair(killer, t);
  if (lost) {
    t->hp() = 1;
    buffs_clear_spec(t, 0x10000);
  }
  if (t->duel.mode == FIGHT) {
    int64_t other = t->duel.target;
    three(t, P_RESULT, other, t->id.id, lost);
    clear(t);
    if (ActiveImpl* o = player(other)) stopped(o, t->id.id, lost);
  }
  return lost;
}
