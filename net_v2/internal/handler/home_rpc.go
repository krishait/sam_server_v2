package handler

import (
	"bytes"
	"log"
	"sort"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// home_rpc.go (2026-12-07): the home ("Садиба") ownership RPCs of the
// original gamedb, ported from the disassembly of server_old/server2/net/db:
// DBHomeAuction, DBNormalHouseBuy, DBIndoorBuy, DBHomeInfoChange,
// DBHomeAuctionRevoke, DBHomeMaintainMoneyChange / Deduct,
// DBHomeAnnouncementUpdate, DBHomeAccessUpdate, DBHomeVisitorMessageSet,
// DBHomeNewWorldOpen, DBHomeGiftInfoReset, DBOwnerLeagueIDGet,
// CtrlRevokeHouse and the full DBHouseInfoGet (all 6 x 520 houses).
//
// House statu: 0 free, 1 auction / bought and waiting for the ctrl heartbeat,
// 2 owned, 3 world not open yet. Prices are paid with the home coin item
// (2523) taken from the vital data bag sent by GS.

const (
	homeCoinItem        int32 = 2523 // 0x9db
	homeRetTimestamp    int32 = 55   // 0x37 bag timestamp mismatch
	homeRetNoItem       int32 = 334  // 0x14e not enough items
	homeRetNoHouse      int32 = 483  // 0x1e3
	homeRetAuctionOver  int32 = 484  // 0x1e4
	homeRetNoConfig     int32 = 485  // 0x1e5
	homeRetForbid       int32 = 486  // 0x1e6 already has a home
	homeRetNotEnough    int32 = 494  // 0x1ee not enough home coins / maintain money
	homeWorldFirst      int32 = 55
	homeWorldLast       int32 = 60
	homeHousesPerWorld  int32 = 520
	homeSpecialMax      int32 = 19
	homeWeek            int32 = 604800
	homeStatuFree       uint8 = 0
	homeStatuAuction    uint8 = 1
	homeStatuOwn        uint8 = 2
	homeStatuClosed     uint8 = 3
	homeVisitorMsgLimit       = 10
	homeAccessAll       uint8 = 0x1f
)

// homeConsumeItem is DeductItem / the inline loop of DBHomeAuction: take
// count items itemID (no expire date) from the bag list at loc, record the
// changed slots in delta and return what is still missing.
func homeConsumeItem(bag, delta *uproto.RoleBag, itemID, loc, count int32) int32 {
	list := backpackForLocation(bag, loc)
	dl := backpackForLocation(delta, loc)
	if list == nil || dl == nil {
		return count
	}
	for i := 0; i < len(*list) && count > 0; {
		it := &(*list)[i]
		if it.Id != itemID || it.ExpireDate > 0 {
			i++
			continue
		}
		if it.TotalCount >= count {
			it.TotalCount -= count
			count = 0
		} else {
			count -= it.TotalCount
			it.TotalCount = 0
		}
		if it.MallCount > it.TotalCount {
			it.MallCount = it.TotalCount
		}
		upsertDeltaItem(dl, cloneRoleItem(*it))
		if it.TotalCount == 0 {
			*list = append((*list)[:i], (*list)[i+1:]...)
			continue
		}
		i++
	}
	return count
}

// homeBagTimestampOK compares the bag save counter of the vital data with
// the stored bag (original: "timestamp mismatch" -> 55). Only an older
// counter is refused.
func homeBagTimestampOK(tx *store.Tx, roleID int64, vd *uproto.VitalRoleData) bool {
	raw, ok, _ := tx.Get("bag", uproto.KeyI64(roleID))
	if !ok {
		return true
	}
	var bag uproto.RoleBag
	if decodeMsg(raw, &bag) != nil {
		return true
	}
	return vd.Bag.DbSaveCounter >= bag.DbSaveCounter
}

// homePayItems takes price home coins at loc from req vdata, saves the bag
// and fills the delta vdata (cash fields from the account). Returns retcode.
func homePayItems(tx *store.Tx, roleID int64, vd, delta *uproto.VitalRoleData, loc, price int32) int32 {
	if !homeBagTimestampOK(tx, roleID, vd) {
		return homeRetTimestamp
	}
	if price < 0 {
		return homeRetNoItem
	}
	if left := homeConsumeItem(&vd.Bag, &delta.Bag, homeCoinItem, loc, price); left != 0 {
		return homeRetNoItem
	}
	delta.Bag.DbSaveCounter = vd.Bag.DbSaveCounter
	delta.Bag.Money = vd.Bag.Money
	delta.Bag.BindCash = vd.Bag.BindCash
	if err := applyVitalRoleData(tx, roleID, vd); err != nil {
		return uproto.ErrDBUnknown
	}
	creditMailCashAndFillVdata(tx, vd.Accountid, 0, delta)
	return uproto.ErrSuccess
}

func homeRoleBase(tx *store.Tx, roleID int64) (uproto.RoleBase, bool) {
	var rb uproto.RoleBase
	raw, ok, _ := tx.Get("base", uproto.KeyI64(roleID))
	if !ok || decodeMsg(raw, &rb) != nil {
		return rb, false
	}
	return rb, true
}

func homeRoleProf(tx *store.Tx, roleID int64) uint8 {
	var rd uproto.RoleDetail
	raw, ok, _ := tx.Get("detail", uproto.KeyI64(roleID))
	if !ok || decodeMsg(raw, &rd) != nil {
		return 0
	}
	return rd.Prof
}

// homeVipLevel is CalcVipLevel(account cash_add): thresholds of the VIP
// config from DBTemplRegister that the value reaches.
func (h *Handler) homeVipLevel(tx *store.Tx, accountID []byte) int32 {
	h.mu.RLock()
	req := h.homeVipCfg.CashAddRequired
	h.mu.RUnlock()
	if len(accountID) == 0 || len(req) == 0 {
		return 0
	}
	var acc uproto.Account
	raw, ok, _ := tx.Get("account", uproto.KeyOctets(accountID))
	if !ok || decodeMsg(raw, &acc) != nil {
		return 0
	}
	lv := int32(0)
	for _, need := range req {
		if need == 0 || int64(need) > int64(acc.CashAdd) {
			break
		}
		lv++
	}
	return lv
}

// maintainRate is DBManager::GetHouseMaintainRate.
func (c *homeCalc) maintainRate(houseID int32) float32 {
	if houseID > homeSpecialMax {
		houseID = -1
	}
	if lm, ok := c.landmark[houseID]; ok {
		return lm.WeeklyMaintainRate
	}
	return 1
}

// nextMaintainMoney is CalcNextMaintainMoney(HouseInfo const&).
func (c *homeCalc) nextMaintainMoney(hi *uproto.HouseInfo, now int32) int32 {
	if hi.Statu != homeStatuOwn {
		return 0
	}
	base := int32(0)
	if in := c.indoorConfig(hi.HomeType); in != nil {
		base = int32(float32(in.WeeklyMaintainMoney) * c.maintainRate(hi.Id))
	}
	weeks := (now - hi.LastSuccessTime) / homeWeek
	f := float32(1)
	if weeks > 1 {
		f = float32(float64(weeks-1) + 0.3)
	}
	return int32(float32(base) * f)
}

// addDefaultFurniture is AddNewSpecialFurniture(IndoorConfig const&, HomeInstance&).
func addDefaultFurniture(in *uproto.IndoorConfig, hi *uproto.HomeInstance) {
	next := int32(0)
	for _, p := range hi.FurnitureInfoMap {
		if p.Key >= next {
			next = p.Key + 1
		}
	}
	for _, tid := range in.Tid {
		hi.FurnitureInfoMap = append(hi.FurnitureInfoMap, uproto.Pair_int32_FurnitureInfo{
			Key: next, Val: uproto.FurnitureInfo{Index: next, Statu: 1, Tid: tid},
		})
		next++
	}
}

func (h *Handler) registerHome() {
	h.rpcHandlers[uproto.TypeDBHomeInstanceInfoGet] = h.onDBHomeInstanceInfoGet
	h.rpcHandlers[uproto.TypeDBHouseInfoGet] = h.onDBHouseInfoGetHome
	h.rpcHandlers[uproto.TypeDBHomeAuction] = h.onDBHomeAuction
	h.rpcHandlers[uproto.TypeDBNormalHouseBuy] = h.onDBNormalHouseBuy
	h.rpcHandlers[uproto.TypeDBIndoorBuy] = h.onDBIndoorBuy
	h.rpcHandlers[uproto.TypeDBHomeInfoChange] = h.onDBHomeInfoChange
	h.rpcHandlers[uproto.TypeDBHomeAuctionRevoke] = h.onDBHomeAuctionRevoke
	h.rpcHandlers[uproto.TypeDBHomeMaintainMoneyChange] = h.onDBHomeMaintainMoneyChange
	h.rpcHandlers[uproto.TypeDBHomeMaintainMoneyDeduct] = h.onDBHomeMaintainMoneyDeduct
	h.rpcHandlers[uproto.TypeDBHomeAnnouncementUpdate] = h.onDBHomeAnnouncementUpdate
	h.rpcHandlers[uproto.TypeDBHomeAccessUpdate] = h.onDBHomeAccessUpdate
	h.rpcHandlers[uproto.TypeDBHomeVisitorMessageSet] = h.onDBHomeVisitorMessageSet
	h.rpcHandlers[uproto.TypeDBHomeNewWorldOpen] = h.onDBHomeNewWorldOpen
	h.rpcHandlers[uproto.TypeDBHomeGiftInfoReset] = h.onDBHomeGiftInfoReset
	h.rpcHandlers[uproto.TypeDBOwnerLeagueIDGet] = h.onDBOwnerLeagueIDGetHome
	h.rpcHandlers[uproto.TypeCtrlRevokeHouse] = h.onCtrlRevokeHouse
	h.registerHomeDecor() // home_decor.go
}

// onDBHomeAuction is DBHomeAuction::DoRequest: a bid on a landmark house.
// The bidder must have a home (home instance placed, not frozen); the price is
// paid with home coins. Statu 0 -> auction ends after hold time; statu 1 (a
// higher bid) -> at least 10 minutes left. The previous bidder is refunded by
// ctrl (HomeManager::UpdateHouseInfo mail 9992).
func (h *Handler) onDBHomeAuction(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeAuctionReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeAuctionRes{Retcode: uproto.ErrDBUnknown, Vdata: emptyDeltaVdata(&req.Vdata)}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		inst, ok := getHomeInstance(tx, req.Roleid)
		if !ok {
			res.Retcode = -2
			return nil
		}
		if inst.WorldId == -1 || inst.HouseId == -1 || inst.InstanceStatu == 1 {
			res.Retcode = homeRetNoHouse
			return nil
		}
		house, found := getHouse(tx, req.WorldId, req.HouseId)
		if !found {
			house = uproto.HouseInfo{Id: req.HouseId}
		}
		if rc := homePayItems(tx, req.Roleid, &req.Vdata, &res.Vdata, req.ItemLocation, req.Price); rc != uproto.ErrSuccess {
			res.Retcode = rc
			return errHomeAbort
		}
		rb, _ := homeRoleBase(tx, req.Roleid)
		over := house.AuctionOverTime
		if house.Statu == homeStatuAuction {
			if now+600 > over {
				over = now + 600
			}
		} else {
			over = now + req.AuctionHoldTime
		}
		house.Statu = homeStatuAuction
		house.Price = req.Price
		house.Cash = 0
		house.OwnerId = req.Roleid
		house.OwnerName = bytes.Clone(rb.Name)
		house.AuctionOverTime = over
		if err := putHouse(tx, req.WorldId, &house); err != nil {
			return err
		}
		res.Retcode = uproto.ErrSuccess
		res.Rolename = bytes.Clone(rb.Name)
		res.AuctionOverTime = over
		res.Cash = 0
		res.Vip = h.homeVipLevel(tx, req.Vdata.Accountid)
		return nil
	})
	if res.Retcode != uproto.ErrSuccess {
		res.Vdata = emptyDeltaVdata(&req.Vdata)
	}
	log.Printf("db[home] DBHomeAuction role=%d world=%d house=%d price=%d ret=%d", req.Roleid, req.WorldId, req.HouseId, req.Price, res.Retcode)
	return encodeMsg(&res), nil
}

// errHomeAbort rolls a write transaction back after a refused request.
var errHomeAbort = errAbortTx{}

type errAbortTx struct{}

func (errAbortTx) Error() string { return "home: request refused" }

// onDBNormalHouseBuy is DBNormalHouseBuy::DoRequest: pay a normal house; it
// goes to statu 1 with auction_over_time = now, so the next ctrl heartbeat
// makes the buyer the owner.
func (h *Handler) onDBNormalHouseBuy(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeAuctionReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeAuctionRes{Retcode: uproto.ErrDBUnknown, Vdata: emptyDeltaVdata(&req.Vdata)}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		house, found := getHouse(tx, req.WorldId, req.HouseId)
		if !found {
			house = uproto.HouseInfo{Id: req.HouseId}
		}
		if house.Statu != homeStatuFree {
			res.Retcode = homeRetAuctionOver
			return nil
		}
		if rc := homePayItems(tx, req.Roleid, &req.Vdata, &res.Vdata, req.ItemLocation, req.Price); rc != uproto.ErrSuccess {
			res.Retcode = rc
			return errHomeAbort
		}
		rb, _ := homeRoleBase(tx, req.Roleid)
		house.Statu = homeStatuAuction
		house.Price = req.Price
		house.Cash = 0
		house.OwnerId = req.Roleid
		house.OwnerName = bytes.Clone(rb.Name)
		house.AuctionOverTime = now
		if err := putHouse(tx, req.WorldId, &house); err != nil {
			return err
		}
		res.Retcode = uproto.ErrSuccess
		res.Rolename = bytes.Clone(rb.Name)
		res.AuctionOverTime = now
		res.Vip = h.homeVipLevel(tx, req.Vdata.Accountid)
		return nil
	})
	if res.Retcode != uproto.ErrSuccess {
		res.Vdata = emptyDeltaVdata(&req.Vdata)
	}
	log.Printf("db[home] DBNormalHouseBuy role=%d world=%d house=%d price=%d ret=%d", req.Roleid, req.WorldId, req.HouseId, req.Price, res.Retcode)
	return encodeMsg(&res), nil
}

// onDBIndoorBuy is DBIndoorBuy::DoRequest: the first home. Creates the home
// instance (indoor type + default furniture of INDOOR_CONFIG) and puts the
// role on a free normal house with statu 1 (owned at the next heartbeat).
func (h *Handler) onDBIndoorBuy(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBIndoorBuyReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBIndoorBuyRes{Retcode: uproto.ErrDBUnknown, Vdata: emptyDeltaVdata(&req.Vdata)}
	calc := h.homeCalc()
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		in := calc.indoorConfig(req.HomeType)
		if in == nil {
			res.Retcode = homeRetNoConfig
			return nil
		}
		if _, ok := getHomeInstance(tx, req.Roleid); ok {
			res.Retcode = homeRetForbid
			return nil
		}
		rc := homePayItems(tx, req.Roleid, &req.Vdata, &res.Vdata, 0, req.Price)
		if rc == homeRetNoItem {
			rc = homeRetNotEnough
		}
		if rc != uproto.ErrSuccess {
			res.Retcode = rc
			return errHomeAbort
		}
		house := uproto.HouseInfo{Id: req.HouseId, Statu: homeStatuAuction, OwnerId: req.Roleid,
			LastMaintainTime: now, LastSuccessTime: now, HomeType: req.HomeType}
		if err := putHouse(tx, req.WorldId, &house); err != nil {
			return err
		}
		inst := uproto.HomeInstance{WorldId: req.WorldId, HouseId: req.HouseId, HomeType: req.HomeType, HomeConfigTid: req.Tid}
		addDefaultFurniture(in, &inst)
		if err := putHomeInstance(tx, req.Roleid, &inst); err != nil {
			return err
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	if res.Retcode != uproto.ErrSuccess {
		res.Vdata = emptyDeltaVdata(&req.Vdata)
	}
	log.Printf("db[home] DBIndoorBuy role=%d world=%d house=%d type=%d price=%d ret=%d", req.Roleid, req.WorldId, req.HouseId, req.HomeType, req.Price, res.Retcode)
	return encodeMsg(&res), nil
}

// onDBHomeInfoChange is DBHomeInfoChange::DoRequest (house state changes
// made by the ctrl heartbeat / GS HomeInfoChange).
func (h *Handler) onDBHomeInfoChange(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeInfoChangeReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeInfoChangeRes{Retcode: uproto.ErrDBUnknown}
	calc := h.homeCalc()
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		old, _ := getHouse(tx, req.WorldId, req.HouseId)
		info := req.Info
		info.Id = req.HouseId
		switch {
		case info.Statu == homeStatuAuction:
		case old.Statu == homeStatuAuction && info.Statu == homeStatuFree:
		case old.Statu == homeStatuAuction && info.Statu == homeStatuOwn:
			inst, _ := getHomeInstance(tx, info.OwnerId)
			inst.WorldId = req.WorldId
			inst.HouseId = info.Id
			inst.InstanceStatu = 0
			if info.MaintainStatu != 0 {
				inst.InstanceStatu = 1
			}
			if err := putHomeInstance(tx, info.OwnerId, &inst); err != nil {
				return err
			}
			if rb, ok := homeRoleBase(tx, info.OwnerId); ok {
				info.OwnerName = bytes.Clone(rb.Name)
				info.Gender = rb.Gender
			}
			info.Prof = homeRoleProf(tx, info.OwnerId)
			var lv int32
			info.LivableValue = calc.calcLivableValue(&inst, &lv)
			info.ComfortLevel = lv
			info.Access = homeAccessAll
			info.HomeType = inst.HomeType
			info.NextMaintainMoney = calc.nextMaintainMoney(&info, now)
		case old.Statu == homeStatuOwn && info.Statu == homeStatuFree:
			if inst, ok := getHomeInstance(tx, old.OwnerId); ok && inst.WorldId == req.WorldId && inst.HouseId == info.Id {
				inst.WorldId, inst.HouseId, inst.InstanceStatu = -1, -1, 1
				if err := putHomeInstance(tx, old.OwnerId, &inst); err != nil {
					return err
				}
			}
		default:
			log.Printf("db[home] DBHomeInfoChange world=%d house=%d new_status=%d old_status=%d refused", req.WorldId, req.HouseId, info.Statu, old.Statu)
			res.Retcode = uproto.ErrGeneral
			res.Info = old
			return nil
		}
		if err := putHouse(tx, req.WorldId, &info); err != nil {
			return err
		}
		res.Retcode = uproto.ErrSuccess
		res.Info = info
		return nil
	})
	return encodeMsg(&res), nil
}

// onDBHomeAuctionRevoke is DBHomeAuctionRevoke::DoRequest: the auction of a
// house is cancelled (price / cash returned to ctrl for the refund mail).
func (h *Handler) onDBHomeAuctionRevoke(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeAuctionRevokeReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeAuctionRevokeRes{Retcode: uproto.ErrDBUnknown}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		house, ok := getHouse(tx, req.WorldId, req.HouseId)
		if !ok {
			house = uproto.HouseInfo{Id: req.HouseId}
		}
		res.Price, res.Cash = house.Price, house.Cash
		house.Statu = homeStatuFree
		house.Cash = 0
		house.OwnerId = 0
		house.OwnerName = nil
		house.AuctionOverTime = 0
		if err := putHouse(tx, req.WorldId, &house); err != nil {
			return err
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

// onDBHomeMaintainMoneyChange is DBHomeMaintainMoneyChange::DoRequest: the
// owner pays home coins into the maintenance fund; a frozen house is paid
// off at once when the fund covers the next payment.
func (h *Handler) onDBHomeMaintainMoneyChange(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeMaintainMoneyChangeReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeMaintainMoneyChangeRes{Retcode: uproto.ErrDBUnknown, Vdata: emptyDeltaVdata(&req.Vdata)}
	calc := h.homeCalc()
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		rc := homePayItems(tx, req.Roleid, &req.Vdata, &res.Vdata, 0, req.Money)
		if rc == homeRetNoItem {
			rc = homeRetNotEnough
		}
		if rc != uproto.ErrSuccess {
			res.Retcode = rc
			return errHomeAbort
		}
		house, _ := getHouse(tx, req.WorldId, req.HouseId)
		house.MaintainMoney += req.Money
		if house.MaintainStatu != 0 && house.NextMaintainMoney <= house.MaintainMoney {
			house.MaintainMoney -= house.NextMaintainMoney
			house.MaintainStatu = 0
			house.LastMaintainTime = now
			house.LastSuccessTime = now
			if inst, ok := getHomeInstance(tx, req.Roleid); ok {
				inst.InstanceStatu = 0
				if err := putHomeInstance(tx, req.Roleid, &inst); err != nil {
					return err
				}
			}
			house.NextMaintainMoney = calc.nextMaintainMoney(&house, now)
		}
		if err := putHouse(tx, req.WorldId, &house); err != nil {
			return err
		}
		res.Retcode = uproto.ErrSuccess
		res.LastMaintainTime = house.LastMaintainTime
		res.LastSuccessTime = house.LastSuccessTime
		res.MaintainStatu = house.MaintainStatu
		res.MaintainMoney = house.MaintainMoney
		res.NextMaintainMoney = house.NextMaintainMoney
		return nil
	})
	if res.Retcode != uproto.ErrSuccess {
		res.Vdata = emptyDeltaVdata(&req.Vdata)
	}
	return encodeMsg(&res), nil
}

// onDBHomeMaintainMoneyDeduct is DBHomeMaintainMoneyDeduct::DoRequest: the
// weekly payment from the fund; not enough -> 494 and the house is frozen.
func (h *Handler) onDBHomeMaintainMoneyDeduct(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeMaintainMoneyDeductReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeMaintainMoneyDeductRes{Retcode: uproto.ErrDBUnknown}
	calc := h.homeCalc()
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		house, ok := getHouse(tx, req.WorldId, req.HouseId)
		if !ok {
			res.Retcode = homeRetNotFound
			return nil
		}
		house.LastMaintainTime += homeWeek
		if house.MaintainMoney >= house.NextMaintainMoney {
			house.MaintainMoney -= house.NextMaintainMoney
			house.MaintainStatu = 0
			house.LastSuccessTime = house.LastMaintainTime
			res.Retcode = uproto.ErrSuccess
		} else {
			res.Retcode = homeRetNotEnough
			house.MaintainStatu = 1
			if inst, ok := getHomeInstance(tx, house.OwnerId); ok {
				inst.InstanceStatu = 1
				if err := putHomeInstance(tx, house.OwnerId, &inst); err != nil {
					return err
				}
			}
		}
		house.NextMaintainMoney = calc.nextMaintainMoney(&house, now)
		res.LastMaintainTime = house.LastMaintainTime
		res.LastSuccessTime = house.LastSuccessTime
		res.MaintainStatu = house.MaintainStatu
		res.MaintainMoney = house.MaintainMoney
		res.NextMaintainMoney = house.NextMaintainMoney
		return putHouse(tx, req.WorldId, &house)
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBHomeAnnouncementUpdate(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeAnnouncementUpdateReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeAnnouncementUpdateRes{Retcode: uproto.ErrDBUnknown}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		house, ok := getHouse(tx, req.WorldId, req.HouseId)
		if !ok {
			res.Retcode = homeRetNotFound
			return nil
		}
		house.Announcement = bytes.Clone(req.Announcement)
		if err := putHouse(tx, req.WorldId, &house); err != nil {
			return err
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBHomeAccessUpdate(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeAccessUpdateReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeAccessUpdateRes{Retcode: uproto.ErrDBUnknown}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		house, ok := getHouse(tx, req.WorldId, req.HouseId)
		if !ok {
			res.Retcode = homeRetNotFound
			return nil
		}
		house.Access = req.Access
		if err := putHouse(tx, req.WorldId, &house); err != nil {
			return err
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

// onDBHomeVisitorMessageSet keeps the 10 newest guest-book messages.
func (h *Handler) onDBHomeVisitorMessageSet(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeVisitorMessageSetReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeVisitorMessageSetRes{Retcode: uproto.ErrDBUnknown}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		house, ok := getHouse(tx, req.WorldId, req.HouseId)
		if !ok {
			res.Retcode = homeRetNotFound
			return nil
		}
		house.Messages = append(house.Messages, req.Message)
		sortVisitorMessages(house.Messages)
		if len(house.Messages) > homeVisitorMsgLimit {
			house.Messages = house.Messages[:homeVisitorMsgLimit]
		}
		if err := putHouse(tx, req.WorldId, &house); err != nil {
			return err
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

// sortVisitorMessages puts the newest message first.
func sortVisitorMessages(m []uproto.NetVisitorMessage) {
	sort.SliceStable(m, func(i, j int) bool { return m[i].Time > m[j].Time })
}

// onDBHomeNewWorldOpen opens a home world: its closed houses become free.
func (h *Handler) onDBHomeNewWorldOpen(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeNewWorldOpenReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeNewWorldOpenRes{Retcode: uproto.ErrDBUnknown}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		for id := int32(0); id < homeHousesPerWorld; id++ {
			house, ok := getHouse(tx, req.WorldId, id)
			if !ok {
				house = uproto.HouseInfo{Id: id, Statu: homeStatuClosed}
			}
			if house.Statu != homeStatuClosed {
				continue
			}
			house.Statu = homeStatuFree
			if err := putHouse(tx, req.WorldId, &house); err != nil {
				return err
			}
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	log.Printf("db[home] DBHomeNewWorldOpen world=%d ret=%d", req.WorldId, res.Retcode)
	return encodeMsg(&res), nil
}

// onDBHomeGiftInfoReset is the daily gift bag reset of an owned house:
// counters 0..4 cleared, key 5 = start of the day of refresh_time.
func (h *Handler) onDBHomeGiftInfoReset(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeGiftInfoResetReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeGiftInfoResetRes{Retcode: uproto.ErrDBUnknown}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		house, ok := getHouse(tx, req.WorldId, req.HouseId)
		if !ok {
			res.Retcode = homeRetNotFound
			return nil
		}
		if req.RefreshTime-giftValue(house.GiftbagInfoMap, 5) < 86400 {
			res.Retcode = homeRetNoHouse
			res.GiftbagInfoMap = house.GiftbagInfoMap
			return nil
		}
		for k := int32(0); k <= 4; k++ {
			setGiftValue(&house.GiftbagInfoMap, k, 0)
		}
		setGiftValue(&house.GiftbagInfoMap, 5, homeDailyBegin(req.RefreshTime))
		if err := putHouse(tx, req.WorldId, &house); err != nil {
			return err
		}
		res.Retcode = uproto.ErrSuccess
		res.GiftbagInfoMap = house.GiftbagInfoMap
		return nil
	})
	return encodeMsg(&res), nil
}

// homeDailyBegin is CheckTimeHelper::GetDailyBegin (local midnight).
func homeDailyBegin(t int32) int32 {
	return int32(dailyBeginLocal(int64(t)))
}

// onDBOwnerLeagueIDGet maps the owners of landmark houses (0..19) to their
// league id (HomeManager::SetDBConnState -> UpdateLeagueInfo).
func (h *Handler) onDBOwnerLeagueIDGetHome(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	res := uproto.DBOwnerLeagueIDGetRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		for w := homeWorldFirst; w <= homeWorldLast; w++ {
			for id := int32(0); id <= homeSpecialMax; id++ {
				house, ok := getHouse(tx, w, id)
				if !ok || house.Statu != homeStatuOwn {
					continue
				}
				if rb, ok := homeRoleBase(tx, house.OwnerId); ok {
					res.OwnerLidMap = append(res.OwnerLidMap, uproto.Pair_int64_int64{Key: house.OwnerId, Val: rb.LeagueId})
				}
			}
		}
		return nil
	})
	sort.Slice(res.OwnerLidMap, func(i, j int) bool { return res.OwnerLidMap[i].Key < res.OwnerLidMap[j].Key })
	return encodeMsg(&res), nil
}

// onCtrlRevokeHouse: the original gamedb handler does nothing (empty result).
func (h *Handler) onCtrlRevokeHouse(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	return encodeMsg(&uproto.CtrlRevokeHouseRes{}), nil
}

// onDBHouseInfoGetHome is the original DBHouseInfoGet::DoRequest: all houses
// of the home worlds 55..60 (0..519 each; a missing house is created closed,
// statu 3). An owned house whose owner's home instance points elsewhere is
// freed; the livable value and comfort level are recomputed.
func (h *Handler) onDBHouseInfoGetHome(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	res := uproto.DBHouseInfoGetRes{Retcode: uproto.ErrSuccess}
	calc := h.homeCalc()
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		res.HouseInfoVector = res.HouseInfoVector[:0]
		for w := homeWorldFirst; w <= homeWorldLast; w++ {
			for id := int32(0); id < homeHousesPerWorld; id++ {
				house, ok := getHouse(tx, w, id)
				dirty := false
				if !ok {
					house = uproto.HouseInfo{Id: id, Statu: homeStatuClosed}
					dirty = true
				}
				if house.Statu == homeStatuOwn {
					inst, iok := getHomeInstance(tx, house.OwnerId)
					if !iok || inst.WorldId != w || inst.HouseId != id {
						log.Printf("db[home] DBHouseInfoGet world=%d house=%d owner=%d: home instance at %d/%d, house freed", w, id, house.OwnerId, inst.WorldId, inst.HouseId)
						house = uproto.HouseInfo{Id: id, HomeType: house.HomeType}
						dirty = true
					} else if len(calc.indoor) > 0 {
						var lv int32
						liv := calc.calcLivableValue(&inst, &lv)
						if liv != house.LivableValue || lv != house.ComfortLevel {
							house.LivableValue, house.ComfortLevel = liv, lv
							dirty = true
						}
					}
				}
				if dirty {
					if err := putHouse(tx, w, &house); err != nil {
						return err
					}
				}
				res.HouseInfoVector = append(res.HouseInfoVector, house)
			}
		}
		return nil
	})
	if err != nil {
		res.Retcode = uproto.ErrDBUnknown
		res.HouseInfoVector = nil
		return encodeMsg(&res), nil
	}
	n := homeWorldLast - homeWorldFirst + 1
	mw := gnet.NewWriter(4 + int(n)*8)
	mw.I32(n)
	for w := homeWorldFirst; w <= homeWorldLast; w++ {
		mw.I32(w)
		mw.I32(homeHousesPerWorld)
	}
	res.WorldIdAndSize = mw.Bytes()
	return encodeMsg(&res), nil
}

// dailyBeginLocal returns the local midnight of t (server time zone).
func dailyBeginLocal(t int64) int64 {
	tm := time.Unix(t, 0).In(time.Local)
	return time.Date(tm.Year(), tm.Month(), tm.Day(), 0, 0, 0, 0, time.Local).Unix()
}
