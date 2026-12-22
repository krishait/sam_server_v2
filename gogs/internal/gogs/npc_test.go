package gogs

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
)

// testNPCSystem spawns the c1 map of the gamedata test data with made-up
// templates (no data_base.bytes needed).
func testNPCSystem(t *testing.T) (*npcSystem, *npcWorld) {
	t.Helper()
	g, err := gamedata.LoadObjGen(filepath.Join("..", "..", "..", "net_v2", "internal", "gamedata", "testdata", "c1_objgen.bytes"))
	if err != nil {
		t.Fatal(err)
	}
	n := &npcSystem{radius: 60, tmpls: map[uint32]npcTmpl{}, worlds: map[int32]*npcWorld{},
		disabled: map[int32]bool{}, seen: map[int64]map[int64]bool{}, rnd: rand.New(rand.NewSource(1))}
	for _, a := range g.Areas {
		for _, gen := range a.Gens {
			n.tmpls[gen.TID] = npcTmpl{ok: true, level: 7, faction: 1024, hp: 500, strongMin: 1, strongMax: 1}
			n.tmpls[gen.TID|1<<31] = npcTmpl{ok: true, service: true, level: 1, hp: 100, strongMin: 1, strongMax: 1}
		}
	}
	w := &npcWorld{tid: 101, npcs: map[int64]*NPC{}, cells: map[cellKey][]*NPC{}, skipped: map[string]int{}}
	n.worlds[101] = w
	n.loadSpawners(w, g)
	if len(w.npcs) == 0 {
		t.Fatalf("nothing spawned: %v", w.skipped)
	}
	return n, w
}

func TestNPCSpawnAndView(t *testing.T) {
	n, w := testNPCSystem(t)
	var o *NPC
	for _, v := range w.npcs {
		o = v
		break
	}
	if o.ID>>56 != 1 || int32(o.ID>>40&0xffff) != 101 || o.Level != 7 || o.MaxHP != 500 {
		t.Fatalf("npc %+v", o)
	}
	entered, left := n.view(1, 101, o.X, o.Z)
	found := false
	for _, e := range entered {
		found = found || e == o
	}
	if !found || len(left) != 0 {
		t.Fatalf("player at the npc: entered %d (has it %v), left %d", len(entered), found, len(left))
	}
	if again, gone := n.view(1, 101, o.X, o.Z); len(again) != 0 || len(gone) != 0 {
		t.Fatalf("same place again: %d %d", len(again), len(gone))
	}
	if n.get(1, o.ID) != o || n.get(2, o.ID) != nil {
		t.Fatal("get: only for the player that sees it")
	}
	_, gone := n.view(1, 101, o.X+10000, o.Z)
	if len(gone) != len(entered) {
		t.Fatalf("far away: left %d of %d", len(gone), len(entered))
	}
	n.forget(1)
	if len(n.seen) != 0 {
		t.Fatal("forget")
	}
}

func TestNPCControllerOff(t *testing.T) {
	g, err := gamedata.LoadObjGen(filepath.Join("..", "..", "..", "net_v2", "internal", "gamedata", "testdata", "c1_objgen.bytes"))
	if err != nil {
		t.Fatal(err)
	}
	_, all := testNPCSystem(t)
	n, _ := testNPCSystem(t)
	for _, c := range g.Controllers {
		n.disabled[c.CID] = true
	}
	w := &npcWorld{tid: 102, npcs: map[int64]*NPC{}, cells: map[cellKey][]*NPC{}, skipped: map[string]int{}}
	n.loadSpawners(w, g)
	if len(w.npcs) >= len(all.npcs) && w.skipped["controller off in ext conf"] == 0 {
		t.Fatalf("controllers off: %d npcs (all on: %d), skipped %v", len(w.npcs), len(all.npcs), w.skipped)
	}
}

func TestDirByte(t *testing.T) {
	for _, c := range []struct {
		v    [3]float32
		want uint8
	}{{[3]float32{1, 0, 0}, 0}, {[3]float32{0, 0, 1}, 64}, {[3]float32{-1, 0, 0}, 128}, {[3]float32{0, 0, -1}, 192}} {
		if got := dirByte(c.v); got != c.want {
			t.Errorf("dir %v = %d, want %d", c.v, got, c.want)
		}
	}
}

// TestNPCRealData loads a real server's data when GOGS_GS_CONF (gs.conf) and
// GOGS_GS_DATA (the config folder) are set, e.g. server_old/server2.
func TestNPCRealData(t *testing.T) {
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" || data == "" {
		t.Skip("GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf = conf, data, os.Getenv("GOGS_GS_EXT")
	n, err := loadNPCSystem(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, world := range []int32{2, 3, 7} {
		n.mu.Lock()
		w := n.world(world)
		n.mu.Unlock()
		monsters, service, high := 0, 0, 0
		for _, o := range w.npcs {
			if o.Service {
				service++
			} else {
				monsters++
			}
			if y, ok := w.terrain.HeightAt(o.X, o.Z); ok && (o.Y-y > 5 || y-o.Y > 5) {
				high++
			}
		}
		t.Logf("world %d: %d monsters, %d service NPCs, %d more than 5 m off the terrain, skipped %v", world, monsters, service, high, w.skipped)
		if monsters == 0 {
			t.Errorf("world %d: no monsters", world)
		}
	}
	if y, ok := n.groundY(7, 90, -100); !ok || y > 5 || y < -5 {
		t.Errorf("ground of world 7 at 90,-100: %v %v", y, ok)
	}
}

func TestNPCInfoListEncodes(t *testing.T) {
	_, w := testNPCSystem(t)
	var list []any
	var first *NPC
	for _, o := range w.npcs {
		if first == nil {
			first = o
		}
		list = append(list, map[string]any{"infoList": npcInfo(o)})
		if len(list) == 3 {
			break
		}
	}
	s := New(DefaultConfig())
	data, err := s.spec.Encode(gsproto.S2C, "npc_info_list", map[string]any{"count": len(list), "infoList": list})
	if err != nil {
		t.Fatal(err)
	}
	m := s.spec.Decode(gsproto.S2C, data)
	if m.Name != "npc_info_list" || m.Err != "" {
		t.Fatalf("decode: %+v", m)
	}
	if n, _ := m.Fields.Int("count"); n != 3 {
		t.Fatalf("count %d", n)
	}
	arr, _ := m.Fields.Get("infoList")
	el, _ := arr.([]any)
	if len(el) != 3 {
		t.Fatalf("infoList %T %v", arr, arr)
	}
	if nid, _ := el[0].(gsproto.Obj).Int("nid"); nid != first.ID {
		t.Fatalf("first nid %x, want %x", nid, first.ID)
	}
	if _, err := s.spec.Encode(gsproto.S2C, "npc_info_00", map[string]any{"idNPC": first.ID, "hp": 5, "maxHp": 5}); err != nil {
		t.Fatal(err)
	}
}
