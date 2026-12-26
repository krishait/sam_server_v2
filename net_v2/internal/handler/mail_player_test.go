package handler

import (
	"bytes"
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func TestPlayerMailWithItem(t *testing.T) {
	const alice, bob = int64(100001), int64(100002)
	st, h, sess := openMailTestHandler(t)
	seedRoleForWaveB(t, st, bob, "acc_bob", "Bob")
	bag := uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48, Money: 250, BindCash: 7, DbSaveCounter: 5,
		NormalBackpack: []uproto.RoleItem{
			{Id: 700, Pos: 3, TotalCount: 10, MallCount: 4, MaxCount: 99, Data: []byte{1, 2}},
			{Id: 701, Pos: 4, TotalCount: 1, MaxCount: 1, Proctype: itemBound},
			{Id: 702, Pos: 5, TotalCount: 2, MaxCount: 9, Proctype: itemNoSplitProct},
		},
		EquipBackpack: []uproto.RoleItem{{Id: 900, Pos: 0, TotalCount: 1, MaxCount: 1, Data: []byte{9}}}}
	get := func(tbl string, role int64, v interface{ Decode(*gnet.Reader) error }) {
		t.Helper()
		if err := st.ReadTx(func(tx *store.Tx) error {
			raw, ok, err := tx.Get(tbl, uproto.KeyI64(role))
			if err != nil || !ok {
				return err
			}
			return decodeMsg(raw, v)
		}); err != nil {
			t.Fatal(err)
		}
	}
	put := func(tbl string, role int64, v interface{ Encode(*gnet.Writer) }) {
		t.Helper()
		if err := st.WriteTx(func(tx *store.Tx) error { return tx.Put(tbl, uproto.KeyI64(role), encodeMsg(v)) }); err != nil {
			t.Fatal(err)
		}
	}
	put("bag", alice, &bag)
	send := func(b uproto.RoleBag, loc, pos, n int32) (res uproto.DBSendMailRes) {
		t.Helper()
		m := uproto.Mail{Header: uproto.MailHeader{Sender: alice, Attribute: mailAttrUnread}, Context: uproto.EncodeUTF16LE("hi")}
		if n != 0 {
			m.Header.Attribute |= mailAttrAttachObj
			m.AttachObjs = []uproto.RoleItem{{Location: loc, Pos: pos, TotalCount: n}}
		}
		raw, err := h.HandleRPC(sess, uproto.TypeDBSendMail, 1, encodeMsg(&uproto.DBSendMailReq{Mail: m,
			ReceiverName: uproto.EncodeUTF16LE("Bob"), Vdata: uproto.VitalRoleData{Bag: b}, Cost: 100}))
		if err != nil || decodeMsg(raw, &res) != nil {
			t.Fatal(err)
		}
		return res
	}

	// refusals change nothing
	stale, poor := bag, bag
	stale.DbSaveCounter, poor.Money = 4, 99
	for i, c := range []struct {
		b           uproto.RoleBag
		loc, pos, n int32
		want        int32
	}{
		{stale, 0, 3, 1, uproto.ErrDBVerifyFailed},
		{poor, 0, 3, 1, uproto.ErrDBVerifyFailed},
		{poor, 0, 0, 0, uproto.ErrDBVerifyFailed}, // the fee of a mail without an item
		{bag, 0, 9, 1, uproto.ErrDBVerifyFailed},  // nothing there
		{bag, 3, 3, 1, uproto.ErrDBVerifyFailed},  // no such bag
		{bag, 0, 3, 11, uproto.ErrDBVerifyFailed},
		{bag, 0, 3, -1, uproto.ErrDBVerifyFailed},
		{bag, 0, 4, 1, errMailItemBound},
		{bag, 0, 5, 1, errMailItemBound}, // not a part of the pile
	} {
		if res := send(c.b, c.loc, c.pos, c.n); res.Retcode != c.want || len(res.Vdata.Bag.NormalBackpack) != 0 {
			t.Fatalf("%d: %+v, want %d", i, res, c.want)
		}
	}
	var now uproto.RoleBag
	get("bag", alice, &now)
	if !bytes.Equal(encodeMsg(&now), encodeMsg(&bag)) {
		t.Fatalf("a refused mail changed the bag: %+v", now)
	}
	var mb uproto.MailBox
	get("mailbox", bob, &mb)
	if len(mb.Mails) != 0 {
		t.Fatalf("a refused mail was delivered: %+v", mb.Mails)
	}

	// a part of a pile
	res := send(bag, 0, 3, 7)
	d := res.Vdata.Bag
	if res.Retcode != 0 || res.ReceiverRoleid != bob || d.Money != 150 || d.BindCash != 7 || len(d.NormalBackpack) != 1 ||
		d.NormalBackpack[0].Pos != 3 || d.NormalBackpack[0].TotalCount != 3 || d.NormalBackpack[0].MallCount != 0 {
		t.Fatalf("part: %+v", res)
	}
	now = uproto.RoleBag{}
	get("bag", alice, &now)
	if now.Money != 150 || len(now.NormalBackpack) != 3 || now.NormalBackpack[0].TotalCount != 3 {
		t.Fatalf("stored bag %+v", now)
	}
	// a whole piece of gear: the slot is empty
	res = send(now, 1, 0, 1)
	if res.Retcode != 0 || res.Vdata.Bag.Money != 50 || len(res.Vdata.Bag.EquipBackpack) != 1 || res.Vdata.Bag.EquipBackpack[0].TotalCount != 0 {
		t.Fatalf("whole: %+v", res)
	}
	now = uproto.RoleBag{}
	get("bag", alice, &now)
	if now.Money != 50 || len(now.EquipBackpack) != 0 {
		t.Fatalf("stored bag %+v", now)
	}
	mb = uproto.MailBox{}
	get("mailbox", bob, &mb)
	if len(mb.Mails) != 2 {
		t.Fatalf("%d mails", len(mb.Mails))
	}
	a, b := mb.Mails[0].AttachObjs, mb.Mails[1].AttachObjs
	if len(a) != 1 || a[0].Id != 700 || a[0].TotalCount != 7 || a[0].MallCount != 4 || a[0].Proctype&itemBound == 0 || !bytes.Equal(a[0].Data, []byte{1, 2}) ||
		len(b) != 1 || b[0].Id != 900 || b[0].Location != 1 || !bytes.Equal(b[0].Data, []byte{9}) || mb.Mails[0].Header.Attribute != mailAttrUnread|mailAttrAttachObj {
		t.Fatalf("items %+v %+v", a, b)
	}

	// Bob takes it
	var bobBag uproto.RoleBag
	get("bag", bob, &bobBag)
	raw, _ := h.HandleRPC(sess, uproto.TypeDBGetMailAttach, 2, encodeMsg(&uproto.DBGetMailAttachReq{
		MailId: uproto.MailID{Roleid: bob, MailId: mb.Mails[1].Header.Id}, Vdata: uproto.VitalRoleData{Bag: bobBag}}))
	var at uproto.DBGetMailAttachRes
	if decodeMsg(raw, &at) != nil || at.Retcode != 0 || len(at.Vdata.Bag.EquipBackpack) != 1 || at.Vdata.Bag.EquipBackpack[0].Id != 900 {
		t.Fatalf("take: %+v", at)
	}

	// a full mailbox, then a blocked sender
	now.Money = 1000
	for len(mb.Mails) < maxPlayerMails {
		mb.Mails = append(mb.Mails, uproto.Mail{Header: uproto.MailHeader{Id: uint16(100 + len(mb.Mails)), Sender: 5}})
	}
	put("mailbox", bob, &mb)
	if res := send(now, 0, 0, 0); res.Retcode != errMailBoxFull {
		t.Fatalf("full: %+v", res)
	}
	put("friends", bob, &uproto.FriendList{Blacklist: []uproto.BlackInfo{{Roleid: alice}}})
	if res := send(now, 0, 0, 0); res.Retcode != errMailBlacklisted {
		t.Fatalf("blocked: %+v", res)
	}

	// receiver inactive (both mailbox and LastLoginTime > 30 days ago) -> 0x130
	oldTs := h.Now() - mailInactiveSecs - 10
	put("friends", bob, &uproto.FriendList{})
	mb.Mails = nil
	mb.Timestamp = int64(oldTs)
	put("mailbox", bob, &mb)
	_ = st.WriteTx(func(tx *store.Tx) error {
		var rb uproto.RoleBase
		raw, _, _ := tx.Get("base", uproto.KeyI64(bob))
		_ = decodeMsg(raw, &rb)
		rb.LastLoginTime = oldTs
		return tx.Put("base", uproto.KeyI64(bob), encodeMsg(&rb))
	})
	if res := send(now, 0, 0, 0); res.Retcode != errMailInactive {
		t.Fatalf("inactive: got %#x, want %#x", res.Retcode, errMailInactive)
	}

	// system mail eviction keeps maxSysMails (99) and drops the oldest SendTime
	var sysMB uproto.MailBox
	for i := 0; i < maxSysMails; i++ {
		sysMB.SysMails = append(sysMB.SysMails, uproto.Mail{
			Header: uproto.MailHeader{Id: uint16(1001 + i), SenderType: 2, SendTime: 2000 + int32(i)},
		})
	}
	sysMB.SysMails[5].Header.SendTime = 100 // oldest
	put("mailbox", bob, &sysMB)
	rawRes, err := h.onDBSendMail(sess, uproto.TypeDBSendMail, encodeMsg(&uproto.DBSendMailReq{
		Mail: uproto.Mail{Header: uproto.MailHeader{Receiver: bob, Sender: 1, SenderType: 2, SendTime: 9000}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var sysRes uproto.DBSendMailRes
	if err := decodeMsg(rawRes, &sysRes); err != nil || sysRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("sysmail: %v %+v", err, sysRes)
	}
	var afterSys uproto.MailBox
	get("mailbox", bob, &afterSys)
	if len(afterSys.SysMails) != maxSysMails {
		t.Fatalf("SysMails len=%d, want %d", len(afterSys.SysMails), maxSysMails)
	}
	for _, sm := range afterSys.SysMails {
		if sm.Header.Id == 1006 {
			t.Fatal("oldest system mail (id 1006, SendTime 100) was not evicted")
		}
	}
}
