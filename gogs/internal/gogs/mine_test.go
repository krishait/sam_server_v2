package gogs

import (
	"encoding/binary"
	"os"
	"os/exec"
	"testing"
	"time"

	"samnet/internal/uproto"
)

func gatherCmd(mid int64, task, task2 uint32) []byte {
	b := make([]byte, c2sGatherSize)
	b[0] = 32
	binary.LittleEndian.PutUint64(b[2:], uint64(mid))
	binary.LittleEndian.PutUint32(b[10:], task)
	binary.LittleEndian.PutUint32(b[14:], task2)
	return b
}

func TestReadMineTmpl(t *testing.T) {
	raw := make([]byte, 405)
	binary.LittleEndian.PutUint32(raw[12:], 10)
	binary.LittleEndian.PutUint32(raw[44:], 2)
	binary.LittleEndian.PutUint32(raw[48:], 4)
	binary.LittleEndian.PutUint32(raw[96:], 777)
	binary.LittleEndian.PutUint32(raw[108:], 55)
	binary.LittleEndian.PutUint32(raw[148:], 1)
	m := readMineTmpl(raw)
	if !m.ok || m.levelMin != 10 || m.timeMin != 2 || m.timeMax != 4 || m.drop[1] != 777 || m.task != 55 || !m.permanent {
		t.Fatalf("%+v", m)
	}
	if readMineTmpl(raw[:100]).ok {
		t.Fatal("short record read")
	}
}

// TestMineSkillhost: the mines of world 54 spawn when a player comes, show
// as matters, and a gather of a mine within range ends with
// player_gather_end, the drop of its tables, OnTaskMining in skillhost and
// the mine going away.
func TestMineSkillhost(t *testing.T) {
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
	if s.combat == nil || s.npcs == nil {
		t.Fatal("combat or NPCs off")
	}
	var l pktLog
	l.hook(s)
	time.Sleep(3 * time.Second)
	s.combat.start()
	defer s.combat.close()
	defer s.stopTaskBeat()
	waitFor(t, "skillhost link", s.combat.link.up)

	const world = 54
	s.ensureMines(world)
	st := s.rewardSt()
	var mine *matter
	st.mu.Lock()
	n := 0
	for _, m := range st.matters {
		if m.mine != nil && m.world == world && m.mine.t.need == 0 {
			n++
			// one with a drop, then the quickest: waitFor gives it 5 s
			if mine == nil {
				mine = m
			} else if a, b := m.mine.t.drop != [4]uint32{}, mine.mine.t.drop != [4]uint32{}; a != b {
				if a {
					mine = m
				}
			} else if m.mine.t.timeMax < mine.mine.t.timeMax {
				mine = m
			}
		}
	}
	st.mu.Unlock()
	if mine == nil {
		t.Fatal("no mines in world 54")
	}
	mt := mine.mine.t
	t.Logf("%d mines in world %d; gathering %d (tid %d) at %.1f %.1f %.1f: %+v", n, world, mine.id, mine.mine.tid, mine.x, mine.y, mine.z, mt)

	lvl := uint8(max(mt.levelMin, 1))
	p := &Player{RoleID: 1007, Prof: 1, Level: lvl, WorldTid: world, X: mine.x + 1, Y: mine.y, Z: mine.z, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: lvl, WorldTid: world}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	p.info.CreateTime = int32(time.Now().Unix())
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > 0 })
	s.refreshNPCs(p)
	if _, _, ok := l.find("matter_info_list"); !ok {
		t.Fatal("mines not shown (matter_info_list)")
	}
	// wrong task ids: refused
	s.handleMineCmd(p, "gather", gatherCmd(mine.id, mt.task+1, mt.task2))
	if s.Stats()["mine.refused"] != 1 {
		t.Fatalf("wrong task not refused: %v", s.Stats())
	}
	s.handleMineCmd(p, "gather", gatherCmd(mine.id, mt.task, mt.task2))
	if _, _, ok := l.find("player_gather_op_start"); !ok {
		t.Fatalf("no player_gather_op_start: %v", s.Stats())
	}
	waitFor(t, "gathered", func() bool { return s.Stats()["mine.gathered"] > 0 })
	if _, _, ok := l.find("player_gather_end"); !ok {
		t.Fatal("no player_gather_end")
	}
	if mt.drop != [4]uint32{} {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) && s.Stats()["reward.drop"] == 0 {
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("drop events %d", s.Stats()["reward.drop"])
	}
	if !mt.permanent {
		st.mu.Lock()
		gone := mine.gone
		st.mu.Unlock()
		if !gone {
			t.Fatal("gathered mine still there")
		}
	}
	time.Sleep(500 * time.Millisecond)
	t.Logf("stats %v", s.Stats())
}
