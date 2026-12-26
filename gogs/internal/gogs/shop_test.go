package gogs

import (
	"encoding/binary"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

func TestShopFormats(t *testing.T) {
	// 49..96 cost 1..48, from 97 twice the number
	for _, c := range [][3]int{{48, 49, 1}, {48, 54, 21}, {48, 96, 1176}, {96, 97, 98}, {97, 98, 100}, {60, 60, 0}, {60, 50, 0}} {
		if n := packPrice(c[0], c[1]); n != int32(c[2]) {
			t.Errorf("slots %d..%d cost %d, want %d", c[0], c[1], n, c[2])
		}
	}
	in := []randomStore{{id: 8155, items: []int32{5, 6, 7}}, {id: 12814, extra: 3}}
	st, at, lim := loadRandomStores(saveRandomStores(in, 1766383200, map[int32]int32{1672: 4}, func(int32) int32 { return 10 }))
	if len(st) != 2 || st[0].id != 8155 || len(st[0].items) != 3 || st[0].items[2] != 7 || st[1].extra != 3 || at != 1766383200 || len(lim) != 1 || lim[1672] != 4 {
		t.Fatalf("stores %v at %d limits %v", st, at, lim)
	}
	if st, _, _ := loadRandomStores([]byte{2, 9, 0, 0, 0, 1}); st != nil {
		t.Fatalf("cut data gives %v", st)
	}
	d := &shopData{storeEvery: 28800}
	day := time.Date(2026, 12, 22, 0, 0, 0, 0, time.Local)
	for h, want := range map[int]int{4: -3, 5: 5, 12: 5, 13: 13, 22: 21} { // 4:00 is in 21:00 of the day before
		if got := d.storePeriod(day.Add(time.Duration(h)*time.Hour + time.Minute)); got != day.Add(time.Duration(want)*time.Hour).Unix() {
			t.Errorf("%d:01 is in the period of %s", h, time.Unix(got, 0))
		}
	}
	// the daily entries, little-endian as gs has them
	l := parseInstLimit([]byte{1, 0, 0, 0, 1, 0, 0, 0, 60, 0, 0, 0, 2, 0, 0, 0, 1, 0, 0, 0, 3, 0, 0, 0, 1, 0, 0, 0})
	l.addReset(3)
	l.addReset(1)
	if m := parseInstLimit(l.bytes()); m.get(60) != 2 || m.resetTimes(3) != 2 || m.resetTimes(1) != 1 || m.resetTimes(2) != 0 {
		t.Fatalf("instance limits %+v", m)
	}
	b, c, err := parseItemPrices([]byte(`<?xml version="1.0" encoding="utf-8"?><ItemPriceConfig><BindCashPriceList><item tid="5" needCash="7" maxCount="9"/><!-- x --></BindCashPriceList><CashPriceList><item tid="6" needCash="40"/></CashPriceList></ItemPriceConfig>`))
	if err != nil || b[5] != 7 || c[6] != 40 || len(b)+len(c) != 2 {
		t.Fatalf("prices %v %v %v", b, c, err)
	}
}

// TestShopSkillhost buys everything of shop.go with the real game data.
func TestShopSkillhost(t *testing.T) {
	bin, gs := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN")
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || conf == "" || data == "" {
		t.Skip("GOGS_SKILLHOST / GOGS_GS_BIN / GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	addr := freeAddr(t)
	cmd := exec.Command(bin, "-listen", addr, "-gs", gs)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost = conf, data, os.Getenv("GOGS_GS_EXT"), addr
	s := New(cfg)
	if s.combat == nil {
		t.Fatal("combat off")
	}
	var mu sync.Mutex
	var sent [][]byte
	s.bags.out = func(_ *Player, b []byte) {
		mu.Lock()
		sent = append(sent, append([]byte(nil), b...))
		mu.Unlock()
	}
	last := func(id uint16) []byte {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		l := pktsOf(sent, id)
		if len(l) == 0 {
			t.Fatalf("no S2C %d", id)
		}
		return l[len(l)-1]
	}
	time.Sleep(3 * time.Second)
	s.combat.start()
	defer s.combat.close()
	defer s.stopTaskBeat()
	waitFor(t, "skillhost link", s.combat.link.up)

	p := &Player{RoleID: 1010, Prof: 1, Level: 80, WorldTid: 10, X: 600, Z: 600, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 80, WorldTid: 10, CampIndex: 255, LastTimeDailyUpdate: int32(time.Now().Unix()),
		VipData: []byte{1, 0, 0, 0, 6, 0, 0, 0}, MidasData: []byte{1, 0, 0, 0, 1, 0, 0, 0}}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48, BindCash: 100}
	p.info.CashAdd, p.info.CashTotal = 0, 5000
	p.info.CreateTime = int32(time.Now().Unix())
	s.world.add(p)
	s.world.markReady(p)
	b := s.bagOf(p)
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > 0 })
	count := func(tid int32) int64 {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.itemCount(tid)
	}
	left := func(bind, cash int32) {
		t.Helper()
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.bindCash != bind || b.cash != cash {
			t.Fatalf("left %d bind cash and %d cash, want %d and %d", b.bindCash, b.cash, bind, cash)
		}
	}
	do := func(name string, data ...int32) {
		t.Helper()
		d := []byte{0, 0}
		if name == "set_inventory_size" {
			d = append(d, byte(data[0]))
			data = data[1:]
		}
		for _, v := range data {
			d = binary.LittleEndian.AppendUint32(d, uint32(v))
		}
		if !s.handleShopCmd(p, name, d) {
			t.Fatalf("%s not handled", name)
		}
	}
	refused := func(code uint32, name string, data ...int32) {
		t.Helper()
		mu.Lock()
		sent = nil
		mu.Unlock()
		do(name, data...)
		if got := le32(last(s2cErrorMessage), 2); got != code {
			t.Fatalf("%s %v: error %#x, want %#x", name, data, got, code)
		}
	}

	// fast shopping: item 5 for 5 of bind cash, 4271 for 40 of cash only
	d := s.shopInfo()
	if len(d.bound) != 244 || len(d.cash) != 5 || len(d.stores) != 2 {
		t.Fatalf("prices %d + %d, random stores %d", len(d.bound), len(d.cash), len(d.stores))
	}
	do("fast_shopping", 5, 3)
	waitFor(t, "item 5", func() bool { return count(5) == 3 })
	left(85, 5000)
	if m := last(s2cFastShoppingRe); le32(m, 2) != 5 || le32(m, 6) != 3 {
		t.Fatalf("fast_shopping_re % x", m)
	}
	do("fast_shopping", 4271, 2)
	waitFor(t, "item 4271", func() bool { return count(4271) == 2 })
	left(85, 4920)
	do("fast_shopping", 2167, 1) // not for sale
	left(85, 4920)
	refused(errShopCash, "fast_shopping", 1653, 200)

	// the backpack: 49..54 cost 21: 5 scrolls and 16 crystals
	b.mu.Lock()
	tm := s.tmpl(1898)
	b.inv[invNormal].push(&invItem{tid: 1898, count: 5, pile: tm.pile, proc: tm.proc})
	b.mu.Unlock()
	do("set_inventory_size", 0, 54)
	left(69, 4920)
	if m := last(s2cInventorySize); m[2] != 0 || le32(m, 3) != 54 || count(1898) != 0 {
		t.Fatalf("size % x, scrolls %d", m, count(1898))
	}
	refused(errPackCash, "set_inventory_size", 1, 320)

	// VIP 0: midas 2 times a day, one is used; 10 crystals
	do("player_midas")
	left(59, 4920)
	b.mu.Lock()
	money := b.money
	b.mu.Unlock()
	if m := last(s2cMidasMoney); money < 2265+80 || le32(m, 2) != 0 || le32(m, 6) != 10 || int64(le32(m, 10)) != money || m[18] != 2 {
		t.Fatalf("midas % x, money %d", m, money)
	}
	refused(errMidasTimes, "player_midas")
	// 100 crystals bought: VIP 2, 8 times
	s.onCashNotify(&uproto.CashNotify{Roleid: 1010, CashTotal: 5100, CashAdd: 100})
	left(59, 5020)
	if m := last(s2cVipInfo); m[2] != 2 || le32(m, 3) != 100 || le32(m, 7) != 6 {
		t.Fatalf("vip_info % x", m)
	}
	do("player_midas")
	left(49, 5020)

	// instance entries: a normal one (20 crystals), VIP 2: 3 times a day
	var tid, shared int32
	e := s.elements()
	_ = e.Each(e.Schema.DataType("DYNAMIC_INSTANCE_CONFIG"), func(r *gamedata.Record) bool {
		if recInt(r, "difficulty") == 1 && recInt(r, "shared_copy_tid") > 0 {
			tid, shared = int32(r.ID), int32(recInt(r, "shared_copy_tid"))
		}
		return tid == 0
	})
	l := s.instLimitOf(p)
	l.inc(tid)
	l.inc(shared)
	do("reset_instance_times", tid)
	left(29, 5020)
	if m := last(s2cInstTimesData); m[2] != 2 || m[4] != 1 || m[len(m)-3] != 1 || m[len(m)-2] != 1 || l.get(tid) != 0 || l.get(shared) != 0 {
		t.Fatalf("instance times % x", m)
	}
	do("reset_instance_times", tid)
	do("reset_instance_times", tid)
	left(0, 4989) // 20, 40
	refused(errInstResetTimes, "reset_instance_times", tid)
	refused(errInvCommand, "reset_instance_times", 1)

	// random stores: 15 and 5 different exchanges, one bought, then new ones for 150
	s.shopAllData(p)
	m := last(s2cRandomStoreData)
	if m[2] != 0 || le32(m, 3) != 2 || le32(m, 11) != 15 {
		t.Fatalf("random stores % x", m)
	}
	store := int32(le32(m, 7))
	r := s.exchRole(p)
	first := append([]int32(nil), r.stores[0].items...)
	seen := map[int32]bool{}
	for _, id := range first {
		seen[id] = true
	}
	if len(seen) != 15 {
		t.Fatalf("exchanges twice: %v", first)
	}
	if code := s.exchangeItem(p, store, 8456); code != exchBadItem {
		t.Fatalf("exchange not in the random store: %#x", code)
	}
	if code := s.exchangeItem(p, store, first[0]); code == exchBadItem {
		t.Fatalf("exchange %d of the random store refused", first[0])
	}
	r.setCoolDown(int64(1)<<32+int64(first[1]), 3, 1)
	b.mu.Lock()
	b.cash, b.bindCash = 170, 0
	b.mu.Unlock()
	do("refresh_random_store", store)
	left(0, 20)
	if m := last(s2cRandomStoreData); m[2] != 1 || le32(m, 3) != 1 || int32(le32(m, 7)) != store || r.cds[int64(1)<<32+int64(first[1])].count != 0 {
		t.Fatalf("one store % x", m)
	}
	do("refresh_random_store", store) // no crystals: nothing
	left(0, 20)

	// the save, and the next login of the same day
	v := s.roleValue(p, true)
	if v.Bag.NormalCapacity != 54 || v.CashAdd != 100 || le32(v.Detail.MidasData, 4) != 3 {
		t.Fatalf("saved %d slots, charged %d, midas % x", v.Bag.NormalCapacity, v.CashAdd, v.Detail.MidasData)
	}
	q := &Player{RoleID: 1011, Prof: 1, Level: 80, info: &v, visible: map[int64]bool{}}
	r2 := s.exchRole(q)
	if r2.midas != 3 || len(r2.stores) != 2 || r2.stores[0].items[3] != r.stores[0].items[3] || s.checkStores(q, r2, time.Now()) {
		t.Fatalf("loaded %+v", r2)
	}
	// 05:00 while the player is here
	s.stopTaskBeat()
	s.shopBeat(time.Now().Add(24 * time.Hour))
	if m := last(s2cMidasInfo); m[2] != 0 || r.midas != 0 || l.resetTimes(1) != 0 {
		t.Fatalf("the new day: midas % x, %d", m, r.midas)
	}
}

func TestShowVipTitle(t *testing.T) {
	base := os.Getenv("GAMEDATA_BASE")
	if base == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(base)
	if err != nil {
		t.Fatal(err)
	}
	s := New(DefaultConfig())
	s.npcs = &npcSystem{elems: el, worlds: map[int32]*npcWorld{}}
	s.bagInit()
	var pkts []struct {
		role int64
		data []byte
	}
	s.bags.out = func(p *Player, b []byte) {
		pkts = append(pkts, struct {
			role int64
			data []byte
		}{p.RoleID, append([]byte(nil), b...)})
	}
	p := &Player{RoleID: 501, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	w := &Player{RoleID: 502, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{501: true}}
	s.world.add(p)
	s.world.add(w)
	s.world.markReady(p)
	s.world.markReady(w)
	s.bagOf(p).cashAdd = 100000 // VIP level > 0
	lv, _ := s.vipOf(p)
	if lv <= 0 {
		t.Fatalf("expected VIP level > 0 for cashAdd=100000, got %d", lv)
	}

	if !s.handleShopCmd(p, "show_vip_title", []byte{28, 1, 1}) {
		t.Fatal("show_vip_title not handled")
	}
	if len(pkts) != 2 {
		t.Fatalf("expected 2 player_show_vip packets (self + watcher), got %d", len(pkts))
	}
	for _, pkt := range pkts {
		if binary.LittleEndian.Uint16(pkt.data[0:]) != s2cPlayerShowVip ||
			int64(binary.LittleEndian.Uint64(pkt.data[2:])) != p.RoleID ||
			pkt.data[10] != uint8(lv) {
			t.Fatalf("unexpected show_vip packet for role %d: %x", pkt.role, pkt.data)
		}
	}
	st := s.addAppearState(p, map[string]any{})
	if state, _ := st["state"].(uint64); state&stateVipTitle == 0 {
		t.Fatalf("expected stateVipTitle set, got %#x", state)
	}
	if gotLv, _ := st["vipLv"].(uint8); gotLv != uint8(lv) {
		t.Fatalf("vipLv = %d, want %d", gotLv, lv)
	}

	pkts = nil
	s.handleShopCmd(p, "show_vip_title", []byte{28, 1, 0})
	if len(pkts) != 2 || pkts[0].data[10] != 0 || pkts[1].data[10] != 0 {
		t.Fatalf("expected hide vip packets with lv=0, got %+v", pkts)
	}
	st = s.addAppearState(p, map[string]any{})
	if state, _ := st["state"].(uint64); state&stateVipTitle != 0 {
		t.Fatalf("expected stateVipTitle cleared, got %#x", state)
	}
}
