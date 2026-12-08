package ctrl

import (
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// dualStackHestiaAddr / dualStackBillingAddr: hestia and billing addresses
// for startDualClusterStack (empty = not used).
var dualStackHestiaAddr, dualStackBillingAddr string

// waitFake waits for a frame of type want recorded by a fakeBilling (also
// used as fake hestia) and removes it.
func waitFake(t *testing.T, f *fakeBilling, want uint32) []byte {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		for i, g := range f.got {
			if g.t == want {
				f.got = append(f.got[:i], f.got[i+1:]...)
				f.mu.Unlock()
				return g.p
			}
		}
		f.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no frame %d", want)
	return nil
}

func fakeHas(f *fakeBilling, want uint32) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, g := range f.got {
		if g.t == want {
			return true
		}
	}
	return false
}

func startFake(t *testing.T) (*fakeBilling, string) {
	t.Helper()
	f := &fakeBilling{}
	addr := freeAddr(t)
	srv := &gnetsrv.Server{Disp: f, MaxFrame: 16 << 20}
	if err := srv.Listen(addr); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	return f, addr
}

func fakeSession(t *testing.T, f *fakeBilling) gnetsrv.Session {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		s := f.sess
		f.mu.Unlock()
		if s != nil {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("ctrl did not connect")
	return nil
}

func TestHestiaSDK(t *testing.T) {
	hestia, hAddr := startFake(t)
	billing, bAddr := startFake(t)
	dualStackHestiaAddr, dualStackBillingAddr = hAddr, bAddr
	ds := startDualClusterStack(t, 2, false, "")
	dualStackHestiaAddr, dualStackBillingAddr = "", ""
	hs := fakeSession(t, hestia)
	bs := fakeSession(t, billing)
	_ = waitFake(t, hestia, uproto.TypeAnnounceHestiaClusterid)

	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")
	const (
		aliceID int64  = 4097
		aliceUS uint32 = 2001
		bobID   int64  = 8193 // not logged in, not cached
	)
	seedCrossTestPlayer(t, ds.st, []byte("uid_h1"), aliceID, "Alice", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_h2"), bobID, "Bob", 2)
	ds.ctrl.hestiaRememberProvider([]byte("uid_h1"), []byte("pk1"))
	loginHestiaTestPlayer(t, ds, []byte("uid_h1"), aliceID, aliceUS, ic, oc)

	// SyncAccountInfo option 2 at login.
	var sa uproto.SyncAccountInfo
	if err := sa.Decode(gnet.NewReader(waitFake(t, hestia, uproto.TypeSyncAccountInfo))); err != nil {
		t.Fatal(err)
	}
	if sa.Option != hestiaOptLogin || sa.Roleinfo.Roleid != aliceID || string(sa.Accountid) != "uid_h1" ||
		string(sa.ProviderKey) != "pk1" || sa.ClusterId != 2 || sa.Roleinfo.Level != 80 {
		t.Fatalf("login sync %+v", sa)
	}
	// Level up -> option 0; the same level again -> nothing.
	_ = ds.line.pc.SendProto(uproto.TypeSyncRoleData, &uproto.SyncRoleData{Roleid: aliceID, Level: 81, Prof: 2})
	if err := sa.Decode(gnet.NewReader(waitFake(t, hestia, uproto.TypeSyncAccountInfo))); err != nil {
		t.Fatal(err)
	}
	if sa.Option != hestiaOptUpdate || sa.Roleinfo.Level != 81 {
		t.Fatalf("level-up sync %+v", sa)
	}
	_ = ds.line.pc.SendProto(uproto.TypeSyncRoleData, &uproto.SyncRoleData{Roleid: aliceID, Level: 81, Prof: 2})

	// HestiaVerifyRole: cached role answered by ctrl, unknown role by gamedb.
	verify := func(aid string, bound int64) uproto.HestiaVerifyRoleRe {
		t.Helper()
		_ = hs.Send(uproto.TypeHestiaVerifyRole, encodeMsgForTest(&uproto.HestiaVerifyRole{
			BindAid: []byte(aid), BindRid: 1, BoundRid: bound, BindAct: 3, BoundAct: 4,
		}))
		var re uproto.HestiaVerifyRoleRe
		if err := re.Decode(gnet.NewReader(waitFake(t, hestia, uproto.TypeHestiaVerifyRoleRe))); err != nil {
			t.Fatal(err)
		}
		return re
	}
	if re := verify("other", aliceID); re.Retcode != 0 || string(re.BoundAid) != "uid_h1" || string(re.BindAid) != "other" || re.BoundAct != 4 {
		t.Fatalf("verify ok %+v", re)
	}
	if re := verify("uid_h1", aliceID); re.Retcode != verifyRoleSameAccount {
		t.Fatalf("verify same %+v", re)
	}
	if re := verify("other", 777777); re.Retcode != 1259 {
		t.Fatalf("verify unknown %+v", re)
	}
	if fakeHas(hestia, uproto.TypeSyncAccountInfo) {
		t.Fatal("SyncAccountInfo for an unchanged level")
	}

	// GS -> hestia forwards.
	_ = ds.line.pc.SendProto(uproto.TypePlayerBindClear, &uproto.PlayerBindClear{Roleid: aliceID, ActId: 9})
	_ = waitFake(t, hestia, uproto.TypePlayerBindClear)
	_ = ds.line.pc.SendProto(uproto.TypePlayerSendIntegral, &uproto.PlayerSendIntegral{Roleid: aliceID, Value: 5})
	_ = waitFake(t, hestia, uproto.TypePlayerSendIntegral)

	// hestia -> online role's line / gate.
	_ = hs.Send(uproto.TypePlayerBindAwardNotify, encodeMsgForTest(&uproto.PlayerBindAwardNotify{Roleid: aliceID, IsBind: true, Num: 1}))
	_ = waitCrossProto(t, ds.line, uproto.TypePlayerBindAwardNotify)
	_ = hs.Send(uproto.TypeIntegral2Partner, encodeMsgForTest(&uproto.Integral2Partner{BindRid: bobID, BoundRid: aliceID, Value: 3}))
	_ = waitCrossProto(t, ds.line, uproto.TypeIntegral2Partner)
	reBind := make([]byte, 8+1+1+4)
	binary.BigEndian.PutUint64(reBind, uint64(aliceID))
	_ = hs.Send(uproto.TypeGetRoleBindInfoRe, reBind)
	fr := waitCrossProto(t, ds.gate, uproto.TypeGetRoleBindInfoRe)
	if got := binary.BigEndian.Uint32(fr.payload[len(fr.payload)-4:]); got != aliceUS {
		t.Fatalf("GetRoleBindInfo_Re uclient_sid %d", got)
	}

	// Offline bound role: Integral2Partner goes to gamedb.
	_ = hs.Send(uproto.TypeIntegral2Partner, encodeMsgForTest(&uproto.Integral2Partner{BindRid: aliceID, BoundRid: bobID, Value: 6}))
	deadline := time.Now().Add(3 * time.Second)
	for {
		if integral := readReturnIntegral(t, ds, bobID); integral == 6 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Integral2Partner not stored by gamedb")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// HestiaAwardCashAndVIP -> gamedb -> CashNotify to the role's line.
	_ = hs.Send(uproto.TypeHestiaAwardCashAndVIP, encodeMsgForTest(&uproto.HestiaAwardCashAndVIP{Accountid: []byte("uid_h1"), Roleid: aliceID, Cash: 120}))
	var cn uproto.CashNotify
	if err := cn.Decode(gnet.NewReader(waitCrossProto(t, ds.line, uproto.TypeCashNotify).payload)); err != nil || cn.CashDelta != 120 {
		t.Fatalf("cash notify %+v %v", cn, err)
	}

	// UseGiftCard: filled in and sent to billing; the answer goes to the line.
	_ = ds.line.pc.SendProto(uproto.TypeUseGiftCard, &uproto.UseGiftCard{Roleid: aliceID, ChannelId: 1, CardNum: []byte("CARD")})
	var gc uproto.UseGiftCard
	if err := gc.Decode(gnet.NewReader(waitFake(t, billing, uproto.TypeUseGiftCard))); err != nil {
		t.Fatal(err)
	}
	if string(gc.Accountid) != "uid_h1" || gc.ClusterId != 2 || gc.LoginIp != 0x7f000001 || gc.LineSid != 1 {
		t.Fatalf("gift card to billing %+v", gc)
	}
	_ = bs.Send(uproto.TypeUseGiftCardRe, encodeMsgForTest(&uproto.UseGiftCardRe{Retcode: 0, Roleid: aliceID, CardNum: gc.CardNum, CardType: 2, LineSid: gc.LineSid}))
	var gre uproto.UseGiftCardRe
	if err := gre.Decode(gnet.NewReader(waitCrossProto(t, ds.line, uproto.TypeUseGiftCardRe).payload)); err != nil || gre.CardType != 2 {
		t.Fatalf("gift card re %+v %v", gre, err)
	}
	_ = ds.line.pc.SendProto(uproto.TypeUseGiftCard, &uproto.UseGiftCard{Roleid: bobID, CardNum: []byte("CARD")})
	if err := gre.Decode(gnet.NewReader(waitCrossProto(t, ds.line, uproto.TypeUseGiftCardRe).payload)); err != nil || gre.Retcode != giftCardRetOffline {
		t.Fatalf("gift card offline %+v %v", gre, err)
	}

	// SyncFunctionSwitch: this server's group becomes the function mask.
	data := uproto.EncodeFuncSwitchGroups(map[string][]uproto.FuncSwitchPair{
		"OTHER":         {{ID: 1, On: 1}},
		funcSwitchGroup: {{ID: 1, On: 1}, {ID: 3, On: 0}, {ID: 5, On: 1}},
	})
	_ = bs.Send(uproto.TypeSyncFunctionSwitch, encodeMsgForTest(&uproto.SyncFunctionSwitch{FuncSwitchOs: data}))
	var fs uproto.FunctionSwitchNotify
	if err := fs.Decode(gnet.NewReader(waitCrossProto(t, ds.line, uproto.TypeFunctionSwitchNotify).payload)); err != nil || fs.FuncMask != 0x22 {
		t.Fatalf("function switch %+v %v", fs, err)
	}
	var attr uproto.AnnounceServerAttribute
	if err := attr.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeAnnounceServerAttr).payload)); err != nil || attr.FuncMask != 0x22 {
		t.Fatalf("server attr %+v %v", attr, err)
	}
	if ds.ctrl.funcMask() != 0x22 {
		t.Fatalf("mask %#x", ds.ctrl.funcMask())
	}
}

func readReturnIntegral(t *testing.T, ds *dualStack, roleID int64) int32 {
	t.Helper()
	var v int32
	_ = ds.st.ReadTx(func(tx *store.Tx) error {
		raw, ok, _ := tx.Get("detail", uproto.KeyI64(roleID))
		if ok {
			var rd uproto.RoleDetail
			if decodeProto(raw, &rd) == nil {
				v = rd.ReturnIntegral
			}
		}
		return nil
	})
	return v
}

func TestFuncSwitchGroupsRoundTrip(t *testing.T) {
	in := map[string][]uproto.FuncSwitchPair{"A": {{ID: 2, On: 1}}, "B": nil}
	out, err := uproto.DecodeFuncSwitchGroups(uproto.EncodeFuncSwitchGroups(in))
	if err != nil || len(out) != 2 || len(out["A"]) != 1 || out["A"][0].ID != 2 {
		t.Fatalf("%v %v", out, err)
	}
	if _, err := uproto.DecodeFuncSwitchGroups([]byte("<xml/>")); err == nil {
		t.Fatal("xml accepted")
	}
}

// loginHestiaTestPlayer is loginTestPlayer with the RoleList step of a real
// client (it caches the role with its account).
func loginHestiaTestPlayer(t *testing.T, ds *dualStack, aid []byte, roleID int64, uclientSID uint32, icKey, ocKey []byte) {
	t.Helper()
	if _, err := ds.gate.pc.CallRPCSync(uproto.TypeAccountLogin, &uproto.AccountLoginReq{
		Accountid: aid, UclientSid: uclientSID, LoginIP: 0x7f000001,
		Accountname: append([]byte("user_"), aid...), IcryptKey: icKey, OcryptKey: ocKey, ChannelID: 1,
	}, 4*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = waitCrossProto(t, ds.gate, uproto.TypeOnlineAnnounce)
	_ = ds.gate.pc.SendProto(uproto.TypeRoleList, &uproto.RoleList{Accountid: aid, Handle: -1, UclientSid: uclientSID})
	_ = waitCrossProto(t, ds.gate, uproto.TypeRoleListRe)
	_ = ds.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid: roleID, LineID: 1, GateID: 1, UclientSid: uclientSID, ChannelID: 1,
	})
	_ = waitCrossProto(t, ds.line, uproto.TypePlayerLogin)
	_ = ds.line.pc.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result: 0, Roleid: roleID, SrcLineID: 1, UclientSid: uclientSID, GateID: 1, Level: 80, Prof: 2, Gender: 1,
	})
	_ = waitCrossProto(t, ds.gate, uproto.TypePlayerLoginRe)
}
