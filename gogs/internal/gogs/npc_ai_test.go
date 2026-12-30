package gogs

import (
	"encoding/binary"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"

	lua "github.com/yuin/gopher-lua"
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

// TestNPCAttackPlayerOffAllowsEnemyNPC: attack_player == 0 only blocks player
// aggro; enemy NPCs can still be engaged with the monster's normal attack.
func TestNPCAttackPlayerOffAllowsEnemyNPC(t *testing.T) {
	whiteRaw := testMonsterRaw(true, 20, 40, 40, 4, 3)
	binary.LittleEndian.PutUint32(whiteRaw[232:], 1)
	whiteRaw[1048] = 0 // attack_player off
	blackRaw := testMonsterRaw(true, 20, 40, 40, 4, 3)
	binary.LittleEndian.PutUint32(blackRaw[232:], 1)

	var tail skillW
	npcAddTail(&tail, whiteRaw, 1)
	if got := int32(binary.LittleEndian.Uint32(tail.b[:4])); got != 3 {
		t.Fatalf("npcAddTail normal_attack = %d, want 3", got)
	}

	white := &NPC{ID: npcID(2, 1), TID: 10085, World: 2, Faction: 512, X: 0, Z: 0}
	white.cb = npcCombat{raw: whiteRaw, reg: true, atkRange: 2}
	black := &NPC{ID: npcID(2, 2), TID: 10077, World: 2, Faction: 256, X: 5, Z: 0}
	black.cb = npcCombat{raw: blackRaw, reg: true, atkRange: 2}

	n := testAIWorld(white)
	n.factions = make([]uint32, 32)
	n.factions[0] = 0x15100 // players fight 256
	n.factions[8] = 0x242f1 // 256 fights players & 512
	n.factions[9] = 0xd100  // 512 fights 256
	w := n.worlds[2]
	w.npcs[black.ID] = black
	w.cells[white.cell] = append(w.cells[white.cell], black)

	now := time.Now()
	n.mu.Lock()
	if n.addAggro(white, 7, 10, now) || white.ai != nil {
		n.mu.Unlock()
		t.Fatal("attack_player 0 accepted player aggro")
	}
	n.scanMobs(w, white, 15, now)
	n.mu.Unlock()
	if white.ai == nil || white.ai.target != black.ID {
		t.Fatalf("attack_player 0 did not engage enemy NPC: ai=%+v", white.ai)
	}
}

// TestScriptCastSkillInCombat: script CastSkill(selfTID, ...) maps to o.ID and
// stays in o.ai.task so busy (-1) retries; CastSkill(otherTID, ...) in combat
// is forwarded to skillhost and clears cleanly on -3.
func TestScriptCastSkillInCombat(t *testing.T) {
	whiteRaw := testMonsterRaw(true, 20, 40, 40, 4, 3)
	binary.LittleEndian.PutUint32(whiteRaw[232:], 1)
	whiteRaw[1048] = 0
	blackRaw := testMonsterRaw(true, 20, 40, 40, 4, 3)
	binary.LittleEndian.PutUint32(blackRaw[232:], 1)

	white := &NPC{ID: npcID(2, 1), TID: 10085, World: 2, Faction: 512, X: 0, Z: 0}
	white.cb = npcCombat{raw: whiteRaw, reg: true, atkRange: 2}
	black := &NPC{ID: npcID(2, 2), TID: 10077, World: 2, Faction: 256, X: 1, Z: 0}
	black.cb = npcCombat{raw: blackRaw, reg: true, atkRange: 2}

	n := testAIWorld(white)
	n.factions = make([]uint32, 32)
	n.factions[0] = 0x15100
	n.factions[8] = 0x242f1
	n.factions[9] = 0xd100
	w := n.worlds[2]
	w.npcs[black.ID] = black
	w.cells[white.cell] = append(w.cells[white.cell], black)

	now := time.Now()
	sc := &mobScript{n: n, w: w, o: white, now: now}
	n.mu.Lock()
	if !n.addAggro(white, black.ID, 10, now) {
		n.mu.Unlock()
		t.Fatal("failed to start NPC-vs-NPC combat")
	}
	st, ok := sc.skillTask(int64(white.TID), 1465, 1)
	if !ok || st.target != white.ID {
		n.mu.Unlock()
		t.Fatalf("skillTask(selfTID) = %+v, ok=%v; want target %d", st, ok, white.ID)
	}
	sc.addTask(&mobTask{kind: taskSkill, skill: st})
	n.taskBeat(w, white, sc, now)
	if white.ai.task == nil || white.ai.task.target != white.ID || len(n.ext.casts) != 0 {
		n.mu.Unlock()
		t.Fatalf("in-combat self CastSkill bypassed ai.task: task=%+v casts=%+v", white.ai.task, n.ext.casts)
	}
	n.mu.Unlock()

	out := n.aiTick(map[int64]npcAIPlayer{}, now)
	if len(out.casts) != 1 || out.casts[0] != (npcCastReq{npc: white.ID, target: white.ID, skill: 1465, level: 1}) {
		t.Fatalf("first tick casts = %+v", out.casts)
	}
	n.onPolicyCast(white.ID, 1465, -1, 0) // busy
	if white.ai.task == nil || white.ai.task.sent {
		t.Fatalf("busy reply did not requeue task: %+v", white.ai.task)
	}
	out = n.aiTick(map[int64]npcAIPlayer{}, now.Add(500*time.Millisecond))
	if len(out.casts) != 1 || out.casts[0].skill != 1465 {
		t.Fatalf("retry tick casts = %+v", out.casts)
	}
	n.onPolicyCast(white.ID, 1465, 0, 0)
	if white.ai.task != nil {
		t.Fatalf("task not cleared after ok: %+v", white.ai.task)
	}

	// Non-aggro / other TID target while in combat is still sent to skillhost.
	n.mu.Lock()
	st2, ok := sc.skillTask(10151, 1466, 1)
	if !ok {
		n.mu.Unlock()
		t.Fatal("skillTask(10151) failed")
	}
	st2.at = now.Add(time.Second)
	white.ai.task = &st2
	n.mu.Unlock()
	out = n.aiTick(map[int64]npcAIPlayer{}, now.Add(time.Second))
	if len(out.casts) != 1 || out.casts[0] != (npcCastReq{npc: white.ID, target: 10151, skill: 1466, level: 1}) {
		t.Fatalf("other-TID tick casts = %+v", out.casts)
	}
	n.onPolicyCast(white.ID, 1466, -3, 0)
	if white.ai.task != nil {
		t.Fatalf("task not cleared after -3: %+v", white.ai.task)
	}
}

// TestHolyMountainBossSpawn verifies instance 9714 (map 182 / c82, policy56.lua)
// end-to-end against real skillhost: White Angels (10085) engage Black Angels
// (10077) via ScanEnemy despite attack_player == 0, cast 1465 in Battle() to
// gain SkillBuff835, and once 15 Black Angels die and Archangel 10115 sets
// SceneData(3)=1, cast 1464 -> DecHpToDeath so SceneData(2) hits 6 and
// controller 707 spawns Boss 10076.
func TestHolyMountainBossSpawn(t *testing.T) {
	s := liveInstServer(t)
	tm := s.instTemplOf(9714)
	if tm == nil {
		t.Fatal("instance 9714 template not found")
	}
	const lvl = 150
	p := &Player{RoleID: 7056, Prof: 1, Level: lvl, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: lvl, WorldTid: 2, CampIndex: 255}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	p.info.CreateTime = int32(time.Now().Unix())

	s.world.add(p)
	s.hostInstance(p, tm, 0, []*Player{p})
	s.world.remove(p.RoleID)
	var inst *instWorld
	st := s.instSt()
	st.mu.Lock()
	for _, in := range st.byID {
		if _, ok := in.pending[p.RoleID]; ok {
			inst = in
		}
	}
	st.mu.Unlock()
	if inst == nil || !s.instLogin(p, inst.id, instLoginType, 0) {
		t.Fatal("instance 9714 not created")
	}
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	s.instEnter(p)
	s.refreshNPCs(p)

	s.npcs.mu.Lock()
	w := s.npcs.worlds[inst.key]
	s.npcs.mu.Unlock()
	if w == nil {
		t.Fatal("npcWorld for instance 9714 not found")
	}

	start := time.Now()
	time.Sleep(5 * time.Second)
	killed := 0
	for sec := 0; sec < 60; sec++ {
		s.npcs.mu.Lock()
		bossAlive := false
		var blackID int64
		for id, o := range w.npcs {
			if o.cb.dead {
				continue
			}
			if o.TID == 10076 {
				bossAlive = true
				break
			}
			if o.TID == 10077 && (blackID == 0 || id < blackID) {
				blackID = id
			}
		}
		if bossAlive {
			scene := map[int32]int32{}
			for k, v := range s.npcs.sceneOf(w.tid) {
				scene[k] = v
			}
			s.npcs.mu.Unlock()
			t.Logf("9714: boss 10076 spawned after %v (killed=%d, scene=%v)", time.Since(start).Round(time.Millisecond), killed, scene)
			return
		}
		s.npcs.mu.Unlock()

		if blackID != 0 {
			s.npcDie(blackID, p.RoleID)
			s.combat.remove(blackID)
			killed++
		}
		s.refreshNPCs(p)
		time.Sleep(time.Second)
	}

	s.npcs.mu.Lock()
	scene := map[int32]int32{}
	for k, v := range s.npcs.sceneOf(w.tid) {
		scene[k] = v
	}
	left := map[uint32]int{}
	for _, o := range w.npcs {
		if !o.cb.dead {
			left[o.TID]++
		}
	}
	var ctrls []int32
	for cid, sc := range w.ctrls {
		if sc.active {
			ctrls = append(ctrls, cid)
		}
	}
	s.npcs.mu.Unlock()
	t.Fatalf("9714: boss 10076 did not spawn in 60s: killed=%d scene=%v left=%v active_ctrls=%v stats=%v",
		killed, scene, left, ctrls, s.Stats())
}

// TestTeamInstNeedRobotAndTargetNear verifies DYNAMIC_INSTANCE_CONFIG
// robot_replacement (@0x290), GetTeamInstMemberCount, and the 40m fallback
// to rageList()[0] in TargetNear / TargetFar.
func TestTeamInstNeedRobotAndTargetNear(t *testing.T) {
	if data := os.Getenv("GOGS_GS_DATA"); data != "" {
		el, err := gamedata.LoadElements(filepath.Join(data, "data_base.bytes"))
		if err != nil {
			t.Fatalf("LoadElements: %v", err)
		}
		s := &Server{npcs: &npcSystem{elems: el}}
		if tm := s.instTemplOf(6527); tm == nil || tm.typ != 1 || !tm.needRobot {
			t.Fatalf("inst 6527: %+v, want typ=1 needRobot=true", tm)
		}
		if tm := s.instTemplOf(526); tm == nil || tm.typ != 0 || !tm.needRobot {
			t.Fatalf("inst 526: %+v, want typ=0 needRobot=true", tm)
		}
	}

	raw := testMonsterRaw(true, 100, 129, 129, 4, 3)
	self := &NPC{ID: npcID(2, 1), TID: 9157, World: 2, Faction: 512, X: 0, Z: 0}
	self.cb = npcCombat{raw: raw, reg: true}
	near := &NPC{ID: npcID(2, 2), TID: 100, World: 2, Faction: 256, X: 10, Z: 0}
	near.cb = npcCombat{raw: raw, reg: true}
	mid := &NPC{ID: npcID(2, 3), TID: 101, World: 2, Faction: 256, X: 30, Z: 0}
	mid.cb = npcCombat{raw: raw, reg: true}
	far := &NPC{ID: npcID(2, 4), TID: 102, World: 2, Faction: 256, X: 80, Z: 0}
	far.cb = npcCombat{raw: raw, reg: true}

	n := testAIWorld(self)
	w := n.worlds[2]
	w.inst = &npcInstWorld{members: 1, needRobot: true, level: 78}
	for _, m := range []*NPC{near, mid, far} {
		w.npcs[m.ID] = m
	}

	L := lua.NewState()
	defer L.Close()
	sc := &mobScript{L: L, n: n, w: w, o: self, now: time.Now()}
	sc.env()

	call := func(name string, nret int) []lua.LValue {
		if err := L.CallByParam(lua.P{Fn: L.GetGlobal("_AIOBJ_" + name), NRet: nret, Protect: true}, lua.LNil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out := make([]lua.LValue, nret)
		for i := nret - 1; i >= 0; i-- {
			out[i] = L.Get(-1)
			L.Pop(1)
		}
		return out
	}

	res := call("GetTeamInstMemberCount", 3)
	if res[0] != lua.LNumber(1) || res[1] != lua.LTrue || res[2] != lua.LNumber(78) {
		t.Fatalf("GetTeamInstMemberCount(needRobot=true) = %v", res)
	}
	w.inst.needRobot = false
	res = call("GetTeamInstMemberCount", 3)
	if res[0] != lua.LNumber(1) || res[1] != lua.LFalse || res[2] != lua.LNumber(78) {
		t.Fatalf("GetTeamInstMemberCount(needRobot=false) = %v", res)
	}

	self.ai = &npcAI{aggro: map[int64]int32{
		far.ID:  50,
		mid.ID:  10,
		near.ID: 20,
	}}
	if got := call("TargetNear", 1)[0]; got != luaID(near.ID) {
		t.Fatalf("TargetNear within 40m = %v, want %v", got, luaID(near.ID))
	}
	if got := call("TargetFar", 1)[0]; got != luaID(mid.ID) {
		t.Fatalf("TargetFar within 40m = %v, want %v", got, luaID(mid.ID))
	}

	// Only a target beyond 40m: both TargetNear and TargetFar must fall back to rageList()[0].
	far2 := &NPC{ID: npcID(2, 5), TID: 103, World: 2, Faction: 256, X: 95, Z: 0}
	far2.cb = npcCombat{raw: raw, reg: true}
	w.npcs[far2.ID] = far2
	self.ai.aggro = map[int64]int32{far.ID: 10, far2.ID: 30}
	if got := call("TargetNear", 1)[0]; got != luaID(far2.ID) {
		t.Fatalf("TargetNear >40m fallback = %v, want %v", got, luaID(far2.ID))
	}
	if got := call("TargetFar", 1)[0]; got != luaID(far2.ID) {
		t.Fatalf("TargetFar >40m fallback = %v, want %v", got, luaID(far2.ID))
	}
}

// TestTeamDungeonRobotHelpers verifies group dungeon helper bots (policy44.lua
// -> policy46.lua) spawn in instance 6527 (map 170 / c70), register/learn
// skills in real skillhost, move toward enemies, and deal damage or kill them.
func TestTeamDungeonRobotHelpers(t *testing.T) {
	s := liveInstServer(t)
	tm := s.instTemplOf(6527)
	if tm == nil {
		t.Fatal("instance 6527 template not found")
	}
	if !tm.needRobot || tm.typ != 1 {
		t.Fatalf("instance 6527: typ=%d needRobot=%v, want typ=1 needRobot=true", tm.typ, tm.needRobot)
	}
	const lvl = 78
	p := &Player{RoleID: 7065, Prof: 1, Level: lvl, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: lvl, WorldTid: 2, CampIndex: 255}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	p.info.CreateTime = int32(time.Now().Unix())

	s.world.add(p)
	s.hostInstance(p, tm, 0, []*Player{p})
	s.world.remove(p.RoleID)
	var inst *instWorld
	st := s.instSt()
	st.mu.Lock()
	for _, in := range st.byID {
		if _, ok := in.pending[p.RoleID]; ok {
			inst = in
		}
	}
	st.mu.Unlock()
	if inst == nil || !s.instLogin(p, inst.id, instLoginType, 0) {
		t.Fatal("instance 6527 not created")
	}
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	s.instEnter(p)
	s.refreshNPCs(p)

	s.npcs.mu.Lock()
	w := s.npcs.worlds[inst.key]
	if w == nil || w.inst == nil || !w.inst.needRobot || w.inst.members != 1 {
		s.npcs.mu.Unlock()
		t.Fatalf("npcWorld for 6527 invalid: w=%v inst=%+v", w != nil, w.inst)
	}
	s.npcs.mu.Unlock()

	type botStart struct {
		x, z float32
		tid  uint32
	}
	starts := map[int64]botStart{}
	enemyHP0 := map[int64]int32{}
	var botIDs []int64
	start := time.Now()
	maxMoved := float32(0)
	anyCombat, anyTaught, anyDamaged := false, false, false
	damagedCount, killedCount := 0, 0
	var botTIDs []uint32

	for sec := 0; sec < 55; sec++ {
		s.refreshNPCs(p)
		s.npcs.mu.Lock()
		for id, o := range w.npcs {
			if o.TID >= 9108 && o.TID <= 9207 {
				if _, ok := starts[id]; !ok {
					if o.Faction != 512 || !o.noHit {
						s.npcs.mu.Unlock()
						t.Fatalf("shadow bot %d (tid %d): faction=%d noHit=%v, want 512/true", id, o.TID, o.Faction, o.noHit)
					}
					starts[id] = botStart{x: o.X, z: o.Z, tid: o.TID}
					botIDs = append(botIDs, id)
					botTIDs = append(botTIDs, o.TID)
				}
				bs := starts[id]
				if d := dist2D(bs.x, bs.z, o.X, o.Z); d > maxMoved {
					maxMoved = d
				}
				if o.ai != nil {
					anyCombat = true
				}
				if o.sc != nil && o.sc.taught {
					anyTaught = true
				}
			} else if o.Faction == 256 && !o.noHit {
				if _, ok := enemyHP0[id]; !ok {
					enemyHP0[id] = o.MaxHP
				}
			}
		}
		if len(botIDs) == 4 && anyCombat && anyTaught && maxMoved > 5 {
			dc, kc := 0, 0
			for id, hp0 := range enemyHP0 {
				o := w.npcs[id]
				if o == nil || o.cb.dead {
					kc++
					dc++
				} else if o.cb.hp < hp0 {
					dc++
				}
			}
			damagedCount, killedCount = dc, kc
			if dc > 0 {
				anyDamaged = true
			}
		}
		s.npcs.mu.Unlock()
		if len(botIDs) == 4 && anyCombat && anyTaught && maxMoved > 5 && anyDamaged {
			t.Logf("6527: %d shadow bots %v spawned, moved up to %.1fm, taught=%v combat=%v damaged=%d killed=%d after %v",
				len(botIDs), botTIDs, maxMoved, anyTaught, anyCombat, damagedCount, killedCount, time.Since(start).Round(time.Millisecond))
			return
		}
		time.Sleep(time.Second)
	}

	s.npcs.mu.Lock()
	enemyAlive, enemyTotal := 0, len(enemyHP0)
	for id, hp0 := range enemyHP0 {
		o := w.npcs[id]
		if o == nil || o.cb.dead {
			killedCount++
			damagedCount++
		} else {
			enemyAlive++
			if o.cb.hp < hp0 {
				damagedCount++
			}
		}
	}
	var botStates []map[string]any
	for _, id := range botIDs {
		o := w.npcs[id]
		if o == nil {
			continue
		}
		bs := starts[id]
		stMap := map[string]any{
			"tid":    o.TID,
			"dist":   dist2D(bs.x, bs.z, o.X, o.Z),
			"reg":    o.cb.reg,
			"dead":   o.cb.dead,
			"combat": o.ai != nil,
		}
		if o.sc != nil {
			stMap["taught"] = o.sc.taught
			stMap["learn"] = len(o.sc.learn)
			stMap["dance"] = o.sc.dance != nil
		}
		botStates = append(botStates, stMap)
	}
	s.npcs.mu.Unlock()
	t.Fatalf("6527: bots=%d %v maxMoved=%.1f combat=%v taught=%v damaged=%d killed=%d enemies=%d/%d states=%v stats=%v",
		len(botIDs), botTIDs, maxMoved, anyCombat, anyTaught, damagedCount, killedCount, enemyAlive, enemyTotal, botStates, s.Stats())
}
