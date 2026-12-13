package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"samnet/internal/config"
	"samnet/internal/migrate"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func seedAdminTestDB(t *testing.T, path string, roleID int64, accID, roleName string) *store.Store {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	err = st.WriteTx(func(tx *store.Tx) error {
		rb := uproto.RoleBase{Const0: 1, Id: roleID, Name: uproto.EncodeUTF16LE(roleName), Accountid: []byte(accID), Status: uproto.BaseStatusDefault}
		rd := uproto.RoleDetail{Const0: 1, Id: roleID, Level: 50, Prof: 1}
		bag := uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48, Money: 1234}
		k := uproto.KeyI64(roleID)
		_ = tx.Put("base", k, encodeMsg(&rb))
		_ = tx.Put("detail", k, encodeMsg(&rd))
		_ = tx.Put("bag", k, encodeMsg(&bag))
		_ = tx.Put("rolename", uproto.KeyOctets(rb.Name), k)
		acc := uproto.Account{Rolelist: []int64{roleID}, CashAdd: 500}
		_ = tx.Put("account", uproto.KeyOctets([]byte(accID)), encodeMsg(&acc))
		_, err := migrate.RebuildIndexesTx(tx)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestAdminAPIAndAuth(t *testing.T) {
	tmp := t.TempDir()
	db1 := filepath.Join(tmp, "s1.db")
	db2 := filepath.Join(tmp, "s2.db")
	st1 := seedAdminTestDB(t, db1, 65538, "acc1", "HeroOne")
	defer st1.Close()
	st2 := seedAdminTestDB(t, db2, 65539, "acc2", "HeroTwo")
	_ = st2.Close()

	cfg := config.Default()
	cfg.DBPath = db1
	cfg.DataDir = tmp
	cfg.BackupDir = filepath.Join(tmp, "backups")
	cfg.AdminPass = "secret123"

	adm := New(cfg, st1, nil)
	h := adm.Handler()

	// /health is public
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("/health expected 200, got %d", rr.Code)
	}

	// / requires auth when AdminPass is set
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("/ without auth expected 401, got %d", rr.Code)
	}

	// With X-Admin-Token succeeds and serves embedded HTML UI (English default + EN/UK switcher)
	for _, tc := range []struct {
		path, want string
	}{
		{"/", "SAM DB v2 Admin"},
		{"/ops", "Operations"},
		{"/world", "World (read-only)"},
	} {
		req = httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("X-Admin-Token", "secret123")
		rr = httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		body := rr.Body.String()
		if rr.Code != 200 || !strings.Contains(body, tc.want) || !strings.Contains(body, `<html lang="en">`) || !strings.Contains(body, `id="langSwitch"`) {
			t.Fatalf("%s with auth unexpected: code=%d", tc.path, rr.Code)
		}
	}

	// Search roles (verify lowercase snake_case JSON fields expected by UI)
	req = httptest.NewRequest(http.MethodGet, "/api/roles?q=HeroOne", nil)
	req.Header.Set("X-Admin-Token", "secret123")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"name": "HeroOne"`) || !strings.Contains(rr.Body.String(), `"role_id": 65538`) {
		t.Fatalf("/api/roles unexpected: %d %s", rr.Code, rr.Body.String())
	}

	// Send mail to role
	req = httptest.NewRequest(http.MethodPost, "/api/roles/65538/mail", bytes.NewBufferString(`{"title":"Hi","body":"Gift","money":100}`))
	req.Header.Set("X-Admin-Token", "secret123")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"ok": true`) {
		t.Fatalf("/api/roles/65538/mail failed: %d %s", rr.Code, rr.Body.String())
	}

	// Transfer preview
	trBody, _ := json.Marshal(migrate.TransferOptions{SrcDBPath: db1, DstDBPath: db2, RoleIDs: []int64{65538}})
	req = httptest.NewRequest(http.MethodPost, "/api/transfer/preview", bytes.NewReader(trBody))
	req.Header.Set("X-Admin-Token", "secret123")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"success": true`) {
		t.Fatalf("/api/transfer/preview failed: %d %s", rr.Code, rr.Body.String())
	}

	// Merge preview
	mgBody, _ := json.Marshal(migrate.MergeOptions{PrimaryDBPath: db1, SecondaryDBPaths: []string{db2}})
	req = httptest.NewRequest(http.MethodPost, "/api/merge/preview", bytes.NewReader(mgBody))
	req.Header.Set("X-Admin-Token", "secret123")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"success": true`) {
		t.Fatalf("/api/merge/preview failed: %d %s", rr.Code, rr.Body.String())
	}
}
