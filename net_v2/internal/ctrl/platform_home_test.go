package ctrl

import (
	"testing"
	"time"

	"samnet/internal/uproto"
)

// homeStack is a server without a central one, with one dungeon (301, up to 3
// players, may start not full) hosted by its line.
func homeStack(t *testing.T, wait, cross time.Duration, central string) *dualStack {
	t.Helper()
	home := startDualClusterStack(t, 2, false, central)
	home.ctrl.centralInstMgr().setTestTeamTemplates(map[int32]teamInstTemplate{
		301: {TID: 301, MaxMembers: 3, NotFullEnter: true, MinLevel: 20},
		302: {TID: 302, MaxMembers: 3, MinLevel: 60, Difficulty: 1},
		303: {TID: 303, MaxMembers: 3, MinLevel: 60, Difficulty: 2},
		304: {TID: 304, MaxMembers: 3, MinLevel: 40},
	}, teamWaitConfig{MinMember: 1, MaxMember: 2, MaxWait: wait, CrossDelay: cross})
	_ = home.line.pc.SendProto(uproto.TypeInstanceServerRegister, &uproto.InstanceServerRegister{LineID: 1,
		OpenList: []uproto.InstanceOpenInfo{{TID: 301, WorldTID: 77, InstanceType: 1}}})
	for i := 0; i < 200 && !home.ctrl.insts.Hosts(301, 1); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	return home
}

func homeRegister(t *testing.T, home *dualStack, role int64, tid int32, tids ...int32) []int32 {
	t.Helper()
	msg := &uproto.PlatformRegister{Roleid: role, TID: tid, UclientSid: uint32(role)}
	if len(tids) > 0 {
		msg.RandomRegister = 1
	}
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, msg)
	n := 1
	if len(tids) > 0 {
		fr := waitCrossProto(t, home.line, uproto.TypeGPlatformRandRegisterJudge)
		var j uproto.GPlatformRandRegisterJudge
		_ = decodeProto(fr.payload, &j)
		_ = home.line.pc.SendProto(uproto.TypeGPlatformRandRegisterJudgeRe, &uproto.GPlatformRandRegisterJudgeRe{Roleid: j.Roleid, RegID: j.RegID, TIDs: tids})
		n = min(len(tids), homeRandomMax)
	} else {
		fr := waitCrossProto(t, home.line, uproto.TypeGPlatformRegisterJudge)
		var j uproto.GPlatformRegisterJudge
		_ = decodeProto(fr.payload, &j)
		_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{Roleid: j.Roleid, RegID: j.RegID, TID: j.TID})
	}
	var out []int32
	for i := 0; i < n; i++ {
		var re uproto.PlatformRegisterRe
		if fr := waitCrossProto(t, home.gate, uproto.TypePlatformRegisterRe); decodeProto(fr.payload, &re) != nil || re.Retcode != 0 {
			t.Fatalf("register: %+v", re)
		}
		out = append(out, re.TID)
	}
	return out
}

func homeInvite(t *testing.T, home *dualStack, role int64) uproto.PlatformTeamInvite {
	t.Helper()
	var inv uproto.PlatformTeamInvite
	waitProtoMatching(t, home.gate, uproto.TypePlatformTeamInvite, func(b []byte) bool {
		inv = uproto.PlatformTeamInvite{}
		return decodeProto(b, &inv) == nil && inv.Roleid == role
	})
	return inv
}

func homeAnswer(home *dualStack, inv uproto.PlatformTeamInvite, code int32) {
	_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Retcode: code, Roleid: inv.Roleid,
		TID: inv.TID, WaitTeamID: inv.WaitTeamID, UclientSid: uint32(inv.Roleid)})
}

func homeCancelled(t *testing.T, home *dualStack, role int64, code int32) uproto.PlatformCancelRe {
	t.Helper()
	var re uproto.PlatformCancelRe
	waitProtoMatching(t, home.gate, uproto.TypePlatformCancelRe, func(b []byte) bool {
		re = uproto.PlatformCancelRe{}
		return decodeProto(b, &re) == nil && re.Roleid == role
	})
	if re.Retcode != code {
		t.Fatalf("cancel of %d: %+v, want %#x", role, re, code)
	}
	return re
}

// TestHomeTeamDungeon: without a central server the queue of the own ctrl makes
// the team, not full after the wait, and moves it into an instance of a line.
func TestHomeTeamDungeon(t *testing.T) {
	home := homeStack(t, 300*time.Millisecond, 100*time.Millisecond, "")
	a, b := int64(7001), int64(7002)
	for _, r := range []int64{a, b} {
		seedCrossTestPlayer(t, home.st, []byte{'u', byte(r)}, r, "Home"+string(rune('A'+r-a)), 2)
		loginTestPlayer(t, home, []byte{'u', byte(r)}, r, uint32(r), nil, nil)
	}
	homeRegister(t, home, a, 301)

	// a second registration for the same dungeon is refused
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: a, TID: 301, UclientSid: uint32(a)})
	var re uproto.PlatformRegisterRe
	if fr := waitCrossProto(t, home.gate, uproto.TypePlatformRegisterRe); decodeProto(fr.payload, &re) != nil || re.Retcode != errPlatformInQueue {
		t.Fatalf("registered twice: %+v", re)
	}
	homeRegister(t, home, b, 301)

	invA, invB := homeInvite(t, home, a), uproto.PlatformTeamInvite{}
	if len(invA.MemberList) != 2 || invA.TID != 301 {
		t.Fatalf("invite %+v", invA)
	}
	invB = invA
	invB.Roleid = b
	homeAnswer(home, invB, 5) // b does not want
	homeCancelled(t, home, b, errPlatformTimeout)

	// a waits on and goes in alone
	invA = homeInvite(t, home, a)
	if len(invA.MemberList) != 1 {
		t.Fatalf("second invite %+v", invA)
	}
	homeAnswer(home, invA, 0)
	req := waitRPC(t, home.line, uproto.TypeInstanceCreate, func(b []byte, m *uproto.InstanceCreateReq) error { return decodeProto(b, m) },
		&uproto.InstanceCreateRes{InstanceID: 900})
	if req.From != 1 || req.PlatformType != PlatformTypeTeam || req.WorldType != instWorldTypeTeam || req.TID != 301 || req.TeamID == 0 || len(req.RoleList) != 1 {
		t.Fatalf("instance %+v", req)
	}
	var cl uproto.PlayerChangeLine
	if fr := waitCrossProto(t, home.line, uproto.TypePlayerChangeLine); decodeProto(fr.payload, &cl) != nil || cl.Roleid != a ||
		cl.Reason != platformEnterReason || cl.WorldPos.WorldID != 900 || cl.LineID != 1 {
		t.Fatalf("change line %+v", cl)
	}
	if home.ctrl.teams.TeamIDOf(a) != req.TeamID || home.ctrl.platform.QueueCount() != 0 {
		t.Fatalf("team %d (want %d), queue %d", home.ctrl.teams.TeamIDOf(a), req.TeamID, home.ctrl.platform.QueueCount())
	}
}

// TestHomeRandomRegister: three dungeons at most, one answer for each when it
// is cancelled.
func TestHomeRandomRegister(t *testing.T) {
	home := homeStack(t, time.Minute, time.Minute, "")
	role := int64(7101)
	seedCrossTestPlayer(t, home.st, []byte("rnd"), role, "Random", 2)
	loginTestPlayer(t, home, []byte("rnd"), role, uint32(role), nil, nil)
	if got := homeRegister(t, home, role, 0, 301, 302, 303, 304); len(got) != 3 || got[0] != 303 || got[1] != 302 || got[2] != 304 {
		t.Fatalf("random dungeons %v", got)
	}
	_ = home.gate.pc.SendProto(uproto.TypePlatformCancel, &uproto.PlatformCancel{Roleid: role, UclientSid: uint32(role)})
	left := map[int32]bool{}
	for i := 0; i < 3; i++ {
		left[homeCancelled(t, home, role, 0).TID] = true
	}
	if !left[302] || !left[303] || !left[304] || home.ctrl.platform.QueueCount() != 0 {
		t.Fatalf("cancelled %v", left)
	}
}

// TestHomeThenCross: with a central server the own queue has the first seconds.
func TestHomeThenCross(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	cross.ctrl.platform.SetMatchSize(1)
	home := homeStack(t, 50*time.Millisecond, 700*time.Millisecond, cross.ctrl.centralHub.Addr().String())
	for i := 0; i < 300 && !home.ctrl.CanCross(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	role := int64(7201)
	seedCrossTestPlayer(t, home.st, []byte("crs"), role, "Cross", 2)
	loginTestPlayer(t, home, []byte("crs"), role, uint32(role), nil, nil)
	homeRegister(t, home, role, 301)
	// another event he waits for: gone after the first one took him
	home.ctrl.platform.battle.add(role, battleRegKey{PlatformTypeBattle, 7250})
	time.Sleep(300 * time.Millisecond)
	if n := cross.ctrl.platform.QueueCount(); n != 0 {
		t.Fatalf("%d in the central queue too early", n)
	}
	inv := homeInvite(t, home, role)
	if inv.WaitTeamID >= homeWaitTeamBase {
		t.Fatalf("invite of the own server: %+v", inv)
	}
	homeAnswer(home, inv, 0)
	waitRPC(t, cross.line, uproto.TypeInstanceCreate, func(b []byte, m *uproto.InstanceCreateReq) error { return decodeProto(b, m) },
		&uproto.InstanceCreateRes{InstanceID: 901})
	var cs uproto.PlayerChangeCS
	if fr := waitCrossProto(t, home.line, uproto.TypePlayerChangeCS); decodeProto(fr.payload, &cs) != nil || cs.Roleid != role || cs.Flag != 1 {
		t.Fatalf("change cs %+v", cs)
	}
	if !home.ctrl.platform.battle.has(role, PlatformTypeBattle, 7250) {
		t.Fatal("out of the other queue before he went")
	}
	cross.ctrl.platform.mu.Lock()
	cross.ctrl.platform.creg.init()
	k := crossRegKey{PlatformType: PlatformTypeBattle, TID: 7250, PoolID: 1}
	mem := uproto.PlatformMemberInfo{Roleid: role}
	cross.ctrl.platform.creg.queues[k] = append(cross.ctrl.platform.creg.queues[k], &crossRegTeam{cluster: 2, key: k, members: []uproto.PlatformMemberInfo{mem}})
	cross.ctrl.platform.creg.roles[role] = k
	cross.ctrl.platform.mu.Unlock()
	_ = home.line.pc.SendProto(uproto.TypePlayerChangeCSRe, &uproto.PlayerChangeCSRe{Roleid: role, Flag: 1, PlatformType: cs.PlatformType})
	for i := 0; ; i++ {
		cross.ctrl.platform.mu.Lock()
		n := len(cross.ctrl.platform.creg.queues[k])
		cross.ctrl.platform.mu.Unlock()
		if n == 0 && !home.ctrl.platform.battle.has(role, PlatformTypeBattle, 7250) {
			break
		}
		if i > 300 {
			t.Fatal("still waits for the other event")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
