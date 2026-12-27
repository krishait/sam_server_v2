package gogs

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/gnet"
	"samnet/internal/gsbot"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

const platformTestTid = 4147 // a team dungeon that may start not full

// platformStore is the database of a server; detail reads (and edits) the role.
func platformStore(t *testing.T) (st *store.Store, detail func(int64, func(*uproto.RoleDetail)) uproto.RoleDetail) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, func(role int64, edit func(*uproto.RoleDetail)) (d uproto.RoleDetail) {
		t.Helper()
		if err := st.WriteTx(func(tx *store.Tx) error {
			raw, _, _ := tx.Get("detail", uproto.KeyI64(role))
			if err := d.Decode(gnet.NewReader(raw)); err != nil || edit == nil {
				return err
			}
			edit(&d)
			return tx.Put("detail", uproto.KeyI64(role), enc(&d))
		}); err != nil {
			t.Fatal(err)
		}
		return d
	}
}

// platformRole puts a player of level 60 at 10, -106, 54.
func platformRole(t *testing.T, st *store.Store, detail func(int64, func(*uproto.RoleDetail)) uproto.RoleDetail, uid string, role int64, name string) {
	t.Helper()
	seedRole(t, st, uid, role, name, 10, -106, 54)
	detail(role, func(d *uproto.RoleDetail) {
		d.Level, d.Prof, d.CampIndex, d.Posy = 60, 1, 255, 0
		d.LastTimeDailyUpdate = int32(time.Now().Add(-26 * time.Hour).Unix())
	})
}

// platformLine sets up a line with the original data and a skillhost of its own.
func platformLine(t *testing.T) func(*Config) {
	t.Helper()
	bin, gs, conf, data := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN"), os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || conf == "" || data == "" || os.Getenv("GAMEDATA_BASE") == "" {
		t.Skip("set GOGS_SKILLHOST, GOGS_GS_BIN, GOGS_GS_CONF, GOGS_GS_DATA, GAMEDATA_BASE")
	}
	addr := freeAddr(t)
	cmd := exec.Command(bin, "-listen", addr, "-gs", gs)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	time.Sleep(2 * time.Second)
	testCtrlData = os.Getenv("GAMEDATA_BASE")
	t.Cleanup(func() { testCtrlData = "" })
	return func(cfg *Config) {
		cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost = conf, data, os.Getenv("GOGS_GS_EXT"), addr
	}
}

// TestPlatformDungeon is the group search from the button to the way back: the
// registration, the question, the instance of the matched team and the visit of
// the day, which the client must get without asking for get_all_data again.
func TestPlatformDungeon(t *testing.T) {
	const role = int64(65537)
	edit := platformLine(t)
	st, detail := platformStore(t)
	platformRole(t, st, detail, "bot1", role, "Alpha")
	line, enter := startTestLine(t, st, edit)
	waitFor(t, "the dungeons in ctrl", func() bool { return line.Stats()["instance.registered"] > 0 })

	var mu sync.Mutex
	cancels := 0
	regs, invites := []uproto.PlatformRegisterRe{}, []uproto.PlatformTeamInvite{}
	b, s := enter("bot1", role, func(typ uint32, body []byte) {
		mu.Lock()
		defer mu.Unlock()
		switch typ {
		case uproto.TypePlatformCancelRe:
			cancels++
		case uproto.TypePlatformRegisterRe:
			var m uproto.PlatformRegisterRe
			if m.Decode(gnet.NewReader(body)) == nil {
				regs = append(regs, m)
			}
		case uproto.TypePlatformTeamInvite:
			var m uproto.PlatformTeamInvite
			if m.Decode(gnet.NewReader(body)) == nil {
				invites = append(invites, m)
			}
		}
	})
	defer func() { b.Close() }()
	waitFor(t, "self_info", func() bool { return s.Snapshot().Self.Known })
	time.Sleep(time.Second)
	count := func(name string) int { return s.Snapshot().Counts[name] }
	p := func() *Player { return line.world.Get(role) }
	register := func(b *gsbot.Bot, typ, tid int32) uproto.PlatformRegisterRe {
		t.Helper()
		mu.Lock()
		n := len(regs)
		mu.Unlock()
		if err := b.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: role, PlatformType: typ, TID: tid}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the answer to the registration", func() bool { mu.Lock(); defer mu.Unlock(); return len(regs) > n })
		mu.Lock()
		defer mu.Unlock()
		return regs[n]
	}

	if re := register(b, platformTeam, platformTestTid); re.Retcode != 0 || re.TID != platformTestTid {
		t.Fatalf("registration: %+v", re)
	}
	times := count("player_instance_times_data")
	waitFor(t, "the question", func() bool { mu.Lock(); defer mu.Unlock(); return len(invites) > 0 })
	mu.Lock()
	inv := invites[0]
	mu.Unlock()
	if err := b.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Roleid: role, TID: inv.TID, WaitTeamID: inv.WaitTeamID}); err != nil {
		t.Fatal(err)
	}
	var inst *instWorld
	waitFor(t, "the dungeon", func() bool {
		if q := p(); q != nil {
			inst = line.instOfKey(line.world.snap(q).WorldTid)
		}
		return inst != nil
	})
	if err := b.ConfirmEnterWorld(); err != nil {
		t.Fatal(err)
	}
	if inst.t.id != platformTestTid || inst.team == 0 {
		t.Fatalf("in %d, team %d", inst.t.id, inst.team)
	}
	waitFor(t, "the visits of the day", func() bool { return count("player_instance_times_data") > times })
	if n := line.instLimitOf(p()).times[platformTestTid]; n != 1 {
		t.Fatalf("visits %d, want 1", n)
	}

	// back to where he was; ctrl takes no registration from a matched team (0x71)
	if re := register(b, platformTeam, platformTestTid); re.Retcode != 0x71 {
		t.Fatalf("registration from inside: %+v", re)
	}
	if err := b.SendRaw([]byte{41, 0}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the way back", func() bool { q := p(); return q != nil && line.world.snap(q).WorldTid == 10 })
	_ = b.ConfirmEnterWorld()

	// the visits of the day are used up: no registration; bought back for
	// crystals: registered again, and out of the queue when they are gone
	tm := line.instTemplOf(platformTestTid)
	use := func(n int32) {
		l, st := line.instLimitOf(p()), line.instSt()
		st.mu.Lock()
		l.times[tm.id] = n
		st.mu.Unlock()
	}
	use(tm.daily)
	// the empty instance closes, ctrl makes a usual team of the matched one
	waitFor(t, "the end of the dungeon", func() bool { return line.instOfKey(inst.key) == nil })
	time.Sleep(200 * time.Millisecond)
	if re := register(b, platformTeam, platformTestTid); re.Retcode != errInstTimes {
		t.Fatalf("registration with the visits used up: %+v", re)
	}
	line.addBindCash(p(), 100, cashReason{typ: cashInstance, id: 1}, bindFromInstance)
	times = count("player_instance_times_data")
	if err := b.Send("reset_instance_times", map[string]any{"instance_tid": platformTestTid}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the visits bought back", func() bool { return count("player_instance_times_data") > times })
	if re := register(b, platformTeam, platformTestTid); re.Retcode != 0 {
		t.Fatalf("registration after the reset: %+v", re)
	}
	use(tm.daily)
	line.platformRecheck(p())
	waitFor(t, "out of the queue", func() bool { mu.Lock(); defer mu.Unlock(); return cancels > 0 })
	use(1)

	// ctrl takes him to the cross server: saved, gone, answered
	line.handleChangeCS(&uproto.PlayerChangeCS{Roleid: role, Flag: 1, UclientSid: p().UclientSid + 1})
	if p() == nil {
		t.Fatal("left for a stranger")
	}
	line.handleChangeCS(&uproto.PlayerChangeCS{Roleid: role, Flag: 1, UclientSid: p().UclientSid})
	if p() != nil {
		t.Fatal("still here")
	}
	d := detail(role, nil)
	if n := parseInstLimit(d.InstanceLimitData).times[tm.id]; n != 1 {
		t.Fatalf("saved visits %d, want 1", n)
	}
}

// TestPlatformCross is the same way with a cross server: the queue of the own
// server hands the player over, the cross server makes the dungeon, the player
// comes with his data and goes back with what he got there.
func TestPlatformCross(t *testing.T) {
	const role = int64(65537)
	edit, editCross := platformLine(t), platformLine(t)
	st, detail := platformStore(t)
	platformRole(t, st, detail, "bot1", role, "Alpha")
	stCross, _ := platformStore(t)
	central := freeAddr(t)
	cross, _, gateCross := startTestCluster(t, stCross, 100, func(c *ctrl.Config) { c.CentralCS, c.CentralCtrlListen = true, central }, editCross)
	line, enter, gateHome := startTestCluster(t, st, 2, func(c *ctrl.Config) { c.CentralCtrlAddr = central }, edit)
	for _, s := range []*Server{line, cross} {
		waitFor(t, "the dungeons in ctrl", func() bool { return s.Stats()["instance.registered"] > 0 })
	}

	// played as "rescue of the animals": its quest of the day (1871: be there) is
	// the counter "1/1" of the event
	x := *cross.instTemplOf(8516)
	x.id = platformTestTid
	*cross.instTemplOf(platformTestTid) = x

	regs, invites, moves := make(chan uproto.PlatformRegisterRe, 8), make(chan uproto.PlatformTeamInvite, 8), make(chan uproto.ChangeCSRe, 8)
	onFrame := func(typ uint32, body []byte) {
		r := gnet.NewReader(body)
		switch typ {
		case uproto.TypePlatformRegisterRe:
			var m uproto.PlatformRegisterRe
			if m.Decode(r) == nil {
				regs <- m
			}
		case uproto.TypePlatformTeamInvite:
			var m uproto.PlatformTeamInvite
			if m.Decode(r) == nil {
				invites <- m
			}
		case uproto.TypeChangeCSRe:
			var m uproto.ChangeCSRe
			if m.Decode(r) == nil {
				moves <- m
			}
		}
	}
	b, s := enter("bot1", role, onFrame)
	waitFor(t, "self_info", func() bool { return s.Snapshot().Self.Known })
	time.Sleep(time.Second)

	// the transformation battle is no battlefield: refused, not left without an answer
	register := func(typ, tid, want int32) {
		t.Helper()
		if err := b.SendProto(uproto.TypePlatformRegister, &uproto.PlatformRegister{Roleid: role, PlatformType: typ, TID: tid}); err != nil {
			t.Fatal(err)
		}
		if re := platformWaitFor(t, "the answer to the registration", regs); re.Retcode != want {
			t.Fatalf("registration %d/%d: %+v", typ, tid, re)
		}
	}
	register(platformBattle, 13807, errInstClosedTime)
	register(platformChaos, 7250, errInstItem)
	register(platformTeam, platformTestTid, 0)
	inv := platformWaitFor(t, "the question", invites)
	if err := b.SendProto(uproto.TypePlatformTeamInviteRe, &uproto.PlatformTeamInviteRe{Roleid: role, PlatformType: inv.PlatformType, TID: inv.TID,
		PoolID: inv.PoolID, WaitTeamID: inv.WaitTeamID}); err != nil {
		t.Fatal(err)
	}

	follow := func(gate string, flag uint8, src int32) {
		t.Helper()
		re := platformWaitFor(t, "the change of the server", moves)
		if re.Retcode != 0 || re.Flag != flag {
			t.Fatalf("change of the server: %+v, want flag %d", re, flag)
		}
		b.Close()
		n, err := b.ChangeServer(gate, &re, src)
		if err != nil {
			t.Fatal(err)
		}
		b, s = n, n.Track()
		b.OnFrame = onFrame
		go func() { _ = n.Run(context.Background()) }()
	}
	follow(gateCross, 1, 2)
	defer func() { b.Close() }()
	var inst *instWorld
	waitFor(t, "the dungeon on the cross server", func() bool {
		if p := cross.world.Get(role); p != nil {
			inst = cross.instOfKey(cross.world.snap(p).WorldTid)
		}
		return inst != nil
	})
	if line.world.Get(role) != nil {
		t.Fatal("still on the own server")
	}
	waitFor(t, "the visits of the day", func() bool { return s.Snapshot().Counts["player_instance_times_data"] > 0 })
	p := cross.world.Get(role)
	if p.Level != 60 || cross.instLimitOf(p).times[platformTestTid] != 1 {
		t.Fatalf("level %d, visits %d", p.Level, cross.instLimitOf(p).times[platformTestTid])
	}
	cross.addBindCash(p, 100, cashReason{typ: cashInstance, id: 1}, bindFromInstance)
	waitFor(t, "the quest of the day", func() bool { return dailyDone(cross, role, 1781) })

	if err := b.SendRaw([]byte{41, 0}); err != nil {
		t.Fatal(err)
	}
	follow(gateHome, 2, 2)
	waitFor(t, "the way back", func() bool { return line.world.Get(role) != nil })
	p = line.world.Get(role)
	if v := line.world.snap(p); v.WorldTid != 10 || math.Abs(float64(v.X+106)) > 1 || math.Abs(float64(v.Z-54)) > 1 {
		t.Fatalf("back at %d (%.1f, %.1f)", v.WorldTid, v.X, v.Z)
	}
	if n, cash := line.instLimitOf(p).times[platformTestTid], line.bagOf(p).bindCash; n != 1 || cash != 100 {
		t.Fatalf("back with %d visits and %d bind cash, want 1 and 100", n, cash)
	}
	waitFor(t, "the quest of the day at home", func() bool { return dailyDone(line, role, 1781) })
	waitFor(t, "gone from the cross server", func() bool { return cross.world.Get(role) == nil })
}

// dailyDone looks for the finish counter of a group of quests in the quest data
// of a role: {u32 group, given, finished, count 1, until}.
func dailyDone(s *Server, role int64, group uint32) bool {
	st := s.taskSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	tr := st.roles[role]
	if tr == nil {
		return false
	}
	u32 := func(i int) uint32 { return binary.LittleEndian.Uint32(tr.data[i:]) }
	now := uint32(time.Now().Unix())
	for i := 0; i+20 <= len(tr.data); i++ {
		if u32(i) == group && u32(i+12) == 1 && u32(i+8) <= now && u32(i+8)+300 > now && u32(i+16) > now {
			return true
		}
	}
	return false
}

func platformWaitFor[T any](t *testing.T, what string, c chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(20 * time.Second):
		t.Fatalf("timeout waiting for %s", what)
		panic("")
	}
}
