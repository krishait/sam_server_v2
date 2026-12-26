package gogs

import (
	"encoding/binary"
	"os"
	"os/exec"
	"sort"
	"sync"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func TestJudgeTime(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	d := func(y, mo, da, h, mi, w int32) baseTm { return baseTm{y, mo, da, h, mi, w} }
	for _, c := range []struct {
		name       string
		typ        int32
		start, end baseTm
		now        string
		want       bool
	}{
		{"dates in", 1, d(2020, 3, 17, 0, 0, 0), d(2030, 1, 1, 0, 0, 0), "2026-12-22 10:00:00", true},
		{"dates last minute", 1, d(2020, 3, 17, 0, 0, 0), d(2026, 12, 22, 10, 0, 0), "2026-12-22 10:00:59", true},
		{"dates over", 1, d(2020, 3, 17, 0, 0, 0), d(2026, 12, 22, 10, 0, 0), "2026-12-22 10:01:00", false},
		{"month day", 2, d(0, 0, 5, 8, 0, 0), d(0, 0, 7, 9, 0, 0), "2026-12-06 23:00:00", true},
		{"month day early", 2, d(0, 0, 5, 8, 0, 0), d(0, 0, 7, 9, 0, 0), "2026-12-05 07:59:00", false},
		{"day 31 in a short month", 2, d(0, 0, 31, 8, 0, 0), d(0, 0, 31, 20, 0, 0), "2026-11-30 12:00:00", true},
		{"Wednesday 5:00", 3, d(0, 0, 0, 5, 0, 3), d(0, 0, 0, 5, 0, 4), "2026-12-23 05:00:00", true},
		{"Thursday 5:01", 3, d(0, 0, 0, 5, 0, 3), d(0, 0, 0, 5, 0, 4), "2026-12-24 05:01:00", false},
		{"Sunday is 7", 3, d(0, 0, 0, 0, 0, 6), d(0, 0, 0, 23, 59, 7), "2026-12-27 12:00:00", true},
		{"daily", 4, d(0, 0, 0, 19, 0, 0), d(0, 0, 0, 19, 59, 0), "2026-12-22 19:59:30", true},
		{"daily after", 4, d(0, 0, 0, 19, 0, 0), d(0, 0, 0, 19, 59, 0), "2026-12-22 20:00:00", false},
		{"over midnight late", 4, d(0, 0, 0, 22, 0, 0), d(0, 0, 0, 2, 0, 0), "2026-12-22 23:00:00", true},
		{"over midnight noon", 4, d(0, 0, 0, 22, 0, 0), d(0, 0, 0, 2, 0, 0), "2026-12-22 12:00:00", false},
		{"unknown type", 9, baseTm{}, baseTm{}, "2026-12-22 12:00:00", false},
	} {
		if got := judgeTime(c.typ, c.start, c.end, at(c.now)); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestPersonalEmpty: when a personal instance without players closes.
func TestPersonalEmpty(t *testing.T) {
	for _, c := range []struct {
		name   string
		resume bool
		left   bool
		status int
		want   int
	}{
		{"lost connection", true, false, instStatusOpen, instResumeSecs},
		{"no way back", false, false, instStatusOpen, 1},
		{"left by itself", true, true, instStatusOpen, 1},
		{"finished", true, false, instStatusFinish, 1},
	} {
		in := &instWorld{t: &instTempl{resume: c.resume}, status: c.status, left: map[int64]bool{}}
		if c.left {
			in.left[1] = true
		}
		got := 0
		for i := 1; i <= 200 && got == 0; i++ {
			if in.personalEmpty(); in.status == instStatusClosing {
				got = i
			}
		}
		if got != c.want {
			t.Errorf("%s: closed after %d s, want %d", c.name, got, c.want)
		}
	}
}

func TestInstanceMobLevel(t *testing.T) {
	w := make([]byte, 8+4*levelTableLen)
	put32(w, 8+4*(50-1), 300)
	put32(w, 8+4*(60-1), 100)
	tm := func(mode int32) *instTempl { return &instTempl{levelMode: mode, level: 33, minLvl: 20, maxLvl: 100} }
	for _, c := range []struct {
		name   string
		mode   int32
		levels []int32
		want   int32
	}{
		{"fixed", 0, []int32{50, 60}, 33},
		{"weighted average", 1, []int32{50, 60}, 53}, // 52.5 + 0.5
		{"only members within the limits", 1, []int32{10, 60, 150}, 60},
		{"nobody counts", 1, []int32{10}, 33},
		{"owner", 2, []int32{71, 50}, 71},
	} {
		if got := tm(c.mode).mobLevel(c.levels, w); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

// TestInstanceMonsters: the monsters of an instance by its level and
// difficulty, from the real data, and the refusal outside of its open time.
func TestInstanceMonsters(t *testing.T) {
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" || data == "" {
		t.Skip("GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf = conf, data, os.Getenv("GOGS_GS_EXT")
	s := New(cfg)
	e := s.elements()
	if e == nil || s.npcs == nil {
		t.Fatal("no game data")
	}
	n := s.npcs
	n.mu.Lock()
	in := func(off int, r []byte) int32 { return int32(le32(r, off)) }
	hard, adaptive := 0, 0
	common := levelTable(e, "COMMON_MONSTER_CONFIG")
	if common == nil || levelTable(e, "LEVEL_ADAPT_WEIGHT_CONFIG") == nil {
		t.Fatal("no level tables")
	}
	_ = e.Each(e.Schema.DataType("MONSTER_CONFIG"), func(r *gamedata.Record) bool {
		raw := r.Raw
		plain := n.tmpl(r.ID, false)
		mob := func(level, diff int32) (npcTmpl, []byte) {
			return n.instMob(&npcWorld{inst: &npcInstWorld{level: level, difficulty: diff}}, r.ID, plain, raw)
		}
		if tm, _ := n.instMob(&npcWorld{}, r.ID, plain, raw); tm != plain {
			t.Fatalf("%d changed outside of instances", r.ID)
		}
		if tm, _ := mob(0, 1); tm != plain {
			t.Fatalf("%d changed in a normal instance without a level", r.ID)
		}
		if in(monEnhance, raw) != 0 {
			hard++
			tm, got := mob(0, 2)
			e0 := raw[monEnhance:]
			if tm.hp != plain.hp+in(12, e0) || tm.level != uint8(int32(plain.level)+in(24, e0)) ||
				in(monDmgLow, got) != in(monDmgLow, raw)+in(4, e0) || in(monDef, got) != in(monDef, raw)+in(8, e0) {
				t.Fatalf("%d hard: %d/%d dmg %d, enhance % x", r.ID, tm.hp, tm.level, in(monDmgLow, got), e0[:monEnhanceLen])
			}
			prop := npcBaseProp(got)
			if in(0, prop) != tm.hp || in(236, prop) != in(monDmgLow, got) {
				t.Fatalf("%d hard: prop HP %d dmg %d", r.ID, in(0, prop), in(236, prop))
			}
			a, mode := npcExp(raw)
			if b, _ := npcExp(got); mode != 2 && b-a != int64(in(36, e0)) && a+int64(in(36, e0)) < 1<<24 {
				t.Fatalf("%d hard: exp %d -> %d, want +%d", r.ID, a, b, in(36, e0))
			}
		}
		if in(monAdaptive, raw) != 0 {
			adaptive++
			tm, got := mob(70, 1)
			src, err := e.GetByName("MONSTER_CONFIG", uint32(levelValue(common, 70+in(monAdaptRange, raw))))
			if err != nil {
				t.Fatal(err)
			}
			want := in(monDmgLow, raw)
			if want == 0 {
				want = in(monDmgLow, src.Raw)
			}
			if tm.level != uint8(70+in(monAdaptRange, raw)) || in(monDmgLow, got) != want || tm.hp <= 0 {
				t.Fatalf("%d level 70: level %d hp %d dmg %d, want dmg %d", r.ID, tm.level, tm.hp, in(monDmgLow, got), want)
			}
			if low, _ := mob(20, 1); in(monHP, raw) == 0 && in(monHPMin, raw) == 0 && low.hp >= tm.hp {
				t.Fatalf("%d: HP %d at level 20, %d at 70", r.ID, low.hp, tm.hp)
			}
		} else if tm, _ := mob(70, 1); tm != plain {
			t.Fatalf("%d is not adaptive but changed", r.ID)
		}
		return true
	})
	n.mu.Unlock()
	if hard == 0 || adaptive == 0 {
		t.Fatalf("%d hard, %d adaptive monsters", hard, adaptive)
	}
	t.Logf("%d monsters with a hard mode, %d adaptive", hard, adaptive)

	// 8190 is open until 2030
	tm := s.instTemplOf(8190)
	if tm == nil || len(tm.open) == 0 {
		t.Fatalf("instance 8190 without open times: %+v", tm)
	}
	var last []byte
	s.bags.out = func(p *Player, b []byte) { last = append([]byte(nil), b...) }
	defer func() { instNow = time.Now }()
	const role = 4242
	level := uint8(max(tm.minLvl, 60))
	p := &Player{RoleID: role, Prof: 1, Level: level, WorldTid: 2, X: 10, Y: 5, Z: 20, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: level, WorldTid: 2, FightValue: 1 << 30}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	s.world.add(p)
	s.world.markReady(p)
	if code := s.instCheck(p, tm, false); code != 0 {
		t.Fatalf("the player may not enter 8190: %#x", code)
	}
	instNow = func() time.Time { return time.Date(2032, 1, 1, 12, 0, 0, 0, time.Local) }
	q := make([]byte, 22)
	q[0] = 40
	binary.LittleEndian.PutUint32(q[2:], 8190)
	s.handleInstanceCmd(p, "create_instance", q)
	if len(last) < 10 || binary.LittleEndian.Uint16(last) != s2cInstCreateResult || binary.LittleEndian.Uint32(last[2:]) != errInstClosedTime {
		t.Fatalf("create in 2032: % x", last)
	}
	if !tm.isOpen(time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)) {
		t.Fatal("8190 is closed in 2026")
	}
}

// TestInstanceDropSkillhost: a monster that has only a drop table of the hard
// mode (MONSTER_CONFIG instance_id_drop_table) drops items in a hard instance
// and none in a normal one. Env as in TestCombatSkillhost.
func TestInstanceDropSkillhost(t *testing.T) {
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
	items := map[int32]int{} // world -> dropped items
	orig := s.combat.link.onEv
	s.combat.link.onEv = func(e skillEvent) {
		r := &skillR{b: e.body}
		switch e.op {
		case 0x82:
			r.u8()
			r.i64()
			if m := s.spec.Decode(gsproto.S2C, r.bytes(int(r.u32()))); m.Name == "skill_data" {
				v, _ := m.Fields.Get("items")
				mu.Lock()
				for _, it := range v.([]any) {
					if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
						skills = append(skills, id)
					}
				}
				mu.Unlock()
			}
		case 0x8E:
			r.i64()
			r.i64()
			world := r.i32()
			r.bytes(16)
			r.bytes(5 * int(r.u16()))
			mu.Lock()
			items[world] += int(r.u16())
			mu.Unlock()
		}
		orig(e)
	}

	// monsters with nothing but a hard mode table
	e := s.elements()
	var tids []uint32
	_ = e.Each(e.Schema.DataType("MONSTER_CONFIG"), func(r *gamedata.Record) bool {
		any := func(off, n int) bool {
			for i := 0; i < n; i++ {
				if le32(r.Raw, off+4*i) != 0 {
					return true
				}
			}
			return false
		}
		if any(852, 12) && !any(804, 12) && !any(996, 8) && le32(r.Raw, 232) != 0 && le32(r.Raw, 772) == 0 {
			tids = append(tids, r.ID)
		}
		return true
	})
	if len(tids) == 0 {
		t.Fatal("no monster with only a hard mode table")
	}
	sort.Slice(tids, func(i, j int) bool { return tids[i] < tids[j] })

	time.Sleep(2 * time.Second) // skillhost loads the gs data
	s.combat.start()
	defer s.combat.close()
	waitFor(t, "skillhost link", s.combat.link.up)
	// The hard tables give nothing in about 40 % of the kills: up to 16 of them,
	// to the first item.
	run := func(role int64, key, diff int32, kills int) int {
		it := *s.instTemplOf(63)
		it.difficulty = diff
		st := s.instSt()
		st.mu.Lock()
		st.byKey[key] = &instWorld{key: key, t: &it, players: map[int64]*instPlayer{}}
		st.mu.Unlock()
		n := s.npcs
		n.mu.Lock()
		n.insts[key] = &npcInstWorld{mapTid: it.mapTid, ctrl: it.ctrl, bornTid: it.bornTid, rebornTid: it.rebornTid,
			ratio: mobRatio{1, 1, 1, 1}, level: it.level, difficulty: diff}
		w := n.world(key)
		var mons []*NPC
		for _, o := range w.npcs {
			o.mv.on = false
			if !o.Service && len(mons) < kills {
				tid := tids[len(mons)%len(tids)]
				r, err := e.GetByName("MONSTER_CONFIG", tid)
				if err != nil {
					t.Fatal(err)
				}
				o.TID, o.MaxHP, o.Level = tid, 50, 30
				o.cb.raw, o.cb.hp = r.Raw, 50
				o.Faction = 256
				o.noHit = !n.hittable(o)
				mons = append(mons, o)
			}
		}
		n.mu.Unlock()
		p := &Player{RoleID: role, Prof: 1, Level: 60, WorldTid: key, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60}
		p.X, p.Y, p.Z = mons[0].X+1, mons[0].Y, mons[0].Z
		mu.Lock()
		skills = nil
		mu.Unlock()
		s.world.add(p)
		s.world.markReady(p)
		s.refreshNPCs(p)
		s.combatEnter(p)
		waitFor(t, "skills", func() bool { mu.Lock(); defer mu.Unlock(); return len(skills) > 0 })
		mu.Lock()
		sk := append([]int64(nil), skills...)
		mu.Unlock()
		for _, o := range mons {
			s.world.mu.Lock()
			p.X, p.Y, p.Z = o.X+1, o.Y, o.Z
			s.world.mu.Unlock()
			s.combat.sendPos(role, key, o.X+1, o.Y, o.Z, 0)
			s.refreshNPCs(p)
			s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: o.ID}})
			dead := func() bool { n.mu.Lock(); defer n.mu.Unlock(); return o.cb.dead }
			for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && !dead(); {
				for _, id := range sk {
					s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(id)}, {K: "target_id", V: o.ID},
						{K: "pos_x", V: o.X}, {K: "pos_y", V: o.Y}, {K: "pos_z", V: o.Z}, {K: "param", V: int8(0)}})
					time.Sleep(300 * time.Millisecond)
					if dead() {
						break
					}
				}
			}
			if !dead() {
				t.Fatalf("monster %d not dead, stats %v", o.TID, s.Stats())
			}
			time.Sleep(300 * time.Millisecond)
			mu.Lock()
			got := items[key]
			mu.Unlock()
			if got > 0 {
				break
			}
		}
		s.leave(role)
		mu.Lock()
		defer mu.Unlock()
		return items[key]
	}
	normal, hard := run(1021, instKeyBase+1, 1, 4), run(1022, instKeyBase+2, 2, 16)
	t.Logf("monsters %v: %d items in a normal instance, %d in a hard one", tids[:min(len(tids), 4)], normal, hard)
	if normal != 0 || hard == 0 {
		t.Fatalf("items: normal %d, hard %d", normal, hard)
	}
}

func TestPlatformJudgeMinFightValue(t *testing.T) {
	s := New(DefaultConfig())
	p := &Player{RoleID: 5001, Level: 60, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Level: 60, WorldTid: 2, FightValue: 5000}
	s.world.add(p)

	tm := &instTempl{id: 9999, typ: 1, minLvl: 1, maxLvl: 100, minFight: 10000}
	if code := s.platformJudge(p, tm, 0); code != errInstFightValue {
		t.Fatalf("FightValue 5000 < 10000: got %#x, want %#x", code, errInstFightValue)
	}
	p.info.Detail.FightValue = 10000
	if code := s.platformJudge(p, tm, 0); code != 0 {
		t.Fatalf("FightValue 10000 == 10000: got %#x, want 0", code)
	}
	tm.minFight = 0
	p.info.Detail.FightValue = 0
	if code := s.platformJudge(p, tm, 0); code != 0 {
		t.Fatalf("minFight 0: got %#x, want 0", code)
	}
}
