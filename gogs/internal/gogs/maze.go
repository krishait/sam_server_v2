package gogs

// The oracle maze (gs PlayerApocalypseMaze, "apocalypse maze", 2026-12-22).
//
// A floor is a map of 5 x 5 cells. The player starts in cell 0, moves to
// neighbours and wins a fight in a cell to pass it; the exit (cell 4, 20 or
// 24) leads to the next floor, every fifth floor is one big boss. A run starts
// with a ticket (choose_layer, up to the highest floor reached); its HP goes
// from fight to fight (nothing heals inside) and with 0 HP the run is over.
//
// Cells: 0 fight, 1 start, 2 exit, 3 blocked, 4 camp, 5 chest (a fight with
// the floor's boss), 6 shop, 7 event, 8 big boss. Cells 4, 6 and 7 hold a
// APOCALYPSE_MYSTIC_CONFIG id instead of an instance: its choices (0) a fight,
// (1) a buff, (2) HP for passing, (3) coins for a buff, (4) coins for HP, (5)
// HP percent for passing, (6) coins for HP percent. The coins are reputation
// 46, the highest floor is reputation 47.
//
// C2S 236 special_barrier_choose, 237 choose_layer, 238 buy_ticket, 239
// use_ticket, 240 move_position. S2C 377 apocalypse_maze_info (the whole
// state, also with get_all_data), 378 apocalypse_maze_re {event, 0}, 379
// apocalypse_maze_drop (skillhost). Refusals: error_message 0x173..0x179.
//
// Fights are instances of type 14 (instance.go). Every monster there has the
// props of the floor's monster (APOCALYPSE_MONSTER_CONFIG, npc_level.go) and
// drops its tables too (skillhost, op 0x18 tail). The buffs of the run are put
// on at every enter and last for buff_count fights.
//
// Saved in RoleDetail.ApocalypseMazeData: i32 1, HP, floor, cell, target,
// refresh, bought tickets, 50 x {buff, count}, 25 x {type, map, id, passed}.
//
// Different from gs: a ticket is not taken when the floor is too far below
// the highest one; the instance must be the one of the cell the player chose
// (gs takes any); the target is cleared with a new map; a player in a team
// gets the drop of the floor's monster too.
// Not done: the cash log and the quest event of the cash spent on a ticket.

import (
	"encoding/binary"
	"log"
	"math/rand"
	"sync"
	"time"

	"samnet/internal/gamedata"
)

const (
	s2cMazeInfo = 377
	s2cMazeRe   = 378

	errMazeOp       = 0x173
	errMazeHP       = 0x174
	errMazeCoins    = 0x175
	errMazeLayer    = 0x176
	errMazeTicket   = 0x177
	errMazeBuyLimit = 0x178
	errMazeCash     = 0x179

	mazeReBarrier = 0
	mazeReLayer   = 1
	mazeReBuy     = 2
	mazeReUse     = 3
	mazeReMove    = 4

	mazeCells     = 25
	mazeBuffs     = 50
	mazeLayerMax  = 600
	mazeEpochs    = 10
	mazeLevels    = 5
	mazeDataLen   = 4 * (7 + 2*mazeBuffs + 4*mazeCells)
	mazeStageOpen = 0 // Game::_server_stage: gogs does not get it, all stages have the same monsters

	repuMazeCoins = 46
	repuMazeLayer = 47

	cellFight   = 0
	cellStart   = 1
	cellExit    = 2
	cellBlocked = 3
	cellCamp    = 4
	cellChest   = 5
	cellShop    = 6
	cellEvent   = 7
	cellBoss    = 8

	mazeBossAt = 12 // the big boss floor: start in 11, boss in 12

	tevRepu    = 17 // tasks.h TEV_REPU: i32 id, i32 delta
	tevDeliver = 18 // tasks.h TEV_DELIVER: u32 tid, u32 count, u8 bind
)

type mazeCell struct{ typ, mapTyp, inst, pass int32 }

type mazeState struct {
	hp, layer, cell, target, refresh, buys int32
	buffs                                  [mazeBuffs][2]int32 // {skill buff id, fights left}
	cells                                  [mazeCells]mazeCell
}

func newMaze() mazeState { return mazeState{refresh: 1} }

func parseMaze(b []byte) (mazeState, bool) {
	m := newMaze()
	if len(b) != mazeDataLen {
		return m, len(b) == 0
	}
	at := 4
	next := func() int32 { v := int32(le32(b, at)); at += 4; return v }
	for _, f := range []*int32{&m.hp, &m.layer, &m.cell, &m.target, &m.refresh, &m.buys} {
		*f = next()
	}
	for i := range m.buffs {
		m.buffs[i] = [2]int32{next(), next()}
	}
	for i := range m.cells {
		m.cells[i] = mazeCell{next(), next(), next(), next()}
	}
	return m, true
}

func (m *mazeState) bytes() []byte {
	w := (&skillW{}).i32(1).i32(m.hp).i32(m.layer).i32(m.cell).i32(m.target).i32(m.refresh).i32(m.buys)
	m.lists(func(v int32) { w.i32(v) })
	return w.b
}

func (m *mazeState) lists(put func(int32)) {
	for _, b := range m.buffs {
		put(b[0])
		put(b[1])
	}
	for _, c := range m.cells {
		put(c.typ)
		put(c.mapTyp)
		put(c.inst)
		put(c.pass)
	}
}

// addBuff: n more fights with a buff, in its slot or in the first free one.
func (m *mazeState) addBuff(id, n int32) {
	for i := range m.buffs {
		if m.buffs[i][0] == id {
			m.buffs[i][1] += n
			return
		}
	}
	for i := range m.buffs {
		if m.buffs[i][0] == 0 || m.buffs[i][1] == 0 {
			m.buffs[i] = [2]int32{id, n}
			return
		}
	}
}

func (m *mazeState) bossFloor() bool { return m.layer%5 == 0 }

// ---- data ----

type mazeConf struct {
	blocked, special, other [2]int32 // {min, max} cells: blocked, with an event, of another map type
	kinds                   [4]int32 // how many camps, chests, shops, events there are to pick from
	maps                    int32
	ticket                  int32
	prices                  []int32 // by tickets bought today
	layerDown               int32   // change_layer_max
	blockIDs                []int32
	jumps                   [][3]int32 // {HP % over, up to, floors} after a big boss

	insts    map[[2]int32][]int32 // {cell type, map type} -> instances or events
	monsters []byte               // APOCALYPSE_EPOCH_CONFIG
}

// mazeConfOf reads the tables of ApocalypseMazeManager::Load. nil: no maze.
func mazeConfOf(e *gamedata.Elements) *mazeConf {
	if e == nil {
		return nil
	}
	first := func(name string, size int) (raw []byte) {
		_ = e.Each(e.Schema.DataType(name), func(r *gamedata.Record) bool {
			if len(r.Raw) >= size {
				raw = r.Raw
			}
			return raw == nil
		})
		return raw
	}
	raw := first("APOCALYPSE_MAZE_CONFIG", 208)
	c := &mazeConf{insts: map[[2]int32][]int32{}, monsters: first("APOCALYPSE_EPOCH_CONFIG", 252)}
	if raw == nil || c.monsters == nil {
		return nil
	}
	g := func(off int) int32 { return int32(le32(raw, off)) }
	c.blocked = [2]int32{g(8), g(12)}
	c.special = [2]int32{g(16), g(20)}
	c.other = [2]int32{g(24), g(28)}
	c.kinds = [4]int32{g(32), g(36), g(40), g(44)}
	c.maps, c.ticket, c.layerDown = g(48), g(52), g(92)
	for i := int32(0); i < min(g(56), 8); i++ {
		c.prices = append(c.prices, g(60+4*int(i)))
	}
	for i := int32(0); i < min(g(100), 10); i++ {
		c.blockIDs = append(c.blockIDs, g(104+4*int(i)))
	}
	for i := 0; i < int(min(g(144), 5)); i++ {
		c.jumps = append(c.jumps, [3]int32{g(148 + 12*i), g(152 + 12*i), g(156 + 12*i)})
	}
	_ = e.Each(e.Schema.DataType("APOCALYPSE_INSTANCE_CONFIG"), func(r *gamedata.Record) bool {
		if len(r.Raw) < 20+4*50 {
			return true
		}
		g := func(off int) int32 { return int32(le32(r.Raw, off)) }
		var ids []int32
		for i := 0; i < int(min(g(16), 50)); i++ {
			ids = append(ids, g(20+4*i))
		}
		c.insts[[2]int32{g(12), g(8)}] = ids // the last record of a pair counts
		return true
	})
	if !c.ok() {
		log.Printf("gogs: oracle maze: bad APOCALYPSE_MAZE_CONFIG, the maze is off")
		return nil
	}
	return c
}

// ok: the checks PlayerApocalypseMaze::RandomRoute makes on the way.
func (c *mazeConf) ok() bool {
	rng := func(r [2]int32) bool { return r[0] > 0 && r[0] <= r[1] && r[1] <= 6 }
	sum := int32(0)
	for _, k := range c.kinds {
		if k < 0 {
			return false
		}
		sum += k
	}
	return rng(c.blocked) && rng(c.special) && rng(c.other) && sum >= c.special[1] && c.maps > 0 && len(c.blockIDs) > 0
}

func pick(l []int32) int32 { return l[rand.Intn(len(l))] }

func between(r [2]int32) int { return int(r[0]) + rand.Intn(int(r[1]-r[0])+1) }

func shuffled(l []int32) []int32 {
	rand.Shuffle(len(l), func(i, j int) { l[i], l[j] = l[j], l[i] })
	return l
}

// randomMap is PlayerApocalypseMaze::RandomMap.
func (m *mazeState) randomMap(c *mazeConf) {
	m.cells = [mazeCells]mazeCell{}
	m.target = 0
	if m.bossFloor() { // RandomBigBoss
		kind, bossMap := rand.Int31n(c.maps), rand.Int31n(c.maps)
		m.cells[mazeBossAt-1] = mazeCell{cellStart, kind, 0, 1}
		m.cells[mazeBossAt] = mazeCell{typ: cellBoss, mapTyp: bossMap}
		if ids := c.insts[[2]int32{cellBoss, bossMap}]; len(ids) > 0 {
			m.cells[mazeBossAt].inst = pick(ids)
		}
		m.cell = mazeBossAt - 1
		return
	}
	exit := pick([]int32{4, 20, 24})
	m.cells[0] = mazeCell{typ: cellStart, pass: 1}
	m.cells[exit].typ = cellExit
	m.cell = 0

	// RandomRoute: a way to the exit that stays free
	on := map[int32]bool{}
	for _, i := range mazeWay(exit) {
		on[i] = true
	}
	var off, all []int32
	for i := int32(1); i < mazeCells; i++ {
		if !on[i] {
			off = append(off, i)
		}
		if i != exit {
			all = append(all, i)
		}
	}
	for _, i := range shuffled(off)[:min(between(c.blocked), len(off))] {
		m.cells[i].typ = cellBlocked
	}
	var kinds []int32 // the events may stand on the way and replace blocked cells
	for k, n := range c.kinds {
		for ; n > 0; n-- {
			kinds = append(kinds, cellCamp+int32(k))
		}
	}
	shuffled(kinds)
	for i, at := range shuffled(all)[:between(c.special)] {
		m.cells[at].typ = kinds[i]
	}
	kind := rand.Int31n(c.maps)
	var where, others []int32
	for i := range m.cells {
		m.cells[i].mapTyp = kind
		where = append(where, int32(i))
	}
	n := between(c.other)
	for k := int32(0); k < c.maps; k++ {
		for i := 0; k != kind && i < n; i++ {
			others = append(others, k)
		}
	}
	shuffled(where)
	for i, k := range shuffled(others)[:min(n, len(others))] {
		m.cells[where[i]].mapTyp = k
	}
	for i := range m.cells {
		c1 := &m.cells[i]
		switch c1.typ {
		case cellStart:
		case cellBlocked:
			c1.inst = pick(c.blockIDs)
		default:
			ids := c.insts[[2]int32{c1.typ, c1.mapTyp}]
			if len(ids) == 0 {
				log.Printf("gogs: oracle maze: no instance for cell type %d map %d", c1.typ, c1.mapTyp)
				continue
			}
			c1.inst = pick(ids)
		}
	}
}

// mazeWay is a random way from cell 0 to the exit: straight steps in random
// order; to a corner on the same side it goes up to 4 cells aside and back.
func mazeWay(exit int32) []int32 {
	row, col := exit/5, exit%5
	var steps []int32
	add := func(n, v int32) {
		for ; n > 0; n-- {
			steps = append(steps, v)
		}
	}
	add(row, 5)
	add(col, 1)
	side := int32(0)
	if row == 0 {
		side = 5
	} else if col == 0 {
		side = 1
	}
	if side != 0 {
		aside := 1 + rand.Int31n(4)
		add(aside, side)
		add(aside, -side)
	}
	shuffled(steps)
	if side != 0 { // never back before aside
		at := 0
		for i, v := range steps {
			switch v {
			case side:
				at++
			case -side:
				if at--; at < 0 {
					steps[i] = side
					for j := i + 1; j < len(steps); j++ {
						if steps[j] == side {
							steps[j] = -side
							break
						}
					}
					at += 2
				}
			}
		}
	}
	way, at := []int32{0}, int32(0)
	for _, v := range steps {
		at += v
		way = append(way, at)
	}
	return way
}

// monster is GetMonsterID: the floor's monster for a cell type (0: none).
func (c *mazeConf) monster(e *gamedata.Elements, level uint8, layer, cell int32) uint32 {
	if layer < 1 || layer > mazeLayerMax {
		return 0
	}
	var table uint32
	for i := 0; i < int(min(le32(c.monsters, 0xd0), mazeLevels)); i++ { // GetMonsterConfigID
		if l := uint32(level); l >= le32(c.monsters, 0xd4+8*i) && l <= le32(c.monsters, 0xd8+8*i) {
			table = le32(c.monsters, 8+4*(mazeStageOpen*mazeLevels+i))
			break
		}
	}
	r, err := e.GetByName("APOCALYPSE_MONSTER_CONFIG", table)
	if err != nil || len(r.Raw) < 8+8*mazeLayerMax {
		return 0
	}
	off := 8 + 8*int(layer-1)
	if layer%5 == 0 || cell == cellExit || cell == cellChest {
		off += 4
	}
	return le32(r.Raw, off)
}

// mazeChoice is a condition of an event cell: {condition, param[3]}.
type mazeChoice struct{ typ, a, b, c int32 }

func mazeChoices(e *gamedata.Elements, id int32) []mazeChoice {
	r, err := e.GetByName("APOCALYPSE_MYSTIC_CONFIG", uint32(id))
	if err != nil || len(r.Raw) < 24+5*20 {
		return nil
	}
	var out []mazeChoice
	for i := 0; i < int(min(le32(r.Raw, 20), 5)); i++ {
		g := func(off int) int32 { return int32(le32(r.Raw, 24+20*i+off)) }
		out = append(out, mazeChoice{g(4), g(8), g(12), g(16)})
	}
	return out
}

// ---- state of the roles ----

type roleMaze struct {
	mazeState
	mod    bool
	bad    bool // data it cannot read: left as it is
	coins0 bool // the coins of yesterday are still to be taken
	inside bool // in a fight: its buffs are on, its HP counts
}

type mazeSys struct {
	mu      sync.Mutex
	roles   map[int64]*roleMaze
	cleared map[int64]int64 // role -> daily begin of the last reset here (see instLimitOf)
	conf    *mazeConf
	loaded  bool
}

func (s *Server) mazeSt() *mazeSys {
	s.mazeOnce.Do(func() { s.maze = &mazeSys{roles: map[int64]*roleMaze{}, cleared: map[int64]int64{}} })
	return s.maze
}

// config needs mz.mu.
func (mz *mazeSys) config(s *Server) *mazeConf {
	if !mz.loaded {
		mz.loaded, mz.conf = true, mazeConfOf(s.elements())
	}
	return mz.conf
}

// of is the role's maze; a new day (OnDailyUpdate) takes the coins and the
// count of bought tickets. Needs mz.mu.
func (mz *mazeSys) of(p *Player) *roleMaze {
	if m := mz.roles[p.RoleID]; m != nil {
		return m
	}
	m := &roleMaze{mazeState: newMaze()}
	if p.info != nil {
		d := &p.info.Detail
		var ok bool
		if m.mazeState, ok = parseMaze(d.ApocalypseMazeData); !ok {
			m.bad = true
			log.Printf("gogs: role %d: maze data of %d bytes not read", p.RoleID, len(d.ApocalypseMazeData))
		}
		today := dailyBegin(time.Now())
		if !dailyBegin(time.Unix(int64(d.LastTimeDailyUpdate), 0)).Equal(today) && mz.cleared[p.RoleID] != today.Unix() {
			mz.cleared[p.RoleID] = today.Unix()
			m.refresh, m.buys, m.coins0, m.mod = 1, 0, true, len(d.ApocalypseMazeData) > 0
		}
	}
	mz.roles[p.RoleID] = m
	return m
}

func (s *Server) mazeSave(p *Player, v *roleData) {
	mz := s.mazeSt()
	mz.mu.Lock()
	defer mz.mu.Unlock()
	if m := mz.roles[p.RoleID]; m != nil && m.mod && !m.bad {
		v.Detail.ApocalypseMazeData = m.bytes()
	}
}

func (s *Server) mazeLeave(roleID int64) {
	mz := s.mazeSt()
	mz.mu.Lock()
	delete(mz.roles, roleID)
	mz.mu.Unlock()
}

// mazeInfo is SendClientData. Needs mz.mu.
func (s *Server) mazeInfo(p *Player, m *roleMaze) {
	w := newPkt(s2cMazeInfo).i32(m.hp).i32(m.layer).i32(m.cell).i32(m.refresh).i32(m.buys)
	m.lists(func(v int32) { w.i32(v) })
	s.invSend(p, w)
}

// mazeAllData: with get_all_data.
func (s *Server) mazeAllData(p *Player) {
	mz := s.mazeSt()
	mz.mu.Lock()
	defer mz.mu.Unlock()
	m := mz.of(p)
	if m.coins0 {
		m.coins0 = false
		s.repuAdd(p, repuMazeCoins, -s.repuOf(p, repuMazeCoins))
	}
	s.mazeInfo(p, m)
}

// repuOf is GetRegionReputation.
func (s *Server) repuOf(p *Player, id int) int32 {
	t := s.taskRole(p)
	st := s.taskSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(t.repu) < 4*id+4 {
		return 0
	}
	return int32(le32(t.repu, 4*id))
}

// repuAdd is ChangeRegionReputation. What is taken goes at once (so it cannot
// be spent twice); a gain is done by the gs code in skillhost.
func (s *Server) repuAdd(p *Player, id int, delta int32) {
	if delta == 0 {
		return
	}
	t := s.taskRole(p)
	st := s.taskSt()
	st.mu.Lock()
	local := delta < 0 || t.status != 1 || !s.taskOn()
	var data []byte
	if local && len(t.repu) == 264 {
		data = append([]byte(nil), t.repu...)
	}
	st.mu.Unlock()
	if local {
		if data == nil {
			return
		}
		v := int32(le32(data, 4*id)) + delta
		put32(data, 4*id, uint32(v))
		s.taskRepu(p, int32(id), v, 1, data)
		delta = 0 // skillhost: only the new snapshot
	}
	s.taskEvent(p, tevRepu, (&skillW{}).i32(int32(id)).i32(delta).b)
}

// ---- commands ----

func (s *Server) handleMazeCmd(p *Player, name string, data []byte) bool {
	size := map[string]int{"special_barrier_choose": 18, "choose_layer": 6, "buy_ticket": 10, "use_ticket": 6, "move_position": 6}[name]
	if size == 0 {
		return false
	}
	if len(data) != size {
		s.invError(p)
		return true
	}
	arg := func(i int) int32 { return int32(binary.LittleEndian.Uint32(data[2+4*i:])) }
	mz := s.mazeSt()
	mz.mu.Lock()
	defer mz.mu.Unlock()
	c := mz.config(s)
	if c == nil {
		s.invSend(p, newPkt(s2cErrorMessage).i32(errMazeOp).u8(0))
		return true
	}
	m := mz.of(p)
	var code, ev int32
	switch name {
	case "special_barrier_choose":
		code, ev = s.mazeChoose(p, m, arg(0), arg(1), arg(2), arg(3)), mazeReBarrier
	case "choose_layer":
		code, ev = s.mazeLayer(p, m, c, arg(0)), mazeReLayer
	case "buy_ticket":
		code, ev = s.mazeBuy(p, m, c, arg(0)), mazeReBuy
	case "use_ticket":
		code, ev = s.mazeUse(p, m, c, arg(0)), mazeReUse
	case "move_position":
		code, ev = m.move(arg(0)), mazeReMove
	}
	if code != 0 {
		s.count("maze.refused")
		s.invSend(p, newPkt(s2cErrorMessage).i32(code).u8(0))
		return true
	}
	m.mod = true
	s.count("maze." + name)
	s.mazeInfo(p, m)
	s.invSend(p, newPkt(s2cMazeRe).i32(ev).i32(0))
	return true
}

// next: cell i is a neighbour of the one the player is in (gs compares the
// numbers only, so the end of a row touches the start of the next one).
func (m *mazeState) next(i int32) bool {
	d := i - m.cell
	return d == 1 || d == -1 || d == 5 || d == -5
}

// move is MOVE_POSITION: back to a passed cell, or a fight cell is chosen.
func (m *mazeState) move(i int32) int32 {
	if i < 0 || i >= mazeCells {
		return errMazeOp
	}
	c := m.cells[i]
	if c.pass != 0 {
		m.cell = i
		return 0
	}
	if !m.next(i) {
		return errMazeOp
	}
	if m.hp <= 0 {
		return errMazeHP
	}
	switch c.typ {
	case cellFight, cellExit, cellChest, cellBoss:
		m.target = i
		return 0
	}
	return errMazeOp
}

func (s *Server) mazeMaxHP(p *Player) int32 {
	if s.combat == nil {
		return 0
	}
	a, _ := s.combat.actor(p.RoleID)
	return a.maxHP
}

func (s *Server) mazeTickets(p *Player, c *mazeConf) int64 {
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.itemCount(c.ticket)
}

const dropTypeMaze = 0x30 // DecItemAtBackpack of CHOOSE_LAYER and USE_TICKET

// mazeLayer is CHOOSE_LAYER: a new run with full HP on a floor up to the highest one.
func (s *Server) mazeLayer(p *Player, m *roleMaze, c *mazeConf, layer int32) int32 {
	top := s.repuOf(p, repuMazeLayer)
	if top == 0 {
		top = 1
		s.repuAdd(p, repuMazeLayer, 1)
	}
	hp := s.mazeMaxHP(p)
	if layer < 1 || layer > mazeLayerMax || layer > top || hp <= 0 || m.inside {
		return errMazeOp
	}
	if s.mazeTickets(p, c) < 1 {
		return errMazeTicket
	}
	if top-layer > c.layerDown {
		return errMazeLayer
	}
	s.takeItem(p, c.ticket, 1, dropTypeMaze, 0)
	m.layer, m.hp, m.refresh = layer, hp, 0
	m.buffs = [mazeBuffs][2]int32{}
	m.randomMap(c)
	log.Printf("gogs: role %d starts the maze on floor %d (highest %d), HP %d", p.RoleID, layer, top, hp)
	return 0
}

// mazeUse is USE_TICKET.
func (s *Server) mazeUse(p *Player, m *roleMaze, c *mazeConf, item int32) int32 {
	if item != c.ticket {
		return errMazeOp
	}
	if s.mazeTickets(p, c) < 1 {
		return errMazeTicket
	}
	s.takeItem(p, c.ticket, 1, dropTypeMaze, 0)
	m.refresh = 1
	return 0
}

// mazeBuy is BUY_TICKET: one ticket for cash, the price goes by the count of today.
func (s *Server) mazeBuy(p *Player, m *roleMaze, c *mazeConf, item int32) int32 {
	if item != c.ticket {
		return errMazeOp
	}
	if m.buys < 0 || int(m.buys) >= len(c.prices) {
		return errMazeBuyLimit
	}
	price := c.prices[m.buys]
	if price <= 0 || !s.taskReady(p) { // the item comes from the gs code in skillhost
		return errMazeOp
	}
	if !s.useCash(p, price) {
		return errMazeCash
	}
	m.buys++
	s.taskEvent(p, tevDeliver, (&skillW{}).u32(uint32(c.ticket)).u32(1).u8(1).b)
	log.Printf("gogs: role %d buys a maze ticket for %d cash (%d today)", p.RoleID, price, m.buys)
	return 0
}

// taskReady: the quests of the role are loaded, skillhost takes its events.
func (s *Server) taskReady(p *Player) bool {
	st := s.taskSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	t := st.roles[p.RoleID]
	return t != nil && t.status == 1 && s.taskOn()
}

// useCash is PlayerImpl::PlayerUseCash: PutRole writes cash used with the
// next serial (invSave), the client gets its cash.
func (s *Server) useCash(p *Player, n int32) bool {
	b := s.bagOf(p)
	b.mu.Lock()
	if n <= 0 || b.cash < n {
		b.mu.Unlock()
		return false
	}
	b.cash -= n
	b.cashUsed += n
	b.cashOps++
	cur := b.cash
	b.mu.Unlock()
	s.invSend(p, newPkt(s2cPlayerCash).i32(cur))
	return true
}

// mazeChoose is SPECIAL_BARRIER_CHOOSE: a choice of an event cell.
func (s *Server) mazeChoose(p *Player, m *roleMaze, i, id, choice, typ int32) int32 {
	if i < 0 || i >= mazeCells || !m.next(i) || m.cells[i].inst != id || m.cells[i].pass != 0 {
		return errMazeOp
	}
	if m.hp <= 0 {
		return errMazeHP
	}
	l := mazeChoices(s.elements(), id)
	if choice < 0 || int(choice) >= len(l) || l[choice].typ != typ {
		return errMazeOp
	}
	o := l[choice]
	maxHP := s.mazeMaxHP(p)
	pay := func(n int32) bool {
		if n < 0 || s.repuOf(p, repuMazeCoins) < n {
			return false
		}
		s.repuAdd(p, repuMazeCoins, -n)
		return true
	}
	switch o.typ {
	case 0: // a fight: the client makes the instance now
		m.target = i
		return 0
	case 1:
		m.addBuff(o.a, o.b)
	case 2:
		if m.hp < o.a {
			return errMazeHP
		}
		m.hp -= o.a
	case 3:
		if !pay(o.a) {
			return errMazeCoins
		}
		m.addBuff(o.b, o.c)
	case 4:
		if !pay(o.a) {
			return errMazeCoins
		}
		m.hp = min(m.hp+o.b, max(maxHP, m.hp))
	case 5:
		cost := o.a * (maxHP / 100)
		if m.hp < cost {
			return errMazeHP
		}
		m.hp -= cost
	case 6:
		if !pay(o.a) {
			return errMazeCoins
		}
		m.hp = min(m.hp+o.b*(maxHP/100), max(maxHP, m.hp))
	default:
		return errMazeOp
	}
	m.cell, m.cells[i].pass = i, 1
	return 0
}

// ---- the fights ----

// mazeInst is the part of InstanceManager::RequestCreateInstance for type 14:
// the floor's monster and its drop tables (GetMOnsterDropTID) for the
// instance of the chosen cell. mob 0: refused.
func (s *Server) mazeInst(p *Player, tid int32) (mob uint32, drops []uint32) {
	mz := s.mazeSt()
	mz.mu.Lock()
	defer mz.mu.Unlock()
	c := mz.config(s)
	m := mz.of(p)
	if c == nil || m.hp <= 0 || m.inside || m.target < 0 || m.target >= mazeCells {
		return 0, nil
	}
	e, cell := s.elements(), m.cells[m.target]
	ok := cell.inst == tid
	if cell.typ == cellCamp || cell.typ == cellShop || cell.typ == cellEvent {
		ok = false
		for _, o := range mazeChoices(e, cell.inst) {
			ok = ok || (o.typ == 0 && o.a == tid)
		}
	}
	if !ok || cell.pass != 0 {
		return 0, nil
	}
	mob = c.monster(e, s.world.snap(p).Level, m.layer, cell.typ)
	r, err := e.GetByName("MONSTER_CONFIG", mob)
	if err != nil || len(r.Raw) < monDropTable+12 {
		return 0, nil
	}
	for i := 0; i < 3; i++ {
		drops = append(drops, le32(r.Raw, monDropTable+4*i))
	}
	return mob, drops
}

const monDropTable = 804 // MONSTER_CONFIG id_drop_table

// mazeEnter: the role logs in inside a fight (PlayerEnterWorld): the HP of
// the run; the buffs follow the actor (mazeBuffsOn).
func (s *Server) mazeEnter(p *Player) {
	mz := s.mazeSt()
	mz.mu.Lock()
	defer mz.mu.Unlock()
	m := mz.of(p)
	m.inside = true
	if p.info != nil && m.hp > 0 {
		p.info.Detail.Hp = m.hp
	}
}

// mazeBuffsOn puts the buffs of the run on, after ADD_PLAYER. They are not
// saved with the role: they end with its stay in the instance.
func (s *Server) mazeBuffsOn(p *Player) {
	mz := s.mazeSt()
	mz.mu.Lock()
	defer mz.mu.Unlock()
	m := mz.roles[p.RoleID]
	if m == nil || !m.inside {
		return
	}
	for _, b := range m.buffs {
		if b[0] > 0 && b[1] > 0 {
			s.combat.link.send(0x15, (&skillW{}).i64(p.RoleID).u16(uint16(b[0])).u8(1))
		}
	}
}

// mazeOut: the role leaves the world of a fight (PlayerLeaveWorld), before it
// is saved: the HP it has, a fight less for each buff.
func (s *Server) mazeOut(p *Player) {
	mz := s.mazeSt()
	mz.mu.Lock()
	defer mz.mu.Unlock()
	m := mz.roles[p.RoleID]
	if m == nil || !m.inside {
		return
	}
	m.inside, m.mod = false, true
	if s.combat != nil && m.hp != 0 {
		if a, ok := s.combat.actor(p.RoleID); ok && a.known {
			m.hp = max(a.hp, 0)
		}
	}
	for i := range m.buffs {
		if b := &m.buffs[i]; b[0] > 0 && b[1] > 0 {
			if b[1]--; b[1] == 0 {
				b[0] = 0
			}
		}
	}
}

// mazeLost: the role left the fight by itself (PlayerLeaveInstance) or died:
// the run is over.
func (s *Server) mazeLost(p *Player) {
	mz := s.mazeSt()
	mz.mu.Lock()
	defer mz.mu.Unlock()
	if m := mz.roles[p.RoleID]; m != nil && m.inside {
		m.hp, m.mod = 0, true
		s.mazeInfo(p, m)
	}
}

// mazeWon is INSTANCE_SUCCESS_MOVE_POSITION, with the grade award.
func (s *Server) mazeWon(p *Player) {
	mz := s.mazeSt()
	mz.mu.Lock()
	defer mz.mu.Unlock()
	m := mz.roles[p.RoleID]
	c := mz.config(s)
	if m == nil || c == nil || !m.inside || m.target < 0 || m.target >= mazeCells {
		return
	}
	from := m.layer
	switch m.cells[m.target].typ {
	case cellBoss:
		m.refresh = 1
		pct := max(m.hp/max(s.mazeMaxHP(p)/100, 1), 1)
		for _, j := range c.jumps {
			if pct > j[0] && pct <= j[1] {
				m.layer = min(m.layer+j[2], mazeLayerMax)
				break
			}
		}
	case cellExit:
		m.layer = min(m.layer+1, mazeLayerMax)
		m.randomMap(c)
	default:
		m.cell, m.cells[m.target].pass = m.target, 1
	}
	if top := s.repuOf(p, repuMazeLayer); m.layer > top {
		s.repuAdd(p, repuMazeLayer, m.layer-top)
	}
	m.mod = true
	s.count("maze.won")
	s.mazeInfo(p, m)
	log.Printf("gogs: role %d won in the maze: floor %d -> %d, cell %d", p.RoleID, from, m.layer, m.cell)
}
