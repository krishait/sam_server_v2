package gogs

import (
	"math/bits"
	"time"
)

// npc_faction.go (2026-12-22): who is whose enemy.
//
// A faction is a bit. ENEMY_FACTION_CONFIG has for each of the 32 bits the
// mask of its enemies (GetFactionEnemy): players (1) fight 256 (monsters),
// 4096, 16384, 65536; 256 fights players and most of the others; 512 is on the
// players' side; bosses that talk first stand in 1024 or 8192 until their
// script calls ChangeFaction. ActiveImpl::CheckCanAttack also refuses a
// monster with can_be_attack 0 (commanders, props).
//
// Monsters fight monsters of a faction that is their enemy (ActiveImpl::
// TargetIsEnemyObject). They do not look for them by themselves: only players
// tell the monsters around that they are there (PlayerController::TryPeepMobs).
// Such a fight begins with a script that calls ScanEnemy, or with a skill that
// also hits a monster of the other side, who then hits back. The exp and the
// drop still go by the damage of the players.

const (
	factionTableID = 11 // ENEMY_FACTION_CONFIG record of the line
	monsterFaction = 256
)

// factionEnemies is GetFactionEnemy. Caller holds n.mu.
func (n *npcSystem) factionEnemies(faction uint32) uint32 {
	if n.factions == nil {
		n.factions = make([]uint32, 32)
		for i := range n.factions { // without the table everybody fights the players
			n.factions[i] = 1
		}
		n.factions[0] = 0xffffffff
		if n.elems != nil {
			if r, err := n.elems.GetByName("ENEMY_FACTION_CONFIG", factionTableID); err == nil && len(r.Raw) >= 8+4*32 {
				for i := range n.factions {
					n.factions[i] = le32(r.Raw, 8+4*i)
				}
			}
		}
	}
	var out uint32
	for f := faction; f != 0; f &= f - 1 {
		out |= n.factions[bits.TrailingZeros32(f)]
	}
	return out
}

// hittable: players (and their summons) can attack the monster.
func (n *npcSystem) hittable(o *NPC) bool {
	if n.warHidden(n.worlds[o.World], o) {
		return false
	}
	if o.ai != nil && o.ai.returning {
		return false
	}
	if raw := o.cb.raw; len(raw) >= 236 && le32(raw, 232) == 0 {
		return false
	}
	return !o.forbid && n.factionEnemies(playerFaction)&o.Faction != 0
}

// fightsPlayers: the monster takes players for its enemies.
func (n *npcSystem) fightsPlayers(o *NPC) bool {
	return n.factionEnemies(o.Faction)&playerFaction != 0
}

// foes: o may fight the monster t. Caller holds n.mu.
func (n *npcSystem) foes(o, t *NPC) bool {
	return o != t && o.World == t.World && o.owner == t.owner && !t.cb.dead && n.mobHit(t) && n.factionEnemies(o.Faction)&t.Faction != 0
}

// mobHit: other monsters can attack it.
func (n *npcSystem) mobHit(o *NPC) bool {
	if n.warHidden(n.worlds[o.World], o) {
		return false
	}
	return !o.forbid && !o.Service && len(o.cb.raw) >= 236 && le32(o.cb.raw, 232) != 0
}

// sideMsg is skillhost op 0x25 {i64 id, u32 faction, u32 enemies, u8 monsters may
// hit it}. Caller holds n.mu.
func (n *npcSystem) sideMsg(o *NPC) *skillW {
	return (&skillW{}).i64(o.ID).u32(o.Faction).u32(n.factionEnemies(o.Faction)).u8(uint8(b2i(n.mobHit(o))))
}

// sendSide tells skillhost the new faction of a monster. Caller holds n.mu.
func (n *npcSystem) sendSide(o *NPC) {
	if !o.cb.reg {
		return
	}
	w := n.sideMsg(o)
	n.act(func(s *Server) {
		if s.combat != nil && s.combat.link.up() {
			s.combat.link.send(0x25, w)
		}
	})
}

// scanMobs is the first list of ScanEnemy: the enemy monsters within r.
func (n *npcSystem) scanMobs(w *npcWorld, o *NPC, r float32, now time.Time) {
	if o.cb.dead || n.factionEnemies(o.Faction)&^playerFaction == 0 {
		return
	}
	for _, t := range w.npcs {
		if t.sm == nil && dist2D(o.X, o.Z, t.X, t.Z) < r && n.foes(o, t) {
			if _, ok := o.aggro()[t.ID]; !ok {
				n.addAggro(o, t.ID, 1, now)
			}
		}
	}
}

// changeFaction is AIPolicy::SetPolicyFaction (AIOBJ:ChangeFaction): the
// fight, the seals and the tasks are over, the monster is somebody else's
// enemy from now on. f is 1..32, the number of the bit.
func (n *npcSystem) changeFaction(w *npcWorld, o *NPC, f int) {
	if f < 1 || f > 32 || o.cb.dead {
		return
	}
	mask := uint32(1) << (f - 1)
	if o.Faction == mask {
		return
	}
	o.Faction = mask
	if o.ai != nil {
		o.ai.aggro, o.ai.order, o.ai.target, o.ai.task, o.ai.next, o.ai.taunt = map[int64]int32{}, nil, 0, nil, nil, 0
	}
	if o.sc != nil {
		o.sc.clearTasks()
	}
	n.updateHit(o)
	n.sendSide(o)
	n.sendInfo(o)
}

// updateHit tells skillhost when players may (not) hit the monster any more.
func (n *npcSystem) updateHit(o *NPC) {
	no := !n.hittable(o)
	if no == o.noHit {
		return
	}
	o.noHit = no
	if o.cb.reg {
		id := o.ID
		n.act(func(s *Server) {
			if s.combat != nil && s.combat.link.up() {
				s.combat.link.send(0x1C, (&skillW{}).i64(id).u8(uint8(b2i(no))))
			}
		})
	}
}

// sendInfo sends the NPC's changed info to who sees it (npc_info_change).
func (n *npcSystem) sendInfo(o *NPC) {
	info := npcInfo(o)
	n.tell(o, "npc_info_change", map[string]any{"npcInfo": info})
}

// tell sends a command to everybody who sees the NPC. Caller holds n.mu.
func (n *npcSystem) tell(o *NPC, cmd string, f map[string]any) {
	var roles []int64
	for role, ids := range n.seen {
		if ids[o.ID] {
			roles = append(roles, role)
		}
	}
	if len(roles) == 0 {
		return
	}
	n.act(func(s *Server) {
		for _, role := range roles {
			if p := s.world.Get(role); p != nil {
				s.sendCmd(p, cmd, f)
			}
		}
	})
}
