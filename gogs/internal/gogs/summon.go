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
//     is_summon_to_specific_pos, else the master's place
//     (summon_range_type 0) or points summon_range around it
//     (GenSummonPos; here evenly on a circle within summon_range_angle);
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
// of the aggro list, else follow the master (teleport when far). Monsters
// fight back an attackable summon (MONSTER_CONFIG can_be_attack). The
// summon goes when its time is up, when the master leaves or changes
// world (gs SummonManager::ClearAll runs only in NPCImpl::Reborn). Not
// done: summon_prop_inherit_mask (properties of the master),
// master_cast_skill_on_summon, extra UI, exclusive visibility, servant
// summons (summon_param_servant_id).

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
	logoutGone   bool // unsummon_on_logout (all go here when the master leaves)
}

type summonCfg struct {
	pack, num, levelMode, exist             int32
	rng                                     float32
	rngType, rngAngle                       int32
	followAttack, killToMaster, specificPos bool
	logout                                  bool
	category, dirType, angle                int32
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
	return summonCfg{pack: i(8), num: i(12), levelMode: i(16), exist: i(20),
		rng: math.Float32frombits(uint32(i(24))), rngType: i(28), rngAngle: i(32),
		logout: i(40) != 0, followAttack: i(44) != 0, killToMaster: i(64) != 0, specificPos: i(84) != 0,
		category: i(88), dirType: i(92), angle: i(96)}, true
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

// onSummon is skillhost event 0x99.
func (s *Server) onSummon(r *skillR) {
	master, pack, atPos := r.i64(), r.u32(), r.u8() != 0
	px, py, pz := r.f32(), r.f32(), r.f32()
	_ = py
	if r.bad || s.npcs == nil {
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
	w := n.world(v.WorldTid)
	var made []*NPC
	var gone []int64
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
		mine := n.summonsOf(master)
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
			oldest.cb.dead = true // goes below
			gone = append(gone, oldest.ID)
		} else if len(mine) >= summonTotalMax {
			continue
		}
		// place
		x, z := v.X, v.Z
		switch {
		case atPos && cfg.specificPos:
			x, z = px, pz
		case cfg.rngType != 0 && cfg.rng > 0:
			span := float64(cfg.rngAngle)
			if span <= 0 || span > 360 {
				span = 360
			}
			a := float64(v.Dir)/128*math.Pi + (float64(i)+0.5)/float64(cfg.num)*span*math.Pi/180 - span*math.Pi/360
			x, z = v.X+cfg.rng*float32(math.Cos(a)), v.Z+cfg.rng*float32(math.Sin(a))
		}
		y := v.Y
		onTerrain := false
		if h, ok := w.terrain.HeightAt(x, z); ok {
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
		o.cell = cellKey{world: w.tid, cx: int32(math.Floor(float64(x / n.radius))), cz: int32(math.Floor(float64(z / n.radius)))}
		n.initMover(o, t, onTerrain, 0)
		o.mv.on = false
		o.cb = npcCombat{hp: o.MaxHP, raw: raw, tmpl: t, corpse: time.Second}
		ap := npcAIParamsOf(mr.Raw)
		canHit, _ := mr.Int("can_be_attack")
		sm := &npcSummon{master: master, pack: pack, category: cfg.category, born: now, followAttack: cfg.followAttack,
			aggressive: ap.aggressive, sight: ap.sight, killToMaster: cfg.killToMaster, attackable: canHit != 0, logoutGone: cfg.logout}
		if sm.sight <= 0 {
			sm.sight = summonAggroDefault
		}
		if cfg.exist > 0 {
			sm.until = now.Add(time.Duration(cfg.exist) * time.Second)
		}
		o.sm = sm
		o.ai = &npcAI{aggro: map[int64]int32{}, lastX: x, lastY: y, lastZ: z}
		w.npcs[id] = o
		w.cells[o.cell] = append(w.cells[o.cell], o)
		made = append(made, o)
	}
	n.mu.Unlock()
	for _, id := range gone {
		s.npcRemove(id)
	}
	if len(made) == 0 {
		return
	}
	s.count("npc.summoned")
	s.summonShow(v.WorldTid)
	s.syncNPCs(p) // registered in skillhost at once: it fights from now on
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
	delete(w.npcs, id)
	cell := w.cells[o.cell]
	for i, v := range cell {
		if v == o {
			w.cells[o.cell] = append(cell[:i:i], cell[i+1:]...)
			break
		}
	}
	var roles []int64
	for role, ids := range n.seen {
		if ids[id] {
			delete(ids, id)
			roles = append(roles, role)
		}
	}
	n.mu.Unlock()
	for _, role := range roles {
		if p := s.world.Get(role); p != nil {
			s.sendCmd(p, "object_disappear", map[string]any{"idObj": id})
		}
	}
	s.combat.remove(id)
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
				players[o.ID] = npcAIPlayer{world: o.World, x: o.X, y: o.Y, z: o.Z, hp: o.cb.hp}
			}
		}
	}
}

// summonBeat is one AI beat of a summon. Caller holds n.mu.
func (n *npcSystem) summonBeat(w *npcWorld, o *NPC, players map[int64]npcAIPlayer, now time.Time, out *npcAIOut) []npcMoveMsg {
	sm, ai := o.sm, o.ai
	m, ok := players[sm.master]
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
			if t.sm != nil || t.cb.dead || t.cb.raw == nil || t.Service {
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
	if target != nil && p.attacks && o.cb.reg {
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
		if p.run > 0 {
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
	if d > summonTeleportFar || p.run <= 0 && d > summonFollowNear {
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
	if d > summonFollowNear {
		return n.aiStep(w, o, p, m.x, m.z, d-summonFollowNear*0.6)
	}
	if ai.moved {
		return []npcMoveMsg{n.aiStop(o, p)}
	}
	return nil
}
