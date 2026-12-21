package ctrl

import (
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// TestInstanceResumeLogin: a login into the instance a line hosts itself.
func TestInstanceResumeLogin(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	const tid, noWayBack = int32(63), int32(64)
	ds.ctrl.resumeTpl.tids = map[int32]bool{tid: true}
	ic, oc := []byte("0123456789abcdef"), []byte("fedcba9876543210")
	aid, role := []byte("uid_r1"), int64(4097)
	seedCrossTestPlayer(t, ds.st, aid, role, "Back", 2)
	loginTestPlayer(t, ds, aid, role, 1001, ic, oc)

	enter := func(inst uint32, tid int32, team int64) {
		t.Helper()
		_ = ds.line.pc.SendProto(uproto.TypeInstanceEnter, &uproto.InstanceEnter{Roleid: role, TeamID: team, LineID: 1, InstanceID: inst, TID: tid})
		var m uproto.PlayerChangeLine
		if err := m.Decode(gnet.NewReader(waitCrossProto(t, ds.line, uproto.TypePlayerChangeLine).payload)); err != nil || m.LineID != 1 || m.WorldPos.WorldID != inst {
			t.Fatalf("change line %+v %v", m, err)
		}
	}
	// the login as the line gets it, for a plain login of the client
	login := func(typ uint8) uproto.PlayerLogin {
		m := uproto.PlayerLogin{Roleid: role, LoginType: typ, WorldTid: 101}
		if line := ds.ctrl.resumeInstanceLogin(&m); (line == 1) != (m.LoginType != typ) {
			t.Fatalf("line %d, login %+v", line, m)
		}
		return m
	}
	if m := login(0); m.LoginType != 0 || m.WorldTid != 101 {
		t.Fatalf("no instance yet: %+v", m)
	}
	enter(0x60000001, tid, 0)
	if m := login(0); m.LoginType != loginTypeResumeSingle || uint32(m.WorldTid) != 0x60000001 {
		t.Fatalf("own instance: %+v", m)
	}
	if m := login(10); m.WorldTid != 101 {
		t.Fatalf("not a plain login: %+v", m)
	}

	// the whole way: offline, login again
	_ = ds.gate.pc.SendProto(uproto.TypePlayerLogout, &uproto.PlayerLogout{Roleid: role, UclientSid: 1001, GateID: 1})
	_ = waitCrossProto(t, ds.line, uproto.TypePlayerOffline)
	_ = ds.line.pc.SendProto(uproto.TypePlayerOfflineRe, &uproto.PlayerOfflineRe{Roleid: role})
	time.Sleep(100 * time.Millisecond)
	_ = ds.gate.pc.SendProto(uproto.TypePlayerLogin, &uproto.PlayerLogin{Roleid: role, LineID: 1, GateID: 1, UclientSid: 1001, ChannelID: 1})
	var got uproto.PlayerLogin
	if err := got.Decode(gnet.NewReader(waitCrossProto(t, ds.line, uproto.TypePlayerLogin).payload)); err != nil ||
		got.LoginType != loginTypeResumeSingle || uint32(got.WorldTid) != 0x60000001 || got.LineID != 1 {
		t.Fatalf("login after the lost connection %+v %v", got, err)
	}

	wait := func(what string, f func() bool) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if f() {
				return
			}
		}
		t.Fatal(what)
	}
	none := func() bool { _, ok := ds.ctrl.insts.resumeOf(role); return !ok }
	_ = ds.line.pc.SendProto(uproto.TypeInstanceDestroy, &uproto.InstanceDestroy{LineID: 1, InstanceID: 0x60000001})
	wait("still known after its end", none)

	note := func(r resumeInstance) { ds.ctrl.insts.noteResume(role, r) }
	note(resumeInstance{inst: 5, tid: noWayBack, line: 1})
	if m := login(0); m.LoginType != 0 {
		t.Fatalf("a template without the way back: %+v", m)
	}
	note(resumeInstance{inst: 5, tid: tid, line: 77})
	if m := login(0); m.LoginType != 0 {
		t.Fatalf("its line is gone: %+v", m)
	}
	note(resumeInstance{inst: 6, tid: tid, line: 1, team: 9})
	if m := login(0); m.LoginType != 0 {
		t.Fatalf("not in the team any more: %+v", m)
	}
	m := uproto.PlayerLogin{Roleid: role, TeamID: 9}
	if ds.ctrl.resumeInstanceLogin(&m) != 1 || m.LoginType != loginTypeResumeTeam || m.WorldTid != 6 {
		t.Fatalf("the team's instance: %+v", m)
	}
	_ = ds.line.pc.SendProto(uproto.TypeInstanceLeave, &uproto.InstanceLeave{Roleid: role, LineID: 1, InstanceID: 6, TargetLineID: 1, WorldTid: 2, Posx: 1, Posz: 2})
	wait("still known after leaving", none)
}
