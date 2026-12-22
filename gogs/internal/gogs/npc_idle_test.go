package gogs

import (
	"testing"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// TestIdleMonsters: with nobody near a monster gets one heartbeat in 30 s
// unless its template is is_fast; a player near wakes it for 20 s.
func TestIdleMonsters(t *testing.T) {
	n := &npcSystem{}
	now := time.Unix(1e6, 0)
	raw := make([]byte, 400)
	o := &NPC{X: 5, Z: -5}
	o.cb.raw = raw
	beats := func(near [][2]int32, sec int) (c int) {
		for i := 0; i < sec; i++ {
			now = now.Add(time.Second)
			if n.thinks(o, near, now) {
				c++
			}
		}
		return c
	}
	if c := beats(nil, 19); c != 19 {
		t.Fatalf("a new monster thinks at once: %d beats of 19", c)
	}
	beats(nil, 31) // dozes off
	if c := beats(nil, 300); c != 10 {
		t.Fatalf("nobody near: %d beats in 300 s, want 10", c)
	}
	far := n.inspired(map[int64]npcAIPlayer{7: {world: 2, x: 5 + 14*5, z: -5}})[2]
	if c := beats(far, 300); c != 10 {
		t.Fatalf("a player 5 slices away: %d beats in 300 s, want 10", c)
	}
	near := n.inspired(map[int64]npcAIPlayer{7: {world: 2, x: 5 - 14*4, z: 40}})[2]
	if c := beats(near, 60); c != 60 {
		t.Fatalf("a player near: %d beats of 60", c)
	}
	if c := beats(nil, 19); c != 19 {
		t.Fatalf("just after the player left: %d beats of 19", c)
	}
	raw[aiFastOffset] = 1
	if c := beats(nil, 60); c != 60 {
		t.Fatalf("is_fast: %d beats of 60", c)
	}
}

// TestLineIdleCasts: the line's locations with no player in them. Village 12
// alone (30 monsters 6390, skill 851 every second) made 345 casts a minute.
func TestLineIdleCasts(t *testing.T) {
	s := waveServer(t)
	n := s.npcs
	n.mu.Lock()
	for tid := range n.paths {
		if tid < 101 {
			n.world(tid)
		}
	}
	n.mu.Unlock()
	now := time.Now()
	n.clock = func() time.Time { return now }
	defer func() { n.clock = nil }()
	idle, fast := map[uint32]int{}, 0
	for i := 0; i < 360; i++ { // 60 s to doze off, then two minutes
		now = now.Add(500 * time.Millisecond)
		out := n.aiTick(nil, now)
		if i < 120 {
			continue
		}
		n.mu.Lock()
		for _, c := range out.casts {
			if _, o := n.find(c.npc); o != nil && le32(o.cb.raw, aiFastOffset) == 0 {
				idle[o.TID]++
			} else {
				fast++
			}
		}
		n.mu.Unlock()
	}
	sum := 0
	for _, c := range idle {
		sum += c
	}
	t.Logf("2 minutes without players: %d casts, %d of is_fast monsters; %v", sum+fast, fast, idle)
	if sum > 300 {
		t.Errorf("monsters nobody sees cast %d times in 2 minutes", sum)
	}
}

// TestFighterSkills: the monsters that fight like players (policy200.lua:
// 830, the bosses 1006-1008 of dungeon 1011) know their profession, learn its
// skills and use them; a refused skill does not stop them.
func TestFighterSkills(t *testing.T) {
	s := waveServer(t)
	r := newWaveRun(s, 1011, instKeyBase)
	if r == nil {
		t.Fatal("no dungeon 1011")
	}
	defer r.close()
	n := s.npcs
	n.mu.Lock()
	n.activeSpawn(r.w, 153, true)
	n.mu.Unlock()
	beat := func() npcAIOut {
		r.now = r.now.Add(500 * time.Millisecond)
		n.regionTick(r.people())
		return n.aiTick(r.people(), r.now)
	}
	for i := 0; i < 10; i++ {
		n.spawnBeat(r.now)
		beat()
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	var boss *NPC
	for _, o := range r.w.npcs {
		if o.TID == 1006 && o.sc != nil {
			boss = o
		}
	}
	if boss == nil {
		t.Fatal("boss 1006 did not come")
	}
	boss.cb.reg = true
	if len(boss.sc.learn) != 5 {
		t.Fatalf("skills learned %v, want 5", boss.sc.learn)
	}
	L := boss.sc.L
	if err := L.CallByParam(lua.P{Fn: L.GetGlobal("_AIOBJ_GetFakeProfID"), NRet: 1, Protect: true}); err != nil {
		t.Fatal(err)
	}
	if p := L.ToInt(-1); p != 1 {
		t.Errorf("profession %d, want 1", p)
	}
	L.Pop(1)
	for id, cd := range map[int32]int32{4: 500, 21: 15000, 7: 15000, 23: 8000, 819: 30000} {
		n.ext.skills[id] = npcSkillInfo{cd: cd, rng: 5}
	}
	n.addAggro(boss, r.role, 100, r.now)
	used, casts := map[int32]int{}, 0
	r.pl.x, r.pl.y, r.pl.z = boss.X, boss.Y, boss.Z
	// it appears again right in front of the player: the fight is on at its first beat
	boss.sc = nil
	for i := 0; i < 80; i++ {
		n.mu.Unlock()
		for _, c := range beat().casts {
			used[c.skill]++
			ret := int32(0)
			if casts++; casts%4 == 0 { // refused
				ret = 6
			}
			n.onPolicyCast(c.npc, c.skill, ret, 3)
		}
		n.mu.Lock()
	}
	t.Logf("40 s of the fight: %v", used)
	if len(used) < 3 {
		t.Errorf("skills used %v", used)
	}
	for k := range n.ext.lib.bad {
		t.Errorf("script error %s", k)
	}
}
