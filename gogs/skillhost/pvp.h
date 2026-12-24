// pvp.cpp: fights between players (gs PlayerPK, PlayerImpl::IsEnemyObject,
// TestEnchantMsg, SanctuaryBuff, WorldRegion).
#pragma once
#include "actor.h"

void pvp_fill(ActiveImpl* a, AttackMSG& m);                    // PlayerPK::FillAttackMsg
char pvp_force(ActiveImpl* a);                                 // PlayerImpl::GetForceAttack
bool pvp_enemy(ActiveImpl* att, ActiveImpl* t);                // PlayerImpl::IsEnemyObject of two players
bool pvp_recv(ActiveImpl* att, ActiveImpl* t, AttackMSG& m);   // TranslateRecvAttack + TestEnchantMsg; false: no hit
void pvp_hit(ActiveImpl* att, ActiveImpl* t, bool flag);       // PlayerImpl::OnAttacked: the attacker of a clean player
void pvp_death(ActiveImpl* t, ActiveImpl* killer, bool flag);  // PlayerImpl::OnDeath
void pvp_heartbeat(ActiveImpl* a);                             // once a second
void pvp_no_protect(ActiveImpl* a);                            // PlayerPK::SetNoProtect
void pvp_enter(ActiveImpl* a);                                 // the player came to a world
void pvp_war(ActiveImpl* a, bool scoring, bool on);            // SetLeagueWarFighting / SetLeagueWarScoring
void pvp_war_score(ActiveImpl* a, int n);                      // ObjectInterface::ModifyLeagueWarScore
void pvp_set(ActiveImpl* a, int force, int value, int64_t league, int invader);  // op 0x20
