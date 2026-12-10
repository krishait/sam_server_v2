package ctrl

import (
	"testing"
	"time"

	"samnet/internal/uproto"
)

func ccPutOnline(h *switchHarness, roleID int64, aid []byte, usid uint32, line int32) {
	h.srv.acct.Put(&AccountSession{AccountID: aid, AccountKey: string(aid), GateSID: h.gatePID, GateID: 5, UclientSid: usid, RoleID: roleID})
	h.srv.roles.SetOnline(&OnlineRole{RoleID: roleID, AccountID: aid, AccountKey: string(aid), GateSID: h.gatePID, GateID: 5, UclientSid: usid, LineID: line})
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

func TestCCRemoteMessageGoesToTargetLine(t *testing.T) {
	h := startSwitchHarness(t, 1, 2)
	const target int64 = 0x40001
	ccPutOnline(h, target, []byte("acc_rm"), 7001, 2)
	cc := &uproto.CommonCommand{Cmd: commonCmdRemoteMessage, P1_64: target, P2_64: 99, P1: 3, Data: []byte{1, 2}}
	if err := h.gs[1].SendProto(uproto.TypeCommonCommand, cc); err != nil {
		t.Fatal(err)
	}
	var got uproto.CommonCommand
	for got.Cmd != commonCmdRemoteMessage { // lines also get other CCs on connect
		if err := decodeProto(waitFrame(t, h.frames[2], uproto.TypeCommonCommand, "CC 2 on line 2"), &got); err != nil {
			t.Fatal(err)
		}
	}
	if got.Cmd != commonCmdRemoteMessage || got.P1_64 != target || got.P2_64 != 99 || got.P1 != 3 || len(got.Data) != 2 {
		t.Fatalf("forwarded: %+v", got)
	}
}

func TestCCEnterChaosMaze(t *testing.T) {
	h := startSwitchHarness(t, 1, 2)
	const roleID int64 = 0x50001
	const gate int32 = 7100
	ccPutOnline(h, roleID, []byte("acc_cm"), 7002, 1)

	m := h.srv.chaosMaze
	m.mu.Lock()
	m.status = 1 // closed
	m.gateWorldTID = gate
	m.mu.Unlock()
	if err := h.gs[1].SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterChaosMaze, P1_64: roleID}); err != nil {
		t.Fatal(err)
	}
	var re uproto.ChaosMazeEnterRe
	if err := decodeProto(waitFrame(t, h.frames[1], uproto.TypeChaosMazeEnterRe, "ChaosMazeEnter_Re"), &re); err != nil {
		t.Fatal(err)
	}
	if re.Roleid != roleID || re.Retcode != chaosMazeRetClosed {
		t.Fatalf("closed maze reply: %+v", re)
	}

	_ = h.gs[2].SendProto(uproto.TypeWorldRegister, &uproto.WorldRegister{LineID: 2, WorldTid: gate, MaxPlayerCount: 1000})
	waitUntil(t, "gate world registered", func() bool {
		return h.srv.worlds.ChooseLineForTeam(h.srv.lines, gate, nil, 1, 0, true) == 2
	})
	m.mu.Lock()
	m.status = 0
	m.mu.Unlock()
	if err := h.gs[1].SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterChaosMaze, P1_64: roleID}); err != nil {
		t.Fatal(err)
	}
	var pcl uproto.PlayerChangeLine
	if err := decodeProto(waitFrame(t, h.frames[1], uproto.TypePlayerChangeLine, "PlayerChangeLine"), &pcl); err != nil {
		t.Fatal(err)
	}
	if pcl.Roleid != roleID || pcl.UclientSid != 7002 || pcl.LineID != 2 || pcl.WorldTid != gate || pcl.Reason != changeLineReasonChaosMazeGate {
		t.Fatalf("PlayerChangeLine: %+v", pcl)
	}
	m.mu.RLock()
	dst := m.players[roleID]
	m.mu.RUnlock()
	if dst != gate {
		t.Fatalf("maze player dst %d", dst)
	}
}

func TestOfflineRobotSurvivesDisconnectAndEnds(t *testing.T) {
	h := startSwitchHarness(t, 1)
	const roleID int64 = 0x60001
	aid := []byte("acc_robot")
	ccPutOnline(h, roleID, aid, 7003, 1)

	_ = h.gs[1].SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdOfflineRobot, P1_64: roleID, P2_64: 0})
	waitUntil(t, "robot flag", func() bool { return h.srv.isRobotRole(roleID) })

	// Client gone: the role must stay in gs (no PlayerOffline) and in ctrl.
	_ = h.gate.SendProto(uproto.TypeStatusAnnounce, &uproto.StatusAnnounce{Accountid: aid, UclientSid: 7003, Status: 0})
	waitUntil(t, "robot detached from gate", func() bool {
		h.srv.roles.mu.RLock()
		defer h.srv.roles.mu.RUnlock()
		o := h.srv.roles.online[roleID]
		return o != nil && o.GateSID == robotDetachedGateSID
	})
	noFrame(t, h.frames[1], uproto.TypePlayerOffline, 200*time.Millisecond, "PlayerOffline for a robot")
	if a := h.srv.acct.Get(aid); a == nil || a.GateSID != robotDetachedGateSID {
		t.Fatalf("account session: %+v", a)
	}

	// Hosting time over: forced logout.
	_ = h.gs[1].SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdOfflineRobot, P1_64: roleID, P2_64: 1})
	var off uproto.PlayerOffline
	if err := decodeProto(waitFrame(t, h.frames[1], uproto.TypePlayerOffline, "PlayerOffline"), &off); err != nil {
		t.Fatal(err)
	}
	if off.Roleid != roleID || off.Reason != 1 {
		t.Fatalf("PlayerOffline: %+v", off)
	}
	noFrame(t, h.gateFr, uproto.TypeKickoutAccount, 100*time.Millisecond, "kick to gate for a detached robot")
	if _, ok := h.srv.roles.GetOnline(roleID); ok {
		t.Fatal("robot still online")
	}
	if h.srv.acct.Get(aid) != nil {
		t.Fatal("robot account session left")
	}
}

// The gate answers each gs PlayerHeartBeat of a role without a client
// session with PlayerStatusSync status 0. For a robot ctrl must keep it
// (original AccountLogout(acc, false, 0) returns early) and not forward it to
// gs, where player_not_online would drop the robot; friends then see line -1.
func TestOfflineRobotKeptOnGatePlayerStatusSync(t *testing.T) {
	h := startSwitchHarness(t, 1)
	const roleID int64 = 0x60003
	aid := []byte("acc_robot3")
	ccPutOnline(h, roleID, aid, 7005, 1)
	_ = h.gs[1].SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdOfflineRobot, P1_64: roleID, P2_64: 0})
	waitUntil(t, "robot flag", func() bool { return h.srv.isRobotRole(roleID) })
	_ = h.gate.SendProto(uproto.TypeStatusAnnounce, &uproto.StatusAnnounce{Accountid: aid, UclientSid: 7005, Status: 0})
	waitUntil(t, "robot detached from gate", func() bool {
		h.srv.roles.mu.RLock()
		defer h.srv.roles.mu.RUnlock()
		o := h.srv.roles.online[roleID]
		return o != nil && o.GateSID == robotDetachedGateSID
	})

	sync := &uproto.PlayerStatusSync{Roleid: roleID, GateID: 5, UclientSid: 7005, Status: 0}
	_ = h.gate.SendProto(uproto.TypePlayerStatusSync, sync)
	noFrame(t, h.frames[1], uproto.TypePlayerStatusSync, 200*time.Millisecond, "PlayerStatusSync to gs for a robot")
	_ = h.gs[1].SendProto(uproto.TypePlayerStatusSync, sync)
	time.Sleep(100 * time.Millisecond)
	o, ok := h.srv.roles.GetOnline(roleID)
	if !ok {
		t.Fatal("robot dropped by PlayerStatusSync")
	}
	if line := h.srv.friendLine(o); line != -1 {
		t.Fatalf("friend line %d, want -1", line)
	}

	// A normal role still has its PlayerStatusSync forwarded to gs.
	const other int64 = 0x60004
	ccPutOnline(h, other, []byte("acc_norobot"), 7006, 1)
	_ = h.gate.SendProto(uproto.TypePlayerStatusSync, &uproto.PlayerStatusSync{Roleid: other, GateID: 5, UclientSid: 7006, Status: 0})
	waitFrame(t, h.frames[1], uproto.TypePlayerStatusSync, "PlayerStatusSync to gs for a normal role")
}

func TestOfflineRobotEndKicksConnectedClient(t *testing.T) {
	h := startSwitchHarness(t, 1)
	const roleID int64 = 0x60002
	aid := []byte("acc_robot2")
	ccPutOnline(h, roleID, aid, 7004, 1)
	_ = h.gs[1].SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdOfflineRobot, P1_64: roleID, P2_64: 1})
	var kick uproto.KickoutAccount
	if err := decodeProto(waitFrame(t, h.gateFr, uproto.TypeKickoutAccount, "KickoutAccount"), &kick); err != nil {
		t.Fatal(err)
	}
	if kick.Cause != kickCauseRobotEnd || kick.UclientSid != 7004 {
		t.Fatalf("kick: %+v", kick)
	}
}

func TestGSDebugDBContext(t *testing.T) {
	b, ok := gsDebugDBContext([]byte("1-2-300"))
	if !ok || len(b) != 12 || b[3] != 1 || b[7] != 2 || b[10] != 1 || b[11] != 44 {
		t.Fatalf("ctx %x %v", b, ok)
	}
	if b, ok := gsDebugDBContext(nil); !ok || len(b) != 12 {
		t.Fatalf("empty ctx %x %v", b, ok)
	}
	if _, ok := gsDebugDBContext([]byte("5")); ok {
		t.Fatal("one number must be refused")
	}
}
