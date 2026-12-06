package logd

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
)

//go:embed web.html
var webHTML []byte

var Version = "dev"

type Web struct {
	Cfg     *Config
	W       *Writer
	S       *Server
	Spam    *SpamCounter
	Started time.Time
}

func (h *Web) Server() *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"ok": true, "clients": len(h.S.Clients()), "low_disk": h.W.Stats.LowDisk.Load()})
	})
	mux.HandleFunc("GET /{$}", h.auth(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Write(webHTML)
	}))
	mux.HandleFunc("GET /api/status", h.auth(h.status))
	mux.HandleFunc("GET /api/spam", h.auth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"top": h.Spam.Top(50)})
	}))
	mux.HandleFunc("GET /api/search", h.auth(h.search))
	return &http.Server{Addr: h.Cfg.Web.Listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 120 * time.Second}
}

func (h *Web) auth(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(u), []byte(h.Cfg.Web.User)) != 1 ||
			subtle.ConstantTimeCompare([]byte(p), []byte(h.Cfg.Web.Password)) != 1 {
			if ok {
				time.Sleep(500 * time.Millisecond)
			}
			w.Header().Set("WWW-Authenticate", `Basic realm="logd"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		f(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func (h *Web) status(w http.ResponseWriter, r *http.Request) {
	root := h.W.root()
	free, _ := FreeMB(root)
	per := map[string]int64{}
	h.W.Stats.PerCat.Range(func(k, v any) bool {
		per[k.(string)] = v.(interface{ Load() int64 }).Load()
		return true
	})
	writeJSON(w, map[string]any{
		"version": Version, "go": runtime.Version(), "started": h.Started.Unix(), "listen": h.Cfg.Listen, "log_path": root,
		"free_mb": free, "low_disk": h.W.Stats.LowDisk.Load(), "received": h.W.Stats.Received.Load(),
		"written": h.W.Stats.Written.Load(), "dropped": h.W.Stats.Dropped.Load(), "bytes": h.W.Stats.Bytes.Load(),
		"per_category": per, "clients": h.S.Clients(), "days": Days(root), "retention": h.Cfg.Retention, "threshold": h.Cfg.Threshold,
	})
}

func (h *Web) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lim, _ := strconv.Atoi(q.Get("limit"))
	var files []string
	if f := strings.TrimSpace(q.Get("files")); f != "" {
		files = strings.Split(f, ",")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	h.W.Flush()
	res, err := Search(ctx, h.W.root(), SearchReq{Day: q.Get("day"), Files: files, Query: q.Get("q"), Limit: lim, Tail: q.Get("first") != "1"})
	out := map[string]any{"hits": res.Hits, "scanned_bytes": res.Scanned, "truncated": res.Truncated}
	if res.Hits == nil {
		out["hits"] = []Hit{}
	}
	if err != nil {
		out["error"] = err.Error()
	}
	writeJSON(w, out)
}
