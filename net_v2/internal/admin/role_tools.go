package admin

// Character tools of the panel and the DB safety net they rely on.
//
// Move role:
//   - in game: the panel sends the gs debug command 2008 through the player's
//     gate session, as if the client typed "trans <world> <x> <z>". The C++ gs
//     (PlayerController::DebugCommandHandler case 2008) reads {i32 world,
//     i32 x, i32 z}, finds the general world, fixes the height with
//     World::GetValidPos and calls PlayerImpl::LongJump. gs only runs debug
//     commands (id > 317, GMCommandHandler) when its debug mode is on, so with
//     debug off the command is silently ignored.
//   - offline: the role's detail record gets the new WorldTid and x/z (y 0);
//     at login gs do_player_login puts the position on the ground with
//     World::PlayerGetValidPos. A DB backup is made first.
//
// Backups: before every admin change of a role's data the panel makes an
// automatic copy of the DB (auto_*.sqlite, at most one per 10 minutes, the
// last 30 kept), and once a day at 05:10 a daily copy (daily_*.sqlite, the
// last 14 kept). Manual backups (db_*.sqlite) are never deleted.
//
// Editing an online role's data in the DB is refused: gs holds that data
// and writes it back over the DB on the next save.

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// gsDebugTrans is the gs debug command id behind the in-game "trans" command.
const gsDebugTrans = 2008

const (
	autoBackupPrefix  = "auto_"
	dailyBackupPrefix = "daily_"
	autoBackupMinGap  = 10 * time.Minute
	autoBackupKeep    = 30
	dailyBackupKeep   = 14
	dailyBackupHour   = 5
	dailyBackupMinute = 10
)

// RoleToolsCtrl is the part of ctrl the character tools use.
type RoleToolsCtrl interface {
	AdminWorlds() []ctrl.AdminWorld
	AdminRoleState(roleID int64) ctrl.AdminRoleState
}

// LineInjector sends a gs command through a player's gate session (gate.Manager).
type LineInjector interface {
	AdminInjectLineData(roleID int64, data []byte) (int, int32, error)
}

type backupState struct {
	mu       sync.Mutex
	lastAuto time.Time
	once     sync.Once
}

// SetGate connects the panel to the gates of this process (for commands to
// online players).
func (a *Admin) SetGate(g LineInjector) {
	a.gate = g
	a.applySavedDebugBlock() // gate_debug.go
}

func (a *Admin) roleTools() (RoleToolsCtrl, bool) {
	if a.live == nil {
		return nil, false
	}
	rt, ok := a.live.(RoleToolsCtrl)
	return rt, ok
}

func (a *Admin) roleToolRoutes() {
	a.mux.HandleFunc("/api/roletools/worlds", a.handleRoleToolWorlds)
	a.mux.HandleFunc("/api/roletools/pos", a.handleRoleToolPos)
	a.mux.HandleFunc("/api/roletools/move", a.handleRoleToolMove)
	a.mux.HandleFunc("/api/roletools/gate-debug", a.handleGateDebug) // gate_debug.go
	a.gmToolRoutes()                                                 // gm_tools.go
}

// --- move ---

func (a *Admin) handleRoleToolWorlds(w http.ResponseWriter, _ *http.Request) {
	rt, ok := a.roleTools()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, "ctrl не запущений у цьому процесі")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"worlds": rt.AdminWorlds()})
}

func (a *Admin) handleRoleToolPos(w http.ResponseWriter, r *http.Request) {
	roleID, _ := strconv.ParseInt(r.URL.Query().Get("role_id"), 10, 64)
	if roleID <= 0 {
		writeErr(w, http.StatusBadRequest, "role_id required")
		return
	}
	var rd uproto.RoleDetail
	found := false
	err := a.store.ReadTx(func(tx *store.Tx) error {
		raw, ok, err := tx.Get("detail", uproto.KeyI64(roleID))
		if err != nil || !ok {
			return err
		}
		found = true
		return decodeMsg(raw, &rd)
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, "персонажа не знайдено")
		return
	}
	out := map[string]any{
		"role_id": roleID, "world_tid": rd.WorldTid,
		"x": round1(rd.Posx), "y": round1(rd.Posy), "z": round1(rd.Posz),
		"gate": a.gate != nil,
	}
	if rt, ok := a.roleTools(); ok {
		out["state"] = rt.AdminRoleState(roleID)
	}
	writeJSON(w, http.StatusOK, out)
}

func round1(v float32) float64 { return math.Round(float64(v)*10) / 10 }

type moveReq struct {
	RoleID   int64   `json:"role_id"`
	WorldTid int32   `json:"world_tid"`
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
	Force    bool    `json:"force"` // allow a world no line has open
}

func (a *Admin) handleRoleToolMove(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	rt, ok := a.roleTools()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, "ctrl не запущений у цьому процесі: не видно, чи персонаж у грі")
		return
	}
	var req moveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.RoleID <= 0 || req.WorldTid <= 0 {
		writeErr(w, http.StatusBadRequest, "потрібні role_id і world_tid")
		return
	}
	if math.Abs(req.X) > 1e6 || math.Abs(req.Z) > 1e6 {
		writeErr(w, http.StatusBadRequest, "координати поза межами")
		return
	}
	if !req.Force && !worldOpen(rt.AdminWorlds(), req.WorldTid) {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("світ %d не відкритий на жодній лінії", req.WorldTid))
		return
	}
	st := rt.AdminRoleState(req.RoleID)
	switch {
	case st.Pending:
		writeErr(w, http.StatusConflict, "персонаж саме входить у гру або переходить між лініями, спробуйте за хвилину")
	case st.Online:
		a.moveOnline(w, req, st)
	default:
		a.moveOffline(w, req)
	}
}

func worldOpen(worlds []ctrl.AdminWorld, tid int32) bool {
	for _, w := range worlds {
		if w.WorldTid == tid {
			return true
		}
	}
	return false
}

// transCommand builds the LineData of the gs debug command "trans".
func transCommand(world int32, x, z float64) []byte {
	b := make([]byte, 14)
	binary.LittleEndian.PutUint16(b[0:], gsDebugTrans)
	binary.LittleEndian.PutUint32(b[2:], uint32(world))
	binary.LittleEndian.PutUint32(b[6:], uint32(int32(math.Round(x))))
	binary.LittleEndian.PutUint32(b[10:], uint32(int32(math.Round(z))))
	return b
}

func (a *Admin) moveOnline(w http.ResponseWriter, req moveReq, st ctrl.AdminRoleState) {
	if a.gate == nil {
		writeErr(w, http.StatusServiceUnavailable, "персонаж у грі, а gate не запущений у цьому процесі: перемістити можна лише офлайн")
		return
	}
	gateID, lineID, err := a.gate.AdminInjectLineData(req.RoleID, transCommand(req.WorldTid, req.X, req.Z))
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	log.Printf("admin: move online role=%d -> world=%d x=%.0f z=%.0f (gate %d line %d, ctrl line %d)",
		req.RoleID, req.WorldTid, req.X, req.Z, gateID, lineID, st.LineID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "mode": "online", "gate_id": gateID, "line_id": lineID,
		"note": "команду trans передано gs; gs виконує її лише з увімкненим debug",
	})
}

func (a *Admin) moveOffline(w http.ResponseWriter, req moveReq) {
	backup, err := a.autoBackup("move")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "бекап перед зміною не вдався: "+err.Error())
		return
	}
	var oldWorld int32
	var oldX, oldZ float32
	found := false
	err = a.store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.RoleID)
		raw, ok, err := tx.Get("detail", key)
		if err != nil || !ok {
			return err
		}
		found = true
		var rd uproto.RoleDetail
		if err := decodeMsg(raw, &rd); err != nil {
			return err
		}
		oldWorld, oldX, oldZ = rd.WorldTid, rd.Posx, rd.Posz
		rd.WorldTid = req.WorldTid
		rd.Posx, rd.Posy, rd.Posz = float32(req.X), 0, float32(req.Z)
		return tx.Put("detail", key, encodeMsg(&rd))
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, "персонажа не знайдено")
		return
	}
	log.Printf("admin: move offline role=%d world %d (%.0f,%.0f) -> %d (%.0f,%.0f), backup %s",
		req.RoleID, oldWorld, oldX, oldZ, req.WorldTid, req.X, req.Z, backup)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "mode": "offline", "backup": backup,
		"old": map[string]any{"world_tid": oldWorld, "x": round1(oldX), "z": round1(oldZ)},
	})
}

// --- guard for the older role edits (rename, currency) ---

// roleWriteGuard refuses a DB edit of an online role and makes the automatic
// backup before it. It returns false when the request was answered.
func (a *Admin) roleWriteGuard(w http.ResponseWriter, r *http.Request, roleID int64, action string) bool {
	if action != "rename" && action != "currency" {
		return true
	}
	if r.URL.Query().Get("db") != "" {
		return true
	}
	if rt, ok := a.roleTools(); ok {
		st := rt.AdminRoleState(roleID)
		if st.Online || st.Pending {
			writeErr(w, http.StatusConflict, "персонаж у грі: gs перезапише зміну в базі. Спершу викиньте його з гри")
			return false
		}
	}
	if _, err := a.autoBackup(action); err != nil {
		writeErr(w, http.StatusInternalServerError, "бекап перед зміною не вдався: "+err.Error())
		return false
	}
	return true
}

// --- backups ---

// autoBackup makes auto_<time>_<reason>.sqlite unless one was made in the
// last 10 minutes; it returns the file name of the backup that covers this
// change.
func (a *Admin) autoBackup(reason string) (string, error) {
	a.backups.mu.Lock()
	defer a.backups.mu.Unlock()
	dir := a.backupDir()
	if time.Since(a.backups.lastAuto) < autoBackupMinGap {
		if name := newestBackup(dir, autoBackupPrefix); name != "" {
			return name, nil
		}
	}
	name := autoBackupPrefix + time.Now().Format("20060102_150405") + "_" + safeName(reason) + ".sqlite"
	if err := a.store.Backup(filepath.Join(dir, name)); err != nil {
		return "", err
	}
	a.backups.lastAuto = time.Now()
	pruneBackups(dir, autoBackupPrefix, autoBackupKeep)
	log.Printf("admin: auto backup %s", name)
	return name, nil
}

// StartBackupSchedule starts the daily backup at 05:10 (server time).
func (a *Admin) StartBackupSchedule() {
	if a == nil || a.store == nil {
		return
	}
	a.backups.once.Do(func() { go a.dailyBackupLoop() })
}

func (a *Admin) dailyBackupLoop() {
	for {
		time.Sleep(time.Until(nextDailyBackup(time.Now())))
		name := dailyBackupPrefix + time.Now().Format("20060102_150405") + ".sqlite"
		dir := a.backupDir()
		if err := a.store.Backup(filepath.Join(dir, name)); err != nil {
			log.Printf("admin: daily backup failed: %v", err)
			continue
		}
		pruneBackups(dir, dailyBackupPrefix, dailyBackupKeep)
		log.Printf("admin: daily backup %s", name)
	}
}

func nextDailyBackup(now time.Time) time.Time {
	t := time.Date(now.Year(), now.Month(), now.Day(), dailyBackupHour, dailyBackupMinute, 0, 0, now.Location())
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

func backupFiles(dir, prefix string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), ".sqlite") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names) // the time in the name sorts oldest first
	return names
}

func newestBackup(dir, prefix string) string {
	names := backupFiles(dir, prefix)
	if len(names) == 0 {
		return ""
	}
	return names[len(names)-1]
}

func pruneBackups(dir, prefix string, keep int) {
	names := backupFiles(dir, prefix)
	for len(names) > keep {
		if err := os.Remove(filepath.Join(dir, names[0])); err != nil {
			log.Printf("admin: remove old backup %s: %v", names[0], err)
		}
		names = names[1:]
	}
}

func safeName(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' {
			b.WriteRune(c)
		}
	}
	if b.Len() == 0 {
		return "change"
	}
	return b.String()
}
