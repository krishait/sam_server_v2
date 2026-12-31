package ctrl

import (
	"encoding/binary"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// central_instances.go implements centralcs=1 (`cross`) server-side instance
// management for Arena 3v3 (platform 1, world type 4), Battlefield (platform 2,
// world type 5), Chaos War (platform 3, world type 6) and the transformation
// battle (platform 5, world type 10), matching the original C++ ctrl
// (`ArenaInstance`/`BattleInstance`/`ChaosWarInstance`/`EachBirthInstance` +
// `InstanceManager::OnBattle/ChaosWar/EachBirthInstanceCreate` + `PlayerLogin::DoLogin`).

const (
	errPlatformQueueFull int32 = 0x77 // 119
	defaultCentralMaxQ         = 131072

	instWorldTypeTeam      int32 = 2
	instWorldTypeArena     int32 = 4
	instWorldTypeBattle    int32 = 5
	instWorldTypeChaosWar  int32 = 6
	instWorldTypeEachBirth int32 = 10

	loginTypeTeam      uint8 = 6
	loginTypeArena     uint8 = 6
	loginTypeBattle    uint8 = 12
	loginTypeChaosWar  uint8 = 23
	loginTypeCamp      uint8 = 28
	loginTypeEachBirth uint8 = 29

	defaultTeamWaitMinMember = 1
	defaultTeamWaitMaxMember = 4
	defaultTeamWaitMaxWait   = 5 * time.Second

	centralClosedRoleTTL = 5 * time.Minute
)

type baseDataTm struct {
	Year  int32
	Month int32
	Day   int32
	Hour  int32
	Min   int32
	Wday  int32
}

type dynamicOpenSlot struct {
	OpenTimeType int32
	Start        baseDataTm
	End          baseDataTm
}

type centralInstTemplate struct {
	TID       int32
	InstType  int32 // DYNAMIC_INSTANCE_CONFIG type (7=battle, 8=chaos war, 13=transformation battle)
	OpenSlots []dynamicOpenSlot
	Max       int // max_team_members, type 13 only
}

type teamInstTemplate struct {
	TID          int32
	MaxMembers   int
	NotFullEnter bool
	Difficulty   int32
	MinLevel     int32
}

type teamWaitConfig struct {
	MinMember int
	MaxMember int
	MaxWait   time.Duration

	CrossDelay time.Duration // platform_home.go
}

type centralPlatformTemplates struct {
	mu       sync.RWMutex
	loaded   bool
	battle   map[int32]centralInstTemplate
	chaos    map[int32]centralInstTemplate
	birth    map[int32]centralInstTemplate // type 13
	team     map[int32]teamInstTemplate
	teamWait teamWaitConfig
}

type centralRoleRoute struct {
	PlatformType int32
	TID          int32
	LineID       int32
	InstID       uint32
	TeamID       int64
	SrcClusterID int32
	LoginType    uint8
}

type centralActiveMatch struct {
	PlatformType int32
	TID          int32
	LineID       int32
	InstID       uint32
	TeamID1      int64
	TeamID2      int64
	Roles        map[int64]centralRoleRoute
}

type centralInstManager struct {
	srv *Server

	nextBattleID atomic.Int64
	nextChaosID  atomic.Int64
	nextBirthID  atomic.Int64
	nowFn        func() time.Time
	maxQueue     atomic.Int32

	templOnce sync.Once
	templs    centralPlatformTemplates

	mu          sync.RWMutex
	byInst      map[uint32]*centralActiveMatch
	byRole      map[int64]centralRoleRoute
	closedRoles map[int64]time.Time
}

func newCentralInstManager(srv *Server) *centralInstManager {
	return &centralInstManager{
		srv:         srv,
		nowFn:       time.Now,
		byInst:      make(map[uint32]*centralActiveMatch),
		byRole:      make(map[int64]centralRoleRoute),
		closedRoles: make(map[int64]time.Time),
	}
}

func (s *Server) centralInstMgr() *centralInstManager {
	s.centralInstOnce.Do(func() {
		s.centralInst = newCentralInstManager(s)
	})
	return s.centralInst
}

func (cm *centralInstManager) now() time.Time {
	if cm.nowFn != nil {
		return cm.nowFn()
	}
	return time.Now()
}

func (cm *centralInstManager) maxQueueSize() int {
	if v := cm.maxQueue.Load(); v > 0 {
		return int(v)
	}
	return defaultCentralMaxQ
}

func (cm *centralInstManager) templates() (loaded bool, battle, chaos map[int32]centralInstTemplate) {
	cm.templOnce.Do(func() {
		if cm.srv == nil || cm.srv.cfg.BaseDataPath == "" {
			return
		}
		el, err := cm.srv.elements()
		if err != nil {
			return
		}
		bMap, cMap, eMap, tMap, wCfg := loadCentralPlatformTemplates(el)
		cm.templs.mu.Lock()
		cm.templs.loaded = true
		cm.templs.battle = bMap
		cm.templs.chaos = cMap
		cm.templs.birth = eMap
		cm.templs.team = tMap
		cm.templs.teamWait = wCfg
		cm.templs.mu.Unlock()
		log.Printf("ctrl[central-platform] loaded templates battle=%d chaos=%d transformation=%d team=%d wait=%ds",
			len(bMap), len(cMap), len(eMap), len(tMap), int(wCfg.MaxWait/time.Second))
	})
	cm.templs.mu.RLock()
	defer cm.templs.mu.RUnlock()
	return cm.templs.loaded, cm.templs.battle, cm.templs.chaos
}

// eachBirthTemplates are the transformation battles.
func (cm *centralInstManager) eachBirthTemplates() (loaded bool, birth map[int32]centralInstTemplate) {
	cm.templates()
	cm.templs.mu.RLock()
	defer cm.templs.mu.RUnlock()
	return cm.templs.loaded, cm.templs.birth
}

// eachBirthMax is max_team_members of the transformation battle.
func (cm *centralInstManager) eachBirthMax() int {
	most := 0
	if _, birth := cm.eachBirthTemplates(); birth != nil {
		for _, t := range birth {
			most = max(most, t.Max)
		}
	}
	if most <= 0 {
		return crossRegDefaultBirthSize
	}
	return most
}

func (cm *centralInstManager) battleSideMax(tid int32) int {
	if loaded, battle, _ := cm.templates(); loaded && battle != nil {
		if t, ok := battle[tid]; ok && t.Max > 0 {
			return t.Max
		}
	}
	return 0
}

func (cm *centralInstManager) chaosMax(tid int32) int {
	if loaded, _, chaos := cm.templates(); loaded && chaos != nil {
		if t, ok := chaos[tid]; ok && t.Max > 0 {
			return t.Max
		}
	}
	return 0
}

func (cm *centralInstManager) teamTemplates() (loaded bool, team map[int32]teamInstTemplate, wcfg teamWaitConfig) {
	cm.templates()
	cm.templs.mu.RLock()
	defer cm.templs.mu.RUnlock()
	return cm.templs.loaded, cm.templs.team, cm.templs.teamWait
}

// setTestTemplates injects synthetic central templates for unit tests.
func (cm *centralInstManager) setTestTemplates(battle, chaos map[int32]centralInstTemplate) {
	cm.templOnce.Do(func() {})
	cm.templs.mu.Lock()
	cm.templs.loaded = true
	cm.templs.battle = battle
	cm.templs.chaos = chaos
	cm.templs.mu.Unlock()
}

// setTestTeamTemplates injects synthetic team dungeon templates for unit tests.
func (cm *centralInstManager) setTestTeamTemplates(team map[int32]teamInstTemplate, wcfg teamWaitConfig) {
	cm.templOnce.Do(func() {})
	cm.templs.mu.Lock()
	cm.templs.loaded = true
	cm.templs.team = team
	cm.templs.teamWait = wcfg
	cm.templs.mu.Unlock()
}

func readBaseDataTm(raw []byte) baseDataTm {
	if len(raw) < 24 {
		return baseDataTm{}
	}
	return baseDataTm{
		Year:  int32(binary.LittleEndian.Uint32(raw[0:])),
		Month: int32(binary.LittleEndian.Uint32(raw[4:])),
		Day:   int32(binary.LittleEndian.Uint32(raw[8:])),
		Hour:  int32(binary.LittleEndian.Uint32(raw[12:])),
		Min:   int32(binary.LittleEndian.Uint32(raw[16:])),
		Wday:  int32(binary.LittleEndian.Uint32(raw[20:])),
	}
}

// loadCentralPlatformTemplates parses DYNAMIC_INSTANCE_CONFIG open_time slots
// (4 slots at raw offset 444, stride 52 bytes: +0 open_time_type, +4 start
// BaseDataTm, +28 end BaseDataTm) for Battlefield (type 7), Chaos War (type 8)
// and the transformation battle (type 13), plus Team Dungeon templates (type 1) and SPECIAL_ID_CONFIG
// partial-team wait settings.
func loadCentralPlatformTemplates(el *gamedata.Elements) (battle, chaos, birth map[int32]centralInstTemplate, team map[int32]teamInstTemplate, wcfg teamWaitConfig) {
	battle = make(map[int32]centralInstTemplate)
	chaos = make(map[int32]centralInstTemplate)
	birth = make(map[int32]centralInstTemplate)
	team = make(map[int32]teamInstTemplate)
	wcfg = teamWaitConfig{
		MinMember: defaultTeamWaitMinMember,
		MaxMember: defaultTeamWaitMaxMember,
		MaxWait:   defaultTeamWaitMaxWait,
	}
	eachRecord(el, "DYNAMIC_INSTANCE_CONFIG", func(r *gamedata.Record) {
		if len(r.Raw) < 12 {
			return
		}
		typ := int32(binary.LittleEndian.Uint32(r.Raw[8:]))
		tid := int32(r.ID)
		if typ == 1 {
			maxMem := int(recInt(r, "max_team_members"))
			if maxMem < 1 {
				maxMem = 1
			}
			team[tid] = teamInstTemplate{
				TID:          tid,
				MaxMembers:   maxMem,
				NotFullEnter: recInt(r, "not_full_enter") != 0,
				Difficulty:   int32(recInt(r, "difficulty")),
				MinLevel:     int32(recInt(r, "min_player_level")),
			}
			return
		}
		if typ != 7 && typ != 8 && typ != 13 {
			return
		}
		t := centralInstTemplate{TID: tid, InstType: typ}
		const openTimeBase = 444
		const openSlotStride = 52
		for slot := 0; slot < 4; slot++ {
			off := openTimeBase + slot*openSlotStride
			if off+openSlotStride > len(r.Raw) {
				break
			}
			ott := int32(binary.LittleEndian.Uint32(r.Raw[off:]))
			if ott <= 0 {
				continue
			}
			t.OpenSlots = append(t.OpenSlots, dynamicOpenSlot{
				OpenTimeType: ott,
				Start:        readBaseDataTm(r.Raw[off+4:]),
				End:          readBaseDataTm(r.Raw[off+28:]),
			})
		}
		t.Max = int(recInt(r, "max_team_members"))
		switch typ {
		case 8:
			chaos[tid] = t
		case 13:
			birth[tid] = t
		default:
			battle[tid] = t
		}
	})
	eachRecord(el, "SPECIAL_ID_CONFIG", func(r *gamedata.Record) {
		if v := int(recInt(r, "instance_open_wait_min_member")); v > 0 {
			wcfg.MinMember = v
		}
		if v := int(recInt(r, "instance_open_wait_max_member")); v > 0 {
			wcfg.MaxMember = v
		}
		if v := int(recInt(r, "instance_open_wait_max_time")); v > 0 {
			wcfg.MaxWait = time.Duration(v) * time.Second
		}
		if v := int(recInt(r, "cross_base_time")); v > 0 {
			wcfg.CrossDelay = time.Duration(v) * time.Second
		}
	})
	return battle, chaos, birth, team, wcfg
}

func (t centralInstTemplate) isOpen(now time.Time) bool {
	if len(t.OpenSlots) == 0 {
		return true
	}
	for _, slot := range t.OpenSlots {
		if judgeTimeDate(slot.Start, slot.End, now, slot.OpenTimeType) {
			return true
		}
	}
	return false
}

// judgeTimeDate mirrors BaseDataTm::JudgeTimeDate for open_time_type 0..4:
//   - <= 0: always open
//   - 1: absolute date/time range [start, end]
//   - 2: monthly (day, hour, min)
//   - 3: weekly (wday 0..6, hour, min)
//   - 4: daily (hour, min)
func judgeTimeDate(start, end baseDataTm, now time.Time, openType int32) bool {
	if openType <= 0 {
		return true
	}
	switch openType {
	case 1:
		s := time.Date(int(start.Year), time.Month(start.Month), int(start.Day), int(start.Hour), int(start.Min), 0, 0, now.Location())
		e := time.Date(int(end.Year), time.Month(end.Month), int(end.Day), int(end.Hour), int(end.Min), 59, 0, now.Location())
		return !now.Before(s) && !now.After(e)
	case 2:
		cur := now.Day()*1440 + now.Hour()*60 + now.Minute()
		s := int(start.Day)*1440 + int(start.Hour)*60 + int(start.Min)
		e := int(end.Day)*1440 + int(end.Hour)*60 + int(end.Min)
		if s <= e {
			return cur >= s && cur <= e
		}
		return cur >= s || cur <= e
	case 3:
		cur := int(now.Weekday())*1440 + now.Hour()*60 + now.Minute()
		s := int(start.Wday)*1440 + int(start.Hour)*60 + int(start.Min)
		e := int(end.Wday)*1440 + int(end.Hour)*60 + int(end.Min)
		if s <= e {
			return cur >= s && cur <= e
		}
		return cur >= s || cur <= e
	case 4:
		cur := now.Hour()*60 + now.Minute()
		s := int(start.Hour)*60 + int(start.Min)
		e := int(end.Hour)*60 + int(end.Min)
		if s <= e {
			return cur >= s && cur <= e
		}
		return cur >= s || cur <= e
	default:
		return true
	}
}

func (m *PlatformManager) checkCentralRegisterTemplate(platformType, tid int32) int32 {
	if platformType == PlatformTypeArena {
		if templ, err := m.arenaTemplate(); err == nil && !m.srv.cfg.ArenaAlwaysOpen && !templ.arenaOpen(m.srv.centralInstMgr().now()) {
			return errArenaNotOpen
		}
		return 0
	}
	cm := m.srv.centralInstMgr()
	loaded, bMap, cMap := cm.templates()
	if !loaded {
		return 0
	}
	var tmpl centralInstTemplate
	var ok bool
	switch platformType {
	case PlatformTypeChaosWar:
		tmpl, ok = cMap[tid]
	case PlatformTypeEachBirth:
		_, eMap := cm.eachBirthTemplates()
		tmpl, ok = eMap[tid]
	default:
		tmpl, ok = bMap[tid]
	}
	if !ok {
		return errPlatformNoInstance
	}
	if !m.srv.cfg.ArenaAlwaysOpen && !tmpl.isOpen(cm.now()) {
		return errArenaNotOpen
	}
	return 0
}

func toInstanceRoles(members []uproto.PlatformMemberInfo) []uproto.InstanceRoleInfo {
	out := make([]uproto.InstanceRoleInfo, 0, len(members))
	for _, m := range members {
		out = append(out, uproto.InstanceRoleInfo{
			Accountid:      append([]byte(nil), m.Accountid...),
			Roleid:         m.Roleid,
			Name:           append([]byte(nil), m.Name...),
			Level:          m.Level,
			Prof:           m.Prof,
			Gender:         m.Gender,
			SrcClusterID:   m.ClusterID,
			RandomRegister: m.RandomRegister,
		})
	}
	return out
}

func splitCentralTeams(platformType int32, teams []*crossRegTeam, members []uproto.PlatformMemberInfo) (side1, side2 []uproto.PlatformMemberInfo) {
	if platformType == PlatformTypeChaosWar || platformType == PlatformTypeEachBirth || len(members) <= 1 {
		return members, nil
	}
	if platformType == PlatformTypeArena {
		s := arenaSides(teams) // central_arena_match.go
		return s[0], s[1]
	}
	half := len(members) / 2
	for i, t := range teams {
		if len(side1)+len(t.members) <= half && i < len(teams)-1 {
			side1 = append(side1, t.members...)
		} else {
			side2 = append(side2, t.members...)
		}
	}
	if len(side1) != half || len(side2) != len(members)-half {
		return members[:half], members[half:]
	}
	return side1, side2
}

func (s *Server) centralCreateMatchInstance(key crossRegKey, teams []*crossRegTeam, members []uproto.PlatformMemberInfo) {
	if len(members) == 0 {
		return
	}
	lineID, worldTid := s.insts.PickHostLine(key.TID, s.lines)
	peer := s.lines.PeerForLine(lineID)
	if lineID <= 0 || peer == nil {
		log.Printf("ctrl[central-inst] create skipped: no host line for type=%d tid=%d", key.PlatformType, key.TID)
		return
	}

	cm := s.centralInstMgr()
	side1, side2 := splitCentralTeams(key.PlatformType, teams, members)

	var req uproto.InstanceCreateReq
	var teamID1, teamID2 int64
	var loginType uint8
	switch key.PlatformType {
	case PlatformTypeArena:
		loginType = loginTypeArena
		if s.teams != nil {
			teamID1 = s.teams.CreatePlatformTeam(side1)
			teamID2 = s.teams.CreatePlatformTeam(side2)
		}
		req = uproto.InstanceCreateReq{
			From:         1,
			PlatformType: PlatformTypeArena,
			WorldType:    instWorldTypeArena,
			TID:          key.TID,
			CreatorID:    0,
			TeamID:       teamID1,
			RoleList:     toInstanceRoles(side1),
			TeamID2:      teamID2,
			RoleList2:    toInstanceRoles(side2),
		}
	case PlatformTypeBattle:
		loginType = loginTypeBattle
		bid := cm.nextBattleID.Add(1)
		req = uproto.InstanceCreateReq{
			From:         1,
			PlatformType: PlatformTypeBattle,
			WorldType:    instWorldTypeBattle,
			TID:          key.TID,
			CreatorID:    bid,
			RoleList:     toInstanceRoles(side1),
			RoleList2:    toInstanceRoles(side2),
		}
	case PlatformTypeChaosWar:
		loginType = loginTypeChaosWar
		cid := cm.nextChaosID.Add(1)
		req = uproto.InstanceCreateReq{
			From:         1,
			PlatformType: PlatformTypeChaosWar,
			WorldType:    instWorldTypeChaosWar,
			TID:          key.TID,
			CreatorID:    cid,
			RoleList:     toInstanceRoles(side1),
		}
	case PlatformTypeEachBirth:
		loginType = loginTypeEachBirth
		req = uproto.InstanceCreateReq{
			From:         1,
			PlatformType: PlatformTypeEachBirth,
			WorldType:    instWorldTypeEachBirth,
			TID:          key.TID,
			CreatorID:    cm.nextBirthID.Add(1),
			RoleList:     toInstanceRoles(side1),
		}
	default:
		return
	}

	resBytes, err := peer.CallRPCSync(uproto.TypeInstanceCreate, &req, 10*time.Second)
	var res uproto.InstanceCreateRes
	if err != nil || decodeProto(resBytes, &res) != nil || res.Retcode != 0 || res.InstanceID == 0 {
		if key.PlatformType == PlatformTypeArena && s.teams != nil {
			s.teams.DropPlatformTeam(teamID1)
			s.teams.DropPlatformTeam(teamID2)
		}
		log.Printf("ctrl[central-inst] InstanceCreate failed type=%d tid=%d line=%d ret=%d err=%v",
			key.PlatformType, key.TID, lineID, res.Retcode, err)
		return
	}

	if worldTid <= 0 {
		worldTid = key.TID
	}
	s.insts.PutActive(&activeInstance{
		instanceID: res.InstanceID,
		tid:        key.TID,
		worldTid:   worldTid,
		worldType:  req.WorldType,
		lineID:     lineID,
		creatorID:  req.CreatorID,
		teamID:     teamID1,
	})
	if key.PlatformType == PlatformTypeArena && s.teams != nil {
		s.teams.SetPlatformInstance(teamID1, lineID, res.InstanceID, key.TID)
		s.teams.SetPlatformInstance(teamID2, lineID, res.InstanceID, key.TID)
	}

	side1Set := make(map[int64]bool, len(side1))
	for _, m := range side1 {
		side1Set[m.Roleid] = true
	}
	match := &centralActiveMatch{
		PlatformType: key.PlatformType,
		TID:          key.TID,
		LineID:       lineID,
		InstID:       res.InstanceID,
		TeamID1:      teamID1,
		TeamID2:      teamID2,
		Roles:        make(map[int64]centralRoleRoute, len(members)),
	}
	cm.mu.Lock()
	for _, mem := range members {
		var tidForRole int64
		if key.PlatformType == PlatformTypeArena {
			if side1Set[mem.Roleid] {
				tidForRole = teamID1
			} else {
				tidForRole = teamID2
			}
		}
		rt := centralRoleRoute{
			PlatformType: key.PlatformType,
			TID:          key.TID,
			LineID:       lineID,
			InstID:       res.InstanceID,
			TeamID:       tidForRole,
			SrcClusterID: mem.ClusterID,
			LoginType:    loginType,
		}
		match.Roles[mem.Roleid] = rt
		cm.byRole[mem.Roleid] = rt
		delete(cm.closedRoles, mem.Roleid)
	}
	cm.byInst[res.InstanceID] = match
	cm.mu.Unlock()

	log.Printf("ctrl[central-inst] created type=%d tid=%d inst=%d line=%d roles=%d",
		key.PlatformType, key.TID, res.InstanceID, lineID, len(members))

	for _, mem := range members {
		if mem.ClusterID != 0 && mem.ClusterID != s.cfg.ClusterID && s.cross != nil {
			s.cross.InitiateChangeCS(mem.Roleid, 1, key.PlatformType, mem.ClusterID)
		}
	}
}

func (s *Server) centralCreateTeamDungeonInstance(tid int32, members []uproto.PlatformMemberInfo) {
	if len(members) == 0 {
		return
	}
	lineID, worldTid := s.insts.PickHostLine(tid, s.lines)
	peer := s.lines.PeerForLine(lineID)
	if lineID <= 0 || peer == nil {
		log.Printf("ctrl[central-inst] team dungeon create skipped: no host line for tid=%d", tid)
		return
	}

	var teamID int64
	if s.teams != nil {
		teamID = s.teams.CreatePlatformTeam(members)
	}
	req := uproto.InstanceCreateReq{
		From:         1,
		PlatformType: PlatformTypeTeam,
		WorldType:    instWorldTypeTeam,
		TID:          tid,
		CreatorID:    0,
		TeamID:       teamID,
		RoleList:     toInstanceRoles(members),
	}

	resBytes, err := peer.CallRPCSync(uproto.TypeInstanceCreate, &req, 10*time.Second)
	var res uproto.InstanceCreateRes
	if err != nil || decodeProto(resBytes, &res) != nil || res.Retcode != 0 || res.InstanceID == 0 {
		if s.teams != nil && teamID > 0 {
			s.teams.DropPlatformTeam(teamID)
		}
		log.Printf("ctrl[central-inst] team dungeon InstanceCreate failed tid=%d line=%d ret=%d err=%v",
			tid, lineID, res.Retcode, err)
		return
	}

	if worldTid <= 0 {
		worldTid = tid
	}
	s.insts.PutActive(&activeInstance{
		instanceID: res.InstanceID,
		tid:        tid,
		worldTid:   worldTid,
		worldType:  instWorldTypeTeam,
		lineID:     lineID,
		teamID:     teamID,
	})
	if s.teams != nil && teamID > 0 {
		s.teams.SetPlatformInstance(teamID, lineID, res.InstanceID, tid)
	}

	cm := s.centralInstMgr()
	match := &centralActiveMatch{
		PlatformType: PlatformTypeTeam,
		TID:          tid,
		LineID:       lineID,
		InstID:       res.InstanceID,
		TeamID1:      teamID,
		Roles:        make(map[int64]centralRoleRoute, len(members)),
	}
	cm.mu.Lock()
	for _, mem := range members {
		rt := centralRoleRoute{
			PlatformType: PlatformTypeTeam,
			TID:          tid,
			LineID:       lineID,
			InstID:       res.InstanceID,
			TeamID:       teamID,
			SrcClusterID: mem.ClusterID,
			LoginType:    loginTypeTeam,
		}
		match.Roles[mem.Roleid] = rt
		cm.byRole[mem.Roleid] = rt
		delete(cm.closedRoles, mem.Roleid)
	}
	cm.byInst[res.InstanceID] = match
	cm.mu.Unlock()

	log.Printf("ctrl[central-inst] created type=0 tid=%d inst=%d team=%d line=%d roles=%d",
		tid, res.InstanceID, teamID, lineID, len(members))

	for _, mem := range members {
		if mem.ClusterID != 0 && mem.ClusterID != s.cfg.ClusterID && s.cross != nil {
			s.cross.InitiateChangeCS(mem.Roleid, 1, PlatformTypeTeam, mem.ClusterID)
		}
	}
}

func (s *Server) centralHandleInstanceLeave(roleID int64, instID uint32) bool {
	if !s.cfg.CentralCS {
		return false
	}
	cm := s.centralInstMgr()
	cm.mu.Lock()
	rt, ok := cm.byRole[roleID]
	if ok {
		delete(cm.byRole, roleID)
	}
	matchID := instID
	if ok && rt.InstID != 0 {
		matchID = rt.InstID
	}
	if match := cm.byInst[matchID]; match != nil {
		delete(match.Roles, roleID)
	}
	cm.mu.Unlock()

	var srcClusterID, platformType int32
	var teamID int64
	if ok {
		srcClusterID = rt.SrcClusterID
		platformType = rt.PlatformType
		teamID = rt.TeamID
	} else if s.cross != nil {
		srcClusterID = s.cross.ActiveRemoteCluster(roleID)
	}
	if srcClusterID <= 0 || s.cross == nil {
		return false
	}
	log.Printf("ctrl[central-inst] InstanceLeave role=%d inst=%d type=%d -> ChangeCS flag=2 dst=%d",
		roleID, instID, platformType, srcClusterID)
	s.cross.InitiateChangeCS(roleID, 2, platformType, srcClusterID)
	if teamID > 0 && s.teams != nil {
		s.teams.leaveForPlatform(roleID, 0)
	}
	return true
}

// centralPlatformOf is the platform type of the match the role is in, 0: none.
func (s *Server) centralPlatformOf(roleID int64) int32 {
	if s.centralInst == nil {
		return 0
	}
	s.centralInst.mu.RLock()
	defer s.centralInst.mu.RUnlock()
	return s.centralInst.byRole[roleID].PlatformType
}

func (s *Server) centralOnInstanceClosed(instID uint32) {
	if !s.cfg.CentralCS || instID == 0 || s.centralInst == nil {
		return
	}
	cm := s.centralInst
	cm.mu.Lock()
	match := cm.byInst[instID]
	if match != nil {
		delete(cm.byInst, instID)
		for rid := range match.Roles {
			stillRouted := false
			if cur, ok := cm.byRole[rid]; ok && cur.InstID == instID {
				delete(cm.byRole, rid)
				stillRouted = true
			}
			if stillRouted {
				if _, on := s.roles.GetOnline(rid); !on {
					cm.closedRoles[rid] = cm.now()
				}
			}
		}
	}
	cm.mu.Unlock()

	if match == nil {
		return
	}
	if (match.PlatformType == PlatformTypeArena || match.PlatformType == PlatformTypeTeam) && s.teams != nil {
		if match.TeamID1 > 0 {
			s.teams.SetTeamType(match.TeamID1, 0)
		}
		if match.TeamID2 > 0 {
			s.teams.SetTeamType(match.TeamID2, 0)
		}
	}
	if match.PlatformType != PlatformTypeArena && s.cross != nil {
		for rid, rt := range match.Roles {
			if _, ok := s.roles.GetOnline(rid); ok {
				s.cross.InitiateChangeCS(rid, 2, match.PlatformType, rt.SrcClusterID)
			}
		}
	}
}

func (s *Server) centralOnLineDisconnect(lineID int32) {
	if !s.cfg.CentralCS || lineID <= 0 || s.centralInst == nil {
		return
	}
	cm := s.centralInst
	cm.mu.RLock()
	var instIDs []uint32
	for id, m := range cm.byInst {
		if m.LineID == lineID {
			instIDs = append(instIDs, id)
		}
	}
	cm.mu.RUnlock()
	for _, id := range instIDs {
		s.centralOnInstanceClosed(id)
	}
}

type centralLoginLookupState uint8

const (
	routeNone centralLoginLookupState = iota
	routeFound
	routeClosed
)

func (s *Server) lookupCentralLoginRoute(roleID int64) (centralRoleRoute, centralLoginLookupState) {
	if !s.cfg.CentralCS {
		return centralRoleRoute{}, routeNone
	}
	centralClosed := false
	if s.centralInst != nil {
		cm := s.centralInst
		now := cm.now()
		cm.mu.Lock()
		for k, ts := range cm.closedRoles {
			if now.Sub(ts) > centralClosedRoleTTL {
				delete(cm.closedRoles, k)
			}
		}
		rt, ok := cm.byRole[roleID]
		_, hasClosed := cm.closedRoles[roleID]
		cm.mu.Unlock()
		if ok && s.lines.HasLine(rt.LineID) {
			if s.campInst != nil {
				s.campInst.mu.Lock()
				delete(s.campInst.closedRoles, roleID)
				s.campInst.mu.Unlock()
			}
			return rt, routeFound
		}
		if ok || hasClosed {
			centralClosed = true
		}
	}
	campClosed := false
	if s.campInst != nil {
		rt, state := s.campInst.lookupLoginRoute(roleID)
		if state == routeFound && s.lines.HasLine(rt.LineID) {
			if s.centralInst != nil {
				s.centralInst.mu.Lock()
				delete(s.centralInst.closedRoles, roleID)
				s.centralInst.mu.Unlock()
			}
			return rt, routeFound
		}
		if state != routeNone {
			campClosed = true
		}
	}
	if centralClosed || campClosed {
		if s.centralInst != nil {
			s.centralInst.mu.Lock()
			delete(s.centralInst.closedRoles, roleID)
			s.centralInst.mu.Unlock()
		}
		return centralRoleRoute{}, routeClosed
	}
	return centralRoleRoute{}, routeNone
}
