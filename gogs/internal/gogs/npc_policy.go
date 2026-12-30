package gogs

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"time"
)

// npc_policy.go (2026-12-09): monster trigger policies, the skills a monster
// uses besides its normal attack.
//
// Original gs (PolicyDataManager::LoadTriggers / LoadPolicys from Lua,
// TriggerData::Load, ConvertTrigger / ConvertCondition / ConvertOperation,
// ai_trigger::policy):
//
//   - MONSTER_CONFIG common_strategy (@300, NPCTemplate trigger_policy) > 0
//     is a PolicyGroup id of config/script/policydata.lua: a list of
//     TriggerGroup ids of config/script/triggerdata.lua. (< 0 is a Lua
//     script of config/aiscript: mobscript.go.)
//   - A trigger: is_active (enabled at birth; start-combat and death
//     triggers always are), is_attack_valid (a battle trigger: only checked
//     in a fight, put back to is_active when the fight ends), Event
//     {type, p1, p2, p3} AND the CondParam conditions (CondLogic 0: any of
//     them, else all), Operation list {Param = {op, p1..p6}, Target = {t, x}}.
//     Types are the Lua number - 1 in gs; here the Lua numbers.
//   - Lists by the event: birth (1), death (2), start combat (3), end combat
//     (4), timer (11, every timer trigger is checked when a timer fires,
//     none stops the others), the rest every AI heartbeat (1 s), in a fight
//     all of them, out of it only the non-battle ones; a trigger whose
//     operation returns false (op 15 break) stops the list.
//   - hp_less / hp_more / distance conditions switch their trigger off
//     after it ran (IsAutoDisable) until the fight ends.
//   - policy::RefreshTimer every heartbeat: a timer (op 8 {id, beats,
//     count}) counts down, fires at 0 and starts again; count 0 = for ever,
//     else it goes after count fires. A timer made by a battle trigger goes
//     when the fight ends.
//   - op 1 skill {id, level}: SkillTask2 (run to the skill range = NpcCastRange
//     + bodies, then cast it like the normal attack). Target 0 = first of the
//     aggro list, 1 second, 2 random other, 3 most HP, 5 least HP, 6 self.
//   - Scene data (op 23 set, 24 add, event/condition 23 {key, cmp, value},
//     cmp -1 <, 1 >, -2 <=, 2 >=, else ==) is per world, common data
//     (50, 51, 24) for the line.
//
// Spawn controllers (16), monsters (17), mines (18), flee (10), disappear
// (21), shape (41), strong factor (44) and say (49) are shared with the Lua
// scripts (mobscript.go). The rest is logged once.

const (
	aiEvBirth = 1
	aiEvDeath = 2
	aiEvStart = 3
	aiEvEnd   = 4
	aiEvSkill = 5
	aiEvKill  = 6
	aiEvTimer = 11

	aiPolicyBeat   = time.Second
	npcTaskTimeout = 6 * time.Second
	npcTaskQueue   = 3 // AIPolicy::AddTask: more are dropped
	aiHelpMax      = 5 // NPCImpl::AskForHelp sends at most 5 aggro entries
)

type aiCond struct {
	typ int
	p   [3]float64
}

type aiOp struct {
	op  int
	p   [6]float64
	tgt int
}

type aiTrigger struct {
	id     int32
	active bool
	battle bool
	and    bool
	ev     aiCond
	conds  []aiCond
	ops    []aiOp
}

// aiPolicies is the policy data of the line.
type aiPolicies struct {
	trig  map[int32]*aiTrigger
	group map[int32][]int32
}

// loadAIPolicies reads triggerdata.lua and policydata.lua from dir
// (gs_data_root/script). Missing files leave the monsters without policies.
func loadAIPolicies(dir string) *aiPolicies {
	p := &aiPolicies{trig: map[int32]*aiTrigger{}, group: map[int32][]int32{}}
	read := func(name string) []luaAssign {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			log.Printf("gogs: monster policies: %v", err)
			return nil
		}
		as, err := parseLuaAssigns(b)
		if err != nil {
			log.Printf("gogs: monster policies: %s: %v", name, err)
		}
		return as
	}
	for _, a := range read("triggerdata.lua") {
		k, ok := a.key.(float64)
		t := luaTab(a.val)
		if a.name != "TriggerGroup" || !ok || t == nil {
			continue
		}
		if tr := aiTriggerOf(int32(k), t); tr != nil {
			p.trig[tr.id] = tr
		}
	}
	for _, a := range read("policydata.lua") {
		k, ok := a.key.(float64)
		t := luaTab(a.val)
		if a.name != "PolicyGroup" || !ok || t == nil {
			continue
		}
		var ids []int32
		for _, v := range t.seq() {
			ids = append(ids, int32(luaNum(v)))
		}
		p.group[int32(k)] = ids
	}
	log.Printf("gogs: monster policies: %d triggers, %d policies from %s", len(p.trig), len(p.group), dir)
	return p
}

// aiTriggerOf is CheckTrigger (trigger.lua) + LoadTriggers for one table.
func aiTriggerOf(id int32, t *luaTable) *aiTrigger {
	ev := luaTab(t.field("Event"))
	cp := luaTab(t.field("CondParam"))
	ops := luaTab(t.field("Operation"))
	if ev == nil || cp == nil || ops == nil || len(ev.seq()) != 4 {
		return nil
	}
	tr := &aiTrigger{id: id, active: luaNum(t.field("is_active")) != 0,
		battle: luaNum(t.field("is_attack_valid")) != 0, and: luaNum(t.field("CondLogic")) != 0}
	e := ev.seq()
	tr.ev = aiCond{typ: int(luaNum(e[0])), p: [3]float64{luaNum(e[1]), luaNum(e[2]), luaNum(e[3])}}
	if tr.ev.typ < 1 {
		return nil
	}
	for _, v := range cp.seq() {
		c := luaTab(v).seq()
		if len(c) != 4 {
			return nil
		}
		if ty := int(luaNum(c[0])); ty >= 1 {
			tr.conds = append(tr.conds, aiCond{typ: ty, p: [3]float64{luaNum(c[1]), luaNum(c[2]), luaNum(c[3])}})
		}
	}
	for _, v := range ops.seq() {
		o := luaTab(v)
		par, tg := luaTab(o.field("Param")).seq(), luaTab(o.field("Target")).seq()
		if len(par) != 7 || len(tg) != 2 {
			return nil
		}
		op := aiOp{op: int(luaNum(par[0])), tgt: int(luaNum(tg[0]))}
		for i := range op.p {
			op.p[i] = luaNum(par[i+1])
		}
		tr.ops = append(tr.ops, op)
	}
	return tr
}

// autoDisable: cond_hp_less / hp_more / distance / buff IsAutoDisable.
func (c aiCond) autoDisable() bool {
	switch c.typ {
	case 12, 13, 14, 15, 18, 19:
		return true
	}
	return false
}

// ---- per monster ----

type aiTrigState struct {
	t  *aiTrigger
	on bool
}

func (ts *aiTrigState) defaultOn() bool {
	return ts.t.active || ts.t.ev.typ == aiEvStart || ts.t.ev.typ == aiEvDeath
}

type aiTimer struct {
	id, left, period, count int32
	battle                  bool
}

// npcPolicy is ai_trigger::policy of one monster.
type npcPolicy struct {
	id         int32
	trigs      []*aiTrigState
	timers     []aiTimer
	next       time.Time
	searchList []int64 // op 47/48: SearchNearBy -> AddSearchListToAggroList
	searchType int32
}

const searchNearbyMax = 20 // AIPolicy::SearchNearBy cap (0x14)

// npcExt is what npc_ai.go and npc_policy.go keep for the line. Guarded by
// npcSystem.mu (aggroEv is atomic).
type npcExt struct {
	pol     *aiPolicies
	states  map[int64]*npcPolicy // NPC id -> policy (nil: none)
	wedding [2]string            // cruise.go: the names of the last pair
	scene   map[int32]map[int32]int32
	common  map[int32]int32
	casts   []npcCastReq // to skillhost (0x0B) at the next AI beat
	unknown map[int]bool // ops logged once

	skills    map[int32]npcSkillInfo // of the skills scripts learned, from skillhost
	lib       *scriptLib             // mobscript.go
	people    map[int64]npcAIPlayer  // the players of the line, the dead too
	immune    map[int64]time.Time    // fury.go: invulnerable by a buff until
	sceneVars map[int32][]int32      // commander.go
	aggroEv   atomic.Bool            // skillhost sends AddAggro events (0x87)

	// homeInfo is HomeInfo of the scripts (home.go; nil = no homes).
	homeInfo func(world, house int32) (statu, value int32, ok bool)
	// topLevel is GetLevelTop from the top list of the server (top_title.go).
	topLevel func(num int) (float64, bool)
	// serverOpenTime is Game::ServerOpenTime (common data 0 key 300000).
	serverOpenTime func() int64
}

type npcCastReq struct {
	npc, target  int64
	skill, level int32
}

func newNPCExt(pol *aiPolicies) *npcExt {
	return &npcExt{pol: pol, skills: map[int32]npcSkillInfo{}, states: map[int64]*npcPolicy{}, scene: map[int32]map[int32]int32{},
		common: map[int32]int32{}, unknown: map[int]bool{}}
}

// aiCtx is what an operation needs. players may be nil (outside the beat).
type aiCtx struct {
	w       *npcWorld
	o       *NPC
	players map[int64]npcAIPlayer
	now     time.Time
}

// polState returns the monster's policy, making it (and running its birth
// triggers) the first time. Caller holds n.mu.
func (n *npcSystem) polState(c *aiCtx) *npcPolicy {
	x := n.ext
	if x == nil || x.pol == nil || c.o.cb.raw == nil || len(c.o.cb.raw) < 304 {
		return nil
	}
	if st, ok := x.states[c.o.ID]; ok {
		return st
	}
	id := int32(le32(c.o.cb.raw, 300))
	ids := x.pol.group[id]
	if id <= 0 || len(ids) == 0 {
		x.states[c.o.ID] = nil
		return nil
	}
	st := &npcPolicy{id: id, next: c.now.Add(aiPolicyBeat)}
	for _, tid := range ids {
		if t := x.pol.trig[tid]; t != nil {
			ts := &aiTrigState{t: t}
			ts.on = ts.defaultOn()
			st.trigs = append(st.trigs, ts)
		}
	}
	x.states[c.o.ID] = st
	n.polFire(c, st, aiEvBirth)
	return st
}

func (n *npcSystem) inCombat(o *NPC) bool { return o.ai != nil && !o.ai.returning }

// polFire runs the triggers of one event list (policy::OnBirth,
// StartCombat, EndCombat, OnDeath; the timer list never stops).
func (n *npcSystem) polFire(c *aiCtx, st *npcPolicy, ev int) {
	for _, ts := range st.trigs {
		if !ts.on || ts.t.ev.typ != ev {
			continue
		}
		if !n.polTest(c, st, ts) && ev != aiEvTimer {
			return
		}
	}
}

// polTest is trigger::TestTrigger: false only when an operation said stop.
func (n *npcSystem) polTest(c *aiCtx, st *npcPolicy, ts *aiTrigState) bool {
	t := ts.t
	if !n.polCond(c, st, t.ev) {
		return true
	}
	if len(t.conds) > 0 {
		ok := t.and
		for _, cd := range t.conds {
			v := n.polCond(c, st, cd)
			if t.and && !v {
				ok = false
				break
			}
			if !t.and && v {
				ok = true
				break
			}
		}
		if !ok {
			return true
		}
	}
	res := true
	for _, op := range t.ops {
		if !n.polOp(c, st, ts, op) {
			res = false
			break
		}
	}
	auto := t.ev.autoDisable()
	for _, cd := range t.conds {
		auto = auto || cd.autoDisable()
	}
	if auto {
		ts.on = false
	}
	return res
}

func aiCompare(v int32, cmp, val float64) bool {
	w := int32(val)
	switch int(cmp) {
	case -1:
		return v < w
	case 1:
		return v > w
	case -2:
		return v <= w
	case 2:
		return v >= w
	}
	return v == w
}

func (n *npcSystem) polCond(c *aiCtx, st *npcPolicy, cd aiCond) bool {
	o := c.o
	switch cd.typ {
	case aiEvBirth, aiEvDeath, aiEvStart, aiEvEnd, aiEvKill:
		return true // checked from their own list
	case aiEvSkill:
		return false // OnSkillAttacked by a given skill: not sent by skillhost
	case aiEvTimer:
		for _, tm := range st.timers {
			if tm.id == int32(cd.p[0]) {
				return tm.left == 0
			}
		}
		return false
	case 12, 13: // hp_less / hp_more (ratio)
		if o.MaxHP <= 0 {
			return false
		}
		r := float64(o.cb.hp) / float64(o.MaxHP)
		if cd.typ == 12 {
			return r < cd.p[0]
		}
		return r > cd.p[0]
	case 14, 15: // distance_less / distance_more to the target
		if o.ai == nil || c.players == nil {
			return false
		}
		pl, ok := c.players[o.ai.target]
		if !ok {
			return false
		}
		d := float64(dist2D(o.X, o.Z, pl.x, pl.z))
		if cd.typ == 14 {
			return d < cd.p[0]
		}
		return d > cd.p[0]
	case 16: // random
		return n.rnd.Float64() < cd.p[0]
	case 23: // scene data {key, cmp, value}
		return aiCompare(n.ext.scene[o.World][int32(cd.p[0])], cd.p[1], cd.p[2])
	case 24: // common data
		return aiCompare(n.ext.common[int32(cd.p[0])], cd.p[1], cd.p[2])
	case 25: // hate list size between p1 and p2
		k := 0
		if o.ai != nil {
			k = len(o.ai.aggro)
		}
		return float64(k) >= cd.p[0] && float64(k) <= cd.p[1]
	}
	return false
}

// polTarget is ai_trigger::target_*::GetTarget. 0 = none.
func (n *npcSystem) polTarget(c *aiCtx, tgt int) int64 {
	o := c.o
	if tgt == 6 {
		return o.ID
	}
	if o.ai == nil || len(o.ai.aggro) == 0 {
		return 0
	}
	type ent struct {
		role int64
		rage int32
	}
	var es []ent
	for role, r := range o.ai.aggro {
		es = append(es, ent{role, r})
	}
	sort.Slice(es, func(i, j int) bool {
		if es[i].rage != es[j].rage {
			return es[i].rage > es[j].rage
		}
		return es[i].role < es[j].role
	})
	first := o.ai.target
	if _, ok := o.ai.aggro[first]; !ok {
		first = es[0].role
	}
	var rest []int64
	for _, e := range es {
		if e.role != first {
			rest = append(rest, e.role)
		}
	}
	switch tgt {
	case 1:
		if len(rest) > 0 {
			return rest[0]
		}
	case 2:
		if len(rest) > 0 {
			return rest[n.rnd.Intn(len(rest))]
		}
	case 3, 5:
		best, bestHP := int64(0), int32(0)
		for _, e := range es {
			pl, ok := c.players[e.role]
			if !ok {
				continue
			}
			if best == 0 || (tgt == 3 && pl.hp > bestHP) || (tgt == 5 && pl.hp < bestHP) {
				best, bestHP = e.role, pl.hp
			}
		}
		if best != 0 {
			return best
		}
	case 8, 9:
		return 0
	}
	return first
}

// polOp runs one operation; false stops the trigger list.
func (n *npcSystem) polOp(c *aiCtx, st *npcPolicy, ts *aiTrigState, op aiOp) bool {
	o, x := c.o, n.ext
	switch op.op {
	case 0: // attack: the normal attack goes on anyway
	case 1, 2: // skill (SkillTask2) / instant skill (CastInstantSkill)
		target := n.polTarget(c, op.tgt)
		if target == 0 {
			return true
		}
		lvl := int32(op.p[1])
		if lvl <= 0 {
			lvl = 1
		}
		if op.op == 1 && o.ai != nil && o.ai.task != nil && !o.ai.returning { // after the ones it has
			if len(o.ai.next) < npcTaskQueue {
				o.ai.next = append(o.ai.next, &npcSkillTask{skill: int32(op.p[0]), level: lvl, target: target})
			}
			return true
		}
		if target == o.ID || op.op == 2 || o.ai == nil {
			x.casts = append(x.casts, npcCastReq{npc: o.ID, target: target, skill: int32(op.p[0]), level: lvl})
			return true
		}
		o.ai.task = &npcSkillTask{skill: int32(op.p[0]), level: lvl, target: target, at: c.now}
	case 5: // exec_trigger
		for _, t2 := range st.trigs {
			if t2.t.id == int32(op.p[0]) {
				return n.polTest(c, st, t2)
			}
		}
		if t := x.pol.trig[int32(op.p[0])]; t != nil {
			return n.polTest(c, st, &aiTrigState{t: t, on: true})
		}
	case 6, 7: // enable / disable trigger
		for _, t2 := range st.trigs {
			if t2.t.id == int32(op.p[0]) {
				t2.on = op.op == 6
			}
		}
	case 8: // create_timer {id, beats, count}
		id, per, cnt := int32(op.p[0]), int32(op.p[1]), int32(op.p[2])
		if per <= 0 {
			per = 1
		}
		for i := range st.timers {
			if st.timers[i].id == id {
				st.timers[i].left, st.timers[i].period, st.timers[i].count = per, per, cnt
				return true
			}
		}
		st.timers = append(st.timers, aiTimer{id: id, left: per, period: per, count: cnt, battle: ts.t.battle})
	case 9: // remove_timer
		for i := range st.timers {
			if st.timers[i].id == int32(op.p[0]) {
				st.timers = append(st.timers[:i], st.timers[i+1:]...)
				break
			}
		}
	case 11: // reset_aggro
		if o.ai != nil {
			o.ai.aggro, o.ai.order, o.ai.target = map[int64]int32{}, nil, 0
		}
	case 15: // break
		return false
	case 23, 24: // set / add scene data
		if op.op == 23 {
			n.setScene(o.World, int32(op.p[0]), int32(op.p[1]))
		} else {
			n.addScene(o.World, int32(op.p[0]), int32(op.p[1]))
		}
	case 10: // flee
		if a, ok := n.actorInfo(n.polTarget(c, op.tgt)); ok && o.ai != nil {
			dx, dz := o.X-a.x, o.Z-a.z
			if d := dist2D(0, 0, dx, dz); d > 0.1 {
				o.ai.flee = &[2]float32{o.X + dx/d*10, o.Z + dz/d*10}
			}
		}
	case 16: // active_spawner {controller, on}
		n.activeSpawn(c.w, int32(op.p[0]), op.p[1] != 0)
	case 17: // create_minors {pack, map, x, y, z, range}
		n.scriptMob(c.w, o, int32(op.p[0]), int32(op.p[1]), [3]float32{float32(op.p[2]), float32(op.p[3]), float32(op.p[4])}, float32(op.p[5]))
	case 18: // create_mine {pack}
		n.createMines(c.w, srcOf(o), int32(op.p[0]))
	case 20: // switch_path {path, loop, run}
		n.setPath(c.w, o, int32(op.p[0]), int(op.p[1]), op.p[2] != 0)
	case 21: // disappear
		n.disappear(c.w, o)
		return false
	case 26: // send_event: scripts of the monsters around (nobody listens)
	case 32: // change_faction {bit 0..31}
		if f := int(op.p[0]); f >= 0 && f <= 31 {
			n.changeFaction(c.w, o, f+1)
		}
	case 39: // drop_item {droptable_id} via skillhost op 0x14
		tid := uint32(op.p[0])
		if tid == 0 {
			break
		}
		var owner int64
		if id := n.polTarget(c, op.tgt); id > 0 && !isNPCID(id) {
			owner = id
		}
		if owner == 0 {
			for _, id := range o.rageList() {
				if id > 0 && !isNPCID(id) {
					owner = id
					break
				}
			}
		}
		if owner == 0 {
			players := c.players
			if players == nil {
				players = x.people
			}
			var bestDist float32
			for id, pl := range players {
				if id <= 0 || isNPCID(id) || pl.dead || pl.world != o.World {
					continue
				}
				d := dist2D(o.X, o.Z, pl.x, pl.z)
				if owner == 0 || d < bestDist {
					owner, bestDist = id, d
				}
			}
		}
		if owner != 0 {
			npcID, world, px, py, pz := o.ID, o.World, o.X, o.Y, o.Z
			n.act(func(s *Server) {
				if s.combat == nil || !s.combat.link.up() {
					return
				}
				w := &skillW{}
				w.i64(npcID).i64(owner).i32(world).f32(px).f32(py).f32(pz).u8(1).u32(tid).u8(0)
				s.combat.link.send(0x14, w)
			})
		}
	case 41: // simple transform {template}
		n.simpleShape(o, int32(op.p[0]))
	case 44: // change_strong_factor {factor, ms}
		n.changeStrong(o, float32(op.p[0]), int32(op.p[1]))
	case 47: // search_nearby {type, radius}
		st.searchList = st.searchList[:0]
		typ, rng := int32(op.p[0]), float32(op.p[1])
		if rng > 0 && !o.cb.dead && c.w != nil {
			if typ == 0 {
				players := c.players
				if players == nil {
					players = x.people
				}
				for id, pl := range players {
					if len(st.searchList) >= searchNearbyMax {
						break
					}
					if id > 0 && !isNPCID(id) && !pl.dead && !pl.sneak && pl.world == o.World && n.fights(o, id) && dist2D(o.X, o.Z, pl.x, pl.z) <= rng {
						st.searchList = append(st.searchList, id)
					}
				}
				for _, t := range c.w.npcs {
					if len(st.searchList) >= searchNearbyMax {
						break
					}
					if t.ID != o.ID && t.sm == nil && !t.cb.dead && n.foes(o, t) && dist2D(o.X, o.Z, t.X, t.Z) <= rng {
						st.searchList = append(st.searchList, t.ID)
					}
				}
			} else {
				for _, t := range c.w.npcs {
					if len(st.searchList) >= searchNearbyMax {
						break
					}
					if t.ID != o.ID && !t.cb.dead && !n.foes(o, t) && dist2D(o.X, o.Z, t.X, t.Z) <= rng {
						st.searchList = append(st.searchList, t.ID)
					}
				}
			}
			if len(st.searchList) > 0 {
				st.searchType = typ
			}
		}
	case 48: // searchlist_to_aggrolist
		if st.searchType == 0 {
			for _, id := range st.searchList {
				n.addAggro(o, id, 1, c.now)
			}
		}
	case 49: // say {text id, type, distance}
		n.say(c.w, o, fmt.Sprintf("@%d", int32(op.p[0])), int32(op.p[1]), float32(op.p[2]))
	case 25: // ask_help {faction mask, range}
		n.askHelp(c.w, o, uint32(op.p[0]), float32(op.p[1]), c.now)
	case 50, 51: // set / add common data
		if op.op == 50 {
			x.common[int32(op.p[0])] = int32(op.p[1])
		} else {
			x.common[int32(op.p[0])] += int32(op.p[1])
		}
	default:
		if !x.unknown[op.op] {
			x.unknown[op.op] = true
			log.Printf("gogs: monster policy op %d (trigger %d) is not done in gogs yet", op.op, ts.t.id)
		}
	}
	return true
}

// polBeat is policy::OnHeartbeat (in a fight) / OnPeaceHeartbeat, once a
// second. Caller holds n.mu.
func (n *npcSystem) polBeat(c *aiCtx, st *npcPolicy) {
	if c.now.Before(st.next) {
		return
	}
	st.next = c.now.Add(aiPolicyBeat)
	fired, empty := false, false
	for i := range st.timers { // RefreshTimer
		tm := &st.timers[i]
		if tm.left == 0 {
			tm.left = tm.period
		}
		tm.left--
		if tm.left == 0 {
			fired = true
			if tm.count > 0 {
				tm.count--
				if tm.count == 0 {
					tm.count, empty = -1, true
				}
			}
		}
	}
	if fired {
		n.polFire(c, st, aiEvTimer)
	}
	if empty { // RemoveEmptyTimer
		keep := st.timers[:0]
		for _, tm := range st.timers {
			if tm.count >= 0 {
				keep = append(keep, tm)
			}
		}
		st.timers = keep
	}
	fight := n.inCombat(c.o)
	for _, ts := range st.trigs {
		switch ts.t.ev.typ {
		case aiEvBirth, aiEvDeath, aiEvStart, aiEvEnd, aiEvSkill, aiEvKill, aiEvTimer:
			continue
		}
		if !ts.on || (!fight && ts.t.battle) {
			continue
		}
		if !n.polTest(c, st, ts) {
			return
		}
	}
}

// polEndCombat: EndCombat triggers, then policy::Reset (battle triggers
// back to their start state, battle timers gone).
func (n *npcSystem) polEndCombat(c *aiCtx) {
	st := n.polState(c)
	if st == nil {
		return
	}
	n.polFire(c, st, aiEvEnd)
	for _, ts := range st.trigs {
		if ts.t.battle {
			ts.on = ts.defaultOn()
		}
	}
	keep := st.timers[:0]
	for _, tm := range st.timers {
		if !tm.battle {
			keep = append(keep, tm)
		}
	}
	st.timers = keep
}

// polDeath: death triggers, then the policy goes (a respawned monster is
// born again). Caller holds n.mu.
func (n *npcSystem) polDeath(w *npcWorld, o *NPC, killer int64) {
	if n.ext == nil {
		return
	}
	if st := n.ext.states[o.ID]; st != nil {
		n.polFire(&aiCtx{w: w, o: o, now: n.now()}, st, aiEvDeath)
	}
	delete(n.ext.states, o.ID)
	if n.script(w, o, n.now()) != nil {
		o.sc.clearTasks()
		n.scriptEvent(w, o, "OnEventDeath", luaID(killer))
	}
}

// npcLearn is NpcLearnSkill of a script's monster.
type npcLearn struct {
	npc    int64
	level  int32 // 0: only asks about them
	skills []int32
}

type npcSkillInfo struct {
	cd  int32 // ms
	rng float32
}

// onLearnedSkill is skillhost's answer (0x9C) to a learned skill.
func (n *npcSystem) onLearnedSkill(skill, cd int32, rng float32) {
	if n == nil || n.ext == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.ext.skills[skill] = npcSkillInfo{cd: cd, rng: rng}
}

// onPolicyCast is skillhost's answer to a policy skill (0x8A): ret 0 cast,
// -1 busy (try again), -2 too far (range), else refused.
func (n *npcSystem) onPolicyCast(id int64, skill, ret int32, rng float32) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	_, o := n.find(id)
	if o == nil || o.ai == nil || o.ai.task == nil || o.ai.task.skill != skill {
		return
	}
	t := o.ai.task
	switch ret {
	case -1:
		t.sent = false
	case -2:
		t.sent, t.rng = false, rng
	default:
		o.skillDone(t)
	}
	if ret == 0 && o.sc != nil && !o.sc.dead {
		w, _ := n.find(id)
		n.scriptEvent(w, o, "OnCastSkillStart", skill)
	}
}

// skillDone ends a skill task. ~SkillTask2 tells the script OnCastSkillEnd
// also when the skill was refused or its target got away: the scripts choose
// the next skill there.
func (o *NPC) skillDone(t *npcSkillTask) {
	o.ai.task = nil
	if l := o.ai.next; len(l) > 0 {
		o.ai.task, o.ai.next = l[0], l[1:]
	}
	if o.sc != nil {
		o.sc.ended = t.skill
	}
}

// askHelp is NPCImpl::AskForHelp: monsters around (range) whose
// monster_faction_can_help (@256) shares a bit with mask (0: the asker's
// monster_faction_ask_help @252) and that do not fight yet take the
// asker's aggro (at most 5, NPCAI::AggroHelp). Caller holds n.mu.
func (n *npcSystem) askHelp(w *npcWorld, o *NPC, mask uint32, rng float32, now time.Time) {
	if w == nil || o.ai == nil || len(o.cb.raw) < 260 {
		return
	}
	if mask == 0 {
		mask = le32(o.cb.raw, 252)
	}
	if mask == 0 || rng <= 0 {
		return
	}
	type ent struct {
		role int64
		rage int32
	}
	var es []ent
	for role, r := range o.ai.aggro {
		es = append(es, ent{role, r})
	}
	sort.Slice(es, func(i, j int) bool { return es[i].rage > es[j].rage })
	if len(es) > aiHelpMax {
		es = es[:aiHelpMax]
	}
	if len(es) == 0 {
		return
	}
	for _, o2 := range w.npcs {
		if o2 == o || o2.cb.dead || o2.ai != nil || len(o2.cb.raw) < 260 || le32(o2.cb.raw, 256)&mask == 0 {
			continue
		}
		if dist2D(o.X, o.Z, o2.X, o2.Z) > rng {
			continue
		}
		for _, e := range es {
			n.addAggro(o2, e.role, e.rage, now)
		}
	}
}
