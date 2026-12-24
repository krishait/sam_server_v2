// Players on the two sides of a battlefield, written from the gs machine code
// (2026-12-24): BattlePlayerImpl::PlayerEnterWorld gives the player the faction
// of its side (0x10 / 0x20) and GetFactionEnemy of it instead of the PK rules
// (IsScenePVPEnable, AttackerEnterPVPIgnoreInvader): no invader mark, no PK
// value. The world and the score are in gogs (battle.go). In the chaos war all
// players have one side that is its own enemy (chaos.go).
#include "side.h"

namespace {

// active_prop offsets: the current value and its place in the first
// enh_param (points added), SetStandardProp
struct Slot { int cur, enh; };
const Slot kAttackLow{404 + 236, 768 + 260}, kAttackHigh{404 + 240, 768 + 256}, kDefend{404 + 244, 768 + 268},
    kHP{404, 768 + 4}, kHit{404 + 228, 768 + 236}, kMiss{404 + 232, 768 + 244};

int& at(ActiveImpl* a, int off) { return *(int*)(a->prop + off); }

// gs writes the value into the place, it does not add it
void standard(ActiveImpl* a, const Slot& s, int v) {
  if (v <= 0 || at(a, s.cur) >= v) return;
  int d = v - at(a, s.enh);
  at(a, s.enh) += d;
  a->side.std.push_back({s.enh, d});
}

}  // namespace

void side_set(ActiveImpl* a, unsigned faction, unsigned enemies, const SideStd& v, bool heal) {
  a->side.faction = faction;
  a->side.enemies = faction ? enemies : 0;
  bool had = !a->side.std.empty();
  for (auto& p : a->side.std) at(a, p.first) -= p.second;  // ClearStandardProp
  a->side.std.clear();
  if (had) updateProps(a);
  if (faction) {  // SetStandardProp: who is below the standard level gets its values
    standard(a, kAttackLow, v.attack);
    standard(a, kAttackHigh, v.attack);
    standard(a, kDefend, v.defend);
    standard(a, kHP, v.hp);
    standard(a, kHit, v.hit);
    standard(a, kMiss, v.miss);
    if (!a->side.std.empty()) updateProps(a);
  }
  if (heal && !a->dead) a->hp() = a->maxHP(), a->mp() = a->maxMP();
  if (had || heal || !a->side.std.empty()) {
    sendProps(a);
    sendFullProps(a);
  }
}
