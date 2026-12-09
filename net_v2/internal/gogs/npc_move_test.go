package gogs

import (
	"math"
	"os"
	"testing"

	"samnet/internal/gsproto"
)

func TestNPCSetMove(t *testing.T) {
	var a, b npcTmpl
	a.setMove(1, 0, 1.1)
	b.setMove(0, 10, 3)
	if !a.patrol || a.patrolRange != npcDefaultPatrol || a.walkSpeed != 1.1 || b.patrol || b.patrolRange != 10 {
		t.Fatalf("%+v %+v", a, b)
	}
	if speedFixed(1.1) != 282 {
		t.Fatalf("speed %d", speedFixed(1.1))
	}
}

func TestNPCWander(t *testing.T) {
	n, w := testNPCSystem(t)
	var o *NPC
	for _, v := range w.npcs {
		o = v
		break
	}
	for _, v := range w.npcs {
		v.mv.on = false
	}
	o.mv = npcMover{on: true, rng: 5, speed: 2, homeX: o.X, homeZ: o.Z, timer: 1}
	homeX, homeZ := o.X, o.Z

	// Nobody sees it: it stays.
	for i := 0; i < 40; i++ {
		if out := n.moveTick(); len(out) != 0 {
			t.Fatalf("unwatched NPC moved: %v", out)
		}
	}
	if o.X != homeX || o.Z != homeZ {
		t.Fatal("unwatched NPC moved")
	}

	n.seen[7] = map[int64]bool{o.ID: true}
	var msgs []npcMoveMsg
	for i := 0; i < 200; i++ {
		msgs = append(msgs, n.moveTick()[7]...)
		if o.X < homeX-6 || o.X > homeX+6 || o.Z < homeZ-6 || o.Z > homeZ+6 {
			t.Fatalf("left the patrol box: (%v %v) home (%v %v)", o.X, o.Z, homeX, homeZ)
		}
	}
	if len(msgs) == 0 {
		t.Fatal("watched NPC never moved in 200 heartbeats")
	}
	moving := false
	for i, m := range msgs {
		if m.id != o.ID || m.speed != 512 {
			t.Fatalf("msg %d: %+v", i, m)
		}
		switch {
		case m.flags == moveFlagStop:
			moving = false
		case !moving && (m.flags != moveFlagFirst || m.useTime != 0):
			t.Fatalf("msg %d: the first move of a run must have use_time 0 and flag 0x10: %+v", i, m)
		case moving && (m.flags != 0 || m.useTime != 1000):
			t.Fatalf("msg %d: %+v", i, m)
		default:
			moving = true
		}
	}
	// The grid cell follows the NPC.
	found := false
	for _, v := range w.cells[o.cell] {
		found = found || v == o
	}
	if !found {
		t.Fatal("NPC not in its cell")
	}
	// The move encodes with the gs spec.
	m := msgs[0]
	if _, err := gsproto.Default().Encode(gsproto.S2C, "object_move", map[string]any{"id": m.id, "x": m.x, "y": m.y, "z": m.z,
		"flags": m.flags, "use_time": m.useTime, "speed": m.speed, "face_dir": m.dir}); err != nil {
		t.Fatal(err)
	}
}

func TestNPCCruiseStepTerrainAndStop(t *testing.T) {
	n, w := testNPCSystem(t)
	var o *NPC
	for _, v := range w.npcs {
		o = v
		break
	}
	o.X, o.Z = 0, 0
	o.mv = npcMover{on: true, rng: 5, speed: 3}
	o.mv.tx, o.mv.tz, o.mv.cruising = 4, 0, true
	a := n.cruiseStep(w, o)
	if len(a) != 1 || a[0].flags != moveFlagFirst || o.X != 3 || o.Z != 0 {
		t.Fatalf("step 1: %+v at %v %v", a, o.X, o.Z)
	}
	if o.Dir != 0 {
		t.Fatalf("dir east = 0, got %d", o.Dir)
	}
	b := n.cruiseStep(w, o)
	if len(b) != 1 || b[0].flags != moveFlagStop || math.Abs(float64(o.X-4)) > 1e-6 || o.mv.cruising {
		t.Fatalf("step 2: %+v at %v", b, o.X)
	}
}

// TestNPCWanderRealData: GOGS_GS_CONF / GOGS_GS_DATA as for TestNPCRealData.
func TestNPCWanderRealData(t *testing.T) {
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
	all := map[int64]bool{}
	for _, world := range []int32{2, 3, 7} {
		n.mu.Lock()
		w := n.world(world)
		on := 0
		for _, o := range w.npcs {
			all[o.ID] = true
			if o.mv.on {
				on++
			}
		}
		n.mu.Unlock()
		t.Logf("world %d: %d of %d NPCs and monsters wander (patroll_mode)", world, on, len(w.npcs))
	}
	n.seen[1] = all
	moves, movers := 0, map[int64]bool{}
	for i := 0; i < 120; i++ {
		for _, m := range n.moveTick()[1] {
			moves++
			movers[m.id] = true
		}
	}
	t.Logf("2 minutes with everybody watched: %d object_move from %d NPCs", moves, len(movers))
	if moves == 0 {
		t.Error("nobody moved")
	}
}
