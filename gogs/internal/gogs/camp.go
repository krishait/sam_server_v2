package gogs

import (
	"log"
	"math"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// camp.go: the war of the two camps on map 186 (gs CampWorldManager,
// CampWorldImpl, CampPlayerImpl, FactionWarEventRegion; CAMP_BATTLE_CONFIG).
//
// The way in: C2S enter_camp -> CommonCommand 20 to ctrl, which asks the cross
// server; its ctrl takes an open instance or asks a line for one with the rpc
// InstanceCreate (From 4, platform 10), then the player comes with login type
// 28. Anybody of a camp may come and go while the instance is there: until an
// hour after the end of the day of the war, then 30 s, then 20 s to get out.
//
// A camp is a faction bit on top of the players' own one, so the two camps, the
// soldiers and the towers of each other are enemies and skillhost goes by the
// sides instead of the PK rules (op 0x29, side.cpp). The dead come back at the
// place of their camp, no revival on the spot, nothing is dropped.
//
// The war itself is region 8381 (kind 5), the script of monster 10596
// (policy63.lua) runs the rounds by its controller 724:
//
//	on: 60 s to get ready, 40 minutes of war, NotifyCampStatus 1 to ctrl;
//	a dead player gives the camp of the killer 5 points, a dead tower 150 to the
//	other camp, two mines are the strong points of who gathered them last;
//	3600 points, a dead general or the end of the time decide; 5 s later scene
//	data 2000 = 1, on which the script switches the controller off;
//	off: NotifyCampStatus 2, ctrl takes everybody home;
//	15 minutes before the end: NotifyCampStatus 3, ctrl sends nobody new.
//
// Clients: 271 the times, 273 the points (every other second), 272 towers and
// strong points for get_camp_war_progress.
//
// Quests count the points of a camp (TaskAct 23 -> GAddCampRes), ctrl keeps them
// and tells every line the wood, ore and fruit of both (AllCampScoreSync), which
// make the towers and soldiers stronger (skillhost op 0x2C). Which camp a player
// is in comes from ctrl (CampSync), as the reset of the weekly awards does
// (ClearCampRewardState); both run in the player code of gs in growthhost.
//
// Different from gs: the players of a camp cannot hurt each other in any PK
// mode; the winner by time is always told (gs tells him every other time).

const (
	platformCamp  = 10
	loginCamp     = 28
	campWorldType = 9
	campCreator   = 4     // InstanceCreateReq.From
	campInstTid   = 10604 // DYNAMIC_INSTANCE_CONFIG
	campCfgID     = 8970  // CAMP_BATTLE_CONFIG
	campFinish    = 30
	campClosing   = 20

	commonEnterCamp = 20

	campNone  = 0 // campWar.status
	campWarOn = 1
	campOver  = 2

	campKillNPC  = 1 // FactionWarEventRegion::AddValue
	campMine     = 2
	campKillRole = 3

	s2cCampPrepare  = 271
	s2cCampProgress = 272
	s2cCampPoints   = 273
	s2cCampSelf     = 283

	errCampNoWar = 0xf6

	monGuard     = 236 // MONSTER_CONFIG is_guard
	monTargets   = 1056
	monDefTower  = 1292
	campAfterEnd = 5 // seconds from the result to the scene data
	campLastCall = 15 * 60
)

// campMasks are faction_mask of CAMP_BATTLE_CONFIG: the first and the second camp.
var campMasks = [2]uint32{1 << 24, 1 << 25}

func campFaction(side int) uint32 { return playerFaction | campMasks[side] }

// campConf is CAMP_BATTLE_CONFIG.
type campConf struct {
	end           int32 // WEEKDAY_TIME: the end of the day of the war
	last, prepare int64
	endVar        int32
	win           int32
	kill, tower   int32
	bossVars      [2]int32
	generals      [2]uint32
	towers        [2][18]uint32
	spots         [2][2]uint32
}

// campConf reads it once; ok is false without the record. Caller holds n.mu.
func (n *npcSystem) campConf() (*campConf, bool) {
	if n.campCfg != nil {
		return n.campCfg, n.campCfg.last > 0
	}
	c := &campConf{}
	n.campCfg = c
	if n.elems == nil {
		return c, false
	}
	r, err := n.elems.GetByName("CAMP_BATTLE_CONFIG", campCfgID)
	if err != nil || len(r.Raw) < 1076 {
		return c, false
	}
	u := func(off int) uint32 { return le32(r.Raw, off) }
	i := func(off int) int32 { return int32(u(off)) }
	c.end, c.last, c.prepare, c.endVar = i(12), int64(i(16)), int64(i(20)), i(40)
	c.win, c.kill, c.tower = i(80), i(84), i(88)
	for k := range 2 {
		if m := u(48 + 4*k); m != campMasks[k] {
			log.Printf("gogs: camp %d has faction %#x in CAMP_BATTLE_CONFIG, %#x is used", k+1, m, campMasks[k])
		}
		c.bossVars[k], c.generals[k] = i(100+4*k), u(108+4*k)
		for t := range c.towers[k] {
			c.towers[k][t] = u(596 + 12*(18*k+t))
		}
		for t := range c.spots[k] {
			c.spots[k][t] = u(1028 + 12*(2*k+t))
		}
	}
	return c, c.last > 0
}

// ---- the instance ----

// campFight is what an instance of the camps adds. Guarded by instState.mu.
type campFight struct {
	end   time.Time // CampWorldImpl::LastTime
	sides map[int64]int
	hurt  map[int64]map[int64]bool // victim -> who hurt him in this fight
}

// campEnd is an hour after the end of the day of the war.
func campEnd(now time.Time, end int32) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), int(uint8(end>>16)), int(uint8(end>>8)), int(uint8(end)), 0, now.Location()).Add(time.Hour)
}

// campCreate is CampWorldManager::CreateInstanceInGS; 0 = not possible.
func (s *Server) campCreate(m *uproto.InstanceCreateReq) uint32 {
	t := s.instTemplOf(m.TID)
	if s.npcs == nil || t == nil || t.mapTid == 0 {
		log.Printf("gogs: camp war: no instance %d here", m.TID)
		return 0
	}
	s.npcs.mu.Lock()
	c, ok := s.npcs.campConf()
	s.npcs.mu.Unlock()
	if !ok {
		log.Printf("gogs: camp war: no CAMP_BATTLE_CONFIG %d", campCfgID)
		return 0
	}
	inst := s.instMake(t, 0, 1, 0, 0, nil, func(inst *instWorld) {
		inst.camp = &campFight{end: campEnd(s.npcs.now(), c.end), sides: map[int64]int{}, hurt: map[int64]map[int64]bool{}}
		if len(m.Param) >= 8 { // {i32 cluster, i32 camp, ...} of the one it is made for
			if camp := le32(m.Param, 4); camp == 1 || camp == 2 {
				inst.camp.sides[m.CreatorID] = int(camp) - 1
			}
		}
	})
	if inst == nil {
		return 0
	}
	s.count("camp.created")
	log.Printf("gogs: camp war: instance %d (map %d, key %d), open until %s", inst.id, t.mapTid, inst.key, inst.camp.end.Format("15:04"))
	return inst.id
}

// campOf is the camp war a player is in.
func (s *Server) campOf(role int64) (inst *instWorld, side int) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst = st.in[role]; inst == nil || inst.camp == nil {
		return nil, 0
	}
	return inst, inst.camp.sides[role]
}

// campLogin is the part of instLogin for the camp war (CampPlayerImpl::
// PlayerEnterWorld): the side and its place.
func (s *Server) campLogin(p *Player, inst *instWorld) {
	st := s.instSt()
	st.mu.Lock()
	side := inst.camp.sides[p.RoleID]
	if v := p.info.Detail.CampIndex; v < 2 {
		side = int(v)
	}
	inst.camp.sides[p.RoleID] = side
	delete(inst.camp.hurt, p.RoleID)
	st.mu.Unlock()
	if x, y, z, dir, ok := s.battleEntry(inst, side); ok {
		p.X, p.Y, p.Z, p.Dir = x, y, z, dir
	}
	s.npcs.setSide(p.RoleID, campFaction(side))
	s.count("camp.entered")
}

// campEnter: the player is in skillhost now (after ADD_PLAYER).
func (s *Server) campEnter(p *Player) {
	inst, side := s.campOf(p.RoleID)
	if inst == nil {
		return
	}
	n, faction := s.npcs, campFaction(side)
	n.mu.Lock()
	enemies := n.factionEnemies(faction)
	n.mu.Unlock()
	s.combat.link.send(0x29, (&skillW{}).i64(p.RoleID).u32(faction).u32(enemies).i32(0).i32(0).i32(0).i32(0).i32(0).u8(0))
}

// campRevive is CampWorldImpl::GetResurrectPos: the place of his camp.
func (s *Server) campRevive(role int64) (x, y, z float32, ok bool) {
	inst, side := s.campOf(role)
	if inst == nil {
		return 0, 0, 0, false
	}
	x, y, z, _, ok = s.battleEntry(inst, side)
	return x, y, z, ok
}

// campTick is CampWorldImpl::RunTick.
func (s *Server) campTick(inst *instWorld) {
	now := s.npcs.now()
	st := s.instSt()
	st.mu.Lock()
	closing := false
	switch inst.status {
	case instStatusOpen:
		if !now.Before(inst.camp.end) {
			inst.status, inst.timeout = instStatusFinish, campFinish
		}
	case instStatusFinish:
		if inst.timeout--; inst.timeout <= 0 {
			inst.status, inst.timeout, closing = instStatusClosing, campClosing, true
		}
	case instStatusClosing:
		inst.timeout--
	}
	var out []int64
	for role, pl := range inst.players {
		if pl.leaving > 0 {
			if pl.leaving++; pl.leaving <= instLeaveRetry {
				continue
			}
		} else if inst.status != instStatusClosing || inst.timeout > 10 {
			continue
		}
		pl.leaving = 1
		out = append(out, role)
	}
	var fought []int64
	for role := range inst.camp.hurt {
		fought = append(fought, role)
	}
	over := inst.status == instStatusClosing && (inst.timeout <= 0 && len(inst.players) == 0 || inst.timeout <= -instLeaveRetry)
	st.mu.Unlock()

	if closing {
		log.Printf("gogs: camp war: instance %d closes", inst.id)
		if s.ctrl != nil { // OnReadyClose: ctrl takes everybody home
			_ = s.ctrl.send(uproto.TypeInstanceStatusSync, &uproto.InstanceStatusSync{LineID: s.cfg.LineID, InstanceID: inst.id})
		}
	}
	for _, role := range fought { // out of the fight: who hurt him before does not count
		if p := s.world.Get(role); p == nil || !s.fighting(p) {
			st.mu.Lock()
			delete(inst.camp.hurt, role)
			st.mu.Unlock()
		}
	}
	for _, role := range out {
		if p := s.world.Get(role); p != nil {
			s.instKickout(p, inst, 0)
		}
	}
	if over {
		s.instClose(inst)
	}
}

// ---- fights ----

// campHurt: a player of the war lost HP (CampPlayerImpl::OnAttacked). The
// attacker is noted for the quests, the towers of the victim's camp turn to him.
func (s *Server) campHurt(attacker, victim int64) {
	n := s.npcs
	if !n.anySide() || isNPCID(victim) {
		return
	}
	inst, side := s.campOf(victim)
	if inst == nil {
		return
	}
	role := n.masterID(attacker)
	if isNPCID(role) || role == victim {
		return
	}
	st := s.instSt()
	st.mu.Lock()
	h := inst.camp.hurt[victim]
	if h == nil {
		h = map[int64]bool{}
		inst.camp.hurt[victim] = h
	}
	h[role] = true
	st.mu.Unlock()
	a, v := s.world.Get(role), s.world.Get(victim)
	if a == nil || v == nil {
		return
	}
	at, vt := s.world.snap(a), s.world.snap(v)
	if at.WorldTid != inst.key || vt.WorldTid != inst.key {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if w := n.worlds[inst.key]; w != nil {
		n.towersTurn(w, side, vt, at, n.now())
	}
}

// towersTurn is NPCImpl::AddAttackPlayerToTowerAggro of the towers near the
// victim: the attacker comes first, unless it is after a player already. gs asks
// all within the widest sight of its monsters; one that is out of the tower's
// reach would only send it home. Caller holds n.mu.
func (n *npcSystem) towersTurn(w *npcWorld, side int, victim, attacker Player, now time.Time) {
	enemies := n.factionEnemies(campFaction(side))
	for _, o := range n.around(w, victim.X, victim.Z) {
		if o.cb.dead || !o.defTower() || o.Faction&enemies != 0 {
			continue
		}
		p := npcAIParamsOf(o.cb.raw)
		if dist2D(o.X, o.Z, attacker.X, attacker.Z) >= p.ignore || dist2D(o.X, o.Z, victim.X, victim.Z) > campTowerCall {
			continue
		}
		if o.ai != nil && o.ai.target != 0 && !isNPCID(o.ai.target) {
			continue
		}
		n.aggroFirst(o, attacker.RoleID, 1, now)
	}
}

// campTowerCall is World::GetMaxMobSightRange.
const campTowerCall = 35

// aggroFirst is AggroList::AddToFirst: rage above everybody else's.
func (n *npcSystem) aggroFirst(o *NPC, role int64, rage int32, now time.Time) {
	if o.ai != nil {
		top := int32(0)
		for _, v := range o.ai.aggro {
			top = max(top, v)
		}
		rage += top - o.ai.aggro[role]
	}
	n.addAggro(o, role, rage, now)
}

// campKilled: a player died in the camp war. false: he was not in it.
func (s *Server) campKilled(p *Player, killer int64) bool {
	inst, side := s.campOf(p.RoleID)
	if inst == nil {
		return false
	}
	n := s.npcs
	role := n.masterID(killer)
	st := s.instSt()
	st.mu.Lock()
	inst.dying[p.RoleID]++
	helpers := inst.camp.hurt[p.RoleID]
	delete(inst.camp.hurt, p.RoleID)
	by, enemy := inst.camp.sides[role]
	enemy = enemy && st.in[role] == inst && by != side
	st.mu.Unlock()
	n.mu.Lock()
	r := n.campRegion(inst.key)
	open := r != nil && r.on
	if open && enemy {
		n.campAdd(n.worlds[inst.key], r, campKillRole, 0, campMasks[by])
	}
	n.mu.Unlock()
	s.npcFlush()
	if enemy {
		s.count("camp.kills")
	}
	if open {
		for h := range helpers {
			if o := s.world.Get(h); o != nil && h != role { // OnTaskKillPlayer as a helper
				s.growTasks(o, []growTask{{name: "_Z16OnTaskKillPlayerP13TaskInterfacejj", a: uint32(r.g.id), b: 1}})
			}
		}
	}
	return true
}

// campMined is CampWorldImpl::OnMined.
func (s *Server) campMined(p *Player, tid uint32) {
	inst, side := s.campOf(p.RoleID)
	if inst == nil {
		return
	}
	n := s.npcs
	n.mu.Lock()
	if r := n.campRegion(inst.key); r != nil {
		n.campAdd(n.worlds[inst.key], r, campMine, tid, campMasks[side])
	}
	n.mu.Unlock()
	s.npcFlush()
}

// campNPCDied is CampWorldImpl::OnNPCDeath. Caller holds n.mu.
func (n *npcSystem) campNPCDied(w *npcWorld, o *NPC) {
	if o.sm != nil {
		return
	}
	if r := n.campRegion(w.tid); r != nil {
		n.campAdd(w, r, campKillNPC, o.TID, o.Faction)
	}
}

// ---- the war: FactionWarEventRegion ----

// campWar is the state of the region. Guarded by npcSystem.mu.
type campWar struct {
	status     int
	begin, end int64 // the fight, in unix seconds
	notice     int64 // seconds to NotifyCampStatus 3, -1: told
	winner     int32
	points     [2]int32
	towers     [2][18]int32 // 1: destroyed
	spots      [2][2]int32  // camp, strong point: 1 it is his
	after      int          // seconds to the scene data of the end
	beat       int
}

func newCampWar() *campWar {
	return &campWar{winner: -1, notice: -1, spots: [2][2]int32{{1, 0}, {0, 1}}}
}

// campRegion is the region of the war of a world. Caller holds n.mu.
func (n *npcSystem) campRegion(world int32) *regionState {
	if w := n.worlds[world]; w != nil {
		for _, r := range w.regions {
			if r.camp != nil {
				return r
			}
		}
	}
	return nil
}

// campNotify is UENET::SendNotifyCampStatus. Caller holds n.mu.
func (n *npcSystem) campNotify(w *npcWorld, status int32) {
	world := w.tid
	n.act(func(s *Server) {
		log.Printf("gogs: camp war: world %d status %d", world, status)
		if inst := s.instOfKey(world); inst != nil && s.ctrl != nil {
			_ = s.ctrl.send(uproto.TypeNotifyCampStatus, &uproto.NotifyCampStatus{Status: status, LineID: s.cfg.LineID, InstID: int32(inst.id)})
		}
	})
}

// campActivate is OnActivate; the state of the region is still the old one.
// Caller holds n.mu.
func (n *npcSystem) campActivate(w *npcWorld, r *regionState, on bool) {
	c, ok := n.campConf()
	if !ok {
		return
	}
	if !on {
		r.camp.status = campOver
		n.campNotify(w, 2)
		return
	}
	z := newCampWar()
	z.status, z.begin = campWarOn, n.now().Unix()+c.prepare
	z.end, z.notice = z.begin+c.last, c.prepare+c.last-campLastCall
	r.camp = z
	n.campNotify(w, 1)
	if n.ext != nil {
		n.setScene(w.tid, c.endVar, 0)
	}
}

// campTell sends a packet to everybody in the world. Caller holds n.mu.
func (n *npcSystem) campTell(w *npcWorld, k *pktW) {
	if n.ext == nil {
		return
	}
	var to []int64
	for role, p := range n.ext.people {
		if p.world == w.tid {
			to = append(to, role)
		}
	}
	n.warTell(k, to...) // leaguewar.go
}

func (z *campWar) pointsPkt() *pktW {
	return newPkt(s2cCampPoints).i32(z.points[0]).i32(z.points[1]).i32(z.winner)
}

// campCame is LWRegionOnAttach. Caller holds n.mu.
func (n *npcSystem) campCame(w *npcWorld, r *regionState, role int64) {
	if z := r.camp; z != nil && z.status == campWarOn {
		n.warTell(newPkt(s2cCampPrepare).i64(z.begin).i64(z.end), role)
		n.warTell(z.pointsPkt(), role)
	}
}

// campAdd is AddValue. Caller holds n.mu.
func (n *npcSystem) campAdd(w *npcWorld, r *regionState, what int, tid uint32, mask uint32) {
	c, ok := n.campConf()
	z := r.camp
	if !ok || !r.on || z.status != campWarOn {
		return
	}
	side := -1
	for k, m := range campMasks {
		if m&mask != 0 {
			side = k
		}
	}
	switch what {
	case campKillNPC:
		for k, id := range c.generals {
			if id == tid {
				z.winner = int32(1 - k)
			}
		}
		if z.winner < 0 && side >= 0 {
			for t, id := range c.towers[side] {
				if id == tid && id != 0 {
					z.towers[side][t] = 1
					z.points[1-side] += c.tower
				}
			}
		}
	case campMine:
		for _, l := range c.spots {
			for t, id := range l {
				if id == tid && side >= 0 {
					z.spots[side][t], z.spots[1-side][t] = 1, 0
				}
			}
		}
	case campKillRole:
		if side >= 0 {
			z.points[side] += c.kill
		}
	}
	for k := range z.points { // OnFactionWarEndAdvancely
		if z.points[k] >= c.win {
			z.points[k] = c.win
			if z.winner < 0 {
				z.winner = int32(k)
			}
		}
	}
	if z.winner >= 0 {
		n.campDecided(w, r)
	}
}

func (n *npcSystem) campDecided(w *npcWorld, r *regionState) {
	z := r.camp
	z.status, z.after = campOver, campAfterEnd
	n.campTell(w, z.pointsPkt())
	world, winner, points := w.tid, z.winner, z.points
	n.act(func(s *Server) {
		log.Printf("gogs: camp war: world %d: camp %d won, %d to %d", world, winner+1, points[0], points[1])
		s.count("camp.won")
	})
}

// campBeat is Heartbeat, once a second while the region is on. Caller holds n.mu.
func (n *npcSystem) campBeat(w *npcWorld, r *regionState) {
	z := r.camp
	c, ok := n.campConf()
	if !ok {
		return
	}
	if z.after > 0 {
		if z.after--; z.after == 0 && n.ext != nil {
			n.setScene(w.tid, c.endVar, 1)
		}
	}
	if z.status != campWarOn {
		return
	}
	if n.now().Unix() >= z.end {
		if z.winner = 0; z.points[1] > z.points[0] {
			z.winner = 1
		}
		n.campDecided(w, r)
		return
	}
	if z.notice >= 0 {
		if z.notice--; z.notice <= 0 {
			z.notice = -1
			n.campNotify(w, 3)
		}
	}
	if z.beat++; z.beat%2 == 0 {
		n.campTell(w, z.pointsPkt())
	}
}

// ---- guards ----

func (o *NPC) defTower() bool {
	return len(o.cb.raw) >= monDefTower+4 && le32(o.cb.raw, monDefTower) != 0
}

// guard is GuardAgent::GatherTarget: a monster with is_guard takes the monsters
// of the factions it is against within its sight (the soldiers and towers of the
// two camps, those of some dungeons), once a second while it has nothing to do; a
// tower also while it fights. Players are up to aggressive_mode as for any other
// monster. Caller holds n.mu.
func (n *npcSystem) guard(w *npcWorld, o *NPC, players map[int64]npcAIPlayer, now time.Time) {
	raw := o.cb.raw
	if len(raw) < monTargets+64 || le32(raw, monGuard) == 0 || now.Before(o.guardAt) {
		return
	}
	if o.ai != nil && (o.ai.returning || !o.defTower()) {
		return
	}
	o.guardAt = now.Add(time.Second - npcAIBeat/2)
	p := npcAIParamsOf(raw)
	if !p.attacks || p.sight <= 0 {
		return
	}
	enemies := n.factionEnemies(o.Faction)
	var only []uint32
	for k := range 16 {
		if v := le32(raw, monTargets+4*k); v != 0 {
			only = append(only, v)
		}
	}
	step := int32(math.Ceil(float64(p.sight / n.radius)))
	cx, cz := int32(math.Floor(float64(o.X/n.radius))), int32(math.Floor(float64(o.Z/n.radius)))
	for dx := -step; dx <= step; dx++ {
		for dz := -step; dz <= step; dz++ {
			for _, t := range w.cells[cellKey{world: w.tid, cx: cx + dx, cz: cz + dz}] {
				if t == o || t.cb.dead || t.sm == nil && t.Faction&enemies == 0 || dist2D(o.X, o.Z, t.X, t.Z) >= p.sight || !guardWants(only, t.TID) {
					continue
				}
				if t.sm != nil && !n.fights(o, t.ID) { // a summon has the side of its master
					continue
				}
				if n.addAggro(o, t.ID, 1, now) && t.sm == nil {
					players[t.ID] = t.asTarget()
				}
			}
		}
	}
}

func guardWants(only []uint32, tid uint32) bool {
	for _, v := range only {
		if v == tid {
			return true
		}
	}
	return len(only) == 0
}

// ---- C2S and ctrl ----

func (s *Server) handleCampCmd(p *Player, name string, data []byte) bool {
	if s.npcs == nil {
		return false
	}
	switch name {
	case "enter_camp":
		s.campAsk(p)
	case "get_camp_war_progress":
		s.campProgress(p)
	default:
		return false
	}
	return true
}

// campAsk is PlayerImpl::EnterCamp: ctrl does the rest.
func (s *Server) campAsk(p *Player) {
	camp := s.detailOf(p).CampIndex
	if camp > 1 || s.ctrl == nil {
		return
	}
	_ = s.ctrl.send(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonEnterCamp, P1_64: p.RoleID, P1: int32(camp) + 1})
	s.count("camp.asked")
}

// campProgress is GetCampWarProgress: the towers and strong points for the map.
func (s *Server) campProgress(p *Player) {
	n, world := s.npcs, s.world.snap(p).WorldTid
	n.mu.Lock()
	r := n.campRegion(world)
	if r == nil || !r.on || r.camp.status == campNone {
		n.mu.Unlock()
		s.errMsg(p, errCampNoWar)
		return
	}
	c, _ := n.campConf()
	k := newPkt(s2cCampProgress).i32(36)
	for _, l := range r.camp.towers {
		for _, v := range l {
			k.i32(v)
		}
	}
	k.i32(4)
	for _, l := range r.camp.spots {
		for _, v := range l {
			k.i32(v)
		}
	}
	k.i32(2)
	for _, id := range c.bossVars {
		k.i32(n.ext.scene[world][id])
	}
	n.mu.Unlock()
	s.invSend(p, k)
}

// campAskScores: the line is new in ctrl.
func (s *Server) campAskScores(l *link) {
	_ = l.send(uproto.TypeGGetAllCampScore, &uproto.GGetAllCampScore{})
}

// onCampCtrl takes what ctrl says about the camps.
func (s *Server) onCampCtrl(typ uint32, payload []byte) bool {
	r := gnet.NewReader(payload)
	switch typ {
	case uproto.TypeAllCampScoreSync:
		var m uproto.AllCampScoreSync
		if m.Decode(r) == nil {
			var v [6]int32
			for _, c := range m.CampScores {
				if c.CampID == 1 || c.CampID == 2 {
					copy(v[3*int(c.CampID-1):], []int32{int32(c.WoodScore), int32(c.MineScore), int32(c.FruitScore)})
				}
			}
			s.campRes.Store(&v)
			s.campResSend()
			s.count("camp.scores")
		}
	case uproto.TypeCampSync:
		var m uproto.CampSync
		if m.Decode(r) == nil {
			if p := s.world.Get(m.Roleid); p != nil {
				s.count("camp.sync")
				if s.growth != nil {
					go s.growCtrlMsg(p, typ, payload) // redpacket.go
				} else {
					s.campSet(p, m.CampID)
				}
			}
		}
	case uproto.TypeClearCampRewardState:
		var m uproto.ClearCampRewardState
		if m.Decode(r) == nil {
			if p := s.world.Get(m.Roleid); p != nil {
				s.count("camp.week")
				go s.growCtrlMsg(p, typ, payload)
			}
		}
	default:
		return false
	}
	return true
}

// campSet is PlayerImpl::SyncCamp without growthhost: camp 1, 2 or 0 (none).
func (s *Server) campSet(p *Player, camp uint8) {
	v := camp - 1 // none is 255
	if v > 1 {
		v = 255
	}
	if p.info == nil {
		return
	}
	if s.detailOf(p).CampIndex != v {
		s.growEdit(p, "CampIndex", func(d *uproto.RoleDetail) { d.CampIndex = v })
		s.campTask(p, v)
	}
	s.invSend(p, newPkt(s2cCampSelf).i32(int32(int8(v))))
}

// campTask tells the quests the camp of the player.
func (s *Server) campTask(p *Player, camp uint8) {
	t := s.taskRole(p)
	st := s.taskSt()
	st.mu.Lock()
	if t.faction = -1; camp != 255 {
		t.faction = int32(camp)
	}
	st.mu.Unlock()
}

// campResSend: what the camps have, for the skills of their monsters.
func (s *Server) campResSend() {
	v := s.campRes.Load()
	if v == nil || s.combat == nil || !s.combat.link.up() {
		return
	}
	w := &skillW{}
	for _, x := range v {
		w.i32(x)
	}
	s.combat.link.send(0x2C, w)
}

// campScore is PlayerImpl::DeliverBattleScore, the award of a quest: what 0 and 1
// points of the first and second camp, 2 and 3 wood, 4 and 5 ore, 6 and 7 fruit.
func (s *Server) campScore(p *Player, what, num int32) {
	if what < 0 || what > 7 || s.ctrl == nil {
		return
	}
	_ = s.ctrl.send(uproto.TypeGAddCampRes, &uproto.GAddCampRes{Roleid: p.RoleID, CampID: uint8(what%2) + 1, ResType: uint8(what/2) + 1, ResNum: num})
	s.count("camp.score")
}
