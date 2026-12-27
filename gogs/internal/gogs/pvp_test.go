package gogs

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func TestPkLevel(t *testing.T) {
	for _, c := range []struct {
		points uint32
		value  int32
		level  uint8
	}{{0, 0, 0}, {1, 1, 1}, {3600, 1, 1}, {3601, 2, 2}, {4 * 3600, 4, 2}, {5 * 3600, 5, 3}, {20 * 3600, 20, 5}, {21 * 3600, 21, 6}} {
		if v, l := pkValue(c.points), pkLevel(c.points); v != c.value || l != c.level {
			t.Errorf("%d points: value %d level %d, want %d %d", c.points, v, l, c.value, c.level)
		}
	}
}

// pvpBench: two players (level 100 and lvlB) side by side with the real skillhost and
// growthhost; hit casts every skill of the first on the other and returns the hits.
func pvpBench(t *testing.T, roleA, roleB int64, lvlB uint8) (s *Server, k *growPkts, a, b *Player, n func(string) int, hit func(from, to *Player) int) {
	s, k = growSkillServer(t, func(s *Server, k *growPkts, e skillEvent) {
		if e.op == 0x82 {
			r := &skillR{b: e.body}
			r.u8()
			actor := r.i64()
			pkt := r.bytes(int(r.u32()))
			if m := s.spec.Decode(gsproto.S2C, pkt); actor < 1<<40 {
				k.mu.Lock()
				k.last[m.Name] = pkt
				k.n[m.Name]++
				if k.trace {
					k.log = append(k.log, fmt.Sprintf("%d:%s%.120s", actor, m.Name, fmt.Sprint(m.Fields)))
				}
				k.mu.Unlock()
			}
		} else if e.op == 0x9D {
			k.mu.Lock()
			if k.trace {
				k.log = append(k.log, fmt.Sprintf("PK %x", e.body))
			}
			k.mu.Unlock()
		}
	})
	a, b = growPlayer(s, roleA, 100), growPlayer(s, roleB, lvlB)
	for i, p := range []*Player{a, b} {
		p.X, p.Y, p.Z = 5+float32(i)*2, 0, 5
		s.world.markReady(p)
		s.growEnter(p)
		s.combatEnter(p)
	}
	waitFor(t, "both in skillhost", func() bool {
		x, _ := s.combat.actor(a.RoleID)
		y, _ := s.combat.actor(b.RoleID)
		return x.known && y.known
	})
	time.Sleep(500 * time.Millisecond)
	n = func(name string) int { k.mu.Lock(); defer k.mu.Unlock(); return k.n[name] }
	var skills []uint16
	list, _ := s.spec.Decode(gsproto.S2C, k.get("skill_data")).Fields.Get("items")
	for _, x := range list.([]any) {
		switch id, _ := x.(gsproto.Obj).Int("idSkill"); id {
		case 53, 54, 1731, 1732: // all of them would take longer than the times of the tests
			skills = append(skills, uint16(id))
		}
	}
	t.Log("skills", skills)
	hit = func(from, to *Player) int {
		t.Helper()
		v, was := s.world.snap(to), n("object_be_attacked")
		s.handleCombatCmd(from, "select_target", gsproto.Obj{{K: "id", V: to.RoleID}})
		for _, id := range skills {
			s.handleCombatCmd(from, "cast_skill", gsproto.Obj{{K: "skill_id", V: id}, {K: "target_id", V: to.RoleID},
				{K: "pos_x", V: v.X}, {K: "pos_y", V: v.Y}, {K: "pos_z", V: v.Z}, {K: "param", V: int8(0)}})
			time.Sleep(700 * time.Millisecond)
		}
		return n("object_be_attacked") - was
	}
	return
}

// TestPvP: two players and the real skillhost and growthhost. Nobody can be
// hit in the normal mode; in the PK mode the attacker gets the mark, a kill
// its PK value and the victim its protection.
func TestPvP(t *testing.T) {
	s, k, a, b, n, hit := pvpBench(t, 1021, 1022, 40)
	mode := func(p *Player, m byte) {
		s.growCmd(p, "player_set_force_attack", []byte{111, 0, m}, 0)
		time.Sleep(100 * time.Millisecond)
	}
	k.mu.Lock()
	k.trace = true
	k.mu.Unlock()
	if h := hit(a, b); h != 0 {
		t.Fatalf("%d hits in the normal mode", h)
	}
	mode(a, 3)
	if pkOf(s.detailOf(a)).mode != 3 {
		t.Fatal("the mode did not change")
	}
	if h := hit(a, b); h != 0 || n("error_message") == 0 { // the protection of a player that just came: 30 s
		t.Fatalf("%d hits under protection, %d messages", h, n("error_message"))
	}
	if s.pkBits(a)&stateInvader != 0 { // the try takes the attacker into the fight state only
		t.Fatal("a mark without a hit")
	}
	time.Sleep(20 * time.Second) // the protection of the players ends
	k.mu.Lock()
	k.log = nil
	k.mu.Unlock()
	riding := func(p *Player) bool { id, _ := s.riding(p); return id != 0 }
	for _, p := range []*Player{a, b} {
		s.mountOf(p).id = 28001
	}
	for i := 0; hit(a, b) == 0; i++ {
		if i == 6 {
			t.Fatal("no hit in the PK mode")
		}
	}
	waitFor(t, "a fight takes both off their mounts", func() bool { return !riding(a) && !riding(b) })
	waitFor(t, "invader mark", func() bool { return s.pkBits(a) == stateInvader|statePvpCombat })
	if st := s.playerInfo(a)["infoState"].(map[string]any)["state"].(uint64); st&stateInvader == 0 {
		t.Fatalf("state for others %#x", st)
	}
	for i := 0; i < 20 && !s.isDead(b); i++ {
		hit(a, b)
	}
	if !s.isDead(b) {
		t.Fatal("the victim lives")
	}
	waitFor(t, "PK value", func() bool { return pkLevel(s.detailOf(a).PkValue) == 1 })
	waitFor(t, "PK level in the state", func() bool { return s.pkBits(a)&statePkLevel != 0 })
	if s.playerInfo(a)["pkLevel"].(uint8) != 1 {
		t.Fatal("no PK level for others")
	}
	if x := s.detailOf(b).PkValue; x != 0 {
		t.Fatalf("PK value of the victim %d", x)
	}
	var v roleData = s.roleValue(a, true)
	t.Logf("saved: mode %d, PK value %d, invader %d s", v.Detail.SkillForceAttack, v.Detail.PkValue, v.Detail.InvaderCounter)
	if v.Detail.SkillForceAttack != 3 || v.Detail.PkValue == 0 || v.Detail.InvaderCounter == 0 {
		t.Fatal("not saved")
	}
	// back alive: the victim is protected
	s.resurrect(b, false)
	waitFor(t, "alive", func() bool { return !s.isDead(b) })
	time.Sleep(200 * time.Millisecond)
	if h := hit(a, b); h != 0 {
		t.Fatalf("%d hits on the protected victim", h)
	}
	// the peace zone of the town
	s.world.move(a, 2, -37, 4, -160, 0)
	s.combat.sendPos(a.RoleID, 2, -37, 4, -160, 0)
	waitFor(t, "peace zone", func() bool { return n("player_enter_sanctuary") == 1 })
	s.world.move(a, 2, 5, 0, 5, 0)
	s.combat.sendPos(a.RoleID, 2, 5, 0, 5, 0)
	waitFor(t, "out of the peace zone", func() bool { return n("player_leave_sanctuary") == 1 })
	if testing.Verbose() {
		k.mu.Lock()
		for _, l := range k.log {
			if !strings.Contains(l, "task_var") && !strings.Contains(l, "perform_skill") {
				t.Log(l)
			}
		}
		k.mu.Unlock()
	}
}

// TestPkDrop: a red player loses a tenth of an unbound stack that may drop to
// the killer, a peaceful one nothing; the purgatory island takes item 1672.
func TestPkDrop(t *testing.T) {
	s, got := growServer(t)
	p, k := growPlayer(s, 1025, 40), growPlayer(s, 1026, 45)
	for i, x := range []*Player{p, k} {
		x.X, x.Z = 5+float32(i), 5
		s.world.markReady(x)
	}
	g := &growBench{t, s, p, got, nil}
	b := s.bagOf(p)
	count := func(x *Player, tid int32) int64 {
		b := s.bagOf(x)
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.itemCount(tid)
	}
	const tid = 1655                       // 62: a normal item with 0x80
	made := func(tid int32, n int32) int { // give leaves items for gs to make
		i := g.give(tid, n)
		b.inv[invNormal].slots[i] = s.makeItem(&uproto.RoleItem{Id: tid, TotalCount: n, MaxCount: n})
		return i
	}
	idx := made(tid, 100)
	n := count(p, tid)
	for range 50 {
		s.pkDrop(p, k.RoleID)
	}
	if count(p, tid) != n {
		t.Fatal("a peaceful player dropped something")
	}
	p.info.Detail.PkValue = 5 * pkPoint
	for range 60 {
		s.pkDrop(p, 1<<60)    // a monster
		s.pkDrop(p, p.RoleID) // itself
	}
	if count(p, tid) != n {
		t.Fatal("dropped without a killer")
	}
	for i := 0; i < 100 && count(p, tid) == n; i++ {
		s.pkDrop(p, k.RoleID)
	}
	if left := count(p, tid); left != n-int64(float32(n)*0.1+1) {
		t.Fatalf("%d of %d left", left, n)
	}
	waitFor(t, "the killer picks it up", func() bool { return count(k, tid) == n-count(p, tid) })
	b.mu.Lock()
	b.inv[invNormal].slots[idx].proc |= procBind2
	n = b.itemCount(tid)
	b.mu.Unlock()
	for range 60 {
		s.pkDrop(p, k.RoleID)
	}
	if count(p, tid) != n {
		t.Fatal("a bound item dropped")
	}

	p.info.Detail.PkValue = 0
	made(islandItem, 101)
	s.world.move(p, 9, 5, 0, 5, 0)
	s.world.move(k, 9, 5, 0, 5, 0)
	s.pkDrop(p, k.RoleID) // 5 levels above: 10 %
	if left := count(p, islandItem); left != 101-11 {
		t.Fatalf("island: %d left of 101", left)
	}
	waitFor(t, "the killer has it", func() bool { return count(k, islandItem) == 11 })
}
