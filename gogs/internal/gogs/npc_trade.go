package gogs

// npc_trade.go: native item selling (item_to_money) and NPC purchase / buyback
// services (gs disassembly):
//
//   - NPC buying in Sword and Magic uses EXCHANGE_STORE_CONFIG via C2S
//     player_exchange (123), already handled in exchange.go (plus random
//     stores, fast shopping, and midas in shop.go). Legacy vendor_provider /
//     vendor_executor (service 1) has no NPC_SELL_SERVICE records in
//     data_base.bytes, its OnServe returns 1 without granting items or
//     spending money, and PlayerDispatcher::purchase_item calls ASSERT_FAIL.
//     So service 1 answers error_message 0x182 (errServiceRefused).
//   - Direct bag selling from the Unity client sends C2S item_to_money (31)
//     {u8 loc, u16 idx, u32 tid, u32 count} -> PlayerImpl::ItemToMoney
//     (0x496716): checks backpack/slot/tid/count/NoSell (proc & 1), computes
//     price = int64(float32(sell_price)*float32(count)) (clamped to 0 if < 0
//     or > 1e11), checks moneyCapacity (err 0x14), removes items, sends
//     player_drop_item (85, type 0x14), credits money, sends item_to_money
//     (157) {i32 tid, u32 count, i64 money}, then unlocks the slot. Direct
//     bag selling does not populate the buyback list (the Unity client does
//     not register obtain_buyback_item 1192).
//   - NPC purchase_executor (service 2) {u32 count, u32 loc, count x {i32 tid,
//     u32 idx, u32 amount}} validates count/loc/length, unlocks every
//     requested slot first, then runs ItemToMoney for each entry (stopping on
//     the first failure) and records sold items in the 12-slot session buyback
//     list (PlayerImpl + 0x2750 = Inventory(6, 12)), evicting slot 0 with
//     dec_buyback_item (1191) when full and sending obtain_buyback_item (1192)
//     for the newly appended slot.
//   - NPC buy_back_service_executor (service 3) {i32 tid, u32 idx, u32 count}
//     -> PlayerImpl::PlayerBuyBack (0x4a1c5c): checks bounds, target bag free
//     slot (err 0x12), tid match (err 0x0f), exact count match (err 0x03),
//     money >= sell_price * count (err 0x04), deducts money (spend_money 84),
//     pushes item into target bag (obtain_item 77), sends dec_buyback_item
//     (1191), and removes the entry preserving order (RemoveWithOrder).

import (
	"encoding/binary"
)

const (
	serviceVendor   = 1 // vendor_executor (unused in Sword and Magic)
	servicePurchase = 2 // purchase_executor
	serviceBuyBack  = 3 // buy_back_service_executor

	errBuyBackBadCount = 0x03
	errBuyBackMoney    = 0x04
	errBuyBackBadItem  = 0x0f
	errBuyBackBagFull  = 0x12
)

// itemToMoney implements PlayerImpl::ItemToMoney. When recordBuyBack is true
// (NPC purchase service 2), the sold snapshot is pushed into the 12-slot
// session buyback list with obtain_buyback_item / dec_buyback_item updates.
func (s *Server) itemToMoney(p *Player, loc uint8, idx uint16, tid int32, count int64, recordBuyBack bool) bool {
	if !isBackpack(loc) || count <= 0 {
		return false
	}
	// Look up template before locking b.mu to keep lock order s.bags.mu -> b.mu.
	tm := s.tmpl(tid)
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	v := b.inv[loc]
	if int(idx) >= v.size() {
		return false
	}
	it := v.item(int(idx))
	if it == nil || it.tid != tid || it.count < count {
		return false
	}
	if it.proc&procNoSell != 0 {
		return false
	}
	var unitPrice int64
	if tm != nil && tm.price > 0 {
		unitPrice = int64(tm.price)
	}
	f := float32(unitPrice) * float32(count)
	if f < 0 || float64(f) > 1e11 {
		f = 0
	}
	gain := int64(f)
	if gain > 0 {
		if b.money >= moneyCapacity || b.money+gain < b.money || b.money+gain > moneyCapacity {
			s.errorMessage(p, errMoneyFull)
			return false
		}
	}
	var snap *invItem
	if recordBuyBack {
		snap = it.clone()
		snap.count = count
		snap.mall = min(it.mall, count)
	}
	mallDec := min(it.mall, count)
	it.count -= count
	it.mall -= mallDec
	if it.count == 0 {
		v.slots[idx] = nil
	}
	b.dirty = true
	s.invSend(p, newPkt(s2cDropItem).u8(loc).u16(idx).u16(uint16(count)).i32(tid).u8(dropTypeSell).i64(0))
	before := b.money
	if gain > 0 {
		b.money += gain
		if b.money > moneyCapacity {
			b.money = moneyCapacity
		}
	}
	actual := b.money - before
	s.invSend(p, newPkt(s2cItemToMoney).i32(tid).u32(uint32(count)).i64(actual))
	if recordBuyBack && snap != nil {
		if len(b.buyback) >= buyBackSize {
			old := b.buyback[0]
			b.buyback = b.buyback[1:]
			s.invSend(p, newPkt(s2cDecBuyBackItem).i32(old.tid).u16(uint16(old.count)).u16(0))
		}
		b.buyback = append(b.buyback, snap)
		slot := uint16(len(b.buyback) - 1)
		s.invSend(p, newPkt(s2cObtainBuyBackItem).i32(snap.tid).i32(snap.expire).u16(uint16(snap.count)).u16(slot))
	}
	s.count("inv.sell")
	return true
}

// servicePurchase implements NPC purchase_executor (service 2).
func (s *Server) servicePurchase(p *Player, content []byte) {
	if len(content) < 20 {
		s.errorMessage(p, errServiceRefused)
		return
	}
	count := binary.LittleEndian.Uint32(content[0:4])
	loc := uint8(binary.LittleEndian.Uint32(content[4:8]))
	if !isBackpack(loc) || count == 0 || count > 0x7fff {
		s.errorMessage(p, errServiceRefused)
		return
	}
	b := s.bagOf(p)
	b.mu.Lock()
	sz := uint32(b.inv[loc].size())
	b.mu.Unlock()
	if count > sz || len(content) != 8+12*int(count) {
		s.errorMessage(p, errServiceRefused)
		return
	}
	// SendRequest unlocks every requested slot before executing.
	for i := 0; i < int(count); i++ {
		idx := uint16(binary.LittleEndian.Uint32(content[8+12*i+4:]))
		s.unlockSlot(p, loc, idx)
	}
	// OnServe sells entries sequentially, stopping on first failure.
	for i := 0; i < int(count); i++ {
		off := 8 + 12*i
		tid := int32(binary.LittleEndian.Uint32(content[off:]))
		idx := uint16(binary.LittleEndian.Uint32(content[off+4:]))
		amt := int64(binary.LittleEndian.Uint32(content[off+8:]))
		if !s.itemToMoney(p, loc, idx, tid, amt, true) {
			break
		}
	}
	s.count("service.purchase")
}

// serviceBuyBack implements NPC buy_back_service_executor (service 3).
func (s *Server) serviceBuyBack(p *Player, content []byte) {
	if len(content) != 12 {
		s.errorMessage(p, errServiceRefused)
		return
	}
	tid := int32(binary.LittleEndian.Uint32(content[0:4]))
	idx := uint16(binary.LittleEndian.Uint32(content[4:8]))
	count := int64(binary.LittleEndian.Uint32(content[8:12]))
	s.playerBuyBack(p, tid, idx, count)
	s.count("service.buy_back")
}

// playerBuyBack implements PlayerImpl::PlayerBuyBack.
func (s *Server) playerBuyBack(p *Player, tid int32, idx uint16, count int64) {
	// Resolve target bag and template before locking b.mu.
	targetLoc := s.bagLocOf(tid)
	tm := s.tmpl(tid)
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	if int(idx) >= buyBackSize || int(idx) >= len(b.buyback) {
		return
	}
	if b.inv[targetLoc].used() >= b.inv[targetLoc].size() {
		s.errorMessage(p, errBuyBackBagFull)
		return
	}
	it := b.buyback[idx]
	if it == nil || it.tid != tid {
		s.errorMessage(p, errBuyBackBadItem)
		return
	}
	if count <= 0 || it.count != count {
		s.errorMessage(p, errBuyBackBadCount)
		return
	}
	var unitPrice int64
	if tm != nil && tm.price > 0 {
		unitPrice = int64(tm.price)
	}
	cost := unitPrice * count
	if b.money < cost {
		s.errorMessage(p, errBuyBackMoney)
		return
	}
	b.money -= cost
	b.dirty = true
	slot, put := b.inv[targetLoc].push(it.clone())
	if slot < 0 || put != count {
		b.money += cost
		return
	}
	s.invSend(p, newPkt(s2cSpendMoney).i64(cost).u8(0))
	slotItem := b.inv[targetLoc].item(slot)
	bind := uint8(0)
	if slotItem != nil && slotItem.proc&(procBind1|procBind2) != 0 {
		bind = 1
	}
	totalInSlot := uint16(put)
	if slotItem != nil {
		totalInSlot = uint16(slotItem.count)
	}
	s.invSend(p, newPkt(s2cObtainItem).u32(uint32(it.tid)).u32(uint32(it.expire)).
		u16(uint16(put)).u16(totalInSlot).u8(targetLoc).u16(uint16(slot)).u8(bind))
	s.invSend(p, newPkt(s2cDecBuyBackItem).i32(tid).u16(uint16(count)).u16(idx))
	b.buyback = append(b.buyback[:idx], b.buyback[idx+1:]...)
	s.count("inv.buyback")
}
