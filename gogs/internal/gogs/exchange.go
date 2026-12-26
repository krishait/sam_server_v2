package gogs

// exchange.go: exchange stores ("обмінники", 2026-12-17).
//
// In this game an NPC "shop" is an exchange store: the client opens the store
// (EXCHANGE_STORE_CONFIG) and sends C2S player_exchange (123) {i32 store,
// i32 exchange id}. data_base has no NPC vendor (sell for money) services.
// gs PlayerController -> PlayerExchange::ExchangeItem(player, store, id); a
// non-zero result goes to the client as error_message. Checks in gs order
// (result code):
//   - store exists (1), its active_task_id is an active quest (0x5f: not
//     checked here, gogs does not know active quests; 3 stores have one)
//   - the id is in store_items, or in what a random store holds now (shop.go) (1)
//   - ITEM_EXCHANGE_CONFIG exists (1); the backpack of the item's type has a
//     free slot (0x12)
//   - limit: long cooldown key (1<<32)+id, TestCoolDown(key, is_limited) (9)
//   - level min/max (0xe), prof_mask (0x89), fight power (0xe), reputation
//     require_repu >= require_repu_value (0x17a), cost items (0x15),
//     require_task / mutex_task finished (0x52: no such records in the data),
//     money (4), bind cash (0x68), cash (0x14c), store exp (0x93), tower
//     layer (0x14d), daily limits of limited cost items (0x99)
//   - then: take bind cash / cash / money / store exp, take the cost items,
//     count limited items (exchange_limit_item_info), DeliverItem (item_tid,
//     item_count, is_bind), SetLongCoolDown(key, type, now) (set_long_cooldown),
//     OnTaskExchange.
// The bind cash price is taken from bind cash and then cash (cash.go).
// Not here (refused with gs's code instead): store exp, equipment as a cost (gs gives back advance materials).
// The item is made in skillhost (quest event 12: DeliverItem + OnTaskExchange),
// so the role's quests must be loaded.

import (
	"encoding/binary"
	"log"
	"strconv"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

const (
	s2cLongCooldownData  = 250
	s2cSetLongCooldown   = 253
	s2cExchangeLimitInfo = 284
	tevExchange          = 12 // u32 id, u32 tid, u32 count, u8 bind

	exchBadItem     = 1
	exchCooling     = 9
	exchBagFull     = 0x12
	exchLevel       = 0xe
	exchProf        = 0x89
	exchRepu        = 0x17a
	exchNoItems     = 0x15
	exchMoney       = 4
	exchBindCash    = 0x68
	exchCash        = 0x14c
	exchStoreExp    = 0x93
	exchTower       = 0x14d
	exchItemLimited = 0x99
)

// long_cd_manager entry: type 0 daily, 1 weekly, 2 monthly, 3 for ever.
type longCD struct {
	typ, count uint8
	time       int32
}

type exchRole struct {
	cds    map[int64]longCD
	cdMod  bool
	limits map[int32]int32 // limited cost item -> used today (RandomStoreData)
	day    time.Time       // dailyBegin of limits and midas

	// shop.go
	smu      sync.Mutex // one refresh of the random stores at a time
	stores   []randomStore
	storeAt  int64 // begin of the period they were drawn in
	storeLv  uint8 // level of the last look (OnFuncOpen)
	storeMod bool
	midas    int32 // PlayerMidas times today
	midasMod bool
}

type exchState struct {
	mu      sync.Mutex
	roles   map[int64]*exchRole
	limits  map[int32]int32 // daily limited items (data_base)
	cleared map[int64]int64 // role -> daily begin when gogs cleared its day (as instState.cleared)
	vipShow map[int64]bool  // show_vip_title toggle per role
}

func (s *Server) exchSt() *exchState {
	s.exchOnce.Do(func() {
		s.exch = &exchState{roles: map[int64]*exchRole{}, cleared: map[int64]int64{}, vipShow: map[int64]bool{}}
	})
	return s.exch
}

// parseLongCD is long_cd_manager::Load: i32 version 0, u32 n, n x {i64 key, u8 type, u8 count, 2 pad, i32 time}.
func parseLongCD(b []byte) map[int64]longCD {
	m := map[int64]longCD{}
	if len(b) < 8 || binary.LittleEndian.Uint32(b) != 0 {
		return m
	}
	n := int(binary.LittleEndian.Uint32(b[4:]))
	if len(b) < 8+16*n {
		return m
	}
	for i := 0; i < n; i++ {
		e := b[8+16*i:]
		m[int64(binary.LittleEndian.Uint64(e))] = longCD{e[8], e[9], int32(binary.LittleEndian.Uint32(e[12:]))}
	}
	return m
}

func saveLongCD(m map[int64]longCD) []byte {
	b := binary.LittleEndian.AppendUint32(nil, 0)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(m)))
	for k, e := range m {
		b = binary.LittleEndian.AppendUint64(b, uint64(k))
		b = append(b, e.typ, e.count, 0, 0)
		b = binary.LittleEndian.AppendUint32(b, uint32(e.time))
	}
	return b
}

func (s *Server) exchRole(p *Player) *exchRole {
	st := s.exchSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	r := st.roles[p.RoleID]
	if r == nil {
		var d uproto.RoleDetail
		if p.info != nil {
			d = p.info.Detail
		}
		r = &exchRole{cds: parseLongCD(d.LongCooldownData)}
		r.stores, r.storeAt, r.limits = loadRandomStores(d.RandomStoreData)
		if m := d.MidasData; len(m) >= 8 { // PlayerMidas::Load
			r.midas = int32(binary.LittleEndian.Uint32(m[4:]))
		}
		r.day = dailyBegin(time.Now())
		if p.info != nil && !dailyBegin(time.Unix(int64(d.LastTimeDailyUpdate), 0)).Equal(r.day) && st.cleared[p.RoleID] != r.day.Unix() {
			r.newDay(r.day) // as instLimitOf
			if !p.left() {
				st.cleared[p.RoleID] = r.day.Unix()
			}
		}
		if !p.left() {
			st.roles[p.RoleID] = r
		}
	}
	return r
}

// CheckTimeHelper: a day starts at 05:00 local time, a week on Monday 05:00.
func dailyBegin(t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 5, 0, 0, 0, time.Local)
	if t.Hour() <= 4 {
		d = d.Add(-24 * time.Hour)
	}
	return d
}

func weekBegin(t time.Time) time.Time {
	back := int(t.Weekday()) - 1 // Monday 0
	if t.Weekday() == time.Sunday {
		back = 6
	}
	if t.Weekday() == time.Monday && t.Hour() <= 4 {
		back = 7
	}
	d := time.Date(t.Year(), t.Month(), t.Day(), 5, 0, 0, 0, time.Local)
	return d.AddDate(0, 0, -back)
}

// testCoolDown is long_cd_manager::TestCoolDown: true = allowed. A spent
// period is dropped.
func (r *exchRole) testCoolDown(key int64, limit uint8, now time.Time) bool {
	e, ok := r.cds[key]
	if !ok {
		return true
	}
	at := time.Unix(int64(e.time), 0)
	passed := false
	switch e.typ {
	case 0:
		passed = !dailyBegin(at).Equal(dailyBegin(now))
	case 1:
		passed = !weekBegin(at).Equal(weekBegin(now))
	case 2:
		passed = at.Year() != now.Year() || at.Month() != now.Month()
	case 3:
		return e.count < limit
	default:
		return false
	}
	if passed {
		delete(r.cds, key)
		r.cdMod = true
		return true
	}
	return e.count < limit
}

// setCoolDown is long_cd_manager::SetCoolDown: count + 1.
func (r *exchRole) setCoolDown(key int64, typ uint8, now int32) longCD {
	e, ok := r.cds[key]
	if ok {
		e.typ, e.count, e.time = typ, e.count+1, now
	} else {
		e = longCD{typ, 1, now}
	}
	r.cds[key] = e
	r.cdMod = true
	return e
}

// exchSave: LongCooldownData, RandomStoreData and MidasData into PutRole when they changed.
func (s *Server) exchSave(p *Player, v *roleData) {
	st := s.exchSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	r := st.roles[p.RoleID]
	if r == nil {
		return
	}
	if r.cdMod {
		v.Detail.LongCooldownData = saveLongCD(r.cds)
	}
	if r.storeMod {
		v.Detail.RandomStoreData = saveRandomStores(r.stores, r.storeAt, r.limits, func(tid int32) int32 { return st.limits[tid] })
	}
	if r.midasMod {
		v.Detail.MidasData = binary.LittleEndian.AppendUint32([]byte{1, 0, 0, 0}, uint32(r.midas))
	}
}

func (s *Server) exchLeave(roleID int64) {
	st := s.exchSt()
	st.mu.Lock()
	delete(st.roles, roleID)
	delete(st.vipShow, roleID)
	st.mu.Unlock()
}

// exchAllData: long_cooldown_data (250) with get_all_data, as gs sends the
// long cooldowns of the role ({i32 key low, i32 key high, u8 type, u8 count, i32 time}).
func (s *Server) exchAllData(p *Player) {
	r := s.exchRole(p)
	st := s.exchSt()
	st.mu.Lock()
	w := newPkt(s2cLongCooldownData).u16(uint16(len(r.cds)))
	for k, e := range r.cds {
		w.i32(int32(k)).i32(int32(k >> 32)).u8(e.typ).u8(e.count).i32(e.time)
	}
	st.mu.Unlock()
	s.invSend(p, w)
}

func (s *Server) handleExchangeCmd(p *Player, name string, data []byte) bool {
	if name != "player_exchange" {
		return false
	}
	if len(data) != 10 {
		s.invError(p)
		return true
	}
	store := int32(binary.LittleEndian.Uint32(data[2:]))
	id := int32(binary.LittleEndian.Uint32(data[6:]))
	if code := s.exchangeItem(p, store, id); code != 0 {
		s.errorMessage(p, code)
		s.count("exchange.refused")
	}
	return true
}

type exchCost struct {
	tid   int32
	count int64
}

// bagLocOf is helper::getlocation(data type of the item).
func (s *Server) bagLocOf(tid int32) uint8 {
	t := s.tmpl(tid)
	if t == nil {
		return invNormal
	}
	switch t.dt {
	case 51, 60, 76, 129, 150: // equipment, enhance items, equip materials, equip souls, medals
		return invEquipBack
	case 75, 156: // servant stones, servant equipment
		return invServant
	}
	return invNormal
}

// itemCount is PlayerImpl::GetItemCount(tid, false): the backpacks.
func (b *playerBag) itemCount(tid int32) int64 {
	var n int64
	for loc := uint8(invNormal); loc <= invServant; loc++ {
		for _, it := range b.inv[loc].slots {
			if it != nil && it.tid == tid {
				n += it.count
			}
		}
	}
	return n
}

func recInt(r *gamedata.Record, path string) int64 {
	v, _ := r.Int(path)
	return v
}

// limitOf is StoreTemplateManager::GetItemLimit: DAILY_EXCHANGE_LIMIT_ITEM_CONFIG
// item_tid -> limit_times (4 records: 1672, 2163, 2518, 3536).
func (s *Server) limitOf(tid int32) int32 {
	st := s.exchSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.limits == nil {
		st.limits = map[int32]int32{}
		if e := s.elements(); e != nil {
			if sc, err := gamedata.DefaultSchema(); err == nil {
				_ = e.Each(sc.DataType("DAILY_EXCHANGE_LIMIT_ITEM_CONFIG"), func(r *gamedata.Record) bool {
					st.limits[int32(recInt(r, "item_tid"))] = int32(recInt(r, "limit_times"))
					return true
				})
			}
		}
	}
	return st.limits[tid]
}

func (s *Server) exchangeItem(p *Player, storeID, id int32) int32 {
	e := s.elements()
	if e == nil || s.combat == nil || !s.taskOn() {
		return exchBadItem
	}
	store, err := e.GetByName("EXCHANGE_STORE_CONFIG", uint32(storeID))
	if err != nil || store == nil {
		return exchBadItem
	}
	random := recInt(store, "is_random_store") != 0
	inStore := random && s.inRandomStore(p, storeID, id) // shop.go
	for i := 0; i < 256 && !random; i++ {
		if int32(recInt(store, "store_items["+strconv.Itoa(i)+"].item_id")) == id {
			inStore = true
			break
		}
	}
	if !inStore || id == 0 {
		return exchBadItem
	}
	c, err := e.GetByName("ITEM_EXCHANGE_CONFIG", uint32(id))
	if err != nil || c == nil {
		return exchBadItem
	}
	// the role's quests must be loaded: the item is made there
	ts := s.taskSt()
	ts.mu.Lock()
	tr := ts.roles[p.RoleID]
	ok := tr != nil && tr.status == 1
	var repu []byte
	var fight int64
	if ok {
		repu, fight = tr.repu, int64(tr.fight)
	}
	ts.mu.Unlock()
	if !ok {
		return exchBadItem
	}
	tid := int32(recInt(c, "item_tid"))
	count := recInt(c, "item_count")
	b := s.bagOf(p)
	loc := s.bagLocOf(tid)
	b.mu.Lock()
	full := b.inv[loc].used() >= b.inv[loc].size()
	b.mu.Unlock()
	if full {
		return exchBagFull
	}
	r := s.exchRole(p)
	key := int64(1)<<32 + int64(id)
	now := time.Now()
	st := s.exchSt()
	st.mu.Lock()
	can := r.testCoolDown(key, uint8(recInt(c, "is_limited")), now)
	st.mu.Unlock()
	if !can {
		return exchCooling
	}
	v := s.world.snap(p)
	lv := int64(v.Level)
	if lv < recInt(c, "require_player_level_min") || (recInt(c, "require_player_level_max") > 0 && lv > recInt(c, "require_player_level_max")) {
		return exchLevel
	}
	if recInt(c, "prof_mask")&(1<<uint(v.Prof)) == 0 {
		return exchProf
	}
	if fight < recInt(c, "require_fight_power") {
		return exchLevel
	}
	if rid := recInt(c, "require_repu"); rid > 0 && rid <= 63 {
		cur := int64(0)
		if len(repu) >= int(rid)*4+4 {
			cur = int64(int32(binary.LittleEndian.Uint32(repu[rid*4:])))
		}
		if cur < recInt(c, "require_repu_value") {
			return exchRepu
		}
	}
	var costs []exchCost
	for i := 0; i < 6; i++ {
		ct := int32(recInt(c, "cost_item["+strconv.Itoa(i)+"].id"))
		cn := recInt(c, "cost_item["+strconv.Itoa(i)+"].count")
		if ct > 0 && cn > 0 {
			costs = append(costs, exchCost{ct, cn})
		}
	}
	b.mu.Lock()
	money := b.money
	short := false
	for _, k := range costs {
		if b.itemCount(k.tid) < k.count {
			short = true
		}
	}
	b.mu.Unlock()
	if short {
		return exchNoItems
	}
	if money < recInt(c, "cost_money") {
		return exchMoney
	}
	costBind, costCash := int32(recInt(c, "cost_bind_cash")), int32(recInt(c, "cost_cash"))
	b.mu.Lock()
	cash, bindCash := b.cash, b.bindCash
	b.mu.Unlock()
	if costBind > 0 && int64(cash)+int64(bindCash) < int64(costBind) {
		return exchBindCash
	}
	if costCash > 0 && cash-max(costBind-bindCash, 0) < costCash {
		return exchCash
	}
	if recInt(c, "cost_store_exp") > 0 {
		return exchStoreExp
	}
	if l := int32(recInt(c, "tower_layer")); l != 0 && towerTime(s.detailOf(p).TowerData, towerModeHard, l) == 0 {
		return exchTower
	}
	for _, k := range costs {
		if t := s.tmpl(k.tid); t != nil && t.dt == 51 {
			return exchNoItems // equipment as a cost: gs gives back advance materials, not here
		}
	}
	// daily limits of limited cost items (not for random stores)
	lims := make([]int32, len(costs))
	for i, k := range costs {
		if !random {
			lims[i] = s.limitOf(k.tid)
		}
	}
	st.mu.Lock()
	for i, k := range costs {
		if lim := lims[i]; lim != 0 && int64(r.limits[k.tid])+k.count > int64(lim) {
			st.mu.Unlock()
			return exchItemLimited
		}
	}
	st.mu.Unlock()

	// pay
	if costBind > 0 && !s.useBothCash(p, costBind, cashReason{typ: cashExchange}) {
		return exchBindCash
	}
	if costCash > 0 && !s.useCash(p, costCash, cashReason{typ: cashExchange2, id: int64(id), num: int64(costCash)}) {
		return exchCash
	}
	if m := recInt(c, "cost_money"); m > 0 {
		s.taskMoney(p, -m)
	}
	limited := false
	for i, k := range costs {
		s.takeItem(p, k.tid, k.count, dropTypeExchange, 0)
		if lims[i] != 0 {
			st.mu.Lock()
			r.limits[k.tid] += int32(k.count)
			r.storeMod = true
			st.mu.Unlock()
			limited = true
		}
	}
	if limited {
		s.exchLimitInfo(p, r)
	}
	// the item (skillhost: DeliverItem, OnTaskExchange)
	bind := uint8(0)
	if recInt(c, "is_bind") != 0 {
		bind = 1
	}
	s.taskEvent(p, tevExchange, (&skillW{}).u32(uint32(id)).u32(uint32(tid)).u32(uint32(count)).u8(bind).b)
	// the limit period: reset_type 1 daily (0), 2 weekly (1), 0 for ever (3), else daily
	typ := uint8(0)
	switch recInt(c, "reset_type") {
	case 2:
		typ = 1
	case 0:
		typ = 3
	}
	st.mu.Lock()
	ent := r.setCoolDown(key, typ, int32(now.Unix()))
	st.mu.Unlock()
	s.invSend(p, newPkt(s2cSetLongCooldown).i32(int32(key)).u8(ent.typ).u8(ent.count).i32(ent.time))
	log.Printf("gogs: role %d exchange %d at store %d: item %d x%d", p.RoleID, id, storeID, tid, count)
	s.count("exchange.done")
	return 0
}

// dropTypeExchange: drop_item type of DecItemAtBackpack(tid, count, reason, 6, ...).
const dropTypeExchange = 6

// exchLimitInfo is PlayerDispatcher::exchange_limit_item_info: {i32 n, n x {id, count, limit}}.
func (s *Server) exchLimitInfo(p *Player, r *exchRole) {
	st := s.exchSt()
	st.mu.Lock()
	type li struct{ id, n int32 }
	var l []li
	for k, n := range r.limits {
		l = append(l, li{k, n})
	}
	st.mu.Unlock()
	w := newPkt(s2cExchangeLimitInfo).i32(int32(len(l)))
	for _, x := range l {
		w.i32(x.id).i32(x.n).i32(s.limitOf(x.id))
	}
	s.invSend(p, w)
}
