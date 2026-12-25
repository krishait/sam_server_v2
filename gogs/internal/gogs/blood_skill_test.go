package gogs

import (
	"encoding/binary"
	"reflect"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
)

// TestBloodSkill: the blood skills of a warrior (CHARACTER_PROF_CONFIG
// blood_skill: 919 and its runes 937, 980) and the perfusion, with growthhost
// and skillhost.
func TestBloodSkill(t *testing.T) {
	var hits sync.Map // monster -> his first hit on it
	s, k := growSkillServer(t, func(s *Server, k *growPkts, e skillEvent) {
		if e.op == 0x83 {
			r := &skillR{b: e.body}
			id, hp, full, by := r.i64(), r.i32(), r.i32(), r.i64()
			if by == 1009 && hp < full && !r.bad {
				hits.LoadOrStore(id, full-hp)
			}
		}
	})
	p := growPlayer(s, 1009, 100)
	s.world.markReady(p)
	s.growEnter(p)
	s.combatEnter(p)
	k.sameProps(t, s, p, "enter")
	b := s.bagOf(p)
	b.mu.Lock()
	b.money = 1 << 40
	b.mu.Unlock()
	g := &growBench{t, s, p, &k.log, &k.mu}

	level := func(skill uint16) uint8 {
		l, _ := parseSavedSkills(s.skillData(p))
		for _, x := range l {
			if x.id == skill {
				return x.level
			}
		}
		return 0
	}
	spare := func() (l [][2]int64) {
		m := s.spec.Decode(gsproto.S2C, k.get("spare_blood_skills"))
		v, _ := m.Fields.Get("data")
		for _, x := range v.([]any) {
			id, _ := x.(gsproto.Obj).Int("id")
			lv, _ := x.(gsproto.Obj).Int("level")
			l = append(l, [2]int64{id, lv})
		}
		return
	}
	learn := func(skill uint16, op uint8, want int64) {
		t.Helper()
		n := k.count("learn_skill")
		s.handleLearnCmd(p, "learn_skill", append(binary.LittleEndian.AppendUint16([]byte{50, 0}, skill), op, 0))
		waitFor(t, "an answer", func() bool { return k.count("learn_skill") > n })
		if ret, _ := s.spec.Decode(gsproto.S2C, k.get("learn_skill")).Fields.Int("ret"); ret != want {
			t.Fatalf("skill %d op %d: result %d", skill, op, ret)
		}
		time.Sleep(200 * time.Millisecond) // the saved skills come after the answer
	}
	learn(919, 1, 56) // it takes the item 2103, more levels 2102
	g.give(2102, 5000)
	g.give(2103, 50)
	learn(919, 1, 0)
	learn(919, 0, 0)
	learn(937, 1, 0)
	learn(937, 0, 0)
	if level(919) != 2 || level(937) != 2 || !reflect.DeepEqual(spare(), [][2]int64{{980, 0}}) {
		t.Fatalf("the first rune: 919 %d, 937 %d, put aside %v", level(919), level(937), spare())
	}
	k.sameProps(t, s, p, "the first rune")
	learn(980, 1, 0) // it takes the place of the first
	if level(937) != 0 || level(980) != 1 || !reflect.DeepEqual(spare(), [][2]int64{{937, 2}}) {
		t.Fatalf("the second rune: 937 %d, 980 %d, put aside %v", level(937), level(980), spare())
	}
	n := k.count("error_message") // he has it: only the message
	s.handleLearnCmd(p, "learn_skill", []byte{50, 0, 0xa9, 3, 1, 0})
	if k.count("error_message") != n+1 {
		t.Fatal("a rune put aside was learned again")
	}
	learn(937, 0, 56)
	learn(980, 0, 0)
	k.sameProps(t, s, p, "the second rune")
	g.cmd("switch_blood_skill", int32(980), int32(937))
	time.Sleep(200 * time.Millisecond)
	if level(937) != 2 || level(980) != 0 || !reflect.DeepEqual(spare(), [][2]int64{{980, 2}}) {
		t.Fatalf("changed: 937 %d, 980 %d, put aside %v", level(937), level(980), spare())
	}
	k.sameProps(t, s, p, "the first again")

	// a rune of an active skill is on as soon as he has learned it
	g.give(2041, 1)
	learn(157, 1, 0)
	if r := parseActiveRunes(s.detailOf(p).BranchSketchData); r[0] != 157 || k.count("activate_rune_skill_re") != 1 {
		t.Fatalf("runes in use %v, %d packets", r, k.count("activate_rune_skill_re"))
	}

	// the perfusion
	hit := func() int32 {
		t.Helper()
		n := s.npcs
		n.mu.Lock()
		w := n.world(2)
		var mon *NPC
		for _, o := range w.npcs {
			if _, old := hits.Load(o.ID); !old && o.cb.raw != nil && !o.cb.dead && n.hittable(o) && (mon == nil || o.MaxHP > mon.MaxHP || o.MaxHP == mon.MaxHP && o.ID < mon.ID) {
				mon = o
			}
		}
		mon.mv.on = false
		x, y, z, id := mon.X, mon.Y, mon.Z, mon.ID
		n.mu.Unlock()
		s.world.mu.Lock()
		p.X, p.Y, p.Z = x+1, y, z
		s.world.mu.Unlock()
		s.refreshNPCs(p)
		s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(23)}, {K: "target_id", V: id},
			{K: "pos_x", V: x}, {K: "pos_y", V: y}, {K: "pos_z", V: z}, {K: "param", V: int8(0)}})
		waitFor(t, "a hit", func() bool { _, ok := hits.Load(id); return ok })
		d, _ := hits.Load(id)
		return d.(int32)
	}
	before := hit()
	c := g.each("BLOOD_PERFUSION_CONFIG")[0]
	for o := 32; o < 136; o += 52 { // the items of a warrior
		g.give(i32of(c, o), i32of(c, o+48)*20)
	}
	g.cmd("blood_perfusion_op", int32(2), int32(0)) // fuse, then perfuse
	set := func(off int, v uint32) []byte {
		d := append([]byte(nil), s.detailOf(p).BloodPerfusionData...)
		binary.LittleEndian.PutUint32(d[off:], v)
		s.grown.mu.Lock()
		s.grown.m[p.RoleID].detail.BloodPerfusionData = d
		s.grown.mu.Unlock()
		return d
	}
	const plus = 7000 // the area skills have it from before; the next one is for the skill whose turn it is
	d := set(8, plus)
	g.cmd("blood_perfusion_op", int32(3), int32(0))
	if now := s.detailOf(p).BloodPerfusionData; bloodPlusSame(d, now) {
		t.Fatalf("no perfusion: %x", bloodPlus(now))
	}
	time.Sleep(200 * time.Millisecond)
	if after := hit(); after < before+plus/2 {
		t.Fatalf("the first hit %d, with the perfusion %d", before, after)
	} else {
		t.Logf("the first hit %d, with the perfusion %d", before, after)
	}
	now := time.Now().Unix()
	set(44, uint32(now-30000)) // the turn of the next skill came 20 minutes ago
	g.cmd("blood_perfusion_op", int32(0), int32(-1))
	if last, _ := s.spec.Decode(gsproto.S2C, k.get("blood_perfusion_info")).Fields.Int("last_refresh_skill_time"); last < now-1300 || last > now-1100 {
		t.Fatalf("the skill changed %d s ago", now-last)
	}
}

func (k *growPkts) count(name string) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.n[name]
}
