package handler

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func (h *Handler) registerLeague() {
	h.rpcHandlers[uproto.TypeDBCreateLeague] = h.onDBCreateLeague
	h.rpcHandlers[uproto.TypeDBDeleteLeague] = h.onDBDeleteLeague
	h.rpcHandlers[uproto.TypeDBUpdateLeague] = h.onDBUpdateLeague
	h.rpcHandlers[uproto.TypeDBGetLeague] = h.onDBGetLeague
	h.rpcHandlers[uproto.TypeDBImmUpdateLeague] = h.onDBImmUpdateLeague
	h.rpcHandlers[uproto.TypeDBOpLeague] = h.onDBOpLeague
	h.rpcHandlers[uproto.TypeDBReputationUpdate] = h.onDBReputationUpdate
	h.rpcHandlers[uproto.TypeDBSacrificeHelp] = h.onDBSacrificeHelp
}

func leagueIndexFromProto(li *uproto.LeagueInfo) store.LeagueIndexRow {
	return store.LeagueIndexRow{
		LeagueID:    li.LeagueId,
		Name:        uproto.DecodeUTF16LE(li.LeagueName),
		Level:       int32(li.Level),
		ChairmanID:  li.ChairmanId,
		MemberCount: len(li.Members),
		CreateTime:  int32(li.CreateTime),
	}
}

func (h *Handler) onDBCreateLeague(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBCreateLeagueReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBCreateLeagueRes{Retcode: uint32(uproto.ErrDBUnknown), Vdata: emptyDeltaVdata(&req.Vdata)}
	now := h.Now()

	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		nameKey := uproto.KeyOctets(req.LeagueInfo.LeagueName)
		if len(req.LeagueInfo.LeagueName) > 0 {
			if _, exists, err := tx.Get("leaguename", nameKey); err != nil {
				return err
			} else if exists {
				res.Retcode = uint32(uproto.ErrRoleDupliName)
				return nil
			}
		}

		if req.Roleid > 0 {
			if bRaw, ok, _ := tx.Get("base", uproto.KeyI64(req.Roleid)); ok {
				var rb uproto.RoleBase
				if decodeMsg(bRaw, &rb) == nil && rb.LeagueId > 0 {
					res.Retcode = errRoleInLeague
					return nil
				}
			}
			if ret := payLeague(tx, &req, &res.Vdata); ret != uproto.ErrSuccess {
				res.Retcode = uint32(ret)
				return nil
			}
		}

		// Allocate new league_id using league[0] sentinel
		var sentinel uproto.LeagueInfo
		sKey := uproto.KeyI64(0)
		var newID int64
		if sRaw, ok, _ := tx.Get("league", sKey); ok && decodeMsg(sRaw, &sentinel) == nil && sentinel.LeagueId > 0 {
			newID = sentinel.LeagueId + 0x10000
		} else {
			newID = int64(h.Cfg.LocalID&0xFFFF) + 0x10000
		}
		// Ensure newID does not collide with an existing league record
		for {
			if _, exists, _ := tx.Get("league", uproto.KeyI64(newID)); !exists {
				break
			}
			newID += 0x10000
		}
		sentinel.LeagueId = newID
		if err := tx.Put("league", sKey, encodeMsg(&sentinel)); err != nil {
			return err
		}

		li := req.LeagueInfo
		li.LeagueId = newID
		if li.CreateTime == 0 {
			li.CreateTime = int64(now)
		}
		if li.ChairmanId == 0 {
			li.ChairmanId = req.Roleid
		}
		if li.SaveTime == 0 {
			li.SaveTime = now
		}

		lKey := uproto.KeyI64(newID)
		if err := tx.Put("league", lKey, encodeMsg(&li)); err != nil {
			return err
		}
		if len(li.LeagueName) > 0 {
			if err := tx.Put("leaguename", nameKey, uproto.KeyI64(newID)); err != nil {
				return err
			}
		}
		_ = tx.UpsertLeagueIndex(leagueIndexFromProto(&li))

		// Update founder role base with LeagueId and Chairman caste (5)
		if req.Roleid > 0 {
			rKey := uproto.KeyI64(req.Roleid)
			if bRaw, ok, _ := tx.Get("base", rKey); ok {
				var rb uproto.RoleBase
				if decodeMsg(bRaw, &rb) == nil {
					caste := uint32(5)
					if len(li.Members) > 0 && li.Members[0].Caste > 0 {
						caste = uint32(li.Members[0].Caste)
					}
					rb.LeagueId = newID
					rb.LeagueJoinTime = now
					rb.LeagueCaste = caste
					_ = tx.Put("base", rKey, encodeMsg(&rb))
				}
			}
		}

		res.Retcode = uint32(uproto.ErrSuccess)
		res.LeagueInfo = li
		return nil
	})
	return encodeMsg(&res), nil
}

const (
	errRoleInLeague = 0x112
	errLeagueMoney  = 0xe6
	leagueOpRename  = 0x14 // DBOpLeagueReq.Category
	leagueCostCash  = 1    // DBCreateLeagueReq.CostType; 0: money
)

// payLeague is what a new league costs (DBCreateLeague::DoRequest).
func payLeague(tx *store.Tx, req *uproto.DBCreateLeagueReq, delta *uproto.VitalRoleData) int32 {
	if req.CostAmount < 0 || req.CostAmount > moneyCapacity || !homeBagTimestampOK(tx, req.Roleid, &req.Vdata) {
		return uproto.ErrDBVerifyFailed
	}
	if req.CostType == leagueCostCash {
		if deductGoldOrBindCash(tx, req.Roleid, &req.Vdata, delta, int32(req.CostAmount), false) != uproto.ErrSuccess {
			return uproto.ErrDBVerifyFailed
		}
	} else {
		if req.Vdata.Bag.Money < req.CostAmount {
			return errLeagueMoney
		}
		req.Vdata.Bag.Money -= req.CostAmount
	}
	return savePaidBag(tx, req.Roleid, &req.Vdata, delta)
}

func (h *Handler) onDBDeleteLeague(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBDeleteLeagueReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBDeleteLeagueRes{Retcode: uint32(uproto.ErrSuccess)}
	if req.LeagueId == 0 {
		res.Retcode = uint32(uproto.ErrDBNullKey)
		return encodeMsg(&res), nil
	}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		lKey := uproto.KeyI64(req.LeagueId)
		raw, ok, err := tx.Get("league", lKey)
		if err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return err
		}
		if ok {
			var li uproto.LeagueInfo
			if decodeMsg(raw, &li) == nil {
				if len(li.LeagueName) > 0 {
					_ = tx.Delete("leaguename", uproto.KeyOctets(li.LeagueName))
				}
				for i := range li.Members {
					rKey := uproto.KeyI64(li.Members[i].Roleid)
					if bRaw, ok, _ := tx.Get("base", rKey); ok {
						var rb uproto.RoleBase
						if decodeMsg(bRaw, &rb) == nil && rb.LeagueId == req.LeagueId {
							rb.LeagueId = 0
							rb.LeagueCaste = 0
							rb.LeagueJoinTime = 0
							_ = tx.Put("base", rKey, encodeMsg(&rb))
						}
					}
				}
			}
		}
		if err := tx.Delete("league", lKey); err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return err
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBUpdateLeague(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBUpdateLeagueReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBUpdateLeagueRes{Retcode: uint32(uproto.ErrSuccess)}
	if req.LeagueInfo.LeagueId == 0 {
		res.Retcode = uint32(uproto.ErrDBNullKey)
		return encodeMsg(&res), nil
	}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		if err := tx.Put("league", uproto.KeyI64(req.LeagueInfo.LeagueId), encodeMsg(&req.LeagueInfo)); err != nil {
			return err
		}
		return tx.UpsertLeagueIndex(leagueIndexFromProto(&req.LeagueInfo))
	}); err != nil {
		res.Retcode = uint32(uproto.ErrDBUnknown)
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetLeague(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetLeagueReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetLeagueRes{Retcode: uint32(uproto.ErrDBNotFound)}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		raw, ok, err := tx.Get("league", uproto.KeyI64(req.LeagueId))
		if err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return nil
		}
		if !ok {
			return nil
		}
		if decodeMsg(raw, &res.LeagueInfo) != nil {
			res.Retcode = uint32(uproto.ErrDBDecode)
			return nil
		}
		res.Retcode = uint32(uproto.ErrSuccess)
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBImmUpdateLeague(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBImmUpdateLeagueReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBImmUpdateLeagueRes{
		Retcode:          uint32(uproto.ErrSuccess),
		RoleInfo:         req.RoleInfo,
		RoleCasteChanges: req.RoleCasteChanges,
	}
	if req.LeagueInfo.LeagueId == 0 {
		res.Retcode = uint32(uproto.ErrDBNullKey)
		return encodeMsg(&res), nil
	}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		lKey := uproto.KeyI64(req.LeagueInfo.LeagueId)
		if err := tx.Put("league", lKey, encodeMsg(&req.LeagueInfo)); err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return err
		}
		_ = tx.UpsertLeagueIndex(leagueIndexFromProto(&req.LeagueInfo))

		memberSet := make(map[int64]bool, len(req.LeagueInfo.Members))
		for i := range req.LeagueInfo.Members {
			memberSet[req.LeagueInfo.Members[i].Roleid] = true
		}

		for _, ch := range req.RoleCasteChanges {
			rKey := uproto.KeyI64(ch.Roleid)
			if bRaw, ok, _ := tx.Get("base", rKey); ok {
				var rb uproto.RoleBase
				if decodeMsg(bRaw, &rb) == nil {
					if !memberSet[ch.Roleid] {
						rb.LeagueId = 0
						rb.LeagueCaste = 0
						rb.LeagueJoinTime = 0
					} else {
						rb.LeagueCaste = uint32(ch.NewCaste)
						if rb.LeagueId == 0 {
							rb.LeagueId = req.LeagueInfo.LeagueId
						}
						if rb.LeagueJoinTime == 0 {
							rb.LeagueJoinTime = h.Now()
						}
					}
					_ = tx.Put("base", rKey, encodeMsg(&rb))
				}
			}
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBOpLeague(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBOpLeagueReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBOpLeagueRes{
		Retcode:    uproto.ErrSuccess,
		LeagueInfo: req.LeagueInfo,
		Vdata:      emptyDeltaVdata(&req.Vdata),
	}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		lid := req.Leagueid
		if lid == 0 {
			lid = req.LeagueInfo.LeagueId
		}
		if lid != 0 && req.LeagueInfo.LeagueId == lid {
			if oldRaw, existed, _ := tx.Get("league", uproto.KeyI64(lid)); existed {
				var oldLi uproto.LeagueInfo
				if decodeMsg(oldRaw, &oldLi) == nil && len(req.LeagueInfo.LeagueName) > 0 && !bytes.Equal(oldLi.LeagueName, req.LeagueInfo.LeagueName) {
					newKey := uproto.KeyOctets(req.LeagueInfo.LeagueName)
					if existingIDBytes, exists, err := tx.Get("leaguename", newKey); err != nil {
						res.Retcode = uproto.ErrDBUnknown
						return err
					} else if exists {
						if len(existingIDBytes) != 8 || int64(binary.BigEndian.Uint64(existingIDBytes)) != lid {
							res.Retcode = uproto.ErrRoleDupliName
							return nil
						}
					}
					if req.Category == leagueOpRename && req.Param > 0 { // DBOpLeague::DoRename: bound crystals first
						if req.Param > moneyCapacity || !homeBagTimestampOK(tx, req.Roleid, &req.Vdata) ||
							deductGoldOrBindCash(tx, req.Roleid, &req.Vdata, &res.Vdata, int32(req.Param), true) != uproto.ErrSuccess {
							res.Retcode = uproto.ErrDBVerifyFailed
							return nil
						}
					}
					if len(oldLi.LeagueName) > 0 {
						_ = tx.Delete("leaguename", uproto.KeyOctets(oldLi.LeagueName))
					}
					if err := tx.Put("leaguename", newKey, uproto.KeyI64(lid)); err != nil {
						res.Retcode = uproto.ErrDBUnknown
						return err
					}
				}
			}
			if err := tx.Put("league", uproto.KeyI64(lid), encodeMsg(&req.LeagueInfo)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
			_ = tx.UpsertLeagueIndex(leagueIndexFromProto(&req.LeagueInfo))
		} else if lid != 0 {
			if raw, ok, _ := tx.Get("league", uproto.KeyI64(lid)); ok {
				_ = decodeMsg(raw, &res.LeagueInfo)
			} else {
				res.Retcode = uproto.ErrDBNotFound
				return nil
			}
		}
		if req.Roleid > 0 {
			res.Retcode = savePaidBag(tx, req.Roleid, &req.Vdata, &res.Vdata)
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBReputationUpdate(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBReputationUpdateReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBReputationUpdateRes{
		Retcode:    uproto.ErrDBNotFound,
		Reputation: req.Reputation,
	}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		lKey := uproto.KeyI64(req.Id)
		raw, ok, _ := tx.Get("league", lKey)
		if !ok {
			return nil
		}
		var li uproto.LeagueInfo
		if decodeMsg(raw, &li) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		if len(req.Reputation) > 0 {
			li.Reputation = req.Reputation
			_ = tx.Put("league", lKey, encodeMsg(&li))
		}
		res.Retcode = uproto.ErrSuccess
		res.Reputation = li.Reputation
		res.IncReputation = li.IncReputation
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBSacrificeHelp(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSacrificeHelpReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBSacrificeHelpRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		if _, ok, _ := tx.Get("detail", uproto.KeyI64(req.TargetRid)); !ok {
			res.Retcode = uproto.ErrDBNotFound
		}
		return nil
	})
	_ = binary.BigEndian
	_ = fmt.Sprintf
	return encodeMsg(&res), nil
}
