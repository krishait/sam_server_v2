package gogs

import (
	"encoding/binary"
	"math"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// campBench is a line with the camp war of the real map and its players.
type campBench struct {
	s      *Server
	t      *testing.T
	frames func(typ uint32) [][]byte
	inst   *instWorld
	book   skillBook
	quests questCounts

	mu   sync.Mutex
	sent map[int64]map[uint16][][]byte
}

func newCampBench(t *testing.T) *campBench {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	b := &campBench{t: t, sent: map[int64]map[uint16][][]byte{}}
	b.s = exclusiveServer(t, bin, b.book.hook, func(s *Server) {
		next := s.combat.link.onEv
		s.combat.link.onEv = func(e skillEvent) {
			if e.op == 0x82 {
				r := &skillR{b: e.body}
				r.u8()
				actor := r.i64()
				b.quests.onPkt(actor, s.spec.Decode(gsproto.S2C, r.bytes(int(r.u32()))))
			}
			next(e)
		}
	})
	b.frames = ctrlFrames(t, b.s)
	b.s.bags.out = func(p *Player, d []byte) {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.sent[p.RoleID] == nil {
			b.sent[p.RoleID] = map[uint16][][]byte{}
		}
		id := binary.LittleEndian.Uint16(d)
		b.sent[p.RoleID][id] = append(b.sent[p.RoleID][id], slices.Clone(d[2:]))
	}
	m := uproto.InstanceCreateReq{From: campCreator, PlatformType: platformCamp, WorldType: campWorldType, TID: campInstTid, CreatorID: 8001,
		Param: (&skillW{}).i32(1).i32(2).i32(0).u32(0).u8(60).b}
	id := b.s.campCreate(&m)
	if id == 0 {
		t.Fatal("no instance")
	}
	st := b.s.instSt()
	st.mu.Lock()
	b.inst = st.byID[id]
	st.mu.Unlock()
	return b
}

// got takes the packets of a kind a player got.
func (b *campBench) got(role int64, id uint16) [][]byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	l := b.sent[role][id]
	delete(b.sent[role], id)
	return l
}

func (b *campBench) join(role int64, camp uint8) *Player {
	b.t.Helper()
	s := b.s
	p := exclusivePlayer(s, role, 90, 2, 0, 0, 0)
	s.world.remove(role)
	p.info.Detail.CampIndex = camp
	if s.instLogin(p, b.inst.id, instLoginType, 0) || s.instLogin(p, b.inst.id, loginBattle, 0) || !s.instLogin(p, b.inst.id, loginCamp, 0) {
		b.t.Fatalf("login of role %d", role)
	}
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	s.instEnter(p)
	waitFor(b.t, "player props", func() bool { a, ok := s.combat.actor(role); return ok && a.known && a.maxHP > 0 })
	return p
}

// npc is the first living monster of a kind in the war.
func (b *campBench) npc(tid uint32) *NPC {
	b.t.Helper()
	n := b.s.npcs
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, o := range n.worlds[b.inst.key].npcs {
		if o.TID == tid && !o.cb.dead {
			return o
		}
	}
	b.t.Fatalf("no monster %d", tid)
	return nil
}

// war is a copy of the state of the war.
func (b *campBench) war() (z campWar, on bool) {
	n := b.s.npcs
	n.mu.Lock()
	defer n.mu.Unlock()
	if r := n.campRegion(b.inst.key); r != nil && r.camp != nil {
		return *r.camp, r.on
	}
	return z, false
}

// told are the statuses ctrl got since the last call.
func (b *campBench) told() (l []int32) {
	time.Sleep(50 * time.Millisecond)
	for _, d := range b.frames(uproto.TypeNotifyCampStatus) {
		var m uproto.NotifyCampStatus
		if m.Decode(gnet.NewReader(d)) != nil || m.InstID != int32(b.inst.id) || m.LineID != b.s.cfg.LineID {
			b.t.Fatalf("NotifyCampStatus %+v", m)
		}
		l = append(l, m.Status)
	}
	return l
}

func (b *campBench) put(p *Player, x, y, z float32) {
	b.s.world.move(p, b.inst.key, x, y, z, 0)
	b.s.combat.sendPos(p.RoleID, b.inst.key, x, y, z, 0)
}

// hit lets one use all skills on another and tells what it cost.
func (b *campBench) hit(from, to *Player) int32 {
	was, _ := b.s.combat.actor(to.RoleID)
	low := was.hp
	v := b.s.world.snap(to)
	b.s.handleCombatCmd(from, "select_target", gsproto.Obj{{K: "id", V: to.RoleID}})
	for _, id := range b.book.ids() {
		b.s.handleCombatCmd(from, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(id)}, {K: "target_id", V: to.RoleID},
			{K: "pos_x", V: v.X}, {K: "pos_y", V: v.Y}, {K: "pos_z", V: v.Z}, {K: "param", V: int8(0)}})
		for range 8 {
			time.Sleep(50 * time.Millisecond)
			now, _ := b.s.combat.actor(to.RoleID)
			low = min(low, now.hp)
		}
	}
	return int32(was.hp - low)
}

// campClock drives the beats of the line by hand, faster than the clock on the wall.
type campClock struct {
	s   *Server
	mu  sync.Mutex
	at  time.Time
	odd bool
}

func newCampClock(s *Server) *campClock {
	c := &campClock{s: s, at: time.Now()}
	s.npcs.clock = func() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }
	return c
}

func (c *campClock) set(t time.Time) { c.mu.Lock(); c.at = t; c.mu.Unlock() }

// run lets d pass, wall of it for every half second.
func (c *campClock) run(d, wall time.Duration, stop func() bool) bool {
	for ; d > 0; d -= npcAIBeat {
		c.set(c.s.npcs.clock().Add(npcAIBeat))
		c.s.npcAIBeat()
		if c.odd = !c.odd; c.odd {
			c.s.npcMoveBeat()
		}
		if stop != nil && stop() {
			return true
		}
		time.Sleep(wall)
	}
	return false
}

func i32s(d []byte) (l []int32) {
	for ; len(d) >= 4; d = d[4:] {
		l = append(l, int32(binary.LittleEndian.Uint32(d)))
	}
	return l
}

// TestCampWar is a round on the real map: the sides, the points, the towers,
// the strong points, the end, the next round and the end of the day.
func TestCampWar(t *testing.T) {
	b := newCampBench(t)
	s, wall := b.s, 2*time.Millisecond
	ck := newCampClock(s)
	red, blue, mate := b.join(8001, 0), b.join(8002, 1), b.join(8003, 1)
	if red.X < 100 || blue.X > -100 || mate.X > -100 {
		t.Fatalf("places %.0f, %.0f, %.0f", red.X, blue.X, mate.X)
	}
	if !ck.run(10*time.Second, wall, func() bool { _, on := b.war(); return on }) {
		t.Fatal("the round does not start")
	}
	if l := b.told(); !slices.Equal(l, []int32{1}) {
		t.Fatalf("ctrl was told %v", l)
	}
	ck.run(3*time.Second, wall, nil)
	z, _ := b.war()
	for _, p := range []*Player{red, blue, mate} {
		l := b.got(p.RoleID, s2cCampPrepare)
		if len(l) != 1 || int64(binary.LittleEndian.Uint64(l[0])) != z.begin || int64(binary.LittleEndian.Uint64(l[0][8:])) != z.end || z.end-z.begin != 2400 {
			t.Fatalf("role %d: times %v, war %+v", p.RoleID, l, z)
		}
		if l := b.got(p.RoleID, s2cCampPoints); len(l) == 0 || !slices.Equal(i32s(l[len(l)-1]), []int32{0, 0, -1}) {
			t.Fatalf("role %d: points %v", p.RoleID, l)
		}
	}

	// the camps are enemies whatever the PK mode is
	x, y, zz := float32(0), float32(0), float32(0)
	if g, ok := s.npcs.groundY(b.inst.key, x, zz); ok {
		y = g
	}
	b.put(red, x, y, zz)
	b.put(blue, x+2, y, zz)
	b.put(mate, x+2, y, zz+1)
	time.Sleep(300 * time.Millisecond)
	if d := b.hit(blue, mate); d > 0 {
		t.Fatalf("the own camp was hit for %d", d)
	}
	for k := 0; b.hit(blue, red) <= 0; k++ {
		if k == 5 {
			t.Fatal("the enemy can not be hit")
		}
	}
	st := s.instSt()
	st.mu.Lock()
	hurt := b.inst.camp.hurt[red.RoleID][blue.RoleID]
	st.mu.Unlock()
	if !hurt {
		t.Error("who hurt the player is not known")
	}
	s.playerDie(red.RoleID, blue.RoleID)
	if z, _ = b.war(); z.points != [2]int32{0, 5} {
		t.Fatalf("points %v after a kill", z.points)
	}
	waitFor(t, "the quest of the camp", func() bool { return b.quests.of(blue.RoleID, 2225) == 1 }) // kill one in the war
	if pkOf(s.detailOf(blue)).value != 0 || s.pkBits(blue)&stateInvader != 0 {
		t.Error("a kill in the war is a murder")
	}
	if _, ok := s.resurrectPay(red, 1); ok {
		t.Error("a revival on the spot")
	}
	s.combat.mu.Lock()
	s.combat.actors[red.RoleID].deathAt = time.Now().Add(-time.Hour)
	s.combat.mu.Unlock()
	s.resurrect(red, true)
	waitFor(t, "alive", func() bool { return !s.isDead(red) })
	if v := s.world.snap(red); v.X < 100 {
		t.Fatalf("back at %.0f %.0f", v.X, v.Z)
	}
	s.playerDie(blue.RoleID, b.npc(10597).ID) // no points for a tower
	if z, _ = b.war(); z.points != [2]int32{0, 5} {
		t.Fatalf("points %v after the hit of a tower", z.points)
	}

	// a tower of the first camp, the strong points, the map window
	n := s.npcs
	n.mu.Lock()
	c, _ := n.campConf()
	n.mu.Unlock()
	s.npcDie(b.npc(c.towers[0][3]).ID, mate.RoleID)
	s.campMined(red, c.spots[0][1])
	s.campMined(mate, c.spots[0][0])
	z, _ = b.war()
	if z.points != [2]int32{0, 155} || z.towers[0][3] != 1 || z.spots != [2][2]int32{{0, 1}, {1, 0}} {
		t.Fatalf("points %v, towers %v, strong points %v", z.points, z.towers, z.spots)
	}
	s.handleCampCmd(mate, "get_camp_war_progress", nil)
	want := make([]int32, 0, 46)
	want = append(want, 36)
	want = append(want, z.towers[0][:]...)
	want = append(want, z.towers[1][:]...)
	want = append(want, 4, 0, 1, 1, 0, 2)
	if l := b.got(mate.RoleID, s2cCampProgress); len(l) != 1 || len(i32s(l[0])) != 45 || !slices.Equal(i32s(l[0])[:43], want) {
		t.Fatalf("progress %v, want %v", l, want)
	}

	// 15 minutes to the end: nobody new
	n.mu.Lock()
	r := n.campRegion(b.inst.key)
	r.camp.notice = 2
	n.mu.Unlock()
	b.told()
	ck.run(4*time.Second, wall, nil)
	if l := b.told(); !slices.Equal(l, []int32{3}) {
		t.Fatalf("ctrl was told %v before the end", l)
	}

	// the general of the first camp dies; the script looks after its 60 seconds
	ck.run(70*time.Second, wall, nil)
	b.got(red.RoleID, s2cCampPoints)
	s.npcDie(b.npc(c.generals[0]).ID, mate.RoleID)
	if l := b.got(red.RoleID, s2cCampPoints); len(l) != 1 || !slices.Equal(i32s(l[0]), []int32{0, 155, 1}) {
		t.Fatalf("the result %v", l)
	}
	s.playerDie(mate.RoleID, red.RoleID)
	if z, _ = b.war(); z.points[0] != 0 || z.winner != 1 || z.status != campOver {
		t.Fatalf("after the result %+v", z)
	}
	if !ck.run(20*time.Second, wall, func() bool { _, on := b.war(); return !on }) {
		t.Fatal("the round does not end")
	}
	if l := b.told(); !slices.Equal(l, []int32{2}) {
		t.Fatalf("ctrl was told %v at the end", l)
	}
	b.got(mate.RoleID, s2cCampProgress)
	s.handleCampCmd(mate, "get_camp_war_progress", nil)
	if l := b.got(mate.RoleID, s2cCampProgress); len(l) != 0 {
		t.Error("the map window without a war")
	}

	// three seconds later the next round, everything stands again
	if !ck.run(10*time.Second, wall, func() bool { _, on := b.war(); return on }) {
		t.Fatal("no next round")
	}
	if l := b.told(); !slices.Equal(l, []int32{1}) {
		t.Fatalf("ctrl was told %v of the next round", l)
	}
	if z, _ = b.war(); z.points != [2]int32{} || z.towers != [2][18]int32{} || z.winner != -1 || z.spots != [2][2]int32{{1, 0}, {0, 1}} {
		t.Fatalf("the next round %+v", z)
	}
	b.npc(c.generals[0])
	b.npc(c.towers[0][3])

	// the end of the day
	ck.set(b.inst.camp.end)
	waitFor(t, "the last seconds", func() bool { st.mu.Lock(); defer st.mu.Unlock(); return b.inst.status == instStatusFinish })
	st.mu.Lock()
	b.inst.timeout = 1
	st.mu.Unlock()
	waitFor(t, "InstanceStatusSync", func() bool { return len(b.frames(uproto.TypeInstanceStatusSync)) == 1 })
	st.mu.Lock()
	b.inst.timeout = 11
	st.mu.Unlock()
	waitFor(t, "sent home", func() bool { return len(b.frames(uproto.TypeInstanceLeave)) >= 3 })
	for _, p := range []*Player{red, blue, mate} {
		s.instLeave(p.RoleID)
	}
	st.mu.Lock()
	b.inst.timeout = 1
	st.mu.Unlock()
	waitFor(t, "InstanceDestroy", func() bool { return len(b.frames(uproto.TypeInstanceDestroy)) == 1 })
}

// TestCampSoldiers: the waves come after a minute, the two armies and the towers
// fight each other and die.
func TestCampSoldiers(t *testing.T) {
	b := newCampBench(t)
	s, n := b.s, b.s.npcs
	ck := newCampClock(s)
	b.join(8001, 0)
	soldiers := map[uint32]int{}
	seen := map[int64]uint32{} // who fights
	look := func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		clear(soldiers)
		for _, o := range n.worlds[b.inst.key].npcs {
			if !o.cb.dead && o.TID >= 10599 && o.TID <= 10602 {
				soldiers[o.TID]++
			}
			if o.ai != nil && isNPCID(o.ai.target) {
				seen[o.ID] = o.TID
				if t2, v := n.find(o.ai.target); v != nil && (t2 == nil || v.Faction == o.Faction) {
					t.Errorf("%d fights its own %d", o.TID, v.TID)
				}
			}
		}
	}
	ck.run(50*time.Second, time.Millisecond, nil)
	if look(); len(soldiers) != 0 || len(seen) != 0 {
		t.Fatalf("before the war: soldiers %v, %d fight", soldiers, len(seen))
	}
	ck.run(20*time.Second, time.Millisecond, nil)
	if look(); soldiers[10599] == 0 || soldiers[10600] == 0 || soldiers[10599] != soldiers[10601] || soldiers[10600] != soldiers[10602] {
		t.Fatalf("the first wave %v", soldiers)
	}
	wave := soldiers[10599] + soldiers[10600]
	dead := s.Stats()["combat.npc_dead"]
	end := time.Now().Add(80 * time.Second)
	for s.Stats()["combat.npc_dead"] < dead+3 && time.Now().Before(end) {
		ck.run(5*time.Second, 40*time.Millisecond, nil)
		look()
	}
	kinds := map[uint32]int{}
	for _, tid := range seen {
		kinds[tid]++
	}
	t.Logf("a wave of %d, alive %v, fought %v, dead %d", wave, soldiers, kinds, s.Stats()["combat.npc_dead"]-dead)
	if s.Stats()["combat.npc_dead"] < dead+3 {
		t.Fatal("nobody dies")
	}
	for _, tid := range []uint32{10599, 10600, 10601, 10602} {
		if kinds[tid] == 0 {
			t.Errorf("soldiers %d do not fight", tid)
		}
	}
}

// TestCampRewards: the camp a player is in, the points of quests, the weekly
// awards; the player code of gs in growthhost does the most of it.
func TestCampRewards(t *testing.T) {
	s, k := growSkillServer(t)
	frames := ctrlFrames(t, s)
	p := growPlayer(s, 8101, 60)
	s.world.markReady(p)
	s.growEnter(p)
	loaded := s.Stats()["task.loaded"]
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > loaded })
	ctrl := func(typ uint32, m interface{ Encode(*gnet.Writer) }) {
		t.Helper()
		w := gnet.NewWriter(64)
		m.Encode(w)
		if !s.onCampCtrl(typ, w.Bytes()) {
			t.Fatalf("%d not taken", typ)
		}
	}
	self := func() int32 {
		if d := k.get("camp_war_self_info"); len(d) == 6 {
			return int32(binary.LittleEndian.Uint32(d[2:]))
		}
		return -100
	}

	// not in a camp: no way in
	s.handleCampCmd(p, "enter_camp", nil)
	if l := frames(uproto.TypeCommonCommand); len(l) != 0 {
		t.Fatal("in without a camp")
	}
	ctrl(uproto.TypeCampSync, &uproto.CampSync{Roleid: p.RoleID, CampID: 2})
	waitFor(t, "the camp", func() bool { return s.detailOf(p).CampIndex == 1 && self() == 1 })
	r, st := s.taskRole(p), s.taskSt()
	st.mu.Lock()
	faction := r.faction
	st.mu.Unlock()
	if faction != 1 {
		t.Fatalf("the quests know camp %d", faction)
	}
	s.handleCampCmd(p, "enter_camp", nil)
	var in uproto.CommonCommand
	if l := frames(uproto.TypeCommonCommand); len(l) != 1 || in.Decode(gnet.NewReader(l[0])) != nil || in.Cmd != commonEnterCamp || in.P1_64 != p.RoleID || in.P1 != 2 {
		t.Fatalf("%d messages, %+v", len(l), in)
	}

	// quests: 50 points for a camp
	for quest, want := range map[uint32]uproto.GAddCampRes{
		2612: {Roleid: p.RoleID, CampID: 1, ResType: 1, ResNum: 50}, 2613: {Roleid: p.RoleID, CampID: 2, ResType: 1, ResNum: 50}} {
		s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(quest).i64(0).b, 0, 0, 0, 0, 0, 0)
		s.taskEventNPC(p, tevCheckAward, (&skillW{}).u32(quest).i64(0).i32(0).b, 0, 0, 0, 0, 0, 0)
		var got uproto.GAddCampRes
		waitFor(t, "points of a quest", func() bool {
			l := frames(uproto.TypeGAddCampRes)
			return len(l) == 1 && got.Decode(gnet.NewReader(l[0])) == nil
		})
		if got != want {
			t.Errorf("quest %d: %+v, want %+v", quest, got, want)
		}
	}

	// the weekly awards
	info := func() (m uproto.GGetCampInfo) {
		t.Helper()
		s.growCmd(p, "get_camp_info", []byte{146, 0}, 0)
		var l [][]byte
		waitFor(t, "the question to ctrl", func() bool { l = frames(uproto.TypeGGetCampInfo); return len(l) == 1 })
		if err := m.Decode(gnet.NewReader(l[0])); err != nil || m.Roleid != p.RoleID {
			t.Fatalf("%v %+v", err, m)
		}
		return m
	}
	reward := func(level uint8) (int32, int) {
		t.Helper()
		k.mu.Lock()
		delete(k.last, "gain_camp_reward_item_re")
		k.mu.Unlock()
		s.growCmd(p, "get_camp_reward", []byte{150, 0, level}, 0)
		time.Sleep(200 * time.Millisecond)
		b := s.bagOf(p)
		b.mu.Lock()
		defer b.mu.Unlock()
		n := 0
		for l := range b.inv {
			for _, it := range b.inv[l].slots {
				if it != nil {
					n += int(it.count)
				}
			}
		}
		if d := k.get("gain_camp_reward_item_re"); len(d) == 7 {
			return int32(binary.LittleEndian.Uint32(d[3:])), n
		}
		return -1, n
	}
	states := func(want ...uint8) {
		t.Helper()
		var l []uint8
		for _, v := range info().RewardsState {
			l = append(l, v.RewardState)
		}
		if !slices.Equal(l, want) {
			t.Fatalf("awards taken %v, want %v", l, want)
		}
	}
	states(0, 0, 0, 0, 0)
	if re, n := reward(1); re == 0 || n != 0 {
		t.Fatalf("an award without points: %d, %d items", re, n)
	}
	s.taskEventNPC(p, tevRepu, (&skillW{}).i32(51).i32(4500).b, 0, 0, 0, 0, 0, 0) // 2000 a level
	waitFor(t, "camp points", func() bool { return s.Stats()["task.reputation"] > 0 })
	time.Sleep(200 * time.Millisecond)
	re1, first := reward(1)
	re2, both := reward(2)
	if re1 != 0 || re2 != 0 || first == 0 || both <= first {
		t.Fatalf("awards: %d and %d, %d and %d items", re1, re2, first, both)
	}
	for _, l := range []uint8{1, 3} { // taken, too few points
		if re, n := reward(l); re == 0 || n != both {
			t.Fatalf("award %d: %d, %d items after %d", l, re, n, both)
		}
	}
	states(1, 1, 0, 0, 0)
	ctrl(uproto.TypeClearCampRewardState, &uproto.ClearCampRewardState{Roleid: p.RoleID})
	time.Sleep(300 * time.Millisecond)
	states(0, 0, 0, 0, 0)
	if re, n := reward(1); re == 0 || n != both { // the points begin anew too
		t.Fatalf("the next week: %d, %d items", re, n)
	}
	ctrl(uproto.TypeCampSync, &uproto.CampSync{Roleid: p.RoleID})
	waitFor(t, "out of the camp", func() bool { return s.detailOf(p).CampIndex == 255 && self() == -1 })
	ctrl(uproto.TypeAllCampScoreSync, &uproto.AllCampScoreSync{CampScores: []uproto.CampScoreInfo{{CampID: 1, WoodScore: 10}, {CampID: 2, MineScore: 7, FruitScore: 9}}})
	if v := s.campRes.Load(); v == nil || *v != [6]int32{10, 0, 0, 0, 7, 9} {
		t.Fatalf("%v", v)
	}
}

// TestCampCross is the way through the cross server: two servers with ctrl, gate
// and gogs, a player of each camp; one leaves, the other is sent home by the end
// of the round.
func TestCampCross(t *testing.T) {
	now, zone := time.Now().UTC(), time.Local // the war is open from noon to midnight
	time.Local = time.FixedZone("war", (15-now.Hour())*3600)
	t.Cleanup(func() { time.Local = zone })
	edit, editCross := platformLine(t), platformLine(t)
	st, detail := platformStore(t)
	roles := [2]int64{65537, 65538}
	platformRole(t, st, detail, "bot1", roles[0], "Alpha")
	platformRole(t, st, detail, "bot2", roles[1], "Beta")
	stCross, _ := platformStore(t)
	central := freeAddr(t)
	cross, _, gateCross := startTestCluster(t, stCross, 100, func(c *ctrl.Config) {
		c.CentralCS, c.CentralCtrlListen = true, central
	}, editCross)
	line, enter, gateHome := startTestCluster(t, st, 2, func(c *ctrl.Config) { c.CentralCtrlAddr = central }, edit)
	waitFor(t, "the scores of the camps", func() bool { return line.Stats()["camp.scores"] > 0 })
	var bots [2]*battleBot
	for i, uid := range []string{"bot1", "bot2"} {
		x := &battleBot{t: t, role: roles[i], regs: make(chan uproto.PlatformRegisterRe, 8), moves: make(chan uproto.ChangeCSRe, 8)}
		x.b, x.s = enter(uid, x.role, x.frame)
		bots[i] = x
		waitFor(t, "self_info", func() bool { return x.s.Snapshot().Self.Known })
	}
	defer func() { bots[0].b.Close(); bots[1].b.Close() }()
	time.Sleep(time.Second)
	for i, x := range bots { // the guild of the player is in this camp
		line.campSet(line.world.Get(x.role), uint8(i)+1)
		if err := x.b.SendRaw([]byte{194, 0}); err != nil { // enter_camp
			t.Fatal(err)
		}
		x.follow(gateCross, 1)
	}
	var inst *instWorld
	for i, x := range bots {
		waitFor(t, "the camp war", func() bool { inst, _ = cross.campOf(x.role); return inst != nil })
		if v := cross.npcs.factionOf(x.role); v != campFaction(i) {
			t.Fatalf("role %d: faction %#x", x.role, v)
		}
		if v := cross.world.snap(cross.world.Get(x.role)); v.WorldTid != inst.key || v.X*float32(1-2*i) < 100 {
			t.Fatalf("role %d at %d (%.0f, %.0f)", x.role, v.WorldTid, v.X, v.Z)
		}
	}
	for _, x := range bots {
		waitFor(t, "the war", func() bool { return x.got("camp_war_prepare") > 0 && x.got("camp_war_pvp_point") > 0 })
	}
	home := func(x *battleBot) {
		t.Helper()
		x.follow(gateHome, 2)
		waitFor(t, "the way back", func() bool { return line.world.Get(x.role) != nil })
		v := line.world.snap(line.world.Get(x.role))
		if v.WorldTid != 10 || math.Abs(float64(v.X+106)) > 1 || math.Abs(float64(v.Z-54)) > 1 {
			t.Errorf("back at %d (%.1f, %.1f)", v.WorldTid, v.X, v.Z)
		}
		if f := line.npcs.factionOf(x.role); f != playerFaction {
			t.Errorf("faction %#x at home", f)
		}
	}
	if err := bots[0].b.SendRaw([]byte{41, 0}); err != nil { // leave_instance
		t.Fatal(err)
	}
	home(bots[0])
	n := cross.npcs
	n.mu.Lock()
	n.activeSpawn(n.worlds[inst.key], 724, false) // the script at the end of the round
	n.mu.Unlock()
	cross.npcFlush()
	home(bots[1])
	waitFor(t, "nobody in the war", func() bool { return !n.anySide() })
}
