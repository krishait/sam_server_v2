package gogs

import (
	"log"

	"samnet/internal/uproto"
)

// charge_award.go: awards for top-ups (accept_activity_award of an activity
// with award_cond 1, 2 or 31). Which steps an account may take is known only
// to the database, so gs asks it through ctrl: AcceptChargeAward ->
// VDataEndSync with what came into the bag, then AcceptChargeAward_Re. The
// checks of the line (space in the bags, what a step gives) are made by the
// player code of gs in growthhost.

const (
	s2cChargeAwardResult = 172
	errChargeAward       = 0x6c // not sent
	errChargeRefused     = 0x56
)

// chargeAward is GMSV::SendAcceptChargeAwardRequest.
func (s *Server) chargeAward(p *Player, m *uproto.AcceptChargeAward) {
	m.Roleid = p.RoleID
	var objs []uproto.AwardObject
	for _, o := range m.AwardObjects { // one pile a slot
		pile := o.Count
		if t := s.tmpl(o.Tid); t != nil && t.pile > 0 {
			pile = int32(t.pile)
		}
		for ; o.Count > pile; o.Count -= pile {
			objs = append(objs, uproto.AwardObject{Tid: o.Tid, Count: pile, Location: o.Location})
		}
		if o.Count > 0 {
			objs = append(objs, o)
		}
	}
	m.AwardObjects = objs
	if !s.syncStart(p, "a top-up award", nil, func(v uproto.VitalRoleData) error {
		m.Vdata = v
		return s.ctrl.send(uproto.TypeAcceptChargeAward, m)
	}) {
		s.errMsg(p, errChargeAward)
	}
}

// chargeAwardRe is AcceptChargeAward_Re::Handle.
func (s *Server) chargeAwardRe(m *uproto.AcceptChargeAwardRe) {
	p := s.world.Get(m.Roleid)
	if p == nil {
		return
	}
	if m.Retcode != uproto.ErrSuccess {
		s.count("charge_award.refused")
		s.errMsg(p, errChargeRefused)
		return
	}
	s.count("charge_award.taken")
	log.Printf("gogs: role %d takes the top-up award %d, steps %#x", m.Roleid, m.ActivityTid, m.Mask)
	n := map[int32]int32{}
	var order []int32
	for _, o := range m.AwardObjects {
		if _, ok := n[o.Tid]; !ok {
			order = append(order, o.Tid)
		}
		n[o.Tid] += o.Count
	}
	w := newPkt(s2cChargeAwardResult).i32(m.ActivityTid).i32(m.Mask).i64(m.AwardMoney).i32(m.AwardBindCash).u16(uint16(len(order)))
	for _, tid := range order {
		w.i32(tid).i32(n[tid])
	}
	s.invSend(p, w)
}
