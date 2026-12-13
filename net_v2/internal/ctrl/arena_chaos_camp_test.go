package ctrl

import (
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

func waitProtoMatching(t *testing.T, p *crossTestPeer, wantID uint32, pred func([]byte) bool) crossTestFrame {
	t.Helper()
	deadline := time.After(4 * time.Second)
	for {
		select {
		case fr := <-p.ch:
			if fr.typeID == wantID && (pred == nil || pred(fr.payload)) {
				return fr
			}
		case <-deadline:
			t.Fatalf("timed out waiting for proto %d matching predicate", wantID)
			return crossTestFrame{}
		}
	}
}

func seedLeagueForCampTest(t *testing.T, ds *dualStack, li uproto.LeagueInfo) {
	t.Helper()
	if err := ds.st.WriteTx(func(tx *store.Tx) error {
		return tx.Put("league", uproto.KeyI64(li.LeagueId), encodeMsgLocal(&li))
	}); err != nil {
		t.Fatal(err)
	}
	ds.ctrl.leagues.Put(li)
}

func TestArenaLoadSyncAndGetArenaInfo(t *testing.T) {
	ds := startDualClusterStack(t, 1, false, "")
	roleID := int64(610001)
	aid := []byte("uid_arena_1")
	icKey := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	ocKey := []byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}

	seedTbl := uproto.TopTable{
		Id: arenaTopTID,
		Items: []uproto.TopItem{
			{Roleid: 9001, Name: uproto.EncodeUTF16LE("Other")},
			{Roleid: roleID, Name: uproto.EncodeUTF16LE("ArenaHero")},
		},
	}
	if err := ds.st.WriteTx(func(tx *store.Tx) error {
		return tx.Put("intimetop", uproto.KeyI32(arenaTopTID), encodeMsgLocal(&seedTbl))
	}); err != nil {
		t.Fatal(err)
	}
	ds.ctrl.arena.LoadFromDB()
	if rank := ds.ctrl.arena.GetArenaTopRank(roleID); rank != 2 {
		t.Fatalf("initial GetArenaTopRank = %d, want 2", rank)
	}

	seedCrossTestPlayer(t, ds.st, aid, roleID, "ArenaHero", 1)
	loginTestPlayer(t, ds, aid, roleID, 5101, icKey, ocKey)

	vals := []int32{1, 2, 5, 7, 12, 15, 6, 7, 20, 22, 1}
	raw := make([]byte, len(vals)*4)
	for i, v := range vals {
		binary.LittleEndian.PutUint32(raw[i*4:], uint32(v))
	}
	_ = ds.line.pc.SendProto(uproto.TypeSyncArenaData, &uproto.SyncArenaData{
		Roleid:    roleID,
		ArenaData: raw,
	})

	// Update top table 8002 via onDBFrame pushing roleID to rank 1.
	updatedTbl := uproto.DBUpdateIntimeTop{
		IntimeId: arenaTopTID,
		TopType:  0,
		Table: uproto.TopTable{
			Id: arenaTopTID,
			Items: []uproto.TopItem{
				{Roleid: roleID, Name: uproto.EncodeUTF16LE("ArenaHero")},
				{Roleid: 9001, Name: uproto.EncodeUTF16LE("Other")},
			},
		},
	}
	ds.ctrl.onDBFrame(nil, uproto.TypeDBUpdateIntimeTop, encodeMsgLocal(&updatedTbl))

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && ds.ctrl.arena.TrackedRoles() < 1 {
		time.Sleep(10 * time.Millisecond)
	}
	if ds.ctrl.arena.TrackedRoles() != 1 {
		t.Fatalf("TrackedRoles = %d, want 1", ds.ctrl.arena.TrackedRoles())
	}

	_ = ds.gate.pc.SendProto(uproto.TypeGetArenaInfo, &uproto.GetArenaInfo{
		Roleid:     roleID,
		UclientSid: 5101,
	})
	fr := waitCrossProto(t, ds.gate, uproto.TypeGetArenaInfoRe)
	var re uproto.GetArenaInfoRe
	if err := decodeProto(fr.payload, &re); err != nil {
		t.Fatal(err)
	}
	if re.ArenaRank != 1 || re.ArenaStatus != 2 || re.ArenaDayWin != 5 || re.ArenaDayTotal != 7 ||
		re.ArenaWeekWin != 12 || re.ArenaWeekTotal != 15 || re.ArenaBestDayWin != 6 ||
		re.ArenaBestDayTotal != 7 || re.ArenaBestWeekWin != 20 || re.ArenaBestWeekTotal != 22 ||
		re.ArenaResetTimes != 1 {
		t.Fatalf("unexpected GetArenaInfoRe: %+v", re)
	}
	if got := ds.ctrl.Stats()["arena_tracked_roles"]; got != 1 {
		t.Fatalf("Stats arena_tracked_roles = %v, want 1", got)
	}
}

func TestChaosMazeRegisterEnterLeaveAndStatus(t *testing.T) {
	ds := startDualClusterStack(t, 1, false, "")
	roleID := int64(620001)
	aid := []byte("uid_chaos_1")
	icKey := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	ocKey := []byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}

	// Register second GS line hosting Chaos Maze world 7101.
	line2 := dialCrossTestPeer(t, ds.ctrl.lines.Addr().String())
	_ = line2.pc.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{
		ID:                2,
		PlayerLimit:       3000,
		DataDataVersion:   229089,
		DataStructVersion: 1,
		TaskDataVersion:   231332,
		TaskStructVersion: 101,
	})
	_ = waitCrossProto(t, line2, uproto.TypeLineRegister)

	_ = ds.line.pc.SendProto(uproto.TypeWorldRegister, &uproto.WorldRegister{
		LineID:             1,
		WorldType:          0,
		WorldID:            1,
		WorldTid:           1,
		MaxPlayerCount:     1000,
		LineMaxPlayerCount: 3000,
	})
	_ = line2.pc.SendProto(uproto.TypeChaosMazeRegister, &uproto.ChaosMazeRegister{
		LineID:             2,
		WorldType:          0,
		WorldID:            7101,
		WorldTID:           7101,
		MaxPlayerCount:     500,
		LineMaxPlayerCount: 3000,
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !ds.ctrl.chaosMaze.IsChaosMaze(7101) {
		time.Sleep(10 * time.Millisecond)
	}
	if !ds.ctrl.chaosMaze.IsChaosMaze(7101) {
		t.Fatal("IsChaosMaze(7101) = false after ChaosMazeRegister")
	}

	seedCrossTestPlayer(t, ds.st, aid, roleID, "MazeRunner", 1)
	loginTestPlayer(t, ds, aid, roleID, 5201, icKey, ocKey)

	// Enter Chaos Maze -> PlayerChangeLine must use Reason = 33.
	_ = ds.line.pc.SendProto(uproto.TypePlayerChangeWorld, &uproto.PlayerChangeWorld{
		Roleid:   roleID,
		WorldTid: 7101,
		WorldPos: uproto.UCoordinate{X: 12, Y: 3, Z: 45},
	})
	enterFr := waitCrossProto(t, ds.line, uproto.TypePlayerChangeLine)
	var enterCL uproto.PlayerChangeLine
	if err := decodeProto(enterFr.payload, &enterCL); err != nil {
		t.Fatal(err)
	}
	if enterCL.LineID != 2 || enterCL.WorldTid != 7101 || enterCL.Reason != changeLineReasonChaosMaze {
		t.Fatalf("unexpected ChaosMaze enter PlayerChangeLine: %+v", enterCL)
	}

	// Leave Chaos Maze -> PlayerChangeLine must use Reason = 31 returning to line 1.
	_ = line2.pc.SendProto(uproto.TypeChaosMazeLeave, &uproto.ChaosMazeLeave{Roleid: roleID})
	leaveFr := waitCrossProto(t, ds.line, uproto.TypePlayerChangeLine)
	var leaveCL uproto.PlayerChangeLine
	if err := decodeProto(leaveFr.payload, &leaveCL); err != nil {
		t.Fatal(err)
	}
	if leaveCL.LineID != 1 || leaveCL.Reason != changeLineReasonChaosMazeLeave {
		t.Fatalf("unexpected ChaosMaze leave PlayerChangeLine: %+v", leaveCL)
	}

	// Enter failure clears tracked player; SyncChaosMazeStatus(1) updates status & clears active entries.
	_ = ds.line.pc.SendProto(uproto.TypePlayerChangeWorld, &uproto.PlayerChangeWorld{
		Roleid:   roleID,
		WorldTid: 7101,
	})
	_ = waitCrossProto(t, ds.line, uproto.TypePlayerChangeLine)
	_ = line2.pc.SendProto(uproto.TypeChaosMazeEnterRe, &uproto.ChaosMazeEnterRe{Roleid: roleID, Retcode: 1})
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ds.ctrl.chaosMaze.mu.RLock()
		_, exists := ds.ctrl.chaosMaze.players[roleID]
		ds.ctrl.chaosMaze.mu.RUnlock()
		if !exists {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = ds.line.pc.SendProto(uproto.TypePlayerChangeWorld, &uproto.PlayerChangeWorld{
		Roleid:   roleID,
		WorldTid: 7101,
	})
	_ = waitCrossProto(t, ds.line, uproto.TypePlayerChangeLine)
	_ = line2.pc.SendProto(uproto.TypeSyncChaosMazeStatus, &uproto.SyncChaosMazeStatus{Status: 1})
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && ds.ctrl.chaosMaze.Status() != 1 {
		time.Sleep(10 * time.Millisecond)
	}
	ds.ctrl.chaosMaze.mu.RLock()
	activePlayers := len(ds.ctrl.chaosMaze.players)
	ds.ctrl.chaosMaze.mu.RUnlock()
	if ds.ctrl.chaosMaze.Status() != 1 || activePlayers != 0 {
		t.Fatalf("after SyncChaosMazeStatus(1): status=%d activePlayers=%d", ds.ctrl.chaosMaze.Status(), activePlayers)
	}
	if got := ds.ctrl.Stats()["chaos_maze_layers"]; got != 1 {
		t.Fatalf("Stats chaos_maze_layers = %v, want 1", got)
	}
}

func TestCampStandaloneJoinResourcesAndQueries(t *testing.T) {
	ds := startDualClusterStack(t, 1, false, "")
	leaderID := int64(630001)
	memberID := int64(630002)
	outsiderID := int64(630003)
	icKey := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	ocKey := []byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}

	seedCrossTestPlayer(t, ds.st, []byte("uid_camp_out"), outsiderID, "Outsider", 1)
	loginTestPlayer(t, ds, []byte("uid_camp_out"), outsiderID, 5303, icKey, ocKey)

	seedCrossTestPlayer(t, ds.st, []byte("uid_camp_mem"), memberID, "Member", 1)
	loginTestPlayer(t, ds, []byte("uid_camp_mem"), memberID, 5302, icKey, ocKey)

	seedCrossTestPlayer(t, ds.st, []byte("uid_camp_ldr"), leaderID, "Leader", 1)
	loginTestPlayer(t, ds, []byte("uid_camp_ldr"), leaderID, 5301, icKey, ocKey)

	// 1. Role not in league -> ErrCampNotInLeague.
	_ = ds.gate.pc.SendProto(uproto.TypeJoinCamp, &uproto.JoinCamp{
		Roleid:     outsiderID,
		UclientSid: 5303,
		CampID:     1,
	})
	fr := waitCrossProto(t, ds.gate, uproto.TypeJoinCampRe)
	var joinRe uproto.JoinCampRe
	if err := decodeProto(fr.payload, &joinRe); err != nil {
		t.Fatal(err)
	}
	if joinRe.Retcode != uint32(uproto.ErrCampNotInLeague) {
		t.Fatalf("outsider JoinCamp retcode = %#x, want ErrCampNotInLeague (%#x)", joinRe.Retcode, uint32(uproto.ErrCampNotInLeague))
	}

	// 2. Seed league; plain member -> ErrCampNoPermission.
	leagueID := int64(8001)
	seedLeagueForCampTest(t, ds, uproto.LeagueInfo{
		LeagueId:   leagueID,
		LeagueName: uproto.EncodeUTF16LE("CampLeague"),
		Level:      2,
		ChairmanId: leaderID,
		Members: []uproto.LeagueMemberInfo{
			{Roleid: leaderID, Caste: leagueCasteChairman, Name: uproto.EncodeUTF16LE("Leader")},
			{Roleid: memberID, Caste: leagueCasteMember, Name: uproto.EncodeUTF16LE("Member")},
		},
	})

	_ = ds.gate.pc.SendProto(uproto.TypeJoinCamp, &uproto.JoinCamp{
		Roleid:     memberID,
		UclientSid: 5302,
		CampID:     1,
	})
	fr = waitCrossProto(t, ds.gate, uproto.TypeJoinCampRe)
	if err := decodeProto(fr.payload, &joinRe); err != nil {
		t.Fatal(err)
	}
	if joinRe.Retcode != uint32(uproto.ErrCampNoPermission) {
		t.Fatalf("member JoinCamp retcode = %#x, want ErrCampNoPermission (%#x)", joinRe.Retcode, uint32(uproto.ErrCampNoPermission))
	}

	// 3. Leader joins camp 1 -> ErrSuccess, CampSync pushed, SQLite persisted.
	_ = ds.gate.pc.SendProto(uproto.TypeJoinCamp, &uproto.JoinCamp{
		Roleid:     leaderID,
		UclientSid: 5301,
		CampID:     1,
	})
	fr = waitCrossProto(t, ds.gate, uproto.TypeJoinCampRe)
	if err := decodeProto(fr.payload, &joinRe); err != nil {
		t.Fatal(err)
	}
	if joinRe.Retcode != uint32(uproto.ErrSuccess) {
		t.Fatalf("leader JoinCamp retcode = %d, want 0", joinRe.Retcode)
	}
	syncFr := waitProtoMatching(t, ds.line, uproto.TypeCampSync, func(b []byte) bool {
		var cs uproto.CampSync
		return decodeProto(b, &cs) == nil && cs.Roleid == leaderID && cs.CampID == 1
	})
	_ = syncFr

	var persistedLeague uproto.LeagueInfo
	if err := ds.st.ReadTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("league", uproto.KeyI64(leagueID))
		if err != nil || !ok {
			return err
		}
		return decodeProto(v, &persistedLeague)
	}); err != nil || persistedLeague.CampId != 1 {
		t.Fatalf("persisted league CampId = %d (err=%v), want 1", persistedLeague.CampId, err)
	}

	// 4. Duplicate join -> ErrCampAlreadyJoined.
	_ = ds.gate.pc.SendProto(uproto.TypeJoinCamp, &uproto.JoinCamp{
		Roleid:     leaderID,
		UclientSid: 5301,
		CampID:     2,
	})
	fr = waitCrossProto(t, ds.gate, uproto.TypeJoinCampRe)
	if err := decodeProto(fr.payload, &joinRe); err != nil {
		t.Fatal(err)
	}
	if joinRe.Retcode != uint32(uproto.ErrCampAlreadyJoined) {
		t.Fatalf("repeat JoinCamp retcode = %#x, want ErrCampAlreadyJoined", joinRe.Retcode)
	}

	// 5. Add resources & query info / booms / rank.
	_ = ds.line.pc.SendProto(uproto.TypeGAddCampRes, &uproto.GAddCampRes{
		Roleid: leaderID, CampID: 1, ResType: 2, ResNum: 40,
	})
	_ = waitProtoMatching(t, ds.line, uproto.TypeAllCampScoreSync, func(b []byte) bool {
		var sc uproto.AllCampScoreSync
		return decodeProto(b, &sc) == nil && len(sc.CampScores) >= 2 && sc.CampScores[0].WoodScore == 40
	})
	_ = ds.line.pc.SendProto(uproto.TypeGAddCampRes, &uproto.GAddCampRes{
		Roleid: memberID, CampID: 1, ResType: 3, ResNum: 25,
	})
	_ = waitProtoMatching(t, ds.line, uproto.TypeAllCampScoreSync, func(b []byte) bool {
		var sc uproto.AllCampScoreSync
		return decodeProto(b, &sc) == nil && len(sc.CampScores) >= 2 && sc.CampScores[0].MineScore == 25
	})

	_ = ds.line.pc.SendProto(uproto.TypeGGetCampInfo, &uproto.GGetCampInfo{
		Roleid:       leaderID,
		RewardsState: []uproto.CampRewardState{{RewardState: 1}},
	})
	infoFr := waitCrossProto(t, ds.gate, uproto.TypeGetCampInfoRe)
	var infoRe uproto.GetCampInfoRe
	if err := decodeProto(infoFr.payload, &infoRe); err != nil {
		t.Fatal(err)
	}
	if infoRe.CampRewards.RewardLevel != 1 || infoRe.EndWeek <= 0 || len(infoRe.CampScores) < 2 {
		t.Fatalf("unexpected GetCampInfoRe: %+v", infoRe)
	}

	_ = ds.gate.pc.SendProto(uproto.TypeGetAllCampInfo, &uproto.GetAllCampInfo{
		Roleid: leaderID, UclientSid: 5301,
	})
	allFr := waitCrossProto(t, ds.gate, uproto.TypeGetAllCampInfoRe)
	var allRe uproto.GetAllCampInfoRe
	if err := decodeProto(allFr.payload, &allRe); err != nil {
		t.Fatal(err)
	}
	if len(allRe.CampBoomInfos) != 2 || allRe.CampBoomInfos[0].Boom+allRe.CampBoomInfos[1].Boom != 100 {
		t.Fatalf("unexpected GetAllCampInfoRe booms: %+v", allRe.CampBoomInfos)
	}

	_ = ds.gate.pc.SendProto(uproto.TypeGetCampRoleRank, &uproto.GetCampRoleRank{
		Roleid: leaderID, UclientSid: 5301,
	})
	rankFr := waitCrossProto(t, ds.gate, uproto.TypeGetCampRoleRankRe)
	var rankRe uproto.GetCampRoleRankRe
	if err := decodeProto(rankFr.payload, &rankRe); err != nil {
		t.Fatal(err)
	}
	if rankRe.MyRank.Rank != 1 || rankRe.MyRank.Score != 40 || len(rankRe.RoleRanks) < 2 {
		t.Fatalf("unexpected GetCampRoleRankRe: %+v", rankRe)
	}

	_ = ds.line.pc.SendProto(uproto.TypeGGetAllCampScore, &uproto.GGetAllCampScore{})
	_ = waitCrossProto(t, ds.line, uproto.TypeAllCampScoreSync)
	_ = ds.line.pc.SendProto(uproto.TypeNotifyCampStatus, &uproto.NotifyCampStatus{Status: 1, LineID: 1, InstID: 9})
	_ = ds.line.pc.SendProto(uproto.TypeClearCampRewardState, &uproto.ClearCampRewardState{Roleid: leaderID})

	stats := ds.ctrl.Stats()
	if got := stats["camps_loaded"]; got != 2 {
		t.Fatalf("Stats camps_loaded = %v, want 2", got)
	}
	if unknowns, ok := stats["unknown_ids"].(map[string]uint64); ok && len(unknowns) != 0 {
		t.Fatalf("unexpected unknown_ids: %v", unknowns)
	}
}

func TestCampCrossServerJoinAndSync(t *testing.T) {
	cross := startDualClusterStack(t, 100, true, "")
	home := startDualClusterStack(t, 2, false, cross.ctrl.centralHub.Addr().String())

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && !home.ctrl.CanCross() {
		time.Sleep(15 * time.Millisecond)
	}
	if !home.ctrl.CanCross() {
		t.Fatal("home.CanCross() did not become true")
	}

	// Verify per-platform match size override without disturbing other platform types.
	home.ctrl.platform.SetPlatformMatchSize(PlatformTypeChaosWar, 3)
	home.ctrl.platform.mu.Lock()
	chaosNeed := home.ctrl.platform.matchSizes[PlatformTypeChaosWar]
	defaultNeed := home.ctrl.platform.matchSize
	home.ctrl.platform.mu.Unlock()
	if chaosNeed != 3 || defaultNeed != 2 {
		t.Fatalf("platform match sizes: chaos=%d default=%d, want 3/2", chaosNeed, defaultNeed)
	}

	leaderID := int64(640001)
	leagueID := int64(8002)
	icKey := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	ocKey := []byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}

	seedCrossTestPlayer(t, home.st, []byte("uid_x_camp"), leaderID, "CrossLeader", 2)
	loginTestPlayer(t, home, []byte("uid_x_camp"), leaderID, 5401, icKey, ocKey)
	seedLeagueForCampTest(t, home, uproto.LeagueInfo{
		LeagueId:   leagueID,
		LeagueName: uproto.EncodeUTF16LE("CrossLeague"),
		Level:      2,
		ChairmanId: leaderID,
		Members: []uproto.LeagueMemberInfo{
			{Roleid: leaderID, Caste: leagueCasteChairman, Name: uproto.EncodeUTF16LE("CrossLeader")},
		},
	})

	_ = home.gate.pc.SendProto(uproto.TypeJoinCamp, &uproto.JoinCamp{
		Roleid:     leaderID,
		UclientSid: 5401,
		CampID:     2,
	})
	fr := waitCrossProto(t, home.gate, uproto.TypeJoinCampRe)
	var joinRe uproto.JoinCampRe
	if err := decodeProto(fr.payload, &joinRe); err != nil {
		t.Fatal(err)
	}
	if joinRe.Retcode != uint32(uproto.ErrSuccess) {
		t.Fatalf("cross JoinCamp retcode = %d, want 0", joinRe.Retcode)
	}
	// the GS line gets CampSync but never JoinCampToCentral_Re: gs has no stub for
	// it and closes its ctrl link (status 0x50000) on an unknown protocol
	_ = waitProtoMatching(t, home.line, uproto.TypeCampSync, func(b []byte) bool {
		var cs uproto.CampSync
		return decodeProto(b, &cs) == nil && cs.Roleid == leaderID && cs.CampID == 2
	})
	for drained := false; !drained; {
		select {
		case fr := <-home.line.ch:
			if fr.typeID == uproto.TypeJoinCampToCentralRe {
				t.Fatal("JoinCampToCentral_Re forwarded to a GS line")
			}
		case <-time.After(300 * time.Millisecond):
			drained = true
		}
	}
	if got := home.ctrl.camp.GetCampID(leaderID); got != 2 {
		t.Fatalf("home GetCampID = %d, want 2", got)
	}
	var centralCamp2 bool
	for _, sc := range cross.ctrl.camp.CampScores() {
		if sc.CampID == 2 && sc.CampScore >= 1 {
			centralCamp2 = true
		}
	}
	if !centralCamp2 {
		t.Fatalf("central CampScores missing camp 2 increment: %+v", cross.ctrl.camp.CampScores())
	}

	// g2c_enter_camp_instance (CommonCommand 20 {p1_64 role, p1 camp}) goes to the
	// central as PlayerEnterCamp; central creates the camp instance on cross.line,
	// replies with PlayerEnterCamp_Re, and home sends PlayerChangeCS {flag 1, platform 10}.
	doneCampCreate := make(chan struct{})
	go func() {
		defer close(doneCampCreate)
		fr := waitProtoMatching(t, cross.line, uproto.TypeInstanceCreate, func(b []byte) bool {
			return len(b) > 4
		})
		xid := uint32(fr.payload[0])<<24 | uint32(fr.payload[1])<<16 | uint32(fr.payload[2])<<8 | uint32(fr.payload[3])
		_ = cross.line.pc.SendRPCResponse(uproto.TypeInstanceCreate, xid, &uproto.InstanceCreateRes{Retcode: 0, InstanceID: 9101})
	}()
	_ = home.line.pc.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdEnterCampInst, P1_64: leaderID, P1: 2})
	<-doneCampCreate
	fr = waitCrossProto(t, home.gate, uproto.TypePlayerEnterCampRe)
	var ecRe uproto.PlayerEnterCampRe
	if err := decodeProto(fr.payload, &ecRe); err != nil || ecRe.Roleid != leaderID || ecRe.Retcode != 0 {
		t.Fatalf("PlayerEnterCamp_Re = %+v err=%v", ecRe, err)
	}
	_ = waitProtoMatching(t, home.line, uproto.TypePlayerChangeCS, func(b []byte) bool {
		var m uproto.PlayerChangeCS
		return decodeProto(b, &m) == nil && m.Roleid == leaderID && m.Flag == 1 && m.PlatformType == campPlatformType
	})
}
