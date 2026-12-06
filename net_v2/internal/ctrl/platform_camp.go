package ctrl

import (
	"bytes"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

type queueKey struct {
	PlatformType int32
	TID          int32
}

type pendingJudge struct {
	GateSID uint32
	Req     uproto.PlatformRegister
}

type platformWaitTeam struct {
	WaitTeamID   int64
	PlatformType int32
	TID          int32
	PoolID       int32
	Members      []uproto.PlatformMemberInfo
	Accepted     map[int64]bool
}

// PlatformManager implements matchmaking queues, GS register checks, cross forwarding (`701..723`),
// and cross team invite synchronization.
type PlatformManager struct {
	srv *Server

	nextRegID  atomic.Int32
	nextTeamID atomic.Int64

	mu           sync.Mutex
	matchSize    int
	pendingJudge map[int32]*pendingJudge
	queues       map[queueKey][]uproto.PlatformMemberInfo
	roleRegs     map[int64][]queueKey
	waitTeams    map[int64]*platformWaitTeam
	roleWaitTeam map[int64]int64
}

func newPlatformManager(srv *Server) *PlatformManager {
	pm := &PlatformManager{
		srv:          srv,
		matchSize:    2,
		pendingJudge: make(map[int32]*pendingJudge),
		queues:       make(map[queueKey][]uproto.PlatformMemberInfo),
		roleRegs:     make(map[int64][]queueKey),
		waitTeams:    make(map[int64]*platformWaitTeam),
		roleWaitTeam: make(map[int64]int64),
	}
	pm.nextTeamID.Store(100000)
	return pm
}

func (m *PlatformManager) SetMatchSize(n int) {
	if n < 1 {
		n = 1
	}
	m.mu.Lock()
	m.matchSize = n
	m.mu.Unlock()
}

func (m *PlatformManager) ClearAll() {
	m.mu.Lock()
	clear(m.pendingJudge)
	clear(m.queues)
	clear(m.roleRegs)
	clear(m.waitTeams)
	clear(m.roleWaitTeam)
	m.mu.Unlock()
}

func (m *PlatformManager) RemoveCluster(clusterID int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for qk, list := range m.queues {
		kept := list[:0]
		for _, mem := range list {
			if mem.ClusterID == clusterID {
				m.removeRoleRegLocked(mem.Roleid, qk)
				continue
			}
			kept = append(kept, mem)
		}
		if len(kept) == 0 {
			delete(m.queues, qk)
		} else {
			m.queues[qk] = kept
		}
	}
	for tid, wt := range m.waitTeams {
		for _, mem := range wt.Members {
			if mem.ClusterID == clusterID {
				for _, mm := range wt.Members {
					delete(m.roleWaitTeam, mm.Roleid)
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
			delete(m.queues, qk)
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

	regID := m.nextRegID.Add(1)
	if msg.ClusterID == 0 {
		msg.ClusterID = m.srv.cfg.ClusterID
	}
	if msg.UclientSid == 0 {
		msg.UclientSid = online.UclientSid
	}
	m.mu.Lock()
	m.pendingJudge[regID] = &pendingJudge{GateSID: p.sid, Req: msg}
	m.mu.Unlock()

	var sent bool
	if msg.RandomRegister != 0 {
		sent = m.srv.lines.SendProtoToLine(online.LineID, uproto.TypeGPlatformRandRegisterJudge, &uproto.GPlatformRandRegisterJudge{
			Roleid:       msg.Roleid,
			RegID:        regID,
			PlatformType: msg.PlatformType,
		})
	} else {
		sent = m.srv.lines.SendProtoToLine(online.LineID, uproto.TypeGPlatformRegisterJudge, &uproto.GPlatformRegisterJudge{
			Roleid:         msg.Roleid,
			RegID:          regID,
			PlatformType:   msg.PlatformType,
			TID:            msg.TID,
			RandomRegister: msg.RandomRegister,
		})
	}
	if !sent {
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
	}
}

func (m *PlatformManager) HandleGSJudgeRe(body []byte) {
	var msg uproto.GPlatformRegisterJudgeRe
	if err := decodeProto(body, &msg); err != nil {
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
	if len(tids) == 0 {
		tids = []int32{0}
	}
	m.finishJudge(msg.RegID, msg.Retcode, msg.Roleid, msg.PlatformType, tids)
}

func (m *PlatformManager) finishJudge(regID, retcode int32, roleID int64, platformType int32, tids []int32) {
	m.mu.Lock()
	pj := m.pendingJudge[regID]
	delete(m.pendingJudge, regID)
	m.mu.Unlock()
	if pj == nil {
		return
	}

	req := pj.Req
	if retcode != 0 {
		_ = m.srv.gates.SendProtoToGate(pj.GateSID, uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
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
		})
		return
	}

	members := m.enrichMembers(req, pj.GateSID)
	for _, tid := range tids {
		if tid == 0 {
			tid = req.TID
		}
		qk := queueKey{PlatformType: platformType, TID: tid}
		m.mu.Lock()
		m.addQueueLocked(qk, members)
		m.mu.Unlock()
	}

	_ = m.srv.gates.SendProtoToGate(pj.GateSID, uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
		Retcode:        0,
		Roleid:         req.Roleid,
		PlatformType:   req.PlatformType,
		TID:            tids[0],
		PoolID:         req.PoolID,
		TeamID:         req.TeamID,
		ClusterID:      m.srv.cfg.ClusterID,
		RandomRegister: req.RandomRegister,
		UclientSid:     req.UclientSid,
		MemberList:     members,
	})

	if !m.srv.cfg.CentralCS {
		if m.srv.CanCross() {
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

	qk := queueKey{PlatformType: msg.PlatformType, TID: msg.TID}
	m.mu.Lock()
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

func (m *PlatformManager) tryMatch(qk queueKey) {
	if !m.srv.cfg.CentralCS {
		return
	}
	m.mu.Lock()
	list := m.queues[qk]
	need := m.matchSize
	if need < 1 {
		need = 1
	}
	if len(list) < need {
		m.mu.Unlock()
		return
	}
	picked := append([]uproto.PlatformMemberInfo(nil), list[:need]...)
	rem := append([]uproto.PlatformMemberInfo(nil), list[need:]...)
	if len(rem) == 0 {
		delete(m.queues, qk)
	} else {
		m.queues[qk] = rem
	}
	waitTeamID := m.nextTeamID.Add(1)
	wt := &platformWaitTeam{
		WaitTeamID:   waitTeamID,
		PlatformType: qk.PlatformType,
		TID:          qk.TID,
		Members:      picked,
		Accepted:     make(map[int64]bool),
	}
	m.waitTeams[waitTeamID] = wt
	for _, mem := range picked {
		m.removeRoleRegLocked(mem.Roleid, qk)
		m.roleWaitTeam[mem.Roleid] = waitTeamID
	}
	m.mu.Unlock()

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
	if !m.srv.cfg.CentralCS {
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
		delete(m.waitTeams, wt.WaitTeamID)
		var requeue []uproto.PlatformMemberInfo
		for _, mm := range members {
			delete(m.roleWaitTeam, mm.Roleid)
			if mm.Roleid != msg.Roleid {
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
		delete(m.waitTeams, wt.WaitTeamID)
		for _, mm := range members {
			delete(m.roleWaitTeam, mm.Roleid)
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
	m.mu.Lock()
	m.removeRoleLocked(msg.Roleid, msg.PlatformType, msg.TID)
	m.mu.Unlock()

	if !m.srv.cfg.CentralCS && m.srv.CanCross() {
		_ = m.srv.central.SendProto(uproto.TypePlatformDeQueueNotify, &uproto.PlatformDeQueueNotify{
			ClusterID:    m.srv.cfg.ClusterID,
			PlatformType: msg.PlatformType,
			TID:          msg.TID,
			Roleid:       msg.Roleid,
			Flag:         0,
		})
	}
	if p != nil {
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
				Flag:         0,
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

func (m *PlatformManager) OnPlayerLogout(roleID int64, _ []byte) {
	m.mu.Lock()
	removed := m.removeRoleLocked(roleID, -1, 0)
	wtID := m.roleWaitTeam[roleID]
	delete(m.roleWaitTeam, roleID)
	m.mu.Unlock()

	if wtID != 0 && m.srv.cfg.CentralCS {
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

func (m *PlatformManager) OnTeamDismissedOrLeft(roleID, _ int64) {
	m.mu.Lock()
	removed := m.removeRoleLocked(roleID, -1, 0)
	m.mu.Unlock()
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

func (m *PlatformManager) HandleDeQueueNotify(body []byte) {
	var msg uproto.PlatformDeQueueNotify
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.mu.Lock()
	m.removeRoleLocked(msg.Roleid, msg.PlatformType, msg.TID)
	m.mu.Unlock()
}

func (m *PlatformManager) HandlePlayerLogout(body []byte) {
	var msg uproto.PlatformPlayerLogout
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.mu.Lock()
	m.removeRoleLocked(msg.Roleid, -1, 0)
	m.mu.Unlock()
}

func (m *PlatformManager) HandlePlayerLeave(body []byte) {
	var msg uproto.PlatformPlayerLeave
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.mu.Lock()
	m.removeRoleLocked(msg.Roleid, msg.PlatformType, msg.TID)
	m.mu.Unlock()
}

func (m *PlatformManager) HandleTeamDisband(body []byte) {
	var msg uproto.PlatformTeamDisband
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.mu.Lock()
	if wt := m.waitTeams[msg.TeamID]; wt != nil {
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
		for _, mm := range wt.Members {
			delete(m.roleWaitTeam, mm.Roleid)
		}
		delete(m.waitTeams, msg.TeamID)
	}
	m.mu.Unlock()
}

// --- CampManager (1125..1133 Cross-Server Camp State) ---

type CampManager struct {
	srv *Server

	mu    sync.RWMutex
	camps map[uint8]uproto.CentralCampInfo
}

func newCampManager(srv *Server) *CampManager {
	return &CampManager{
		srv:   srv,
		camps: make(map[uint8]uproto.CentralCampInfo),
	}
}

func (c *CampManager) LoadFromDB() {
	if !c.srv.cfg.CentralCS || c.srv.db == nil {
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
		c.camps[info.CampId] = info
	}
	c.mu.Unlock()
}

func (c *CampManager) snapshotInfos() []uproto.CentralCampInfo {
	c.mu.RLock()
	out := make([]uproto.CentralCampInfo, 0, len(c.camps))
	for _, info := range c.camps {
		out = append(out, info)
	}
	c.mu.RUnlock()
	return out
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
		c.camps[info.CampId] = info
	}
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
		c.camps[info.CampId] = info
	}
	c.mu.Unlock()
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
	c.camps[msg.CampID] = info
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
	if online, ok := c.srv.roles.GetOnline(msg.Roleid); ok && online.LineID > 0 {
		_ = c.srv.lines.SendProtoToLine(online.LineID, uproto.TypeJoinCampToCentralRe, &msg)
		return
	}
	c.srv.lines.BroadcastProto(uproto.TypeJoinCampToCentralRe, &msg, 0)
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

	ok := c.srv.cross != nil && c.srv.cross.InitiateChangeCS(msg.Roleid, 1, 5, msg.ClusterID)
	rc := int32(0)
	if !ok {
		rc = -1
	}
	if p != nil {
		_ = p.SendProto(uproto.TypePlayerEnterCampRe, &uproto.PlayerEnterCampRe{
			Retcode:   rc,
			Roleid:    msg.Roleid,
			ClusterID: msg.ClusterID,
		})
	}
}

func (c *CampManager) HandlePlayerEnterCampRe(body []byte) {
	var msg uproto.PlayerEnterCampRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if online, ok := c.srv.roles.GetOnline(msg.Roleid); ok {
		if msg.UclientSid == 0 {
			msg.UclientSid = online.UclientSid
		}
		_ = c.srv.gates.SendProtoToGate(online.GateSID, uproto.TypePlayerEnterCampRe, &msg)
	}
}

func mOrZero(v int32) int32 { return v }

func encodeMsgLocal(m gnetEncoder) []byte {
	w := gnet.NewWriter(64)
	m.Encode(w)
	return w.Bytes()
}

func logPlatformAction(action string, roleID int64) {
	log.Printf("ctrl[platform] %s role=%d", action, roleID)
}
