package admin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"samnet/internal/config"
	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
	"samnet/internal/wdb"
)

func buildTestWDBArchive(t *testing.T, dirForLocal string) []byte {
	t.Helper()
	roleID := int64(65536)
	aid := []byte("wdbadm1")

	makeTbl := func(k, v []byte) []byte {
		buf := make([]byte, wdb.PageSize*3)
		binary.LittleEndian.PutUint32(buf[4:8], 3)
		binary.LittleEndian.PutUint32(buf[8:12], 1)
		idx := buf[wdb.PageSize : wdb.PageSize*2]
		dat := buf[wdb.PageSize*2 : wdb.PageSize*3]
		binary.LittleEndian.PutUint16(idx[0xFE0+12:0xFE0+14], 1)

		wr := gnet.NewWriter(len(v) + 16)
		wr.CompactUint(uint32(len(v)))
		wr.CompactUint(uint32(len(v)))
		wrapped := append(wr.Bytes(), v...)
		recTotal := uint32(8 + len(k) + len(wrapped))
		binary.LittleEndian.PutUint16(dat[10:12], uint16(recTotal))
		binary.LittleEndian.PutUint32(dat[12:16], recTotal)
		binary.LittleEndian.PutUint32(dat[16:20], uint32(len(k)))
		copy(dat[20:], k)
		copy(dat[20+len(k):], wrapped)
		binary.LittleEndian.PutUint32(idx[4:8], 2)
		binary.LittleEndian.PutUint16(idx[14:16], 0)
		return buf
	}

	files := map[string][]byte{
		"account": makeTbl(uproto.KeyOctets(aid), encodeMsg(&uproto.Account{Accountname: aid, Rolelist: []int64{roleID}, Status: 1})),
		"base":    makeTbl(uproto.KeyI64(roleID), encodeMsg(&uproto.RoleBase{Const0: 1, Id: roleID, Name: uproto.EncodeUTF16LE("AdmWdb"), Accountid: aid, Gender: 0, Status: uproto.BaseStatusDefault})),
		"detail":  makeTbl(uproto.KeyI64(roleID), encodeMsg(&uproto.RoleDetail{Const0: 1, Id: roleID, Prof: 1, Level: 12, WorldTid: 1})),
	}

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for name, b := range files {
		if dirForLocal != "" {
			if err := os.WriteFile(filepath.Join(dirForLocal, name), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		_ = tw.WriteHeader(&tar.Header{Name: "dbdata/" + name, Mode: 0o644, Size: int64(len(b)), Typeflag: tar.TypeReg})
		_, _ = tw.Write(b)
	}
	_ = tw.Close()
	_ = gw.Close()
	return buf.Bytes()
}

func TestAdminWDBImport(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "live.sqlite")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.WriteTx(func(tx *store.Tx) error {
		return tx.Put("base", uproto.KeyI64(88888), []byte("old"))
	})

	localWDB := filepath.Join(dir, "src_dbdata")
	if err := os.MkdirAll(localWDB, 0o755); err != nil {
		t.Fatal(err)
	}
	tgz := buildTestWDBArchive(t, localWDB)

	adm := New(config.Config{DBPath: dbPath, DataDir: dir, BackupDir: filepath.Join(dir, "backups")}, st, nil)
	h := adm.Handler()

	// 1. Multipart archive upload -> mode=new
	var mpBody bytes.Buffer
	mw := multipart.NewWriter(&mpBody)
	_ = mw.WriteField("mode", "new")
	_ = mw.WriteField("name", "imported_test")
	_ = mw.WriteField("verify", "1")
	fw, _ := mw.CreateFormFile("archive", "dbdata.tar.gz")
	_, _ = fw.Write(tgz)
	_ = mw.Close()

	recNew := httptest.NewRecorder()
	reqNew := httptest.NewRequest(http.MethodPost, "/api/ops/wdb-import", &mpBody)
	reqNew.Header.Set("Content-Type", mw.FormDataContentType())
	h.ServeHTTP(recNew, reqNew)
	if recNew.Code != http.StatusOK {
		t.Fatalf("wdb-import new = %d %s", recNew.Code, recNew.Body.String())
	}
	var respNew struct {
		OK     bool `json:"ok"`
		Result struct {
			Tables     int    `json:"tables"`
			Rows       int    `json:"rows"`
			Verified   bool   `json:"verified"`
			OutputPath string `json:"output_path"`
		} `json:"result"`
	}
	if err := json.Unmarshal(recNew.Body.Bytes(), &respNew); err != nil || !respNew.OK || respNew.Result.Rows != 3 || !respNew.Result.Verified {
		t.Fatalf("unexpected new response: %s", recNew.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "imported_test.sqlite")); err != nil {
		t.Fatalf("imported_test.sqlite missing: %v", err)
	}

	// 2. Local server folder -> mode=replace (creates auto-backup & replaces live store)
	recRep := httptest.NewRecorder()
	reqRep := httptest.NewRequest(http.MethodPost, "/api/ops/wdb-import", bytes.NewBufferString(`{"src_dir":`+strconvQuote(localWDB)+`,"mode":"replace","verify":true}`))
	reqRep.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(recRep, reqRep)
	if recRep.Code != http.StatusOK {
		t.Fatalf("wdb-import replace = %d %s", recRep.Code, recRep.Body.String())
	}
	var respRep struct {
		OK     bool `json:"ok"`
		Result struct {
			BackupPath      string `json:"backup_path"`
			RestartRequired bool   `json:"restart_required"`
			Roles           int    `json:"roles"`
		} `json:"result"`
	}
	if err := json.Unmarshal(recRep.Body.Bytes(), &respRep); err != nil || !respRep.OK || !respRep.Result.RestartRequired || respRep.Result.Roles != 1 || respRep.Result.BackupPath == "" {
		t.Fatalf("unexpected replace response: %s", recRep.Body.String())
	}
	if _, err := os.Stat(respRep.Result.BackupPath); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
