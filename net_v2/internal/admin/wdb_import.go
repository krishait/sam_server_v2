package admin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"samnet/internal/migrate"
)

const maxWDBUploadBytes int64 = 256 << 20

var safeDBFileRe = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

func (a *Admin) wdbImportRoutes() {
	a.mux.HandleFunc("/api/ops/wdb-import", a.handleWDBImport)
}

func sanitizeWDBOutputName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == ".." || base == "/" || base == `\` {
		base = "wdb_import_" + time.Now().Format("20060102_150405") + ".sqlite"
	} else {
		base = safeDBFileRe.ReplaceAllString(base, "_")
		base = strings.TrimLeft(base, ".")
		if base == "" {
			base = "wdb_import_" + time.Now().Format("20060102_150405")
		}
	}
	low := strings.ToLower(base)
	if !strings.HasSuffix(low, ".sqlite") && !strings.HasSuffix(low, ".db") {
		base += ".sqlite"
	}
	return base
}

func (a *Admin) handleWDBImport(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxWDBUploadBytes)

	var (
		srcDir   string
		mode     = "new"
		outName  string
		verify   = true
		tmpDir   string
	)
	defer func() {
		if tmpDir != "" {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("parse multipart form: %v", err))
			return
		}
		if r.MultipartForm != nil {
			defer func() { _ = r.MultipartForm.RemoveAll() }()
		}
		if v := strings.TrimSpace(r.FormValue("mode")); v != "" {
			mode = strings.ToLower(v)
		}
		outName = strings.TrimSpace(r.FormValue("name"))
		if v := strings.TrimSpace(r.FormValue("verify")); v != "" {
			verify = v == "1" || strings.EqualFold(v, "true")
		}
		file, _, err := r.FormFile("archive")
		if err != nil {
			writeErr(w, http.StatusBadRequest, "archive file is required")
			return
		}
		archiveBytes, rerr := io.ReadAll(file)
		_ = file.Close()
		if rerr != nil {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("read archive: %v", rerr))
			return
		}
		td, terr := os.MkdirTemp("", "samnet-wdb-import-*")
		if terr != nil {
			writeErr(w, http.StatusInternalServerError, terr.Error())
			return
		}
		tmpDir = td
		extractedDir, eerr := migrate.ExtractWDBArchive(archiveBytes, td)
		if eerr != nil {
			writeErr(w, http.StatusBadRequest, eerr.Error())
			return
		}
		srcDir = extractedDir
	} else {
		var body struct {
			SrcDir string `json:"src_dir"`
			Mode   string `json:"mode"`
			Name   string `json:"name"`
			Verify *bool  `json:"verify"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid JSON request")
			return
		}
		srcDir = strings.TrimSpace(body.SrcDir)
		if srcDir == "" {
			writeErr(w, http.StatusBadRequest, "src_dir is required")
			return
		}
		if v := strings.TrimSpace(body.Mode); v != "" {
			mode = strings.ToLower(v)
		}
		outName = strings.TrimSpace(body.Name)
		if body.Verify != nil {
			verify = *body.Verify
		}
	}

	switch mode {
	case "new":
		targetDir := strings.TrimSpace(a.cfg.DataDir)
		if targetDir == "" && strings.TrimSpace(a.cfg.DBPath) != "" {
			targetDir = filepath.Dir(a.cfg.DBPath)
		}
		if targetDir == "" {
			targetDir = "."
		}
		dstPath := filepath.Join(targetDir, sanitizeWDBOutputName(outName))
		res, err := migrate.ImportWDBToNewFile(srcDir, dstPath, verify)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"mode":   "new",
			"result": res,
		})

	case "replace":
		if !a.needStore(w) {
			return
		}
		backupPath := filepath.Join(a.backupDir(), "pre_wdb_import_"+time.Now().Format("20060102_150405")+".sqlite")
		if err := a.store.Backup(backupPath); err != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Sprintf("auto-backup before replace failed: %v", err))
			return
		}
		res, err := migrate.ImportWDBToStore(srcDir, a.store, true, verify)
		if err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("%v (backup preserved at %s)", err, backupPath))
			return
		}
		res.OutputPath = a.cfg.DBPath
		res.BackupPath = backupPath
		res.RestartRequired = true
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"mode":   "replace",
			"result": res,
		})

	default:
		writeErr(w, http.StatusBadRequest, "mode must be 'new' or 'replace'")
	}
}
