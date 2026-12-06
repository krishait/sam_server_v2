package gslog

import (
	"fmt"
	"strings"
	"time"

	"samnet/internal/gsproto"
)

// Query selects journal entries. Zero values mean "any".
type Query struct {
	Role   int64
	Dir    int // -1 any
	Cmds   []int
	From   time.Time
	To     time.Time
	Text   string // substring searched in the decoded JSON (applied after SQL)
	Limit  int    // default 200, max 5000
	Before int64  // entry id: page backwards from here
}

// Row is one decoded entry.
type Row struct {
	ID    int64        `json:"id"`
	TS    int64        `json:"ts"`
	Time  string       `json:"time"`
	Gate  int          `json:"gate"`
	Dir   string       `json:"dir"`
	Role  int64        `json:"role"`
	SID   uint32       `json:"sid"`
	Line  int32        `json:"line"`
	Cmd   uint16       `json:"cmd"`
	Flags int          `json:"flags,omitempty"`
	Msg   *gsproto.Msg `json:"msg"`
}

// Search runs a query, newest first.
func (r *Recorder) Search(q Query) ([]Row, error) {
	if q.Limit <= 0 {
		q.Limit = 200
	}
	if q.Limit > 5000 {
		q.Limit = 5000
	}
	var where []string
	var args []any
	if q.Role != 0 {
		where = append(where, "role = ?")
		args = append(args, q.Role)
	}
	if q.Dir == DirC2S || q.Dir == DirS2C {
		where = append(where, "dir = ?")
		args = append(args, q.Dir)
	}
	if len(q.Cmds) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(q.Cmds)), ",")
		where = append(where, "cmd IN ("+ph+")")
		for _, c := range q.Cmds {
			args = append(args, c)
		}
	}
	if !q.From.IsZero() {
		where = append(where, "ts >= ?")
		args = append(args, q.From.UnixMilli())
	}
	if !q.To.IsZero() {
		where = append(where, "ts < ?")
		args = append(args, q.To.UnixMilli())
	}
	if q.Before > 0 {
		where = append(where, "id < ?")
		args = append(args, q.Before)
	}
	sqlq := "SELECT id,ts,gate,dir,role,sid,line,cmd,flags,data FROM cmd"
	if len(where) > 0 {
		sqlq += " WHERE " + strings.Join(where, " AND ")
	}
	// With a text filter scan more rows and filter after decoding.
	scan := q.Limit
	if q.Text != "" {
		scan = q.Limit * 20
		if scan > 100000 {
			scan = 100000
		}
	}
	sqlq += fmt.Sprintf(" ORDER BY id DESC LIMIT %d", scan)
	rows, err := r.db.Query(sqlq, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	spec := gsproto.Default()
	text := strings.ToLower(q.Text)
	out := []Row{}
	for rows.Next() {
		var row Row
		var dir int
		var data []byte
		if err := rows.Scan(&row.ID, &row.TS, &row.Gate, &dir, &row.Role, &row.SID, &row.Line, &row.Cmd, &row.Flags, &data); err != nil {
			return nil, err
		}
		d := gsproto.C2S
		row.Dir = "c2s"
		if dir == DirS2C {
			d = gsproto.S2C
			row.Dir = "s2c"
		}
		row.Time = time.UnixMilli(row.TS).Format("2006-01-02 15:04:05.000")
		row.Msg = spec.Decode(d, data)
		if text != "" && !matchText(row, text) {
			continue
		}
		out = append(out, row)
		if len(out) >= q.Limit {
			break
		}
	}
	return out, rows.Err()
}

func matchText(row Row, text string) bool {
	if strings.Contains(strings.ToLower(row.Msg.Name), text) {
		return true
	}
	b, err := row.Msg.Fields.MarshalJSON()
	return err == nil && strings.Contains(strings.ToLower(string(b)), text)
}

// TopCmd is a command frequency entry.
type TopCmd struct {
	Dir   string `json:"dir"`
	Cmd   uint16 `json:"cmd"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
	Roles int64  `json:"roles"`
}

// Top returns the most frequent commands since a time (optionally for one role).
func (r *Recorder) Top(since time.Time, role int64, limit int) ([]TopCmd, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT dir, cmd, COUNT(*), COUNT(DISTINCT role) FROM cmd WHERE ts >= ?`
	args := []any{since.UnixMilli()}
	if role != 0 {
		q += " AND role = ?"
		args = append(args, role)
	}
	q += fmt.Sprintf(" GROUP BY dir, cmd ORDER BY COUNT(*) DESC LIMIT %d", limit)
	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	spec := gsproto.Default()
	out := []TopCmd{}
	for rows.Next() {
		var t TopCmd
		var dir int
		if err := rows.Scan(&dir, &t.Cmd, &t.Count, &t.Roles); err != nil {
			return nil, err
		}
		d := gsproto.C2S
		t.Dir = "c2s"
		if dir == DirS2C {
			d, t.Dir = gsproto.S2C, "s2c"
		}
		if c := spec.Cmd(d, t.Cmd); c != nil {
			t.Name = c.Name
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RawData returns the stored bytes of one entry (for export / replay).
func (r *Recorder) RawData(id int64) (dir int, data []byte, err error) {
	err = r.db.QueryRow(`SELECT dir, data FROM cmd WHERE id = ?`, id).Scan(&dir, &data)
	return
}
