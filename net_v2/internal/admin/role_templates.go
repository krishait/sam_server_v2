package admin

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"samnet/internal/migrate"
)

const maxRoleTemplateUpload = 16 << 20

func (a *Admin) roleTemplateRoutes() {
	a.mux.HandleFunc("/api/ops/role-templates", a.handleRoleTemplatesList)
	a.mux.HandleFunc("/api/ops/role-templates/export", a.handleRoleTemplatesExport)
	a.mux.HandleFunc("/api/ops/role-templates/import", a.handleRoleTemplatesImport)
	a.mux.HandleFunc("/api/ops/role-templates/reseed", a.handleRoleTemplatesReseed)
}

func (a *Admin) roleTemplateSeedPath() string {
	if strings.TrimSpace(a.cfg.DefaultRolesSeed) != "" {
		return strings.TrimSpace(a.cfg.DefaultRolesSeed)
	}
	if strings.TrimSpace(a.cfg.QueryDataFile) != "" {
		return filepath.Join(filepath.Dir(a.cfg.QueryDataFile), "default_roles_seed.sql")
	}
	return ""
}

func (a *Admin) needStore(w http.ResponseWriter) bool {
	if a.store == nil {
		writeErr(w, http.StatusServiceUnavailable, "database store is not attached")
		return false
	}
	return true
}

func (a *Admin) handleRoleTemplatesList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	if !a.needStore(w) {
		return
	}
	list, err := migrate.ListRoleTemplates(a.store)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"seed_path": a.roleTemplateSeedPath(),
		"count":     len(list),
		"templates": list,
	})
}

func (a *Admin) handleRoleTemplatesExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	if !a.needStore(w) {
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	var (
		body     []byte
		err      error
		ctype    string
		filename string
	)
	switch format {
	case "json":
		body, err = migrate.ExportRoleTemplatesJSON(a.store)
		ctype = "application/json; charset=utf-8"
		filename = "default_roles_seed.json"
	case "", "sql":
		body, err = migrate.ExportRoleTemplatesSQL(a.store)
		ctype = "application/sql; charset=utf-8"
		filename = "default_roles_seed.sql"
	default:
		writeErr(w, http.StatusBadRequest, "format must be sql or json")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (a *Admin) handleRoleTemplatesImport(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) || !a.needStore(w) {
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxRoleTemplateUpload+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(data) > maxRoleTemplateUpload {
		writeErr(w, http.StatusRequestEntityTooLarge, "payload too large (max 16 MB)")
		return
	}
	overwrite := r.URL.Query().Get("overwrite") == "1" || strings.EqualFold(r.URL.Query().Get("overwrite"), "true")
	saveSeed := r.URL.Query().Get("save_seed") == "1" || strings.EqualFold(r.URL.Query().Get("save_seed"), "true")

	imported, err := migrate.ImportRoleTemplates(a.store, data, overwrite)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	seedSaved := ""
	if saveSeed {
		seedPath := a.roleTemplateSeedPath()
		if seedPath == "" {
			writeErr(w, http.StatusBadRequest, "seed_path is not configured")
			return
		}
		sqlBytes, err := migrate.ExportRoleTemplatesSQL(a.store)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := os.MkdirAll(filepath.Dir(seedPath), 0o755); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := os.WriteFile(seedPath, sqlBytes, 0o644); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		seedSaved = seedPath
	}

	list, err := migrate.ListRoleTemplates(a.store)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"imported":   imported,
		"count":      len(list),
		"seed_saved": seedSaved,
		"templates":  list,
	})
}

func (a *Admin) handleRoleTemplatesReseed(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) || !a.needStore(w) {
		return
	}
	seedPath := a.roleTemplateSeedPath()
	if seedPath == "" {
		writeErr(w, http.StatusBadRequest, "seed_path is not configured")
		return
	}
	data, err := os.ReadFile(seedPath)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	overwrite := r.URL.Query().Get("overwrite") == "1" || strings.EqualFold(r.URL.Query().Get("overwrite"), "true")
	imported, err := migrate.ImportRoleTemplates(a.store, data, overwrite)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	list, err := migrate.ListRoleTemplates(a.store)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"imported":  imported,
		"count":     len(list),
		"seed_path": seedPath,
		"templates": list,
	})
}
