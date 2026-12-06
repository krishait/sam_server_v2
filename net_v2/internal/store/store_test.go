package store

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"testing"
)

func TestStoreCRUDAndBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	key := make([]byte, 8)
	binary.BigEndian.PutUint64(key, 131072)
	val := []byte("role_payload_bytes")

	if err := st.WriteTx(func(tx *Tx) error {
		if err := tx.Put("base", key, val); err != nil {
			return err
		}
		return tx.UpsertRoleIndex(RoleIndexRow{
			RoleID:    131072,
			AccountID: "66d57d05ccb10",
			Name:      "Himura",
			Level:     100,
		})
	}); err != nil {
		t.Fatal(err)
	}

	if err := st.ReadTx(func(tx *Tx) error {
		got, ok, err := tx.Get("base", key)
		if err != nil || !ok || !bytes.Equal(got, val) {
			t.Fatalf("Get mismatch ok=%v err=%v", ok, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	bakPath := filepath.Join(dir, "backup.db")
	if err := st.Backup(bakPath); err != nil {
		t.Fatal(err)
	}
	counts, err := st.TableCounts()
	if err != nil || counts["base"] != 1 {
		t.Fatalf("TableCounts base=%d err=%v", counts["base"], err)
	}
}

func BenchmarkPutRole(b *testing.B) {
	dir := b.TempDir()
	st, err := Open(filepath.Join(dir, "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()

	key := make([]byte, 8)
	val := bytes.Repeat([]byte{0x42}, 8192)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		binary.BigEndian.PutUint64(key, uint64(i%256+1))
		if err := st.WriteTx(func(tx *Tx) error {
			return tx.Put("detail", key, val)
		}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGetRole(b *testing.B) {
	dir := b.TempDir()
	st, err := Open(filepath.Join(dir, "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()

	key := make([]byte, 8)
	val := bytes.Repeat([]byte{0x42}, 8192)
	_ = st.WriteTx(func(tx *Tx) error {
		for i := 1; i <= 256; i++ {
			binary.BigEndian.PutUint64(key, uint64(i))
			if err := tx.Put("detail", key, val); err != nil {
				return err
			}
		}
		return nil
	})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		binary.BigEndian.PutUint64(key, uint64(i%256+1))
		if err := st.ReadTx(func(tx *Tx) error {
			_, ok, err := tx.Get("detail", key)
			if err != nil || !ok {
				return err
			}
			return nil
		}); err != nil {
			b.Fatal(err)
		}
	}
}
