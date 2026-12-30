package ctrl

import (
	"log"
	"sort"
	"time"

	"samnet/internal/uproto"
)

// platform_home.go: the team dungeon queue (platform type 0) of a source
// server, UENET::TeamPlatform / PlatformInstance of the original ctrl without
// centralcs:
//
//   - The members queue here first. PlatformInstance::TryConstructTeam looks
//     for a full team (max_team_members) among them, invites it (30 s) and,
//     when everybody agreed (WaitTeamSuccess), makes a platform team with its
//     instance on one of the own lines.
//   - Who waits longer than cross_base_time (SPECIAL_ID_CONFIG, 5 s) goes to
//     the central server as well (OnMoveToCross) and is no longer matched here.
//     There a team that is not full may start after a short wait
//     (not_full_enter, instance_open_wait_*).
//   - Without a central server the original waits for a full team forever. Here
//     the rule for teams that are not full applies then too, or the dungeons
//     that allow it could not be started on a server without a cross.
//   - A random registration joins up to 3 dungeons (OnRandRegisterGSJudgeRe);
//     the client gets PlatformRegister_Re for each of them.
//   - Leaving a queue is PlatformCancel_Re with the reason: 0 cancelled or the
//     team starts, 0x86 the invite was not answered or refused.

const (
	homeRandomMax       = 3
	homeWaitTeamBase    = 500000000 // wait team ids of the central server start at 100000
	errPlatformTimeout  = 0x86
	errPlatformNoTeam   = 0x74 // the team is gone or the role is not its leader
	errPlatformTeamType = 0x71
	errPlatformInQueue  = 0x76
	errPlatformNoRandom = 0x18a // no dungeon the role may enter now

	homeJudgeTimeout = 10 * time.Second
)

type homeRegKey struct {
	role int64
	qk   queueKey
}

type homeReg struct {
	at      time.Time
	crossed bool // the central server matches this one
}

// homePlatform reports a queue that is matched on this (source) server.
func (m *PlatformManager) homePlatform(platformType int32) bool {
	return !m.srv.cfg.CentralCS && platformType == PlatformTypeTeam
}

// homeRegisterCheck is the part of TeamPlatform::PlayerRegister about the team
// and the queue; 0 = go on.
func (m *PlatformManager) homeRegisterCheck(msg *uproto.PlatformRegister) int32 {
	if !m.homePlatform(msg.PlatformType) {
		return 0
	}
	if tm := m.srv.teams; tm != nil {
		if team := tm.TeamIDOf(msg.Roleid); team > 0 && (msg.TeamID == team || msg.RandomRegister == 0) {
			if tm.IsPlatformTeam(team) {
				return errPlatformTeamType
			}
			if msg.TeamID > 0 && !tm.IsLeader(team, msg.Roleid) {
				return errPlatformNoTeam
			}
		}
	}
	if msg.RandomRegister != 0 {
		return 0 // a new random registration replaces the old one
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.roleWaitTeam[msg.Roleid] != 0 { // asked to enter right now
		return errPlatformInQueue
	}
	for _, qk := range m.roleRegs[msg.Roleid] {
		if qk.PlatformType == msg.PlatformType && qk.TID == msg.TID {
			return errPlatformInQueue
		}
	}
	return 0
}

// homeJudgeWait gives up on a line that does not answer the register judge
// (TeamPlatform::Update).
func (m *PlatformManager) homeJudgeWait(regID int32) {
	time.AfterFunc(homeJudgeTimeout, func() {
		m.mu.Lock()
		pj := m.pendingJudge[regID]
		m.mu.Unlock()
		if pj != nil && m.homePlatform(pj.Req.PlatformType) {
			log.Printf("ctrl[platform] register role=%d tid=%d: no answer from the line", pj.Req.Roleid, pj.Req.TID)
			m.finishJudge(regID, -1, pj.Req.Roleid, pj.Req.PlatformType, nil)
		}
	})
}

// homeRandomPick chooses the dungeons of a random registration: the ones made
// for the highest levels, the harder first.
func (m *PlatformManager) homeRandomPick(tids []int32) []int32 {
	if len(tids) <= homeRandomMax {
		return tids
	}
	_, tmpls, _ := m.srv.centralInstMgr().teamTemplates()
	out := append([]int32(nil), tids...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := tmpls[out[i]], tmpls[out[j]]
		if a.MinLevel != b.MinLevel {
			return a.MinLevel > b.MinLevel
		}
		return a.Difficulty > b.Difficulty
	})
	return out[:homeRandomMax]
}

// homeDelay is how long a member waits here before the central server gets it.
// GetCrossTime makes it longer by the density of the queue, which stays at its
// base value outside of the central server.
func (m *PlatformManager) homeDelay() time.Duration {
	loaded, _, wcfg := m.srv.centralInstMgr().teamTemplates()
	if !loaded {
		return 0
	}
	return wcfg.CrossDelay
}

// homePartyLocked keeps who registered together. Caller holds m.mu.
func (m *PlatformManager) homePartyLocked(req *uproto.PlatformRegister, members []uproto.PlatformMemberInfo) {
	for _, mem := range members {
		if req.TeamID > 0 && len(members) > 1 {
			m.memberTeam[mem.Roleid] = memberTeamKey{ClusterID: m.srv.cfg.ClusterID, TeamID: req.TeamID}
		} else {
			delete(m.memberTeam, mem.Roleid)
		}
	}
}

// homeJoinedLocked starts the time of members new in a queue (addQueueLocked),
// also of those who come back after a refused invite. Caller holds m.mu.
func (m *PlatformManager) homeJoinedLocked(qk queueKey, members []uproto.PlatformMemberInfo) {
	for _, mem := range members {
		m.homeRegs[homeRegKey{mem.Roleid, qk}] = homeReg{at: m.now()}
	}
	time.AfterFunc(m.homeDelay(), func() { m.homeStep(qk) })
}

// homeStep: the time of some members in the local queue is over.
func (m *PlatformManager) homeStep(qk queueKey) {
	if !m.srv.CanCross() {
		m.tryMatch(qk)
		return
	}
	delay, now := m.homeDelay(), m.now()
	type group struct {
		team    int64
		members []uproto.PlatformMemberInfo
	}
	var groups []*group
	byTeam := map[int64]*group{}
	m.mu.Lock()
	for _, mem := range m.homeWaitingLocked(qk) {
		k := homeRegKey{mem.Roleid, qk}
		r := m.homeRegs[k]
		if now.Sub(r.at) < delay-100*time.Millisecond {
			continue
		}
		r.crossed = true
		m.homeRegs[k] = r
		team := m.memberTeam[mem.Roleid].TeamID
		if g := byTeam[team]; team > 0 && g != nil {
			g.members = append(g.members, mem)
			continue
		}
		g := &group{team, []uproto.PlatformMemberInfo{mem}}
		groups = append(groups, g)
		if team > 0 {
			byTeam[team] = g
		}
	}
	m.mu.Unlock()
	for _, g := range groups {
		leader := g.members[0].Roleid
		for _, mem := range g.members {
			if m.srv.teams != nil && g.team > 0 && m.srv.teams.IsLeader(g.team, mem.Roleid) {
				leader = mem.Roleid
			}
		}
		log.Printf("ctrl[platform] type=%d tid=%d leader=%d members=%d -> move_to_cross", qk.PlatformType, qk.TID, leader, len(g.members))
		_ = m.srv.central.SendProto(uproto.TypePlatformMoveToCross, &uproto.PlatformMoveToCross{
			ClusterID:    m.srv.cfg.ClusterID,
			PlatformType: qk.PlatformType,
			TID:          qk.TID,
			LeaderID:     leader,
			TeamID:       g.team,
			MemberList:   g.members,
		})
	}
}

// homeWaitingLocked is the members of a queue who may be matched here
// (PlatformMember::IsAvailable). Caller holds m.mu.
func (m *PlatformManager) homeWaitingLocked(qk queueKey) []uproto.PlatformMemberInfo {
	var out []uproto.PlatformMemberInfo
	for _, mem := range m.queues[qk] {
		if m.roleWaitTeam[mem.Roleid] == 0 && !m.homeRegs[homeRegKey{mem.Roleid, qk}].crossed {
			out = append(out, mem)
		}
	}
	return out
}

// homeTakeLocked takes the picked members out of a queue. Caller holds m.mu.
func (m *PlatformManager) homeTakeLocked(qk queueKey, picked []uproto.PlatformMemberInfo) []uproto.PlatformMemberInfo {
	gone := make(map[int64]bool, len(picked))
	for _, mem := range picked {
		gone[mem.Roleid] = true
	}
	var rem []uproto.PlatformMemberInfo
	for _, mem := range m.queues[qk] {
		if !gone[mem.Roleid] {
			rem = append(rem, mem)
		}
	}
	return rem
}

// homeWaitTeam reports an invite of this server (not of the central one).
func (m *PlatformManager) homeWaitTeam(waitTeamID, roleID int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	wt := m.waitTeams[waitTeamID]
	if wt == nil {
		return false
	}
	for _, mem := range wt.Members {
		if mem.Roleid == roleID {
			return true
		}
	}
	return false
}

// homeLeft tells the clients that they are out of a queue, and the central
// server when it had them.
func (m *PlatformManager) homeLeft(mem uproto.PlatformMemberInfo, qk queueKey, retcode int32, crossed bool) {
	if o, ok := m.srv.roles.GetOnline(mem.Roleid); ok && o.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(o.GateSID, uproto.TypePlatformCancelRe, &uproto.PlatformCancelRe{
			Retcode:      retcode,
			Roleid:       mem.Roleid,
			PlatformType: qk.PlatformType,
			TID:          qk.TID,
			GateSid:      o.GateSID,
			UclientSid:   o.UclientSid,
		})
	}
	if crossed && m.srv.CanCross() {
		_ = m.srv.central.SendProto(uproto.TypePlatformDeQueueNotify, &uproto.PlatformDeQueueNotify{
			ClusterID:    m.srv.cfg.ClusterID,
			PlatformType: qk.PlatformType,
			TID:          qk.TID,
			Roleid:       mem.Roleid,
			Flag:         platformDeQueueHomeToCross,
		})
	}
}

// homeDropped: out of the queue, because an invite was refused or not answered.
func (m *PlatformManager) homeDropped(mem uproto.PlatformMemberInfo, qk queueKey) {
	if m.homePlatform(qk.PlatformType) {
		m.homeLeft(mem, qk, errPlatformTimeout, false)
	}
}

// homeTeamReady is PlatformInstance::WaitTeamSuccess: everybody agreed.
func (m *PlatformManager) homeTeamReady(qk queueKey, members []uproto.PlatformMemberInfo, teamOf map[int64]memberTeamKey) {
	type left struct {
		mem     uproto.PlatformMemberInfo
		qk      queueKey
		crossed bool
	}
	var out []left
	m.mu.Lock()
	for _, mem := range members { // ClearPlayerAllInstanceEnroll
		out = append(out, left{mem, qk, false})
		for _, k := range append([]queueKey(nil), m.roleRegs[mem.Roleid]...) {
			out = append(out, left{mem, k, m.homeRegs[homeRegKey{mem.Roleid, k}].crossed})
		}
		m.removeRoleLocked(mem.Roleid, -1, 0)
		delete(m.memberTeam, mem.Roleid)
	}
	m.mu.Unlock()
	for _, l := range out {
		m.homeLeft(l.mem, l.qk, 0, l.crossed)
	}
	m.srv.homeCreateTeamDungeon(qk.TID, homeOrder(members, teamOf))
}

// homeOrder puts the biggest party first and, without one, the member with the
// highest level: the first one leads the new team.
func homeOrder(members []uproto.PlatformMemberInfo, teamOf map[int64]memberTeamKey) []uproto.PlatformMemberInfo {
	size := map[int64]int{}
	for _, mem := range members {
		if t := teamOf[mem.Roleid].TeamID; t > 0 {
			size[t]++
		}
	}
	out := append([]uproto.PlatformMemberInfo(nil), members...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := size[teamOf[out[i].Roleid].TeamID], size[teamOf[out[j].Roleid].TeamID]
		if a != b {
			return a > b
		}
		return a == 0 && out[i].Level > out[j].Level
	})
	return out
}

// homeCreateTeamDungeon is PlatformInstance::PlatformCreateInstance: the
// platform team enters when the line has made the instance
// (TeamManager::OnPlatformInstanceCreate, team_platform.go).
func (s *Server) homeCreateTeamDungeon(tid int32, members []uproto.PlatformMemberInfo) {
	req := &uproto.InstanceCreateRequest{From: 1, PlatformType: PlatformTypeTeam, WorldType: instWorldTypeTeam, TID: tid,
		RoleList: toInstanceRoles(members)}
	if s.teams != nil {
		req.TeamID = s.teams.CreatePlatformTeam(members)
	}
	log.Printf("ctrl[platform] team dungeon tid=%d team=%d members=%d", tid, req.TeamID, len(members))
	go s.handleInstanceCreateRequest(nil, encodeMsgLocal(req))
}
