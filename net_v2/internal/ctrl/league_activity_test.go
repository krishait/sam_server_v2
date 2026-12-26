package ctrl

import (
	"encoding/binary"
	"math"
	"strconv"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func TestLeagueActRemain(t *testing.T) {
	cfg := &leagueActCfg{freewarStart: 20 * 3600, freewarEnd: 21 * 3600}
	open := time.Date(2026, 11, 30, 12, 0, 0, 0, time.Local).Unix() // Monday
	// Same week as the opening: Sunday 2026-12-13 (second week) 20:00.
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	r, ok := leagueActRemain(now, open, cfg)
	want := time.Date(2026, 12, 13, 20, 0, 0, 0, time.Local).Unix() - now.Unix()
	if !ok || int64(r) != want {
		t.Fatalf("remain=%d ok=%v want %d", r, ok, want)
	}
	// While it runs: 0.
	now = time.Date(2026, 12, 13, 20, 30, 0, 0, time.Local)
	if r, ok := leagueActRemain(now, open, cfg); !ok || r != 0 {
		t.Fatalf("running remain=%d", r)
	}
	// After the end: two weeks later.
	now = time.Date(2026, 12, 13, 22, 0, 0, 0, time.Local)
	want = time.Date(2026, 12, 27, 20, 0, 0, 0, time.Local).Unix() - now.Unix()
	if r, ok := leagueActRemain(now, open, cfg); !ok || int64(r) != want {
		t.Fatalf("after end remain=%d want %d", r, want)
	}
	// Server opened in the future: no answer.
	if _, ok := leagueActRemain(now, now.Unix()+30*86400, cfg); ok {
		t.Fatal("expected no answer before the opening week")
	}
}

func TestLeagueActivity(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")
	const (
		aliceID  int64  = 4097
		aliceUS  uint32 = 2001
		bobID    int64  = 8193
		bobUS    uint32 = 2002
		leagueID int64  = 0x1234
	)
	seedCrossTestPlayer(t, ds.st, []byte("uid_l1"), aliceID, "Alice", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_l2"), bobID, "Bob", 2)
	loginTestPlayer(t, ds, []byte("uid_l1"), aliceID, aliceUS, ic, oc)
	loginTestPlayer(t, ds, []byte("uid_l2"), bobID, bobUS, ic, oc)

	s := ds.ctrl
	a := &s.ext.leagueAct
	a.cfgOnce.Do(func() {})
	a.cfg = &leagueActCfg{
		freewarWeekday: [2]int32{-1, -1}, purgatoryWeekday: -1,
		awardKP: [4]int32{30, 20, 10, 5}, awardThreshold: 10, kpMax: 1000, hasKPMax: true,
	}
	a.cfg.boss[0].mineID, a.cfg.boss[0].bossTid, a.cfg.boss[0].callTimes, a.cfg.boss[0].costKP = 900, 901, 1, 10
	a.cfg.boss[1].mineID, a.cfg.boss[2].mineID = 910, 920

	li := uproto.LeagueInfo{
		LeagueId: leagueID, LeagueName: []byte("Guild"), Level: 3, ChairmanId: aliceID,
		Members: []uproto.LeagueMemberInfo{
			{Roleid: aliceID, Caste: 5, Name: []byte("Alice")},
			{Roleid: bobID, Caste: 1, Name: []byte("Bob")},
		},
		Rights: []uproto.LeagueRightsInfo{{Caste: 5, Rights: 0x7fffffff}, {Caste: 1, Rights: 0}},
	}
	normalizeLeagueInfo(&li)
	setLeagueRepu(&li, leagueKPRepu, 20)
	s.leagues.Put(li)

	getAct := func(roleID int64, us uint32, typ uint8) uproto.GetLeagueActivityRe {
		t.Helper()
		_ = ds.gate.pc.SendProto(uproto.TypeGetLeagueActivity, &uproto.GetLeagueActivity{Roleid: roleID, UclientSid: us, ActivityType: typ})
		var re uproto.GetLeagueActivityRe
		if err := re.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeGetLeagueActivityRe).payload)); err != nil {
			t.Fatal(err)
		}
		return re
	}
	setAct := func(roleID int64, us uint32, typ uint8, line, mapID uint32) {
		_ = ds.gate.pc.SendProto(uproto.TypeSetLeagueActivity, &uproto.SetLeagueActivity{
			Roleid: roleID, UclientSid: us, ActivityType: typ, LineID: line, MapID: mapID})
	}

	// Free war: Bob has no right -> 226, Alice sets it.
	setAct(bobID, bobUS, leagueActFreeWar, 1, 7)
	var sre uproto.SetLeagueActivityRe
	if err := sre.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeSetLeagueActivityRe).payload)); err != nil || sre.Retcode != retLeagueActNoRight {
		t.Fatalf("free war no right: %+v %v", sre, err)
	}
	setAct(aliceID, aliceUS, leagueActFreeWar, 1, 7)
	waitCrossProto(t, ds.gate, uproto.TypeMultiSendProtocol) // league message
	if re := getAct(bobID, bobUS, leagueActFreeWar); re.Retcode != 0 || re.LineID != 1 || re.MapID != 7 || re.OpenState != 1 {
		t.Fatalf("free war info: %+v", re)
	}

	// GS announces a banquet table; Alice asks for a banquet -> that table.
	data := make([]byte, 29)
	data[0] = 1
	binary.LittleEndian.PutUint32(data[1:], 1)
	binary.LittleEndian.PutUint32(data[5:], 200)
	binary.LittleEndian.PutUint32(data[9:], math.Float32bits(5))
	binary.LittleEndian.PutUint32(data[25:], 5) // not a boss mine
	_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{
		Cmd: commonCmdLeagueActivity, P1: 1, P2: 1, P1_64: 1<<32 | 2, P2_64: 77, Data: data})
	time.Sleep(100 * time.Millisecond)
	setAct(aliceID, aliceUS, leagueActBanquet, 0, 0)
	ban := uproto.GetLeagueActivityRe{}
	if err := ban.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeGetLeagueActivityRe).payload)); err != nil {
		t.Fatal(err)
	}
	if ban.LineID != 1 || ban.MapID != 2 || ban.PosX != 5 || ban.OpenState != 0 || ban.ActivityType != leagueActBanquet {
		t.Fatalf("banquet: %+v", ban)
	}

	// Mining check (CommonCommand 4, p1 0): first ok, second refused.
	mine := func(tid int32) int32 {
		t.Helper()
		_ = ds.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{
			Cmd: commonCmdLeagueActivity, P1: 0, P1_64: aliceID, P2: tid})
		var cc uproto.CommonCommand
		for {
			if err := cc.Decode(gnet.NewReader(waitCrossProto(t, ds.line, uproto.TypeCommonCommand).payload)); err != nil {
				t.Fatal(err)
			}
			if cc.Cmd == commonCmdLeagueActReply {
				return cc.P2
			}
		}
	}
	if r := mine(5); r != 0 {
		t.Fatalf("first mining=%d", r)
	}
	if r := mine(5); r != 1 {
		t.Fatalf("second mining=%d", r)
	}

	// Boss: call costs 10 KP, the weekly limit is 1.
	if r := mine(900); r != 0 {
		t.Fatalf("boss call=%d", r)
	}
	got, _ := s.leagues.Get(leagueID)
	if kp := leagueRepu(&got, leagueKPRepu); kp != 10 || got.BossInfos[0].CallNums != 1 {
		t.Fatalf("after boss call kp=%d boss=%+v", kp, got.BossInfos)
	}
	if r := mine(900); r != 5 {
		t.Fatalf("second boss call=%d", r)
	}
	_ = ds.line.pc.SendProto(uproto.TypeGLeagueBossStatus, &uproto.GLeagueBossStatus{
		LeagueID: leagueID, Roleid: aliceID, BossStatus: 1, LineID: 1, MapTid: 2, BossTid: 901, PosX: 3, NpcTid: 55})
	waitCrossProto(t, ds.gate, uproto.TypeWorldChat)
	if r := mine(900); r != 3 {
		t.Fatalf("boss already up=%d", r)
	}
	_ = ds.line.pc.SendProto(uproto.TypeGLeagueBossStatus, &uproto.GLeagueBossStatus{
		LeagueID: leagueID, Roleid: aliceID, BossStatus: 0, LineID: 1, MapTid: 2, BossTid: 901})
	deadline := time.Now().Add(2 * time.Second)
	for {
		got, _ = s.leagues.Get(leagueID)
		if got.BossInfos[0].KillNums == 1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got.BossInfos[0].KillNums != 1 {
		t.Fatalf("boss kill not counted: %+v", got.BossInfos)
	}

	// Free war score: rank 1 gets 30 KP once a day.
	for i := 0; i < 2; i++ {
		_ = ds.line.pc.SendProto(uproto.TypeGLeagueFreeWarScore, &uproto.GLeagueFreeWarScore{
			LeagueScores: []uproto.LeagueFreeWarScore{{LeagueID: leagueID, Score: 50}, {LeagueID: 999, Score: 60}}})
	}
	time.Sleep(200 * time.Millisecond)
	got, _ = s.leagues.Get(leagueID)
	if kp := leagueRepu(&got, leagueKPRepu); kp != 40 {
		t.Fatalf("free war award kp=%d", kp)
	}

	// War map list.
	_ = ds.line.pc.SendProto(uproto.TypeGActiveLeagueWarMap, &uproto.GActiveLeagueWarMap{WorldTid: 9, Active: 1})
	time.Sleep(100 * time.Millisecond)
	_ = ds.gate.pc.SendProto(uproto.TypeGetLeagueWarMapList, &uproto.GetLeagueWarMapList{Roleid: aliceID, UclientSid: aliceUS})
	var wm uproto.GetLeagueWarMapListRe
	if err := wm.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeGetLeagueWarMapListRe).payload)); err != nil || len(wm.MapsTid) != 1 || wm.MapsTid[0] != 9 {
		t.Fatalf("war maps: %+v %v", wm, err)
	}

	// Map owner: common data 0, key high tier 3 + 10000, hex league id.
	s.commonData.mu.Lock()
	if s.commonData.spaces[0] == nil {
		s.commonData.spaces[0] = make(map[int32]cdValue)
	}
	s.commonData.spaces[0][3+cdKeyMapOwnerBase] = cdValue{typ: cdValOctets, data: []byte(strconv.FormatInt(leagueID, 16))}
	s.commonData.mu.Unlock()
	_ = ds.gate.pc.SendProto(uproto.TypeGetAllMapOwnerLeague, &uproto.GetAllMapOwnerLeague{Roleid: aliceID, UclientSid: aliceUS})
	var mo uproto.GetAllMapOwnerLeagueRe
	if err := mo.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeGetAllMapOwnerLeagueRe).payload)); err != nil {
		t.Fatal(err)
	}
	if len(mo.OwnerInfos) != 2 || mo.OwnerInfos[0].MapTid != 2 || mo.OwnerInfos[1].MapTid != 3 || mo.OwnerInfos[0].LeagueID != leagueID {
		t.Fatalf("map owners: %+v", mo.OwnerInfos)
	}
	s.updateMapOwnerLeague()
	var ls uproto.LeagueSync
	if err := ls.Decode(gnet.NewReader(waitCrossProto(t, ds.line, uproto.TypeLeagueSync).payload)); err != nil || ls.Param != leagueSyncParamMapOwner || ls.LeagueId != leagueID {
		t.Fatalf("league sync: %+v %v", ls, err)
	}

	// Daily and weekly resets.
	s.leagueActDaily()
	if r := mine(5); r != 0 {
		t.Fatalf("mining after daily reset=%d", r)
	}
	s.leagueActWeekly(time.Now())
	got, _ = s.leagues.Get(leagueID)
	if leagueRepu(&got, leagueKPRepu) != 0 || got.BossInfos[0].CallNums != 0 || got.BossInfos[0].KillNums != 0 {
		t.Fatalf("weekly reset: kp=%d %+v", leagueRepu(&got, leagueKPRepu), got.BossInfos)
	}
}

func TestMapOwnerBroadcastAndSuppress(t *testing.T) {
	oldDelay := mapOwnerBroadcastDelay
	mapOwnerBroadcastDelay = 50 * time.Millisecond
	t.Cleanup(func() { mapOwnerBroadcastDelay = oldDelay })

	ds := startDualClusterStack(t, 2, false, "")
	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")
	const (
		aliceID  int64  = 4101
		aliceUS  uint32 = 2101
		bobID    int64  = 8201
		bobUS    uint32 = 2102
		leagueID int64  = 0x2345
	)
	seedCrossTestPlayer(t, ds.st, []byte("uid_mo1"), aliceID, "Alice", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_mo2"), bobID, "Bob", 2)
	loginTestPlayer(t, ds, []byte("uid_mo1"), aliceID, aliceUS, ic, oc)
	loginTestPlayer(t, ds, []byte("uid_mo2"), bobID, bobUS, ic, oc)

	s := ds.ctrl
	li := uproto.LeagueInfo{
		LeagueId: leagueID, LeagueName: []byte("Defenders"), Level: 3, ChairmanId: aliceID,
		Members: []uproto.LeagueMemberInfo{{Roleid: aliceID, Caste: 5, Name: []byte("Alice")}},
		Rights:  []uproto.LeagueRightsInfo{{Caste: 5, Rights: 0x7fffffff}},
	}
	normalizeLeagueInfo(&li)
	s.leagues.Put(li)

	// First updateMapOwnerLeague initializes without broadcasting 983.
	s.updateMapOwnerLeague()
	time.Sleep(100 * time.Millisecond)

	// Post-init owner change triggers debounced 983 broadcast to both online players.
	s.commonData.mu.Lock()
	if s.commonData.spaces[0] == nil {
		s.commonData.spaces[0] = make(map[int32]cdValue)
	}
	s.commonData.spaces[0][3+cdKeyMapOwnerBase] = cdValue{typ: cdValOctets, data: []byte(strconv.FormatInt(leagueID, 16))}
	s.commonData.mu.Unlock()
	s.updateMapOwnerLeague()

	got := map[uint32]uproto.GetAllMapOwnerLeagueRe{}
	for len(got) < 2 {
		var re uproto.GetAllMapOwnerLeagueRe
		if err := re.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeGetAllMapOwnerLeagueRe).payload)); err != nil {
			t.Fatal(err)
		}
		got[re.UclientSid] = re
	}
	if len(got[aliceUS].OwnerInfos) != 2 || got[bobUS].OwnerInfos[0].LeagueID != leagueID {
		t.Fatalf("unexpected broadcast: %+v", got)
	}

	// Duplicate 982 from Alice within 120s is suppressed; clear Alice's entry to verify a different sid still gets a reply.
	_ = ds.gate.pc.SendProto(uproto.TypeGetAllMapOwnerLeague, &uproto.GetAllMapOwnerLeague{Roleid: aliceID, UclientSid: aliceUS})
	s.ext.leagueAct.mu.Lock()
	delete(s.ext.leagueAct.ownerPushedSID, bobUS)
	s.ext.leagueAct.mu.Unlock()
	_ = ds.gate.pc.SendProto(uproto.TypeGetAllMapOwnerLeague, &uproto.GetAllMapOwnerLeague{Roleid: bobID, UclientSid: bobUS})
	var re uproto.GetAllMapOwnerLeagueRe
	if err := re.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeGetAllMapOwnerLeagueRe).payload)); err != nil {
		t.Fatal(err)
	}
	if re.UclientSid != bobUS {
		t.Fatalf("expected Alice duplicate 982 to be suppressed and Bob answered, got sid=%d", re.UclientSid)
	}

	// End-of-war transition (Active 1 -> 0) also broadcasts 983 even when owner didn't change.
	s.ext.leagueAct.mu.Lock()
	delete(s.ext.leagueAct.ownerPushedSID, aliceUS)
	delete(s.ext.leagueAct.ownerPushedSID, bobUS)
	s.ext.leagueAct.mu.Unlock()
	_ = ds.line.pc.SendProto(uproto.TypeGActiveLeagueWarMap, &uproto.GActiveLeagueWarMap{WorldTid: 3, Active: 1})
	time.Sleep(50 * time.Millisecond)
	_ = ds.line.pc.SendProto(uproto.TypeGActiveLeagueWarMap, &uproto.GActiveLeagueWarMap{WorldTid: 3, Active: 0})
	got = map[uint32]uproto.GetAllMapOwnerLeagueRe{}
	for len(got) < 2 {
		var re2 uproto.GetAllMapOwnerLeagueRe
		if err := re2.Decode(gnet.NewReader(waitCrossProto(t, ds.gate, uproto.TypeGetAllMapOwnerLeagueRe).payload)); err != nil {
			t.Fatal(err)
		}
		got[re2.UclientSid] = re2
	}
}
