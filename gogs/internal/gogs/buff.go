package gogs

import (
	"encoding/binary"
	"time"

	"samnet/internal/gsproto"
)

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
//
// Saved buffs (2026-12-18): RoleDetail.BuffData is the gs BuffMan::Save
// {i32 2, u32 save time, u32 n, n x {i32 id, u32 size, Buff::Save}}. It goes
// to skillhost in the ADD_PLAYER tail (BuffMan::Load: the time offline does
// not count), skillhost sends the set back as 0x93 whenever it changes, and
// PutRole writes the last one with the save time of now; written from
// inside an instance, without the instance buffs (mask 0x4010000).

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
func npcState(o *NPC) uint64 {
	v := o.cb.seal
	if o.cb.shape != 0 {
		v |= stateShape // shape.go
	}
	if o.sm != nil || o.league != 0 {
		v |= stateSummon // summon.go, leaguemine.go
	}
	if o.shadow != nil {
		v |= ladderStateName // ladder.go
	}
	return v
}

// onBuffSave is skillhost event 0x93 {i64 role, u32 n, n bytes}.
func (s *Server) onBuffSave(r *skillR) {
	id := r.i64()
	n := r.u32()
	b := r.bytes(int(n))
	if r.bad {
		return
	}
	if _, ok := s.combat.actor(id); !ok {
		return // late, after the role left
	}
	s.buffSaves.Store(id, append([]byte(nil), b...))
	s.count("combat.buff_saves")
}

// buffData is the role's buffs now: the last set from skillhost with the
// save time of now (the buffs keep their end times while the role is here),
// else what the role came with.
func (s *Server) buffData(p *Player) []byte {
	if v, ok := s.buffSaves.Load(p.RoleID); ok {
		return buffStamp(v.([]byte))
	}
	if p.info != nil {
		return p.info.Detail.BuffData
	}
	return nil
}

// buffTail is the ADD_PLAYER tail after exp: u32 n, n bytes BuffData.
func (s *Server) buffTail(p *Player, w *skillW) {
	b := s.buffData(p)
	w.u32(uint32(len(b))).raw(b)
}

// buffSave puts the buffs into the PutRole value, with the save time of now
// (BuffMan::Save writes the time it ran; Load adds the time since then).
func (s *Server) buffSave(p *Player, v *roleData) {
	if b, ok := s.buffSaves.Load(p.RoleID); ok {
		v.Detail.BuffData = buffStamp(b.([]byte))
	}
	// InstancePlayerImpl::PlayerLeaveMap: BuffMan::ClearSpecBuff(0x4010000);
	// what is written from inside an instance is what the player leaves with
	if s.instOfKey(s.world.snap(p).WorldTid) != nil {
		v.Detail.BuffData = buffDrop(v.Detail.BuffData, buffInstanceOnly)
	}
}

// buffInstanceOnly: buffs that end when the player leaves an instance.
const buffInstanceOnly = 0x4010000

// buffDrop takes the buffs with any of the mask bits out of BuffData (the
// mask is the int at byte 6 of Buff::Save: i32 timeout, u8 attached, u8
// dispelled, i32 mask, ...). Data it cannot read stays as it is.
func buffDrop(b []byte, mask uint32) []byte {
	if len(b) < 12 || binary.LittleEndian.Uint32(b) != 2 {
		return b
	}
	n := int(binary.LittleEndian.Uint32(b[8:]))
	out := append([]byte(nil), b[:12]...)
	kept, off := 0, 12
	for i := 0; i < n; i++ {
		if off+8 > len(b) {
			return b
		}
		sz := int(binary.LittleEndian.Uint32(b[off+4:]))
		end := off + 8 + sz
		if sz < 10 || end > len(b) {
			return b
		}
		if binary.LittleEndian.Uint32(b[off+8+6:])&mask == 0 {
			out = append(out, b[off:end]...)
			kept++
		}
		off = end
	}
	if off != len(b) {
		return b
	}
	binary.LittleEndian.PutUint32(out[8:], uint32(kept))
	return out
}

func buffStamp(b []byte) []byte {
	d := append([]byte(nil), b...)
	if len(d) >= 12 && int32(binary.LittleEndian.Uint32(d)) == 2 {
		binary.LittleEndian.PutUint32(d[4:], uint32(time.Now().Unix()))
	}
	return d
}

// buffLeave forgets the buffs of a role that left the line (after PutRole).
func (s *Server) buffLeave(roleID int64) { s.buffSaves.Delete(roleID) }

// onSkillMove is skillhost event 0x94 {i64 id, f32 x, y, z}: a skill moved
// the actor (ObjectInterface::SkillMove, KnockBack; the clients got
// skill_move_notify). gogs keeps the place: an NPC on the ground in its grid
// cell, a player in the world with the view updated.
func (s *Server) onSkillMove(r *skillR) {
	id, x, y, z := r.i64(), r.f32(), r.f32(), r.f32()
	if r.bad {
		return
	}
	s.count("combat.skill_moves")
	if isNPCID(id) {
		n := s.npcs
		n.mu.Lock()
		if w, o := n.find(id); o != nil {
			n.setNPCPos(w, o, x, z)
			o.mv.moved = false
		}
		n.mu.Unlock()
		return
	}
	p := s.world.Get(id)
	if p == nil {
		return
	}
	v := s.world.snap(p)
	d := s.world.move(p, 0, x, y, z, v.Dir)
	s.applyDiff(p, d, nil)
	s.refreshNPCs(p)
}
