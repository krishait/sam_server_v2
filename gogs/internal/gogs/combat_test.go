package gogs

import (
	"encoding/binary"
	"io"
	"net"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func TestSkillLinkFrames(t *testing.T) {
	w := (&skillW{}).u8(1).u16(2).i32(-3).i64(4).f32(1.5)
	r := &skillR{b: w.b}
	if r.u8() != 1 || r.bytes(2) == nil || r.i32() != -3 || r.i64() != 4 || r.f32() != 1.5 || r.bad {
		t.Fatal("skillW/skillR round trip")
	}
	if r.u8(); !r.bad {
		t.Fatal("read past the end must fail")
	}
}

func TestCombatOff(t *testing.T) {
	s := New(DefaultConfig())
	if s.combat != nil {
		t.Fatal("combat must be off without skill_host")
	}
	p := &Player{RoleID: 1, Level: 5, visible: map[int64]bool{}}
	s.world.add(p)
	if m := s.selfInfo00(p); m["hp"] != 100 {
		t.Fatalf("self_info_00 without combat: %v", m)
	}
	if s.handleCombatCmd(p, "cast_skill", nil) {
		t.Fatal("cast_skill taken without combat")
	}
}

func TestEnsureWorldMap(t *testing.T) {
	s := New(DefaultConfig())
	const instKey int32 = instKeyBase + 1
	const tplMap int32 = 101
	s.instSt().byKey[instKey] = &instWorld{key: instKey, t: &instTempl{mapTid: tplMap}}

	cli, srv := net.Pipe()
	defer cli.Close()
	defer srv.Close()

	type frame struct {
		op   byte
		body []byte
	}
	var got []frame
	done := make(chan struct{})
	go func() {
		defer close(done)
		hdr := make([]byte, 4)
		for {
			if _, err := io.ReadFull(srv, hdr); err != nil {
				return
			}
			n := binary.LittleEndian.Uint32(hdr)
			buf := make([]byte, n)
			if _, err := io.ReadFull(srv, buf); err != nil {
				return
			}
			got = append(got, frame{op: buf[0], body: buf[1:]})
		}
	}()

	c := &combatSys{
		s:         s,
		link:      &skillLink{addr: "pipe", conn: cli},
		actors:    map[int64]*combatActor{},
		targets:   map[int64]int64{},
		byTgt:     map[int64]map[int64]bool{},
		worldMaps: map[int32]int32{},
	}

	// Regular world (mapTid == worldKey) must not emit 0x18.
	c.ensureWorldMap(2)
	// Instance world emits 0x18 {i32 instKey, i32 tplMap} exactly once.
	c.ensureWorldMap(instKey)
	c.ensureWorldMap(instKey)
	_ = cli.Close()
	<-done

	if len(got) != 1 {
		t.Fatalf("expected 1 frame for instance world, got %d", len(got))
	}
	if got[0].op != 0x18 {
		t.Fatalf("expected op 0x18, got 0x%02x", got[0].op)
	}
	r := &skillR{b: got[0].body}
	wk, mt := r.i32(), r.i32()
	if r.bad || wk != instKey || mt != tplMap {
		t.Fatalf("bad 0x18 payload: wk=%d mt=%d bad=%v", wk, mt, r.bad)
	}
}

func TestStopChargeForward(t *testing.T) {
	s := New(DefaultConfig())
	cli, srv := net.Pipe()
	defer cli.Close()
	defer srv.Close()

	s.combat = &combatSys{
		s:         s,
		link:      &skillLink{addr: "pipe", conn: cli},
		actors:    map[int64]*combatActor{},
		targets:   map[int64]int64{},
		byTgt:     map[int64]map[int64]bool{},
		worldMaps: map[int32]int32{},
	}

	done := make(chan []byte, 1)
	go func() {
		hdr := make([]byte, 4)
		if _, err := io.ReadFull(srv, hdr); err != nil {
			done <- nil
			return
		}
		n := binary.LittleEndian.Uint32(hdr)
		buf := make([]byte, n)
		if _, err := io.ReadFull(srv, buf); err != nil {
			done <- nil
			return
		}
		done <- buf
	}()

	p := &Player{RoleID: 4242, visible: map[int64]bool{}}
	if !s.handleCombatCmd(p, "stop_charge", gsproto.Obj{{K: "skill_id", V: uint16(54)}}) {
		t.Fatal("stop_charge not handled")
	}
	buf := <-done
	if len(buf) == 0 || buf[0] != 0x19 {
		t.Fatalf("expected op 0x19, got %x", buf)
	}
	r := &skillR{b: buf[1:]}
	role, skill := r.i64(), r.u16()
	if r.bad || role != 4242 || skill != 54 {
		t.Fatalf("bad 0x19 payload: role=%d skill=%d bad=%v", role, skill, r.bad)
	}
}

// TestCombatSkillhost runs gogs against a real skillhost with real server
// data: GOGS_SKILLHOST = path of the skillhost binary (libskill.so next to
// it or in LD_LIBRARY_PATH), GOGS_GS_BIN = the gs executable, plus
// GOGS_GS_CONF / GOGS_GS_DATA as in TestNPCRealData. A level 30 warrior
// kills a monster of world 2 with its skills; the monster dies, disappears
// and comes back; the player dies (event) and revives.
func TestCombatSkillhost(t *testing.T) {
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
	var mu sync.Mutex
	var skills []int64
	got := map[string]int{}
	orig := s.combat.link.onEv
	s.combat.link.onEv = func(e skillEvent) {
		if e.op == 0x82 {
			r := &skillR{b: e.body}
			r.u8()
			r.i64()
			pkt := r.bytes(int(r.u32()))
			m := s.spec.Decode(gsproto.S2C, pkt)
			mu.Lock()
			got[m.Name]++
			if m.Name == "skill_data" {
				v, _ := m.Fields.Get("items")
				for _, it := range v.([]any) {
					if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
						skills = append(skills, id)
					}
				}
			}
			mu.Unlock()
		}
		orig(e)
	}
	time.Sleep(300 * time.Millisecond) // skillhost listening
	s.combat.start()
	defer s.combat.close()
	waitFor(t, "skillhost link", s.combat.link.up)

	// a monster of world 2 and a warrior next to it
	n := s.npcs
	n.mu.Lock()
	w := n.world(2)
	var mon *NPC
	for _, o := range w.npcs {
		if o.cb.raw != nil && o.Level <= 10 && n.hittable(o) && (mon == nil || o.ID < mon.ID) {
			mon = o
		}
	}
	if mon == nil {
		n.mu.Unlock()
		t.Fatal("no monster in world 2")
	}
	mon.mv.on = false
	mon.cb.corpse, mon.cb.refresh = 200*time.Millisecond, 300*time.Millisecond
	mx, my, mz, monID, monHP := mon.X, mon.Y, mon.Z, mon.ID, mon.MaxHP
	n.mu.Unlock()
	t.Logf("monster %d tid %d level %d hp %d at %.1f %.1f %.1f", monID, mon.TID, mon.Level, monHP, mx, my, mz)

	p := &Player{RoleID: 1001, Prof: 1, Level: 30, WorldTid: 2, X: mx + 1, Y: my, Z: mz, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 30}
	s.world.add(p)
	s.world.markReady(p)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(p.RoleID); return ok && a.known && a.maxHP > 0 })
	a, _ := s.combat.actor(p.RoleID)
	mu.Lock()
	t.Logf("player hp %d/%d mp %d/%d run %.1f; skills %v", a.hp, a.maxHP, a.mp, a.maxMP, a.run, skills)
	sk := append([]int64(nil), skills...)
	mu.Unlock()
	if len(sk) == 0 {
		t.Fatal("no skill_data")
	}

	s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: monID}})
	dead := func() bool { return s.Stats()["combat.npc_dead"] > 0 }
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
	mu.Lock()
	t.Logf("packets from skillhost: %v", got)
	mu.Unlock()
	if !dead() {
		h, _ := s.combat.actor(monID)
		t.Fatalf("monster not dead after 60 s, hp %d/%d, stats %v", h.hp, h.maxHP, s.Stats())
	}
	// The monster AI does not run here (see npc_ai_test.go), so the caster's
	// own area skills must not touch it (gs TestEnchantRule / dofilter by
	// affect_type).
	if a, _ := s.combat.actor(p.RoleID); a.hp < a.maxHP {
		t.Fatalf("player hurt by own skills: hp %d/%d", a.hp, a.maxHP)
	}
	waitFor(t, "respawn", func() bool { return s.Stats()["combat.npc_respawn"] > 0 })
	n.mu.Lock()
	_, old := n.find(monID)
	respawned := 0
	for id, o := range w.npcs {
		if id&^(0xffff<<24) == monID && id != monID && !o.cb.dead {
			respawned++
		}
	}
	n.mu.Unlock()
	if old != nil || respawned != 1 {
		t.Fatalf("after respawn: old still there %v, new %d", old != nil, respawned)
	}

	// player death and the free revival
	s.combat.onEvent(skillEvent{op: 0x84, body: (&skillW{}).i64(p.RoleID).i64(monID).b})
	if a, _ := s.combat.actor(p.RoleID); !a.dead || a.deaths != 1 {
		t.Fatalf("player after death: %+v", a)
	}
	// re-registration (skillhost reconnect) must not bring the dead back
	s.combatEnter(p)
	time.Sleep(300 * time.Millisecond)
	if a, _ := s.combat.actor(p.RoleID); !a.dead || a.hp != 0 {
		t.Fatalf("dead player re-registered alive: %+v", a)
	}
	if st := s.selfState(p)["state"]; st != uint64(1) {
		t.Fatalf("self_info state of a dead player %v", st)
	}
	s.combat.mu.Lock()
	s.combat.actors[p.RoleID].reviveWait = 0
	s.combat.mu.Unlock()
	s.handleCombatCmd(p, "resurrect_op", gsproto.Obj{{K: "free", V: int8(1)}})
	waitFor(t, "revived HP", func() bool {
		a, _ := s.combat.actor(p.RoleID)
		return !a.dead && a.hp > 0 && a.hp < a.maxHP
	})
	a, _ = s.combat.actor(p.RoleID)
	t.Logf("revived with hp %d/%d (free %.2f) at %+v", a.hp, a.maxHP, s.combat.freeHP, s.world.snap(p))
}

func TestSubObjPosBroadcast(t *testing.T) {
	s := New(DefaultConfig())
	c := &combatSys{
		s:         s,
		actors:    map[int64]*combatActor{},
		targets:   map[int64]int64{},
		byTgt:     map[int64]map[int64]bool{},
		worldMaps: map[int32]int32{},
	}
	s.combat = c

	// One fake gate capturing (roleID, cmd) for every player.
	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
	l := newLink("gate", "", nil, nil)
	l.conn = c1
	l.up.Store(true)
	s.gates = []*link{l}

	var mu sync.Mutex
	sent := map[int64][]uint16{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var buf []byte
		tmp := make([]byte, 4096)
		for {
			n, err := c2.Read(tmp)
			if err != nil {
				return
			}
			buf = append(buf, tmp[:n]...)
			for {
				typeID, payload, used, ok, err := gnet.PeekFrame(buf, maxFrame)
				if err != nil {
					return
				}
				if !ok {
					break
				}
				buf = buf[used:]
				if typeID != uproto.TypeS2CLineData {
					continue
				}
				var m uproto.C2SLineData
				if err := m.Decode(gnet.NewReader(payload)); err == nil && len(m.Data) >= 2 {
					mu.Lock()
					sent[m.Roleid] = append(sent[m.Roleid], binary.LittleEndian.Uint16(m.Data))
					mu.Unlock()
				}
			}
		}
	}()

	nearReady := &Player{RoleID: 1, GateID: 1, WorldTid: 2, X: 10, Y: 0, Z: 10}
	nearUnready := &Player{RoleID: 2, GateID: 1, WorldTid: 2, X: 12, Y: 0, Z: 10}
	farReady := &Player{RoleID: 3, GateID: 1, WorldTid: 2, X: 500, Y: 0, Z: 500}
	otherWorld := &Player{RoleID: 4, GateID: 1, WorldTid: 3, X: 10, Y: 0, Z: 10}
	for _, p := range []*Player{nearReady, nearUnready, farReady, otherWorld} {
		s.world.add(p)
	}
	s.world.markReady(nearReady)
	s.world.markReady(farReady)
	s.world.markReady(otherWorld)

	for _, cmd := range []uint16{57, 49, 16} {
		pkt := make([]byte, 10)
		binary.LittleEndian.PutUint16(pkt[0:], cmd)
		binary.LittleEndian.PutUint64(pkt[2:], 0x0300020001000001)
		body := (&skillW{}).i32(2).f32(15).f32(15).u32(uint32(len(pkt))).raw(pkt).b
		c.onEvent(skillEvent{op: 0x9A, body: body})
	}
	_ = c1.Close()
	<-done

	mu.Lock()
	defer mu.Unlock()
	if len(sent[1]) != 3 {
		t.Fatalf("near ready player expected 3 packets, got %v", sent[1])
	}
	for i, want := range []uint16{57, 49, 16} {
		if sent[1][i] != want {
			t.Fatalf("packet %d cmd = %d, want %d", i, sent[1][i], want)
		}
	}
	for _, role := range []int64{2, 3, 4} {
		if len(sent[role]) != 0 {
			t.Fatalf("role %d expected 0 packets, got %v", role, sent[role])
		}
	}
}

func TestPutRolePersistsHPMP(t *testing.T) {
	s := New(DefaultConfig())
	p := &Player{RoleID: 10, WorldTid: 2, info: &roleData{}}
	p.info.Detail.Hp, p.info.Detail.Mp = 100, 50
	s.world.add(p)

	// unknown actor leaves HP/MP untouched
	v := s.roleValue(p, false)
	if v.Detail.Hp != 100 || v.Detail.Mp != 50 {
		t.Fatalf("unknown actor changed HP/MP: %d/%d", v.Detail.Hp, v.Detail.Mp)
	}

	// known alive actor writes current HP/MP into PutRole value
	s.combat = &combatSys{s: s, actors: map[int64]*combatActor{p.RoleID: {known: true, hp: 77, maxHP: 100, mp: 33, maxMP: 50}}}
	v = s.roleValue(p, false)
	if v.Detail.Hp != 77 || v.Detail.Mp != 33 {
		t.Fatalf("PutRole HP/MP = %d/%d, want 77/33", v.Detail.Hp, v.Detail.Mp)
	}

	// dead actor leaves HP/MP untouched
	s.combat.mu.Lock()
	s.combat.actors[p.RoleID].dead = true
	s.combat.actors[p.RoleID].hp = 0
	s.combat.mu.Unlock()
	v = s.roleValue(p, false)
	if v.Detail.Hp != 100 || v.Detail.Mp != 50 {
		t.Fatalf("dead actor changed HP/MP: %d/%d", v.Detail.Hp, v.Detail.Mp)
	}
}

func TestCombatCooldownPersistAndAllData(t *testing.T) {
	s := New(DefaultConfig())
	sent := gateCmds(t, s)
	p := &Player{RoleID: 42, GateID: 1, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	// Seed an existing cdGotoCouple cooldown in CooldownData.
	p.info.Detail.CooldownData = writeCooldown(nil, cdGotoCouple, time.Now().Add(60*time.Second), 60000)
	// Also seed an already-expired cooldown that should not be sent.
	p.info.Detail.CooldownData = writeCooldown(p.info.Detail.CooldownData, 99, time.Now().Add(-5*time.Second), 5000)
	s.world.add(p)
	s.world.markReady(p)
	c := &combatSys{s: s, actors: map[int64]*combatActor{p.RoleID: {known: true}}}
	s.combat = c

	// Simulate skillhost 0x82 set_cooldown for idx=101 (30s) and idx=102 (10s then cleared with 0).
	mkCD := func(idx int16, cdMs int32) skillEvent {
		pkt := make([]byte, 8)
		binary.LittleEndian.PutUint16(pkt[0:], s2cSetCooldown)
		binary.LittleEndian.PutUint16(pkt[2:], uint16(idx))
		binary.LittleEndian.PutUint32(pkt[4:], uint32(cdMs))
		return skillEvent{op: 0x82, body: (&skillW{}).u8(combatSelf).i64(p.RoleID).u32(uint32(len(pkt))).raw(pkt).b}
	}
	c.onEvent(mkCD(101, 30000))
	c.onEvent(mkCD(102, 10000))
	c.onEvent(mkCD(102, 0))

	v := s.roleValue(p, false)
	if _, most, ok := readCooldown(v.Detail.CooldownData, 101); !ok || most != 30000 {
		t.Fatalf("expected cooldown 101 (30000ms) in PutRole, got ok=%v most=%d", ok, most)
	}
	if _, _, ok := readCooldown(v.Detail.CooldownData, cdGotoCouple); !ok {
		t.Fatal("cdGotoCouple missing from PutRole CooldownData")
	}
	if _, _, ok := readCooldown(v.Detail.CooldownData, 102); ok {
		t.Fatal("cleared cooldown 102 should not be persisted")
	}

	s.coupleAllData(p)
	cmds := sent(53) // cooldown_data
	if len(cmds) != 1 {
		t.Fatalf("expected 1 cooldown_data packet, got %d", len(cmds))
	}
	if cnt, _ := cmds[0].f.Int("count"); cnt != 2 {
		t.Fatalf("expected 2 active cooldowns (101 and cdGotoCouple), got count=%d (%+v)", cnt, cmds[0].f)
	}
}

func TestSyncRoleDataActivity(t *testing.T) {
	s := New(DefaultConfig())
	s.bagInit()
	repu := make([]byte, 64*4)
	neg := int32(-10)
	binary.LittleEndian.PutUint32(repu[repuActivity*4:], uint32(neg))
	binary.LittleEndian.PutUint32(repu[repuVip*4:], 0)
	p := &Player{RoleID: 77, Prof: 1, Level: 20, Gender: 1, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail.ReputationData = repu
	p.info.Detail.SkinId = 0x1234
	s.world.add(p)
	if got := s.activityOf(p); got != -10 {
		t.Fatalf("activityOf = %d, want -10", got)
	}
	m := s.buildSyncRoleData(p)
	if m.Activity != -10 || m.VipLevel != 0 || m.Roleid != 77 {
		t.Fatalf("unexpected SyncRoleData: %+v", m)
	}
	if len(m.ExtraInfo) != 3 || m.ExtraInfo[0] != 1 || m.ExtraInfo[1] != 0x12 || m.ExtraInfo[2] != 0x34 {
		t.Fatalf("ExtraInfo = %x, want 011234", m.ExtraInfo)
	}
	// Ensure syncRoleData safely returns without panicking when ctrl is nil.
	s.syncRoleData(p)
}

func TestLeavePersistsHPMP(t *testing.T) {
	run := func(name string, status int, a *combatActor) uproto.PutRoleReq {
		t.Helper()
		cfg := DefaultConfig()
		cfg.SaveRoles = true
		s := New(cfg)
		p := &Player{RoleID: 55, WorldTid: 30001, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail.Hp, p.info.Detail.Mp = 0, 0
		s.world.add(p)
		inst := &instWorld{
			id:      1,
			key:     30001,
			t:       &instTempl{id: 6779},
			players: map[int64]*instPlayer{p.RoleID: {}},
			battle:  &battleField{status: status},
		}
		st := s.instSt()
		st.mu.Lock()
		st.in[p.RoleID] = inst
		st.mu.Unlock()
		c := &combatSys{
			s:       s,
			link:    &skillLink{},
			targets: map[int64]int64{},
			byTgt:   map[int64]map[int64]bool{},
			actors:  map[int64]*combatActor{p.RoleID: a},
		}
		s.combat = c

		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("%s: listen: %v", name, err)
		}
		defer ln.Close()
		reqCh := make(chan uproto.PutRoleReq, 1)
		go func() {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
			var buf []byte
			tmp := make([]byte, 64*1024)
			for {
				n, err := conn.Read(tmp)
				if n > 0 {
					buf = append(buf, tmp[:n]...)
					if typeID, payload, _, ok, ferr := gnet.PeekFrame(buf, maxFrame); ferr == nil && ok {
						if typeID == uproto.TypePutRole && len(payload) >= 4 {
							xid := binary.BigEndian.Uint32(payload) & ^gnet.RPCRequestBit
							var req uproto.PutRoleReq
							if derr := req.Decode(gnet.NewReader(payload[4:])); derr == nil {
								reqCh <- req
							}
							res := enc(&uproto.RpcRetcode{Retcode: 0})
							_, _ = conn.Write(gnet.Frame(uproto.TypePutRole, gnet.RPCPayload(xid, res)))
						}
						return
					}
				}
				if err != nil {
					return
				}
			}
		}()
		s.db = newLink("db", ln.Addr().String(), nil, nil)
		s.db.start()
		defer s.db.close()
		deadline := time.Now().Add(2 * time.Second)
		for !s.db.up.Load() && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}

		s.leave(p.RoleID)

		if _, still := c.actor(p.RoleID); still {
			t.Fatalf("%s: actor still present after leave", name)
		}
		select {
		case req := <-reqCh:
			return req
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: timed out waiting for PutRoleReq", name)
			return uproto.PutRoleReq{}
		}
	}

	// Case 1: battlefield finished -> full maxHP/maxMP and active cooldown persisted.
	cd := skillCD{at: time.Now().Add(30 * time.Second), most: 30000}
	req := run("battleDone", battleDone, &combatActor{
		known: true, hp: 500, maxHP: 1200, mp: 100, maxMP: 300,
		cds: map[int32]skillCD{101: cd},
	})
	if req.Value.Detail.Hp != 1200 || req.Value.Detail.Mp != 300 {
		t.Fatalf("battleDone PutRole HP/MP = %d/%d, want 1200/300", req.Value.Detail.Hp, req.Value.Detail.Mp)
	}
	if _, most, ok := readCooldown(req.Value.Detail.CooldownData, 101); !ok || most != 30000 {
		t.Fatalf("battleDone cooldown 101 missing: ok=%v most=%d", ok, most)
	}

	// Case 2: early leave while dead after p.info.Detail.Hp=0 entry -> restored to maxHP/maxMP (not 0).
	req = run("earlyDead", battleOpen, &combatActor{
		known: true, dead: true, hp: 0, maxHP: 1200, mp: 0, maxMP: 300,
	})
	if req.Value.Detail.Hp != 1200 || req.Value.Detail.Mp != 300 {
		t.Fatalf("earlyDead PutRole HP/MP = %d/%d, want 1200/300", req.Value.Detail.Hp, req.Value.Detail.Mp)
	}
}
