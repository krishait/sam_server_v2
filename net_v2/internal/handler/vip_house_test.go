package handler

import (
	"encoding/binary"
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func TestCalcVipLevel(t *testing.T) {
	_, h, _ := openMailTestHandler(t)
	h.homeVipCfg.CashAddRequired = []uint32{0, 100, 0, 500, 1000, 0xFFFFFFFF}
	for _, c := range []struct {
		v    int64
		want uint8
	}{{0, 0}, {99, 0}, {100, 1}, {499, 1}, {500, 2}, {5000, 4}, {1 << 40, 4}} { // 0xFFFFFFFF is -1 in the signed compare
		if got := h.calcVipLevel(c.v); got != c.want {
			t.Fatalf("calcVipLevel(%d) = %d, want %d", c.v, got, c.want)
		}
	}
}

func lastVipCall(t *testing.T, s *fakeSession) (uint32, uproto.CtrlVipLevelChangeReq, int) {
	t.Helper()
	var req uproto.CtrlVipLevelChangeReq
	var xid uint32
	n := 0
	for _, f := range s.sent {
		if f.ptype != uproto.TypeCtrlVipLevelChange {
			continue
		}
		n++
		raw := binary.BigEndian.Uint32(f.payload)
		if raw&gnet.RPCRequestBit == 0 {
			t.Fatalf("CtrlVipLevelChange sent without the request bit")
		}
		xid = raw &^ gnet.RPCRequestBit
		if err := decodeMsg(f.payload[4:], &req); err != nil {
			t.Fatal(err)
		}
	}
	return xid, req, n
}

// AddCash with cash: ctrl gets CtrlVipLevelChange(role, CalcVipLevel(cash_add
// + reputations[63])); the answer naming the house stores the level.
func TestAddCashCallsCtrlVipLevelChange(t *testing.T) {
	st, h, sess := openMailTestHandler(t) // role 100001, account acc_mail
	h.ctrlSess = sess
	h.homeVipCfg.CashAddRequired = []uint32{100, 300, 1000}
	rep := make([]byte, 64*4)
	binary.LittleEndian.PutUint32(rep[63*4:], 250)
	if _, _, err := h.updateDetail(100001, func(rd *uproto.RoleDetail) bool { rd.ReputationData = rep; return true }); err != nil {
		t.Fatal(err)
	}
	const world, house = 55, 30
	if err := st.WriteTx(func(tx *store.Tx) error {
		return putHouse(tx, world, &uproto.HouseInfo{Id: house, Statu: 2, OwnerId: 100001, VipLevel: 1})
	}); err != nil {
		t.Fatal(err)
	}

	if err := h.HandleProtocol(sess, uproto.TypeAddCash, encodeMsg(&uproto.AddCash{
		Accountid: []byte("acc_mail"), Roleid: 100001, Sn: 1, Cash: 100,
	})); err != nil {
		t.Fatal(err)
	}
	xid, req, n := lastVipCall(t, sess)
	if n != 1 || req.Roleid != 100001 || req.VipLevel != 2 { // 100 + 250 = 350 -> 2
		t.Fatalf("vip call n=%d %+v", n, req)
	}

	// locked house answer: nothing stored, a late duplicate is ignored
	h.HandleRPCResponse(sess, uproto.TypeCtrlVipLevelChange, xid,
		encodeMsg(&uproto.CtrlVipLevelChangeRes{Retcode: 0x125, WorldId: -1, HouseId: -1}))
	h.HandleRPCResponse(sess, uproto.TypeCtrlVipLevelChange, xid,
		encodeMsg(&uproto.CtrlVipLevelChangeRes{WorldId: world, HouseId: house}))
	readVip := func() uint8 {
		var hi uproto.HouseInfo
		_ = st.ReadTx(func(tx *store.Tx) error { hi, _ = getHouse(tx, world, house); return nil })
		return hi.VipLevel
	}
	if v := readVip(); v != 1 {
		t.Fatalf("vip after locked answer = %d", v)
	}

	h.sendCtrlVipLevelChange(100001, 3)
	xid, _, _ = lastVipCall(t, sess)
	h.HandleRPCResponse(sess, uproto.TypeCtrlVipLevelChange, xid,
		encodeMsg(&uproto.CtrlVipLevelChangeRes{WorldId: world, HouseId: house}))
	if v := readVip(); v != 3 {
		t.Fatalf("vip after answer = %d", v)
	}

	// no cash (cents only) -> no call; level 0 -> no call
	sess.sent = nil
	_ = h.HandleProtocol(sess, uproto.TypeAddCash, encodeMsg(&uproto.AddCash{Accountid: []byte("acc_mail"), Roleid: 100001, Sn: 2, Cents: 5}))
	h.sendCtrlVipLevelChange(100001, 0)
	if _, _, n := lastVipCall(t, sess); n != 0 {
		t.Fatalf("unexpected vip calls: %d", n)
	}
}
