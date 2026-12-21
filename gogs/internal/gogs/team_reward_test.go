package gogs

import (
	"sort"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestTeamRewardSkillhost (teams, stage 2): a level 30 warrior of a team kills
// monsters of world 2 (an open map: gs World::IsUniqueWorld). As in gs
// DropMananger::ReceiveExp / DispatchExp the team exp goes to the members
// within team_share_distance (60 m here), the same amount to members of the
// same level, nothing to a member far away or to a player out of the team; the
// drop belongs to members within reach. The last kill is on a map with a
// longer team_share_distance, reached through the world key mapping. Env as in TestCombatSkillhost.
func TestTeamRewardSkillhost(t *testing.T) {
	var mu sync.Mutex
	var skills []int64
	owners := map[int64]int{}
	const quest, questTid = 99, 50 // kill 10 of monster 50, not shared by a team
	kills := map[int64]int64{}     // role -> counter of the quest as the client was told
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		if m.Name == "task_var_data" {
			b, _ := m.Fields.Get("taskBase")
			n, _ := m.Fields.Get("notifySlotSetNum")
			base, _ := b.(gsproto.Obj)
			slot, ok := n.(gsproto.Obj)
			if id, _ := base.Int("id"); !ok || id != quest {
				return
			}
			num, _ := slot.Int("slotNum")
			mu.Lock()
			kills[actor] = num
			mu.Unlock()
			return
		}
		if m.Name != "skill_data" || actor != 3801 {
			return
		}
		v, _ := m.Fields.Get("items")
		mu.Lock()
		defer mu.Unlock()
		for _, it := range v.([]any) {
			if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
				skills = append(skills, id)
			}
		}
	}, func(e skillEvent) {
		if e.op != 0x8E {
			return
		}
		r := &skillR{b: e.body}
		r.i64() // npc
		owner := r.i64()
		mu.Lock()
		owners[owner]++
		mu.Unlock()
	})
	time.Sleep(2 * time.Second) // skillhost loads the gs data

	n := s.npcs
	n.mu.Lock()
	w := n.world(2)
	var mons []*NPC
	for _, o := range w.npcs {
		if e, _ := npcExp(o.cb.raw); e > 0 && o.TID == questTid && o.Level <= 30 && o.MaxHP > 0 && o.MaxHP <= 50000 && len(o.cb.raw) > 808 && le32(o.cb.raw, 804) != 0 {
			mons = append(mons, o)
		}
	}
	sort.Slice(mons, func(i, j int) bool { return mons[i].ID < mons[j].ID })
	if len(mons) > 2 {
		mons = mons[:2]
	}
	for _, o := range mons {
		o.mv.on = false
	}
	n.mu.Unlock()
	if len(mons) < 2 {
		t.Fatal("no two monsters in world 2")
	}

	const a, b, c, d, team = int64(3801), int64(3802), int64(3803), int64(3804), int64(88)
	mk := func(id int64) *Player {
		p := &Player{RoleID: id, Prof: 1, Level: 30, Exp: 5, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 30, Exp: 5}
		p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
		p.X, p.Y, p.Z = mons[0].X+1, mons[0].Y, mons[0].Z
		loaded := s.Stats()["task.loaded"]
		s.teamLogin(id, 0)
		s.world.add(p)
		s.world.markReady(p)
		s.refreshNPCs(p)
		s.combatEnter(p)
		s.teamEnter(p)
		waitFor(t, "player props", func() bool { c, ok := s.combat.actor(id); return ok && c.known && c.maxHP > 0 })
		waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > loaded })
		s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(quest).i64(0).b, 0, 0, 0, 0, 0, 0)
		return p
	}
	pa, pb, pc, pd := mk(a), mk(b), mk(c), mk(d)
	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: a, Roleid: a, Status: teamStatusCreate, MemberSize: 1})
	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: a, Roleid: b, Status: teamStatusJoin, MemberSize: 2})
	s.onTeamStatus(&uproto.TeamStatus{TeamID: team, LeaderID: a, Roleid: c, Status: teamStatusJoin, MemberSize: 3})
	waitFor(t, "skills", func() bool { mu.Lock(); defer mu.Unlock(); return len(skills) > 0 })
	mu.Lock()
	sk := append([]int64(nil), skills...)
	mu.Unlock()
	place := func(p *Player, x, y, z float32) {
		s.world.mu.Lock()
		p.X, p.Y, p.Z = x, y, z
		s.world.mu.Unlock()
		s.combat.sendPos(p.RoleID, 2, x, y, z, 0)
	}

	// The last monster dies in a world skillhost takes for map 117 (gs.conf type 2,
	// team_share_distance 200), as an instance copy: c, 100 m off, is within reach.
	last := len(mons) - 1
	gain := map[int64]int64{}
	for i, mon := range mons {
		far, reach := float32(300), i == last
		if reach {
			far = 100
			s.combat.link.send(0x18, (&skillW{}).i32(2).i32(117))
		}
		n.mu.Lock()
		mx, my, mz, monID := mon.X, mon.Y, mon.Z, mon.ID
		n.mu.Unlock()
		place(pa, mx+1, my, mz)
		place(pb, mx+5, my, mz)   // in the team, within reach, does nothing
		place(pc, mx+far, my, mz) // in the team, 300 m off: out of reach
		place(pd, mx+3, my, mz)   // out of the team, near
		s.refreshNPCs(pa)
		exp0 := map[int64]int64{}
		for _, p := range []*Player{pa, pb, pc, pd} {
			exp0[p.RoleID] = s.world.snap(p).Exp
		}
		before := s.Stats()["reward.exp"]
		s.handleCombatCmd(pa, "select_target", gsproto.Obj{{K: "id", V: monID}})
		dead := func() bool { return s.Stats()["combat.npc_dead"] > i }
		for end := time.Now().Add(60 * time.Second); time.Now().Before(end) && !dead(); {
			for _, id := range sk {
				s.handleCombatCmd(pa, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(id)}, {K: "target_id", V: monID},
					{K: "pos_x", V: mx}, {K: "pos_y", V: my}, {K: "pos_z", V: mz}, {K: "param", V: int8(0)}})
				time.Sleep(400 * time.Millisecond)
				if dead() {
					break
				}
			}
		}
		if !dead() {
			t.Fatalf("monster %d not dead, stats %v", monID, s.Stats())
		}
		waitFor(t, "team exp", func() bool { return s.Stats()["reward.exp"] >= before+2 })
		time.Sleep(300 * time.Millisecond)
		for _, p := range []*Player{pa, pb, pc, pd} {
			v := s.world.snap(p)
			if v.Level != 30 {
				t.Fatalf("player %d level %d: kills too big for the test", p.RoleID, v.Level)
			}
			gain[p.RoleID] = v.Exp - exp0[p.RoleID]
		}
		t.Logf("monster %d: exp gained a %d b %d c %d d %d", monID, gain[a], gain[b], gain[c], gain[d])
		if gain[a] <= 0 || gain[a] != gain[b] {
			t.Fatalf("team exp: a %d b %d (want the same, > 0)", gain[a], gain[b])
		}
		if reach != (gain[c] == gain[a]) || (!reach && gain[c] != 0) || gain[d] != 0 {
			t.Fatalf("exp by reach %v: c %d, out of the team: d %d", reach, gain[c], gain[d])
		}
		mu.Lock()
		t.Logf("drop events so far by owner %v", owners)
		if owners[d] != 0 || (!reach && owners[c] != 0) {
			t.Errorf("drop owners %v (want members within reach)", owners)
		}
		// a quest without the team flag counts only for the one with the most damage
		if kills[a] != int64(i+1) || kills[b] != 0 || kills[c] != 0 || kills[d] != 0 {
			t.Errorf("quest %d counters %v (want %d for a only)", quest, kills, i+1)
		}
		mu.Unlock()
	}
}
