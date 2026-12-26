package gogs

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"samnet/internal/config"
	"samnet/internal/ctrl"
	"samnet/internal/gate"
	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/gsbot"
	"samnet/internal/gsproto"
	"samnet/internal/handler"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// invTestServer is a line without data files: item templates are set by hand.
func invTestServer(t *testing.T, tmpls map[int32]*itemTmpl) (*Server, *[][]byte) {
	t.Helper()
	s := New(DefaultConfig())
	s.bagInit()
	for k, v := range tmpls {
		s.bags.tmpls[k] = v
	}
	var mu sync.Mutex
	var sent [][]byte
	s.bags.out = func(_ *Player, pkt []byte) {
		mu.Lock()
		sent = append(sent, append([]byte(nil), pkt...))
		mu.Unlock()
	}
	return s, &sent
}

func invPlayer(s *Server, id int64, bag uproto.RoleBag) *Player {
	p := &Player{RoleID: id, WorldTid: 2, visible: map[int64]bool{}, info: &roleData{Bag: bag, CashTotal: 500, CashUsed: 120}}
	p.info.Detail.EffectLevel, p.info.Detail.MaxEffectLevel = 2, 3
	s.world.add(p)
	return p
}

func ri(tid, pos, count int32) uproto.RoleItem {
	return uproto.RoleItem{Id: tid, Location: 0, Pos: pos, TotalCount: count, MaxCount: 99, Proctype: 0x10, Guid: int64(tid)*1000 + int64(pos), Data: []byte{byte(pos), 1, 2}}
}

func c2s(id uint16, body ...any) []byte {
	b := binary.LittleEndian.AppendUint16(nil, id)
	for _, v := range body {
		switch x := v.(type) {
		case uint8:
			b = append(b, x)
		case uint16:
			b = binary.LittleEndian.AppendUint16(b, x)
		case int32:
			b = binary.LittleEndian.AppendUint32(b, uint32(x))
		}
	}
	return b
}

// detailItem is what the client reads (UEInventory.ResetWithDetailData).
type detailItem struct {
	idx, tid, expire, state, count int32
	data                           []byte
}

func parseDetail(t *testing.T, pkt []byte) (loc uint8, size uint16, hdr [3]uint8, items []detailItem) {
	t.Helper()
	if binary.LittleEndian.Uint16(pkt) != s2cInventoryFull {
		t.Fatalf("not 76: %x", pkt)
	}
	loc, size = pkt[2], binary.LittleEndian.Uint16(pkt[3:])
	copy(hdr[:], pkt[5:8])
	n := binary.LittleEndian.Uint32(pkt[8:])
	c := pkt[12:]
	if int(n) != len(c) {
		t.Fatalf("content length %d, have %d", n, len(c))
	}
	cnt := int(int32(binary.LittleEndian.Uint32(c)))
	p := 4
	for i := 0; i < cnt; i++ {
		var d detailItem
		d.idx = int32(binary.LittleEndian.Uint32(c[p:]))
		d.tid = int32(binary.LittleEndian.Uint32(c[p+4:]))
		d.expire = int32(binary.LittleEndian.Uint32(c[p+8:]))
		d.state = int32(binary.LittleEndian.Uint32(c[p+12:]))
		d.count = int32(binary.LittleEndian.Uint32(c[p+16:]))
		l := int(binary.LittleEndian.Uint16(c[p+20:]))
		d.data = c[p+22 : p+22+l]
		p += 22 + l
		items = append(items, d)
	}
	if p != len(c) {
		t.Fatalf("content has %d extra bytes", len(c)-p)
	}
	return
}

func pktsOf(sent [][]byte, id uint16) [][]byte {
	var out [][]byte
	for _, p := range sent {
		if binary.LittleEndian.Uint16(p) == id {
			out = append(out, p)
		}
	}
	return out
}

func TestInventoryLoadAndAllData(t *testing.T) {
	s, sent := invTestServer(t, map[int32]*itemTmpl{
		100: {pile: 20, proc: 0x08 | 0x100 | 0x40},
		200: {pile: 1},
	})
	bag := uproto.RoleBag{Money: 3000000000, BindCash: 77, NormalCapacity: 10, EquipCapacity: 400,
		NormalBackpack: []uproto.RoleItem{ri(100, 0, 50), ri(100, 3, 5), ri(300, 4, 2), ri(200, 60, 1), ri(100, 5, 0)},
		Equipment:      []uproto.RoleItem{ri(200, 2, 1)},
		TempBackpack:   []uproto.RoleItem{ri(100, 0, 1)}}
	bag.NormalBackpack[1].Proctype = 0x18 | 0x20000000 // NeedInit: kept as stored
	p := invPlayer(s, 7, bag)
	s.invAllData(p, c2s(8, uint8(1), uint8(1), uint8(1)))

	full := pktsOf(*sent, s2cInventoryFull)
	if len(full) != 5 {
		t.Fatalf("want 5 detail bags (0,1,2,3,4), got %d", len(full))
	}
	loc, size, hdr, items := parseDetail(t, full[0])
	if loc != 0 || size != invMinSize || hdr != [3]uint8{2, 3, 3} {
		t.Fatalf("bag 0 header %d %d %v", loc, size, hdr)
	}
	// 100 x50 clamped to the pile 20; proc: template 0x140 without 0x18 | DB 0x10, 0x100 off -> 0x50
	// 100 at 3 NeedInit kept; 300 no template kept; 200 at 60 outside (48); count 0 dropped
	if len(items) != 3 || items[0].idx != 0 || items[0].count != 20 || items[0].state != 1 || string(items[0].data) != "\x00\x01\x02" {
		t.Fatalf("bag 0 items %+v", items)
	}
	if items[1].idx != 3 || items[1].count != 5 || items[1].state != 1|2 || items[2].tid != 300 {
		t.Fatalf("raw items %+v", items[1:])
	}
	if _, size, _, _ := parseDetail(t, full[1]); size != invMaxSize {
		t.Fatalf("equip backpack size %d", size)
	}
	if _, size, _, items := parseDetail(t, full[3]); size != invEquipSlots || len(items) != 1 || items[0].idx != 2 {
		t.Fatalf("equipment %d %+v", size, items)
	}
	if _, size, _, items := parseDetail(t, full[4]); size != 0 || len(items) != 0 {
		t.Fatalf("temp bag %d %+v", size, items)
	}
	money := pktsOf(*sent, s2cOwnMoney)
	if len(money) != 1 || int64(binary.LittleEndian.Uint64(money[0][2:])) != moneyCapacity {
		t.Fatalf("money %x", money)
	}
	if c := pktsOf(*sent, s2cPlayerCash); len(c) != 1 || binary.LittleEndian.Uint32(c[0][2:]) != 380 {
		t.Fatalf("cash %x", c)
	}
	if c := pktsOf(*sent, s2cBindCash); len(c) != 1 || binary.LittleEndian.Uint32(c[0][2:]) != 77 {
		t.Fatalf("bind cash %x", c)
	}
	// the client decodes them with the spec too
	for _, pk := range *sent {
		if m := s.spec.Decode(gsproto.S2C, pk); !m.Known || m.Err != "" {
			t.Fatalf("spec decode %x: %+v", pk, m)
		}
	}

	// simple bags: one record per slot
	*sent = nil
	s.handleInvCmd(p, "get_own_wealth", c2s(262, uint8(0), uint8(0), uint8(0)))
	simple := pktsOf(*sent, s2cInventory)
	if len(simple) != 4 || len(pktsOf(*sent, s2cOwnMoney)) != 1 {
		t.Fatalf("wealth: %d simple bags", len(simple))
	}
	if l := binary.LittleEndian.Uint32(simple[3][8:]); l != 4*9+16 { // equipment: 9 empty + 1 item
		t.Fatalf("simple equipment length %d", l)
	}

	// nothing changed: PutRole leaves the bag alone
	v := *p.info
	v.DataMask = 0
	s.invSave(p, &v)
	if v.DataMask != 0 {
		t.Fatal("unchanged bag saved")
	}
}

func TestInventoryCommands(t *testing.T) {
	s, sent := invTestServer(t, map[int32]*itemTmpl{100: {pile: 20}, 101: {pile: 20, proc: procNoDestroy}, 102: {pile: 5, proc: -0x80000000}})
	bag := uproto.RoleBag{NormalBackpack: []uproto.RoleItem{ri(100, 0, 15), ri(100, 1, 10), ri(101, 2, 3), ri(102, 3, 5)},
		TempBackpack: []uproto.RoleItem{ri(100, 0, 1)}, BuyBackpack: []uproto.RoleItem{ri(100, 1, 1)}}
	p := invPlayer(s, 8, bag)
	b := s.bagOf(p)
	slot := func(i int) (int32, int64) {
		if it := b.inv[0].item(i); it != nil {
			return it.tid, it.count
		}
		return -1, 0
	}

	// move_item is always refused (as gs)
	s.handleInvCmd(p, "move_item", c2s(15, uint8(0), uint16(0), uint16(9), uint16(1)))
	if len(pktsOf(*sent, s2cErrorMessage)) != 1 || b.dirty {
		t.Fatal("move_item")
	}

	// move_multi: split 5 of slot 0 to 9, merge 3 of 1 onto 0, then a bad one (non-split item)
	*sent = nil
	req := c2s(17, uint8(0), uint16(4), uint16(0), uint16(9), uint16(5), uint16(1), uint16(0), uint16(3),
		uint16(3), uint16(10), uint16(2), uint16(0), uint16(11), uint16(1))
	s.handleInvCmd(p, "move_multi_item", req)
	if tid, n := slot(9); tid != 100 || n != 5 {
		t.Fatalf("split -> %d x%d", tid, n)
	}
	if _, n := slot(0); n != 13 {
		t.Fatalf("slot 0 x%d", n)
	}
	if _, n := slot(1); n != 7 {
		t.Fatalf("slot 1 x%d", n)
	}
	r := pktsOf(*sent, s2cMoveMultiItem)
	if len(r) != 1 || binary.LittleEndian.Uint16(r[0][3:]) != 4 || binary.LittleEndian.Uint16(r[0][5:]) != 2 ||
		binary.LittleEndian.Uint16(r[0][7+6*2+4:]) != 0 || binary.LittleEndian.Uint16(r[0][7+6*3+4:]) != 0 {
		t.Fatalf("move_multi reply %x", r)
	}
	if b.inv[0].item(9).guid != b.inv[0].item(0).guid {
		t.Fatal("a split keeps the item copy (guid too), as gs")
	}
	// cooldown 11: a second request in 5 s is ignored
	*sent = nil
	s.handleInvCmd(p, "move_multi_item", c2s(17, uint8(0), uint16(1), uint16(0), uint16(8), uint16(1)))
	if len(*sent) != 0 || b.inv[0].item(8) != nil {
		t.Fatal("cooldown")
	}
	b.cd[11] = time.Time{}
	// merge over the pile limit fails
	s.handleInvCmd(p, "move_multi_item", c2s(17, uint8(0), uint16(1), uint16(9), uint16(0), uint16(5)))
	if _, n := slot(0); n != 18 {
		t.Fatalf("13+5 within pile 20: %d", n)
	}
	b.cd[11] = time.Time{}
	s.handleInvCmd(p, "move_multi_item", c2s(17, uint8(0), uint16(1), uint16(1), uint16(0), uint16(7)))
	if _, n := slot(0); n != 18 {
		t.Fatal("18+7 > 20 must fail")
	}

	// swap in the same bag
	*sent = nil
	s.handleInvCmd(p, "swap_item", c2s(16, uint8(0), uint8(0), uint16(2), uint16(20)))
	if tid, _ := slot(20); tid != 101 || len(pktsOf(*sent, s2cSwapItem)) != 1 || len(pktsOf(*sent, s2cUnlockSlot)) != 2 {
		t.Fatalf("swap %x", *sent)
	}
	// backpack <-> equipment: refused for now, slots unlocked
	*sent = nil
	s.handleInvCmd(p, "swap_item", c2s(16, uint8(0), uint8(3), uint16(20), uint16(0)))
	if tid, _ := slot(20); tid != 101 || len(pktsOf(*sent, s2cErrorMessage)) != 1 || len(pktsOf(*sent, s2cUnlockSlot)) != 2 {
		t.Fatal("equip swap")
	}

	// destroy: wrong tid / no-destroy item refused, then a good one
	*sent = nil
	s.handleInvCmd(p, "destroy_item", c2s(23, uint8(0), uint16(0), int32(999)))
	s.handleInvCmd(p, "destroy_item", c2s(23, uint8(0), uint16(20), int32(101)))
	if len(pktsOf(*sent, s2cDropItem)) != 0 {
		t.Fatal("destroy refused ones")
	}
	s.handleInvCmd(p, "destroy_item", c2s(23, uint8(0), uint16(1), int32(100)))
	d := pktsOf(*sent, s2cDropItem)
	if len(d) != 1 || b.inv[0].item(1) != nil || binary.LittleEndian.Uint16(d[0][5:]) != 7 || d[0][11] != dropTypeDestroyed {
		t.Fatalf("destroy %x", d)
	}
	if m := s.spec.Decode(gsproto.S2C, d[0]); m.Err != "" || m.Name != "player_drop_item" {
		t.Fatalf("decode %+v", m)
	}

	// now: 0 = 100 x18, 3 = 102, 20 = 101. sort: 0->1, 20->2, 3 stays
	*sent = nil
	s.handleInvCmd(p, "sort_backpack", c2s(18, uint8(0), uint16(2), uint16(0), uint16(1), uint16(20), uint16(2)))
	if tid, n := slot(1); tid != 100 || n != 18 {
		t.Fatalf("sorted slot 1 %d x%d", tid, n)
	}
	if tid, _ := slot(2); tid != 101 || b.inv[0].item(0) != nil || b.inv[0].item(20) != nil {
		t.Fatal("sorted slot 2")
	}
	if r := pktsOf(*sent, s2cSortBackpack); len(r) != 1 || binary.LittleEndian.Uint16(r[0][3:]) != 2 {
		t.Fatalf("sort reply %x", r)
	}
	b.cd[10] = time.Time{}
	*sent = nil
	s.handleInvCmd(p, "sort_backpack", c2s(18, uint8(0), uint16(1), uint16(1), uint16(3))) // 3 is taken by 102
	if r := pktsOf(*sent, s2cSortBackpack); len(r) != 1 || binary.LittleEndian.Uint16(r[0][3:]) != 0 {
		t.Fatalf("failed sort reply %x", r)
	}
	if tid, _ := slot(3); tid != 102 {
		t.Fatal("failed sort changed the bag")
	}

	// item info
	*sent = nil
	s.handleInvCmd(p, "get_item_info", c2s(20, uint8(0), uint16(3)))
	s.handleInvCmd(p, "get_item_info", c2s(20, uint8(0), uint16(30)))
	s.handleInvCmd(p, "get_item_info_list", append(c2s(21, uint8(0), uint8(3)), 1, 30, 3))
	info := pktsOf(*sent, s2cSelfItemInfo)
	if len(info) != 4 {
		t.Fatalf("item info: %d", len(info))
	}
	for _, pk := range info {
		if m := s.spec.Decode(gsproto.S2C, pk); m.Err != "" || len(m.Rest) != 0 {
			t.Fatalf("self_item_info %x: %+v", pk, m)
		}
	}
	if int32(binary.LittleEndian.Uint32(info[1][5:])) != -1 {
		t.Fatal("empty slot info has tid -1")
	}

	// PutRole: changed bag saved; temp and buy-back as loaded
	v := *p.info
	v.DataMask = 0
	s.invSave(p, &v)
	if v.DataMask != 0x01 || len(v.Bag.TempBackpack) != 1 || len(v.Bag.BuyBackpack) != 1 {
		t.Fatalf("save mask %x", v.DataMask)
	}
	got := map[int32]uproto.RoleItem{}
	for _, it := range v.Bag.NormalBackpack {
		got[it.Pos] = it
	}
	if len(got) != 3 || got[1].TotalCount != 18 || got[2].Id != 101 || got[3].Id != 102 ||
		got[1].MaxCount != 20 || got[1].ClientSize != 3 || got[1].Proctype != 0x10 {
		t.Fatalf("saved %+v", v.Bag.NormalBackpack)
	}
	s.invLeave(8)
	if s.bags.m[8] != nil {
		t.Fatal("leave")
	}
}

func TestInventoryEffectLevel(t *testing.T) {
	s, _ := invTestServer(t, nil)
	s.bags.dtEq, s.bags.dtGem = 51, 63
	s.bags.tmpls[500] = &itemTmpl{pile: 1, dt: 51}
	s.bags.tmpls[600] = &itemTmpl{pile: 99, dt: 63, gemLv: 4}
	for i := range s.bags.reqE {
		s.bags.reqE[i], s.bags.reqG[i] = uint32(10*(i+1)), uint32(5*(i+1))
	}
	// content: essence 1 (size 0x50, enhance level at byte 1), essence 3 (gems)
	equip := func(enh byte, gems ...uint32) []byte {
		b := []byte{2, 0, 0, 0, 1, 0x50, 0x50, 0}
		e := make([]byte, 0x50)
		e[1] = enh
		b = append(b, e...)
		g := make([]byte, 0x15)
		g[0] = byte(len(gems))
		for i, id := range gems {
			binary.LittleEndian.PutUint32(g[1+4*i:], id)
		}
		b = append(b, 3, 0x15, 0x18, 0)
		return append(b, append(g, 0, 0, 0)...)
	}
	if e := essence(equip(7, 600), 1); len(e) != 0x50 || e[1] != 7 {
		t.Fatal("essence 1")
	}
	if g := essence(equip(7, 600, 600), 3); len(g) != 0x15 || g[0] != 2 {
		t.Fatal("essence 3")
	}
	mk := func(items ...uproto.RoleItem) *playerBag {
		p := invPlayer(s, int64(100+len(items)), uproto.RoleBag{Equipment: items})
		p.info.Detail.MaxEffectLevel = 0
		s.invLeave(p.RoleID)
		return s.bagOf(p)
	}
	it := func(pos int32, data []byte) uproto.RoleItem {
		return uproto.RoleItem{Id: 500, Pos: pos, TotalCount: 1, MaxCount: 1, Data: data}
	}
	// enhance 12+13 = 25 -> needs 10, 20 (30 fails); gems 4*3 = 12 -> 5, 10 (15 fails): level 2
	if l := s.effectLevel(mk(it(0, equip(12, 600, 600)), it(1, equip(13, 600)))); l != 2 {
		t.Fatalf("effect level %d", l)
	}
	b := mk(it(0, equip(30)))
	if l := s.effectLevel(b); l != 0 {
		t.Fatalf("no gems: %d", l)
	}
	b.maxEff = 5
	if l := s.effectLevel(b); l != 5 {
		t.Fatalf("max effect level wins: %d", l)
	}
}

// TestInventoryData checks the templates and SPECIAL_ID_CONFIG against the real data.
func TestInventoryData(t *testing.T) {
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" {
		t.Skip("GOGS_GS_CONF not set")
	}
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot = conf, data
	s := New(cfg)
	if s.npcs == nil {
		t.Fatal("no data")
	}
	s.bagInit()
	if s.bags.reqE[0] == 0 && s.bags.reqG[19] == 0 {
		t.Fatal("effect thresholds not read")
	}
	t.Logf("effect enhance %v gem %v", s.bags.reqE, s.bags.reqG)
	el := s.elements()
	kinds := map[string]int{}
	for _, name := range []string{"EQUIPMENT_ESSENCE", "GEM_ESSENCE", "MOUNT_EQUIP_ESSENCE"} {
		dt := el.Schema.DataType(name)
		ids := el.IDs(dt)
		if len(ids) == 0 {
			t.Fatalf("no %s", name)
		}
		tm := s.tmpl(int32(ids[0]))
		if tm == nil || tm.dt != dt || tm.pile < 1 {
			t.Fatalf("%s %d: %+v", name, ids[0], tm)
		}
		kinds[name] = int(tm.pile)
		if name == "EQUIPMENT_ESSENCE" && tm.pile != 1 {
			t.Fatalf("equipment piles %d", tm.pile)
		}
		if name == "GEM_ESSENCE" && tm.gemLv <= 0 {
			t.Fatalf("gem level %+v", tm)
		}
	}
	t.Logf("piles %v", kinds)
}

// TestInventoryEndToEnd: a bot gets its bags, sorts, splits and destroys,
// logs out, and the DB bag has the new layout for the C++ lines.
func TestInventoryEndToEnd(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	seedRole(t, st, "bot1", 65537, "Alpha", 1, 100, 100)
	bag := uproto.RoleBag{Money: 1234, BindCash: 5, NormalCapacity: 60,
		NormalBackpack: []uproto.RoleItem{ri(100, 0, 9), ri(200, 5, 1), ri(300, 7, 4)},
		TempBackpack:   []uproto.RoleItem{ri(100, 0, 1)}}
	if err := st.WriteTx(func(tx *store.Tx) error { return tx.Put("bag", uproto.KeyI64(65537), enc(&bag)) }); err != nil {
		t.Fatal(err)
	}

	dbAddr := freeAddr(t)
	dbCfg := config.Default()
	dbCfg.Listen = dbAddr
	dbCfg.ClusterID = 2
	dbSrv := &gnetsrv.Server{Disp: handler.New(dbCfg, st), MaxFrame: dbCfg.MaxFrameBytes}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	defer dbSrv.Close()
	ctrlGate, ctrlLine := freeAddr(t), freeAddr(t)
	cc := ctrl.DefaultConfig()
	cc.ClusterID = 2
	cc.CtrlListen, cc.LineListen, cc.DBAddr = ctrlGate, ctrlLine, dbAddr
	cc.QueryAddr, cc.BillingAddr, cc.HestiaAddr, cc.CentralCtrlAddr, cc.CentralCtrlListen = "", "", "", "", ""
	cc.GateVersion = 17859
	cc.DataDataVersion, cc.DataStructVersion, cc.TaskDataVersion, cc.TaskStructVersion = 229089, 1, 231332, 101
	cs := ctrl.NewServer(cc, ctrl.NewPermissiveAuthChecker())
	if err := cs.Start(); err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	gs := gate.NewGateServer(gate.InstanceConfig{ID: 1, GateListen: "127.0.0.1:0", LineListen: "127.0.0.1:0",
		CtrlAddr: ctrlGate, MaxAccounts: 100, HalfLoginAccounts: 100, ClientVersion: 210})
	if err := gs.Start(); err != nil {
		t.Fatal(err)
	}
	defer gs.Close()
	cfg := DefaultConfig()
	cfg.CtrlAddr, cfg.DBAddr = ctrlLine, dbAddr
	cfg.Gates = []GateAddr{{ID: 1, Addr: gs.LineAddr().String()}}
	cfg.DataDataVersion, cfg.DataStructVersion, cfg.TaskDataVersion, cfg.TaskStructVersion = 229089, 1, 231332, 101
	cfg.SaveRoles = true
	line := New(cfg)
	line.bagInit()
	line.bags.tmpls[100] = &itemTmpl{pile: 50}
	line.bags.tmpls[200] = &itemTmpl{pile: 1}
	line.Start()
	defer line.Close()
	waitFor(t, "line registered", func() bool {
		s := line.Stats()
		return line.Ready() && s["ctrl.LineRegister"] > 0 && s["gate.LineRegister"] > 0
	})

	var b *gsbot.Bot
	for i := 0; i < 50; i++ {
		if b, err = gsbot.Dial(gsbot.Config{Addr: gs.ClientAddr().String(), UID: "bot1", Token: "t", Timeout: 5 * time.Second, Logf: t.Logf}); err != nil {
			t.Fatal(err)
		}
		if err = b.Login(); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, l := range b.Lines {
			found = found || l.ID == 6
		}
		if found {
			break
		}
		b.Close()
		time.Sleep(100 * time.Millisecond)
	}
	if err := b.EnterWorld(65537, 6); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	got := map[string][]*gsproto.Msg{}
	b.OnS2C = func(m *gsproto.Msg) {
		mu.Lock()
		got[m.Name] = append(got[m.Name], m)
		mu.Unlock()
	}
	n := func(name string) int {
		mu.Lock()
		defer mu.Unlock()
		return len(got[name])
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = b.Run(ctx) }()
	_ = b.SendRaw(c2s(8, uint8(1), uint8(1), uint8(1)))
	waitFor(t, "bags", func() bool { return n("self_inventory_detail_data") == 5 && n("get_own_money") == 1 })
	mu.Lock()
	first := got["self_inventory_detail_data"][0]
	mu.Unlock()
	if sz, _ := first.Fields.Int("inv_size"); sz != 60 {
		t.Fatalf("bag 0 %+v", first.Fields)
	}
	_ = b.SendRaw(c2s(18, uint8(0), uint16(1), uint16(7), uint16(1)))            // sort: 300 7 -> 1
	_ = b.SendRaw(c2s(17, uint8(0), uint16(1), uint16(0), uint16(2), uint16(4))) // split 4 of 100 to 2
	_ = b.SendRaw(c2s(23, uint8(0), uint16(5), int32(200)))                      // destroy 200
	waitFor(t, "replies", func() bool {
		return n("sort_backpack") == 1 && n("move_multi_item") == 1 && n("player_drop_item") == 1
	})
	b.Close()
	waitFor(t, "left", func() bool { return line.World().Get(65537) == nil })
	waitFor(t, "bag saved", func() bool {
		var rb uproto.RoleBag
		_ = st.ReadTx(func(tx *store.Tx) error {
			if raw, ok, _ := tx.Get("bag", uproto.KeyI64(65537)); ok {
				_ = rb.Decode(gnet.NewReader(raw))
			}
			return nil
		})
		at := map[int32]uproto.RoleItem{}
		for _, it := range rb.NormalBackpack {
			at[it.Pos] = it
		}
		return len(at) == 3 && at[0].TotalCount == 5 && at[2].TotalCount == 4 && at[1].Id == 300 &&
			rb.Money == 1234 && rb.BindCash == 5 && rb.NormalCapacity == 60 && len(rb.TempBackpack) == 1
	})
}

func TestInventoryExpireItems(t *testing.T) {
	s, sent := invTestServer(t, map[int32]*itemTmpl{
		100: {pile: 99},
		200: {pile: 99},
		300: {pile: 99},
	})
	now := int64(1700000000)
	bag := uproto.RoleBag{
		NormalCapacity: 48,
		NormalBackpack: []uproto.RoleItem{
			{Id: 100, Pos: 0, TotalCount: 1, MaxCount: 99, ExpireDate: 0},              // permanent
			{Id: 200, Pos: 1, TotalCount: 2, MaxCount: 99, ExpireDate: int32(now - 1)}, // expired
			{Id: 300, Pos: 2, TotalCount: 1, MaxCount: 99, ExpireDate: int32(now + 60)}, // active
		},
	}
	p := invPlayer(s, 77, bag)
	b := s.bagOf(p)
	b.dirty = false

	s.expireItems(p, now)
	if !b.dirty {
		t.Fatal("expected bag dirty after expiring item")
	}
	if b.inv[invNormal].item(0) == nil || b.inv[invNormal].item(1) != nil || b.inv[invNormal].item(2) == nil {
		t.Fatalf("unexpected slots after expiry: 0=%v 1=%v 2=%v",
			b.inv[invNormal].item(0), b.inv[invNormal].item(1), b.inv[invNormal].item(2))
	}
	drops := pktsOf(*sent, s2cDropItem)
	if len(drops) != 1 {
		t.Fatalf("expected 1 player_drop_item packet, got %d", len(drops))
	}
	dec := s.spec.Decode(gsproto.S2C, drops[0])
	if dec.Err != "" || dec.Name != "player_drop_item" {
		t.Fatalf("bad drop packet: %+v", dec)
	}
	if dt, _ := dec.Fields.Int("drop_type"); dt != dropTypeExpire {
		t.Fatalf("drop_type = %d, want %d", dt, dropTypeExpire)
	}
	if tid, _ := dec.Fields.Int("tid"); tid != 200 {
		t.Fatalf("tid = %d, want 200", tid)
	}
	if s.Stats()["inv.expired"] != 1 {
		t.Fatalf("inv.expired = %d, want 1", s.Stats()["inv.expired"])
	}
}
