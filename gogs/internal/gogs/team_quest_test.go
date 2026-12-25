package gogs

import (
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// questCounts is the counters of the quests as the clients were told.
type questCounts struct {
	mu sync.Mutex
	m  map[int64]map[int64]int64 // role -> quest -> counter
}

func (c *questCounts) onPkt(actor int64, m *gsproto.Msg) {
	if m.Name != "task_var_data" {
		return
	}
	b, _ := m.Fields.Get("taskBase")
	n, _ := m.Fields.Get("notifySlotSetNum")
	base, _ := b.(gsproto.Obj)
	slot, ok := n.(gsproto.Obj)
	if !ok {
		return
	}
	id, _ := base.Int("id")
	num, _ := slot.Int("slotNum")
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[int64]map[int64]int64{}
	}
	if c.m[actor] == nil {
		c.m[actor] = map[int64]int64{}
	}
	c.m[actor][id] = num
}

func (c *questCounts) of(role, quest int64) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[role][quest]
}

// TestTeamQuestSkillhost (teams, stage 3): libtask sees the team of a player.
// Quest 318 (kill 5 of monster 45, shared by the team): alone the own kill
// counts, in a team only the team event does. Quest 1912 (gather mine 8825
// twice, shared by the team; for a married role in world 8): what a member
// gathers counts for the members within reach, once for the miner. Env as in
// TestCombatSkillhost.
func TestTeamQuestSkillhost(t *testing.T) {
	const killQuest, killTid, mineQuest, mineTid = 318, 45, 1912, 8825
	var counts questCounts
	s := startSkillhostTest(t, counts.onPkt, nil)
	time.Sleep(2 * time.Second) // skillhost loads the gs data and the quests

	const a, b, c, team = int64(3901), int64(3902), int64(3903), int64(89)
	mk := func(id int64, x float32) *Player {
		p := &Player{RoleID: id, Prof: 1, Level: 60, WorldTid: 8, X: x, Z: 100, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60}
		p.info.MarryStatus = 3 // married
		p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
		loaded := s.Stats()["task.loaded"]
		s.teamLogin(id, 0)
		s.world.add(p)
		s.world.markReady(p)
		s.combatEnter(p)
		waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > loaded })
		for _, q := range []uint32{killQuest, mineQuest} {
			s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(q).i64(0).b, 0, 0, 0, 0, 0, 0)
		}
		return p
	}
	pa, pb, pc := mk(a, 100), mk(b, 110), mk(c, 400) // c: out of reach (60 m)
	check := func(what string, quest int64, want ...int64) {
		t.Helper()
		time.Sleep(300 * time.Millisecond)
		for i, p := range []*Player{pa, pb, pc} {
			if got := counts.of(p.RoleID, quest); got != want[i] {
				t.Fatalf("%s: quest %d of %d counts %d, want %d", what, quest, p.RoleID, got, want[i])
			}
		}
	}
	kill := func(p *Player, ev uint8) { s.taskEvent(p, ev, (&skillW{}).u32(killTid).u32(60).b) }
	const tevTeamKill = 15 // tasks.h TEV_TEAM_KILL, skillhost's own event

	check("start", killQuest, 0, 0, 0)
	kill(pa, tevKill)
	check("alone", killQuest, 1, 0, 0)
	kill(pa, tevTeamKill)
	check("alone, a team event", killQuest, 1, 0, 0)
	s.taskEvent(pa, tevMining, (&skillW{}).u32(mineTid).b)
	check("gathered alone", mineQuest, 1, 0, 0)

	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: a, Roleid: a, Status: teamStatusCreate, MemberSize: 1})
	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: a, Roleid: b, Status: teamStatusJoin, MemberSize: 2})
	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: a, Roleid: c, Status: teamStatusJoin, MemberSize: 3})
	kill(pa, tevTeamKill)
	kill(pb, tevTeamKill)
	check("in the team", killQuest, 2, 1, 0)
	kill(pa, tevKill)
	check("in the team, an own event", killQuest, 2, 1, 0)
	s.taskEvent(pa, tevMining, (&skillW{}).u32(mineTid).b)
	check("gathered by a member", mineQuest, 2, 1, 0)

	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: a, Roleid: b, Status: teamStatusLeave, MemberSize: 2})
	s.taskEvent(pb, tevMining, (&skillW{}).u32(mineTid).b)
	check("b gathered out of the team", mineQuest, 2, 2, 0)
}
