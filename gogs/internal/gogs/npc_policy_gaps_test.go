package gogs

import (
	"encoding/binary"
	"testing"
	"time"

	lua "github.com/yuin/gopher-lua"

	"samnet/internal/uproto"
)

func TestWarDaySchedule(t *testing.T) {
	// Server opened Wednesday 2026-12-02 12:00 local time.
	// Its week begins Monday 2026-11-30 05:00.
	open := time.Date(2026, 12, 2, 12, 0, 0, 0, time.Local).Unix()

	cases := []struct {
		name      string
		at        time.Time
		purgatory bool
		camp      bool
	}{
		{
			name:      "same week Wednesday",
			at:        time.Date(2026, 12, 2, 20, 0, 0, 0, time.Local),
			purgatory: false,
			camp:      false,
		},
		{
			name:      "even Sunday (week 0)",
			at:        time.Date(2026, 12, 6, 20, 10, 0, 0, time.Local),
			purgatory: false,
			camp:      true,
		},
		{
			name:      "odd Sunday (week 1)",
			at:        time.Date(2026, 12, 13, 20, 10, 0, 0, time.Local),
			purgatory: true,
			camp:      false,
		},
		{
			name:      "even Sunday (week 2)",
			at:        time.Date(2026, 12, 20, 20, 10, 0, 0, time.Local),
			purgatory: false,
			camp:      true,
		},
		{
			name:      "odd Sunday (week 3)",
			at:        time.Date(2026, 12, 27, 20, 10, 0, 0, time.Local),
			purgatory: true,
			camp:      false,
		},
		{
			name:      "odd week Saturday",
			at:        time.Date(2026, 12, 12, 20, 10, 0, 0, time.Local),
			purgatory: false,
			camp:      false,
		},
	}
	for _, tc := range cases {
		if got := isPurgatoryWarDay(tc.at, open); got != tc.purgatory {
			t.Errorf("%s: isPurgatoryWarDay=%v want %v", tc.name, got, tc.purgatory)
		}
		if got := isCampWarDay(tc.at, open); got != tc.camp {
			t.Errorf("%s: isCampWarDay=%v want %v", tc.name, got, tc.camp)
		}
	}

	// Monday 04:59 belongs to previous week; Monday 05:00 starts the new week.
	monBefore := time.Date(2026, 12, 7, 4, 59, 0, 0, time.Local).Unix()
	monAfter := time.Date(2026, 12, 7, 5, 0, 0, 0, time.Local).Unix()
	prevMon := time.Date(2026, 11, 30, 5, 0, 0, 0, time.Local).Unix()
	thisMon := time.Date(2026, 12, 7, 5, 0, 0, 0, time.Local).Unix()
	if got := warWeekBegin(monBefore); got != prevMon {
		t.Errorf("warWeekBegin(Mon 04:59)=%d want %d", got, prevMon)
	}
	if got := warWeekBegin(monAfter); got != thisMon {
		t.Errorf("warWeekBegin(Mon 05:00)=%d want %d", got, thisMon)
	}

	// CommonDataSync extracts cdServerOpenTime (300000).
	s := &Server{}
	buf := make([]byte, 4+13+4)
	binary.LittleEndian.PutUint32(buf[0:], 1)
	binary.LittleEndian.PutUint32(buf[4:], cdServerOpenTime)
	binary.LittleEndian.PutUint32(buf[12:], 4)
	binary.LittleEndian.PutUint32(buf[17:], uint32(int32(open)))
	s.onCommonData(&uproto.CommonDataSync{DataType: 0, Data: buf})
	if got := s.serverOpenTime(); got != open {
		t.Fatalf("serverOpenTime()=%d want %d", got, open)
	}
}

func TestScriptWarDaysChangeTargetPortrait(t *testing.T) {
	open := time.Date(2026, 12, 2, 12, 0, 0, 0, time.Local)
	now := time.Date(2026, 12, 13, 20, 10, 0, 0, time.Local) // odd Sunday: Purgatory=true, Camp=false

	n := &npcSystem{
		worlds: map[int32]*npcWorld{},
		seen:   map[int64]map[int64]bool{},
		ext:    newNPCExt(&aiPolicies{trig: map[int32]*aiTrigger{}, group: map[int32][]int32{}}),
		clock:  func() time.Time { return now },
	}
	n.ext.serverOpenTime = func() int64 { return open.Unix() }

	w := &npcWorld{tid: 1, npcs: map[int64]*NPC{}}
	o := &NPC{ID: int64(1)<<56 | int64(1)<<40 | 1, TID: 1127, World: 1, Faction: 1 << 1}
	w.npcs[o.ID] = o
	n.worlds[1] = w
	n.seen[12345] = map[int64]bool{o.ID: true}

	L := lua.NewState()
	defer L.Close()
	sc := &mobScript{
		id:    106,
		L:     L,
		n:     n,
		w:     w,
		o:     o,
		now:   now,
		dance: &mobDance{min: 1, max: 5, target: 111},
	}
	sc.env()

	const script = `
		purg1 = _AIOBJ_IsPurgatoryWarDay()
		camp1 = _AIOBJ_IsCampWarDay()
		_AIOBJ_ChangeTarget(nil, "12345")
		_AIOBJ_SetPortraitInfo(nil, "12345", 1.5)
		_AIOBJ_SetPortraitInfo(nil, "72058693549555713", 2.0)
	`
	if err := L.DoString(script); err != nil {
		t.Fatalf("lua error: %v", err)
	}
	if !lua.LVAsBool(L.GetGlobal("purg1")) || lua.LVAsBool(L.GetGlobal("camp1")) {
		t.Fatalf("odd Sunday: purg=%v camp=%v, want true/false", L.GetGlobal("purg1"), L.GetGlobal("camp1"))
	}
	if sc.dance.target != 12345 {
		t.Fatalf("ChangeTarget: dance.target=%d want %d", sc.dance.target, 12345)
	}
	if o.portraitRole != 12345 || o.portraitScale != 1.5 {
		t.Fatalf("SetPortraitInfo: role=%d scale=%v, want 12345/1.5 (NPC ID must be ignored)", o.portraitRole, o.portraitScale)
	}
	info := npcInfo(o)
	if info["portrait_roleId"] != int64(12345) {
		t.Fatalf("npcInfo portrait_roleId=%v want %d", info["portrait_roleId"], 12345)
	}
	if len(n.acts) != 1 {
		t.Fatalf("expected 1 sendInfo act, got %d", len(n.acts))
	}

	// Switch to even Sunday: Purgatory=false, Camp=true.
	now = time.Date(2026, 12, 20, 20, 10, 0, 0, time.Local)
	if err := L.DoString(`purg2 = _AIOBJ_IsPurgatoryWarDay(); camp2 = _AIOBJ_IsCampWarDay()`); err != nil {
		t.Fatalf("lua error: %v", err)
	}
	if lua.LVAsBool(L.GetGlobal("purg2")) || !lua.LVAsBool(L.GetGlobal("camp2")) {
		t.Fatalf("even Sunday: purg=%v camp=%v, want false/true", L.GetGlobal("purg2"), L.GetGlobal("camp2"))
	}
}

func TestPolicyOps20_32_39_47_48(t *testing.T) {
	now := time.Now()
	n := &npcSystem{
		worlds: map[int32]*npcWorld{},
		seen:   map[int64]map[int64]bool{},
		ext:    newNPCExt(&aiPolicies{trig: map[int32]*aiTrigger{}, group: map[int32][]int32{}}),
		clock:  func() time.Time { return now },
	}
	w := &npcWorld{
		tid:  1,
		npcs: map[int64]*NPC{},
		paths: map[int32][][3]float32{
			231: {{0, 0, 0}, {5, 0, 0}, {10, 0, 0}},
		},
	}
	raw := make([]byte, 1060)
	raw[1048] = 1 // attacks = true
	o := &NPC{
		ID:      int64(1)<<56 | int64(1)<<40 | 1,
		TID:     1001,
		World:   1,
		X:       0,
		Z:       0,
		Faction: 1 << 1,
		cb:      npcCombat{raw: raw, hp: 100},
		MaxHP:   100,
	}
	w.npcs[o.ID] = o
	n.worlds[1] = w

	st := &npcPolicy{id: 99}
	ts := &aiTrigState{t: &aiTrigger{id: 999}, on: true}
	players := map[int64]npcAIPlayer{
		10: {world: 1, x: 5, z: 0, hp: 100, maxHP: 100},                // valid: in range
		11: {world: 1, x: 6, z: 0, dead: true, hp: 0, maxHP: 100},      // skip: dead
		12: {world: 1, x: 7, z: 0, sneak: true, hp: 100, maxHP: 100},   // skip: sneaking
		13: {world: 1, x: 100, z: 0, hp: 100, maxHP: 100},              // skip: too far
		14: {world: 2, x: 1, z: 0, hp: 100, maxHP: 100},                // skip: other world
	}
	c := &aiCtx{w: w, o: o, players: players, now: now}

	// op 20: switch_path {231, 0, 1}
	n.polOp(c, st, ts, aiOp{op: 20, p: [6]float64{231, 0, 1}})
	if o.path == nil || o.path.id != 231 || o.path.loop != 0 || !o.path.run {
		t.Fatalf("op 20: path=%+v, want id=231 loop=0 run=true", o.path)
	}

	// op 32: change_faction {9} -> 0-based bit 9 (1 << 9)
	n.polOp(c, st, ts, aiOp{op: 32, p: [6]float64{9}})
	if o.Faction != 1<<9 {
		t.Fatalf("op 32: Faction=%#x want %#x", o.Faction, 1<<9)
	}

	// op 47 + op 48 with o.ai == nil (simulating birth/timer trigger)
	o.ai = nil
	n.polOp(c, st, ts, aiOp{op: 47, p: [6]float64{0, 30}})
	if len(st.searchList) != 1 || st.searchList[0] != 10 {
		t.Fatalf("op 47: searchList=%v want [10]", st.searchList)
	}
	n.polOp(c, st, ts, aiOp{op: 48})
	if o.ai == nil || o.ai.aggro[10] != 1 {
		t.Fatalf("op 48: ai=%+v, want aggro[10]=1", o.ai)
	}

	// op 39: drop_item {4847} queues skillhost op 0x14 action and does not mark op 39 unknown
	n.acts = nil
	n.polOp(c, st, ts, aiOp{op: 39, p: [6]float64{4847}})
	if len(n.acts) != 1 {
		t.Fatalf("op 39: expected 1 queued act, got %d", len(n.acts))
	}
	if n.ext.unknown[39] {
		t.Fatalf("op 39 should not be marked unknown")
	}
}
