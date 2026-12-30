package gogs

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	lua "github.com/yuin/gopher-lua"

	"samnet/internal/uproto"
)

// mobscript_api.go: the _AIOBJ_* functions that base_policy.lua calls
// (script_* of gs). All run under npcSystem.mu, what needs the server goes
// through npcSystem.act. The first argument is the policy, except for the
// global data.

const (
	sayNear  = 0
	sayMap   = 1
	sayWorld = 2

	sayMaxText = 1024 // bytes

	chatWorld = 1 // chat channels
	chatNPC   = 8
)

func argID(L *lua.LState, i int) int64 {
	switch v := L.Get(i).(type) {
	case lua.LString:
		id, _ := strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64)
		return id
	case lua.LNumber:
		return int64(v)
	}
	return 0
}

func argInt(L *lua.LState, i int) int32 { return int32(argNum(L, i)) }

func argNum(L *lua.LState, i int) float64 {
	switch v := L.Get(i).(type) {
	case lua.LNumber:
		return float64(v)
	case lua.LString:
		f, _ := strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
		return f
	}
	return 0
}

func argBool(L *lua.LState, i int) bool { return lua.LVAsBool(L.Get(i)) }

// env gives the script its functions.
func (sc *mobScript) env() {
	L, n := sc.L, sc.n
	set := func(name string, f lua.LGFunction) { L.SetGlobal("_AIOBJ_"+name, L.NewFunction(f)) }
	push := func(L *lua.LState, v ...lua.LValue) int {
		for _, x := range v {
			L.Push(x)
		}
		return len(v)
	}
	num := func(v float64) lua.LValue { return lua.LNumber(v) }
	nop := func(L *lua.LState) int { return 0 }
	ret := func(v ...lua.LValue) lua.LGFunction { return func(L *lua.LState) int { return push(L, v...) } }

	// only what the scripts need of the system
	for _, k := range []string{"dofile", "loadfile", "load", "loadstring", "module"} {
		L.SetGlobal(k, lua.LNil)
	}
	if osT, ok := L.GetGlobal("os").(*lua.LTable); ok {
		for _, k := range []string{"execute", "exit", "remove", "rename", "getenv", "setenv", "tmpname", "setlocale"} {
			osT.RawSetString(k, lua.LNil)
		}
		date, clock := osT.RawGetString("date"), osT.RawGetString("time")
		osT.RawSetString("date", L.NewFunction(func(L *lua.LState) int { // the hour a spawner opens at
			format, at := lua.LValue(lua.LString("%c")), num(float64(n.now().Unix()))
			if L.GetTop() > 0 {
				format = L.Get(1)
			}
			if L.GetTop() > 1 {
				at = L.Get(2)
			}
			L.Push(date)
			L.Push(format)
			L.Push(at)
			L.Call(2, 1)
			return 1
		}))
		osT.RawSetString("time", L.NewFunction(func(L *lua.LState) int {
			if L.GetTop() == 0 {
				return push(L, num(float64(n.now().Unix())))
			}
			top := L.GetTop()
			L.Insert(clock, 1)
			L.Call(top, 1)
			return 1
		}))
	}
	L.SetGlobal("print", L.NewFunction(nop))
	loaded := map[string]bool{}
	L.SetGlobal("require", L.NewFunction(func(L *lua.LState) int { // "config/aiscript/name"
		name := strings.TrimPrefix(L.CheckString(1), "config/")
		if loaded[name] || strings.Contains(name, "..") {
			return 0
		}
		loaded[name] = true
		p, err := sc.lib.proto(name + ".lua")
		if err != nil {
			L.RaiseError("%s", err.Error())
		}
		L.Push(L.NewFunctionFromProto(p))
		L.Call(0, 0)
		return 0
	}))
	if m, ok := L.GetGlobal("math").(*lua.LTable); ok { // the scripts seed with a string of digits
		m.RawSetString("randomseed", L.NewFunction(nop))
	}
	if co, ok := L.GetGlobal("coroutine").(*lua.LTable); ok { // Main and Battle: their errors would be lost
		resume := co.RawGetString("resume")
		co.RawSetString("resume", L.NewFunction(func(L *lua.LState) int {
			top := L.GetTop()
			L.Insert(resume, 1)
			L.Call(top, lua.MultRet)
			if L.Get(1) == lua.LFalse {
				if msg := L.ToString(2); msg != "" && !strings.Contains(msg, "dead thread") {
					sc.lib.complain(sc.id, msg)
				}
			}
			return L.GetTop()
		}))
	}

	// words
	set("Say", func(L *lua.LState) int { n.say(sc.w, sc.o, L.ToString(2), argInt(L, 3), 0); return 0 })
	set("Wisper", func(L *lua.LState) int {
		who, text, id := argID(L, 2), L.ToString(3), sc.o.ID
		n.act(func(s *Server) { s.npcSay(id, []int64{who}, 0, text) })
		return 0
	})

	// the monster itself
	set("GetSelfMovePos", func(L *lua.LState) int {
		return push(L, lua.LTrue, num(argNum(L, 2)), num(argNum(L, 3)), num(argNum(L, 4)))
	})
	set("GetSelfPos", func(L *lua.LState) int {
		return push(L, num(float64(sc.o.X)), num(float64(sc.o.Y)), num(float64(sc.o.Z)))
	})
	set("GetSelfID", func(L *lua.LState) int { return push(L, luaID(sc.o.ID)) })
	set("GetSelfHP", func(L *lua.LState) int { return push(L, num(float64(sc.o.cb.hp)), num(float64(sc.o.MaxHP))) })
	set("GetSelfBP", ret(num(0), num(0)))
	set("GetSelfTID", func(L *lua.LState) int { return push(L, num(float64(sc.o.TID))) })
	set("IsSelfInCombat", func(L *lua.LState) int { return push(L, lua.LBool(n.inCombat(sc.o))) })
	set("GetSelfState", func(L *lua.LState) int {
		return push(L, num(float64(sc.o.cb.seal>>32)), num(float64(sc.o.cb.seal&0xffffffff)))
	})
	set("GetSelfProfession", ret(num(0)))
	set("GetLeaderId", func(L *lua.LState) int { return push(L, luaID(sc.o.leader)) })
	set("SelfDisappear", func(L *lua.LState) int { n.disappear(sc.w, sc.o); return 0 })
	set("ChangeStrongFactor", func(L *lua.LState) int {
		n.changeStrong(sc.o, float32(argNum(L, 2)), argInt(L, 3))
		return 0
	})
	transform := func(L *lua.LState) int { n.simpleShape(sc.o, argInt(L, 2)); return 0 }
	set("NPCTransform", transform)
	set("SimpleTransform", transform)
	set("ChangePath", func(L *lua.LState) int {
		n.setPath(sc.w, sc.o, argInt(L, 2), int(argInt(L, 3)), argInt(L, 4) != 0)
		return 0
	})
	set("ChangeFaction", func(L *lua.LState) int { n.changeFaction(sc.w, sc.o, int(argInt(L, 2))); return 0 })
	set("SetForbidBeSelected", func(L *lua.LState) int {
		sc.o.forbid = argBool(L, 2)
		n.updateHit(sc.o)
		n.sendSide(sc.o)
		return 0
	})
	set("LongJump", func(L *lua.LState) int {
		x, y, z := float32(argNum(L, 2)), float32(argNum(L, 3)), float32(argNum(L, 4))
		n.setNPCPos(sc.w, sc.o, x, z)
		o := sc.o
		o.Y = y
		o.mv.moved, o.mv.homeX, o.mv.homeZ = false, x, z
		if o.ai != nil {
			o.ai.lastX, o.ai.lastY, o.ai.lastZ, o.ai.moved = x, y, z, false
		}
		n.tell(o, "object_move", map[string]any{"id": o.ID, "x": x, "y": y, "z": z, "flags": uint16(moveFlagStop),
			"use_time": uint16(0), "speed": int16(0), "face_dir": o.Dir})
		return 0
	})
	set("ChgMoveSpeed", nop)
	set("SelfBuff", func(L *lua.LState) int {
		buff, on, id := uint16(argInt(L, 2)), argInt(L, 3) != 0, sc.o.ID
		if on {
			n.act(func(s *Server) {
				if s.combat != nil && s.combat.link.up() {
					s.combat.link.send(0x15, (&skillW{}).i64(id).u16(buff).u8(1))
				}
			})
		}
		return 0
	})
	set("DoLog", func(L *lua.LState) int { sc.lib.complain(sc.id, "says: "+L.ToString(2)); return 0 })

	// the world
	set("ActiveSpawner", func(L *lua.LState) int { n.activeSpawn(sc.w, argInt(L, 2), argBool(L, 3)); return 0 })
	set("CreateMine", func(L *lua.LState) int { n.createMines(sc.w, srcOf(sc.o), argInt(L, 2)); return 0 })
	set("CreateMob", func(L *lua.LState) int {
		n.scriptMob(sc.w, sc.o, argInt(L, 2), argInt(L, 3), [3]float32{float32(argNum(L, 4)), float32(argNum(L, 5)), float32(argNum(L, 6))},
			float32(argNum(L, 7)))
		return 0
	})
	set("GetHeight", func(L *lua.LState) int {
		h, _ := sc.w.terrain.HeightAt(float32(argNum(L, 2)), float32(argNum(L, 3)))
		return push(L, num(float64(h)))
	})
	set("ServerID", func(L *lua.LState) int { return push(L, num(float64(sc.lib.line))) })
	set("MapID", func(L *lua.LState) int { return push(L, num(float64(sc.w.mapTid()))) })
	set("GetSelfWorldID", func(L *lua.LState) int { return push(L, num(float64(sc.w.tid))) })
	set("GetSystemTime", func(L *lua.LState) int { return push(L, num(float64(n.now().Unix()))) })
	set("GetInstanceDifficulty", func(L *lua.LState) int {
		if sc.w.inst == nil {
			return push(L, num(0))
		}
		return push(L, num(float64(sc.w.inst.difficulty)))
	})
	set("GetTeamInstMemberCount", func(L *lua.LState) int { // members, robots wanted, level
		if sc.w.inst == nil {
			return push(L, num(0), lua.LFalse, num(0))
		}
		return push(L, num(float64(sc.w.inst.members)), lua.LBool(sc.w.inst.needRobot), num(float64(sc.w.inst.level)))
	})
	set("GetOnlineNumber", func(L *lua.LState) int { return push(L, num(float64(len(n.ext.people)))) })
	set("GetLevelTop", func(L *lua.LState) int { return push(L, num(n.levelTop(int(argInt(L, 2))))) })
	set("GetSceneData", func(L *lua.LState) int {
		if v, ok := n.ext.scene[sc.w.tid][argInt(L, 2)]; ok {
			return push(L, num(float64(v)))
		}
		return push(L, lua.LNil)
	})
	set("SetSceneData", func(L *lua.LState) int { n.setScene(sc.w.tid, argInt(L, 2), argInt(L, 3)); return 0 })
	set("ModifySceneData", func(L *lua.LState) int { n.addScene(sc.w.tid, argInt(L, 2), argInt(L, 3)); return 0 })
	set("GetGlobalData", func(L *lua.LState) int {
		if v, ok := n.ext.common[argInt(L, 1)]; ok {
			return push(L, num(float64(v)))
		}
		return push(L, lua.LNil)
	})
	set("SetGlobalData", func(L *lua.LState) int { n.ext.common[argInt(L, 1)] = argInt(L, 2); return 0 })
	set("ModifyGlobalData", func(L *lua.LState) int { n.ext.common[argInt(L, 1)] += argInt(L, 2); return 0 })

	// the others
	set("IsTargetPlayer", func(L *lua.LState) int {
		id := argID(L, 2)
		return push(L, lua.LBool(id > 0 && uint64(id)>>56 == 0))
	})
	set("QueryObject", func(L *lua.LState) int {
		a, ok := n.actorInfo(argID(L, 2))
		if !ok {
			return push(L, lua.LFalse)
		}
		return push(L, lua.LTrue, num(float64(a.x)), num(float64(a.y)), num(float64(a.z)), num(float64(a.prof)), num(float64(a.gender)),
			num(float64(a.level)), num(float64(a.hp)), num(float64(a.mp)), num(float64(a.tid)), num(float64(a.league)),
			num(float64(a.maxHP)), num(float64(a.seal>>32)), num(float64(a.seal&0xffffffff)), num(float64(a.world)),
			lua.LBool(a.dead), num(float64(a.faction)))
	})
	set("CheckSelfDistance", func(L *lua.LState) int {
		return push(L, num(float64(dist2D(sc.o.X, sc.o.Z, float32(argNum(L, 2)), float32(argNum(L, 4))))))
	})
	set("RegisterNameID", func(L *lua.LState) int { n.nameNPC(sc.w, sc.o, argInt(L, 2)); return 0 })
	set("GetNameID", func(L *lua.LState) int {
		if sc.o.nameID == 0 {
			return push(L, lua.LFalse)
		}
		return push(L, num(float64(sc.o.nameID)))
	})
	set("QueryByName", func(L *lua.LState) int { return push(L, luaID(sc.w.names[argInt(L, 2)])) })
	set("SendMessage", func(L *lua.LState) int {
		if len(sc.lib.msgs) < 1000 {
			sc.lib.msgs = append(sc.lib.msgs, scriptMsg{from: sc.o.ID, to: argID(L, 2), p1: L.Get(3), p2: L.Get(4)})
		}
		return 0
	})
	set("DeliverTask", func(L *lua.LState) int {
		who, task := argID(L, 2), uint32(argInt(L, 3))
		n.act(func(s *Server) {
			if p := s.world.Get(who); p != nil && task != 0 {
				s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(task).i64(0).b, 0, 0, 0, 0, 0, 0)
			}
		})
		return 0
	})
	camera := func(who, target int64, x, y, z float32, sec int32) {
		n.act(func(s *Server) {
			if p := s.world.Get(who); p != nil {
				s.sendCmd(p, "camera_lock_look", map[string]any{"targetid": target, "x": x, "y": y, "z": z, "durationsec": sec})
			}
		})
	}
	set("CameraLockLook", func(L *lua.LState) int { camera(argID(L, 2), argID(L, 3), 0, 0, 0, argInt(L, 4)); return 0 })
	set("CameraLockPos", func(L *lua.LState) int {
		camera(argID(L, 2), 0, float32(argNum(L, 3)), float32(argNum(L, 4)), float32(argNum(L, 5)), argInt(L, 6))
		return 0
	})
	set("ReCall", func(L *lua.LState) int { // a player to a place of this map
		who, x, y, z, tid := argID(L, 2), float32(argNum(L, 3)), float32(argNum(L, 4)), float32(argNum(L, 5)), sc.w.tid
		n.act(func(s *Server) {
			if p := s.world.Get(who); p != nil && s.world.snap(p).WorldTid == tid {
				s.taskTransport(p, s.mapTid(tid), x, y, z, s.world.snap(p).Dir) // task.go
			}
		})
		return 0
	})

	// aggro
	set("AggroCount", func(L *lua.LState) int { return push(L, num(float64(len(sc.o.rageList())))) })
	set("AggroValue", func(L *lua.LState) int {
		l, i := sc.o.rageList(), int(argInt(L, 2))
		if i < 0 || i >= len(l) {
			return push(L, luaID(0), num(0))
		}
		return push(L, luaID(l[i]), num(float64(sc.o.ai.aggro[l[i]])))
	})
	set("GetAllTargetid", func(L *lua.LState) int {
		t := L.NewTable()
		for _, id := range sc.o.rageList() {
			t.Append(luaID(id))
		}
		return push(L, t)
	})
	set("AggroAdd", func(L *lua.LState) int { n.addAggro(sc.o, argID(L, 2), argInt(L, 3), sc.now); return 0 })
	set("AggroFade", func(L *lua.LState) int {
		for id, r := range sc.o.aggro() {
			sc.o.ai.aggro[id] = max(r/2, 1)
		}
		return 0
	})
	set("AggroRegroup", func(L *lua.LState) int {
		for id := range sc.o.aggro() {
			sc.o.ai.aggro[id] = 1
		}
		return 0
	})
	set("AggroTargetFade", func(L *lua.LState) int {
		if id := argID(L, 2); sc.o.aggro()[id] > 0 {
			sc.o.ai.aggro[id] = 1
		}
		return 0
	})
	set("AggroTaunted", func(L *lua.LState) int {
		if id := argID(L, 2); n.addAggro(sc.o, id, 1, sc.now) {
			sc.o.ai.taunt, sc.o.ai.tauntUntil = id, sc.now.Add(3*time.Second)
		}
		return 0
	})
	set("AggroSwap", func(L *lua.LState) int {
		l, a, b := sc.o.rageList(), int(argInt(L, 2)), int(argInt(L, 3))
		if a >= 0 && b >= 0 && a < len(l) && b < len(l) {
			g := sc.o.ai.aggro
			g[l[a]], g[l[b]] = g[l[b]], g[l[a]]
		}
		return 0
	})
	set("RemoveAggroTar", func(L *lua.LState) int { delete(sc.o.aggro(), argID(L, 2)); return 0 })
	set("ScanEnemy", func(L *lua.LState) int {
		if r := float32(argNum(L, 2)); L.GetTop() == 4 && r > 0 { // the monsters, the players (a 0 is true in Lua)
			if argBool(L, 3) {
				n.scanMobs(sc.w, sc.o, r, sc.now)
			}
			if argBool(L, 4) {
				n.scanPlayers(sc.o, r, sc.now)
			}
		}
		return 0
	})
	set("SeekHelp", func(L *lua.LState) int { n.askHelp(sc.w, sc.o, 0, float32(argNum(L, 3)), sc.now); return 0 })
	target := func(kind int) lua.LGFunction {
		return func(L *lua.LState) int {
			return push(L, luaID(n.polTarget(&aiCtx{w: sc.w, o: sc.o, players: n.ext.people, now: sc.now}, kind)))
		}
	}
	set("TargetFirst", target(0))
	set("TargetSecond", target(1))
	set("TargetSecRand", target(2))
	set("TargetCombo", target(2))
	set("TargetMostHP", target(3))
	set("TargetMostMP", target(3))
	set("TargetLeastHP", target(5))
	byDist := func(far bool) lua.LGFunction {
		return func(L *lua.LState) int {
			var best int64
			var bd float32
			list := sc.o.rageList()
			for _, id := range list {
				a, ok := n.actorInfo(id)
				if !ok || a.dead || a.world != sc.o.World {
					continue
				}
				d := dist2D(sc.o.X, sc.o.Z, a.x, a.z)
				if d <= scriptFar && (best == 0 || (d > bd) == far) {
					best, bd = id, d
				}
			}
			if best == 0 && len(list) > 0 {
				best = list[0]
			}
			return push(L, luaID(best))
		}
	}
	set("TargetFar", byDist(true))
	set("TargetNear", byDist(false))

	// tasks
	set("CastSkill", func(L *lua.LState) int {
		if t, ok := sc.skillTask(argID(L, 2), argInt(L, 3), argInt(L, 4)); ok {
			sc.addTask(&mobTask{kind: taskSkill, skill: t})
		}
		return 0
	})
	set("InstantSkill", func(L *lua.LState) int {
		if t, ok := sc.skillTask(argID(L, 2), argInt(L, 3), argInt(L, 4)); ok {
			n.ext.casts = append(n.ext.casts, npcCastReq{npc: sc.o.ID, target: t.target, skill: t.skill, level: t.level})
		}
		return 0
	})
	set("Attack", func(L *lua.LState) int { n.addAggro(sc.o, argID(L, 2), 1, sc.now); return 0 })
	set("AddMoveTask", func(L *lua.LState) int {
		return push(L, lua.LBool(sc.addTask(&mobTask{kind: taskMove, x: float32(argNum(L, 2)), y: float32(argNum(L, 3)), z: float32(argNum(L, 4))})))
	})
	set("Flee", func(L *lua.LState) int {
		if a, ok := n.actorInfo(argID(L, 2)); ok {
			n.flee(sc, a.x, a.z)
		}
		return 0
	})
	set("KeepSilenceTask", func(L *lua.LState) int {
		return push(L, lua.LBool(sc.addTask(&mobTask{kind: taskSilence, wait: time.Duration(argNum(L, 2) * float64(time.Second))})))
	})
	set("ClearAITask", func(L *lua.LState) int { sc.clearTasks(); return 0 })

	// the monsters that fight like players (policy200.lua): the profession is
	// is_player_shadow of the template, their skills are learned at its level
	set("GetFakeProfID", func(L *lua.LState) int { return push(L, num(float64(le32(sc.o.cb.raw, 64)))) })
	set("LearnSkillToTemplateLevel", func(L *lua.LState) int {
		if id := argInt(L, 2); id > 0 && id <= 0xffff && !slices.Contains(sc.learn, id) {
			sc.learn, sc.taught = append(sc.learn, id), false
		}
		return 0
	})
	set("GetSkillCD", func(L *lua.LState) int { return push(L, num(float64(n.ext.skills[argInt(L, 2)].cd))) }) // ms

	// shadows of players, weddings, houses, leagues: nothing on this line
	set("GetSkillDistance", func(L *lua.LState) int {
		r := n.ext.skills[argInt(L, 2)].rng
		if r <= 0 {
			r = sc.o.cb.atkRange
		}
		if r <= 0 {
			r = npcAIDefaultRange
		}
		return push(L, num(float64(r+npcBody(sc.o.cb.raw, sc.o.Strong))))
	})
	set("CheckCurSkillType", ret(lua.LFalse))
	set("GetInvincibleBuffInfo", func(L *lua.LState) int { // fury.go: is he invulnerable, seconds left
		left := n.ext.immuneLeft(argID(L, 2), sc.now)
		return push(L, lua.LBool(left > 0), num(float64(left)))
	})
	set("StartMoveWhileSkilling", func(L *lua.LState) int { // min, max, target, wit, two chances
		sc.dance = &mobDance{min: float32(argNum(L, 2)), max: float32(argNum(L, 3)), target: argID(L, 4),
			sealed: argNum(L, 5) * argNum(L, 6), inside: argNum(L, 5) * argNum(L, 7)}
		return 0
	})
	set("GetPortraitSkillInfo", func(L *lua.LState) int { // ladder.go: {level, skill, ...} by button
		t := L.NewTable()
		sh := sc.o.shadow
		if sh == nil {
			return push(L, t, num(0), num(0))
		}
		for i, b := range sh.buttons {
			row := L.NewTable()
			row.RawSetInt(1, num(float64(b.level)))
			for k, id := range b.skills {
				row.RawSetInt(k+2, num(float64(id)))
			}
			t.RawSetInt(i+1, row)
		}
		return push(L, t, num(float64(sh.luck)), num(float64(sh.luckLevel)))
	})
	set("GetPortraitSkillList", func(L *lua.LState) int { return push(L, L.NewTable()) })
	set("GetPortraitSkillLevel", ret(num(0)))
	set("GetWeddingPlayerName", func(L *lua.LState) int { // cruise.go
		return push(L, lua.LString(n.ext.wedding[0]), lua.LString(n.ext.wedding[1]))
	})
	openTime := func() int64 {
		if n.ext != nil && n.ext.serverOpenTime != nil {
			return n.ext.serverOpenTime()
		}
		return 0
	}
	set("IsPurgatoryWarDay", func(L *lua.LState) int {
		return push(L, lua.LBool(isPurgatoryWarDay(n.now(), openTime())))
	})
	set("IsCampWarDay", func(L *lua.LState) int {
		return push(L, lua.LBool(isCampWarDay(n.now(), openTime())))
	})
	set("HomeInfo", func(L *lua.LState) int { // home.go
		statu, v, ok := int32(-1), int32(-1), false
		if n.ext.homeInfo != nil {
			statu, v, ok = n.ext.homeInfo(sc.w.tid, argInt(L, 2))
		}
		return push(L, num(float64(statu)), num(float64(v)), lua.LBool(ok))
	})
	for _, k := range []string{"GetLeagueReputation", "GetLeagueLevel", "GetLeagueRank", "GetLeagueIncReputation",
		"GetAttackerReputation", "GetDefenderReputation"} {
		set(k, ret(num(0)))
	}
	set("GetTableTop", ret(luaID(0), num(0)))
	set("GetLeagueMaster", ret(luaID(0)))
	set("GetDropOwnerList", func(L *lua.LState) int { return push(L, L.NewTable()) })
	set("ChangeTarget", func(L *lua.LState) int {
		if id := argID(L, 2); id > 0 && sc.dance != nil {
			sc.dance.target = id
		}
		return 0
	})
	set("SetPortraitInfo", func(L *lua.LState) int {
		id := argID(L, 2)
		if id <= 0 || isNPCID(id) {
			return 0
		}
		changed := sc.o.portraitRole != id
		sc.o.portraitRole = id
		sc.o.portraitScale = float32(argNum(L, 3))
		if changed {
			n.sendInfo(sc.o)
		}
		return 0
	})
	for _, k := range []string{"DropItem",
		"TriggerQTE", "AddForceMoveTask", "GiveUpTask", "ModifyLeagueReputation"} {
		set(k, nop)
	}
}

// warWeekBegin is CheckTimeHelper::GetWeekBegin: Monday 05:00 local time.
func warWeekBegin(t int64) int64 {
	tm := time.Unix(t, 0).In(time.Local)
	var back int
	switch tm.Weekday() {
	case time.Monday:
		if tm.Hour() <= 4 {
			back = 7
		}
	case time.Sunday:
		back = 6
	default:
		back = int(tm.Weekday()) - 1
	}
	day5 := time.Date(tm.Year(), tm.Month(), tm.Day(), 5, 0, 0, 0, time.Local).Unix()
	return day5 - int64(back)*86400
}

// isPurgatoryWarDay is script_IsPurgatoryWar: Sunday of every odd week since server open.
func isPurgatoryWarDay(now time.Time, openTime int64) bool {
	if now.In(time.Local).Weekday() != time.Sunday {
		return false
	}
	diff := warWeekBegin(now.Unix()) - warWeekBegin(openTime)
	days := (diff % (14 * 86400)) / 86400
	return days == 7 || days == 6
}

// isCampWarDay is script_IsCampWarDay: Sunday of every even week since server open.
func isCampWarDay(now time.Time, openTime int64) bool {
	if now.In(time.Local).Weekday() != time.Sunday {
		return false
	}
	diff := warWeekBegin(now.Unix()) - warWeekBegin(openTime)
	return diff%(14*86400) == 0
}

// utf16le is how the chat carries text.
func utf16le(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}

func (o *NPC) aggro() map[int64]int32 {
	if o.ai == nil {
		return nil
	}
	return o.ai.aggro
}

// skillTask: a skill without a target (0) is cast where the monster stands.
func (sc *mobScript) skillTask(target int64, skill, level int32) (npcSkillTask, bool) {
	if skill <= 0 {
		return npcSkillTask{}, false
	}
	if target <= 0 || target == int64(sc.o.TID) {
		target = sc.o.ID
	}
	return npcSkillTask{skill: skill, level: max(level, 1), target: target, at: sc.now}, true
}

// ---- operations scripts and triggers share (npc_policy.go) ----

// scriptMob is ObjectInterface::CreateMobs of a script: at a place of this
// map, or around the monster.
func (n *npcSystem) scriptMob(w *npcWorld, o *NPC, pack, mapID int32, pos [3]float32, rng float32) {
	src := srcOf(o)
	src.noLimit = true
	if mapID > 0 && mapID == w.mapTid() {
		n.createMinions(w, src, pack, &pos, rng)
		return
	}
	n.createMinions(w, src, pack, nil, 0)
}

// disappear is NPCImpl::LifeExhaust: gone without a death.
func (n *npcSystem) disappear(w *npcWorld, o *NPC) {
	if o.cb.dead || w.npcs[o.ID] != o {
		return
	}
	n.removeLocked(w, o)
	n.respawnLater(o)
}

func (n *npcSystem) changeStrong(o *NPC, f float32, ms int32) {
	if f <= 0 || f > 100 {
		return
	}
	o.Strong = f
	n.tell(o, "npc_strong_factor_change", map[string]any{"nid": o.ID, "strong_factor": f, "time_cnt": uint32(max(ms, 0))})
}

// simpleShape shows the monster in another shape (0: its own again).
func (n *npcSystem) simpleShape(o *NPC, tid int32) {
	o.cb.shape = tid
	n.tell(o, "object_change_shape", map[string]any{"object_id": o.ID, "shape_tid": uint32(tid)})
}

// nameNPC is RegisterNameID: a name belongs to one living monster of a map.
func (n *npcSystem) nameNPC(w *npcWorld, o *NPC, name int32) {
	if o.nameID != 0 && w.names[o.nameID] == o.ID {
		delete(w.names, o.nameID)
	}
	o.nameID = 0
	if name <= 0 {
		return
	}
	if _, old := n.find(w.names[name]); old != nil && !old.cb.dead {
		return
	}
	w.names[name], o.nameID = o.ID, name
}

// scanPlayers takes the players within r into the fight.
func (n *npcSystem) scanPlayers(o *NPC, r float32, now time.Time) {
	if o.cb.dead || !n.fightsPlayers(o) && !n.anySide() {
		return
	}
	for id, p := range n.ext.people {
		if n.fights(o, id) && p.world == o.World && !p.dead && !p.sneak && dist2D(o.X, o.Z, p.x, p.z) <= r {
			if _, ok := o.aggro()[id]; !ok {
				n.addAggro(o, id, 1, now)
			}
		}
	}
}

// flee runs ten metres away from a place.
func (n *npcSystem) flee(sc *mobScript, x, z float32) {
	o := sc.o
	dx, dz := float64(o.X-x), float64(o.Z-z)
	d := math.Hypot(dx, dz)
	if d < 0.1 {
		dx, dz, d = 1, 0, 1
	}
	sc.addTask(&mobTask{kind: taskMove, x: o.X + float32(dx/d*10), y: o.Y, z: o.Z + float32(dz/d*10)})
}

// say is NPCImpl::Say. typ 0 to the players around (dist metres, 0: who sees
// it), 1 to the map, 2 to the server, 3 to the league base (nobody here).
func (n *npcSystem) say(w *npcWorld, o *NPC, text string, typ int32, dist float32) {
	if text == "" {
		return
	}
	id := o.ID
	switch typ {
	case sayNear:
		var roles []int64
		if dist > 0 {
			for role, p := range n.ext.people {
				if p.world == o.World && dist2D(o.X, o.Z, p.x, p.z) <= dist {
					roles = append(roles, role)
				}
			}
		} else {
			for role, ids := range n.seen {
				if ids[id] {
					roles = append(roles, role)
				}
			}
		}
		if len(roles) > 0 {
			n.act(func(s *Server) { s.npcSay(id, roles, 0, text) })
		}
	case sayWorld:
		n.act(func(s *Server) { s.npcSay(id, nil, typ, text) })
	case sayMap:
		tid := w.tid
		n.act(func(s *Server) {
			var roles []int64
			for _, v := range s.world.Players() {
				if v.WorldTid == tid {
					roles = append(roles, v.RoleID)
				}
			}
			s.npcSay(id, roles, typ, text)
		})
	}
}

// npcSay sends an NPC's words through the gates (ChatMultiCast).
func (s *Server) npcSay(npc int64, roles []int64, typ int32, text string) {
	if len(text) > sayMaxText {
		text = strings.ToValidUTF8(text[:sayMaxText], "")
	}
	msg := utf16le(text)
	if typ == sayWorld { // everybody on the server, through ctrl
		if s.ctrl != nil {
			_ = s.ctrl.send(uproto.TypeChatBroadCast, &uproto.ChatBroadCast{Channel: chatWorld, SrcRoleid: npc, Msg: msg})
			s.count("npc.said")
		}
		return
	}
	byGate := map[*link][]uproto.Player{}
	for _, role := range roles {
		p := s.world.Get(role)
		if p == nil || !s.world.isReady(p) {
			continue
		}
		if l := s.gateFor(p.GateID); l != nil {
			byGate[l] = append(byGate[l], uproto.Player{Roleid: role, UclientSid: p.UclientSid})
		}
	}
	for l, list := range byGate {
		_ = l.send(uproto.TypeChatMultiCast, &uproto.ChatMultiCast{Playerlist: list, Channel: chatNPC, SrcRoleid: npc, Msg: msg})
	}
	if len(byGate) > 0 {
		s.count("npc.said")
	}
}
