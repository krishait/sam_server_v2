package gogs

import (
	"encoding/binary"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// testMountData is PlayerMount::Save: version 1, current, switch, mounts
// {id, level, blessing, 8 sublevels}, time-limited {id, time}.
func testMountData(current, switchID int32, mounts [][2]int32, timed []int32) []byte {
	return testMountDataExp(current, switchID, mounts, timed, uint64(time.Now().Unix()+3600))
}

func testMountDataExp(current, switchID int32, mounts [][2]int32, timed []int32, exp uint64) []byte {
	var b []byte
	i32 := func(v int32) { b = binary.LittleEndian.AppendUint32(b, uint32(v)) }
	i16 := func(v int) { b = binary.LittleEndian.AppendUint16(b, uint16(v)) }
	i32(1)
	i32(current)
	i32(switchID)
	i16(len(mounts))
	for _, m := range mounts {
		i32(m[0])
		i32(m[1])
		i32(77)
		b = append(b, 1, 2, 3, 4, 5, 6, 7, 8)
	}
	i16(len(timed))
	for _, id := range timed {
		i32(id)
		b = binary.LittleEndian.AppendUint64(b, exp)
	}
	return b
}

func TestParseMountData(t *testing.T) {
	now := time.Now().Unix()
	d := parseMountData(testMountDataExp(28001, 28002, [][2]int32{{28001, 5}, {28002, 9}}, []int32{28050}, uint64(now+3600)))
	if !d.ok || d.current != 28001 || d.switch_ != 28002 || len(d.items) != 2 || len(d.timed) != 1 {
		t.Fatalf("%+v", d)
	}
	if d.items[0].blessing != 77 || d.items[0].star != [8]byte{1, 2, 3, 4, 5, 6, 7, 8} {
		t.Fatalf("mount item metadata %+v", d.items[0])
	}
	if l, ok := d.levelAt(28002, now); !ok || l != 9 {
		t.Fatal("level of 28002")
	}
	if _, ok := d.levelAt(28050, now); !ok {
		t.Fatal("active time-limited mount is owned")
	}
	if _, ok := d.levelAt(28050, now+7200); ok {
		t.Fatal("expired time-limited mount must not be rideable")
	}
	if _, ok := d.level(1); ok {
		t.Fatal("not owned")
	}
	expired := parseMountData(testMountDataExp(0, 0, nil, []int32{28050}, 123))
	if _, ok := expired.level(28050); ok {
		t.Fatal("mount expired at 123 must be refused")
	}
	for _, b := range [][]byte{nil, {2, 0, 0, 0}, testMountData(1, 0, [][2]int32{{1, 1}}, nil)[:20]} {
		if parseMountData(b).ok {
			t.Fatalf("%x must not parse", b)
		}
	}
}

func TestMountOnOff(t *testing.T) {
	s := New(DefaultConfig())
	mk := func(id int64, md []byte) *Player {
		p := &Player{RoleID: id, WorldTid: 2, visible: map[int64]bool{}, info: &roleData{}}
		p.info.Detail = uproto.RoleDetail{MountData: md}
		s.world.add(p)
		s.world.markReady(p)
		return p
	}
	// a enters riding its saved mount (TryDoMount), b on foot
	a := mk(1, testMountData(28001, 28002, [][2]int32{{28001, 5}, {28002, 9}}, nil))
	b := mk(2, nil)
	if st := s.selfState(a); st["state"] != uint64(stateRiding) || st["idRiding"] != int32(28001) || st["ridingLvl"] != int8(5) {
		t.Fatalf("a self state %v", st)
	}
	if st := s.otherState(b); st["state"] != uint64(0) || st["idRiding"] != nil {
		t.Fatalf("b state %v", st)
	}
	for _, vals := range []map[string]any{s.playerInfo(a), s.playerInfo(b)} {
		if _, err := s.spec.Encode(gsproto.S2C, "player_enter_slice", map[string]any{"info": vals}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.spec.Encode(gsproto.S2C, "self_info", map[string]any{"cid": int64(1), "infoState": s.selfState(a)}); err != nil {
		t.Fatal(err)
	}
	cmd := func(p *Player, tid int32, oper int8) {
		if !s.handleMountCmd(p, "player_mount", gsproto.Obj{{K: "mount_tid", V: tid}, {K: "oper", V: oper}}) {
			t.Fatal("player_mount not taken")
		}
	}
	cmd(a, 0, 0) // off
	if id, _ := s.riding(a); id != 0 || s.selfState(a)["state"] != uint64(0) {
		t.Fatal("a still riding")
	}
	cmd(a, 0, 1) // on: tid 0 = switch mount
	if id, lvl := s.riding(a); id != 28002 || lvl != 9 {
		t.Fatalf("a rides %d/%d", id, lvl)
	}
	cmd(a, 999, 1) // not owned
	cmd(b, 28001, 1)
	if id, _ := s.riding(b); id != 0 {
		t.Fatal("b rides a mount it does not have")
	}
	cmd(a, 28001, 2) // switch mount only
	if id, _ := s.riding(a); id != 28002 || s.mountOf(a).data.switch_ != 28001 {
		t.Fatal("oper 2")
	}
	if st := s.Stats(); st["mount.ok"] != 3 || st["mount.refused"] != 2 {
		t.Fatalf("stats %v", st)
	}
	if s.handleMountCmd(a, "cast_skill", nil) {
		t.Fatal("other commands are not mount commands")
	}
	if _, err := s.spec.Encode(gsproto.S2C, "player_mounting", map[string]any{"tid": int64(1), "mountID": int32(28002),
		"level": uint8(9), "type": uint8(1), "active": uint8(1)}); err != nil {
		t.Fatal(err)
	}

	// PutRole writes the current and switch mount back for the C++ lines
	out := parseMountData(s.mountSave(a, a.info.Detail.MountData))
	if out.current != 28002 || out.switch_ != 28001 || len(out.items) != 2 {
		t.Fatalf("saved %+v", out)
	}
	s.mountLeave(1)
	if got := s.mountSave(a, a.info.Detail.MountData); parseMountData(got).current != 28001 {
		t.Fatal("after leave nothing is patched")
	}
}

func TestMountChecksAndInfo(t *testing.T) {
	xmlPath := filepath.Join("..", "..", "..", "gogs_server", "config", "InstanceInfoConfig.xml")
	forbid, err := loadForbidRide(xmlPath)
	if err != nil {
		t.Fatalf("loadForbidRide: %v", err)
	}
	for _, id := range []int32{126, 173, 178, 179, 180} {
		if !forbid[id] {
			t.Fatalf("world %d should forbid mounts", id)
		}
	}
	if forbid[2] {
		t.Fatal("world 2 should allow mounts")
	}

	s := New(DefaultConfig())
	sent := gateCmds(t, s)
	p := &Player{RoleID: 1, GateID: 1, WorldTid: 2, visible: map[int64]bool{}, info: &roleData{}}
	p.info.Detail = uproto.RoleDetail{MountData: testMountData(0, 28001, [][2]int32{{28001, 5}, {28002, 9}}, nil)}
	s.world.add(p)
	s.world.markReady(p)

	// oper 2 sends mount_info (225)
	s.handleMountCmd(p, "player_mount", gsproto.Obj{{K: "mount_tid", V: int32(28002)}, {K: "oper", V: int8(2)}})
	cmds := sent(225)
	if len(cmds) != 1 {
		t.Fatalf("expected 1 mount_info packet, got %d", len(cmds))
	}
	if sw, _ := cmds[0].f.Int("switch_tid"); sw != 28002 {
		t.Fatalf("mount_info switch_tid = %d, want 28002", sw)
	}
	if num, _ := cmds[0].f.Int("num"); num != 2 {
		t.Fatalf("mount_info num = %d, want 2", num)
	}

	// refused while in combat
	s.combat = &combatSys{s: s, actors: map[int64]*combatActor{p.RoleID: {known: true, combatAt: time.Now()}}}
	s.handleMountCmd(p, "player_mount", gsproto.Obj{{K: "mount_tid", V: int32(28001)}, {K: "oper", V: int8(1)}})
	if id, _ := s.riding(p); id != 0 {
		t.Fatal("mounted while fighting")
	}
	s.combat.mu.Lock()
	s.combat.actors[p.RoleID].combatAt = time.Time{}
	s.combat.mu.Unlock()

	// refused while flying
	s.flightMu.Lock()
	s.flights = map[int64]*flight{p.RoleID: {id: 1, world: 2}}
	s.flightMu.Unlock()
	s.handleMountCmd(p, "player_mount", gsproto.Obj{{K: "mount_tid", V: int32(28001)}, {K: "oper", V: int8(1)}})
	if id, _ := s.riding(p); id != 0 {
		t.Fatal("mounted while flying")
	}
	s.flightLeave(p.RoleID)

	// refused on forbidride world
	s.mounts.forbidOnce.Do(func() {})
	s.mounts.forbid = map[int32]bool{126: true}
	s.world.move(p, 126, 0, 0, 0, 0)
	s.handleMountCmd(p, "player_mount", gsproto.Obj{{K: "mount_tid", V: int32(28001)}, {K: "oper", V: int8(1)}})
	if id, _ := s.riding(p); id != 0 {
		t.Fatal("mounted on forbidride world")
	}

	// allowed on normal world once restrictions clear
	s.world.move(p, 2, 0, 0, 0, 0)
	s.handleMountCmd(p, "player_mount", gsproto.Obj{{K: "mount_tid", V: int32(28001)}, {K: "oper", V: int8(1)}})
	if id, _ := s.riding(p); id != 28001 {
		t.Fatalf("expected riding 28001, got %d", id)
	}
}
