package ctrl

// Guild activities: free war target, banquet, league boss, mining, map owners
// and the league war map list. Port of the original ctrl LeagueManager /
// League activity code (2026-12-08):
//
//   - SetLeagueActivity 978 (client): role online, league of the role,
//     no league 233, league deleting 236, not a member 233. Type 0 (free war)
//     needs caste right 0x8000000, else 226; League::SetFreeWarInfo keeps
//     {line, map, open} and adds a league message (category 23). Type 1
//     (banquet) needs right 0x20000000, else 226; an opened league banquet,
//     else the banquet already given to the role, else a random banquet
//     (GetRandBanquetInfo) is answered with GetLeagueActivity_Re (open 1 only
//     for the opened league banquet). No SetLeagueActivity_Re on success.
//   - GetLeagueActivity 980: 233/236/233 as above, otherwise the league's
//     activity info of the type (free war 0, banquet 1, boss 2).
//   - GetLeagueActivityCfg 984: only act_type 1. Week begin of the server open
//     time (common data 0 key 300000) and of now; the event is on Sunday
//     (week begin + 6 days) of every second week; window = freewar start/end
//     time of LEAGUE_ACTIVITY_CONFIG; remain_time = seconds to the start,
//     0 while it runs.
//   - GetAllMapOwnerLeague 982 / map owners: owners are common data 0 keys
//     (tier map tid + 10000), hex league id strings; MapRelation (9 maps x
//     {base, low, high}) and the high tier owner wins. UpdateMapOwnerLeague
//     sends LeagueSync param 3 to the online members of leagues whose owned
//     set changed.
//   - GetLeagueWarMapList 986 / GActiveLeagueWarMap 988 (GS): active war maps.
//   - CommonCommand 4 from GS (g2c_league_activity): p1 0 = mining/boss check
//     (answered with CommonCommand 3 to the role's line, p2 = result),
//     p1 1 = banquet/boss spot notify (p2 0 disable, 1 enable, 2 activate).
//   - GLeagueBossStatus 2014 (GS): boss alive/dead, members get
//     GetLeagueActivity_Re, alive is announced in world chat (channel 7,
//     roleid 9).
//   - GLeagueFreeWarScore 2015 (GS): sorted scores, KP award per rank
//     (FreeWarAwardKp, only the part not given yet today).
//   - Timers: League::Update closes the banquet / free war after the end time;
//     daily 05:00 clears mining and free war awards; Monday 05:00 clears boss
//     call/kill counts and KP (reputation 3) of every league.
//   - GLeagueModifyTaskCounter 968: original Handle does nothing.

import (
	"bytes"
	"encoding/binary"
	"log"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

const (
	leagueActFreeWar uint8 = 0
	leagueActBanquet uint8 = 1
	leagueActBoss    uint8 = 2

	leagueRightBoss    uint64 = 0x20000
	leagueRightFreeWar uint64 = 0x8000000
	leagueRightBanquet uint64 = 0x20000000

	retLeagueActNoRight  int32 = 226 // 0xe2
	retLeagueActNotMem   int32 = 233 // 0xe9
	retLeagueActDeleting int32 = 236 // 0xec

	commonCmdLeagueActReply int32  = 3  // c2g answer of the mining/boss check
	leagueActMsgCategory    uint8  = 23 // 0x17
	leagueActMsgMax                = 20 // League::AddMessage keeps 20 messages
	leagueSyncParamMapOwner uint32 = 3
	leagueKPRepu                   = 3 // reputation index of KP
	leagueMoneyRepu                = 2
	cdKeyServerOpenTime     int32  = 300000
	cdKeyMapOwnerBase       int32  = 10000
	leagueActTickEvery             = 5 * time.Second
)

// leagueMapRelation is the original MapRelation table {base, low, high}.
var leagueMapRelation = [9][3]int32{
	{2, 2, 3}, {3, 2, 3}, {10, 10, 12}, {12, 10, 12}, {8, 8, 11},
	{11, 8, 11}, {6, 6, 6}, {9, 52, 9}, {52, 52, 9},
}

type leagueActInfo struct {
	actType uint8
	line    int32
	mapID   uint32
	id      int64
	pos     [3]float32
	open    bool
}

type leagueActLeague struct {
	freewar, banquet, boss leagueActInfo
}

// banquetSpot is tagBanquetInfo / LeagueBossInfo (mineTid only for bosses).
type banquetSpot struct {
	line        int32
	mapID       uint32
	id          int64
	pos         [3]float32
	mapLevelReq uint8
	minLevel    int32
	maxLevel    int32
	exclusive   int32
	mineTid     int32
}

type spotMap map[int32]map[uint32]map[int64]banquetSpot

func (m spotMap) get(line int32, mapID uint32, id int64) (banquetSpot, bool) {
	b, ok := m[line][mapID][id]
	return b, ok
}

func (m spotMap) put(b banquetSpot) {
	if m[b.line] == nil {
		m[b.line] = make(map[uint32]map[int64]banquetSpot)
	}
	if m[b.line][b.mapID] == nil {
		m[b.line][b.mapID] = make(map[int64]banquetSpot)
	}
	m[b.line][b.mapID][b.id] = b
}

func (m spotMap) del(line int32, mapID uint32, id int64) {
	if mm := m[line][mapID]; mm != nil {
		delete(mm, id)
	}
}

type leagueActCfg struct {
	freewarStart, freewarEnd int32 // seconds of the day
	banquetStart, banquetEnd int32
	freewarWeekday           [2]int32
	purgatoryWeekday         int32
	boss                     [3]struct{ mineID, bossTid, callTimes, costKP, costMoney int32 }
	awardKP                  [4]int32
	awardThreshold           int32
	kpMax                    int32
	hasKPMax                 bool
}

type leagueActState struct {
	mu          sync.Mutex
	leagues     map[int64]*leagueActLeague
	banquets    spotMap
	bosses      spotMap
	allBanquets map[int64]banquetSpot
	roleBanquet map[int64]int64 // role -> banquet id
	banquetRole map[int64]int64 // banquet id -> role
	mining      map[int64]bool  // m_banquet_leagues
	ownerMaps       map[int64]map[int32]bool
	ownerMapsInited bool
	ownerPushTimer  *time.Timer
	ownerPushedSID  map[uint32]time.Time
	warMaps         map[int32]bool
	awards      map[int64]int32 // free war KP given today
	lineBosses  map[int32]map[int64]bool

	cfgOnce sync.Once
	cfg     *leagueActCfg

	startOnce sync.Once
	nextDaily time.Time

	saveOnce sync.Once
	saveCh   chan int64
}

func (a *leagueActState) init() {
	if a.leagues != nil {
		return
	}
	a.leagues = make(map[int64]*leagueActLeague)
	a.banquets = make(spotMap)
	a.bosses = make(spotMap)
	a.allBanquets = make(map[int64]banquetSpot)
	a.roleBanquet = make(map[int64]int64)
	a.banquetRole = make(map[int64]int64)
	a.mining = make(map[int64]bool)
	a.ownerMaps = make(map[int64]map[int32]bool)
	a.ownerPushedSID = make(map[uint32]time.Time)
	a.warMaps = make(map[int32]bool)
	a.awards = make(map[int64]int32)
	a.lineBosses = make(map[int32]map[int64]bool)
}

func (a *leagueActState) league(id int64) *leagueActLeague {
	l := a.leagues[id]
	if l == nil {
		l = &leagueActLeague{}
		l.freewar.actType, l.banquet.actType, l.boss.actType = leagueActFreeWar, leagueActBanquet, leagueActBoss
		a.leagues[id] = l
	}
	return l
}

func (l *leagueActLeague) info(t uint8) *leagueActInfo {
	switch t {
	case leagueActFreeWar:
		return &l.freewar
	case leagueActBanquet:
		return &l.banquet
	case leagueActBoss:
		return &l.boss
	}
	return nil
}

// ---- config ----

func (s *Server) leagueActConfig() *leagueActCfg {
	a := &s.ext.leagueAct
	a.cfgOnce.Do(func() {
		el, err := s.elements()
		if err != nil {
			log.Printf("ctrl[leagueact] no game data: %v", err)
			return
		}
		var raw []byte
		if dt := el.Schema.DataType("LEAGUE_ACTIVITY_CONFIG"); dt > 0 {
			_ = el.Each(dt, func(r *gamedata.Record) bool { raw = r.Raw; return true })
		}
		if len(raw) < 196 {
			log.Printf("ctrl[leagueact] LEAGUE_ACTIVITY_CONFIG not found")
			return
		}
		i32 := func(off int) int32 { return int32(binary.LittleEndian.Uint32(raw[off:])) }
		c := &leagueActCfg{
			freewarStart:     weekdayTimeSec(uint32(i32(8))),
			freewarEnd:       weekdayTimeSec(uint32(i32(12))),
			banquetStart:     weekdayTimeSec(uint32(i32(28))),
			banquetEnd:       weekdayTimeSec(uint32(i32(32))),
			freewarWeekday:   [2]int32{i32(68), i32(72)},
			purgatoryWeekday: i32(76),
			awardThreshold:   i32(192),
		}
		for i := 0; i < 3; i++ {
			o := 92 + i*28
			c.boss[i].mineID, c.boss[i].bossTid, c.boss[i].callTimes = i32(o), i32(o+4), i32(o+8)
			c.boss[i].costKP, c.boss[i].costMoney = i32(o+12), i32(o+16)
		}
		for i := 0; i < 4; i++ {
			c.awardKP[i] = i32(176 + i*4)
		}
		// REPUTATION_CONFIG reputations[3].repu_max caps KP (League::PlusReputation).
		var rep []byte
		if dt := el.Schema.DataType("REPUTATION_CONFIG"); dt > 0 {
			_ = el.Each(dt, func(r *gamedata.Record) bool { rep = r.Raw; return true })
		}
		if len(rep) >= 448 {
			c.kpMax = int32(binary.LittleEndian.Uint32(rep[444:]))
			c.hasKPMax = true
		}
		a.cfg = c
		log.Printf("ctrl[leagueact] config freewar %d-%d banquet %d-%d boss %+v award %v>=%d kpmax %d",
			c.freewarStart, c.freewarEnd, c.banquetStart, c.banquetEnd, c.boss, c.awardKP, c.awardThreshold, c.kpMax)
	})
	return a.cfg
}

// todaySec is mktime of today's local date with the given seconds of the day.
func todaySec(now time.Time, sec int32) int64 {
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local).Unix() + int64(sec)
}

// ---- league helpers ----

// leagueRepu reads reputation idx of li (big-endian int32 after 8 bytes).
func leagueRepu(li *uproto.LeagueInfo, idx int) int32 { return leagueReputation(li, idx) }

func setLeagueRepu(li *uproto.LeagueInfo, idx int, v int32) {
	normalizeLeagueInfo(li)
	off := 8 + idx*4
	if len(li.Reputation) >= off+4 {
		binary.BigEndian.PutUint32(li.Reputation[off:off+4], uint32(v))
	}
}

// saveLeague stores li in the cache and in the DB (League::LogicUpdate).
func (s *Server) saveLeague(li uproto.LeagueInfo, repuChanged bool) {
	s.leagues.Put(li)
	if repuChanged {
		s.broadcastLeagueReputation(li, 0, li.Reputation)
	}
	a := &s.ext.leagueAct
	a.saveOnce.Do(func() {
		a.saveCh = make(chan int64, 1024)
		go func() { // one writer, always the latest cached copy
			for id := range a.saveCh {
				cur, ok := s.leagues.Get(id)
				if !ok {
					continue
				}
				if ret := s.persistLeagueUpdate(cur); ret != uint32(uproto.ErrSuccess) {
					log.Printf("ctrl[leagueact] league %d DB update ret=%d", id, ret)
				}
			}
		}()
	})
	select {
	case a.saveCh <- li.LeagueId:
	default:
		log.Printf("ctrl[leagueact] league %d DB update queue full", li.LeagueId)
	}
}

// addLeagueActMessage is the activity message of League::SetFreeWarInfo /
// ActiveLeagueBanquet (category 23, data {time, type, line, map, pos, 1, caste}).
func (s *Server) addLeagueActMessage(li *uproto.LeagueInfo, mem *uproto.LeagueMemberInfo, t uint8, line int32, mapID uint32, pos [3]float32, minCaste uint8) uproto.LeagueMessageInfo {
	w := gnet.NewWriter(40)
	w.I32(int32(time.Now().Unix()))
	w.U8(t)
	w.I32(line)
	w.U32(mapID)
	w.F32(pos[0])
	w.F32(pos[1])
	w.F32(pos[2])
	w.U8(1)
	w.U8(mem.Caste)
	lm := uproto.LeagueMessageInfo{
		Roleid:   mem.Roleid,
		RoleName: bytes.Clone(mem.Name),
		Category: leagueActMsgCategory,
		Data:     w.Bytes(),
	}
	li.Messages = append(li.Messages, lm)
	if len(li.Messages) > leagueActMsgMax {
		li.Messages = li.Messages[len(li.Messages)-leagueActMsgMax:]
	}
	return lm
}

func activityRe(info *leagueActInfo, roleID int64, sid uint32, t uint8) *uproto.GetLeagueActivityRe {
	re := &uproto.GetLeagueActivityRe{Roleid: roleID, UclientSid: sid, ActivityType: t}
	if info != nil {
		re.LineID, re.MapID = uint32(info.line), info.mapID
		re.PosX, re.PosY, re.PosZ = info.pos[0], info.pos[1], info.pos[2]
		if info.open {
			re.OpenState = 1
		}
	}
	return re
}

// ---- client requests ----

// leagueActGateFrame handles SetLeagueActivity / GetLeagueWarMapList.
func (s *Server) leagueActGateFrame(p *PeerConn, typeID uint32, body []byte) bool {
	switch typeID {
	case uproto.TypeSetLeagueActivity:
		s.handleSetLeagueActivity(p, body)
	case uproto.TypeGetLeagueWarMapList:
		var msg uproto.GetLeagueWarMapList
		if decodeProto(body, &msg) != nil {
			return true
		}
		online, ok := s.roles.GetOnline(msg.Roleid)
		if !ok {
			return true
		}
		a := &s.ext.leagueAct
		a.mu.Lock()
		a.init()
		maps := make([]int32, 0, len(a.warMaps))
		for m := range a.warMaps {
			maps = append(maps, m)
		}
		a.mu.Unlock()
		sort.Slice(maps, func(i, j int) bool { return maps[i] < maps[j] })
		_ = p.SendProto(uproto.TypeGetLeagueWarMapListRe, &uproto.GetLeagueWarMapListRe{
			Roleid: msg.Roleid, UclientSid: online.UclientSid, MapsTid: maps,
		})
	default:
		return false
	}
	return true
}

// roleLeagueForAct is the common check of Set/GetLeagueActivity.
func (s *Server) roleLeagueForAct(roleID int64) (uproto.LeagueInfo, *uproto.LeagueMemberInfo, int32) {
	li, ok := s.leagues.Get(s.leagues.LeagueIDForRole(roleID))
	if !ok {
		return li, nil, retLeagueActNotMem
	}
	if li.Status&leagueStatusDeleting != 0 {
		log.Printf("ctrl[leagueact] role=%d league=%d is being deleted", roleID, li.LeagueId)
		return li, nil, retLeagueActDeleting
	}
	mem := leagueMember(&li, roleID)
	if mem == nil {
		return li, nil, retLeagueActNotMem
	}
	return li, mem, 0
}

func (s *Server) handleSetLeagueActivity(p *PeerConn, body []byte) {
	var msg uproto.SetLeagueActivity
	if decodeProto(body, &msg) != nil {
		return
	}
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	reply := func(ret int32) {
		_ = p.SendProto(uproto.TypeSetLeagueActivityRe, &uproto.SetLeagueActivityRe{
			Retcode: ret, Roleid: msg.Roleid, UclientSid: online.UclientSid, ActivityType: msg.ActivityType,
		})
	}
	li, mem, ret := s.roleLeagueForAct(msg.Roleid)
	if ret != 0 {
		reply(ret)
		return
	}
	rights := leagueCasteRights(&li, mem.Caste)
	a := &s.ext.leagueAct
	switch msg.ActivityType {
	case leagueActFreeWar:
		if rights&leagueRightFreeWar == 0 {
			log.Printf("ctrl[leagueact] free war role=%d caste=%d no right", msg.Roleid, mem.Caste)
			reply(retLeagueActNoRight)
			return
		}
		a.mu.Lock()
		a.init()
		fw := &a.league(li.LeagueId).freewar
		fw.line, fw.mapID, fw.open = int32(msg.LineID), msg.MapID, true
		a.mu.Unlock()
		lm := s.addLeagueActMessage(&li, mem, leagueActFreeWar, int32(msg.LineID), msg.MapID, [3]float32{}, 1)
		s.saveLeague(li, false)
		s.multicastLeagueProto(li, 1, 5, uproto.TypeLeagueBroadcast, &uproto.LeagueBroadcast{MsgInfo: lm})
		log.Printf("ctrl[leagueact] free war league=%d by role=%d line=%d map=%d", li.LeagueId, msg.Roleid, msg.LineID, msg.MapID)
	case leagueActBanquet:
		if rights&leagueRightBanquet == 0 {
			reply(retLeagueActNoRight)
			return
		}
		a.mu.Lock()
		a.init()
		var re *uproto.GetLeagueActivityRe
		if b := a.league(li.LeagueId).banquet; b.open {
			re = activityRe(&b, msg.Roleid, online.UclientSid, msg.ActivityType)
		} else if id, ok := a.roleBanquet[msg.Roleid]; ok {
			if spot, ok := a.allBanquets[id]; ok {
				re = spotRe(spot, msg.Roleid, online.UclientSid, msg.ActivityType)
			}
		} else if spot, ok := a.randBanquet(online.Level, li.LeagueId); ok {
			a.roleBanquet[msg.Roleid] = spot.id
			a.banquetRole[spot.id] = msg.Roleid
			re = spotRe(spot, msg.Roleid, online.UclientSid, msg.ActivityType)
		}
		a.mu.Unlock()
		if re != nil {
			_ = s.gates.SendProtoToGate(online.GateSID, uproto.TypeGetLeagueActivityRe, re)
		}
	}
}

func spotRe(b banquetSpot, roleID int64, sid uint32, t uint8) *uproto.GetLeagueActivityRe {
	return &uproto.GetLeagueActivityRe{
		Roleid: roleID, UclientSid: sid, ActivityType: t,
		LineID: uint32(b.line), MapID: b.mapID, PosX: b.pos[0], PosY: b.pos[1], PosZ: b.pos[2],
	}
}

// randBanquet is LeagueManager::GetRandBanquetInfo: first the exclusive
// banquets on maps the league owns, then the common ones. Caller holds a.mu.
func (a *leagueActState) randBanquet(level uint8, leagueID int64) (banquetSpot, bool) {
	fits := func(b banquetSpot) bool {
		lv := int32(level)
		return lv >= b.minLevel && lv <= b.maxLevel && b.mapLevelReq <= level
	}
	pick := func(c []banquetSpot) (banquetSpot, bool) {
		if len(c) == 0 {
			return banquetSpot{}, false
		}
		sort.Slice(c, func(i, j int) bool { return c[i].id < c[j].id })
		return c[rand.Intn(len(c))], true
	}
	if owned := a.ownerMaps[leagueID]; len(owned) > 0 {
		var c []banquetSpot
		for _, maps := range a.banquets {
			for mapID, ids := range maps {
				if !owned[int32(mapID)] {
					continue
				}
				for _, b := range ids {
					if b.exclusive > 0 && fits(b) {
						c = append(c, b)
					}
				}
			}
		}
		if b, ok := pick(c); ok {
			return b, true
		}
	}
	var c []banquetSpot
	for _, maps := range a.banquets {
		for _, ids := range maps {
			for _, b := range ids {
				if b.exclusive == 0 && fits(b) {
					c = append(c, b)
				}
			}
		}
	}
	return pick(c)
}

// handleLeagueActivityGet is GetLeagueActivity::Handle.
func (s *Server) handleLeagueActivityGet(p *PeerConn, body []byte) {
	var msg uproto.GetLeagueActivity
	if decodeProto(body, &msg) != nil {
		return
	}
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	li, _, ret := s.roleLeagueForAct(msg.Roleid)
	if ret != 0 {
		re := activityRe(nil, msg.Roleid, online.UclientSid, msg.ActivityType)
		re.Retcode = ret
		_ = p.SendProto(uproto.TypeGetLeagueActivityRe, re)
		return
	}
	a := &s.ext.leagueAct
	a.mu.Lock()
	a.init()
	info := a.league(li.LeagueId).info(msg.ActivityType)
	var cp leagueActInfo
	if info != nil {
		cp = *info
	}
	a.mu.Unlock()
	if info == nil {
		return
	}
	_ = p.SendProto(uproto.TypeGetLeagueActivityRe, activityRe(&cp, msg.Roleid, online.UclientSid, msg.ActivityType))
}

// cdValueInt / cdValueOctets read common data (space, key).
func (m *CommonDataMan) leagueActValue(space, key int32) (cdValue, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.spaces[space][key]
	return v, ok
}

func (s *Server) serverOpenTime() (int64, bool) {
	v, ok := s.commonData.leagueActValue(0, cdKeyServerOpenTime)
	if !ok || len(v.data) < 4 {
		return 0, false
	}
	return int64(int32(binary.LittleEndian.Uint32(v.data))), true
}

// handleLeagueActivityCfg is GetLeagueActivityCfg::Handle.
func (s *Server) handleLeagueActivityCfg(p *PeerConn, body []byte) {
	var msg uproto.GetLeagueActivityCfg
	if decodeProto(body, &msg) != nil {
		return
	}
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	open, ok := s.serverOpenTime()
	cfg := s.leagueActConfig()
	if !ok || cfg == nil || msg.ActType != 1 {
		return
	}
	remain, ok := leagueActRemain(time.Now(), open, cfg)
	if !ok {
		return
	}
	_ = p.SendProto(uproto.TypeGetLeagueActivityCfgRe, &uproto.GetLeagueActivityCfgRe{
		Roleid: msg.Roleid, UclientSid: online.UclientSid, ActType: msg.ActType, RemainTime: remain,
	})
}

// leagueActRemain: Sunday of every second week since the server opened.
func leagueActRemain(now time.Time, openTime int64, cfg *leagueActCfg) (int32, bool) {
	wb := campWeekBegin(now.Unix())
	ob := campWeekBegin(openTime)
	if wb < ob {
		return 0, false
	}
	days := ((wb - ob) % (14 * 86400)) / 86400
	if days != 7 && days != 6 {
		wb += 7 * 86400
	}
	wb += 6 * 86400
	day := time.Unix(wb, 0).In(time.Local)
	start := todaySec(day, cfg.freewarStart)
	end := todaySec(day, cfg.freewarEnd)
	n := now.Unix()
	if start <= n && end > n {
		start = 0
	} else if end < n {
		start += 14 * 86400
	}
	if start < n {
		return 0, true
	}
	return int32(start - n), true
}

// ---- map owners ----

func (s *Server) tierMapOwner(base int32, tier int) int64 {
	tid := int32(-1)
	for _, r := range leagueMapRelation {
		if r[0] == base {
			tid = r[tier]
			break
		}
	}
	if tid == -1 {
		return 0
	}
	v, ok := s.commonData.leagueActValue(0, tid+cdKeyMapOwnerBase)
	if !ok || len(v.data) == 0 || len(v.data) > 19 {
		return 0
	}
	str := strings.TrimSpace(strings.TrimRight(string(v.data), "\x00"))
	id, err := strconv.ParseUint(str, 16, 64)
	if err != nil {
		return 0
	}
	return int64(id)
}

// mapOwnerLeague is LeagueManager::GetMapOwnerLeague (high tier first).
func (s *Server) mapOwnerLeague(base int32) int64 {
	if id := s.tierMapOwner(base, 2); id != 0 {
		return id
	}
	return s.tierMapOwner(base, 1)
}

var mapOwnerBroadcastDelay = 3 * time.Second

func (s *Server) scheduleMapOwnerBroadcastLocked(a *leagueActState) {
	if a.ownerPushTimer != nil {
		a.ownerPushTimer.Stop()
	}
	a.ownerPushTimer = time.AfterFunc(mapOwnerBroadcastDelay, s.broadcastAllMapOwnerLeague)
}

func (s *Server) buildAllMapOwnerLeagueRe(roleID int64, uclientSID uint32) *uproto.GetAllMapOwnerLeagueRe {
	re := &uproto.GetAllMapOwnerLeagueRe{Roleid: roleID, UclientSid: uclientSID}
	for _, r := range leagueMapRelation {
		lid := s.mapOwnerLeague(r[0])
		if li, ok := s.leagues.Get(lid); ok && lid != 0 {
			re.OwnerInfos = append(re.OwnerInfos, uproto.MapOwnerLeagueInfo{
				MapTid: uint32(r[0]), LeagueID: lid, LeagueName: bytes.Clone(li.LeagueName),
			})
		}
	}
	return re
}

func (s *Server) broadcastAllMapOwnerLeague() {
	online := s.roles.AllOnline()
	if len(online) == 0 {
		return
	}
	base := s.buildAllMapOwnerLeagueRe(0, 0)
	now := time.Now()
	a := &s.ext.leagueAct
	a.mu.Lock()
	a.init()
	for k, t := range a.ownerPushedSID {
		if now.Sub(t) > 10*time.Minute {
			delete(a.ownerPushedSID, k)
		}
	}
	for _, o := range online {
		a.ownerPushedSID[o.UclientSid] = now
	}
	a.mu.Unlock()
	sent := 0
	for _, o := range online {
		re := &uproto.GetAllMapOwnerLeagueRe{
			Roleid: o.RoleID, UclientSid: o.UclientSid, OwnerInfos: base.OwnerInfos,
		}
		if s.gates.SendProtoToGateID(o.GateID, uproto.TypeGetAllMapOwnerLeagueRe, re) {
			sent++
		}
	}
	log.Printf("ctrl[leagueact] broadcast map owners (983) to %d/%d online players (%d maps)", sent, len(online), len(base.OwnerInfos))
}

func (s *Server) handleAllMapOwnerLeague(p *PeerConn, body []byte) {
	var msg uproto.GetAllMapOwnerLeague
	if decodeProto(body, &msg) != nil {
		return
	}
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	a := &s.ext.leagueAct
	a.mu.Lock()
	a.init()
	pushedAt, pushed := a.ownerPushedSID[online.UclientSid]
	a.mu.Unlock()
	if pushed && time.Since(pushedAt) < 120*time.Second {
		log.Printf("ctrl[leagueact] map owner request (982) role=%d sid=%d suppressed (pushed %v ago)", msg.Roleid, online.UclientSid, time.Since(pushedAt).Round(time.Millisecond))
		return
	}
	log.Printf("ctrl[leagueact] map owner request (982) role=%d sid=%d", msg.Roleid, online.UclientSid)
	re := s.buildAllMapOwnerLeagueRe(msg.Roleid, online.UclientSid)
	_ = p.SendProto(uproto.TypeGetAllMapOwnerLeagueRe, re)
}

// updateMapOwnerLeague is LeagueManager::UpdateMapOwnerLeague.
func (s *Server) updateMapOwnerLeague() {
	owners := make(map[int64]map[int32]bool)
	for _, r := range leagueMapRelation {
		lid := s.mapOwnerLeague(r[0])
		if lid == 0 {
			continue
		}
		if _, ok := s.leagues.Get(lid); !ok {
			continue
		}
		if owners[lid] == nil {
			owners[lid] = make(map[int32]bool)
		}
		owners[lid][r[0]] = true
	}
	a := &s.ext.leagueAct
	a.mu.Lock()
	a.init()
	changed := make(map[int64]bool)
	for lid, set := range owners {
		if !sameMapSet(set, a.ownerMaps[lid]) {
			changed[lid] = true
		}
	}
	for lid, set := range a.ownerMaps {
		if !sameMapSet(set, owners[lid]) {
			changed[lid] = true
		}
	}
	wasInited := a.ownerMapsInited
	a.ownerMapsInited = true
	a.ownerMaps = owners
	if wasInited && len(changed) > 0 {
		s.scheduleMapOwnerBroadcastLocked(a)
	}
	a.mu.Unlock()
	for lid := range changed {
		li, ok := s.leagues.Get(lid)
		if !ok {
			continue
		}
		log.Printf("ctrl[leagueact] map owner change league=%d maps=%v", lid, owners[lid])
		for i := range li.Members {
			m := &li.Members[i]
			if online, ok := s.roles.GetOnline(m.Roleid); ok && online.LineID > 0 {
				_ = s.lines.SendProtoToLine(online.LineID, uproto.TypeLeagueSync, &uproto.LeagueSync{
					Roleid: m.Roleid, LeagueId: lid, Rank: m.Caste, LeagueLevel: uint8(li.Level), Param: leagueSyncParamMapOwner,
				})
			}
		}
	}
}

func sameMapSet(a, b map[int32]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// ---- GS side ----

// leagueActLineFrame handles the GS protocols of the guild activities.
func (s *Server) leagueActLineFrame(typeID uint32, body []byte) bool {
	switch typeID {
	case uproto.TypeGActiveLeagueWarMap:
		var msg uproto.GActiveLeagueWarMap
		if decodeProto(body, &msg) != nil {
			return true
		}
		a := &s.ext.leagueAct
		a.mu.Lock()
		a.init()
		if msg.Active != 0 {
			a.warMaps[msg.WorldTid] = true
		} else {
			if a.warMaps[msg.WorldTid] {
				s.scheduleMapOwnerBroadcastLocked(a)
			}
			delete(a.warMaps, msg.WorldTid)
		}
		a.mu.Unlock()
	case uproto.TypeGLeagueBossStatus:
		var msg uproto.GLeagueBossStatus
		if decodeProto(body, &msg) != nil {
			return true
		}
		s.handleLeagueBossStatus(&msg)
	case uproto.TypeGLeagueFreeWarScore:
		var msg uproto.GLeagueFreeWarScore
		if decodeProto(body, &msg) != nil {
			return true
		}
		s.handleLeagueFreeWarScore(&msg)
	case uproto.TypeGLeagueModifyTaskCounter:
		// original GLeagueModifyTaskCounter::Handle is empty
	default:
		return false
	}
	return true
}

// handleLeagueActivityCC is CommonCommand::g2c_league_activity (cmd 4 from GS).
func (s *Server) handleLeagueActivityCC(msg *uproto.CommonCommand) {
	switch msg.P1 {
	case 0: // mining / boss check, answered to the role's line
		online, ok := s.roles.GetOnline(msg.P1_64)
		if !ok {
			return
		}
		lid := s.leagues.LeagueIDForRole(msg.P1_64)
		cfg := s.leagueActConfig()
		if bossIdx := leagueBossIndex(cfg, msg.P2); bossIdx >= 0 {
			msg.P2 = s.checkAndSetBoss(lid, msg.P1_64, msg.P2)
		} else if s.checkAndSetMining(lid, msg.P1_64) {
			msg.P2 = 0
		} else {
			msg.P2 = 1
		}
		log.Printf("ctrl[leagueact] mine check role=%d league=%d result=%d", msg.P1_64, lid, msg.P2)
		msg.Cmd = commonCmdLeagueActReply
		_ = s.lines.SendProtoToLine(online.LineID, uproto.TypeCommonCommand, msg)
	case 1:
		line, mapID, id := int32(msg.P1_64>>32), uint32(msg.P1_64), msg.P2_64
		switch msg.P2 {
		case 0:
			s.leagueBanquetEnable(banquetSpot{line: line, mapID: mapID, id: id}, false)
		case 1:
			d := msg.Data
			if len(d) <= 28 {
				return
			}
			le := binary.LittleEndian
			b := banquetSpot{line: line, mapID: mapID, id: id, mapLevelReq: d[0],
				minLevel: int32(le.Uint32(d[1:])), maxLevel: int32(le.Uint32(d[5:]))}
			for i := 0; i < 3; i++ {
				b.pos[i] = math.Float32frombits(le.Uint32(d[9+i*4:]))
			}
			if len(d) >= 29 {
				b.exclusive = int32(le.Uint32(d[21:]))
				b.mineTid = int32(le.Uint32(d[25:]))
			}
			s.leagueBanquetEnable(b, true)
		case 2:
			d := msg.Data
			if len(d) != 20 {
				return
			}
			le := binary.LittleEndian
			s.activeLeagueBanquet(int64(le.Uint64(d[0:])), int64(le.Uint64(d[8:])), line, mapID, id, int32(le.Uint32(d[16:])))
		}
	}
}

func leagueBossIndex(cfg *leagueActCfg, mineTid int32) int {
	if cfg == nil {
		return -1
	}
	for i := range cfg.boss {
		if cfg.boss[i].mineID == mineTid {
			return i
		}
	}
	return -1
}

// leagueBanquetEnable is LeagueManager::LeagueBanquetEnable.
func (s *Server) leagueBanquetEnable(b banquetSpot, enable bool) {
	a := &s.ext.leagueAct
	a.mu.Lock()
	defer a.mu.Unlock()
	a.init()
	if leagueBossIndex(s.leagueActConfig(), b.mineTid) >= 0 && enable || !enable && a.hasBoss(b) {
		if enable {
			a.bosses.put(b)
		} else {
			a.bosses.del(b.line, b.mapID, b.id)
		}
		return
	}
	if enable {
		a.banquets.put(b)
		a.allBanquets[b.id] = b
		return
	}
	a.banquets.del(b.line, b.mapID, b.id)
	a.dropBanquet(b.id)
}

func (a *leagueActState) hasBoss(b banquetSpot) bool {
	_, ok := a.bosses.get(b.line, b.mapID, b.id)
	return ok
}

func (a *leagueActState) dropBanquet(id int64) {
	delete(a.allBanquets, id)
	if role, ok := a.banquetRole[id]; ok {
		delete(a.roleBanquet, role)
		delete(a.banquetRole, id)
	}
}

// activeLeagueBanquet is LeagueManager::ActiveLeagueBanquet.
func (s *Server) activeLeagueBanquet(leagueID, roleID int64, line int32, mapID uint32, id int64, mineTid int32) {
	isBoss := leagueBossIndex(s.leagueActConfig(), mineTid) >= 0
	a := &s.ext.leagueAct
	a.mu.Lock()
	a.init()
	spots := a.banquets
	if isBoss {
		spots = a.bosses
	}
	spot, ok := spots.get(line, mapID, id)
	if !ok {
		a.mu.Unlock()
		return
	}
	li, haveLeague := s.leagues.Get(leagueID)
	if haveLeague {
		info := &a.league(leagueID).banquet
		t := leagueActBanquet
		if isBoss {
			info = &a.league(leagueID).boss
			t = leagueActBoss
		}
		info.line, info.mapID, info.id, info.pos, info.open = line, mapID, id, spot.pos, true
		spots.del(line, mapID, id)
		if !isBoss {
			a.dropBanquet(id)
		}
		a.mu.Unlock()
		if mem := leagueMember(&li, roleID); mem != nil {
			lm := s.addLeagueActMessage(&li, mem, t, line, mapID, spot.pos, 0)
			s.saveLeague(li, false)
			s.multicastLeagueProto(li, 0, 5, uproto.TypeLeagueBroadcast, &uproto.LeagueBroadcast{MsgInfo: lm})
		}
		log.Printf("ctrl[leagueact] league=%d role=%d activated %s line=%d map=%d id=%d", leagueID, roleID,
			map[bool]string{true: "boss", false: "banquet"}[isBoss], line, mapID, id)
		return
	}
	spots.del(line, mapID, id)
	if !isBoss {
		a.dropBanquet(id)
	}
	a.mu.Unlock()
}

// checkAndSetMining is LeagueManager::CheckAndSetMining (one mining per day).
func (s *Server) checkAndSetMining(leagueID, roleID int64) bool {
	a := &s.ext.leagueAct
	a.mu.Lock()
	a.init()
	busy := a.mining[leagueID]
	a.mu.Unlock()
	if busy {
		return false
	}
	li, ok := s.leagues.Get(leagueID)
	if !ok {
		return false
	}
	mem := leagueMember(&li, roleID)
	if mem == nil || leagueCasteRights(&li, mem.Caste)&leagueRightBanquet == 0 {
		return false
	}
	if li.BanquetOpenTimes > 0 {
		return false
	}
	li.BanquetOpenTimes++
	s.saveLeague(li, false)
	a.mu.Lock()
	a.mining[leagueID] = true
	a.mu.Unlock()
	return true
}

// checkAndSetBoss is LeagueManager::CheckAndSetBoss: 0 ok, 2 no league or
// member, 3 boss already up, 7 no right, 6 during banquet/free war time,
// 5 weekly call limit, 4 not enough KP / league money.
func (s *Server) checkAndSetBoss(leagueID, roleID int64, mineTid int32) int32 {
	li, ok := s.leagues.Get(leagueID)
	if !ok {
		return 2
	}
	a := &s.ext.leagueAct
	a.mu.Lock()
	a.init()
	active := a.league(leagueID).boss.open
	a.mu.Unlock()
	if active {
		return 3
	}
	mem := leagueMember(&li, roleID)
	if mem == nil {
		return 2
	}
	if leagueCasteRights(&li, mem.Caste)&leagueRightBoss == 0 {
		return 7
	}
	cfg := s.leagueActConfig()
	if cfg == nil {
		return 2
	}
	now := time.Now()
	n := now.Unix()
	if todaySec(now, cfg.banquetStart) <= n && todaySec(now, cfg.banquetEnd) >= n {
		return 6
	}
	wd := int32(now.Weekday())
	if wd == cfg.freewarWeekday[0] || wd == cfg.freewarWeekday[1] || wd == cfg.purgatoryWeekday {
		if todaySec(now, cfg.freewarStart) <= n && todaySec(now, cfg.freewarEnd) >= n {
			return 6
		}
	}
	i := leagueBossIndex(cfg, mineTid)
	if i < 0 {
		return 0
	}
	normalizeLeagueInfo(&li)
	b := cfg.boss[i]
	if int32(li.BossInfos[i].CallNums) >= b.callTimes {
		return 5
	}
	if leagueRepu(&li, leagueKPRepu) < b.costKP || leagueRepu(&li, leagueMoneyRepu) < b.costMoney {
		return 4
	}
	setLeagueRepu(&li, leagueKPRepu, leagueRepu(&li, leagueKPRepu)-b.costKP)
	setLeagueRepu(&li, leagueMoneyRepu, leagueRepu(&li, leagueMoneyRepu)-b.costMoney)
	li.BossInfos[i].CallNums++
	binary.LittleEndian.PutUint32(li.UpdateBossInfoTime, uint32(n))
	s.saveLeague(li, true)
	log.Printf("ctrl[leagueact] boss call league=%d role=%d boss=%d kp-%d money-%d calls=%d", leagueID, roleID, i, b.costKP, b.costMoney, li.BossInfos[i].CallNums)
	return 0
}

// disableBossLocked is League::DisableBoss; returns the boss index to count
// a kill for (-1 none). Caller holds a.mu.
func (a *leagueActState) disableBossLocked(leagueID int64, cfg *leagueActCfg) int {
	l := a.league(leagueID)
	l.boss.open = false
	if cfg != nil {
		for i := range cfg.boss {
			if int64(cfg.boss[i].bossTid) == l.boss.id {
				return i
			}
		}
	}
	return -1
}

func (s *Server) addBossKill(leagueID int64, idx int) {
	if idx < 0 {
		return
	}
	li, ok := s.leagues.Get(leagueID)
	if !ok {
		return
	}
	normalizeLeagueInfo(&li)
	li.BossInfos[idx].KillNums++
	s.saveLeague(li, false)
}

// handleLeagueBossStatus is GLeagueBossStatus::Handle + LeagueManager::ActiveBoss.
func (s *Server) handleLeagueBossStatus(msg *uproto.GLeagueBossStatus) {
	li, ok := s.leagues.Get(msg.LeagueID)
	if !ok {
		return
	}
	cfg := s.leagueActConfig()
	a := &s.ext.leagueAct
	a.mu.Lock()
	a.init()
	kill := -1
	if msg.BossStatus != 0 {
		b := &a.league(msg.LeagueID).boss
		b.line, b.mapID, b.id = msg.LineID, uint32(msg.MapTid), int64(msg.BossTid)
		b.pos, b.open = [3]float32{msg.PosX, msg.PosY, msg.PosZ}, true
		for _, set := range a.lineBosses {
			delete(set, msg.LeagueID)
		}
		if a.lineBosses[msg.LineID] == nil {
			a.lineBosses[msg.LineID] = make(map[int64]bool)
		}
		a.lineBosses[msg.LineID][msg.LeagueID] = true
	} else {
		kill = a.disableBossLocked(msg.LeagueID, cfg)
		if set := a.lineBosses[msg.LineID]; set != nil {
			delete(set, msg.LeagueID)
			if len(set) == 0 {
				delete(a.lineBosses, msg.LineID)
			}
		}
	}
	info := a.league(msg.LeagueID).boss
	a.mu.Unlock()
	s.addBossKill(msg.LeagueID, kill)
	log.Printf("ctrl[leagueact] boss status league=%d role=%d alive=%d line=%d map=%d boss=%d", msg.LeagueID, msg.Roleid, msg.BossStatus, msg.LineID, msg.MapTid, msg.BossTid)

	if msg.BossStatus != 0 {
		if _, ok := s.roles.GetOnline(msg.Roleid); !ok {
			return
		}
	}
	for i := range li.Members {
		if online, ok := s.roles.GetOnline(li.Members[i].Roleid); ok && online.GateSID != 0 {
			_ = s.gates.SendProtoToGate(online.GateSID, uproto.TypeGetLeagueActivityRe,
				activityRe(&info, online.RoleID, online.UclientSid, leagueActBoss))
		}
	}
	if msg.BossStatus == 0 {
		return
	}
	caller, _ := s.roles.GetOnline(msg.Roleid)
	var caste uint8
	if mem := leagueMember(&li, msg.Roleid); mem != nil {
		caste = mem.Caste
	} else {
		return
	}
	le := binary.LittleEndian
	d := make([]byte, 0, 64+len(li.LeagueName)+len(caller.Name))
	d = le.AppendUint32(d, uint32(len(li.LeagueName)))
	d = append(d, li.LeagueName...)
	d = le.AppendUint32(d, uint32(len(caller.Name)))
	d = append(d, caller.Name...)
	d = append(d, caste)
	d = le.AppendUint32(d, uint32(msg.LineID))
	d = le.AppendUint32(d, uint32(msg.MapTid))
	for _, f := range []float32{msg.PosX, msg.PosY, msg.PosZ} {
		d = le.AppendUint32(d, math.Float32bits(f))
	}
	d = le.AppendUint32(d, uint32(msg.NpcTid))
	s.gates.BroadcastProto(uproto.TypeWorldChat, &uproto.WorldChat{Channel: 7, Roleid: 9, Data: d})
}

// handleLeagueFreeWarScore is GLeagueFreeWarScore::Handle.
func (s *Server) handleLeagueFreeWarScore(msg *uproto.GLeagueFreeWarScore) {
	cfg := s.leagueActConfig()
	if cfg == nil {
		return
	}
	scores := append([]uproto.LeagueFreeWarScore(nil), msg.LeagueScores...)
	sort.SliceStable(scores, func(i, j int) bool { return scores[i].Score > scores[j].Score })
	rank := 0
	a := &s.ext.leagueAct
	for _, sc := range scores {
		li, ok := s.leagues.Get(sc.LeagueID)
		if !ok {
			continue
		}
		if sc.Score < cfg.awardThreshold {
			break
		}
		if rank > 3 {
			rank = 3
		}
		a.mu.Lock()
		a.init()
		got := a.awards[sc.LeagueID]
		add := cfg.awardKP[rank] - got
		if add > 0 {
			a.awards[sc.LeagueID] = got + add
		}
		a.mu.Unlock()
		if add > 0 {
			kp := leagueRepu(&li, leagueKPRepu) + add
			if cfg.hasKPMax && kp >= cfg.kpMax {
				kp = cfg.kpMax
			}
			setLeagueRepu(&li, leagueKPRepu, kp)
			s.saveLeague(li, true)
			log.Printf("ctrl[leagueact] free war award league=%d score=%d rank=%d kp+%d", sc.LeagueID, sc.Score, rank, add)
		}
		if rank <= 2 {
			rank++
		}
	}
}

// leagueActOnLineDisconnect is the boss part of LeagueManager::OnLineDisconnect.
func (s *Server) leagueActOnLineDisconnect(lineID int32) {
	cfg := s.leagueActConfig()
	a := &s.ext.leagueAct
	a.mu.Lock()
	a.init()
	kills := make(map[int64]int)
	for lid := range a.lineBosses[lineID] {
		kills[lid] = a.disableBossLocked(lid, cfg)
	}
	delete(a.lineBosses, lineID)
	a.mu.Unlock()
	for lid, idx := range kills {
		s.addBossKill(lid, idx)
	}
}

// ---- timers ----

func (s *Server) leagueActStart() {
	a := &s.ext.leagueAct
	a.startOnce.Do(func() {
		a.mu.Lock()
		a.init()
		a.nextDaily = nextLeagueDaily(time.Now())
		a.mu.Unlock()
		go func() {
			t := time.NewTicker(leagueActTickEvery)
			defer t.Stop()
			for now := range t.C {
				s.leagueActTick(now)
			}
		}()
	})
}

// nextLeagueDaily is the next 05:00 local time.
func nextLeagueDaily(now time.Time) time.Time {
	y, m, d := now.Date()
	t := time.Date(y, m, d, 5, 0, 0, 0, time.Local)
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

func (s *Server) leagueActTick(now time.Time) {
	a := &s.ext.leagueAct
	a.mu.Lock()
	daily := !now.Before(a.nextDaily)
	weekly := false
	if daily {
		weekly = a.nextDaily.Weekday() == time.Monday
		a.nextDaily = nextLeagueDaily(now)
	}
	a.mu.Unlock()
	if weekly {
		s.leagueActWeekly(now)
	}
	if daily {
		s.leagueActDaily()
	}
	s.updateMapOwnerLeague()
	s.leagueActCloseExpired(now)
}

// leagueActDaily is LeagueManager::DailyProcess (CleanBanquetRecord + clearFreeWarAward).
func (s *Server) leagueActDaily() {
	a := &s.ext.leagueAct
	a.mu.Lock()
	a.mining = make(map[int64]bool)
	a.awards = make(map[int64]int32)
	a.mu.Unlock()
	for _, li := range s.leagues.SnapshotAll() {
		if li.BanquetOpenTimes != 0 {
			li.BanquetOpenTimes = 0
			s.saveLeague(li, false)
		}
	}
	log.Printf("ctrl[leagueact] daily reset (mining, free war awards)")
}

// leagueActWeekly is LeagueManager::WeeklyProcess (League::ClearBossInfo).
func (s *Server) leagueActWeekly(now time.Time) {
	for _, li := range s.leagues.SnapshotAll() {
		normalizeLeagueInfo(&li)
		for i := range li.BossInfos {
			li.BossInfos[i] = uproto.LeagueBossInfo{}
		}
		setLeagueRepu(&li, leagueKPRepu, 0)
		binary.LittleEndian.PutUint32(li.UpdateBossInfoTime, uint32(now.Unix()))
		s.saveLeague(li, true)
	}
	log.Printf("ctrl[leagueact] weekly reset (boss counts, KP)")
}

// leagueActCloseExpired is the activity part of League::Update.
func (s *Server) leagueActCloseExpired(now time.Time) {
	cfg := s.leagueActConfig()
	if cfg == nil {
		return
	}
	n := now.Unix()
	a := &s.ext.leagueAct
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, l := range a.leagues {
		if !l.freewar.open && !l.banquet.open {
			continue
		}
		if todaySec(now, cfg.banquetEnd) <= n {
			l.banquet = leagueActInfo{actType: leagueActBanquet}
		}
		if todaySec(now, cfg.freewarEnd) <= n {
			l.freewar = leagueActInfo{actType: leagueActFreeWar}
		}
	}
}
