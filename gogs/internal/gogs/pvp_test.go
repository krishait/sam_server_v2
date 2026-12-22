package gogs

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"samnet/internal/gsproto"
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

// TestPvP: two players and the real skillhost and growthhost. Nobody can be
// hit in the normal mode; in the PK mode the attacker gets the mark, a kill
// its PK value and the victim its protection.
func TestPvP(t *testing.T) {
	s, k := growSkillServer(t, func(s *Server, k *growPkts, e skillEvent) {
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
	a, b := growPlayer(s, 1021, 100), growPlayer(s, 1022, 40)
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
	n := func(name string) int { k.mu.Lock(); defer k.mu.Unlock(); return k.n[name] }
	var skills []uint16
	list, _ := s.spec.Decode(gsproto.S2C, k.get("skill_data")).Fields.Get("items")
	for _, x := range list.([]any) {
		id, _ := x.(gsproto.Obj).Int("idSkill")
		skills = append(skills, uint16(id))
	}
	t.Log("skills", skills)
	hit := func(from, to *Player) int {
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
	for i := 0; hit(a, b) == 0; i++ {
		if i == 6 {
			t.Fatal("no hit in the PK mode")
		}
	}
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
