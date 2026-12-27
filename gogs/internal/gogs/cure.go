package gogs

// cure.go: a player laid low by a monster and the friend who helps him up.
//
// Two libskill buffs with the filter Dying (5 and 122, given by some 80 monster
// skills) slow the player and call ObjectInterface::SetDying: object state
// 0x100000000 and spec state 0 (sneak.go onObjMode, kind 5). The client of
// another player who comes within 2 m of him sends C2S cure_friend_player
// {i64 target} by itself (UEHostPlayer.CheckCureFriendPlayer).
//
// gs: PlayerImpl::PrepareCure (nothing while he cures another one or is low
// himself) -> message 0x7e to the target, which takes one doctor at a time
// (error 0x3a to a second one) and answers 0x7f with the time, 1 s ->
// CureSession: player_cure_start (200) {doctor, target, seconds}; after the
// time message 0x81: the target clears BuffMan's buffs with mask 0x10000000 and
// the state, player_cure_stop (201) reason 0. The session ends early, reason
// 1, when the target is gone or farther than 2 m (BreakWhenCheckRangeFail) or
// when the doctor casts a skill (CureSession::Mutable); hits do not end it.

import (
	"time"

	"samnet/internal/gsproto"
)

const (
	modeDying    = uint64(0x100000000) // gs object state: laid low
	cureTime     = time.Second
	cureRange    = 2.0
	cureBuffMask = 0x10000000
	errCureBusy  = 0x3a // another doctor is at work
)

type cure struct {
	doctor, target int64
}

// cureSt: the sessions by doctor and by target (combatSys lock).
type cureSt struct {
	byDoctor, byTarget map[int64]*cure
}

func (s *Server) handleCureCmd(p *Player, f gsproto.Obj) {
	id, _ := f.Int("target_id")
	t := s.world.Get(id)
	c := s.combat
	if c == nil || t == nil || t == p || s.isDead(p) || s.isDead(t) || s.modeOf(p.RoleID)&modeDying != 0 ||
		s.modeOf(id)&modeDying == 0 || !s.cureNear(p, t) {
		return
	}
	x := &cure{doctor: p.RoleID, target: id}
	c.mu.Lock()
	if c.cures.byDoctor[p.RoleID] != nil {
		c.mu.Unlock()
		return
	}
	if c.cures.byTarget[id] != nil {
		c.mu.Unlock()
		s.errMsg(p, errCureBusy)
		return
	}
	if c.cures.byDoctor == nil {
		c.cures = cureSt{byDoctor: map[int64]*cure{}, byTarget: map[int64]*cure{}}
	}
	c.cures.byDoctor[x.doctor], c.cures.byTarget[x.target] = x, x
	c.mu.Unlock()
	s.gatherStop(p.RoleID, "cure")
	s.count("cure.start")
	s.sendAround(p, "player_cure_start", map[string]any{"idDoctor": x.doctor, "idDyingPlayer": x.target, "use_time_in_sec": int16(cureTime / time.Second)})
	time.AfterFunc(cureTime, func() {
		t := s.world.Get(x.target)
		s.cureEnd(x, t != nil && s.cureNear(p, t) && !s.isDead(p) && !s.isDead(t))
	})
}

func (s *Server) cureNear(p, t *Player) bool {
	a, b := s.world.snap(p), s.world.snap(t)
	return a.WorldTid == b.WorldTid && dist2D(a.X, a.Z, b.X, b.Z) <= cureRange
}

// cureEnd ends a session once.
func (s *Server) cureEnd(x *cure, done bool) {
	c := s.combat
	c.mu.Lock()
	if x == nil || c.cures.byDoctor[x.doctor] != x {
		c.mu.Unlock()
		return
	}
	delete(c.cures.byDoctor, x.doctor)
	delete(c.cures.byTarget, x.target)
	c.mu.Unlock()
	who := s.world.Get(x.doctor)
	if done {
		s.count("cure.done")
		c.link.send(0x2F, (&skillW{}).i64(x.target).u32(cureBuffMask))
		s.setMode(x.target, 5, false) // also when the buff has another mask
		who = s.world.Get(x.target)
	}
	if who != nil {
		s.sendAround(who, "player_cure_stop", map[string]any{"idDoctor": x.doctor, "idDyingPlayer": x.target, "reason": uint8(b2i(!done))})
	}
}

// cureStop: the doctor does something else, or one of the two is gone.
func (s *Server) cureStop(role int64) {
	c := s.combat
	if c == nil {
		return
	}
	c.mu.Lock()
	a, b := c.cures.byDoctor[role], c.cures.byTarget[role]
	c.mu.Unlock()
	if a != nil {
		s.cureEnd(a, false)
	}
	if b != nil {
		s.cureEnd(b, false)
	}
}

// doctorOf is ActiveObject+0x3f8: who is at work on the player.
func (s *Server) doctorOf(role int64) int64 {
	c := s.combat
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if x := c.cures.byTarget[role]; x != nil {
		return x.doctor
	}
	return 0
}
