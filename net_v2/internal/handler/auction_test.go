package handler

import (
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// TestAuctionLotRules: what the original db refuses, and what a deal does to
// the item, the crystals and the mailboxes.
func TestAuctionLotRules(t *testing.T) {
	const alice, bob = int64(100001), int64(100002)
	st, h, sess := openMailTestHandler(t)
	seedRoleForWaveB(t, st, alice, "acc_alice", "Alice")
	seedRoleForWaveB(t, st, bob, "acc_bob", "Bob")
	now := h.Now()
	bag := uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48, Money: 250, DbSaveCounter: 5,
		NormalBackpack: []uproto.RoleItem{
			{Id: 700, Pos: 0, TotalCount: 10, MaxCount: 99},
			{Id: 701, Pos: 1, TotalCount: 1, MaxCount: 1, Proctype: itemBound},
			{Id: 702, Pos: 2, TotalCount: 1, MaxCount: 1, Proctype: 0x200},
			{Id: 703, Pos: 3, TotalCount: 1, MaxCount: 1, ExpireDate: now + 2*24*3600},
			{Id: 704, Pos: 4, TotalCount: 1, MaxCount: 1, ExpireDate: now + 4*24*3600},
		}}
	acc := uproto.Account{Accountname: []byte("bob"), Rolelist: []int64{bob}, CashAdd: 1000, Status: 1}
	if err := st.WriteTx(func(tx *store.Tx) error {
		if err := tx.Put("account", uproto.KeyOctets([]byte("acc_bob")), encodeMsg(&acc)); err != nil {
			return err
		}
		return tx.Put("bag", uproto.KeyI64(alice), encodeMsg(&bag))
	}); err != nil {
		t.Fatal(err)
	}
	rpc := func(typ uint32, req interface{ Encode(*gnet.Writer) }, res interface{ Decode(*gnet.Reader) error }) {
		t.Helper()
		raw, err := h.HandleRPC(sess, typ, 1, encodeMsg(req))
		if err != nil || decodeMsg(raw, res) != nil {
			t.Fatal(err)
		}
	}
	open := func(b uproto.RoleBag, id, pos, n, price uint32) (res uproto.DBAuctionOpenRes) {
		t.Helper()
		rpc(uproto.TypeDBAuctionOpen, &uproto.DBAuctionOpenReq{Roleid: alice, Vdata: uproto.VitalRoleData{Bag: b},
			AuctionInfo: uproto.AuctionInfo{Roleid: alice, ItemId: id, ItemPos: pos, Count: n, Price: price, Cost: 100, EndTime: int64(now) + auctionLotSec, AuctionTax: 0.1}}, &res)
		return res
	}
	bid := func(id uint32, aid string, cash int32) (res uproto.DBAuctionBidRes) {
		t.Helper()
		rpc(uproto.TypeDBAuctionBid, &uproto.DBAuctionBidReq{Roleid: bob, AuctionId: id, Vdata: uproto.VitalRoleData{Accountid: []byte(aid), CashTotal: cash}}, &res)
		return res
	}
	stale, poor := bag, bag
	stale.DbSaveCounter, poor.Money = 4, 99
	for i, c := range []struct {
		b    uproto.RoleBag
		id   uint32
		pos  uint32
		n    uint32
		want int32
	}{
		{stale, 700, 0, 1, uproto.ErrDBVerifyFailed},
		{poor, 700, 0, 1, uproto.ErrAuctionMoneyNotEnough},
		{bag, 700, 0, 11, uproto.ErrAuctionItemInvalid},
		{bag, 701, 1, 1, uproto.ErrAuctionItemInvalid},
		{bag, 702, 2, 1, uproto.ErrAuctionItemInvalid},
		{bag, 703, 3, 1, uproto.ErrAuctionItemExpireDate},
		{bag, 704, 4, 1, uproto.ErrSuccess},
	} {
		if res := open(c.b, c.id, c.pos, c.n, 50); res.Retcode != uint32(c.want) {
			t.Errorf("lot %d: %d, want %d", i, res.Retcode, c.want)
		}
	}

	// more than int32 holds was sold for nothing
	res := open(bag, 700, 0, 10, 2_000_000_000)
	if b := bid(res.AuctionDetail.Info.AuctionId, "acc_bob", 1000); b.Retcode != uint32(uproto.ErrAuctionBidNoEnoughMoney) {
		t.Fatalf("a lot for 20 billion: %+v", b)
	}
	res = open(bag, 700, 0, 4, 50)
	id := res.AuctionDetail.Info.AuctionId
	// an account that is not there got it for nothing as well
	if b := bid(id, "acc_nobody", 1000); b.Retcode == 0 {
		t.Fatalf("sold to nobody: %+v", b)
	}
	b := bid(id, "acc_bob", 1000)
	if b.Retcode != 0 || b.BuyerVdata.CashTotal != 800 || b.TotalCash != 180 || b.Tax != 20 {
		t.Fatalf("bid %+v", b)
	}
	var mb uproto.MailBox
	if err := st.ReadTx(func(tx *store.Tx) error {
		raw, _, err := tx.Get("mailbox", uproto.KeyI64(bob))
		if err != nil {
			return err
		}
		return decodeMsg(raw, &mb)
	}); err != nil {
		t.Fatal(err)
	}
	if len(mb.SysMails) != 1 || len(mb.SysMails[0].AttachObjs) != 1 {
		t.Fatalf("mails %+v", mb.SysMails)
	}
	if it := mb.SysMails[0].AttachObjs[0]; it.Id != 700 || it.TotalCount != 4 || it.Proctype != itemBound {
		t.Fatalf("bought %+v", it)
	}
}
