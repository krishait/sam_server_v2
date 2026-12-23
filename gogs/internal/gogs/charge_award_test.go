package gogs

import (
	"net"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// TestGrowChargeAward: a step of a top-up activity. The player code of gs
// says what it gives, the database (here: the test) puts it into the bag.
func TestGrowChargeAward(t *testing.T) {
	s, got := growServer(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	s.cfg.CtrlAddr = ln.Addr().String()
	s.ctrl = newLink("ctrl", s.cfg.CtrlAddr, s.onCtrlConnect, s.onCtrlFrame)
	s.ctrl.start()
	defer s.ctrl.close()
	fc := acceptCtrl(t, ln)
	defer fc.conn.Close()
	p := growPlayer(s, 1031, 90)
	g := &growBench{t, s, p, got, nil}
	s.growEnter(p)

	g.cmd("accept_activity_award", int32(3122), int32(1)) // 600 crystals
	var m uproto.AcceptChargeAward
	if err := m.Decode(gnet.NewReader(fc.want(uproto.TypeAcceptChargeAward))); err != nil {
		t.Fatal(err)
	}
	t.Logf("asked: activity %d mask %d money %d bind cash %d %+v", m.ActivityTid, m.Mask, m.AwardMoney, m.AwardBindCash, m.AwardObjects)
	if m.Roleid != p.RoleID || m.ActivityTid != 3122 || m.Mask != 1 || len(m.AwardObjects) == 0 || m.Vdata.Bag.Money != 5000000 {
		t.Fatalf("asked: %+v", m)
	}
	for _, o := range m.AwardObjects {
		if x := s.tmpl(o.Tid); x == nil || x.pile > 0 && int64(o.Count) > int64(x.pile) {
			t.Errorf("object %+v", o)
		}
	}
	re := func(code int32, vd uproto.VitalRoleData) {
		fc.send(uproto.TypeVDataEndSync, &uproto.VDataEndSync{Retcode: code, Roleid: p.RoleID, Vdata: vd})
		fc.send(uproto.TypeAcceptChargeAwardRe, &uproto.AcceptChargeAwardRe{Retcode: code, Roleid: p.RoleID, ActivityTid: m.ActivityTid,
			Mask: m.Mask, AwardMoney: m.AwardMoney, AwardBindCash: m.AwardBindCash, AwardObjects: m.AwardObjects})
	}
	money := func() int64 {
		b := s.bagOf(p)
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.money
	}
	re(0x1ae, uproto.VitalRoleData{}) // not topped up
	waitFor(t, "a refusal", func() bool { return s.mail.idle(p.RoleID) })
	if money() != 5000000 {
		t.Fatalf("money %d after a refusal", money())
	}
	time.Sleep(100 * time.Millisecond)

	g.cmd("accept_activity_award", int32(3122), int32(1))
	if err := m.Decode(gnet.NewReader(fc.want(uproto.TypeAcceptChargeAward))); err != nil {
		t.Fatal(err)
	}
	vd := m.Vdata
	vd.Bag.Money += 77
	o := m.AwardObjects[0]
	vd.Bag.NormalBackpack = append(vd.Bag.NormalBackpack, uproto.RoleItem{Id: o.Tid, Pos: 59, TotalCount: o.Count, MaxCount: o.Count, Proctype: 0x20000010})
	re(0, vd)
	waitFor(t, "the award", func() bool { return s.mail.idle(p.RoleID) && money() == 5000077 })
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	found := false
	for _, it := range b.inv[invNormal].slots {
		found = found || it != nil && it.tid == o.Tid
	}
	if !found {
		t.Fatal("no item in the bag")
	}
}
