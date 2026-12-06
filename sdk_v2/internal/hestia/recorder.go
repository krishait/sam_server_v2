package hestia

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Recorder appends one JSON line per message to <dir>/events-YYYY-MM-DD.jsonl and keeps counters.
type Recorder struct {
	Dir      string
	KeepDays int
	MaxRaw   int // bytes of raw payload kept as hex (0 = none)

	mu     sync.Mutex
	day    string
	f      *os.File
	w      *bufio.Writer
	counts map[string]int64
	total  map[string]int64
	last   map[string]Event
	recent []Event // ring of the newest events
	rpos   int
}

const recentMax = 1000

// Recent returns up to n newest events, newest first.
func (r *Recorder) Recent(n int) []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Event, 0, n)
	l := len(r.recent)
	for i := 0; i < l && len(out) < n; i++ {
		idx := (r.rpos - 1 - i + l) % l
		out = append(out, r.recent[idx])
	}
	return out
}

type Event struct {
	Time     string         `json:"time"`
	Peer     string         `json:"peer"`
	Cluster  int32          `json:"cluster"`
	Type     uint32         `json:"type"`
	Name     string         `json:"name"`
	Size     int            `json:"size"`
	Fields   map[string]any `json:"fields,omitempty"`
	Leftover int            `json:"leftover,omitempty"` // undecoded bytes at the end: the field list is incomplete
	Error    string         `json:"error,omitempty"`
	Raw      string         `json:"raw,omitempty"`
}

func NewRecorder(dir string, keepDays, maxRaw int) *Recorder {
	return &Recorder{Dir: dir, KeepDays: keepDays, MaxRaw: maxRaw, counts: map[string]int64{}, total: map[string]int64{}, last: map[string]Event{}}
}

func (r *Recorder) Record(peer string, cluster int32, t uint32, p []byte) Event {
	ev := Event{Time: time.Now().Format("2006-01-02 15:04:05"), Peer: peer, Cluster: cluster, Type: t, Name: Name(t), Size: len(p)}
	fields, left, err := Decode(t, p)
	ev.Fields, ev.Leftover = fields, left
	if err != nil {
		ev.Error = err.Error()
	}
	if r.MaxRaw > 0 {
		raw := p
		if len(raw) > r.MaxRaw {
			raw = raw[:r.MaxRaw]
		}
		ev.Raw = hex.EncodeToString(raw)
	}
	line, _ := json.Marshal(ev)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counts[ev.Name]++
	r.total[ev.Name]++
	r.last[ev.Name] = ev
	if len(r.recent) < recentMax {
		r.recent = append(r.recent, ev)
		r.rpos = len(r.recent) % recentMax
	} else {
		r.recent[r.rpos] = ev
		r.rpos = (r.rpos + 1) % recentMax
	}
	day := time.Now().Format("2006-01-02")
	if day != r.day || r.f == nil {
		r.closeLocked()
		_ = os.MkdirAll(r.Dir, 0o750)
		f, err := os.OpenFile(filepath.Join(r.Dir, "events-"+day+".jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
		if err != nil {
			return ev
		}
		r.f, r.w, r.day = f, bufio.NewWriterSize(f, 64<<10), day
		go r.cleanup()
	}
	r.w.Write(line)
	r.w.WriteByte('\n')
	return ev
}

func (r *Recorder) Flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.w != nil {
		r.w.Flush()
	}
}

func (r *Recorder) closeLocked() {
	if r.w != nil {
		r.w.Flush()
		r.f.Close()
		r.f, r.w = nil, nil
	}
}

func (r *Recorder) Close() {
	r.mu.Lock()
	r.closeLocked()
	r.mu.Unlock()
}

// TakeCounts returns and resets the counters since the last call.
func (r *Recorder) TakeCounts() map[string]int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.counts
	r.counts = map[string]int64{}
	return c
}

type Summary struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
	Last  Event  `json:"last"`
}

func (r *Recorder) Summary() []Summary {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Summary{}
	for k, n := range r.total {
		out = append(out, Summary{Name: k, Count: n, Last: r.last[k]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}

func (r *Recorder) cleanup() {
	if r.KeepDays <= 0 {
		return
	}
	cut := time.Now().AddDate(0, 0, -r.KeepDays).Format("2006-01-02")
	files, _ := filepath.Glob(filepath.Join(r.Dir, "events-*.jsonl"))
	for _, f := range files {
		d := filepath.Base(f)[len("events-") : len("events-")+10]
		if d < cut {
			os.Remove(f)
		}
	}
}
