package ctrl

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"testing"
	"time"

	"samnet/internal/uproto"
)

func waitRPC[T any](t *testing.T, peer *crossTestPeer, typeID uint32, dec func([]byte, *T) error, resp gnetEncoder) T {
	t.Helper()
	fr := waitProtoMatching(t, peer, typeID, func(b []byte) bool { return len(b) > 4 })
	var req T
	if err := dec(fr.payload[4:], &req); err != nil {
		t.Fatalf("decode rpc %d: %v", typeID, err)
	}
	xid := binary.BigEndian.Uint32(fr.payload[:4])
	if err := peer.pc.SendRPCResponse(typeID, xid, resp); err != nil {
		t.Fatalf("send rpc response %d: %v", typeID, err)
	}
	return req
}

func completeCrossLogin(t *testing.T, home, cross *dualStack, aid []byte, roleID int64, homeUSID, crossUSID uint32, platformType int32) uproto.PlayerLogin {
	t.Helper()
	_ = home.line.pc.SendProto(uproto.TypePlayerChangeCSRe, &uproto.PlayerChangeCSRe{
		Retcode: 0, Roleid: roleID, Flag: 1, PlatformType: platformType, UclientSid: homeUSID,
	})
	ccsFr := waitProtoMatching(t, home.gate, uproto.TypeChangeCSRe, func(b []byte) bool {
		var r uproto.ChangeCSRe
		return decodeProto(b, &r) == nil && r.Roleid == roleID
	})
	var ccs uproto.ChangeCSRe
	_ = decodeProto(ccsFr.payload, &ccs)
	if ccs.Retcode != 0 || len(ccs.Random) != 32 {
		t.Fatalf("ChangeCSRe role=%d = %+v", roleID, ccs)
	}
	matchRaw, err := cross.gate.pc.CallRPCSync(uproto.TypePlayerIdentityMatch, &uproto.PlayerIdentityMatchReq{
		Accountid:    aid,
		Roleid:       roleID,
		Ip:           0x7f000001,
		Flag:         1,
		PlatformType: platformType,
		SrcClusterId: 2,
		Random:       ccs.Random,
		UclientSid:   crossUSID,
	}, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var mres uproto.PlayerIdentityMatchRes
	if decodeProto(matchRaw, &mres) != nil || mres.Retcode != 0 {
		t.Fatalf("PlayerIdentityMatch role=%d = %+v", roleID, mres)
	}
	_ = cross.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid: roleID, GateID: 1, UclientSid: crossUSID, Flag: 1,
	})
	fr := waitProtoMatching(t, cross.line, uproto.TypePlayerLogin, func(b []byte) bool {
		var l uproto.PlayerLogin
		return decodeProto(b, &l) == nil && l.Roleid == roleID
	})
	var login uproto.PlayerLogin
	_ = decodeProto(fr.payload, &login)
	_ = cross.line.pc.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result: 0, Roleid: roleID, SrcLineID: login.LineID, UclientSid: crossUSID, GateID: 1, Level: 80, Prof: 2, Gender: 1,
	})
	_ = waitProtoMatching(t, cross.gate, uproto.TypePlayerLoginRe, func(b []byte) bool {
		var l uproto.PlayerLoginRe
		return decodeProto(b, &l) == nil && l.Roleid == roleID
	})
	_ = cross.gate.pc.SendProto(uproto.TypeEnterWorld, &uproto.EnterWorld{
		Roleid: roleID, GateID: 1, UclientSid: crossUSID,
	})
	_ = waitProtoMatching(t, cross.gate, uproto.TypePlayerStatusNotify, func(b []byte) bool {
		var n uproto.PlayerStatusNotify
		return decodeProto(b, &n) == nil && n.Roleid == roleID
	})
	if login.TeamID > 0 {
		_ = waitProtoMatching(t, cross.gate, uproto.TypeTeamListNotify, func(b []byte) bool {
			var tl uproto.TeamListNotify
			return decodeProto(b, &tl) == nil && tl.TeamID == login.TeamID
		})
	}
	return login
}

func TestJudgeTimeDateAndCentralRegisterChecks(t *testing.T) {
	now := time.Date(2026, 12, 13, 19, 30, 0, 0, time.Local) // Sunday (Wday=0)

	if !judgeTimeDate(baseDataTm{}, baseDataTm{}, now, 0) {
		t.Fatal("type 0 should always be open")
	}
	// Type 1: absolute
	if !judgeTimeDate(baseDataTm{Year: 2026, Month: 12, Day: 13, Hour: 19, Min: 0}, baseDataTm{Year: 2026, Month: 12, Day: 13, Hour: 20, Min: 0}, now, 1) {
		t.Fatal("type 1 inside window")
	}
	if judgeTimeDate(baseDataTm{Year: 2026, Month: 12, Day: 14, Hour: 19, Min: 0}, baseDataTm{Year: 2026, Month: 12, Day: 14, Hour: 20, Min: 0}, now, 1) {
		t.Fatal("type 1 outside window")
	}
	// Type 2: monthly
	if !judgeTimeDate(baseDataTm{Day: 13, Hour: 18}, baseDataTm{Day: 14, Hour: 1}, now, 2) {
		t.Fatal("type 2 inside window")
	}
	// Type 3: weekly
	if !judgeTimeDate(baseDataTm{Wday: 0, Hour: 19}, baseDataTm{Wday: 0, Hour: 20}, now, 3) {
		t.Fatal("type 3 inside Sunday window")
	}
	if judgeTimeDate(baseDataTm{Wday: 1, Hour: 19}, baseDataTm{Wday: 1, Hour: 20}, now, 3) {
		t.Fatal("type 3 outside Monday window")
	}
	// Type 4: daily including overnight wrap
	if !judgeTimeDate(baseDataTm{Hour: 19, Min: 0}, baseDataTm{Hour: 19, Min: 59}, now, 4) {
		t.Fatal("type 4 inside daily window")
	}
	if !judgeTimeDate(baseDataTm{Hour: 19, Min: 0}, baseDataTm{Hour: 2, Min: 0}, now, 4) {
		t.Fatal("type 4 inside overnight window")
	}
	if judgeTimeDate(baseDataTm{Hour: 20, Min: 0}, baseDataTm{Hour: 21, Min: 0}, now, 4) {
		t.Fatal("type 4 outside daily window")
	}

	// Register checks: 116 (unknown tid), 390 (closed time), 119 (queue cap).
	cross := startDualClusterStack(t, 100, true, "")
	cm := cross.ctrl.centralInstMgr()
	cm.nowFn = func() time.Time { return now }
	cm.setTestTemplates(
		map[int32]centralInstTemplate{
			7250: {TID: 7250, InstType: 7, OpenSlots: []dynamicOpenSlot{{OpenTimeType: 4, Start: baseDataTm{Hour: 10}, End: baseDataTm{Hour: 11}}}},
			6779: {TID: 6779, InstType: 7, OpenSlots: []dynamicOpenSlot{{OpenTimeType: 4, Start: baseDataTm{Hour: 19}, End: baseDataTm{Hour: 20}}}},
		},
		map[int32]centralInstTemplate{},
	)
	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())
	waitUntil(t, "home connected to central", func() bool {
		return home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1
	})

	// Send directly via home.ctrl.central and await central's PlatformRegisterRe on home.gate (forwarded by battleRegisterReFromCross).
	seedCrossTestPlayer(t, home.st, []byte("chk1"), 700101, "ChkOne", 2)
	loginTestPlayer(t, home, []byte("chk1"), 700101, 9501, nil, nil)
	seedCrossTestPlayer(t, home.st, []byte("chk2"), 700102, "ChkTwo", 2)
	loginTestPlayer(t, home, []byte("chk2"), 700102, 9502, nil, nil)

	sendAndAwait := func(role int64, tid int32) uproto.PlatformRegisterRe {
		t.Helper()
		_ = home.ctrl.central.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
			Roleid: role, PlatformType: PlatformTypeBattle, TID: tid, PoolID: 1, ClusterID: 2,
			MemberList: []uproto.PlatformMemberInfo{{Roleid: role, ClusterID: 2}},
		})
		fr := waitProtoMatching(t, home.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
			var r uproto.PlatformRegisterRe
			return decodeProto(b, &r) == nil && r.Roleid == role && r.TID == tid
		})
		var re uproto.PlatformRegisterRe
		_ = decodeProto(fr.payload, &re)
		return re
	}

	if re := sendAndAwait(700101, 9999); re.Retcode != errPlatformNoInstance {
		t.Fatalf("unknown TID ret=%d, want 116", re.Retcode)
	}
	if re := sendAndAwait(700101, 7250); re.Retcode != errArenaNotOpen {
		t.Fatalf("closed time ret=%d, want 390", re.Retcode)
	}
	cm.maxQueue.Store(1)
	if re := sendAndAwait(700101, 6779); re.Retcode != 0 {
		t.Fatalf("first valid register ret=%d, want 0", re.Retcode)
	}
	if re := sendAndAwait(700102, 6779); re.Retcode != errPlatformQueueFull {
		t.Fatalf("queue cap exceeded ret=%d, want 119", re.Retcode)
	}
}

func TestCentralArenaAndChaosWarFlows(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	cross.ctrl.platform.SetPlatformMatchSize(PlatformTypeArena, 2)
	cross.ctrl.platform.SetPlatformMatchSize(PlatformTypeChaosWar, 2)
	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())
	waitUntil(t, "connected", func() bool {
		return home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1
	})

	// 1. Arena 3v3 flow (match size overridden to 2 -> 1v1 sides): InstanceCreate WorldType=4 + two PlatformTeams + LoginType=6.
	a1, a2 := int64(710001), int64(710002)
	seedCrossTestPlayer(t, home.st, []byte("ar1"), a1, "ArOne", 2)
	loginTestPlayer(t, home, []byte("ar1"), a1, 9601, nil, nil)
	seedCrossTestPlayer(t, home.st, []byte("ar2"), a2, "ArTwo", 2)
	loginTestPlayer(t, home, []byte("ar2"), a2, 9602, nil, nil)

	arenaDone := make(chan uproto.InstanceCreateReq, 1)
	go func() {
		arenaDone <- waitInstanceCreateRPC(t, cross.line, 7701)
	}()

	for i, r := range []int64{a1, a2} {
		_ = home.ctrl.central.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
			Roleid: r, PlatformType: PlatformTypeArena, TID: 4301, PoolID: 1, ClusterID: 2,
			MemberList: []uproto.PlatformMemberInfo{{Roleid: r, ClusterID: 2, UclientSid: uint32(9601 + i)}},
		})
		_ = waitProtoMatching(t, home.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
			var re uproto.PlatformRegisterRe
			return decodeProto(b, &re) == nil && re.Roleid == r && re.PlatformType == PlatformTypeArena
		})
	}
	for i, r := range []int64{a1, a2} {
		fr := waitProtoMatching(t, home.gate, uproto.TypePlatformTeamInvite, func(b []byte) bool {
			var inv uproto.PlatformTeamInvite
			return decodeProto(b, &inv) == nil && inv.Roleid == r
		})
		var inv uproto.PlatformTeamInvite
		_ = decodeProto(fr.payload, &inv)
		_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
			Roleid: r, PlatformType: PlatformTypeArena, TID: 4301, PoolID: 1, WaitTeamID: inv.WaitTeamID, UclientSid: uint32(9601 + i),
		})
	}
	areq := <-arenaDone
	if areq.From != 1 || areq.PlatformType != PlatformTypeArena || areq.WorldType != instWorldTypeArena ||
		areq.TeamID == 0 || areq.TeamID2 == 0 || areq.TeamID == areq.TeamID2 || len(areq.RoleList) != 1 || len(areq.RoleList2) != 1 {
		t.Fatalf("Arena InstanceCreateReq = %+v", areq)
	}
	for _, r := range []int64{a1, a2} {
		_ = waitProtoMatching(t, home.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
			var c uproto.PlayerChangeCS
			return decodeProto(b, &c) == nil && c.Roleid == r && c.PlatformType == PlatformTypeArena
		})
	}
	login1 := completeCrossLogin(t, home, cross, []byte("ar1"), a1, 9601, 7601, PlatformTypeArena)
	if login1.LoginType != loginTypeArena || login1.WorldTid != 7701 || login1.TeamID != areq.TeamID {
		t.Fatalf("Arena PlayerLogin = %+v, want LoginType=6 WorldTid=7701 TeamID=%d", login1, areq.TeamID)
	}
	if got := cross.ctrl.teams.TeamIDOf(a1); got != areq.TeamID {
		t.Fatalf("cross TeamIDOf(a1) = %d, want %d", got, areq.TeamID)
	}
	// Closing Arena converts teams back to normal (teamType 0).
	_ = cross.line.pc.SendProto(uproto.TypeInstanceDestroy, &uproto.InstanceDestroy{InstanceID: 7701})
	waitUntil(t, "arena team reverted", func() bool {
		cross.ctrl.teams.mu.RLock()
		defer cross.ctrl.teams.mu.RUnlock()
		t1 := cross.ctrl.teams.teams[areq.TeamID]
		return t1 != nil && t1.TeamType == 0
	})

	// 2. Chaos War flow: WorldType=6, LoginType=23, InstanceDestroy -> PlayerChangeCS Flag=2 + closed-instance login -> Result 28.
	c1, c2 := int64(720001), int64(720002)
	seedCrossTestPlayer(t, home.st, []byte("ch1"), c1, "ChOne", 2)
	loginTestPlayer(t, home, []byte("ch1"), c1, 9701, nil, nil)
	seedCrossTestPlayer(t, home.st, []byte("ch2"), c2, "ChTwo", 2)
	loginTestPlayer(t, home, []byte("ch2"), c2, 9702, nil, nil)

	chaosDone := make(chan uproto.InstanceCreateReq, 1)
	go func() {
		chaosDone <- waitInstanceCreateRPC(t, cross.line, 7702)
	}()
	for i, r := range []int64{c1, c2} {
		_ = home.ctrl.central.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
			Roleid: r, PlatformType: PlatformTypeChaosWar, TID: 7250, PoolID: 1, ClusterID: 2,
			MemberList: []uproto.PlatformMemberInfo{{Roleid: r, ClusterID: 2, UclientSid: uint32(9701 + i)}},
		})
		_ = waitProtoMatching(t, home.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
			var re uproto.PlatformRegisterRe
			return decodeProto(b, &re) == nil && re.Roleid == r && re.PlatformType == PlatformTypeChaosWar
		})
	}
	creq := <-chaosDone
	if creq.From != 1 || creq.PlatformType != PlatformTypeChaosWar || creq.WorldType != instWorldTypeChaosWar || len(creq.RoleList) != 2 || len(creq.RoleList2) != 0 {
		t.Fatalf("ChaosWar InstanceCreateReq = %+v", creq)
	}
	for _, r := range []int64{c1, c2} {
		_ = waitProtoMatching(t, home.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
			var c uproto.PlayerChangeCS
			return decodeProto(b, &c) == nil && c.Roleid == r && c.PlatformType == PlatformTypeChaosWar
		})
	}
	// c1 logs onto cross; c2 stays unloaded yet.
	loginC1 := completeCrossLogin(t, home, cross, []byte("ch1"), c1, 9701, 7701, PlatformTypeChaosWar)
	if loginC1.LoginType != loginTypeChaosWar || loginC1.WorldTid != 7702 {
		t.Fatalf("Chaos PlayerLogin = %+v", loginC1)
	}
	// InstanceDestroy returns online c1 home (Flag=2) and marks c2 closed (Result=28 on login).
	_ = cross.line.pc.SendProto(uproto.TypeInstanceDestroy, &uproto.InstanceDestroy{InstanceID: 7702})
	_ = waitProtoMatching(t, cross.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
		var c uproto.PlayerChangeCS
		return decodeProto(b, &c) == nil && c.Roleid == c1 && c.Flag == 2 && c.PlatformType == PlatformTypeChaosWar
	})
	_ = completeCrossLoginReturnsError(t, home, cross, []byte("ch2"), c2, 9702, 7702, PlatformTypeChaosWar, 28)
}

// TestCentralTransformBattleFlow: registration on the home cluster, the copy
// for all in one list (world type 10), the login (type 29) and the way home.
func TestCentralTransformBattleFlow(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	cross.ctrl.cfg.EachBirthMemberCount = 2
	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())
	waitUntil(t, "connected", func() bool {
		return home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1
	})
	roles := []int64{730001, 730002}
	for i, r := range roles {
		acc := []byte(fmt.Sprintf("tb%d", i+1))
		seedCrossTestPlayer(t, home.st, acc, r, fmt.Sprintf("Birth%d", i+1), 2)
		loginTestPlayer(t, home, acc, r, uint32(9801+i), nil, nil)
	}
	done := make(chan uproto.InstanceCreateReq, 1)
	go func() { done <- waitInstanceCreateRPC(t, cross.line, 7801) }()
	for i, r := range roles {
		_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
			Roleid: r, PlatformType: PlatformTypeEachBirth, TID: 13807, UclientSid: uint32(9801 + i),
		})
		judge := waitProtoMatching(t, home.line, uproto.TypeGPlatformRegisterJudge, func(b []byte) bool {
			var j uproto.GPlatformRegisterJudge
			return decodeProto(b, &j) == nil && j.Roleid == r && j.PlatformType == PlatformTypeEachBirth
		})
		var j uproto.GPlatformRegisterJudge
		_ = decodeProto(judge.payload, &j)
		_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{
			Roleid: r, RegID: j.RegID, PlatformType: j.PlatformType, TID: j.TID,
		})
		_ = waitProtoMatching(t, home.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
			var re uproto.PlatformRegisterRe
			return decodeProto(b, &re) == nil && re.Roleid == r && re.PlatformType == PlatformTypeEachBirth && re.Retcode == 0 && re.PoolID == 1
		})
	}
	req := <-done
	if req.From != 1 || req.PlatformType != PlatformTypeEachBirth || req.WorldType != instWorldTypeEachBirth || req.TID != 13807 ||
		len(req.RoleList) != 2 || len(req.RoleList2) != 0 || req.TeamID != 0 {
		t.Fatalf("InstanceCreateReq = %+v", req)
	}
	for _, r := range roles {
		_ = waitProtoMatching(t, home.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
			var c uproto.PlayerChangeCS
			return decodeProto(b, &c) == nil && c.Roleid == r && c.PlatformType == PlatformTypeEachBirth
		})
	}
	login := completeCrossLogin(t, home, cross, []byte("tb1"), roles[0], 9801, 7801, PlatformTypeEachBirth)
	if login.LoginType != loginTypeEachBirth || login.WorldTid != 7801 {
		t.Fatalf("PlayerLogin = %+v", login)
	}
	_ = cross.line.pc.SendProto(uproto.TypeInstanceDestroy, &uproto.InstanceDestroy{InstanceID: 7801})
	_ = waitProtoMatching(t, cross.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
		var c uproto.PlayerChangeCS
		return decodeProto(b, &c) == nil && c.Roleid == roles[0] && c.Flag == 2 && c.PlatformType == PlatformTypeEachBirth
	})
	_ = completeCrossLoginReturnsError(t, home, cross, []byte("tb2"), roles[1], 9802, 7802, PlatformTypeEachBirth, 28)
}

func completeCrossLoginReturnsError(t *testing.T, home, cross *dualStack, aid []byte, roleID int64, homeUSID, crossUSID uint32, platformType, wantResult int32) uproto.PlayerLoginRe {
	t.Helper()
	_ = home.line.pc.SendProto(uproto.TypePlayerChangeCSRe, &uproto.PlayerChangeCSRe{
		Retcode: 0, Roleid: roleID, Flag: 1, PlatformType: platformType, UclientSid: homeUSID,
	})
	ccsFr := waitProtoMatching(t, home.gate, uproto.TypeChangeCSRe, func(b []byte) bool {
		var r uproto.ChangeCSRe
		return decodeProto(b, &r) == nil && r.Roleid == roleID
	})
	var ccs uproto.ChangeCSRe
	_ = decodeProto(ccsFr.payload, &ccs)
	matchRaw, err := cross.gate.pc.CallRPCSync(uproto.TypePlayerIdentityMatch, &uproto.PlayerIdentityMatchReq{
		Accountid: aid, Roleid: roleID, Ip: 0x7f000001, Flag: 1, PlatformType: platformType,
		SrcClusterId: 2, Random: ccs.Random, UclientSid: crossUSID,
	}, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var mres uproto.PlayerIdentityMatchRes
	if decodeProto(matchRaw, &mres) != nil || mres.Retcode != 0 {
		t.Fatalf("PlayerIdentityMatch = %+v", mres)
	}
	_ = cross.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid: roleID, GateID: 1, UclientSid: crossUSID, Flag: 1,
	})
	fr := waitProtoMatching(t, cross.gate, uproto.TypePlayerLoginRe, func(b []byte) bool {
		var r uproto.PlayerLoginRe
		return decodeProto(b, &r) == nil && r.Roleid == roleID
	})
	var re uproto.PlayerLoginRe
	_ = decodeProto(fr.payload, &re)
	if re.Result != wantResult {
		t.Fatalf("PlayerLoginRe Result = %d, want %d", re.Result, wantResult)
	}
	return re
}

func waitInstanceCreateRPC(t *testing.T, line *crossTestPeer, instID uint32) uproto.InstanceCreateReq {
	t.Helper()
	fr := waitProtoMatching(t, line, uproto.TypeInstanceCreate, func(b []byte) bool {
		return len(b) > 4
	})
	var req uproto.InstanceCreateReq
	if err := decodeProto(fr.payload[4:], &req); err != nil {
		t.Fatalf("decode InstanceCreateReq: %v", err)
	}
	xid := uint32(fr.payload[0])<<24 | uint32(fr.payload[1])<<16 | uint32(fr.payload[2])<<8 | uint32(fr.payload[3])
	_ = line.pc.SendRPCResponse(uproto.TypeInstanceCreate, xid, &uproto.InstanceCreateRes{Retcode: 0, InstanceID: instID})
	return req
}

func TestCentralCampInstanceManager(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())
	waitUntil(t, "connected", func() bool {
		return home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1
	})

	cm := cross.ctrl.campInstMgr()
	now := time.Date(2026, 12, 13, 21, 0, 0, 0, time.Local)
	cm.nowFn = func() time.Time { return now }
	cm.setTestConfig(campBattleInstConfig{
		OpenAlways:   false,
		StartSec:     20 * 3600,
		EndSec:       22 * 3600,
		PlayerLimit:  4,
		Ratio:        20,
		MinThreshold: 0,
	})

	roles := []struct {
		id    int64
		aid   []byte
		usid  uint32
		camp  uint8
		fv    uint32
		level uint8
	}{
		{730011, []byte("ca11"), 9801, 1, 5000, 80},
		{730012, []byte("ca12"), 9802, 2, 5000, 80},
		{730013, []byte("ca13"), 9803, 1, 5000, 80},
		{730014, []byte("ca14"), 9804, 1, 5000, 60}, // layer 0 (<= 69) -> needs new instance!
	}
	for _, r := range roles {
		seedCrossTestPlayer(t, home.st, r.aid, r.id, "CampRole", 2)
		_ = home.gate.pc.SendProto(uproto.TypeRoleList, &uproto.RoleList{Handle: -1, Accountid: r.aid, UclientSid: r.usid})
		_ = waitProtoMatching(t, home.gate, uproto.TypeRoleListRe, func(b []byte) bool {
			var re uproto.RoleListRe
			return decodeProto(b, &re) == nil && re.Roleinfo.Id == r.id
		})
		loginTestPlayer(t, home, r.aid, r.id, r.usid, nil, nil)
	}

	// Verify closed time returns 538 to home gate
	closedNow := time.Date(2026, 12, 13, 12, 0, 0, 0, time.Local)
	cm.nowFn = func() time.Time { return closedNow }
	_ = home.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterCampInst, P1_64: roles[0].id, P1: 1})
	fr := waitCrossProto(t, home.gate, uproto.TypePlayerEnterCampRe)
	var closedRe uproto.PlayerEnterCampRe
	_ = decodeProto(fr.payload, &closedRe)
	if closedRe.Retcode != errCampNotOpen {
		t.Fatalf("closed camp ret=%d, want %d", closedRe.Retcode, errCampNotOpen)
	}

	// Open window: first player triggers InstanceCreate on cross.line (From=4, PlatformType=10, WorldType=9, TID=10604)
	cm.nowFn = func() time.Time { return now }
	reqCh := make(chan uproto.InstanceCreateReq, 1)
	go func() {
		reqCh <- waitInstanceCreateRPC(t, cross.line, 9201)
	}()
	_ = home.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterCampInst, P1_64: roles[0].id, P1: 1})
	req := <-reqCh
	wantParam := encodeCampInstanceParam(2, 1, 9999, roles[0].aid, 80) // FightValue 9999 from seedCrossTestPlayer
	if req.From != campInstanceFrom || req.PlatformType != campPlatformType || req.WorldType != campInstanceWorldType ||
		req.TID != campInstanceTID || !bytes.Equal(req.Param, wantParam) {
		t.Fatalf("Camp InstanceCreateReq = %+v (param=%x, want=%x)", req, req.Param, wantParam)
	}
	fr = waitCrossProto(t, home.gate, uproto.TypePlayerEnterCampRe)
	var ecRe uproto.PlayerEnterCampRe
	_ = decodeProto(fr.payload, &ecRe)
	if ecRe.Retcode != 0 {
		t.Fatalf("Camp enter ret=%d, want 0", ecRe.Retcode)
	}
	// Verify NO PlayerChangeCS was sent from cross itself (only on home.line!)
	select {
	case cfr := <-cross.line.ch:
		if cfr.typeID == uproto.TypePlayerChangeCS {
			t.Fatal("central must NOT issue PlayerChangeCS directly on PlayerEnterCamp")
		}
	case <-time.After(100 * time.Millisecond):
	}
	_ = waitProtoMatching(t, home.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
		var m uproto.PlayerChangeCS
		return decodeProto(b, &m) == nil && m.Roleid == roles[0].id && m.Flag == 1 && m.PlatformType == campPlatformType
	})

	// Duplicate enter before leaving -> 541 (errCampAlreadyIn)
	_ = home.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterCampInst, P1_64: roles[0].id, P1: 1})
	fr = waitCrossProto(t, home.gate, uproto.TypePlayerEnterCampRe)
	var dupRe uproto.PlayerEnterCampRe
	_ = decodeProto(fr.payload, &dupRe)
	if dupRe.Retcode != errCampAlreadyIn {
		t.Fatalf("duplicate camp ret=%d, want %d", dupRe.Retcode, errCampAlreadyIn)
	}

	// First player completes cross login -> receives LoginType=28, WorldTid=9201
	login0 := completeCrossLogin(t, home, cross, roles[0].aid, roles[0].id, roles[0].usid, 7801, campPlatformType)
	if login0.LoginType != loginTypeCamp || login0.WorldTid != 9201 {
		t.Fatalf("Camp PlayerLogin = %+v, want LoginType=28 WorldTid=9201", login0)
	}
	if cid := cross.ctrl.camp.GetCampID(roles[0].id); cid != 1 {
		t.Fatalf("cross CampManager.GetCampID(roles[0]) = %d, want 1", cid)
	}
	_ = waitProtoMatching(t, cross.line, uproto.TypeCampSync, func(b []byte) bool {
		var cs uproto.CampSync
		return decodeProto(b, &cs) == nil && cs.Roleid == roles[0].id && cs.CampID == 1
	})
	_ = cross.line.pc.SendProto(uproto.TypeGSyncCampInfo, &uproto.GSyncCampInfo{Roleid: roles[0].id})
	_ = waitProtoMatching(t, cross.line, uproto.TypeCampSync, func(b []byte) bool {
		var cs uproto.CampSync
		return decodeProto(b, &cs) == nil && cs.Roleid == roles[0].id && cs.CampID == 1
	})

	// Second player (camp 2, layer 1) reuses existing inst 9201 without another InstanceCreate!
	_ = home.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterCampInst, P1_64: roles[1].id, P1: 2})
	fr = waitCrossProto(t, home.gate, uproto.TypePlayerEnterCampRe)
	var ecRe2 uproto.PlayerEnterCampRe
	_ = decodeProto(fr.payload, &ecRe2)
	if ecRe2.Retcode != 0 {
		t.Fatalf("Camp 2 enter ret=%d, want 0", ecRe2.Retcode)
	}

	// Third player (camp 1, while camp1 already 50% vs 50%, no imbalance -> reuses 9201; after that camp1 is 66% vs 33% -> imbalance 33 > ratio 20).
	_ = home.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterCampInst, P1_64: roles[2].id, P1: 1})
	fr = waitCrossProto(t, home.gate, uproto.TypePlayerEnterCampRe)

	// Fourth player has level 60 (layer 0 vs inst 9201's layer 1) -> must create a NEW instance 9202!
	// Lower seed level in cross db isn't consulted before InstanceCreate because home PlayerLoginRe set Level=80; send PlayerEnterCamp directly with Level=60.
	go func() {
		reqCh <- waitInstanceCreateRPC(t, cross.line, 9202)
	}()
	_ = home.ctrl.central.SendProto(uproto.TypePlayerEnterCamp, &uproto.PlayerEnterCamp{
		Roleid: roles[3].id, Camp: 1, FightValue: 5000, ClusterID: 2, Accountid: roles[3].aid, Level: 60,
	})
	req2 := <-reqCh
	if req2.CreatorID != roles[3].id {
		t.Fatalf("layer 0 did not trigger new instance: %+v", req2)
	}
	fr = waitProtoMatching(t, home.gate, uproto.TypePlayerEnterCampRe, func(b []byte) bool {
		var r uproto.PlayerEnterCampRe
		return decodeProto(b, &r) == nil && r.Roleid == roles[3].id
	})

	// NotifyCampStatus(status=2) sends online player (roles[0]) back home (Flag=2, PlatformType=10).
	_ = cross.line.pc.SendProto(uproto.TypeNotifyCampStatus, &uproto.NotifyCampStatus{Status: 2, LineID: 1, InstID: 9201})
	_ = waitProtoMatching(t, cross.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
		var c uproto.PlayerChangeCS
		return decodeProto(b, &c) == nil && c.Roleid == roles[0].id && c.Flag == 2 && c.PlatformType == campPlatformType
	})
	_ = waitProtoMatching(t, cross.line, uproto.TypeAllCampScoreSync, func([]byte) bool { return true })

	// Logout of roles[0] on cross decrements CampInstanceManager load balance.
	_ = cross.line.pc.SendProto(uproto.TypePlayerLogout, &uproto.PlayerLogout{
		Roleid: roles[0].id, GateID: 1, UclientSid: 7801,
	})
	waitUntil(t, "roles[0] removed from CampInstanceManager", func() bool {
		return cm.getCampID(roles[0].id) == 0
	})

	// Stale reservation (reserved slot, never logged into cross):
	// immediate retry -> 541 (errCampAlreadyIn); after campEnterPendingTTL (2m) -> evicted & succeeds (0).
	_ = home.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterCampInst, P1_64: roles[1].id, P1: 2})
	fr = waitProtoMatching(t, home.gate, uproto.TypePlayerEnterCampRe, func(b []byte) bool {
		var r uproto.PlayerEnterCampRe
		return decodeProto(b, &r) == nil && r.Roleid == roles[1].id
	})
	var staleRe1 uproto.PlayerEnterCampRe
	_ = decodeProto(fr.payload, &staleRe1)
	if staleRe1.Retcode != errCampAlreadyIn {
		t.Fatalf("immediate retry before TTL ret=%d, want %d", staleRe1.Retcode, errCampAlreadyIn)
	}

	now = now.Add(3 * time.Minute)
	doneStaleCreate := make(chan struct{})
	go func() {
		defer close(doneStaleCreate)
		_ = waitInstanceCreateRPC(t, cross.line, 9203)
	}()
	_ = home.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterCampInst, P1_64: roles[1].id, P1: 2})
	<-doneStaleCreate
	fr = waitProtoMatching(t, home.gate, uproto.TypePlayerEnterCampRe, func(b []byte) bool {
		var r uproto.PlayerEnterCampRe
		return decodeProto(b, &r) == nil && r.Roleid == roles[1].id
	})
	var staleRe2 uproto.PlayerEnterCampRe
	_ = decodeProto(fr.payload, &staleRe2)
	if staleRe2.Retcode != 0 {
		t.Fatalf("retry after stale reservation eviction ret=%d, want 0", staleRe2.Retcode)
	}
}

func TestCentralTemplatesRealData(t *testing.T) {
	const dbPath = "../../../gogs_server/config/data_base.bytes"
	if _, err := os.Stat(dbPath); err != nil {
		t.Skipf("no real data_base.bytes at %s: %v", dbPath, err)
	}
	cfg := DefaultConfig()
	cfg.BaseDataPath = dbPath
	srv := &Server{cfg: cfg, ext: &extManagers{}}
	cm := srv.centralInstMgr()
	loaded, bMap, cMap := cm.templates()
	if !loaded || len(bMap) == 0 || len(cMap) == 0 {
		t.Fatalf("loaded=%v battle=%d chaos=%d", loaded, len(bMap), len(cMap))
	}
	if _, ok := bMap[6779]; !ok {
		t.Fatalf("expected battle tid 6779 in %v", bMap)
	}
	if _, ok := bMap[13807]; ok {
		t.Fatal("13807 is no battlefield") // BattleManager takes type 7 only
	}
	_, birth := cm.eachBirthTemplates()
	if s, ok := birth[13807]; !ok || len(s.OpenSlots) != 1 || s.Max != 10 || cm.eachBirthMax() != 10 {
		t.Fatalf("transformation battle 13807: %+v ok=%v", s, ok)
	}
	m := &PlatformManager{srv: srv}
	for _, c := range []struct {
		typ, hour, want int32
	}{{PlatformTypeEachBirth, 19, 0}, {PlatformTypeEachBirth, 18, errArenaNotOpen}, {PlatformTypeEachBirth, 20, errArenaNotOpen},
		{PlatformTypeBattle, 19, errPlatformNoInstance}} {
		cm.nowFn = func() time.Time { return time.Date(2026, 12, 24, int(c.hour), 30, 0, 0, time.Local) }
		if got := m.checkCentralRegisterTemplate(c.typ, 13807); got != c.want {
			t.Fatalf("register type %d at %d:30 = %d, want %d", c.typ, c.hour, got, c.want)
		}
	}
	if _, ok := cMap[7250]; !ok {
		t.Fatalf("expected chaos tid 7250 in %v", cMap)
	}

	_, teamTmpls, wcfg := cm.teamTemplates()
	if tmpl, ok := teamTmpls[4611]; !ok || tmpl.MaxMembers != 5 || !tmpl.NotFullEnter {
		t.Fatalf("unexpected team template 4611: %+v ok=%v", tmpl, ok)
	}
	if wcfg.MinMember != 1 || wcfg.MaxMember != 4 || wcfg.MaxWait != 5*time.Second {
		t.Fatalf("unexpected team wait config: %+v", wcfg)
	}

	campMgr := srv.campInstMgr()
	cCfg := campMgr.config()
	if cCfg.OpenAlways || cCfg.PlayerLimit != 200 || cCfg.Ratio != 10 || cCfg.MinThreshold != 19 {
		t.Fatalf("unexpected real CAMP_BATTLE_CONFIG = %+v", cCfg)
	}
}

func TestCentralTeamDungeonNotFullBotFillAndLeave(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	cross.ctrl.centralInstMgr().setTestTeamTemplates(
		map[int32]teamInstTemplate{
			4611: {TID: 4611, MaxMembers: 5, NotFullEnter: true},
		},
		teamWaitConfig{MinMember: 1, MaxMember: 4, MaxWait: 120 * time.Millisecond},
	)
	cross.ctrl.platform.waitTimeout = 100 * time.Millisecond

	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())
	waitUntil(t, "home connected to central", func() bool {
		return home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1
	})

	aid := []byte("uid_dungeon_botfill")
	roleID := int64(710101)
	usid := uint32(9701)
	seedCrossTestPlayer(t, home.st, aid, roleID, "SoloBotHero", 2)
	loginTestPlayer(t, home, aid, roleID, usid, nil, nil)

	// 1. Register solo for tid=4611 (MaxMembers=5, NotFullEnter=true):
	// should NOT send PlatformTeamInvite before MaxWait (120ms), then send after ~120ms.
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid: roleID, PlatformType: PlatformTypeTeam, TID: 4611, UclientSid: usid,
	})
	judgeFr := waitProtoMatching(t, home.line, uproto.TypeGPlatformRegisterJudge, func(b []byte) bool {
		var j uproto.GPlatformRegisterJudge
		return decodeProto(b, &j) == nil && j.Roleid == roleID && j.TID == 4611
	})
	var judge uproto.GPlatformRegisterJudge
	_ = decodeProto(judgeFr.payload, &judge)
	_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{
		Roleid: roleID, RegID: judge.RegID, PlatformType: PlatformTypeTeam, TID: 4611,
	})
	regFr := waitProtoMatching(t, home.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
		var r uproto.PlatformRegisterRe
		return decodeProto(b, &r) == nil && r.Roleid == roleID
	})
	var reg uproto.PlatformRegisterRe
	_ = decodeProto(regFr.payload, &reg)
	if reg.Retcode != 0 {
		t.Fatalf("PlatformRegisterRe ret=%d, want 0", reg.Retcode)
	}

	// Ensure no immediate invite within first 40ms.
	select {
	case fr := <-home.gate.ch:
		if fr.typeID == uproto.TypePlatformTeamInvite {
			t.Fatal("received PlatformTeamInvite before MaxWait elapsed")
		}
	case <-time.After(40 * time.Millisecond):
	}

	invFr := waitProtoMatching(t, home.gate, uproto.TypePlatformTeamInvite, func(b []byte) bool {
		var i uproto.PlatformTeamInvite
		return decodeProto(b, &i) == nil && i.PlatformType == PlatformTypeTeam && i.TID == 4611
	})
	var inv uproto.PlatformTeamInvite
	_ = decodeProto(invFr.payload, &inv)
	if len(inv.MemberList) != 1 {
		t.Fatalf("expected 1 member in not_full_enter invite, got %d", len(inv.MemberList))
	}

	// 2. Test invite timeout cleanup: do NOT accept inv, wait for 100ms timeout.
	rejFr := waitProtoMatching(t, home.gate, uproto.TypePlatformTeamInviteReject, func(b []byte) bool {
		var r uproto.PlatformTeamInviteRejectNotify
		return decodeProto(b, &r) == nil && r.Roleid == roleID && r.WaitTeamID == inv.WaitTeamID
	})
	var rej uproto.PlatformTeamInviteRejectNotify
	_ = decodeProto(rejFr.payload, &rej)
	if rej.RejectorID != roleID {
		t.Fatalf("timeout rejector=%d, want %d", rej.RejectorID, roleID)
	}
	waitUntil(t, "home queue cleared by PlatformDeQueueNotify after invite timeout", func() bool {
		return home.ctrl.platform.QueueCount() == 0
	})

	// 3. Re-register, accept after MaxWait, create instance WorldType=2, cross login, and InstanceLeave.
	cross.ctrl.platform.waitTimeout = 5 * time.Second
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid: roleID, PlatformType: PlatformTypeTeam, TID: 4611, UclientSid: usid,
	})
	judgeFr = waitProtoMatching(t, home.line, uproto.TypeGPlatformRegisterJudge, func(b []byte) bool {
		var j uproto.GPlatformRegisterJudge
		return decodeProto(b, &j) == nil && j.Roleid == roleID && j.RegID != judge.RegID
	})
	_ = decodeProto(judgeFr.payload, &judge)
	_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{
		Roleid: roleID, RegID: judge.RegID, PlatformType: PlatformTypeTeam, TID: 4611,
	})
	_ = waitProtoMatching(t, home.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
		var r uproto.PlatformRegisterRe
		return decodeProto(b, &r) == nil && r.Roleid == roleID
	})

	invFr = waitProtoMatching(t, home.gate, uproto.TypePlatformTeamInvite, func(b []byte) bool {
		var i uproto.PlatformTeamInvite
		return decodeProto(b, &i) == nil && i.PlatformType == PlatformTypeTeam && i.WaitTeamID != inv.WaitTeamID
	})
	_ = decodeProto(invFr.payload, &inv)

	_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
		Retcode: 0, Roleid: roleID, PlatformType: PlatformTypeTeam, TID: 4611,
		PoolID: inv.PoolID, WaitTeamID: inv.WaitTeamID, UclientSid: usid,
	})
	icReq := waitRPC(t, cross.line, uproto.TypeInstanceCreate, func(b []byte, m *uproto.InstanceCreateReq) error {
		return decodeProto(b, m)
	}, &uproto.InstanceCreateRes{
		Retcode: 0, InstanceID: 736,
	})
	if icReq.From != 1 || icReq.PlatformType != PlatformTypeTeam || icReq.WorldType != instWorldTypeTeam ||
		icReq.TID != 4611 || icReq.TeamID <= 0 || len(icReq.RoleList) != 1 {
		t.Fatalf("unexpected team dungeon InstanceCreateReq: %+v", icReq)
	}

	_ = waitProtoMatching(t, home.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
		var c uproto.PlayerChangeCS
		return decodeProto(b, &c) == nil && c.Roleid == roleID && c.Flag == 1 && c.PlatformType == PlatformTypeTeam
	})
	login := completeCrossLogin(t, home, cross, aid, roleID, usid, 9801, PlatformTypeTeam)
	if login.LoginType != loginTypeTeam || login.WorldTid != 736 || login.TeamID != icReq.TeamID {
		t.Fatalf("unexpected cross login = %+v (want LoginType=%d WorldTid=736 TeamID=%d)", login, loginTypeTeam, icReq.TeamID)
	}
	if got := cross.ctrl.teams.TeamIDOf(roleID); got != icReq.TeamID {
		t.Fatalf("cross TeamIDOf(%d) = %d, want %d after EnterWorld", roleID, got, icReq.TeamID)
	}

	// Simulate player leaving the cross dungeon instance -> Cross GS sends InstanceLeave -> Ctrl sends ChangeCS(flag=2).
	_ = cross.line.pc.SendProto(uproto.TypeInstanceLeave, &uproto.InstanceLeave{
		Roleid: roleID, InstanceID: 736,
	})
	_ = waitProtoMatching(t, cross.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
		var c uproto.PlayerChangeCS
		return decodeProto(b, &c) == nil && c.Roleid == roleID && c.Flag == 2
	})
}

func TestCentralTeamDungeonPartyBroadcastAndReject(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	cross.ctrl.centralInstMgr().setTestTeamTemplates(
		map[int32]teamInstTemplate{
			4611: {TID: 4611, MaxMembers: 5, NotFullEnter: true},
		},
		teamWaitConfig{MinMember: 1, MaxMember: 4, MaxWait: 120 * time.Millisecond},
	)
	cross.ctrl.centralInstMgr().setTestTemplates(
		map[int32]centralInstTemplate{
			6779: {TID: 6779, InstType: 7},
		},
		map[int32]centralInstTemplate{},
	)
	cross.ctrl.platform.waitTimeout = 5 * time.Second

	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())
	waitUntil(t, "home connected to central", func() bool {
		return home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1
	})

	leader := int64(710201)
	member := int64(710202)
	leadUSID := uint32(9711)
	memUSID := uint32(9712)
	seedCrossTestPlayer(t, home.st, []byte("uid_p1"), leader, "PartyLead", 2)
	loginTestPlayer(t, home, []byte("uid_p1"), leader, leadUSID, nil, nil)
	seedCrossTestPlayer(t, home.st, []byte("uid_p2"), member, "PartyMem", 2)
	loginTestPlayer(t, home, []byte("uid_p2"), member, memUSID, nil, nil)

	// Form party via TeamInvite + TeamInviteRqst.
	_ = home.gate.pc.SendProto(uproto.TypeTeamInvite, &uproto.TeamInvite{InviterID: leader, InviteeID: member})
	_ = waitRPC(t, home.gate, uproto.TypeTeamInviteRqst, func(b []byte, m *uproto.TeamInviteRqstReq) error {
		return decodeProto(b, m)
	}, &uproto.TeamInviteRqstRes{Retcode: 0})
	waitUntil(t, "party formed", func() bool {
		return home.ctrl.teams.TeamIDOf(leader) != 0 && home.ctrl.teams.TeamIDOf(member) == home.ctrl.teams.TeamIDOf(leader)
	})
	teamID := home.ctrl.teams.TeamIDOf(leader)

	awaitBothJudges := func(wantType, wantTID int32) {
		t.Helper()
		seen := map[int64]bool{}
		deadline := time.After(4 * time.Second)
		for len(seen) < 2 {
			select {
			case fr := <-home.line.ch:
				if fr.typeID != uproto.TypeGPlatformRegisterJudge {
					continue
				}
				var j uproto.GPlatformRegisterJudge
				if decodeProto(fr.payload, &j) == nil && j.PlatformType == wantType && j.TID == wantTID {
					seen[j.Roleid] = true
					_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{
						Roleid: j.Roleid, RegID: j.RegID, PlatformType: wantType, TID: wantTID,
					})
				}
			case <-deadline:
				t.Fatalf("timed out waiting for both GS judges (got %v)", seen)
			}
		}
	}

	awaitBothRegisterRe := func(wantType, wantTID int32) {
		t.Helper()
		got := map[int64]uproto.PlatformRegisterRe{}
		deadline := time.After(4 * time.Second)
		for len(got) < 2 {
			select {
			case fr := <-home.gate.ch:
				if fr.typeID != uproto.TypePlatformRegisterRe {
					continue
				}
				var r uproto.PlatformRegisterRe
				if decodeProto(fr.payload, &r) == nil && r.PlatformType == wantType && r.TID == wantTID {
					got[r.Roleid] = r
				}
			case <-deadline:
				t.Fatalf("timed out waiting for both PlatformRegisterRe (got %v)", got)
			}
		}
		if got[leader].Retcode != 0 || got[leader].UclientSid != leadUSID {
			t.Fatalf("bad leader PlatformRegisterRe: %+v", got[leader])
		}
		if got[member].Retcode != 0 || got[member].UclientSid != memUSID {
			t.Fatalf("bad member PlatformRegisterRe: %+v", got[member])
		}
	}

	awaitBothInvites := func(wantTID int32) int64 {
		t.Helper()
		got := map[int64]uproto.PlatformTeamInvite{}
		deadline := time.After(4 * time.Second)
		for len(got) < 2 {
			select {
			case fr := <-home.gate.ch:
				if fr.typeID != uproto.TypePlatformTeamInvite {
					continue
				}
				var inv uproto.PlatformTeamInvite
				if decodeProto(fr.payload, &inv) == nil && inv.TID == wantTID {
					got[inv.Roleid] = inv
				}
			case <-deadline:
				t.Fatalf("timed out waiting for both PlatformTeamInvite (got %v)", got)
			}
		}
		if len(got[leader].MemberList) != 2 || len(got[member].MemberList) != 2 {
			t.Fatalf("expected 2 members in invite, got lead=%d mem=%d", len(got[leader].MemberList), len(got[member].MemberList))
		}
		return got[leader].WaitTeamID
	}

	// 1. Party Team Dungeon registration -> both judged, both get PlatformRegisterRe, both get invite after MaxWait.
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid: leader, PlatformType: PlatformTypeTeam, TID: 4611, TeamID: teamID, UclientSid: leadUSID,
	})
	awaitBothJudges(PlatformTypeTeam, 4611)
	awaitBothRegisterRe(PlatformTypeTeam, 4611)
	waitID1 := awaitBothInvites(4611)

	// Member rejects -> BOTH get reject notify and ENTIRE party is dropped from cross & home queues.
	_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
		Retcode: 1, Roleid: member, PlatformType: PlatformTypeTeam, TID: 4611, WaitTeamID: waitID1, UclientSid: memUSID,
	})
	rejSeen := map[int64]bool{}
	deadline := time.After(4 * time.Second)
	for len(rejSeen) < 2 {
		select {
		case fr := <-home.gate.ch:
			if fr.typeID != uproto.TypePlatformTeamInviteReject {
				continue
			}
			var r uproto.PlatformTeamInviteRejectNotify
			if decodeProto(fr.payload, &r) == nil && r.WaitTeamID == waitID1 {
				rejSeen[r.Roleid] = true
			}
		case <-deadline:
			t.Fatalf("timed out waiting for both reject notifies (got %v)", rejSeen)
		}
	}
	waitUntil(t, "both party queues cleared after reject", func() bool {
		return home.ctrl.platform.QueueCount() == 0 && cross.ctrl.platform.QueueCount() == 0
	})

	// 2. Re-register party -> both accept -> InstanceCreate has 2 roles and both get ChangeCS flag=1.
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid: leader, PlatformType: PlatformTypeTeam, TID: 4611, TeamID: teamID, UclientSid: leadUSID,
	})
	awaitBothJudges(PlatformTypeTeam, 4611)
	awaitBothRegisterRe(PlatformTypeTeam, 4611)
	waitID2 := awaitBothInvites(4611)

	_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
		Retcode: 0, Roleid: leader, PlatformType: PlatformTypeTeam, TID: 4611, WaitTeamID: waitID2, UclientSid: leadUSID,
	})
	_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
		Retcode: 0, Roleid: member, PlatformType: PlatformTypeTeam, TID: 4611, WaitTeamID: waitID2, UclientSid: memUSID,
	})
	icReq := waitRPC(t, cross.line, uproto.TypeInstanceCreate, func(b []byte, m *uproto.InstanceCreateReq) error {
		return decodeProto(b, m)
	}, &uproto.InstanceCreateRes{Retcode: 0, InstanceID: 737})
	if icReq.WorldType != instWorldTypeTeam || len(icReq.RoleList) != 2 {
		t.Fatalf("expected 2-player team dungeon InstanceCreateReq, got %+v", icReq)
	}
	ccsSeen := map[int64]bool{}
	deadline = time.After(4 * time.Second)
	for len(ccsSeen) < 2 {
		select {
		case fr := <-home.line.ch:
			if fr.typeID != uproto.TypePlayerChangeCS {
				continue
			}
			var c uproto.PlayerChangeCS
			if decodeProto(fr.payload, &c) == nil && c.Flag == 1 && c.PlatformType == PlatformTypeTeam {
				ccsSeen[c.Roleid] = true
			}
		case <-deadline:
			t.Fatalf("timed out waiting for both PlayerChangeCS (got %v)", ccsSeen)
		}
	}

	// 3. Party Battlefield registration expands members & delivers PlatformRegisterRe to both.
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid: leader, PlatformType: PlatformTypeBattle, TID: 6779, TeamID: teamID, UclientSid: leadUSID,
	})
	awaitBothJudges(PlatformTypeBattle, 6779)
	awaitBothRegisterRe(PlatformTypeBattle, 6779)
}

func TestPlatformTeamLeaveDoesNotDismissRemainingMember(t *testing.T) {
	srv := NewServer(DefaultConfig(), NewPermissiveAuthChecker())
	r1, r2 := int64(810001), int64(810002)
	srv.roles.SetOnline(&OnlineRole{RoleID: r1, AccountID: []byte("a1"), GateSID: 1, UclientSid: 101, LineID: 1})
	srv.roles.SetOnline(&OnlineRole{RoleID: r2, AccountID: []byte("a2"), GateSID: 1, UclientSid: 102, LineID: 1})

	members := []uproto.PlatformMemberInfo{{Roleid: r1}, {Roleid: r2}}
	teamID := srv.teams.CreatePlatformTeam(members)
	srv.teams.OnPlatformInstanceCreate(teamID, 1, 33, 4611)

	if srv.teams.TeamIDOf(r1) != teamID || srv.teams.TeamIDOf(r2) != teamID {
		t.Fatalf("expected both members in platform team %d", teamID)
	}

	// First member leaves for platform exit: must NOT dismiss the 2-player platform team.
	srv.teams.leaveForPlatform(r1, 0)
	if srv.teams.TeamIDOf(r1) != 0 {
		t.Fatalf("first leaver still attached to team")
	}
	if srv.teams.TeamIDOf(r2) != teamID {
		t.Fatalf("second member lost platform team %d when first member left", teamID)
	}
	if got := srv.teams.MemberIDs(teamID); len(got) != 1 || got[0] != r2 {
		t.Fatalf("remaining platform team members = %v, want [%d]", got, r2)
	}

	// Last platform member leaves: now the platform team should dismiss.
	srv.teams.leaveForPlatform(r2, 0)
	if srv.teams.TeamIDOf(r2) != 0 {
		t.Fatalf("second leaver still attached after last member left")
	}
	if got := srv.teams.MemberIDs(teamID); len(got) != 0 {
		t.Fatalf("platform team %d still has members %v", teamID, got)
	}
}

func TestCrossFlag2SendDataAndIdentityReRemovesCrossAccount(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	aid := []byte("uid_flag2")
	roleID := int64(810011)
	seedCrossTestPlayer(t, cross.st, aid, roleID, "Flag2User", 2)
	loginTestPlayer(t, cross, aid, roleID, 2002, nil, nil)
	sess := cross.ctrl.acct.Get(aid)
	if sess == nil {
		t.Fatal("missing AccountSession after login")
	}

	cross.ctrl.cross.mu.Lock()
	cross.ctrl.cross.activeRemoteCluster[roleID] = 2
	cross.ctrl.cross.pendingTransfers[roleID] = &PendingCrossTransfer{
		AccountID:    aid,
		RoleID:       roleID,
		Flag:         2,
		PlatformType: PlatformTypeTeam,
		GateSID:      sess.GateSID,
		GateID:       1,
		UclientSid:   2002,
		SrcClusterID: 100,
		DstClusterID: 2,
		Random:       make([]byte, 32),
		CreatedAt:    time.Now(),
	}
	cross.ctrl.cross.mu.Unlock()

	w := encodeMsgForTest(&uproto.SendDataAndIdentityRe{
		Retcode:      0,
		Accountid:    aid,
		Roleid:       roleID,
		Flag:         2,
		PlatformType: PlatformTypeTeam,
		DstClusterID: 2,
	})
	cross.ctrl.cross.HandleSendDataAndIdentityRe(w)

	if cross.ctrl.acct.Get(aid) != nil {
		t.Fatal("cross AccountSession was not removed on Flag=2 SendDataAndIdentityRe")
	}
	ccsFr := waitProtoMatching(t, cross.gate, uproto.TypeChangeCSRe, func(b []byte) bool {
		var r uproto.ChangeCSRe
		return decodeProto(b, &r) == nil && r.Roleid == roleID && r.Flag == 2
	})
	var ccs uproto.ChangeCSRe
	_ = decodeProto(ccsFr.payload, &ccs)
	if ccs.Retcode != 0 || ccs.UclientSid != 2002 || ccs.DstClusterID != 2 {
		t.Fatalf("unexpected ChangeCSRe: %+v", ccs)
	}
}

func TestCentralLeaveThenCloseDoesNotBlockCampLogin(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	cm := cross.ctrl.centralInstMgr()
	camp := cross.ctrl.campInstMgr()
	camp.setTestConfig(campBattleInstConfig{OpenAlways: true, PlayerLimit: 10, Ratio: 100, MinThreshold: 10})

	roleID := int64(740001)
	aid := []byte("uid_leave_then_camp")
	const voidInstID uint32 = 1610612737
	const campInstID uint32 = 1610612738

	// 1. Player is in a cross team dungeon (type 0), leaves cleanly, then dungeon closes.
	rt := centralRoleRoute{
		PlatformType: PlatformTypeTeam,
		TID:          4611,
		LineID:       1,
		InstID:       voidInstID,
		SrcClusterID: 2,
		LoginType:    loginTypeTeam,
	}
	cm.mu.Lock()
	cm.byRole[roleID] = rt
	cm.byInst[voidInstID] = &centralActiveMatch{
		PlatformType: PlatformTypeTeam,
		TID:          4611,
		LineID:       1,
		InstID:       voidInstID,
		Roles:        map[int64]centralRoleRoute{roleID: rt},
	}
	cm.mu.Unlock()

	if !cross.ctrl.centralHandleInstanceLeave(roleID, voidInstID) {
		t.Fatal("centralHandleInstanceLeave returned false")
	}
	cross.ctrl.centralOnInstanceClosed(voidInstID)

	cm.mu.RLock()
	_, markedClosed := cm.closedRoles[roleID]
	cm.mu.RUnlock()
	if markedClosed {
		t.Fatal("role that already left cleanly must not be added to centralInst.closedRoles on close")
	}

	// 2. Player enters camp war -> lookupCentralLoginRoute returns routeFound (loginTypeCamp).
	camp.mu.Lock()
	camp.lines[1] = map[uint32]*campInstInfo{
		campInstID: {
			Layer:  1,
			LineID: 1,
			InstID: campInstID,
			Camp1:  map[int64]campRoleInfo{roleID: {Camp: 1, SrcCluster: 2}},
			Camp2:  map[int64]campRoleInfo{},
		},
	}
	camp.roleToInst[roleID] = campInstKey{LineID: 1, InstID: campInstID, ReservedAt: camp.now()}
	camp.mu.Unlock()

	// Even if a stale centralInst.closedRoles[roleID] entry existed, active camp route must win.
	cm.mu.Lock()
	cm.closedRoles[roleID] = cm.now()
	cm.mu.Unlock()

	gotRT, gotState := cross.ctrl.lookupCentralLoginRoute(roleID)
	if gotState != routeFound || gotRT.LoginType != loginTypeCamp || gotRT.InstID != campInstID {
		t.Fatalf("lookupCentralLoginRoute = (%+v, %v), want routeFound loginTypeCamp inst=%d", gotRT, gotState, campInstID)
	}
	cm.mu.RLock()
	_, stillClosed := cm.closedRoles[roleID]
	cm.mu.RUnlock()
	if stillClosed {
		t.Fatal("stale centralInst.closedRoles entry was not cleared when active camp route matched")
	}

	// 3. A failed non-switch PlayerLoginRe clears camp reservation immediately so retry is not rc=541.
	cross.ctrl.roles.SetPending(&PendingLogin{
		RoleID:    roleID,
		AccountID: aid,
		GateID:    1,
		LineID:    1,
		Flag:      1,
	})
	cross.ctrl.handlePlayerLoginRe(nil, 1, encodeMsgForTest(&uproto.PlayerLoginRe{
		Result: 1,
		Roleid: roleID,
		GateID: 1,
	}))
	if cid := camp.getCampID(roleID); cid != 0 {
		t.Fatalf("camp reservation remained after failed PlayerLoginRe: campID=%d", cid)
	}
	cross.ctrl.campInstHandleEnter(nil, &uproto.PlayerEnterCamp{
		Roleid:    roleID,
		Camp:      1,
		ClusterID: 2,
		Accountid: aid,
		Level:     80,
	})
	if cid := camp.getCampID(roleID); cid != 1 {
		t.Fatalf("re-entering camp after failed login did not assign camp 1, got %d", cid)
	}
}

func TestCentralCampReturnClearsReservation(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())
	waitUntil(t, "connected", func() bool {
		return home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1
	})

	cm := cross.ctrl.campInstMgr()
	now := time.Date(2026, 12, 13, 21, 0, 0, 0, time.Local)
	cm.nowFn = func() time.Time { return now }
	cm.setTestConfig(campBattleInstConfig{
		OpenAlways:   true,
		PlayerLimit:  4,
		Ratio:        20,
		MinThreshold: 0,
	})

	const roleID int64 = 730099
	aid := []byte("ca99")
	const homeUSID uint32 = 9899
	const crossUSID uint32 = 7899

	seedCrossTestPlayer(t, home.st, aid, roleID, "CampRet", 2)
	_ = home.gate.pc.SendProto(uproto.TypeRoleList, &uproto.RoleList{Handle: -1, Accountid: aid, UclientSid: homeUSID})
	_ = waitProtoMatching(t, home.gate, uproto.TypeRoleListRe, func(b []byte) bool {
		var re uproto.RoleListRe
		return decodeProto(b, &re) == nil && re.Roleinfo.Id == roleID
	})
	loginTestPlayer(t, home, aid, roleID, homeUSID, nil, nil)

	// Enter camp -> creates instance 9301 on cross.line.
	go func() {
		_ = waitInstanceCreateRPC(t, cross.line, 9301)
	}()
	_ = home.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterCampInst, P1_64: roleID, P1: 1})
	fr := waitCrossProto(t, home.gate, uproto.TypePlayerEnterCampRe)
	var ecRe uproto.PlayerEnterCampRe
	if err := decodeProto(fr.payload, &ecRe); err != nil || ecRe.Retcode != 0 {
		t.Fatalf("first camp enter = %+v err=%v, want ret=0", ecRe, err)
	}
	_ = waitProtoMatching(t, home.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
		var m uproto.PlayerChangeCS
		return decodeProto(b, &m) == nil && m.Roleid == roleID && m.Flag == 1 && m.PlatformType == campPlatformType
	})

	// Complete cross login into camp instance.
	login := completeCrossLogin(t, home, cross, aid, roleID, homeUSID, crossUSID, campPlatformType)
	if login.LoginType != loginTypeCamp || login.WorldTid != 9301 {
		t.Fatalf("Camp PlayerLogin = %+v, want LoginType=28 WorldTid=9301", login)
	}

	// NotifyCampStatus(2) initiates ChangeCS(flag=2). Cross line answers PlayerChangeCSRe (no PlayerLogout).
	_ = cross.line.pc.SendProto(uproto.TypeNotifyCampStatus, &uproto.NotifyCampStatus{Status: 2, LineID: 1, InstID: 9301})
	_ = waitProtoMatching(t, cross.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
		var c uproto.PlayerChangeCS
		return decodeProto(b, &c) == nil && c.Roleid == roleID && c.Flag == 2 && c.PlatformType == campPlatformType
	})
	_ = waitProtoMatching(t, cross.line, uproto.TypeAllCampScoreSync, func([]byte) bool { return true })

	_ = cross.line.pc.SendProto(uproto.TypePlayerChangeCSRe, &uproto.PlayerChangeCSRe{
		Retcode:      0,
		Roleid:       roleID,
		Flag:         2,
		PlatformType: campPlatformType,
		UclientSid:   crossUSID,
	})
	waitUntil(t, "camp reservation cleared on ChangeCS flag=2", func() bool {
		return cm.getCampID(roleID) == 0
	})

	// Complete return login on home cluster, then re-enter camp immediately (no 541 / 2-minute TTL wait).
	loginTestPlayer(t, home, aid, roleID, homeUSID, nil, nil)
	_ = cross.line.pc.SendProto(uproto.TypeNotifyCampStatus, &uproto.NotifyCampStatus{Status: 1, LineID: 1, InstID: 9301})
	_ = waitProtoMatching(t, cross.line, uproto.TypeAllCampScoreSync, func([]byte) bool { return true })

	_ = home.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterCampInst, P1_64: roleID, P1: 1})
	fr = waitProtoMatching(t, home.gate, uproto.TypePlayerEnterCampRe, func(b []byte) bool {
		var r uproto.PlayerEnterCampRe
		return decodeProto(b, &r) == nil && r.Roleid == roleID
	})
	var reenterRe uproto.PlayerEnterCampRe
	if err := decodeProto(fr.payload, &reenterRe); err != nil || reenterRe.Retcode != 0 {
		t.Fatalf("immediate camp re-enter after return = %+v err=%v, want ret=0", reenterRe, err)
	}
}
