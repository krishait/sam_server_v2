package gogs

import (
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestGoHome: back to town once in 30 minutes.
func TestGoHome(t *testing.T) {
	s := startSkillhostTest(t, nil, nil)
	s.trans.points[goHomeWorld] = []gamedata.TransPoint{{ID: 0, X: 10, Y: 1, Z: 20}}
	sent := gateCmds(t, s)
	p := exclusivePlayer(s, 3601, 40, 2, 100, 0, 100)
	s.combatEnter(p)
	waitFor(t, "the player in skillhost", func() bool { a, ok := s.combat.actor(p.RoleID); return ok && a.known })
	go1 := func() {
		s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, UclientSid: p.UclientSid, Data: []byte{4, 0}})
	}
	num := func(o gsproto.Obj, k string) int64 { v, _ := o.Int(k); return v }
	go1()
	waitFor(t, "the way", func() bool { return s.world.snap(p).WorldTid != 2 }) // the height comes from skillhost
	if v := s.world.snap(p); v.WorldTid != goHomeWorld || v.X != 10 || v.Z != 20 {
		t.Fatalf("at %d %v %v", v.WorldTid, v.X, v.Z)
	}
	if c := sent(54); len(c) != 1 || num(c[0].f, "idx") != cdGoHome || num(c[0].f, "cdTime") != 1800000 {
		t.Fatalf("cooldown %+v", c)
	}
	s.world.move(p, 2, 100, 0, 100, 0)
	go1()
	if v := s.world.snap(p); v.WorldTid != 2 {
		t.Fatal("twice")
	}
	if c := sent(20); len(c) != 1 || num(c[0].f, "message") != errGoHomeCool {
		t.Fatalf("no words: %+v", c)
	}

	// kept with the role
	v := roleData{}
	s.combatSaveCooldowns(p, &v)
	if _, most, ok := readCooldown(v.Detail.CooldownData, cdGoHome); !ok || most != 1800000 {
		t.Fatal("the cooldown is not saved")
	}

	q := exclusivePlayer(s, 3602, 10, goHomeNewWorld, 1, 0, 1)
	if at, ok := s.goHomePos(q); !ok || at.world != goHomeNewWorld || at.x != -91 {
		t.Fatalf("new players: %+v %v", at, ok)
	}
}
