package ctrl

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseDefaultLoginLinesConfig(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "gamesys.conf")
	const body = "[CtrlServer]\ndefault_login_lines = 2, 3, 4, 2, -1, 0, 5\n"
	if err := os.WriteFile(confPath, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(confPath)
	if err != nil {
		t.Fatal(err)
	}
	want := []int32{2, 3, 4, 5}
	if !reflect.DeepEqual(cfg.DefaultLoginLines, want) {
		t.Fatalf("DefaultLoginLines = %v, want %v", cfg.DefaultLoginLines, want)
	}
}

func TestPickLoginLine(t *testing.T) {
	hub := &LineHub{byLine: map[int32]*lineEntry{}}
	add := func(id int32, attr uint32, cur, limit int32) {
		le := &lineEntry{
			lineID:      id,
			attr:        attr,
			playerLimit: limit,
			peer:        &PeerConn{},
		}
		le.curPlayers.Store(cur)
		hub.byLine[id] = le
	}
	add(1, 0, 0, 3000)
	add(2, 0, 0, 50)
	add(3, 0, 0, 50)
	add(4, 1, 0, 50) // hidden
	add(5, 0, 50, 50) // full

	pref := []int32{2, 3, 4, 5}

	// Default login with empty preference behaves as PickLine(0): picks line 1.
	if got := hub.PickLoginLine(0, nil); got != 1 {
		t.Fatalf("PickLoginLine(0, nil) = %d, want 1", got)
	}
	// With preferred lines 2..5, empty line 2 wins even though line 1 has 0 players.
	if got := hub.PickLoginLine(0, pref); got != 2 {
		t.Fatalf("PickLoginLine(0, pref) = %d, want 2", got)
	}
	// Load balancing across preferred lines picks least loaded (line 3 has 0 vs line 2 has 1).
	hub.byLine[2].curPlayers.Store(1)
	if got := hub.PickLoginLine(0, pref); got != 3 {
		t.Fatalf("PickLoginLine(0, pref) after load = %d, want 3", got)
	}
	// Explicit request overrides preferred lines.
	if got := hub.PickLoginLine(1, pref); got != 1 {
		t.Fatalf("PickLoginLine(1, pref) = %d, want 1", got)
	}
	// When all visible preferred lines are full, falls back to line 1.
	hub.byLine[2].curPlayers.Store(50)
	hub.byLine[3].curPlayers.Store(50)
	if got := hub.PickLoginLine(0, pref); got != 1 {
		t.Fatalf("PickLoginLine(0, pref) fallback = %d, want 1", got)
	}
}
