package gogs

import (
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
)

// npc.go (2026-12-08, step 1 of NPCs and monsters): the line places the
// NPCs and monsters of the original map data and shows them to the players
// around. They stand where the gs puts them; they do not move, fight or die
// yet.
//
// Original gs: World::InitObjGen -> SpawnerManager::LoadGenData reads the
// map's objgen.bytes (gs.conf [WorldConfig] object_gen_data in the world's
// path). SpawnerManager::LoadNPC makes one spawner per area: the first
// generator's npc type picks the kind (2 = ServerSpawner, service NPC;
// 1 = MobsSpawner / GroupSpawner by group type; 0 = monster package). An
// area that names a controller (iCtrlKey) spawns only while that controller
// is on; [SpawnController] disable of the line's extN.conf switches
// controllers off by cid. Positions (BaseSpawner::SetRegion): the area box
// is pos +- ext/2; type 0 (TerrainPosGen) takes a random x/z in it and the
// terrain height plus the generator's fOffsetTrn, type 1 (BoxPosGen) a
// random point of the box, not under the terrain, plus fOffsetTrn. NPC ids:
// MERGE_ID<NPC>(MKOBJID(world, index, serial)) = 0x01 << 56 | world << 40 | serial << 24 | index.
//
// What the client gets (S2C::INFO::npc_info): id, tid (NPC::tid), tid
// (vis_tid, the same at spawn), position, seed (object crc), dir
// (atan2(z, x) * 128/pi of the area direction), level, strong factor
// (random strong_min..strong_max of the template), stand action (area),
// faction (template), in combat, portrait role, state. A player gets
// npc_info_list for the NPCs that come into view and object_leave_slice for
// the ones that go out of it; select_target is answered with select_target
// and npc_info_00 (hp from the template: hp * hp_factor, at least hp_min).
//
// Movement (wandering) is in npc_move.go, the controllers in spawner.go.

const npcInfoBatch = 64 // NPCs per npc_info_list

// NPC is one NPC or monster on the line.
type NPC struct {
	ID      int64
	TID     uint32
	World   int32
	X, Y, Z float32
	Dir     uint8
	Seed    uint16
	Level   uint8
	Faction uint32
	Strong  float32
	Stand   int32
	MaxHP   int32
	Service bool // service NPC (NPC_CONFIG), not a monster
	AreaID  int32
	cell    cellKey

	mv npcMover   // npc_move.go: wandering around the spawn point
	cb npcCombat  // npc_combat.go: HP, death and respawn
	ai *npcAI     // npc_ai.go: the fight, nil when idle
	sm *npcSummon // summon.go: summoned by a player, nil for the others

	shadow        *shadowOf   // ladder.go: the copy of a player
	portraitRole  int64       // SetPortraitInfo: player shown in boss portrait
	portraitScale float32     // SetPortraitInfo: scale parameter
	power         *fightStats // blood.go: its values instead of those of the template or the player

	owner   int64      // exclusive.go: only this player sees it and fights it (0: all)
	sa      *spawnArea // spawner.go: the area that made it (nil: a script, a death, a skill)
	epoch   int        // the area's batch it belongs to
	until   time.Time  // life time (zero: none)
	noHit   bool       // npc_faction.go: players cannot attack it
	forbid  bool       // SetForbidBeSelected of its script
	path    *npcPath   // npc_path.go: the route it walks
	sc      *mobScript // mobscript.go: its Lua script
	nameID  int32      // RegisterNameID of its script (0: none)
	leader  int64      // minion.go: the monster that called it
	call    *npcCall   // questunit.go: the player who called it (nil: nobody)
	unit    int64      // questunit.go: the call of a quest that made it
	told    bool       // ctrl knows that it is gone
	guardAt time.Time  // camp.go: when the guard looks around again
	pack      int32 // minion.go: with this summon pack
	hideInWar bool  // leaguewar.go: role_in_war == 14 hidden while a war region is active

	category int32 // of the summon pack
	born     time.Time

	awake time.Time // npc_ai.go: a player was near, it thinks every second until then
	doze  time.Time // when it thinks next with nobody near
}

type npcTmpl struct {
	ok                   bool
	service              bool
	level                uint8
	faction              uint32
	hp                   int32
	strongMin, strongMax float32

	patrol      bool    // patroll_mode != 0: wanders around its spawn point
	patrolRange float32 // patroll_range (4 when not above 0.1)
	walkSpeed   float32 // walk_speed, m/s

	roleInWar int32 // role_in_war: instance markers (instance.go)
	hideInWar bool  // leaguewar.go: role_in_war == 14
}

type npcWorld struct {
	tid      int32
	terrain  *gamedata.Heightmap
	npcs     map[int64]*NPC
	cells    map[cellKey][]*NPC
	skipped  map[string]int              // why areas were not spawned (for the log)
	ctrls    map[int32]*spawnCtrl        // spawner.go: controllers by cid
	mines    []*spawnMine                // mine.go: the mine areas
	index    int                         // last NPC index given out
	names    map[int32]int64             // mobscript.go: RegisterNameID -> NPC
	entries  []place                    // chaosmaze.go: the born places
	regions  []*regionState              // region.go
	alone    map[int32]*gamedata.NPCArea // exclusive.go: the areas for one player, by id
	spots    map[int32]*gamedata.NPCArea // more places of an area (NPCArea.Attach)
	varsSent map[int32]int32             // commander.go: scene data the clients have
	varsAt   time.Time
	paths    map[int32][][3]float32 // npc_path.go
	flights  map[int32][]pathSample // pathmove.go
	parade    [][3]float32          // cruise.go: the way of the wedding car, by seconds
	warActive bool                  // leaguewar.go: a war region in this world is active

	inst *npcInstWorld // instance.go: set for an instance copy (tid is then its key)
}

// npcInstWorld is what an instance copy of a map needs from its objgen:
// InstanceWorldImpl::RecordBattleNPC keeps the born place (role_in_war 9,
// born_place_monster_id) and the revive places (6) and spawns no marker
// (5, 6, 8, 9); OnCreate turns create_control_id on.
type npcInstWorld struct {
	mapTid    int32
	ctrl      int32 // create_control_id (controller cid)
	bornTid   int32
	rebornTid int32
	entry     [3]float32
	entryDir  uint8
	hasEntry  bool
	entries   []place // chaos.go: every born place
	reborn    []rebornPos
	ratio     mobRatio // damage, defense, HP, BP of its monsters (instance.go)

	level, difficulty int32  // npc_level.go
	mazeMob           uint32 // maze.go: all monsters have the props of this one
	mobs              map[uint32]*instMob

	packs     map[uint32]uint32 // a floor of the endless illusion: monster package -> its monster (InstanceWorldImpl::GetMonsterTID)
	commander int32             // commander.go: the NPC whose script hears what happens
	members   int32             // of the team it was made for (GetTeamInstMemberCount)
	needRobot bool              // DYNAMIC_INSTANCE_CONFIG robot_replacement (GetTeamInstMemberCount)

	ladder bool // ladder.go: the place of the opponent
	battle bool // battle.go: rebornTid marks the place of the other side
	chaos  bool // chaos.go: every roleBornPlace marker is an entry point
	blood  bool // blood.go: also when it is a revival place
	camp   bool // camp.go: as battle, other markers
	home   bool // home_world.go: any born place is the way in
	foe    [3]float32
	foeDir uint8
	hasFoe bool
}

// rebornPos is a revive marker: used while its controller is on.
type rebornPos struct {
	pos [3]float32
	cid int32
	on  bool
}

// mobHP is the max HP of a monster in this world (NPCSpawner::CreateMobBase:
// the instance's HP ratio).
func (w *npcWorld) mobHP(hp int32) int32 {
	if w.inst == nil {
		return hp
	}
	return max(int32(float32(hp)*w.inst.ratio.hp), 1)
}

// npcSystem holds the map data and the NPCs of the loaded worlds.
type npcSystem struct {
	mazeWorlds map[int32]bool // chaosmaze.go
	mu        sync.Mutex
	radius    float32
	root           string           // map folders (gs.conf [WorldConfig] root_path)
	paths          map[int32]string // world tid -> folder name
	terrainMirrors map[int32]int32  // world tid -> terrain_mirror tid (heightmap.bytes)
	objName   string
	hmName    string
	elems     *gamedata.Elements
	disabled  map[int32]bool // controller cids switched off for this line
	tmpls     map[uint32]npcTmpl
	mobLevels []byte // npc_level.go: COMMON_MONSTER_CONFIG
	tunes     map[tuneKey]*bossTune // bosstune.go
	worlds    map[int32]*npcWorld
	insts     map[int32]*npcInstWorld // instance.go: instance key -> its map
	sides     sync.Map                // battle.go: role -> faction of its side
	sided     atomic.Int32
	seen      map[int64]map[int64]bool  // role -> NPC ids the client has
	quests    map[int64]map[int32]uint8 // exclusive.go: role -> quest -> state, for the regions
	rnd       *rand.Rand
	stop      chan struct{} // npc_move.go heartbeat
	ext       *npcExt       // npc_policy.go: policies, scene data, aggro events

	summonSeq int // summon.go: last summon index

	acts    []func(*Server) // spawner.go npcFlush
	changed map[int32]bool  // worlds with new NPCs (npcFlush)

	factions []uint32 // npc_faction.go: ENEMY_FACTION_CONFIG

	regionIn map[int64]int32      // region.go: role -> the world whose regions it was told
	wars     map[int64]*warPlayer // leaguewar.go
	warCfg   *warConf
	campCfg  *campConf // camp.go

	clock func() time.Time // now, in tests
}

// newNPCSystem reads gs.conf (and the line's extN.conf). It returns nil
// when gs_conf is not set; errors leave the line without NPCs.
func newNPCSystem(cfg Config) *npcSystem {
	if cfg.GSConf == "" {
		return nil
	}
	n, err := loadNPCSystem(cfg)
	if err != nil {
		log.Printf("gogs: NPCs off: %v", err)
		return nil
	}
	return n
}

func loadNPCSystem(cfg Config) (*npcSystem, error) {
	conf, err := gamedata.LoadConf(cfg.GSConf)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(cfg.GSConf)
	rel := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(dir, p)
	}
	root := rel(conf.Get("WorldConfig", "root_path"))
	dataPath := rel(conf.Get("Data", "path"))
	if cfg.GSDataRoot != "" {
		root, dataPath = cfg.GSDataRoot, cfg.GSDataRoot
	}
	n := &npcSystem{radius: cfg.ViewRadius, root: root, paths: map[int32]string{}, terrainMirrors: map[int32]int32{},
		objName: conf.Get("WorldConfig", "object_gen_data"), hmName: "heightmap.bytes",
		mazeWorlds: map[int32]bool{}, disabled: map[int32]bool{}, tmpls: map[uint32]npcTmpl{}, worlds: map[int32]*npcWorld{}, insts: map[int32]*npcInstWorld{},
		seen: map[int64]map[int64]bool{}, rnd: rand.New(rand.NewSource(rand.Int63()))}
	if n.radius <= 0 {
		n.radius = 60
	}
	if n.objName == "" {
		n.objName = "objgen.bytes"
	}
	for _, sec := range conf.Order {
		if !strings.HasPrefix(strings.ToLower(sec), "world_") {
			continue
		}
		p := conf.Get(sec, "path")
		tm := int32(conf.Int(sec, "terrain_mirror", 0))
		for _, tid := range confWorlds(conf, sec) {
			if conf.Get(sec, "tid2") != "" { // WorldTemplate::Register
				p = fmt.Sprintf("c%d/", tid-100)
			}
			if p != "" {
				n.paths[tid] = p
			}
			if conf.Int(sec, "type", 0) == worldTypeMaze {
				n.mazeWorlds[tid] = true
			}
			if tm > 0 {
				n.terrainMirrors[tid] = tm
			}
		}
	}
	base := conf.Get("Data", "base_data")
	if base == "" {
		base = "data_base.bytes"
	}
	if n.elems, err = gamedata.LoadElements(filepath.Join(dataPath, base)); err != nil {
		return nil, err
	}
	if cfg.GSExtConf != "" {
		ext, err := gamedata.LoadConf(cfg.GSExtConf)
		if err != nil {
			return nil, err
		}
		for _, id := range ext.LineWorlds().Disabled {
			n.disabled[int32(id)] = true
		}
	}
	log.Printf("gogs: NPC data: %d worlds in %s, data_base %s, %d controllers off", len(n.paths), root, filepath.Join(dataPath, base), len(n.disabled))
	n.tunes = loadBossTune(filepath.Join(dataPath, bossTuneFile), func(tid uint32) bool {
		_, err := n.elems.GetByName("MONSTER_CONFIG", tid)
		return err == nil
	}, func(id uint32) bool {
		for _, dt := range n.elems.TypesOf(id) {
			if strings.HasSuffix(n.elems.Schema.DataTypeName(dt), "_ESSENCE") {
				return true
			}
		}
		return false
	})
	n.ext = newNPCExt(loadAIPolicies(filepath.Join(dataPath, "script")))
	n.ext.lib = newScriptLib(dataPath, cfg.LineID)                            // mobscript.go
	n.ext.sceneVars = loadSceneVars(filepath.Join(dataPath, "scenevar.conf")) // commander.go
	return n, nil
}

// confWorlds are the worlds of a gs.conf [World_*] section: tid, or with tid2
// (the floors of the endless illusion) all of tid..tid2, each with its own
// folder c<tid-100>.
func confWorlds(conf *gamedata.Conf, sec string) []int32 {
	tid, last := conf.Int(sec, "tid", 0), conf.Int(sec, "tid2", 0)
	if tid <= 0 {
		return nil
	}
	out := []int32{int32(tid)}
	for t := tid + 1; t <= last; t++ {
		out = append(out, int32(t))
	}
	return out
}

func npcID(world int32, index int) int64 {
	return int64(0x01)<<56 | int64(uint16(world))<<40 | int64(index&0xffffff)
}

// dirByte is vector3_to_dir: atan2(z, x) * 128/pi, cut to a byte.
func dirByte(v [3]float32) uint8 {
	return uint8(int64(math.Atan2(float64(v[2]), float64(v[0])) * 40.743665431525205))
}

// tmpl reads what the line needs of a MONSTER_CONFIG / NPC_CONFIG. Caller
// holds n.mu.
func (n *npcSystem) tmpl(tid uint32, service bool) npcTmpl {
	key := tid
	if service {
		key |= 1 << 31
	}
	if t, ok := n.tmpls[key]; ok {
		return t
	}
	t := npcTmpl{service: service, strongMin: 1, strongMax: 1}
	mon := tid
	if service {
		mon = 389
		if r, err := n.elems.GetByName("NPC_CONFIG", tid); err == nil {
			t.ok = true
			if src, err := r.Int("id_src_monster"); err == nil && src > 0 {
				mon = uint32(src)
			}
		}
	}
	if r, err := n.elems.GetByName("MONSTER_CONFIG", mon); err == nil {
		t.ok = true
		i := func(f string) int64 { v, _ := r.Int(f); return v }
		f := func(f string) float64 { v, _ := r.Float(f); return v }
		t.level = uint8(i("level"))
		t.faction = uint32(i("faction"))
		hp := float64(i("hp"))
		if k := f("hp_factor"); k > 0 {
			hp *= k
		}
		t.hp = int32(hp)
		if m := int32(i("hp_min")); t.hp < m {
			t.hp = m
		}
		if a, b := float32(f("strong_min")), float32(f("strong_max")); a > 0 && b >= a {
			t.strongMin, t.strongMax = a, b
		}
		t.setMove(i("patroll_mode"), f("patroll_range"), f("walk_speed")) // npc_move.go
		t.roleInWar = int32(i("role_in_war"))
		t.hideInWar = t.roleInWar == 14
	}
	n.tmpls[key] = t
	return t
}

// now is the time of the NPC beats; tests turn the clock.
func (n *npcSystem) now() time.Time {
	if n.clock != nil {
		return n.clock()
	}
	return time.Now()
}

// world loads a world's NPCs on first use. Caller holds n.mu.
func (n *npcSystem) world(tid int32) *npcWorld {
	if w, ok := n.worlds[tid]; ok {
		return w
	}
	w := &npcWorld{tid: tid, npcs: map[int64]*NPC{}, cells: map[cellKey][]*NPC{}, skipped: map[string]int{}, names: map[int32]int64{}}
	n.worlds[tid] = w
	mapTid := tid
	if iw := n.insts[tid]; iw != nil { // instance.go: a copy of map iw.mapTid
		w.inst, mapTid = iw, iw.mapTid
	}
	p, ok := n.paths[mapTid]
	if !ok {
		log.Printf("gogs: world %d is not in gs.conf, no NPCs", tid)
		return w
	}
	dir := filepath.Join(n.root, p)
	hmDir := dir
	for cur, hop := mapTid, 0; hop < 4; hop++ {
		mt := n.terrainMirrors[cur]
		if mt <= 0 || mt == cur {
			break
		}
		cur = mt
		if mp, ok := n.paths[cur]; ok {
			hmDir = filepath.Join(n.root, mp)
		}
	}
	if h, err := gamedata.LoadHeightmap(filepath.Join(hmDir, n.hmName)); err == nil {
		w.terrain = h
	} else if !os.IsNotExist(err) {
		log.Printf("gogs: world %d heightmap: %v", tid, err)
	}
	g, err := gamedata.LoadObjGen(filepath.Join(dir, n.objName))
	if g == nil {
		log.Printf("gogs: world %d objgen: %v", tid, err)
		return w
	}
	if err != nil {
		log.Printf("gogs: world %d objgen (partly read): %v", tid, err)
	}
	n.loadPaths(w, filepath.Join(dir, "bezier.bytes"))   // npc_path.go
	n.loadRegions(w, filepath.Join(dir, "region.bytes")) // region.go
	n.loadSpawners(w, g, n.loadWalls(dir))               // spawner.go
	delete(n.changed, tid)
	var skipped []string
	for k, v := range w.skipped {
		skipped = append(skipped, fmt.Sprintf("%s %d", k, v))
	}
	log.Printf("gogs: world %d (%s): %d NPCs and monsters; not spawned: %v", tid, p, len(w.npcs), skipped)
	return w
}

// objGen reads the areas of a map without making its world.
func (n *npcSystem) objGen(tid int32) *gamedata.ObjGen {
	p, ok := n.paths[tid]
	if !ok {
		return nil
	}
	g, _ := gamedata.LoadObjGen(filepath.Join(n.root, p, n.objName))
	return g
}

// genPos is BaseSpawner's position generator for one NPC of an area. An area
// with attached ones (BaseSpawnerTmpl::GenPos) takes any of these places.
// onTerrain: y is the terrain height (+ offset), so moves follow the terrain.
func (n *npcSystem) genPos(w *npcWorld, a *gamedata.NPCArea, offset float32) (x, y, z float32, onTerrain bool) {
	rnd := func(c, e float32) float32 {
		if e <= 0 {
			return c
		}
		return c - e/2 + e*n.rnd.Float32()
	}
	if l := len(a.Attach); l > 0 {
		if i := n.rnd.Intn(l + 1); i > 0 && w.spots[a.Attach[i-1]] != nil {
			a = w.spots[a.Attach[i-1]]
		}
	}
	x, y, z = rnd(a.Pos[0], a.Ext[0]), a.Pos[1], rnd(a.Pos[2], a.Ext[2])
	if a.Type == 1 { // BoxPosGen
		y = rnd(a.Pos[1], a.Ext[1])
		if h, ok := w.terrain.HeightAt(x, z); ok {
			y = max(y, h)
		}
		return x, y + offset, z, false
	}
	if a.Ext[0] <= 0 && a.Ext[2] <= 0 {
		return // a point: the designer's height
	}
	if h, ok := w.terrain.HeightAt(x, z); ok {
		y, onTerrain = h+offset, true
	}
	return
}

// groundY is the terrain height of a world at x, z.
func (n *npcSystem) groundY(world int32, x, z float32) (float32, bool) {
	if n == nil || world == 0 {
		return 0, false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.world(world).terrain.HeightAt(x, z)
}

// around lists the NPCs within the view radius. Caller holds n.mu.
func (n *npcSystem) around(w *npcWorld, x, z float32) map[int64]*NPC {
	out := map[int64]*NPC{}
	cx, cz := int32(math.Floor(float64(x/n.radius))), int32(math.Floor(float64(z/n.radius)))
	r2 := n.radius * n.radius
	for dx := int32(-1); dx <= 1; dx++ {
		for dz := int32(-1); dz <= 1; dz++ {
			for _, o := range w.cells[cellKey{world: w.tid, cx: cx + dx, cz: cz + dz}] {
				ddx, ddz := o.X-x, o.Z-z
				if ddx*ddx+ddz*ddz <= r2 {
					out[o.ID] = o
				}
			}
		}
	}
	return out
}

// warHidden reports whether an NPC is hidden during an active guild war in w.
func (n *npcSystem) warHidden(w *npcWorld, o *NPC) bool {
	return w != nil && w.warActive && o.hideInWar
}

// view works out which NPCs come into and go out of a player's view.
func (n *npcSystem) view(roleID int64, world int32, x, z float32) (entered []*NPC, left []int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	w := n.world(world)
	now := n.around(w, x, z)
	for id, o := range now {
		if o.hiddenFrom(roleID) || n.warHidden(w, o) { // exclusive.go, leaguewar.go
			delete(now, id)
		}
	}
	seen := n.seen[roleID]
	if seen == nil {
		seen = map[int64]bool{}
		n.seen[roleID] = seen
	}
	for id := range seen {
		if _, ok := now[id]; !ok {
			delete(seen, id)
			left = append(left, id)
		}
	}
	for id, o := range now {
		if !seen[id] {
			seen[id] = true
			entered = append(entered, o)
		}
	}
	return
}

// get finds an NPC the player can see.
func (n *npcSystem) get(roleID, id int64) *NPC {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.seen[roleID][id] {
		return nil
	}
	for _, w := range n.worlds {
		if o := w.npcs[id]; o != nil {
			return o
		}
	}
	return nil
}

func (n *npcSystem) forget(roleID int64) {
	if n == nil {
		return
	}
	n.mu.Lock()
	delete(n.seen, roleID)
	n.mu.Unlock()
}

// Count is the number of NPCs of the loaded worlds.
func (n *npcSystem) Count() (worlds, npcs int) {
	if n == nil {
		return 0, 0
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, w := range n.worlds {
		npcs += len(w.npcs)
	}
	return len(n.worlds), npcs
}

func npcInfo(o *NPC) map[string]any {
	m := map[string]any{"nid": o.ID, "sourceTid": o.TID, "tid": o.TID, "x": o.X, "y": o.Y, "z": o.Z,
		"seed": o.Seed, "dir": o.Dir, "level": o.Level, "strong_factor": o.Strong, "stand_action": o.Stand,
		"faction": o.Faction, "incombat": 0, "portrait_roleId": 0, "state": npcState(o)}
	if o.cb.shape != 0 {
		m["idChanged"] = uint16(o.cb.shape) // shape.go
	}
	if sh := o.shadow; sh != nil { // ladder.go
		m["portrait_roleId"], m["b"], m["name"] = sh.role, uint8(len(sh.name)), sh.name
	} else if o.portraitRole != 0 {
		m["portrait_roleId"] = o.portraitRole
	}
	if o.sm != nil { // summon.go
		m["idSummonedMaster"], m["idSummonedTeam"], m["idSummonedLeague"] = o.sm.master, int64(0), int64(0)
		m["tidSummonPack"] = o.sm.pack
	}
	if c := o.call; c != nil { // questunit.go
		m["idSummonedMaster"], m["idSummonedTeam"], m["idSummonedLeague"] = c.role, c.team, c.league
		m["tidSummonPack"] = o.pack
	}
	return m
}

// sendNPCInfo sends npc_info_list in batches.
func (s *Server) sendNPCInfo(p *Player, list []*NPC) {
	for len(list) > 0 {
		k := len(list)
		if k > npcInfoBatch {
			k = npcInfoBatch
		}
		arr := make([]any, k)
		for i, o := range list[:k] {
			arr[i] = map[string]any{"infoList": npcInfo(o)}
		}
		s.sendCmd(p, "npc_info_list", map[string]any{"count": k, "infoList": arr})
		list = list[k:]
	}
}

// refreshNPCs brings a player's NPCs up to date after entering or moving.
func (s *Server) refreshNPCs(p *Player) {
	s.ensureMines(s.world.snap(p).WorldTid) // mine.go
	s.refreshMatters(p)                     // reward.go
	if s.npcs == nil {
		return
	}
	v := s.world.snap(p)
	entered, left := s.npcs.view(p.RoleID, v.WorldTid, v.X, v.Z)
	for _, id := range left {
		s.sendCmd(p, "object_leave_slice", map[string]any{"id": id})
	}
	s.sendNPCInfo(p, entered)
}

// handleNPCCmd answers the client commands about NPCs; false = not one.
func (s *Server) handleNPCCmd(p *Player, name string, f gsproto.Obj) bool {
	if s.npcs == nil {
		return false
	}
	switch name {
	case "select_target":
		id, _ := f.Int("id")
		s.sendCmd(p, "select_target", map[string]any{"idTarget": id})
		if o := s.npcs.get(p.RoleID, id); o != nil {
			m := map[string]any{"idNPC": o.ID, "hp": s.npcs.curHP(o), "maxHp": o.MaxHP}
			if s.combat != nil {
				if a, ok := s.combat.actor(id); ok {
					a.fury.guard(m) // fury.go
				}
			}
			s.sendCmd(p, "npc_info_00", m)
		}
	case "unselect":
		s.sendCmd(p, "unselect", nil)
	case "query_npc_info":
		v, _ := f.Get("id")
		var list []*NPC
		for _, id := range idList(v) {
			if o := s.npcs.get(p.RoleID, id); o != nil {
				list = append(list, o)
			}
		}
		s.sendNPCInfo(p, list)
	default:
		return false
	}
	return true
}

// idList reads a decoded array of i64 ids.
func idList(v any) []int64 {
	arr, _ := v.([]any)
	var out []int64
	for _, e := range arr {
		switch t := e.(type) {
		case gsproto.Obj:
			if id, ok := t.Int("v"); ok {
				out = append(out, id)
			}
		default:
			if id, ok := (gsproto.Obj{{K: "v", V: e}}).Int("v"); ok {
				out = append(out, id)
			}
		}
	}
	return out
}
