package ctrl

import (
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

// Tests for the section-1 managers added on 2026-12-06 (managers_ext.go).

func startExtTestStack(t *testing.T) *dualStack {
	t.Helper()
	ds := startDualClusterStack(t, 3, false, "")
	seedCrossTestPlayer(t, ds.st, []byte("aidA"), 70001, "Alpha", 3)
	seedCrossTestPlayer(t, ds.st, []byte("aidB"), 70002, "Beta", 3)
	loginTestPlayer(t, ds, []byte("aidA"), 70001, 11, nil, nil)
	loginTestPlayer(t, ds, []byte("aidB"), 70002, 12, nil, nil)
	return ds
}

func waitStoreKey(t *testing.T, st *store.Store, table string, key []byte) []byte {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		var v []byte
		_ = st.ReadTx(func(tx *store.Tx) error {
			raw, ok, _ := tx.Get(table, key)
			if ok {
				v = append([]byte(nil), raw...)
			}
			return nil
		})
		if v != nil {
			return v
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("store %s key %x not written", table, key)
	return nil
}

func TestExtTowerRecordAndQuery(t *testing.T) {
	ds := startExtTestStack(t)
	// g2c_update_tower: role 70001 passed difficulty 1, layer 5 in 120 s.
	_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: 22, P1_64: 70001, P2_64: 1, P1: 5, P2: 120})
	// Slower pass by another role must not replace it.
	_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: 22, P1_64: 70002, P2_64: 1, P1: 5, P2: 200})
	raw := waitStoreKey(t, ds.st, "tower", uproto.KeyI32(1<<16+5))
	var td uproto.TowerData
	if err := decodeProto(raw, &td); err != nil || td.Roleid != 70001 || td.PassTime != 120 || td.Diffcult != 1 {
		t.Fatalf("stored tower = %+v err=%v", td, err)
	}
	time.Sleep(100 * time.Millisecond)
	// g2c_req_tower -> CommonCommand 23 with the record.
	_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: 21, P1_64: 70002, P2_64: 1, P1: 5, P2: 9})
	fr := waitProtoMatching(t, ds.line, uproto.TypeCommonCommand, func(b []byte) bool {
		var cc uproto.CommonCommand
		return decodeProto(b, &cc) == nil && cc.Cmd == 23 && cc.P1 == 5
	})
	var cc uproto.CommonCommand
	_ = decodeProto(fr.payload, &cc)
	if cc.P1_64 != 70002 || cc.P2 != 9 || len(cc.Data) < 8 || int64(binary.BigEndian.Uint64(cc.Data[:8])) != 70001 {
		t.Fatalf("tower reply = %+v", cc)
	}
	if v := ds.ctrl.AdminTowerView()["records"].([]TowerRecordView); len(v) != 1 || v[0].Name != "Alpha" {
		t.Fatalf("admin tower view = %+v", v)
	}
}

func TestExtSacrificeHelpFlow(t *testing.T) {
	ds := startExtTestStack(t)
	const lid = 900001
	ds.ctrl.leagues.Put(uproto.LeagueInfo{LeagueId: lid, Members: []uproto.LeagueMemberInfo{
		{Roleid: 70001, Caste: 1}, {Roleid: 70002, Caste: 3},
	}})
	// GS announces the sacrifice of 70002 (src roleid 10).
	msg := make([]byte, 24)
	binary.LittleEndian.PutUint64(msg[0:], 70002)
	binary.LittleEndian.PutUint32(msg[8:], 2)
	binary.LittleEndian.PutUint32(msg[12:], 77)
	binary.LittleEndian.PutUint64(msg[16:], uint64(time.Now().Unix()+600))
	_ = ds.line.pc.SendProto(uproto.TypeLeagueChat, &uproto.LeagueChat{Channel: 4, Roleid: 10, LeagueId: lid, Msg: msg})
	fr := waitCrossProto(t, ds.gate, uproto.TypeChatMultiCast)
	var mc uproto.ChatMultiCast
	if err := decodeProto(fr.payload, &mc); err != nil || len(mc.Msg) != 28 || len(mc.Playerlist) != 2 {
		t.Fatalf("multicast = %+v err=%v", mc, err)
	}
	token := int32(binary.LittleEndian.Uint32(mc.Msg[24:]))
	if token <= 0 {
		t.Fatalf("token = %d", token)
	}
	// 70001 helps.
	_ = ds.gate.pc.SendProto(uproto.TypeHelpSacrifice, &uproto.HelpSacrifice{Roleid: 70001, TargetRid: 70002, Token: token, AltarId: 2})
	g := waitCrossProto(t, ds.line, uproto.TypeGHelpSacrifice)
	var gh uproto.GHelpSacrifice
	if decodeProto(g.payload, &gh) != nil || gh.SacrificeTid != 77 || gh.Token != token {
		t.Fatalf("GHelpSacrifice = %+v", gh)
	}
	re := waitCrossProto(t, ds.gate, uproto.TypeHelpSacrificeRe)
	var hr uproto.HelpSacrificeRe
	if decodeProto(re.payload, &hr) != nil || hr.Retcode != retcodeSacrificeLocked || hr.SacrificeTid != 77 {
		t.Fatalf("HelpSacrificeRe = %+v", hr)
	}
	// Locked: a second helper attempt fails.
	_ = ds.gate.pc.SendProto(uproto.TypeHelpSacrifice, &uproto.HelpSacrifice{Roleid: 70001, TargetRid: 70002, Token: token, AltarId: 2})
	re = waitCrossProto(t, ds.gate, uproto.TypeHelpSacrificeRe)
	_ = decodeProto(re.payload, &hr)
	if hr.Retcode != retcodeSacrificeInvalid {
		t.Fatalf("second HelpSacrificeRe retcode = %d", hr.Retcode)
	}
	// GS finished the help.
	_ = ds.line.pc.SendProto(uproto.TypeGHelpSacrificeRe, &uproto.GHelpSacrificeRe{Roleid: 70001, TargetRid: 70002, SacrificeTid: 77, Token: token, AltarId: 2})
	cf := waitProtoMatching(t, ds.line, uproto.TypeCommonCommand, func(b []byte) bool {
		var cc uproto.CommonCommand
		return decodeProto(b, &cc) == nil && cc.Cmd == commonCmdLeagueActivity
	})
	var cc uproto.CommonCommand
	_ = decodeProto(cf.payload, &cc)
	if cc.P1_64 != 70002 || cc.P2_64 != 70001 || cc.P1 != 2 {
		t.Fatalf("league activity cmd = %+v", cc)
	}
	re = waitCrossProto(t, ds.gate, uproto.TypeHelpSacrificeRe)
	_ = decodeProto(re.payload, &hr)
	if hr.Retcode != 0 {
		t.Fatalf("final HelpSacrificeRe retcode = %d", hr.Retcode)
	}
	if n := ds.ctrl.ext.sacrifice.Count(); n != 0 {
		t.Fatalf("open sacrifice requests = %d", n)
	}
}

func TestExtPublicLeagueChatStaysInGuild(t *testing.T) {
	ds := startExtTestStack(t)
	const lid = 900002
	ds.ctrl.leagues.Put(uproto.LeagueInfo{LeagueId: lid,
		Members: []uproto.LeagueMemberInfo{{Roleid: 70001, Caste: 5}},
		Rights:  []uproto.LeagueRightsInfo{{Caste: 5, Rights: 1}},
	})
	_ = ds.gate.pc.SendProto(uproto.TypePublicChat, &uproto.PublicChat{Channel: 4, Roleid: 70001, Msg: uproto.EncodeUTF16LE("hi")})
	fr := waitCrossProto(t, ds.gate, uproto.TypeChatMultiCast)
	var mc uproto.ChatMultiCast
	if decodeProto(fr.payload, &mc) != nil || len(mc.Playerlist) != 1 || mc.Playerlist[0].Roleid != 70001 || mc.Emotion != 5 {
		t.Fatalf("guild chat multicast = %+v", mc)
	}
}

func TestExtSendFlowers(t *testing.T) {
	ds := startExtTestStack(t)
	_ = ds.line.pc.SendProto(uproto.TypeSendFlowers, &uproto.SendFlowers{Roleid: 70001, Target: 70002, SendFlowers: 99, RecvMoney: 10})
	v := waitCrossProto(t, ds.line, uproto.TypeVDataEndSync)
	var es uproto.VDataEndSync
	if decodeProto(v.payload, &es) != nil || es.Retcode != 0 || es.Roleid != 70001 {
		t.Fatalf("VDataEndSync = %+v", es)
	}
	g := waitCrossProto(t, ds.gate, uproto.TypeSendFlowersRe)
	var re uproto.SendFlowersRe
	if decodeProto(g.payload, &re) != nil || re.Retcode != 0 || re.SendFlowers != 99 || uproto.DecodeUTF16LE(re.Name) != "Beta" || re.UclientSid != 11 {
		t.Fatalf("SendFlowersRe = %+v", re)
	}
	_ = waitCrossProto(t, ds.gate, uproto.TypeWorldChat)
	r := waitCrossProto(t, ds.line, uproto.TypeReceiveFlowers)
	var rf uproto.ReceiveFlowers
	if decodeProto(r.payload, &rf) != nil || rf.Roleid != 70002 || rf.SendRoleid != 70001 || rf.RecvFlowers != 99 || rf.Flowers != 99 {
		t.Fatalf("ReceiveFlowers = %+v", rf)
	}
}

func TestExtSpreadBindAndInfo(t *testing.T) {
	ds := startExtTestStack(t)
	_ = ds.line.pc.SendProto(uproto.TypeBindSpreadCode, &uproto.BindSpreadCode{Roleid: 70002, LeaderRoleid: 70001})
	b := waitCrossProto(t, ds.line, uproto.TypeBindSpreadCodeRe)
	var bre uproto.BindSpreadCodeRe
	if decodeProto(b.payload, &bre) != nil || bre.Retcode != 0 || bre.LeaderInfo.Roleid != 70001 || bre.FollowerInfo.Roleid != 70002 {
		t.Fatalf("BindSpreadCodeRe = %+v", bre)
	}
	// Binding again is refused.
	_ = ds.line.pc.SendProto(uproto.TypeBindSpreadCode, &uproto.BindSpreadCode{Roleid: 70002, LeaderRoleid: 70001})
	b = waitCrossProto(t, ds.line, uproto.TypeBindSpreadCodeRe)
	_ = decodeProto(b.payload, &bre)
	if bre.Retcode == 0 {
		t.Fatal("second bind succeeded")
	}
	// Self bind -> 207 from ctrl.
	_ = ds.line.pc.SendProto(uproto.TypeBindSpreadCode, &uproto.BindSpreadCode{Roleid: 70001, LeaderRoleid: 70001})
	b = waitCrossProto(t, ds.line, uproto.TypeBindSpreadCodeRe)
	_ = decodeProto(b.payload, &bre)
	if bre.Retcode != spreadRetBindSelf {
		t.Fatalf("self bind retcode = %d", bre.Retcode)
	}

	_ = ds.gate.pc.SendProto(uproto.TypeGetSpreadInfo, &uproto.GetSpreadInfo{Roleid: 70001})
	g := waitCrossProto(t, ds.gate, uproto.TypeGetSpreadInfoRe)
	var gi uproto.GetSpreadInfoRe
	if err := decodeProto(g.payload, &gi); err != nil || gi.Retcode != 0 || len(gi.Info.Followers) != 1 ||
		gi.Info.Followers[0].Roleid != 70002 || len(gi.OnlineMembers) != 1 || gi.UclientSid != 11 {
		t.Fatalf("leader GetSpreadInfoRe = %+v err=%v", gi, err)
	}
	_ = ds.gate.pc.SendProto(uproto.TypeGetSpreadInfo, &uproto.GetSpreadInfo{Roleid: 70002})
	g = waitCrossProto(t, ds.gate, uproto.TypeGetSpreadInfoRe)
	gi = uproto.GetSpreadInfoRe{}
	if err := decodeProto(g.payload, &gi); err != nil || gi.Retcode != 0 || gi.Info.Leader.Roleid != 70001 ||
		uproto.DecodeUTF16LE(gi.Info.Leader.Name) != "Alpha" {
		t.Fatalf("follower GetSpreadInfoRe = %+v err=%v", gi, err)
	}

	// Expiry: DBSpreadTimeout -> DBSpreadTimeout_Re removes the follower.
	ds.ctrl.ext.spread.mu.Lock()
	ds.ctrl.ext.spread.infos[70001].followers[0].Timeout = int32(time.Now().Unix() - 1)
	ds.ctrl.ext.spread.mu.Unlock()
	ds.ctrl.ext.spread.Tick(time.Now())
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		ds.ctrl.ext.spread.mu.Lock()
		n := len(ds.ctrl.ext.spread.infos[70001].followers)
		ds.ctrl.ext.spread.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("expired follower not removed")
}

func TestExtHouseSyncAndQuery(t *testing.T) {
	ds := startDualClusterStack(t, 3, false, "")
	if err := ds.st.WriteTx(func(tx *store.Tx) error {
		k := make([]byte, 8)
		binary.BigEndian.PutUint32(k[0:], 55)
		binary.BigEndian.PutUint32(k[4:], 3)
		return tx.Put("house", k, encodeMsgLocal(&uproto.HouseInfo{Id: 3, Statu: 1, Price: 500, OwnerId: 70001,
			OwnerName: uproto.EncodeUTF16LE("Alpha"), HomeType: 2}))
	}); err != nil {
		t.Fatal(err)
	}
	ds.ctrl.ext.house.LoadFromDB()
	// the load at DB connect syncs first; wait for the one with house 3 owned
	s := waitProtoMatching(t, ds.line, uproto.TypeSyncHouseInfo, func(b []byte) bool {
		var m uproto.SyncHouseInfo
		if decodeProto(b, &m) != nil {
			return false
		}
		for _, hi := range m.HouseInfoVector {
			if hi.Id == 3 && hi.OwnerId == 70001 {
				return true
			}
		}
		return false
	})
	var sh uproto.SyncHouseInfo
	// The DB creates all houses of worlds 55..60 (statu 3), so world 55 holds 520.
	var got3 *uproto.HouseInfo
	err := decodeProto(s.payload, &sh)
	for i := range sh.HouseInfoVector {
		if sh.HouseInfoVector[i].Id == 3 {
			got3 = &sh.HouseInfoVector[i]
		}
	}
	if err != nil || binary.BigEndian.Uint32(sh.WorldIdAndSize[0:4]) != 55 || got3 == nil || got3.OwnerId != 70001 {
		t.Fatalf("SyncHouseInfo world55 houses=%d err=%v", len(sh.HouseInfoVector), err)
	}
	_ = ds.line.pc.SendProto(uproto.TypeGHouseInfoGet, &uproto.GHouseInfoGet{Roleid: 70001, IsGetAll: 1})
	g := waitCrossProto(t, ds.line, uproto.TypeGHouseInfoGetRe)
	var re uproto.GHouseInfoGetRe
	if err := decodeProto(g.payload, &re); err != nil || re.Size != 6*homeHousesQueryMax || re.WorldId[3] != 55 || re.HouseId[3] != 3 || re.Price[3] != 500 {
		t.Fatalf("GHouseInfoGetRe size=%d err=%v", re.Size, err)
	}
}
