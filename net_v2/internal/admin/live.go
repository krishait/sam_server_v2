package admin

// Live server pages of the panel: online players, kick, chat announcements
// (now or on a schedule), bans and chat mutes, top-up history and the journal
// of admin actions.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// Live is what ctrl offers the panel; nil when samnet runs without ctrl.
type Live interface {
	AdminOnline() []ctrl.AdminOnlineRole
	AdminLines() []ctrl.AdminLine
	AdminServices() map[string]any
	AdminKick(roleID int64) error
	AdminAnnounce(text string, channel uint8, lineID int32) (int, error)
	AdminApplyForbid(roleID int64, list []uproto.RoleForbid)
}

// ClusterLive is an optional extension of Live for bulk per-line / cluster-wide actions.
type ClusterLive interface {
	AdminKickLine(lineID int32) (int, error)
}

// permanentSeconds is what "назавжди" means: 20 years.
const permanentSeconds = 20 * 365 * 24 * 3600

// SetLive connects the panel to ctrl and starts the announcement scheduler.
func (a *Admin) SetLive(l Live) {
	a.live = l
	a.liveOnce.Do(func() { go a.announceLoop() })
}

func (a *Admin) liveRoutes() {
	a.mux.HandleFunc("/api/live/online", a.handleLiveOnline)
	a.mux.HandleFunc("/api/live/kick", a.handleLiveKick)
	a.mux.HandleFunc("/api/live/kick-line", a.handleLiveKickLine)
	a.mux.HandleFunc("/api/live/announce", a.handleLiveAnnounce)
	a.mux.HandleFunc("/api/announcements", a.handleAnnouncements)
	a.mux.HandleFunc("/api/announcements/delete", a.handleAnnouncementDelete)
	a.mux.HandleFunc("/api/forbids", a.handleForbidList)
	a.mux.HandleFunc("/api/addcash", a.handleAddCashLog)
	a.mux.HandleFunc("/api/journal", a.handleJournal)
}

func (a *Admin) needLive(w http.ResponseWriter) bool {
	if a.live == nil {
		writeErr(w, http.StatusServiceUnavailable, "ctrl не запущений у цьому процесі")
		return false
	}
	return true
}

func needPost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "POST required")
		return false
	}
	return true
}

// --- online / kick ---

func (a *Admin) handleLiveOnline(w http.ResponseWriter, r *http.Request) {
	if !a.needLive(w) {
		return
	}
	online := a.live.AdminOnline()
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	line, _ := strconv.Atoi(r.URL.Query().Get("line"))
	if q != "" || line > 0 {
		filtered := online[:0:0]
		for _, o := range online {
			if line > 0 && int(o.LineID) != line {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(o.Name), q) &&
				!strings.Contains(strings.ToLower(o.AccountID), q) &&
				!strings.Contains(strconv.FormatInt(o.RoleID, 10), q) && !strings.Contains(o.IP, q) {
				continue
			}
			filtered = append(filtered, o)
		}
		online = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total":    len(online),
		"online":   online,
		"services": a.live.AdminServices(),
	})
}

func (a *Admin) handleLiveKick(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) || !a.needLive(w) {
		return
	}
	var body struct {
		RoleID int64 `json:"role_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.RoleID <= 0 {
		writeErr(w, http.StatusBadRequest, "role_id required")
		return
	}
	if err := a.live.AdminKick(body.RoleID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "role_id": body.RoleID})
}

func (a *Admin) handleLiveKickLine(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) || !a.needLive(w) {
		return
	}
	cl, ok := a.live.(ClusterLive)
	if !ok {
		writeErr(w, http.StatusNotImplemented, "ctrl не підтримує масовий кік")
		return
	}
	var body struct {
		LineID  int32 `json:"line_id"`
		Confirm bool  `json:"confirm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if !body.Confirm {
		writeErr(w, http.StatusBadRequest, "confirm=true required")
		return
	}
	if body.LineID < 0 {
		writeErr(w, http.StatusBadRequest, "line_id must be >= 0")
		return
	}
	kicked, err := cl.AdminKickLine(body.LineID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "line_id": body.LineID, "kicked": kicked})
}

// --- announcements ---

type announceReq struct {
	Text      string `json:"text"`
	Channel   int32  `json:"channel"`
	LineID    int32  `json:"line_id"`
	At        int64  `json:"at"`         // unix time; 0 = now
	RepeatMin int32  `json:"repeat_min"` // 0 = once
	Times     int32  `json:"times"`      // how many times in total when repeating
}

func (a *Admin) handleLiveAnnounce(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) || !a.needLive(w) {
		return
	}
	var req announceReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" || len([]rune(req.Text)) > 250 {
		writeErr(w, http.StatusBadRequest, "текст від 1 до 250 символів")
		return
	}
	if req.Channel != int32(ctrl.ChatChannelBroadcast) {
		req.Channel = int32(ctrl.ChatChannelSystem)
	}
	now := time.Now().Unix()
	if req.At <= now+5 && req.RepeatMin <= 0 {
		n, err := a.live.AdminAnnounce(req.Text, uint8(req.Channel), req.LineID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent_to": n})
		return
	}
	if req.At < now {
		req.At = now
	}
	times := req.Times
	if req.RepeatMin <= 0 {
		times = 1
	} else if req.RepeatMin < 1 {
		req.RepeatMin = 1
	}
	if times <= 0 {
		times = 1
	}
	id, err := a.store.AddAnnouncement(store.Announcement{
		Text: req.Text, Channel: req.Channel, LineID: req.LineID,
		NextAt: req.At, RepeatMin: req.RepeatMin, TimesLeft: times,
		CreatedBy: actorOf(r),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scheduled": id, "at": req.At})
}

func (a *Admin) handleAnnouncements(w http.ResponseWriter, _ *http.Request) {
	list, err := a.store.Announcements()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (a *Admin) handleAnnouncementDelete(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	var body struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID <= 0 {
		writeErr(w, http.StatusBadRequest, "id required")
		return
	}
	if err := a.store.DeleteAnnouncement(body.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// announceLoop sends due announcements every 10 seconds.
func (a *Admin) announceLoop() {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for range t.C {
		a.sendDueAnnouncements(time.Now().Unix())
	}
}

func (a *Admin) sendDueAnnouncements(now int64) {
	if a.live == nil {
		return
	}
	list, err := a.store.Announcements()
	if err != nil {
		return
	}
	for _, an := range list {
		if an.NextAt > now {
			continue
		}
		n, err := a.live.AdminAnnounce(an.Text, uint8(an.Channel), an.LineID)
		ok := err == nil
		details := fmt.Sprintf("#%d → %d гравців: %s", an.ID, n, an.Text)
		if err != nil {
			details = fmt.Sprintf("#%d: %v", an.ID, err)
		}
		_ = a.store.AddJournal(store.JournalRow{Actor: "розклад", Action: "оголошення", Target: lineTarget(an.LineID), Details: details, OK: ok})
		if err != nil {
			continue // stays due; tried again on the next tick
		}
		_ = a.store.MarkAnnouncementSent(an, now)
	}
}

func lineTarget(line int32) string {
	if line > 0 {
		return fmt.Sprintf("лінія %d", line)
	}
	return "усі"
}

// --- bans and mutes ---

type forbidReq struct {
	Type    uint8  `json:"type"`    // 100 = вхід, 101 = чат
	Seconds int64  `json:"seconds"` // <= 0 with permanent=false: 24 h
	Forever bool   `json:"forever"`
	Reason  string `json:"reason"`
}

// setRoleForbid adds (ban=true) or removes a ban of one type (type 0 removes all)
// and stores it in RoleBase.Forbid plus the roleforbid index table.
func (a *Admin) setRoleForbid(roleID int64, ban bool, req forbidReq) ([]uproto.RoleForbid, error) {
	if req.Type == 0 && ban {
		req.Type = ctrl.ForbidLogin
	}
	secs := req.Seconds
	if req.Forever {
		secs = permanentSeconds
	}
	if secs <= 0 {
		secs = 86400
	}
	if secs > permanentSeconds {
		secs = permanentSeconds
	}
	key := uproto.KeyI64(roleID)
	now := time.Now().Unix()
	var list []uproto.RoleForbid
	err := a.store.WriteTx(func(tx *store.Tx) error {
		bRaw, ok, err := tx.Get("base", key)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("персонаж %d не знайдений", roleID)
		}
		var rb uproto.RoleBase
		if err := decodeMsg(bRaw, &rb); err != nil {
			return err
		}
		kept := make([]uproto.RoleForbid, 0, len(rb.Forbid)+1)
		for _, f := range rb.Forbid {
			if ctrl.ForbidLeft(f, now) == 0 {
				continue // drop ended bans
			}
			if req.Type == 0 || f.Type == req.Type {
				continue // replaced or removed
			}
			kept = append(kept, f)
		}
		if ban {
			kept = append(kept, uproto.RoleForbid{
				Type:       req.Type,
				Time:       int32(secs),
				CreateTime: int32(now),
				Reason:     uproto.EncodeUTF16LE(req.Reason),
			})
		}
		rb.Forbid = kept
		list = kept
		if len(kept) > 0 {
			// roleforbid holds one entry per role; prefer the login ban.
			idx := kept[0]
			for _, f := range kept {
				if f.Type == ctrl.ForbidLogin {
					idx = f
				}
			}
			_ = tx.Put("roleforbid", key, encodeMsg(&idx))
		} else {
			_ = tx.Delete("roleforbid", key)
		}
		return tx.Put("base", key, encodeMsg(&rb))
	})
	if err != nil {
		return nil, err
	}
	if a.live != nil {
		a.live.AdminApplyForbid(roleID, list)
	}
	return list, nil
}

func (a *Admin) handleRoleForbid(w http.ResponseWriter, r *http.Request, roleID int64, ban bool) {
	var req forbidReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	list, err := a.setRoleForbid(roleID, ban, req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "role_id": roleID, "banned": ban, "forbid": forbidView(list)})
}

// handleAccountForbid bans or unbans every role of an account.
func (a *Admin) handleAccountForbid(w http.ResponseWriter, r *http.Request, accountID string, ban bool) {
	var req forbidReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	var ids []int64
	err := a.store.ReadTx(func(tx *store.Tx) error {
		rows, err := tx.DBTx().Query(`SELECT role_id FROM idx_roles WHERE account_id=? AND role_id >= 65536`, accountID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		return rows.Err()
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(ids) == 0 {
		writeErr(w, http.StatusNotFound, "у акаунта немає персонажів (або індекс не оновлений)")
		return
	}
	done := []int64{}
	for _, id := range ids {
		if _, err := a.setRoleForbid(id, ban, req); err == nil {
			done = append(done, id)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "account_id": accountID, "roles": done})
}

type forbidItem struct {
	Type     uint8  `json:"type"`
	Reason   string `json:"reason"`
	Created  int32  `json:"created"`
	Seconds  int32  `json:"seconds"`
	Left     int32  `json:"left"`
	Forever  bool   `json:"forever"`
	TypeName string `json:"type_name"`
}

func forbidTypeName(t uint8) string {
	switch t {
	case ctrl.ForbidLogin:
		return "вхід"
	case ctrl.ForbidTalk:
		return "чат"
	case ctrl.ForbidTrade:
		return "торгівля"
	}
	return strconv.Itoa(int(t))
}

func forbidView(list []uproto.RoleForbid) []forbidItem {
	now := time.Now().Unix()
	out := []forbidItem{}
	for _, f := range list {
		left := ctrl.ForbidLeft(f, now)
		if left == 0 {
			continue
		}
		out = append(out, forbidItem{
			Type: f.Type, Reason: uproto.DecodeUTF16LE(f.Reason), Created: f.CreateTime,
			Seconds: f.Time, Left: left, Forever: f.Time >= permanentSeconds-86400*365,
			TypeName: forbidTypeName(f.Type),
		})
	}
	return out
}

// handleForbidList lists every role with an active ban or mute.
func (a *Admin) handleForbidList(w http.ResponseWriter, _ *http.Request) {
	type row struct {
		RoleID    int64        `json:"role_id"`
		Name      string       `json:"name"`
		AccountID string       `json:"account_id"`
		Online    bool         `json:"online"`
		Forbid    []forbidItem `json:"forbid"`
	}
	online := map[int64]bool{}
	if a.live != nil {
		for _, o := range a.live.AdminOnline() {
			online[o.RoleID] = true
		}
	}
	out := []row{}
	err := a.store.ReadTx(func(tx *store.Tx) error {
		var keys [][]byte
		if err := tx.Walk("roleforbid", func(k, _ []byte) error {
			keys = append(keys, append([]byte(nil), k...))
			return nil
		}); err != nil {
			return err
		}
		for _, k := range keys {
			raw, ok, err := tx.Get("base", k)
			if err != nil || !ok {
				continue
			}
			var rb uproto.RoleBase
			if decodeMsg(raw, &rb) != nil {
				continue
			}
			view := forbidView(rb.Forbid)
			if len(view) == 0 {
				continue
			}
			out = append(out, row{RoleID: rb.Id, Name: uproto.DecodeUTF16LE(rb.Name), AccountID: string(rb.Accountid), Online: online[rb.Id], Forbid: view})
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RoleID < out[j].RoleID })
	writeJSON(w, http.StatusOK, map[string]any{"total": len(out), "items": out})
}

// --- top-up history ---

func (a *Admin) handleAddCashLog(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rows, err := a.store.AddCashLog(strings.TrimSpace(r.URL.Query().Get("account")), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows})
}

// --- journal ---

func (a *Admin) handleJournal(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rows, err := a.store.Journal(strings.TrimSpace(r.URL.Query().Get("q")), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows})
}

func actorOf(r *http.Request) string {
	if u, _, ok := r.BasicAuth(); ok && u != "" {
		return u
	}
	if r.Header.Get("X-Admin-Token") != "" {
		return "token"
	}
	return "admin"
}

func clientIP(r *http.Request) string {
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		return strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.buf.Len() < 300 {
		s.buf.Write(b)
	}
	return s.ResponseWriter.Write(b)
}

// journalActions names the POST endpoints for the journal.
var journalActions = []struct{ prefix, name string }{
	{"/api/live/kick", "викинути з гри"},
	{"/api/live/kick-line", "масовий кік"},
	{"/api/live/announce", "оголошення"},
	{"/api/announcements/delete", "видалити оголошення"},
	{"/api/ops/gs-debug", "debug-команди gs→ctrl"},
	{"/api/ops/cluster-action", "дія кластера"},
	{"/api/ops/forbid", "бан акаунта (DB)"},
	{"/api/ops/forbidinfo", "заборона продажу за кеш"},
	{"/api/ops/wsmail", "пошта всьому серверу"},
	{"/api/ops/wsmail/stop", "зупинка розсилки"},
	{"/api/ops/debug", "DBDebugCommand"},
	{"/api/transfer/execute", "перенесення персонажа"},
	{"/api/roletools/move", "переміщення персонажа"},
	{"/api/roletools/gate-debug", "debug-команди гравців"},
	{"/api/roletools/gm", "GM-команда персонажу"},
	{"/api/roletools/item-mail", "предмет поштою"},
	{"/api/merge/execute", "об'єднання серверів"},
	{"/api/backup", "бекап"},
	{"/backup", "бекап"},
	{"/api/checkpoint", "WAL checkpoint"},
	{"/api/rebuild-indexes", "оновлення індексів"},
}

var journalSuffixes = map[string]string{
	"rename": "перейменування", "forbid": "бан", "unforbid": "розбан",
	"mail": "лист", "currency": "валюта",
}

func journalAction(path string) (action, target string, ok bool) {
	for _, j := range journalActions {
		if path == j.prefix {
			return j.name, "", true
		}
	}
	for _, base := range []string{"/api/roles/", "/api/accounts/"} {
		if rest, found := strings.CutPrefix(path, base); found {
			i := strings.LastIndex(rest, "/")
			if i <= 0 {
				return "", "", false
			}
			if name, ok := journalSuffixes[rest[i+1:]]; ok {
				kind := "персонаж "
				if base == "/api/accounts/" {
					kind = "акаунт "
				}
				return name, kind + rest[:i], true
			}
		}
	}
	return "", "", false
}

// journal wraps the mux and records every changing request.
func (a *Admin) journal(next http.Handler) http.Handler {
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		action, target, ok := journalAction(r.URL.Path)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		r.Body = io.NopCloser(bytes.NewReader(body))
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		details := strings.TrimSpace(string(body))
		if len(details) > 600 {
			details = details[:600] + "…"
		}
		if rec.status >= 400 {
			details += " → " + strings.TrimSpace(rec.buf.String())
		}
		mu.Lock()
		defer mu.Unlock()
		if err := a.store.AddJournal(store.JournalRow{
			Actor: actorOf(r), IP: clientIP(r), Action: action, Target: target,
			Details: details, OK: rec.status < 400,
		}); err != nil {
			log.Printf("admin journal: %v", err)
		}
	})
}
