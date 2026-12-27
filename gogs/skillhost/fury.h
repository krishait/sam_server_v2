// The rage of a player, invulnerability, and the guard bar of a boss with the
// button series (QTE) of the player who breaks it.
#pragma once
#include "actor.h"

void rage_config(int max, int perSec);  // op 0x32: SPECIAL_ID_CONFIG init_max_rage, dec_rage

bool invulnerable(const ActiveImpl* a);  // ActiveImpl::GetOverWhelmingMode

// PlayerImpl::OnAttacked / NPCImpl::OnAttacked and OnHurt, before the HP go down
void fury_attacked(ActiveImpl* t, const XID& att, const AttackMSG& m, int dmg);
void fury_hurt(ActiveImpl* t, const XID& att, const attacker_info_t& ai, int dmg);

void fury_add(ActiveImpl* a);        // the actor is complete: a full guard bar, no rage
void fury_heartbeat(ActiveImpl* a);  // once a second
void fury_flush(ActiveImpl* a, bool show = true);  // 0xA5 when a value changed; show false: the HP follow at once
void fury_home(ActiveImpl* a);       // a monster back home, a new one
void fury_gone(ActiveImpl* a);       // dead or removed: the series of its player ends

// PlayerController: what a player in a series may cast. false: refused
bool qte_may_cast(ActiveImpl* a, unsigned skill, int64_t target);
bool qte_in(const ActiveImpl* a);
void qte_skill_end(ActiveImpl* a, unsigned skill);  // SkillSession / InstantSkillSession::EndSession
