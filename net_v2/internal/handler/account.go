package handler

import (
	"encoding/binary"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func (h *Handler) registerAccount() {
	h.rpcHandlers[uproto.TypeGetAccount] = h.onGetAccount
	h.rpcHandlers[uproto.TypePutAccount] = h.onPutAccount
	h.rpcHandlers[uproto.TypeDelAccount] = h.onDelAccount
	h.rpcHandlers[uproto.TypeGetAccountID] = h.onGetAccountID
	h.rpcHandlers[uproto.TypeDBGetAccountQueueInfo] = h.onDBGetAccountQueueInfo
	h.protoHandlers[uproto.TypeGetChargeAwardInfo] = h.onGetChargeAwardInfo
}

func accountIndexFromProto(accID string, acc *uproto.Account) store.AccountIndexRow {
	return store.AccountIndexRow{
		AccountID: accID,
		RoleCount: len(acc.Rolelist),
		CashAdd:   acc.CashAdd,
		CashUsed:  acc.CashUsed,
		CentsAdd:  int32(acc.CentsAdd),
		AddSerial: acc.AddSerial,
		Status:    int64(acc.Status),
		LoginTime: acc.LoginTime,
	}
}

func (h *Handler) onGetAccount(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.GetAccountReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.GetAccountRes{Retcode: uproto.ErrDBNotFound}
	key := uproto.KeyOctets(req.Key.Id)
	accID := string(req.Key.Id)

	err := h.Store.WriteTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("account", key)
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return nil
		}
		if !ok {
			res.Retcode = uproto.ErrDBNotFound
			return nil
		}
		if err := decodeMsg(v, &res.Value); err != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		if len(req.ProviderType) > 0 && len(res.Value.ProviderType) == 0 {
			res.Value.ProviderType = req.ProviderType
			res.Value.ProviderKey = req.ProviderKey
		}
		res.Value.LoginTime = h.Now()
		if err := tx.Put("account", key, encodeMsg(&res.Value)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		_ = tx.UpsertAccountIndex(accountIndexFromProto(accID, &res.Value))
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	if err != nil && res.Retcode == uproto.ErrDBNotFound {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onPutAccount(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.PutAccountReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.RpcRetcode{Retcode: uproto.ErrSuccess}
	key := uproto.KeyOctets(req.Key.Id)
	accID := string(req.Key.Id)

	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		if req.Value.CreateTime == 0 {
			if _, ok, _ := tx.Get("account", key); !ok {
				req.Value.CreateTime = h.Now()
			}
		}
		if req.Value.LoginTime == 0 {
			req.Value.LoginTime = h.Now()
		}
		if err := tx.Put("account", key, encodeMsg(&req.Value)); err != nil {
			return err
		}
		return tx.UpsertAccountIndex(accountIndexFromProto(accID, &req.Value))
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDelAccount(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.AccountID
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.RpcRetcode{Retcode: uproto.ErrSuccess}
	key := uproto.KeyOctets(req.Id)
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		return tx.Delete("account", key)
	}); err != nil {
		res.Retcode = uproto.ErrDBUnknown
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onGetAccountID(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.GetAccountIDReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.GetAccountIDRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("base", uproto.KeyI64(req.Roleid))
		if err != nil || !ok {
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(v, &rb) == nil {
			res.Aid = rb.Accountid
			res.Retcode = uproto.ErrSuccess
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetAccountQueueInfo(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetAccountQueueInfoReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetAccountQueueInfoRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("account", uproto.KeyOctets(req.AccountId))
		if err != nil || !ok {
			res.Retcode = uproto.ErrDBNotFound
			return nil
		}
		var acc uproto.Account
		if decodeMsg(v, &acc) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		for _, rid := range acc.Rolelist {
			bRaw, ok, _ := tx.Get("base", uproto.KeyI64(rid))
			if !ok {
				continue
			}
			var rb uproto.RoleBase
			if decodeMsg(bRaw, &rb) == nil && rb.LastLoginTime > 0 {
				var lvl int32
				if dRaw, ok, _ := tx.Get("detail", uproto.KeyI64(rid)); ok {
					var rd uproto.RoleDetail
					if decodeMsg(dRaw, &rd) == nil {
						lvl = int32(rd.Level)
					}
				}
				_ = lvl
			}
		}
		return nil
	})
	_ = binary.BigEndian
	return encodeMsg(&res), nil
}

func (h *Handler) onGetChargeAwardInfo(s gnetsrv.Session, payload []byte) error {
	var req uproto.GetChargeAwardInfo
	if err := decodeMsg(payload, &req); err != nil {
		return err
	}
	notify := &uproto.ChargeAwardNotify{Accountid: req.Accountid, Roleid: req.Roleid}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyOctets(req.Accountid)
		v, ok, err := tx.Get("account", key)
		if err != nil || !ok {
			return nil
		}
		var acc uproto.Account
		if decodeMsg(v, &acc) != nil {
			return nil
		}
		changed := h.refreshChargeAward(&acc, req.Accountid, roleBase(tx, req.Roleid)) // charge_award.go
		notify = chargeAwardNotify(&acc, req.Accountid, req.Roleid)
		if changed {
			return tx.Put("account", key, encodeMsg(&acc))
		}
		return nil
	})
	notify.UclientSid = req.UclientSid
	return s.Send(uproto.TypeChargeAwardNotify, encodeMsg(notify))
}
