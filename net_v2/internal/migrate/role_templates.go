package migrate

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

const (
	// Starter class/gender template roles occupy IDs 1..4095 (< 0x10000 allocated to player roles).
	maxTemplateRoleID     int64 = 4096
	roleTemplateBundleFmt       = "sam_role_templates_v1"
)

var roleTemplateTables = []string{"base", "detail", "bag", "task"}

var roleTemplateSQLRe = regexp.MustCompile(
	`(?i)^\s*INSERT\s+(?:OR\s+(?:IGNORE|REPLACE)\s+)?INTO\s+t_(base|detail|bag|task)\s*\(\s*k\s*,\s*v\s*,\s*updated_at\s*\)\s+VALUES\s*\(\s*X'([0-9a-fA-F]+)'\s*,\s*X'([0-9a-fA-F]*)'\s*,\s*(-?\d+)\s*\)\s*;?\s*$`,
)

// RoleTemplateSummary describes one starter role template currently in the DB.
type RoleTemplateSummary struct {
	ID       int64  `json:"id"`
	Prof     uint8  `json:"prof"`
	Gender   uint8  `json:"gender"`
	Level    uint8  `json:"level"`
	WorldTid int32  `json:"world_tid"`
	Money    int64  `json:"money"`
	HasBase  bool   `json:"has_base"`
	HasDetail bool  `json:"has_detail"`
	HasBag   bool   `json:"has_bag"`
	HasTask  bool   `json:"has_task"`
}

// RoleTemplateRecord holds raw hex payloads across all 4 tables for one template ID.
type RoleTemplateRecord struct {
	ID        int64  `json:"id"`
	BaseHex   string `json:"base_hex,omitempty"`
	DetailHex string `json:"detail_hex,omitempty"`
	BagHex    string `json:"bag_hex,omitempty"`
	TaskHex   string `json:"task_hex,omitempty"`
}

// RoleTemplateBundle is the JSON export/import format for starter role templates.
type RoleTemplateBundle struct {
	Format    string               `json:"format"`
	Count     int                  `json:"count"`
	Templates []RoleTemplateRecord `json:"templates"`
}

func templateIDFromKey(k []byte) (int64, bool) {
	if len(k) != 8 {
		return 0, false
	}
	id := int64(binary.BigEndian.Uint64(k))
	if id <= 0 || id >= maxTemplateRoleID {
		return 0, false
	}
	return id, true
}

// ListRoleTemplates returns summaries for all starter template roles (0 < id < 4096).
func ListRoleTemplates(st *store.Store) ([]RoleTemplateSummary, error) {
	if st == nil {
		return nil, fmt.Errorf("store is nil")
	}
	byID := make(map[int64]*RoleTemplateSummary)
	getOrNew := func(id int64) *RoleTemplateSummary {
		s, ok := byID[id]
		if !ok {
			s = &RoleTemplateSummary{ID: id}
			byID[id] = s
		}
		return s
	}

	err := st.ReadTx(func(tx *store.Tx) error {
		for _, tbl := range roleTemplateTables {
			if err := tx.Walk(tbl, func(k, v []byte) error {
				id, ok := templateIDFromKey(k)
				if !ok {
					return nil
				}
				s := getOrNew(id)
				switch tbl {
				case "base":
					s.HasBase = true
					var rb uproto.RoleBase
					if decodeMsg(v, &rb) == nil {
						s.Gender = rb.Gender
					}
				case "detail":
					s.HasDetail = true
					var rd uproto.RoleDetail
					if decodeMsg(v, &rd) == nil {
						s.Prof = rd.Prof
						s.Level = rd.Level
						s.WorldTid = rd.WorldTid
					}
				case "bag":
					s.HasBag = true
					var bag uproto.RoleBag
					if decodeMsg(v, &bag) == nil {
						s.Money = bag.Money
					}
				case "task":
					s.HasTask = true
				}
				return nil
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	out := make([]RoleTemplateSummary, 0, len(byID))
	for _, s := range byID {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// ExportRoleTemplatesSQL exports starter role templates (0 < id < 4096) as INSERT OR IGNORE SQL.
func ExportRoleTemplatesSQL(st *store.Store) ([]byte, error) {
	if st == nil {
		return nil, fmt.Errorf("store is nil")
	}
	type sqlRow struct {
		id  int64
		key []byte
		val []byte
		upd int64
	}
	var buf strings.Builder
	buf.WriteString("BEGIN;\n")
	err := st.ReadTx(func(tx *store.Tx) error {
		for _, tbl := range roleTemplateTables {
			rows, err := tx.DBTx().Query(`SELECT k, v, updated_at FROM t_` + tbl)
			if err != nil {
				return err
			}
			var items []sqlRow
			for rows.Next() {
				var k, v []byte
				var upd int64
				if err := rows.Scan(&k, &v, &upd); err != nil {
					_ = rows.Close()
					return err
				}
				id, ok := templateIDFromKey(k)
				if !ok {
					continue
				}
				items = append(items, sqlRow{id: id, key: append([]byte(nil), k...), val: append([]byte(nil), v...), upd: upd})
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return err
			}
			_ = rows.Close()
			sort.Slice(items, func(i, j int) bool { return items[i].id < items[j].id })
			for _, it := range items {
				fmt.Fprintf(&buf, "INSERT OR IGNORE INTO t_%s (k, v, updated_at) VALUES (X'%s', X'%s', %d);\n",
					tbl, hex.EncodeToString(it.key), hex.EncodeToString(it.val), it.upd)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	buf.WriteString("COMMIT;\n")
	return []byte(buf.String()), nil
}

// ExportRoleTemplatesJSON exports starter role templates (0 < id < 4096) as JSON.
func ExportRoleTemplatesJSON(st *store.Store) ([]byte, error) {
	if st == nil {
		return nil, fmt.Errorf("store is nil")
	}
	byID := make(map[int64]*RoleTemplateRecord)
	getOrNew := func(id int64) *RoleTemplateRecord {
		r, ok := byID[id]
		if !ok {
			r = &RoleTemplateRecord{ID: id}
			byID[id] = r
		}
		return r
	}
	err := st.ReadTx(func(tx *store.Tx) error {
		for _, tbl := range roleTemplateTables {
			if err := tx.Walk(tbl, func(k, v []byte) error {
				id, ok := templateIDFromKey(k)
				if !ok {
					return nil
				}
				rec := getOrNew(id)
				h := hex.EncodeToString(v)
				switch tbl {
				case "base":
					rec.BaseHex = h
				case "detail":
					rec.DetailHex = h
				case "bag":
					rec.BagHex = h
				case "task":
					rec.TaskHex = h
				}
				return nil
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	records := make([]RoleTemplateRecord, 0, len(byID))
	for _, r := range byID {
		records = append(records, *r)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	bundle := RoleTemplateBundle{
		Format:    roleTemplateBundleFmt,
		Count:     len(records),
		Templates: records,
	}
	return json.MarshalIndent(bundle, "", "  ")
}

type roleTemplateEntry struct {
	id    int64
	table string
	key   []byte
	val   []byte
}

// ImportRoleTemplates parses either JSON (RoleTemplateBundle) or restricted INSERT SQL
// and writes only starter template keys (0 < id < 4096) inside a single transaction.
func ImportRoleTemplates(st *store.Store, data []byte, overwrite bool) (int, error) {
	if st == nil {
		return 0, fmt.Errorf("store is nil")
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 {
		return 0, fmt.Errorf("empty template payload")
	}

	var entries []roleTemplateEntry
	if trimmed[0] == '{' {
		var bundle RoleTemplateBundle
		if err := json.Unmarshal(trimmed, &bundle); err != nil {
			return 0, fmt.Errorf("invalid JSON templates: %w", err)
		}
		if bundle.Format != "" && bundle.Format != roleTemplateBundleFmt {
			return 0, fmt.Errorf("unsupported bundle format %q", bundle.Format)
		}
		for _, rec := range bundle.Templates {
			if rec.ID <= 0 || rec.ID >= maxTemplateRoleID {
				return 0, fmt.Errorf("template ID %d out of starter range (1..%d)", rec.ID, maxTemplateRoleID-1)
			}
			key := uproto.KeyI64(rec.ID)
			pairs := []struct {
				tbl string
				hex string
			}{
				{"base", rec.BaseHex},
				{"detail", rec.DetailHex},
				{"bag", rec.BagHex},
				{"task", rec.TaskHex},
			}
			for _, p := range pairs {
				if p.hex == "" {
					continue
				}
				val, err := hex.DecodeString(strings.TrimSpace(p.hex))
				if err != nil {
					return 0, fmt.Errorf("template %d table %s invalid hex: %w", rec.ID, p.tbl, err)
				}
				entries = append(entries, roleTemplateEntry{id: rec.ID, table: p.tbl, key: key, val: val})
			}
		}
	} else {
		lines := strings.Split(string(trimmed), "\n")
		for idx, rawLine := range lines {
			line := strings.TrimSpace(rawLine)
			if line == "" || strings.HasPrefix(line, "--") {
				continue
			}
			up := strings.ToUpper(line)
			if up == "BEGIN;" || up == "BEGIN" || up == "COMMIT;" || up == "COMMIT" {
				continue
			}
			m := roleTemplateSQLRe.FindStringSubmatch(line)
			if m == nil {
				return 0, fmt.Errorf("unsupported SQL at line %d", idx+1)
			}
			tbl := strings.ToLower(m[1])
			key, err := hex.DecodeString(m[2])
			if err != nil {
				return 0, fmt.Errorf("line %d invalid key hex: %w", idx+1, err)
			}
			id, ok := templateIDFromKey(key)
			if !ok {
				return 0, fmt.Errorf("line %d key is not a starter template ID (1..%d)", idx+1, maxTemplateRoleID-1)
			}
			val, err := hex.DecodeString(m[3])
			if err != nil {
				return 0, fmt.Errorf("line %d invalid value hex: %w", idx+1, err)
			}
			if _, err := strconv.ParseInt(m[4], 10, 64); err != nil {
				return 0, fmt.Errorf("line %d invalid timestamp: %w", idx+1, err)
			}
			entries = append(entries, roleTemplateEntry{id: id, table: tbl, key: key, val: val})
		}
	}

	if len(entries) == 0 {
		return 0, fmt.Errorf("no starter role template rows found in payload")
	}

	changedIDs := make(map[int64]struct{})
	err := st.WriteTx(func(tx *store.Tx) error {
		for _, e := range entries {
			if !overwrite {
				if _, exists, err := tx.Get(e.table, e.key); err != nil {
					return err
				} else if exists {
					continue
				}
			}
			if err := tx.Put(e.table, e.key, e.val); err != nil {
				return err
			}
			changedIDs[e.id] = struct{}{}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(changedIDs), nil
}

// AutoSeedRoleTemplates imports starter templates from path when the store currently has none.
// Returns (0, nil) if templates already exist, path is empty, or the seed file does not exist.
func AutoSeedRoleTemplates(st *store.Store, path string) (int, error) {
	path = strings.TrimSpace(path)
	if st == nil || path == "" {
		return 0, nil
	}
	cur, err := ListRoleTemplates(st)
	if err != nil {
		return 0, err
	}
	if len(cur) > 0 {
		return 0, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	return ImportRoleTemplates(st, b, false)
}
