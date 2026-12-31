package gogs

import (
	"encoding/binary"
	"log"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// inventory.go: the role's bags, step 1 of items (2026-12-09). What the
// original gs does (gs DWARF + disassembly):
//
//   - PlayerImpl has 5 Inventory: 0 normal backpack, 1 equipment backpack,
//     2 servant backpack (sizes RoleBag Normal/Equip/ServantCapacity clamped to
//     48..320), 3 equipment (10 slots), 4 temp (size 0, so its DB items are not
//     loaded; buy-back is not sent at all). Item = tid (-1 empty), count,
//     mall count, pile limit, proc type, expire date, guid, content.
//   - Load (MakeItemEntry): template = itemdataman::get_item(tid), the
//     ITEM_COMMON_PROP of the essence (pile_num_max, proc_type, sell_price);
//     count <= 0 or no template -> slot stays empty; count clamped to the pile
//     limit, mall count to 0..count; proc = template proc without 0x18 | DB
//     proc & 0x18 (bind bits), then TrimBindState (0x10 clears 0x8, 0x100 off).
//     Proc 0x20000000 (NeedInit) makes a fresh item: not done here, such items
//     and items without a template are kept as stored instead of dropped.
//   - get_all_data (8, 5 bytes) / get_own_wealth (262): detail flags pick
//     self_inventory_detail_data (76) or self_inventory_data (75) for 0..2 and
//     3; get_all_data also sends 4 (detail), then money 126 {money, capacity
//     2e9}, cash 125 (cash total - used) and bind cash 124 {bind, 0, 0, 0}.
//     Detail content (Inventory::DetailSave): u32 count, per item u32 index,
//     i32 tid, i32 expire, i32 state (Proctype2State: 0x10->1, 0x8->2,
//     0x100->4), u32 count, i16 length, content as stored. The header bytes are
//     the role's effect level, max effect level (RoleDetail) and
//     GetEffectLevel: sum of the equipped enhance levels (essence 1 byte 1) and
//     gem levels (essence 3, GEM_ESSENCE gem_level) against SPECIAL_ID_CONFIG
//     effect_require_enhance/gem_lvl[20], at least the max effect level.
//   - move_item (15) is always refused by gs (ErrorCommand 3 for a backpack,
//     PlayerMoveBackpackItem refuses the rest). swap_item (16, same backpack), move_multi_item
//     (17, cooldown 11, 5 s), sort_backpack (18, cooldown 10, 5 s),
//     get_item_info (20), get_item_info_list (21), get_inventory_data (22),
//     destroy_item (23): Inventory::SwapItem / CmdMoveMultiItem (MoveItem per
//     request) / CmdSortBackpack / PlayerDestroyItem, replies swap_item 71,
//     move_multi_item 72, self_item_info 73, sort_backpack 74,
//     player_drop_item 85 (type 3), unlock_inventory_slot 86, error_message 3.
//   - Save (ConvertToDBItem): location = item type location, index, count,
//     mall, max count = pile limit, guid, proc, expire, client size, content.
//
// Not done yet: equipping (swap between a backpack and the equipment, it
// changes properties), using items, gaining items. Selling and NPC trade are
// in npc_trade.go; expiry sweep is in expireItems below.

const (
	invNormal    = 0
	invEquipBack = 1
	invServant   = 2
	invEquipment = 3
	invTemp      = 4

	invEquipSlots = 10
	invMinSize    = 48
	invMaxSize    = 320
	buyBackSize   = 12
	moneyCapacity = 2000000000

	procNoSell     = 0x01 // Item::NoSell
	procBind1      = 0x08
	procBind2      = 0x10
	procDeathDrop  = 0x80 // Item::IsDropOnDeath
	procNoDestroy  = 0x20
	procNoTrade100 = 0x100
	procNeedInit   = 0x20000000

	errInvCommand = 3    // PlayerController::ErrorCommand(3)
	errMoneyFull  = 0x14 // PlayerImpl::ItemToMoney

	cdSortBackpack = 5 * time.Second // cooldown 10
	cdMoveMulti    = 5 * time.Second // cooldown 11
)

// S2C command ids (gs_spec.json).
const (
	s2cErrorMessage   = 20
	s2cSwapItem       = 71
	s2cMoveMultiItem  = 72
	s2cSelfItemInfo   = 73
	s2cSortBackpack   = 74
	s2cInventory      = 75
	s2cInventoryFull  = 76
	s2cDropItem       = 85
	s2cUnlockSlot     = 86
	s2cBindCash       = 124
	s2cPlayerCash     = 125
	s2cOwnMoney          = 126
	s2cItemToMoney       = 157  // 0x9d
	s2cDecBuyBackItem    = 1191 // 0x4a7
	s2cObtainBuyBackItem = 1192 // 0x4a8
	dropTypeDestroyed    = 3
	dropTypeExpire       = 5
	dropTypeSell         = 0x14
)

// invItem is one occupied slot.
type invItem struct {
	tid        int32
	count      int64
	mall       int64
	pile       int64
	proc       int32
	expire     int32
	guid       int64
	data       []byte
	location   int32 // RoleItem.Location (item type location), kept for the save
	clientSize int32
	raw        bool // not rebuilt (NeedInit / no template): saved back as loaded
}

func (it *invItem) state() int32 { return procState(it.proc) }

// procState is Item::Proctype2State.
func procState(proc int32) int32 {
	var s int32
	if proc&procBind2 != 0 {
		s = 1
	}
	if proc&procBind1 != 0 {
		s |= 2
	}
	if proc&procNoTrade100 != 0 {
		s |= 4
	}
	return s
}

func (it *invItem) noSplit() bool { return it.proc < 0 }

// noPiled is Item::NoPiled (IsProduce is only for equipment, pile 1).
func (it *invItem) noPiled() bool { return it.pile <= 1 || it.proc < 0 || it.count >= it.pile }

func canPileTogether(a, b *invItem) bool {
	return a.tid == b.tid && a.expire == b.expire && a.proc == b.proc
}

func (it *invItem) clone() *invItem {
	c := *it
	c.data = append([]byte(nil), it.data...)
	return &c
}

type inventory struct {
	loc   uint8
	slots []*invItem
}

func (v *inventory) size() int { return len(v.slots) }

func (v *inventory) item(i int) *invItem {
	if i < 0 || i >= len(v.slots) {
		return nil
	}
	return v.slots[i]
}

func (v *inventory) used() int {
	n := 0
	for _, it := range v.slots {
		if it != nil {
			n++
		}
	}
	return n
}

// moveItem is Inventory::MoveItem (split or merge within one inventory).
func (v *inventory) moveItem(src, dst int, amount int64) bool {
	if src < 0 || dst < 0 || src >= len(v.slots) || dst >= len(v.slots) {
		return false
	}
	if src == dst {
		return true
	}
	if amount == 0 {
		return false
	}
	s, d := v.slots[src], v.slots[dst]
	if s == nil || s.count < amount || (s.noSplit() && s.count != amount) {
		return false
	}
	mall := min(s.mall, amount)
	if d == nil {
		n := s.clone()
		n.count, n.mall = amount, mall
		s.count -= amount
		s.mall -= mall
		v.slots[dst] = n
		if s.count == 0 {
			v.slots[src] = nil
		}
		return true
	}
	if d.noPiled() || !canPileTogether(d, s) || d.count+amount > d.pile {
		return false
	}
	d.count += amount
	d.mall += mall
	s.count -= amount
	s.mall -= mall
	if s.count == 0 {
		v.slots[src] = nil
	}
	return true
}

// swapItem is Inventory::SwapItem.
func (v *inventory) swapItem(a, b int) bool {
	if a < 0 || b < 0 || a >= len(v.slots) || b >= len(v.slots) {
		return false
	}
	v.slots[a], v.slots[b] = v.slots[b], v.slots[a]
	return true
}

// playerBag is the role's items while it is on this line.
type playerBag struct {
	mu        sync.Mutex
	inv       [5]*inventory
	buyback   []*invItem // session-only NPC buyback list (max buyBackSize)
	money     int64
	bindCash  int32
	cash      int32 // left: cashTotal - used (cash.go)
	cashTotal int32
	cashAdd   int32 // charged crystals of the account (VIP level)
	cashUsed  int32 // spent here, not yet in p.info
	cashOps   int32
	cashHeld  bool  // the DB is taking cash or bind cash (auction.go): nothing else spends it
	effect      uint8 // RoleDetail.EffectLevel
	maxEff      uint8 // RoleDetail.MaxEffectLevel
	dirty       bool
	saveCounter int32             // RoleBag.DbSaveCounter, monotonically incremented for VitalRoleData & dirty PutRole
	cd          map[int]time.Time // cooldown id -> ready time
}

// itemTmpl is what the bag needs from an item essence.
type itemTmpl struct {
	pile  int64
	proc  int32
	price int32
	qual  int32
	aucLo uint32 // auction_price_min and _max
	aucHi uint32
	dt    int
	gemLv int64 // GEM_ESSENCE gem_level
}

type bagTable struct {
	mu    sync.Mutex
	m     map[int64]*playerBag
	tmpls map[int32]*itemTmpl // nil value = no template
	elOK  bool
	reqE  [20]uint32 // SPECIAL_ID_CONFIG effect_require_enhance_lvl
	reqG  [20]uint32 // effect_require_gem_lvl
	pick  [3]int32   // green, blue, rare_drop_show_time: GetPickUpDelaySec
	dtEq  int        // EQUIPMENT_ESSENCE
	dtGem int        // GEM_ESSENCE
	once  sync.Once
	out   func(p *Player, pkt []byte) // tests: capture what is sent
}

func (s *Server) elements() *gamedata.Elements {
	if s.npcs == nil {
		return nil
	}
	return s.npcs.elems
}

func (s *Server) bagInit() {
	t := &s.bags
	t.once.Do(func() {
		t.tmpls = map[int32]*itemTmpl{}
		el := s.elements()
		if el == nil {
			return
		}
		t.elOK = true
		t.dtEq = el.Schema.DataType("EQUIPMENT_ESSENCE")
		t.dtGem = el.Schema.DataType("GEM_ESSENCE")
		_ = el.Each(el.Schema.DataType("SPECIAL_ID_CONFIG"), func(r *gamedata.Record) bool {
			for i := 0; i < 20; i++ {
				if 488+4*i+4 <= len(r.Raw) {
					t.reqE[i] = binary.LittleEndian.Uint32(r.Raw[488+4*i:])
					t.reqG[i] = binary.LittleEndian.Uint32(r.Raw[408+4*i:])
				}
			}
			for i := range t.pick {
				t.pick[i] = int32(le32(r.Raw, 88+4*i))
			}
			return false // the first record, as the gs data has one
		})
	})
}

// tmpl returns the item template of tid (nil = none).
func (s *Server) tmpl(tid int32) *itemTmpl {
	s.bagInit()
	t := &s.bags
	t.mu.Lock()
	if v, ok := t.tmpls[tid]; ok {
		t.mu.Unlock()
		return v
	}
	t.mu.Unlock()
	var out *itemTmpl
	if el := s.elements(); el != nil && tid > 0 {
		for _, dt := range el.TypesOf(uint32(tid)) {
			st, ok := el.Schema.Structs[el.Schema.DataTypeName(dt)]
			if !ok {
				continue
			}
			off := -1
			for _, f := range st.Fields {
				if f.Type == "ITEM_COMMON_PROP" {
					off = f.Off
				}
			}
			if off < 0 {
				continue
			}
			r, err := el.Get(dt, uint32(tid))
			if err != nil || off+48 > len(r.Raw) {
				continue
			}
			out = &itemTmpl{dt: dt,
				price: int32(binary.LittleEndian.Uint32(r.Raw[off+12:])),
				qual:  int32(binary.LittleEndian.Uint32(r.Raw[off:])),
				aucLo: binary.LittleEndian.Uint32(r.Raw[off+40:]),
				aucHi: binary.LittleEndian.Uint32(r.Raw[off+44:]),
				pile:  int64(int32(binary.LittleEndian.Uint32(r.Raw[off+16:]))),
				proc:  int32(binary.LittleEndian.Uint32(r.Raw[off+24:]))}
			if dt == t.dtGem && len(r.Raw) >= 20 {
				out.gemLv = int64(int32(binary.LittleEndian.Uint32(r.Raw[16:])))
			}
			break
		}
	}
	t.mu.Lock()
	t.tmpls[tid] = out
	t.mu.Unlock()
	return out
}

// makeItem is MakeItemEntry(Item&, GDB::itemdata const&); nil = slot empty.
func (s *Server) makeItem(ri *uproto.RoleItem) *invItem {
	it := &invItem{tid: ri.Id, count: int64(ri.TotalCount), mall: int64(ri.MallCount), pile: int64(ri.MaxCount),
		proc: ri.Proctype, expire: ri.ExpireDate, guid: ri.Guid, data: ri.Data, location: ri.Location, clientSize: ri.ClientSize}
	t := s.tmpl(ri.Id)
	if ri.Proctype&procNeedInit != 0 || t == nil {
		if ri.Id <= 0 || ri.TotalCount <= 0 {
			return nil
		}
		it.raw = true
		return it
	}
	if ri.TotalCount <= 0 {
		return nil
	}
	if it.mall < 0 {
		it.mall = 0
	}
	if it.mall > it.count {
		it.mall = it.count
	}
	it.pile = t.pile
	it.proc = trimBind(t.proc&^(procBind1|procBind2) | ri.Proctype&(procBind1|procBind2))
	if it.count > it.pile && it.pile > 0 {
		it.count = it.pile
		it.mall = min(it.mall, it.count)
	}
	return it
}

// trimBind is Item::TrimBindState.
func trimBind(p int32) int32 {
	if p&procBind2 != 0 {
		p &^= procBind1
	}
	return p &^ procNoTrade100
}

func clampSize(n uint16) int {
	return min(max(int(n), invMinSize), invMaxSize)
}

// bagOf returns the role's bag, built from the GetRole bag the first time.
func (s *Server) bagOf(p *Player) *playerBag {
	t := &s.bags
	t.mu.Lock()
	if t.m == nil {
		t.m = map[int64]*playerBag{}
	}
	if b := t.m[p.RoleID]; b != nil {
		t.mu.Unlock()
		return b
	}
	t.mu.Unlock()
	b := s.loadBag(p)
	t.mu.Lock()
	defer t.mu.Unlock()
	if old := t.m[p.RoleID]; old != nil {
		return old
	}
	if !p.left() {
		t.m[p.RoleID] = b
	}
	return b
}

func (s *Server) loadBag(p *Player) *playerBag {
	b := &playerBag{cd: map[int]time.Time{}}
	var bag *uproto.RoleBag
	if p.info != nil {
		bag = &p.info.Bag
		b.cash, b.cashTotal, b.cashAdd = p.info.CashTotal-p.info.CashUsed, p.info.CashTotal, p.info.CashAdd
		b.effect, b.maxEff = p.info.Detail.EffectLevel, p.info.Detail.MaxEffectLevel
	} else {
		bag = &uproto.RoleBag{}
	}
	b.money = min(bag.Money, moneyCapacity)
	b.bindCash = bag.BindCash
	b.saveCounter = bag.DbSaveCounter
	sizes := [5]int{clampSize(bag.NormalCapacity), clampSize(bag.EquipCapacity), clampSize(bag.ServantCapacity), invEquipSlots, 0}
	lists := [5][]uproto.RoleItem{bag.NormalBackpack, bag.EquipBackpack, bag.ServantBackpack, bag.Equipment, bag.TempBackpack}
	dropped := 0
	for loc := range b.inv {
		v := &inventory{loc: uint8(loc), slots: make([]*invItem, sizes[loc])}
		for i := range lists[loc] {
			ri := &lists[loc][i]
			if ri.Pos < 0 || int(ri.Pos) >= len(v.slots) {
				if loc != invTemp {
					dropped++
				}
				continue
			}
			v.slots[ri.Pos] = s.makeItem(ri)
		}
		b.inv[loc] = v
	}
	if dropped > 0 {
		log.Printf("gogs: role %d: %d items outside the bag sizes (as gs, not loaded)", p.RoleID, dropped)
	}
	return b
}

func (s *Server) invLeave(roleID int64) {
	s.bags.mu.Lock()
	delete(s.bags.m, roleID)
	s.bags.mu.Unlock()
}

// invSave puts the bag into the PutRole value when it changed (mask 0x01);
// temp and buy-back are written back as they were loaded.
func (s *Server) invSave(p *Player, v *roleData) {
	s.bags.mu.Lock()
	b := s.bags.m[p.RoleID]
	s.bags.mu.Unlock()
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if v.CashTotal != b.cashTotal { // a top-up while here (onCashNotify)
		v.CashTotal, v.CashAdd = b.cashTotal, b.cashAdd
	}
	v.CashUsed += b.cashUsed
	v.CashSerial += b.cashOps
	if !b.dirty {
		v.Bag.DbSaveCounter = b.saveCounter
		return
	}
	b.saveCounter++
	b.store(&v.Bag)
	v.Bag.DbSaveCounter = b.saveCounter
	v.DataMask |= 0x01
}

// store puts the bag as it is now over the one from the DB (b.mu held).
func (b *playerBag) store(bag *uproto.RoleBag) {
	bag.Money, bag.BindCash = b.money, b.bindCash
	bag.NormalCapacity, bag.EquipCapacity, bag.ServantCapacity = uint16(b.inv[invNormal].size()), uint16(b.inv[invEquipBack].size()), uint16(b.inv[invServant].size())
	bag.NormalBackpack = b.inv[invNormal].dbItems()
	bag.EquipBackpack = b.inv[invEquipBack].dbItems()
	bag.ServantBackpack = b.inv[invServant].dbItems()
	bag.Equipment = b.inv[invEquipment].dbItems()
}

// dbItems is Inventory::GetDBData + ConvertToDBItem.
func (v *inventory) dbItems() []uproto.RoleItem {
	var out []uproto.RoleItem
	for i, it := range v.slots {
		if it != nil {
			out = append(out, it.dbItem(int32(i)))
		}
	}
	return out
}

func (it *invItem) dbItem(pos int32) uproto.RoleItem {
	ri := uproto.RoleItem{Id: it.tid, Location: it.location, Pos: pos, TotalCount: int32(it.count),
		MallCount: int32(it.mall), MaxCount: int32(it.pile), Data: it.data, Proctype: it.proc,
		ClientSize: int32(len(it.data)), ExpireDate: it.expire, Guid: it.guid}
	if it.raw {
		ri.ClientSize = it.clientSize
	}
	return ri
}

// ---- client data ----

type pktW struct{ b []byte }

func newPkt(id uint16) *pktW     { return &pktW{b: binary.LittleEndian.AppendUint16(nil, id)} }
func (w *pktW) u8(v uint8) *pktW { w.b = append(w.b, v); return w }
func (w *pktW) u16(v uint16) *pktW {
	w.b = binary.LittleEndian.AppendUint16(w.b, v)
	return w
}
func (w *pktW) u32(v uint32) *pktW {
	w.b = binary.LittleEndian.AppendUint32(w.b, v)
	return w
}
func (w *pktW) i32(v int32) *pktW { return w.u32(uint32(v)) }
func (w *pktW) i64(v int64) *pktW {
	w.b = binary.LittleEndian.AppendUint64(w.b, uint64(v))
	return w
}
func (w *pktW) raw(b []byte) *pktW { w.b = append(w.b, b...); return w }

func (s *Server) invSend(p *Player, w *pktW) {
	if s.bags.out != nil {
		s.bags.out(p, w.b)
		return
	}
	s.sendRaw(p, w.b)
	s.count("s2c.inv")
}

// essence returns the data of essence typ in an item content
// (EssenceContainerRep: u16 count, 2 pad; entries {type, size, step, pad, data}).
func essence(data []byte, typ byte) []byte {
	if len(data) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint16(data))
	p := 4
	for i := 0; i < n && p+4 <= len(data); i++ {
		t, sz, step := data[p], int(data[p+1]), int(data[p+2])
		if t == typ {
			if p+4+sz > len(data) {
				return nil
			}
			return data[p+4 : p+4+sz]
		}
		if t > typ {
			return nil
		}
		p += 4 + step
	}
	return nil
}

// effectLevel is PlayerImpl::GetEffectLevel (b locked).
func (s *Server) effectLevel(b *playerBag) uint8 {
	s.bagInit()
	t := &s.bags
	if t.dtEq == 0 { // no game data: thresholds unknown, keep the stored level
		return b.maxEff
	}
	var enh, gem int64
	for _, it := range b.inv[invEquipment].slots {
		if it == nil {
			continue
		}
		tm := s.tmpl(it.tid)
		if tm == nil || tm.dt != t.dtEq || t.dtEq == 0 {
			continue
		}
		if e := essence(it.data, 1); len(e) == 0x50 {
			enh += int64(e[1])
		}
		if g := essence(it.data, 3); len(g) == 0x15 {
			for i := 0; i < int(g[0]) && 1+4*i+4 <= len(g); i++ {
				if gt := s.tmpl(int32(binary.LittleEndian.Uint32(g[1+4*i:]))); gt != nil && gt.dt == t.dtGem {
					gem += gt.gemLv
				}
			}
		}
	}
	i := 0
	for ; i <= 19; i++ {
		if int64(t.reqE[i]) > enh || int64(t.reqG[i]) > gem {
			break
		}
	}
	if int(b.maxEff) > i {
		i = int(b.maxEff)
	}
	return uint8(i)
}

// sendInventory is PlayerGetInventoryData (detail) / PlayerGetInventorySimple (b locked).
func (s *Server) sendInventory(p *Player, b *playerBag, loc int, detail bool) {
	v := b.inv[loc]
	var c []byte
	if detail {
		c = binary.LittleEndian.AppendUint32(c, uint32(v.used()))
		for i, it := range v.slots {
			if it == nil {
				continue
			}
			c = binary.LittleEndian.AppendUint32(c, uint32(i))
			c = binary.LittleEndian.AppendUint32(c, uint32(it.tid))
			c = binary.LittleEndian.AppendUint32(c, uint32(it.expire))
			c = binary.LittleEndian.AppendUint32(c, uint32(it.state()))
			c = binary.LittleEndian.AppendUint32(c, uint32(it.count))
			c = binary.LittleEndian.AppendUint16(c, uint16(len(it.data)))
			c = append(c, it.data...)
		}
	} else {
		for _, it := range v.slots {
			if it == nil {
				c = binary.LittleEndian.AppendUint32(c, 0xffffffff)
				continue
			}
			n := uint32(it.count)
			if loc == invEquipment { // Item::IsActive: equipped and activated
				n |= 0x80000000
			}
			c = binary.LittleEndian.AppendUint32(c, uint32(it.tid))
			c = binary.LittleEndian.AppendUint32(c, uint32(it.expire))
			c = binary.LittleEndian.AppendUint32(c, uint32(it.state()))
			c = binary.LittleEndian.AppendUint32(c, n)
		}
	}
	id := uint16(s2cInventory)
	if detail {
		id = s2cInventoryFull
	}
	s.invSend(p, newPkt(id).u8(uint8(loc)).u16(uint16(v.size())).u8(b.effect).u8(b.maxEff).u8(s.effectLevel(b)).u32(uint32(len(c))).raw(c))
}

// sendItemInfo is PlayerDispatcher::self_item_info (crc 0).
func (s *Server) sendItemInfo(p *Player, b *playerBag, loc, idx int) {
	w := newPkt(s2cSelfItemInfo).u8(uint8(loc)).u16(uint16(idx))
	it := b.inv[loc].item(idx)
	if it == nil {
		w.i32(-1).u8(s.effectLevel(b))
	} else {
		w.i32(it.tid).u8(s.effectLevel(b))
		if it.tid > 0 {
			w.i32(it.expire).i32(it.state()).u32(uint32(it.count)).u16(0).u16(uint16(len(it.data))).raw(it.data)
		}
	}
	s.invSend(p, w)
}

func (s *Server) sendMoney(p *Player, b *playerBag) {
	s.invSend(p, newPkt(s2cOwnMoney).i64(b.money).i64(moneyCapacity))
}

// invAllData is the inventory part of get_all_data (8): bags, then money,
// cash and bind cash (exp and the rest are sent by sendSelf and others).
func (s *Server) invAllData(p *Player, data []byte) {
	if len(data) != 5 {
		return
	}
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	for loc := invNormal; loc <= invServant; loc++ {
		s.sendInventory(p, b, loc, data[2] != 0)
	}
	s.sendInventory(p, b, invEquipment, data[3] != 0)
	s.sendInventory(p, b, invTemp, true)
	s.sendMoney(p, b)
	s.invSend(p, newPkt(s2cPlayerCash).i32(b.cash))
	s.invSend(p, newPkt(s2cBindCash).i32(b.bindCash).i32(0).i32(0).i32(0))
}

func isBackpack(loc uint8) bool { return loc <= invServant }

func (s *Server) invError(p *Player) {
	s.invSend(p, newPkt(s2cErrorMessage).i32(errInvCommand).u8(0))
}

func (s *Server) unlockSlot(p *Player, loc uint8, idx uint16) {
	s.invSend(p, newPkt(s2cUnlockSlot).u8(loc).u16(idx))
}

// coolDown is cd_manager TestCoolDown + SetCoolDown (b locked).
func (b *playerBag) coolDown(id int, d time.Duration) bool {
	now := time.Now()
	if now.Before(b.cd[id]) {
		return false
	}
	b.cd[id] = now.Add(d)
	return true
}

// handleInvCmd takes the inventory commands (raw client bytes, as gs reads them).
func (s *Server) handleInvCmd(p *Player, name string, data []byte) bool {
	u16 := func(o int) uint16 { return binary.LittleEndian.Uint16(data[o:]) }
	switch name {
	case "get_own_wealth": // 262
		if len(data) != 5 {
			s.invError(p)
			return true
		}
		b := s.bagOf(p)
		b.mu.Lock()
		for loc := invNormal; loc <= invServant; loc++ {
			s.sendInventory(p, b, loc, data[2] != 0)
		}
		s.sendInventory(p, b, invEquipment, data[3] != 0)
		s.sendMoney(p, b)
		b.mu.Unlock()
	case "self_get_property": // 33, equip.go
		s.selfGetProperty(p)
	case "get_inventory_data": // 22
		if len(data) != 3 || data[2] > invTemp {
			s.invError(p)
			return true
		}
		b := s.bagOf(p)
		b.mu.Lock()
		s.sendInventory(p, b, int(data[2]), true)
		b.mu.Unlock()
	case "get_item_info": // 20
		if len(data) != 5 {
			s.invError(p)
			return true
		}
		if data[2] > invEquipment {
			return true
		}
		b := s.bagOf(p)
		b.mu.Lock()
		s.sendItemInfo(p, b, int(data[2]), int(u16(3)))
		b.mu.Unlock()
	case "get_item_info_list": // 21
		if len(data) < 4 || len(data) != 4+int(data[3]) {
			s.invError(p)
			return true
		}
		if data[2] > invTemp {
			return true
		}
		b := s.bagOf(p)
		b.mu.Lock()
		for _, idx := range data[4:] {
			if b.inv[data[2]].item(int(idx)) != nil {
				s.sendItemInfo(p, b, int(data[2]), int(idx))
			}
		}
		b.mu.Unlock()
	case "move_item": // 15
		// gs: a wrong size or a backpack location is ErrorCommand(3), and
		// PlayerMoveBackpackItem refuses anything but a backpack, so this
		// command never moves anything (the client splits with move_multi_item).
		s.invError(p)
		s.count("inv.move_refused")
	case "swap_item": // 16
		if len(data) != 8 {
			s.invError(p)
			return true
		}
		loc1, loc2, i1, i2 := data[2], data[3], u16(4), u16(6)
		if loc1 != loc2 {
			s.equipSwap(p, loc1, loc2, i1, i2) // equip.go
			return true
		}
		if !isBackpack(loc1) {
			s.invError(p)
			s.unlockSlot(p, loc1, i1)
			s.unlockSlot(p, loc2, i2)
			return true
		}
		b := s.bagOf(p)
		b.mu.Lock()
		if b.inv[loc1].swapItem(int(i1), int(i2)) {
			b.dirty = true
			s.invSend(p, newPkt(s2cSwapItem).u8(loc1).u8(loc1).u16(i1).u16(i2).u8(b.effect))
			s.count("inv.swap")
		} else {
			s.invError(p)
		}
		b.mu.Unlock()
		s.unlockSlot(p, loc1, i1)
		s.unlockSlot(p, loc1, i2)
	case "move_multi_item": // 17
		if len(data) <= 10 || u16(3) > 399 || u16(3) == 0 || len(data) != 5+6*int(u16(3)) || !isBackpack(data[2]) {
			s.invError(p)
			return true
		}
		b := s.bagOf(p)
		b.mu.Lock()
		defer b.mu.Unlock()
		if !b.coolDown(11, cdMoveMulti) {
			return true
		}
		loc, total := data[2], int(u16(3))
		reqs := append([]byte(nil), data[5:]...)
		v := b.inv[loc]
		ok := 0
		for ; ok < total; ok++ {
			r := reqs[6*ok:]
			src, dst, amount := int(binary.LittleEndian.Uint16(r)), int(binary.LittleEndian.Uint16(r[2:])), int64(binary.LittleEndian.Uint16(r[4:]))
			if v.item(src) == nil || dst >= v.size() || !v.moveItem(src, dst, amount) {
				break
			}
		}
		for i := ok; i < total; i++ {
			reqs[6*i+4], reqs[6*i+5] = 0, 0
		}
		if ok > 0 {
			b.dirty = true
		}
		s.invSend(p, newPkt(s2cMoveMultiItem).u8(loc).u16(uint16(total)).u16(uint16(ok)).raw(reqs))
		s.count("inv.move_multi")
	case "sort_backpack": // 18
		if len(data) <= 8 || u16(3) > 399 || u16(3) == 0 || len(data) != 5+4*int(u16(3)) || !isBackpack(data[2]) {
			s.invError(p)
			return true
		}
		b := s.bagOf(p)
		b.mu.Lock()
		defer b.mu.Unlock()
		if !b.coolDown(10, cdSortBackpack) {
			return true
		}
		loc, total := data[2], int(u16(3))
		reqs := data[5:]
		v := b.inv[loc]
		if slots, ok := sortSlots(v, reqs, total); ok {
			v.slots = slots
			b.dirty = true
			s.invSend(p, newPkt(s2cSortBackpack).u8(loc).u16(uint16(total)).raw(reqs))
			s.count("inv.sort")
		} else {
			s.invSend(p, newPkt(s2cSortBackpack).u8(loc).u16(0).raw(reqs))
			s.count("inv.sort_refused")
		}
	case "destroy_item": // 23
		if len(data) != 9 {
			s.invError(p)
			return true
		}
		loc, idx, tid := data[2], u16(3), int32(binary.LittleEndian.Uint32(data[5:]))
		b := s.bagOf(p)
		b.mu.Lock()
		if isBackpack(loc) {
			v := b.inv[loc]
			if it := v.item(int(idx)); it != nil && it.tid == tid && it.proc&procNoDestroy == 0 {
				v.slots[idx] = nil
				b.dirty = true
				s.invSend(p, newPkt(s2cDropItem).u8(loc).u16(idx).u16(uint16(it.count)).i32(it.tid).u8(dropTypeDestroyed).i64(0))
				s.count("inv.destroy")
				log.Printf("gogs: role %d destroyed item %d x%d (bag %d slot %d)", p.RoleID, it.tid, it.count, loc, idx)
			}
		}
		b.mu.Unlock()
		s.unlockSlot(p, loc, idx)
	case "item_to_money": // 31
		if len(data) != 13 {
			s.invError(p)
			return true
		}
		loc, idx := data[2], u16(3)
		tid := int32(binary.LittleEndian.Uint32(data[5:]))
		count := int64(binary.LittleEndian.Uint32(data[9:]))
		s.itemToMoney(p, loc, idx, tid, count, false)
		s.unlockSlot(p, loc, idx)
	default:
		return false
	}
	return true
}

// sortSlots is CmdSortBackpack: every request moves a whole item to an empty
// slot of a new bag, the rest stay where they are; any clash fails it all.
func sortSlots(v *inventory, reqs []byte, total int) ([]*invItem, bool) {
	out := make([]*invItem, v.size())
	moved := map[int]bool{}
	n := 0
	for i := 0; i < total; i++ {
		src, dst := int(binary.LittleEndian.Uint16(reqs[4*i:])), int(binary.LittleEndian.Uint16(reqs[4*i+2:]))
		if v.item(src) == nil || dst >= v.size() || out[dst] != nil {
			return nil, false
		}
		out[dst] = v.slots[src]
		moved[src] = true
		n++
	}
	for i, it := range v.slots {
		if it == nil || moved[i] {
			continue
		}
		if out[i] != nil {
			return nil, false
		}
		out[i] = it
		n++
	}
	if n != v.used() {
		return nil, false
	}
	return out, true
}

// expireItems removes expired items from the player's bags (normal..servant).
func (s *Server) expireItems(p *Player, now int64) {
	b := s.bagOf(p)
	b.mu.Lock()
	for loc := uint8(invNormal); loc <= invServant; loc++ {
		v := b.inv[loc]
		for idx, it := range v.slots {
			if it != nil && it.expire > 0 && int64(it.expire) <= now {
				v.slots[idx] = nil
				b.dirty = true
				s.invSend(p, newPkt(s2cDropItem).u8(loc).u16(uint16(idx)).u16(uint16(it.count)).i32(it.tid).u8(dropTypeExpire).i64(0))
				s.count("inv.expired")
			}
		}
	}
	b.mu.Unlock()
}
