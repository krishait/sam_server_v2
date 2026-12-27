package gogs

import (
	"encoding/binary"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// testMonsterRaw is a MONSTER_CONFIG record with what npc_ai.go reads.
func testMonsterRaw(aggressive bool, sight, ignore, follow, run float32, atk uint32) []byte {
	raw := make([]byte, 1100)
	putF := func(off int, v float32) { binary.LittleEndian.PutUint32(raw[off:], math.Float32bits(v)) }
	if aggressive {
		binary.LittleEndian.PutUint32(raw[240:], 1)
	}
	putF(228, sight)
	putF(260, ignore)
	putF(264, follow)
	putF(296, run)
	binary.LittleEndian.PutUint32(raw[704:], atk)
	raw[1048] = 1
	return raw
}

func testAIWorld(o *NPC) *npcSystem {
	if o.Faction == 0 {
		o.Faction = 256 // a monster, the players' enemy
	}
	w := &npcWorld{tid: 2, npcs: map[int64]*NPC{o.ID: o}, cells: map[cellKey][]*NPC{}}
	n := &npcSystem{radius: 50, worlds: map[int32]*npcWorld{2: w}, seen: map[int64]map[int64]bool{7: {o.ID: true}},
		rnd: rand.New(rand.NewSource(1)), ext: newNPCExt(nil)}
	o.cell = cellKey{world: 2}
	w.cells[o.cell] = []*NPC{o}
	return n
}

// TestNPCAIChaseAttackReturn: hurt, the monster runs to the player, hits it
// in range, and runs back with full HP when the player is too far.
func TestNPCAIChaseAttackReturn(t *testing.T) {
	o := &NPC{ID: npcID(2, 1), TID: 5, World: 2, X: 0, Z: 0}
	o.cb = npcCombat{raw: testMonsterRaw(false, 20, 40, 40, 4, 3), reg: true, atkRange: 2}
	o.mv = npcMover{on: true, homeX: 0, homeZ: 0}
	n := testAIWorld(o)

	pl := map[int64]npcAIPlayer{7: {world: 2, x: 10, z: 0}}
	if out := n.aiTick(pl, time.Now()); o.ai != nil || len(out.attacks) > 0 {
		t.Fatal("a passive monster started a fight")
	}
	n.mu.Lock()
	n.addAggro(o, 7, 100, time.Now())
	n.mu.Unlock()
	if moved := n.moveTick(); len(moved) != 0 {
		t.Fatal("a fighting monster wandered")
	}
	out := n.aiTick(pl, time.Now())
	if o.X != 2 || len(out.moves[7]) != 1 || out.moves[7][0].flags != moveFlagFirst || len(out.pos) != 1 {
		t.Fatalf("first chase step: x %.2f moves %+v pos %d", o.X, out.moves[7], len(out.pos))
	}
	for i := 0; i < 10 && len(out.attacks) == 0; i++ {
		out = n.aiTick(pl, time.Now())
	}
	if len(out.attacks) != 1 || out.attacks[0] != [2]int64{o.ID, 7} {
		t.Fatalf("no attack: x %.2f", o.X)
	}
	if d := dist2D(o.X, o.Z, 10, 0); d > 3 {
		t.Fatalf("attacked from %.2f m", d)
	}
	// the player runs away beyond aggro_range: back home, full HP
	pl[7] = npcAIPlayer{world: 2, x: 60, z: 0}
	var healed bool
	for i := 0; i < 20 && o.ai != nil; i++ {
		out = n.aiTick(pl, time.Now())
		healed = healed || len(out.healed) == 1
	}
	if o.ai != nil || !healed || o.X != 0 {
		t.Fatalf("not home: ai %v healed %v x %.2f", o.ai != nil, healed, o.X)
	}
}

// TestNPCAIAggressive: an aggressive monster takes a player within its
// sight range; a passive one and one that never attacks players do not.
func TestNPCAIAggressive(t *testing.T) {
	o := &NPC{ID: npcID(2, 1), TID: 5, World: 2}
	o.cb = npcCombat{raw: testMonsterRaw(true, 5, 40, 40, 4, 3), reg: true, atkRange: 2}
	n := testAIWorld(o)
	n.aiTick(map[int64]npcAIPlayer{7: {world: 2, x: 8}}, time.Now())
	if o.ai != nil {
		t.Fatal("aggro beyond sight range")
	}
	n.aiTick(map[int64]npcAIPlayer{7: {world: 2, x: 4, sneak: true}}, time.Now())
	if o.ai != nil {
		t.Fatal("aggressive monster found a sneaking player")
	}
	n.aiTick(map[int64]npcAIPlayer{7: {world: 2, x: 4}}, time.Now())
	if o.ai == nil || o.ai.target != 7 {
		t.Fatal("aggressive monster ignored the player")
	}
	o.ai = nil
	o.cb.raw[1048] = 0 // attack_player off
	n.aiTick(map[int64]npcAIPlayer{7: {world: 2, x: 1}}, time.Now())
	if o.ai != nil {
		t.Fatal("attack_player 0 started a fight")
	}
}

// TestNPCFightsBackSkillhost: like TestCombatSkillhost (same env). A level
// 1 player 12 m away hits a monster; the monster runs to it and hurts it
// with its own skill through skillhost. When the player goes far away the
// monster runs back and has full HP again.
func TestNPCFightsBackSkillhost(t *testing.T) {
	bin, gs := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN")
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || conf == "" || data == "" {
		t.Skip("GOGS_SKILLHOST / GOGS_GS_BIN / GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	addr := freeAddr(t)
	args := []string{"-listen", addr, "-gs", gs}
	if os.Getenv("GOGS_SKILLHOST_V") != "" {
		args = append(args, "-v")
	}
	cmd := exec.Command(bin, args...)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost = conf, data, os.Getenv("GOGS_GS_EXT"), addr
	s := New(cfg)
	if s.combat == nil {
		t.Fatal("combat off")
	}
	time.Sleep(300 * time.Millisecond)
	s.combat.start()
	defer s.combat.close()
	waitFor(t, "skillhost link", s.combat.link.up)

	n := s.npcs
	n.mu.Lock()
	w := n.world(2)
	var mon *NPC
	for _, o := range w.npcs {
		p := npcAIParamsOf(o.cb.raw)
		if o.cb.raw != nil && n.hittable(o) && p.attacks && !p.aggressive && p.run > 0 && p.ignore <= 60 && (mon == nil || o.Level < mon.Level || o.Level == mon.Level && o.ID < mon.ID) {
			mon = o
		}
	}
	if mon == nil {
		n.mu.Unlock()
		t.Fatal("no monster that fights back in world 2")
	}
	mon.mv.on = false
	mx, my, mz, monID := mon.X, mon.Y, mon.Z, mon.ID
	n.mu.Unlock()
	t.Logf("monster %d tid %d level %d %+v", monID, mon.TID, mon.Level, npcAIParamsOf(mon.cb.raw))

	p := &Player{RoleID: 1002, Prof: 1, Level: 1, WorldTid: 2, X: mx + 12, Y: my, Z: mz, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 1}
	s.world.add(p)
	s.world.markReady(p)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(p.RoleID); return ok && a.known && a.maxHP > 0 })
	stop := make(chan struct{})
	defer close(stop)
	s.startNPCAI(stop)

	// one hit from the player starts the fight
	s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: monID}})
	waitFor(t, "attack range", func() bool { n.mu.Lock(); defer n.mu.Unlock(); return mon.cb.atkRange > 0 })
	n.mu.Lock()
	n.addAggro(mon, p.RoleID, 1, time.Now())
	n.mu.Unlock()
	hurt := func() bool { a, _ := s.combat.actor(p.RoleID); return a.hp < a.maxHP || a.dead }
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && !hurt(); {
		time.Sleep(100 * time.Millisecond)
	}
	a, _ := s.combat.actor(p.RoleID)
	n.mu.Lock()
	t.Logf("range %.2f, monster at %.2f %.2f (start %.2f %.2f), player hp %d/%d, stats %v",
		mon.cb.atkRange, mon.X, mon.Z, mx, mz, a.hp, a.maxHP, s.Stats())
	n.mu.Unlock()
	if !hurt() {
		t.Fatal("the monster did not hurt the player")
	}
	if d := dist2D(mx, mz, mon.X, mon.Z); d < 3 {
		t.Fatalf("the monster did not run to the player (%.2f m)", d)
	}

	// the monster is hurt, the player runs away: home with full HP
	s.combat.onEvent(skillEvent{op: 0x83, body: (&skillW{}).i64(monID).i32(10).i32(mon.MaxHP).i64(p.RoleID).b})
	s.world.mu.Lock()
	p.X += 100
	s.world.mu.Unlock()
	waitFor(t, "back home", func() bool { n.mu.Lock(); defer n.mu.Unlock(); return mon.ai == nil })
	waitFor(t, "full HP", func() bool { h, _ := s.combat.actor(monID); return h.hp == h.maxHP && h.hp > 10 })
	n.mu.Lock()
	defer n.mu.Unlock()
	if d := dist2D(mx, mz, mon.X, mon.Z); d > 1 {
		t.Fatalf("monster %.2f m from where the fight began", d)
	}
}

// TestNPCAIAggroTime: a target that does not hit the monster for
// aggro_time seconds is dropped; with nobody left the monster goes home.
func TestNPCAIAggroTime(t *testing.T) {
	o := &NPC{ID: npcID(2, 1), TID: 5, World: 2}
	o.cb = npcCombat{raw: testMonsterRaw(false, 20, 999, 999, 4, 3), reg: true, atkRange: 2}
	binary.LittleEndian.PutUint32(o.cb.raw[268:], math.Float32bits(3))
	n := testAIWorld(o)
	now := time.Now()
	pl := map[int64]npcAIPlayer{7: {world: 2, x: 100}}
	n.mu.Lock()
	n.addAggro(o, 7, 50, now)
	n.mu.Unlock()
	n.aiTick(pl, now.Add(2*time.Second))
	if o.ai == nil || o.ai.returning || o.ai.target != 7 {
		t.Fatal("target dropped before aggro_time")
	}
	n.aiTick(pl, now.Add(3500*time.Millisecond))
	if o.ai != nil && !o.ai.returning {
		t.Fatalf("target kept after aggro_time: %+v", *o.ai)
	}
}

func TestNPCAIAggroHalfDecay(t *testing.T) {
	o := &NPC{ID: npcID(2, 1), TID: 5, World: 2}
	o.cb = npcCombat{raw: testMonsterRaw(false, 20, 999, 999, 4, 3), reg: true, atkRange: 2}
	binary.LittleEndian.PutUint32(o.cb.raw[272:], math.Float32bits(2)) // aggro_half_decay = 2s
	n := testAIWorld(o)
	now := time.Now()
	pl := map[int64]npcAIPlayer{
		7: {world: 2, x: 100},
		8: {world: 2, x: 100},
		9: {world: 2, x: 100},
	}
	n.mu.Lock()
	n.addAggro(o, 7, 100, now)
	n.addAggro(o, 8, 1, now)
	n.mu.Unlock()

	n.aiTick(pl, now.Add(1*time.Second))
	if o.ai.aggro[7] != 100 || o.ai.aggro[8] != 1 {
		t.Fatalf("decayed too early: %v", o.ai.aggro)
	}
	n.aiTick(pl, now.Add(2*time.Second))
	if o.ai.aggro[7] != 50 || o.ai.aggro[8] != 1 {
		t.Fatalf("after 2s: got %v, want 7:50 8:1", o.ai.aggro)
	}
	n.aiTick(pl, now.Add(4*time.Second))
	if o.ai.aggro[7] != 25 || o.ai.aggro[8] != 1 {
		t.Fatalf("after 4s: got %v, want 7:25 8:1", o.ai.aggro)
	}
	// A new attacker with rage 30 takes aggro over decayed role 7 (25).
	n.mu.Lock()
	n.addAggro(o, 9, 30, now.Add(4*time.Second))
	n.mu.Unlock()
	n.aiTick(pl, now.Add(4500*time.Millisecond))
	if o.ai.target != 9 {
		t.Fatalf("expected target 9 after decay, got %d (aggro %v)", o.ai.target, o.ai.aggro)
	}
}

func TestNPCEvadeInvulnerable(t *testing.T) {
	raw := testMonsterRaw(false, 20, 999, 999, 4, 3)
	binary.LittleEndian.PutUint32(raw[232:], 1) // can_be_attack = 1
	o := &NPC{ID: npcID(2, 1), TID: 5, World: 2, Faction: monsterFaction, X: 100, Z: 100}
	o.cb = npcCombat{raw: raw, reg: true, atkRange: 2}
	n := testAIWorld(o)
	now := time.Now()
	n.mu.Lock()
	n.addAggro(o, 7, 50, now)
	o.X = 110 // away from lastX=100
	var out npcAIOut
	params := npcAIParamsOf(o.cb.raw)
	n.startHome(n.world(2), o, params, &out)
	if !o.ai.returning || !o.noHit || n.hittable(o) {
		n.mu.Unlock()
		t.Fatalf("expected monster invulnerable while returning: returning=%v noHit=%v hittable=%v",
			o.ai.returning, o.noHit, n.hittable(o))
	}
	o.X, o.Z = o.ai.lastX, o.ai.lastZ
	n.goHome(n.world(2), o, params, &out)
	hittableAfter := n.hittable(o)
	n.mu.Unlock()
	if o.ai != nil || o.noHit || !hittableAfter {
		t.Fatalf("expected monster hittable again at home: ai=%v noHit=%v hittable=%v", o.ai, o.noHit, hittableAfter)
	}
}

// TestNPCAIStrategy: id_strategy 6 has no task in a fight (pillars of fire), 4
// and 9 hit what comes near but never run after anybody.
func TestNPCAIStrategy(t *testing.T) {
	for strategy, want := range map[uint32]struct {
		moves   bool
		attacks int // at a target that stands beside it
	}{aiMelee: {true, 1}, aiFixMelee: {false, 1}, aiFixMelee2: {false, 1}, aiNothing: {false, 0}} {
		raw := testMonsterRaw(false, 20, 40, 40, 4, 3)
		binary.LittleEndian.PutUint32(raw[60:], strategy)
		o := &NPC{ID: npcID(2, 1), TID: 5, World: 2}
		o.cb = npcCombat{raw: raw, reg: true, atkRange: 2}
		n := testAIWorld(o)
		n.mu.Lock()
		n.addAggro(o, 7, 100, time.Now())
		n.mu.Unlock()
		n.aiTick(map[int64]npcAIPlayer{7: {world: 2, x: 10}}, time.Now())
		if moved := o.X != 0; moved != want.moves {
			t.Errorf("strategy %d: moved %v", strategy, moved)
		}
		out := n.aiTick(map[int64]npcAIPlayer{7: {world: 2, x: o.X + 1}}, time.Now())
		if len(out.attacks) != want.attacks || o.ai == nil || o.ai.returning {
			t.Errorf("strategy %d: %d attacks, fight %+v", strategy, len(out.attacks), o.ai)
		}
	}
}

// TestFirePillars: "Спасти Сайера" (quests 493-496, map 133). The three
// "Зажигалка" (4903-4905) breathe fire every few seconds where they stand and
// do not follow the player who runs through.
func TestFirePillars(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	s := exclusiveServer(t, bin)
	const role = int64(3940)
	p := exclusivePlayer(s, role, 60, 133, -32, 3.4, -124.5)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(role); return ok && a.known && a.maxHP > 0 })
	stop := make(chan struct{})
	defer close(stop)
	s.startNPCAI(stop)
	pillars := func() map[int32][3]float32 {
		s.npcs.mu.Lock()
		defer s.npcs.mu.Unlock()
		out := map[int32][3]float32{}
		for _, o := range s.npcs.world(133).npcs {
			if o.TID >= 4903 && o.TID <= 4905 {
				out[int32(o.TID)] = [3]float32{o.X, o.Z, float32(b2i(o.ai != nil))}
			}
		}
		return out
	}
	stood := pillars()
	if len(stood) != 3 {
		t.Fatalf("pillars %v", stood)
	}
	least := int32(math.MaxInt32)
	fights := 0
	for i := 0; i < 24; i++ { // along the three, then he stands in the fire of the first
		x := float32(-32 + 2*i)
		if i > 11 {
			x = -32
		}
		s.applyDiff(p, s.world.move(p, 133, x, 3.6, -124.5, 0), nil)
		s.combatMoved(p)
		time.Sleep(500 * time.Millisecond)
		if a, _ := s.combat.actor(role); a.hp < least {
			least = a.hp
		}
		for tid, at := range pillars() {
			if at[0] != stood[tid][0] || at[1] != stood[tid][1] {
				t.Fatalf("pillar %d went from %v to %v", tid, stood[tid], at)
			}
			fights += int(at[2])
		}
	}
	a, _ := s.combat.actor(role)
	t.Logf("at least %d of %d HP, beats in a fight %d", least, a.maxHP, fights)
	if fights == 0 || least >= a.maxHP {
		t.Error("the fire did nothing")
	}
}
