package ctrl

import (
	"encoding/binary"
	"log"
	"sync"
	"time"

	"samnet/internal/uproto"
)

const (
	arenaTopTID         int32 = 8002
	arenaSnapshotTopTID int32 = 8003
)

type arenaRoleStats struct {
	Version       int32
	Status        int32
	DayWin        int32
	DayTotal      int32
	WeekWin       int32
	WeekTotal     int32
	BestDayWin    int32
	BestDayTotal  int32
	BestWeekWin   int32
	BestWeekTotal int32
	ResetTimes    int32
}

// ArenaManager tracks per-role team-arena stats (`SyncArenaData`) and the arena
// leaderboard tables (`8002`/`8003`) to answer `GetArenaInfo`.
type ArenaManager struct {
	srv *Server

	mu            sync.RWMutex
	roles         map[int64]arenaRoleStats
	topTable      uproto.TopTable
	snapshotTable uproto.TopTable
	loaded        bool

	awards arenaAwards // arena_award.go
}

func newArenaManager(srv *Server) *ArenaManager {
	return &ArenaManager{
		srv:   srv,
		roles: make(map[int64]arenaRoleStats),
	}
}

// LoadFromDB fetches arena leaderboard tables 8002 and 8003 via DBArenaTopLoad (870).
func (m *ArenaManager) LoadFromDB() {
	if m == nil || m.srv == nil || m.srv.db == nil {
		return
	}
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBArenaTopLoad, &uproto.DBArenaTopLoadReq{
		TopTid:      arenaTopTID,
		SnapshotTid: arenaSnapshotTopTID,
	}, 10*time.Second)
	if err != nil {
		log.Printf("ctrl[arena] LoadFromDB failed: %v", err)
		return
	}
	var res uproto.DBArenaTopLoadRes
	if decodeProto(resBytes, &res) != nil || res.Retcode != uproto.ErrSuccess {
		return
	}
	m.mu.Lock()
	if res.TopTable.Id == 0 {
		res.TopTable.Id = arenaTopTID
	}
	if res.SnapshotTable.Id == 0 {
		res.SnapshotTable.Id = arenaSnapshotTopTID
	}
	m.topTable = cloneTopTable(&res.TopTable)
	m.snapshotTable = cloneTopTable(&res.SnapshotTable)
	m.loaded = true
	m.mu.Unlock()
}

// UpdateTopTable updates cached arena leaderboards when DB pushes table 8002 or 8003.
func (m *ArenaManager) UpdateTopTable(tbl uproto.TopTable) {
	if m == nil {
		return
	}
	switch tbl.Id {
	case arenaTopTID:
		m.mu.Lock()
		m.topTable = cloneTopTable(&tbl)
		m.mu.Unlock()
	case arenaSnapshotTopTID:
		m.mu.Lock()
		m.snapshotTable = cloneTopTable(&tbl)
		m.mu.Unlock()
	}
}

// DebugFreshSnapshot copies arena leaderboard 8002 into snapshot table 8003,
// preserving previous ranks as Oldrank, mirrors it into IntimeTopManager, and
// persists asynchronously to DB.
func (m *ArenaManager) DebugFreshSnapshot() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	prev := make(map[int64]int32, len(m.snapshotTable.Items))
	for i := range m.snapshotTable.Items {
		prev[m.snapshotTable.Items[i].Roleid] = int32(i + 1)
	}
	snap := cloneTopTable(&m.topTable)
	snap.Id = arenaSnapshotTopTID
	snap.Time = time.Now().Unix()
	for i := range snap.Items {
		snap.Items[i].Oldrank = prev[snap.Items[i].Roleid]
	}
	m.snapshotTable = cloneTopTable(&snap)
	m.mu.Unlock()

	if m.srv != nil && m.srv.tops != nil {
		m.srv.tops.mu.Lock()
		m.srv.tops.snapshotTables[arenaSnapshotTopTID] = func() *uproto.TopTable {
			cp := cloneTopTable(&snap)
			return &cp
		}()
		m.srv.tops.taken[arenaSnapshotTopTID] = true
		m.srv.tops.dirty[arenaSnapshotTopTID] = true
		m.srv.tops.mu.Unlock()
	}
	if m.srv != nil && m.srv.db != nil {
		go func(tbl uproto.TopTable) {
			_, _ = m.srv.db.CallRPCSync(uproto.TypeDBPutTopTable, &uproto.DBPutTopTableReq{
				Table:   tbl,
				TopType: 0,
				Isend:   0,
			}, 10*time.Second)
		}(cloneTopTable(&snap))
	}
	return len(snap.Items)
}

// GetArenaTopRank returns the 1-based rank of roleID in arena leaderboard 8002, or 0 if unranked.
func (m *ArenaManager) GetArenaTopRank(roleID int64) int32 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range m.topTable.Items {
		if m.topTable.Items[i].Roleid == roleID {
			return int32(i + 1)
		}
	}
	return 0
}

// TrackedRoles returns how many roles have synced arena stats in memory.
func (m *ArenaManager) TrackedRoles() int {
	m.mu.RLock()
	n := len(m.roles)
	m.mu.RUnlock()
	return n
}

// HandleSyncArenaData decodes GS SyncArenaData (151): 11 little-endian int32 fields.
func (m *ArenaManager) HandleSyncArenaData(body []byte) {
	var msg uproto.SyncArenaData
	if decodeProto(body, &msg) != nil || msg.Roleid <= 0 {
		return
	}
	if len(msg.ArenaData) < 44 {
		return
	}
	b := msg.ArenaData
	stats := arenaRoleStats{
		Version:       int32(binary.LittleEndian.Uint32(b[0:4])),
		Status:        int32(binary.LittleEndian.Uint32(b[4:8])),
		DayWin:        int32(binary.LittleEndian.Uint32(b[8:12])),
		DayTotal:      int32(binary.LittleEndian.Uint32(b[12:16])),
		WeekWin:       int32(binary.LittleEndian.Uint32(b[16:20])),
		WeekTotal:     int32(binary.LittleEndian.Uint32(b[20:24])),
		BestDayWin:    int32(binary.LittleEndian.Uint32(b[24:28])),
		BestDayTotal:  int32(binary.LittleEndian.Uint32(b[28:32])),
		BestWeekWin:   int32(binary.LittleEndian.Uint32(b[32:36])),
		BestWeekTotal: int32(binary.LittleEndian.Uint32(b[36:40])),
		ResetTimes:    int32(binary.LittleEndian.Uint32(b[40:44])),
	}
	m.mu.Lock()
	m.roles[msg.Roleid] = stats
	m.mu.Unlock()
}

// HandleGetArenaInfo answers Gate GetArenaInfo (664) with GetArenaInfo_Re (665).
func (m *ArenaManager) HandleGetArenaInfo(p *PeerConn, body []byte) {
	var msg uproto.GetArenaInfo
	if decodeProto(body, &msg) != nil {
		return
	}
	online, ok := m.srv.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	m.mu.RLock()
	stats := m.roles[msg.Roleid]
	m.mu.RUnlock()

	re := &uproto.GetArenaInfoRe{
		Roleid:             msg.Roleid,
		ArenaRank:          m.GetArenaTopRank(msg.Roleid),
		ArenaStatus:        stats.Status,
		ArenaDayWin:        stats.DayWin,
		ArenaDayTotal:      stats.DayTotal,
		ArenaWeekWin:       stats.WeekWin,
		ArenaWeekTotal:     stats.WeekTotal,
		ArenaBestDayWin:    stats.BestDayWin,
		ArenaBestDayTotal:  stats.BestDayTotal,
		ArenaBestWeekWin:   stats.BestWeekWin,
		ArenaBestWeekTotal: stats.BestWeekTotal,
		ArenaResetTimes:    stats.ResetTimes,
		UclientSid:         msg.UclientSid,
	}
	if re.UclientSid == 0 {
		re.UclientSid = online.UclientSid
	}
	if online.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeGetArenaInfoRe, re)
		return
	}
	if p != nil {
		_ = p.SendProto(uproto.TypeGetArenaInfoRe, re)
	}
}

type chaosReturnPos struct {
	lineID   int32
	worldTID int32
	pos      uproto.UCoordinate
}

// ChaosMazeManager tracks Chaos Maze layers, event status, and player entry/return state.
type ChaosMazeManager struct {
	srv *Server

	mu           sync.RWMutex
	gateWorldTID int32
	gateLineID   int32
	status       int32
	layers       map[int32]int32 // worldTID -> lineID
	players      map[int64]int32 // roleID -> dst worldTID
	savedReturn  map[int64]chaosReturnPos
}

func newChaosMazeManager(srv *Server) *ChaosMazeManager {
	return &ChaosMazeManager{
		srv:         srv,
		layers:      make(map[int32]int32),
		players:     make(map[int64]int32),
		savedReturn: make(map[int64]chaosReturnPos),
	}
}

// HandleRegister processes ChaosMazeRegister (4001) from a GS line.
func (m *ChaosMazeManager) HandleRegister(body []byte) {
	var msg uproto.ChaosMazeRegister
	if decodeProto(body, &msg) != nil || msg.WorldTID <= 0 || msg.LineID <= 0 {
		return
	}
	m.mu.Lock()
	if m.gateWorldTID == 0 {
		m.gateWorldTID = msg.WorldTID
		m.gateLineID = msg.LineID
	}
	m.layers[msg.WorldTID] = msg.LineID
	m.mu.Unlock()

	if m.srv != nil && m.srv.worlds != nil {
		m.srv.worlds.Register(&uproto.WorldRegister{
			LineID:             msg.LineID,
			WorldType:          msg.WorldType,
			WorldID:            msg.WorldID,
			WorldTid:           msg.WorldTID,
			WorldPriority:      msg.WorldPriority,
			PlayerCount:        msg.PlayerCount,
			MaxPlayerCount:     msg.MaxPlayerCount,
			LinePlayerCount:    msg.LinePlayerCount,
			LineMaxPlayerCount: msg.LineMaxPlayerCount,
		})
	}
}

// HandleSyncStatus processes SyncChaosMazeStatus (4003). Non-zero status clears active players.
func (m *ChaosMazeManager) HandleSyncStatus(body []byte) {
	var msg uproto.SyncChaosMazeStatus
	if decodeProto(body, &msg) != nil {
		return
	}
	m.mu.Lock()
	m.status = msg.Status
	if msg.Status != 0 {
		clear(m.players)
		clear(m.savedReturn)
	}
	m.mu.Unlock()
}

// IsChaosMaze reports whether worldTID belongs to a registered Chaos Maze layer or gate.
func (m *ChaosMazeManager) IsChaosMaze(worldTID int32) bool {
	if worldTID <= 0 {
		return false
	}
	m.mu.RLock()
	_, inLayers := m.layers[worldTID]
	isGate := m.gateWorldTID != 0 && worldTID == m.gateWorldTID
	m.mu.RUnlock()
	return inLayers || isGate
}

// PlayerEnter records roleID entering Chaos Maze and saves its return coordinates once.
func (m *ChaosMazeManager) PlayerEnter(roleID int64, dstWorldTID, fromLineID, fromWorldTID int32, fromPos uproto.UCoordinate) {
	if roleID <= 0 {
		return
	}
	m.mu.Lock()
	if _, already := m.savedReturn[roleID]; !already && fromLineID > 0 {
		m.savedReturn[roleID] = chaosReturnPos{
			lineID:   fromLineID,
			worldTID: fromWorldTID,
			pos:      fromPos,
		}
	}
	m.players[roleID] = dstWorldTID
	m.mu.Unlock()
}

// HandleEnterRe handles ChaosMazeEnter_Re (4004) from GS; non-zero retcode clears state.
func (m *ChaosMazeManager) HandleEnterRe(body []byte) {
	var msg uproto.ChaosMazeEnterRe
	if decodeProto(body, &msg) != nil {
		return
	}
	if msg.Retcode != 0 {
		m.OnPlayerLogout(msg.Roleid)
	}
}

// HandleLeave handles ChaosMazeLeave (4002), returning the player via PlayerChangeLine Reason=31.
func (m *ChaosMazeManager) HandleLeave(p *PeerConn, body []byte) {
	var msg uproto.ChaosMazeLeave
	if decodeProto(body, &msg) != nil || msg.Roleid <= 0 {
		return
	}
	online, ok := m.srv.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}

	m.mu.Lock()
	delete(m.players, msg.Roleid)
	ret, hasRet := m.savedReturn[msg.Roleid]
	delete(m.savedReturn, msg.Roleid)
	m.mu.Unlock()

	dstLine := int32(-1)
	dstWorld := int32(0)
	dstPos := uproto.UCoordinate{}
	if hasRet && ret.lineID > 0 && m.srv.lines.PickLine(ret.lineID) == ret.lineID {
		dstLine = ret.lineID
		dstWorld = ret.worldTID
		dstPos = ret.pos
	} else if online.LineID > 0 {
		dstLine = m.srv.worlds.ChooseLine(m.srv.lines, 1, online.LineID, 0, true)
		if dstLine <= 0 {
			dstLine = m.srv.lines.PickLine(online.LineID)
		}
	}

	switchMsg := &uproto.PlayerChangeLine{
		Roleid:     msg.Roleid,
		UclientSid: online.UclientSid,
		LineID:     dstLine,
		WorldPos:   dstPos,
		WorldTid:   dstWorld,
		Reason:     changeLineReasonChaosMazeLeave,
	}
	if online.LineID > 0 && m.srv.lines.SendProtoToLine(online.LineID, uproto.TypePlayerChangeLine, switchMsg) {
		return
	}
	if p != nil {
		_ = p.SendProto(uproto.TypePlayerChangeLine, switchMsg)
	}
}

// OnPlayerLogout cleans up Chaos Maze tracking when a player disconnects.
func (m *ChaosMazeManager) OnPlayerLogout(roleID int64) {
	m.mu.Lock()
	delete(m.players, roleID)
	delete(m.savedReturn, roleID)
	m.mu.Unlock()
}

// RemoveLine drops any Chaos Maze layer registrations tied to a disconnected GS line.
func (m *ChaosMazeManager) RemoveLine(lineID int32) {
	m.mu.Lock()
	if m.gateLineID == lineID {
		m.gateLineID = 0
		m.gateWorldTID = 0
	}
	for tid, lid := range m.layers {
		if lid == lineID {
			delete(m.layers, tid)
		}
	}
	m.mu.Unlock()
}

// LayerCount returns the number of registered Chaos Maze worlds.
func (m *ChaosMazeManager) LayerCount() int {
	m.mu.RLock()
	n := len(m.layers)
	m.mu.RUnlock()
	return n
}

// Status returns the current Chaos Maze status code.
func (m *ChaosMazeManager) Status() int32 {
	m.mu.RLock()
	s := m.status
	m.mu.RUnlock()
	return s
}
