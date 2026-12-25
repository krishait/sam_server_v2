package ctrl

import (
	"encoding/binary"
	"fmt"
	"os"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// TestBloodQueueLocal: two solo players register for blood (platform 4) on a
// normal (non-central) ctrl, pass the GS judge, get packed into one wait team
// of 2, accept, and the GS line gets InstanceCreateReq {platform 4, world 8}.
// A second pair: one refuses, the other goes back to the queue.
func TestBloodQueueLocal(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	q := ds.ctrl.bloodQ()
	q.mu.Lock()
	q.loaded, q.templ = true, &bloodTemplate{tid: 777, maxMembers: 2}
	q.mu.Unlock()

	type pl struct {
		role int64
		usid uint32
	}
	var ps []pl
	for i := 0; i < 4; i++ {
		aid := []byte(fmt.Sprintf("uid_blood%d", i))
		p := pl{int64(620001 + i), uint32(9300 + i)}
		seedCrossTestPlayer(t, ds.st, aid, p.role, fmt.Sprintf("Blood%d", i), 2)
		loginTestPlayer(t, ds, aid, p.role, p.usid, nil, nil)
		ps = append(ps, p)
	}
	register := func(p pl) uproto.PlatformRegisterRe {
		_ = ds.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: p.role, PlatformType: PlatformTypeBlood, UclientSid: p.usid})
		fr := waitProtoMatching(t, ds.line, uproto.TypeGPlatformRegisterJudge, func(b []byte) bool {
			var j uproto.GPlatformRegisterJudge
			return decodeProto(b, &j) == nil && j.Roleid == p.role
		})
		var j uproto.GPlatformRegisterJudge
		_ = decodeProto(fr.payload, &j)
		if j.TID != 777 || j.PlatformType != PlatformTypeBlood {
			t.Fatalf("judge = %+v", j)
		}
		_ = ds.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{Roleid: p.role, RegID: j.RegID, PlatformType: PlatformTypeBlood, TID: j.TID})
		rf := waitProtoMatching(t, ds.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
			var r uproto.PlatformRegisterRe
			return decodeProto(b, &r) == nil && r.Roleid == p.role
		})
		var r uproto.PlatformRegisterRe
		_ = decodeProto(rf.payload, &r)
		return r
	}
	invite := func(p pl) uproto.PlatformTeamInvite {
		fr := waitProtoMatching(t, ds.gate, uproto.TypePlatformTeamInvite, func(b []byte) bool {
			var i uproto.PlatformTeamInvite
			return decodeProto(b, &i) == nil && i.Roleid == p.role
		})
		var i uproto.PlatformTeamInvite
		_ = decodeProto(fr.payload, &i)
		return i
	}

	if r := register(ps[0]); r.Retcode != 0 {
		t.Fatalf("register A retcode %d", r.Retcode)
	}
	// already queued -> 115 straight from ctrl
	_ = ds.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: ps[0].role, PlatformType: PlatformTypeBlood, UclientSid: ps[0].usid})
	fr := waitProtoMatching(t, ds.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
		var r uproto.PlatformRegisterRe
		return decodeProto(b, &r) == nil && r.Roleid == ps[0].role
	})
	var dup uproto.PlatformRegisterRe
	_ = decodeProto(fr.payload, &dup)
	if dup.Retcode != bloodRetQueued {
		t.Fatalf("second register retcode %d, want %d", dup.Retcode, bloodRetQueued)
	}
	if r := register(ps[1]); r.Retcode != 0 {
		t.Fatalf("register B retcode %d", r.Retcode)
	}
	ia, ib := invite(ps[0]), invite(ps[1])
	if ia.WaitTeamID != ib.WaitTeamID || len(ia.MemberList) != 2 {
		t.Fatalf("invites %+v / %+v", ia, ib)
	}
	// A is in a normal team with C and D; entering the blood instance moves
	// A into the platform team (TeamInfo::OnPlatformInstanceCreate)
	tm := ds.ctrl.teams
	tm.mu.Lock()
	oldTeam := &TeamInfo{ID: 991, LeaderID: ps[0].role, Members: []int64{ps[0].role, ps[2].role, ps[3].role},
		MemberSnapshots: map[int64]uproto.TeamMember{}, MemberStatus: map[int64]uproto.TeamMemberInfo{},
		OfflineSince: map[int64]time.Time{}, InstMembers: map[int64]bool{}}
	tm.teams[991] = oldTeam
	for _, id := range oldTeam.Members {
		tm.roleTeam[id] = 991
	}
	tm.mu.Unlock()

	for _, p := range ps[:2] {
		_ = ds.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Roleid: p.role, PlatformType: PlatformTypeBlood, TID: 777, WaitTeamID: ia.WaitTeamID, UclientSid: p.usid})
	}
	cf := waitProtoMatching(t, ds.line, uproto.TypeInstanceCreate, func(b []byte) bool { return len(b) > 4 })
	var cr uproto.InstanceCreateReq
	if err := decodeProto(cf.payload[4:], &cr); err != nil { // rpc: xid first
		t.Fatal(err)
	}
	if cr.PlatformType != PlatformTypeBlood || cr.WorldType != bloodWorldType || cr.TID != 777 || len(cr.RoleList) != 2 || cr.From != 1 ||
		cr.CreatorID != 0 || cr.TeamID == 0 || !tm.IsPlatformTeam(cr.TeamID) {
		t.Fatalf("InstanceCreateReq = %+v", cr)
	}
	_ = ds.line.pc.SendRPCResponse(uproto.TypeInstanceCreate, binary.BigEndian.Uint32(cf.payload[:4]), &uproto.InstanceCreateRes{Retcode: 0, InstanceID: 5151})
	for _, p := range ps[:2] {
		fr := waitProtoMatching(t, ds.line, uproto.TypePlayerChangeLine, func(b []byte) bool {
			var c uproto.PlayerChangeLine
			return decodeProto(b, &c) == nil && c.Roleid == p.role
		})
		var c uproto.PlayerChangeLine
		_ = decodeProto(fr.payload, &c)
		if c.Reason != platformEnterReason || c.WorldPos.WorldID != 5151 || c.WorldTid != 777 {
			t.Fatalf("PlayerChangeLine = %+v", c)
		}
	}
	tm.mu.RLock()
	pt := tm.teams[cr.TeamID]
	gotA, gotB := tm.roleTeam[ps[0].role], tm.roleTeam[ps[1].role]
	oldMembers := len(oldTeam.Members)
	ptType, ptMembers, ptInst := pt.TeamType, len(pt.Members), pt.InstID
	tm.mu.RUnlock()
	if gotA != cr.TeamID || gotB != cr.TeamID || ptType != teamTypePlatform || ptMembers != 2 || ptInst != 5151 || oldMembers != 2 {
		t.Fatalf("platform team: A %d B %d type %d members %d inst %d old team %d", gotA, gotB, ptType, ptMembers, ptInst, oldMembers)
	}
	// instance closed: the platform team becomes a normal team
	ds.ctrl.handleInstanceDestroy(encodeMsgLocal(&uproto.InstanceDestroy{InstanceID: 5151}))
	tm.mu.RLock()
	ptType, ptPlat := pt.TeamType, len(pt.PlatformMembers)
	tm.mu.RUnlock()
	if ptType != 0 || ptPlat != 0 {
		t.Fatalf("after close: type %d platform members %d", ptType, ptPlat)
	}
	// the leader registers this team: every member is judged and gets the
	// answer with his own id, or the gate would drop it
	_ = ds.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: pt.LeaderID, TeamID: cr.TeamID, PlatformType: PlatformTypeBlood, UclientSid: ps[0].usid})
	for i, p := range ps[:2] {
		fr := waitProtoMatching(t, ds.line, uproto.TypeGPlatformRegisterJudge, func(b []byte) bool {
			var j uproto.GPlatformRegisterJudge
			return decodeProto(b, &j) == nil && j.Roleid == p.role
		})
		var j uproto.GPlatformRegisterJudge
		_ = decodeProto(fr.payload, &j)
		_ = ds.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{Retcode: int32(500 * i), Roleid: p.role, RegID: j.RegID, PlatformType: PlatformTypeBlood, TID: j.TID})
	}
	for range 2 { // in the order of the members
		fr := waitProtoMatching(t, ds.gate, uproto.TypePlatformRegisterRe, func([]byte) bool { return true })
		var r uproto.PlatformRegisterRe
		_ = decodeProto(fr.payload, &r)
		i := 0
		if r.Roleid == ps[1].role {
			i = 1
		}
		if r.Roleid != ps[i].role || r.UclientSid != ps[i].usid || r.Retcode != 500 || r.ErrRole != ps[1].role {
			t.Errorf("answer to the member: %+v", r)
		}
	}
	// C and D are no longer in the old team for the rest of the test
	tm.mu.Lock()
	tm.dismissLocked(oldTeam, 2)
	tm.mu.Unlock()

	// second pair: C refuses, D goes back to the queue
	register(ps[2])
	register(ps[3])
	ic := invite(ps[2])
	invite(ps[3])
	_ = ds.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Retcode: -1, Roleid: ps[2].role, PlatformType: PlatformTypeBlood, TID: 777, WaitTeamID: ic.WaitTeamID, UclientSid: ps[2].usid})
	deadline := time.Now().Add(2 * time.Second)
	var v BloodQueueView
	for time.Now().Before(deadline) {
		if v = ds.ctrl.AdminBloodQueue(); v.Queued == 1 && v.Waiting == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if v.Queued != 1 || v.Waiting != 0 || v.Created != 1 {
		t.Fatalf("queue after refusal = %+v", v)
	}
	// cancel takes D out
	_ = ds.gate.pc.SendProto(uproto.TypePlatformCancel, &uproto.PlatformCancel{Roleid: ps[3].role, PlatformType: PlatformTypeBlood, UclientSid: ps[3].usid})
	waitProtoMatching(t, ds.gate, uproto.TypePlatformCancelRe, func(b []byte) bool { return true })
	if v = ds.ctrl.AdminBloodQueue(); v.Queued != 0 {
		t.Fatalf("queue after cancel = %+v", v)
	}
}

// TestBloodTemplateRealData reads the blood template from data_base.bytes.
func TestBloodTemplateRealData(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	bt := bloodTemplateFrom(el)
	if bt == nil {
		t.Fatal("no blood template")
	}
	t.Logf("blood template %+v", *bt)
	if bt.tid <= 0 || bt.maxMembers < 1 {
		t.Fatalf("bad template %+v", *bt)
	}
}

// TestBloodSmallTeam: blood_member_count makes the team smaller, robots of the
// ladder stand in for missing defenders.
func TestBloodSmallTeam(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	for count, want := range map[int]int{0: 3, 2: 2, 5: 3} {
		s := &Server{cfg: Config{BaseDataPath: path, BloodMemberCount: count}, ext: &extManagers{bloodQ: &bloodQueue{}}}
		if bt := s.bloodTemplate(); bt == nil || bt.maxMembers != want {
			t.Errorf("blood_member_count %d: %+v", count, bt)
		}
		l := s.bloodRobots(bloodDefenders)
		if len(l) != bloodDefenders || len(s.bloodRobots(0)) != 0 {
			t.Fatalf("%d robots", len(l))
		}
		seen := map[int64]bool{}
		for _, d := range l {
			if shadow := uint32(d.Roleid); !isPvpLadderNpc(d.Roleid) || shadow < 2604 || shadow > 2633 || d.Prof == 0 || d.Level == 0 || seen[d.Roleid] {
				t.Errorf("robot %+v", d)
			}
			seen[d.Roleid] = true
		}
	}
}

// TestBloodRefresh: new defenders once a day at 05:00.
func TestBloodRefresh(t *testing.T) {
	m := newBloodManager(&Server{})
	at := func(day, hour int) int {
		m.Tick(time.Date(2026, 12, day, hour, 0, 0, 0, time.Local))
		return m.day
	}
	if at(24, 5) != 0 {
		t.Error("before the first list")
	}
	m.loadedAt = time.Now()
	if at(24, 4) != 0 || at(24, 5) != 358 || at(25, 4) != 358 || at(25, 5) != 359 {
		t.Errorf("last refresh on day %d", m.day)
	}
}
