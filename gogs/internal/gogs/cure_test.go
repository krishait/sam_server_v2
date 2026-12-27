package gogs

import (
	"testing"
	"time"

	"samnet/internal/gsproto"
)

// TestCureSkillhost: a monster's skill 297 (buff 5, 5 s)
// lays a player low; a friend 2 m away helps him up
// in a second, one too far away or who walks off does not.
func TestCureSkillhost(t *testing.T) {
	s := startSkillhostTest(t, nil, nil)
	take := testGateCollect(t, s)
	n := s.npcs
	n.mu.Lock()
	var o *NPC
	for _, x := range n.world(9).npcs {
		x.mv.on = false
		if o == nil && x.TID == 4626 {
			o = x
		}
	}
	n.mu.Unlock()
	mk := func(id int64, dx float32) *Player {
		p := exclusivePlayer(s, id, 50, 9, o.X+dx, o.Y, o.Z)
		s.refreshNPCs(p)
		s.combatEnter(p)
		return p
	}
	low, friend, third := mk(3501, 1), mk(3502, 15), mk(3503, 15) // the skill hits all around him
	knock := func() {
		t.Helper()
		waitFor(t, "laid low", func() bool {
			if s.modeOf(low.RoleID)&modeDying == 0 {
				s.combat.link.send(0x0B, (&skillW{}).i64(o.ID).i64(low.RoleID).i32(297).i32(1))
				time.Sleep(700 * time.Millisecond)
			}
			return s.modeOf(low.RoleID)&modeDying != 0
		})
	}
	seen := map[int64]map[string][]gsproto.Obj{}
	collect := func() {
		for _, g := range take() {
			if seen[g.role] == nil {
				seen[g.role] = map[string][]gsproto.Obj{}
			}
			seen[g.role][g.m.Name] = append(seen[g.role][g.m.Name], g.m.Fields)
		}
	}
	got := func(to int64, name, field string, want int64) func() bool {
		return func() bool {
			collect()
			for _, f := range seen[to][name] {
				if v, ok := f.Int(field); ok && v == want {
					return true
				}
			}
			return false
		}
	}
	cure := func(p *Player) {
		s.handleCombatCmd(p, "cure_friend_player", gsproto.Obj{{K: "target_id", V: low.RoleID}})
	}
	waitFor(t, "actors", func() bool { a, ok := s.combat.actor(third.RoleID); return ok && a.known })
	cure(friend)
	if s.doctorOf(low.RoleID) != 0 {
		t.Fatal("cures a healthy one")
	}
	s.syncNPCs(low)
	knock()
	waitFor(t, "laid low, seen by the friend", got(friend.RoleID, "player_enter_spec_state", "state", 0))
	if s.modeOf(low.RoleID)&modeDying == 0 {
		t.Fatal("no state")
	}
	st := s.playerInfo(low)["infoState"].(map[string]any)
	if st["state"].(uint64)&modeDying == 0 || st["idDoctorPlayer"] != int64(0) {
		t.Fatalf("state %v", st)
	}

	// too far away; then he walks off during the cure
	cure(friend)
	if s.doctorOf(low.RoleID) != 0 {
		t.Fatal("cures from 10 m")
	}
	s.world.move(friend, 9, o.X+2.5, o.Y, o.Z, 0)
	cure(friend)
	if s.doctorOf(low.RoleID) != friend.RoleID {
		t.Fatal("no cure")
	}
	waitFor(t, "cure start", got(low.RoleID, "player_cure_start", "idDoctor", friend.RoleID))
	s.world.move(third, 9, o.X+2, o.Y, o.Z, 0)
	cure(third)
	waitFor(t, "the second doctor is refused", got(third.RoleID, "error_message", "message", errCureBusy))
	s.world.move(friend, 9, o.X+15, o.Y, o.Z, 0)
	waitFor(t, "cure broken off", got(low.RoleID, "player_cure_stop", "reason", 1))
	if s.modeOf(low.RoleID)&modeDying == 0 {
		t.Fatal("cured from afar")
	}

	// done
	knock()
	s.world.move(friend, 9, o.X+2.5, o.Y, o.Z, 0)
	begun := time.Now()
	cure(friend)
	waitFor(t, "cured", got(friend.RoleID, "player_cure_stop", "reason", 0))
	if d := time.Since(begun); d < 900*time.Millisecond || d > 2*time.Second {
		t.Errorf("after %v", d)
	}
	waitFor(t, "up again", got(friend.RoleID, "player_leave_spec_state", "state", 0))
	if s.modeOf(low.RoleID)&modeDying != 0 {
		t.Fatal("still low")
	}
}
