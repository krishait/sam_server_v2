package gogs

import (
	"maps"
	"math"
	"os"
	"os/exec"
	"slices"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// exclusiveServer has the real maps; with skillhost when bin is set.
func exclusiveServer(t *testing.T, bin string, hook ...func(*Server)) *Server {
	t.Helper()
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" || data == "" {
		t.Skip("GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf = conf, data, os.Getenv("GOGS_GS_EXT")
	if bin != "" {
		cfg.SkillHost = freeAddr(t)
		cmd := exec.Command(bin, "-listen", cfg.SkillHost, "-gs", os.Getenv("GOGS_GS_BIN"))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	}
	s := New(cfg)
	if s.npcs == nil {
		t.Fatal("no NPC data")
	}
	if bin != "" {
		time.Sleep(3 * time.Second)
		for _, f := range hook {
			f(s)
		}
		s.combat.start()
		t.Cleanup(func() { s.stopTaskBeat(); s.combat.close() })
		waitFor(t, "skillhost link", s.combat.link.up)
	}
	return s
}

func exclusivePlayer(s *Server, role int64, level uint8, world int32, x, y, z float32) *Player {
	p := &Player{RoleID: role, Prof: 1, Level: level, WorldTid: world, X: x, Y: y, Z: z, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: level, WorldTid: world, CampIndex: 255}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	p.info.CreateTime = int32(time.Now().Unix())
	s.world.add(p)
	s.world.markReady(p)
	return p
}

// aloneOf lists the areas of the NPCs a player sees that are his alone.
func aloneOf(s *Server, role int64) map[int32]int {
	s.npcs.mu.Lock()
	defer s.npcs.mu.Unlock()
	out := map[int32]int{}
	for id := range s.npcs.seen[role] {
		if _, o := s.npcs.find(id); o != nil && o.owner != 0 {
			out[o.AreaID]++
			if o.owner != role {
				out[-1]++
			}
		}
	}
	return out
}

// TestExclusiveNPCs: the NPCs of a story step (world 10, region 2088, quest 337,
// areas 2084-2087) come for the player with the quest who walks in, for him
// alone, and go when he leaves or the quest ends.
func TestExclusiveNPCs(t *testing.T) {
	s := exclusiveServer(t, "")
	n := s.npcs
	n.mu.Lock()
	w := n.world(10)
	left := len(w.alone)
	for _, o := range w.npcs {
		if w.alone[o.AreaID] != nil {
			t.Errorf("NPC %d of area %d stands on the map for everybody", o.TID, o.AreaID)
		}
	}
	var g *mapRegion
	for _, r := range w.regions {
		if r.g.id == 2088 {
			g = r.g
		}
	}
	n.mu.Unlock()
	if left < 30 || g == nil {
		t.Fatalf("world 10: %d areas for one player, region 2088 %v", left, g)
	}
	y := g.pos[1]
	a := exclusivePlayer(s, 1, 60, 10, g.pos[0], y, g.pos[2])
	b := exclusivePlayer(s, 2, 60, 10, g.pos[0]+1, y, g.pos[2])
	states := func(role int64, v uint8) {
		s.onQuestStates(&skillR{b: (&skillW{}).i64(role).u16(1).i32(337).u8(v).b})
	}
	beat := func() {
		s.regionBeat()
		s.npcFlush()
		s.refreshNPCs(a)
		s.refreshNPCs(b)
	}
	want := func(what string, p *Player, areas int) {
		t.Helper()
		if l := aloneOf(s, p.RoleID); len(l) != areas || l[-1] != 0 {
			t.Fatalf("%s: player %d sees %v, want %d areas", what, p.RoleID, l, areas)
		}
	}
	beat()
	want("no quest", a, 0)
	states(1, questHas) // the answer alone brings them
	states(2, 0)
	s.refreshNPCs(a)
	s.refreshNPCs(b)
	want("quest", a, 4)
	want("quest of the other", b, 0)
	beat()
	want("stays", a, 4)

	// the monsters fight only him
	n.mu.Lock()
	for _, o := range w.npcs {
		if o.owner == 1 && npcAIParamsOf(o.cb.raw).attacks {
			if n.addAggro(o, 2, 5, time.Now()) || o.ai != nil && o.ai.aggro[2] != 0 {
				t.Error("fights a stranger")
			}
		}
	}
	n.mu.Unlock()

	s.world.move(a, 10, g.pos[0]+200, y, g.pos[2], 0)
	beat()
	want("away", a, 0)
	n.mu.Lock()
	for _, o := range w.npcs {
		if o.owner != 0 {
			t.Error("left on the map")
		}
	}
	known := len(n.quests[1])
	n.mu.Unlock()
	if known != 0 {
		t.Error("old quest states kept")
	}
	s.world.move(a, 10, g.pos[0], y, g.pos[2], 0)
	beat()
	want("back, not asked yet", a, 0)
	states(1, questHas)
	s.refreshNPCs(a)
	want("back", a, 4)
	states(1, questDone)
	s.refreshNPCs(a)
	want("quest done", a, 0)
}

// TestExclusiveSkillhost: the same with the quests of skillhost, and the
// ground under a jump.
func TestExclusiveSkillhost(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	s := exclusiveServer(t, bin)
	n := s.npcs
	type spot struct {
		world, quest int32
		g            *mapRegion
	}
	var spots []spot
	n.mu.Lock()
	for _, world := range []int32{1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12, 13} {
		for _, r := range n.world(world).regions {
			for _, e := range r.g.enter {
				if e.typ == regionEvNPCs {
					spots = append(spots, spot{world, r.g.req[3], r.g})
				}
			}
		}
	}
	n.mu.Unlock()
	t.Logf("%d regions with NPCs for one player", len(spots))
	got := 0
	for i, level := range []uint8{10, 30, 50, 70, 90} {
		p := exclusivePlayer(s, int64(1001+i), level, 10, 600, 0, 600)
		before := s.Stats()["task.loaded"]
		s.combatEnter(p)
		waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > before })
		time.Sleep(time.Second)
		for _, sp := range spots {
			s.world.move(p, sp.world, sp.g.pos[0], sp.g.pos[1], sp.g.pos[2], 0)
			s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(uint32(sp.quest)).i64(0).b, 0, 0, 0, 0, 0, 0)
			s.regionBeat()
			time.Sleep(30 * time.Millisecond)
			s.refreshNPCs(p)
			if l := aloneOf(s, p.RoleID); len(l) > 0 {
				got++
				t.Logf("level %d world %d quest %d: areas %v", level, sp.world, sp.quest, l)
			}
		}
	}
	if got == 0 {
		t.Error("no story step showed its NPCs")
	}

	// the ground: world 10, the height of the terrain when the client knows none
	ch := make(chan float32, 1)
	s.validPos(10, -17, 0, 6, func(y float32) { ch <- y })
	select {
	case y := <-ch:
		h, _ := n.groundY(10, -17, 6)
		t.Logf("ground %.2f, terrain %.2f", y, h)
		if y < h-0.1 || math.IsNaN(float64(y)) {
			t.Error("under the ground")
		}
	case <-time.After(2 * time.Second):
		t.Error("no answer")
	}
	// a jump inside the map: the client sends -1 for the world
	var p *Player
	s.world.mu.Lock()
	p = s.world.players[1003]
	s.world.mu.Unlock()
	s.world.move(p, 10, 600, 0, 600, 0)
	b := s.bagOf(p)
	b.cash = 1000
	goTo := func() Player {
		s.handleSocialCmd(p, "quick_goto", newPkt(101).i32(0).i32(-1).i32(s.cfg.LineID).f32bits(-17).f32bits(0).f32bits(6).b)
		time.Sleep(300 * time.Millisecond)
		return s.world.snap(p)
	}
	revived := func(at time.Time) {
		s.combat.mu.Lock()
		s.combat.actors[p.RoleID].revivedAt = at
		s.combat.mu.Unlock()
	}
	revived(time.Now())
	if v := goTo(); v.X != 600 || b.cash != 1000 {
		t.Errorf("jumped right after a revival: %v,%v,%v cash %d", v.X, v.Y, v.Z, b.cash)
	}
	revived(time.Time{})
	h, _ := n.groundY(10, -17, 6)
	if v := goTo(); v.WorldTid != 10 || v.X != -17 || v.Z != 6 || v.Y < h-0.1 || v.Y > h+0.5 || b.cash != 1000-s.social.quickGotoCash {
		t.Errorf("jump: world %d %v,%v,%v (ground %v) cash %d", v.WorldTid, v.X, v.Y, v.Z, h, b.cash)
	}
	if len(s.posAsks) != 0 {
		t.Error("asks left")
	}
}

// skillBook is the active skills that skillhost told the clients about.
type skillBook struct {
	mu    sync.Mutex
	known map[int64]bool
}

func (b *skillBook) hook(s *Server) {
	b.known = map[int64]bool{}
	orig := s.combat.link.onEv
	s.combat.link.onEv = func(e skillEvent) {
		if e.op == 0x82 {
			r := &skillR{b: e.body}
			r.u8()
			r.i64()
			if m := s.spec.Decode(gsproto.S2C, r.bytes(int(r.u32()))); m.Name == "skill_data" {
				v, _ := m.Fields.Get("items")
				b.mu.Lock()
				for _, it := range v.([]any) {
					if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
						b.known[id] = true
					}
				}
				b.mu.Unlock()
			}
		}
		orig(e)
	}
}

func (b *skillBook) ids() []int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Sorted(maps.Keys(b.known))
}

// TestExclusiveFight: area skills beside a monster that is there for one player
// hurt it when he casts them, and not when another one does.
func TestExclusiveFight(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	var book skillBook
	s := exclusiveServer(t, bin, book.hook)
	n := s.npcs
	n.mu.Lock()
	var mon *NPC
	for _, o := range n.world(2).npcs {
		if o.cb.raw != nil && o.Level >= 20 && o.Level <= 40 && !o.cb.reg && n.hittable(o) && (mon == nil || o.ID < mon.ID) {
			mon = o
		}
	}
	mon.mv.on, mon.owner = false, 1002
	x, y, z, id := mon.X, mon.Y, mon.Z, mon.ID
	n.mu.Unlock()
	owner := exclusivePlayer(s, 1002, 30, 2, x+1, y, z)
	other := exclusivePlayer(s, 1001, 30, 2, x+1, y, z)
	for _, p := range []*Player{owner, other} {
		s.refreshNPCs(p)
		s.combatEnter(p)
		waitFor(t, "player props", func() bool { a, ok := s.combat.actor(p.RoleID); return ok && a.known && a.maxHP > 0 })
	}
	s.handleCombatCmd(owner, "select_target", gsproto.Obj{{K: "id", V: id}})
	time.Sleep(500 * time.Millisecond)
	hit := func(p *Player) bool {
		for i := 0; i < 2; i++ {
			for _, sk := range book.ids() {
				for _, target := range []int64{0, id} {
					s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(sk)}, {K: "target_id", V: target},
						{K: "pos_x", V: x}, {K: "pos_y", V: y}, {K: "pos_z", V: z}, {K: "param", V: int8(0)}})
					time.Sleep(200 * time.Millisecond)
				}
				if a, ok := s.combat.actor(id); !ok || a.hp < a.maxHP {
					return ok
				}
			}
		}
		return false
	}
	if hit(other) {
		t.Error("another player hurt it")
	}
	if !hit(owner) {
		t.Error("its own player can not hurt it")
	}
}
