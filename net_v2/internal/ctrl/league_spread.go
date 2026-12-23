package ctrl

import (
	"bytes"
	"encoding/binary"
	"log"
	"sort"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

const (
	leagueCasteReserve   uint8  = 0
	leagueCasteMember    uint8  = 1
	leagueCasteOfficer   uint8  = 3
	leagueCasteVice      uint8  = 4
	leagueCasteChairman  uint8  = 5
	leaguePageSize       int    = 10
	leagueStatusDeleting uint32 = 1
	errLeagueImpossible         = ^uint32(1) // uint32(ErrImpossible) == -2
)

var defaultRightsTable = []uproto.LeagueRightsInfo{
	{Caste: 0, Rights: 0x00800001},
	{Caste: 1, Rights: 0x43800001},
	{Caste: 2, Rights: 0x43800427},
	{Caste: 3, Rights: 0x43bdbf3f},
	{Caste: 4, Rights: 0x7fbfbfff},
	{Caste: 5, Rights: 0x3f7fffff},
}

var defaultSkillInfoTable = []uproto.LeagueCasteSkillItemInfo{
	{Caste: 1, ItemCount: 20},
	{Caste: 2, ItemCount: 10},
	{Caste: 3, ItemCount: 5},
	{Caste: 4, ItemCount: 3},
	{Caste: 5, ItemCount: 1},
}

func encodeDefaultReputation() []byte {
	var b [24]byte
	// OctetsStream big-endian: version=0, count=4, followed by 4 i32 reputation counters.
	binary.BigEndian.PutUint32(b[4:8], 4)
	return b[:]
}

func cloneLeagueInfo(src uproto.LeagueInfo) uproto.LeagueInfo {
	cp := src
	cp.LeagueName = bytes.Clone(src.LeagueName)
	cp.Announce = bytes.Clone(src.Announce)
	cp.Reputation = bytes.Clone(src.Reputation)
	cp.IncReputation = bytes.Clone(src.IncReputation)
	cp.UpdateBossInfoTime = bytes.Clone(src.UpdateBossInfoTime)

	if len(src.Members) > 0 {
		cp.Members = make([]uproto.LeagueMemberInfo, len(src.Members))
		for i := range src.Members {
			cp.Members[i] = src.Members[i]
			cp.Members[i].Name = bytes.Clone(src.Members[i].Name)
			cp.Members[i].Comment = bytes.Clone(src.Members[i].Comment)
		}
	}
	if len(src.Castenames) > 0 {
		cp.Castenames = make([]uproto.LeagueCasteNameInfo, len(src.Castenames))
		for i := range src.Castenames {
			cp.Castenames[i] = src.Castenames[i]
			cp.Castenames[i].Name = bytes.Clone(src.Castenames[i].Name)
		}
	}
	if len(src.Rights) > 0 {
		cp.Rights = append([]uproto.LeagueRightsInfo(nil), src.Rights...)
	}
	if len(src.Applys) > 0 {
		cp.Applys = make([]uproto.LeagueApplyInfo, len(src.Applys))
		for i := range src.Applys {
			cp.Applys[i] = src.Applys[i]
			cp.Applys[i].Name = bytes.Clone(src.Applys[i].Name)
		}
	}
	if len(src.Messages) > 0 {
		cp.Messages = make([]uproto.LeagueMessageInfo, len(src.Messages))
		for i := range src.Messages {
			cp.Messages[i] = src.Messages[i]
			cp.Messages[i].RoleName = bytes.Clone(src.Messages[i].RoleName)
			cp.Messages[i].AffectName = bytes.Clone(src.Messages[i].AffectName)
			cp.Messages[i].Data = bytes.Clone(src.Messages[i].Data)
		}
	}
	if len(src.BossInfos) > 0 {
		cp.BossInfos = append([]uproto.LeagueBossInfo(nil), src.BossInfos...)
	}
	if len(src.SkillInfo) > 0 {
		cp.SkillInfo = append([]uproto.LeagueCasteSkillItemInfo(nil), src.SkillInfo...)
	}
	if len(src.ImpeachInfos) > 0 {
		cp.ImpeachInfos = append([]uproto.LeagueImpeachInfo(nil), src.ImpeachInfos...)
	}
	return cp
}

// normalizeLeagueInfo ensures all C++-required binary blobs and default slices are populated.
// Returns true if any field had to be initialized or corrected.
func normalizeLeagueInfo(li *uproto.LeagueInfo) bool {
	changed := false
	if li.Level == 0 {
		li.Level = 1
		changed = true
	}
	if len(li.Reputation) < 24 {
		li.Reputation = encodeDefaultReputation()
		changed = true
	}
	if len(li.IncReputation) < 24 {
		li.IncReputation = encodeDefaultReputation()
		changed = true
	}
	if len(li.BossInfos) < 3 {
		for len(li.BossInfos) < 3 {
			li.BossInfos = append(li.BossInfos, uproto.LeagueBossInfo{})
		}
		changed = true
	}
	if len(li.UpdateBossInfoTime) < 4 {
		li.UpdateBossInfoTime = make([]byte, 4)
		changed = true
	}
	if len(li.Rights) == 0 {
		li.Rights = append([]uproto.LeagueRightsInfo(nil), defaultRightsTable...)
		changed = true
	}
	if len(li.SkillInfo) == 0 {
		li.SkillInfo = append([]uproto.LeagueCasteSkillItemInfo(nil), defaultSkillInfoTable...)
		changed = true
	}
	var full, resv uint8
	for i := range li.Members {
		if li.Members[i].Caste > 0 {
			if full < 255 {
				full++
			}
		} else if resv < 255 {
			resv++
		}
	}
	if li.FullMembersNum != full {
		li.FullMembersNum = full
		changed = true
	}
	if li.ReserveMembersNum != resv {
		li.ReserveMembersNum = resv
		changed = true
	}
	return changed
}

// LeagueManager caches active leagues in memory and maintains role->league reverse lookups.
type LeagueManager struct {
	mu           sync.RWMutex
	byID         map[int64]uproto.LeagueInfo
	order        []int64
	roleToLeague map[int64]int64
}

func newLeagueManager() *LeagueManager {
	return &LeagueManager{
		byID:         make(map[int64]uproto.LeagueInfo),
		roleToLeague: make(map[int64]int64),
	}
}

// Put inserts or replaces a normalized deep copy of li and updates the role->league index.
func (lm *LeagueManager) Put(li uproto.LeagueInfo) {
	if li.LeagueId <= 0 {
		return
	}
	cp := cloneLeagueInfo(li)
	normalizeLeagueInfo(&cp)

	lm.mu.Lock()
	if prev, exists := lm.byID[cp.LeagueId]; exists {
		for i := range prev.Members {
			if lm.roleToLeague[prev.Members[i].Roleid] == cp.LeagueId {
				delete(lm.roleToLeague, prev.Members[i].Roleid)
			}
		}
	} else {
		lm.order = append(lm.order, cp.LeagueId)
		sort.Slice(lm.order, func(i, j int) bool { return lm.order[i] < lm.order[j] })
	}
	lm.byID[cp.LeagueId] = cp
	for i := range cp.Members {
		lm.roleToLeague[cp.Members[i].Roleid] = cp.LeagueId
	}
	lm.mu.Unlock()
}

// Delete removes a league from cache and clears its members' reverse index entries.
func (lm *LeagueManager) Delete(leagueID int64) {
	lm.mu.Lock()
	if prev, ok := lm.byID[leagueID]; ok {
		for i := range prev.Members {
			if lm.roleToLeague[prev.Members[i].Roleid] == leagueID {
				delete(lm.roleToLeague, prev.Members[i].Roleid)
			}
		}
		delete(lm.byID, leagueID)
		for i, id := range lm.order {
			if id == leagueID {
				lm.order = append(lm.order[:i], lm.order[i+1:]...)
				break
			}
		}
	}
	lm.mu.Unlock()
}

// Get returns a deep copy of LeagueInfo by ID.
func (lm *LeagueManager) Get(id int64) (uproto.LeagueInfo, bool) {
	lm.mu.RLock()
	li, ok := lm.byID[id]
	lm.mu.RUnlock()
	if !ok {
		return uproto.LeagueInfo{}, false
	}
	return cloneLeagueInfo(li), true
}

// LeagueIDForRole returns the cached leagueID for roleID, or 0 if none.
func (lm *LeagueManager) LeagueIDForRole(roleID int64) int64 {
	lm.mu.RLock()
	lid := lm.roleToLeague[roleID]
	lm.mu.RUnlock()
	return lid
}

// SetCampID updates the cached CampId of leagueID and returns a deep copy.
func (lm *LeagueManager) SetCampID(leagueID int64, campID uint8) (uproto.LeagueInfo, bool) {
	lm.mu.Lock()
	li, ok := lm.byID[leagueID]
	if !ok {
		lm.mu.Unlock()
		return uproto.LeagueInfo{}, false
	}
	li.CampId = campID
	lm.byID[leagueID] = li
	lm.mu.Unlock()
	return cloneLeagueInfo(li), true
}

// PersistCampID updates the league's CampId in DB via DBImmUpdateLeague and updates the cache.
func (lm *LeagueManager) PersistCampID(s *Server, roleID, leagueID int64, uclientSID uint32, campID uint8) uint32 {
	li, ok := lm.Get(leagueID)
	if !ok {
		return uint32(uproto.ErrCampNotInLeague)
	}
	li.CampId = campID
	if s != nil && s.db != nil {
		if rc := s.persistLeagueImmUpdate(roleID, uclientSID, li, 0, nil); rc != uint32(uproto.ErrSuccess) {
			return rc
		}
	}
	lm.SetCampID(leagueID, campID)
	return uint32(uproto.ErrSuccess)
}

// BuildForClient constructs the per-client LeagueGet_Re payload matching C++ League::GetLeagueInfo.
func (lm *LeagueManager) BuildForClient(leagueID, roleID int64, isOnline func(int64) bool) (uproto.LeagueInfo, bool) {
	lm.mu.RLock()
	raw, ok := lm.byID[leagueID]
	lm.mu.RUnlock()
	if !ok {
		return uproto.LeagueInfo{}, false
	}
	li := cloneLeagueInfo(raw)
	normalizeLeagueInfo(&li)
	li.SaveTime = int32(time.Now().Unix())

	if roleID > 0 {
		var self []uproto.LeagueMemberInfo
		for i := range li.Members {
			if li.Members[i].Roleid == roleID {
				m := li.Members[i]
				if isOnline != nil && isOnline(m.Roleid) {
					m.Status = 1
					m.OfflineTime = 0
				} else {
					m.Status = 0
				}
				self = []uproto.LeagueMemberInfo{m}
				break
			}
		}
		li.Members = self
		li.Applys = nil
	} else if isOnline != nil {
		for i := range li.Members {
			if isOnline(li.Members[i].Roleid) {
				li.Members[i].Status = 1
				li.Members[i].OfflineTime = 0
			} else {
				li.Members[i].Status = 0
			}
		}
	}
	return li, true
}

// Page returns one paginated slice of LeagueBasicInfo items and total page count.
func (lm *LeagueManager) Page(pageNum uint32, pageSize int) ([]uproto.LeagueBasicInfo, uint32) {
	if pageSize <= 0 {
		pageSize = leaguePageSize
	}
	lm.mu.RLock()
	defer lm.mu.RUnlock()

	total := len(lm.order)
	if total == 0 {
		return nil, 0
	}
	pageTotal := uint32((total + pageSize - 1) / pageSize)
	start := int(pageNum) * pageSize
	if start >= total {
		return nil, pageTotal
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := make([]uproto.LeagueBasicInfo, 0, end-start)
	for _, id := range lm.order[start:end] {
		li := lm.byID[id]
		var chairName []byte
		for i := range li.Members {
			if li.Members[i].Roleid == li.ChairmanId {
				chairName = bytes.Clone(li.Members[i].Name)
				break
			}
		}
		if len(chairName) == 0 && len(li.Members) > 0 {
			chairName = bytes.Clone(li.Members[0].Name)
		}
		items = append(items, uproto.LeagueBasicInfo{
			LeagueId:     li.LeagueId,
			LeagueName:   bytes.Clone(li.LeagueName),
			ChairmanName: chairName,
			Level:        li.Level,
			MemberNum:    uint16(len(li.Members)),
			Development:  li.Development,
			Status:       li.Status,
			CampId:       li.CampId,
		})
	}
	return items, pageTotal
}

// SnapshotAll returns deep-copied snapshots of all cached leagues.
func (lm *LeagueManager) SnapshotAll() []uproto.LeagueInfo {
	lm.mu.RLock()
	out := make([]uproto.LeagueInfo, 0, len(lm.order))
	for _, id := range lm.order {
		out = append(out, cloneLeagueInfo(lm.byID[id]))
	}
	lm.mu.RUnlock()
	return out
}

// LoadFromDB populates LeagueManager via DBGetAllLeagueInfo RPC pagination
// and persists any legacy records that lacked required default buffers.
func (lm *LeagueManager) LoadFromDB(s *Server) {
	var nextID int64
	loaded := 0
	var toUpgrade []uproto.LeagueInfo
	for iter := 0; iter < 1000; iter++ {
		resBytes, err := s.db.CallRPCSync(uproto.TypeDBGetAllLeagueInfo, &uproto.DBGetAllLeagueInfoReq{
			LeagueId: nextID,
		}, 10*time.Second)
		if err != nil {
			log.Printf("ctrl[league] LoadFromDB failed: %v", err)
			return
		}
		var res uproto.DBGetAllLeagueInfoRes
		if decodeProto(resBytes, &res) != nil || res.Retcode != uint32(uproto.ErrSuccess) {
			return
		}
		for i := range res.Leagues {
			li := cloneLeagueInfo(res.Leagues[i])
			upgraded := normalizeLeagueInfo(&li)
			lm.Put(li)
			loaded++
			if upgraded {
				toUpgrade = append(toUpgrade, li)
			}
		}
		if res.NextLeagueId <= 0 || res.NextLeagueId <= nextID {
			break
		}
		nextID = res.NextLeagueId
	}
	for i := range toUpgrade {
		_ = s.persistLeagueUpdate(toUpgrade[i])
	}
	for _, lp := range s.lines.Peers() {
		lm.SyncAllReputationToLine(lp)
	}
	if s != nil && s.tops != nil {
		for _, li := range lm.SnapshotAll() {
			s.tops.UpdateLeagueTop(s, li)
		}
	}
	if loaded > 0 {
		log.Printf("ctrl[league] loaded %d leagues from db (upgraded=%d)", loaded, len(toUpgrade))
	}
}

// SyncAllReputationToLine pushes all cached league Reputation (category 0) and
// IncReputation (category 1) tables to a GS line via TypeLeagueSyncReputation (965).
func (lm *LeagueManager) SyncAllReputationToLine(p *PeerConn) {
	if p == nil {
		return
	}
	lm.mu.RLock()
	cat0 := make([]uproto.LeagueReputationEntry, 0, len(lm.order))
	cat1 := make([]uproto.LeagueReputationEntry, 0, len(lm.order))
	for _, id := range lm.order {
		li := lm.byID[id]
		if len(li.Reputation) > 0 {
			cat0 = append(cat0, uproto.LeagueReputationEntry{
				Leagueid:   id,
				Reputation: bytes.Clone(li.Reputation),
			})
		}
		if len(li.IncReputation) > 0 {
			cat1 = append(cat1, uproto.LeagueReputationEntry{
				Leagueid:   id,
				Reputation: bytes.Clone(li.IncReputation),
			})
		}
	}
	lm.mu.RUnlock()

	_ = p.SendProto(uproto.TypeLeagueSyncReputation, &uproto.LeagueSyncReputation{
		Category: 0,
		List:     cat0,
	})
	_ = p.SendProto(uproto.TypeLeagueSyncReputation, &uproto.LeagueSyncReputation{
		Category: 1,
		List:     cat1,
	})
}

// --- Server league helpers ---

func (s *Server) isRoleOnline(roleID int64) bool {
	_, ok := s.roles.GetOnline(roleID)
	return ok
}

func (s *Server) persistLeagueUpdate(li uproto.LeagueInfo) uint32 {
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBUpdateLeague, &uproto.DBUpdateLeagueReq{
		LeagueInfo: li,
	}, 10*time.Second)
	if err != nil {
		return uint32(uproto.ErrCommunication)
	}
	var res uproto.DBUpdateLeagueRes
	if decodeProto(resBytes, &res) != nil {
		return uint32(uproto.ErrDBDecode)
	}
	return res.Retcode
}

func (s *Server) persistLeagueImmUpdate(roleID int64, uclientSID uint32, li uproto.LeagueInfo, targetID int64, changes []uproto.LeagueCasteChange) uint32 {
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBImmUpdateLeague, &uproto.DBImmUpdateLeagueReq{
		Roleid:           roleID,
		UclientSid:       uclientSID,
		LeagueInfo:       li,
		TargetRoleId:     targetID,
		RoleCasteChanges: changes,
	}, 10*time.Second)
	if err != nil {
		return uint32(uproto.ErrCommunication)
	}
	var res uproto.DBImmUpdateLeagueRes
	if decodeProto(resBytes, &res) != nil {
		return uint32(uproto.ErrDBDecode)
	}
	return res.Retcode
}

// Param of LeagueSync: how the role came to it. The line takes a part of the
// contribution (LEAGUE_CONFIG *_leave_cost_reputation) for 1 and 2.
const (
	leagueSyncExpelled uint32 = 1 // or the guild is gone
	leagueSyncWithdrew uint32 = 2
	leagueSyncLogin    uint32 = 4 // LeagueManager::correctRoleLeague
)

func (s *Server) syncRoleLeagueToGS(roleID, leagueID int64, caste, level uint8, param ...uint32) {
	online, ok := s.roles.GetOnline(roleID)
	if !ok || online.LineID <= 0 {
		return
	}
	_ = s.lines.SendProtoToLine(online.LineID, uproto.TypeLeagueSync, &uproto.LeagueSync{
		Roleid:      roleID,
		LeagueId:    leagueID,
		Rank:        caste,
		LeagueLevel: level,
		Param:       append(param, 0)[0],
	})
}

func (s *Server) notifyLeagueMembersGate(li uproto.LeagueInfo, excludeRoleID int64, minCaste uint8, typeID uint32, build func(o *OnlineRole) gnetEncoder) {
	for i := range li.Members {
		m := &li.Members[i]
		if m.Roleid == excludeRoleID || m.Caste < minCaste {
			continue
		}
		if online, ok := s.roles.GetOnline(m.Roleid); ok && online.GateSID != 0 {
			_ = s.gates.SendProtoToGate(online.GateSID, typeID, build(online))
		}
	}
}

func (s *Server) multicastLeagueProto(li uproto.LeagueInfo, minCaste, maxCaste uint8, typeID uint32, msg gnetEncoder) {
	pw := gnet.NewWriter(64)
	msg.Encode(pw)
	fw := gnet.NewWriter(pw.Len() + 12)
	fw.CompactUint(typeID)
	fw.Octets(pw.Bytes())
	raw := fw.Bytes()

	byGate := make(map[uint32][]uproto.Player)
	for i := range li.Members {
		m := &li.Members[i]
		if m.Caste < minCaste || m.Caste > maxCaste {
			continue
		}
		if online, ok := s.roles.GetOnline(m.Roleid); ok && online.GateSID != 0 {
			byGate[online.GateSID] = append(byGate[online.GateSID], uproto.Player{
				Roleid:     online.RoleID,
				UclientSid: online.UclientSid,
			})
		}
	}
	for gateSID, players := range byGate {
		_ = s.gates.SendProtoToGate(gateSID, uproto.TypeMultiSendProtocol, &uproto.MultiSendProtocol{
			Playerlist: players,
			Proto:      raw,
		})
	}
}

func (s *Server) broadcastLeagueReputation(li uproto.LeagueInfo, category int8, rep []byte) {
	// GS only accepts TypeLeagueSyncReputation (965); sending 966 disconnects GS!
	s.lines.BroadcastProto(uproto.TypeLeagueSyncReputation, &uproto.LeagueSyncReputation{
		Category: category,
		List: []uproto.LeagueReputationEntry{{
			Leagueid:   li.LeagueId,
			Reputation: rep,
		}},
	}, 0)
	s.multicastLeagueProto(li, 0, 5, uproto.TypeLeagueReputationNotify, &uproto.LeagueReputationNotify{
		LeagueId:   li.LeagueId,
		Category:   category,
		Reputation: rep,
	})
}

func (s *Server) buildMemberFromProfile(roleID int64, caste uint8, now int64) uproto.LeagueMemberInfo {
	m := uproto.LeagueMemberInfo{
		Roleid:         roleID,
		Level:          1,
		LeagueJoinTime: now,
		Caste:          caste,
	}
	if o, ok := s.roles.GetOnline(roleID); ok {
		m.Name = bytes.Clone(o.Name)
		m.Gender = o.Gender
		if o.Level > 0 {
			m.Level = uint16(o.Level)
		}
		m.Prof = o.Prof
		m.Status = 1
	}
	if c := s.ensureCachedRole(roleID); c != nil {
		if len(m.Name) == 0 {
			m.Name = bytes.Clone(c.Info.Name)
		}
		if m.Gender == 0 {
			m.Gender = c.Info.Gender
		}
		if c.Info.Level > 0 && uint16(c.Info.Level) > m.Level {
			m.Level = uint16(c.Info.Level)
		}
		if m.Prof == 0 {
			m.Prof = c.Info.Prof
		}
		m.FightValue = uint32(c.Info.FightValue)
	}
	return m
}

func (s *Server) resolveRoleLeague(roleID int64) (uproto.LeagueInfo, int, bool) {
	lid := s.leagues.LeagueIDForRole(roleID)
	if lid <= 0 {
		if c := s.ensureCachedRole(roleID); c != nil && c.Info.LeagueId > 0 {
			lid = c.Info.LeagueId
		}
	}
	if lid <= 0 {
		return uproto.LeagueInfo{}, -1, false
	}
	li, ok := s.leagues.Get(lid)
	if !ok && s.db != nil {
		if resBytes, err := s.db.CallRPCSync(uproto.TypeDBGetLeague, &uproto.DBGetLeagueReq{
			Roleid:   roleID,
			LeagueId: lid,
		}, 10*time.Second); err == nil {
			var dbRes uproto.DBGetLeagueRes
			if decodeProto(resBytes, &dbRes) == nil && dbRes.Retcode == uint32(uproto.ErrSuccess) {
				li = dbRes.LeagueInfo
				if normalizeLeagueInfo(&li) {
					_ = s.persistLeagueUpdate(li)
				}
				s.leagues.Put(li)
				ok = true
			}
		}
	}
	if !ok {
		return uproto.LeagueInfo{}, -1, false
	}
	for i := range li.Members {
		if li.Members[i].Roleid == roleID {
			return li, i, true
		}
	}
	return uproto.LeagueInfo{}, -1, false
}

func (s *Server) onRoleLeagueOnline(roleID int64) {
	s.onExtRoleOnline(roleID) // managers_ext.go (spread)
	li, idx, ok := s.resolveRoleLeague(roleID)
	if !ok {
		if s.outOfLeague(roleID) {
			s.roles.SetLeague(roleID, 0, 0)
			s.syncRoleLeagueToGS(roleID, 0, 0, 0, leagueSyncLogin)
		}
		return
	}
	li.Members[idx].Status = 1
	li.Members[idx].OfflineTime = 0
	if o, okO := s.roles.GetOnline(roleID); okO {
		if o.Level > 0 {
			li.Members[idx].Level = uint16(o.Level)
		}
		if len(o.Name) > 0 {
			li.Members[idx].Name = bytes.Clone(o.Name)
		}
	}
	s.leagues.Put(li)
	s.roles.SetLeague(roleID, li.LeagueId, li.Members[idx].Caste)
	s.syncRoleLeagueToGS(roleID, li.LeagueId, li.Members[idx].Caste, uint8(li.Level), leagueSyncLogin)
}

// outOfLeague: the role is in no guild for sure (its guild may be not loaded).
func (s *Server) outOfLeague(roleID int64) bool {
	if s.cfg.CentralCS || s.leagues.LeagueIDForRole(roleID) > 0 {
		return false
	}
	c := s.ensureCachedRole(roleID)
	if c == nil {
		return false
	}
	if c.Info.LeagueId <= 0 {
		return true
	}
	_, there := s.leagues.Get(c.Info.LeagueId)
	return there // the guild does not know the role
}

func (s *Server) onRoleLeagueOffline(roleID int64) {
	s.onExtRoleOffline(roleID) // managers_ext.go (spread)
	lid := s.leagues.LeagueIDForRole(roleID)
	if lid <= 0 {
		return
	}
	li, ok := s.leagues.Get(lid)
	if !ok {
		return
	}
	for i := range li.Members {
		if li.Members[i].Roleid == roleID {
			li.Members[i].Status = 0
			li.Members[i].OfflineTime = time.Now().Unix()
			s.leagues.Put(li)
			return
		}
	}
}

// --- Guild & Spread handlers ---

const (
	errLeagueLevel = 0xe1
	leagueCostCash = 1    // GPlayerCreateLeague.CostType; 0: money
	leagueOpRename = 0x14 // DBOpLeagueReq.Category
)

// leagueCost is LeagueManager::GetConfig: LEAGUE_CONFIG create_require_*,
// cash_create_init_level, and SPECIAL_ID_CONFIG rename_league_cash.
type leagueCost struct{ minLevel, money, cash, cashLevel, rename int32 }

func (s *Server) leagueCosts() (c leagueCost) {
	el, err := s.elements()
	if err != nil || el == nil {
		log.Printf("ctrl[league] no game data, leagues cost nothing: %v", err)
		return c
	}
	eachRecord(el, "LEAGUE_CONFIG", func(r *gamedata.Record) {
		c.minLevel, c.money = recInt(r, "create_require_player_level"), recInt(r, "create_require_money")
		c.cash, c.cashLevel = recInt(r, "create_require_cash"), recInt(r, "cash_create_init_level")
	})
	eachRecord(el, "SPECIAL_ID_CONFIG", func(r *gamedata.Record) { c.rename = recInt(r, "rename_league_cash") })
	return c
}

func (s *Server) handleGPlayerCreateLeague(p *PeerConn, body []byte) {
	var msg uproto.GPlayerCreateLeague
	if err := decodeProto(body, &msg); err != nil {
		return
	}

	online, hasOnline := s.roles.GetOnline(msg.Roleid)
	uclientSID := msg.UclientSid
	var gateSID uint32
	if hasOnline {
		gateSID = online.GateSID
		if uclientSID == 0 {
			uclientSID = online.UclientSid
		}
	}

	sendEndSync := func(ret int32, vd uproto.VitalRoleData) {
		_ = p.SendProto(uproto.TypeVDataEndSync, &uproto.VDataEndSync{
			TID:     0,
			Retcode: ret,
			Roleid:  msg.Roleid,
			Vdata:   vd,
		})
	}
	sendGateRe := func(ret uint32, li uproto.LeagueInfo) {
		if gateSID == 0 {
			return
		}
		_ = s.gates.SendProtoToGate(gateSID, uproto.TypeCreateLeagueRe, &uproto.CreateLeagueRe{
			Retcode:    ret,
			Roleid:     msg.Roleid,
			UclientSid: uclientSID,
			LeagueInfo: li,
		})
	}

	now := time.Now().Unix()
	member := s.buildMemberFromProfile(msg.Roleid, leagueCasteChairman, now)
	member.Status = 1

	li := uproto.LeagueInfo{
		LeagueName:     bytes.Clone(msg.LeagueName),
		Level:          1,
		CreateTime:     now,
		ChairmanId:     msg.Roleid,
		Members:        []uproto.LeagueMemberInfo{member},
		FullMembersNum: 1,
		SaveTime:       int32(now),
	}
	normalizeLeagueInfo(&li)

	cost := s.leagueCosts()
	if prof := s.ensureCachedRole(msg.Roleid); prof != nil && int32(prof.Info.Level) < cost.minLevel {
		sendGateRe(errLeagueLevel, uproto.LeagueInfo{})
		sendEndSync(errLeagueLevel, msg.Vdata)
		return
	}
	amount := cost.money
	if msg.CostType == leagueCostCash {
		amount = cost.cash
		li.Level = uint16(max(cost.cashLevel, 1))
	}

	resBytes, err := s.db.CallRPCSync(uproto.TypeDBCreateLeague, &uproto.DBCreateLeagueReq{
		Roleid:     msg.Roleid,
		LeagueInfo: li,
		CostAmount: int64(amount),
		CostType:   msg.CostType,
		Vdata:      msg.Vdata,
	}, 10*time.Second)
	if err != nil {
		log.Printf("ctrl[league] DBCreateLeague RPC err role=%d: %v", msg.Roleid, err)
		sendEndSync(uproto.ErrCommunication, msg.Vdata)
		sendGateRe(uint32(uproto.ErrCommunication), uproto.LeagueInfo{})
		return
	}

	var dbRes uproto.DBCreateLeagueRes
	if decodeProto(resBytes, &dbRes) != nil {
		sendEndSync(uproto.ErrDBDecode, msg.Vdata)
		sendGateRe(uint32(uproto.ErrDBDecode), uproto.LeagueInfo{})
		return
	}

	log.Printf("ctrl[league] create role=%d ret=%d league_id=%d", msg.Roleid, dbRes.Retcode, dbRes.LeagueInfo.LeagueId)
	if dbRes.Retcode == uint32(uproto.ErrSuccess) {
		normalizeLeagueInfo(&dbRes.LeagueInfo)
		s.leagues.Put(dbRes.LeagueInfo)
		if s.tops != nil {
			s.tops.UpdateLeagueTop(s, dbRes.LeagueInfo)
		}
		s.roles.SetLeague(msg.Roleid, dbRes.LeagueInfo.LeagueId, leagueCasteChairman)
		s.broadcastLeagueReputation(dbRes.LeagueInfo, 0, dbRes.LeagueInfo.Reputation)
		s.broadcastLeagueReputation(dbRes.LeagueInfo, 1, dbRes.LeagueInfo.IncReputation)
		_ = p.SendProto(uproto.TypeLeagueSync, &uproto.LeagueSync{
			Roleid:      msg.Roleid,
			LeagueId:    dbRes.LeagueInfo.LeagueId,
			Rank:        leagueCasteChairman,
			LeagueLevel: uint8(dbRes.LeagueInfo.Level),
			Param:       0,
		})
		sendGateRe(dbRes.Retcode, dbRes.LeagueInfo)
		sendEndSync(0, dbRes.Vdata)
		if msg.CostType != leagueCostCash {
			amount = 0
		}
		_ = p.SendProto(uproto.TypeSyncCreateLeagueInfo, &uproto.SyncCreateLeagueInfo{
			Roleid:   msg.Roleid,
			CostCash: amount,
		})
		return
	}

	sendGateRe(dbRes.Retcode, uproto.LeagueInfo{})
	sendEndSync(int32(dbRes.Retcode), dbRes.Vdata)
}

func (s *Server) handleLeagueGet(p *PeerConn, body []byte) {
	var msg uproto.LeagueGet
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueGetRe{
		Retcode:    uint32(uproto.ErrDBNotFound),
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if li, _, ok := s.resolveRoleLeague(msg.Roleid); ok {
		if clientInfo, ok2 := s.leagues.BuildForClient(li.LeagueId, msg.Roleid, s.isRoleOnline); ok2 {
			re.Retcode = uint32(uproto.ErrSuccess)
			re.LeagueInfo = clientInfo
		}
	}
	_ = p.SendProto(uproto.TypeLeagueGetRe, re)
}

func (s *Server) handleGetLeagueBriefInfo(p *PeerConn, body []byte) {
	var msg uproto.GetLeagueBriefInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GetLeagueBriefInfoRe{
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if li, ok := s.leagues.Get(msg.LeagueId); ok {
		re.LeagueInfo = uproto.LeagueBriefInfo{
			LeagueId:   li.LeagueId,
			LeagueName: li.LeagueName,
			Level:      li.Level,
			Status:     li.Status,
		}
	}
	_ = p.SendProto(uproto.TypeGetLeagueBriefInfoRe, re)
}

func (s *Server) handleGetLeagueBasicInfoList(p *PeerConn, body []byte) {
	var msg uproto.GetLeagueBasicInfoList
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	items, total := s.leagues.Page(msg.PageNum, leaguePageSize)
	_ = p.SendProto(uproto.TypeGetLeagueBasicInfoListRe, &uproto.GetLeagueBasicInfoListRe{
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		PageNum:    msg.PageNum,
		PageTotal:  total,
		Leagues:    items,
	})
}

func (s *Server) handleGetLeagueMemberInfo(p *PeerConn, body []byte) {
	var msg uproto.GetLeagueMemberInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GetLeagueMemberInfoRe{
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		Page:       msg.Page,
	}
	li, _, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok {
		_ = p.SendProto(uproto.TypeGetLeagueMemberInfoRe, re)
		return
	}
	for i := range li.Members {
		if s.isRoleOnline(li.Members[i].Roleid) {
			li.Members[i].Status = 1
			li.Members[i].OfflineTime = 0
		} else {
			li.Members[i].Status = 0
		}
	}
	sort.Slice(li.Members, func(i, j int) bool {
		if li.Members[i].Status != li.Members[j].Status {
			return li.Members[i].Status > li.Members[j].Status
		}
		if li.Members[i].Caste != li.Members[j].Caste {
			return li.Members[i].Caste > li.Members[j].Caste
		}
		return li.Members[i].Roleid < li.Members[j].Roleid
	})
	total := len(li.Members)
	if total > 0 {
		re.PageTotal = uint32((total + leaguePageSize - 1) / leaguePageSize)
		start := int(msg.Page) * leaguePageSize
		if start < total {
			end := start + leaguePageSize
			if end > total {
				end = total
			}
			re.Members = li.Members[start:end]
		}
	}
	_ = p.SendProto(uproto.TypeGetLeagueMemberInfoRe, re)
}

func (s *Server) handleGetLeagueApplyList(p *PeerConn, body []byte) {
	var msg uproto.GetLeagueApplyList
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GetLeagueApplyListRe{
		Retcode:    uint32(uproto.ErrSuccess),
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		PageNum:    msg.PageNum,
	}
	li, _, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok {
		re.Retcode = uint32(uproto.ErrDBNotFound)
		_ = p.SendProto(uproto.TypeGetLeagueApplyListRe, re)
		return
	}
	total := len(li.Applys)
	if total > 0 {
		re.PageTotal = uint32((total + leaguePageSize - 1) / leaguePageSize)
		start := int(msg.PageNum) * leaguePageSize
		if start < total {
			end := start + leaguePageSize
			if end > total {
				end = total
			}
			re.ApplyInfos = li.Applys[start:end]
		}
	}
	_ = p.SendProto(uproto.TypeGetLeagueApplyListRe, re)
}

func (s *Server) handleModifyLeagueAnnounce(p *PeerConn, body []byte) {
	var msg uproto.ModifyLeagueAnnounce
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueSimpleRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if li, idx, ok := s.resolveRoleLeague(msg.Roleid); ok && li.Members[idx].Caste >= leagueCasteVice {
		li.Announce = bytes.Clone(msg.LeagueAnnounce)
		dataW := gnet.NewWriter(len(msg.LeagueAnnounce) + 8)
		dataW.I32(int32(time.Now().Unix()))
		dataW.Octets(msg.LeagueAnnounce)
		lm := uproto.LeagueMessageInfo{
			Roleid:   msg.Roleid,
			RoleName: bytes.Clone(li.Members[idx].Name),
			Category: 8,
			Forever:  0,
			Data:     dataW.Bytes(),
		}
		li.Messages = append(li.Messages, lm)
		if len(li.Messages) > 50 {
			li.Messages = li.Messages[len(li.Messages)-50:]
		}
		if ret := s.persistLeagueUpdate(li); ret == uint32(uproto.ErrSuccess) {
			s.leagues.Put(li)
			re.Retcode = ret
			_ = p.SendProto(uproto.TypeModifyLeagueAnnounceRe, re)
			s.multicastLeagueProto(li, 0, 5, uproto.TypeLeagueBroadcast, &uproto.LeagueBroadcast{MsgInfo: lm})
			return
		} else {
			re.Retcode = ret
		}
	}
	_ = p.SendProto(uproto.TypeModifyLeagueAnnounceRe, re)
}

func (s *Server) handleSetAutoJoinLeagueCfg(p *PeerConn, body []byte) {
	var msg uproto.SetAutoJoinLeagueCfg
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.SetAutoJoinLeagueCfgRe{
		Retcode:        uproto.ErrImpossible,
		Roleid:         msg.Roleid,
		UclientSid:     msg.UclientSid,
		AutoJoinSwitch: msg.AutoJoinSwitch,
		LevelMin:       msg.LevelMin,
	}
	if li, idx, ok := s.resolveRoleLeague(msg.Roleid); ok && li.Members[idx].Caste >= leagueCasteVice {
		li.AutoJoinSwitch = msg.AutoJoinSwitch
		li.AutoJoinLevelMin = msg.LevelMin
		if ret := s.persistLeagueUpdate(li); ret == uint32(uproto.ErrSuccess) {
			s.leagues.Put(li)
			re.Retcode = uproto.ErrSuccess
		} else {
			re.Retcode = int32(ret)
		}
	}
	_ = p.SendProto(uproto.TypeSetAutoJoinLeagueCfgRe, re)
}

func (s *Server) handleLeagueModifyRights(p *PeerConn, body []byte) {
	var msg uproto.LeagueModifyRights
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueModifyRightsRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		Rights:     msg.Rights,
	}
	if li, idx, ok := s.resolveRoleLeague(msg.Roleid); ok && li.Members[idx].Caste == leagueCasteChairman {
		li.Rights = append([]uproto.LeagueRightsInfo(nil), msg.Rights...)
		if ret := s.persistLeagueUpdate(li); ret == uint32(uproto.ErrSuccess) {
			s.leagues.Put(li)
			re.Retcode = ret
		} else {
			re.Retcode = ret
		}
	}
	_ = p.SendProto(uproto.TypeLeagueModifyRightsRe, re)
}

func (s *Server) handleLeagueModifyCasteName(p *PeerConn, body []byte) {
	var msg uproto.LeagueModifyCasteName
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueSimpleRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if li, idx, ok := s.resolveRoleLeague(msg.Roleid); ok && li.Members[idx].Caste == leagueCasteChairman {
		updated := false
		for i := range li.Castenames {
			if li.Castenames[i].Caste == msg.Caste {
				li.Castenames[i].Name = bytes.Clone(msg.CasteName)
				updated = true
				break
			}
		}
		if !updated {
			li.Castenames = append(li.Castenames, uproto.LeagueCasteNameInfo{
				Caste: msg.Caste,
				Name:  bytes.Clone(msg.CasteName),
			})
		}
		if ret := s.persistLeagueUpdate(li); ret == uint32(uproto.ErrSuccess) {
			s.leagues.Put(li)
			re.Retcode = ret
		} else {
			re.Retcode = ret
		}
	}
	_ = p.SendProto(uproto.TypeLeagueModifyCasteNameRe, re)
}

func (s *Server) addMemberToLeague(actorRoleID int64, actorUclientSID uint32, li *uproto.LeagueInfo, newRoleID int64) (uproto.LeagueMemberInfo, uint32) {
	now := time.Now().Unix()
	member := s.buildMemberFromProfile(newRoleID, leagueCasteMember, now)
	li.Members = append(li.Members, member)
	normalizeLeagueInfo(li)
	changes := []uproto.LeagueCasteChange{{Roleid: newRoleID, NewCaste: leagueCasteMember}}
	ret := s.persistLeagueImmUpdate(actorRoleID, actorUclientSID, *li, newRoleID, changes)
	if ret != uint32(uproto.ErrSuccess) {
		return uproto.LeagueMemberInfo{}, ret
	}
	s.leagues.Put(*li)
	if s.tops != nil {
		s.tops.UpdateLeagueTop(s, *li)
	}
	s.roles.SetLeague(newRoleID, li.LeagueId, leagueCasteMember)
	s.syncRoleLeagueToGS(newRoleID, li.LeagueId, leagueCasteMember, uint8(li.Level))
	s.notifyLeagueMembersGate(*li, newRoleID, 0, uproto.TypeLeagueAddMember, func(o *OnlineRole) gnetEncoder {
		return &uproto.LeagueAddMember{
			Roleid:     o.RoleID,
			UclientSid: o.UclientSid,
			MemberInfo: member,
		}
	})
	return member, ret
}

func (s *Server) handleApplyJoinLeague(p *PeerConn, body []byte) {
	var msg uproto.ApplyJoinLeague
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.ApplyJoinLeagueRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		LeagueId:   msg.LeagueId,
	}
	if _, _, alreadyIn := s.resolveRoleLeague(msg.Roleid); alreadyIn {
		_ = p.SendProto(uproto.TypeApplyJoinLeagueRe, re)
		return
	}
	li, ok := s.leagues.Get(msg.LeagueId)
	if !ok {
		re.Retcode = uint32(uproto.ErrDBNotFound)
		_ = p.SendProto(uproto.TypeApplyJoinLeagueRe, re)
		return
	}

	now := time.Now().Unix()
	prof := s.buildMemberFromProfile(msg.Roleid, leagueCasteMember, now)
	if li.AutoJoinSwitch != 0 && prof.Level >= uint16(li.AutoJoinLevelMin) {
		if _, ret := s.addMemberToLeague(msg.Roleid, msg.UclientSid, &li, msg.Roleid); ret == uint32(uproto.ErrSuccess) {
			re.Retcode = ret
			_ = p.SendProto(uproto.TypeApplyJoinLeagueRe, re)
			_ = p.SendProto(uproto.TypeJoinLeagueResult, &uproto.JoinLeagueResult{
				Roleid:     msg.Roleid,
				UclientSid: msg.UclientSid,
				BAgree:     1,
			})
			return
		}
		_ = p.SendProto(uproto.TypeApplyJoinLeagueRe, re)
		return
	}

	app := uproto.LeagueApplyInfo{
		Roleid:     msg.Roleid,
		Gender:     prof.Gender,
		Level:      prof.Level,
		Prof:       prof.Prof,
		FightValue: prof.FightValue,
		Name:       prof.Name,
		ApplyTime:  now,
	}
	replaced := false
	for i := range li.Applys {
		if li.Applys[i].Roleid == msg.Roleid {
			li.Applys[i] = app
			replaced = true
			break
		}
	}
	if !replaced {
		li.Applys = append(li.Applys, app)
	}
	if ret := s.persistLeagueUpdate(li); ret == uint32(uproto.ErrSuccess) {
		s.leagues.Put(li)
		re.Retcode = ret
		s.notifyLeagueMembersGate(li, msg.Roleid, leagueCasteOfficer, uproto.TypeNewApplyJoinLeague, func(o *OnlineRole) gnetEncoder {
			return &uproto.LeagueSimpleReq{
				Roleid:     o.RoleID,
				UclientSid: o.UclientSid,
			}
		})
	} else {
		re.Retcode = ret
	}
	_ = p.SendProto(uproto.TypeApplyJoinLeagueRe, re)
}

func (s *Server) handleLeagueAuditApply(p *PeerConn, body []byte) {
	var msg uproto.LeagueAuditApply
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueAuditApplyRe{
		Retcode:       errLeagueImpossible,
		Roleid:        msg.Roleid,
		UclientSid:    msg.UclientSid,
		ApplyPlayerId: msg.ApplyPlayerId,
		BAgree:        msg.BAgree,
	}
	li, idx, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok || li.Members[idx].Caste < leagueCasteOfficer {
		_ = p.SendProto(uproto.TypeLeagueAuditApplyRe, re)
		return
	}
	found := false
	for i := range li.Applys {
		if li.Applys[i].Roleid == msg.ApplyPlayerId {
			li.Applys = append(li.Applys[:i], li.Applys[i+1:]...)
			found = true
			break
		}
	}
	if !found {
		re.Retcode = uint32(uproto.ErrDBNotFound)
		_ = p.SendProto(uproto.TypeLeagueAuditApplyRe, re)
		return
	}

	if msg.BAgree != 0 {
		if _, _, inGuild := s.resolveRoleLeague(msg.ApplyPlayerId); inGuild {
			_ = s.persistLeagueUpdate(li)
			s.leagues.Put(li)
			_ = p.SendProto(uproto.TypeLeagueAuditApplyRe, re)
			return
		}
		if _, ret := s.addMemberToLeague(msg.Roleid, msg.UclientSid, &li, msg.ApplyPlayerId); ret == uint32(uproto.ErrSuccess) {
			re.Retcode = ret
			if o, okO := s.roles.GetOnline(msg.ApplyPlayerId); okO && o.GateSID != 0 {
				_ = s.gates.SendProtoToGate(o.GateSID, uproto.TypeJoinLeagueResult, &uproto.JoinLeagueResult{
					Roleid:     o.RoleID,
					UclientSid: o.UclientSid,
					BAgree:     1,
				})
			}
		} else {
			re.Retcode = ret
		}
	} else {
		if ret := s.persistLeagueUpdate(li); ret == uint32(uproto.ErrSuccess) {
			s.leagues.Put(li)
			re.Retcode = ret
			if o, okO := s.roles.GetOnline(msg.ApplyPlayerId); okO && o.GateSID != 0 {
				_ = s.gates.SendProtoToGate(o.GateSID, uproto.TypeJoinLeagueResult, &uproto.JoinLeagueResult{
					Roleid:     o.RoleID,
					UclientSid: o.UclientSid,
					BAgree:     0,
				})
			}
		} else {
			re.Retcode = ret
		}
	}
	_ = p.SendProto(uproto.TypeLeagueAuditApplyRe, re)
}

func (s *Server) handleLeagueRefuseAllApply(p *PeerConn, body []byte) {
	var msg uproto.LeagueSimpleReq
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueSimpleRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if li, idx, ok := s.resolveRoleLeague(msg.Roleid); ok && li.Members[idx].Caste >= leagueCasteOfficer {
		li.Applys = nil
		if ret := s.persistLeagueUpdate(li); ret == uint32(uproto.ErrSuccess) {
			s.leagues.Put(li)
			re.Retcode = ret
		} else {
			re.Retcode = ret
		}
	}
	_ = p.SendProto(uproto.TypeLeagueRefuseAllApplyRe, re)
}

func (s *Server) handleLeagueInvite(p *PeerConn, body []byte) {
	var msg uproto.LeagueTargetReq
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueTargetRe{
		Retcode:        errLeagueImpossible,
		Roleid:         msg.Roleid,
		UclientSid:     msg.UclientSid,
		TargetPlayerId: msg.TargetPlayerId,
	}
	li, idx, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok || li.Members[idx].Caste < leagueCasteOfficer {
		_ = p.SendProto(uproto.TypeLeagueInviteRe, re)
		return
	}
	if _, _, inGuild := s.resolveRoleLeague(msg.TargetPlayerId); inGuild {
		_ = p.SendProto(uproto.TypeLeagueInviteRe, re)
		return
	}
	target, okT := s.roles.GetOnline(msg.TargetPlayerId)
	if !okT || target.GateSID == 0 {
		re.Retcode = uint32(uproto.ErrDBNotFound)
		_ = p.SendProto(uproto.TypeLeagueInviteRe, re)
		return
	}
	inviter := li.Members[idx]
	_ = s.gates.SendProtoToGate(target.GateSID, uproto.TypeNotifyLeagueInvite, &uproto.NotifyLeagueInvite{
		Roleid:        target.RoleID,
		UclientSid:    target.UclientSid,
		InviterId:     msg.Roleid,
		InviterName:   inviter.Name,
		InviterLevel:  uint8(inviter.Level),
		InviterProf:   inviter.Prof,
		InviterGender: inviter.Gender,
		LeagueId:      li.LeagueId,
		LeagueName:    li.LeagueName,
	})
	re.Retcode = uint32(uproto.ErrSuccess)
	_ = p.SendProto(uproto.TypeLeagueInviteRe, re)
}

func (s *Server) handleAgreeJoinLeague(p *PeerConn, body []byte) {
	var msg uproto.AgreeJoinLeague
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.AgreeJoinLeagueRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		Agree:      msg.Agree,
	}
	if msg.Agree == 0 {
		re.Retcode = uint32(uproto.ErrSuccess)
		_ = p.SendProto(uproto.TypeAgreeJoinLeagueRe, re)
		return
	}
	if _, _, inGuild := s.resolveRoleLeague(msg.Roleid); inGuild {
		_ = p.SendProto(uproto.TypeAgreeJoinLeagueRe, re)
		return
	}
	li, ok := s.leagues.Get(msg.LeagueId)
	if !ok {
		re.Retcode = uint32(uproto.ErrDBNotFound)
		_ = p.SendProto(uproto.TypeAgreeJoinLeagueRe, re)
		return
	}
	_, ret := s.addMemberToLeague(msg.Roleid, msg.UclientSid, &li, msg.Roleid)
	re.Retcode = ret
	_ = p.SendProto(uproto.TypeAgreeJoinLeagueRe, re)
}

// deleteLeague is LeagueManager::DeleteLeagueToDB, DBDeleteLeague::DoResponse
// and League::ClearMemInfo.
func (s *Server) deleteLeague(li uproto.LeagueInfo, param uint32) uint32 {
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBDeleteLeague, &uproto.DBDeleteLeagueReq{LeagueId: li.LeagueId}, 10*time.Second)
	if err != nil {
		return uint32(uproto.ErrCommunication)
	}
	var dbRes uproto.DBDeleteLeagueRes
	if decodeProto(resBytes, &dbRes) != nil || dbRes.Retcode != uint32(uproto.ErrSuccess) {
		return uint32(uproto.ErrDBUnknown)
	}
	s.leagues.Delete(li.LeagueId)
	if s.tops != nil {
		s.tops.OnDeleteLeague(li.LeagueId)
	}
	for i := range li.Members {
		s.roles.SetLeague(li.Members[i].Roleid, 0, 0)
		s.syncRoleLeagueToGS(li.Members[i].Roleid, 0, 0, 0, param)
	}
	return uint32(uproto.ErrSuccess)
}

// dismissDueLeagues is the part of LeagueManager::Update that deletes the
// guilds whose seven days after DismissLeague are over.
func (s *Server) dismissDueLeagues(now time.Time) {
	if s.leagues == nil || s.db == nil || !s.db.Connected() {
		return
	}
	for _, li := range s.leagues.SnapshotAll() {
		if li.Status&leagueStatusDeleting == 0 || li.DismissTime <= 0 || li.DismissTime > now.Unix() {
			continue
		}
		log.Printf("ctrl[league] league=%d is dismissed, ret=%d", li.LeagueId, s.deleteLeague(li, leagueSyncExpelled))
	}
}

func (s *Server) handleWithdrawLeague(p *PeerConn, body []byte) {
	var msg uproto.LeagueSimpleReq
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueSimpleRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	li, idx, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok {
		_ = p.SendProto(uproto.TypeWithdrawLeagueRe, re)
		return
	}
	oldCaste := li.Members[idx].Caste
	if oldCaste == leagueCasteChairman && len(li.Members) > 1 {
		_ = p.SendProto(uproto.TypeWithdrawLeagueRe, re)
		return
	}
	if len(li.Members) == 1 {
		if ret := s.deleteLeague(li, leagueSyncWithdrew); ret != uint32(uproto.ErrSuccess) {
			re.Retcode = ret
			_ = p.SendProto(uproto.TypeWithdrawLeagueRe, re)
			return
		}
		re.Retcode = uint32(uproto.ErrSuccess)
		_ = p.SendProto(uproto.TypeWithdrawLeagueRe, re)
		return
	}

	li.Members = append(li.Members[:idx], li.Members[idx+1:]...)
	normalizeLeagueInfo(&li)
	changes := []uproto.LeagueCasteChange{{Roleid: msg.Roleid, NewCaste: 0}}
	if ret := s.persistLeagueImmUpdate(msg.Roleid, msg.UclientSid, li, msg.Roleid, changes); ret == uint32(uproto.ErrSuccess) {
		s.leagues.Put(li)
		if s.tops != nil {
			s.tops.UpdateLeagueTop(s, li)
		}
		s.roles.SetLeague(msg.Roleid, 0, 0)
		s.syncRoleLeagueToGS(msg.Roleid, 0, 0, 0, leagueSyncWithdrew)
		re.Retcode = ret
	} else {
		re.Retcode = ret
	}
	_ = p.SendProto(uproto.TypeWithdrawLeagueRe, re)
}

func (s *Server) handleLeagueExpel(p *PeerConn, body []byte) {
	var msg uproto.LeagueTargetReq
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueTargetRe{
		Retcode:        errLeagueImpossible,
		Roleid:         msg.Roleid,
		UclientSid:     msg.UclientSid,
		TargetPlayerId: msg.TargetPlayerId,
	}
	if msg.Roleid == msg.TargetPlayerId {
		_ = p.SendProto(uproto.TypeLeagueExpelRe, re)
		return
	}
	li, idx, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok || li.Members[idx].Caste < leagueCasteVice {
		_ = p.SendProto(uproto.TypeLeagueExpelRe, re)
		return
	}
	tIdx := -1
	for i := range li.Members {
		if li.Members[i].Roleid == msg.TargetPlayerId {
			tIdx = i
			break
		}
	}
	if tIdx < 0 || li.Members[idx].Caste <= li.Members[tIdx].Caste {
		_ = p.SendProto(uproto.TypeLeagueExpelRe, re)
		return
	}
	li.Members = append(li.Members[:tIdx], li.Members[tIdx+1:]...)
	normalizeLeagueInfo(&li)
	changes := []uproto.LeagueCasteChange{{Roleid: msg.TargetPlayerId, NewCaste: 0}}
	if ret := s.persistLeagueImmUpdate(msg.Roleid, msg.UclientSid, li, msg.TargetPlayerId, changes); ret == uint32(uproto.ErrSuccess) {
		s.leagues.Put(li)
		if s.tops != nil {
			s.tops.UpdateLeagueTop(s, li)
		}
		s.roles.SetLeague(msg.TargetPlayerId, 0, 0)
		s.syncRoleLeagueToGS(msg.TargetPlayerId, 0, 0, 0, leagueSyncExpelled)
		if t, okT := s.roles.GetOnline(msg.TargetPlayerId); okT && t.GateSID != 0 {
			_ = s.gates.SendProtoToGate(t.GateSID, uproto.TypeNotifyLeagueKickout, &uproto.LeagueSimpleReq{
				Roleid:     t.RoleID,
				UclientSid: t.UclientSid,
			})
		}
		re.Retcode = ret
	} else {
		re.Retcode = ret
	}
	_ = p.SendProto(uproto.TypeLeagueExpelRe, re)
}

func (s *Server) handleLeagueCommission(p *PeerConn, body []byte) {
	var msg uproto.LeagueCommission
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueCommissionRe{
		Retcode:        errLeagueImpossible,
		Roleid:         msg.Roleid,
		UclientSid:     msg.UclientSid,
		TargetPlayerId: msg.TargetPlayerId,
		Caste:          msg.Caste,
	}
	li, idx, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok {
		_ = p.SendProto(uproto.TypeLeagueCommissionRe, re)
		return
	}
	tIdx := -1
	for i := range li.Members {
		if li.Members[i].Roleid == msg.TargetPlayerId {
			tIdx = i
			break
		}
	}
	if tIdx < 0 || li.Members[idx].Caste <= li.Members[tIdx].Caste || msg.Caste >= li.Members[idx].Caste || msg.Caste > leagueCasteVice {
		_ = p.SendProto(uproto.TypeLeagueCommissionRe, re)
		return
	}
	li.Members[tIdx].Caste = msg.Caste
	normalizeLeagueInfo(&li)
	changes := []uproto.LeagueCasteChange{{Roleid: msg.TargetPlayerId, NewCaste: msg.Caste}}
	if ret := s.persistLeagueImmUpdate(msg.Roleid, msg.UclientSid, li, msg.TargetPlayerId, changes); ret == uint32(uproto.ErrSuccess) {
		s.leagues.Put(li)
		s.roles.SetLeague(msg.TargetPlayerId, li.LeagueId, msg.Caste)
		s.syncRoleLeagueToGS(msg.TargetPlayerId, li.LeagueId, msg.Caste, uint8(li.Level))
		re.Retcode = ret
	} else {
		re.Retcode = ret
	}
	_ = p.SendProto(uproto.TypeLeagueCommissionRe, re)
}

func (s *Server) handleLeagueResign(p *PeerConn, body []byte) {
	var msg uproto.LeagueSimpleReq
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueSimpleRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	li, idx, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok || li.Members[idx].Caste <= leagueCasteMember || li.Members[idx].Caste >= leagueCasteChairman {
		_ = p.SendProto(uproto.TypeLeagueResignRe, re)
		return
	}
	li.Members[idx].Caste = leagueCasteMember
	normalizeLeagueInfo(&li)
	changes := []uproto.LeagueCasteChange{{Roleid: msg.Roleid, NewCaste: leagueCasteMember}}
	if ret := s.persistLeagueImmUpdate(msg.Roleid, msg.UclientSid, li, msg.Roleid, changes); ret == uint32(uproto.ErrSuccess) {
		s.leagues.Put(li)
		s.roles.SetLeague(msg.Roleid, li.LeagueId, leagueCasteMember)
		s.syncRoleLeagueToGS(msg.Roleid, li.LeagueId, leagueCasteMember, uint8(li.Level))
		re.Retcode = ret
	} else {
		re.Retcode = ret
	}
	_ = p.SendProto(uproto.TypeLeagueResignRe, re)
}

func (s *Server) handleLeagueDemise(p *PeerConn, body []byte) {
	var msg uproto.LeagueTargetReq
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueTargetRe{
		Retcode:        errLeagueImpossible,
		Roleid:         msg.Roleid,
		UclientSid:     msg.UclientSid,
		TargetPlayerId: msg.TargetPlayerId,
	}
	if msg.Roleid == msg.TargetPlayerId {
		_ = p.SendProto(uproto.TypeLeagueDemiseRe, re)
		return
	}
	li, idx, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok || li.Members[idx].Caste != leagueCasteChairman {
		_ = p.SendProto(uproto.TypeLeagueDemiseRe, re)
		return
	}
	tIdx := -1
	for i := range li.Members {
		if li.Members[i].Roleid == msg.TargetPlayerId {
			tIdx = i
			break
		}
	}
	if tIdx < 0 {
		_ = p.SendProto(uproto.TypeLeagueDemiseRe, re)
		return
	}
	li.Members[idx].Caste = leagueCasteMember
	li.Members[tIdx].Caste = leagueCasteChairman
	li.ChairmanId = msg.TargetPlayerId
	normalizeLeagueInfo(&li)
	changes := []uproto.LeagueCasteChange{
		{Roleid: msg.Roleid, NewCaste: leagueCasteMember},
		{Roleid: msg.TargetPlayerId, NewCaste: leagueCasteChairman},
	}
	if ret := s.persistLeagueImmUpdate(msg.Roleid, msg.UclientSid, li, msg.TargetPlayerId, changes); ret == uint32(uproto.ErrSuccess) {
		s.leagues.Put(li)
		s.roles.SetLeague(msg.Roleid, li.LeagueId, leagueCasteMember)
		s.roles.SetLeague(msg.TargetPlayerId, li.LeagueId, leagueCasteChairman)
		s.syncRoleLeagueToGS(msg.Roleid, li.LeagueId, leagueCasteMember, uint8(li.Level))
		s.syncRoleLeagueToGS(msg.TargetPlayerId, li.LeagueId, leagueCasteChairman, uint8(li.Level))
		re.Retcode = ret
	} else {
		re.Retcode = ret
	}
	_ = p.SendProto(uproto.TypeLeagueDemiseRe, re)
}

func (s *Server) handleDismissLeague(p *PeerConn, body []byte) {
	var msg uproto.LeagueSimpleReq
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueSimpleRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if li, idx, ok := s.resolveRoleLeague(msg.Roleid); ok && li.Members[idx].Caste == leagueCasteChairman {
		li.DismissTime = time.Now().Unix() + 7*86400
		li.Status |= leagueStatusDeleting
		if ret := s.persistLeagueUpdate(li); ret == uint32(uproto.ErrSuccess) {
			s.leagues.Put(li)
			re.Retcode = ret
		} else {
			re.Retcode = ret
		}
	}
	_ = p.SendProto(uproto.TypeDismissLeagueRe, re)
}

func (s *Server) handleUndoDismissLeague(p *PeerConn, body []byte) {
	var msg uproto.LeagueSimpleReq
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueSimpleRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if li, idx, ok := s.resolveRoleLeague(msg.Roleid); ok && li.Members[idx].Caste == leagueCasteChairman {
		li.DismissTime = 0
		li.Status &^= leagueStatusDeleting
		if ret := s.persistLeagueUpdate(li); ret == uint32(uproto.ErrSuccess) {
			s.leagues.Put(li)
			re.Retcode = ret
		} else {
			re.Retcode = ret
		}
	}
	_ = p.SendProto(uproto.TypeUndoDismissLeagueRe, re)
}

func (s *Server) handleLeagueUpgrade(p *PeerConn, body []byte) {
	var msg uproto.LeagueSimpleReq
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.LeagueSimpleRe{
		Retcode:    errLeagueImpossible,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if li, idx, ok := s.resolveRoleLeague(msg.Roleid); ok && li.Members[idx].Caste >= leagueCasteVice {
		li.Level++
		if ret := s.persistLeagueUpdate(li); ret == uint32(uproto.ErrSuccess) {
			s.leagues.Put(li)
			if s.tops != nil {
				s.tops.UpdateLeagueTop(s, li)
			}
			for i := range li.Members {
				s.syncRoleLeagueToGS(li.Members[i].Roleid, li.LeagueId, li.Members[i].Caste, uint8(li.Level))
			}
			re.Retcode = ret
		} else {
			re.Retcode = ret
		}
	}
	_ = p.SendProto(uproto.TypeLeagueUpgradeRe, re)
}

func (s *Server) handleGLeagueSync(body []byte) {
	var msg uproto.GLeagueSync
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	li, ok := s.leagues.Get(msg.LeagueId)
	if !ok {
		return
	}
	updated := false
	for i := range li.Members {
		if li.Members[i].Roleid == msg.Roleid {
			li.Members[i].Contribution += msg.Contribution
			li.Members[i].ContributionTotal += msg.Contribution
			updated = true
			break
		}
	}
	if updated {
		s.leagues.Put(li)
		_ = s.persistLeagueUpdate(li)
	}
}

func (s *Server) handleGLeagueModifyReputation(body []byte) {
	var msg uproto.GLeagueModifyReputation
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.ReputationId < 0 || msg.ReputationId >= 4 {
		return
	}
	li, ok := s.leagues.Get(msg.LeagueId)
	if !ok {
		return
	}
	normalizeLeagueInfo(&li)
	buf := li.Reputation
	if msg.Category != 0 {
		buf = li.IncReputation
	}
	off := 8 + int(msg.ReputationId)*4
	cur := int32(binary.BigEndian.Uint32(buf[off : off+4]))
	var next int32
	if msg.Setted != 0 {
		next = msg.ReputationValue
	} else {
		next = cur + msg.ReputationValue
	}
	binary.BigEndian.PutUint32(buf[off:off+4], uint32(next))
	if msg.Category != 0 {
		li.IncReputation = buf
	} else {
		li.Reputation = buf
	}
	s.leagues.Put(li)
	if s.tops != nil {
		s.tops.UpdateLeagueTop(s, li)
	}
	s.broadcastLeagueReputation(li, msg.Category, buf)
	_ = s.persistLeagueUpdate(li)
}

func (s *Server) handleGPlayerLeagueRename(p *PeerConn, body []byte) {
	var msg uproto.GPlayerLeagueRename
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	online, hasOnline := s.roles.GetOnline(msg.Roleid)
	uclientSID := msg.UclientSid
	var gateSID uint32
	if hasOnline {
		gateSID = online.GateSID
		if uclientSID == 0 {
			uclientSID = online.UclientSid
		}
	}
	sendEndSync := func(ret int32, vd uproto.VitalRoleData) {
		_ = p.SendProto(uproto.TypeVDataEndSync, &uproto.VDataEndSync{
			TID:     0,
			Retcode: ret,
			Roleid:  msg.Roleid,
			Vdata:   vd,
		})
	}
	sendGateRe := func(ret int32) {
		if gateSID == 0 {
			return
		}
		_ = s.gates.SendProtoToGate(gateSID, uproto.TypeLeagueRenameRe, &uproto.LeagueRenameRe{
			Retcode:    ret,
			Roleid:     msg.Roleid,
			UclientSid: uclientSID,
		})
	}

	li, idx, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok || li.Members[idx].Caste < leagueCasteChairman || len(msg.LeagueName) == 0 || bytes.Equal(li.LeagueName, msg.LeagueName) {
		sendEndSync(uproto.ErrImpossible, msg.Vdata)
		sendGateRe(uproto.ErrImpossible)
		return
	}

	li.LeagueName = bytes.Clone(msg.LeagueName)
	dataW := gnet.NewWriter(len(msg.LeagueName) + 8)
	dataW.I32(int32(time.Now().Unix()))
	dataW.Octets(msg.LeagueName)
	renameMsg := uproto.LeagueMessageInfo{
		Roleid:   msg.Roleid,
		RoleName: bytes.Clone(li.Members[idx].Name),
		Category: 12,
		Forever:  0,
		Data:     dataW.Bytes(),
	}
	li.Messages = append(li.Messages, renameMsg)
	if len(li.Messages) > 50 {
		li.Messages = li.Messages[len(li.Messages)-50:]
	}

	cost := s.leagueCosts()
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBOpLeague, &uproto.DBOpLeagueReq{
		Roleid:     msg.Roleid,
		Leagueid:   li.LeagueId,
		Category:   leagueOpRename,
		Param:      int64(cost.rename),
		LeagueInfo: li,
		Vdata:      msg.Vdata,
	}, 10*time.Second)
	if err != nil {
		sendEndSync(uproto.ErrCommunication, msg.Vdata)
		sendGateRe(uproto.ErrCommunication)
		return
	}
	var dbRes uproto.DBOpLeagueRes
	if decodeProto(resBytes, &dbRes) != nil {
		sendEndSync(uproto.ErrDBDecode, msg.Vdata)
		sendGateRe(uproto.ErrDBDecode)
		return
	}

	log.Printf("ctrl[league] rename role=%d league=%d ret=%d", msg.Roleid, li.LeagueId, dbRes.Retcode)
	if dbRes.Retcode == uproto.ErrSuccess {
		normalizeLeagueInfo(&dbRes.LeagueInfo)
		s.leagues.Put(dbRes.LeagueInfo)
		if s.tops != nil {
			s.tops.UpdateLeagueTop(s, dbRes.LeagueInfo)
		}
		s.gates.BroadcastProto(uproto.TypeSyncLeagueName, &uproto.SyncLeagueName{
			Leagueid:   dbRes.LeagueInfo.LeagueId,
			LeagueName: dbRes.LeagueInfo.LeagueName,
		})
		sendEndSync(0, dbRes.Vdata)
		_ = p.SendProto(uproto.TypeSyncRenameLeagueInfo, &uproto.SyncRenameLeagueInfo{
			Roleid:   msg.Roleid,
			NewName:  dbRes.LeagueInfo.LeagueName,
			CostCash: cost.rename,
		})
		sendGateRe(0)
		s.multicastLeagueProto(dbRes.LeagueInfo, 0, 5, uproto.TypeLeagueBroadcast, &uproto.LeagueBroadcast{MsgInfo: renameMsg})
		return
	}

	sendEndSync(dbRes.Retcode, dbRes.Vdata)
	sendGateRe(dbRes.Retcode)
}

func (s *Server) handleGainLeagueSkillItem(msg *uproto.CommonCommand) {
	roleID := msg.P1_64
	leagueID := msg.P2_64
	caste := uint8(msg.P1)
	rollback := msg.P2 > 0

	li, ok := s.leagues.Get(leagueID)
	if !ok {
		if online, okO := s.roles.GetOnline(roleID); okO && online.LineID > 0 && !rollback {
			_ = s.lines.SendProtoToLine(online.LineID, uproto.TypeCommonCommand, &uproto.CommonCommand{
				Cmd:   5,
				P1_64: roleID,
				P2_64: leagueID,
				P1:    msg.P1,
				P2:    -1,
			})
		}
		return
	}
	normalizeLeagueInfo(&li)

	idx := -1
	for i := range li.SkillInfo {
		if li.SkillInfo[i].Caste == caste {
			idx = i
			break
		}
	}
	if idx < 0 {
		li.SkillInfo = append(li.SkillInfo, uproto.LeagueCasteSkillItemInfo{Caste: caste, ItemCount: 1})
		idx = len(li.SkillInfo) - 1
	}

	if rollback {
		if li.SkillInfo[idx].ItemCount < 255 {
			li.SkillInfo[idx].ItemCount++
		}
		s.leagues.Put(li)
		_ = s.persistLeagueUpdate(li)
		return
	}

	var ret int32 = -1
	if li.SkillInfo[idx].ItemCount > 0 {
		li.SkillInfo[idx].ItemCount--
		s.leagues.Put(li)
		_ = s.persistLeagueUpdate(li)
		ret = 0
	}
	if online, okO := s.roles.GetOnline(roleID); okO && online.LineID > 0 {
		_ = s.lines.SendProtoToLine(online.LineID, uproto.TypeCommonCommand, &uproto.CommonCommand{
			Cmd:   5,
			P1_64: roleID,
			P2_64: leagueID,
			P1:    msg.P1,
			P2:    ret,
		})
	}
}

func (s *Server) handleLeagueChat(body []byte) {
	var msg uproto.LeagueChat
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var li uproto.LeagueInfo
	var ok bool
	if msg.LeagueId > 0 {
		li, ok = s.leagues.Get(msg.LeagueId)
	}
	if !ok {
		li, _, ok = s.resolveRoleLeague(msg.Roleid)
	}
	if !ok {
		return
	}
	// Caste emotion + sacrifice-help system messages (social_ext.go).
	emotion, text := msg.Emotion, msg.Msg
	if !s.leagueChatRewrite(&li, msg.Roleid, &emotion, &text) {
		return
	}
	s.multicastLeagueChat(&li, msg.Channel, emotion, msg.SrcVip, msg.Roleid, text, msg.Data)
}

func (s *Server) handleLeagueImpeachApply(p *PeerConn, body []byte) {
	var msg uproto.LeagueImpeachApply
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var uclientSID uint32
	if online, ok := s.roles.GetOnline(msg.Roleid); ok {
		uclientSID = online.UclientSid
	}
	var startTime int32
	if li, _, ok := s.resolveRoleLeague(msg.Roleid); ok {
		startTime = li.ImpeachStartTime
	}
	_ = p.SendProto(uproto.TypeLeagueImpeachApplyRe, &uproto.LeagueImpeachApplyRe{
		Roleid:     msg.Roleid,
		CanImpeach: 0,
		Impeached:  0,
		StartTime:  startTime,
		Retcode:    uint32(uproto.ErrSuccess),
		UclientSid: uclientSID,
	})
}

func (s *Server) handleGetSpreadInfo(p *PeerConn, body []byte) {
	s.ext.spread.HandleGetSpreadInfo(p, body) // spread_manager.go
}
