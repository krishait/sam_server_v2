package ctrl

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// platform_arena.go (2026-12-08): the 3v3 team arena (platform type 1,
// ArenaManager) on a source cluster, ported from the original ctrl. The match
// runs on the central server (C++ cross ctrl); like the battlefield
// (platform_battle.go) the source only checks, judges and sends one
// PlatformRegister. Earlier Go builds sent the arena as team platform
// PlatformMoveToCross, which the central server does not take for it.
//
// ArenaManager::PlayerRegister (source branch), in this order:
//   leader offline -> nothing; CheckOpenTime false -> 0x186; a register
//   request of the role pending -> 0x73; SyncRoleData world type != 1 (in an
//   instance) -> 0x7c; msg team != role team -> 0x75; role registered cross
//   -> 0x76; day wins > 4 or day losses > 2 -> 0x81; arena status not 1/2 ->
//   0x83; central not connected -> 0x98; pool = ChooseInstance(score).
//   With a team: team missing / role not leader -> 0x74; team type != 0 ->
//   0x71; team registered cross -> 0x76; a member offline -> 0x79, day limit
//   -> 0x82 (both to the whole team, errrole = member); member status -> 0x84
//   (leader). Pool from the average score with the highest member level.
//   Then GPlatformRegisterJudge{member, regid, type, arena tid, random} to
//   every member's line.
// ArenaManager::OnRegisterGSJudgeRe: a refused member ends the request with
//   PlatformRegister_Re{retcode, errrole} (team or leader); when all members
//   passed: member list {name, roleid, accountid, level, prof, gender, score,
//   gate sid, usid, cluster}, TestTeamJoin (size <= 3, else 0x7b), central not
//   connected -> 0x98, else PlatformRegister{leader, 1, arena tid, pool, team,
//   cluster, random, usid, members} to the central server.
// The central PlatformRegister_Re / Cancel_Re, cancel and logout go through
// the platform_battle.go code (same TeamPlatform behaviour); a team that the
// central server accepted is "team registered cross" until cancel/dequeue,
// and its disband / leader change is sent on (PlatformTeamDisband /
// PlatformTeamChangeLeader, flag 1).
//
// Template (ArenaManager::LoadTemplate): ARENA_CONFIG (first record): two
// open_time {start, end} WEEKDAY_TIME at +8 (byte 0 sec, 1 min, 2 hour), only
// the time of day counts. Arena tid = first DYNAMIC_INSTANCE_CONFIG with type
// 6. Pools: per step type 0..6, score from 97 while <= 384 by
// GetStepSize {1,2,6,18,36,72,288}, numbered from 1; a source only uses step
// type 0, so pool = score-96 within 1..288.

const (
	errArenaNotOpen        = 0x186
	errArenaRegistering    = 0x73
	errArenaInInstance     = 0x7c
	errArenaTeamMismatch   = 0x75
	errArenaRegistered     = 0x76
	errArenaDayLimit       = 0x81
	errArenaStatus         = 0x83
	errArenaNoTeam         = 0x74
	errArenaTeamType       = 0x71
	errArenaMemberOffline  = 0x79
	errArenaMemberDayLimit = 0x82
	errArenaMemberStatus   = 0x84
	errArenaTeamSize       = 0x7b

	arenaTeamMax       = 3 // ArenaInstance::Initialize(tid, 3, pool)
	arenaPoolMinScore  = 97
	arenaPoolMaxScore  = 384
	arenaWorldNormal   = 1
	arenaInstanceType  = 6
	arenaLevelScoreCap = 99
)

type arenaTemplate struct {
	tid  int32
	open [][2]int32 // seconds of the day, [start, end)
}

// arenaTemplateFrom is ArenaManager::LoadTemplate (open time + instance tid).
func arenaTemplateFrom(el *gamedata.Elements) (arenaTemplate, error) {
	var t arenaTemplate
	dt := el.Schema.DataType("ARENA_CONFIG")
	var rec *gamedata.Record
	if dt > 0 {
		_ = el.Each(dt, func(r *gamedata.Record) bool { rec = r; return false })
	}
	if rec == nil || len(rec.Raw) < 24 {
		return t, fmt.Errorf("arena template not found")
	}
	for i := 0; i < 2; i++ {
		s := weekdayTimeSec(binary.LittleEndian.Uint32(rec.Raw[8+i*8:]))
		e := weekdayTimeSec(binary.LittleEndian.Uint32(rec.Raw[12+i*8:]))
		if s >= e {
			return t, fmt.Errorf("arena template open_time(%d,%d) error", s, e)
		}
		if s != 0 || e != 0 {
			t.open = append(t.open, [2]int32{s, e})
		}
	}
	idt := el.Schema.DataType("DYNAMIC_INSTANCE_CONFIG")
	if idt > 0 {
		_ = el.Each(idt, func(r *gamedata.Record) bool {
			if len(r.Raw) >= 12 && binary.LittleEndian.Uint32(r.Raw[8:]) == arenaInstanceType {
				t.tid = int32(r.ID)
				return false
			}
			return true
		})
	}
	if t.tid == 0 {
		return t, fmt.Errorf("no arena instance template")
	}
	return t, nil
}

// weekdayTimeSec: WEEKDAY_TIME::FromInt byte 0 sec, 1 min, 2 hour.
func weekdayTimeSec(v uint32) int32 {
	return int32((v>>16)&0xff)*3600 + int32((v>>8)&0xff)*60 + int32(v&0xff)
}

// arenaOpen is ArenaManager::CheckOpenTime (local time of day).
func (t arenaTemplate) arenaOpen(now time.Time) bool {
	sec := int32(now.Hour()*3600 + now.Minute()*60 + now.Second())
	for _, r := range t.open {
		if r[0] <= sec && sec < r[1] {
			return true
		}
	}
	return false
}

// arenaScore is RoleInfo::GetArenaScore(level): week wins / losses around a
// level base of (level/10)*36.
func arenaScore(st arenaRoleStats, level int) float32 {
	if level > arenaLevelScoreCap {
		level = arenaLevelScoreCap
	}
	base := float32((level / 10) * 36)
	win := st.WeekWin
	lose := st.WeekTotal - st.WeekWin
	if win == 0 && lose == 0 {
		return base
	}
	total2 := st.WeekTotal * st.WeekTotal
	if win >= lose {
		return float32((win-lose)*win*win)/float32(total2) + base
	}
	return float32((win-lose)*lose*lose)/float32(total2) + base
}

// arenaPool is ArenaManager::ChooseInstance(0, score) on the step-1 pools.
func arenaPool(score int32) int32 {
	if score <= arenaPoolMinScore {
		return 1
	}
	if score >= arenaPoolMaxScore {
		return arenaPoolMaxScore - arenaPoolMinScore + 1
	}
	return score - arenaPoolMinScore + 1
}

type arenaRequest struct {
	regID    int32
	leader   int64
	teamID   int64
	tid      int32
	pool     int32
	random   int8
	maxLevel int
	members  []int64
	judged   []bool
}

type arenaState struct {
	mu        sync.Mutex
	reqs      map[int32]*arenaRequest
	byRole    map[int64]int32
	teams     map[int64]bool  // team registered cross
	worldType map[int64]int32 // SyncRoleData world type
	templOnce sync.Once
	templ     arenaTemplate
	templErr  error
	now       func() time.Time
}

func (a *arenaState) init() {
	if a.reqs == nil {
		a.reqs = make(map[int32]*arenaRequest)
		a.byRole = make(map[int64]int32)
		a.teams = make(map[int64]bool)
		a.worldType = make(map[int64]int32)
	}
}

func (m *PlatformManager) arenaTemplate() (arenaTemplate, error) {
	a := &m.arena
	a.templOnce.Do(func() {
		el, err := m.srv.elements()
		if err != nil {
			a.templErr = err
			return
		}
		a.templ, a.templErr = arenaTemplateFrom(el)
		if a.templErr == nil {
			log.Printf("ctrl[arena] template tid=%d open=%v", a.templ.tid, a.templ.open)
		} else {
			log.Printf("ctrl[arena] template: %v", a.templErr)
		}
	})
	return a.templ, a.templErr
}

// arenaOnSyncRoleData keeps SyncRoleData.WorldType (RoleInfo +0x178).
func (m *PlatformManager) arenaOnSyncRoleData(roleID int64, worldType int32) {
	m.arena.mu.Lock()
	m.arena.init()
	m.arena.worldType[roleID] = worldType
	m.arena.mu.Unlock()
}

func (m *PlatformManager) arenaStats(roleID int64) arenaRoleStats {
	if m.srv.arena == nil {
		return arenaRoleStats{}
	}
	m.srv.arena.mu.RLock()
	defer m.srv.arena.mu.RUnlock()
	return m.srv.arena.roles[roleID]
}

func arenaDayLimit(st arenaRoleStats) bool {
	return st.DayWin > 4 || st.DayTotal-st.DayWin > 2
}

func arenaStatusOK(st arenaRoleStats) bool { return st.Status == 1 || st.Status == 2 }

// arenaReply sends PlatformRegister_Re to one role.
func (m *PlatformManager) arenaReply(roleID int64, re uproto.PlatformRegisterRe) {
	o, ok := m.srv.roles.GetOnline(roleID)
	if !ok {
		return
	}
	re.UclientSid = o.UclientSid
	_ = m.srv.gates.SendProtoToGate(o.GateSID, uproto.TypePlatformRegisterRe, &re)
}

// arenaTeamReply is TeamPlatform::TeamBroadcastRegisterRe.
func (m *PlatformManager) arenaTeamReply(teamID, leader int64, re uproto.PlatformRegisterRe) {
	ids := []int64{leader}
	if teamID > 0 && m.srv.teams != nil {
		if mem := m.srv.teams.MemberIDs(teamID); len(mem) > 0 {
			ids = mem
		}
	}
	for _, id := range ids {
		m.arenaReply(id, re)
	}
}

// arenaHandleRegister is the source branch of ArenaManager::PlayerRegister.
func (m *PlatformManager) arenaHandleRegister(p *PeerConn, msg *uproto.PlatformRegister) bool {
	if msg.PlatformType != PlatformTypeArena || m.srv.cfg.CentralCS {
		return false
	}
	online, ok := m.srv.roles.GetOnline(msg.Roleid)
	if !ok {
		return true
	}
	cluster := m.srv.cfg.ClusterID
	re := uproto.PlatformRegisterRe{
		Roleid: msg.Roleid, PlatformType: msg.PlatformType, TID: msg.TID, PoolID: msg.PoolID,
		TeamID: msg.TeamID, ErrRole: msg.Roleid, ClusterID: cluster, RandomRegister: msg.RandomRegister,
	}
	fail := func(ret int32, why string) bool {
		log.Printf("ctrl[arena] register role=%d team=%d refused ret=%#x: %s", msg.Roleid, msg.TeamID, ret, why)
		r := re
		r.Retcode = ret
		r.UclientSid = online.UclientSid
		_ = p.SendProto(uproto.TypePlatformRegisterRe, &r)
		return true
	}

	templ, err := m.arenaTemplate()
	if err != nil {
		return fail(errArenaNotOpen, err.Error())
	}
	now := time.Now()
	if m.arena.now != nil {
		now = m.arena.now()
	}
	if !m.srv.cfg.ArenaAlwaysOpen && !templ.arenaOpen(now) {
		return fail(errArenaNotOpen, "not open")
	}
	m.arena.mu.Lock()
	m.arena.init()
	_, pending := m.arena.byRole[msg.Roleid]
	wt, hasWT := m.arena.worldType[msg.Roleid]
	m.arena.mu.Unlock()
	if pending {
		return fail(errArenaRegistering, "request pending")
	}
	if hasWT && wt != arenaWorldNormal {
		return fail(errArenaInInstance, fmt.Sprintf("world type %d", wt))
	}
	var roleTeam int64
	if m.srv.teams != nil {
		roleTeam = m.srv.teams.TeamIDOf(msg.Roleid)
	}
	if roleTeam != msg.TeamID {
		return fail(errArenaTeamMismatch, fmt.Sprintf("real team %d", roleTeam))
	}
	if m.battle.has(msg.Roleid, PlatformTypeArena, 0) {
		return fail(errArenaRegistered, "registered cross")
	}
	st := m.arenaStats(msg.Roleid)
	if arenaDayLimit(st) {
		return fail(errArenaDayLimit, fmt.Sprintf("win %d total %d", st.DayWin, st.DayTotal))
	}
	if !arenaStatusOK(st) {
		return fail(errArenaStatus, fmt.Sprintf("status %d", st.Status))
	}
	if !m.srv.CanCross() {
		return fail(errPlatformCannotCross, "central not connected")
	}
	pool := arenaPool(int32(arenaScore(st, 0+int(online.Level))))
	members := []int64{msg.Roleid}
	maxLevel := int(online.Level)

	if msg.TeamID > 0 {
		tm := m.srv.teams
		if tm == nil || len(tm.MemberIDs(msg.TeamID)) == 0 {
			return fail(errArenaNoTeam, "team not found")
		}
		if !tm.IsLeader(msg.TeamID, msg.Roleid) {
			return fail(errArenaNoTeam, "not leader")
		}
		if tm.IsPlatformTeam(msg.TeamID) {
			return fail(errArenaTeamType, "platform team")
		}
		m.arena.mu.Lock()
		teamCross := m.arena.teams[msg.TeamID]
		m.arena.mu.Unlock()
		if teamCross {
			return fail(errArenaRegistered, "team registered cross")
		}
		members = tm.MemberIDs(msg.TeamID)
		maxLevel = 0
		for _, id := range members {
			mo, ok := m.srv.roles.GetOnline(id)
			if !ok || mo.LineID <= 0 {
				r := re
				r.Retcode, r.ErrRole = errArenaMemberOffline, id
				log.Printf("ctrl[arena] register role=%d team=%d: member %d offline", msg.Roleid, msg.TeamID, id)
				m.arenaTeamReply(msg.TeamID, msg.Roleid, r)
				return true
			}
			mst := m.arenaStats(id)
			if arenaDayLimit(mst) {
				r := re
				r.Retcode, r.ErrRole = errArenaMemberDayLimit, id
				log.Printf("ctrl[arena] register role=%d team=%d: member %d day limit", msg.Roleid, msg.TeamID, id)
				m.arenaTeamReply(msg.TeamID, msg.Roleid, r)
				return true
			}
			if !arenaStatusOK(mst) {
				r := re
				r.Retcode, r.ErrRole = errArenaMemberStatus, id
				r.UclientSid = online.UclientSid
				log.Printf("ctrl[arena] register role=%d team=%d: member %d status %d", msg.Roleid, msg.TeamID, id, mst.Status)
				_ = p.SendProto(uproto.TypePlatformRegisterRe, &r)
				return true
			}
			if int(mo.Level) > maxLevel {
				maxLevel = int(mo.Level)
			}
		}
		var sum float32
		for _, id := range members {
			sum += arenaScore(m.arenaStats(id), maxLevel)
		}
		pool = arenaPool(int32(sum / float32(len(members))))
	}

	req := &arenaRequest{
		regID: m.nextRegID.Add(1), leader: msg.Roleid, teamID: msg.TeamID, tid: templ.tid, pool: pool,
		random: msg.RandomRegister, maxLevel: maxLevel, members: members, judged: make([]bool, len(members)),
	}
	m.arena.mu.Lock()
	m.arena.reqs[req.regID] = req
	m.arena.byRole[msg.Roleid] = req.regID
	m.arena.mu.Unlock()
	for _, id := range members {
		mo, ok := m.srv.roles.GetOnline(id)
		if !ok {
			continue
		}
		sent := m.srv.lines.SendProtoToLine(mo.LineID, uproto.TypeGPlatformRegisterJudge, &uproto.GPlatformRegisterJudge{
			Roleid: id, RegID: req.regID, PlatformType: PlatformTypeArena, TID: templ.tid, RandomRegister: msg.RandomRegister,
		})
		log.Printf("ctrl[arena] register leader=%d team=%d pool=%d: judge reg=%d role=%d line=%d sent=%v",
			msg.Roleid, msg.TeamID, pool, req.regID, id, mo.LineID, sent)
	}
	return true
}

func (m *PlatformManager) arenaDropLocked(req *arenaRequest) {
	delete(m.arena.reqs, req.regID)
	if m.arena.byRole[req.leader] == req.regID {
		delete(m.arena.byRole, req.leader)
	}
}

// arenaJudgeRe is ArenaManager::OnRegisterGSJudgeRe. It returns false when the
// reg id is not an arena request.
func (m *PlatformManager) arenaJudgeRe(msg *uproto.GPlatformRegisterJudgeRe) bool {
	m.arena.mu.Lock()
	req := m.arena.reqs[msg.RegID]
	if req == nil {
		m.arena.mu.Unlock()
		return false
	}
	leaderOnline, ok := m.srv.roles.GetOnline(req.leader)
	if !ok {
		m.arenaDropLocked(req)
		m.arena.mu.Unlock()
		log.Printf("ctrl[arena] judge reg=%d: leader %d offline", req.regID, req.leader)
		return true
	}
	_ = leaderOnline
	idx := -1
	for i, id := range req.members {
		if id == msg.Roleid {
			idx = i
		}
	}
	if idx < 0 {
		m.arena.mu.Unlock()
		return true
	}
	re := uproto.PlatformRegisterRe{
		Roleid: req.leader, PlatformType: PlatformTypeArena, TID: req.tid, PoolID: req.pool,
		TeamID: req.teamID, ErrRole: msg.Roleid, ClusterID: m.srv.cfg.ClusterID, RandomRegister: req.random,
	}
	if msg.Retcode != 0 {
		m.arenaDropLocked(req)
		m.arena.mu.Unlock()
		re.Retcode = msg.Retcode
		log.Printf("ctrl[arena] judge reg=%d role=%d refused ret=%d", req.regID, msg.Roleid, msg.Retcode)
		m.arenaTeamReply(req.teamID, req.leader, re)
		return true
	}
	req.judged[idx] = true
	for _, j := range req.judged {
		if !j {
			m.arena.mu.Unlock()
			return true
		}
	}
	m.arenaDropLocked(req)
	m.arena.mu.Unlock()

	if req.teamID > 0 {
		cur := []int64(nil)
		if m.srv.teams != nil && m.srv.teams.IsLeader(req.teamID, req.leader) {
			cur = m.srv.teams.MemberIDs(req.teamID)
		}
		if !sameRoleSet(cur, req.members) {
			log.Printf("ctrl[arena] judge reg=%d team=%d changed", req.regID, req.teamID)
			return true
		}
	}
	members := make([]uproto.PlatformMemberInfo, 0, len(req.members))
	for _, id := range req.members {
		o, ok := m.srv.roles.GetOnline(id)
		if !ok || o.LineID <= 0 {
			re.Retcode, re.ErrRole = errArenaMemberOffline, id
			log.Printf("ctrl[arena] judge reg=%d: member %d offline", req.regID, id)
			m.arenaTeamReply(req.teamID, req.leader, re)
			return true
		}
		members = append(members, uproto.PlatformMemberInfo{
			Accountid: bytes.Clone(o.AccountID), Roleid: id, Name: bytes.Clone(o.Name),
			Level: o.Level, Prof: o.Prof, Gender: o.Gender,
			Score:   int32(arenaScore(m.arenaStats(id), req.maxLevel)),
			GateSid: o.GateSID, UclientSid: o.UclientSid, ClusterID: m.srv.cfg.ClusterID,
		})
	}
	if len(members) > arenaTeamMax {
		re.Retcode, re.ErrRole = errArenaTeamSize, req.leader
		m.arenaTeamReply(req.teamID, req.leader, re)
		return true
	}
	if !m.srv.CanCross() {
		re.Retcode, re.ErrRole = errPlatformCannotCross, req.leader
		m.arenaTeamReply(req.teamID, req.leader, re)
		return true
	}
	lo, _ := m.srv.roles.GetOnline(req.leader)
	_ = m.srv.central.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid: req.leader, PlatformType: PlatformTypeArena, TID: req.tid, PoolID: req.pool, TeamID: req.teamID,
		ClusterID: m.srv.cfg.ClusterID, RandomRegister: req.random, UclientSid: lo.UclientSid, MemberList: members,
	})
	log.Printf("ctrl[arena] judge ok leader=%d team=%d tid=%d pool=%d members=%d -> central PlatformRegister",
		req.leader, req.teamID, req.tid, req.pool, len(members))
	return true
}

func sameRoleSet(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	in := make(map[int64]bool, len(a))
	for _, id := range a {
		in[id] = true
	}
	for _, id := range b {
		if !in[id] {
			return false
		}
	}
	return true
}

// arenaOnCentralRegisterRe marks the team registered cross
// (TeamPlatform::InsertTeamRegisterCross in OnRegisterCrossJudgeRe).
func (m *PlatformManager) arenaOnCentralRegisterRe(msg *uproto.PlatformRegisterRe) {
	if msg.PlatformType != PlatformTypeArena || msg.Retcode != 0 || msg.TeamID <= 0 {
		return
	}
	m.arena.mu.Lock()
	m.arena.init()
	m.arena.teams[msg.TeamID] = true
	m.arena.mu.Unlock()
}

// arenaOnLeave: the leader's cancel / dequeue ends the team registration
// (ArenaManager::PlayerLeave RemoveTeamRegisterCross).
func (m *PlatformManager) arenaOnLeave(roleID int64) {
	if m.srv.teams == nil {
		return
	}
	teamID := m.srv.teams.TeamIDOf(roleID)
	if teamID <= 0 || !m.srv.teams.IsLeader(teamID, roleID) {
		return
	}
	m.arena.mu.Lock()
	delete(m.arena.teams, teamID)
	m.arena.mu.Unlock()
}

// arenaOnTeamGone is ArenaManager::TeamDisband on a source cluster.
func (m *PlatformManager) arenaOnTeamGone(teamID int64) {
	if teamID <= 0 || m.srv.cfg.CentralCS {
		return
	}
	m.arena.mu.Lock()
	was := m.arena.teams[teamID]
	delete(m.arena.teams, teamID)
	m.arena.mu.Unlock()
	if !was || !m.srv.CanCross() {
		return
	}
	log.Printf("ctrl[arena] team %d disband -> central", teamID)
	_ = m.srv.central.SendProto(uproto.TypePlatformTeamDisband, &uproto.PlatformTeamDisband{
		ClusterID: m.srv.cfg.ClusterID, PlatformType: PlatformTypeArena, TeamID: teamID, Flag: 1,
	})
}

// arenaOnTeamChangeLeader is ArenaManager::TeamChangeLeader on a source cluster.
func (m *PlatformManager) arenaOnTeamChangeLeader(teamID, oldLeader, newLeader int64) {
	if teamID <= 0 || m.srv.cfg.CentralCS {
		return
	}
	m.arena.mu.Lock()
	was := m.arena.teams[teamID]
	m.arena.mu.Unlock()
	if !was || !m.srv.CanCross() {
		return
	}
	_ = m.srv.central.SendProto(uproto.TypePlatformTeamChangeLeader, &uproto.PlatformTeamChangeLeader{
		ClusterID: m.srv.cfg.ClusterID, PlatformType: PlatformTypeArena, TeamID: teamID,
		OldLeaderID: oldLeader, NewLeaderID: newLeader, Flag: 1,
	})
}
