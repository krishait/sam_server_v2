package ctrl

import (
	"math/bits"
	"sort"
	"time"

	"samnet/internal/uproto"
)

// central_arena_match.go: who meets whom on the team arena (ArenaInstance of
// the original central ctrl).
//
// The home ctrl registers a team with the pool of its score (arenaPool), one
// pool for every score from 97 to 384. There are 7 steps of pools: who has
// waited long enough in a pool goes into the pool of the next step too, with a
// wider range of scores, and stays in the old one (OnHeartBeat, OnMoveToNext).
// After 7 minutes everybody meets everybody.
//
// Here a team stays in the queue of its first pool, the pools it has reached
// follow from the time it waits.
//
// A match takes two ready-made teams at most, one for each side
// (TestTeamMember), single players fill the rest; the sides are made so that
// the sums of their scores are as near as possible (WaitTeamSuccess).

var (
	arenaStepSecs = [...]int{20, 30, 40, 60, 90, 180}    // GetThreshold: seconds in the pool of step 0..5
	arenaStepSize = [...]int32{1, 2, 6, 18, 36, 72, 288} // GetStepSize: scores in one pool
)

// arenaStep is the widest step a team has reached.
func arenaStep(waited time.Duration) int {
	for step, s := range arenaStepSecs {
		if waited -= time.Duration(s) * time.Second; waited <= 0 {
			return step
		}
	}
	return len(arenaStepSize) - 1
}

// arenaMatchTeams picks the teams of a match for need players (both sides)
// from all waiting ones: the narrowest step first, who waits longest first.
func arenaMatchTeams(teams []*crossRegTeam, need int, now time.Time) []*crossRegTeam {
	teams = append([]*crossRegTeam(nil), teams...)
	sort.SliceStable(teams, func(i, j int) bool { return teams[i].joined.Before(teams[j].joined) })
	for step, size := range arenaStepSize {
		pools := map[int32][]*crossRegTeam{}
		for _, t := range teams {
			if arenaStep(now.Sub(t.joined)) >= step {
				pool := (t.key.PoolID - 1) / size
				pools[pool] = append(pools[pool], t)
			}
		}
		for _, t := range teams { // the pools in the order of the waiting time
			pool := (t.key.PoolID - 1) / size
			if picked := arenaPoolMatch(pools[pool], need); picked != nil {
				return picked
			}
			delete(pools, pool)
		}
	}
	return nil
}

// arenaPoolMatch is TryConstructTeam: every team in turn is the first one, the
// others join it if they fit.
func arenaPoolMatch(list []*crossRegTeam, need int) []*crossRegTeam {
	for i := range list {
		var picked []*crossRegTeam
		n, ready := 0, 0
		for _, t := range list[i:] {
			k := len(t.members)
			if n+k > need || k > need/2 || k > 1 && ready == 2 {
				continue
			}
			if k > 1 {
				ready++
			}
			picked = append(picked, t)
			if n += k; n == need {
				return picked
			}
		}
	}
	return nil
}

// arenaSides splits the picked teams into the two sides.
func arenaSides(teams []*crossRegTeam) (sides [2][]uproto.PlatformMemberInfo) {
	total, all := 0, 0
	score := make([]int, len(teams))
	for i, t := range teams {
		for _, mem := range t.members {
			score[i] += int(mem.Score)
		}
		total += score[i]
		all += len(t.members)
	}
	best, bestDiff := uint(0), -1
	for set := uint(1); set < 1<<len(teams); set++ {
		n, sum := 0, 0
		for i, t := range teams {
			if set>>i&1 != 0 {
				n += len(t.members)
				sum += score[i]
			}
		}
		if n != all/2 {
			continue
		}
		diff := 2*sum - total
		if diff < 0 {
			diff = -diff
		}
		if bestDiff < 0 || diff < bestDiff || diff == bestDiff && bits.TrailingZeros(set) < bits.TrailingZeros(best) {
			best, bestDiff = set, diff
		}
	}
	for i, t := range teams {
		side := 1
		if best>>i&1 != 0 {
			side = 0
		}
		sides[side] = append(sides[side], t.members...)
	}
	return sides
}

// crossRegArenaPickLocked picks a match from the queues of an arena, nil:
// nobody fits yet. Caller holds m.mu.
func (m *PlatformManager) crossRegArenaPickLocked(tid int32, need int) []*crossRegTeam {
	var all []*crossRegTeam
	for key, list := range m.creg.queues {
		if key.PlatformType == PlatformTypeArena && key.TID == tid {
			all = append(all, list...)
		}
	}
	return arenaMatchTeams(all, need, m.creg.clock())
}

// crossRegArenaWatchLocked tries again every second while somebody waits: the
// pools grow with the time (ArenaInstance::OnHeartBeat). Caller holds m.mu.
func (m *PlatformManager) crossRegArenaWatchLocked(tid int32) {
	if m.creg.watch[tid] {
		return
	}
	for key := range m.creg.queues {
		if key.PlatformType != PlatformTypeArena || key.TID != tid {
			continue
		}
		m.creg.watch[tid] = true
		time.AfterFunc(time.Second, func() {
			m.mu.Lock()
			delete(m.creg.watch, tid)
			m.mu.Unlock()
			m.crossRegTryMatch(crossRegKey{PlatformType: PlatformTypeArena, TID: tid})
		})
		return
	}
}
