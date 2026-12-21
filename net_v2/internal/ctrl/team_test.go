package ctrl

import (
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func TestTeamManagerFullLifecycle(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")

	roles := []struct {
		aid    []byte
		roleID int64
		name   string
		usid   uint32
	}{
		{[]byte("uid_t1"), 4097, "Lead", 1001},
		{[]byte("uid_t2"), 8193, "Mem2", 1002},
		{[]byte("uid_t3"), 12289, "Mem3", 1003},
		{[]byte("uid_t4"), 16385, "Mem4", 1004},
	}
	for _, r := range roles {
		seedCrossTestPlayer(t, ds.st, r.aid, r.roleID, r.name, 2)
		loginTestPlayer(t, ds, r.aid, r.roleID, r.usid, ic, oc)
	}

	replyProxy := func(wantType uint32, usid uint32, retcode int32) {
		fr := waitCrossProto(t, ds.gate, wantType)
		if len(fr.payload) < 4 {
			t.Fatalf("short proxy rpc payload for %d", wantType)
		}
		xid := binary.BigEndian.Uint32(fr.payload[:4])
		body := fr.payload[4:]
		switch wantType {
		case uproto.TypeTeamApplyRqst:
			var req uproto.TeamApplyRqstReq
			if err := req.Decode(gnet.NewReader(body)); err != nil || req.UclientSid != usid {
				t.Fatalf("bad TeamApplyRqst: err=%v usid=%d want=%d", err, req.UclientSid, usid)
			}
		case uproto.TypeTeamInviteRqst:
			var req uproto.TeamInviteRqstReq
			if err := req.Decode(gnet.NewReader(body)); err != nil || req.UclientSid != usid {
				t.Fatalf("bad TeamInviteRqst: err=%v usid=%d want=%d", err, req.UclientSid, usid)
			}
		case uproto.TypeTeamInviteNotify:
			var req uproto.TeamInviteNotifyReq
			if err := req.Decode(gnet.NewReader(body)); err != nil || req.UclientSid != usid {
				t.Fatalf("bad TeamInviteNotify: err=%v usid=%d want=%d", err, req.UclientSid, usid)
			}
		}
		w := gnet.NewWriter(8)
		w.U32(xid & 0x7fffffff)
		w.I32(retcode)
		_ = ds.gate.pc.SendFrame(wantType, w.Bytes())
	}

	// 1. Lead (4097) invites Mem2 (8193) -> creates 2-member team
	_ = ds.gate.pc.SendProto(uproto.TypeTeamInvite, &uproto.TeamInvite{
		InviterID: 4097,
		InviteeID: 8193,
	})
	replyProxy(uproto.TypeTeamInviteRqst, 1002, 0)

	// Both receive TeamListNotify (609)
	gotLists := make(map[uint32]uproto.TeamListNotify)
	for len(gotLists) < 2 {
		fr := waitCrossProto(t, ds.gate, uproto.TypeTeamListNotify)
		var tl uproto.TeamListNotify
		if err := tl.Decode(gnet.NewReader(fr.payload)); err != nil {
			t.Fatal(err)
		}
		gotLists[tl.UclientSid] = tl
	}
	teamID := gotLists[1001].TeamID
	if teamID == 0 || gotLists[1001].LeaderID != 4097 || len(gotLists[1001].Members) != 2 {
		t.Fatalf("unexpected TeamListNotify: %+v", gotLists[1001])
	}
	_ = waitCrossProto(t, ds.gate, uproto.TypeTeamInviteRe)
	_ = waitCrossProto(t, ds.gate, uproto.TypeTeamInviteRe)

	// GS receives TeamStatus Create (0) + Join (1)
	ts1 := waitCrossProto(t, ds.line, uproto.TypeTeamStatus)
	var st1 uproto.TeamStatus
	_ = st1.Decode(gnet.NewReader(ts1.payload))
	if st1.TeamID != teamID || st1.Status != TeamStatusCreate || st1.MemberSize != 2 {
		t.Fatalf("unexpected TeamStatus create: %+v", st1)
	}
	ts2 := waitCrossProto(t, ds.line, uproto.TypeTeamStatus)
	var st2 uproto.TeamStatus
	_ = st2.Decode(gnet.NewReader(ts2.payload))
	if st2.Status != TeamStatusJoin {
		t.Fatalf("expected TeamStatus join, got %+v", st2)
	}

	// 2. Mem3 (12289) applies to join Lead -> Leader accepts TeamApplyRqst
	_ = ds.gate.pc.SendProto(uproto.TypeTeamApply, &uproto.TeamApply{
		ApplyerID:  12289,
		DestRoleID: 4097,
	})
	replyProxy(uproto.TypeTeamApplyRqst, 1001, 0)

	frList3 := waitCrossProto(t, ds.gate, uproto.TypeTeamListNotify)
	var tl3 uproto.TeamListNotify
	_ = tl3.Decode(gnet.NewReader(frList3.payload))
	if tl3.UclientSid != 1003 || len(tl3.Members) != 3 {
		t.Fatalf("expected Mem3 TeamListNotify size=3, got %+v", tl3)
	}
	for i := 0; i < 2; i++ {
		frJM := waitCrossProto(t, ds.gate, uproto.TypeTeamJoinMember)
		var jm uproto.TeamJoinMember
		_ = jm.Decode(gnet.NewReader(frJM.payload))
		if jm.Member.Roleid != 12289 {
			t.Fatalf("expected JoinMember 12289, got %+v", jm)
		}
	}
	frAppRe := waitCrossProto(t, ds.gate, uproto.TypeTeamApplyRe)
	var appRe uproto.TeamApplyRe
	_ = appRe.Decode(gnet.NewReader(frAppRe.payload))
	if appRe.Retcode != 0 || appRe.ApplyerID != 12289 {
		t.Fatalf("unexpected TeamApplyRe: %+v", appRe)
	}

	// 3. Non-leader Mem2 (8193) invites Mem4 (16385) -> Leader approves TeamInviteNotify -> Mem4 accepts TeamInviteRqst
	_ = ds.gate.pc.SendProto(uproto.TypeTeamInvite, &uproto.TeamInvite{
		InviterID: 8193,
		InviteeID: 16385,
	})
	replyProxy(uproto.TypeTeamInviteNotify, 1001, 0)
	_ = waitCrossProto(t, ds.gate, uproto.TypeTeamMessageNotify)
	replyProxy(uproto.TypeTeamInviteRqst, 1004, 0)

	frList4 := waitCrossProto(t, ds.gate, uproto.TypeTeamListNotify)
	var tl4 uproto.TeamListNotify
	_ = tl4.Decode(gnet.NewReader(frList4.payload))
	if tl4.UclientSid != 1004 || len(tl4.Members) != 4 {
		t.Fatalf("expected Mem4 TeamListNotify size=4, got %+v", tl4)
	}
	if got := ds.ctrl.Stats()["teams_count"]; got != 1 {
		t.Fatalf("teams_count = %v, want 1", got)
	}

	// 4. GS MemberInfo (621) & TeamChat via PublicChat channel 2
	_ = ds.line.pc.SendProto(uproto.TypeGTeamMemberInfo, &uproto.GTeamMemberInfo{
		TeamID: teamID,
		Roleid: 4097,
		Info:   uproto.TeamMemberInfo{Roleid: 4097, HP: 500, MaxHP: 1000},
	})
	frInfo := waitCrossProto(t, ds.gate, uproto.TypeTeamMemberInfoNotify)
	var inf uproto.TeamMemberInfoNotify
	_ = inf.Decode(gnet.NewReader(frInfo.payload))
	if len(inf.Infos) != 1 || inf.Infos[0].HP != 500 {
		t.Fatalf("unexpected TeamMemberInfoNotify: %+v", inf)
	}

	_ = ds.gate.pc.SendProto(uproto.TypePublicChat, &uproto.PublicChat{
		Channel: 2,
		Roleid:  4097,
		Msg:     uproto.EncodeUTF16LE("hi team"),
	})
	frChat := waitCrossProto(t, ds.gate, uproto.TypeChatMultiCast)
	var cm uproto.ChatMultiCast
	_ = cm.Decode(gnet.NewReader(frChat.payload))
	if cm.Channel != 2 || len(cm.Playerlist) != 4 {
		t.Fatalf("expected ChatMultiCast to 4 teammates, got ch=%d n=%d", cm.Channel, len(cm.Playerlist))
	}

	// 5. TeamInstance (659 -> 616/660), TeamInstanceEnter (661) blocks reset, Leave (662) allows reset (613 -> 617 -> 618 -> 614)
	_ = ds.line.pc.SendProto(uproto.TypeGInstanceTeamInfo, &uproto.GInstanceTeamInfo{
		TeamID:     teamID,
		InstanceID: 99,
		Oper:       1,
		TemplID:    501,
	})
	_ = waitCrossProto(t, ds.line, uproto.TypeTeamInstanceInfo)
	_ = waitCrossProto(t, ds.gate, uproto.TypeTeamInstanceNotify)

	_ = ds.line.pc.SendProto(uproto.TypeTeamInstanceEnter, &uproto.TeamInstanceEnter{
		Roleid:     8193,
		TeamID:     teamID,
		InstanceID: 99,
	})
	time.Sleep(30 * time.Millisecond)
	_ = ds.gate.pc.SendProto(uproto.TypeTeamInstanceReset, &uproto.TeamInstanceReset{Roleid: 4097})
	frRstBlock := waitCrossProto(t, ds.gate, uproto.TypeTeamInstanceResetRe)
	var rstBlock uproto.TeamInstanceResetRe
	_ = rstBlock.Decode(gnet.NewReader(frRstBlock.payload))
	if rstBlock.Retcode != ErrTeamResetMemberInInst {
		t.Fatalf("expected ErrTeamResetMemberInInst (%d), got %d", ErrTeamResetMemberInInst, rstBlock.Retcode)
	}

	_ = ds.line.pc.SendProto(uproto.TypeTeamInstanceLeave, &uproto.TeamInstanceLeave{
		Roleid:     8193,
		TeamID:     teamID,
		InstanceID: 99,
	})
	time.Sleep(30 * time.Millisecond)
	_ = ds.gate.pc.SendProto(uproto.TypeTeamInstanceReset, &uproto.TeamInstanceReset{Roleid: 4097})
	frGReset := waitCrossProto(t, ds.line, uproto.TypeGTeamInstanceReset)
	var gRst uproto.GTeamInstanceReset
	_ = gRst.Decode(gnet.NewReader(frGReset.payload))
	if gRst.TeamID != teamID || gRst.InstanceID != 99 {
		t.Fatalf("unexpected GTeamInstanceReset: %+v", gRst)
	}
	_ = ds.line.pc.SendProto(uproto.TypeGTeamInstanceResetRe, &uproto.GTeamInstanceResetRe{
		Retcode:    0,
		Roleid:     4097,
		TeamID:     teamID,
		LineID:     1,
		InstanceID: 99,
	})
	frRstOK := waitCrossProto(t, ds.gate, uproto.TypeTeamInstanceResetRe)
	var rstOK uproto.TeamInstanceResetRe
	_ = rstOK.Decode(gnet.NewReader(frRstOK.payload))
	if rstOK.Retcode != 0 {
		t.Fatalf("expected TeamInstanceResetRe ok, got %+v", rstOK)
	}

	// the line hears Oper 2: a GS clears the team's instance only on 2
	frClr := waitCrossProto(t, ds.line, uproto.TypeTeamInstanceInfo)
	var clr uproto.TeamInstanceInfo
	_ = clr.Decode(gnet.NewReader(frClr.payload))
	if clr.Oper != 2 || clr.TeamID != teamID || clr.InstanceID != 99 {
		t.Fatalf("expected TeamInstanceInfo clear, got %+v", clr)
	}

	// 5b. An instance that closes by itself (Oper 2 from the GS) leaves the team without one
	for _, it := range []struct {
		inst uint32
		oper uint8
		want uint32
	}{{100, 1, 100}, {99, 2, 100}, {100, 2, 0}} {
		_ = ds.line.pc.SendProto(uproto.TypeGInstanceTeamInfo, &uproto.GInstanceTeamInfo{
			TeamID: teamID, InstanceID: it.inst, Oper: it.oper, TemplID: 501,
		})
		if it.inst != 99 { // the late close of an older instance changes nothing
			_ = waitCrossProto(t, ds.line, uproto.TypeTeamInstanceInfo)
		}
		time.Sleep(30 * time.Millisecond)
		ds.ctrl.teams.mu.RLock()
		got := ds.ctrl.teams.teams[teamID].InstID
		ds.ctrl.teams.mu.RUnlock()
		if got != it.want {
			t.Fatalf("after oper %d of instance %d: team instance %d, want %d", it.oper, it.inst, got, it.want)
		}
	}

	// 6. Abdicate leader 4097 -> 8193
	_ = ds.gate.pc.SendProto(uproto.TypeTeamAbdicate, &uproto.TeamAbdicate{
		Roleid:      4097,
		CandidateID: 8193,
		TeamID:      teamID,
		UclientSid:  1001,
	})
	frAbd := waitCrossProto(t, ds.gate, uproto.TypeTeamAbdicateRe)
	var abd uproto.TeamAbdicateRe
	_ = abd.Decode(gnet.NewReader(frAbd.payload))
	if abd.Retcode != 0 || abd.NewLeaderID != 8193 {
		t.Fatalf("unexpected TeamAbdicateRe: %+v", abd)
	}

	// 7. Re-login (EnterWorld) restores TeamListNotify for Mem3
	_ = ds.gate.pc.SendProto(uproto.TypeEnterWorld, &uproto.EnterWorld{
		Roleid:     12289,
		GateID:     1,
		UclientSid: 1003,
	})
	frReList := waitCrossProto(t, ds.gate, uproto.TypeTeamListNotify)
	var reList uproto.TeamListNotify
	_ = reList.Decode(gnet.NewReader(frReList.payload))
	if reList.UclientSid != 1003 || reList.LeaderID != 8193 || len(reList.Members) != 4 {
		t.Fatalf("expected restored TeamListNotify on EnterWorld, got %+v", reList)
	}

	// 8. Leave 4->3->2->dismiss
	_ = ds.gate.pc.SendProto(uproto.TypeTeamLeave, &uproto.TeamLeave{Roleid: 16385, DestRoleID: 0, TeamID: teamID})
	seenLeave1 := make(map[uint32]bool)
	for len(seenLeave1) < 4 {
		frL1 := waitCrossProto(t, ds.gate, uproto.TypeTeamLeaveRe)
		var l1 uproto.TeamLeaveRe
		_ = l1.Decode(gnet.NewReader(frL1.payload))
		if l1.LeaverID != 16385 || l1.Reason != 0 {
			t.Fatalf("expected self leave 16385, got %+v", l1)
		}
		seenLeave1[l1.UclientSid] = true
	}

	// Kick 12289 by new leader 8193 -> leaves 2 members [8193, 4097]
	_ = ds.gate.pc.SendProto(uproto.TypeTeamLeave, &uproto.TeamLeave{Roleid: 8193, DestRoleID: 12289, TeamID: teamID})
	seenLeave2 := make(map[uint32]bool)
	for len(seenLeave2) < 3 {
		frL2 := waitCrossProto(t, ds.gate, uproto.TypeTeamLeaveRe)
		var l2 uproto.TeamLeaveRe
		_ = l2.Decode(gnet.NewReader(frL2.payload))
		if l2.LeaverID != 12289 || l2.Reason != 1 {
			t.Fatalf("expected kick 12289, got %+v", l2)
		}
		seenLeave2[l2.UclientSid] = true
	}

	// Leaving from 2 members dismisses the team (Reason=2)
	_ = ds.gate.pc.SendProto(uproto.TypeTeamLeave, &uproto.TeamLeave{Roleid: 4097, DestRoleID: 0, TeamID: teamID})
	seenDis := make(map[uint32]bool)
	for len(seenDis) < 2 {
		frDis := waitCrossProto(t, ds.gate, uproto.TypeTeamLeaveRe)
		var lDis uproto.TeamLeaveRe
		_ = lDis.Decode(gnet.NewReader(frDis.payload))
		if lDis.Reason != 2 {
			t.Fatalf("expected dismiss reason=2, got %+v", lDis)
		}
		seenDis[lDis.UclientSid] = true
	}
	if ds.ctrl.teams.TeamCount() != 0 {
		t.Fatalf("expected 0 teams after dismiss, got %d", ds.ctrl.teams.TeamCount())
	}

	if u := ds.ctrl.Stats()["unknown_ids"].(map[uint32]uint64); len(u) != 0 {
		t.Fatalf("unexpected ctrl unknown_ids: %v", u)
	}
}
