package gogs

// shape.go: transformation from skills (UESKILL::Morph, 55 libskill buffs).
//
// libskill calls ObjectInterface::Transform(id); skillhost does what gs
// ActiveImpl::SkillChangeShape does (MutantBuff with BODY_TRANSFORM_CONFIG id:
// the skills of the shape, properties) and sends 0x98 {i64 id, i32 shape,
// i32 transform_type}
// when the shape changes (0: back to normal). As gs SkillChangeShape, a
// player gets off its mount first (RemoveBuff(3), the MountBuff); while in a
// shape of transform_type 1 it cannot get on one (PlayerImpl::IsForbidMount).
// As gs ActiveImpl::ChangeShape +
// Dispatcher::change_shape: object_change_shape (38) {id, shape} to the actor
// and everyone who sees it; while transformed, object infos carry object
// state 2 with idChanged = shape (player_info, player_enter_slice,
// npc_info_list, npc_enter_slice).

import (
	"samnet/internal/gsproto"
)

const stateShape = uint64(0x2) // gs object state: changed shape (idChanged)

// shapeOf is the skill shape of an actor (0 without skillhost or normal).
func (s *Server) shapeOf(id int64) int32 {
	if s.combat == nil {
		return 0
	}
	a, _ := s.combat.actor(id)
	return a.shape
}

// shapeForbidsMount: PlayerImpl::IsForbidMount (shape type 1).
func (s *Server) shapeForbidsMount(id int64) bool {
	if s.combat == nil {
		return false
	}
	a, _ := s.combat.actor(id)
	return a.shape != 0 && a.shapeType == 1
}

// addShapeState puts the shape into an object state map.
func addShapeState(st map[string]any, v uint64, shape int32) uint64 {
	if shape == 0 {
		return v
	}
	st["idChanged"] = uint16(shape)
	return v | stateShape
}

// onObjShape is skillhost event 0x98.
func (s *Server) onObjShape(r *skillR) {
	id, shape, typ := r.i64(), r.i32(), r.i32()
	if r.bad {
		return
	}
	c := s.combat
	c.mu.Lock()
	if a := c.actors[id]; a != nil {
		a.shape, a.shapeType = shape, typ
	}
	c.mu.Unlock()
	if isNPCID(id) {
		n := s.npcs
		if n == nil {
			return
		}
		n.mu.Lock()
		if _, o := n.find(id); o != nil {
			o.cb.shape = shape
		}
		n.mu.Unlock()
	} else if p := s.world.Get(id); p == nil {
		return
	} else if shape != 0 {
		s.mountOff(p) // mount.go
	}
	s.count("combat.shape")
	pkt, err := s.spec.Encode(gsproto.S2C, "object_change_shape", map[string]any{"object_id": id, "shape_tid": uint32(shape)})
	if err == nil {
		s.deliverS2C(combatAround, id, pkt)
	}
}
