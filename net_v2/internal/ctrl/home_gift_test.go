package ctrl

import (
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/uproto"
)

func waitHomeCC(t *testing.T, ds *dualStack, cmd int32, owner int64) uproto.CommonCommand {
	t.Helper()
	fr := waitProtoMatching(t, ds.line, uproto.TypeCommonCommand, func(b []byte) bool {
		var c uproto.CommonCommand
		return decodeProto(b, &c) == nil && c.Cmd == cmd && c.P1_64 == owner
	})
	var cc uproto.CommonCommand
	_ = decodeProto(fr.payload, &cc)
	return cc
}

func waitHomeGift(t *testing.T, m *HouseManager, k houseKey, key, want int32) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		m.mu.Lock()
		hi := m.houses[k]
		m.mu.Unlock()
		if homeGift(&hi, key) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("gift[%d] = %d, want %d (%v)", key, homeGift(&hi, key), want, hi.GiftbagInfoMap)
		}
		time.Sleep(30 * time.Millisecond)
	}
}

// homeGiftSteps: CommonCommand 13 (inventory), 16..19 (gift bags, mines)
// and 14 (debug) on the owned house k (store limit 10, mine limit 5).
func homeGiftSteps(t *testing.T, ds *dualStack, owner int64, k houseKey) {
	m := ds.ctrl.ext.house
	send := func(c uproto.CommonCommand) {
		if err := ds.line.pc.SendProto(uproto.TypeCommonCommand, &c); err != nil {
			t.Fatal(err)
		}
	}

	// livable top 17: livable 42 -> {owner, 42, home type, cfg tid, world}
	ds.ctrl.homeUpdateLivable(k, 42, 1)
	if it, ok := homeTopItem(ds, owner); !ok || it.Value != 42 || it.Value2 != 1 || it.Show2 != int64(k.world) {
		t.Fatalf("livable top item %+v %v", it, ok)
	}

	// inventory: {6, free normal houses of the open world 55}
	m.mu.Lock()
	free := m.freeNormalCount()
	m.mu.Unlock()
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeInventory, P1_64: owner})
	cc := waitHomeCC(t, ds, commonCmdHomeInventoryRe, owner)
	if len(cc.Data) != 8 || binary.BigEndian.Uint32(cc.Data) != 6 || int32(binary.BigEndian.Uint32(cc.Data[4:])) != free || free <= 0 {
		t.Fatalf("inventory CC = %+v (free %d)", cc, free)
	}

	// gift bags: 3 middle, 4 high, then 5 low is over the store limit 10
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeGiftUpdate, P1_64: owner, P1: 1, P2: 3})
	waitHomeGift(t, m, k, 1, 3)
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeGiftUpdate, P1_64: owner, P1: 2, P2: 4})
	waitHomeGift(t, m, k, 2, 4)
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeGiftUpdate, P1_64: owner, P1: 0, P2: 5})
	time.Sleep(200 * time.Millisecond)
	waitHomeGift(t, m, k, 0, 0)

	// obtain all: CommonCommand 22 {owner, high 4, middle 3, low 0}
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeGiftObtain, P1_64: owner})
	cc = waitHomeCC(t, ds, commonCmdHomeGiftObtainRe, owner)
	if cc.P2_64 != 4 || cc.P1 != 3 || cc.P2 != 0 {
		t.Fatalf("obtain all CC = %+v", cc)
	}
	waitHomeGift(t, m, k, 1, 0)
	waitHomeGift(t, m, k, 2, 0)
	waitUntil(t, "house unlocked after obtain", func() bool { // reply goes out before the unlock
		m.mu.Lock()
		defer m.mu.Unlock()
		return !m.hx().locked[k]
	})

	// mines: +4 (limit 5), +3 refused, gather 3 then 2 more refused (4 grown)
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeMineUpdate, P1_64: owner, P1: 4})
	waitHomeGift(t, m, k, 3, 4)
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeMineUpdate, P1_64: owner, P1: 3})
	time.Sleep(200 * time.Millisecond) // each command runs in its own goroutine: keep the order
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeMineGather, P1_64: owner, P2_64: 777, P1: 3})
	waitHomeGift(t, m, k, 4, 3)
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeMineGather, P1_64: owner, P2_64: 777, P1: 2})
	time.Sleep(200 * time.Millisecond)
	waitHomeGift(t, m, k, 3, 4)
	waitHomeGift(t, m, k, 4, 3)

	// debug 1: livable 77 into DB + cache; debug for a role without house -> -1
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeDebug, P1_64: owner, P1: 77, P2: 1})
	deadline := time.Now().Add(3 * time.Second)
	for {
		m.mu.Lock()
		hi, locked := m.houses[k], m.hx().locked[k]
		m.mu.Unlock()
		if hi.LivableValue == 77 && !locked {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("debug livable: %+v locked %v", hi.LivableValue, locked)
		}
		time.Sleep(30 * time.Millisecond)
	}
	send(uproto.CommonCommand{Cmd: commonCmdG2CHomeDebug, P1_64: 123456, P2: 0})
	cc = waitHomeCC(t, ds, commonCmdHomeDebugRe, 123456)
	if cc.P2_64 != -1 {
		t.Fatalf("debug without house CC = %+v", cc)
	}
}

// homeLandmarkSteps: after the takeback the role (home instance -1/-1/1)
// gets a free normal house again (statu 1); a second try is refused (486).
func homeLandmarkSteps(t *testing.T, ds *dualStack, owner int64) {
	m := ds.ctrl.ext.house
	if it, ok := homeTopItem(ds, owner); ok {
		t.Fatalf("livable top keeps a taken back house: %+v", it)
	}
	_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdG2CHomeLandmark, P1_64: owner})
	cc := waitHomeCC(t, ds, commonCmdHomeLandmarkRe, owner)
	if cc.P1 != 0 {
		t.Fatalf("landmark active CC = %+v", cc)
	}
	m.mu.Lock()
	k, ok := m.auctionIndex(owner)
	hi := m.houses[k]
	m.mu.Unlock()
	if !ok || hi.Statu != homeStatuAuction || hi.OwnerId != owner || k.id <= homeConfigMaxSpecial {
		t.Fatalf("landmark house %v %+v", k, hi)
	}
	_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdG2CHomeLandmark, P1_64: owner})
	cc = waitHomeCC(t, ds, commonCmdHomeLandmarkRe, owner)
	if cc.P1 != homeRetForbid {
		t.Fatalf("second landmark active CC = %+v", cc)
	}
}

func homeTopItem(ds *dualStack, owner int64) (uproto.TopItem, bool) {
	t := ds.ctrl.tops
	t.mu.Lock()
	defer t.mu.Unlock()
	if tbl := t.intimeTables[homeLivableTopID]; tbl != nil {
		for _, it := range tbl.Items {
			if it.Roleid == owner {
				return it, true
			}
		}
	}
	return uproto.TopItem{}, false
}
