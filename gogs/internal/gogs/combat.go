package gogs

import (
	"encoding/binary"
	"fmt"
	"log"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// combat.go (2026-12-09): fights on the Go line. The skills are the original
// libskill.so of the C++ gs, run by skillhost (net_v2/tools/skillhost, a
// separate Linux process); gogs keeps the world and talks to it over
// skill_link.go. Config key skill_host (host:port); empty = no combat.
//
// gogs registers each player once the client is in the world (prof, level,
// HP/MP and skill data of the role) and the monsters around a player when
// that player selects a target or casts. skillhost answers with the gs S2C
// packets (skill_data, object_perform_skill, object_be_attacked,
// set_cooldown, can_not_cast_skill ...), HP/MP changes and deaths.
//
// Player death and revival follow gs PlayerImpl: player_be_killed to self, player_dead around,
// resurrect_info to the player (dead count, wait from RESURRECT_TIME_CONFIG
// resurrect[dead count - 1].resurrect_wait_time), C2S resurrect_op with
// free = 1 revives at the world's resurrect point (WorldTemplate::
// resurrect_pos = InstanceInfoConfig.xml transPoint 0 of the world, else
// where the player died) with resurrect_free_hp_recover of HP and MP after
// that wait, free = 0 in place (resurrectPay: the item or the crystals of the
// resurrect table). Monster death and respawn: npc_combat.go.

// playerFaction is the faction of every player (gs prof_data faction, bit 0).
// The client takes self_info faction as its camp and attacks only NPCs whose
// npc_info faction is in ENEMY_FACTION_CONFIG enemy_factions of that camp;
// without it no skill with a target is ever sent.
const playerFaction = 1

const (
	combatAround = 0 // skillhost S2C mode: around the actor, the actor too
	combatSelf   = 1
	combatOthers = 2
)

type skillCD struct {
	at   time.Time
	most int32
}

type combatActor struct {
	npc        bool
	hp, maxHP  int32
	mp, maxMP  int32
	walk, run  float32
	known      bool // skillhost sent the values
	dead       bool
	deaths     int32
	deathAt    time.Time
	revivedAt  time.Time // social.go: no jump of the map for a while
	castAt     time.Time // last skill he asked for (combatMoved)
	reviveWait time.Duration
	world      int32 // last position sent (NPCs)
	x, y, z    float32
	dir        uint8
	seal       uint64            // buff.go: silent / root / idle seals
	mode       uint64            // sneak.go: object state of sneak / float
	cart       int32             // cart.go: what follows him (FOLLOWING_CONFIG id)
	shape      int32             // shape.go: skill shape (0 normal)
	shapeType  int32             // shape.go: BODY_TRANSFORM_CONFIG transform_type
	combatAt   time.Time         // team.go: last hit given or taken (gs combat timer)
	cds        map[int32]skillCD // active cooldowns from set_cooldown (PutRole)
	fury       furyState         // fury.go: rage, guard bar, invulnerable until
}

type combatSys struct {
	s    *Server
	link *skillLink

	mu        sync.Mutex
	hello     []byte
	actors    map[int64]*combatActor // registered in skillhost
	targets   map[int64]int64        // role -> selected target
	byTgt     map[int64]map[int64]bool
	worldMaps map[int32]int32 // instance worldKey -> mapTid sent to skillhost

	freeHP   float32         // resurrect_free_hp_recover
	waits    []time.Duration // resurrect_wait_time by dead count
	revives  []revivePrice   // the price of the revival in place by dead count
	monsters *gamedata.Elements

	cures cureSt  // cure.go
	fury  furyCfg // fury.go
}

// newCombat connects the line to skillhost; nil when skill_host is not set
// or the line has no game data.
func newCombat(s *Server) *combatSys {
	if s.cfg.SkillHost == "" {
		return nil
	}
	if s.npcs == nil {
		log.Printf("gogs: combat off: skill_host needs gs_conf (game data)")
		return nil
	}
	imgs, err := profImages(s.npcs.elems)
	if err != nil {
		log.Printf("gogs: combat off: %v", err)
		return nil
	}
	c := &combatSys{s: s, actors: map[int64]*combatActor{}, targets: map[int64]int64{},
		byTgt: map[int64]map[int64]bool{}, worldMaps: map[int32]int32{}, freeHP: 1, monsters: s.npcs.elems}
	w := &skillW{}
	w.u32(skillProto).u8(uint8(len(imgs)))
	for prof := 0; prof < 32; prof++ {
		if img, ok := imgs[prof]; ok {
			w.u8(uint8(prof)).u16(uint16(len(img))).raw(img)
		}
	}
	c.hello = w.b
	c.loadResurrect(s.npcs.elems)
	c.fury.load(s.npcs.elems)
	c.link = &skillLink{addr: s.cfg.SkillHost, onUp: c.onUp, onEv: c.onEvent}
	log.Printf("gogs: combat via skillhost %s (%d professions)", s.cfg.SkillHost, len(imgs))
	return c
}

func (c *combatSys) loadResurrect(el *gamedata.Elements) {
	dt := el.Schema.DataType("RESURRECT_TIME_CONFIG")
	if dt <= 0 {
		return
	}
	_ = el.Each(dt, func(r *gamedata.Record) bool {
		if v, err := r.Float("resurrect_free_hp_recover"); err == nil && v > 0 {
			c.freeHP = float32(v)
		}
		for i := 0; i < 10; i++ {
			v, _ := r.Int(fmt.Sprintf("resurrect[%d].resurrect_wait_time", i))
			c.waits = append(c.waits, time.Duration(v)*time.Second)
			g := func(name string) int32 { return int32(recInt(r, fmt.Sprintf("resurrect[%d].%s", i, name))) }
			hp, _ := r.Float(fmt.Sprintf("resurrect[%d].resurrect_hp_recover", i))
			c.revives = append(c.revives, revivePrice{cash: g("resurrect_cash_price"), item: g("resurrect_item_tid"),
				num: g("resurrect_item_num"), hp: float32(hp)})
		}
		return false // ResurrectTemplateManager takes the first record
	})
}

func (c *combatSys) start() {
	if c != nil {
		c.link.start()
	}
}

func (c *combatSys) close() {
	if c != nil {
		c.link.close()
	}
}

// onUp: skillhost (re)connected and has no actors; send the professions
// and the players again.
func (c *combatSys) onUp() {
	c.mu.Lock()
	// It may have been started again in the middle of a fight (guard.cpp): the
	// players go on with the HP they had, the dead are still dead.
	was := c.actors
	c.actors = map[int64]*combatActor{}
	for id, a := range was {
		if !a.npc && a.known {
			c.actors[id] = &combatActor{known: true, hp: a.hp, maxHP: a.maxHP, mp: a.mp, maxMP: a.maxMP, walk: a.walk, run: a.run,
				dead: a.dead, deaths: a.deaths, deathAt: a.deathAt, revivedAt: a.revivedAt, reviveWait: a.reviveWait}
		}
	}
	c.worldMaps = map[int32]int32{}
	c.mu.Unlock()
	c.link.send(0x01, &skillW{b: c.hello})
	c.link.send(0x32, (&skillW{}).i32(c.fury.maxRage).i32(c.fury.decRage)) // fury.go
	c.s.npcs.dropRegistered()
	for _, v := range c.s.world.Players() {
		if p := c.s.world.Get(v.RoleID); p != nil && c.s.world.isReady(p) {
			c.addPlayer(p)
		}
	}
	c.s.regionAll()   // region.go
	c.s.campResSend() // camp.go
}

func (c *combatSys) ensureWorldMap(worldKey int32) {
	if c == nil || c.link == nil || worldKey <= 0 {
		return
	}
	mapTid := c.s.mapTid(worldKey)
	if mapTid <= 0 || mapTid == worldKey {
		return
	}
	c.mu.Lock()
	if c.worldMaps == nil {
		c.worldMaps = map[int32]int32{}
	}
	if c.worldMaps[worldKey] == mapTid {
		c.mu.Unlock()
		return
	}
	c.worldMaps[worldKey] = mapTid
	c.mu.Unlock()
	typ, diff := int32(0), int32(0)
	var drops []uint32
	if inst := c.s.instOfKey(worldKey); inst != nil {
		typ, diff, drops = inst.t.typ, inst.t.difficulty, inst.mobDrops
	}
	// u8 World::GetInstanceType, u8 GetInstanceDifficulty (drop tables),
	// u8 n, n x u32 the drop tables of the floor's monster (maze.go)
	w := (&skillW{}).i32(worldKey).i32(mapTid).u8(uint8(typ)).u8(uint8(diff)).u8(uint8(len(drops)))
	for _, d := range drops {
		w.u32(d)
	}
	c.link.send(0x18, w)
}

// forgetWorldMap: the instance copy is closed, its key may be used again.
func (c *combatSys) forgetWorldMap(worldKey int32) {
	c.mu.Lock()
	delete(c.worldMaps, worldKey)
	c.mu.Unlock()
}

// addPlayer registers a role (ADD_PLAYER).
func (c *combatSys) addPlayer(p *Player) {
	if c == nil {
		return
	}
	v := c.s.world.snap(p)
	c.ensureWorldMap(v.WorldTid)
	var hp, mp int32
	if p.info != nil {
		hp, mp = p.info.Detail.Hp, p.info.Detail.Mp
	}
	skills := c.s.skillData(p) // learn.go: with what was learned here
	c.mu.Lock()
	if a := c.actors[p.RoleID]; a != nil && a.known {
		hp, mp = a.hp, a.mp // re-registration after a reconnect keeps the fight state
		if a.dead {
			hp = -1 // skillhost: still dead (0 would mean full HP)
		}
	}
	isNew := c.actors[p.RoleID] == nil
	if isNew {
		c.actors[p.RoleID] = &combatActor{}
	}
	c.actors[p.RoleID].mode &^= modeWarFight | modeWarScore // the buffs below give them again
	c.mu.Unlock()
	c.s.npcs.warForget(p.RoleID) // leaguewar.go
	w := &skillW{}
	w.i64(p.RoleID).i32(v.WorldTid).f32(v.X).f32(v.Y).f32(v.Z).u8(v.Dir).u8(v.Prof).u8(v.Level).
		i32(hp).i32(mp).u32(uint32(len(skills))).raw(skills)
	c.s.equipTail(p, w)  // equip.go
	c.s.rewardTail(p, w) // reward.go
	c.s.buffTail(p, w)   // buff.go
	c.s.branchTail(p, w) // learn.go
	c.s.growTail(p, w)   // growth_role.go
	c.link.send(0x02, w)
	if t := c.s.teamOf(p.RoleID); t != 0 { // team.go: skillhost op 0x17
		c.link.send(0x17, (&skillW{}).i64(p.RoleID).i64(t))
	}
	c.s.pkSend(p, isNew)     // pvp.go
	c.s.mazeBuffsOn(p)       // maze.go
	c.s.ladderEnter(p)       // ladder.go
	c.s.battleEnter(p)       // battle.go
	c.s.campEnter(p)         // camp.go
	c.s.regionEnter(p)       // region.go
	c.s.taskLoad(p)          // task.go: the quests after the actor
	c.s.coupleSkill(p, true) // couple.go
	c.s.sendServantSkills(p) // growth_role.go: servant skills (op 0x2E)
}

func (c *combatSys) remove(id int64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.actors, id)
	if t, ok := c.targets[id]; ok {
		delete(c.byTgt[t], id)
		delete(c.targets, id)
	}
	c.mu.Unlock()
	c.link.send(0x04, (&skillW{}).i64(id))
}

func (c *combatSys) sendPos(id int64, world int32, x, y, z float32, dir uint8) {
	c.ensureWorldMap(world)
	c.link.send(0x05, (&skillW{}).i64(id).i32(world).f32(x).f32(y).f32(z).u8(dir))
}

// castWalk is how long after a cast a walking player brings the monsters he
// comes to into skillhost: the longest skill that goes on while he walks.
const castWalk = 15 * time.Second

// combatMoved tells skillhost where a player is after every step: a skill that
// goes on while he walks (the whirl of the warrior) hits around him, and the
// areas and balls on the ground (subobj.cpp) feel who steps on them. A move
// made by skillhost itself (onSkillMove) does not come here.
func (s *Server) combatMoved(p *Player) {
	c := s.combat
	if c == nil || !c.link.up() {
		return
	}
	c.mu.Lock()
	a := c.actors[p.RoleID]
	known := a != nil
	casts := known && time.Since(a.castAt) < castWalk
	c.mu.Unlock()
	if !known {
		return
	}
	v := s.world.snap(p)
	c.sendPos(p.RoleID, v.WorldTid, v.X, v.Y, v.Z, v.Dir)
	if casts {
		s.syncNPCs(p)
	}
}

func (c *combatSys) setTarget(role, target int64) {
	c.mu.Lock()
	if old, ok := c.targets[role]; ok {
		delete(c.byTgt[old], role)
	}
	if target != 0 {
		c.targets[role] = target
		if c.byTgt[target] == nil {
			c.byTgt[target] = map[int64]bool{}
		}
		c.byTgt[target][role] = true
	} else {
		delete(c.targets, role)
	}
	c.mu.Unlock()
	c.link.send(0x06, (&skillW{}).i64(role).i64(target))
}

// watchersOf lists the roles that selected id.
func (c *combatSys) watchersOf(id int64) []int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []int64
	for r := range c.byTgt[id] {
		out = append(out, r)
	}
	return out
}

func (c *combatSys) actor(id int64) (combatActor, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.actors[id]
	if a == nil {
		return combatActor{}, false
	}
	return *a, true
}

// ---- hooks used by server.go ----

// combatEnter registers a player whose client entered the world.
func (s *Server) combatEnter(p *Player) {
	if s.combat != nil && s.combat.link.up() {
		s.combat.addPlayer(p) // skill_data comes back, branch_skill_data follows it
		return
	}
	s.sendBranchSkills(p, nil) // branch.go
}

func (s *Server) combatLeave(roleID int64) {
	if s.combat != nil {
		s.cureStop(roleID) // cure.go
		s.combat.remove(roleID)
	}
}

// selfInfo00 is self_info_00 with the HP/MP skillhost reports.
func (s *Server) selfInfo00(p *Player) map[string]any {
	v := s.world.snap(p)
	m := map[string]any{"level": v.Level, "hp": 100, "maxHp": 100, "mp": 100, "maxMp": 100}
	if s.combat != nil {
		if a, ok := s.combat.actor(p.RoleID); ok && a.known {
			m["hp"], m["maxHp"], m["mp"], m["maxMp"] = a.hp, a.maxHP, a.mp, a.maxMP
			a.fury.rage(m)
		}
	}
	return m
}

// selfState is self_info infoState: bit 0 = dead (the client's Killed sets
// it, and every self_info overwrites the state, so a dead player must keep it
// or the client closes the revive window and lets the player run).
func (s *Server) selfState(p *Player) map[string]any {
	return s.addAppearState(p, map[string]any{"state": uint64(0)}) // appear.go
}

// handleCombatCmd takes the client commands of fights; false = not one
// (or one npc.go answers too, like select_target).
func (s *Server) handleCombatCmd(p *Player, name string, f gsproto.Obj) bool {
	c := s.combat
	if c == nil {
		return false
	}
	switch name {
	case "select_target":
		id, _ := f.Int("id")
		s.syncNPCs(p)
		c.setTarget(p.RoleID, id)
		if id > 0 && id>>56 == 0 { // a player: player_info_00 like gs
			if o := s.world.Get(id); o != nil {
				if a, ok := c.actor(id); ok && a.known {
					v := s.world.snap(o)
					s.sendCmd(p, "player_info_00", playerInfo00(id, v.Level, a))
				}
			}
		}
		return false // npc.go sends select_target and npc_info_00
	case "unselect":
		c.setTarget(p.RoleID, 0)
		return false
	case "cast_skill", "cast_instant_skill":
		if !c.link.up() {
			s.count("combat.no_skillhost")
			return true
		}
		if a, ok := c.actor(p.RoleID); ok && a.dead {
			return true
		}
		s.gatherStop(p.RoleID, "skill") // mine.go: a new session ends the old one
		s.cureStop(p.RoleID)            // cure.go
		v := s.world.snap(p)
		c.sendPos(p.RoleID, v.WorldTid, v.X, v.Y, v.Z, v.Dir)
		s.syncNPCs(p)
		c.mu.Lock()
		if a := c.actors[p.RoleID]; a != nil {
			a.castAt = time.Now()
		}
		c.mu.Unlock()
		skill, _ := f.Int("skill_id")
		w := (&skillW{}).i64(p.RoleID)
		if name == "cast_skill" {
			target, _ := f.Int("target_id")
			param, _ := f.Int("param")
			param = c.qteLevel(v.Prof, param) // fury.go
			w.u16(uint16(skill)).i64(target).f32(fval(f, "pos_x")).f32(fval(f, "pos_y")).f32(fval(f, "pos_z")).
				f32(fval(f, "dir_x")).f32(fval(f, "dir_y")).f32(fval(f, "dir_z")).u8(uint8(int8(param)))
			c.link.send(0x07, w)
			return true
		}
		force, _ := f.Int("force_attack")
		v2, _ := f.Get("targets")
		ids := idList(v2)
		if len(ids) > 255 {
			ids = ids[:255]
		}
		w.i32(int32(skill)).f32(fval(f, "pos_x")).f32(fval(f, "pos_y")).f32(fval(f, "pos_z")).u8(uint8(force)).u8(uint8(len(ids)))
		for _, id := range ids {
			w.i64(id)
		}
		c.link.send(0x08, w)
		return true
	case "offline_robot":
		skills, _ := f.Int("skills_setting")
		revive, _ := f.Int("auto_resurrect")
		fatigue, _ := f.Int("auto_clear_fatigue")
		s.robotStart(p, uint8(skills), revive != 0, fatigue != 0) // robot.go
		return true
	case "cure_friend_player":
		s.handleCureCmd(p, f) // cure.go
		return true
	case "stop_charge":
		if !c.link.up() {
			return true
		}
		skill, _ := f.Int("skill_id")
		c.link.send(0x19, (&skillW{}).i64(p.RoleID).u16(uint16(skill)))
		return true
	case "resurrect_op":
		free, _ := f.Int("free")
		s.resurrect(p, free != 0)
		return true
	case "resurrect_by_item":
		s.resurrect(p, false)
		return true
	}
	return false
}

// revivePrice is one resurrect record of RESURRECT_TIME_CONFIG.
type revivePrice struct {
	cash, item, num int32
	hp              float32
}

// resurrectPay takes the price of the revival in place: the item when the
// player has enough of it, else bind cash and cash. Returns the part of the HP
// to give back; false: not paid.
func (s *Server) resurrectPay(p *Player, deaths int32) (float32, bool) {
	refuse := func(code int32) (float32, bool) {
		s.count("combat.revive_refused")
		s.invSend(p, newPkt(s2cErrorMessage).i32(code).u8(0))
		return 0, false
	}
	if s.instNoRevive(p.RoleID) { // tower and maze: the run is over
		return refuse(3)
	}
	if _, f := s.battleOf(p.RoleID); f != nil && f.birth == nil { // IsPVPWorld
		return refuse(3)
	}
	if war, _ := s.campOf(p.RoleID); war != nil {
		return refuse(3)
	}
	l := s.combat.revives
	if len(l) == 0 {
		return 1, true
	}
	r := l[min(max(int(deaths)-1, 0), len(l)-1)]
	hp := r.hp
	if hp <= 0 {
		hp = 1
	}
	b := s.bagOf(p)
	b.mu.Lock()
	have := b.itemCount(r.item)
	b.mu.Unlock()
	if have >= int64(r.num) {
		if r.num > 0 {
			s.takeItem(p, r.item, int64(r.num), dropTypeRevive, 0)
		}
		return hp, true
	}
	if !s.useBothCash(p, r.cash, cashReason{typ: cashResurrect}) {
		return refuse(errReviveCash)
	}
	return hp, true
}

const (
	dropTypeRevive = 5
	errReviveCash  = 0x69
)

// resurrect is PlayerImpl::PlayerResurrectOpration.
func (s *Server) resurrect(p *Player, free bool) {
	c := s.combat
	c.mu.Lock()
	a := c.actors[p.RoleID]
	if a == nil || !a.dead {
		c.mu.Unlock()
		return
	}
	if free && time.Since(a.deathAt) < a.reviveWait {
		c.mu.Unlock()
		s.count("combat.revive_too_early")
		return
	}
	deaths := a.deaths
	c.mu.Unlock()
	ratio := float32(1)
	if s.battleFatal(p.RoleID) { // IsNoResurrectWorld
		s.count("combat.revive_refused")
		s.errMsg(p, 3)
		return
	}
	if !free {
		hp, ok := s.resurrectPay(p, deaths)
		if !ok {
			return
		}
		ratio = hp
	}
	v := s.world.snap(p)
	x, y, z := v.X, v.Y, v.Z
	reviveType := 1
	if free {
		ratio, reviveType = c.freeHP, 0
		if bx, by, bz, ok := s.battleRevive(p.RoleID); ok { // battle.go
			x, y, z = bx, by, bz
		} else if cx, cy, cz, ok := s.campRevive(p.RoleID); ok { // camp.go
			x, y, z = cx, cy, cz
		} else if ix, iy, iz, ok := s.instRebornPos(v.WorldTid, v.X, v.Z); ok { // instance.go
			x, y, z = ix, iy, iz
		} else if s.trans != nil {
			if tp, ok := gamedata.FindTransPoint(s.trans.points, v.WorldTid, 0); ok && (tp.X != 0 || tp.Z != 0) {
				x, y, z = tp.X, tp.Y, tp.Z
			}
		}
	}
	if s.cmazeRevive(p, ratio, reviveType) { // chaosmaze.go
		return
	}
	s.reviveAt(p, x, y, z, ratio, reviveType)
	log.Printf("gogs: role %d revived (free %v) at %.1f %.1f %.1f", p.RoleID, free, x, y, z)
}

// reviveAt is PlayerImpl::Resurrect: alive at that place of the same world with
// a part of the HP and MP. typ: 0 at a point, 1 where he fell.
func (s *Server) reviveAt(p *Player, x, y, z, ratio float32, typ int) {
	c := s.combat
	c.mu.Lock()
	if a := c.actors[p.RoleID]; a != nil {
		a.dead, a.revivedAt = false, time.Now()
	}
	c.mu.Unlock()
	v := s.world.snap(p)
	moved := x != v.X || y != v.Y || z != v.Z
	var d aoiDiff
	if moved {
		d = s.world.move(p, v.WorldTid, x, y, z, v.Dir)
	}
	c.link.send(0x09, (&skillW{}).i64(p.RoleID).f32(ratio))
	c.sendPos(p.RoleID, v.WorldTid, x, y, z, v.Dir)
	pkt := map[string]any{"idPlayer": p.RoleID, "sReviveType": typ, "x": x, "y": y, "z": z}
	s.sendCmd(p, "player_revival", pkt)
	for _, o := range s.world.watchers(p) {
		s.sendCmd(o, "player_revival", pkt)
	}
	if moved {
		s.sendCmd(p, "object_notify_pos", map[string]any{"x": x, "y": y, "z": z, "dir": v.Dir,
			"inst_id": s.mapTid(v.WorldTid), "reason": notifyTeleport})
		s.applyDiff(p, d, nil)
		s.refreshNPCs(p)
	}
}

// ---- skillhost events ----

func (c *combatSys) onEvent(e skillEvent) {
	s := c.s
	r := &skillR{b: e.body}
	switch e.op {
	case 0x81:
		if r.u8() != 1 {
			log.Printf("gogs: skillhost refused the professions; combat will not work")
		}
	case 0x82:
		mode := r.u8()
		actor := r.i64()
		n := int(r.u32())
		pkt := r.bytes(n)
		if r.bad || len(pkt) < 2 {
			return
		}
		s.deliverS2C(mode, actor, pkt)
		if !isNPCID(actor) && len(pkt) == 8 && binary.LittleEndian.Uint16(pkt) == s2cSetCooldown {
			idx := int32(int16(binary.LittleEndian.Uint16(pkt[2:])))
			cdMs := int32(binary.LittleEndian.Uint32(pkt[4:]))
			c.recordCooldown(actor, idx, cdMs, time.Now())
		}
		if binary.LittleEndian.Uint16(pkt) == s2cSkillData {
			if p := s.world.Get(actor); p != nil {
				s.sendBranchSkills(p, pkt) // branch.go: the client's skill bar
			}
		}
	case 0x83:
		id, hp, maxHP, attacker := r.i64(), r.i32(), r.i32(), r.i64()
		if r.bad {
			return
		}
		c.mu.Lock()
		a := c.actors[id]
		dmg := int32(0)
		if a != nil {
			if a.known {
				dmg = a.hp - hp
			}
			a.hp, a.maxHP, a.known = hp, maxHP, true
		}
		if attacker != 0 && attacker != id { // gs SetCombatStateWhileAttack / WhileBeAttack
			now := time.Now()
			if a != nil {
				a.combatAt = now
			}
			if b := c.actors[attacker]; b != nil {
				b.combatAt = now
			}
		}
		c.mu.Unlock()
		s.onHP(id)
		if dmg > 0 && attacker != 0 && attacker != id && !isNPCID(id) {
			s.gatherHit(id) // mine.go
			s.bindHit(id)   // bind.go
		}
		if dmg > 0 && attacker != 0 && attacker != id {
			s.battleHurt(attacker, id, dmg)
			s.campHurt(attacker, id)
		}
		if isNPCID(id) && attacker != 0 && !isNPCID(attacker) && hp < maxHP {
			s.npcHurt(id, attacker, dmg) // npc_ai.go
			if dmg > 0 {
				if s.npcs != nil {
					s.npcs.recordDamage(id, attacker, dmg) // mail.go: DispatchDamageAward
				}
				if p := s.world.Get(attacker); p != nil {
					s.instPlayerHurt(attacker, s.world.snap(p).WorldTid, dmg) // instance_grade.go
				}
			}
		}
	case 0x84:
		id, killer := r.i64(), r.i64()
		if r.bad {
			return
		}
		if isNPCID(id) {
			s.npcDie(id, killer) // npc_combat.go
		} else {
			s.playerDie(id, killer)
		}
	case 0x85:
		id, hp, maxHP, mp, maxMP, walk, run := r.i64(), r.i32(), r.i32(), r.i32(), r.i32(), r.f32(), r.f32()
		if r.bad {
			return
		}
		c.mu.Lock()
		a := c.actors[id]
		if a != nil {
			a.hp, a.maxHP, a.mp, a.maxMP, a.walk, a.run, a.known = hp, maxHP, mp, maxMP, walk, run, true
		}
		c.mu.Unlock()
		s.onHP(id)
	case 0x86: // NPC normal attack range
		id, rng := r.i64(), r.f32()
		if !r.bad {
			s.npcs.setAtkRange(id, rng)
		}
	case 0x87, 0x88, 0x89: // npc_ai.go: AddAggro, AddAggroToEnemy, BeTaunted
		id, who, v := r.i64(), r.i64(), r.i32()
		if r.bad {
			return
		}
		switch e.op {
		case 0x87:
			s.npcAggro(id, who, v)
		case 0x88:
			s.npcHealAggro(id, who, v)
		default:
			s.npcTaunt(id, who, v)
		}
	case 0x8B: // equip.go: equip answer
		s.onEquipped(r)
	case 0x8C: // equip.go: player properties
		s.onProps(r)
	case 0x8D: // reward.go: experience
		s.onExp(r)
	case 0x8E: // reward.go: drop
		s.onDrop(r)
	case 0x97: // sneak.go: sneak / float on or off
		s.onObjMode(r)
	case 0x98: // shape.go: skill shape changed
		s.onObjShape(r)
	case 0x99: // summon.go: a skill summons NPCs
		s.onSummon(r)
	case 0x9A: // subobj.cpp: S2C packet broadcast around a position (SubObjects)
		world, x, z := r.i32(), r.f32(), r.f32()
		n := int(r.u32())
		pkt := r.bytes(n)
		if !r.bad && len(pkt) >= 2 {
			s.deliverS2CPos(world, x, z, pkt)
		}
	case 0x9B: // mail.go: a stored item made
		s.onItemMade(r)
	case 0x95: // learn.go: a skill learned (or refused)
		s.onLearnResult(r)
	case 0x96: // learn.go: the skills to keep
		s.onSkillSave(r)
	case 0x90: // task.go: what the quests changed
		s.onTaskActions(r)
	case 0x91: // task.go: quest data loaded
		s.onTaskLoaded(r)
	case 0x92: // buff.go: seals
		s.onSeal(r)
	case 0x93: // buff.go: buffs to save
		s.onBuffSave(r)
	case 0x94: // buff.go: moved by a skill
		s.onSkillMove(r)
	case 0x9E: // exclusive.go: quest states for the event regions
		s.onQuestStates(r)
	case 0xA2: // robot.go: what it cast
		if role, target, what, near := r.i64(), r.i64(), r.u8(), r.f32(); !r.bad {
			s.robotCast(role, target, what, near)
		}
	case 0xA3: // robot.go: the way to a target
		role := r.i64()
		way := make([][3]float32, r.u8())
		for i := range way {
			way[i] = [3]float32{r.f32(), r.f32(), r.f32()}
		}
		if !r.bad {
			s.robotWay(role, way)
		}
	case 0xA4: // cart.go: a cart that follows; mount.go: off the mount by a fight
		if id, kind, v := r.i64(), r.u8(), r.i32(); !r.bad {
			s.onFollow(id, kind, v)
		}
	case 0xA5: // fury.go: rage of a player, guard bar of a monster
		s.onFury(r)
	case 0xA6: // fury.go: a buff makes invulnerable
		s.onImmune(r)
	case 0xA0: // mine.go: the buffs a mine asks for
		if role, mine, ok := r.i64(), r.i64(), r.u8() != 0; !r.bad {
			s.onMineBuffs(role, mine, ok)
		}
	case 0x9F: // exclusive.go: the ground under a jump
		s.onValidPos(r)
	case 0x9D: // pvp.go: fights between players
		s.onPK(r)
	case 0xA1: // leaguewar.go: points and kills in the war of the guilds
		s.onWar(r)
	case 0x9C: // npc_policy.go: a skill a script's monster learned
		if id, cd, rng := r.i32(), r.i32(), r.f32(); !r.bad {
			s.npcs.onLearnedSkill(id, cd, rng)
		}
	case 0x8A: // npc_policy.go: policy skill answer
		id, skill, ret, rng := r.i64(), r.i32(), r.i32(), r.f32()
		if !r.bad {
			s.npcs.onPolicyCast(id, skill, ret, rng)
			if ret == 0 {
				s.count("npc.policy_skills")
			}
		}
	}
}

func isNPCID(id int64) bool { return uint64(id)>>56 == 1 }

// onHP shows a changed HP: self_info_00 to the player, npc_info_00 /
// player_info_00 to whoever selected the actor.
func (s *Server) onHP(id int64) {
	c := s.combat
	a, ok := c.actor(id)
	if !ok {
		return
	}
	if isNPCID(id) {
		s.npcs.setHP(id, a.hp, a.maxHP)
		for _, role := range c.watchersOf(id) {
			if p := s.world.Get(role); p != nil {
				s.sendCmd(p, "npc_info_00", a.fury.guard(map[string]any{"idNPC": id, "hp": a.hp, "maxHp": a.maxHP}))
			}
		}
		return
	}
	p := s.world.Get(id)
	if p == nil {
		return
	}
	s.sendCmd(p, "self_info_00", s.selfInfo00(p))
	v := s.world.snap(p)
	for _, role := range c.watchersOf(id) {
		if o := s.world.Get(role); o != nil {
			s.sendCmd(o, "player_info_00", playerInfo00(id, v.Level, a))
		}
	}
}

// playerDie is PlayerImpl::OnDeath for what the line has.
func (s *Server) playerDie(id, killer int64) {
	c := s.combat
	p := s.world.Get(id)
	war := s.inWar(id)                                 // leaguewar.go
	s.cureStop(id)                                     // cure.go
	inTower := s.battleFatal(id) || s.instNoRevive(id) // a tower, the maze, an arena or the chaos war: no count, no wait, the client offers no revive
	c.mu.Lock()
	a := c.actors[id]
	if a == nil || p == nil {
		c.mu.Unlock()
		return
	}
	a.dead, a.hp, a.deathAt = true, 0, time.Now()
	if !inTower {
		a.deaths++
	}
	k := int(a.deaths)
	if k > len(c.waits) {
		k = len(c.waits)
	}
	a.reviveWait = 0
	if k > 0 {
		a.reviveWait = c.waits[k-1]
	}
	deaths, wait := a.deaths, a.reviveWait
	c.mu.Unlock()
	s.bindHit(id) // bind.go
	// gs PlayerDispatcher::on_death: player_be_killed (client HOST_DIED, the
	// only packet that marks the host dead) to self, player_dead to others.
	v := s.world.snap(p)
	s.sendCmd(p, "player_be_killed", map[string]any{"idKiller": killer, "x": v.X, "y": v.Y, "z": v.Z, "autoRevive": b2i(inTower)})
	pkt := map[string]any{"idKiller": killer, "idPlayer": id}
	for _, o := range s.world.watchers(p) {
		s.sendCmd(o, "player_dead", pkt)
	}
	if !inTower {
		s.sendCmd(p, "resurrect_info", map[string]any{"dead_count": deaths, "resurrect_delay": int32(wait / time.Second),
			"instance_reborn_times": 0})
	}
	s.sendCmd(p, "self_info_00", s.selfInfo00(p))
	if !s.battleKilled(p, killer) && !s.campKilled(p, killer) { // battle.go, camp.go
		if !war {
			s.pkKilled(p, killer) // pvp.go
			s.pkDrop(p, killer)
		}
		s.instPlayerDied(p) // instance.go
	}
	if killer != 0 {
		s.instPlayerEvent(v.WorldTid, id, 0, killer) // commander.go
		s.scriptKill(killer, id)                     // mobscript.go
	}
	s.mazeLost(p) // maze.go
	s.questKilled(p, killer)
	log.Printf("gogs: role %d killed by %d (death %d)", id, killer, deaths)
}

// recordCooldown tracks a player's active skill cooldown from S2C set_cooldown.
func (c *combatSys) recordCooldown(role int64, idx, cdMs int32, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.actors[role]
	if a == nil {
		return
	}
	if cdMs <= 0 {
		delete(a.cds, idx)
		return
	}
	if a.cds == nil {
		a.cds = map[int32]skillCD{}
	}
	a.cds[idx] = skillCD{at: now.Add(time.Duration(cdMs) * time.Millisecond), most: cdMs}
}

// combatSaveCooldowns persists active combat skill cooldowns into CooldownData.
func (s *Server) combatSaveCooldowns(p *Player, v *roleData) {
	c := s.combat
	if c == nil {
		return
	}
	c.mu.Lock()
	var snap map[int32]skillCD
	if a := c.actors[p.RoleID]; a != nil && len(a.cds) > 0 {
		snap = make(map[int32]skillCD, len(a.cds))
		for k, cd := range a.cds {
			snap[k] = cd
		}
	}
	c.mu.Unlock()
	for idx, cd := range snap {
		v.Detail.CooldownData = writeCooldown(v.Detail.CooldownData, idx, cd.at, cd.most)
	}
}

// combatCooldowns returns active cooldowns merged from CooldownData and live actors.
func (s *Server) combatCooldowns(p *Player) map[int32]skillCD {
	out := map[int32]skillCD{}
	if p.info != nil {
		for k, cd := range readAllCooldowns(s.detailOf(p).CooldownData) {
			out[k] = cd
		}
	}
	if c := s.combat; c != nil {
		now := time.Now()
		c.mu.Lock()
		if a := c.actors[p.RoleID]; a != nil {
			for k, cd := range a.cds {
				if cd.at.After(now) {
					out[k] = cd
				} else {
					delete(out, k)
				}
			}
		}
		c.mu.Unlock()
	}
	return out
}

// combatKeep: HP and MP of the fight for a line switch into this line (instance.go).
func (s *Server) combatKeep(p *Player, v *roleData) {
	c := s.combat
	if c == nil {
		return
	}
	_, arena := s.ladderOf(p.RoleID)
	decided := s.battleDecided(p.RoleID)
	c.mu.Lock()
	defer c.mu.Unlock()
	if arena != nil || decided { // out of the arena with full HP
		v.Detail.Hp, v.Detail.Mp = 0, 0
		if a := c.actors[p.RoleID]; a != nil && a.known {
			v.Detail.Hp, v.Detail.Mp = a.maxHP, a.maxMP
		}
	} else if a := c.actors[p.RoleID]; a != nil && a.known {
		if !a.dead && a.hp > 0 {
			v.Detail.Hp, v.Detail.Mp = a.hp, a.mp
		} else if v.Detail.Hp <= 0 && a.maxHP > 0 {
			v.Detail.Hp, v.Detail.Mp = a.maxHP, a.maxMP
		}
	}
}

// deliverS2C sends a gs packet made by skillhost.
func (s *Server) deliverS2C(mode uint8, actor int64, pkt []byte) {
	var to []*Player
	if isNPCID(actor) {
		if mode != combatSelf {
			for _, role := range s.npcs.watchers(actor) {
				if p := s.world.Get(role); p != nil {
					to = append(to, p)
				}
			}
		}
	} else if p := s.world.Get(actor); p != nil {
		if mode != combatOthers {
			to = append(to, p)
		}
		if mode != combatSelf {
			to = append(to, s.world.watchers(p)...)
		}
	}
	name := fmt.Sprintf("s2c.%d", binary.LittleEndian.Uint16(pkt))
	if m := s.spec.Decode(gsproto.S2C, pkt); m.Name != "" {
		name = "s2c." + m.Name
	}
	for _, p := range to {
		s.sendRaw(p, pkt)
	}
	s.count(name)
}

// deliverS2CPos sends a position-scoped gs packet (e.g. SubObject enter/effect/disappear).
func (s *Server) deliverS2CPos(world int32, x, z float32, pkt []byte) {
	name := fmt.Sprintf("s2c.%d", binary.LittleEndian.Uint16(pkt))
	if m := s.spec.Decode(gsproto.S2C, pkt); m.Name != "" {
		name = "s2c." + m.Name
	}
	for _, p := range s.world.near(world, x, z) {
		s.sendRaw(p, pkt)
	}
	s.count(name)
}

// sendRaw sends an encoded gs command to a player's client.
func (s *Server) sendRaw(p *Player, data []byte) {
	g := s.gateFor(p.GateID)
	if g == nil {
		return
	}
	_ = g.send(uproto.TypeS2CLineData, &uproto.C2SLineData{Roleid: p.RoleID, UclientSid: p.UclientSid, Data: data})
}

// watchers lists the ready players that see p.
func (w *World) watchers(p *Player) []*Player {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []*Player
	if p.sneak { // sneak.go
		return nil
	}
	for id := range p.visible {
		if o := w.players[id]; o != nil && o.ready {
			out = append(out, o)
		}
	}
	return out
}

func (w *World) isReady(p *Player) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return p.ready
}
