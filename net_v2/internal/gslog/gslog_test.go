package gslog

import (
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/gsproto"
)

func TestRecordAndSearch(t *testing.T) {
	r, err := Open(Config{Path: filepath.Join(t.TempDir(), "j.sqlite"), SkipC2S: []int{2}, S2CCmds: []int{3}})
	if err != nil {
		t.Fatal(err)
	}
	spec := gsproto.Default()
	move, err := spec.Encode(gsproto.C2S, "player_move", map[string]any{"info": map[string]any{"speed": 500, "pos_x": 10.5}})
	if err != nil {
		t.Fatal(err)
	}
	r.C2S(1, 1024, 7, 1, move, false)
	r.C2S(1, 1024, 7, 1, []byte{2, 0, 1, 2, 3, 4, 5, 6, 7, 8}, false) // skipped (id 2)
	r.C2S(1, 2048, 8, 1, []byte{0, 0}, true)                          // logout, blocked
	r.S2C(1, 1024, 7, []byte{9, 0})                                   // not recorded (s2c off)
	r.S2C(1, 1024, 7, []byte{3, 0, 1})                                // recorded (s2c_cmds)
	r.Watch(4096, true)
	r.Multicast(1, []int64{1, 4096}, []byte{9, 0}) // recorded for the watched role only
	r.Close()

	r2, err := Open(Config{Path: r.cfg.Path})
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Close()
	rows, err := r2.Search(Query{Dir: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		for _, x := range rows {
			t.Logf("%+v %+v", x, x.Msg)
		}
		t.Fatalf("got %d rows, want 4", len(rows))
	}
	rows, _ = r2.Search(Query{Dir: DirC2S, Role: 1024})
	if len(rows) != 1 || rows[0].Msg.Name != "player_move" {
		t.Fatalf("role search: %+v", rows)
	}
	if v, _ := rows[0].Msg.Fields.Int("speed"); v != 500 {
		t.Fatalf("speed %d", v)
	}
	rows, _ = r2.Search(Query{Dir: -1, Text: "logout"})
	if len(rows) != 1 || rows[0].Flags != FlagBlocked {
		t.Fatalf("text search: %+v", rows)
	}
	top, err := r2.Top(time.Now().Add(-time.Hour), 0, 10)
	if err != nil || len(top) != 4 {
		t.Fatalf("top %v %+v", err, top)
	}
}
