// Package store provides the SQLite WAL storage layer for all 31 SAM game DB tables
// plus projected search/admin indexes and online backups.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// AllTables lists the 31 canonical tables configured in [DBEnv] tables.
var AllTables = []string{
	"localid",
	"account",
	"base",
	"detail",
	"bag",
	"mailbox",
	"task",
	"rolename",
	"waitdel",
	"friends",
	"messageboard",
	"intimetop",
	"auction",
	"league",
	"leaguename",
	"rolerename",
	"roledel",
	"commondata",
	"spread",
	"accountforbid",
	"roleforbid",
	"auctionrelation",
	"couple",
	"camp",
	"house",
	"homeinstance",
	"mailwholeserver",
	"centralcamp",
	"tower",
	"activitymirror",
	"redpacket",
}

var validTableSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(AllTables))
	for _, t := range AllTables {
		m[t] = struct{}{}
	}
	return m
}()

func IsValidTable(name string) bool {
	_, ok := validTableSet[name]
	return ok
}

type Store struct {
	db      *sql.DB
	path    string
	writeMu sync.Mutex
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// Single pool connection for SQLite avoids cross-connection WAL lock contention while allowing concurrent readers via ReadTx if needed.
	// Using SetMaxOpenConns(4) works well with WAL + writeMu serializing write transactions.
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)

	pragmas := []string{
		`PRAGMA journal_mode=WAL;`,
		`PRAGMA synchronous=NORMAL;`,
		`PRAGMA busy_timeout=5000;`,
		`PRAGMA cache_size=-65536;`,
		`PRAGMA temp_store=MEMORY;`,
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("%s: %w", p, err)
		}
	}

	s := &Store{db: db, path: path}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) initSchema() error {
	stmts := make([]string, 0, len(AllTables)+8)
	for _, tbl := range AllTables {
		stmts = append(stmts, fmt.Sprintf(
			`CREATE TABLE IF NOT EXISTS t_%s (k BLOB PRIMARY KEY, v BLOB NOT NULL, updated_at INTEGER NOT NULL) WITHOUT ROWID;`,
			tbl,
		))
	}
	stmts = append(stmts,
		`CREATE TABLE IF NOT EXISTS meta (k TEXT PRIMARY KEY, v TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS idx_accounts (
			account_id TEXT PRIMARY KEY,
			role_count INTEGER NOT NULL,
			cash_add INTEGER NOT NULL,
			cash_used INTEGER NOT NULL,
			cents_add INTEGER NOT NULL,
			add_serial INTEGER NOT NULL,
			status INTEGER NOT NULL,
			login_time INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS idx_roles (
			role_id INTEGER PRIMARY KEY,
			account_id TEXT NOT NULL,
			name TEXT NOT NULL,
			gender INTEGER NOT NULL,
			status INTEGER NOT NULL,
			level INTEGER NOT NULL,
			prof INTEGER NOT NULL,
			league_id INTEGER NOT NULL,
			create_time INTEGER NOT NULL,
			last_login_time INTEGER NOT NULL,
			delete_time INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_roles_account ON idx_roles(account_id);`,
		`CREATE INDEX IF NOT EXISTS idx_roles_name ON idx_roles(name);`,
		`CREATE TABLE IF NOT EXISTS idx_leagues (
			league_id INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			level INTEGER NOT NULL,
			chairman_id INTEGER NOT NULL,
			member_count INTEGER NOT NULL,
			create_time INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
	)
	stmts = append(stmts, adminSchema...)

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range stmts {
		if _, err := tx.Exec(q); err != nil {
			return fmt.Errorf("schema exec: %w", err)
		}
	}
	return tx.Commit()
}

type Tx struct {
	tx  *sql.Tx
	now int64
}

func (s *Store) ReadTx(fn func(*Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	return fn(&Tx{tx: tx, now: time.Now().Unix()})
}

func (s *Store) WriteTx(fn func(*Tx) error) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(&Tx{tx: tx, now: time.Now().Unix()}); err != nil {
		return err
	}
	return tx.Commit()
}

func (t *Tx) Get(table string, key []byte) ([]byte, bool, error) {
	if !IsValidTable(table) {
		return nil, false, fmt.Errorf("unknown table %q", table)
	}
	var val []byte
	err := t.tx.QueryRow(`SELECT v FROM t_`+table+` WHERE k=?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return val, true, nil
}

func (t *Tx) Put(table string, key, val []byte) error {
	if !IsValidTable(table) {
		return fmt.Errorf("unknown table %q", table)
	}
	_, err := t.tx.Exec(
		`INSERT INTO t_`+table+` (k, v, updated_at) VALUES (?, ?, ?) ON CONFLICT(k) DO UPDATE SET v=excluded.v, updated_at=excluded.updated_at`,
		key, val, t.now,
	)
	return err
}

func (t *Tx) Delete(table string, key []byte) error {
	if !IsValidTable(table) {
		return fmt.Errorf("unknown table %q", table)
	}
	_, err := t.tx.Exec(`DELETE FROM t_`+table+` WHERE k=?`, key)
	return err
}

func (t *Tx) Walk(table string, fn func(key, val []byte) error) error {
	if !IsValidTable(table) {
		return fmt.Errorf("unknown table %q", table)
	}
	rows, err := t.tx.Query(`SELECT k, v FROM t_` + table + ` ORDER BY k`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v []byte
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		if err := fn(k, v); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (t *Tx) SetMeta(k, v string) error {
	_, err := t.tx.Exec(`INSERT INTO meta (k, v) VALUES (?, ?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, k, v)
	return err
}

func (t *Tx) DBTx() *sql.Tx { return t.tx }

func (t *Tx) ClearIndexes() error {
	for _, q := range []string{`DELETE FROM idx_accounts`, `DELETE FROM idx_roles`, `DELETE FROM idx_leagues`} {
		if _, err := t.tx.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

type AccountIndexRow struct {
	AccountID string `json:"account_id"`
	RoleCount int    `json:"role_count"`
	CashAdd   int32  `json:"cash_add"`
	CashUsed  int32  `json:"cash_used"`
	CentsAdd  int32  `json:"cents_add"`
	AddSerial int32  `json:"add_serial"`
	Status    int64  `json:"status"`
	LoginTime int32  `json:"login_time"`
}

func (t *Tx) UpsertAccountIndex(r AccountIndexRow) error {
	_, err := t.tx.Exec(`INSERT INTO idx_accounts (account_id, role_count, cash_add, cash_used, cents_add, add_serial, status, login_time, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(account_id) DO UPDATE SET
			role_count=excluded.role_count, cash_add=excluded.cash_add, cash_used=excluded.cash_used,
			cents_add=excluded.cents_add, add_serial=excluded.add_serial, status=excluded.status,
			login_time=excluded.login_time, updated_at=excluded.updated_at`,
		r.AccountID, r.RoleCount, r.CashAdd, r.CashUsed, r.CentsAdd, r.AddSerial, r.Status, r.LoginTime, t.now,
	)
	return err
}

type RoleIndexRow struct {
	RoleID        int64  `json:"role_id"`
	AccountID     string `json:"account_id"`
	Name          string `json:"name"`
	Gender        int8   `json:"gender"`
	Status        int8   `json:"status"`
	Level         int32  `json:"level"`
	Prof          int32  `json:"prof"`
	LeagueID      int64  `json:"league_id"`
	CreateTime    int32  `json:"create_time"`
	LastLoginTime int32  `json:"last_login_time"`
	DeleteTime    int32  `json:"delete_time"`
}

func (t *Tx) UpsertRoleIndex(r RoleIndexRow) error {
	_, err := t.tx.Exec(`INSERT INTO idx_roles (role_id, account_id, name, gender, status, level, prof, league_id, create_time, last_login_time, delete_time, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(role_id) DO UPDATE SET
			account_id=excluded.account_id, name=excluded.name, gender=excluded.gender, status=excluded.status,
			level=excluded.level, prof=excluded.prof, league_id=excluded.league_id,
			create_time=excluded.create_time, last_login_time=excluded.last_login_time,
			delete_time=excluded.delete_time, updated_at=excluded.updated_at`,
		r.RoleID, r.AccountID, r.Name, r.Gender, r.Status, r.Level, r.Prof, r.LeagueID, r.CreateTime, r.LastLoginTime, r.DeleteTime, t.now,
	)
	return err
}

type LeagueIndexRow struct {
	LeagueID    int64  `json:"league_id"`
	Name        string `json:"name"`
	Level       int32  `json:"level"`
	ChairmanID  int64  `json:"chairman_id"`
	MemberCount int    `json:"member_count"`
	CreateTime  int32  `json:"create_time"`
}

func (t *Tx) UpsertLeagueIndex(r LeagueIndexRow) error {
	_, err := t.tx.Exec(`INSERT INTO idx_leagues (league_id, name, level, chairman_id, member_count, create_time, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(league_id) DO UPDATE SET
			name=excluded.name, level=excluded.level, chairman_id=excluded.chairman_id,
			member_count=excluded.member_count, create_time=excluded.create_time, updated_at=excluded.updated_at`,
		r.LeagueID, r.Name, r.Level, r.ChairmanID, r.MemberCount, r.CreateTime, t.now,
	)
	return err
}

func (s *Store) TableCounts() (map[string]int, error) {
	out := make(map[string]int, len(AllTables))
	err := s.ReadTx(func(tx *Tx) error {
		for _, tbl := range AllTables {
			var n int
			if err := tx.tx.QueryRow(`SELECT COUNT(*) FROM t_` + tbl).Scan(&n); err != nil {
				return err
			}
			out[tbl] = n
		}
		return nil
	})
	return out, err
}

// Backup writes a consistent snapshot using SQLite VACUUM INTO.
func (s *Store) Backup(dstPath string) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	_ = os.Remove(dstPath)
	_, err := s.db.Exec(`VACUUM INTO ?`, dstPath)
	return err
}
