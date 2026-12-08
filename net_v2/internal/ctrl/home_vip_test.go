package ctrl

import (
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

// TestHomeVipAfterAddCash: a top-up through the Go DB raises the VIP level of
// the owner's house (CtrlVipLevelChange gamedb -> ctrl), the home line gets
// the house, the DB record keeps the level; a locked house answers 0x125.
func TestHomeVipAfterAddCash(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	const owner = int64(650001)
	const world, house = int32(55), int32(30)
	aid := []byte("uid_homevip")
	seedCrossTestPlayer(t, ds.st, aid, owner, "VipOwner", 2)

	m := ds.ctrl.ext.house
	for deadline := time.Now().Add(3 * time.Second); ; { // the load at DB connect creates the worlds
		m.mu.Lock()
		loaded := m.loaded
		m.mu.Unlock()
		if loaded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("houses not loaded at DB connect")
		}
		time.Sleep(20 * time.Millisecond)
	}
	now := int32(time.Now().Unix())
	hk := make([]byte, 8)
	binary.BigEndian.PutUint32(hk[0:], uint32(world))
	binary.BigEndian.PutUint32(hk[4:], uint32(house))
	if err := ds.st.WriteTx(func(tx *store.Tx) error {
		if err := tx.Put("homeinstance", uproto.KeyI64(owner), encodeMsgLocal(&uproto.HomeInstance{WorldId: world, HouseId: house})); err != nil {
			return err
		}
		return tx.Put("house", hk, encodeMsgLocal(&uproto.HouseInfo{Id: house, Statu: homeStatuOwned, OwnerId: owner,
			OwnerName: uproto.EncodeUTF16LE("VipOwner"), VipLevel: 1, LastMaintainTime: now, LastSuccessTime: now,
			GiftbagInfoMap: []uproto.Pair_int32_int32{{Key: 5, Val: now}}}))
	}); err != nil {
		t.Fatal(err)
	}
	if err := ds.ctrl.db.SendProto(uproto.TypeDBTemplRegister, &uproto.DBTemplRegister{
		VipConfig: uproto.VIPConfig{CashAddRequired: []uint32{100, 300, 1000}}}); err != nil {
		t.Fatal(err)
	}
	m.LoadFromDB()
	k := houseKey{world, house}
	m.mu.Lock()
	hi, ok := m.houses[k]
	m.mu.Unlock()
	if !ok || hi.OwnerId != owner {
		t.Fatalf("house not loaded: %+v", hi)
	}
	time.Sleep(100 * time.Millisecond) // DBTemplRegister is a plain protocol

	if err := ds.ctrl.db.SendProto(uproto.TypeAddCash, &uproto.AddCash{Accountid: aid, Roleid: owner, Sn: 1, Cash: 500}); err != nil {
		t.Fatal(err)
	}
	waitProtoMatching(t, ds.line, uproto.TypeSyncHouseInfo, func(b []byte) bool {
		var sh uproto.SyncHouseInfo
		return decodeProto(b, &sh) == nil && len(sh.HouseInfoVector) == 1 &&
			sh.HouseInfoVector[0].Id == house && sh.HouseInfoVector[0].VipLevel == 2
	})
	deadline := time.Now().Add(3 * time.Second)
	for {
		var dbHi uproto.HouseInfo
		_ = ds.st.ReadTx(func(tx *store.Tx) error {
			raw, ok, _ := tx.Get("house", hk)
			if ok {
				_ = decodeProto(raw, &dbHi)
			}
			return nil
		})
		if dbHi.VipLevel == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("DB house vip = %d", dbHi.VipLevel)
		}
		time.Sleep(30 * time.Millisecond)
	}

	// direct cases: lower level, locked house, no house
	if res := ds.ctrl.homeVipLevelChange(uproto.CtrlVipLevelChangeReq{Roleid: owner, VipLevel: 2}); res.Retcode != 0 || res.WorldId != -1 {
		t.Fatalf("same level: %+v", res)
	}
	m.mu.Lock()
	m.hx().locked[k] = true
	m.mu.Unlock()
	if res := ds.ctrl.homeVipLevelChange(uproto.CtrlVipLevelChangeReq{Roleid: owner, VipLevel: 3}); res.Retcode != homeVipRetLocked || res.WorldId != -1 || res.HouseId != -1 {
		t.Fatalf("locked: %+v", res)
	}
	m.unlockHouse(k)
	if res := ds.ctrl.homeVipLevelChange(uproto.CtrlVipLevelChangeReq{Roleid: 999, VipLevel: 3}); res.Retcode != 0 || res.WorldId != -1 {
		t.Fatalf("no house: %+v", res)
	}
	if res := ds.ctrl.homeVipLevelChange(uproto.CtrlVipLevelChangeReq{Roleid: owner, VipLevel: 3}); res.Retcode != 0 || res.WorldId != world || res.HouseId != house {
		t.Fatalf("raise: %+v", res)
	}
	m.mu.Lock()
	v := m.houses[k].VipLevel
	m.mu.Unlock()
	if v != 3 {
		t.Fatalf("cache vip = %d", v)
	}
}
