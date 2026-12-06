package migrate

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

type TransferOptions struct {
	SrcDBPath          string  `json:"src_db_path"`
	DstDBPath          string  `json:"dst_db_path"`
	RoleIDs            []int64 `json:"role_ids"`
	TargetAccountID    string  `json:"target_account_id"`
	NameConflictPolicy string  `json:"name_conflict_policy"` // "suffix" (default) | "fail"
	NameSuffix         string  `json:"name_suffix"`          // default "_T"
	RoleIDPolicy       string  `json:"role_id_policy"`       // "preserve_if_free" (default) | "always_realloc"
	ClearLeague        bool    `json:"clear_league"`
	ClearSpouse        bool    `json:"clear_spouse"`
	DeleteFromSource   bool    `json:"delete_from_source"`
	AutoBackup         bool    `json:"auto_backup"`
	DryRun             bool    `json:"dry_run"`
	BackupDir          string  `json:"backup_dir,omitempty"`

	// Optional open stores so the running dbserver can reuse its live Store without lock contention.
	SrcStore *store.Store `json:"-"`
	DstStore *store.Store `json:"-"`
}

type RoleTransferPlan struct {
	OldRoleID     int64    `json:"old_role_id"`
	NewRoleID     int64    `json:"new_role_id"`
	OldName       string   `json:"old_name"`
	NewName       string   `json:"new_name"`
	Level         uint8    `json:"level"`
	Prof          uint8    `json:"prof"`
	SrcAccountID  string   `json:"src_account_id"`
	DstAccountID  string   `json:"dst_account_id"`
	IDCollision   bool     `json:"id_collision"`
	NameCollision bool     `json:"name_collision"`
	Warnings      []string `json:"warnings,omitempty"`
}

type TransferReport struct {
	DryRun      bool               `json:"dry_run"`
	SrcDBPath   string             `json:"src_db_path"`
	DstDBPath   string             `json:"dst_db_path"`
	BackupPaths []string           `json:"backup_paths,omitempty"`
	Roles       []RoleTransferPlan `json:"roles"`
	Errors      []string           `json:"errors,omitempty"`
	Success     bool               `json:"success"`
}

var roleScopedTables = []string{
	"base",
	"detail",
	"bag",
	"task",
	"friends",
	"mailbox",
	"spread",
	"auctionrelation",
	"messageboard",
	"rolerename",
	"roleforbid",
}

func openOrReuseStore(path string, override *store.Store) (*store.Store, bool, error) {
	if override != nil {
		return override, false, nil
	}
	if path == "" {
		return nil, false, fmt.Errorf("database path is empty")
	}
	st, err := store.Open(path)
	if err != nil {
		return nil, false, err
	}
	return st, true, nil
}

// PlanOrExecuteTransfer analyses (DryRun=true) or executes a character transfer between two SQLite DBs.
func PlanOrExecuteTransfer(opts TransferOptions) (*TransferReport, error) {
	if len(opts.RoleIDs) == 0 {
		return nil, fmt.Errorf("role_ids must not be empty")
	}
	if opts.NameConflictPolicy == "" {
		opts.NameConflictPolicy = "suffix"
	}
	if opts.NameSuffix == "" {
		opts.NameSuffix = "_T"
	}
	if opts.RoleIDPolicy == "" {
		opts.RoleIDPolicy = "preserve_if_free"
	}

	rep := &TransferReport{
		DryRun:    opts.DryRun,
		SrcDBPath: opts.SrcDBPath,
		DstDBPath: opts.DstDBPath,
	}

	srcSt, closeSrc, err := openOrReuseStore(opts.SrcDBPath, opts.SrcStore)
	if err != nil {
		return nil, fmt.Errorf("open source db: %w", err)
	}
	if closeSrc {
		defer srcSt.Close()
	}

	dstSt, closeDst, err := openOrReuseStore(opts.DstDBPath, opts.DstStore)
	if err != nil {
		return nil, fmt.Errorf("open target db: %w", err)
	}
	if closeDst {
		defer dstSt.Close()
	}

	// Snapshot used role IDs, sentinel, role names, and account role counts in target DB.
	usedIDs := make(map[int64]bool)
	usedNames := make(map[string]bool)
	dstAccCounts := make(map[string]int)
	var maxDstID int64
	var sentinelID int64

	if err := dstSt.ReadTx(func(tx *store.Tx) error {
		if sRaw, ok, _ := tx.Get("base", uproto.KeyI64(0)); ok {
			var sb uproto.RoleBase
			if decodeMsg(sRaw, &sb) == nil {
				sentinelID = sb.Id
			}
		}
		if err := tx.Walk("base", func(k, v []byte) error {
			if len(k) == 8 {
				rid := int64(binary.BigEndian.Uint64(k))
				if rid > 0 {
					usedIDs[rid] = true
					if rid >= 0x10000 && rid > maxDstID {
						maxDstID = rid
					}
				}
			}
			var rb uproto.RoleBase
			if decodeMsg(v, &rb) == nil && len(rb.Name) > 0 {
				usedNames[strings.ToLower(uproto.DecodeUTF16LE(rb.Name))] = true
			}
			return nil
		}); err != nil {
			return err
		}
		_ = tx.Walk("rolename", func(k, _ []byte) error {
			r := gnet.NewReader(k)
			raw := r.Octets()
			if r.Err() == nil && len(raw) > 0 {
				if nm := uproto.DecodeUTF16LE(raw); nm != "" {
					usedNames[strings.ToLower(nm)] = true
				}
			}
			return nil
		})
		return tx.Walk("account", func(k, v []byte) error {
			var acc uproto.Account
			if decodeMsg(v, &acc) == nil {
				r := gnet.NewReader(k)
				aid := string(r.Octets())
				if r.Err() == nil && aid != "" {
					dstAccCounts[aid] = len(acc.Rolelist)
				}
			}
			return nil
		})
	}); err != nil {
		return nil, fmt.Errorf("scan target db: %w", err)
	}

	localLow := sentinelID & 0xFFFF
	if localLow == 0 {
		localLow = maxDstID & 0xFFFF
	}
	if localLow == 0 {
		localLow = 2
	}
	nextAlloc := max(sentinelID, maxDstID)
	if nextAlloc < 0x10000 {
		nextAlloc = localLow
	}

	// Read source roles & plan mappings
	type loadedRole struct {
		plan RoleTransferPlan
		base uproto.RoleBase
		det  uproto.RoleDetail
		data map[string][]byte
	}
	var items []loadedRole

	err = srcSt.ReadTx(func(tx *store.Tx) error {
		seenReq := make(map[int64]bool)
		for _, rid := range opts.RoleIDs {
			if seenReq[rid] {
				continue
			}
			seenReq[rid] = true
			if rid <= 0 {
				rep.Errors = append(rep.Errors, fmt.Sprintf("недійсний role_id %d", rid))
				continue
			}
			rKey := uproto.KeyI64(rid)
			bRaw, ok, err := tx.Get("base", rKey)
			if err != nil {
				return err
			}
			if !ok {
				rep.Errors = append(rep.Errors, fmt.Sprintf("персонаж %d не знайдений у вихідній БД", rid))
				continue
			}
			var rb uproto.RoleBase
			if err := decodeMsg(bRaw, &rb); err != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("помилка декодування base[%d]: %v", rid, err))
				continue
			}
			var rd uproto.RoleDetail
			if dRaw, ok, _ := tx.Get("detail", rKey); ok {
				_ = decodeMsg(dRaw, &rd)
			}

			oldName := uproto.DecodeUTF16LE(rb.Name)
			newName := oldName
			nameCol := false
			if usedNames[strings.ToLower(newName)] {
				nameCol = true
				if opts.NameConflictPolicy == "fail" {
					rep.Errors = append(rep.Errors, fmt.Sprintf("конфлікт імені %q у цільовій БД", oldName))
					continue
				}
				cand := oldName + opts.NameSuffix
				for idx := 2; usedNames[strings.ToLower(cand)]; idx++ {
					cand = fmt.Sprintf("%s%s%d", oldName, opts.NameSuffix, idx)
				}
				newName = cand
			}
			usedNames[strings.ToLower(newName)] = true

			newID := rid
			idCol := usedIDs[rid]
			if idCol || opts.RoleIDPolicy == "always_realloc" {
				for {
					nextAlloc += 0x10000
					if !usedIDs[nextAlloc] {
						newID = nextAlloc
						break
					}
				}
			}
			usedIDs[newID] = true

			dstAcc := strings.TrimSpace(opts.TargetAccountID)
			if dstAcc == "" {
				dstAcc = string(rb.Accountid)
			}
			if dstAcc == "" {
				rep.Errors = append(rep.Errors, fmt.Sprintf("персонаж %d не має account_id", rid))
				continue
			}
			if dstAccCounts[dstAcc] >= 8 {
				rep.Errors = append(rep.Errors, fmt.Sprintf("акаунт %q у цільовій БД вже має %d/8 персонажів", dstAcc, dstAccCounts[dstAcc]))
				continue
			}
			dstAccCounts[dstAcc]++

			var warnings []string
			if opts.ClearLeague && rb.LeagueId != 0 {
				warnings = append(warnings, fmt.Sprintf("очищено прив'язку до гільдії %d", rb.LeagueId))
			}
			if opts.ClearSpouse && (rb.SpouseId != 0 || rb.MarryId != 0) {
				warnings = append(warnings, "очищено шлюбні прив'язки")
			}

			tblData := make(map[string][]byte, len(roleScopedTables))
			for _, tbl := range roleScopedTables {
				if tbl == "base" || tbl == "detail" {
					continue
				}
				if raw, ok, _ := tx.Get(tbl, rKey); ok {
					tblData[tbl] = append([]byte(nil), raw...)
				}
			}

			items = append(items, loadedRole{
				plan: RoleTransferPlan{
					OldRoleID:     rid,
					NewRoleID:     newID,
					OldName:       oldName,
					NewName:       newName,
					Level:         rd.Level,
					Prof:          rd.Prof,
					SrcAccountID:  string(rb.Accountid),
					DstAccountID:  dstAcc,
					IDCollision:   idCol,
					NameCollision: nameCol,
					Warnings:      warnings,
				},
				base: rb,
				det:  rd,
				data: tblData,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	for i := range items {
		rep.Roles = append(rep.Roles, items[i].plan)
	}
	if len(rep.Errors) > 0 {
		rep.Success = false
		return rep, nil
	}
	if opts.DryRun {
		rep.Success = true
		return rep, nil
	}

	// Execute: optional automatic backups first
	if opts.AutoBackup {
		ts := time.Now().Format("20060102_150405")
		bDir := opts.BackupDir
		if bDir == "" {
			bDir = filepath.Join(filepath.Dir(opts.DstDBPath), "backups")
		}
		dstBak := filepath.Join(bDir, fmt.Sprintf("pre_transfer_dst_%s.sqlite", ts))
		if err := dstSt.Backup(dstBak); err != nil {
			return nil, fmt.Errorf("backup target db: %w", err)
		}
		rep.BackupPaths = append(rep.BackupPaths, dstBak)
		if opts.DeleteFromSource && opts.SrcDBPath != opts.DstDBPath {
			srcBak := filepath.Join(bDir, fmt.Sprintf("pre_transfer_src_%s.sqlite", ts))
			if err := srcSt.Backup(srcBak); err != nil {
				return nil, fmt.Errorf("backup source db: %w", err)
			}
			rep.BackupPaths = append(rep.BackupPaths, srcBak)
		}
	}

	// Write into target DB atomically
	now := int32(time.Now().Unix())
	err = dstSt.WriteTx(func(tx *store.Tx) error {
		var maxWrittenID int64
		for i := range items {
			it := &items[i]
			p := it.plan
			rb := it.base
			rd := it.det

			rb.Const0 = 1
			rb.Id = p.NewRoleID
			rb.Name = uproto.EncodeUTF16LE(p.NewName)
			rb.Accountid = []byte(p.DstAccountID)
			rb.Status = uproto.BaseStatusDefault
			rb.DeleteTime = 0
			if opts.ClearLeague {
				rb.LeagueId = 0
				rb.LeagueCaste = 0
				rb.LeagueJoinTime = 0
			}
			if opts.ClearSpouse {
				rb.SpouseId = 0
				rb.MarryId = 0
				rb.MarryStatus = 0
			}
			rd.Const0 = 1
			rd.Id = p.NewRoleID

			newKey := uproto.KeyI64(p.NewRoleID)
			if err := tx.Put("base", newKey, encodeMsg(&rb)); err != nil {
				return err
			}
			if err := tx.Put("detail", newKey, encodeMsg(&rd)); err != nil {
				return err
			}
			if err := tx.Put("rolename", uproto.KeyOctets(rb.Name), newKey); err != nil {
				return err
			}
			for tbl, raw := range it.data {
				if tbl == "mailbox" && p.NewRoleID != p.OldRoleID {
					var mb uproto.MailBox
					if decodeMsg(raw, &mb) == nil {
						for j := range mb.Mails {
							mb.Mails[j].Header.Receiver = p.NewRoleID
						}
						for j := range mb.SysMails {
							mb.SysMails[j].Header.Receiver = p.NewRoleID
						}
						raw = encodeMsg(&mb)
					}
				}
				if tbl == "rolerename" {
					var rr uproto.RoleRenameInfo
					if decodeMsg(raw, &rr) == nil {
						rr.Roleid = p.NewRoleID
						rr.Rolename = rb.Name
						raw = encodeMsg(&rr)
					}
				}
				if err := tx.Put(tbl, newKey, raw); err != nil {
					return err
				}
			}

			// Update target account
			accKey := uproto.KeyOctets([]byte(p.DstAccountID))
			var acc uproto.Account
			if aRaw, ok, _ := tx.Get("account", accKey); ok {
				if err := decodeMsg(aRaw, &acc); err != nil {
					return err
				}
			} else {
				acc.CreateTime = now
			}
			hasRole := false
			for _, r := range acc.Rolelist {
				if r == p.NewRoleID {
					hasRole = true
					break
				}
			}
			if !hasRole {
				acc.Rolelist = append(acc.Rolelist, p.NewRoleID)
			}
			if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
				return err
			}
			_ = tx.UpsertAccountIndex(store.AccountIndexRow{
				AccountID: p.DstAccountID,
				RoleCount: len(acc.Rolelist),
				CashAdd:   acc.CashAdd,
				CashUsed:  acc.CashUsed,
				CentsAdd:  int32(acc.CentsAdd),
				AddSerial: acc.AddSerial,
				Status:    int64(acc.Status),
				LoginTime: acc.LoginTime,
			})
			_ = tx.UpsertRoleIndex(store.RoleIndexRow{
				RoleID:        rb.Id,
				AccountID:     p.DstAccountID,
				Name:          p.NewName,
				Gender:        int8(rb.Gender),
				Status:        int8(rb.Status),
				Level:         int32(rd.Level),
				Prof:          int32(rd.Prof),
				LeagueID:      rb.LeagueId,
				CreateTime:    rb.CreateTime,
				LastLoginTime: rb.LastLoginTime,
				DeleteTime:    rb.DeleteTime,
			})
			if p.NewRoleID > maxWrittenID {
				maxWrittenID = p.NewRoleID
			}
		}

		// Keep base[0] sentinel ahead of any newly placed IDs
		if maxWrittenID > sentinelID {
			var sb uproto.RoleBase
			sb.Const0 = 1
			if sRaw, ok, _ := tx.Get("base", uproto.KeyI64(0)); ok {
				_ = decodeMsg(sRaw, &sb)
			}
			if maxWrittenID > sb.Id {
				sb.Id = maxWrittenID
				if err := tx.Put("base", uproto.KeyI64(0), encodeMsg(&sb)); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("write target db: %w", err)
	}

	// Optional move semantics: remove from source DB
	if opts.DeleteFromSource {
		if err := srcSt.WriteTx(func(tx *store.Tx) error {
			for i := range items {
				p := items[i].plan
				rKey := uproto.KeyI64(p.OldRoleID)
				if len(items[i].base.Name) > 0 {
					_ = tx.Delete("rolename", uproto.KeyOctets(items[i].base.Name))
				}
				for _, tbl := range roleScopedTables {
					_ = tx.Delete(tbl, rKey)
				}
				accKey := uproto.KeyOctets([]byte(p.SrcAccountID))
				if aRaw, ok, _ := tx.Get("account", accKey); ok {
					var acc uproto.Account
					if decodeMsg(aRaw, &acc) == nil {
						kept := acc.Rolelist[:0]
						for _, r := range acc.Rolelist {
							if r != p.OldRoleID {
								kept = append(kept, r)
							}
						}
						acc.Rolelist = kept
						_ = tx.Put("account", accKey, encodeMsg(&acc))
						_ = tx.UpsertAccountIndex(store.AccountIndexRow{
							AccountID: p.SrcAccountID,
							RoleCount: len(acc.Rolelist),
							CashAdd:   acc.CashAdd,
							CashUsed:  acc.CashUsed,
							CentsAdd:  int32(acc.CentsAdd),
							AddSerial: acc.AddSerial,
							Status:    int64(acc.Status),
							LoginTime: acc.LoginTime,
						})
					}
				}
			}
			_, _ = RebuildIndexesTx(tx)
			return nil
		}); err != nil {
			return nil, fmt.Errorf("cleanup source db: %w", err)
		}
	}

	rep.Success = true
	return rep, nil
}
