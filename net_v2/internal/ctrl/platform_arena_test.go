package ctrl

import (
	"os"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

func TestArenaScoreAndPool(t *testing.T) {
	// no week games: (level/10)*36, level capped at 99
	if s := arenaScore(arenaRoleStats{}, 85); s != 288 {
		t.Fatalf("score lv85 = %v", s)
	}
	if s := arenaScore(arenaRoleStats{}, 150); s != 324 {
		t.Fatalf("score lv150 = %v", s)
	}
	// 6 wins of 8: 288 + (6-2)*36/64
	if s := arenaScore(arenaRoleStats{WeekWin: 6, WeekTotal: 8}, 85); s != 288+float32(4*36)/64 {
		t.Fatalf("score 6/8 = %v", s)
	}
	// 1 win of 5: 288 + (1-4)*16/25
	if s := arenaScore(arenaRoleStats{WeekWin: 1, WeekTotal: 5}, 85); s != 288+float32(-3*16)/25 {
		t.Fatalf("score 1/5 = %v", s)
	}
	for _, c := range [][2]int32{{0, 1}, {97, 1}, {98, 2}, {288, 192}, {383, 287}, {384, 288}, {900, 288}} {
		if got := arenaPool(c[0]); got != c[1] {
			t.Errorf("arenaPool(%d) = %d, want %d", c[0], got, c[1])
		}
	}
	if weekdayTimeSec(0xff0c0000) != 12*3600 || weekdayTimeSec(0x00160203) != 22*3600+2*60+3 {
		t.Fatal("weekday time")
	}
	tpl := arenaTemplate{open: [][2]int32{{12 * 3600, 14 * 3600}, {20 * 3600, 22 * 3600}}}
	day := time.Date(2026, 12, 8, 0, 0, 0, 0, time.Local)
	for h, want := range map[int]bool{11: false, 12: true, 13: true, 14: false, 19: false, 20: true, 21: true, 22: false} {
		if tpl.arenaOpen(day.Add(time.Duration(h)*time.Hour)) != want {
			t.Errorf("open at %d:00 != %v", h, want)
		}
	}
}

func TestArenaTemplateFromData(t *testing.T) {
	p := os.Getenv("GAMEDATA_BASE")
	if p == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(p)
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := arenaTemplateFrom(el)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("arena tid=%d open=%v", tpl.tid, tpl.open)
	if tpl.tid <= 0 || len(tpl.open) == 0 {
		t.Fatalf("template %+v", tpl)
	}
}

func arenaTestHome(t *testing.T) (*dualStack, *crossTestPeer) {
	t.Helper()
	addr, peers := fakeCentral(t)
	home := startDualClusterStack(t, 2, false, addr)
	var central *crossTestPeer
	select {
	case central = <-peers:
	case <-time.After(4 * time.Second):
		t.Fatal("home ctrl did not connect to central")
	}
	deadline := time.Now().Add(4 * time.Second)
	for !home.ctrl.CanCross() {
		if time.Now().After(deadline) {
			t.Fatal("home never became CanCross")
		}
		time.Sleep(15 * time.Millisecond)
	}
	pm := home.ctrl.platform
	pm.arena.templOnce.Do(func() {})
	pm.arena.templ = arenaTemplate{tid: 4301, open: [][2]int32{{12 * 3600, 14 * 3600}}}
	pm.arena.now = func() time.Time { return time.Date(2026, 12, 8, 12, 30, 0, 0, time.Local) }
	return home, central
}

func TestArenaSoloRegisterGoesToCentral(t *testing.T) {
	home, central := arenaTestHome(t)
	aid := []byte("uid_arena")
	roleID := int64(610001)
	seedCrossTestPlayer(t, home.st, aid, roleID, "ArenaHero", 2)
	loginTestPlayer(t, home, aid, roleID, 9201, nil, nil)
	home.ctrl.arena.mu.Lock()
	home.ctrl.arena.roles[roleID] = arenaRoleStats{Status: 1, WeekWin: 6, WeekTotal: 8}
	home.ctrl.arena.mu.Unlock()

	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid: roleID, PlatformType: PlatformTypeArena, TID: 1, UclientSid: 9201,
	})
	jfr := waitCrossProto(t, home.line, uproto.TypeGPlatformRegisterJudge)
	var judge uproto.GPlatformRegisterJudge
	if decodeProto(jfr.payload, &judge) != nil || judge.TID != 4301 || judge.PlatformType != PlatformTypeArena || judge.Roleid != roleID {
		t.Fatalf("judge = %+v", judge)
	}
	_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{
		Roleid: roleID, RegID: judge.RegID, PlatformType: PlatformTypeArena, TID: 4301,
	})
	rfr := waitCrossProto(t, central, uproto.TypePlatformRegister)
	var reg uproto.PlatformRegister
	if err := decodeProto(rfr.payload, &reg); err != nil {
		t.Fatal(err)
	}
	o, _ := home.ctrl.roles.GetOnline(roleID)
	wantScore := int32(arenaScore(arenaRoleStats{Status: 1, WeekWin: 6, WeekTotal: 8}, int(o.Level)))
	if reg.Roleid != roleID || reg.PlatformType != 1 || reg.TID != 4301 || reg.ClusterID != 2 ||
		reg.PoolID != arenaPool(wantScore) || len(reg.MemberList) != 1 || reg.MemberList[0].Score != wantScore {
		t.Fatalf("central PlatformRegister = %+v", reg)
	}

	_ = central.pc.SendProto(uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
		Roleid: roleID, PlatformType: 1, TID: 4301, PoolID: reg.PoolID, ClusterID: 2, MemberList: reg.MemberList,
	})
	gfr := waitCrossProto(t, home.gate, uproto.TypePlatformRegisterRe)
	var gre uproto.PlatformRegisterRe
	if decodeProto(gfr.payload, &gre) != nil || gre.Retcode != 0 || gre.UclientSid != 9201 {
		t.Fatalf("gate PlatformRegister_Re = %+v", gre)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !home.ctrl.platform.battle.has(roleID, 1, 0) {
		if time.Now().After(deadline) {
			t.Fatal("not registered cross")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// a second register is refused: registered cross (0x76)
	_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
		Roleid: roleID, PlatformType: PlatformTypeArena, TID: 1, UclientSid: 9201,
	})
	efr := waitCrossProto(t, home.gate, uproto.TypePlatformRegisterRe)
	if decodeProto(efr.payload, &gre) != nil || gre.Retcode != errArenaRegistered {
		t.Fatalf("second register = %+v", gre)
	}

	_ = home.gate.pc.SendProto(uproto.TypePlatformCancel, &uproto.PlatformCancel{Roleid: roleID, PlatformType: 1, TID: 4301, UclientSid: 9201})
	lfr := waitCrossProto(t, central, uproto.TypePlatformPlayerLeave)
	var leave uproto.PlatformPlayerLeave
	if decodeProto(lfr.payload, &leave) != nil || leave.Roleid != roleID || leave.PlatformType != 1 || leave.TID != 4301 || leave.Flag != 1 {
		t.Fatalf("PlatformPlayerLeave = %+v", leave)
	}
}

func TestArenaRegisterRefusals(t *testing.T) {
	home, central := arenaTestHome(t)
	aid := []byte("uid_arena2")
	roleID := int64(610002)
	seedCrossTestPlayer(t, home.st, aid, roleID, "ArenaTwo", 2)
	loginTestPlayer(t, home, aid, roleID, 9202, nil, nil)
	expect := func(ret int32) {
		t.Helper()
		_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
			Roleid: roleID, PlatformType: PlatformTypeArena, TID: 1, UclientSid: 9202,
		})
		fr := waitCrossProto(t, home.gate, uproto.TypePlatformRegisterRe)
		var re uproto.PlatformRegisterRe
		if decodeProto(fr.payload, &re) != nil || re.Retcode != ret {
			t.Fatalf("want ret %#x, got %+v", ret, re)
		}
	}
	// no arena data synced yet: status 0
	expect(errArenaStatus)
	home.ctrl.arena.mu.Lock()
	home.ctrl.arena.roles[roleID] = arenaRoleStats{Status: 1, DayWin: 2, DayTotal: 5}
	home.ctrl.arena.mu.Unlock()
	expect(errArenaDayLimit) // 3 losses today
	home.ctrl.arena.mu.Lock()
	home.ctrl.arena.roles[roleID] = arenaRoleStats{Status: 2}
	home.ctrl.arena.mu.Unlock()
	home.ctrl.platform.arenaOnSyncRoleData(roleID, 3)
	expect(errArenaInInstance)
	home.ctrl.platform.arenaOnSyncRoleData(roleID, 1)
	home.ctrl.platform.arena.now = func() time.Time { return time.Date(2026, 12, 8, 15, 0, 0, 0, time.Local) }
	expect(errArenaNotOpen)
	select {
	case fr := <-central.ch:
		if fr.typeID == uproto.TypePlatformRegister || fr.typeID == uproto.TypePlatformMoveToCross {
			t.Fatalf("refused register reached central: %d", fr.typeID)
		}
	case <-time.After(150 * time.Millisecond):
	}
}

func arenaTestTeam(home *dualStack, leader int64, members ...int64) int64 {
	tm := home.ctrl.teams
	tm.mu.Lock()
	defer tm.mu.Unlock()
	id := tm.allocTeamIDLocked()
	t := &TeamInfo{
		ID: id, LeaderID: leader, Members: append([]int64{leader}, members...),
		MemberSnapshots: map[int64]uproto.TeamMember{}, MemberStatus: map[int64]uproto.TeamMemberInfo{},
		OfflineSince: map[int64]time.Time{}, InstMembers: map[int64]bool{},
	}
	tm.teams[id] = t
	for _, m := range t.Members {
		tm.roleTeam[m] = id
	}
	return id
}

func TestArenaTeamRegisterAndDisband(t *testing.T) {
	home, central := arenaTestHome(t)
	const leader, mate = int64(620001), int64(620002)
	seedCrossTestPlayer(t, home.st, []byte("uid_al"), leader, "Lead", 2)
	seedCrossTestPlayer(t, home.st, []byte("uid_am"), mate, "Mate", 2)
	loginTestPlayer(t, home, []byte("uid_al"), leader, 9301, nil, nil)
	loginTestPlayer(t, home, []byte("uid_am"), mate, 9302, nil, nil)
	ls := arenaRoleStats{Status: 1, WeekWin: 6, WeekTotal: 8}
	ms := arenaRoleStats{Status: 2, WeekWin: 1, WeekTotal: 5, DayWin: 5, DayTotal: 5}
	home.ctrl.arena.mu.Lock()
	home.ctrl.arena.roles[leader] = ls
	home.ctrl.arena.roles[mate] = ms
	home.ctrl.arena.mu.Unlock()
	teamID := arenaTestTeam(home, leader, mate)

	register := func() {
		_ = home.gate.pc.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{
			Roleid: leader, PlatformType: PlatformTypeArena, TID: 1, TeamID: teamID, UclientSid: 9301,
		})
	}
	// the mate won 5 today: 0x82 to the whole team
	register()
	seen := map[uint32]bool{}
	for i := 0; i < 2; i++ {
		fr := waitCrossProto(t, home.gate, uproto.TypePlatformRegisterRe)
		var re uproto.PlatformRegisterRe
		if decodeProto(fr.payload, &re) != nil || re.Retcode != errArenaMemberDayLimit || re.ErrRole != mate {
			t.Fatalf("day limit reply %+v", re)
		}
		seen[re.UclientSid] = true
	}
	if !seen[9301] || !seen[9302] {
		t.Fatalf("day limit not sent to both: %v", seen)
	}

	ms.DayWin, ms.DayTotal = 1, 2
	home.ctrl.arena.mu.Lock()
	home.ctrl.arena.roles[mate] = ms
	home.ctrl.arena.mu.Unlock()
	register()
	judges := map[int64]int32{}
	for i := 0; i < 2; i++ {
		fr := waitCrossProto(t, home.line, uproto.TypeGPlatformRegisterJudge)
		var j uproto.GPlatformRegisterJudge
		_ = decodeProto(fr.payload, &j)
		if j.TID != 4301 {
			t.Fatalf("judge %+v", j)
		}
		judges[j.Roleid] = j.RegID
	}
	if len(judges) != 2 || judges[leader] != judges[mate] {
		t.Fatalf("judges %v", judges)
	}
	for _, id := range []int64{mate, leader} {
		_ = home.line.pc.SendProto(uproto.TypeGPlatformRegisterJudgeRe, &uproto.GPlatformRegisterJudgeRe{
			Roleid: id, RegID: judges[id], PlatformType: PlatformTypeArena, TID: 4301,
		})
	}
	rfr := waitCrossProto(t, central, uproto.TypePlatformRegister)
	var reg uproto.PlatformRegister
	if err := decodeProto(rfr.payload, &reg); err != nil {
		t.Fatal(err)
	}
	lo, _ := home.ctrl.roles.GetOnline(leader)
	mo, _ := home.ctrl.roles.GetOnline(mate)
	maxLv := int(lo.Level)
	if int(mo.Level) > maxLv {
		maxLv = int(mo.Level)
	}
	avg := (arenaScore(ls, maxLv) + arenaScore(ms, maxLv)) / 2
	if reg.Roleid != leader || reg.TeamID != teamID || len(reg.MemberList) != 2 || reg.PoolID != arenaPool(int32(avg)) {
		t.Fatalf("central register %+v (avg %v)", reg, avg)
	}

	_ = central.pc.SendProto(uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
		Roleid: leader, PlatformType: 1, TID: 4301, PoolID: reg.PoolID, TeamID: teamID, ClusterID: 2, MemberList: reg.MemberList,
	})
	for i := 0; i < 2; i++ {
		waitCrossProto(t, home.gate, uproto.TypePlatformRegisterRe)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		home.ctrl.platform.arena.mu.Lock()
		ok := home.ctrl.platform.arena.teams[teamID]
		home.ctrl.platform.arena.mu.Unlock()
		if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("team not registered cross")
		}
		time.Sleep(10 * time.Millisecond)
	}

	tm := home.ctrl.teams
	tm.mu.Lock()
	tm.dismissLocked(tm.teams[teamID], 0)
	tm.mu.Unlock()
	dfr := waitCrossProto(t, central, uproto.TypePlatformTeamDisband)
	var d uproto.PlatformTeamDisband
	if decodeProto(dfr.payload, &d) != nil || d.TeamID != teamID || d.PlatformType != 1 || d.ClusterID != 2 || d.Flag != 1 {
		t.Fatalf("PlatformTeamDisband = %+v", d)
	}
}
