package gogs

import (
	"testing"
)

// TestWalls: the fence of the camps (map 186, controller 723) comes and goes
// with its controller, the client gets it as a matter of the type 1.
func TestWalls(t *testing.T) {
	s := exclusiveServer(t, "")
	n := s.npcs
	walls := func(world int32) (out []*matter) {
		st := s.rewardSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, m := range st.matters {
			if m.world == world && m.mine.wall() != nil {
				out = append(out, m)
			}
		}
		return out
	}
	spawn := func(on bool) {
		n.mu.Lock()
		n.activeSpawn(n.world(186), 723, on)
		n.mu.Unlock()
		s.npcFlush()
	}
	p := exclusivePlayer(s, 1002, 65, 186, 140, 3.3, 0)
	s.ensureMines(186)
	if l := walls(186); len(l) != 0 {
		t.Fatalf("%d walls before the script", len(l))
	}
	spawn(true)
	l := walls(186)
	if len(l) != 22 {
		t.Fatalf("%d walls, want 22", len(l))
	}
	s.refreshMatters(p)
	seen := 0
	for _, m := range l {
		w := newPkt(0)
		matterInfo(w, m)
		if m.seen[p.RoleID] {
			seen++
		}
		if b := w.b[2:]; m.mine.tid < 8359 || m.mine.tid > 8380 || len(b) != 8+4+12+1+1+4+1+2 || b[len(b)-2] != matterStateWall {
			t.Errorf("wall %d: % x", m.mine.tid, w.b)
		}
		s.gather(p, m.id, 0, 0) // not a mine
		if s.gatherOf(p.RoleID) != nil {
			t.Error("gathers a wall")
		}
	}
	if seen != 11 { // the own fence, the other one is on the far side
		t.Errorf("he sees %d walls", seen)
	}
	spawn(false)
	if l := walls(186); len(l) != 0 {
		t.Errorf("%d walls after the start of the war", len(l))
	}
}
