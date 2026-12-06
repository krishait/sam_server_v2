package handler

import (
	"encoding/binary"
	"log"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func (h *Handler) registerBillingGM() {
	h.rpcHandlers[uproto.TypeBilling2GameDB] = h.onBilling2GameDB
	h.protoHandlers[uproto.TypeAddCash] = h.onAddCash
	h.rpcHandlers[uproto.TypeDBAcceptChargeAward] = h.onDBAcceptChargeAward
	h.rpcHandlers[uproto.TypeDBQueryCharge] = h.onDBQueryCharge
	h.protoHandlers[uproto.TypeHestiaAwardCashAndVIP] = h.onHestiaAwardCashAndVIP
	h.protoHandlers[uproto.TypeHestiaVerifyRole] = h.onHestiaVerifyRole
	h.rpcHandlers[uproto.TypeDBAddForbidAccount] = h.onDBAddForbidAccount
	h.rpcHandlers[uproto.TypeDBAddForbidAccountTrade] = h.onDBAddForbidAccountTrade
	h.rpcHandlers[uproto.TypeDBSetForbidInfo] = h.onDBSetForbidInfo
	h.rpcHandlers[uproto.TypeDBQueryDeductRoleItem] = h.onDBQueryDeductRoleItem
	h.rpcHandlers[uproto.TypeDBDebugCommand] = h.onDBDebugCommand
	h.protoHandlers[uproto.TypeDelRoleAnnounce] = h.onDelRoleAnnounce
}

func (h *Handler) onBilling2GameDB(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.Billing2GameDBReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.Billing2GameDBRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		if len(req.OctetsParam) > 0 {
			if aRaw, ok, _ := tx.Get("account", uproto.KeyOctets(req.OctetsParam)); ok {
				var acc uproto.Account
				if decodeMsg(aRaw, &acc) == nil {
					res.Int64Result = int64(acc.CashAdd)
					res.OctetsResult = acc.LastCashOrder
					return nil
				}
			}
		}
		if req.Int64Param > 0 {
			if bRaw, ok, _ := tx.Get("base", uproto.KeyI64(req.Int64Param)); ok {
				var rb uproto.RoleBase
				if decodeMsg(bRaw, &rb) == nil {
					res.Int64Result = rb.Id
					res.OctetsResult = rb.Name
					res.OctetsResult2 = rb.Accountid
					return nil
				}
			}
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onAddCash(_ gnetsrv.Session, payload []byte) error {
	var p uproto.AddCash
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	return h.Store.WriteTx(func(tx *store.Tx) error {
		accKey := uproto.KeyOctets(p.Accountid)
		var acc uproto.Account
		if aRaw, ok, _ := tx.Get("account", accKey); ok {
			if err := decodeMsg(aRaw, &acc); err != nil {
				return err
			}
		} else {
			acc.CreateTime = h.Now()
		}
		// Idempotency check by SN or OrderId if already processed
		if p.Force == 0 && p.Sn > 0 && acc.AddSerial >= p.Sn && len(p.OrderId) > 0 && string(acc.LastCashOrder) == string(p.OrderId) {
			return nil
		}
		acc.CashAdd += p.Cash
		if p.Cents > 0 {
			acc.CentsAdd += uint32(p.Cents)
		}
		if p.Sn != 0 {
			acc.AddSerial = p.Sn
		}
		if len(p.OrderId) > 0 {
			acc.LastCashOrder = p.OrderId
		}
		if p.ActivityTid != 0 {
			acc.ChargeAward = append(acc.ChargeAward, uproto.ChargeAwardInfo{
				Tid:           p.ActivityTid,
				AwardValue:    p.Cash,
				AwardIdx:      p.ActivityIdx,
				LastAwardTime: int32(p.PaidTimestamp),
				Roleid:        p.Roleid,
			})
		}
		if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
			return err
		}
		return tx.UpsertAccountIndex(accountIndexFromProto(string(p.Accountid), &acc))
	})
}

func (h *Handler) onDBAcceptChargeAward(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAcceptChargeAwardReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAcceptChargeAwardRes{Retcode: uproto.ErrSuccess, Vdata: req.Vdata}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		if len(req.Accountid) > 0 {
			accKey := uproto.KeyOctets(req.Accountid)
			if aRaw, ok, _ := tx.Get("account", accKey); ok {
				var acc uproto.Account
				if decodeMsg(aRaw, &acc) == nil {
					for i := range acc.ChargeAward {
						if acc.ChargeAward[i].Tid == req.ActivityTid && (acc.ChargeAward[i].Roleid == 0 || acc.ChargeAward[i].Roleid == req.Roleid) {
							acc.ChargeAward[i].AwardMask |= req.Mask
							acc.ChargeAward[i].LastAwardTime = h.Now()
						}
					}
					_ = tx.Put("account", accKey, encodeMsg(&acc))
				}
			}
		}
		_ = applyVitalRoleData(tx, req.Roleid, &req.Vdata)
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBQueryCharge(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBQueryChargeReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	var res uproto.DBQueryChargeRes
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		if aRaw, ok, _ := tx.Get("account", uproto.KeyOctets(req.AccountId)); ok {
			var acc uproto.Account
			if decodeMsg(aRaw, &acc) == nil {
				res.CashAdd = acc.CashAdd
			}
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onHestiaAwardCashAndVIP(_ gnetsrv.Session, payload []byte) error {
	var p uproto.HestiaAwardCashAndVIP
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	if len(p.Accountid) == 0 || p.Cash == 0 {
		return nil
	}
	return h.Store.WriteTx(func(tx *store.Tx) error {
		accKey := uproto.KeyOctets(p.Accountid)
		var acc uproto.Account
		if aRaw, ok, _ := tx.Get("account", accKey); ok {
			_ = decodeMsg(aRaw, &acc)
		}
		acc.CashMisc += p.Cash
		if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
			return err
		}
		return tx.UpsertAccountIndex(accountIndexFromProto(string(p.Accountid), &acc))
	})
}

func (h *Handler) onHestiaVerifyRole(_ gnetsrv.Session, payload []byte) error {
	var p uproto.HestiaVerifyRole
	return decodeMsg(payload, &p)
}

func (h *Handler) onDBAddForbidAccount(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAddForbidAccountReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAddForbidAccountRes{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		for _, acc := range req.Accounts {
			accKey := uproto.KeyOctets(acc.Id)
			if len(req.Value) > 0 {
				if err := tx.Put("accountforbid", accKey, encodeMsg(&req.Value[0])); err != nil {
					return err
				}
			}
			if aRaw, ok, _ := tx.Get("account", accKey); ok {
				var a uproto.Account
				if decodeMsg(aRaw, &a) == nil {
					a.Forbid = append([]uproto.RoleForbid(nil), req.Value...)
					_ = tx.Put("account", accKey, encodeMsg(&a))
				}
			}
		}
		return nil
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBAddForbidAccountTrade(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAddForbidAccountTradeReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAddForbidAccountTradeRes{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		for _, acc := range req.Accounts {
			accKey := uproto.KeyOctets(acc.Id)
			if len(req.Value) > 0 {
				_ = tx.Put("accountforbid", accKey, encodeMsg(&req.Value[0]))
			}
			res.Accounts = append(res.Accounts, acc)
		}
		return nil
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBSetForbidInfo(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSetForbidInfoReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.Cfg.ForbidTradeCash = int32(req.ForbidTradeCashSell)
	h.mu.Unlock()
	return encodeMsg(&uproto.DBSetForbidInfoRes{Retcode: uproto.ErrSuccess}), nil
}

func (h *Handler) onDBQueryDeductRoleItem(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBQueryDeductRoleItemReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBQueryDeductRoleItemRes{Retcode: uproto.ErrDBNotFound, Items: req.Items}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		rKey := uproto.KeyI64(req.Roleid)
		bRaw, ok, _ := tx.Get("base", rKey)
		bgRaw, ok2, _ := tx.Get("bag", rKey)
		if !ok || !ok2 {
			return nil
		}
		var rb uproto.RoleBase
		var bag uproto.RoleBag
		if decodeMsg(bRaw, &rb) != nil || decodeMsg(bgRaw, &bag) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		res.BindCash = bag.BindCash
		res.Money = bag.Money
		if aRaw, ok, _ := tx.Get("account", uproto.KeyOctets(rb.Accountid)); ok {
			var acc uproto.Account
			if decodeMsg(aRaw, &acc) == nil {
				avail := acc.CashAdd + acc.CashBuy + acc.CashSell + acc.CashMisc - acc.CashUsed
				if avail < 0 {
					avail = 0
				}
				res.Cash = uint32(avail)
				if acc.CashAdd > 0 {
					res.CashAdd = uint32(acc.CashAdd)
				}
			}
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBDebugCommand(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBDebugCommandReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	log.Printf("DBDebugCommand: roleid=%d cmd=%d ctx=%x", req.Roleid, req.Cmd, req.Context)
	return encodeMsg(&uproto.DBDebugCommandRes{Retcode: uproto.ErrSuccess, Context: req.Context}), nil
}

func (h *Handler) onDelRoleAnnounce(_ gnetsrv.Session, payload []byte) error {
	var p uproto.DelRoleAnnounce
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	return h.Store.WriteTx(func(tx *store.Tx) error {
		for _, wk := range p.Waitdelist {
			k := make([]byte, 9)
			binary.BigEndian.PutUint64(k[0:8], uint64(wk.Id))
			k[8] = wk.Type
			_ = tx.Delete("waitdel", k)
		}
		return nil
	})
}
