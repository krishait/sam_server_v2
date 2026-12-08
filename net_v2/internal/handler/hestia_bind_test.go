package handler

import (
	"encoding/binary"
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func lastSent(t *testing.T, sess *fakeSession, ptype uint32) []byte {
	t.Helper()
	for i := len(sess.sent) - 1; i >= 0; i-- {
		if sess.sent[i].ptype == ptype {
			return sess.sent[i].payload
		}
	}
	t.Fatalf("nothing of type %d sent", ptype)
	return nil
}

func readDetail(t *testing.T, st *store.Store, roleID int64) uproto.RoleDetail {
	t.Helper()
	var rd uproto.RoleDetail
	_ = st.ReadTx(func(tx *store.Tx) error {
		raw, ok, _ := tx.Get("detail", uproto.KeyI64(roleID))
		if ok {
			_ = decodeMsg(raw, &rd)
		}
		return nil
	})
	return rd
}

func TestHestiaBindGamedb(t *testing.T) {
	st, h, sess := openMailTestHandler(t) // role 100001, account acc_mail
	seedRoleForWaveB(t, st, 100002, "acc_other", "Other")
	h.ctrlSess = sess

	// HestiaVerifyRole: same account, other account, missing role.
	verify := func(aid string, bound int64) uproto.HestiaVerifyRoleRe {
		t.Helper()
		if err := h.HandleProtocol(sess, uproto.TypeHestiaVerifyRole, encodeMsg(&uproto.HestiaVerifyRole{
			BindAid: []byte(aid), BindRid: 5, BoundRid: bound, BindAct: 7, BoundAct: 8,
		})); err != nil {
			t.Fatal(err)
		}
		var re uproto.HestiaVerifyRoleRe
		if err := re.Decode(gnet.NewReader(lastSent(t, sess, uproto.TypeHestiaVerifyRoleRe))); err != nil {
			t.Fatal(err)
		}
		return re
	}
	if re := verify("acc_mail", 100001); re.Retcode != verifyRoleSameAccount {
		t.Fatalf("same account: %+v", re)
	}
	if re := verify("acc_mail", 100002); re.Retcode != 0 || string(re.BoundAid) != "acc_other" || re.BindAct != 7 || re.BoundAct != 8 {
		t.Fatalf("ok: %+v", re)
	}
	if re := verify("acc_mail", 999); re.Retcode != verifyRoleNotFound {
		t.Fatalf("missing: %+v", re)
	}

	// PlayerBindAwardNotify raises the counter once, then TryAward to ctrl.
	award := func(isBind bool, num int32) int {
		t.Helper()
		before := len(sess.sent)
		if err := h.HandleProtocol(sess, uproto.TypePlayerBindAwardNotify, encodeMsg(&uproto.PlayerBindAwardNotify{
			Roleid: 100001, IsBind: isBind, Num: num, ActId: 1,
		})); err != nil {
			t.Fatal(err)
		}
		return len(sess.sent) - before
	}
	if n := award(true, 2); n != 1 {
		t.Fatalf("first award sent %d frames", n)
	}
	var ta uproto.PlayerBindTryAward
	if err := ta.Decode(gnet.NewReader(lastSent(t, sess, uproto.TypePlayerBindTryAward))); err != nil || ta.Num != 2 || ta.IsBind != 1 {
		t.Fatalf("try award %+v %v", ta, err)
	}
	if n := award(true, 2); n != 0 {
		t.Fatalf("repeated award sent %d frames", n)
	}
	award(false, 3)
	if rd := readDetail(t, st, 100001); rd.BindNum != 2 || rd.BoundNum != 3 {
		t.Fatalf("nums %d/%d", rd.BindNum, rd.BoundNum)
	}

	// DebugGetBindInfo reports them; clear resets.
	if err := h.HandleProtocol(sess, uproto.TypeDebugGetBindInfo, encodeMsg(&uproto.DebugGetBindInfo{Roleid: 100001, HestiaCheck: true})); err != nil {
		t.Fatal(err)
	}
	var dbg uproto.DebugGetBindInfo
	if err := dbg.Decode(gnet.NewReader(lastSent(t, sess, uproto.TypeDebugGetBindInfo))); err != nil || !dbg.DbCheck || dbg.DbBind != 2 || dbg.DbBound != 3 {
		t.Fatalf("debug %+v %v", dbg, err)
	}
	_ = h.HandleProtocol(sess, uproto.TypePlayerBindClear, encodeMsg(&uproto.PlayerBindClear{Roleid: 100001}))
	_ = h.HandleProtocol(sess, uproto.TypePlayerBoundClear, encodeMsg(&uproto.PlayerBoundClear{Roleid: 100001}))
	_ = h.HandleProtocol(sess, uproto.TypeIntegral2Partner, encodeMsg(&uproto.Integral2Partner{BindRid: 100002, BoundRid: 100001, Value: 40}))
	_ = h.HandleProtocol(sess, uproto.TypeIntegral2Partner, encodeMsg(&uproto.Integral2Partner{BindRid: 100002, BoundRid: 100001, Value: 2}))
	if rd := readDetail(t, st, 100001); rd.BindNum != 0 || rd.BoundNum != 0 || rd.ReturnIntegral != 42 {
		t.Fatalf("after clear: %d/%d integral %d", rd.BindNum, rd.BoundNum, rd.ReturnIntegral)
	}
}

func TestHestiaAwardCashAndVIP(t *testing.T) {
	st, h, sess := openMailTestHandler(t)
	h.ctrlSess = sess
	if err := h.HandleProtocol(sess, uproto.TypeHestiaAwardCashAndVIP, encodeMsg(&uproto.HestiaAwardCashAndVIP{
		Accountid: []byte("acc_mail"), Roleid: 100001, Cash: 250,
	})); err != nil {
		t.Fatal(err)
	}
	var n uproto.CashNotify
	if err := n.Decode(gnet.NewReader(lastSent(t, sess, uproto.TypeCashNotify))); err != nil {
		t.Fatal(err)
	}
	if n.CashAdd != 250 || n.CashTotal != 250 || n.CashDelta != 250 || n.Roleid != 100001 {
		t.Fatalf("notify %+v", n)
	}
	var acc uproto.Account
	_ = st.ReadTx(func(tx *store.Tx) error {
		raw, _, _ := tx.Get("account", uproto.KeyOctets([]byte("acc_mail")))
		return decodeMsg(raw, &acc)
	})
	if acc.CashAdd != 250 || acc.CashSell != 0 {
		t.Fatalf("account cash_add=%d cash_sell=%d", acc.CashAdd, acc.CashSell)
	}
	// non-positive cash and unknown roles change nothing
	before := len(sess.sent)
	_ = h.HandleProtocol(sess, uproto.TypeHestiaAwardCashAndVIP, encodeMsg(&uproto.HestiaAwardCashAndVIP{Accountid: []byte("acc_mail"), Roleid: 100001, Cash: 0}))
	_ = h.HandleProtocol(sess, uproto.TypeHestiaAwardCashAndVIP, encodeMsg(&uproto.HestiaAwardCashAndVIP{Accountid: []byte("acc_mail"), Roleid: 4242, Cash: 10}))
	if len(sess.sent) != before {
		t.Fatalf("refused awards sent %d frames", len(sess.sent)-before)
	}

	rep := make([]byte, 256)
	binary.LittleEndian.PutUint32(rep[252:], 77)
	if v := roleReputation(rep, vipRepuIndex); v != 77 {
		t.Fatalf("reputation[63]=%d", v)
	}
	if v := roleReputation(nil, vipRepuIndex); v != 0 {
		t.Fatalf("empty reputation=%d", v)
	}
}
