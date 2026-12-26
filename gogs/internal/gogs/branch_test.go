package gogs

import (
	"bytes"
	"reflect"
	"testing"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func TestParseSavedSkills(t *testing.T) {
	for name, c := range map[string]struct {
		data []byte
		want []skillLevel
		ok   bool
	}{
		"two":          {[]byte{2, 2, 0, 0xe9, 3, 5, 0xea, 3, 1}, []skillLevel{{1001, 5}, {1002, 1}}, true},
		"level 0":      {[]byte{2, 1, 0, 0xe9, 3, 0}, nil, true},
		"empty":        {nil, nil, false},
		"old version":  {[]byte{1, 1, 0, 0xe9, 3, 5}, nil, false},
		"wrong length": {[]byte{2, 2, 0, 0xe9, 3, 5}, nil, false},
	} {
		if got, ok := parseSavedSkills(c.data); ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v %v", name, got, ok)
		}
	}
}

func sketchBlob(active ...byte) []byte {
	b := []byte{1, 1, 0, 9, 0, 1}                     // one skill of the other branch
	b = append(b, 1, 1, 1, 2, 2, 2, 3, 3, 3, 4, 4, 4) // its runes
	return append(b, active...)
}

func TestParseActiveRunes(t *testing.T) {
	act := []byte{0xe9, 3, 1, 0, 0, 0, 0xea, 3, 2, 0, 0, 0}
	if got := parseActiveRunes(sketchBlob(act...)); got != [4]uint16{1001, 0, 1002, 0} {
		t.Fatalf("runes %v", got)
	}
	for _, d := range [][]byte{nil, sketchBlob(act[:11]...), append([]byte{1, 0xff, 0xff}, make([]byte, 30)...)} {
		if got := parseActiveRunes(d); got != [4]uint16{} {
			t.Fatalf("% x: %v", d, got)
		}
	}
}

func branchPlayer(d uproto.RoleDetail) *Player {
	return &Player{RoleID: 1, GateID: 1, UclientSid: 5, Prof: d.Prof, Level: d.Level, WorldTid: 2,
		info: &roleData{Detail: d}, visible: map[int64]bool{}}
}

// The packet as the gs lays it out, saved skills before skillhost's.
func TestBranchSkillPacket(t *testing.T) {
	sp := gsproto.Default()
	b, err := sp.Encode(gsproto.S2C, "branch_skill_data", map[string]any{"branch": uint8(2), "skill_count": 1,
		"skill_pairs":       []any{map[string]any{"skill_id": uint16(1001), "base_level": uint8(5)}},
		"active_rune_skill": []any{uint16(1), uint16(0), uint16(3), uint16(4)}})
	if want := []byte{123, 0, 2, 1, 0, 0xe9, 3, 5, 1, 0, 0, 0, 3, 0, 4, 0}; err != nil || !bytes.Equal(b, want) {
		t.Fatalf("% x (%v), want % x", b, err, want)
	}

	skillPkt := []byte{s2cSkillData, 0, 1, 0, 77, 0, 3}
	for name, c := range map[string]struct {
		saved []byte
		id    int64
		level int64
	}{
		"saved":  {[]byte{2, 1, 0, 0xe9, 3, 5}, 1001, 5},
		"innate": {nil, 77, 3},
	} {
		s := New(DefaultConfig())
		p := branchPlayer(uproto.RoleDetail{Prof: 2, Branch: 1, Level: 30, SkillData: c.saved,
			BranchSketchData: sketchBlob(0xe9, 3, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0)})
		s.world.add(p)
		next := testGateCapture(t, s)
		got := make(chan []*gsproto.Msg, 1)
		go func() { got <- []*gsproto.Msg{next(), next()} }()
		s.combat = &combatSys{s: s, actors: map[int64]*combatActor{}}
		s.combat.onEvent(skillEvent{op: 0x82, body: (&skillW{}).u8(combatSelf).i64(1).u32(uint32(len(skillPkt))).raw(skillPkt).b})
		msgs := <-got
		if msgs[0].Name != "skill_data" || msgs[1].Name != "branch_skill_data" || msgs[1].Err != "" {
			t.Fatalf("%s: %+v, %+v", name, msgs[0], msgs[1])
		}
		f := msgs[1].Fields
		v, _ := f.Get("skill_pairs")
		arr, _ := v.([]any)
		if br, _ := f.Int("branch"); br != 1 || len(arr) != 1 {
			t.Fatalf("%s: %v", name, f)
		}
		rec, _ := arr[0].(gsproto.Obj)
		id, _ := rec.Int("skill_id")
		lv, _ := rec.Int("base_level")
		if id != c.id || lv != c.level {
			t.Fatalf("%s: skill %d level %d", name, id, lv)
		}
	}
}

func TestEffectiveBranchNormalization(t *testing.T) {
	for _, tc := range []struct {
		raw  uint8
		want int64
	}{
		{0, 1},
		{1, 1},
		{2, 2},
		{3, 1},
	} {
		s := New(DefaultConfig())
		p := branchPlayer(uproto.RoleDetail{Prof: 4, Branch: tc.raw, Level: 2, SkillData: []byte{2, 1, 0, 59, 0, 1}})
		s.world.add(p)
		next := testGateCapture(t, s)
		got := make(chan []*gsproto.Msg, 1)
		go func() { got <- []*gsproto.Msg{next(), next(), next()} }()
		s.sendSelf(p)
		s.sendBranchSkills(p, nil)
		msgs := <-got
		if msgs[0].Name != "self_info" || msgs[1].Name != "self_info_00" || msgs[2].Name != "branch_skill_data" {
			t.Fatalf("raw branch %d: got %s, %s, %s", tc.raw, msgs[0].Name, msgs[1].Name, msgs[2].Name)
		}
		for _, m := range []*gsproto.Msg{msgs[0], msgs[2]} {
			if br, ok := m.Fields.Int("branch"); !ok || br != tc.want {
				t.Fatalf("raw branch %d: %s.branch = %v (ok=%v), want %d", tc.raw, m.Name, br, ok, tc.want)
			}
		}
	}
}
