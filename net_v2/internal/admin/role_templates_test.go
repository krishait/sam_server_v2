package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"samnet/internal/config"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func seedAdminTemplate(t *testing.T, st *store.Store, id int64, prof, gender, level uint8, money int64) {
	t.Helper()
	if err := st.WriteTx(func(tx *store.Tx) error {
		k := uproto.KeyI64(id)
		if err := tx.Put("base", k, encodeMsg(&uproto.RoleBase{Const0: 1, Id: id, Gender: gender, Status: uproto.BaseStatusDefault})); err != nil {
			return err
		}
		if err := tx.Put("detail", k, encodeMsg(&uproto.RoleDetail{Const0: 1, Id: id, Prof: prof, Level: level, WorldTid: 1})); err != nil {
			return err
		}
		if err := tx.Put("bag", k, encodeMsg(&uproto.RoleBag{Money: money})); err != nil {
			return err
		}
		return tx.Put("task", k, encodeMsg(&uproto.RoleTask{}))
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAdminRoleTemplatesAPI(t *testing.T) {
	dir := t.TempDir()
	srcDB, err := store.Open(filepath.Join(dir, "src.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer srcDB.Close()
	seedAdminTemplate(t, srcDB, 18, 2, 1, 1, 250)
	seedAdminTemplate(t, srcDB, 36, 4, 0, 1, 500)

	srcAdm := New(config.Config{}, srcDB, nil)
	hSrc := srcAdm.Handler()

	// Export SQL and JSON from srcDB.
	recSQL := httptest.NewRecorder()
	hSrc.ServeHTTP(recSQL, httptest.NewRequest(http.MethodGet, "/api/ops/role-templates/export?format=sql", nil))
	if recSQL.Code != http.StatusOK || !strings.Contains(recSQL.Body.String(), "INSERT OR IGNORE") {
		t.Fatalf("export sql = %d %s", recSQL.Code, recSQL.Body.String())
	}
	recJSON := httptest.NewRecorder()
	hSrc.ServeHTTP(recJSON, httptest.NewRequest(http.MethodGet, "/api/ops/role-templates/export?format=json", nil))
	if recJSON.Code != http.StatusOK || !strings.Contains(recJSON.Body.String(), "sam_role_templates_v1") {
		t.Fatalf("export json = %d %s", recJSON.Code, recJSON.Body.String())
	}

	// Import into empty dstDB + save seed file.
	dstDB, err := store.Open(filepath.Join(dir, "dst.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer dstDB.Close()
	seedPath := filepath.Join(dir, "default_roles_seed.sql")
	dstAdm := New(config.Config{DefaultRolesSeed: seedPath}, dstDB, nil)
	hDst := dstAdm.Handler()

	recImp := httptest.NewRecorder()
	reqImp := httptest.NewRequest(http.MethodPost, "/api/ops/role-templates/import?overwrite=1&save_seed=1", bytes.NewReader(recJSON.Body.Bytes()))
	hDst.ServeHTTP(recImp, reqImp)
	if recImp.Code != http.StatusOK {
		t.Fatalf("import = %d %s", recImp.Code, recImp.Body.String())
	}
	var impResp struct {
		OK       bool `json:"ok"`
		Imported int  `json:"imported"`
		Count    int  `json:"count"`
	}
	if err := json.Unmarshal(recImp.Body.Bytes(), &impResp); err != nil || !impResp.OK || impResp.Imported != 2 || impResp.Count != 2 {
		t.Fatalf("unexpected import response: %s", recImp.Body.String())
	}
	if _, err := os.Stat(seedPath); err != nil {
		t.Fatalf("seed file not written: %v", err)
	}

	// Reseed from saved seed file.
	recReseed := httptest.NewRecorder()
	hDst.ServeHTTP(recReseed, httptest.NewRequest(http.MethodPost, "/api/ops/role-templates/reseed?overwrite=1", nil))
	if recReseed.Code != http.StatusOK {
		t.Fatalf("reseed = %d %s", recReseed.Code, recReseed.Body.String())
	}

	// List templates.
	recList := httptest.NewRecorder()
	hDst.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/ops/role-templates", nil))
	if recList.Code != http.StatusOK || !strings.Contains(recList.Body.String(), `"id": 36`) {
		t.Fatalf("list = %d %s", recList.Code, recList.Body.String())
	}
}
