package gogs

import (
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// questUnitsOf lists the units that quests made on a map.
func questUnitsOf(s *Server, world int32) (out []*NPC) {
	s.npcs.mu.Lock()
	defer s.npcs.mu.Unlock()
	for _, o := range s.npcs.world(world).npcs {
		if o.unit != 0 {
			out = append(out, o)
		}
	}
	return
}

// TestQuestMonsters: whose a monster is that a quest calls, its level, and when
// it goes.
func TestQuestMonsters(t *testing.T) {
	s := exclusiveServer(t, "")
	n := s.npcs
	s.teamLogin(1, 77)
	s.teamLogin(2, 77)
	a, b, c := exclusivePlayer(s, 1, 60, 2, 600, 0, 600), exclusivePlayer(s, 2, 60, 2, 600, 0, 600), exclusivePlayer(s, 3, 60, 2, 600, 0, 600)
	a.info.LeagueId, c.info.LeagueId = 5, 5
	beat := func() []int64 {
		people := s.aiPeople()
		n.mu.Lock()
		n.ext.people = people
		n.mu.Unlock()
		return n.aiTick(people, time.Now()).unsummon
	}
	beat()
	one := func(pack uint32, unit int64) *NPC {
		t.Helper()
		s.questSummon(a, pack, nil, 0, unit)
		l := questUnitsOf(s, 2)
		if len(l) != 1 {
			t.Fatalf("pack %d: %d units", pack, len(l))
		}
		return l[0]
	}
	aggro := func(o *NPC) (out [3]bool) {
		n.mu.Lock()
		defer n.mu.Unlock()
		for i, p := range []*Player{a, b, c} {
			out[i] = n.addAggro(o, p.RoleID, 5, time.Now())
		}
		return
	}

	o := one(5991, 11) // quest 888: the boss of a treasure, for the team, 120 s
	if o.call == nil || o.sm != nil || o.Level != 60 || o.MaxHP < 100000 || o.noHit || time.Until(o.until) < 115*time.Second {
		t.Fatalf("boss level %d hp %d call %+v until %v", o.Level, o.MaxHP, o.call, o.until)
	}
	if m := npcInfo(o); m["idSummonedMaster"] != int64(1) || m["idSummonedTeam"] != int64(77) || m["idSummonedLeague"] != int64(0) ||
		m["tidSummonPack"] != int32(5991) || m["state"].(uint64)&stateSummon == 0 {
		t.Errorf("npc info %v", m)
	}
	if got := aggro(o); got != [3]bool{true, true, false} {
		t.Errorf("fights caller, team, others: %v", got)
	}
	for i := range int64(10) { // category 10 holds 10
		s.questSummon(a, 6049, nil, 0, 12+100*(i/5))
	}
	if l := questUnitsOf(s, 2); len(l) != 10 || slices.Contains(l, o) {
		t.Errorf("%d bosses, the first one is still there: %v", len(l), slices.Contains(l, o))
	}
	s.questUnsummon([]int64{0, 112})
	if l := questUnitsOf(s, 2); len(l) != 5 {
		t.Errorf("%d bosses left, not 5", len(l))
	}
	s.questUnsummon([]int64{12})
	if l := questUnitsOf(s, 2); len(l) != 0 {
		t.Errorf("%d units after the end of the quest", len(l))
	}

	o = one(7219, 13) // quest 1649: the boss of the guild
	if m := npcInfo(o); m["idSummonedLeague"] != int64(5) || m["idSummonedTeam"] != int64(0) {
		t.Errorf("npc info of the guild boss %v", m)
	}
	if got := aggro(o); got != [3]bool{true, false, true} {
		t.Errorf("fights caller, team, guild: %v", got)
	}
	s.questUnsummon([]int64{13})

	o = one(955, 14) // quest 527: for everybody, stays only as long as the caller
	if got := aggro(o); got != [3]bool{true, true, true} {
		t.Errorf("fights caller, team, others: %v", got)
	}
	if d := dist2D(o.X, o.Z, 600, 600); d > 20 {
		t.Errorf("%.1f m from the player", d)
	}
	if l := beat(); len(l) != 0 {
		t.Errorf("gone while the caller is there: %v", l)
	}
	s.world.move(a, 3, 600, 0, 600, 0)
	if l := beat(); len(l) != 1 || l[0] != o.ID {
		t.Errorf("gone with the caller: %v", l)
	}
}

// TestQuestUnitsSkillhost: real quests of tasks.bytes call their companions and
// monsters.
func TestQuestUnitsSkillhost(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	var book skillBook
	var quest atomic.Int32 // the state of quest 1202
	quest.Store(questHas)
	s := exclusiveServer(t, bin, book.hook, func(s *Server) {
		orig := s.combat.link.onEv
		s.combat.link.onEv = func(e skillEvent) {
			if r := (&skillR{b: e.body}); e.op == 0x9E && r.i64() == 1003 && r.u16() == 1 && r.i32() == 1202 {
				quest.Store(int32(r.u8()))
			}
			orig(e)
		}
	})
	frames := ctrlFrames(t, s)
	n := s.npcs
	stop := make(chan struct{})
	defer close(stop)
	s.startNPCAI(stop)
	enter := func(p *Player) {
		t.Helper()
		before := s.Stats()["task.loaded"]
		s.combatEnter(p)
		waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > before })
		waitFor(t, "player props", func() bool { a, ok := s.combat.actor(p.RoleID); return ok && a.known && a.maxHP > 0 })
		time.Sleep(300 * time.Millisecond)
	}
	take := func(p *Player, quest uint32) {
		s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(quest).i64(0).b, 0, 0, 0, 0, 0, 0)
	}
	place := func(o *NPC) (x, z float32) {
		n.mu.Lock()
		defer n.mu.Unlock()
		return o.X, o.Z
	}

	// quest 272: the companion waits at a place of map 127
	p := exclusivePlayer(s, 1002, 65, 1, -31, -8.5, 40)
	enter(p)
	take(p, 272)
	time.Sleep(300 * time.Millisecond)
	if l := append(questUnitsOf(s, 1), questUnitsOf(s, 127)...); len(l) != 0 {
		t.Errorf("a companion for a player on another map: %+v", l[0])
	}
	s.taskEventNPC(p, tevGiveUp, (&skillW{}).u32(272).b, 0, 0, 0, 0, 0, 0)
	s.world.move(p, 127, -31, -8.5, 45, 0)
	take(p, 272)
	waitFor(t, "companion of quest 272", func() bool { return len(questUnitsOf(s, 127)) == 1 })
	if x, z := place(questUnitsOf(s, 127)[0]); dist2D(x, z, -31.08, 58.93) > 9 { // it may be on its way
		t.Errorf("companion at %v, %v", x, z)
	}

	// quest 2177: the companion goes with the player and leaves with the quest
	s.world.move(p, 186, -40, 13, -119, 0)
	waitFor(t, "the companion stays behind", func() bool { return len(questUnitsOf(s, 127)) == 0 })
	// its region 8515 is open only at the hours of the event
	n.mu.Lock()
	n.world(186)
	n.mu.Unlock()
	s.npcFlush()
	time.Sleep(200 * time.Millisecond)
	s.combat.link.send(0x2A, (&skillW{}).i32(186).u16(1).i32(8515).u8(1))
	take(p, 2177)
	waitFor(t, "companion of quest 2177", func() bool { return len(questUnitsOf(s, 186)) == 1 })
	o := questUnitsOf(s, 186)[0]
	if x, z := place(o); o.TID != 10616 || o.sm == nil || !o.sm.follow || o.sm.attackable || dist2D(x, z, -40, -119) > 2 {
		t.Errorf("companion %d at %v, %v: %+v", o.TID, x, z, o.sm)
	}
	s.world.move(p, 186, -44, 13, -119, 0)
	time.Sleep(700 * time.Millisecond)
	if x, z := place(o); dist2D(x, z, -40, -119) > 2 {
		t.Errorf("it follows at 4 m already")
	}
	s.world.move(p, 186, -52, 13, -119, 0)
	waitFor(t, "it follows", func() bool { x, z := place(o); return dist2D(x, z, -52, -119) < 4 })
	s.world.move(p, 186, -90, 13, -119, 0)
	waitFor(t, "it comes at once", func() bool { x, z := place(o); return dist2D(x, z, -90, -119) < 4 })
	s.taskEventNPC(p, tevGiveUp, (&skillW{}).u32(2177).b, 0, 0, 0, 0, 0, 0)
	waitFor(t, "it leaves with the quest", func() bool { return len(questUnitsOf(s, 186)) == 0 })

	// quest 689 and the boss 1202 of its treasure (map 12), for the team
	const bx, by, bz = 1.9, -0.2, -137
	s.teamLogin(1003, 77)
	s.teamLogin(1004, 77)
	boss := exclusivePlayer(s, 1003, 65, 12, bx, by, bz)
	mate := exclusivePlayer(s, 1004, 65, 12, bx, by, bz)
	other := exclusivePlayer(s, 1005, 65, 12, bx, by, bz)
	boss.info.LeagueId = 9
	for _, q := range []*Player{boss, mate, other} {
		enter(q)
	}
	take(boss, 689)
	time.Sleep(200 * time.Millisecond)
	s.taskEventNPC(boss, tevManualTrig, (&skillW{}).u32(1202).b, 0, 0, 0, 0, 0, 0)
	waitFor(t, "boss of quest 1202", func() bool { return len(questUnitsOf(s, 12)) == 1 })
	o = questUnitsOf(s, 12)[0]
	if o.Level != 65 || o.call == nil || o.call.team != 77 {
		t.Fatalf("boss %d level %d %+v", o.TID, o.Level, o.call)
	}
	for _, q := range []*Player{boss, mate, other} {
		s.refreshNPCs(q)
		s.syncNPCs(q)
	}
	hp := func() int32 { a, _ := s.combat.actor(o.ID); return a.hp }
	waitFor(t, "boss in skillhost", func() bool { return hp() > 0 })
	hit := func(q *Player) bool {
		before := hp()
		s.handleCombatCmd(q, "select_target", gsproto.Obj{{K: "id", V: o.ID}})
		for _, sk := range book.ids() {
			x, z := place(o)
			s.handleCombatCmd(q, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(sk)}, {K: "target_id", V: o.ID},
				{K: "pos_x", V: x}, {K: "pos_y", V: o.Y}, {K: "pos_z", V: z}, {K: "param", V: int8(0)}})
			time.Sleep(200 * time.Millisecond)
			if hp() < before {
				t.Logf("role %d hits it with skill %d: %d to %d", q.RoleID, sk, before, hp())
				return true
			}
		}
		return false
	}
	if hit(other) {
		t.Error("a player of no team hurt the boss")
	}
	if !hit(mate) {
		t.Error("the team can not hurt the boss")
	}
	if !hit(boss) {
		t.Error("the caller can not hurt the boss")
	}
	n.mu.Lock()
	var foes []int64
	if o.ai != nil {
		foes = append(foes, o.ai.order...)
	}
	n.mu.Unlock()
	t.Logf("boss %d: %d HP, fights %v", o.TID, o.MaxHP, foes)
	if len(foes) == 0 {
		t.Error("the boss does not fight back")
	}
	for _, id := range foes {
		if id == other.RoleID {
			t.Error("the boss fights the other player")
		}
	}
	done := func() bool { // quest 1202 and its treasure 689 end with its death
		s.askQuests(map[int64][]int32{1003: {1202}})
		time.Sleep(50 * time.Millisecond)
		return quest.Load()&questHas == 0
	}
	if done() {
		t.Error("quest 1202 ends before the boss")
	}
	s.combat.link.send(0x09, (&skillW{}).i64(o.ID).f32(1e-7))
	time.Sleep(200 * time.Millisecond)
	dead := func() bool { n.mu.Lock(); defer n.mu.Unlock(); return o.cb.dead }
	for i := 0; i < 6 && !dead(); i++ {
		hit(boss)
	}
	waitFor(t, "the end of the boss", dead)
	waitFor(t, "the end of quest 1202", done)
	gems := func() (num int64) { // the award: 8 gems of some kind and 80 points for the guild
		b := s.bagOf(boss)
		b.mu.Lock()
		defer b.mu.Unlock()
		for _, l := range b.inv {
			if l == nil {
				continue
			}
			for _, it := range l.slots {
				if it != nil {
					if _, err := n.elems.GetByName("GEM_ESSENCE", uint32(it.tid)); err == nil {
						num += it.count
					}
				}
			}
		}
		return
	}
	waitFor(t, "gems of quest 689", func() bool { return gems() == 8 })
	points := false
	for _, b := range frames(uproto.TypeGLeagueModifyReputation) {
		var m uproto.GLeagueModifyReputation
		points = m.Decode(gnet.NewReader(b)) == nil && m == uproto.GLeagueModifyReputation{LeagueId: 9, ReputationId: 1, ReputationValue: 80}
	}
	if !points {
		t.Error("no points for the guild")
	}
}

// TestQuestKillPlayer: quest 1714 wants a player killed in region 5170 of map
// 154.
func TestQuestKillPlayer(t *testing.T) {
	const quest, world = 1714, 154
	var counts questCounts
	s := startSkillhostTest(t, counts.onPkt, nil)
	time.Sleep(2 * time.Second) // skillhost loads the gs data and the quests
	s.npcs.mu.Lock()
	s.npcs.world(world)
	s.npcs.mu.Unlock()
	s.npcFlush()
	enter := func(id int64, x float32) *Player {
		loaded := s.Stats()["task.loaded"]
		p := exclusivePlayer(s, id, 60, world, x, 0, 0)
		s.combatEnter(p)
		waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > loaded })
		s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(quest).i64(0).b, 0, 0, 0, 0, 0, 0)
		return p
	}
	a, b := enter(3911, 300), enter(3912, 0)
	s.questKilled(b, a.RoleID)
	time.Sleep(300 * time.Millisecond)
	if c := counts.of(a.RoleID, quest); c != 0 {
		t.Errorf("a kill outside of the region counts %d", c)
	}
	s.world.move(a, world, 0, 0, 0, 0)
	s.regionBeat()
	s.questKilled(b, a.RoleID)
	waitFor(t, "the kill counts", func() bool { return counts.of(a.RoleID, quest) == 1 })
	if c := counts.of(b.RoleID, quest); c != 0 {
		t.Errorf("the killed player counts %d", c)
	}
}
