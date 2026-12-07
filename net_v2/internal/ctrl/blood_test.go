package ctrl

import (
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
	for _, p := range ps[:2] {
		_ = ds.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Roleid: p.role, PlatformType: PlatformTypeBlood, TID: 777, WaitTeamID: ia.WaitTeamID, UclientSid: p.usid})
	}
	cf := waitProtoMatching(t, ds.line, uproto.TypeInstanceCreate, func(b []byte) bool { return len(b) > 4 })
	var cr uproto.InstanceCreateReq
	if err := decodeProto(cf.payload[4:], &cr); err != nil { // rpc: xid first
		t.Fatal(err)
	}
	if cr.PlatformType != PlatformTypeBlood || cr.WorldType != bloodWorldType || cr.TID != 777 || len(cr.RoleList) != 2 || cr.From != 1 {
		t.Fatalf("InstanceCreateReq = %+v", cr)
	}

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
