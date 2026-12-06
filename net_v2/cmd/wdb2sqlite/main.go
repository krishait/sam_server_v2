// Command wdb2sqlite migrates a UENET::DBIMPL dbdata directory into a SAM db_v2 SQLite database
// and optionally verifies 100% row-by-row byte equality.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"os"
	"time"
	"unicode/utf16"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
	"samnet/internal/wdb"
)

func decodeUTF16LE(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	u16 := make([]uint16, len(b)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(b[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}

func main() {
	srcDir := flag.String("src", "", "Source dbdata directory (read-only)")
	dstDB := flag.String("dst", "", "Destination SQLite database path")
	verify := flag.Bool("verify", true, "Verify all migrated rows byte-for-byte after commit")
	flag.Parse()

	if *srcDir == "" || *dstDB == "" {
		flag.Usage()
		os.Exit(2)
	}

	t0 := time.Now()
	wals, err := wdb.CheckWAL(*srcDir)
	if err != nil {
		log.Fatalf("CheckWAL: %v", err)
	}
	for _, w := range wals {
		log.Printf("NOTE: sibling WAL file %s (%d bytes, pages=%d, log_ts=0x%x, check_res=%d). Ensure source db was checkpointed cleanly before production cutover.",
			w.Name, w.Size, w.Pages, w.LogTS, w.CheckResult)
	}

	tables, err := wdb.ReadAllTables(*srcDir)
	if err != nil {
		log.Fatalf("ReadAllTables: %v", err)
	}

	_ = os.Remove(*dstDB)
	_ = os.Remove(*dstDB + "-wal")
	_ = os.Remove(*dstDB + "-shm")

	st, err := store.Open(*dstDB)
	if err != nil {
		log.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	roleDetails := make(map[int64]*uproto.RoleDetail)
	for _, tbl := range tables {
		if tbl.Name != "detail" {
			continue
		}
		for _, rec := range tbl.Records {
			if len(rec.Key) != 8 {
				continue
			}
			rid := int64(binary.BigEndian.Uint64(rec.Key))
			if rid == 0 {
				continue
			}
			var d uproto.RoleDetail
			r := gnet.NewReader(rec.RawValue)
			if err := d.Decode(r); err == nil && r.Remaining() == 0 {
				roleDetails[rid] = &d
			}
		}
	}

	totalRows := 0

	if err := st.WriteTx(func(tx *store.Tx) error {
		for _, tbl := range tables {
			if !store.IsValidTable(tbl.Name) {
				log.Printf("SKIP unknown file %s", tbl.Name)
				continue
			}
			for _, rec := range tbl.Records {
				if err := tx.Put(tbl.Name, rec.Key, rec.RawValue); err != nil {
					return fmt.Errorf("%s put: %w", tbl.Name, err)
				}

				switch tbl.Name {
				case "account":
					ar := gnet.NewReader(rec.Key)
					accID := string(ar.Octets())
					var acc uproto.Account
					vr := gnet.NewReader(rec.RawValue)
					if err := acc.Decode(vr); err == nil {
						if err := tx.UpsertAccountIndex(store.AccountIndexRow{
							AccountID: accID,
							RoleCount: len(acc.Rolelist),
							CashAdd:   acc.CashAdd,
							CashUsed:  acc.CashUsed,
							CentsAdd:  int32(acc.CentsAdd),
							AddSerial: acc.AddSerial,
							Status:    int64(acc.Status),
							LoginTime: acc.LoginTime,
						}); err != nil {
							return err
						}
					}
				case "base":
					if len(rec.Key) == 8 {
						rid := int64(binary.BigEndian.Uint64(rec.Key))
						if rid != 0 {
							var rb uproto.RoleBase
							vr := gnet.NewReader(rec.RawValue)
							if err := rb.Decode(vr); err == nil {
								var lvl, prof int32
								if det, ok := roleDetails[rid]; ok {
									lvl = int32(det.Level)
									prof = int32(det.Prof)
								}
								if err := tx.UpsertRoleIndex(store.RoleIndexRow{
									RoleID:        rid,
									AccountID:     string(rb.Accountid),
									Name:          decodeUTF16LE(rb.Name),
									Gender:        int8(rb.Gender),
									Status:        int8(rb.Status),
									Level:         lvl,
									Prof:          prof,
									LeagueID:      rb.LeagueId,
									CreateTime:    rb.CreateTime,
									LastLoginTime: rb.LastLoginTime,
									DeleteTime:    rb.DeleteTime,
								}); err != nil {
									return err
								}
							}
						}
					}
				case "league":
					if len(rec.Key) == 8 {
						lid := int64(binary.BigEndian.Uint64(rec.Key))
						if lid != 0 {
							var lg uproto.LeagueInfo
							vr := gnet.NewReader(rec.RawValue)
							if err := lg.Decode(vr); err == nil {
								if err := tx.UpsertLeagueIndex(store.LeagueIndexRow{
									LeagueID:    lid,
									Name:        decodeUTF16LE(lg.LeagueName),
									Level:       int32(lg.Level),
									ChairmanID:  lg.ChairmanId,
									MemberCount: len(lg.Members),
									CreateTime:  int32(lg.CreateTime),
								}); err != nil {
									return err
								}
							}
						}
					}
				}
			}
			totalRows += len(tbl.Records)
		}
		if err := tx.SetMeta("schema_version", "1"); err != nil {
			return err
		}
		if err := tx.SetMeta("migrated_from", *srcDir); err != nil {
			return err
		}
		return tx.SetMeta("migrated_at", time.Now().UTC().Format(time.RFC3339))
	}); err != nil {
		log.Fatalf("WriteTx: %v", err)
	}

	if *verify {
		// Note: SQLite ORDER BY k compares BLOBs lexicographically (identical to B-tree Octets memcmp order?
		// Wait: WDB comparator compares keys by CompareOctets / memcmp or custom? To avoid ordering sensitivity,
		// compare exact map of key->sha256(val) per table!).
		wdbByTable := make(map[string]map[string][]byte, len(tables))
		for _, tbl := range tables {
			if !store.IsValidTable(tbl.Name) {
				continue
			}
			m := make(map[string][]byte, len(tbl.Records))
			for _, rec := range tbl.Records {
				m[string(rec.Key)] = rec.RawValue
			}
			wdbByTable[tbl.Name] = m
		}

		if err := st.ReadTx(func(tx *store.Tx) error {
			for tblName, expected := range wdbByTable {
				gotCount := 0
				if err := tx.Walk(tblName, func(k, v []byte) error {
					gotCount++
					wantVal, ok := expected[string(k)]
					if !ok {
						return fmt.Errorf("%s: unexpected key %x in sqlite", tblName, k)
					}
					if !bytes.Equal(v, wantVal) {
						return fmt.Errorf("%s: value mismatch for key %x (got %d, want %d)", tblName, k, len(v), len(wantVal))
					}
					return nil
				}); err != nil {
					return err
				}
				if gotCount != len(expected) {
					return fmt.Errorf("%s: row count mismatch got=%d want=%d", tblName, gotCount, len(expected))
				}
			}
			return nil
		}); err != nil {
			log.Fatalf("VERIFY FAILED: %v", err)
		}
		log.Printf("VERIFIED 100%%: %d records across %d tables match byte-for-byte", totalRows, len(wdbByTable))
	}

	log.Printf("Migrated %d rows into %s in %s", totalRows, *dstDB, time.Since(t0).Round(time.Millisecond))
}
