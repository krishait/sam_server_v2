package ctrl

import (
	"bytes"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func TestSmallProtos(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")
	const (
		aliceID int64  = 4097
		aliceUS uint32 = 2001
		bobID   int64  = 8193
		bobUS   uint32 = 2002
		daveID  int64  = 16385 // offline
	)
	seedCrossTestPlayer(t, ds.st, []byte("uid_s1"), aliceID, "Alice", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_s2"), bobID, "Bob", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_s4"), daveID, "Dave", 2)
	loginTestPlayer(t, ds, []byte("uid_s1"), aliceID, aliceUS, ic, oc)
	loginTestPlayer(t, ds, []byte("uid_s2"), bobID, bobUS, ic, oc)

	// SetChatEmotion from the GS -> PrivateChat carries the sender's emotion.
	_ = ds.line.pc.SendProto(uproto.TypeSetChatEmotion, &uproto.SetChatEmotion{Roleid: aliceID, Emotion: 7})
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, ok := ds.ctrl.ext.small.getEmotion(aliceID); ok || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = ds.gate.pc.SendProto(uproto.TypePrivateChat, &uproto.PrivateChat{
		SrcRoleid: aliceID, DstRoleid: bobID, Msg: uproto.EncodeUTF16LE("hi"),
	})
	var pc uproto.PrivateChat
	if err := pc.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypePrivateChat).payload)); err != nil {
		t.Fatal(err)
	}
	if pc.Emotion != 7 || pc.SrcRoleid != aliceID {
		t.Fatalf("private chat emotion: %+v", pc)
	}

	// WorldChatReport: success, then the 120 s cooldown, reporter offline.
	report := func(src, dst int64) int32 {
		t.Helper()
		_ = ds.gate.pc.SendProto(uproto.TypeWorldChatReport, &uproto.WorldChatReport{SrcRoleid: src, DstRoleid: dst, UclientSid: aliceUS})
		var re uproto.WorldChatReportRe
		if err := re.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeWorldChatReportRe).payload)); err != nil {
			t.Fatal(err)
		}
		return re.Retcode
	}
	if rc := report(aliceID, bobID); rc != 0 {
		t.Fatalf("report rc=%d", rc)
	}
	if rc := report(aliceID, bobID); rc != errWorldChatReportTooFast {
		t.Fatalf("second report rc=%d", rc)
	}
	if rc := report(daveID, bobID); rc != errWorldChatRoleOffline {
		t.Fatalf("offline reporter rc=%d", rc)
	}
	if fl, ok := ds.ctrl.roles.GetFriendsCopy(aliceID); !ok || !friendListHasBlack(&fl, bobID) {
		t.Fatalf("reported role not on black list: %+v", fl.Blacklist)
	}

	// QueryRemotePlayer (RPC 2000) from a GS.
	query := func(target int64) uproto.QueryRemotePlayerRes {
		t.Helper()
		raw, err := ds.line.pc.CallRPCSync(uproto.TypeQueryRemotePlayer, &uproto.QueryRemotePlayerReq{Roleid: target, Observer: aliceID}, 3*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		var res uproto.QueryRemotePlayerRes
		if err := res.Decode(gnet.NewReader(raw)); err != nil {
			t.Fatal(err)
		}
		return res
	}
	if r := query(bobID); r.Retcode != 0 || r.Level != 80 || !bytes.Equal(r.Name, uproto.EncodeUTF16LE("Bob")) || r.UclientSid != bobUS {
		t.Fatalf("online query: %+v", r)
	}
	if r := query(daveID); r.Retcode != queryRemoteOffline || r.Level != 80 || r.Prof != 2 || r.FightValue != 9999 ||
		!bytes.Equal(r.Name, uproto.EncodeUTF16LE("Dave")) || r.UclientSid != aliceUS {
		t.Fatalf("offline query: %+v", r)
	}
	if r := query(999999); r.Retcode != queryRemoteNotFound {
		t.Fatalf("unknown query: %+v", r)
	}

	// InviteAccountFriend refusals (no hestia in this stack).
	invite := func(src, dest string) int32 {
		t.Helper()
		_ = ds.gate.pc.SendProto(uproto.TypeInviteAccountFriend, &uproto.InviteAccountFriend{
			Roleid: aliceID, SrcAid: []byte(src), DestAid: []byte(dest), UclientSid: aliceUS,
		})
		var re uproto.InviteAccountFriendRe
		if err := re.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeInviteAccountFriendRe).payload)); err != nil {
			t.Fatal(err)
		}
		if re.Roleid != aliceID || re.UclientSid != aliceUS || string(re.DestAid) != dest {
			t.Fatalf("invite re: %+v", re)
		}
		return re.Retcode
	}
	o, _ := ds.ctrl.roles.GetOnline(aliceID)
	aid := string(o.AccountID)
	if rc := invite(aid+"x", "friend"); rc != errInviteAccountMismatch {
		t.Fatalf("mismatch rc=%d", rc)
	}
	if rc := invite(aid, ""); rc != errInviteNoDestAccount {
		t.Fatalf("empty dest rc=%d", rc)
	}
	if rc := invite(aid, "friend"); rc != errInviteHestiaDown {
		t.Fatalf("no hestia rc=%d", rc)
	}

	// PlayerBindPartner from the GS: only returning players.
	_ = ds.line.pc.SendProto(uproto.TypePlayerBindPartner, &uproto.PlayerBindPartner{BindRid: aliceID, BoundRid: bobID})
	var bre uproto.PlayerBindPartnerRe
	if err := bre.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypePlayerBindPartnerRe).payload)); err != nil {
		t.Fatal(err)
	}
	if bre.Retcode != errBindPartnerNotReturn || bre.BindRid != aliceID || bre.BoundRid != bobID {
		t.Fatalf("bind partner: %+v", bre)
	}
}

func TestUCS2(t *testing.T) {
	if got := ucs2("ab"); !bytes.Equal(got, []byte{'a', 0, 'b', 0}) {
		t.Fatalf("ucs2=%v", got)
	}
}
