// Package logd is the log collector: gs, ctrl, gate and db send RemoteLog (42) / StatInfo (41) to port 11000,
// and each record is appended to <log_path>/<YYYY-MM-DD>/<file>.log, like the old SDK/logd.
package logd

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"samsdk/internal/logx"
)

// Category of a priority, as the old logd's logcodes table:
// 0 panic,1 alert,2 crit,3 err,4 warning -> err; 5 notice -> format; 6 info; 7 debug; 8 stat; 10 chat; 20 bi; 21 bi_ex.
func Category(prio int32) (cat, code string) {
	switch {
	case prio <= 4 && prio >= 0:
		return "err", [...]string{"panic", "alert", "crit", "err", "warning"}[prio]
	case prio == 5:
		return "format", "notice"
	case prio == 6:
		return "info", "info"
	case prio == 7:
		return "debug", "debug"
	case prio == 8:
		return "stat", "stat"
	case prio == 10:
		return "chat", "chat"
	case prio == 20:
		return "bi", "bi"
	case prio == 21:
		return "bi_ex", "bi_ex"
	}
	return "info", fmt.Sprintf("prio%d", prio)
}

// critical categories keep being written when the disk is almost full
var critical = map[string]bool{"err": true, "chat": true, "format": true}

type dayFile struct {
	f       *os.File
	w       *bufio.Writer
	size    int64
	stopped bool
}

type Stats struct {
	Received  atomic.Int64
	Written   atomic.Int64
	Dropped   atomic.Int64 // over size limit / low disk / below threshold
	Bytes     atomic.Int64
	LowDisk   atomic.Bool
	PerCat    sync.Map // cat -> *atomic.Int64
}

type Writer struct {
	cfg   *Config
	mu    sync.Mutex
	day   string
	files map[string]*dayFile
	thr   int32
	Stats Stats
	spam  *SpamCounter
}

func NewWriter(cfg *Config, spam *SpamCounter) *Writer {
	return &Writer{cfg: cfg, files: map[string]*dayFile{}, thr: levelByName[cfg.Threshold], spam: spam}
}

func (w *Writer) root() string { return w.cfg.Rel(w.cfg.LogPath) }

func (w *Writer) Write(prio int32, msg, host, service string) {
	w.Stats.Received.Add(1)
	cat, code := Category(prio)
	if prio >= 0 && prio <= 7 && prio > w.thr {
		w.Stats.Dropped.Add(1)
		return
	}
	if w.spam != nil {
		w.spam.Add(service, cat, msg)
	}
	if w.Stats.LowDisk.Load() && !critical[cat] {
		w.Stats.Dropped.Add(1)
		return
	}
	now := time.Now()
	for len(msg) > 0 && (msg[len(msg)-1] == '\n' || msg[len(msg)-1] == '\r') {
		msg = msg[:len(msg)-1]
	}
	if len(msg) > 16<<10 {
		msg = msg[:16<<10] + "...(cut)"
	}
	// Same layout as the old logd: "2026.11.30 13:57:25 host service: code : message"
	line := now.Format("2006.01.02 15:04:05") + " " + host + " " + service + ": " + code + " : " + msg + "\n"

	w.mu.Lock()
	defer w.mu.Unlock()
	day := now.Format("2006-01-02")
	if day != w.day {
		w.closeAll()
		w.day = day
	}
	df, err := w.file(cat)
	if err != nil {
		w.Stats.Dropped.Add(1)
		return
	}
	if df.stopped {
		w.Stats.Dropped.Add(1)
		return
	}
	if lim := int64(w.cfg.Retention.MaxFileMBPerDay) << 20; lim > 0 && df.size+int64(len(line)) > lim {
		df.stopped = true
		msg := fmt.Sprintf("%s logd: file reached max_file_mb_per_day (%d MB), further records of this day are dropped\n",
			now.Format("2006.01.02 15:04:05"), w.cfg.Retention.MaxFileMBPerDay)
		df.w.WriteString(msg)
		logx.Warn("%s/%s.log reached %d MB: writing stopped until tomorrow (see the spam list on the web page)", day, w.cfg.Files[cat], w.cfg.Retention.MaxFileMBPerDay)
		w.Stats.Dropped.Add(1)
		return
	}
	n, _ := df.w.WriteString(line)
	df.size += int64(n)
	w.Stats.Written.Add(1)
	w.Stats.Bytes.Add(int64(n))
	v, _ := w.Stats.PerCat.LoadOrStore(cat, new(atomic.Int64))
	v.(*atomic.Int64).Add(1)
}

func (w *Writer) file(cat string) (*dayFile, error) {
	if df, ok := w.files[cat]; ok {
		return df, nil
	}
	name := w.cfg.Files[cat]
	if name == "" {
		name = cat
	}
	dir := filepath.Join(w.root(), w.day)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		logx.Error("mkdir %s: %v", dir, err)
		return nil, err
	}
	p := filepath.Join(dir, name+".log")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		logx.Error("open %s: %v", p, err)
		return nil, err
	}
	st, _ := f.Stat()
	df := &dayFile{f: f, w: bufio.NewWriterSize(f, 64<<10), size: st.Size()}
	w.files[cat] = df
	return df, nil
}

func (w *Writer) closeAll() {
	for k, df := range w.files {
		df.w.Flush()
		df.f.Close()
		delete(w.files, k)
	}
}

func (w *Writer) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, df := range w.files {
		if err := df.w.Flush(); err != nil {
			logx.Error("flush %s: %v", df.f.Name(), err)
		}
	}
}

// Reopen closes all files (they are reopened on the next record), e.g. after moving them away.
func (w *Writer) Reopen() {
	w.mu.Lock()
	w.closeAll()
	w.mu.Unlock()
}

func (w *Writer) Close() {
	w.mu.Lock()
	w.closeAll()
	w.mu.Unlock()
}

// FreeMB returns free disk space under the log path.
func FreeMB(path string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize) >> 20, nil
}
