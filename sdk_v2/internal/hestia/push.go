package hestia

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Item is one event forwarded to the site (POST /api/game/events of sam_v3).
type Item struct {
	K       string `json:"k"` // "role" or "cash"
	Cluster int32  `json:"cluster"`
	T       int64  `json:"t"`
	Account string `json:"account"`
	// role
	Opt    int32  `json:"opt,omitempty"`
	RoleID int64  `json:"roleid,omitempty"`
	Name   string `json:"name,omitempty"`
	Level  int    `json:"level,omitempty"`
	Prof   int    `json:"prof,omitempty"`
	Gender int    `json:"gender,omitempty"`
	// cash
	Total int32 `json:"total,omitempty"`
	VIP   int32 `json:"vip,omitempty"`
}

// ItemFrom turns a recorded SyncAccountInfo / SyncAddCashInfo into a site event (ok=false for everything else).
func ItemFrom(ev Event, now time.Time) (Item, bool) {
	if ev.Error != "" || ev.Cluster < 0 {
		return Item{}, false
	}
	f := ev.Fields
	acc := textOf(f["accountid"])
	if acc == "" {
		return Item{}, false
	}
	it := Item{Cluster: ev.Cluster, T: now.Unix(), Account: acc}
	switch ev.Type {
	case 1702:
		ri, _ := f["roleinfo"].(map[string]any)
		if ri == nil {
			return Item{}, false
		}
		it.K = "role"
		it.Opt = toI32(f["option"])
		it.RoleID = toI64(ri["roleid"])
		it.Name = textOf(ri["name"])
		it.Level = int(toI64(ri["level"]))
		it.Prof = int(toI64(ri["prof"]))
		it.Gender = int(toI64(ri["gender"]))
		if it.RoleID <= 0 {
			return Item{}, false
		}
		return it, true
	case 1703:
		it.K = "cash"
		it.Total = toI32(f["add_cash"])
		it.VIP = toI32(f["vip_level"])
		return it, true
	}
	return Item{}, false
}

func textOf(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case map[string]string:
		return x["utf16"]
	}
	return ""
}

func toI64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int32:
		return int64(x)
	case uint32:
		return int64(x)
	case int16:
		return int64(x)
	case uint16:
		return int64(x)
	case int8:
		return int64(x)
	case uint8:
		return int64(x)
	case int:
		return int64(x)
	}
	return 0
}

func toI32(v any) int32 { return int32(toI64(v)) }

// Pusher queues site events and posts them in batches, signed like the role export
// (X-Timestamp + X-Signature = hex HMAC-SHA256 of "<ts>\n<body>" with the site's api.secret).
// The site being down only delays the queue; past MaxQueue the oldest events are dropped (they are in the event files anyway).
type Pusher struct {
	URL      string
	Secret   string
	Interval time.Duration
	MaxQueue int
	Batch    int
	Client   *http.Client

	mu      sync.Mutex
	queue   []Item
	dropped int64
	sent    int64
	lastOK  time.Time
	lastErr string
	lastAt  time.Time
	wake    chan struct{}
}

func NewPusher(url, secret string, interval time.Duration) *Pusher {
	return &Pusher{URL: url, Secret: secret, Interval: interval, MaxQueue: 50000, Batch: 1000,
		Client: &http.Client{Timeout: 20 * time.Second}, wake: make(chan struct{}, 1)}
}

func (p *Pusher) Add(it Item) {
	p.mu.Lock()
	p.queue = append(p.queue, it)
	if over := len(p.queue) - p.MaxQueue; over > 0 {
		p.queue = append([]Item(nil), p.queue[over:]...)
		p.dropped += int64(over)
	}
	full := len(p.queue) >= p.Batch
	p.mu.Unlock()
	if full {
		select {
		case p.wake <- struct{}{}:
		default:
		}
	}
}

// Run posts until stop is closed, then makes one last attempt.
func (p *Pusher) Run(stop <-chan struct{}) {
	t := time.NewTicker(p.Interval)
	defer t.Stop()
	backoff := time.Duration(0)
	for {
		select {
		case <-stop:
			p.Flush()
			return
		case <-t.C:
		case <-p.wake:
		}
		if backoff > 0 {
			select {
			case <-stop:
				p.Flush()
				return
			case <-time.After(backoff):
			}
		}
		if err := p.Flush(); err != nil {
			backoff = min(max(2*backoff, p.Interval), 5*time.Minute)
		} else {
			backoff = 0
		}
	}
}

// Flush sends everything queued, batch by batch; on error the unsent events stay queued.
func (p *Pusher) Flush() error {
	for {
		p.mu.Lock()
		n := min(len(p.queue), p.Batch)
		batch := append([]Item(nil), p.queue[:n]...)
		p.mu.Unlock()
		if n == 0 {
			return nil
		}
		err := p.post(batch)
		p.mu.Lock()
		p.lastAt = time.Now()
		if err != nil {
			p.lastErr = err.Error()
			p.mu.Unlock()
			return err
		}
		p.queue = p.queue[n:]
		p.sent += int64(n)
		p.lastOK, p.lastErr = p.lastAt, ""
		p.mu.Unlock()
	}
}

func (p *Pusher) post(items []Item) error {
	body, _ := json.Marshal(map[string]any{"events": items})
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	m := hmac.New(sha256.New, []byte(p.Secret))
	m.Write([]byte(ts + "\n"))
	m.Write(body)
	req, err := http.NewRequest(http.MethodPost, p.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Timestamp", ts)
	req.Header.Set("X-Signature", hex.EncodeToString(m.Sum(nil)))
	resp, err := p.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("site answered %d: %s", resp.StatusCode, bytes.TrimSpace(b))
	}
	var r struct {
		OK bool `json:"ok"`
	}
	if json.Unmarshal(b, &r) != nil || !r.OK {
		return fmt.Errorf("site answered: %s", bytes.TrimSpace(b))
	}
	return nil
}

// PushStatus is shown on the status page.
type PushStatus struct {
	URL     string `json:"url"`
	Queued  int    `json:"queued"`
	Sent    int64  `json:"sent"`
	Dropped int64  `json:"dropped"`
	LastOK  string `json:"last_ok,omitempty"`
	LastErr string `json:"last_error,omitempty"`
}

func (p *Pusher) Status() PushStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := PushStatus{URL: p.URL, Queued: len(p.queue), Sent: p.sent, Dropped: p.dropped, LastErr: p.lastErr}
	if !p.lastOK.IsZero() {
		s.LastOK = p.lastOK.Format("2006-01-02 15:04:05")
	}
	return s
}
