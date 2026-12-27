package gogs

import (
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// furyBench: a warrior of level 100 next to a boss with a guard bar of bp.
func furyBench(t *testing.T, role int64, bp uint32) (s *Server, p *Player, boss int64, got func(name string) []gsproto.Obj, cast func(skill uint16, param int8)) {
	s = startSkillhostTest(t, nil, nil)
	fresh, all := gateCmds(t, s), map[string][]gsproto.Obj{}
	got = func(name string) []gsproto.Obj { // all of this command since the start
		for _, c := range fresh(s.spec.ByName(gsproto.S2C, name).ID) {
			all[name] = append(all[name], c.f)
		}
		return all[name]
	}
	n := s.npcs
	n.mu.Lock()
	var mon *NPC
	for _, o := range n.world(2).npcs {
		if o.cb.raw != nil && n.hittable(o) && o.sm == nil && !o.Service && (mon == nil || o.MaxHP > mon.MaxHP) {
			mon = o
		}
	}
	mon.mv.on = false
	raw := append([]byte(nil), mon.cb.raw...)
	put32(raw, 136, 1)  // boss_type
	put32(raw, 520, bp) // bp
	put32(raw, 768, 7)  // bp_gen
	mon.cb.raw, mon.MaxHP = raw, 50000000
	x, y, z := mon.X, mon.Y, mon.Z
	boss = mon.ID
	n.mu.Unlock()
	p = &Player{RoleID: role, Prof: 1, Level: 100, WorldTid: 2, X: x + 1, Y: y, Z: z, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 100}
	p.info.Detail.SkillData = []byte{2, 1, 0, 23, 0, 1}
	s.world.add(p)
	s.world.markReady(p)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(role); return ok && a.known && a.maxHP > 0 })
	s.handleClientTarget(p, boss)
	cast = func(skill uint16, param int8) {
		s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: skill}, {K: "target_id", V: boss},
			{K: "pos_x", V: x}, {K: "pos_y", V: y}, {K: "pos_z", V: z}, {K: "param", V: param}})
	}
	return
}

func (s *Server) handleClientTarget(p *Player, id int64) {
	f := gsproto.Obj{{K: "id", V: id}}
	if !s.handleCombatCmd(p, "select_target", f) {
		s.handleNPCCmd(p, "select_target", f)
	}
}

// TestRage: hits fill the rage bar, a full one starts the rage state, that
// eats 40 a second and ends.
func TestRage(t *testing.T) {
	const role = int64(3931)
	s, _, _, got, cast := furyBench(t, role, 0)
	var top int32
	rage := func() furyState { a, _ := s.combat.actor(role); top = max(top, a.fury.cur); return a.fury }
	if f := rage(); f.max != 200 || f.cur != 0 {
		t.Fatalf("at first %+v", f)
	}
	end := time.Now().Add(40 * time.Second)
	for ; !rage().raging; time.Sleep(200 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("no rage state, rage up to %d", top)
		}
		cast(23, 0)
	}
	t.Logf("rage up to %d, state on", top)
	if top < 190 {
		t.Errorf("rage only %d", top)
	}
	waitFor(t, "rage goes down", func() bool { f := rage(); return f.raging && f.cur <= 160 })
	end = time.Now().Add(9 * time.Second)
	for ; rage().raging; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("still raging: %+v", rage())
		}
	}
	on := false
	for _, c := range got("self_info_00") {
		st, _ := c.Int("rage_state")
		mr, _ := c.Int("max_rage")
		on = on || st == 1 && mr == 200
	}
	if !on {
		t.Error("the client was not told")
	}
}

// TestBossBreak: the damage empties the guard bar, the boss is stunned, the
// player gets the series, cannot be hurt, may cast its skills only; its last
// skill ends it.
func TestBossBreak(t *testing.T) {
	const role = int64(3932)
	s, _, boss, got, cast := furyBench(t, role, 300)
	guard := func() furyState { a, _ := s.combat.actor(boss); return a.fury }
	waitFor(t, "a guard bar", func() bool { return guard().max == 300 && guard().cur == 300 })
	const notify, refused = "player_qte_notify", "can_not_cast_skill"
	end := time.Now().Add(20 * time.Second)
	for ; len(got(notify)) == 0; time.Sleep(200 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("no series, guard %+v", guard())
		}
		cast(23, 0)
	}
	if m := got(notify)[0]; m[0].V != boss || fval(m, "isEnter") != 0 {
		t.Errorf("series %v", m)
	}
	if b := got("boss_break_notify"); len(b) != 1 || fval(b[0], "dur_sec") != 15 {
		t.Errorf("boss_break_notify %v", b)
	}
	waitFor(t, "the boss is stunned", func() bool { a, _ := s.combat.actor(boss); return a.seal != 0 })
	was := len(got(refused))
	cast(23, 0)
	waitFor(t, "another skill refused", func() bool { return len(got(refused)) > was })
	cast(53, 0) // the client does it at once
	time.Sleep(1500 * time.Millisecond)
	if k := len(got(notify)); k != 1 {
		t.Fatalf("%d notifies after the first skill", k)
	}
	a, _ := s.combat.actor(boss)
	hp := a.hp
	cast(54, 100)
	time.Sleep(3 * time.Second) // it lasts 5
	waitFor(t, "the end of the series", func() bool { return len(got(notify)) == 2 })
	a, _ = s.combat.actor(boss)
	t.Logf("the last skill took %d HP", hp-a.hp)
	if a.hp >= hp {
		t.Error("the last skill of the series did no damage")
	}
	for i := 0; i < 5; i++ {
		cast(23, 0)
		time.Sleep(time.Second)
	}
	if k := len(got(notify)); k != 2 {
		t.Errorf("a second series in the same fight: %d", k)
	}
}

// TestInvulnerable: a buff with the libskill effect Invincible (170): the hits
// do nothing, the attacker sees "immune", the scripts see how long; before it
// they hurt.
func TestInvulnerable(t *testing.T) {
	const role = int64(3933)
	s, _, boss, got, cast := furyBench(t, role, 0)
	hits := func() (n int) { // that took HP of the boss
		for _, f := range got("object_be_attacked") {
			if f[0].V == role && f[1].V == boss {
				n++
			}
		}
		return
	}
	bubbles := func() (n int) { // "immune"
		for _, f := range got("fight_bubble_notify") {
			if fval(f, f[1].K) == 8 {
				n++
			}
		}
		return
	}
	left := func() int {
		s.npcs.mu.Lock()
		defer s.npcs.mu.Unlock()
		return s.npcs.ext.immuneLeft(boss, s.npcs.now())
	}
	cast(23, 0)
	waitFor(t, "a hit", func() bool { return hits() > 0 })
	if bubbles() != 0 || left() != 0 {
		t.Fatalf("immune at first: %d bubbles, %d s", bubbles(), left())
	}
	s.combat.link.send(0x22, (&skillW{}).i64(boss).u16(170).u8(0))
	waitFor(t, "the buff", func() bool { return left() > 0 })
	was, secs := hits(), left()
	cast(23, 0)
	waitFor(t, "the player is told", func() bool { return bubbles() > 0 })
	if n := hits(); n > was {
		t.Errorf("%d hits hurt", n-was)
	}
	t.Logf("immune for %d s", secs)
}
