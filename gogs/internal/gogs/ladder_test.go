package gogs

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// TestLadderEndToEnd: the ranked arena with the real ctrl and database: a
// fight against the copy of a player that is lost, one against a robot that is
// won, the way back.
func TestLadderEndToEnd(t *testing.T) {
	bin, gs := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN")
	gh, conf, data := os.Getenv("GOGS_GROWTHHOST"), os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || gh == "" || conf == "" || data == "" || os.Getenv("GAMEDATA_BASE") == "" {
		t.Skip("GOGS_SKILLHOST / GOGS_GROWTHHOST / GOGS_GS_BIN / GOGS_GS_CONF / GOGS_GS_DATA / GAMEDATA_BASE not set")
	}
	trace := os.Getenv("GOGS_LADDER_V") != ""
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const a, z, robot = int64(65537), int64(131073), int64(0x1000001)<<32 + 2633
	seedRole(t, st, "bot1", a, "Alpha", 1, 100, 100)
	seedRole(t, st, "bot2", z, "Beta", 1, 100, 100)
	if err := st.WriteTx(func(tx *store.Tx) error {
		for id, level := range map[int64]uint8{a: 30, z: 60} { // the other one is stronger
			raw, ok, err := tx.Get("detail", uproto.KeyI64(id))
			if err != nil || !ok {
				t.Fatal("no detail", err)
			}
			var d uproto.RoleDetail
			if err := d.Decode(gnet.NewReader(raw)); err != nil {
				return err
			}
			d.Level = level
			if err := tx.Put("detail", uproto.KeyI64(id), enc(&d)); err != nil {
				return err
			}
		}
		return tx.Put("intimetop", uproto.KeyI32(8001), enc(&uproto.TopTable{Id: 8001, Items: []uproto.TopItem{
			{Roleid: z, Name: uproto.EncodeUTF16LE("Beta"), Prof: 2, Gender: 1}, {Roleid: robot, Prof: 5}}}))
	}); err != nil {
		t.Fatal(err)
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
	time.Sleep(2 * time.Second)
	testCtrlData = os.Getenv("GAMEDATA_BASE")
	defer func() { testCtrlData = "" }()
	line, enter := startTestLine(t, st, func(cfg *Config) {
		cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost, cfg.GrowthHost = conf, data, os.Getenv("GOGS_GS_EXT"), addr, gh
	})
	var sealed atomic.Bool
	awards := make(chan gsproto.Obj, 4)
	testOnS2C = func(m *gsproto.Msg) {
		if m == nil {
			return
		}
		if trace {
			t.Logf("%s %.200s", m.Name, fmt.Sprint(m.Fields))
		}
		if v := fmt.Sprint(m.Fields); m.Name == "object_buff_notify" && strings.Contains(v, "{buff 176} {level 1} {persistTime 9") {
			sealed.Store(true) // buffs last: ActiveImpl +0x137c is 1
		}
		if m.Name == "pvpladder_challenge_award" {
			awards <- m.Fields
		}
	}
	b, s := enter("bot1", a)
	testOnS2C = nil
	defer b.Close()
	count := func(name string) int { return s.Snapshot().Counts[name] }
	waitFor(t, "self_info", func() bool { return s.Snapshot().Self.Known })
	if err := b.Send("query_pvpladder_data", nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the tries", func() bool { return count("pvpladder_challenge_data") > 0 })

	fight := func(who int64, rank int32) (*instWorld, *NPC) {
		t.Helper()
		if err := b.Send("create_instance", map[string]any{"tid": ladderInstTid, "param1": who, "param2": rank}); err != nil {
			t.Fatal(err)
		}
		var inst *instWorld
		waitFor(t, "the arena", func() bool {
			inst, _ = line.ladderOf(a)
			p := line.world.Get(a)
			return inst != nil && p != nil && line.world.snap(p).WorldTid == inst.key
		})
		if err := b.ConfirmEnterWorld(); err != nil {
			t.Fatal(err)
		}
		_ = b.Send("get_all_data", nil)
		time.Sleep(1500 * time.Millisecond)
		_ = b.Send("enter_pvpladder_combat", nil)
		waitFor(t, "the start", func() bool { return count("pvpladder_combat_open") > 0 })
		line.npcs.mu.Lock()
		defer line.npcs.mu.Unlock()
		_, o := line.npcs.find(inst.ladder.npc)
		if o == nil {
			t.Fatal("nobody to fight")
		}
		return inst, o
	}
	_, o := fight(z, 1)
	t.Logf("against %d: level %d, HP %d, skills %v", o.TID, o.Level, o.MaxHP, o.shadow.skillList())
	step := func(o *NPC) { // up to it
		for i := 0; i < 8; i++ {
			at := line.world.snap(line.world.Get(a))
			line.npcs.mu.Lock()
			x, z := o.X, o.Z
			line.npcs.mu.Unlock()
			d := float32(math.Hypot(float64(x-at.X), float64(z-at.Z)))
			if d < 3 {
				return
			}
			k := min(2.5/d, 1)
			_ = b.Move(at.X+(x-at.X)*k, at.Y, at.Z+(z-at.Z)*k, at.WorldTid, 400, 600, 0)
			time.Sleep(420 * time.Millisecond)
		}
	}
	step(o)
	result := func() (won, rank int64) {
		t.Helper()
		select {
		case m := <-awards:
			won, _ = m.Int("iswin")
			rank, _ = m.Int("defender_rank")
		case <-time.After(75 * time.Second):
			t.Fatal("no end")
		}
		return
	}
	if won, rank := result(); won != 0 || rank != 1 {
		t.Fatalf("won %d, rank %d", won, rank)
	}
	if !sealed.Load() {
		t.Fatal("not sealed before the start")
	}
	home := func() {
		t.Helper()
		if err := b.Send("pvpladder_leave", nil); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the way back", func() bool {
			p := line.world.Get(a)
			return p != nil && line.world.snap(p).WorldTid == 1
		})
		if err := b.ConfirmEnterWorld(); err != nil {
			t.Fatal(err)
		}
		_ = b.Send("get_all_data", nil)
	}
	home()

	if _, o = fight(robot, 2); o.shadow != nil {
		t.Fatal("a robot is no copy")
	}
	t.Logf("against %d: level %d, HP %d", o.TID, o.Level, o.MaxHP)
	time.Sleep(3 * time.Second)
	line.npcDie(o.ID, a)
	won, rank := result()
	if won != 1 || rank != 2 {
		t.Fatalf("won %d, rank %d", won, rank)
	}
	home()
	waitFor(t, "the ladder", func() bool { return line.Stats()["ladder.finished"] == 2 })
}
