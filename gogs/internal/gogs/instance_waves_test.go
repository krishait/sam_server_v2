package gogs

import (
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"samnet/internal/gamedata"
)

// waveRun plays an instance copy without clients and skillhost: a strong
// player goes to the nearest monster that can be hit and kills it bit by bit,
// uses what can be used and walks into the event regions. The clock is turned
// by hand.
type waveRun struct {
	s      *Server
	n      *npcSystem
	w      *npcWorld
	t      *instTempl
	key    int32
	role   int64
	now    time.Time
	start  time.Time
	pl     npcAIPlayer
	corpse map[int64]time.Time
	back   map[*NPC]time.Time
	won    time.Duration
	kills  int
	casts  int
	used   int
	peak   int
	quick  bool // kills with one blow
}

const waveRole = 5005

func newWaveRun(s *Server, tid, key int32) *waveRun {
	t := s.instTemplOf(tid)
	if t == nil {
		return nil
	}
	r := &waveRun{s: s, n: s.npcs, t: t, key: key, role: waveRole, start: time.Unix(1766400000, 0),
		corpse: map[int64]time.Time{}, back: map[*NPC]time.Time{}}
	r.now = r.start
	n := r.n
	n.mu.Lock()
	n.clock = func() time.Time { return r.now }
	n.insts[key] = &npcInstWorld{mapTid: t.mapTid, packs: t.packs, ctrl: t.ctrl, bornTid: t.bornTid, rebornTid: t.rebornTid, ratio: t.mobRatio(1),
		level: 60, difficulty: t.difficulty, commander: t.commander, members: 1}
	r.w = n.world(key)
	r.pl = npcAIPlayer{world: key, hp: 1 << 28, maxHP: 1 << 28, level: 80, prof: 1}
	if r.w.inst.hasEntry {
		r.pl.x, r.pl.y, r.pl.z = r.w.inst.entry[0], r.w.inst.entry[1], r.w.inst.entry[2]
	}
	n.mu.Unlock()
	s.ensureMines(key)
	n.mu.Lock()
	n.ext.people = r.people()
	if o := n.commanderOf(r.w); o != nil {
		n.scriptEvent(r.w, o, "OnInstancePlayerOper", luaID(r.role), 1)
	}
	n.mu.Unlock()
	s.npcFlush()
	return r
}

func (r *waveRun) people() map[int64]npcAIPlayer { return map[int64]npcAIPlayer{r.role: r.pl} }

func (r *waveRun) close() {
	r.n.mu.Lock()
	delete(r.n.worlds, r.key)
	delete(r.n.insts, r.key)
	delete(r.n.ext.scene, r.key)
	r.n.clock = nil
	r.n.mu.Unlock()
}

// target is the nearest monster the player can hit.
func (r *waveRun) target() *NPC {
	var best *NPC
	bd := float32(math.MaxFloat32)
	for _, o := range r.w.npcs {
		if o.cb.dead || o.noHit || o.sm != nil || len(o.cb.raw) == 0 {
			continue
		}
		if d := dist2D(o.X, o.Z, r.pl.x, r.pl.z); d < bd {
			best, bd = o, d
		}
	}
	return best
}

func (r *waveRun) goTo(x, y, z float32) bool {
	d := dist2D(r.pl.x, r.pl.z, x, z)
	if d <= 12 {
		r.pl.x, r.pl.y, r.pl.z = x, y, z
		return true
	}
	r.pl.x += (x - r.pl.x) * 12 / d
	r.pl.z += (z - r.pl.z) * 12 / d
	r.pl.y += (y - r.pl.y) * 12 / d
	return false
}

// step is one second.
func (r *waveRun) step() {
	n, s := r.n, r.s
	r.now = r.now.Add(time.Second)
	n.spawnBeat(r.now)
	n.regionTick(r.people())
	n.moveTick()
	n.mu.Lock()
	for _, o := range r.w.npcs {
		o.cb.reg = true // as if skillhost had it
	}
	n.mu.Unlock()
	for i := 0; i < 2; i++ {
		out := n.aiTick(r.people(), r.now.Add(time.Duration(i)*500*time.Millisecond))
		for _, c := range out.casts {
			r.casts++
			n.onPolicyCast(c.npc, c.skill, 0, 3)
		}
		s.npcFlush()
	}
	for id, at := range r.corpse {
		if r.now.After(at) {
			delete(r.corpse, id)
			n.mu.Lock()
			_, o := n.find(id)
			n.mu.Unlock()
			if o != nil {
				s.npcDisappear(id)
				if o.mayRespawn() {
					r.back[o] = r.now.Add(o.cb.refresh)
				}
			}
		}
	}
	for o, at := range r.back {
		if r.now.After(at) {
			delete(r.back, o)
			s.npcRespawn(o)
		}
	}
	n.mu.Lock()
	r.peak = max(r.peak, len(r.w.npcs))
	o := r.target()
	die := false
	if o != nil && r.goTo(o.X, o.Y, o.Z) {
		n.addAggro(o, r.role, 100, r.now)
		if r.quick {
			if r.now.Sub(r.start) > 5*time.Second { // the player loads the map, the scripts have begun
				o.cb.hp = 0
			}
		} else if o.sc != nil { // time for its script
			o.cb.hp -= o.MaxHP/40 + 1
		} else {
			o.cb.hp -= o.MaxHP/4 + 1
		}
		die = o.cb.hp <= 0
	}
	n.mu.Unlock()
	switch {
	case die:
		r.kills++
		if os.Getenv("GOGS_INST_TRACE") != "" {
			println("kill", int(r.now.Sub(r.start).Seconds()), o.TID, o.AreaID, o.sc != nil, r.n.ext.scene[r.key][1], r.n.ext.scene[r.key][2])
		}
		id, tid, corpse := o.ID, int32(o.TID), o.cb.corpse
		s.npcDie(id, r.role)
		r.corpse[id] = r.now.Add(corpse)
		if tid == r.t.winTid && r.won == 0 {
			r.won = r.now.Sub(r.start)
		}
	case o == nil:
		if m := r.mine(); m != nil {
			if r.goTo(m.x, m.y, m.z) {
				r.used++
				s.mineDeeds(m)
				if !m.mine.t.permanent {
					s.mineGone(m)
				}
			}
			return
		}
		r.walkOn()
	}
}

func (r *waveRun) mine() *matter {
	st := r.s.rewardSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	var best *matter
	for _, m := range st.matters {
		if m.world != r.key || m.mine == nil || m.gone {
			continue
		}
		if t := m.mine.t; t.mobPack == 0 && t.minePack == 0 && len(t.ctrlOn.ids)+len(t.ctrlOff.ids) == 0 && !t.sideOn && t.scene[0][0] == 0 {
			continue
		}
		if best == nil || m.id < best.id {
			best = m
		}
	}
	return best
}

// walkOn goes to a region that would do something.
func (r *waveRun) walkOn() {
	for _, g := range r.w.regions {
		if !g.on || g.history[r.role] {
			continue
		}
		for _, e := range g.g.enter {
			if e.typ == regionEvCtrl {
				r.goTo(g.g.pos[0], (g.g.low+g.g.high)/2, g.g.pos[2])
				return
			}
		}
	}
}

func waveServer(t *testing.T) *Server {
	t.Helper()
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" || data == "" {
		t.Skip("GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf = conf, data, os.Getenv("GOGS_GS_EXT")
	s := New(cfg)
	if s.elements() == nil || s.npcs == nil || s.npcs.ext == nil || s.npcs.ext.lib == nil {
		t.Fatal("no game data")
	}
	return s
}

// TestInstanceWaves: dungeons of different kinds get to their win monster by
// their own data: controllers, scripts, regions, gathered things.
func TestInstanceWaves(t *testing.T) {
	s := waveServer(t)
	for i, c := range []struct {
		id    int32
		ctrl  int32 // what the quest of the instance switches on
		kills int
	}{
		{805, 0, 5}, {6862, 0, 4}, {6924, 0, 5}, {6970, 0, 5},
		{10843, 745, 10}, {10847, 745, 10}, // endless illusion: map of a tid2 section, monsters of the floor
	} {
		r := newWaveRun(s, c.id, instKeyBase+int32(i))
		if r == nil {
			t.Errorf("%d: no template", c.id)
			continue
		}
		if c.ctrl != 0 {
			r.n.mu.Lock()
			r.n.activeSpawn(r.w, c.ctrl, true)
			r.n.mu.Unlock()
		}
		for sec := 0; sec < 900 && r.won == 0; sec++ {
			r.step()
		}
		if r.won == 0 || r.kills < c.kills {
			t.Errorf("%d: won after %v, %d kills, %d things used", c.id, r.won, r.kills, r.used)
		}
		t.Logf("%d: won after %v, %d kills, %d casts", c.id, r.won, r.kills, r.casts)
		r.close()
	}
}

// TestInstanceSurvey plays every instance of the data (GOGS_INST_SURVEY=1) or
// the listed ones (GOGS_INST_SURVEY=63,4140); GOGS_INST_QUICK=1: every
// monster dies of one blow.
func TestInstanceSurvey(t *testing.T) {
	want := os.Getenv("GOGS_INST_SURVEY")
	if want == "" {
		t.Skip("GOGS_INST_SURVEY not set")
	}
	s := waveServer(t)
	e := s.elements()
	var ids []int
	if want == "1" {
		_ = e.Each(e.Schema.DataType("DYNAMIC_INSTANCE_CONFIG"), func(r *gamedata.Record) bool {
			ids = append(ids, int(r.ID))
			return true
		})
	} else {
		for _, w := range strings.Split(want, ",") {
			v, _ := strconv.Atoi(w)
			ids = append(ids, v)
		}
	}
	part, parts := 0, 1
	if v := os.Getenv("GOGS_INST_PART"); len(v) == 3 {
		part, parts = int(v[0]-'0'), int(v[2]-'0')
	}
	sort.Ints(ids)
	for i, id := range ids {
		if i%parts != part {
			continue
		}
		r := newWaveRun(s, int32(id), instKeyBase+int32(i%instKeySlots))
		if r == nil {
			t.Logf("%d: no template", id)
			continue
		}
		r.quick = os.Getenv("GOGS_INST_QUICK") != ""
		first := len(r.w.npcs)
		real := time.Now()
		idle, last := 0, 0
		for sec := 0; sec < 1800 && r.won == 0 && idle < 200; sec++ {
			r.step()
			if idle++; r.kills+r.used != last {
				idle, last = 0, r.kills+r.used
			}
			if time.Since(real) > 20*time.Second {
				t.Logf("%d: slow", id)
				break
			}
		}
		left := map[uint32]int{}
		r.n.mu.Lock()
		for _, o := range r.w.npcs {
			if !o.cb.dead {
				left[o.TID]++
			}
		}
		r.n.mu.Unlock()
		res := "WON"
		if r.won == 0 {
			res = "not won"
		}
		t.Logf("%d: %s type %d map %d win %d cmd %d entry %v at %v: start %d peak %d kills %d casts %d used %d left %v (%v)", id, res, r.t.typ, r.t.mapTid,
			r.t.winTid, r.t.commander, r.w.inst.hasEntry, r.now.Sub(r.start), first, r.peak, r.kills, r.casts, r.used, left, time.Since(real).Round(time.Millisecond))
		if os.Getenv("GOGS_INST_TRACE") != "" {
			t.Logf("  scene %v", s.npcs.ext.scene[r.key])
			for cid, sc := range r.w.ctrls {
				var tids []uint32
				for _, a := range sc.areas {
					tids = append(tids, a.a.Gens[0].TID)
				}
				t.Logf("  ctrl %d active %v filled %v off %v: %v", cid, sc.active, sc.filled, sc.off, tids)
			}
			for _, g := range r.w.regions {
				t.Logf("  region %d ctrl %d on %v enter %v done %v req %v", g.g.id, g.g.ctrl, g.on, g.g.enter, g.history[r.role], g.g.req)
			}
		}
		r.close()
	}
}
