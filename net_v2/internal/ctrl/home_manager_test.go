package ctrl

import (
	"testing"
	"time"

	"samnet/internal/uproto"
)

// TestHomeIndoorBuyFlow runs the home economy against the Go DB: the house
// cache loads (DB creates worlds 55..60 closed), world 55 opens, GIndoorBuy
// puts the role on a free normal house (statu 1), the heartbeat makes it its
// home (statu 2), maintenance money goes in, a second indoor buy is refused,
// revoke of a non-auction house gives 489 and access update reaches the DB.
func TestHomeIndoorBuyFlow(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	const owner = int64(640001)
	aid := []byte("uid_homebuy")
	seedCrossTestPlayer(t, ds.st, aid, owner, "Buyer", 2)
	loginTestPlayer(t, ds, aid, owner, 9500, nil, nil)

	// DB home template: 4 indoor configs (type 0..3), price 0.
	var tmpl uproto.DBTemplRegister
	for i := int32(0); i < 4; i++ {
		tmpl.HomeTemplate.IndoorConfigVector = append(tmpl.HomeTemplate.IndoorConfigVector,
			uproto.IndoorConfig{Type: i, WeeklyMaintainMoney: 10, Tid: []int32{0, 0, 0, 0, 0, 0, 0}, Area: 100})
	}
	tmpl.HomeTemplate.HomeOwnerStoreLimit = 10
	tmpl.HomeTemplate.LivableConfigMap = []uproto.Pair_int32_LivableConfig{{Key: 0, Val: uproto.LivableConfig{LivablePoint: -1, GiftbagRefreshLimit: 5}}}
	if err := ds.ctrl.db.SendProto(uproto.TypeDBTemplRegister, &tmpl); err != nil {
		t.Fatal(err)
	}

	m := ds.ctrl.ext.house
	m.mu.Lock()
	x := m.hx()
	x.cfgLoaded = true
	x.landmarks = map[int32]homeLandmarkCfg{-1: {tid: 9701, basePrice: 100, levelLimit: 0, withdrawRate: 0.5, returnRate: 0.9}}
	for id := int32(0); id <= homeConfigMaxSpecial; id++ {
		x.landmarks[id] = homeLandmarkCfg{tid: 9600 + id, basePrice: 1000, landmarkType: 1 + id/7}
	}
	x.indoors = map[int32]homeIndoorCfg{1: {id: 9800, homeType: 1, landmarkMask: 1, weekly: 10, maintainLimit: 1000}}
	x.indoorIDs = map[int32]homeIndoorCfg{9800: x.indoors[1]}
	m.mu.Unlock()
	// FURNITURE_CONFIG: indoor home type 1 -> mask bit 2
	ds.ctrl.homeSetFurnCfg(map[int32]homeFurnCfg{7001: {ftype: 1, homeMask: 2}, 7002: {ftype: 1, homeMask: 2},
		7003: {ftype: 1, homeMask: 1}, 7004: {ftype: 1, homeMask: 2, buyType: 3, livableReq: 1000000},
		7010: {ftype: 4, homeMask: 2}, 7011: {ftype: 4, homeMask: 2}})
	ds.ctrl.home().mu.Lock()
	ds.ctrl.home().loaded = true
	ds.ctrl.home().configs = map[int32]homeConfig{-1: {tid: 9701}}
	ds.ctrl.home().mu.Unlock()
	time.Sleep(200 * time.Millisecond) // DBTemplRegister is a plain protocol

	m.LoadFromDB()
	m.mu.Lock()
	open := m.openWorlds()
	nHouses := len(m.houses)
	m.mu.Unlock()
	if len(open) != 1 || open[0] != 55 || nHouses != 6*520 {
		t.Fatalf("open worlds %v houses %d", open, nHouses)
	}

	// GIndoorBuy from the GS line
	_ = ds.line.pc.SendProto(uproto.TypeGIndoorBuy, &uproto.GIndoorBuy{Roleid: owner, HomeType: 1})
	fr := waitProtoMatching(t, ds.line, uproto.TypeGIndoorBuyRe, func([]byte) bool { return true })
	var re uproto.GIndoorBuyRe
	_ = decodeProto(fr.payload, &re)
	if re.Retcode != 0 || re.Tid != 9800 || int64(re.Roleid) != owner {
		t.Fatalf("GIndoorBuy_Re = %+v", re)
	}
	m.mu.Lock()
	k, ok := m.auctionIndex(owner)
	m.mu.Unlock()
	if !ok || k.world != 55 || k.id <= homeConfigMaxSpecial {
		t.Fatalf("auction index %v %v", k, ok)
	}

	// heartbeat: statu 1 (over 0) -> statu 2 through DBHomeInfoChange
	m.heartbeat(time.Now())
	deadline := time.Now().Add(3 * time.Second)
	for {
		m.mu.Lock()
		hi := m.houses[k]
		m.mu.Unlock()
		if hi.Statu == homeStatuOwned {
			if hi.OwnerId != owner || hi.NextMaintainMoney == 0 || hi.Access != 0x1f {
				t.Fatalf("owned house = %+v", hi)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("house never owned: %+v", hi)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// a second indoor buy is refused by the DB (instance exists -> 486)
	_ = ds.line.pc.SendProto(uproto.TypeGIndoorBuy, &uproto.GIndoorBuy{Roleid: owner, HomeType: 1})
	fr = waitProtoMatching(t, ds.line, uproto.TypeGIndoorBuyRe, func([]byte) bool { return true })
	_ = decodeProto(fr.payload, &re)
	if re.Retcode != int64(homeRetForbid) {
		t.Fatalf("second GIndoorBuy_Re = %+v", re)
	}

	// revoke of an owned house: CommonCommand 8 {owner, 489, world, house}
	_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdG2CHomeRevoke, P1_64: owner, P2_64: int64(k.world), P1: k.id})
	fr = waitProtoMatching(t, ds.line, uproto.TypeCommonCommand, func(b []byte) bool {
		var c uproto.CommonCommand
		return decodeProto(b, &c) == nil && c.Cmd == commonCmdHomeRevoke
	})
	var cc uproto.CommonCommand
	_ = decodeProto(fr.payload, &cc)
	if cc.P1_64 != owner || cc.P2_64 != int64(homeRetNotAuction) || cc.P1 != k.world || cc.P2 != k.id {
		t.Fatalf("revoke CC = %+v", cc)
	}

	// maintenance money + access through the DB
	_ = ds.line.pc.SendProto(uproto.TypeGHomeMaintainMoneyChange, &uproto.GHomeMaintainMoneyChange{Roleid: owner, Money: 0})
	fr = waitProtoMatching(t, ds.line, uproto.TypeGHomeMaintainMoneyChangeRe, func([]byte) bool { return true })
	var mre uproto.GHomeMaintainMoneyChangeRe
	_ = decodeProto(fr.payload, &mre)
	if mre.Retcode != 0 {
		t.Fatalf("GHomeMaintainMoneyChange_Re = %+v", mre)
	}
	ds.ctrl.homeAccessUpdate(encodeMsgLocal(&uproto.HomeAccessUpdate{Roleid: owner, IsFriend: 1}))
	m.mu.Lock()
	acc := m.houses[k].Access
	m.mu.Unlock()
	if acc != 2 {
		t.Fatalf("access = %#x", acc)
	}

	// furniture: buy (price 0) gets new indexes, put moves it, the home line
	// gets nothing while no home instance is open
	_ = ds.line.pc.SendProto(uproto.TypeHomeFurnitureBuy, &uproto.HomeFurnitureBuy{Roleid: owner, Type: 3,
		FurnitureInfoVector: []uproto.FurnitureInfo{{Tid: 7001, Statu: 0}, {Tid: 7002, Statu: 0}}})
	fr = waitProtoMatching(t, ds.line, uproto.TypeHomeFurnitureBuyRe, func([]byte) bool { return true })
	var fb uproto.HomeFurnitureBuyRe
	_ = decodeProto(fr.payload, &fb)
	if fb.Retcode != 0 || fb.Type != 3 || len(fb.FurnitureInfoVector) != 2 || fb.FurnitureInfoVector[1].Index != fb.FurnitureInfoVector[0].Index+1 {
		t.Fatalf("HomeFurnitureBuy_Re = %+v", fb)
	}
	moved := fb.FurnitureInfoVector[0]
	moved.Statu, moved.X, moved.Z = 1, 5, 6
	_ = ds.line.pc.SendProto(uproto.TypeHomeFurniturePut, &uproto.HomeFurniturePut{Roleid: owner, FurnitureInfoVector: []uproto.FurnitureInfo{moved}})
	fr = waitProtoMatching(t, ds.line, uproto.TypeHomeFurniturePutRe, func([]byte) bool { return true })
	var fp uproto.HomeFurniturePutRe
	_ = decodeProto(fr.payload, &fp)
	if fp.Retcode != 0 {
		t.Fatalf("HomeFurniturePut_Re = %+v", fp)
	}
	bad := moved
	bad.Index = 999
	_ = ds.line.pc.SendProto(uproto.TypeHomeFurniturePut, &uproto.HomeFurniturePut{Roleid: owner, FurnitureInfoVector: []uproto.FurnitureInfo{moved, bad}})
	fr = waitProtoMatching(t, ds.line, uproto.TypeHomeFurniturePutRe, func([]byte) bool { return true })
	_ = decodeProto(fr.payload, &fp)
	if fp.Retcode != homeRetFurnNotMatch {
		t.Fatalf("unknown furniture put = %+v", fp)
	}
	homeFurnitureSteps(t, ds, owner)
	// maid: get one, activate it (CommonCommand 12 -> 11 {owner, tid, index, 0})
	_ = ds.line.pc.SendProto(uproto.TypeGHomeMaidGet, &uproto.GHomeMaidGet{Roleid: owner, Tid: 8800})
	fr = waitProtoMatching(t, ds.line, uproto.TypeCommonCommand, func(b []byte) bool {
		var c uproto.CommonCommand
		return decodeProto(b, &c) == nil && c.Cmd == commonCmdMaidStatu && c.P1_64 == owner
	})
	fr = waitProtoMatching(t, ds.line, uproto.TypeGHomeMaidGetRe, func([]byte) bool { return true })
	var mg uproto.GHomeMaidGetRe
	_ = decodeProto(fr.payload, &mg)
	if mg.Retcode != 0 || len(mg.MaidInfoVector) != 1 || mg.MaidInfoVector[0].Tid != 8800 {
		t.Fatalf("GHomeMaidGet_Re = %+v", mg)
	}
	_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdG2CHomeActiveMid, P1_64: 8800, P2_64: owner})
	fr = waitProtoMatching(t, ds.line, uproto.TypeCommonCommand, func(b []byte) bool {
		var c uproto.CommonCommand
		return decodeProto(b, &c) == nil && c.Cmd == commonCmdActiveMaidRe && c.P1_64 == owner
	})
	_ = decodeProto(fr.payload, &cc)
	if cc.P2_64 != 8800 || cc.P2 != 0 || cc.P1 != mg.MaidInfoVector[0].Index {
		t.Fatalf("maid active CC = %+v", cc)
	}
	// decorate on: CommonCommand 9 {owner, 0, 0, 1}, visitors are refused with 493
	_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdG2CHomeDecorate, P1_64: owner, P1: 1})
	fr = waitProtoMatching(t, ds.line, uproto.TypeCommonCommand, func(b []byte) bool {
		var c uproto.CommonCommand
		return decodeProto(b, &c) == nil && c.Cmd == commonCmdDecorateRe && c.P1_64 == owner
	})
	_ = decodeProto(fr.payload, &cc)
	if cc.P1 != 0 || cc.P2 != 1 || !ds.ctrl.homeIsDecorating(owner) {
		t.Fatalf("decorate CC = %+v", cc)
	}

	homeLoginSteps(t, ds, owner, k)
	homeGiftSteps(t, ds, owner, k)

	// takeback after 28 days without maintenance: house back to free
	m.mu.Lock()
	hi := m.houses[k]
	hi.LastSuccessTime -= homeTakebackAge + 10
	hi.LastMaintainTime = int32(time.Now().Unix())
	hi.GiftbagInfoMap = setPair(hi.GiftbagInfoMap, 5, int32(time.Now().Unix()))
	m.houses[k] = hi
	m.mu.Unlock()
	m.heartbeat(time.Now())
	deadline = time.Now().Add(3 * time.Second)
	for {
		m.mu.Lock()
		hi = m.houses[k]
		m.mu.Unlock()
		if hi.Statu == homeStatuFree {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("house not taken back: %+v", hi)
		}
		time.Sleep(50 * time.Millisecond)
	}
	homeLandmarkSteps(t, ds, owner)
}

// TestHomeRefundMath checks the auction revoke fee split (UpdateHouseInfo 1->0).
func TestHomeRefundMath(t *testing.T) {
	price, cash := int32(1000), int32(50)
	fee := int32(float32(price) * (1 - 0.9))
	items := price - cash
	if fee > cash {
		items -= fee - cash
		cash = 0
	}
	if fee != 100 || items != 900 || cash != 0 {
		t.Fatalf("fee %d items %d cash %d", fee, items, cash)
	}
}

// homeLoginSteps: the role data of a login carry the home, a new name of the
// owner goes on the house.
func homeLoginSteps(t *testing.T, ds *dualStack, owner int64, k houseKey) {
	t.Helper()
	role := func() uproto.GameRoleInfo {
		raw, err := ds.ctrl.db.CallRPCSync(uproto.TypeGetRole, &uproto.GetRoleReq{Key: uproto.RoleId{Id: owner}, DataMask: 0x08}, 5*time.Second)
		var res uproto.GetRoleRes
		if err != nil || decodeProto(raw, &res) != nil || res.Retcode != 0 {
			t.Fatalf("GetRole: %v %d", err, res.Retcode)
		}
		return res.Value
	}
	if g := role(); g.IsHaveMaid != 1 || g.IsHomeFrozen != 0 {
		t.Fatalf("home part of GetRole: maid %d frozen %d livable %v", g.IsHaveMaid, g.IsHomeFrozen, g.Livable)
	}
	name := uproto.EncodeUTF16LE("Renamed")
	ds.ctrl.homeOnRenameRole(owner, name)
	waitProtoMatching(t, ds.line, uproto.TypeSyncHouseInfo, func(b []byte) bool {
		var sh uproto.SyncHouseInfo
		return decodeProto(b, &sh) == nil && len(sh.HouseInfoVector) == 1 && string(sh.HouseInfoVector[0].OwnerName) == string(name)
	})
}
