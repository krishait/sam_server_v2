package admin

import (
	"encoding/binary"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/config"
	"samnet/internal/ctrl"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

type fakeRoleTools struct {
	*fakeLive
	states map[int64]ctrl.AdminRoleState
}

func (f *fakeRoleTools) AdminWorlds() []ctrl.AdminWorld {
	return []ctrl.AdminWorld{{WorldTid: 1, Lines: []int32{1, 2}}, {WorldTid: 9, Lines: []int32{1}}}
}
func (f *fakeRoleTools) AdminRoleState(id int64) ctrl.AdminRoleState { return f.states[id] }

type fakeGate struct {
	role int64
	data []byte
}

func (g *fakeGate) AdminInjectLineData(roleID int64, data []byte) (int, int32, error) {
	g.role, g.data = roleID, data
	return 1, 2, nil
}

func roleToolsAdmin(t *testing.T) (*Admin, http.Handler, *fakeRoleTools, *fakeGate, *store.Store, string) {
	t.Helper()
	tmp := t.TempDir()
	db := filepath.Join(tmp, "rt.db")
	st := seedAdminTestDB(t, db, 65538, "acc1", "HeroOne")
	t.Cleanup(func() { _ = st.Close() })
	cfg := config.Default()
	cfg.DBPath = db
	cfg.DataDir = tmp
	cfg.BackupDir = filepath.Join(tmp, "backups")
	adm := New(cfg, st, nil)
	fr := &fakeRoleTools{fakeLive: &fakeLive{}, states: map[int64]ctrl.AdminRoleState{}}
	adm.live = fr
	fg := &fakeGate{}
	adm.SetGate(fg)
	return adm, adm.Handler(), fr, fg, st, cfg.BackupDir
}

func readDetail(t *testing.T, st *store.Store, id int64) uproto.RoleDetail {
	t.Helper()
	var rd uproto.RoleDetail
	if err := st.ReadTx(func(tx *store.Tx) error {
		raw, _, err := tx.Get("detail", uproto.KeyI64(id))
		if err != nil {
			return err
		}
		return decodeMsg(raw, &rd)
	}); err != nil {
		t.Fatal(err)
	}
	return rd
}

func TestRoleMoveOfflineWritesDetailAfterBackup(t *testing.T) {
	_, h, _, fg, st, dir := roleToolsAdmin(t)

	code, out := call(t, h, "POST", "/api/roletools/move", map[string]any{"role_id": 65538, "world_tid": 9, "x": 120.4, "z": -35})
	if code != 200 || out["mode"] != "offline" {
		t.Fatalf("move: %d %v", code, out)
	}
	if fg.data != nil {
		t.Fatal("offline move must not go to the gate")
	}
	rd := readDetail(t, st, 65538)
	if rd.WorldTid != 9 || rd.Posx != 120.4 || rd.Posz != -35 || rd.Posy != 0 {
		t.Fatalf("detail not moved: %d %v %v %v", rd.WorldTid, rd.Posx, rd.Posy, rd.Posz)
	}
	names := backupFiles(dir, autoBackupPrefix)
	if len(names) != 1 || out["backup"] != names[0] {
		t.Fatalf("backup: %v vs %v", names, out["backup"])
	}

	// A second change within 10 minutes reuses that backup.
	code, out = call(t, h, "POST", "/api/roletools/move", map[string]any{"role_id": 65538, "world_tid": 1, "x": 1, "z": 1})
	if code != 200 || out["backup"] != names[0] || len(backupFiles(dir, autoBackupPrefix)) != 1 {
		t.Fatalf("second move: %d %v", code, out)
	}

	// The journal has both moves.
	code, out = call(t, h, "GET", "/api/journal", nil)
	if code != 200 {
		t.Fatalf("journal: %d", code)
	}
	if items, _ := out["items"].([]any); len(items) < 2 {
		t.Fatalf("journal items: %v", out)
	}
}

func TestRoleMoveOnlineSendsTransThroughGate(t *testing.T) {
	_, h, fr, fg, st, dir := roleToolsAdmin(t)
	fr.states[65538] = ctrl.AdminRoleState{Online: true, LineID: 2}
	before := readDetail(t, st, 65538)

	code, out := call(t, h, "POST", "/api/roletools/move", map[string]any{"role_id": 65538, "world_tid": 9, "x": 1, "z": 1})
	if code != 200 || out["mode"] != "online" {
		t.Fatalf("move: %d %v", code, out)
	}
	if fg.role != 65538 || len(fg.data) != 14 {
		t.Fatalf("gate got %d %x", fg.role, fg.data)
	}
	if binary.LittleEndian.Uint16(fg.data) != 2008 || int32(binary.LittleEndian.Uint32(fg.data[2:])) != 9 ||
		int32(binary.LittleEndian.Uint32(fg.data[6:])) != 1 || int32(binary.LittleEndian.Uint32(fg.data[10:])) != 1 {
		t.Fatalf("trans command %x", fg.data)
	}
	if after := readDetail(t, st, 65538); after.WorldTid != before.WorldTid {
		t.Fatal("online move must not touch the DB")
	}
	if len(backupFiles(dir, autoBackupPrefix)) != 0 {
		t.Fatal("online move needs no backup")
	}
}

func TestRoleMoveRefusals(t *testing.T) {
	_, h, fr, _, _, _ := roleToolsAdmin(t)
	if code, _ := call(t, h, "POST", "/api/roletools/move", map[string]any{"role_id": 65538, "world_tid": 77, "x": 1, "z": 1}); code != 400 {
		t.Fatalf("closed world: %d", code)
	}
	fr.states[65538] = ctrl.AdminRoleState{Pending: true}
	if code, _ := call(t, h, "POST", "/api/roletools/move", map[string]any{"role_id": 65538, "world_tid": 9, "x": 1, "z": 1}); code != 409 {
		t.Fatalf("pending login: %d", code)
	}
	// Older DB edits are refused while the role is in game.
	fr.states[65538] = ctrl.AdminRoleState{Online: true}
	if code, _ := call(t, h, "POST", "/api/roles/65538/currency", map[string]any{"money_delta": 5}); code != 409 {
		t.Fatalf("currency while online: %d", code)
	}
	fr.states[65538] = ctrl.AdminRoleState{}
	if code, out := call(t, h, "POST", "/api/roles/65538/currency", map[string]any{"money_delta": 5}); code != 200 {
		t.Fatalf("currency offline: %d %v", code, out)
	}
	if code, out := call(t, h, "GET", "/api/roletools/pos?role_id=65538", nil); code != 200 || out["world_tid"] == nil {
		t.Fatalf("pos: %d %v", code, out)
	}
}

func TestBackupPruneAndSchedule(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 5; i++ {
		_ = os.WriteFile(filepath.Join(dir, autoBackupPrefix+"2026120"+string(rune('1'+i))+"_000000_x.sqlite"), nil, 0o644)
	}
	_ = os.WriteFile(filepath.Join(dir, "db_20260101_000000.sqlite"), nil, 0o644)
	pruneBackups(dir, autoBackupPrefix, 3)
	names := backupFiles(dir, autoBackupPrefix)
	if len(names) != 3 || names[0] != autoBackupPrefix+"20261203_000000_x.sqlite" {
		t.Fatalf("pruned: %v", names)
	}
	if _, err := os.Stat(filepath.Join(dir, "db_20260101_000000.sqlite")); err != nil {
		t.Fatal("manual backups must stay")
	}
	loc := time.FixedZone("srv", 4*3600)
	if n := nextDailyBackup(time.Date(2026, 12, 8, 4, 0, 0, 0, loc)); n.Day() != 8 || n.Hour() != 5 || n.Minute() != 10 {
		t.Fatalf("next %v", n)
	}
	if n := nextDailyBackup(time.Date(2026, 12, 8, 5, 10, 0, 0, loc)); n.Day() != 9 {
		t.Fatalf("next after %v", n)
	}
}

type fakeBlockGate struct {
	fakeGate
	block bool
}

func (g *fakeBlockGate) SetBlockDebugCmds(on bool) { g.block = on }
func (g *fakeBlockGate) BlockDebugCmds() bool      { return g.block }

func TestGateDebugSwitchPersists(t *testing.T) {
	adm, h, _, _, st, _ := roleToolsAdmin(t)
	fg := &fakeBlockGate{}
	adm.SetGate(fg)

	if code, out := call(t, h, "GET", "/api/roletools/gate-debug", nil); code != 200 || out["block"] != false {
		t.Fatalf("get: %d %v", code, out)
	}
	if code, out := call(t, h, "POST", "/api/roletools/gate-debug", map[string]any{"block": true}); code != 200 || !fg.block {
		t.Fatalf("set: %d %v", code, out)
	}
	// A restarted panel applies the saved switch to the gates.
	adm2 := New(adm.cfg, st, nil)
	fg2 := &fakeBlockGate{}
	adm2.SetGate(fg2)
	if !fg2.block {
		t.Fatal("saved switch not applied at start")
	}
	// The panel's own move still goes to the gate while players are blocked.
	adm.live = &fakeRoleTools{fakeLive: &fakeLive{}, states: map[int64]ctrl.AdminRoleState{65538: {Online: true}}}
	if code, out := call(t, h, "POST", "/api/roletools/move", map[string]any{"role_id": 65538, "world_tid": 9, "x": 1, "z": 1}); code != 200 || fg.role != 65538 {
		t.Fatalf("move with block on: %d %v", code, out)
	}
	if code, _ := call(t, h, "GET", "/api/journal", nil); code != 200 {
		t.Fatal("journal")
	}
}
