package gogs

// summon.go: summons of skills (libskill Skill::CreateMinors).
//
// libskill calls ObjectInterface::CreateMinors(pack, ...) with a
// SUMMON_MONSTER_NPC_PACK_CONFIG id; skillhost sends 0x99 {i64 master, u32
// pack, u8 at pos, f32 x, y, z}. The players' skills that do it: 702 / 705
// (dancer runes, pack 8488 / 8492: one NPC for 15 s that follows and helps)
// and 1026 / 1028 (the war machine shape, 8039 / 8035: 1 and 4 aggressive
// NPCs for 10 / 20 s at the master's level).
//
// Original gs (ObjectInterface::CreateMinors 0x5b4566, SummonManager,
// MercenaryImpl):
//   - num units; each one's template is MONSTER_NPC_PACK_CONFIG
//     monster_npc_pack_id (itemdataman::generate_monster_from_package:
//     none when Rand(0,1) > active_rate, else RandSelect of the rates);
//   - place: the skill's position when the skill gives one and
//     is_summon_to_specific_pos, else a random place within summon_range
//     of the master (summon_range_type 0, World::GetTerrainPos) or points
//     summon_range around it (GenSummonPos; here evenly on a circle within
//     summon_range_angle);
//   - direction: summon_direction_type 1 / 2 (towards the place / the
//     master's direction, turned by summon_angle), else random;
//   - level: level_mode 0 the template's, 1 / 2 the master's (1: the team
//     average; no teams on the line);
//   - SummonManager::TestSummonUnit: SUMMON_CATEGORY_CONFIG max_count
//     [summon_category] units per category (50 in all); a full category
//     reuses the slot of its oldest unit (it goes away);
//   - MercenaryImpl: the master's side (faction of the leader), lives
//     exist_time seconds (0: as long as the master stays), npc infos carry
//     state 0x10000000000 {idSummonedMaster, team, league, tidSummonPack};
//     follow_attack (SummonManager::NotifyStartAttack): it attacks what the
//     master attacks; aggressive templates find monsters themselves;
//     link_kill_to_master: its damage counts for the master (exp, drops,
//     quests).
// Here: the AI beat (npc_ai.go) runs summonBeat for them: fight the target
// of the aggro list, else follow the master (follow_on_summon; from 5 m on,
// beyond 30 m it is put next to him, PuppetPolicy::OnHeartbeat). Monsters
// fight back an attackable summon (MONSTER_CONFIG can_be_attack, and with
// link_pk_mode_to_master 0 a faction they are enemies of). The summon goes
// when its time is up, when the master leaves or changes
// world (gs SummonManager::ClearAll runs only in NPCImpl::Reborn).
// summon_prop_inherit_mask (ModifyPropFromMaster) and VictimCreateMinors
// (0x99 with optional trailing radius for player or NPC victims) are
// implemented with skillhost. A summon of a servant (summon_param_servant_id)
// takes the parameters the servant has at that moment. Not done:
// master_cast_skill_on_summon, extra UI, exclusive visibility. Units called by
// quests: questunit.go.

import (
	"encoding/binary"
	"log"
	"math"
	"time"
)

const (
	stateSummon        = uint64(0x10000000000) // npc_info: idSummonedMaster ...
	summonIndexBase    = 0xc00000              // npc ids of summons: index from here (24 bits)
	summonTotalMax     = 50                    // SummonManager slots
	summonFollowNear   = 2.5                   // metres: close enough to the master
	summonFollowFar    = 5                     // metres: from here on it follows him
	summonTeleportFar  = 30                    // metres: put it next to the master
	summonAggroDefault = 20                    // sight of a summon without sight_range
)

// npcSummon marks an NPC that a player summoned (NPC.sm). Guarded by npcSystem.mu.
type npcSummon struct {
	master       int64
	pack         uint32 // SUMMON_MONSTER_NPC_PACK_CONFIG id
	category     int32
	born         time.Time
	until        time.Time // zero: no time limit
	followAttack bool
	aggressive   bool // MONSTER_CONFIG aggressive_mode: finds monsters in sight
	sight        float32
	killToMaster bool
	attackable   bool // MONSTER_CONFIG can_be_attack
	follow       bool // follow_on_summon
	inheritMask  uint32
	servant      int32 // summon_param_servant_id: its skills use the numbers of this servant
}

type summonCfg struct {
	id, pack, num, levelMode, exist         int32
	rng                                     float32
	rngType, rngAngle                       int32
	followAttack, killToMaster, specificPos bool
	follow, logout, linkPK                  bool
	category, dirType, angle                int32
	kind                                    int32 // exclusive_mode (questunit.go), 3: the boss of a guild (leaguemine.go)
	inheritMask                             uint32
	servant                                 int32 // summon_param_servant_id
}

func (n *npcSystem) summonCfg(id uint32) (summonCfg, bool) {
	if n.elems == nil {
		return summonCfg{}, false
	}
	r, err := n.elems.GetByName("SUMMON_MONSTER_NPC_PACK_CONFIG", id)
	if err != nil || len(r.Raw) < 100 {
		return summonCfg{}, false
	}
	b := r.Raw
	i := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
	var inherit uint32
	if len(b) >= 120 {
		inherit = binary.LittleEndian.Uint32(b[116:])
	}
	servant, _ := r.Int("summon_param_servant_id")
	return summonCfg{id: int32(id), pack: i(8), num: i(12), levelMode: i(16), exist: i(20),
		rng: math.Float32frombits(uint32(i(24))), rngType: i(28), rngAngle: i(32),
		follow: i(36) != 0, logout: i(40) != 0, linkPK: i(68) != 0, kind: i(48), followAttack: i(44) != 0, killToMaster: i(64) != 0, specificPos: i(84) != 0,
		category: i(88), dirType: i(92), angle: i(96), inheritMask: inherit, servant: int32(servant)}, true
}

// summonMax is SUMMON_CATEGORY_CONFIG max_count[category] (NPCTemplateManager::GetMaxSummonCountByCategory).
func (n *npcSystem) summonMax(category int32) int {
	if n.elems == nil || category < 0 || category >= 32 {
		return 0
	}
	dt := n.elems.Schema.DataType("SUMMON_CATEGORY_CONFIG")
	for _, id := range n.elems.IDs(dt) {
		if r, err := n.elems.Get(dt, id); err == nil && len(r.Raw) >= 8+4*32 {
			return int(int32(binary.LittleEndian.Uint32(r.Raw[8+4*category:])))
		}
	}
	return 0
}

// monsterFromPack is itemdataman::generate_monster_from_package(pack, false).
func (n *npcSystem) monsterFromPack(pack int32) uint32 {
	r, err := n.elems.GetByName("MONSTER_NPC_PACK_CONFIG", uint32(pack))
	if err != nil || len(r.Raw) < 76 {
		return 0
	}
	b := r.Raw
	f := func(off int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[off:])) }
	if n.rnd.Float32() > f(8) {
		return 0
	}
	var sum float32
	for i := 0; i < 8; i++ {
		sum += f(16 + 8*i)
	}
	if sum <= 0 {
		return 0
	}
	x := n.rnd.Float32() * sum
	for i := 0; i < 8; i++ {
		if x -= f(16 + 8*i); x < 0 {
			return binary.LittleEndian.Uint32(b[12+8*i:])
		}
	}
	return binary.LittleEndian.Uint32(b[12:])
}

// summonsOf lists a master's summons. Caller holds n.mu.
func (n *npcSystem) summonsOf(master int64) []*NPC {
	var out []*NPC
	for _, w := range n.worlds {
		for _, o := range w.npcs {
			if o.sm != nil && o.sm.master == master && !o.cb.dead {
				out = append(out, o)
			}
		}
	}
	return out
}

// onSummon is skillhost event 0x99 (CreateMinors / VictimCreateMinors).
func (s *Server) onSummon(r *skillR) {
	master, pack, atPos := r.i64(), r.u32(), r.u8() != 0
	pos := [3]float32{r.f32(), r.f32(), r.f32()}
	if r.bad || s.npcs == nil {
		return
	}
	var radius float32
	if len(r.b)-r.off >= 4 {
		radius = r.f32()
	}
	if isNPCID(master) {
		n := s.npcs
		n.mu.Lock()
		w, o := n.find(master)
		var made []*NPC
		if o != nil && !o.cb.dead && w != nil {
			at := &pos
			if !atPos {
				at = nil
			}
			made = n.createMinions(w, srcOf(o), int32(pack), at, radius)
		}
		n.mu.Unlock()
		s.npcFlush()
		if len(made) > 0 {
			s.count("npc.summoned")
			s.summonShow(made[0].World)
		}
		return
	}
	p := s.world.Get(master)
	if p == nil || s.isDead(p) {
		return
	}
	v := s.world.snap(p)
	n := s.npcs
	n.mu.Lock()
	cfg, ok := n.summonCfg(pack)
	if !ok || cfg.num <= 0 {
		n.mu.Unlock()
		log.Printf("gogs: role %d summon pack %d unknown", master, pack)
		return
	}
	at := &pos
	if !atPos || !cfg.specificPos {
		at = nil
	}
	made := n.summonUnits(n.world(v.WorldTid), v, cfg, at, radius)
	n.mu.Unlock()
	s.npcFlush()
	if len(made) == 0 {
		return
	}
	s.count("npc.summoned")
	s.syncNPCs(p) // registered in skillhost at once: it fights from now on
}

// summonUnits is ObjectInterface::CreateMinors for units on the side of the
// player v; at: the given place, rng metres around it (nil: around him).
// Caller holds n.mu and calls npcFlush.
func (n *npcSystem) summonUnits(w *npcWorld, v Player, cfg summonCfg, at *[3]float32, rng float32) []*NPC {
	var made []*NPC
	maxCat := n.summonMax(cfg.category)
	now := time.Now()
	for i := int32(0); i < cfg.num; i++ {
		tid := n.monsterFromPack(cfg.pack)
		if tid == 0 {
			continue
		}
		t := n.tmpl(tid, false)
		mr, err := n.elems.GetByName("MONSTER_CONFIG", tid)
		if !t.ok || err != nil {
			continue
		}
		t, raw := n.instMob(w, tid, t, mr.Raw) // npc_level.go
		// SummonManager::TestSummonUnit
		mine := n.summonsOf(v.RoleID)
		inCat := 0
		var oldest *NPC
		for _, o := range mine {
			if o.sm.category == cfg.category {
				inCat++
				if oldest == nil || o.sm.born.Before(oldest.sm.born) {
					oldest = o
				}
			}
		}
		if inCat >= maxCat {
			if oldest == nil {
				continue
			}
			ow, _ := n.find(oldest.ID)
			n.removeLocked(ow, oldest)
		} else if len(mine) >= summonTotalMax {
			continue
		}
		// place
		x, y, z := v.X, v.Y, v.Z
		switch {
		case at != nil:
			y = at[1]
			x, z = n.terrainPos(w, at[0], y, at[2], rng)
		case cfg.rngType != 0 && cfg.rng > 0:
			span := float64(cfg.rngAngle)
			if span <= 0 || span > 360 {
				span = 360
			}
			a := float64(v.Dir)/128*math.Pi + (float64(i)+0.5)/float64(cfg.num)*span*math.Pi/180 - span*math.Pi/360
			x, z = v.X+cfg.rng*float32(math.Cos(a)), v.Z+cfg.rng*float32(math.Sin(a))
		default:
			x, z = n.terrainPos(w, x, y, z, cfg.rng)
		}
		onTerrain := false
		if h, ok := w.terrain.HeightAt(x, z); ok && math.Abs(float64(h-y)) < 5 {
			y, onTerrain = h, true
		}
		dir := uint8(n.rnd.Intn(256))
		turn := float64(cfg.angle) * math.Pi / 180
		switch cfg.dirType {
		case 1:
			dx, dz := float64(x-v.X), float64(z-v.Z)
			dir = dirByte([3]float32{float32(dx*math.Cos(turn) - dz*math.Sin(turn)), 0, float32(dz*math.Cos(turn) + dx*math.Sin(turn))})
		case 2:
			a := float64(v.Dir)/128*math.Pi + turn
			dir = dirByte([3]float32{float32(math.Cos(a)), 0, float32(math.Sin(a))})
		}
		level := t.level
		if cfg.levelMode == 1 || cfg.levelMode == 2 {
			level = v.Level
		}
		n.summonSeq = (n.summonSeq + 1) % 0x3fffff
		id := npcID(w.tid, summonIndexBase+n.summonSeq)
		o := &NPC{ID: id, TID: tid, World: w.tid, X: x, Y: y, Z: z, Dir: dir, Seed: uint16(n.rnd.Intn(1 << 16)),
			Level: level, Faction: t.faction, MaxHP: w.mobHP(t.hp), Strong: 1}
		n.initMover(o, t, onTerrain, 0)
		o.mv.on = false
		o.cb = npcCombat{hp: o.MaxHP, raw: raw, tmpl: t, corpse: time.Second}
		ap := npcAIParamsOf(mr.Raw)
		canHit, _ := mr.Int("can_be_attack")
		// with its own faction it is an enemy of monsters only if theirs says so
		attackable := canHit != 0 && (cfg.linkPK || n.factionEnemies(monsterFaction)&t.faction != 0)
		sm := &npcSummon{master: v.RoleID, pack: uint32(cfg.id), category: cfg.category, born: now, followAttack: cfg.followAttack,
			aggressive: ap.aggressive, sight: ap.sight, killToMaster: cfg.killToMaster, attackable: attackable, follow: cfg.follow,
			inheritMask: cfg.inheritMask, servant: cfg.servant}
		if sm.sight <= 0 {
			sm.sight = summonAggroDefault
		}
		if cfg.exist > 0 {
			sm.until = now.Add(time.Duration(cfg.exist) * time.Second)
		}
		o.sm = sm
		o.ai = &npcAI{aggro: map[int64]int32{}, lastX: x, lastY: y, lastZ: z}
		n.place(w, o)
		made = append(made, o)
	}
	return made
}

// summonShow lets the players of a world see new summons.
func (s *Server) summonShow(world int32) {
	for _, v := range s.world.Players() {
		if v.WorldTid != world {
			continue
		}
		if p := s.world.Get(v.RoleID); p != nil && s.world.isReady(p) {
			s.refreshNPCs(p)
		}
	}
}

// npcRemove takes an NPC off the map without a corpse or a respawn.
func (s *Server) npcRemove(id int64) {
	n := s.npcs
	n.mu.Lock()
	w, o := n.find(id)
	if o == nil {
		n.mu.Unlock()
		return
	}
	n.removeLocked(w, o) // spawner.go
	n.mu.Unlock()
	s.npcFlush()
}

// summonLeave: the master left the line, its summons go.
func (s *Server) summonLeave(master int64) {
	if s.npcs == nil {
		return
	}
	s.npcs.mu.Lock()
	var ids []int64
	for _, o := range s.npcs.summonsOf(master) {
		ids = append(ids, o.ID)
	}
	s.npcs.mu.Unlock()
	for _, id := range ids {
		s.npcRemove(id)
	}
}

// summonFollowAggro: the master hit a monster (AddAggro with the master as
// the attacker); summons with follow_attack take it as their enemy
// (SummonManager::NotifyStartAttack). Caller holds n.mu.
func (n *npcSystem) summonFollowAggro(master, monster int64, now time.Time) {
	if _, m := n.find(monster); m == nil || m.sm != nil || m.cb.dead {
		return
	}
	for _, o := range n.summonsOf(master) {
		if o.sm.followAttack && o.ai != nil {
			if _, ok := o.ai.aggro[monster]; !ok {
				o.ai.order = append(o.ai.order, monster)
			}
			o.ai.aggro[monster]++
		}
	}
}

// summonTargets: positions of the attackable summons for the monsters'
// fight beat (they are in its target map like players). Caller holds n.mu.
func (n *npcSystem) summonTargets(players map[int64]npcAIPlayer) {
	for _, w := range n.worlds {
		for _, o := range w.npcs {
			if o.sm != nil && o.sm.attackable && !o.cb.dead {
				players[o.ID] = npcAIPlayer{world: o.World, x: o.X, y: o.Y, z: o.Z, hp: o.cb.hp, body: npcBody(o.cb.raw, o.Strong)}
			}
		}
	}
}

// summonBeat is one AI beat of a summon. Caller holds n.mu.
func (n *npcSystem) summonBeat(w *npcWorld, o *NPC, players map[int64]npcAIPlayer, now time.Time, out *npcAIOut) []npcMoveMsg {
	sm, ai := o.sm, o.ai
	m, ok := players[sm.master]
	if !ok && n.ext != nil { // a dead master keeps them
		m, ok = n.ext.people[sm.master]
	}
	if !ok || m.world != o.World || (!sm.until.IsZero() && now.After(sm.until)) {
		out.unsummon = append(out.unsummon, o.ID)
		return nil
	}
	p := npcAIParamsOf(o.cb.raw)
	// the target: an enemy of the aggro list still near, the oldest first
	var target *NPC
	keep := ai.order[:0]
	for _, id := range ai.order {
		_, t := n.find(id)
		if t == nil || t.cb.dead || t.World != o.World || t.sm != nil || dist2D(o.X, o.Z, t.X, t.Z) >= p.ignore ||
			dist2D(m.x, m.z, t.X, t.Z) >= p.ignore {
			delete(ai.aggro, id)
			continue
		}
		keep = append(keep, id)
		if target == nil {
			target = t
		}
	}
	ai.order = keep
	if target == nil && sm.aggressive { // finds a monster in sight
		var best float32
		for _, t := range n.around(w, o.X, o.Z) {
			if t.sm != nil || t.cb.dead || t.cb.raw == nil || t.Service || t.hiddenFrom(sm.master) {
				continue
			}
			if d := dist2D(o.X, o.Z, t.X, t.Z); d <= sm.sight && (target == nil || d < best) {
				target, best = t, d
			}
		}
		if target != nil {
			ai.aggro[target.ID] = 1
			ai.order = append(ai.order, target.ID)
		}
	}
	if target != nil && p.attacks && p.atk > 0 && p.strategy != aiNothing && o.cb.reg {
		ai.target = target.ID
		rng := o.cb.atkRange
		if rng <= 0 {
			rng = npcAIDefaultRange
		}
		rng += npcBody(o.cb.raw, o.Strong) + npcBody(target.cb.raw, target.Strong)
		d := dist2D(o.X, o.Z, target.X, target.Z)
		if d <= rng {
			var msgs []npcMoveMsg
			o.Dir = dirByte([3]float32{target.X - o.X, 0, target.Z - o.Z})
			if ai.moved {
				msgs = append(msgs, n.aiStop(o, p))
			}
			out.attacks = append(out.attacks, [2]int64{o.ID, target.ID})
			return msgs
		}
		if p.run > 0 && !p.fixed() {
			stopAt := rng * 0.8
			if stopAt < 0.8 {
				stopAt = 0.8
			}
			return n.aiStep(w, o, p, target.X, target.Z, d-stopAt)
		}
		return nil
	}
	ai.target = 0
	// follow the master
	d := dist2D(o.X, o.Z, m.x, m.z)
	if !sm.follow || m.dead {
		d = 0
	}
	if d > summonTeleportFar || p.run <= 0 && d > summonFollowFar {
		var msgs []npcMoveMsg
		if ai.moved {
			msgs = append(msgs, n.aiStop(o, p))
		}
		a := n.rnd.Float64() * 2 * math.Pi
		n.setNPCPos(w, o, m.x+float32(math.Cos(a))*summonFollowNear*0.8, m.z+float32(math.Sin(a))*summonFollowNear*0.8)
		if !o.mv.terrain {
			o.Y = m.y
		}
		ai.moved = false
		return append(msgs, npcMoveMsg{id: o.ID, x: o.X, y: o.Y, z: o.Z, flags: moveFlagStop, speed: speedFixed(p.run), dir: o.Dir,
			useTime: uint16(npcAIBeat / time.Millisecond)})
	}
	if d > summonFollowFar || ai.moved && d > summonFollowNear {
		if step := p.run * float32(npcAIBeat) / float32(time.Second); !o.mv.terrain && d > 0 { // floors and stairs
			o.Y += (m.y - o.Y) * min(step/d, 1)
		}
		return n.aiStep(w, o, p, m.x, m.z, d-summonFollowNear*0.6)
	}
	if ai.moved {
		return []npcMoveMsg{n.aiStop(o, p)}
	}
	return nil
}
