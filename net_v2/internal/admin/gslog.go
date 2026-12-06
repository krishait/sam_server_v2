package admin

import (
	"encoding/binary"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"samnet/internal/gslog"
	"samnet/internal/gsproto"
)

// SetGSLog enables the "Команди gs" page (journal of player<->gs commands).
func (a *Admin) SetGSLog(rec *gslog.Recorder) {
	a.gslog = rec
	a.SetExtraStats("gslog", rec.Stats)
}

func (a *Admin) gslogRoutes() {
	a.mux.HandleFunc("/api/gslog", a.handleGSLogSearch)
	a.mux.HandleFunc("/api/gslog/top", a.handleGSLogTop)
	a.mux.HandleFunc("/api/gslog/watch", a.handleGSLogWatch)
	a.mux.HandleFunc("/api/gslog/raw", a.handleGSLogRaw)
	a.mux.HandleFunc("/api/gslog/export", a.handleGSLogExport)
	a.mux.HandleFunc("/api/gsspec", a.handleGSSpec)
	a.mux.HandleFunc("/api/gsdecode", a.handleGSDecode)
}

func (a *Admin) needGSLog(w http.ResponseWriter) bool {
	if a.gslog == nil {
		writeErr(w, http.StatusServiceUnavailable, "журнал команд gs вимкнено (gslog.enabled у конфігу)")
		return false
	}
	return true
}

// parseCmds accepts ids and names: "1,cast_skill,player_move".
func parseCmds(s string, dir int) []int {
	var out []int
	spec := gsproto.Default()
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if n, err := strconv.Atoi(p); err == nil {
			out = append(out, n)
			continue
		}
		for _, d := range []gsproto.Dir{gsproto.C2S, gsproto.S2C} {
			if dir >= 0 && int(d) != dir {
				continue
			}
			if c := spec.ByName(d, strings.ToLower(p)); c != nil {
				out = append(out, int(c.ID))
			}
		}
		if len(out) == 0 {
			out = append(out, -1) // unknown name -> match nothing
		}
	}
	return out
}

func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, f := range []string{"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(f, s, time.Local); err == nil {
			return t
		}
	}
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.UnixMilli(ms)
	}
	return time.Time{}
}

func (a *Admin) handleGSLogSearch(w http.ResponseWriter, r *http.Request) {
	if !a.needGSLog(w) {
		return
	}
	qv := r.URL.Query()
	q := gslog.Query{Dir: -1, Text: qv.Get("q")}
	switch qv.Get("dir") {
	case "c2s":
		q.Dir = gslog.DirC2S
	case "s2c":
		q.Dir = gslog.DirS2C
	}
	q.Role, _ = strconv.ParseInt(qv.Get("role"), 10, 64)
	q.Cmds = parseCmds(qv.Get("cmd"), q.Dir)
	q.From, q.To = parseTime(qv.Get("from")), parseTime(qv.Get("to"))
	q.Limit, _ = strconv.Atoi(qv.Get("limit"))
	q.Before, _ = strconv.ParseInt(qv.Get("before"), 10, 64)
	rows, err := a.gslog.Search(q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rows": rows})
}

func (a *Admin) handleGSLogTop(w http.ResponseWriter, r *http.Request) {
	if !a.needGSLog(w) {
		return
	}
	mins, _ := strconv.Atoi(r.URL.Query().Get("minutes"))
	if mins <= 0 {
		mins = 60
	}
	role, _ := strconv.ParseInt(r.URL.Query().Get("role"), 10, 64)
	top, err := a.gslog.Top(time.Now().Add(-time.Duration(mins)*time.Minute), role, 60)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "top": top, "watched": a.gslog.Watched()})
}

func (a *Admin) handleGSLogWatch(w http.ResponseWriter, r *http.Request) {
	if !a.needGSLog(w) {
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "watched": a.gslog.Watched()})
		return
	}
	role, _ := strconv.ParseInt(r.URL.Query().Get("role"), 10, 64)
	if role <= 0 {
		writeErr(w, http.StatusBadRequest, "role required")
		return
	}
	a.gslog.Watch(role, r.URL.Query().Get("on") != "0")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "watched": a.gslog.Watched()})
}

func (a *Admin) handleGSLogRaw(w http.ResponseWriter, r *http.Request) {
	if !a.needGSLog(w) {
		return
	}
	id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	dir, data, err := a.gslog.RawData(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dir": dir, "hex": hex.EncodeToString(data)})
}

// handleGSSpec returns the command list (or one command's layout with ?dir=&id=).
func (a *Admin) handleGSSpec(w http.ResponseWriter, r *http.Request) {
	spec := gsproto.Default()
	qv := r.URL.Query()
	d := gsproto.C2S
	if qv.Get("dir") == "s2c" {
		d = gsproto.S2C
	}
	if s := qv.Get("id"); s != "" {
		id, _ := strconv.Atoi(s)
		c := spec.Cmd(d, uint16(id))
		if c == nil {
			writeErr(w, http.StatusNotFound, "unknown command")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cmd": c, "id": c.ID, "dir": d.String()})
		return
	}
	type item struct {
		Dir   string `json:"dir"`
		ID    uint16 `json:"id"`
		Name  string `json:"name"`
		Known bool   `json:"known"`
		Src   string `json:"src"`
	}
	var list []item
	for _, dd := range []gsproto.Dir{gsproto.C2S, gsproto.S2C} {
		for id, c := range spec.All(dd) {
			list = append(list, item{dd.String(), id, c.Name, c.Known(), c.Src})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "generated": spec.Generated, "cmds": list})
}

// handleGSDecode decodes a hex command: /api/gsdecode?dir=c2s&hex=0100...
func (a *Admin) handleGSDecode(w http.ResponseWriter, r *http.Request) {
	qv := r.URL.Query()
	b, err := hex.DecodeString(strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, qv.Get("hex")))
	if err != nil || len(b) < 2 {
		writeErr(w, http.StatusBadRequest, "bad hex")
		return
	}
	d := gsproto.C2S
	if qv.Get("dir") == "s2c" {
		d = gsproto.S2C
	}
	_ = binary.LittleEndian
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "msg": gsproto.Decode(d, b)})
}

// handleGSLogExport returns one role's player->gs commands as a replay file
// for gsbot: "<ms from first> <hex>" per line, oldest first.
func (a *Admin) handleGSLogExport(w http.ResponseWriter, r *http.Request) {
	if !a.needGSLog(w) {
		return
	}
	qv := r.URL.Query()
	role, _ := strconv.ParseInt(qv.Get("role"), 10, 64)
	if role <= 0 {
		writeErr(w, http.StatusBadRequest, "role required")
		return
	}
	rows, err := a.gslog.Search(gslog.Query{Role: role, Dir: gslog.DirC2S, Cmds: parseCmds(qv.Get("cmd"), gslog.DirC2S),
		From: parseTime(qv.Get("from")), To: parseTime(qv.Get("to")), Limit: 5000})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=replay_"+strconv.FormatInt(role, 10)+".txt")
	if len(rows) == 0 {
		return
	}
	first := rows[len(rows)-1].TS
	for i := len(rows) - 1; i >= 0; i-- {
		_, data, err := a.gslog.RawData(rows[i].ID)
		if err != nil {
			continue
		}
		w.Write([]byte(strconv.FormatInt(rows[i].TS-first, 10) + " " + hex.EncodeToString(data) + "\n"))
	}
}
