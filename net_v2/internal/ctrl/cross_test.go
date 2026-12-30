package ctrl

import (
	"bytes"
	"net"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/config"
	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/handler"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

type crossTestFrame struct {
	typeID  uint32
	payload []byte
}

type crossTestPeer struct {
	pc *PeerConn
	ch chan crossTestFrame
}

func dialCrossTestPeer(t *testing.T, addr string) *crossTestPeer {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	cp := &crossTestPeer{
		pc: newPeerConn("test-peer", 1, conn),
		ch: make(chan crossTestFrame, 64),
	}
	go readPeerFrames(cp.pc, func(typeID uint32, payload []byte) {
		if uproto.IsRPC(typeID) && len(payload) >= 4 {
			rawXID := uint32(payload[0])<<24 | uint32(payload[1])<<16 | uint32(payload[2])<<8 | uint32(payload[3])
			if (rawXID & gnet.RPCRequestBit) == 0 {
				cp.pc.resolveRPC(rawXID, payload[4:])
				return
			}
		}
		if typeID == uproto.TypePlayerOffline {
			var off uproto.PlayerOffline
			if decodeProto(payload, &off) == nil {
				_ = cp.pc.SendProto(uproto.TypePlayerOfflineRe, &uproto.PlayerOfflineRe{
					Result: 0,
					Roleid: off.Roleid,
					Reason: off.Reason,
				})
			}
		}
		cp.ch <- crossTestFrame{typeID: typeID, payload: append([]byte(nil), payload...)}
	})
	t.Cleanup(func() { cp.pc.Close() })
	return cp
}

func waitCrossProto(t *testing.T, p *crossTestPeer, wantID uint32) crossTestFrame {
	t.Helper()
	deadline := time.After(4 * time.Second)
	for {
		select {
		case fr := <-p.ch:
			if fr.typeID == wantID {
				return fr
			}
		case <-deadline:
			t.Fatalf("timed out waiting for proto %d", wantID)
			return crossTestFrame{}
		}
	}
}

type dualStack struct {
	st   *store.Store
	h    *handler.Handler
	db   *gnetsrv.Server
	ctrl *Server
	gate *crossTestPeer
	line *crossTestPeer
}

func startDualClusterStack(t *testing.T, clusterID int32, centralCS bool, centralAddr string) *dualStack {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dbAddr := ln.Addr().String()
	_ = ln.Close()

	dbCfg := config.Default()
	dbCfg.Listen = dbAddr
	dbCfg.ClusterID = clusterID
	h := handler.New(dbCfg, st)
	dbSrv := &gnetsrv.Server{Disp: h, MaxFrame: dbCfg.MaxFrameBytes}
	if err := dbSrv.Listen(dbCfg.Listen); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dbSrv.Close() })

	cCfg := DefaultConfig()
	cCfg.ClusterID = clusterID
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = dbAddr
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = dualStackBillingAddr // hestia_sdk_test.go
	cCfg.HestiaAddr = dualStackHestiaAddr
	cCfg.CentralCS = centralCS
	cCfg.GateVersion = 17859
	cCfg.DataDataVersion = 229089
	cCfg.DataStructVersion = 1
	cCfg.TaskDataVersion = 231332
	cCfg.TaskStructVersion = 101
	if centralCS {
		cCfg.CentralCtrlListen = "127.0.0.1:0"
	} else {
		cCfg.CentralCtrlAddr = centralAddr
		cCfg.CentralCtrlListen = ""
	}

	srv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && !srv.db.Connected() {
		time.Sleep(15 * time.Millisecond)
	}
	if !srv.db.Connected() {
		t.Fatalf("cluster %d ctrl failed to connect to db", clusterID)
	}

	gate := dialCrossTestPeer(t, srv.gates.Addr().String())
	_ = waitCrossProto(t, gate, uproto.TypeConfigGate)
	_ = gate.pc.SendProto(uproto.TypeConfigGateRe, &uproto.ConfigGateRe{GateVersion: 17859})

	line := dialCrossTestPeer(t, srv.lines.Addr().String())
	_ = line.pc.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{
		ID:                1,
		PlayerLimit:       3000,
		DataDataVersion:   229089,
		DataStructVersion: 1,
		TaskDataVersion:   231332,
		TaskStructVersion: 101,
	})
	_ = waitCrossProto(t, line, uproto.TypeLineRegister)

	return &dualStack{st: st, h: h, db: dbSrv, ctrl: srv, gate: gate, line: line}
}

func seedCrossTestPlayer(t *testing.T, st *store.Store, aid []byte, roleID int64, name string, clusterID int32) {
	t.Helper()
	if err := st.WriteTx(func(tx *store.Tx) error {
		acc := &uproto.Account{
			Accountname: []byte("acc_" + name),
			Rolelist:    []int64{roleID},
			Status:      1,
		}
		rb := &uproto.RoleBase{
			Const0:       1,
			Id:           roleID,
			Name:         uproto.EncodeUTF16LE(name),
			Accountid:    aid,
			Gender:       1,
			Status:       uproto.BaseStatusDefault,
			SrcClusterId: clusterID,
		}
		rd := &uproto.RoleDetail{
			Const0:     1,
			Id:         roleID,
			Prof:       2,
			Level:      80,
			WorldTid:   101,
			FightValue: 9999,
		}
		bag := &uproto.RoleBag{Money: 4242}
		task := &uproto.RoleTask{TaskData: []byte("task_cross")}
		fr := &uproto.FriendList{}
		if err := tx.Put("account", uproto.KeyOctets(aid), encodeMsgLocal(acc)); err != nil {
			return err
		}
		k := uproto.KeyI64(roleID)
		if err := tx.Put("base", k, encodeMsgLocal(rb)); err != nil {
			return err
		}
		_ = tx.Put("rolename", uproto.KeyOctets(rb.Name), k)
		if err := tx.Put("detail", k, encodeMsgLocal(rd)); err != nil {
			return err
		}
		if err := tx.Put("bag", k, encodeMsgLocal(bag)); err != nil {
			return err
		}
		if err := tx.Put("task", k, encodeMsgLocal(task)); err != nil {
			return err
		}
		return tx.Put("friends", k, encodeMsgLocal(fr))
	}); err != nil {
		t.Fatal(err)
	}
}

func loginTestPlayer(t *testing.T, ds *dualStack, aid []byte, roleID int64, uclientSID uint32, icKey, ocKey []byte) {
	t.Helper()
	if _, err := ds.gate.pc.CallRPCSync(uproto.TypeAccountLogin, &uproto.AccountLoginReq{
		Accountid:   aid,
		UclientSid:  uclientSID,
		LoginIP:     0x7f000001,
		Accountname: append([]byte("user_"), aid...),
		IcryptKey:   icKey,
		OcryptKey:   ocKey,
		ChannelID:   1,
	}, 4*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = waitCrossProto(t, ds.gate, uproto.TypeOnlineAnnounce)

	_ = ds.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid:     roleID,
		LineID:     1,
		GateID:     1,
		UclientSid: uclientSID,
		ChannelID:  1,
	})
	_ = waitCrossProto(t, ds.line, uproto.TypePlayerLogin)
	_ = ds.line.pc.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result:     0,
		Roleid:     roleID,
		SrcLineID:  1,
		UclientSid: uclientSID,
		GateID:     1,
		Level:      80,
		Prof:       2,
		Gender:     1,
	})
	_ = waitCrossProto(t, ds.gate, uproto.TypePlayerLoginRe)
}

func TestDualModeCrossPlatformTransferAndCamp(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	cross.ctrl.platform.SetMatchSize(1)

	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())

	// 1. Wait for LoadExchange handshake (Home <-> Cross)
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !home.ctrl.CanCross() {
		t.Fatal("home.CanCross() did not become true after LoadExchange")
	}
	if cid := home.ctrl.centralClusterID.Load(); cid != 100 {
		t.Fatalf("centralClusterID = %d, want 100", cid)
	}

	// Verify Camp Init + JoinCampToCentral + SyncCentralCampInfo
	_ = home.line.pc.SendProto(uproto.TypeJoinCampToCentral, &uproto.JoinCampToCentral{
		Roleid:    204801,
		ClusterID: 2,
		CampID:    1,
		Boom:      50,
	})
	// The reply is not forwarded to the GS line (gs has no JoinCampToCentral_Re
	// stub and would drop its ctrl link); the central scores reach home anyway.
	deadline = time.Now().Add(6 * time.Second)
	for {
		home.ctrl.camp.mu.RLock()
		ci := home.ctrl.camp.camps[1]
		home.ctrl.camp.mu.RUnlock()
		if ci.Boom == 50 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("home camp 1 after JoinCampToCentral = %+v, want boom 50", ci)
		}
		time.Sleep(15 * time.Millisecond)
	}

	// 2. Seed & login player on Home (cluster 2)
	aid := []byte("uid_e2e_cross")
	roleID := int64(500001)
	icKey := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	ocKey := []byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	seedCrossTestPlayer(t, home.st, aid, roleID, "E2EHero", 2)
	loginTestPlayer(t, home, aid, roleID, 9001, icKey, ocKey)

	// 3. PlatformRegister -> GPlatformRegisterJudge -> Re -> MoveToCross -> PlatformTeamInvite -> Re -> ChangeCS -> PlayerChangeCS
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid:       roleID,
		PlatformType: 0, // team platform: the arena (1) registers on the C++ central (platform_arena.go)
		TID:          301,
		UclientSid:   9001,
	})
	judgeFr := waitCrossProto(t, home.line, uproto.TypeGPlatformRegisterJudge)
	var judgeReq uproto.GPlatformRegisterJudge
	if err := decodeProto(judgeFr.payload, &judgeReq); err != nil {
		t.Fatal(err)
	}
	_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{
		Retcode:      0,
		Roleid:       roleID,
		RegID:        judgeReq.RegID,
		PlatformType: 0,
		TID:          301,
	})
	regReFr := waitCrossProto(t, home.gate, uproto.TypePlatformRegisterRe)
	var regRe uproto.PlatformRegisterRe
	if decodeProto(regReFr.payload, &regRe) != nil || regRe.Retcode != 0 {
		t.Fatalf("PlatformRegisterRe failed: %+v", regRe)
	}

	invFr := waitCrossProto(t, home.gate, uproto.TypePlatformTeamInvite)
	var inv uproto.PlatformTeamInvite
	if err := decodeProto(invFr.payload, &inv); err != nil {
		t.Fatal(err)
	}
	_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
		Retcode:      0,
		Roleid:       roleID,
		PlatformType: inv.PlatformType,
		TID:          inv.TID,
		PoolID:       inv.PoolID,
		WaitTeamID:   inv.WaitTeamID,
		UclientSid:   9001,
	})
	_ = waitCrossProto(t, home.gate, uproto.TypePlatformTeamInviteStatus)

	// Cross GS receives InstanceCreate RPC for team dungeon and replies with inst 736.
	icReq := waitRPC(t, cross.line, uproto.TypeInstanceCreate, func(b []byte, m *uproto.InstanceCreateReq) error {
		return decodeProto(b, m)
	}, &uproto.InstanceCreateRes{
		Retcode:    0,
		InstanceID: 736,
	})
	if icReq.From != 1 || icReq.PlatformType != PlatformTypeTeam || icReq.WorldType != instWorldTypeTeam || icReq.TID != 301 || icReq.TeamID <= 0 {
		t.Fatalf("unexpected team InstanceCreateReq: %+v", icReq)
	}

	// Home GS receives PlayerChangeCS
	pccsFr := waitCrossProto(t, home.line, uproto.TypePlayerChangeCS)
	var pccs uproto.PlayerChangeCS
	if decodeProto(pccsFr.payload, &pccs) != nil || pccs.Flag != 1 || pccs.Roleid != roleID {
		t.Fatalf("unexpected PlayerChangeCS: %+v", pccs)
	}
	_ = home.line.pc.SendProto(uproto.TypePlayerChangeCSRe, &uproto.PlayerChangeCSRe{
		Retcode:      0,
		Roleid:       roleID,
		Flag:         1,
		PlatformType: 1,
		UclientSid:   9001,
	})

	// Home Gate receives ChangeCSRe with Random(32) + DstClusterID=100
	ccsFr := waitCrossProto(t, home.gate, uproto.TypeChangeCSRe)
	var ccsRe uproto.ChangeCSRe
	if decodeProto(ccsFr.payload, &ccsRe) != nil || ccsRe.Retcode != 0 || ccsRe.DstClusterID != 100 || len(ccsRe.Random) != 32 {
		t.Fatalf("unexpected ChangeCSRe: %+v (random len=%d)", ccsRe, len(ccsRe.Random))
	}

	// Verify home DB role is now frozen
	_ = home.st.ReadTx(func(tx *store.Tx) error {
		bRaw, _, _ := tx.Get("base", uproto.KeyI64(roleID))
		var rb uproto.RoleBase
		_ = decodeProto(bRaw, &rb)
		if (rb.Status & uproto.BaseStatusFrozen) == 0 {
			t.Fatalf("home base should be frozen, status=%d", rb.Status)
		}
		return nil
	})

	// 4. Cross Gate issues PlayerIdentityMatch RPC (Type 765) -> verifies keys & enters world on Cross!
	matchRaw, err := cross.gate.pc.CallRPCSync(uproto.TypePlayerIdentityMatch, &uproto.PlayerIdentityMatchReq{
		Accountid:    aid,
		Roleid:       roleID,
		Ip:           0x7f000001,
		Flag:         1,
		PlatformType: 1,
		SrcClusterId: 2,
		Random:       ccsRe.Random,
		UclientSid:   777,
	}, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var matchRes uproto.PlayerIdentityMatchRes
	if decodeProto(matchRaw, &matchRes) != nil || matchRes.Retcode != 0 {
		t.Fatalf("Cross PlayerIdentityMatch failed: ret=%d", matchRes.Retcode)
	}
	if matchRes.ClusterId != 100 {
		t.Fatalf("Cross PlayerIdentityMatch ClusterId = %d, want 100", matchRes.ClusterId)
	}
	if !bytes.Equal(matchRes.IcryptKey, icKey) || !bytes.Equal(matchRes.OcryptKey, ocKey) {
		t.Fatalf("RC4 keys mismatch on cross match: got ic=%x oc=%x", matchRes.IcryptKey, matchRes.OcryptKey)
	}

	// Simulate Gate's SelectRole -> PlayerLogin after client receives OnlineAnnounce.
	_ = cross.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid:     roleID,
		LineID:     0,
		GateID:     1,
		UclientSid: 777,
		Flag:       1,
	})
	loginFr := waitCrossProto(t, cross.line, uproto.TypePlayerLogin)
	var crossLogin uproto.PlayerLogin
	if decodeProto(loginFr.payload, &crossLogin) != nil || crossLogin.Flag != 1 {
		t.Fatalf("unexpected Cross PlayerLogin: %+v", crossLogin)
	}
	if crossLogin.LoginType != loginTypeTeam || crossLogin.WorldTid != 736 || crossLogin.TeamID != icReq.TeamID {
		t.Fatalf("unexpected crossLogin routing: login_type=%d world_tid=%d team_id=%d (want %d, 736, %d)",
			crossLogin.LoginType, crossLogin.WorldTid, crossLogin.TeamID, loginTypeTeam, icReq.TeamID)
	}
	_ = cross.line.pc.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result:     0,
		Roleid:     roleID,
		SrcLineID:  crossLogin.LineID,
		UclientSid: 777,
		GateID:     1,
		Level:      80,
		Prof:       2,
		Gender:     1,
	})
	_ = waitCrossProto(t, cross.gate, uproto.TypePlayerLoginRe)

	// 5. Return Trip (Flag=2): Cross -> Home!
	if !cross.ctrl.cross.InitiateChangeCS(roleID, 2, 1, 2) {
		t.Fatal("InitiateChangeCS Flag=2 failed")
	}
	retCS := waitCrossProto(t, cross.line, uproto.TypePlayerChangeCS)
	var rpccs uproto.PlayerChangeCS
	if decodeProto(retCS.payload, &rpccs) != nil || rpccs.Flag != 2 {
		t.Fatalf("expected Flag=2 PlayerChangeCS on cross line, got %+v", rpccs)
	}
	_ = cross.line.pc.SendProto(uproto.TypePlayerChangeCSRe, &uproto.PlayerChangeCSRe{
		Retcode:      0,
		Roleid:       roleID,
		Flag:         2,
		PlatformType: 1,
		UclientSid:   777,
	})
	retCCSFr := waitCrossProto(t, cross.gate, uproto.TypeChangeCSRe)
	var retCCS uproto.ChangeCSRe
	if decodeProto(retCCSFr.payload, &retCCS) != nil || retCCS.Retcode != 0 || retCCS.DstClusterID != 2 {
		t.Fatalf("expected return ChangeCSRe dst=2, got %+v", retCCS)
	}

	// Player reconnects to Home Gate via PlayerIdentityMatch
	homeMatchRaw, err := home.gate.pc.CallRPCSync(uproto.TypePlayerIdentityMatch, &uproto.PlayerIdentityMatchReq{
		Accountid:    aid,
		Roleid:       roleID,
		Ip:           0x7f000001,
		Flag:         2,
		PlatformType: 1,
		SrcClusterId: 100,
		Random:       retCCS.Random,
		UclientSid:   9002,
	}, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var homeMatch uproto.PlayerIdentityMatchRes
	if decodeProto(homeMatchRaw, &homeMatch) != nil || homeMatch.Retcode != 0 {
		t.Fatalf("Home return PlayerIdentityMatch failed: ret=%d", homeMatch.Retcode)
	}
	if homeMatch.ClusterId != 2 {
		t.Fatalf("Home return PlayerIdentityMatch ClusterId = %d, want 2", homeMatch.ClusterId)
	}

	// Simulate Home Gate SelectRole -> PlayerLogin after return KeyReestablish
	_ = home.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid:     roleID,
		LineID:     0,
		GateID:     1,
		UclientSid: 9002,
		Flag:       2,
	})
	retLoginFr := waitCrossProto(t, home.line, uproto.TypePlayerLogin)
	var retLogin uproto.PlayerLogin
	if decodeProto(retLoginFr.payload, &retLogin) != nil || retLogin.Flag != 2 {
		t.Fatalf("unexpected Home return PlayerLogin: %+v", retLogin)
	}
	_ = home.line.pc.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result:     0,
		Roleid:     roleID,
		SrcLineID:  retLogin.LineID,
		UclientSid: 9002,
		GateID:     1,
		Level:      80,
		Prof:       2,
		Gender:     1,
	})
	_ = waitCrossProto(t, home.gate, uproto.TypePlayerLoginRe)

	// Verify Home DB base is unfrozen and Cross DB cleaned up
	_ = home.st.ReadTx(func(tx *store.Tx) error {
		bRaw, _, _ := tx.Get("base", uproto.KeyI64(roleID))
		var rb uproto.RoleBase
		_ = decodeProto(bRaw, &rb)
		if (rb.Status & uproto.BaseStatusFrozen) != 0 {
			t.Fatalf("home base still frozen after return! status=%d", rb.Status)
		}
		return nil
	})
	_ = cross.st.ReadTx(func(tx *store.Tx) error {
		if _, ok, _ := tx.Get("base", uproto.KeyI64(roleID)); ok {
			t.Fatal("cross base should be deleted after Flag=2 return")
		}
		return nil
	})

	// Test PlatformCancelByGS (713) doesn't produce unknown IDs
	_ = home.line.pc.SendProto(uproto.TypePlatformCancelByGS, &uproto.PlatformCancelByGS{
		Roleid: roleID,
		Reason: 1,
		TIDs:   []int32{301},
	})
	time.Sleep(50 * time.Millisecond)

	// Verify cluster-batched PlatformTeamInvite{Roleid: 0} fan-out when player is online on Home.
	loginTestPlayer(t, home, aid, roleID, 9003, icKey, ocKey)
	_ = cross.ctrl.centralHub.SendToCluster(2, uproto.TypePlatformTeamInvite, &uproto.PlatformTeamInvite{
		Roleid:       0,
		PlatformType: 0,
		TID:          4611,
		WaitTeamID:   518,
		Timeout:      30,
		MemberList: []uproto.PlatformMemberInfo{{
			Accountid: aid,
			Roleid:    roleID,
			ClusterID: 2,
		}},
	})
	batchInvFr := waitCrossProto(t, home.gate, uproto.TypePlatformTeamInvite)
	var batchInv uproto.PlatformTeamInvite
	if decodeProto(batchInvFr.payload, &batchInv) != nil || batchInv.Roleid != roleID || batchInv.UclientSid != 9003 {
		t.Fatalf("expected fanned-out invite with role=%d usid=9003, got %+v", roleID, batchInv)
	}

	if u := home.ctrl.Stats()["unknown_ids"].(map[uint32]uint64); len(u) != 0 {
		t.Fatalf("unexpected home unknown_ids: %v", u)
	}
	if u := cross.ctrl.Stats()["unknown_ids"].(map[uint32]uint64); len(u) != 0 {
		t.Fatalf("unexpected cross unknown_ids: %v", u)
	}
}

func TestCentralHubBroadcastsLoadExchangeOnLineRegister(t *testing.T) {
	cCfg := DefaultConfig()
	cCfg.ClusterID = 100
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = "127.0.0.1:1"
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = ""
	cCfg.HestiaAddr = ""
	cCfg.CentralCS = true
	cCfg.CentralCtrlListen = "127.0.0.1:0"
	cCfg.GateVersion = 17859
	cCfg.DataDataVersion = 229089
	cCfg.DataStructVersion = 1
	cCfg.TaskDataVersion = 231332
	cCfg.TaskStructVersion = 101

	srv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })

	// Cluster peer connects BEFORE any GS line registers.
	peer := dialCrossTestPeer(t, srv.centralHub.Addr().String())
	initFr := waitCrossProto(t, peer, uproto.TypeLoadExchange)
	var initMsg uproto.LoadExchange
	if err := decodeProto(initFr.payload, &initMsg); err != nil {
		t.Fatal(err)
	}
	if len(initMsg.LineStatus) != 0 {
		t.Fatalf("expected 0 lines on initial connect, got %d", len(initMsg.LineStatus))
	}

	// Register cluster peer so BroadcastClusters targets it.
	// onCentralServerFrame must NOT echo LoadExchange back (C++ ctrl echoes LoadExchange, which causes a ping-pong loop).
	_ = peer.pc.SendProto(uproto.TypeLoadExchange, &uproto.LoadExchange{
		ClusterID:         1,
		GateVersion:       17859,
		DataDataVersion:   229089,
		DataStructVersion: 1,
		TaskDataVersion:   231332,
		TaskStructVersion: 101,
		ServerLimit:       3000,
	})
	time.Sleep(50 * time.Millisecond)

	// Now register GS line 1 and verify CentralHub broadcasts LoadExchange with 1 line.
	line := dialCrossTestPeer(t, srv.lines.Addr().String())
	_ = line.pc.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{
		ID:                1,
		PlayerLimit:       500,
		DataDataVersion:   229089,
		DataStructVersion: 1,
		TaskDataVersion:   231332,
		TaskStructVersion: 101,
	})
	_ = waitCrossProto(t, line, uproto.TypeLineRegister)

	updFr := waitCrossProto(t, peer, uproto.TypeLoadExchange)
	var updMsg uproto.LoadExchange
	if err := decodeProto(updFr.payload, &updMsg); err != nil {
		t.Fatal(err)
	}
	if len(updMsg.LineStatus) != 1 || updMsg.ServerLimit != 500 {
		t.Fatalf("expected 1 line with limit 500 after LineRegister, got lines=%d limit=%d",
			len(updMsg.LineStatus), updMsg.ServerLimit)
	}
}

func connectCentralClusterPeer(t *testing.T, cross *dualStack, clusterID int32) *crossTestPeer {
	t.Helper()
	peer := dialCrossTestPeer(t, cross.ctrl.centralHub.Addr().String())
	_ = waitCrossProto(t, peer, uproto.TypeLoadExchange)
	_ = peer.pc.SendProto(uproto.TypeLoadExchange, &uproto.LoadExchange{
		ClusterID:         clusterID,
		GateVersion:       17859,
		DataDataVersion:   229089,
		DataStructVersion: 1,
		TaskDataVersion:   231332,
		TaskStructVersion: 101,
		ServerLimit:       3000,
	})
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		found := false
		for _, id := range cross.ctrl.centralHub.ConnectedClusterIDs() {
			if id == clusterID {
				found = true
				break
			}
		}
		if found {
			return peer
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("cluster %d did not register with CentralHub", clusterID)
	return nil
}

func makeCrossTestPlayerData(aid []byte, roleID int64, name string, srcClusterID int32) uproto.AccountPlayerData {
	return uproto.AccountPlayerData{
		Account: uproto.Account{
			Accountname: []byte("acc_" + name),
			Rolelist:    []int64{roleID},
			Status:      1,
		},
		Base: uproto.RoleBase{
			Const0:        1,
			Id:            roleID,
			Name:          uproto.EncodeUTF16LE(name),
			Accountid:     aid,
			Gender:        1,
			Status:        uproto.BaseStatusDefault,
			SrcClusterId:  srcClusterID,
			DataTimestamp: 100,
		},
		Detail: uproto.RoleDetail{
			Const0:     1,
			Id:         roleID,
			Prof:       2,
			Level:      80,
			WorldTid:   101,
			FightValue: 9999,
		},
		Bag:  uproto.RoleBag{Money: 4242},
		Task: uproto.RoleTask{TaskData: []byte("task_cross")},
	}
}

func setTestCrossRoute(cross *dualStack, roleID int64, srcClusterID int32) {
	cm := cross.ctrl.centralInstMgr()
	cm.mu.Lock()
	cm.byRole[roleID] = centralRoleRoute{
		PlatformType: 2,
		TID:          736,
		LineID:       1,
		InstID:       9001,
		SrcClusterID: srcClusterID,
		LoginType:    loginTypeBattle,
	}
	cm.mu.Unlock()
}

func TestCrossReturnPreservesSrcClusterAndPeerIP(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	homePeer := connectCentralClusterPeer(t, cross, 1)

	const (
		roleID     int64 = 3001
		peerIP     int32 = -2062170274 // C++ sockaddr_in.sin_addr.s_addr (LE)
		gateBigEnd int32 = 1590105477  // Go gate ipv4ToInt32 (BE)
	)
	aid := []byte("aid_ip_test")
	rnd := bytes.Repeat([]byte{0x42}, 32)
	setTestCrossRoute(cross, roleID, 1)

	_ = homePeer.pc.SendProto(uproto.TypeSendDataAndIdentity, &uproto.SendDataAndIdentity{
		Accountid:     aid,
		Roleid:        roleID,
		Flag:          1,
		PlatformType:  2,
		SrcClusterID:  1,
		IP:            peerIP,
		IcryptKey:     bytes.Repeat([]byte{0x11}, 16),
		OcryptKey:     bytes.Repeat([]byte{0x22}, 16),
		Accountname:   []byte("user_ip"),
		Random:        rnd,
		Data:          makeCrossTestPlayerData(aid, roleID, "IpHero", 1),
		DataTimestamp: 100,
		LoginTime:     1700000000,
		ChannelID:     1,
	})
	reFr := waitCrossProto(t, homePeer, uproto.TypeSendDataAndIdentityRe)
	var re uproto.SendDataAndIdentityRe
	if decodeProto(reFr.payload, &re) != nil || re.Retcode != 0 {
		t.Fatalf("expected flag=1 SendDataAndIdentityRe rc=0, got %+v", re)
	}

	matchRaw, err := cross.gate.pc.CallRPCSync(uproto.TypePlayerIdentityMatch, &uproto.PlayerIdentityMatchReq{
		Accountid:    aid,
		Roleid:       roleID,
		Ip:           gateBigEnd,
		Flag:         1,
		PlatformType: 2,
		SrcClusterId: 1,
		Random:       rnd,
		UclientSid:   501,
	}, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var mres uproto.PlayerIdentityMatchRes
	if decodeProto(matchRaw, &mres) != nil || mres.Retcode != 0 {
		t.Fatalf("PlayerIdentityMatch failed: %+v", mres)
	}

	_ = cross.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid: roleID, GateID: 1, UclientSid: 501, Flag: 1,
	})
	loginFr := waitCrossProto(t, cross.line, uproto.TypePlayerLogin)
	var login uproto.PlayerLogin
	_ = decodeProto(loginFr.payload, &login)
	_ = cross.line.pc.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result: 0, Roleid: roleID, SrcLineID: login.LineID, UclientSid: 501, GateID: 1, Level: 80, Prof: 2, Gender: 1,
	})
	_ = waitCrossProto(t, cross.gate, uproto.TypePlayerLoginRe)
	_ = waitCrossProto(t, homePeer, uproto.TypeRemoteLoginQuery)

	if !cross.ctrl.cross.InitiateChangeCS(roleID, 2, 0, 1) {
		t.Fatal("InitiateChangeCS flag=2 failed")
	}
	_ = waitCrossProto(t, cross.line, uproto.TypePlayerChangeCS)
	_ = cross.line.pc.SendProto(uproto.TypePlayerChangeCSRe, &uproto.PlayerChangeCSRe{
		Retcode: 0, Roleid: roleID, Flag: 2, PlatformType: 0, UclientSid: 501,
	})
	outFr := waitCrossProto(t, homePeer, uproto.TypeSendDataAndIdentity)
	var out uproto.SendDataAndIdentity
	if err := decodeProto(outFr.payload, &out); err != nil {
		t.Fatal(err)
	}
	if out.SrcClusterID != 100 {
		t.Fatalf("flag=2 SrcClusterID = %d, want 100", out.SrcClusterID)
	}
	if out.IP != peerIP {
		t.Fatalf("flag=2 IP = %d, want peer wire-order IP %d (got Go BE %d?)", out.IP, peerIP, gateBigEnd)
	}
}

func TestCentralFlag3RejectWithoutInstanceAndRemoteLoginQueryWithInstance(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	homePeer := connectCentralClusterPeer(t, cross, 1)

	const roleID int64 = 3002
	aid := []byte("aid_flag3")
	rnd := bytes.Repeat([]byte{0x55}, 32)
	seedCrossTestPlayer(t, cross.st, aid, roleID, "Flag3Hero", 1)

	// 1. No active cross instance -> reject flag=3 with rc=159 and no pendingIdentity.
	_ = homePeer.pc.SendProto(uproto.TypeSendDataAndIdentity, &uproto.SendDataAndIdentity{
		Accountid:    aid,
		Roleid:       roleID,
		Flag:         3,
		SrcClusterID: 1,
		Random:       rnd,
	})
	reFr := waitCrossProto(t, homePeer, uproto.TypeSendDataAndIdentityRe)
	var re uproto.SendDataAndIdentityRe
	if decodeProto(reFr.payload, &re) != nil || re.Retcode != 159 || re.Flag != 3 {
		t.Fatalf("expected flag=3 SendDataAndIdentityRe rc=159, got %+v", re)
	}
	cross.ctrl.cross.mu.Lock()
	_, hasIdent := cross.ctrl.cross.pendingIdentities[string(aid)]
	cross.ctrl.cross.mu.Unlock()
	if hasIdent {
		t.Fatal("pendingIdentity must not be created when flag=3 is rejected")
	}

	// 2. With active cross instance -> accept flag=3 and send RemoteLoginQuery on PlayerLoginRe.
	setTestCrossRoute(cross, roleID, 1)
	_ = homePeer.pc.SendProto(uproto.TypeSendDataAndIdentity, &uproto.SendDataAndIdentity{
		Accountid:    aid,
		Roleid:       roleID,
		Flag:         3,
		SrcClusterID: 1,
		IcryptKey:    bytes.Repeat([]byte{0x12}, 16),
		OcryptKey:    bytes.Repeat([]byte{0x34}, 16),
		Accountname:  []byte("user_f3"),
		Random:       rnd,
		LoginTime:    1700000001,
		ChannelID:    1,
	})
	reFr2 := waitCrossProto(t, homePeer, uproto.TypeSendDataAndIdentityRe)
	var re2 uproto.SendDataAndIdentityRe
	if decodeProto(reFr2.payload, &re2) != nil || re2.Retcode != 0 || re2.Flag != 3 {
		t.Fatalf("expected flag=3 SendDataAndIdentityRe rc=0 with active route, got %+v", re2)
	}

	matchRaw, err := cross.gate.pc.CallRPCSync(uproto.TypePlayerIdentityMatch, &uproto.PlayerIdentityMatchReq{
		Accountid:    aid,
		Roleid:       roleID,
		Ip:           0x7f000001,
		Flag:         3,
		SrcClusterId: 1,
		Random:       rnd,
		UclientSid:   502,
	}, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var mres uproto.PlayerIdentityMatchRes
	if decodeProto(matchRaw, &mres) != nil || mres.Retcode != 0 {
		t.Fatalf("flag=3 PlayerIdentityMatch failed: %+v", mres)
	}

	_ = cross.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid: roleID, GateID: 1, UclientSid: 502, Flag: 3,
	})
	loginFr := waitCrossProto(t, cross.line, uproto.TypePlayerLogin)
	var login uproto.PlayerLogin
	_ = decodeProto(loginFr.payload, &login)
	_ = cross.line.pc.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result: 0, Roleid: roleID, SrcLineID: login.LineID, UclientSid: 502, GateID: 1, Level: 80, Prof: 2, Gender: 1,
	})
	_ = waitCrossProto(t, cross.gate, uproto.TypePlayerLoginRe)

	rlqFr := waitCrossProto(t, homePeer, uproto.TypeRemoteLoginQuery)
	var rlq uproto.RemoteLoginQuery
	if decodeProto(rlqFr.payload, &rlq) != nil || rlq.Retcode != 0 || rlq.Roleid != roleID || rlq.Flag != 3 {
		t.Fatalf("expected RemoteLoginQuery{rc=0 role=%d flag=3}, got %+v", roleID, rlq)
	}
}

func TestCentralPlayerLoginRouteNoneRefused(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	homePeer := connectCentralClusterPeer(t, cross, 1)

	const roleID int64 = 3003
	aid := []byte("aid_none")
	rnd := bytes.Repeat([]byte{0x66}, 32)
	seedCrossTestPlayer(t, cross.st, aid, roleID, "NoneHero", 1)

	_ = homePeer.pc.SendProto(uproto.TypeSendDataAndIdentity, &uproto.SendDataAndIdentity{
		Accountid:    aid,
		Roleid:       roleID,
		Flag:         1,
		SrcClusterID: 1,
		IcryptKey:    bytes.Repeat([]byte{0x13}, 16),
		OcryptKey:    bytes.Repeat([]byte{0x35}, 16),
		Accountname:  []byte("user_none"),
		Random:       rnd,
		Data:         makeCrossTestPlayerData(aid, roleID, "NoneHero", 1),
		LoginTime:    1700000002,
		ChannelID:    1,
	})
	_ = waitCrossProto(t, homePeer, uproto.TypeSendDataAndIdentityRe)

	matchRaw, err := cross.gate.pc.CallRPCSync(uproto.TypePlayerIdentityMatch, &uproto.PlayerIdentityMatchReq{
		Accountid:    aid,
		Roleid:       roleID,
		Ip:           0x7f000001,
		Flag:         1,
		SrcClusterId: 1,
		Random:       rnd,
		UclientSid:   503,
	}, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var mres uproto.PlayerIdentityMatchRes
	if decodeProto(matchRaw, &mres) != nil || mres.Retcode != 0 {
		t.Fatalf("PlayerIdentityMatch failed: %+v", mres)
	}

	_ = cross.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid: roleID, GateID: 1, UclientSid: 503, Flag: 1,
	})
	reFr := waitCrossProto(t, cross.gate, uproto.TypePlayerLoginRe)
	var re uproto.PlayerLoginRe
	if decodeProto(reFr.payload, &re) != nil || re.Result != 28 {
		t.Fatalf("expected PlayerLoginRe Result=28 for routeNone, got %+v", re)
	}
	rlqFr := waitCrossProto(t, homePeer, uproto.TypeRemoteLoginQuery)
	var rlq uproto.RemoteLoginQuery
	if decodeProto(rlqFr.payload, &rlq) != nil || rlq.Retcode != 28 || rlq.Roleid != roleID || rlq.Flag != 1 {
		t.Fatalf("expected RemoteLoginQuery{rc=28 role=%d flag=1}, got %+v", roleID, rlq)
	}
	select {
	case fr := <-cross.line.ch:
		if fr.typeID == uproto.TypePlayerLogin {
			t.Fatal("PlayerLogin for routeNone must not be forwarded to cross line")
		}
	case <-time.After(50 * time.Millisecond):
	}
}

func TestCentralFlag2FailKicksAndCleansUp(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	homePeer := connectCentralClusterPeer(t, cross, 1)

	const roleID int64 = 3004
	aid := []byte("aid_f2fail")
	rnd := bytes.Repeat([]byte{0x77}, 32)
	setTestCrossRoute(cross, roleID, 1)

	_ = homePeer.pc.SendProto(uproto.TypeSendDataAndIdentity, &uproto.SendDataAndIdentity{
		Accountid:     aid,
		Roleid:        roleID,
		Flag:          1,
		PlatformType:  2,
		SrcClusterID:  1,
		IcryptKey:     bytes.Repeat([]byte{0x14}, 16),
		OcryptKey:     bytes.Repeat([]byte{0x36}, 16),
		Accountname:   []byte("user_f2fail"),
		Random:        rnd,
		Data:          makeCrossTestPlayerData(aid, roleID, "F2FailHero", 1),
		DataTimestamp: 100,
		LoginTime:     1700000003,
		ChannelID:     1,
	})
	_ = waitCrossProto(t, homePeer, uproto.TypeSendDataAndIdentityRe)

	matchRaw, err := cross.gate.pc.CallRPCSync(uproto.TypePlayerIdentityMatch, &uproto.PlayerIdentityMatchReq{
		Accountid:    aid,
		Roleid:       roleID,
		Ip:           0x7f000001,
		Flag:         1,
		PlatformType: 2,
		SrcClusterId: 1,
		Random:       rnd,
		UclientSid:   504,
	}, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var mres uproto.PlayerIdentityMatchRes
	if decodeProto(matchRaw, &mres) != nil || mres.Retcode != 0 {
		t.Fatalf("PlayerIdentityMatch failed: %+v", mres)
	}

	_ = cross.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid: roleID, GateID: 1, UclientSid: 504, Flag: 1,
	})
	loginFr := waitCrossProto(t, cross.line, uproto.TypePlayerLogin)
	var login uproto.PlayerLogin
	_ = decodeProto(loginFr.payload, &login)
	_ = cross.line.pc.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result: 0, Roleid: roleID, SrcLineID: login.LineID, UclientSid: 504, GateID: 1, Level: 80, Prof: 2, Gender: 1,
	})
	_ = waitCrossProto(t, cross.gate, uproto.TypePlayerLoginRe)

	if !cross.ctrl.cross.InitiateChangeCS(roleID, 2, 0, 1) {
		t.Fatal("InitiateChangeCS flag=2 failed")
	}
	_ = waitCrossProto(t, cross.line, uproto.TypePlayerChangeCS)
	_ = cross.line.pc.SendProto(uproto.TypePlayerChangeCSRe, &uproto.PlayerChangeCSRe{
		Retcode: 0, Roleid: roleID, Flag: 2, PlatformType: 0, UclientSid: 504,
	})
	_ = waitCrossProto(t, homePeer, uproto.TypeSendDataAndIdentity)

	_ = homePeer.pc.SendProto(uproto.TypeSendDataAndIdentityRe, &uproto.SendDataAndIdentityRe{
		Retcode:      162,
		Accountid:    aid,
		Roleid:       roleID,
		Flag:         2,
		DstClusterID: 1,
	})
	kickFr := waitCrossProto(t, cross.gate, uproto.TypeKickoutAccount)
	var kick uproto.KickoutAccount
	if decodeProto(kickFr.payload, &kick) != nil || kick.Cause != 162 || kick.UclientSid != 504 {
		t.Fatalf("expected KickoutAccount cause=162 usid=504, got %+v", kick)
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		var exists bool
		_ = cross.st.ReadTx(func(tx *store.Tx) error {
			_, exists, _ = tx.Get("base", uproto.KeyI64(roleID))
			return nil
		})
		if !exists {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("cross DB base row should be deleted after flag=2 failTransfer")
}

func TestPlatformDeQueueNotifyDirectionFlags(t *testing.T) {
	// 1. Cross -> Home must send Flag=2 (platformDeQueueCrossToHome).
	cross := startDualClusterStack(t, 100, true, "")
	cross.ctrl.centralInstMgr().setTestTeamTemplates(
		map[int32]teamInstTemplate{
			5374: {TID: 5374, MaxMembers: 5, NotFullEnter: true},
		},
		teamWaitConfig{MinMember: 1, MaxMember: 4, MaxWait: 50 * time.Millisecond},
	)
	homePeer := connectCentralClusterPeer(t, cross, 1)

	const roleID int64 = 4001
	_ = homePeer.pc.SendProto(uproto.TypePlatformMoveToCross, &uproto.PlatformMoveToCross{
		ClusterID:    1,
		PlatformType: PlatformTypeTeam,
		TID:          5374,
		LeaderID:     roleID,
		MemberList: []uproto.PlatformMemberInfo{{
			Accountid:  []byte("aid_dq1"),
			Roleid:     roleID,
			ClusterID:  1,
			UclientSid: 101,
		}},
	})
	invFr := waitCrossProto(t, homePeer, uproto.TypePlatformTeamInvite)
	var inv uproto.PlatformTeamInvite
	if err := decodeProto(invFr.payload, &inv); err != nil {
		t.Fatal(err)
	}
	_ = homePeer.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
		Retcode:      1,
		Roleid:       roleID,
		PlatformType: PlatformTypeTeam,
		TID:          5374,
		WaitTeamID:   inv.WaitTeamID,
	})
	dqFr := waitCrossProto(t, homePeer, uproto.TypePlatformDeQueueNotify)
	var dq uproto.PlatformDeQueueNotify
	if decodeProto(dqFr.payload, &dq) != nil || dq.Flag != platformDeQueueCrossToHome || dq.Roleid != roleID || dq.TID != 5374 {
		t.Fatalf("expected Cross->Home PlatformDeQueueNotify Flag=2 role=%d tid=5374, got %+v", roleID, dq)
	}

	// 2. Home -> Cross must send Flag=1 (platformDeQueueHomeToCross).
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	centralCh := make(chan crossTestFrame, 32)
	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		pc := newPeerConn("fake-central", 1, conn)
		t.Cleanup(func() { pc.Close() })
		_ = pc.SendProto(uproto.TypeLoadExchange, &uproto.LoadExchange{
			ClusterID:         100,
			GateVersion:       17859,
			DataDataVersion:   229089,
			DataStructVersion: 1,
			TaskDataVersion:   231332,
			TaskStructVersion: 101,
		})
		readPeerFrames(pc, func(typeID uint32, payload []byte) {
			centralCh <- crossTestFrame{typeID: typeID, payload: append([]byte(nil), payload...)}
		})
	}()

	home := startDualClusterStack(t, 2, false, ln.Addr().String())
	deadline := time.Now().Add(4 * time.Second)
	for !home.ctrl.CanCross() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !home.ctrl.CanCross() {
		t.Fatal("home ctrl did not become CanCross")
	}
	_ = home.gate.pc.SendProto(uproto.TypePlatformCancel, &uproto.PlatformCancel{
		Roleid:       roleID,
		PlatformType: PlatformTypeTeam,
		TID:          5374,
		UclientSid:   102,
	})
	timer := time.After(4 * time.Second)
	for {
		select {
		case fr := <-centralCh:
			if fr.typeID == uproto.TypePlatformDeQueueNotify {
				var hdq uproto.PlatformDeQueueNotify
				if decodeProto(fr.payload, &hdq) != nil || hdq.Flag != platformDeQueueHomeToCross || hdq.Roleid != roleID || hdq.TID != 5374 {
					t.Fatalf("expected Home->Cross PlatformDeQueueNotify Flag=1 role=%d tid=5374, got %+v", roleID, hdq)
				}
				return
			}
		case <-timer:
			t.Fatal("timed out waiting for Home->Cross PlatformDeQueueNotify")
		}
	}
}
