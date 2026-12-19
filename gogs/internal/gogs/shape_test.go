package gogs

import (
	"os"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// morphBuffs: the libskill buffs with UESKILL::Morph (ObjectInterface::Transform).
var morphBuffs = []int{61, 89, 100, 101, 102, 103, 104, 105, 225, 249, 250, 251, 352, 357, 379, 387, 399, 472, 473, 474, 484,
	606, 640, 693, 694, 695, 718, 730, 731, 740, 741, 791, 792, 836, 864, 891, 898, 899, 900, 915, 927, 928, 929, 931, 933,
	934, 949, 976, 1022, 1044, 1070, 1071, 1072, 1073, 1074}

// TestShapeSurveySkillhost: logs what the Morph buffs send (SHAPE_SURVEY=1).
func TestShapeSurveySkillhost(t *testing.T) {
	if os.Getenv("SHAPE_SURVEY") == "" {
		t.Skip("SHAPE_SURVEY not set")
	}
	s := startSkillhostTest(t, nil, nil)
	take := testGateCollect(t, s)
	p := &Player{RoleID: 3501, Prof: 1, Level: 60, WorldTid: 2, X: 100, Z: 100, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60, Branch: 1}
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	time.Sleep(500 * time.Millisecond)
	take()
	for _, buff := range morphBuffs {
		s.combat.link.send(0x15, (&skillW{}).i64(p.RoleID).u16(uint16(buff)))
		time.Sleep(400 * time.Millisecond)
		for _, g := range take() {
			switch g.m.Name {
			case "object_change_shape", "player_extra_skill":
				t.Logf("buff %d: %s %v", buff, g.m.Name, g.m.Fields)
			}
		}
		t.Logf("buff %d: shape %d", buff, s.shapeOf(p.RoleID))
	}
}

// TestShapeSkillhost: buff 249 (UESKILL::Morph) turns the player into
// BODY_TRANSFORM_CONFIG 4827: object_change_shape to it and to the player
// around, the skills of the shape (player_extra_skill), object state 2 with
// idChanged in its player_info, off the mount and no mount meanwhile
// (transform_type 1); buff 250 ends it (shape 0, skills level 0).
func TestShapeSkillhost(t *testing.T) {
	s := startSkillhostTest(t, nil, nil)
	take := testGateCollect(t, s)
	mk := func(id int64, x float32) *Player {
		p := &Player{RoleID: id, Prof: 1, Level: 60, WorldTid: 2, X: x, Z: 100, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60, Branch: 1}
		s.world.add(p)
		d, _ := s.world.markReady(p)
		s.applyDiff(p, d, nil)
		s.combatEnter(p)
		return p
	}
	a, b := mk(3511, 100), mk(3512, 105)
	time.Sleep(300 * time.Millisecond)
	take()
	type shapePkt struct {
		to, id int64
		shape  int64
	}
	var shapes []shapePkt
	skills := map[int64]int64{}
	collect := func() {
		for _, g := range take() {
			switch g.m.Name {
			case "object_change_shape":
				id, _ := g.m.Fields.Int("object_id")
				sh, _ := g.m.Fields.Int("shape_tid")
				shapes = append(shapes, shapePkt{g.role, id, sh})
			case "player_extra_skill":
				if g.role == a.RoleID {
					id, _ := g.m.Fields.Int("skill_id")
					lv, _ := g.m.Fields.Int("skill_lvl")
					skills[id] = lv
				}
			}
		}
	}
	has := func(to int64, shape int64) bool {
		for _, p := range shapes {
			if p.to == to && p.id == a.RoleID && p.shape == shape {
				return true
			}
		}
		return false
	}
	// a rides: the transformation takes it off and keeps it off (type 1)
	m := s.mountOf(a)
	s.mounts.mu.Lock()
	m.data = mountData{ok: true, items: []mountItem{{id: 28002, level: 1}}}
	m.id, m.level = 28002, 1
	s.mounts.mu.Unlock()
	s.combat.link.send(0x15, (&skillW{}).i64(a.RoleID).u16(249))
	waitFor(t, "shape 4827 to a and b", func() bool { collect(); return has(a.RoleID, 4827) && has(b.RoleID, 4827) })
	if id, _ := s.riding(a); id != 0 {
		t.Fatalf("still riding %d in the shape", id)
	}
	s.handleMountCmd(a, "player_mount", gsproto.Obj{{K: "mount_tid", V: int32(28002)}, {K: "oper", V: int8(1)}})
	if id, _ := s.riding(a); id != 0 {
		t.Fatal("got on a mount in a shape of type 1")
	}
	waitFor(t, "shape skills", func() bool { collect(); return len(skills) > 0 })
	time.Sleep(200 * time.Millisecond)
	collect()
	for id, lv := range skills {
		if lv <= 0 {
			t.Fatalf("shape skill %d level %d", id, lv)
		}
	}
	if s.shapeOf(a.RoleID) != 4827 {
		t.Fatalf("shape %d", s.shapeOf(a.RoleID))
	}
	is, _ := s.playerInfo(a)["infoState"].(map[string]any)
	if st, _ := is["state"].(uint64); st&stateShape == 0 || is["idChanged"] != uint16(4827) {
		t.Fatalf("player_info state %x idChanged %v", st, is["idChanged"])
	}
	if _, err := s.spec.Encode(gsproto.S2C, "player_info", map[string]any{"info": s.playerInfo(a)}); err != nil {
		t.Fatalf("player_info with a shape: %v", err)
	}
	shapes = nil
	s.combat.link.send(0x15, (&skillW{}).i64(a.RoleID).u16(250))
	waitFor(t, "shape 0 to a and b", func() bool { collect(); return has(a.RoleID, 0) && has(b.RoleID, 0) })
	time.Sleep(200 * time.Millisecond)
	collect()
	for id, lv := range skills {
		if lv != 0 {
			t.Fatalf("shape skill %d still level %d", id, lv)
		}
	}
	is, _ = s.playerInfo(a)["infoState"].(map[string]any)
	if st, _ := is["state"].(uint64); st&stateShape != 0 || s.shapeOf(a.RoleID) != 0 {
		t.Fatalf("shape kept: state %x", st)
	}
	s.handleMountCmd(a, "player_mount", gsproto.Obj{{K: "mount_tid", V: int32(28002)}, {K: "oper", V: int8(1)}})
	if id, _ := s.riding(a); id != 28002 {
		t.Fatal("no mount after the shape")
	}
}
