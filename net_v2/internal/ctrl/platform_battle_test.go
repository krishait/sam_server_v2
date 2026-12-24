package ctrl

import (
	"net"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// fakeCentral accepts the home ctrl's central link like the C++ cross ctrl:
// it announces itself with LoadExchange and records every frame.
func fakeCentral(t *testing.T) (string, chan *crossTestPeer) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	peers := make(chan *crossTestPeer, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		cp := &crossTestPeer{pc: newPeerConn("fake-central", 1, conn), ch: make(chan crossTestFrame, 64)}
		go readPeerFrames(cp.pc, func(typeID uint32, payload []byte) {
			if uproto.IsRPC(typeID) && len(payload) >= 4 {
				rawXID := uint32(payload[0])<<24 | uint32(payload[1])<<16 | uint32(payload[2])<<8 | uint32(payload[3])
				if rawXID&gnet.RPCRequestBit == 0 {
					return
				}
			}
			cp.ch <- crossTestFrame{typeID: typeID, payload: append([]byte(nil), payload...)}
		})
		_ = cp.pc.SendProto(uproto.TypeLoadExchange, &uproto.LoadExchange{
			ClusterID: 100, GateVersion: 17859, DataDataVersion: 229089, DataStructVersion: 1,
			TaskDataVersion: 231332, TaskStructVersion: 101,
		})
		peers <- cp
	}()
	return ln.Addr().String(), peers
}

func TestBattlePool(t *testing.T) {
	cases := []struct {
		typ, tid int32
		lv       uint8
		want     int32
	}{
		{2, 7250, 10, 1}, {2, 7250, 24, 1}, {2, 7250, 25, 2}, {2, 7250, 45, 3}, {2, 7250, 55, 4},
		{2, 7250, 65, 5}, {2, 7250, 90, 6}, {2, 9103, 90, 1}, {2, 13807, 65, 1}, {3, 9103, 90, 6}, {5, 13807, 65, 1},
	}
	for _, c := range cases {
		if got := battlePool(c.typ, c.tid, c.lv); got != c.want {
			t.Errorf("battlePool(%d,%d,%d) = %d, want %d", c.typ, c.tid, c.lv, got, c.want)
		}
	}
}

func TestBattleRegisterGoesToCentralAsPlatformRegister(t *testing.T) {
	addr, peers := fakeCentral(t)
	home := startDualClusterStack(t, 2, false, addr)
	var central *crossTestPeer
	select {
	case central = <-peers:
	case <-time.After(4 * time.Second):
		t.Fatal("home ctrl did not connect to central")
	}
	deadline := time.Now().Add(4 * time.Second)
	for !home.ctrl.CanCross() {
		if time.Now().After(deadline) {
			t.Fatal("home never became CanCross")
		}
		time.Sleep(15 * time.Millisecond)
	}

	aid := []byte("uid_battle")
	roleID := int64(600001)
	seedCrossTestPlayer(t, home.st, aid, roleID, "BattleHero", 2)
	icKey := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	ocKey := []byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	loginTestPlayer(t, home, aid, roleID, 9101, icKey, ocKey)

	// random flag set by the client: battle still judges the tid (no rand judge)
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid: roleID, PlatformType: PlatformTypeBattle, TID: 7250, RandomRegister: 1, UclientSid: 9101,
	})
	jfr := waitCrossProto(t, home.line, uproto.TypeGPlatformRegisterJudge)
	var judge uproto.GPlatformRegisterJudge
	if decodeProto(jfr.payload, &judge) != nil || judge.TID != 7250 || judge.PlatformType != PlatformTypeBattle {
		t.Fatalf("judge = %+v", judge)
	}
	_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{
		Roleid: roleID, RegID: judge.RegID, PlatformType: PlatformTypeBattle, TID: 7250,
	})

	rfr := waitCrossProto(t, central, uproto.TypePlatformRegister)
	var reg uproto.PlatformRegister
	if err := decodeProto(rfr.payload, &reg); err != nil {
		t.Fatal(err)
	}
	if reg.Roleid != roleID || reg.TID != 7250 || reg.PlatformType != 2 || reg.ClusterID != 2 || reg.PoolID < 1 || reg.PoolID > 6 || len(reg.MemberList) != 1 {
		t.Fatalf("central PlatformRegister = %+v", reg)
	}
	// no team-platform MoveToCross and no local Register_Re
	select {
	case fr := <-central.ch:
		if fr.typeID == uproto.TypePlatformMoveToCross {
			t.Fatal("battle still sent as PlatformMoveToCross")
		}
	case <-time.After(200 * time.Millisecond):
	}

	// central accepts -> client gets PlatformRegister_Re
	_ = central.pc.SendProto(uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
		Roleid: roleID, PlatformType: 2, TID: 7250, PoolID: reg.PoolID, ClusterID: 2, MemberList: reg.MemberList,
	})
	gfr := waitCrossProto(t, home.gate, uproto.TypePlatformRegisterRe)
	var gre uproto.PlatformRegisterRe
	if decodeProto(gfr.payload, &gre) != nil || gre.Retcode != 0 || gre.UclientSid != 9101 || gre.TID != 7250 {
		t.Fatalf("gate PlatformRegister_Re = %+v", gre)
	}

	// cancel -> PlatformPlayerLeave to central, its Cancel_Re back to the client
	deadline = time.Now().Add(2 * time.Second)
	for !home.ctrl.platform.battle.has(roleID, 2, 7250) {
		if time.Now().After(deadline) {
			t.Fatal("role not marked registered cross")
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = home.gate.pc.SendProto(uproto.TypePlatformCancel, &uproto.PlatformCancel{Roleid: roleID, PlatformType: 2, TID: 7250, UclientSid: 9101})
	lfr := waitCrossProto(t, central, uproto.TypePlatformPlayerLeave)
	var leave uproto.PlatformPlayerLeave
	if decodeProto(lfr.payload, &leave) != nil || leave.Roleid != roleID || leave.PlatformType != 2 || leave.TID != 7250 || leave.ClusterID != 2 || leave.Flag != 1 {
		t.Fatalf("PlatformPlayerLeave = %+v", leave)
	}
	_ = central.pc.SendProto(uproto.TypePlatformCancelRe, &uproto.PlatformCancelRe{Roleid: roleID, PlatformType: 2, TID: 7250})
	cfr := waitCrossProto(t, home.gate, uproto.TypePlatformCancelRe)
	var cre uproto.PlatformCancelRe
	if decodeProto(cfr.payload, &cre) != nil || cre.Roleid != roleID || cre.UclientSid != 9101 {
		t.Fatalf("gate PlatformCancel_Re = %+v", cre)
	}
}
