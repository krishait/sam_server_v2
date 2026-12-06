package store

import (
	"database/sql"
	"time"
)

// Admin-side tables: top-up history, admin journal, scheduled announcements.
// They live beside the game tables but are never read by the game protocol.
var adminSchema = []string{
	`CREATE TABLE IF NOT EXISTS log_addcash (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		ts INTEGER NOT NULL,
		account_id TEXT NOT NULL,
		role_id INTEGER NOT NULL,
		cluster_id INTEGER NOT NULL,
		sn INTEGER NOT NULL,
		cash INTEGER NOT NULL,
		cents INTEGER NOT NULL,
		order_id TEXT NOT NULL,
		retcode INTEGER NOT NULL,
		want_sn INTEGER NOT NULL,
		cash_add_after INTEGER NOT NULL
	);`,
	`CREATE INDEX IF NOT EXISTS log_addcash_acc ON log_addcash(account_id, id);`,
	`CREATE TABLE IF NOT EXISTS admin_journal (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		ts INTEGER NOT NULL,
		actor TEXT NOT NULL,
		ip TEXT NOT NULL,
		action TEXT NOT NULL,
		target TEXT NOT NULL,
		details TEXT NOT NULL,
		ok INTEGER NOT NULL
	);`,
	`CREATE TABLE IF NOT EXISTS admin_announce (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		text TEXT NOT NULL,
		channel INTEGER NOT NULL,
		line_id INTEGER NOT NULL,
		next_at INTEGER NOT NULL,
		repeat_min INTEGER NOT NULL,
		times_left INTEGER NOT NULL,
		sent INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		created_by TEXT NOT NULL
	);`,
}

// AddCashLogRow is one AddCash attempt as gamedb answered it.
type AddCashLogRow struct {
	ID           int64  `json:"id"`
	TS           int64  `json:"ts"`
	AccountID    string `json:"account_id"`
	RoleID       int64  `json:"role_id"`
	ClusterID    int32  `json:"cluster_id"`
	Sn           int32  `json:"sn"`
	Cash         int32  `json:"cash"`
	Cents        int32  `json:"cents"`
	OrderID      string `json:"order_id"`
	Retcode      int32  `json:"retcode"`
	WantSn       int32  `json:"want_sn"`
	CashAddAfter int32  `json:"cash_add_after"`
}

const addCashKeepDays = 365

// LogAddCash records one attempt. Old rows are pruned now and then.
func (s *Store) LogAddCash(r AddCashLogRow) error {
	if r.TS == 0 {
		r.TS = time.Now().Unix()
	}
	res, err := s.db.Exec(`INSERT INTO log_addcash(ts,account_id,role_id,cluster_id,sn,cash,cents,order_id,retcode,want_sn,cash_add_after)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		r.TS, r.AccountID, r.RoleID, r.ClusterID, r.Sn, r.Cash, r.Cents, r.OrderID, r.Retcode, r.WantSn, r.CashAddAfter)
	if err != nil {
		return err
	}
	if id, _ := res.LastInsertId(); id%500 == 0 {
		_, _ = s.db.Exec(`DELETE FROM log_addcash WHERE ts < ?`, time.Now().Add(-addCashKeepDays*24*time.Hour).Unix())
	}
	return nil
}

// AddCashLog returns the newest attempts, for one account or for all ("").
func (s *Store) AddCashLog(accountID string, limit int) ([]AddCashLogRow, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	var rows *sql.Rows
	var err error
	const cols = `id,ts,account_id,role_id,cluster_id,sn,cash,cents,order_id,retcode,want_sn,cash_add_after`
	if accountID != "" {
		rows, err = s.db.Query(`SELECT `+cols+` FROM log_addcash WHERE account_id=? ORDER BY id DESC LIMIT ?`, accountID, limit)
	} else {
		rows, err = s.db.Query(`SELECT `+cols+` FROM log_addcash ORDER BY id DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AddCashLogRow{}
	for rows.Next() {
		var r AddCashLogRow
		if err := rows.Scan(&r.ID, &r.TS, &r.AccountID, &r.RoleID, &r.ClusterID, &r.Sn, &r.Cash, &r.Cents, &r.OrderID, &r.Retcode, &r.WantSn, &r.CashAddAfter); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// JournalRow is one admin action.
type JournalRow struct {
	ID      int64  `json:"id"`
	TS      int64  `json:"ts"`
	Actor   string `json:"actor"`
	IP      string `json:"ip"`
	Action  string `json:"action"`
	Target  string `json:"target"`
	Details string `json:"details"`
	OK      bool   `json:"ok"`
}

func (s *Store) AddJournal(r JournalRow) error {
	if r.TS == 0 {
		r.TS = time.Now().Unix()
	}
	ok := 0
	if r.OK {
		ok = 1
	}
	_, err := s.db.Exec(`INSERT INTO admin_journal(ts,actor,ip,action,target,details,ok) VALUES(?,?,?,?,?,?,?)`,
		r.TS, r.Actor, r.IP, r.Action, r.Target, r.Details, ok)
	return err
}

// Journal returns the newest entries; q filters by action/target/details substring.
func (s *Store) Journal(q string, limit int) ([]JournalRow, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	like := "%" + q + "%"
	rows, err := s.db.Query(`SELECT id,ts,actor,ip,action,target,details,ok FROM admin_journal
		WHERE ?='' OR action LIKE ? OR target LIKE ? OR details LIKE ? OR actor LIKE ?
		ORDER BY id DESC LIMIT ?`, q, like, like, like, like, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JournalRow{}
	for rows.Next() {
		var r JournalRow
		var ok int
		if err := rows.Scan(&r.ID, &r.TS, &r.Actor, &r.IP, &r.Action, &r.Target, &r.Details, &ok); err != nil {
			return nil, err
		}
		r.OK = ok == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// Announcement is a chat announcement, sent once or repeated.
type Announcement struct {
	ID        int64  `json:"id"`
	Text      string `json:"text"`
	Channel   int32  `json:"channel"`
	LineID    int32  `json:"line_id"`
	NextAt    int64  `json:"next_at"`
	RepeatMin int32  `json:"repeat_min"`
	TimesLeft int32  `json:"times_left"`
	Sent      int32  `json:"sent"`
	CreatedAt int64  `json:"created_at"`
	CreatedBy string `json:"created_by"`
}

func (s *Store) AddAnnouncement(a Announcement) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO admin_announce(text,channel,line_id,next_at,repeat_min,times_left,sent,created_at,created_by)
		VALUES(?,?,?,?,?,?,0,?,?)`, a.Text, a.Channel, a.LineID, a.NextAt, a.RepeatMin, a.TimesLeft, time.Now().Unix(), a.CreatedBy)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteAnnouncement(id int64) error {
	_, err := s.db.Exec(`DELETE FROM admin_announce WHERE id=?`, id)
	return err
}

func (s *Store) Announcements() ([]Announcement, error) {
	rows, err := s.db.Query(`SELECT id,text,channel,line_id,next_at,repeat_min,times_left,sent,created_at,created_by FROM admin_announce ORDER BY next_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Announcement{}
	for rows.Next() {
		var a Announcement
		if err := rows.Scan(&a.ID, &a.Text, &a.Channel, &a.LineID, &a.NextAt, &a.RepeatMin, &a.TimesLeft, &a.Sent, &a.CreatedAt, &a.CreatedBy); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// MarkAnnouncementSent moves a repeating announcement on, or removes a finished one.
func (s *Store) MarkAnnouncementSent(a Announcement, now int64) error {
	left := a.TimesLeft - 1
	if a.RepeatMin <= 0 || left <= 0 {
		return s.DeleteAnnouncement(a.ID)
	}
	next := a.NextAt + int64(a.RepeatMin)*60
	if next <= now {
		next = now + int64(a.RepeatMin)*60
	}
	_, err := s.db.Exec(`UPDATE admin_announce SET next_at=?, times_left=?, sent=sent+1 WHERE id=?`, next, left, a.ID)
	return err
}
