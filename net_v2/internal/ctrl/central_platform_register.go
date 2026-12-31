package ctrl

import (
	"log"
	"time"

	"samnet/internal/uproto"
)

// central_platform_register.go (2026-12-08): the central branch of
// ArenaManager / BattleManager / ChaosWarManager / EachBirthManager::PlayerRegister
// (platform types 1 arena 3v3, 2 battlefield, 3 chaos war, 5 transformation
// battle) for a Go ctrl running as the
// central server (centralcs = 1). Before this the Go central dropped the
// PlatformRegister that source ctrls send for these types (only the C++
// central handled them).
//
// Original checks, in order (PlatformRegister_Re to the source cluster):
//   - arena only: CheckOpenTime (ARENA_CONFIG) -> 390;
//   - FindPlatformInstance(tid, pool) -> 116 when there is none
//     (net_v2: no instance templates on the central, a pool outside the
//     source's brackets counts as none: battle / chaos 1..6, arena 1..288);
//   - battle / chaos: CheckOpenTime -> 390 (not ported: no templates);
//   - FindMember(role) -> 118 (already registered or waiting for invites);
//   - avail count (too many queued) -> 119 (not ported);
//   - CheckWeekday -> 125 (not ported).
// Then TeamJoin: the source team is queued as one unit (AddTeam) and
// PlatformRegister_Re 0 goes to the source cluster.
//
// Matching (TryConstructTeam / ConstructWaitTeam, simplified): whole teams in
// queue order until the instance is full: arena 2 x 3 (by the score, which
// counts less the longer one waits: central_arena_match.go), battlefield
// 2 x [TeamPlatform] battle_member_count, chaos war chaos_war_member_count.
// The group becomes a wait team of the common platform code: invites,
// PlatformTeamInvite_Re, ChangeCS when all accepted (platform_camp.go).
// A refusal drops the refusing role's team (PlatformDeQueueNotify to its
// cluster) and puts the other teams back at the front of the queue.
// PlatformPlayerLeave -> PlatformCancel_Re to each member of the team;
// PlatformPlayerLogout / PlatformTeamDisband / lost cluster drop the team.

const (
	errPlatformNoInstance = 0x74 // 116
	errPlatformRegistered = 0x76 // 118

	crossRegArenaSide         = 3
	crossRegDefaultBattleSide = 10
	crossRegDefaultChaosSize  = 10
	crossRegDefaultBirthSize  = 10 // max_team_members of 13807
)

type crossRegKey struct {
	PlatformType int32
	TID          int32
	PoolID       int32
}

type crossRegTeam struct {
	cluster int32
	leader  int64
	teamID  int64
	members []uproto.PlatformMemberInfo
	key     crossRegKey // its queue
	joined  time.Time
}

type crossRegState struct {
	queues      map[crossRegKey][]*crossRegTeam
	roles       map[int64]crossRegKey  // queued roles
	waits       map[int64]crossRegWait // wait team id -> teams (shared m.waitTeams)
	waitTimeout time.Duration
	watch       map[int32]bool   // arena tid -> a retry is on its way (central_arena_match.go)
	now         func() time.Time // tests; nil: time.Now
}

func (c *crossRegState) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

type crossRegWait struct {
	key   crossRegKey
	teams []*crossRegTeam
	timer *time.Timer
}

func (c *crossRegState) init() {
	if c.queues == nil {
		c.queues = map[crossRegKey][]*crossRegTeam{}
		c.roles = map[int64]crossRegKey{}
		c.waits = map[int64]crossRegWait{}
		c.watch = map[int32]bool{}
	}
}

func (m *PlatformManager) crossRegWaitTimeout() time.Duration {
	if m.creg.waitTimeout > 0 {
		return m.creg.waitTimeout
	}
	return 30 * time.Second
}

// crossRegMatchSize is GetTempTeamMaxMember.
func (m *PlatformManager) crossRegMatchSize(platformType int32) int {
	return m.crossRegMatchSizeFor(platformType, 0)
}

func (m *PlatformManager) crossRegMatchSizeFor(platformType, tid int32) int {
	if n, ok := m.matchSizes[platformType]; ok && n > 0 {
		return n
	}
	switch platformType {
	case PlatformTypeArena:
		if n := m.srv.cfg.ArenaMemberCount; n > 0 && n < crossRegArenaSide {
			return 2 * n // a test with fewer players
		}
		return 2 * crossRegArenaSide
	case PlatformTypeBattle:
		side := 0
		if tid > 0 {
			side = m.srv.centralInstMgr().battleSideMax(tid)
		}
		if n := m.srv.cfg.BattleMemberCount; n > 0 {
			if side > 0 && n > side {
				n = side
			}
			side = n
		}
		if side <= 0 {
			side = crossRegDefaultBattleSide
		}
		return 2 * side
	case PlatformTypeEachBirth: // EachBirthManager::Init
		most := m.srv.centralInstMgr().eachBirthMax()
		if n := m.srv.cfg.EachBirthMemberCount; n > 0 && n <= most {
			return n
		}
		return most
	default:
		size := 0
		if tid > 0 {
			size = m.srv.centralInstMgr().chaosMax(tid)
		}
		if n := m.srv.cfg.ChaosWarMemberCount; n > 0 {
			if size > 0 && n > size {
				n = size
			}
			size = n
		}
		if size <= 0 {
			size = crossRegDefaultChaosSize
		}
		return size
	}
}

func crossRegPoolOK(platformType, pool int32) bool {
	if platformType == PlatformTypeArena {
		return pool >= 1 && pool <= 288
	}
	return pool >= 1 && pool <= 6
}

// centralHandleRegister is PlatformRegister from a source cluster.
func (m *PlatformManager) centralHandleRegister(p *PeerConn, body []byte) {
	if !m.srv.cfg.CentralCS {
		return
	}
	var msg uproto.PlatformRegister
	if decodeProto(body, &msg) != nil {
		return
	}
	if cid := m.srv.centralHub.ClusterIDForPeer(p); cid > 0 {
		msg.ClusterID = cid
	}
	members := append([]uproto.PlatformMemberInfo(nil), msg.MemberList...)
	if len(members) == 0 {
		members = []uproto.PlatformMemberInfo{{Roleid: msg.Roleid, UclientSid: msg.UclientSid}}
	}
	for i := range members {
		if members[i].ClusterID == 0 {
			members[i].ClusterID = msg.ClusterID
		}
	}
	reply := func(ret int32, errRole int64) {
		_ = p.SendProto(uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
			Retcode: ret, Roleid: msg.Roleid, PlatformType: msg.PlatformType, TID: msg.TID, PoolID: msg.PoolID,
			TeamID: msg.TeamID, ErrRole: errRole, ClusterID: msg.ClusterID, RandomRegister: msg.RandomRegister,
			UclientSid: msg.UclientSid, MemberList: members,
		})
		log.Printf("ctrl[central-platform] register role=%d type=%d tid=%d pool=%d team=%d cluster=%d members=%d ret=%d",
			msg.Roleid, msg.PlatformType, msg.TID, msg.PoolID, msg.TeamID, msg.ClusterID, len(members), ret)
	}
	if !isCrossRegisterPlatform(msg.PlatformType) {
		reply(errPlatformNoInstance, msg.Roleid)
		return
	}
	if rc := m.checkCentralRegisterTemplate(msg.PlatformType, msg.TID); rc != 0 {
		reply(rc, msg.Roleid)
		return
	}
	if !crossRegPoolOK(msg.PlatformType, msg.PoolID) {
		reply(errPlatformNoInstance, msg.Roleid)
		return
	}
	key := crossRegKey{msg.PlatformType, msg.TID, msg.PoolID}
	m.mu.Lock()
	m.creg.init()
	queuedCount := 0
	for _, list := range m.creg.queues {
		for _, qt := range list {
			queuedCount += len(qt.members)
		}
	}
	if queuedCount+len(members) > m.srv.centralInstMgr().maxQueueSize() {
		m.mu.Unlock()
		reply(errPlatformQueueFull, msg.Roleid)
		return
	}
	for _, mem := range members {
		if _, ok := m.creg.roles[mem.Roleid]; ok || m.roleWaitTeam[mem.Roleid] != 0 {
			m.mu.Unlock()
			reply(errPlatformRegistered, mem.Roleid)
			return
		}
	}
	m.creg.queues[key] = append(m.creg.queues[key], &crossRegTeam{cluster: msg.ClusterID, leader: msg.Roleid, teamID: msg.TeamID,
		members: members, key: key, joined: m.creg.clock()})
	for _, mem := range members {
		m.creg.roles[mem.Roleid] = key
	}
	m.mu.Unlock()
	reply(0, 0)
	m.crossRegTryMatch(key)
}

// crossRegTryMatch builds a wait team from whole queued teams.
func (m *PlatformManager) crossRegTryMatch(key crossRegKey) {
	m.mu.Lock()
	need := m.crossRegMatchSizeFor(key.PlatformType, key.TID)
	m.creg.init()
	var picked []*crossRegTeam
	if key.PlatformType == PlatformTypeArena {
		if picked = m.crossRegArenaPickLocked(key.TID, need); picked == nil {
			m.crossRegArenaWatchLocked(key.TID)
			m.mu.Unlock()
			return
		}
		key = picked[0].key // the match goes by the pool of its first team
		m.crossRegArenaWatchLocked(key.TID)
	} else {
		n := 0
		for _, t := range m.creg.queues[key] {
			if n+len(t.members) <= need {
				picked = append(picked, t)
				n += len(t.members)
			}
			if n == need {
				break
			}
		}
		if n < need || n == 0 {
			m.mu.Unlock()
			return
		}
	}
	in := map[*crossRegTeam]bool{}
	for _, t := range picked {
		in[t] = true
	}
	for _, t := range picked {
		var rest []*crossRegTeam
		for _, q := range m.creg.queues[t.key] {
			if !in[q] {
				rest = append(rest, q)
			}
		}
		m.crossRegSetQueueLocked(t.key, rest)
	}
	for id := range m.creg.waits { // wait teams finished by the common code
		if m.waitTeams[id] == nil {
			delete(m.creg.waits, id)
		}
	}
	var all []uproto.PlatformMemberInfo
	for _, t := range picked {
		all = append(all, t.members...)
	}
	for _, mem := range all {
		delete(m.creg.roles, mem.Roleid)
	}

	// Original BattleInstance / ChaosWarInstance / EachBirthInstance do NOT use PlatformTeamInvite:
	// they call WaitTeamSuccess(NULL) immediately -> DeQueueNotify + InstanceCreate -> ChangeCS.
	if key.PlatformType != PlatformTypeArena {
		m.mu.Unlock()
		log.Printf("ctrl[central-platform] match direct type=%d tid=%d pool=%d teams=%d members=%d",
			key.PlatformType, key.TID, key.PoolID, len(picked), len(all))
		for _, t := range picked {
			m.crossRegNotifyGone(t, key, false)
		}
		go m.srv.centralCreateMatchInstance(key, picked, all)
		return
	}

	waitID := m.nextTeamID.Add(1)
	m.waitTeams[waitID] = &platformWaitTeam{WaitTeamID: waitID, PlatformType: key.PlatformType, TID: key.TID, PoolID: key.PoolID,
		Members: all, Accepted: map[int64]bool{}}
	timer := time.AfterFunc(m.crossRegWaitTimeout(), func() { m.crossRegWaitTeamTimeout(waitID) })
	m.creg.waits[waitID] = crossRegWait{key: key, teams: picked, timer: timer}
	for _, mem := range all {
		m.roleWaitTeam[mem.Roleid] = waitID
	}
	m.mu.Unlock()
	log.Printf("ctrl[central-platform] match type=%d tid=%d pool=%d wait_team=%d teams=%d members=%d",
		key.PlatformType, key.TID, key.PoolID, waitID, len(picked), len(all))
	for _, mem := range all {
		m.sendMemberProto(mem, uproto.TypePlatformTeamInvite, &uproto.PlatformTeamInvite{
			Roleid: mem.Roleid, PlatformType: key.PlatformType, TID: key.TID, PoolID: key.PoolID,
			WaitTeamID: waitID, Timeout: 30, MemberList: all, UclientSid: mem.UclientSid,
		})
	}
}

func (m *PlatformManager) crossRegWaitTeamTimeout(waitID int64) {
	m.mu.Lock()
	m.creg.init()
	w, ok := m.creg.waits[waitID]
	wt := m.waitTeams[waitID]
	if !ok || wt == nil {
		m.mu.Unlock()
		return
	}
	delete(m.creg.waits, waitID)
	delete(m.waitTeams, waitID)
	var rejectorID int64
	var back, dropped []*crossRegTeam
	for _, t := range w.teams {
		teamAccepted := true
		for _, mem := range t.members {
			delete(m.roleWaitTeam, mem.Roleid)
			if !wt.Accepted[mem.Roleid] {
				teamAccepted = false
				if rejectorID == 0 {
					rejectorID = mem.Roleid
				}
			}
		}
		if teamAccepted {
			back = append(back, t)
		} else {
			dropped = append(dropped, t)
		}
	}
	m.crossRegBackLocked(back)
	members := append([]uproto.PlatformMemberInfo(nil), wt.Members...)
	m.mu.Unlock()

	for _, mm := range members {
		m.sendMemberProto(mm, uproto.TypePlatformTeamInviteReject, &uproto.PlatformTeamInviteRejectNotify{
			Roleid: mm.Roleid, RejectorID: rejectorID, PlatformType: wt.PlatformType, TID: wt.TID, PoolID: wt.PoolID,
			WaitTeamID: waitID, GateSid: mm.GateSid, UclientSid: mm.UclientSid,
		})
	}
	for _, t := range dropped {
		m.crossRegNotifyGone(t, t.key, false)
	}
	log.Printf("ctrl[central-platform] wait_team=%d timed out (rejector=%d): %d back, %d dropped",
		waitID, rejectorID, len(back), len(dropped))
	if len(back) > 0 {
		m.crossRegTryMatch(w.key)
	}
}

// crossRegBackLocked puts the teams of a match that did not come about back to
// the front of their queues. Caller holds m.mu.
func (m *PlatformManager) crossRegBackLocked(teams []*crossRegTeam) {
	for i := len(teams) - 1; i >= 0; i-- {
		t := teams[i]
		for _, mem := range t.members {
			m.creg.roles[mem.Roleid] = t.key
		}
		m.creg.queues[t.key] = append([]*crossRegTeam{t}, m.creg.queues[t.key]...)
	}
}

func (m *PlatformManager) crossRegSetQueueLocked(key crossRegKey, list []*crossRegTeam) {
	if len(list) == 0 {
		delete(m.creg.queues, key)
	} else {
		m.creg.queues[key] = list
	}
}

// crossRegInviteReject handles a refused invite of a cross register wait
// team (WaitTeamFailed). Returns false for other wait teams.
func (m *PlatformManager) crossRegInviteReject(msg *uproto.PlatformTeamInviteRe) bool {
	if !m.srv.cfg.CentralCS || msg.Retcode == 0 {
		return false
	}
	m.mu.Lock()
	m.creg.init()
	waitID := msg.WaitTeamID
	if _, ok := m.creg.waits[waitID]; !ok {
		waitID = m.roleWaitTeam[msg.Roleid]
	}
	w, ok := m.creg.waits[waitID]
	wt := m.waitTeams[waitID]
	if !ok || wt == nil {
		m.mu.Unlock()
		return false
	}
	delete(m.creg.waits, waitID)
	delete(m.waitTeams, waitID)
	if w.timer != nil {
		w.timer.Stop()
	}
	var dropped *crossRegTeam
	var back []*crossRegTeam
	for _, t := range w.teams {
		for _, mem := range t.members {
			delete(m.roleWaitTeam, mem.Roleid)
			if mem.Roleid == msg.Roleid {
				dropped = t
			}
		}
		if t != dropped {
			back = append(back, t)
		}
	}
	m.crossRegBackLocked(back)
	members := append([]uproto.PlatformMemberInfo(nil), wt.Members...)
	m.mu.Unlock()

	for _, mm := range members {
		m.sendMemberProto(mm, uproto.TypePlatformTeamInviteReject, &uproto.PlatformTeamInviteRejectNotify{
			Roleid: mm.Roleid, RejectorID: msg.Roleid, PlatformType: wt.PlatformType, TID: wt.TID, PoolID: wt.PoolID,
			WaitTeamID: waitID, GateSid: mm.GateSid, UclientSid: mm.UclientSid,
		})
	}
	if dropped != nil {
		m.crossRegNotifyGone(dropped, dropped.key, false)
	}
	log.Printf("ctrl[central-platform] wait_team=%d refused by role=%d: %d teams back in queue", waitID, msg.Roleid, len(back))
	m.crossRegTryMatch(w.key)
	return true
}

// crossRegNotifyGone tells the source cluster that the team left the queue:
// PlatformCancel_Re (cancel) or PlatformDeQueueNotify.
func (m *PlatformManager) crossRegNotifyGone(t *crossRegTeam, key crossRegKey, cancel bool) {
	if m.srv.centralHub == nil {
		return
	}
	for _, mem := range t.members {
		cid := mem.ClusterID
		if cid == 0 {
			cid = t.cluster
		}
		if cancel {
			m.srv.centralHub.SendToCluster(cid, uproto.TypePlatformCancelRe, &uproto.PlatformCancelRe{
				Roleid: mem.Roleid, PlatformType: key.PlatformType, TID: key.TID, PoolID: key.PoolID, UclientSid: mem.UclientSid})
		} else {
			m.srv.centralHub.SendToCluster(cid, uproto.TypePlatformDeQueueNotify, &uproto.PlatformDeQueueNotify{
				ClusterID: cid, PlatformType: key.PlatformType, TID: key.TID, Roleid: mem.Roleid,
				Flag: platformDeQueueCrossToHome})
		}
	}
}

// crossRegRemove takes the queued team of a role (or of a source team id)
// out of the queues. platformType / tid < 0 / 0 match any.
func (m *PlatformManager) crossRegRemove(match func(t *crossRegTeam) bool, platformType, tid int32) map[*crossRegTeam]crossRegKey {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.creg.init()
	out := map[*crossRegTeam]crossRegKey{}
	for key, list := range m.creg.queues {
		if (platformType >= 0 && key.PlatformType != platformType) || (tid != 0 && key.TID != tid) {
			continue
		}
		var kept []*crossRegTeam
		for _, t := range list {
			if match(t) {
				out[t] = key
				for _, mem := range t.members {
					delete(m.creg.roles, mem.Roleid)
				}
				continue
			}
			kept = append(kept, t)
		}
		m.crossRegSetQueueLocked(key, kept)
	}
	return out
}

func crossRegHasRole(roleID int64) func(t *crossRegTeam) bool {
	return func(t *crossRegTeam) bool {
		for _, mem := range t.members {
			if mem.Roleid == roleID {
				return true
			}
		}
		return false
	}
}

// crossRegPlayerLeave is PlayerLeave on the central: PlatformCancel_Re.
func (m *PlatformManager) crossRegPlayerLeave(msg *uproto.PlatformPlayerLeave) {
	if !m.srv.cfg.CentralCS || !isCrossRegisterPlatform(msg.PlatformType) {
		return
	}
	gone := m.crossRegRemove(crossRegHasRole(msg.Roleid), msg.PlatformType, msg.TID)
	for t, key := range gone {
		m.crossRegNotifyGone(t, key, true)
	}
	if len(gone) == 0 && m.srv.centralHub != nil && msg.ClusterID > 0 { // not queued: still answer the source
		m.srv.centralHub.SendToCluster(msg.ClusterID, uproto.TypePlatformCancelRe, &uproto.PlatformCancelRe{
			Roleid: msg.Roleid, PlatformType: msg.PlatformType, TID: msg.TID})
	}
}

// centralHandleCancel handles PlatformCancel (705) forwarded by a C++ source cluster.
func (m *PlatformManager) centralHandleCancel(p *PeerConn, body []byte) {
	if !m.srv.cfg.CentralCS {
		return
	}
	var msg uproto.PlatformCancel
	if decodeProto(body, &msg) != nil {
		return
	}
	var cid int32
	if m.srv.centralHub != nil {
		cid = m.srv.centralHub.ClusterIDForPeer(p)
	}
	leave := &uproto.PlatformPlayerLeave{
		ClusterID:    cid,
		PlatformType: msg.PlatformType,
		TID:          msg.TID,
		Roleid:       msg.Roleid,
		Flag:         1,
	}
	if isCrossRegisterPlatform(msg.PlatformType) {
		m.crossRegPlayerLeave(leave)
		return
	}
	m.HandlePlayerLeave(encodeMsgLocal(leave))
}

// crossRegPlayerLogout is PlayerLogout on the central.
func (m *PlatformManager) crossRegPlayerLogout(msg *uproto.PlatformPlayerLogout) {
	if !m.srv.cfg.CentralCS {
		return
	}
	pt := msg.PlatformType
	if !isCrossRegisterPlatform(pt) {
		pt = -1
	}
	for t, key := range m.crossRegRemove(crossRegHasRole(msg.Roleid), pt, 0) {
		m.crossRegNotifyOthers(t, key, msg.Roleid)
	}
}

// crossRegNotifyOthers tells the other members of a dropped team.
func (m *PlatformManager) crossRegNotifyOthers(t *crossRegTeam, key crossRegKey, except int64) {
	others := &crossRegTeam{cluster: t.cluster}
	for _, mem := range t.members {
		if mem.Roleid != except {
			others.members = append(others.members, mem)
		}
	}
	m.crossRegNotifyGone(others, key, false)
}

// crossRegTeamDisband is TeamDisband on the central.
func (m *PlatformManager) crossRegTeamDisband(msg *uproto.PlatformTeamDisband) {
	if !m.srv.cfg.CentralCS || msg.TeamID == 0 {
		return
	}
	gone := m.crossRegRemove(func(t *crossRegTeam) bool {
		return t.teamID == msg.TeamID && (msg.ClusterID == 0 || t.cluster == msg.ClusterID)
	}, -1, 0)
	for t, key := range gone {
		m.crossRegNotifyGone(t, key, false)
	}
}

// crossRegRemoveClusterLocked is CentralDisconnect(cluster). Caller holds m.mu.
func (m *PlatformManager) crossRegRemoveClusterLocked(clusterID int32) {
	m.creg.init()
	for key, list := range m.creg.queues {
		var kept []*crossRegTeam
		for _, t := range list {
			if t.cluster == clusterID {
				for _, mem := range t.members {
					delete(m.creg.roles, mem.Roleid)
				}
				continue
			}
			kept = append(kept, t)
		}
		m.crossRegSetQueueLocked(key, kept)
	}
}

// crossRegQueued reports the queue of a role (tests, admin).
func (m *PlatformManager) crossRegQueued(roleID int64) (crossRegKey, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.creg.init()
	k, ok := m.creg.roles[roleID]
	return k, ok
}

// crossRegHandleAllAccepted consumes the central wait team when all members
// accept and creates the central match instance before issuing ChangeCS.
func (m *PlatformManager) crossRegHandleAllAccepted(waitID int64, members []uproto.PlatformMemberInfo) bool {
	if !m.srv.cfg.CentralCS {
		return false
	}
	m.mu.Lock()
	m.creg.init()
	w, ok := m.creg.waits[waitID]
	if ok {
		delete(m.creg.waits, waitID)
		if w.timer != nil {
			w.timer.Stop()
		}
	}
	m.mu.Unlock()
	if !ok {
		return false
	}
	for _, t := range w.teams {
		m.crossRegNotifyGone(t, t.key, false)
	}
	go m.srv.centralCreateMatchInstance(w.key, w.teams, members)
	return true
}
