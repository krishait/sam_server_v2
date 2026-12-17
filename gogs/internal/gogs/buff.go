package gogs

import "samnet/internal/gsproto"

// Buffs (2026-12-17). The buffs themselves live in skillhost (buffs.cpp: the
// gs BuffMan / BuffNotifier on libskill's buff objects). Their icons
// (object_buff_notify 50, object_buff_takeeffect 51) and visual states
// (update_visual_state 61) come as ready packets (0x82). What gogs keeps is
// the seal state (active_seal: silent, root, idle), event 0x92, because the
// state flags of players and NPCs are built here:
//   - player: self_notify_seal (58) when a seal begins, self_dispel_seal (59)
//     when it ends, with the whole state; object_seal_change (60) to the
//     players around;
//   - NPC: object_seal_change to whoever sees it; root / idle stop its moves
//     (npc_ai.go aiStep), skillhost refuses its attacks and skills.

const (
	sealRoot   = uint64(0x10000000)
	sealSilent = uint64(0x20000000)
	sealIdle   = uint64(0x80000000)
	sealMask   = sealRoot | sealSilent | sealIdle
)

// onSeal is skillhost event 0x92 {i64 id, u64 seal state, u64 bit, u8 on}.
func (s *Server) onSeal(r *skillR) {
	id, state, bit, on := r.i64(), r.u64(), r.u64(), r.u8()
	if r.bad {
		return
	}
	state &= sealMask
	c := s.combat
	c.mu.Lock()
	if a := c.actors[id]; a != nil {
		a.seal = state
	}
	c.mu.Unlock()
	s.count("combat.seal_changes")
	if isNPCID(id) {
		n := s.npcs
		n.mu.Lock()
		_, o := n.find(id)
		var x, y, z float32
		if o != nil {
			o.cb.seal = state
			x, y, z = o.X, o.Y, o.Z
		}
		n.mu.Unlock()
		if o == nil {
			return
		}
		pkt, err := s.spec.Encode(gsproto.S2C, "object_seal_change", map[string]any{"who": id, "x": x, "y": y, "z": z,
			"objectState": state | npcState(o), "isOn": on})
		if err == nil {
			s.deliverS2C(combatOthers, id, pkt)
		}
		return
	}
	p := s.world.Get(id)
	if p == nil {
		return
	}
	v := s.world.snap(p)
	full, _ := s.selfState(p)["state"].(uint64)
	if on != 0 {
		s.sendCmd(p, "self_notify_seal", map[string]any{"x": v.X, "y": v.Y, "z": v.Z, "hostStateFlag": full})
	} else {
		s.sendCmd(p, "self_dispel_seal", map[string]any{"hostStateFlag": full})
	}
	pkt, err := s.spec.Encode(gsproto.S2C, "object_seal_change", map[string]any{"who": id, "x": v.X, "y": v.Y, "z": v.Z,
		"objectState": full, "isOn": on})
	if err == nil {
		s.deliverS2C(combatOthers, id, pkt)
	}
	_ = bit
}

// sealOf is the seal state of an actor (0 without skillhost).
func (s *Server) sealOf(id int64) uint64 {
	if s.combat == nil {
		return 0
	}
	a, _ := s.combat.actor(id)
	return a.seal
}

// npcState is the state flags of an NPC in npc_info: its seals. Caller holds n.mu.
func npcState(o *NPC) uint64 { return o.cb.seal }
