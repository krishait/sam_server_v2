package gogs

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"samnet/internal/uproto"
)

func TestLongCoolDown(t *testing.T) {
	r := &exchRole{cds: map[int64]longCD{}}
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	key := int64(1)<<32 + 8456
	for i := 0; i < 2; i++ {
		if !r.testCoolDown(key, 2, now) {
			t.Fatalf("exchange %d refused", i)
		}
		r.setCoolDown(key, 0, int32(now.Unix()))
	}
	if r.testCoolDown(key, 2, now) {
		t.Fatal("3rd exchange of a 2 a day limit allowed")
	}
	// the day starts at 05:00
	if r.testCoolDown(key, 2, time.Date(2026, 12, 18, 4, 59, 0, 0, time.Local)) {
		t.Fatal("limit reset before 05:00")
	}
	if !r.testCoolDown(key, 2, time.Date(2026, 12, 18, 5, 0, 0, 0, time.Local)) {
		t.Fatal("limit not reset at 05:00 next day")
	}
	// for ever and the save format
	r.setCoolDown(7, 3, 100)
	m := parseLongCD(saveLongCD(r.cds))
	if len(m) != 1 || m[7] != (longCD{3, 1, 100}) {
		t.Fatalf("save/load: %v", m)
	}
	if !weekBegin(time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)).Equal(time.Date(2026, 12, 14, 5, 0, 0, 0, time.Local)) {
		t.Fatal("week of Sunday 20.12 does not start Monday 14.12 05:00")
	}
}

// TestExchangeSkillhost: store 8473, exchange 8456 (item 2163 x1 for 10 of
// 2167 and 5000 money, 2 a day).
func TestExchangeSkillhost(t *testing.T) {
	bin, gs := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN")
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || conf == "" || data == "" {
		t.Skip("GOGS_SKILLHOST / GOGS_GS_BIN / GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	addr := freeAddr(t)
	args := []string{"-listen", addr, "-gs", gs}
	if os.Getenv("GOGS_SKILLHOST_V") != "" {
		args = append(args, "-v")
	}
	cmd := exec.Command(bin, args...)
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
	time.Sleep(3 * time.Second)
	s.combat.start()
	defer s.combat.close()
	defer s.stopTaskBeat()
	waitFor(t, "skillhost link", s.combat.link.up)

	p := &Player{RoleID: 1009, Prof: 1, Level: 40, WorldTid: 10, X: 600, Z: 600, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 40, WorldTid: 10, CampIndex: 255}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	p.info.CreateTime = int32(time.Now().Unix())
	s.world.add(p)
	s.world.markReady(p)
	b := s.bagOf(p)
	b.mu.Lock()
	tm := s.tmpl(2167)
	if tm == nil {
		b.mu.Unlock()
		t.Fatal("no template 2167")
	}
	b.inv[invNormal].push(&invItem{tid: 2167, count: 25, pile: tm.pile, proc: tm.proc})
	b.money = 20000
	b.mu.Unlock()
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > 0 })
	time.Sleep(time.Second)

	count := func(tid int32) int64 {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.itemCount(tid)
	}
	if code := s.exchangeItem(p, 8473, 8005); code != exchBadItem {
		t.Fatalf("exchange not in the store: code %d, want 1", code)
	}
	for i := 1; i <= 2; i++ {
		if code := s.exchangeItem(p, 8473, 8456); code != 0 {
			t.Fatalf("exchange %d: code %d", i, code)
		}
		waitFor(t, "item 2163", func() bool { return count(2163) == int64(i) })
	}
	if n := count(2167); n != 5 {
		t.Fatalf("2167 left %d, want 5", n)
	}
	b.mu.Lock()
	money := b.money
	b.mu.Unlock()
	if money != 10000 {
		t.Fatalf("money %d, want 10000", money)
	}
	if code := s.exchangeItem(p, 8473, 8456); code != exchCooling {
		t.Fatalf("3rd exchange: code %d, want 9", code)
	}
	v := *p.info
	s.exchSave(p, &v)
	m := parseLongCD(v.Detail.LongCooldownData)
	if e := m[int64(1)<<32+8456]; e.count != 2 || e.typ != 0 {
		t.Fatalf("saved long cooldown %v", m)
	}
	// not enough items: limit reset by hand, 5 of 2167 left
	r := s.exchRole(p)
	s.exch.mu.Lock()
	delete(r.cds, int64(1)<<32+8456)
	s.exch.mu.Unlock()
	if code := s.exchangeItem(p, 8473, 8456); code != exchNoItems {
		t.Fatalf("exchange without items: code %d, want 0x15", code)
	}

	// crystals: 21900 of store 21887 costs 20 cash, 24658 of 24663 (level 80)
	// 200 of bind cash and cash together
	if code := s.exchangeItem(p, 21887, 21900); code != exchCash {
		t.Fatalf("exchange without cash: code %#x, want 0x14c", code)
	}
	b.mu.Lock()
	b.cash, b.bindCash = 210, 30
	b.mu.Unlock()
	if code := s.exchangeItem(p, 21887, 21900); code != 0 {
		t.Fatalf("exchange for cash: code %#x", code)
	}
	waitFor(t, "item 2183", func() bool { return count(2183) > 0 })
	c, err := s.elements().GetByName("ITEM_EXCHANGE_CONFIG", 24658)
	if err != nil {
		t.Fatal(err)
	}
	s.world.mu.Lock()
	p.Level = 80
	s.world.mu.Unlock()
	item, need := int32(recInt(c, "cost_item[0].id")), recInt(c, "cost_item[0].count")
	b.mu.Lock()
	tm = s.tmpl(item)
	b.inv[s.bagLocOf(item)].push(&invItem{tid: item, count: need, pile: tm.pile, proc: tm.proc})
	b.mu.Unlock()
	if code := s.exchangeItem(p, 24663, 24658); code != 0 {
		t.Fatalf("exchange for bind cash: code %#x", code)
	}
	waitFor(t, "item 4532", func() bool { return count(4532) > 0 })
	v = s.roleValue(p, true)
	if v.CashUsed != 190 || v.Bag.BindCash != 0 || b.cash != 20 { // 20, then 30 bound and 170
		t.Fatalf("cash used %d, bind cash %d, left %d", v.CashUsed, v.Bag.BindCash, b.cash)
	}
	if code := s.exchangeItem(p, 24663, 24658); code == 0 {
		t.Fatal("exchange without crystals")
	}
}
