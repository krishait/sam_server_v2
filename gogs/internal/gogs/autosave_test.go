package gogs

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// TestQuestsSaved: a quest taken on the line is in the DB after an autosave,
// is still there after the next login, and a line that stops saves its roles.
func TestQuestsSaved(t *testing.T) {
	bin, gs := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN")
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || conf == "" || data == "" {
		t.Skip("GOGS_SKILLHOST / GOGS_GS_BIN / GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const role, quest = int64(65537), 1354 // a story quest of world 10
	seedRole(t, st, "bot1", role, "Alpha", 10, -106, 54)
	read := func(table string, m interface{ Decode(*gnet.Reader) error }) {
		t.Helper()
		if err := st.WriteTx(func(tx *store.Tx) error {
			raw, ok, err := tx.Get(table, uproto.KeyI64(role))
			if err != nil || !ok {
				t.Fatal(table, ok, err)
			}
			return m.Decode(gnet.NewReader(raw))
		}); err != nil {
			t.Fatal(err)
		}
	}
	var d uproto.RoleDetail
	read("detail", &d)
	d.Level, d.Prof, d.CampIndex, d.Posy = 50, 1, 255, 0
	if err := st.WriteTx(func(tx *store.Tx) error {
		if err := tx.Put("detail", uproto.KeyI64(role), enc(&d)); err != nil {
			return err
		}
		return tx.Put("bag", uproto.KeyI64(role), enc(&uproto.RoleBag{Money: 1000, NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}))
	}); err != nil {
		t.Fatal(err)
	}
	addr := freeAddr(t)
	cmd := exec.Command(bin, "-listen", addr, "-gs", gs)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	time.Sleep(3 * time.Second)
	line, enter := startTestLine(t, st, func(cfg *Config) {
		cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost, cfg.SaveTasks = conf, data, os.Getenv("GOGS_GS_EXT"), addr, true
	})
	b, _ := enter("bot1", role)
	waitFor(t, "quests loaded", func() bool { return line.Stats()["task.loaded"] == 1 })
	time.Sleep(time.Second)
	state := func() uint8 {
		for i := 0; i < 20; i++ { // the beat of the regions drops the answer again
			line.askQuests(map[int64][]int32{role: {quest}})
			time.Sleep(50 * time.Millisecond)
			line.npcs.mu.Lock()
			v := line.npcs.quests[role][quest]
			line.npcs.mu.Unlock()
			if v != 0 {
				return v
			}
		}
		return 0
	}
	p := line.World().Get(role)
	line.npcs.mu.Lock()
	var at [3]float32
	for _, r := range line.npcs.world(10).regions {
		if r.g.req[3] == quest {
			at = [3]float32{r.g.pos[0], r.g.pos[1], r.g.pos[2]}
		}
	}
	line.npcs.mu.Unlock()
	line.world.move(p, 10, at[0], at[1], at[2], 0)
	line.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(quest).i64(0).b, 0, 0, 0, 0, 0, 0)
	time.Sleep(300 * time.Millisecond)
	if v := state(); v != questHas {
		t.Fatalf("quest not taken: %d", v)
	}

	// not while the DB works on the bag
	line.mail.mu.Lock()
	line.mail.pend = map[int64]*vsync{role: {}}
	line.mail.mu.Unlock()
	due := func() {
		line.world.mu.Lock()
		p.saveAt = time.Now().Add(-time.Second)
		line.world.mu.Unlock()
		line.autosave(time.Now())
		time.Sleep(300 * time.Millisecond)
	}
	due()
	if n := line.Stats()["save.auto"]; n != 0 {
		t.Fatal("saved in the middle of a change of the bag")
	}
	line.mail.mu.Lock()
	line.mail.pend = nil
	line.mail.mu.Unlock()
	due()
	waitFor(t, "autosave", func() bool { return line.Stats()["save.auto"] == 1 })
	var task uproto.RoleTask
	read("task", &task)
	if len(task.TaskData) < 1000 {
		t.Fatalf("quest data in the DB: %d bytes", len(task.TaskData))
	}
	waitFor(t, "the end of the save", func() bool {
		line.mail.mu.Lock()
		defer line.mail.mu.Unlock()
		return line.mail.saving[role] == nil
	})

	// a crash now: only what the autosave wrote is there
	line.world.mu.Lock()
	info := *p.info
	line.world.mu.Unlock()
	got, err := line.getRole(role)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Task.TaskData) != string(task.TaskData) || got.Detail.Level != info.Detail.Level {
		t.Fatal("read back something else")
	}

	b.Close()
	waitFor(t, "left", func() bool { return line.World().Get(role) == nil })
	b, _ = enter("bot1", role)
	defer b.Close()
	waitFor(t, "quests loaded again", func() bool { return line.Stats()["task.loaded"] == 2 })
	if v := state(); v != questHas {
		t.Fatalf("the quest is gone after the next login: %d", v)
	}

	// the line stops
	line.bagOf(line.World().Get(role)).mu.Lock()
	bag := line.bagOf(line.World().Get(role))
	bag.money, bag.dirty = 777, true
	bag.mu.Unlock()
	line.saveAll()
	var rb uproto.RoleBag
	read("bag", &rb)
	if rb.Money != 777 || line.World().Get(role) != nil {
		t.Fatalf("money %d after the line stopped", rb.Money)
	}
}
