package ctrl

import (
	"bytes"
	"os"
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/handler"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func TestMailAttachAndClaimAllSendVDataEndSync(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")

	const roleID = int64(4097)
	const uclientSID = uint32(2001)
	seedCrossTestPlayer(t, ds.st, []byte("uid_mail1"), roleID, "MailTester", 2)
	loginTestPlayer(t, ds, []byte("uid_mail1"), roleID, uclientSID, ic, oc)

	// 1. Seed 2 system mails with items, money, and exp.
	m1, err := handler.DeliverSystemMail(ds.st, roleID, "GM", "Mail 1", "Body 1", 500, 15, 0, []uproto.RoleItem{
		{Id: 30001, Location: 0, TotalCount: 4, MaxCount: 99, Proctype: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := handler.DeliverSystemMail(ds.st, roleID, "GM", "Mail 2", "Body 2", 300, 5, 0, []uproto.RoleItem{
		{Id: 30002, Location: 0, TotalCount: 2, MaxCount: 10, Proctype: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = ds.st.WriteTx(func(tx *store.Tx) error {
		var mb uproto.MailBox
		raw, _, _ := tx.Get("mailbox", uproto.KeyI64(roleID))
		if err := mb.Decode(gnet.NewReader(raw)); err != nil {
			return err
		}
		mb.SysMails[0].AttachExp = 777
		w := gnet.NewWriter(256)
		mb.Encode(w)
		return tx.Put("mailbox", uproto.KeyI64(roleID), w.Bytes())
	})

	// 2. GS sends 406 GetMailAttach -> Ctrl must send 423 GetExpFromMail + 82 VDataEndSync to GS, and 407 GetMailAttach_Re to Gate.
	_ = ds.line.pc.SendProto(uproto.TypeGetMailAttach, &uproto.GetMailAttach{
		Roleid:     roleID,
		UclientSid: uclientSID,
		MailID:     m1,
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("uid_mail1"),
			Bag: uproto.RoleBag{
				NormalCapacity: 12,
				Money:          1000,
				BindCash:       10,
			},
		},
	})

	expFr := waitCrossProto(t, ds.line, uproto.TypeGetExpFromMail)
	var expMsg uproto.GetExpFromMail
	if err := expMsg.Decode(gnet.NewReader(expFr.payload)); err != nil {
		t.Fatal(err)
	}
	if expMsg.MailId.Roleid != roleID || expMsg.MailId.MailId != m1 || expMsg.Exp != 777 || expMsg.AddCashReputation != 0 {
		t.Fatalf("unexpected GetExpFromMail: %+v", expMsg)
	}

	syncFr := waitCrossProto(t, ds.line, uproto.TypeVDataEndSync)
	var syncMsg uproto.VDataEndSync
	if err := syncMsg.Decode(gnet.NewReader(syncFr.payload)); err != nil {
		t.Fatal(err)
	}
	if syncMsg.Retcode != uproto.ErrSuccess || syncMsg.Roleid != roleID ||
		syncMsg.Vdata.Bag.Money != 1500 || syncMsg.Vdata.Bag.BindCash != 25 ||
		len(syncMsg.Vdata.Bag.NormalBackpack) != 1 || syncMsg.Vdata.Bag.NormalBackpack[0].Id != 30001 {
		t.Fatalf("unexpected VDataEndSync after GetMailAttach: %+v", syncMsg)
	}

	reFr := waitCrossProto(t, ds.gate, uproto.TypeGetMailAttachRe)
	var reMsg uproto.GetMailAttachRe
	if err := reMsg.Decode(gnet.NewReader(reFr.payload)); err != nil {
		t.Fatal(err)
	}
	if reMsg.Retcode != uproto.ErrSuccess || reMsg.MailID != m1 || reMsg.UclientSid != uclientSID {
		t.Fatalf("unexpected GetMailAttachRe: %+v", reMsg)
	}

	// 3. GS sends 426 GGetAllMailAttach -> Ctrl must send 425 GetAllMailAttach_Re + 403 GetMailList_Re to Gate, and 82 VDataEndSync to GS.
	_ = ds.line.pc.SendProto(uproto.TypeGGetAllMailAttach, &uproto.GGetAllMailAttach{
		Roleid:     roleID,
		UclientSid: uclientSID,
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("uid_mail1"),
			Bag: uproto.RoleBag{
				NormalCapacity: 12,
				Money:          1500,
				BindCash:       25,
				NormalBackpack: []uproto.RoleItem{
					{Id: 30001, Location: 0, Pos: 0, TotalCount: 4, MaxCount: 99},
				},
			},
		},
	})

	allReFr := waitCrossProto(t, ds.gate, uproto.TypeGetAllMailAttachRe)
	var allRe uproto.GetAllMailAttachRe
	if err := allRe.Decode(gnet.NewReader(allReFr.payload)); err != nil {
		t.Fatal(err)
	}
	if allRe.Retcode != uproto.ErrSuccess || allRe.Roleid != roleID || len(allRe.MailIDs) != 1 || allRe.MailIDs[0] != m2 {
		t.Fatalf("unexpected GetAllMailAttachRe: %+v", allRe)
	}

	listFr := waitCrossProto(t, ds.gate, uproto.TypeGetMailListRe)
	var listRe uproto.GetMailListRe
	if err := listRe.Decode(gnet.NewReader(listFr.payload)); err != nil {
		t.Fatal(err)
	}
	if listRe.Retcode != uproto.ErrSuccess || len(listRe.MailList) != 2 {
		t.Fatalf("unexpected refreshed GetMailListRe: %+v", listRe)
	}

	allSyncFr := waitCrossProto(t, ds.line, uproto.TypeVDataEndSync)
	var allSync uproto.VDataEndSync
	if err := allSync.Decode(gnet.NewReader(allSyncFr.payload)); err != nil {
		t.Fatal(err)
	}
	if allSync.Retcode != uproto.ErrSuccess || allSync.Vdata.Bag.Money != 1800 || allSync.Vdata.Bag.BindCash != 30 ||
		len(allSync.Vdata.Bag.NormalBackpack) != 1 || allSync.Vdata.Bag.NormalBackpack[0].Id != 30002 || allSync.Vdata.Bag.NormalBackpack[0].Pos != 1 {
		t.Fatalf("unexpected VDataEndSync after GGetAllMailAttach: %+v", allSync)
	}

	// 4. Error case: missing mail ID on 406 must STILL send VDataEndSync so GS never locks.
	_ = ds.line.pc.SendProto(uproto.TypeGetMailAttach, &uproto.GetMailAttach{
		Roleid:     roleID,
		UclientSid: uclientSID,
		MailID:     9999,
		Vdata:      uproto.VitalRoleData{Accountid: []byte("uid_mail1")},
	})
	errSyncFr := waitCrossProto(t, ds.line, uproto.TypeVDataEndSync)
	var errSync uproto.VDataEndSync
	_ = errSync.Decode(gnet.NewReader(errSyncFr.payload))
	if errSync.Retcode != uproto.ErrDBNotFound || errSync.Roleid != roleID {
		t.Fatalf("expected ErrDBNotFound on VDataEndSync for missing mail, got %+v", errSync)
	}
	errReFr := waitCrossProto(t, ds.gate, uproto.TypeGetMailAttachRe)
	var errRe uproto.GetMailAttachRe
	_ = errRe.Decode(gnet.NewReader(errReFr.payload))
	if errRe.Retcode != uproto.ErrDBNotFound {
		t.Fatalf("expected ErrDBNotFound on GetMailAttachRe, got %+v", errRe)
	}

	if u := ds.ctrl.Stats()["unknown_ids"].(map[uint32]uint64); len(u) != 0 {
		t.Fatalf("expected zero unknown_ids, got %v", u)
	}
}

func TestPlayerSendMailUsesSenderNameNotReceiverName(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")

	const aliceID = int64(4097)
	const bobID = int64(8193)
	seedCrossTestPlayer(t, ds.st, []byte("uid_alice"), aliceID, "Alice", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_bob"), bobID, "Bob", 2)
	loginTestPlayer(t, ds, []byte("uid_alice"), aliceID, 2001, ic, oc)
	loginTestPlayer(t, ds, []byte("uid_bob"), bobID, 2002, ic, oc)

	// 1. Alice sends mail to Bob; client places recipient name in msg.Title and leaves SenderName empty.
	_ = ds.line.pc.SendProto(uproto.TypePlayerSendMail, &uproto.PlayerSendMail{
		Roleid:       aliceID,
		UclientSid:   2001,
		Receiver:     bobID,
		Title:        uproto.EncodeUTF16LE("Bob"),
		Context:      uproto.EncodeUTF16LE("hello bob"),
		ReceiverName: uproto.EncodeUTF16LE("Bob"),
		SenderName:   nil,
	})

	syncFr := waitCrossProto(t, ds.line, uproto.TypeVDataEndSync)
	var syncMsg uproto.VDataEndSync
	if err := syncMsg.Decode(gnet.NewReader(syncFr.payload)); err != nil {
		t.Fatal(err)
	}
	if syncMsg.Retcode != uproto.ErrSuccess || syncMsg.Roleid != aliceID {
		t.Fatalf("unexpected VDataEndSync: %+v", syncMsg)
	}

	reFr := waitCrossProto(t, ds.gate, uproto.TypePlayerSendMailRe)
	var reMsg uproto.PlayerSendMailRe
	if err := reMsg.Decode(gnet.NewReader(reFr.payload)); err != nil {
		t.Fatal(err)
	}
	if reMsg.Retcode != uproto.ErrSuccess || reMsg.Receiver != bobID {
		t.Fatalf("unexpected PlayerSendMailRe: %+v", reMsg)
	}

	// Wait for AnnounceNewMail on Bob's gate, then query GetMailList & GetMail as Bob.
	annFr := waitCrossProto(t, ds.gate, uproto.TypeAnnounceNewMail)
	var ann uproto.AnnounceNewMail
	if err := ann.Decode(gnet.NewReader(annFr.payload)); err != nil || ann.Roleid != bobID || len(ann.MailIDs) != 1 {
		t.Fatalf("unexpected AnnounceNewMail: err=%v msg=%+v", err, ann)
	}

	_ = ds.gate.pc.SendProto(uproto.TypeGetMailList, &uproto.GetMailList{
		Roleid:     bobID,
		UclientSid: 2002,
	})
	mlFr := waitCrossProto(t, ds.gate, uproto.TypeGetMailListRe)
	var mlRe uproto.GetMailListRe
	if err := mlRe.Decode(gnet.NewReader(mlFr.payload)); err != nil || len(mlRe.MailList) != 1 {
		t.Fatalf("unexpected GetMailListRe: err=%v msg=%+v", err, mlRe)
	}
	aliceName := uproto.EncodeUTF16LE("Alice")
	hdr := mlRe.MailList[0]
	if hdr.Sender != aliceID || hdr.SendTime <= 1_000_000_000 || hdr.Receiver != int64(hdr.SendTime) ||
		!bytes.Equal(hdr.SenderName, aliceName) || !bytes.Equal(hdr.Title, aliceName) {
		t.Fatalf("sender/receiver timestamp or name mismatch in MailHeader: sender=%d sendTime=%d recv=%d title=%x senderName=%x want=%x",
			hdr.Sender, hdr.SendTime, hdr.Receiver, hdr.Title, hdr.SenderName, aliceName)
	}

	_ = ds.gate.pc.SendProto(uproto.TypeGetMail, &uproto.GetMail{
		Roleid:     bobID,
		UclientSid: 2002,
		MailID:     hdr.Id,
	})
	gmFr := waitCrossProto(t, ds.gate, uproto.TypeGetMailRe)
	var gmRe uproto.GetMailRe
	if err := gmRe.Decode(gnet.NewReader(gmFr.payload)); err != nil || gmRe.Retcode != uproto.ErrSuccess {
		t.Fatalf("unexpected GetMailRe: err=%v msg=%+v", err, gmRe)
	}
	if !bytes.Equal(gmRe.Mail.Context, uproto.EncodeUTF16LE("hello bob")) ||
		!bytes.Equal(gmRe.Mail.Header.SenderName, aliceName) ||
		!bytes.Equal(gmRe.Mail.Header.Title, aliceName) ||
		gmRe.Mail.Header.Receiver < int64(hdr.SendTime) {
		t.Fatalf("unexpected GetMailRe content/names/receiver: %+v", gmRe.Mail)
	}

	// 2. Alice cannot send mail to self -> must return 0x12f and release VDataEndSync.
	_ = ds.line.pc.SendProto(uproto.TypePlayerSendMail, &uproto.PlayerSendMail{
		Roleid:       aliceID,
		UclientSid:   2001,
		Receiver:     aliceID,
		Title:        aliceName,
		Context:      uproto.EncodeUTF16LE("self"),
		ReceiverName: aliceName,
	})
	selfSyncFr := waitCrossProto(t, ds.line, uproto.TypeVDataEndSync)
	var selfSync uproto.VDataEndSync
	_ = selfSync.Decode(gnet.NewReader(selfSyncFr.payload))
	if selfSync.Retcode != 0x12f {
		t.Fatalf("expected 0x12f VDataEndSync for self mail, got %d", selfSync.Retcode)
	}
	selfReFr := waitCrossProto(t, ds.gate, uproto.TypePlayerSendMailRe)
	var selfRe uproto.PlayerSendMailRe
	_ = selfRe.Decode(gnet.NewReader(selfReFr.payload))
	if selfRe.Retcode != 0x12f {
		t.Fatalf("expected 0x12f PlayerSendMailRe for self mail, got %d", selfRe.Retcode)
	}
}

// TestSystemMailAttr: a gs line sends its mails without the attachment bits;
// the client offers "take" only by them.
func TestSystemMailAttr(t *testing.T) {
	item := []uproto.RoleItem{{Id: 5, TotalCount: 1}}
	for i, c := range []struct {
		m    uproto.SystemSendMail
		want uint8
	}{
		{uproto.SystemSendMail{}, 0x01},
		{uproto.SystemSendMail{Mail: uproto.Mail{AttachObjs: item}}, 0x03},
		{uproto.SystemSendMail{Mail: uproto.Mail{AttachMoney: 1, AttachBindCash: 2, AttachExp: 3}}, 0x1d},
		{uproto.SystemSendMail{Mail: uproto.Mail{AttachCash: 4}}, 0x01},
		{uproto.SystemSendMail{Mail: uproto.Mail{AttachCash: 4}, ForceAttachCash: 1}, 0x21},
		{uproto.SystemSendMail{Mail: uproto.Mail{Header: uproto.MailHeader{Attribute: 0x40}, AttachExp: 58<<32 | 10}}, 0x01},
	} {
		if got := systemMailAttr(&c.m); got != c.want {
			t.Errorf("%d: %#x, want %#x", i, got, c.want)
		}
	}
}

// TestPlayerSendMailItem: the item goes from the bag the line sent into the
// mail; the line gets the changed slot, the client the count and the place.
func TestPlayerSendMailItem(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")
	const aliceID, bobID = int64(4097), int64(8193)
	seedCrossTestPlayer(t, ds.st, []byte("uid_alice"), aliceID, "Alice", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_bob"), bobID, "Bob", 2)
	loginTestPlayer(t, ds, []byte("uid_alice"), aliceID, 2001, ic, oc)

	msg := uproto.PlayerSendMail{Roleid: aliceID, UclientSid: 2001, Receiver: -1, ReceiverName: uproto.EncodeUTF16LE("Bob"),
		Context: uproto.EncodeUTF16LE("a gift"), AttachObjPos: 2, AttachObjNum: 3}
	bag := uproto.RoleBag{NormalCapacity: 48, Money: 1000, DbSaveCounter: 100,
		NormalBackpack: []uproto.RoleItem{{Id: 30001, Pos: 2, TotalCount: 3, MaxCount: 99}}}
	vd := uproto.VitalRoleData{Accountid: []byte("uid_alice"), Bag: bag}
	w := gnet.NewWriter(256)
	vd.Encode(w)
	msg.Vdata = w.Bytes()
	answer := func(code int32) (sync uproto.VDataEndSync) {
		t.Helper()
		if err := sync.Decode(gnet.NewReader(waitCrossProto(t, ds.line, uproto.TypeVDataEndSync).payload)); err != nil || sync.Retcode != code || sync.Roleid != aliceID {
			t.Fatalf("VDataEndSync %v %+v, want %d", err, sync, code)
		}
		var re uproto.PlayerSendMailRe
		if err := re.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypePlayerSendMailRe).payload)); err != nil ||
			re.Retcode != code || re.AttachObjNum != 3 || re.AttachObjPos != 2 {
			t.Fatalf("PlayerSendMailRe %v %+v, want %d", err, re, code)
		}
		return sync
	}
	_ = ds.line.pc.SendProto(uproto.TypePlayerSendMail, &msg)
	d := answer(uproto.ErrSuccess).Vdata.Bag
	if d.Money != 1000 || len(d.NormalBackpack) != 1 || d.NormalBackpack[0].Pos != 2 || d.NormalBackpack[0].TotalCount != 0 {
		t.Fatalf("delta %+v", d)
	}
	var mb uproto.MailBox
	if err := ds.st.ReadTx(func(tx *store.Tx) error {
		raw, _, err := tx.Get("mailbox", uproto.KeyI64(bobID))
		if err != nil {
			return err
		}
		return mb.Decode(gnet.NewReader(raw))
	}); err != nil {
		t.Fatal(err)
	}
	if len(mb.Mails) != 1 || mb.Mails[0].Header.Attribute != 0x03 || len(mb.Mails[0].AttachObjs) != 1 || mb.Mails[0].AttachObjs[0].Id != 30001 {
		t.Fatalf("mails %+v", mb.Mails)
	}

	// straight from the gate there is no bag to take it from
	msg.Vdata = nil
	_ = ds.gate.pc.SendProto(uproto.TypePlayerSendMail, &msg)
	var re uproto.PlayerSendMailRe
	if err := re.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypePlayerSendMailRe).payload)); err != nil || re.Retcode != uproto.ErrDBVerifyFailed {
		t.Fatalf("from the gate: %v %+v", err, re)
	}
	// up to level 4 only text
	ds.ctrl.roles.mu.Lock()
	for _, o := range ds.ctrl.roles.online {
		o.Level = 4
	}
	ds.ctrl.roles.mu.Unlock()
	msg.Vdata = w.Bytes()
	_ = ds.line.pc.SendProto(uproto.TypePlayerSendMail, &msg)
	answer(0x1af)
}

func TestMailCostRealData(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{ext: newExtManagers(nil)}
	s.setElements(el)
	if c := newPostOffice(s).mailCost(); c != 100 {
		t.Fatalf("a mail costs %d", c)
	}
}

func TestPlayerSendMailNonFriendLimit(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")

	const aliceID, bobID = int64(4201), int64(4202)
	const uclientSID = uint32(2201)
	seedCrossTestPlayer(t, ds.st, []byte("uid_a20"), aliceID, "Alice", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_b20"), bobID, "Bob", 2)
	loginTestPlayer(t, ds, []byte("uid_a20"), aliceID, uclientSID, ic, oc)

	longText := uproto.EncodeUTF16LE("123456789012345678901") // 21 chars = 42 bytes
	sendMail := func() int32 {
		_ = ds.line.pc.SendProto(uproto.TypePlayerSendMail, &uproto.PlayerSendMail{
			Roleid:       aliceID,
			UclientSid:   uclientSID,
			Receiver:     bobID,
			Context:      longText,
			ReceiverName: uproto.EncodeUTF16LE("Bob"),
		})
		_ = waitCrossProto(t, ds.line, uproto.TypeVDataEndSync)
		var re uproto.PlayerSendMailRe
		_ = re.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypePlayerSendMailRe).payload))
		return re.Retcode
	}

	if code := sendMail(); code != 0x2b {
		t.Fatalf("non-friend >20 chars: got %#x, want 0x2b", code)
	}

	ds.ctrl.roles.UpdateFriends(aliceID, func(fl *uproto.FriendList) {
		fl.Friends = append(fl.Friends, uproto.FriendInfo{Roleid: bobID, Name: uproto.EncodeUTF16LE("Bob")})
	})
	if code := sendMail(); code != uproto.ErrSuccess {
		t.Fatalf("friend >20 chars: got %#x, want 0", code)
	}
}

func TestPlayerSendMailWordFilter(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")

	const aliceID, bobID = int64(4301), int64(4302)
	const uclientSID = uint32(2301)
	seedCrossTestPlayer(t, ds.st, []byte("uid_awf"), aliceID, "Alice", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_bwf"), bobID, "Bob", 2)
	loginTestPlayer(t, ds, []byte("uid_awf"), aliceID, uclientSID, ic, oc)
	ds.ctrl.postOffice.SetBadWords([]string{"badword", "spam"})

	send := func(title, body string) int32 {
		_ = ds.line.pc.SendProto(uproto.TypePlayerSendMail, &uproto.PlayerSendMail{
			Roleid:       aliceID,
			UclientSid:   uclientSID,
			Receiver:     bobID,
			Title:        uproto.EncodeUTF16LE(title),
			Context:      uproto.EncodeUTF16LE(body),
			ReceiverName: uproto.EncodeUTF16LE("Bob"),
		})
		_ = waitCrossProto(t, ds.line, uproto.TypeVDataEndSync)
		var re uproto.PlayerSendMailRe
		_ = re.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypePlayerSendMailRe).payload))
		return re.Retcode
	}

	if code := send("hi", "has BadWord"); code != errMailBadWord {
		t.Fatalf("bad body: got %#x, want %#x", code, errMailBadWord)
	}
	if code := send("SPAM title", "clean"); code != errMailBadWord {
		t.Fatalf("bad title: got %#x, want %#x", code, errMailBadWord)
	}
	if code := send("hi", "clean message"); code != uproto.ErrSuccess {
		t.Fatalf("clean mail: got %#x, want 0", code)
	}
}
