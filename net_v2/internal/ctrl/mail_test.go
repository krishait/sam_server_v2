package ctrl

import (
	"testing"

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
	if expMsg.MailId.Roleid != roleID || expMsg.MailId.MailId != m1 || expMsg.Exp != 777 {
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
