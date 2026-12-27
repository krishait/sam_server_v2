package gsproto

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
)

func TestSpecLoads(t *testing.T) {
	s := Default()
	if len(s.All(C2S)) < 200 || len(s.All(S2C)) < 300 {
		t.Fatalf("too few commands: c2s=%d s2c=%d", len(s.All(C2S)), len(s.All(S2C)))
	}
	if c := s.Cmd(C2S, 1); c == nil || c.Name != "player_move" || !c.Known() {
		t.Fatalf("c2s 1 = %+v", c)
	}
}

// Every count must refer to a field decoded earlier (in the same or an
// enclosing list), otherwise the decoder can never resolve it.
func TestCountRefsResolve(t *testing.T) {
	s := Default()
	for _, d := range []Dir{C2S, S2C} {
		for id, c := range s.All(d) {
			checkRefs(t, d, id, c.Name, c.Fields, map[string]bool{})
		}
	}
}

func checkRefs(t *testing.T, d Dir, id uint16, name string, ns []*Node, seen map[string]bool) {
	local := map[string]bool{}
	for k := range seen {
		local[k] = true
	}
	for _, n := range ns {
		if n.countRef != "" && n.countRef != "@rest" && !local[n.countRef] {
			t.Errorf("%s %d %s: field %s count %q not defined before", d, id, name, n.N, n.countRef)
		}
		switch n.T {
		case "struct":
			checkRefs(t, d, id, name, n.Fields, local)
			for _, f := range n.Fields {
				local[f.N] = true
			}
		case "array":
			checkRefs(t, d, id, name, n.Elem, local)
		case "if":
			checkRefs(t, d, id, name, n.Then, local)
			checkRefs(t, d, id, name, n.Else, local)
		case "switch":
			for _, c := range n.Cases {
				checkRefs(t, d, id, name, c.Items, local)
			}
		}
		local[n.N] = true
	}
}

func TestPlayerMoveRoundTrip(t *testing.T) {
	s := Default()
	in := map[string]any{
		"info": map[string]any{"pos_x": 101.5, "pos_y": 2.25, "pos_z": -33.0, "world_tid": 1, "flags": 3, "use_time": 200, "speed": 600, "face_dir": 77},
	}
	b, err := s.Encode(C2S, "player_move", in)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 25 {
		t.Fatalf("len %d, want 25 (gs struct size)", len(b))
	}
	m := s.Decode(C2S, b)
	if m.Err != "" || m.Name != "player_move" {
		t.Fatalf("decode: %+v", m)
	}
	if v, _ := m.Fields.Int("speed"); v != 600 {
		t.Fatalf("speed %d", v)
	}
	if v, _ := m.Fields.Get("pos_z"); v.(float64) != -33 {
		t.Fatalf("pos_z %v", v)
	}
}

func TestPlayerMoveFloat32Precision(t *testing.T) {
	s := Default()
	wantX := float32(-82.123802)
	wantY := float32(29.534140)
	wantZ := float32(-173.865906)
	in := map[string]any{
		"info": map[string]any{
			"pos_x": wantX, "pos_y": wantY, "pos_z": wantZ,
			"world_tid": 141, "flags": 0, "use_time": 50, "speed": 600, "face_dir": 180,
		},
	}
	b, err := s.Encode(C2S, "player_move", in)
	if err != nil {
		t.Fatal(err)
	}
	m := s.Decode(C2S, b)
	if m.Err != "" || m.Name != "player_move" {
		t.Fatalf("decode: %+v", m)
	}
	for _, tc := range []struct {
		name string
		want float32
	}{
		{"pos_x", wantX},
		{"pos_y", wantY},
		{"pos_z", wantZ},
	} {
		v, ok := m.Fields.Get(tc.name)
		if !ok {
			t.Fatalf("missing %s", tc.name)
		}
		got := float32(v.(float64))
		if math.Float32bits(got) != math.Float32bits(tc.want) {
			t.Fatalf("%s: got %.9f (0x%08x), want %.9f (0x%08x)",
				tc.name, got, math.Float32bits(got), tc.want, math.Float32bits(tc.want))
		}
	}

	// Verify NaN and +Inf decode to 0 and marshal cleanly to JSON.
	for _, bad := range []float32{float32(math.NaN()), float32(math.Inf(1))} {
		b2, err := s.Encode(C2S, "player_move", map[string]any{
			"info": map[string]any{
				"pos_x": bad, "pos_y": bad, "pos_z": bad,
				"world_tid": 141, "flags": 0, "use_time": 50, "speed": 0, "face_dir": 0,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		m2 := s.Decode(C2S, b2)
		if m2.Err != "" {
			t.Fatalf("decode non-finite %v: %+v", bad, m2)
		}
		for _, k := range []string{"pos_x", "pos_y", "pos_z"} {
			v, _ := m2.Fields.Get(k)
			if f, ok := v.(float64); !ok || f != 0 {
				t.Fatalf("non-finite %v %s: got %#v, want 0", bad, k, v)
			}
		}
		if _, err := json.Marshal(m2); err != nil {
			t.Fatalf("json.Marshal non-finite %v: %v", bad, err)
		}
	}
}

func TestVariableC2S(t *testing.T) {
	s := Default()
	b, err := s.Encode(C2S, "move_multi_item", map[string]any{
		"where": 1,
		"req":   []any{map[string]any{"src_index": 1, "dst_index": 2, "amount": 5}, map[string]any{"src_index": 3, "dst_index": 4, "amount": 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 2+1+2+12 {
		t.Fatalf("len %d", len(b))
	}
	m := s.Decode(C2S, b)
	if m.Err != "" {
		t.Fatalf("%+v", m)
	}
	if v, _ := m.Fields.Int("req_total_count"); v != 2 {
		t.Fatalf("count %d", v)
	}
}

func TestS2CStringAndStructArrays(t *testing.T) {
	s := Default()
	c := s.ByName(S2C, "sync_furniture_info")
	if c == nil {
		t.Skip("sync_furniture_info not in spec")
	}
	b, err := c.Encode(map[string]any{
		"landmark_tid": 7, "home_tid": 8, "owner_id": int64(1234567890123), "owner_name": "Артем", "gender": 1,
		"infos": []any{map[string]any{"index": 1, "tid": 99, "previewId": 10001}},
		"maids": []any{map[string]any{"index": 2, "tid": 5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := s.Decode(S2C, b)
	if m.Err != "" {
		t.Fatalf("%s %+v", m.Err, m.Fields)
	}
	if v, _ := m.Fields.Get("owner_name"); v != "Артем" {
		t.Fatalf("owner_name %v", v)
	}
	j, _ := json.Marshal(m)
	t.Logf("%s", j)
}

func TestTaskSwitch(t *testing.T) {
	s := Default()
	c := s.ByName(S2C, "task_var_data")
	if c == nil {
		t.Skip("no task_var_data")
	}
	// reason 5 = TASK_SVR_NOTIFY_SLOT_SET_NUM -> slotID, slotNum
	b := binary.LittleEndian.AppendUint16(nil, c.ID)
	b = append(b, 5)
	b = binary.LittleEndian.AppendUint32(b, 1001)
	b = binary.LittleEndian.AppendUint32(b, 3)
	b = binary.LittleEndian.AppendUint32(b, 9)
	m := s.Decode(S2C, b)
	if m.Err != "" {
		t.Fatalf("%s %+v", m.Err, m.Fields)
	}
	if v, ok := m.Fields.Int("slotNum"); !ok || v != 9 {
		t.Fatalf("slotNum %v %v (%+v)", v, ok, m.Fields)
	}
}

func TestGarbageDoesNotPanic(t *testing.T) {
	s := Default()
	for _, d := range []Dir{C2S, S2C} {
		for id := range s.All(d) {
			for _, n := range []int{0, 1, 3, 7, 40} {
				b := binary.LittleEndian.AppendUint16(nil, id)
				for i := 0; i < n; i++ {
					b = append(b, 0xff)
				}
				_ = s.Decode(d, b)
			}
		}
	}
	_ = math.Pi
}
