package ctrl

import (
	"reflect"
	"testing"
	"time"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

// Tests for net_v2 section 2 (forbid_manager.go, wholeserver_mail.go,
// background_ext.go, admin_ops.go).

func TestForbidAccountTradeBlocksAuctionAndReloads(t *testing.T) {
	ds := startExtTestStack(t)
	// The test login sends PlayerLogin without Accountid; the real gate fills it.
	ds.ctrl.roles.mu.Lock()
	ds.ctrl.roles.online[70001].AccountID = []byte("aidA")
	ds.ctrl.roles.mu.Unlock()
	list, err := ds.ctrl.AdminForbidAccount("aidA", ForbidTrade, 3600, "тест")
	if err != nil || len(list) != 1 {
		t.Fatalf("AdminForbidAccount: %v %+v", err, list)
	}
	if _, err := ds.ctrl.AdminForbidAccount("aidA", ForbidLogin, 7200, ""); err != nil {
		t.Fatal(err)
	}
	// GS asks to open an auction -> refused with 370.
	_ = ds.line.pc.SendProto(uproto.TypeGAuctionOpen, &uproto.GAuctionOpen{
		Roleid: 70001, UclientSid: 11,
		Info: uproto.AuctionInfo{Roleid: 70001, ItemId: 20010, EndTime: 3600, Price: 500, Count: 1},
	})
	fr := waitProtoMatching(t, ds.gate, uproto.TypeAuctionOpenRe, func(b []byte) bool {
		var re uproto.AuctionOpenRe
		return decodeProto(b, &re) == nil && re.Roleid == 70001
	})
	var re uproto.AuctionOpenRe
	_ = decodeProto(fr.payload, &re)
	if re.Retcode != uint32(retcodeForbidTrade) {
		t.Fatalf("auction open retcode = %d, want 370", re.Retcode)
	}
	// DB keeps the full list in Account.Forbid; a reload from DB brings both bans back.
	ds.ctrl.SetAccountForbid("aidA", nil)
	ds.ctrl.LoadForbidsFromDB()
	got := ds.ctrl.accountForbidList([]byte("aidA"))
	if len(got) != 2 {
		t.Fatalf("reloaded bans = %+v", got)
	}
	// Lift the trade ban: one ban left, in DB too.
	if _, err := ds.ctrl.AdminForbidAccount("aidA", ForbidTrade, 0, ""); err != nil {
		t.Fatal(err)
	}
	var acc uproto.Account
	_ = ds.st.ReadTx(func(tx *store.Tx) error {
		raw, _, _ := tx.Get("account", uproto.KeyOctets([]byte("aidA")))
		return decodeProto(raw, &acc)
	})
	if len(acc.Forbid) != 1 || acc.Forbid[0].Type != ForbidLogin {
		t.Fatalf("Account.Forbid = %+v", acc.Forbid)
	}
	if v := ds.ctrl.AdminForbidView(); reflect.ValueOf(v["accounts"]).Len() != 1 {
		t.Fatalf("forbid view = %+v", v)
	}
}

func TestWholeServerMailAllRoles(t *testing.T) {
	ds := startExtTestStack(t)
	m := uproto.Mail{Header: uproto.MailHeader{Title: uproto.EncodeUTF16LE("Подарунок")}, AttachMoney: 100}
	if err := ds.ctrl.AdminSendMailWholeServer(m, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := ds.ctrl.AdminSendMailWholeServer(m, 0, 0); err != nil && err != ErrWholeServerMailBusy {
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Second)
	var v map[string]any
	for time.Now().Before(deadline) {
		v = ds.ctrl.AdminWholeServerMailView()
		if !v["running"].(bool) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if v["running"].(bool) || v["sent"].(int) != 2 || v["error"].(string) != "" {
		t.Fatalf("whole-server mail state = %+v", v)
	}
	for _, rid := range []int64{70001, 70002} {
		var mb uproto.MailBox
		_ = ds.st.ReadTx(func(tx *store.Tx) error {
			raw, _, _ := tx.Get("mailbox", uproto.KeyI64(rid))
			return decodeProto(raw, &mb)
		})
		if len(mb.SysMails) == 0 || mb.SysMails[len(mb.SysMails)-1].AttachMoney != 100 {
			t.Fatalf("role %d mailbox = %+v", rid, mb.SysMails)
		}
	}
}

func TestRoleFinalDeleteWhenWaitIsOver(t *testing.T) {
	ds := startExtTestStack(t)
	seedCrossTestPlayer(t, ds.st, []byte("aidC"), 70003, "Gamma", 3)
	past := int32(time.Now().Unix()) - 10
	_ = ds.st.WriteTx(func(tx *store.Tx) error {
		k := uproto.KeyI64(70003)
		raw, _, _ := tx.Get("base", k)
		var rb uproto.RoleBase
		_ = decodeProto(raw, &rb)
		rb.Status = uproto.BaseStatusDeleting
		rb.DeleteTime = past - 100
		_ = tx.Put("base", k, encodeMsgLocal(&rb))
		// due wait entry for 70003, a future one for 70002 (must stay)
		_ = tx.Put("waitdel", append(uproto.KeyI64(70003), 0), uproto.KeyI32(past))
		return tx.Put("waitdel", append(uproto.KeyI64(70002), 0), uproto.KeyI32(past+100000))
	})
	ds.ctrl.processDueRoleDeletes(time.Now())
	var gone, kept bool
	_ = ds.st.ReadTx(func(tx *store.Tx) error {
		_, ok, _ := tx.Get("base", uproto.KeyI64(70003))
		gone = !ok
		_, ok, _ = tx.Get("base", uproto.KeyI64(70002))
		kept = ok
		return nil
	})
	if !gone || !kept {
		t.Fatalf("role 70003 gone=%v, role 70002 kept=%v", gone, kept)
	}
	if !ds.ctrl.IsRoleDeleted(70003) || ds.ctrl.AdminBackgroundView()["roles_deleted"].(int) != 1 {
		t.Fatalf("background view = %+v", ds.ctrl.AdminBackgroundView())
	}
}

func TestRedPacketDeletedFromDBAfterExpire(t *testing.T) {
	ds := startExtTestStack(t)
	_ = ds.st.WriteTx(func(tx *store.Tx) error {
		return tx.Put("redpacket", uproto.KeyI32(77), encodeMsgLocal(&uproto.RedPacketInfo{Id: 77, Expire: 1}))
	})
	ds.ctrl.queueRedPacketDelete([]uint32{77})
	ds.ctrl.flushRedPacketDeletes(time.Now()) // too early: stays queued
	if ds.ctrl.AdminBackgroundView()["redpacket_queue"].(int) != 1 {
		t.Fatal("red packet deleted before the delay")
	}
	ds.ctrl.flushRedPacketDeletes(time.Now().Add(2 * redPacketDeleteDelay))
	var exists bool
	_ = ds.st.ReadTx(func(tx *store.Tx) error {
		_, exists, _ = tx.Get("redpacket", uproto.KeyI32(77))
		return nil
	})
	if exists {
		t.Fatal("red packet 77 still in DB")
	}
}

func TestAcceptChargeAwardRoundTrip(t *testing.T) {
	ds := startExtTestStack(t)
	_ = ds.line.pc.SendProto(uproto.TypeAcceptChargeAward, &uproto.AcceptChargeAward{
		Roleid: 70001, ActivityTid: 5, Mask: 1, AwardObjects: []uproto.AwardObject{{Tid: 100, Count: 1}},
	})
	fr := waitCrossProto(t, ds.line, uproto.TypeAcceptChargeAwardRe)
	var re uproto.AcceptChargeAwardRe
	if err := decodeProto(fr.payload, &re); err != nil || re.Roleid != 70001 || re.ActivityTid != 5 || len(re.AwardObjects) != 1 {
		t.Fatalf("AcceptChargeAward_Re = %+v err=%v", re, err)
	}
}

func TestAdminDebugCommandEcho(t *testing.T) {
	ds := startExtTestStack(t)
	code, ctx, err := ds.ctrl.AdminDebugCommand(70001, 7, []byte("hi"))
	if err != nil || code != uproto.ErrSuccess || string(ctx) != "hi" {
		t.Fatalf("debug command: %d %q %v", code, ctx, err)
	}
}
