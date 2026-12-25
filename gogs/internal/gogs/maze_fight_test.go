package gogs

import (
	"encoding/binary"
	"net"
	"sort"
	"sync"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestMazeSkillhost: a run of the oracle maze with the real data. A ticket is
// bought and used (floor 1, full HP); then the big boss of floor 5 with half
// of the HP and a buff for two fights: the instance of the chosen cell only,
// all monsters with the props of the floor's boss, the HP and the buff inside,
// nothing healed, the drop of the boss (apocalypse_maze_drop), the floors after
// it, HP and buff counts after the fight; then a lost run. Env as in
// TestCombatSkillhost.
func TestMazeSkillhost(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	const role = int64(5050)
	var mu sync.Mutex
	var skills []int64
	var drops [][2]int64
	icons := map[int64]bool{}
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		mu.Lock()
		defer mu.Unlock()
		switch m.Name {
		case "skill_data":
			skills = nil
			v, _ := m.Fields.Get("items")
			for _, it := range v.([]any) {
				if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
					skills = append(skills, id)
				}
			}
		case "apocalypse_maze_drop":
			a, _ := m.Fields.Int("drop_id")
			b, _ := m.Fields.Int("drop_num")
			drops = append(drops, [2]int64{a, b})
		case "object_buff_takeeffect", "object_buff_notify":
			icons[actor] = true
		}
	}, nil)
	s.cfg.CtrlAddr = ln.Addr().String()
	s.ctrl = newLink("ctrl", s.cfg.CtrlAddr, s.onCtrlConnect, s.onCtrlFrame)
	s.ctrl.start()
	defer s.ctrl.close()
	defer s.stopTaskBeat()
	s.startNPCMoves() // the scripts of the floor
	defer s.stopNPCMoves()
	fc := acceptCtrl(t, ln)
	defer fc.conn.Close()

	var pkts [][]byte
	s.bags.out = func(p *Player, b []byte) {
		mu.Lock()
		pkts = append(pkts, append([]byte(nil), b...))
		mu.Unlock()
	}
	pkt := func(id uint16) []byte { // the last one of a kind, all are dropped
		t.Helper()
		for end := time.Now().Add(4 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			mu.Lock()
			for i := len(pkts) - 1; i >= 0; i-- {
				if binary.LittleEndian.Uint16(pkts[i]) == id {
					b := pkts[i]
					pkts = nil
					mu.Unlock()
					return b
				}
			}
			mu.Unlock()
		}
		t.Fatalf("no S2C %d", id)
		return nil
	}
	p := &Player{RoleID: role, Prof: 1, Level: 60, WorldTid: 2, X: 10, Y: 5, Z: 20, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60, WorldTid: 2, Posx: 10, Posy: 5, Posz: 20, CampIndex: 255}
	p.info.Detail.ReputationData = make([]byte, 264)
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	p.info.CreateTime = int32(time.Now().Unix())
	p.info.CashTotal, p.info.CashUsed, p.info.CashSerial = 650, 50, 7
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool { return s.taskReady(p) })
	waitFor(t, "HP", func() bool { return s.mazeMaxHP(p) > 0 })
	maxHP := s.mazeMaxHP(p)

	cmd := func(name string, id uint16, args ...int32) {
		w := newPkt(id)
		for _, a := range args {
			w.i32(a)
		}
		if !s.handleMazeCmd(p, name, w.b) {
			t.Fatalf("%s not handled", name)
		}
	}
	refused := func(what string, code int32) {
		t.Helper()
		if e := pkt(s2cErrorMessage); int32(le32(e, 2)) != code {
			t.Fatalf("%s: % x, want %#x", what, e, code)
		}
	}
	s.mazeAllData(p)
	if b := pkt(s2cMazeInfo); len(b) != 2+4*(5+100+100) || le32(b, 14) != 1 {
		t.Fatalf("maze info of a new role: %d bytes % x", len(b), b[:22])
	}
	cmd("choose_layer", 237, 1)
	refused("no ticket", errMazeTicket)
	cmd("buy_ticket", 238, 4501, 1)
	if b := pkt(s2cMazeRe); le32(b, 2) != mazeReBuy {
		t.Fatalf("buy answer % x", b)
	}
	waitFor(t, "the ticket", func() bool { return s.mazeTickets(p, s.maze.conf) == 1 })
	cmd("buy_ticket", 238, 4501, 1)
	waitFor(t, "two tickets", func() bool { return s.mazeTickets(p, s.maze.conf) == 2 })
	pkt(s2cMazeRe)
	cmd("buy_ticket", 238, 4501, 1)
	refused("a third ticket today", errMazeBuyLimit)
	if v := s.roleValue(p, true); v.CashUsed != 450 || v.CashSerial != 9 {
		t.Fatalf("cash used %d serial %d", v.CashUsed, v.CashSerial)
	}
	cmd("choose_layer", 237, 2)
	refused("above the highest floor", errMazeOp)
	cmd("choose_layer", 237, 1)
	if b := pkt(s2cMazeRe); le32(b, 2) != mazeReLayer {
		t.Fatalf("layer answer % x", b)
	}
	m := s.maze.roles[role]
	if m.layer != 1 || m.hp != maxHP || m.refresh != 0 || m.cells[0].typ != cellStart || s.mazeTickets(p, s.maze.conf) != 1 {
		t.Fatalf("floor 1: %+v", m.mazeState)
	}
	waitFor(t, "highest floor 1", func() bool { return s.repuOf(p, repuMazeLayer) == 1 })

	// the choices of camps, shops and events, one of each kind
	e := s.elements()
	found := map[int32]bool{}
	_ = e.Each(e.Schema.DataType("APOCALYPSE_MYSTIC_CONFIG"), func(r *gamedata.Record) bool {
		id := int32(r.ID)
		for i, o := range mazeChoices(e, id) {
			if found[o.typ] {
				continue
			}
			found[o.typ] = true
			m.cell, m.target, m.hp, m.buffs = 0, -1, maxHP-1000, [mazeBuffs][2]int32{}
			m.cells[1] = mazeCell{typ: cellEvent, inst: id}
			hp, buff, coins := m.hp, [2]int32{}, int32(0)
			switch o.typ {
			case 1:
				buff = [2]int32{o.a, o.b}
			case 2:
				hp -= o.a
			case 3:
				coins, buff = o.a, [2]int32{o.b, o.c}
			case 4:
				coins, hp = o.a, min(hp+o.b, maxHP)
			case 5:
				hp -= o.a * (maxHP / 100)
			case 6:
				coins, hp = o.a, min(hp+o.b*(maxHP/100), maxHP)
			}
			if coins > 0 {
				cmd("special_barrier_choose", 236, 1, id, int32(i), o.typ)
				refused("a choice without coins", errMazeCoins)
				s.repuAdd(p, repuMazeCoins, coins+5)
				waitFor(t, "coins", func() bool { return s.repuOf(p, repuMazeCoins) == coins+5 })
			}
			cmd("special_barrier_choose", 236, 1, id, int32(i), o.typ+1)
			refused("a wrong type", errMazeOp)
			cmd("special_barrier_choose", 236, 1, id, int32(i), o.typ)
			if b := pkt(s2cMazeRe); le32(b, 2) != mazeReBarrier {
				t.Fatalf("choice answer % x", b)
			}
			if o.typ == 0 {
				if m.target != 1 || m.cells[1].pass != 0 || m.cell != 0 {
					t.Errorf("mystic %d: a fight: target %d, %+v", id, m.target, m.cells[1])
				}
				continue
			}
			if m.hp != hp || m.buffs[0] != buff || m.cell != 1 || m.cells[1].pass != 1 {
				t.Errorf("mystic %d %+v: HP %d want %d, buffs %v want %v, cell %d", id, o, m.hp, hp, m.buffs[0], buff, m.cell)
			}
			if coins > 0 {
				if n := s.repuOf(p, repuMazeCoins); n != 5 {
					t.Errorf("mystic %d %+v: %d coins left", id, o, n)
				}
				s.repuAdd(p, repuMazeCoins, -5)
			}
		}
		return true
	})
	t.Logf("kinds of choices in the data: %v", found)
	m.target = -1

	// floor 5
	const buff = 1267
	m.layer, m.hp = 5, maxHP/2
	m.randomMap(s.maze.conf)
	m.addBuff(buff, 2)
	inst := m.cells[mazeBossAt].inst
	create := func(tid int32) []byte {
		q := make([]byte, 22)
		q[0] = 40
		put32(q, 2, uint32(tid))
		s.handleInstanceCmd(p, "create_instance", q)
		return pkt(s2cInstCreateResult)
	}
	if r := create(inst); le32(r, 2) != errInstNoTemplate {
		t.Fatalf("created without a chosen cell: % x", r)
	}
	cmd("move_position", 240, mazeBossAt)
	if b := pkt(s2cMazeRe); le32(b, 2) != mazeReMove {
		t.Fatalf("move answer % x", b)
	}
	if r := create(inst); le32(r, 2) != 0 {
		t.Fatalf("create % x", r)
	}
	var lre uproto.PlayerLoginRe
	login := func(typ uint8, world int32, x, y, z float32) {
		t.Helper()
		fc.send(uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{Roleid: role, LineID: s.cfg.LineID, Reason: int32(typ)})
		fc.want(uproto.TypePlayerChangeLineRe)
		fc.send(uproto.TypePlayerLogin, &uproto.PlayerLogin{Roleid: role, LineID: s.cfg.LineID, LoginType: typ, WorldTid: world, X: x, Y: y, Z: z})
		if err := lre.Decode(gnet.NewReader(fc.want(uproto.TypePlayerLoginRe))); err != nil || lre.Result != 0 {
			t.Fatalf("login %+v %v", lre, err)
		}
		p = s.world.Get(role)
		s.world.markReady(p)
	}
	var en uproto.InstanceEnter
	if err := en.Decode(gnet.NewReader(fc.want(uproto.TypeInstanceEnter))); err != nil || en.TID != inst {
		t.Fatalf("enter %+v %v", en, err)
	}
	login(instLoginType, int32(en.InstanceID), 0, 0, 0)
	if s.instOfKey(p.WorldTid) == nil {
		t.Fatalf("not in the instance: %+v", p)
	}
	mob := s.maze.conf.monster(e, 0, 60, 5, cellBoss)
	r, err := e.GetByName("MONSTER_CONFIG", mob)
	if err != nil {
		t.Fatal(err)
	}
	// what the floor's monster leaves at 0 comes from the monster of its level
	lvl := min(max(int32(le32(r.Raw, monAdaptRange))+60, 1), levelTableLen)
	common, err := e.GetByName("MONSTER_CONFIG", uint32(levelValue(levelTable(e, "COMMON_MONSTER_CONFIG"), lvl)))
	if err != nil {
		t.Fatal(err)
	}
	wantHP := adaptRaw(append([]byte(nil), r.Raw...), common.Raw)
	win := uint32(s.instTemplOf(inst).winTid)
	n := s.npcs
	// the win monster only waits for the quest of the floor: the script opens
	// the floor's controller, the quest counts the kills and sets scene data
	// 1000, then the win monster kills itself (policy129.lua)
	key := p.WorldTid
	stop := make(chan struct{})
	defer close(stop)
	go func() { // looks at the monsters as they come and makes the fight quick
		seen := map[*NPC]bool{}
		for ; ; time.Sleep(5 * time.Millisecond) {
			select {
			case <-stop:
				return
			default:
			}
			n.mu.Lock()
			if w := n.worlds[key]; w != nil {
				for _, o := range w.npcs {
					if seen[o] || o.Service {
						continue
					}
					seen[o] = true
					if o.MaxHP != wantHP {
						t.Errorf("monster %d: HP %d, want %d of %d", o.TID, o.MaxHP, wantHP, mob)
					}
					if !n.hittable(o) {
						continue
					}
					if le32(o.cb.raw, monDmgLow) != le32(r.Raw, monDmgLow) || le32(o.cb.raw, monDropTable) == le32(r.Raw, monDropTable) {
						t.Errorf("record of %d: damage %d, drops %d", o.TID, le32(o.cb.raw, monDmgLow), le32(o.cb.raw, monDropTable))
					}
					o.MaxHP, o.cb.hp = 1, 1
				}
			}
			n.mu.Unlock()
		}
	}()
	mobs := func() (live []*NPC) {
		n.mu.Lock()
		defer n.mu.Unlock()
		for _, o := range n.worlds[p.WorldTid].npcs {
			if !o.Service && !o.cb.dead && n.hittable(o) {
				live = append(live, o)
			}
			if o.TID == win && n.hittable(o) {
				t.Fatal("the win monster can be attacked")
			}
		}
		sort.Slice(live, func(i, j int) bool { return live[i].ID < live[j].ID })
		return live
	}
	mu.Lock()
	skills = nil
	icons[role] = false
	mu.Unlock()
	s.combatEnter(p)
	hp := func() int32 { a, _ := s.combat.actor(role); return a.hp }
	waitFor(t, "HP inside", func() bool { a, ok := s.combat.actor(role); return ok && a.known })
	if h := hp(); h != maxHP/2 {
		t.Fatalf("HP inside %d, want %d of %d", h, maxHP/2, maxHP)
	}
	waitFor(t, "the buff of the run", func() bool { mu.Lock(); defer mu.Unlock(); return icons[role] && len(skills) > 0 })
	time.Sleep(2500 * time.Millisecond)
	if h := hp(); h > maxHP/2 {
		t.Fatalf("HP after 2.5 s inside %d, was %d: it must not come back", h, maxHP/2)
	}
	if v := s.roleValue(p, true); len(v.Detail.BuffData) > 12 {
		t.Errorf("the buff of the run is saved with the role: % x", v.Detail.BuffData)
	}

	waitFor(t, "the monsters of the floor", func() bool { return len(mobs()) > 0 })
	won := func() bool { return s.Stats()["maze.won"] == 1 }
	for end := time.Now().Add(40 * time.Second); time.Now().Before(end) && !won(); time.Sleep(100 * time.Millisecond) {
		live := mobs()
		if len(live) == 0 {
			continue
		}
		o := live[0]
		n.mu.Lock()
		x, y, z := o.X, o.Y, o.Z
		n.mu.Unlock()
		s.world.mu.Lock()
		p.X, p.Y, p.Z = x+1, y, z
		s.world.mu.Unlock()
		s.combat.sendPos(role, p.WorldTid, x+1, y, z, 0)
		s.refreshNPCs(p)
		s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: o.ID}})
		mu.Lock()
		sk := append([]int64(nil), skills...)
		mu.Unlock()
		for _, id := range sk {
			s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(id)}, {K: "target_id", V: o.ID},
				{K: "pos_x", V: x}, {K: "pos_y", V: y}, {K: "pos_z", V: z}, {K: "param", V: int8(0)}})
			time.Sleep(200 * time.Millisecond)
		}
	}
	if !won() {
		t.Fatalf("the floor is not won, %d monsters left, stats %v", len(mobs()), s.Stats())
	}
	waitFor(t, "the drop of the boss", func() bool { mu.Lock(); defer mu.Unlock(); return len(drops) > 0 })
	mu.Lock()
	t.Logf("boss %d (tables %d %d %d) drops %v", mob, le32(r.Raw, 804), le32(r.Raw, 808), le32(r.Raw, 812), drops)
	mu.Unlock()
	waitFor(t, "the floors after the boss", func() bool { return s.Stats()["maze.won"] == 1 })
	s.maze.mu.Lock()
	m = s.maze.roles[role]
	layer, refresh := m.layer, m.refresh
	s.maze.mu.Unlock()
	if layer != 6 || refresh != 1 { // 50 % of the HP: one floor
		t.Fatalf("floor %d refresh %d after the boss", layer, refresh)
	}
	waitFor(t, "highest floor 6", func() bool { return s.repuOf(p, repuMazeLayer) == 6 })

	// out by the countdown
	fc.want(uproto.TypeInstanceLeave)
	left := hp()
	login(11, 2, 10, 5, 20)
	s.combatEnter(p)
	s.mazeAllData(p)
	m = s.maze.roles[role]
	if m.hp != left || m.buffs[0] != [2]int32{buff, 1} || m.inside {
		t.Fatalf("after the fight: HP %d, was %d, buffs %v", m.hp, left, m.buffs[:2])
	}

	// floor 6: leaving by itself ends the run
	m.randomMap(s.maze.conf)
	m.cells[1] = mazeCell{inst: s.maze.conf.insts[[2]int32{0, 0}][0]}
	cmd("move_position", 240, 1)
	waitFor(t, "HP outside", func() bool { return s.mazeMaxHP(p) > 0 })
	if r := create(m.cells[1].inst); le32(r, 2) != 0 {
		t.Fatalf("create % x", r)
	}
	if err := en.Decode(gnet.NewReader(fc.want(uproto.TypeInstanceEnter))); err != nil {
		t.Fatal(err)
	}
	login(instLoginType, int32(en.InstanceID), 0, 0, 0)
	s.combatEnter(p)
	s.leaveInstance(p)
	fc.want(uproto.TypeInstanceLeave)
	login(11, 2, 10, 5, 20)
	m2, ok := parseMaze(p.info.Detail.ApocalypseMazeData)
	if !ok || m2.hp != 0 || m2.layer != 6 || m2.buffs[0] != [2]int32{} {
		t.Fatalf("after giving up: HP %d floor %d buffs %v", m2.hp, m2.layer, m2.buffs[:2])
	}
	t.Logf("stats %v", s.Stats())
}
