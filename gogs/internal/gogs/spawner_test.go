package gogs

import (
	"testing"
	"time"
)

func TestDueAt(t *testing.T) {
	day := time.Date(2026, 12, 23, 13, 5, 30, 0, time.Local) // a Wednesday
	for _, c := range []struct {
		at     [6]int32
		now    time.Time
		within int32
		want   bool
	}{
		{[6]int32{-1, -1, -1, -1, 13, 5}, day, 0, true},
		{[6]int32{-1, -1, -1, -1, 13, 5}, day.Add(time.Minute), 0, false},
		{[6]int32{-1, -1, -1, -1, 13, 5}, day.Add(9 * time.Minute), 600, true},
		{[6]int32{-1, -1, -1, -1, 13, 5}, day.Add(11 * time.Minute), 600, false},
		{[6]int32{-1, -1, 3, -1, 13, 5}, day, 0, true},
		{[6]int32{-1, -1, 4, -1, 13, 5}, day, 0, false},
		{[6]int32{2026, 11, -1, 23, 13, 5}, day, 0, true},
		{[6]int32{-1, -1, -1, -1, -1, 5}, day.Add(time.Hour), 0, true},
		{[6]int32{}, day, 0, false},
		{[6]int32{-1, -1, -1, -1, -1, -1}, day, 0, false},
	} {
		if got := dueAt(c.at, c.now, c.within); got != c.want {
			t.Errorf("%v at %v: %v", c.at, c.now, got)
		}
	}
}

// TestTimedController: controller 1 of map j10 (a world boss, 12:10 to 14:10)
// is switched off in the data (AtInvalid) and by the ext conf of the lines
// 2+; opened by hand it still closes by the clock.
func TestTimedController(t *testing.T) {
	s := exclusiveServer(t, "")
	n := s.npcs
	n.mu.Lock()
	w := n.world(10)
	sc := w.ctrls[1]
	if sc == nil || len(sc.areas) != 1 {
		n.mu.Unlock()
		t.Fatalf("map j10: controller %v", sc)
	}
	sc.off = false
	n.mu.Unlock()
	at := func(h, m int, on bool) {
		t.Helper()
		n.spawnBeat(time.Date(2026, 12, 23, h, m, 10, 0, time.Local))
		n.mu.Lock()
		defer n.mu.Unlock()
		num := 0
		for _, o := range w.npcs {
			if o.sa == sc.areas[0] {
				num++
			}
		}
		if sc.active != on || (num > 0) != on {
			t.Errorf("%02d:%02d active %v with %d monsters", h, m, sc.active, num)
		}
	}
	at(12, 10, false)
	n.mu.Lock()
	n.ctrlOn(w, sc)
	n.mu.Unlock()
	at(14, 9, true)
	at(14, 10, false)
	sc.c.AtInvalid = 0
	at(12, 9, false)
	at(12, 10, true)
	at(14, 9, true)
	at(14, 10, false)
	at(14, 11, false)
}

// TestSpawnerSchedule: the monster 5183 of map j2 opens the groups of its map
// by the clock (policy153.lua) with nobody near: riders at odd hours, the
// guild banquet on Saturday and Sunday from 19:30 to 20:00.
func TestSpawnerSchedule(t *testing.T) {
	s := exclusiveServer(t, "")
	n := s.npcs
	now := time.Date(2026, 12, 26, 18, 58, 0, 0, time.Local) // a Saturday
	n.clock = func() time.Time { return now }
	n.mu.Lock()
	w := n.world(2)
	banquet, riders := w.ctrls[281], w.ctrls[338]
	n.mu.Unlock()
	if banquet == nil || riders == nil {
		t.Fatal("map j2 lacks the controllers 281 and 338")
	}
	at := func(h, m int, b, r bool) {
		t.Helper()
		for end := time.Date(2026, 12, 26, h, m, 0, 0, time.Local); now.Before(end); {
			now = now.Add(time.Second)
			n.spawnBeat(now)
			n.aiTick(nil, now)
		}
		s.npcFlush()
		if banquet.active != b || riders.active != r {
			t.Errorf("%02d:%02d banquet %v riders %v", h, m, banquet.active, riders.active)
		}
	}
	at(18, 59, false, false)
	at(19, 2, false, true)
	at(19, 29, false, true)
	at(19, 31, true, true)
	at(20, 1, false, true)
	at(21, 0, false, true)
	at(21, 1, false, false)
}
