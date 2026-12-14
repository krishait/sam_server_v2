package migrate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
	"samnet/internal/wdb"
)

// makeSyntheticWDBTable constructs a minimal 3-page UENET::DBIMPL B-tree table:
// page 0: superblock (RootIndexIdx = 1, MaxPageIdx = 3)
// page 1: leaf index page with entries [0..len(records)) pointing to page 2 data records
// page 2: sequential uncompressed data records
func makeSyntheticWDBTable(t *testing.T, recs []struct{ k, v []byte }) []byte {
	t.Helper()
	buf := make([]byte, wdb.PageSize*3)
	// page 0 header
	binary.LittleEndian.PutUint32(buf[4:8], 3) // MaxPageIdx
	binary.LittleEndian.PutUint32(buf[8:12], 1) // RootIndexIdx = 1

	idxPage := buf[wdb.PageSize : wdb.PageSize*2]
	dataPage := buf[wdb.PageSize*2 : wdb.PageSize*3]

	// lPos=0, rPos=len(recs)
	binary.LittleEndian.PutUint16(idxPage[0xFE0+10:0xFE0+12], 0)
	binary.LittleEndian.PutUint16(idxPage[0xFE0+12:0xFE0+14], uint16(len(recs)))

	pos := uint16(0)
	for i, rec := range recs {
		wr := gnet.NewWriter(len(rec.v) + 16)
		wr.CompactUint(uint32(len(rec.v)))
		wr.CompactUint(uint32(len(rec.v)))
		wrapped := append(wr.Bytes(), rec.v...)

		recTotal := uint32(8 + len(rec.k) + len(wrapped))
		if int(pos)+12+int(recTotal) > wdb.PageSize {
			t.Fatalf("synthetic WDB data page overflow")
		}
		// data_hdr (12 bytes): nextPg=0, nextPos=0, res=0, sliceSize=recTotal
		binary.LittleEndian.PutUint16(dataPage[pos+10:pos+12], uint16(recTotal))
		payload := dataPage[pos+12:]
		binary.LittleEndian.PutUint32(payload[0:4], recTotal)
		binary.LittleEndian.PutUint32(payload[4:8], uint32(len(rec.k)))
		copy(payload[8:], rec.k)
		copy(payload[8+len(rec.k):], wrapped)

		// index slot (16 bytes): childIdx=0, valPg=2, valPos=pos
		off := i * 16
		binary.LittleEndian.PutUint32(idxPage[off+4:off+8], 2)
		binary.LittleEndian.PutUint16(idxPage[off+14:off+16], pos)
		pos += 12 + uint16(recTotal)
	}
	return buf
}

func makeSyntheticWDBFiles(t *testing.T) map[string][]byte {
	t.Helper()
	roleID := int64(65536)
	aid := []byte("wdbuser1")
	accKey := uproto.KeyOctets(aid)
	accVal := encodeMsg(&uproto.Account{Accountname: aid, Rolelist: []int64{roleID}, Status: 1, CashAdd: 100})
	baseKey := uproto.KeyI64(roleID)
	baseVal := encodeMsg(&uproto.RoleBase{Const0: 1, Id: roleID, Name: uproto.EncodeUTF16LE("WdbHero"), Accountid: aid, Gender: 1, Status: uproto.BaseStatusDefault})
	detVal := encodeMsg(&uproto.RoleDetail{Const0: 1, Id: roleID, Prof: 2, Level: 55, WorldTid: 1})

	return map[string][]byte{
		"account": makeSyntheticWDBTable(t, []struct{ k, v []byte }{{k: accKey, v: accVal}}),
		"base":    makeSyntheticWDBTable(t, []struct{ k, v []byte }{{k: baseKey, v: baseVal}}),
		"detail":  makeSyntheticWDBTable(t, []struct{ k, v []byte }{{k: baseKey, v: detVal}}),
	}
}

func TestExtractWDBArchiveAndImport(t *testing.T) {
	files := makeSyntheticWDBFiles(t)

	// Build a .tar.gz archive with nested dbdata/ paths + junk/traversal paths.
	var tgzBuf bytes.Buffer
	gw := gzip.NewWriter(&tgzBuf)
	tw := tar.NewWriter(gw)
	for name, content := range files {
		hdr := &tar.Header{Name: "dbdata/" + name, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	// Non-table file should be ignored harmlessly.
	_ = tw.WriteHeader(&tar.Header{Name: "dbdata/README.txt", Mode: 0o644, Size: 2, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("hi"))
	_ = tw.Close()
	_ = gw.Close()

	extDir := t.TempDir()
	if _, err := ExtractWDBArchive(tgzBuf.Bytes(), extDir); err != nil {
		t.Fatalf("ExtractWDBArchive tgz: %v", err)
	}

	// Import into new SQLite file with verify=true.
	dstPath := filepath.Join(t.TempDir(), "imported.sqlite")
	res, err := ImportWDBToNewFile(extDir, dstPath, true)
	if err != nil {
		t.Fatalf("ImportWDBToNewFile: %v", err)
	}
	if res.Tables != 3 || res.Rows != 3 || res.Accounts != 1 || res.Roles != 1 || !res.Verified {
		t.Fatalf("unexpected import result: %+v", res)
	}

	// Zip-slip rejection test.
	var badZip bytes.Buffer
	zw := zip.NewWriter(&badZip)
	zf, _ := zw.Create("../../evil")
	_, _ = zf.Write([]byte("x"))
	_ = zw.Close()
	if _, err := ExtractWDBArchive(badZip.Bytes(), t.TempDir()); err == nil {
		t.Fatal("expected error for zip-slip archive")
	}

	// Valid .zip archive + replaceExisting into live Store.
	var goodZip bytes.Buffer
	zw2 := zip.NewWriter(&goodZip)
	for name, content := range files {
		w, _ := zw2.Create("export/dbdata/" + name)
		_, _ = w.Write(content)
	}
	_ = zw2.Close()

	extZip := t.TempDir()
	if _, err := ExtractWDBArchive(goodZip.Bytes(), extZip); err != nil {
		t.Fatalf("ExtractWDBArchive zip: %v", err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "live.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// Pre-populate stale record that replaceExisting must clear.
	_ = st.WriteTx(func(tx *store.Tx) error {
		return tx.Put("base", uproto.KeyI64(999999), []byte("stale"))
	})
	repRes, err := ImportWDBToStore(extZip, st, true, true)
	if err != nil {
		t.Fatalf("ImportWDBToStore(replace=true): %v", err)
	}
	if repRes.Rows != 3 || repRes.Roles != 1 || !repRes.Verified {
		t.Fatalf("unexpected replace result: %+v", repRes)
	}
	_ = st.ReadTx(func(tx *store.Tx) error {
		if _, ok, _ := tx.Get("base", uproto.KeyI64(999999)); ok {
			t.Fatal("stale role 999999 was not cleared on replace")
		}
		return nil
	})
	if _, err := os.Stat(dstPath); err != nil {
		t.Fatalf("dstPath missing: %v", err)
	}
}
