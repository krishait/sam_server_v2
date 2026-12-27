package gogs

import (
	"encoding/binary"
	"os"
	"sync"
	"testing"

	"samnet/internal/gsproto"
)

// questsFinished marks quests as finished in the quest data of a role: a bit
// map of 2000 bytes (libtask FinishedTaskList, two bits for each id: done, successful) in front of
// the finish counters. It ends with the longest run of zeros of the data.
func questsFinished(data []byte, ids ...int) []byte {
	b := append([]byte(nil), data...)
	end, longest, run := 0, 0, 0
	for i, c := range b {
		if c == 0 {
			run++
			continue
		}
		if run > longest {
			longest, end = run, i
		}
		run = 0
	}
	if end < 2000 {
		return nil
	}
	for _, id := range ids {
		bit := 2 * (id - 1)
		b[end-2000+bit/8] |= 3 << (bit % 8)
	}
	return b
}

// TestTreasureMap: the treasure map (quest 386) draws its point by the rank of
// the hero (reputation 62, TaskInterface::GetAdventureLevel). Without the rank
// every map of the day was at the first point.
func TestTreasureMap(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	var mu sync.Mutex
	var points []int64 // the targets of quest 386, as the client is told
	s := exclusiveServer(t, bin, func(s *Server) {
		orig := s.combat.link.onEv
		s.combat.link.onEv = func(e skillEvent) {
			if e.op == 0x82 {
				r := &skillR{b: e.body}
				r.u8()
				r.i64()
				b := r.bytes(int(r.u32()))
				// u8 reason 2 (new), u32 quest, i32 time, u8 quality, u32 n, u32 targets
				if m := s.spec.Decode(gsproto.S2C, b); m.Name == "task_var_data" && len(b) == 20 &&
					b[2] == 2 && binary.LittleEndian.Uint32(b[3:]) == 386 {
					mu.Lock()
					points = append(points, int64(binary.LittleEndian.Uint32(b[16:])))
					mu.Unlock()
				}
			}
			orig(e)
		}
	})
	enter := func(p *Player) {
		t.Helper()
		before := s.Stats()["task.loaded"]
		s.combatEnter(p)
		waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > before })
	}
	saved := func(role int64) (b []byte) {
		st := s.taskSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		if tr := st.roles[role]; tr != nil && tr.changed {
			b = append(b, tr.data...)
		}
		return b
	}
	p := exclusivePlayer(s, 1002, 65, 1, -31, -8.5, 40)
	enter(p)
	waitFor(t, "quest data", func() bool { return len(saved(1002)) > 2000 })

	// quest 288 gives the second rank and opens the map
	data := questsFinished(saved(1002), 264, 288)
	draw := func(role int64, rank uint32) (point int64) {
		t.Helper()
		mu.Lock()
		points = nil
		mu.Unlock()
		p := exclusivePlayer(s, role, 65, 1, -31, -8.5, 40)
		p.info.Detail.ReputationData = make([]byte, 264)
		binary.LittleEndian.PutUint32(p.info.Detail.ReputationData[62*4:], rank)
		p.info.Task.TaskData = data
		enter(p) // the quest is taken by itself
		waitFor(t, "the map", func() bool {
			mu.Lock()
			defer mu.Unlock()
			if len(points) == 0 {
				return false
			}
			point = points[0]
			return true
		})
		s.world.remove(role)
		s.combatLeave(role)
		return point
	}
	got := map[int64]bool{}
	for i := range int64(8) {
		got[draw(1003+i, 2)] = true
	}
	if len(got) < 3 {
		t.Errorf("points of the second rank: %v, want different ones", got)
	}
	if n := draw(1020, 0); n != 0 {
		t.Errorf("point %d without a rank", n)
	}
}
