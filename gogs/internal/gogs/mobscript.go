package gogs

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"
)

// mobscript.go (2026-12-22): the Lua scripts of monsters and bosses
// (config/aiscript/policy<N>.lua), the same files the C++ gs runs.
//
// Original gs (AIScriptPolicy, AutoScript): a monster whose MONSTER_CONFIG
// common_strategy (@300) is -N has its own Lua state with base_policy.lua and
// aiscript/policy<N>.lua. base_policy.lua makes AIOBJ, whose methods call the
// C functions _AIOBJ_*, keeps the timers and runs Main (peace) and Battle (in
// a fight) as coroutines. gs calls Init(policy) at birth, CombatHeartbeat or
// Heartbeat once a second and OnEvent*(...) when something happens. The state
// lives through death and respawn (OnEventReborn); a monster of a new batch
// gets a new one. A script does not replace the normal attack, it adds to it.
//
// Ids go to the scripts as decimal strings ("0": nobody), as in gs, whose
// Lua numbers would lose digits.
//
// CastSkill, AddMoveTask, KeepSilence and Flee are tasks (AIPolicy::AddTask):
// one at a time, up to 4 wait, a new one takes the place of a waiting one of
// its kind.
//
// Not here: the shadow fighters' own calls (portrait skills, moves while
// casting), houses, league calls, OnSkillAttacked, OnTriggerQte.
//
// A script that runs longer than scriptMaxRun in one call is switched off for
// that monster.

const (
	scriptBeat      = time.Second
	scriptMaxRun    = 2 * time.Second
	scriptSkillWait = 3 * time.Second
	scriptTaskMax   = 4
	scriptMoveMax   = 120 * time.Second // NPCPatrolSession: 0x78 beats
	scriptFar       = 40                // TargetFar / TargetNear
)

const (
	taskSkill = iota
	taskMove
	taskSilence
)

type mobTask struct {
	kind    int
	skill   npcSkillTask
	x, y, z float32
	until   time.Time
	wait    time.Duration
}

// mobScript is the AIScriptPolicy of one monster. Guarded by npcSystem.mu.
type mobScript struct {
	id     int32
	L      *lua.LState
	cancel context.CancelFunc
	lib    *scriptLib
	n      *npcSystem
	w      *npcWorld
	o      *NPC
	now    time.Time
	next   time.Time
	task   *mobTask // being done: move or silence (a skill is NPC.ai.task)
	queue  []*mobTask
	begun  bool // had its first beat
	fight  bool
	dead   bool
	ended  int32     // skill whose OnCastSkillEnd comes with the next beat
	learn  []int32   // skills it learned (LearnSkillToTemplateLevel)
	taught bool      // skillhost knows them
	dance  *mobDance // mobdance.go
	asked  time.Time // Battle waits for their cooldowns since then
}

// scriptLib has the compiled scripts of the line.
type scriptLib struct {
	root   string // the config folder
	line   int32
	protos map[string]*lua.FunctionProto
	bad    map[string]bool // logged
	none   map[int32]bool  // policies without a file
	msgs   []scriptMsg     // SendScriptEvent, handed over at the end of the beat
}

type scriptMsg struct {
	from, to int64
	p1, p2   lua.LValue
}

func newScriptLib(root string, line int32) *scriptLib {
	return &scriptLib{root: root, line: line, protos: map[string]*lua.FunctionProto{}, bad: map[string]bool{}, none: map[int32]bool{}}
}

func (l *scriptLib) proto(name string) (*lua.FunctionProto, error) {
	if p := l.protos[name]; p != nil {
		return p, nil
	}
	b, err := os.ReadFile(filepath.Join(l.root, filepath.FromSlash(name)))
	if err != nil {
		return nil, err
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	chunk, err := parse.Parse(bytes.NewReader(b), name)
	if err != nil {
		return nil, err
	}
	p, err := lua.Compile(chunk, name)
	if err != nil {
		return nil, err
	}
	l.protos[name] = p
	return p, nil
}

// complain logs an error of a script once. base_policy.lua calls every handler,
// also those a script does not have (gs has the same errors in its log).
func (l *scriptLib) complain(id int32, what string) {
	if strings.Contains(what, "base_policy.lua") && strings.Contains(what, "attempt to call a non-function object") {
		return
	}
	if i := strings.Index(what, "\nstack traceback"); i > 0 {
		what = what[:i]
	}
	k := fmt.Sprint(id, what)
	if l.bad[k] {
		return
	}
	l.bad[k] = true
	log.Printf("gogs: monster script %d: %s", id, what)
}

// script returns the monster's script, making it the first time. Caller
// holds n.mu.
func (n *npcSystem) script(w *npcWorld, o *NPC, now time.Time) *mobScript {
	if o.sc != nil {
		if o.sc.dead {
			return nil
		}
		return o.sc
	}
	if n.ext == nil || n.ext.lib == nil || len(o.cb.raw) < 304 || o.cb.dead || o.sm != nil {
		return nil
	}
	id := -int32(le32(o.cb.raw, 300))
	lib := n.ext.lib
	if id <= 0 || lib.none[id] {
		return nil
	}
	name := fmt.Sprintf("aiscript/policy%d.lua", id)
	if _, err := lib.proto(name); err != nil {
		lib.none[id] = true
		if !os.IsNotExist(err) {
			lib.complain(id, err.Error())
		}
		return nil
	}
	sc := &mobScript{id: id, lib: lib, n: n, w: w, o: o, now: now, next: now}
	o.sc = sc
	L := lua.NewState(lua.Options{CallStackSize: 64, RegistrySize: 512, RegistryMaxSize: 65536, RegistryGrowStep: 512,
		SkipOpenLibs: true, MinimizeStackMemory: true})
	sc.L = L
	ctx, cancel := context.WithCancel(context.Background())
	sc.cancel = cancel
	L.SetContext(ctx)
	for _, lb := range []struct {
		name string
		f    lua.LGFunction
	}{{lua.BaseLibName, lua.OpenBase}, {lua.TabLibName, lua.OpenTable}, {lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath}, {lua.OsLibName, lua.OpenOs}, {lua.CoroutineLibName, lua.OpenCoroutine}} {
		L.Push(L.NewFunction(lb.f))
		L.Push(lua.LString(lb.name))
		L.Call(1, 0)
	}
	sc.env()
	for _, f := range []string{"base_policy.lua", name} {
		if !sc.runFile(f) {
			sc.dead = true
			return nil
		}
	}
	ud := L.NewUserData()
	ud.Value = sc
	sc.call("Init", ud)
	if sc.dead {
		return nil
	}
	return sc
}

func (sc *mobScript) runFile(name string) bool {
	p, err := sc.lib.proto(name)
	if err == nil {
		err = sc.guard(func() error {
			sc.L.Push(sc.L.NewFunctionFromProto(p))
			return sc.L.PCall(0, 0, nil)
		})
	}
	if err != nil {
		sc.lib.complain(sc.id, err.Error())
	}
	return err == nil
}

// guard runs f with a watch on its time.
func (sc *mobScript) guard(f func() error) error {
	t := time.AfterFunc(scriptMaxRun, sc.cancel)
	err := f()
	if !t.Stop() {
		sc.dead = true
		return fmt.Errorf("runs too long, switched off (%v)", err)
	}
	return err
}

// call runs a global function of the script; a missing one is skipped.
func (sc *mobScript) call(name string, args ...lua.LValue) {
	if sc.dead {
		return
	}
	f, ok := sc.L.GetGlobal(name).(*lua.LFunction)
	if !ok {
		return
	}
	err := sc.guard(func() error { return sc.L.CallByParam(lua.P{Fn: f, NRet: 0, Protect: true}, args...) })
	if err != nil {
		sc.lib.complain(sc.id, name+": "+err.Error())
	}
}

func luaID(id int64) lua.LValue { return lua.LString(strconv.FormatInt(id, 10)) }

func scriptArg(v any) lua.LValue {
	switch t := v.(type) {
	case lua.LValue:
		return t
	case int64:
		return lua.LNumber(t)
	case int32:
		return lua.LNumber(t)
	case int:
		return lua.LNumber(t)
	}
	return lua.LNil
}

// scriptEvent calls an OnEvent* function of the monster's script, if it has
// one. Caller holds n.mu.
func (n *npcSystem) scriptEvent(w *npcWorld, o *NPC, name string, args ...any) {
	sc := n.script(w, o, n.now())
	if sc == nil {
		return
	}
	vals := make([]lua.LValue, len(args))
	for i, a := range args {
		vals[i] = scriptArg(a)
	}
	sc.now = n.now()
	sc.call(name, vals...)
}

// scriptReborn hands the script over to the respawned monster.
func (n *npcSystem) scriptReborn(w *npcWorld, old, o *NPC) {
	if old.sc == nil || old.sc.dead {
		return
	}
	sc := old.sc
	old.sc = nil
	o.sc, sc.o, sc.w, sc.fight, sc.next = sc, o, w, false, n.now()
	sc.clearTasks()
	n.scriptEvent(w, o, "OnEventReborn")
}

// waitSkills: Battle reads the cooldowns of the learned skills once, so the
// first fight waits a moment for skillhost to tell them.
func (sc *mobScript) waitSkills(now time.Time) bool {
	for _, id := range sc.learn {
		if _, ok := sc.n.ext.skills[id]; ok {
			continue
		}
		if sc.asked.IsZero() {
			sc.asked = now
		}
		return now.Sub(sc.asked) < scriptSkillWait
	}
	return false
}

// scriptBeat is AIScriptPolicy::OnHeartbeat for one AI beat. Caller holds n.mu.
func (n *npcSystem) scriptBeat(c *aiCtx, sc *mobScript) {
	sc.now, sc.w, sc.o = c.now, c.w, c.o
	fight := n.inCombat(c.o)
	if !sc.begun {
		// Main comes first even when a player stood where the monster appeared
		// and the fight is on already: Battle uses what Main prepared.
		if sc.begun = true; fight {
			sc.call("Heartbeat")
		}
	}
	if fight && !sc.fight && sc.waitSkills(c.now) {
		return
	}
	if fight != sc.fight {
		sc.fight = fight
		sc.clearTasks()
		sc.dance = nil
		if fight {
			sc.call("OnEventStartCombat")
		} else {
			sc.call("OnEventEndCombat")
		}
	}
	if c.now.Before(sc.next) {
		return
	}
	if sc.next = sc.next.Add(scriptBeat); sc.next.Before(c.now) {
		sc.next = c.now.Add(scriptBeat)
	}
	if s := sc.ended; s != 0 {
		sc.ended = 0
		sc.call("OnCastSkillEnd", lua.LNumber(s))
	}
	if sc.fight {
		sc.call("CombatHeartbeat")
	} else {
		sc.call("Heartbeat")
	}
}

// scriptMsgs hands the messages between scripts over.
func (n *npcSystem) scriptMsgs() {
	if n.ext == nil || n.ext.lib == nil {
		return
	}
	for k := 0; k < 4 && len(n.ext.lib.msgs) > 0; k++ { // answers to answers wait
		msgs := n.ext.lib.msgs
		n.ext.lib.msgs = nil
		for _, m := range msgs {
			if w, o := n.find(m.to); o != nil && !o.cb.dead {
				n.scriptEvent(w, o, "OnEventScriptMsg", luaID(m.from), m.p1, m.p2)
			}
		}
	}
}

// scriptKill: the monster killed somebody (AIPolicy::KillTarget).
func (s *Server) scriptKill(killer, victim int64) {
	n := s.npcs
	if n == nil || !isNPCID(killer) {
		return
	}
	n.mu.Lock()
	if w, o := n.find(killer); o != nil && o.sc != nil {
		n.scriptEvent(w, o, "OnEventKillTarget", luaID(victim))
	}
	n.mu.Unlock()
	s.npcFlush()
}

// ---- tasks ----

func (sc *mobScript) clearTasks() {
	sc.task, sc.queue = nil, nil
	if sc.o != nil && sc.o.ai != nil {
		sc.o.ai.task, sc.o.ai.next = nil, nil
	}
}

// addTask is AIPolicy::AddTask.
func (sc *mobScript) addTask(t *mobTask) bool {
	for i, q := range sc.queue {
		if q.kind == t.kind {
			sc.queue[i] = t
			return true
		}
	}
	if len(sc.queue) >= scriptTaskMax {
		return false
	}
	sc.queue = append(sc.queue, t)
	return true
}

// taskBeat takes the next task and does a move; true: the monster is busy
// with it and does not fight now. Caller holds n.mu.
func (n *npcSystem) taskBeat(w *npcWorld, o *NPC, sc *mobScript, now time.Time) (bool, []npcMoveMsg) {
	if sc.task == nil && (o.ai == nil || o.ai.task == nil) && len(sc.queue) > 0 {
		t := sc.queue[0]
		sc.queue = sc.queue[1:]
		switch {
		case t.kind == taskSkill && (o.ai == nil || t.skill.target == o.ID):
			n.ext.casts = append(n.ext.casts, npcCastReq{npc: o.ID, target: t.skill.target, skill: t.skill.skill, level: t.skill.level})
		case t.kind == taskSkill:
			k := t.skill
			k.at = now
			o.ai.task = &k
		case t.kind == taskMove:
			t.until = now.Add(scriptMoveMax)
			sc.task = t
		default:
			t.until = now.Add(t.wait)
			sc.task = t
		}
	}
	t := sc.task
	if t == nil {
		return false, nil
	}
	if t.kind == taskSilence {
		if now.After(t.until) {
			sc.task = nil
			return false, nil
		}
		return true, nil
	}
	p := npcAIParamsOf(o.cb.raw)
	speed := o.mv.speed
	if o.ai != nil || speed <= 0 {
		speed = p.run
	}
	d := dist2D(o.X, o.Z, t.x, t.z)
	if o.cb.seal&(sealRoot|sealIdle) != 0 && now.Before(t.until) {
		return true, nil
	}
	step := speed * float32(npcAIBeat) / float32(time.Second)
	if d <= step || speed <= 0 || now.After(t.until) {
		if d <= step {
			n.setNPCPos(w, o, t.x, t.z)
			if !o.mv.terrain {
				o.Y = t.y
			}
		}
		sc.task = nil
		o.mv.homeX, o.mv.homeZ = o.X, o.Z
		if o.ai != nil { // the fight goes on from here
			o.ai.lastX, o.ai.lastY, o.ai.lastZ, o.ai.moved = o.X, o.Y, o.Z, false
		}
		o.mv.moved = false
		msg := npcMoveMsg{id: o.ID, x: o.X, y: o.Y, z: o.Z, flags: moveFlagStop, speed: speedFixed(speed), dir: o.Dir,
			useTime: uint16(npcAIBeat / time.Millisecond)}
		sc.call("OnEventMoveToEnd")
		return true, []npcMoveMsg{msg}
	}
	dx, dz := t.x-o.X, t.z-o.Z
	y := o.Y + (t.y-o.Y)*step/d
	n.setNPCPos(w, o, o.X+dx/d*step, o.Z+dz/d*step)
	if !o.mv.terrain {
		o.Y = y
	}
	o.Dir = dirByte([3]float32{dx, 0, dz})
	msg := npcMoveMsg{id: o.ID, x: o.X, y: o.Y, z: o.Z, speed: speedFixed(speed), dir: o.Dir, useTime: uint16(npcAIBeat / time.Millisecond)}
	if !o.mv.moved {
		msg.useTime, msg.flags = 0, moveFlagFirst
	}
	o.mv.moved = true
	return true, []npcMoveMsg{msg}
}

// ---- what a script knows of the others ----

type actorInfo struct {
	x, y, z             float32
	prof, gender, level int
	hp, mp, maxHP       int32
	tid                 uint32
	league              int32
	seal                uint64
	world               int32
	dead                bool
	faction             uint32
}

func (n *npcSystem) actorInfo(id int64) (actorInfo, bool) {
	if isNPCID(id) {
		_, o := n.find(id)
		if o == nil {
			return actorInfo{}, false
		}
		return actorInfo{x: o.X, y: o.Y, z: o.Z, level: int(o.Level), hp: o.cb.hp, maxHP: o.MaxHP, tid: o.TID,
			seal: o.cb.seal, world: o.World, dead: o.cb.dead, faction: o.Faction}, true
	}
	p, ok := n.ext.people[id]
	if !ok {
		return actorInfo{}, false
	}
	return actorInfo{x: p.x, y: p.y, z: p.z, prof: int(p.prof), gender: int(p.gender), level: int(p.level), hp: p.hp, mp: p.mp,
		maxHP: p.maxHP, world: p.world, dead: p.dead, faction: n.factionOf(id)}, true
}

// rageList is the aggro list, most rage first.
func (o *NPC) rageList() []int64 {
	if o.ai == nil {
		return nil
	}
	var out []int64
	for id := range o.ai.aggro {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := o.ai.aggro[out[i]], o.ai.aggro[out[j]]
		if a != b {
			return a > b
		}
		return out[i] < out[j]
	})
	return out
}

// levelTop is the average level of the num highest players of the server; of
// those on the line as long as there is no top list.
func (n *npcSystem) levelTop(num int) float64 {
	if n.ext.topLevel != nil {
		if v, ok := n.ext.topLevel(num); ok {
			return v
		}
	}
	var l []int
	for _, p := range n.ext.people {
		l = append(l, int(p.level))
	}
	sort.Sort(sort.Reverse(sort.IntSlice(l)))
	if num > 0 && len(l) > num {
		l = l[:num]
	}
	sum := 0
	for _, v := range l {
		sum += v
	}
	if len(l) == 0 {
		return 0
	}
	return math.Floor(float64(sum) / float64(len(l)))
}

func (w *npcWorld) mapTid() int32 {
	if w.inst != nil {
		return w.inst.mapTid
	}
	return w.tid
}
