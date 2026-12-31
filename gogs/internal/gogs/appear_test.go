package gogs

import (
	"encoding/binary"
	"net"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func testGateCapture(t *testing.T, s *Server) func() *gsproto.Msg {
	t.Helper()
	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
	l := newLink("gate", "", nil, nil)
	l.conn = c1
	l.up.Store(true)
	s.gates = []*link{l}
	var buf []byte
	return func() *gsproto.Msg {
		t.Helper()
		tmp := make([]byte, 4096)
		for {
			if typeID, payload, used, ok, err := gnet.PeekFrame(buf, maxFrame); err != nil {
				t.Fatal(err)
			} else if ok {
				buf = buf[used:]
				if typeID != uproto.TypeS2CLineData {
					t.Fatalf("frame type %d, want S2CLineData", typeID)
				}
				var m uproto.C2SLineData
				if err := m.Decode(gnet.NewReader(payload)); err != nil {
					t.Fatal(err)
				}
				return s.spec.Decode(gsproto.S2C, m.Data)
			}
			_ = c2.SetReadDeadline(time.Now().Add(3 * time.Second))
			n, err := c2.Read(tmp)
			if err != nil {
				t.Fatal(err)
			}
			buf = append(buf, tmp[:n]...)
		}
	}
}

func makeQueryPkt(cmd uint16, ids ...int64) []byte {
	b := make([]byte, 4+8*len(ids))
	binary.LittleEndian.PutUint16(b[0:], cmd)
	binary.LittleEndian.PutUint16(b[2:], uint16(len(ids)))
	for i, id := range ids {
		binary.LittleEndian.PutUint64(b[4+8*i:], uint64(id))
	}
	return b
}

func TestPlayerAppearPackets(t *testing.T) {
	s := New(DefaultConfig())
	info := &roleData{
		SpouseId:    9001,
		MarryStatus: 2,
		LeagueId:    7001,
		LeagueCaste: 3,
		Detail: uproto.RoleDetail{
			Prof:        4,
			Branch:      2,
			Level:       55,
			SkinId:      1204,
			EffectLevel: 5,
			WingId:           3102,
			CurTitle:         4401,
			FightValue:       98765,
			MilitaryRankData: []byte{1, 0, 0, 0, 4, 0, 0, 0, 7, 0, 0, 0},
			MountData:        testMountData(28001, 28001, [][2]int32{{28001, 7}}, nil),
		},
	}
	p := &Player{RoleID: 65537, GateID: 1, UclientSid: 11, Prof: 4, Level: 55, Exp: 123456, WorldTid: 2,
		X: 10, Y: 20, Z: 30, Dir: 64, info: info, visible: map[int64]bool{}}
	s.equipSt().mu.Lock()
	s.equipSt().crc[p.RoleID] = 4242
	s.equipSt().mu.Unlock()
	s.world.add(p)
	s.combat = &combatSys{s: s, actors: map[int64]*combatActor{p.RoleID: {dead: true, known: true}}}

	// Encode and decode player_enter_slice (other player view).
	rawOther, err := s.spec.Encode(gsproto.S2C, "player_enter_slice", map[string]any{"info": s.playerInfo(p)})
	if err != nil {
		t.Fatalf("encode player_enter_slice: %v", err)
	}
	decOther := s.spec.Decode(gsproto.S2C, rawOther)
	if decOther.Name != "player_enter_slice" || decOther.Err != "" {
		t.Fatalf("decode player_enter_slice: %+v", decOther)
	}
	oi, _ := decOther.Fields.Get("info")
	of, _ := oi.(gsproto.Obj)
	for k, want := range map[string]int64{
		"cid": 65537, "equipCRC": 4242, "profession": 4, "branch": 2, "level": 55,
		"power": 98765, "skinId": 1204, "spouseId": 9001, "marry_status": 2,
		"title_big_level": 4, "title_small_level": 7,
	} {
		if v, ok := of.Int(k); !ok || v != want {
			t.Fatalf("player_info.%s = %v (ok=%v), want %d", k, v, ok, want)
		}
	}
	ostV, _ := of.Get("infoState")
	ost, _ := ostV.(gsproto.Obj)
	wantState := uint64(stateDead | stateRiding | stateLeague | stateTitle | stateSpouse | stateWing)
	if sv, _ := ost.Get("state"); sv != wantState {
		t.Fatalf("player_info.infoState.state = %#x, want %#x", sv, wantState)
	}
	for k, want := range map[string]int64{
		"idLeague": 7001, "caste": 3, "idRiding": 28001, "ridingLvl": 7, "show_title": 4401, "idSpouse": 9001, "wingId": 3102,
	} {
		if v, ok := ost.Int(k); !ok || v != want {
			t.Fatalf("player_info.infoState.%s = %v (ok=%v), want %d", k, v, ok, want)
		}
	}

	// Verify sendSelf emits self_info with full appearance fields.
	next := testGateCapture(t, s)
	done := make(chan *gsproto.Msg, 1)
	go func() { done <- next() }()
	s.sendSelf(p)
	decSelf := <-done
	if decSelf.Name != "self_info" || decSelf.Err != "" {
		t.Fatalf("decode self_info: %+v", decSelf)
	}
	for k, want := range map[string]int64{
		"cid": 65537, "crcE": 4242, "prof": 4, "branch": 2, "level": 55, "skinId": 1204, "spouseId": 9001, "marry_status": 2,
		"title_big_level": 4, "title_small_level": 7,
	} {
		if v, ok := decSelf.Fields.Int(k); !ok || v != want {
			t.Fatalf("self_info.%s = %v (ok=%v), want %d", k, v, ok, want)
		}
	}
}

func TestGetOthersEquipAndQueryPlayerInfo(t *testing.T) {
	s := New(DefaultConfig())
	var sent [][]byte
	s.bags.out = func(p *Player, pkt []byte) { sent = append(sent, pkt) }

	viewer := &Player{RoleID: 1001, GateID: 1, UclientSid: 1, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	target := &Player{
		RoleID: 1002, GateID: 1, UclientSid: 2, Prof: 1, Level: 40, WorldTid: 2,
		info: &roleData{
			Detail: uproto.RoleDetail{Prof: 1, Branch: 1, Level: 40, SkinId: 2001, EffectLevel: 3, FightValue: 5000},
			Bag:    uproto.RoleBag{Equipment: []uproto.RoleItem{{Id: 12345, Pos: 0, TotalCount: 1, MaxCount: 1}}},
		},
		visible: map[int64]bool{},
	}
	otherWorld := &Player{RoleID: 1003, GateID: 1, UclientSid: 3, WorldTid: 3, info: &roleData{}, visible: map[int64]bool{}}
	s.world.add(viewer)
	s.world.add(target)
	s.world.add(otherWorld)
	s.equipSt().mu.Lock()
	s.equipSt().crc[target.RoleID] = 777
	s.equipSt().mu.Unlock()

	s.enterPlayer(viewer) // with the visits of the day and the grades (instEnter)
	sent = nil

	// Test truncated / empty payload safety.
	s.handleGetOthersEquip(viewer, []byte{30, 0})
	if len(sent) != 0 {
		t.Fatalf("expected no packets on truncated payload, got %d", len(sent))
	}

	// Test C2S get_others_equipment (30): includes same-world target, ignores other-world & unknown.
	s.handleC2S(&uproto.C2SLineData{Roleid: viewer.RoleID, UclientSid: viewer.UclientSid,
		Data: makeQueryPkt(30, target.RoleID, otherWorld.RoleID, 999999)})
	if len(sent) != 1 {
		t.Fatalf("equipment_data count = %d, want 1", len(sent))
	}
	eqMsg := s.spec.Decode(gsproto.S2C, sent[0])
	if eqMsg.Name != "equipment_data" || eqMsg.Err != "" {
		t.Fatalf("decoded equipment_data: %+v", eqMsg)
	}
	for k, want := range map[string]int64{"crc": 777, "idPlayer": 1002, "effectLvl": 3, "weaponID": 12345} {
		if v, ok := eqMsg.Fields.Int(k); !ok || v != want {
			t.Fatalf("equipment_data.%s = %v (ok=%v), want %d", k, v, ok, want)
		}
	}

	// Test C2S query_player_info (279): returns player_info_list for same-world target only.
	next := testGateCapture(t, s)
	done := make(chan *gsproto.Msg, 1)
	go func() { done <- next() }()
	s.handleC2S(&uproto.C2SLineData{Roleid: viewer.RoleID, UclientSid: viewer.UclientSid,
		Data: makeQueryPkt(279, target.RoleID, target.RoleID, otherWorld.RoleID, viewer.RoleID)})
	listMsg := <-done
	if listMsg.Name != "player_info_list" || listMsg.Err != "" {
		t.Fatalf("decoded player_info_list: %+v", listMsg)
	}
	if n, _ := listMsg.Fields.Int("count"); n != 1 {
		t.Fatalf("player_info_list.count = %d, want 1", n)
	}
	arrV, _ := listMsg.Fields.Get("infoList")
	arr, _ := arrV.([]any)
	if len(arr) != 1 {
		t.Fatalf("player_info_list len = %d, want 1", len(arr))
	}
	elem, _ := arr[0].(gsproto.Obj)
	innerV, _ := elem.Get("infoList")
	inner, _ := innerV.(gsproto.Obj)
	if v, _ := inner.Int("cid"); v != 1002 {
		t.Fatalf("player_info_list[0].cid = %d, want 1002", v)
	}
	if v, _ := inner.Int("skinId"); v != 2001 {
		t.Fatalf("player_info_list[0].skinId = %d, want 2001", v)
	}
}

// TestSpiritAppears: the active spirit and the soul weapon are in the object
// info; without them the client takes the spirit off at every entry of a world.
func TestSpiritAppears(t *testing.T) {
	s := New(DefaultConfig())
	p := &Player{RoleID: 1, WorldTid: 2, visible: map[int64]bool{}, info: &roleData{}}
	s.world.add(p)
	// ServantManager::Save: version, no servants, 1 lucky slot, no slot used, no shapes, the active one
	p.info.Detail.ServantData = []byte{4, 0, 0, 1, 0, 0, 0x39, 0x30, 0, 0}
	p.info.Detail.HorcruxData = []byte{1, 0, 0, 0, 7, 0, 0, 0, 0, 0}
	st := s.otherState(p)
	if v := st["state"].(uint64); v&stateServant == 0 || v&stateHorcrux == 0 {
		t.Fatalf("state %x", v)
	}
	if st["servantId"] != uint32(12345) || st["horcruxId"] != uint32(7) {
		t.Fatalf("spirit %v, soul weapon %v", st["servantId"], st["horcruxId"])
	}
	p.info.Detail.ServantData = []byte{4, 0, 0, 1, 0, 0, 0xff, 0xff, 0xff, 0xff}
	if v := s.otherState(p)["state"].(uint64); v&stateServant != 0 {
		t.Fatal("a spirit without one")
	}
}
