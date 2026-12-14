package migrate

import (
	"os"
	"path/filepath"
	"testing"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

func putTestStarterTemplate(t *testing.T, st *store.Store, id int64, prof, gender, level uint8, money int64) {
	t.Helper()
	if err := st.WriteTx(func(tx *store.Tx) error {
		k := uproto.KeyI64(id)
		if err := tx.Put("base", k, encodeMsg(&uproto.RoleBase{Const0: 1, Id: id, Gender: gender, Status: uproto.BaseStatusDefault})); err != nil {
			return err
		}
		if err := tx.Put("detail", k, encodeMsg(&uproto.RoleDetail{Const0: 1, Id: id, Prof: prof, Level: level, WorldTid: 101})); err != nil {
			return err
		}
		if err := tx.Put("bag", k, encodeMsg(&uproto.RoleBag{Money: money})); err != nil {
			return err
		}
		return tx.Put("task", k, encodeMsg(&uproto.RoleTask{TaskData: []byte("t")}))
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRoleTemplatesExportImportAndAutoSeed(t *testing.T) {
	dir := t.TempDir()
	src, err := store.Open(filepath.Join(dir, "src.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()

	putTestStarterTemplate(t, src, 16, 1, 0, 1, 500)
	putTestStarterTemplate(t, src, 36, 2, 1, 5, 1000)
	putTestStarterTemplate(t, src, 65536, 3, 0, 80, 99999) // player role: must be excluded

	list, err := ListRoleTemplates(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != 16 || list[1].ID != 36 || list[1].Prof != 2 || list[1].Gender != 1 || list[1].Money != 1000 {
		t.Fatalf("ListRoleTemplates = %+v", list)
	}

	sqlBytes, err := ExportRoleTemplatesSQL(src)
	if err != nil {
		t.Fatal(err)
	}
	jsonBytes, err := ExportRoleTemplatesJSON(src)
	if err != nil {
		t.Fatal(err)
	}

	// Empty DB auto-seeds from SQL file.
	seedPath := filepath.Join(dir, "default_roles_seed.sql")
	if err := os.WriteFile(seedPath, sqlBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	dst, err := store.Open(filepath.Join(dir, "dst.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()

	n, err := AutoSeedRoleTemplates(dst, seedPath)
	if err != nil || n != 2 {
		t.Fatalf("AutoSeedRoleTemplates = %d, err=%v", n, err)
	}
	// Second run on non-empty DB skips.
	if n2, err := AutoSeedRoleTemplates(dst, seedPath); err != nil || n2 != 0 {
		t.Fatalf("second AutoSeedRoleTemplates = %d, err=%v", n2, err)
	}

	// Update template 16 in src and verify overwrite=false keeps old while overwrite=true updates.
	putTestStarterTemplate(t, src, 16, 1, 0, 9, 7777)
	jsonUpdated, err := ExportRoleTemplatesJSON(src)
	if err != nil {
		t.Fatal(err)
	}
	if nKeep, err := ImportRoleTemplates(dst, jsonUpdated, false); err != nil || nKeep != 0 {
		t.Fatalf("ImportRoleTemplates(overwrite=false) = %d, err=%v", nKeep, err)
	}
	if nUpd, err := ImportRoleTemplates(dst, jsonUpdated, true); err != nil || nUpd != 2 {
		t.Fatalf("ImportRoleTemplates(overwrite=true) = %d, err=%v", nUpd, err)
	}
	listAfter, _ := ListRoleTemplates(dst)
	if listAfter[0].Level != 9 || listAfter[0].Money != 7777 {
		t.Fatalf("template 16 not overwritten: %+v", listAfter[0])
	}

	// Reject non-starter ID (>= 4096).
	badJSON := []byte(`{"format":"sam_role_templates_v1","templates":[{"id":65536,"base_hex":"01"}]}`)
	if _, err := ImportRoleTemplates(dst, badJSON, true); err == nil {
		t.Fatal("expected error for non-starter role ID 65536")
	}
	// Reject arbitrary SQL.
	if _, err := ImportRoleTemplates(dst, []byte("DROP TABLE t_base;"), true); err == nil {
		t.Fatal("expected error for non-INSERT SQL")
	}

	// Empty DB also seeds from JSON.
	dst2, err := store.Open(filepath.Join(dir, "dst2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer dst2.Close()
	if _, err := ImportRoleTemplates(dst2, jsonBytes, false); err != nil {
		t.Fatalf("ImportRoleTemplates JSON: %v", err)
	}
	list2, _ := ListRoleTemplates(dst2)
	if len(list2) != 2 {
		t.Fatalf("dst2 templates = %+v", list2)
	}
}
