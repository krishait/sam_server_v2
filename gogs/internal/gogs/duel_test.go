package gogs

import (
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/gsproto"
)

// TestDuel: request, answer, three seconds, the fight without PK marks, and
// the loser stays alive with 1 HP; then a refused request, one without an
// answer, and a duel broken by the distance.
func TestDuel(t *testing.T) {
	s, k, a, b, n, hit := pvpBench(t, 1031, 1032, 40)
	ask := func(p *Player, name string, id int64, param int32) {
		d := binary.LittleEndian.AppendUint64([]byte{0, 0}, uint64(id))
		if name == "duel_reply" {
			d = binary.LittleEndian.AppendUint32(d, uint32(param))
		}
		if !s.handleDuelCmd(p, name, d) {
			t.Fatal("not handled:", name)
		}
	}
	field := func(pkt, name string) int64 {
		v, _ := s.spec.Decode(gsproto.S2C, k.get(pkt)).Fields.Int(name)
		return v
	}
	code := func(want int64) {
		t.Helper()
		waitFor(t, "message", func() bool { return n("error_message") > 0 && field("error_message", "message") == want })
	}
	if h := hit(a, b); h != 0 {
		t.Fatalf("%d hits before the duel", h)
	}
	time.Sleep(10 * time.Second) // the try took a into the fight state
	ask(a, "duel_request", b.RoleID, 0)
	waitFor(t, "request", func() bool { return n("duel_recv_request") == 1 })
	if x := field("duel_recv_request", "player_id"); x != a.RoleID {
		t.Fatalf("asked by %d", x)
	}
	ask(a, "duel_request", b.RoleID, 0)
	code(0x8e)
	ask(b, "duel_reply", a.RoleID, 0)
	waitFor(t, "prepare", func() bool { return n("duel_prepare") == 2 })
	if field("duel_broadcast_info", "type") != 1 {
		t.Fatal("no news of the accepted duel")
	}
	waitFor(t, "start", func() bool { return n("duel_start") == 2 && n("else_duel_start") == 2 })
	for i := 0; i < 20 && n("duel_result") == 0; i++ {
		hit(a, b)
	}
	waitFor(t, "result", func() bool { return n("duel_result") == 2 })
	if x, y, r := field("duel_result", "player_id_1"), field("duel_result", "player_id_2"), field("duel_result", "result"); x != a.RoleID || y != b.RoleID || r != 1 {
		t.Fatalf("result %d %d %d", x, y, r)
	}
	if s.isDead(b) || n("object_dead") != 0 {
		t.Fatal("the loser died")
	}
	if st, _ := s.combat.actor(b.RoleID); st.hp <= 0 {
		t.Fatalf("HP of the loser %d", st.hp)
	}
	if s.pkBits(a)&stateInvader != 0 || pkLevel(s.detailOf(a).PkValue) != 0 {
		t.Fatal("PK marks after a duel")
	}
	time.Sleep(4 * time.Second)
	if h := hit(a, b); h != 0 {
		t.Fatalf("%d hits after the duel", h)
	}
	ask(a, "duel_request", b.RoleID, 0)
	code(0x8a) // in the fight state
	time.Sleep(10 * time.Second)
	ask(a, "duel_request", b.RoleID, 0)
	waitFor(t, "second request", func() bool { return n("duel_recv_request") == 2 })
	ask(b, "duel_reply", a.RoleID, 1)
	waitFor(t, "refused", func() bool { return n("duel_reject_request") == 1 })
	ask(b, "duel_request", a.RoleID, 0)
	waitFor(t, "third request", func() bool { return n("duel_recv_request") == 3 })
	ask(a, "duel_reply", b.RoleID, 0)
	waitFor(t, "third start", func() bool { return n("duel_start") == 4 })
	s.world.move(a, 2, 205, 0, 5, 0)
	s.combat.sendPos(a.RoleID, 2, 205, 0, 5, 0)
	waitFor(t, "broken by the distance", func() bool { return n("duel_result") >= 4 })
	if field("duel_result", "result") != 0 {
		t.Fatal("a winner of a broken duel")
	}
}
