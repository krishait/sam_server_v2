// Rage, invulnerability, guard bar and QTE (2026-12-27), as the C++ gs does them.
//
// Rage (PlayerImpl::IncRage, DecRage, RageHeartbeat): from level 60 on. A hit
// of the player gives 10 x the rage rate of the skill, a hit he takes 5 x, both
// at most once in 100 ms. A full bar in a fight starts the rage state: libskill
// raises his damage by it (AttackMSG rage_state, rage_master), heals do nothing,
// he cannot hide. It costs dec_rage a second and ends at 0; outside of a fight
// the bar runs out as fast. While he is invulnerable the state waits.
//
// Guard bar (MP_TYPE 1 of a monster with a boss_type, MONSTER_CONFIG bp): the
// damage takes it away too. The player whose hit empties it stuns the boss for
// 15 s (buff 73, BossBreakBuff) and gets the series: he is invulnerable, may
// cast the QTE skills of his profession only, and the series ends with the last
// of them, with the 15 s or with the boss. Once per fight.
#include "fury.h"
#include "buffs.h"
#include <algorithm>
#include <cstdint>

extern unsigned char PT[] __asm__("_ZN14PlayerTemplate9_instanceE");

static const int kRageLevel = 60, kRageHit = 10, kRageTaken = 5, kRagePause = 100;
static const int kBreakSecs = 15, kBreakBuff = 73;
static const float kQteReach = 99;
static const int kSealOver = 8;            // active_seal + 8
static const int kNoStun = 0x20000000;     // BuffMan::ClearSpecBuff when the series starts
static const int kQteSkills = 3728 + 2240, kQteLast = 3728 + 2252, kProf = 3788;  // prof_data in PlayerTemplate

static int g_maxRage = 0, g_decRage = 0;

void rage_config(int max, int perSec) {
  g_maxRage = std::max(0, max);
  g_decRage = std::max(0, perSec);
  for (auto& kv : g_actors)
    if (!kv.second->npc) kv.second->maxRage() = g_maxRage;
}

// ------------------------------------------------------------------ invulnerable
bool invulnerable(const ActiveImpl* a) { return a->seal[kSealOver] > 0; }

static void setInvulnerable(ActiveImpl* a, bool on) {  // active_seal::SetOverWhelming
  signed char& c = a->seal[kSealOver];
  c = (signed char)std::max(0, c + (on ? 1 : -1));
}

// secs: how long the buff still lasts. 0xA6 {i64 id, i32 seconds, 0: no more}
// for the scripts of the monsters (GetInvincibleBuffInfo).
void ObjectInterface::SetOverWhelmingMode(bool on, int secs) {
  ActiveImpl* a = _imp;
  if (!actor_ours(a)) return;
  setInvulnerable(a, on);
  if (a->quiet) return;
  Out o;
  o.i64(a->id.id).i32(on ? std::max(1, secs) : 0);
  sendFrame(0xA6, o);
}

// ------------------------------------------------------------------ rage
bool ObjectInterface::GetRageState() const { return actor_ours(_imp) && !_imp->npc && _imp->rageState(); }

static void incRage(ActiveImpl* a, int n, bool byHit) {
  if (a->level() < kRageLevel || a->rage() >= a->maxRage()) return;
  uint64_t& free = byHit ? a->fury.hitAt : a->fury.takenAt;  // cooldowns 0x17 and 0x18
  if (free > host_now()) return;
  free = host_now() + kRagePause;
  if (a->rageState()) return;
  a->rage() = std::min(a->rage() + n, a->maxRage());
}
static void decRage(ActiveImpl* a, int n) { a->rage() = std::max(0, std::min(a->rage(), a->maxRage()) - n); }

static void rageHeartbeat(ActiveImpl* a) {
  ActiveImpl::Fury& f = a->fury;
  if (a->level() < kRageLevel) return;
  if (a->combatUntil > host_now()) {
    if (invulnerable(a)) {
      if (a->rageState()) {
        a->rageState() = 0;
        f.rageWaits = true;
      }
      return;
    }
    if (a->rageState()) {
      decRage(a, g_decRage);
      if (a->rage() <= 0) a->rageState() = 0;
    } else if (f.rageWaits || (a->maxRage() > 0 && a->rage() >= a->maxRage())) {
      f.rageWaits = false;
      a->rageState() = 1;
    }
  } else if (a->rage() > 0) {
    if (f.calm) decRage(a, g_decRage);  // the first second out of the fight is free
    f.calm = true;
    if (a->rage() <= 0) a->rageState() = 0;
    return;
  }
  f.calm = false;
}

// ------------------------------------------------------------------ the series
bool qte_in(const ActiveImpl* a) { return a->fury.qteBoss != 0; }
bool ObjectInterface::InQteState() { return actor_ours(_imp) && !_imp->npc && qte_in(_imp); }

static uint16_t profSkill(ActiveImpl* a, int off) { return *(uint16_t*)(PT + off + a->prof() * kProf); }

// PlayerDispatcher::player_qte_notify {i64 boss, u8 0: starts}
static void qteNotify(ActiveImpl* a, int64_t boss, bool on) {
  if (a->quiet) return;
  Out p;
  p.u16(204).i64(boss).u8(on ? 0 : 1);
  sendS2C(S2C_SELF, a->id, p);
}

static void qteStart(ActiveImpl* a, ActiveImpl* boss) {  // PlayerImpl::MessageHandler 0x83
  if (qte_in(a)) return;
  a->fury.qteBoss = boss->id.id;
  stopCast(a);
  a->queued.clear();
  setInvulnerable(a, true);
  a->skill.ModifyImmuneMask(0x7fffffff, true);
  buffs_clear_spec(a, kNoStun);
  qteNotify(a, boss->id.id, true);
}

static void qteEnd(ActiveImpl* a) {  // 0x84
  if (!qte_in(a)) return;
  qteNotify(a, a->fury.qteBoss, false);
  a->fury.qteBoss = 0;
  setInvulnerable(a, false);
  a->skill.ModifyImmuneMask(0x7fffffff, false);
}

bool qte_may_cast(ActiveImpl* a, unsigned skill, int64_t target) {
  if (!qte_in(a)) return true;
  if (target != a->fury.qteBoss) return false;
  for (int i = 0; i < 6; i++)
    if (skill && profSkill(a, kQteSkills + i * 2) == skill) return true;
  return false;
}

void qte_skill_end(ActiveImpl* a, unsigned skill) {
  if (!a->npc && qte_in(a) && profSkill(a, kQteLast) == skill) qteEnd(a);
}

// ------------------------------------------------------------------ the guard bar
// NPCDispatcher::boss_break_notify {i64 boss, u8 0: broken, u8 seconds, i32 0}
static void breakNotify(ActiveImpl* boss, bool on) {
  if (boss->quiet) return;
  Out p;
  p.u16(203).i64(boss->id.id).u8(on ? 0 : 1).u8(on ? kBreakSecs : 0).i32(0);
  sendS2C(S2C_AROUND, boss->id, p);
}

static void breakEnd(ActiveImpl* boss) {  // BossBreakBuff::OnDetach
  if (!boss->fury.brokenUntil) return;
  boss->fury.brokenUntil = 0;
  breakNotify(boss, false);
  ActiveImpl* a = findID(boss->fury.breaker);
  if (a && a->fury.qteBoss == boss->id.id) qteEnd(a);
  boss->fury.breaker = 0;
}

static void breakStart(ActiveImpl* boss, ActiveImpl* a) {  // NPCImpl::TriggerQte
  float dx = a->pos.x - boss->pos.x, dy = a->pos.y - boss->pos.y, dz = a->pos.z - boss->pos.z;
  if (a->world != boss->world || dx * dx + dy * dy + dz * dz > kQteReach * kQteReach) return;
  if (a->dead || a->prof() < 1 || a->prof() > 6) return;
  ObjectInterface oi(boss);
  boss->skill.AddSkillBuff(oi, kBreakBuff, false, 0);
  boss->fury.wasBroken = true;
  boss->fury.brokenUntil = host_now() + kBreakSecs * 1000;
  boss->fury.breaker = a->id.id;
  breakNotify(boss, true);
  a->fury.qteNext = boss->id.id;  // gs sends a message: his skill is still at work here
}

static void guardHit(ActiveImpl* boss, const XID& att, float addon, int dmg) {
  ActiveImpl::Fury& f = boss->fury;
  if (!f.boss || boss->maxBP() <= 0 || f.brokenUntil || dmg >= boss->hp()) return;
  int n = (int)((1 + addon) * (float)dmg);
  if (n > 0) boss->bp() = std::max(0, std::min(boss->bp(), boss->maxBP()) - n);
  ActiveImpl* a = find(att);
  if (boss->bp() == 0 && !f.wasBroken && a && !a->npc && !a->subobj) breakStart(boss, a);
}

// ------------------------------------------------------------------ for host.cpp
void fury_attacked(ActiveImpl* t, const XID& att, const AttackMSG& m, int dmg) {
  if (dmg <= 0) return;
  if (!t->npc) incRage(t, (int)(kRageTaken * m.skill_rage_rate), false);
  else guardHit(t, att, m.ainfo.break_addon_ratio, dmg);
  ActiveImpl* a = find(att);
  int n = (int)(kRageHit * m.skill_rage_rate);
  if (a && a != t && !a->npc && !a->subobj && n > 0) incRage(a, n, true);
}

void fury_hurt(ActiveImpl* t, const XID& att, const attacker_info_t& ai, int dmg) {
  if (t->npc && dmg > 0) guardHit(t, att, ai.break_addon_ratio, dmg);
}

void fury_add(ActiveImpl* a) {
  if (a->npc) {
    a->bp() = a->maxBP();
  } else {
    a->rage() = 0;
    a->maxRage() = g_maxRage;
    a->rageState() = 0;
  }
}

void fury_heartbeat(ActiveImpl* a) {
  if (!a->npc) {
    rageHeartbeat(a);
    if (qte_in(a)) {
      ActiveImpl* boss = findID(a->fury.qteBoss);
      if (!boss || boss->world != a->world || !boss->fury.brokenUntil) qteEnd(a);
    }
    return;
  }
  if (a->fury.brokenUntil && a->fury.brokenUntil <= host_now()) breakEnd(a);
  if (a->fury.boss && !a->fury.wasBroken)  // active_prop::GenBP
    a->bp() = std::min(a->bp() + (a->combatUntil > host_now() ? a->cur()[9] : a->cur()[8]), a->maxBP());
}

// 0xA5 {i64 id, i32 rage or guard, i32 its maximum, u8 rage state, u8 1: show it}
void fury_flush(ActiveImpl* a, bool show) {
  if (show && a->fury.qteNext) {  // no skill is running now
    ActiveImpl* boss = findID(a->fury.qteNext);
    a->fury.qteNext = 0;
    if (boss && boss->fury.brokenUntil && !a->dead) qteStart(a, boss);
  }
  if (a->quiet || a->subobj) return;
  int v = a->npc ? a->bp() : a->rage(), max = a->npc ? a->maxBP() : a->maxRage();
  int state = a->npc ? 0 : a->rageState();
  ActiveImpl::Fury& f = a->fury;
  if (v == f.sent && max == f.sentMax && state == f.sentState) return;
  f.sent = v, f.sentMax = max, f.sentState = state;
  Out o;
  o.i64(a->id.id).i32(v).i32(max).u8((uint8_t)state).u8(show ? 1 : 0);
  sendFrame(0xA5, o);
}

void fury_home(ActiveImpl* a) {
  if (!a->npc) return;
  breakEnd(a);
  a->fury.wasBroken = false;
  a->bp() = a->maxBP();
}

void fury_gone(ActiveImpl* a) {
  if (a->npc) breakEnd(a);
  else qteEnd(a);
}
