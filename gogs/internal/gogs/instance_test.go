package gogs

import (
	"encoding/binary"
	"net"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// TestInstanceCtrl (instances_via_gs): create_instance is checked like gs and
// sent to ctrl as InstanceCreateRequest; ctrl's answers become instance_create_result,
// instance_create_notify and instance_enter_result.
func TestInstanceCtrl(t *testing.T) {
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" || data == "" {
		t.Skip("GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg := DefaultConfig()
	cfg.CtrlAddr = ln.Addr().String()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf = conf, data, os.Getenv("GOGS_GS_EXT")
	cfg.InstancesViaGS = true
	s := New(cfg)
	if s.elements() == nil {
		t.Fatal("no game data")
	}
	s.Start()
	defer s.Close()
	fc := acceptCtrl(t, ln)
	defer fc.conn.Close()
	wantFrame, noFrame := fc.want, fc.not
	wantFrame(uproto.TypeLineRegister)

	var mu sync.Mutex
	var pkts [][]byte
	s.bags.out = func(p *Player, b []byte) {
		mu.Lock()
		pkts = append(pkts, append([]byte(nil), b...))
		mu.Unlock()
	}
	lastPkt := func(id uint16) []byte {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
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
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("no S2C %d", id)
		return nil
	}
	ctrlSend := fc.send

	// instances from the data: 63 solo lvl 20+, a team one, one with an item
	e := s.elements()
	var team, item, itemNeed int32
	_ = e.Each(e.Schema.DataType("DYNAMIC_INSTANCE_CONFIG"), func(r *gamedata.Record) bool {
		typ, minT := recInt(r, "type"), recInt(r, "min_team_members")
		if t := s.instTemplOf(int32(r.ID)); team == 0 && typ == 1 && minT > 1 && t.minLvl <= 60 && t.maxLvl >= 60 && t.premise[0][0] == 0 {
			team = int32(r.ID)
		}
		if item == 0 && typ == 0 && minT <= 1 && recInt(r, "premise_item.id") > 0 && recInt(r, "premise_item.count") > 0 &&
			recInt(r, "min_player_level") <= 60 && recInt(r, "max_player_level") >= 60 &&
			s.instTemplOf(int32(r.ID)) != nil && s.instTemplOf(int32(r.ID)).premise[0][0] == 0 {
			item, itemNeed = int32(r.ID), int32(recInt(r, "premise_item.count"))
		}
		return team == 0 || item == 0
	})
	if team == 0 || item == 0 {
		t.Fatalf("data: team %d item %d", team, item)
	}

	p := &Player{RoleID: 2020, Prof: 1, Level: 60, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail.InstanceGradesData = (&instGrades{m: map[int32]int8{805: 1}}).bytes() // 63 needs 805 or 4138 done
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	s.world.add(p)
	create := func(tid int32) {
		b := make([]byte, 22)
		b[0] = 40
		binary.LittleEndian.PutUint32(b[2:], uint32(tid))
		s.handleInstanceCmd(p, "create_instance", b)
	}
	result := func(id uint16) (int32, uint32) {
		b := lastPkt(id)
		return int32(binary.LittleEndian.Uint32(b[2:])), binary.LittleEndian.Uint32(b[6:])
	}

	// refusals: unknown, team, item, level
	for _, c := range []struct {
		tid  int32
		lvl  uint8
		code int32
	}{{999999, 60, errInstNoTemplate}, {team, 60, errInstNoTeam}, {item, 60, errInstItem}, {63, 10, errInstLevel}} {
		p.Level = c.lvl
		create(c.tid)
		if code, tid := result(s2cInstCreateResult); code != c.code || tid != uint32(c.tid) {
			t.Fatalf("instance %d lvl %d: code %#x, want %#x", c.tid, c.lvl, code, c.code)
		}
	}
	noFrame(uproto.TypeInstanceCreateRequest)
	p.Level = 60

	// the premise item is there: the request goes out
	b := s.bagOf(p)
	itemTid := int32(recIntOf(e, item, "premise_item.id"))
	it := s.tmpl(itemTid)
	if it == nil {
		t.Fatalf("no template of premise item %d", itemTid)
	}
	b.mu.Lock()
	b.inv[invNormal].push(&invItem{tid: itemTid, count: int64(itemNeed), pile: it.pile, proc: it.proc})
	b.mu.Unlock()
	create(item)
	var req uproto.InstanceCreateRequest
	if err := req.Decode(gnet.NewReader(wantFrame(uproto.TypeInstanceCreateRequest))); err != nil {
		t.Fatal(err)
	}
	if req.TID != item || req.Roleid != 2020 || req.From != 0 || req.PlatformType != -1 || req.WorldType != 2 ||
		len(req.RoleList) != 1 || req.RoleList[0].Level != 60 || req.RoleList[0].Prof != 1 {
		t.Fatalf("request %+v", req)
	}
	create(63)
	if err := req.Decode(gnet.NewReader(wantFrame(uproto.TypeInstanceCreateRequest))); err != nil || req.TID != 63 {
		t.Fatalf("request 63: %+v %v", req, err)
	}

	// ctrl answers the creator
	ctrlSend(uproto.TypeInstanceCreateRe, &uproto.InstanceCreateRe{Retcode: 0, TID: 63, CreatorID: 2020, LineID: 1, InstanceID: 5, NotifierID: 2020})
	if code, tid := result(s2cInstCreateResult); code != 0 || tid != 63 {
		t.Fatalf("create result %#x %d", code, tid)
	}

	// no instance to enter yet
	enter := func(tid int32) {
		b := make([]byte, 6)
		b[0] = 44
		binary.LittleEndian.PutUint32(b[2:], uint32(tid))
		s.handleInstanceCmd(p, "instance_enter_req", b)
	}
	enter(team)
	if code, _ := result(s2cInstEnterResult); code != errInstNoInst {
		t.Fatalf("enter without instance: %#x", code)
	}
	// a team member is told, then enters
	ctrlSend(uproto.TypeInstanceCreateRe, &uproto.InstanceCreateRe{Retcode: 0, TID: team, CreatorID: 3030, LineID: 1, InstanceID: 6, NotifierID: 2020})
	nb := lastPkt(s2cInstCreateNotify)
	if int64(binary.LittleEndian.Uint64(nb[2:])) != 3030 || binary.LittleEndian.Uint32(nb[10:]) != uint32(team) {
		t.Fatalf("notify % x", nb)
	}
	enter(63) // a personal type: not entered this way
	if code, _ := result(s2cInstEnterResult); code != errInstNoTemplate {
		t.Fatalf("enter a personal instance: %#x", code)
	}
	enter(team)
	var en uproto.InstanceEnter
	if err := en.Decode(gnet.NewReader(wantFrame(uproto.TypeInstanceEnter))); err != nil || en.Roleid != 2020 || en.InstanceID != 6 || en.TID != team {
		t.Fatalf("enter %+v %v", en, err)
	}
	ctrlSend(uproto.TypeInstanceEnterRe, &uproto.InstanceEnterRe{Retcode: 7, Roleid: 2020, TID: 63})
	if code, tid := result(s2cInstEnterResult); code != 7 || tid != 63 {
		t.Fatalf("enter result %d %d", code, tid)
	}
	t.Logf("team %d, item %d x%d; stats %v", team, item, itemNeed, s.Stats())
}

func recIntOf(e *gamedata.Elements, id int32, path string) int64 {
	r, err := e.Get(e.Schema.DataType("DYNAMIC_INSTANCE_CONFIG"), uint32(id))
	if err != nil || r == nil {
		return 0
	}
	return recInt(r, path)
}

// fakeCtrl is the ctrl end of the line link in tests.
type fakeCtrl struct {
	t      *testing.T
	conn   net.Conn
	frames chan [2]any
}

func acceptCtrl(t *testing.T, ln net.Listener) *fakeCtrl {
	t.Helper()
	_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(10 * time.Second))
	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	fc := &fakeCtrl{t: t, conn: conn, frames: make(chan [2]any, 256)}
	go func() {
		var buf []byte
		tmp := make([]byte, 4096)
		for {
			if typeID, payload, used, ok, ferr := gnet.PeekFrame(buf, maxFrame); ferr != nil {
				return
			} else if ok {
				buf = buf[used:]
				fc.frames <- [2]any{typeID, append([]byte(nil), payload...)}
				continue
			}
			n, err := conn.Read(tmp)
			if err != nil {
				return
			}
			buf = append(buf, tmp[:n]...)
		}
	}()
	return fc
}

func (fc *fakeCtrl) want(want uint32) []byte {
	fc.t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case f := <-fc.frames:
			if f[0].(uint32) == want {
				return f[1].([]byte)
			}
		case <-deadline:
			fc.t.Fatalf("no ctrl frame %d", want)
		}
	}
}

func (fc *fakeCtrl) not(not uint32) {
	fc.t.Helper()
	deadline := time.After(300 * time.Millisecond)
	for {
		select {
		case f := <-fc.frames:
			if f[0].(uint32) == not {
				fc.t.Fatalf("unexpected ctrl frame %d", not)
			}
		case <-deadline:
			return
		}
	}
}

func (fc *fakeCtrl) send(typeID uint32, m interface{ Encode(*gnet.Writer) }) {
	w := gnet.NewWriter(64)
	m.Encode(w)
	if _, err := fc.conn.Write(gnet.Frame(typeID, w.Bytes())); err != nil {
		fc.t.Fatal(err)
	}
}

// TestInstanceTaskSkillhost: quests that open an instance when taken
// (ATaskTempl +0x128, TaskInterface::CreateInstance) open it on this line.
func TestInstanceTaskSkillhost(t *testing.T) {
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

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg := DefaultConfig()
	cfg.CtrlAddr = ln.Addr().String()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost = conf, data, os.Getenv("GOGS_GS_EXT"), addr
	s := New(cfg)
	if s.combat == nil {
		t.Fatal("combat off")
	}
	s.ctrl.start()
	defer s.ctrl.close()
	fc := acceptCtrl(t, ln)
	defer fc.conn.Close()
	time.Sleep(3 * time.Second)
	s.combat.start()
	defer s.combat.close()
	defer s.stopTaskBeat()
	waitFor(t, "skillhost link", s.combat.link.up)

	p := &Player{RoleID: 1012, Prof: 1, Level: 40, WorldTid: 2, X: 0, Z: 0, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 40, WorldTid: 2, CampIndex: 255}
	p.info.Detail.InstanceGradesData = (&instGrades{m: map[int32]int8{4138: 2}}).bytes()
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	p.info.CreateTime = int32(time.Now().Unix())
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > 0 })
	time.Sleep(2 * time.Second)
	// quest 25 opens instance 63 (solo, level 20+)
	s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(25).i64(0).b, 0, 0, 0, 0, 0, 0)
	var en uproto.InstanceEnter
	if err := en.Decode(gnet.NewReader(fc.want(uproto.TypeInstanceEnter))); err != nil {
		t.Fatal(err)
	}
	if en.TID != 63 || en.Roleid != 1012 || en.LineID != cfg.LineID || en.InstanceID < instIDBase {
		t.Fatalf("enter %+v", en)
	}
	// the grade reward goes through skillhost (OnTaskFinishInstance, exp)
	tm := s.instTemplOf(63)
	s.instGradeAward(p, tm, instGradeIn{p: p, used: 30, total: 100, own: 100})
	waitFor(t, "instance exp", func() bool { return s.Stats()["reward.exp"] > 0 })
	time.Sleep(500 * time.Millisecond)
	t.Logf("stats %v", s.Stats())
}

// TestInstanceLocal: gogs hosts the instance. Quest instance 63 (solo, map
// 101, born marker 66, win monster 62): create -> InstanceEnter -> ctrl's
// change line + login type 10 -> born place in a copy -> first enter packets
// -> win -> leave countdown -> leave -> back on the old place -> closed.
func TestInstanceLocal(t *testing.T) {
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" || data == "" {
		t.Skip("GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg := DefaultConfig()
	cfg.CtrlAddr = ln.Addr().String()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf = conf, data, os.Getenv("GOGS_GS_EXT")
	s := New(cfg)
	if s.elements() == nil || s.npcs == nil {
		t.Fatal("no game data")
	}
	s.Start()
	defer s.Close()
	fc := acceptCtrl(t, ln)
	defer fc.conn.Close()
	fc.want(uproto.TypeLineRegister)

	var mu sync.Mutex
	var pkts [][]byte
	s.bags.out = func(p *Player, b []byte) {
		mu.Lock()
		pkts = append(pkts, append([]byte(nil), b...))
		mu.Unlock()
	}
	pkt := func(id uint16, wait time.Duration) []byte {
		t.Helper()
		for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			mu.Lock()
			for i, b := range pkts {
				if binary.LittleEndian.Uint16(b) == id {
					pkts = append(pkts[:i:i], pkts[i+1:]...)
					mu.Unlock()
					return b
				}
			}
			mu.Unlock()
		}
		t.Fatalf("no S2C %d", id)
		return nil
	}

	const role = 4040
	p := &Player{RoleID: role, Prof: 1, Level: 30, WorldTid: 2, X: 10, Y: 5, Z: 20, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 30, WorldTid: 2, Posx: 10, Posy: 5, Posz: 20}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	s.world.add(p)
	s.world.markReady(p)

	// 63 needs instance 805 or 4138 done (grade >= 1)
	b0 := make([]byte, 22)
	b0[0] = 40
	binary.LittleEndian.PutUint32(b0[2:], 63)
	s.handleInstanceCmd(p, "create_instance", b0)
	if r := pkt(s2cInstCreateResult, 3*time.Second); int32(binary.LittleEndian.Uint32(r[2:])) != errInstGrade {
		t.Fatalf("no premise grade: % x", r)
	}
	st0 := s.instSt()
	st0.mu.Lock()
	delete(st0.grades, role)
	st0.mu.Unlock()
	p.info.Detail.InstanceGradesData = (&instGrades{m: map[int32]int8{805: 1}}).bytes()

	b := make([]byte, 22)
	b[0] = 40
	binary.LittleEndian.PutUint32(b[2:], 63)
	s.handleInstanceCmd(p, "create_instance", b)
	if r := pkt(s2cInstCreateResult, 3*time.Second); binary.LittleEndian.Uint32(r[2:]) != 0 {
		t.Fatalf("create result % x", r)
	}
	var en uproto.InstanceEnter
	if err := en.Decode(gnet.NewReader(fc.want(uproto.TypeInstanceEnter))); err != nil {
		t.Fatal(err)
	}
	if en.Roleid != role || en.LineID != cfg.LineID || en.TID != 63 || en.InstanceID < instIDBase {
		t.Fatalf("enter %+v", en)
	}
	st := s.instSt()
	st.mu.Lock()
	inst := st.byID[en.InstanceID]
	st.mu.Unlock()
	if inst == nil || inst.key < instKeyBase || inst.t.mapTid != 101 {
		t.Fatalf("instance %+v", inst)
	}
	s.npcs.mu.Lock()
	iw, w := s.npcs.insts[inst.key], s.npcs.worlds[inst.key]
	s.npcs.mu.Unlock()
	if iw == nil || !iw.hasEntry || w == nil || len(w.npcs) == 0 {
		t.Fatalf("copy: %+v, world %v", iw, w != nil)
	}
	win := 0
	for _, o := range w.npcs {
		if int32(o.TID) == inst.t.winTid {
			win++
		}
		if int32(o.TID) == inst.t.bornTid {
			t.Fatalf("born marker %d spawned", o.TID)
		}
	}
	t.Logf("instance %#x key %d: %d NPCs, %d win monsters %d, entry %v", inst.id, inst.key, len(w.npcs), win, inst.t.winTid, iw.entry)

	// ctrl moves the player in: change line to this line, then login type 10
	fc.send(uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{Roleid: role, LineID: cfg.LineID, Reason: 10})
	var cre uproto.PlayerChangeLineRe
	if err := cre.Decode(gnet.NewReader(fc.want(uproto.TypePlayerChangeLineRe))); err != nil {
		t.Fatal(err)
	}
	ar := gnet.NewReader(cre.AuxData)
	if cre.Retcode != 0 || len(cre.AuxData) != 16 || ar.I32() != 2 || ar.F32() != 10 {
		t.Fatalf("change line re %+v", cre)
	}
	fc.send(uproto.TypePlayerLogin, &uproto.PlayerLogin{Roleid: role, LineID: cfg.LineID, LoginType: instLoginType, WorldTid: int32(en.InstanceID)})
	var lre uproto.PlayerLoginRe
	if err := lre.Decode(gnet.NewReader(fc.want(uproto.TypePlayerLoginRe))); err != nil {
		t.Fatal(err)
	}
	if lre.Result != 0 || lre.WorldTid != 101 || lre.X != iw.entry[0] || lre.Z != iw.entry[2] {
		t.Fatalf("login re %+v, entry %v", lre, iw.entry)
	}
	p = s.world.Get(role)
	if p == nil || p.WorldTid != inst.key || s.mapTid(p.WorldTid) != 101 || s.clientWorld(p, 101) != inst.key {
		t.Fatalf("player in %+v", p)
	}
	if at := s.savePlace(p); at.world != 2 || at.x != 10 || at.z != 20 {
		t.Fatalf("save place %+v", at)
	}
	s.world.markReady(p)
	if ws, ok := s.instWorldStatus(p, p.WorldTid); !ok || ws["param1"] != int32(63) {
		t.Fatalf("world status %v", ws)
	}
	s.instAllData(p)
	if all := pkt(s2cInstGradesAll, time.Second); binary.LittleEndian.Uint32(all[2:]) != 1 || binary.LittleEndian.Uint32(all[6:]) != 805 {
		t.Fatalf("grades % x", all)
	}
	pkt(s2cInstTimesData, time.Second)
	times := pkt(s2cInstTimesData, time.Second) // the changed ones: 63 (and its shared id) once
	if binary.LittleEndian.Uint16(times[2:]) == 0 || binary.LittleEndian.Uint32(times[6:]) != 63 || binary.LittleEndian.Uint16(times[10:]) != 1 {
		t.Fatalf("times % x", times)
	}
	if fe := pkt(s2cInstFirstEnter, time.Second); binary.LittleEndian.Uint32(fe[2:]) != en.InstanceID || fe[6] != 1 {
		t.Fatalf("first enter % x", fe)
	}

	// the connection is lost: the instance waits, ctrl sends the player back
	// into it (login type 0x12) to the place where it was
	s.world.mu.Lock()
	p.X, p.Y, p.Z, p.Dir = lre.X+3, lre.Y, lre.Z+2, 77
	s.world.mu.Unlock()
	s.instStashHandoff(p) // no DB here
	fc.send(uproto.TypePlayerOffline, &uproto.PlayerOffline{Roleid: role})
	fc.want(uproto.TypePlayerOfflineRe)
	time.Sleep(2500 * time.Millisecond)
	if s.instOfKey(inst.key) != inst || inst.status != instStatusOpen {
		t.Fatal("the instance did not wait for the lost player")
	}
	entered := lre
	fc.send(uproto.TypePlayerLogin, &uproto.PlayerLogin{Roleid: role, LineID: cfg.LineID, LoginType: loginResumeSingle, WorldTid: int32(en.InstanceID)})
	if err := lre.Decode(gnet.NewReader(fc.want(uproto.TypePlayerLoginRe))); err != nil {
		t.Fatal(err)
	}
	if lre.Result != 0 || lre.WorldTid != 101 || lre.X != entered.X+3 || lre.Z != entered.Z+2 {
		t.Fatalf("login after the lost connection %+v, was at %+v", lre, entered)
	}
	p = s.world.Get(role)
	if at := s.savePlace(p); p.WorldTid != inst.key || p.Dir != 77 || at.world != 2 || at.x != 10 || at.z != 20 {
		t.Fatalf("back in: %+v, save place %+v", p, at)
	}
	s.world.markReady(p)

	// the win monster dies: result 2, leave countdown
	s.instPlayerHurt(role, inst.key, 500)
	s.instNPCDied(inst.key, uint32(inst.t.winTid))
	// grade: time <= 200 s and deaths < 8: 3 stars, the first time
	gr := pkt(s2cInstGrade, 3*time.Second)
	if binary.LittleEndian.Uint32(gr[2:]) != 63 || gr[6] != 3 || gr[7] != 1 ||
		int64(binary.LittleEndian.Uint64(gr[8:])) != int64(inst.t.awards[2].exp) ||
		int64(binary.LittleEndian.Uint64(gr[16:])) != int64(inst.t.awards[2].money) ||
		len(gr) != 2+4+1+1+8+8+4+4+8+8+4+4+3*8 {
		t.Fatalf("grade % x", gr)
	}
	if ch := pkt(s2cInstGradesAll, time.Second); binary.LittleEndian.Uint32(ch[2:]) != 2 ||
		binary.LittleEndian.Uint32(ch[6:]) != 63 || ch[10] != 3 || binary.LittleEndian.Uint32(ch[11:]) != 4141 {
		t.Fatalf("grades changed % x", ch)
	}
	dm := pkt(s2cDeliverMoney, time.Second)
	if want := int64(inst.t.awards[2].money + inst.t.first.money); int64(binary.LittleEndian.Uint64(dm[2:])) != want ||
		binary.LittleEndian.Uint32(dm[18:]) != moneyReasonInstance {
		t.Fatalf("money % x, want %d", dm, want)
	}
	lt := pkt(s2cInstLeaveTime, 3*time.Second)
	if c, r := int32(binary.LittleEndian.Uint32(lt[2:])), int32(binary.LittleEndian.Uint32(lt[6:])); c <= 0 || c > inst.t.finishSecs || r != instResultWin {
		t.Fatalf("leave time %d reason %d", c, r)
	}
	s.handleInstanceCmd(p, "leave_instance", []byte{41, 0})
	var il uproto.InstanceLeave
	if err := il.Decode(gnet.NewReader(fc.want(uproto.TypeInstanceLeave))); err != nil || il.Roleid != role || il.InstanceID != en.InstanceID {
		t.Fatalf("leave %+v %v", il, err)
	}
	if il.TargetLineID != cfg.LineID || il.WorldTid != 2 || il.Posx != 10 || il.Posz != 20 { // ctrl lost the way back
		t.Fatalf("way out after a new login %+v", il)
	}
	// ctrl takes the player back (reason 11, login type 11 at the kept place)
	fc.send(uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{Roleid: role, LineID: cfg.LineID, Reason: 11})
	fc.want(uproto.TypePlayerChangeLineRe)
	fc.send(uproto.TypePlayerLogin, &uproto.PlayerLogin{Roleid: role, LineID: cfg.LineID, LoginType: 11, WorldTid: 2, X: 10, Y: 5, Z: 20})
	if err := lre.Decode(gnet.NewReader(fc.want(uproto.TypePlayerLoginRe))); err != nil || lre.Result != 0 || lre.WorldTid != 2 {
		t.Fatalf("login back %+v %v", lre, err)
	}
	p = s.world.Get(role)
	if p == nil || p.WorldTid != 2 || s.instLimitOf(p).get(63) != 1 || s.instGradeOf(p, 63) != 3 || s.instGradeOf(p, 4141) != 3 {
		t.Fatalf("back: %+v, times %d, grade %d", p, s.instLimitOf(p).get(63), s.instGradeOf(p, 63))
	}
	waitFor(t, "instance closed", func() bool { return s.Stats()["instance.closed"] == 1 })
	var ds uproto.InstanceDestroy
	if err := ds.Decode(gnet.NewReader(fc.want(uproto.TypeInstanceDestroy))); err != nil || ds.InstanceID != en.InstanceID || ds.LineID != cfg.LineID {
		t.Fatalf("destroy %+v %v", ds, err)
	}
	s.npcs.mu.Lock()
	gone := s.npcs.worlds[inst.key] == nil && s.npcs.insts[inst.key] == nil
	s.npcs.mu.Unlock()
	if !gone || s.instOfKey(inst.key) != nil {
		t.Fatal("copy still there")
	}
	t.Logf("stats %v", s.Stats())
}
