package wdb

import (
	"os"
	"testing"
)

func TestReadDBF2(t *testing.T) {
	dir := `c:\sam\server\export\dbf\dbf2\dbdata`
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("dbf2 not present: %v", err)
	}
	wals, err := CheckWAL(dir)
	if err != nil {
		t.Fatalf("CheckWAL: %v", err)
	}
	if len(wals) == 0 {
		t.Fatalf("expected WAL file in dbf2/dblogs")
	}
	tables, err := ReadAllTables(dir)
	if err != nil {
		t.Fatalf("ReadAllTables: %v", err)
	}
	if len(tables) != 31 {
		t.Fatalf("expected 31 tables, got %d", len(tables))
	}
	total := 0
	for _, tbl := range tables {
		total += len(tbl.Records)
	}
	if total != 5556 {
		t.Fatalf("expected 5556 total records in dbf2, got %d", total)
	}
}
