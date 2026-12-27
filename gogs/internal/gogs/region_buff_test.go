package gogs

import (
	"os"
	"testing"
	"time"
)

// buffAsker asks skillhost for a skill buff: its level + 1, 0 without it.
type buffAsker chan int

func (c buffAsker) hook(s *Server) {
	orig := s.combat.link.onEv
	s.combat.link.onEv = func(e skillEvent) {
		if r := (&skillR{b: e.body}); e.op == 0x9E {
			r.i64()
			if num := r.u16(); num == 1 && r.i32() < 0 {
				select {
				case c <- int(r.u8()):
				default:
				}
			}
		}
		orig(e)
	}
}

func (c buffAsker) level(t *testing.T, s *Server, role int64, buff int32) int {
	t.Helper()
	select {
	case <-c:
	default:
	}
	s.askQuests(map[int64][]int32{role: {buff | regionAskBuff}})
	select {
	case v := <-c:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("no answer for a buff")
	}
	return -1
}

// TestRegionBuffs: the skill buff of a region lies on a player as long as he is
// inside, also between two regions that overlap and after ADD_PLAYER.
func TestRegionBuffs(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	ask := make(buffAsker, 1)
	s := exclusiveServer(t, bin, ask.hook)
	n := s.npcs
	type spot struct {
		world, buff int32
		r           *regionState
	}
	var spots []spot
	seen := map[int32]bool{}
	n.mu.Lock()
	for tid := int32(1); tid < 1000; tid++ {
		w := n.world(tid)
		if w == nil {
			continue
		}
		for _, r := range w.regions {
			if len(r.buffs) > 0 && r.g.req[3] == 0 && !seen[int32(r.buffs[0])] {
				seen[int32(r.buffs[0])] = true
				spots = append(spots, spot{tid, int32(r.buffs[0]), r})
			}
		}
	}
	n.mu.Unlock()
	if len(spots) < 15 {
		t.Fatalf("%d buffs", len(spots))
	}
	p := exclusivePlayer(s, 1001, 80, 1, 0, 0, 0)
	p.info.LeagueId = 77
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(1001); return ok && a.known && a.maxHP > 0 })
	beat := func() { s.regionBeat(); s.npcFlush() }
	none := 0
	for _, sp := range spots {
		g := sp.r.g
		x, z := g.pos[0], g.pos[2]
		if g.shape == 2 {
			x, z = 0, 0
			for _, q := range g.poly {
				x, z = x+q[0]/float32(len(g.poly)), z+q[1]/float32(len(g.poly))
			}
		}
		if g.req[1] != 0 { // needs a buff itself
			s.skillBuff(1001, uint16(g.req[1]), 0)
		}
		n.mu.Lock()
		sp.r.on = true
		if sp.r.feast != nil { // a banquet of his guild
			sp.r.feast.owner = 77
		}
		n.mu.Unlock()
		s.world.move(p, sp.world, x, (g.low+g.high)/2, z, 0)
		beat()
		if g.req[1] != 0 {
			time.Sleep(200 * time.Millisecond)
			beat()
		}
		in := ask.level(t, s, 1001, sp.buff)
		n.mu.Lock()
		inside := sp.r.inside[1001]
		n.mu.Unlock()
		s.world.move(p, 1, 0, 0, 0, 0)
		beat()
		out := ask.level(t, s, 1001, sp.buff)
		t.Logf("world %d region %d buff %d: inside %v level %d, after %d", sp.world, g.id, sp.buff, inside, in-1, out-1)
		if !inside {
			t.Errorf("region %d: not inside", g.id)
		}
		if in == 0 {
			none++
		}
		if out != 0 { // an answer about quests came in between with the old place; the next beat puts it right
			beat()
			out = ask.level(t, s, 1001, sp.buff)
		}
		if out != 0 {
			t.Errorf("buff %d stays", sp.buff)
		}
	}
	if none > 3 {
		t.Errorf("%d buffs did not come", none)
	}

	// two regions with one buff, one over the other
	sp := spots[0]
	n.mu.Lock()
	w := n.worlds[sp.world]
	mk := func(id int32, x float32) *regionState {
		return &regionState{g: &mapRegion{id: id, event: true, pos: [3]float32{x, 0, 5000}, radius: 10, low: -1e6, high: 1e6, req: [7]int32{5: 1},
			enter: sp.r.g.enter}, on: true, inside: map[int64]bool{}, history: map[int64]bool{}, alone: map[int64][]*spawnArea{}, buffs: []uint16{378}}
	}
	w.regions = append(w.regions, mk(-1, 5000), mk(-2, 5012))
	n.mu.Unlock()
	for i, c := range []struct {
		x  float32
		on bool
	}{{4995, true}, {5006, true}, {5015, true}, {5006, true}, {4995, true}, {4900, false}} {
		s.world.move(p, sp.world, c.x, 0, 5000, 0)
		beat()
		if i == 1 { // skillhost gets the player anew
			s.combat.remove(1001)
			s.combatEnter(p)
		}
		if got := ask.level(t, s, 1001, 378); (got > 0) != c.on {
			t.Errorf("step %d at %v: level %d", i, c.x, got-1)
		}
	}
}

// TestMobsFight: ScanEnemy brings two monsters of hostile factions together, the
// other one hits back and one of them dies; friends are left alone.
func TestMobsFight(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	s := exclusiveServer(t, bin)
	n := s.npcs
	n.mu.Lock()
	w := n.world(2)
	var a, b, c *NPC
	for _, o := range w.npcs {
		if o.cb.raw == nil || !n.hittable(o) || !npcAIParamsOf(o.cb.raw).attacks || o.Faction != 256 || o.Level > 40 {
			continue
		}
		for _, o2 := range w.npcs {
			if o2 != o && o2.TID == o.TID && dist2D(o.X, o.Z, o2.X, o2.Z) < 14 {
				if b == nil {
					b = o2
				} else if o2 != b {
					c = o2
				}
			}
		}
		if b != nil && c != nil {
			a = o
			break
		}
		b, c = nil, nil
	}
	if a == nil {
		n.mu.Unlock()
		t.Fatal("no three monsters")
	}
	for _, o := range []*NPC{a, b, c} {
		o.mv.on = false
		o.MaxHP, o.cb.hp = 60, 60
	}
	now := n.now()
	n.scanMobs(w, a, 15, now)
	if a.ai != nil {
		t.Error("fights its own")
	}
	n.changeFaction(w, a, 10) // 512: on the players' side
	if n.hittable(a) || n.fightsPlayers(a) || !n.foes(a, b) || !n.foes(b, a) || n.foes(b, c) {
		t.Error("factions")
	}
	n.scanMobs(w, a, 15, now)
	if a.ai == nil || a.ai.aggro[b.ID] == 0 {
		t.Error("does not fight")
	}
	aid := a.ID
	n.mu.Unlock()
	s.npcFlush()
	fought, dead := false, false
	for i := 0; i < 240 && !dead; i++ {
		s.npcAIBeat()
		time.Sleep(100 * time.Millisecond)
		n.mu.Lock()
		dead = a.cb.dead || b.cb.dead || c.cb.dead // some leave no body
		for _, o := range w.npcs {
			fought = fought || o != a && o.ai != nil && o.ai.aggro[aid] > 0
			dead = dead || o.cb.dead
		}
		n.mu.Unlock()
	}
	n.mu.Lock()
	t.Logf("a %d/%d dead %v, b %d/%d dead %v", a.cb.hp, a.MaxHP, a.cb.dead, b.cb.hp, b.MaxHP, b.cb.dead)
	n.mu.Unlock()
	if !fought || !dead {
		t.Errorf("fought back %v, one dead %v", fought, dead)
	}
}
