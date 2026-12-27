package gogs

// mine.go: mines (gather points) and gathering, quests stage 4 (2026-12-17).
//
// gs facts used here:
//   - World::InitObjGen -> ObjGenMan::Load: a mine area of objgen.bytes is a
//     64-byte header (i32 mine types, f32 pos x y z, f32 dir x y z, f32 ext x,
//     ext z, ?, i32 auto revive, ?, i32 controller, i32 max num, i32 id, i32
//     attach areas, i32 their ids; -1: the area is only a place for the mines
//     of others) and per mine type {i32 res type, i32 tid, u32 refresh
//     seconds, u32 number, f32 height offset} (gamedata.Mine names them TID,
//     Num, Refresh, Unk, F: here res type, tid, refresh, number, offset).
//     MineSpawner::CreateMine puts number mines of a type at random places of
//     the area box or of an attached one (BoxPosGen: at the height of the
//     area, not under the terrain, + the offset, also for a point) if the
//     area's controller is on (the same rules as NPC areas, npc.go).
//   - A mine is a matter (MERGE_ID<Matter>): matter_info {id, tid, pos, dir,
//     rad, scale 1, position type 1, state 0}.
//   - C2S gather (32) {i64 mine, u32 task, u32 task2}: MineMatterImpl::
//     MessageHandler checks, each with error_message: being gathered by
//     another (50), level below MINE_CONFIG level_min (14) or above level_max
//     (54), task ids not the template's (51), cooling down or born protection
//     (10), further than gather_start_range (2). Then GatherSession: S2C
//     player_gather_op_start (91) {pid, mine, seconds rand(time_min, time_max)}
//     to the player and the players around; at the end the player must be
//     within gather_end_range, else player_gather_op_stop (92).
//   - Success (PlayerGatherMine): the 4 drop tables of MINE_CONFIG ->
//     itemdataman::GenItemFromDroptable -> item matters around the mine owned
//     by the player (skillhost op 0x14, answer 0x8E as a monster drop);
//     player_gather_end (93) {pid, mine}; PlayerImpl gets OnTaskMining(tid).
//     The mine goes away (object_disappear) unless MINE_CONFIG permenent, and
//     comes back after the area's refresh time (MINE_CONFIG refresh_time when
//     0) at a new place.
//
//   - is_multiple: many players gather at once; is_multiple without
//     is_need_roll drops nothing. A mine can be gathered times_min..times_max
//     times (0: without end), a permanent one stays empty afterwards (53).
//     State changes go around as mine_status_notify (94).
//   - need_buff / exclusive_buff are asked at the start (nothing is said when
//     they do not fit); cast_on_gather_success is a rune skill cast on the
//     player, gather_success_task_id a quest he gets, instance_tid_when_success
//     an instance he goes to. A hit ends the gathering unless uninterruptable,
//     so does going further than gather_end_range.
//   - mines of guilds: leaguemine.go.
//
//   - The template of an area may be a MINE_PACK_CONFIG instead of a mine
//     (SpawnerManager::LoadMine -> MinePackageSpawner): every mine of it is
//     drawn from the pack (generate_mine_from_package), and drawn again when
//     it comes back. The ore and the wounded heroes of the purgatory are such.
//
// Not done: tools (id_equipment_required, eliminate_tool: not in the data),
// drops shared in a team (is_share_in_team), battle and camp mines (their maps
// are not hosted here), aggros (not in the data).
//
// A gathered mine (MineMatterImpl::OnMined; levers and chests of instances)
// can switch spawn controllers on and off, call monsters and leave mines; its
// area can wait for a controller itself (spawner.go). Mines come back only in
// areas with auto revive.

import (
	"encoding/binary"
	"log"
	"math"
	"math/rand"
	"slices"
	"sync"
	"time"
)

const (
	c2sGatherSize   = 18 // u16 command + i64 mine + u32 task + u32 task2
	s2cGatherStart  = 91
	s2cGatherStop   = 92
	s2cGatherEnd    = 93
	errMineBusy     = 50
	errMineLevelLow = 14
	errMineLevelHi  = 54
	errMineTask     = 51
	errMineCooling  = 10
	errMineFar      = 2
	mineRefreshMin  = time.Second
	mineRefreshDef  = 15 * time.Second // SpawnerManager::LoadMine: neither the area nor the mine says it
	errMineEmpty    = 53
	errMineSide     = 52
	s2cMineStatus   = 94
	mineTimesMax    = 999999999
	tevMining       = 11 // tasks.h TEV_MINING: u32 mine tid -> OnTaskMining
)

// mineTmpl is what the line needs of a MINE_CONFIG (exptypes.h offsets).
type mineTmpl struct {
	ok                   bool
	levelMin, levelMax   int32
	startRange, endRange float32
	refresh              int32
	timeMin, timeMax     int32
	drop                 [4]uint32
	task, task2          uint32
	permanent            bool
	cooldown, protect    float32

	multi, roll, noBreak bool   // is_multiple, is_need_roll, uninterruptable
	maze                 bool   // is_chaosmaze_trans (chaosmaze.go)
	need, excl           uint32 // buffs
	runeStart, rune      uint32 // cast_on_gather_begin, cast_on_gather_success
	runeLevel            uint8
	quest                uint32 // gather_success_task_id
	times                [2]int32
	league               bool
	exclMap              int32
	inst                 int32  // instance_tid_when_success
	chaos                uint32 // chaos_element_tid
	shareInTeam          bool   // is_share_in_team
	maxShare             int32  // player_max_share_num

	scene             [4][2]int32 // modify_scene_param_when_success {key, delta}
	mobPack, minePack int32       // called when gathered (minion.go)
	ctrlOn, ctrlOff   mineCtrls
	sideOn            bool
	side              [3][2]int32 // {faction mask of the player, controller}
}

// mineCtrls are the controllers a gathered mine switches: all or one of them.
type mineCtrls struct {
	one bool
	ids []int32
}

func (c mineCtrls) pick() []int32 {
	if c.one && len(c.ids) > 0 {
		return c.ids[rand.Intn(len(c.ids)):][:1]
	}
	return c.ids
}

func readMineTmpl(raw []byte) mineTmpl {
	if len(raw) < 272 {
		return mineTmpl{}
	}
	u := func(o int) uint32 { return binary.LittleEndian.Uint32(raw[o:]) }
	f := func(o int) float32 { return math.Float32frombits(u(o)) }
	t := mineTmpl{ok: true, levelMin: int32(u(12)), levelMax: int32(u(16)), startRange: f(20), endRange: f(24),
		refresh: int32(u(28)), timeMin: int32(u(44)), timeMax: int32(u(48)), task: u(108), task2: u(112),
		permanent: u(148) != 0, cooldown: f(264), protect: f(268)}
	for i := range t.drop {
		t.drop[i] = u(92 + 4*i)
	}
	t.need, t.excl, t.runeStart, t.rune, t.runeLevel, t.quest = u(60), u(64), u(68), u(72), uint8(min(u(76), 255)), u(80)
	t.roll, t.noBreak = u(88) != 0, u(116) != 0
	t.times = [2]int32{mineTimesMax, mineTimesMax}
	if len(raw) >= 304 {
		t.multi = u(292) != 0
		for i := range t.times {
			if v := int32(u(296 + 4*i)); v != 0 {
				t.times[i] = v
			}
		}
	}
	if len(raw) >= 396 {
		t.shareInTeam, t.maxShare = u(336) != 0, int32(u(340))
		t.league, t.exclMap, t.inst, t.chaos = u(348) != 0, int32(u(352)), int32(u(388)), u(392)
	}
	t.maze = len(raw) >= 405 && raw[404] != 0
	t.mobPack, t.minePack = int32(u(120)), int32(u(124))
	ctrls := func(o int) mineCtrls {
		c := mineCtrls{one: u(o) != 0}
		for i := 0; i < 4; i++ {
			if id := int32(u(o + 4 + 4*i)); id != 0 {
				c.ids = append(c.ids, id)
			}
		}
		return c
	}
	t.ctrlOn, t.ctrlOff = ctrls(152), ctrls(172)
	if t.sideOn = len(raw) >= 336 && u(308) != 0; t.sideOn {
		for i := range t.side {
			t.side[i] = [2]int32{int32(u(312 + 8*i)), int32(u(316 + 8*i))}
		}
	}
	if len(raw) >= 388 {
		for i := range t.scene {
			t.scene[i] = [2]int32{int32(u(356 + 8*i)), int32(u(360 + 8*i))}
		}
	}
	return t
}

// mineObj is the mine part of a matter.
type mineObj struct {
	tid     uint32
	pack    uint32     // MINE_PACK_CONFIG it was drawn from
	area    *spawnMine // nil: made by a monster or another mine
	offset  float32
	refresh time.Duration
	t       mineTmpl
	born    time.Time
	coolTo  time.Time
	busy    int64 // the player gathering it (never with multi)
	left    int32 // how often it can still be gathered
	gift    int64 // home_world.go: for the visitors of this player's home
}

type mineState struct {
	mu      sync.Mutex
	spawned map[int32]bool
	filled  map[*spawnMine]bool  // spawner.go: areas with their mines out
	made    map[*spawnMine]int32 // how many since then (MineArea.MaxNum)
	tmpls   map[uint32]mineTmpl
	gathers map[int64]*gathering
	chaos   map[int64]map[uint32]int32 // chaosElement: taken by a player

	chaosMines map[uint32]uint32 // chaos.go: element -> its mine
}

func (s *Server) mineSt() *mineState {
	s.mineOnce.Do(func() {
		s.mines = &mineState{spawned: map[int32]bool{}, filled: map[*spawnMine]bool{}, made: map[*spawnMine]int32{}, tmpls: map[uint32]mineTmpl{},
			gathers: map[int64]*gathering{}, chaos: map[int64]map[uint32]int32{}}
	})
	return s.mines
}

func (s *Server) mineTmpl(tid uint32) mineTmpl {
	st := s.mineSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if t, ok := st.tmpls[tid]; ok {
		return t
	}
	var t mineTmpl
	if s.npcs != nil && s.npcs.elems != nil {
		if r, err := s.npcs.elems.GetByName("MINE_CONFIG", tid); err == nil {
			t = readMineTmpl(r.Raw)
		}
	}
	st.tmpls[tid] = t
	return t
}

// ensureMines spawns a world's mines the first time a player is there.
func (s *Server) ensureMines(world int32) {
	if s.npcs == nil || world == 0 {
		return
	}
	st := s.mineSt()
	st.mu.Lock()
	done := st.spawned[world]
	st.spawned[world] = true
	st.mu.Unlock()
	if done {
		return
	}
	n := s.npcs
	n.mu.Lock()
	var areas []*spawnMine
	for _, m := range n.world(world).mines {
		if m.on {
			areas = append(areas, m)
		}
	}
	n.mu.Unlock()
	made := 0
	for _, m := range areas {
		made += s.fillMines(world, m)
	}
	if made > 0 {
		log.Printf("gogs: world %d: %d mines in %d areas", world, made, len(areas))
	}
	s.count("mine.spawned")
}

// mineAreaOn / mineAreaOff: the controller of a mine area was switched.
func (s *Server) mineAreaOn(world int32, a *spawnMine) {
	st := s.mineSt()
	st.mu.Lock()
	seen := st.spawned[world]
	st.mu.Unlock()
	if seen { // else ensureMines does it
		s.fillMines(world, a)
	}
}

func (s *Server) mineAreaOff(world int32, a *spawnMine) {
	st := s.mineSt()
	st.mu.Lock()
	delete(st.filled, a)
	st.mu.Unlock()
	rs := s.rewardSt()
	rs.mu.Lock()
	var list []*matter
	for _, m := range rs.matters {
		if m.mine != nil && m.mine.area == a {
			list = append(list, m)
		}
	}
	rs.mu.Unlock()
	for _, m := range list {
		s.mineGone(m)
	}
}

// mineWorldGone forgets the mines of a closed instance copy.
func (s *Server) mineWorldGone(world int32) {
	rs := s.rewardSt()
	rs.mu.Lock()
	var list []*matter
	areas := map[*spawnMine]bool{}
	for _, m := range rs.matters {
		if m.world == world && m.mine != nil {
			list = append(list, m)
			areas[m.mine.area] = true
		}
	}
	rs.mu.Unlock()
	st := s.mineSt()
	st.mu.Lock()
	delete(st.spawned, world)
	for a := range areas {
		delete(st.filled, a)
		delete(st.made, a)
	}
	st.mu.Unlock()
	for _, m := range list {
		s.mineGone(m)
	}
}

func (s *Server) mineGone(m *matter) {
	if roles := s.removeMatter(m); roles != nil {
		s.leagueMineGone(m)
		s.sendToRoles(roles, newPkt(s2cObjectDisappear).i64(m.id))
	}
}

// fillMines makes the mines of an area.
func (s *Server) fillMines(world int32, a *spawnMine) int {
	st := s.mineSt()
	st.mu.Lock()
	if st.filled[a] {
		st.mu.Unlock()
		return 0
	}
	st.filled[a] = true
	delete(st.made, a)
	st.mu.Unlock()
	if a.wall != nil {
		s.addWall(world, a)
		return 0
	}
	n := 0
	for _, m := range a.a.Mines {
		tid := uint32(m.Num) // gamedata.Mine.Num is the template id
		refresh := time.Duration(m.Refresh) * time.Second
		t := s.mineTmpl(tid)
		if !t.ok {
			if s.minePack(tid) == nil {
				log.Printf("gogs: world %d: mine %d unknown", world, tid)
				s.count("mine.unknown")
				continue
			}
			for k := uint32(0); k < max(m.Unk, 1); k++ {
				if s.spawnPackMine(world, a, tid, m.F, refresh) {
					n++
				}
			}
			continue
		}
		if refresh == 0 {
			if refresh = time.Duration(t.refresh) * time.Second; refresh <= 0 {
				refresh = mineRefreshDef
			}
		}
		for k := uint32(0); k < max(m.Unk, 1); k++ { // Unk is the number
			s.spawnMine(world, a, tid, 0, m.F, refresh, t)
			n++
		}
	}
	return n
}

// minePack is the MINE_PACK_CONFIG with this id (nil: there is none).
func (s *Server) minePack(id uint32) []byte {
	if id == 0 || s.npcs == nil || s.npcs.elems == nil {
		return nil
	}
	r, err := s.npcs.elems.GetByName("MINE_PACK_CONFIG", id)
	if err != nil || len(r.Raw) < 76 {
		return nil
	}
	return r.Raw
}

// pickMine is itemdataman::generate_mine_from_package: active_rate, then one
// of the eight mines by its rate; 0 = none this time.
func pickMine(pack []byte, rnd func() float32) uint32 {
	f := func(o int) float32 { return math.Float32frombits(le32(pack, o)) }
	if rnd() > f(8) {
		return 0
	}
	var last uint32
	x := rnd()
	for i := 0; i < 8; i++ {
		rate := f(16 + 8*i)
		if rate <= 0 {
			continue
		}
		last = le32(pack, 12+8*i)
		if x -= rate; x < 0 {
			break
		}
	}
	return last // also when the rates give a little less than 1
}

// spawnPackMine draws a mine from a pack. When there is none this time, the
// pack is asked again after the refresh time.
func (s *Server) spawnPackMine(world int32, a *spawnMine, pack uint32, offset float32, refresh time.Duration) bool {
	tid := pickMine(s.minePack(pack), rand.Float32)
	t := s.mineTmpl(tid)
	if !t.ok {
		if tid != 0 {
			log.Printf("gogs: world %d: mine %d of pack %d unknown", world, tid, pack)
			s.count("mine.unknown")
		} else if s.mineAgain(a) {
			time.AfterFunc(max(refresh, mineRefreshMin), func() {
				if s.mineAreaFilled(a) {
					s.spawnPackMine(world, a, pack, offset, refresh)
				}
			})
		}
		return false
	}
	if refresh == 0 {
		refresh = mineRefreshDef
	}
	s.spawnMine(world, a, tid, pack, offset, refresh, t)
	return true
}

func (s *Server) mineAreaFilled(a *spawnMine) bool {
	st := s.mineSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.filled[a]
}

// mineAgain: the area makes a new mine for one that is gone (MineSpawner::
// Reclaim: respawn on and not yet MaxNum made).
func (s *Server) mineAgain(a *spawnMine) bool {
	if a.a.AutoRevive == 0 {
		return false
	}
	st := s.mineSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return a.a.MaxNum <= 0 || st.made[a] < a.a.MaxNum
}

// respawnMine brings a gathered mine back while its area is on.
func (s *Server) respawnMine(m *matter) {
	mo := m.mine
	switch {
	case !s.mineAreaFilled(mo.area):
	case mo.pack != 0:
		s.spawnPackMine(m.world, mo.area, mo.pack, mo.offset, mo.refresh)
	default:
		s.spawnMine(m.world, mo.area, mo.tid, 0, mo.offset, mo.refresh, mo.t)
	}
}

// spawnMine is MineSpawner::CreateMine: a random place of the area box.
func (s *Server) spawnMine(world int32, a *spawnMine, tid, pack uint32, offset float32, refresh time.Duration, t mineTmpl) {
	at := a.a
	if i := rand.Intn(len(a.more) + 1); i > 0 { // BaseSpawnerTmpl::GenPos
		at = a.more[i-1]
	}
	st := s.mineSt()
	st.mu.Lock()
	st.made[a]++
	st.mu.Unlock()
	f := func(k int) float32 { return math.Float32frombits(uint32(at.Raw[k])) }
	rnd := func(c, e float32) float32 {
		if e <= 0 {
			return c
		}
		return c - e/2 + e*rand.Float32()
	}
	ex, ez := f(7), f(8)
	x, y, z := rnd(f(1), ex), f(2), rnd(f(3), ez)
	if h, ok := s.npcs.groundY(world, x, z); ok {
		y = max(y, h)
	}
	y += offset
	s.addMine(&matter{world: world, x: x, y: y, z: z, dir: dirByte([3]float32{f(4), f(5), f(6)}),
		mine: &mineObj{tid: tid, pack: pack, area: a, offset: offset, refresh: refresh, t: t, born: time.Now()}})
}

// mineDeeds is MineMatterImpl::OnMined: what a gathered mine sets off.
func (s *Server) mineDeeds(m *matter) { s.mineDeedsBy(m, nil) }

func (s *Server) mineDeedsBy(m *matter, p *Player) {
	t := m.mine.t
	n := s.npcs
	if n == nil {
		return
	}
	src := minionSrc{x: m.x, y: m.y, z: m.z, dir: m.dir}
	side := uint32(playerFaction)
	if p != nil {
		side = n.factionOf(p.RoleID) // battle.go
	}
	if p != nil && t.league && p.info != nil {
		src.level, src.league, src.caller = p.Level, p.info.LeagueId, p.RoleID
		s.leagueMined(p, m)
	}
	n.mu.Lock()
	if w := n.worlds[m.world]; w != nil {
		for _, c := range t.scene { // BeMined
			if c[0] > 0 && n.ext != nil {
				n.addScene(w.tid, c[0], c[1])
			}
		}
		if t.mobPack != 0 {
			n.createMinions(w, src, t.mobPack, nil, 0)
		}
		if t.minePack != 0 {
			n.createMines(w, src, t.minePack)
		}
		for _, id := range t.ctrlOn.pick() {
			n.activeSpawnBy(w, id, true, src.league)
		}
		for _, id := range t.ctrlOff.pick() {
			n.activeSpawn(w, id, false)
		}
		if t.sideOn {
			for _, c := range t.side {
				if uint32(c[0])&side != 0 {
					n.activeSpawn(w, c[1], true)
				}
			}
		}
	}
	n.mu.Unlock()
	s.npcFlush()
}

// addMine puts a mine into the world (no life, no pick-up: addMatter without the timers).
func (s *Server) addMine(m *matter) {
	m.mine.left = m.mine.t.times[0]
	if d := m.mine.t.times[1] - m.mine.t.times[0]; d > 0 {
		m.mine.left += rand.Int31n(d + 1)
	}
	st := s.rewardSt()
	st.mu.Lock()
	st.serial++
	m.id = int64(0x02)<<56 | int64(uint16(m.world))<<40 | int64(st.serial&0xffffff)
	m.seen = map[int64]bool{}
	st.matters[m.id] = m
	st.mu.Unlock()
	s.leagueMineNew(m) // leaguemine.go
	pkt := newPkt(s2cMatterEnter)
	matterInfo(pkt, m)
	near := s.playersNear(m.world, m.x, m.z)
	if m.mine.seenFar() { // walls.go
		near = s.world.playersIn(m.world)
	}
	for _, p := range near {
		st.mu.Lock()
		m.seen[p.RoleID] = true
		if st.seen[p.RoleID] == nil {
			st.seen[p.RoleID] = map[int64]bool{}
		}
		st.seen[p.RoleID][m.id] = true
		st.mu.Unlock()
		s.invSend(p, pkt)
	}
}

// handleMineCmd: C2S gather.
func (s *Server) handleMineCmd(p *Player, name string, data []byte) bool {
	if name != "gather" {
		return false
	}
	if len(data) != c2sGatherSize {
		s.invError(p)
		return true
	}
	mid := int64(binary.LittleEndian.Uint64(data[2:]))
	task, task2 := binary.LittleEndian.Uint32(data[10:]), binary.LittleEndian.Uint32(data[14:])
	s.gather(p, mid, task, task2)
	return true
}

// gathering is a GatherSession: one player at one mine.
type gathering struct {
	m     *matter
	timer *time.Timer
	asked bool // the bar is full, ctrl decides (leaguemine.go)
}

func (s *Server) gatherOf(role int64) *gathering {
	st := s.mineSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.gathers[role]
}

// gather is MineMatterImpl::MessageHandler MSG 0x46.
func (s *Server) gather(p *Player, mid int64, task, task2 uint32) {
	s.count("mine.gather")
	if s.gatherOf(p.RoleID) != nil {
		return // PrepareGatherSession waits for the end of the other one
	}
	var league int64
	rank := uint8(0)
	if p.info != nil {
		s.world.mu.Lock()
		league, rank = p.info.LeagueId, p.info.LeagueCaste
		s.world.mu.Unlock()
	}
	st := s.rewardSt()
	st.mu.Lock()
	m := st.matters[mid]
	if m == nil || m.mine == nil || m.gone || m.mine.wall() != nil {
		st.mu.Unlock()
		s.count("mine.no_mine")
		return
	}
	mo := m.mine
	if mo.gift != 0 && !s.homeMayGather(p) {
		st.mu.Unlock()
		s.count("mine.refused")
		s.errorMessage(p, errHomeMineDay)
		return
	}
	t := mo.t
	v := s.world.snap(p)
	now := time.Now()
	dx, dy, dz := v.X-m.x, v.Y-m.y, v.Z-m.z
	code := int32(0)
	switch {
	case !t.multi && mo.busy != 0:
		code = errMineBusy
	case int32(p.Level) < t.levelMin:
		code = errMineLevelLow
	case t.levelMax > 0 && int32(p.Level) > t.levelMax:
		code = errMineLevelHi
	case t.task != task || t.task2 != task2:
		code = errMineTask
	case t.league && league == 0:
		code = errMineNoLeague
	case t.league && t.exclMap != 0 && s.mapOwner(t.exclMap) != league:
		code = errMineOwner
	case t.league && (rank < 3 || rank > 5):
		code = errMineRank
	case mo.left <= 0:
		code = errMineEmpty
	case t.sideOn && uint32(t.side[0][0]|t.side[1][0]|t.side[2][0])&s.npcs.factionOf(p.RoleID) == 0:
		code = errMineSide
	case now.Before(mo.coolTo) || now.Before(mo.born.Add(time.Duration(t.protect*float32(time.Second)))):
		code = errMineCooling
	case v.WorldTid != m.world || dx*dx+dy*dy+dz*dz > (t.startRange+1)*(t.startRange+1):
		code = errMineFar
	}
	if code != 0 {
		busy := mo.busy
		st.mu.Unlock()
		s.errorMessage(p, code)
		if code == errMineBusy {
			s.invSend(p, mineStatus(m, busy))
		}
		s.count("mine.refused")
		return
	}
	if !t.multi {
		mo.busy = p.RoleID
	}
	st.mu.Unlock()
	if !t.multi {
		s.gatherSend(m, mineStatus(m, p.RoleID))
	}
	g := &gathering{m: m}
	ms := s.mineSt()
	ms.mu.Lock()
	ms.gathers[p.RoleID] = g
	ms.mu.Unlock()
	if t.need|t.excl != 0 && s.combat != nil && s.combat.link.up() {
		// skillhost op 0x28, answer 0xA0
		s.combat.link.send(0x28, (&skillW{}).i64(p.RoleID).i64(m.id).u32(t.need).u32(t.excl))
		time.AfterFunc(3*time.Second, func() { // no answer
			if x := s.gatherOf(p.RoleID); x == g && s.gatherWaits(g) {
				s.gatherStop(p.RoleID, "no answer")
			}
		})
		return
	}
	s.gatherStart(p, g)
}

func (s *Server) gatherWaits(g *gathering) bool {
	st := s.mineSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return g.timer == nil
}

// onMineBuffs is frame 0xA0 {i64 role, i64 mine, u8 ok}: need_buff is there and
// exclusive_buff is not. gs says nothing to the player otherwise.
func (s *Server) onMineBuffs(role, mine int64, ok bool) {
	p, g := s.world.Get(role), s.gatherOf(role)
	if g == nil || g.m.id != mine || !s.gatherWaits(g) {
		return
	}
	if p == nil || !ok {
		s.gatherStop(role, "buff")
		return
	}
	s.gatherStart(p, g)
}

// gatherStart is GatherSession::StartSession.
func (s *Server) gatherStart(p *Player, g *gathering) {
	t := g.m.mine.t
	secs := t.timeMin
	if t.timeMax > t.timeMin {
		secs += rand.Int31n(t.timeMax - t.timeMin + 1)
	}
	secs = max(secs, 1)
	s.mineRune(p, t.runeStart, 1)
	s.gatherSend(g.m, newPkt(s2cGatherStart).i64(p.RoleID).i64(g.m.id).u8(uint8(min(secs, 255))))
	st := s.mineSt()
	st.mu.Lock()
	g.timer = time.AfterFunc(time.Duration(secs)*time.Second, func() { s.gatherFull(p, g) })
	st.mu.Unlock()
}

// mineRune is SkillInterface::CastRune on the player: skillhost op 0x27.
func (s *Server) mineRune(p *Player, rune uint32, level uint8) {
	if rune != 0 && s.combat != nil && s.combat.link.up() {
		s.combat.link.send(0x27, (&skillW{}).i64(p.RoleID).u16(uint16(rune)).u8(max(level, 1)))
		s.count("mine.rune")
	}
}

// mineStatus is mine_status_notify {mine, u8 1 being gathered, by whom}.
func mineStatus(m *matter, role int64) *pktW {
	return newPkt(s2cMineStatus).i64(m.id).u8(uint8(b2i(role != 0))).i64(role)
}

// gatherSend goes to the gatherer's watchers (the players around the mine).
func (s *Server) gatherSend(m *matter, w *pktW) {
	for _, o := range s.playersNear(m.world, m.x, m.z) {
		s.invSend(o, w)
	}
}

// gatherTake ends the session of a player; false when it is over already.
func (s *Server) gatherTake(role int64, g *gathering) bool {
	ms := s.mineSt()
	ms.mu.Lock()
	ok := g != nil && ms.gathers[role] == g
	if ok {
		delete(ms.gathers, role)
		if g.timer != nil {
			g.timer.Stop()
		}
	}
	ms.mu.Unlock()
	if !ok {
		return false
	}
	st := s.rewardSt()
	st.mu.Lock()
	if g.m.mine.busy == role {
		g.m.mine.busy = 0
	}
	st.mu.Unlock()
	return true
}

// gatherStop: nothing comes out of it (GatherSession::TerminateSelf).
func (s *Server) gatherStop(role int64, why string) {
	g := s.gatherOf(role)
	if !s.gatherTake(role, g) {
		return
	}
	s.gatherSend(g.m, newPkt(s2cGatherStop).i64(role))
	if !g.m.mine.t.multi {
		s.gatherSend(g.m, mineStatus(g.m, 0))
	}
	s.count("mine.interrupted")
	s.count("mine.stop." + why)
}

// gatherHit is GatherSession::OnAttacked.
func (s *Server) gatherHit(role int64) {
	if g := s.gatherOf(role); g != nil && !g.m.mine.t.noBreak {
		s.gatherStop(role, "hit")
	}
}

// gatherMoved is GatherSession::BreakWhenCheckRangeFail.
func (s *Server) gatherMoved(p *Player) {
	g := s.gatherOf(p.RoleID)
	if g == nil {
		return
	}
	v, r := s.world.snap(p), g.m.mine.t.endRange+1
	if dx, dz := v.X-g.m.x, v.Z-g.m.z; v.WorldTid != g.m.world || dx*dx+dz*dz > r*r {
		s.gatherStop(p.RoleID, "far")
	}
}

// gatherFull is GatherSession::EndSession after the whole time.
func (s *Server) gatherFull(p *Player, g *gathering) {
	if s.gatherOf(p.RoleID) != g {
		return
	}
	if s.world.Get(p.RoleID) != p || s.isDead(p) {
		s.gatherStop(p.RoleID, "gone")
		return
	}
	if s.gatherMoved(p); s.gatherOf(p.RoleID) != g {
		return
	}
	if g.m.mine.t.league {
		st := s.mineSt()
		st.mu.Lock()
		g.asked = true
		st.mu.Unlock()
		time.AfterFunc(10*time.Second, func() {
			if s.gatherOf(p.RoleID) == g {
				s.gatherStop(p.RoleID, "no answer")
			}
		})
		s.leagueMineAsk(p, g.m)
		return
	}
	s.gatherDone(p, g)
}

// gatherDone is MineMatterImpl::PlayerGatherMine and the player's MSG 0x4a.
func (s *Server) gatherDone(p *Player, g *gathering) {
	m := g.m
	mo := m.mine
	t := mo.t
	if !s.gatherTake(p.RoleID, g) {
		return
	}
	st := s.rewardSt()
	st.mu.Lock()
	if m.gone {
		st.mu.Unlock()
		s.gatherSend(m, newPkt(s2cGatherStop).i64(p.RoleID))
		return
	}
	mo.coolTo = time.Now().Add(time.Duration(t.cooldown * float32(time.Second)))
	first := mo.left > 0 // the ones after the last time get no skill and set off nothing
	mo.left--
	more := mo.left > 0
	st.mu.Unlock()
	s.gatherSend(m, newPkt(s2cGatherEnd).i64(p.RoleID).i64(m.id))
	s.count("mine.gathered")
	if !t.multi || t.roll { // what many gather gives things only with is_need_roll
		var extra [][2]int32
		if mo.gift != 0 {
			extra = s.homeGather(p, m) // home_world.go
		}
		for i, target := range s.mineShareTargets(p, m) {
			if i == 0 {
				s.mineDrop(target, m, extra)
			} else {
				s.mineDrop(target, m, nil)
			}
		}
	}
	if first {
		s.mineRune(p, t.rune, t.runeLevel)
		if t.quest != 0 {
			s.taskEvent(p, tevCheckDeliver, (&skillW{}).u32(t.quest).i64(0).b)
		}
	}
	s.chaosElement(p, t.chaos)
	if t.maze {
		go s.cmazePortal(p) // chaosmaze.go
	}
	s.battleMined(p, mo.tid)
	s.campMined(p, mo.tid)
	s.taskEvent(p, tevMining, (&skillW{}).u32(mo.tid).b) // task.go: OnTaskMining
	if t.inst != 0 {
		go s.requestCreateInstance(p, t.inst) // instance.go
	}
	if first {
		s.mineDeedsBy(m, p)
	}
	s.mineUsed(m, more)
}

// mineUsed is MineMatterImpl::BeMined: a mine with times left stays, the last
// time takes it away, but a permanent one stays and is empty.
func (s *Server) mineUsed(m *matter, more bool) {
	mo := m.mine
	if more {
		s.gatherSend(m, mineStatus(m, 0))
		return
	}
	if mo.t.permanent {
		return
	}
	s.mineGone(m)
	if mo.area != nil && s.mineAgain(mo.area) {
		time.AfterFunc(max(mo.refresh, mineRefreshMin), func() { s.respawnMine(m) })
	}
}

// chaosElement: a CHAOS_ELEMENT_CONFIG {.., @8 skill, @16 how often} of the
// chaos war or the chaos maze gives its skill to who takes it.
func (s *Server) chaosElement(p *Player, id uint32) {
	if id == 0 || s.npcs == nil || s.npcs.elems == nil {
		return
	}
	r, err := s.npcs.elems.GetByName("CHAOS_ELEMENT_CONFIG", id)
	if err != nil || len(r.Raw) < 20 {
		return
	}
	ms := s.mineSt()
	ms.mu.Lock()
	if ms.chaos[p.RoleID] == nil {
		ms.chaos[p.RoleID] = map[uint32]int32{}
	}
	n := ms.chaos[p.RoleID][id]
	ok := n == 0 || n < int32(le32(r.Raw, 16))
	if ok {
		ms.chaos[p.RoleID][id]++
	}
	ms.mu.Unlock()
	if ok {
		s.mineRune(p, le32(r.Raw, 8), 1)
	}
}

func (s *Server) mineLeave(role int64) {
	s.gatherStop(role, "left")
	ms := s.mineSt()
	ms.mu.Lock()
	delete(ms.chaos, role)
	ms.mu.Unlock()
}

// mineShareTargets returns who gets drops from gathering m: always p first,
// followed by nearby alive teammates in the same world when is_share_in_team
// is set, capped by player_max_share_num when > 0.
func (s *Server) mineShareTargets(p *Player, m *matter) []*Player {
	out := []*Player{p}
	if !m.mine.t.shareInTeam || s.teamOf(p.RoleID) == 0 {
		return out
	}
	mates := s.teamMates(p.RoleID)
	slices.Sort(mates)
	r2 := s.world.radius * s.world.radius
	for _, id := range mates {
		if id == p.RoleID {
			continue
		}
		if m.mine.t.maxShare > 0 && len(out) >= int(m.mine.t.maxShare) {
			break
		}
		o := s.world.Get(id)
		if o == nil || s.isDead(o) {
			continue
		}
		v := s.world.snap(o)
		dx, dz := v.X-m.x, v.Z-m.z
		if v.WorldTid == m.world && dx*dx+dz*dz <= r2 {
			out = append(out, o)
		}
	}
	return out
}

// mineDrop asks skillhost for the drop of the mine's tables (op 0x14); the
// matters come back as a monster drop (0x8E, reward.go onDrop). extra: bound
// items on top, {item, count}.
func (s *Server) mineDrop(p *Player, m *matter, extra [][2]int32) {
	t := m.mine.t
	if t.drop == [4]uint32{} && len(extra) == 0 || s.combat == nil || !s.combat.link.up() {
		return
	}
	w := &skillW{}
	w.i64(m.id).i64(p.RoleID).i32(m.world).f32(m.x).f32(m.y).f32(m.z).u8(4)
	for _, d := range t.drop {
		w.u32(d)
	}
	w.u8(uint8(len(extra)))
	for _, it := range extra {
		w.i32(it[0]).i32(it[1])
	}
	s.combat.link.send(0x14, w)
}
