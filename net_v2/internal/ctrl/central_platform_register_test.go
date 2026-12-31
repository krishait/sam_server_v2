package ctrl

import (
	"testing"
	"time"

	"samnet/internal/uproto"
)

// TestCentralBattleRegister: Battlefield on central matches directly without
// PlatformTeamInvite (matching original C++ BattleInstance::OnHeartBeat):
// register_re 0 back, 118 for duplicate register, cancel -> PlatformCancel_Re,
// then 2nd player match triggers DeQueueNotify + InstanceCreate -> ChangeCS -> LoginType 12.
func TestCentralBattleRegister(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	cross.ctrl.platform.SetPlatformMatchSize(PlatformTypeBattle, 2)
	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && !(home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1) {
		time.Sleep(15 * time.Millisecond)
	}
	if !home.ctrl.CanCross() {
		t.Fatal("home did not connect to central")
	}
	const tid = int32(7250)
	type pl struct {
		role int64
		usid uint32
	}
	players := []pl{{520101, 9301}, {520102, 9302}, {520103, 9303}}
	for i, p := range players {
		aid := []byte{'u', 'b', byte('0' + i)}
		seedCrossTestPlayer(t, home.st, aid, p.role, "Bt"+string(rune('A'+i)), 2)
		loginTestPlayer(t, home, aid, p.role, p.usid, nil, nil)
	}
	register := func(p pl) uproto.PlatformRegisterRe {
		t.Helper()
		_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: p.role, PlatformType: PlatformTypeBattle, TID: tid, UclientSid: p.usid})
		jf := waitProtoMatching(t, home.line, uproto.TypeGPlatformRegisterJudge, func(b []byte) bool {
			var j uproto.GPlatformRegisterJudge
			return decodeProto(b, &j) == nil && j.Roleid == p.role
		})
		var j uproto.GPlatformRegisterJudge
		_ = decodeProto(jf.payload, &j)
		_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{Roleid: p.role, RegID: j.RegID, PlatformType: PlatformTypeBattle, TID: tid})
		rf := waitProtoMatching(t, home.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
			var r uproto.PlatformRegisterRe
			return decodeProto(b, &r) == nil && r.Roleid == p.role
		})
		var re uproto.PlatformRegisterRe
		_ = decodeProto(rf.payload, &re)
		return re
	}

	if re := register(players[0]); re.Retcode != 0 || re.PoolID < 1 {
		t.Fatalf("register A = %+v", re)
	}
	if k, ok := cross.ctrl.platform.crossRegQueued(players[0].role); !ok || k.PlatformType != PlatformTypeBattle || k.TID != tid {
		t.Fatalf("A not queued on central: %+v %v", k, ok)
	}
	if re := register(players[0]); re.Retcode != errPlatformRegistered {
		t.Fatalf("second register A = %+v", re)
	}
	// A cancels: PlatformCancel_Re comes back through the home ctrl
	_ = home.gate.pc.SendProto(uproto.TypePlatformCancel, &uproto.PlatformCancel{Roleid: players[0].role, PlatformType: PlatformTypeBattle, TID: tid, UclientSid: players[0].usid})
	waitProtoMatching(t, home.gate, uproto.TypePlatformCancelRe, func(b []byte) bool {
		var c uproto.PlatformCancelRe
		return decodeProto(b, &c) == nil && c.Roleid == players[0].role && c.PlatformType == PlatformTypeBattle
	})
	if _, ok := cross.ctrl.platform.crossRegQueued(players[0].role); ok {
		t.Fatal("cancelled A still queued")
	}

	// B and C register -> direct match (no PlatformTeamInvite): InstanceCreate -> PlayerChangeCS flag 1
	instCreated := make(chan uproto.InstanceCreateReq, 1)
	go func() {
		fr := waitProtoMatching(t, cross.line, uproto.TypeInstanceCreate, func(b []byte) bool {
			return len(b) > 4
		})
		var req uproto.InstanceCreateReq
		if err := decodeProto(fr.payload[4:], &req); err != nil {
			t.Errorf("decode InstanceCreateReq: %v", err)
			return
		}
		xid := uint32(fr.payload[0])<<24 | uint32(fr.payload[1])<<16 | uint32(fr.payload[2])<<8 | uint32(fr.payload[3])
		_ = cross.line.pc.SendRPCResponse(uproto.TypeInstanceCreate, xid, &uproto.InstanceCreateRes{Retcode: 0, InstanceID: 8801})
		instCreated <- req
	}()
	if re := register(players[1]); re.Retcode != 0 {
		t.Fatalf("register B = %+v", re)
	}
	if re := register(players[2]); re.Retcode != 0 {
		t.Fatalf("register C = %+v", re)
	}
	req := <-instCreated
	if req.From != 1 || req.PlatformType != PlatformTypeBattle || req.WorldType != instWorldTypeBattle || req.TID != tid ||
		len(req.RoleList) != 1 || len(req.RoleList2) != 1 {
		t.Fatalf("unexpected Battle InstanceCreateReq = %+v", req)
	}
	for _, p := range players[1:] {
		f := waitProtoMatching(t, home.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
			var c uproto.PlayerChangeCS
			return decodeProto(b, &c) == nil && c.Roleid == p.role
		})
		var c uproto.PlayerChangeCS
		_ = decodeProto(f.payload, &c)
		if c.Flag != 1 {
			t.Fatalf("PlayerChangeCS = %+v", c)
		}
	}
	// Verify home battle registration cleared via PlatformDeQueueNotify (no PlatformTeamInvite sent)
	waitUntil(t, "home battle registration cleared after direct match", func() bool {
		return !home.ctrl.platform.battle.has(players[1].role, PlatformTypeBattle, tid)
	})
	select {
	case fr := <-home.gate.ch:
		if fr.typeID == uproto.TypePlatformTeamInvite {
			t.Fatal("Battlefield must NOT send PlatformTeamInvite")
		}
	case <-time.After(100 * time.Millisecond):
	}

	// Verify central PlayerLogin routing for Battle (LoginType=12, WorldTid=8801)
	_ = home.line.pc.SendProto(uproto.TypePlayerChangeCSRe, &uproto.PlayerChangeCSRe{
		Retcode: 0, Roleid: players[1].role, Flag: 1, PlatformType: PlatformTypeBattle, UclientSid: players[1].usid,
	})
	ccsFr := waitCrossProto(t, home.gate, uproto.TypeChangeCSRe)
	var ccs uproto.ChangeCSRe
	if err := decodeProto(ccsFr.payload, &ccs); err != nil || ccs.Retcode != 0 {
		t.Fatalf("ChangeCSRe = %+v err=%v", ccs, err)
	}
	matchRaw, err := cross.gate.pc.CallRPCSync(uproto.TypePlayerIdentityMatch, &uproto.PlayerIdentityMatchReq{
		Accountid:    []byte("ub1"),
		Roleid:       players[1].role,
		Ip:           0x7f000001,
		Flag:         1,
		PlatformType: PlatformTypeBattle,
		SrcClusterId: 2,
		Random:       ccs.Random,
		UclientSid:   8302,
	}, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var mres uproto.PlayerIdentityMatchRes
	if decodeProto(matchRaw, &mres) != nil || mres.Retcode != 0 {
		t.Fatalf("PlayerIdentityMatchRes = %+v", mres)
	}
	_ = cross.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid: players[1].role, GateID: 1, UclientSid: 8302, Flag: 1,
	})
	clFr := waitCrossProto(t, cross.line, uproto.TypePlayerLogin)
	var cl uproto.PlayerLogin
	if decodeProto(clFr.payload, &cl) != nil || cl.LoginType != loginTypeBattle || cl.WorldTid != 8801 {
		t.Fatalf("central Battle PlayerLogin = %+v, want LoginType=12 WorldTid=8801", cl)
	}
}

// TestCentralArenaInviteRefusalAndTimeout checks Arena PlatformTeamInvite
// refusal (requeues non-refuser) and 30s invite timeout (requeues acceptor,
// drops non-responder, and notifies source cluster).
func TestCentralArenaInviteRefusalAndTimeout(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	cross.ctrl.platform.SetPlatformMatchSize(PlatformTypeArena, 2)
	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())
	waitUntil(t, "connected", func() bool {
		return home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1
	})

	home.ctrl.platform.arena.templOnce.Do(func() {})
	home.ctrl.platform.arena.templ = arenaTemplate{tid: 4301, open: [][2]int32{{12 * 3600, 14 * 3600}}}
	home.ctrl.platform.arena.now = func() time.Time { return time.Date(2026, 12, 8, 12, 30, 0, 0, time.Local) }

	const tid = int32(4301)
	type pl struct {
		role int64
		usid uint32
	}
	players := []pl{{520201, 9401}, {520202, 9402}, {520203, 9403}}
	for i, p := range players {
		aid := []byte{'u', 'a', byte('0' + i)}
		seedCrossTestPlayer(t, home.st, aid, p.role, "Ar"+string(rune('A'+i)), 2)
		loginTestPlayer(t, home, aid, p.role, p.usid, nil, nil)
		home.ctrl.arena.mu.Lock()
		home.ctrl.arena.roles[p.role] = arenaRoleStats{Status: 1, WeekWin: 6, WeekTotal: 8}
		home.ctrl.arena.mu.Unlock()
	}
	registerArena := func(p pl) uproto.PlatformRegisterRe {
		t.Helper()
		_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
			Roleid: p.role, PlatformType: PlatformTypeArena, TID: tid, PoolID: 1, UclientSid: p.usid,
		})
		jf := waitProtoMatching(t, home.line, uproto.TypeGPlatformRegisterJudge, func(b []byte) bool {
			var j uproto.GPlatformRegisterJudge
			return decodeProto(b, &j) == nil && j.Roleid == p.role
		})
		var j uproto.GPlatformRegisterJudge
		_ = decodeProto(jf.payload, &j)
		_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{
			Roleid: p.role, RegID: j.RegID, PlatformType: PlatformTypeArena, TID: tid,
		})
		rf := waitProtoMatching(t, home.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
			var r uproto.PlatformRegisterRe
			return decodeProto(b, &r) == nil && r.Roleid == p.role
		})
		var re uproto.PlatformRegisterRe
		_ = decodeProto(rf.payload, &re)
		return re
	}
	waitInvite := func(p pl) uproto.PlatformTeamInvite {
		t.Helper()
		f := waitProtoMatching(t, home.gate, uproto.TypePlatformTeamInvite, func(b []byte) bool {
			var i uproto.PlatformTeamInvite
			return decodeProto(b, &i) == nil && i.Roleid == p.role
		})
		var inv uproto.PlatformTeamInvite
		_ = decodeProto(f.payload, &inv)
		return inv
	}

	// 1. A & B match -> invite; A refuses -> B back in queue, A dropped
	if re := registerArena(players[0]); re.Retcode != 0 {
		t.Fatalf("arena register A = %+v", re)
	}
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid: players[0].role, PlatformType: PlatformTypeArena, TID: tid, PoolID: 1, UclientSid: players[0].usid,
	})
	dupFr := waitProtoMatching(t, home.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
		var r uproto.PlatformRegisterRe
		return decodeProto(b, &r) == nil && r.Roleid == players[0].role
	})
	var dupRe uproto.PlatformRegisterRe
	_ = decodeProto(dupFr.payload, &dupRe)
	if dupRe.Retcode != errPlatformRegistered {
		t.Fatalf("duplicate arena register A = %+v", dupRe)
	}
	if re := registerArena(players[1]); re.Retcode != 0 {
		t.Fatalf("arena register B = %+v", re)
	}
	invA := waitInvite(players[0])
	waitInvite(players[1])
	if invA.PlatformType != PlatformTypeArena || len(invA.MemberList) != 2 {
		t.Fatalf("arena invite = %+v", invA)
	}
	_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
		Retcode: 1, Roleid: players[0].role, PlatformType: PlatformTypeArena, TID: tid,
		PoolID: invA.PoolID, WaitTeamID: invA.WaitTeamID, UclientSid: players[0].usid,
	})
	waitUntil(t, "B back in arena queue", func() bool {
		_, ok := cross.ctrl.platform.crossRegQueued(players[1].role)
		return ok
	})
	if _, ok := cross.ctrl.platform.crossRegQueued(players[0].role); ok {
		t.Fatal("refusing A still queued")
	}

	// B cancels
	_ = home.gate.pc.SendProto(uproto.TypePlatformCancel, &uproto.PlatformCancel{
		Roleid: players[1].role, PlatformType: PlatformTypeArena, TID: tid, UclientSid: players[1].usid,
	})
	waitProtoMatching(t, home.gate, uproto.TypePlatformCancelRe, func(b []byte) bool {
		var c uproto.PlatformCancelRe
		return decodeProto(b, &c) == nil && c.Roleid == players[1].role && c.PlatformType == PlatformTypeArena
	})

	// 2. Invite timeout: B accepts, C never responds -> after waitTimeout, B returns to queue and C is dropped.
	cross.ctrl.platform.mu.Lock()
	cross.ctrl.platform.creg.waitTimeout = 150 * time.Millisecond
	cross.ctrl.platform.mu.Unlock()

	if re := registerArena(players[1]); re.Retcode != 0 {
		t.Fatalf("arena register B2 = %+v", re)
	}
	if re := registerArena(players[2]); re.Retcode != 0 {
		t.Fatalf("arena register C = %+v", re)
	}
	invB2 := waitInvite(players[1])
	waitInvite(players[2])
	_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
		Retcode: 0, Roleid: players[1].role, PlatformType: PlatformTypeArena, TID: tid,
		PoolID: invB2.PoolID, WaitTeamID: invB2.WaitTeamID, UclientSid: players[1].usid,
	})

	rejFr := waitProtoMatching(t, home.gate, uproto.TypePlatformTeamInviteReject, func(b []byte) bool {
		var r uproto.PlatformTeamInviteRejectNotify
		return decodeProto(b, &r) == nil && r.WaitTeamID == invB2.WaitTeamID
	})
	var rej uproto.PlatformTeamInviteRejectNotify
	_ = decodeProto(rejFr.payload, &rej)
	if rej.RejectorID != players[2].role {
		t.Fatalf("timeout rejector = %d, want C (%d)", rej.RejectorID, players[2].role)
	}
	waitUntil(t, "acceptor B requeued on timeout", func() bool {
		_, ok := cross.ctrl.platform.crossRegQueued(players[1].role)
		return ok
	})
	if _, ok := cross.ctrl.platform.crossRegQueued(players[2].role); ok {
		t.Fatal("timed-out C still queued")
	}
	waitUntil(t, "C home arena registration cleared on timeout", func() bool {
		return !home.ctrl.platform.battle.has(players[2].role, PlatformTypeArena, tid)
	})
}

func TestCentralRegisterChecks(t *testing.T) {
	if crossRegPoolOK(PlatformTypeBattle, 0) || crossRegPoolOK(PlatformTypeBattle, 7) || !crossRegPoolOK(PlatformTypeChaosWar, 6) ||
		!crossRegPoolOK(PlatformTypeArena, 288) || crossRegPoolOK(PlatformTypeArena, 289) {
		t.Fatal("pool check")
	}
	m := &PlatformManager{srv: &Server{}, matchSizes: map[int32]int{}}
	if m.crossRegMatchSize(PlatformTypeArena) != 6 || m.crossRegMatchSize(PlatformTypeBattle) != 20 || m.crossRegMatchSize(PlatformTypeChaosWar) != 10 {
		t.Fatal("default match sizes")
	}
	if n := m.crossRegMatchSize(PlatformTypeEachBirth); n != 10 {
		t.Fatalf("default size of the transformation battle %d", n)
	}
	m.srv.cfg.BattleMemberCount, m.srv.cfg.ChaosWarMemberCount, m.srv.cfg.EachBirthMemberCount = 15, 30, 2
	if m.crossRegMatchSize(PlatformTypeBattle) != 30 || m.crossRegMatchSize(PlatformTypeChaosWar) != 30 ||
		m.crossRegMatchSize(PlatformTypeEachBirth) != 2 {
		t.Fatal("configured match sizes")
	}
	m.srv.cfg.EachBirthMemberCount = 11 // more than max_team_members: not used
	if n := m.crossRegMatchSize(PlatformTypeEachBirth); n != 10 {
		t.Fatalf("too large size of the transformation battle: %d", n)
	}
}

func TestCentralMatchSizeFromTemplateAndCancel(t *testing.T) {
	srv := &Server{cfg: Config{CentralCS: true}}
	srv.centralInstMgr().setTestTemplates(
		map[int32]centralInstTemplate{6779: {TID: 6779, InstType: 7, Max: 5}},
		map[int32]centralInstTemplate{
			10807: {TID: 10807, InstType: 8, Max: 2},
			7250:  {TID: 7250, InstType: 8, Max: 8},
		},
	)
	m := &PlatformManager{srv: srv, matchSizes: map[int32]int{}}
	if got := m.crossRegMatchSizeFor(PlatformTypeBattle, 6779); got != 10 {
		t.Fatalf("battle 6779 match size = %d, want 10", got)
	}
	if got := m.crossRegMatchSizeFor(PlatformTypeChaosWar, 10807); got != 2 {
		t.Fatalf("chaos 10807 match size = %d, want 2", got)
	}
	if got := m.crossRegMatchSizeFor(PlatformTypeChaosWar, 7250); got != 8 {
		t.Fatalf("chaos 7250 match size = %d, want 8", got)
	}
	srv.cfg.BattleMemberCount = 15 // larger than template 5 -> capped at 2*5=10
	if got := m.crossRegMatchSizeFor(PlatformTypeBattle, 6779); got != 10 {
		t.Fatalf("battle 6779 capped match size = %d, want 10", got)
	}
	srv.cfg.BattleMemberCount = 2 // smaller than template 5 -> 2*2=4
	if got := m.crossRegMatchSizeFor(PlatformTypeBattle, 6779); got != 4 {
		t.Fatalf("battle 6779 override match size = %d, want 4", got)
	}

	// Verify centralHandleCancel removes a queued player (C++ PlatformCancel 705).
	key := crossRegKey{PlatformType: PlatformTypeBattle, TID: 6779, PoolID: 6}
	m.creg.init()
	m.creg.queues[key] = []*crossRegTeam{{
		cluster: 1,
		leader:  4242,
		members: []uproto.PlatformMemberInfo{{Roleid: 4242, ClusterID: 1}},
		key:     key,
	}}
	m.creg.roles[4242] = key
	m.centralHandleCancel(nil, encodeMsgLocal(&uproto.PlatformCancel{
		Roleid:       4242,
		PlatformType: PlatformTypeBattle,
		TID:          6779,
	}))
	if _, ok := m.creg.roles[4242]; ok || len(m.creg.queues[key]) != 0 {
		t.Fatalf("role 4242 still queued after centralHandleCancel")
	}
}
