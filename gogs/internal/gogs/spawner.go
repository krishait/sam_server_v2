package gogs

import (
	"fmt"
	"math"
	"time"

	"samnet/internal/gamedata"
)

// spawner.go (2026-12-22): spawn controllers that are switched on and off
// while the world runs: the waves of an instance, the bosses that come when
// the ones before are dead, walls and doors made of monsters.
//
// Original gs (SpawnerCtrl, BaseSpawner, World::ActiveSpawn / TriggerSpawn):
//
//   - An area or mine area of objgen.bytes with iCtrlKey belongs to that
//     controller; without one it is always on. Controllers with Actived are
//     switched on at the start, an instance also turns its create_control_id on.
//     The rest wait for ActiveSpawn(cid, on): a script (AIOBJ:ActiveSpawner),
//     a trigger (op 16), a mine (MINE_CONFIG activate / deactivate_controller),
//     an event region (region.go).
//   - Switching on: nothing when it is on already; after the controller's
//     wait beats (1 s each) all its areas are filled. With a stop time it
//     goes off by itself that many beats later.
//   - Switching off: the areas are cleared, living monsters and corpses.
//   - A controller with the repeat flag makes another batch each time it is
//     switched on; those monsters do not come back and stay when it goes off.
//   - A dead monster comes back only when its area has auto revive, is still
//     filled by the same batch and has not made iMaxNum monsters yet.
//   - iLifeTime of an area: seconds until its monsters go.
//   - The generator's aggression: 1 makes the monster aggressive, 2 peaceful,
//     0 leaves it to the template. npc type 0 is a monster package.
//
//   - Opening and closing times (Crontab): the minute in which the clock
//     reaches them. A line that starts later than that waits for the next time.
//     In the data only map c31 has opening times that are switched on; the ones
//     of the world bosses (12:10, 20:10, 22:10) carry the flag "invalid": the
//     script of a monster of the map opens them (policy153.lua and others, with
//     the hour of the line), here only their closing time counts.

// spawnCtrl is a SpawnerCtrl of a world.
type spawnCtrl struct {
	c      gamedata.Controller
	off    bool // [SpawnController] disable of the line
	active bool
	filled bool // its areas are filled
	wait   int  // beats until they are (0: none)
	stop   int  // beats until it goes off (0: never)
	areas  []*spawnArea
	mines  []*spawnMine
}

// spawnArea is a BaseSpawner: one area and what came out of it.
type spawnArea struct {
	a     *gamedata.NPCArea
	dir   uint8
	ctrl  *spawnCtrl // nil: always on
	on    bool       // its monsters come back
	epoch int        // the batch: monsters of an older one do not come back
	made  int32      // monsters made by this batch (iMaxNum)
	owner int64      // exclusive.go: only for this player (0: for all)
}

// spawnMine is a mine area of a world.
type spawnMine struct {
	a    *gamedata.MineArea
	more []*gamedata.MineArea // the other places of its mines (Attach)
	wall *gamedata.DynObj     // walls.go: a dynamic object instead of mines (a is nil)
	ctrl *spawnCtrl
	on   bool
}

// loadSpawners fills a new world: everything that is on at the start.
// Caller holds n.mu.
func (n *npcSystem) loadSpawners(w *npcWorld, g *gamedata.ObjGen, walls []gamedata.DynObj) {
	w.ctrls = map[int32]*spawnCtrl{}
	w.alone, w.spots = map[int32]*gamedata.NPCArea{}, map[int32]*gamedata.NPCArea{}
	byID := map[int32]*spawnCtrl{}
	var order []*spawnCtrl
	for _, c := range g.Controllers {
		sc := &spawnCtrl{c: c, off: n.disabled[c.CID]}
		byID[c.ID] = sc
		order = append(order, sc)
		if w.ctrls[c.CID] == nil {
			w.ctrls[c.CID] = sc
		}
	}
	places := map[int32]*gamedata.MineArea{} // ObjGenMan::GetMineAttachArea
	for i := range g.MineAreas {
		if a := &g.MineAreas[i]; a.Place {
			places[a.ID] = a
		}
	}
	for i := range g.MineAreas { // mine.go: the same controller rules as NPC areas
		m := &spawnMine{a: &g.MineAreas[i]}
		if m.a.Place {
			continue
		}
		for _, id := range m.a.Attach {
			if a := places[id]; a != nil {
				m.more = append(m.more, a)
			}
		}
		if id := m.a.CtrlID; id != 0 {
			if m.ctrl = byID[id]; m.ctrl == nil {
				w.skipped["mine area: no controller"]++
				continue
			}
			m.ctrl.mines = append(m.ctrl.mines, m)
		} else {
			m.on = true
		}
		w.mines = append(w.mines, m)
	}
	for i := range walls { // walls.go
		m := &spawnMine{wall: &walls[i], on: walls[i].CtrlID == 0}
		if !m.on {
			if m.ctrl = byID[m.wall.CtrlID]; m.ctrl == nil {
				w.skipped["walls: no controller"]++
				continue
			}
			m.ctrl.mines = append(m.ctrl.mines, m)
		}
		w.mines = append(w.mines, m)
	}
	for i := range g.Areas {
		a := &g.Areas[i]
		if a.AttachID != 0 {
			w.spots[a.AttachID] = a
		}
		if len(a.Gens) == 0 {
			continue
		}
		sa := &spawnArea{a: a, dir: dirByte(a.Dir)}
		if a.Exclusive&0xff != 0 && a.ID != 0 { // SpawnerManager::InsertSpawner: no controller has it
			w.alone[a.ID] = a
			w.skipped["areas: for one player"]++
			continue
		}
		if a.CtrlID != 0 {
			if sa.ctrl = byID[a.CtrlID]; sa.ctrl == nil {
				w.skipped["no controller"]++
				continue
			}
		}
		if w.inst != nil && n.instMarker(w, sa) { // instance.go
			w.skipped["instance marker"]++
			continue
		}
		if w.inst == nil && n.mazeWorlds[w.tid] && a.Gens[0].NPCType == 1 && n.tmpl(a.Gens[0].TID, false).roleInWar == roleBornPlace {
			w.entries = append(w.entries, place{w.tid, a.Pos[0], a.Pos[1], a.Pos[2], sa.dir}) // ChaosMazeWorldImpl::RecordEntryPos
			w.skipped["born places"]++
			continue
		}
		if sa.ctrl != nil {
			sa.ctrl.areas = append(sa.ctrl.areas, sa)
			continue
		}
		sa.on, sa.epoch = true, 1
		n.fillArea(w, sa, false)
	}
	for _, sc := range order {
		start := sc.c.Actived != 0 || (w.inst != nil && w.inst.ctrl != 0 && sc.c.CID == w.inst.ctrl)
		switch {
		case sc.off:
			w.skipped["areas: controller off in ext conf"] += len(sc.areas)
		case start:
			n.ctrlOn(w, sc)
		default:
			w.skipped["areas: controller waits"] += len(sc.areas)
		}
	}
}

// fillArea makes the monsters of an area. loose: a batch of a repeating
// controller, not tracked by the area. Caller holds n.mu.
func (n *npcSystem) fillArea(w *npcWorld, sa *spawnArea, loose bool) {
	kind := sa.a.Gens[0].NPCType
	if kind < 0 || kind > 2 {
		w.skipped[fmt.Sprintf("npc type %d", kind)]++
		return
	}
	for _, gen := range sa.a.Gens {
		for i := uint32(0); i < gen.Num; i++ {
			tid := gen.TID
			if kind == 0 && w.inst != nil && w.inst.packs[gen.TID] != 0 {
				tid = w.inst.packs[gen.TID]
			} else if kind == 0 { // a monster package
				if tid = n.monsterFromPack(int32(gen.TID)); tid == 0 {
					continue
				}
			}
			if n.newAreaNPC(w, sa, gen, tid, kind == 2, loose) == nil {
				w.skipped["no template"]++
				break
			}
		}
	}
}

// newAreaNPC is NPCSpawner::CreateMobBase for one monster of an area.
func (n *npcSystem) newAreaNPC(w *npcWorld, sa *spawnArea, gen gamedata.NPCGen, tid uint32, service, loose bool) *NPC {
	t := n.tmpl(tid, service)
	if !service {
		t, _ = n.instMob(w, tid, t, nil) // npc_level.go
	}
	if !t.ok {
		return nil
	}
	w.index = w.index%(summonIndexBase-1) + 1
	x, y, z, onTerrain := n.genPos(w, sa.a, gen.OffsetTerrain)
	o := &NPC{ID: npcID(w.tid, w.index), TID: tid, World: w.tid, X: x, Y: y, Z: z, Dir: sa.dir,
		Seed: uint16(n.rnd.Intn(1 << 16)), Level: t.level, Faction: t.faction, Stand: sa.a.Stand,
		MaxHP: w.mobHP(t.hp), Service: t.service, AreaID: sa.a.ID, hideInWar: t.hideInWar,
		Strong: t.strongMin + (t.strongMax-t.strongMin)*n.rnd.Float32()}
	n.initMover(o, t, onTerrain, gen.OffsetTerrain) // npc_move.go
	gen.TID = tid
	o.cb = n.spawnInfo(sa.a, gen, t, w.index) // npc_combat.go
	if o.cb.raw != nil {
		_, o.cb.raw = n.instMob(w, tid, t, o.cb.raw)
		o.cb.raw = genAggr(o.cb.raw, gen.Aggr)
		o.cb.hp = o.MaxHP // with the HP ratio of the instance
		o.noHit = !n.hittable(o)
	}
	if gen.Path > 0 {
		n.setPath(w, o, gen.Path, int(gen.Loop), gen.Speed != 0) // npc_path.go
	}
	o.cb.gen = gen
	if !loose {
		o.sa, o.epoch, o.owner = sa, sa.epoch, sa.owner
		sa.made++
	}
	if sa.a.LifeTime > 0 {
		o.until = n.now().Add(time.Duration(sa.a.LifeTime) * time.Second)
	}
	n.place(w, o)
	return o
}

// genAggr puts the generator's aggression into the template (LoadNPCEntry).
func genAggr(raw []byte, aggr uint32) []byte {
	if len(raw) < 244 || (aggr != 1 && aggr != 2) {
		return raw
	}
	v := byte(0)
	if aggr == 1 {
		v = 1
	}
	if (le32(raw, 240) != 0) == (v != 0) {
		return raw
	}
	raw = append([]byte{}, raw...)
	raw[240], raw[241], raw[242], raw[243] = v, 0, 0, 0
	return raw
}

// place puts an NPC into its world. Caller holds n.mu.
func (n *npcSystem) place(w *npcWorld, o *NPC) {
	o.cell = cellKey{world: w.tid, cx: int32(math.Floor(float64(o.X / n.radius))), cz: int32(math.Floor(float64(o.Z / n.radius)))}
	w.npcs[o.ID] = o
	w.cells[o.cell] = append(w.cells[o.cell], o)
	n.dirty(w.tid)
}

// removeLocked takes an NPC off the map; the players who saw it get
// object_disappear from npcFlush. Caller holds n.mu.
func (n *npcSystem) removeLocked(w *npcWorld, o *NPC) {
	if w.npcs[o.ID] != o {
		return
	}
	delete(w.npcs, o.ID)
	cell := w.cells[o.cell]
	for i, v := range cell {
		if v == o {
			w.cells[o.cell] = append(cell[:i:i], cell[i+1:]...)
			break
		}
	}
	var roles []int64
	for role, ids := range n.seen {
		if ids[o.ID] {
			delete(ids, o.ID)
			roles = append(roles, role)
		}
	}
	if n.ext != nil {
		delete(n.ext.states, o.ID)
	}
	if w.names[o.nameID] == o.ID {
		delete(w.names, o.nameID)
	}
	id := o.ID
	n.act(func(s *Server) {
		for _, role := range roles {
			if p := s.world.Get(role); p != nil {
				s.sendCmd(p, "object_disappear", map[string]any{"idObj": id})
			}
		}
		if s.combat != nil {
			s.combat.remove(id)
		}
	})
}

// ---- controllers ----

// activeSpawn is World::ActiveSpawn. Caller holds n.mu and calls npcFlush.
func (n *npcSystem) activeSpawn(w *npcWorld, cid int32, on bool) { n.activeSpawnBy(w, cid, on, 0) }

// activeSpawnBy: league is the guild whose mine did it (leaguemine.go).
func (n *npcSystem) activeSpawnBy(w *npcWorld, cid int32, on bool, league int64) {
	if w.inst != nil { // InstanceWorldImpl::OnSpawnActive: revive places
		for i := range w.inst.reborn {
			if w.inst.reborn[i].cid == cid && cid != 0 {
				w.inst.reborn[i].on = on
			}
		}
	}
	n.regionSpawn(w, cid, on, league) // region.go
	sc := w.ctrls[cid]
	if sc == nil || sc.off {
		return
	}
	if on {
		n.ctrlOn(w, sc)
	} else {
		n.ctrlOff(w, sc)
	}
}

// ctrlOn is SpawnerCtrl::BeginSpawn.
func (n *npcSystem) ctrlOn(w *npcWorld, sc *spawnCtrl) {
	if sc.c.Repeat != 0 { // SingleActive
		for _, sa := range sc.areas {
			n.fillArea(w, sa, true)
		}
		return
	}
	if sc.active {
		return
	}
	sc.active, sc.stop = true, int(max(sc.c.Stop, 0))
	if sc.wait = int(max(sc.c.Wait, 0)); sc.wait == 0 {
		n.ctrlFill(w, sc)
	}
}

func (n *npcSystem) ctrlFill(w *npcWorld, sc *spawnCtrl) {
	sc.filled = true
	for _, sa := range sc.areas {
		sa.on, sa.made = true, 0
		sa.epoch++
		n.fillArea(w, sa, false)
	}
	for _, m := range sc.mines {
		m.on = true
		tid, m := w.tid, m
		n.act(func(s *Server) { s.mineAreaOn(tid, m) }) // mine.go
	}
}

// ctrlOff is SpawnerCtrl::StopSpawn: the areas are cleared.
func (n *npcSystem) ctrlOff(w *npcWorld, sc *spawnCtrl) {
	if !sc.active {
		return
	}
	sc.active, sc.wait, sc.stop = false, 0, 0
	if !sc.filled {
		return
	}
	sc.filled = false
	gone := map[*spawnArea]bool{}
	for _, sa := range sc.areas {
		sa.on = false
		gone[sa] = true
	}
	n.clearAreas(w, gone)
	for _, m := range sc.mines {
		m.on = false
		tid, m := w.tid, m
		n.act(func(s *Server) { s.mineAreaOff(tid, m) })
	}
}

// clearAreas removes everything the areas made. Caller holds n.mu.
func (n *npcSystem) clearAreas(w *npcWorld, gone map[*spawnArea]bool) {
	var list []*NPC
	for _, o := range w.npcs {
		if gone[o.sa] {
			list = append(list, o)
		}
	}
	for _, o := range list {
		n.removeLocked(w, o)
	}
}

// spawnBeat is the 1 s heartbeat of the controllers and the life times.
func (n *npcSystem) spawnBeat(now time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, w := range n.worlds {
		for _, sc := range w.ctrls {
			if sc.off {
				continue
			}
			if !sc.active {
				if sc.c.AtInvalid == 0 && dueAt(sc.c.At, now, sc.c.Range) {
					n.ctrlOn(w, sc)
				}
				continue
			}
			if sc.c.StInvalid == 0 && dueAt(sc.c.St, now, 0) {
				n.ctrlOff(w, sc)
				continue
			}
			if !sc.filled {
				if sc.wait--; sc.wait <= 0 {
					n.ctrlFill(w, sc)
				}
				continue
			}
			if sc.stop > 0 {
				if sc.stop--; sc.stop == 0 {
					n.ctrlOff(w, sc)
				}
			}
		}
		var old []*NPC
		for _, o := range w.npcs {
			if !o.until.IsZero() && now.After(o.until) && !o.cb.dead {
				old = append(old, o)
			}
		}
		for _, o := range old {
			n.bossGone(o) // leaguemine.go
			n.removeLocked(w, o)
			n.respawnLater(o) // the spawner takes it back as a dead one
		}
	}
}

// dueAt is Crontab::CheckTime <= 0 for {year, month from 0, weekday from
// Sunday, day, hour, minute}, below 0 is any. within: seconds that a time stays
// due (gs CheckTime2, over a minute only).
func dueAt(at [6]int32, now time.Time, within int32) bool {
	if at[5] < 0 { // gs asserts a minute
		return false
	}
	for back := time.Duration(0); ; back += time.Minute {
		t := now.Add(-back)
		ok := true
		for i, v := range [6]int{t.Year(), int(t.Month()) - 1, int(t.Weekday()), t.Day(), t.Hour(), t.Minute()} {
			ok = ok && (at[i] < 0 || int(at[i]) == v)
		}
		if ok {
			return true
		}
		if within <= 60 || back+time.Minute >= time.Duration(within)*time.Second {
			return false
		}
	}
}

// mayRespawn is MobsSpawner::Reclaim. Caller holds n.mu.
func (o *NPC) mayRespawn() bool {
	sa := o.sa
	return sa != nil && sa.on && sa.epoch == o.epoch && sa.a.AutoRevive != 0 && (sa.a.MaxNum <= 0 || sa.made < sa.a.MaxNum)
}

// respawnLater starts the respawn timer of an NPC that is gone.
func (n *npcSystem) respawnLater(o *NPC) {
	if !o.mayRespawn() {
		return
	}
	n.act(func(s *Server) { time.AfterFunc(o.cb.refresh, func() { s.npcRespawn(o) }) })
}

// ---- what a locked step leaves to do ----

// act keeps a step that needs the server (packets, skillhost) for npcFlush.
// Caller holds n.mu.
func (n *npcSystem) act(f func(*Server)) { n.acts = append(n.acts, f) }

// dirty: new NPCs in this world, its players look around in npcFlush.
func (n *npcSystem) dirty(world int32) {
	if n.changed == nil {
		n.changed = map[int32]bool{}
	}
	n.changed[world] = true
}

// npcFlush runs what the steps under n.mu left to do, in their order.
func (s *Server) npcFlush() {
	n := s.npcs
	if n == nil {
		return
	}
	for {
		n.mu.Lock()
		acts, changed := n.acts, n.changed
		n.acts, n.changed = nil, nil
		n.mu.Unlock()
		if len(acts) == 0 && len(changed) == 0 {
			return
		}
		for w := range changed {
			s.summonShow(w)
		}
		for _, f := range acts {
			f(s)
		}
	}
}

// triggerSpawn switches a controller from outside the NPC beats.
func (s *Server) triggerSpawn(world, cid int32, on bool) {
	n := s.npcs
	if n == nil || cid <= 0 {
		return
	}
	n.mu.Lock()
	if w := n.worlds[world]; w != nil {
		n.activeSpawn(w, cid, on)
	}
	n.mu.Unlock()
	s.npcFlush()
}
