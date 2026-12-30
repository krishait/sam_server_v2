package handler

import (
	"bytes"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func (h *Handler) registerCross() {
	h.rpcHandlers[uproto.TypeDBFetchPlayerData] = h.onDBFetchPlayerData
	h.rpcHandlers[uproto.TypeDBFetchPlayerDataNoIden] = h.onDBFetchPlayerDataNoIden
	h.rpcHandlers[uproto.TypeDBActivatePlayerData] = h.onDBActivatePlayerData
	h.rpcHandlers[uproto.TypeDBTouchPlayerData] = h.onDBTouchPlayerData
	h.rpcHandlers[uproto.TypeDBDelPlayerData] = h.onDBDelPlayerData
	h.rpcHandlers[uproto.TypeDBFreezePlayerData] = h.onDBFreezePlayerData
	h.rpcHandlers[uproto.TypePlayerIdentityMatch] = h.onPlayerIdentityMatch
	h.rpcHandlers[uproto.TypeDBSavePlayerData] = h.onDBSavePlayerData
	h.rpcHandlers[uproto.TypeDBSavePlayerDataNoIden] = h.onDBSavePlayerDataNoIden
}

func buildNetRoleInfo(rb *uproto.RoleBase, rd *uproto.RoleDetail, bag *uproto.RoleBag) uproto.NetRoleInfo {
	weapon := uproto.RoleItem{Location: -1, Pos: -1}
	for _, eq := range bag.Equipment {
		if eq.Pos == 0 {
			weapon = eq
			break
		}
	}
	return uproto.NetRoleInfo{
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
}

func (h *Handler) fetchPlayerData(aid []byte, roleID int64, flag uint8) uproto.DBFetchPlayerDataRes {
	res := uproto.DBFetchPlayerDataRes{Retcode: uproto.ErrDBNotFound}
	key := uproto.KeyI64(roleID)

	err := h.Store.WriteTx(func(tx *store.Tx) error {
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
		var task uproto.RoleTask
		if tRaw, ok, _ := tx.Get("task", key); ok {
			_ = decodeMsg(tRaw, &task)
		}
		var fr uproto.FriendList
		if fRaw, ok, _ := tx.Get("friends", key); ok {
			_ = decodeMsg(fRaw, &fr)
		}

		effAID := aid
		if len(effAID) == 0 {
			effAID = rb.Accountid
		}
		var acc uproto.Account
		if len(effAID) > 0 {
			if aRaw, ok, _ := tx.Get("account", uproto.KeyOctets(effAID)); ok {
				_ = decodeMsg(aRaw, &acc)
			}
		}

		// Freeze the source home base record when sending a player to Cross (Flag == 1).
		if flag == 1 && (rb.Status&uproto.BaseStatusFrozen) == 0 {
			rb.Status |= uproto.BaseStatusFrozen
			if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
		}

		// Bump DataTimestamp when returning a role from Cross to Home (Flag == 2).
		// C++ db (DBSavePlayerData / DBSavePlayerDataNoIden) rejects returns with
		// retcode 164 when new_version <= old_version.
		if flag == 2 {
			rb.DataTimestamp++
			if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
		}

		exportBase := rb
		exportBase.Status &^= uproto.BaseStatusFrozen
		if exportBase.Status == 0 {
			exportBase.Status = uproto.BaseStatusDefault
		}

		res.Data = uproto.AccountPlayerData{
			Account: acc,
			Base:    exportBase,
			Detail:  rd,
			Bag:     bag,
			Task:    task,
			Friends: fr,
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	if err != nil && res.Retcode == uproto.ErrDBNotFound {
		res.Retcode = uproto.ErrDBUnknown
	}
	return res
}

func (h *Handler) onDBFetchPlayerData(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBFetchPlayerDataReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := h.fetchPlayerData(req.Accountid, req.Roleid, req.Flag)
	return encodeMsg(&res), nil
}

func (h *Handler) onDBFetchPlayerDataNoIden(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBFetchPlayerDataNoIdenReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	r := h.fetchPlayerData(req.Accountid, req.Roleid, req.Flag)
	res := uproto.DBFetchPlayerDataNoIdenRes{Retcode: r.Retcode, Data: r.Data}
	return encodeMsg(&res), nil
}

func (h *Handler) savePlayerData(aid []byte, roleID int64, srcClusterID int32, data *uproto.AccountPlayerData, flag uint8, dataTimestamp int32) int32 {
	if roleID == 0 {
		roleID = data.Base.Id
	}
	if len(aid) == 0 {
		aid = data.Base.Accountid
	}
	if roleID <= 0 {
		return uproto.ErrDBVerifyFailed
	}

	switch flag {
	case 1: // CSToCentralCS
		if len(data.Base.Name) == 0 && data.Detail.Level == 0 {
			return uproto.ErrDBVerifyFailed
		}
		return h.saveCrossEntry(aid, roleID, srcClusterID, data, dataTimestamp)

	case 3: // DirectToCentralCS: home may send empty AccountPlayerData expecting the role to already live on CentralCS.
		if len(data.Base.Name) == 0 && data.Detail.Level == 0 {
			key := uproto.KeyI64(roleID)
			ret := uproto.ErrSuccess
			err := h.Store.WriteTx(func(tx *store.Tx) error {
				bRaw, ok, err := tx.Get("base", key)
				if err != nil {
					return err
				}
				if !ok {
					ret = uproto.ErrDBNotFound
					return nil
				}
				var rb uproto.RoleBase
				if decodeMsg(bRaw, &rb) != nil {
					ret = uproto.ErrDBDecode
					return nil
				}
				if len(rb.Name) == 0 ||
					(len(aid) > 0 && !bytes.Equal(rb.Accountid, aid)) ||
					(srcClusterID > 0 && rb.SrcClusterId != srcClusterID) ||
					(rb.Status&uproto.BaseStatusFrozen) != 0 {
					ret = uproto.ErrDBVerifyFailed
					return nil
				}
				dRaw, ok, err := tx.Get("detail", key)
				if err != nil {
					return err
				}
				if !ok {
					ret = uproto.ErrDBVerifyFailed
					return nil
				}
				var rd uproto.RoleDetail
				if decodeMsg(dRaw, &rd) != nil || rd.Level == 0 {
					ret = uproto.ErrDBVerifyFailed
					return nil
				}
				rb.LastLoginTime = h.Now()
				if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
					return err
				}
				_ = tx.UpsertRoleIndex(roleIndexRow(&rb, &rd))
				return nil
			})
			if err != nil {
				return uproto.ErrDBUnknown
			}
			return ret
		}
		return h.saveCrossEntry(aid, roleID, srcClusterID, data, dataTimestamp)

	case 2: // CentralCSToCS: unfreeze & merge returned character state into home DB
		if data.Detail.Level == 0 {
			return uproto.ErrDBVerifyFailed
		}
		key := uproto.KeyI64(roleID)
		ret := uproto.ErrSuccess
		err := h.Store.WriteTx(func(tx *store.Tx) error {
			bRaw, ok, err := tx.Get("base", key)
			if err != nil {
				return err
			}
			if !ok {
				ret = uproto.ErrDBNotFound
				return nil
			}
			var homeRB uproto.RoleBase
			if decodeMsg(bRaw, &homeRB) != nil {
				ret = uproto.ErrDBDecode
				return nil
			}
			rb := data.Base
			rb.Const0 = 1
			rb.Id = roleID
			rb.Accountid = homeRB.Accountid
			rb.Name = homeRB.Name
			rb.Status = homeRB.Status &^ uproto.BaseStatusFrozen
			if rb.Status == 0 {
				rb.Status = uproto.BaseStatusDefault
			}
			rb.LeagueId = homeRB.LeagueId
			rb.LeagueJoinTime = homeRB.LeagueJoinTime
			rb.LeagueCaste = homeRB.LeagueCaste
			rb.SpouseId = homeRB.SpouseId
			rb.MarryId = homeRB.MarryId
			rb.MarryStatus = homeRB.MarryStatus
			rb.SrcClusterId = homeRB.SrcClusterId
			rb.MailwholeserverId = homeRB.MailwholeserverId
			if len(rb.GameConfig) == 0 && len(homeRB.GameConfig) > 0 {
				rb.GameConfig = homeRB.GameConfig
			}
			if dataTimestamp > 0 {
				rb.DataTimestamp = dataTimestamp
			}
			rb.LastLoginTime = h.Now()
			if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
				return err
			}

			rd := data.Detail
			rd.Const0 = 1
			rd.Id = roleID
			// DBSavePlayerData::HandCSPlayerData: the home record keeps where the
			// role stood before it went to the central server (world + position),
			// its flowers, league quit state, server stage, activity records and
			// camp data. Without this the role came back at the cross world's
			// coordinates, which its home lines do not host (new-player spawn).
			if dRaw, ok, _ := tx.Get("detail", key); ok {
				var home uproto.RoleDetail
				if decodeMsg(dRaw, &home) == nil {
					keepHomeDetail(&rd, &home)
				}
			}
			if err := tx.Put("detail", key, encodeMsg(&rd)); err != nil {
				return err
			}
			if err := tx.Put("bag", key, encodeMsg(&data.Bag)); err != nil {
				return err
			}
			if err := tx.Put("task", key, encodeMsg(&data.Task)); err != nil {
				return err
			}
			if len(data.Friends.Friends) > 0 || len(data.Friends.Blacklist) > 0 || len(data.Friends.Enemylist) > 0 {
				if err := tx.Put("friends", key, encodeMsg(&data.Friends)); err != nil {
					return err
				}
			}
			_ = tx.UpsertRoleIndex(roleIndexRow(&rb, &rd))
			return nil
		})
		if err != nil {
			return uproto.ErrDBUnknown
		}
		return ret

	default:
		return 147
	}
}

func (h *Handler) saveCrossEntry(aid []byte, roleID int64, srcClusterID int32, data *uproto.AccountPlayerData, dataTimestamp int32) int32 {
	key := uproto.KeyI64(roleID)
	ret := uproto.ErrSuccess
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		if len(aid) > 0 {
			accKey := uproto.KeyOctets(aid)
			acc := data.Account
			if aRaw, ok, _ := tx.Get("account", accKey); ok {
				var existing uproto.Account
				if decodeMsg(aRaw, &existing) == nil {
					acc = existing
				}
			}
			found := false
			for _, id := range acc.Rolelist {
				if id == roleID {
					found = true
					break
				}
			}
			if !found {
				acc.Rolelist = append(acc.Rolelist, roleID)
			}
			if len(acc.Accountname) == 0 && len(data.Account.Accountname) > 0 {
				acc.Accountname = bytes.Clone(data.Account.Accountname)
			}
			acc.LoginTime = h.Now()
			if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
				return err
			}
			_ = tx.UpsertAccountIndex(accountIndexFromProto(string(aid), &acc))
		}

		rb := data.Base
		rb.Const0 = 1
		rb.Id = roleID
		if len(rb.Accountid) == 0 {
			rb.Accountid = bytes.Clone(aid)
		}
		rb.Status &^= uproto.BaseStatusFrozen
		if rb.Status == 0 {
			rb.Status = uproto.BaseStatusDefault
		}
		if srcClusterID > 0 {
			rb.SrcClusterId = srcClusterID
		}
		if dataTimestamp > 0 {
			rb.DataTimestamp = dataTimestamp
		}
		rb.LastLoginTime = h.Now()
		if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
			return err
		}
		if len(rb.Name) > 0 {
			_ = tx.Put("rolename", uproto.KeyOctets(rb.Name), key)
		}

		rd := data.Detail
		rd.Const0 = 1
		rd.Id = roleID
		if err := tx.Put("detail", key, encodeMsg(&rd)); err != nil {
			return err
		}
		if err := tx.Put("bag", key, encodeMsg(&data.Bag)); err != nil {
			return err
		}
		if err := tx.Put("task", key, encodeMsg(&data.Task)); err != nil {
			return err
		}
		if err := tx.Put("friends", key, encodeMsg(&data.Friends)); err != nil {
			return err
		}
		_ = tx.UpsertRoleIndex(roleIndexRow(&rb, &rd))
		return nil
	})
	if err != nil {
		return uproto.ErrDBUnknown
	}
	return ret
}

func roleIndexRow(rb *uproto.RoleBase, rd *uproto.RoleDetail) store.RoleIndexRow {
	return store.RoleIndexRow{
		RoleID:        rb.Id,
		AccountID:     string(rb.Accountid),
		Name:          uproto.DecodeUTF16LE(rb.Name),
		Gender:        int8(rb.Gender),
		Status:        int8(rb.Status),
		Level:         int32(rd.Level),
		Prof:          int32(rd.Prof),
		LeagueID:      rb.LeagueId,
		CreateTime:    rb.CreateTime,
		LastLoginTime: rb.LastLoginTime,
		DeleteTime:    rb.DeleteTime,
	}
}

func (h *Handler) onDBSavePlayerData(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSavePlayerDataReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	rc := h.savePlayerData(req.Accountid, req.Roleid, req.SrcClusterId, &req.Data, req.Flag, req.DataTimestamp)
	return encodeMsg(&uproto.DBSavePlayerDataRes{Retcode: rc}), nil
}

func (h *Handler) onDBSavePlayerDataNoIden(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSavePlayerDataNoIdenReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	rc := h.savePlayerData(req.Accountid, req.Roleid, req.SrcClusterId, &req.Data, req.Flag, req.DataTimestamp)
	return encodeMsg(&uproto.DBSavePlayerDataNoIdenRes{Retcode: rc}), nil
}

func (h *Handler) setRoleFrozen(roleID int64, frozen bool) int32 {
	key := uproto.KeyI64(roleID)
	ret := uproto.ErrDBNotFound
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			ret = uproto.ErrDBDecode
			return nil
		}
		if frozen {
			rb.Status |= uproto.BaseStatusFrozen
		} else {
			rb.Status &^= uproto.BaseStatusFrozen
			if rb.Status == 0 {
				rb.Status = uproto.BaseStatusDefault
			}
		}
		if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
			return err
		}
		ret = uproto.ErrSuccess
		return nil
	})
	if err != nil {
		return uproto.ErrDBUnknown
	}
	return ret
}

func (h *Handler) onDBFreezePlayerData(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBFreezePlayerDataReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	return encodeMsg(&uproto.DBFreezePlayerDataRes{Retcode: h.setRoleFrozen(req.Roleid, true)}), nil
}

func (h *Handler) onDBActivatePlayerData(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBActivatePlayerDataReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	return encodeMsg(&uproto.DBActivatePlayerDataRes{Retcode: h.setRoleFrozen(req.Roleid, false)}), nil
}

func (h *Handler) onDBTouchPlayerData(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBTouchPlayerDataReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	key := uproto.KeyI64(req.Roleid)
	ret := uproto.ErrDBNotFound
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			ret = uproto.ErrDBDecode
			return nil
		}
		rb.LastLoginTime = h.Now()
		if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
			return err
		}
		ret = uproto.ErrSuccess
		return nil
	})
	if err != nil {
		return encodeMsg(&uproto.DBTouchPlayerDataRes{Retcode: uproto.ErrDBUnknown}), nil
	}
	return encodeMsg(&uproto.DBTouchPlayerDataRes{Retcode: ret}), nil
}

func (h *Handler) onDBDelPlayerData(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBDelPlayerDataReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	key := uproto.KeyI64(req.Roleid)
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		var aid []byte
		aid = req.Accountid
		if bRaw, ok, _ := tx.Get("base", key); ok {
			var rb uproto.RoleBase
			if decodeMsg(bRaw, &rb) == nil {
				if len(rb.Name) > 0 {
					_ = tx.Delete("rolename", uproto.KeyOctets(rb.Name))
				}
				if len(aid) == 0 {
					aid = rb.Accountid
				}
			}
		}
		_ = tx.Delete("base", key)
		_ = tx.Delete("detail", key)
		_ = tx.Delete("bag", key)
		_ = tx.Delete("task", key)
		_ = tx.Delete("friends", key)
		_, _ = tx.DBTx().Exec(`DELETE FROM idx_roles WHERE role_id = ?`, req.Roleid)
		if len(aid) > 0 {
			accKey := uproto.KeyOctets(aid)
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
					if len(acc.Rolelist) == 0 {
						_ = tx.Delete("account", accKey)
					} else {
						_ = tx.Put("account", accKey, encodeMsg(&acc))
						_ = tx.UpsertAccountIndex(accountIndexFromProto(string(aid), &acc))
					}
				}
			}
		}
		return nil
	})
	rc := uproto.ErrSuccess
	if err != nil {
		rc = uproto.ErrDBUnknown
	}
	return encodeMsg(&uproto.DBDelPlayerDataRes{Retcode: rc}), nil
}

func (h *Handler) onPlayerIdentityMatch(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.PlayerIdentityMatchReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.PlayerIdentityMatchRes{
		Retcode: uproto.ErrDataNotFind,
		PvpladderRecord: uproto.PlayerPvpLadderRecord{
			HighRank: 10001,
		},
	}
	key := uproto.KeyI64(req.Roleid)

	err := h.Store.ReadTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		if len(req.Accountid) > 0 && len(rb.Accountid) > 0 && !bytes.Equal(req.Accountid, rb.Accountid) {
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
		var fr uproto.FriendList
		if fRaw, ok, _ := tx.Get("friends", key); ok {
			_ = decodeMsg(fRaw, &fr)
		}
		effAID := req.Accountid
		if len(effAID) == 0 {
			effAID = rb.Accountid
		}
		if len(effAID) > 0 {
			if aRaw, ok, _ := tx.Get("account", uproto.KeyOctets(effAID)); ok {
				_ = decodeMsg(aRaw, &res.Account)
			}
		}
		res.Accountname = res.Account.Accountname
		res.RoleInfo = buildNetRoleInfo(&rb, &rd, &bag)
		res.Friends = fr
		if len(rd.Pvpladderrecord) > 0 {
			_ = decodeMsg(rd.Pvpladderrecord, &res.PvpladderRecord)
		}
		res.ArenaData = rd.ArenaData
		res.ClusterId = rb.SrcClusterId
		if req.SrcClusterId > 0 {
			res.ClusterId = req.SrcClusterId
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	if err != nil && res.Retcode == uproto.ErrDataNotFind {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

// keepHomeDetail copies the RoleDetail fields that HandCSPlayerData takes from
// the home record when a role returns from the central server (flag 2).
func keepHomeDetail(rd, home *uproto.RoleDetail) {
	rd.LeagueReputationModify = home.LeagueReputationModify
	rd.LeagueQuitType = home.LeagueQuitType
	rd.ServerStage = home.ServerStage
	rd.WorldTid = home.WorldTid
	rd.Posx, rd.Posy, rd.Posz = home.Posx, home.Posy, home.Posz
	rd.Flowers = home.Flowers
	rd.CashFlowers = home.CashFlowers
	rd.WeeklyFlowers = home.WeeklyFlowers
	rd.WeeklyStamp = home.WeeklyStamp
	rd.RoleActivityRecord = append([]uproto.RoleActivityRecord(nil), home.RoleActivityRecord...)
	rd.CampData = bytes.Clone(home.CampData)
}
