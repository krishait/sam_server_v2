package ctrl

import (
	"bytes"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"samnet/internal/uproto"
)

// Tests for team dungeon entry, world change (Purgatory J9) and team offline
// status, compared with the original ctrl behaviour.

func testLineHub(entries ...*lineEntry) *LineHub {
	h := &LineHub{bySID: map[uint32]*PeerConn{}, byLine: map[int32]*lineEntry{}}
	for _, e := range entries {
		if e.peer == nil {
			e.peer = &PeerConn{}
		}
		h.byLine[e.lineID] = e
	}
	return h
}

func testLine(id int32, cur, limit int32, attr uint32) *lineEntry {
	e := &lineEntry{lineID: id, playerLimit: limit, attr: attr}
	e.curPlayers.Store(cur)
	return e
}

func TestChooseLineOriginalScoring(t *testing.T) {
	wm := newWorldManager()
	for _, l := range []int32{1, 2, 3, 9} {
		wm.Register(&uproto.WorldRegister{LineID: l, WorldTid: 9, MaxPlayerCount: 100})
	}
	lines := testLineHub(
		testLine(1, 500, 1000, 0), // busy line, no quiet bonus
		testLine(2, 100, 1000, 0), // quiet (<20%)
		testLine(3, 0, 1000, 1),   // hidden
		testLine(9, 0, 1000, 0),   // line 9 is never load balanced
	)

	if got := wm.ChooseLine(lines, 9, 0, 0, true); got != 2 {
		t.Fatalf("quiet line should win, got %d", got)
	}
	// Without force the current line wins when it hosts the world.
	if got := wm.ChooseLine(lines, 9, 1, 0, false); got != 1 {
		t.Fatalf("current line should win without force, got %d", got)
	}
	// Team members on a line outweigh the quiet bonus.
	team := func(l int32) int {
		if l == 1 {
			return 1
		}
		return 0
	}
	if got := wm.ChooseLineForTeam(lines, 9, team, 0, 0, true); got != 1 {
		t.Fatalf("team line should win, got %d", got)
	}
	// Full line is skipped.
	lines.byLine[2].curPlayers.Store(1000)
	if got := wm.ChooseLine(lines, 9, 0, 0, true); got != 1 {
		t.Fatalf("full line should be skipped, got %d", got)
	}
	// Nothing usable for a known world: no switch (original returns -1),
	// never a line that does not host the world.
	lines.byLine[1].curPlayers.Store(1000)
	if got := wm.ChooseLine(lines, 9, 0, 0, true); got != 0 {
		t.Fatalf("expected no line, got %d", got)
	}
	// dst line hosting the world is honoured.
	if got := wm.ChooseLine(lines, 9, 0, 3, false); got != 3 {
		t.Fatalf("dst line should be used, got %d", got)
	}
}

func TestChooseLineSpreadsPicks(t *testing.T) {
	wm := newWorldManager()
	wm.Register(&uproto.WorldRegister{LineID: 1, WorldTid: 9, MaxPlayerCount: 10})
	wm.Register(&uproto.WorldRegister{LineID: 2, WorldTid: 9, MaxPlayerCount: 10})
	lines := testLineHub(testLine(1, 0, 1000, 0), testLine(2, 0, 1000, 0))
	a := wm.ChooseLine(lines, 9, 0, 0, true)
	b := wm.ChooseLine(lines, 9, 0, 0, true)
	if a == b {
		t.Fatalf("back-to-back picks should spread over lines, got %d and %d", a, b)
	}
}

type switchHarness struct {
	srv     *Server
	gate    *PeerConn
	gatePID uint32
	gs      map[int32]*PeerConn
	frames  map[int32]chan testFrame
	gateFr  chan testFrame
}

type testFrame struct {
	tid     uint32
	payload []byte
}

func startSwitchHarness(t *testing.T, lineIDs ...int32) *switchHarness {
	t.Helper()
	cfg := DefaultConfig()
	cfg.CtrlListen = "127.0.0.1:0"
	cfg.LineListen = "127.0.0.1:0"
	cfg.DBAddr = "127.0.0.1:1"
	cfg.QueryAddr = ""
	cfg.BillingAddr = ""
	cfg.HestiaAddr = ""
	srv := NewServer(cfg, NewPermissiveAuthChecker())
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	h := &switchHarness{srv: srv, gs: map[int32]*PeerConn{}, frames: map[int32]chan testFrame{}, gateFr: make(chan testFrame, 64)}

	gr, err := net.Dial("tcp", srv.gates.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { gr.Close() })
	h.gate = newPeerConn("mock-gate", 1, gr)
	go readPeerFrames(h.gate, func(tid uint32, p []byte) { h.gateFr <- testFrame{tid, bytes.Clone(p)} })

	for _, id := range lineIDs {
		id := id
		r, err := net.Dial("tcp", srv.lines.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { r.Close() })
		pc := newPeerConn("mock-gs", 1, r)
		ch := make(chan testFrame, 64)
		h.gs[id] = pc
		h.frames[id] = ch
		go readPeerFrames(pc, func(tid uint32, p []byte) {
			if uproto.IsRPC(tid) && len(p) >= 4 && tid == uproto.TypeInstanceCreate {
				xid := binary.BigEndian.Uint32(p[:4])
				_ = pc.SendRPCResponse(tid, xid, &uproto.InstanceCreateRes{Retcode: 0, InstanceID: 7777})
				return
			}
			ch <- testFrame{tid, bytes.Clone(p)}
		})
		_ = pc.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{ID: id, PlayerLimit: 1000})
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && (srv.gates.Count() == 0 || srv.lines.Count() < len(lineIDs)) {
		time.Sleep(10 * time.Millisecond)
	}
	if srv.gates.Count() == 0 || srv.lines.Count() < len(lineIDs) {
		t.Fatal("gate or lines did not connect")
	}
	srv.gates.mu.RLock()
	for _, p := range srv.gates.gates {
		h.gatePID = p.sid
	}
	srv.gates.mu.RUnlock()
	srv.gates.BindGateID(1, h.gatePID)
	return h
}

func (h *switchHarness) online(roleID int64, usid uint32, line int32) {
	aid := []byte("uid_" + string(rune('a'+roleID%26)) + string(rune('a'+usid%26)))
	h.srv.acct.Put(&AccountSession{AccountID: aid, AccountKey: string(aid), GateSID: h.gatePID, GateID: 1, UclientSid: usid, RoleID: roleID})
	h.srv.roles.SetOnline(&OnlineRole{RoleID: roleID, AccountID: aid, AccountKey: string(aid), GateSID: h.gatePID, GateID: 1, UclientSid: usid, LineID: line})
}

func (h *switchHarness) team(leader int64, members ...int64) int64 {
	tm := h.srv.teams
	tm.mu.Lock()
	defer tm.mu.Unlock()
	id := tm.allocTeamIDLocked()
	t := &TeamInfo{
		ID: id, LeaderID: leader, Members: append([]int64{leader}, members...),
		MemberSnapshots: map[int64]uproto.TeamMember{}, MemberStatus: map[int64]uproto.TeamMemberInfo{},
		OfflineSince: map[int64]time.Time{}, InstMembers: map[int64]bool{},
	}
	tm.teams[id] = t
	for _, m := range t.Members {
		tm.roleTeam[m] = id
	}
	return id
}

func waitFrame(t *testing.T, ch chan testFrame, tid uint32, what string) []byte {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		select {
		case f := <-ch:
			if f.tid == tid {
				return f.payload
			}
		case <-timeout:
			t.Fatalf("timeout waiting for %s", what)
		}
	}
}

func noFrame(t *testing.T, ch chan testFrame, tid uint32, d time.Duration, what string) {
	t.Helper()
	timeout := time.After(d)
	for {
		select {
		case f := <-ch:
			if f.tid == tid {
				t.Fatalf("unexpected %s", what)
			}
		case <-timeout:
			return
		}
	}
}

// Purgatory: world change must use reason/login_type 4 (world + position given),
// carry the team id and the gate login fields, and the old line's logout after
// the switch must not drop the client.
func TestPlayerChangeWorldReason4AndStaleLogout(t *testing.T) {
	h := startSwitchHarness(t, 1, 2)
	_ = h.gs[1].SendProto(uproto.TypeWorldRegister, &uproto.WorldRegister{LineID: 1, WorldTid: 1, MaxPlayerCount: 1000})
	_ = h.gs[2].SendProto(uproto.TypeWorldRegister, &uproto.WorldRegister{LineID: 2, WorldTid: 9, MaxPlayerCount: 1000})
	time.Sleep(50 * time.Millisecond)

	const role, mate = int64(4097), int64(8193)
	h.online(role, 501, 1)
	h.online(mate, 502, 2)
	teamID := h.team(role, mate)
	sess := h.srv.acct.FindByRoleID(role)
	h.srv.acct.SetLoginExtras(sess.AccountID, []byte("chan"), []byte("dev"), []uint8{1, 2, 3}, []byte("extra"))

	pos := uproto.UCoordinate{WorldID: 9, X: 10, Y: 20, Z: 30}
	_ = h.gs[1].SendProto(uproto.TypePlayerChangeWorld, &uproto.PlayerChangeWorld{Roleid: role, WorldTid: 9, WorldPos: pos, ForceChooseLine: 1})
	var pcl uproto.PlayerChangeLine
	if err := decodeProto(waitFrame(t, h.frames[1], uproto.TypePlayerChangeLine, "PlayerChangeLine"), &pcl); err != nil {
		t.Fatal(err)
	}
	if pcl.LineID != 2 || pcl.Reason != 4 || pcl.WorldTid != 9 || pcl.WorldPos.X != 10 {
		t.Fatalf("bad PlayerChangeLine: %+v", pcl)
	}

	_ = h.gs[1].SendProto(uproto.TypePlayerChangeLineRe, &uproto.PlayerChangeLineRe{Roleid: role, UclientSid: 501, LineID: 2, WorldPos: pos, WorldTid: 9, Reason: 4})
	var pl uproto.PlayerLogin
	if err := decodeProto(waitFrame(t, h.frames[2], uproto.TypePlayerLogin, "PlayerLogin"), &pl); err != nil {
		t.Fatal(err)
	}
	if pl.LoginType != 4 || pl.WorldTid != 9 || pl.X != 10 || pl.TeamID != teamID {
		t.Fatalf("bad switch PlayerLogin: %+v", pl)
	}
	if string(pl.ChannelName) != "chan" || string(pl.DeviceModel) != "dev" || !bytes.Equal(pl.Auth, []uint8{1, 2, 3}) || string(pl.ExtraInfo) != "extra" {
		t.Fatalf("switch PlayerLogin lost gate login fields: %+v", pl)
	}

	// The old line lets the role go while the switch is still running.
	logout := &uproto.PlayerLogout{Roleid: role, GateID: 1, UclientSid: 501}
	_ = h.gs[1].SendProto(uproto.TypePlayerLogout, logout)
	noFrame(t, h.gateFr, uproto.TypePlayerLogout, 200*time.Millisecond, "PlayerLogout to gate during switch")

	_ = h.gs[2].SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{Roleid: role, SrcLineID: 2, UclientSid: 501, WorldTid: 9})
	waitFrame(t, h.gateFr, uproto.TypePlayerChangeLineRe, "PlayerChangeLineRe to gate")

	// ... or after it finished.
	_ = h.gs[1].SendProto(uproto.TypePlayerLogout, logout)
	noFrame(t, h.gateFr, uproto.TypePlayerLogout, 200*time.Millisecond, "PlayerLogout to gate after switch")
	if o, ok := h.srv.roles.GetOnline(role); !ok || o.LineID != 2 {
		t.Fatalf("role should stay online on line 2, got %+v ok=%v", o, ok)
	}

	// A logout from the line that owns the role still works.
	_ = h.gs[2].SendProto(uproto.TypePlayerLogout, logout)
	waitFrame(t, h.gateFr, uproto.TypePlayerLogout, "real PlayerLogout to gate")
	if _, ok := h.srv.roles.GetOnline(role); ok {
		t.Fatal("role should be offline after logout from its own line")
	}
}

// Team dungeon with Mode != 0: members are asked (InstanceCreate_Re addressed to
// them) instead of being pulled in; non-team instance types do not touch members.
func TestTeamInstanceCreateNotifiesMembersByMode(t *testing.T) {
	h := startSwitchHarness(t, 1, 2)
	_ = h.gs[2].SendProto(uproto.TypeInstanceServerRegister, &uproto.InstanceServerRegister{
		LineID: 2,
		OpenList: []uproto.InstanceOpenInfo{
			{TID: 5001, WorldTID: 5001, InstanceType: 1, Mode: 1},
			{TID: 5002, WorldTID: 5002, InstanceType: 1, Mode: 0},
			{TID: 5003, WorldTID: 5003, InstanceType: 2, Mode: 0},
		},
	})
	time.Sleep(50 * time.Millisecond)
	const leader, mate = int64(4097), int64(8193)
	h.online(leader, 501, 1)
	h.online(mate, 502, 1)
	teamID := h.team(leader, mate)

	create := func(tid int32) {
		_ = h.gs[1].SendProto(uproto.TypeInstanceCreateRequest, &uproto.InstanceCreateRequest{TID: tid, Roleid: leader, TeamID: teamID})
	}
	collect := func() []testFrame {
		var out []testFrame
		timeout := time.After(300 * time.Millisecond)
		for {
			select {
			case f := <-h.frames[1]:
				out = append(out, f)
			case <-timeout:
				return out
			}
		}
	}

	// Mode 1: leader gets create re + change line, member gets create re only.
	create(5001)
	var mateRe, mateMove int
	for _, f := range collect() {
		switch f.tid {
		case uproto.TypeInstanceCreateRe:
			var re uproto.InstanceCreateRe
			_ = decodeProto(f.payload, &re)
			if re.NotifierID == mate {
				if re.InstanceID != 7777 || re.LineID != 2 || re.TeamID != teamID {
					t.Fatalf("bad member InstanceCreateRe: %+v", re)
				}
				mateRe++
			}
		case uproto.TypePlayerChangeLine:
			var pcl uproto.PlayerChangeLine
			_ = decodeProto(f.payload, &pcl)
			if pcl.Roleid == mate {
				mateMove++
			}
		}
	}
	if mateRe != 1 || mateMove != 0 {
		t.Fatalf("mode 1: member re=%d move=%d, want 1/0", mateRe, mateMove)
	}

	// Mode 0: member is moved with reason 10.
	create(5002)
	mateMove = 0
	for _, f := range collect() {
		if f.tid == uproto.TypePlayerChangeLine {
			var pcl uproto.PlayerChangeLine
			_ = decodeProto(f.payload, &pcl)
			if pcl.Roleid == mate {
				if pcl.Reason != 10 || pcl.LineID != 2 {
					t.Fatalf("bad member PlayerChangeLine: %+v", pcl)
				}
				mateMove++
			}
		}
	}
	if mateMove != 1 {
		t.Fatalf("mode 0: member moves=%d, want 1", mateMove)
	}

	// Non-team instance type: member untouched.
	create(5003)
	for _, f := range collect() {
		var who int64
		switch f.tid {
		case uproto.TypePlayerChangeLine:
			var pcl uproto.PlayerChangeLine
			_ = decodeProto(f.payload, &pcl)
			who = pcl.Roleid
		case uproto.TypeInstanceCreateRe:
			var re uproto.InstanceCreateRe
			_ = decodeProto(f.payload, &re)
			who = re.NotifierID
		}
		if who == mate {
			t.Fatalf("non-team instance notified member: tid=%d", f.tid)
		}
	}

	// The member's switch into the instance carries the team id, so the GS
	// team instance does not kick them.
	_ = h.gs[1].SendProto(uproto.TypePlayerChangeLineRe, &uproto.PlayerChangeLineRe{
		Roleid: mate, UclientSid: 502, LineID: 2, WorldTid: 5002, Reason: 10,
		WorldPos: uproto.UCoordinate{WorldID: 7777},
	})
	var pl uproto.PlayerLogin
	if err := decodeProto(waitFrame(t, h.frames[2], uproto.TypePlayerLogin, "member PlayerLogin"), &pl); err != nil {
		t.Fatal(err)
	}
	if pl.LoginType != 10 || pl.WorldTid != 7777 || pl.TeamID != teamID {
		t.Fatalf("bad member instance PlayerLogin: %+v", pl)
	}
}

// Offline team members show line 0 (offline), never -1 ("Опека"); a GS logout
// keeps the leader, an account disconnect passes leadership on.
func TestTeamOfflineLineAndLeader(t *testing.T) {
	h := startSwitchHarness(t, 1)
	const leader, mate = int64(4097), int64(8193)
	h.online(leader, 501, 1)
	h.online(mate, 502, 1)
	teamID := h.team(leader, mate)
	tm := h.srv.teams

	h.srv.roles.RemoveOnline(leader)
	tm.OnRoleOfflineMode(leader, TeamOfflineKeepLeader)
	notify := waitFrame(t, h.gateFr, uproto.TypeTeamLineNotify, "TeamLineNotify")
	var tl uproto.TeamLineNotify
	if err := decodeProto(notify, &tl); err != nil {
		t.Fatal(err)
	}
	if tl.Roleid != leader || tl.LineID != 0 {
		t.Fatalf("offline member must be line 0, got %+v", tl)
	}
	if !tm.IsLeader(teamID, leader) {
		t.Fatal("GS logout must keep the leader")
	}
	tm.mu.Lock()
	members := tm.refreshSnapshotsLocked(tm.teams[teamID])
	tm.mu.Unlock()
	for _, m := range members {
		if m.Roleid == leader && m.LineID != 0 {
			t.Fatalf("offline snapshot line=%d, want 0", m.LineID)
		}
		if m.Roleid == mate && m.LineID != 1 {
			t.Fatalf("online snapshot line=%d, want 1", m.LineID)
		}
	}

	tm.OnRoleOfflineMode(leader, TeamOfflineChangeLeader)
	if !tm.IsLeader(teamID, mate) {
		t.Fatal("account disconnect must pass leadership to the online member")
	}
}
