package handler

import (
	"path/filepath"
	"testing"

	"samnet/internal/config"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func openCrossTestHandler(t *testing.T) (*Handler, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	h := New(config.Default(), st)
	return h, st
}

func seedCrossRole(t *testing.T, st *store.Store, aid []byte, roleID int64, name string, srcCluster int32) {
	t.Helper()
	err := st.WriteTx(func(tx *store.Tx) error {
		acc := uproto.Account{
			Accountname: []byte("acc_" + name),
			Rolelist:    []int64{roleID},
			CashAdd:     500,
			Status:      1,
		}
		rb := uproto.RoleBase{
			Const0:       1,
			Id:           roleID,
			Name:         uproto.EncodeUTF16LE(name),
			Accountid:    aid,
			Gender:       1,
			Status:       uproto.BaseStatusDefault,
			LeagueId:     8888,
			SrcClusterId: srcCluster,
		}
		rd := uproto.RoleDetail{
			Const0:     1,
			Id:         roleID,
			Prof:       3,
			Level:      75,
			WorldTid:   101,
			FightValue: 12345,
		}
		bag := uproto.RoleBag{Money: 99999}
		task := uproto.RoleTask{TaskData: []byte("tk")}
		fr := uproto.FriendList{Friends: []uproto.FriendInfo{{Roleid: 99, Name: uproto.EncodeUTF16LE("Pal")}}}

		if err := tx.Put("account", uproto.KeyOctets(aid), encodeMsg(&acc)); err != nil {
			return err
		}
		k := uproto.KeyI64(roleID)
		if err := tx.Put("base", k, encodeMsg(&rb)); err != nil {
			return err
		}
		_ = tx.Put("rolename", uproto.KeyOctets(rb.Name), k)
		if err := tx.Put("detail", k, encodeMsg(&rd)); err != nil {
			return err
		}
		if err := tx.Put("bag", k, encodeMsg(&bag)); err != nil {
			return err
		}
		if err := tx.Put("task", k, encodeMsg(&task)); err != nil {
			return err
		}
		return tx.Put("friends", k, encodeMsg(&fr))
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCrossDBRPCsLifecycle(t *testing.T) {
	homeH, homeSt := openCrossTestHandler(t)
	crossH, crossSt := openCrossTestHandler(t)

	aid := []byte("uid_cross_1")
	roleID := int64(204801)
	seedCrossRole(t, homeSt, aid, roleID, "CrossHero", 2)

	// 1. DBFetchPlayerData (Flag=1 -> freezes Home base & returns unfrozen export)
	fetchRaw, err := homeH.HandleRPC(nil, uproto.TypeDBFetchPlayerData, 1, encodeMsg(&uproto.DBFetchPlayerDataReq{
		Accountid: aid,
		Roleid:    roleID,
		Flag:      1,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var fetchRes uproto.DBFetchPlayerDataRes
	if err := decodeMsg(fetchRaw, &fetchRes); err != nil || fetchRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("DBFetchPlayerData failed: ret=%d err=%v", fetchRes.Retcode, err)
	}
	if (fetchRes.Data.Base.Status & uproto.BaseStatusFrozen) != 0 {
		t.Fatalf("exported base must not be frozen, status=%d", fetchRes.Data.Base.Status)
	}
	// Verify home DB row IS frozen
	var homeRB uproto.RoleBase
	_ = homeSt.ReadTx(func(tx *store.Tx) error {
		b, ok, _ := tx.Get("base", uproto.KeyI64(roleID))
		if !ok {
			t.Fatal("missing home base")
		}
		return decodeMsg(b, &homeRB)
	})
	if (homeRB.Status & uproto.BaseStatusFrozen) == 0 {
		t.Fatalf("home base was not frozen on Flag=1 fetch, status=%d", homeRB.Status)
	}

	// 2. DBSavePlayerData on Cross (Flag=1)
	saveRaw, err := crossH.HandleRPC(nil, uproto.TypeDBSavePlayerData, 2, encodeMsg(&uproto.DBSavePlayerDataReq{
		Accountid:     aid,
		Roleid:        roleID,
		SrcClusterId:  2,
		Data:          fetchRes.Data,
		Flag:          1,
		DataTimestamp: 1700000100,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var saveRes uproto.DBSavePlayerDataRes
	if err := decodeMsg(saveRaw, &saveRes); err != nil || saveRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("DBSavePlayerData cross failed: ret=%d err=%v", saveRes.Retcode, err)
	}

	// 3. PlayerIdentityMatch on Cross DB
	matchRaw, err := crossH.HandleRPC(nil, uproto.TypePlayerIdentityMatch, 3, encodeMsg(&uproto.PlayerIdentityMatchReq{
		Accountid:    aid,
		Roleid:       roleID,
		Flag:         1,
		SrcClusterId: 2,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var matchRes uproto.PlayerIdentityMatchRes
	if err := decodeMsg(matchRaw, &matchRes); err != nil || matchRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("PlayerIdentityMatch failed: ret=%d err=%v", matchRes.Retcode, err)
	}
	if matchRes.ClusterId != 2 || matchRes.RoleInfo.Level != 75 || len(matchRes.Friends.Friends) != 1 {
		t.Fatalf("unexpected matchRes: %+v", matchRes)
	}

	// 4. DBTouchPlayerData
	touchRaw, err := crossH.HandleRPC(nil, uproto.TypeDBTouchPlayerData, 4, encodeMsg(&uproto.DBTouchPlayerDataReq{
		Accountid: aid,
		Roleid:    roleID,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var touchRes uproto.DBTouchPlayerDataRes
	if err := decodeMsg(touchRaw, &touchRes); err != nil || touchRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("DBTouchPlayerData failed: ret=%d err=%v", touchRes.Retcode, err)
	}

	// 5. Modify Cross bag money, DBFetchPlayerDataNoIden -> DBSavePlayerDataNoIden (Flag=2) back home
	_ = crossSt.WriteTx(func(tx *store.Tx) error {
		dRaw, _, _ := tx.Get("detail", uproto.KeyI64(roleID))
		var cd uproto.RoleDetail
		_ = decodeMsg(dRaw, &cd)
		cd.WorldTid, cd.Posx, cd.Posz, cd.Level = 186, -174.5, -6.6, 76
		if err := tx.Put("detail", uproto.KeyI64(roleID), encodeMsg(&cd)); err != nil {
			return err
		}
		return tx.Put("bag", uproto.KeyI64(roleID), encodeMsg(&uproto.RoleBag{Money: 555777}))
	})
	retFetchRaw, err := crossH.HandleRPC(nil, uproto.TypeDBFetchPlayerDataNoIden, 5, encodeMsg(&uproto.DBFetchPlayerDataNoIdenReq{
		Accountid: aid,
		Roleid:    roleID,
		Flag:      2,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var retFetch uproto.DBFetchPlayerDataNoIdenRes
	if err := decodeMsg(retFetchRaw, &retFetch); err != nil || retFetch.Retcode != uproto.ErrSuccess {
		t.Fatalf("DBFetchPlayerDataNoIden failed: ret=%d err=%v", retFetch.Retcode, err)
	}
	if retFetch.Data.Base.DataTimestamp <= 1700000100 {
		t.Fatalf("DBFetchPlayerDataNoIden Flag=2 must increment DataTimestamp (>1700000100), got %d", retFetch.Data.Base.DataTimestamp)
	}

	retFetch2Raw, err := crossH.HandleRPC(nil, uproto.TypeDBFetchPlayerData, 7, encodeMsg(&uproto.DBFetchPlayerDataReq{
		Accountid: aid,
		Roleid:    roleID,
		Flag:      2,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var retFetch2 uproto.DBFetchPlayerDataRes
	if err := decodeMsg(retFetch2Raw, &retFetch2); err != nil || retFetch2.Retcode != uproto.ErrSuccess {
		t.Fatalf("DBFetchPlayerData Flag=2 failed: ret=%d err=%v", retFetch2.Retcode, err)
	}
	if retFetch2.Data.Base.DataTimestamp <= retFetch.Data.Base.DataTimestamp {
		t.Fatalf("DBFetchPlayerData Flag=2 must increment DataTimestamp (>%d), got %d", retFetch.Data.Base.DataTimestamp, retFetch2.Data.Base.DataTimestamp)
	}

	homeSaveRaw, err := homeH.HandleRPC(nil, uproto.TypeDBSavePlayerDataNoIden, 6, encodeMsg(&uproto.DBSavePlayerDataNoIdenReq{
		Accountid:     aid,
		Roleid:        roleID,
		SrcClusterId:  2,
		Data:          retFetch.Data,
		Flag:          2,
		DataTimestamp: 1700000200,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var homeSave uproto.DBSavePlayerDataNoIdenRes
	if err := decodeMsg(homeSaveRaw, &homeSave); err != nil || homeSave.Retcode != uproto.ErrSuccess {
		t.Fatalf("DBSavePlayerDataNoIden failed: ret=%d err=%v", homeSave.Retcode, err)
	}

	_ = homeSt.ReadTx(func(tx *store.Tx) error {
		bRaw, _, _ := tx.Get("base", uproto.KeyI64(roleID))
		var rb uproto.RoleBase
		_ = decodeMsg(bRaw, &rb)
		if (rb.Status & uproto.BaseStatusFrozen) != 0 {
			t.Fatalf("home base still frozen after return save: status=%d", rb.Status)
		}
		if rb.LeagueId != 8888 {
			t.Fatalf("home LeagueId overwritten: got=%d want=8888", rb.LeagueId)
		}
		bgRaw, _, _ := tx.Get("bag", uproto.KeyI64(roleID))
		var bag uproto.RoleBag
		_ = decodeMsg(bgRaw, &bag)
		if bag.Money != 555777 {
			t.Fatalf("returned bag.Money = %d, want 555777", bag.Money)
		}
		dRaw, _, _ := tx.Get("detail", uproto.KeyI64(roleID))
		var rd uproto.RoleDetail
		_ = decodeMsg(dRaw, &rd)
		// HandCSPlayerData: home world/pos kept, progress (level) taken from cross.
		if rd.WorldTid != 101 || rd.Posx != 0 || rd.Posz != 0 {
			t.Fatalf("home position overwritten by cross: world=%d pos=(%v,%v)", rd.WorldTid, rd.Posx, rd.Posz)
		}
		if rd.Level != 76 {
			t.Fatalf("returned level = %d, want 76", rd.Level)
		}
		return nil
	})

	// 6. DBFreezePlayerData & DBActivatePlayerData
	_, _ = homeH.HandleRPC(nil, uproto.TypeDBFreezePlayerData, 7, encodeMsg(&uproto.DBFreezePlayerDataReq{
		Roleid:    roleID,
		Accountid: aid,
	}))
	_, _ = homeH.HandleRPC(nil, uproto.TypeDBActivatePlayerData, 8, encodeMsg(&uproto.DBActivatePlayerDataReq{
		Roleid: roleID,
	}))
	_ = homeSt.ReadTx(func(tx *store.Tx) error {
		bRaw, _, _ := tx.Get("base", uproto.KeyI64(roleID))
		var rb uproto.RoleBase
		_ = decodeMsg(bRaw, &rb)
		if (rb.Status & uproto.BaseStatusFrozen) != 0 {
			t.Fatalf("DBActivatePlayerData failed to clear freeze")
		}
		return nil
	})

	// 7. DBDelPlayerData removes cross role and empty cross account
	delRaw, err := crossH.HandleRPC(nil, uproto.TypeDBDelPlayerData, 9, encodeMsg(&uproto.DBDelPlayerDataReq{
		Accountid: aid,
		Roleid:    roleID,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var delRes uproto.DBDelPlayerDataRes
	if err := decodeMsg(delRaw, &delRes); err != nil || delRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("DBDelPlayerData failed: ret=%d err=%v", delRes.Retcode, err)
	}
	_ = crossSt.ReadTx(func(tx *store.Tx) error {
		if _, ok, _ := tx.Get("base", uproto.KeyI64(roleID)); ok {
			t.Fatal("cross base still exists after DBDelPlayerData")
		}
		if _, ok, _ := tx.Get("account", uproto.KeyOctets(aid)); ok {
			t.Fatal("cross empty account still exists after DBDelPlayerData")
		}
		return nil
	})
}

func TestCrossReturnPreservesHomeGameConfig(t *testing.T) {
	homeH, homeSt := openCrossTestHandler(t)
	aid := []byte("uid_gc_1")
	roleID := int64(204809)
	seedCrossRole(t, homeSt, aid, roleID, "CfgHero", 2)

	wantCfg := []byte{0x12, 0x00, 0x00, 0x00, 0x01, 0x02, 0x03}
	if err := homeSt.WriteTx(func(tx *store.Tx) error {
		bRaw, _, _ := tx.Get("base", uproto.KeyI64(roleID))
		var rb uproto.RoleBase
		_ = decodeMsg(bRaw, &rb)
		rb.GameConfig = wantCfg
		return tx.Put("base", uproto.KeyI64(roleID), encodeMsg(&rb))
	}); err != nil {
		t.Fatal(err)
	}

	fetchRaw, err := homeH.HandleRPC(nil, uproto.TypeDBFetchPlayerData, 1, encodeMsg(&uproto.DBFetchPlayerDataReq{
		Accountid: aid, Roleid: roleID, Flag: 1,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var fetchRes uproto.DBFetchPlayerDataRes
	_ = decodeMsg(fetchRaw, &fetchRes)

	retData := fetchRes.Data
	retData.Base.GameConfig = nil // Simulate empty GameConfig on cross return.
	saveRaw, err := homeH.HandleRPC(nil, uproto.TypeDBSavePlayerDataNoIden, 2, encodeMsg(&uproto.DBSavePlayerDataNoIdenReq{
		Accountid: aid, Roleid: roleID, SrcClusterId: 2, Data: retData, Flag: 2,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var saveRes uproto.DBSavePlayerDataNoIdenRes
	if err := decodeMsg(saveRaw, &saveRes); err != nil || saveRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("save failed: ret=%d err=%v", saveRes.Retcode, err)
	}

	_ = homeSt.ReadTx(func(tx *store.Tx) error {
		bRaw, _, _ := tx.Get("base", uproto.KeyI64(roleID))
		var rb uproto.RoleBase
		_ = decodeMsg(bRaw, &rb)
		if string(rb.GameConfig) != string(wantCfg) {
			t.Fatalf("GameConfig lost on cross return: got=%x want=%x", rb.GameConfig, wantCfg)
		}
		return nil
	})
}

func TestSavePlayerDataFlag3DirectToCentralCS(t *testing.T) {
	crossH, crossSt := openCrossTestHandler(t)
	aid := []byte("uid_flag3")
	roleID := int64(20578304)

	// 1. flag=3 with empty AccountPlayerData when role does not exist -> ErrDBNotFound, no row created.
	raw, err := crossH.HandleRPC(nil, uproto.TypeDBSavePlayerData, 1, encodeMsg(&uproto.DBSavePlayerDataReq{
		Accountid:    aid,
		Roleid:       roleID,
		SrcClusterId: 1,
		Flag:         3,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var res uproto.DBSavePlayerDataRes
	if err := decodeMsg(raw, &res); err != nil || res.Retcode != uproto.ErrDBNotFound {
		t.Fatalf("flag=3 missing role: got ret=%d err=%v, want ErrDBNotFound(%d)", res.Retcode, err, uproto.ErrDBNotFound)
	}
	_ = crossSt.ReadTx(func(tx *store.Tx) error {
		if _, ok, _ := tx.Get("base", uproto.KeyI64(roleID)); ok {
			t.Fatal("flag=3 missing role must not create an empty t_base row")
		}
		return nil
	})

	// 2. flag=1 with empty AccountPlayerData -> ErrDBVerifyFailed.
	raw, err = crossH.HandleRPC(nil, uproto.TypeDBSavePlayerData, 2, encodeMsg(&uproto.DBSavePlayerDataReq{
		Accountid:    aid,
		Roleid:       roleID,
		SrcClusterId: 1,
		Flag:         1,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeMsg(raw, &res); err != nil || res.Retcode != uproto.ErrDBVerifyFailed {
		t.Fatalf("flag=1 empty data: got ret=%d err=%v, want ErrDBVerifyFailed(%d)", res.Retcode, err, uproto.ErrDBVerifyFailed)
	}

	// 3. Save a valid role via flag=1, then send empty flag=3 -> ErrSuccess and role preserved intact.
	validData := uproto.AccountPlayerData{
		Account: uproto.Account{Accountname: []byte("acc_flag3"), Rolelist: []int64{roleID}, Status: 1},
		Base: uproto.RoleBase{
			Const0:       1,
			Id:           roleID,
			Name:         uproto.EncodeUTF16LE("Hero"),
			Accountid:    aid,
			Status:       uproto.BaseStatusDefault,
			SrcClusterId: 1,
			LeagueId:     131074,
		},
		Detail: uproto.RoleDetail{Const0: 1, Id: roleID, Level: 80},
	}
	raw, err = crossH.HandleRPC(nil, uproto.TypeDBSavePlayerData, 3, encodeMsg(&uproto.DBSavePlayerDataReq{
		Accountid:    aid,
		Roleid:       roleID,
		SrcClusterId: 1,
		Data:         validData,
		Flag:         1,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeMsg(raw, &res); err != nil || res.Retcode != uproto.ErrSuccess {
		t.Fatalf("flag=1 valid save failed: ret=%d err=%v", res.Retcode, err)
	}

	raw, err = crossH.HandleRPC(nil, uproto.TypeDBSavePlayerData, 4, encodeMsg(&uproto.DBSavePlayerDataReq{
		Accountid:    aid,
		Roleid:       roleID,
		SrcClusterId: 1,
		Flag:         3,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeMsg(raw, &res); err != nil || res.Retcode != uproto.ErrSuccess {
		t.Fatalf("flag=3 empty on existing role failed: ret=%d err=%v", res.Retcode, err)
	}
	_ = crossSt.ReadTx(func(tx *store.Tx) error {
		bRaw, ok, _ := tx.Get("base", uproto.KeyI64(roleID))
		if !ok {
			t.Fatal("t_base missing after flag=3")
		}
		var rb uproto.RoleBase
		_ = decodeMsg(bRaw, &rb)
		if got := uproto.DecodeUTF16LE(rb.Name); got != "Hero" || rb.LeagueId != 131074 {
			t.Fatalf("flag=3 corrupted base: name=%q league=%d", got, rb.LeagueId)
		}
		dRaw, ok, _ := tx.Get("detail", uproto.KeyI64(roleID))
		if !ok {
			t.Fatal("t_detail missing after flag=3")
		}
		var rd uproto.RoleDetail
		_ = decodeMsg(dRaw, &rd)
		if rd.Level != 80 {
			t.Fatalf("flag=3 corrupted detail: level=%d", rd.Level)
		}
		return nil
	})
}
