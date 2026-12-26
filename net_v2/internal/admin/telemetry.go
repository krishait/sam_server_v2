package admin

import (
	"net/http"
	"runtime"
	"strconv"
	"sync"
	"time"
)

const (
	defaultTelemetryInterval = 10 * time.Second
	defaultTelemetryMaxPts   = 360 // 1 hour at 10s intervals
)

// TelemetryPoint is one time-series sample for dashboard charts.
type TelemetryPoint struct {
	TS             int64   `json:"ts"`
	Online         int     `json:"online"`
	Robots         int     `json:"robots"`
	ActiveSessions int     `json:"active_sessions"`
	CallsPerSec    float64 `json:"calls_per_sec"`
	ErrorsPerSec   float64 `json:"errors_per_sec"`
	HeapMB         float64 `json:"heap_mb"`
	SysMB          float64 `json:"sys_mb"`
	Goroutines     int     `json:"goroutines"`
	LinesCount     int     `json:"lines_count"`
}

type telemetryState struct {
	mu           sync.Mutex
	points       []TelemetryPoint
	maxPoints    int
	interval     time.Duration
	lastSampleTS time.Time
	lastCalls    uint64
	lastErrors   uint64
	hasLast      bool
	started      bool
	stopCh       chan struct{}
}

func (a *Admin) telemetryRoutes() {
	a.mux.HandleFunc("/api/telemetry", a.handleTelemetry)
}

// StartTelemetry begins periodic background sampling of server metrics.
func (a *Admin) StartTelemetry(interval time.Duration) {
	if interval <= 0 {
		interval = defaultTelemetryInterval
	}
	t := &a.telemetry
	t.mu.Lock()
	if t.started {
		t.mu.Unlock()
		return
	}
	t.started = true
	t.interval = interval
	if t.maxPoints <= 0 {
		t.maxPoints = defaultTelemetryMaxPts
	}
	stopCh := make(chan struct{})
	t.stopCh = stopCh
	t.mu.Unlock()

	a.SampleTelemetry()
	go func() {
		tk := time.NewTicker(interval)
		defer tk.Stop()
		for {
			select {
			case <-tk.C:
				a.SampleTelemetry()
			case <-stopCh:
				return
			}
		}
	}()
}

// StopTelemetry stops the background telemetry sampler if running.
func (a *Admin) StopTelemetry() {
	t := &a.telemetry
	t.mu.Lock()
	ch := t.stopCh
	t.stopCh = nil
	t.started = false
	t.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

func asInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case uint64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func asUint64(v any) uint64 {
	switch n := v.(type) {
	case uint64:
		return n
	case int:
		if n > 0 {
			return uint64(n)
		}
	case int64:
		if n > 0 {
			return uint64(n)
		}
	case float64:
		if n > 0 {
			return uint64(n)
		}
	}
	return 0
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

func extractProtoTotals(stats map[string]any) (calls, errs uint64) {
	protos, ok := stats["protocols"]
	if !ok {
		return 0, 0
	}
	switch list := protos.(type) {
	case []map[string]any:
		for _, p := range list {
			calls += asUint64(p["count"])
			errs += asUint64(p["errors"])
		}
	case []any:
		for _, raw := range list {
			if p, ok := raw.(map[string]any); ok {
				calls += asUint64(p["count"])
				errs += asUint64(p["errors"])
			}
		}
	}
	return calls, errs
}

func countLinesValue(v any) int {
	if v == nil {
		return 0
	}
	switch list := v.(type) {
	case []any:
		return len(list)
	case []map[string]any:
		return len(list)
	default:
		if s, ok := v.(interface{ Len() int }); ok {
			return s.Len()
		}
	}
	return 0
}

// SampleTelemetry captures a single snapshot, computes delta rates, and appends
// it to the in-memory ring buffer.
func (a *Admin) SampleTelemetry() TelemetryPoint {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	now := time.Now()

	pt := TelemetryPoint{
		TS:         now.Unix(),
		HeapMB:     round2(float64(ms.HeapAlloc) / (1024 * 1024)),
		SysMB:      round2(float64(ms.Sys) / (1024 * 1024)),
		Goroutines: runtime.NumGoroutine(),
	}

	var calls, errs uint64
	if a.srv != nil {
		st := a.srv.Stats()
		pt.ActiveSessions = asInt(st["active_sessions"])
		calls, errs = extractProtoTotals(st)
	}
	if a.live != nil {
		sv := a.live.AdminServices()
		pt.Online = asInt(sv["online"])
		pt.Robots = asInt(sv["robots"])
		pt.LinesCount = len(a.live.AdminLines())
		if pt.LinesCount == 0 {
			pt.LinesCount = countLinesValue(sv["lines"])
		}
	}

	t := &a.telemetry
	t.mu.Lock()
	if t.maxPoints <= 0 {
		t.maxPoints = defaultTelemetryMaxPts
	}
	if t.hasLast {
		dt := now.Sub(t.lastSampleTS).Seconds()
		if dt > 0 {
			if calls >= t.lastCalls {
				pt.CallsPerSec = round2(float64(calls-t.lastCalls) / dt)
			}
			if errs >= t.lastErrors {
				pt.ErrorsPerSec = round2(float64(errs-t.lastErrors) / dt)
			}
		}
	}
	t.lastSampleTS = now
	t.lastCalls = calls
	t.lastErrors = errs
	t.hasLast = true
	t.points = append(t.points, pt)
	if len(t.points) > t.maxPoints {
		excess := len(t.points) - t.maxPoints
		t.points = append([]TelemetryPoint(nil), t.points[excess:]...)
	}
	t.mu.Unlock()
	return pt
}

func (a *Admin) handleTelemetry(w http.ResponseWriter, r *http.Request) {
	limit := 180
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			if n < 1 {
				n = 1
			} else if n > defaultTelemetryMaxPts {
				n = defaultTelemetryMaxPts
			}
			limit = n
		}
	}
	t := &a.telemetry
	t.mu.Lock()
	empty := len(t.points) == 0
	t.mu.Unlock()
	if empty {
		a.SampleTelemetry()
	}

	t.mu.Lock()
	intervalS := int(t.interval.Seconds())
	if intervalS <= 0 {
		intervalS = int(defaultTelemetryInterval.Seconds())
	}
	pts := t.points
	if len(pts) > limit {
		pts = pts[len(pts)-limit:]
	}
	outPts := make([]TelemetryPoint, len(pts))
	copy(outPts, pts)
	t.mu.Unlock()

	var current TelemetryPoint
	if len(outPts) > 0 {
		current = outPts[len(outPts)-1]
	}
	var services any
	if a.live != nil {
		services = a.live.AdminServices()
	}
	var ctrlStats any
	if fn, ok := a.extras["ctrl"]; ok && fn != nil {
		ctrlStats = fn()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"interval_s": intervalS,
		"points":     outPts,
		"current":    current,
		"services":   services,
		"ctrl":       ctrlStats,
	})
}
