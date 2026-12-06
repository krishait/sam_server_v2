// Package gslog records gs commands (LineData between players and gs) that pass
// through the gate into an SQLite journal, and searches/decodes them for the
// admin UI. Recording is asynchronous: the gate never waits for the disk, and
// when the queue is full entries are dropped and counted.
package gslog

import (
	"database/sql"
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
)

// Config is the `gslog:` section of samnet's YAML config.
type Config struct {
	Enabled    bool    `yaml:"enabled"`
	Path       string  `yaml:"path"`        // SQLite file, default data/gslog.sqlite
	KeepDays   int     `yaml:"keep_days"`   // default 7
	S2C        bool    `yaml:"s2c"`         // record every gs->player command (heavy)
	S2CCmds    []int   `yaml:"s2c_cmds"`    // gs->player ids recorded even when s2c is off
	SkipC2S    []int   `yaml:"skip_c2s"`    // player->gs ids not recorded; default [1] (player_move), [] = record all
	WatchRoles []int64 `yaml:"watch_roles"` // record everything (both directions) for these roles
	Multicast  bool    `yaml:"multicast"`   // record S2CMulticast once per message (role 0)
	Queue      int     `yaml:"queue"`       // in-memory queue length, default 100000
}

// Directions and flags stored in the journal.
const (
	DirC2S = 0
	DirS2C = 1

	FlagBlocked   = 1 // C2S command dropped by the gate (forbidden command)
	FlagMulticast = 2 // S2C sent to several players at once
)

// Entry is one recorded command.
type Entry struct {
	TS    int64 // unix milliseconds
	Gate  int
	Dir   int
	Role  int64
	SID   uint32
	Line  int32
	Cmd   uint16
	Flags int
	Data  []byte // u16 cmd id + fields
}

// Recorder writes entries to the journal.
type Recorder struct {
	cfg Config
	db  *sql.DB
	ch  chan Entry

	mu      sync.RWMutex
	skipC2S map[uint16]bool
	s2cCmds map[uint16]bool
	watch   map[int64]bool

	recorded atomic.Uint64
	dropped  atomic.Uint64
	written  atomic.Uint64
	lastErr  atomic.Value // string

	stop chan struct{}
	done chan struct{}
}

// Open creates/opens the journal and starts the writer.
func Open(cfg Config) (*Recorder, error) {
	if cfg.Path == "" {
		cfg.Path = "data/gslog.sqlite"
	}
	if cfg.KeepDays <= 0 {
		cfg.KeepDays = 7
	}
	if cfg.Queue <= 0 {
		cfg.Queue = 100000
	}
	if cfg.SkipC2S == nil {
		cfg.SkipC2S = []int{1} // player_move: ~2/s per moving player; still recorded for watched roles
	}
	if dir := filepath.Dir(cfg.Path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", cfg.Path+"?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS cmd (
			id    INTEGER PRIMARY KEY,
			ts    INTEGER NOT NULL,
			gate  INTEGER NOT NULL,
			dir   INTEGER NOT NULL,
			role  INTEGER NOT NULL,
			sid   INTEGER NOT NULL,
			line  INTEGER NOT NULL,
			cmd   INTEGER NOT NULL,
			flags INTEGER NOT NULL,
			data  BLOB NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS cmd_role_ts ON cmd(role, ts)`,
		`CREATE INDEX IF NOT EXISTS cmd_cmd_ts ON cmd(dir, cmd, ts)`,
		`CREATE INDEX IF NOT EXISTS cmd_ts ON cmd(ts)`,
	} {
		if _, err := db.Exec(q); err != nil {
			db.Close()
			return nil, fmt.Errorf("gslog schema: %w", err)
		}
	}
	r := &Recorder{
		cfg:     cfg,
		db:      db,
		ch:      make(chan Entry, cfg.Queue),
		skipC2S: toSet16(cfg.SkipC2S),
		s2cCmds: toSet16(cfg.S2CCmds),
		watch:   map[int64]bool{},
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	for _, id := range cfg.WatchRoles {
		r.watch[id] = true
	}
	r.lastErr.Store("")
	go r.writer()
	return r, nil
}

func toSet16(ids []int) map[uint16]bool {
	m := map[uint16]bool{}
	for _, id := range ids {
		if id >= 0 && id <= 0xffff {
			m[uint16(id)] = true
		}
	}
	return m
}

func cmdID(data []byte) (uint16, bool) {
	if len(data) < 2 {
		return 0, false
	}
	return binary.LittleEndian.Uint16(data), true
}

func (r *Recorder) push(e Entry) {
	if r == nil {
		return
	}
	e.Data = append([]byte(nil), e.Data...) // caller's buffer is reused
	if e.TS == 0 {
		e.TS = time.Now().UnixMilli()
	}
	select {
	case r.ch <- e:
		r.recorded.Add(1)
	default:
		r.dropped.Add(1)
	}
}

// C2S records a player->gs command. Safe to call on a nil Recorder.
func (r *Recorder) C2S(gate int, role int64, sid uint32, line int32, data []byte, blocked bool) {
	if r == nil {
		return
	}
	id, ok := cmdID(data)
	if !ok {
		return
	}
	r.mu.RLock()
	skip := r.skipC2S[id] && !r.watch[role]
	r.mu.RUnlock()
	if skip {
		return
	}
	f := 0
	if blocked {
		f = FlagBlocked
	}
	r.push(Entry{Gate: gate, Dir: DirC2S, Role: role, SID: sid, Line: line, Cmd: id, Flags: f, Data: data})
}

// S2C records a gs->player command sent to one player.
func (r *Recorder) S2C(gate int, role int64, sid uint32, data []byte) {
	if r == nil {
		return
	}
	id, ok := cmdID(data)
	if !ok {
		return
	}
	r.mu.RLock()
	want := r.cfg.S2C || r.s2cCmds[id] || r.watch[role]
	r.mu.RUnlock()
	if want {
		r.push(Entry{Gate: gate, Dir: DirS2C, Role: role, SID: sid, Cmd: id, Data: data})
	}
}

// Multicast records a gs->players command. roles lists the receivers.
func (r *Recorder) Multicast(gate int, roles []int64, data []byte) {
	if r == nil {
		return
	}
	id, ok := cmdID(data)
	if !ok {
		return
	}
	r.mu.RLock()
	all := r.cfg.Multicast && (r.cfg.S2C || r.s2cCmds[id])
	var watched []int64
	if len(r.watch) > 0 {
		for _, ro := range roles {
			if r.watch[ro] {
				watched = append(watched, ro)
			}
		}
	}
	r.mu.RUnlock()
	if all {
		r.push(Entry{Gate: gate, Dir: DirS2C, Cmd: id, Flags: FlagMulticast, Data: data})
	}
	for _, ro := range watched {
		r.push(Entry{Gate: gate, Dir: DirS2C, Role: ro, Cmd: id, Flags: FlagMulticast, Data: data})
	}
}

// Watch turns full recording of one role on or off at runtime.
func (r *Recorder) Watch(role int64, on bool) {
	r.mu.Lock()
	if on {
		r.watch[role] = true
	} else {
		delete(r.watch, role)
	}
	r.mu.Unlock()
}

// Watched lists roles that are fully recorded.
func (r *Recorder) Watched() []int64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]int64, 0, len(r.watch))
	for id := range r.watch {
		out = append(out, id)
	}
	return out
}

func (r *Recorder) writer() {
	defer close(r.done)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	purge := time.NewTicker(time.Hour)
	defer purge.Stop()
	r.purge()
	batch := make([]Entry, 0, 4096)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := r.insert(batch); err != nil {
			r.lastErr.Store(err.Error())
			log.Printf("gslog: write %d entries: %v", len(batch), err)
		} else {
			r.written.Add(uint64(len(batch)))
		}
		batch = batch[:0]
	}
	for {
		select {
		case e := <-r.ch:
			batch = append(batch, e)
			if len(batch) >= 4096 {
				flush()
			}
		case <-tick.C:
			flush()
		case <-purge.C:
			flush()
			r.purge()
		case <-r.stop:
			for {
				select {
				case e := <-r.ch:
					batch = append(batch, e)
					if len(batch) >= 4096 {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}

func (r *Recorder) insert(batch []Entry) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	st, err := tx.Prepare(`INSERT INTO cmd(ts,gate,dir,role,sid,line,cmd,flags,data) VALUES(?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		tx.Rollback()
		return err
	}
	for _, e := range batch {
		if _, err := st.Exec(e.TS, e.Gate, e.Dir, e.Role, e.SID, e.Line, e.Cmd, e.Flags, e.Data); err != nil {
			st.Close()
			tx.Rollback()
			return err
		}
	}
	st.Close()
	return tx.Commit()
}

func (r *Recorder) purge() {
	cut := time.Now().Add(-time.Duration(r.cfg.KeepDays) * 24 * time.Hour).UnixMilli()
	if res, err := r.db.Exec(`DELETE FROM cmd WHERE ts < ?`, cut); err != nil {
		log.Printf("gslog: purge: %v", err)
	} else if n, _ := res.RowsAffected(); n > 0 {
		log.Printf("gslog: purged %d entries older than %d days", n, r.cfg.KeepDays)
	}
}

// Stats is shown on the admin dashboard.
func (r *Recorder) Stats() map[string]any {
	return map[string]any{
		"path":      r.cfg.Path,
		"keep_days": r.cfg.KeepDays,
		"s2c":       r.cfg.S2C,
		"queued":    len(r.ch),
		"recorded":  r.recorded.Load(),
		"written":   r.written.Load(),
		"dropped":   r.dropped.Load(),
		"watched":   r.Watched(),
		"last_err":  r.lastErr.Load(),
	}
}

// Close flushes the queue and closes the journal.
func (r *Recorder) Close() {
	if r == nil {
		return
	}
	close(r.stop)
	<-r.done
	r.db.Close()
}
