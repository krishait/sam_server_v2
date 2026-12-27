package gogs

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestHugFlowers: the quests "strong ties". A pair in a hug looks for lilies: a
// lily (exclusive.go: made for the carried one) sees them, dies, leaves another
// one behind, and that one gives both a mark (skills 827, 867, 1184 -> buffs
// 432, 470, 624); two or three marks are the quest. skillhost must know where
// the carried one is, else the skill finds nobody.
func TestHugFlowers(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	s := exclusiveServer(t, bin)
	s.startNPCMoves()
	t.Cleanup(s.stopNPCMoves)
	sent := gateCmds(t, s)
	ended := map[int]bool{}
	// run: the pair does its quests at a spot; every lily is of type tid
	run := func(a, b *Player, tid uint32, spot place, quests ...uint32) {
		for _, p := range []*Player{a, b} {
			s.world.move(p, spot.world, spot.x, spot.y, spot.z, 0)
			s.combatMoved(p)
		}
		if x, y := s.hugInvite(a, b.RoleID), s.hugAnswer(b, a.RoleID, 0); x != 0 || y != 0 || !s.carried(b.RoleID) {
			t.Errorf("hug: %d, %d", x, y)
			return
		}
		time.Sleep(1200 * time.Millisecond) // the quests learn of the hug and the region
		s.regionBeat()
		time.Sleep(1200 * time.Millisecond)
		for i, q := range quests {
			s.taskEventNPC([]*Player{a, b}[i%2], tevCheckDeliver, (&skillW{}).u32(q).i64(0).b, 0, 0, 0, 0, 0, 0)
		}
		for end := time.Now().Add(45 * time.Second); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
			to := spot
			s.npcs.mu.Lock()
			for _, o := range s.npcs.world(spot.world).npcs {
				if o.TID == tid && o.owner == b.RoleID {
					to = place{spot.world, o.X, o.Y, o.Z, 0}
				}
			}
			s.npcs.mu.Unlock()
			s.world.move(a, to.world, to.x, to.y, to.z, 0) // as player_move does
			s.bindFollow(a, map[string]any{"id": a.RoleID})
			s.refreshNPCs(a)
			s.combatMoved(a)
			{
				n := 0
				for _, c := range sent(116) { // task_var_data
					str := fmt.Sprint(c.f)
					for _, q := range []int{1008, 1099} {
						if strings.HasPrefix(str, fmt.Sprintf("[{taskBase [{reason 6} {id %d}]", q)) && strings.Contains(str, "{state 3}") {
							ended[q] = true
						}
					}
				}
				for _, q := range quests {
					if ended[int(q)] {
						n++
					}
				}
				if n == len(quests) {
					return
				}
			}
		}
		t.Errorf("quests %v not done, buffs %v", quests, s.Stats()["s2c.object_buff_notify"])
	}
	pair := func(id int64) (a, b *Player) {
		a, b = exclusivePlayer(s, id, 60, 4, 0, 14.6, 40), exclusivePlayer(s, id+1, 60, 4, 0, 14.6, 40)
		for _, p := range []*Player{a, b} {
			p.info.MarryStatus = 3
			before := s.Stats()["task.loaded"]
			s.combatEnter(p)
			waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > before })
		}
		return a, b
	}
	a, b := pair(1001)
	time.Sleep(time.Second)
	run(a, b, 6317, place{4, -1, 14.7, 40, 0}, 1008, 1099)
}
