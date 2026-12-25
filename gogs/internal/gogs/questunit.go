package gogs

import "log"

// questunit.go (2026-12-25): companions and monsters called by quests, and who
// may fight a monster that a player called.
//
// Original gs (TaskInterface::SummonUnit, UnsummonUnits, NPCImpl::IsShareOwner,
// PuppetPolicy::OnHeartbeat):
//
//   - A quest makes the units of a SUMMON_MONSTER_NPC_PACK_CONFIG when it is
//     taken, rewarded or failed (operation 15, 21 quests in tasks.bytes): at a
//     given place of a given map (nothing when the player is on another one) or
//     around him. It keeps their ids; a quest with ClearSummonedUnitsOnEnd
//     takes them away when it ends or is given up.
//   - follow_on_summon: a companion that goes with the player (quests 272, 2177,
//     2178). The others are monsters of their own faction that only know who
//     called them (bosses 888-892, 1202, 1755, the bosses of the guild
//     1649-1651, the living bombs of 527-534 and 1140-1142).
//   - link_pk_mode_to_master: the unit has the side of the player (only packs of
//     skills, summon.go).
//   - exclusive_mode 1: only the team the player was in may hit it and is hit by
//     it, 2: only the player, 3: only his guild, 0: everybody. Everybody sees
//     it, with the name of the owner over it (npc_info).
//   - level_mode 1, 2: it has the level of the player.
//   - unsummon_on_logout: it goes when the player leaves the map.
//
// Not done, because no quest of the data has it: the target "the companion
// reaches a place" (finish method 6), "the summoned monster is alive" (21), the
// end of a quest with the death of the unit, mines called by a quest template.

// npcCall is who called a monster (NPC.call). Never changed once made.
type npcCall struct {
	role   int64
	mode   int32 // exclusive_mode
	team   int64 // mode 1: his team at that time
	league int64 // mode 3: his guild
	leave  bool  // unsummon_on_logout
}

const summonForTeam = 1

func (src *minionSrc) called(cfg summonCfg) *npcCall {
	c := &npcCall{role: src.caller, mode: cfg.kind, leave: cfg.logout}
	switch cfg.kind {
	case summonForTeam:
		c.team = src.team
	case summonLeagueBoss:
		c.league = src.league
	}
	return c
}

// shares is NPCImpl::IsShareOwner: the player (or the master of the summon) id
// has to do with the monster. Caller holds n.mu.
func (n *npcSystem) shares(o *NPC, id int64) bool {
	c := o.call
	if c == nil || c.mode == 0 {
		return true
	}
	if isNPCID(id) {
		_, t := n.find(id)
		if t == nil || t.sm == nil {
			return true
		}
		id = t.sm.master
	}
	if id == c.role {
		return true
	}
	if n.ext == nil {
		return false
	}
	p := n.ext.people[id]
	switch c.mode {
	case summonForTeam:
		return c.team != 0 && p.team == c.team
	case summonLeagueBoss:
		return c.league != 0 && p.league == c.league
	}
	return false
}

// questKilled tells the quests that a player died (OnTaskPlayerKilled) and that
// another one killed him: OnTaskKillPlayer for every event region the killer is
// in (PlayerImpl::MessageHandler, PlayerEventRegion::GetRegionIDs). 19 quests
// want that; the region 132 of quest 1266 is on no map.
func (s *Server) questKilled(p *Player, killer int64) {
	s.growTasks(p, []growTask{{name: "_Z18OnTaskPlayerKilledP13TaskInterface"}})
	n := s.npcs
	if n == nil {
		return
	}
	if isNPCID(killer) {
		n.mu.Lock()
		if _, o := n.find(killer); o != nil && o.sm != nil {
			killer = o.sm.master
		}
		n.mu.Unlock()
	}
	k := s.world.Get(killer)
	if k == nil || k == p {
		return
	}
	v := s.world.snap(k)
	at := npcAIPlayer{x: v.X, y: v.Y, z: v.Z}
	var l []growTask
	n.mu.Lock()
	if w := n.worlds[v.WorldTid]; w != nil {
		for _, r := range w.regions {
			in := r.inside[killer]
			if !r.g.deeds() { // regionTick leaves these alone
				in = r.g.holds(at)
			}
			if r.on && r.g.event && in {
				l = append(l, growTask{name: "_Z16OnTaskKillPlayerP13TaskInterfacejj", a: uint32(r.g.id)})
			}
		}
	}
	n.mu.Unlock()
	s.growTasks(k, l)
}

// callerGone: the one it came with is no longer on the map. Caller holds n.mu.
func (n *npcSystem) callerGone(o *NPC) bool {
	if o.call == nil || !o.call.leave || n.ext == nil {
		return false
	}
	p, ok := n.ext.people[o.call.role]
	return !ok || p.world != o.World
}

// questSummon is TaskInterface::SummonUnit; at: the place, rng metres around it
// (nil: around the player), unit: the name of this call for questUnsummon.
func (s *Server) questSummon(p *Player, pack uint32, at *[3]float32, rng float32, unit int64) {
	n := s.npcs
	if n == nil {
		return
	}
	v := s.world.snap(p)
	src := minionSrc{id: v.RoleID, x: v.X, y: v.Y, z: v.Z, dir: v.Dir, level: v.Level, caller: v.RoleID, team: s.teamOf(v.RoleID)}
	if p.info != nil {
		src.league = p.info.LeagueId
	}
	n.mu.Lock()
	cfg, ok := n.summonCfg(pack)
	if !ok || n.ext == nil {
		n.mu.Unlock()
		log.Printf("gogs: role %d quest summon pack %d unknown", v.RoleID, pack)
		return
	}
	w := n.world(v.WorldTid)
	var made []*NPC
	if cfg.follow || cfg.linkPK {
		if at == nil || !cfg.specificPos {
			at, rng = nil, 0
		}
		made = n.summonUnits(w, v, cfg, at, rng)
	} else {
		if !cfg.specificPos {
			at = nil
		}
		made = n.createMinions(w, src, int32(pack), at, rng)
	}
	for _, o := range made {
		o.unit = unit
	}
	n.mu.Unlock()
	log.Printf("gogs: role %d quest summon pack %d: %d units on map %d", v.RoleID, pack, len(made), s.mapTid(v.WorldTid))
	s.count("task.summon")
	s.npcFlush()
	s.syncNPCs(p)
}

// questUnsummon is TaskInterface::UnsummonUnits: the units of these calls go.
func (s *Server) questUnsummon(units []int64) {
	n := s.npcs
	if n == nil {
		return
	}
	want := map[int64]bool{}
	for _, u := range units {
		want[u] = u != 0
	}
	n.mu.Lock()
	for _, w := range n.worlds {
		for _, o := range w.npcs {
			if want[o.unit] {
				n.removeLocked(w, o)
			}
		}
	}
	n.mu.Unlock()
	s.npcFlush()
}
