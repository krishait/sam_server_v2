package gogs

import (
	"log"
	"slices"
	"sort"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// platform.go: the group search (team platform, type 0) and the way to the
// cross server.
//
// The client registers at ctrl, ctrl asks the line of every member and queues
// them when all of them may go:
//
//   - GPlatformRegisterJudge {role, reg id, type, tid, random}
//     (InstanceTemplateManager::PlatformRegisterJudge): CheckPersonal with the
//     visits of the day, the item and the vitality (instCheck), in an instance
//     0x188, closed now 0x186 -> _Re {code, role, reg id, type, tid}
//   - GPlatformRandRegisterJudge {role, reg id, type}: every team dungeon of
//     difficulty 1 and 2 the player may enter now -> _Re with the tids
//   - PlatformCancelByGS {role, reason, tids}: the vitality or the visits left
//     are not enough any more for what the player waits for (PlayerVital::Dec,
//     PlayerWipeoutInstance)
//
// When everybody agreed ctrl makes the instance with the rpc InstanceCreate
// (From 1, platform type 0) on a line that registered the dungeon
// (InstanceServerRegister) and moves the platform team in: PlayerChangeLine
// reason 5 and login type 5 on the own server, ChangeCS and login type 6 on the
// cross server.
//
// PlayerChangeCS {role, flag 1 there / 2 back, type, sid} (player_change_cs):
// the player leaves the world, the role is saved and the answer {0, role, flag,
// type, sid} lets ctrl carry the role data over to the other server: 0xb4 not
// here, 0xb5 not now (on the way, in an instance of the own server). The way
// needs save_roles on both sides, or the role would travel without what changed
// since its last save.
//
// Battlefields (type 2), the arena (type 1), the chaos war (type 3), the blood
// arena (type 4) and the transformation battle (type 5) are judged the same way;
// battle.go, arena.go, chaos.go, blood.go and birth.go make them.
//
// A registration for what this line does not have is refused with 0x186 (closed
// now), or ctrl would wait for the answer and the client would see nothing.

const (
	platformTeam = 0

	loginPlatformHome  = 5 // PlayerLogin type of a platform team's instance
	loginPlatformCross = 6

	errChangeCSNoRole = 0xb4
	errChangeCSState  = 0xb5
)

func instPlatformLogin(loginType uint8) bool {
	return loginType == loginPlatformHome || loginType == loginPlatformCross
}

// teamDungeon reports a template ctrl may ask for.
func (t *instTempl) teamDungeon() bool { return t != nil && t.typ == 1 && t.mapTid > 0 }

// teamDungeons is every template of a team dungeon by its id.
func (s *Server) teamDungeons() []*instTempl { return s.instTempls((*instTempl).teamDungeon) }

// instTempls is every instance template that is wanted, by its id.
func (s *Server) instTempls(want func(*instTempl) bool) []*instTempl {
	e := s.elements()
	if e == nil {
		return nil
	}
	ids := e.IDs(e.Schema.DataType("DYNAMIC_INSTANCE_CONFIG"))
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var out []*instTempl
	for _, id := range ids {
		if t := s.instTemplOf(int32(id)); t != nil && want(t) {
			out = append(out, t)
		}
	}
	return out
}

// platformHosts is what this line makes for matched teams.
func (s *Server) platformHosts() []uproto.InstanceOpenInfo {
	if s.npcs == nil {
		return nil
	}
	var out []uproto.InstanceOpenInfo
	for _, t := range s.teamDungeons() {
		out = append(out, uproto.InstanceOpenInfo{TID: t.id, WorldTID: t.mapTid, InstanceType: t.typ, Mode: t.mode, ResumeOnRelogin: uint8(b2i(t.resume))})
	}
	for _, t := range slices.Concat(s.battleTempls(), s.arenaTempls(), s.chaosTempls(), s.birthTempls()) { // battle.go, arena.go, chaos.go, birth.go: no way back after a new login
		out = append(out, uproto.InstanceOpenInfo{TID: t.id, WorldTID: t.mapTid, InstanceType: t.typ, Mode: t.mode})
	}
	for _, t := range s.bloodTempls() { // blood.go
		out = append(out, uproto.InstanceOpenInfo{TID: t.id, WorldTID: t.mapTid, InstanceType: t.typ, Mode: t.mode, ResumeOnRelogin: uint8(b2i(t.resume))})
	}
	return out
}

// platformHas: this line knows what tid of the platform is.
func (s *Server) platformHas(platform, tid int32) bool {
	t := s.instTemplOf(tid)
	return platform == platformTeam || platform == platformBattle && s.battleCfgOf(t) != nil || platform == platformArena && t.isArena() ||
		platform == platformChaos && s.chaosCfgOf(t) != nil || platform == platformBirth && s.birthCfgOf(t) != nil ||
		platform == platformBlood && s.growth != nil && s.bloodCfgOf(t) != nil
}

// platformJudge is InstanceTemplateManager::PlatformRegisterJudge.
func (s *Server) platformJudge(p *Player, t *instTempl, batch int8) int32 {
	if t == nil {
		return errInstNoTemplate
	}
	if code := s.instCheckBatch(p, t, false, batch); code != 0 {
		return code
	}
	if t.minFight > 0 && p.info != nil && int32(s.detailOf(p).FightValue) < t.minFight {
		return errInstFightValue
	}
	if s.instOfKey(s.world.snap(p).WorldTid) != nil {
		return errInstInside
	}
	if !t.isOpen(instNow()) {
		return errInstClosedTime
	}
	return 0
}

func (s *Server) onPlatformJudge(m *uproto.GPlatformRegisterJudge) {
	re := &uproto.GPlatformRegisterJudgeRe{Retcode: -1, Roleid: m.Roleid, RegID: m.RegID, PlatformType: m.PlatformType, TID: m.TID}
	if p := s.world.Get(m.Roleid); p != nil {
		if re.Retcode = s.platformJudge(p, s.instTemplOf(m.TID), m.RandomRegister); re.Retcode == 0 {
			s.platformWait(p, m.TID)
		}
	}
	log.Printf("gogs: role %d registers for platform %d (tid %d): %#x", m.Roleid, m.PlatformType, m.TID, re.Retcode)
	_ = s.ctrl.send(uproto.TypeGPlatformRegisterJudgeRe, re)
}

func (s *Server) onPlatformRandJudge(m *uproto.GPlatformRandRegisterJudge) {
	re := &uproto.GPlatformRandRegisterJudgeRe{Retcode: -1, Roleid: m.Roleid, RegID: m.RegID, PlatformType: m.PlatformType}
	if p := s.world.Get(m.Roleid); p != nil {
		re.Retcode = 0
		if s.instOfKey(s.world.snap(p).WorldTid) != nil {
			re.Retcode = errInstInside
		} else {
			for _, t := range s.teamDungeons() {
				if (t.difficulty == 1 || t.difficulty == 2) && s.platformJudge(p, t, 0) == 0 {
					re.TIDs = append(re.TIDs, t.id)
				}
			}
			s.platformWait(p, re.TIDs...)
		}
	}
	log.Printf("gogs: role %d registers for a random team dungeon: %#x %v", m.Roleid, re.Retcode, re.TIDs)
	_ = s.ctrl.send(uproto.TypeGPlatformRandRegisterJudgeRe, re)
}

// platformWait notes what a player registered for, until the next login. ctrl
// does not tell when it is over; asking it to cancel what is gone does no harm.
func (s *Server) platformWait(p *Player, tids ...int32) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.waits[p.RoleID] == nil {
		st.waits[p.RoleID] = map[int32]bool{}
	}
	for _, tid := range tids {
		st.waits[p.RoleID][tid] = true
	}
}

func (s *Server) platformForget(roleID int64) {
	st := s.instSt()
	st.mu.Lock()
	delete(st.waits, roleID)
	st.mu.Unlock()
}

// platformRecheck takes a player out of the queues of the dungeons he has no
// vitality or no visits left for.
func (s *Server) platformRecheck(p *Player) {
	st := s.instSt()
	st.mu.Lock()
	var tids []int32
	for tid := range st.waits[p.RoleID] {
		tids = append(tids, tid)
	}
	st.mu.Unlock()
	sort.Slice(tids, func(i, j int) bool { return tids[i] < tids[j] })
	out := map[int32][]int32{}
	for _, tid := range tids {
		t := s.instTemplOf(tid)
		if t == nil {
			continue
		}
		if code := s.instCheck(p, t, false); code == errInstTimes || code == errInstVital {
			out[code] = append(out[code], tid)
		}
	}
	for code, l := range out {
		st.mu.Lock()
		for _, tid := range l {
			delete(st.waits[p.RoleID], tid)
		}
		st.mu.Unlock()
		if s.ctrl != nil {
			_ = s.ctrl.send(uproto.TypePlatformCancelByGS, &uproto.PlatformCancelByGS{Roleid: p.RoleID, Reason: code, TIDs: l})
		}
		s.count("platform.cancel")
	}
}

// platformCreate makes the instance of a matched team; 0 = not possible.
func (s *Server) platformCreate(m *uproto.InstanceCreateReq) uint32 {
	t := s.instTemplOf(m.TID)
	if s.npcs == nil || !t.teamDungeon() || len(m.RoleList) == 0 {
		log.Printf("gogs: matched team %d: no team dungeon %d here", m.TeamID, m.TID)
		return 0
	}
	levels := make([]int32, 0, len(m.RoleList))
	for _, r := range m.RoleList {
		levels = append(levels, int32(r.Level))
	}
	inst := s.instMake(t, m.TeamID, len(m.RoleList), s.instMobLevel(t, levels), 0, nil, func(inst *instWorld) {
		for _, r := range m.RoleList {
			inst.orig[r.Roleid] = true
			if p := s.world.Get(r.Roleid); p != nil {
				v := s.world.snap(p)
				inst.pending[r.Roleid] = place{v.WorldTid, v.X, v.Y, v.Z, v.Dir}
			}
		}
	})
	if inst == nil {
		return 0
	}
	log.Printf("gogs: matched team %d: instance %d (tid %d, map %d, key %d) for %d players", m.TeamID, inst.id, t.id, t.mapTid, inst.key, len(m.RoleList))
	s.instTeamInfo(inst, teamInstOpen)
	return inst.id
}

// rpcCreateInstance makes a personal or team dungeon requested via the
// InstanceCreate RPC (From == 0, e.g. from C++ ctrl after InstanceCreateRequest).
func (s *Server) rpcCreateInstance(m *uproto.InstanceCreateReq) uint32 {
	t := s.instTemplOf(m.TID)
	if s.npcs == nil || t == nil || t.mapTid <= 0 || t.typ == instTypeMaze {
		log.Printf("gogs: rpc instance create: no template %d here", m.TID)
		return 0
	}
	roles := m.RoleList
	if len(roles) == 0 && m.CreatorID > 0 {
		lvl := uint8(1)
		if p := s.world.Get(m.CreatorID); p != nil {
			lvl = p.Level
		}
		roles = []uproto.InstanceRoleInfo{{Roleid: m.CreatorID, Level: lvl}}
	}
	if len(roles) == 0 {
		return 0
	}
	levels := make([]int32, 0, len(roles))
	for _, r := range roles {
		levels = append(levels, int32(r.Level))
	}
	inst := s.instMake(t, m.TeamID, len(roles), s.instMobLevel(t, levels), 0, nil, func(inst *instWorld) {
		for _, r := range roles {
			inst.orig[r.Roleid] = true
			if p := s.world.Get(r.Roleid); p != nil {
				v := s.world.snap(p)
				inst.pending[r.Roleid] = place{v.WorldTid, v.X, v.Y, v.Z, v.Dir}
			}
		}
	})
	if inst == nil {
		return 0
	}
	log.Printf("gogs: rpc instance %d (tid %d, map %d, key %d, team %d, roles %d)",
		inst.id, t.id, t.mapTid, inst.key, m.TeamID, len(roles))
	s.instTeamInfo(inst, teamInstOpen)
	return inst.id
}

// handleChangeCS is player_change_cs.
func (s *Server) handleChangeCS(m *uproto.PlayerChangeCS) {
	re := &uproto.PlayerChangeCSRe{Roleid: m.Roleid, Flag: m.Flag, PlatformType: m.PlatformType, UclientSid: m.UclientSid}
	p := s.world.Get(m.Roleid)
	switch {
	case p == nil:
		re.Retcode = errChangeCSNoRole
	case p.UclientSid != m.UclientSid:
		re.Retcode = errChangeCSState
	case m.Flag == 1 && s.instOfKey(s.world.snap(p).WorldTid) != nil:
		re.Retcode = errChangeCSState
	case !s.cfg.SaveRoles && m.Flag == 1:
		log.Printf("gogs: role %d cannot go to the cross server: save_roles is off", m.Roleid)
		re.Retcode = errChangeCSState
	default:
		if !s.cfg.SaveRoles {
			log.Printf("gogs: role %d goes back without what it got here: save_roles is off", m.Roleid)
		}
		s.leave(m.Roleid)
	}
	log.Printf("gogs: role %d changes server (flag %d, platform %d): %#x", m.Roleid, m.Flag, m.PlatformType, re.Retcode)
	_ = s.ctrl.send(uproto.TypePlayerChangeCSRe, re)
}

// onPlatformCtrl decodes the messages of ctrl about the group search.
func (s *Server) onPlatformCtrl(typeID uint32, payload []byte) bool {
	switch typeID {
	case uproto.TypeGPlatformRegisterJudge:
		var m uproto.GPlatformRegisterJudge
		if m.Decode(gnet.NewReader(payload)) != nil {
			return true
		}
		s.count("ctrl.GPlatformRegisterJudge")
		if !s.platformHas(m.PlatformType, m.TID) {
			log.Printf("gogs: role %d registers for platform %d (tid %d): not made yet, refused", m.Roleid, m.PlatformType, m.TID)
			_ = s.ctrl.send(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{Retcode: errInstClosedTime,
				Roleid: m.Roleid, RegID: m.RegID, PlatformType: m.PlatformType, TID: m.TID})
			return true
		}
		go s.onPlatformJudge(&m)
	case uproto.TypeGPlatformRandRegisterJudge:
		var m uproto.GPlatformRandRegisterJudge
		if m.Decode(gnet.NewReader(payload)) != nil {
			return true
		}
		s.count("ctrl.GPlatformRandRegisterJudge")
		if m.PlatformType != platformTeam {
			_ = s.ctrl.send(uproto.TypeGPlatformRandRegisterJudgeRe, &uproto.GPlatformRandRegisterJudgeRe{Retcode: errInstClosedTime,
				Roleid: m.Roleid, RegID: m.RegID, PlatformType: m.PlatformType})
			return true
		}
		go s.onPlatformRandJudge(&m)
	default:
		return false
	}
	return true
}
