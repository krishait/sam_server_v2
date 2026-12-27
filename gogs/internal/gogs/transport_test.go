package gogs

import (
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
)

func testTransport() *transportSys {
	return &transportSys{types: map[int32]int{2: 1, 3: 1, 21: 16},
		points: map[int32][]gamedata.TransPoint{
			2:  {{ID: 0, X: -93, Y: 3.2, Z: -138, Radius: 4}},
			3:  {{ID: 0, X: -120, Y: 0, Z: 44, Radius: 4}},
			21: {{ID: 1, X: 10, Y: 1, Z: 10, Radius: 3}},
		}, rnd: rand.New(rand.NewSource(1))}
}

func TestTransportTarget(t *testing.T) {
	tr := testTransport()
	for i := 0; i < 50; i++ {
		x, y, z, ok := tr.target(2, 0)
		d := math.Hypot(float64(x+93), float64(z+138))
		if !ok || math.Abs(d-4) > 1e-3 || y != 3.2+transportLiftY {
			t.Fatalf("2/0: %v %v %v %v (dist %v)", x, y, z, ok, d)
		}
	}
	for _, c := range [][2]int32{{2, 1}, {7, 0}, {21, 1}, {0, 0}, {-5, 0}} {
		if _, _, _, ok := tr.target(c[0], c[1]); ok {
			t.Fatalf("%v must be refused", c)
		}
	}
	var nilT *transportSys
	if _, _, _, ok := nilT.target(2, 0); ok {
		t.Fatal("no data: refused")
	}
}

func TestTransportMovesPlayer(t *testing.T) {
	s := New(DefaultConfig())
	s.trans = testTransport()
	a := &Player{RoleID: 1, WorldTid: 2, X: -90, Z: -135, visible: map[int64]bool{}}
	b := &Player{RoleID: 2, WorldTid: 2, X: -92, Z: -137, visible: map[int64]bool{}}
	for _, p := range []*Player{a, b} {
		s.world.add(p)
		s.world.markReady(p)
	}
	if !a.visible[2] {
		t.Fatal("a sees b before")
	}
	f := gsproto.Obj{{K: "target_world_tid", V: int32(3)}, {K: "transpoint_id", V: int32(0)}}
	s.handleTransport(a, f)
	v := s.world.snap(a)
	if v.WorldTid != 3 || math.Abs(math.Hypot(float64(v.X+120), float64(v.Z-44))-4) > 1e-3 {
		t.Fatalf("a after transport: %+v", v)
	}
	if a.visible[2] || b.visible[1] {
		t.Fatal("a and b must not see each other after a left the world")
	}
	s.handleTransport(b, gsproto.Obj{{K: "target_world_tid", V: int32(7)}, {K: "transpoint_id", V: int32(0)}})
	if st := s.Stats(); st["transport.ok"] != 1 || st["transport.refused"] != 1 || s.world.snap(b).WorldTid != 2 {
		t.Fatalf("stats %v, b %+v", st, s.world.snap(b))
	}
	// The replies encode with the gs spec.
	for name, vals := range map[string]map[string]any{
		"transport_re":      {"ret": transportFail},
		"object_notify_pos": {"x": v.X, "y": v.Y, "z": v.Z, "dir": uint8(3), "inst_id": int32(3), "reason": notifyTeleport},
	} {
		if _, err := s.spec.Encode(gsproto.S2C, name, vals); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestInstanceXMLPath(t *testing.T) {
	dir := t.TempDir()
	game, cfgDir := filepath.Join(dir, "game"), filepath.Join(dir, "config")
	for _, d := range []string{game, cfgDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	xml := filepath.Join(cfgDir, "InstanceInfoConfig.xml")
	if err := os.WriteFile(xml, []byte("<InstanceList/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{GSConf: filepath.Join(game, "gs.conf")}
	got := instanceXMLPath(cfg, "./config/InstanceInfoConfig.xml") // game/config missing -> ../config
	if filepath.Clean(got) != xml {
		t.Fatalf("got %s", got)
	}
	cfg.GSDataRoot = cfgDir
	if got := instanceXMLPath(cfg, "./config/InstanceInfoConfig.xml"); filepath.Clean(got) != xml {
		t.Fatalf("data root: got %s", got)
	}
}

// GOGS_GS_CONF=.../game/gs.conf (+ GOGS_GS_DATA=.../config)
func TestTransportRealData(t *testing.T) {
	conf := os.Getenv("GOGS_GS_CONF")
	if conf == "" {
		t.Skip("GOGS_GS_CONF not set")
	}
	tr, err := loadTransport(Config{GSConf: conf, GSDataRoot: os.Getenv("GOGS_GS_DATA")})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []int32{2, 3, 4, 6, 8, 10, 11, 12, 13, 20} {
		if _, _, _, ok := tr.target(w, 0); !ok {
			t.Errorf("world %d point 0 refused", w)
		}
	}
}

// TestTransportOnGround: the point of the "Мерзлота" (map 12) is a flat circle
// on a slope; the player lands on the ground, wherever on the circle, and not
// up to half a metre in it. So does who comes from another line.
func TestTransportOnGround(t *testing.T) {
	s := exclusiveServer(t, os.Getenv("GOGS_SKILLHOST"))
	p := exclusivePlayer(s, 1208, 80, 4, -14, 14.4, -40)
	low := 0
	for i := 0; i < 24; i++ {
		to := int32(12)
		if i%2 != 0 {
			to = 4
		}
		s.handleTransport(p, gsproto.Obj{{K: "target_world_tid", V: to}, {K: "transpoint_id", V: int32(0)}})
		waitFor(t, "the other map", func() bool { return s.world.snap(p).WorldTid == to })
		v := s.world.snap(p)
		h, ok := s.npcs.groundY(to, v.X, v.Z)
		if !ok || v.Y < h || v.Y > h+0.6 {
			t.Fatalf("map %d: at %.2f %.2f %.2f, the ground is %.2f", to, v.X, v.Y, v.Z, h)
		}
		if to == 12 && h > -2.8+transportLiftY {
			low++
		}
	}
	if low == 0 {
		t.Fatal("the test did not meet the slope")
	}
}
