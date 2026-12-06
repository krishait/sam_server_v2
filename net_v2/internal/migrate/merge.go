package migrate

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

type MergeOptions struct {
	PrimaryDBPath         string   `json:"primary_db_path"`
	SecondaryDBPaths      []string `json:"secondary_db_paths"`
	SecondaryTags         []string `json:"secondary_tags"`
	OutputDBPath          string   `json:"output_db_path"`
	NameConflictPolicy    string   `json:"name_conflict_policy"`    // "suffix" (default) | "keep_higher_level"
	AccountOverflowPolicy string   `json:"account_overflow_policy"` // "keep_top_8" (default) | "keep_all"
	ResetWorldTables      []string `json:"reset_world_tables"`
	KeepPrimaryCommonData bool     `json:"keep_primary_commondata"`
	DryRun                bool     `json:"dry_run"`

	// Optional open store for primary DB when already opened by live server.
	PrimaryStore *store.Store `json:"-"`
}

var DefaultResetWorldTables = []string{
	"house",
	"homeinstance",
	"auction",
	"intimetop",
	"tower",
	"camp",
	"centralcamp",
	"redpacket",
	"activitymirror",
}

type MergeSummary struct {
	TotalAccounts     int      `json:"total_accounts"`
	MergedAccounts    int      `json:"merged_accounts"`
	OverflowAccounts  int      `json:"overflow_accounts"`
	TotalRoles        int      `json:"total_roles"`
	RemappedRoleIDs   int      `json:"remapped_role_ids"`
	RenamedRoles      int      `json:"renamed_roles"`
	TotalLeagues      int      `json:"total_leagues"`
	RemappedLeagueIDs int      `json:"remapped_league_ids"`
	RenamedLeagues    int      `json:"renamed_leagues"`
	ResetTables       []string `json:"reset_tables"`
}

type RoleRenameRecord struct {
	ServerTag string `json:"server_tag"`
	OldRoleID int64  `json:"old_role_id"`
	NewRoleID int64  `json:"new_role_id"`
	OldName   string `json:"old_name"`
	NewName   string `json:"new_name"`
}

type LeagueRenameRecord struct {
	ServerTag   string `json:"server_tag"`
	OldLeagueID int64  `json:"old_league_id"`
	NewLeagueID int64  `json:"new_league_id"`
	OldName     string `json:"old_name"`
	NewName     string `json:"new_name"`
}

type AccountOverflowRecord struct {
	AccountID    string  `json:"account_id"`
	TotalRoles   int     `json:"total_roles"`
	KeptRoles    []int64 `json:"kept_roles"`
	DroppedRoles []int64 `json:"dropped_roles"`
}

type MergeReport struct {
	DryRun           bool                    `json:"dry_run"`
	PrimaryDBPath    string                  `json:"primary_db_path"`
	SecondaryDBPaths []string                `json:"secondary_db_paths"`
	OutputDBPath     string                  `json:"output_db_path"`
	Summary          MergeSummary            `json:"summary"`
	RoleRenames      []RoleRenameRecord      `json:"role_renames,omitempty"`
	LeagueRenames    []LeagueRenameRecord    `json:"league_renames,omitempty"`
	AccountOverflows []AccountOverflowRecord `json:"account_overflows,omitempty"`
	Warnings         []string                `json:"warnings,omitempty"`
	Success          bool                    `json:"success"`
}

type roleMeta struct {
	serverIdx  int
	tag        string
	oldID      int64
	newID      int64
	oldName    string
	newName    string
	level      uint8
	lastLogin  int32
	status     uint8
	inRolename bool
	accountID  string
}

type leagueMeta struct {
	serverIdx  int
	tag        string
	oldID      int64
	newID      int64
	oldName    string
	newName    string
	inNameTbl  bool
}

// PlanOrExecuteMerge plans or performs a non-destructive multi-server merge into OutputDBPath.
func PlanOrExecuteMerge(opts MergeOptions) (*MergeReport, error) {
	if opts.PrimaryDBPath == "" && opts.PrimaryStore == nil {
		return nil, fmt.Errorf("primary_db_path is required")
	}
	if len(opts.SecondaryDBPaths) == 0 {
		return nil, fmt.Errorf("at least one secondary db path is required")
	}
	if !opts.DryRun && opts.OutputDBPath == "" {
		return nil, fmt.Errorf("output_db_path is required when dry_run=false")
	}
	if opts.NameConflictPolicy == "" {
		opts.NameConflictPolicy = "suffix"
	}
	if opts.AccountOverflowPolicy == "" {
		opts.AccountOverflowPolicy = "keep_top_8"
	}
	if len(opts.ResetWorldTables) == 0 {
		opts.ResetWorldTables = append([]string(nil), DefaultResetWorldTables...)
	}

	resetSet := make(map[string]bool, len(opts.ResetWorldTables))
	for _, t := range opts.ResetWorldTables {
		resetSet[t] = true
	}

	rep := &MergeReport{
		DryRun:           opts.DryRun,
		PrimaryDBPath:    opts.PrimaryDBPath,
		SecondaryDBPaths: opts.SecondaryDBPaths,
		OutputDBPath:     opts.OutputDBPath,
		Summary:          MergeSummary{ResetTables: opts.ResetWorldTables},
	}

	// Open all input DBs (never mutating any source DB).
	type srcDB struct {
		path  string
		tag   string
		st    *store.Store
		close bool
	}
	var sources []srcDB
	cleanup := func() {
		for _, s := range sources {
			if s.close && s.st != nil {
				_ = s.st.Close()
			}
		}
	}
	defer cleanup()

	pSt, pClose, err := openOrReuseStore(opts.PrimaryDBPath, opts.PrimaryStore)
	if err != nil {
		return nil, fmt.Errorf("open primary db: %w", err)
	}
	sources = append(sources, srcDB{path: opts.PrimaryDBPath, tag: "S1", st: pSt, close: pClose})

	for i, sp := range opts.SecondaryDBPaths {
		tag := fmt.Sprintf("_S%d", i+2)
		if i < len(opts.SecondaryTags) && strings.TrimSpace(opts.SecondaryTags[i]) != "" {
			tag = strings.TrimSpace(opts.SecondaryTags[i])
			if !strings.HasPrefix(tag, "_") {
				tag = "_" + tag
			}
		}
		st, err := store.Open(sp)
		if err != nil {
			return nil, fmt.Errorf("open secondary db %q: %w", sp, err)
		}
		sources = append(sources, srcDB{path: sp, tag: tag, st: st, close: true})
	}

	// Pass 1: Read role & league metadata across all source DBs to compute deterministic ID + name mappings.
	usedRoleIDs := make(map[int64]bool)
	usedLeagueIDs := make(map[int64]bool)
	var maxRoleID, maxLeagueID int64

	perServerRoles := make([]map[int64]*roleMeta, len(sources))
	perServerLeagues := make([]map[int64]*leagueMeta, len(sources))
	allRoles := make([]*roleMeta, 0, 256)
	allLeagues := make([]*leagueMeta, 0, 64)
	accRolesMap := make(map[string][]*roleMeta)
	accSeenCount := make(map[string]int)

	for sIdx, src := range sources {
		perServerRoles[sIdx] = make(map[int64]*roleMeta)
		perServerLeagues[sIdx] = make(map[int64]*leagueMeta)
		if err := src.st.ReadTx(func(tx *store.Tx) error {
			// Scan accounts to detect overlapping account keys
			if err := tx.Walk("account", func(k, _ []byte) error {
				r := gnet.NewReader(k)
				aid := string(r.Octets())
				if r.Err() == nil && aid != "" {
					accSeenCount[aid]++
				}
				return nil
			}); err != nil {
				return err
			}

			// Scan roles
			if err := tx.Walk("base", func(k, v []byte) error {
				if len(k) != 8 {
					return nil
				}
				rid := int64(binary.BigEndian.Uint64(k))
				if rid <= 0 || rid < 0x10000 {
					return nil
				}
				var rb uproto.RoleBase
				if decodeMsg(v, &rb) != nil {
					return nil
				}
				var rd uproto.RoleDetail
				if dRaw, ok, _ := tx.Get("detail", k); ok {
					_ = decodeMsg(dRaw, &rd)
				}
				if rid > maxRoleID {
					maxRoleID = rid
				}
				hasName := false
				if len(rb.Name) > 0 && rb.Status != uproto.BaseStatusDeleted {
					if _, okRN, _ := tx.Get("rolename", uproto.KeyOctets(rb.Name)); okRN {
						hasName = true
					}
				}
				rm := &roleMeta{
					serverIdx:  sIdx,
					tag:        src.tag,
					oldID:      rid,
					newID:      rid,
					oldName:    uproto.DecodeUTF16LE(rb.Name),
					level:      rd.Level,
					lastLogin:  rb.LastLoginTime,
					status:     rb.Status,
					inRolename: hasName,
					accountID:  string(rb.Accountid),
				}
				rm.newName = rm.oldName
				perServerRoles[sIdx][rid] = rm
				allRoles = append(allRoles, rm)
				if rm.accountID != "" {
					accRolesMap[rm.accountID] = append(accRolesMap[rm.accountID], rm)
				}
				return nil
			}); err != nil {
				return err
			}

			// Scan leagues
			return tx.Walk("league", func(k, v []byte) error {
				if len(k) != 8 {
					return nil
				}
				lid := int64(binary.BigEndian.Uint64(k))
				if lid <= 0 || lid < 0x10000 {
					return nil
				}
				var li uproto.LeagueInfo
				if decodeMsg(v, &li) != nil {
					return nil
				}
				if lid > maxLeagueID {
					maxLeagueID = lid
				}
				hasLName := false
				if len(li.LeagueName) > 0 {
					if _, okLN, _ := tx.Get("leaguename", uproto.KeyOctets(li.LeagueName)); okLN {
						hasLName = true
					}
				}
				lm := &leagueMeta{
					serverIdx: sIdx,
					tag:       src.tag,
					oldID:     lid,
					newID:     lid,
					oldName:   uproto.DecodeUTF16LE(li.LeagueName),
					inNameTbl: hasLName,
				}
				lm.newName = lm.oldName
				perServerLeagues[sIdx][lid] = lm
				allLeagues = append(allLeagues, lm)
				return nil
			})
		}); err != nil {
			return nil, fmt.Errorf("scan source %d: %w", sIdx, err)
		}
	}

	// Resolve ID collisions (server 0 gets priority on IDs)
	nextFreeRole := maxRoleID
	for _, rm := range allRoles {
		if !usedRoleIDs[rm.oldID] {
			usedRoleIDs[rm.oldID] = true
			rm.newID = rm.oldID
			continue
		}
		for {
			nextFreeRole += 0x10000
			if !usedRoleIDs[nextFreeRole] {
				rm.newID = nextFreeRole
				usedRoleIDs[nextFreeRole] = true
				rep.Summary.RemappedRoleIDs++
				break
			}
		}
	}

	nextFreeLeague := maxLeagueID
	for _, lm := range allLeagues {
		if !usedLeagueIDs[lm.oldID] {
			usedLeagueIDs[lm.oldID] = true
			lm.newID = lm.oldID
			continue
		}
		for {
			nextFreeLeague += 0x10000
			if !usedLeagueIDs[nextFreeLeague] {
				lm.newID = nextFreeLeague
				usedLeagueIDs[nextFreeLeague] = true
				rep.Summary.RemappedLeagueIDs++
				break
			}
		}
	}

	// Resolve name collisions (exact UTF-16LE match matching GNET rolename table; Primary server keeps its names on suffix mode)
	usedRoleNames := make(map[string]bool)
	for _, rm := range allRoles {
		if rm.serverIdx == 0 && rm.inRolename && rm.oldName != "" {
			usedRoleNames[rm.oldName] = true
			rm.newName = rm.oldName
		}
	}
	if opts.NameConflictPolicy == "keep_higher_level" {
		// Check cross-server active name collisions
		usedRoleNames = make(map[string]bool)
		byName := make(map[string][]*roleMeta)
		for _, rm := range allRoles {
			if rm.inRolename && rm.oldName != "" {
				byName[rm.oldName] = append(byName[rm.oldName], rm)
			}
		}
		for _, grp := range byName {
			sort.SliceStable(grp, func(i, j int) bool {
				if grp[i].level != grp[j].level {
					return grp[i].level > grp[j].level
				}
				if grp[i].serverIdx != grp[j].serverIdx {
					return grp[i].serverIdx < grp[j].serverIdx
				}
				return grp[i].lastLogin > grp[j].lastLogin
			})
			for idx, rm := range grp {
				if idx == 0 && !usedRoleNames[rm.oldName] {
					usedRoleNames[rm.oldName] = true
					rm.newName = rm.oldName
					continue
				}
				cand := rm.oldName + rm.tag
				for k := 2; usedRoleNames[cand]; k++ {
					cand = fmt.Sprintf("%s%s%d", rm.oldName, rm.tag, k)
				}
				rm.newName = cand
				usedRoleNames[cand] = true
			}
		}
	} else {
		for _, rm := range allRoles {
			if rm.serverIdx == 0 || !rm.inRolename || rm.oldName == "" {
				continue
			}
			if !usedRoleNames[rm.oldName] {
				usedRoleNames[rm.oldName] = true
				rm.newName = rm.oldName
				continue
			}
			cand := rm.oldName + rm.tag
			for k := 2; usedRoleNames[cand]; k++ {
				cand = fmt.Sprintf("%s%s%d", rm.oldName, rm.tag, k)
			}
			rm.newName = cand
			usedRoleNames[cand] = true
		}
	}
	for _, rm := range allRoles {
		if rm.newName != rm.oldName || rm.newID != rm.oldID {
			if rm.newName != rm.oldName {
				rep.Summary.RenamedRoles++
			}
			rep.RoleRenames = append(rep.RoleRenames, RoleRenameRecord{
				ServerTag: rm.tag,
				OldRoleID: rm.oldID,
				NewRoleID: rm.newID,
				OldName:   rm.oldName,
				NewName:   rm.newName,
			})
		}
	}

	usedLeagueNames := make(map[string]bool)
	for _, lm := range allLeagues {
		if lm.serverIdx == 0 && lm.inNameTbl && lm.oldName != "" {
			usedLeagueNames[lm.oldName] = true
			lm.newName = lm.oldName
		}
	}
	for _, lm := range allLeagues {
		if lm.serverIdx == 0 || !lm.inNameTbl || lm.oldName == "" {
			continue
		}
		if !usedLeagueNames[lm.oldName] {
			usedLeagueNames[lm.oldName] = true
			lm.newName = lm.oldName
			continue
		}
		cand := lm.oldName + lm.tag
		for k := 2; usedLeagueNames[cand]; k++ {
			cand = fmt.Sprintf("%s%s%d", lm.oldName, lm.tag, k)
		}
		lm.newName = cand
		usedLeagueNames[cand] = true
	}
	for _, lm := range allLeagues {
		if lm.newName != lm.oldName || lm.newID != lm.oldID {
			if lm.newName != lm.oldName {
				rep.Summary.RenamedLeagues++
			}
			rep.LeagueRenames = append(rep.LeagueRenames, LeagueRenameRecord{
				ServerTag:   lm.tag,
				OldLeagueID: lm.oldID,
				NewLeagueID: lm.newID,
				OldName:     lm.oldName,
				NewName:     lm.newName,
			})
		}
	}

	rep.Summary.TotalAccounts = len(accSeenCount)
	for _, cnt := range accSeenCount {
		if cnt > 1 {
			rep.Summary.MergedAccounts++
		}
	}
	rep.Summary.TotalRoles = len(allRoles)
	rep.Summary.TotalLeagues = len(allLeagues)

	// Predict account > 8 role overflows
	droppedSet := make(map[int64]bool)
	for aid, rms := range accRolesMap {
		if len(rms) > 8 && opts.AccountOverflowPolicy == "keep_top_8" {
			rep.Summary.OverflowAccounts++
			cp := append([]*roleMeta(nil), rms...)
			sort.SliceStable(cp, func(i, j int) bool {
				if cp[i].level != cp[j].level {
					return cp[i].level > cp[j].level
				}
				return cp[i].lastLogin > cp[j].lastLogin
			})
			ov := AccountOverflowRecord{AccountID: aid, TotalRoles: len(cp)}
			for idx, rm := range cp {
				if idx < 8 {
					ov.KeptRoles = append(ov.KeptRoles, rm.newID)
				} else {
					ov.DroppedRoles = append(ov.DroppedRoles, rm.newID)
					droppedSet[rm.newID] = true
				}
			}
			rep.AccountOverflows = append(rep.AccountOverflows, ov)
		}
	}

	if opts.DryRun {
		rep.Success = true
		return rep, nil
	}

	// Build clean output SQLite DB
	_ = os.Remove(opts.OutputDBPath)
	_ = os.Remove(opts.OutputDBPath + "-wal")
	_ = os.Remove(opts.OutputDBPath + "-shm")
	if err := os.MkdirAll(filepath.Dir(opts.OutputDBPath), 0o755); err != nil {
		return nil, err
	}
	outSt, err := store.Open(opts.OutputDBPath)
	if err != nil {
		return nil, fmt.Errorf("create output db: %w", err)
	}
	defer outSt.Close()

	// Helper lookups per source DB
	mapRoleID := func(sIdx int, oldID int64) int64 {
		if oldID == 0 {
			return 0
		}
		if rm, ok := perServerRoles[sIdx][oldID]; ok {
			return rm.newID
		}
		return oldID
	}
	mapRoleName := func(sIdx int, oldID int64, orig []byte) []byte {
		if rm, ok := perServerRoles[sIdx][oldID]; ok && rm.newName != rm.oldName {
			return uproto.EncodeUTF16LE(rm.newName)
		}
		return orig
	}
	mapLeagueID := func(sIdx int, oldID int64) int64 {
		if oldID == 0 {
			return 0
		}
		if lm, ok := perServerLeagues[sIdx][oldID]; ok {
			return lm.newID
		}
		return oldID
	}

	err = outSt.WriteTx(func(wtx *store.Tx) error {
		mergedAccounts := make(map[string]*uproto.Account)
		accRoleLevels := make(map[int64]roleMeta)

		for sIdx, src := range sources {
			err := src.st.ReadTx(func(rtx *store.Tx) error {
				// 1. Copy Primary-only metadata / template roles / non-reset global tables
				if sIdx == 0 {
					for _, tbl := range []string{"localid", "commondata"} {
						if tbl == "commondata" && !opts.KeepPrimaryCommonData {
							continue
						}
						_ = rtx.Walk(tbl, func(k, v []byte) error {
							return wtx.Put(tbl, k, v)
						})
					}
					// Copy non-reset world tables from Primary
					for _, tbl := range []string{"house", "homeinstance", "auction", "intimetop", "tower", "camp", "centralcamp", "redpacket", "activitymirror", "mailwholeserver"} {
						if resetSet[tbl] {
							continue
						}
						_ = rtx.Walk(tbl, func(k, v []byte) error {
							return wtx.Put(tbl, k, v)
						})
					}
					// Copy template roles (rid < 0x10000) from Primary
					for _, tbl := range []string{"base", "detail", "bag", "task"} {
						_ = rtx.Walk(tbl, func(k, v []byte) error {
							if len(k) == 8 {
								rid := int64(binary.BigEndian.Uint64(k))
								if rid > 0 && rid < 0x10000 {
									return wtx.Put(tbl, k, v)
								}
							}
							return nil
						})
					}
				}

				// 2. Accounts (merge overlapping account IDs)
				if err := rtx.Walk("account", func(k, v []byte) error {
					r := gnet.NewReader(k)
					aid := string(r.Octets())
					if r.Err() != nil || aid == "" {
						return nil
					}
					var acc uproto.Account
					if decodeMsg(v, &acc) != nil {
						return nil
					}
					for i, oldR := range acc.Rolelist {
						acc.Rolelist[i] = mapRoleID(sIdx, oldR)
					}
					if prev, exists := mergedAccounts[aid]; exists {
						prev.CentsAdd += acc.CentsAdd
						prev.CashAdd += acc.CashAdd
						prev.CashBuy += acc.CashBuy
						prev.CashSell += acc.CashSell
						prev.CashMisc += acc.CashMisc
						prev.CashUsed += acc.CashUsed
						if acc.AddSerial > prev.AddSerial {
							prev.AddSerial = acc.AddSerial
						}
						if acc.CashSerial > prev.CashSerial {
							prev.CashSerial = acc.CashSerial
						}
						if acc.LoginTime > prev.LoginTime {
							prev.LoginTime = acc.LoginTime
						}
						prev.Rolelist = append(prev.Rolelist, acc.Rolelist...)
						prev.ChargeAward = append(prev.ChargeAward, acc.ChargeAward...)
					} else {
						cp := acc
						mergedAccounts[aid] = &cp
					}
					return nil
				}); err != nil {
					return err
				}

				// 3. Roles: base & rolename
				if err := rtx.Walk("base", func(k, v []byte) error {
					if len(k) != 8 {
						return nil
					}
					oldID := int64(binary.BigEndian.Uint64(k))
					if oldID <= 0 || oldID < 0x10000 {
						return nil
					}
					var rb uproto.RoleBase
					if decodeMsg(v, &rb) != nil {
						return nil
					}
					newID := mapRoleID(sIdx, oldID)
					rm := perServerRoles[sIdx][oldID]
					if rm != nil {
						rb.Name = uproto.EncodeUTF16LE(rm.newName)
						accRoleLevels[newID] = *rm
					}
					rb.Const0 = 1
					rb.Id = newID
					rb.LeagueId = mapLeagueID(sIdx, rb.LeagueId)
					rb.SpouseId = mapRoleID(sIdx, rb.SpouseId)
					rb.MarryId = mapRoleID(sIdx, rb.MarryId)
					if err := wtx.Put("base", uproto.KeyI64(newID), encodeMsg(&rb)); err != nil {
						return err
					}
					if len(rb.Name) > 0 && !droppedSet[newID] && (rm == nil || rm.inRolename) {
						_ = wtx.Put("rolename", uproto.KeyOctets(rb.Name), uproto.KeyI64(newID))
					}
					return nil
				}); err != nil {
					return err
				}

				// 4. detail
				_ = rtx.Walk("detail", func(k, v []byte) error {
					if len(k) != 8 {
						return nil
					}
					oldID := int64(binary.BigEndian.Uint64(k))
					if oldID <= 0 || oldID < 0x10000 {
						return nil
					}
					var rd uproto.RoleDetail
					if decodeMsg(v, &rd) != nil {
						return nil
					}
					newID := mapRoleID(sIdx, oldID)
					rd.Const0 = 1
					rd.Id = newID
					return wtx.Put("detail", uproto.KeyI64(newID), encodeMsg(&rd))
				})

				// 5. Direct role-keyed tables without inner ID fields
				for _, tbl := range []string{"bag", "task", "auctionrelation", "roleforbid"} {
					_ = rtx.Walk(tbl, func(k, v []byte) error {
						if len(k) != 8 {
							return nil
						}
						oldID := int64(binary.BigEndian.Uint64(k))
						if oldID <= 0 || oldID < 0x10000 {
							return nil
						}
						return wtx.Put(tbl, uproto.KeyI64(mapRoleID(sIdx, oldID)), v)
					})
				}

				// 6. friends
				_ = rtx.Walk("friends", func(k, v []byte) error {
					if len(k) != 8 {
						return nil
					}
					oldID := int64(binary.BigEndian.Uint64(k))
					if oldID <= 0 || oldID < 0x10000 {
						return nil
					}
					var fl uproto.FriendList
					if decodeMsg(v, &fl) != nil {
						return nil
					}
					for i := range fl.Friends {
						orig := fl.Friends[i].Roleid
						fl.Friends[i].Roleid = mapRoleID(sIdx, orig)
						fl.Friends[i].Name = mapRoleName(sIdx, orig, fl.Friends[i].Name)
					}
					for i := range fl.Blacklist {
						orig := fl.Blacklist[i].Roleid
						fl.Blacklist[i].Roleid = mapRoleID(sIdx, orig)
						fl.Blacklist[i].Name = mapRoleName(sIdx, orig, fl.Blacklist[i].Name)
					}
					for i := range fl.Enemylist {
						orig := fl.Enemylist[i].Roleid
						fl.Enemylist[i].Roleid = mapRoleID(sIdx, orig)
						fl.Enemylist[i].Name = mapRoleName(sIdx, orig, fl.Enemylist[i].Name)
					}
					for i := range fl.Tempfriends {
						orig := fl.Tempfriends[i].Roleid
						fl.Tempfriends[i].Roleid = mapRoleID(sIdx, orig)
						fl.Tempfriends[i].Name = mapRoleName(sIdx, orig, fl.Tempfriends[i].Name)
					}
					return wtx.Put("friends", uproto.KeyI64(mapRoleID(sIdx, oldID)), encodeMsg(&fl))
				})

				// 7. mailbox
				_ = rtx.Walk("mailbox", func(k, v []byte) error {
					if len(k) != 8 {
						return nil
					}
					oldID := int64(binary.BigEndian.Uint64(k))
					if oldID <= 0 || oldID < 0x10000 {
						return nil
					}
					var mb uproto.MailBox
					if decodeMsg(v, &mb) != nil {
						return nil
					}
					newID := mapRoleID(sIdx, oldID)
					for i := range mb.Mails {
						origS := mb.Mails[i].Header.Sender
						mb.Mails[i].Header.Receiver = newID
						if origS > 0 {
							mb.Mails[i].Header.Sender = mapRoleID(sIdx, origS)
							mb.Mails[i].Header.SenderName = mapRoleName(sIdx, origS, mb.Mails[i].Header.SenderName)
						}
					}
					for i := range mb.SysMails {
						mb.SysMails[i].Header.Receiver = newID
					}
					return wtx.Put("mailbox", uproto.KeyI64(newID), encodeMsg(&mb))
				})

				// 8. messageboard
				_ = rtx.Walk("messageboard", func(k, v []byte) error {
					if len(k) != 8 {
						return nil
					}
					oldID := int64(binary.BigEndian.Uint64(k))
					if oldID <= 0 {
						return nil
					}
					var mb uproto.MessageBoard
					if decodeMsg(v, &mb) != nil {
						return nil
					}
					for i := range mb.Messagequeues {
						mb.Messagequeues[i].Roleid = mapRoleID(sIdx, mb.Messagequeues[i].Roleid)
						for j := range mb.Messagequeues[i].Messages {
							mb.Messagequeues[i].Messages[j].Roleid = mapRoleID(sIdx, mb.Messagequeues[i].Messages[j].Roleid)
						}
					}
					return wtx.Put("messageboard", uproto.KeyI64(mapRoleID(sIdx, oldID)), encodeMsg(&mb))
				})

				// 9. rolerename & roledel
				_ = rtx.Walk("rolerename", func(k, v []byte) error {
					if len(k) != 8 {
						return nil
					}
					oldID := int64(binary.BigEndian.Uint64(k))
					var rr uproto.RoleRenameInfo
					if decodeMsg(v, &rr) != nil {
						return nil
					}
					newID := mapRoleID(sIdx, oldID)
					rr.Roleid = newID
					rr.Rolename = mapRoleName(sIdx, oldID, rr.Rolename)
					return wtx.Put("rolerename", uproto.KeyI64(newID), encodeMsg(&rr))
				})
				_ = rtx.Walk("roledel", func(k, v []byte) error {
					if len(k) != 8 {
						return nil
					}
					oldID := int64(binary.BigEndian.Uint64(k))
					var rd uproto.RoleDelInfo
					if decodeMsg(v, &rd) != nil {
						return nil
					}
					newID := mapRoleID(sIdx, oldID)
					rd.Roleid = newID
					return wtx.Put("roledel", uproto.KeyI64(newID), encodeMsg(&rd))
				})

				// 10. spread
				_ = rtx.Walk("spread", func(k, v []byte) error {
					if len(k) != 8 {
						return nil
					}
					oldID := int64(binary.BigEndian.Uint64(k))
					var sp uproto.Spread
					if decodeMsg(v, &sp) != nil {
						return nil
					}
					sp.Leader.Roleid = mapRoleID(sIdx, sp.Leader.Roleid)
					sp.Leader.Name = mapRoleName(sIdx, oldID, sp.Leader.Name)
					for i := range sp.Followers {
						fOrig := sp.Followers[i].Roleid
						sp.Followers[i].Roleid = mapRoleID(sIdx, fOrig)
						sp.Followers[i].Name = mapRoleName(sIdx, fOrig, sp.Followers[i].Name)
					}
					return wtx.Put("spread", uproto.KeyI64(mapRoleID(sIdx, oldID)), encodeMsg(&sp))
				})

				// 11. couple
				_ = rtx.Walk("couple", func(k, v []byte) error {
					if len(k) != 8 {
						return nil
					}
					oldMID := int64(binary.BigEndian.Uint64(k))
					var cm uproto.CoupleMember
					if decodeMsg(v, &cm) != nil {
						return nil
					}
					newMID := mapRoleID(sIdx, oldMID)
					cm.MarryId = newMID
					origH, origW := cm.Husband, cm.Wife
					cm.Husband = mapRoleID(sIdx, origH)
					cm.Wife = mapRoleID(sIdx, origW)
					cm.HusbandName = mapRoleName(sIdx, origH, cm.HusbandName)
					cm.WifeName = mapRoleName(sIdx, origW, cm.WifeName)
					cm.RemoveEngSponser = mapRoleID(sIdx, cm.RemoveEngSponser)
					cm.DivorceSponser = mapRoleID(sIdx, cm.DivorceSponser)
					return wtx.Put("couple", uproto.KeyI64(newMID), encodeMsg(&cm))
				})

				// 12. league & leaguename
				return rtx.Walk("league", func(k, v []byte) error {
					if len(k) != 8 {
						return nil
					}
					oldLID := int64(binary.BigEndian.Uint64(k))
					if oldLID <= 0 || oldLID < 0x10000 {
						return nil
					}
					var li uproto.LeagueInfo
					if decodeMsg(v, &li) != nil {
						return nil
					}
					lm := perServerLeagues[sIdx][oldLID]
					newLID := mapLeagueID(sIdx, oldLID)
					li.LeagueId = newLID
					if lm != nil {
						li.LeagueName = uproto.EncodeUTF16LE(lm.newName)
					}
					li.ChairmanId = mapRoleID(sIdx, li.ChairmanId)
					for i := range li.Members {
						orig := li.Members[i].Roleid
						li.Members[i].Roleid = mapRoleID(sIdx, orig)
						li.Members[i].Name = mapRoleName(sIdx, orig, li.Members[i].Name)
					}
					for i := range li.Applys {
						orig := li.Applys[i].Roleid
						li.Applys[i].Roleid = mapRoleID(sIdx, orig)
						li.Applys[i].Name = mapRoleName(sIdx, orig, li.Applys[i].Name)
					}
					for i := range li.Messages {
						origR := li.Messages[i].Roleid
						origA := li.Messages[i].AffectId
						li.Messages[i].Roleid = mapRoleID(sIdx, origR)
						li.Messages[i].RoleName = mapRoleName(sIdx, origR, li.Messages[i].RoleName)
						li.Messages[i].AffectId = mapRoleID(sIdx, origA)
						li.Messages[i].AffectName = mapRoleName(sIdx, origA, li.Messages[i].AffectName)
					}
					for i := range li.ImpeachInfos {
						li.ImpeachInfos[i].Roleid = mapRoleID(sIdx, li.ImpeachInfos[i].Roleid)
					}
					if err := wtx.Put("league", uproto.KeyI64(newLID), encodeMsg(&li)); err != nil {
						return err
					}
					if len(li.LeagueName) > 0 {
						_ = wtx.Put("leaguename", uproto.KeyOctets(li.LeagueName), uproto.KeyI64(newLID))
					}
					return nil
				})
			})
			if err != nil {
				return fmt.Errorf("merge read source %d: %w", sIdx, err)
			}
		}

		// Write merged accounts (dedup + overflow policy)
		for aid, acc := range mergedAccounts {
			seen := make(map[int64]bool, len(acc.Rolelist))
			dedup := make([]int64, 0, len(acc.Rolelist))
			for _, r := range acc.Rolelist {
				if r > 0 && !seen[r] {
					seen[r] = true
					dedup = append(dedup, r)
				}
			}
			if len(dedup) > 8 && opts.AccountOverflowPolicy == "keep_top_8" {
				sort.SliceStable(dedup, func(i, j int) bool {
					mi := accRoleLevels[dedup[i]]
					mj := accRoleLevels[dedup[j]]
					if mi.level != mj.level {
						return mi.level > mj.level
					}
					return mi.lastLogin > mj.lastLogin
				})
				dedup = dedup[:8]
			}
			acc.Rolelist = dedup
			if err := wtx.Put("account", uproto.KeyOctets([]byte(aid)), encodeMsg(acc)); err != nil {
				return err
			}
		}

		// Write base[0] and league[0] sentinels >= max merged IDs
		var maxWrittenRole, maxWrittenLeague int64
		for _, rm := range allRoles {
			if rm.newID > maxWrittenRole {
				maxWrittenRole = rm.newID
			}
		}
		for _, lm := range allLeagues {
			if lm.newID > maxWrittenLeague {
				maxWrittenLeague = lm.newID
			}
		}
		if maxWrittenRole > 0 {
			_ = wtx.Put("base", uproto.KeyI64(0), encodeMsg(&uproto.RoleBase{Const0: 1, Id: maxWrittenRole}))
		}
		if maxWrittenLeague > 0 {
			_ = wtx.Put("league", uproto.KeyI64(0), encodeMsg(&uproto.LeagueInfo{LeagueId: maxWrittenLeague}))
		}

		_, err := RebuildIndexesTx(wtx)
		return err
	})
	if err != nil {
		return nil, err
	}

	rep.Success = true
	return rep, nil
}
