package ctrl

import (
	"bytes"
	"sync"

	"samnet/internal/uproto"
)

// home_decor.go (2026-12-07): furniture, maids, indoor change and decoration
// of the original ctrl HomeManager (second part of the home port).
//
//   - HomeFurnitureBuy 1508 / HomeFurnitureUpgrade 1565 (GS, vital data):
//     owner's house (statu 2) else 483, house lock else 293 -> DB ->
//     VDataEndSync + _Re to GS, SyncFurnitureInfo 1557 to the line of the
//     open home instance, livable / comfort into the house cache.
//   - HomeFurniturePut 1511: DB -> _Re, livable.
//   - GHomeMaidGet 1525 -> DBHomeMaidGet -> VDataEndSync + GHomeMaidGet_Re.
//   - GIndoorUpdate 1550 -> DBIndoorUpdate (tid from INDOOR_CONFIG) ->
//     VDataEndSync + GIndoorUpdate_Re; house home type / livable / next
//     maintain money.
//   - CommonCommand 11 home_decorate {p1_64 owner, p1 on/off} -> reply
//     CommonCommand 9 {owner, 0, ret, flag}; while on, visitors get 493 on
//     enter (InstanceManager::EnterHome IsDecorating).
//   - CommonCommand 12 home_active_maid {p1_64 tid, p2_64 owner} ->
//     DBHomeMaidActive -> CommonCommand 11 {owner, tid, index, ret}.
//
// Gift bags, mines, landmark activation, inventory and debug: home_gift.go.
// Furniture config checks (home type mask, livable point, special furniture)
// and the furniture cache of the open home: home_furniture.go (2026-12-08).
// GS sends the prices; the DB takes the payment.

const (
	homeRetDecorating int32 = 493 // 0x1ed

	commonCmdG2CHomeDecorate  int32 = 11
	commonCmdG2CHomeActiveMid int32 = 12
	commonCmdDecorateRe       int32 = 9  // ctrl -> GS
	commonCmdActiveMaidRe     int32 = 11 // ctrl -> GS
)

type homeDecorState struct {
	mu         sync.Mutex
	decorating map[int64]bool
	instLocked map[int64]bool
	furn       map[int64]*homeFurnCache // home_furniture.go
	furnCfg    map[int32]homeFurnCfg
}

func (s *Server) decor() *homeDecorState {
	m := s.ext.house
	m.mu.Lock()
	defer m.mu.Unlock()
	x := m.hx()
	if x.decor == nil {
		x.decor = &homeDecorState{decorating: map[int64]bool{}, instLocked: map[int64]bool{}, furn: map[int64]*homeFurnCache{}}
	}
	return x.decor
}

func (s *Server) homeIsDecorating(owner int64) bool {
	d := s.decor()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.decorating[owner]
}

// lockHomeInstance is LockHomeInstance (one furniture / maid change at a time).
func (s *Server) lockHomeInstance(owner int64) bool {
	d := s.decor()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.instLocked[owner] {
		return false
	}
	d.instLocked[owner] = true
	return true
}

func (s *Server) unlockHomeInstance(owner int64) {
	d := s.decor()
	d.mu.Lock()
	delete(d.instLocked, owner)
	d.mu.Unlock()
}

// homeLockOwned locks the owner's house and home instance.
func (s *Server) homeLockOwned(owner int64) (houseKey, int32) {
	m := s.ext.house
	m.mu.Lock()
	k, ok := m.ownerIndex(owner)
	if !ok {
		m.mu.Unlock()
		return k, homeRetBadHouse
	}
	if !m.lockHouse(k) {
		m.mu.Unlock()
		return k, homeRetLocked
	}
	m.mu.Unlock()
	if !s.lockHomeInstance(owner) {
		m.unlockHouse(k)
		return k, homeRetLocked
	}
	return k, 0
}

func (s *Server) homeUnlockOwned(k houseKey, owner int64) {
	s.unlockHomeInstance(owner)
	s.ext.house.unlockHouse(k)
}

// homeUnlockOnce returns an unlock of homeLockOwned that runs only once
// (furniture handlers unlock before replying, then defer it for errors).
func (s *Server) homeUnlockOnce(k houseKey, owner int64) func() {
	var once sync.Once
	return func() { once.Do(func() { s.homeUnlockOwned(k, owner) }) }
}

// homeUpdateLivable is UpdateLivableInfo: cache + home line + livable sync.
func (s *Server) homeUpdateLivable(k houseKey, livable float32, comfort int32) {
	m := s.ext.house
	m.mu.Lock()
	hi, ok := m.houses[k]
	if ok {
		hi.LivableValue, hi.ComfortLevel = livable, comfort
		m.houses[k] = hi
	}
	m.mu.Unlock()
	if ok {
		m.syncSingle(k)
		s.homeLivableTop(k, livable) // home_top.go
		s.homeSyncLivable(hi.OwnerId, livable)
		go s.homeSyncHost(hi.OwnerId, -1)
	}
}

// homeSyncFurniture sends SyncFurnitureInfo to the line of the open home instance.
func (s *Server) homeSyncFurniture(owner int64, fs []uproto.FurnitureInfo) {
	h := s.home()
	h.mu.Lock()
	hi := h.insts[owner]
	line := int32(0)
	if hi != nil && !hi.pending {
		line = hi.line
	}
	h.mu.Unlock()
	if line > 0 && len(fs) > 0 {
		s.lines.SendProtoToLine(line, uproto.TypeSyncFurnitureInfo, &uproto.SyncFurnitureInfo{Roleid: owner, FurnitureInfoVector: fs})
	}
}

// homeSyncFurnitureAll is SyncFurnitureInfo with GetFurnitureInfo (the whole
// list of the cache); without a cache only the changed furniture is sent.
func (s *Server) homeSyncFurnitureAll(owner int64, changed []uproto.FurnitureInfo) {
	if all, ok := s.homeFurnList(owner); ok {
		s.homeSyncFurniture(owner, all)
		return
	}
	s.homeSyncFurniture(owner, changed)
}

// homeDecorHandleFrame handles the furniture / maid / indoor protocols.
func (s *Server) homeDecorHandleFrame(p *PeerConn, typeID uint32, body []byte) bool {
	switch typeID {
	case uproto.TypeHomeFurnitureBuy:
		go s.homeFurnitureBuy(p, body)
	case uproto.TypeHomeFurniturePut:
		go s.homeFurniturePut(p, body)
	case uproto.TypeHomeFurnitureUpgrade:
		go s.homeFurnitureUpgrade(p, body)
	case uproto.TypeGHomeMaidGet:
		go s.homeMaidGet(p, body)
	case uproto.TypeGIndoorUpdate:
		go s.homeIndoorUpdate(p, body)
	default:
		return false
	}
	return true
}

// homeDecorCommonCommand handles CommonCommand 11 / 12 from GS.
// The reply goes to the owner's line (the original answers the sending GS,
// which is the owner's line: the owner is the one decorating / in the home).
func (s *Server) homeDecorCommonCommand(msg *uproto.CommonCommand) bool {
	line := int32(0)
	role := msg.P1_64
	if msg.Cmd == commonCmdG2CHomeActiveMid {
		role = msg.P2_64 // g2c_home_active_maid: HomeActiveMaid(tid = p1_64, owner = p2_64)
	}
	if o, ok := s.roles.GetOnline(role); ok {
		line = o.LineID
	}
	switch msg.Cmd {
	case commonCmdG2CHomeDecorate:
		owner, flag := msg.P1_64, msg.P1
		ret := int32(0)
		if s.homeRoleIndoor(owner) == 0 {
			ret = -1
		} else {
			d := s.decor()
			d.mu.Lock()
			if d.instLocked[owner] {
				ret = homeRetLocked
			} else {
				d.decorating[owner] = flag != 0
			}
			d.mu.Unlock()
		}
		s.homeCC(line, commonCmdDecorateRe, owner, 0, ret, flag)
	case commonCmdG2CHomeActiveMid:
		go s.homeActiveMaid(line, msg.P2_64, int32(msg.P1_64))
	default:
		return false
	}
	return true
}

func (s *Server) homeActiveMaid(line int32, owner int64, tid int32) {
	ret, index := int32(0), int32(-1)
	if !s.lockHomeInstance(owner) {
		ret = homeRetLocked
	} else {
		var res uproto.DBHomeMaidActiveRes
		if s.homeDBCall(uproto.TypeDBHomeMaidActive, &uproto.DBHomeMaidActiveReq{Roleid: owner, Tid: tid}, &res) != 0 {
			ret = 2
		} else {
			ret, index = res.Retcode, res.Index
		}
		s.unlockHomeInstance(owner)
	}
	s.homeCC(line, commonCmdActiveMaidRe, owner, int64(tid), index, ret)
}

func (s *Server) homeFurnitureBuy(p *PeerConn, body []byte) {
	var msg uproto.HomeFurnitureBuy
	if decodeProto(body, &msg) != nil {
		return
	}
	reply := func(ret int32, v uproto.VitalRoleData, fs []uproto.FurnitureInfo) {
		homeVData(p, ret, msg.Roleid, v)
		_ = p.SendProto(uproto.TypeHomeFurnitureBuyRe, &uproto.HomeFurnitureBuyRe{Retcode: ret, Roleid: msg.Roleid, Type: msg.Type,
			FurnitureInfoVector: fs, PreviewIdVector: msg.PreviewIdVector})
	}
	ret, special := s.homeFurnBuyCheck(msg.Roleid, msg.FurnitureInfoVector) // home_furniture.go
	if ret != 0 {
		reply(ret, msg.Vdata, nil)
		return
	}
	k, ret := s.homeLockOwned(msg.Roleid)
	if ret != 0 {
		reply(homeRetLocked, msg.Vdata, nil)
		return
	}
	unlock := s.homeUnlockOnce(k, msg.Roleid)
	defer unlock()
	var res uproto.DBHomeFurnitureBuyRes
	if s.homeDBCall(uproto.TypeDBHomeFurnitureBuy, &uproto.DBHomeFurnitureBuyReq{Roleid: msg.Roleid, FurnitureInfoVector: msg.FurnitureInfoVector,
		Price: msg.Price, Cash: msg.Cash, HomeCoin: msg.HomeCoin, Mixtures: msg.Mixtures, WorldId: k.world, HouseId: k.id, Vdata: msg.Vdata,
		SpecialFurnitureIndex: special}, &res) != 0 {
		reply(2, msg.Vdata, nil)
		return
	}
	if res.Retcode == 0 {
		for _, f := range res.FurnitureInfoVector {
			s.homeFurnUpdate(msg.Roleid, f)
		}
	}
	unlock() // before the reply: the next request may follow at once
	reply(int32(res.Retcode), res.Vdata, res.FurnitureInfoVector)
	if res.Retcode == 0 {
		s.homeSyncFurnitureAll(msg.Roleid, res.FurnitureInfoVector)
		s.homeUpdateLivable(k, res.LivableValue, res.ComfortLevel)
	}
}

func (s *Server) homeFurniturePut(p *PeerConn, body []byte) {
	var msg uproto.HomeFurniturePut
	if decodeProto(body, &msg) != nil {
		return
	}
	reply := func(ret int32, fs []uproto.FurnitureInfo) {
		_ = p.SendProto(uproto.TypeHomeFurniturePutRe, &uproto.HomeFurniturePutRe{Retcode: ret, Roleid: msg.Roleid, FurnitureInfoVector: fs})
	}
	if len(msg.FurnitureInfoVector) == 0 {
		return
	}
	ret, list := s.homeFurnPutBuild(msg.Roleid, msg.FurnitureInfoVector) // home_furniture.go
	switch {
	case ret == homeRetBadHouse || ret == homeRetNoConfig: // CheckBaseCondition / no INDOOR_CONFIG
		reply(ret, msg.FurnitureInfoVector)
		return
	case len(list) == 0: // the original sends nothing when no furniture is left
		return
	case ret != 0:
		reply(ret, msg.FurnitureInfoVector)
		return
	}
	k, ret := s.homeLockOwned(msg.Roleid)
	if ret != 0 {
		reply(homeRetLocked, msg.FurnitureInfoVector)
		return
	}
	unlock := s.homeUnlockOnce(k, msg.Roleid)
	defer unlock()
	var res uproto.DBHomeFurniturePutRes
	if s.homeDBCall(uproto.TypeDBHomeFurniturePut, &uproto.DBHomeFurniturePutReq{Roleid: msg.Roleid, FurnitureInfoVector: list,
		WorldId: k.world, HouseId: k.id}, &res) != 0 {
		reply(2, list)
		return
	}
	if res.Retcode == 0 {
		for _, f := range list {
			s.homeFurnUpdate(msg.Roleid, f)
		}
		s.homeUpdateLivable(k, res.LivableValue, res.ComfortLevel)
	}
	unlock() // before the reply: the next request may follow at once
	reply(res.Retcode, list)
}

func (s *Server) homeFurnitureUpgrade(p *PeerConn, body []byte) {
	var msg uproto.HomeFurnitureUpgrade
	if decodeProto(body, &msg) != nil {
		return
	}
	reply := func(ret int32, v uproto.VitalRoleData, f uproto.FurnitureInfo) {
		homeVData(p, ret, msg.Roleid, v)
		_ = p.SendProto(uproto.TypeHomeFurnitureUpgradeRe, &uproto.HomeFurnitureUpgradeRe{Retcode: ret, Roleid: msg.Roleid,
			FurnitureInfo: f, DeleteId: msg.Preindex, PreviewId: msg.PreviewId})
	}
	if ret := s.homeFurnUpgradeCheck(msg.Roleid, msg.FurnitureInfo); ret != 0 { // home_furniture.go
		reply(ret, msg.Vdata, msg.FurnitureInfo)
		return
	}
	k, ret := s.homeLockOwned(msg.Roleid)
	if ret != 0 {
		reply(homeRetLocked, msg.Vdata, msg.FurnitureInfo)
		return
	}
	unlock := s.homeUnlockOnce(k, msg.Roleid)
	defer unlock()
	var res uproto.DBHomeFurnitureUpgradeRes
	if s.homeDBCall(uproto.TypeDBHomeFurnitureUpgrade, &uproto.DBHomeFurnitureUpgradeReq{Roleid: msg.Roleid, FurnitureInfo: msg.FurnitureInfo,
		DeleteId: msg.Preindex, FirstLocation: msg.FirstLocation, SecondLocation: msg.SecondLocation,
		FirstMaterialId: uint32(msg.FirstMaterialId), FirstMaterialCount: msg.FirstMaterialCount,
		SecondMaterialId: uint32(msg.SecondMaterialId), SecondMaterialCount: msg.SecondMaterialCount,
		WorldId: k.world, HouseId: k.id, Vdata: msg.Vdata}, &res) != 0 {
		reply(2, msg.Vdata, msg.FurnitureInfo)
		return
	}
	if res.Retcode == 0 {
		s.homeFurnDel(msg.Roleid, msg.Preindex)
		s.homeFurnUpdate(msg.Roleid, res.FurnitureInfo)
	}
	unlock() // before the reply: the next request may follow at once
	reply(int32(res.Retcode), res.Vdata, res.FurnitureInfo)
	if res.Retcode == 0 {
		s.homeSyncFurnitureAll(msg.Roleid, []uproto.FurnitureInfo{res.FurnitureInfo})
		s.homeUpdateLivable(k, res.LivableValue, res.ComfortLevel)
	}
}

func (s *Server) homeMaidGet(p *PeerConn, body []byte) {
	var msg uproto.GHomeMaidGet
	if decodeProto(body, &msg) != nil {
		return
	}
	reply := func(ret int32, v uproto.VitalRoleData, maids []uproto.MaidInfo) {
		homeVData(p, ret, msg.Roleid, v)
		if ret == 0 { // DBHomeMaidGet::DoResponse: the role has a maid from now on
			_ = p.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdMaidStatu, P1_64: msg.Roleid})
			s.homeSyncHost(msg.Roleid, -1)
		}
		_ = p.SendProto(uproto.TypeGHomeMaidGetRe, &uproto.GHomeMaidGetRe{Retcode: ret, Roleid: msg.Roleid, MaidInfoVector: maids})
	}
	if !s.lockHomeInstance(msg.Roleid) {
		reply(homeRetLocked, msg.Vdata, nil)
		return
	}
	defer s.unlockHomeInstance(msg.Roleid)
	var res uproto.DBHomeMaidGetRes
	maids := []uproto.MaidInfo{{Tid: msg.Tid}}
	if s.homeDBCall(uproto.TypeDBHomeMaidGet, &uproto.DBHomeMaidGetReq{Roleid: msg.Roleid, MaidInfoVector: maids, Price: msg.Price,
		Cash: msg.Cash, HomeCoin: msg.HomeCoin, Vdata: msg.Vdata}, &res) != 0 {
		reply(2, msg.Vdata, nil)
		return
	}
	reply(int32(res.Retcode), res.Vdata, res.MaidInfoVector)
}

func (s *Server) homeIndoorUpdate(p *PeerConn, body []byte) {
	var msg uproto.GIndoorUpdate
	if decodeProto(body, &msg) != nil {
		return
	}
	m := s.ext.house
	reply := func(ret int32, v uproto.VitalRoleData) {
		homeVData(p, ret, msg.Roleid, v)
		_ = p.SendProto(uproto.TypeGIndoorUpdateRe, &uproto.GIndoorUpdateRe{Roleid: msg.Roleid, Result: ret})
	}
	m.mu.Lock()
	ind, ok := m.indoorCfg(msg.HomeType)
	m.mu.Unlock()
	if !ok {
		reply(homeRetNoConfig, msg.Vdata)
		return
	}
	k, ret := s.homeLockOwned(msg.Roleid)
	if ret != 0 {
		reply(ret, msg.Vdata)
		return
	}
	defer s.homeUnlockOwned(k, msg.Roleid)
	var res uproto.DBIndoorUpdateRes
	if s.homeDBCall(uproto.TypeDBIndoorUpdate, &uproto.DBIndoorUpdateReq{Roleid: msg.Roleid, HomeType: msg.HomeType, Tid: ind.id, Vdata: msg.Vdata}, &res) != 0 {
		reply(2, msg.Vdata)
		return
	}
	reply(res.Result, res.Vdata)
	if res.Result == 0 {
		s.homeSetRoleIndoor(msg.Roleid, ind.id)
		s.homeFurnDrop(msg.Roleid) // special furniture replaced: reload on demand (home_furniture.go)
		m.mu.Lock()
		hi, ok := m.houses[k]
		if ok {
			hi.HomeType, hi.NextMaintainMoney = msg.HomeType, res.NextMaintainMoney
			m.houses[k] = hi
		}
		land, hasLand := m.landmarkCfg(k.id)
		m.mu.Unlock()
		s.homeUpdateLivable(k, res.Livable, res.ComfortLevel)
		go s.homeSyncHost(msg.Roleid, -1)
		if ok && hasLand {
			_ = p.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdIndoorNews,
				P1_64: int64(k.world), P2_64: int64(land.tid), P1: ind.id, Data: bytes.Clone(hi.OwnerName)})
		}
	}
}
