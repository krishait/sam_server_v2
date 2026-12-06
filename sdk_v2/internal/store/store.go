// Package store keeps orders, per-account serial numbers, gift cards and the admin audit log in SQLite.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Order statuses.
const (
	Pending   = "pending"   // waiting to be sent to ctrl
	Sent      = "sent"      // AddCash sent, waiting for AddCash_Re
	Delivered = "delivered" // the game confirmed it
	Attention = "attention" // stopped: needs an admin decision
	Cancelled = "cancelled" // cancelled by an admin, never sent again
)

type Order struct {
	ID          int64  `json:"id"`
	OrderID     string `json:"order_id"`
	Account     string `json:"account"`
	Cluster     int32  `json:"cluster"`        // cluster the order was placed for (serverid)
	Target      int32  `json:"target_cluster"` // cluster it is delivered to (alias resolved)
	Channel     int32  `json:"channel"`
	GameID      int32  `json:"game_id"`
	RoleID      int64  `json:"role_id"`
	GoodsID     string `json:"goods_id"`
	GoodsType   int32  `json:"goods_type"`
	ActivityTID int32  `json:"activity_tid"`
	ActivityIdx int32  `json:"activity_idx"`
	Cash        int32  `json:"cash"`
	Cents       int32  `json:"cents"`
	Platform    int32  `json:"platform"`
	Source      string `json:"source"` // http / rpc / admin
	PeerIP      string `json:"peer_ip"`
	Status      string `json:"status"`
	SN          int32  `json:"sn"`
	Attempts    int32  `json:"attempts"`
	RetCode     int32  `json:"retcode"`
	LastError   string `json:"last_error"`
	Note        string `json:"note"`
	CreatedAt   int64  `json:"created_at"`
	SentAt      int64  `json:"sent_at"`
	NextTryAt   int64  `json:"next_try_at"`
	DoneAt      int64  `json:"done_at"`
}

type Account struct {
	Account   string `json:"account"`
	Cluster   int32  `json:"cluster"`
	LastSN    int32  `json:"last_sn"`
	Synced    bool   `json:"synced"`
	UpdatedAt int64  `json:"updated_at"`
}

type Store struct{ DB *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS orders (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  order_id TEXT NOT NULL UNIQUE,
  account TEXT NOT NULL,
  cluster INTEGER NOT NULL,
  target INTEGER NOT NULL,
  channel INTEGER NOT NULL DEFAULT 0,
  game_id INTEGER NOT NULL DEFAULT 0,
  role_id INTEGER NOT NULL DEFAULT 0,
  goods_id TEXT NOT NULL,
  goods_type INTEGER NOT NULL,
  activity_tid INTEGER NOT NULL,
  activity_idx INTEGER NOT NULL,
  cash INTEGER NOT NULL,
  cents INTEGER NOT NULL,
  platform INTEGER NOT NULL DEFAULT 0,
  source TEXT NOT NULL,
  peer_ip TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  sn INTEGER NOT NULL DEFAULT 0,
  attempts INTEGER NOT NULL DEFAULT 0,
  retcode INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  sent_at INTEGER NOT NULL DEFAULT 0,
  next_try_at INTEGER NOT NULL DEFAULT 0,
  done_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS orders_queue ON orders(target, status, account, id);
CREATE INDEX IF NOT EXISTS orders_account ON orders(account);
CREATE INDEX IF NOT EXISTS orders_role ON orders(role_id);
CREATE INDEX IF NOT EXISTS orders_created ON orders(created_at);

CREATE TABLE IF NOT EXISTS accounts (
  account TEXT NOT NULL,
  cluster INTEGER NOT NULL,
  last_sn INTEGER NOT NULL DEFAULT 0,
  synced INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (account, cluster)
);

CREATE TABLE IF NOT EXISTS audit (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  at INTEGER NOT NULL,
  actor TEXT NOT NULL,
  action TEXT NOT NULL,
  details TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS giftcards (
  card TEXT PRIMARY KEY,
  card_type INTEGER NOT NULL,
  card_ptype INTEGER NOT NULL DEFAULT 0,
  attribute INTEGER NOT NULL DEFAULT 0,
  valid_from INTEGER NOT NULL DEFAULT 0,
  valid_to INTEGER NOT NULL DEFAULT 0,
  max_uses INTEGER NOT NULL DEFAULT 1,
  used INTEGER NOT NULL DEFAULT 0,
  cluster INTEGER NOT NULL DEFAULT 0,
  note TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS giftcard_uses (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  card TEXT NOT NULL,
  account TEXT NOT NULL,
  role_id INTEGER NOT NULL,
  cluster INTEGER NOT NULL,
  at INTEGER NOT NULL,
  UNIQUE(card, role_id)
);
`

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; every call is short
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	return &Store{DB: db}, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func now() int64 { return time.Now().Unix() }

const orderCols = `id, order_id, account, cluster, target, channel, game_id, role_id, goods_id, goods_type, activity_tid,
 activity_idx, cash, cents, platform, source, peer_ip, status, sn, attempts, retcode, last_error, note, created_at, sent_at,
 next_try_at, done_at`

func scanOrder(sc interface{ Scan(...any) error }) (Order, error) {
	var o Order
	err := sc.Scan(&o.ID, &o.OrderID, &o.Account, &o.Cluster, &o.Target, &o.Channel, &o.GameID, &o.RoleID, &o.GoodsID,
		&o.GoodsType, &o.ActivityTID, &o.ActivityIdx, &o.Cash, &o.Cents, &o.Platform, &o.Source, &o.PeerIP, &o.Status, &o.SN,
		&o.Attempts, &o.RetCode, &o.LastError, &o.Note, &o.CreatedAt, &o.SentAt, &o.NextTryAt, &o.DoneAt)
	return o, err
}

var ErrDuplicate = errors.New("order id already exists")

// InsertOrder stores a new pending order. A repeated order id returns ErrDuplicate and the stored order.
func (s *Store) InsertOrder(o *Order) (Order, error) {
	o.Status = Pending
	o.CreatedAt = now()
	res, err := s.DB.Exec(`INSERT INTO orders (order_id, account, cluster, target, channel, game_id, role_id, goods_id, goods_type,
 activity_tid, activity_idx, cash, cents, platform, source, peer_ip, status, note, created_at)
 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(order_id) DO NOTHING`,
		o.OrderID, o.Account, o.Cluster, o.Target, o.Channel, o.GameID, o.RoleID, o.GoodsID, o.GoodsType, o.ActivityTID,
		o.ActivityIdx, o.Cash, o.Cents, o.Platform, o.Source, o.PeerIP, o.Status, o.Note, o.CreatedAt)
	if err != nil {
		return Order{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		old, err := s.OrderByOrderID(o.OrderID)
		if err != nil {
			return Order{}, err
		}
		return old, ErrDuplicate
	}
	o.ID, _ = res.LastInsertId()
	return *o, nil
}

func (s *Store) OrderByOrderID(orderID string) (Order, error) {
	return scanOrder(s.DB.QueryRow(`SELECT `+orderCols+` FROM orders WHERE order_id = ?`, orderID))
}

func (s *Store) Order(id int64) (Order, error) {
	return scanOrder(s.DB.QueryRow(`SELECT `+orderCols+` FROM orders WHERE id = ?`, id))
}

type OrderFilter struct {
	Status  string
	Cluster int32 // 0 = all
	Query   string
	Limit   int
	Offset  int
}

func (s *Store) Orders(f OrderFilter) ([]Order, int, error) {
	var where []string
	var args []any
	if f.Status != "" {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	if f.Cluster != 0 {
		where = append(where, "(cluster = ? OR target = ?)")
		args = append(args, f.Cluster, f.Cluster)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, "(order_id LIKE ? OR account = ? OR CAST(role_id AS TEXT) = ? OR goods_id LIKE ?)")
		args = append(args, "%"+q+"%", q, q, "%"+q+"%")
	}
	w := ""
	if len(where) > 0 {
		w = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM orders`+w, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	rows, err := s.DB.Query(`SELECT `+orderCols+` FROM orders`+w+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, o)
	}
	return out, total, rows.Err()
}

// NextForAccount returns the oldest order of an account in target cluster that is pending/sent (the queue head).
func (s *Store) QueueHead(target int32, account string) (Order, bool, error) {
	o, err := scanOrder(s.DB.QueryRow(`SELECT `+orderCols+` FROM orders WHERE target = ? AND account = ? AND status IN ('pending','sent')
 ORDER BY id LIMIT 1`, target, account))
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, false, nil
	}
	return o, err == nil, err
}

// AccountsWithWork lists accounts of a cluster whose queue head is due (pending and next_try_at passed, or sent and stale).
func (s *Store) AccountsWithWork(target int32, staleBefore int64) ([]string, error) {
	rows, err := s.DB.Query(`SELECT DISTINCT account FROM orders WHERE target = ? AND (
 (status = 'pending' AND next_try_at <= ?) OR (status = 'sent' AND sent_at <= ?))`, target, now(), staleBefore)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SentOrderFor finds the in-flight order of an account matching an ack.
func (s *Store) SentOrderFor(target int32, account string) (Order, bool, error) {
	o, err := scanOrder(s.DB.QueryRow(`SELECT `+orderCols+` FROM orders WHERE target = ? AND account = ? AND status = 'sent'
 ORDER BY id LIMIT 1`, target, account))
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, false, nil
	}
	return o, err == nil, err
}

func (s *Store) MarkSent(id int64, sn int32) error {
	_, err := s.DB.Exec(`UPDATE orders SET status='sent', sn=?, attempts=attempts+1, sent_at=? WHERE id=?`, sn, now(), id)
	return err
}

func (s *Store) MarkDelivered(id int64, retcode int32, note string) error {
	_, err := s.DB.Exec(`UPDATE orders SET status='delivered', retcode=?, last_error=?, done_at=? WHERE id=?`, retcode, note, now(), id)
	return err
}

func (s *Store) MarkPending(id int64, retcode int32, errText string, nextTry int64) error {
	_, err := s.DB.Exec(`UPDATE orders SET status='pending', retcode=?, last_error=?, next_try_at=? WHERE id=?`,
		retcode, errText, nextTry, id)
	return err
}

func (s *Store) MarkAttention(id int64, retcode int32, errText string) error {
	_, err := s.DB.Exec(`UPDATE orders SET status='attention', retcode=?, last_error=? WHERE id=?`, retcode, errText, id)
	return err
}

func (s *Store) SetStatus(id int64, status, note string) error {
	done := int64(0)
	if status == Delivered || status == Cancelled {
		done = now()
	}
	_, err := s.DB.Exec(`UPDATE orders SET status=?, note=CASE WHEN ?='' THEN note ELSE ? END, done_at=?, next_try_at=0 WHERE id=?`,
		status, note, note, done, id)
	return err
}

func (s *Store) Account(account string, cluster int32) (Account, error) {
	a := Account{Account: account, Cluster: cluster}
	var synced int
	err := s.DB.QueryRow(`SELECT last_sn, synced, updated_at FROM accounts WHERE account=? AND cluster=?`, account, cluster).
		Scan(&a.LastSN, &synced, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return a, nil
	}
	a.Synced = synced == 1
	return a, err
}

func (s *Store) SetAccount(account string, cluster int32, lastSN int32, synced bool) error {
	sy := 0
	if synced {
		sy = 1
	}
	_, err := s.DB.Exec(`INSERT INTO accounts (account, cluster, last_sn, synced, updated_at) VALUES (?,?,?,?,?)
 ON CONFLICT(account, cluster) DO UPDATE SET last_sn=excluded.last_sn, synced=excluded.synced, updated_at=excluded.updated_at`,
		account, cluster, lastSN, sy, now())
	return err
}

func (s *Store) Accounts(q string, limit int) ([]Account, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.DB.Query(`SELECT account, cluster, last_sn, synced, updated_at FROM accounts WHERE ?='' OR account=? ORDER BY updated_at DESC LIMIT ?`,
		q, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		var a Account
		var sy int
		if err := rows.Scan(&a.Account, &a.Cluster, &a.LastSN, &sy, &a.UpdatedAt); err != nil {
			return nil, err
		}
		a.Synced = sy == 1
		out = append(out, a)
	}
	return out, rows.Err()
}

type Counts struct {
	ByStatus      map[string]int `json:"by_status"`
	OldestPending int64          `json:"oldest_pending"` // unix time of the oldest undelivered order, 0 = none
	Today         int            `json:"today"`
	TodayCents    int64          `json:"today_cents"`
}

func (s *Store) Counts() (Counts, error) {
	c := Counts{ByStatus: map[string]int{}}
	rows, err := s.DB.Query(`SELECT status, COUNT(*) FROM orders GROUP BY status`)
	if err != nil {
		return c, err
	}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			rows.Close()
			return c, err
		}
		c.ByStatus[st] = n
	}
	rows.Close()
	var oldest sql.NullInt64
	if err := s.DB.QueryRow(`SELECT MIN(created_at) FROM orders WHERE status IN ('pending','sent','attention')`).Scan(&oldest); err != nil {
		return c, err
	}
	c.OldestPending = oldest.Int64
	t := time.Now()
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()).Unix()
	var cents sql.NullInt64
	err = s.DB.QueryRow(`SELECT COUNT(*), SUM(cents) FROM orders WHERE created_at >= ? AND status <> 'cancelled'`, day).Scan(&c.Today, &cents)
	c.TodayCents = cents.Int64
	return c, err
}

type AuditEntry struct {
	ID      int64  `json:"id"`
	At      int64  `json:"at"`
	Actor   string `json:"actor"`
	Action  string `json:"action"`
	Details string `json:"details"`
}

func (s *Store) Audit(actor, action, details string) {
	_, _ = s.DB.Exec(`INSERT INTO audit (at, actor, action, details) VALUES (?,?,?,?)`, now(), actor, action, details)
}

func (s *Store) AuditLog(limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.DB.Query(`SELECT id, at, actor, action, details FROM audit ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.At, &e.Actor, &e.Action, &e.Details); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Backup writes a consistent copy of the database (VACUUM INTO).
func (s *Store) Backup(path string) error {
	_ = os.Remove(path)
	_, err := s.DB.Exec(`VACUUM INTO ?`, path)
	return err
}
