package gogs

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"samnet/internal/gsproto"
)

// skillWorker: the process that does the work behind the skillhost of s (guard.cpp).
func skillWorker(s *Server) int {
	dirs, _ := filepath.Glob("/proc/[0-9]*")
	for _, d := range dirs {
		if b, _ := os.ReadFile(d + "/cmdline"); bytes.HasPrefix(b, []byte("sk-worker "+s.cfg.SkillHost+"\x00")) {
			pid, _ := strconv.Atoi(filepath.Base(d))
			return pid
		}
	}
	return 0
}

// TestSkillhostCrash: skillhost dies in the middle of a fight; it is started
// again, gogs connects, and the fight goes on with the HP of before.
func TestSkillhostCrash(t *testing.T) {
	s, _, a, b, _, hit := pvpBench(t, 1023, 1024, 100)
	if skillWorker(s) == 0 {
		t.Fatal("no worker process")
	}
	hpOf := func(p *Player) combatActor { x, _ := s.combat.actor(p.RoleID); return x }
	s.growCmd(a, "player_set_force_attack", []byte{111, 0, 3}, 0)
	time.Sleep(20 * time.Second) // the protection of the players ends
	for i := 0; hpOf(b).hp >= hpOf(b).maxHP; i++ {
		if i == 6 {
			t.Fatal("no hit")
		}
		hit(a, b)
	}
	time.Sleep(300 * time.Millisecond)
	was := hpOf(b)
	crash := func() {
		t.Helper()
		old := skillWorker(s)
		if err := syscall.Kill(old, syscall.SIGSEGV); err != nil {
			t.Fatal(err)
		}
		t0 := time.Now()
		waitFor(t, "the link is gone", func() bool { return !s.combat.link.up() })
		waitFor(t, "the link is back", s.combat.link.up)
		t.Logf("back after %.1f s", time.Since(t0).Seconds())
		if now := skillWorker(s); now == 0 || now == old {
			t.Fatalf("worker %d, was %d", now, old)
		}
		time.Sleep(500 * time.Millisecond)
	}
	crash()
	now := hpOf(b)
	if t.Logf("HP %d of %d, was %d", now.hp, now.maxHP, was.hp); now.maxHP != was.maxHP || now.hp < was.hp || now.hp > was.hp+was.maxHP/10 {
		t.Fatal("the HP is not the one of before")
	}
	for i := 0; hit(a, b) == 0; i++ {
		if i == 6 {
			t.Fatal("no hit after the start")
		}
	}
	for i := 0; i < 30 && !s.isDead(b); i++ {
		hit(a, b)
	}
	if !s.isDead(b) {
		t.Fatal("the victim lives")
	}
	crash()
	if !s.isDead(b) {
		t.Fatal("the dead came back with the new process")
	}
	s.resurrect(b, false)
	waitFor(t, "alive", func() bool { return !s.isDead(b) })
}

// TestBuffChain: buffs that answer a hit with a skill of their own. What the
// answer does counts only after the hit is through (host.cpp post_msg): the
// skill has its cooldown by then. Before, one blow went on as a chain of up to
// 30 hits inside each other, in a crowd until the stack was full.
func TestBuffChain(t *testing.T) {
	s, _, a, b, n, _ := pvpBench(t, 1025, 1026, 100)
	for _, p := range []*Player{a, b} {
		s.growCmd(p, "player_set_force_attack", []byte{111, 0, 3}, 0)
	}
	time.Sleep(20 * time.Second) // the protection of the players ends
	for _, p := range []*Player{a, b} {
		for _, id := range []uint16{335, 397, 623, 730, 808, 812, 884, 932, 975, 991, 1008, 1020, 1315} {
			s.skillBuff(p.RoleID, id, 0)
		}
	}
	s.handleCombatCmd(a, "select_target", gsproto.Obj{{K: "id", V: b.RoleID}})
	s.handleCombatCmd(b, "select_target", gsproto.Obj{{K: "id", V: a.RoleID}})
	most, all := 0, 0
	for i := range 60 {
		from, to := a, b
		if i%2 == 1 {
			from, to = b, a
		}
		v := s.world.snap(to)
		s.combat.link.send(0x09, (&skillW{}).i64(from.RoleID).f32(1)) // full HP
		was := n("object_be_attacked")
		s.handleCombatCmd(from, "cast_skill", gsproto.Obj{{K: "skill_id", V: []uint16{53, 54, 1731, 1732}[i%4]}, {K: "target_id", V: to.RoleID},
			{K: "pos_x", V: v.X}, {K: "pos_y", V: v.Y}, {K: "pos_z", V: v.Z}, {K: "param", V: int8(0)}})
		time.Sleep(300 * time.Millisecond)
		h := n("object_be_attacked") - was
		most, all = max(most, h), all+h
	}
	if t.Logf("%d hits, %d at most after one cast", all, most); all == 0 || most > 12 {
		t.Fatal("the buffs set off each other")
	}
	if !s.combat.link.up() {
		t.Fatal("skillhost is gone")
	}
}
