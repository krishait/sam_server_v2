package gogs

// shop.go: what a player buys for crystals outside of the exchange stores
// (2026-12-22).
//
// The crystal mall itself (C2S mall_shopping2 (299), PlayerDoShopping) is
// empty in this gs: nothing ever calls ShopMan::Load, so every purchase ends
// with error 0x17c, and the client has no such command. Sold are:
//   - fast_shopping (71) {i32 tid, u32 amount}, PlayerFastShopping: prices of
//     ItemPriceConfig.xml (gs.conf mall_xml_cfg). BindCashPriceList (244
//     items) is paid with bind cash, then cash, and answered with
//     fast_shopping_re (154); CashPriceList (5 items) with cash only, no
//     answer. Not enough: error 0x49. The item is bound. gs gives one pile at
//     most whatever was paid and mails what does not fit; here the amount is
//     cut to a pile before the payment and a full backpack refuses (0x12).
//   - refresh_random_store (88) {i32 store}: the random stores of the exchange
//     (8155, 12814) hold random_item_count exchanges drawn by weight among
//     those for the player's level and profession. They change every
//     random_store_refresh_interval (8 h from 05:00) or for
//     manual_reset_price; a change also clears the limits of the old ones.
//     RoleDetail.RandomStoreData: u8 2, i32 n, n x {i32 store, i32 k, k x i32
//     id, i32}, i64 time, i32 m, m x {i32 item, i32 used today, i32 limit}.
//   - set_inventory_size (29) {u8 where, u32 size}, CmdSetBackpackSize: a slot
//     number i costs i-48 of item expand_pack_cost_item (1898), twice that
//     from slot 97; each missing item is one crystal (0x6b not enough).
//   - get_midas_info (61) / player_midas (62), PlayerMidas: money for
//     crystals, MIDAS_CONFIG; times a day by the VIP level (error 9; 0x1e not
//     enough). RoleDetail.MidasData: i32 1, i32 times today.
//   - reset_instance_times (54) {i32 instance}, PlayerResetInstanceTimes: the
//     entries of today back to 0 for the price of DUNGEON_TIMES_PRICE_CONFIG
//     by difficulty; times a day by the VIP level (0x4b; 0x1d not enough).
// The VIP level is AccountVipInfo: VIP_CONFIG need_charge against the account's
// charged crystals plus reputation 63; vip_info (223) {u8 level, i32 charged,
// i32 gifts received}.
//
// Not here: VIP titles and gifts.

import (
	"encoding/binary"
	"encoding/xml"
	"io"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

const (
	tevMidas = 20 // tasks.h TEV_MIDAS: OnTaskMidas
	tevVipUp = 21 // tasks.h TEV_VIP_UP: OnTaskVipLevelUp

	s2cInventorySize   = 90
	s2cFastShoppingRe  = 154
	s2cRandomStoreData = 188
	s2cVipInfo         = 223
	s2cMidasInfo       = 230
	s2cMidasMoney      = 231
	s2cPlayerShowVip   = 1250 // 0x4e2: {i64 roleID, u8 showLv}

	errShopBagFull    = 0x12
	errShopCash       = 0x49
	errPackCash       = 0x6b
	errMidasTimes     = 9
	errMidasCash      = 0x1e
	errInstResetTimes = 0x4b
	errInstResetCash  = 0x1d

	cashInstTimes    = 7
	cashMidas        = 13
	cashFastShopping = 17
	cashPackSize     = 29
	cashRefreshStore = 44

	dropTypePackSize = 0x15
	vipMax           = 20
	repuVip          = 63
	dtEquipment      = 51
)

// shopData is what the purchases need from the game data.
type shopData struct {
	bound, cash map[int32]int32 // ItemPriceConfig.xml: tid -> price
	packItem    int32
	resetPrice  [5][]int32 // by difficulty 1..4, by times bought today
	midas       *gamedata.Record
	vip         *gamedata.Record
	stores      []int32 // random stores
	storeEvery  int64   // seconds
}

func (s *Server) shopInfo() *shopData {
	s.shopOnce.Do(func() {
		d := &shopData{bound: map[int32]int32{}, cash: map[int32]int32{}, storeEvery: 28800}
		s.shop = d
		e := s.elements()
		if e == nil {
			return
		}
		each := func(typ string, fn func(r *gamedata.Record) bool) {
			_ = e.Each(e.Schema.DataType(typ), fn)
		}
		each("SPECIAL_ID_CONFIG", func(r *gamedata.Record) bool {
			d.packItem = int32(recInt(r, "expand_pack_cost_item"))
			if n := recInt(r, "random_store_refresh_interval"); n > 0 {
				d.storeEvery = n
			}
			for i, f := range []string{"normal", "hero", "hell", "inferno"} {
				c, err := e.GetByName("DUNGEON_TIMES_PRICE_CONFIG", uint32(recInt(r, "reset_"+f+"_instance_cash_tid")))
				if err != nil || c == nil {
					continue
				}
				for k := 0; k < 30; k++ {
					d.resetPrice[i+1] = append(d.resetPrice[i+1], int32(recInt(c, "cost_cash["+strconv.Itoa(k)+"]")))
				}
			}
			return false
		})
		each("MIDAS_CONFIG", func(r *gamedata.Record) bool { d.midas = r; return false })
		each("VIP_CONFIG", func(r *gamedata.Record) bool { d.vip = r; return false })
		each("EXCHANGE_STORE_CONFIG", func(r *gamedata.Record) bool {
			if recInt(r, "is_random_store") != 0 {
				d.stores = append(d.stores, int32(r.ID))
			}
			return true
		})
		if p := itemPriceFile(s.cfg); p != "" {
			raw, err := os.ReadFile(p)
			if err == nil {
				d.bound, d.cash, err = parseItemPrices(raw)
			}
			if err != nil {
				log.Printf("gogs: fast shopping off: %v", err)
			}
		}
		log.Printf("gogs: fast shopping %d items for bind cash, %d for cash; %d random stores", len(d.bound), len(d.cash), len(d.stores))
	})
	return s.shop
}

// itemPriceFile is gs.conf [Script] mall_xml_cfg.
func itemPriceFile(cfg Config) string {
	conf, err := gamedata.LoadConf(cfg.GSConf)
	if err != nil {
		return ""
	}
	f := conf.Get("Script", "mall_xml_cfg")
	if f == "" {
		f = "config/ItemPriceConfig.xml"
	}
	tries := []string{f}
	if !filepath.IsAbs(f) {
		tries[0] = filepath.Join(filepath.Dir(cfg.GSConf), f)
	}
	if cfg.GSDataRoot != "" {
		tries = append(tries, filepath.Join(cfg.GSDataRoot, filepath.Base(f)))
	}
	for _, p := range tries {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return tries[0]
}

// parseItemPrices reads ItemPriceConfig.xml (UTF-16 as gs has it, or UTF-8).
func parseItemPrices(raw []byte) (bound, cash map[int32]int32, err error) {
	bound, cash = map[int32]int32{}, map[int32]int32{}
	text := string(raw)
	if len(raw) > 2 && raw[0] == 0xff && raw[1] == 0xfe {
		u := make([]uint16, 0, len(raw)/2)
		for i := 2; i+1 < len(raw); i += 2 {
			u = append(u, binary.LittleEndian.Uint16(raw[i:]))
		}
		text = string(utf16.Decode(u))
	}
	x := xml.NewDecoder(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	x.Strict = false
	x.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	var to map[int32]int32
	for {
		t, e := x.Token()
		if e == io.EOF {
			return bound, cash, nil
		}
		if e != nil {
			return bound, cash, e
		}
		el, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		switch el.Name.Local {
		case "BindCashPriceList":
			to = bound
		case "CashPriceList":
			to = cash
		case "item":
			var tid, price int
			for _, a := range el.Attr {
				switch a.Name.Local {
				case "tid":
					tid, _ = strconv.Atoi(a.Value)
				case "needCash":
					price, _ = strconv.Atoi(a.Value)
				}
			}
			if _, have := to[int32(tid)]; to != nil && tid > 0 && price > 0 && !have {
				to[int32(tid)] = int32(price)
			}
		}
	}
}

func (s *Server) handleShopCmd(p *Player, name string, data []byte) bool {
	i32 := func(o int) int32 { return int32(binary.LittleEndian.Uint32(data[o:])) }
	size := map[string]int{"fast_shopping": 10, "refresh_random_store": 6, "set_inventory_size": 7,
		"get_midas_info": 2, "player_midas": 2, "reset_instance_times": 6, "show_vip_title": 3}[name]
	if size == 0 {
		return false
	}
	if len(data) != size {
		s.invError(p)
		return true
	}
	code := int32(0)
	switch name {
	case "fast_shopping":
		code = s.fastShopping(p, i32(2), uint32(i32(6)))
	case "refresh_random_store":
		s.refreshRandomStore(p, i32(2))
	case "set_inventory_size":
		code = s.setPackSize(p, data[2], uint32(i32(3)))
	case "get_midas_info":
		s.sendMidasInfo(p)
	case "player_midas":
		code = s.midas(p)
	case "reset_instance_times":
		code = s.resetInstanceTimes(p, i32(2))
	case "show_vip_title":
		s.setVipTitle(p, data[2] != 0)
	}
	if code != 0 {
		s.errorMessage(p, code)
		s.count("shop.refused")
	}
	return true
}

// questsLoaded: skillhost can give the role items.
func (s *Server) questsLoaded(p *Player) bool {
	if !s.taskOn() {
		return false
	}
	ts := s.taskSt()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	tr := ts.roles[p.RoleID]
	return tr != nil && tr.status == 1
}

// ---- fast shopping ----

func (s *Server) fastShopping(p *Player, tid int32, amount uint32) int32 {
	d, t := s.shopInfo(), s.tmpl(tid)
	if tid <= 0 || amount == 0 || t == nil || t.dt == dtEquipment {
		return 0 // as gs, without a word
	}
	price, both := d.bound[tid]
	if !both {
		if price = d.cash[tid]; price == 0 {
			return 0
		}
	}
	if !s.questsLoaded(p) {
		return errInvCommand
	}
	n := min(int64(amount), max(t.pile, 1))
	b := s.bagOf(p)
	b.mu.Lock()
	v := b.inv[s.bagLocOf(tid)]
	full := v.used() >= v.size()
	have := int64(b.cash)
	if both {
		have += int64(b.bindCash)
	}
	b.mu.Unlock()
	if full {
		return errShopBagFull
	}
	cost := int64(price) * n
	if have < cost {
		return errShopCash
	}
	why := cashReason{typ: cashFastShopping, id: int64(tid), num: n}
	if both {
		if !s.useBothCash(p, int32(cost), why) {
			return errShopCash
		}
		s.invSend(p, newPkt(s2cFastShoppingRe).i32(tid).u32(uint32(n)))
	} else if !s.useCash(p, int32(cost), why) {
		return errShopCash
	}
	s.taskEvent(p, tevDeliver, (&skillW{}).u32(uint32(tid)).u32(uint32(n)).u8(1).b)
	s.count("shop.fast")
	return 0
}

// ---- random stores ----

type randomStore struct {
	id    int32
	items []int32
	extra int32
}

// leReader reads what gs writes with raw_wrapper: plain little-endian.
type leReader struct {
	b   []byte
	bad bool // more was asked than there is
}

func (r *leReader) i32() int32 {
	if len(r.b) < 4 {
		r.b, r.bad = nil, true
		return 0
	}
	v := int32(binary.LittleEndian.Uint32(r.b))
	r.b = r.b[4:]
	return v
}

func (r *leReader) i64() int64 {
	lo, hi := uint32(r.i32()), r.i32()
	return int64(hi)<<32 | int64(lo)
}

// loadRandomStores is PlayerExchange::Load.
func loadRandomStores(b []byte) (stores []randomStore, at int64, limits map[int32]int32) {
	limits = map[int32]int32{}
	if len(b) <= 4 || b[0] > 2 {
		return nil, 0, limits
	}
	r := &leReader{b: b[1:]}
	n := r.i32()
	for i := int32(0); i < n && !r.bad; i++ {
		s := randomStore{id: r.i32()}
		k := r.i32()
		for j := int32(0); j < k && !r.bad; j++ {
			s.items = append(s.items, r.i32())
		}
		s.extra = r.i32()
		stores = append(stores, s)
	}
	at = r.i64()
	if r.bad {
		return nil, 0, limits
	}
	if b[0] > 1 {
		m := r.i32()
		for i := int32(0); i < m && !r.bad; i++ {
			id, used := r.i32(), r.i32()
			r.i32() // the limit
			if id > 0 && used > 0 {
				limits[id] = used
			}
		}
	}
	return stores, at, limits
}

func saveRandomStores(stores []randomStore, at int64, limits map[int32]int32, limitOf func(int32) int32) []byte {
	w := &pktW{}
	w.u8(2).i32(int32(len(stores)))
	for _, st := range stores {
		w.i32(st.id).i32(int32(len(st.items)))
		for _, id := range st.items {
			w.i32(id)
		}
		w.i32(st.extra)
	}
	w.i64(at).i32(int32(len(limits)))
	for id, n := range limits {
		w.i32(id).i32(n).i32(limitOf(id))
	}
	return w.b
}

// drawStore is RandomStoreRefresh: random_item_count times
// RandomStoreChooseItem (by weight, none twice).
func (s *Server) drawStore(p *Player, id int32) []int32 {
	e := s.elements()
	if e == nil {
		return nil
	}
	c, err := e.GetByName("EXCHANGE_STORE_CONFIG", uint32(id))
	if err != nil || c == nil {
		return nil
	}
	v := s.world.snap(p)
	type cand struct {
		id int32
		w  int64
	}
	var list []cand
	sum := int64(0)
	for i := 0; i < 256; i++ {
		f := "store_items[" + strconv.Itoa(i) + "]."
		it, w := int32(recInt(c, f+"item_id")), recInt(c, f+"item_weight")
		if it <= 0 || w <= 0 {
			continue
		}
		x, err := e.GetByName("ITEM_EXCHANGE_CONFIG", uint32(it))
		if err != nil || x == nil {
			continue
		}
		lv, top := int64(v.Level), recInt(x, "require_player_level_max")
		if lv < recInt(x, "require_player_level_min") || (top > 0 && lv > top) || recInt(x, "prof_mask")&(1<<uint(v.Prof)) == 0 {
			continue
		}
		list = append(list, cand{it, w})
		sum += w
	}
	var out []int32
	for n := recInt(c, "random_item_count"); n > 0 && len(list) > 0; n-- {
		r, k := rand.Int64N(sum), 0
		for r >= list[k].w {
			r -= list[k].w
			k++
		}
		got := list[k].id
		out = append(out, got)
		rest := list[:0]
		for _, x := range list { // an id may stand twice in the store
			if x.id != got {
				rest = append(rest, x)
			} else {
				sum -= x.w
			}
		}
		list = rest
	}
	return out
}

// storePeriod is the begin of the running period: 05:00 + k * interval.
func (d *shopData) storePeriod(now time.Time) int64 {
	day := dailyBegin(now).Unix()
	return day + (now.Unix()-day)/d.storeEvery*d.storeEvery
}

// checkStores draws the random stores of the role when their time is over
// (PlayerExchange::OnHeartbeat) or one is empty and the level is new
// (OnFuncOpen). true: they changed.
func (s *Server) checkStores(p *Player, r *exchRole, now time.Time) bool {
	d := s.shopInfo()
	if len(d.stores) == 0 {
		return false
	}
	r.smu.Lock()
	defer r.smu.Unlock()
	lv := s.world.snap(p).Level
	st := s.exchSt()
	st.mu.Lock()
	due := r.storeAt+d.storeEvery <= now.Unix()
	if !due && r.storeLv != lv {
		for _, x := range r.stores {
			due = due || len(x.items) == 0
		}
	}
	r.storeLv = lv
	st.mu.Unlock()
	if !due {
		return false
	}
	fresh := make([]randomStore, 0, len(d.stores))
	for _, id := range d.stores {
		fresh = append(fresh, randomStore{id: id, items: s.drawStore(p, id)})
	}
	st.mu.Lock()
	for _, x := range r.stores {
		r.clearLimits(x.items)
	}
	r.stores, r.storeAt, r.storeMod = fresh, d.storePeriod(now), true
	st.mu.Unlock()
	return true
}

// clearLimits is RandomStoreClear (exchState locked).
func (r *exchRole) clearLimits(items []int32) {
	for _, id := range items {
		if key := int64(1)<<32 + int64(id); r.cds[key].count > 0 {
			delete(r.cds, key)
			r.cdMod = true
		}
	}
}

// inRandomStore is IsValidItemTid of a random store.
func (s *Server) inRandomStore(p *Player, store, id int32) bool {
	r := s.exchRole(p)
	s.storesDue(p, r, time.Now())
	st := s.exchSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, x := range r.stores {
		if x.id == store {
			for _, it := range x.items {
				if it == id && id > 0 {
					return true
				}
			}
			return false
		}
	}
	return false
}

// storesDue also tells the client about new stores.
func (s *Server) storesDue(p *Player, r *exchRole, now time.Time) {
	if s.checkStores(p, r, now) {
		s.sendStores(p, r, 0)
		s.exchAllData(p)
	}
}

// sendStores is PlayerExchange::SendClientData: all, or one store.
func (s *Server) sendStores(p *Player, r *exchRole, only int32) {
	st := s.exchSt()
	st.mu.Lock()
	w := newPkt(s2cRandomStoreData)
	if only == 0 {
		w.u8(0).i32(int32(len(r.stores)))
	} else {
		w.u8(1).i32(1)
	}
	for _, x := range r.stores {
		if only != 0 && x.id != only {
			continue
		}
		w.i32(x.id).i32(int32(len(x.items)))
		for _, id := range x.items {
			w.i32(id)
		}
	}
	st.mu.Unlock()
	s.invSend(p, w)
}

// refreshRandomStore is RandomStoreManualRefresh; gs refuses without a word.
func (s *Server) refreshRandomStore(p *Player, store int32) {
	e := s.elements()
	if e == nil {
		return
	}
	c, err := e.GetByName("EXCHANGE_STORE_CONFIG", uint32(store))
	if err != nil || c == nil || recInt(c, "is_random_store") == 0 {
		return
	}
	r := s.exchRole(p)
	s.storesDue(p, r, time.Now())
	r.smu.Lock()
	defer r.smu.Unlock()
	if price := int32(recInt(c, "manual_reset_price")); price > 0 && !s.useBothCash(p, price, cashReason{typ: cashRefreshStore}) {
		s.count("shop.refused")
		return
	}
	items := s.drawStore(p, store)
	st := s.exchSt()
	st.mu.Lock()
	for i := range r.stores {
		if x := &r.stores[i]; x.id == store {
			r.clearLimits(x.items)
			x.items = items
			r.storeMod = true
		}
	}
	st.mu.Unlock()
	s.sendStores(p, r, store)
	s.exchAllData(p)
	s.count("shop.store_refresh")
}

// ---- backpack size ----

// packPrice is the cost of the slots from+1..to (items or crystals).
func packPrice(from, to int) int32 {
	n := 0
	for i := from + 1; i <= to; i++ {
		n += i - invMinSize
		if i >= 0x61 {
			n += i - invMinSize
		}
	}
	return int32(n)
}

func (s *Server) setPackSize(p *Player, loc uint8, size uint32) int32 {
	item := s.shopInfo().packItem
	if loc > invServant || item <= 0 || size > invMaxSize {
		return 0
	}
	b := s.bagOf(p)
	b.mu.Lock()
	v := b.inv[loc]
	need := packPrice(v.size(), int(size))
	items := int32(min(b.itemCount(item), int64(need)))
	b.mu.Unlock()
	if need <= 0 {
		return 0
	}
	if left := need - items; left > 0 && !s.useBothCash(p, left, cashReason{typ: cashPackSize, id: int64(loc)}) {
		return errPackCash
	}
	if items > 0 {
		s.takeItem(p, item, int64(items), dropTypePackSize, 0)
	}
	b.mu.Lock()
	if n := int(size) - v.size(); n > 0 {
		v.slots = append(v.slots, make([]*invItem, n)...)
	}
	b.dirty = true
	b.mu.Unlock()
	s.invSend(p, newPkt(s2cInventorySize).u8(loc).i32(int32(size)))
	log.Printf("gogs: role %d backpack %d has %d slots for %d of item %d and %d crystals", p.RoleID, loc, size, items, item, need-items)
	s.count("shop.pack_size")
	return 0
}

// ---- midas: money for crystals ----

func (s *Server) sendMidasInfo(p *Player) {
	r := s.exchRole(p)
	st := s.exchSt()
	st.mu.Lock()
	n := r.midas
	st.mu.Unlock()
	s.invSend(p, newPkt(s2cMidasInfo).u16(uint16(n)))
}

func (s *Server) midas(p *Player) int32 {
	c := s.shopInfo().midas
	if c == nil {
		return errMidasTimes
	}
	r := s.exchRole(p)
	st := s.exchSt()
	st.mu.Lock()
	times := r.midas
	st.mu.Unlock()
	if times >= s.vipLimit(p, "max_midas_times") {
		return errMidasTimes
	}
	i := "[" + strconv.Itoa(int(min(max(times, 0), 49))) + "]"
	cost := int32(recInt(c, "midas_cost_cash"+i))
	fix, _ := c.Float("midas_level_fix_factor")
	money := recInt(c, "midas_get_money"+i) + int64(float32(min(int32(s.world.snap(p).Level), 199))*float32(fix))
	if ratio, _ := c.Float("midas_ratio" + i); ratio > rand.Float64() {
		var prob []float32
		for k := 0; k < 4; k++ {
			f, _ := c.Float("midas_multiple[" + strconv.Itoa(k) + "].ratio")
			prob = append(prob, float32(f))
		}
		if m := recInt(c, "midas_multiple["+strconv.Itoa(randSelect(prob, rand.Float32()))+"].multiple"); m > 0 {
			money *= m
		}
	}
	b := s.bagOf(p)
	b.mu.Lock()
	bound := min(max(b.bindCash, 0), cost)
	b.mu.Unlock()
	if !s.useBothCash(p, cost, cashReason{typ: cashMidas}) {
		return errMidasCash
	}
	st.mu.Lock()
	r.midas++
	r.midasMod = true
	times = r.midas
	st.mu.Unlock()
	s.invSend(p, newPkt(s2cMidasMoney).i32(cost-bound).i32(bound).i64(money).u16(uint16(times)))
	b.mu.Lock()
	if b.money+money <= moneyCapacity { // __GainMoney: all or nothing
		b.money += money
	}
	b.dirty = true
	b.mu.Unlock()
	if s.taskOn() {
		s.taskEvent(p, tevMidas, nil)
	}
	log.Printf("gogs: role %d midas %d today: %d money for %d crystals", p.RoleID, times, money, cost)
	s.count("shop.midas")
	return 0
}

// ---- instance entries ----

func (s *Server) resetInstanceTimes(p *Player, tid int32) int32 {
	e := s.elements()
	if e == nil {
		return errInvCommand
	}
	c, err := e.GetByName("DYNAMIC_INSTANCE_CONFIG", uint32(tid))
	if err != nil || c == nil {
		return errInvCommand
	}
	diff := int32(recInt(c, "difficulty"))
	if diff < 1 || diff > 4 {
		return errInvCommand
	}
	l := s.instLimitOf(p)
	st := s.instSt()
	st.mu.Lock()
	times := l.resetTimes(diff)
	st.mu.Unlock()
	limit := []string{"max_instance_buy_times", "max_instance_buy_times", "max_hell_instance_buy_time", "max_inferno_instance_buy_time"}[diff-1]
	if times >= s.vipLimit(p, limit) {
		return errInstResetTimes
	}
	prices := s.shopInfo().resetPrice[diff]
	if len(prices) == 0 || prices[min(max(int(times), 0), len(prices)-1)] <= 0 {
		return errInvCommand
	}
	cost := prices[min(max(int(times), 0), len(prices)-1)]
	if !s.useBothCash(p, cost, cashReason{typ: cashInstTimes, id: int64(tid)}) {
		return errInstResetCash
	}
	tids := []int32{tid}
	if sh := int32(recInt(c, "shared_copy_tid")); sh > 0 {
		tids = append(tids, sh)
	}
	st.mu.Lock()
	l.addReset(diff)
	for _, id := range tids {
		if _, ok := l.times[id]; ok {
			l.times[id] = 0
		}
	}
	st.mu.Unlock()
	s.instSendTimes(p, tids, diff)
	if s.teamOf(p.RoleID) != 0 && s.ctrl != nil {
		_ = s.ctrl.send(uproto.TypeGTeamNotifyResetInstanceTimes, &uproto.GTeamNotifyResetInstanceTimes{Roleid: p.RoleID, TIDs: tids, Cost: cost})
	}
	s.count("shop.instance_times")
	return 0
}

// ---- VIP ----

// vipOf: the level and the charged crystals (AccountVipInfo::VipLevelUp).
func (s *Server) vipOf(p *Player) (level, charged int32) {
	b := s.bagOf(p)
	b.mu.Lock()
	charged = b.cashAdd
	b.mu.Unlock()
	t := s.taskRole(p)
	ts := s.taskSt()
	ts.mu.Lock()
	if len(t.repu) >= repuVip*4+4 {
		charged += int32(binary.LittleEndian.Uint32(t.repu[repuVip*4:]))
	}
	ts.mu.Unlock()
	c := s.shopInfo().vip
	if c == nil || charged <= 0 {
		return 0, charged
	}
	for level < vipMax && recInt(c, "level_conf["+strconv.Itoa(int(level)+1)+"].need_charge") <= int64(charged) {
		level++
	}
	return level, charged
}

func (s *Server) vipLimit(p *Player, field string) int32 {
	c := s.shopInfo().vip
	if c == nil {
		return 0
	}
	lv, _ := s.vipOf(p)
	return int32(recInt(c, "level_conf["+strconv.Itoa(int(lv))+"]."+field))
}

func (s *Server) sendVip(p *Player) {
	lv, charged := s.vipOf(p)
	gifts := uint32(0)
	if d := s.detailOf(p); len(d.VipData) >= 8 { // i32, i32 gifts received
		gifts = binary.LittleEndian.Uint32(d.VipData[4:])
	}
	s.invSend(p, newPkt(s2cVipInfo).u8(uint8(lv)).i32(charged).u32(gifts))
}

func (s *Server) vipTitleVisible(roleID int64) bool {
	st := s.exchSt()
	st.mu.Lock()
	on := st.vipShow[roleID]
	st.mu.Unlock()
	return on
}

func (s *Server) setVipTitle(p *Player, show bool) {
	st := s.exchSt()
	st.mu.Lock()
	st.vipShow[p.RoleID] = show
	st.mu.Unlock()
	lv, _ := s.vipOf(p)
	var showLv uint8
	if show && lv > 0 {
		showLv = uint8(lv)
	}
	w := newPkt(s2cPlayerShowVip).i64(p.RoleID).u8(showLv)
	s.invSend(p, w)
	for _, o := range s.world.watchers(p) {
		s.invSend(o, w)
	}
	s.count("shop.vip_title")
}

// ---- get_all_data, once a second, the day ----

func (s *Server) shopAllData(p *Player) {
	s.sendVip(p)
	r := s.exchRole(p)
	s.checkStores(p, r, time.Now())
	s.sendStores(p, r, 0)
	s.exchLimitInfo(p, r)
	s.sendMidasInfo(p)
}

// shopBeat: new random stores and the new day (05:00) while the player is here.
func (s *Server) shopBeat(now time.Time) {
	st := s.exchSt()
	st.mu.Lock()
	roles := make(map[int64]*exchRole, len(st.roles))
	for id, r := range st.roles {
		roles[id] = r
	}
	st.mu.Unlock()
	day := dailyBegin(now)
	for id, r := range roles {
		p := s.world.Get(id)
		if p == nil {
			continue
		}
		s.storesDue(p, r, now)
		st.mu.Lock()
		fresh := !r.day.Equal(day)
		if fresh {
			r.newDay(day)
			st.cleared[id] = day.Unix()
		}
		st.mu.Unlock()
		if fresh { // OnDailyUpdate of PlayerExchange, PlayerMidas, instance_limit_data
			s.exchLimitInfo(p, r)
			s.sendMidasInfo(p)
			s.instNewDay(p, day)
		}
	}
	nowUnix := now.Unix()
	for _, v := range s.world.Players() {
		if p := s.world.Get(v.RoleID); p != nil && s.world.isReady(p) {
			s.expireItems(p, nowUnix)
			if s.growth == nil {
				s.expireTimedMounts(p, nowUnix)
			}
		}
	}
}

// newDay clears what counts per day (exchState locked).
func (r *exchRole) newDay(day time.Time) {
	r.storeMod = r.storeMod || len(r.limits) > 0
	r.midasMod = r.midasMod || r.midas != 0
	r.limits, r.midas, r.day = map[int32]int32{}, 0, day
}
