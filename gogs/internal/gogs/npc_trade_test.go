package gogs

import (
	"encoding/binary"
	"testing"

	"samnet/internal/uproto"
)

func pktID(pkt []byte) uint16 {
	return binary.LittleEndian.Uint16(pkt)
}

func findPkt(sent [][]byte, id uint16) [][]byte {
	var out [][]byte
	for _, p := range sent {
		if len(p) >= 2 && pktID(p) == id {
			out = append(out, p)
		}
	}
	return out
}

func sellBatchContent(loc uint32, entries [][3]uint32) []byte {
	b := make([]byte, 0, 8+12*len(entries))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(entries)))
	b = binary.LittleEndian.AppendUint32(b, loc)
	for _, e := range entries {
		b = binary.LittleEndian.AppendUint32(b, e[0]) // tid
		b = binary.LittleEndian.AppendUint32(b, e[1]) // idx
		b = binary.LittleEndian.AppendUint32(b, e[2]) // count
	}
	return b
}

func buyBackContent(tid int32, idx, count uint32) []byte {
	b := make([]byte, 0, 12)
	b = binary.LittleEndian.AppendUint32(b, uint32(tid))
	b = binary.LittleEndian.AppendUint32(b, idx)
	b = binary.LittleEndian.AppendUint32(b, count)
	return b
}

func serviceServePkt(typ int32, content []byte) []byte {
	b := make([]byte, 0, 10+len(content))
	b = binary.LittleEndian.AppendUint16(b, 7)
	b = binary.LittleEndian.AppendUint32(b, uint32(typ))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(content)))
	b = append(b, content...)
	return b
}

func TestItemToMoney(t *testing.T) {
	tmpls := map[int32]*itemTmpl{
		100: {pile: 99, proc: 0, price: 25},
		101: {pile: 99, proc: procNoSell, price: 50},
		102: {pile: 99, proc: 0, price: 100},
	}
	s, sent := invTestServer(t, tmpls)
	s.bags.elOK = true
	p := invPlayer(s, 7001, uproto.RoleBag{
		NormalCapacity:  48,
		EquipCapacity:   48,
		ServantCapacity: 48,
		Money:           100,
		NormalBackpack: []uproto.RoleItem{
			{Id: 100, Pos: 0, TotalCount: 10, MaxCount: 99},
			{Id: 101, Pos: 1, TotalCount: 5, MaxCount: 99, Proctype: procNoSell},
			{Id: 102, Pos: 2, TotalCount: 1, MaxCount: 99},
		},
	})
	s.world.markReady(p)

	// Verify item_to_money is NOT intercepted by handleGrowCmd even when s.growth == nil.
	if s.handleGrowCmd(p, "item_to_money", nil) {
		t.Fatal("handleGrowCmd must not intercept item_to_money")
	}

	// Wrong packet length -> ErrorCommand(3).
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: c2s(31, uint8(invNormal))})
	errs := findPkt(*sent, s2cErrorMessage)
	if len(errs) != 1 || int32(binary.LittleEndian.Uint32(errs[0][2:])) != errInvCommand {
		t.Fatalf("bad length error: got %v, want error %d", errs, errInvCommand)
	}

	// Partial sell: 4x item 100 from slot 0 (price 25 -> 100 money).
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: c2s(31, uint8(invNormal), uint16(0), int32(100), int32(4))})
	b := s.bagOf(p)
	b.mu.Lock()
	if b.money != 200 || !b.dirty {
		t.Fatalf("after partial sell: money=%d dirty=%v", b.money, b.dirty)
	}
	if it := b.inv[invNormal].item(0); it == nil || it.count != 6 {
		t.Fatalf("after partial sell: slot 0 = %+v, want count 6", it)
	}
	if len(b.buyback) != 0 {
		t.Fatalf("direct item_to_money must not populate buyback: len=%d", len(b.buyback))
	}
	b.mu.Unlock()

	drops := findPkt(*sent, s2cDropItem)
	if len(drops) != 1 || drops[0][2] != invNormal || binary.LittleEndian.Uint16(drops[0][3:]) != 0 ||
		binary.LittleEndian.Uint16(drops[0][5:]) != 4 || int32(binary.LittleEndian.Uint32(drops[0][7:])) != 100 ||
		drops[0][11] != dropTypeSell {
		t.Fatalf("unexpected drop pkt: %x", drops)
	}
	sells := findPkt(*sent, s2cItemToMoney)
	if len(sells) != 1 || int32(binary.LittleEndian.Uint32(sells[0][2:])) != 100 ||
		binary.LittleEndian.Uint32(sells[0][6:]) != 4 || int64(binary.LittleEndian.Uint64(sells[0][10:])) != 100 {
		t.Fatalf("unexpected item_to_money pkt: %x", sells)
	}
	if len(findPkt(*sent, s2cUnlockSlot)) != 1 {
		t.Fatalf("expected unlock_inventory_slot after sell")
	}
	if len(findPkt(*sent, s2cObtainBuyBackItem)) != 0 {
		t.Fatalf("direct sell must not send obtain_buyback_item")
	}

	// Full sell of remaining 6x item 100 clears slot 0.
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: c2s(31, uint8(invNormal), uint16(0), int32(100), int32(6))})
	b.mu.Lock()
	if b.money != 350 || b.inv[invNormal].item(0) != nil {
		t.Fatalf("after full sell: money=%d slot0=%+v", b.money, b.inv[invNormal].item(0))
	}
	b.mu.Unlock()

	// procNoSell refuses sale, leaves item/money intact, still unlocks slot.
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: c2s(31, uint8(invNormal), uint16(1), int32(101), int32(1))})
	b.mu.Lock()
	if b.money != 350 || b.inv[invNormal].item(1) == nil || b.inv[invNormal].item(1).count != 5 {
		t.Fatalf("NoSell item changed: money=%d slot1=%+v", b.money, b.inv[invNormal].item(1))
	}
	b.mu.Unlock()
	if len(findPkt(*sent, s2cItemToMoney)) != 0 || len(findPkt(*sent, s2cUnlockSlot)) != 1 {
		t.Fatalf("NoSell packets wrong: sells=%d unlocks=%d", len(findPkt(*sent, s2cItemToMoney)), len(findPkt(*sent, s2cUnlockSlot)))
	}

	// Money capacity overflow -> error_message(0x14), leaves item intact, still unlocks slot.
	b.mu.Lock()
	b.money = moneyCapacity - 10
	b.mu.Unlock()
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: c2s(31, uint8(invNormal), uint16(2), int32(102), int32(1))})
	errs = findPkt(*sent, s2cErrorMessage)
	if len(errs) != 1 || int32(binary.LittleEndian.Uint32(errs[0][2:])) != errMoneyFull {
		t.Fatalf("overflow error: got %x, want %d", errs, errMoneyFull)
	}
	b.mu.Lock()
	if b.money != moneyCapacity-10 || b.inv[invNormal].item(2) == nil {
		t.Fatalf("overflow mutated state: money=%d slot2=%+v", b.money, b.inv[invNormal].item(2))
	}
	b.mu.Unlock()
	if len(findPkt(*sent, s2cUnlockSlot)) != 1 {
		t.Fatalf("expected unlock_inventory_slot on overflow")
	}
}

func TestNPCPurchaseAndBuyBack(t *testing.T) {
	tmpls := map[int32]*itemTmpl{
		200: {pile: 99, proc: 0, price: 30},
		201: {pile: 99, proc: 0, price: 40},
		202: {pile: 1, proc: 0, price: 10, dt: 51}, // equipment -> invEquipBack
	}
	s, sent := invTestServer(t, tmpls)
	s.bags.elOK = true
	p := invPlayer(s, 7002, uproto.RoleBag{
		NormalCapacity:  48,
		EquipCapacity:   48,
		ServantCapacity: 48,
		Money:           500,
		NormalBackpack: []uproto.RoleItem{
			{Id: 200, Pos: 0, TotalCount: 2, MaxCount: 99},
			{Id: 201, Pos: 1, TotalCount: 3, MaxCount: 99},
		},
	})
	s.world.markReady(p)

	// Greeted NPC within 10 m of player (0, 0, 0 in world 2).
	ts := s.taskSt()
	ts.mu.Lock()
	ts.providers = map[int64]npcProvider{
		p.RoleID: {id: 999, tid: 123, world: 2, x: 1, y: 0, z: 1},
	}
	ts.mu.Unlock()

	// Legacy vendor service 1 -> error_message(0x182).
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: serviceServePkt(serviceVendor, nil)})
	errs := findPkt(*sent, s2cErrorMessage)
	if len(errs) != 1 || int32(binary.LittleEndian.Uint32(errs[0][2:])) != errServiceRefused {
		t.Fatalf("vendor service error: got %x, want 0x%x", errs, errServiceRefused)
	}

	// Purchase service 2: sell 2 items in one batch.
	*sent = nil
	batch := sellBatchContent(invNormal, [][3]uint32{{200, 0, 2}, {201, 1, 3}})
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: serviceServePkt(servicePurchase, batch)})

	b := s.bagOf(p)
	b.mu.Lock()
	if b.money != 500+60+120 {
		t.Fatalf("after batch sell: money=%d, want 680", b.money)
	}
	if len(b.buyback) != 2 {
		t.Fatalf("after batch sell: buyback len=%d, want 2", len(b.buyback))
	}
	b.mu.Unlock()

	if len(findPkt(*sent, s2cUnlockSlot)) != 2 {
		t.Fatalf("expected 2 unlocks, got %d", len(findPkt(*sent, s2cUnlockSlot)))
	}
	if len(findPkt(*sent, s2cDropItem)) != 2 || len(findPkt(*sent, s2cItemToMoney)) != 2 {
		t.Fatalf("expected 2 drop + 2 item_to_money packets")
	}
	obtBB := findPkt(*sent, s2cObtainBuyBackItem)
	if len(obtBB) != 2 {
		t.Fatalf("expected 2 obtain_buyback_item packets, got %d", len(obtBB))
	}
	if int32(binary.LittleEndian.Uint32(obtBB[0][2:])) != 200 || binary.LittleEndian.Uint16(obtBB[0][10:]) != 2 || binary.LittleEndian.Uint16(obtBB[0][12:]) != 0 {
		t.Fatalf("bad obtain_buyback_item[0]: %x", obtBB[0])
	}
	if int32(binary.LittleEndian.Uint32(obtBB[1][2:])) != 201 || binary.LittleEndian.Uint16(obtBB[1][10:]) != 3 || binary.LittleEndian.Uint16(obtBB[1][12:]) != 1 {
		t.Fatalf("bad obtain_buyback_item[1]: %x", obtBB[1])
	}

	// Buyback error checks.
	// Wrong tid -> 0x0f.
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: serviceServePkt(serviceBuyBack, buyBackContent(999, 0, 2))})
	if errs = findPkt(*sent, s2cErrorMessage); len(errs) != 1 || int32(binary.LittleEndian.Uint32(errs[0][2:])) != errBuyBackBadItem {
		t.Fatalf("wrong tid: got %x, want 0x%x", errs, errBuyBackBadItem)
	}
	// Wrong count -> 0x03.
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: serviceServePkt(serviceBuyBack, buyBackContent(200, 0, 1))})
	if errs = findPkt(*sent, s2cErrorMessage); len(errs) != 1 || int32(binary.LittleEndian.Uint32(errs[0][2:])) != errBuyBackBadCount {
		t.Fatalf("wrong count: got %x, want 0x%x", errs, errBuyBackBadCount)
	}
	// Insufficient money -> 0x04.
	b.mu.Lock()
	b.money = 10
	b.mu.Unlock()
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: serviceServePkt(serviceBuyBack, buyBackContent(200, 0, 2))})
	if errs = findPkt(*sent, s2cErrorMessage); len(errs) != 1 || int32(binary.LittleEndian.Uint32(errs[0][2:])) != errBuyBackMoney {
		t.Fatalf("no money: got %x, want 0x%x", errs, errBuyBackMoney)
	}
	// Bag full -> 0x12.
	b.mu.Lock()
	b.money = 680
	for i := 0; i < b.inv[invNormal].size(); i++ {
		b.inv[invNormal].slots[i] = &invItem{tid: 200, count: 1, pile: 99}
	}
	b.mu.Unlock()
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: serviceServePkt(serviceBuyBack, buyBackContent(200, 0, 2))})
	if errs = findPkt(*sent, s2cErrorMessage); len(errs) != 1 || int32(binary.LittleEndian.Uint32(errs[0][2:])) != errBuyBackBagFull {
		t.Fatalf("bag full: got %x, want 0x%x", errs, errBuyBackBagFull)
	}

	// Clear bag and buy back slot 0 (2x item 200, cost 60).
	b.mu.Lock()
	for i := 0; i < b.inv[invNormal].size(); i++ {
		b.inv[invNormal].slots[i] = nil
	}
	b.mu.Unlock()
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: serviceServePkt(serviceBuyBack, buyBackContent(200, 0, 2))})

	b.mu.Lock()
	if b.money != 620 {
		t.Fatalf("after buyback: money=%d, want 620", b.money)
	}
	if len(b.buyback) != 1 || b.buyback[0].tid != 201 {
		t.Fatalf("after buyback RemoveWithOrder: buyback=%+v, want [201]", b.buyback)
	}
	if got := b.inv[invNormal].item(0); got == nil || got.tid != 200 || got.count != 2 {
		t.Fatalf("after buyback: bag slot 0 = %+v, want 200x2", got)
	}
	b.mu.Unlock()

	spend := findPkt(*sent, s2cSpendMoney)
	if len(spend) != 1 || int64(binary.LittleEndian.Uint64(spend[0][2:])) != 60 {
		t.Fatalf("bad spend_money pkt: %x", spend)
	}
	obt := findPkt(*sent, s2cObtainItem)
	if len(obt) != 1 || int32(binary.LittleEndian.Uint32(obt[0][2:])) != 200 || binary.LittleEndian.Uint16(obt[0][10:]) != 2 {
		t.Fatalf("bad obtain_item pkt: %x", obt)
	}
	decBB := findPkt(*sent, s2cDecBuyBackItem)
	if len(decBB) != 1 || int32(binary.LittleEndian.Uint32(decBB[0][2:])) != 200 ||
		binary.LittleEndian.Uint16(decBB[0][6:]) != 2 || binary.LittleEndian.Uint16(decBB[0][8:]) != 0 {
		t.Fatalf("bad dec_buyback_item pkt: %x", decBB)
	}

	// Eviction: fill normal bag with 12 equipment items in equip backpack and sell them all.
	// Buyback already has 1 item (201), so selling 12 more must evict 201 at slot 0.
	b.mu.Lock()
	var entries [][3]uint32
	for i := 0; i < buyBackSize; i++ {
		b.inv[invEquipBack].slots[i] = &invItem{tid: 202, count: 1, pile: 1}
		entries = append(entries, [3]uint32{202, uint32(i), 1})
	}
	b.mu.Unlock()
	*sent = nil
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: serviceServePkt(servicePurchase, sellBatchContent(invEquipBack, entries))})
	b.mu.Lock()
	if len(b.buyback) != buyBackSize {
		t.Fatalf("eviction: buyback len=%d, want %d", len(b.buyback), buyBackSize)
	}
	if b.buyback[0].tid != 202 {
		t.Fatalf("eviction: oldest item not evicted, slot 0 tid=%d", b.buyback[0].tid)
	}
	b.mu.Unlock()
	evict := findPkt(*sent, s2cDecBuyBackItem)
	if len(evict) != 1 || int32(binary.LittleEndian.Uint32(evict[0][2:])) != 201 || binary.LittleEndian.Uint16(evict[0][8:]) != 0 {
		t.Fatalf("expected eviction dec_buyback_item for 201 at slot 0, got %x", evict)
	}
}
