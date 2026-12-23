package gogs

// learn.go: learning skills (C2S learn_skill 50, batch_learn_skill 51) and
// keeping the skills for the role (RoleDetail.SkillData).
//
// gs PlayerController::CommandHandler: learn_skill {u16 skill, u8 op, u8
// flag} (6 bytes with the command) -> PlayerImpl::PlayerLearnSkill(skill, op,
// flag, false); batch_learn_skill (2 bytes) -> PlayerImpl::BatchLearnSkill.
// Both run in skillhost (skillhost/learn.cpp): libskill's SkillInterface::
// Learn checks the level, the branch and the cost and changes the skill. The
// cost is money (DecMoney -> spend_money) and backpack items (TakeOutItem ->
// player_drop_item type 1); gogs sends what the player has with the request:
//
//   op 0x16 {i64 role, u8 kind (0 learn, 1 batch), u16 skill, u8 op, u8 flag,
//            i64 money, u16 n, n x {u32 tid, u32 count}}
//   0x95 {i64 role, i64 money spent, u16 n, n x {u32 tid, u32 count taken},
//         i32 error_message first (0 none), u16 m, m x {i8 ret, u16 skill,
//         u8 level}}: the spend_money / drop_item, error_message and
//         learn_skill (41) packets go out here in gs order
//   0x96 {i64 role, u32 n, SkillInterface::Save}: the skills changed (also a
//         quest skill, TaskInterface::DeliverSkill); kept for PutRole and for
//         ADD_PLAYER again (skillhost reconnect, instance handoff)
//
// Not on this line: blood rune skills (PlayerBloodSkill: error 0x38), rune
// activation of op 1 (PlayerActivateRune), RefreshFightValue. Skills of the
// guild are learned in growthhost (league.go).

import (
	"encoding/binary"
	"log"
)

const (
	s2cLearnSkill = 41
	dropTypeLearn = 1 // PlayerImpl::TakeOutItem -> player_drop_item(..., 1, 0)
)

// handleLearnCmd: C2S learn_skill and batch_learn_skill.
func (s *Server) handleLearnCmd(p *Player, name string, data []byte) bool {
	var kind, op, flag uint8
	var skill uint16
	switch name {
	case "learn_skill":
		if len(data) != 6 {
			s.invError(p)
			return true
		}
		skill, op, flag = binary.LittleEndian.Uint16(data[2:]), data[4], data[5]
		if s.leagueSkill(skill) { // league.go
			s.growCmd(p, name, data, 0)
			return true
		}
	case "batch_learn_skill":
		if len(data) != 2 {
			s.invError(p)
			return true
		}
		kind = 1
	default:
		return false
	}
	if s.combat == nil || !s.combat.link.up() {
		s.count("learn.no_skillhost")
		return true
	}
	if _, ok := s.combat.actor(p.RoleID); !ok {
		return true
	}
	w := &skillW{}
	w.i64(p.RoleID).u8(kind).u16(skill).u8(op).u8(flag)
	b := s.bagOf(p)
	b.mu.Lock()
	w.i64(b.money)
	have := map[int32]int64{}
	var order []int32
	for loc := uint8(invNormal); loc <= invServant; loc++ {
		for _, it := range b.inv[loc].slots {
			if it != nil && it.count > 0 {
				if _, ok := have[it.tid]; !ok {
					order = append(order, it.tid)
				}
				have[it.tid] += it.count
			}
		}
	}
	b.mu.Unlock()
	w.u16(uint16(len(order)))
	for _, tid := range order {
		w.u32(uint32(tid)).u32(uint32(min(have[tid], 0xffffffff)))
	}
	s.combat.link.send(0x16, w)
	s.count("learn." + name)
	return true
}

// onLearnResult is skillhost event 0x95.
func (s *Server) onLearnResult(r *skillR) {
	role, spent := r.i64(), r.i64()
	type take struct {
		tid   int32
		count int64
	}
	var takes []take
	for i, n := 0, int(r.u16()); i < n && !r.bad; i++ {
		takes = append(takes, take{r.i32(), int64(r.u32())})
	}
	errMsg := r.i32()
	type res struct {
		ret   int8
		skill uint16
		level uint8
	}
	var list []res
	for i, n := 0, int(r.u16()); i < n && !r.bad; i++ {
		list = append(list, res{int8(r.u8()), r.u16(), r.u8()})
	}
	if r.bad {
		return
	}
	s.count("learn.results")
	p := s.world.Get(role)
	if p == nil {
		return
	}
	if spent > 0 { // PlayerImpl::DecMoneyAmount: __SpendMoney + spend_money(n, 0)
		b := s.bagOf(p)
		b.mu.Lock()
		spent = min(spent, b.money)
		b.money -= spent
		b.dirty = true
		b.mu.Unlock()
		s.invSend(p, newPkt(s2cSpendMoney).i64(spent).u8(0))
		s.count("learn.money")
	}
	for _, t := range takes {
		if miss := s.takeItem(p, t.tid, t.count, dropTypeLearn, 0); miss > 0 {
			log.Printf("gogs: role %d learning a skill took item %d: %d missing", role, t.tid, miss)
		}
		s.count("learn.items")
	}
	if errMsg != 0 {
		s.errorMessage(p, errMsg)
	}
	for _, x := range list {
		s.invSend(p, newPkt(s2cLearnSkill).u8(uint8(x.ret)).u16(x.skill).u8(x.level).u8(0))
		if x.ret == 0 {
			s.count("learn.learned")
		} else {
			s.count("learn.refused")
		}
	}
}

// onSkillSave is skillhost event 0x96.
func (s *Server) onSkillSave(r *skillR) {
	id := r.i64()
	b := r.bytes(int(r.u32()))
	if r.bad {
		return
	}
	if _, ok := s.combat.actor(id); !ok {
		return // late, after the role left
	}
	s.skillSaves.Store(id, append([]byte(nil), b...))
	s.count("learn.skill_saves")
	s.growSoon(s.world.Get(id)) // growth_role.go: the fight value of the skills
}

// skillData is the role's skills now: the last set from skillhost, else what
// the role came with.
func (s *Server) skillData(p *Player) []byte {
	if v, ok := s.skillSaves.Load(p.RoleID); ok {
		return v.([]byte)
	}
	if p.info != nil {
		return p.info.Detail.SkillData
	}
	return nil
}

// skillSave puts the skills into the PutRole value.
func (s *Server) skillSave(p *Player, v *roleData) {
	if b, ok := s.skillSaves.Load(p.RoleID); ok {
		v.Detail.SkillData = append([]byte(nil), b.([]byte)...)
	}
}

func (s *Server) skillLeave(roleID int64) { s.skillSaves.Delete(roleID) }

// branchTail is the ADD_PLAYER tail after BuffData: u8 RoleDetail.Branch.
func (s *Server) branchTail(p *Player, w *skillW) {
	var b uint8
	if d := s.detailOf(p); d.Branch != 0 {
		b = d.Branch
	}
	w.u8(b)
}
