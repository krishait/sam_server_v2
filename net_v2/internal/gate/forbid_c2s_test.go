package gate

import "testing"

func TestForbidC2SLists(t *testing.T) {
	g1 := &GateServer{forbidC2S: map[uint32]bool{}, forbidC2SCmd: map[int32]bool{}}
	g2 := &GateServer{forbidC2S: map[uint32]bool{}, forbidC2SCmd: map[int32]bool{}}
	m := &Manager{servers: []*GateServer{g1, g2}}
	m.SetForbidC2SProto(2010, true)
	m.SetForbidC2SProto(118, true)
	m.SetForbidC2SCmd(331, true)
	m.SetForbidC2SCmd(12, true)
	m.SetForbidC2SCmd(12, false)
	if !g2.forbidC2S[2010] || !g2.forbidC2SCmd[331] || g1.forbidC2SCmd[12] {
		t.Fatalf("lists %v %v", g2.forbidC2S, g1.forbidC2SCmd)
	}
	p, c := m.ForbiddenC2S()
	if len(p) != 2 || p[0] != 118 || p[1] != 2010 || len(c) != 1 || c[0] != 331 {
		t.Fatalf("ForbiddenC2S %v %v", p, c)
	}
	var nilMgr *Manager
	nilMgr.SetForbidC2SProto(1, true) // no panic
}
