package migrate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"samnet/internal/store"
	"samnet/internal/wdb"
)

const (
	maxWDBArchiveFileBytes  int64 = 256 << 20
	maxWDBArchiveTotalBytes int64 = 512 << 20
)

// WDBImportResult summarizes a WDB (dbdata) import into a samnet SQLite database.
type WDBImportResult struct {
	Tables          int      `json:"tables"`
	Rows            int      `json:"rows"`
	Accounts        int      `json:"accounts"`
	Roles           int      `json:"roles"`
	Leagues         int      `json:"leagues"`
	Verified        bool     `json:"verified"`
	DurationMS      int64    `json:"duration_ms"`
	Warnings        []string `json:"warnings,omitempty"`
	OutputPath      string   `json:"output_path,omitempty"`
	BackupPath      string   `json:"backup_path,omitempty"`
	RestartRequired bool     `json:"restart_required,omitempty"`
}

// ImportWDBToStore reads a read-only UENET::DBIMPL dbdata directory and writes all valid
// tables into st, rebuilding SQLite search indexes and optionally verifying byte-for-byte equality.
func ImportWDBToStore(srcDir string, st *store.Store, replaceExisting bool, verify bool) (WDBImportResult, error) {
	var res WDBImportResult
	if st == nil {
		return res, fmt.Errorf("store is nil")
	}
	srcDir = strings.TrimSpace(srcDir)
	if srcDir == "" {
		return res, fmt.Errorf("src_dir is empty")
	}

	t0 := time.Now()
	wals, err := wdb.CheckWAL(srcDir)
	if err != nil {
		return res, fmt.Errorf("CheckWAL: %w", err)
	}
	for _, wl := range wals {
		res.Warnings = append(res.Warnings, fmt.Sprintf(
			"sibling WAL file %s (%d bytes, pages=%d, log_ts=0x%x, check_res=%d); ensure source DB was checkpointed before production cutover",
			wl.Name, wl.Size, wl.Pages, wl.LogTS, wl.CheckResult,
		))
	}

	tables, err := wdb.ReadAllTables(srcDir)
	if err != nil {
		return res, fmt.Errorf("ReadAllTables: %w", err)
	}

	validTables := 0
	totalRows := 0
	for _, tbl := range tables {
		if !store.IsValidTable(tbl.Name) {
			res.Warnings = append(res.Warnings, fmt.Sprintf("SKIP unknown file %s", tbl.Name))
			continue
		}
		validTables++
		totalRows += len(tbl.Records)
	}
	if validTables == 0 {
		return res, fmt.Errorf("no valid WDB tables found in %s", srcDir)
	}
	if totalRows == 0 {
		return res, fmt.Errorf("WDB directory %s contains 0 records across %d tables", srcDir, validTables)
	}

	var idxStats IndexStats
	if err := st.WriteTx(func(tx *store.Tx) error {
		if replaceExisting {
			for _, tblName := range store.AllTables {
				if _, err := tx.DBTx().Exec(`DELETE FROM t_` + tblName); err != nil {
					return fmt.Errorf("clear t_%s: %w", tblName, err)
				}
			}
			if err := tx.ClearIndexes(); err != nil {
				return fmt.Errorf("clear indexes: %w", err)
			}
		}

		for _, tbl := range tables {
			if !store.IsValidTable(tbl.Name) {
				continue
			}
			for _, rec := range tbl.Records {
				if err := tx.Put(tbl.Name, rec.Key, rec.RawValue); err != nil {
					return fmt.Errorf("%s put: %w", tbl.Name, err)
				}
			}
		}

		stats, err := RebuildIndexesTx(tx)
		if err != nil {
			return fmt.Errorf("rebuild indexes: %w", err)
		}
		idxStats = stats

		if err := tx.SetMeta("schema_version", "1"); err != nil {
			return err
		}
		if err := tx.SetMeta("migrated_from", srcDir); err != nil {
			return err
		}
		return tx.SetMeta("migrated_at", time.Now().UTC().Format(time.RFC3339))
	}); err != nil {
		return res, err
	}

	if verify {
		wdbByTable := make(map[string]map[string][]byte, validTables)
		for _, tbl := range tables {
			if !store.IsValidTable(tbl.Name) {
				continue
			}
			m := make(map[string][]byte, len(tbl.Records))
			for _, rec := range tbl.Records {
				m[string(rec.Key)] = rec.RawValue
			}
			wdbByTable[tbl.Name] = m
		}
		if err := st.ReadTx(func(tx *store.Tx) error {
			for tblName, expected := range wdbByTable {
				gotCount := 0
				if err := tx.Walk(tblName, func(k, v []byte) error {
					gotCount++
					wantVal, ok := expected[string(k)]
					if !ok {
						return fmt.Errorf("%s: unexpected key %x in sqlite", tblName, k)
					}
					if !bytes.Equal(v, wantVal) {
						return fmt.Errorf("%s: value mismatch for key %x (got %d, want %d)", tblName, k, len(v), len(wantVal))
					}
					return nil
				}); err != nil {
					return err
				}
				if gotCount != len(expected) {
					return fmt.Errorf("%s: row count mismatch got=%d want=%d", tblName, gotCount, len(expected))
				}
			}
			return nil
		}); err != nil {
			return res, fmt.Errorf("VERIFY FAILED: %w", err)
		}
	}

	res.Tables = validTables
	res.Rows = totalRows
	res.Accounts = idxStats.Accounts
	res.Roles = idxStats.Roles
	res.Leagues = idxStats.Leagues
	res.Verified = verify
	res.DurationMS = time.Since(t0).Milliseconds()
	return res, nil
}

// ImportWDBToNewFile creates a fresh SQLite database at dstPath from srcDir safely via a staging file.
func ImportWDBToNewFile(srcDir, dstPath string, verify bool) (WDBImportResult, error) {
	var res WDBImportResult
	dstPath = strings.TrimSpace(dstPath)
	if dstPath == "" {
		return res, fmt.Errorf("destination db path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return res, err
	}

	tmpPath := dstPath + ".importing"
	cleanupTmp := func() {
		_ = os.Remove(tmpPath)
		_ = os.Remove(tmpPath + "-wal")
		_ = os.Remove(tmpPath + "-shm")
	}
	cleanupTmp()

	st, err := store.Open(tmpPath)
	if err != nil {
		cleanupTmp()
		return res, err
	}

	res, err = ImportWDBToStore(srcDir, st, false, verify)
	cerr := st.Close()
	if err != nil {
		cleanupTmp()
		return res, err
	}
	if cerr != nil {
		cleanupTmp()
		return res, cerr
	}

	_ = os.Remove(dstPath + "-wal")
	_ = os.Remove(dstPath + "-shm")
	_ = os.Remove(dstPath)
	if err := os.Rename(tmpPath, dstPath); err != nil {
		cleanupTmp()
		return res, err
	}
	res.OutputPath = dstPath
	return res, nil
}

// ExtractWDBArchive unpacks a .zip, .tar.gz/.tgz, or .tar archive containing WDB table files
// into destDir, keeping only regular files whose base name matches store.IsValidTable.
func ExtractWDBArchive(data []byte, destDir string) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("empty archive")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}

	extracted := 0
	var totalBytes int64
	seen := make(map[string]struct{})

	writeTableFile := func(rawName string, r io.Reader, sizeHint int64) error {
		clean := path.Clean(strings.ReplaceAll(rawName, `\`, "/"))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
			return fmt.Errorf("invalid archive path %q", rawName)
		}
		base := path.Base(clean)
		if !store.IsValidTable(base) {
			return nil
		}
		if sizeHint > maxWDBArchiveFileBytes {
			return fmt.Errorf("file %s exceeds max size (%d bytes)", base, maxWDBArchiveFileBytes)
		}
		if _, dup := seen[base]; dup {
			return fmt.Errorf("duplicate table file %q in archive", base)
		}
		seen[base] = struct{}{}

		outPath := filepath.Join(destDir, base)
		f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		n, copyErr := io.Copy(f, io.LimitReader(r, maxWDBArchiveFileBytes+1))
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if n > maxWDBArchiveFileBytes {
			return fmt.Errorf("file %s exceeds max extracted limit", base)
		}
		totalBytes += n
		if totalBytes > maxWDBArchiveTotalBytes {
			return fmt.Errorf("total extracted archive size exceeds %d bytes", maxWDBArchiveTotalBytes)
		}
		extracted++
		return nil
	}

	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && (data[2] == 3 || data[2] == 5) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return "", fmt.Errorf("invalid zip archive: %w", err)
		}
		for _, f := range zr.File {
			if f.FileInfo().IsDir() || !f.Mode().IsRegular() {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			werr := writeTableFile(f.Name, rc, int64(f.UncompressedSize64))
			_ = rc.Close()
			if werr != nil {
				return "", werr
			}
		}
	} else {
		var tarReader io.Reader = bytes.NewReader(data)
		if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
			gz, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				return "", fmt.Errorf("invalid gzip archive: %w", err)
			}
			defer gz.Close()
			tarReader = gz
		}
		tr := tar.NewReader(tarReader)
		for {
			hdr, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return "", fmt.Errorf("invalid tar archive: %w", err)
			}
			if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
				continue
			}
			if err := writeTableFile(hdr.Name, tr, hdr.Size); err != nil {
				return "", err
			}
		}
	}

	if extracted == 0 {
		return "", fmt.Errorf("no valid WDB table files (account, base, detail, bag, ...) found in archive")
	}
	return destDir, nil
}
