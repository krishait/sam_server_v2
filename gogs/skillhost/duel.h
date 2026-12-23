// Duels of two players (PlayerDuel and DuelBuff of gs).
#pragma once
#include "actor.h"

// op 0x21: what 0: a asks target for a duel, 1: a answers it (param 0: yes)
void duel_ask(ActiveImpl* a, int64_t target, int what, int param, int minLevel, int maxSecs);
void duel_heartbeat(ActiveImpl* a);                 // once a second
bool duel_pair(ActiveImpl* att, ActiveImpl* t);     // the two are in a duel (or in the 3 s after it)
bool duel_over(ActiveImpl* t);                      // these 3 s: no hits any more
bool duel_death(ActiveImpl* t, ActiveImpl* killer); // true: lost against the opponent, it stays with 1 HP
