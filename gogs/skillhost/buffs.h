// Buffs in skillhost: the gs BuffMan / BuffNotifier / active_seal for our
// ActiveImpl (buffs.cpp). The buff objects are libskill's own (SkillBuff,
// TimerBuff, UESKILL::SkillBuffN : Buff); skillhost gives them the gs Buff
// base functions libskill imports and the ObjectInterface they call.
#pragma once
#include "actor.h"

// a is one of our ActiveImpls (not a gs one of the item system)
bool actor_ours(const ActiveImpl* a);
void buffs_init(ActiveImpl* a);
void buffs_free(ActiveImpl* a);       // the buffs go without detaching (actor removed)
void buffs_heartbeat(ActiveImpl* a);  // once a second: BuffMan::Heartbeat + BuffNotifier::Update
void buffs_tick();                    // Buff::SetTimer messages that are due
void buffs_flush();                   // property updates, icons and states to gogs / clients
// BuffMan::Load of RoleDetail.BuffData (ADD_PLAYER tail); the set goes back as 0x93
void buffs_load(ActiveImpl* a, const unsigned char* p, size_t n);
void buffs_subscribe(ActiveImpl* who, ActiveImpl* target);  // BuffNotifier::InsertSubscibe
void buffs_before_death(ActiveImpl* a);  // ActiveImpl::Die: EF_BeforeDeath + ClearSpecBuff(0x20000)
void buffs_clear_spec(ActiveImpl* a, int mask);  // BuffMan::ClearSpecBuff
// PlayerLeaveMap (left: ClearSpecBuff(0x80000)) and PlayerEnterMap / PlayerEnterWorld: ClearSceneBuff
void buffs_enter_map(ActiveImpl* a, int mapTid, bool left);
void buffs_translate_send(ActiveImpl* a, const XID& target, AttackMSG& m);
void buffs_translate_recv(ActiveImpl* a, const XID& att, AttackMSG& m);
void buffs_be_attacked(ActiveImpl* a, const XID& att, const attacker_info_t& ai, int dmg, bool crit, char mode, int flags);
void buffs_cast_skill(ActiveImpl* a, unsigned short skill);
// gs PlayerController: no commands while dizzy (silent, idle, drift, fall seals)
bool buffs_dizzy(ActiveImpl* a);
bool buffs_silent(ActiveImpl* a);
bool buffs_idle(ActiveImpl* a);
// active_seal::SetIdle (NPCImpl::KnockBack / NPCKnockbackSession)
void buffs_set_idle(ActiveImpl* a, bool on);
