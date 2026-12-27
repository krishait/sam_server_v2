package ctrl

import (
	"log"
	"sync"

	"samnet/internal/uproto"
)

// platform_battle.go (2026-12-07): battlefield (platform type 2,
// BattleManager), chaos war (type 3, ChaosWarManager : BattleManager) and the
// transformation battle (type 5, EachBirthManager : BattleManager) on a source
// cluster, ported from the original ctrl.
//
// The match itself runs on the central server (the original C++ cross
// ctrl). A source ctrl only judges and forwards:
//   PlatformRegister (client) -> CanCross, else PlatformRegister_Re 0x98;
//     ChooseInstance: pool = level bracket 1..6 (level < 25,40,50,60,70,200),
//     battle tids 9103 / 13807 and every tid of type 5 always pool 1. The
//     random flag is ignored:
//     BattleManager::OnRandRegisterGSJudgeRe is empty, PlayerRegister always
//     sends GPlatformRegisterJudge for the tid.
//   GPlatformRegisterJudge_Re ok -> PlatformRegister{roleid, type, tid, pool,
//     teamid, cluster, random 0, usid, members} to the central server. The
//     client gets no PlatformRegister_Re here.
//   PlatformRegister_Re from the central server (OnRegisterCrossJudgeRe) ->
//     to the member's gate; the role is then "registered cross".
//   PlatformCancel -> registered cross: PlatformPlayerLeave{retcode 0, cluster,
//     type, tid, roleid, flag 1} to the central server (it answers with
//     PlatformCancel_Re); else PlatformCancel_Re to the client at once.
//   logout -> registered cross: PlatformPlayerLogout{cluster, type, roleid,
//     flag 1}.
// Earlier Go builds sent these types as team platform PlatformMoveToCross;
// the cross looks the battle up with pool 0 there and answers "not found".

var battleLevelBrackets = [7]uint8{20, 25, 40, 50, 60, 70, 200} // 0x994060 / 0x997660

const errPlatformCannotCross = 0x98

func isCrossRegisterPlatform(t int32) bool {
	switch t {
	case PlatformTypeArena, PlatformTypeBattle, PlatformTypeChaosWar, PlatformTypeEachBirth: // arena: platform_arena.go
		return true
	}
	return false
}

// battlePool is ChooseInstance of BattleManager, ChaosWarManager and
// EachBirthManager.
func battlePool(platformType, tid int32, level uint8) int32 {
	if platformType == PlatformTypeEachBirth || platformType == PlatformTypeBattle && (tid == 9103 || tid == 13807) {
		return 1
	}
	for i := 1; i <= 6; i++ {
		if level < battleLevelBrackets[i] {
			return int32(i)
		}
	}
	return 1
}

type battleRegKey struct {
	PlatformType int32
	TID          int32
}

// battleRegs is TeamPlatform's "player register cross" set.
type battleRegs struct {
	mu   sync.Mutex
	regs map[int64]map[battleRegKey]bool
}

func (b *battleRegs) add(roleID int64, k battleRegKey) {
	b.mu.Lock()
	if b.regs == nil {
		b.regs = make(map[int64]map[battleRegKey]bool)
	}
	if b.regs[roleID] == nil {
		b.regs[roleID] = make(map[battleRegKey]bool)
	}
	b.regs[roleID][k] = true
	b.mu.Unlock()
}

// take removes the matching registrations (tid 0 = any tid of the type,
// type -1 = any type) and returns them.
func (b *battleRegs) take(roleID int64, platformType, tid int32) []battleRegKey {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []battleRegKey
	for k := range b.regs[roleID] {
		if (platformType < 0 || k.PlatformType == platformType) && (tid == 0 || k.TID == tid) {
			out = append(out, k)
			delete(b.regs[roleID], k)
		}
	}
	if len(b.regs[roleID]) == 0 {
		delete(b.regs, roleID)
	}
	return out
}

func (b *battleRegs) has(roleID int64, platformType, tid int32) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for k := range b.regs[roleID] {
		if k.PlatformType == platformType && (tid == 0 || k.TID == tid) {
			return true
		}
	}
	return false
}

// battleHandleRegister is the source branch of BattleManager::PlayerRegister.
func (m *PlatformManager) battleHandleRegister(p *PeerConn, msg *uproto.PlatformRegister) bool {
	if !isCrossRegisterPlatform(msg.PlatformType) || m.srv.cfg.CentralCS {
		return false
	}
	if msg.PlatformType == PlatformTypeArena {
		return m.arenaHandleRegister(p, msg)
	}
	fail := func(ret int32, errRole int64) {
		m.broadcastRegisterRe(p.sid, uproto.PlatformRegisterRe{
			Retcode: ret, Roleid: msg.Roleid, PlatformType: msg.PlatformType, TID: msg.TID,
			PoolID: msg.PoolID, TeamID: msg.TeamID, ErrRole: errRole, ClusterID: m.srv.cfg.ClusterID,
			RandomRegister: msg.RandomRegister, UclientSid: msg.UclientSid, MemberList: msg.MemberList,
		}, msg.MemberList)
	}
	online, ok := m.srv.roles.GetOnline(msg.Roleid)
	if !ok || online.LineID <= 0 {
		fail(-1, msg.Roleid)
		return true
	}
	if !m.srv.CanCross() {
		log.Printf("ctrl[battle] register role=%d type=%d tid=%d: central not connected", msg.Roleid, msg.PlatformType, msg.TID)
		fail(errPlatformCannotCross, msg.Roleid)
		return true
	}
	if msg.ClusterID == 0 {
		msg.ClusterID = m.srv.cfg.ClusterID
	}
	if msg.UclientSid == 0 {
		msg.UclientSid = online.UclientSid
	}
	if msg.TeamID > 0 && len(msg.MemberList) == 0 && m.srv.teams != nil {
		if ids := m.srv.teams.MemberIDs(msg.TeamID); len(ids) > 0 {
			built := make([]uproto.PlatformMemberInfo, 0, len(ids))
			for _, id := range ids {
				o, ok := m.srv.roles.GetOnline(id)
				if !ok || o.LineID <= 0 {
					fail(-1, id)
					return true
				}
				mem := uproto.PlatformMemberInfo{
					Roleid:         id,
					GateSid:        o.GateSID,
					UclientSid:     o.UclientSid,
					ClusterID:      m.srv.cfg.ClusterID,
					RandomRegister: 0,
				}
				m.fillMemberMeta(&mem)
				built = append(built, mem)
			}
			msg.MemberList = built
		}
	}
	msg.PoolID = battlePool(msg.PlatformType, msg.TID, online.Level)
	msg.RandomRegister = 0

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

	regID := m.nextRegID.Add(1)
	m.mu.Lock()
	m.pendingJudge[regID] = &pendingJudge{
		GateSID:  p.sid,
		Req:      *msg,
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
		if m.srv.lines.SendProtoToLine(o.LineID, uproto.TypeGPlatformRegisterJudge, &uproto.GPlatformRegisterJudge{
			Roleid: targetID, RegID: regID, PlatformType: msg.PlatformType, TID: msg.TID,
		}) {
			sentCount++
		}
	}
	log.Printf("ctrl[battle] register role=%d type=%d tid=%d level=%d pool=%d team=%d members=%d -> gs judge reg=%d sent=%d/%d",
		msg.Roleid, msg.PlatformType, msg.TID, online.Level, msg.PoolID, msg.TeamID, len(judgeTargets), regID, sentCount, len(judgeTargets))
	if sentCount < len(judgeTargets) {
		m.mu.Lock()
		delete(m.pendingJudge, regID)
		m.mu.Unlock()
		fail(-1, msg.Roleid)
	}
	return true
}

// battleFinishJudge is BattleManager::OnRegisterGSJudgeRe after a good judge.
func (m *PlatformManager) battleFinishJudge(pj *pendingJudge, tids []int32) bool {
	req := pj.Req
	if !isCrossRegisterPlatform(req.PlatformType) || m.srv.cfg.CentralCS {
		return false
	}
	if !m.srv.CanCross() {
		_ = m.srv.gates.SendProtoToGate(pj.GateSID, uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
			Retcode: errPlatformCannotCross, Roleid: req.Roleid, PlatformType: req.PlatformType, TID: req.TID,
			PoolID: req.PoolID, TeamID: req.TeamID, ClusterID: m.srv.cfg.ClusterID, UclientSid: req.UclientSid,
		})
		return true
	}
	members := m.enrichMembers(req, pj.GateSID)
	tid := req.TID
	if len(tids) > 0 && tids[0] != 0 {
		tid = tids[0]
	}
	_ = m.srv.central.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid:       req.Roleid,
		PlatformType: req.PlatformType,
		TID:          tid,
		PoolID:       req.PoolID,
		TeamID:       req.TeamID,
		ClusterID:    m.srv.cfg.ClusterID,
		UclientSid:   req.UclientSid,
		MemberList:   members,
	})
	log.Printf("ctrl[battle] judge ok role=%d type=%d tid=%d pool=%d members=%d -> central PlatformRegister",
		req.Roleid, req.PlatformType, tid, req.PoolID, len(members))
	return true
}

// battleRegisterReFromCross is BattleManager::OnRegisterCrossJudgeRe.
func (m *PlatformManager) battleRegisterReFromCross(body []byte) {
	var msg uproto.PlatformRegisterRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	log.Printf("ctrl[battle] central register_re role=%d ret=%d type=%d tid=%d pool=%d members=%d",
		msg.Roleid, msg.Retcode, msg.PlatformType, msg.TID, msg.PoolID, len(msg.MemberList))
	m.arenaOnCentralRegisterRe(&msg)
	ids := []int64{msg.Roleid}
	for _, mem := range msg.MemberList {
		if mem.Roleid != msg.Roleid && (mem.ClusterID == 0 || mem.ClusterID == m.srv.cfg.ClusterID) {
			ids = append(ids, mem.Roleid)
		}
	}
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if msg.Retcode == 0 {
			m.battle.add(id, battleRegKey{msg.PlatformType, msg.TID})
		}
		if o, ok := m.srv.roles.GetOnline(id); ok {
			re := msg
			re.Roleid = id
			re.UclientSid = o.UclientSid
			_ = m.srv.gates.SendProtoToGate(o.GateSID, uproto.TypePlatformRegisterRe, &re)
		}
	}
}

// battleCancelReFromCross forwards the central server's PlatformCancel_Re.
func (m *PlatformManager) battleCancelReFromCross(body []byte) {
	var msg uproto.PlatformCancelRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.battle.take(msg.Roleid, msg.PlatformType, msg.TID)
	log.Printf("ctrl[battle] central cancel_re role=%d type=%d tid=%d", msg.Roleid, msg.PlatformType, msg.TID)
	if o, ok := m.srv.roles.GetOnline(msg.Roleid); ok {
		msg.GateSid = o.GateSID
		msg.UclientSid = o.UclientSid
		_ = m.srv.gates.SendProtoToGate(o.GateSID, uproto.TypePlatformCancelRe, &msg)
	}
}

// battleHandleCancel is BattleManager::PlayerLeave on a source cluster.
func (m *PlatformManager) battleHandleCancel(p *PeerConn, msg *uproto.PlatformCancel) bool {
	if !isCrossRegisterPlatform(msg.PlatformType) || m.srv.cfg.CentralCS {
		return false
	}
	regs := m.battle.take(msg.Roleid, msg.PlatformType, msg.TID)
	log.Printf("ctrl[battle] cancel role=%d type=%d tid=%d registered=%d cross=%v", msg.Roleid, msg.PlatformType, msg.TID, len(regs), m.srv.CanCross())
	if len(regs) > 0 && m.srv.CanCross() {
		if msg.PlatformType == PlatformTypeArena {
			m.arenaOnLeave(msg.Roleid)
		}
		for _, k := range regs {
			_ = m.srv.central.SendProto(uproto.TypePlatformPlayerLeave, &uproto.PlatformPlayerLeave{
				ClusterID: m.srv.cfg.ClusterID, PlatformType: k.PlatformType, TID: k.TID, Roleid: msg.Roleid, Flag: 1,
			})
		}
		return true
	}
	if p != nil {
		_ = p.SendProto(uproto.TypePlatformCancelRe, &uproto.PlatformCancelRe{
			Roleid: msg.Roleid, PlatformType: msg.PlatformType, TID: msg.TID, GateSid: p.sid, UclientSid: msg.UclientSid,
		})
	}
	return true
}

// battleOnLogout is BattleManager::PlayerLogout on a source cluster.
func (m *PlatformManager) battleOnLogout(roleID int64) {
	regs := m.battle.take(roleID, -1, 0)
	if len(regs) == 0 || m.srv.cfg.CentralCS || !m.srv.CanCross() {
		return
	}
	seen := map[int32]bool{}
	for _, k := range regs {
		if seen[k.PlatformType] {
			continue
		}
		seen[k.PlatformType] = true
		if k.PlatformType == PlatformTypeArena {
			m.arenaOnLeave(roleID)
		}
		_ = m.srv.central.SendProto(uproto.TypePlatformPlayerLogout, &uproto.PlatformPlayerLogout{
			ClusterID: m.srv.cfg.ClusterID, PlatformType: k.PlatformType, Roleid: roleID, Flag: 1,
		})
	}
}

// battleOnDequeue: the central server took the role out of its queue.
func (m *PlatformManager) battleOnDequeue(roleID int64, platformType, tid int32) {
	regs := m.battle.take(roleID, platformType, tid)
	log.Printf("ctrl[battle] dequeue role=%d type=%d tid=%d registered=%d", roleID, platformType, tid, len(regs))
	if len(regs) > 0 && platformType == PlatformTypeArena {
		m.arenaOnLeave(roleID)
	}
}
