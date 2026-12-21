package gogs

import (
	"encoding/binary"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// TestTeamInstanceLocal (teams, stage 3): CheckTeam refusals with the notice to
// the team, an instance made for a team of three (every member is moved in,
// monsters by the ratio for three), what ctrl is told, a player who is not one
// of the original three, a member out of the team, the reset and the closing.
func TestTeamInstanceLocal(t *testing.T) {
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
	e := s.elements()
	if e == nil || s.npcs == nil {
		t.Fatal("no game data")
	}
	s.Start()
	defer s.Close()
	fc := acceptCtrl(t, ln)
	defer fc.conn.Close()
	fc.want(uproto.TypeLineRegister)

	type sent struct {
		role int64
		b    []byte
	}
	var mu sync.Mutex
	var pkts []sent
	s.bags.out = func(p *Player, b []byte) {
		mu.Lock()
		pkts = append(pkts, sent{p.RoleID, append([]byte(nil), b...)})
		mu.Unlock()
	}
	pkt := func(role int64, id uint16, wait time.Duration) []byte {
		t.Helper()
		for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			mu.Lock()
			for i, q := range pkts {
				if q.role == role && binary.LittleEndian.Uint16(q.b) == id {
					pkts = append(pkts[:i:i], pkts[i+1:]...)
					mu.Unlock()
					return q.b
				}
			}
			mu.Unlock()
		}
		t.Fatalf("no S2C %d to %d", id, role)
		return nil
	}
	i32 := func(b []byte, off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }

	// a type 1 instance for 1..5 without a premise, monsters stronger for three
	var tm *instTempl
	_ = e.Each(e.Schema.DataType("DYNAMIC_INSTANCE_CONFIG"), func(r *gamedata.Record) bool {
		c := s.instTemplOf(int32(r.ID))
		if c != nil && c.typ == 1 && c.minTeam == 1 && c.maxTeam == 5 && c.minLvl <= 60 && c.maxLvl >= 60 && c.premise[0][0] == 0 &&
			c.itemNeed == 0 && c.ratios[2].hp > c.ratios[0].hp && c.ratios[2].dmg > 1 && s.npcs.paths[c.mapTid] != "" {
			tm = c
		}
		return tm == nil
	})
	if tm == nil {
		t.Fatal("no team instance in the data")
	}
	t.Logf("instance %d map %d, ratios %v", tm.id, tm.mapTid, tm.ratios)

	const a, b, c, d, team = int64(4101), int64(4102), int64(4103), int64(4104), int64(77)
	mk := func(role int64, x float32) *Player {
		p := &Player{RoleID: role, Prof: 1, Level: 60, WorldTid: 2, X: x, Y: 5, Z: 20, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60, WorldTid: 2, Posx: x, Posy: 5, Posz: 20}
		p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
		s.teamLogin(role, 0)
		s.world.add(p)
		s.world.markReady(p)
		return p
	}
	pa, pb := mk(a, 10), mk(b, 12)
	pc := mk(c, 80) // too far
	mk(d, 14)
	status := func(role int64, st, size uint8) {
		fc.send(uproto.TypeTeamStatus, &uproto.TeamStatus{TeamID: team, LeaderID: a, Roleid: role, Status: st, MemberSize: size})
	}
	waitTeam := func(role, want int64) {
		t.Helper()
		waitFor(t, "team", func() bool { return s.teamOf(role) == want })
	}
	create := func(p *Player) {
		q := make([]byte, 22)
		q[0] = 40
		binary.LittleEndian.PutUint32(q[2:], uint32(tm.id))
		s.handleInstanceCmd(p, "create_instance", q)
	}
	refused := func(p *Player, code int32, role int64) {
		t.Helper()
		create(p)
		if r := pkt(p.RoleID, s2cInstCreateResult, time.Second); i32(r, 2) != code || i32(r, 6) != tm.id || int64(binary.LittleEndian.Uint64(r[10:])) != role {
			t.Fatalf("create: % x, want code %#x role %d", r, code, role)
		}
		var ch uproto.TeamChat
		if err := ch.Decode(gnet.NewReader(fc.want(uproto.TypeTeamChat))); err != nil {
			t.Fatal(err)
		}
		if ch.Channel != 2 || ch.SrcRoleid != 7 || ch.TeamID != team || len(ch.Msg) != 20 || i32(ch.Msg, 0) != code ||
			int64(binary.LittleEndian.Uint64(ch.Msg[4:])) != role {
			t.Fatalf("team notice %+v", ch)
		}
	}
	status(a, teamStatusCreate, 2)
	status(b, teamStatusJoin, 2)
	status(c, teamStatusJoin, 4)
	waitTeam(c, team)
	refused(pb, errInstNotLeader, 0)
	refused(pa, errInstTeamLine, 0) // the fourth is on another line
	status(5555, teamStatusLeave, 3)
	waitFor(t, "size", func() bool { st := s.teamSt(); st.mu.Lock(); defer st.mu.Unlock(); return st.size[team] == 3 })
	refused(pa, errInstTeamFar, c)
	s.world.mu.Lock()
	pc.X = 14
	s.world.mu.Unlock()
	pc.Level = uint8(max(tm.minLvl-1, 0))
	if tm.minLvl > 0 {
		refused(pa, errInstLevel, c)
	}
	pc.Level = 60

	// made for the three
	create(pa)
	var info uproto.GInstanceTeamInfo
	if err := info.Decode(gnet.NewReader(fc.want(uproto.TypeGInstanceTeamInfo))); err != nil || info.TeamID != team || info.Oper != 1 || info.TemplID != tm.id {
		t.Fatalf("GInstanceTeamInfo %+v %v", info, err)
	}
	for _, role := range []int64{a, b, c} {
		var en uproto.InstanceEnter
		if err := en.Decode(gnet.NewReader(fc.want(uproto.TypeInstanceEnter))); err != nil {
			t.Fatal(err)
		}
		if (role == a) != (en.Roleid == a) || en.InstanceID != info.InstanceID || en.TID != tm.id || en.LineID != cfg.LineID {
			t.Fatalf("enter %+v", en)
		}
	}
	if r := pkt(a, s2cInstCreateResult, time.Second); i32(r, 2) != 0 {
		t.Fatalf("create result % x", r)
	}
	st := s.instSt()
	st.mu.Lock()
	inst := st.byID[info.InstanceID]
	st.mu.Unlock()
	n := s.npcs
	n.mu.Lock()
	mobs := 0
	for _, o := range n.worlds[inst.key].npcs {
		mt, _ := n.instMob(n.worlds[inst.key], o.TID, n.tmpl(o.TID, o.Service), nil)
		base := mt.hp
		if want := int32(float32(base) * tm.ratios[2].hp); o.MaxHP != want {
			t.Errorf("monster %d: max HP %d, want %d * %g", o.TID, o.MaxHP, base, tm.ratios[2].hp)
		}
		mobs++
	}
	n.mu.Unlock()
	if mobs == 0 {
		t.Fatal("no monsters")
	}
	refused(pa, errInstTeamHas, 0)

	enter := func(role int64) {
		t.Helper()
		fc.send(uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{Roleid: role, LineID: cfg.LineID, Reason: 10})
		fc.want(uproto.TypePlayerChangeLineRe)
		fc.send(uproto.TypePlayerLogin, &uproto.PlayerLogin{Roleid: role, LineID: cfg.LineID, LoginType: instLoginType,
			WorldTid: int32(info.InstanceID), TeamID: team})
		var in uproto.TeamInstanceEnter
		if err := in.Decode(gnet.NewReader(fc.want(uproto.TypeTeamInstanceEnter))); err != nil || in.Roleid != role || in.TeamID != team || in.InstanceID != info.InstanceID {
			t.Fatalf("TeamInstanceEnter %+v %v", in, err)
		}
		fc.want(uproto.TypePlayerLoginRe)
		p := s.world.Get(role)
		if p == nil || p.WorldTid != inst.key {
			t.Fatalf("player in %+v", p)
		}
		s.world.markReady(p)
		s.instAllData(p)
	}
	enter(a)
	enter(b)
	pkt(a, s2cInstFirstEnter, time.Second)
	pkt(b, s2cInstFirstEnter, time.Second)

	// c did not get in: it asks by the team panel
	q := make([]byte, 6)
	q[0] = 44
	binary.LittleEndian.PutUint32(q[2:], uint32(tm.id))
	s.handleInstanceCmd(pc, "instance_enter_req", q)
	var en uproto.InstanceEnter
	if err := en.Decode(gnet.NewReader(fc.want(uproto.TypeInstanceEnter))); err != nil || en.Roleid != c || en.InstanceID != info.InstanceID || en.LineID != cfg.LineID {
		t.Fatalf("enter by the team panel %+v %v", en, err)
	}

	// d joins the team now: not one of the original players
	status(d, teamStatusJoin, 4)
	waitTeam(d, team)
	enter(d)
	if r := pkt(d, s2cInstEnterResult, time.Second); i32(r, 2) != errInstNotOriginal {
		t.Fatalf("enter result % x", r)
	}
	leave := func(role int64) {
		t.Helper()
		var lv uproto.InstanceLeave
		if err := lv.Decode(gnet.NewReader(fc.want(uproto.TypeInstanceLeave))); err != nil || lv.Roleid != role {
			t.Fatalf("leave %+v %v", lv, err)
		}
		fc.send(uproto.TypePlayerLogout, &uproto.PlayerLogout{Roleid: role})
		var out uproto.TeamInstanceLeave
		if err := out.Decode(gnet.NewReader(fc.want(uproto.TypeTeamInstanceLeave))); err != nil || out.Roleid != role || out.TeamID != team {
			t.Fatalf("TeamInstanceLeave %+v %v", out, err)
		}
	}
	leave(d) // out by the heartbeat

	reset := func(want int32) {
		t.Helper()
		fc.send(uproto.TypeGTeamInstanceReset, &uproto.GTeamInstanceReset{TeamID: team, Roleid: a, LineID: cfg.LineID, InstanceID: info.InstanceID})
		var re uproto.GTeamInstanceResetRe
		if err := re.Decode(gnet.NewReader(fc.want(uproto.TypeGTeamInstanceResetRe))); err != nil || re.Retcode != want || re.Roleid != a {
			t.Fatalf("reset %+v %v, want %d", re, err, want)
		}
	}
	reset(-2) // players inside

	// b leaves the team: the countdown, then back in time
	status(b, teamStatusLeave, 3)
	waitTeam(b, 0)
	if r := pkt(b, s2cInstLeaveTime, 8*time.Second); i32(r, 2) != instNoTeamKick || i32(r, 6) != instNoTeamReason {
		t.Fatalf("out of the team % x", r)
	}
	status(b, teamStatusJoin, 4)
	if r := pkt(b, s2cInstLeaveTime, 3*time.Second); i32(r, 2) != -1 || i32(r, 6) != 0 {
		t.Fatalf("back in the team % x", r)
	}

	// a and b leave by themselves; c never came in, so the instance stays in its
	// first minute, then the leader gives it up
	for _, role := range []int64{a, b} {
		s.leaveInstance(s.world.Get(role))
		leave(role)
	}
	time.Sleep(1500 * time.Millisecond)
	if s.teamInstOf(team).id != info.InstanceID {
		t.Fatal("closed at once though a member did not leave by itself")
	}
	reset(0)
	if err := info.Decode(gnet.NewReader(fc.want(uproto.TypeGInstanceTeamInfo))); err != nil || info.Oper != 2 || info.TeamID != team {
		t.Fatalf("GInstanceTeamInfo at the end %+v %v", info, err)
	}
	if s.teamInstOf(team).id != 0 {
		t.Fatal("the team still has the instance")
	}
}

// TestTyp1Empty: when a type 1 instance without players closes.
func TestTyp1Empty(t *testing.T) {
	mk := func(status int, left ...int64) *instWorld {
		in := &instWorld{t: &instTempl{typ: 1}, status: status, orig: map[int64]bool{1: true, 2: true}, left: map[int64]bool{}}
		for _, r := range left {
			in.left[r] = true
		}
		return in
	}
	beats := func(in *instWorld, age time.Duration) int {
		for i := 1; i <= 100; i++ {
			in.typ1Empty(age + time.Duration(i)*time.Second)
			if in.status == instStatusClosing {
				return i
			}
		}
		return 0
	}
	for _, c := range []struct {
		name string
		in   *instWorld
		age  time.Duration
		want int
	}{
		{"all left", mk(instStatusOpen, 1, 2), 0, 1},
		{"one lost the link, new", mk(instStatusOpen, 1), 0, 60},
		{"one lost the link, later", mk(instStatusOpen, 1), 5 * time.Minute, 10},
		{"finished", mk(instStatusFinish), 0, 10},
	} {
		if got := beats(c.in, c.age); got != c.want {
			t.Errorf("%s: closed after %d s, want %d", c.name, got, c.want)
		}
	}
}
