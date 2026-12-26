package gogs

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/uproto"
)

// TestTaskRegionSkillhost: a quest with an "in region" condition (519: event
// region 2652 of world 10) is refused away from the region and given inside
// it, so skillhost has the regions of the world (region.bytes).
func TestTaskRegionSkillhost(t *testing.T) {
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

	p := &Player{RoleID: 1008, Prof: 1, Level: 40, WorldTid: 10, X: 600, Z: 600, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 40, WorldTid: 10, CampIndex: 255}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	p.info.CreateTime = int32(time.Now().Unix())
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > 0 })
	for last, quiet := -1, 0; quiet < 3; time.Sleep(time.Second) { // the packets of the login are over
		if n := s.Stats()["s2c.task_var_data"]; n == last {
			quiet++
		} else {
			last, quiet = n, 0
		}
	}
	// the quest data the client gets (task_data / task_var_data) tells
	// whether the quest was given
	try := func(x, z float32) int {
		s.world.mu.Lock()
		p.X, p.Z = x, z
		s.world.mu.Unlock()
		before := s.Stats()["s2c.task_var_data"]
		s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(519).i64(0).b, 0, 0, 0, 0, 0, 0)
		time.Sleep(time.Second)
		return s.Stats()["s2c.task_var_data"] - before
	}
	if n := try(600, 600); n != 0 {
		t.Fatalf("quest 519 given away from its region (%d task_var_data)", n)
	}
	if n := try(-106, 54); n == 0 {
		t.Fatal("quest 519 not given inside its region")
	}
}

// TestRegionS61ForestSurvivalDeedsAndTaskEvents verifies that s61's event
// region 8710 (which has only a client env enter event) is tracked by deeds()
// and triggers enter/leave callbacks so libtask receives OnTaskPlayerEnterRegion.
func TestRegionS61ForestSurvivalDeedsAndTaskEvents(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	regPath := filepath.Join(filepath.Dir(path), "s61", "region.bytes")
	gs, err := loadRegions(regPath)
	if err != nil {
		t.Fatalf("loadRegions(%s): %v", regPath, err)
	}
	var reg8710 *mapRegion
	for _, g := range gs {
		if g.id == 8710 {
			reg8710 = g
		}
	}
	if reg8710 == nil {
		t.Fatal("region 8710 missing from s61/region.bytes")
	}
	if !reg8710.deeds() {
		t.Fatal("region 8710 deeds() = false, want true so OnTaskPlayerEnterRegion fires")
	}
	n := &npcSystem{
		worlds: map[int32]*npcWorld{
			61: {tid: 61, regions: []*regionState{{
				g: reg8710, on: true,
				inside: map[int64]bool{}, history: map[int64]bool{}, alone: map[int64][]*spawnArea{},
			}}},
		},
	}
	const role = int64(42)
	// Enter s61 at the landing point inside region 8710.
	n.regionTick(map[int64]npcAIPlayer{role: {world: 61, x: 43.5, y: 48.5, z: 18.5, level: 100}})
	n.mu.Lock()
	inAfterEnter := n.worlds[61].regions[0].inside[role]
	n.mu.Unlock()
	if !inAfterEnter {
		t.Fatal("player inside s61 (43.5, 48.5, 18.5) was not attached to region 8710")
	}
	// Leave s61 -> detached from region 8710.
	n.regionTick(map[int64]npcAIPlayer{role: {world: 4, x: -14, y: 14.4, z: -40, level: 100}})
	n.mu.Lock()
	inAfterLeave := n.worlds[61].regions[0].inside[role]
	n.mu.Unlock()
	if inAfterLeave {
		t.Fatal("player leaving s61 was not detached from region 8710")
	}
}
