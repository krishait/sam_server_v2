package ctrl

import (
	"testing"
	"time"

	"samnet/internal/uproto"
)

func sendGSDebug(s *Server, roleID int64, tid int32, data string) {
	body := encodeMsgLocal(&uproto.DBDebugCommandReq{
		Roleid:  roleID,
		Cmd:     tid,
		Context: []byte(data),
	})
	s.handleGSDebugCommand(nil, body)
}

func TestGSDebugCommandsGateAndRuntimeToggle(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GSDebugCommands = false
	s := NewServer(cfg, NewPermissiveAuthChecker())
	s.roles.SetOnline(&OnlineRole{RoleID: 101, LineID: 1})

	// Disabled initially: 60013 must be ignored.
	sendGSDebug(s, 101, gsDebugSetReturnStatus, "2")
	if st, ok := s.roles.GetReturnStatus(101); !ok || st != 0 {
		t.Fatalf("expected return status unchanged when disabled, got %d (%v)", st, ok)
	}

	// Enable at runtime: 60013 now applies.
	s.SetGSDebugCommands(true)
	if !s.GSDebugCommandsEnabled() {
		t.Fatal("expected GSDebugCommandsEnabled true")
	}
	sendGSDebug(s, 101, gsDebugSetReturnStatus, "3")
	if st, ok := s.roles.GetReturnStatus(101); !ok || st != 3 {
		t.Fatalf("expected return status 3, got %d (%v)", st, ok)
	}
	sendGSDebug(s, 101, gsDebugSetReturnStatus, "")
	if st, _ := s.roles.GetReturnStatus(101); st != 0 {
		t.Fatalf("expected return status reset to 0, got %d", st)
	}
}

func TestGSDebugPlatformRegisterAndCancel(t *testing.T) {
	h := startSwitchHarness(t, 1)
	s := h.srv
	s.SetGSDebugCommands(true)

	const roleID int64 = 500001
	s.roles.SetOnline(&OnlineRole{
		RoleID:     roleID,
		AccountID:  []byte("acc_dbg_plat"),
		Name:       uproto.EncodeUTF16LE("PlatDbg"),
		Level:      60,
		GateSID:    h.gatePID,
		GateID:     1,
		UclientSid: 7701,
		LineID:     1,
	})

	// Invalid args & out-of-range type must not enqueue or send judge.
	sendGSDebug(s, roleID, gsDebugPlatformRegister, "bad")
	sendGSDebug(s, roleID, gsDebugPlatformRegister, "9-100")

	// Valid register sends GPlatformRegisterJudge to line 1.
	sendGSDebug(s, roleID, gsDebugPlatformRegister, "0-100")
	var judge uproto.GPlatformRegisterJudge
	if err := decodeProto(waitFrame(t, h.frames[1], uproto.TypeGPlatformRegisterJudge, "GPlatformRegisterJudge"), &judge); err != nil {
		t.Fatal(err)
	}
	if judge.Roleid != roleID || judge.PlatformType != 0 || judge.TID != 100 {
		t.Fatalf("unexpected judge: %+v", judge)
	}

	// Queue the role directly, then cancel via tid 231 and expect retcode 0x87.
	s.platform.mu.Lock()
	s.platform.addQueueLocked(queueKey{PlatformType: PlatformTypeTeam, TID: 100}, []uproto.PlatformMemberInfo{{
		Roleid:     roleID,
		GateSid:    h.gatePID,
		UclientSid: 7701,
		ClusterID:  s.cfg.ClusterID,
	}})
	s.platform.mu.Unlock()

	sendGSDebug(s, roleID, gsDebugPlatformCancel, "100")
	var cancelRe uproto.PlatformCancelRe
	if err := decodeProto(waitFrame(t, h.gateFr, uproto.TypePlatformCancelRe, "PlatformCancelRe"), &cancelRe); err != nil {
		t.Fatal(err)
	}
	if cancelRe.Retcode != 0x87 || cancelRe.Roleid != roleID || cancelRe.TID != 100 {
		t.Fatalf("unexpected cancelRe: %+v", cancelRe)
	}
	if n := s.platform.QueueCount(); n != 0 {
		t.Fatalf("expected queue empty after tid 231, got %d", n)
	}
}

func TestGSDebugArenaSnapshotAndNoops(t *testing.T) {
	// Non-central ignores tid 500.
	localCfg := DefaultConfig()
	localCfg.CentralCS = false
	localCfg.GSDebugCommands = true
	ls := NewServer(localCfg, NewPermissiveAuthChecker())
	ls.arena.UpdateTopTable(uproto.TopTable{Id: arenaTopTID, Items: []uproto.TopItem{{Roleid: 1, Value: 10}}})
	sendGSDebug(ls, 1, gsDebugArenaSnapshot, "")
	if len(ls.arena.snapshotTable.Items) != 0 {
		t.Fatal("non-central must ignore tid 500")
	}

	// Central copies 8002 -> 8003 preserving previous rank as Oldrank.
	cfg := DefaultConfig()
	cfg.CentralCS = true
	cfg.GSDebugCommands = true
	s := NewServer(cfg, NewPermissiveAuthChecker())
	s.db = nil
	s.arena.UpdateTopTable(uproto.TopTable{
		Id:    arenaSnapshotTopTID,
		Items: []uproto.TopItem{{Roleid: 10, Value: 5}, {Roleid: 20, Value: 4}},
	})
	s.arena.UpdateTopTable(uproto.TopTable{
		Id:    arenaTopTID,
		Items: []uproto.TopItem{{Roleid: 20, Value: 9}, {Roleid: 30, Value: 8}},
	})
	sendGSDebug(s, 1, gsDebugArenaSnapshot, "")
	s.arena.mu.RLock()
	items := append([]uproto.TopItem(nil), s.arena.snapshotTable.Items...)
	s.arena.mu.RUnlock()
	if len(items) != 2 || items[0].Roleid != 20 || items[0].Oldrank != 2 || items[1].Roleid != 30 || items[1].Oldrank != 0 {
		t.Fatalf("unexpected arena snapshot: %+v", items)
	}

	// No-op tids 501 / 502 must not panic.
	sendGSDebug(s, 1, gsDebugGateNoop1, "")
	sendGSDebug(s, 1, gsDebugGateNoop2, "")
}

func TestGSDebugPvpAwardAndFreshTop(t *testing.T) {
	h := startSwitchHarness(t, 1)
	s := h.srv
	s.SetGSDebugCommands(true)

	// tid 600 enables and "0" disables.
	sendGSDebug(s, 1, gsDebugPvpDailyAward, "")
	if !s.pvpLadder.DailyAwardDebugEnabled() {
		t.Fatal("expected pvp daily award debug enabled")
	}
	sendGSDebug(s, 1, gsDebugPvpDailyAward, "0")
	if s.pvpLadder.DailyAwardDebugEnabled() {
		t.Fatal("expected pvp daily award debug disabled")
	}

	// tid 601 refreshes snapshot tables when loaded.
	s.tops.mu.Lock()
	s.tops.loaded = true
	s.tops.intimeTables[1] = &uproto.TopTable{Id: 1, Items: []uproto.TopItem{{Roleid: 42, Value: 99}}}
	s.tops.mu.Unlock()

	sendGSDebug(s, 1, gsDebugFreshIntimeTop, "")
	var notify uproto.TopTableRefreshNotify
	if err := decodeProto(waitFrame(t, h.frames[1], uproto.TypeTopTableRefreshNotify, "TopTableRefreshNotify"), &notify); err != nil {
		t.Fatal(err)
	}
	if notify.TopTypeMask != topMaskHourly {
		t.Fatalf("unexpected mask: 0x%x", notify.TopTypeMask)
	}
	s.tops.mu.RLock()
	snap := s.tops.snapshotTables[2001]
	s.tops.mu.RUnlock()
	if snap == nil || len(snap.Items) != 1 || snap.Items[0].Roleid != 42 {
		t.Fatalf("unexpected snapshot 2001: %+v", snap)
	}
}

func TestGSDebugCampAndInstanceCommands(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GSDebugCommands = true
	s := NewServer(cfg, NewPermissiveAuthChecker())
	s.db = nil

	// tid 1002 bypasses level < 50 & chairman checks.
	const leaderID, memberID, freeID, leagueID int64 = 1001, 1002, 1003, 9001
	s.leagues.Put(uproto.LeagueInfo{
		LeagueId:   leagueID,
		ChairmanId: leaderID,
		Members: []uproto.LeagueMemberInfo{
			{Roleid: leaderID, Caste: leagueCasteChairman, Level: 10},
			{Roleid: memberID, Caste: leagueCasteMember, Level: 10},
		},
	})
	s.roles.SetOnline(&OnlineRole{RoleID: memberID, Level: 10})
	sendGSDebug(s, memberID, gsDebugJoinCamp, "2")
	if got := s.camp.GetCampID(memberID); got != 2 {
		t.Fatalf("expected member in camp 2 via tid 1002, got %d", got)
	}

	// tid 1003 shifts EndWeek and resets on empty.
	baseWeek := s.camp.EndWeek()
	sendGSDebug(s, memberID, gsDebugCampWeekOffset, "3")
	if got := s.camp.EndWeek(); got != baseWeek+3 {
		t.Fatalf("expected EndWeek %d, got %d", baseWeek+3, got)
	}
	sendGSDebug(s, memberID, gsDebugCampWeekOffset, "")
	if got := s.camp.EndWeek(); got != baseWeek {
		t.Fatalf("expected EndWeek reset to %d, got %d", baseWeek, got)
	}

	// tid 1006 adds free role and moves between camps.
	sendGSDebug(s, 0, gsDebugCampAddFreeRole, "1-1003")
	if got := s.camp.GetCampID(freeID); got != 1 {
		t.Fatalf("expected free role in camp 1, got %d", got)
	}
	sendGSDebug(s, freeID, gsDebugCampAddFreeRole, "2")
	if got := s.camp.GetCampID(freeID); got != 2 {
		t.Fatalf("expected free role moved to camp 2, got %d", got)
	}
	s.camp.mu.RLock()
	inCamp1 := containsI64(s.camp.localCamps[1].Roles, freeID)
	inCamp2 := containsI64(s.camp.localCamps[2].Roles, freeID)
	s.camp.mu.RUnlock()
	if inCamp1 || !inCamp2 {
		t.Fatalf("expected free role only in camp 2 (camp1=%v camp2=%v)", inCamp1, inCamp2)
	}

	// tid 1004 and 1007 on central ctrl.
	cCfg := DefaultConfig()
	cCfg.CentralCS = true
	cCfg.GSDebugCommands = true
	cs := NewServer(cCfg, NewPermissiveAuthChecker())
	cs.db = nil
	cs.camp.mu.Lock()
	cs.camp.camps[1] = uproto.CentralCampInfo{CampId: 1, CampScore: 55, Boom: 100}
	cs.camp.mu.Unlock()
	sendGSDebug(cs, 1, gsDebugCentralCampClear, "")
	deadline := time.Now().Add(2 * time.Second)
	for {
		cs.camp.mu.RLock()
		score := cs.camp.camps[1].CampScore
		cs.camp.mu.RUnlock()
		if score == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("central camp not cleared, score=%d", score)
		}
		time.Sleep(10 * time.Millisecond)
	}

	cm := cs.campInstMgr()
	cm.mu.Lock()
	cm.lines[2] = map[uint32]*campInstInfo{
		77: {
			LineID: 2,
			InstID: 77,
			Camp1:  map[int64]campRoleInfo{888: {Camp: 1, SrcCluster: 1}},
			Camp2:  map[int64]campRoleInfo{},
		},
	}
	cm.roleToInst[888] = campInstKey{LineID: 2, InstID: 77}
	cm.mu.Unlock()

	sendGSDebug(cs, 1, gsDebugCampInstClose, "2-77")
	cm.mu.RLock()
	_, roleLeft := cm.roleToInst[888]
	_, instLeft := cm.lines[2][77]
	cm.mu.RUnlock()
	if roleLeft || instLeft {
		t.Fatalf("expected camp instance closed (roleLeft=%v instLeft=%v)", roleLeft, instLeft)
	}
}
