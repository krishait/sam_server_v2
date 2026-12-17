package ctrl

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"samnet/internal/uproto"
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

func TestHandlePlayerLoginPrefersDefaultLoginLines(t *testing.T) {
	h := startSwitchHarness(t, 1, 2)
	h.srv.cfg.DefaultLoginLines = []int32{2, 3, 4, 5}
	h.srv.worlds.Register(&uproto.WorldRegister{LineID: 1, WorldTid: 2, MaxPlayerCount: 1000})

	// Seed two cached roles: one in world 2 (hosted only on line 1) and one in world 9 (unregistered).
	for _, r := range []struct {
		id    int64
		world int32
	}{{131072, 9}, {131073, 2}} {
		h.srv.roles.SetCached(r.id, uproto.NetRoleInfo{Id: r.id, WorldTid: r.world}, uproto.FriendList{}, uproto.MessageBoard{}, []byte("acc"))
	}

	// Role in unregistered world 9 with LineID 0 must go to line 2, not line 1.
	_ = h.gate.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid:     131072,
		GateID:     1,
		UclientSid: 601,
	})
	var pl1 uproto.PlayerLogin
	if err := decodeProto(waitFrame(t, h.frames[2], uproto.TypePlayerLogin, "world 9 login on line 2"), &pl1); err != nil {
		t.Fatal(err)
	}
	if pl1.LineID != 2 || pl1.WorldTid != 9 {
		t.Fatalf("world 9 login = %+v, want LineID=2 WorldTid=9", pl1)
	}
	noFrame(t, h.frames[1], uproto.TypePlayerLogin, 50*time.Millisecond, "world 9 login must not hit line 1")

	// Role in world 2 (registered on line 1) with LineID 0 also prefers line 2 when DefaultLoginLines is configured.
	_ = h.gate.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid:     131073,
		GateID:     1,
		UclientSid: 602,
	})
	var pl2 uproto.PlayerLogin
	if err := decodeProto(waitFrame(t, h.frames[2], uproto.TypePlayerLogin, "world 2 login on line 2"), &pl2); err != nil {
		t.Fatal(err)
	}
	if pl2.LineID != 2 {
		t.Fatalf("world 2 login LineID = %d, want 2", pl2.LineID)
	}

	// Explicit LineID 1 still routes to line 1.
	_ = h.gate.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid:     131073,
		LineID:     1,
		GateID:     1,
		UclientSid: 603,
	})
	var pl3 uproto.PlayerLogin
	if err := decodeProto(waitFrame(t, h.frames[1], uproto.TypePlayerLogin, "explicit line 1 login"), &pl3); err != nil {
		t.Fatal(err)
	}
	if pl3.LineID != 1 {
		t.Fatalf("explicit login LineID = %d, want 1", pl3.LineID)
	}
}
