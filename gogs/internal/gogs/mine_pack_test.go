package gogs

import (
	"encoding/binary"
	"math"
	"os"
	"sync"
	"testing"
	"time"
)

func TestPickMine(t *testing.T) {
	pack := make([]byte, 76)
	put := func(o int, v float32) { binary.LittleEndian.PutUint32(pack[o:], math.Float32bits(v)) }
	put(8, 1)
	for i, m := range []struct {
		tid  uint32
		rate float32
	}{{0, 0}, {11, 0.8}, {0, 0}, {12, 0.2}} { // with empty places, as in the data
		binary.LittleEndian.PutUint32(pack[12+8*i:], m.tid)
		put(16+8*i, m.rate)
	}
	for _, c := range []struct {
		active, x float32
		want      uint32
	}{{0, 0, 11}, {0, 0.79, 11}, {0, 0.81, 12}, {1, 0.999999, 12}} {
		l := []float32{c.active, c.x}
		if got := pickMine(pack, func() float32 { v := l[0]; l = l[1:]; return v }); got != c.want {
			t.Errorf("%v: mine %d, want %d", l, got, c.want)
		}
	}
	put(8, 0.5)
	if got := pickMine(pack, func() float32 { return 0.6 }); got != 0 {
		t.Errorf("a pack that is off this time gave %d", got)
	}
}

// TestPurgatoryMines: the ore and the wounded heroes of the purgatory come
// from packs, and a gathered one comes back, drawn anew.
func TestPurgatoryMines(t *testing.T) {
	s := exclusiveServer(t, "")
	packs := map[uint32][2]uint32{5396: {4630, 5726}, 5933: {1454, 5727}, 5934: {1455, 1453}}
	mines := func(world int32) map[uint32][]*matter {
		out := map[uint32][]*matter{}
		st := s.rewardSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, m := range st.matters {
			if m.world == world && m.mine != nil && m.mine.pack != 0 && !m.gone {
				out[m.mine.pack] = append(out[m.mine.pack], m)
			}
		}
		return out
	}
	for _, world := range []int32{9, 52, 54} {
		s.ensureMines(world)
		got := mines(world)
		for pack, tids := range packs {
			if len(got[pack]) != 14 {
				t.Errorf("world %d: %d mines of pack %d, want 14", world, len(got[pack]), pack)
			}
			for _, m := range got[pack] {
				if m.mine.tid != tids[0] && m.mine.tid != tids[1] {
					t.Errorf("world %d: mine %d from pack %d", world, m.mine.tid, pack)
				}
			}
		}
	}
	if n := s.Stats()["mine.unknown"]; n != 0 {
		t.Errorf("%d unknown mines", n)
	}
	for pack, l := range mines(9) {
		m := l[0]
		t.Logf("pack %d: %d %+v refresh %v", pack, m.mine.tid, m.mine.t, m.mine.refresh)
		p := exclusivePlayer(s, 1000+int64(pack), 60, 9, m.x, m.y, m.z)
		m.mine.refresh = time.Second // mineRefreshMin holds
		gatherAt(s, p, m)
	}
	waitFor(t, "gathered", func() bool { return s.Stats()["mine.gathered"] == 3 })
	for pack, l := range mines(9) {
		if len(l) != 13 {
			t.Errorf("pack %d: %d mines after gathering", pack, len(l))
		}
	}
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		n := 0
		for _, l := range mines(9) {
			n += len(l)
		}
		if n == 42 {
			return
		}
	}
	t.Error("the gathered mines did not come back")
}

// TestPurgatoryQuests: quests 457-459 of the purgatory (the wounded heroes,
// gold, diamonds) go on with both mines of their pack.
func TestPurgatoryQuests(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	var mu sync.Mutex
	state := map[int32]uint8{}
	s := exclusiveServer(t, bin, func(s *Server) {
		orig := s.combat.link.onEv
		s.combat.link.onEv = func(e skillEvent) {
			if r := (&skillR{b: e.body}); e.op == 0x9E && r.i64() == 1006 {
				mu.Lock()
				for n := r.u16(); n > 0; n-- {
					id := r.i32()
					state[id] = r.u8()
				}
				mu.Unlock()
			}
			orig(e)
		}
	})
	quest := func(id int32) uint8 {
		s.askQuests(map[int64][]int32{1006: {id}})
		time.Sleep(60 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		return state[id]
	}
	p := exclusivePlayer(s, 1006, 60, 9, 0, 0, 0)
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > 0 })
	s.ensureMines(9)
	for id, pack := range map[int32]uint32{457: 5396, 458: 5933, 459: 5934} {
		s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(uint32(id)).i64(0).b, 0, 0, 0, 0, 0, 0)
		time.Sleep(200 * time.Millisecond)
		before := quest(id)
		if before&questHas == 0 {
			t.Errorf("quest %d not taken: state %d", id, before)
			continue
		}
		n := 0
		for ; n < 8 && quest(id) == before; n++ {
			var m *matter
			st := s.rewardSt()
			st.mu.Lock()
			for _, o := range st.matters {
				if o.world == 9 && o.mine != nil && o.mine.pack == pack && !o.gone {
					m = o
					break
				}
			}
			st.mu.Unlock()
			was, vars := s.Stats()["mine.gathered"], s.Stats()["s2c.task_var_data"]
			m.mine.t.timeMin, m.mine.t.timeMax = 0, 0
			gatherAt(s, p, m)
			waitFor(t, "gathered", func() bool { return s.Stats()["mine.gathered"] > was })
			time.Sleep(200 * time.Millisecond)
			t.Logf("quest %d: mine %d, state %d, %d task_var_data", id, m.mine.tid, quest(id), s.Stats()["s2c.task_var_data"]-vars)
		}
		if quest(id) == before {
			t.Errorf("quest %d does not go on after %d mines: state %d", id, n, before)
		}
	}
}
