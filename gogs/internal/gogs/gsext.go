package gogs

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// gsext.go: the switches of gsext, Artem's extension of the C++ gs. Its code
// fixes are applied by skillhost and growthhost (skillhost/gspatch.cpp); the
// two features that are no fix of gs code are in Go: animus (animus.go) and
// tower_exp (tower.go). "name = on|off" in gsext.conf of the shared folder,
// then in gsext.conf beside gs.conf, then GSEXT_PATCHES; on by default.

type gsextState struct {
	once sync.Once
	all  bool
	on   map[string]bool
	dir  string // where the active animus of the roles is kept
}

func (s *Server) gsextSt() *gsextState {
	x := &s.gsext
	x.once.Do(func() {
		x.all, x.on = true, map[string]bool{}
		game := "."
		if s.cfg.GSConf != "" {
			game = filepath.Dir(s.cfg.GSConf)
		}
		x.dir = os.Getenv("GSEXT_DIR")
		if x.dir == "" {
			x.dir = "/data/shared_gg_active"
			if st, err := os.Stat(x.dir); err != nil || !st.IsDir() {
				x.dir = filepath.Join(game, "gg_active")
			}
		}
		for _, f := range []string{filepath.Join(x.dir, "gsext.conf"), filepath.Join(game, "gsext.conf")} {
			b, _ := os.ReadFile(f)
			for _, l := range strings.Split(string(b), "\n") {
				l, _, _ = strings.Cut(l, "#")
				if w := strings.Fields(strings.NewReplacer("=", " ", ":", " ").Replace(l)); len(w) >= 2 {
					x.set(w[0], w[1])
				}
			}
		}
		for _, w := range strings.FieldsFunc(os.Getenv("GSEXT_PATCHES"), func(r rune) bool { return strings.ContainsRune(",; \t\r\n", r) }) {
			name, v, ok := strings.Cut(strings.TrimLeft(w, "+-!"), "=")
			if !ok {
				v = "on"
			}
			if w[0] == '-' || w[0] == '!' {
				if on, ok := gsextBool(v); ok && on {
					v = "off"
				} else {
					v = "on"
				}
			}
			x.set(name, v)
		}
	})
	return x
}

func gsextBool(v string) (on, ok bool) {
	switch strings.ToLower(v) {
	case "1", "on", "yes", "true", "enable", "enabled":
		return true, true
	case "0", "off", "no", "false", "disable", "disabled":
		return false, true
	}
	return false, false
}

func (x *gsextState) set(name, v string) {
	on, ok := gsextBool(v)
	if !ok {
		return
	}
	switch name = strings.ToLower(name); name {
	case "all":
		x.all, x.on = on, map[string]bool{}
	case "none":
		x.all, x.on = !on, map[string]bool{}
	default:
		x.on[name] = on
	}
}

func (s *Server) gsextOn(name string) bool {
	x := s.gsextSt()
	if on, ok := x.on[name]; ok {
		return on
	}
	return x.all
}
