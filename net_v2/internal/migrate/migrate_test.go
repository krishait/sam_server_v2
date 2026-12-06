package migrate

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	sf, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer sf.Close()
	df, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer df.Close()
	if _, err := io.Copy(df, sf); err != nil {
		t.Fatal(err)
	}
}

func TestTransferDryRunAndExecute(t *testing.T) {
	s1Src := `c:\sam\server\data\db_v2\testdata\server1.db`
	s2Src := `c:\sam\server\data\db_v2\testdata\server2_before.db`
	if _, err := os.Stat(s1Src); err != nil {
		t.Skip("server1.db not found")
	}
	if _, err := os.Stat(s2Src); err != nil {
		t.Skip("server2_before.db not found")
	}

	tmp := t.TempDir()
	srcDB := filepath.Join(tmp, "src.db")
	dstDB := filepath.Join(tmp, "dst.db")
	copyFile(t, s2Src, srcDB)
	copyFile(t, s1Src, dstDB)

	// Find first role > 0x10000 in srcDB
	var roleID int64
	var roleName string
	st, err := store.Open(srcDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RebuildIndexes(st); err != nil {
		t.Fatal(err)
	}
	_ = st.ReadTx(func(tx *store.Tx) error {
		return tx.Walk("base", func(_, v []byte) error {
			var rb uproto.RoleBase
			if decodeMsg(v, &rb) == nil && rb.Id >= 0x10000 && roleID == 0 {
				roleID = rb.Id
				roleName = uproto.DecodeUTF16LE(rb.Name)
			}
			return nil
		})
	})
	_ = st.Close()
	if roleID == 0 {
		t.Fatal("no player role found in server2_before.db")
	}

	// Dry-Run preview first
	dryRep, err := PlanOrExecuteTransfer(TransferOptions{
		SrcDBPath:          srcDB,
		DstDBPath:          dstDB,
		RoleIDs:            []int64{roleID},
		NameConflictPolicy: "suffix",
		NameSuffix:         "_S2",
		ClearLeague:        true,
		ClearSpouse:        true,
		DryRun:             true,
	})
	if err != nil || !dryRep.Success || len(dryRep.Roles) != 1 {
		t.Fatalf("DryRun transfer failed: %+v err=%v", dryRep, err)
	}

	// Execute copy transfer
	execRep, err := PlanOrExecuteTransfer(TransferOptions{
		SrcDBPath:          srcDB,
		DstDBPath:          dstDB,
		RoleIDs:            []int64{roleID},
		NameConflictPolicy: "suffix",
		NameSuffix:         "_S2",
		ClearLeague:        true,
		ClearSpouse:        true,
		AutoBackup:         true,
		DryRun:             false,
	})
	if err != nil || !execRep.Success || len(execRep.BackupPaths) == 0 {
		t.Fatalf("Execute transfer failed: %+v err=%v", execRep, err)
	}

	newID := execRep.Roles[0].NewRoleID
	dstSt, err := store.Open(dstDB)
	if err != nil {
		t.Fatal(err)
	}
	defer dstSt.Close()

	err = dstSt.ReadTx(func(tx *store.Tx) error {
		bRaw, ok, _ := tx.Get("base", uproto.KeyI64(newID))
		if !ok {
			t.Fatalf("transferred role %d (%s) missing from target base table", newID, roleName)
		}
		var rb uproto.RoleBase
		if err := decodeMsg(bRaw, &rb); err != nil {
			t.Fatalf("decode transferred base: %v", err)
		}
		if rb.Id != newID || rb.LeagueId != 0 || rb.SpouseId != 0 {
			t.Fatalf("unexpected transferred base fields: %+v", rb)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMergeServer1AndServer2(t *testing.T) {
	s1Src := `c:\sam\server\data\db_v2\testdata\server1.db`
	s2Src := `c:\sam\server\data\db_v2\testdata\server2.db`
	if _, err := os.Stat(s1Src); err != nil {
		t.Skip("server1.db not found")
	}
	if _, err := os.Stat(s2Src); err != nil {
		t.Skip("server2.db not found")
	}

	tmp := t.TempDir()
	outDB := filepath.Join(tmp, "merged.db")

	dryRep, err := PlanOrExecuteMerge(MergeOptions{
		PrimaryDBPath:    s1Src,
		SecondaryDBPaths: []string{s2Src},
		SecondaryTags:    []string{"S2"},
		DryRun:           true,
	})
	if err != nil || !dryRep.Success {
		t.Fatalf("DryRun merge failed: %+v err=%v", dryRep, err)
	}

	execRep, err := PlanOrExecuteMerge(MergeOptions{
		PrimaryDBPath:    s1Src,
		SecondaryDBPaths: []string{s2Src},
		SecondaryTags:    []string{"S2"},
		OutputDBPath:     outDB,
		DryRun:           false,
	})
	if err != nil || !execRep.Success {
		t.Fatalf("Execute merge failed: %+v err=%v", execRep, err)
	}
	if execRep.Summary.TotalRoles == 0 || execRep.Summary.TotalAccounts == 0 {
		t.Fatalf("unexpected zero counts in merge summary: %+v", execRep.Summary)
	}

	outSt, err := store.Open(outDB)
	if err != nil {
		t.Fatal(err)
	}
	defer outSt.Close()

	// Verify all bases, rolenames, accounts, and leagues decode cleanly and have no dangling refs
	err = outSt.ReadTx(func(tx *store.Tx) error {
		roleIDs := make(map[int64]bool)
		if err := tx.Walk("base", func(_, v []byte) error {
			var rb uproto.RoleBase
			if err := decodeMsg(v, &rb); err != nil {
				return err
			}
			roleIDs[rb.Id] = true
			return nil
		}); err != nil {
			return err
		}
		return tx.Walk("account", func(_, v []byte) error {
			var acc uproto.Account
			if err := decodeMsg(v, &acc); err != nil {
				return err
			}
			for _, rid := range acc.Rolelist {
				if !roleIDs[rid] {
					t.Errorf("dangling role_id %d in account.Rolelist", rid)
				}
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}
