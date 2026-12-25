package ctrl

import (
	"log"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// home_instance.go (2026-12-07): home config from data_base.bytes and the
// home instance enter / close of the original ctrl.
//
//   - HOME_CONFIG (data type 103) keyed by house_id (HomeManager::LoadTemplate,
//     GetHomeConfig: house ids above 19 use the house_id -1 record of the
//     normal houses). GHouseInfoGet_Re takes Tid = record id and HouseType =
//     landmark_type from it (GHouseInfoGet::GetRe; no config -> retcode 485).
//   - CommonCommand 7 g2c_enter_home {p1_64 owner, p2_64 visitor} ->
//     InstanceManager::EnterHome: HomeManager::CheckAccess (house owned, not
//     locked, maintain_statu 0; owner always; else statu 2 and the access bits
//     1 couple, 2 friend, 4 league mate, 8 team mate, 0x10 everyone else),
//     refusal -> CommonCommand 7 {visitor, owner, ret} to the visitor's line.
//     An open home instance: -1 while it is being created, 487 while it
//     closes; status 5 (close asked) goes back to 3 with CommonCommand 6
//     {owner, instance, tid} to the home line; then PlayerChangeLine reason 25
//     into the instance. No instance: InstanceCreateRequest {from 3, platform
//     -1, world type 7, tid 9608, creator owner, real creator visitor}, and on
//     success (OnHomeInstanceCreate) the visitor goes in with reason 25.
//   - CommonCommand 8 g2c_preclose_home {owner} -> RequestCloseInstance:
//     status 0 -> 5, 3 -> 0.
//   - CommonCommand 9 g2c_close_home {owner, instance} -> OnHomeInstanceClose:
//     unknown or stray instance -> CommonCommand 6 {owner, instance, tid, 1}
//     (close it); status 0/3 -> 0 and CommonCommand 6 {.., 0} (keep); status
//     5/6 -> 6 and CommonCommand 6 {.., 1}.
//   - InstanceDestroy / InstanceStatusSync 0 forget the home instance.
//
// Not ported yet: decoration (IsDecorating, 493), auctions, maids, mines,
// gift bags, visitor messages (need the DB home RPCs).

const (
	homeInstanceTID       int32 = 9608 // 0x2588 in InstanceManager::EnterHome
	homeInstanceWorldType int32 = 7
	homeEnterReason       int32 = 25
	homeRetClosing        int32 = 487 // 0x1e7
	homeRetNoAccess       int32 = 8
	homeRetNoConfig       int32 = 485 // 0x1e5 GHouseInfoGet_Re
	homeConfigMaxSpecial  int32 = 19  // GetHomeConfig: id > 19 -> -1

	commonCmdHomeKeep    int32 = 6
	commonCmdEnterHome   int32 = 7
	commonCmdPreCloseHom int32 = 8
	commonCmdCloseHome   int32 = 9

	homeStActive   uint8 = 0
	homeStReopened uint8 = 3
	homeStCloseAsk uint8 = 5
	homeStClosing  uint8 = 6
)

type homeConfig struct {
	tid       int32
	houseType int32
}

type homeInst struct {
	tid     int32
	line    int32
	inst    uint32
	pending bool
	status  uint8
	visitor int64
	since   time.Time
}

type homeState struct {
	mu      sync.Mutex
	loaded  bool
	configs map[int32]homeConfig
	insts   map[int64]*homeInst
}

func newHomeState() *homeState {
	return &homeState{insts: map[int64]*homeInst{}}
}

// homeConfigsFrom reads HOME_CONFIG keyed by house_id.
func homeConfigsFrom(el *gamedata.Elements) map[int32]homeConfig {
	out := map[int32]homeConfig{}
	eachRecord(el, "HOME_CONFIG", func(r *gamedata.Record) {
		out[recInt(r, "house_id")] = homeConfig{tid: int32(r.ID), houseType: recInt(r, "landmark_type")}
	})
	return out
}

func (s *Server) home() *homeState { return s.ext.home }

// homeConfig is HomeManager::GetHomeConfig. Without data_base.bytes (no
// configs at all) every house gets {0, -1} and ok, so the house list keeps
// working as before (Tid 0, HouseType = HomeType, see appendHouse).
func (s *Server) homeConfig(houseID int32) (homeConfig, bool) {
	h := s.home()
	h.mu.Lock()
	if !h.loaded {
		h.loaded = true
		if el, err := s.elements(); err == nil {
			h.configs = homeConfigsFrom(el)
		}
		log.Printf("ctrl[home] %d home configs from data_base", len(h.configs))
	}
	cfgs := h.configs
	h.mu.Unlock()
	if len(cfgs) == 0 {
		return homeConfig{tid: 0, houseType: -1}, true
	}
	if houseID > homeConfigMaxSpecial {
		houseID = -1
	}
	c, ok := cfgs[houseID]
	return c, ok
}

// homeCommonCommand handles CommonCommand 7/8/9 from a GS line.
func (s *Server) homeCommonCommand(p *PeerConn, body []byte) bool {
	var msg uproto.CommonCommand
	if err := decodeProto(body, &msg); err != nil {
		return false
	}
	switch msg.Cmd {
	case commonCmdEnterHome:
		go s.homeEnter(msg.P2_64, msg.P1_64) // g2c_enter_home: p1_64 visitor, p2_64 owner
	case commonCmdPreCloseHom:
		s.homePreClose(msg.P1_64)
	case commonCmdCloseHome:
		s.homeClose(msg.P1_64, uint32(msg.P2_64), s.lines.LineIDForPeer(p))
	default:
		return s.homeGiftCommonCommand(p, &msg) // home_gift.go: 13..19
	}
	return true
}

func (s *Server) homeCC(line int32, cmd int32, l1, l2 int64, i1, i2 int32) {
	if line <= 0 {
		return
	}
	_ = s.lines.SendProtoToLine(line, uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: cmd, P1_64: l1, P2_64: l2, P1: i1, P2: i2})
}

// homeHouseOf finds the house owned by the role (HomeManager::GetRoleIndex).
func (m *HouseManager) homeHouseOf(owner int64) (uproto.HouseInfo, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, hi := range m.houses {
		if hi.OwnerId == owner && owner > 0 {
			return hi, true
		}
	}
	return uproto.HouseInfo{}, false
}

// homeCheckAccess is HomeManager::CheckAccess (House.lock is not kept here).
func (s *Server) homeCheckAccess(owner, visitor int64) bool {
	hi, ok := s.ext.house.homeHouseOf(owner)
	if !ok || hi.MaintainStatu != 0 {
		return false
	}
	if owner == visitor {
		return true
	}
	if hi.Statu != 2 {
		return false
	}
	stranger := true
	check := func(rel bool, bit uint8) (bool, bool) {
		if !rel {
			return false, false
		}
		if hi.Access&bit != 0 {
			return true, true
		}
		stranger = false
		return false, true
	}
	if ok, _ := check(s.homeIsCouple(owner, visitor), 0x1); ok {
		return true
	}
	if ok, _ := check(s.homeIsFriend(owner, visitor), 0x2); ok {
		return true
	}
	if ok, _ := check(s.homeIsLeaguemate(owner, visitor), 0x4); ok {
		return true
	}
	if ok, _ := check(s.teams != nil && s.teams.IsTeammate(owner, visitor), 0x8); ok {
		return true
	}
	return hi.Access&0x10 != 0 && stranger
}

func (s *Server) homeIsCouple(a, b int64) bool {
	if s.couples == nil {
		return false
	}
	cm, ok := s.couples.getByRole(a)
	return ok && cm.MarryId > 0 && ((cm.Husband == a && cm.Wife == b) || (cm.Wife == a && cm.Husband == b))
}

func (s *Server) homeIsFriend(a, b int64) bool {
	for _, pair := range [][2]int64{{a, b}, {b, a}} {
		if fl, ok := s.roles.GetFriendsCopy(pair[0]); ok {
			for _, f := range fl.Friends {
				if f.Roleid == pair[1] {
					return true
				}
			}
		}
	}
	return false
}

func (s *Server) homeIsLeaguemate(a, b int64) bool {
	if s.leagues == nil {
		return false
	}
	la := s.leagues.LeagueIDForRole(a)
	return la > 0 && la == s.leagues.LeagueIDForRole(b)
}

// homeLeaveQueues is TeamPlatformDisband / ClearPlayerAllInstanceEnroll.
func (s *Server) homeLeaveQueues(roleID int64) {
	s.bloodRemoveRole(roleID)
	if s.platform != nil {
		s.platform.mu.Lock()
		s.platform.removeRoleLocked(roleID, -1, 0)
		s.platform.mu.Unlock()
	}
}

func (s *Server) homeMoveIn(visitor int64, hi *homeInst) {
	o, ok := s.roles.GetOnline(visitor)
	if !ok || o.LineID <= 0 {
		return
	}
	s.homeLeaveQueues(visitor)
	_ = s.lines.SendProtoToLine(o.LineID, uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
		Roleid: visitor, UclientSid: o.UclientSid, LineID: hi.line,
		WorldPos: uproto.UCoordinate{WorldID: hi.inst}, WorldTid: hi.tid, Reason: homeEnterReason})
}

// homeEnter is InstanceManager::EnterHome. Returns the original retcode.
func (s *Server) homeEnter(owner, visitor int64) int32 {
	if s.cfg.CentralCS {
		return -2
	}
	o, online := s.roles.GetOnline(visitor)
	if !s.homeCheckAccess(owner, visitor) {
		if online {
			s.homeCC(o.LineID, commonCmdEnterHome, visitor, owner, 0, 0)
		}
		return homeRetNoAccess
	}
	if !online {
		return -1
	}
	if visitor != owner && s.homeIsDecorating(owner) { // IsDecorating -> 493 (home_decor.go)
		s.homeCC(o.LineID, commonCmdEnterHome, visitor, owner, homeRetDecorating, 0)
		return homeRetDecorating
	}
	h := s.home()
	h.mu.Lock()
	hi := h.insts[owner]
	if hi != nil && !hi.pending && s.lines.PeerForLine(hi.line) == nil {
		delete(h.insts, owner) // its line is gone
		hi = nil
	}
	if hi != nil && hi.pending && time.Since(hi.since) > 30*time.Second {
		delete(h.insts, owner)
		hi = nil
	}
	if hi != nil {
		ret := int32(0)
		switch {
		case hi.pending:
			ret = -1
		case hi.status == homeStClosing:
			ret = homeRetClosing
		}
		if ret != 0 {
			h.mu.Unlock()
			s.homeCC(o.LineID, commonCmdEnterHome, visitor, owner, ret, 0)
			return ret
		}
		keep := hi.status == homeStCloseAsk
		if keep {
			hi.status = homeStReopened
		}
		cp := *hi
		h.mu.Unlock()
		if keep {
			s.homeCC(cp.line, commonCmdHomeKeep, owner, int64(cp.inst), cp.tid, 0)
		}
		s.homeMoveIn(visitor, &cp)
		return 0
	}
	hi = &homeInst{tid: homeInstanceTID, pending: true, visitor: visitor, since: time.Now()}
	h.insts[owner] = hi
	h.mu.Unlock()

	ri := uproto.InstanceRoleInfo{Roleid: owner, SrcClusterID: s.cfg.ClusterID}
	if owner == visitor {
		ri.Name, ri.Level, ri.Prof, ri.Gender = o.Name, o.Level, o.Prof, o.Gender
	}
	ret, line, inst := s.homeCreateInstance(owner, visitor, ri)
	h.mu.Lock()
	if h.insts[owner] != hi {
		h.mu.Unlock()
		return ret
	}
	if ret != 0 {
		delete(h.insts, owner)
		h.mu.Unlock()
		s.homeCC(o.LineID, commonCmdEnterHome, visitor, owner, ret, 0)
		return ret
	}
	hi.pending, hi.line, hi.inst, hi.status = false, line, inst, homeStActive
	cp := *hi
	h.mu.Unlock()
	go s.homeFurnLoad(owner)   // GetHomeInstanceInfo (home_furniture.go)
	s.homeMoveIn(visitor, &cp) // OnHomeInstanceCreate
	return 0
}

// homeCreateInstance sends InstanceCreate {from 3} to the line hosting the
// home instance (CreateInstance -> SelectInstanceServer).
func (s *Server) homeCreateInstance(owner, visitor int64, ri uproto.InstanceRoleInfo) (int32, int32, uint32) {
	line, worldTid := s.insts.PickHostLine(homeInstanceTID, s.lines)
	for _, id := range []int64{owner, visitor} { // ChooseOptimizeServer: the line of the creator, when it can
		if o, ok := s.roles.GetOnline(id); ok && s.insts.Hosts(homeInstanceTID, o.LineID) {
			line = o.LineID
			break
		}
	}
	peer := s.lines.PeerForLine(line)
	if line <= 0 || peer == nil {
		log.Printf("ctrl[home] no line for home instance tid=%d owner=%d", homeInstanceTID, owner)
		return -1, 0, 0
	}
	req := &uproto.InstanceCreateReq{From: 3, PlatformType: -1, WorldType: homeInstanceWorldType, TID: homeInstanceTID,
		CreatorID: owner, RoleList: []uproto.InstanceRoleInfo{ri}, RealCreatorID: visitor}
	resBytes, err := peer.CallRPCSync(uproto.TypeInstanceCreate, req, 10*time.Second)
	if err != nil {
		log.Printf("ctrl[home] InstanceCreate owner=%d: %v", owner, err)
		return -1, 0, 0
	}
	var res uproto.InstanceCreateRes
	if decodeProto(resBytes, &res) != nil {
		return -1, 0, 0
	}
	if res.Retcode != 0 || res.InstanceID == 0 {
		log.Printf("ctrl[home] InstanceCreate owner=%d ret=%d", owner, res.Retcode)
		if res.Retcode == 0 {
			return -1, 0, 0
		}
		return res.Retcode, 0, 0
	}
	if worldTid <= 0 {
		worldTid = homeInstanceTID
	}
	s.insts.PutActive(&activeInstance{instanceID: res.InstanceID, tid: homeInstanceTID, worldTid: worldTid,
		worldType: homeInstanceWorldType, lineID: line, creatorID: owner})
	log.Printf("ctrl[home] home instance owner=%d visitor=%d line=%d inst=%d", owner, visitor, line, res.InstanceID)
	return 0, line, res.InstanceID
}

// homePreClose is g2c_preclose_home -> RequestCloseInstance.
func (s *Server) homePreClose(owner int64) {
	h := s.home()
	h.mu.Lock()
	defer h.mu.Unlock()
	hi := h.insts[owner]
	if hi == nil || hi.pending {
		return
	}
	switch hi.status {
	case homeStActive:
		hi.status = homeStCloseAsk
	case homeStReopened:
		hi.status = homeStActive
	}
}

// homeClose is g2c_close_home -> OnHomeInstanceClose.
func (s *Server) homeClose(owner int64, inst uint32, srcLine int32) {
	h := s.home()
	h.mu.Lock()
	hi := h.insts[owner]
	if hi == nil || hi.pending || hi.line != srcLine || hi.inst != inst {
		tid := int32(0)
		if hi != nil {
			tid = hi.tid
		}
		h.mu.Unlock()
		s.homeCC(srcLine, commonCmdHomeKeep, owner, int64(inst), tid, 1)
		return
	}
	var flag int32
	switch hi.status {
	case homeStActive, homeStReopened:
		hi.status = homeStActive
	case homeStCloseAsk, homeStClosing:
		hi.status = homeStClosing
		flag = 1
	default:
		h.mu.Unlock()
		return
	}
	line, tid := hi.line, hi.tid
	h.mu.Unlock()
	s.homeCC(line, commonCmdHomeKeep, owner, int64(inst), tid, flag)
}

// homeOnInstanceGone forgets a closed home instance (InstanceClose -> RemoveInstance).
func (s *Server) homeOnInstanceGone(inst uint32) {
	if inst == 0 || s.ext == nil || s.ext.home == nil {
		return
	}
	h := s.home()
	h.mu.Lock()
	var gone []int64
	for owner, hi := range h.insts {
		if !hi.pending && hi.inst == inst {
			delete(h.insts, owner)
			gone = append(gone, owner)
		}
	}
	h.mu.Unlock()
	for _, owner := range gone {
		s.homeFurnDrop(owner) // home_furniture.go
	}
}

// HomeInstanceView is for the admin panel.
type HomeInstanceView struct {
	Owner    int64  `json:"owner"`
	Line     int32  `json:"line"`
	Instance uint32 `json:"instance"`
	Status   uint8  `json:"status"`
	Pending  bool   `json:"pending"`
}

// AdminHomeInstances lists the open home instances.
func (s *Server) AdminHomeInstances() []HomeInstanceView {
	h := s.home()
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]HomeInstanceView, 0, len(h.insts))
	for owner, hi := range h.insts {
		out = append(out, HomeInstanceView{Owner: owner, Line: hi.line, Instance: hi.inst, Status: hi.status, Pending: hi.pending})
	}
	return out
}
