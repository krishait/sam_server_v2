package gogs

import "math/bits"

// npc_faction.go (2026-12-22): who is whose enemy.
//
// A faction is a bit. ENEMY_FACTION_CONFIG has for each of the 32 bits the
// mask of its enemies (GetFactionEnemy): players (1) fight 256 (monsters),
// 4096, 16384, 65536; 256 fights players and most of the others; 512 is on the
// players' side; bosses that talk first stand in 1024 or 8192 until their
// script calls ChangeFaction. ActiveImpl::CheckCanAttack also refuses a
// monster with can_be_attack 0 (commanders, props).
//
// Monsters do not fight other monsters here, only players and their summons.

const factionTableID = 11 // ENEMY_FACTION_CONFIG record of the line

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
	if raw := o.cb.raw; len(raw) >= 236 && le32(raw, 232) == 0 {
		return false
	}
	return !o.forbid && n.factionEnemies(playerFaction)&o.Faction != 0
}

// fightsPlayers: the monster takes players for its enemies.
func (n *npcSystem) fightsPlayers(o *NPC) bool {
	return n.factionEnemies(o.Faction)&playerFaction != 0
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
		o.ai.aggro, o.ai.order, o.ai.target, o.ai.task, o.ai.taunt = map[int64]int32{}, nil, 0, nil, 0
	}
	if o.sc != nil {
		o.sc.clearTasks()
	}
	n.updateHit(o)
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
