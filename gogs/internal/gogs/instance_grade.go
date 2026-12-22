package gogs

// instance_grade.go: the grade (1-3 stars) and reward of a finished instance
// (2026-12-17).
//
// gs InstanceWorldImpl::CalculateGrade at SetFinish:
//   - not won (result 3): instance_grade (108) {u32 tid, 0, 0, 0, 0, 0} to
//     everybody inside;
//   - won: every original player still inside gets
//     InstancePlayerImpl::DoInstanceGradeAward with {tid, seconds used,
//     random register, damage of all, own damage}. Damage = what the
//     players did to monsters while the instance was open (MSG 0x90 from
//     NPCImpl::OnHurt -> OnPlayerHurt).
// DoInstanceGradeAward: grade = 1 + each of the two conditions of the
// template that holds (type 0: deaths inside < value, 1: seconds used <=
// value, 2: own damage / all damage >= value / 100; value 0 = no condition),
// at most 3. Reward of the grade: exp (ReceiveInstExp, receive_exp reason 9),
// money (deliver_money reason 10), reputation, 3 items (bound). A better
// grade than before is kept (instance_grades_data, also for the shared copy
// tid) and sent (player_instance_grades_data 109); the first grade 3 adds
// the first reward (bind cash, money, exp, reputation, items).
// instance_grade (108): {u32 tid, u8 grade, u8 first 3, i64 exp, i64 money,
// i32 seconds used, [first 3: i32 bind cash, i64 money, i64 exp, i32 repu
// id, i32 repu, 3 x {i32 item, i32 count}]} (the grade's exp and money
// without the first reward, as gs writes it). Then OnTaskFinishInstance(tid,
// grade, random register). Quest part, exp, reputation and items go to
// skillhost (quest event 14); gogs pays the money. Bind cash is not done on
// gogs (as with quests).

import (
	"encoding/binary"
	"log"
	"sort"
	"time"
)

const (
	s2cInstGrade     = 108
	s2cInstGradesAll = 109

	tevFinishInstance = 14 // tasks.h TEV_FINISH_INSTANCE

	moneyReasonInstance = 10 // change_reason 10

	instCondDeaths = 0
	instCondTime   = 1
	instCondDamage = 2
)

type instGrades struct {
	m   map[int32]int8
	mod bool
}

// parseInstGrades is PlayerImpl::LoadInstanceGrades: i32 n, n x {i32 tid, i8 grade}.
func parseInstGrades(b []byte) *instGrades {
	g := &instGrades{m: map[int32]int8{}}
	if len(b) < 4 {
		return g
	}
	n := int(int32(binary.LittleEndian.Uint32(b)))
	b = b[4:]
	for i := 0; i < n && len(b) >= 5; i++ {
		g.m[int32(binary.LittleEndian.Uint32(b))] = int8(b[4])
		b = b[5:]
	}
	return g
}

// bytes is SaveInstanceGrades (the std::map order: by tid).
func (g *instGrades) bytes() []byte {
	tids := make([]int32, 0, len(g.m))
	for t := range g.m {
		tids = append(tids, t)
	}
	sort.Slice(tids, func(i, j int) bool { return tids[i] < tids[j] })
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(tids)))
	for _, t := range tids {
		b = binary.LittleEndian.AppendUint32(b, uint32(t))
		b = append(b, byte(g.m[t]))
	}
	return b
}

// instGradesOf: the role's grades. Caller holds st.mu.
func (st *instState) gradesOf(p *Player) *instGrades {
	if g := st.grades[p.RoleID]; g != nil {
		return g
	}
	var g *instGrades
	if p.info != nil {
		g = parseInstGrades(p.info.Detail.InstanceGradesData)
	} else {
		g = &instGrades{m: map[int32]int8{}}
	}
	st.grades[p.RoleID] = g
	return g
}

// instGradeOf is PlayerImpl::GetInstanceGrade (0 = never).
func (s *Server) instGradeOf(p *Player, tid int32) int8 {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.gradesOf(p).m[tid]
}

// instSendGrades: player_instance_grades_data, all (nil) or the given tids.
func (s *Server) instSendGrades(p *Player, tids []int32) {
	st := s.instSt()
	st.mu.Lock()
	g := st.gradesOf(p)
	if tids == nil {
		for t := range g.m {
			tids = append(tids, t)
		}
		sort.Slice(tids, func(i, j int) bool { return tids[i] < tids[j] })
	}
	w := newPkt(s2cInstGradesAll).i32(int32(len(tids)))
	for _, t := range tids {
		w.u32(uint32(t)).u8(uint8(g.m[t]))
	}
	st.mu.Unlock()
	s.invSend(p, w)
}

// instPlayerHurt is OnPlayerHurt: damage a player did to a monster of the
// instance it is in, counted while open.
func (s *Server) instPlayerHurt(role int64, world int32, dmg int32) {
	if world < instKeyBase || dmg <= 0 {
		return
	}
	st := s.instSt()
	st.mu.Lock()
	if inst := st.in[role]; inst != nil && inst.key == world && inst.status == instStatusOpen {
		if _, ok := inst.damage[role]; ok {
			inst.damage[role] += int64(dmg)
		}
	}
	st.mu.Unlock()
}

type instGradeIn struct {
	p          *Player
	used       int32
	deaths     int
	total, own int64
}

// instGrade is CalculateGrade(won) for the finish of inst.
func (s *Server) instGrade(inst *instWorld) {
	st := s.instSt()
	st.mu.Lock()
	won := inst.result == instResultWin
	var total int64
	for _, d := range inst.damage {
		total += d
	}
	used := int32(time.Since(inst.opened) / time.Second)
	var ins []instGradeIn
	for role := range inst.players {
		p := s.world.Get(role)
		if p == nil {
			continue
		}
		if won && !inst.orig[role] {
			continue
		}
		ins = append(ins, instGradeIn{p: p, used: used, deaths: inst.dying[role], total: total, own: inst.damage[role]})
	}
	st.mu.Unlock()
	for _, in := range ins {
		if !won {
			s.invSend(in.p, newPkt(s2cInstGrade).u32(uint32(inst.t.id)).u8(0).u8(0).i64(0).i64(0).i32(0))
			continue
		}
		s.instGradeAward(in.p, inst.t, in)
		if inst.t.typ == instTypeMaze {
			s.mazeWon(in.p) // maze.go
		}
	}
	if won {
		s.count("instance.graded")
	}
}

// instGradeOfRun: the grade of a won run (1..3).
func instGradeOfRun(t *instTempl, in instGradeIn) int8 {
	g := int8(1)
	for _, c := range t.conds {
		switch c[0] {
		case instCondDeaths:
			if c[1] != 0 && in.deaths < int(c[1]) {
				g++
			}
		case instCondTime:
			if c[1] != 0 && in.used <= c[1] {
				g++
			}
		case instCondDamage:
			if c[1] != 0 && in.own > 0 && in.total >= in.own &&
				float32(in.own)/float32(in.total) >= float32(c[1])/100 {
				g++
			}
		}
	}
	return min(g, 3)
}

// instGradeAward is InstancePlayerImpl::DoInstanceGradeAward.
func (s *Server) instGradeAward(p *Player, t *instTempl, in instGradeIn) {
	grade := instGradeOfRun(t, in)
	a := t.awards[grade-1]
	exp, money := int64(float32(a.exp)*1), int64(a.money) // * (1 + league war map bonus 0)

	st := s.instSt()
	st.mu.Lock()
	g := st.gradesOf(p)
	prev := g.m[t.id]
	var changed []int32
	if grade > prev {
		g.m[t.id], g.mod = grade, true
		changed = append(changed, t.id)
		if t.shared > 0 {
			g.m[t.shared] = grade
			changed = append(changed, t.shared)
		}
	}
	st.mu.Unlock()
	first := grade == 3 && grade > prev
	if len(changed) > 0 {
		s.instSendGrades(p, changed)
	}

	w := newPkt(s2cInstGrade).u32(uint32(t.id)).u8(uint8(grade)).u8(uint8(b2i(first))).i64(exp).i64(money).i32(in.used)
	f := t.first
	if first {
		w.i32(f.bindCash).i64(int64(f.money)).i64(int64(f.exp)).i32(f.repuID).i32(f.repu)
		for _, it := range f.items {
			w.i32(it[0]).i32(it[1])
		}
	}
	s.invSend(p, w)

	var repu [][2]int32
	var items [][2]int32
	if first {
		if f.bindCash > 0 {
			log.Printf("gogs: role %d instance %d first grade 3 bind cash %d not done on this line", p.RoleID, t.id, f.bindCash)
			s.count("instance.bind_cash_skipped")
		}
		for _, it := range f.items {
			if it[0] > 0 && it[1] > 0 {
				items = append(items, it)
			}
		}
		money += int64(f.money)
		exp += int64(f.exp)
		if f.repuID != 0 || f.repu != 0 {
			repu = append(repu, [2]int32{f.repuID, f.repu})
		}
	}
	if money > 0 {
		s.instMoney(p, money)
	}
	if a.repuID != 0 || a.repu != 0 {
		repu = append(repu, [2]int32{a.repuID, a.repu})
	}
	for _, it := range a.items {
		if it[0] > 0 && it[1] > 0 {
			items = append(items, it)
		}
	}
	// skillhost: OnTaskFinishInstance (random register 0: no platform
	// teams on gogs), reputation, items, exp
	ev := (&skillW{}).u32(uint32(t.id)).u32(uint32(grade)).u8(0).i64(max(exp, 0)).u8(uint8(len(repu)))
	for _, r := range repu {
		ev.i32(r[0]).i32(r[1])
	}
	ev.u8(uint8(len(items)))
	for _, it := range items {
		ev.u32(uint32(it[0])).u32(uint32(it[1]))
	}
	s.taskEvent(p, tevFinishInstance, ev.b)
	log.Printf("gogs: role %d instance %d grade %d (before %d, first 3 %v): exp %d money %d, %d s, deaths %d, damage %d/%d",
		p.RoleID, t.id, grade, prev, first, exp, money, in.used, in.deaths, in.own, in.total)
}

// instMoney: __GainMoney + deliver_money reason 10.
func (s *Server) instMoney(p *Player, delta int64) {
	b := s.bagOf(p)
	b.mu.Lock()
	delta = max(0, min(delta, moneyCapacity-b.money))
	b.money += delta
	cur := b.money
	b.dirty = true
	b.mu.Unlock()
	s.invSend(p, newPkt(s2cDeliverMoney).i64(delta).i64(cur).i32(moneyReasonInstance))
}
