package gogs

import (
	"math"
	"slices"
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestHomeConfig: the tables, the comfort levels, the furniture that has to be
// in use.
func TestHomeConfig(t *testing.T) {
	s := exclusiveServer(t, "")
	c := s.homeConf()
	if c == nil || c.hosts <= 0 || len(c.furn) != 298 || len(c.styles) != 4 || len(c.signs) != 21 || len(c.maids) != 2 || len(c.upgrades) != 20 {
		t.Fatalf("%+v", c)
	}
	if c.signs[-1][0] != 9701 || c.signs[8] != [2]int32{9689, 1} || c.maids[10070] != (homeMaidCost{0, 1000, 200}) {
		t.Fatalf("signs %v, maids %v", c.signs, c.maids)
	}
	v := &c.visit
	if v.mine != 10432 || v.perDay <= 0 || math.Abs(float64(v.weight[0]+v.weight[1]+v.weight[2]-1)) > 0.01 ||
		v.visitor[0][0] != [2]int32{4587, 1} || v.owner[0][0] != [2]int32{4587, 2} || v.owner[2][2] != [2]int32{2531, 1} {
		t.Fatalf("gifts %+v", v)
	}
	for in, want := range map[float32]int32{0: 0, 199: 0, 200: 1, 999: 3, 1000: 4, 20000: 9} {
		if got := c.level(in); got != want {
			t.Errorf("level of %v: %d, want %d", in, got, want)
		}
	}
	// kind 8, style 0: 10259 fits, 10265 does not; kind 5 is in use already
	h := &homeWorld{style: 10170, furn: map[int32]uproto.FurnitureInfo{1: {Index: 1, Tid: 10265}, 3: {Index: 3, Tid: 10259}, 4: {Index: 4, Tid: 10259},
		5: {Index: 5, Tid: 10262}, 6: {Index: 6, Tid: 10262, Statu: 1}, 7: {Index: 7, Tid: 9884}}}
	h.fixSpecial(c)
	for idx, want := range map[int32]int32{1: 0, 3: 1, 4: 0, 5: 0, 6: 1, 7: 0} {
		if h.furn[idx].Statu != want {
			t.Errorf("furniture %d: %d", idx, h.furn[idx].Statu)
		}
	}
	hosts := s.homeHosts()
	if len(hosts) != 4 || hosts[0].TID != homeTempl || hosts[0].WorldTID != 173 || hosts[3].WorldTID != 180 {
		t.Fatalf("%+v", hosts)
	}
}

// keepAll keeps what ctrlFrames and gateCmds give only once.
func keepAll[K comparable, T any](get func(K) []T) func(K) []T {
	kept := map[K][]T{}
	return func(k K) []T {
		kept[k] = append(kept[k], get(k)...)
		return kept[k]
	}
}

// TestHomeOutside: the maps that are open, their signs, the bad commands.
func TestHomeOutside(t *testing.T) {
	s := exclusiveServer(t, "")
	sent, frames := keepAll(gateCmds(t, s)), keepAll(ctrlFrames(t, s))
	p := exclusivePlayer(s, 1001, 60, 55, 0, 0, 0)
	far := exclusivePlayer(s, 1002, 60, 4, 0, 0, 0)

	open := gnet.NewWriter(16)
	open.I32(2)
	open.I32(55)
	open.I32(56)
	s.onCommonCommand(&uproto.CommonCommand{Cmd: homeFromOpen, P1: 1, Data: open.Bytes()})
	if !s.homeOpen(55) || !s.homeOpen(56) || s.homeOpen(57) || !s.homeOpen(4) {
		t.Fatal("open maps")
	}
	waitFor(t, "the news", func() bool { return len(frames(uproto.TypeChatBroadCast)) == 1 })
	var say uproto.ChatBroadCast
	if say.Decode(gnet.NewReader(frames(uproto.TypeChatBroadCast)[0])) != nil || say.SrcRoleid != homeSayOpen || int32(le32(say.Data, 0)) != 56 {
		t.Fatalf("%+v", say)
	}

	world := gnet.NewWriter(8)
	world.I32(55)
	world.I32(2)
	m := &uproto.SyncHouseInfo{WorldIdAndSize: world.Bytes(), HouseInfoVector: []uproto.HouseInfo{{Id: 9, Statu: 2, OwnerId: 77, OwnerName: []byte("Ann")}, {Id: 8, Statu: 1, Price: 3000}, {Id: 300}}}
	if !s.onHomeCtrl(uproto.TypeSyncHouseInfo, enc(m)) {
		t.Fatal("not taken")
	}
	waitFor(t, "the signs", func() bool { _, n := lastTo(sent(s2cHouseList), p.RoleID); return n == 1 })
	f, _ := lastTo(sent(s2cHouseList), p.RoleID)
	if num(t, f, "size") != 2 { // the 300th has none
		t.Fatalf("%v", f)
	}
	if _, n := lastTo(sent(s2cHouseList), far.RoleID); n != 0 {
		t.Fatal("signs on another map")
	}
	if statu, v, ok := s.homeLua(55, 8); !ok || statu != 1 || v != 1 {
		t.Fatalf("script: %d %d %v", statu, v, ok)
	}

	// a jump to the outdoor maps goes to line 1, when they are open
	point := int32(0)
	if l := s.trans.points[55]; len(l) > 0 {
		point = int32(l[0].ID)
	}
	jump := func(world int32) {
		s.handleTransport(far, gsproto.Obj{{K: "target_world_tid", V: int64(world)}, {K: "transpoint_id", V: int64(point)}})
	}
	if _, _, _, ok := s.trans.target(55, point); !ok {
		t.Fatalf("no landing point %d on 55", point)
	}
	jump(55)
	waitFor(t, "the change of the line", func() bool { return len(frames(uproto.TypePlayerChangeWorld)) == 1 })
	var w uproto.PlayerChangeWorld
	if w.Decode(gnet.NewReader(frames(uproto.TypePlayerChangeWorld)[0])) != nil || w.DstLineID != homeLine || w.WorldTid != 55 || w.Roleid != far.RoleID {
		t.Fatalf("%+v", w)
	}
	s.homes.mu.Lock()
	s.homes.open = map[int32]bool{}
	s.homes.mu.Unlock()
	jump(55)
	waitFor(t, "a refusal", func() bool { return s.Stats()["transport.refused"] == 1 })
	if n := len(frames(uproto.TypePlayerChangeWorld)); n != 1 {
		t.Fatalf("%d changes", n)
	}

	// outside a home these are errors, too long ones are not taken
	bad := func(name string, data ...byte) {
		t.Helper()
		if !s.handleHomeCmd(p, name, append([]byte{0, 0}, data...)) {
			t.Fatalf("%s is not taken", name)
		}
	}
	for _, name := range []string{"home_begin_decoration", "home_end_decoration", "home_kickout_vistor", "home_interaction_end"} {
		bad(name)
	}
	bad("home_interaction", make([]byte, 16)...)
	bad("home_indoor_update", 1, 0, 0, 0)
	bad("enter_home", 1, 2, 3)
	if s.handleHomeCmd(p, "enter_instance", nil) {
		t.Fatal("takes what is not his")
	}
}

// TestHomeSeats: who may sit where, and the end of it.
func TestHomeSeats(t *testing.T) {
	s := exclusiveServer(t, "")
	sent, frames := keepAll(gateCmds(t, s)), keepAll(ctrlFrames(t, s))
	c := s.homeConf()
	tid := int32(0) // two may sit, no vitality
	for id, f := range c.furn {
		if f.places == 2 && f.vital == 0 && (tid == 0 || id < tid) {
			tid = id
		}
	}
	h := &homeWorld{owner: 1001, style: 10170, furn: map[int32]uproto.FurnitureInfo{4: {Index: 4, Tid: tid, Statu: 1}, 5: {Index: 5, Tid: tid}},
		maids: map[int32]homeMaid{0: {10070, 1}}, seats: map[homeSeat]int64{}, name: []byte("Ann")}
	inst := s.instMake(s.instTemplOf(homeTempl), 0, 1, 0, 0, nil, func(i *instWorld) { i.home, i.closeTold = h, true })
	if inst == nil {
		t.Fatal("no copy")
	}
	var ps []*Player
	for i := range int64(4) {
		p := exclusivePlayer(s, 1001+i, 60, 4, 1, 0, 1)
		if s.instLogin(p, inst.id, instLoginType, 0) || !s.instLogin(p, inst.id, loginHome, 0) {
			t.Fatal("the way in")
		}
		s.instEnter(p)
		ps = append(ps, p)
	}
	waitFor(t, "the inside", func() bool { _, n := lastTo(sent(s2cHomeInside), 1004); return n == 1 })
	if f, _ := lastTo(sent(s2cHomeInside), 1004); num(t, f, "size") != 2 || num(t, f, "maid_size") != 1 || num(t, f, "tid") == 0 {
		t.Fatalf("%v", f)
	}
	sits := func() (l []int64) {
		st := s.instSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, who := range h.seats {
			l = append(l, who)
		}
		slices.Sort(l)
		return l
	}
	s.homeSit(ps[0], 5, 0) // put away
	s.homeSit(ps[0], 4, 3) // no such seat
	s.homeSit(ps[0], 9, 0) // no such furniture
	if l := sits(); len(l) != 0 {
		t.Fatalf("%v", l)
	}
	s.homeSit(ps[0], 4, 0)
	s.homeSit(ps[1], 4, 0) // taken
	s.homeSit(ps[1], 4, 2)
	s.homeSit(ps[2], 4, 1) // two at most
	if l := sits(); !slices.Equal(l, []int64{1001, 1002}) {
		t.Fatalf("%v", l)
	}
	s.homeSitEnd(ps[0])
	s.homeSit(ps[2], 4, 1)
	if l := sits(); !slices.Equal(l, []int64{1002, 1003}) {
		t.Fatalf("%v", l)
	}

	// decorating: the owner alone, and it ends when he goes
	s.homeDecorated(1001, 0, 1)
	if !h.decorating {
		t.Fatal("does not decorate")
	}
	s.homeTick(inst) // the visitors go
	waitFor(t, "three leave", func() bool { return len(frames(uproto.TypeInstanceLeave)) == 3 })
	s.instLeave(1002)
	waitFor(t, "a free seat", func() bool {
		f, n := lastTo(sent(s2cHomeSitEnd), 1001)
		return n == 2 && num(t, f, "roleId") == 1002
	})
	ccs := func(cmd int32) (l []uproto.CommonCommand) {
		for _, b := range frames(uproto.TypeCommonCommand) {
			var m uproto.CommonCommand
			if m.Decode(gnet.NewReader(b)) == nil && m.Cmd == cmd {
				l = append(l, m)
			}
		}
		return l
	}
	s.instLeave(1001)
	waitFor(t, "the end of decorating", func() bool { return len(ccs(homeToDecorate)) == 1 })
	if h.decorating {
		t.Fatal("still decorates")
	}

	// the last one goes: a minute, the question, the answer
	s.instLeave(1003)
	s.instLeave(1004)
	waitFor(t, "nobody is there", func() bool { return len(ccs(homeToPreClose)) == 1 })
	for range homeWaitSecs {
		s.homeTick(inst)
	}
	waitFor(t, "ctrl is asked", func() bool {
		l := ccs(homeToClose)
		return len(l) == 1 && uint32(l[0].P2_64) == inst.id && l[0].P1_64 == 1001
	})
	if s.instLogin(ps[0], inst.id, loginHome, 0) {
		t.Fatal("in while ctrl decides")
	}
	s.homeStatus(1001, inst.id, 0) // somebody comes
	if !s.instLogin(ps[0], inst.id, loginHome, 0) {
		t.Fatal("not in after ctrl kept it")
	}
	s.homeStatus(1001, inst.id, 1) // the upkeep is not paid
	s.homeTick(inst)
	if s.homeByOwner(1001) != inst {
		t.Fatal("gone with somebody inside")
	}
	s.instLeave(1001)
	s.homeTick(inst)
	if s.homeByOwner(1001) != nil {
		t.Fatal("still open")
	}
	waitFor(t, "ctrl knows", func() bool { return len(frames(uproto.TypeInstanceDestroy)) == 1 })
}
