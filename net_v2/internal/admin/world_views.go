package admin

import (
	_ "embed"
	"net/http"
)

// Read-only "Світ" page (2026-12-06): arena, chaos maze, camps, tower records
// and the counters of the other ctrl game managers. Served as a separate page
// (/world) so the main index.html stays untouched apart from one nav link.

//go:embed ui/world.html
var worldHTML []byte

// WorldViews is implemented by *ctrl.Server; the panel type-asserts the Live
// value, so the Live interface itself is unchanged.
type WorldViews interface {
	AdminArenaView() map[string]any
	AdminChaosMazeView() map[string]any
	AdminCampView() map[string]any
	AdminTowerView() map[string]any
	AdminExtView() map[string]any
}

func (a *Admin) worldViewRoutes() {
	a.mux.HandleFunc("/world", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(worldHTML)
	})
	a.mux.HandleFunc("/api/world/", a.handleWorldView)
}

func (a *Admin) handleWorldView(w http.ResponseWriter, r *http.Request) {
	if !a.needLive(w) {
		return
	}
	wv, ok := a.live.(WorldViews)
	if !ok {
		writeErr(w, http.StatusNotImplemented, "ctrl не надає перегляд світу")
		return
	}
	var v map[string]any
	switch r.URL.Path {
	case "/api/world/arena":
		v = wv.AdminArenaView()
	case "/api/world/chaosmaze":
		v = wv.AdminChaosMazeView()
	case "/api/world/camp":
		v = wv.AdminCampView()
	case "/api/world/tower":
		v = wv.AdminTowerView()
	case "/api/world/ext":
		v = wv.AdminExtView()
	default:
		http.NotFound(w, r)
		return
	}
	v["ok"] = true
	writeJSON(w, http.StatusOK, v)
}
