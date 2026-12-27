package gogs

import (
	"time"

	"samnet/internal/gsproto"
)

// bind.go: hugs (C2S 64-66) and shared mounts (148-153).
//
// Original gs (PlayerBind, player_link with PlayerRideBind, PlayerImpl::
// EnterBindMoveState / EnterBindFollowState): one of the two carries the other
// (a man carries a woman, else the one who asked), or a mount with several
// seats (MOUNT_CONFIG) takes guests of its owner. The one who is carried stands
// where the other one is: his own steps do not count, the steps of the other
// move him. It ends when one asks for it, is hit, dies, leaves the line or the
// map, begins a flight or a parade, or gets too far away; a shared mount ends
// for all when its owner gets off.

const (
	stateBind = uint64(0x8000)

	bindCarries = 1 // bindType of the info of an object
	bindCarried = 2
	bindOwner   = 3
	bindGuest   = 4

	bindAnswerBusy = 2 // param of an answer the server gives

	hugWait   = 30 * time.Second
	hugFar    = 2500 // squared metres
	rideLevel = 28
	rideWait  = 40 * time.Second // the owner waits; the guest answers within 25 s
	rideReply = 25 * time.Second
	rideFar   = 64 * 64
	rideAsks  = 5 // applications at once

	errMountBound = 0x4c
	errHugInvite  = 0x2d
	errHugAnswer  = 0x2e
	errHugPvP     = 0x48
	errRideBusy   = 0xf8
	errRideFull   = 0xf9
	errRideAsked  = 0xfa
	errRideNo     = 0x10e // an application refused
)

type bindState struct {
	typ    int8
	buddy  int64 // the other one of a hug; the owner for a guest; 0 for an owner
	seat   int8  // of a guest, 1 and up
	guests []int64
	world  int32
}

type hugAsk struct {
	to    int64
	until time.Time
}

// rideKey: the owner of the mount and the guest.
type rideKey struct{ owner, guest int64 }

type rideAsk struct {
	apply bool // the guest asked
	until time.Time
}

// bindOf is a copy of the player's bind, typ 0: none.
func (s *Server) bindOf(role int64) bindState {
	t := &s.couples
	t.bindMu.Lock()
	defer t.bindMu.Unlock()
	if b := t.binds[role]; b != nil {
		c := *b
		c.guests = append([]int64(nil), b.guests...)
		return c
	}
	return bindState{}
}

// carried: the player's own steps do not count.
func (s *Server) carried(role int64) bool {
	b := s.bindOf(role)
	return b.typ == bindCarried || b.typ == bindGuest || s.cruising(role)
}

// addBindState is the part of S2C MakePlayerState.
func (s *Server) addBindState(st map[string]any, v uint64, role int64) uint64 {
	if s.cruising(role) {
		v |= stateParade
	}
	if b := s.bindOf(role); b.typ != 0 {
		v |= stateBind
		st["bindType"], st["idBuddy"], st["buddyPos"] = b.typ, b.buddy, b.seat
	}
	return v
}

// bindReady is PlayerImpl::CheckPlayerBindInvite: in the normal state, with
// nothing to do.
func (s *Server) bindReady(p *Player) bool {
	if s.isDead(p) || s.fighting(p) || s.flightOf(p.RoleID) != nil || s.cruising(p.RoleID) || s.gatherOf(p.RoleID) != nil {
		return false
	}
	if s.combat != nil {
		if a, ok := s.combat.actor(p.RoleID); ok && a.shape != 0 && a.shapeType != 0 {
			return false
		}
	}
	return true
}

func (s *Server) handleBindCmd(p *Player, name string, f gsproto.Obj) bool {
	who, _ := f.Int("who")
	param, _ := f.Int("param")
	code := int32(0)
	switch name {
	case "bind_player_invite":
		who, _ = f.Int("invitee")
		code = s.hugInvite(p, who)
	case "bind_player_invite_reply":
		code = s.hugAnswer(p, who, int32(param))
	case "bind_player_cancel":
		if b := s.bindOf(p.RoleID); b.typ == bindCarries || b.typ == bindCarried {
			s.bindLeave(p)
		}
	case "bind_ride_invite":
		code = s.rideInvite(p, who)
	case "bind_ride_invite_reply":
		code = s.rideAnswer(p, who, int32(param), false)
	case "bind_ride_apply":
		code = s.rideApply(p, who)
	case "bind_ride_apply_reply":
		code = s.rideAnswer(p, who, int32(param), true)
	case "bind_ride_cancel":
		if b := s.bindOf(p.RoleID); b.typ == bindOwner || b.typ == bindGuest {
			s.bindLeave(p)
		}
	default:
		return false
	}
	if code != 0 {
		s.count("bind.refused")
		s.errMsg(p, code)
	}
	return true
}

// ---- hugs ----

// hugInvite is PlayerBind::PlayerLinkInvite and MsgInvite.
func (s *Server) hugInvite(p *Player, who int64) int32 {
	if who == p.RoleID || who <= 0 || isNPCID(who) || s.bindOf(p.RoleID).typ != 0 || !s.bindReady(p) {
		return errHugInvite
	}
	if s.battleFatal(p.RoleID) {
		return errHugPvP
	}
	o := s.world.Get(who)
	if o == nil || s.world.snap(o).WorldTid != s.world.snap(p).WorldTid {
		return errHugInvite
	}
	if s.bindOf(who).typ != 0 {
		s.sendCmd(p, "player_bind_invite_reply", map[string]any{"invitee": who, "param": bindAnswerBusy})
		return 0
	}
	t := &s.couples
	t.bindMu.Lock()
	if a := t.hugs[p.RoleID]; a != nil && time.Now().Before(a.until) {
		t.bindMu.Unlock()
		return errHugInvite // one invitation at a time
	}
	if t.hugs == nil {
		t.hugs = map[int64]*hugAsk{}
	}
	t.hugs[p.RoleID] = &hugAsk{to: who, until: time.Now().Add(hugWait)}
	t.bindMu.Unlock()
	s.sendCmd(o, "player_bind_invite", map[string]any{"inviter": p.RoleID})
	s.count("bind.hug_invite")
	return 0
}

// hugAnswer is PlayerLinkInvReply, MsgInviteReply and MsgBeLinked.
func (s *Server) hugAnswer(p *Player, who int64, param int32) int32 {
	if s.bindOf(p.RoleID).typ != 0 || !s.bindReady(p) || who <= 0 || who == p.RoleID {
		return errHugAnswer
	}
	if s.battleFatal(p.RoleID) {
		return errHugPvP
	}
	t := &s.couples
	t.bindMu.Lock()
	a := t.hugs[who]
	ok := a != nil && a.to == p.RoleID && time.Now().Before(a.until)
	if ok {
		delete(t.hugs, who)
	}
	t.bindMu.Unlock()
	o := s.world.Get(who)
	if !ok || o == nil {
		return 0
	}
	if param != 0 {
		s.sendCmd(o, "player_bind_invite_reply", map[string]any{"invitee": p.RoleID, "param": param})
		return 0
	}
	at, to := s.world.snap(o), s.world.snap(p)
	if s.bindOf(who).typ != 0 || !s.bindReady(o) || at.WorldTid != to.WorldTid || dist2D(at.X, at.Z, to.X, to.Z) > 50 {
		return 0
	}
	mover, follower := o, p
	if o.Gender == 1 && p.Gender != 1 {
		mover, follower = p, o
	}
	s.mountOff(mover)
	s.mountOff(follower)
	v := s.world.snap(mover)
	t.bindMu.Lock()
	if t.binds[mover.RoleID] != nil || t.binds[follower.RoleID] != nil {
		t.bindMu.Unlock()
		return 0
	}
	if t.binds == nil {
		t.binds = map[int64]*bindState{}
	}
	t.binds[mover.RoleID] = &bindState{typ: bindCarries, buddy: follower.RoleID, world: v.WorldTid}
	t.binds[follower.RoleID] = &bindState{typ: bindCarried, buddy: mover.RoleID, world: v.WorldTid, seat: 1}
	delete(t.hugs, p.RoleID)
	t.bindMu.Unlock()
	s.bindPut(follower, v)
	m := map[string]any{"mover": mover.RoleID, "follower": follower.RoleID}
	s.sendAround(mover, "player_bind_start", m)
	for _, x := range []*Player{mover, follower} {
		s.growTasks(x, []growTask{{name: taskHugEvent}})
	}
	s.count("bind.hug")
	return 0
}

// sendAround sends to the player and everyone who sees him.
func (s *Server) sendAround(p *Player, cmd string, m map[string]any) {
	s.sendCmd(p, cmd, m)
	for _, o := range s.world.watchers(p) {
		s.sendCmd(o, cmd, m)
	}
}

// bindPut takes a player to the place of the one who carries him.
func (s *Server) bindPut(p *Player, v Player) {
	s.applyDiff(p, s.world.move(p, v.WorldTid, v.X, v.Y, v.Z, v.Dir), nil)
	s.refreshNPCs(p)
	s.combatMoved(p)
}

// ---- a shared mount ----

// rideSeats is how many guests the mount takes that the player rides now.
func (s *Server) rideSeats(p *Player) int {
	id, _ := s.riding(p)
	el := s.elements()
	if id == 0 || el == nil {
		return 0
	}
	r, err := el.GetByName("MOUNT_CONFIG", uint32(id))
	if err != nil || len(r.Raw) < 0x178 {
		return 0
	}
	return min(max(int(int32(le32(r.Raw, 0x174)))-1, 0), 8)
}

// rideOwner: his mount has places; the code says what is wrong, -1 without words.
func (s *Server) rideOwner(p *Player) int32 {
	b := s.bindOf(p.RoleID)
	n := 0
	for _, g := range b.guests {
		if g != 0 {
			n++
		}
	}
	switch seats := s.rideSeats(p); {
	case b.typ != 0 && b.typ != bindOwner:
		return errRideBusy
	case seats == 0 || s.world.snap(p).Level < rideLevel || !s.bindReady(p):
		return -1
	case n >= seats:
		return errRideFull
	}
	return 0
}

// rideGuest: he can sit down on the mount of another.
func (s *Server) rideGuest(p *Player) int32 {
	if s.bindOf(p.RoleID).typ != 0 {
		return errRideBusy
	}
	if id, _ := s.riding(p); id != 0 || s.world.snap(p).Level < rideLevel || !s.bindReady(p) {
		return -1
	}
	return 0
}

// rideNear: on one map and not too far away.
func (s *Server) rideNear(a, b *Player) bool {
	x, y := s.world.snap(a), s.world.snap(b)
	dx, dz := x.X-y.X, x.Z-y.Z
	return x.WorldTid == y.WorldTid && dx*dx+dz*dz < rideFar
}

// rideKeep keeps an invitation or an application; false: there is one already
// or the guest has asked too many.
func (s *Server) rideKeep(k rideKey, apply bool, wait time.Duration) bool {
	t := &s.couples
	now := time.Now()
	t.bindMu.Lock()
	defer t.bindMu.Unlock()
	n := 0
	for x, a := range t.rides {
		if now.After(a.until) {
			delete(t.rides, x)
		} else if x == k && a.apply == apply || apply && a.apply && x.owner == k.owner {
			if x == k {
				return false
			}
			n++
		}
	}
	if n >= rideAsks {
		return false
	}
	if t.rides == nil {
		t.rides = map[rideKey]*rideAsk{}
	}
	t.rides[k] = &rideAsk{apply: apply, until: now.Add(wait)}
	return true
}

func said(code int32) int32 { return max(code, 0) } // -1: no words

// rideInvite is player_link::PlayerLinkInvite and MsgInvite.
func (s *Server) rideInvite(p *Player, who int64) int32 {
	if code := s.rideOwner(p); code != 0 {
		return said(code)
	}
	o := s.world.Get(who)
	if o == nil || o == p || !s.rideNear(p, o) {
		return 0
	}
	if s.rideGuest(o) != 0 {
		s.sendCmd(p, "player_bind_ride_invite_reply", map[string]any{"who": who, "param": bindAnswerBusy})
		return 0
	}
	if !s.rideKeep(rideKey{p.RoleID, who}, false, rideReply) {
		return errRideAsked
	}
	s.sendCmd(o, "player_bind_ride_invite", map[string]any{"who": p.RoleID})
	s.count("bind.ride_invite")
	return 0
}

// rideApply is PlayerLinkRequest and MsgRequest.
func (s *Server) rideApply(p *Player, who int64) int32 {
	if code := s.rideGuest(p); code != 0 {
		return said(code)
	}
	o := s.world.Get(who)
	if o == nil || o == p || !s.rideNear(p, o) {
		return 0
	}
	if code := s.rideOwner(o); code > 0 {
		return code
	} else if code != 0 {
		return errRideNo
	}
	if !s.rideKeep(rideKey{who, p.RoleID}, true, rideWait) {
		return errRideAsked
	}
	s.sendCmd(o, "player_bind_ride_request", map[string]any{"who": p.RoleID})
	s.count("bind.ride_apply")
	return 0
}

// rideAnswer is PlayerLinkInvReply (the guest answers the owner) and
// PlayerLinkReqReply (apply: the owner answers the guest).
func (s *Server) rideAnswer(p *Player, who int64, param int32, apply bool) int32 {
	k := rideKey{who, p.RoleID}
	if apply {
		k = rideKey{p.RoleID, who}
	}
	t := &s.couples
	t.bindMu.Lock()
	a := t.rides[k]
	ok := a != nil && a.apply == apply && time.Now().Before(a.until)
	if ok {
		delete(t.rides, k)
	}
	t.bindMu.Unlock()
	o := s.world.Get(who)
	if !ok || o == nil {
		return 0
	}
	if param != 0 {
		if apply {
			s.sendCmd(o, "player_bind_ride_request_reply", map[string]any{"who": p.RoleID, "param": param})
		} else {
			s.sendCmd(o, "player_bind_ride_invite_reply", map[string]any{"who": p.RoleID, "param": param})
		}
		return 0
	}
	owner, guest := s.world.Get(k.owner), s.world.Get(k.guest)
	if owner == nil || guest == nil || !s.rideNear(owner, guest) {
		return 0
	}
	if code := s.rideOwner(owner); code != 0 {
		return said(code)
	}
	if code := s.rideGuest(guest); code != 0 {
		return said(code)
	}
	return s.rideJoin(owner, guest)
}

// rideJoin is player_link::AddMember and MsgBeLinked: the first free seat.
func (s *Server) rideJoin(owner, guest *Player) int32 {
	seats := s.rideSeats(owner)
	v := s.world.snap(owner)
	t := &s.couples
	t.bindMu.Lock()
	b := t.binds[owner.RoleID]
	if t.binds[guest.RoleID] != nil || b != nil && b.typ != bindOwner {
		t.bindMu.Unlock()
		return errRideBusy
	}
	if b == nil {
		b = &bindState{typ: bindOwner, buddy: owner.RoleID, world: v.WorldTid, guests: make([]int64, seats)}
	}
	seat := -1
	for i, g := range b.guests {
		if g == 0 {
			seat = i
			break
		}
	}
	if seat < 0 {
		t.bindMu.Unlock()
		return errRideFull
	}
	if t.binds == nil {
		t.binds = map[int64]*bindState{}
	}
	b.guests[seat] = guest.RoleID
	t.binds[owner.RoleID] = b
	t.binds[guest.RoleID] = &bindState{typ: bindGuest, buddy: owner.RoleID, seat: int8(seat + 1), world: v.WorldTid}
	t.bindMu.Unlock()
	s.bindPut(guest, v)
	s.sendAround(owner, "player_bind_ride_join", map[string]any{"leader": owner.RoleID, "member_id": guest.RoleID, "bind_pos": uint8(seat + 1)})
	s.count("bind.ride")
	return 0
}

// ---- together ----

// bindFollow: the one who carries others made a step.
func (s *Server) bindFollow(p *Player, move map[string]any) {
	b := s.bindOf(p.RoleID)
	if b.typ != bindCarries && b.typ != bindOwner {
		return
	}
	v := s.world.snap(p)
	if v.WorldTid != b.world {
		return // bindBeat ends it
	}
	if b.typ == bindCarries {
		if o := s.world.Get(b.buddy); o != nil {
			m := make(map[string]any, len(move))
			for k, x := range move {
				m[k] = x
			}
			m["id"] = o.RoleID
			s.applyDiff(o, s.world.move(o, v.WorldTid, v.X, v.Y, v.Z, v.Dir), m)
			s.refreshNPCs(o)
			s.combatMoved(o)
		}
		return
	}
	for _, g := range b.guests {
		if o := s.world.Get(g); g != 0 && o != nil {
			s.bindPut(o, v)
		}
	}
}

// bindLeave ends what binds the player: a hug for both, a shared mount for all
// when it is his, else only for him (PlayerLinkCancel, MsgStopLinked).
func (s *Server) bindLeave(p *Player) {
	t := &s.couples
	t.bindMu.Lock()
	delete(t.hugs, p.RoleID)
	b := t.binds[p.RoleID]
	if b == nil {
		t.bindMu.Unlock()
		return
	}
	delete(t.binds, p.RoleID)
	type gone struct {
		leader, member int64
		seat           uint8
	}
	var left []gone
	switch b.typ {
	case bindCarries, bindCarried:
		delete(t.binds, b.buddy)
	case bindOwner:
		for i, g := range b.guests {
			if g != 0 {
				delete(t.binds, g)
				left = append(left, gone{p.RoleID, g, uint8(i + 1)})
			}
		}
		left = append(left, gone{-1, p.RoleID, 0})
	case bindGuest:
		left = append(left, gone{b.buddy, p.RoleID, uint8(b.seat)})
		if o := t.binds[b.buddy]; o != nil {
			more := false
			for i, g := range o.guests {
				if g == p.RoleID {
					o.guests[i] = 0
				} else if g != 0 {
					more = true
				}
			}
			if !more {
				delete(t.binds, b.buddy)
				left = append(left, gone{-1, b.buddy, 0})
			}
		}
	}
	t.bindMu.Unlock()
	if b.typ == bindCarries || b.typ == bindCarried {
		s.sendAround(p, "player_bind_stop", map[string]any{"who": p.RoleID})
		if o := s.world.Get(b.buddy); o != nil {
			s.sendAround(o, "player_bind_stop", map[string]any{"who": o.RoleID})
		}
		s.count("bind.hug_end")
		return
	}
	for _, l := range left {
		m := map[string]any{"leader": l.leader, "member_id": l.member, "bind_pos": l.seat}
		if o := s.world.Get(l.member); o != nil {
			s.sendAround(o, "player_bind_ride_leave", m)
		} else if l.member == p.RoleID { // he has left the line already
			s.sendAround(p, "player_bind_ride_leave", m)
		}
	}
	s.count("bind.ride_end")
}

// bindHit: who is hit lets go (PlayerImpl::OnAttacked).
func (s *Server) bindHit(role int64) {
	if b := s.bindOf(role); b.typ != 0 {
		if p := s.world.Get(role); p != nil {
			s.bindLeave(p)
		}
	}
}

// bindBeat is Heartbeat of both, once a second.
func (s *Server) bindBeat(now time.Time) {
	t := &s.couples
	t.bindMu.Lock()
	for role, a := range t.hugs {
		if now.After(a.until) {
			delete(t.hugs, role)
		}
	}
	for k, a := range t.rides {
		if now.After(a.until) {
			delete(t.rides, k)
		}
	}
	roles := make([]int64, 0, len(t.binds))
	for role := range t.binds {
		roles = append(roles, role)
	}
	t.bindMu.Unlock()
	for _, role := range roles {
		b := s.bindOf(role)
		p := s.world.Get(role)
		if p == nil || b.typ == 0 {
			continue
		}
		v := s.world.snap(p)
		bad := v.WorldTid != b.world || s.isDead(p)
		switch b.typ {
		case bindOwner:
			id, _ := s.riding(p)
			bad = bad || id == 0
		default:
			o := s.world.Get(b.buddy)
			if o == nil || s.isDead(o) {
				bad = true
				break
			}
			to := s.world.snap(o)
			dx, dy, dz := v.X-to.X, v.Y-to.Y, v.Z-to.Z
			if b.typ == bindGuest {
				bad = bad || to.WorldTid != v.WorldTid || dx*dx+dz*dz >= rideFar
			} else {
				bad = bad || to.WorldTid != v.WorldTid || dx*dx+dy*dy+dz*dz > hugFar
			}
		}
		if bad {
			s.bindLeave(p)
		}
	}
}
