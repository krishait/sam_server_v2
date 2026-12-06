package hestia

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"samsdk/internal/gnet"
)

func TestDecodeSyncAccountInfo(t *testing.T) {
	var w gnet.Writer
	w.Octets([]byte("6ac637e97834c"))
	w.Octets([]byte("key"))
	w.I32(3)
	w.I32(1)
	w.I64(65540)
	w.Octets([]byte{0x1f, 0x04, 0x40, 0x04}) // "Пр" UTF-16LE
	w.U8(1)
	w.U8(2)
	w.U8(0)
	w.U8(60)
	w.I32(100)
	w.I32(0)
	w.I32(200)
	w.Octets(nil)
	w.U8(0)
	w.I16(0)
	w.I32(0)
	w.I32(0)
	w.I32(0)
	f, left, err := Decode(1702, w.Bytes())
	if err != nil || left != 0 {
		t.Fatalf("%v %d", err, left)
	}
	ri := f["roleinfo"].(map[string]any)
	if ri["level"].(uint8) != 60 || ri["name"].(map[string]string)["utf16"] != "Пр" || f["accountid"] != "6ac637e97834c" {
		t.Fatalf("%+v", f)
	}
	dir := t.TempDir()
	r := NewRecorder(dir, 3, 64)
	r.Record("p", 3, 1702, w.Bytes())
	r.Record("p", 3, 9999, []byte{1, 2})
	r.Close()
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	fh, _ := os.Open(files[0])
	sc := bufio.NewScanner(fh)
	n := 0
	for sc.Scan() {
		var ev Event
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 2 {
		t.Fatalf("lines %d", n)
	}
}
