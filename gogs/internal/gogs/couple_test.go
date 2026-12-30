package gogs

import (
	"os"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func coupleCmd(s *Server, p *Player, name string, vals gsproto.Obj) {
	s.handleCoupleCmd(p, name, vals, nil)
}

func who(id int64) gsproto.Obj { return gsproto.Obj{{K: "who", V: id}} }

// field of the last command of this kind to a player.
func lastTo(l []sentCmd, role int64) (gsproto.Obj, int) {
	var f gsproto.Obj
	n := 0
	for _, c := range l {
		if c.role == role {
			f = c.f
			n++
		}
	}
	return f, n
}

func num(t *testing.T, f gsproto.Obj, name string) int64 {
	t.Helper()
	v, ok := f.Int(name)
	if !ok {
		t.Fatalf("no %s in %v", name, f)
	}
	return v
}

// TestCoupleConfig: the numbers of COUPLE_CONFIG and the way of the car.
func TestCoupleConfig(t *testing.T) {
	s := exclusiveServer(t, "")
	c := s.coupleConf()
	if c == nil {
		t.Fatal("no config")
	}
	if c.engageItem != 2174 || c.level != 30 || c.marryItem != 2173 || c.marrySkin != 8170 || c.route != 6569 || c.world != 4 ||
		c.cruise != 240*time.Second || c.speed != 1.5 || c.skill != 1260 || c.quest != 1842 || c.title != 84 ||
		c.weddings[0] != (weddingConf{100, 1, 2, 2600, 2, 2600}) || c.weddings[1] != (weddingConf{100, 601, 3, 5200, 3, 4200}) {
		t.Fatalf("%+v", c)
	}
	for in, want := range map[int32]int32{0: 0, 1: 1, 600: 1, 601: 2, 2001: 3, 4001: 4, 8000: 4, 8001: 5, 9000: 5} {
		if got := c.stage(in); got != want {
			t.Errorf("stage of %d: %d, want %d", in, got, want)
		}
	}
	way := s.paradeRoute(4)
	t.Logf("way: %d points, %v ... %v; ends %v", len(way), way[0], way[len(way)-1], c.ends)
	if len(way) < 60 || len(way) > 260 {
		t.Fatalf("%d points", len(way))
	}
	for i := 1; i < len(way); i++ {
		if d := dist2D(way[i-1][0], way[i-1][2], way[i][0], way[i][2]); d > 4 {
			t.Fatalf("%.1f m between %d and %d", d, i-1, i)
		}
	}
}

func TestCooldownData(t *testing.T) {
	at := time.Unix(time.Now().Unix()+100, 5000)
	b := writeCooldown(nil, 0x15, at, 1800000)
	got, most, ok := readCooldown(b, 0x15)
	if !ok || !got.Equal(at) || most != 1800000 || len(b) != 24 {
		t.Fatalf("%v %v %v %d", got, most, ok, len(b))
	}
	b = writeCooldown(b, 7, at, 5)
	b = writeCooldown(b, 0x15, time.Now().Add(-time.Second), 5) // over: goes, the other one stays
	if _, _, ok := readCooldown(b, 0x15); ok || len(b) != 24 {
		t.Fatal("still there")
	}
	if _, most, ok := readCooldown(b, 7); !ok || most != 5 {
		t.Fatal("the other cooldown is lost")
	}
	odd := []byte{1, 2, 3}
	if string(writeCooldown(odd, 1, at, 1)) != string(odd) {
		t.Fatal("changed what it does not know")
	}
}

// TestHug: an invitation, the one who carries, the steps, the end.
func TestHug(t *testing.T) {
	s := exclusiveServer(t, "")
	sent := gateCmds(t, s)
	she := exclusivePlayer(s, 1001, 40, 4, 0, 0, 0)
	he := exclusivePlayer(s, 1002, 40, 4, 3, 0, 0)
	third := exclusivePlayer(s, 1003, 40, 4, 5, 0, 0)
	she.Gender = 1

	invite := func(p *Player, to int64) { coupleCmd(s, p, "bind_player_invite", gsproto.Obj{{K: "invitee", V: to}}) }
	answer := func(p *Player, to int64, param int32) {
		coupleCmd(s, p, "bind_player_invite_reply", gsproto.Obj{{K: "who", V: to}, {K: "param", V: param}})
	}
	invite(she, he.RoleID)
	if f, n := lastTo(sent(232), he.RoleID); n != 1 || num(t, f, "inviter") != she.RoleID {
		t.Fatal("no invitation")
	}
	answer(third, she.RoleID, 0) // was not asked
	answer(he, she.RoleID, 1)
	if f, n := lastTo(sent(233), she.RoleID); n != 1 || num(t, f, "param") != 1 {
		t.Fatal("no refusal")
	}
	answer(he, she.RoleID, 0) // too late
	if s.bindOf(he.RoleID).typ != 0 {
		t.Fatal("bound after a refusal")
	}
	invite(she, he.RoleID)
	answer(he, she.RoleID, 0)
	f, n := lastTo(sent(234), third.RoleID)
	if n != 1 || num(t, f, "mover") != he.RoleID || num(t, f, "follower") != she.RoleID { // the man carries
		t.Fatalf("start: %v (%d)", f, n)
	}
	if a, b := s.bindOf(he.RoleID), s.bindOf(she.RoleID); a.typ != bindCarries || b.typ != bindCarried || b.buddy != he.RoleID {
		t.Fatalf("%+v %+v", a, b)
	}
	if v := s.world.snap(she); v.X != 3 {
		t.Fatalf("she stands at %.1f", v.X)
	}
	st := s.otherState(she)
	if st["state"].(uint64)&stateBind == 0 || st["bindType"] != int8(bindCarried) || st["idBuddy"] != he.RoleID {
		t.Fatalf("state %v", st)
	}
	invite(third, he.RoleID)
	if f, n := lastTo(sent(233), third.RoleID); n != 1 || num(t, f, "param") != bindAnswerBusy {
		t.Fatal("not busy")
	}
	s.handleMountCmd(he, "player_mount", gsproto.Obj{{K: "oper", V: int8(1)}})
	if f, n := lastTo(sent(s2cErrorMessage), he.RoleID); n != 1 || num(t, f, "message") != errMountBound {
		t.Fatalf("mounted in a hug: %v", f)
	}

	// a step of his takes her along; hers does not count
	step := func(p *Player, x float32) {
		b, err := s.spec.Encode(gsproto.C2S, "player_move", map[string]any{"info": map[string]any{"pos_x": x, "pos_y": float32(0), "pos_z": float32(0), "world_tid": int32(4), "use_time": 100, "speed": 100}})
		if err != nil {
			t.Fatal(err)
		}
		s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, Data: b})
	}
	sent(10)
	step(he, 8)
	if v := s.world.snap(she); v.X != 8 {
		t.Fatalf("she stayed at %.1f", v.X)
	}
	moved := map[int64]bool{}
	for _, c := range sent(10) {
		if c.role == third.RoleID {
			moved[num(t, c.f, "id")] = true
		}
	}
	if !moved[he.RoleID] || !moved[she.RoleID] {
		t.Fatalf("the third one saw %v", moved)
	}
	step(she, 30)
	if v := s.world.snap(she); v.X != 8 {
		t.Fatal("she went away")
	}
	s.bindBeat(time.Now())
	if s.bindOf(he.RoleID).typ == 0 {
		t.Fatal("ended by itself")
	}
	coupleCmd(s, she, "bind_player_cancel", nil)
	if _, n := lastTo(sent(235), third.RoleID); n != 2 || s.bindOf(he.RoleID).typ != 0 || s.bindOf(she.RoleID).typ != 0 {
		t.Fatalf("the end: %d", n)
	}

	// a hit, and a jump far away, end it
	for i, end := range []func(){func() { s.bindHit(he.RoleID) }, func() { s.jumpTo(he, 4, 80, 0, 0, 0); s.bindBeat(time.Now()) }, func() { s.leave(he.RoleID) }} {
		invite(he, she.RoleID)
		answer(she, he.RoleID, 0)
		if s.bindOf(she.RoleID).typ != bindCarried {
			t.Fatalf("%d: no hug", i)
		}
		if end(); s.bindOf(she.RoleID).typ != 0 {
			t.Fatalf("%d: still bound", i)
		}
		if s.world.Get(he.RoleID) != nil {
			s.jumpTo(he, 4, 3, 0, 0, 0)
		}
	}
}

// TestSharedMount: invitations and applications, seats, the end for one and for
// all.
func TestSharedMount(t *testing.T) {
	const five, two = 9208, 9652
	s := exclusiveServer(t, "")
	sent := gateCmds(t, s)
	mounted := func(p *Player, id int32) {
		m := s.mountOf(p)
		s.mounts.mu.Lock()
		m.id, m.level = id, 1
		s.mounts.mu.Unlock()
	}
	var ps []*Player
	for i := range 7 {
		ps = append(ps, exclusivePlayer(s, int64(1001+i), 40, 4, float32(i), 0, 0))
	}
	owner := ps[0]
	invite := func(p *Player, to *Player) { coupleCmd(s, p, "bind_ride_invite", who(to.RoleID)) }
	reply := func(p *Player, to *Player, param int32) {
		coupleCmd(s, p, "bind_ride_invite_reply", gsproto.Obj{{K: "who", V: to.RoleID}, {K: "param", V: param}})
	}
	invite(owner, ps[1]) // on foot
	if _, n := lastTo(sent(275), ps[1].RoleID); n != 0 {
		t.Fatal("an invitation without a mount")
	}
	mounted(owner, five)
	if s.rideSeats(owner) != 4 {
		t.Fatalf("%d seats", s.rideSeats(owner))
	}
	for i := 1; i <= 4; i++ {
		invite(owner, ps[i])
		if f, n := lastTo(sent(275), ps[i].RoleID); n != 1 || num(t, f, "who") != owner.RoleID {
			t.Fatal("no invitation")
		}
		if i == 1 {
			invite(owner, ps[i])
			if f, n := lastTo(sent(s2cErrorMessage), owner.RoleID); n != 1 || num(t, f, "message") != errRideAsked {
				t.Fatalf("asked twice: %v", f)
			}
		}
		reply(ps[i], owner, 0)
		if f, n := lastTo(sent(277), ps[6].RoleID); n != 1 || num(t, f, "bind_pos") != int64(i) || num(t, f, "leader") != owner.RoleID {
			t.Fatalf("seat %d: %v", i, f)
		}
	}
	invite(owner, ps[5])
	if f, n := lastTo(sent(s2cErrorMessage), owner.RoleID); n != 1 || num(t, f, "message") != errRideFull {
		t.Fatalf("a fifth guest: %v", f)
	}
	st := s.otherState(ps[2])
	if st["bindType"] != int8(bindGuest) || st["idBuddy"] != owner.RoleID || st["buddyPos"] != int8(2) {
		t.Fatalf("state %v", st)
	}
	s.world.move(owner, 4, 20, 0, 0, 0)
	s.bindFollow(owner, nil)
	if v := s.world.snap(ps[4]); v.X != 20 {
		t.Fatalf("a guest stands at %.1f", v.X)
	}
	// one gets off, another one takes the free seat by an application
	coupleCmd(s, ps[2], "bind_ride_cancel", nil)
	if f, n := lastTo(sent(281), ps[6].RoleID); n != 1 || num(t, f, "member_id") != ps[2].RoleID || num(t, f, "bind_pos") != 2 {
		t.Fatalf("off: %v", f)
	}
	coupleCmd(s, ps[5], "bind_ride_apply", who(owner.RoleID))
	if _, n := lastTo(sent(278), owner.RoleID); n != 1 {
		t.Fatal("no application")
	}
	coupleCmd(s, owner, "bind_ride_apply_reply", gsproto.Obj{{K: "who", V: ps[5].RoleID}, {K: "param", V: int32(1)}})
	if _, n := lastTo(sent(279), ps[5].RoleID); n != 1 {
		t.Fatal("no refusal")
	}
	coupleCmd(s, ps[5], "bind_ride_apply", who(owner.RoleID))
	coupleCmd(s, owner, "bind_ride_apply_reply", gsproto.Obj{{K: "who", V: ps[5].RoleID}, {K: "param", V: int32(0)}})
	if b := s.bindOf(ps[5].RoleID); b.seat != 2 {
		t.Fatalf("%+v", b)
	}
	// the owner gets off: all do
	sent(281)
	s.handleMountCmd(owner, "player_mount", gsproto.Obj{{K: "oper", V: int8(0)}})
	if _, n := lastTo(sent(281), ps[6].RoleID); n != 5 {
		t.Fatalf("%d got off", n)
	}
	for _, p := range ps {
		if s.bindOf(p.RoleID).typ != 0 {
			t.Fatalf("%d still bound", p.RoleID)
		}
	}
	mounted(ps[6], two)
	invite(ps[6], ps[1])
	reply(ps[1], ps[6], 0)
	if s.bindOf(ps[1].RoleID).seat != 1 || s.bindOf(ps[6].RoleID).typ != bindOwner {
		t.Fatal("the mount for two")
	}
	sent(281)
	s.leave(ps[1].RoleID) // the last guest leaves the game
	if l := sent(281); s.bindOf(ps[6].RoleID).typ != 0 || len(l) == 0 {
		t.Fatal("bound to nobody")
	}
}

// TestWeddingParade: the two are married, the car, the scene data of the map,
// one who comes back, the end.
func TestWeddingParade(t *testing.T) {
	s := exclusiveServer(t, "")
	sent := gateCmds(t, s)
	he := exclusivePlayer(s, 1001, 40, 4, -15, 15, -90)
	she := exclusivePlayer(s, 1002, 40, 4, -15, 15, -89)
	guest := exclusivePlayer(s, 1003, 40, 4, -15, 15, -80)
	she.Gender = 1
	he.Name, she.Name = []byte{'H', 0, 'e', 0}, []byte{'A', 0, 'n', 0}
	s.weddingStart(&uproto.FormMarriageRelation{MarryId: 7, MarryStatus: marryMarried, Roleid: he.RoleID, SpouseId: she.RoleID, WeddingIndex: 1})
	if f, n := lastTo(sent(270), guest.RoleID); n != 1 || num(t, f, "husband") != he.RoleID || num(t, f, "status") != marryMarried {
		t.Fatalf("the news: %v", f)
	}
	starts := sent(185)
	if len(starts) < 2 {
		t.Fatalf("%d starts", len(starts))
	}
	for _, c := range starts {
		if num(t, c.f, "GroomId") != he.RoleID || num(t, c.f, "BrideId") != she.RoleID || num(t, c.f, "WeddingIndex") != 1 {
			t.Fatalf("start %v", c.f)
		}
	}
	for id, want := range map[int32]int32{sceneWedding: 2, sceneWeddingRole: int32(he.RoleID), sceneWeddingWife: int32(she.RoleID)} {
		if got := s.sceneData(4, id); got != want {
			t.Fatalf("scene data %d: %d, want %d", id, got, want)
		}
	}
	if s.npcs.ext.wedding != [2]string{"An", "He"} {
		t.Fatalf("names %v", s.npcs.ext.wedding)
	}
	way := s.paradeRoute(4)
	begin := s.couples.pair.start
	s.cruiseBeat(begin.Add(10 * time.Second))
	if v := s.world.snap(he); v.X != way[10][0] || v.Z != way[10][2] || s.world.snap(she).X != v.X {
		t.Fatalf("after 10 s at %.1f %.1f, want %v", v.X, v.Z, way[10])
	}
	if st := s.otherState(he); st["state"].(uint64)&stateParade == 0 {
		t.Fatal("no state")
	}
	if !s.carried(he.RoleID) {
		t.Fatal("he can walk away")
	}
	// she loses the connection and is back
	info := she.info
	s.leave(she.RoleID)
	if v := s.world.snap(she); v.Z != s.coupleConf().ends[1][2] {
		t.Fatalf("saved at %.1f", v.Z)
	}
	she = exclusivePlayer(s, 1002, 40, 4, -15, 15, -98)
	she.Gender, she.info = 1, info
	s.marryInfo(&uproto.MarryInfoNotify{MarryId: 7, MarryStatus: marryMarried, SpouseId: he.RoleID, Roleid: she.RoleID, Intimacy: 601, WeddingIndex: 1})
	if !s.cruising(she.RoleID) {
		t.Fatal("she is not in the car again")
	}
	s.cruiseBeat(begin.Add(time.Duration(len(way)) * time.Second))
	stop := false
	for _, c := range sent(186) {
		stop = stop || num(t, c.f, "stop_move") == 1
	}
	if !stop {
		t.Fatal("the car does not stop")
	}
	s.cruiseBeat(begin.Add(241 * time.Second))
	if s.cruising(he.RoleID) || s.cruising(she.RoleID) {
		t.Fatal("still in the car")
	}
	if v, w := s.world.snap(he), s.world.snap(she); v.Z != -97 || w.Z != -98 {
		t.Fatalf("they stand at %.1f and %.1f", v.Z, w.Z)
	}
	if _, n := lastTo(sent(187), guest.RoleID); n < 2 {
		t.Fatalf("%d ends", n)
	}
}

// TestHugQuest: a quest of a hugging couple (1784 of the one who carries, 1785
// of the other) in the dance hall. Its bubble comes at one of eight places,
// waits for the couple, bursts and gives both the buff the quest counts; after
// the third one both have 350 more intimacy (ctrl adds it).
func TestHugQuest(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	s := exclusiveServer(t, bin)
	const world = 10
	he, she := exclusivePlayer(s, 1001, 60, world, 13, 110, 104), exclusivePlayer(s, 1002, 60, world, 14, 110, 104)
	she.Gender = 1
	both := []*Player{he, she}
	for i, p := range both {
		s.combatEnter(p)
		s.marryInfo(&uproto.MarryInfoNotify{Roleid: p.RoleID, MarryId: 5, MarryStatus: marryMarried, SpouseId: both[1-i].RoleID, Intimacy: 601})
	}
	waitFor(t, "player props", func() bool {
		a, _ := s.combat.actor(1001)
		b, _ := s.combat.actor(1002)
		return a.maxHP > 0 && b.maxHP > 0
	})
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] == 2 })
	give := func() {
		s.taskEventNPC(he, tevCheckDeliver, (&skillW{}).u32(1784).i64(0).b, 0, 0, 0, 0, 0, 0)
		s.taskEventNPC(she, tevCheckDeliver, (&skillW{}).u32(1785).i64(0).b, 0, 0, 0, 0, 0, 0)
	}
	has := func(p *Player, quest int32) bool {
		got := make(chan uint8, 1)
		s.questAsk(p.RoleID, quest, func(v uint8) { got <- v })
		return <-got&questHas != 0
	}
	give()
	if has(he, 1784) || has(she, 1785) {
		t.Fatal("quests without a hug")
	}
	coupleCmd(s, she, "bind_player_invite", gsproto.Obj{{K: "invitee", V: he.RoleID}})
	coupleCmd(s, he, "bind_player_invite_reply", gsproto.Obj{{K: "who", V: she.RoleID}, {K: "param", V: int32(0)}})
	give()
	if !has(he, 1784) || !has(she, 1785) {
		t.Fatal("no quests")
	}

	n := s.npcs
	n.mu.Lock()
	var lamps []int64 // they shoot at the couple, a hit ends the hug
	for id, o := range n.world(world).npcs {
		if o.TID == 8162 {
			lamps = append(lamps, id)
		}
	}
	n.mu.Unlock()
	for _, id := range lamps {
		s.npcRemove(id)
	}
	bubbles := map[int64]bool{}
	for end := time.Now().Add(40 * time.Second); s.Stats()["couple.intimacy"] < 2; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d bubbles, quests %v %v, intimacy %d", len(bubbles), has(he, 1784), has(she, 1785), s.Stats()["couple.intimacy"])
		}
		s.regionBeat()
		s.npcMoveBeat()
		s.npcAIBeat()
		n.mu.Lock()
		var at *NPC
		for _, o := range n.world(world).npcs {
			if o.owner != 0 && !o.cb.dead {
				at = o
				o.cb.refresh = 100 * time.Millisecond
			}
		}
		n.mu.Unlock()
		if at == nil || bubbles[at.ID] {
			continue
		}
		bubbles[at.ID] = true
		if at.owner != she.RoleID {
			t.Fatalf("a bubble of %d", at.owner)
		}
		for _, p := range both {
			s.world.move(p, world, at.X+1, at.Y, at.Z, 0)
			s.combat.sendPos(p.RoleID, world, at.X+1, at.Y, at.Z, 0)
			s.refreshNPCs(p)
		}
	}
	if has(he, 1784) || has(she, 1785) {
		t.Fatal("the quests are not done")
	}
	t.Log(len(bubbles), "bubbles")
}

func TestMarryInfoIgnoredOnCentralLine(t *testing.T) {
	s := New(DefaultConfig())
	p := &Player{
		RoleID:  20578304,
		visible: map[int64]bool{},
		info: &roleData{
			MarryId:     327682,
			MarryStatus: marryMarried,
			SpouseId:    20971520,
			Detail:      uproto.RoleDetail{CurTitle: 84},
		},
	}
	s.world.players[p.RoleID] = p
	// Mark this line as a central (cross) line before calling marryInfo.
	s.couples.once.Do(func() {})
	s.couples.central = true
	s.couples.conf = &coupleConf{title: 84}

	before := s.coupleOf(p)
	if before.id != 327682 || before.status != marryMarried || before.spouse != 20971520 {
		t.Fatalf("unexpected initial coupleState: %+v", before)
	}
	beforeCount := s.Stats()["couple.info"]

	s.marryInfo(&uproto.MarryInfoNotify{
		Roleid:       p.RoleID,
		MarryStatus:  marrySingle,
		WeddingIndex: -1,
	})

	after := s.coupleOf(p)
	if after.id != 327682 || after.status != marryMarried || after.spouse != 20971520 {
		t.Fatalf("central line marryInfo mutated coupleState: %+v", after)
	}
	if s.detailOf(p).CurTitle != 84 {
		t.Fatalf("central line marryInfo changed CurTitle to %d", s.detailOf(p).CurTitle)
	}
	if s.Stats()["couple.info"] != beforeCount {
		t.Fatalf("central line marryInfo incremented couple.info: %d -> %d", beforeCount, s.Stats()["couple.info"])
	}
}
