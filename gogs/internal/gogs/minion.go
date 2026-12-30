package gogs

import (
	"log"
	"math"
	"time"

	"samnet/internal/gamedata"
)

// minion.go (2026-12-22): monsters and mines called by monsters, scripts and
// mines, and what the death of a monster sets off.
//
// Original gs (ObjectInterface::CreateMobs / CreateMinors / CreateMines,
// SummonManager, NPCImpl::OnDeath):
//
//   - A SUMMON_MONSTER_NPC_PACK_CONFIG (summon.go has the fields) makes num
//     monsters at the caller or around a given place, on the caller's side,
//     for exist_time seconds (0: until they are killed). A category holds
//     max_count of them per caller, a new one takes the oldest one's place.
//     follow_attack: they fight whom the caller fights. They do not come back
//     when killed; when the caller is born again the old ones go.
//   - A SUMMON_MINE_PACK_CONFIG leaves mines within summon_range for
//     exist_time seconds.
//   - MONSTER_CONFIG modify_scene_param_when_dead [4] {id, delta},
//     summon_monster_when_dead [4], summon_mine_when_dead [4]: this is how
//     most instances count their progress.

// minionSrc is who calls.
type minionSrc struct {
	id      int64 // 0: a mine
	x, y, z float32
	dir     uint8
	level   uint8
	faction uint32
	ai      *npcAI
	owner   int64 // exclusive.go
	caller  int64 // questunit.go, leaguemine.go: the player who called it
	team    int64 // his team and guild
	league  int64
	noLimit bool // ObjectInterface::CreateMobs does not call SummonManager::TestSummonUnit
}

func srcOf(o *NPC) minionSrc {
	return minionSrc{id: o.ID, x: o.X, y: o.Y, z: o.Z, dir: o.Dir, level: o.Level, faction: o.Faction, ai: o.ai, owner: o.owner}
}

// terrainPos is World::GetTerrainPos: a random place within r metres on about
// the same height, else the place itself.
func (n *npcSystem) terrainPos(w *npcWorld, x, y, z, r float32) (float32, float32) {
	if r <= 0 {
		return x, z
	}
	for i := 0; i < 5; i++ {
		px, pz := n.near(x, z, r)
		if h, ok := w.terrain.HeightAt(px, pz); ok && math.Abs(float64(h-y)) < 5 {
			return px, pz
		}
	}
	return x, z
}

// near is a random place within r metres.
func (n *npcSystem) near(x, z, r float32) (float32, float32) {
	if r <= 0 {
		return x, z
	}
	a, d := n.rnd.Float64()*2*math.Pi, float64(r)*math.Sqrt(n.rnd.Float64())
	return x + float32(d*math.Cos(a)), z + float32(d*math.Sin(a))
}

// createMinions makes the monsters of a summon pack; at: the place given by
// the caller (nil: its own), rng metres around it. Caller holds n.mu.
func (n *npcSystem) createMinions(w *npcWorld, src minionSrc, pack int32, at *[3]float32, rng float32) []*NPC {
	cfg, ok := n.summonCfg(uint32(pack))
	if !ok {
		log.Printf("gogs: world %d: summon pack %d unknown", w.tid, pack)
		return nil
	}
	maxCat := n.summonMax(cfg.category)
	now := n.now()
	var out []*NPC
	for i := int32(0); i < cfg.num; i++ {
		tid := n.monsterFromPack(cfg.pack)
		if tid == 0 {
			continue
		}
		t, raw := n.instMob(w, tid, n.tmpl(tid, false), nil)
		if !t.ok {
			continue
		}
		boss := cfg.kind == summonLeagueBoss && src.league != 0
		if (boss || src.caller != 0 && cfg.levelMode != 0) && w.inst == nil {
			t, raw = n.bossLevel(tid, t, src.level) // leaguemine.go
		}
		if src.id != 0 && maxCat > 0 && !src.noLimit { // SummonManager::TestSummonUnit (CreateMinors only)
			var oldest *NPC
			cnt := 0
			for _, m := range w.npcs {
				if m.leader != src.id || m.cb.dead || m.category != cfg.category {
					continue
				}
				if cnt++; oldest == nil || m.born.Before(oldest.born) {
					oldest = m
				}
			}
			if cnt >= maxCat {
				n.removeLocked(w, oldest)
			}
		}
		x, y, z := src.x, src.y, src.z
		if at != nil {
			x, z = n.near(at[0], at[2], rng)
			y = at[1]
		} else if cfg.rngType != 0 {
			x, z = n.near(x, z, cfg.rng)
		} else {
			x, z = n.terrainPos(w, src.x, src.y, src.z, cfg.rng)
		}
		onTerrain := false
		if x != src.x || z != src.z {
			// World::GetValidPos takes no height from the caller, only the ground
			// there (policy139.lua gives none: 0, four metres under the floor). A
			// place well above the terrain is a floor that gogs does not know.
			if h, ok := w.terrain.HeightAt(x, z); ok && (math.Abs(float64(h-y)) < 5 || at != nil && y < h) {
				y, onTerrain = h, true
			}
		}
		dir := src.dir
		if cfg.dirType == 0 {
			dir = uint8(n.rnd.Intn(256))
		}
		w.index = w.index%(summonIndexBase-1) + 1
		o := &NPC{ID: npcID(w.tid, w.index), TID: tid, World: w.tid, X: x, Y: y, Z: z, Dir: dir,
			Seed: uint16(n.rnd.Intn(1 << 16)), Level: t.level, Faction: t.faction, MaxHP: w.mobHP(t.hp),
			Strong: t.strongMin + (t.strongMax-t.strongMin)*n.rnd.Float32(),
			owner:  src.owner, leader: src.id, pack: pack, category: cfg.category, born: now}
		if src.faction != 0 {
			o.Faction = src.faction
		}
		if (cfg.levelMode == 1 || cfg.levelMode == 2) && src.level > 0 {
			o.Level = src.level
		}
		n.initMover(o, t, onTerrain, 0)
		o.cb = n.spawnInfo(nil, gamedata.NPCGen{TID: tid}, t, w.index)
		if _, o.cb.raw = n.instMob(w, tid, t, o.cb.raw); src.caller != 0 && raw != nil {
			o.cb.raw = raw
		}
		o.cb.hp = o.MaxHP
		o.noHit = !n.hittable(o)
		if cfg.exist > 0 {
			o.until = now.Add(time.Duration(cfg.exist) * time.Second)
		}
		if src.caller != 0 {
			o.call = src.called(cfg) // questunit.go
		}
		n.place(w, o)
		if boss {
			o.Level = t.level
			n.act(func(s *Server) { s.bossStatus(o, true) })
		}
		if cfg.followAttack && src.ai != nil {
			for role, rage := range src.ai.aggro {
				n.addAggro(o, role, max(rage, 1), now)
			}
		}
		out = append(out, o)
	}
	return out
}

// minionsGone: the caller is born again, its old monsters go.
func (n *npcSystem) minionsGone(leader int64) {
	w, _ := n.find(leader)
	if w == nil {
		return
	}
	var list []*NPC
	for _, o := range w.npcs {
		if o.leader == leader {
			list = append(list, o)
		}
	}
	for _, o := range list {
		n.removeLocked(w, o)
	}
}

// createMines is ObjectInterface::CreateMines. Caller holds n.mu.
func (n *npcSystem) createMines(w *npcWorld, src minionSrc, pack int32) {
	if n.elems == nil {
		return
	}
	r, err := n.elems.GetByName("SUMMON_MINE_PACK_CONFIG", uint32(pack))
	if err != nil || len(r.Raw) < 24 {
		log.Printf("gogs: world %d: mine pack %d unknown", w.tid, pack)
		return
	}
	mp, err := n.elems.GetByName("MINE_PACK_CONFIG", le32(r.Raw, 8))
	if err != nil || len(mp.Raw) < 76 {
		return
	}
	num, exist, rng := int32(le32(r.Raw, 12)), int32(le32(r.Raw, 16)), math.Float32frombits(le32(r.Raw, 20))
	for ; num > 0; num-- {
		tid := pickMine(mp.Raw, n.rnd.Float32)
		if tid == 0 {
			continue
		}
		px, pz := n.near(src.x, src.z, rng)
		py := src.y
		if h, ok := w.terrain.HeightAt(px, pz); ok && math.Abs(float64(h-py)) < 5 {
			py = h
		}
		m := &matter{world: w.tid, x: px, y: py, z: pz, dir: src.dir}
		n.act(func(s *Server) {
			t := s.mineTmpl(tid)
			if !t.ok {
				return
			}
			m.mine = &mineObj{tid: tid, t: t, born: n.now()}
			s.addMine(m)
			if exist > 0 {
				time.AfterFunc(time.Duration(exist)*time.Second, func() { s.mineGone(m) })
			}
		})
	}
}

// deathDeeds is the end of NPCImpl::OnDeath: scene data, monsters, mines.
func (n *npcSystem) deathDeeds(w *npcWorld, o *NPC) {
	raw := o.cb.raw
	if w == nil || n.ext == nil || len(raw) < 464 || o.sm != nil {
		return
	}
	for i := 0; i < 4; i++ {
		if id := int32(le32(raw, 400+8*i)); id != 0 {
			n.addScene(w.tid, id, int32(le32(raw, 404+8*i)))
		}
	}
	src := srcOf(o)
	src.noLimit = true
	for i := 0; i < 4; i++ {
		if id := int32(le32(raw, 432+4*i)); id > 0 {
			n.createMinions(w, src, id, nil, 0)
		}
	}
	for i := 0; i < 4; i++ {
		if id := int32(le32(raw, 448+4*i)); id > 0 {
			n.createMines(w, src, id)
		}
	}
}

// setScene is World::SetSceneData; the quests in skillhost hear of it.
// Caller holds n.mu and calls npcFlush.
func (n *npcSystem) setScene(world, id, v int32) {
	m := n.sceneOf(world)
	if old, ok := m[id]; id <= 0 || id > 1000000 || ok && old == v {
		return
	}
	m[id] = v
	n.act(func(s *Server) {
		if s.combat != nil && s.combat.link.up() {
			s.combat.link.send(0x1D, (&skillW{}).i32(world).i32(id).i32(v))
		}
	})
}

// addScene is World::ModifySceneData.
func (n *npcSystem) addScene(world, id, d int32) { n.setScene(world, id, n.sceneOf(world)[id]+d) }

// sceneOf is the scene data of a world. Caller holds n.mu.
func (n *npcSystem) sceneOf(world int32) map[int32]int32 {
	m := n.ext.scene[world]
	if m == nil {
		m = map[int32]int32{}
		n.ext.scene[world] = m
	}
	return m
}
