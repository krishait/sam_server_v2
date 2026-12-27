package ctrl

import (
	"bytes"
	"encoding/binary"
	"log"
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// home_manager.go (2026-12-07): the economy part of the original ctrl
// HomeManager on top of the house cache of HouseManager (house_blood_ext.go):
// auctions of the landmark houses, normal house / indoor purchase, the house
// heartbeat (auction end, weekly maintenance, 28-day takeback, daily gift
// reset), refund mails, maintenance money, access, announcement, visitor
// messages, the normal house list and opening of new home worlds.
//
// House statu: 0 free, 1 auction (or bought, waiting for the heartbeat),
// 2 owned, 3 world not open yet. A role owns one house; a bought / won house
// stays statu 1 until the heartbeat turns it into statu 2 (frees the old house
// of the winner first and carries its maintenance and gift data over).
//
// Furniture / maids: home_decor.go; gift bags / mines: home_gift.go; livable
// top: home_top.go. Not ported: the league id map of landmark owners (no consumer).

const (
	homeCoinItem        int32 = 2523
	homeRetLocked       int32 = 293 // 0x125
	homeRetLowPrice     int32 = 482 // 0x1e2
	homeRetBadHouse     int32 = 483 // 0x1e3
	homeRetAuctionOver  int32 = 484 // 0x1e4
	homeRetForbid       int32 = 486 // 0x1e6
	homeRetWorldClosed  int32 = 488 // 0x1e8
	homeRetNotAuction   int32 = 489 // 0x1e9
	homeRetLevel        int32 = 491 // 0x1eb
	homeRetNoFreeHouse  int32 = 492 // 0x1ec
	homeAnnouncementMax       = 200

	homeStatuFree    uint8 = 0
	homeStatuAuction uint8 = 1
	homeStatuOwned   uint8 = 2
	homeStatuClosed  uint8 = 3

	homeWeek        int32 = 7 * 86400
	homeTakebackAge int32 = 28 * 86400
	homeMaxWorlds         = 6

	// CommonCommand ids (ctrl -> GS) used here.
	commonCmdG2CHomeRevoke int32 = 10 // g2c_revoke_home_auction (p1_64 owner, p2_64 world, p1 house)
	commonCmdHomeRevoke    int32 = 8  // ctrl -> GS revoke result {owner, ret, world, house}
	commonCmdHostHouseInfo int32 = 10 // SyncHostHouseInfo
	commonCmdOpenWorlds    int32 = 13 // open world list
	commonCmdLandmarkOwner int32 = 14 // new landmark owner announcement
	commonCmdHomeLivable   int32 = 17 // SyncHomeLivable
	commonCmdMaidStatu     int32 = 18 // the role has a maid now {role}
	commonCmdIndoorNews    int32 = 19 // a new indoor style, for the chat {world, home tid, indoor tid, owner name}
	commonCmdHomeOwnerName int32 = 20 // the owner's new name, to the line of the open home {owner, name}

	homeMailOutbid        int64 = 9992
	homeMailRevoke        int64 = 9993
	homeMailTakebackMark  int64 = 10074
	homeMailTakeback      int64 = 10303
	homeMailSold          int64 = 10302
	homeMailNewNormalHome int64 = 10329
)

// home_world.txt of the original ctrl (id, C1..C4): new world thresholds of
// free houses per landmark type 0..3.
var homeWorldTable = [][4]int32{{0, 0, 0, 0}, {0, 2, 0, 0}, {0, 3, 1, 0}, {0, 4, 2, 0}, {0, 5, 3, 0}, {0, 5, 3, 0}}

type homeLandmarkCfg struct {
	tid          int32
	basePrice    int32
	returnRate   float32
	holdTime     int32
	levelLimit   int32
	withdrawRate float32
	maintainRate float32
	landmarkType int32
}

type homeIndoorCfg struct {
	id            int32
	homeType      int32
	landmarkMask  int32
	weekly        int32
	maintainLimit int32
	price         int32
}

type homeExtra struct {
	cfgLoaded bool
	landmarks map[int32]homeLandmarkCfg // by house_id (-1 = normal houses)
	indoors   map[int32]homeIndoorCfg   // by home_type
	indoorIDs map[int32]homeIndoorCfg   // by record id

	locked   map[houseKey]bool
	reserved map[houseKey]int64 // houses taken by a running buy RPC
	pending  map[houseKey]uproto.HouseInfo
	freeze   map[houseKey]bool
	indoor   map[int64]int32 // role -> indoor tid (role +0x344), from DB 1514
	loopOnce sync.Once
	openMu   sync.Mutex      // one CheckInventoryCount at a time
	decor    *homeDecorState // home_decor.go
}

func (m *HouseManager) hx() *homeExtra {
	if m.extra == nil {
		m.extra = &homeExtra{locked: map[houseKey]bool{}, reserved: map[houseKey]int64{},
			pending: map[houseKey]uproto.HouseInfo{}, freeze: map[houseKey]bool{}, indoor: map[int64]int32{}}
	}
	return m.extra
}

// ---- templates -------------------------------------------------------------

func (m *HouseManager) loadHomeCfg() {
	x := m.hx()
	if x.cfgLoaded {
		return
	}
	x.cfgLoaded = true
	x.landmarks = map[int32]homeLandmarkCfg{}
	x.indoors = map[int32]homeIndoorCfg{}
	x.indoorIDs = map[int32]homeIndoorCfg{}
	el, err := m.srv.elements()
	if err != nil || el == nil {
		log.Printf("ctrl[home] no data_base for home configs: %v", err)
		return
	}
	homeCfgFrom(el, x)
	log.Printf("ctrl[home] %d landmark / %d indoor configs", len(x.landmarks), len(x.indoors))
}

func homeCfgFrom(el *gamedata.Elements, x *homeExtra) {
	eachRecord(el, "HOME_CONFIG", func(r *gamedata.Record) {
		x.landmarks[recInt(r, "house_id")] = homeLandmarkCfg{tid: int32(r.ID), basePrice: recInt(r, "auction_base_price"),
			returnRate: recF32(r, "auction_return_rate"), holdTime: recInt(r, "auction_hold_time"),
			levelLimit: recInt(r, "auction_level_limit"), withdrawRate: recF32(r, "withdraw_rate"),
			maintainRate: recF32(r, "weekly_maintain_rate"), landmarkType: recInt(r, "landmark_type")}
	})
	eachRecord(el, "INDOOR_CONFIG", func(r *gamedata.Record) {
		c := homeIndoorCfg{id: int32(r.ID), homeType: recInt(r, "home_type"), landmarkMask: recInt(r, "landmark_mask"),
			weekly: recInt(r, "weekly_maintain_money"), maintainLimit: recInt(r, "maintain_money_limit"), price: recInt(r, "price")}
		x.indoors[c.homeType] = c
		x.indoorIDs[c.id] = c
	})
}

// landmarkCfg is GetHomeConfig (ids above 19 use the -1 record). Caller holds m.mu.
func (m *HouseManager) landmarkCfg(houseID int32) (homeLandmarkCfg, bool) {
	m.loadHomeCfg()
	if houseID > homeConfigMaxSpecial {
		houseID = -1
	}
	c, ok := m.hx().landmarks[houseID]
	return c, ok
}

func (m *HouseManager) indoorCfg(homeType int32) (homeIndoorCfg, bool) {
	m.loadHomeCfg()
	c, ok := m.hx().indoors[homeType]
	return c, ok
}

func (m *HouseManager) indoorCfgByID(id int32) (homeIndoorCfg, bool) {
	m.loadHomeCfg()
	c, ok := m.hx().indoorIDs[id]
	return c, ok
}

// ---- indexes (scanned from the cache: 3120 houses at most) ----------------

func isLandmark(id int32) bool { return id <= homeConfigMaxSpecial }

// ownerIndex is GetOwnerIndex (owners map, statu 2). Caller holds m.mu.
func (m *HouseManager) ownerIndex(owner int64) (houseKey, bool) {
	if owner <= 0 {
		return houseKey{}, false
	}
	for k, hi := range m.houses {
		if hi.OwnerId == owner && hi.Statu == homeStatuOwned {
			return k, true
		}
	}
	return houseKey{}, false
}

// auctionIndex finds the statu-1 house of the role (auctioneers map).
func (m *HouseManager) auctionIndex(owner int64) (houseKey, bool) {
	if owner <= 0 {
		return houseKey{}, false
	}
	for k, hi := range m.houses {
		if hi.OwnerId == owner && hi.Statu == homeStatuAuction {
			return k, true
		}
	}
	for k, r := range m.hx().reserved {
		if r == owner {
			return k, true
		}
	}
	return houseKey{}, false
}

// openWorlds returns the open home worlds in order. Caller holds m.mu.
func (m *HouseManager) openWorlds() []int32 {
	seen := map[int32]bool{}
	for k, hi := range m.houses {
		if hi.Statu != homeStatuClosed {
			seen[k.world] = true
		}
	}
	out := make([]int32, 0, len(seen))
	for w := range seen {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (m *HouseManager) isFreeNormal(k houseKey, hi *uproto.HouseInfo) bool {
	if isLandmark(k.id) || hi.Statu != homeStatuFree || m.hx().locked[k] {
		return false
	}
	_, r := m.hx().reserved[k]
	return !r
}

// firstFreeNormal is the first free normal house of a world.
func (m *HouseManager) firstFreeNormal(world int32) (houseKey, bool) {
	for id := homeConfigMaxSpecial + 1; id < homeHousesPerWorld; id++ {
		k := houseKey{world, id}
		if hi, ok := m.houses[k]; ok && m.isFreeNormal(k, &hi) {
			return k, true
		}
	}
	return houseKey{}, false
}

// inventory is the free house count per landmark type (UpdateInventoryCount).
func (m *HouseManager) inventory() [4]int32 {
	var inv [4]int32
	for k, hi := range m.houses {
		if hi.Statu != homeStatuFree {
			continue
		}
		t := int32(0)
		if c, ok := m.landmarkCfg(k.id); ok {
			t = c.landmarkType
		}
		if t >= 0 && t < 4 {
			inv[t]++
		}
	}
	return inv
}

func (m *HouseManager) lockHouse(k houseKey) bool {
	x := m.hx()
	if x.locked[k] {
		return false
	}
	x.locked[k] = true
	return true
}

func (m *HouseManager) unlockHouse(k houseKey) {
	m.mu.Lock()
	delete(m.hx().locked, k)
	m.mu.Unlock()
}

// ---- helpers ---------------------------------------------------------------

func (s *Server) homeDBCall(typeID uint32, req gnetEncoder, res interface{ Decode(*gnet.Reader) error }) int32 {
	if s.db == nil {
		return uproto.ErrCommunication
	}
	b, err := s.db.CallRPCSync(typeID, req, 15*time.Second)
	if err != nil {
		return uproto.ErrCommunication
	}
	if err := decodeProto(b, res); err != nil {
		return uproto.ErrCommunication
	}
	return 0
}

// homeVData sends VDataEndSync back to the GS line that asked.
func homeVData(p *PeerConn, ret int32, roleID int64, v uproto.VitalRoleData) {
	if p != nil {
		_ = p.SendProto(uproto.TypeVDataEndSync, &uproto.VDataEndSync{Retcode: ret, Roleid: roleID, Vdata: v})
	}
}

// homeMail is SystemSendMail with home coins / cash (HomeManager::UpdateHouseInfo).
func (s *Server) homeMail(tid int64, receiver int64, title []byte, items, cash int32) {
	if s.postOffice == nil || receiver <= 0 {
		return
	}
	mail := &uproto.SystemSendMail{Mail: uproto.Mail{Header: uproto.MailHeader{
		Sender: tid, SenderType: 3, Receiver: receiver, Title: bytes.Clone(title)}}}
	if items > 0 {
		mail.Mail.AttachObjs = append(mail.Mail.AttachObjs, uproto.RoleItem{Id: homeCoinItem, Pos: -1, TotalCount: items, Proctype: 0x10})
	}
	if cash > 0 {
		mail.Mail.AttachCash = int64(cash)
		mail.Mail.Header.Attribute |= 0x20
	}
	go s.postOffice.HandleSystemSendMail(encodeMsgLocal(mail))
}

func homeGift(hi *uproto.HouseInfo, key int32) int32 {
	for _, p := range hi.GiftbagInfoMap {
		if p.Key == key {
			return p.Val
		}
	}
	return 0
}

// roleIndoor is the indoor tid of a role (RoleInfo +0x344), cached from DB 1514.
func (s *Server) homeRoleIndoor(roleID int64) int32 {
	m := s.ext.house
	m.mu.Lock()
	tid, ok := m.hx().indoor[roleID]
	m.mu.Unlock()
	if ok {
		return tid
	}
	var res uproto.DBHomeInstanceInfoGetRes
	if s.homeDBCall(uproto.TypeDBHomeInstanceInfoGet, &uproto.DBHomeInstanceInfoGetReq{Roleid: roleID}, &res) != 0 {
		return 0
	}
	tid = 0
	if res.Retcode == 0 {
		tid = res.Info.HomeConfigTid
	}
	m.mu.Lock()
	m.hx().indoor[roleID] = tid
	m.mu.Unlock()
	return tid
}

func (s *Server) homeSetRoleIndoor(roleID int64, tid int32) {
	m := s.ext.house
	m.mu.Lock()
	m.hx().indoor[roleID] = tid
	m.mu.Unlock()
}

// isForbidAuction is HomeManager::IsForbidAuction.
func (s *Server) homeIsForbidAuction(roleID int64) bool {
	m := s.ext.house
	m.mu.Lock()
	_, auct := m.auctionIndex(roleID)
	k, own := m.ownerIndex(roleID)
	frozen := own && m.houses[k].MaintainStatu == 1
	m.mu.Unlock()
	if auct || frozen {
		return true
	}
	if _, ok := s.roles.GetOnline(roleID); ok && s.homeRoleIndoor(roleID) == 0 {
		return true
	}
	return false
}

// ---- cache updates ---------------------------------------------------------

// syncSingle is SyncSingleHouseInfo: one house to the home line.
func (m *HouseManager) syncSingle(k houseKey) {
	m.mu.Lock()
	hi, ok := m.houses[k]
	m.mu.Unlock()
	if !ok {
		return
	}
	var hdr [8]byte
	binary.BigEndian.PutUint32(hdr[0:4], uint32(k.world))
	binary.BigEndian.PutUint32(hdr[4:8], 1)
	m.srv.lines.SendProtoToLine(homeLineID, uproto.TypeSyncHouseInfo,
		&uproto.SyncHouseInfo{WorldIdAndSize: hdr[:], HouseInfoVector: []uproto.HouseInfo{hi}})
}

// updateHouse is HomeManager::UpdateHouseInfo(world, info, true).
func (m *HouseManager) updateHouse(world int32, ni uproto.HouseInfo) {
	s := m.srv
	k := houseKey{world, ni.Id}
	m.mu.Lock()
	old := m.houses[k]
	m.houses[k] = ni
	cfg, _ := m.landmarkCfg(ni.Id)
	m.mu.Unlock()
	now := int32(time.Now().Unix())

	switch {
	case old.Statu == homeStatuAuction && ni.Statu == homeStatuAuction && old.OwnerId != ni.OwnerId:
		s.homeMail(homeMailOutbid, old.OwnerId, old.OwnerName, old.Price-old.Cash, old.Cash)
	case old.Statu == homeStatuOwned && ni.Statu == homeStatuFree:
		tid := homeMailSold
		if old.LastSuccessTime+homeTakebackAge <= now {
			tid = homeMailTakeback
			if old.Id <= homeConfigMaxSpecial {
				tid = homeMailTakebackMark
			}
		}
		items := int32(float32(old.Price) * cfg.withdrawRate)
		if tid != homeMailSold || items > 0 {
			s.homeMail(tid, old.OwnerId, old.OwnerName, items, 0)
		}
	case old.Statu == homeStatuAuction && ni.Statu == homeStatuFree:
		fee := int32(float32(old.Price) * (1 - cfg.returnRate))
		items, cash := old.Price-old.Cash, old.Cash
		if fee > cash {
			items -= fee - cash
			cash = 0
		} else {
			cash -= fee
		}
		s.homeMail(homeMailRevoke, old.OwnerId, old.OwnerName, items, cash)
	case old.Statu == homeStatuAuction && ni.Statu == homeStatuOwned:
		if ni.Id <= homeConfigMaxSpecial {
			s.lines.SendProtoToLine(homeLineID, uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdLandmarkOwner,
				P2_64: int64(ni.Price), P1: world, P2: cfg.tid, Data: bytes.Clone(ni.OwnerName)})
		} else {
			s.homeMail(homeMailNewNormalHome, ni.OwnerId, ni.OwnerName, 0, 0)
		}
	}
	if ni.Statu == homeStatuOwned {
		s.homeLivableTop(k, ni.LivableValue) // home_top.go
		go s.homeSyncHost(ni.OwnerId, -1)
		s.homeSyncLivable(ni.OwnerId, ni.LivableValue)
	}
	if ni.Statu == homeStatuFree && old.OwnerId > 0 {
		s.homeLivableTopOff(old.OwnerId)
	}
	if ni.Statu == homeStatuFree && old.OwnerId > 0 && old.OwnerId != ni.OwnerId {
		go s.homeSyncHost(old.OwnerId, -1)
	}
	go m.checkInventory()
}

// homeSyncLivable is SyncHomeLivable: CommonCommand 17 to the owner's line
// and to the line of an open home instance.
func (s *Server) homeSyncLivable(owner int64, livable float32) {
	if o, ok := s.roles.GetOnline(owner); ok && o.LineID > 0 {
		s.homeCC(o.LineID, commonCmdHomeLivable, owner, 0, int32(livable), 0)
	}
	h := s.home()
	h.mu.Lock()
	hi := h.insts[owner]
	line := int32(0)
	if hi != nil && !hi.pending {
		line = hi.line
	}
	h.mu.Unlock()
	if line > 0 {
		s.homeCC(line, commonCmdHomeLivable, owner, 0, int32(livable), 1)
	}
}

// homeSyncHost is SyncHostHouseInfo: CommonCommand 10 with the role's house
// state to its line. Data: i64 role, i32 world, i32 house, i32 config tid,
// i32 state (0 none, 1 auction, 2 owned), i32 0, f32 livable, i32 maintain
// state, i32 indoor tid, bool has gift, i32 comfort.
func (s *Server) homeSyncHost(roleID int64, line int32) { s.homeSyncHostX(roleID, line, false) }

func (s *Server) homeSyncHostX(roleID int64, line int32, fromLogin bool) {
	if line == -1 {
		o, ok := s.roles.GetOnline(roleID)
		if !ok {
			return
		}
		line = o.LineID
	}
	if line <= 0 {
		return
	}
	m := s.ext.house
	var world, house, cfgTid, state, maint, indoorTid, comfort int32
	var livable float32
	var gift bool
	found := false
	m.mu.Lock()
	k, ok := m.ownerIndex(roleID)
	if !ok {
		k, ok = m.auctionIndex(roleID)
	}
	if ok {
		if hi, ok2 := m.houses[k]; ok2 {
			found = true
			world, house = k.world, k.id
			if c, ok3 := m.landmarkCfg(k.id); ok3 {
				cfgTid = c.tid
			}
			switch hi.Statu {
			case homeStatuAuction:
				state = 1
				if c, ok3 := m.indoorCfg(hi.HomeType); ok3 && c.id != 0 {
					indoorTid = c.id
					maint = 2
				}
			case homeStatuOwned:
				state = 2
				livable, comfort, maint = hi.LivableValue, hi.ComfortLevel, hi.MaintainStatu
				if c, ok3 := m.indoorCfg(hi.HomeType); ok3 {
					indoorTid = c.id
				}
				gift = homeGift(&hi, 0)+homeGift(&hi, 1)+homeGift(&hi, 2) > 0
			}
		}
	}
	m.mu.Unlock()
	if !found {
		// role +0x344 (indoor tid); at login only the cached value, so the
		// login does not wait for a DB lookup
		t := int32(0)
		if fromLogin {
			m.mu.Lock()
			t = m.hx().indoor[roleID]
			m.mu.Unlock()
		} else {
			t = s.homeRoleIndoor(roleID)
		}
		if t != 0 {
			maint, indoorTid = 2, t
		}
	}
	w := gnet.NewWriter(64)
	w.I64(roleID)
	w.I32(world)
	w.I32(house)
	w.I32(cfgTid)
	w.I32(state)
	w.I32(0)
	w.U32(math.Float32bits(livable))
	w.I32(maint)
	w.I32(indoorTid)
	if gift {
		w.U8(1)
	} else {
		w.U8(0)
	}
	w.I32(comfort)
	s.lines.SendProtoToLine(line, uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdHostHouseInfo, Data: w.Bytes()})
}

// changeHomeInfo is HomeManager::ChangeHomeInfo (runs the DB call itself).
func (s *Server) homeChangeInfo(world int32, info uproto.HouseInfo) int32 {
	m := s.ext.house
	k := houseKey{world, info.Id}
	if info.Statu != homeStatuFree && info.Statu != homeStatuOwned {
		return -1
	}
	m.mu.Lock()
	if _, ok := m.landmarkCfg(info.Id); !ok {
		m.mu.Unlock()
		return homeRetNoConfig
	}
	if !m.lockHouse(k) {
		m.mu.Unlock()
		return homeRetLocked
	}
	m.mu.Unlock()
	go func() {
		defer m.unlockHouse(k)
		var res uproto.DBHomeInfoChangeRes
		if s.homeDBCall(uproto.TypeDBHomeInfoChange, &uproto.DBHomeInfoChangeReq{WorldId: world, HouseId: info.Id, Info: info}, &res) != 0 || res.Retcode != 0 {
			log.Printf("ctrl[home] DBHomeInfoChange world=%d house=%d statu=%d ret=%d", world, info.Id, info.Statu, res.Retcode)
			return
		}
		m.updateHouse(world, res.Info)
		m.syncSingle(k)
		if info.Statu == homeStatuOwned {
			m.mu.Lock()
			delete(m.hx().pending, k)
			m.mu.Unlock()
		}
	}()
	return 0
}

// ---- heartbeat -------------------------------------------------------------

func (m *HouseManager) startHomeLoop() {
	m.hx().loopOnce.Do(func() {
		go func() {
			t := time.NewTicker(3 * time.Second)
			defer t.Stop()
			for range t.C {
				m.heartbeat(time.Now())
			}
		}()
	})
}

type homeAction struct {
	kind  int
	k     houseKey
	info  uproto.HouseInfo
	owner int64
}

const (
	homeActChange = iota + 1
	homeActGiftReset
	homeActFreezeClose
	homeActDeduct
)

// heartbeat is HomeManager::HeartBeat for every house.
func (m *HouseManager) heartbeat(now time.Time) {
	s := m.srv
	if s.db == nil {
		return
	}
	n := int32(now.Unix())
	var acts []homeAction
	m.mu.Lock()
	if !m.loaded {
		m.mu.Unlock()
		return
	}
	x := m.hx()
	for k, hi := range m.houses {
		if x.locked[k] {
			continue
		}
		switch hi.Statu {
		case homeStatuAuction:
			if hi.AuctionOverTime > n {
				continue
			}
			if ok, own := m.ownerIndex(hi.OwnerId); own {
				// own2pending: free the winner's old house, keep its data.
				if _, busy := x.pending[k]; !busy {
					x.pending[k] = m.houses[ok]
					acts = append(acts, homeAction{kind: homeActChange, k: ok, info: uproto.HouseInfo{Id: ok.id, Statu: homeStatuFree}})
				}
				continue
			}
			ni := uproto.HouseInfo{Id: hi.Id, Statu: homeStatuOwned, Price: hi.Price, Cash: hi.Cash, OwnerId: hi.OwnerId,
				OwnerName: hi.OwnerName, AuctionOverTime: hi.AuctionOverTime, HomeType: hi.HomeType, VipLevel: hi.VipLevel,
				LastMaintainTime: n, LastSuccessTime: n}
			if p, ok := x.pending[k]; ok && p.OwnerId == hi.OwnerId {
				ni.MaintainMoney, ni.LastMaintainTime, ni.LastSuccessTime = p.MaintainMoney, p.LastMaintainTime, p.LastSuccessTime
				ni.MaintainStatu, ni.GiftbagInfoMap, ni.Messages = p.MaintainStatu, p.GiftbagInfoMap, p.Messages
				ni.Announcement, ni.Access = p.Announcement, p.Access
			}
			if c, ok := m.indoorCfg(hi.HomeType); ok {
				ni.NextMaintainMoney = c.weekly
			}
			acts = append(acts, homeAction{kind: homeActChange, k: k, info: ni})
		case homeStatuOwned:
			switch {
			case n-homeGift(&hi, 5) > 86400:
				acts = append(acts, homeAction{kind: homeActGiftReset, k: k})
			case x.freeze[k]:
				delete(x.freeze, k)
				acts = append(acts, homeAction{kind: homeActFreezeClose, k: k, owner: hi.OwnerId})
			case hi.LastSuccessTime+homeTakebackAge <= n:
				acts = append(acts, homeAction{kind: homeActChange, k: k, info: uproto.HouseInfo{Id: hi.Id, Statu: homeStatuFree}})
			case hi.LastMaintainTime+homeWeek <= n:
				x.locked[k] = true
				acts = append(acts, homeAction{kind: homeActDeduct, k: k, owner: hi.OwnerId})
			}
		}
	}
	m.mu.Unlock()
	for _, a := range acts {
		switch a.kind {
		case homeActChange:
			s.homeChangeInfo(a.k.world, a.info)
		case homeActGiftReset:
			go m.giftReset(a.k, n)
		case homeActFreezeClose:
			s.homeForceClose(a.owner)
		case homeActDeduct:
			go m.maintainDeduct(a.k, a.owner)
		}
	}
}

func (m *HouseManager) giftReset(k houseKey, now int32) {
	var res uproto.DBHomeGiftInfoResetRes
	if m.srv.homeDBCall(uproto.TypeDBHomeGiftInfoReset, &uproto.DBHomeGiftInfoResetReq{WorldId: k.world, HouseId: k.id, RefreshTime: now}, &res) != 0 {
		return
	}
	m.mu.Lock()
	if hi, ok := m.houses[k]; ok {
		if res.Retcode == 0 {
			hi.GiftbagInfoMap = res.GiftbagInfoMap
		} else {
			// already reset today in the DB: remember a refresh time so the
			// heartbeat does not ask again every beat.
			hi.GiftbagInfoMap = setPair(hi.GiftbagInfoMap, 5, now)
		}
		m.houses[k] = hi
	}
	m.mu.Unlock()
	m.syncSingle(k)
}

func setPair(ps []uproto.Pair_int32_int32, key, val int32) []uproto.Pair_int32_int32 {
	for i := range ps {
		if ps[i].Key == key {
			ps[i].Val = val
			return ps
		}
	}
	return append(ps, uproto.Pair_int32_int32{Key: key, Val: val})
}

func (m *HouseManager) maintainDeduct(k houseKey, owner int64) {
	defer m.unlockHouse(k)
	var res uproto.DBHomeMaintainMoneyDeductRes
	if m.srv.homeDBCall(uproto.TypeDBHomeMaintainMoneyDeduct, &uproto.DBHomeMaintainMoneyDeductReq{WorldId: k.world, HouseId: k.id}, &res) != 0 {
		return
	}
	m.applyMaintain(k, res.LastMaintainTime, res.LastSuccessTime, res.MaintainStatu, res.MaintainMoney, res.NextMaintainMoney)
	if res.MaintainStatu == 1 {
		m.mu.Lock()
		m.hx().freeze[k] = true
		m.mu.Unlock()
	}
}

// applyMaintain is UpdateMaintainData.
func (m *HouseManager) applyMaintain(k houseKey, last, success, statu, money, next int32) {
	m.mu.Lock()
	hi, ok := m.houses[k]
	if ok {
		hi.LastMaintainTime, hi.LastSuccessTime, hi.MaintainStatu, hi.MaintainMoney, hi.NextMaintainMoney = last, success, statu, money, next
		m.houses[k] = hi
	}
	m.mu.Unlock()
	if ok {
		m.syncSingle(k)
		go m.srv.homeSyncHost(hi.OwnerId, -1)
	}
}

// homeForceClose closes an open home instance (unpaid maintenance).
func (s *Server) homeForceClose(owner int64) {
	h := s.home()
	h.mu.Lock()
	hi := h.insts[owner]
	if hi == nil || hi.pending {
		h.mu.Unlock()
		return
	}
	hi.status = homeStClosing
	line, inst, tid := hi.line, hi.inst, hi.tid
	h.mu.Unlock()
	s.homeCC(line, commonCmdHomeKeep, owner, int64(inst), tid, 1)
}

// ---- new worlds ------------------------------------------------------------

// checkInventory is CheckInventoryCount: opens the next home world when the
// free landmark houses run low.
func (m *HouseManager) checkInventory() {
	m.mu.Lock()
	x := m.hx()
	m.mu.Unlock()
	x.openMu.Lock()
	defer x.openMu.Unlock()
	m.mu.Lock()
	if !m.loaded || len(m.houses) == 0 {
		m.mu.Unlock()
		return
	}
	open := m.openWorlds()
	if len(open) >= homeMaxWorlds {
		m.mu.Unlock()
		return
	}
	next := homeWorldFirst
	if len(open) > 0 {
		next = open[len(open)-1] + 1
	}
	if next > homeWorldLast {
		m.mu.Unlock()
		return
	}
	inv := m.inventory()
	idx := len(open)
	row := homeWorldTable[min(idx, len(homeWorldTable)-1)]
	rowNext := homeWorldTable[min(idx+1, len(homeWorldTable)-1)]
	want := (inv[1] <= row[1] && inv[2] <= row[2] && inv[3] <= row[3]) || inv[0] <= rowNext[0]
	m.mu.Unlock()
	if !want {
		return
	}
	var res uproto.DBHomeNewWorldOpenRes
	if m.srv.homeDBCall(uproto.TypeDBHomeNewWorldOpen, &uproto.DBHomeNewWorldOpenReq{WorldId: next}, &res) != 0 || res.Retcode != 0 {
		log.Printf("ctrl[home] DBHomeNewWorldOpen %d ret=%d", next, res.Retcode)
		return
	}
	log.Printf("ctrl[home] home world %d opened", next)
	m.mu.Lock()
	for id := int32(0); id < homeHousesPerWorld; id++ {
		k := houseKey{next, id}
		if hi, ok := m.houses[k]; ok && hi.Statu == homeStatuClosed {
			hi.Statu = homeStatuFree
			m.houses[k] = hi
		} else if !ok {
			m.houses[k] = uproto.HouseInfo{Id: id, Statu: homeStatuFree}
		}
	}
	m.syncedPeer = nil // resend the whole world list to the home line
	m.mu.Unlock()
	m.EnsureSynced()
	m.srv.homeBroadcastOpenWorlds()
}

func (m *HouseManager) openWorldData() ([]int32, []byte) {
	m.mu.Lock()
	open := m.openWorlds()
	m.mu.Unlock()
	w := gnet.NewWriter(64)
	w.I32(int32(len(open)))
	for _, x := range open {
		w.I32(x)
	}
	return open, w.Bytes()
}

// homeBroadcastOpenWorlds: CommonCommand 13 to every line (NewWorldOpen
// response). p1 = 1 asks for the announcement in the chat; it goes to one
// line only, the original asks every line and the chat gets it several times.
// The original also broadcasts HomeOpenWorldListGet_Re to the gates with
// uclient_sid 0, which the gate delivers to nobody; not sent.
func (s *Server) homeBroadcastOpenWorlds() {
	_, data := s.ext.house.openWorldData()
	for i, line := range s.lines.LineIDs() {
		say := int32(0)
		if i == 0 {
			say = 1
		}
		s.lines.SendProtoToLine(line, uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdOpenWorlds, P1: say, Data: data})
	}
}

// homeOnRenameRole is HomeManager::OnRenameRole: the new name on the sign of
// the house and in the open home.
func (s *Server) homeOnRenameRole(roleID int64, name []byte) {
	m := s.ext.house
	m.mu.Lock()
	k, ok := m.ownerIndex(roleID)
	if !ok {
		k, ok = m.auctionIndex(roleID)
	}
	if hi, there := m.houses[k]; ok && there && hi.OwnerId == roleID {
		hi.OwnerName = bytes.Clone(name)
		m.houses[k] = hi
	} else {
		ok = false
	}
	m.mu.Unlock()
	if !ok {
		return
	}
	m.syncSingle(k)
	h := s.home()
	h.mu.Lock()
	line := int32(0)
	if hi := h.insts[roleID]; hi != nil && !hi.pending {
		line = hi.line
	}
	h.mu.Unlock()
	if line > 0 {
		s.lines.SendProtoToLine(line, uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdHomeOwnerName, P1_64: roleID, Data: bytes.Clone(name)})
	}
}

// homeOnLineConnect sends the open world list to a new line (OnLineConnect).
func (s *Server) homeOnLineConnect(line int32) {
	_, data := s.ext.house.openWorldData()
	s.lines.SendProtoToLine(line, uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdOpenWorlds, Data: data})
}

// ---- protocol dispatch -----------------------------------------------------

// homeHandleFrame handles the home protocols from gates and GS lines.
func (s *Server) homeHandleFrame(p *PeerConn, typeID uint32, body []byte) bool {
	m := s.ext.house
	switch typeID {
	case uproto.TypeHomeAuction:
		go s.homeAuction(p, body)
	case uproto.TypeGNormalHouseBuy:
		go s.homeNormalBuy(p, body)
	case uproto.TypeGIndoorBuy:
		go s.homeIndoorBuy(p, body)
	case uproto.TypeHomeInfoChange:
		go s.homeInfoChangeReq(body)
	case uproto.TypeHomeMaintainQuery:
		s.homeMaintainQuery(body)
	case uproto.TypeGHomeMaintainMoneyChange:
		go s.homeMaintainChange(p, body)
	case uproto.TypeHomeAccessQuery:
		s.homeAccessQuery(body)
	case uproto.TypeHomeAccessUpdate:
		go s.homeAccessUpdate(body)
	case uproto.TypeHomeAnnouncementQuery:
		go s.homeAnnouncementQuery(body)
	case uproto.TypeHomeAnnouncementUpdate:
		go s.homeAnnouncementUpdate(body)
	case uproto.TypeHomeGetVisitorMessage:
		s.homeGetVisitorMessage(body)
	case uproto.TypeHomeSetVisitorMessage:
		go s.homeSetVisitorMessage(body)
	case uproto.TypeNormalHouseListGet:
		s.homeNormalHouseList(body)
	case uproto.TypeHomeWorldOpenCountDown:
		s.homeWorldCountDown(body)
	default:
		return s.homeDecorHandleFrame(p, typeID, body) // home_decor.go
	}
	_ = m
	return true
}

// homeHandleCommonCommand handles the home CommonCommands from GS (revoke).
func (s *Server) homeHandleCommonCommand(msg *uproto.CommonCommand) bool {
	if msg.Cmd != commonCmdG2CHomeRevoke {
		return s.homeDecorCommonCommand(msg) // home_decor.go: 11 decorate, 12 active maid
	}
	go s.homeRevoke(msg.P1_64, int32(msg.P2_64), msg.P1)
	return true
}

func (s *Server) homeGateReply(roleID int64, typeID uint32, msg gnetEncoder) {
	if o, ok := s.roles.GetOnline(roleID); ok {
		s.gates.SendProtoToGate(o.GateSID, typeID, msg)
	}
}

// ---- auction / buy ---------------------------------------------------------

// homeAuction is HomeAuction::Handle + DBHomeAuction.
func (s *Server) homeAuction(p *PeerConn, body []byte) {
	var msg uproto.HomeAuction
	if decodeProto(body, &msg) != nil {
		return
	}
	m := s.ext.house
	k := houseKey{msg.WorldId, msg.HouseId}
	fail := func(ret int32) {
		homeVData(p, ret, msg.Roleid, msg.Vdata)
		_ = p.SendProto(uproto.TypeHomeAuctionRe, &uproto.HomeAuctionRe{Retcode: ret, Roleid: msg.Roleid, WorldId: msg.WorldId, HouseId: msg.HouseId})
	}
	if s.homeIsForbidAuction(msg.Roleid) {
		fail(homeRetForbid)
		return
	}
	indoorTid := s.homeRoleIndoor(msg.Roleid)
	now := int32(time.Now().Unix())
	m.mu.Lock()
	hi, ok := m.houses[k]
	ret := int32(0)
	cfg, cfgOK := m.landmarkCfg(msg.HouseId)
	switch {
	case !ok || msg.HouseId > 15:
		ret = homeRetBadHouse
	case hi.Statu == homeStatuOwned:
		ret = homeRetAuctionOver
	case hi.Statu == homeStatuClosed:
		ret = homeRetWorldClosed
	case hi.Statu == homeStatuAuction:
		if hi.AuctionOverTime <= now {
			ret = homeRetAuctionOver
		} else if hi.OwnerId == msg.Roleid {
			ret = homeRetForbid
		} else if msg.Price <= hi.Price {
			ret = homeRetLowPrice
		}
	case hi.Statu == homeStatuFree:
		if !cfgOK {
			ret = homeRetNoConfig
		} else if msg.Price < cfg.basePrice {
			ret = homeRetLowPrice
		}
	}
	if ret == 0 {
		o, online := s.roles.GetOnline(msg.Roleid)
		ind, indOK := m.indoorCfgByID(indoorTid)
		switch {
		case !online || !cfgOK || !indOK:
			ret = homeRetNoConfig
		case (ind.landmarkMask>>uint(cfg.landmarkType))&1 == 0:
			ret = homeRetBadHouse
		case int32(o.Level) < cfg.levelLimit:
			ret = homeRetLevel
		case !m.lockHouse(k):
			ret = homeRetLocked
		}
	}
	m.mu.Unlock()
	if ret != 0 {
		fail(ret)
		return
	}
	defer m.unlockHouse(k)
	var res uproto.DBHomeAuctionRes
	if s.homeDBCall(uproto.TypeDBHomeAuction, &uproto.DBHomeAuctionReq{Roleid: msg.Roleid, WorldId: msg.WorldId, HouseId: msg.HouseId,
		Price: msg.Price, ItemId: homeCoinItem, ItemLocation: msg.ItemLocation, AuctionHoldTime: cfg.holdTime, Vdata: msg.Vdata}, &res) != 0 {
		fail(1)
		return
	}
	homeVData(p, res.Retcode, msg.Roleid, res.Vdata)
	var info uproto.HouseInfo
	if res.Retcode == 0 {
		m.mu.Lock()
		info = m.houses[k]
		m.mu.Unlock()
		info.Statu, info.Price, info.Cash, info.OwnerId = homeStatuAuction, msg.Price, res.Cash, msg.Roleid
		info.OwnerName, info.AuctionOverTime, info.VipLevel = res.Rolename, res.AuctionOverTime, uint8(res.Vip)
		m.updateHouse(msg.WorldId, info)
		m.syncSingle(k)
	}
	_ = p.SendProto(uproto.TypeHomeAuctionRe, &uproto.HomeAuctionRe{Retcode: res.Retcode, Roleid: msg.Roleid,
		WorldId: msg.WorldId, HouseId: msg.HouseId, Vip: res.Vip, Info: info})
}

// homeNormalBuy is GNormalHouseBuy::Handle + DBNormalHouseBuy.
func (s *Server) homeNormalBuy(p *PeerConn, body []byte) {
	var msg uproto.GNormalHouseBuy
	if decodeProto(body, &msg) != nil {
		return
	}
	m := s.ext.house
	reply := func(ret, world, house, tid int32) {
		_ = p.SendProto(uproto.TypeGNormalHouseBuyRe, &uproto.GNormalHouseBuyRe{Retcode: ret, Roleid: msg.Roleid, WorldId: world, HouseId: house, Tid: tid})
	}
	fail := func(ret int32) {
		homeVData(p, ret, msg.Roleid, msg.Vdata)
		reply(ret, 0, 0, 0)
	}
	if s.homeIsForbidAuction(msg.Roleid) {
		fail(homeRetForbid)
		return
	}
	m.mu.Lock()
	k, ok := m.firstFreeNormal(msg.WorldId)
	cfg, cfgOK := m.landmarkCfg(-1)
	o, online := s.roles.GetOnline(msg.Roleid)
	ret := int32(0)
	switch {
	case !ok:
		ret = homeRetNoFreeHouse
	case !cfgOK || !online:
		ret = homeRetNoConfig
	case int32(o.Level) < cfg.levelLimit:
		ret = homeRetLevel
	default:
		m.hx().reserved[k] = msg.Roleid
	}
	m.mu.Unlock()
	if ret != 0 {
		fail(ret)
		return
	}
	var res uproto.DBHomeAuctionRes
	callRet := s.homeDBCall(uproto.TypeDBNormalHouseBuy, &uproto.DBHomeAuctionReq{Roleid: msg.Roleid, WorldId: k.world, HouseId: k.id,
		Price: cfg.basePrice, ItemId: homeCoinItem, ItemLocation: 0, AuctionHoldTime: cfg.holdTime, Vdata: msg.Vdata}, &res)
	m.mu.Lock()
	delete(m.hx().reserved, k)
	m.mu.Unlock()
	if callRet != 0 {
		fail(1)
		return
	}
	homeVData(p, res.Retcode, msg.Roleid, res.Vdata)
	if res.Retcode != 0 {
		reply(res.Retcode, 0, 0, 0)
		return
	}
	m.mu.Lock()
	info := m.houses[k]
	m.mu.Unlock()
	info.Statu, info.Price, info.Cash, info.OwnerId = homeStatuAuction, cfg.basePrice, res.Cash, msg.Roleid
	info.OwnerName, info.AuctionOverTime = res.Rolename, res.AuctionOverTime
	m.updateHouse(k.world, info)
	m.syncSingle(k)
	reply(0, k.world, k.id, cfg.tid)
}

// homeIndoorBuy is GIndoorBuy::Handle + DBIndoorBuy: the first indoor, put on
// a random free normal house of a random open world.
func (s *Server) homeIndoorBuy(p *PeerConn, body []byte) {
	var msg uproto.GIndoorBuy
	if decodeProto(body, &msg) != nil {
		return
	}
	m := s.ext.house
	reply := func(ret int32, tid int32) {
		homeVData(p, ret, msg.Roleid, msg.Vdata)
		_ = p.SendProto(uproto.TypeGIndoorBuyRe, &uproto.GIndoorBuyRe{Retcode: int64(ret), Roleid: int32(msg.Roleid), Tid: tid})
	}
	m.mu.Lock()
	var worlds []int32
	for _, w := range m.openWorlds() {
		if _, ok := m.firstFreeNormal(w); ok {
			worlds = append(worlds, w)
		}
	}
	ret := int32(0)
	var k houseKey
	ind, indOK := m.indoorCfg(msg.HomeType)
	switch {
	case len(worlds) == 0:
		ret = homeRetNoFreeHouse
	case !indOK:
		ret = homeRetNoConfig
	default:
		k, _ = m.firstFreeNormal(worlds[rand.Intn(len(worlds))])
		m.hx().reserved[k] = msg.Roleid
	}
	m.mu.Unlock()
	if ret != 0 {
		reply(ret, 0)
		return
	}
	var res uproto.DBIndoorBuyRes
	callRet := s.homeDBCall(uproto.TypeDBIndoorBuy, &uproto.DBIndoorBuyReq{Roleid: msg.Roleid, WorldId: k.world, HouseId: k.id,
		HomeType: msg.HomeType, Price: ind.price, Tid: ind.id, Vdata: msg.Vdata}, &res)
	m.mu.Lock()
	delete(m.hx().reserved, k)
	m.mu.Unlock()
	if callRet != 0 {
		reply(1, 0)
		return
	}
	homeVData(p, res.Retcode, msg.Roleid, res.Vdata)
	tid := int32(0)
	if res.Retcode == 0 {
		tid = ind.id
		s.homeSetRoleIndoor(msg.Roleid, ind.id)
		var name []byte
		if o, ok := s.roles.GetOnline(msg.Roleid); ok {
			name = bytes.Clone(o.Name)
		}
		m.mu.Lock()
		info := m.houses[k]
		m.mu.Unlock()
		info.Statu, info.OwnerId, info.OwnerName, info.HomeType, info.AuctionOverTime = homeStatuAuction, msg.Roleid, name, msg.HomeType, 0
		m.updateHouse(k.world, info)
		m.syncSingle(k)
	}
	_ = p.SendProto(uproto.TypeGIndoorBuyRe, &uproto.GIndoorBuyRe{Retcode: int64(res.Retcode), Roleid: int32(msg.Roleid), Tid: tid})
}

// homeRevoke is the revoke_home_auction CommonCommand + DBHomeAuctionRevoke.
func (s *Server) homeRevoke(owner int64, world, house int32) {
	m := s.ext.house
	k := houseKey{world, house}
	line := int32(0)
	if o, ok := s.roles.GetOnline(owner); ok {
		line = o.LineID
	}
	reply := func(ret int32) {
		s.homeCC(line, commonCmdHomeRevoke, owner, int64(ret), world, house)
	}
	now := int32(time.Now().Unix())
	m.mu.Lock()
	hi, ok := m.houses[k]
	ret := int32(0)
	switch {
	case !ok:
		ret = homeRetBadHouse
	case hi.Statu != homeStatuAuction || hi.OwnerId != owner || hi.AuctionOverTime <= now:
		ret = homeRetNotAuction
	case !m.lockHouse(k):
		ret = homeRetLocked
	}
	m.mu.Unlock()
	if ret != 0 {
		reply(ret)
		return
	}
	defer m.unlockHouse(k)
	var res uproto.DBHomeAuctionRevokeRes
	if s.homeDBCall(uproto.TypeDBHomeAuctionRevoke, &uproto.DBHomeAuctionRevokeReq{OwnerId: owner, WorldId: world, HouseId: house}, &res) != 0 {
		reply(1)
		return
	}
	if res.Retcode == 0 {
		m.updateHouse(world, uproto.HouseInfo{Id: house, Statu: homeStatuFree})
		m.syncSingle(k)
	}
	reply(res.Retcode)
}

// homeInfoChangeReq is HomeInfoChange::Handle (GM: give a house to a role).
func (s *Server) homeInfoChangeReq(body []byte) {
	var msg uproto.HomeInfoChange
	if decodeProto(body, &msg) != nil {
		return
	}
	o, ok := s.roles.GetOnline(msg.OwnerId)
	if !ok {
		log.Printf("ctrl[home] HomeInfoChange: player %d not online", msg.OwnerId)
		return
	}
	if s.homeIsForbidAuction(msg.OwnerId) {
		log.Printf("ctrl[home] HomeInfoChange owner=%d world=%d house=%d result=%d", msg.OwnerId, msg.WorldId, msg.HouseId, homeRetForbid)
		return
	}
	ret := s.homeChangeInfo(msg.WorldId, uproto.HouseInfo{Id: msg.HouseId, Statu: homeStatuOwned, OwnerId: msg.OwnerId,
		OwnerName: bytes.Clone(o.Name), LastMaintainTime: int32(time.Now().Unix()), LastSuccessTime: int32(time.Now().Unix())})
	log.Printf("ctrl[home] HomeInfoChange owner=%d world=%d house=%d result=%d", msg.OwnerId, msg.WorldId, msg.HouseId, ret)
}

// ---- maintenance -----------------------------------------------------------

func (s *Server) homeMaintainQuery(body []byte) {
	var msg uproto.HomeMaintainQuery
	if decodeProto(body, &msg) != nil {
		return
	}
	o, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	m := s.ext.house
	re := &uproto.HomeMaintainQueryRe{UclientSid: int32(o.UclientSid), Retcode: homeRetBadHouse}
	m.mu.Lock()
	if k, ok := m.ownerIndex(msg.Roleid); ok {
		hi := m.houses[k]
		re.Retcode = 0
		re.Time, re.Money, re.Statu = hi.LastMaintainTime+homeWeek, hi.MaintainMoney, hi.MaintainStatu
		re.NextMaintainMoney, re.TakebackTime = hi.NextMaintainMoney, hi.LastSuccessTime+homeTakebackAge
	}
	m.mu.Unlock()
	s.gates.SendProtoToGate(o.GateSID, uproto.TypeHomeMaintainQueryRe, re)
}

func (s *Server) homeMaintainChange(p *PeerConn, body []byte) {
	var msg uproto.GHomeMaintainMoneyChange
	if decodeProto(body, &msg) != nil {
		return
	}
	m := s.ext.house
	fail := func(ret int32) {
		homeVData(p, ret, msg.Roleid, msg.Vdata)
		_ = p.SendProto(uproto.TypeGHomeMaintainMoneyChangeRe, &uproto.GHomeMaintainMoneyChangeRe{Retcode: ret, Roleid: msg.Roleid, Money: msg.Money})
	}
	m.mu.Lock()
	k, ok := m.ownerIndex(msg.Roleid)
	ret := int32(0)
	if !ok {
		ret = homeRetBadHouse
	} else {
		hi := m.houses[k]
		ind, indOK := m.indoorCfg(hi.HomeType)
		switch {
		case !indOK:
			ret = homeRetBadHouse
		case hi.MaintainMoney+msg.Money > ind.maintainLimit:
			ret = homeRetBadHouse
		case !m.lockHouse(k):
			ret = homeRetLocked
		}
	}
	m.mu.Unlock()
	if ret != 0 {
		fail(ret)
		return
	}
	var res uproto.DBHomeMaintainMoneyChangeRes
	if s.homeDBCall(uproto.TypeDBHomeMaintainMoneyChange, &uproto.DBHomeMaintainMoneyChangeReq{Roleid: msg.Roleid, WorldId: k.world,
		HouseId: k.id, Money: msg.Money, Vdata: msg.Vdata}, &res) != 0 {
		m.unlockHouse(k)
		fail(1)
		return
	}
	homeVData(p, res.Retcode, msg.Roleid, res.Vdata)
	if res.Retcode == 0 {
		m.applyMaintain(k, res.LastMaintainTime, res.LastSuccessTime, res.MaintainStatu, res.MaintainMoney, res.NextMaintainMoney)
	}
	m.unlockHouse(k)
	_ = p.SendProto(uproto.TypeGHomeMaintainMoneyChangeRe, &uproto.GHomeMaintainMoneyChangeRe{Retcode: res.Retcode, Roleid: msg.Roleid, Money: msg.Money})
}

// ---- access / announcement / visitor messages ------------------------------

func accessBits(a uint8) (c, f, l, t, x int8) {
	b := func(m uint8) int8 {
		if a&m != 0 {
			return 1
		}
		return 0
	}
	return b(1), b(2), b(4), b(8), b(0x10)
}

func (s *Server) homeAccessQuery(body []byte) {
	var msg uproto.HomeAccessQuery
	if decodeProto(body, &msg) != nil {
		return
	}
	o, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	m := s.ext.house
	m.mu.Lock()
	k, own := m.ownerIndex(msg.Roleid)
	access := m.houses[k].Access
	m.mu.Unlock()
	if !own {
		return
	}
	re := &uproto.HomeAccessUpdateRe{UclientSid: int64(o.UclientSid)}
	re.IsCouple, re.IsFriend, re.IsLeague, re.IsTeam, re.IsStrange = accessBits(access)
	s.gates.SendProtoToGate(o.GateSID, uproto.TypeHomeAccessUpdateRe, re)
}

func (s *Server) homeAccessUpdate(body []byte) {
	var msg uproto.HomeAccessUpdate
	if decodeProto(body, &msg) != nil {
		return
	}
	var access uint8
	for i, v := range []int8{msg.IsCouple, msg.IsFriend, msg.IsLeague, msg.IsTeam, msg.IsStrange} {
		if v != 0 {
			access |= 1 << uint(i)
		}
	}
	m := s.ext.house
	m.mu.Lock()
	k, own := m.ownerIndex(msg.Roleid)
	ret := int32(0)
	if !own {
		ret = homeRetBadHouse
	} else if !m.lockHouse(k) {
		ret = homeRetLocked
	}
	m.mu.Unlock()
	if ret == 0 {
		var res uproto.DBHomeAccessUpdateRes
		ret = s.homeDBCall(uproto.TypeDBHomeAccessUpdate, &uproto.DBHomeAccessUpdateReq{WorldId: k.world, HouseId: k.id, Roleid: msg.Roleid, Access: access}, &res)
		if ret == 0 {
			ret = res.Retcode
		}
		if ret == 0 {
			m.mu.Lock()
			hi := m.houses[k]
			hi.Access = access
			m.houses[k] = hi
			m.mu.Unlock()
			m.syncSingle(k)
		}
		m.unlockHouse(k)
	}
	if o, ok := s.roles.GetOnline(msg.Roleid); ok {
		re := &uproto.HomeAccessUpdateRe{UclientSid: int64(o.UclientSid), Retcode: ret}
		re.IsCouple, re.IsFriend, re.IsLeague, re.IsTeam, re.IsStrange = msg.IsCouple, msg.IsFriend, msg.IsLeague, msg.IsTeam, msg.IsStrange
		s.gates.SendProtoToGate(o.GateSID, uproto.TypeHomeAccessUpdateRe, re)
	}
}

func (s *Server) homeAnnouncementQuery(body []byte) {
	var msg uproto.HomeAnnouncementQuery
	if decodeProto(body, &msg) != nil {
		return
	}
	o, ok := s.roles.GetOnline(msg.RoleidRaise)
	if !ok {
		return
	}
	m := s.ext.house
	re := &uproto.HomeAnnouncementQueryRe{UclientSid: int32(o.UclientSid), Roleid: msg.RoleidQuery}
	m.mu.Lock()
	k, own := m.ownerIndex(msg.RoleidQuery)
	hi := m.houses[k]
	m.mu.Unlock()
	if own {
		re.Retcode = 1
		re.Data, re.Prof, re.Gender = hi.Announcement, hi.Prof, hi.Gender
		if li, _, ok := s.resolveRoleLeague(msg.RoleidQuery); ok {
			re.LeagueName = li.LeagueName
		}
	}
	s.gates.SendProtoToGate(o.GateSID, uproto.TypeHomeAnnouncementQueryRe, re)
}

func (s *Server) homeAnnouncementUpdate(body []byte) {
	var msg uproto.HomeAnnouncementUpdate
	if decodeProto(body, &msg) != nil {
		return
	}
	m := s.ext.house
	m.mu.Lock()
	k, own := m.ownerIndex(msg.Roleid)
	ret := int32(0)
	switch {
	case !own:
		ret = homeRetBadHouse
	case len(msg.Data) > homeAnnouncementMax:
		ret = homeRetBadHouse
	case !m.lockHouse(k):
		ret = homeRetLocked
	}
	m.mu.Unlock()
	if ret == 0 {
		var res uproto.DBHomeAnnouncementUpdateRes
		ret = s.homeDBCall(uproto.TypeDBHomeAnnouncementUpdate, &uproto.DBHomeAnnouncementUpdateReq{WorldId: k.world, HouseId: k.id,
			Roleid: msg.Roleid, Announcement: msg.Data}, &res)
		if ret == 0 {
			ret = res.Retcode
		}
		if ret == 0 {
			m.mu.Lock()
			hi := m.houses[k]
			hi.Announcement = bytes.Clone(msg.Data)
			m.houses[k] = hi
			m.mu.Unlock()
		}
		m.unlockHouse(k)
	}
	if o, ok := s.roles.GetOnline(msg.Roleid); ok {
		re := &uproto.HomeAnnouncementUpdateRe{UclientSid: int32(o.UclientSid)}
		if ret == 0 { // DBHomeAnnouncementUpdate::DoResponse: 1 is success here, 0 a failure
			re.Retcode = 1
		}
		s.gates.SendProtoToGate(o.GateSID, uproto.TypeHomeAnnouncementUpdateRe, re)
	}
}

// homeGetVisitorMessage is HomeGetVisitorMessage + InitHomeGetVisitorMessageRe.
func (s *Server) homeGetVisitorMessage(body []byte) {
	var msg uproto.HomeGetVisitorMessage
	if decodeProto(body, &msg) != nil {
		return
	}
	s.homeSendVisitorMessages(msg.OwnerId, msg.VisitorId)
}

// homeSendVisitorMessages sends HomeGetVisitorMessage_Re (InitHomeGetVisitorMessageRe
// of the owner's house) to the online role.
func (s *Server) homeSendVisitorMessages(owner, to int64) {
	o, ok := s.roles.GetOnline(to)
	if !ok {
		return
	}
	m := s.ext.house
	re := &uproto.HomeGetVisitorMessageRe{UclientSid: o.UclientSid}
	m.mu.Lock()
	if k, own := m.ownerIndex(owner); own {
		hi := m.houses[k]
		re.High, re.Middle, re.Low = homeGift(&hi, 2), homeGift(&hi, 1), homeGift(&hi, 0)
		for _, nm := range hi.Messages {
			vm := uproto.VisitorMessage{Roleid: nm.Roleid, Name: nm.Name, Prof: nm.Prof, Gender: nm.Gender, Content: nm.Content,
				Time: nm.Time, WorldId: -1, HouseId: -1}
			if vk, ok := m.ownerIndex(nm.Roleid); ok {
				vm.WorldId, vm.HouseId = vk.world, vk.id
			}
			re.MessageVector = append(re.MessageVector, vm)
		}
	}
	m.mu.Unlock()
	s.gates.SendProtoToGate(o.GateSID, uproto.TypeHomeGetVisitorMessageRe, re)
}

func (s *Server) homeSetVisitorMessage(body []byte) {
	var msg uproto.HomeSetVisitorMessage
	if decodeProto(body, &msg) != nil {
		return
	}
	o, ok := s.roles.GetOnline(msg.VisitorId)
	if !ok {
		return
	}
	m := s.ext.house
	m.mu.Lock()
	k, own := m.ownerIndex(msg.OwnerId)
	m.mu.Unlock()
	if !own {
		return
	}
	nm := uproto.NetVisitorMessage{Roleid: msg.VisitorId, Name: bytes.Clone(o.Name), Prof: o.Prof, Gender: o.Gender,
		Content: bytes.Clone(msg.Content), Time: time.Now().Unix()}
	var res uproto.DBHomeVisitorMessageSetRes
	if s.homeDBCall(uproto.TypeDBHomeVisitorMessageSet, &uproto.DBHomeVisitorMessageSetReq{Owner: msg.OwnerId, WorldId: k.world,
		HouseId: k.id, Message: nm}, &res) != 0 {
		return
	}
	if res.Retcode == 0 { // DBHomeVisitorMessageSet::DoResponse: AddNewVisitorMessage
		m.mu.Lock()
		hi := m.houses[k]
		msgs := append(append([]uproto.NetVisitorMessage(nil), hi.Messages...), nm)
		sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].Time > msgs[j].Time })
		if len(msgs) > 10 {
			msgs = msgs[:10]
		}
		hi.Messages = msgs
		m.houses[k] = hi
		m.mu.Unlock()
	}
	// then the fresh message board goes back to the writer (the client waits for it)
	s.homeSendVisitorMessages(msg.OwnerId, msg.VisitorId)
}

// homeNormalHouseList is NormalHouseListGet + GetSocialRelation: the owned
// normal houses (20..519) of a world.
func (s *Server) homeNormalHouseList(body []byte) {
	var msg uproto.NormalHouseListGet
	if decodeProto(body, &msg) != nil {
		return
	}
	o, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	m := s.ext.house
	re := &uproto.NormalHouseListGetRe{WorldId: msg.WorldId, UclientSid: int32(o.UclientSid)}
	type row struct {
		hi uproto.HouseInfo
		in int32
	}
	var rows []row
	m.mu.Lock()
	for id := homeConfigMaxSpecial + 1; id < homeHousesPerWorld; id++ {
		hi, ok := m.houses[houseKey{msg.WorldId, id}]
		if !ok || hi.Statu != homeStatuOwned {
			continue
		}
		var tid int32
		if c, ok := m.indoorCfg(hi.HomeType); ok {
			tid = c.id
		}
		rows = append(rows, row{hi, tid})
	}
	m.mu.Unlock()
	for _, r := range rows {
		it := uproto.HouseItem{HouseId: uint16(r.hi.Id), Prof: r.hi.Prof, Gender: r.hi.Gender, Roleid: r.hi.OwnerId,
			RoleName: r.hi.OwnerName, HouseType: r.hi.HomeType, IndoorTid: r.in}
		if s.homeIsFriend(msg.Roleid, r.hi.OwnerId) {
			it.IsFriend = 1
		}
		if s.homeIsLeaguemate(msg.Roleid, r.hi.OwnerId) {
			it.IsLeaguemate = 1
		}
		if homeGift(&r.hi, 0)+homeGift(&r.hi, 1)+homeGift(&r.hi, 2) > 0 {
			it.IsHaveGift = 1
		}
		re.HouseItemVector = append(re.HouseItemVector, it)
	}
	s.gates.SendProtoToGate(o.GateSID, uproto.TypeNormalHouseListGetRe, re)
}

// homeWorldCountDown is HomeWorldOpenCountDown (GetWorldOpenCountDown):
// Index = the next world, Now = free landmark houses left above the
// threshold, Limit = the threshold (approximation of the original sums).
func (s *Server) homeWorldCountDown(body []byte) {
	var msg uproto.HomeWorldOpenCountDown
	if decodeProto(body, &msg) != nil {
		return
	}
	o, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	m := s.ext.house
	re := &uproto.HomeWorldOpenCountDownRe{UclientSid: int64(o.UclientSid)}
	m.mu.Lock()
	open := m.openWorlds()
	if len(open) > 0 && len(open) < homeMaxWorlds {
		re.Index = uint8(open[len(open)-1] + 1)
		inv := m.inventory()
		row := homeWorldTable[min(len(open), len(homeWorldTable)-1)]
		for t := 1; t < 4; t++ {
			re.Limit += row[t]
			re.Now += max(inv[t], row[t])
		}
	}
	m.mu.Unlock()
	s.gates.SendProtoToGate(o.GateSID, uproto.TypeHomeWorldOpenCountDownRe, re)
}

// ---- hooks -----------------------------------------------------------------

// homeOnDBConnect is the SetDBConnState part: open a world when needed,
// start the heartbeat (house cache is loaded by HouseManager.LoadFromDB).
func (s *Server) homeOnLoaded() {
	m := s.ext.house
	m.startHomeLoop()
	m.checkInventory()
	go s.homeLivableTopInit() // home_top.go
	_, data := m.openWorldData()
	for _, line := range s.lines.LineIDs() {
		s.lines.SendProtoToLine(line, uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdOpenWorlds, Data: data})
	}
}

// homeOnRoleOnline sends the role's house state to its line.
func (s *Server) homeOnRoleOnline(roleID int64) {
	go s.homeSyncHostX(roleID, -1, true)
}
