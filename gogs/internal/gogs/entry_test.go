package gogs

import (
	"bytes"
	"encoding/binary"
	"os"
	"reflect"
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func skinBlob(list ...skinInfo) []byte {
	b := []byte{1}
	b = binary.LittleEndian.AppendUint16(b, uint16(len(list)))
	for _, k := range list {
		b = binary.LittleEndian.AppendUint16(b, k.id)
		b = binary.LittleEndian.AppendUint64(b, uint64(k.end))
	}
	return b
}

func TestParseSkins(t *testing.T) {
	const now = 1000
	for name, c := range map[string]struct {
		data []byte
		def  uint16
		want []skinInfo
	}{
		"no data":          {nil, 7, []skinInfo{{7, -1}}},
		"empty list":       {skinBlob(), 7, []skinInfo{{7, -1}}}, // 3 bytes: still under one record
		"no default known": {nil, 0, nil},
		"expired dropped":  {skinBlob(skinInfo{1, -1}, skinInfo{2, now}, skinInfo{3, now + 1}), 7, []skinInfo{{1, -1}, {3, now + 1}}},
		"wrong length":     {append(skinBlob(skinInfo{1, -1}), 0), 7, nil},
		"negative count":   {[]byte{1, 0xff, 0xff, 0, 0, 0, 0, 0, 0, 0}, 7, nil},
	} {
		if got := parseSkins(c.data, c.def, now); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// The bytes the gs writes (S2C::CMD::Make<world_status>, Make<player_skin_data>).
func TestEntryPacketBytes(t *testing.T) {
	sp := gsproto.Default()
	b, err := sp.Encode(gsproto.S2C, "world_status", map[string]any{"worldType": 16, "param1": 0, "param2": 0, "param3": 0, "param4": 0})
	if want := append([]byte{1, 0, 16}, make([]byte, 24)...); err != nil || !bytes.Equal(b, want) {
		t.Fatalf("world_status % x (%v), want % x", b, err, want)
	}
	b, err = sp.Encode(gsproto.S2C, "player_skin_data", skinFields([]skinInfo{{0x0102, -1}}))
	if want := []byte{207, 0, 1, 0, 2, 1, 255, 255, 255, 255, 255, 255, 255, 255}; err != nil || !bytes.Equal(b, want) {
		t.Fatalf("player_skin_data % x (%v), want % x", b, err, want)
	}
	if b, err = sp.Encode(gsproto.S2C, "player_skin_data", skinFields(nil)); err != nil || !bytes.Equal(b, []byte{207, 0, 0, 0}) {
		t.Fatalf("no skins: % x (%v)", b, err)
	}
}

func TestWorldStatusType(t *testing.T) {
	s := New(DefaultConfig())
	if s.worldStatusType(2) != 1 {
		t.Fatal("no gs.conf: general world")
	}
	s.trans = &transportSys{types: map[int32]int{2: 1, 21: 16, 101: 2}}
	for w, want := range map[int32]int{2: 1, 21: 16, 101: 1, 999: 1} {
		if got := s.worldStatusType(w); got != want {
			t.Errorf("world %d: type %d, want %d", w, got, want)
		}
	}
}

// The first client command brings self_info .. world_status; get_all_data is
// answered by the bags with player_skin_data last and no self_info, which
// would make the client ask again without end.
func TestEntrySequence(t *testing.T) {
	s := New(DefaultConfig())
	s.defaultSkins = map[int]uint16{2: 1201}
	var bagPkts int
	s.bags.out = func(*Player, []byte) { bagPkts++ }
	p := &Player{RoleID: 1, GateID: 1, UclientSid: 5, Prof: 2, Level: 30, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	s.world.add(p)
	cmd := func(b ...byte) { s.handleC2S(&uproto.C2SLineData{Roleid: 1, UclientSid: 5, Data: b}) }
	count := func(name string) int { return s.Stats()["s2c."+name] }

	next := testGateCapture(t, s)
	got := make(chan *gsproto.Msg, 16)
	go func() {
		for i := 0; i < 5; i++ {
			got <- next()
		}
		close(got)
	}()
	cmd(8, 0, 1, 1, 1) // get_all_data as the first command
	var names []string
	var last *gsproto.Msg
	for m := range got {
		names, last = append(names, m.Name), m
	}
	if want := []string{"self_info", "self_info_00", "world_status", "branch_skill_data", "player_skin_data"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("sent %v, want %v", names, want)
	}
	if bagPkts == 0 {
		t.Fatal("no bags in the get_all_data answer")
	}
	v, _ := last.Fields.Get("skinInfo")
	arr, _ := v.([]any)
	if len(arr) != 1 {
		t.Fatalf("skins %v", last.Fields)
	}
	rec, _ := arr[0].(gsproto.Obj)
	if in, ok := rec.Get("skinInfo"); ok {
		rec, _ = in.(gsproto.Obj)
	}
	if id, _ := rec.Int("unlock_skin_id"); id != 1201 {
		t.Fatalf("default skin: %v", last.Fields)
	}

	go next()
	cmd(8, 0, 1, 1, 1)
	if count("self_info") != 1 || count("world_status") != 1 || count("player_skin_data") != 2 {
		t.Fatalf("second get_all_data: %v", s.Stats())
	}
}

// TestDefaultSkinsData reads the default skins from the real data_base.
func TestDefaultSkinsData(t *testing.T) {
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" {
		t.Skip("GOGS_GS_CONF not set")
	}
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot = conf, data
	s := New(cfg)
	for prof := 1; prof <= 6; prof++ {
		if s.defaultSkins[prof] == 0 {
			t.Errorf("prof %d has no default skin", prof)
		}
	}
	if s.trans == nil || s.worldStatusType(9) != 1 || s.worldStatusType(21) != 16 {
		t.Error("world types not read from gs.conf")
	}
	t.Logf("default skins %v", s.defaultSkins)
}

// TestEnterWorldExSendsSelfAndWorldStatus ensures gogs sends self_info,
// self_info_00 and world_status immediately when ctrl delivers EnterWorldEx (19),
// even before the client sends any C2S command (required by WebGL clients).
func TestEnterWorldExSendsSelfAndWorldStatus(t *testing.T) {
	s := New(DefaultConfig())
	s.defaultSkins = map[int]uint16{2: 1201}
	s.bags.out = func(*Player, []byte) {}
	p := &Player{RoleID: 42, GateID: 1, UclientSid: 9, Prof: 2, Level: 30, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	s.world.add(p)

	next := testGateCapture(t, s)
	w := gnet.NewWriter(32)
	(&uproto.EnterWorld{Roleid: 42, GateID: 1, UclientSid: 9}).Encode(w)
	s.onCtrlFrame(nil, uproto.TypeEnterWorldEx, w.Bytes())

	var names []string
	for i := 0; i < 3; i++ {
		names = append(names, next().Name)
	}
	if want := []string{"self_info", "self_info_00", "world_status"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("EnterWorldEx sent %v, want %v", names, want)
	}

	// Subsequent get_all_data must NOT duplicate self_info or world_status.
	c2sDone := make(chan struct{})
	go func() {
		defer close(c2sDone)
		s.handleC2S(&uproto.C2SLineData{Roleid: 42, UclientSid: 9, Data: []byte{8, 0, 1, 1, 1}})
	}()
	var after []string
	for i := 0; i < 2; i++ {
		after = append(after, next().Name)
	}
	<-c2sDone
	if want := []string{"branch_skill_data", "player_skin_data"}; !reflect.DeepEqual(after, want) {
		t.Fatalf("get_all_data after EnterWorldEx sent %v, want %v", after, want)
	}
	count := func(name string) int { return s.Stats()["s2c."+name] }
	if count("self_info") != 1 || count("world_status") != 1 || count("player_skin_data") != 1 {
		t.Fatalf("unexpected counts: %v", s.Stats())
	}
}
