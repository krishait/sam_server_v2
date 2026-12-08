package handler

// hestia_bind.go (2026-12-08): gamedb side of the hestia protocols, ported
// from the original gamedb Handle()s: HestiaAwardCashAndVIP 1716,
// HestiaVerifyRole 3057, and the returning-player bind counters in RoleDetail
// (bind_num / bound_num / return_integral): PlayerBindAwardNotify 3059,
// PlayerBindClear 3061, PlayerBoundClear 3062, Integral2Partner 3064,
// DebugGetBindInfo 3066.

import (
	"encoding/binary"
	"log"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

const (
	verifyRoleSameAccount = 1252 // bind and bound role share the account
	verifyRoleNotFound    = 1259 // bound role not in the base table
	verifyRoleDBError     = 1260

	// vipRepuIndex: RoleReputation reputations[63] is added to cash_add for
	// the VIP level of HestiaAwardCashAndVIP.
	vipRepuIndex = 63
)

// onHestiaAwardCashAndVIP is HestiaAwardCashAndVIP::Handle: the cash is added
// to the account's cash_add (as a top-up) and ctrl gets CashNotify.
func (h *Handler) onHestiaAwardCashAndVIP(_ gnetsrv.Session, payload []byte) error {
	var p uproto.HestiaAwardCashAndVIP
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	log.Printf("HestiaAwardCashAndVIP: account=%s role=%d cash=%d", p.Accountid, p.Roleid, p.Cash)
	if p.Cash <= 0 {
		log.Printf("HestiaAwardCashAndVIP: invalid cash %d", p.Cash)
		return nil
	}
	var notify *uproto.CashNotify
	var vipValue int64
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		accKey := uproto.KeyOctets(p.Accountid)
		aRaw, ok, err := tx.Get("account", accKey)
		if err != nil || !ok {
			log.Printf("HestiaAwardCashAndVIP: account %s not found", p.Accountid)
			return nil
		}
		var acc uproto.Account
		if decodeMsg(aRaw, &acc) != nil {
			return nil
		}
		dRaw, ok, err := tx.Get("detail", uproto.KeyI64(p.Roleid))
		if err != nil || !ok {
			log.Printf("HestiaAwardCashAndVIP: role %d not found", p.Roleid)
			return nil
		}
		var rd uproto.RoleDetail
		if decodeMsg(dRaw, &rd) != nil {
			return nil
		}
		old := acc.CashAdd
		acc.CashAdd += p.Cash
		total := accountCashTotal(&acc)
		if acc.CashAdd < 0 || acc.CashAdd < old || total < 0 {
			log.Printf("HestiaAwardCashAndVIP: account=%s cash=%d old=%d total=%d: overflow", p.Accountid, p.Cash, old, total)
			return nil
		}
		if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
			return err
		}
		if err := tx.UpsertAccountIndex(accountIndexFromProto(string(p.Accountid), &acc)); err != nil {
			return err
		}
		notify = &uproto.CashNotify{
			Accountid: p.Accountid,
			Roleid:    p.Roleid,
			CashTotal: total,
			CashAdd:   acc.CashAdd,
			CashDelta: p.Cash,
			CentsAdd:  int32(acc.CentsAdd),
		}
		vipValue = int64(acc.CashAdd)
		if rep := roleReputation(rd.ReputationData, vipRepuIndex); rep > 0 {
			vipValue += int64(rep)
		}
		return nil
	})
	if err != nil {
		log.Printf("HestiaAwardCashAndVIP: account=%s: %v", p.Accountid, err)
		return nil
	}
	if notify != nil {
		h.Send2Ctrl(uproto.TypeCashNotify, encodeMsg(notify))
		// The original also sends CtrlVipLevelChange(roleid, CalcVipLevel(value))
		// so that ctrl refreshes the VIP level shown on the owner's house; net_v2
		// gamedb has no RPC channel to ctrl for that, the house keeps its level
		// until the next house reload.
		log.Printf("HestiaAwardCashAndVIP: role=%d cash_add=%d vip value=%d", p.Roleid, notify.CashAdd, vipValue)
	}
	return nil
}

// roleReputation reads RoleReputation::SetReputationList data: 64 native
// (little-endian) ints; an empty list is all zero.
func roleReputation(data []byte, idx int) int32 {
	if idx < 0 || len(data) < (idx+1)*4 {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(data[idx*4:]))
}

// onHestiaVerifyRole is gamedb HestiaVerifyRole::Handle (ctrl had no cached
// bound role): the answer goes back to ctrl, which passes it to hestia.
func (h *Handler) onHestiaVerifyRole(_ gnetsrv.Session, payload []byte) error {
	var p uproto.HestiaVerifyRole
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	re := uproto.HestiaVerifyRoleRe{BindRid: p.BindRid, BoundRid: p.BoundRid}
	err := h.Store.ReadTx(func(tx *store.Tx) error {
		raw, ok, err := tx.Get("base", uproto.KeyI64(p.BoundRid))
		if err != nil {
			return err
		}
		if !ok {
			re.Retcode = verifyRoleNotFound
			return nil
		}
		var rb uproto.RoleBase
		if err := decodeMsg(raw, &rb); err != nil {
			return err
		}
		if string(rb.Accountid) == string(p.BindAid) {
			re.Retcode = verifyRoleSameAccount
			return nil
		}
		re.BindAct, re.BoundAct = p.BindAct, p.BoundAct
		re.BindAid, re.BoundAid = p.BindAid, rb.Accountid
		return nil
	})
	if err != nil {
		log.Printf("HestiaVerifyRole: bind_rid=%d bound_rid=%d: %v", p.BindRid, p.BoundRid, err)
		re = uproto.HestiaVerifyRoleRe{Retcode: verifyRoleDBError, BindRid: p.BindRid, BoundRid: p.BoundRid}
	}
	h.Send2Ctrl(uproto.TypeHestiaVerifyRoleRe, encodeMsg(&re))
	return nil
}

// updateDetail loads, changes and stores one RoleDetail. fn returns false to
// leave the record unchanged. found reports whether the role exists.
func (h *Handler) updateDetail(roleID int64, fn func(rd *uproto.RoleDetail) bool) (found, changed bool, err error) {
	err = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(roleID)
		raw, ok, err := tx.Get("detail", key)
		if err != nil || !ok {
			return err
		}
		found = true
		var rd uproto.RoleDetail
		if err := decodeMsg(raw, &rd); err != nil {
			return err
		}
		if !fn(&rd) {
			return nil
		}
		changed = true
		return tx.Put("detail", key, encodeMsg(&rd))
	})
	return
}

// onPlayerBindAwardNotify is gamedb PlayerBindAwardNotify::Handle: the bind
// (or bound) award counter goes up to num, then ctrl gets PlayerBindTryAward
// for the role's line.
func (h *Handler) onPlayerBindAwardNotify(_ gnetsrv.Session, payload []byte) error {
	var p uproto.PlayerBindAwardNotify
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	found, changed, err := h.updateDetail(p.Roleid, func(rd *uproto.RoleDetail) bool {
		cur := &rd.BoundNum
		if p.IsBind {
			cur = &rd.BindNum
		}
		if int32(*cur) >= p.Num {
			log.Printf("PlayerBindAwardNotify: role=%d is_bind=%v num=%d already %d", p.Roleid, p.IsBind, p.Num, *cur)
			return false
		}
		*cur = int8(p.Num)
		return true
	})
	switch {
	case err != nil:
		log.Printf("PlayerBindAwardNotify: role=%d: %v", p.Roleid, err)
	case !found:
		log.Printf("PlayerBindAwardNotify: role=%d not found", p.Roleid)
		return nil
	case !changed:
		return nil
	}
	var isBind int8
	if p.IsBind {
		isBind = 1
	}
	h.Send2Ctrl(uproto.TypePlayerBindTryAward, encodeMsg(&uproto.PlayerBindTryAward{Roleid: p.Roleid, IsBind: isBind, Num: p.Num}))
	return nil
}

// onPlayerBindClear / onPlayerBoundClear reset the bind / bound counter.
func (h *Handler) onPlayerBindClear(_ gnetsrv.Session, payload []byte) error {
	var p uproto.PlayerBindClear
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	return h.clearBindNum(p.Roleid, true)
}

func (h *Handler) onPlayerBoundClear(_ gnetsrv.Session, payload []byte) error {
	var p uproto.PlayerBoundClear
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	return h.clearBindNum(p.Roleid, false)
}

func (h *Handler) clearBindNum(roleID int64, bind bool) error {
	found, _, err := h.updateDetail(roleID, func(rd *uproto.RoleDetail) bool {
		if bind {
			rd.BindNum = 0
		} else {
			rd.BoundNum = 0
		}
		return true
	})
	if err != nil || !found {
		log.Printf("PlayerBindClear: role=%d bind=%v found=%v err=%v", roleID, bind, found, err)
	}
	return nil
}

// onIntegral2Partner is gamedb Integral2Partner::Handle (bound role offline):
// return_integral += value.
func (h *Handler) onIntegral2Partner(_ gnetsrv.Session, payload []byte) error {
	var p uproto.Integral2Partner
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	found, _, err := h.updateDetail(p.BoundRid, func(rd *uproto.RoleDetail) bool {
		rd.ReturnIntegral += p.Value
		return true
	})
	if err != nil || !found {
		log.Printf("Integral2Partner: bind=%d bound=%d value=%d found=%v err=%v", p.BindRid, p.BoundRid, p.Value, found, err)
	}
	return nil
}

// onDebugGetBindInfo fills the gamedb counters and returns it to ctrl.
func (h *Handler) onDebugGetBindInfo(_ gnetsrv.Session, payload []byte) error {
	var p uproto.DebugGetBindInfo
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	p.DbCheck = true
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		raw, ok, err := tx.Get("detail", uproto.KeyI64(p.Roleid))
		if err != nil || !ok {
			return err
		}
		var rd uproto.RoleDetail
		if decodeMsg(raw, &rd) == nil {
			p.DbBind, p.DbBound = int32(rd.BindNum), int32(rd.BoundNum)
		}
		return nil
	})
	h.Send2Ctrl(uproto.TypeDebugGetBindInfo, encodeMsg(&p))
	return nil
}
