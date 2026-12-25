package handler

import (
	"bytes"
	"encoding/binary"
	"log"

	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func (h *Handler) registerBoot() {
	h.protoHandlers[uproto.TypeAnnounceClusterid] = h.onAnnounceClusterid
	h.protoHandlers[uproto.TypeDBTemplRegister] = h.onDBTemplRegister
	h.protoHandlers[uproto.TypeGMShutDownServer] = h.onGMShutDownServer

	h.rpcHandlers[uproto.TypeDBRoleDelInfoLoad] = h.onDBRoleDelInfoLoad
	h.rpcHandlers[uproto.TypeDBRoleRenameInfoLoad] = h.onDBRoleRenameInfoLoad
	h.rpcHandlers[uproto.TypeDBGetCommonData] = h.onDBGetCommonData
	h.rpcHandlers[uproto.TypeDBPutCommonData] = h.onDBPutCommonData
	h.rpcHandlers[uproto.TypeDBGetIntimeTop] = h.onDBGetIntimeTop
	h.rpcHandlers[uproto.TypeDBPutIntimeTop] = h.onDBPutIntimeTop
	h.rpcHandlers[uproto.TypeDBGetPvpTop] = h.onDBGetPvpTop
	h.rpcHandlers[uproto.TypeDBArenaTopLoad] = h.onDBArenaTopLoad
	h.rpcHandlers[uproto.TypeDBGetInfoForBlood] = h.onDBGetInfoForBlood
	h.rpcHandlers[uproto.TypeDBLoadRedPacket] = h.onDBLoadRedPacket
	h.rpcHandlers[uproto.TypeDBGetAllLeagueInfo] = h.onDBGetAllLeagueInfo
	h.rpcHandlers[uproto.TypeDBOwnerLeagueIDGet] = h.onDBOwnerLeagueIDGet
	h.rpcHandlers[uproto.TypeDBQueryForbidRoles] = h.onDBQueryForbidRoles
	h.rpcHandlers[uproto.TypeDBQueryForbidAccounts] = h.onDBQueryForbidAccounts
	h.rpcHandlers[uproto.TypeDBGetTowerInfo] = h.onDBGetTowerInfo
	h.rpcHandlers[uproto.TypeDBGetAllCampInfo] = h.onDBGetAllCampInfo
	h.rpcHandlers[uproto.TypeDBHouseInfoGet] = h.onDBHouseInfoGet
}

func (h *Handler) onAnnounceClusterid(s gnetsrv.Session, payload []byte) error {
	var p uproto.AnnounceClusterid
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	h.mu.Lock()
	h.ctrlSess = s
	h.clusterID = p.ClusterId
	h.gameID = p.GameId
	h.mu.Unlock()
	log.Printf("AnnounceClusterid: sess=%d cluster_id=%d game_id=%d blreset=%d", s.ID(), p.ClusterId, p.GameId, p.Blreset)
	return nil
}

func (h *Handler) onDBTemplRegister(_ gnetsrv.Session, payload []byte) error {
	var p uproto.DBTemplRegister
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	h.mu.Lock()
	if len(p.SpreadConfig.Spreadchargeawards) > 0 || p.SpreadConfig.FollowerCountMax > 0 {
		h.spreadCfg = p.SpreadConfig
	}
	if len(p.HomeTemplate.IndoorConfigVector) > 0 || len(p.HomeTemplate.FurnitureConfigMap) > 0 {
		h.homeTempl = p.HomeTemplate
		h.hasHomeTemp = true
	}
	if len(p.VipConfig.CashAddRequired) > 0 {
		h.homeVipCfg = p.VipConfig
	}
	if len(p.CoupleConfig.AwardRepuWedding) > 0 {
		h.coupleCfg = p.CoupleConfig
	}
	h.mu.Unlock()
	return nil
}

func (h *Handler) onGMShutDownServer(s gnetsrv.Session, payload []byte) error {
	log.Printf("GMShutDownServer received from sess=%d (ignored by dbserver)", s.ID())
	return nil
}

// onDBRoleDelInfoLoad pages the deleted-role records: first the "roledel"
// table (merge tool, Timestamp as stored), then the "waitdel" table of roles
// marked for deletion (Timestamp = the time the wait ends), so ctrl can finish
// deletions (net_v2 DB has no wait-delete timer). Handle = table tag + key.
func (h *Handler) onDBRoleDelInfoLoad(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBRoleDelInfoLoadReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBRoleDelInfoLoadRes{Retcode: uproto.ErrSuccess}
	const pageLimit = 100
	tag, from := byte('r'), []byte(nil)
	if len(req.Handle) > 0 {
		switch req.Handle[0] {
		case 'r', 'w':
			tag, from = req.Handle[0], req.Handle[1:]
		default: // old-style handle: a roledel key
			from = req.Handle
		}
	}
	err := h.Store.ReadTx(func(tx *store.Tx) error {
		if tag == 'r' {
			if err := tx.Walk("roledel", func(k, v []byte) error {
				if len(from) > 0 && bytes.Compare(k, from) < 0 {
					return nil
				}
				if len(res.Roles) >= pageLimit {
					if len(res.Handle) == 0 {
						res.Handle = append([]byte{'r'}, k...)
					}
					return nil
				}
				var item uproto.RoleDelInfo
				if derr := decodeMsg(v, &item); derr != nil {
					return derr
				}
				res.Roles = append(res.Roles, item)
				return nil
			}); err != nil {
				return err
			}
			if len(res.Handle) > 0 {
				return nil
			}
			from = nil
		}
		return tx.Walk("waitdel", func(k, v []byte) error {
			if len(k) != 9 || k[8] != 0 { // role entries only (type 0)
				return nil
			}
			if len(from) > 0 && bytes.Compare(k, from) < 0 {
				return nil
			}
			if len(res.Roles) >= pageLimit {
				if len(res.Handle) == 0 {
					res.Handle = append([]byte{'w'}, k...)
				}
				return nil
			}
			if len(v) < 4 {
				return nil
			}
			res.Roles = append(res.Roles, uproto.RoleDelInfo{
				Roleid:    int64(binary.BigEndian.Uint64(k[:8])),
				Timestamp: int32(binary.BigEndian.Uint32(v[:4])),
			})
			return nil
		})
	})
	if err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBRoleRenameInfoLoad(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBRoleRenameInfoLoadReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBRoleRenameInfoLoadRes{Retcode: uproto.ErrSuccess}
	const pageLimit = 100
	err := h.Store.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("rolerename", func(k, v []byte) error {
			if len(req.Handle) > 0 && bytes.Compare(k, req.Handle) < 0 {
				return nil
			}
			if len(res.Roles) >= pageLimit {
				if len(res.Handle) == 0 {
					res.Handle = append([]byte(nil), k...)
				}
				return nil
			}
			var item uproto.RoleRenameInfo
			if derr := decodeMsg(v, &item); derr != nil {
				return derr
			}
			res.Roles = append(res.Roles, item)
			return nil
		})
	})
	if err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetCommonData(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetCommonDataReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetCommonDataRes{Retcode: int16(uproto.ErrSuccess)}
	const pageLimit = 256
	err := h.Store.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("commondata", func(k, v []byte) error {
			if len(req.Handle) > 0 && bytes.Compare(k, req.Handle) < 0 {
				return nil
			}
			if len(res.Data) >= pageLimit {
				if len(res.Handle) == 0 {
					res.Handle = append([]byte(nil), k...)
				}
				return nil
			}
			if len(k) != 8 {
				return nil
			}
			item := uproto.GCommonData{
				Scole: int32(binary.BigEndian.Uint32(k[0:4])),
				Key:   int32(binary.BigEndian.Uint32(k[4:8])),
				Value: append([]byte(nil), v...),
			}
			res.Data = append(res.Data, item)
			return nil
		})
	})
	if err != nil {
		res.Retcode = int16(uproto.ErrDBUnknown)
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBPutCommonData(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutCommonDataReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.RpcRetcode{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		for i := range req.Data {
			d := &req.Data[i]
			k := uproto.KeyPairI32(d.Scole, d.Key)
			if err := tx.Put("commondata", k, d.Value); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetIntimeTop(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetIntimeTopReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetIntimeTopRes{Retcode: uproto.ErrSuccess}
	const pageLimit = 3
	err := h.Store.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("intimetop", func(k, v []byte) error {
			if len(k) == 4 {
				id := int32(binary.BigEndian.Uint32(k))
				if id >= 8000 {
					return nil
				}
			}
			if len(req.Handle) > 0 && bytes.Compare(k, req.Handle) < 0 {
				return nil
			}
			if len(res.TableVector) >= pageLimit {
				if len(res.Handle) == 0 {
					res.Handle = append([]byte(nil), k...)
				}
				return nil
			}
			var tbl uproto.TopTable
			if derr := decodeMsg(v, &tbl); derr != nil {
				return derr
			}
			res.TableVector = append(res.TableVector, tbl)
			return nil
		})
	})
	if err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBPutIntimeTop(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutIntimeTopReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBPutIntimeTopRes{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		return tx.Put("intimetop", uproto.KeyI32(req.Table.Id), encodeMsg(&req.Table))
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetPvpTop(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetPvpTopReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetPvpTopRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("intimetop", uproto.KeyI32(req.Tid))
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return nil
		}
		if !ok {
			return nil
		}
		if err := decodeMsg(v, &res.Table); err != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBArenaTopLoad(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBArenaTopLoadReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBArenaTopLoadRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		if v, ok, err := tx.Get("intimetop", uproto.KeyI32(req.TopTid)); err == nil && ok {
			_ = decodeMsg(v, &res.TopTable)
		}
		if v, ok, err := tx.Get("intimetop", uproto.KeyI32(req.SnapshotTid)); err == nil && ok {
			_ = decodeMsg(v, &res.SnapshotTable)
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetInfoForBlood(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetInfoForBloodReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetInfoForBloodRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("intimetop", uproto.KeyI32(req.Topid))
		if err != nil || !ok {
			return nil
		}
		var tbl uproto.TopTable
		if err := decodeMsg(v, &tbl); err != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		res.Retcode = uproto.ErrSuccess
		// Randomid: raw {u32 count, u32 rank ...}, the ranks ctrl wants (from 0).
		// PvP ladder robots ((roleid>>32)&0x1000000 != 0) have no DB rows.
		var ranks []uint32
		for b := req.Randomid; len(b) >= 8; b = b[4:] {
			ranks = append(ranks, binary.LittleEndian.Uint32(b[4:]))
		}
		for _, rank := range ranks {
			if int64(rank) >= int64(len(tbl.Items)) {
				continue
			}
			it := &tbl.Items[rank]
			info := uproto.InfoForPVPLadder{Roleid: it.Roleid}
			if (it.Roleid>>32)&0x1000000 != 0 {
				info.Prof, info.Gender = it.Prof, it.Gender
			} else if it.Roleid > 0 {
				if bRaw, ok, _ := tx.Get("base", uproto.KeyI64(it.Roleid)); ok {
					var rb uproto.RoleBase
					if decodeMsg(bRaw, &rb) == nil {
						info.Gender = rb.Gender
						info.RoleName = rb.Name
					}
				}
				if dRaw, ok, _ := tx.Get("detail", uproto.KeyI64(it.Roleid)); ok {
					var rd uproto.RoleDetail
					if decodeMsg(dRaw, &rd) == nil {
						info.Level = rd.Level
						info.Prof = rd.Prof
						info.BuffData = rd.BuffData
						info.Skills = rd.SkillData
						info.MountData = rd.MountData
						info.WingData = rd.WingData
						info.BranchSketchData = rd.BranchSketchData
						info.SkinId = rd.SkinId
						info.Branch = rd.Branch
						info.ServantData = rd.ServantData
						info.MountEquip = rd.MountEquip
						info.HorcruxData = rd.HorcruxData
					}
				}
				if bagRaw, ok, _ := tx.Get("bag", uproto.KeyI64(it.Roleid)); ok {
					var bag uproto.RoleBag
					if decodeMsg(bagRaw, &bag) == nil {
						info.Equipment = bag.Equipment
					}
				}
			}
			res.Infos = append(res.Infos, info)
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBLoadRedPacket(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBLoadRedPacketReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBLoadRedPacketRes{
		Retcode: uproto.ErrSuccess,
		NextId:  req.NextId,
	}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("redpacket", func(k, v []byte) error {
			if len(k) == 4 {
				id := uint32(binary.BigEndian.Uint32(k))
				if id < req.NextId {
					return nil
				}
				if len(res.PacketList) >= 100 {
					res.NextId = id
					return nil
				}
			}
			var rp uproto.RedPacketInfo
			if err := decodeMsg(v, &rp); err == nil {
				res.PacketList = append(res.PacketList, rp)
			}
			return nil
		})
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetAllLeagueInfo(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetAllLeagueInfoReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetAllLeagueInfoRes{Retcode: uint32(uproto.ErrSuccess)}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("league", func(k, v []byte) error {
			if len(k) != 8 {
				return nil
			}
			lid := int64(binary.BigEndian.Uint64(k))
			if lid == 0 || lid < req.LeagueId {
				return nil
			}
			if len(res.Leagues) >= 50 {
				if res.NextLeagueId == 0 {
					res.NextLeagueId = lid
				}
				return nil
			}
			var lg uproto.LeagueInfo
			if err := decodeMsg(v, &lg); err == nil {
				res.Leagues = append(res.Leagues, lg)
			}
			return nil
		})
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBOwnerLeagueIDGet(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBOwnerLeagueIDGetReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBOwnerLeagueIDGetRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("league", func(k, v []byte) error {
			if len(k) != 8 || binary.BigEndian.Uint64(k) == 0 {
				return nil
			}
			var lg uproto.LeagueInfo
			if err := decodeMsg(v, &lg); err == nil {
				res.OwnerLidMap = append(res.OwnerLidMap, uproto.Pair_int64_int64{
					Key: lg.ChairmanId,
					Val: lg.LeagueId,
				})
			}
			return nil
		})
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBQueryForbidRoles(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBQueryForbidRolesReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBQueryForbidRolesRes{Retcode: uproto.ErrGeneral}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		count := 0
		_ = tx.Walk("roleforbid", func(k, v []byte) error {
			count++
			if len(k) == 8 {
				rid := int64(binary.BigEndian.Uint64(k))
				if rid < req.Roleid {
					return nil
				}
				// Full list from RoleBase.Forbid; the index holds only one ban.
				if bRaw, ok, _ := tx.Get("base", k); ok {
					var rb uproto.RoleBase
					if decodeMsg(bRaw, &rb) == nil && len(rb.Forbid) > 0 {
						res.ForbidRoles = append(res.ForbidRoles, uproto.RoleForbidInfo{Roleid: rid, Value: rb.Forbid})
						return nil
					}
				}
				var rf uproto.RoleForbid
				if decodeMsg(v, &rf) == nil {
					res.ForbidRoles = append(res.ForbidRoles, uproto.RoleForbidInfo{Roleid: rid, Value: []uproto.RoleForbid{rf}})
				}
			}
			return nil
		})
		if count > 0 {
			res.Retcode = uproto.ErrSuccess
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBQueryForbidAccounts(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBQueryForbidAccountsReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBQueryForbidAccountsRes{Retcode: uproto.ErrGeneral}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		count := 0
		_ = tx.Walk("accountforbid", func(k, v []byte) error {
			count++
			if len(req.AccountId) > 0 && bytes.Compare(k, req.AccountId) < 0 {
				return nil
			}
			// Full list from Account.Forbid; the index holds only one ban.
			if aRaw, ok, _ := tx.Get("account", k); ok {
				var acc uproto.Account
				if decodeMsg(aRaw, &acc) == nil && len(acc.Forbid) > 0 {
					r := gnet.NewReader(k)
					res.ForbidAccounts = append(res.ForbidAccounts, uproto.AccountForbidInfo{AccountId: r.Octets(), Value: acc.Forbid})
					return nil
				}
			}
			var rf uproto.RoleForbid
			if decodeMsg(v, &rf) == nil {
				r := gnet.NewReader(k)
				aid := r.Octets()
				res.ForbidAccounts = append(res.ForbidAccounts, uproto.AccountForbidInfo{AccountId: aid, Value: []uproto.RoleForbid{rf}})
			}
			return nil
		})
		if count > 0 {
			res.Retcode = uproto.ErrSuccess
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetTowerInfo(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetTowerInfoReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetTowerInfoRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("tower", func(k, v []byte) error {
			var td uproto.TowerData
			if err := decodeMsg(v, &td); err == nil {
				res.Info = append(res.Info, td)
			}
			return nil
		})
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetAllCampInfo(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetAllCampInfoReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetAllCampInfoRes{Retcode: uint32(uproto.ErrSuccess)}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("camp", func(k, v []byte) error {
			var ci uproto.CampInfo
			if err := decodeMsg(v, &ci); err == nil {
				res.CampInfos = append(res.CampInfos, ci)
			}
			return nil
		})
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBHouseInfoGet(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHouseInfoGetReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHouseInfoGetRes{Retcode: uproto.ErrSuccess}
	type wPair struct {
		worldID int32
		count   int32
	}
	var worlds []wPair
	worldIdx := make(map[int32]int)

	err := h.Store.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("house", func(k, v []byte) error {
			if len(k) != 8 {
				return nil
			}
			wid := int32(binary.BigEndian.Uint32(k[0:4]))
			var hi uproto.HouseInfo
			if derr := decodeMsg(v, &hi); derr != nil {
				return derr
			}
			res.HouseInfoVector = append(res.HouseInfoVector, hi)
			if idx, ok := worldIdx[wid]; ok {
				worlds[idx].count++
			} else {
				worldIdx[wid] = len(worlds)
				worlds = append(worlds, wPair{worldID: wid, count: 1})
			}
			return nil
		})
	})
	if err != nil {
		res.Retcode = uproto.ErrDBUnknown
		return encodeMsg(&res), nil
	}

	// world_id_and_size is Octets containing int32 count + pairs of (int32 world_id, int32 count).
	mw := gnet.NewWriter(4 + len(worlds)*8)
	mw.I32(int32(len(worlds)))
	for _, wp := range worlds {
		mw.I32(wp.worldID)
		mw.I32(wp.count)
	}
	res.WorldIdAndSize = mw.Bytes()
	return encodeMsg(&res), nil
}
