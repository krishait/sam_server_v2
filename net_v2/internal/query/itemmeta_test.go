package query

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// buildDataBase writes a minimal data_base.bytes with one record in section typ.
func buildDataBase(t *testing.T, typ int, id uint32, rec []byte) string {
	t.Helper()
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	_, _ = zw.Write(rec)
	_ = zw.Close()
	var b bytes.Buffer
	b.Write(make([]byte, 8)) // versions
	for dt := 1; dt <= typ; dt++ {
		if dt != typ {
			_ = binary.Write(&b, binary.LittleEndian, [2]uint32{0, 0})
			continue
		}
		_ = binary.Write(&b, binary.LittleEndian, [2]uint32{1, uint32(len(rec))})
		_ = binary.Write(&b, binary.LittleEndian, id)
		_ = binary.Write(&b, binary.LittleEndian, uint16(z.Len()))
		_ = binary.Write(&b, binary.LittleEndian, uint32(z.Len()))
		b.Write(z.Bytes())
	}
	p := filepath.Join(t.TempDir(), "data_base.bytes")
	if err := os.WriteFile(p, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadItemMetaEquipment(t *testing.T) {
	rec := make([]byte, 0x110)
	binary.LittleEndian.PutUint32(rec[0x38:], 45) // use level
	binary.LittleEndian.PutUint32(rec[0xe0:], 5)  // quality
	binary.LittleEndian.PutUint32(rec[0xfc:], 2)  // class 0
	binary.LittleEndian.PutUint32(rec[0x100:], 3) // class 1
	binary.LittleEndian.PutUint32(rec[0x104:], 6) // class 2
	m, err := LoadItemMeta(buildDataBase(t, 51, 1234, rec))
	if err != nil {
		t.Fatal(err)
	}
	got := m[1234]
	if got.UseLevel != 45 || got.Quality != 5 || got.Class0 != 2 || got.Class1 != 3 || got.Class2 != 6 {
		t.Fatalf("meta = %+v", got)
	}
}
