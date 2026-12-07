package handler

import (
	"log"
	"sort"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// home_decor.go: furniture, maids and indoor change of the home (second part
// of the home port, 2026-12-07), after gamedb DBHomeFurnitureBuy /
// DBHomeFurniturePut / DBHomeFurnitureUpgrade / DBHomeMaidGet /
// DBHomeMaidActive / DBIndoorUpdate::DoRequest.
//
// Payment: home coins (item 2523) and materials from the bag (shortage ->
// 490), the rest of the price in cash from the account (shortage -> 55 for
// furniture, 494 for maids / indoor change).

const (
	homeRetNoMaterial  int32 = 490 // 0x1ea
	homeRetNoFurniture int32 = 51  // 0x33
)

func (h *Handler) registerHomeDecor() {
	h.rpcHandlers[uproto.TypeDBHomeFurnitureBuy] = h.onDBHomeFurnitureBuy
	h.rpcHandlers[uproto.TypeDBHomeFurniturePut] = h.onDBHomeFurniturePut
	h.rpcHandlers[uproto.TypeDBHomeFurnitureUpgrade] = h.onDBHomeFurnitureUpgrade
	h.rpcHandlers[uproto.TypeDBHomeMaidGet] = h.onDBHomeMaidGet
	h.rpcHandlers[uproto.TypeDBHomeMaidActive] = h.onDBHomeMaidActive
	h.rpcHandlers[uproto.TypeDBIndoorUpdate] = h.onDBIndoorUpdate
	h.registerHomeGift() // home_gift.go
}

func nextFurnitureIndex(hi *uproto.HomeInstance) int32 {
	n := int32(0)
	for _, p := range hi.FurnitureInfoMap {
		if p.Key >= n {
			n = p.Key + 1
		}
	}
	return n
}

func setFurniture(hi *uproto.HomeInstance, f uproto.FurnitureInfo) {
	for i := range hi.FurnitureInfoMap {
		if hi.FurnitureInfoMap[i].Key == f.Index {
			hi.FurnitureInfoMap[i].Val = f
			return
		}
	}
	hi.FurnitureInfoMap = append(hi.FurnitureInfoMap, uproto.Pair_int32_FurnitureInfo{Key: f.Index, Val: f})
	sort.Slice(hi.FurnitureInfoMap, func(i, j int) bool { return hi.FurnitureInfoMap[i].Key < hi.FurnitureInfoMap[j].Key })
}

func findFurniture(hi *uproto.HomeInstance, index int32) (*uproto.FurnitureInfo, bool) {
	for i := range hi.FurnitureInfoMap {
		if hi.FurnitureInfoMap[i].Key == index {
			return &hi.FurnitureInfoMap[i].Val, true
		}
	}
	return nil, false
}

func delFurniture(hi *uproto.HomeInstance, index int32) {
	for i := range hi.FurnitureInfoMap {
		if hi.FurnitureInfoMap[i].Key == index {
			hi.FurnitureInfoMap = append(hi.FurnitureInfoMap[:i], hi.FurnitureInfoMap[i+1:]...)
			return
		}
	}
}

// homePay takes home coins, materials and the rest of the price in cash.
// coin: home coins that must be there in full (shortage -> noCoinRet);
// price: paid with home coins first, the rest with cash (shortage -> noCashRet).
func homePay(tx *store.Tx, roleID int64, vd, delta *uproto.VitalRoleData, coin, price, cash int32,
	mats []uproto.FurnitureMixture, noCoinRet, noCashRet int32) int32 {
	if !homeBagTimestampOK(tx, roleID, vd) {
		return homeRetTimestamp
	}
	if coin > 0 && homeConsumeItem(&vd.Bag, &delta.Bag, homeCoinItem, 0, coin) != 0 {
		return noCoinRet
	}
	for _, m := range mats {
		if m.Number > 0 && homeConsumeItem(&vd.Bag, &delta.Bag, m.Tid, m.ItemLocation, m.Number) != 0 {
			return homeRetNoMaterial
		}
	}
	left := int32(0)
	if price > 0 {
		left = homeConsumeItem(&vd.Bag, &delta.Bag, homeCoinItem, 0, price)
	}
	if need := cash + left; need > 0 {
		if rc := deductGoldOrBindCash(tx, roleID, vd, delta, need, false); rc != uproto.ErrSuccess {
			return noCashRet
		}
	}
	delta.Bag.DbSaveCounter = vd.Bag.DbSaveCounter
	delta.Bag.Money = vd.Bag.Money
	delta.Bag.BindCash = vd.Bag.BindCash
	if err := applyVitalRoleData(tx, roleID, vd); err != nil {
		return uproto.ErrDBUnknown
	}
	if delta.CashTotal == 0 && delta.CashUsed == 0 {
		creditMailCashAndFillVdata(tx, vd.Accountid, 0, delta)
	}
	return uproto.ErrSuccess
}

// homeSaveLivable recomputes livable / comfort into the house and saves both.
func (h *Handler) homeSaveLivable(tx *store.Tx, roleID int64, inst *uproto.HomeInstance, world, house int32) (float32, int32, error) {
	var level int32
	livable := h.homeCalc().calcLivableValue(inst, &level)
	if hi, ok := getHouse(tx, world, house); ok && hi.OwnerId == roleID {
		hi.LivableValue, hi.ComfortLevel = livable, level
		if err := putHouse(tx, world, &hi); err != nil {
			return 0, 0, err
		}
	}
	return livable, level, putHomeInstance(tx, roleID, inst)
}

func (h *Handler) onDBHomeFurnitureBuy(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeFurnitureBuyReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeFurnitureBuyRes{Retcode: int64(uproto.ErrDBUnknown), Vdata: emptyDeltaVdata(&req.Vdata)}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		inst, ok := getHomeInstance(tx, req.Roleid)
		if !ok {
			res.Retcode = int64(homeRetNoHouse)
			return nil
		}
		if rc := homePay(tx, req.Roleid, &req.Vdata, &res.Vdata, req.HomeCoin, req.Price, req.Cash, req.Mixtures,
			homeRetNoMaterial, homeRetTimestamp); rc != uproto.ErrSuccess {
			res.Retcode = int64(rc)
			return errHomeAbort
		}
		next := nextFurnitureIndex(&inst)
		out := make([]uproto.FurnitureInfo, 0, len(req.FurnitureInfoVector))
		for _, f := range req.FurnitureInfoVector {
			f.Index = next
			next++
			setFurniture(&inst, f)
			out = append(out, f)
		}
		for _, idx := range req.SpecialFurnitureIndex { // replaced special furniture goes back to the store
			if f, ok := findFurniture(&inst, idx); ok {
				f.Statu = 0
			}
		}
		lv, cl, err := h.homeSaveLivable(tx, req.Roleid, &inst, req.WorldId, req.HouseId)
		if err != nil {
			return err
		}
		res.Retcode, res.FurnitureInfoVector, res.LivableValue, res.ComfortLevel = 0, out, lv, cl
		return nil
	})
	if res.Retcode != 0 {
		res.Vdata = emptyDeltaVdata(&req.Vdata)
	}
	log.Printf("db[home] DBHomeFurnitureBuy role=%d n=%d price=%d cash=%d coin=%d ret=%d", req.Roleid, len(req.FurnitureInfoVector), req.Price, req.Cash, req.HomeCoin, res.Retcode)
	return encodeMsg(&res), nil
}

func (h *Handler) onDBHomeFurniturePut(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeFurniturePutReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeFurniturePutRes{Retcode: uproto.ErrDBUnknown}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		inst, ok := getHomeInstance(tx, req.Roleid)
		if !ok {
			res.Retcode = homeRetNoHouse
			return nil
		}
		for _, f := range req.FurnitureInfoVector {
			cur, ok := findFurniture(&inst, f.Index)
			if !ok {
				res.Retcode = homeRetNoFurniture
				return nil
			}
			*cur = f
		}
		lv, cl, err := h.homeSaveLivable(tx, req.Roleid, &inst, req.WorldId, req.HouseId)
		if err != nil {
			return err
		}
		res.Retcode, res.LivableValue, res.ComfortLevel = 0, lv, cl
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBHomeFurnitureUpgrade(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeFurnitureUpgradeReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeFurnitureUpgradeRes{Retcode: int64(uproto.ErrDBUnknown), DeleteId: req.DeleteId, Vdata: emptyDeltaVdata(&req.Vdata)}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		inst, ok := getHomeInstance(tx, req.Roleid)
		if !ok {
			res.Retcode = int64(homeRetNoHouse)
			return nil
		}
		mats := []uproto.FurnitureMixture{
			{Tid: int32(req.FirstMaterialId), ItemLocation: req.FirstLocation, Number: req.FirstMaterialCount},
			{Tid: int32(req.SecondMaterialId), ItemLocation: req.SecondLocation, Number: req.SecondMaterialCount},
		}
		if rc := homePay(tx, req.Roleid, &req.Vdata, &res.Vdata, 0, 0, 0, mats, homeRetNoMaterial, homeRetTimestamp); rc != uproto.ErrSuccess {
			res.Retcode = int64(rc)
			return errHomeAbort
		}
		delFurniture(&inst, req.DeleteId)
		f := req.FurnitureInfo
		f.Index = nextFurnitureIndex(&inst)
		setFurniture(&inst, f)
		lv, cl, err := h.homeSaveLivable(tx, req.Roleid, &inst, req.WorldId, req.HouseId)
		if err != nil {
			return err
		}
		res.Retcode, res.FurnitureInfo, res.LivableValue, res.ComfortLevel = 0, f, lv, cl
		return nil
	})
	if res.Retcode != 0 {
		res.Vdata = emptyDeltaVdata(&req.Vdata)
	}
	log.Printf("db[home] DBHomeFurnitureUpgrade role=%d delete=%d tid=%d ret=%d", req.Roleid, req.DeleteId, req.FurnitureInfo.Tid, res.Retcode)
	return encodeMsg(&res), nil
}

func (h *Handler) onDBHomeMaidGet(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeMaidGetReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeMaidGetRes{Retcode: int64(uproto.ErrDBUnknown), Vdata: emptyDeltaVdata(&req.Vdata)}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		inst, ok := getHomeInstance(tx, req.Roleid)
		if !ok {
			res.Retcode = int64(homeRetNoHouse)
			return nil
		}
		if rc := homePay(tx, req.Roleid, &req.Vdata, &res.Vdata, req.HomeCoin, req.Price, req.Cash, nil,
			homeRetTimestamp, homeRetNotEnough); rc != uproto.ErrSuccess {
			res.Retcode = int64(rc)
			return errHomeAbort
		}
		next := int32(0)
		for _, p := range inst.MaidInfoMap {
			if p.Key >= next {
				next = p.Key + 1
			}
		}
		for _, m := range req.MaidInfoVector {
			m.Index = next
			next++
			inst.MaidInfoMap = append(inst.MaidInfoMap, uproto.Pair_int32_MaidInfo{Key: m.Index, Val: m})
			res.MaidInfoVector = append(res.MaidInfoVector, m)
		}
		if err := putHomeInstance(tx, req.Roleid, &inst); err != nil {
			return err
		}
		res.Retcode = 0
		return nil
	})
	if res.Retcode != 0 {
		res.Vdata = emptyDeltaVdata(&req.Vdata)
	}
	log.Printf("db[home] DBHomeMaidGet role=%d n=%d ret=%d", req.Roleid, len(req.MaidInfoVector), res.Retcode)
	return encodeMsg(&res), nil
}

// onDBHomeMaidActive: the maid with the tid becomes active (statu 1), the
// others inactive; unknown tid -> 51.
func (h *Handler) onDBHomeMaidActive(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeMaidActiveReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeMaidActiveRes{Retcode: homeRetNoFurniture, Index: -1}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		inst, ok := getHomeInstance(tx, req.Roleid)
		if !ok {
			return nil
		}
		for i := range inst.MaidInfoMap {
			m := &inst.MaidInfoMap[i].Val
			if m.Tid == req.Tid {
				res.Retcode, res.Index = 0, m.Index
				m.Statu = 1
			} else {
				m.Statu = 0
			}
		}
		if res.Retcode != 0 {
			return nil
		}
		return putHomeInstance(tx, req.Roleid, &inst)
	})
	return encodeMsg(&res), nil
}

// onDBIndoorUpdate changes the indoor type: price = new.price -
// old.price * old.agio_rate in home coins (shortage -> 494), default
// furniture of the old type is replaced by the new one.
func (h *Handler) onDBIndoorUpdate(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBIndoorUpdateReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBIndoorUpdateRes{Result: uproto.ErrDBUnknown, Vdata: emptyDeltaVdata(&req.Vdata)}
	calc := h.homeCalc()
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		inst, ok := getHomeInstance(tx, req.Roleid)
		if !ok {
			res.Result = homeRetNoHouse
			return nil
		}
		oldCfg, newCfg := calc.indoorConfig(inst.HomeType), calc.indoorConfig(req.HomeType)
		if oldCfg == nil || newCfg == nil {
			res.Result = homeRetNoConfig
			return nil
		}
		price := int32(float64(float32(newCfg.Price)-float32(oldCfg.Price)*oldCfg.AgioRate) + 0.5)
		if price < 0 {
			price = 0
		}
		if rc := homePay(tx, req.Roleid, &req.Vdata, &res.Vdata, price, 0, 0, nil, homeRetNotEnough, homeRetNotEnough); rc != uproto.ErrSuccess {
			res.Result = rc
			return errHomeAbort
		}
		// DelOldSpecialFurniture + AddNewSpecialFurniture
		old := map[int32]bool{}
		for _, t := range oldCfg.Tid {
			old[t] = true
		}
		kept := inst.FurnitureInfoMap[:0]
		for _, p := range inst.FurnitureInfoMap {
			if !old[p.Val.Tid] {
				kept = append(kept, p)
			}
		}
		inst.FurnitureInfoMap = kept
		addDefaultFurniture(newCfg, &inst)
		inst.HomeType, inst.HomeConfigTid = req.HomeType, req.Tid
		var level int32
		res.Livable = calc.calcLivableValue(&inst, &level)
		res.ComfortLevel = level
		if hi, ok := getHouse(tx, inst.WorldId, inst.HouseId); ok && hi.OwnerId == req.Roleid {
			hi.HomeType, hi.LivableValue, hi.ComfortLevel = req.HomeType, res.Livable, level
			hi.NextMaintainMoney = calc.nextMaintainMoney(&hi, now)
			res.NextMaintainMoney = hi.NextMaintainMoney
			if err := putHouse(tx, inst.WorldId, &hi); err != nil {
				return err
			}
		}
		if err := putHomeInstance(tx, req.Roleid, &inst); err != nil {
			return err
		}
		res.Result = 0
		return nil
	})
	if res.Result != 0 {
		res.Vdata = emptyDeltaVdata(&req.Vdata)
	}
	log.Printf("db[home] DBIndoorUpdate role=%d type=%d tid=%d ret=%d", req.Roleid, req.HomeType, req.Tid, res.Result)
	return encodeMsg(&res), nil
}
