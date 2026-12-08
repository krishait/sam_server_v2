package ctrl

import (
	"testing"
	"time"

	"samnet/internal/uproto"
)

// TestCentralBattleRegister: a Go central now takes PlatformRegister for the
// battlefield from a source cluster: register_re 0 back, 118 for a second
// register, match -> invite -> refusal puts the others back, cancel ->
// PlatformCancel_Re through the source to the client, then a full accept
// ends in ChangeCS.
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
	invite := func(p pl) uproto.PlatformTeamInvite {
		t.Helper()
		f := waitProtoMatching(t, home.gate, uproto.TypePlatformTeamInvite, func(b []byte) bool {
			var i uproto.PlatformTeamInvite
			return decodeProto(b, &i) == nil && i.Roleid == p.role
		})
		var inv uproto.PlatformTeamInvite
		_ = decodeProto(f.payload, &inv)
		return inv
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
	// B fills the battle (size 2): invites; A refuses -> B back in the queue
	if re := register(players[1]); re.Retcode != 0 {
		t.Fatalf("register B = %+v", re)
	}
	invA := invite(players[0])
	invite(players[1])
	if invA.PlatformType != PlatformTypeBattle || invA.TID != tid || len(invA.MemberList) != 2 {
		t.Fatalf("invite = %+v", invA)
	}
	_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Retcode: 1, Roleid: players[0].role,
		PlatformType: PlatformTypeBattle, TID: tid, PoolID: invA.PoolID, WaitTeamID: invA.WaitTeamID, UclientSid: players[0].usid})
	waitUntil(t, "B back in central queue", func() bool {
		_, ok := cross.ctrl.platform.crossRegQueued(players[1].role)
		return ok
	})
	if _, ok := cross.ctrl.platform.crossRegQueued(players[0].role); ok {
		t.Fatal("refusing A still queued")
	}
	// B cancels: PlatformCancel_Re comes back through the home ctrl
	_ = home.gate.pc.SendProto(uproto.TypePlatformCancel, &uproto.PlatformCancel{Roleid: players[1].role, PlatformType: PlatformTypeBattle, TID: tid, UclientSid: players[1].usid})
	waitProtoMatching(t, home.gate, uproto.TypePlatformCancelRe, func(b []byte) bool {
		var c uproto.PlatformCancelRe
		return decodeProto(b, &c) == nil && c.Roleid == players[1].role && c.PlatformType == PlatformTypeBattle
	})
	if _, ok := cross.ctrl.platform.crossRegQueued(players[1].role); ok {
		t.Fatal("cancelled B still queued")
	}
	// B and C register again and both accept -> PlayerChangeCS flag 1
	register(players[1])
	register(players[2])
	for _, p := range players[1:] {
		inv := invite(p)
		_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Roleid: p.role,
			PlatformType: inv.PlatformType, TID: inv.TID, PoolID: inv.PoolID, WaitTeamID: inv.WaitTeamID, UclientSid: p.usid})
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
	m.srv.cfg.BattleMemberCount, m.srv.cfg.ChaosWarMemberCount = 15, 30
	if m.crossRegMatchSize(PlatformTypeBattle) != 30 || m.crossRegMatchSize(PlatformTypeChaosWar) != 30 {
		t.Fatal("configured match sizes")
	}
}
