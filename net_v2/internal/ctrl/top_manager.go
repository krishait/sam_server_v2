package ctrl

import (
	"bytes"
	"encoding/binary"
	"log"
	"math/rand/v2"
	"sort"
	"sync"
	"time"

	"samnet/internal/uproto"
)

const (
	topPageSize       = 20
	topMaxReturnSize  = 100
	topMaxStoreSize   = 200
	pvpLadderTopID    = 8001
	pvpArenaTopID     = 8002
	pvpLadderUnranked = 10001
)

var (
	standardIntimeTopIDs = []int32{
		1, 2, 3, 4, 5, 6, 7, 8, 9, 10,
		11, 12, 13, 14, 15, 16, 17, 18, 19, 20,
		21, 22, 23, 24, 25, 26, 27,
		101,
	}
	standardSnapshotTopIDs = []int32{
		2001, 2002, 2003, 2004, 2005, 2006, 2007, 2008, 2009, 2010,
		2011, 2012, 2014, 2015, 2016, 2017, 2018, 2019, 2020, 2021,
		2022, 2023, 2024, 2025, 2026, 2027,
		2101, 6013,
	}
	profLevelTopID = [7]int32{0, 8, 9, 10, 11, 16, 24}
	profTowerTopID = [7]int32{0, 19, 20, 21, 22, 23, 25}
)

func isIntimePersonalTop(tid int32) bool {
	return tid >= 1 && tid <= 99
}

func isSnapshotPersonalTop(tid int32) bool {
	return (tid >= 2001 && tid <= 2099) || (tid >= 4001 && tid <= 4099) || (tid >= 6001 && tid <= 6099)
}

func isIntimeLeagueTop(tid int32) bool {
	return tid >= 101 && tid <= 199
}

func isSnapshotLeagueTop(tid int32) bool {
	return (tid >= 2101 && tid <= 2199) || (tid >= 4101 && tid <= 4199) || (tid >= 6101 && tid <= 6199)
}

func cloneTopItem(it uproto.TopItem) uproto.TopItem {
	it.Name = bytes.Clone(it.Name)
	it.Extdata = bytes.Clone(it.Extdata)
	return it
}

func cloneTopTable(tbl *uproto.TopTable) uproto.TopTable {
	cp := *tbl
	if len(tbl.Items) > 0 {
		cp.Items = make([]uproto.TopItem, len(tbl.Items))
		for i := range tbl.Items {
			cp.Items[i] = cloneTopItem(tbl.Items[i])
		}
	}
	return cp
}

func topItemsToIntime(items []uproto.TopItem) []uproto.IntimeTopItem {
	out := make([]uproto.IntimeTopItem, len(items))
	for i := range items {
		it := &items[i]
		out[i] = uproto.IntimeTopItem{
			Roleid:   it.Roleid,
			Name:     bytes.Clone(it.Name),
			OldRank:  it.Oldrank,
			Prof:     it.Prof,
			Gender:   it.Gender,
			Value:    it.Value,
			Value2:   it.Value2,
			VipLevel: it.VipLevel,
			Show1:    it.Show1,
			Show2:    it.Show2,
			Extdata:  bytes.Clone(it.Extdata),
		}
	}
	return out
}

func sortTopItems(items []uproto.TopItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Value != items[j].Value {
			return items[i].Value > items[j].Value
		}
		if items[i].Value2 != items[j].Value2 {
			return items[i].Value2 > items[j].Value2
		}
		return items[i].Roleid < items[j].Roleid
	})
}

func paginateTopItems(items []uproto.TopItem, selfID int64, pageID int32) (page []uproto.TopItem, selfRank, maxSize int32) {
	total := len(items)
	if total > topMaxReturnSize {
		total = topMaxReturnSize
	}
	maxSize = int32(total)

	if selfID > 0 {
		for i := 0; i < total; i++ {
			if items[i].Roleid == selfID {
				selfRank = int32(i + 1)
				break
			}
		}
	}

	if pageID < 0 {
		return nil, selfRank, maxSize
	}
	start := int(pageID) * topPageSize
	if start >= total {
		return nil, selfRank, maxSize
	}
	end := start + topPageSize
	if end > total {
		end = total
	}
	page = make([]uproto.TopItem, end-start)
	for i := start; i < end; i++ {
		page[i-start] = cloneTopItem(items[i])
	}
	return page, selfRank, maxSize
}

func snapshotIDForIntime(tid int32) int32 {
	if tid == 13 {
		return 6013
	}
	if isIntimePersonalTop(tid) || isIntimeLeagueTop(tid) {
		return tid + 2000
	}
	return 0
}

func leagueReputation(li *uproto.LeagueInfo, idx int) int32 {
	off := 8 + idx*4
	if idx < 0 || len(li.Reputation) < off+4 {
		return 0
	}
	return int32(binary.BigEndian.Uint32(li.Reputation[off : off+4]))
}

func leagueChairmanName(li *uproto.LeagueInfo) []byte {
	for i := range li.Members {
		if li.Members[i].Roleid == li.ChairmanId {
			return bytes.Clone(li.Members[i].Name)
		}
	}
	return nil
}

// IntimeTopManager manages real-time and snapshot leaderboard tables (TID 1..27, 101, 2001..6013, 8002).
type IntimeTopManager struct {
	mu             sync.RWMutex
	intimeTables   map[int32]*uproto.TopTable
	snapshotTables map[int32]*uproto.TopTable
	dirty          map[int32]bool
	seededSnap     map[int32]bool
	loaded         bool

	stopOnce  sync.Once
	stopCh    chan struct{}
	loopStart sync.Once
}

func newIntimeTopManager() *IntimeTopManager {
	m := &IntimeTopManager{
		intimeTables:   make(map[int32]*uproto.TopTable),
		snapshotTables: make(map[int32]*uproto.TopTable),
		dirty:          make(map[int32]bool),
		seededSnap:     make(map[int32]bool),
		stopCh:         make(chan struct{}),
	}
	m.initDefaultTablesLocked(time.Now().Unix())
	return m
}

func (m *IntimeTopManager) initDefaultTablesLocked(now int64) {
	for _, tid := range standardIntimeTopIDs {
		if _, ok := m.intimeTables[tid]; !ok {
			m.intimeTables[tid] = &uproto.TopTable{Id: tid, Time: now, ClearTime: now}
		}
	}
	for _, tid := range standardSnapshotTopIDs {
		if _, ok := m.snapshotTables[tid]; !ok {
			m.snapshotTables[tid] = &uproto.TopTable{Id: tid, Time: now, ClearTime: now}
		}
	}
	if _, ok := m.intimeTables[pvpArenaTopID]; !ok {
		m.intimeTables[pvpArenaTopID] = &uproto.TopTable{Id: pvpArenaTopID, Time: now, ClearTime: now}
	}
}

// LoadFromDB populates IntimeTopManager via paginated DBGetIntimeTop (850) RPCs
// and starts the periodic DB flush / snapshot rollover ticker.
func (m *IntimeTopManager) LoadFromDB(s *Server) {
	if s == nil || s.db == nil {
		return
	}
	var handle []byte
	loadedCount := 0
	intimeCnt := 0
	snapCnt := 0

	for iter := 0; iter < 1000; iter++ {
		resBytes, err := s.db.CallRPCSync(uproto.TypeDBGetIntimeTop, &uproto.DBGetIntimeTopReq{
			Handle: handle,
		}, 10*time.Second)
		if err != nil {
			log.Printf("ctrl[top] LoadFromDB failed: %v", err)
			return
		}
		var res uproto.DBGetIntimeTopRes
		if decodeProto(resBytes, &res) != nil || res.Retcode != uproto.ErrSuccess {
			break
		}
		if len(res.TableVector) > 0 {
			m.mu.Lock()
			for i := range res.TableVector {
				cp := cloneTopTable(&res.TableVector[i])
				if cp.Id < 2000 || cp.Id == pvpArenaTopID {
					m.intimeTables[cp.Id] = &cp
					intimeCnt++
				} else {
					m.snapshotTables[cp.Id] = &cp
					snapCnt++
				}
				loadedCount++
			}
			m.mu.Unlock()
		}
		if len(res.Handle) == 0 || bytes.Equal(res.Handle, handle) {
			break
		}
		handle = res.Handle
	}

	m.mu.Lock()
	m.initDefaultTablesLocked(time.Now().Unix())
	m.loaded = true
	m.mu.Unlock()

	if s.leagues != nil {
		for _, li := range s.leagues.SnapshotAll() {
			m.UpdateLeagueTop(s, li)
		}
	}

	log.Printf("ctrl[top] loaded %d tables from db (intime=%d snapshot=%d)", loadedCount, intimeCnt, snapCnt)

	m.loopStart.Do(func() {
		go m.backgroundLoop(s)
	})
}

func (m *IntimeTopManager) backgroundLoop(s *Server) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	lastSnapshotDay := time.Now().UTC().YearDay()
	for {
		select {
		case <-m.stopCh:
			return
		case now := <-ticker.C:
			m.FlushToDB(s)
			if s.pvpLadder != nil {
				s.pvpLadder.FlushToDB(s)
			}
			day := now.UTC().YearDay()
			if day != lastSnapshotDay {
				lastSnapshotDay = day
				m.RefreshSnapshots(s, 0x04)
			}
		}
	}
}

// Stop stops background flushing and persists dirty tables.
func (m *IntimeTopManager) Stop(s *Server) {
	m.stopOnce.Do(func() {
		close(m.stopCh)
	})
	m.FlushToDB(s)
}

// FlushToDB persists all dirty TopTables to DB via DBPutIntimeTop (851).
func (m *IntimeTopManager) FlushToDB(s *Server) {
	if s == nil || s.db == nil {
		return
	}
	m.mu.Lock()
	if len(m.dirty) == 0 {
		m.mu.Unlock()
		return
	}
	toSave := make([]uproto.TopTable, 0, len(m.dirty))
	for tid := range m.dirty {
		if tbl, ok := m.intimeTables[tid]; ok {
			toSave = append(toSave, cloneTopTable(tbl))
		} else if tbl, ok := m.snapshotTables[tid]; ok {
			toSave = append(toSave, cloneTopTable(tbl))
		}
	}
	clear(m.dirty)
	m.mu.Unlock()

	for i := range toSave {
		resBytes, err := s.db.CallRPCSync(uproto.TypeDBPutIntimeTop, &uproto.DBPutIntimeTopReq{
			Table: toSave[i],
		}, 10*time.Second)
		if err != nil {
			m.mu.Lock()
			m.dirty[toSave[i].Id] = true
			m.mu.Unlock()
			continue
		}
		var res uproto.DBPutIntimeTopRes
		if decodeProto(resBytes, &res) == nil && res.Retcode != uproto.ErrSuccess {
			m.mu.Lock()
			m.dirty[toSave[i].Id] = true
			m.mu.Unlock()
		}
	}
}

// RefreshSnapshots copies current realtime rankings into snapshot tables matching topMask
// and notifies connected GS lines via TopTableRefreshNotify (868).
func (m *IntimeTopManager) RefreshSnapshots(s *Server, topMask int32) {
	if topMask == 0 {
		topMask = 0x04
	}
	now := time.Now().Unix()

	m.mu.Lock()
	for tid, src := range m.intimeTables {
		snapID := snapshotIDForIntime(tid)
		if snapID == 0 {
			continue
		}
		match := (snapID >= 2000 && snapID <= 2999 && (topMask&0x04) != 0) ||
			(snapID >= 4000 && snapID <= 4999 && (topMask&0x08) != 0) ||
			(snapID >= 6000 && snapID <= 6999 && (topMask&0x10) != 0)
		if !match {
			continue
		}
		cp := cloneTopTable(src)
		cp.Id = snapID
		cp.Time = now
		for i := range cp.Items {
			cp.Items[i].Oldrank = int32(i + 1)
		}
		m.snapshotTables[snapID] = &cp
		m.dirty[snapID] = true
		delete(m.seededSnap, snapID)
	}
	m.mu.Unlock()

	m.FlushToDB(s)
	if s != nil && s.lines != nil {
		s.lines.BroadcastProto(uproto.TypeTopTableRefreshNotify, &uproto.TopTableRefreshNotify{
			TopTypeMask: topMask,
		}, 0)
	}
}

func (m *IntimeTopManager) snapshotOldRankLocked(tid int32, id int64) int32 {
	snapID := snapshotIDForIntime(tid)
	if snapID == 0 {
		return 0
	}
	snap := m.snapshotTables[snapID]
	if snap == nil {
		return 0
	}
	for i := range snap.Items {
		if snap.Items[i].Roleid == id {
			return int32(i + 1)
		}
	}
	return 0
}

// TryUpdateIntimeTop inserts/updates a candidate into table tid and keeps items sorted descending.
func (m *IntimeTopManager) TryUpdateIntimeTop(tid int32, id, val, val2, show1, show2 int64, name []byte, prof, gender, vip uint8, extdata []byte) {
	if id <= 0 || val <= 0 {
		return
	}
	now := time.Now().Unix()

	m.mu.Lock()
	defer m.mu.Unlock()

	tbl := m.intimeTables[tid]
	if tbl == nil {
		tbl = &uproto.TopTable{Id: tid, Time: now, ClearTime: now}
		m.intimeTables[tid] = tbl
	}

	oldRank := m.snapshotOldRankLocked(tid, id)
	updated := false
	for i := range tbl.Items {
		if tbl.Items[i].Roleid == id {
			it := &tbl.Items[i]
			if len(name) > 0 {
				it.Name = bytes.Clone(name)
			}
			if oldRank > 0 {
				it.Oldrank = oldRank
			}
			it.Prof = prof
			it.Gender = gender
			it.Value = val
			it.Value2 = val2
			it.VipLevel = vip
			it.Show1 = show1
			it.Show2 = show2
			if extdata != nil {
				it.Extdata = bytes.Clone(extdata)
			}
			updated = true
			break
		}
	}
	if !updated {
		tbl.Items = append(tbl.Items, uproto.TopItem{
			Roleid:   id,
			Name:     bytes.Clone(name),
			Oldrank:  oldRank,
			Prof:     prof,
			Gender:   gender,
			Value:    val,
			Value2:   val2,
			VipLevel: vip,
			Show1:    show1,
			Show2:    show2,
			Extdata:  bytes.Clone(extdata),
		})
	}
	sortTopItems(tbl.Items)
	if len(tbl.Items) > topMaxStoreSize {
		tbl.Items = tbl.Items[:topMaxStoreSize]
	}
	tbl.Time = now
	m.dirty[tid] = true

	// On initial bootstrap when a snapshot table has no persisted snapshot yet, mirror live updates into it
	// until the first real daily/weekly RefreshSnapshots freezes it.
	if snapID := snapshotIDForIntime(tid); snapID > 0 {
		snap := m.snapshotTables[snapID]
		if snap == nil || len(snap.Items) == 0 || m.seededSnap[snapID] {
			cp := cloneTopTable(tbl)
			cp.Id = snapID
			for i := range cp.Items {
				cp.Items[i].Oldrank = int32(i + 1)
			}
			m.snapshotTables[snapID] = &cp
			m.seededSnap[snapID] = true
			m.dirty[snapID] = true
		}
	}
}

func resolveRoleMeta(s *Server, roleID int64, msgProf uint8) (name []byte, prof, gender, vip uint8, leagueID int64) {
	prof = msgProf
	if s == nil {
		return nil, prof, 0, 0, 0
	}
	if o, ok := s.roles.GetOnline(roleID); ok {
		name = bytes.Clone(o.Name)
		gender = o.Gender
		vip = o.VipLevel
		if prof == 0 {
			prof = o.Prof
		}
	}
	if c := s.ensureCachedRole(roleID); c != nil {
		if len(name) == 0 {
			name = bytes.Clone(c.Info.Name)
		}
		gender = c.Info.Gender
		if prof == 0 {
			prof = c.Info.Prof
		}
		leagueID = c.Info.LeagueId
	}
	if leagueID == 0 && s.leagues != nil {
		leagueID = s.leagues.LeagueIDForRole(roleID)
	}
	return name, prof, gender, vip, leagueID
}

// HandleDBUpdateTopInfo processes protocol 866 pushed by DB on PutRole/GetRole
// and updates all matching personal tops, PvPLadder metadata, and league top 101.
func (m *IntimeTopManager) HandleDBUpdateTopInfo(s *Server, body []byte) {
	var msg uproto.DBUpdateTopInfo
	if decodeProto(body, &msg) != nil || msg.Roleid <= 0 {
		return
	}

	s.roles.mu.Lock()
	if c := s.roles.cached[msg.Roleid]; c != nil {
		c.Info.Level = msg.Level
		c.Info.Prof = msg.Prof
		c.Info.FightValue = msg.FightValue
	}
	s.roles.mu.Unlock()

	name, prof, gender, vip, leagueID := resolveRoleMeta(s, msg.Roleid, msg.Prof)

	if s.pvpLadder != nil {
		s.pvpLadder.UpdateRoleMeta(msg.Roleid, name, prof, gender, vip, msg.FightValue)
	}

	lvl := int64(msg.Level)
	m.TryUpdateIntimeTop(1, msg.Roleid, lvl, msg.Exp, 0, 0, name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(2, msg.Roleid, int64(msg.FightValue), 0, 0, 0, name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(3, msg.Roleid, int64(msg.EquipFightValue), 0, 0, 0, name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(4, msg.Roleid, int64(msg.SkillFightValue), 0, 0, 0, name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(5, msg.Roleid, int64(msg.MountFightValue), 0, lvl, int64(msg.UnlockMountCnt), name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(6, msg.Roleid, int64(msg.WingFightValue), 0, lvl, int64(msg.UnlockWingCnt), name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(7, msg.Roleid, int64(msg.ServantFightValue), 0, lvl, int64(msg.ServantSummonCnt), name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(12, msg.Roleid, int64(msg.PkValue), 0, lvl, 0, name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(14, msg.Roleid, int64(msg.Achievement), 0, lvl, 0, name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(15, msg.Roleid, int64(msg.SpreadRepu), 0, lvl, 0, name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(18, msg.Roleid, int64(msg.CampRepu), 0, 0, 0, name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(26, msg.Roleid, int64(msg.HorcruxFightValue), 0, lvl, int64(msg.UnlockHorcruxCnt), name, prof, gender, vip, nil)
	m.TryUpdateIntimeTop(27, msg.Roleid, int64(msg.MilitaryFightValue), 0, int64(msg.BigMilitaryRank), int64(msg.SmallMilitaryRank), name, prof, gender, vip, nil)

	if int(prof) >= 1 && int(prof) < len(profLevelTopID) {
		m.TryUpdateIntimeTop(profLevelTopID[prof], msg.Roleid, lvl, msg.Exp, int64(msg.FightValue), 0, name, prof, gender, vip, nil)
	}
	if int(prof) >= 1 && int(prof) < len(profTowerTopID) && msg.TowerNum > 0 {
		m.TryUpdateIntimeTop(profTowerTopID[prof], msg.Roleid, int64(msg.TowerNum), -int64(msg.TowerTime), int64(msg.FightValue), 0, name, prof, gender, vip, nil)
	}

	if leagueID > 0 && s.leagues != nil {
		if li, ok := s.leagues.Get(leagueID); ok {
			m.UpdateLeagueTop(s, li)
		}
	}
}

// HandleDBUpdateIntimeTop handles protocol 854 pushed by DB/query snapshots.
func (m *IntimeTopManager) HandleDBUpdateIntimeTop(body []byte) {
	_, _ = m.HandleDBUpdateIntimeTopWithTable(body)
}

// HandleDBUpdateIntimeTopWithTable decodes protocol 854, updates internal caches, and returns the resolved table.
func (m *IntimeTopManager) HandleDBUpdateIntimeTopWithTable(body []byte) (uproto.TopTable, bool) {
	var msg uproto.DBUpdateIntimeTop
	if decodeProto(body, &msg) != nil {
		return uproto.TopTable{}, false
	}
	cp := cloneTopTable(&msg.Table)
	switch {
	case (msg.TopType & 0x10) != 0:
		cp.Id = msg.IntimeId + 6000
	case (msg.TopType & 0x08) != 0:
		cp.Id = msg.IntimeId + 4000
	case (msg.TopType & 0x04) != 0:
		cp.Id = msg.IntimeId + 2000
	}
	m.mu.Lock()
	if cp.Id < 2000 || cp.Id == pvpArenaTopID {
		m.intimeTables[cp.Id] = &cp
	} else {
		m.snapshotTables[cp.Id] = &cp
		if len(cp.Items) > 0 {
			delete(m.seededSnap, cp.Id)
		}
	}
	m.mu.Unlock()
	return cp, true
}

// UpdateRoleMeta updates display metadata (name/prof/gender/vip) across all personal tables.
func (m *IntimeTopManager) UpdateRoleMeta(roleID int64, name []byte, prof, gender, vip uint8) {
	if roleID <= 0 {
		return
	}
	m.mu.Lock()
	for tid, tbl := range m.intimeTables {
		if !isIntimePersonalTop(tid) {
			continue
		}
		for i := range tbl.Items {
			if tbl.Items[i].Roleid == roleID {
				if len(name) > 0 {
					tbl.Items[i].Name = bytes.Clone(name)
				}
				if prof > 0 {
					tbl.Items[i].Prof = prof
				}
				tbl.Items[i].Gender = gender
				tbl.Items[i].VipLevel = vip
				m.dirty[tid] = true
			}
		}
	}
	for tid, tbl := range m.snapshotTables {
		if !isSnapshotPersonalTop(tid) {
			continue
		}
		for i := range tbl.Items {
			if tbl.Items[i].Roleid == roleID {
				if len(name) > 0 {
					tbl.Items[i].Name = bytes.Clone(name)
				}
				if prof > 0 {
					tbl.Items[i].Prof = prof
				}
				tbl.Items[i].Gender = gender
				tbl.Items[i].VipLevel = vip
				m.dirty[tid] = true
			}
		}
	}
	m.mu.Unlock()
}

// OnRenameRole updates cached role names in personal top tables.
func (m *IntimeTopManager) OnRenameRole(roleID int64, newName []byte) {
	if roleID <= 0 || len(newName) == 0 {
		return
	}
	m.UpdateRoleMeta(roleID, newName, 0, 0, 0)
}

// OnDeleteRole removes roleID from all personal tables.
func (m *IntimeTopManager) OnDeleteRole(roleID int64) {
	if roleID <= 0 {
		return
	}
	m.mu.Lock()
	for tid, tbl := range m.intimeTables {
		if !isIntimePersonalTop(tid) && tid != pvpArenaTopID {
			continue
		}
		if removeTopRole(tbl, roleID) {
			m.dirty[tid] = true
		}
	}
	for tid, tbl := range m.snapshotTables {
		if !isSnapshotPersonalTop(tid) {
			continue
		}
		if removeTopRole(tbl, roleID) {
			m.dirty[tid] = true
		}
	}
	m.mu.Unlock()
}

// UpdateLeagueTop updates Guild ranking table 101 from LeagueInfo.
func (m *IntimeTopManager) UpdateLeagueTop(s *Server, li uproto.LeagueInfo) {
	if li.LeagueId <= 0 || li.Status == leagueStatusDeleting {
		return
	}
	level := int64(li.Level)
	if level <= 0 {
		level = 1
	}
	repu1 := int64(leagueReputation(&li, 1))
	members := int64(len(li.Members))
	chairName := leagueChairmanName(&li)
	if len(chairName) == 0 && s != nil && li.ChairmanId > 0 {
		if c := s.ensureCachedRole(li.ChairmanId); c != nil {
			chairName = bytes.Clone(c.Info.Name)
		}
	}
	m.TryUpdateIntimeTop(101, li.LeagueId, level, repu1, members, 0, li.LeagueName, 0, 0, 0, chairName)
}

// OnRenameLeague updates guild name / chairman name in league top tables (101 & snapshots).
func (m *IntimeTopManager) OnRenameLeague(leagueID int64, newName, chairName []byte) {
	if leagueID <= 0 {
		return
	}
	m.mu.Lock()
	for _, mTables := range []map[int32]*uproto.TopTable{m.intimeTables, m.snapshotTables} {
		for tid, tbl := range mTables {
			if !isIntimeLeagueTop(tid) && !isSnapshotLeagueTop(tid) {
				continue
			}
			for i := range tbl.Items {
				if tbl.Items[i].Roleid == leagueID {
					if len(newName) > 0 {
						tbl.Items[i].Name = bytes.Clone(newName)
					}
					if len(chairName) > 0 {
						tbl.Items[i].Extdata = bytes.Clone(chairName)
					}
					m.dirty[tid] = true
				}
			}
		}
	}
	m.mu.Unlock()
}

// OnDeleteLeague removes leagueID from league top tables.
func (m *IntimeTopManager) OnDeleteLeague(leagueID int64) {
	if leagueID <= 0 {
		return
	}
	m.mu.Lock()
	for tid, tbl := range m.intimeTables {
		if isIntimeLeagueTop(tid) && removeTopRole(tbl, leagueID) {
			m.dirty[tid] = true
		}
	}
	for tid, tbl := range m.snapshotTables {
		if isSnapshotLeagueTop(tid) && removeTopRole(tbl, leagueID) {
			m.dirty[tid] = true
		}
	}
	m.mu.Unlock()
}

func removeTopRole(tbl *uproto.TopTable, id int64) bool {
	if tbl == nil {
		return false
	}
	changed := false
	out := tbl.Items[:0]
	for i := range tbl.Items {
		if tbl.Items[i].Roleid == id {
			changed = true
			continue
		}
		out = append(out, tbl.Items[i])
	}
	tbl.Items = out
	return changed
}

// HandleGetIntimeTop responds to client GetIntimeTop (852) with paginated GetIntimeTop_Re (853).
func (m *IntimeTopManager) HandleGetIntimeTop(s *Server, p *PeerConn, body []byte) {
	var msg uproto.GetIntimeTop
	if decodeProto(body, &msg) != nil || p == nil {
		return
	}

	re := &uproto.GetIntimeTopRe{
		TID:        msg.TID,
		SelfRank:   0,
		UclientSid: msg.UclientSid,
		MaxSize:    0,
		PageID:     msg.PageID,
	}

	var selfID int64 = -1
	switch {
	case isIntimePersonalTop(msg.TID) || isSnapshotPersonalTop(msg.TID) || msg.TID == pvpLadderTopID || msg.TID == pvpArenaTopID:
		selfID = msg.Roleid
	case isIntimeLeagueTop(msg.TID) || isSnapshotLeagueTop(msg.TID):
		if s != nil && s.leagues != nil {
			selfID = s.leagues.LeagueIDForRole(msg.Roleid)
		}
	}

	if msg.TID == pvpLadderTopID && s != nil && s.pvpLadder != nil {
		s.pvpLadder.FillGetIntimeTopRe(selfID, msg.PageID, re)
		_ = p.SendProto(uproto.TypeGetIntimeTopRe, re)
		return
	}

	m.mu.RLock()
	var tbl *uproto.TopTable
	if msg.TID <= 1999 || msg.TID == pvpArenaTopID {
		tbl = m.intimeTables[msg.TID]
	} else {
		tbl = m.snapshotTables[msg.TID]
	}
	if tbl != nil && len(tbl.Items) > 0 {
		items, selfRank, maxSize := paginateTopItems(tbl.Items, selfID, msg.PageID)
		re.Items = topItemsToIntime(items)
		re.SelfRank = selfRank
		re.MaxSize = maxSize
	}
	m.mu.RUnlock()

	_ = p.SendProto(uproto.TypeGetIntimeTopRe, re)
}

// GetSnapshotForTitle handles RPC 867 GetSnapshotForTitle from GS lines.
func (m *IntimeTopManager) GetSnapshotForTitle(mask int32) *uproto.GetSnapshotForTitleRes {
	res := &uproto.GetSnapshotForTitleRes{Retcode: uproto.ErrSuccess}
	if mask <= 0 {
		return res
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	tids := make([]int32, 0, len(m.snapshotTables))
	for tid, tbl := range m.snapshotTables {
		if len(tbl.Items) == 0 {
			continue
		}
		inMask := (tid >= 2001 && tid <= 2099 && (mask&0x04) != 0) ||
			(tid >= 4001 && tid <= 4099 && (mask&0x08) != 0) ||
			(tid >= 6001 && tid <= 6099 && (mask&0x10) != 0)
		if inMask {
			tids = append(tids, tid)
		}
	}
	sort.Slice(tids, func(i, j int) bool { return tids[i] < tids[j] })
	for _, tid := range tids {
		cp := cloneTopTable(m.snapshotTables[tid])
		if len(cp.Items) > topMaxReturnSize {
			cp.Items = cp.Items[:topMaxReturnSize]
		}
		res.Tables = append(res.Tables, cp)
	}
	return res
}

// PvpLadderManager manages ladder table 8001, challenger selection (857/859), records (865/862), and combat results.
type PvpLadderManager struct {
	mu             sync.RWMutex
	table          uproto.TopTable
	challengeCount map[int64]int32
	dirty          bool
}

func newPvpLadderManager() *PvpLadderManager {
	return &PvpLadderManager{
		table: uproto.TopTable{
			Id:        pvpLadderTopID,
			Time:      time.Now().Unix(),
			ClearTime: time.Now().Unix(),
		},
		challengeCount: make(map[int64]int32),
	}
}

// LoadFromDB loads TopTable 8001 from DB via DBGetPvpTop (856).
func (pm *PvpLadderManager) LoadFromDB(s *Server) {
	if s == nil || s.db == nil {
		return
	}
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBGetPvpTop, &uproto.DBGetPvpTopReq{
		Tid: pvpLadderTopID,
	}, 10*time.Second)
	if err != nil {
		log.Printf("ctrl[pvpladder] LoadFromDB failed: %v", err)
		return
	}
	var res uproto.DBGetPvpTopRes
	if decodeProto(resBytes, &res) == nil && res.Retcode == uproto.ErrSuccess {
		cp := cloneTopTable(&res.Table)
		if cp.Id == 0 {
			cp.Id = pvpLadderTopID
		}
		pm.mu.Lock()
		pm.table = cp
		pm.mu.Unlock()
		log.Printf("ctrl[pvpladder] loaded %d entries from db", len(cp.Items))
		pm.seedRobots(s) // pvpladder_bots.go
		return
	}
	log.Printf("ctrl[pvpladder] no existing ladder table in db (initializing empty)")
	pm.seedRobots(s)
}

// FlushToDB persists table 8001 if modified.
func (pm *PvpLadderManager) FlushToDB(s *Server) {
	if s == nil || s.db == nil {
		return
	}
	pm.mu.Lock()
	if !pm.dirty {
		pm.mu.Unlock()
		return
	}
	tbl := cloneTopTable(&pm.table)
	pm.dirty = false
	pm.mu.Unlock()

	if _, err := s.db.CallRPCSync(uproto.TypeDBPutTopTable, &uproto.DBPutTopTableReq{
		Table:   tbl,
		TopType: 0,
		Isend:   0,
	}, 10*time.Second); err != nil {
		pm.mu.Lock()
		pm.dirty = true
		pm.mu.Unlock()
	}
}

// FillGetIntimeTopRe populates GetIntimeTop_Re for TID=8001.
func (pm *PvpLadderManager) FillGetIntimeTopRe(roleID int64, pageID int32, re *uproto.GetIntimeTopRe) {
	pm.mu.RLock()
	items, selfRank, maxSize := paginateTopItems(pm.table.Items, roleID, pageID)
	pm.mu.RUnlock()
	re.Items = topItemsToIntime(items)
	re.SelfRank = selfRank
	re.MaxSize = maxSize
}

func (pm *PvpLadderManager) findRankLocked(roleID int64) int {
	for i := range pm.table.Items {
		if pm.table.Items[i].Roleid == roleID {
			return i
		}
	}
	return -1
}

// UpdateRoleMeta updates fight value / profile metadata for ranked entries, and enrolls active players if needed.
func (pm *PvpLadderManager) UpdateRoleMeta(roleID int64, name []byte, prof, gender, vip uint8, fightValue uint32) {
	if roleID <= 0 {
		return
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()

	idx := pm.findRankLocked(roleID)
	if idx >= 0 {
		it := &pm.table.Items[idx]
		if len(name) > 0 {
			it.Name = bytes.Clone(name)
		}
		if prof > 0 {
			it.Prof = prof
		}
		it.Gender = gender
		it.VipLevel = vip
		if fightValue > 0 {
			it.Show1 = int64(fightValue)
		}
		pm.dirty = true
		return
	}

	if fightValue > 0 && len(pm.table.Items) < 10000 {
		pm.table.Items = append(pm.table.Items, uproto.TopItem{
			Roleid:   roleID,
			Name:     bytes.Clone(name),
			Prof:     prof,
			Gender:   gender,
			Value:    0,
			VipLevel: vip,
			Show1:    int64(fightValue),
		})
		pm.dirty = true
	}
}

// OnRenameRole updates player name in ladder table.
func (pm *PvpLadderManager) OnRenameRole(roleID int64, newName []byte) {
	if roleID <= 0 || len(newName) == 0 {
		return
	}
	pm.mu.Lock()
	if idx := pm.findRankLocked(roleID); idx >= 0 {
		pm.table.Items[idx].Name = bytes.Clone(newName)
		pm.dirty = true
	}
	pm.mu.Unlock()
}

// OnDeleteRole removes player from ladder table.
func (pm *PvpLadderManager) OnDeleteRole(roleID int64) {
	if roleID <= 0 {
		return
	}
	pm.mu.Lock()
	if removeTopRole(&pm.table, roleID) {
		pm.dirty = true
	}
	pm.mu.Unlock()
}

var unrankedBucketStarts = [5]int{9801, 9601, 9401, 9201, 9001}

func determinePosList(selfRank, total int) []int32 {
	if total <= 0 {
		return nil
	}
	out := make([]int32, 0, 5)
	if selfRank >= 1 && selfRank <= 6 {
		upper := 6
		if selfRank == 6 {
			upper = 5
		}
		for pos := 1; pos <= upper && pos <= total; pos++ {
			if pos != selfRank {
				out = append(out, int32(pos))
			}
		}
		return out
	}

	if total <= 6 {
		for pos := 1; pos <= total; pos++ {
			if pos != selfRank {
				out = append(out, int32(pos))
			}
		}
		return out
	}

	if selfRank > 10000 && total >= 10000 {
		for b := 0; b < 5; b++ {
			lo := unrankedBucketStarts[b]
			hi := 10000
			if b > 0 {
				hi = unrankedBucketStarts[b-1] - 1
			}
			pos := lo + rand.IntN(hi-lo+1)
			if pos <= total {
				out = append(out, int32(pos))
			}
		}
		return out
	}

	maxTarget := selfRank - 1
	if selfRank > 10000 || maxTarget > total {
		maxTarget = total
	}
	seen := make(map[int32]struct{}, 5)
	step := maxTarget / 5
	if step < 1 {
		step = 1
	}
	for b := 0; b < 5; b++ {
		hi := maxTarget - b*step
		lo := maxTarget - (b+1)*step + 1
		if lo < 1 {
			lo = 1
		}
		if hi < lo {
			break
		}
		cand := int32(lo)
		if hi > lo {
			cand = int32(lo + rand.IntN(hi-lo+1))
		}
		if _, dup := seen[cand]; !dup && int(cand) != selfRank {
			seen[cand] = struct{}{}
			out = append(out, cand)
		}
	}
	if len(out) == 0 {
		for pos := 1; pos <= total && len(out) < 5; pos++ {
			if pos != selfRank {
				out = append(out, int32(pos))
			}
		}
	}
	return out
}

func (pm *PvpLadderManager) sendClientData(s *Server, roleID int64) {
	online, ok := s.roles.GetOnline(roleID)
	if !ok {
		return
	}
	highRank := int32(pvpLadderUnranked)
	if c, ok := s.roles.GetCached(roleID); ok && c.PvpRecord.HighRank > 0 {
		highRank = c.PvpRecord.HighRank
	}

	pm.mu.RLock()
	total := len(pm.table.Items)
	selfRank := pvpLadderUnranked
	if idx := pm.findRankLocked(roleID); idx >= 0 {
		selfRank = idx + 1
	}
	candRanks := determinePosList(selfRank, total)
	posList := make([]int32, 0, len(candRanks))
	items := make([]uproto.TopItem, 0, len(candRanks))
	for _, rankPos := range candRanks {
		idx := int(rankPos) - 1
		if idx >= 0 && idx < total {
			posList = append(posList, rankPos)
			items = append(items, cloneTopItem(pm.table.Items[idx]))
		}
	}
	pm.mu.RUnlock()

	_ = s.gates.SendProtoToGate(online.GateSID, uproto.TypeGetPvpTopSpecRe, &uproto.GetPvpTopSpecRe{
		Roleid:     roleID,
		Tid:        pvpLadderTopID,
		SelfRank:   int32(selfRank),
		MaxSize:    int32(total),
		PosList:    posList,
		Items:      items,
		UclientSid: online.UclientSid,
		HighRank:   highRank,
	})
}

// HandleGetPvpladderRecord handles GetPvpladderRecord (865) -> GetPvpladderRecord_Re (862).
func (pm *PvpLadderManager) HandleGetPvpladderRecord(s *Server, p *PeerConn, body []byte) {
	var msg uproto.GetPvpladderRecord
	if decodeProto(body, &msg) != nil || p == nil {
		return
	}
	re := &uproto.GetPvpladderRecordRe{
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if c := s.ensureCachedRole(msg.Roleid); c != nil {
		re.Combo = c.PvpRecord.Combo
		re.Events = append([]uproto.PlayerPvpLadderEvent(nil), c.PvpRecord.Events...)
	}
	_ = p.SendProto(uproto.TypeGetPvpladderRecordRe, re)
}

// HandleSyncCurFightValue handles SyncCurFightValue (863) from GS lines.
func (pm *PvpLadderManager) HandleSyncCurFightValue(s *Server, body []byte) {
	var msg uproto.SyncCurFightValue
	if decodeProto(body, &msg) != nil || msg.Roleid <= 0 {
		return
	}
	name, prof, gender, vip, _ := resolveRoleMeta(s, msg.Roleid, 0)
	pm.UpdateRoleMeta(msg.Roleid, name, prof, gender, vip, msg.FightValue)

	s.roles.mu.Lock()
	if c := s.roles.cached[msg.Roleid]; c != nil {
		c.Info.FightValue = msg.FightValue
	}
	s.roles.mu.Unlock()

	if s.tops != nil && msg.FightValue > 0 {
		s.tops.TryUpdateIntimeTop(2, msg.Roleid, int64(msg.FightValue), 0, 0, 0, name, prof, gender, vip, nil)
	}
}

// HandleAddChallengeCount handles AddPvpladderChallengeCount (864) from GS lines.
func (pm *PvpLadderManager) HandleAddChallengeCount(body []byte) {
	var msg uproto.AddPvpladderChallengeCount
	if decodeProto(body, &msg) != nil || msg.Roleid <= 0 {
		return
	}
	pm.mu.Lock()
	pm.challengeCount[msg.Roleid]++
	pm.mu.Unlock()
}

// HandleCommand dispatches PVPLadderCommand (857) sent by GS lines.
func (pm *PvpLadderManager) HandleCommand(s *Server, body []byte) {
	var msg uproto.PVPLadderCommand
	if decodeProto(body, &msg) != nil {
		return
	}
	switch msg.Command {
	case 12:
		if len(msg.Data) != 8 {
			return
		}
		roleID := int64(binary.LittleEndian.Uint64(msg.Data[:8]))
		pm.sendClientData(s, roleID)
	case 10:
		if len(msg.Data) < 20 {
			return
		}
		attacker := int64(binary.LittleEndian.Uint64(msg.Data[0:8]))
		defender := int64(binary.LittleEndian.Uint64(msg.Data[8:16]))
		result := int32(binary.LittleEndian.Uint32(msg.Data[16:20]))
		pm.handleBattleResult(s, attacker, defender, result == 0)
	}
}

func (pm *PvpLadderManager) handleBattleResult(s *Server, attacker, defender int64, atkWin bool) {
	if attacker <= 0 {
		return
	}
	atkName, atkProf, atkGender, atkVip, _ := resolveRoleMeta(s, attacker, 0)
	var atkLvl uint8
	var atkFV uint32
	if c := s.ensureCachedRole(attacker); c != nil {
		atkLvl = c.Info.Level
		atkFV = c.Info.FightValue
	}

	var defName []byte
	var defFV uint32
	if defender > 0 && !isPvpLadderNpc(defender) { // robots have no role record
		defName, _, _, _, _ = resolveRoleMeta(s, defender, 0)
		if c := s.ensureCachedRole(defender); c != nil {
			defFV = c.Info.FightValue
		}
	}

	atkOldCombo := int32(0)
	defOldCombo := int32(0)
	if c, ok := s.roles.GetCached(attacker); ok {
		atkOldCombo = c.PvpRecord.Combo
	}
	if defender > 0 {
		if c, ok := s.roles.GetCached(defender); ok {
			defOldCombo = c.PvpRecord.Combo
		}
	}
	atkNewCombo := int32(0)
	if atkWin {
		atkNewCombo = atkOldCombo + 1
	}

	pm.mu.Lock()
	atkIdx := pm.findRankLocked(attacker)
	defIdx := -1
	if defender > 0 {
		defIdx = pm.findRankLocked(defender)
	}

	atkOldRank := int32(pvpLadderUnranked)
	if atkIdx >= 0 {
		atkOldRank = int32(atkIdx + 1)
	}
	defOldRank := int32(pvpLadderUnranked)
	if defIdx >= 0 {
		defOldRank = int32(defIdx + 1)
	}
	atkNewRank := atkOldRank
	defNewRank := defOldRank

	tableChanged := false
	if atkWin {
		atkItem := uproto.TopItem{
			Roleid:   attacker,
			Name:     bytes.Clone(atkName),
			Prof:     atkProf,
			Gender:   atkGender,
			Value:    int64(atkNewCombo),
			VipLevel: atkVip,
			Show1:    int64(atkFV),
		}
		if atkIdx >= 0 {
			atkItem = pm.table.Items[atkIdx]
			if len(atkName) > 0 {
				atkItem.Name = bytes.Clone(atkName)
			}
			atkItem.Value = int64(atkNewCombo)
			if atkFV > 0 {
				atkItem.Show1 = int64(atkFV)
			}
		}

		if defIdx >= 0 && (atkIdx < 0 || atkIdx > defIdx) {
			if atkIdx >= 0 {
				// Swap attacker and defender positions; clear defender's win streak.
				defItem := pm.table.Items[defIdx]
				defItem.Value = 0
				pm.table.Items[defIdx] = atkItem
				pm.table.Items[atkIdx] = defItem
				atkNewRank = int32(defIdx + 1)
				defNewRank = int32(atkIdx + 1)
			} else {
				// Attacker wasn't ranked: takes defender's slot; defender drops to end (up to 10000).
				defItem := pm.table.Items[defIdx]
				defItem.Value = 0
				pm.table.Items[defIdx] = atkItem
				atkNewRank = int32(defIdx + 1)
				if len(pm.table.Items) < 10000 {
					pm.table.Items = append(pm.table.Items, defItem)
					defNewRank = int32(len(pm.table.Items))
				} else {
					defNewRank = pvpLadderUnranked
				}
			}
			tableChanged = true
		} else if atkIdx >= 0 {
			pm.table.Items[atkIdx] = atkItem
			tableChanged = true
		} else if len(pm.table.Items) < 10000 {
			pm.table.Items = append(pm.table.Items, atkItem)
			atkNewRank = int32(len(pm.table.Items))
			tableChanged = true
		}
	} else {
		if atkIdx >= 0 {
			pm.table.Items[atkIdx].Value = 0
			tableChanged = true
		}
	}

	var tblCopy uproto.TopTable
	if tableChanged {
		pm.table.Time = time.Now().Unix()
		tblCopy = cloneTopTable(&pm.table)
		pm.dirty = false
	}
	pm.mu.Unlock()

	if tableChanged && s.db != nil {
		if _, err := s.db.CallRPCSync(uproto.TypeDBPutTopTable, &uproto.DBPutTopTableReq{
			Table:   tblCopy,
			TopType: 0,
			Isend:   0,
		}, 10*time.Second); err != nil {
			pm.mu.Lock()
			pm.dirty = true
			pm.mu.Unlock()
		}
	}

	// Handler world.go treats ChallengeResult != 0 as attacker win.
	var challengeRes int8
	var battleRes int32 = 1
	if atkWin {
		challengeRes = 1
		battleRes = 0
	}
	if s.db != nil {
		resBytes, err := s.db.CallRPCSync(uproto.TypeDBPutPvpLadderEvent, &uproto.DBPutPvpLadderEventReq{
			Attacker:           attacker,
			AttackerNewrank:    atkNewRank,
			ChallengeResult:    challengeRes,
			Defender:           defender,
			DefenderNewrank:    defNewRank,
			Operation:          0,
			AttackerOldrank:    atkOldRank,
			DefenderOldrank:    defOldRank,
			AttackerFightValue: atkFV,
			DefenderFightValue: defFV,
			Combo:              atkNewCombo,
			PortraitLevel:      atkLvl,
			PortraitProf:       atkProf,
		}, 10*time.Second)
		if err == nil {
			var res uproto.DBPutPvpLadderEventRes
			if decodeProto(resBytes, &res) == nil && res.Retcode == uproto.ErrSuccess {
				s.roles.UpdatePvpRecord(attacker, res.AttackerRec)
				if defender > 0 {
					s.roles.UpdatePvpRecord(defender, res.DefenderRec)
				}
			}
		}
	}

	notify := &uproto.PvpLadderEventNotify{
		Attacker:         attacker,
		Defender:         defender,
		AttackerName:     atkName,
		DefenderName:     defName,
		AttackerOldCombo: atkOldCombo,
		AttackerNewCombo: atkNewCombo,
		AttackerOldRank:  atkOldRank,
		AttackerNewRank:  atkNewRank,
		DefenderOldCombo: defOldCombo,
		DefenderNewCombo: 0,
		DefenderOldRank:  defOldRank,
		DefenderNewRank:  defNewRank,
		BattleResult:     battleRes,
	}
	if atkWin && s.gates != nil {
		if online, ok := s.roles.GetOnline(attacker); ok {
			notify.UclientSid = online.UclientSid
			_ = s.gates.SendProtoToGate(online.GateSID, uproto.TypePvpLadderEventNotify, notify)
		}
		if defender > 0 {
			if online, ok := s.roles.GetOnline(defender); ok {
				notify.UclientSid = online.UclientSid
				_ = s.gates.SendProtoToGate(online.GateSID, uproto.TypePvpLadderEventNotify, notify)
			}
		}
	}
}
