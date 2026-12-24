package gogs

import (
	"context"
	"math"
	"testing"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/gnet"
	"samnet/internal/gsbot"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

const battleTestTid = 11157 // one against one on the map of the big battlefield

// battleBot is a player who goes from the own server to the cross one and back.
type battleBot struct {
	t     *testing.T
	role  int64
	b     *gsbot.Bot
	s     *gsbot.State
	regs  chan uproto.PlatformRegisterRe
	moves chan uproto.ChangeCSRe
	asks  chan uproto.PlatformTeamInvite // the arena asks before the match, nil: not wanted
}

func (x *battleBot) frame(typ uint32, body []byte) {
	r := gnet.NewReader(body)
	switch typ {
	case uproto.TypePlatformRegisterRe:
		var m uproto.PlatformRegisterRe
		if m.Decode(r) == nil {
			x.regs <- m
		}
	case uproto.TypeChangeCSRe:
		var m uproto.ChangeCSRe
		if m.Decode(r) == nil {
			x.moves <- m
		}
	case uproto.TypePlatformTeamInvite:
		var m uproto.PlatformTeamInvite
		if x.asks != nil && m.Decode(r) == nil {
			x.asks <- m
		}
	}
}

func (x *battleBot) follow(gate string, flag uint8) {
	x.t.Helper()
	re := platformWaitFor(x.t, "the change of the server", x.moves)
	if re.Retcode != 0 || re.Flag != flag {
		x.t.Fatalf("role %d: change of the server: %+v, want flag %d", x.role, re, flag)
	}
	x.b.Close()
	n, err := x.b.ChangeServer(gate, &re, 2)
	if err != nil {
		x.t.Fatal(err)
	}
	x.b, x.s = n, n.Track()
	n.OnFrame = x.frame
	go func() { _ = n.Run(context.Background()) }()
}

func (x *battleBot) got(cmd string) int { return x.s.Snapshot().Counts[cmd] }

// TestBattleCross is a battlefield one against one from the registration to the
// way back: two servers with ctrl, gate and gogs, two players.
func TestBattleCross(t *testing.T) {
	edit, editCross := platformLine(t), platformLine(t)
	st, detail := platformStore(t)
	roles := [2]int64{65537, 65538}
	platformRole(t, st, detail, "bot1", roles[0], "Alpha")
	platformRole(t, st, detail, "bot2", roles[1], "Beta")
	stCross, _ := platformStore(t)
	central := freeAddr(t)
	cross, _, gateCross := startTestCluster(t, stCross, 100, func(c *ctrl.Config) {
		c.CentralCS, c.CentralCtrlListen, c.BattleMemberCount = true, central, 1
	}, editCross)
	line, enter, gateHome := startTestCluster(t, st, 2, func(c *ctrl.Config) { c.CentralCtrlAddr = central }, edit)
	for _, s := range []*Server{line, cross} {
		waitFor(t, "the battlefields in ctrl", func() bool { return s.Stats()["instance.registered"] > 0 })
	}
	var bots [2]*battleBot
	for i, uid := range []string{"bot1", "bot2"} {
		x := &battleBot{t: t, role: roles[i], regs: make(chan uproto.PlatformRegisterRe, 8), moves: make(chan uproto.ChangeCSRe, 8)}
		x.b, x.s = enter(uid, x.role, x.frame)
		bots[i] = x
		waitFor(t, "self_info", func() bool { return x.s.Snapshot().Self.Known })
	}
	defer func() { bots[0].b.Close(); bots[1].b.Close() }()
	time.Sleep(time.Second)
	for _, x := range bots {
		if err := x.b.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: x.role, PlatformType: platformBattle, TID: battleTestTid}); err != nil {
			t.Fatal(err)
		}
		if re := platformWaitFor(t, "the answer to the registration", x.regs); re.Retcode != 0 {
			t.Fatalf("registration: %+v", re)
		}
	}
	for _, x := range bots {
		x.follow(gateCross, 1)
	}
	var inst *instWorld
	var f *battleField
	var p [2]*Player
	for i, x := range bots {
		waitFor(t, "the battlefield", func() bool { inst, f = cross.battleOf(x.role); return f != nil })
		p[i] = cross.world.Get(x.role)
		if v := cross.npcs.factionOf(x.role); v != battleFactions[f.players[x.role].side] {
			t.Fatalf("faction %#x", v)
		}
	}
	if a, b := cross.world.snap(p[0]), cross.world.snap(p[1]); f.players[roles[0]].side == f.players[roles[1]].side || dist2D(a.X, a.Z, b.X, b.Z) < 20 {
		t.Fatalf("sides %d and %d, places %.0f %.0f and %.0f %.0f", f.players[roles[0]].side, f.players[roles[1]].side, a.X, a.Z, b.X, b.Z)
	}
	status := func() int { cross.instSt().mu.Lock(); defer cross.instSt().mu.Unlock(); return f.status }
	for _, x := range bots {
		waitFor(t, "battle_start", func() bool { return x.got("battle_start") == 1 && x.got("battle_brief_info") > 0 })
	}
	if cross.sealOf(roles[0]) == 0 {
		t.Error("not sealed before it opens")
	}
	for status() < battleOpen { // 5 s
		time.Sleep(50 * time.Millisecond)
	}
	waitFor(t, "the open battle", func() bool { return status() == battleOpen && cross.sealOf(roles[0]) == 0 })

	// both go to the middle, away from the towers and the healing of the bases
	v := cross.world.snap(p[1])
	y, ok := cross.npcs.groundY(v.WorldTid, 0, 0)
	if !ok {
		t.Fatal("no ground in the middle")
	}
	for i := range p {
		cross.world.move(p[i], v.WorldTid, float32(2*i), y, 0, 0)
		cross.combat.sendPos(roles[i], v.WorldTid, float32(2*i), y, 0, 0)
	}
	fight := func() {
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
	}
	fight()
	for _, x := range bots {
		waitFor(t, "battle_kill_info", func() bool { return x.got("battle_kill_info") == 1 })
	}
	side := f.players[roles[0]].side
	cross.instSt().mu.Lock()
	k, d := *f.players[roles[0]], *f.players[roles[1]]
	if k.kills != 1 || k.score != 10 || k.dmg == 0 || d.deaths != 1 || f.scores[side] != 10 || f.kills[side] != 1 {
		t.Errorf("score: %+v %+v %v", k, d, f.scores)
	}
	cross.instSt().mu.Unlock()
	if cross.pkBits(p[0]) != 0 || line.Stats()["combat.revive_refused"] != 0 {
		t.Error("PK mark in a battle")
	}
	cross.resurrect(p[1], false) // for money: not in a battle
	if !cross.isDead(p[1]) || cross.Stats()["combat.revive_refused"] != 1 {
		t.Error("revived on the spot")
	}
	waitFor(t, "the free revival", func() bool { cross.resurrect(p[1], true); return !cross.isDead(p[1]) })
	x, _, z, _, _ := cross.battleEntry(inst, 1-side)
	if v = cross.world.snap(p[1]); dist2D(v.X, v.Z, x, z) > 8 {
		t.Errorf("back at %.0f %.0f, the side is at %.0f %.0f", v.X, v.Z, x, z)
	}
	if err := bots[1].b.SendRaw([]byte{131, 0}); err != nil { // get_battle_info
		t.Fatal(err)
	}
	waitFor(t, "the table", func() bool { return bots[1].got("battle_result") == 1 })

	exp := p[0].Exp
	level := cross.world.snap(p[0]).Level
	cross.instSt().mu.Lock()
	f.timeout = 1
	cross.instSt().mu.Unlock()
	waitFor(t, "the result", func() bool { return bots[0].got("battle_result") == 1 && bots[1].got("battle_result") == 2 })
	if f.win != side {
		t.Errorf("side %d won, want %d", f.win, side)
	}
	waitFor(t, "the item", func() bool {
		b := cross.bagOf(p[0])
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.itemCount(f.cfg.item) == int64(f.players[roles[0]].items) && f.players[roles[0]].items > 0
	})
	waitFor(t, "the exp", func() bool { v := cross.world.snap(p[0]); return v.Level > level || v.Exp > exp })
	t.Logf("winner: rank %d, exp %d, items %d; loser: rank %d, exp %d", f.players[roles[0]].rank, f.players[roles[0]].exp, f.players[roles[0]].items,
		f.players[roles[1]].rank, f.players[roles[1]].exp)
	items := int64(f.players[roles[0]].items)

	// the first one leaves, the second one waits until he is sent home
	if err := bots[0].b.SendRaw([]byte{41, 0}); err != nil {
		t.Fatal(err)
	}
	bots[0].follow(gateHome, 2)
	bots[1].follow(gateHome, 2)
	for _, x := range bots {
		waitFor(t, "the way back", func() bool { return line.world.Get(x.role) != nil })
		h := line.world.Get(x.role)
		if v := line.world.snap(h); v.WorldTid != 10 || math.Abs(float64(v.X+106)) > 1 || math.Abs(float64(v.Z-54)) > 1 {
			t.Errorf("back at %d (%.1f, %.1f)", v.WorldTid, v.X, v.Z)
		}
		if v := line.npcs.factionOf(x.role); v != playerFaction {
			t.Errorf("faction %#x at home", v)
		}
		waitFor(t, "full HP", func() bool { a, ok := line.combat.actor(x.role); return ok && a.known && a.hp == a.maxHP })
	}
	b := line.bagOf(line.world.Get(roles[0]))
	b.mu.Lock()
	if n := b.itemCount(f.cfg.item); n != items {
		t.Errorf("%d items at home, want %d", n, items)
	}
	b.mu.Unlock()
	waitFor(t, "the end of the battle", func() bool {
		cross.instSt().mu.Lock()
		f.timeout = min(f.timeout, 0) // the empty battlefield would wait its 20 s
		cross.instSt().mu.Unlock()
		return cross.instOfKey(inst.key) == nil && !cross.npcs.anySide()
	})
}
