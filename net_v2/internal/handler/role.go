package handler

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func (h *Handler) registerRole() {
	h.rpcHandlers[uproto.TypeGetRoleInfo] = h.onGetRoleInfo
	h.rpcHandlers[uproto.TypeGetRole] = h.onGetRole
	h.rpcHandlers[uproto.TypePutRole] = h.onPutRole
	h.rpcHandlers[uproto.TypeGetRoleBase] = h.onGetRoleBase
	h.rpcHandlers[uproto.TypeUpdateRoleBase] = h.onUpdateRoleBase
	h.rpcHandlers[uproto.TypeGetRoleId] = h.onGetRoleId
	h.rpcHandlers[uproto.TypeGetPortrait] = h.onGetPortrait
	h.rpcHandlers[uproto.TypeGetMoneyItem] = h.onGetMoneyItem
	h.rpcHandlers[uproto.TypeDBCreateRole] = h.onDBCreateRole
	h.rpcHandlers[uproto.TypeDBMarkRoleToDel] = h.onDBMarkRoleToDel
	h.rpcHandlers[uproto.TypeDBUndoDeleteRole] = h.onDBUndoDeleteRole
	h.rpcHandlers[uproto.TypeDBDeleteRole] = h.onDBDeleteRole
	h.rpcHandlers[uproto.TypeDBRenameRole] = h.onDBRenameRole
	h.rpcHandlers[uproto.TypeDBCheckRandomRoleName] = h.onDBCheckRandomRoleName
}

func (h *Handler) onGetRoleInfo(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.RoleId
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.GetRoleInfoRes{Retcode: uproto.ErrDBNotFound}
	key := uproto.KeyI64(req.Id)

	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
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
		var bag uproto.RoleBag
		if bgRaw, ok, _ := tx.Get("bag", key); ok {
			_ = decodeMsg(bgRaw, &bag)
		}

		var weapon uproto.RoleItem
		weapon.Location = -1
		weapon.Pos = -1
		for _, eq := range bag.Equipment {
			if eq.Pos == 0 {
				weapon = eq
				break
			}
		}

		res.Value = uproto.NetRoleInfo{
			Id:                      rb.Id,
			Name:                    rb.Name,
			CreateTime:              rb.CreateTime,
			RenameTime:              rb.RenameTime,
			Gender:                  rb.Gender,
			Prof:                    rd.Prof,
			Branch:                  rd.Branch,
			Level:                   rd.Level,
			SkinId:                  rd.SkinId,
			EffectLevel:             rd.EffectLevel,
			Weapon:                  weapon,
			Status:                  int8(rb.Status),
			DeleteTime:              rb.DeleteTime,
			LastLoginTime:           rb.LastLoginTime,
			Forbid:                  rb.Forbid,
			SpouseId:                rb.SpouseId,
			LeagueId:                rb.LeagueId,
			LeagueJoinTime:          rb.LeagueJoinTime,
			LeagueCaste:             uint8(rb.LeagueCaste),
			LeagueContribution:      rd.LeagueContribution,
			LeagueContributionTotal: rd.LeagueContributionTotal,
			GameConfig:              rb.GameConfig,
			WorldTid:                rd.WorldTid,
			Posx:                    rd.Posx,
			Posy:                    rd.Posy,
			Posz:                    rd.Posz,
			SrcClusterId:            rb.SrcClusterId,
			DataTimestamp:           rb.DataTimestamp,
			SpreadStatus:            int8(rb.SpreadStatus),
			FightValue:              rd.FightValue,
			AuctionBarUnlocked:      rb.AuctionBarUnlocked,
			MarryId:                 rb.MarryId,
			InstanceLineId:          -1,
			LastUpdateTime:          rd.UpdateTime,
		}
		if fRaw, ok, _ := tx.Get("friends", key); ok {
			_ = decodeMsg(fRaw, &res.Friends)
		}
		if arRaw, ok, _ := tx.Get("auctionrelation", key); ok {
			_ = decodeMsg(arRaw, &res.AuctionRelation)
		}
		res.PvpladderRecord.HighRank = 10001
		if len(rd.Pvpladderrecord) > 0 {
			_ = decodeMsg(rd.Pvpladderrecord, &res.PvpladderRecord)
		}
		res.ArenaData = rd.ArenaData
		res.HomeType = -1
		res.Retcode = uproto.ErrSuccess
		return nil
	})

	return encodeMsg(&res), nil
}

func (h *Handler) onGetRole(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.GetRoleReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.GetRoleRes{Retcode: uproto.ErrDBNotFound}
	key := uproto.KeyI64(req.Key.Id)

	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}

		g := &res.Value
		g.DataMask = uint32(req.DataMask)
		g.Id = rb.Id
		g.CreateTime = rb.CreateTime
		g.RenameTime = rb.RenameTime
		g.Gender = rb.Gender
		g.RandomName = uint8(rb.RandomName)
		g.SpouseId = rb.SpouseId
		g.LeagueId = rb.LeagueId
		g.LeagueJoinTime = rb.LeagueJoinTime
		g.LeagueCaste = uint8(rb.LeagueCaste)
		g.RoleHelpPresentFlower = int64(rb.Reserved1)
		g.RoleHelpAttackMonster = int64(rb.Reserved2)
		g.RoleHelpKillMonster = int64(rb.Reserved3)
		g.SrcClusterId = rb.SrcClusterId
		g.Accountid = rb.Accountid
		g.Rolename = rb.Name
		g.MarryId = rb.MarryId
		g.MarryStatus = rb.MarryStatus

		if len(rb.Accountid) > 0 {
			if aRaw, ok, _ := tx.Get("account", uproto.KeyOctets(rb.Accountid)); ok {
				var acc uproto.Account
				if decodeMsg(aRaw, &acc) == nil {
					g.CashAdd = acc.CashAdd
					g.CashTotal = acc.CashAdd + acc.CashBuy + acc.CashSell + acc.CashMisc
					g.CashUsed = acc.CashUsed
					g.CashSerial = acc.CashSerial
					g.Accountname = acc.Accountname
					g.AccountReputation = acc.AccountReputation
				}
			}
		}

		if (req.DataMask & 0x08) != 0 {
			if dRaw, ok, _ := tx.Get("detail", key); ok {
				if err := decodeMsg(dRaw, &g.Detail); err != nil {
					res.Retcode = uproto.ErrDBDecode
					return nil
				}
			}
		}
		if (req.DataMask & 0x01) != 0 {
			if bgRaw, ok, _ := tx.Get("bag", key); ok {
				if err := decodeMsg(bgRaw, &g.Bag); err != nil {
					res.Retcode = uproto.ErrDBDecode
					return nil
				}
			}
		}
		if (req.DataMask & 0x02) != 0 {
			if tRaw, ok, _ := tx.Get("task", key); ok {
				if err := decodeMsg(tRaw, &g.Task); err != nil {
					res.Retcode = uproto.ErrDBDecode
					return nil
				}
			}
		}

		res.Retcode = uproto.ErrSuccess
		return nil
	})
	if res.Retcode == uproto.ErrSuccess && (req.DataMask&0x08) != 0 {
		topInfo := buildDBUpdateTopInfo(req.Key.Id, &res.Value.Detail)
		h.Send2Ctrl(uproto.TypeDBUpdateTopInfo, encodeMsg(&topInfo))
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onPutRole(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.PutRoleReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.RpcRetcode{Retcode: uproto.ErrSuccess}
	if req.Key.Id != req.Value.Id {
		res.Retcode = uproto.ErrDBVerifyFailed
		return encodeMsg(&res), nil
	}
	key := uproto.KeyI64(req.Key.Id)

	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		if !ok {
			res.Retcode = uproto.ErrDBNotFound
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		rb.Const0 = 1
		rb.LastLoginTime = h.Now()
		if req.Value.RandomName != 0 {
			rb.RandomName = int8(req.Value.RandomName)
		}
		if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
			return err
		}

		// Legacy PutRole::SaveData unconditionally saves detail; bag (0x01) and task (0x02) are gated by req.DataMask.
		det := req.Value.Detail
		det.Const0 = 1
		if det.Id == 0 {
			det.Id = req.Key.Id
		}
		if oldRaw, ok, _ := tx.Get("detail", key); ok {
			var oldDet uproto.RoleDetail
			if decodeMsg(oldRaw, &oldDet) == nil {
				if det.LeagueReputationModify == 0 {
					det.LeagueReputationModify = oldDet.LeagueReputationModify
				}
				if det.LeagueQuitType == 0 {
					det.LeagueQuitType = oldDet.LeagueQuitType
				}
				if len(det.RoleActivityRecord) == 0 && len(oldDet.RoleActivityRecord) > 0 {
					det.RoleActivityRecord = oldDet.RoleActivityRecord
				}
			}
		}
		if err := tx.Put("detail", key, encodeMsg(&det)); err != nil {
			return err
		}

		mask := uint32(req.DataMask) | req.Value.DataMask
		if (mask & 0x01) != 0 {
			if err := tx.Put("bag", key, encodeMsg(&req.Value.Bag)); err != nil {
				return err
			}
		}
		if (mask & 0x02) != 0 {
			if err := tx.Put("task", key, encodeMsg(&req.Value.Task)); err != nil {
				return err
			}
		}

		if len(rb.Accountid) > 0 {
			accKey := uproto.KeyOctets(rb.Accountid)
			if aRaw, ok, _ := tx.Get("account", accKey); ok {
				var acc uproto.Account
				if decodeMsg(aRaw, &acc) == nil {
					changed := false
					if req.Value.CashUsed != acc.CashUsed {
						acc.CashUsed = req.Value.CashUsed
						changed = true
					}
					if req.Value.CashSerial != acc.CashSerial {
						acc.CashSerial = req.Value.CashSerial
						changed = true
					}
					if len(req.Value.AccountReputation) > 0 {
						acc.AccountReputation = req.Value.AccountReputation
						changed = true
					}
					if changed {
						if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
							return err
						}
						_ = tx.UpsertAccountIndex(accountIndexFromProto(string(rb.Accountid), &acc))
					}
				}
			}
		}

		_ = tx.UpsertRoleIndex(store.RoleIndexRow{
			RoleID:        rb.Id,
			AccountID:     string(rb.Accountid),
			Name:          uproto.DecodeUTF16LE(rb.Name),
			Gender:        int8(rb.Gender),
			Status:        int8(rb.Status),
			Level:         int32(det.Level),
			Prof:          int32(det.Prof),
			LeagueID:      rb.LeagueId,
			CreateTime:    rb.CreateTime,
			LastLoginTime: rb.LastLoginTime,
			DeleteTime:    rb.DeleteTime,
		})
		return nil
	}); err != nil {
		if res.Retcode == uproto.ErrSuccess {
			res.Retcode = uproto.ErrDBUnknown
		}
	}
	if res.Retcode == uproto.ErrSuccess {
		topInfo := buildDBUpdateTopInfo(req.Key.Id, &req.Value.Detail)
		h.Send2Ctrl(uproto.TypeDBUpdateTopInfo, encodeMsg(&topInfo))
	}
	return encodeMsg(&res), nil
}

func buildDBUpdateTopInfo(roleID int64, det *uproto.RoleDetail) uproto.DBUpdateTopInfo {
	var pkHours uint32
	if det.PkValue > 0 {
		pkHours = (det.PkValue + 3599) / 3600
	}
	var campRepu uint32
	if det.CampRepu > 0 {
		campRepu = uint32(det.CampRepu)
	}
	var horcruxFV uint32
	if det.HorcruxFightValue > 0 {
		horcruxFV = uint32(det.HorcruxFightValue)
	}
	var unlockHorcrux uint32
	if det.UnlockHorcruxCnt > 0 {
		unlockHorcrux = uint32(det.UnlockHorcruxCnt)
	}
	var towerNum uint32
	var towerTime int32
	// TowerData: int8 version + 3x int32 + uint32 tower_num + optional int32 tower_time (little-endian).
	if len(det.TowerData) >= 17 {
		towerNum = binary.LittleEndian.Uint32(det.TowerData[13:17])
		if towerNum > 0 && len(det.TowerData) >= 21 {
			towerTime = int32(binary.LittleEndian.Uint32(det.TowerData[17:21]))
		}
	}
	var milFV, bigRank, smallRank uint32
	if len(det.MilitaryRankData) >= 12 {
		milFV = binary.LittleEndian.Uint32(det.MilitaryRankData[0:4])
		bigRank = binary.LittleEndian.Uint32(det.MilitaryRankData[4:8])
		smallRank = binary.LittleEndian.Uint32(det.MilitaryRankData[8:12])
	}
	return uproto.DBUpdateTopInfo{
		Roleid:             roleID,
		Level:              det.Level,
		Exp:                det.Exp,
		FightValue:         det.FightValue,
		EquipFightValue:    det.EquipFightValue,
		SkillFightValue:    det.SkillFightValue,
		MountFightValue:    det.MountFightValue,
		WingFightValue:     det.WingFightValue,
		ServantFightValue:  det.ServantFightValue,
		UnlockMountCnt:     det.UnlockMountCnt,
		UnlockWingCnt:      det.UnlockWingCnt,
		ServantSummonCnt:   det.ServantSummonCnt,
		Prof:               det.Prof,
		PkValue:            pkHours,
		Achievement:        det.AchievementPoint,
		SpreadRepu:         det.SpreadRepu,
		CampRepu:           campRepu,
		TowerNum:           towerNum,
		TowerTime:          towerTime,
		HorcruxFightValue:  horcruxFV,
		UnlockHorcruxCnt:   unlockHorcrux,
		MilitaryFightValue: milFV,
		BigMilitaryRank:    bigRank,
		SmallMilitaryRank:  smallRank,
	}
}

func (h *Handler) onGetRoleBase(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.RoleId
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.RoleBaseRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("base", uproto.KeyI64(req.Id))
		if err != nil || !ok {
			return nil
		}
		if decodeMsg(v, &res.Value) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onUpdateRoleBase(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.UpdateRoleBaseReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.RpcRetcode{Retcode: uproto.ErrSuccess}
	key := uproto.KeyI64(req.Roleid)
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("base", key)
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		if !ok {
			res.Retcode = uproto.ErrDBNotFound
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(v, &rb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		rb.GameConfig = req.Data
		return tx.Put("base", key, encodeMsg(&rb))
	}); err != nil && res.Retcode == uproto.ErrSuccess {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onGetRoleId(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.GetRoleIdReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.GetRoleIdRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("rolename", uproto.KeyOctets(req.Rolename))
		if err != nil || !ok {
			return nil
		}
		if len(v) == 8 {
			res.Roleid = int64(binary.BigEndian.Uint64(v))
			res.Retcode = uproto.ErrSuccess
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onGetPortrait(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.PortraitReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.PortraitRes{Retcode: uproto.ErrDBNotFound}
	key := uproto.KeyI64(req.Key.Id)
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
			return nil
		}
		dRaw, ok2, err2 := tx.Get("detail", key)
		if err2 != nil || !ok2 {
			return nil
		}
		var rb uproto.RoleBase
		var rd uproto.RoleDetail
		if decodeMsg(bRaw, &rb) != nil || decodeMsg(dRaw, &rd) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		var bag uproto.RoleBag
		if bgRaw, ok, _ := tx.Get("bag", key); ok {
			_ = decodeMsg(bgRaw, &bag)
		}
		var weapon uproto.RoleItem
		weapon.Location = -1
		weapon.Pos = -1
		for _, eq := range bag.Equipment {
			if eq.Pos == 0 {
				weapon = eq
				break
			}
		}
		res.Value = uproto.UPortraitInfo{
			Id:     rb.Id,
			Name:   rb.Name,
			Gender: rb.Gender,
			Prof:   rd.Prof,
			SkinId: rd.SkinId,
			Weapon: weapon,
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onGetMoneyItem(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.RoleId
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.GetMoneyItemRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		bgRaw, ok, err := tx.Get("bag", uproto.KeyI64(req.Id))
		if err != nil || !ok {
			return nil
		}
		var bag uproto.RoleBag
		if decodeMsg(bgRaw, &bag) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		res.Retcode = uproto.ErrSuccess
		res.Money = bag.Money
		res.BindCash = bag.BindCash
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBCreateRole(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBCreateRoleReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBCreateRoleRes{Retcode: uproto.ErrCreateRole}

	prof := req.Roleinfo.Prof
	gender := req.Roleinfo.Gender
	if prof < 1 || prof > 6 || gender > 1 {
		return encodeMsg(&res), nil
	}
	tmplID := uproto.DefaultRoleTable[int(prof-1)*2+int(gender)]
	if tmplID < 0 {
		return encodeMsg(&res), nil
	}

	err := h.Store.WriteTx(func(tx *store.Tx) error {
		accKey := uproto.KeyOctets(req.Accountid)
		aRaw, accExists, err := tx.Get("account", accKey)
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		var acc uproto.Account
		if accExists {
			if decodeMsg(aRaw, &acc) != nil {
				res.Retcode = uproto.ErrDBDecode
				return nil
			}
			if len(acc.Rolelist) >= 8 {
				res.Retcode = uproto.ErrRoleList
				return nil
			}
		} else {
			acc.CreateTime = h.Now()
		}

		// Load template records
		tKey := uproto.KeyI64(tmplID)
		tbRaw, okB, _ := tx.Get("base", tKey)
		tdRaw, okD, _ := tx.Get("detail", tKey)
		tbgRaw, okBg, _ := tx.Get("bag", tKey)
		ttRaw, okT, _ := tx.Get("task", tKey)
		if !okB || !okD || !okBg || !okT {
			res.Retcode = uproto.ErrCreateRole
			return fmt.Errorf("missing default template role %d", tmplID)
		}
		var rb uproto.RoleBase
		var rd uproto.RoleDetail
		var bag uproto.RoleBag
		var task uproto.RoleTask
		if decodeMsg(tbRaw, &rb) != nil || decodeMsg(tdRaw, &rd) != nil || decodeMsg(tbgRaw, &bag) != nil || decodeMsg(ttRaw, &task) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}

		// Alloc roleid via base[0] sentinel
		var sentinel uproto.RoleBase
		sentinel.Const0 = 1
		sKey := uproto.KeyI64(0)
		var newID int64
		if sRaw, ok, _ := tx.Get("base", sKey); ok && decodeMsg(sRaw, &sentinel) == nil {
			newID = sentinel.Id + 0x10000
		} else {
			newID = int64(h.Cfg.LocalID&0xFFFF) + 0x10000
		}
		sentinel.Id = newID
		if err := tx.Put("base", sKey, encodeMsg(&sentinel)); err != nil {
			return err
		}

		now := h.Now()
		rb.Const0 = 1
		rb.Id = newID
		rb.Accountid = req.Accountid
		rb.CreateTime = now
		rb.LastLoginTime = now
		rb.DeleteTime = 0
		rb.RenameTime = 0
		rb.Gender = gender
		rb.Status = uproto.BaseStatusDefault

		rd.Const0 = 1
		rd.Id = newID
		rd.UpdateTime = now
		rd.Prof = prof

		nKey := uproto.KeyI64(newID)
		if err := tx.Put("base", nKey, encodeMsg(&rb)); err != nil {
			return err
		}
		if err := tx.Put("detail", nKey, encodeMsg(&rd)); err != nil {
			return err
		}
		if err := tx.Put("bag", nKey, encodeMsg(&bag)); err != nil {
			return err
		}
		if err := tx.Put("task", nKey, encodeMsg(&task)); err != nil {
			return err
		}
		var fl uproto.FriendList
		if err := tx.Put("friends", nKey, encodeMsg(&fl)); err != nil {
			return err
		}
		if len(rb.Name) > 0 {
			if err := tx.Put("rolename", uproto.KeyOctets(rb.Name), uproto.KeyI64(newID)); err != nil {
				return err
			}
		}

		acc.Rolelist = append(acc.Rolelist, newID)
		acc.LoginTime = now
		if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
			return err
		}

		_ = tx.UpsertAccountIndex(accountIndexFromProto(string(req.Accountid), &acc))
		_ = tx.UpsertRoleIndex(store.RoleIndexRow{
			RoleID:        newID,
			AccountID:     string(req.Accountid),
			Name:          uproto.DecodeUTF16LE(rb.Name),
			Gender:        int8(rb.Gender),
			Status:        int8(rb.Status),
			Level:         int32(rd.Level),
			Prof:          int32(rd.Prof),
			CreateTime:    rb.CreateTime,
			LastLoginTime: rb.LastLoginTime,
		})

		res.Retcode = uproto.ErrSuccess
		res.Roleid = newID
		res.Roleinfo = uproto.NetRoleInfo{
			Id:            newID,
			Name:          rb.Name,
			CreateTime:    rb.CreateTime,
			Gender:        rb.Gender,
			Prof:          rd.Prof,
			Branch:        rd.Branch,
			Level:         rd.Level,
			SkinId:        rd.SkinId,
			EffectLevel:   rd.EffectLevel,
			Weapon:        uproto.RoleItem{Location: -1, Pos: -1},
			Status:        int8(rb.Status),
			LastLoginTime: rb.LastLoginTime,
			WorldTid:      rd.WorldTid,
			Posx:          rd.Posx,
			Posy:          rd.Posy,
			Posz:          rd.Posz,
		}
		return nil
	})
	if err != nil && res.Retcode == uproto.ErrCreateRole {
		log.Printf("DBCreateRole error: %v", err)
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBMarkRoleToDel(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.RoleId
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBMarkRoleToDelRes{Retcode: uproto.ErrDeleteRole}
	key := uproto.KeyI64(req.Id)
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
			res.Retcode = uproto.ErrDBNotFound
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		if rb.LeagueCaste == 1 {
			res.Retcode = uproto.ErrDeleteRoleLeagueChairman
			return nil
		}
		now := h.Now()
		rb.Status = uproto.BaseStatusDeleting
		rb.DeleteTime = now
		if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
			return err
		}
		wKey := append(uproto.KeyI64(req.Id), 0)
		_ = tx.Put("waitdel", wKey, uproto.KeyI32(now+h.Cfg.DelRoleTimeout))
		res.Retcode = uproto.ErrSuccess
		res.DeleteTime = now
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBUndoDeleteRole(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.RoleId
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.RpcRetcode{Retcode: uproto.ErrUndoDelRole}
	key := uproto.KeyI64(req.Id)
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
			res.Retcode = uproto.ErrDBNotFound
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		rb.Status = uproto.BaseStatusDefault
		rb.DeleteTime = 0
		if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
			return err
		}
		_ = tx.Delete("waitdel", append(uproto.KeyI64(req.Id), 0))
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBDeleteRole(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBDeleteRoleReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBDeleteRoleRes{Retcode: uproto.ErrDeleteRole}
	key := uproto.KeyI64(req.Roleid)

	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
			res.Retcode = uproto.ErrDBNotFound
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		accKey := uproto.KeyOctets(rb.Accountid)
		if aRaw, ok, _ := tx.Get("account", accKey); ok {
			var acc uproto.Account
			if decodeMsg(aRaw, &acc) == nil {
				filtered := acc.Rolelist[:0]
				for _, id := range acc.Rolelist {
					if id != req.Roleid {
						filtered = append(filtered, id)
					}
				}
				acc.Rolelist = filtered
				_ = tx.Put("account", accKey, encodeMsg(&acc))
				_ = tx.UpsertAccountIndex(accountIndexFromProto(string(rb.Accountid), &acc))
				res.Rolelist = filtered
			}
		}
		_ = tx.Delete("rolename", uproto.KeyOctets(rb.Name))
		_ = tx.Delete("base", key)
		_ = tx.Delete("detail", key)
		_ = tx.Delete("bag", key)
		_ = tx.Delete("task", key)
		_ = tx.Delete("friends", key)
		_ = tx.Delete("mailbox", key)
		_ = tx.Delete("waitdel", append(uproto.KeyI64(req.Roleid), 0))
		res.Accountid = rb.Accountid
		res.Rolename = rb.Name
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBRenameRole(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBRenameRoleReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBRenameRoleRes{
		Retcode:  uproto.ErrDBUnknown,
		CostCash: req.Cash,
		Vdata:    req.Vdata,
	}
	key := uproto.KeyI64(req.Roleid)

	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		newNameKey := uproto.KeyOctets(req.NewName)
		if _, exists, _ := tx.Get("rolename", newNameKey); exists {
			res.Retcode = uproto.ErrRoleDupliName
			return nil
		}
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
			res.Retcode = uproto.ErrDBNotFound
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		oldName := rb.Name
		if len(req.OldName) > 0 && !bytes.Equal(oldName, req.OldName) {
			res.Retcode = uproto.ErrInvalidRole
			return nil
		}
		if len(oldName) > 0 {
			_ = tx.Delete("rolename", uproto.KeyOctets(oldName))
		}
		_ = tx.Put("rolename", newNameKey, uproto.KeyI64(req.Roleid))
		rb.Name = req.NewName
		rb.RenameTime++
		if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
			return err
		}
		rr := uproto.RoleRenameInfo{Roleid: req.Roleid, Rolename: req.NewName}
		_ = tx.Put("rolerename", key, encodeMsg(&rr))
		var det uproto.RoleDetail
		if dRaw, ok, _ := tx.Get("detail", key); ok {
			_ = decodeMsg(dRaw, &det)
		}
		_ = tx.UpsertRoleIndex(store.RoleIndexRow{
			RoleID:        rb.Id,
			AccountID:     string(rb.Accountid),
			Name:          uproto.DecodeUTF16LE(rb.Name),
			Gender:        int8(rb.Gender),
			Status:        int8(rb.Status),
			Level:         int32(det.Level),
			Prof:          int32(det.Prof),
			LeagueID:      rb.LeagueId,
			CreateTime:    rb.CreateTime,
			LastLoginTime: rb.LastLoginTime,
			DeleteTime:    rb.DeleteTime,
		})
		res.Retcode = uproto.ErrSuccess
		res.RenameTime = rb.RenameTime
		res.LeagueId = rb.LeagueId
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBCheckRandomRoleName(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBCheckRandomRoleNameReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	var res uproto.DBCheckRandomRoleNameRes
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		for i, nm := range req.Names {
			if _, exists, _ := tx.Get("rolename", uproto.KeyOctets(nm)); !exists {
				res.Indexes = append(res.Indexes, int32(i))
			}
		}
		return nil
	})
	return encodeMsg(&res), nil
}
