// side.cpp: players on the two sides of a battlefield (gs BattlePlayerImpl).
#pragma once
#include "actor.h"

struct SideStd { int attack = 0, defend = 0, hp = 0, hit = 0, miss = 0; };  // STANDARD_LEVEL_PROP_CONFIG of the level, 0: none

void side_set(ActiveImpl* a, unsigned faction, unsigned enemies, const SideStd& std, bool heal);  // op 0x29
inline bool side_on(const ActiveImpl* a) { return a && a->side.faction != 0; }
// what a monster has against a player: the faction of its side, else bit 0
inline unsigned side_faction(const ActiveImpl* player) { return side_on(player) ? player->side.faction : 1; }
// a player with a side: may he fight this player / this monster
inline bool side_enemy(const ActiveImpl* a, const ActiveImpl* t) { return a != t && a->world == t->world && (a->side.enemies & t->side.faction); }
inline bool side_enemy_npc(const ActiveImpl* a, const ActiveImpl* mon) {
  return mon->monster && (mon->sided ? mon->mobHit && (a->side.enemies & mon->faction) : !mon->unhittable);
}
