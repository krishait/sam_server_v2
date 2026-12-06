package logd

import (
	"sort"
	"strings"
	"sync"
	"time"
)

// SpamCounter counts records per message pattern (digits replaced by #) for the current and previous hour,
// so the web page can show what floods the logs (like the percent_fight_value spam of 27.10).
type SpamCounter struct {
	mu      sync.Mutex
	hour    int64
	cur     map[string]*SpamEntry
	prev    map[string]*SpamEntry
	maxKeys int
}

type SpamEntry struct {
	Service string `json:"service"`
	Cat     string `json:"category"`
	Pattern string `json:"pattern"`
	Example string `json:"example"`
	Count   int64  `json:"count"`
}

func NewSpamCounter() *SpamCounter {
	return &SpamCounter{cur: map[string]*SpamEntry{}, prev: map[string]*SpamEntry{}, maxKeys: 20000}
}

func pattern(msg string) string {
	if len(msg) > 120 {
		msg = msg[:120]
	}
	var b strings.Builder
	digit := false
	for _, r := range msg {
		if r >= '0' && r <= '9' {
			if !digit {
				b.WriteByte('#')
			}
			digit = true
			continue
		}
		digit = false
		b.WriteRune(r)
	}
	return b.String()
}

func (s *SpamCounter) Add(service, cat, msg string) {
	h := time.Now().Unix() / 3600
	p := pattern(msg)
	key := service + "\x00" + cat + "\x00" + p
	s.mu.Lock()
	defer s.mu.Unlock()
	if h != s.hour {
		if h == s.hour+1 {
			s.prev = s.cur
		} else {
			s.prev = map[string]*SpamEntry{}
		}
		s.cur = map[string]*SpamEntry{}
		s.hour = h
	}
	e := s.cur[key]
	if e == nil {
		if len(s.cur) >= s.maxKeys {
			key = service + "\x00" + cat + "\x00(other)"
			if e = s.cur[key]; e == nil {
				e = &SpamEntry{Service: service, Cat: cat, Pattern: "(too many different messages)"}
				s.cur[key] = e
			}
		} else {
			ex := msg
			if len(ex) > 300 {
				ex = ex[:300]
			}
			e = &SpamEntry{Service: service, Cat: cat, Pattern: p, Example: ex}
			s.cur[key] = e
		}
	}
	e.Count++
}

// Top returns the most frequent patterns of the current hour plus the previous hour.
func (s *SpamCounter) Top(n int) []SpamEntry {
	s.mu.Lock()
	m := map[string]SpamEntry{}
	for _, src := range []map[string]*SpamEntry{s.prev, s.cur} {
		for k, e := range src {
			x := m[k]
			if x.Pattern == "" {
				x = *e
			} else {
				x.Count += e.Count
			}
			m[k] = x
		}
	}
	s.mu.Unlock()
	out := make([]SpamEntry, 0, len(m))
	for _, e := range m {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	if len(out) > n {
		out = out[:n]
	}
	return out
}
