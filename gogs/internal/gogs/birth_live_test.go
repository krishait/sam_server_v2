package gogs

import (
	"math"
	"os"
	"testing"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/gsproto"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

const birthTestTid = 13807

// TestBirthCross is the transformation battle from the registration to the way
// back, two servers and two players: once to its end, once with one who loses
// the connection and one who leaves.
func TestBirthCross(t *testing.T) {
	gh := os.Getenv("GOGS_GROWTHHOST")
	if gh == "" {
		t.Skip("GOGS_GROWTHHOST not set")
	}
	instNow = func() time.Time { return time.Date(2026, 12, 24, 19, 30, 0, 0, time.Local) } // open 19:00-19:59
	defer func() { instNow = time.Now }()
	withGrow := func(edit func(*Config)) func(*Config) {
		return func(c *Config) { edit(c); c.GrowthHost = gh }
	}
	edit, editCross := withGrow(platformLine(t)), withGrow(platformLine(t))
	st, detail := platformStore(t)
	roles := [2]int64{65537, 65538}
	uids := [2]string{"bot1", "bot2"}
	platformRole(t, st, detail, uids[0], roles[0], "Alpha")
	platformRole(t, st, detail, uids[1], roles[1], "Beta")
	if err := st.WriteTx(func(tx *store.Tx) error {
		return tx.Put("bag", uproto.KeyI64(roles[1]), enc(&uproto.RoleBag{NormalCapacity: 60, EquipCapacity: 60, ServantCapacity: 60,
			NormalBackpack: []uproto.RoleItem{{Id: 1615, Pos: 0, TotalCount: 50, MaxCount: 99}}}))
	}); err != nil {
		t.Fatal(err)
	}
	stCross, _ := platformStore(t)
	central := freeAddr(t)
	cross, _, gateCross := startTestCluster(t, stCross, 100, func(c *ctrl.Config) {
		c.CentralCS, c.CentralCtrlListen, c.EachBirthMemberCount, c.ArenaAlwaysOpen = true, central, 2, true
	}, editCross)
	line, enter, gateHome := startTestCluster(t, st, 2, func(c *ctrl.Config) { c.CentralCtrlAddr = central }, edit)
	for _, s := range []*Server{line, cross} {
		waitFor(t, "the battles in ctrl", func() bool { return s.Stats()["instance.registered"] > 0 })
	}
	var bots [2]*battleBot
	for i, uid := range uids {
		x := &battleBot{t: t, role: roles[i], regs: make(chan uproto.PlatformRegisterRe, 8), moves: make(chan uproto.ChangeCSRe, 8)}
		x.b, x.s = enter(uid, x.role, x.frame)
		bots[i] = x
		waitFor(t, "self_info", func() bool { return x.s.Snapshot().Self.Known })
	}
	defer func() { bots[0].b.Close(); bots[1].b.Close() }()
	time.Sleep(time.Second)

	have := func(s *Server, role int64, tid int32) int64 {
		p := s.world.Get(role)
		if p == nil {
			return -1
		}
		b := s.bagOf(p)
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.itemCount(tid)
	}
	n := cross.npcs
	var inst *instWorld
	var f *battleField
	var p [2]*Player
	status := func() int { cross.instSt().mu.Lock(); defer cross.instSt().mu.Unlock(); return f.status }
	player := func(i int) battlePlayer {
		cross.instSt().mu.Lock()
		defer cross.instSt().mu.Unlock()
		return *f.players[roles[i]]
	}
	hurry := func(secs int) {
		cross.instSt().mu.Lock()
		f.timeout = min(f.timeout, secs)
		cross.instSt().mu.Unlock()
	}
	put := func(i int, x, y, z float32) {
		cross.world.move(p[i], inst.key, x, y, z, 0)
		cross.combat.sendPos(roles[i], inst.key, x, y, z, 0)
	}
	shape := func(i int) int32 { a, _ := cross.combat.actor(roles[i]); return int32(a.shape) }
	transformed := func(i int) bool { v := shape(i); return v >= 14104 && v <= 14106 }
	// atMarker: the player stands where he came in.
	atMarker := func(i int) bool {
		x, _, z, _, ok := cross.chaosEntry(inst, player(i).seat)
		v := cross.world.snap(p[i])
		return ok && dist2D(v.X, v.Z, x, z) < 3
	}
	battle := func() {
		t.Helper()
		for _, x := range bots {
			if err := x.b.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: x.role, PlatformType: platformBirth, TID: birthTestTid}); err != nil {
				t.Fatal(err)
			}
			if re := platformWaitFor(t, "the answer to the registration", x.regs); re.Retcode != 0 {
				t.Fatalf("registration: %+v", re)
			}
		}
		for _, x := range bots {
			x.follow(gateCross, 1)
		}
		for i, x := range bots {
			waitFor(t, "the battle", func() bool { inst, f = cross.battleOf(x.role); return f != nil })
			p[i] = cross.world.Get(x.role)
			if !atMarker(i) {
				t.Errorf("role %d is not at his marker", x.role)
			}
		}
		if player(0).seat == player(1).seat {
			t.Error("both have one marker")
		}
		hurry(2) // not 5 s
		for i, x := range bots {
			waitFor(t, "each_birth_inst_start", func() bool { return x.got("each_birth_inst_start") == 1 })
			if cross.sealOf(roles[i]) != 0 {
				t.Error("sealed before it opens")
			}
		}
		for end := time.Now().Add(10 * time.Second); status() < battleOpen && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
		if status() != battleOpen {
			t.Fatalf("status %d", status())
		}
	}
	// cast lets the first monster of a kind use a skill of the script now.
	cast := func(tid uint32, skill int32) (x, y, z float32, dir uint8) {
		t.Helper()
		n.mu.Lock()
		defer n.mu.Unlock()
		for _, o := range n.worlds[inst.key].npcs {
			if o.TID == tid {
				n.ext.casts = append(n.ext.casts, npcCastReq{npc: o.ID, target: 14108, skill: skill, level: 1})
				return o.X, o.Y, o.Z, o.Dir
			}
		}
		t.Fatalf("no monster %d", tid)
		return
	}
	home := func(x *battleBot, items int64) {
		t.Helper()
		waitFor(t, "the way back", func() bool { return line.world.Get(x.role) != nil })
		h := line.world.Get(x.role)
		if v := line.world.snap(h); v.WorldTid != 10 || math.Abs(float64(v.X+106)) > 1 || math.Abs(float64(v.Z-54)) > 1 {
			t.Errorf("back at %d (%.1f, %.1f)", v.WorldTid, v.X, v.Z)
		}
		if k := have(line, x.role, 2166); k != items {
			t.Errorf("role %d: back with %d, want %d", x.role, k, items)
		}
		waitFor(t, "full HP and the own shape", func() bool {
			a, ok := line.combat.actor(x.role)
			return ok && a.known && !a.dead && a.hp == a.maxHP && a.shape == 0
		})
	}

	battle()
	if v, ok := cross.instWorldStatus(p[0], inst.key); !ok || v["worldType"] != birthWorldType || v["param2"].(int) < 280 {
		t.Errorf("world_status %v", v)
	}
	for i := range bots {
		waitFor(t, "the transformation", func() bool { return transformed(i) })
	}

	// the stones around 14204 fly in circles of 1.5, 3, 4.5 and 6 m, the second one starts behind it
	x, y, z, dir := cast(14204, 1707)
	a := float64(dir) * math.Pi / 128
	put(0, x-3*float32(math.Cos(a)), y, z-3*float32(math.Sin(a)))
	waitFor(t, "a stone", func() bool { a, _ := cross.combat.actor(roles[0]); return a.hp < a.maxHP })
	// the wave of 14283 makes something else of who stands there
	x, y, z, _ = cast(14283, 1706)
	put(0, x, y, z)
	waitFor(t, "the wave", func() bool { return shape(0) != 0 && !transformed(0) })

	// far from the arena nobody lives
	put(1, -7, y, 81)
	waitFor(t, "the death outside", func() bool { return cross.isDead(p[1]) })
	cross.resurrect(p[1], true)
	if !cross.isDead(p[1]) {
		t.Error("revived without a wait")
	}
	cross.combat.mu.Lock()
	cross.combat.actors[roles[1]].deathAt = time.Now().Add(-time.Minute) // not 7 s
	cross.combat.mu.Unlock()
	cross.resurrect(p[1], true)
	if cross.isDead(p[1]) || !atMarker(1) {
		t.Error("not revived at his marker")
	}
	if b := player(1); b.deaths != 1 || b.score != 0 || bots[0].got("each_birth_inst_kill_info") != 0 {
		t.Errorf("after the death outside: %d deaths, %d points", b.deaths, b.score)
	}

	v := cross.world.snap(p[1])
	put(0, v.X+1, v.Y, v.Z)
	cross.combat.link.send(0x09, (&skillW{}).i64(roles[0]).f32(1))
	cross.combat.link.send(0x09, (&skillW{}).i64(roles[1]).f32(0.03)) // or it takes minutes
	for end := time.Now().Add(40 * time.Second); !cross.isDead(p[1]); {
		if time.Now().After(end) {
			a, _ := cross.combat.actor(roles[1])
			t.Fatalf("the other one lives: %+v, %v", a, bots[0].s.Snapshot().Counts)
		}
		cross.handleCombatCmd(p[0], "select_target", gsproto.Obj{{K: "id", V: roles[1]}})
		for _, id := range []uint16{53, 54, 1731, 1732} {
			v = cross.world.snap(p[1])
			cross.handleCombatCmd(p[0], "cast_skill", gsproto.Obj{{K: "skill_id", V: id}, {K: "target_id", V: roles[1]},
				{K: "pos_x", V: v.X}, {K: "pos_y", V: v.Y}, {K: "pos_z", V: v.Z}, {K: "param", V: int8(0)}})
			time.Sleep(700 * time.Millisecond)
		}
	}
	for _, x := range bots {
		waitFor(t, "the news of the death", func() bool { return x.got("each_birth_inst_kill_info") == 1 })
	}
	if k, d := player(0), player(1); k.score != 1 || k.kills != 1 || d.deaths != 2 || cross.pkBits(p[0]) != 0 {
		t.Errorf("%d points, %d kills, %d deaths, PK %d", k.score, k.kills, d.deaths, cross.pkBits(p[0]))
	}
	was, at := have(cross, roles[1], 1615), cross.world.snap(p[1])
	cross.resurrect(p[1], false)
	if now := cross.world.snap(p[1]); cross.isDead(p[1]) || now.X != at.X || now.Z != at.Z {
		t.Error("not revived where he fell")
	}
	waitFor(t, "the price of the revival", func() bool { return have(cross, roles[1], 1615) < was })

	hurry(1) // not 300 s
	for i, n := range []int64{30, 20} {
		waitFor(t, "the result and the award", func() bool { return bots[i].got("each_birth_inst_result") == 1 && have(cross, roles[i], 2166) == n })
		if cross.sealOf(roles[i]) != 0 {
			t.Error("sealed after the end")
		}
	}
	bots[0].follow(gateHome, 2) // 10 s
	bots[1].follow(gateHome, 2)
	home(bots[0], 30)
	home(bots[1], 20)

	battle()
	bots[1].b.Close()
	waitFor(t, "the lost one gone", func() bool { return cross.world.Get(roles[1]) == nil })
	if b := player(1); b.deaths != 1 {
		t.Errorf("%d deaths of the lost one", b.deaths)
	}
	if err := bots[0].b.SendRaw([]byte{41, 0}); err != nil { // leave_instance
		t.Fatal(err)
	}
	bots[0].follow(gateHome, 2)
	home(bots[0], 30)
	bots[1].b, bots[1].s = enter(uids[1], roles[1], bots[1].frame)
	home(bots[1], 20)
	waitFor(t, "the end of the empty battle", func() bool {
		hurry(0) // or 60 s and 20 s
		cross.instSt().mu.Lock()
		f.empty = max(f.empty, 60)
		cross.instSt().mu.Unlock()
		return cross.instOfKey(inst.key) == nil
	})
}
