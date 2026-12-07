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

// TestHomeEnterClose drives CommonCommand 7/8/9 against the ctrl: the owner
// enters (InstanceCreate {from 3} to the home line, then PlayerChangeLine
// reason 25), a stranger enters while access allows everyone, a stranger is
// refused when it does not, preclose + close confirm, InstanceDestroy forgets
// the instance. GHouseInfoGet_Re carries Tid / HouseType from HOME_CONFIG.
func TestHomeEnterClose(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	h := ds.ctrl.home()
	h.mu.Lock()
	h.loaded = true
	h.configs = map[int32]homeConfig{3: {tid: 9684, houseType: 2}, -1: {tid: 9701, houseType: 0}}
	h.mu.Unlock()

	var roles []int64
	for i := 0; i < 3; i++ {
		aid := []byte(fmt.Sprintf("uid_home%d", i))
		rid := int64(630001 + i)
		seedCrossTestPlayer(t, ds.st, aid, rid, fmt.Sprintf("Home%d", i), 2)
		loginTestPlayer(t, ds, aid, rid, uint32(9400+i), nil, nil)
		roles = append(roles, rid)
	}
	owner, guest, stranger := roles[0], roles[1], roles[2]
	hm := ds.ctrl.ext.house
	hm.mu.Lock()
	hm.loaded = true
	hm.houses[houseKey{55, 3}] = uproto.HouseInfo{Id: 3, Statu: 2, OwnerId: owner, Access: 0x10}
	hm.houses[houseKey{55, 30}] = uproto.HouseInfo{Id: 30, Statu: 0}
	hm.mu.Unlock()

	cc := func(cmd int32, l1, l2 int64) {
		_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: cmd, P1_64: l1, P2_64: l2})
	}
	waitEnter := func(role int64) uproto.PlayerChangeLine {
		fr := waitProtoMatching(t, ds.line, uproto.TypePlayerChangeLine, func(b []byte) bool {
			var m uproto.PlayerChangeLine
			return decodeProto(b, &m) == nil && m.Roleid == role
		})
		var m uproto.PlayerChangeLine
		_ = decodeProto(fr.payload, &m)
		return m
	}
	waitCC := func(cmd int32) uproto.CommonCommand {
		fr := waitProtoMatching(t, ds.line, uproto.TypeCommonCommand, func(b []byte) bool {
			var m uproto.CommonCommand
			return decodeProto(b, &m) == nil && m.Cmd == cmd
		})
		var m uproto.CommonCommand
		_ = decodeProto(fr.payload, &m)
		return m
	}

	// owner enters: the home instance is created on the home line
	cc(commonCmdEnterHome, owner, owner)
	fr := waitProtoMatching(t, ds.line, uproto.TypeInstanceCreate, func(b []byte) bool { return len(b) > 4 })
	var req uproto.InstanceCreateReq
	if err := decodeProto(fr.payload[4:], &req); err != nil {
		t.Fatal(err)
	}
	if req.From != 3 || req.WorldType != homeInstanceWorldType || req.TID != homeInstanceTID || req.CreatorID != owner || req.RealCreatorID != owner || len(req.RoleList) != 1 {
		t.Fatalf("InstanceCreateReq = %+v", req)
	}
	_ = ds.line.pc.SendRPCResponse(uproto.TypeInstanceCreate, binary.BigEndian.Uint32(fr.payload[:4]), &uproto.InstanceCreateRes{Retcode: 0, InstanceID: 4242})
	if m := waitEnter(owner); m.Reason != homeEnterReason || m.WorldPos.WorldID != 4242 || m.LineID != 1 || m.WorldTid != homeInstanceTID {
		t.Fatalf("owner PlayerChangeLine = %+v", m)
	}

	// a stranger may enter while access 0x10 is set: straight into the instance
	cc(commonCmdEnterHome, guest, owner)
	if m := waitEnter(guest); m.WorldPos.WorldID != 4242 {
		t.Fatalf("guest PlayerChangeLine = %+v", m)
	}

	// access closed: refused with CommonCommand 7 back to the visitor's line
	hm.mu.Lock()
	hi := hm.houses[houseKey{55, 3}]
	hi.Access = 0
	hm.houses[houseKey{55, 3}] = hi
	hm.mu.Unlock()
	cc(commonCmdEnterHome, stranger, owner)
	if m := waitCC(commonCmdEnterHome); m.P1_64 != stranger || m.P2_64 != owner {
		t.Fatalf("refusal = %+v", m)
	}

	// preclose + close -> CommonCommand 6 with flag 1 (close it)
	cc(commonCmdPreCloseHom, owner, 0)
	cc(commonCmdCloseHome, owner, 4242)
	if m := waitCC(commonCmdHomeKeep); m.P1_64 != owner || m.P2_64 != 4242 || m.P1 != homeInstanceTID || m.P2 != 1 {
		t.Fatalf("close answer = %+v", m)
	}
	_ = ds.line.pc.SendProto(uproto.TypeInstanceDestroy, &uproto.InstanceDestroy{LineID: 1, InstanceID: 4242})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(ds.ctrl.AdminHomeInstances()) != 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if n := len(ds.ctrl.AdminHomeInstances()); n != 0 {
		t.Fatalf("%d home instances left after destroy", n)
	}

	// house list: Tid / HouseType from HOME_CONFIG (house 30 uses the -1 record)
	for _, id := range []int32{3, 30} {
		_ = ds.line.pc.SendProto(uproto.TypeGHouseInfoGet, &uproto.GHouseInfoGet{Roleid: owner, WorldId: 55, HouseId: id})
		fr := waitProtoMatching(t, ds.line, uproto.TypeGHouseInfoGetRe, nil)
		var re uproto.GHouseInfoGetRe
		_ = decodeProto(fr.payload, &re)
		want := map[int32][2]int32{3: {9684, 2}, 30: {9701, 0}}[id]
		if re.Retcode != 0 || re.Size != 1 || int32(re.Tid[0]) != want[0] || re.HouseType[0] != want[1] {
			t.Fatalf("house %d: GHouseInfoGet_Re = %+v", id, re)
		}
	}
}

// TestHomeConfigsRealData reads HOME_CONFIG from data_base.bytes.
func TestHomeConfigsRealData(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	c := homeConfigsFrom(el)
	if len(c) != 21 {
		t.Fatalf("%d home configs, want 21 (houses 0..19 + normal -1)", len(c))
	}
	if c[0].tid != 9636 || c[0].houseType != 3 || c[-1].tid != 9701 {
		t.Fatalf("configs %+v", c)
	}
}
