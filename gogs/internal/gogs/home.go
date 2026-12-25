package gogs

import (
	"log"
	"math"
	"slices"
	"sort"
	"sync"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// home.go: the homes of the players, all but the inside (home_world.go): gs
// HomeWorldManager and the home commands of PlayerImpl.
//
// The houses stand on the outdoor maps 55..60, which only line 1 has. ctrl
// keeps them (net_v2 home_manager.go), the DB the furniture. A line passes the
// commands on to ctrl and tells the client the answers:
//
//	enter_home            CommonCommand 7, ctrl makes or finds the copy and
//	                      moves the player there (login type 25)
//	home_auction, home_normal_house_buy, buy_furniture, home_get_maid,
//	home_maintain_money_change, home_indoor_update, furniture_upgrade
//	                      a protocol with the VitalRoleData of the player: the
//	                      DB takes the coins, crystals and materials
//	put_furniture, home_get_house_info, home_get_all_house_info, bids, free
//	houses, land marks, gifts of the visitors: protocols without it
//
// Things cost home coins (item 2523), crystals (Cash) or both (Price: coins
// first). Costs come from FURNITURE_CONFIG, MAID_CONFIG and
// FURNITURE_UPGRADE_CONFIG.
//
// Line 1 keeps the list of the 20 special houses of each open map
// (SyncHouseInfo) and shows it to everybody who comes to the map (291). A jump
// to a map needs it to be open (CommonCommand 13, error 0x106).
//
// How comfortable his home is (the livable level, HOME_LIVABLE_LEVEL_CONFIG),
// whether he has a maid and whether the home is frozen for debts come with the
// role from the DB and change with CommonCommand 17, 18 and 10.

const (
	homeCoin   = 2523
	homeHouses = 20 // the houses 0..19 of a map have signs of their own

	s2cHouseList       = 291
	s2cHomeAuction     = 292
	s2cBuyFurniture    = 297
	s2cPutFurniture    = 298
	s2cHomeInside      = 299
	s2cHouseInfo       = 303
	s2cHouseInfos      = 304
	s2cHomeDecorate    = 305
	s2cHomeCancelBid   = 306
	s2cHostHome        = 307
	s2cHomeFree        = 308
	s2cHomeBuy         = 309
	s2cHomeMaid        = 311
	s2cHomeActiveMaid  = 312
	s2cHomeSit         = 313
	s2cHomeMoney       = 314
	s2cHomeSitEnd      = 315
	s2cHomeIndoor      = 321
	s2cHomeLandmark    = 322
	s2cHomeGathered    = 325
	s2cHomeGifts       = 326
	s2cFurnitureChange = 328

	errHomeAction   = 0x48
	errHomeMaid     = 0x103
	errHomeMaidHave = 0xbf
	errHomeMaidLock = 0xc0
	errHomeMineDay  = 0xc2
	errHomeAlone    = 0xbd
	errHomeWait     = 0x115
	errHomeEnter    = 0xbe
	errHomeAccess   = 0xfc
	errHomeActive   = 0x104
	errHomeWorld    = 0x106
	homeRetLater    = 0x125 // ctrl: another request of this player is not done, nobody is told

	// CommonCommand, line -> ctrl
	homeToEnter     = 7
	homeToBid       = 10
	homeToDecorate  = 11
	homeToMaid      = 12
	homeToFree      = 13
	homeToLandmark  = 15
	homeToGift      = 16
	homeToGifts     = 17
	homeToMine      = 18
	homeToGathered  = 19
	homeToPreClose  = 8
	homeToClose     = 9
	homeFromStatus  = 6 // ctrl -> line
	homeFromEnter   = 7
	homeFromBid     = 8
	homeFromDecor   = 9
	homeFromHouse   = 10
	homeFromMaid    = 11
	homeFromFree    = 12
	homeFromOpen    = 13
	homeFromSign    = 14
	homeFromDebug   = 15
	homeFromMark    = 16
	homeFromLivable = 17
	homeFromHasMaid = 18
	homeFromStyle   = 19
	homeFromName    = 20
	homeFromMines   = 21
	homeFromGifts   = 22

	// the client writes these chat lines by itself (CHAT_SRC_TYPE)
	homeChat     = 7
	homeSayOpen  = 12
	homeSaySign  = 13
	homeSayStyle = 14

	growFurnVital = 24 // runCall of growthhost.cpp
	growAwardItem = 25
	growHomeMine  = 26
)

type homeFurn struct {
	kind, buy    int32
	cost, coins  int32
	mixture      [3][2]int32
	mask         int32 // the styles of a home it fits in
	places       int32
	vital, needs int32
}

type homeMaidCost struct{ buy, cost, level int32 }

type homeStyle struct {
	kind    int32
	x, z, r float32 // where the gifts for visitors lie
}

type homeVisit struct {
	mine     int32
	weight   [3]float32
	visitor  [3][5][2]int32
	owner    [3][5][2]int32
	perDay   int32
	haveDays bool
}

type homeConf struct {
	hosts    int32 // home_count: how many homes this line may have open
	worlds   map[int32]bool
	signs    map[int32][2]int32 // house (-1: the common ones) -> its HOME_CONFIG, the value for scripts
	levels   [][2]int32         // from this value on, vitality of a rest
	furn     map[int32]*homeFurn
	maids    map[int32]homeMaidCost
	styles   map[int32]homeStyle
	upgrades map[int32][4][17]int32
	visit    homeVisit
}

type homeSys struct {
	once sync.Once
	conf *homeConf

	mu     sync.Mutex
	open   map[int32]bool                       // outdoor maps that are open
	houses map[int32]map[int32]uproto.HouseInfo // outdoor map -> its houses 0..19
}

// homeConf reads the tables once; nil without data.
func (s *Server) homeConf() *homeConf {
	h := &s.homes
	h.once.Do(func() {
		e := s.elements()
		if e == nil {
			return
		}
		c := &homeConf{hosts: 3000, worlds: map[int32]bool{}, signs: map[int32][2]int32{}, furn: map[int32]*homeFurn{},
			maids: map[int32]homeMaidCost{}, styles: map[int32]homeStyle{}, upgrades: map[int32][4][17]int32{}}
		if s.cfg.GSExtConf != "" {
			if ext, err := gamedata.LoadConf(s.cfg.GSExtConf); err == nil {
				c.hosts = int32(ext.Int("WorldConfig", "home_count", 0))
				for _, w := range ext.LineWorlds().HomeWorlds {
					c.worlds[int32(w)] = true
				}
			}
		}
		each := func(table string, size int, f func(id int32, i func(off int) int32, r func(off int) float32)) {
			_ = e.Each(e.Schema.DataType(table), func(r *gamedata.Record) bool {
				if len(r.Raw) >= size {
					i := func(off int) int32 { return int32(le32(r.Raw, off)) }
					f(int32(r.ID), i, func(off int) float32 { return math.Float32frombits(uint32(i(off))) })
				}
				return true
			})
		}
		each("HOME_CONFIG", 0x34, func(id int32, i func(int) int32, _ func(int) float32) {
			c.signs[i(8)] = [2]int32{id, i(0x30)}
		})
		each("HOME_LIVABLE_LEVEL_CONFIG", 208, func(_ int32, i func(int) int32, _ func(int) float32) {
			for k := 0; k < 10 && len(c.levels) == k && i(20*k+12) >= 0; k++ {
				c.levels = append(c.levels, [2]int32{i(20*k + 12), i(20*k + 16)})
			}
		})
		each("FURNITURE_CONFIG", 0xdc, func(id int32, i func(int) int32, _ func(int) float32) {
			f := &homeFurn{kind: i(8), buy: i(0x28), cost: i(0x2c), coins: i(0x48), mask: i(0x24), places: i(0x68), vital: i(0xd4), needs: i(0xd8)}
			for k := range f.mixture {
				f.mixture[k] = [2]int32{i(0x30 + 4*k), i(0x3c + 4*k)}
			}
			c.furn[id] = f
		})
		each("MAID_CONFIG", 0x18, func(id int32, i func(int) int32, _ func(int) float32) {
			c.maids[id] = homeMaidCost{i(0xc), i(0x10), i(0x14)}
		})
		each("INDOOR_CONFIG", 0x50, func(id int32, i func(int) int32, r func(int) float32) {
			c.styles[id] = homeStyle{i(8), r(0x44), r(0x48), r(0x4c)}
		})
		each("FURNITURE_UPGRADE_CONFIG", 280, func(id int32, i func(int) int32, _ func(int) float32) {
			var u [4][17]int32
			for k := range u {
				for n := range u[k] {
					u[k][n] = i(8 + 68*k + 4*n)
				}
			}
			c.upgrades[id] = u
		})
		each("HOME_VISIT_CONFIG", 0x108, func(_ int32, i func(int) int32, r func(int) float32) {
			v := &c.visit
			if v.mine != 0 {
				return
			}
			v.mine = i(0x104)
			for t := range v.weight {
				v.weight[t] = r(8 + 4*t)
				for k := range 5 {
					o := 0x14 + 0x50*t + 8*k
					v.visitor[t][k], v.owner[t][k] = [2]int32{i(o), i(o + 4)}, [2]int32{i(o + 0x28), i(o + 0x2c)}
				}
			}
		})
		each("SPECIAL_ID_CONFIG", 0x3e0, func(_ int32, i func(int) int32, _ func(int) float32) {
			if !c.visit.haveDays {
				c.visit.perDay, c.visit.haveDays = i(0x3dc), true
			}
		})
		h.conf = c
	})
	return h.conf
}

// level is HomeWorldManager::CalcLivableLv.
func (c *homeConf) level(v float32) int32 {
	l := int32(0)
	for k, x := range c.levels {
		if v >= float32(x[0]) {
			l = int32(k)
		}
	}
	return l
}

func (s *Server) homeCC(m uproto.CommonCommand) {
	if s.ctrl != nil {
		_ = s.ctrl.send(uproto.TypeCommonCommand, &m)
	}
}

// homeMap: one of the outdoor maps with houses.
func homeMap(world int32) bool { return world >= homeWorldFirst && world <= homeWorldLast }

// homeOpen is HomeWorldManager::HomeWorldIsOpen; a map that is no home map is.
func (s *Server) homeOpen(world int32) bool {
	if !homeMap(world) {
		return true
	}
	h := &s.homes
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.open[world]
}

// homeLua is the script function HomeInfo(house): state, value, known.
func (s *Server) homeLua(world, house int32) (int32, int32, bool) {
	c, h := s.homeConf(), &s.homes
	h.mu.Lock()
	defer h.mu.Unlock()
	hi, ok := h.houses[world][house]
	if !ok || c == nil {
		return 0, 0, false
	}
	return int32(hi.Statu), c.signs[house][1], true
}

// ---- commands of the client ----

func (s *Server) handleHomeCmd(p *Player, name string, data []byte) bool {
	r := &skillR{b: data, off: 2}
	var act func()
	switch name {
	case "enter_home":
		owner := r.i64()
		act = func() {
			if s.centralLine() || !s.plainWorld(s.world.snap(p).WorldTid) {
				s.errMsg(p, 3)
				return
			}
			s.homeCC(uproto.CommonCommand{Cmd: homeToEnter, P1_64: p.RoleID, P2_64: owner})
		}
	case "home_auction":
		m := &uproto.HomeAuction{Roleid: p.RoleID, WorldId: r.i32(), HouseId: r.i32(), Price: r.i32(), ItemId: homeCoin, ItemLocation: s.homeCoinPlace(p)}
		act = func() {
			s.homePay(p, "a bid for a house", uproto.TypeHomeAuction, func(v uproto.VitalRoleData) encoder { m.Vdata = v; return m })
		}
	case "home_normal_house_buy":
		m := &uproto.GIndoorBuy{Roleid: p.RoleID, HomeType: r.i32(), WorldId: r.i32()}
		act = func() {
			s.homePay(p, "a home", uproto.TypeGIndoorBuy, func(v uproto.VitalRoleData) encoder { m.Vdata = v; return m })
		}
	case "home_maintain_money_change":
		m := &uproto.GHomeMaintainMoneyChange{Roleid: p.RoleID, Money: r.i32()}
		act = func() {
			s.homePay(p, "the upkeep of a home", uproto.TypeGHomeMaintainMoneyChange, func(v uproto.VitalRoleData) encoder { m.Vdata = v; return m })
		}
	case "home_get_maid":
		tid := r.i32()
		act = func() { s.homeGetMaid(p, tid) }
	case "home_active_maid":
		tid := r.i32()
		act = func() { s.homeCC(uproto.CommonCommand{Cmd: homeToMaid, P1_64: int64(tid), P2_64: p.RoleID}) }
	case "home_cancel_bid":
		world, house := r.i32(), r.i32()
		act = func() {
			s.homeCC(uproto.CommonCommand{Cmd: homeToBid, P1_64: p.RoleID, P2_64: int64(world), P1: house})
		}
	case "home_get_house_info":
		m := &uproto.GHouseInfoGet{Roleid: p.RoleID, WorldId: r.i32(), HouseId: r.i32()}
		act = func() { s.homeAsk(uproto.TypeGHouseInfoGet, m) }
	case "home_get_all_house_info":
		act = func() { s.homeAsk(uproto.TypeGHouseInfoGet, &uproto.GHouseInfoGet{Roleid: p.RoleID, IsGetAll: 1}) }
	case "home_inventory_query":
		act = func() { s.homeCC(uproto.CommonCommand{Cmd: homeToFree, P1_64: p.RoleID}) }
	case "home_normal_landmark_active":
		act = func() { s.homeCC(uproto.CommonCommand{Cmd: homeToLandmark, P1_64: p.RoleID}) }
	case "home_owner_get_all_gift":
		act = func() { s.homeCC(uproto.CommonCommand{Cmd: homeToGifts, P1_64: p.RoleID}) }
	case "buy_furniture":
		typ, n := r.i32(), r.i32()
		var l []uproto.FurnitureInfo
		var views []int32
		for ; n > 0 && !r.bad; n-- {
			l = append(l, uproto.FurnitureInfo{Index: -1, Dir: r.i32(), X: r.i32(), Z: r.i32(), Statu: r.i32(), Tid: r.i32()})
			views = append(views, r.i32())
		}
		act = func() { s.homeBuyFurniture(p, typ, l, views) }
	case "put_furniture":
		m := &uproto.HomeFurniturePut{Roleid: p.RoleID}
		for n := r.i32(); n > 0 && !r.bad; n-- {
			m.FurnitureInfoVector = append(m.FurnitureInfoVector, uproto.FurnitureInfo{Index: r.i32(), Dir: r.i32(), X: r.i32(), Z: r.i32(), Statu: r.i32(), Tid: r.i32()})
		}
		act = func() {
			if !s.homeAsk(uproto.TypeHomeFurniturePut, m) {
				s.errMsg(p, 3)
			}
		}
	case "furniture_upgrade":
		f := uproto.FurnitureInfo{Index: -1, Dir: r.i32(), X: r.i32(), Z: r.i32(), Statu: r.i32(), Tid: r.i32()}
		conf, view, was := r.i32(), r.i32(), r.i32()
		act = func() { s.homeUpgrade(p, f, conf, view, was) }
	case "home_begin_decoration":
		act = func() { s.homeDecorate(p, false) }
	case "home_kickout_vistor":
		act = func() { s.homeDecorate(p, true) }
	case "home_end_decoration":
		act = func() { s.homeDecorEnd(p) }
	case "home_interaction":
		furn, seat, _ := r.i32(), r.i32(), r.i64()
		act = func() { s.homeSit(p, furn, seat) }
	case "home_interaction_end":
		act = func() { s.homeSitEnd(p) }
	case "home_indoor_update":
		kind := r.i32()
		act = func() { s.homeRestyle(p, kind) }
	default:
		return false
	}
	if r.bad || r.off != len(data) {
		s.invError(p)
		return true
	}
	s.count("home." + name)
	act()
	return true
}

func (s *Server) homeAsk(typ uint32, m encoder) bool {
	return s.ctrl != nil && s.ctrl.send(typ, m) == nil
}

// homePay sends a request the DB takes something for.
func (s *Server) homePay(p *Player, what string, typ uint32, msg func(uproto.VitalRoleData) encoder) {
	if s.ctrl == nil || !s.syncStart(p, what, &syncHold{cash: true}, func(v uproto.VitalRoleData) error { return s.ctrl.send(typ, msg(v)) }) {
		s.count("home.not_sent")
		s.errMsg(p, errHomeWait)
	}
}

func (s *Server) homeCoinPlace(p *Player) int32 { return s.homePlace(p, homeCoin) }

// homePlace is PlayerImpl::GetLocation: the backpack of an item.
func (s *Server) homePlace(p *Player, tid int32) int32 {
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	loc, _, _, _ := b.findItem(tid)
	return int32(loc)
}

func (s *Server) homeGetMaid(p *Player, tid int32) {
	c := s.homeConf()
	if c == nil {
		return
	}
	m, ok := c.maids[tid]
	if !ok {
		return
	}
	q := &uproto.GHomeMaidGet{Roleid: p.RoleID, Tid: tid, UnlockLpReq: m.level}
	switch m.buy {
	case 0:
		q.HomeCoin = m.cost
	case 1:
		q.Cash = m.cost
	case 2:
		q.Price = m.cost
	default:
		s.errMsg(p, 3)
		return
	}
	s.homePay(p, "a maid", uproto.TypeGHomeMaidGet, func(v uproto.VitalRoleData) encoder { q.Vdata = v; return q })
}

// homeBuyFurniture is PlayerImpl::BuyFurniture: the price of the whole cart.
func (s *Server) homeBuyFurniture(p *Player, typ int32, l []uproto.FurnitureInfo, views []int32) {
	c := s.homeConf()
	if c == nil {
		return
	}
	m := &uproto.HomeFurnitureBuy{Roleid: p.RoleID, FurnitureInfoVector: l, Type: typ, PreviewIdVector: views}
	for _, f := range l {
		t := c.furn[f.Tid]
		if t == nil || t.buy == 4 { // not for sale
			s.count("home.no_furniture")
			return
		}
		switch t.buy {
		case 0:
			m.HomeCoin += t.cost
		case 1:
			m.Cash += t.cost
		case 2:
			m.Price += t.cost
		case 3:
			for _, x := range t.mixture {
				if x[0] <= 0 || x[1] <= 0 {
					continue
				}
				if k := slices.IndexFunc(m.Mixtures, func(o uproto.FurnitureMixture) bool { return o.Tid == x[0] }); k >= 0 {
					m.Mixtures[k].Number += x[1]
				} else {
					m.Mixtures = append(m.Mixtures, uproto.FurnitureMixture{Tid: x[0], ItemLocation: s.homePlace(p, x[0]), Number: x[1]})
				}
			}
			m.HomeCoin += t.coins
		}
	}
	s.homePay(p, "furniture", uproto.TypeHomeFurnitureBuy, func(v uproto.VitalRoleData) encoder { m.Vdata = v; return m })
}

// homeUpgrade is PlayerImpl::FurnitureUpgrade: the furniture was becomes f. The
// table has the four stages of a piece: {tid, for each stage it can come from
// two materials {item, count}}.
func (s *Server) homeUpgrade(p *Player, f uproto.FurnitureInfo, conf, view, was int32) {
	c := s.homeConf()
	inst, h := s.homeOf(p.RoleID)
	if inst == nil || c == nil {
		s.errMsg(p, 3)
		return
	}
	st := s.instSt()
	st.mu.Lock()
	old, ok := h.furn[was]
	st.mu.Unlock()
	u, known := c.upgrades[conf]
	from, to := -1, -1
	for k := range u {
		if u[k][0] != 0 && u[k][0] == old.Tid {
			from = k
		}
		if u[k][0] != 0 && u[k][0] == f.Tid {
			to = k
		}
	}
	if !ok || !known || from < 0 || to < 0 {
		s.count("home.upgrade_refused")
		s.errMsg(p, 3)
		return
	}
	need := u[to][1+4*from:][:4]
	if need[1] < 0 || need[3] < 0 {
		s.errMsg(p, 3)
		return
	}
	m := &uproto.HomeFurnitureUpgrade{Roleid: p.RoleID, FurnitureInfo: f, PreviewId: view, Preindex: was,
		FirstLocation: s.homePlace(p, need[0]), SecondLocation: s.homePlace(p, need[2]),
		FirstMaterialId: need[0], FirstMaterialCount: need[1], SecondMaterialId: need[2], SecondMaterialCount: need[3]}
	s.homePay(p, "a better piece of furniture", uproto.TypeHomeFurnitureUpgrade, func(v uproto.VitalRoleData) encoder { m.Vdata = v; return m })
}

// ---- answers of ctrl ----

func houseEntry(w *pktW, h *uproto.HouseInfo) {
	w.i32(h.Id).i32(int32(h.Statu)).i64(h.OwnerId).i32(int32(len(h.OwnerName))).raw(h.OwnerName).u8(h.VipLevel).i32(h.AuctionOverTime).i32(h.Price)
}

// homeSigns is the packet with the houses of an outdoor map; nil: not known.
func (h *homeSys) homeSigns(world int32) *pktW {
	h.mu.Lock()
	defer h.mu.Unlock()
	var ids []int32
	for id := range h.houses[world] {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	w := newPkt(s2cHouseList).u8(uint8(len(ids)))
	for _, id := range ids {
		x := h.houses[world][id]
		houseEntry(w, &x)
	}
	return w
}

func (h *homeSys) keep(world int32, l ...uproto.HouseInfo) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.houses == nil {
		h.houses = map[int32]map[int32]uproto.HouseInfo{}
	}
	if h.houses[world] == nil {
		h.houses[world] = map[int32]uproto.HouseInfo{}
	}
	for _, x := range l {
		if x.Id >= 0 && x.Id < homeHouses {
			h.houses[world][x.Id] = x
		}
	}
}

// homeShowSigns is HomeWorldManager::SendHouseInfo, to one or to the whole map.
func (s *Server) homeShowSigns(world int32, to ...*Player) {
	if !homeMap(world) {
		return
	}
	w := s.homes.homeSigns(world)
	if w == nil {
		return
	}
	if len(to) == 0 {
		to = s.world.all()
	}
	for _, p := range to {
		if s.world.snap(p).WorldTid == world {
			s.invSend(p, w)
		}
	}
}

func furnitureOut(w *pktW, f uproto.FurnitureInfo) *pktW {
	return w.i32(f.Index).i32(f.Dir).i32(f.X).i32(f.Z).i32(f.Statu).i32(f.Tid)
}

// onHomeCtrl decodes the protocols of ctrl about homes (server.go).
func (s *Server) onHomeCtrl(typ uint32, payload []byte) bool {
	r := gnet.NewReader(payload)
	bad := func(ret int32) bool { return ret != 0 && ret != homeRetLater }
	switch typ {
	case uproto.TypeSyncHouseInfo:
		var m uproto.SyncHouseInfo
		if m.Decode(r) == nil && len(m.WorldIdAndSize) >= 4 {
			world := gnet.NewReader(m.WorldIdAndSize).I32()
			s.homes.keep(world, m.HouseInfoVector...)
			s.homeShowSigns(world)
		}
	case uproto.TypeHomeAuctionRe:
		var m uproto.HomeAuctionRe
		if m.Decode(r) != nil {
			return true
		}
		ret := int32(0xfd)
		switch m.Retcode {
		case 0:
			ret = 0
			m.Info.VipLevel = uint8(m.Vip)
			s.homes.keep(m.WorldId, m.Info)
		case 0x1e6:
			ret = 0x10f
		case 0x1e2:
			ret = 0x110
		case homeRetLater:
			ret = 0x111
		}
		if p := s.world.Get(m.Roleid); p != nil {
			w := newPkt(s2cHomeAuction).i32(ret).i32(m.WorldId)
			houseEntry(w, &m.Info)
			s.invSend(p, w)
		}
	case uproto.TypeHomeFurnitureBuyRe:
		var m uproto.HomeFurnitureBuyRe
		if m.Decode(r) != nil {
			return true
		}
		p := s.world.Get(m.Roleid)
		if m.Retcode != 0 {
			if bad(m.Retcode) && p != nil {
				s.errMsg(p, errHomeAction)
			}
			return true
		}
		s.homeFurnitureCame(m.Roleid, m.FurnitureInfoVector)
		if p != nil {
			w := newPkt(s2cBuyFurniture).i32(m.Type).i32(int32(len(m.FurnitureInfoVector)))
			for i, f := range m.FurnitureInfoVector {
				view := int32(-1)
				if i < len(m.PreviewIdVector) {
					view = m.PreviewIdVector[i]
				}
				furnitureOut(w, f).i32(view)
			}
			s.invSend(p, w)
		}
	case uproto.TypeHomeFurniturePutRe:
		var m uproto.HomeFurniturePutRe
		if m.Decode(r) != nil {
			return true
		}
		p := s.world.Get(m.Roleid)
		if m.Retcode != 0 {
			if bad(m.Retcode) && p != nil {
				s.errMsg(p, errHomeAction)
			}
			return true
		}
		s.homeFurnitureCame(m.Roleid, m.FurnitureInfoVector)
		if p != nil {
			w := newPkt(s2cPutFurniture).i32(int32(len(m.FurnitureInfoVector)))
			for _, f := range m.FurnitureInfoVector {
				furnitureOut(w, f)
			}
			s.invSend(p, w)
		}
	case uproto.TypeHomeFurnitureUpgradeRe:
		var m uproto.HomeFurnitureUpgradeRe
		if m.Decode(r) != nil {
			return true
		}
		p := s.world.Get(m.Roleid)
		if m.Retcode != 0 {
			if bad(m.Retcode) && p != nil {
				s.errMsg(p, errHomeAction)
			}
			return true
		}
		s.homeFurnitureGone(m.Roleid, m.DeleteId)
		s.homeFurnitureCame(m.Roleid, []uproto.FurnitureInfo{m.FurnitureInfo})
		if p != nil {
			s.invSend(p, furnitureOut(newPkt(s2cFurnitureChange), m.FurnitureInfo).i32(m.PreviewId).i32(m.DeleteId))
		}
	case uproto.TypeSyncFurnitureInfo:
		var m uproto.SyncFurnitureInfo
		if m.Decode(r) == nil {
			s.homeFurnitureCame(m.Roleid, m.FurnitureInfoVector)
			if inst, h := s.homeOf(m.Roleid); inst != nil && h.owner == m.Roleid {
				if p := s.world.Get(m.Roleid); p != nil {
					s.homeInside(p, inst)
				}
			}
		}
	case uproto.TypeGHomeMaidGetRe:
		var m uproto.GHomeMaidGetRe
		if m.Decode(r) != nil {
			return true
		}
		p := s.world.Get(m.Roleid)
		if m.Retcode != 0 {
			if p != nil && m.Retcode != homeRetLater {
				code := int32(errHomeMaid)
				switch m.Retcode {
				case 0x1f1:
					code = errHomeMaidLock
				case 0x1ee:
					code = errHomeMaidHave
				}
				s.errMsg(p, code)
			}
			return true
		}
		for _, x := range m.MaidInfoVector {
			s.homeMaidCame(m.Roleid, x)
			if p != nil {
				s.invSend(p, newPkt(s2cHomeMaid).i32(x.Index).i32(x.Tid))
			}
		}
	case uproto.TypeGHomeMaintainMoneyChangeRe:
		var m uproto.GHomeMaintainMoneyChangeRe
		if m.Decode(r) == nil {
			if p := s.world.Get(m.Roleid); p != nil {
				s.invSend(p, newPkt(s2cHomeMoney).u8(uint8(b2i(m.Retcode == 0))).i32(m.Money))
			}
		}
	case uproto.TypeGHouseInfoGetRe:
		var m uproto.GHouseInfoGetRe
		if m.Decode(r) == nil && m.Retcode == 0 {
			if p := s.world.Get(m.Roleid); p != nil {
				s.homeHouses(p, &m)
			}
		}
	case uproto.TypeGIndoorBuyRe:
		var m uproto.GIndoorBuyRe
		if m.Decode(r) == nil {
			s.homeBought(&m)
		}
	case uproto.TypeGIndoorUpdateRe:
		var m uproto.GIndoorUpdateRe
		if m.Decode(r) == nil {
			if m.Result == 0 {
				s.homeRestyled(m.Roleid)
			}
			if p := s.world.Get(m.Roleid); p != nil {
				s.invSend(p, newPkt(s2cHomeIndoor).i32(int32(b2i(m.Result != 0))*0xfe))
			}
		}
	case uproto.TypeGNormalHouseBuyRe:
	default:
		return false
	}
	s.count("ctrl." + homeCtrlNames[typ])
	return true
}

var homeCtrlNames = map[uint32]string{
	uproto.TypeSyncHouseInfo: "SyncHouseInfo", uproto.TypeHomeAuctionRe: "HomeAuction_Re", uproto.TypeHomeFurnitureBuyRe: "HomeFurnitureBuy_Re",
	uproto.TypeHomeFurniturePutRe: "HomeFurniturePut_Re", uproto.TypeHomeFurnitureUpgradeRe: "HomeFurnitureUpgrade_Re", uproto.TypeSyncFurnitureInfo: "SyncFurnitureInfo",
	uproto.TypeGHomeMaidGetRe: "GHomeMaidGet_Re", uproto.TypeGHomeMaintainMoneyChangeRe: "GHomeMaintainMoneyChange_Re", uproto.TypeGHouseInfoGetRe: "GHouseInfoGet_Re",
	uproto.TypeGIndoorBuyRe: "GIndoorBuy_Re", uproto.TypeGIndoorUpdateRe: "GIndoorUpdate_Re", uproto.TypeGNormalHouseBuyRe: "GNormalHouseBuy_Re",
}

// homeHouses: get_house_info_re for one house, get_all_house_info_re for the
// houses one can bid for on all maps.
func (s *Server) homeHouses(p *Player, m *uproto.GHouseInfoGetRe) {
	n := min(int(m.Size), len(m.WorldId), len(m.HouseId), len(m.HouseStatu), len(m.Price), len(m.OwnerName), len(m.Tid), len(m.HouseType), len(m.OwnerId), len(m.AuctionOverTime))
	put := func(w *pktW, i int) {
		w.i32(m.WorldId[i]).i32(m.HouseId[i]).i32(m.HouseStatu[i]).i32(m.Price[i]).i32(int32(len(m.OwnerName[i]))).raw(m.OwnerName[i]).
			i32(m.AuctionOverTime[i]).u32(m.Tid[i]).i32(m.HouseType[i]).i64(m.OwnerId[i])
	}
	if m.IsGetAll == 0 {
		if n > 0 {
			w := newPkt(s2cHouseInfo)
			put(w, 0)
			s.invSend(p, w)
		}
		return
	}
	w := newPkt(s2cHouseInfos).i32(int32(n))
	for i := range n {
		put(w, i)
	}
	s.invSend(p, w)
}

// onHomeCommon: CommonCommand of ctrl about homes; false: not about them.
func (s *Server) onHomeCommon(m *uproto.CommonCommand) bool {
	p := s.world.Get(m.P1_64)
	tell := func(w *pktW) {
		if p != nil {
			s.invSend(p, w)
		}
	}
	fail := func(code int32) {
		if p != nil {
			s.errMsg(p, code)
		}
	}
	switch m.Cmd {
	case homeFromStatus:
		s.homeStatus(m.P1_64, uint32(m.P2_64), m.P2)
	case homeFromEnter:
		log.Printf("gogs: role %d may not enter the home of role %d: %d", m.P1_64, m.P2_64, m.P1)
		if m.P1 == 0 {
			fail(errHomeAccess)
		} else {
			fail(errHomeEnter)
		}
	case homeFromBid:
		if ret := int32(m.P2_64); ret != homeRetLater {
			tell(newPkt(s2cHomeCancelBid).i32(int32(b2i(ret != 0)) << 8).i32(m.P1).i32(m.P2))
		}
	case homeFromDecor:
		s.homeDecorated(m.P1_64, m.P1, m.P2)
	case homeFromHouse:
		s.homeHost(m.Data)
	case homeFromMaid:
		switch m.P2 {
		case 0:
			s.homeMaidOn(m.P1_64, m.P1)
			tell(newPkt(s2cHomeActiveMaid).i32(m.P1).i32(int32(m.P2_64)))
		case homeRetLater:
		default:
			fail(errHomeActive)
		}
	case homeFromFree:
		if r := gnet.NewReader(m.Data); r.I32() == homeWorldLast-homeWorldFirst+1 {
			if n := r.I32(); r.Err() == nil {
				tell(newPkt(s2cHomeFree).i32(n))
			}
		}
	case homeFromOpen:
		s.homeOpened(m)
	case homeFromSign:
		s.homeSay(homeSaySign, (&skillW{}).i32(int32(len(m.Data))).raw(m.Data).i32(int32(m.P2_64)).i32(m.P1).i32(m.P2))
	case homeFromStyle:
		s.homeSay(homeSayStyle, (&skillW{}).i32(int32(m.P1_64)).i32(int32(m.P2_64)).i32(m.P1).i32(int32(len(m.Data))).raw(m.Data))
	case homeFromDebug:
		if m.P2_64 != 0 {
			fail(3)
		}
	case homeFromMark:
		tell(newPkt(s2cHomeLandmark).i32(m.P1))
	case homeFromLivable:
		if m.P2 != 0 {
			s.homeLivable(m.P1_64, float32(m.P1))
		} else if p != nil {
			s.homeRole(p, func(i *roleData) { i.Livable = float32(m.P1) })
		}
	case homeFromHasMaid:
		if p != nil {
			s.homeRole(p, func(i *roleData) { i.IsHaveMaid = 1 })
		}
	case homeFromName:
		s.homeRename(m.P1_64, m.Data)
	case homeFromMines:
		s.homeMines(m.P1_64, int32(m.P2_64))
	case homeFromGifts:
		if p != nil && int32(m.P2_64)+m.P1+m.P2 > 0 {
			tell(newPkt(s2cHomeGifts).i32(0))
			go s.homeGifts(p, [3]int32{m.P2, m.P1, int32(m.P2_64)})
		}
	default:
		return false
	}
	return true
}

func (s *Server) homeRole(p *Player, f func(*roleData)) {
	s.world.mu.Lock()
	defer s.world.mu.Unlock()
	if p.info != nil {
		f(p.info)
	}
}

// homeHost is SyncHostHouseInfo: his own house, for the client.
func (s *Server) homeHost(data []byte) {
	r := gnet.NewReader(data)
	role := r.I64()
	world, house, tid, state, at := r.I32(), r.I32(), r.I32(), r.I32(), r.I32()
	livable, upkeep, style, gift, comfort := r.F32(), r.I32(), r.I32(), r.U8(), r.I32()
	p := s.world.Get(role)
	if p == nil || r.Err() != nil {
		return
	}
	maid := uint8(0)
	s.homeRole(p, func(i *roleData) {
		i.IsHomeFrozen = uint8(b2i(upkeep == 1 || state == 0))
		maid = i.IsHaveMaid
	})
	s.invSend(p, newPkt(s2cHostHome).i32(world).i32(house).i32(tid).i32(state).i32(at).f32bits(livable).i32(upkeep).i32(style).u8(maid).u8(gift).i32(comfort))
}

// homeOpened: which outdoor maps are open; P1: a new one, for the chat.
func (s *Server) homeOpened(m *uproto.CommonCommand) {
	r := gnet.NewReader(m.Data)
	open := map[int32]bool{}
	last := int32(0)
	for n := r.I32(); n > 0 && r.Err() == nil; n-- {
		last = r.I32()
		open[last] = true
	}
	if r.Err() != nil {
		return
	}
	s.homes.mu.Lock()
	s.homes.open = open
	s.homes.mu.Unlock()
	if m.P1 != 0 && last != 0 {
		s.homeSay(homeSayOpen, (&skillW{}).i32(last))
	}
}

// homeSay is a chat line of the whole server the clients put together.
func (s *Server) homeSay(kind int64, data *skillW) {
	if s.ctrl != nil {
		_ = s.ctrl.send(uproto.TypeChatBroadCast, &uproto.ChatBroadCast{Channel: homeChat, SrcRoleid: kind, Data: data.b})
	}
}

// homeBought: GIndoorBuy_Re carries the role in 32 bits.
func (s *Server) homeBought(m *uproto.GIndoorBuyRe) {
	for _, p := range s.world.all() {
		if int32(p.RoleID) == m.Roleid {
			s.invSend(p, newPkt(s2cHomeBuy).i32(int32(b2i(m.Retcode != 0))*0xfe).i32(m.Tid))
			return
		}
	}
}

// homeGifts is DeliverVisitAward: what the visitors left for the owner, n of
// each of the three kinds.
func (s *Server) homeGifts(p *Player, n [3]int32) {
	c := s.homeConf()
	if c == nil {
		return
	}
	var l [][2]int32
	for t := len(n) - 1; t >= 0; t-- {
		for _, it := range c.visit.owner[t] {
			if it[0] > 0 && it[1] > 0 && n[t] > 0 {
				l = append(l, [2]int32{it[0], it[1] * n[t]})
			}
		}
	}
	if len(l) == 0 {
		return
	}
	w := (&skillW{}).u8(growAwardItem).i32(int32(len(l)))
	for _, it := range l {
		w.i32(it[0]).i32(it[1])
	}
	log.Printf("gogs: role %d gets the gifts of the visitors: %v", p.RoleID, l)
	s.growCall(p, "gifts of the visitors", growStep{kind: 1, data: w.b})
}
