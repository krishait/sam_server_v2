package ctrl

import (
	"encoding/binary"
	"log"
	"sort"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// central_camp_instance.go implements CampInstanceManager for centralcs=1
// (`cross`), matching the original C++ ctrl:
//   - PlayerEnterCamp -> IsOpenTime -> GetCampID -> NeedCreate / CreateInstance
//     (From=4, PlatformType=10, WorldType=9, TID=10604, DataWrapper Param) ->
//     PlayerEnterCamp_Re to the source cluster;
//   - PlayerLogin on central routes to the assigned instance line with LoginType 28;
//   - NotifyCampStatus(2) & instance close trigger CrossReturn (ChangeCS flag=2);
//   - DecLoadBalanceInfo removes roles cleanly on logout or InstanceLeave.

const (
	campInstanceTID       int32 = 10604 // 0x296c
	campInstanceFrom      uint8 = 4
	campInstanceWorldType int32 = 9

	errCampNoLine    int32 = 0x219 // 537
	errCampNotOpen   int32 = 0x21a // 538
	errCampAlreadyIn int32 = 0x21d // 541

	campLineInstanceLimit = 10
	campEnterPendingTTL   = 2 * time.Minute
)

type campBattleInstConfig struct {
	OpenAlways   bool
	StartSec     int32
	EndSec       int32
	PlayerLimit  int
	Ratio        int
	MinThreshold int
}

type campRoleInfo struct {
	Camp       int32
	FightValue uint32
	AccountID  []byte
	SrcCluster int32
}

type campInstKey struct {
	LineID     int32
	InstID     uint32
	ReservedAt time.Time
}

type campInstInfo struct {
	Layer   uint8
	Status  int32
	LineID  int32
	InstID  uint32
	Camp1   map[int64]campRoleInfo
	Camp2   map[int64]campRoleInfo
	Camp1FV uint64
	Camp2FV uint64
}

type campInstanceManager struct {
	srv *Server

	cfgOnce sync.Once
	cfg     campBattleInstConfig
	nowFn   func() time.Time

	mu          sync.RWMutex
	lines       map[int32]map[uint32]*campInstInfo
	roleToInst  map[int64]campInstKey
	closedRoles map[int64]time.Time
}

func newCampInstanceManager(srv *Server) *campInstanceManager {
	return &campInstanceManager{
		srv:         srv,
		nowFn:       time.Now,
		lines:       make(map[int32]map[uint32]*campInstInfo),
		roleToInst:  make(map[int64]campInstKey),
		closedRoles: make(map[int64]time.Time),
	}
}

func (s *Server) campInstMgr() *campInstanceManager {
	s.campInstOnce.Do(func() {
		s.campInst = newCampInstanceManager(s)
	})
	return s.campInst
}

func (m *campInstanceManager) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

func (m *campInstanceManager) config() campBattleInstConfig {
	m.cfgOnce.Do(func() {
		m.cfg = campBattleInstConfig{
			OpenAlways:   true,
			PlayerLimit:  60,
			Ratio:        20,
			MinThreshold: 10,
		}
		if m.srv == nil || m.srv.cfg.BaseDataPath == "" {
			return
		}
		el, err := m.srv.elements()
		if err != nil {
			return
		}
		eachRecord(el, "CAMP_BATTLE_CONFIG", func(r *gamedata.Record) {
			if len(r.Raw) < 0x44 {
				return
			}
			st := weekdayTimeSec(binary.LittleEndian.Uint32(r.Raw[8:]))
			et := weekdayTimeSec(binary.LittleEndian.Uint32(r.Raw[12:]))
			lim := int(int32(binary.LittleEndian.Uint32(r.Raw[0x38:])))
			rat := int(int32(binary.LittleEndian.Uint32(r.Raw[0x3c:])))
			minT := int(int32(binary.LittleEndian.Uint32(r.Raw[0x40:])))
			if lim > 0 {
				m.cfg.PlayerLimit = lim
			}
			if rat >= 0 {
				m.cfg.Ratio = rat
			}
			if minT >= 0 {
				m.cfg.MinThreshold = minT
			}
			if st != 0 || et != 0 {
				m.cfg.OpenAlways = false
				m.cfg.StartSec = st
				m.cfg.EndSec = et
			}
		})
	})
	return m.cfg
}

// setTestConfig overrides CAMP_BATTLE_CONFIG for unit tests.
func (m *campInstanceManager) setTestConfig(cfg campBattleInstConfig) {
	m.cfgOnce.Do(func() {})
	m.cfg = cfg
}

func (m *campInstanceManager) isOpenTime() bool {
	cfg := m.config()
	if cfg.OpenAlways {
		return true
	}
	now := m.now()
	sec := int32(now.Hour()*3600 + now.Minute()*60 + now.Second())
	if cfg.StartSec <= cfg.EndSec {
		return sec >= cfg.StartSec && sec <= cfg.EndSec
	}
	return sec >= cfg.StartSec || sec <= cfg.EndSec
}

func campLayer(level uint8) uint8 {
	if level > 69 {
		return 1
	}
	return 0
}

func (info *campInstInfo) getCampID(roleID int64) int32 {
	if _, ok := info.Camp1[roleID]; ok {
		return 1
	}
	if _, ok := info.Camp2[roleID]; ok {
		return 2
	}
	return 0
}

func (info *campInstInfo) isLimit(campID int32, level uint8, cfg campBattleInstConfig) bool {
	if info.Status == 2 || info.Layer != campLayer(level) {
		return true
	}
	total := len(info.Camp1) + len(info.Camp2)
	if total <= cfg.MinThreshold {
		return false
	}
	if total >= cfg.PlayerLimit {
		return true
	}
	sumFV := info.Camp1FV + info.Camp2FV
	if sumFV == 0 {
		return false
	}
	pct1 := int(float32(info.Camp1FV) * 100.0 / float32(sumFV))
	pct2 := 100 - pct1
	if campID == 1 {
		return pct2+cfg.Ratio < pct1
	}
	if campID == 2 {
		return pct1+cfg.Ratio < pct2
	}
	return true
}

func (info *campInstInfo) add(roleID int64, campID int32, fv uint32, aid []byte, clusterID int32) {
	r := campRoleInfo{
		Camp:       campID,
		FightValue: fv,
		AccountID:  append([]byte(nil), aid...),
		SrcCluster: clusterID,
	}
	if campID == 1 {
		if old, ok := info.Camp1[roleID]; ok {
			info.Camp1FV -= uint64(old.FightValue)
		}
		info.Camp1[roleID] = r
		info.Camp1FV += uint64(fv)
	} else if campID == 2 {
		if old, ok := info.Camp2[roleID]; ok {
			info.Camp2FV -= uint64(old.FightValue)
		}
		info.Camp2[roleID] = r
		info.Camp2FV += uint64(fv)
	}
}

func (info *campInstInfo) dec(roleID int64) {
	if old, ok := info.Camp1[roleID]; ok {
		if info.Camp1FV >= uint64(old.FightValue) {
			info.Camp1FV -= uint64(old.FightValue)
		} else {
			info.Camp1FV = 0
		}
		delete(info.Camp1, roleID)
	}
	if old, ok := info.Camp2[roleID]; ok {
		if info.Camp2FV >= uint64(old.FightValue) {
			info.Camp2FV -= uint64(old.FightValue)
		} else {
			info.Camp2FV = 0
		}
		delete(info.Camp2, roleID)
	}
}

func encodeCampInstanceParam(clusterID, camp int32, fv uint32, aid []byte, level uint8) []byte {
	// DataWrapper: i32 cluster, i32 camp, i32 fightValue, u32 len(aid) + aid, u8 level.
	buf := make([]byte, 16+len(aid)+1)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(clusterID))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(camp))
	binary.LittleEndian.PutUint32(buf[8:12], fv)
	binary.LittleEndian.PutUint32(buf[12:16], uint32(len(aid)))
	copy(buf[16:16+len(aid)], aid)
	buf[16+len(aid)] = level
	return buf
}

func (m *campInstanceManager) getCampID(roleID int64) int32 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	k, ok := m.roleToInst[roleID]
	if !ok {
		return 0
	}
	if lm := m.lines[k.LineID]; lm != nil {
		if info := lm[k.InstID]; info != nil {
			return info.getCampID(roleID)
		}
	}
	return 0
}

func (m *campInstanceManager) evictStaleReservation(roleID int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	k, ok := m.roleToInst[roleID]
	if !ok {
		return false
	}
	if m.srv != nil && m.srv.roles != nil {
		if _, on := m.srv.roles.GetOnline(roleID); on {
			return false
		}
	}
	if k.ReservedAt.IsZero() || m.now().Sub(k.ReservedAt) < campEnterPendingTTL {
		return false
	}
	delete(m.roleToInst, roleID)
	if lm := m.lines[k.LineID]; lm != nil {
		if info := lm[k.InstID]; info != nil {
			info.dec(roleID)
		}
	}
	log.Printf("ctrl[central-camp] evicted stale reservation role=%d line=%d inst=%d", roleID, k.LineID, k.InstID)
	return true
}

func (m *campInstanceManager) selectLine() int32 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var ids []int32
	if m.srv != nil && m.srv.lines != nil {
		ids = m.srv.lines.LineIDs()
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	bestLine := int32(0)
	bestCount := campLineInstanceLimit
	for _, lid := range ids {
		cnt := len(m.lines[lid])
		if cnt < bestCount {
			bestCount = cnt
			bestLine = lid
		}
	}
	return bestLine
}

func (s *Server) campInstHandleEnter(p *PeerConn, msg *uproto.PlayerEnterCamp) {
	m := s.campInstMgr()
	clusterID := msg.ClusterID
	if clusterID <= 0 && s.centralHub != nil && p != nil {
		clusterID = s.centralHub.ClusterIDForPeer(p)
	}
	sendRe := func(rc int32) {
		re := &uproto.PlayerEnterCampRe{
			Retcode:   rc,
			Roleid:    msg.Roleid,
			ClusterID: clusterID,
		}
		if p != nil {
			_ = p.SendProto(uproto.TypePlayerEnterCampRe, re)
			return
		}
		_ = s.sendToClusterOrCross(clusterID, uproto.TypePlayerEnterCampRe, re)
	}

	if !m.isOpenTime() {
		sendRe(errCampNotOpen)
		return
	}
	if m.getCampID(msg.Roleid) != 0 && !m.evictStaleReservation(msg.Roleid) {
		sendRe(errCampAlreadyIn)
		return
	}

	cfg := m.config()
	m.mu.Lock()
	var pickedLine int32
	var pickedInst uint32
	// Prefer existing open matching instance sorted deterministically by lineID, instID.
	var lineIDs []int32
	for lid := range m.lines {
		if s.lines != nil && !s.lines.HasLine(lid) {
			continue
		}
		lineIDs = append(lineIDs, lid)
	}
	sort.Slice(lineIDs, func(i, j int) bool { return lineIDs[i] < lineIDs[j] })
	for _, lid := range lineIDs {
		lm := m.lines[lid]
		var instIDs []uint32
		for iid := range lm {
			instIDs = append(instIDs, iid)
		}
		sort.Slice(instIDs, func(i, j int) bool { return instIDs[i] < instIDs[j] })
		for _, iid := range instIDs {
			info := lm[iid]
			if !info.isLimit(int32(msg.Camp), msg.Level, cfg) {
				pickedLine = lid
				pickedInst = iid
				info.add(msg.Roleid, int32(msg.Camp), msg.FightValue, msg.Accountid, clusterID)
				m.roleToInst[msg.Roleid] = campInstKey{LineID: lid, InstID: iid, ReservedAt: m.now()}
				delete(m.closedRoles, msg.Roleid)
				break
			}
		}
		if pickedInst != 0 {
			break
		}
	}
	m.mu.Unlock()

	if pickedInst != 0 {
		if s.centralInst != nil {
			s.centralInst.mu.Lock()
			delete(s.centralInst.closedRoles, msg.Roleid)
			s.centralInst.mu.Unlock()
		}
		log.Printf("ctrl[central-camp] assign existing role=%d camp=%d fv=%d -> line=%d inst=%d",
			msg.Roleid, msg.Camp, msg.FightValue, pickedLine, pickedInst)
		sendRe(0)
		return
	}

	go s.campInstCreate(clusterID, *msg, sendRe)
}

func (s *Server) campInstCreate(clusterID int32, msg uproto.PlayerEnterCamp, sendRe func(int32)) {
	m := s.campInstMgr()
	lineID := m.selectLine()
	peer := s.lines.PeerForLine(lineID)
	if lineID <= 0 || peer == nil {
		sendRe(errCampNoLine)
		return
	}

	req := &uproto.InstanceCreateReq{
		From:         campInstanceFrom,
		PlatformType: campPlatformType,
		WorldType:    campInstanceWorldType,
		TID:          campInstanceTID,
		CreatorID:    msg.Roleid,
		RoleList: []uproto.InstanceRoleInfo{{
			Accountid:    append([]byte(nil), msg.Accountid...),
			Roleid:       msg.Roleid,
			Level:        msg.Level,
			SrcClusterID: clusterID,
		}},
		Param: encodeCampInstanceParam(clusterID, int32(msg.Camp), msg.FightValue, msg.Accountid, msg.Level),
	}
	resBytes, err := peer.CallRPCSync(uproto.TypeInstanceCreate, req, 10*time.Second)
	var res uproto.InstanceCreateRes
	if err != nil || decodeProto(resBytes, &res) != nil || res.Retcode != 0 || res.InstanceID == 0 {
		log.Printf("ctrl[central-camp] InstanceCreate failed role=%d line=%d ret=%d err=%v",
			msg.Roleid, lineID, res.Retcode, err)
		sendRe(errCampNoLine)
		return
	}

	s.insts.PutActive(&activeInstance{
		instanceID: res.InstanceID,
		tid:        campInstanceTID,
		worldTid:   campInstanceTID,
		worldType:  campInstanceWorldType,
		lineID:     lineID,
		creatorID:  msg.Roleid,
	})

	m.mu.Lock()
	lm := m.lines[lineID]
	if lm == nil {
		lm = make(map[uint32]*campInstInfo)
		m.lines[lineID] = lm
	}
	info := lm[res.InstanceID]
	if info == nil {
		info = &campInstInfo{
			Layer:  campLayer(msg.Level),
			LineID: lineID,
			InstID: res.InstanceID,
			Camp1:  make(map[int64]campRoleInfo),
			Camp2:  make(map[int64]campRoleInfo),
		}
		lm[res.InstanceID] = info
	}
	info.add(msg.Roleid, int32(msg.Camp), msg.FightValue, msg.Accountid, clusterID)
	m.roleToInst[msg.Roleid] = campInstKey{LineID: lineID, InstID: res.InstanceID, ReservedAt: m.now()}
	delete(m.closedRoles, msg.Roleid)
	m.mu.Unlock()
	if s.centralInst != nil {
		s.centralInst.mu.Lock()
		delete(s.centralInst.closedRoles, msg.Roleid)
		s.centralInst.mu.Unlock()
	}

	log.Printf("ctrl[central-camp] created role=%d camp=%d fv=%d level=%d -> line=%d inst=%d",
		msg.Roleid, msg.Camp, msg.FightValue, msg.Level, lineID, res.InstanceID)
	sendRe(0)
}

func (m *campInstanceManager) lookupLoginRoute(roleID int64) (centralRoleRoute, centralLoginLookupState) {
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	for rid, ts := range m.closedRoles {
		if now.Sub(ts) > centralClosedRoleTTL {
			delete(m.closedRoles, rid)
		}
	}
	k, ok := m.roleToInst[roleID]
	if !ok {
		if _, closed := m.closedRoles[roleID]; closed {
			delete(m.closedRoles, roleID)
			return centralRoleRoute{}, routeClosed
		}
		return centralRoleRoute{}, routeNone
	}
	return centralRoleRoute{
		PlatformType: campPlatformType,
		TID:          campInstanceTID,
		LineID:       k.LineID,
		InstID:       k.InstID,
		LoginType:    loginTypeCamp,
	}, routeFound
}

func (s *Server) campInstNotifyStatus(p *PeerConn, msg *uproto.NotifyCampStatus) {
	if !s.cfg.CentralCS || msg == nil {
		return
	}
	m := s.campInstMgr()
	var back []campRoleTarget
	m.mu.Lock()
	if lm := m.lines[msg.LineID]; lm != nil {
		if info := lm[uint32(msg.InstID)]; info != nil {
			info.Status = msg.Status
			if msg.Status == 2 {
				back = m.collectBackTargetsLocked(info)
			}
		}
	}
	m.mu.Unlock()
	for _, bt := range back {
		if _, on := s.roles.GetOnline(bt.roleID); on && s.cross != nil {
			s.cross.InitiateChangeCS(bt.roleID, 2, campPlatformType, bt.srcCluster)
		}
	}
	if p != nil && s.camp != nil {
		_ = p.SendProto(uproto.TypeAllCampScoreSync, &uproto.AllCampScoreSync{CampScores: s.camp.CampScores()})
	}
}

type campRoleTarget struct {
	roleID     int64
	srcCluster int32
}

func (m *campInstanceManager) collectBackTargetsLocked(info *campInstInfo) []campRoleTarget {
	out := make([]campRoleTarget, 0, len(info.Camp1)+len(info.Camp2))
	for rid, r := range info.Camp1 {
		out = append(out, campRoleTarget{roleID: rid, srcCluster: r.SrcCluster})
	}
	for rid, r := range info.Camp2 {
		out = append(out, campRoleTarget{roleID: rid, srcCluster: r.SrcCluster})
	}
	return out
}

func (s *Server) campInstDecRole(roleID int64) {
	if !s.cfg.CentralCS || roleID <= 0 || s.campInst == nil {
		return
	}
	m := s.campInst
	m.mu.Lock()
	k, ok := m.roleToInst[roleID]
	if ok {
		delete(m.roleToInst, roleID)
		if lm := m.lines[k.LineID]; lm != nil {
			if info := lm[k.InstID]; info != nil {
				info.dec(roleID)
			}
		}
	}
	m.mu.Unlock()
}

func (s *Server) campInstOnClose(instID uint32) {
	s.campInstOnCloseOnLine(0, instID)
}

func (s *Server) campInstOnCloseOnLine(lineID int32, instID uint32) bool {
	if !s.cfg.CentralCS || instID == 0 || s.campInst == nil {
		return false
	}
	m := s.campInst
	var targets []campRoleTarget
	found := false
	m.mu.Lock()
	closeInLine := func(lid int32, lm map[uint32]*campInstInfo) bool {
		if lm == nil {
			return false
		}
		info := lm[instID]
		if info == nil {
			return false
		}
		targets = m.collectBackTargetsLocked(info)
		for _, t := range targets {
			delete(m.roleToInst, t.roleID)
			if _, on := s.roles.GetOnline(t.roleID); !on {
				m.closedRoles[t.roleID] = m.now()
			}
		}
		delete(lm, instID)
		if len(lm) == 0 {
			m.lines[lid] = make(map[uint32]*campInstInfo)
		}
		return true
	}
	if lineID > 0 {
		found = closeInLine(lineID, m.lines[lineID])
	} else {
		for lid, lm := range m.lines {
			if closeInLine(lid, lm) {
				found = true
				break
			}
		}
	}
	m.mu.Unlock()
	for _, t := range targets {
		if _, on := s.roles.GetOnline(t.roleID); on && s.cross != nil {
			s.cross.InitiateChangeCS(t.roleID, 2, campPlatformType, t.srcCluster)
		}
	}
	return found
}

func (s *Server) campInstOnLineDisconnect(lineID int32) {
	if !s.cfg.CentralCS || lineID <= 0 || s.campInst == nil {
		return
	}
	m := s.campInst
	m.mu.Lock()
	lm := m.lines[lineID]
	delete(m.lines, lineID)
	for _, info := range lm {
		for rid := range info.Camp1 {
			delete(m.roleToInst, rid)
			m.closedRoles[rid] = m.now()
		}
		for rid := range info.Camp2 {
			delete(m.roleToInst, rid)
			m.closedRoles[rid] = m.now()
		}
	}
	m.mu.Unlock()
}
