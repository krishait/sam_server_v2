package gogs

// cart.go: what follows a player (gs PlayerImpl::SetDart, buff effect SetDart
// of libskill): the prospecting machine of the Purgatory scouting (buffs 377,
// 380, 381: FOLLOWING_CONFIG 5536, 5537, 5538), the wounded soldier, the cart
// with presents. As gs: object state 0x4000 with followingId in the object
// info, player_enter_spec_state {id, 3, FOLLOWING_CONFIG id} /
// player_leave_spec_state {id, 3} to the player and everyone around.
//
// The machine comes by the ore he carries: buff 443 has an aura (skill 845,
// every 2 s) that gives the buff of the machine for the number of ores.

const (
	stateCart     = uint64(0x4000)
	specStateCart = uint8(3) // UENetDef.SPEC_STATE.DART
)

// onFollow is skillhost event 0xA4: 1 a cart (v < 0: none), 2 off the mount by
// a fight (gs MountBuff::TranslateSendAttack, BeAttacked).
func (s *Server) onFollow(id int64, kind uint8, v int32) {
	p := s.world.Get(id)
	if p == nil {
		return
	}
	if kind == 2 {
		s.mountOff(p)
		return
	}
	if v < 0 {
		v = 0
	}
	c := s.combat
	c.mu.Lock()
	a := c.actors[id]
	same := a == nil || a.cart == v
	if a != nil {
		a.cart = v
	}
	c.mu.Unlock()
	if same {
		return
	}
	s.count("combat.cart")
	name, f := "player_leave_spec_state", map[string]any{"playerId": id, "state": specStateCart}
	if v > 0 {
		name, f["param"] = "player_enter_spec_state", v
	}
	s.sendCmd(p, name, f)
	for _, o := range s.world.watchers(p) {
		s.sendCmd(o, name, f)
	}
}

func (s *Server) addCartState(st map[string]any, v uint64, id int64) uint64 {
	if s.combat == nil {
		return v
	}
	a, _ := s.combat.actor(id)
	if a.cart <= 0 {
		return v
	}
	st["followingId"] = uint32(a.cart)
	return v | stateCart
}
