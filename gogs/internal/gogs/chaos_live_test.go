package gogs

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/gsproto"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

const chaosTestTid = 7250

// chaosDay is what the role got today of the item with a limit (SacrificeData).
func chaosDay(b []byte) (n int32) {
	const at = 1 + 5*5 + 5*8 + 1 + 8
	if len(b) <= at {
		return 0
	}
	for i := 0; i < int(b[at]); i++ {
		if o := at + 1 + 8*i; len(b) >= o+8 && binary.LittleEndian.Uint32(b[o:]) == 7248 {
			n = int32(binary.LittleEndian.Uint32(b[o+4:]))
		}
	}
	return n
}

// TestChaosCross is the chaos war from the registration to the way back, two
// servers and two players: once to the death, once with a lost connection.
func TestChaosCross(t *testing.T) {
	gh := os.Getenv("GOGS_GROWTHHOST")
	if gh == "" {
		t.Skip("GOGS_GROWTHHOST not set")
	}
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
		for _, id := range roles {
			if err := tx.Put("bag", uproto.KeyI64(id), enc(&uproto.RoleBag{NormalCapacity: 60, EquipCapacity: 60, ServantCapacity: 60,
				NormalBackpack: []uproto.RoleItem{{Id: 2115, Pos: 0, TotalCount: 2, MaxCount: 99}}})); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	stCross, _ := platformStore(t)
	central := freeAddr(t)
	cross, _, gateCross := startTestCluster(t, stCross, 100, func(c *ctrl.Config) {
		c.CentralCS, c.CentralCtrlListen, c.ChaosWarMemberCount = true, central, 2
	}, editCross)
	line, enter, gateHome := startTestCluster(t, st, 2, func(c *ctrl.Config) { c.CentralCtrlAddr = central }, edit)
	for _, s := range []*Server{line, cross} {
		waitFor(t, "the wars in ctrl", func() bool { return s.Stats()["instance.registered"] > 0 })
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
	var inst *instWorld
	var f *battleField
	var p [2]*Player
	status := func() int { cross.instSt().mu.Lock(); defer cross.instSt().mu.Unlock(); return f.status }
	// war brings both from the registration to the open war
	war := func(tickets int64) {
		t.Helper()
		for _, x := range bots {
			if err := x.b.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: x.role, PlatformType: platformChaos, TID: chaosTestTid}); err != nil {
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
			waitFor(t, "the war", func() bool { inst, f = cross.battleOf(x.role); return f != nil })
			p[i] = cross.world.Get(x.role)
			if n := have(cross, x.role, 2115); n != tickets {
				t.Errorf("%d tickets left, want %d", n, tickets)
			}
		}
		if a, b := cross.world.snap(p[0]), cross.world.snap(p[1]); dist2D(a.X, a.Z, b.X, b.Z) < 5 {
			t.Errorf("both start at %.0f %.0f", a.X, a.Z)
		}
		cross.instSt().mu.Lock()
		f.timeout = min(f.timeout, 3) // not 15 s
		cross.instSt().mu.Unlock()
		for _, x := range bots {
			waitFor(t, "chaos_war_start", func() bool { return x.got("chaos_war_start") == 1 })
		}
		if cross.sealOf(roles[0]) == 0 {
			t.Error("not sealed before it opens")
		}
		for end := time.Now().Add(10 * time.Second); status() < battleOpen && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
		waitFor(t, "the open war", func() bool {
			return status() == battleOpen && cross.sealOf(roles[0]) == 0 && cross.sealOf(roles[1]) == 0
		})
	}
	home := func(x *battleBot, item, item2 int64) {
		t.Helper()
		waitFor(t, "the way back", func() bool { return line.world.Get(x.role) != nil })
		h := line.world.Get(x.role)
		if v := line.world.snap(h); v.WorldTid != 10 || math.Abs(float64(v.X+106)) > 1 || math.Abs(float64(v.Z-54)) > 1 {
			t.Errorf("back at %d (%.1f, %.1f)", v.WorldTid, v.X, v.Z)
		}
		if a, b, day := have(line, x.role, 2102), have(line, x.role, 2101), chaosDay(line.detailOf(h).SacrificeData); a != item || b != item2 || int64(day) != item {
			t.Errorf("role %d: back with %d and %d, %d counted; want %d and %d", x.role, a, b, day, item, item2)
		}
	}

	war(1)
	if v, ok := cross.instWorldStatus(p[0], inst.key); !ok || v["worldType"] != chaosWorldType || v["param2"].(int) < 800 {
		t.Errorf("world_status %v", v)
	}
	if err := bots[0].b.SendRaw([]byte{41, 0}); err != nil { // leave_instance does nothing here
		t.Fatal(err)
	}
	waitFor(t, "the mines of the first phase", func() bool {
		rs := cross.rewardSt()
		rs.mu.Lock()
		defer rs.mu.Unlock()
		n := 0
		for _, m := range rs.matters {
			n += b2i(m.world == inst.key && m.mine != nil)
		}
		return n > 50
	})
	cross.chaosElement(p[1], 7799)
	cross.chaosElement(p[1], 7799)
	cross.chaosElement(p[1], 7801)
	v := cross.world.snap(p[1])
	cross.world.move(p[0], v.WorldTid, v.X+1, v.Y, v.Z, 0)
	cross.combat.sendPos(roles[0], v.WorldTid, v.X+1, v.Y, v.Z, 0)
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
	for _, money := range []bool{true, false} {
		if cross.resurrect(p[1], money); !cross.isDead(p[1]) {
			t.Fatalf("revived in the war (%v)", money)
		}
	}
	for _, x := range bots {
		waitFor(t, "the news of the death", func() bool { return x.got("chaos_war_info") == 1 })
	}
	waitFor(t, "the award of the second place", func() bool { return bots[1].got("chaos_war_result") == 1 && have(cross, roles[1], 2102) == 10400 })
	if n := cross.Stats()["chaos.element_dropped"]; n != 3 {
		t.Errorf("%d elements dropped, want 3", n)
	}
	if status() != battleOpen || bots[0].got("chaos_war_result") != 0 || cross.pkBits(p[0]) != 0 {
		t.Errorf("status %d, PK %d", status(), cross.pkBits(p[0]))
	}
	bots[1].follow(gateHome, 2) // 8 s
	home(bots[1], 10400, 4000)
	waitFor(t, "the award of the first place", func() bool { return bots[0].got("chaos_war_result") == 1 && have(cross, roles[0], 2102) == 16000 })
	bots[0].follow(gateHome, 2) // 10 s
	home(bots[0], 16000, 5000)
	waitFor(t, "full HP", func() bool { a, ok := line.combat.actor(roles[1]); return ok && a.known && !a.dead && a.hp == a.maxHP })

	war(0)
	bots[1].b.Close()
	waitFor(t, "the lost one gone", func() bool { return cross.world.Get(roles[1]) == nil })
	waitFor(t, "the news of the loss", func() bool { return bots[0].got("chaos_war_info") == 1 && bots[0].got("chaos_war_result") == 1 })
	bots[0].follow(gateHome, 2)
	home(bots[0], 32000, 10000)
	bots[1].b, bots[1].s = enter(uids[1], roles[1], bots[1].frame)
	home(bots[1], 15600, 6000)

	if err := bots[0].b.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: roles[0], PlatformType: platformChaos, TID: chaosTestTid}); err != nil {
		t.Fatal(err)
	}
	if re := platformWaitFor(t, "the answer to the registration", bots[0].regs); re.Retcode != errInstItem {
		t.Errorf("registration without a ticket: %+v", re)
	}
	waitFor(t, "the end of the war", func() bool {
		cross.instSt().mu.Lock()
		f.timeout = min(f.timeout, 0) // or 20 s
		cross.instSt().mu.Unlock()
		return cross.instOfKey(inst.key) == nil
	})
}
