package ctrl

import (
	"testing"
	"time"

	"samnet/internal/uproto"
)

// TestArenaMatch: who meets whom, and the sides.
func TestArenaMatch(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 30, 0, 0, time.Local)
	id := int64(0)
	team := func(score, n, waited int) *crossRegTeam {
		x := &crossRegTeam{key: crossRegKey{PlatformTypeArena, 4301, arenaPool(int32(score))}, joined: now.Add(-time.Duration(waited) * time.Second)}
		for ; n > 0; n-- {
			id++
			x.members = append(x.members, uproto.PlatformMemberInfo{Roleid: id, Score: int32(score)})
		}
		return x
	}
	for _, c := range []struct {
		name string
		need int
		l    []*crossRegTeam
		want int // teams of the match
	}{
		{"the same score at once", 2, []*crossRegTeam{team(216, 1, 0), team(216, 1, 0)}, 2},
		{"a near score has to wait", 2, []*crossRegTeam{team(215, 1, 89), team(217, 1, 89)}, 0},
		{"18 scores after 90 s", 2, []*crossRegTeam{team(209, 1, 91), team(217, 1, 91)}, 2},
		{"both have to wait", 2, []*crossRegTeam{team(209, 1, 300), team(217, 1, 0)}, 0},
		{"everybody after 420 s", 2, []*crossRegTeam{team(100, 1, 421), team(380, 1, 421)}, 2},
		{"not before", 2, []*crossRegTeam{team(100, 1, 419), team(380, 1, 419)}, 0},
		{"five are not enough", 6, []*crossRegTeam{team(216, 3, 0), team(216, 2, 0)}, 0},
		{"two teams", 6, []*crossRegTeam{team(216, 3, 0), team(216, 3, 0)}, 2},
		{"three teams of two never", 6, []*crossRegTeam{team(216, 2, 0), team(216, 2, 0), team(216, 2, 0)}, 0},
		{"teams and single players", 6, []*crossRegTeam{team(216, 2, 0), team(216, 2, 0), team(216, 2, 0), team(216, 1, 0), team(216, 1, 0)}, 4},
	} {
		if got := arenaMatchTeams(c.l, c.need, now); len(got) != c.want {
			t.Errorf("%s: %d teams, want %d", c.name, len(got), c.want)
		} else if len(got) > 0 {
			s := arenaSides(got)
			if len(s[0]) != c.need/2 || len(s[1]) != c.need/2 {
				t.Errorf("%s: sides of %d and %d", c.name, len(s[0]), len(s[1]))
			}
		}
	}
	// the teams of two are split, the single players make it even
	l := []*crossRegTeam{team(220, 2, 0), team(200, 2, 0), team(230, 1, 0), team(190, 1, 0)}
	s := arenaSides(l)
	sum := func(l []uproto.PlatformMemberInfo) (n int32) {
		for _, m := range l {
			n += m.Score
		}
		return n
	}
	if s[0][0].Roleid != l[0].members[0].Roleid || s[0][1].Roleid != l[0].members[1].Roleid || sum(s[0]) != 630 || sum(s[1]) != 630 {
		t.Errorf("sides %v and %v", s[0], s[1])
	}
}
