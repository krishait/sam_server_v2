package gogs

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestChaosRules: the places, the awards of the original data, who starts and
// what the client hears.
func TestChaosRules(t *testing.T) {
	var l []uproto.InstanceRoleInfo
	for id := int64(1); id <= 4; id++ {
		l = append(l, uproto.InstanceRoleInfo{Roleid: id, Name: []byte{65, 0}, Level: 60})
	}
	cfg := &chaosCfg{id: 7248, item: 2102, awards: [5]chaosAward{{1, 16000, 2101, 5000}, {3, 10400, 2101, 4000}, {9, 8000, 2101, 3200}, {18, 5201, 2101, 1601}}}
	f := newBattleField(&battleCfg{id: 7250, prepare: 15}, 8, [2][]uproto.InstanceRoleInfo{l})
	f.chaos = cfg
	if f.full() != 8 || f.loginType() != loginChaos {
		t.Errorf("starts with %d, login %d", f.full(), f.loginType())
	}
	f.players[4].place = chaosOut // never came
	if p := f.chaosPlace(f.players[2]); p != 3 {
		t.Errorf("first out: place %d", p)
	}
	f.chaosGone(2) // keeps his place
	f.chaosGone(3) // sent home: no place
	if f.players[2].place != 3 || f.players[3].place != chaosOut {
		t.Errorf("places %d %d", f.players[2].place, f.players[3].place)
	}
	inst := &instWorld{players: map[int64]*instPlayer{1: {}, 2: {}}, battle: f}
	if w := f.chaosWinner(inst); w != 0 {
		t.Errorf("two are left, %d won", w)
	}
	delete(inst.players, 2)
	if w := f.chaosWinner(inst); w != 1 || f.players[1].place != 1 {
		t.Errorf("winner %d, place %d", w, f.players[1].place)
	}
	if w := f.chaosWinner(inst); w != 0 {
		t.Errorf("%d won twice", w)
	}
	for _, c := range []struct {
		place int
		half  bool
		want  chaosAward
	}{
		{1, false, chaosAward{1, 16000, 2101, 5000}},
		{2, false, chaosAward{3, 10400, 2101, 4000}},
		{3, true, chaosAward{3, 5200, 2101, 2000}},
		{10, true, chaosAward{18, 2600, 2101, 800}},
		{19, false, chaosAward{}},
		{0, false, chaosAward{}},
	} {
		if a := cfg.award(c.place, c.half); a != c.want {
			t.Errorf("place %d: %+v", c.place, a)
		}
	}
	spec := gsproto.Default()
	for _, k := range []*battlePlayer{nil, f.players[1]} {
		b, err := spec.Encode(gsproto.S2C, "chaos_war_info", chaosInfoMsg(f.players[2], k, 3))
		if err != nil {
			t.Fatal(err)
		}
		want := 2 + 8 + 4 + 2 + 3 + 4 + 1 + 8
		if k != nil {
			want += 4 + 2 + 3 + 4
		}
		if len(b) != want {
			t.Errorf("killer %v: %d bytes, want %d", k != nil, len(b), want)
		}
	}
}

// TestChaosConfig reads the wars of the original data.
func TestChaosConfig(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	e, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	for tid, want := range map[int32]int32{7250: 7248, 10807: 10838} {
		c := chaosCfgFrom(e, tid)
		if c == nil || c.id != want || c.item != 2102 {
			t.Fatalf("%d: %+v", tid, c)
		}
		if c.awards[0] != (chaosAward{1, 16000, 2101, 5000}) || c.awards[2].upTo != 9 {
			t.Errorf("%d: awards %+v", tid, c.awards)
		}
	}
}

// TestChaosZones lets the script of the map run for 15 minutes: it picks one
// zone, opens the mines of the phases, after 6 minutes all the others hurt, and
// after 10 minutes that one too.
func TestChaosZones(t *testing.T) {
	s := waveServer(t)
	r := newWaveRun(s, chaosTestTid, instKeyBase)
	defer r.close()
	n := s.npcs
	if len(r.w.inst.entries) < 40 {
		t.Fatalf("%d places to start at", len(r.w.inst.entries))
	}
	n.mu.Lock()
	n.chaosAwake(r.w)
	n.mu.Unlock()
	type state struct {
		zone        int32
		on          map[int32]bool
		mines, hurt int // mines on the map, zones that hurt
	}
	look := func() state {
		st := state{on: map[int32]bool{}}
		n.mu.Lock()
		for id, c := range r.w.ctrls {
			if c.active {
				st.on[id] = true
			}
		}
		for _, g := range r.w.regions {
			if g.on && len(g.buffs) > 0 {
				st.hurt++
			}
		}
		st.zone = int32(n.ext.scene[r.key][1])
		n.mu.Unlock()
		rw := s.rewardSt()
		rw.mu.Lock()
		for _, m := range rw.matters {
			st.mines += b2i(m.world == r.key && !m.gone)
		}
		rw.mu.Unlock()
		return st
	}
	// count is how many of the 13 controllers after the given one are on.
	count := func(st state, first int32) (k int) {
		for i := int32(0); i < 13; i++ {
			k += b2i(st.on[first+i])
		}
		return k
	}
	const start, warn, hurt, mines2, mines3, safe, bosses = 467, 441, 454, 468, 481, 495, 494
	var zone int32
	for sec := 1; sec <= 900; sec++ {
		r.now = r.now.Add(time.Second)
		n.spawnBeat(r.now)
		n.regionTick(r.people())
		n.moveTick()
		n.aiTick(r.people(), r.now)
		s.npcFlush()
		switch sec {
		case 5, 60, 200, 370, 430, 605, 880:
		default:
			continue
		}
		st := look()
		t.Logf("%d s: zone %d, %d controllers on, %d mines, %d zones hurt", sec, st.zone, len(st.on), st.mines, st.hurt)
		if sec == 5 {
			zone = st.zone
			if zone < 1 || zone > 13 {
				t.Fatalf("the script picked zone %d", zone)
			}
		}
		at := zone - 1
		ok := st.zone == zone && st.on[bosses] == (sec >= 60)
		switch {
		case sec < 180:
			ok = ok && st.on[start] && st.mines > 100 && count(st, warn) == 0 && st.hurt == 0
		case sec < 360:
			ok = ok && st.on[start] && count(st, warn) == 12 && !st.on[warn+at] && st.hurt == 0
		case sec < 420:
			ok = ok && !st.on[start] && count(st, warn) == 0 && st.on[safe+at] && st.on[mines2+at] &&
				count(st, hurt) == 12 && !st.on[hurt+at] && st.hurt == 12
		case sec < 600:
			ok = ok && st.on[warn+at] && st.on[safe+at] && st.on[mines3+at] && st.hurt == 12
		default:
			ok = ok && !st.on[safe+at] && count(st, hurt) == 13 && st.hurt == 13
		}
		if !ok {
			t.Errorf("%d s: %+v", sec, st)
		}
	}
}

// TestChaosZoneHurts: whoever stays in a closed zone is dead within seconds.
func TestChaosZoneHurts(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	s := exclusiveServer(t, bin)
	n := s.npcs
	p := exclusivePlayer(s, 1001, 80, 1, 0, 0, 0)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(1001); return ok && a.known && a.maxHP > 0 })
	const c60 = 160
	n.mu.Lock()
	var zone *regionState
	for _, r := range n.world(c60).regions {
		if len(r.buffs) > 0 {
			zone = r
			break
		}
	}
	if zone == nil {
		n.mu.Unlock()
		t.Fatal("no zone that hurts")
	}
	zone.on = true
	n.mu.Unlock()
	var x, z float32
	for _, q := range zone.g.poly {
		x, z = x+q[0]/float32(len(zone.g.poly)), z+q[1]/float32(len(zone.g.poly))
	}
	if zone.g.shape != 2 {
		x, z = zone.g.pos[0], zone.g.pos[2]
	}
	y := (zone.g.low + zone.g.high) / 2
	s.world.move(p, c60, x, y, z, 0)
	s.combat.sendPos(1001, c60, x, y, z, 0)
	end := time.Now().Add(15 * time.Second)
	for !s.isDead(p) {
		if time.Now().After(end) {
			a, _ := s.combat.actor(1001)
			t.Fatalf("lives with %v of %v", a.hp, a.maxHP)
		}
		s.regionBeat()
		s.npcFlush()
		time.Sleep(500 * time.Millisecond)
	}
}

// TestChaosWar10807Entries verifies that Chaos War tid=10807 (whose bornTid=10806
// differs from the 7266 markers in c60/objgen.bytes) still records all 40 entry points.
func TestChaosWar10807Entries(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	dataRoot := filepath.Dir(path)
	c60Obj := filepath.Join(dataRoot, "c60", "objgen.bytes")
	if _, err := os.Stat(c60Obj); err != nil {
		t.Skipf("no c60/objgen.bytes at %s", c60Obj)
	}
	e, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	s := New(DefaultConfig())
	s.npcs = &npcSystem{
		root:     dataRoot,
		paths:    map[int32]string{160: "c60/"},
		objName:  "objgen.bytes",
		hmName:   "heightmap.bytes",
		elems:    e,
		disabled: map[int32]bool{},
		tmpls:    map[uint32]npcTmpl{},
		worlds:   map[int32]*npcWorld{},
		insts:    map[int32]*npcInstWorld{},
		seen:     map[int64]map[int64]bool{},
		quests:   map[int64]map[int32]uint8{},
		rnd:      rand.New(rand.NewSource(1)),
		changed:  map[int32]bool{},
	}
	templ := s.instTemplOf(10807)
	cfg := s.chaosCfgOf(templ)
	if templ == nil || cfg == nil {
		t.Fatalf("missing chaos template/config for 10807: templ=%v cfg=%v", templ, cfg)
	}
	f := newBattleField(&battleCfg{id: templ.id, prepare: templ.prepare}, int(templ.maxTeam), [2][]uproto.InstanceRoleInfo{{{Roleid: 1, Level: 100}}})
	f.chaos = cfg
	inst := s.instMake(templ, 0, 1, 100, 0, nil, func(inst *instWorld) { inst.battle = f })
	if inst == nil {
		t.Fatal("instMake returned nil")
	}
	defer s.instClose(inst)
	s.npcs.mu.Lock()
	iw := s.npcs.insts[inst.key]
	hasEntry := iw != nil && iw.hasEntry
	nEntries := 0
	if iw != nil {
		nEntries = len(iw.entries)
	}
	s.npcs.mu.Unlock()
	if !hasEntry || nEntries != 40 {
		t.Fatalf("chaos 10807 entries: hasEntry=%v count=%d, want true and 40", hasEntry, nEntries)
	}
	x, y, z, _, ok := s.chaosEntry(inst, 0)
	if !ok || (x == 0 && y == 0 && z == 0) {
		t.Fatalf("chaosEntry returned (%v, %v, %v, ok=%v), want non-zero entry", x, y, z, ok)
	}
}
