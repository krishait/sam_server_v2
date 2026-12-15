package ctrl

import (
	"fmt"
	"testing"
	"time"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

// TestCentralModeAllPlatformTypes runs one home cluster against a central
// (central_mode) ctrl and sends a player of each of the 6 platform types
// (team, arena, battle, chaos war, blood, each birth; PlatformHolder[0..5])
// through register -> GS judge -> central match -> invite -> PlayerChangeCS ->
// ChangeCS_Re, and checks the role is frozen at home (net_v2 section 3).
func TestCentralModeAllPlatformTypes(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	cross.ctrl.platform.SetMatchSize(1)
	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && !(home.ctrl.CanCross() && len(cross.ctrl.centralHub.ConnectedClusterIDs()) == 1) {
		time.Sleep(15 * time.Millisecond)
	}
	if !home.ctrl.CanCross() {
		t.Fatal("home did not connect to central")
	}

	for pt := int32(0); pt <= 5; pt++ {
		if pt == PlatformTypeBlood {
			continue // blood is a local queue in the original (BloodManager), see blood_test.go
		}
		if isCrossRegisterPlatform(pt) {
			continue // arena / battle / chaos war use PlatformRegister: platform_battle_test.go, central_platform_register_test.go
		}
		t.Run(fmt.Sprintf("type%d", pt), func(t *testing.T) {
			aid := []byte(fmt.Sprintf("uid_pt%d", pt))
			roleID := int64(510001 + pt)
			usid := uint32(9100 + pt)
			tid := 300 + pt
			seedCrossTestPlayer(t, home.st, aid, roleID, fmt.Sprintf("Pt%d", pt), 2)
			loginTestPlayer(t, home, aid, roleID, usid, nil, nil)

			_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
				Roleid: roleID, PlatformType: pt, TID: tid, UclientSid: usid,
			})
			judgeFr := waitProtoMatching(t, home.line, uproto.TypeGPlatformRegisterJudge, func(b []byte) bool {
				var j uproto.GPlatformRegisterJudge
				return decodeProto(b, &j) == nil && j.Roleid == roleID
			})
			var judge uproto.GPlatformRegisterJudge
			_ = decodeProto(judgeFr.payload, &judge)
			_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{
				Roleid: roleID, RegID: judge.RegID, PlatformType: pt, TID: tid,
			})
			regFr := waitProtoMatching(t, home.gate, uproto.TypePlatformRegisterRe, func(b []byte) bool {
				var r uproto.PlatformRegisterRe
				return decodeProto(b, &r) == nil && r.Roleid == roleID
			})
			var reg uproto.PlatformRegisterRe
			_ = decodeProto(regFr.payload, &reg)
			if reg.Retcode != 0 {
				t.Fatalf("PlatformRegisterRe retcode %d", reg.Retcode)
			}
			invFr := waitProtoMatching(t, home.gate, uproto.TypePlatformTeamInvite, func(b []byte) bool {
				var i uproto.PlatformTeamInvite
				return decodeProto(b, &i) == nil && i.PlatformType == pt
			})
			var inv uproto.PlatformTeamInvite
			_ = decodeProto(invFr.payload, &inv)
			_ = home.gate.pc.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{
				Roleid: roleID, PlatformType: inv.PlatformType, TID: inv.TID, PoolID: inv.PoolID,
				WaitTeamID: inv.WaitTeamID, UclientSid: usid,
			})
			if pt == PlatformTypeTeam {
				_ = waitRPC(t, cross.line, uproto.TypeInstanceCreate, func(b []byte, m *uproto.InstanceCreateReq) error {
					return decodeProto(b, m)
				}, &uproto.InstanceCreateRes{
					Retcode:    0,
					InstanceID: 736,
				})
			}
			pccsFr := waitProtoMatching(t, home.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
				var c uproto.PlayerChangeCS
				return decodeProto(b, &c) == nil && c.Roleid == roleID
			})
			var pccs uproto.PlayerChangeCS
			_ = decodeProto(pccsFr.payload, &pccs)
			if pccs.Flag != 1 {
				t.Fatalf("PlayerChangeCS flag %d", pccs.Flag)
			}
			_ = home.line.pc.SendProto(uproto.TypePlayerChangeCSRe, &uproto.PlayerChangeCSRe{
				Roleid: roleID, Flag: 1, PlatformType: pt, UclientSid: usid,
			})
			ccsFr := waitCrossProto(t, home.gate, uproto.TypeChangeCSRe)
			var ccs uproto.ChangeCSRe
			if decodeProto(ccsFr.payload, &ccs) != nil || ccs.Retcode != 0 || ccs.DstClusterID != 100 {
				t.Fatalf("ChangeCSRe = %+v", ccs)
			}
			_ = home.st.ReadTx(func(tx *store.Tx) error {
				raw, _, _ := tx.Get("base", uproto.KeyI64(roleID))
				var rb uproto.RoleBase
				_ = decodeProto(raw, &rb)
				if rb.Status&uproto.BaseStatusFrozen == 0 {
					t.Fatalf("role not frozen at home, status=%d", rb.Status)
				}
				return nil
			})
		})
	}
}
