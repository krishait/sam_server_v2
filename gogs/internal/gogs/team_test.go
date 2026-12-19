package gogs

import (
	"encoding/binary"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// testCtrlCollect gives the line a ctrl link whose GTeamMemberInfo messages
// the test reads.
func testCtrlCollect(t *testing.T, s *Server) func() []uproto.GTeamMemberInfo {
	t.Helper()
	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
	l := newLink("ctrl", "", nil, nil)
	l.conn = c1
	l.up.Store(true)
	s.ctrl = l
	var mu sync.Mutex
	var got []uproto.GTeamMemberInfo
	go func() {
		var buf []byte
		tmp := make([]byte, 65536)
		for {
			n, err := c2.Read(tmp)
			if err != nil {
				return
			}
			buf = append(buf, tmp[:n]...)
			for {
				typeID, payload, used, ok, err := gnet.PeekFrame(buf, maxFrame)
				if err != nil || !ok {
					break
				}
				buf = buf[used:]
				if typeID != uproto.TypeGTeamMemberInfo {
					continue
				}
				var m uproto.GTeamMemberInfo
				if m.Decode(gnet.NewReader(payload)) == nil {
					mu.Lock()
					got = append(got, m)
					mu.Unlock()
				}
			}
		}
	}()
	return func() []uproto.GTeamMemberInfo {
		mu.Lock()
		defer mu.Unlock()
		out := got
		got = nil
		return out
	}
}

// TestTeamSkillhost: ctrl's TeamStatus puts two players of the line in a
// team: the state bits (0x10000 in team, 0x20000 leader) in self_info /
// player_info, player_in_team to them and the players around, the leader
// passing; GTeamMemberInfo goes to ctrl when a member joins and when its
// data changes (not every second when nothing changed); teammate_pos answers;
// the team skill 769 (self + team, libskill TeamEnchant) gives the caster and
// the mate its buffs 4763 / 4764, not a player near who is not in the team;
// dismiss clears it all.
func TestTeamSkillhost(t *testing.T) {
	s := startSkillhostTest(t, nil, nil)
	take := testGateCollect(t, s)
	ctrlMsgs := testCtrlCollect(t, s)
	const a, b, c, team = int64(3701), int64(3702), int64(3703), int64(77)
	mk := func(id int64, x float32, skills []byte) *Player {
		p := &Player{RoleID: id, Prof: 1, Level: 60, WorldTid: 2, X: x, Z: 100, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60, SkillData: skills}
		s.teamLogin(id, 0)
		s.world.add(p)
		s.world.markReady(p)
		s.combatEnter(p)
		s.teamEnter(p)
		waitFor(t, "player props", func() bool { c, ok := s.combat.actor(id); return ok && c.known && c.maxHP > 0 })
		return p
	}
	pa := mk(a, 100, []byte{2, 1, 0, 769 & 0xff, 769 >> 8, 1})
	pb := mk(b, 102, nil)
	pc := mk(c, 101, nil) // near, not in the team
	s.applyDiff(pa, s.world.move(pa, 2, 100, 0, 100, 0), nil)
	s.applyDiff(pb, s.world.move(pb, 2, 102, 0, 100, 0), nil)
	s.applyDiff(pc, s.world.move(pc, 2, 101, 0, 100, 0), nil)
	var mu sync.Mutex
	var msgs []gateMsg
	drain := func() {
		g := take()
		mu.Lock()
		msgs = append(msgs, g...)
		mu.Unlock()
	}
	seen := func(to int64, name string, ok func(gsproto.Obj) bool) bool {
		drain()
		mu.Lock()
		defer mu.Unlock()
		for _, g := range msgs {
			if g.role == to && g.m.Name == name && (ok == nil || ok(g.m.Fields)) {
				return true
			}
		}
		return false
	}
	inTeam := func(id int64, v int64) func(gsproto.Obj) bool {
		return func(f gsproto.Obj) bool {
			i, _ := f.Int("id")
			st, _ := f.Int("state")
			return i == id && st == v
		}
	}
	buffOf := func(id int64, buff int64) bool { // skillhost buffs of the actor (object_buff_notify)
		drain()
		mu.Lock()
		defer mu.Unlock()
		for _, g := range msgs {
			if g.m.Name != "object_buff_notify" {
				continue
			}
			if i, _ := g.m.Fields.Int("id"); i != id {
				continue
			}
			v, _ := g.m.Fields.Get("buffList")
			l, _ := v.([]any)
			for _, e := range l {
				if x, ok := e.(gsproto.Obj).Int("buff"); ok && x == buff {
					return true
				}
			}
		}
		return false
	}
	cast769 := func() { // 15 s cooldown: once
		s.handleCombatCmd(pa, "select_target", gsproto.Obj{{K: "id", V: a}})
		s.handleCombatCmd(pa, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(769)}, {K: "target_id", V: a},
			{K: "pos_x", V: float32(100)}, {K: "pos_y", V: float32(0)}, {K: "pos_z", V: float32(100)}, {K: "param", V: int8(0)}})
	}

	// a creates the team, b joins
	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: a, Roleid: a, Status: teamStatusCreate, MemberSize: 1})
	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: a, Roleid: b, Status: teamStatusJoin, MemberSize: 2})
	waitFor(t, "player_in_team leader to b", func() bool { return seen(b, "player_in_team", inTeam(a, 2)) })
	waitFor(t, "player_in_team member to a", func() bool { return seen(a, "player_in_team", inTeam(b, 1)) })
	waitFor(t, "player_in_team to self", func() bool { return seen(a, "player_in_team", inTeam(a, 2)) })
	if st, _ := s.selfState(pa)["state"].(uint64); st&(stateTeam|stateTeamLeader) != stateTeam|stateTeamLeader {
		t.Fatalf("leader state %x", st)
	}
	if st, _ := s.selfState(pb)["state"].(uint64); st&(stateTeam|stateTeamLeader) != stateTeam {
		t.Fatalf("member state %x", st)
	}

	// member info to ctrl: at the join, then only on a change
	s.teamTick()
	waitFor(t, "GTeamMemberInfo of both", func() bool {
		got := map[int64]bool{}
		for _, m := range ctrlMsgs() {
			if m.TeamID == team && m.Info.MaxHP > 0 && m.Info.WorldTid == 2 {
				got[m.Roleid] = true
			}
		}
		return got[a] && got[b]
	})
	s.teamTick()
	time.Sleep(100 * time.Millisecond)
	if l := ctrlMsgs(); len(l) != 0 {
		t.Fatalf("GTeamMemberInfo without a change: %+v", l)
	}
	s.applyDiff(pb, s.world.move(pb, 2, 104, 0, 100, 0), nil)
	s.teamTick()
	waitFor(t, "GTeamMemberInfo after a move", func() bool {
		for _, m := range ctrlMsgs() {
			if m.Roleid == b && m.Info.PosX == 104 {
				return true
			}
		}
		return false
	})

	// teammate_pos
	req := []byte{47, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	binary.LittleEndian.PutUint64(req[4:], uint64(b))
	s.handleTeamCmd(pa, "team_get_teammate_pos", req)
	waitFor(t, "teammate_pos", func() bool {
		return seen(a, "teammate_pos", func(f gsproto.Obj) bool {
			id, _ := f.Int("id")
			tm, _ := f.Int("team_id")
			return id == b && tm == team && fval(f, "x") == 104
		})
	})

	// the team skill reaches the mate and the caster (icons 668 / 669 of
	// buffs 4763 / 4764), not the player out of the team
	cast769()
	waitFor(t, "team buff on the mate", func() bool { return buffOf(b, 668) && buffOf(b, 669) })
	if !buffOf(a, 668) {
		t.Fatal("team buff not on the caster")
	}
	if buffOf(c, 668) || buffOf(c, 669) {
		t.Fatal("team skill reached a player out of the team")
	}

	// the leader passes to b
	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: b, Roleid: b, Status: teamStatusAbdicate, MemberSize: 2})
	waitFor(t, "new leader shown", func() bool { return seen(a, "player_in_team", inTeam(b, 2)) })
	waitFor(t, "old leader shown", func() bool { return seen(b, "player_in_team", inTeam(a, 1)) })

	// dismiss
	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, Status: teamStatusDismiss})
	waitFor(t, "out of team shown", func() bool { return seen(b, "player_in_team", inTeam(a, 0)) })
	if s.teamOf(a) != 0 || s.teamOf(b) != 0 || s.teamBits(b) != 0 {
		t.Fatal("team kept after dismiss")
	}
	s.leave(a)
	s.leave(b)
	s.leave(c)
}

// TestTeamSurveySkillhost (TEAM_SURVEY=1, GOGS_SKILLHOST_V=1): two players of
// each profession in one team cast every skill of the profession on
// themselves (the warrior also the 13 player skills whose perform has affect
// type 3, self + team: 71 262 331 710-712 739 769-771 810 856 862);
// skillhost logs "TeamEnchant skill N -> k members" for the team skills
// (libskill P_SelfBall: affect 2 teammates, 3 self and teammates).
func TestTeamSurveySkillhost(t *testing.T) {
	if os.Getenv("TEAM_SURVEY") == "" {
		t.Skip("TEAM_SURVEY not set (a survey, a few minutes)")
	}
	var mu sync.Mutex
	var skills []int64
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		if m.Name != "skill_data" {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		v, _ := m.Fields.Get("items")
		skills = skills[:0]
		for _, it := range v.([]any) {
			if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
				skills = append(skills, id)
			}
		}
	}, nil)
	for prof := 1; prof <= 6; prof++ {
		id, mate := int64(2100+prof), int64(2200+prof)
		team := int64(900 + prof)
		var p *Player
		for _, r := range []int64{mate, id} {
			o := &Player{RoleID: r, Prof: uint8(prof), Level: 60, WorldTid: 2, X: 100, Y: 0, Z: 100, info: &roleData{}, visible: map[int64]bool{}}
			o.info.Detail = uproto.RoleDetail{Prof: uint8(prof), Level: 60}
			if r == id && prof == 1 { // the skills with a self + team perform (affect 3)
				ids := []int{71, 262, 331, 710, 711, 712, 739, 769, 770, 771, 810, 856, 862}
				b := []byte{2, byte(len(ids)), 0}
				for _, v := range ids {
					b = append(b, byte(v), byte(v>>8), 1)
				}
				o.info.Detail.SkillData = b
			}
			s.teamLogin(r, team)
			mu.Lock()
			skills = nil
			mu.Unlock()
			s.world.add(o)
			s.world.markReady(o)
			s.combatEnter(o)
			waitFor(t, "skill_data", func() bool { mu.Lock(); defer mu.Unlock(); return len(skills) > 0 })
			p = o
		}
		s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: id, Roleid: id, Status: teamStatusCreate})
		mu.Lock()
		sk := append([]int64(nil), skills...)
		mu.Unlock()
		for _, sid := range sk {
			s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: id}})
			s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(sid)}, {K: "target_id", V: id},
				{K: "pos_x", V: float32(100)}, {K: "pos_y", V: float32(0)}, {K: "pos_z", V: float32(100)}, {K: "param", V: int8(0)}})
			time.Sleep(1200 * time.Millisecond)
		}
	}
}
