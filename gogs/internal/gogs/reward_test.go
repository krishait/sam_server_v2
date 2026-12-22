package gogs

import (
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"sort"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func TestDropOffset(t *testing.T) {
	for _, c := range []struct {
		n          int
		size, half float32
	}{{1, 2.5, 1.5}, {4, 2.5, 1.5}, {5, 8.5, 4.5}, {19, 8.5, 4.5}, {20, 10.5, 5.5}, {99, 10.5, 5.5}, {100, 12.5, 6.5}} {
		if s, h := dropOffset(c.n, 0.5); s != c.size || h != c.half {
			t.Fatalf("n %d: %v %v, want %v %v", c.n, s, h, c.size, c.half)
		}
	}
	s := New(DefaultConfig())
	for i := 0; i < 50; i++ {
		x, y, z := s.dropPos(2, 100, 7, 200, 3, 0.5)
		if x < 98.5 || x > 101 || z < 198.5 || z > 201 || y != 7 {
			t.Fatalf("drop pos %v %v %v", x, y, z)
		}
	}
}

func TestInventoryPush(t *testing.T) {
	v := &inventory{slots: make([]*invItem, 3)}
	v.slots[1] = &invItem{tid: 5, count: 8, pile: 10}
	idx, n := v.push(&invItem{tid: 5, count: 5, pile: 10})
	if idx != 0 || n != 5 || v.slots[1].count != 10 || v.slots[0] == nil || v.slots[0].count != 3 {
		t.Fatalf("pile then empty: idx %d n %d %+v %+v", idx, n, v.slots[0], v.slots[1])
	}
	v.slots[2] = &invItem{tid: 9, count: 1, pile: 1}
	if idx, n := v.push(&invItem{tid: 6, count: 1, pile: 1}); idx != -1 || n != 0 {
		t.Fatalf("full bag: idx %d n %d", idx, n)
	}
	if idx, n := v.push(&invItem{tid: 5, count: 9, pile: 10}); idx != 0 || n != 7 || v.slots[0].count != 10 {
		t.Fatalf("partial: idx %d n %d", idx, n)
	}
}

func TestNPCExp(t *testing.T) {
	raw := make([]byte, 1100)
	binary.LittleEndian.PutUint32(raw[492:], math.Float32bits(1.5))
	binary.LittleEndian.PutUint32(raw[524:], 40)
	if e, m := npcExp(raw); e != 60 || m != 0 {
		t.Fatalf("exp %d mode %d", e, m)
	}
	binary.LittleEndian.PutUint32(raw[160:], 2)
	if e, m := npcExp(raw); e != 150 || m != 2 {
		t.Fatalf("mode 2: exp %d mode %d", e, m)
	}
	if e, _ := npcExp(nil); e != 0 {
		t.Fatal("no template")
	}
}

// TestMatterInfo: matter_enter_world as gogs writes it decodes with the
// client layout, for an item and for money.
func TestMatterInfo(t *testing.T) {
	s := New(DefaultConfig())
	for _, m := range []*matter{
		{id: 0x0200020000000007, x: 1, y: 2, z: 3, dir: 9, owner: 1001, item: &invItem{tid: 4321, count: 3}},
		{id: 0x0200020000000008, x: 1, y: 2, z: 3, owner: 1001, money: 555},
	} {
		w := newPkt(s2cMatterEnter)
		matterInfo(w, m)
		d := s.spec.Decode(gsproto.S2C, w.b)
		if d.Name != "matter_enter_world" {
			t.Fatalf("decoded as %q", d.Name)
		}
		v, _ := d.Fields.Get("matterInfo")
		o, _ := v.(gsproto.Obj)
		want := map[string]int64{"mid": m.id, "positionType": 1}
		if m.item != nil {
			want["tid"], want["type"], want["matterCount"], want["ownerType"], want["ownerId_2"] = 4321, 2, 3, 0, 1001
		} else {
			want["tid"], want["type"], want["money"], want["moneyOwnerType"], want["moneyOwner"] = 0, 16, 555, 0, 1001
		}
		for k, x := range want {
			if got, ok := o.Int(k); !ok || got != x {
				t.Fatalf("%s = %v, want %d (%v)", k, got, x, o)
			}
		}
	}
}

type pktLog struct {
	mu  sync.Mutex
	got []*gsproto.Msg
	to  []int64
}

func (l *pktLog) hook(s *Server) {
	s.bags.out = func(p *Player, pkt []byte) {
		m := s.spec.Decode(gsproto.S2C, pkt)
		l.mu.Lock()
		l.got, l.to = append(l.got, m), append(l.to, p.RoleID)
		l.mu.Unlock()
	}
}

func (l *pktLog) find(name string) (gsproto.Obj, int64, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, m := range l.got {
		if m.Name == name {
			return m.Fields, l.to[i], true
		}
	}
	return nil, 0, false
}

func (l *pktLog) count(name string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, m := range l.got {
		if m.Name == name {
			n++
		}
	}
	return n
}

func (l *pktLog) reset() { l.mu.Lock(); l.got, l.to = nil, nil; l.mu.Unlock() }

func wantInts(t *testing.T, what string, o gsproto.Obj, want map[string]int64) {
	t.Helper()
	for k, x := range want {
		if got, ok := o.Int(k); !ok || got != x {
			t.Fatalf("%s: %s = %v, want %d (%v)", what, k, got, x, o)
		}
	}
}

// TestRewardExpPackets: the 0x8D event gives receive_exp and player_exp, a
// level up gives level_up to the player and the watchers, and the save
// carries level, exp and stored exp.
func TestRewardExpPackets(t *testing.T) {
	s := New(DefaultConfig())
	var l pktLog
	l.hook(s)
	p := &Player{RoleID: 1001, Prof: 1, Level: 30, WorldTid: 2, X: 10, Z: 10, info: &roleData{}, visible: map[int64]bool{}}
	o := &Player{RoleID: 1002, Prof: 1, Level: 30, WorldTid: 2, X: 12, Z: 10, info: &roleData{}, visible: map[int64]bool{}}
	for _, x := range []*Player{p, o} {
		s.world.add(x)
		s.world.markReady(x)
	}
	p.visible[o.RoleID] = true
	ev := func(gained int32, exp, exp2 int64, level, up uint8) *skillR {
		return &skillR{b: (&skillW{}).i64(p.RoleID).i32(gained).u8(0).f32(10).f32(11).i64(exp).i64(exp2).u8(level).u8(up).b}
	}
	s.onExp(ev(120, 500, 0, 30, 0))
	m, _, ok := l.find("receive_exp")
	if !ok {
		t.Fatalf("no receive_exp: %v", l.got)
	}
	wantInts(t, "receive_exp", m, map[string]int64{"exp": 120})
	m, _, _ = l.find("player_exp")
	wantInts(t, "player_exp", m, map[string]int64{"exp": 500})
	if p.Exp != 500 || l.count("level_up") != 0 {
		t.Fatalf("exp %d, level_up %d", p.Exp, l.count("level_up"))
	}

	l.reset()
	s.onExp(ev(9000, 40, 7, 31, 1))
	if p.Level != 31 || p.Exp != 40 || l.count("level_up") != 2 {
		t.Fatalf("level %d exp %d level_up %d", p.Level, p.Exp, l.count("level_up"))
	}
	var v roleData
	s.rewardSave(p, &v)
	if v.Detail.Level != 31 || v.Detail.Exp != 40 || v.Detail.StoreExp != 7 {
		t.Fatalf("save %+v", v.Detail)
	}
	w := &skillW{}
	s.rewardTail(p, w)
	if r := (&skillR{b: w.b}); r.i64() != 40 || r.i64() != 7 {
		t.Fatal("ADD_PLAYER tail")
	}
	s.rewardLeave(p.RoleID)
}

// TestRewardMatters: a drop is seen by the players around, the owner picks
// money and items up into the bag after the delay, the others see
// matter_pickup.
func TestRewardMatters(t *testing.T) {
	s := New(DefaultConfig())
	var l pktLog
	l.hook(s)
	p := &Player{RoleID: 1001, Prof: 1, Level: 30, WorldTid: 2, X: 10, Z: 10, info: &roleData{}, visible: map[int64]bool{}}
	o := &Player{RoleID: 1002, Prof: 1, Level: 30, WorldTid: 2, X: 12, Z: 10, info: &roleData{}, visible: map[int64]bool{}}
	for _, x := range []*Player{p, o} {
		s.world.add(x)
		s.world.markReady(x)
	}
	money := &matter{world: 2, x: 10, z: 11, owner: p.RoleID, money: 250, delay: 20 * time.Millisecond}
	item := &matter{world: 2, x: 11, z: 11, owner: p.RoleID, delay: 40 * time.Millisecond,
		item: &invItem{tid: 4321, count: 3, pile: 10, proc: procBindOnPick}}
	s.addMatter(money)
	s.addMatter(item)
	if n := l.count("matter_enter_world"); n != 4 {
		t.Fatalf("matter_enter_world %d, want 4", n)
	}
	waitFor(t, "pick up", func() bool { return l.count("matter_pickup") == 4 })
	b := s.bagOf(p)
	b.mu.Lock()
	gotMoney, slot := b.money, b.inv[invNormal].item(0)
	b.mu.Unlock()
	if gotMoney != 250 || slot == nil || slot.tid != 4321 || slot.count != 3 || slot.proc&procBind2 == 0 {
		t.Fatalf("bag: money %d slot %+v", gotMoney, slot)
	}
	m, to, _ := l.find("pickup_item")
	if to != p.RoleID {
		t.Fatal("pickup_item to the wrong player")
	}
	wantInts(t, "pickup_item", m, map[string]int64{"amount": 3})
	if _, to, ok := l.find("pickup_money"); !ok || to != p.RoleID {
		t.Fatal("no pickup_money")
	}
	st := s.rewardSt()
	st.mu.Lock()
	left := len(st.matters)
	st.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d matters left", left)
	}

	// a matter out of sight comes in with matter_info_list and goes away
	// with object_leave_slice
	l.reset()
	far := &matter{world: 2, x: 500, z: 500, owner: 99, money: 1, delay: time.Hour}
	s.addMatter(far)
	if l.count("matter_enter_world") != 0 {
		t.Fatal("far matter sent")
	}
	s.world.mu.Lock()
	o.X, o.Z = 501, 500
	s.world.mu.Unlock()
	s.refreshMatters(o)
	if l.count("matter_info_list") != 1 {
		t.Fatalf("no matter_info_list: %v", l.got)
	}
	s.world.mu.Lock()
	o.X, o.Z = 12, 10
	s.world.mu.Unlock()
	s.refreshMatters(o)
	if l.count("object_leave_slice") != 1 {
		t.Fatalf("no object_leave_slice: %v", l.got)
	}
	s.matterExpire(far)
}

// TestRewardSkillhost: with a real skillhost a level 30 warrior kills
// monsters of world 2 that have drop tables; the exp event comes with receive_exp/player_exp, the
// level and exp of the role change, and a drop (if the tables give one) is
// picked up into the bag. Env as in TestCombatSkillhost.
func TestRewardSkillhost(t *testing.T) {
	bin, gs := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN")
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || conf == "" || data == "" {
		t.Skip("GOGS_SKILLHOST / GOGS_GS_BIN / GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	addr := freeAddr(t)
	args := []string{"-listen", addr, "-gs", gs}
	if os.Getenv("GOGS_SKILLHOST_V") != "" {
		args = append(args, "-v")
	}
	cmd := exec.Command(bin, args...)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost = conf, data, os.Getenv("GOGS_GS_EXT"), addr
	s := New(cfg)
	if s.combat == nil {
		t.Fatal("combat off")
	}
	var l pktLog
	l.hook(s)
	var mu sync.Mutex
	var skills []int64
	var drops, dropItems int
	orig := s.combat.link.onEv
	s.combat.link.onEv = func(e skillEvent) {
		switch e.op {
		case 0x82:
			r := &skillR{b: e.body}
			r.u8()
			r.i64()
			m := s.spec.Decode(gsproto.S2C, r.bytes(int(r.u32())))
			if m.Name == "skill_data" {
				v, _ := m.Fields.Get("items")
				mu.Lock()
				for _, it := range v.([]any) {
					if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
						skills = append(skills, id)
					}
				}
				mu.Unlock()
			}
		case 0x8E:
			r := &skillR{b: e.body}
			r.bytes(36) // npc, owner, world, pos, body
			r.bytes(5 * int(r.u16()))
			mu.Lock()
			drops++
			dropItems += int(r.u16())
			mu.Unlock()
		}
		orig(e)
	}
	time.Sleep(2 * time.Second) // skillhost loads the gs data
	s.combat.start()
	defer s.combat.close()
	waitFor(t, "skillhost link", s.combat.link.up)

	n := s.npcs
	n.mu.Lock()
	w := n.world(2)
	var mons []*NPC
	for _, o := range w.npcs {
		// monsters with drop tables (MONSTER_CONFIG drop_table, 12 ids at 804)
		// a level 30 warrior kills in seconds (world 2 also has level <= 30
		// monsters with over a million HP)
		if e, _ := npcExp(o.cb.raw); e > 0 && o.Level <= 30 && o.MaxHP > 0 && o.MaxHP <= 50000 && len(o.cb.raw) > 808 && le32(o.cb.raw, 804) != 0 {
			mons = append(mons, o)
		}
	}
	sort.Slice(mons, func(i, j int) bool { return mons[i].ID < mons[j].ID })
	if len(mons) > 6 {
		mons = mons[:6]
	}
	for _, o := range mons {
		o.mv.on = false
	}
	n.mu.Unlock()
	if len(mons) == 0 {
		t.Fatal("no monster in world 2")
	}

	p := &Player{RoleID: 1004, Prof: 1, Level: 30, Exp: 5, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 30, Exp: 5}
	p.X, p.Y, p.Z = mons[0].X+1, mons[0].Y, mons[0].Z
	s.world.add(p)
	s.world.markReady(p)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "skills", func() bool { mu.Lock(); defer mu.Unlock(); return len(skills) > 0 })
	mu.Lock()
	sk := append([]int64(nil), skills...)
	mu.Unlock()

	// kill monsters one by one until one drops something (the drop tables
	// are random)
	for i, mon := range mons {
		n.mu.Lock()
		mx, my, mz, monID, tid, lvl := mon.X, mon.Y, mon.Z, mon.ID, mon.TID, mon.Level
		monExp, _ := npcExp(mon.cb.raw)
		n.mu.Unlock()
		s.world.mu.Lock()
		p.X, p.Y, p.Z = mx+1, my, mz
		s.world.mu.Unlock()
		s.combat.sendPos(p.RoleID, 2, mx+1, my, mz, 0)
		s.refreshNPCs(p)
		exp0, before := s.world.snap(p).Exp, s.Stats()["reward.exp"]
		s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: monID}})
		dead := func() bool { return s.Stats()["combat.npc_dead"] > i }
		for end := time.Now().Add(60 * time.Second); time.Now().Before(end) && !dead(); {
			for _, id := range sk {
				s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(id)}, {K: "target_id", V: monID},
					{K: "pos_x", V: mx}, {K: "pos_y", V: my}, {K: "pos_z", V: mz}, {K: "param", V: int8(0)}})
				time.Sleep(400 * time.Millisecond)
				if dead() {
					break
				}
			}
		}
		if !dead() {
			t.Fatalf("monster %d not dead, stats %v", monID, s.Stats())
		}
		waitFor(t, "exp", func() bool { return s.Stats()["reward.exp"] > before })
		v := s.world.snap(p)
		t.Logf("monster tid %d level %d exp %d: player level %d exp %d -> %d", tid, lvl, monExp, v.Level, exp0, v.Exp)
		if v.Level == 30 && v.Exp <= exp0 {
			t.Fatalf("no exp: %d -> %d", exp0, v.Exp)
		}
		time.Sleep(300 * time.Millisecond)
		mu.Lock()
		ni := dropItems
		mu.Unlock()
		if ni > 0 {
			break
		}
	}
	m, _, ok := l.find("receive_exp")
	if !ok {
		t.Fatal("no receive_exp")
	}
	if g, _ := m.Int("exp"); g <= 0 {
		t.Fatalf("receive_exp %v", m)
	}
	if _, _, ok := l.find("player_exp"); !ok {
		t.Fatal("no player_exp")
	}
	time.Sleep(500 * time.Millisecond)
	mu.Lock()
	nd := drops
	mu.Unlock()
	st := s.Stats()
	t.Logf("drop events %d, matters sent %d, stats %v", nd, l.count("matter_enter_world"), st)
	if nd > 0 && l.count("matter_enter_world") == 0 {
		t.Fatal("drop event but no matter on the ground")
	}
	if nd > 0 {
		// the pick-up delay of rare items (rare_drop_show_time) can be longer
		// than waitFor's 5 s. matter_pickup goes to those who see the matter:
		// money of an earlier monster is picked up out of sight.
		picked := func() bool { return l.count("matter_pickup")+l.count("pickup_money") > 0 }
		for end := time.Now().Add(30 * time.Second); !picked() && time.Now().Before(end); {
			time.Sleep(100 * time.Millisecond)
		}
		if !picked() {
			t.Fatal("matters not picked up")
		}
		b := s.bagOf(p)
		b.mu.Lock()
		t.Logf("bag money %d, normal bag used %d, items dropped %d, pickup_item %d", b.money, b.inv[invNormal].used(),
			dropItems, l.count("pickup_item"))
		b.mu.Unlock()
	}
}
