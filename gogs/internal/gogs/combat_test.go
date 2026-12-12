package gogs

import (
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func TestSkillLinkFrames(t *testing.T) {
	w := (&skillW{}).u8(1).u16(2).i32(-3).i64(4).f32(1.5)
	r := &skillR{b: w.b}
	if r.u8() != 1 || r.bytes(2) == nil || r.i32() != -3 || r.i64() != 4 || r.f32() != 1.5 || r.bad {
		t.Fatal("skillW/skillR round trip")
	}
	if r.u8(); !r.bad {
		t.Fatal("read past the end must fail")
	}
}

func TestCombatOff(t *testing.T) {
	s := New(DefaultConfig())
	if s.combat != nil {
		t.Fatal("combat must be off without skill_host")
	}
	p := &Player{RoleID: 1, Level: 5, visible: map[int64]bool{}}
	s.world.add(p)
	if m := s.selfInfo00(p); m["hp"] != 100 {
		t.Fatalf("self_info_00 without combat: %v", m)
	}
	if s.handleCombatCmd(p, "cast_skill", nil) {
		t.Fatal("cast_skill taken without combat")
	}
}

// TestCombatSkillhost runs gogs against a real skillhost with real server
// data: GOGS_SKILLHOST = path of the skillhost binary (libskill.so next to
// it or in LD_LIBRARY_PATH), GOGS_GS_BIN = the gs executable, plus
// GOGS_GS_CONF / GOGS_GS_DATA as in TestNPCRealData. A level 30 warrior
// kills a monster of world 2 with its skills; the monster dies, disappears
// and comes back; the player dies (event) and revives.
func TestCombatSkillhost(t *testing.T) {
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
	var skills []int64
	got := map[string]int{}
	orig := s.combat.link.onEv
	s.combat.link.onEv = func(e skillEvent) {
		if e.op == 0x82 {
			r := &skillR{b: e.body}
			r.u8()
			r.i64()
			pkt := r.bytes(int(r.u32()))
			m := s.spec.Decode(gsproto.S2C, pkt)
			mu.Lock()
			got[m.Name]++
			if m.Name == "skill_data" {
				v, _ := m.Fields.Get("items")
				for _, it := range v.([]any) {
					if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
						skills = append(skills, id)
					}
				}
			}
			mu.Unlock()
		}
		orig(e)
	}
	time.Sleep(300 * time.Millisecond) // skillhost listening
	s.combat.start()
	defer s.combat.close()
	waitFor(t, "skillhost link", s.combat.link.up)

	// a monster of world 2 and a warrior next to it
	n := s.npcs
	n.mu.Lock()
	w := n.world(2)
	var mon *NPC
	for _, o := range w.npcs {
		if o.cb.raw != nil && o.Level <= 10 && (mon == nil || o.ID < mon.ID) {
			mon = o
		}
	}
	if mon == nil {
		n.mu.Unlock()
		t.Fatal("no monster in world 2")
	}
	mon.mv.on = false
	mon.cb.corpse, mon.cb.refresh = 200*time.Millisecond, 300*time.Millisecond
	mx, my, mz, monID, monHP := mon.X, mon.Y, mon.Z, mon.ID, mon.MaxHP
	n.mu.Unlock()
	t.Logf("monster %d tid %d level %d hp %d at %.1f %.1f %.1f", monID, mon.TID, mon.Level, monHP, mx, my, mz)

	p := &Player{RoleID: 1001, Prof: 1, Level: 30, WorldTid: 2, X: mx + 1, Y: my, Z: mz, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 30}
	s.world.add(p)
	s.world.markReady(p)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(p.RoleID); return ok && a.known && a.maxHP > 0 })
	a, _ := s.combat.actor(p.RoleID)
	mu.Lock()
	t.Logf("player hp %d/%d mp %d/%d run %.1f; skills %v", a.hp, a.maxHP, a.mp, a.maxMP, a.run, skills)
	sk := append([]int64(nil), skills...)
	mu.Unlock()
	if len(sk) == 0 {
		t.Fatal("no skill_data")
	}

	s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: monID}})
	dead := func() bool { return s.Stats()["combat.npc_dead"] > 0 }
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end) && !dead(); {
		for _, id := range sk {
			s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(id)}, {K: "target_id", V: monID},
				{K: "pos_x", V: mx}, {K: "pos_y", V: my}, {K: "pos_z", V: mz}, {K: "param", V: int8(0)}})
			time.Sleep(400 * time.Millisecond)
			if dead() {
				break
			}
		}
	}
	mu.Lock()
	t.Logf("packets from skillhost: %v", got)
	mu.Unlock()
	if !dead() {
		h, _ := s.combat.actor(monID)
		t.Fatalf("monster not dead after 60 s, hp %d/%d, stats %v", h.hp, h.maxHP, s.Stats())
	}
	// The monster AI does not run here (see npc_ai_test.go), so the caster's
	// own area skills must not touch it (gs TestEnchantRule / dofilter by
	// affect_type).
	if a, _ := s.combat.actor(p.RoleID); a.hp < a.maxHP {
		t.Fatalf("player hurt by own skills: hp %d/%d", a.hp, a.maxHP)
	}
	waitFor(t, "respawn", func() bool { return s.Stats()["combat.npc_respawn"] > 0 })
	n.mu.Lock()
	_, old := n.find(monID)
	respawned := 0
	for id, o := range w.npcs {
		if id&^(0xffff<<24) == monID && id != monID && !o.cb.dead {
			respawned++
		}
	}
	n.mu.Unlock()
	if old != nil || respawned != 1 {
		t.Fatalf("after respawn: old still there %v, new %d", old != nil, respawned)
	}

	// player death and the free revival
	s.combat.onEvent(skillEvent{op: 0x84, body: (&skillW{}).i64(p.RoleID).i64(monID).b})
	if a, _ := s.combat.actor(p.RoleID); !a.dead || a.deaths != 1 {
		t.Fatalf("player after death: %+v", a)
	}
	// re-registration (skillhost reconnect) must not bring the dead back
	s.combatEnter(p)
	time.Sleep(300 * time.Millisecond)
	if a, _ := s.combat.actor(p.RoleID); !a.dead || a.hp != 0 {
		t.Fatalf("dead player re-registered alive: %+v", a)
	}
	if st := s.selfState(p)["state"]; st != uint64(1) {
		t.Fatalf("self_info state of a dead player %v", st)
	}
	s.combat.mu.Lock()
	s.combat.actors[p.RoleID].reviveWait = 0
	s.combat.mu.Unlock()
	s.handleCombatCmd(p, "resurrect_op", gsproto.Obj{{K: "free", V: int8(1)}})
	waitFor(t, "revived HP", func() bool {
		a, _ := s.combat.actor(p.RoleID)
		return !a.dead && a.hp > 0 && a.hp < a.maxHP
	})
	a, _ = s.combat.actor(p.RoleID)
	t.Logf("revived with hp %d/%d (free %.2f) at %+v", a.hp, a.maxHP, s.combat.freeHP, s.world.snap(p))
}
