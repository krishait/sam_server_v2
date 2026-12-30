package ctrl

import (
	"bytes"
	"sync"
	"time"

	"samnet/internal/uproto"
)

const (
	marryStateSingle        int8 = 0
	marryStateEngagement    int8 = 1
	marryStateRemoveEngaged int8 = 2
	marryStateMarried       int8 = 3
	marryStateInDivorce     int8 = 4
)

const (
	coupleHandleEngage            int32 = 1
	coupleHandleRemoveEngagement  int32 = 2
	coupleHandleRecoverEngagement int32 = 3
	coupleHandleConfirmRemoveEng  int32 = 4
	coupleHandleSelectWedding     int32 = 5
	coupleHandleLoginOn           int32 = 6
	coupleHandleMarry             int32 = 7
	coupleHandleLevelChg          int32 = 8
	coupleHandleNameChg           int32 = 9
	coupleHandleDivorce           int32 = 10
	coupleHandleRecoverMarry      int32 = 11
	coupleHandleConfirmDivorce    int32 = 12
	coupleHandleMail              int32 = 13
	coupleHandleProfChange        int32 = 15
)

// WeddingCost defines cost parameters for a wedding tier (0 or 1).
type WeddingCost struct {
	CostType    int32
	CostNum     int32
	UpgradeType int32
	UpgradeNum  int32
	InviteCost  int32
}

// CoupleManager manages engagement, wedding, marriage, intimacy, and divorce (`871..898`).
type CoupleManager struct {
	srv *Server

	mu           sync.RWMutex
	byMarryID    map[int64]*uproto.CoupleMember
	byRoleID     map[int64]int64
	pendingOps   map[int64]time.Time
	weddingCosts map[int32]WeddingCost
	nowFunc      func() int64

	templOnce sync.Once // COUPLE_CONFIG -> weddingCosts (couple_templ.go)
}

func newCoupleManager(srv *Server) *CoupleManager {
	return &CoupleManager{
		srv:          srv,
		byMarryID:    make(map[int64]*uproto.CoupleMember),
		byRoleID:     make(map[int64]int64),
		pendingOps:   make(map[int64]time.Time),
		weddingCosts: make(map[int32]WeddingCost),
		nowFunc:      func() int64 { return time.Now().Unix() },
	}
}

func cloneCoupleMember(cm *uproto.CoupleMember) uproto.CoupleMember {
	cp := *cm
	cp.HusbandName = bytes.Clone(cm.HusbandName)
	cp.WifeName = bytes.Clone(cm.WifeName)
	return cp
}

// Count returns the number of active cached couples.
func (m *CoupleManager) Count() int {
	m.mu.RLock()
	n := len(m.byMarryID)
	m.mu.RUnlock()
	return n
}

func (m *CoupleManager) putCache(cm uproto.CoupleMember) {
	cp := cloneCoupleMember(&cm)
	m.mu.Lock()
	m.byMarryID[cp.MarryId] = &cp
	if cp.Husband > 0 {
		m.byRoleID[cp.Husband] = cp.MarryId
	}
	if cp.Wife > 0 {
		m.byRoleID[cp.Wife] = cp.MarryId
	}
	m.mu.Unlock()
}

func (m *CoupleManager) removeCache(marryID int64) {
	m.mu.Lock()
	if cm, ok := m.byMarryID[marryID]; ok {
		delete(m.byRoleID, cm.Husband)
		delete(m.byRoleID, cm.Wife)
		delete(m.byMarryID, marryID)
	}
	m.mu.Unlock()
}

func (m *CoupleManager) getByRole(roleID int64) (uproto.CoupleMember, bool) {
	m.mu.RLock()
	mid, ok := m.byRoleID[roleID]
	if !ok {
		m.mu.RUnlock()
		return uproto.CoupleMember{}, false
	}
	cm, ok2 := m.byMarryID[mid]
	if !ok2 {
		m.mu.RUnlock()
		return uproto.CoupleMember{}, false
	}
	cp := cloneCoupleMember(cm)
	m.mu.RUnlock()
	return cp, true
}

func (m *CoupleManager) ensureCoupleLoaded(roleID int64) (uproto.CoupleMember, bool) {
	if cm, ok := m.getByRole(roleID); ok {
		return cm, true
	}
	c := m.srv.ensureCachedRole(roleID)
	if c == nil || c.Info.MarryId <= 0 {
		return uproto.CoupleMember{}, false
	}
	if m.srv.db == nil || !m.srv.db.Connected() {
		return uproto.CoupleMember{}, false
	}
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBGetCoupleData, &uproto.DBGetCoupleDataReq{
		MarryId: c.Info.MarryId,
	}, 5*time.Second)
	if err != nil {
		return uproto.CoupleMember{}, false
	}
	var res uproto.DBGetCoupleDataRes
	if decodeProto(resBytes, &res) != nil || res.Retcode != uproto.ErrSuccess || res.Member.MarryId == 0 {
		return uproto.CoupleMember{}, false
	}
	m.putCache(res.Member)
	return cloneCoupleMember(&res.Member), true
}

func (m *CoupleManager) acquirePairLock(r1, r2 int64) bool {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if exp, ok := m.pendingOps[r1]; ok && now.Before(exp) {
		return false
	}
	if exp, ok := m.pendingOps[r2]; ok && now.Before(exp) {
		return false
	}
	exp := now.Add(30 * time.Second)
	m.pendingOps[r1] = exp
	m.pendingOps[r2] = exp
	return true
}

func (m *CoupleManager) releasePairLock(r1, r2 int64) {
	m.mu.Lock()
	delete(m.pendingOps, r1)
	delete(m.pendingOps, r2)
	m.mu.Unlock()
}

func (m *CoupleManager) syncToRole(roleID int64, cm *uproto.CoupleMember, handle int32) {
	if roleID <= 0 {
		return
	}
	var marryID, spouseID int64
	if cm.MarryStatus != marryStateSingle && cm.MarryId > 0 {
		marryID = cm.MarryId
		if roleID == cm.Husband {
			spouseID = cm.Wife
		} else {
			spouseID = cm.Husband
		}
	}
	m.srv.roles.SetMarryInfo(roleID, marryID, spouseID)

	online, ok := m.srv.roles.GetOnline(roleID)
	if !ok {
		return
	}
	if online.LineID > 0 {
		_ = m.srv.lines.SendProtoToLine(online.LineID, uproto.TypeMarryInfoNotify, &uproto.MarryInfoNotify{
			MarryId:      marryID,
			MarryStatus:  cm.MarryStatus,
			SpouseId:     spouseID,
			Roleid:       roleID,
			Intimacy:     cm.Intimacy,
			WeddingIndex: cm.WeddingIndex,
		})
	}
	if online.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeSyncCoupleInfoToClient, &uproto.SyncCoupleInfoToClient{
			Roleid:     roleID,
			Member:     cloneCoupleMember(cm),
			UclientSid: online.UclientSid,
			Handle:     handle,
		})
	}
}

func (m *CoupleManager) syncToBoth(cm *uproto.CoupleMember, handle int32) {
	m.syncToRole(cm.Husband, cm, handle)
	m.syncToRole(cm.Wife, cm, handle)
}

func (m *CoupleManager) sendVDataEndSync(p *PeerConn, roleID int64, retcode int32, vdata uproto.VitalRoleData) {
	msg := &uproto.VDataEndSync{
		TID:     0,
		Retcode: retcode,
		Roleid:  roleID,
		Vdata:   vdata,
	}
	if p != nil {
		_ = p.SendProto(uproto.TypeVDataEndSync, msg)
		return
	}
	if online, ok := m.srv.roles.GetOnline(roleID); ok && online.LineID > 0 {
		_ = m.srv.lines.SendProtoToLine(online.LineID, uproto.TypeVDataEndSync, msg)
	}
}

// OnRoleEnterWorld syncs marriage state on login when the player is coupled.
func (m *CoupleManager) OnRoleEnterWorld(roleID int64) {
	if m.srv.cfg.CentralCS {
		return
	}
	cm, ok := m.ensureCoupleLoaded(roleID)
	if !ok || cm.MarryStatus == marryStateSingle {
		if online, on := m.srv.roles.GetOnline(roleID); on && online.LineID > 0 {
			_ = m.srv.lines.SendProtoToLine(online.LineID, uproto.TypeMarryInfoNotify, &uproto.MarryInfoNotify{
				Roleid:       roleID,
				MarryStatus:  marryStateSingle,
				WeddingIndex: -1,
			})
		}
		return
	}
	m.syncToRole(roleID, &cm, coupleHandleLoginOn)
}

func (m *CoupleManager) sendEngagedResponse(retcode int32, reqID, targetID int64) {
	if on, ok := m.srv.roles.GetOnline(reqID); ok && on.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(on.GateSID, uproto.TypeGetEngagedResponse, &uproto.GetEngagedResponse{
			Retcode:    retcode,
			Requestor:  reqID,
			Target:     targetID,
			UclientSid: on.UclientSid,
		})
	}
}

// HandleGetEngagedRequest handles GS->Ctrl GetEngagedRequest (871). Run in goroutine.
func (m *CoupleManager) HandleGetEngagedRequest(linePeer *PeerConn, body []byte) {
	var msg uproto.GetEngagedRequest
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.Requestor == msg.Target {
		m.sendEngagedResponse(uproto.ErrMarryStatus, msg.Requestor, msg.Target)
		return
	}
	reqOnline, okReq := m.srv.roles.GetOnline(msg.Requestor)
	if !okReq {
		return
	}
	tgtOnline, okTgt := m.srv.roles.GetOnline(msg.Target)
	if !okTgt || tgtOnline.GateSID == 0 {
		m.sendEngagedResponse(uproto.ErrEngageRoleNotExist, msg.Requestor, msg.Target)
		return
	}
	if cm, ok := m.ensureCoupleLoaded(msg.Requestor); ok && cm.MarryStatus != marryStateSingle {
		m.sendEngagedResponse(uproto.ErrMarryStatus, msg.Requestor, msg.Target)
		return
	}
	if cm, ok := m.ensureCoupleLoaded(msg.Target); ok && cm.MarryStatus != marryStateSingle {
		m.sendEngagedResponse(uproto.ErrMarryStatus, msg.Requestor, msg.Target)
		return
	}
	if !m.acquirePairLock(msg.Requestor, msg.Target) {
		m.sendEngagedResponse(uproto.ErrTargetMarryOpCD, msg.Requestor, msg.Target)
		return
	}
	defer m.releasePairLock(msg.Requestor, msg.Target)

	tgtGate := m.srv.gates.Get(tgtOnline.GateSID)
	if tgtGate == nil {
		m.sendEngagedResponse(uproto.ErrEngageRoleNotExist, msg.Requestor, msg.Target)
		return
	}
	rpcBytes, err := tgtGate.CallRPCSync(uproto.TypeGetEngagedNotify, &uproto.GetEngagedNotifyReq{
		Requestor:  msg.Requestor,
		Target:     msg.Target,
		UclientSid: tgtOnline.UclientSid,
	}, 25*time.Second)
	if err != nil {
		m.sendEngagedResponse(uproto.ErrEngagementRefuse, msg.Requestor, msg.Target)
		return
	}
	var nRes uproto.GetEngagedNotifyRes
	if decodeProto(rpcBytes, &nRes) != nil || nRes.Retcode != 0 {
		m.sendEngagedResponse(uproto.ErrEngagementRefuse, msg.Requestor, msg.Target)
		return
	}

	gsPeer := linePeer
	if gsPeer == nil && reqOnline.LineID > 0 {
		gsPeer = m.srv.lines.PeerForLine(reqOnline.LineID)
	}
	if gsPeer != nil {
		engBytes, engErr := gsPeer.CallRPCSync(uproto.TypeGetEngage, &uproto.GetEngageReq{
			Requestor: msg.Requestor,
			Target:    msg.Target,
		}, 10*time.Second)
		if engErr != nil {
			m.sendEngagedResponse(uproto.ErrCommunication, msg.Requestor, msg.Target)
			return
		}
		var engRes uproto.GetEngageRes
		if decodeProto(engBytes, &engRes) != nil || engRes.Retcode == 0 {
			return
		}
	}

	if m.srv.db == nil || !m.srv.db.Connected() {
		m.sendEngagedResponse(uproto.ErrCommunication, msg.Requestor, msg.Target)
		return
	}

	husband, wife := msg.Requestor, msg.Target
	if reqOnline.Gender != 0 && tgtOnline.Gender == 0 {
		husband, wife = msg.Target, msg.Requestor
	}
	dbBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBPutCouples, &uproto.DBPutCouplesReq{
		Handle:  coupleHandleEngage,
		Husband: husband,
		Wife:    wife,
	}, 10*time.Second)
	if err != nil {
		m.sendEngagedResponse(uproto.ErrCommunication, msg.Requestor, msg.Target)
		return
	}
	var dbRes uproto.DBPutCouplesRes
	if decodeProto(dbBytes, &dbRes) != nil {
		m.sendEngagedResponse(uproto.ErrDBDecode, msg.Requestor, msg.Target)
		return
	}
	m.sendEngagedResponse(dbRes.Retcode, msg.Requestor, msg.Target)
	if dbRes.Retcode == uproto.ErrSuccess && dbRes.Member.MarryId != 0 {
		m.putCache(dbRes.Member)
		m.syncToBoth(&dbRes.Member, coupleHandleEngage)
	}
}

func (m *CoupleManager) sendMarriedResponse(retcode int32, reqID, targetID int64) {
	if on, ok := m.srv.roles.GetOnline(reqID); ok && on.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(on.GateSID, uproto.TypeGetMarriedResponse, &uproto.GetMarriedResponse{
			Retcode:    retcode,
			Requestor:  reqID,
			Target:     targetID,
			UclientSid: on.UclientSid,
		})
	}
}

// HandleGetMarriedRequest handles GS->Ctrl GetMarriedRequest (883). Run in goroutine.
func (m *CoupleManager) HandleGetMarriedRequest(linePeer *PeerConn, body []byte) {
	var msg uproto.GetMarriedRequest
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	reqOnline, okReq := m.srv.roles.GetOnline(msg.Requestor)
	if !okReq {
		return
	}
	cm, ok := m.ensureCoupleLoaded(msg.Requestor)
	if !ok || cm.MarryStatus != marryStateEngagement || (cm.Husband != msg.Target && cm.Wife != msg.Target) {
		m.sendMarriedResponse(uproto.ErrMarryStatus, msg.Requestor, msg.Target)
		return
	}
	if cm.WeddingIndex < 0 {
		m.sendMarriedResponse(uproto.ErrNoSelectWedding, msg.Requestor, msg.Target)
		return
	}
	tgtOnline, okTgt := m.srv.roles.GetOnline(msg.Target)
	if !okTgt || tgtOnline.GateSID == 0 {
		m.sendMarriedResponse(uproto.ErrEngageRoleNotExist, msg.Requestor, msg.Target)
		return
	}
	if reqOnline.LineID != tgtOnline.LineID {
		m.sendMarriedResponse(uproto.ErrMarryStatus, msg.Requestor, msg.Target)
		return
	}
	if !m.acquirePairLock(msg.Requestor, msg.Target) {
		m.sendMarriedResponse(uproto.ErrTargetMarryOpCD, msg.Requestor, msg.Target)
		return
	}
	defer m.releasePairLock(msg.Requestor, msg.Target)

	tgtGate := m.srv.gates.Get(tgtOnline.GateSID)
	if tgtGate == nil {
		m.sendMarriedResponse(uproto.ErrEngageRoleNotExist, msg.Requestor, msg.Target)
		return
	}
	rpcBytes, err := tgtGate.CallRPCSync(uproto.TypeGetMarriedNotify, &uproto.GetMarriedNotifyReq{
		Requestor:  msg.Requestor,
		Target:     msg.Target,
		UclientSid: tgtOnline.UclientSid,
	}, 25*time.Second)
	if err != nil {
		m.sendMarriedResponse(uproto.ErrMarryRefuse, msg.Requestor, msg.Target)
		return
	}
	var nRes uproto.GetMarriedNotifyRes
	if decodeProto(rpcBytes, &nRes) != nil || nRes.Retcode != 0 {
		m.sendMarriedResponse(uproto.ErrMarryRefuse, msg.Requestor, msg.Target)
		return
	}

	gsPeer := linePeer
	if gsPeer == nil && reqOnline.LineID > 0 {
		gsPeer = m.srv.lines.PeerForLine(reqOnline.LineID)
	}
	if gsPeer != nil {
		marBytes, marErr := gsPeer.CallRPCSync(uproto.TypeGetMarried, &uproto.GetMarriedReq{
			Requestor:  msg.Requestor,
			Target:     msg.Target,
			UclientSid: reqOnline.UclientSid,
		}, 10*time.Second)
		if marErr != nil {
			m.sendMarriedResponse(uproto.ErrCommunication, msg.Requestor, msg.Target)
			return
		}
		var marRes uproto.GetMarriedRes
		if decodeProto(marBytes, &marRes) != nil || marRes.Retcode == 0 {
			return
		}
	}

	if m.srv.db == nil || !m.srv.db.Connected() {
		m.sendMarriedResponse(uproto.ErrCommunication, msg.Requestor, msg.Target)
		return
	}
	dbBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBPutCouples, &uproto.DBPutCouplesReq{
		MarryId: cm.MarryId,
		Handle:  coupleHandleMarry,
		Husband: cm.Husband,
		Wife:    cm.Wife,
	}, 10*time.Second)
	if err != nil {
		m.sendMarriedResponse(uproto.ErrCommunication, msg.Requestor, msg.Target)
		return
	}
	var dbRes uproto.DBPutCouplesRes
	if decodeProto(dbBytes, &dbRes) != nil {
		m.sendMarriedResponse(uproto.ErrDBDecode, msg.Requestor, msg.Target)
		return
	}
	m.sendMarriedResponse(dbRes.Retcode, msg.Requestor, msg.Target)
	if dbRes.Retcode == uproto.ErrSuccess {
		m.putCache(dbRes.Member)
		m.syncToBoth(&dbRes.Member, coupleHandleMarry)
		m.sendFormMarriageRelation(&dbRes.Member)
	}
}

// sendFormMarriageRelation triggers GS's Freedom Harbor ceremony, channel decorations,
// world broadcast (broad_become_couple), and cruise buffs once marriage succeeds.
func (m *CoupleManager) sendFormMarriageRelation(cm *uproto.CoupleMember) {
	if cm == nil {
		return
	}
	if on, ok := m.srv.roles.GetOnline(cm.Husband); ok && on.LineID > 0 {
		_ = m.srv.lines.SendProtoToLine(on.LineID, uproto.TypeFormMarriageRelation, &uproto.FormMarriageRelation{
			MarryId:      cm.MarryId,
			MarryStatus:  cm.MarryStatus,
			SpouseId:     cm.Wife,
			Roleid:       cm.Husband,
			WeddingIndex: cm.WeddingIndex,
		})
		return
	}
	if on, ok := m.srv.roles.GetOnline(cm.Wife); ok && on.LineID > 0 {
		_ = m.srv.lines.SendProtoToLine(on.LineID, uproto.TypeFormMarriageRelation, &uproto.FormMarriageRelation{
			MarryId:      cm.MarryId,
			MarryStatus:  cm.MarryStatus,
			SpouseId:     cm.Husband,
			Roleid:       cm.Wife,
			WeddingIndex: cm.WeddingIndex,
		})
	}
}

// HandleGetCoupleLineInfo handles GS->Ctrl GetCoupleLineInfo RPC (895) by querying
// GetCouplePosInfo RPC (896) on the spouse's GS line. Run in goroutine.
func (m *CoupleManager) HandleGetCoupleLineInfo(linePeer *PeerConn, xid uint32, body []byte) {
	var req uproto.GetCoupleLineInfoReq
	if err := decodeProto(body, &req); err != nil {
		_ = linePeer.SendRPCResponse(uproto.TypeGetCoupleLineInfo, xid, &uproto.GetCoupleLineInfoRes{Retcode: 37})
		return
	}
	spouseOn, ok := m.srv.roles.GetOnline(req.SpouseId)
	if !ok || spouseOn.LineID <= 0 {
		_ = linePeer.SendRPCResponse(uproto.TypeGetCoupleLineInfo, xid, &uproto.GetCoupleLineInfoRes{Retcode: 37})
		return
	}
	cm, hasCouple := m.ensureCoupleLoaded(req.SpouseId)
	if !hasCouple || cm.MarryStatus == marryStateSingle ||
		!((cm.Husband == req.Roleid && cm.Wife == req.SpouseId) || (cm.Wife == req.Roleid && cm.Husband == req.SpouseId)) {
		_ = linePeer.SendRPCResponse(uproto.TypeGetCoupleLineInfo, xid, &uproto.GetCoupleLineInfoRes{Retcode: 38})
		return
	}
	spouseLine := m.srv.lines.PeerForLine(spouseOn.LineID)
	if spouseLine == nil {
		_ = linePeer.SendRPCResponse(uproto.TypeGetCoupleLineInfo, xid, &uproto.GetCoupleLineInfoRes{Retcode: 37})
		return
	}
	posBytes, err := spouseLine.CallRPCSync(uproto.TypeGetCouplePosInfo, &uproto.GetCouplePosInfoReq{
		Roleid: req.SpouseId,
	}, 5*time.Second)
	if err != nil {
		_ = linePeer.SendRPCResponse(uproto.TypeGetCoupleLineInfo, xid, &uproto.GetCoupleLineInfoRes{Retcode: 37})
		return
	}
	var posRes uproto.GetCouplePosInfoRes
	if decodeProto(posBytes, &posRes) != nil {
		_ = linePeer.SendRPCResponse(uproto.TypeGetCoupleLineInfo, xid, &uproto.GetCoupleLineInfoRes{Retcode: 37})
		return
	}
	_ = linePeer.SendRPCResponse(uproto.TypeGetCoupleLineInfo, xid, &uproto.GetCoupleLineInfoRes{
		Retcode:    posRes.Retcode,
		LineId:     spouseOn.LineID,
		WorldTid:   posRes.WorldTid,
		X:          posRes.X,
		Y:          posRes.Y,
		Z:          posRes.Z,
		IsPathMove: posRes.IsPathMove,
	})
}

// HandleRemoveEngagement handles Gate->Ctrl RemoveEngagement (877). Run in goroutine.
func (m *CoupleManager) HandleRemoveEngagement(gatePeer *PeerConn, body []byte) {
	var msg uproto.RemoveEngagement
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	reply := func(rc int32) {
		_ = gatePeer.SendProto(uproto.TypeRemoveEngagementRe, &uproto.RemoveEngagementRe{
			Retcode:    rc,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
		})
	}
	cm, ok := m.ensureCoupleLoaded(msg.Roleid)
	if !ok || cm.MarryId == 0 {
		reply(uproto.ErrMarryID)
		return
	}
	now := m.nowFunc()
	flag := msg.Flag
	if flag == 0 && cm.MarryStatus == marryStateRemoveEngaged {
		flag = 2
	}
	var handle int32
	switch flag {
	case 0: // sponsor remove engagement
		if cm.MarryStatus != marryStateEngagement {
			reply(uproto.ErrMarryStatus)
			return
		}
		handle = coupleHandleRemoveEngagement
	case 1: // sponsor cancels remove engagement
		if cm.MarryStatus != marryStateRemoveEngaged {
			reply(uproto.ErrMarryStatus)
			return
		}
		if msg.Roleid != cm.RemoveEngSponser {
			reply(uproto.ErrNotRemoveEngSponsor)
			return
		}
		handle = coupleHandleRecoverEngagement
	case 2: // confirm remove engagement (partner immediate, sponsor after 24h)
		if cm.MarryStatus != marryStateRemoveEngaged {
			reply(uproto.ErrMarryStatus)
			return
		}
		if msg.Roleid == cm.RemoveEngSponser && now < cm.RemoveEngTimeout {
			reply(uproto.ErrRemoveEngagementNotTimeout)
			return
		}
		handle = coupleHandleConfirmRemoveEng
	default:
		reply(uproto.ErrRemoveEngagementFailed)
		return
	}

	if m.srv.db == nil || !m.srv.db.Connected() {
		reply(uproto.ErrCommunication)
		return
	}
	dbBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBPutCouples, &uproto.DBPutCouplesReq{
		MarryId: cm.MarryId,
		Handle:  handle,
		Husband: msg.Roleid,
	}, 10*time.Second)
	if err != nil {
		reply(uproto.ErrCommunication)
		return
	}
	var dbRes uproto.DBPutCouplesRes
	if decodeProto(dbBytes, &dbRes) != nil {
		reply(uproto.ErrDBDecode)
		return
	}
	if dbRes.Retcode == uproto.ErrSuccess {
		if handle == coupleHandleConfirmRemoveEng {
			m.removeCache(cm.MarryId)
		} else {
			m.putCache(dbRes.Member)
		}
		reply(dbRes.Retcode)
		m.syncToBoth(&dbRes.Member, handle)
		return
	}
	reply(dbRes.Retcode)
}

// HandleDivorce handles Gate->Ctrl Divorce (888). Run in goroutine.
func (m *CoupleManager) HandleDivorce(gatePeer *PeerConn, body []byte) {
	var msg uproto.Divorce
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	reply := func(rc int32) {
		_ = gatePeer.SendProto(uproto.TypeDivorceRe, &uproto.DivorceRe{
			Retcode:    rc,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
		})
	}
	cm, ok := m.ensureCoupleLoaded(msg.Roleid)
	if !ok || cm.MarryId == 0 {
		reply(uproto.ErrMarryID)
		return
	}
	now := m.nowFunc()
	var handle int32
	switch msg.Flag {
	case 0: // sponsor divorce
		if cm.MarryStatus != marryStateMarried {
			reply(uproto.ErrMarryStatus)
			return
		}
		handle = coupleHandleDivorce
	case 1: // sponsor cancels divorce / recovers marriage
		if cm.MarryStatus != marryStateInDivorce {
			reply(uproto.ErrMarryStatus)
			return
		}
		if msg.Roleid != cm.DivorceSponser {
			reply(uproto.ErrNotDivorceSponsor)
			return
		}
		handle = coupleHandleRecoverMarry
	case 2: // confirm divorce (partner immediate, sponsor after 24h)
		if cm.MarryStatus != marryStateInDivorce {
			reply(uproto.ErrMarryStatus)
			return
		}
		if msg.Roleid == cm.DivorceSponser && now < cm.DivorceTimeout {
			reply(uproto.ErrDivorceNotTimeout)
			return
		}
		handle = coupleHandleConfirmDivorce
	default:
		reply(uproto.ErrDivorceFailed)
		return
	}

	if m.srv.db == nil || !m.srv.db.Connected() {
		reply(uproto.ErrCommunication)
		return
	}
	dbBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBPutCouples, &uproto.DBPutCouplesReq{
		MarryId: cm.MarryId,
		Handle:  handle,
		Husband: msg.Roleid,
	}, 10*time.Second)
	if err != nil {
		reply(uproto.ErrCommunication)
		return
	}
	var dbRes uproto.DBPutCouplesRes
	if decodeProto(dbBytes, &dbRes) != nil {
		reply(uproto.ErrDBDecode)
		return
	}
	reply(dbRes.Retcode)
	if dbRes.Retcode == uproto.ErrSuccess {
		if handle == coupleHandleConfirmDivorce {
			m.removeCache(cm.MarryId)
		} else {
			m.putCache(dbRes.Member)
		}
		m.syncToBoth(&dbRes.Member, handle)
	}
}

// weddingCostFor is CoupleMgr::GetWeddingCost; false: there is no such wedding
// (or no COUPLE_CONFIG to take the price from).
func (m *CoupleManager) weddingCostFor(oldIdx, newIdx int32) (costType, costNum int32, ok bool) {
	cfg, ok := m.weddingCost(newIdx)
	if !ok {
		return 0, 0, false
	}
	if oldIdx < 0 {
		return cfg.CostType, cfg.CostNum, true
	}
	return cfg.UpgradeType, cfg.UpgradeNum, true
}

// HandleSelectWedding handles GS->Ctrl SelectWedding (880). Run in goroutine.
func (m *CoupleManager) HandleSelectWedding(linePeer *PeerConn, body []byte) {
	var msg uproto.SelectWedding
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	cm, ok := m.ensureCoupleLoaded(msg.Roleid)
	if !ok || cm.MarryStatus != marryStateEngagement {
		m.sendVDataEndSync(linePeer, msg.Roleid, uproto.ErrMarryStatus, msg.Vdata)
		return
	}
	if m.srv.db == nil || !m.srv.db.Connected() {
		m.sendVDataEndSync(linePeer, msg.Roleid, uproto.ErrCommunication, msg.Vdata)
		return
	}
	costType, costNum, ok := m.weddingCostFor(cm.WeddingIndex, msg.Index)
	if !ok || msg.Index <= cm.WeddingIndex {
		m.sendVDataEndSync(linePeer, msg.Roleid, uproto.ErrNoSelectWedding, msg.Vdata)
		return
	}
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBSelectWedding, &uproto.DBSelectWeddingReq{
		Roleid:   msg.Roleid,
		MarryId:  cm.MarryId,
		CostType: costType,
		CostNum:  costNum,
		Index:    msg.Index,
		Vdata:    msg.Vdata,
	}, 10*time.Second)
	if err != nil {
		m.sendVDataEndSync(linePeer, msg.Roleid, uproto.ErrCommunication, msg.Vdata)
		return
	}
	var res uproto.DBSelectWeddingRes
	if decodeProto(resBytes, &res) != nil {
		m.sendVDataEndSync(linePeer, msg.Roleid, uproto.ErrDBDecode, msg.Vdata)
		return
	}
	m.sendVDataEndSync(linePeer, msg.Roleid, res.Retcode, res.Vdata)
	if res.Retcode == uproto.ErrSuccess {
		m.putCache(res.Member)
		_ = linePeer.SendProto(uproto.TypeSyncSelectWedding, &uproto.SyncSelectWedding{
			Roleid: msg.Roleid,
			Cost:   costNum,
		})
		m.syncToBoth(&res.Member, coupleHandleSelectWedding)
	}
}

// HandleWeddingInvitation handles GS/Gate->Ctrl WeddingInvitation (890). Run in goroutine.
func (m *CoupleManager) HandleWeddingInvitation(peer *PeerConn, body []byte) {
	var msg uproto.WeddingInvitation
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var vdata uproto.VitalRoleData
	hasVdata := len(msg.Vdata) > 0
	if hasVdata {
		if decodeProto(msg.Vdata, &vdata) != nil {
			m.sendVDataEndSync(peer, msg.Roleid, uproto.ErrDBDecode, vdata)
			return
		}
	}

	cm, ok := m.ensureCoupleLoaded(msg.Roleid)
	if !ok || (cm.MarryStatus != marryStateEngagement && cm.MarryStatus != marryStateMarried) {
		if hasVdata {
			m.sendVDataEndSync(peer, msg.Roleid, uproto.ErrMarryStatus, vdata)
		}
		return
	}
	if m.srv.db == nil || !m.srv.db.Connected() {
		if hasVdata {
			m.sendVDataEndSync(peer, msg.Roleid, uproto.ErrCommunication, vdata)
		}
		return
	}

	cfg, ok := m.weddingCost(cm.WeddingIndex)
	if !ok {
		if hasVdata {
			m.sendVDataEndSync(peer, msg.Roleid, uproto.ErrNoSelectWedding, vdata)
		}
		return
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBWeddingInvitation, &uproto.DBWeddingInvitationReq{
		Roleid:  msg.Roleid,
		MarryId: cm.MarryId,
		CostNum: cfg.InviteCost,
		Time:    msg.Time,
		Title:   msg.Title,
		Content: msg.Context,
		Vdata:   vdata,
		Flag:    msg.Flag,
	}, 10*time.Second)
	if err != nil {
		if hasVdata {
			m.sendVDataEndSync(peer, msg.Roleid, uproto.ErrCommunication, vdata)
		}
		return
	}
	var res uproto.DBWeddingInvitationRes
	if decodeProto(resBytes, &res) != nil {
		if hasVdata {
			m.sendVDataEndSync(peer, msg.Roleid, uproto.ErrDBDecode, vdata)
		}
		return
	}
	if hasVdata {
		m.sendVDataEndSync(peer, msg.Roleid, res.Retcode, res.Vdata)
	}
	if res.Retcode == uproto.ErrSuccess {
		m.putCache(res.Member)
		if online, on := m.srv.roles.GetOnline(msg.Roleid); on && online.LineID > 0 {
			_ = m.srv.lines.SendProtoToLine(online.LineID, uproto.TypeSyncWeddingInvitation, &uproto.SyncWeddingInvitation{
				Roleid: msg.Roleid,
				Cost:   cfg.InviteCost,
			})
		}
		m.syncToBoth(&res.Member, coupleHandleMail)
		for i := range res.Headers { // PostOffice::AddNewMail for every guest
			to := res.Headers[i].Receiver
			if recOn, on := m.srv.roles.GetOnline(to); on && recOn.GateSID != 0 {
				_ = m.srv.gates.SendProtoToGate(recOn.GateSID, uproto.TypeAnnounceNewMail, &uproto.AnnounceNewMail{
					Roleid:     to,
					UclientSid: recOn.UclientSid,
				})
			}
		}
	}
}

// HandleGetWeddingIndex handles GS->Ctrl GetWeddingIndex (892).
func (m *CoupleManager) HandleGetWeddingIndex(linePeer *PeerConn, body []byte) {
	var msg uproto.GetWeddingIndex
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	idx := int32(-1)
	if cm, ok := m.ensureCoupleLoaded(msg.Roleid); ok && cm.MarryStatus != marryStateSingle {
		idx = cm.WeddingIndex
	}
	_ = linePeer.SendProto(uproto.TypeGetWeddingIndexRe, &uproto.GetWeddingIndexRe{
		WeddingIndex: idx,
		Roleid:       msg.Roleid,
	})
}

// HandleSendCoupleModify handles GS->Ctrl SendCoupleModify (894). Run in goroutine.
func (m *CoupleManager) HandleSendCoupleModify(_ *PeerConn, body []byte) {
	var msg uproto.SendCoupleModify
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	cm, ok := m.ensureCoupleLoaded(msg.Roleid)
	if !ok || cm.MarryId == 0 || cm.MarryStatus == marryStateSingle {
		return
	}
	newIntimacy := msg.Intimacy
	if msg.IntimacyInc != 0 {
		newIntimacy = cm.Intimacy + msg.IntimacyInc
	}
	if newIntimacy < 0 {
		newIntimacy = 0
	}
	if m.srv.db == nil || !m.srv.db.Connected() {
		return
	}
	dbBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBPutCouples, &uproto.DBPutCouplesReq{
		MarryId:  cm.MarryId,
		Handle:   0,
		Husband:  cm.Husband,
		Wife:     cm.Wife,
		Intimacy: newIntimacy,
	}, 10*time.Second)
	if err != nil {
		return
	}
	var dbRes uproto.DBPutCouplesRes
	if decodeProto(dbBytes, &dbRes) == nil && dbRes.Retcode == uproto.ErrSuccess {
		m.putCache(dbRes.Member)
		m.syncToBoth(&dbRes.Member, 0)
	}
}

// OnRenameRole updates cached/persisted couple member names on role rename.
func (m *CoupleManager) OnRenameRole(roleID int64, newName []byte) {
	cm, ok := m.ensureCoupleLoaded(roleID)
	if !ok || cm.MarryId == 0 || cm.MarryStatus == marryStateSingle {
		return
	}
	if m.srv.db == nil || !m.srv.db.Connected() {
		return
	}
	dbBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBPutCouples, &uproto.DBPutCouplesReq{
		MarryId: cm.MarryId,
		Handle:  coupleHandleNameChg,
		Husband: roleID,
		Name:    newName,
	}, 10*time.Second)
	if err != nil {
		return
	}
	var dbRes uproto.DBPutCouplesRes
	if decodeProto(dbBytes, &dbRes) == nil && dbRes.Retcode == uproto.ErrSuccess {
		m.putCache(dbRes.Member)
		m.syncToBoth(&dbRes.Member, coupleHandleNameChg)
	}
}
