package gogs

import (
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/gsproto"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// TestBloodArena is the blood arena from the registration to the way back, two
// players: the first section, the buffs, a death, the last section; then once
// more with one who loses the connection and comes back, to a defeat; and one
// where somebody does not come.
func TestBloodArena(t *testing.T) {
	gh := os.Getenv("GOGS_GROWTHHOST")
	if gh == "" {
		t.Skip("GOGS_GROWTHHOST not set")
	}
	base := platformLine(t)
	st, detail := platformStore(t)
	roles := [2]int64{65537, 65538}
	uids := [2]string{"bot1", "bot2"}
	platformRole(t, st, detail, uids[0], roles[0], "Alpha")
	platformRole(t, st, detail, uids[1], roles[1], "Beta")
	// the ladder: a player and robots in turn
	platformRole(t, st, detail, "bot3", 65539, "Gamma")
	robot := int64(ladderNpcFlag)<<32 | 2604
	if err := st.WriteTx(func(tx *store.Tx) error {
		top := uproto.TopTable{Id: 8001}
		for i := range int64(100) {
			it := uproto.TopItem{Roleid: 65539, Prof: 1}
			if i%2 == 1 {
				it = uproto.TopItem{Roleid: robot + i<<32, Prof: 1, Gender: 1}
			}
			top.Items = append(top.Items, it)
		}
		return tx.Put("intimetop", uproto.KeyI32(8001), enc(&top))
	}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	last := map[string]gsproto.Obj{}
	testOnS2C = func(m *gsproto.Msg) {
		mu.Lock()
		last[m.Name] = m.Fields
		mu.Unlock()
	}
	defer func() { testOnS2C = nil }()
	field := func(name, key string) any {
		mu.Lock()
		defer mu.Unlock()
		v, _ := last[name].Get(key)
		return v
	}
	line, enter, _ := startTestCluster(t, st, 2, func(c *ctrl.Config) { c.BloodMemberCount = 2 }, func(c *Config) { base(c); c.GrowthHost = gh })
	waitFor(t, "the arena in ctrl", func() bool { return line.Stats()["instance.registered"] > 0 })
	var bots [2]*battleBot
	for i, uid := range uids {
		x := &battleBot{t: t, role: roles[i], regs: make(chan uproto.PlatformRegisterRe, 8), asks: make(chan uproto.PlatformTeamInvite, 8)}
		x.b, x.s = enter(uid, x.role, x.frame)
		bots[i] = x
		waitFor(t, "self_info", func() bool { return x.s.Snapshot().Self.Known })
	}
	defer func() { bots[0].b.Close(); bots[1].b.Close() }()
	time.Sleep(time.Second)

	// Tuesday, Thursday and Saturday from 05:00
	clock := func(day int) {
		d := time.Date(2026, 12, day, 12, 0, 0, 0, time.Local)
		instNow = func() time.Time { return d }
	}
	defer func() { instNow = time.Now }()
	clock(25)
	register := func(x *battleBot, team int64) int32 {
		t.Helper()
		if err := x.b.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: x.role, PlatformType: platformBlood, TID: bloodTestTid, TeamID: team}); err != nil {
			t.Fatal(err)
		}
		return platformWaitFor(t, "the answer to the registration", x.regs).Retcode
	}
	if code := register(bots[0], 0); code != errInstClosedTime {
		t.Errorf("registration on Friday: %d", code)
	}
	clock(24)

	var inst *instWorld
	var f *battleField
	p := func(i int) *Player { return line.world.Get(roles[i]) }
	lock := func(do func()) { line.instSt().mu.Lock(); defer line.instSt().mu.Unlock(); do() }
	status := func() (v int) { lock(func() { v = f.status }); return }
	player := func(i int) (v battlePlayer) { lock(func() { v = *f.players[roles[i]] }); return }
	hurry := func(secs int) { lock(func() { f.timeout = min(f.timeout, secs) }) }
	have := func(i int, tid int32) int64 {
		b := line.bagOf(p(i))
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.itemCount(tid)
	}
	until := func(what string, want int) {
		t.Helper()
		for end := time.Now().Add(12 * time.Second); status() != want; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: status %d, want %d", what, status(), want)
			}
		}
	}
	atEntry := func(i int) bool {
		x, _, z, _, ok := line.bloodEntry(inst, 0)
		v := line.world.snap(p(i))
		return ok && dist2D(v.X, v.Z, x, z) < 3.5
	}
	foes := func() (l []int64) {
		lock(func() {
			for id, foe := range f.blood.foes {
				if !foe.dead {
					l = append(l, id)
				}
			}
		})
		return
	}
	full := func(i int) { line.combat.link.send(0x09, (&skillW{}).i64(roles[i]).f32(1)) }
	put := func(i int, x, y, z float32) {
		line.world.move(p(i), inst.key, x, y, z, 0)
		line.combat.sendPos(roles[i], inst.key, x, y, z, 0)
	}
	away := func(i int) { // out of the sight of the defenders
		x, y, z, _, _ := line.bloodEntry(inst, 0)
		put(i, x-10, y, z)
	}
	near := func(i int) { // a player goes to the defenders, the other one away from them
		o := line.npcs.get(roles[0], foes()[0])
		line.npcs.mu.Lock()
		x, y, z := o.X, o.Y, o.Z
		line.npcs.mu.Unlock()
		put(i, x+1, y, z)
		away(1 - i)
	}
	// kill ends the fight with one of them, by the skills of a player.
	kill := func(i int, id int64) {
		t.Helper()
		line.combat.link.send(0x09, (&skillW{}).i64(id).f32(0.001))
		o := line.npcs.get(roles[i], id)
		if o == nil {
			t.Fatalf("defender %d is not in sight", id)
		}
		for end := time.Now().Add(30 * time.Second); ; {
			if a, ok := line.combat.actor(id); !ok || a.dead || a.known && a.hp <= 0 {
				return
			}
			if a, _ := line.combat.actor(roles[i]); a.hp < a.maxHP/2 { // it hits back
				full(i)
			}
			if a, _ := line.combat.actor(id); a.hp > a.maxHP/2 {
				line.combat.link.send(0x09, (&skillW{}).i64(id).f32(0.001))
			}
			dead := false
			line.npcs.mu.Lock()
			dead = o.cb.dead
			x, y, z := o.X, o.Y, o.Z
			line.npcs.mu.Unlock()
			if dead {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("defender %d lives", id)
			}
			put(i, x+1, y, z)
			line.handleCombatCmd(p(i), "select_target", gsproto.Obj{{K: "id", V: id}})
			for _, skill := range []uint16{53, 54, 1731} {
				line.handleCombatCmd(p(i), "cast_skill", gsproto.Obj{{K: "skill_id", V: skill}, {K: "target_id", V: id},
					{K: "pos_x", V: x}, {K: "pos_y", V: y}, {K: "pos_z", V: z}, {K: "param", V: int8(0)}})
				time.Sleep(300 * time.Millisecond)
			}
		}
	}
	// award is how many of an item some sections give.
	award := func(tid int32, sections ...int) (n int64) {
		for _, i := range sections {
			for _, a := range f.blood.cfg.sections[i-1].awards {
				if a.kind == 0 && a.item == tid {
					n += int64(a.num)
				}
			}
		}
		return n
	}
	begin := func(team int64) { // by themselves, or the leader for the team
		t.Helper()
		for i, x := range bots {
			if i == 0 || team == 0 {
				if code := register(x, team); code != 0 {
					t.Fatalf("registration of team %d: %d", team, code)
				}
			} else if re := platformWaitFor(t, "the answer to the member", x.regs); re.Retcode != 0 {
				t.Fatalf("registration of the member: %+v", re)
			}
		}
		for _, x := range bots {
			ask := platformWaitFor(t, "the question", x.asks)
			if err := x.b.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Roleid: x.role, PlatformType: platformBlood, TID: ask.TID, WaitTeamID: ask.WaitTeamID}); err != nil {
				t.Fatal(err)
			}
		}
		for i, x := range bots {
			waitFor(t, "the arena", func() bool { inst, f = line.battleOf(x.role); return f != nil && p(i) != nil })
			if err := x.b.ConfirmEnterWorld(); err != nil {
				t.Fatal(err)
			}
		}
	}

	begin(0)
	if inst.t.id != bloodTestTid || f.blood == nil || f.teams[0] == 0 || len(f.blood.defenders) != 24 {
		t.Fatalf("in %d, team %v", inst.t.id, f.teams)
	}
	until("everybody is here", battleStart)
	if v, ok := line.instWorldStatus(p(0), inst.key); !ok || v["worldType"] != bloodWorldType || v["param2"].(int) < 3590 {
		t.Errorf("world_status %v", v)
	}
	for i, x := range bots {
		waitFor(t, "blood_start", func() bool { return x.got("blood_start") == 1 })
		waitFor(t, "the seal", func() bool { return line.sealOf(roles[i]) != 0 })
		if !atEntry(i) {
			t.Errorf("role %d is not at the entry", x.role)
		}
		if v := player(i).blood.stats; v.hp <= 0 || v.high < v.low || v.low <= 0 || v.def <= 0 || v.fight <= 0 {
			t.Errorf("values of role %d: %+v", x.role, v)
		}
	}
	l := foes()
	if len(l) != 3 {
		t.Fatalf("%d defenders", len(l))
	}
	kinds := map[bool]int{}
	for _, id := range l {
		var foe bloodFoe
		var d uproto.InfoForPVPLadder
		var want fightStats
		lock(func() {
			foe = *f.blood.foes[id]
			d, want = f.blood.defenders[foe.i], f.blood.cfg.sections[0].power(f.rival(foe.i))
		})
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			a, ok := line.combat.actor(id)
			if ok && a.known && a.seal != 0 {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("defender %d in skillhost: %v %+v, status %d", foe.tid, ok, a, status())
			}
		}
		a, _ := line.combat.actor(id)
		if a.hp != want.hp || a.maxHP != want.hp {
			t.Errorf("defender %d: %d/%d HP, want %d", foe.tid, a.hp, a.maxHP, want.hp)
		}
		o := line.npcs.get(roles[0], id)
		if o == nil {
			t.Fatalf("defender %d is not in sight", foe.tid)
		}
		if ladderRobot(d.Roleid) != (o.shadow == nil) || ladderRobot(d.Roleid) != (foe.tid >= 9945) {
			t.Errorf("defender %#x is monster %d, a copy: %v", d.Roleid, foe.tid, o.shadow != nil)
		}
		kinds[o.shadow != nil]++
	}
	t.Logf("copies and robots: %v; %v", kinds, field("blood_start", "npcinfo"))

	until("the first section", battleOpen)
	waitFor(t, "no seals", func() bool {
		for _, id := range append(foes(), roles[:]...) {
			if a, _ := line.combat.actor(id); a.seal != 0 {
				return false
			}
		}
		return true
	})
	l = foes()
	for _, id := range l[1:] { // three at once are too much for him
		line.npcDie(id, roles[0])
	}
	near(0) // they attack who comes within 20 m
	platformUntil(t, "a defender attacks", 15*time.Second, func() bool {
		for _, id := range roles { // it may have seen the other one first
			if a, _ := line.combat.actor(id); a.hp < a.maxHP {
				return true
			}
		}
		return false
	})
	full(0)
	full(1)
	kill(0, l[0])
	until("the first section is over", bloodChoose)
	for i, x := range bots {
		waitFor(t, "blood_buff_choose", func() bool { return x.got("blood_buff_choose") == 1 })
		if n := x.got("blood_kill_info"); n != 3 {
			t.Errorf("%d defenders reported dead", n)
		}
		waitFor(t, "the award", func() bool { return have(i, 2526) == 10 && have(i, 2551) == 3 && x.got("blood_pass_data") > 0 })
		if b := player(i).blood; b.tokens != 4 || b.pass != 1 || !atEntry(i) {
			t.Errorf("after the first section: %+v", b)
		}
	}
	if v := player(0); v.npcKills != 3 {
		t.Errorf("%d defenders killed", v.npcKills)
	}
	d := line.detailOf(p(0)).BloodData
	if len(d) != 20 || le32(d, 4) != 1 || le32(d, 12) != 1 {
		t.Errorf("BloodData % x", d)
	}

	// a buff for the tokens, another one for crystals
	lock(func() { f.players[roles[0]].blood.tokens = 9 })
	line.addBindCash(p(1), 100, cashReason{typ: cashInstance, id: 1}, bindFromInstance)
	offer := player(0).blood.offer
	buy := func(i int, id int32) any {
		t.Helper()
		k := bots[i].got("blood_buff_buy_re")
		if err := bots[i].b.Send("blood_buff_buy", map[string]any{"buffid": id, "cost": 0}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "blood_buff_buy_re", func() bool { return bots[i].got("blood_buff_buy_re") > k })
		return field("blood_buff_buy_re", "isSucceed")
	}
	if v := fmt.Sprint(buy(0, 1)); v != "0" {
		t.Errorf("a buff nobody offered: %v", v)
	}
	if v := fmt.Sprint(buy(0, offer[0].id)); v != "1" || player(0).blood.tokens != 9-offer[0].price {
		t.Errorf("the first buff: %v, %d tokens", v, player(0).blood.tokens)
	}
	if v := fmt.Sprint(buy(0, offer[1].id)); v != "0" {
		t.Errorf("a second buff: %v", v)
	}
	lock(func() { f.players[roles[1]].blood.tokens = 1 })
	offer = player(1).blood.offer
	if v := fmt.Sprint(buy(1, offer[4].id)); v != "1" || player(1).blood.tokens != 0 {
		t.Errorf("a buff for crystals: %v", v)
	}
	b := line.bagOf(p(1))
	b.mu.Lock()
	if want := 100 - 20*(offer[4].price-1); b.bindCash != want {
		t.Errorf("%d crystals left, want %d", b.bindCash, want)
	}
	b.mu.Unlock()
	for _, x := range bots {
		if err := x.b.Send("blood_ready", nil); err != nil {
			t.Fatal(err)
		}
	}
	until("everybody is ready", battleStart)
	away(0)
	hurry(1)
	until("the second section", battleOpen)

	// one falls: alive again for the next section
	full(0)
	fall := func(i int) { // the defenders kill one
		t.Helper()
		near(i)
		sent := time.Time{}
		for end := time.Now().Add(20 * time.Second); !line.isDead(p(i)); time.Sleep(20 * time.Millisecond) {
			if a, _ := line.combat.actor(roles[i]); a.hp > 200 && time.Since(sent) > 2*time.Second {
				line.combat.link.send(0x09, (&skillW{}).i64(roles[i]).f32(0.001))
				sent = time.Now()
			}
			if time.Now().After(end) {
				t.Fatalf("role %d lives", roles[i])
			}
		}
	}
	fall(1)
	waitFor(t, "the news of the death", func() bool { return bots[1].got("blood_kill_info") == 4 })
	line.resurrect(p(1), true)
	if v := player(1); v.deaths != 1 || !v.blood.fell || !line.isDead(p(1)) || bots[1].got("resurrect_info") != 0 {
		t.Errorf("after the death: %+v", v.blood)
	}
	for _, id := range foes() {
		line.npcDie(id, roles[0])
	}
	until("the second section is over", bloodChoose)
	waitFor(t, "the one who fell is alive", func() bool {
		a, _ := line.combat.actor(roles[1])
		return !a.dead && a.known && a.hp == int32(float32(a.maxHP)*0.1+0.5)
	})
	if v := player(1).blood; v.tokens != 2 || v.pass != 3 || v.fell || !atEntry(1) || bots[1].got("player_revival") != 1 {
		t.Errorf("after the second section: %+v", v)
	}

	// the last section
	lock(func() { f.blood.section = 7 })
	hurry(1)
	until("the last section is near", battleStart)
	hurry(1)
	until("the last section", battleOpen)
	for _, id := range foes() {
		line.npcDie(id, roles[1])
	}
	until("the end", battleDone)
	home := func(i int) {
		t.Helper()
		platformUntil(t, "the way back", 20*time.Second, func() bool {
			_, in := line.battleOf(roles[i])
			return in == nil && p(i) != nil && line.world.snap(p(i)).WorldTid == 10
		})
		_ = bots[i].b.ConfirmEnterWorld()
		if v := line.world.snap(p(i)); math.Abs(float64(v.X+106)) > 1 || math.Abs(float64(v.Z-54)) > 1 {
			t.Errorf("back at %.1f, %.1f", v.X, v.Z)
		}
		waitFor(t, "full HP", func() bool {
			a, ok := line.combat.actor(roles[i])
			return ok && a.known && !a.dead && a.hp == a.maxHP && a.seal == 0
		})
	}
	for i, x := range bots {
		waitFor(t, "the result", func() bool { return x.got("blood_result") == 1 })
		waitFor(t, "the last award", func() bool { return have(i, 2552) == award(2552, 2, 8) })
	}
	if v := fmt.Sprint(field("blood_result", "pass")); v != "8" {
		t.Errorf("passed %v", v)
	}
	if v := fmt.Sprint(field("instance_leave_time_notify", "reason")); v != fmt.Sprint(battleWon) {
		t.Errorf("reason %v", v)
	}
	lock(func() {
		for _, pl := range inst.players {
			pl.kick = 1 // not 10 s
		}
	})
	home(0)
	home(1)
	waitFor(t, "the end of the arena", func() bool { hurry(0); lock(func() { f.empty = 60 }); return line.instOfKey(inst.key) == nil })

	begin(f.teams[0]) // the team of the arena stays together
	until("everybody is here again", battleStart)
	away(0)
	hurry(1)
	until("the first section again", battleOpen)
	full(0)
	fall(1)
	full(0)
	bots[1].b.Close()
	waitFor(t, "the lost one gone", func() bool { return p(1) == nil })
	time.Sleep(300 * time.Millisecond)
	bots[1].b, bots[1].s = enter(uids[1], roles[1], bots[1].frame)
	full(0)
	waitFor(t, "back in the arena", func() bool { in, _ := line.battleOf(roles[1]); return in == inst })
	waitFor(t, "sealed until the next section", func() bool { return line.sealOf(roles[1]) != 0 })
	if status() != battleOpen {
		t.Fatalf("status %d", status())
	}
	fall(0)
	until("the defeat", battleDone)
	waitFor(t, "the result", func() bool { return bots[0].got("blood_result") == 2 })
	if v := fmt.Sprint(field("blood_result", "pass")); v != "0" {
		t.Errorf("passed %v in the defeat", v)
	}
	if err := bots[0].b.SendRaw([]byte{41, 0}); err != nil { // leave_instance
		t.Fatal(err)
	}
	home(0)
	if n, want := have(0, 2526), award(2526, 1, 2); n != want { // once a day
		t.Errorf("%d of the first award after a defeat, want %d", n, want)
	}
	home(1)

	// one is not there when it begins: everybody goes home
	begin(f.teams[0])
	lock(func() { // before the first second is over
		f.order = append(f.order, 65540)
		f.players[65540] = &battlePlayer{info: uproto.InstanceRoleInfo{Name: utf16le("Del")}}
	})
	hurry(2)
	waitFor(t, "who is missing", func() bool { return bots[0].got("blood_player_not_login") == 1 })
	if v := fmt.Sprint(field("blood_player_not_login", "items")); !strings.Contains(v, "Del") {
		t.Errorf("missing: %s", v)
	}
	home(0)
	home(1)
	if status() != battleClosing || bots[0].got("blood_start") != 4 {
		t.Errorf("status %d, %d sections begun", status(), bots[0].got("blood_start"))
	}
}

// TestBloodAlone: one player (blood_member_count 1) and no ladder yet, all
// defenders are robots.
func TestBloodAlone(t *testing.T) {
	gh := os.Getenv("GOGS_GROWTHHOST")
	if gh == "" {
		t.Skip("GOGS_GROWTHHOST not set")
	}
	base := platformLine(t)
	st, detail := platformStore(t)
	const role = int64(65537)
	platformRole(t, st, detail, "bot1", role, "Alpha")
	line, enter, _ := startTestCluster(t, st, 2, func(c *ctrl.Config) { c.BloodMemberCount = 1 }, func(c *Config) { base(c); c.GrowthHost = gh })
	waitFor(t, "the arena in ctrl", func() bool { return line.Stats()["instance.registered"] > 0 })
	open := time.Date(2026, 12, 26, 5, 0, 0, 0, time.Local) // Saturday
	instNow = func() time.Time { return open }
	defer func() { instNow = time.Now }()
	x := &battleBot{t: t, role: role, regs: make(chan uproto.PlatformRegisterRe, 8), asks: make(chan uproto.PlatformTeamInvite, 8)}
	x.b, x.s = enter("bot1", role, x.frame)
	defer x.b.Close()
	waitFor(t, "self_info", func() bool { return x.s.Snapshot().Self.Known })
	time.Sleep(time.Second)
	if err := x.b.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: role, PlatformType: platformBlood, TID: bloodTestTid}); err != nil {
		t.Fatal(err)
	}
	ask := platformWaitFor(t, "the question", x.asks)
	if err := x.b.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Roleid: role, PlatformType: platformBlood, TID: ask.TID, WaitTeamID: ask.WaitTeamID}); err != nil {
		t.Fatal(err)
	}
	var f *battleField
	waitFor(t, "the arena", func() bool { _, f = line.battleOf(role); return f != nil && line.world.Get(role) != nil })
	if err := x.b.ConfirmEnterWorld(); err != nil {
		t.Fatal(err)
	}
	insts := line.instSt()
	for section := 1; section <= 2; section++ {
		platformUntil(t, "a section", 40*time.Second, func() bool {
			insts.mu.Lock()
			defer insts.mu.Unlock()
			f.timeout = min(f.timeout, 1)
			return f.status == battleOpen && f.blood.section == section
		})
		insts.mu.Lock()
		foes := f.blood.foes
		insts.mu.Unlock()
		for id := range foes {
			if o := line.npcs.get(role, id); o == nil || o.shadow != nil || o.TID < 9945 || o.TID > 9974 {
				t.Errorf("section %d: defender %+v", section, o)
			}
			line.npcDie(id, role)
		}
		platformUntil(t, "the tokens", 10*time.Second, func() bool {
			insts.mu.Lock()
			defer insts.mu.Unlock()
			return f.players[role].blood.tokens == int32(2*section)
		})
	}
	waitFor(t, "blood_buff_choose", func() bool { return x.got("blood_buff_choose") == 2 })
}

// platformUntil is waitFor with more time.
func platformUntil(t *testing.T, what string, d time.Duration, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timeout: " + what)
		}
	}
}
