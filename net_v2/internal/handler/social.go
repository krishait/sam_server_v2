package handler

import (
	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func (h *Handler) registerSocial() {
	h.rpcHandlers[uproto.TypeDBPutFriendList] = h.onDBPutFriendList
	h.rpcHandlers[uproto.TypeDBAddFriendModTwoway] = h.onDBAddFriendModTwoway
	h.rpcHandlers[uproto.TypeDBDelFriendModTwoway] = h.onDBDelFriendModTwoway
	h.rpcHandlers[uproto.TypeDBAddToBlackModTwoway] = h.onDBAddToBlackModTwoway
	h.rpcHandlers[uproto.TypeDBPutMessageBoard] = h.onDBPutMessageBoard
	h.rpcHandlers[uproto.TypeDBPutOfflineMessage] = h.onDBPutOfflineMessage
	h.rpcHandlers[uproto.TypeDBSendFlowers] = h.onDBSendFlowers
	h.rpcHandlers[uproto.TypeDBGetExtraInfoDetail] = h.onDBGetExtraInfoDetail
	h.rpcHandlers[uproto.TypeDBGetPlayerDeviceToken] = h.onDBGetPlayerDeviceToken
	h.rpcHandlers[uproto.TypeDBGetMisc] = h.onDBGetMisc
	h.rpcHandlers[uproto.TypeDBPutMisc] = h.onDBPutMisc
}

func (h *Handler) onDBPutFriendList(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutFriendListReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBPutFriendListRes{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		return tx.Put("friends", uproto.KeyI64(req.Roleid), encodeMsg(&req.Value))
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func loadFriendInfoForRole(tx *store.Tx, rid int64, bltwoway int8) (uproto.FriendInfo, bool) {
	key := uproto.KeyI64(rid)
	bRaw, ok, _ := tx.Get("base", key)
	if !ok {
		return uproto.FriendInfo{}, false
	}
	var rb uproto.RoleBase
	if decodeMsg(bRaw, &rb) != nil {
		return uproto.FriendInfo{}, false
	}
	var rd uproto.RoleDetail
	if dRaw, ok, _ := tx.Get("detail", key); ok {
		_ = decodeMsg(dRaw, &rd)
	}
	return uproto.FriendInfo{
		Roleid:    rid,
		Bltwoway:  bltwoway,
		Level:     rd.Level,
		Prof:      rd.Prof,
		Name:      rb.Name,
		Gender:    rb.Gender,
		WorldTid:  rd.WorldTid,
		Accountid: rb.Accountid,
	}, true
}

func upsertFriend(fl *uproto.FriendList, fi uproto.FriendInfo) {
	for i := range fl.Friends {
		if fl.Friends[i].Roleid == fi.Roleid {
			fl.Friends[i] = fi
			return
		}
	}
	fl.Friends = append(fl.Friends, fi)
}

func removeFriend(fl *uproto.FriendList, targetID int64) {
	out := fl.Friends[:0]
	for i := range fl.Friends {
		if fl.Friends[i].Roleid != targetID {
			out = append(out, fl.Friends[i])
		}
	}
	fl.Friends = out
}

func removeBlack(fl *uproto.FriendList, targetID int64) {
	out := fl.Blacklist[:0]
	for i := range fl.Blacklist {
		if fl.Blacklist[i].Roleid != targetID {
			out = append(out, fl.Blacklist[i])
		}
	}
	fl.Blacklist = out
}

func removeTempFriend(fl *uproto.FriendList, targetID int64) {
	out := fl.Tempfriends[:0]
	for i := range fl.Tempfriends {
		if fl.Tempfriends[i].Roleid != targetID {
			out = append(out, fl.Tempfriends[i])
		}
	}
	fl.Tempfriends = out
}

func (h *Handler) onDBAddFriendModTwoway(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAddFriendModTwowayReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAddFriendModTwowayRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		dstInfo, ok := loadFriendInfoForRole(tx, req.DstRoleid, req.Bltwoway)
		if !ok {
			return nil
		}
		if len(req.Name) > 0 && len(dstInfo.Name) == 0 {
			dstInfo.Name = req.Name
		}

		srcKey := uproto.KeyI64(req.SrcRoleid)
		var srcFL uproto.FriendList
		if fRaw, ok, _ := tx.Get("friends", srcKey); ok {
			_ = decodeMsg(fRaw, &srcFL)
		}
		upsertFriend(&srcFL, dstInfo)
		removeBlack(&srcFL, req.DstRoleid)
		removeTempFriend(&srcFL, req.DstRoleid)
		if err := tx.Put("friends", srcKey, encodeMsg(&srcFL)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}

		if req.Bltwoway != 0 {
			if srcInfo, ok := loadFriendInfoForRole(tx, req.SrcRoleid, req.Bltwoway); ok {
				dstKey := uproto.KeyI64(req.DstRoleid)
				var dstFL uproto.FriendList
				if fRaw, ok, _ := tx.Get("friends", dstKey); ok {
					_ = decodeMsg(fRaw, &dstFL)
				}
				upsertFriend(&dstFL, srcInfo)
				_ = tx.Put("friends", dstKey, encodeMsg(&dstFL))
			}
		}

		res.Retcode = uproto.ErrSuccess
		res.Friendinfo = dstInfo
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBDelFriendModTwoway(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBDelFriendModTwowayReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBDelFriendModTwowayRes{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		srcKey := uproto.KeyI64(req.SrcRoleid)
		if fRaw, ok, _ := tx.Get("friends", srcKey); ok {
			var srcFL uproto.FriendList
			if decodeMsg(fRaw, &srcFL) == nil {
				removeFriend(&srcFL, req.DstRoleid)
		removeTempFriend(&srcFL, req.DstRoleid)
				if err := tx.Put("friends", srcKey, encodeMsg(&srcFL)); err != nil {
					return err
				}
			}
		}
		if req.Bltwoway != 0 {
			dstKey := uproto.KeyI64(req.DstRoleid)
			if fRaw, ok, _ := tx.Get("friends", dstKey); ok {
				var dstFL uproto.FriendList
				if decodeMsg(fRaw, &dstFL) == nil {
					for i := range dstFL.Friends {
						if dstFL.Friends[i].Roleid == req.SrcRoleid {
							dstFL.Friends[i].Bltwoway = 0
						}
					}
					_ = tx.Put("friends", dstKey, encodeMsg(&dstFL))
				}
			}
		}
		return nil
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBAddToBlackModTwoway(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAddToBlackModTwowayReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAddToBlackModTwowayRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		dstInfo, ok := loadFriendInfoForRole(tx, req.DstRoleid, 0)
		if !ok {
			return nil
		}
		srcKey := uproto.KeyI64(req.SrcRoleid)
		var srcFL uproto.FriendList
		if fRaw, ok, _ := tx.Get("friends", srcKey); ok {
			_ = decodeMsg(fRaw, &srcFL)
		}
		removeFriend(&srcFL, req.DstRoleid)
		removeTempFriend(&srcFL, req.DstRoleid)
		found := false
		bi := uproto.BlackInfo{
			Roleid: req.DstRoleid,
			Level:  dstInfo.Level,
			Prof:   dstInfo.Prof,
			Name:   dstInfo.Name,
			Gender: dstInfo.Gender,
		}
		for i := range srcFL.Blacklist {
			if srcFL.Blacklist[i].Roleid == req.DstRoleid {
				srcFL.Blacklist[i] = bi
				found = true
				break
			}
		}
		if !found {
			srcFL.Blacklist = append(srcFL.Blacklist, bi)
		}
		if err := tx.Put("friends", srcKey, encodeMsg(&srcFL)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		if req.Bltwoway != 0 {
			dstKey := uproto.KeyI64(req.DstRoleid)
			if fRaw, ok, _ := tx.Get("friends", dstKey); ok {
				var dstFL uproto.FriendList
				if decodeMsg(fRaw, &dstFL) == nil {
					removeFriend(&dstFL, req.SrcRoleid)
					_ = tx.Put("friends", dstKey, encodeMsg(&dstFL))
				}
			}
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBPutMessageBoard(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutMessageBoardReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBPutMessageBoardRes{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		return tx.Put("messageboard", uproto.KeyI64(req.Roleid), encodeMsg(&req.MessageBoard))
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBPutOfflineMessage(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutOfflineMessageReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBPutOfflineMessageRes{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.Roleid)
		var mb uproto.MessageBoard
		if raw, ok, _ := tx.Get("messageboard", key); ok {
			_ = decodeMsg(raw, &mb)
		}
		placed := false
		for i := range mb.Messagequeues {
			if mb.Messagequeues[i].Roleid == req.OppositeRoleid {
				mb.Messagequeues[i].Messages = append(mb.Messagequeues[i].Messages, req.Message)
				if n := len(mb.Messagequeues[i].Messages); n > 50 {
					mb.Messagequeues[i].Messages = mb.Messagequeues[i].Messages[n-50:]
				}
				placed = true
				break
			}
		}
		if !placed {
			mb.Messagequeues = append(mb.Messagequeues, uproto.MessageQueue{
				Roleid:   req.OppositeRoleid,
				Messages: []uproto.MessageInfo{req.Message},
			})
		}
		return tx.Put("messageboard", key, encodeMsg(&mb))
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

const moneyCapacity = 2_000_000_000 // MONEY_CAPACITY_BASE

// onDBSendFlowers is DBSendFlowers::DoRequest: the sender pays with items and
// crystals (never bound ones) and gets the money of the gift, the target gets
// the flowers. Flowers paid with crystals count for the second ranking.
func (h *Handler) onDBSendFlowers(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSendFlowersReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBSendFlowersRes{Retcode: uproto.ErrDBNotFound, Vdata: emptyDeltaVdata(&req.Vdata)}
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		tKey := uproto.KeyI64(req.Target)
		bRaw, ok, _ := tx.Get("base", tKey)
		dRaw, ok2, _ := tx.Get("detail", tKey)
		if !ok || !ok2 {
			return nil
		}
		var rb uproto.RoleBase
		var rd uproto.RoleDetail
		if decodeMsg(bRaw, &rb) != nil || decodeMsg(dRaw, &rd) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		if res.Retcode = payFlowers(tx, &req, &res.Vdata); res.Retcode != uproto.ErrSuccess {
			return nil
		}
		rd.Flowers += uint32(req.SendFlowers)
		if req.TopUpdateTime > rd.WeeklyStamp {
			rd.WeeklyFlowers = uint32(req.SendFlowers)
			rd.WeeklyStamp = req.TopUpdateTime
			rd.CashFlowers = 0
		} else {
			rd.WeeklyFlowers += uint32(req.SendFlowers)
		}
		if n := req.SendFlowers - req.CostItems; n >= 0 && n < 1000 {
			rd.CashFlowers += n
		}
		if err := tx.Put("detail", tKey, encodeMsg(&rd)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		res.Flowers = rd.Flowers
		res.TopUpdateFlowers = rd.WeeklyFlowers
		res.TopUpdateCashFlowers = uint32(rd.CashFlowers)
		res.TargetName = rb.Name
		res.Prof = rd.Prof
		res.Gender = rb.Gender
		return nil
	})
	if err != nil {
		res = uproto.DBSendFlowersRes{Retcode: uproto.ErrDBUnknown, Vdata: emptyDeltaVdata(&req.Vdata)}
	}
	return encodeMsg(&res), nil
}

// payFlowers takes the price out of req.Vdata, saves it and writes the changes
// to delta. A refusal leaves nothing changed in tx.
func payFlowers(tx *store.Tx, req *uproto.DBSendFlowersReq, delta *uproto.VitalRoleData) int32 {
	bag := &req.Vdata.Bag
	if req.CostItems < 0 || req.CostCash < 0 || req.RecvMoney < 0 || req.SendFlowers <= 0 ||
		!homeBagTimestampOK(tx, req.Roleid, &req.Vdata) || bag.Money+int64(req.RecvMoney) > moneyCapacity {
		return uproto.ErrDBVerifyFailed
	}
	if homeConsumeItem(bag, &delta.Bag, req.ItemId, req.ItemLocation, req.CostItems) != 0 {
		return uproto.ErrDBVerifyFailed
	}
	if deductGoldOrBindCash(tx, req.Roleid, &req.Vdata, delta, req.CostCash, false) != uproto.ErrSuccess {
		return uproto.ErrDBVerifyFailed
	}
	bag.Money += int64(req.RecvMoney)
	return savePaidBag(tx, req.Roleid, &req.Vdata, delta)
}

// savePaidBag saves the bag of vd after a payment and completes delta.
func savePaidBag(tx *store.Tx, roleID int64, vd, delta *uproto.VitalRoleData) int32 {
	delta.Bag.Money, delta.Bag.BindCash, delta.Bag.DbSaveCounter = vd.Bag.Money, vd.Bag.BindCash, vd.Bag.DbSaveCounter
	if err := applyVitalRoleData(tx, roleID, vd); err != nil {
		return uproto.ErrDBUnknown
	}
	creditMailCashAndFillVdata(tx, vd.Accountid, 0, delta)
	return uproto.ErrSuccess
}

func (h *Handler) onDBGetExtraInfoDetail(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetExtraInfoDetailReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetExtraInfoDetailRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.Roleid)
		bRaw, ok, _ := tx.Get("base", key)
		if !ok {
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		var rd uproto.RoleDetail
		if dRaw, ok, _ := tx.Get("detail", key); ok {
			_ = decodeMsg(dRaw, &rd)
		}
		res.Retcode = uproto.ErrSuccess
		res.Extrainfo = uproto.ExtraInfo{
			Roleid:   req.Roleid,
			Level:    rd.Level,
			Prof:     rd.Prof,
			Name:     rb.Name,
			Gender:   rb.Gender,
			WorldTid: rd.WorldTid,
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetPlayerDeviceToken(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetPlayerDeviceTokenReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	var res uproto.DBGetPlayerDeviceTokenRes
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		for _, rid := range req.RoleList {
			bRaw, ok, _ := tx.Get("base", uproto.KeyI64(rid))
			if !ok {
				res.FailedList = append(res.FailedList, rid)
				continue
			}
			var rb uproto.RoleBase
			if decodeMsg(bRaw, &rb) != nil {
				res.FailedList = append(res.FailedList, rid)
				continue
			}
			tokens := rb.DeviceToken
			if len(tokens) == 0 && req.DeviceLastplayer != 0 && len(rb.Accountid) > 0 {
				if aRaw, ok, _ := tx.Get("account", uproto.KeyOctets(rb.Accountid)); ok {
					var acc uproto.Account
					if decodeMsg(aRaw, &acc) == nil && len(acc.DeviceToken) > 0 {
						tokens = [][]byte{acc.DeviceToken}
					}
				}
			}
			res.RoleList = append(res.RoleList, uproto.PlayerDeviceTokenEntry{
				Roleid:      rid,
				DeviceToken: tokens,
			})
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetMisc(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.Integer
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetMiscRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("commondata", uproto.KeyPairI32(-1, req.Value))
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return nil
		}
		if !ok {
			return nil
		}
		res.Retcode = uproto.ErrSuccess
		res.Data = v
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBPutMisc(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutMiscReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.Integer{Value: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		for i := range req.Data {
			k := uproto.KeyPairI32(-1, req.Data[i].Key)
			if err := tx.Put("commondata", k, req.Data[i].Value); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		res.Value = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}
