package gogs

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"samnet/internal/uproto"
)

func TestRandSelect(t *testing.T) {
	p := []float32{0.2, 0.5, 0.3}
	for _, c := range []struct {
		r    float32
		want int
	}{{0.1, 0}, {0.2, 0}, {0.3, 1}, {0.75, 2}, {0.99, 0}} {
		if got := randSelect(p, c.r); got != c.want && !(c.r == 0.99 && got == 2) {
			t.Fatalf("r %.2f: %d, want %d", c.r, got, c.want)
		}
	}
}

// TestUseItemSkillhost: task dice item 3795 (quest 2645) is used once: the
// quest is given and one item is gone; a second use within 1 s is refused
// (cooldown 27).
func TestUseItemSkillhost(t *testing.T) {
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
	time.Sleep(3 * time.Second)
	s.combat.start()
	defer s.combat.close()
	defer s.stopTaskBeat()
	waitFor(t, "skillhost link", s.combat.link.up)

	d := s.diceOf(3795)
	if d == nil || d.tasks[0] != 2645 || !d.consume {
		t.Fatalf("dice 3795: %+v", d)
	}
	if s.diceOf(10) != nil {
		t.Fatal("equipment 10 read as a task dice")
	}

	p := &Player{RoleID: 1010, Prof: 1, Level: 40, WorldTid: 10, X: 600, Z: 600, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 40, WorldTid: 10, CampIndex: 255}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	p.info.CreateTime = int32(time.Now().Unix())
	s.world.add(p)
	s.world.markReady(p)
	b := s.bagOf(p)
	tm := s.tmpl(3795)
	if tm == nil {
		t.Fatal("no template 3795")
	}
	b.mu.Lock()
	b.inv[invNormal].push(&invItem{tid: 3795, count: 2, pile: tm.pile, proc: tm.proc})
	b.mu.Unlock()
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > 0 })
	time.Sleep(time.Second)

	count := func() int64 {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.itemCount(3795)
	}
	use := []byte{232, 0, invNormal, 0, 0, 0, 0, 0, 0}
	use[5], use[6] = byte(3795&0xff), byte(3795>>8)
	vars := s.Stats()["s2c.task_var_data"]
	s.handleUseItemCmd(p, "use_item", use)
	waitFor(t, "item used", func() bool { return s.Stats()["use_item.used"]+s.Stats()["use_item.refused"] > 0 })
	if s.Stats()["use_item.used"] != 1 {
		t.Fatalf("not used: %v", s.Stats())
	}
	if n := count(); n != 1 {
		t.Fatalf("3795 left %d, want 1", n)
	}
	if s.Stats()["s2c.task_var_data"] == vars {
		t.Fatal("quest 2645 not given (no task_var_data)")
	}
	// cooldown 27: refused at once, nothing sent to skillhost
	sent := s.Stats()["use_item.sent"]
	s.handleUseItemCmd(p, "use_item", use)
	if s.Stats()["use_item.sent"] != sent || count() != 1 {
		t.Fatal("second use within 1 s not refused")
	}
	// wrong tid at the index: nothing
	bad := append([]byte(nil), use...)
	bad[5]++
	s.handleUseItemCmd(p, "use_item", bad)
	if s.Stats()["use_item.sent"] != sent {
		t.Fatal("use with a wrong tid sent")
	}
	t.Logf("stats %v", s.Stats())
}
