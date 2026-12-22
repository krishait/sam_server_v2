package gogs

import (
	"encoding/binary"
	"log"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// equip.go (2026-12-09): putting on equipment and the player's properties.
//
// gs: C2S swap_item (16) with location1 != location2 must be the equip
// backpack (1) and the equipment (3), either order, else ErrorCommand(3).
// PlayerImpl::CmdEquipItem(inv, eq): CheckStateForEquipItem (dead and some
// special states) else error 0x16; indexes in range else ErrorCommand(3);
// the backpack slot must hold an item and its equip_mask must have bit eq,
// else error 0x29; DoEquipItem (requirements of level, profession and
// gender, CheckCandDoEquipTransfer, TransferEnhanceAndGem, the swap,
// RefreshEquipment) else 0x29; bind on equip. Then swap_item(1, 3, inv, eq,
// cur effect), self_item_info (3, eq) and (1, inv), CalcEquipmentInfo +
// equipment_info_changed (crc, id, effect, equipment[0] tid) around the
// player, self_item_info (3, eq) again when bound, self_get_property(true);
// both slots are unlocked. Taking equipment off is the same command with an
// empty backpack slot, which gs refuses (0x29).
//
// The item and property code of gs runs in skillhost (items.cpp: the gs
// item system from the gs image on a gs ActiveImpl per player), so the
// equipment gives exactly the properties it gives in gs:
//   ADD_PLAYER tail: u8 female, u16 n, n equipment items
//   0x0C equip {i64 role, u16 inv, u16 eq, item} -> 0x8B {i64 role, u16 inv,
//        u16 eq, i32 ret, u8 bound, u16 crc, item equipped, item unequipped}
//   0x0D get properties {i64 role} -> 0x8C {i64 role, u16 crc, 364 bytes
//        extend_prop _cur_prop}; also sent after ADD_PLAYER and an equip.
//   item: i32 tid, location, index, count, mall, max, i64 guid, i32 proc,
//        expire, client size, u32 length, data (GDB::itemdata).
// Without skillhost (or without its item system, ret -1) gogs swaps by
// itself after the equip_mask check, and the equipment gives no properties.

const (
	errEquipState = 0x16 // CheckStateForEquipItem
	errEquipItem  = 0x29 // empty slot, wrong slot, requirements

	s2cSelfExtProp     = 37 // self_get_ext_property (PlayerDispatcher::self_get_property)
	s2cEquipInfoChange = 89 // equipment_info_changed

	equipReplyWait = 5 * time.Second
)

type equipReq struct {
	inv, eq  uint16
	item     *invItem // backpack item sent to skillhost
	old      *invItem // equipment item then
	deadline time.Time
}

type equipState struct {
	mu      sync.Mutex
	pending map[int64]*equipReq
	diff    map[int64]bool   // next self_get_property: diff tip
	crc     map[int64]uint16 // player_info equipCRC
}

func (s *Server) equipSt() *equipState {
	s.equipOnce.Do(func() {
		s.equip = &equipState{pending: map[int64]*equipReq{}, diff: map[int64]bool{}, crc: map[int64]uint16{}}
	})
	return s.equip
}

func (s *Server) errMsg(p *Player, code int32) {
	s.invSend(p, newPkt(s2cErrorMessage).i32(code).u8(0))
}

// putSkillItem writes an item for skillhost.
func putSkillItem(w *skillW, it *invItem, idx int) {
	if it == nil {
		w.i32(0).i32(0).i32(int32(idx)).i32(0).i32(0).i32(0).i64(0).i32(0).i32(0).i32(0).u32(0)
		return
	}
	cs := int32(len(it.data))
	if it.raw {
		cs = it.clientSize
	}
	w.i32(it.tid).i32(it.location).i32(int32(idx)).i32(int32(it.count)).i32(int32(it.mall)).i32(int32(it.pile)).
		i64(it.guid).i32(it.proc).i32(it.expire).i32(cs).u32(uint32(len(it.data))).raw(it.data)
}

// getSkillItem reads an item from skillhost (MakeItemEntry; nil = empty).
func (s *Server) getSkillItem(r *skillR) *invItem {
	ri := uproto.RoleItem{Id: r.i32(), Location: r.i32(), Pos: r.i32(), TotalCount: r.i32(), MallCount: r.i32(),
		MaxCount: r.i32(), Guid: r.i64(), Proctype: r.i32(), ExpireDate: r.i32(), ClientSize: r.i32()}
	ri.Data = append([]byte(nil), r.bytes(int(r.u32()))...)
	if r.bad || ri.Id <= 0 {
		return nil
	}
	return s.makeItem(&ri)
}

// equipTail is the ADD_PLAYER tail: gender and the equipment.
func (s *Server) equipTail(p *Player, w *skillW) {
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	female := uint8(0)
	if p.Gender == 1 { // ActiveObject::IsFemale
		female = 1
	}
	v := b.inv[invEquipment]
	w.u8(female).u16(uint16(v.used()))
	for i, it := range v.slots {
		if it != nil {
			putSkillItem(w, it, i)
		}
	}
}

// equipMask is EQUIPMENT_ESSENCE equip_mask (Item equip_mask); 0 = not equipment.
func (s *Server) equipMask(tid int32) uint32 {
	t := s.tmpl(tid)
	el := s.elements()
	if t == nil || el == nil || t.dt != s.bags.dtEq {
		return 0
	}
	r, err := el.Get(t.dt, uint32(tid))
	if err != nil || len(r.Raw) < 16 {
		return 0
	}
	return binary.LittleEndian.Uint32(r.Raw[12:])
}

// equipSwap is swap_item between the equip backpack and the equipment.
func (s *Server) equipSwap(p *Player, loc1, loc2 uint8, i1, i2 uint16) {
	inv, eq := i1, i2
	if loc1 == invEquipment {
		inv, eq = i2, i1
	}
	unlock := func() {
		s.unlockSlot(p, invEquipBack, inv)
		s.unlockSlot(p, invEquipment, eq)
	}
	if !(loc1 == invEquipBack && loc2 == invEquipment) && !(loc1 == invEquipment && loc2 == invEquipBack) {
		s.invError(p)
		s.unlockSlot(p, loc1, i1)
		s.unlockSlot(p, loc2, i2)
		return
	}
	if s.combat != nil {
		if a, ok := s.combat.actor(p.RoleID); ok && a.dead {
			s.errMsg(p, errEquipState)
			unlock()
			return
		}
	}
	b := s.bagOf(p)
	b.mu.Lock()
	if int(inv) >= b.inv[invEquipBack].size() || int(eq) >= b.inv[invEquipment].size() {
		b.mu.Unlock()
		s.invError(p)
		unlock()
		return
	}
	item, old := b.inv[invEquipBack].item(int(inv)), b.inv[invEquipment].item(int(eq))
	if item == nil || s.equipMask(item.tid)&(1<<eq) == 0 {
		b.mu.Unlock()
		s.errMsg(p, errEquipItem)
		unlock()
		s.count("inv.equip_refused")
		return
	}
	st := s.equipSt()
	st.mu.Lock()
	if r := st.pending[p.RoleID]; r != nil && time.Now().Before(r.deadline) {
		st.mu.Unlock()
		b.mu.Unlock()
		s.errMsg(p, errEquipItem)
		unlock()
		return
	}
	if s.combat == nil || !s.combat.link.up() {
		st.mu.Unlock()
		s.equipLocal(p, b, inv, eq)
		b.mu.Unlock()
		unlock()
		return
	}
	st.pending[p.RoleID] = &equipReq{inv: inv, eq: eq, item: item, old: old, deadline: time.Now().Add(equipReplyWait)}
	st.mu.Unlock()
	w := (&skillW{}).i64(p.RoleID).u16(inv).u16(eq)
	putSkillItem(w, item, int(inv))
	b.mu.Unlock()
	s.combat.link.send(0x0C, w)
	time.AfterFunc(equipReplyWait, func() {
		st.mu.Lock()
		r := st.pending[p.RoleID]
		late := r != nil && r.inv == inv && r.eq == eq && !time.Now().Before(r.deadline)
		if late {
			delete(st.pending, p.RoleID)
		}
		st.mu.Unlock()
		if late {
			log.Printf("gogs: role %d: no equip answer from skillhost", p.RoleID)
			s.errMsg(p, errEquipItem)
			unlock()
		}
	})
}

// equipLocal swaps without skillhost (no properties) (b locked).
func (s *Server) equipLocal(p *Player, b *playerBag, inv, eq uint16) {
	bp, e := b.inv[invEquipBack], b.inv[invEquipment]
	bp.slots[inv], e.slots[eq] = e.slots[eq], bp.slots[inv]
	b.dirty = true
	s.equipSent(p, b, inv, eq)
	var weapon uint32
	if w := e.item(0); w != nil {
		weapon = uint32(w.tid)
	}
	st := s.equipSt()
	st.mu.Lock()
	st.crc[p.RoleID]++
	crc := st.crc[p.RoleID]
	st.mu.Unlock()
	info := newPkt(s2cEquipInfoChange).u16(crc).i64(p.RoleID).u8(b.effect).u32(weapon)
	s.invSend(p, info)
	for _, o := range s.world.watchers(p) {
		s.invSend(o, info)
	}
	s.count("inv.equip_local")
}

// equipSent sends what CmdEquipItem sends before CalcEquipmentInfo (b locked).
func (s *Server) equipSent(p *Player, b *playerBag, inv, eq uint16) {
	s.invSend(p, newPkt(s2cSwapItem).u8(invEquipBack).u8(invEquipment).u16(inv).u16(eq).u8(b.effect))
	s.sendItemInfo(p, b, invEquipment, int(eq))
	s.sendItemInfo(p, b, invEquipBack, int(inv))
}

// onEquipped is the 0x8B answer of skillhost.
func (s *Server) onEquipped(r *skillR) {
	role, inv, eq := r.i64(), r.u16(), r.u16()
	ret, bound, crc := r.i32(), r.u8() != 0, r.u16()
	equipped := s.getSkillItem(r)
	unequipped := s.getSkillItem(r)
	if r.bad {
		return
	}
	st := s.equipSt()
	st.mu.Lock()
	req := st.pending[role]
	if req == nil || req.inv != inv || req.eq != eq {
		st.mu.Unlock()
		return // timed out (already unlocked)
	}
	delete(st.pending, role)
	st.mu.Unlock()
	p := s.world.Get(role)
	if p == nil {
		return
	}
	unlock := func() {
		s.unlockSlot(p, invEquipBack, inv)
		s.unlockSlot(p, invEquipment, eq)
	}
	b := s.bagOf(p)
	b.mu.Lock()
	switch {
	case ret == -1: // skillhost without the gs item system
		if b.inv[invEquipBack].item(int(inv)) == req.item && b.inv[invEquipment].item(int(eq)) == req.old {
			s.equipLocal(p, b, inv, eq)
		} else {
			s.errMsg(p, errEquipItem)
		}
		b.mu.Unlock()
		unlock()
		return
	case ret != 0:
		b.mu.Unlock()
		s.errMsg(p, ret)
		unlock()
		s.count("inv.equip_refused")
		return
	}
	if b.inv[invEquipBack].item(int(inv)) != req.item || b.inv[invEquipment].item(int(eq)) != req.old || equipped == nil {
		// the bag changed meanwhile: skillhost has the new equipment, so
		// give it the bag's again
		b.mu.Unlock()
		s.errMsg(p, errEquipItem)
		unlock()
		log.Printf("gogs: role %d: bag changed during equip, equipment sent to skillhost again", role)
		s.combat.addPlayer(p)
		return
	}
	b.inv[invEquipment].slots[eq] = equipped
	b.inv[invEquipBack].slots[inv] = unequipped
	b.dirty = true
	s.equipSent(p, b, inv, eq)
	var weapon uint32
	if w := b.inv[invEquipment].item(0); w != nil {
		weapon = uint32(w.tid)
	}
	st.mu.Lock()
	st.crc[role] = crc
	st.diff[role] = true // PlayerGetProperty(true) follows (0x8C)
	st.mu.Unlock()
	info := newPkt(s2cEquipInfoChange).u16(crc).i64(role).u8(b.effect).u32(weapon)
	s.invSend(p, info)
	for _, o := range s.world.watchers(p) {
		s.invSend(o, info)
	}
	if bound {
		s.sendItemInfo(p, b, invEquipment, int(eq))
	}
	b.mu.Unlock()
	unlock()
	s.count("inv.equip")
	s.growSoon(p) // growth_role.go: RefreshFightValue
}

func (r *skillR) u16() uint16 {
	if !r.need(2) {
		return 0
	}
	r.off += 2
	return binary.LittleEndian.Uint16(r.b[r.off-2:])
}

// onProps is the 0x8C event: self_get_property to the player.
func (s *Server) onProps(r *skillR) {
	role, crc := r.i64(), r.u16()
	cur := r.bytes(364)
	if r.bad {
		return
	}
	st := s.equipSt()
	st.mu.Lock()
	diff := st.diff[role]
	delete(st.diff, role)
	st.crc[role] = crc
	st.mu.Unlock()
	p := s.world.Get(role)
	if p == nil {
		return
	}
	s.invSend(p, extPropPacket(s.mountProps(p, cur), diff)) // mount_speed.go
}

// extPropPacket is PlayerDispatcher::self_get_property(diff) for extend_prop
// _cur_prop: what of it gs writes, in its order.
func extPropPacket(cur []byte, diff bool) *pktW {
	w := newPkt(s2cSelfExtProp)
	d := uint8(0)
	if diff {
		d = 1
	}
	w.u8(d)
	for _, f := range [][2]int{{0x0, 4}, {0x4, 4}, {0xc, 4}, {0x10, 8}, {0x18, 8}, {0x28, 8}, {0x30, 20}, {0x44, 20},
		{0x58, 4}, {0x5c, 60}, {0x98, 60}, {0xd8, 0x124 - 0xd8}, {0x134, 0x160 - 0x134}} {
		w.raw(cur[f[0] : f[0]+f[1]])
	}
	return w
}

// selfGetProperty is C2S self_get_property (33): PlayerGetProperty(true).
func (s *Server) selfGetProperty(p *Player) {
	if s.combat == nil || !s.combat.link.up() {
		return
	}
	if _, ok := s.combat.actor(p.RoleID); !ok {
		return
	}
	st := s.equipSt()
	st.mu.Lock()
	st.diff[p.RoleID] = true
	st.mu.Unlock()
	s.combat.link.send(0x0D, (&skillW{}).i64(p.RoleID))
}

func (s *Server) equipLeave(roleID int64) {
	st := s.equipSt()
	st.mu.Lock()
	delete(st.pending, roleID)
	delete(st.diff, roleID)
	delete(st.crc, roleID)
	st.mu.Unlock()
}
