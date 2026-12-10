package ctrl

import (
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func TestActiveForbid(t *testing.T) {
	now := int64(1_000_000)
	list := []uproto.RoleForbid{
		{Type: ForbidTalk, CreateTime: int32(now - 100), Time: 50},   // ended
		{Type: ForbidLogin, CreateTime: int32(now - 100), Time: 400}, // 300 s left
	}
	if _, ok := activeForbid(list, ForbidTalk, now); ok {
		t.Fatal("ended mute must not count")
	}
	f, ok := activeForbid(list, ForbidLogin, now)
	if !ok || f.Time != 300 {
		t.Fatalf("login ban: %+v %v", f, ok)
	}
	if ForbidLeft(uproto.RoleForbid{Time: 0, CreateTime: int32(now)}, now) != 0 {
		t.Fatal("zero time is no ban")
	}
}

func TestIPString(t *testing.T) {
	// gate packs 194.163.190.47 big-endian
	u := uint32(194)<<24 | uint32(163)<<16 | uint32(190)<<8 | 47
	v := int32(u)
	if got := ipString(v); got != "194.163.190.47" {
		t.Fatalf("ip: %s", got)
	}
}

func TestAdminAnnounceNeedsGate(t *testing.T) {
	cfg := DefaultConfig()
	s := NewServer(cfg, NewPermissiveAuthChecker())
	if _, err := s.AdminAnnounce("hi", 0, 0); err == nil {
		t.Fatal("expected error without gates")
	}
	if err := s.AdminKick(123); err == nil {
		t.Fatal("expected error for offline role")
	}
}

func sendAccountLoginRPC(t *testing.T, h *switchHarness, aid []byte, usid uint32) uproto.AccountLoginRes {
	t.Helper()
	w := gnet.NewWriter(64)
	w.U32(1 | gnet.RPCRequestBit)
	(&uproto.AccountLoginReq{Accountid: aid, UclientSid: usid}).Encode(w)
	if err := h.gate.SendFrame(uproto.TypeAccountLogin, w.Bytes()); err != nil {
		t.Fatal(err)
	}
	payload := waitFrame(t, h.gateFr, uproto.TypeAccountLogin, "AccountLoginRes")
	if len(payload) < 4 {
		t.Fatalf("short AccountLoginRes RPC payload: %d", len(payload))
	}
	var res uproto.AccountLoginRes
	if err := decodeProto(payload[4:], &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestAdminKickOfflinePendingAndLateOfflineRe(t *testing.T) {
	h := startSwitchHarness(t, 1, 2)
	const roleID int64 = 327683
	aid := []byte("acc_kick_test")
	h.srv.roles.SetCached(roleID, uproto.NetRoleInfo{Id: roleID, WorldTid: 1}, uproto.FriendList{}, uproto.MessageBoard{}, aid)
	_ = h.gs[1].SendProto(uproto.TypeWorldRegister, &uproto.WorldRegister{LineID: 1, WorldTid: 1, MaxPlayerCount: 1000})
	time.Sleep(50 * time.Millisecond)

	h.srv.acct.Put(&AccountSession{
		AccountID:  aid,
		AccountKey: string(aid),
		GateSID:    h.gatePID,
		GateID:     5,
		UclientSid: 5002,
		RoleID:     roleID,
	})
	h.srv.roles.SetOnline(&OnlineRole{
		RoleID:     roleID,
		AccountID:  aid,
		AccountKey: string(aid),
		GateSID:    h.gatePID,
		GateID:     5,
		UclientSid: 5002,
		LineID:     1,
	})

	if err := h.srv.AdminKick(roleID); err != nil {
		t.Fatalf("AdminKick failed: %v", err)
	}

	var off uproto.PlayerOffline
	if err := decodeProto(waitFrame(t, h.frames[1], uproto.TypePlayerOffline, "PlayerOffline to GS"), &off); err != nil {
		t.Fatal(err)
	}
	if off.Roleid != roleID || off.Reason != 32 || off.GateID != 5 || off.UclientSid != 5002 {
		t.Fatalf("unexpected PlayerOffline: %+v", off)
	}

	var kick uproto.KickoutAccount
	if err := decodeProto(waitFrame(t, h.gateFr, uproto.TypeKickoutAccount, "KickoutAccount to Gate"), &kick); err != nil {
		t.Fatal(err)
	}
	if kick.Cause != 32 || kick.UclientSid != 5002 {
		t.Fatalf("unexpected KickoutAccount: %+v", kick)
	}
	if _, ok := h.srv.roles.GetOnline(roleID); ok {
		t.Fatal("role must be removed synchronously by AdminKick")
	}

	// Fast reconnect before GS sends PlayerOffline_Re must be rejected with retcode 12.
	premature := sendAccountLoginRPC(t, h, aid, 3002)
	if premature.Retcode != 12 {
		t.Fatalf("expected AccountLogin retcode=12 while offline pending, got %d", premature.Retcode)
	}

	// Once GS line 1 acknowledges PlayerOffline_Re, login succeeds.
	if err := h.gs[1].SendProto(uproto.TypePlayerOfflineRe, &uproto.PlayerOfflineRe{Result: 0, Roleid: roleID, Reason: 32}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && h.srv.acct.IsOfflinePending(aid, time.Now()) {
		time.Sleep(10 * time.Millisecond)
	}
	if h.srv.acct.IsOfflinePending(aid, time.Now()) {
		t.Fatal("offline pending did not clear after PlayerOffline_Re")
	}

	okRes := sendAccountLoginRPC(t, h, aid, 3002)
	if okRes.Retcode != 0 {
		t.Fatalf("expected AccountLogin retcode=0 after PlayerOffline_Re, got %d", okRes.Retcode)
	}

	if err := h.gate.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid:     roleID,
		LineID:     1,
		GateID:     3,
		UclientSid: 3002,
	}); err != nil {
		t.Fatal(err)
	}
	waitFrame(t, h.frames[1], uproto.TypePlayerLogin, "PlayerLogin to GS")
	if err := h.gs[1].SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result:     0,
		Roleid:     roleID,
		SrcLineID:  1,
		UclientSid: 3002,
		GateID:     3,
	}); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := h.srv.roles.GetOnline(roleID); ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cur, ok := h.srv.roles.GetOnline(roleID)
	if !ok || cur.UclientSid != 3002 || cur.LineID != 1 {
		t.Fatalf("expected role online on new session (usid=3002 line=1), got %+v ok=%v", cur, ok)
	}

	// Late/duplicate PlayerOffline_Re must NEVER wipe the active session.
	if err := h.gs[1].SendProto(uproto.TypePlayerOfflineRe, &uproto.PlayerOfflineRe{Result: 0, Roleid: roleID, Reason: 0}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	cur2, ok2 := h.srv.roles.GetOnline(roleID)
	if !ok2 || cur2.UclientSid != 3002 {
		t.Fatalf("late PlayerOffline_Re wiped active session: %+v ok=%v", cur2, ok2)
	}

	// When the new session disconnects, GS line 1 MUST receive PlayerOffline with usid=3002.
	if err := h.gate.SendProto(uproto.TypeStatusAnnounce, &uproto.StatusAnnounce{
		Accountid:  aid,
		UclientSid: 3002,
		Status:     0,
	}); err != nil {
		t.Fatal(err)
	}
	var off2 uproto.PlayerOffline
	if err := decodeProto(waitFrame(t, h.frames[1], uproto.TypePlayerOffline, "PlayerOffline on final disconnect"), &off2); err != nil {
		t.Fatal(err)
	}
	if off2.Roleid != roleID || off2.GateID != 3 || off2.UclientSid != 3002 {
		t.Fatalf("unexpected final PlayerOffline: %+v", off2)
	}
}

func TestStaleDisconnectAndStatusSyncIgnored(t *testing.T) {
	h := startSwitchHarness(t, 1, 2)
	const roleID int64 = 400001
	aid := []byte("acc_stale_sync")
	h.srv.acct.Put(&AccountSession{
		AccountID:  aid,
		AccountKey: string(aid),
		GateSID:    h.gatePID,
		GateID:     3,
		UclientSid: 3005,
		RoleID:     roleID,
	})
	h.srv.roles.SetOnline(&OnlineRole{
		RoleID:     roleID,
		AccountID:  aid,
		AccountKey: string(aid),
		GateSID:    h.gatePID,
		GateID:     3,
		UclientSid: 3005,
		LineID:     2,
	})

	if err := h.gs[1].SendProto(uproto.TypeDisconnectPlayer, &uproto.DisconnectPlayer{
		Roleid:     roleID,
		GateID:     3,
		UclientSid: 3005,
		LineID:     1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.gs[1].SendProto(uproto.TypePlayerStatusSync, &uproto.PlayerStatusSync{
		Roleid:     roleID,
		GateID:     3,
		Status:     0,
		LineID:     1,
		UclientSid: 3005,
	}); err != nil {
		t.Fatal(err)
	}

	noFrame(t, h.gateFr, uproto.TypeDisconnectPlayer, 80*time.Millisecond, "stale DisconnectPlayer forwarded to gate")
	noFrame(t, h.gateFr, uproto.TypePlayerStatusSync, 80*time.Millisecond, "stale PlayerStatusSync forwarded to gate")
	if cur, ok := h.srv.roles.GetOnline(roleID); !ok || cur.LineID != 2 {
		t.Fatalf("expected role to remain online on line 2, got %+v ok=%v", cur, ok)
	}
}

func TestOfflinePendingClearsOnLineDisconnect(t *testing.T) {
	m := newAccountManager()
	aid := []byte("acc_line_drop")
	m.MarkOfflinePending(aid, 555, 1, 20*time.Second)
	if !m.IsOfflinePending(aid, time.Now()) {
		t.Fatal("expected offline pending to be active")
	}
	m.ClearOfflinePendingByLine(1)
	if m.IsOfflinePending(aid, time.Now()) {
		t.Fatal("expected offline pending to clear when line 1 disconnected")
	}
}

// Second device logs into an account that is online: the old client gets
// KickoutAccount cause 33 (ERR_KICKOUT, "logged in on another device", as the
// C++ ctrl AccountLogin::TryLogin), the new session stays, and the old
// session's late disconnect (StatusAnnounce) must not remove the new one.
func TestAccountLoginFromAnotherDeviceKicksOldOnly(t *testing.T) {
	h := startSwitchHarness(t, 1, 2)
	aid := []byte("acc_two_devices")
	if res := sendAccountLoginRPC(t, h, aid, 6001); res.Retcode != 0 {
		t.Fatalf("first login: %+v", res)
	}
	// Second login: ctrl kicks the old device before answering the RPC, so
	// read the frames in order instead of sendAccountLoginRPC (it skips them).
	w := gnet.NewWriter(64)
	w.U32(2 | gnet.RPCRequestBit)
	(&uproto.AccountLoginReq{Accountid: aid, UclientSid: 6002}).Encode(w)
	if err := h.gate.SendFrame(uproto.TypeAccountLogin, w.Bytes()); err != nil {
		t.Fatal(err)
	}
	var kick uproto.KickoutAccount
	if err := decodeProto(waitFrame(t, h.gateFr, uproto.TypeKickoutAccount, "KickoutAccount to the old device"), &kick); err != nil {
		t.Fatal(err)
	}
	waitFrame(t, h.gateFr, uproto.TypeAccountLogin, "second AccountLoginRes")
	if kick.Cause != 33 || kick.UclientSid != 6001 || string(kick.Accountid) != string(aid) {
		t.Fatalf("unexpected KickoutAccount: %+v", kick)
	}

	// The old device's connection closes later: stale StatusAnnounce.
	if err := h.gate.SendProto(uproto.TypeStatusAnnounce, &uproto.StatusAnnounce{
		Accountid: aid, UclientSid: 6001, Status: 0,
	}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	cur := h.srv.acct.Get(aid)
	if cur == nil || cur.UclientSid != 6002 {
		t.Fatalf("stale disconnect of the old device removed the new session: %+v", cur)
	}
	noFrame(t, h.gateFr, uproto.TypeKickoutAccount, 100*time.Millisecond, "kick of the new device")
}
