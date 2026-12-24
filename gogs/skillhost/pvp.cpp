// Fights between players, written from the gs machine code (2026-12-23).
//
// gogs keeps the PK value and the chosen mode (growthhost: PlayerPK of gs) and
// sends them with op 0x20. Who may hit whom, the "invader" mark, the
// protection after death and the peace zones live here, where the hits are.
//
// The war of the guilds (2026-12-24): a player with the state of a fighter
// (skill buff 360) and one of another guild may fight wherever they are and
// whatever mode they chose. In a war zone that is on, this makes no invader, no
// PK value and no protection after death. The zones and the score are in gogs
// (leaguewar.go).
#include "pvp.h"
#include "duel.h"
#include "reward.h"
#include "side.h"
#include "tasks.h"
#include "world_terrain.h"

namespace {

enum { FORCE_ALL = 1, FORCE_BAD = 2, FORCE_LEAGUE = 8 };  // C2S player_set_force_attack
const int kInvaderSecs = 60, kCombatSecs = 60, kDeathProtect = 1800, kLoginProtect = 30;
const int kMinLevel = 30;            // PlayerPK::EnablePVPFlag
const unsigned short kIcon = 0x57;   // protection icon
enum { ST_COMBAT = 0x10, ST_INVADER = 0x40 };
enum { BF_HELPFUL = 1 << 1, BF_FRIEND_HELPFUL = 1 << 2, BF_INVADER = 1 << 3 };  // AttackMSG::bitflag
enum { PK_STATE = 1, PK_KILL = 2 };  // frame 0x9D
enum { WAR_SCORE = 1, WAR_KILL = 2 };  // frame 0xA1

// PlayerPK::GetLevel over PlayerPK::PointToValue
int levelOf(int value) {
  static const int table[] = {0, 1, 4, 10, 15, 20, 99999};
  int l = 0;
  while (l < 6 && table[l] < value) l++;
  return l;
}

bool enabled(ActiveImpl* a) { return a->level() >= kMinLevel; }
bool clean(ActiveImpl* a) { return levelOf(a->pk.value) <= 0 && a->pk.invader == 0; }

WorldPK worldOf(ActiveImpl* a) { return rw_world_pk(world_map_tid(a->world)); }

// WorldRegion::IsPkForbidden / IsPkNoPunish / IsPkPunish
bool forbidden(ActiveImpl* a) {
  return (task_pk_regions(world_map_tid(a->world), a->pos.x, a->pos.z) & PKR_SANCTUARY) || worldOf(a).pk == 1;
}
bool noPunish(ActiveImpl* a) {
  return (task_pk_regions(world_map_tid(a->world), a->pos.x, a->pos.z) & PKR_FREE) || worldOf(a).pk == 2;
}
bool punish(ActiveImpl* a) {
  return (task_pk_regions(world_map_tid(a->world), a->pos.x, a->pos.z) & PKR_PUNISH) || worldOf(a).pk == 0;
}

bool warPair(ActiveImpl* a, ActiveImpl* b) { return a != b && a->war.fight && b->war.fight; }  // IsBothInLeagueFreeWar
bool warZone(ActiveImpl* a) { return task_war_zone(world_map_tid(a->world), a->pos.x, a->pos.z); }  // World::IsLeagueWarZone

void warFrame(int64_t role, int what, int64_t arg, int v) {
  Out o;
  o.i64(role).u8(what).i64(arg).i32(v);
  sendFrame(0xA1, o);
}

void sendState(ActiveImpl* a) {
  Out o;
  o.i64(a->id.id).u8(PK_STATE).i64((a->pk.combat > 0 ? ST_COMBAT : 0) | (a->pk.invader > 0 ? ST_INVADER : 0)).i32(a->pk.invader);
  sendFrame(0x9D, o);
}

void invaderPacket(ActiveImpl* a, bool on) {
  Out p;
  p.u16(237).i64(a->id.id).u8(on);  // player_invader_state
  sendS2C(S2C_AROUND, a->id, p);
}

// messages 0x3b: only a player without PK level becomes an invader
void setInvader(ActiveImpl* a) {
  if (levelOf(a->pk.value) > 0) return;
  bool was = a->pk.invader > 0;
  a->pk.invader = kInvaderSecs;
  if (!was) invaderPacket(a, true);
  sendState(a);
}

void setCombat(ActiveImpl* a) {  // PlayerImpl::SetPVPCombatState
  bool was = a->pk.combat > 0;
  a->pk.combat = kCombatSecs;
  if (!was) sendState(a);
}

void icon(ActiveImpl* a, int secs) {
  if (!enabled(a)) return;
  ObjectInterface oi(a);
  oi.RemoveBuff(kIcon, 1, 0);
  if (secs > 0) oi.AddBuff(kIcon, 1, 0, secs);
}

}  // namespace

void pvp_no_protect(ActiveImpl* a) {  // PlayerPK::SetNoProtect
  if (a->pk.loginProtect <= 0 && a->pk.deathProtect <= 0) return;
  a->pk.loginProtect = a->pk.deathProtect = 0;
  icon(a, 0);
}

char pvp_force(ActiveImpl* a) {
  if (a->npc || a->subobj) return 0;
  return a->pk.sanctuary ? 2 : a->pk.force;
}

void pvp_fill(ActiveImpl* a, AttackMSG& m) {
  if (a->npc || a->subobj) return;
  WorldPK w = worldOf(a);
  m.force_attack = a->pk.force;
  if (!enabled(a)) m.force_attack = 0;
  if (enabled(a) || side_on(a)) m.attacker_mode |= 1;  // IsScenePVPEnable
  if (w.force) m.force_attack = w.force;
  if (noPunish(a)) m.attacker_mode |= 0x20;
  if (w.arena) m.attacker_mode |= 2;
  if (forbidden(a)) {  // SanctuaryBuff
    m.attacker_mode = (m.attacker_mode & ~1) | 0x10;
    m.force_attack = 0;
  }
}

bool pvp_enemy(ActiveImpl* att, ActiveImpl* t) {
  if (att == t || att->world != t->world) return false;
  if (side_on(att) || side_on(t)) return side_enemy(att, t);
  if (duel_pair(att, t)) return true;
  if (warPair(att, t) && att->pk.league != t->pk.league && !forbidden(att) && !forbidden(t)) return true;
  if (att->team && att->team == t->team) return false;
  if (!enabled(att) || !enabled(t) || forbidden(att) || forbidden(t)) return false;
  WorldPK w = worldOf(att);
  int force = w.force ? w.force : att->pk.force;
  if (att->pk.league && att->pk.league == t->pk.league && !(force & FORCE_LEAGUE)) return false;
  return clean(t) ? (force & FORCE_ALL) != 0 : (force & FORCE_BAD) != 0;
}

bool pvp_recv(ActiveImpl* att, ActiveImpl* t, AttackMSG& m) {
  const bool curse = !(m.bitflag & BF_HELPFUL);
  if (!att || att == t) return true;
  if (side_on(t)) {  // BattlePlayerImpl::AttackerEnterPVPIgnoreInvader
    m.bitflag &= ~BF_INVADER;
    return true;
  }
  if (duel_pair(att, t)) {  // DuelBuff::TranslateRecvAttack
    m.attacker_mode |= 8;
    m.bitflag &= ~BF_INVADER;
    return curse && !duel_over(t);
  }
  if (curse && !noPunish(t) && (t->pk.loginProtect > 0 || t->pk.deathProtect > 0)) {
    Out p;
    p.u16(20).i32(0x9c).u8(0);  // error_message: the target is protected
    sendS2C(S2C_SELF, att->id, p);
    return false;
  }
  if (curse) {
    if (warPair(att, t) && warZone(t)) m.bitflag &= ~BF_INVADER;
    else m.bitflag |= BF_INVADER;
    pvp_no_protect(att);
    setCombat(att);
  } else {
    m.bitflag &= ~BF_INVADER;
    if (!clean(t)) m.bitflag |= BF_INVADER;  // help for a player with a mark
    if ((m.bitflag & BF_FRIEND_HELPFUL) && t->pk.combat > 0) setCombat(att);
  }
  return true;
}

void pvp_hit(ActiveImpl* att, ActiveImpl* t, bool flag) {
  if (flag && att && att != t && clean(t)) setInvader(att);
}

void pvp_death(ActiveImpl* t, ActiveImpl* killer, bool flag) {
  if (!killer || killer == t || side_on(t)) return;
  if (warPair(t, killer)) warFrame(killer->id.id, WAR_KILL, t->id.id, t->war.scoring);
  if (clean(t)) {
    if (flag) {
      Out o;
      o.i64(killer->id.id).u8(PK_KILL).i64(t->id.id).i32(t->pk.value);
      sendFrame(0x9D, o);
      setInvader(killer);
    }
    if (punish(t) && !(t->war.fight && warZone(t))) {
      t->pk.deathProtect = kDeathProtect;
      icon(t, kDeathProtect);
    }
  }
}

void pvp_war(ActiveImpl* a, bool scoring, bool on) {
  bool& v = scoring ? a->war.scoring : a->war.fight;
  if (v == on) return;
  v = on;
  Out o;
  o.i64(a->id.id).u8(scoring ? 4 : 3).u8(on);  // gogs sneak.go
  sendFrame(0x97, o);
}

void pvp_war_score(ActiveImpl* a, int n) {
  if (a->war.fight && n) warFrame(a->id.id, WAR_SCORE, 0, n);
}

void pvp_enter(ActiveImpl* a) {
  a->pk.sanctuary = false;  // the next heartbeat tells the client
  if (!rw_unique_world(world_map_tid(a->world)) || !clean(a) || a->pk.deathProtect > 0) return;
  a->pk.loginProtect = kLoginProtect;
  icon(a, kLoginProtect);
}

void pvp_heartbeat(ActiveImpl* a) {
  ActiveImpl::Pk& k = a->pk;
  if (k.invader > 0 && --k.invader == 0) {
    invaderPacket(a, false);
    sendState(a);
  }
  if (k.combat > 0 && --k.combat == 0) sendState(a);
  bool had = k.loginProtect > 0 || k.deathProtect > 0;
  if (k.loginProtect > 0) k.loginProtect--;
  if (k.deathProtect > 0) k.deathProtect--;
  if (had && k.loginProtect <= 0 && k.deathProtect <= 0) icon(a, 0);
  bool s = forbidden(a);
  if (s != k.sanctuary) {
    k.sanctuary = s;
    Out p;
    if (s) p.u16(143).i32(world_map_tid(a->world));  // player_enter_sanctuary
    else p.u16(144);                                 // player_leave_sanctuary
    sendS2C(S2C_SELF, a->id, p);
  }
}

void pvp_set(ActiveImpl* a, int force, int value, int64_t league, int invader) {
  a->pk.force = (char)force;
  a->pk.value = value;
  a->pk.league = league;
  if (invader > 0 && a->pk.invader == 0) {
    a->pk.invader = invader;
    sendState(a);
  }
  if (levelOf(value) > 0) pvp_no_protect(a);
}
