package handler

import (
	"encoding/binary"
	"log"
	"math"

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

// AddCash comes from billing through ctrl. Like the original gamedb (protocol/addcash.hpp), a top-up is applied
// only when sn == account.add_serial + 1; any other sn is refused with retcode -19 and want_sn = add_serial + 1.
// Billing relies on that: the first order of an account it does not know is sent with sn 0 as a probe, and the
// order is re-sent with want_sn. The answer AddCash_Re goes back to ctrl (which relays it to billing), and on
// success a CashNotify goes to ctrl too, so the player's GS sees the new topazes at once.
func (h *Handler) onAddCash(s gnetsrv.Session, payload []byte) error {
	var p uproto.AddCash
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	re := uproto.AddCashRe{
		Retcode:   uproto.ErrSuccess,
		Accountid: p.Accountid,
		ClusterId: p.ClusterId,
		Sn:        p.Sn,
		ChannelId: p.ChannelId,
	}
	var notify *uproto.CashNotify
	var awards *uproto.ChargeAwardNotify
	var pay payActivityResult
	var cashAfter int32
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		accKey := uproto.KeyOctets(p.Accountid)
		var acc uproto.Account
		if aRaw, ok, _ := tx.Get("account", accKey); ok {
			if err := decodeMsg(aRaw, &acc); err != nil {
				return err
			}
		} else {
			log.Printf("AddCash: insert an account entry into account table: aid=%s cluster_id=%d", p.Accountid, p.ClusterId)
			acc.CreateTime = h.Now()
		}
		re.WantSn = acc.AddSerial + 1
		re.LastAckOrderId = acc.LastCashOrder
		re.Cents = int32(acc.CentsAdd)
		cashAfter = acc.CashAdd
		if p.Sn != acc.AddSerial+1 {
			log.Printf("AddCash:(sn exception):newsn=%d:oldsn=%d:aid=%s:order_id=%s:cluster_id=%d:cash=%d:roleid=%d",
				p.Sn, acc.AddSerial, p.Accountid, p.OrderId, p.ClusterId, p.Cash, p.Roleid)
			re.Retcode = errAddCashSN
			return nil
		}
		if p.Cash < 0 || p.Cents < 0 || int64(acc.CashAdd)+int64(p.Cash) > math.MaxInt32 || uint64(acc.CentsAdd)+uint64(p.Cents) > math.MaxUint32 {
			log.Printf("AddCash:int overflow:cash=%d:cashdelta=%d:cents=%d:centsdelta=%d:aid=%s:order_id=%s",
				acc.CashAdd, p.Cash, acc.CentsAdd, p.Cents, p.Accountid, p.OrderId)
			re.Retcode = errAddCashOverflow
			return nil
		}
		acc.CashAdd += p.Cash
		acc.CentsAdd += uint32(p.Cents)
		acc.AddSerial = p.Sn
		if len(p.OrderId) > 0 {
			acc.LastCashOrder = p.OrderId
		}
		// OnPayActivity (pay_activity.go): a card / gift pack adds a role
		// activity record and PayActivityNotify; the original never keeps
		// such an activity in the charge awards (OnChargeAward: cond 1/2/3/31).
		isPay := false
		if p.GoodsType == 0 && p.ActivityTid > 0 {
			if t := h.actTempls()[p.ActivityTid]; t != nil && isPayCond(t.Cond) {
				isPay = true
			}
			pay = h.applyPayActivity(tx, &p)
		}
		if p.ActivityTid != 0 && !isPay {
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
		cashAfter = acc.CashAdd
		re.WantSn = acc.AddSerial // the original answers want_sn == sn on success
		re.LastAckOrderId = acc.LastCashOrder
		re.Cents = int32(acc.CentsAdd)
		notify = &uproto.CashNotify{
			Accountid:  p.Accountid,
			Roleid:     p.Roleid,
			CashTotal:  accountCashTotal(&acc),
			CashAdd:    acc.CashAdd,
			CashDelta:  p.Cash,
			CentsAdd:   int32(acc.CentsAdd),
			CentsDelta: p.Cents,
		}
		awards = chargeAwardNotify(&acc, p.Accountid, p.Roleid)
		return tx.UpsertAccountIndex(accountIndexFromProto(string(p.Accountid), &acc))
	})
	if err != nil {
		// Nothing was applied: billing gets a plain error and retries later.
		log.Printf("AddCash: aid=%s sn=%d: %v", p.Accountid, p.Sn, err)
		re.Retcode = errAddCashDB
		notify = nil
		awards = nil
		pay = payActivityResult{}
	}
	// History for the admin panel; a failed log write never affects delivery.
	if lerr := h.Store.LogAddCash(store.AddCashLogRow{
		AccountID: string(p.Accountid), RoleID: p.Roleid, ClusterID: p.ClusterId,
		Sn: p.Sn, Cash: p.Cash, Cents: p.Cents, OrderID: string(p.OrderId),
		Retcode: re.Retcode, WantSn: re.WantSn, CashAddAfter: cashAfter,
	}); lerr != nil {
		log.Printf("AddCash: history not written: %v", lerr)
	}
	if notify != nil {
		_ = s.Send(uproto.TypeCashNotify, encodeMsg(notify))
		if p.Cash != 0 {
			h.vipAfterCashAdd(p.Roleid, notify.CashAdd) // vip_house.go: CtrlVipLevelChange
		}
		if awards != nil { // SendChargeAwardNotify
			_ = s.Send(uproto.TypeChargeAwardNotify, encodeMsg(awards))
		}
		if pay.notify != nil { // ctrl passes it to the role's line
			_ = s.Send(uproto.TypePayActivityNotify, encodeMsg(pay.notify))
		}
		if pay.mailTid != 0 { // SendActivityMail
			_ = s.Send(uproto.TypeDBCallSendTemplateMail, encodeMsg(&uproto.DBCallSendTemplateMail{PlayerList: []int64{p.Roleid}, MailTid: pay.mailTid}))
		}
	}
	return s.Send(uproto.TypeAddCashRe, encodeMsg(&re))
}

// AddCash_Re retcodes as the original gamedb answers them.
const (
	errAddCashSN       int32 = -19 // sn != add_serial + 1
	errAddCashOverflow int32 = -18 // the total would overflow
	errAddCashDB       int32 = -1  // storage error, nothing applied
)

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

// onHestiaAwardCashAndVIP, onHestiaVerifyRole: hestia_bind.go

// forbidIndexValue picks the ban kept in the one-entry "accountforbid" index:
// the login ban when there is one (as admin/iweb.go), else the first.
func forbidIndexValue(list []uproto.RoleForbid) (uproto.RoleForbid, bool) {
	if len(list) == 0 {
		return uproto.RoleForbid{}, false
	}
	for _, f := range list {
		if f.Type == 100 {
			return f, true
		}
	}
	return list[0], true
}

// putAccountForbids stores an account's full ban list (ctrl sends the merged
// list, ForbidManager / DBIWEBRequest::PutRoleForbidMerge) in Account.Forbid
// and keeps the accountforbid index in step; an empty list lifts all bans.
func putAccountForbids(tx *store.Tx, accID []byte, list []uproto.RoleForbid) error {
	accKey := uproto.KeyOctets(accID)
	if f, ok := forbidIndexValue(list); ok {
		if err := tx.Put("accountforbid", accKey, encodeMsg(&f)); err != nil {
			return err
		}
	} else {
		_ = tx.Delete("accountforbid", accKey)
	}
	if aRaw, ok, _ := tx.Get("account", accKey); ok {
		var a uproto.Account
		if decodeMsg(aRaw, &a) == nil {
			a.Forbid = append([]uproto.RoleForbid(nil), list...)
			return tx.Put("account", accKey, encodeMsg(&a))
		}
	}
	return nil
}

func (h *Handler) onDBAddForbidAccount(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAddForbidAccountReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAddForbidAccountRes{Retcode: uproto.ErrSuccess}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		for _, acc := range req.Accounts {
			if err := putAccountForbids(tx, acc.Id, req.Value); err != nil {
				return err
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
			if err := putAccountForbids(tx, acc.Id, req.Value); err != nil {
				return err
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
				avail := accountCashTotal(&acc) - acc.CashUsed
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
