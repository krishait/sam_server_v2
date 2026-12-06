package handler

import (
	"bytes"
	"path/filepath"
	"testing"

	"samnet/internal/config"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func openMailTestHandler(t *testing.T) (*store.Store, *Handler, *fakeSession) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	seedRoleForWaveB(t, st, 100001, "acc_mail", "Mailer")
	cfg := config.Default()
	cfg.LocalID = 3
	return st, New(cfg, st), &fakeSession{id: 1}
}

func TestDBGetMailAttachItemsCurrencyAndDelta(t *testing.T) {
	st, h, sess := openMailTestHandler(t)

	items := []uproto.RoleItem{
		{Id: 9001, Location: 0, TotalCount: 5, MallCount: 2, MaxCount: 99, Proctype: 0, Data: []byte{1, 2}},
		{Id: 9002, Location: 0, TotalCount: 1, MaxCount: 1, Proctype: 16},
		{Id: 9003, Location: 1, TotalCount: 1, MaxCount: 1, Proctype: 0},
	}
	mailID, err := DeliverSystemMail(st, 100001, "Admin", "Reward", "Enjoy", 500, 25, 40, items)
	if err != nil {
		t.Fatal(err)
	}
	// Inject AttachExp directly so GetExpFromMail triggers too.
	_ = st.WriteTx(func(tx *store.Tx) error {
		var mb uproto.MailBox
		raw, _, _ := tx.Get("mailbox", uproto.KeyI64(100001))
		_ = decodeMsg(raw, &mb)
		mb.SysMails[0].AttachExp = 12345
		mb.SysMails[0].Header.Attribute |= mailAttrAttachExp
		return tx.Put("mailbox", uproto.KeyI64(100001), encodeMsg(&mb))
	})

	reqBag := uproto.RoleBag{
		NormalCapacity:  6,
		EquipCapacity:   4,
		ServantCapacity: 4,
		Money:           1000,
		BindCash:        10,
		NormalBackpack: []uproto.RoleItem{
			// Existing stackable at pos=0 -> should stack 9001 here (+5 => TotalCount=15, MallCount=3)
			{Id: 9001, Location: 0, Pos: 0, TotalCount: 10, MallCount: 1, MaxCount: 99, Proctype: 0, Data: []byte{1, 2}},
			// Unrelated item at pos=1 -> MUST NOT appear in delta Vdata!
			{Id: 8888, Location: 0, Pos: 1, TotalCount: 3, MaxCount: 10, Proctype: 0},
		},
	}

	rawRes, err := h.HandleRPC(sess, uproto.TypeDBGetMailAttach, 10, encodeMsg(&uproto.DBGetMailAttachReq{
		MailId: uproto.MailID{Roleid: 100001, MailId: mailID},
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("acc_mail"),
			Bag:       reqBag,
		},
		RoleLevel: 30,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var res uproto.DBGetMailAttachRes
	if err := decodeMsg(rawRes, &res); err != nil {
		t.Fatal(err)
	}
	if res.Retcode != uproto.ErrSuccess {
		t.Fatalf("expected ErrSuccess, got %d", res.Retcode)
	}
	if res.Exp != 12345 {
		t.Fatalf("expected Exp=12345, got %d", res.Exp)
	}
	if res.Vdata.Bag.Money != 1500 || res.Vdata.Bag.BindCash != 35 || res.Vdata.CashTotal != 40 {
		t.Fatalf("unexpected currencies in delta Vdata: money=%d bind=%d cash=%d",
			res.Vdata.Bag.Money, res.Vdata.Bag.BindCash, res.Vdata.CashTotal)
	}
	if len(res.Vdata.Bag.NormalBackpack) != 2 {
		t.Fatalf("expected ONLY 2 delta normal items (8888 untouched must be excluded), got %+v", res.Vdata.Bag.NormalBackpack)
	}
	for _, it := range res.Vdata.Bag.NormalBackpack {
		if it.Id == 8888 {
			t.Fatalf("untouched item 8888 leaked into delta Vdata: %+v", it)
		}
		if it.Id == 9001 && (it.Pos != 0 || it.TotalCount != 15 || it.MallCount != 3) {
			t.Fatalf("unexpected stacked delta item 9001: %+v", it)
		}
		if it.Id == 9002 && (it.Pos != 2 || it.TotalCount != 1) {
			t.Fatalf("expected item 9002 in first free pos=2, got %+v", it)
		}
	}
	if len(res.Vdata.Bag.EquipBackpack) != 1 || res.Vdata.Bag.EquipBackpack[0].Id != 9003 || res.Vdata.Bag.EquipBackpack[0].Pos != 0 {
		t.Fatalf("unexpected EquipBackpack delta: %+v", res.Vdata.Bag.EquipBackpack)
	}

	// Verify DB "bag" persisted ALL items including untouched 8888 + new items + currencies
	var savedBag uproto.RoleBag
	var savedMB uproto.MailBox
	_ = st.ReadTx(func(tx *store.Tx) error {
		bRaw, _, _ := tx.Get("bag", uproto.KeyI64(100001))
		_ = decodeMsg(bRaw, &savedBag)
		mRaw, _, _ := tx.Get("mailbox", uproto.KeyI64(100001))
		_ = decodeMsg(mRaw, &savedMB)
		return nil
	})
	if savedBag.Money != 1500 || savedBag.BindCash != 35 || len(savedBag.NormalBackpack) != 3 || len(savedBag.EquipBackpack) != 1 {
		t.Fatalf("unexpected saved bag in DB: money=%d bind=%d norm=%d equip=%d",
			savedBag.Money, savedBag.BindCash, len(savedBag.NormalBackpack), len(savedBag.EquipBackpack))
	}
	if len(savedMB.SysMails) != 1 || len(savedMB.SysMails[0].AttachObjs) != 0 || savedMB.SysMails[0].Header.Attribute&mailAttrAttachAll != 0 {
		t.Fatalf("mail attachments/attribute bits not cleared: %+v", savedMB.SysMails)
	}
}

func TestDBGetMailAttachBagFullAtomicRollback(t *testing.T) {
	st, h, sess := openMailTestHandler(t)

	items := []uproto.RoleItem{
		{Id: 9101, Location: 0, TotalCount: 1, MaxCount: 1},
	}
	mailID, err := DeliverSystemMail(st, 100001, "Admin", "Full", "No room", 200, 0, 0, items)
	if err != nil {
		t.Fatal(err)
	}

	rawRes, err := h.HandleRPC(sess, uproto.TypeDBGetMailAttach, 11, encodeMsg(&uproto.DBGetMailAttachReq{
		MailId: uproto.MailID{Roleid: 100001, MailId: mailID},
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("acc_mail"),
			Bag: uproto.RoleBag{
				NormalCapacity: 1,
				Money:          1000,
				NormalBackpack: []uproto.RoleItem{
					{Id: 7777, Location: 0, Pos: 0, TotalCount: 1, MaxCount: 1},
				},
			},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var res uproto.DBGetMailAttachRes
	_ = decodeMsg(rawRes, &res)
	if res.Retcode != errMailBagFullNormal {
		t.Fatalf("expected bag full (%d), got %d", errMailBagFullNormal, res.Retcode)
	}
	if res.Vdata.Bag.Money != 1000 || len(res.Vdata.Bag.NormalBackpack) != 0 {
		t.Fatalf("expected untouched delta on bag full, got %+v", res.Vdata.Bag)
	}
	var savedMB uproto.MailBox
	_ = st.ReadTx(func(tx *store.Tx) error {
		mRaw, _, _ := tx.Get("mailbox", uproto.KeyI64(100001))
		return decodeMsg(mRaw, &savedMB)
	})
	if len(savedMB.SysMails[0].AttachObjs) != 1 || savedMB.SysMails[0].AttachMoney != 200 {
		t.Fatalf("mail attachments must remain intact when bag is full: %+v", savedMB.SysMails[0])
	}

	// Equip bag full -> errMailBagFullEquip (0x134 = 308)
	equipMailID, _ := DeliverSystemMail(st, 100001, "Admin", "FullEquip", "No room", 0, 0, 0, []uproto.RoleItem{
		{Id: 9102, Location: 1, TotalCount: 1, MaxCount: 1},
	})
	rawEquipRes, err := h.HandleRPC(sess, uproto.TypeDBGetMailAttach, 12, encodeMsg(&uproto.DBGetMailAttachReq{
		MailId: uproto.MailID{Roleid: 100001, MailId: equipMailID},
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("acc_mail"),
			Bag: uproto.RoleBag{
				NormalCapacity: 10,
				EquipCapacity:  1,
				EquipBackpack: []uproto.RoleItem{
					{Id: 7778, Location: 1, Pos: 0, TotalCount: 1, MaxCount: 1},
				},
			},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var equipRes uproto.DBGetMailAttachRes
	_ = decodeMsg(rawEquipRes, &equipRes)
	if equipRes.Retcode != errMailBagFullEquip {
		t.Fatalf("expected equip bag full (%d), got %d", errMailBagFullEquip, equipRes.Retcode)
	}

	// Servant bag full -> errMailBagFullServant (0x135 = 309)
	servMailID, _ := DeliverSystemMail(st, 100001, "Admin", "FullServant", "No room", 0, 0, 0, []uproto.RoleItem{
		{Id: 9103, Location: 2, TotalCount: 1, MaxCount: 1},
	})
	rawServRes, err := h.HandleRPC(sess, uproto.TypeDBGetMailAttach, 13, encodeMsg(&uproto.DBGetMailAttachReq{
		MailId: uproto.MailID{Roleid: 100001, MailId: servMailID},
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("acc_mail"),
			Bag: uproto.RoleBag{
				NormalCapacity:  10,
				EquipCapacity:   10,
				ServantCapacity: 1,
				ServantBackpack: []uproto.RoleItem{
					{Id: 7779, Location: 2, Pos: 0, TotalCount: 1, MaxCount: 1},
				},
			},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var servRes uproto.DBGetMailAttachRes
	_ = decodeMsg(rawServRes, &servRes)
	if servRes.Retcode != errMailBagFullServant {
		t.Fatalf("expected servant bag full (%d), got %d", errMailBagFullServant, servRes.Retcode)
	}
}

func TestDBGetAllMailAttachDedupDeltaAndPartialBagFull(t *testing.T) {
	st, h, sess := openMailTestHandler(t)

	// 2 stackable mails + 1 mail requiring a second empty slot while capacity=1
	m1, _ := DeliverSystemMail(st, 100001, "S1", "M1", "B1", 100, 5, 0, []uproto.RoleItem{
		{Id: 5001, Location: 0, TotalCount: 2, MaxCount: 10, Data: []byte{9}},
	})
	m2, _ := DeliverSystemMail(st, 100001, "S2", "M2", "B2", 150, 0, 10, []uproto.RoleItem{
		{Id: 5001, Location: 0, TotalCount: 3, MaxCount: 10, Data: []byte{9}},
	})
	m3, _ := DeliverSystemMail(st, 100001, "S3", "M3", "B3", 999, 0, 0, []uproto.RoleItem{
		{Id: 5002, Location: 0, TotalCount: 1, MaxCount: 1},
	})

	rawRes, err := h.HandleRPC(sess, uproto.TypeDBGetAllMailAttach, 12, encodeMsg(&uproto.DBGetAllMailAttachReq{
		Roleid: 100001,
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("acc_mail"),
			Bag: uproto.RoleBag{
				NormalCapacity: 1,
				Money:          1000,
			},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var res uproto.DBGetAllMailAttachRes
	_ = decodeMsg(rawRes, &res)
	if res.Retcode != errMailBagFullNormal {
		t.Fatalf("expected partial retcode %d, got %d", errMailBagFullNormal, res.Retcode)
	}
	if len(res.MailIds) != 2 || res.MailIds[0] != m1 || res.MailIds[1] != m2 {
		t.Fatalf("expected claimed [%d, %d], got %v", m1, m2, res.MailIds)
	}
	if res.Vdata.Bag.Money != 1250 || res.Vdata.Bag.BindCash != 5 || res.Vdata.CashTotal != 10 {
		t.Fatalf("unexpected currency totals: money=%d bind=%d cash=%d",
			res.Vdata.Bag.Money, res.Vdata.Bag.BindCash, res.Vdata.CashTotal)
	}
	// Both M1 and M2 stacked into slot pos=0, so delta must contain ONLY ONE deduplicated item with TotalCount=5!
	if len(res.Vdata.Bag.NormalBackpack) != 1 || res.Vdata.Bag.NormalBackpack[0].TotalCount != 5 || !bytes.Equal(res.Vdata.Bag.NormalBackpack[0].Data, []byte{9}) {
		t.Fatalf("expected single deduplicated delta stack of 5, got %+v", res.Vdata.Bag.NormalBackpack)
	}

	var savedMB uproto.MailBox
	_ = st.ReadTx(func(tx *store.Tx) error {
		mRaw, _, _ := tx.Get("mailbox", uproto.KeyI64(100001))
		return decodeMsg(mRaw, &savedMB)
	})
	if len(savedMB.SysMails) != 3 || savedMB.SysMails[2].Header.Id != m3 || len(savedMB.SysMails[2].AttachObjs) != 1 || savedMB.SysMails[2].AttachMoney != 999 {
		t.Fatalf("m3 must retain its unclaimed attachments when bag fills up: %+v", savedMB.SysMails)
	}
}

func TestMailHeaderReceiverTimestampLifecycle(t *testing.T) {
	st, h, sess := openMailTestHandler(t)
	seedRoleForWaveB(t, st, 100002, "acc_recv", "RecvRole")

	// 1. Player mail via DBSendMail sets Header.Receiver = int64(SendTime), never receiver role ID.
	smBytes, err := h.HandleRPC(sess, uproto.TypeDBSendMail, 21, encodeMsg(&uproto.DBSendMailReq{
		Mail: uproto.Mail{
			Header: uproto.MailHeader{
				Sender:    100001,
				Receiver:  100002,
				Attribute: mailAttrUnread,
			},
			Context: uproto.EncodeUTF16LE("hi"),
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var smRes uproto.DBSendMailRes
	_ = decodeMsg(smBytes, &smRes)
	if smRes.Retcode != uproto.ErrSuccess || smRes.ReceiverRoleid != 100002 {
		t.Fatalf("DBSendMail failed: %+v", smRes)
	}

	// 2. DeliverSystemMail also stores Unix receive time (not now + 30d).
	sysID, err := DeliverSystemMail(st, 100002, "GM", "Sys", "Body", 100, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}

	// 3. Seed an old malformed mail with Receiver == 100002 (small role ID) to verify GetMailList repair.
	_ = st.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(100002)
		raw, _, _ := tx.Get("mailbox", key)
		var mb uproto.MailBox
		_ = decodeMsg(raw, &mb)
		mb.Mails = append(mb.Mails, uproto.Mail{
			Header: uproto.MailHeader{
				Id:        77,
				Sender:    100001,
				Receiver:  100002, // legacy bug: roleID instead of timestamp
				SendTime:  1_796_550_000,
				Attribute: 0,
			},
		})
		return tx.Put("mailbox", key, encodeMsg(&mb))
	})

	mlBytes, _ := h.HandleRPC(sess, uproto.TypeDBGetMailList, 22, encodeMsg(&uproto.RoleId{Id: 100002}))
	var mlRes uproto.DBGetMailListRes
	_ = decodeMsg(mlBytes, &mlRes)
	if mlRes.Retcode != uproto.ErrSuccess || len(mlRes.MailList) != 3 {
		t.Fatalf("expected 3 mails, got %+v", mlRes)
	}
	for _, hdr := range mlRes.MailList {
		if hdr.Id == 77 {
			if hdr.Receiver != 1_796_550_000 {
				t.Fatalf("expected normalized Receiver=1796550000 for legacy mail 77, got %d", hdr.Receiver)
			}
			continue
		}
		if hdr.Receiver != int64(hdr.SendTime) || hdr.Receiver < 1_000_000_000 {
			t.Fatalf("expected Receiver == SendTime (>=1e9), got mail id=%d recv=%d sendTime=%d",
				hdr.Id, hdr.Receiver, hdr.SendTime)
		}
	}

	// 4. DBGetMail updates Receiver to read timestamp when clearing unread bit.
	gmBytes, _ := h.HandleRPC(sess, uproto.TypeDBGetMail, 23, encodeMsg(&uproto.MailID{Roleid: 100002, MailId: smRes.MailId}))
	var gmRes uproto.DBGetMailRes
	_ = decodeMsg(gmBytes, &gmRes)
	if gmRes.Retcode != uint8(uproto.ErrSuccess) || gmRes.Mail.Header.Receiver < int64(gmRes.Mail.Header.SendTime) {
		t.Fatalf("DBGetMail unexpected receiver timestamp: %+v", gmRes)
	}

	// 5. DBGetMailAttach sets NewReceiver >= SendTime.
	attBytes, _ := h.HandleRPC(sess, uproto.TypeDBGetMailAttach, 24, encodeMsg(&uproto.DBGetMailAttachReq{
		MailId: uproto.MailID{Roleid: 100002, MailId: sysID},
	}))
	var attRes uproto.DBGetMailAttachRes
	_ = decodeMsg(attBytes, &attRes)
	if attRes.Retcode != uproto.ErrSuccess || attRes.NewReceiver < 1_000_000_000 {
		t.Fatalf("expected valid NewReceiver timestamp, got %+v", attRes)
	}
}

func TestDBGetMailAttachZeroMaxCountUsesSingleSlot(t *testing.T) {
	st, h, sess := openMailTestHandler(t)

	mailID, err := DeliverSystemMail(st, 100001, "GM", "Medal", "Legacy MaxCount=0", 0, 0, 0, []uproto.RoleItem{
		{Id: 3791, Location: 1, Pos: 0, TotalCount: 99, MaxCount: 0, Proctype: 0x20000010},
	})
	if err != nil {
		t.Fatal(err)
	}

	rawRes, err := h.HandleRPC(sess, uproto.TypeDBGetMailAttach, 30, encodeMsg(&uproto.DBGetMailAttachReq{
		MailId: uproto.MailID{Roleid: 100001, MailId: mailID},
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("acc_mail"),
			Bag: uproto.RoleBag{
				NormalCapacity: 10,
				EquipCapacity:  2,
			},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var res uproto.DBGetMailAttachRes
	if err := decodeMsg(rawRes, &res); err != nil {
		t.Fatal(err)
	}
	if res.Retcode != uproto.ErrSuccess {
		t.Fatalf("expected ErrSuccess, got %d", res.Retcode)
	}
	if len(res.Vdata.Bag.EquipBackpack) != 1 ||
		res.Vdata.Bag.EquipBackpack[0].Id != 3791 ||
		res.Vdata.Bag.EquipBackpack[0].TotalCount != 99 ||
		res.Vdata.Bag.EquipBackpack[0].Pos != 0 {
		t.Fatalf("expected single equip slot with TotalCount=99, got %+v", res.Vdata.Bag.EquipBackpack)
	}
}
