package gogs

// sneak.go: invisibility (sneak) and hanging in the air (float) from skills.
//
// libskill buffs call ObjectInterface::Sneak (filter Invisible, 13 buffs) and
// ObjectInterface::SetFloat (filter SetFloat, 8 buffs). skillhost sends
// 0x97 {i64 id, u8 kind (1 sneak, 2 float, 3 and 4: the war, 5: cure.go), u8 on}; only players do anything
// in gs.
//
// Sneak (gs PlayerImpl::OI_Sneak -> ActiveImpl::SetSneakState, object state
// 0x8, PlayerDispatcher::sneak): on -> object_disappear to the others,
// object_sneak {id, 1} to the player; off -> player_enter_slice to the
// others, object_sneak {id, 0}. gs leaves out teammates (no teams on this
// line). While sneaking, the others neither get the player when it comes
// into view nor its moves and packets (World.watchers is empty), and
// aggressive monsters do not find it (gs object_info flag 8). Rage mode,
// which forbids sneaking in gs, is not on this line.
//
// Float (gs PlayerImpl::SetFloat): object state 0x200000000,
// player_enter_spec_state {id, 1, 0} / player_leave_spec_state {id, 1} to the
// player and the players around it. The two states of the war of the guilds
// (leaguewar.go) go the same way: kind 3 is its state 2, kind 4 its state 5.

import (
	"log"

	"samnet/internal/gsproto"
)

const (
	modeSneak = uint64(0x8)         // gs object state: sneak
	modeFloat = uint64(0x200000000) // gs object state: float
)

// isSneak: p is sneaking (World lock).
func (w *World) isSneak(p *Player) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return p.sneak
}

// setSneak changes p's sneak mode; it returns the ready players in range
// and whether the mode changed.
func (w *World) setSneak(p *Player, on bool) ([]*Player, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if p.sneak == on {
		return nil, false
	}
	p.sneak = on
	var out []*Player
	for id := range p.visible {
		if o := w.players[id]; o != nil && o.ready {
			out = append(out, o)
		}
	}
	return out, true
}

// modeOf is the sneak / float state of an actor (0 without skillhost).
func (s *Server) modeOf(id int64) uint64 {
	if s.combat == nil {
		return 0
	}
	a, _ := s.combat.actor(id)
	return a.mode
}

// onObjMode is skillhost event 0x97.
func (s *Server) onObjMode(r *skillR) {
	id, kind, on := r.i64(), r.u8(), r.u8() != 0
	if r.bad || isNPCID(id) {
		return
	}
	if kind == 5 && on {
		s.cureStop(id) // cure.go: one who is laid low cures nobody
	}
	s.setMode(id, kind, on)
}

// setMode changes one state of an actor and tells it.
func (s *Server) setMode(id int64, kind uint8, on bool) {
	bits := map[uint8]uint64{1: modeSneak, 2: modeFloat, 3: modeWarFight, 4: modeWarScore, 5: modeDying}
	bit := bits[kind]
	if bit == 0 {
		log.Printf("gogs: skillhost mode %d for %d unknown", kind, id)
		return
	}
	c := s.combat
	c.mu.Lock()
	if a := c.actors[id]; a != nil {
		if kind == 5 && on == (a.mode&bit != 0) { // cured, and then the buff ends
			c.mu.Unlock()
			return
		}
		if on {
			a.mode |= bit
		} else {
			a.mode &^= bit
		}
	}
	c.mu.Unlock()
	p := s.world.Get(id)
	if p == nil {
		return
	}
	if kind != 1 {
		s.count(map[uint8]string{2: "combat.float", 3: "combat.war", 4: "combat.war_flag", 5: "combat.dying"}[kind])
		state := map[uint8]uint8{2: 1, 3: 2, 4: 5, 5: 0}[kind]
		name, f := "player_leave_spec_state", map[string]any{"playerId": id, "state": state}
		if on {
			name, f["param"] = "player_enter_spec_state", int32(0)
		}
		if pkt, err := s.spec.Encode(gsproto.S2C, name, f); err == nil {
			s.deliverS2C(combatAround, id, pkt)
		}
		return
	}
	others, changed := s.world.setSneak(p, on)
	if !changed {
		return
	}
	s.count("combat.sneak")
	for _, o := range others {
		if on {
			s.sendCmd(o, "object_disappear", map[string]any{"idObj": id})
		} else {
			s.sendCmd(o, "player_enter_slice", map[string]any{"info": s.playerInfo(p)})
		}
	}
	v := uint8(0)
	if on {
		v = 1
	}
	s.sendCmd(p, "object_sneak", map[string]any{"idObject": id, "sneak": v})
}
