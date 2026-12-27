package gogs

import (
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func TestBossTuneFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), bossTuneFile)
	known := func(tid uint32) bool { return tid < 100 }
	load := func(text string) map[tuneKey]*bossTune {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return loadBossTune(path, known, known)
	}
	if l := loadBossTune(path, known, known); l != nil {
		t.Fatalf("no file: %v", l)
	}
	if l := load("# only a comment\n"); len(l) != 0 {
		t.Fatalf("empty file: %v", l)
	}
	if l := load("bosses:\n  - {id: 5, helth: 3}\n"); l != nil {
		t.Fatalf("unknown key: %v", l)
	}
	l := load(`bosses:
  - {map: 26, id: 5, name: "Дракон", hp: 500, defense: 0, max_hit: 0.5, player_min: 6, player_max: 30}
  - {id: 5, damage: 70}
  - {id: 0, hp: 1}
  - {id: 200, hp: 1}
  - {id: 6, hp: 0}
  - {id: 7, damage: -1}
  - {id: 8, max_hit: 101}
  - {id: 9, player_min: .nan}
  - {id: 10, player_min: 40, player_max: 30}
  - {id: 11, reward: {who: nobody}}
  - {id: 12, reward: {items: [{id: 300}]}}
  - {id: 13, reward: {items: [{id: 5, count: 0}]}}
  - {id: 14, reward: {items: [{id: 5, chance: 101}]}}
  - {id: 15, reward: {exp: .nan}}
  -
`)
	if len(l) != 2 {
		t.Fatalf("%d entries, want 2", len(l))
	}

	n := &npcSystem{tunes: l}
	raw := make([]byte, 1304)
	put32(raw, monHP, 90)
	putF(raw, monHPFactor, 3)
	put32(raw, monHPMin, 900)
	put32(raw, monDmgLow, 10)
	put32(raw, monDmgHigh, 20)
	put32(raw, monDef, 30)
	tm := npcTmpl{ok: true, hp: 900, level: 90}
	got, r := n.instMob(&npcWorld{tid: 26}, 5, tm, raw)
	if got.hp != 500 || got.level != 90 || le32(r, monHP) != 500 || math.Float32frombits(le32(r, monHPFactor)) != 1 ||
		le32(r, monHPMin) != 0 || le32(r, monDef) != 0 || le32(r, monDmgLow) != 10 || le32(r, monDmgHigh) != 20 {
		t.Fatalf("map 26: %+v, hp %d def %d", got, le32(r, monHP), le32(r, monDef))
	}
	got, r = n.instMob(&npcWorld{tid: 2}, 5, tm, raw) // the entry for every map
	if got.hp != 900 || le32(r, monDmgLow) != 70 || le32(r, monDmgHigh) != 70 || le32(r, monDef) != 30 {
		t.Fatalf("map 2: %+v", got)
	}
	if le32(raw, monHP) != 90 || le32(raw, monDmgLow) != 10 {
		t.Fatal("the shared record was changed")
	}
	if got, _ = n.instMob(&npcWorld{tid: 26, inst: &npcInstWorld{}}, 5, tm, raw); got != tm {
		t.Fatal("a dungeon was changed")
	}
	if e := l[tuneKey{26, 5}]; e.maxHit(500) != 3 || e.maxHit(1) != 1 || l[tuneKey{0, 5}].maxHit(500) != 0 {
		t.Fatal("maxHit")
	}
}

// bossData gives the test a data folder with this boss_tune.yaml.
func bossData(t *testing.T, text string) {
	t.Helper()
	src := os.Getenv("GOGS_GS_DATA")
	if src == "" {
		t.Skip("GOGS_GS_DATA not set")
	}
	data := t.TempDir()
	files, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Name() == bossTuneFile {
			continue
		}
		p, err := filepath.EvalSymlinks(filepath.Join(src, f.Name()))
		if err == nil {
			p, err = filepath.Abs(p)
		}
		if err == nil {
			err = os.Symlink(p, filepath.Join(data, f.Name()))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(data, bossTuneFile), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOGS_GS_DATA", data)
}

// TestBossTuneFight (real skillhost, see TestCombatSkillhost): a very strong
// and a weak player fight the dragon of the island. No hit takes more from it
// than max_hit, its hits take player_min of the full HP of either player.
func TestBossTuneFight(t *testing.T) {
	const dragon, fullHP = 13782, 500_000_000
	text := "bosses:\n  - {map: 26, id: 13782, hp: 500000000, max_hit: 0.02, player_min: 8, player_max: 30}\n"
	bossData(t, text)

	var mu sync.Mutex
	var skills []uint16
	hits := map[[2]int64][]int64{} // attacker, victim
	s := startSkillhostTest(t, func(_ int64, m *gsproto.Msg) {
		mu.Lock()
		defer mu.Unlock()
		switch m.Name {
		case "skill_data":
			v, _ := m.Fields.Get("items")
			for _, it := range v.([]any) {
				if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
					skills = append(skills, uint16(id))
				}
			}
		case "object_be_attacked":
			a, _ := m.Fields.Int("attacker")
			b, _ := m.Fields.Int("victim")
			d, _ := m.Fields.Int("damage")
			hits[[2]int64{a, b}] = append(hits[[2]int64{a, b}], d)
		}
	}, nil)
	stop := make(chan struct{})
	defer close(stop)
	s.startNPCAI(stop)
	n := s.npcs
	n.mu.Lock()
	var boss *NPC
	for _, o := range n.world(26).npcs {
		if o.TID == dragon {
			boss = o
		}
	}
	if boss == nil || boss.MaxHP != fullHP {
		n.mu.Unlock()
		t.Fatalf("dragon %+v", boss)
	}
	id, x, y, z := boss.ID, boss.X, boss.Y, boss.Z
	n.mu.Unlock()

	// what the player has on top of its level (enh_param in active_prop)
	stat := func(off int, v int32) growProp { return growProp{uint16(768 + off), uint32(v)} }
	stats := map[int64][]growProp{
		1001: {stat(0, 69_400_000), stat(248, 3_550_000), stat(252, 3_550_000), stat(264, 1_248_000), stat(232, 329_000), stat(284, 378_000)},
		1002: {stat(0, 5_000_000), stat(248, 300_000), stat(252, 300_000), stat(264, 100_000), stat(232, 30_000)},
	}
	for role, l := range stats {
		s.grown.mu.Lock()
		if s.grown.m == nil {
			s.grown.m = map[int64]*growRole{}
		}
		s.grown.m[role] = &growRole{extra: l}
		s.grown.mu.Unlock()
		p := &Player{RoleID: role, Prof: 1, Level: 90, WorldTid: 26, X: x + 2, Y: y, Z: z, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 90}
		s.world.add(p)
		s.world.markReady(p)
		s.refreshNPCs(p)
		s.combatEnter(p)
		s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: id}})
	}
	waitFor(t, "skills", func() bool { mu.Lock(); defer mu.Unlock(); return len(skills) > 0 })
	mu.Lock()
	list := append([]uint16(nil), skills...)
	mu.Unlock()
	count := func(a, b int64) int { mu.Lock(); defer mu.Unlock(); return len(hits[[2]int64{a, b}]) }
	done := func() bool {
		return count(1001, id) >= 3 && count(1002, id) >= 3 && count(id, 1001)+count(id, 1002) >= 2
	}
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end) && !done(); {
		for _, sk := range list {
			for role := range stats {
				s.handleCombatCmd(s.world.Get(role), "cast_skill", gsproto.Obj{{K: "skill_id", V: sk}, {K: "target_id", V: id},
					{K: "pos_x", V: x}, {K: "pos_y", V: y}, {K: "pos_z", V: z}, {K: "param", V: int8(0)}})
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if !done() {
		t.Fatalf("no fight: %v", hits)
	}
	mu.Lock()
	defer mu.Unlock()
	const most = fullHP / 10000 * 2 // 0.02 percent
	for k, l := range hits {
		if k[1] == id {
			for _, d := range l {
				if d > most || k[0] == 1001 && d < most*84/100 {
					t.Errorf("player %d hit for %d, limit %d", k[0], d, most)
				}
			}
			continue
		}
		if k[0] != id {
			continue // other monsters
		}
		a, _ := s.combat.actor(k[1])
		for _, d := range l {
			if part := float64(d) / float64(a.maxHP) * 100; part < 7.9 || part > 30.1 {
				t.Errorf("dragon took %.1f %% of player %d", part, k[1])
			}
		}
	}
	if t.Failed() {
		t.Log(hits)
	}
}

// TestBossReward (real skillhost): the dragon of the island dies. Both players
// who hit it get the whole reward, the bound item bound; what is not picked up
// goes by mail; the drop of data_base.bytes stays away.
func TestBossReward(t *testing.T) {
	const dragon = 13782
	bossData(t, `bosses:
  - map: 26
    id: 13782
    hp: 1000
    damage: 0
    defense: 0
    max_hit: 20
    player_max: 1
    reward:
      min_damage: 5
      own_drop: false
      exp: 10
      money: 777
      items:
        - {id: 2467, count: 7, bind: true}
        - {id: 1653, count: 2, chance: 100}
        - {id: 1615, chance: 0}
`)
	var mu sync.Mutex
	var skills []uint16
	s := startSkillhostTest(t, func(_ int64, m *gsproto.Msg) {
		if m.Name != "skill_data" {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		v, _ := m.Fields.Get("items")
		for _, it := range v.([]any) {
			if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
				skills = append(skills, uint16(id))
			}
		}
	}, nil)
	n := s.npcs
	n.mu.Lock()
	var id int64
	var x, y, z float32
	for _, o := range n.world(26).npcs {
		if o.TID == dragon {
			id, x, y, z = o.ID, o.X, o.Y, o.Z
		}
	}
	n.mu.Unlock()
	roles := []int64{1001, 1002}
	for _, role := range roles {
		p := &Player{RoleID: role, Prof: 1, Level: 90, WorldTid: 26, X: x + 2, Y: y, Z: z, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 90}
		s.world.add(p)
		s.world.markReady(p)
		s.refreshNPCs(p)
		s.combatEnter(p)
		s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: id}})
	}
	waitFor(t, "skills", func() bool { mu.Lock(); defer mu.Unlock(); return len(skills) > 0 })
	mu.Lock()
	list := append([]uint16(nil), skills...)
	mu.Unlock()
	st := s.rewardSt()
	drops := func() map[int64][]*matter {
		out := map[int64][]*matter{}
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, m := range st.matters {
			if m.mine == nil {
				out[m.owner] = append(out[m.owner], m)
			}
		}
		return out
	}
	got := map[int64][]*matter{}
	for end := time.Now().Add(40 * time.Second); time.Now().Before(end) && len(got) < 2; {
		for i := range list {
			for j, role := range roles { // one after the other, so that both take a part
				s.handleCombatCmd(s.world.Get(role), "cast_skill", gsproto.Obj{{K: "skill_id", V: list[(i+j)%len(list)]}, {K: "target_id", V: id},
					{K: "pos_x", V: x}, {K: "pos_y", V: y}, {K: "pos_z", V: z}, {K: "param", V: int8(0)}})
			}
			time.Sleep(50 * time.Millisecond)
			for r, l := range drops() {
				if len(l) > len(got[r]) {
					got[r] = l
				}
			}
		}
	}
	time.Sleep(200 * time.Millisecond) // the rest of the same drop
	for r, l := range drops() {
		if len(l) > len(got[r]) {
			got[r] = l
		}
	}
	lost := func() uint64 { s.smu.Lock(); defer s.smu.Unlock(); return uint64(s.stats["mail.item_lost"]) }
	if len(got[1002]) > 0 { // nobody picked it up: not a rare item, still a mail (here without a link)
		n := lost()
		for _, m := range got[1002] {
			if m.item != nil && m.item.tid == 1653 {
				s.matterExpire(m)
				break
			}
		}
		if lost() != n+1 {
			t.Error("an item of the reward was not mailed")
		}
	}
	for _, role := range roles {
		count, money := map[int32]int64{}, uint32(0)
		for _, m := range got[role] {
			if m.item == nil {
				money += m.money
				continue
			}
			count[int32(m.item.tid)] += int64(m.item.count)
			if bound := m.item.proc&procBind2 != 0; int32(m.item.tid) == 2467 && !bound {
				t.Errorf("role %d: item 2467 is not bound", role)
			}
			if !m.mailed || m.quality > 0x7f {
				t.Errorf("role %d: item %d: mailed %v quality %d", role, m.item.tid, m.mailed, m.quality)
			}
		}
		if money != 777 || count[2467] != 7 || count[1653] != 2 || len(count) != 2 {
			t.Errorf("role %d got %v, money %d", role, count, money)
		}
	}
}
