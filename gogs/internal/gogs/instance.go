package gogs

// instance.go: instances (dungeons) hosted by gogs itself (2026-12-17).
//
// Creating (C2S create_instance 40 {i32 tid, i64, i64}, or a quest through
// TaskInterface::CreateInstance) checks like gs
// InstanceManager::RequestCreateInstance:
//   - already in an instance (world not unique): 0x17d
//   - no DYNAMIC_INSTANCE_CONFIG: 0x176
//   - personal: type 0/2/3/12/14, or type 1 with min_team_members 1;
//     and the player in no team; otherwise the team path (instance_team.go)
//   - CheckPersonal: dead 0x177, level 0x178, premise item count 0x17b
//   - every answer: instance_create_result (100) {i32 code, u32 tid, i64 role}
// Not checked (no data on gogs): open times, premise grades, tower.
// Type 14 is a fight of the oracle maze: maze.go gives its monster and drops.
//
// gogs then makes a copy of the instance map (world tid id_instance) under its
// own world key (instKeyBase + slot: NPCs, mines, drops and players of the
// copy stay apart) and moves the player in the way the original does it:
// InstanceEnter (654) to ctrl with this line as the host -> ctrl
// PlayerChangeLine reason 10 to this line (changeline.go answers with the old
// place, ctrl keeps it) -> PlayerLogin type 10 with the instance id as world.
// The role does not go through the DB on this switch: the line keeps its
// current state (handoff), so quests, bag and money are as they were.
// Leaving: InstanceLeave (657) -> ctrl sends the player back to the kept
// place (reason 11, again a login on this line).
//
// InstanceWorldImpl as far as gogs goes (gs RunTick, once a second):
//   - status 3 (open): last_seconds run down -> result 1 (time out), finish
//   - killing win_kill_monster_id while open -> result 2 (won), finish
//   - death with force_dead_leave_inst -> result 3, finish
//   - finish: count_down_on_finish + 5 s (or 5 s), then closing (20 s, the
//     players still inside are sent out at 10 s), then closed
//   - a personal instance closes as soon as everybody who entered left;
//     type 1 (team, or alone): instance_team.go typ1Empty
//   - per player (single_ig_player_imp::OnHeartbeat): after the result
//     instance_leave_time_notify (104) {countdown, reason}, at 0 out
// First enter (InstancePlayerImpl::OnEnterFirstTime): daily limit
// (instance_limit_data, also shared_copy_tid), the premise item cost is taken,
// player_instance_times_data (110); task_on_first_enter and auto_task are
// given; instance_first_enter (106). The born place is the position of the
// role_in_war 9 marker (born_place_monster_id), revive at the nearest role 6
// marker; markers (5, 6, 8, 9) are not spawned. world_status gives the
// instance type, template, time left, time used.
// The waves, bosses and doors: spawner.go, mobscript.go, commander.go. The
// vitality an instance costs: growth_role.go.

import (
	"encoding/binary"
	"log"
	"math"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

const (
	s2cInstCreateResult = 100
	s2cInstCreateNotify = 102
	s2cInstEnterResult  = 103
	s2cInstLeaveTime    = 104
	s2cInstFirstEnter   = 106
	s2cInstTimesData    = 110

	errInstNoTemplate = 0x176
	errInstState      = 0x177
	errInstLevel      = 0x178
	errInstTimes      = 0x179
	errInstItem       = 0x17b
	errInstVital      = 0x18a
	errInstNotUnique  = 0x17d
	errInstNoTeam     = 0x17e
	errInstNoInst     = 0x185
	errInstTowerTeam  = 0x1ad // the tower is not for a team
	errInstGrade      = 0x18b // premise instance grade
	errInstFightValue = 0x5f  // min_fight_value not met

	instTypeTower = 12
	instTypeMaze  = 14

	instKeyBase  = 30000 // world keys of instance copies (NPC ids keep 16 bits of the world)
	instKeySlots = 30000
	instIDBase   = 0x60000000 // instance ids given to ctrl and the client

	instStatusOpen    = 3
	instStatusFinish  = 4
	instStatusClosing = 5
	instStatusClosed  = 6

	instResultTimeout = 1
	instResultWin     = 2
	instResultFail    = 3
	instResultEmpty   = 4

	instClosingSecs = 20
	instNoEntrySecs = 60 // no one came in (the line switch failed): close
	instLeaveRetry  = 10 // InstanceLeave sent again when ctrl did not move the player
	instHandoffTTL  = 2 * time.Minute

	instLoginType = 10 // PlayerLogin type of an instance enter (ctrl: change line reason 10)

	roleBornPlace   = 9 // role_in_war of the markers
	roleRebornPlace = 6
	roleCommander   = 12
)

type instTempl struct {
	id, typ                    int32
	mapTid                     int32 // id_instance: the world (scene) of the instance
	minTeam, maxTeam           int32
	minLvl, maxLvl             int32
	itemID, itemNeed, itemCost int32
	lastSecs, winTid, ctrl     int32
	prepare                    int32 // battle.go
	commander                  int32 // commander.go
	bornTid, rebornTid         int32
	autoTask, firstTask        int32
	finishSecs                 int32
	forceDeadLeave             bool
	daily, shared              int32
	premise                    [2][2]int32 // {instance tid, grade}: one of them done that well (0x18b)
	conds                      [2][2]int32 // grade conditions {type, value} (instance_grade.go)
	awards                     [3]instAward
	first                      instAward   // first grade 3
	ratios                     [5]mobRatio // by member count - 1 (type 1), else [0]
	openType                   int32       // instance_time.go
	open                       []instOpenSlot
	difficulty                 int32
	vital                      int32             // vitality for the first enter (growth_role.go)
	minFight                   int32             // min_fight_value (platformJudge)
	levelMode, level           int32             // npc_level.go
	packs                      map[uint32]uint32 // the tower: monster package -> monster of this floor
	mode                       uint8             // ctrl: 0 = the members of a team go in without being asked
	resume                     bool              // back into it after a lost connection (instance_resume.go)
	needRobot                  bool              // robot_replacement @0x290: helper shadow bots in team dungeons
	land                       int32             // the map it belongs to (leaguewar.go: its owner has a bonus)
}

// mobRatio is what InstanceManager::InitWorld sets on the world for its
// monsters (World::GetMonsterDamageRatio, ...).
type mobRatio struct{ dmg, def, hp, bp float32 }

// instAward is one grade's reward (or the first grade 3 one).
type instAward struct {
	exp, money, bindCash int32
	repuID, repu         int32
	items                [3][2]int32
}

// instTemplOf reads DYNAMIC_INSTANCE_CONFIG tid the way InstanceTemplate's
// constructor does (record offsets; the schema names of the first fields are
// shifted).
func (s *Server) instTemplOf(tid int32) *instTempl {
	e := s.elements()
	if e == nil {
		return nil
	}
	r, err := e.Get(e.Schema.DataType("DYNAMIC_INSTANCE_CONFIG"), uint32(tid))
	if err != nil || r == nil || len(r.Raw) < 0x164 {
		return nil
	}
	g := func(off int) int32 { return int32(binary.LittleEndian.Uint32(r.Raw[off:])) }
	t := &instTempl{id: tid, mapTid: g(0x14), typ: g(0x8),
		forceDeadLeave: g(0x40) != 0, prepare: g(0x3c), lastSecs: g(0x44), winTid: g(0x48), ctrl: g(0x4c),
		bornTid: g(0x50), rebornTid: g(0x54), commander: g(0x58), autoTask: g(0x5c), firstTask: g(0x60), finishSecs: g(0x64),
		minTeam: g(0x6c), maxTeam: g(0x70), daily: g(0x74), shared: g(0x78),
		minLvl: int32(uint8(g(0x84))), maxLvl: int32(uint8(g(0x88))),
		itemID: g(0xa4), itemNeed: g(0xa8), itemCost: g(0xac), vital: g(0x8c), minFight: g(0x90)}
	if t.maxLvl == 0 {
		t.maxLvl = 200
	}
	if t.maxTeam == 0 {
		t.maxTeam = 5
	}
	for i := range t.ratios {
		t.ratios[i] = mobRatio{1, 1, 1, 1}
		if len(r.Raw) >= 0x1bc {
			f := func(off int) float32 { return math.Float32frombits(uint32(g(off + 4*i))) }
			t.ratios[i] = mobRatio{f(0x16c), f(0x180), f(0x194), f(0x1a8)}
		}
	}
	for i := 0; t.typ == instTypeTower && i < 5 && len(r.Raw) >= 0x2c0; i++ { // summon_monster
		if pack, mob := g(0x298+8*i), g(0x29c+8*i); pack != 0 && mob > 0 {
			if t.packs == nil {
				t.packs = map[uint32]uint32{}
			}
			t.packs[uint32(pack)] = uint32(mob)
		}
	}
	t.openType, t.open = instOpenTimes(len(r.Raw), g)
	t.difficulty, t.levelMode, t.level, t.land = g(0xc), g(0x10), g(0x1c), g(0x18)
	t.mode = uint8(g(0x68))
	t.resume = len(r.Raw) >= 0x16c && g(0x168) != 0
	t.needRobot = len(r.Raw) >= 0x294 && g(0x290) != 0
	for i := 0; i < 2; i++ {
		t.premise[i] = [2]int32{g(0x94 + 8*i), g(0x98 + 8*i)}
		t.conds[i] = [2]int32{g(0xb0 + 8*i), g(0xb4 + 8*i)}
	}
	for k := 0; k < 3; k++ {
		o := 0xc0 + 40*k
		a := &t.awards[k]
		a.exp, a.money, a.repuID, a.repu = g(o), g(o+4), g(o+8), g(o+12)
		for i := 0; i < 3; i++ {
			a.items[i] = [2]int32{g(o + 16 + 8*i), g(o + 20 + 8*i)}
		}
	}
	f := &t.first
	for i := 0; i < 3; i++ {
		f.items[i] = [2]int32{g(0x138 + 8*i), g(0x13c + 8*i)}
	}
	f.bindCash, f.money, f.exp, f.repuID, f.repu = g(0x150), g(0x154), g(0x158), g(0x15c), g(0x160)
	return t
}

// ---- state ----

type place struct {
	world   int32
	x, y, z float32
	dir     uint8
}

type instWorld struct {
	id      uint32
	key     int32
	t       *instTempl
	status  int
	result  int
	timeout int // seconds left in this status
	opened  time.Time
	noEntry int

	entered map[int64]bool        // who has been inside
	pending map[int64]place       // switching in: role -> where to come back
	players map[int64]*instPlayer // inside now
	dying   map[int64]int         // deaths inside
	damage  map[int64]int64       // battle_info: damage done to monsters while open
	graded  bool                  // the grade of the finish was given (instance_grade.go)

	// instance_team.go
	team      int64           // the team it was made for (0: a player alone)
	orig      map[int64]bool  // original players: only they may enter a team instance
	left      map[int64]bool  // gs 0x510: who left it by themselves
	empty     int             // seconds without players
	closeTold bool            // ctrl was told that the team's instance is closed
	last      map[int64]place // instance_resume.go: where the connection was lost
	mobDrops  []uint32        // maze.go: drop tables of the floor's monster
	ladder    *ladderFight    // ladder.go
	battle    *battleField    // battle.go
	camp      *campFight      // camp.go
	home      *homeWorld      // home_world.go
	stop      chan struct{}
}

type instPlayer struct {
	back     place
	kick     int   // seconds to the kick (-1 none)
	reason   int32 // instance_leave_time_notify reason
	resultOK bool  // the result was told
	closeOK  bool  // the closing was told
	leaving  int   // seconds since InstanceLeave went out (0 = not sent)
	first    bool  // first enter of the role (instance_first_enter)
	enterErr int32 // CheckFirstEnterCondition failed: told at get_all_data, then out
	told     bool
	noTeam   int    // seconds out of the instance's team (instance_team.go)
	teamKick int    // seconds to the kick for that (0 none)
	resumed  bool   // logged in into it: ctrl does not know the way back
	to       *place // home_world.go: where he goes from a home
}

type instHandoff struct {
	v  *roleData
	at time.Time
}

type instLimit struct {
	times  map[int32]int32
	order  []int32
	resets []int32 // {difficulty, times bought today} pairs
	mod    bool
}

type instState struct {
	mu      sync.Mutex
	byID    map[uint32]*instWorld
	byKey   map[int32]*instWorld
	in      map[int64]*instWorld // role -> instance it is in
	slot    int32
	serial  uint32
	handoff map[int64]instHandoff
	limits  map[int64]*instLimit
	notes   map[int64]instNote       // instances_via_gs: role -> instance of a team member's creation
	waits   map[int64]map[int32]bool // platform.go: role -> dungeons it registered for
	cleared map[int64]int64          // role -> daily begin when gogs cleared its limits (LastTimeDailyUpdate stays)
	grades  map[int64]*instGrades
}

type instNote struct {
	inst uint32
	tid  int32
	line int32
}

func (s *Server) instSt() *instState {
	s.instOnce.Do(func() {
		s.inst = &instState{byID: map[uint32]*instWorld{}, byKey: map[int32]*instWorld{}, in: map[int64]*instWorld{},
			handoff: map[int64]instHandoff{}, limits: map[int64]*instLimit{}, notes: map[int64]instNote{}, waits: map[int64]map[int32]bool{}, cleared: map[int64]int64{},
			grades: map[int64]*instGrades{}}
	})
	return s.inst
}

// instOfKey is the instance whose copy has world key w (nil for a normal world).
func (s *Server) instOfKey(w int32) *instWorld {
	if w < instKeyBase {
		return nil
	}
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.byKey[w]
}

// mapTid is the world tid of a world key: the client, quests and gs.conf
// know the instance maps by their tid.
func (s *Server) mapTid(w int32) int32 {
	if inst := s.instOfKey(w); inst != nil {
		return inst.t.mapTid
	}
	return w
}

// clientWorld turns the world tid a client sends into the world key.
func (s *Server) clientWorld(p *Player, w int32) int32 {
	cur := s.world.snap(p).WorldTid
	if inst := s.instOfKey(cur); inst != nil && inst.t.mapTid == w {
		return cur
	}
	return w
}

// savePlace is where the role is written to the DB: outside of an instance.
func (s *Server) savePlace(p *Player) place {
	v := s.world.snap(p)
	if s.instOfKey(v.WorldTid) != nil {
		st := s.instSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		if inst := st.in[p.RoleID]; inst != nil {
			if pl := inst.players[p.RoleID]; pl != nil {
				return pl.back
			}
		}
	}
	if p.mazeBack != nil && s.inMaze(v.WorldTid) { // chaosmaze.go
		return *p.mazeBack
	}
	return place{v.WorldTid, v.X, v.Y, v.Z, v.Dir}
}

func (s *Server) instLeave(roleID int64) {
	s.npcs.setSide(roleID, 0) // battle.go
	st := s.instSt()
	st.mu.Lock()
	delete(st.notes, roleID)
	inst := st.in[roleID]
	if inst != nil {
		if inst.battle != nil {
			inst.battle.chaosGone(roleID) // chaos.go
		}
		delete(inst.players, roleID)
		delete(st.in, roleID)
	}
	delete(st.limits, roleID)
	delete(st.grades, roleID)
	st.mu.Unlock()
	if inst != nil {
		s.instPlayerEvent(inst.key, roleID, 0, 0) // commander.go
		s.instTeamLeave(inst, roleID)             // instance_team.go
		if inst.home != nil {
			s.homeGone(inst, roleID)
		}
	}
}

// ---- C2S ----

func (s *Server) handleInstanceCmd(p *Player, name string, data []byte) bool {
	switch name {
	case "create_instance":
		if len(data) != 22 {
			s.invError(p)
			return true
		}
		if tid := int32(binary.LittleEndian.Uint32(data[2:])); tid == ladderInstTid {
			s.ladderChallenge(p, data) // ladder.go
		} else {
			s.requestCreateInstance(p, tid)
		}
	case "instance_enter_req":
		if len(data) != 6 {
			s.invError(p)
			return true
		}
		s.enterInstance(p, int32(binary.LittleEndian.Uint32(data[2:])))
	case "leave_instance":
		s.leaveInstance(p)
	case "get_battle_info":
		s.battleInfo(p)
	default:
		return false
	}
	return true
}

func (s *Server) instCreateResult(p *Player, code int32, tid int32) {
	s.invSend(p, newPkt(s2cInstCreateResult).i32(code).u32(uint32(tid)).i64(p.RoleID))
}

// personalType: instances made for one player whether in a team or not.
func (t *instTempl) personalType() bool {
	return t.typ == 0 || t.typ == 2 || t.typ == 3 || t.typ == instTypeTower || t.typ == instTypeMaze
}

// instCheck is InstanceTemplateManager::CheckPersonal (0 = may go in). enter:
// into an instance that is there already, the times and the item are then only
// checked by the first enter (instFirstEnter).
func (s *Server) instCheck(p *Player, t *instTempl, enter bool) int32 {
	return s.instCheckBatch(p, t, enter, 0)
}

// instCheckBatch: batch is what a player of a battlefield registers for.
func (s *Server) instCheckBatch(p *Player, t *instTempl, enter bool, batch int8) int32 {
	if s.isDead(p) {
		return errInstState
	}
	if lvl := int32(p.Level); lvl < t.minLvl || lvl > t.maxLvl {
		return errInstLevel
	}
	if t.premise[0][0] > 0 { // instance_grade.go
		ok := false
		for _, pr := range t.premise {
			if pr[0] > 0 && int32(s.instGradeOf(p, pr[0])) >= pr[1] {
				ok = true
				break
			}
		}
		if !ok {
			return errInstGrade
		}
	}
	if t.daily > 0 && !enter {
		lim := s.instLimitOf(p)
		st := s.instSt()
		st.mu.Lock()
		used := lim.get(t.id)
		st.mu.Unlock()
		if used >= t.daily {
			return errInstTimes
		}
	}
	if t.typ == instTypeBattle && !enter {
		return s.battleCheck(p, t, batch) // battle.go
	}
	if t.typ == instTypeTower && s.teamOf(p.RoleID) != 0 {
		return errInstTowerTeam
	}
	if t.itemID > 0 && t.itemNeed > 0 && !enter {
		b := s.bagOf(p)
		b.mu.Lock()
		n := b.itemCount(t.itemID)
		b.mu.Unlock()
		if n < int64(t.itemNeed) {
			return errInstItem
		}
	}
	if !s.towerTriesLeft(p, t) { // tower.go
		return errTowerTries
	}
	if t.vital > 0 && !enter && !s.vitalEnough(p, t.vital) {
		return errInstVital
	}
	return 0
}

// requestCreateInstance: C2S create_instance and TaskInterface::CreateInstance.
func (s *Server) requestCreateInstance(p *Player, tid int32) {
	if s.instOfKey(s.world.snap(p).WorldTid) != nil {
		s.count("instance.refused")
		s.instCreateResult(p, errInstNotUnique, tid)
		return
	}
	t := s.instTemplOf(tid)
	code := int32(errInstNoTemplate)
	if t != nil {
		if !t.personalType() && !(t.typ == 1 && t.minTeam == 1 && s.teamOf(p.RoleID) == 0) {
			s.createTeamInstance(p, t) // instance_team.go
			return
		}
		code = s.instCheck(p, t, false)
		if code == 0 && !t.isOpen(instNow()) {
			code = errInstClosedTime
		}
	}
	if code != 0 {
		s.count("instance.refused")
		s.instCreateResult(p, code, tid)
		return
	}
	if s.cfg.InstancesViaGS && t.typ != instTypeMaze { // gs wants the maze data with the request
		s.requestCreateViaGS(p, tid, 0, []*Player{p})
		return
	}
	s.hostInstance(p, t, 0, []*Player{p})
}

// ---- hosting ----

// hostInstance makes the copy and asks ctrl to move the players in: p alone
// (team 0) or the members of p's team, p first.
func (s *Server) hostInstance(p *Player, t *instTempl, team int64, members []*Player) {
	if s.npcs == nil || s.ctrl == nil {
		s.instCreateResult(p, -1, t.id)
		return
	}
	var mob uint32
	var drops []uint32
	if t.typ == instTypeMaze { // maze.go: not the cell the player chose
		if mob, drops = s.mazeInst(p, t.id); mob == 0 {
			s.count("instance.refused")
			s.instCreateResult(p, errInstNoTemplate, t.id)
			return
		}
	}
	inst := s.instMake(t, team, len(members), s.instLevel(t, members), mob, drops, func(inst *instWorld) {
		for _, m := range members {
			v := s.world.snap(m)
			inst.pending[m.RoleID] = place{v.WorldTid, v.X, v.Y, v.Z, v.Dir}
			inst.orig[m.RoleID] = true
		}
	})
	if inst == nil {
		s.instCreateResult(p, -1, t.id)
		return
	}
	log.Printf("gogs: role %d created instance %d (tid %d, map %d, key %d)", p.RoleID, inst.id, t.id, t.mapTid, inst.key)
	s.instTeamInfo(inst, teamInstOpen) // instance_team.go: OnCreate, before the members move
	s.instCreateResult(p, 0, t.id)
	for i, m := range members {
		if err := s.ctrl.send(uproto.TypeInstanceEnter, &uproto.InstanceEnter{Roleid: m.RoleID, TeamID: team, LineID: s.cfg.LineID,
			InstanceID: inst.id, TID: t.id}); err != nil {
			log.Printf("gogs: instance %d: InstanceEnter: %v", inst.id, err)
			if i == 0 {
				s.instClose(inst)
				return
			}
		}
	}
}

// instMake makes the copy of an instance for n players; fill sets who they are.
// nil: no room for another one.
func (s *Server) instMake(t *instTempl, team int64, n int, level int32, mob uint32, drops []uint32, fill func(*instWorld)) *instWorld {
	st := s.instSt()
	st.mu.Lock()
	key := st.freeKey()
	if key == 0 {
		st.mu.Unlock()
		return nil
	}
	st.serial++
	inst := &instWorld{id: instIDBase + st.serial, key: key, t: t, status: instStatusOpen,
		timeout: int(t.lastSecs), opened: time.Now(),
		entered: map[int64]bool{}, pending: map[int64]place{}, players: map[int64]*instPlayer{},
		dying: map[int64]int{}, damage: map[int64]int64{}, stop: make(chan struct{}),
		team: team, orig: map[int64]bool{}, left: map[int64]bool{}, last: map[int64]place{}, mobDrops: drops}
	fill(inst)
	st.byID[inst.id], st.byKey[key] = inst, inst
	st.mu.Unlock()

	members := int32(n)
	if t.typ == 1 {
		members = int32(min(max(n, 1), 5))
	}
	sys := s.npcs
	sys.mu.Lock()
	sys.insts[key] = &npcInstWorld{mapTid: t.mapTid, packs: t.packs, ctrl: t.ctrl, bornTid: t.bornTid, rebornTid: t.rebornTid,
		ratio: t.mobRatio(n), level: level, difficulty: t.difficulty, mazeMob: mob,
		commander: t.commander, members: members, needRobot: t.typ == 1 && t.needRobot, battle: inst.battle != nil}
	if inst.battle != nil {
		sys.insts[key].chaos = inst.battle.chaos != nil
		sys.insts[key].blood = inst.battle.blood != nil
		sys.insts[key].ratio, sys.insts[key].difficulty = mobRatio{1, 1, 1, 1}, 1
	}
	if inst.camp != nil || inst.home != nil {
		sys.insts[key].camp, sys.insts[key].home = inst.camp != nil, inst.home != nil
		sys.insts[key].ratio, sys.insts[key].difficulty = mobRatio{1, 1, 1, 1}, 1
	}
	w := sys.world(key) // InitWorld: spawn now, the born place comes from the markers
	entry := w.inst != nil && w.inst.hasEntry
	sys.mu.Unlock()
	if !entry {
		log.Printf("gogs: instance %d (map %d): no born place marker %d", t.id, t.mapTid, t.bornTid)
	}
	go s.instRun(inst)
	s.count("instance.created")
	return inst
}

// instMarker is InstanceWorldImpl::RecordBattleNPC for a spawn of an
// instance copy: true = a marker, not spawned. Caller holds n.mu.
func (n *npcSystem) instMarker(w *npcWorld, sa *spawnArea) bool {
	a, tid := sa.a, sa.a.Gens[0].TID
	if w.inst.ladder { // PLWorldImpl::RecordBattleNPC
		switch tid {
		case ladderEntryAtk:
			w.inst.entry, w.inst.entryDir, w.inst.hasEntry = a.Pos, sa.dir, true
		case ladderEntryDef:
			w.inst.foe, w.inst.foeDir, w.inst.hasFoe = a.Pos, sa.dir, true
		}
		return true
	}
	if a.Gens[0].NPCType != 1 && a.Gens[0].NPCType != 2 {
		return false
	}
	switch n.tmpl(tid, a.Gens[0].NPCType == 2).roleInWar {
	case roleBornPlace:
		if w.inst.chaos {
			w.inst.entry, w.inst.entryDir, w.inst.hasEntry = a.Pos, sa.dir, true
			w.inst.entries = append(w.inst.entries, place{0, a.Pos[0], a.Pos[1], a.Pos[2], sa.dir})
		} else if (w.inst.battle || w.inst.camp) && int32(tid) == w.inst.rebornTid {
			w.inst.foe, w.inst.foeDir, w.inst.hasFoe = a.Pos, sa.dir, true
		} else if int32(tid) == w.inst.bornTid || w.inst.home {
			w.inst.entry, w.inst.entryDir, w.inst.hasEntry = a.Pos, sa.dir, true
			w.inst.entries = append(w.inst.entries, place{0, a.Pos[0], a.Pos[1], a.Pos[2], sa.dir})
		}
		return true
	case roleRebornPlace:
		if int32(tid) == w.inst.rebornTid {
			// the first one is in use, the others when their controller goes on
			rp := rebornPos{pos: a.Pos, on: len(w.inst.reborn) == 0}
			if sa.ctrl != nil {
				rp.cid = sa.ctrl.c.CID
			}
			w.inst.reborn = append(w.inst.reborn, rp)
			if w.inst.blood { // the place of the defenders
				w.inst.foe, w.inst.foeDir, w.inst.hasFoe = a.Pos, sa.dir, true
			}
		}
		return true
	case 5, 8:
		return !w.inst.camp
	case 1: // CampWorldImpl::RecordBattleNPC
		return w.inst.camp
	}
	return false
}

// instEntry is the born place of an instance copy.
func (s *Server) instEntry(inst *instWorld) (float32, float32, float32, uint8) {
	n := s.npcs
	n.mu.Lock()
	iw := n.insts[inst.key]
	n.mu.Unlock()
	if iw != nil && iw.hasEntry {
		return iw.entry[0], iw.entry[1], iw.entry[2], iw.entryDir
	}
	if s.trans != nil {
		if tp, ok := gamedata.FindTransPoint(s.trans.points, inst.t.mapTid, 0); ok {
			return tp.X, tp.Y, tp.Z, 0
		}
	}
	return 0, 0, 0, 0
}

// instRebornPos is InstanceWorldImpl::GetRebornPos: the nearest revive marker in use.
func (s *Server) instRebornPos(key int32, x, z float32) (float32, float32, float32, bool) {
	n := s.npcs
	if n == nil {
		return 0, 0, 0, false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	iw := n.insts[key]
	if iw == nil {
		return 0, 0, 0, false
	}
	best, bd := -1, float32(math.MaxFloat32)
	for i, rp := range iw.reborn {
		r := rp.pos
		if !rp.on {
			continue
		}
		if d := (r[0]-x)*(r[0]-x) + (r[2]-z)*(r[2]-z); d < bd {
			best, bd = i, d
		}
	}
	if best >= 0 {
		r := iw.reborn[best].pos
		return r[0], r[1], r[2], true
	}
	if iw.hasEntry {
		return iw.entry[0], iw.entry[1], iw.entry[2], true
	}
	return 0, 0, 0, false
}

// instLogin places a role logging in with an instance as its world (login
// type 10). ok false: no such instance any more, the caller uses the DB place.
func (s *Server) instLogin(p *Player, instID uint32, loginType uint8, team int64) bool {
	resume := instResumeLogin(loginType) // instance_resume.go
	st := s.instSt()
	st.mu.Lock()
	inst := st.byID[instID]
	if inst == nil || inst.status >= instStatusClosing || (inst.ladder != nil && inst.ladder.attacker != p.RoleID) || (inst.battle != nil && (loginType != inst.battle.loginType() && !(resume && inst.battle.blood != nil) || inst.battle.players[p.RoleID] == nil)) || (resume && !inst.mayResume(p.RoleID, team)) || (inst.camp != nil) != (loginType == loginCamp) || (inst.home != nil) != (loginType == loginHome) || (inst.home != nil && inst.home.status >= homeAsked) {
		st.mu.Unlock()
		return false
	}
	back, ok := inst.pending[p.RoleID]
	delete(inst.pending, p.RoleID)
	if !ok {
		d := &p.info.Detail
		back = place{d.WorldTid, d.Posx, d.Posy, d.Posz, d.Dir}
	}
	pl := &instPlayer{back: back, kick: -1, first: !inst.entered[p.RoleID], resumed: resume}
	at, hasAt := inst.last[p.RoleID]
	delete(inst.last, p.RoleID)
	inst.players[p.RoleID] = pl
	if pl.enterErr = inst.teamEnterErr(p.RoleID); pl.enterErr != 0 { // instance_team.go
		pl.first = false
	} else {
		inst.entered[p.RoleID] = true
	}
	if _, ok := inst.damage[p.RoleID]; !ok && pl.enterErr == 0 {
		inst.damage[p.RoleID] = 0
	}
	st.in[p.RoleID] = inst
	st.mu.Unlock()
	p.WorldTid = inst.key
	p.X, p.Y, p.Z, p.Dir = s.instEntry(inst)
	if resume && hasAt {
		p.X, p.Y, p.Z, p.Dir = at.x, at.y, at.z, at.dir
	}
	if inst.ladder != nil { // ladder.go: none of what follows, full HP
		p.info.Detail.Hp, p.info.Detail.Mp = 0, 0
		return true
	}
	if inst.battle != nil {
		s.battleLogin(p, inst)
		return true
	}
	if inst.camp != nil {
		s.campLogin(p, inst)
		return true
	}
	if inst.home != nil {
		s.homeLogin(p, inst)
		return true
	}
	if pl.first {
		code := s.instFirstEnter(p, inst)
		st.mu.Lock()
		pl.enterErr = code
		st.mu.Unlock()
	}
	s.instTeamEnter(inst, p.RoleID) // instance_team.go
	if inst.t.typ == instTypeMaze {
		s.mazeEnter(p)
	}
	return true
}

// instFirstEnter is InstancePlayerImpl::OnEnterFirstTime, and the vitality
// PlayerEnterWorld takes after it.
func (s *Server) instFirstEnter(p *Player, inst *instWorld) int32 {
	t := inst.t
	lim := s.instLimitOf(p)
	st := s.instSt()
	st.mu.Lock()
	used := lim.get(t.id)
	st.mu.Unlock()
	if t.daily > 0 && used >= t.daily {
		return errInstTimes
	}
	if t.itemID > 0 && t.itemNeed > 0 {
		b := s.bagOf(p)
		b.mu.Lock()
		n := b.itemCount(t.itemID)
		b.mu.Unlock()
		if n < int64(t.itemNeed) {
			return errInstItem
		}
	}
	if t.daily > 0 {
		st.mu.Lock()
		lim.inc(t.id)
		if t.shared > 0 {
			lim.inc(t.shared)
		}
		st.mu.Unlock()
	}
	if t.itemID > 0 && t.itemCost > 0 {
		s.takeItem(p, t.itemID, int64(t.itemCost), dropTypeUse, int64(t.id))
	}
	if t.firstTask != 0 || t.autoTask != 0 {
		go s.instGiveTasks(p, t.firstTask, t.autoTask)
	}
	s.vitalSpend(p, t.vital)
	s.towerTry(p, t) // tower.go
	s.count("instance.first_enter")
	return 0
}

// instGiveTasks: task_on_first_enter and auto_task (OnTaskCheckAndDeliver)
// once the quests of the role are loaded.
func (s *Server) instGiveTasks(p *Player, tasks ...int32) {
	for i := 0; i < 200; i++ {
		ts := s.taskSt()
		ts.mu.Lock()
		tr := ts.roles[p.RoleID]
		loaded := tr != nil && tr.status == 1
		ts.mu.Unlock()
		if loaded {
			break
		}
		if i > 0 && s.world.Get(p.RoleID) != p {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, t := range tasks {
		if t != 0 {
			s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(uint32(t)).i64(0).b, 0, 0, 0, 0, 0, 0)
		}
	}
}

// instAllData is the data of the instances for get_all_data.
func (s *Server) instAllData(p *Player) {
	s.instSendTimes(p, nil)
	s.instSendGrades(p, nil) // instance_grade.go
}

// instEnter is the part of PlayerImpl::PlayerEnterWorld about instances: the
// visits of the day and the grades, then the first enter. The client asks for
// get_all_data once after the login, not in every world, so a visit it has
// just made can only come from here.
func (s *Server) instEnter(p *Player) {
	s.instAllData(p)
	st := s.instSt()
	st.mu.Lock()
	inst := st.in[p.RoleID]
	if inst != nil && inst.home != nil {
		st.mu.Unlock()
		s.homeEnter(p, inst) // home_world.go
		return
	}
	if inst != nil && (inst.ladder != nil || inst.camp != nil) {
		inst = nil
	}
	var pl *instPlayer
	var tell, first bool
	var code int32
	if inst != nil {
		pl = inst.players[p.RoleID]
		tell = pl != nil && !pl.told
		if tell {
			pl.told = true
			first, code = pl.first, pl.enterErr
			if code != 0 {
				pl.kick = 1 // gs: out on the next heartbeat
			}
		}
	}
	st.mu.Unlock()
	if !tell {
		return
	}
	if inst.battle != nil && code == 0 {
		s.instPlayerEvent(inst.key, p.RoleID, 1, 0)
		return
	}
	if code != 0 {
		s.invSend(p, newPkt(s2cInstEnterResult).i32(code).u32(uint32(inst.t.id)))
		return
	}
	if first && inst.t.daily > 0 {
		ids := []int32{inst.t.id}
		if inst.t.shared > 0 {
			ids = append(ids, inst.t.shared)
		}
		s.instSendTimes(p, ids)
	}
	s.invSend(p, newPkt(s2cInstFirstEnter).u32(inst.id).u8(uint8(b2i(first))))
	s.instPlayerEvent(inst.key, p.RoleID, 1, 0) // commander.go
}

// instWorldStatus is world_status for an instance world: gs.conf type of the
// instance map, template, seconds left, seconds used, deaths.
func (s *Server) instWorldStatus(p *Player, key int32) (map[string]any, bool) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	inst := st.byKey[key]
	if inst == nil {
		return nil, false
	}
	if inst.ladder != nil {
		return map[string]any{"worldType": ladderWorldType, "param1": ladderInstTid, "param2": 0, "param3": 0, "param4": 0}, true
	}
	if inst.home != nil {
		return map[string]any{"worldType": homeWorldType, "param1": inst.t.id, "param2": 0, "param3": 0, "param4": 0}, true
	}
	typ := worldTypeGeneral
	if s.trans != nil {
		if t := s.trans.types[inst.t.mapTid]; t != 0 {
			typ = t
		}
	}
	left := 0
	if inst.camp != nil {
		typ = campWorldType
	} else if f := inst.battle; f != nil {
		if typ = battleWorldType; f.arena {
			typ, left = arenaWorldType, f.arenaLeft(inst.t)
		} else if f.chaos != nil {
			typ, left = chaosWorldType, f.arenaLeft(inst.t)
		} else if f.birth != nil {
			typ, left = birthWorldType, f.arenaLeft(inst.t)
		} else if f.blood != nil {
			typ, left = bloodWorldType, f.blood.left
		} else if f.status == battleOpen {
			left = f.timeout
		}
	} else if inst.status == instStatusOpen {
		left = inst.timeout
	}
	return map[string]any{"worldType": typ, "param1": inst.t.id, "param2": left,
		"param3": int64(time.Since(inst.opened) / time.Second), "param4": int64(inst.dying[p.RoleID])}, true
}

// ---- the instance heartbeat ----

func (s *Server) instRun(inst *instWorld) {
	tk := time.NewTicker(time.Second)
	defer tk.Stop()
	for {
		select {
		case <-inst.stop:
			return
		case <-tk.C:
			if inst.ladder != nil {
				s.ladderTick(inst) // ladder.go
			} else if inst.battle != nil && inst.battle.blood != nil {
				s.bloodTick(inst)
			} else if inst.battle != nil {
				s.battleTick(inst)
			} else if inst.camp != nil {
				s.campTick(inst)
			} else if inst.home != nil {
				s.homeTick(inst)
			} else {
				s.instTick(inst)
			}
		}
	}
}

type instOut struct {
	p      *Player
	kick   bool
	notify bool
	count  int32
	reason int32
}

// instTick is InstanceWorldImpl::RunTick and the players' instance heartbeat.
func (s *Server) instTick(inst *instWorld) {
	teams := s.instTeams(inst) // instance_team.go
	st := s.instSt()
	st.mu.Lock()
	switch inst.status {
	case instStatusOpen:
		if inst.t.lastSecs > 0 {
			inst.timeout--
			if inst.timeout <= 0 {
				inst.result = instResultTimeout
				inst.finish()
			}
		}
	case instStatusFinish:
		inst.timeout--
		if inst.timeout <= 0 {
			inst.readyClose()
		}
	case instStatusClosing:
		inst.timeout--
	}
	// empty: the instance closes some time after those who entered are gone
	if len(inst.players) > 0 {
		inst.empty = 0
	}
	if inst.t.typ == 1 && inst.status <= instStatusFinish && len(inst.players) == 0 && len(inst.entered) > 0 {
		inst.typ1Empty(time.Since(inst.opened)) // instance_team.go
	} else if inst.status <= instStatusFinish && len(inst.players) == 0 {
		switch {
		case len(inst.entered) > 0 && len(inst.pending) == 0:
			inst.personalEmpty() // instance_resume.go
		case len(inst.entered) == 0:
			inst.noEntry++
			if inst.noEntry >= instNoEntrySecs {
				inst.readyClose()
				inst.timeout = 0
			}
		}
	}
	var out []instOut
	for role, pl := range inst.players {
		o := instOut{reason: pl.reason}
		switch {
		case inst.team != 0 && pl.leaving == 0 && pl.teamBeat(teams[role] == inst.team, &o): // instance_team.go
		case pl.leaving > 0:
			pl.leaving++
			if pl.leaving > instLeaveRetry {
				pl.leaving = 0
				o.kick = true
			}
		case (inst.result == instResultWin || inst.result == instResultFail) && !pl.resultOK:
			pl.resultOK = true
			pl.reason = int32(inst.result)
			pl.kick = int(inst.t.finishSecs)
			if inst.timeout-5 < pl.kick {
				pl.kick = inst.timeout - 5
			}
			if pl.kick > 0 {
				o.notify, o.count = true, int32(pl.kick)
			} else {
				o.kick, pl.kick = true, -1
			}
			o.reason = pl.reason
		case inst.status == instStatusClosing && !pl.closeOK:
			pl.closeOK = true
			pl.kick, pl.reason = 5, instResultEmpty
			o.notify, o.count, o.reason = true, 5, pl.reason
		case pl.kick > 0:
			pl.kick--
			if pl.kick == 0 {
				o.kick, pl.kick = true, -1
			}
		}
		if inst.status == instStatusClosing && inst.timeout <= 10 && pl.leaving == 0 {
			o.kick = true // gs: MSG 0x61 to everybody left inside
		}
		if o.kick {
			pl.leaving = 1
		}
		if o.kick || o.notify {
			if p := s.world.Get(role); p != nil {
				o.p = p
				out = append(out, o)
			}
		}
	}
	closeNow := inst.status == instStatusClosing && inst.timeout <= 0 && len(inst.players) == 0
	if inst.status == instStatusClosing && inst.timeout <= -instLeaveRetry {
		closeNow = true // ctrl did not take them out: close anyway
	}
	tellClosed := inst.status == instStatusClosing && !inst.closeTold
	if tellClosed {
		inst.closeTold = true
	}
	gradeNow := inst.status == instStatusFinish && !inst.graded
	if gradeNow {
		inst.graded = true
	}
	st.mu.Unlock()
	if tellClosed {
		s.instTeamInfo(inst, teamInstClosed) // OnReadyClose
	}
	if gradeNow {
		s.instGrade(inst) // instance_grade.go: CalculateGrade at SetFinish
	}
	for _, o := range out {
		if o.notify {
			s.invSend(o.p, newPkt(s2cInstLeaveTime).i32(o.count).i32(o.reason))
		}
		if o.kick {
			s.instKickout(o.p, inst, o.reason)
		}
	}
	if closeNow {
		s.instClose(inst)
	}
}

// finish is InstanceWorldImpl::SetFinish (grade not done). Caller holds st.mu.
func (inst *instWorld) finish() {
	if inst.result != instResultWin {
		inst.result = instResultFail // gs SetFinish: anything but a win is 3
	}
	inst.status = instStatusFinish
	inst.timeout = 5
	if inst.t.finishSecs > 0 {
		inst.timeout = int(inst.t.finishSecs) + 5
	}
	log.Printf("gogs: instance %d (tid %d) finished, result %d", inst.id, inst.t.id, inst.result)
}

// readyClose is SetReadyClose. Caller holds st.mu.
func (inst *instWorld) readyClose() {
	if inst.status >= instStatusClosing {
		return
	}
	inst.status, inst.timeout = instStatusClosing, instClosingSecs
}

// instKickout is InstancePlayerImpl::KickoutInstance.
func (s *Server) instKickout(p *Player, inst *instWorld, reason int32) {
	s.instRaise(p)
	s.invSend(p, newPkt(s2cInstLeaveTime).i32(0).i32(reason))
	if s.ctrl != nil {
		m := &uproto.InstanceLeave{Roleid: p.RoleID, LineID: s.cfg.LineID, InstanceID: inst.id}
		s.instWayBack(p.RoleID, inst, m) // instance_resume.go
		_ = s.ctrl.send(uproto.TypeInstanceLeave, m)
	}
	s.count("instance.leave")
}

// instRaise brings a dead player back to life before he leaves the copy. The
// client keeps its own hero through the way out: he would come to the world
// alive, but still lie there, and only player_revival makes him stand up.
func (s *Server) instRaise(p *Player) {
	if s.combat == nil || !s.isDead(p) {
		return
	}
	ratio := s.combat.freeHP
	if s.battleFatal(p.RoleID) || s.battleDecided(p.RoleID) {
		ratio = 1
	}
	v := s.world.snap(p)
	s.reviveAt(p, v.X, v.Y, v.Z, ratio, 1)
	s.count("instance.raised")
}

// leaveInstance: C2S leave_instance (InstancePlayerImpl::PlayerLeaveInstance).
func (s *Server) leaveInstance(p *Player) {
	st := s.instSt()
	st.mu.Lock()
	inst := st.in[p.RoleID]
	if inst != nil && (inst.ladder != nil || inst.battle != nil && (inst.battle.arena || inst.battle.chaos != nil)) { // pvpladder_leave; arena.go, chaos.go: to the end
		inst = nil
	}
	if inst != nil && inst.home != nil {
		st.mu.Unlock()
		s.homeOut(p, inst, nil, false)
		return
	}
	var reason int32
	if inst != nil {
		if pl := inst.players[p.RoleID]; pl != nil {
			pl.leaving, reason = 1, pl.reason
			if inst.orig[p.RoleID] {
				inst.left[p.RoleID] = true // InsertInitativeLeavePlayer
			}
		}
	}
	st.mu.Unlock()
	if inst != nil {
		s.mazeLost(p) // maze.go
		s.instKickout(p, inst, reason)
	}
}

// instLeaveTo leaves the instance to a specific world and position (quest teleport).
func (s *Server) instLeaveTo(p *Player, inst *instWorld, world int32, x, y, z float32) {
	st := s.instSt()
	st.mu.Lock()
	if st.in[p.RoleID] != inst {
		st.mu.Unlock()
		return
	}
	if pl := inst.players[p.RoleID]; pl != nil {
		pl.leaving = 1
		if inst.orig[p.RoleID] {
			inst.left[p.RoleID] = true
		}
	}
	st.mu.Unlock()
	s.instRaise(p)
	log.Printf("gogs: role %d quest teleport leaving instance %d -> world %d (%.1f, %.1f, %.1f)", p.RoleID, inst.id, world, x, y, z)
	s.count("task.transport")
	if s.ctrl != nil {
		_ = s.ctrl.send(uproto.TypeInstanceLeave, &uproto.InstanceLeave{
			Roleid: p.RoleID, LineID: s.cfg.LineID, InstanceID: inst.id,
			TargetLineID: s.cfg.LineID, WorldTid: world, Posx: x, Posy: y, Posz: z,
		})
	}
}

// instClose is SetClose / FreeInstance: the copy and its NPCs go away.
func (s *Server) instClose(inst *instWorld) {
	st := s.instSt()
	st.mu.Lock()
	if inst.status == instStatusClosed {
		st.mu.Unlock()
		return
	}
	inst.status = instStatusClosed
	tellClosed := !inst.closeTold
	inst.closeTold = true
	close(inst.stop)
	delete(st.byID, inst.id)
	delete(st.byKey, inst.key)
	for role, in := range st.in {
		if in == inst {
			delete(st.in, role)
		}
	}
	st.mu.Unlock()
	if tellClosed {
		s.instTeamInfo(inst, teamInstClosed)
	}
	if s.ctrl != nil { // nobody is sent back into it
		_ = s.ctrl.send(uproto.TypeInstanceDestroy, &uproto.InstanceDestroy{LineID: s.cfg.LineID, InstanceID: inst.id})
	}
	var ids []int64
	if n := s.npcs; n != nil {
		n.mu.Lock()
		if w := n.worlds[inst.key]; w != nil {
			for id := range w.npcs {
				ids = append(ids, id)
			}
			for _, seen := range n.seen {
				for _, id := range ids {
					delete(seen, id)
				}
			}
		}
		delete(n.worlds, inst.key)
		if n.ext != nil { // the next copy with this key starts anew
			delete(n.ext.scene, inst.key)
			n.act(func(s *Server) {
				if s.combat != nil && s.combat.link.up() {
					s.combat.link.send(0x1D, (&skillW{}).i32(inst.key).i32(0).i32(0))
				}
			})
			for _, id := range ids {
				delete(n.ext.states, id)
			}
		}
		delete(n.insts, inst.key)
		n.mu.Unlock()
	}
	s.mineWorldGone(inst.key) // mine.go
	s.npcFlush()
	if s.combat != nil {
		for _, id := range ids {
			s.combat.remove(id)
		}
		s.combat.forgetWorldMap(inst.key)
	}
	log.Printf("gogs: instance %d (tid %d) closed, result %d", inst.id, inst.t.id, inst.result)
	s.count("instance.closed")
}

// instNPCDied: an NPC of an instance copy died (InstanceWorldImpl::OnNPCDeath,
// MSG 0x2f: the win monster while open wins).
func (s *Server) instNPCDied(world int32, tid uint32) {
	if world < instKeyBase {
		return
	}
	s.ladderDied(world, false) // ladder.go
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	inst := st.byKey[world]
	if inst == nil || inst.battle != nil || inst.status != instStatusOpen || inst.t.winTid == 0 || uint32(inst.t.winTid) != tid {
		return
	}
	inst.result = instResultWin
	inst.finish()
}

// instPlayerDied is InstanceWorldImpl::OnPlayerDeath.
func (s *Server) instPlayerDied(p *Player) {
	s.ladderDied(s.world.snap(p).WorldTid, true) // ladder.go
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	inst := st.in[p.RoleID]
	if inst == nil {
		return
	}
	inst.dying[p.RoleID]++
	if inst.t.forceDeadLeave && inst.status == instStatusOpen {
		inst.result = instResultFail
		inst.finish()
	}
}

// instNoRevive: IsTowerInstance or IsApocalypseInstance (PlayerImpl::OnDeath).
func (s *Server) instNoRevive(role int64) bool {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	inst := st.in[role]
	return inst != nil && (inst.t.typ == instTypeTower || inst.t.typ == instTypeMaze || inst.ladder != nil)
}

// ---- line switch into the same line ----

// instStashHandoff keeps the current role for the login that follows a line
// switch to this line (instance in and out): no DB round trip.
func (s *Server) instStashHandoff(p *Player) {
	v := s.roleValue(p, true)
	v.Detail.UpdateTime = int32(time.Now().Unix()) // as saved: the time away is counted from it
	st := s.instSt()
	st.mu.Lock()
	st.handoff[p.RoleID] = instHandoff{v: &v, at: time.Now()}
	st.mu.Unlock()
}

func (s *Server) instTakeHandoff(roleID int64) *roleData {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	h, ok := st.handoff[roleID]
	delete(st.handoff, roleID)
	if !ok || time.Since(h.at) > instHandoffTTL {
		return nil
	}
	return h.v
}

// ---- instance_limit_data ----

// parseInstLimit is instance_limit_data::Init: i32 1, i32 n, n x {tid, times},
// i32 m, m x {difficulty, times}, little-endian as raw_wrapper has it. (Until
// 2026-12-22 gogs wrote it big-endian, which the C++ lines ignored.)
func parseInstLimit(b []byte) *instLimit {
	l := &instLimit{times: map[int32]int32{}}
	r := &leReader{b: b}
	if len(b) < 12 || r.i32() != 1 {
		return l
	}
	n := r.i32()
	for i := int32(0); i < n && !r.bad; i++ {
		tid, c := r.i32(), r.i32()
		if !r.bad {
			l.times[tid] = c
			l.order = append(l.order, tid)
		}
	}
	m := r.i32()
	for i := int32(0); i < m && !r.bad; i++ {
		diff, c := r.i32(), r.i32()
		if !r.bad {
			l.resets = append(l.resets, diff, c)
		}
	}
	return l
}

func (l *instLimit) bytes() []byte {
	w := &pktW{}
	w.i32(1).i32(int32(len(l.order)))
	for _, tid := range l.order {
		w.i32(tid).i32(l.times[tid])
	}
	w.i32(int32(len(l.resets) / 2))
	for _, v := range l.resets {
		w.i32(v)
	}
	return w.b
}

func (l *instLimit) get(tid int32) int32 { return l.times[tid] }

func (l *instLimit) inc(tid int32) {
	if _, ok := l.times[tid]; !ok {
		l.order = append(l.order, tid)
	}
	l.times[tid]++
	l.mod = true
}

// instLimitOf: the role's instance_limit_data; a new day (05:00, the
// gs daily update by LastTimeDailyUpdate) starts it empty.
func (s *Server) instLimitOf(p *Player) *instLimit {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if l := st.limits[p.RoleID]; l != nil {
		return l
	}
	l := &instLimit{times: map[int32]int32{}}
	if p.info != nil {
		// gogs does not move LastTimeDailyUpdate (the C++ gs runs its whole
		// daily update by it), so a clearing is remembered here: the saved
		// data is today's after that.
		d := &p.info.Detail
		today := dailyBegin(time.Now())
		if dailyBegin(time.Unix(int64(d.LastTimeDailyUpdate), 0)).Equal(today) || st.cleared[p.RoleID] == today.Unix() {
			l = parseInstLimit(d.InstanceLimitData)
		} else if !p.left() {
			st.cleared[p.RoleID] = today.Unix()
			l.mod = len(d.InstanceLimitData) > 0 // cleared as OnDailyUpdate does
		}
	}
	if !p.left() {
		st.limits[p.RoleID] = l
	}
	return l
}

// resetTimes is GetResetTimes: entries bought today for a difficulty (shop.go).
func (l *instLimit) resetTimes(diff int32) int32 {
	for i := 0; i+1 < len(l.resets); i += 2 {
		if l.resets[i] == diff {
			return l.resets[i+1]
		}
	}
	return 0
}

// addReset is IncreaseResetTimes.
func (l *instLimit) addReset(diff int32) {
	l.mod = true
	for i := 0; i+1 < len(l.resets); i += 2 {
		if l.resets[i] == diff {
			l.resets[i+1]++
			return
		}
	}
	l.resets = append(l.resets, diff, 1)
}

// instTake adds the visits growthhost counted (instance_wipeout).
func (s *Server) instTake(p *Player, before, after []byte) {
	x, y := parseInstLimit(before), parseInstLimit(after)
	l := s.instLimitOf(p)
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, tid := range y.order {
		for n := x.times[tid]; n < y.times[tid]; n++ {
			l.inc(tid)
		}
	}
}

// instNewDay is instance_limit_data::OnDailyUpdate for a player who is here.
func (s *Server) instNewDay(p *Player, day time.Time) {
	l := s.instLimitOf(p)
	st := s.instSt()
	st.mu.Lock()
	tids := append([]int32{}, l.order...)
	var diffs []int32
	for i := 0; i+1 < len(l.resets); i += 2 {
		diffs = append(diffs, l.resets[i])
	}
	l.mod = l.mod || len(tids)+len(diffs) > 0
	l.times, l.order, l.resets = map[int32]int32{}, nil, nil
	st.cleared[p.RoleID] = day.Unix()
	st.mu.Unlock()
	if len(tids)+len(diffs) > 0 {
		s.instSendTimes(p, tids, diffs...) // all of them, now 0
	}
}

// instSendTimes is instance_limit_data::SendClientData: all (tids nil) or the
// changed ones, with the difficulties whose bought entries changed.
func (s *Server) instSendTimes(p *Player, tids []int32, diffs ...int32) {
	l := s.instLimitOf(p)
	st := s.instSt()
	st.mu.Lock()
	all := tids == nil
	if all {
		tids = append([]int32(nil), l.order...)
	}
	if all {
		for i := 0; i+1 < len(l.resets); i += 2 {
			diffs = append(diffs, l.resets[i])
		}
	}
	w := newPkt(s2cInstTimesData).u16(uint16(len(tids))).u16(uint16(len(diffs)))
	for _, tid := range tids {
		w.u32(uint32(tid)).u16(uint16(l.times[tid]))
	}
	for _, d := range diffs {
		w.u8(uint8(d)).u16(uint16(l.resetTimes(d)))
	}
	st.mu.Unlock()
	s.invSend(p, w)
}

// instSave puts the changed instance_limit_data into the PutRole value.
func (s *Server) instSave(p *Player, v *roleData) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if l := st.limits[p.RoleID]; l != nil && l.mod {
		v.Detail.InstanceLimitData = l.bytes()
	}
	if g := st.grades[p.RoleID]; g != nil && g.mod {
		v.Detail.InstanceGradesData = g.bytes()
	}
}

// ---- instances_via_gs: the C++ gs lines host them ----

// requestCreateViaGS sends InstanceCreateRequest to ctrl: a gs line that
// registered InstanceServerRegister hosts the instance, ctrl moves the
// player there and back.
func (s *Server) requestCreateViaGS(p *Player, tid int32, team int64, members []*Player) {
	if s.ctrl == nil {
		s.instCreateResult(p, -1, tid)
		return
	}
	req := &uproto.InstanceCreateRequest{
		PlatformType: -1, WorldType: 2, TID: tid, Roleid: p.RoleID, TeamID: team,
	}
	for _, m := range members {
		req.RoleList = append(req.RoleList, uproto.InstanceRoleInfo{Roleid: m.RoleID, Level: m.Level, Prof: m.Prof})
	}
	if err := s.ctrl.send(uproto.TypeInstanceCreateRequest, req); err != nil {
		log.Printf("gogs: role %d create instance %d: %v", p.RoleID, tid, err)
		s.instCreateResult(p, -1, tid)
		return
	}
	s.count("instance.create_sent")
}

// onInstanceCreateRe is InstanceCreate_Re from ctrl (gs instance_create_notify).
func (s *Server) onInstanceCreateRe(m *uproto.InstanceCreateRe) {
	who := m.NotifierID
	if who == 0 {
		who = m.CreatorID
	}
	p := s.world.Get(who)
	if p == nil {
		return
	}
	if who == m.CreatorID {
		s.count("instance.created_via_gs")
		s.instCreateResult(p, m.Retcode, m.TID)
		return
	}
	if m.Retcode != 0 || m.InstanceID == 0 {
		return
	}
	st := s.instSt()
	st.mu.Lock()
	st.notes[who] = instNote{inst: m.InstanceID, tid: m.TID, line: m.LineID}
	st.mu.Unlock()
	s.invSend(p, newPkt(s2cInstCreateNotify).i64(m.CreatorID).u32(uint32(m.TID)))
}

// enterInstance is InstanceManager::EnterInstance: the instance of the
// player's team (TeamInstanceInfo, team.go), or the one a member was told
// about by InstanceCreate_Re.
func (s *Server) enterInstance(p *Player, tid int32) {
	st := s.instSt()
	st.mu.Lock()
	n := st.notes[p.RoleID]
	st.mu.Unlock()
	if ti := s.teamInstOf(s.teamOf(p.RoleID)); ti.id != 0 {
		n = instNote{inst: ti.id, tid: tid, line: ti.line}
	}
	fail := func(code int32) {
		s.count("instance.enter_refused")
		s.invSend(p, newPkt(s2cInstEnterResult).i32(code).u32(uint32(tid)))
	}
	if s.instOfKey(s.world.snap(p).WorldTid) != nil {
		fail(errInstInside)
		return
	}
	if n.inst == 0 {
		fail(errInstNoInst)
		return
	}
	t := s.instTemplOf(tid)
	if t == nil {
		fail(errInstNoTemplate)
		return
	}
	if t.personalType() {
		fail(errInstNoTemplate)
		return
	}
	if code := s.instCheck(p, t, true); code != 0 {
		fail(code)
		return
	}
	if s.ctrl == nil {
		fail(-1)
		return
	}
	_ = s.ctrl.send(uproto.TypeInstanceEnter, &uproto.InstanceEnter{
		Roleid: p.RoleID, InstanceID: n.inst, TID: tid, LineID: n.line,
	})
	s.count("instance.enter_sent")
}

func (s *Server) onInstanceEnterRe(m *uproto.InstanceEnterRe) {
	if p := s.world.Get(m.Roleid); p != nil {
		s.invSend(p, newPkt(s2cInstEnterResult).i32(m.Retcode).u32(uint32(m.TID)))
	}
}

// onInstanceCtrl decodes the instance messages of ctrl (server.go).
func (s *Server) onInstanceCtrl(typeID uint32, payload []byte) bool {
	switch typeID {
	case uproto.TypeInstanceCreateRe:
		var m uproto.InstanceCreateRe
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.count("ctrl.InstanceCreate_Re")
			go s.onInstanceCreateRe(&m)
		}
	case uproto.TypeInstanceEnterRe:
		var m uproto.InstanceEnterRe
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.count("ctrl.InstanceEnter_Re")
			go s.onInstanceEnterRe(&m)
		}
	default:
		return false
	}
	return true
}
