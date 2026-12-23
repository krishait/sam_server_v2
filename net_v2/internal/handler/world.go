package handler

import (
	"encoding/binary"
	"math"
	"sync/atomic"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

var nextRedPacketID [16]atomic.Uint32 // by the type, the upper 4 bits of an id

func (h *Handler) registerWorld() {
	h.rpcHandlers[uproto.TypeDBPutTopTable] = h.onDBPutTopTable
	h.rpcHandlers[uproto.TypeGetInfoForPVPLadder] = h.onGetInfoForPVPLadder
	h.rpcHandlers[uproto.TypeDBPutPvpLadderEvent] = h.onDBPutPvpLadderEvent
	h.rpcHandlers[uproto.TypeDBPutTowerData] = h.onDBPutTowerData
	h.rpcHandlers[uproto.TypeDBClearCampInfo] = h.onDBClearCampInfo
	h.rpcHandlers[uproto.TypeDBImmUpdateCamp] = h.onDBImmUpdateCamp
	h.rpcHandlers[uproto.TypeDBImmUpdateCentralCamp] = h.onDBImmUpdateCentralCamp
	h.rpcHandlers[uproto.TypeDBGetAllCentralCampInfo] = h.onDBGetAllCentralCampInfo
	h.rpcHandlers[uproto.TypeDBClearCentralCampInfo] = h.onDBClearCentralCampInfo
	h.rpcHandlers[uproto.TypeDBSendRedPacket] = h.onDBSendRedPacket
	h.rpcHandlers[uproto.TypeDBReceiveRedPacket] = h.onDBReceiveRedPacket
	h.rpcHandlers[uproto.TypeDBDeleteRedPacket] = h.onDBDeleteRedPacket
	h.protoHandlers[uproto.TypeDBRedPacketExpire] = h.onDBRedPacketExpire
	h.protoHandlers[uproto.TypeBindSpreadCode] = h.onBindSpreadCodeExt   // spread_ext.go (original layout + BindSpreadCode_Re)
	h.protoHandlers[uproto.TypeDBSpreadChg] = h.onDBSpreadChgExt         // spread_ext.go
	h.protoHandlers[uproto.TypeDBSpreadTimeout] = h.onDBSpreadTimeoutExt // spread_ext.go
	h.protoHandlers[uproto.TypeRefreshReturnTime] = h.onRefreshReturnTime
	h.protoHandlers[uproto.TypePlayerBindAwardNotify] = h.onPlayerBindAwardNotify
	h.protoHandlers[uproto.TypePlayerBindClear] = h.onPlayerBindClear
	h.protoHandlers[uproto.TypePlayerBoundClear] = h.onPlayerBoundClear
	h.protoHandlers[uproto.TypeIntegral2Partner] = h.onIntegral2Partner
	h.protoHandlers[uproto.TypeDebugGetBindInfo] = h.onDebugGetBindInfo
}

func (h *Handler) onDBPutTopTable(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutTopTableReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBPutTopTableRes{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		return tx.Put("intimetop", uproto.KeyI32(req.Table.Id), encodeMsg(&req.Table))
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onGetInfoForPVPLadder(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.GetInfoForPVPLadderReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	// Original gamedb GetInfoForPVPLadder::DoRequest: retcode is always 0. A
	// missing base/detail/bag record (pvp ladder robots, which have no role)
	// leaves that part empty, and Roleid comes from the base record (0 when
	// missing). The gs fails the ladder fight on any non-zero retcode.
	res := uproto.GetInfoForPVPLadderRes{Retcode: uproto.ErrSuccess}
	key := uproto.KeyI64(req.Roleid)
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		var rb uproto.RoleBase
		var rd uproto.RoleDetail
		var bag uproto.RoleBag
		if bRaw, ok, _ := tx.Get("base", key); ok {
			if decodeMsg(bRaw, &rb) != nil {
				res.Retcode = uproto.ErrDBDecode
				return nil
			}
		}
		if dRaw, ok, _ := tx.Get("detail", key); ok {
			if decodeMsg(dRaw, &rd) != nil {
				res.Retcode = uproto.ErrDBDecode
				return nil
			}
		}
		if bgRaw, ok, _ := tx.Get("bag", key); ok {
			_ = decodeMsg(bgRaw, &bag)
		}
		res.Value = uproto.InfoForPVPLadder{
			Roleid:           rb.Id,
			Gender:           rb.Gender,
			Level:            rd.Level,
			Prof:             rd.Prof,
			RoleName:         rb.Name,
			BuffData:         rd.BuffData,
			Skills:           rd.SkillData,
			MountData:        rd.MountData,
			WingData:         rd.WingData,
			Equipment:        bag.Equipment,
			BranchSketchData: rd.BranchSketchData,
			SkinId:           rd.SkinId,
			Branch:           rd.Branch,
			ServantData:      rd.ServantData,
			MountEquip:       rd.MountEquip,
			HorcruxData:      rd.HorcruxData,
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func updatePvpRecord(tx *store.Tx, rid int64, isAttacker, isWin bool, targetID int64, targetName []byte, newRank, oldRank int32, fightVal uint32, combo int32, level, prof uint8, now uint32) uproto.PlayerPvpLadderRecord {
	var rec uproto.PlayerPvpLadderRecord
	rec.HighRank = 10001
	key := uproto.KeyI64(rid)
	dRaw, ok, _ := tx.Get("detail", key)
	if !ok {
		return rec
	}
	var rd uproto.RoleDetail
	if decodeMsg(dRaw, &rd) != nil {
		return rec
	}
	if len(rd.Pvpladderrecord) > 0 {
		_ = decodeMsg(rd.Pvpladderrecord, &rec)
	}
	if rec.HighRank == 0 || (newRank > 0 && newRank < rec.HighRank) {
		rec.HighRank = newRank
	}
	if isAttacker {
		rec.Combo = combo
	}
	ev := uproto.PlayerPvpLadderEvent{
		TargetId:   targetID,
		TargetName: targetName,
		Newrank:    newRank,
		Timestamp:  now,
		Level:      level,
		FightValue: fightVal,
		Oldrank:    oldRank,
		Prof:       prof,
	}
	if isAttacker {
		ev.Isattacker = 1
	}
	if isWin {
		ev.Iswin = 1
	}
	rec.Events = append(rec.Events, ev)
	if len(rec.Events) > 20 {
		rec.Events = rec.Events[len(rec.Events)-20:]
	}
	rd.Pvpladderrecord = encodeMsg(&rec)
	_ = tx.Put("detail", key, encodeMsg(&rd))
	return rec
}

func (h *Handler) onDBPutPvpLadderEvent(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutPvpLadderEventReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBPutPvpLadderEventRes{Retcode: uproto.ErrSuccess}
	now := uint32(h.Now())

	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		var atkName, defName []byte
		var atkLvl, atkProf uint8
		if bRaw, ok, _ := tx.Get("base", uproto.KeyI64(req.Attacker)); ok {
			var rb uproto.RoleBase
			if decodeMsg(bRaw, &rb) == nil {
				atkName = rb.Name
			}
		}
		if dRaw, ok, _ := tx.Get("detail", uproto.KeyI64(req.Attacker)); ok {
			var rd uproto.RoleDetail
			if decodeMsg(dRaw, &rd) == nil {
				atkLvl = rd.Level
				atkProf = rd.Prof
			}
		}
		if bRaw, ok, _ := tx.Get("base", uproto.KeyI64(req.Defender)); ok {
			var rb uproto.RoleBase
			if decodeMsg(bRaw, &rb) == nil {
				defName = rb.Name
			}
		}
		win := req.ChallengeResult != 0
		res.AttackerRec = updatePvpRecord(tx, req.Attacker, true, win, req.Defender, defName, req.AttackerNewrank, req.AttackerOldrank, req.DefenderFightValue, req.Combo, req.PortraitLevel, req.PortraitProf, now)
		if req.Defender > 0 {
			res.DefenderRec = updatePvpRecord(tx, req.Defender, false, !win, req.Attacker, atkName, req.DefenderNewrank, req.DefenderOldrank, req.AttackerFightValue, 0, atkLvl, atkProf, now)
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBPutTowerData(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutTowerDataReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBPutTowerDataRes{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		// Original gamedb key: difficulty<<16 + layer (one record per difficulty and layer).
		return tx.Put("tower", uproto.KeyI32(int32(req.Data.Diffcult)<<16+req.Data.Layer), encodeMsg(&req.Data))
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBClearCampInfo(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBClearCampInfoReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBClearCampInfoRes{Retcode: uint32(uproto.ErrSuccess)}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		var keys [][]byte
		_ = tx.Walk("camp", func(k, _ []byte) error {
			keys = append(keys, append([]byte(nil), k...))
			return nil
		})
		for _, k := range keys {
			_ = tx.Delete("camp", k)
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBImmUpdateCamp(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBImmUpdateCampReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBImmUpdateCampRes{
		Retcode:  uint32(uproto.ErrSuccess),
		CampInfo: req.CampInfo,
	}
	k := []byte{req.CampInfo.CampId}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		return tx.Put("camp", k, encodeMsg(&req.CampInfo))
	}); err != nil {
		res.Retcode = uint32(uproto.ErrDBUnknown)
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBImmUpdateCentralCamp(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBImmUpdateCentralCampReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBImmUpdateCentralCampRes{Retcode: uint32(uproto.ErrSuccess)}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		return tx.Put("centralcamp", []byte{req.Info.CampId}, encodeMsg(&req.Info))
	}); err != nil {
		res.Retcode = uint32(uproto.ErrDBUnknown)
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetAllCentralCampInfo(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetAllCentralCampInfoReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetAllCentralCampInfoRes{Retcode: uint32(uproto.ErrSuccess)}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("centralcamp", func(_, v []byte) error {
			var ci uproto.CentralCampInfo
			if decodeMsg(v, &ci) == nil {
				res.CampInfos = append(res.CampInfos, ci)
			}
			return nil
		})
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBClearCentralCampInfo(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBClearCentralCampInfoReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBClearCentralCampInfoRes{Retcode: uint32(uproto.ErrSuccess)}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		var keys [][]byte
		_ = tx.Walk("centralcamp", func(k, _ []byte) error {
			keys = append(keys, append([]byte(nil), k...))
			return nil
		})
		for _, k := range keys {
			_ = tx.Delete("centralcamp", k)
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBSendRedPacket(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSendRedPacketReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBSendRedPacketRes{
		Retcode: uproto.ErrDBUnknown,
		Vdata:   emptyDeltaVdata(&req.Vdata),
	}
	now := h.Now()

	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		// The amount is paid with crystals; with UseProp each prop stands for
		// PropValue of them. The line sends no cost.
		cash, value := req.PacketContent.TotalAmount, req.PacketContent.PropValue
		if req.PacketContent.UseProp && value > 0 {
			n := min(cash/value, normalItemCount(&req.Vdata.Bag, req.PacketContent.PropId))
			deltas, ok := deductNormalItemsByID(&req.Vdata.Bag, req.PacketContent.PropId, n)
			if !ok {
				res.Retcode = uproto.ErrGeneral
				return nil
			}
			res.Vdata.Bag.NormalBackpack = deltas
			cash -= n * value
		}
		if rc := deductGoldOrBindCash(tx, req.Sender.Roleid, &req.Vdata, &res.Vdata, cash, false); rc != uproto.ErrSuccess {
			if rc == uproto.ErrGeneral {
				rc = uproto.ErrRedPacketNoCash
			}
			res.Retcode = rc
			res.Vdata = emptyDeltaVdata(&req.Vdata)
			return nil
		}

		pid := req.PacketContent.Id
		if pid == 0 {
			kind := req.PacketContent.Type >> 28
			var maxID uint32
			_ = tx.Walk("redpacket", func(k, _ []byte) error {
				if len(k) == 4 {
					id := binary.BigEndian.Uint32(k)
					if id>>28 == kind && id&0xfffffff > maxID {
						maxID = id & 0xfffffff
					}
				}
				return nil
			})
			cand := nextRedPacketID[kind].Add(1)
			if cand <= maxID {
				cand = maxID + 1
				nextRedPacketID[kind].Store(cand)
			}
			pid = kind<<28 | cand
		}
		sendTime := req.PacketContent.SendTime
		if sendTime == 0 {
			sendTime = now
		}
		rp := uproto.RedPacketInfo{
			Id:           pid,
			Type:         req.PacketContent.Type,
			SendTime:     sendTime,
			Sender:       req.Sender,
			TotalAmount:  req.PacketContent.TotalAmount,
			RemainAmount: req.PacketContent.TotalAmount,
			TotalNum:     req.PacketContent.TotalNum,
			RemainNum:    req.PacketContent.TotalNum,
			RemainCash:   cash,
		}
		if err := tx.Put("redpacket", uproto.KeyI32(int32(pid)), encodeMsg(&rp)); err != nil {
			return err
		}
		if hasVitalBagData(&req.Vdata.Bag) || cash > 0 {
			_ = applyVitalRoleData(tx, req.Sender.Roleid, &req.Vdata)
		}
		res.Vdata.Bag.BindCash = req.Vdata.Bag.BindCash
		res.Vdata.Bag.Money = req.Vdata.Bag.Money
		res.Vdata.Bag.DbSaveCounter = req.Vdata.Bag.DbSaveCounter
		res.Retcode = uproto.ErrSuccess
		res.Redpacket = rp
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBReceiveRedPacket(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBReceiveRedPacketReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBReceiveRedPacketRes{
		Retcode:  uproto.ErrRedPacketNotFound,
		Receiver: req.Receiver,
		Vdata:    emptyDeltaVdata(&req.Vdata),
	}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		pKey := uproto.KeyI32(int32(req.PacketId))
		raw, ok, _ := tx.Get("redpacket", pKey)
		if !ok {
			return nil
		}
		var rp uproto.RedPacketInfo
		if decodeMsg(raw, &rp) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		if rp.Expire != 0 {
			res.Retcode = uproto.ErrRedPacketNotFound
			res.Redpacket = rp
			return nil
		}
		for _, rid := range rp.ReceiverSet {
			if rid == req.Receiver.Roleid {
				res.Retcode = uproto.ErrRedPacketAlreadyReceived
				res.Redpacket = rp
				return nil
			}
		}
		if rp.RemainNum <= 0 || rp.RemainAmount <= 0 {
			res.Retcode = uproto.ErrRedPacketEmpty
			res.Redpacket = rp
			return nil
		}
		amt := req.Receiver.Amount
		if amt <= 0 {
			amt = rp.RemainAmount / rp.RemainNum
			if amt <= 0 {
				amt = 1
			}
		}
		if rp.RemainNum == 1 {
			amt = rp.RemainAmount
		} else {
			maxAllowed := rp.RemainAmount - (rp.RemainNum - 1)
			if maxAllowed < 1 {
				maxAllowed = rp.RemainAmount
			}
			if amt > maxAllowed {
				amt = maxAllowed
			}
		}
		recv := req.Receiver
		recv.Amount = amt
		rp.RemainAmount -= amt
		rp.RemainNum--
		rp.RemainCash = min(rp.RemainCash, rp.RemainAmount) // goes back to the sender in the end
		rp.ReceiverList = append(rp.ReceiverList, recv)
		rp.ReceiverSet = append(rp.ReceiverSet, recv.Roleid)
		if amt > rp.LuckiestReceiver.Amount {
			rp.LuckiestReceiver = recv
		}
		if err := tx.Put("redpacket", pKey, encodeMsg(&rp)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		// Credit receiver blue diamonds (BindCash).
		req.Vdata.Bag.BindCash = addBindCashClamped(req.Vdata.Bag.BindCash, int64(amt))
		res.Vdata.Bag.BindCash = req.Vdata.Bag.BindCash
		res.Vdata.Bag.Money = req.Vdata.Bag.Money
		res.Vdata.Bag.DbSaveCounter = req.Vdata.Bag.DbSaveCounter
		if hasVitalBagData(&req.Vdata.Bag) {
			_ = applyVitalRoleData(tx, req.Receiver.Roleid, &req.Vdata)
		}
		res.Retcode = uproto.ErrSuccess
		res.Redpacket = rp
		res.Receiver = recv
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBRedPacketExpire(_ gnetsrv.Session, payload []byte) error {
	var msg uproto.DBRedPacketExpire
	if err := decodeMsg(payload, &msg); err != nil {
		return err
	}
	return h.Store.WriteTx(func(tx *store.Tx) error {
		pKey := uproto.KeyI32(int32(msg.Id))
		raw, ok, _ := tx.Get("redpacket", pKey)
		if !ok {
			return nil
		}
		var rp uproto.RedPacketInfo
		if decodeMsg(raw, &rp) != nil {
			return nil
		}
		rp.Expire = 1
		return tx.Put("redpacket", pKey, encodeMsg(&rp))
	})
}

func hasVitalBagData(bag *uproto.RoleBag) bool {
	return bag.NormalCapacity > 0 || len(bag.NormalBackpack) > 0 || bag.Money > 0 || bag.BindCash > 0
}

func normalItemCount(bag *uproto.RoleBag, id int32) int32 {
	var n int64
	for i := range bag.NormalBackpack {
		if it := &bag.NormalBackpack[i]; it.Id == id && it.TotalCount > 0 {
			n += int64(it.TotalCount)
		}
	}
	return int32(min(n, math.MaxInt32))
}

func deductNormalItemsByID(bag *uproto.RoleBag, propID, count int32) ([]uproto.RoleItem, bool) {
	if count <= 0 {
		return nil, true
	}
	var total int64
	for i := range bag.NormalBackpack {
		if bag.NormalBackpack[i].Id == propID && bag.NormalBackpack[i].TotalCount > 0 {
			total += int64(bag.NormalBackpack[i].TotalCount)
		}
	}
	if total < int64(count) {
		return nil, false
	}
	rem := count
	var deltas []uproto.RoleItem
	kept := make([]uproto.RoleItem, 0, len(bag.NormalBackpack))
	for i := range bag.NormalBackpack {
		it := bag.NormalBackpack[i]
		if it.Id != propID || it.TotalCount <= 0 || rem <= 0 {
			kept = append(kept, it)
			continue
		}
		take := rem
		if it.TotalCount < take {
			take = it.TotalCount
		}
		it.TotalCount -= take
		if it.MallCount > it.TotalCount {
			it.MallCount = it.TotalCount
		}
		rem -= take
		deltas = append(deltas, cloneRoleItem(it))
		if it.TotalCount > 0 {
			kept = append(kept, it)
		}
	}
	bag.NormalBackpack = kept
	return deltas, rem == 0
}

func (h *Handler) onDBDeleteRedPacket(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBDeleteRedPacketReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBDeleteRedPacketRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		for _, id := range req.Del {
			_ = tx.Delete("redpacket", uproto.KeyI32(int32(id)))
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onBindSpreadCode(_ gnetsrv.Session, payload []byte) error {
	var p uproto.BindSpreadCode
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	return h.Store.WriteTx(func(tx *store.Tx) error {
		lKey := uproto.KeyI64(p.LeaderRoleid)
		var sp uproto.Spread
		if raw, ok, _ := tx.Get("spread", lKey); ok {
			_ = decodeMsg(raw, &sp)
		}
		sp.Leader.Roleid = p.LeaderRoleid
		if sp.FollowersCapacity == 0 {
			sp.FollowersCapacity = 10
		}
		found := false
		for i := range sp.Followers {
			if sp.Followers[i].Roleid == p.Roleid {
				found = true
				break
			}
		}
		if !found {
			fm := uproto.SpreadMember{Roleid: p.Roleid}
			if bRaw, ok, _ := tx.Get("base", uproto.KeyI64(p.Roleid)); ok {
				var rb uproto.RoleBase
				if decodeMsg(bRaw, &rb) == nil {
					fm.Name = rb.Name
					fm.Gender = rb.Gender
				}
			}
			sp.Followers = append(sp.Followers, fm)
		}
		return tx.Put("spread", lKey, encodeMsg(&sp))
	})
}

func (h *Handler) onDBSpreadChg(_ gnetsrv.Session, payload []byte) error {
	var p uproto.DBSpreadChg
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	if p.LeaderId == 0 {
		return nil
	}
	return h.Store.WriteTx(func(tx *store.Tx) error {
		lKey := uproto.KeyI64(p.LeaderId)
		var sp uproto.Spread
		if raw, ok, _ := tx.Get("spread", lKey); ok {
			_ = decodeMsg(raw, &sp)
		}
		for i := range sp.Followers {
			if sp.Followers[i].Roleid == p.Roleid {
				sp.Followers[i].Level = uint8(p.Level)
				sp.Followers[i].VipLevel = int32(p.VipLevel)
				sp.Followers[i].Prof = p.Prof
				sp.Followers[i].Gender = p.Gender
				return tx.Put("spread", lKey, encodeMsg(&sp))
			}
		}
		return nil
	})
}

func (h *Handler) onDBSpreadTimeout(_ gnetsrv.Session, payload []byte) error {
	var p uproto.DBSpreadTimeout
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	return h.Store.WriteTx(func(tx *store.Tx) error {
		lKey := uproto.KeyI64(p.SpreadId)
		raw, ok, _ := tx.Get("spread", lKey)
		if !ok {
			return nil
		}
		var sp uproto.Spread
		if decodeMsg(raw, &sp) != nil {
			return nil
		}
		kept := sp.Followers[:0]
		for i := range sp.Followers {
			if sp.Followers[i].Roleid != p.FollowerRoleid {
				kept = append(kept, sp.Followers[i])
			}
		}
		sp.Followers = kept
		return tx.Put("spread", lKey, encodeMsg(&sp))
	})
}

func (h *Handler) onRefreshReturnTime(_ gnetsrv.Session, payload []byte) error {
	var p uproto.RefreshReturnTime
	return decodeMsg(payload, &p)
}

// onPlayerBindAwardNotify, onPlayerBindClear, onPlayerBoundClear,
// onIntegral2Partner, onDebugGetBindInfo: hestia_bind.go
