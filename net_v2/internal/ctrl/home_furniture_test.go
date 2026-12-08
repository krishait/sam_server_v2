package ctrl

import (
	"testing"
	"time"

	"samnet/internal/uproto"
)

// homeFurnitureSteps runs inside TestHomeIndoorBuyFlow (owner has a house
// with indoor home type 1 and furniture 7001 / 7002).
func homeFurnitureSteps(t *testing.T, ds *dualStack, owner int64) {
	t.Helper()
	buy := func(fs ...uproto.FurnitureInfo) uproto.HomeFurnitureBuyRe {
		t.Helper()
		_ = ds.line.pc.SendProto(uproto.TypeHomeFurnitureBuy, &uproto.HomeFurnitureBuy{Roleid: owner, Type: 1, FurnitureInfoVector: fs})
		fr := waitProtoMatching(t, ds.line, uproto.TypeHomeFurnitureBuyRe, func([]byte) bool { return true })
		var re uproto.HomeFurnitureBuyRe
		_ = decodeProto(fr.payload, &re)
		return re
	}
	put := func(fs ...uproto.FurnitureInfo) uproto.HomeFurniturePutRe {
		t.Helper()
		_ = ds.line.pc.SendProto(uproto.TypeHomeFurniturePut, &uproto.HomeFurniturePut{Roleid: owner, FurnitureInfoVector: fs})
		fr := waitProtoMatching(t, ds.line, uproto.TypeHomeFurniturePutRe, func([]byte) bool { return true })
		var re uproto.HomeFurniturePutRe
		_ = decodeProto(fr.payload, &re)
		return re
	}
	// furniture for another indoor type / without config: 485
	if re := buy(uproto.FurnitureInfo{Tid: 7003}); re.Retcode != homeRetNoConfig {
		t.Fatalf("wrong home type buy = %+v", re)
	}
	if re := buy(uproto.FurnitureInfo{Tid: 7999}); re.Retcode != homeRetNoConfig {
		t.Fatalf("unknown furniture buy = %+v", re)
	}
	// buy_type 3 needs livable points: 293
	if re := buy(uproto.FurnitureInfo{Tid: 7004}); re.Retcode != homeRetLocked {
		t.Fatalf("livable buy = %+v", re)
	}
	// special furniture (type 4): A on, then B on -> A off (SpecialFurnitureIndex)
	a := buy(uproto.FurnitureInfo{Tid: 7010, Statu: 1})
	if a.Retcode != 0 || len(a.FurnitureInfoVector) != 1 {
		t.Fatalf("special buy A = %+v", a)
	}
	ia := a.FurnitureInfoVector[0].Index
	if i, ok := ds.ctrl.homeFurnSpecial(owner, 4); !ok || i != ia {
		t.Fatalf("special after A = %d %v", i, ok)
	}
	b := buy(uproto.FurnitureInfo{Tid: 7011, Statu: 1})
	if b.Retcode != 0 || len(b.FurnitureInfoVector) != 1 {
		t.Fatalf("special buy B = %+v", b)
	}
	ib := b.FurnitureInfoVector[0].Index
	if f, _ := ds.ctrl.homeFurnGet(owner, ia); f.Statu != 0 {
		t.Fatalf("A after B = %+v", f)
	}
	// put A on: the DB gets B off first, then A
	fa := a.FurnitureInfoVector[0]
	fa.Statu, fa.X = 1, 3
	re := put(fa)
	if re.Retcode != 0 || len(re.FurnitureInfoVector) != 2 || re.FurnitureInfoVector[0].Index != ib ||
		re.FurnitureInfoVector[0].Statu != 0 || re.FurnitureInfoVector[1].Index != ia {
		t.Fatalf("special put = %+v", re)
	}
	if i, _ := ds.ctrl.homeFurnSpecial(owner, 4); i != ia {
		t.Fatalf("special after put = %d", i)
	}
	// special furniture can't be taken off by put (statu 0): no furniture left -> no reply
	fa.Statu = 0
	_ = ds.line.pc.SendProto(uproto.TypeHomeFurniturePut, &uproto.HomeFurniturePut{Roleid: owner, FurnitureInfoVector: []uproto.FurnitureInfo{fa}})
	deadline := time.After(300 * time.Millisecond)
	for wait := true; wait; {
		select {
		case fr := <-ds.line.ch:
			if fr.typeID == uproto.TypeHomeFurniturePutRe {
				t.Fatalf("special off put replied: %x", fr.payload)
			}
		case <-deadline:
			wait = false
		}
	}
	// tid mismatch with the cache: 495
	f1 := fa
	f1.Tid, f1.Statu = 7001, 1
	moved := uproto.FurnitureInfo{Index: ib, Tid: 7011, Statu: 1}
	if re := put(moved, f1); re.Retcode != homeRetFurnNotMatch {
		t.Fatalf("tid mismatch put = %+v", re)
	}
	// upgrade: wrong home type 485; else old index deleted, new one cached
	upgrade := func(f uproto.FurnitureInfo, pre int32) uproto.HomeFurnitureUpgradeRe {
		t.Helper()
		_ = ds.line.pc.SendProto(uproto.TypeHomeFurnitureUpgrade, &uproto.HomeFurnitureUpgrade{Roleid: owner, FurnitureInfo: f, Preindex: pre})
		fr := waitProtoMatching(t, ds.line, uproto.TypeHomeFurnitureUpgradeRe, func([]byte) bool { return true })
		var re uproto.HomeFurnitureUpgradeRe
		_ = decodeProto(fr.payload, &re)
		return re
	}
	if re := upgrade(uproto.FurnitureInfo{Tid: 7003}, ib); re.Retcode != homeRetNoConfig {
		t.Fatalf("wrong home type upgrade = %+v", re)
	}
	up := upgrade(uproto.FurnitureInfo{Tid: 7002, Statu: 1}, ib)
	if up.Retcode != 0 || up.DeleteId != ib {
		t.Fatalf("upgrade = %+v", up)
	}
	if f, ok := ds.ctrl.homeFurnGet(owner, ib); ok && f.Tid == 7011 {
		t.Fatal("upgraded furniture still cached")
	}
	if f, ok := ds.ctrl.homeFurnGet(owner, up.FurnitureInfo.Index); !ok || f.Tid != 7002 {
		t.Fatalf("new furniture = %+v %v", f, ok)
	}
	// the reply goes out before the deferred unlock (as in the original)
	waitUntil(t, "home instance unlocked", func() bool {
		d := ds.ctrl.decor()
		d.mu.Lock()
		defer d.mu.Unlock()
		return !d.instLocked[owner]
	})
	// instance gone drops the cache
	ds.ctrl.homeFurnDrop(owner)
	if _, ok := ds.ctrl.homeFurnList(owner); ok {
		t.Fatal("cache still there")
	}
}
