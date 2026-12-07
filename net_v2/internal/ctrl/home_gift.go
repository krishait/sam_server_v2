package ctrl

import (
	"encoding/binary"
	"log"
	"math/rand"
	"time"

	"samnet/internal/uproto"
)

// home_gift.go (2026-12-07): the rest of the original ctrl HomeManager
// CommonCommands from GS (third part of the home port).
//
//   - 13 home_inventory_query {p1_64 role} -> CommonCommand 12 {role} with
//     data = BE i32 6, BE i32 free normal houses in the open worlds
//     (GetNormalHouseInventory), to the asking line.
//   - 14 home_debug {p1_64 owner, p2 cmd}: 0 = maintenance one week earlier
//     (last maintain / last success - 604800), 1 = livable = p1, 2 = statu 1
//     house {p2_64 world, p1 house} of the role ends now. House locked during
//     DBHomeDebug; refusals -> CommonCommand 15 {owner, ret} (-1 no house,
//     0 locked for cmd 0/1, 2 DB down).
//   - 15 home_normal_landmark_active {p1_64 role}: a role whose house was
//     taken back gets a free normal house of a random open world
//     (DBLandmarkActive) -> CommonCommand 16 {role, 0, ret} (492 none free,
//     486 already has / bids on a house).
//   - 16 home_owner_update_giftbag {p1_64 owner, p1 bag 0..2, p2 count},
//     17 home_owner_obtain_all_giftbag {p1_64 owner} -> CommonCommand 22
//     {owner, high, middle, low} to the owner's line + visitor messages,
//     18 home_owner_update_mine {p1_64 owner, p1 delta} -> CommonCommand 21
//     {owner, delta} to the line of the open home instance,
//     19 home_visitor_gather_indoor_mine {p1_64 owner, p2_64 visitor, p1 n}.
//     All via DBHomeGiftUpdate (operate 0..3) on the owner's house (statu 2);
//     the house cache gift map follows, then SyncHostHouseInfo to the owner.

const (
	commonCmdG2CHomeInventory  int32 = 13
	commonCmdG2CHomeDebug      int32 = 14
	commonCmdG2CHomeLandmark   int32 = 15
	commonCmdG2CHomeGiftUpdate int32 = 16
	commonCmdG2CHomeGiftObtain int32 = 17
	commonCmdG2CHomeMineUpdate int32 = 18
	commonCmdG2CHomeMineGather int32 = 19
	commonCmdHomeInventoryRe   int32 = 12 // ctrl -> GS
	commonCmdHomeDebugRe       int32 = 15 // ctrl -> GS
	commonCmdHomeLandmarkRe    int32 = 16 // ctrl -> GS
	commonCmdHomeMineSync      int32 = 21 // ctrl -> GS (home instance line)
	commonCmdHomeGiftObtainRe  int32 = 22 // ctrl -> GS
	homeDebugWeek              int32 = 604800
)

// DBHomeGiftUpdate operate values.
const (
	homeGiftUpdate     int32 = 0
	homeGiftObtainAll  int32 = 1
	homeGiftUpdateMine int32 = 2
	homeGiftGather     int32 = 3
)

// homeGiftCommonCommand handles CommonCommand 13..19 from the GS line p.
func (s *Server) homeGiftCommonCommand(p *PeerConn, msg *uproto.CommonCommand) bool {
	from := s.lines.LineIDForPeer(p)
	switch msg.Cmd {
	case commonCmdG2CHomeInventory:
		s.homeInventoryQuery(from, msg.P1_64)
	case commonCmdG2CHomeDebug:
		go s.homeDebug(from, msg)
	case commonCmdG2CHomeLandmark:
		go s.homeLandmarkActive(from, msg.P1_64)
	case commonCmdG2CHomeGiftUpdate:
		m := []uproto.Pair_int32_int32{{Key: msg.P1, Val: msg.P2}}
		go s.homeGiftCall(msg.P1_64, 0, homeGiftUpdate, m)
	case commonCmdG2CHomeGiftObtain:
		go s.homeGiftCall(msg.P1_64, 0, homeGiftObtainAll, nil)
	case commonCmdG2CHomeMineUpdate:
		go s.homeGiftCall(msg.P1_64, 0, homeGiftUpdateMine, []uproto.Pair_int32_int32{{Key: 3, Val: msg.P1}})
	case commonCmdG2CHomeMineGather:
		go s.homeGiftCall(msg.P1_64, msg.P2_64, homeGiftGather, []uproto.Pair_int32_int32{{Key: 4, Val: msg.P1}})
	default:
		return false
	}
	return true
}

// freeNormalCount is the free normal houses of the open worlds.
func (m *HouseManager) freeNormalCount() int32 {
	n := int32(0)
	for _, w := range m.openWorlds() {
		for id := homeConfigMaxSpecial + 1; id < homeHousesPerWorld; id++ {
			k := houseKey{w, id}
			if hi, ok := m.houses[k]; ok && m.isFreeNormal(k, &hi) {
				n++
			}
		}
	}
	return n
}

func (s *Server) homeInventoryQuery(line int32, roleID int64) {
	m := s.ext.house
	m.mu.Lock()
	n := m.freeNormalCount()
	m.mu.Unlock()
	data := make([]byte, 8)
	binary.BigEndian.PutUint32(data[0:4], 6)
	binary.BigEndian.PutUint32(data[4:8], uint32(n))
	if line > 0 {
		_ = s.lines.SendProtoToLine(line, uproto.TypeCommonCommand,
			&uproto.CommonCommand{Cmd: commonCmdHomeInventoryRe, P1_64: roleID, Data: data})
	}
}

// homeDebug is CommonCommand::g2c_home_debug + DBHomeDebug::DoResponse.
func (s *Server) homeDebug(line int32, msg *uproto.CommonCommand) {
	m := s.ext.house
	owner, cmd := msg.P1_64, msg.P2
	ret := int32(-1)
	var k houseKey
	var info uproto.HouseInfo
	ok := false
	m.mu.Lock()
	switch cmd {
	case 0, 1:
		if k, ok = m.ownerIndex(owner); ok {
			if !m.lockHouse(k) {
				ok, ret = false, 0
			} else {
				info = m.houses[k]
				if cmd == 0 {
					info.LastMaintainTime -= homeDebugWeek
					info.LastSuccessTime -= homeDebugWeek
				} else {
					info.LivableValue = float32(msg.P1)
				}
			}
		}
	case 2:
		k = houseKey{int32(msg.P2_64), msg.P1}
		if hi, found := m.houses[k]; found && hi.Statu == homeStatuAuction && hi.OwnerId == owner && m.lockHouse(k) {
			ok, info = true, hi
			info.AuctionOverTime = int32(time.Now().Unix())
		}
	default:
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	if !ok {
		s.homeCC(line, commonCmdHomeDebugRe, owner, int64(ret), 0, 0)
		return
	}
	var res uproto.DBHomeDebugRes
	if s.homeDBCall(uproto.TypeDBHomeDebug, &uproto.DBHomeDebugReq{WorldId: k.world, HouseId: k.id, Info: info, CmdType: cmd}, &res) != 0 {
		m.unlockHouse(k)
		s.homeCC(line, commonCmdHomeDebugRe, owner, 2, 0, 0)
		return
	}
	log.Printf("ctrl[home] debug owner=%d cmd=%d house=%d:%d ret=%d", owner, cmd, k.world, k.id, res.Retcode)
	if res.Retcode == 0 {
		m.mu.Lock()
		m.houses[k] = info
		m.mu.Unlock()
		if cmd == 1 {
			s.homeSyncLivable(info.OwnerId, info.LivableValue)
			s.homeSyncHost(info.OwnerId, -1)
		}
	}
	m.unlockHouse(k)
}

// homeLandmarkActive is HomeManager::NormalLandmarkActive +
// DBLandmarkActive::DoResponse.
func (s *Server) homeLandmarkActive(line int32, roleID int64) {
	m := s.ext.house
	ret := int32(0)
	var k houseKey
	m.mu.Lock()
	var worlds []int32
	for _, w := range m.openWorlds() {
		if _, ok := m.firstFreeNormal(w); ok {
			worlds = append(worlds, w)
		}
	}
	if len(worlds) == 0 {
		ret = homeRetNoFreeHouse
	} else if _, own := m.ownerIndex(roleID); own {
		ret = homeRetForbid
	} else if _, auc := m.auctionIndex(roleID); auc {
		ret = homeRetForbid
	} else {
		k, _ = m.firstFreeNormal(worlds[rand.Intn(len(worlds))])
		m.hx().reserved[k] = roleID
	}
	m.mu.Unlock()
	if ret != 0 {
		s.homeCC(line, commonCmdHomeLandmarkRe, roleID, 0, ret, 0)
		return
	}
	var res uproto.DBLandmarkActiveRes
	callRet := s.homeDBCall(uproto.TypeDBLandmarkActive, &uproto.DBLandmarkActiveReq{Roleid: roleID, WorldId: k.world, HouseId: k.id}, &res)
	m.mu.Lock()
	delete(m.hx().reserved, k)
	m.mu.Unlock()
	if callRet != 0 {
		s.homeCC(line, commonCmdHomeLandmarkRe, roleID, 0, 2, 0)
		return
	}
	log.Printf("ctrl[home] landmark active role=%d house=%d:%d ret=%d", roleID, k.world, k.id, res.Result)
	if res.Result == 0 {
		if o, ok := s.roles.GetOnline(roleID); ok && len(res.Info.OwnerName) == 0 {
			res.Info.OwnerName = append([]byte(nil), o.Name...)
		}
		m.updateHouse(k.world, res.Info)
		m.syncSingle(k)
	}
	s.homeCC(line, commonCmdHomeLandmarkRe, roleID, 0, res.Result, 0)
}

// homeGiftCall is HomeManager::Pre* + DBHomeGiftUpdate::DoResponse.
func (s *Server) homeGiftCall(owner, visitor int64, op int32, gifts []uproto.Pair_int32_int32) {
	m := s.ext.house
	m.mu.Lock()
	k, ok := m.ownerIndex(owner)
	m.mu.Unlock()
	if !ok {
		return
	}
	var res uproto.DBHomeGiftUpdateRes
	if s.homeDBCall(uproto.TypeDBHomeGiftUpdate, &uproto.DBHomeGiftUpdateReq{Owner: owner, Visitor: visitor, WorldId: k.world,
		HouseId: k.id, Operate: op, GiftbagInfoMap: gifts}, &res) != 0 {
		return
	}
	log.Printf("ctrl[home] gift owner=%d visitor=%d op=%d ret=%d gifts=%v", owner, visitor, op, res.Retcode, res.GiftbagInfoMap)
	if res.Retcode != 0 {
		return
	}
	resGift := func(key int32) int32 { return homeGiftOf(res.GiftbagInfoMap, key) }
	m.mu.Lock()
	hi, found := m.houses[k]
	if !found || hi.OwnerId != owner || hi.Statu != homeStatuOwned {
		m.mu.Unlock()
		return
	}
	// copies of the house share the slice: change a private copy
	hi.GiftbagInfoMap = append([]uproto.Pair_int32_int32(nil), hi.GiftbagInfoMap...)
	add := func(key, d int32) { setHomeGift(&hi, key, homeGift(&hi, key)+d) }
	switch op {
	case homeGiftUpdate:
		for key := int32(0); key <= 2; key++ {
			add(key, resGift(key))
		}
	case homeGiftObtainAll:
		for key := int32(0); key <= 2; key++ {
			add(key, -resGift(key))
		}
	case homeGiftUpdateMine:
		add(3, resGift(3))
	case homeGiftGather:
		add(4, homeGiftOf(gifts, 4))
	}
	m.houses[k] = hi
	m.mu.Unlock()

	switch op {
	case homeGiftObtainAll:
		if o, ok := s.roles.GetOnline(owner); ok {
			if o.LineID > 0 {
				s.homeCC(o.LineID, commonCmdHomeGiftObtainRe, owner, int64(resGift(2)), resGift(1), resGift(0))
			}
			s.homeGetVisitorMessage(encodeMsgLocal(&uproto.HomeGetVisitorMessage{OwnerId: owner, VisitorId: owner}))
		}
	case homeGiftUpdateMine:
		h := s.home()
		h.mu.Lock()
		line := int32(0)
		if in := h.insts[owner]; in != nil && !in.pending {
			line = in.line
		}
		h.mu.Unlock()
		s.homeCC(line, commonCmdHomeMineSync, owner, int64(resGift(3)), 0, 0)
	}
	s.homeSyncHost(owner, -1)
}

func homeGiftOf(m []uproto.Pair_int32_int32, key int32) int32 {
	for _, p := range m {
		if p.Key == key {
			return p.Val
		}
	}
	return 0
}

func setHomeGift(hi *uproto.HouseInfo, key, val int32) {
	for i := range hi.GiftbagInfoMap {
		if hi.GiftbagInfoMap[i].Key == key {
			hi.GiftbagInfoMap[i].Val = val
			return
		}
	}
	hi.GiftbagInfoMap = append(hi.GiftbagInfoMap, uproto.Pair_int32_int32{Key: key, Val: val})
	for i := len(hi.GiftbagInfoMap) - 1; i > 0 && hi.GiftbagInfoMap[i].Key < hi.GiftbagInfoMap[i-1].Key; i-- {
		hi.GiftbagInfoMap[i], hi.GiftbagInfoMap[i-1] = hi.GiftbagInfoMap[i-1], hi.GiftbagInfoMap[i]
	}
}
