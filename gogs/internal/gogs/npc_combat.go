package gogs

import (
	"time"

	"samnet/internal/gamedata"
)

// npc_combat.go (2026-12-09): monsters in fights (see combat.go), their
// death and respawn.
//
// Original gs: SpawnerManager::LoadNPCEntry takes the corpse time from the
// generator (dead time, 1..3600 s when set) or else the template
// (MONSTER_CONFIG dead_body_exist_time), and the respawn time from the
// generator (refresh ms / 1000) or else MONSTER_CONFIG time_refresh_default,
// else 15 s (at most 30 days). NPCImpl::OnDeath sends npc_dead (corpse flag
// = corpse time != 0) to the players around; without a corpse time the NPC
// goes away at once (message 0x12 -> LifeExhaust -> NPCDispatcher::
// disappear, object_disappear), otherwise after the corpse time. The
// spawner (MobsSpawner::Reclaim) makes it again after the respawn time at a
// new place of its area, with a new id (serial << 24) and full HP.
//
// Monsters are registered in skillhost when a player near them selects a
// target or casts; their place is sent again before the next cast when they
// wandered.

const (
	npcRefreshDefault = 15 * time.Second
	npcRefreshMax     = 2592000 * time.Second
	npcCorpseMax      = 3600 * time.Second
)

type npcCombat struct {
	hp      int32
	dead    bool
	reg     bool // registered in skillhost
	world   int32
	x, y    float32
	z       float32
	dir     uint8
	raw     []byte // MONSTER_CONFIG record; nil = service NPC, not attackable
	area    *gamedata.NPCArea
	gen     gamedata.NPCGen // spawner.go: the generator in that area
	offset  float32
	index   int
	serial  int
	tmpl    npcTmpl
	corpse  time.Duration
	refresh time.Duration

	atkRange float32 // npc_ai.go: normal attack range from skillhost
	seal     uint64  // buff.go: silent / root / idle seals
	shape    int32   // shape.go: skill shape

	dmg map[int64]int64 // mail.go: boss damage tracking for DispatchDamageAward
}

// spawnInfo keeps what the respawn needs. Caller holds n.mu.
func (n *npcSystem) spawnInfo(a *gamedata.NPCArea, gen gamedata.NPCGen, t npcTmpl, index int) npcCombat {
	cb := npcCombat{hp: t.hp, area: a, offset: gen.OffsetTerrain, index: index, tmpl: t}
	var tmplCorpse, tmplRefresh int64
	if !t.service && n.elems != nil {
		if r, err := n.elems.GetByName("MONSTER_CONFIG", gen.TID); err == nil {
			cb.raw = r.Raw
			tmplCorpse, _ = r.Int("dead_body_exist_time")
			tmplRefresh, _ = r.Int("time_refresh_default")
		}
	}
	corpse := int64(gen.DeadTime)
	if corpse == 0 {
		corpse = tmplCorpse
	}
	if corpse != 0 {
		cb.corpse = time.Duration(corpse) * time.Second
		if corpse < 0 {
			cb.corpse = time.Second
		}
		if cb.corpse > npcCorpseMax {
			cb.corpse = npcCorpseMax
		}
	}
	refresh := int64(gen.RefreshMs / 1000)
	if refresh <= 0 {
		refresh = tmplRefresh
	}
	cb.refresh = time.Duration(refresh) * time.Second
	if refresh <= 0 {
		cb.refresh = npcRefreshDefault
	}
	if cb.refresh > npcRefreshMax {
		cb.refresh = npcRefreshMax
	}
	return cb
}

// find looks an NPC up by id. Caller holds n.mu.
func (n *npcSystem) find(id int64) (*npcWorld, *NPC) {
	w := n.worlds[int32(uint16(uint64(id)>>40))]
	if w == nil {
		return nil, nil
	}
	return w, w.npcs[id]
}

// watchers lists the roles whose client has the NPC.
func (n *npcSystem) watchers(id int64) []int64 {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []int64
	for role, ids := range n.seen {
		if ids[id] {
			out = append(out, role)
		}
	}
	return out
}

// dropRegistered: skillhost restarted, register the monsters again.
func (n *npcSystem) dropRegistered() {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, w := range n.worlds {
		for _, o := range w.npcs {
			o.cb.reg = false
			if o.sc != nil {
				o.sc.taught = false
			}
		}
	}
}

func (n *npcSystem) setHP(id int64, hp, maxHP int32) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, o := n.find(id); o != nil && !o.cb.dead {
		o.cb.hp = hp
		if maxHP > 0 {
			o.MaxHP = maxHP
		}
	}
}

// recordDamage accumulates player damage on monsters that carry id_damage_award.
func (n *npcSystem) recordDamage(id, role int64, dmg int32) {
	if dmg <= 0 {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	_, o := n.find(id)
	if o == nil || o.cb.dead || len(o.cb.raw) < 1048 || int32(le32(o.cb.raw, 1044)) <= 0 {
		return
	}
	if o.cb.dmg == nil {
		o.cb.dmg = map[int64]int64{}
	}
	o.cb.dmg[role] += int64(dmg)
}

// curHP is the HP npc_info_00 shows.
func (n *npcSystem) curHP(o *NPC) int32 {
	n.mu.Lock()
	defer n.mu.Unlock()
	if o.cb.dead {
		return 0
	}
	if o.cb.hp <= 0 || o.cb.hp > o.MaxHP {
		return o.MaxHP
	}
	return o.cb.hp
}

// syncNPCs registers the monsters a player sees (ADD_NPC) and sends the
// place of the ones that wandered since.
func (s *Server) syncNPCs(p *Player) {
	c := s.combat
	if c == nil || s.npcs == nil || !c.link.up() {
		return
	}
	n := s.npcs
	var adds, sides, moves []*skillW
	var added []int64
	addedWorlds := map[int32]bool{}
	n.mu.Lock()
	for id := range n.seen[p.RoleID] {
		_, o := n.find(id)
		if o == nil || o.cb.raw == nil || o.cb.dead {
			continue
		}
		cb := &o.cb
		if !cb.reg {
			w := n.regMsg(o)
			adds, sides = append(adds, w), append(sides, n.sideMsg(o))
			added = append(added, o.ID)
			addedWorlds[o.World] = true
		} else if cb.world == o.World && cb.x == o.X && cb.y == o.Y && cb.z == o.Z && cb.dir == o.Dir {
			continue
		} else {
			moves = append(moves, (&skillW{}).i64(o.ID).i32(o.World).f32(o.X).f32(o.Y).f32(o.Z).u8(o.Dir))
		}
		cb.world, cb.x, cb.y, cb.z, cb.dir = o.World, o.X, o.Y, o.Z, o.Dir
	}
	n.mu.Unlock()
	s.sendNPCRegs(added, addedWorlds, append(adds, sides...), len(adds))
	for _, w := range moves {
		c.link.send(0x05, w)
	}
}

// sendNPCRegs sends the ADD_NPCs, the first num of msgs, and their factions.
func (s *Server) sendNPCRegs(ids []int64, worlds map[int32]bool, msgs []*skillW, num int) {
	c := s.combat
	if num == 0 {
		return
	}
	c.mu.Lock()
	for _, id := range ids {
		if c.actors[id] == nil {
			c.actors[id] = &combatActor{npc: true}
		}
	}
	c.mu.Unlock()
	for wk := range worlds {
		c.ensureWorldMap(wk)
	}
	for i, w := range msgs {
		if i < num {
			c.link.send(0x03, w)
		} else {
			c.link.send(0x25, w)
		}
	}
	limits, rewards := s.npcs.tuneMsgs(ids) // bosstune.go
	for _, w := range limits {
		c.link.send(0x33, w)
	}
	for _, w := range rewards {
		c.link.send(0x34, w)
	}
	s.count("combat.npc_registered")
}

// regCasters registers monsters nobody sees whose scripts cast a skill: the
// win monster of a maze floor far from the players has to kill itself. Also the
// defenders of the blood arena as soon as they stand there.
func (s *Server) regCasters(ids []int64) {
	if len(ids) == 0 {
		return
	}
	n := s.npcs
	var adds, sides []*skillW
	var added []int64
	worlds := map[int32]bool{}
	n.mu.Lock()
	for _, id := range ids {
		if _, o := n.find(id); o != nil && o.cb.raw != nil && !o.cb.dead && !o.cb.reg {
			adds, sides, added = append(adds, n.regMsg(o)), append(sides, n.sideMsg(o)), append(added, id)
			worlds[o.World] = true
			o.cb.world, o.cb.x, o.cb.y, o.cb.z, o.cb.dir = o.World, o.X, o.Y, o.Z, o.Dir
		}
	}
	n.mu.Unlock()
	s.sendNPCRegs(added, worlds, append(adds, sides...), len(adds))
}

// regMsg is ADD_NPC of a monster; from now on skillhost has it. Caller holds
// n.mu.
func (n *npcSystem) regMsg(o *NPC) *skillW {
	cb := &o.cb
	ext := npcBaseProp(cb.raw)
	put32(ext, 0, uint32(o.MaxHP)) // hp * hp_factor, at least hp_min (npc.go tmpl)
	if iw := n.insts[o.World]; iw != nil {
		iw.ratio.apply(ext)
	}
	w := &skillW{}
	w.i64(o.ID).i32(o.World).f32(o.X).f32(o.Y).f32(o.Z).u8(o.Dir).i32(int32(o.TID)).u8(o.Level).
		i32(cb.hp).u8(1).u16(uint16(len(ext))).raw(ext)
	npcAddTail(w, cb.raw, o.Strong) // npc_ai.go
	npcRewardTail(w, cb.raw)        // reward.go
	// summon.go: master, u8 bit 0 its damage counts for the master, bit 1 not attackable
	if o.owner != 0 { // exclusive.go: bit 2, the first field is the only player it fights
		w.i64(o.owner).u8(uint8(b2i(o.noHit))<<1 | 4)
	} else if o.sm != nil {
		fl := uint8(b2i(o.sm.killToMaster) | b2i(!o.sm.attackable)<<1)
		if o.sm.inheritMask != 0 {
			fl |= 16
		}
		if o.sm.servant > 0 {
			fl |= 32
		}
		w.i64(o.sm.master).u8(fl)
		if o.sm.inheritMask != 0 {
			w.u32(o.sm.inheritMask)
		}
		if o.sm.servant > 0 {
			w.i32(o.sm.servant)
		}
	} else if c := o.call; c != nil && c.mode != 0 { // questunit.go: bit 3, only the caller's side fights it
		w.i64(c.role).u8(uint8(b2i(o.noHit))<<1 | 8).u8(uint8(c.mode)).i64(c.team).i64(c.league)
	} else if o.noHit { // npc_faction.go
		w.i64(0).u8(2)
	} else if o.shadow != nil || o.power != nil {
		w.i64(0).u8(0)
	}
	if sh := o.shadow; sh != nil { // ladder.go: active_prop and skills of a player
		w.u32(uint32(len(sh.props))).raw(sh.props).u32(uint32(len(sh.skills))).raw(sh.skills)
	} else if o.power != nil {
		w.u32(0).u32(0)
	}
	if v := o.power; v != nil { // blood.go
		w.i32(v.hp).i32(v.high).i32(v.low).i32(v.def)
		n.bloodNPC(o)
	}
	if iw := n.insts[o.World]; iw != nil && iw.ladder {
		n.ladderNPC(o)
	}
	cb.reg = true
	return w
}

// npcDie is NPCImpl::OnDeath: npc_dead around, the corpse, then away.
func (s *Server) npcDie(id, killer int64) {
	n := s.npcs
	n.mu.Lock()
	_, o := n.find(id)
	if o == nil || o.cb.dead {
		n.mu.Unlock()
		return
	}
	o.cb.dead, o.cb.hp = true, 0
	o.mv.on, o.mv.cruising = false, false
	w, _ := n.find(id)
	n.polDeath(w, o, killer) // npc_policy.go
	n.bossGone(o)            // leaguemine.go
	o.ai = nil
	n.deathDeeds(w, o)              // minion.go: scene data, monsters and mines when dead
	n.instDeathEvent(w, killer, id) // commander.go
	n.campNPCDied(w, o)             // camp.go
	corpse := o.cb.corpse
	world, tid := o.World, o.TID
	var awardID int32
	if len(o.cb.raw) >= 1048 {
		awardID = int32(le32(o.cb.raw, 1044))
	}
	dmgSnap := o.cb.dmg
	o.cb.dmg = nil
	n.mu.Unlock()
	if awardID > 0 && len(dmgSnap) > 0 {
		s.dispatchDamageAward(awardID, dmgSnap)
	}
	s.instNPCDied(world, tid) // instance.go: the win monster
	s.battleNPCKilled(killer, tid)
	s.bloodFoeDied(world, id, killer)
	pkt := map[string]any{"idNPC": id, "idKiller": killer, "knockBack": 0, "corpse_delay": b2i(corpse > 0), "damage_type": 0}
	for _, role := range n.watchers(id) {
		if p := s.world.Get(role); p != nil {
			s.sendCmd(p, "npc_dead", pkt)
		}
	}
	s.scriptKill(killer, id) // mobscript.go
	s.count("combat.npc_dead")
	s.npcFlush()
	time.AfterFunc(corpse, func() { s.npcDisappear(id) })
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// npcDisappear takes the dead NPC off the map and starts the respawn timer.
func (s *Server) npcDisappear(id int64) {
	n := s.npcs
	n.mu.Lock()
	w, o := n.find(id)
	if o == nil {
		n.mu.Unlock()
		return
	}
	n.removeLocked(w, o) // spawner.go
	n.respawnLater(o)
	n.mu.Unlock()
	s.npcFlush()
}

// npcRespawn makes a dead NPC again (new id, new place in its area).
func (s *Server) npcRespawn(old *NPC) {
	n := s.npcs
	n.mu.Lock()
	w := n.worlds[old.World]
	if w == nil || !old.mayRespawn() { // its controller went off, or iMaxNum
		n.mu.Unlock()
		return
	}
	cb := old.cb
	cb.serial = (cb.serial + 1) & 0xffff
	if cb.serial == 0 {
		cb.serial = 1
	}
	cb.dead, cb.reg, cb.hp, cb.shape, cb.seal, cb.dmg = false, false, old.MaxHP, 0, 0, nil
	x, y, z, onTerrain := n.genPos(w, cb.area, cb.offset)
	t := cb.tmpl
	o := &NPC{ID: npcID(w.tid, cb.index) | int64(cb.serial)<<24, TID: old.TID, World: w.tid, X: x, Y: y, Z: z,
		Dir: dirByte(cb.area.Dir), Seed: uint16(n.rnd.Intn(1 << 16)), Level: old.Level, Faction: t.faction,
		Stand: old.Stand, MaxHP: old.MaxHP, Service: old.Service, AreaID: old.AreaID,
		Strong: t.strongMin + (t.strongMax-t.strongMin)*n.rnd.Float32(), cb: cb, sa: old.sa, epoch: old.epoch, owner: old.owner}
	o.noHit = o.cb.raw != nil && !n.hittable(o)
	o.sa.made++
	if life := cb.area.LifeTime; life > 0 {
		o.until = time.Now().Add(time.Duration(life) * time.Second)
	}
	n.initMover(o, t, onTerrain, cb.offset)
	if g := cb.gen; g.Path > 0 {
		n.setPath(w, o, g.Path, int(g.Loop), g.Speed != 0)
	}
	n.minionsGone(old.ID) // SummonManager::ClearAll at Reborn
	n.place(w, o)
	n.scriptReborn(w, old, o) // mobscript.go
	n.mu.Unlock()
	s.count("combat.npc_respawn")
	s.npcFlush()
}
