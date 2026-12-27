package gogs

import (
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/gsproto"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

const arenaTestTid = 4301

// arenaHours makes it 12 o'clock for the programs started after it: gs sells
// the tickets from 12 to 14 and from 20 to 22 only.
func arenaHours(t *testing.T) {
	t.Setenv("TZ", fmt.Sprintf("TST%d", time.Now().UTC().Hour()-12))
}

// TestArenaCross is a fight on the arena one against one from the ticket to the
// way back: two servers with ctrl, gate and gogs, two players.
func TestArenaCross(t *testing.T) {
	gh := os.Getenv("GOGS_GROWTHHOST")
	if gh == "" {
		t.Skip("GOGS_GROWTHHOST not set")
	}
	arenaHours(t)
	withGrow := func(edit func(*Config)) func(*Config) {
		return func(c *Config) { edit(c); c.GrowthHost = gh }
	}
	edit, editCross := withGrow(platformLine(t)), withGrow(platformLine(t))
	st, detail := platformStore(t)
	roles := [2]int64{65537, 65538}
	platformRole(t, st, detail, "bot1", roles[0], "Alpha")
	platformRole(t, st, detail, "bot2", roles[1], "Beta")
	if err := st.WriteTx(func(tx *store.Tx) error {
		for _, id := range roles {
			if err := tx.Put("bag", uproto.KeyI64(id), enc(&uproto.RoleBag{Money: 100000, NormalCapacity: 60, EquipCapacity: 60, ServantCapacity: 60})); err != nil {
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
		c.CentralCS, c.CentralCtrlListen, c.ArenaMemberCount, c.ArenaAlwaysOpen = true, central, 1, true
	}, editCross)
	line, enter, gateHome := startTestCluster(t, st, 2, func(c *ctrl.Config) { c.CentralCtrlAddr, c.ArenaAlwaysOpen = central, true }, edit)
	for _, s := range []*Server{line, cross} {
		waitFor(t, "the arena in ctrl", func() bool { return s.Stats()["instance.registered"] > 0 })
	}
	var bots [2]*battleBot
	for i, uid := range []string{"bot1", "bot2"} {
		x := &battleBot{t: t, role: roles[i], regs: make(chan uproto.PlatformRegisterRe, 8), moves: make(chan uproto.ChangeCSRe, 8),
			asks: make(chan uproto.PlatformTeamInvite, 8)}
		x.b, x.s = enter(uid, x.role, x.frame)
		bots[i] = x
		waitFor(t, "self_info", func() bool { return x.s.Snapshot().Self.Known })
	}
	defer func() { bots[0].b.Close(); bots[1].b.Close() }()
	time.Sleep(time.Second)
	register := func(x *battleBot) int32 {
		t.Helper()
		if err := x.b.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: x.role, PlatformType: platformArena, TID: arenaTestTid}); err != nil {
			t.Fatal(err)
		}
		re := platformWaitFor(t, "the answer to the registration", x.regs)
		return re.Retcode
	}
	if ret := register(bots[0]); ret == 0 {
		t.Fatal("registered without a ticket")
	}
	for _, x := range bots {
		p := line.world.Get(x.role)
		if err := x.b.Send("pay_arena_ticket", map[string]any{"type": 1}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the ticket", func() bool { return arenaRec(line.detailOf(p).ArenaData)[1] == 1 })
	}
	time.Sleep(300 * time.Millisecond) // SyncArenaData
	for _, x := range bots {
		if ret := register(x); ret != 0 {
			t.Fatalf("registration: %#x", ret)
		}
	}
	for _, x := range bots {
		m := platformWaitFor(t, "the question before the match", x.asks)
		if err := x.b.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Roleid: x.role, PlatformType: m.PlatformType, TID: m.TID,
			PoolID: m.PoolID, WaitTeamID: m.WaitTeamID}); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range bots {
		x.follow(gateCross, 1)
	}
	var inst *instWorld
	var f *battleField
	var p [2]*Player
	for i, x := range bots {
		waitFor(t, "the arena", func() bool { inst, f = cross.arenaOf(x.role); return f != nil })
		p[i] = cross.world.Get(x.role)
		if v := arenaRec(cross.detailOf(p[i]).ArenaData); v[3] != 1 || v[2] != 0 || v[5] != 1 {
			t.Errorf("record on the arena %v", v)
		}
	}
	if a, b := cross.world.snap(p[0]), cross.world.snap(p[1]); f.players[roles[0]].side == f.players[roles[1]].side || dist2D(a.X, a.Z, b.X, b.Z) < 5 {
		t.Fatalf("sides %d and %d, places %.0f %.0f and %.0f %.0f", f.players[roles[0]].side, f.players[roles[1]].side, a.X, a.Z, b.X, b.Z)
	}
	status := func() int { cross.instSt().mu.Lock(); defer cross.instSt().mu.Unlock(); return f.status }
	for end := time.Now().Add(18 * time.Second); status() < battleStart && time.Now().Before(end); { // 15 s: it is not full
		time.Sleep(50 * time.Millisecond)
	}
	for _, x := range bots {
		waitFor(t, "arena_start", func() bool { return x.got("arena_start") == 1 })
	}
	if cross.sealOf(roles[0]) == 0 {
		t.Error("not sealed before it opens")
	}
	for end := time.Now().Add(10 * time.Second); status() < battleOpen && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
	}
	waitFor(t, "the open arena", func() bool { return status() == battleOpen && cross.sealOf(roles[0]) == 0 })
	time.Sleep(6 * time.Second) // nobody is counted out of the team
	cross.instSt().mu.Lock()
	for role, pl := range inst.players {
		if pl.leaving != 0 {
			t.Errorf("role %d is sent out, teams %v", role, f.teams)
		}
	}
	cross.instSt().mu.Unlock()
	if err := bots[0].b.SendRaw([]byte{41, 0}); err != nil { // leave_instance does nothing here
		t.Fatal(err)
	}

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
			t.Fatalf("revived on the arena (%v)", money)
		}
	}
	for _, x := range bots {
		waitFor(t, "the end of the fight", func() bool { return x.got("arena_kill_info") == 1 && x.got("arena_result") == 1 })
	}
	if f.win != f.players[roles[0]].side || cross.pkBits(p[0]) != 0 {
		t.Errorf("side %d won, PK %d", f.win, cross.pkBits(p[0]))
	}
	waitFor(t, "the counted win", func() bool { return arenaRec(cross.detailOf(p[0]).ArenaData)[2] == 1 })

	// the client would lie on the ground at home without it
	for end := time.Now().Add(40 * time.Second); bots[1].got("player_revival") == 0 && time.Now().Before(end); {
		time.Sleep(100 * time.Millisecond)
	}
	if n := bots[1].got("player_revival"); n != 1 {
		t.Errorf("the dead one stood up %d times", n)
	}
	for _, x := range bots { // sent home by the arena
		x.follow(gateHome, 2)
	}
	for i, x := range bots {
		waitFor(t, "the way back", func() bool { return line.world.Get(x.role) != nil })
		h := line.world.Get(x.role)
		if v := line.world.snap(h); v.WorldTid != 10 || math.Abs(float64(v.X+106)) > 1 || math.Abs(float64(v.Z-54)) > 1 {
			t.Errorf("back at %d (%.1f, %.1f)", v.WorldTid, v.X, v.Z)
		}
		win := int32(1 - i)
		if v := arenaRec(line.detailOf(h).ArenaData); v[1] != 1 || v[2] != win || v[3] != 1 || v[4] != win || v[5] != 1 {
			t.Errorf("record at home %v", v)
		}
		waitFor(t, "full HP", func() bool { a, ok := line.combat.actor(x.role); return ok && a.known && a.hp == a.maxHP })
		if ret := register(x); ret != 0 {
			t.Errorf("second registration: %#x", ret)
		}
	}
	waitFor(t, "the end of the arena", func() bool {
		cross.instSt().mu.Lock()
		f.timeout = min(f.timeout, 0) // or 20 s
		cross.instSt().mu.Unlock()
		return cross.instOfKey(inst.key) == nil && !cross.npcs.anySide()
	})
}
