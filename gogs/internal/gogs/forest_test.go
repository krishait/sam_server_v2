package gogs

import (
	"os"
	"testing"
	"time"
)

// TestForestFires: "survival in the forest" (map 61, quest 2269). Six fires
// (10831) burn at any of 19 places; one that is taken comes back a second
// later at a place drawn anew.
func TestForestFires(t *testing.T) {
	s := exclusiveServer(t, "")
	s.ensureMines(61)
	fires := func() (l []*matter) {
		st := s.rewardSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, m := range st.matters {
			if m.world == 61 && m.mine != nil && m.mine.tid == 10831 && !m.gone {
				l = append(l, m)
			}
		}
		return
	}
	places := map[[2]int]bool{}
	for i := 0; i < 3; i++ {
		l := fires()
		if len(l) != 6 {
			t.Fatalf("%d fires, want 6", len(l))
		}
		for _, m := range l {
			places[[2]int{int(m.x), int(m.z)}] = true
			s.mineUsed(m, false)
		}
		if n := len(fires()); n != 0 {
			t.Fatalf("%d fires after all were taken", n)
		}
		waitFor(t, "six fires again", func() bool { return len(fires()) == 6 })
	}
	if len(places) < 7 { // 18 draws of 19 places
		t.Fatalf("only %d places", len(places))
	}
}

// TestMineLimit: an area makes no more than MaxNum mines.
func TestMineLimit(t *testing.T) {
	s := exclusiveServer(t, "")
	s.ensureMines(54)
	n := s.npcs
	n.mu.Lock()
	var a *spawnMine
	for _, m := range n.world(54).mines {
		if m.wall == nil && m.a.AutoRevive != 0 && m.a.MaxNum == 1 {
			a = m
		}
	}
	n.mu.Unlock()
	if a == nil {
		t.Fatal("no area with a limit")
	}
	s.fillMines(54, a)
	if s.mineAgain(a) {
		t.Fatal("more mines than the limit")
	}
}

// TestSceneBuff: a buff that belongs to a map ends when the player leaves it
// (BuffMan::ClearSceneBuff): 790 of map 132 here, and 893, the burning of the
// forest: map 61 sends home at once who has no quest there.
func TestSceneBuff(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	ask := make(buffAsker, 1)
	s := exclusiveServer(t, bin, ask.hook)
	const id = 1207
	p := exclusivePlayer(s, id, 80, 132, 0, 0, 0)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(id); return ok && a.known && a.maxHP > 0 })
	give := func(buff int32) {
		s.combat.link.send(0x15, (&skillW{}).i64(id).u16(uint16(buff)))
		waitFor(t, "the buff", func() bool { return ask.level(t, s, id, buff) > 0 })
	}
	give(790)
	time.Sleep(1500 * time.Millisecond)
	if ask.level(t, s, id, 790) <= 0 || p.WorldTid != 132 {
		t.Fatal("the buff of the map ended in the map", p.WorldTid)
	}
	s.world.move(p, 61, 43.5, 48.5, 18.5, 0)
	s.combatMoved(p)
	waitFor(t, "no buff of map 132", func() bool { return ask.level(t, s, id, 790) == 0 })
	give(893)
	waitFor(t, "sent home", func() bool { return s.Stats()["task.transport"] == 1 })
	waitFor(t, "not burning at home", func() bool { return ask.level(t, s, id, 893) == 0 })
}
