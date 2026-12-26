// Package admin serves the embedded Web Admin UI and JSON management API
// for inspecting players, sending mail, backups, cross-server transfers, and server merges.
package admin

import (
	"crypto/subtle"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"samnet/internal/config"
	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/gslog"
	"samnet/internal/handler"
	"samnet/internal/migrate"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

//go:embed ui/index.html
var indexHTML []byte

type Admin struct {
	cfg       config.Config
	store     *store.Store
	srv       *gnetsrv.Server
	startTime time.Time
	mux       *http.ServeMux
	extras    map[string]func() map[string]any
	gslog     *gslog.Recorder
	live      Live
	liveOnce  sync.Once
	gate      LineInjector   // role_tools.go
	backups   backupState    // role_tools.go
	telemetry telemetryState // telemetry.go
}

func New(cfg config.Config, st *store.Store, srv *gnetsrv.Server) *Admin {
	a := &Admin{
		cfg:       cfg,
		store:     st,
		srv:       srv,
		startTime: time.Now(),
		mux:       http.NewServeMux(),
		extras:    make(map[string]func() map[string]any),
	}
	a.routes()
	return a
}

func (a *Admin) SetExtraStats(name string, fn func() map[string]any) {
	a.extras[name] = fn
}

func (a *Admin) Handler() http.Handler {
	h := a.journal(a.mux)
	if a.cfg.AdminPass == "" {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			a.mux.ServeHTTP(w, r)
			return
		}
		if !a.authorized(r) {
			w.Header().Set("WWW-Authenticate", `Basic realm="SAM DB Admin"`)
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (a *Admin) authorized(r *http.Request) bool {
	want := a.cfg.AdminPass
	if tok := r.Header.Get("X-Admin-Token"); tok != "" {
		return subtle.ConstantTimeCompare([]byte(tok), []byte(want)) == 1
	}
	_, pass, ok := r.BasicAuth()
	if ok && subtle.ConstantTimeCompare([]byte(pass), []byte(want)) == 1 {
		return true
	}
	return false
}

func (a *Admin) routes() {
	a.mux.HandleFunc("/", a.handleIndex)
	a.mux.HandleFunc("/health", a.handleHealth)
	a.gslogRoutes()
	a.liveRoutes()
	a.telemetryRoutes()    // telemetry.go: ring-buffer metrics + /api/telemetry
	a.worldViewRoutes()    // world_views.go: read-only arena / chaos maze / camp / tower
	a.opsRoutes()          // ops.go: account bans, whole-server mail, DBDebugCommand
	a.roleTemplateRoutes() // role_templates.go: starter role templates export/import
	a.wdbImportRoutes()    // wdb_import.go: original WDB (dbdata) import
	a.roleToolRoutes()     // role_tools.go: move role, automatic backups
	a.mux.HandleFunc("/stats", a.handleStats)
	a.mux.HandleFunc("/backup", a.handleBackup)

	a.mux.HandleFunc("/api/backup", a.handleBackup)
	a.mux.HandleFunc("/api/backups", a.handleListBackups)
	a.mux.HandleFunc("/api/backups/download", a.handleDownloadBackup)
	a.mux.HandleFunc("/api/checkpoint", a.handleCheckpoint)
	a.mux.HandleFunc("/api/rebuild-indexes", a.handleRebuildIndexes)

	a.mux.HandleFunc("/api/dbs", a.handleListDBs)
	a.mux.HandleFunc("/api/accounts", a.handleAccounts)
	a.mux.HandleFunc("/api/accounts/", a.handleAccountByID)
	a.mux.HandleFunc("/api/roles", a.handleRoles)
	a.mux.HandleFunc("/api/roles/", a.handleRoleRoutes)
	a.mux.HandleFunc("/api/leagues", a.handleLeagues)
	a.mux.HandleFunc("/api/leagues/", a.handleLeagueByID)

	a.mux.HandleFunc("/api/transfer/preview", func(w http.ResponseWriter, r *http.Request) { a.handleTransfer(w, r, true) })
	a.mux.HandleFunc("/api/transfer/execute", func(w http.ResponseWriter, r *http.Request) { a.handleTransfer(w, r, false) })
	a.mux.HandleFunc("/api/merge/preview", func(w http.ResponseWriter, r *http.Request) { a.handleMerge(w, r, true) })
	a.mux.HandleFunc("/api/merge/execute", func(w http.ResponseWriter, r *http.Request) { a.handleMerge(w, r, false) })
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func decodeMsg(b []byte, m interface{ Decode(*gnet.Reader) error }) error {
	return m.Decode(gnet.NewReader(b))
}

func encodeMsg(m interface{ Encode(*gnet.Writer) }) []byte {
	w := gnet.NewWriter(64)
	m.Encode(w)
	return w.Bytes()
}

func (a *Admin) backupDir() string {
	if a.cfg.BackupDir != "" {
		return a.cfg.BackupDir
	}
	return filepath.Join(filepath.Dir(a.cfg.DBPath), "backups")
}

func (a *Admin) resolveStore(dbParam string) (*store.Store, bool, error) {
	dbParam = strings.TrimSpace(dbParam)
	if dbParam == "" || filepath.Clean(dbParam) == filepath.Clean(a.cfg.DBPath) {
		return a.store, false, nil
	}
	if _, err := os.Stat(dbParam); err != nil {
		return nil, false, err
	}
	st, err := store.Open(dbParam)
	if err != nil {
		return nil, false, err
	}
	return st, true, nil
}

func (a *Admin) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(indexHTML)
}

func (a *Admin) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"listen":   a.cfg.Listen,
		"db":       a.cfg.DBPath,
		"uptime_s": int64(time.Since(a.startTime).Seconds()),
	})
}

func (a *Admin) handleStats(w http.ResponseWriter, _ *http.Request) {
	var out map[string]any
	if a.srv != nil {
		out = a.srv.Stats()
	} else {
		out = map[string]any{"active_sessions": 0, "total_sessions": 0, "protocols": []any{}, "unknown_ids": map[string]any{}}
	}
	out["cluster_id"] = a.cfg.ClusterID
	out["game_id"] = a.cfg.GameID
	out["local_id"] = a.cfg.LocalID
	out["db_path"] = a.cfg.DBPath
	out["uptime_s"] = int64(time.Since(a.startTime).Seconds())
	if fi, err := os.Stat(a.cfg.DBPath); err == nil {
		out["db_size_bytes"] = fi.Size()
	}
	if a.store != nil {
		if tc, err := a.store.TableCounts(); err == nil {
			out["table_counts"] = tc
		}
	}
	if len(a.extras) > 0 {
		svcMap := make(map[string]any, len(a.extras))
		for k, fn := range a.extras {
			svcMap[k] = fn()
		}
		out["services"] = svcMap
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *Admin) handleBackup(w http.ResponseWriter, r *http.Request) {
	dst := r.URL.Query().Get("dst")
	if dst == "" {
		dst = filepath.Join(a.backupDir(), "db_"+time.Now().Format("20060102_150405")+".sqlite")
	}
	if err := a.store.Backup(dst); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var size int64
	if fi, err := os.Stat(dst); err == nil {
		size = fi.Size()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dst": dst, "name": filepath.Base(dst), "size_bytes": size})
}

func (a *Admin) handleListBackups(w http.ResponseWriter, _ *http.Request) {
	dir := a.backupDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"dir": dir, "files": []any{}})
		return
	}
	type fileInfo struct {
		Name      string `json:"name"`
		Path      string `json:"path"`
		SizeBytes int64  `json:"size_bytes"`
		ModTime   string `json:"mod_time"`
	}
	var files []fileInfo
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".sqlite" && ext != ".db" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, fileInfo{
			Name:      e.Name(),
			Path:      filepath.Join(dir, e.Name()),
			SizeBytes: info.Size(),
			ModTime:   info.ModTime().Format(time.RFC3339),
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime > files[j].ModTime })
	writeJSON(w, http.StatusOK, map[string]any{"dir": dir, "files": files})
}

func (a *Admin) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.URL.Query().Get("name"))
	if name == "" || name == "." || name == ".." {
		writeErr(w, http.StatusBadRequest, "invalid filename")
		return
	}
	p := filepath.Join(a.backupDir(), name)
	f, err := os.Open(p)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	_, _ = io.Copy(w, f)
}

func (a *Admin) handleCheckpoint(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	if _, err := a.store.DB().Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *Admin) handleRebuildIndexes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	stats, err := migrate.RebuildIndexes(a.store)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stats": stats})
}

func (a *Admin) handleListDBs(w http.ResponseWriter, _ *http.Request) {
	type dbEntry struct {
		Name      string `json:"name"`
		Path      string `json:"path"`
		Active    bool   `json:"active"`
		SizeBytes int64  `json:"size_bytes"`
	}
	seen := make(map[string]bool)
	var out []dbEntry
	addFile := func(p string) {
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if seen[clean] {
			return
		}
		fi, err := os.Stat(clean)
		if err != nil || fi.IsDir() {
			return
		}
		seen[clean] = true
		out = append(out, dbEntry{
			Name:      filepath.Base(clean),
			Path:      clean,
			Active:    clean == filepath.Clean(a.cfg.DBPath),
			SizeBytes: fi.Size(),
		})
	}
	addFile(a.cfg.DBPath)
	scanDirs := []string{filepath.Dir(a.cfg.DBPath), a.cfg.DataDir, a.backupDir()}
	for _, d := range scanDirs {
		if d == "" {
			continue
		}
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext == ".db" || ext == ".sqlite" {
				addFile(filepath.Join(d, e.Name()))
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"dbs": out})
}

func parseLimitOffset(r *http.Request) (int, int) {
	limit := 50
	offset := 0
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 500 {
		limit = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && v >= 0 {
		offset = v
	}
	return limit, offset
}

func (a *Admin) handleAccounts(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit, offset := parseLimitOffset(r)
	st, closeSt, err := a.resolveStore(r.URL.Query().Get("db"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if closeSt {
		defer st.Close()
	}
	ensureIndexes(st)

	like := "%" + q + "%"
	var items []store.AccountIndexRow
	var total int
	err = st.ReadTx(func(tx *store.Tx) error {
		_ = tx.DBTx().QueryRow(`SELECT COUNT(*) FROM idx_accounts WHERE account_id LIKE ?`, like).Scan(&total)
		rows, err := tx.DBTx().Query(`SELECT account_id, role_count, cash_add, cash_used, cents_add, add_serial, status, login_time
			FROM idx_accounts WHERE account_id LIKE ? ORDER BY login_time DESC LIMIT ? OFFSET ?`, like, limit, offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row store.AccountIndexRow
			if err := rows.Scan(&row.AccountID, &row.RoleCount, &row.CashAdd, &row.CashUsed, &row.CentsAdd, &row.AddSerial, &row.Status, &row.LoginTime); err != nil {
				return err
			}
			items = append(items, row)
		}
		return rows.Err()
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "items": items})
}

func (a *Admin) handleAccountByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/accounts/")
	if id == "" {
		writeErr(w, http.StatusBadRequest, "missing account id")
		return
	}
	if i := strings.LastIndex(id, "/"); i > 0 {
		aid, sub := id[:i], id[i+1:]
		switch sub {
		case "forbid", "unforbid":
			if !needPost(w, r) {
				return
			}
			a.handleAccountForbid(w, r, aid, sub == "forbid")
		case "addcash":
			rows, err := a.store.AddCashLog(aid, 200)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": rows})
		default:
			http.NotFound(w, r)
		}
		return
	}
	var acc uproto.Account
	found := false
	err := a.store.ReadTx(func(tx *store.Tx) error {
		raw, ok, err := tx.Get("account", uproto.KeyOctets([]byte(id)))
		if err != nil || !ok {
			return err
		}
		found = true
		return decodeMsg(raw, &acc)
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, "account not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account_id":  id,
		"role_list":   acc.Rolelist,
		"cash_add":    acc.CashAdd,
		"cash_buy":    acc.CashBuy,
		"cash_sell":   acc.CashSell,
		"cash_misc":   acc.CashMisc,
		"cash_used":   acc.CashUsed,
		"cents_add":   acc.CentsAdd,
		"add_serial":  acc.AddSerial,
		"cash_serial": acc.CashSerial,
		"status":      acc.Status,
		"create_time": acc.CreateTime,
		"login_time":  acc.LoginTime,
		"forbid":      acc.Forbid,
	})
}

func ensureIndexes(st *store.Store) {
	var idxCnt, baseCnt int
	_ = st.ReadTx(func(tx *store.Tx) error {
		_ = tx.DBTx().QueryRow(`SELECT COUNT(*) FROM idx_roles`).Scan(&idxCnt)
		_ = tx.DBTx().QueryRow(`SELECT COUNT(*) FROM t_base`).Scan(&baseCnt)
		return nil
	})
	if idxCnt == 0 && baseCnt > 1 {
		_, _ = migrate.RebuildIndexes(st)
	}
}

func (a *Admin) handleRoles(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit, offset := parseLimitOffset(r)
	st, closeSt, err := a.resolveStore(r.URL.Query().Get("db"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if closeSt {
		defer st.Close()
	}
	ensureIndexes(st)

	like := "%" + q + "%"
	var items []store.RoleIndexRow
	var total int
	err = st.ReadTx(func(tx *store.Tx) error {
		_ = tx.DBTx().QueryRow(
			`SELECT COUNT(*) FROM idx_roles WHERE role_id >= 65536 AND (name LIKE ? OR account_id LIKE ? OR CAST(role_id AS TEXT) LIKE ?)`,
			like, like, like,
		).Scan(&total)
		rows, err := tx.DBTx().Query(
			`SELECT role_id, account_id, name, gender, status, level, prof, league_id, create_time, last_login_time, delete_time
			 FROM idx_roles
			 WHERE role_id >= 65536 AND (name LIKE ? OR account_id LIKE ? OR CAST(role_id AS TEXT) LIKE ?)
			 ORDER BY level DESC, last_login_time DESC LIMIT ? OFFSET ?`,
			like, like, like, limit, offset,
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row store.RoleIndexRow
			if err := rows.Scan(&row.RoleID, &row.AccountID, &row.Name, &row.Gender, &row.Status, &row.Level, &row.Prof, &row.LeagueID, &row.CreateTime, &row.LastLoginTime, &row.DeleteTime); err != nil {
				return err
			}
			items = append(items, row)
		}
		return rows.Err()
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "items": items})
}

func (a *Admin) handleRoleRoutes(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/roles/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeErr(w, http.StatusBadRequest, "missing role id")
		return
	}
	roleID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || roleID <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid role id")
		return
	}
	if len(parts) == 1 {
		a.handleRoleInspect(w, r, roleID)
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	if !a.roleWriteGuard(w, r, roleID, parts[1]) {
		return
	}
	switch parts[1] {
	case "rename":
		a.handleRoleRename(w, r, roleID)
	case "forbid":
		a.handleRoleForbid(w, r, roleID, true)
	case "unforbid":
		a.handleRoleForbid(w, r, roleID, false)
	case "mail":
		a.handleRoleSendMail(w, r, roleID)
	case "currency":
		a.handleRoleCurrency(w, r, roleID)
	default:
		http.NotFound(w, r)
	}
}

func (a *Admin) handleRoleInspect(w http.ResponseWriter, r *http.Request, roleID int64) {
	st, closeSt, err := a.resolveStore(r.URL.Query().Get("db"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if closeSt {
		defer st.Close()
	}
	key := uproto.KeyI64(roleID)
	var rb uproto.RoleBase
	var rd uproto.RoleDetail
	var bag uproto.RoleBag
	var acc uproto.Account
	var mb uproto.MailBox
	var fl uproto.FriendList
	found := false
	err = st.ReadTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil || !ok {
			return err
		}
		found = true
		if err := decodeMsg(bRaw, &rb); err != nil {
			return err
		}
		if dRaw, ok, _ := tx.Get("detail", key); ok {
			_ = decodeMsg(dRaw, &rd)
		}
		if bgRaw, ok, _ := tx.Get("bag", key); ok {
			_ = decodeMsg(bgRaw, &bag)
		}
		if len(rb.Accountid) > 0 {
			if aRaw, ok, _ := tx.Get("account", uproto.KeyOctets(rb.Accountid)); ok {
				_ = decodeMsg(aRaw, &acc)
			}
		}
		if mRaw, ok, _ := tx.Get("mailbox", key); ok {
			_ = decodeMsg(mRaw, &mb)
		}
		if fRaw, ok, _ := tx.Get("friends", key); ok {
			_ = decodeMsg(fRaw, &fl)
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, "role not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"role_id":         rb.Id,
		"name":            uproto.DecodeUTF16LE(rb.Name),
		"account_id":      string(rb.Accountid),
		"gender":          rb.Gender,
		"status":          rb.Status,
		"prof":            rd.Prof,
		"level":           rd.Level,
		"exp":             rd.Exp,
		"hp":              rd.Hp,
		"mp":              rd.Mp,
		"world_tid":       rd.WorldTid,
		"pos":             []float32{rd.Posx, rd.Posy, rd.Posz},
		"fight_value":     rd.FightValue,
		"league_id":       rb.LeagueId,
		"league_caste":    rb.LeagueCaste,
		"spouse_id":       rb.SpouseId,
		"create_time":     rb.CreateTime,
		"last_login_time": rb.LastLoginTime,
		"delete_time":     rb.DeleteTime,
		"forbid":          rb.Forbid,
		"forbid_active":   forbidView(rb.Forbid),
		"online":          a.isOnline(rb.Id),
		"add_serial":      acc.AddSerial,
		"last_cash_order": string(acc.LastCashOrder),
		"money":           bag.Money,
		"bind_cash":       bag.BindCash,
		"bag_counts": map[string]int{
			"normal":    len(bag.NormalBackpack),
			"equip":     len(bag.EquipBackpack),
			"servant":   len(bag.ServantBackpack),
			"equipment": len(bag.Equipment),
		},
		"equipment":      bag.Equipment,
		"normal_items":   bag.NormalBackpack,
		"account_cash":   map[string]int32{"cash_add": acc.CashAdd, "cash_misc": acc.CashMisc, "cash_used": acc.CashUsed},
		"friends_count":  len(fl.Friends),
		"mails_count":    len(mb.Mails) + len(mb.SysMails),
	})
}

func (a *Admin) handleRoleRename(w http.ResponseWriter, r *http.Request, roleID int64) {
	var body struct {
		NewName string `json:"new_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	newName := strings.TrimSpace(body.NewName)
	if newName == "" {
		writeErr(w, http.StatusBadRequest, "new_name required")
		return
	}
	key := uproto.KeyI64(roleID)
	err := a.store.WriteTx(func(tx *store.Tx) error {
		newBytes := uproto.EncodeUTF16LE(newName)
		newKey := uproto.KeyOctets(newBytes)
		if _, exists, _ := tx.Get("rolename", newKey); exists {
			return fmt.Errorf("name %q already exists", newName)
		}
		bRaw, ok, err := tx.Get("base", key)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("role %d not found", roleID)
		}
		var rb uproto.RoleBase
		if err := decodeMsg(bRaw, &rb); err != nil {
			return err
		}
		if len(rb.Name) > 0 {
			_ = tx.Delete("rolename", uproto.KeyOctets(rb.Name))
		}
		rb.Name = newBytes
		rb.RenameTime++
		if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
			return err
		}
		if err := tx.Put("rolename", newKey, key); err != nil {
			return err
		}
		_ = tx.Put("rolerename", key, encodeMsg(&uproto.RoleRenameInfo{Roleid: roleID, Rolename: newBytes}))
		_, _ = migrate.RebuildIndexesTx(tx)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "role_id": roleID, "new_name": newName})
}

func (a *Admin) handleRoleSendMail(w http.ResponseWriter, r *http.Request, roleID int64) {
	var body struct {
		Sender   string `json:"sender"`
		Title    string `json:"title"`
		Body     string `json:"body"`
		Money    int64  `json:"money"`
		BindCash int64  `json:"bind_cash"`
		Cash     int64  `json:"cash"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.Sender == "" {
		body.Sender = "Адміністрація"
	}
	if body.Title == "" {
		body.Title = "Системне повідомлення"
	}
	mid, err := handler.DeliverSystemMail(a.store, roleID, body.Sender, body.Title, body.Body, body.Money, body.BindCash, body.Cash, nil)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "role_id": roleID, "mail_id": mid})
}

func (a *Admin) handleRoleCurrency(w http.ResponseWriter, r *http.Request, roleID int64) {
	var body struct {
		MoneyDelta    int64 `json:"money_delta"`
		BindCashDelta int32 `json:"bind_cash_delta"`
		CashMiscDelta int32 `json:"cash_misc_delta"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	key := uproto.KeyI64(roleID)
	var newMoney int64
	var newBindCash, newCashMisc int32
	err := a.store.WriteTx(func(tx *store.Tx) error {
		bRaw, ok, _ := tx.Get("base", key)
		bgRaw, ok2, _ := tx.Get("bag", key)
		if !ok || !ok2 {
			return fmt.Errorf("role %d not found", roleID)
		}
		var rb uproto.RoleBase
		var bag uproto.RoleBag
		if err := decodeMsg(bRaw, &rb); err != nil {
			return err
		}
		if err := decodeMsg(bgRaw, &bag); err != nil {
			return err
		}
		bag.Money += body.MoneyDelta
		if bag.Money < 0 {
			bag.Money = 0
		}
		bag.BindCash += body.BindCashDelta
		if bag.BindCash < 0 {
			bag.BindCash = 0
		}
		newMoney = bag.Money
		newBindCash = bag.BindCash
		if err := tx.Put("bag", key, encodeMsg(&bag)); err != nil {
			return err
		}
		if body.CashMiscDelta != 0 && len(rb.Accountid) > 0 {
			accKey := uproto.KeyOctets(rb.Accountid)
			var acc uproto.Account
			if aRaw, ok, _ := tx.Get("account", accKey); ok {
				_ = decodeMsg(aRaw, &acc)
			}
			acc.CashMisc += body.CashMiscDelta
			if acc.CashMisc < 0 {
				acc.CashMisc = 0
			}
			newCashMisc = acc.CashMisc
			_ = tx.Put("account", accKey, encodeMsg(&acc))
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "money": newMoney, "bind_cash": newBindCash, "cash_misc": newCashMisc})
}

func (a *Admin) handleLeagues(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	st, closeSt, err := a.resolveStore(r.URL.Query().Get("db"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if closeSt {
		defer st.Close()
	}
	ensureIndexes(st)
	like := "%" + q + "%"
	var items []store.LeagueIndexRow
	err = st.ReadTx(func(tx *store.Tx) error {
		rows, err := tx.DBTx().Query(`SELECT league_id, name, level, chairman_id, member_count, create_time
			FROM idx_leagues WHERE league_id >= 65536 AND (name LIKE ? OR CAST(league_id AS TEXT) LIKE ?)
			ORDER BY level DESC, member_count DESC LIMIT 100`, like, like)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row store.LeagueIndexRow
			if err := rows.Scan(&row.LeagueID, &row.Name, &row.Level, &row.ChairmanID, &row.MemberCount, &row.CreateTime); err != nil {
				return err
			}
			items = append(items, row)
		}
		return rows.Err()
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Admin) handleLeagueByID(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimPrefix(r.URL.Path, "/api/leagues/")
	lid, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || lid <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid league id")
		return
	}
	var li uproto.LeagueInfo
	found := false
	err = a.store.ReadTx(func(tx *store.Tx) error {
		raw, ok, err := tx.Get("league", uproto.KeyI64(lid))
		if err != nil || !ok {
			return err
		}
		found = true
		return decodeMsg(raw, &li)
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, "league not found")
		return
	}
	type memberView struct {
		RoleID       int64  `json:"role_id"`
		Name         string `json:"name"`
		Level        uint16 `json:"level"`
		Prof         uint8  `json:"prof"`
		Caste        uint8  `json:"caste"`
		Contribution uint32 `json:"contribution"`
		FightValue   uint32 `json:"fight_value"`
	}
	members := make([]memberView, 0, len(li.Members))
	for i := range li.Members {
		m := &li.Members[i]
		members = append(members, memberView{
			RoleID:       m.Roleid,
			Name:         uproto.DecodeUTF16LE(m.Name),
			Level:        m.Level,
			Prof:         m.Prof,
			Caste:        m.Caste,
			Contribution: m.Contribution,
			FightValue:   m.FightValue,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"league_id":   li.LeagueId,
		"name":        uproto.DecodeUTF16LE(li.LeagueName),
		"announce":    uproto.DecodeUTF16LE(li.Announce),
		"level":       li.Level,
		"chairman_id": li.ChairmanId,
		"members":     members,
		"create_time": li.CreateTime,
	})
}

func (a *Admin) handleTransfer(w http.ResponseWriter, r *http.Request, dryRun bool) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var opts migrate.TransferOptions
	if err := json.NewDecoder(r.Body).Decode(&opts); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	opts.DryRun = dryRun
	opts.BackupDir = a.backupDir()
	if filepath.Clean(opts.SrcDBPath) == filepath.Clean(a.cfg.DBPath) {
		opts.SrcStore = a.store
	}
	if filepath.Clean(opts.DstDBPath) == filepath.Clean(a.cfg.DBPath) {
		opts.DstStore = a.store
	}
	rep, err := migrate.PlanOrExecuteTransfer(opts)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (a *Admin) handleMerge(w http.ResponseWriter, r *http.Request, dryRun bool) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var opts migrate.MergeOptions
	if err := json.NewDecoder(r.Body).Decode(&opts); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	opts.DryRun = dryRun
	if opts.PrimaryDBPath != "" && filepath.Clean(opts.PrimaryDBPath) == filepath.Clean(a.cfg.DBPath) {
		opts.PrimaryStore = a.store
	}
	rep, err := migrate.PlanOrExecuteMerge(opts)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

var _ = binary.BigEndian

func (a *Admin) isOnline(roleID int64) bool {
	if a.live == nil {
		return false
	}
	for _, o := range a.live.AdminOnline() {
		if o.RoleID == roleID {
			return true
		}
	}
	return false
}
