package gogs

import (
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

const testTriggerLua = `
TriggerGroup = {}
--[[ comment
TriggerGroup[1] = { broken
--]]
-- one line comment
TriggerGroup[86] = {
        name = "进入战斗后，创建1号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[87] = {
        name = "t1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,245,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,3,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[88] = {
        name = "t2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,852,2,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[236] = {
        name = "hp 75%",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {12,.75,0,0},
        CondParam = {{23,111,-2,1}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {23,111,2,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[542] = {
        name = "death",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {23,111,7,0,0,0,0}, Target = {0, 0}},}
}
`

const testPolicyLua = `PolicyGroup = {}
-- 252
--name:test
PolicyGroup[34]={86,87,88,236,542,}
dofile("config/script/policy.lua")
`

func testPolicies(t *testing.T) *aiPolicies {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "triggerdata.lua"), []byte(testTriggerLua), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "policydata.lua"), []byte(testPolicyLua), 0o644); err != nil {
		t.Fatal(err)
	}
	return loadAIPolicies(dir)
}

func TestNPCPolicyLoad(t *testing.T) {
	p := testPolicies(t)
	if len(p.trig) != 5 || len(p.group[34]) != 5 {
		t.Fatalf("triggers %d, policy 34 %v", len(p.trig), p.group[34])
	}
	tr := p.trig[87]
	if !tr.active || !tr.battle || tr.ev.typ != aiEvTimer || tr.ev.p[0] != 1 || len(tr.ops) != 2 ||
		tr.ops[0].op != 1 || tr.ops[0].p[0] != 245 || tr.ops[1].op != 8 || tr.ops[1].p[1] != 3 {
		t.Fatalf("trigger 87: %+v", *tr)
	}
	if h := p.trig[236]; h.ev.typ != 12 || h.ev.p[0] != 0.75 || !h.and || len(h.conds) != 1 || h.conds[0].p[1] != -2 {
		t.Fatalf("trigger 236: %+v", *h)
	}
	if p.trig[88].ops[0].tgt != 6 {
		t.Fatal("target self lost")
	}
}

// TestNPCPolicyLoadData reads the real policy files (GOGS_GS_DATA).
func TestNPCPolicyLoadData(t *testing.T) {
	data := os.Getenv("GOGS_GS_DATA")
	if data == "" {
		t.Skip("GOGS_GS_DATA not set")
	}
	p := loadAIPolicies(filepath.Join(data, "script"))
	if len(p.trig) < 500 || len(p.group) < 200 {
		t.Fatalf("only %d triggers, %d policies", len(p.trig), len(p.group))
	}
	if g := p.group[34]; len(g) != 3 || g[0] != 86 {
		t.Fatalf("policy 34: %v", g)
	}
	if tr := p.trig[239]; tr == nil || tr.ops[0].op != 1 || tr.ops[0].p[0] != 852 || tr.ops[0].tgt != 6 {
		t.Fatalf("trigger 239: %+v", tr)
	}
}

func testPolicyMonster(t *testing.T) (*npcSystem, *NPC) {
	o := &NPC{ID: npcID(2, 1), TID: 5, World: 2, MaxHP: 1000}
	o.cb = npcCombat{raw: testMonsterRaw(false, 20, 40, 40, 4, 3), reg: true, atkRange: 2, hp: 1000}
	binary.LittleEndian.PutUint32(o.cb.raw[300:], 34)
	n := testAIWorld(o)
	n.ext = newNPCExt(testPolicies(t))
	return n, o
}

// TestNPCPolicyTimersSkills: combat start makes timer 1 (2 beats, once);
// it casts skill 245 on the target (a task: in range it goes to skillhost)
// and makes timer 2 (every 3 beats) that casts 852 on the monster itself.
func TestNPCPolicyTimersSkills(t *testing.T) {
	n, o := testPolicyMonster(t)
	now := time.Now()
	pl := map[int64]npcAIPlayer{7: {world: 2, x: 1, hp: 50}}
	n.aiTick(pl, now)
	st := n.ext.states[o.ID]
	if st == nil || len(st.trigs) != 5 {
		t.Fatal("no policy")
	}
	n.mu.Lock()
	n.addAggro(o, 7, 10, now)
	n.mu.Unlock()
	sec := func(i int) time.Time { return now.Add(time.Duration(i)*time.Second + time.Millisecond) }
	n.aiTick(pl, sec(1))
	if len(st.timers) != 1 || st.timers[0].id != 1 || st.timers[0].left != 1 {
		t.Fatalf("timers after start + 1 beat: %+v", st.timers)
	}
	out := n.aiTick(pl, sec(2))
	if len(st.timers) != 1 || st.timers[0].id != 2 {
		t.Fatalf("timer 1 not gone / timer 2 not made: %+v", st.timers)
	}
	if len(out.casts) != 1 || out.casts[0] != (npcCastReq{npc: o.ID, target: 7, skill: 245, level: 1}) || len(out.attacks) != 0 {
		t.Fatalf("skill 245 not cast: %+v attacks %v", out.casts, out.attacks)
	}
	if o.ai.task == nil || !o.ai.task.sent {
		t.Fatal("task not waiting")
	}
	n.onPolicyCast(o.ID, 245, 0, 3)
	if o.ai.task != nil {
		t.Fatal("task kept after the cast")
	}
	var self []npcCastReq
	for i := 3; i <= 8; i++ {
		out = n.aiTick(pl, sec(i))
		for _, c := range out.casts {
			if c.target == o.ID {
				self = append(self, c)
			}
		}
	}
	if len(self) != 2 || self[0].skill != 852 || self[0].level != 2 {
		t.Fatalf("timer 2 self casts: %+v", self)
	}
	// the fight ends: battle timers go
	pl[7] = npcAIPlayer{world: 2, x: 100}
	n.aiTick(pl, sec(9))
	if len(st.timers) != 0 {
		t.Fatalf("battle timer kept: %+v", st.timers)
	}
}

// TestNPCPolicyQueue: skills asked for while another one is being cast come
// after it, in their order, three at most; also those on the monster itself.
// A monster without a normal attack (a trap) lives on its policy alone.
func TestNPCPolicyQueue(t *testing.T) {
	n, o := testPolicyMonster(t)
	binary.LittleEndian.PutUint32(o.cb.raw[300:], 0) // no policy: the test asks itself
	binary.LittleEndian.PutUint32(o.cb.raw[704:], 0) // no normal attack
	now := time.Now()
	pl := map[int64]npcAIPlayer{7: {world: 2, x: 1, hp: 50}}
	n.aiTick(pl, now)
	n.mu.Lock()
	n.addAggro(o, 7, 10, now)
	c := &aiCtx{o: o, w: n.worlds[2], now: now, players: pl}
	st := &npcPolicy{}
	for i := range 6 {
		op := aiOp{op: 1, p: [6]float64{float64(10 + i), 1}}
		if i == 2 {
			op.tgt = 6 // itself
		}
		n.polOp(c, st, nil, op)
	}
	n.mu.Unlock()
	var got []npcCastReq
	for i := 1; i < 12; i++ {
		out := n.aiTick(pl, now.Add(time.Duration(i)*time.Second))
		for _, c := range out.casts {
			got = append(got, c)
			n.onPolicyCast(o.ID, c.skill, 0, 3)
		}
		if len(out.attacks) != 0 {
			t.Fatalf("beat %d: a normal attack %v", i, out.attacks)
		}
	}
	if len(got) != 1+npcTaskQueue {
		t.Fatalf("casts %+v", got)
	}
	for i, c := range got {
		want := npcCastReq{npc: o.ID, target: 7, skill: int32(10 + i), level: 1}
		if i == 2 {
			want.target = o.ID
		}
		if c != want {
			t.Errorf("cast %d: %+v, want %+v", i, c, want)
		}
	}

}

// TestNPCPolicyTaskRange: a task too far for the skill chases first.
func TestNPCPolicyTaskRange(t *testing.T) {
	n, o := testPolicyMonster(t)
	now := time.Now()
	pl := map[int64]npcAIPlayer{7: {world: 2, x: 10}}
	n.mu.Lock()
	n.addAggro(o, 7, 10, now)
	o.ai.task = &npcSkillTask{skill: 39, level: 1, target: 7, at: now}
	n.mu.Unlock()
	out := n.aiTick(pl, now)
	if len(out.casts) != 1 {
		t.Fatal("task with unknown range not tried")
	}
	n.onPolicyCast(o.ID, 39, -2, 4)
	out = n.aiTick(pl, now.Add(500*time.Millisecond))
	if len(out.casts) != 0 || o.X <= 0 {
		t.Fatalf("no chase: casts %v x %.2f", out.casts, o.X)
	}
	for i := 2; i < 10 && len(out.casts) == 0; i++ {
		out = n.aiTick(pl, now.Add(time.Duration(i)*500*time.Millisecond))
	}
	if len(out.casts) != 1 || dist2D(o.X, o.Z, 10, 0) > 4 {
		t.Fatalf("not cast in range: x %.2f", o.X)
	}
}

// TestNPCPolicyHPAndScene: hp_less 75% with scene data 111 <= 1 sets 111
// to 2 once; the death trigger sets it to 7.
func TestNPCPolicyHPAndScene(t *testing.T) {
	n, o := testPolicyMonster(t)
	now := time.Now()
	pl := map[int64]npcAIPlayer{7: {world: 2, x: 1}}
	n.mu.Lock()
	n.addAggro(o, 7, 10, now)
	n.mu.Unlock()
	n.aiTick(pl, now)
	o.cb.hp = 700
	n.aiTick(pl, now.Add(1100*time.Millisecond))
	if v := n.ext.scene[2][111]; v != 2 {
		t.Fatalf("scene 111 = %d", v)
	}
	n.ext.scene[2][111] = 0
	n.aiTick(pl, now.Add(2200*time.Millisecond))
	if v := n.ext.scene[2][111]; v != 0 {
		t.Fatal("hp_less ran twice in one fight")
	}
	n.mu.Lock()
	w, _ := n.find(o.ID)
	n.polDeath(w, o, 0)
	n.mu.Unlock()
	if v := n.ext.scene[2][111]; v != 7 || n.ext.states[o.ID] != nil {
		t.Fatalf("death trigger: scene %d", v)
	}
}

// TestNPCHealTauntAggro: healing a player the monster fights puts rage on
// the healer; a taunt makes the taunter the target.
func TestNPCHealTauntAggro(t *testing.T) {
	o := &NPC{ID: npcID(2, 1), TID: 5, World: 2}
	o.cb = npcCombat{raw: testMonsterRaw(false, 20, 40, 40, 4, 3), reg: true, atkRange: 2}
	n := testAIWorld(o)
	s := &Server{npcs: n}
	s.npcAggro(o.ID, 7, 100)
	if !n.ext.aggroEv.Load() {
		t.Fatal("aggro events not noted")
	}
	s.npcHealAggro(7, 8, 30)
	s.npcHealAggro(9, 10, 30) // a player it does not fight
	if o.ai.aggro[8] != 30 || o.ai.aggro[10] != 0 {
		t.Fatalf("aggro %v", o.ai.aggro)
	}
	pl := map[int64]npcAIPlayer{7: {world: 2, x: 1}, 8: {world: 2, x: 1.5}}
	n.aiTick(pl, time.Now())
	if o.ai.target != 7 {
		t.Fatal("not the most rage")
	}
	s.npcTaunt(o.ID, 8, 5)
	out := n.aiTick(pl, time.Now())
	if o.ai.target != 8 || len(out.attacks) != 1 || out.attacks[0][1] != 8 {
		t.Fatalf("taunt ignored: target %d", o.ai.target)
	}
	out = n.aiTick(pl, time.Now().Add(6*time.Second))
	if o.ai.target != 7 {
		t.Fatal("taunt did not end")
	}
	s.npcHurt(o.ID, 7, 1000) // HP drops are no aggro once skillhost sends AddAggro
	if o.ai.aggro[7] != 100 {
		t.Fatalf("hurt added aggro: %d", o.ai.aggro[7])
	}
}

// TestNPCHelpAndBody: a monster with ask_help_mode calls the ones near it
// that can help; the attack reach is the skill range plus the body.
func TestNPCHelpAndBody(t *testing.T) {
	mk := func(i int, x float32, ask, can uint32) *NPC {
		o := &NPC{ID: npcID(2, i), TID: 5, World: 2, X: x, Strong: 2, Faction: 256}
		o.cb = npcCombat{raw: testMonsterRaw(false, 20, 40, 40, 4, 3), reg: true, atkRange: 2}
		binary.LittleEndian.PutUint32(o.cb.raw[36:], math.Float32bits(1.5))
		binary.LittleEndian.PutUint32(o.cb.raw[244:], 1)
		binary.LittleEndian.PutUint32(o.cb.raw[248:], math.Float32bits(10))
		binary.LittleEndian.PutUint32(o.cb.raw[252:], ask)
		binary.LittleEndian.PutUint32(o.cb.raw[256:], can)
		return o
	}
	a := mk(1, 0, 4, 0)
	n := testAIWorld(a)
	w := n.worlds[2]
	b, c, d := mk(2, 5, 0, 4), mk(3, 20, 0, 4), mk(4, 3, 0, 8)
	for _, o := range []*NPC{b, c, d} {
		w.npcs[o.ID] = o
	}
	n.mu.Lock()
	n.addAggro(a, 7, 50, time.Now())
	n.mu.Unlock()
	if b.ai == nil || b.ai.aggro[7] != 50 || c.ai != nil || d.ai != nil {
		t.Fatalf("help: near %v far %v other faction %v", b.ai != nil, c.ai != nil, d.ai != nil)
	}
	if got := npcBody(a.cb.raw, a.Strong); got != 3 {
		t.Fatalf("body %.2f", got)
	}
	// reach 2 + 3: hits from 4.5 m without moving
	out := n.aiTick(map[int64]npcAIPlayer{7: {world: 2, x: 4.5}}, time.Now())
	hit := false
	for _, at := range out.attacks {
		hit = hit || at[0] == a.ID
	}
	if !hit || a.X != 0 {
		t.Fatalf("no attack from 4.5 m: x %.2f", a.X)
	}
}

// TestNPCPolicySkillhost: like TestNPCFightsBackSkillhost (same env). A
// player hits a monster of policy 34 (combat start -> timer 1 after 2 s ->
// skill 245 on the target): the aggro comes from libskill (AddAggro, 0x87)
// and skillhost casts the policy skill.
func TestNPCPolicySkillhost(t *testing.T) {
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
	var mu sync.Mutex
	var sk []int64
	orig := s.combat.link.onEv
	s.combat.link.onEv = func(e skillEvent) {
		if e.op == 0x82 {
			r := &skillR{b: e.body}
			r.u8()
			r.i64()
			m := s.spec.Decode(gsproto.S2C, r.bytes(int(r.u32())))
			if m.Name == "skill_data" {
				v, _ := m.Fields.Get("items")
				mu.Lock()
				for _, it := range v.([]any) {
					if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
						sk = append(sk, id)
					}
				}
				mu.Unlock()
			}
		}
		orig(e)
	}
	time.Sleep(300 * time.Millisecond)
	s.combat.start()
	defer s.combat.close()
	waitFor(t, "skillhost link", s.combat.link.up)

	n := s.npcs
	n.mu.Lock()
	var mon *NPC
	for _, wid := range []int32{2, 3, 7} {
		for _, o := range n.world(wid).npcs {
			if o.cb.raw != nil && int32(le32(o.cb.raw, 300)) == 34 && npcAIParamsOf(o.cb.raw).attacks && (mon == nil || o.ID < mon.ID) {
				mon = o
			}
		}
		if mon != nil {
			break
		}
	}
	if mon == nil {
		n.mu.Unlock()
		t.Skip("no monster of policy 34 in worlds 2, 3, 7")
	}
	mon.mv.on = false
	mx, my, mz, monID := mon.X, mon.Y, mon.Z, mon.ID
	n.mu.Unlock()
	t.Logf("monster %d tid %d level %d body %.2f", monID, mon.TID, mon.Level, npcBody(mon.cb.raw, mon.Strong))

	p := &Player{RoleID: 1003, Prof: 1, Level: 1, WorldTid: mon.World, X: mx + 1, Y: my, Z: mz, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 1}
	s.world.add(p)
	s.world.markReady(p)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(p.RoleID); return ok && a.known && a.maxHP > 0 })
	waitFor(t, "skills", func() bool { mu.Lock(); defer mu.Unlock(); return len(sk) > 0 })
	stop := make(chan struct{})
	defer close(stop)
	s.startNPCAI(stop)

	s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: monID}})
	fighting := func() bool {
		n.mu.Lock()
		defer n.mu.Unlock()
		return mon.ai != nil && mon.ai.aggro[p.RoleID] > 0
	}
	mu.Lock()
	ids := append([]int64(nil), sk...)
	mu.Unlock()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end) && !fighting(); {
		for _, id := range ids {
			s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(id)}, {K: "target_id", V: monID},
				{K: "pos_x", V: mx}, {K: "pos_y", V: my}, {K: "pos_z", V: mz}, {K: "param", V: int8(0)}})
			time.Sleep(300 * time.Millisecond)
			if fighting() {
				break
			}
		}
	}
	if !fighting() || !n.ext.aggroEv.Load() {
		t.Fatalf("no aggro from AddAggro (events %v), stats %v", n.ext.aggroEv.Load(), s.Stats())
	}
	waitFor(t, "policy skill 245", func() bool { return s.Stats()["npc.policy_skills"] > 0 })
	t.Logf("stats %v", s.Stats())
}
