package gogs

import (
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsbot"
	"samnet/internal/gsproto"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// homeSeen keeps the messages a bot got, by command.
type homeSeen struct {
	mu  sync.Mutex
	m   map[uint16][]*gsproto.Msg
	bad []string
}

func newHomeSeen() *homeSeen { return &homeSeen{m: map[uint16][]*gsproto.Msg{}} }

func (h *homeSeen) take(m *gsproto.Msg) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.m[m.ID] = append(h.m[m.ID], m)
	if m.ID >= s2cHouseList && m.ID <= s2cFurnitureChange && (m.Err != "" || len(m.Rest) > 0) {
		h.bad = append(h.bad, fmt.Sprintf("%s: %s %x", m.Name, m.Err, m.Rest))
	}
}

func (h *homeSeen) all(id uint16) []*gsproto.Msg {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.m[id])
}

// wait gives the values of the n-th message of a kind.
func (h *homeSeen) wait(t *testing.T, what string, id uint16, n int) homeVals {
	t.Helper()
	waitFor(t, what, func() bool { return len(h.all(id)) > n })
	return homeVals{t, h.all(id)[n].Fields}
}

type homeVals struct {
	t *testing.T
	o gsproto.Obj
}

func (v homeVals) num(name string) int64 {
	v.t.Helper()
	n, ok := v.o.Int(name)
	if !ok {
		v.t.Fatalf("no %s in %v", name, v.o)
	}
	return n
}

// list is the array infos.
func (v homeVals) list() (l []homeVals) {
	a, _ := v.o.Get("infos")
	for _, x := range a.([]any) {
		o, _ := x.(gsproto.Obj)
		l = append(l, homeVals{v.t, o})
	}
	return l
}

// TestHomeLive goes the whole way with ctrl, the DB and a gate: a home is
// bought and furnished, a guest comes, both use it, the owner decorates, gifts
// are gathered and collected, the home closes, comes back and gets another
// style.
func TestHomeLive(t *testing.T) {
	gh := os.Getenv("GOGS_GROWTHHOST")
	if gh == "" {
		t.Skip("GOGS_GROWTHHOST not set")
	}
	base := platformLine(t)
	st, detail := platformStore(t)
	const he, she = int64(65537), int64(65538)
	platformRole(t, st, detail, "bot1", he, "Alpha")
	platformRole(t, st, detail, "bot2", she, "Beta")
	for _, id := range []int64{he, she} {
		detail(id, func(d *uproto.RoleDetail) {
			d.WorldTid, d.Posx, d.Posy, d.Posz = 4, -39.3, 14.62, 206.3
		})
	}
	if err := st.WriteTx(func(tx *store.Tx) error {
		bag := uproto.RoleBag{Money: 1000, NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
		for i := range int32(6) {
			bag.NormalBackpack = append(bag.NormalBackpack, uproto.RoleItem{Id: homeCoin, Pos: i, TotalCount: 9999, MaxCount: 9999})
		}
		for i, tid := range []int32{2528, 2529, 2531, 2539} {
			bag.NormalBackpack = append(bag.NormalBackpack, uproto.RoleItem{Id: tid, Pos: 6 + int32(i), TotalCount: 500, MaxCount: 999})
		}
		return tx.Put("bag", uproto.KeyI64(he), enc(&bag))
	}); err != nil {
		t.Fatal(err)
	}
	line, enter := startTestLine(t, st, func(c *Config) { base(c); c.GrowthHost, c.SaveTasks = gh, true })
	h1, h2 := newHomeSeen(), newHomeSeen()
	testOnS2C = h1.take
	b1, s1 := enter("bot1", he)
	testOnS2C = h2.take
	b2, s2 := enter("bot2", she)
	testOnS2C = nil
	defer func() { b1.Close(); b2.Close() }()
	waitFor(t, "both here", func() bool { return s1.Snapshot().Self.Known && s2.Snapshot().Self.Known })
	grown := func(role int64) bool {
		r := line.growOf(line.world.Get(role))
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.in
	}
	waitFor(t, "growth", func() bool { return grown(he) && grown(she) })
	send := func(b *gsbot.Bot, name string, v map[string]any) {
		t.Helper()
		if err := b.Send(name, v); err != nil {
			t.Fatal(err)
		}
	}
	// arrive: the client has loaded the map ctrl sent it to.
	arrive := func(b *gsbot.Bot, role int64, what string, home bool) {
		t.Helper()
		waitFor(t, what, func() bool {
			p := line.world.Get(role)
			i, _ := line.homeOf(role)
			return p != nil && (i != nil) == home && (home || line.world.snap(p).WorldTid == 4)
		})
		if err := b.ConfirmEnterWorld(); err != nil {
			t.Fatal(err)
		}
	}
	coins := func() int64 { return line.itemCount(line.world.Get(he), homeCoin) }
	if !line.homeOpen(55) || line.homeOpen(56) {
		t.Fatal("the outdoor maps")
	}

	// a home
	had := coins()
	send(b1, "home_normal_house_buy", map[string]any{"house_type": 0, "world_id": 55})
	if p := h1.wait(t, "the home", s2cHomeBuy, 0); p.num("result") != 0 || p.num("tid") != 10170 {
		t.Fatalf("bought: %v", p.o)
	}
	waitFor(t, "the coins", func() bool { return coins() < had })
	t.Logf("a home for %d coins", had-coins())
	waitFor(t, "it is his", func() bool {
		l := h1.all(s2cHostHome)
		return len(l) > 0 && homeVals{t, l[len(l)-1].Fields}.num("state") == 2
	})
	send(b1, "home_get_all_house_info", nil)
	if p := h1.wait(t, "the houses with a sign", s2cHouseInfos, 0); p.num("info_size") != 96 || p.list()[95].num("tid") <= 0 {
		t.Fatalf("houses: %v", p.o)
	}

	// inside
	send(b1, "enter_home", map[string]any{"owner_id": he})
	arrive(b1, he, "he is inside", true)
	in := h1.wait(t, "the inside", s2cHomeInside, 0)
	inst, h := line.homeOf(he)
	if inst == nil || h.owner != he || inst.t.id != homeTempl || h.style != 10170 || string(h.name) == "" {
		t.Fatalf("home %+v", h)
	}
	if in.num("landmark_tid") != int64(h.sign) || in.num("home_tid") != 10170 || in.num("owner_id") != he {
		t.Fatalf("inside: %v", in.o)
	}
	if v := line.world.snap(line.world.Get(he)); v.WorldTid != inst.key {
		t.Fatalf("on map %d", v.WorldTid)
	}
	t.Logf("sign %d, %d pieces of furniture at first", h.sign, len(h.furn))

	// furniture: a seat with vitality
	seat, c := int32(0), line.homeConf()
	for tid, f := range c.furn {
		if f.vital != 0 && f.places >= 2 && f.needs == 0 && f.mask&1 != 0 && (seat == 0 || tid < seat) {
			seat = tid
		}
	}
	send(b1, "buy_furniture", map[string]any{"type": 1, "size": 1, "infos": []any{map[string]any{"dir": 0, "x": 3, "z": 4, "statu": 0, "tid": seat, "preview_id": 77}}})
	p := h1.wait(t, "the furniture", s2cBuyFurniture, 0)
	t.Logf("bought %v", p.o)
	if p.num("buyType") != 1 || p.num("size") != 1 {
		t.Fatalf("bought: %v", p.o)
	}
	idx := int32(p.list()[0].num("index"))
	send(b1, "put_furniture", map[string]any{"size": 1, "data": []any{map[string]any{"index": idx, "dir": 1, "x": 5, "z": 6, "statu": 1, "tid": seat}}})
	h1.wait(t, "the place of it", s2cPutFurniture, 0)
	if f := h.furn[idx]; f.Statu != 1 || f.X != 5 || f.Tid != seat {
		t.Fatalf("furniture %+v", f)
	}

	// a guest
	send(b2, "enter_home", map[string]any{"owner_id": he})
	arrive(b2, she, "the guest is inside", true)
	h2.wait(t, "the inside for the guest", s2cHomeInside, 0)
	if i2, _ := line.homeOf(she); i2 != inst {
		t.Fatal("another home")
	}
	vital := func() int32 { d := line.detailOf(line.world.Get(he)); return int32(le32(d.VitalData, 4)) }
	line.growCall(line.world.Get(he), "test", growStep{kind: 1, data: (&skillW{}).u8(2).i32(30).i32(1).b})
	vitality := vital()
	send(b1, "home_interaction", map[string]any{"furniture_index": idx, "interaction_index": 0, "roleid": he})
	if p := h2.wait(t, "he sits", s2cHomeSit, 0); p.num("furniture_index") != int64(idx) || p.num("interaction_index") != 0 || p.num("roleId") != he || p.num("isEnter") != 0 {
		t.Fatalf("sits: %v", p.o)
	}
	waitFor(t, "his vitality", func() bool { return vital() == vitality+c.levels[0][1] })
	refused := line.Stats()["home.seat_refused"]
	send(b2, "home_interaction", map[string]any{"furniture_index": idx, "interaction_index": 0, "roleid": he})
	waitFor(t, "the seat is taken", func() bool { return line.Stats()["home.seat_refused"] > refused })
	send(b2, "home_interaction", map[string]any{"furniture_index": idx, "interaction_index": 1, "roleid": he})
	h1.wait(t, "she sits", s2cHomeSit, 1)
	send(b1, "home_interaction_end", nil)
	if p := h2.wait(t, "he stands up", s2cHomeSitEnd, 0); p.num("roleId") != he || p.num("furniture_index") != int64(idx) {
		t.Fatalf("stands up: %v", p.o)
	}

	// decorating
	send(b1, "home_begin_decoration", nil)
	if p := h1.wait(t, "not alone", s2cHomeDecorate, 0); p.num("result") != 1 {
		t.Fatalf("decorating: %v", p.o)
	}
	send(b1, "home_kickout_vistor", nil)
	if p := h1.wait(t, "decorating", s2cHomeDecorate, 1); p.num("result") != 0 {
		t.Fatalf("decorating: %v", p.o)
	}
	if i2, _ := line.homeOf(she); i2 != nil {
		t.Fatal("the guest is still there")
	}
	h1.wait(t, "her seat is free", s2cHomeSitEnd, 1)
	arrive(b2, she, "she is back", false)
	send(b2, "enter_home", map[string]any{"owner_id": he})
	time.Sleep(700 * time.Millisecond)
	if i2, _ := line.homeOf(she); i2 != nil {
		t.Fatal("a guest while he decorates")
	}
	send(b1, "home_end_decoration", nil)
	time.Sleep(300 * time.Millisecond)

	// gifts
	line.homeMines(he, 2)
	send(b2, "enter_home", map[string]any{"owner_id": he})
	arrive(b2, she, "the guest is inside again", true)
	h2.wait(t, "the inside again", s2cHomeInside, 1)
	var mines []*matter
	rs := line.rewardSt()
	rs.mu.Lock()
	for _, m := range rs.matters {
		if m.world == inst.key && m.mine != nil && m.mine.gift == he {
			mines = append(mines, m)
		} else if m.world == inst.key && m.mine != nil {
			t.Logf("a mine of the map: %d at %.1f %.1f %.1f, %+v", m.mine.tid, m.x, m.y, m.z, m.mine.t)
		}
	}
	rs.mu.Unlock()
	if len(mines) != 2 {
		t.Fatalf("%d gifts", len(mines))
	}
	st2 := line.world.Get(she)
	line.world.mu.Lock()
	st2.X, st2.Y, st2.Z = mines[0].x, mines[0].y, mines[0].z
	line.world.mu.Unlock()
	send(b2, "gather", map[string]any{"mid": mines[0].id, "task_id": 0, "task_id2": 0})
	waitFor(t, "she gathers", func() bool { return line.gatherOf(she) != nil || len(h2.all(s2cHomeGathered)) > 0 })
	time.Sleep(3 * time.Second)
	gift := h2.wait(t, "a gift", s2cHomeGathered, 0)
	t.Logf("gift %v", gift.o)
	waitFor(t, "it is counted", func() bool { return line.homeGathered(line.world.Get(she)) == 1 })
	kind := gift.num("giftbag_type")
	for _, it := range c.visit.visitor[kind] {
		if it[0] > 0 {
			waitFor(t, "it is in her bag", func() bool { return line.itemCount(line.world.Get(she), it[0]) >= int64(it[1]) })
		}
	}
	bagHas := func() (l []int64) {
		for _, it := range c.visit.owner[kind] {
			if it[0] > 0 {
				l = append(l, line.itemCount(line.world.Get(he), it[0]))
			}
		}
		return l
	}
	before := bagHas()
	time.Sleep(500 * time.Millisecond)
	send(b1, "home_owner_get_all_gift", nil)
	h1.wait(t, "the gifts of the owner", s2cHomeGifts, 0)
	waitFor(t, "they are in his bag", func() bool { now := bagHas(); return len(now) > 0 && now[0] > before[0] })
	t.Logf("kind %d: %v, now %v", kind, before, bagHas())

	// a floor for this style
	send(b1, "buy_furniture", map[string]any{"type": 1, "size": 1, "infos": []any{map[string]any{"dir": 0, "x": 3, "z": 4, "statu": 0, "tid": 10262, "preview_id": 78}}})
	p = h1.wait(t, "the floor", s2cBuyFurniture, 1)
	was := p.list()[0].num("index")

	// upkeep, the free houses, a bid that is too low
	send(b1, "home_maintain_money_change", map[string]any{"money": 150})
	if p := h1.wait(t, "the upkeep", s2cHomeMoney, 0); p.num("result") != 1 {
		t.Fatalf("upkeep: %v", p.o)
	}
	send(b1, "home_inventory_query", nil)
	if p := h1.wait(t, "the free houses", s2cHomeFree, 0); p.num("num") == 0 {
		t.Fatalf("free: %v", p.o)
	}
	send(b1, "home_auction", map[string]any{"world_id": 55, "house_id": 0, "price": 1})
	if p := h1.wait(t, "a low bid", s2cHomeAuction, 0); p.num("retcode") != 0x110 {
		t.Fatalf("a low bid: %v", p.o)
	}

	// she goes home, he jumps out
	send(b2, "leave_instance", nil)
	arrive(b2, she, "she is out", false)
	if !line.homeJump(line.world.Get(he), place{4, -30, 14.62, 200, 0}) {
		t.Fatal("no jump")
	}
	arrive(b1, he, "he is out", false)
	if v := line.world.snap(line.world.Get(he)); v.X < -31 || v.X > -29 {
		t.Fatalf("he is at %.1f %.1f", v.X, v.Z)
	}

	// the home closes and comes back
	is := line.instSt()
	statusOf := func() int { is.mu.Lock(); defer is.mu.Unlock(); return h.status }
	waitFor(t, "nobody is inside", func() bool { return statusOf() == homeWaiting })
	is.mu.Lock()
	h.timeout = 1
	is.mu.Unlock()
	waitFor(t, "it is closed", func() bool { return line.homeByOwner(he) == nil })
	send(b1, "enter_home", map[string]any{"owner_id": he})
	arrive(b1, he, "he is inside again", true)
	h1.wait(t, "the new inside", s2cHomeInside, 1)
	i2, n := line.homeOf(he)
	if i2 == nil || i2 == inst || len(n.furn) != len(h.furn) || n.furn[idx].X != 5 {
		t.Fatalf("the home afterwards: %+v", n)
	}

	// another style: the next time he comes
	send(b1, "home_indoor_update", map[string]any{"home_type": 1})
	if p := h1.wait(t, "another style", s2cHomeIndoor, 0); p.num("result") != 0 {
		t.Fatalf("style: %v", p.o)
	}
	send(b1, "leave_instance", nil)
	arrive(b1, he, "he is out again", false)
	waitFor(t, "the old style is gone", func() bool { return line.homeByOwner(he) == nil })
	send(b1, "enter_home", map[string]any{"owner_id": he})
	arrive(b1, he, "he sees the new style", true)
	h1.wait(t, "the new style", s2cHomeInside, 2)
	if i3, n := line.homeOf(he); i3 == nil || i3.t.id != 9747 || n.style != 10171 {
		t.Fatalf("the new style: %+v", n)
	}

	// a house with a sign needs the better style
	had = coins()
	send(b1, "home_auction", map[string]any{"world_id": 55, "house_id": 8, "price": 3000})
	if p := h1.wait(t, "a good bid", s2cHomeAuction, 1); p.num("retcode") != 0 || p.num("owner_id") != he || p.num("price") != 3000 {
		t.Fatalf("a bid: %v", p.o)
	}
	waitFor(t, "the coins for the bid", func() bool { return coins() == had-3000 })
	send(b1, "home_cancel_bid", map[string]any{"world_id": 55, "house_id": 8})
	if p := h1.wait(t, "the bid is off", s2cHomeCancelBid, 0); p.num("result") != 0 || p.num("house_id") != 8 {
		t.Fatalf("a bid: %v", p.o)
	}
	send(b1, "home_get_house_info", map[string]any{"world_id": 55, "house_id": 20})
	if p := h1.wait(t, "his house", s2cHouseInfo, 0); p.num("role_id") != he || p.num("house_state") != 2 {
		t.Fatalf("his house: %v", p.o)
	}

	// a maid
	send(b1, "home_get_maid", map[string]any{"tid": 10070})
	if p := h1.wait(t, "a maid", s2cHomeMaid, 0); p.num("tid") != 10070 {
		t.Fatalf("a maid: %v", p.o)
	}
	send(b1, "home_active_maid", map[string]any{"tid": 10070})
	if p := h1.wait(t, "she works", s2cHomeActiveMaid, 0); p.num("tid") != 10070 {
		t.Fatalf("a maid: %v", p.o)
	}
	_, h = line.homeOf(he)
	waitFor(t, "he has a maid", func() bool {
		p := line.world.Get(he)
		line.world.mu.Lock()
		defer line.world.mu.Unlock()
		return p.info.IsHaveMaid == 1
	})
	is.mu.Lock()
	m := h.maids
	is.mu.Unlock()
	if len(m) != 1 || m[0].statu != 1 {
		t.Fatalf("maids: %v", m)
	}

	// the floor becomes one of the new style
	send(b1, "furniture_upgrade", map[string]any{"dir": 0, "x": 3, "z": 4, "statu": 1, "gain_id": 10494, "config_id": 10546, "preview_id": 79, "preindex": was})
	if p := h1.wait(t, "the better floor", s2cFurnitureChange, 0); p.num("tid") != 10494 || p.num("deleteId") != was {
		t.Fatalf("better: %v", p.o)
	}

	// a weekly quest done by the maid, once a week for a home of this comfort
	no := line.Stats()["growth.wipeout_no_quest"]
	send(b1, "wipeout_week_task", map[string]any{"task_id": 5})
	waitFor(t, "he has no such quest", func() bool { return line.Stats()["growth.wipeout_no_quest"] > no })
	had = coins()
	send(b1, "wipeout_week_task", map[string]any{"task_id": 1388})
	waitFor(t, "the maid is paid", func() bool { return coins() == had-15 })
	b1.Close()
	waitFor(t, "he is gone", func() bool { return line.world.Get(he) == nil })
	b1, s1 = enter("bot1", he)
	waitFor(t, "he is back", func() bool { return s1.Snapshot().Self.Known })
	if v := line.world.snap(line.world.Get(he)); v.WorldTid != 4 {
		t.Fatalf("back on map %d", v.WorldTid)
	}
	t.Logf("stats: %v", line.Stats())
	if bad := append(h1.bad, h2.bad...); len(bad) > 0 {
		t.Fatalf("%q", bad)
	}
}
