package handler

import (
	"log"
	"sort"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// home_gift.go: gift bags and indoor mines of the home, landmark activation
// and the home debug command (third part of the home port, 2026-12-07), after
// gamedb DBHomeGiftUpdate / DBLandmarkActive / DBHomeDebug::DoRequest.
//
// House gift map (HouseInfo.GiftbagInfoMap): 0..2 low / middle / high gift
// bags stored for the owner, 3 mines grown in the indoor, 4 mines gathered by
// visitors, 5 last daily reset (DBHomeGiftInfoReset).

const (
	homeRetGiftLimit int32 = 498 // 0x1f2 store / mine limit reached

	homeGiftOpUpdate     int32 = 0 // owner gets gift bags (adds req 0..2)
	homeGiftOpObtainAll  int32 = 1 // owner takes all bags (res = old 0..2)
	homeGiftOpUpdateMine int32 = 2 // mines grow / shrink (req 3)
	homeGiftOpGather     int32 = 3 // visitor gathers mines (req 4)
)

func (h *Handler) registerHomeGift() {
	h.rpcHandlers[uproto.TypeDBHomeGiftUpdate] = h.onDBHomeGiftUpdate
	h.rpcHandlers[uproto.TypeDBLandmarkActive] = h.onDBLandmarkActive
	h.rpcHandlers[uproto.TypeDBHomeDebug] = h.onDBHomeDebug
}

// mineRefreshLimit is DBManager::GetIndoorMineRefreshLimit(livable): the
// refresh limit of the last livable level reached (map by key order; a
// negative livable point always matches).
func (c *homeCalc) mineRefreshLimit(livable float32) int32 {
	lv := append([]uproto.Pair_int32_LivableConfig(nil), c.livableLv...)
	sort.SliceStable(lv, func(i, j int) bool { return lv[i].Key < lv[j].Key })
	limit := int32(0)
	for _, p := range lv {
		if p.Val.LivablePoint < 0 || livable >= float32(p.Val.LivablePoint) {
			limit = p.Val.GiftbagRefreshLimit
			continue
		}
		break
	}
	return limit
}

func (h *Handler) onDBHomeGiftUpdate(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeGiftUpdateReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeGiftUpdateRes{Retcode: -2}
	calc := h.homeCalc()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		house, ok := getHouse(tx, req.WorldId, req.HouseId)
		if !ok {
			return nil
		}
		g := func(k int32) int32 { return giftValue(house.GiftbagInfoMap, k) }
		r := func(k int32) int32 { return giftValue(req.GiftbagInfoMap, k) }
		switch req.Operate {
		case homeGiftOpUpdate:
			sum := int32(0)
			for k := int32(0); k <= 2; k++ {
				sum += g(k) + r(k)
			}
			if sum > calc.storeMax {
				res.Retcode = homeRetGiftLimit
				break
			}
			for k := int32(0); k <= 2; k++ {
				setGiftValue(&house.GiftbagInfoMap, k, g(k)+r(k))
			}
			res.GiftbagInfoMap = append([]uproto.Pair_int32_int32(nil), req.GiftbagInfoMap...)
			res.Retcode = 0
		case homeGiftOpObtainAll:
			res.Retcode = 0
			for k := int32(0); k <= 2; k++ {
				setGiftValue(&res.GiftbagInfoMap, k, g(k))
			}
			for k := int32(0); k <= 2; k++ {
				setGiftValue(&house.GiftbagInfoMap, k, 0)
			}
		case homeGiftOpUpdateMine:
			limit := calc.mineRefreshLimit(house.LivableValue)
			n := g(3) + r(3)
			if n > limit {
				res.Retcode = homeRetGiftLimit
				break
			}
			if n < 0 {
				n = 0
			}
			setGiftValue(&res.GiftbagInfoMap, 3, n-g(3))
			setGiftValue(&house.GiftbagInfoMap, 3, n)
			res.Retcode = 0
		case homeGiftOpGather:
			if r(4)+g(4) > g(3) {
				res.Retcode = homeRetGiftLimit
				break
			}
			setGiftValue(&house.GiftbagInfoMap, 4, g(4)+r(4))
			setGiftValue(&res.GiftbagInfoMap, 4, r(4))
			res.Retcode = 0
		}
		if res.Retcode != 0 {
			return nil
		}
		return putHouse(tx, req.WorldId, &house)
	})
	log.Printf("db[home] DBHomeGiftUpdate owner=%d visitor=%d world=%d house=%d op=%d ret=%d", req.Owner, req.Visitor,
		req.WorldId, req.HouseId, req.Operate, res.Retcode)
	return encodeMsg(&res), nil
}

// onDBLandmarkActive gives a role whose house was taken back (home instance
// world/house -1, statu 1) a free normal house again: the house becomes
// statu 1 (pending) for the role and the home instance moves there. The
// original stores a fresh HouseInfo; the stored house is kept here and only
// the same fields change.
func (h *Handler) onDBLandmarkActive(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBLandmarkActiveReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBLandmarkActiveRes{Result: uproto.ErrDBUnknown}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		house, ok := getHouse(tx, req.WorldId, req.HouseId)
		if !ok || house.Statu != homeStatuFree {
			res.Result = homeRetAuctionOver
			return nil
		}
		inst, ok := getHomeInstance(tx, req.Roleid)
		if !ok {
			res.Result = homeRetNoConfig
			return nil
		}
		if !(inst.WorldId == -1 && inst.HouseId == -1 && inst.InstanceStatu == 1) {
			old, ok := getHouse(tx, inst.WorldId, inst.HouseId)
			if !ok || old.Statu != homeStatuAuction || old.OwnerId != req.Roleid {
				res.Result = homeRetNoHouse
				return nil
			}
			log.Printf("db[home] DBLandmarkActive role=%d leaves pending house %d:%d", req.Roleid, inst.WorldId, inst.HouseId)
			old.Statu = homeStatuFree
			if err := putHouse(tx, inst.WorldId, &old); err != nil {
				return err
			}
		}
		inst.WorldId, inst.HouseId = req.WorldId, req.HouseId
		if err := putHomeInstance(tx, req.Roleid, &inst); err != nil {
			return err
		}
		house.Id, house.Statu, house.Price, house.Cash, house.OwnerId, house.AuctionOverTime =
			req.HouseId, homeStatuAuction, 0, 0, req.Roleid, 0
		if err := putHouse(tx, req.WorldId, &house); err != nil {
			return err
		}
		res.Result, res.Info = 0, house
		return nil
	})
	log.Printf("db[home] DBLandmarkActive role=%d world=%d house=%d ret=%d", req.Roleid, req.WorldId, req.HouseId, res.Result)
	return encodeMsg(&res), nil
}

// onDBHomeDebug stores the house info that the GS debug command prepared.
func (h *Handler) onDBHomeDebug(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeDebugReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeDebugRes{Retcode: uproto.ErrDBUnknown}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		req.Info.Id = req.HouseId
		return putHouse(tx, req.WorldId, &req.Info)
	}); err == nil {
		res.Retcode = 0
	}
	log.Printf("db[home] DBHomeDebug world=%d house=%d cmd=%d ret=%d", req.WorldId, req.HouseId, req.CmdType, res.Retcode)
	return encodeMsg(&res), nil
}
