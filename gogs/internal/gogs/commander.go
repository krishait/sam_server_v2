package gogs

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// commander.go (2026-12-22): what an instance tells its scripts and players.
//
// Original gs: DYNAMIC_INSTANCE_CONFIG @0x58 names a monster of the map, the
// commander; its script gets OnInstancePlayerOper(player, 1 in / 0 out) and
// OnInstanceDeath(killer, master of the killer, victim) (messages 0x6d..0x6f).
// OnInstanceSkill (0x70) is empty in every script and not sent.
//
// config/scenevar.conf lists the scene data of a map the client shows (the
// waves left, a tower's floor): InstanceWorldImpl::HeartbeatSendVar sends
// scene_var_update (221) when one changes and every 5 s.

const sceneResend = 5 * time.Second

// loadSceneVars reads scenevar.conf: map tid, then the ids.
func loadSceneVars(file string) map[int32][]int32 {
	out := map[int32][]int32{}
	f, err := os.Open(file)
	if err != nil {
		return out
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		var ids []int32
		for _, w := range strings.Fields(sc.Text()) {
			v, err := strconv.Atoi(w)
			if err != nil {
				break
			}
			ids = append(ids, int32(v))
		}
		if len(ids) > 1 {
			out[ids[0]] = ids[1:]
		}
	}
	return out
}

// commanderOf finds the commander of an instance copy. Caller holds n.mu.
func (n *npcSystem) commanderOf(w *npcWorld) *NPC {
	if w == nil || w.inst == nil || w.inst.commander == 0 {
		return nil
	}
	for _, o := range w.npcs {
		if o.TID == uint32(w.inst.commander) && !o.cb.dead {
			return o
		}
	}
	return nil
}

// instDeathEvent: a monster died in an instance. Caller holds n.mu.
func (n *npcSystem) instDeathEvent(w *npcWorld, killer, victim int64) {
	o := n.commanderOf(w)
	if o == nil || o.ID == victim {
		return
	}
	master := int64(0)
	if _, k := n.find(killer); k != nil && k.sm != nil {
		master = k.sm.master
	}
	n.scriptEvent(w, o, "OnInstanceDeath", luaID(killer), luaID(master), luaID(victim))
}

// instPlayerEvent: a player came in (1) or left (0), or died (killer != 0).
func (s *Server) instPlayerEvent(world int32, role int64, oper int, killer int64) {
	n := s.npcs
	if n == nil {
		return
	}
	people := s.aiPeople()
	n.mu.Lock()
	if n.ext != nil {
		n.ext.people = people
	}
	if w := n.worlds[world]; w != nil {
		if killer != 0 {
			n.instDeathEvent(w, killer, role)
		} else if o := n.commanderOf(w); o != nil {
			n.scriptEvent(w, o, "OnInstancePlayerOper", luaID(role), oper)
		}
	}
	n.mu.Unlock()
	s.npcFlush()
}

// sceneBeat sends the scene data the clients show.
func (s *Server) sceneBeat() {
	n := s.npcs
	if n.ext == nil || len(n.ext.sceneVars) == 0 {
		return
	}
	now := time.Now()
	players := map[int32][]int64{}
	for _, v := range s.world.Players() {
		players[v.WorldTid] = append(players[v.WorldTid], v.RoleID)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for tid, roles := range players {
		w := n.worlds[tid]
		if w == nil || w.inst == nil {
			continue
		}
		ids := n.ext.sceneVars[w.mapTid()]
		if len(ids) == 0 {
			continue
		}
		changed := now.Sub(w.varsAt) >= sceneResend
		if w.varsSent == nil {
			w.varsSent = map[int32]int32{}
		}
		items := make([]any, 0, len(ids))
		for _, id := range ids {
			v := n.ext.scene[tid][id]
			if w.varsSent[id] != v {
				w.varsSent[id], changed = v, true
			}
			items = append(items, map[string]any{"key": id, "value": v})
		}
		if !changed {
			continue
		}
		w.varsAt = now
		n.act(func(s *Server) {
			for _, role := range roles {
				if p := s.world.Get(role); p != nil && s.world.isReady(p) {
					s.sendCmd(p, "scene_var_update", map[string]any{"num": len(items), "items": items})
				}
			}
		})
	}
}
