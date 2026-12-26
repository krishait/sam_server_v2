package gogs

import (
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"os"
	"slices"
)

// region.go: the event regions of a map (region.bytes in its folder) that
// change the world when a player walks in or out.
//
// Original gs (UERegionSet::Load, UERegion, RegionEvent::CreateEvent,
// EventRegionMan::Init, EventRegion::OnAttach / OnDetach): a region has a
// circle, a rectangle or a polygon, a controller id that switches the region
// itself on and off, a condition (level, buff, quest), a re-entrant flag
// (without it a player counts once until the region is switched on again), a
// limit of players inside, and events for entering and for leaving:
//
//	5 a skill buff while inside, 6 a spawn controller is switched on, 9 NPCs
//	for that player alone (exclusive.go).
//
// The skill buff lies on a player as long as one of his regions gives it (gs
// takes it off with any of them, so it was lost between two that overlap), and
// is not saved with the role.
//
// A condition is asked again every time: a player who no longer meets it (the
// quest is done) leaves the region without a step.
//
// The other events (music, camera, light, teleport arrows) are the client's.
// Quest zones ("reach region") are checked by skillhost (tasks.cpp).
//
// The client and the quests know a region with a controller only while it is on
// (WorldRegion): dyn_region_info with the ones that are on for a player who
// comes to the world, dyn_region_chg_info and skillhost op 0x2A when one
// changes. Regions of type 3 and 4 are the war of the guilds and the banquet
// (leaguewar.go), of type 5 the war of the camps (camp.go).

type regionEvent struct {
	typ int32
	id  int32   // 5: skill buff, 6: controller cid
	ids []int32 // 9: the areas (NPCArea.ID)
}

type mapRegion struct {
	id, ctrl  int32
	kind      int32 // 3 war of the guilds, 4 guild banquet (leaguewar.go), 5 war of the camps (camp.go)
	active    bool
	shape     int32 // 0 circle, 1 rectangle, 2 polygon
	pos       [3]float32
	radius    float32
	sizeX     float32
	sizeZ     float32
	low, high float32
	poly      [][2]float32
	req       [7]int32 // level, buff, its level, quest, quest state, re-entrant, player limit
	enter     []regionEvent
	leave     []regionEvent
	event     bool // an event region of gs (UERegionSet::Load): it has events, or is of type 3 to 5
}

const (
	regionEvBuff = 5
	regionEvCtrl = 6
	regionEvNPCs = 9

	regionWar     = 3
	regionBanquet = 4
	regionCamp    = 5
)

type regionReader struct {
	b   []byte
	o   int
	bad bool
}

func (r *regionReader) skip(n int) {
	if n < 0 || r.o+n > len(r.b) {
		r.bad = true
		return
	}
	r.o += n
}

func (r *regionReader) i32() int32 {
	o := r.o
	if r.skip(4); r.bad {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(r.b[o:]))
}

func (r *regionReader) f32() float32 { return math.Float32frombits(uint32(r.i32())) }

// text skips a string with its length in front.
func (r *regionReader) text() { r.skip(int(r.i32())) }

// event reads one RegionEvent; the ones of the client only are skipped.
func (r *regionReader) event(ver int32) regionEvent {
	e := regionEvent{typ: r.i32()}
	head := 0 // RegionEvent::Load
	if ver > 3 {
		head = 8
	}
	switch e.typ {
	case 1: // environment
		r.skip(head + 32)
		r.text()
		r.text()
		r.text()
		r.skip(36)
		if ver > 4 {
			r.skip(8)
		}
		if ver > 7 {
			r.skip(8)
		}
	case 2: // camera look at
		r.skip(head)
		r.text()
		r.skip(8)
		if ver > 6 {
			r.skip(12)
		}
	case 4: // dynamic building
		r.skip(head + 4)
		r.text()
		r.text()
		r.skip(20)
		r.text()
		r.skip(4)
		if ver > 2 {
			r.skip(8)
		}
	case 3: // camera animation
		r.skip(head)
		for n := r.i32(); n > 0 && !r.bad; n-- {
			r.text()
		}
		r.skip(4)
		if ver > 5 {
			r.skip(4)
		}
	case regionEvBuff:
		r.skip(head)
		e.id = r.i32()
		r.skip(4)
	case regionEvCtrl:
		r.skip(head)
		e.id = r.i32()
	case 7: // music
		r.skip(head + 8)
		r.text()
	case 8: // quest zone
		r.skip(head)
	case regionEvNPCs: // NPCs for the player alone
		r.skip(head)
		for n := r.i32(); n > 0 && !r.bad; n-- {
			e.ids = append(e.ids, r.i32())
		}
	case 10: // teleport
		r.skip(head + 12)
	}
	return e
}

func (r *regionReader) events(ver int32, g *mapRegion) []regionEvent {
	var out []regionEvent
	for n := r.i32(); n > 0 && !r.bad; n-- {
		g.event = true
		if e := r.event(ver); (e.typ == regionEvBuff || e.typ == regionEvCtrl) && e.id > 0 || e.typ == regionEvNPCs && len(e.ids) > 0 {
			out = append(out, e)
		}
	}
	return out
}

// deeds: the region does something on the server (including event regions that
// notify libtask via OnTaskPlayerEnterRegion / OnTaskPlayerLeaveRegion).
func (g *mapRegion) deeds() bool {
	return g.event
}

// loadRegions reads the event regions of a map and the ones that go on and off.
func loadRegions(path string) ([]*mapRegion, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r := &regionReader{b: b}
	ver := r.i32()
	n := r.i32()
	if r.bad || ver < 1 || ver > 8 {
		return nil, fmt.Errorf("region file version %d", ver)
	}
	var out []*mapRegion
	for ; n > 0 && !r.bad; n-- { // UERegion::Load
		g := &mapRegion{id: r.i32()}
		r.text()
		r.skip(4)
		g.shape = r.i32()
		g.kind = r.i32()
		g.pos = [3]float32{r.f32(), r.f32(), r.f32()}
		g.radius, g.sizeX, g.sizeZ, g.low, g.high = r.f32(), r.f32(), r.f32(), r.f32(), r.f32()
		for k := r.i32(); k > 0 && !r.bad; k-- {
			g.poly = append(g.poly, [2]float32{r.f32(), r.f32()})
		}
		r.skip(4) // priority
		g.ctrl = r.i32()
		g.active = r.i32() != 0
		for i := range g.req {
			g.req[i] = r.i32()
		}
		g.event = g.kind >= regionWar && g.kind <= regionCamp
		g.enter = r.events(ver, g)
		g.leave = r.events(ver, g)
		r.events(ver, g)
		if g.event || g.ctrl != 0 {
			out = append(out, g)
		}
	}
	if r.bad {
		return out, fmt.Errorf("region file cut off")
	}
	if r.o != len(b) {
		return out, fmt.Errorf("region file: %d bytes left", len(b)-r.o)
	}
	return out, nil
}

// inside is RegionGeometry::IsPointIn with the height range of the region.
func (g *mapRegion) inside(x, y, z float32) bool {
	switch g.shape {
	case 0:
		dx, dz := x-g.pos[0], z-g.pos[2]
		return dx*dx+dz*dz <= g.radius*g.radius
	case 1:
		return x >= g.pos[0]-g.sizeX/2 && x <= g.pos[0]+g.sizeX/2 && z >= g.pos[2]-g.sizeZ/2 && z <= g.pos[2]+g.sizeZ/2
	}
	in := false
	for i, j := 0, len(g.poly)-1; i < len(g.poly); j, i = i, i+1 {
		a, b := g.poly[i], g.poly[j]
		if (a[1] > z) != (b[1] > z) && x < (b[0]-a[0])*(z-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// ---- players in the regions ----

// regionState is a region of a world with who is inside.
type regionState struct {
	g       *mapRegion
	on      bool
	inside  map[int64]bool
	history map[int64]bool         // who has been inside since it was switched on
	alone   map[int64][]*spawnArea // exclusive.go: the NPCs of the players inside
	buffs   []uint16               // the skill buffs of its events
	war     *warZone               // leaguewar.go
	feast   *warFeast              // leaguefeast.go
	camp    *campWar               // camp.go
}

func (n *npcSystem) loadRegions(w *npcWorld, file string) {
	gs, err := loadRegions(file)
	if err != nil && !os.IsNotExist(err) {
		log.Printf("gogs: world %d regions: %v", w.tid, err)
	}
	for _, g := range gs {
		r := &regionState{g: g, on: g.active, inside: map[int64]bool{}, history: map[int64]bool{}, alone: map[int64][]*spawnArea{}}
		for _, e := range g.enter {
			if e.typ == regionEvBuff && e.id > 0 && e.id <= math.MaxUint16 {
				r.buffs = append(r.buffs, uint16(e.id))
			}
		}
		switch g.kind {
		case regionWar:
			r.war = newWarZone()
		case regionBanquet:
			r.feast = &warFeast{}
		case regionCamp:
			r.camp = newCampWar()
		}
		w.regions = append(w.regions, r)
	}
	n.act(func(s *Server) { s.regionStates(w.tid) })
}

// regionSpawn: a controller switches its regions too (WorldImpl::OnSpawnActive
// -> EventRegionMan and WorldRegion). league: the guild whose mine did it, 0
// for the others. Caller holds n.mu.
func (n *npcSystem) regionSpawn(w *npcWorld, cid int32, on bool, league int64) {
	var ids []int32
	for _, r := range w.regions {
		if r.g.ctrl != cid || cid == 0 || r.on == on {
			continue
		}
		n.warActivate(w, r, on, league)
		r.on, r.history = on, map[int64]bool{}
		ids = append(ids, r.g.id)
	}
	if len(ids) == 0 {
		return
	}
	n.act(func(s *Server) {
		tid := s.mapTid(w.tid)
		p := newPkt(s2cRegionChange).i32(tid).u8(uint8(b2i(on))).u16(uint16(len(ids)))
		for _, id := range ids {
			p.i32(id)
		}
		for _, v := range s.world.Players() {
			if v.WorldTid == w.tid {
				if o := s.world.Get(v.RoleID); o != nil && s.world.isReady(o) {
					s.invSend(o, p)
				}
			}
		}
		s.regionStates(w.tid)
	})
}

const (
	s2cRegionInfo   = 95 // dyn_region_info {i32 map, u16 n, n * i32 region that is on}
	s2cRegionChange = 96 // dyn_region_chg_info {i32 map, u8 on, u16 n, n * i32 region}
	s2cSceneInfo    = 243
)

// regionStates tells skillhost which regions of a world are on, for the quests
// "in region": op 0x2A {i32 map, u16 n, n * {i32 region, u8 on}}. The copies of
// a map are one world there, so only a map without copies has them.
func (s *Server) regionStates(world int32) {
	if s.combat == nil || s.mapTid(world) != world {
		return
	}
	n := s.npcs
	n.mu.Lock()
	k, w := 0, &skillW{}
	if o := n.worlds[world]; o != nil {
		for _, r := range o.regions {
			if r.g.ctrl != 0 {
				k++
				w.i32(r.g.id).u8(uint8(b2i(r.on)))
			}
		}
	}
	n.mu.Unlock()
	if k > 0 {
		s.combat.link.send(0x2A, (&skillW{}).i32(world).u16(uint16(k)).raw(w.b))
	}
}

// regionAll: skillhost is there (again).
func (s *Server) regionAll() {
	if s.npcs == nil {
		return
	}
	s.npcs.mu.Lock()
	var l []int32
	for tid := range s.npcs.worlds {
		l = append(l, tid)
	}
	s.npcs.mu.Unlock()
	for _, tid := range l {
		s.regionStates(tid)
	}
}

// regionCame: the player is in another world now (PlayerImpl::PlayerEnterMap):
// the regions that are on and the guild that owns the map.
func (s *Server) regionCame(p *Player, world int32) {
	n := s.npcs
	n.mu.Lock()
	var ids []int32
	if w := n.worlds[world]; w != nil {
		for _, r := range w.regions {
			if r.g.ctrl != 0 && r.on {
				ids = append(ids, r.g.id)
			}
		}
	}
	n.mu.Unlock()
	s.homeShowSigns(world, p) // home.go
	tid := s.mapTid(world)
	k := newPkt(s2cRegionInfo).i32(tid).u16(uint16(len(ids)))
	for _, id := range ids {
		k.i32(id)
	}
	s.invSend(p, k)
	s.invSend(p, newPkt(s2cSceneInfo).u8(0).i64(s.mapOwner(tid))) // the client does not use the PK mask
}

// regionAskBuff marks a skill buff among the quests of askQuests: the answer is
// its level plus one, 0 without it.
const regionAskBuff = math.MinInt32

// meets is EventRegion::IsEventReqSuc.
func (n *npcSystem) meets(r *regionState, role int64, p npcAIPlayer) bool {
	q := r.g.req
	return r.warMeets(p) && int32(p.level) >= q[0] &&
		(q[1] == 0 || int32(n.quests[role][q[1]|regionAskBuff]) > q[2]) &&
		(q[3] == 0 || n.questIs(role, q[3], q[4])) // exclusive.go
}

// mayEnter is the rest of PlayerEventRegion::GetValidRegions for a newcomer.
func (r *regionState) mayEnter(role int64) bool {
	q := r.g.req
	if q[5] == 0 && r.history[role] {
		return false
	}
	return q[6] <= 0 || len(r.inside) < int(q[6])
}

// regionSyncTask delivers OnTaskPlayerEnterRegion for any event regions the
// player is already standing inside when quests finish loading.
func (s *Server) regionSyncTask(p *Player) {
	if s.npcs == nil || p == nil {
		return
	}
	s.npcs.mu.Lock()
	inMap := s.npcs.regionIn != nil
	if inMap {
		_, inMap = s.npcs.regionIn[p.RoleID]
	}
	s.npcs.mu.Unlock()
	if !inMap {
		s.regionBeat()
		s.npcFlush()
		return
	}
	s.npcs.mu.Lock()
	var ids []int32
	for _, w := range s.npcs.worlds {
		for _, r := range w.regions {
			if r.g.event && r.inside[p.RoleID] {
				ids = append(ids, r.g.id)
			}
		}
	}
	s.npcs.mu.Unlock()
	for _, id := range ids {
		s.taskRegion(p, id, true)
	}
}

// regionBeat is PlayerEventRegion for all players, once a second.
func (s *Server) regionBeat() {
	if s.npcs == nil {
		return
	}
	people := s.aiPeople()
	for role, world := range s.npcs.moved(people) {
		if p := s.world.Get(role); p != nil {
			s.regionCame(p, world)
		}
	}
	s.askQuests(s.npcs.regionTick(people))
	s.warBeat(people) // leaguewar.go
}

// regionNew: the player logged in, his client knows no regions yet.
func (n *npcSystem) regionNew(role int64) {
	if n != nil {
		n.mu.Lock()
		delete(n.regionIn, role)
		n.mu.Unlock()
	}
}

// moved lists who is in another world than a beat before.
func (n *npcSystem) moved(people map[int64]npcAIPlayer) map[int64]int32 {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := map[int64]int32{}
	if n.regionIn == nil {
		n.regionIn = map[int64]int32{}
	}
	for role := range n.regionIn {
		if _, ok := people[role]; !ok {
			delete(n.regionIn, role)
		}
	}
	for role, p := range people {
		if was, ok := n.regionIn[role]; (!ok || was != p.world) && n.worlds[p.world] != nil {
			n.regionIn[role], out[role] = p.world, p.world
		}
	}
	return out
}

// regionTick returns the quests to ask skillhost about, by role.
func (n *npcSystem) regionTick(people map[int64]npcAIPlayer) map[int64][]int32 {
	n.mu.Lock()
	defer n.mu.Unlock()
	ask := map[int64][]int32{}
	buffs := map[int64][]uint16{} // the roles whose region buffs may change
	if n.ext != nil {
		n.ext.people = people
	}
	for _, w := range n.worlds {
		for _, r := range w.regions {
			if !r.g.deeds() {
				continue
			}
			var gone, came []int64
			for role := range r.inside {
				p, ok := people[role]
				if !ok || !r.on || p.dead || p.world != w.tid || !r.g.holds(p) || !n.meets(r, role, p) {
					gone = append(gone, role)
				}
			}
			if r.on {
				for role, p := range people {
					if p.world != w.tid || p.dead || !r.g.holds(p) {
						continue
					}
					if q := r.g.req[3]; q != 0 && !slices.Contains(ask[role], q) {
						ask[role] = append(ask[role], q)
					}
					if q := r.g.req[1]; q != 0 && !slices.Contains(ask[role], q|regionAskBuff) {
						ask[role] = append(ask[role], q|regionAskBuff)
					}
					if !r.inside[role] && n.meets(r, role, p) && r.mayEnter(role) {
						came = append(came, role)
					}
				}
			}
			for _, role := range gone {
				delete(r.inside, role)
				buffs[role] = append(buffs[role], r.buffs...)
				n.regionEvents(w, role, r.g.leave)
				n.aloneEnd(w, r, role)
				n.warLeave(r, role)
				if r.g.event {
					id := r.g.id
					role := role
					n.act(func(s *Server) {
						if p := s.world.Get(role); p != nil {
							s.taskRegion(p, id, false)
						}
					})
				}
			}
			for _, role := range came {
				r.inside[role], r.history[role] = true, true
				buffs[role] = append(buffs[role], r.buffs...)
				n.regionEvents(w, role, r.g.enter)
				n.aloneBegin(w, r, role)
				n.warEnter(w, r, role, people[role])
				if r.g.event {
					id := r.g.id
					role := role
					n.act(func(s *Server) {
						if p := s.world.Get(role); p != nil {
							s.taskRegion(p, id, true)
						}
					})
				}
			}
		}
	}
	for role, l := range buffs {
		if len(l) > 0 {
			n.regionBuffs(role, l)
		}
	}
	n.questsAsked(ask)
	return ask
}

// buffsOf lists the skill buffs of the regions a player is in.
func (n *npcSystem) buffsOf(role int64) []uint16 {
	var l []uint16
	for _, w := range n.worlds {
		for _, r := range w.regions {
			if len(r.buffs) > 0 && r.inside[role] {
				l = append(l, r.buffs...)
			}
		}
	}
	return l
}

// regionBuffs puts on or takes off the skill buffs of l, by the regions the
// player is in now. Caller holds n.mu.
func (n *npcSystem) regionBuffs(role int64, l []uint16) {
	has := n.buffsOf(role)
	slices.Sort(l)
	for _, b := range slices.Compact(l) {
		on := slices.Contains(has, b)
		n.act(func(s *Server) {
			what := uint8(1)
			if on {
				what = 0
			}
			s.skillBuff(role, b, what)
		})
	}
}

// regionEnter: skillhost has the player anew, so his region buffs too.
func (s *Server) regionEnter(p *Player) {
	n := s.npcs
	if n == nil {
		return
	}
	n.mu.Lock()
	l := n.buffsOf(p.RoleID)
	n.mu.Unlock()
	for _, b := range l {
		s.skillBuff(p.RoleID, b, 0)
	}
}

func (g *mapRegion) holds(p npcAIPlayer) bool {
	return p.y >= g.low && p.y <= g.high && g.inside(p.x, p.y, p.z)
}

func (n *npcSystem) regionEvents(w *npcWorld, role int64, evs []regionEvent) {
	for _, e := range evs {
		if e.typ == regionEvCtrl {
			n.activeSpawn(w, e.id, true)
		}
	}
}
