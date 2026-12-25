package gogs

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestLearnSkillhost: learn_skill and batch_learn_skill through skillhost
// (libskill SkillInterface::Learn with the money gogs sends), the packets in
// gs order and the skills kept for PutRole and the next ADD_PLAYER.
func TestLearnSkillhost(t *testing.T) {
	const id = int64(3301)
	var mu sync.Mutex
	var skillPkt []byte
	var got []string
	s := startSkillhostTest(t, nil, func(e skillEvent) {
		if e.op != 0x82 {
			return
		}
		r := &skillR{b: e.body}
		r.u8()
		r.i64()
		pkt := r.bytes(int(r.u32()))
		if len(pkt) > 2 && pkt[0] == s2cSkillData {
			mu.Lock()
			skillPkt = append([]byte(nil), pkt...)
			mu.Unlock()
		}
	})
	s.growth = nil // it learns new skills when there is one (TestBloodSkill)
	s.bags.out = func(p *Player, b []byte) {
		m := s.spec.Decode(gsproto.S2C, b)
		if m == nil {
			return
		}
		name := m.Name
		switch m.Name {
		case "learn_skill":
			r, _ := m.Fields.Int("ret")
			k, _ := m.Fields.Int("skill_id")
			l, _ := m.Fields.Int("base_level")
			name = fmt.Sprintf("learn_skill %d %d %d", r, k, l)
		case "error_message":
			c, _ := m.Fields.Int("message")
			name = fmt.Sprintf("error_message %d", c)
		case "self_get_ext_property":
			return
		}
		mu.Lock()
		got = append(got, name)
		mu.Unlock()
	}
	p := &Player{RoleID: id, Prof: 1, Level: 30, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 30, Branch: 1}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	s.world.add(p)
	s.world.markReady(p)
	b := s.bagOf(p)
	b.mu.Lock()
	b.money = 1000
	b.mu.Unlock()
	s.combatEnter(p)
	money := func() int64 { b.mu.Lock(); defer b.mu.Unlock(); return b.money }
	done := 0
	learn := func(what string, data []byte, want ...string) {
		t.Helper()
		mu.Lock()
		got = nil
		mu.Unlock()
		name := "learn_skill"
		if len(data) == 2 {
			name = "batch_learn_skill"
		}
		s.handleLearnCmd(p, name, data)
		done++
		waitFor(t, what, func() bool { return s.Stats()["learn.results"] >= done })
		mu.Lock()
		defer mu.Unlock()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s: packets %q, want %q", what, got, want)
		}
	}
	saved := func() map[uint16]uint8 {
		l, _ := parseSavedSkills(s.skillData(p))
		m := map[uint16]uint8{}
		for _, k := range l {
			m[k.id] = k.level
		}
		return m
	}

	// a new skill (op 1: Learn may create it): free here
	learn("learn 4 op 1", []byte{50, 0, 4, 0, 1, 0}, "learn_skill 0 4 1")
	if money() != 1000 {
		t.Fatalf("money %d after a free skill", money())
	}
	// the next level costs money: spend_money first, as DecMoney sends it in gs
	learn("learn 4 op 0", []byte{50, 0, 4, 0, 0, 0}, "spend_money", "learn_skill 0 4 2")
	cost := 1000 - money()
	if cost <= 0 {
		t.Fatalf("level 2 of skill 4 took no money")
	}
	// op 0 does not create skills: error_message and learn_skill 0x38
	learn("learn 23 op 0", []byte{50, 0, 23, 0, 0, 0}, "error_message 56", "learn_skill 56 23 0")
	// batch: one level of skill 4, then 23 (not learned) stops it; then the
	// 5 skills of the profession set with their levels
	learn("batch", []byte{51, 0}, "spend_money", "learn_skill 56 23 0", "learn_skill 0 4 3",
		"learn_skill 0 23 0", "learn_skill 0 7 0", "learn_skill 0 21 0", "learn_skill 0 819 0")
	waitFor(t, "skills saved", func() bool { return saved()[4] == 3 })
	// not enough money: refused, nothing taken
	b.mu.Lock()
	b.money = 0
	b.mu.Unlock()
	learn("learn 4 without money", []byte{50, 0, 4, 0, 0, 0}, "error_message 56", "learn_skill 56 4 0")
	// a wrong size is refused in gogs
	s.handleLearnCmd(p, "learn_skill", []byte{50, 0, 4, 0, 0})

	var v roleData
	s.skillSave(p, &v)
	if l, ok := parseSavedSkills(v.Detail.SkillData); !ok || len(l) != 1 || l[0] != (skillLevel{4, 3}) {
		t.Fatalf("PutRole SkillData %v %x", l, v.Detail.SkillData)
	}
	// the role comes again with the saved skills: skill 4 at level 3 and the innate ones
	s.combatLeave(id)
	s.skillLeave(id)
	p.info.Detail.SkillData = v.Detail.SkillData
	mu.Lock()
	skillPkt = nil
	mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	s.combatEnter(p)
	waitFor(t, "skill_data", func() bool { mu.Lock(); defer mu.Unlock(); return skillPkt != nil })
	mu.Lock()
	l, _ := parseSkillList(skillPkt[2:])
	mu.Unlock()
	m := map[uint16]uint8{}
	for _, k := range l {
		m[k.id] = k.level
	}
	if m[4] != 3 || m[53] != 1 {
		t.Fatalf("skill_data after login %v", l)
	}
	t.Logf("level 2 of skill 4 cost %d; skills %v; stats %v", cost, l, s.Stats())
}
