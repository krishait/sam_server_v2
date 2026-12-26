package gogs

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/config"
	"samnet/internal/ctrl"
	"samnet/internal/gate"
	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/gsbot"
	"samnet/internal/gsproto"
	"samnet/internal/handler"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := ln.Addr().String()
	_ = ln.Close()
	return a
}

func enc(m interface{ Encode(*gnet.Writer) }) []byte {
	w := gnet.NewWriter(64)
	m.Encode(w)
	return w.Bytes()
}

func seedRole(t *testing.T, st *store.Store, aid string, roleID int64, name string, world int32, x, z float32) {
	t.Helper()
	if err := st.WriteTx(func(tx *store.Tx) error {
		acc := &uproto.Account{Accountname: []byte("acc_" + aid), Rolelist: []int64{roleID}, Status: 1}
		rb := &uproto.RoleBase{Const0: 1, Id: roleID, Name: uproto.EncodeUTF16LE(name), Accountid: []byte(aid),
			Gender: 1, Status: uproto.BaseStatusDefault, SrcClusterId: 2}
		rd := &uproto.RoleDetail{Const0: 1, Id: roleID, Prof: 2, Level: 30, WorldTid: world, Posx: x, Posy: 10, Posz: z}
		k := uproto.KeyI64(roleID)
		for _, kv := range []struct {
			tbl string
			key []byte
			val []byte
		}{
			{"account", uproto.KeyOctets([]byte(aid)), enc(acc)},
			{"base", k, enc(rb)},
			{"rolename", uproto.KeyOctets(rb.Name), k},
			{"detail", k, enc(rd)},
			{"bag", k, enc(&uproto.RoleBag{})},
			{"task", k, enc(&uproto.RoleTask{})},
			{"friends", k, enc(&uproto.FriendList{})},
		} {
			if err := tx.Put(kv.tbl, kv.key, kv.val); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timeout waiting for %s", what)
}

// testCtrlData is the game data of the ctrl of startTestLine; without it nothing costs.
var testCtrlData string

// testOnS2C sees the messages of the clients of startTestLine that enter after it is set.
var testOnS2C func(*gsproto.Msg)

type testEnter = func(uid string, roleID int64, onFrame ...func(uint32, []byte)) (*gsbot.Bot, *gsbot.State)

// startTestLine runs db + ctrl + gate (all Go) with the Go gs as line 6;
// enter logs a gsbot client in on it.
func startTestLine(t *testing.T, st *store.Store, edit func(*Config)) (*Server, testEnter) {
	t.Helper()
	line, enter, _ := startTestCluster(t, st, 2, nil, edit)
	return line, enter
}

// startTestCluster is startTestLine for a server with this cluster id; it also
// returns the address of its gate.
func startTestCluster(t *testing.T, st *store.Store, cluster int32, editCtrl func(*ctrl.Config), edit func(*Config)) (*Server, testEnter, string) {
	t.Helper()
	dbAddr := freeAddr(t)
	dbCfg := config.Default()
	dbCfg.Listen = dbAddr
	dbCfg.ClusterID = cluster
	dbSrv := &gnetsrv.Server{Disp: handler.New(dbCfg, st), MaxFrame: dbCfg.MaxFrameBytes}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dbSrv.Close() })

	ctrlGate, ctrlLine := freeAddr(t), freeAddr(t)
	cc := ctrl.DefaultConfig()
	cc.ClusterID = cluster
	cc.CtrlListen, cc.LineListen, cc.DBAddr = ctrlGate, ctrlLine, dbAddr
	cc.QueryAddr, cc.BillingAddr, cc.HestiaAddr, cc.CentralCtrlAddr, cc.CentralCtrlListen = "", "", "", "", ""
	cc.GateVersion = 17859
	cc.BaseDataPath = testCtrlData
	cc.DataDataVersion, cc.DataStructVersion, cc.TaskDataVersion, cc.TaskStructVersion = 229089, 1, 231332, 101
	if editCtrl != nil {
		editCtrl(&cc)
	}
	cs := ctrl.NewServer(cc, ctrl.NewPermissiveAuthChecker())
	if err := cs.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })

	gs := gate.NewGateServer(gate.InstanceConfig{ID: 1, GateListen: "127.0.0.1:0", LineListen: "127.0.0.1:0",
		CtrlAddr: ctrlGate, MaxAccounts: 100, HalfLoginAccounts: 100, ClientVersion: 210})
	if err := gs.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { gs.Close() })

	cfg := DefaultConfig()
	cfg.CtrlAddr, cfg.DBAddr = ctrlLine, dbAddr
	cfg.Gates = []GateAddr{{ID: 1, Addr: gs.LineAddr().String()}}
	cfg.DataDataVersion, cfg.DataStructVersion, cfg.TaskDataVersion, cfg.TaskStructVersion = 229089, 1, 231332, 101
	cfg.SaveRoles = true
	if edit != nil {
		edit(&cfg)
	}
	line := New(cfg)
	line.Start()
	t.Cleanup(line.Close)
	waitFor(t, "line registered", func() bool {
		s := line.Stats()
		return line.Ready() && s["ctrl.LineRegister"] > 0 && s["gate.LineRegister"] > 0
	})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return line, func(uid string, roleID int64, onFrame ...func(uint32, []byte)) (*gsbot.Bot, *gsbot.State) {
		var b *gsbot.Bot
		var err error
		for i := 0; i < 50; i++ { // gate needs a moment to learn line limits
			if b, err = gsbot.Dial(gsbot.Config{Addr: gs.ClientAddr().String(), UID: uid, Token: "t", Timeout: 5 * time.Second, Logf: t.Logf}); err != nil {
				t.Fatal(err)
			}
			if err = b.Login(); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, l := range b.Lines {
				found = found || l.ID == 6
			}
			if found {
				break
			}
			b.Close()
			time.Sleep(100 * time.Millisecond)
		}
		if err := b.EnterWorld(roleID, 6); err != nil {
			t.Fatalf("%s enter world: %v", uid, err)
		}
		b.OnS2C = testOnS2C
		stt := b.Track()
		if len(onFrame) > 0 {
			b.OnFrame = onFrame[0]
		}
		go func() { _ = b.Run(ctx) }()
		_ = b.Send("get_all_data", nil)
		return b, stt
	}, gs.ClientAddr().String()
}

// TestGoLineEndToEnd runs db + ctrl + gate (all Go) with the Go gs as line 6
// and two gsbot clients: login, enter world, see each other, move, leave.
func TestGoLineEndToEnd(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	seedRole(t, st, "bot1", 65537, "Alpha", 1, 100, 100)
	seedRole(t, st, "bot2", 65538, "Beta", 1, 120, 100)

	line, enter := startTestLine(t, st, nil)
	b1, s1 := enter("bot1", 65537)
	defer b1.Close()
	waitFor(t, "bot1 self_info", func() bool { return s1.Snapshot().Self.Known })
	if sn := s1.Snapshot(); sn.Self.ID != 65537 || sn.Self.X != 100 || sn.Self.Level != 30 {
		t.Fatalf("bot1 self: %+v", sn.Self)
	}

	waitFor(t, "bot1 world_status and player_skin_data", func() bool { // entry.go
		c := s1.Snapshot().Counts
		return c["world_status"] == 1 && c["player_skin_data"] == 1 && c["self_info"] == 1
	})

	b2, s2 := enter("bot2", 65538)
	defer b2.Close()
	waitFor(t, "bots see each other", func() bool {
		return len(s1.Snapshot().Objects) == 1 && len(s2.Snapshot().Objects) == 1
	})

	if err := b2.Move(125, 10, 105, 1, 500, 600, 3); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "bot1 sees bot2 move", func() bool {
		o := s1.Snapshot().Objects
		return len(o) == 1 && o[0].X == 125 && o[0].Z == 105
	})

	if err := b2.Move(400, 10, 400, 1, 500, 600, 3); err != nil { // out of view
		t.Fatal(err)
	}
	waitFor(t, "bot2 out of view", func() bool {
		return len(s1.Snapshot().Objects) == 0 && len(s2.Snapshot().Objects) == 0
	})

	b2.Close() // gate -> ctrl logout -> PlayerOffline -> PutRole
	waitFor(t, "bot2 left line", func() bool { return line.World().Get(65538) == nil })
	waitFor(t, "position saved", func() bool {
		var rd uproto.RoleDetail
		_ = st.ReadTx(func(tx *store.Tx) error {
			if raw, ok, _ := tx.Get("detail", uproto.KeyI64(65538)); ok {
				_ = rd.Decode(gnet.NewReader(raw))
			}
			return nil
		})
		return rd.Posx == 400 && rd.Posz == 400 && rd.Level == 30
	})
	t.Logf("stats: %v", line.Stats())
}

// TestHandleLoginNewbieWorld899Fallback verifies that newly created roles whose
// template DB record uses world 899 are redirected to world 7 (105, 0.0022, -91)
// like C++ gs do_login, while active instance logins (world >= 30000) are not.
func TestHandleLoginNewbieWorld899Fallback(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const roleID = int64(65541)
	seedRole(t, st, "newbie899", roleID, "Newbie", 899, -77.8, -7.6)

	line, enter := startTestLine(t, st, func(cfg *Config) {
		cfg.DefaultWorld = 1
	})
	b, s1 := enter("newbie899", roleID)
	defer b.Close()
	waitFor(t, "newbie self_info", func() bool { return s1.Snapshot().Self.Known })
	sn := s1.Snapshot()
	if sn.Self.X != newbiePosX || sn.Self.Z != newbiePosZ {
		t.Fatalf("newbie login pos=(%v,%v), want (%v,%v)", sn.Self.X, sn.Self.Z, newbiePosX, newbiePosZ)
	}
	p := line.World().Get(roleID)
	if p == nil || p.WorldTid != newbieWorldTid || p.Y != newbiePosY {
		t.Fatalf("newbie server state=%+v, want world=%d y=%v", p, newbieWorldTid, newbiePosY)
	}
	if line.World().Get(roleID) != nil {
		// Also verify instLogin path (from == "instance") preserves world >= 30000.
		if line.npcs == nil {
			line.npcs = &npcSystem{
				worlds: map[int32]*npcWorld{},
				insts:  map[int32]*npcInstWorld{},
			}
		}
		instKey := int32(instKeyBase + 5)
		stInst := line.instSt()
		stInst.mu.Lock()
		inst := &instWorld{
			id:      instIDBase + 77,
			key:     instKey,
			t:       &instTempl{id: 1, mapTid: 109},
			status:  instStatusOpen,
			entered: map[int64]bool{},
			pending: map[int64]place{roleID: {world: 7, x: 105, y: 0.0022, z: -91}},
			players: map[int64]*instPlayer{},
			dying:   map[int64]int{},
			damage:  map[int64]int64{},
			orig:    map[int64]bool{roleID: true},
			left:    map[int64]bool{},
			last:    map[int64]place{},
			stop:    make(chan struct{}),
		}
		stInst.byID[inst.id] = inst
		stInst.byKey[instKey] = inst
		stInst.mu.Unlock()
		line.handleLogin(&uproto.PlayerLogin{
			Roleid:    roleID,
			LoginType: instLoginType,
			WorldTid:  int32(inst.id),
			GateID:    1,
		})
		if p2 := line.World().Get(roleID); p2 == nil || p2.WorldTid != instKey {
			t.Fatalf("instance login was redirected: got %+v, want world=%d", p2, instKey)
		}
		line.instClose(inst)
	}
}
