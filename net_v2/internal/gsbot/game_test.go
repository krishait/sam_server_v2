package gsbot

import (
	"testing"

	"samnet/internal/gsproto"
)

// The action helpers must produce commands the spec decodes back.
func TestGameActionsEncode(t *testing.T) {
	spec := gsproto.Default()
	cases := []struct {
		name string
		vals map[string]any
	}{
		{"player_move", map[string]any{"info": map[string]any{"pos_x": 1.5, "pos_y": 2, "pos_z": 3, "world_tid": 101, "flags": 0, "use_time": 500, "speed": 600, "face_dir": 4}}},
		{"select_target", map[string]any{"id": 77}},
		{"service_hello", map[string]any{"id": 77}},
		{"cast_skill", map[string]any{"skill_id": 10, "target_id": 77, "pos_x": 1, "pos_y": 2, "pos_z": 3, "dir_x": 0, "dir_y": 0, "dir_z": 1, "param": 0}},
		{"pickup_matter", map[string]any{"mid": 5, "tid": 6}},
		{"get_inventory_data", map[string]any{"location": 0}},
		{"self_get_property", nil},
		{"query_npc_info", map[string]any{"count": 2, "id": []any{1, 2}}},
	}
	for _, c := range cases {
		data, err := spec.Encode(gsproto.C2S, c.name, c.vals)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		m := spec.Decode(gsproto.C2S, data)
		if m.Name != c.name || m.Err != "" || len(m.Rest) != 0 {
			t.Fatalf("%s decoded as %+v", c.name, m)
		}
	}
}

// The world model follows gs commands.
func TestStateFollowsS2C(t *testing.T) {
	spec := gsproto.Default()
	st := newState()
	feed := func(name string, vals map[string]any) {
		data, err := spec.Encode(gsproto.S2C, name, vals)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		st.apply(spec.Decode(gsproto.S2C, data))
	}
	feed("object_move", map[string]any{"id": 9, "x": 1, "y": 1, "z": 1})
	feed("npc_enter_world", map[string]any{"npcInfo": map[string]any{"nid": 9, "tid": 23112, "x": 10, "y": 0, "z": 20, "level": 90}})
	feed("object_move", map[string]any{"id": 9, "x": 11, "y": 0, "z": 21})
	snap := st.Snapshot()
	if len(snap.Objects) != 1 || snap.Objects[0].TID != 23112 || snap.Objects[0].X != 11 {
		t.Fatalf("objects = %+v", snap.Objects)
	}
	feed("object_leave_slice", map[string]any{"id": 9})
	if n := len(st.Snapshot().Objects); n != 0 {
		t.Fatalf("object not removed (%d left)", n)
	}
}
