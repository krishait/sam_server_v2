package ctrl

import (
	"bytes"
	"fmt"
	"log"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// Platform matchmaking type indices matching legacy PlatformHolder[0..5].
const (
	PlatformTypeTeam      int32 = 0
	PlatformTypeArena     int32 = 1
	PlatformTypeBattle    int32 = 2
	PlatformTypeChaosWar  int32 = 3
	PlatformTypeBlood     int32 = 4
	PlatformTypeEachBirth int32 = 5
)

type queueKey struct {
	PlatformType int32
	TID          int32
}

type pendingJudge struct {
	GateSID  uint32
	Req      uproto.PlatformRegister
	Expected map[int64]bool
	Passed   map[int64]bool
	TIDs     []int32
}

type memberTeamKey struct {
	ClusterID int32
	TeamID    int64
}

type platformWaitTeam struct {
	WaitTeamID   int64
	PlatformType int32
	TID          int32
	PoolID       int32
	Members      []uproto.PlatformMemberInfo
	Accepted     map[int64]bool
	TeamOf       map[int64]memberTeamKey
	Timer        *time.Timer
}

// PlatformManager implements matchmaking queues, GS register checks, cross forwarding (`701..723`),
// and cross team invite synchronization.
type PlatformManager struct {
	srv *Server

	nextRegID  atomic.Int32
	nextTeamID atomic.Int64

	mu            sync.Mutex
	matchSize     int
	matchSizeSet  bool
	matchSizes    map[int32]int
	pendingJudge  map[int32]*pendingJudge
	queues        map[queueKey][]uproto.PlatformMemberInfo
	queueFirstAt  map[queueKey]time.Time
	lastMatchAt   map[queueKey]time.Time
	notFullTimers map[queueKey]*time.Timer
	roleRegs      map[int64][]queueKey
	memberTeam    map[int64]memberTeamKey
	waitTeams     map[int64]*platformWaitTeam
	roleWaitTeam  map[int64]int64
	waitTimeout   time.Duration
	nowFn         func() time.Time
	homeRegs      map[homeRegKey]homeReg // platform_home.go

	battle battleRegs // battlefield / chaos war registered on the central server (platform_battle.go)
	arena  arenaState // 3v3 arena register requests (platform_arena.go)

	creg crossRegState // central server: arena / battle / chaos war queues (central_platform_register.go)
}

func newPlatformManager(srv *Server) *PlatformManager {
	pm := &PlatformManager{
		srv:           srv,
		matchSize:     2,
		matchSizes:    make(map[int32]int),
		pendingJudge:  make(map[int32]*pendingJudge),
		queues:        make(map[queueKey][]uproto.PlatformMemberInfo),
		queueFirstAt:  make(map[queueKey]time.Time),
		lastMatchAt:   make(map[queueKey]time.Time),
		notFullTimers: make(map[queueKey]*time.Timer),
		roleRegs:      make(map[int64][]queueKey),
		memberTeam:    make(map[int64]memberTeamKey),
		waitTeams:     make(map[int64]*platformWaitTeam),
		roleWaitTeam:  make(map[int64]int64),
		waitTimeout:   30 * time.Second,
		nowFn:         time.Now,
		homeRegs:      make(map[homeRegKey]homeReg),
	}
	pm.nextTeamID.Store(100000)
	if !srv.cfg.CentralCS {
		pm.nextTeamID.Store(homeWaitTeamBase) // platform_home.go
	}
	return pm
}

func (m *PlatformManager) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

func (m *PlatformManager) waitTeamTimeout() time.Duration {
	if m.waitTimeout > 0 {
		return m.waitTimeout
	}
	return 30 * time.Second
}

func (m *PlatformManager) SetMatchSize(n int) {
	if n < 1 {
		n = 1
	}
	m.mu.Lock()
	m.matchSize = n
	m.matchSizeSet = true
	clear(m.matchSizes)
	m.mu.Unlock()
}

// SetPlatformMatchSize overrides the match threshold for a specific platform type (0..5).
func (m *PlatformManager) SetPlatformMatchSize(platformType int32, n int) {
	if n < 1 {
		n = 1
	}
	m.mu.Lock()
	m.matchSizes[platformType] = n
	m.mu.Unlock()
}

func (m *PlatformManager) stopNotFullTimerLocked(qk queueKey) {
	if tm := m.notFullTimers[qk]; tm != nil {
		tm.Stop()
		delete(m.notFullTimers, qk)
	}
}

func (m *PlatformManager) queueEmptiedLocked(qk queueKey) {
	delete(m.queues, qk)
	delete(m.queueFirstAt, qk)
	m.stopNotFullTimerLocked(qk)
}

func (m *PlatformManager) ClearAll() {
	m.mu.Lock()
	for _, tm := range m.notFullTimers {
		if tm != nil {
			tm.Stop()
		}
	}
	for _, wt := range m.waitTeams {
		if wt.Timer != nil {
			wt.Timer.Stop()
		}
	}
	clear(m.pendingJudge)
	clear(m.queues)
	clear(m.queueFirstAt)
	clear(m.lastMatchAt)
	clear(m.notFullTimers)
	clear(m.roleRegs)
	clear(m.memberTeam)
	clear(m.waitTeams)
	clear(m.roleWaitTeam)
	clear(m.homeRegs)
	m.creg = crossRegState{} // central_platform_register.go
	m.mu.Unlock()
}

func (m *PlatformManager) RemoveCluster(clusterID int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.crossRegRemoveClusterLocked(clusterID) // central_platform_register.go
	for qk, list := range m.queues {
		kept := list[:0]
		for _, mem := range list {
			if mem.ClusterID == clusterID {
				m.removeRoleRegLocked(mem.Roleid, qk)
				delete(m.memberTeam, mem.Roleid)
				continue
			}
			kept = append(kept, mem)
		}
		if len(kept) == 0 {
			m.queueEmptiedLocked(qk)
		} else {
			m.queues[qk] = kept
		}
	}
	for tid, wt := range m.waitTeams {
		for _, mem := range wt.Members {
			if mem.ClusterID == clusterID {
				if wt.Timer != nil {
					wt.Timer.Stop()
				}
				for _, mm := range wt.Members {
					delete(m.roleWaitTeam, mm.Roleid)
					delete(m.memberTeam, mm.Roleid)
				}
				delete(m.waitTeams, tid)
				break
			}
		}
	}
}

func (m *PlatformManager) QueueCount() int {
	m.mu.Lock()
	n := 0
	for _, list := range m.queues {
		n += len(list)
	}
	m.mu.Unlock()
	return n
}

func (m *PlatformManager) removeRoleRegLocked(roleID int64, qk queueKey) {
	delete(m.homeRegs, homeRegKey{roleID, qk})
	cur := m.roleRegs[roleID]
	out := cur[:0]
	for _, k := range cur {
		if k != qk {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		delete(m.roleRegs, roleID)
	} else {
		m.roleRegs[roleID] = out
	}
}

func (m *PlatformManager) addQueueLocked(qk queueKey, members []uproto.PlatformMemberInfo) {
	list := m.queues[qk]
	if len(list) == 0 && len(members) > 0 {
		m.queueFirstAt[qk] = m.now()
	}
	for _, mem := range members {
		replaced := false
		for i := range list {
			if list[i].Roleid == mem.Roleid {
				list[i] = mem
				replaced = true
				break
			}
		}
		if !replaced {
			list = append(list, mem)
		}
		hasKey := false
		for _, k := range m.roleRegs[mem.Roleid] {
			if k == qk {
				hasKey = true
				break
			}
		}
		if !hasKey {
			m.roleRegs[mem.Roleid] = append(m.roleRegs[mem.Roleid], qk)
		}
	}
	m.queues[qk] = list
	if len(members) > 0 && m.homePlatform(qk.PlatformType) {
		m.homeJoinedLocked(qk, members) // platform_home.go
	}
}

func (m *PlatformManager) removeRoleLocked(roleID int64, platformType, tid int32) []queueKey {
	keys := append([]queueKey(nil), m.roleRegs[roleID]...)
	var removed []queueKey
	for _, qk := range keys {
		if platformType >= 0 && qk.PlatformType != platformType {
			continue
		}
		if tid > 0 && qk.TID != tid {
			continue
		}
		list := m.queues[qk]
		kept := list[:0]
		for _, mem := range list {
			if mem.Roleid != roleID {
				kept = append(kept, mem)
			}
		}
		if len(kept) == 0 {
			m.queueEmptiedLocked(qk)
		} else {
			m.queues[qk] = kept
		}
		m.removeRoleRegLocked(roleID, qk)
		removed = append(removed, qk)
	}
	return removed
}

func (m *PlatformManager) HandleRegister(p *PeerConn, body []byte) {
	var msg uproto.PlatformRegister
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if m.srv.bloodHandleRegister(p, &msg) { // blood_platform.go
		return
	}
	if m.battleHandleRegister(p, &msg) { // platform_battle.go
		return
	}
	online, ok := m.srv.roles.GetOnline(msg.Roleid)
	if !ok || online.LineID <= 0 {
		_ = p.SendProto(uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
			Retcode:        -1,
			Roleid:         msg.Roleid,
			PlatformType:   msg.PlatformType,
			TID:            msg.TID,
			PoolID:         msg.PoolID,
			TeamID:         msg.TeamID,
			ErrRole:        msg.Roleid,
			ClusterID:      m.srv.cfg.ClusterID,
			RandomRegister: msg.RandomRegister,
			UclientSid:     msg.UclientSid,
			MemberList:     msg.MemberList,
		})
		return
	}

	if msg.TeamID > 0 && len(msg.MemberList) == 0 && m.srv.teams != nil {
		if ids := m.srv.teams.MemberIDs(msg.TeamID); len(ids) > 0 {
			built := make([]uproto.PlatformMemberInfo, 0, len(ids))
			for _, id := range ids {
				o, ok := m.srv.roles.GetOnline(id)
				if !ok || o.LineID <= 0 {
					_ = p.SendProto(uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
						Retcode:        -1,
						Roleid:         msg.Roleid,
						PlatformType:   msg.PlatformType,
						TID:            msg.TID,
						PoolID:         msg.PoolID,
						TeamID:         msg.TeamID,
						ErrRole:        id,
						ClusterID:      m.srv.cfg.ClusterID,
						RandomRegister: msg.RandomRegister,
						UclientSid:     msg.UclientSid,
						MemberList:     msg.MemberList,
					})
					return
				}
				mem := uproto.PlatformMemberInfo{
					Roleid:         id,
					GateSid:        o.GateSID,
					UclientSid:     o.UclientSid,
					ClusterID:      m.srv.cfg.ClusterID,
					RandomRegister: msg.RandomRegister,
				}
				m.fillMemberMeta(&mem)
				built = append(built, mem)
			}
			msg.MemberList = built
		}
	}

	if code := m.homeRegisterCheck(&msg); code != 0 { // platform_home.go
		_ = p.SendProto(uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
			Retcode:        code,
			Roleid:         msg.Roleid,
			PlatformType:   msg.PlatformType,
			TID:            msg.TID,
			PoolID:         msg.PoolID,
			TeamID:         msg.TeamID,
			ClusterID:      m.srv.cfg.ClusterID,
			RandomRegister: msg.RandomRegister,
			UclientSid:     online.UclientSid,
		})
		return
	}

	regID := m.nextRegID.Add(1)
	if msg.ClusterID == 0 {
		msg.ClusterID = m.srv.cfg.ClusterID
	}
	if msg.UclientSid == 0 {
		msg.UclientSid = online.UclientSid
	}
	log.Printf("ctrl[platform] register role=%d type=%d tid=%d team=%d members=%d",
		msg.Roleid, msg.PlatformType, msg.TID, msg.TeamID, len(msg.MemberList))

	var judgeTargets []int64
	if len(msg.MemberList) > 1 {
		for _, mem := range msg.MemberList {
			judgeTargets = append(judgeTargets, mem.Roleid)
		}
	} else {
		judgeTargets = []int64{msg.Roleid}
	}
	expected := make(map[int64]bool, len(judgeTargets))
	for _, id := range judgeTargets {
		expected[id] = true
	}

	m.mu.Lock()
	m.pendingJudge[regID] = &pendingJudge{
		GateSID:  p.sid,
		Req:      msg,
		Expected: expected,
		Passed:   make(map[int64]bool, len(expected)),
	}
	m.mu.Unlock()

	sentCount := 0
	for _, targetID := range judgeTargets {
		o, ok := m.srv.roles.GetOnline(targetID)
		if !ok || o.LineID <= 0 {
			continue
		}
		var sent bool
		if msg.RandomRegister != 0 {
			sent = m.srv.lines.SendProtoToLine(o.LineID, uproto.TypeGPlatformRandRegisterJudge, &uproto.GPlatformRandRegisterJudge{
				Roleid:       targetID,
				RegID:        regID,
				PlatformType: msg.PlatformType,
			})
		} else {
			sent = m.srv.lines.SendProtoToLine(o.LineID, uproto.TypeGPlatformRegisterJudge, &uproto.GPlatformRegisterJudge{
				Roleid:         targetID,
				RegID:          regID,
				PlatformType:   msg.PlatformType,
				TID:            msg.TID,
				RandomRegister: msg.RandomRegister,
			})
		}
		if sent {
			sentCount++
		}
	}
	if sentCount < len(judgeTargets) {
		m.mu.Lock()
		delete(m.pendingJudge, regID)
		m.mu.Unlock()
		_ = p.SendProto(uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
			Retcode:      -1,
			Roleid:       msg.Roleid,
			PlatformType: msg.PlatformType,
			TID:          msg.TID,
			ClusterID:    m.srv.cfg.ClusterID,
			UclientSid:   msg.UclientSid,
		})
		return
	}
	m.homeJudgeWait(regID) // platform_home.go
}

func (m *PlatformManager) HandleGSJudgeRe(body []byte) {
	var msg uproto.GPlatformRegisterJudgeRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if m.srv.bloodHandleJudgeRe(&msg) { // blood_platform.go
		return
	}
	if m.arenaJudgeRe(&msg) { // platform_arena.go
		return
	}
	m.finishJudge(msg.RegID, msg.Retcode, msg.Roleid, msg.PlatformType, []int32{msg.TID})
}

func (m *PlatformManager) HandleGSRandJudgeRe(body []byte) {
	var msg uproto.GPlatformRandRegisterJudgeRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	tids := msg.TIDs
	if len(tids) == 0 && msg.Retcode == 0 && m.homePlatform(msg.PlatformType) {
		msg.Retcode = errPlatformNoRandom // platform_home.go
	}
	if len(tids) == 0 {
		tids = []int32{0}
	}
	m.finishJudge(msg.RegID, msg.Retcode, msg.Roleid, msg.PlatformType, tids)
}

func (m *PlatformManager) finishJudge(regID, retcode int32, roleID int64, platformType int32, tids []int32) {
	m.mu.Lock()
	pj := m.pendingJudge[regID]
	if pj == nil {
		m.mu.Unlock()
		return
	}
	if retcode != 0 || len(pj.Expected) <= 1 {
		delete(m.pendingJudge, regID)
	} else {
		pj.Passed[roleID] = true
		if len(pj.TIDs) == 0 && len(tids) > 0 && tids[0] != 0 {
			pj.TIDs = append([]int32(nil), tids...)
		}
		if len(pj.Passed) < len(pj.Expected) {
			m.mu.Unlock()
			return
		}
		delete(m.pendingJudge, regID)
		if len(pj.TIDs) > 0 {
			tids = pj.TIDs
		}
	}
	m.mu.Unlock()

	req := pj.Req
	if retcode != 0 {
		m.broadcastRegisterRe(pj.GateSID, uproto.PlatformRegisterRe{
			Retcode:        retcode,
			Roleid:         req.Roleid,
			PlatformType:   req.PlatformType,
			TID:            req.TID,
			PoolID:         req.PoolID,
			TeamID:         req.TeamID,
			ErrRole:        roleID,
			ClusterID:      m.srv.cfg.ClusterID,
			RandomRegister: req.RandomRegister,
			UclientSid:     req.UclientSid,
			MemberList:     req.MemberList,
		}, req.MemberList)
		return
	}
	if m.battleFinishJudge(pj, tids) { // platform_battle.go
		return
	}

	home := m.homePlatform(platformType)
	if home {
		if tids = m.homeRandomPick(tids); len(tids) == 1 && tids[0] == 0 {
			tids = []int32{req.TID}
		}
	}
	members := m.enrichMembers(req, pj.GateSID)
	if home {
		m.mu.Lock()
		m.homePartyLocked(&req, members)
		m.mu.Unlock()
	}
	for _, tid := range tids {
		if tid == 0 {
			tid = req.TID
		}
		qk := queueKey{PlatformType: platformType, TID: tid}
		m.mu.Lock()
		m.addQueueLocked(qk, members)
		m.mu.Unlock()
	}

	reTids := tids[:1]
	if home { // the client knows each dungeon it waits for
		reTids = tids
	}
	for _, tid := range reTids {
		m.broadcastRegisterRe(pj.GateSID, uproto.PlatformRegisterRe{
			Retcode:        0,
			Roleid:         req.Roleid,
			PlatformType:   req.PlatformType,
			TID:            tid,
			PoolID:         req.PoolID,
			TeamID:         req.TeamID,
			ClusterID:      m.srv.cfg.ClusterID,
			RandomRegister: req.RandomRegister,
			UclientSid:     req.UclientSid,
			MemberList:     members,
		}, members)
	}
	if home {
		log.Printf("ctrl[platform] judge ok role=%d type=%d tids=%v members=%d, cross=%v",
			req.Roleid, platformType, tids, len(members), m.srv.CanCross())
		for _, tid := range tids {
			m.tryMatch(queueKey{PlatformType: platformType, TID: tid})
		}
		return
	}

	if !m.srv.cfg.CentralCS {
		canCross := m.srv.CanCross()
		log.Printf("ctrl[platform] judge ok role=%d type=%d tid=%d members=%d -> move_to_cross=%v",
			req.Roleid, platformType, tids[0], len(members), canCross)
		if canCross {
			for _, tid := range tids {
				if tid == 0 {
					tid = req.TID
				}
				_ = m.srv.central.SendProto(uproto.TypePlatformMoveToCross, &uproto.PlatformMoveToCross{
					ClusterID:    m.srv.cfg.ClusterID,
					PlatformType: platformType,
					TID:          tid,
					LeaderID:     req.Roleid,
					TeamID:       req.TeamID,
					MemberList:   members,
				})
			}
		}
		return
	}

	for _, tid := range tids {
		if tid == 0 {
			tid = req.TID
		}
		m.tryMatch(queueKey{PlatformType: platformType, TID: tid})
	}
}

func (m *PlatformManager) broadcastRegisterRe(fallbackGateSID uint32, re uproto.PlatformRegisterRe, members []uproto.PlatformMemberInfo) {
	seen := make(map[int64]bool, len(members)+1)
	var ids []int64
	if re.Roleid > 0 {
		seen[re.Roleid] = true
		ids = append(ids, re.Roleid)
	}
	for _, mem := range members {
		if mem.Roleid > 0 && !seen[mem.Roleid] {
			seen[mem.Roleid] = true
			ids = append(ids, mem.Roleid)
		}
	}
	if len(ids) == 1 && re.TeamID > 0 && m.srv.teams != nil {
		for _, id := range m.srv.teams.MemberIDs(re.TeamID) {
			if id > 0 && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	leaderSent := false
	for _, id := range ids {
		if o, ok := m.srv.roles.GetOnline(id); ok && o.GateSID != 0 {
			r := re
			r.Roleid = id
			r.UclientSid = o.UclientSid
			if _ = m.srv.gates.SendProtoToGate(o.GateSID, uproto.TypePlatformRegisterRe, &r); id == re.Roleid {
				leaderSent = true
			}
		}
	}
	if !leaderSent && fallbackGateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(fallbackGateSID, uproto.TypePlatformRegisterRe, &re)
	}
}

func (m *PlatformManager) enrichMembers(req uproto.PlatformRegister, gateSID uint32) []uproto.PlatformMemberInfo {
	if len(req.MemberList) == 0 {
		mem := uproto.PlatformMemberInfo{
			Roleid:         req.Roleid,
			GateSid:        gateSID,
			UclientSid:     req.UclientSid,
			ClusterID:      m.srv.cfg.ClusterID,
			RandomRegister: req.RandomRegister,
		}
		m.fillMemberMeta(&mem)
		return []uproto.PlatformMemberInfo{mem}
	}
	out := make([]uproto.PlatformMemberInfo, len(req.MemberList))
	for i := range req.MemberList {
		mem := req.MemberList[i]
		if mem.ClusterID == 0 {
			mem.ClusterID = m.srv.cfg.ClusterID
		}
		if mem.Roleid == req.Roleid {
			if mem.GateSid == 0 {
				mem.GateSid = gateSID
			}
			if mem.UclientSid == 0 {
				mem.UclientSid = req.UclientSid
			}
		}
		m.fillMemberMeta(&mem)
		out[i] = mem
	}
	return out
}

func (m *PlatformManager) fillMemberMeta(mem *uproto.PlatformMemberInfo) {
	if online, ok := m.srv.roles.GetOnline(mem.Roleid); ok {
		if len(mem.Accountid) == 0 {
			mem.Accountid = bytes.Clone(online.AccountID)
		}
		if len(mem.Name) == 0 {
			mem.Name = bytes.Clone(online.Name)
		}
		if mem.Level == 0 {
			mem.Level = online.Level
		}
		if mem.Prof == 0 {
			mem.Prof = online.Prof
		}
		if mem.Gender == 0 {
			mem.Gender = online.Gender
		}
		if mem.GateSid == 0 {
			mem.GateSid = online.GateSID
		}
		if mem.UclientSid == 0 {
			mem.UclientSid = online.UclientSid
		}
	} else if c, ok := m.srv.roles.GetCached(mem.Roleid); ok {
		if len(mem.Accountid) == 0 {
			mem.Accountid = bytes.Clone(c.AccountID)
		}
		if len(mem.Name) == 0 {
			mem.Name = bytes.Clone(c.Info.Name)
		}
		if mem.Level == 0 {
			mem.Level = c.Info.Level
		}
		if mem.Prof == 0 {
			mem.Prof = c.Info.Prof
		}
		if mem.Gender == 0 {
			mem.Gender = c.Info.Gender
		}
	}
}

func (m *PlatformManager) HandleMoveToCross(p *PeerConn, body []byte) {
	if !m.srv.cfg.CentralCS {
		return
	}
	var msg uproto.PlatformMoveToCross
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if cid := m.srv.centralHub.ClusterIDForPeer(p); cid > 0 && msg.ClusterID == 0 {
		msg.ClusterID = cid
	}
	for i := range msg.MemberList {
		if msg.MemberList[i].ClusterID == 0 {
			msg.MemberList[i].ClusterID = msg.ClusterID
		}
	}

	log.Printf("ctrl[platform] move_to_cross type=%d tid=%d leader=%d cluster=%d members=%d",
		msg.PlatformType, msg.TID, msg.LeaderID, msg.ClusterID, len(msg.MemberList))

	qk := queueKey{PlatformType: msg.PlatformType, TID: msg.TID}
	m.mu.Lock()
	for _, mem := range msg.MemberList {
		if msg.TeamID > 0 {
			m.memberTeam[mem.Roleid] = memberTeamKey{ClusterID: msg.ClusterID, TeamID: msg.TeamID}
		} else {
			delete(m.memberTeam, mem.Roleid)
		}
	}
	m.addQueueLocked(qk, msg.MemberList)
	m.mu.Unlock()

	if p != nil {
		_ = p.SendProto(uproto.TypePlatformMoveToCrossRe, &uproto.PlatformMoveToCrossRe{
			Retcode:      0,
			ClusterID:    msg.ClusterID,
			PlatformType: msg.PlatformType,
			TID:          msg.TID,
			LeaderID:     msg.LeaderID,
			TeamID:       msg.TeamID,
			MemberList:   msg.MemberList,
		})
	}
	m.tryMatch(qk)
}

func sameParty(teamOf map[int64]memberTeamKey, a, b int64) bool {
	if a == b {
		return true
	}
	ta := teamOf[a]
	return ta.TeamID > 0 && ta == teamOf[b]
}

func (m *PlatformManager) pickQueueUnitsLocked(list []uproto.PlatformMemberInfo, need int) (picked, rem []uproto.PlatformMemberInfo) {
	if len(list) <= need {
		return append([]uproto.PlatformMemberInfo(nil), list...), nil
	}
	type unit struct {
		members []uproto.PlatformMemberInfo
	}
	var units []unit
	byTeam := make(map[memberTeamKey]int)
	for _, mem := range list {
		tk := m.memberTeam[mem.Roleid]
		if tk.TeamID > 0 {
			if idx, ok := byTeam[tk]; ok {
				units[idx].members = append(units[idx].members, mem)
				continue
			}
			byTeam[tk] = len(units)
		}
		units = append(units, unit{members: []uproto.PlatformMemberInfo{mem}})
	}
	pickedSet := make(map[int]bool)
	n := 0
	for i, u := range units {
		if n+len(u.members) <= need {
			pickedSet[i] = true
			picked = append(picked, u.members...)
			n += len(u.members)
			if n == need {
				break
			}
		}
	}
	if n < need {
		return nil, nil
	}
	for i, u := range units {
		if !pickedSet[i] {
			rem = append(rem, u.members...)
		}
	}
	return picked, rem
}

func (m *PlatformManager) tryMatch(qk queueKey) {
	home := m.homePlatform(qk.PlatformType) // platform_home.go
	if !m.srv.cfg.CentralCS && !home {
		return
	}
	canCross := home && m.srv.CanCross()
	var teamLoaded bool
	var teamTmpls map[int32]teamInstTemplate
	var wcfg teamWaitConfig
	if qk.PlatformType == PlatformTypeTeam {
		teamLoaded, teamTmpls, wcfg = m.srv.centralInstMgr().teamTemplates()
	}
	if home {
		if _, ok := teamTmpls[qk.TID]; (teamLoaded && !ok) || (!teamLoaded && canCross) {
			return
		}
	}

	now := m.now()
	m.mu.Lock()
	list := m.queues[qk]
	if home {
		list = m.homeWaitingLocked(qk)
	}
	if len(list) == 0 {
		m.mu.Unlock()
		return
	}

	need := m.matchSize
	if custom, ok := m.matchSizes[qk.PlatformType]; ok && custom > 0 {
		need = custom
	} else if !m.matchSizeSet && qk.PlatformType == PlatformTypeTeam && teamLoaded {
		if tmpl, ok := teamTmpls[qk.TID]; ok {
			need = tmpl.MaxMembers
			if tmpl.NotFullEnter && !canCross && len(list) >= wcfg.MinMember && len(list) <= wcfg.MaxMember && len(list) < need {
				waitStart := m.queueFirstAt[qk]
				if lm := m.lastMatchAt[qk]; lm.After(waitStart) {
					waitStart = lm
				}
				if waitStart.IsZero() {
					waitStart = now
					m.queueFirstAt[qk] = now
				}
				elapsed := now.Sub(waitStart)
				if elapsed >= wcfg.MaxWait {
					need = len(list)
				} else {
					remaining := wcfg.MaxWait - elapsed
					m.stopNotFullTimerLocked(qk)
					m.notFullTimers[qk] = time.AfterFunc(remaining, func() {
						m.tryMatch(qk)
					})
					m.mu.Unlock()
					return
				}
			}
		}
	}
	if need < 1 {
		need = 1
	}
	if len(list) < need {
		m.mu.Unlock()
		return
	}

	picked, rem := m.pickQueueUnitsLocked(list, need)
	if len(picked) == 0 {
		m.mu.Unlock()
		return
	}
	if home {
		rem = m.homeTakeLocked(qk, picked)
	}
	m.lastMatchAt[qk] = now
	if len(rem) == 0 {
		m.queueEmptiedLocked(qk)
	} else {
		m.queues[qk] = rem
		m.queueFirstAt[qk] = now
	}
	teamOf := make(map[int64]memberTeamKey)
	for _, mem := range picked {
		if tk := m.memberTeam[mem.Roleid]; tk.TeamID > 0 {
			teamOf[mem.Roleid] = tk
		}
	}
	waitTeamID := m.nextTeamID.Add(1)
	wt := &platformWaitTeam{
		WaitTeamID:   waitTeamID,
		PlatformType: qk.PlatformType,
		TID:          qk.TID,
		Members:      picked,
		Accepted:     make(map[int64]bool),
		TeamOf:       teamOf,
		Timer: time.AfterFunc(m.waitTeamTimeout(), func() {
			m.onWaitTeamTimeout(waitTeamID)
		}),
	}
	m.waitTeams[waitTeamID] = wt
	for _, mem := range picked {
		m.removeRoleRegLocked(mem.Roleid, qk)
		m.roleWaitTeam[mem.Roleid] = waitTeamID
	}
	m.mu.Unlock()

	log.Printf("ctrl[platform] match type=%d tid=%d wait_team=%d members=%d",
		qk.PlatformType, qk.TID, waitTeamID, len(picked))
	for _, mem := range picked {
		m.sendMemberProto(mem, uproto.TypePlatformTeamInvite, &uproto.PlatformTeamInvite{
			Roleid:       mem.Roleid,
			PlatformType: qk.PlatformType,
			TID:          qk.TID,
			WaitTeamID:   waitTeamID,
			Timeout:      30,
			MemberList:   picked,
			UclientSid:   mem.UclientSid,
		})
	}
}

const (
	platformDeQueueHomeToCross uint8 = 1 // Home -> CentralCS (C++ TeamPlatform::HandleDeQueueNotify)
	platformDeQueueCrossToHome uint8 = 2 // CentralCS -> Home (C++ TeamPlatform::HandleDeQueueNotify)
)

func (m *PlatformManager) sendDeQueueNotify(mem uproto.PlatformMemberInfo, platformType, tid int32) {
	if mem.ClusterID != 0 && mem.ClusterID != m.srv.cfg.ClusterID && m.srv.cfg.CentralCS && m.srv.centralHub != nil {
		m.srv.centralHub.SendToCluster(mem.ClusterID, uproto.TypePlatformDeQueueNotify, &uproto.PlatformDeQueueNotify{
			ClusterID:    mem.ClusterID,
			PlatformType: platformType,
			TID:          tid,
			Roleid:       mem.Roleid,
			Flag:         platformDeQueueCrossToHome,
		})
	}
}

func (m *PlatformManager) onWaitTeamTimeout(waitTeamID int64) {
	m.mu.Lock()
	wt := m.waitTeams[waitTeamID]
	if wt == nil {
		m.mu.Unlock()
		return
	}
	delete(m.waitTeams, waitTeamID)
	qk := queueKey{PlatformType: wt.PlatformType, TID: wt.TID}
	var rejectorID int64
	badRoles := make(map[int64]bool)
	for _, mm := range wt.Members {
		if !wt.Accepted[mm.Roleid] {
			if rejectorID == 0 {
				rejectorID = mm.Roleid
			}
			for _, peer := range wt.Members {
				if sameParty(wt.TeamOf, peer.Roleid, mm.Roleid) {
					badRoles[peer.Roleid] = true
				}
			}
		}
	}
	var requeue, dropped []uproto.PlatformMemberInfo
	for _, mm := range wt.Members {
		delete(m.roleWaitTeam, mm.Roleid)
		if badRoles[mm.Roleid] {
			dropped = append(dropped, mm)
			if len(m.roleRegs[mm.Roleid]) == 0 {
				delete(m.memberTeam, mm.Roleid)
			}
		} else {
			requeue = append(requeue, mm)
		}
	}
	if len(requeue) > 0 {
		m.addQueueLocked(qk, requeue)
	}
	members := append([]uproto.PlatformMemberInfo(nil), wt.Members...)
	m.mu.Unlock()

	log.Printf("ctrl[platform] wait_team=%d timed out (rejector=%d): %d requeued, %d dropped",
		waitTeamID, rejectorID, len(requeue), len(dropped))
	for _, mm := range members {
		m.sendMemberProto(mm, uproto.TypePlatformTeamInviteReject, &uproto.PlatformTeamInviteRejectNotify{
			Roleid:       mm.Roleid,
			RejectorID:   rejectorID,
			PlatformType: wt.PlatformType,
			TID:          wt.TID,
			PoolID:       wt.PoolID,
			WaitTeamID:   waitTeamID,
			GateSid:      mm.GateSid,
			UclientSid:   mm.UclientSid,
		})
	}
	for _, mm := range dropped {
		m.homeDropped(mm, qk)
		m.sendDeQueueNotify(mm, wt.PlatformType, wt.TID)
	}
	if len(requeue) > 0 {
		m.tryMatch(qk)
	}
}

func (m *PlatformManager) abortWaitTeamForRole(roleID int64) {
	if roleID <= 0 {
		return
	}
	m.mu.Lock()
	wtID := m.roleWaitTeam[roleID]
	if wtID == 0 {
		m.mu.Unlock()
		return
	}
	if _, isCrossReg := m.creg.waits[wtID]; isCrossReg {
		m.mu.Unlock()
		return
	}
	wt := m.waitTeams[wtID]
	if wt == nil {
		delete(m.roleWaitTeam, roleID)
		m.mu.Unlock()
		return
	}
	if wt.Timer != nil {
		wt.Timer.Stop()
	}
	delete(m.waitTeams, wtID)
	qk := queueKey{PlatformType: wt.PlatformType, TID: wt.TID}
	var requeue, dropped []uproto.PlatformMemberInfo
	for _, mm := range wt.Members {
		delete(m.roleWaitTeam, mm.Roleid)
		if sameParty(wt.TeamOf, mm.Roleid, roleID) {
			dropped = append(dropped, mm)
			if len(m.roleRegs[mm.Roleid]) == 0 {
				delete(m.memberTeam, mm.Roleid)
			}
		} else {
			requeue = append(requeue, mm)
		}
	}
	if len(requeue) > 0 {
		m.addQueueLocked(qk, requeue)
	}
	members := append([]uproto.PlatformMemberInfo(nil), wt.Members...)
	m.mu.Unlock()

	for _, mm := range members {
		m.sendMemberProto(mm, uproto.TypePlatformTeamInviteReject, &uproto.PlatformTeamInviteRejectNotify{
			Roleid:       mm.Roleid,
			RejectorID:   roleID,
			PlatformType: wt.PlatformType,
			TID:          wt.TID,
			PoolID:       wt.PoolID,
			WaitTeamID:   wt.WaitTeamID,
			GateSid:      mm.GateSid,
			UclientSid:   mm.UclientSid,
		})
	}
	for _, mm := range dropped {
		m.homeDropped(mm, qk)
		m.sendDeQueueNotify(mm, wt.PlatformType, wt.TID)
	}
	if len(requeue) > 0 {
		m.tryMatch(qk)
	}
}

func (m *PlatformManager) sendMemberProto(mem uproto.PlatformMemberInfo, typeID uint32, msg gnetEncoder) {
	if mem.ClusterID != 0 && mem.ClusterID != m.srv.cfg.ClusterID && m.srv.cfg.CentralCS && m.srv.centralHub != nil {
		m.srv.centralHub.SendToCluster(mem.ClusterID, typeID, msg)
		return
	}
	if online, ok := m.srv.roles.GetOnline(mem.Roleid); ok && online.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(online.GateSID, typeID, msg)
		return
	}
	if mem.GateSid != 0 {
		_ = m.srv.gates.SendProtoToGate(mem.GateSid, typeID, msg)
	}
}

func (m *PlatformManager) HandleTeamInviteFromCross(body []byte) {
	var msg uproto.PlatformTeamInvite
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	delivered := 0
	if msg.Roleid > 0 {
		if online, ok := m.srv.roles.GetOnline(msg.Roleid); ok {
			msg.UclientSid = online.UclientSid
			_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlatformTeamInvite, &msg)
			delivered++
		} else if m.srv.CanCross() {
			_ = m.srv.central.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
				Retcode:      127,
				Roleid:       msg.Roleid,
				PlatformType: msg.PlatformType,
				TID:          msg.TID,
				PoolID:       msg.PoolID,
				WaitTeamID:   msg.WaitTeamID,
			})
		}
	} else {
		// Live legacy /data/cross sends one cluster-batched invite with Roleid==0 and targets in MemberList.
		for _, mem := range msg.MemberList {
			if mem.ClusterID != 0 && mem.ClusterID != m.srv.cfg.ClusterID {
				continue
			}
			if online, ok := m.srv.roles.GetOnline(mem.Roleid); ok {
				perRole := msg
				perRole.Roleid = mem.Roleid
				perRole.UclientSid = online.UclientSid
				_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlatformTeamInvite, &perRole)
				delivered++
			} else if m.srv.CanCross() {
				_ = m.srv.central.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
					Retcode:      127,
					Roleid:       mem.Roleid,
					PlatformType: msg.PlatformType,
					TID:          msg.TID,
					PoolID:       msg.PoolID,
					WaitTeamID:   msg.WaitTeamID,
				})
			}
		}
	}
	log.Printf("ctrl[platform] invite from cross tid=%d wait_team=%d msg_role=%d delivered=%d members=%d",
		msg.TID, msg.WaitTeamID, msg.Roleid, delivered, len(msg.MemberList))
}

func (m *PlatformManager) HandleTeamInviteStatusFromCross(body []byte) {
	var msg uproto.PlatformTeamInviteStatusNotify
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.Roleid > 0 {
		if online, ok := m.srv.roles.GetOnline(msg.Roleid); ok {
			msg.GateSid = online.GateSID
			msg.UclientSid = online.UclientSid
			_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlatformTeamInviteStatus, &msg)
		}
		return
	}
	sent := make(map[int64]bool)
	for _, list := range [][]uproto.PlatformMemberInfo{msg.AcceptList, msg.WaitList} {
		for _, mem := range list {
			if sent[mem.Roleid] || (mem.ClusterID != 0 && mem.ClusterID != m.srv.cfg.ClusterID) {
				continue
			}
			sent[mem.Roleid] = true
			if online, ok := m.srv.roles.GetOnline(mem.Roleid); ok {
				perRole := msg
				perRole.Roleid = mem.Roleid
				perRole.GateSid = online.GateSID
				perRole.UclientSid = online.UclientSid
				_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlatformTeamInviteStatus, &perRole)
			}
		}
	}
}

func (m *PlatformManager) HandleTeamInviteRejectFromCross(body []byte) {
	var msg uproto.PlatformTeamInviteRejectNotify
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if online, ok := m.srv.roles.GetOnline(msg.Roleid); ok {
		msg.GateSid = online.GateSID
		msg.UclientSid = online.UclientSid
		_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlatformTeamInviteReject, &msg)
	}
}

func (m *PlatformManager) HandleTeamInviteRe(body []byte) {
	var msg uproto.PlatformTeamInviteRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if m.srv.bloodHandleInviteRe(&msg) { // blood_platform.go
		return
	}
	if m.crossRegInviteReject(&msg) { // central_platform_register.go
		return
	}
	if !m.srv.cfg.CentralCS && !m.homeWaitTeam(msg.WaitTeamID, msg.Roleid) {
		log.Printf("ctrl[platform] invite_re -> cross role=%d ret=%d tid=%d wait_team=%d can_cross=%v",
			msg.Roleid, msg.Retcode, msg.TID, msg.WaitTeamID, m.srv.CanCross())
		if m.srv.CanCross() {
			_ = m.srv.central.SendProto(uproto.TypePlatformTeamInviteRe, &msg)
		}
		return
	}

	m.mu.Lock()
	wt := m.waitTeams[msg.WaitTeamID]
	if wt == nil {
		if wtID := m.roleWaitTeam[msg.Roleid]; wtID != 0 {
			wt = m.waitTeams[wtID]
		}
	}
	if wt == nil {
		m.mu.Unlock()
		return
	}

	if msg.Retcode != 0 {
		members := append([]uproto.PlatformMemberInfo(nil), wt.Members...)
		qk := queueKey{PlatformType: wt.PlatformType, TID: wt.TID}
		if wt.Timer != nil {
			wt.Timer.Stop()
		}
		delete(m.waitTeams, wt.WaitTeamID)
		var requeue, dropped []uproto.PlatformMemberInfo
		for _, mm := range members {
			delete(m.roleWaitTeam, mm.Roleid)
			if sameParty(wt.TeamOf, mm.Roleid, msg.Roleid) {
				dropped = append(dropped, mm)
				if len(m.roleRegs[mm.Roleid]) == 0 {
					delete(m.memberTeam, mm.Roleid)
				}
			} else {
				requeue = append(requeue, mm)
			}
		}
		if len(requeue) > 0 {
			m.addQueueLocked(qk, requeue)
		}
		m.mu.Unlock()

		for _, mm := range members {
			m.sendMemberProto(mm, uproto.TypePlatformTeamInviteReject, &uproto.PlatformTeamInviteRejectNotify{
				Roleid:       mm.Roleid,
				RejectorID:   msg.Roleid,
				PlatformType: wt.PlatformType,
				TID:          wt.TID,
				PoolID:       wt.PoolID,
				WaitTeamID:   wt.WaitTeamID,
				GateSid:      mm.GateSid,
				UclientSid:   mm.UclientSid,
			})
		}
		for _, mm := range dropped {
			m.homeDropped(mm, qk)
			m.sendDeQueueNotify(mm, wt.PlatformType, wt.TID)
		}
		if len(requeue) > 0 {
			m.tryMatch(qk)
		}
		return
	}

	wt.Accepted[msg.Roleid] = true
	var acceptList, waitList []uproto.PlatformMemberInfo
	for _, mm := range wt.Members {
		if wt.Accepted[mm.Roleid] {
			acceptList = append(acceptList, mm)
		} else {
			waitList = append(waitList, mm)
		}
	}
	allAccepted := len(waitList) == 0
	members := append([]uproto.PlatformMemberInfo(nil), wt.Members...)
	if allAccepted {
		if wt.Timer != nil {
			wt.Timer.Stop()
		}
		delete(m.waitTeams, wt.WaitTeamID)
		for _, mm := range members {
			delete(m.roleWaitTeam, mm.Roleid)
			if len(m.roleRegs[mm.Roleid]) == 0 {
				delete(m.memberTeam, mm.Roleid)
			}
		}
	}
	m.mu.Unlock()

	for _, mm := range members {
		m.sendMemberProto(mm, uproto.TypePlatformTeamInviteStatus, &uproto.PlatformTeamInviteStatusNotify{
			Roleid:       mm.Roleid,
			PlatformType: wt.PlatformType,
			TID:          wt.TID,
			PoolID:       wt.PoolID,
			WaitTeamID:   wt.WaitTeamID,
			AcceptList:   acceptList,
			WaitList:     waitList,
			GateSid:      mm.GateSid,
			UclientSid:   mm.UclientSid,
		})
	}

	if allAccepted {
		if m.crossRegHandleAllAccepted(wt.WaitTeamID, members) {
			return
		}
		if m.homePlatform(wt.PlatformType) { // platform_home.go
			m.homeTeamReady(queueKey{PlatformType: wt.PlatformType, TID: wt.TID}, members, wt.TeamOf)
			return
		}
		for _, mm := range members {
			m.sendDeQueueNotify(mm, wt.PlatformType, wt.TID)
		}
		if wt.PlatformType == PlatformTypeTeam {
			go m.srv.centralCreateTeamDungeonInstance(wt.TID, members)
			return
		}
		for _, mm := range members {
			if mm.ClusterID != 0 && mm.ClusterID != m.srv.cfg.ClusterID && m.srv.cross != nil {
				m.srv.cross.InitiateChangeCS(mm.Roleid, 1, wt.PlatformType, mm.ClusterID)
			}
		}
	}
}

func (m *PlatformManager) HandleCancel(p *PeerConn, body []byte) {
	var msg uproto.PlatformCancel
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if m.battleHandleCancel(p, &msg) { // platform_battle.go
		return
	}
	if msg.PlatformType == PlatformTypeBlood && !m.srv.cfg.CentralCS {
		m.srv.bloodRemoveRole(msg.Roleid) // blood_platform.go
	}
	log.Printf("ctrl[platform] cancel role=%d type=%d tid=%d", msg.Roleid, msg.PlatformType, msg.TID)
	cancelIDs := []int64{msg.Roleid}
	if !m.srv.cfg.CentralCS && msg.PlatformType == PlatformTypeTeam && m.srv.teams != nil {
		if tid := m.srv.teams.TeamIDOf(msg.Roleid); tid > 0 {
			seen := map[int64]bool{msg.Roleid: true}
			for _, id := range m.srv.teams.MemberIDs(tid) {
				if id > 0 && !seen[id] {
					seen[id] = true
					cancelIDs = append(cancelIDs, id)
				}
			}
		}
	}
	m.mu.Lock()
	var actuallyCancelled []int64
	left := map[int64][]queueKey{}
	for i, id := range cancelIDs {
		removed := m.removeRoleLocked(id, msg.PlatformType, msg.TID)
		left[id] = append([]queueKey(nil), removed...)
		if i == 0 || len(removed) > 0 {
			actuallyCancelled = append(actuallyCancelled, id)
		}
	}
	m.mu.Unlock()

	if !m.srv.cfg.CentralCS && m.srv.CanCross() {
		for _, id := range actuallyCancelled {
			_ = m.srv.central.SendProto(uproto.TypePlatformDeQueueNotify, &uproto.PlatformDeQueueNotify{
				ClusterID:    m.srv.cfg.ClusterID,
				PlatformType: msg.PlatformType,
				TID:          msg.TID,
				Roleid:       id,
				Flag:         platformDeQueueHomeToCross,
			})
		}
	}
	if m.homePlatform(msg.PlatformType) { // platform_home.go
		for _, id := range cancelIDs {
			m.abortWaitTeamForRole(id)
			if msg.TID == 0 { // a random registration: one answer for each dungeon
				for _, qk := range left[id] {
					m.homeLeft(uproto.PlatformMemberInfo{Roleid: id}, qk, 0, false)
				}
			}
		}
	}
	for i, id := range actuallyCancelled {
		if online, ok := m.srv.roles.GetOnline(id); ok && online.GateSID != 0 {
			_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlatformCancelRe, &uproto.PlatformCancelRe{
				Retcode:      0,
				Roleid:       id,
				PlatformType: msg.PlatformType,
				TID:          msg.TID,
				GateSid:      online.GateSID,
				UclientSid:   online.UclientSid,
			})
		} else if i == 0 && p != nil {
			_ = p.SendProto(uproto.TypePlatformCancelRe, &uproto.PlatformCancelRe{
				Retcode:      0,
				Roleid:       msg.Roleid,
				PlatformType: msg.PlatformType,
				TID:          msg.TID,
				GateSid:      p.sid,
				UclientSid:   msg.UclientSid,
			})
		}
	}
}

// DebugTeamCancel cancels PlatformTypeTeam registration for roleID (and its
// team members on game clusters) and replies with the given reason code
// (original DebugCommand 231 sends 0x87).
func (m *PlatformManager) DebugTeamCancel(roleID int64, tid int32, reason int32) int {
	if m == nil || roleID <= 0 {
		return 0
	}
	cancelIDs := []int64{roleID}
	if !m.srv.cfg.CentralCS && m.srv.teams != nil {
		if teamID := m.srv.teams.TeamIDOf(roleID); teamID > 0 {
			seen := map[int64]bool{roleID: true}
			for _, id := range m.srv.teams.MemberIDs(teamID) {
				if id > 0 && !seen[id] {
					seen[id] = true
					cancelIDs = append(cancelIDs, id)
				}
			}
		}
	}
	m.mu.Lock()
	var actuallyCancelled []int64
	left := map[int64][]queueKey{}
	for i, id := range cancelIDs {
		removed := m.removeRoleLocked(id, PlatformTypeTeam, tid)
		left[id] = append([]queueKey(nil), removed...)
		if i == 0 || len(removed) > 0 {
			actuallyCancelled = append(actuallyCancelled, id)
		}
	}
	m.mu.Unlock()

	if !m.srv.cfg.CentralCS && m.srv.CanCross() {
		for _, id := range actuallyCancelled {
			_ = m.srv.central.SendProto(uproto.TypePlatformDeQueueNotify, &uproto.PlatformDeQueueNotify{
				ClusterID:    m.srv.cfg.ClusterID,
				PlatformType: PlatformTypeTeam,
				TID:          tid,
				Roleid:       id,
				Flag:         platformDeQueueHomeToCross,
			})
		}
	}
	if m.homePlatform(PlatformTypeTeam) {
		for _, id := range cancelIDs {
			m.abortWaitTeamForRole(id)
			if tid == 0 {
				for _, qk := range left[id] {
					m.homeLeft(uproto.PlatformMemberInfo{Roleid: id}, qk, 0, false)
				}
			}
		}
	}
	for _, id := range actuallyCancelled {
		if online, ok := m.srv.roles.GetOnline(id); ok && online.GateSID != 0 {
			_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlatformCancelRe, &uproto.PlatformCancelRe{
				Retcode:      reason,
				Roleid:       id,
				PlatformType: PlatformTypeTeam,
				TID:          tid,
				GateSid:      online.GateSID,
				UclientSid:   online.UclientSid,
			})
		}
	}
	return len(actuallyCancelled)
}

func (m *PlatformManager) HandleCancelByGS(body []byte) {
	var msg uproto.PlatformCancelByGS
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.mu.Lock()
	var removed []queueKey
	if len(msg.TIDs) == 0 {
		removed = m.removeRoleLocked(msg.Roleid, -1, 0)
	} else {
		for _, tid := range msg.TIDs {
			removed = append(removed, m.removeRoleLocked(msg.Roleid, -1, tid)...)
		}
	}
	m.mu.Unlock()

	if online, ok := m.srv.roles.GetOnline(msg.Roleid); ok {
		for _, qk := range removed {
			_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlatformCancelRe, &uproto.PlatformCancelRe{
				Retcode:      0,
				Roleid:       msg.Roleid,
				PlatformType: qk.PlatformType,
				TID:          qk.TID,
				GateSid:      online.GateSID,
				UclientSid:   online.UclientSid,
			})
		}
	}
	if !m.srv.cfg.CentralCS && m.srv.CanCross() {
		for _, qk := range removed {
			_ = m.srv.central.SendProto(uproto.TypePlatformDeQueueNotify, &uproto.PlatformDeQueueNotify{
				ClusterID:    m.srv.cfg.ClusterID,
				PlatformType: qk.PlatformType,
				TID:          qk.TID,
				Roleid:       msg.Roleid,
				Flag:         platformDeQueueHomeToCross,
			})
		}
	}
}

func (m *PlatformManager) HandleRegisterInfo(p *PeerConn, body []byte) {
	var msg uproto.PlatformRegisterInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.mu.Lock()
	keys := m.roleRegs[msg.Roleid]
	var info []uproto.RegisterInfo
	for _, qk := range keys {
		if msg.PlatformType == -1 || msg.PlatformType == qk.PlatformType {
			info = append(info, uproto.RegisterInfo{TID: qk.TID})
		}
	}
	m.mu.Unlock()
	_ = p.SendProto(uproto.TypePlatformRegisterInfoRe, &uproto.PlatformRegisterInfoRe{
		Roleid:       msg.Roleid,
		PlatformType: msg.PlatformType,
		InfoList:     info,
		UclientSid:   msg.UclientSid,
	})
}

// clearEnroll is ClearPlayerAllInstanceEnroll: who goes into an instance, or to
// the central server for one, leaves every other queue. The client empties its
// own list at that moment and the player could not register again.
func (m *PlatformManager) clearEnroll(roleID int64) {
	if !m.srv.cfg.CentralCS {
		m.OnPlayerLogout(roleID, nil)
	}
}

func (m *PlatformManager) OnPlayerLogout(roleID int64, _ []byte) {
	m.battleOnLogout(roleID) // platform_battle.go
	m.srv.bloodRemoveRole(roleID) // blood_platform.go
	m.mu.Lock()
	removed := m.removeRoleLocked(roleID, -1, 0)
	wtID := m.roleWaitTeam[roleID]
	delete(m.roleWaitTeam, roleID)
	m.mu.Unlock()

	if wtID != 0 {
		m.HandleTeamInviteRe(func() []byte {
			return encodeMsgLocal(&uproto.PlatformTeamInviteRe{
				Retcode:    -1,
				Roleid:     roleID,
				WaitTeamID: wtID,
			})
		}())
	}
	if len(removed) > 0 && !m.srv.cfg.CentralCS && m.srv.CanCross() {
		_ = m.srv.central.SendProto(uproto.TypePlatformPlayerLogout, &uproto.PlatformPlayerLogout{
			ClusterID: m.srv.cfg.ClusterID,
			Roleid:    roleID,
		})
	}
}

func (m *PlatformManager) OnTeamDismissedOrLeft(roleID, teamID int64) {
	m.arenaOnTeamGone(teamID) // platform_arena.go
	m.mu.Lock()
	removed := m.removeRoleLocked(roleID, -1, 0)
	m.mu.Unlock()
	for _, qk := range removed {
		if m.homePlatform(qk.PlatformType) { // platform_home.go
			m.homeLeft(uproto.PlatformMemberInfo{Roleid: roleID}, qk, 0, false)
		}
	}
	if len(removed) > 0 && !m.srv.cfg.CentralCS && m.srv.CanCross() {
		for _, qk := range removed {
			_ = m.srv.central.SendProto(uproto.TypePlatformPlayerLeave, &uproto.PlatformPlayerLeave{
				ClusterID:    m.srv.cfg.ClusterID,
				PlatformType: qk.PlatformType,
				TID:          qk.TID,
				Roleid:       roleID,
			})
		}
	}
}

func (m *PlatformManager) removeRoleAndPartyOnCross(roleID int64, platformType, tid int32, notifyPeers bool) {
	m.mu.Lock()
	m.removeRoleLocked(roleID, platformType, tid)
	var peerDrops []struct {
		mem uproto.PlatformMemberInfo
		qk  queueKey
	}
	if m.srv.cfg.CentralCS {
		tk := m.memberTeam[roleID]
		delete(m.memberTeam, roleID)
		if tk.TeamID > 0 {
			for qk, list := range m.queues {
				if (platformType >= 0 && qk.PlatformType != platformType) || (tid > 0 && qk.TID != tid) {
					continue
				}
				for _, mem := range list {
					if mem.Roleid != roleID && m.memberTeam[mem.Roleid] == tk {
						peerDrops = append(peerDrops, struct {
							mem uproto.PlatformMemberInfo
							qk  queueKey
						}{mem: mem, qk: qk})
					}
				}
			}
			for _, pd := range peerDrops {
				m.removeRoleLocked(pd.mem.Roleid, pd.qk.PlatformType, pd.qk.TID)
				if len(m.roleRegs[pd.mem.Roleid]) == 0 {
					delete(m.memberTeam, pd.mem.Roleid)
				}
			}
		}
	}
	m.mu.Unlock()
	if notifyPeers {
		for _, pd := range peerDrops {
			m.sendDeQueueNotify(pd.mem, pd.qk.PlatformType, pd.qk.TID)
		}
	}
	m.abortWaitTeamForRole(roleID)
}

func (m *PlatformManager) HandleDeQueueNotify(body []byte) {
	var msg uproto.PlatformDeQueueNotify
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.battleOnDequeue(msg.Roleid, msg.PlatformType, msg.TID)
	m.removeRoleAndPartyOnCross(msg.Roleid, msg.PlatformType, msg.TID, false)
}

func (m *PlatformManager) HandlePlayerLogout(body []byte) {
	var msg uproto.PlatformPlayerLogout
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.removeRoleAndPartyOnCross(msg.Roleid, -1, 0, true)
	m.crossRegPlayerLogout(&msg) // central_platform_register.go
}

func (m *PlatformManager) HandlePlayerLeave(body []byte) {
	var msg uproto.PlatformPlayerLeave
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.removeRoleAndPartyOnCross(msg.Roleid, msg.PlatformType, msg.TID, true)
	m.crossRegPlayerLeave(&msg) // central_platform_register.go
}

func (m *PlatformManager) HandleTeamDisband(body []byte) {
	var msg uproto.PlatformTeamDisband
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.crossRegTeamDisband(&msg) // central_platform_register.go
	m.mu.Lock()
	if wt := m.waitTeams[msg.TeamID]; wt != nil {
		if wt.Timer != nil {
			wt.Timer.Stop()
		}
		for _, mm := range wt.Members {
			delete(m.roleWaitTeam, mm.Roleid)
		}
		delete(m.waitTeams, msg.TeamID)
	}
	m.mu.Unlock()
}

func (m *PlatformManager) HandleTeamCancelRe(body []byte) {
	var msg uproto.PlatformTeamCancelRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.mu.Lock()
	if wt := m.waitTeams[msg.TeamID]; wt != nil {
		if wt.Timer != nil {
			wt.Timer.Stop()
		}
		for _, mm := range wt.Members {
			delete(m.roleWaitTeam, mm.Roleid)
		}
		delete(m.waitTeams, msg.TeamID)
	}
	m.mu.Unlock()
}

// --- CampManager (1101..1133 Local & Cross-Server Camp State) ---

const campEpoch int64 = 1494799200

var defaultCampIDs = [...]uint8{1, 2}

type campBattleState struct {
	Status int32
	LineID int32
	InstID int32
}

type campPendingJoin struct {
	RoleID     int64
	UclientSID uint32
	LeagueID   int64
	CampID     uint8
}

type CampManager struct {
	srv *Server

	mu             sync.RWMutex
	camps          map[uint8]uproto.CentralCampInfo
	localCamps     map[uint8]uproto.CampInfo
	leagueCamp     map[int64]uint8
	roleCamp       map[int64]uint8
	roleScores     map[int64]int32
	pendingJoin    map[int64]campPendingJoin
	battleStates   map[int32]campBattleState
	clearedRewards map[int64]int64
	loaded         bool
	weekOffset     atomic.Int32
}

func newCampManager(srv *Server) *CampManager {
	cm := &CampManager{
		srv:            srv,
		camps:          make(map[uint8]uproto.CentralCampInfo),
		localCamps:     make(map[uint8]uproto.CampInfo),
		leagueCamp:     make(map[int64]uint8),
		roleCamp:       make(map[int64]uint8),
		roleScores:     make(map[int64]int32),
		pendingJoin:    make(map[int64]campPendingJoin),
		battleStates:   make(map[int32]campBattleState),
		clearedRewards: make(map[int64]int64),
	}
	cm.mu.Lock()
	cm.ensureDefaultCampsLocked()
	cm.mu.Unlock()
	return cm
}

func (c *CampManager) ensureDefaultCampsLocked() {
	nowSec := int32(time.Now().Unix())
	for _, cid := range defaultCampIDs {
		if _, ok := c.localCamps[cid]; !ok {
			c.localCamps[cid] = uproto.CampInfo{CampId: cid, UpdateTime: nowSec}
		}
	}
}

func cloneCampInfo(src uproto.CampInfo) uproto.CampInfo {
	cp := src
	cp.Leagues = append([]int64(nil), src.Leagues...)
	cp.Roles = append([]int64(nil), src.Roles...)
	return cp
}

// LoadFromDB loads local camp records via DBGetAllCampInfo (1102) and, on CentralCS,
// central camp records via DBGetAllCentralCampInfo (1124).
func (c *CampManager) LoadFromDB() {
	if c == nil || c.srv == nil || c.srv.db == nil {
		return
	}
	if resBytes, err := c.srv.db.CallRPCSync(uproto.TypeDBGetAllCampInfo, &uproto.DBGetAllCampInfoReq{}, 10*time.Second); err == nil {
		var res uproto.DBGetAllCampInfoRes
		if decodeProto(resBytes, &res) == nil && res.Retcode == 0 {
			c.mu.Lock()
			for _, info := range res.CampInfos {
				c.localCamps[info.CampId] = cloneCampInfo(info)
				for _, lid := range info.Leagues {
					c.leagueCamp[lid] = info.CampId
				}
				for _, rid := range info.Roles {
					c.roleCamp[rid] = info.CampId
				}
			}
			c.ensureDefaultCampsLocked()
			c.loaded = true
			c.mu.Unlock()
		}
	}

	if !c.srv.cfg.CentralCS {
		return
	}
	resBytes, err := c.srv.db.CallRPCSync(uproto.TypeDBGetAllCentralCampInfo, &uproto.DBGetAllCentralCampInfoReq{}, 10*time.Second)
	if err != nil {
		return
	}
	var res uproto.DBGetAllCentralCampInfoRes
	if decodeProto(resBytes, &res) != nil || res.Retcode != 0 {
		return
	}
	c.mu.Lock()
	for _, info := range res.CampInfos {
		c.mirrorCentralInfoLocked(info)
	}
	c.ensureDefaultCampsLocked()
	c.loaded = true
	c.mu.Unlock()
}

// CampsLoaded returns the number of loaded camps tracked in memory.
func (c *CampManager) CampsLoaded() int {
	c.mu.RLock()
	n := len(c.localCamps)
	if len(c.camps) > n {
		n = len(c.camps)
	}
	c.mu.RUnlock()
	return n
}

// SetWeekOffset sets the debug camp week offset (DebugCommand 1003).
func (c *CampManager) SetWeekOffset(n int32) {
	if c == nil {
		return
	}
	c.weekOffset.Store(n)
}

// WeekOffset returns the debug camp week offset.
func (c *CampManager) WeekOffset() int32 {
	if c == nil {
		return 0
	}
	return c.weekOffset.Load()
}

// EndWeek returns the 1-based camp season week index relative to the legacy camp epoch.
func (c *CampManager) EndWeek() int32 {
	base := int32(1)
	if now := time.Now().Unix(); now > campEpoch {
		base = int32((now-campEpoch)/(7*86400)) + 1
	}
	w := base + c.weekOffset.Load()
	if w < 1 {
		w = 1
	}
	return w
}

// DebugJoinCamp forces roleID's league into campID without level, permission,
// or already-joined checks (DebugCommand 1002).
func (c *CampManager) DebugJoinCamp(roleID int64, campID uint8) error {
	if c == nil {
		return fmt.Errorf("camp manager unavailable")
	}
	if campID != 1 && campID != 2 {
		return fmt.Errorf("invalid camp id %d (want 1 or 2)", campID)
	}
	if c.srv == nil || c.srv.leagues == nil {
		return fmt.Errorf("league manager unavailable")
	}
	lid := c.srv.leagues.LeagueIDForRole(roleID)
	if lid <= 0 {
		return fmt.Errorf("role %d is not in a league", roleID)
	}
	li, ok := c.srv.leagues.Get(lid)
	if !ok {
		return fmt.Errorf("league %d not found", lid)
	}
	var usid uint32
	if online, ok := c.srv.roles.GetOnline(roleID); ok {
		usid = online.UclientSid
	}
	if !c.srv.cfg.CentralCS && c.srv.CanCross() && c.srv.central != nil {
		c.mu.Lock()
		c.pendingJoin[roleID] = campPendingJoin{
			RoleID:     roleID,
			UclientSID: usid,
			LeagueID:   lid,
			CampID:     campID,
		}
		c.mu.Unlock()
		_ = c.srv.central.SendProto(uproto.TypeJoinCampToCentral, &uproto.JoinCampToCentral{
			Roleid:    roleID,
			ClusterID: c.srv.cfg.ClusterID,
			CampID:    campID,
			Boom:      c.leagueBoom(li),
			LeagueID:  lid,
		})
		return nil
	}
	c.completeLeagueJoin(nil, roleID, usid, li, campID, nil)
	return nil
}

// AddFreeRole assigns a free role directly to campID (1 or 2), removing it
// from the opposite camp if present (DebugCommand 1006).
func (c *CampManager) AddFreeRole(campID uint8, roleID int64) error {
	if c == nil {
		return fmt.Errorf("camp manager unavailable")
	}
	if (campID != 1 && campID != 2) || roleID <= 0 {
		return fmt.Errorf("invalid camp %d or role %d", campID, roleID)
	}
	other := uint8(1)
	if campID == 1 {
		other = 2
	}
	nowSec := int32(time.Now().Unix())
	c.mu.Lock()
	c.ensureDefaultCampsLocked()
	if oc, ok := c.localCamps[other]; ok && len(oc.Roles) > 0 {
		kept := oc.Roles[:0]
		for _, rid := range oc.Roles {
			if rid != roleID {
				kept = append(kept, rid)
			}
		}
		oc.Roles = kept
		oc.UpdateTime = nowSec
		c.localCamps[other] = oc
	}
	c.roleCamp[roleID] = campID
	local := c.localCamps[campID]
	local.CampId = campID
	if !containsI64(local.Roles, roleID) {
		local.Roles = append(local.Roles, roleID)
	}
	local.UpdateTime = nowSec
	c.localCamps[campID] = local
	localCopy := cloneCampInfo(local)
	c.mu.Unlock()

	if c.srv != nil && c.srv.db != nil {
		_, _ = c.srv.db.CallRPCSync(uproto.TypeDBImmUpdateCamp, &uproto.DBImmUpdateCampReq{
			Roleid:   roleID,
			CampInfo: localCopy,
		}, 5*time.Second)
	}
	c.DoCampSync(roleID)
	return nil
}

// CampScores returns current camp scores sorted by CampID.
func (c *CampManager) CampScores() []uproto.CampScoreInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]uproto.CampScoreInfo, 0, len(c.localCamps))
	for _, ci := range c.localCamps {
		out = append(out, uproto.CampScoreInfo{
			CampID:     ci.CampId,
			CampScore:  ci.CampScore,
			WoodScore:  ci.WoodScore,
			MineScore:  ci.MineScore,
			FruitScore: ci.FruitScore,
			Boom:       ci.Boom,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CampID < out[j].CampID })
	return out
}

func (c *CampManager) snapshotInfos() []uproto.CentralCampInfo {
	c.mu.RLock()
	out := make([]uproto.CentralCampInfo, 0, len(c.camps))
	for _, info := range c.camps {
		out = append(out, info)
	}
	c.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CampId < out[j].CampId })
	return out
}

func (c *CampManager) mirrorCentralInfoLocked(info uproto.CentralCampInfo) {
	c.camps[info.CampId] = info
	local := c.localCamps[info.CampId]
	local.CampId = info.CampId
	local.CampScore = info.CampScore
	local.WoodScore = info.WoodScore
	local.MineScore = info.MineScore
	local.FruitScore = info.FruitScore
	local.Boom = info.Boom
	local.UpdateTime = info.UpdateTime
	c.localCamps[info.CampId] = local
}

func (c *CampManager) HandleInitCentralCampInfo(p *PeerConn, body []byte) {
	var msg uproto.InitCentralCampInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if p == nil {
		return
	}
	_ = p.SendProto(uproto.TypeInitCentralCampInfoRe, &uproto.InitCentralCampInfoRe{
		CampInfos:   c.snapshotInfos(),
		NeedClearDB: 0,
	})
}

func (c *CampManager) HandleInitCentralCampInfoRe(body []byte) {
	var msg uproto.InitCentralCampInfoRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	c.mu.Lock()
	if msg.NeedClearDB != 0 {
		clear(c.camps)
	}
	for _, info := range msg.CampInfos {
		c.mirrorCentralInfoLocked(info)
	}
	c.ensureDefaultCampsLocked()
	c.mu.Unlock()
	if msg.NeedClearDB != 0 && c.srv.db != nil {
		_, _ = c.srv.db.CallRPCSync(uproto.TypeDBClearCentralCampInfo, &uproto.DBClearCentralCampInfoReq{}, 5*time.Second)
	}
}

func (c *CampManager) HandleSyncCentralCampInfo(body []byte) {
	var msg uproto.SyncCentralCampInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	c.mu.Lock()
	for _, info := range msg.CampInfos {
		c.mirrorCentralInfoLocked(info)
	}
	c.mu.Unlock()
}

// GetCampID resolves roleID's current camp (1 or 2, or 0 if unaffiliated).
func (c *CampManager) GetCampID(roleID int64) uint8 {
	if roleID <= 0 {
		return 0
	}
	if c.srv != nil && c.srv.cfg.CentralCS && c.srv.campInst != nil {
		if cid := c.srv.campInst.getCampID(roleID); cid > 0 {
			return uint8(cid)
		}
	}
	if c.srv != nil && c.srv.leagues != nil {
		if lid := c.srv.leagues.LeagueIDForRole(roleID); lid > 0 {
			if li, ok := c.srv.leagues.Get(lid); ok && li.CampId > 0 {
				return li.CampId
			}
			c.mu.RLock()
			cid := c.leagueCamp[lid]
			c.mu.RUnlock()
			if cid > 0 {
				return cid
			}
		}
	}
	c.mu.RLock()
	cid := c.roleCamp[roleID]
	c.mu.RUnlock()
	return cid
}

// DoCampSync pushes CampSync (1106) to roleID's current GS line if online.
func (c *CampManager) DoCampSync(roleID int64) {
	if c == nil || c.srv == nil || c.srv.roles == nil || c.srv.lines == nil || roleID <= 0 {
		return
	}
	online, ok := c.srv.roles.GetOnline(roleID)
	if !ok || online.LineID <= 0 {
		return
	}
	campID := c.GetCampID(roleID)
	if c.srv.cfg.CentralCS && campID == 0 {
		return
	}
	_ = c.srv.lines.SendProtoToLine(online.LineID, uproto.TypeCampSync, &uproto.CampSync{
		Roleid:    roleID,
		CampID:    campID,
		NeedClear: false,
	})
}

func (c *CampManager) sendToPlayerGateOrPeer(p *PeerConn, roleID int64, typeID uint32, msg gnetEncoder) {
	if c.srv != nil && c.srv.roles != nil && c.srv.gates != nil {
		if online, ok := c.srv.roles.GetOnline(roleID); ok && online.GateSID != 0 {
			_ = c.srv.gates.SendProtoToGate(online.GateSID, typeID, msg)
			return
		}
	}
	if p != nil {
		_ = p.SendProto(typeID, msg)
	}
}

// HandleGSyncCampInfo handles GS GSyncCampInfo (1113) by pushing CampSync back to GS.
func (c *CampManager) HandleGSyncCampInfo(body []byte) {
	var msg uproto.GSyncCampInfo
	if decodeProto(body, &msg) != nil {
		return
	}
	c.DoCampSync(msg.Roleid)
}

// HandleGetAllCampInfo handles Gate GetAllCampInfo (1107) -> GetAllCampInfo_Re (1108).
func (c *CampManager) HandleGetAllCampInfo(p *PeerConn, body []byte) {
	var msg uproto.GetAllCampInfo
	if decodeProto(body, &msg) != nil {
		return
	}
	usid := msg.UclientSid
	if usid == 0 && c.srv != nil && c.srv.roles != nil {
		if online, ok := c.srv.roles.GetOnline(msg.Roleid); ok {
			usid = online.UclientSid
		}
	}
	scores := c.CampScores()
	var b1, b2 uint32
	for _, sc := range scores {
		switch sc.CampID {
		case 1:
			b1 = sc.Boom
		case 2:
			b2 = sc.Boom
		}
	}
	norm1, norm2 := uint32(50), uint32(50)
	if total := b1 + b2; total > 0 {
		norm1 = (b1 * 100) / total
		norm2 = 100 - norm1
	}
	c.sendToPlayerGateOrPeer(p, msg.Roleid, uproto.TypeGetAllCampInfoRe, &uproto.GetAllCampInfoRe{
		Roleid:     msg.Roleid,
		UclientSid: usid,
		CampBoomInfos: []uproto.CampBoomInfo{
			{CampID: 1, Boom: norm1},
			{CampID: 2, Boom: norm2},
		},
	})
}

// HandleGGetCampInfo handles GS GGetCampInfo (1110) -> GetCampInfo_Re (1101) to client gate.
func (c *CampManager) HandleGGetCampInfo(p *PeerConn, body []byte) {
	var msg uproto.GGetCampInfo
	if decodeProto(body, &msg) != nil {
		return
	}
	var usid uint32
	if c.srv != nil && c.srv.roles != nil {
		if online, ok := c.srv.roles.GetOnline(msg.Roleid); ok {
			usid = online.UclientSid
		}
	}
	rewardLevel := uint8(0)
	if c.GetCampID(msg.Roleid) != 0 {
		rewardLevel = 1
	}
	c.sendToPlayerGateOrPeer(p, msg.Roleid, uproto.TypeGetCampInfoRe, &uproto.GetCampInfoRe{
		Roleid:     msg.Roleid,
		UclientSid: usid,
		CampScores: c.CampScores(),
		CampRewards: uproto.CampRewards{
			RewardLevel:  rewardLevel,
			RewardsState: msg.RewardsState,
		},
		EndWeek: c.EndWeek(),
	})
}

func hasCampJoinPermission(li uproto.LeagueInfo, roleID int64) bool {
	if li.ChairmanId == roleID {
		return true
	}
	for _, m := range li.Members {
		if m.Roleid == roleID && m.Caste >= leagueCasteVice {
			return true
		}
	}
	return false
}

// HandleJoinCamp handles Gate JoinCamp (1103) -> JoinCamp_Re (1104).
func (c *CampManager) HandleJoinCamp(p *PeerConn, body []byte) {
	var msg uproto.JoinCamp
	if decodeProto(body, &msg) != nil {
		return
	}
	online, ok := c.srv.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	usid := msg.UclientSid
	if usid == 0 {
		usid = online.UclientSid
	}
	log.Printf("ctrl[camp] JoinCamp role=%d camp=%d", msg.Roleid, msg.CampID)
	sendErr := func(rc uint32) {
		log.Printf("ctrl[camp] JoinCamp role=%d camp=%d refused rc=%d", msg.Roleid, msg.CampID, int32(rc))
		c.sendToPlayerGateOrPeer(p, msg.Roleid, uproto.TypeJoinCampRe, &uproto.JoinCampRe{
			Retcode:    rc,
			Roleid:     msg.Roleid,
			UclientSid: usid,
			CampScores: c.CampScores(),
		})
	}
	if msg.CampID != 1 && msg.CampID != 2 {
		sendErr(^uint32(0))
		return
	}
	if c.srv.leagues == nil {
		sendErr(uint32(uproto.ErrCampNotInLeague))
		return
	}
	lid := c.srv.leagues.LeagueIDForRole(msg.Roleid)
	if lid <= 0 {
		sendErr(uint32(uproto.ErrCampNotInLeague))
		return
	}
	li, ok := c.srv.leagues.Get(lid)
	if !ok {
		sendErr(uint32(uproto.ErrCampNotInLeague))
		return
	}
	if !hasCampJoinPermission(li, msg.Roleid) {
		sendErr(uint32(uproto.ErrCampNoPermission))
		return
	}
	if online.Level < 50 { // JoinCamp::Handle: role level > 49, else 0x217
		sendErr(0x217)
		return
	}
	c.mu.RLock()
	cachedCamp := c.leagueCamp[lid]
	c.mu.RUnlock()
	if li.CampId != 0 || cachedCamp != 0 {
		sendErr(uint32(uproto.ErrCampAlreadyJoined))
		return
	}

	if !c.srv.cfg.CentralCS && c.srv.CanCross() && c.srv.central != nil {
		c.mu.Lock()
		c.pendingJoin[msg.Roleid] = campPendingJoin{
			RoleID:     msg.Roleid,
			UclientSID: usid,
			LeagueID:   lid,
			CampID:     msg.CampID,
		}
		c.mu.Unlock()
		_ = c.srv.central.SendProto(uproto.TypeJoinCampToCentral, &uproto.JoinCampToCentral{
			Roleid:    msg.Roleid,
			ClusterID: c.srv.cfg.ClusterID,
			CampID:    msg.CampID,
			Boom:      c.leagueBoom(li), // camp_enter.go: League::GetBoom
			LeagueID:  lid,
		})
		return
	}

	c.completeLeagueJoin(p, msg.Roleid, usid, li, msg.CampID, nil)
}

func containsI64(slice []int64, target int64) bool {
	for _, v := range slice {
		if v == target {
			return true
		}
	}
	return false
}

func (c *CampManager) completeLeagueJoin(p *PeerConn, roleID int64, usid uint32, li uproto.LeagueInfo, campID uint8, syncedScores []uproto.CampScoreInfo) {
	if rc := c.srv.leagues.PersistCampID(c.srv, roleID, li.LeagueId, usid, campID); rc != uint32(uproto.ErrSuccess) {
		c.sendToPlayerGateOrPeer(p, roleID, uproto.TypeJoinCampRe, &uproto.JoinCampRe{
			Retcode:    rc,
			Roleid:     roleID,
			UclientSid: usid,
			CampScores: c.CampScores(),
		})
		return
	}

	log.Printf("ctrl[camp] league %d joined camp %d (role=%d)", li.LeagueId, campID, roleID)
	nowSec := int32(time.Now().Unix())
	c.mu.Lock()
	c.leagueCamp[li.LeagueId] = campID
	local := c.localCamps[campID]
	local.CampId = campID
	if !containsI64(local.Leagues, li.LeagueId) {
		local.Leagues = append(local.Leagues, li.LeagueId)
	}
	for _, m := range li.Members {
		c.roleCamp[m.Roleid] = campID
		if !containsI64(local.Roles, m.Roleid) {
			local.Roles = append(local.Roles, m.Roleid)
		}
	}
	if len(syncedScores) > 0 {
		for _, sc := range syncedScores {
			ci := c.camps[sc.CampID]
			ci.CampId = sc.CampID
			ci.CampScore = sc.CampScore
			ci.WoodScore = sc.WoodScore
			ci.MineScore = sc.MineScore
			ci.FruitScore = sc.FruitScore
			ci.Boom = sc.Boom
			ci.UpdateTime = nowSec
			c.camps[sc.CampID] = ci

			loc := c.localCamps[sc.CampID]
			loc.CampId = sc.CampID
			loc.CampScore = sc.CampScore
			loc.WoodScore = sc.WoodScore
			loc.MineScore = sc.MineScore
			loc.FruitScore = sc.FruitScore
			loc.Boom = sc.Boom
			loc.UpdateTime = nowSec
			c.localCamps[sc.CampID] = loc
		}
		local = c.localCamps[campID]
	} else {
		local.CampScore++
		local.Boom += uint32(len(li.Members))
		local.UpdateTime = nowSec
		c.localCamps[campID] = local
		if c.srv.cfg.CentralCS {
			ci := c.camps[campID]
			ci.CampId = campID
			ci.CampScore = local.CampScore
			ci.Boom = local.Boom
			ci.UpdateTime = nowSec
			c.camps[campID] = ci
		}
	}
	localCopy := cloneCampInfo(local)
	centralCopy := c.camps[campID]
	c.mu.Unlock()

	if c.srv.db != nil {
		_, _ = c.srv.db.CallRPCSync(uproto.TypeDBImmUpdateCamp, &uproto.DBImmUpdateCampReq{
			Roleid:     roleID,
			UclientSid: usid,
			CampInfo:   localCopy,
		}, 5*time.Second)
		if c.srv.cfg.CentralCS {
			_, _ = c.srv.db.CallRPCSync(uproto.TypeDBImmUpdateCentralCamp, &uproto.DBImmUpdateCentralCampReq{Info: centralCopy}, 5*time.Second)
		}
	}

	for _, m := range li.Members {
		c.DoCampSync(m.Roleid)
	}
	scores := c.CampScores()
	if c.srv.lines != nil {
		c.srv.lines.BroadcastProto(uproto.TypeAllCampScoreSync, &uproto.AllCampScoreSync{CampScores: scores}, 0)
	}
	c.sendToPlayerGateOrPeer(p, roleID, uproto.TypeJoinCampRe, &uproto.JoinCampRe{
		Retcode:    uint32(uproto.ErrSuccess),
		Roleid:     roleID,
		UclientSid: usid,
		CampScores: scores,
		Rewards:    uproto.CampRewards{RewardLevel: 1},
	})
}

func (c *CampManager) HandleJoinCampToCentral(p *PeerConn, body []byte) {
	var msg uproto.JoinCampToCentral
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if !c.srv.cfg.CentralCS {
		if msg.ClusterID == 0 {
			msg.ClusterID = c.srv.cfg.ClusterID
		}
		if c.srv.CanCross() {
			_ = c.srv.central.SendProto(uproto.TypeJoinCampToCentral, &msg)
		} else if p != nil {
			_ = p.SendProto(uproto.TypeJoinCampToCentralRe, &uproto.JoinCampToCentralRe{
				Roleid:  msg.Roleid,
				Retcode: -1,
				CampID:  msg.CampID,
			})
		}
		return
	}

	nowSec := int32(time.Now().Unix())
	c.mu.Lock()
	info := c.camps[msg.CampID]
	info.CampId = msg.CampID
	if msg.Boom > 0 {
		info.Boom += uint32(msg.Boom)
	}
	info.CampScore++
	info.UpdateTime = nowSec
	c.mirrorCentralInfoLocked(info)
	all := make([]uproto.CentralCampInfo, 0, len(c.camps))
	scores := make([]uproto.CampScoreInfo, 0, len(c.camps))
	for _, ci := range c.camps {
		all = append(all, ci)
		scores = append(scores, uproto.CampScoreInfo{
			CampID:     ci.CampId,
			CampScore:  ci.CampScore,
			WoodScore:  ci.WoodScore,
			MineScore:  ci.MineScore,
			FruitScore: ci.FruitScore,
			Boom:       ci.Boom,
		})
	}
	c.mu.Unlock()
	sort.Slice(scores, func(i, j int) bool { return scores[i].CampID < scores[j].CampID })

	if c.srv.db != nil {
		_, _ = c.srv.db.CallRPCSync(uproto.TypeDBImmUpdateCentralCamp, &uproto.DBImmUpdateCentralCampReq{Info: info}, 5*time.Second)
	}

	re := &uproto.JoinCampToCentralRe{
		Roleid:     msg.Roleid,
		Retcode:    0,
		CampID:     msg.CampID,
		CampScores: scores,
	}
	if p != nil {
		_ = p.SendProto(uproto.TypeJoinCampToCentralRe, re)
	}
	if c.srv.centralHub != nil {
		c.srv.centralHub.BroadcastClusters(uproto.TypeSyncCentralCampInfo, &uproto.SyncCentralCampInfo{CampInfos: all})
	}
}

func (c *CampManager) HandleJoinCampToCentralRe(body []byte) {
	var msg uproto.JoinCampToCentralRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	log.Printf("ctrl[camp] JoinCampToCentral_Re role=%d camp=%d rc=%d scores=%+v", msg.Roleid, msg.CampID, msg.Retcode, msg.CampScores)
	c.mu.Lock()
	pending, hasPending := c.pendingJoin[msg.Roleid]
	if hasPending {
		delete(c.pendingJoin, msg.Roleid)
	}
	c.mu.Unlock()

	// Not forwarded to GS lines: gs has no JoinCampToCentral_Re stub and drops its
	// ctrl link (status 0x50000) on an unknown protocol, which kicked every player
	// of that line. The original JoinCampToCentral_Re::Handle answers only the gate.

	if hasPending {
		if msg.Retcode != 0 {
			c.sendToPlayerGateOrPeer(nil, pending.RoleID, uproto.TypeJoinCampRe, &uproto.JoinCampRe{
				Retcode:    uint32(msg.Retcode), // the central's code, as JoinCampToCentral_Re::Handle
				Roleid:     pending.RoleID,
				UclientSid: pending.UclientSID,
				CampScores: c.CampScores(),
			})
			return
		}
		if li, ok := c.srv.leagues.Get(pending.LeagueID); ok {
			c.completeLeagueJoin(nil, pending.RoleID, pending.UclientSID, li, pending.CampID, msg.CampScores)
		}
	}
}

// HandleGAddCampRes processes GS resource/score increments (1109), persists to DB, and syncs all lines.
func (c *CampManager) HandleGAddCampRes(body []byte) {
	var msg uproto.GAddCampRes
	if decodeProto(body, &msg) != nil || msg.ResNum <= 0 {
		return
	}
	campID := msg.CampID
	if campID == 0 {
		campID = c.GetCampID(msg.Roleid)
	}
	if campID != 1 && campID != 2 {
		return
	}
	add := uint32(msg.ResNum)
	nowSec := int32(time.Now().Unix())

	c.mu.Lock()
	local := c.localCamps[campID]
	local.CampId = campID
	switch msg.ResType {
	case 1:
		local.CampScore += add
	case 2:
		local.WoodScore += add
	case 3:
		local.MineScore += add
	case 4:
		local.FruitScore += add
	default:
		local.CampScore += add
	}
	local.UpdateTime = nowSec
	c.localCamps[campID] = local
	if msg.Roleid > 0 {
		c.roleScores[msg.Roleid] += msg.ResNum
	}
	var centralCopy uproto.CentralCampInfo
	updateCentral := c.srv.cfg.CentralCS
	if _, exists := c.camps[campID]; exists || updateCentral {
		ci := c.camps[campID]
		ci.CampId = campID
		ci.CampScore = local.CampScore
		ci.WoodScore = local.WoodScore
		ci.MineScore = local.MineScore
		ci.FruitScore = local.FruitScore
		ci.Boom = local.Boom
		ci.UpdateTime = nowSec
		c.camps[campID] = ci
		centralCopy = ci
	}
	localCopy := cloneCampInfo(local)
	c.mu.Unlock()

	if c.srv.db != nil {
		_, _ = c.srv.db.CallRPCSync(uproto.TypeDBImmUpdateCamp, &uproto.DBImmUpdateCampReq{
			Roleid:   msg.Roleid,
			CampInfo: localCopy,
		}, 5*time.Second)
		if updateCentral {
			_, _ = c.srv.db.CallRPCSync(uproto.TypeDBImmUpdateCentralCamp, &uproto.DBImmUpdateCentralCampReq{Info: centralCopy}, 5*time.Second)
		}
	}

	scores := c.CampScores()
	if c.srv.lines != nil {
		c.srv.lines.BroadcastProto(uproto.TypeAllCampScoreSync, &uproto.AllCampScoreSync{CampScores: scores}, 0)
	}
	if updateCentral && c.srv.centralHub != nil {
		c.srv.centralHub.BroadcastClusters(uproto.TypeSyncCentralCampInfo, &uproto.SyncCentralCampInfo{CampInfos: c.snapshotInfos()})
	}
}

// HandleGGetAllCampScore answers GS GGetAllCampScore (1122) with AllCampScoreSync (1123).
func (c *CampManager) HandleGGetAllCampScore(p *PeerConn, body []byte) {
	var msg uproto.GGetAllCampScore
	if decodeProto(body, &msg) != nil {
		return
	}
	syncMsg := &uproto.AllCampScoreSync{CampScores: c.CampScores()}
	if p != nil {
		_ = p.SendProto(uproto.TypeAllCampScoreSync, syncMsg)
		return
	}
	if c.srv.lines != nil {
		c.srv.lines.BroadcastProto(uproto.TypeAllCampScoreSync, syncMsg, 0)
	}
}

// HandleNotifyCampStatus tracks active battleground line/instance status (1119).
func (c *CampManager) HandleNotifyCampStatus(p *PeerConn, body []byte) {
	var msg uproto.NotifyCampStatus
	if decodeProto(body, &msg) != nil {
		return
	}
	c.mu.Lock()
	c.battleStates[msg.LineID] = campBattleState{
		Status: msg.Status,
		LineID: msg.LineID,
		InstID: msg.InstID,
	}
	c.mu.Unlock()
	c.srv.campInstNotifyStatus(p, &msg)
}

// HandleGetCampRoleRank answers Gate GetCampRoleRank (1115) with GetCampRoleRank_Re (1116).
func (c *CampManager) HandleGetCampRoleRank(p *PeerConn, body []byte) {
	var msg uproto.GetCampRoleRank
	if decodeProto(body, &msg) != nil {
		return
	}
	usid := msg.UclientSid
	if usid == 0 && c.srv != nil && c.srv.roles != nil {
		if online, ok := c.srv.roles.GetOnline(msg.Roleid); ok {
			usid = online.UclientSid
		}
	}

	type scoreEntry struct {
		roleID int64
		score  int32
	}
	c.mu.RLock()
	entries := make([]scoreEntry, 0, len(c.roleScores))
	for rid, sc := range c.roleScores {
		entries = append(entries, scoreEntry{roleID: rid, score: sc})
	}
	myScore := c.roleScores[msg.Roleid]
	c.mu.RUnlock()

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].score != entries[j].score {
			return entries[i].score > entries[j].score
		}
		return entries[i].roleID < entries[j].roleID
	})

	const maxRanks = 50
	ranks := make([]uproto.CampRoleRank, 0, min(len(entries), maxRanks))
	var myRank uint8
	for i, e := range entries {
		rankNum := uint8(i + 1)
		if e.roleID == msg.Roleid && i < 255 {
			myRank = rankNum
		}
		if i >= maxRanks {
			continue
		}
		var name []byte
		var prof, gender uint8
		if c.srv != nil && c.srv.roles != nil {
			if online, ok := c.srv.roles.GetOnline(e.roleID); ok {
				name = append([]byte(nil), online.Name...)
				prof = online.Prof
				gender = online.Gender
			}
		}
		if len(name) == 0 {
			name = []byte(fmt.Sprintf("Role_%d", e.roleID))
		}
		ranks = append(ranks, uproto.CampRoleRank{
			Rank:   rankNum,
			CampID: c.GetCampID(e.roleID),
			Prof:   prof,
			Gender: gender,
			Name:   name,
			Score:  e.score,
		})
	}

	c.sendToPlayerGateOrPeer(p, msg.Roleid, uproto.TypeGetCampRoleRankRe, &uproto.GetCampRoleRankRe{
		Roleid:     msg.Roleid,
		UclientSid: usid,
		RoleRanks:  ranks,
		MyRank: uproto.CampMyRank{
			Rank:  myRank,
			Score: myScore,
		},
	})
}

// HandleClearCampRewardState handles GS ClearCampRewardState (1121).
func (c *CampManager) HandleClearCampRewardState(body []byte) {
	var msg uproto.ClearCampRewardState
	if decodeProto(body, &msg) != nil || msg.Roleid <= 0 {
		return
	}
	c.mu.Lock()
	c.clearedRewards[msg.Roleid] = time.Now().Unix()
	c.mu.Unlock()
}

func (c *CampManager) HandlePlayerEnterCamp(p *PeerConn, body []byte) {
	var msg uproto.PlayerEnterCamp
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if !c.srv.cfg.CentralCS {
		if msg.ClusterID == 0 {
			msg.ClusterID = c.srv.cfg.ClusterID
		}
		if c.srv.CanCross() {
			_ = c.srv.central.SendProto(uproto.TypePlayerEnterCamp, &msg)
		} else {
			var usid uint32
			if online, ok := c.srv.roles.GetOnline(msg.Roleid); ok {
				usid = online.UclientSid
				_ = c.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlayerEnterCampRe, &uproto.PlayerEnterCampRe{
					Retcode:    -1,
					Roleid:     msg.Roleid,
					ClusterID:  mOrZero(msg.ClusterID),
					UclientSid: usid,
				})
			}
		}
		return
	}

	if c.srv.cfg.CentralCS {
		c.srv.campInstHandleEnter(p, &msg)
		return
	}
}

func (c *CampManager) HandlePlayerEnterCampRe(body []byte) {
	var msg uproto.PlayerEnterCampRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	log.Printf("ctrl[camp] PlayerEnterCamp_Re role=%d rc=%d cluster=%d", msg.Roleid, msg.Retcode, msg.ClusterID)
	if online, ok := c.srv.roles.GetOnline(msg.Roleid); ok {
		// PlayerEnterCamp_Re::Handle (source ctrl): on success the central has the
		// camp instance ready, so the player is moved there: PlayerChangeCS
		// {flag 1, platform type 10} to the player's line.
		if msg.Retcode == 0 && !c.srv.cfg.CentralCS && c.srv.cross != nil {
			if !c.srv.cross.InitiateChangeCS(msg.Roleid, 1, campPlatformType, 0) {
				log.Printf("ctrl[camp] PlayerEnterCamp_Re role=%d: ChangeCS not started", msg.Roleid)
			}
		}
		msg.UclientSid = online.UclientSid
		_ = c.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlayerEnterCampRe, &msg)
	}
}

// campPlatformType is the ChangeCS platform type of the camp battle (0xa).
const campPlatformType int32 = 10

func mOrZero(v int32) int32 { return v }

func encodeMsgLocal(m gnetEncoder) []byte {
	w := gnet.NewWriter(64)
	m.Encode(w)
	return w.Bytes()
}

func logPlatformAction(action string, roleID int64) {
	log.Printf("ctrl[platform] %s role=%d", action, roleID)
}
