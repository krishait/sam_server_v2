package admin

import (
	"errors"
	"testing"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/uproto"
)

type fakeClusterLive struct {
	fakeLive
	kickedLines []int32
	gsDebug     bool
	actions     []string
}

func (f *fakeClusterLive) AdminKickLine(lineID int32) (int, error) {
	f.kickedLines = append(f.kickedLines, lineID)
	if lineID == 0 {
		return len(f.online), nil
	}
	n := 0
	for _, o := range f.online {
		if o.LineID == lineID {
			n++
		}
	}
	return n, nil
}

func (f *fakeClusterLive) AdminGSDebugEnabled() bool        { return f.gsDebug }
func (f *fakeClusterLive) AdminSetGSDebug(enabled bool)     { f.gsDebug = enabled }
func (f *fakeClusterLive) AdminTriggerAction(action, arg string) (string, error) {
	if action == "bad" {
		return "", errors.New("unknown cluster action")
	}
	f.actions = append(f.actions, action+":"+arg)
	return "ok:" + action, nil
}

func TestTelemetryEndpointAndRingBuffer(t *testing.T) {
	adm, h, fl, _ := liveTestAdmin(t)
	adm.SetExtraStats("ctrl", func() map[string]any {
		return map[string]any{"teams": 3, "queue": 2}
	})
	adm.telemetry.maxPoints = 5
	for i := 0; i < 8; i++ {
		adm.SampleTelemetry()
		fl.online = append(fl.online, ctrl.AdminOnlineRole{RoleID: int64(100 + i), LineID: 1})
	}
	code, out := call(t, h, "GET", "/api/telemetry?limit=3", nil)
	if code != 200 || out["ok"] != true {
		t.Fatalf("telemetry: %d %v", code, out)
	}
	pts, ok := out["points"].([]any)
	if !ok || len(pts) != 3 {
		t.Fatalf("expected 3 capped points, got %v", out["points"])
	}
	adm.telemetry.mu.Lock()
	bufLen := len(adm.telemetry.points)
	adm.telemetry.mu.Unlock()
	if bufLen != 5 {
		t.Fatalf("expected ring buffer capped at 5, got %d", bufLen)
	}
	if out["ctrl"].(map[string]any)["teams"].(float64) != 3 {
		t.Fatalf("expected ctrl stats in telemetry, got %v", out["ctrl"])
	}
	// Start/Stop idempotency.
	adm.StartTelemetry(time.Hour)
	adm.StartTelemetry(time.Hour)
	adm.StopTelemetry()
}

func TestClusterKickLineAndOpsEndpoints(t *testing.T) {
	adm, h, _, _ := liveTestAdmin(t)
	fcl := &fakeClusterLive{
		fakeLive: fakeLive{
			online: []ctrl.AdminOnlineRole{
				{RoleID: 1, AccountID: "a1", Name: "One", LineID: 1},
				{RoleID: 2, AccountID: "a2", Name: "Two", LineID: 2},
			},
		},
	}
	adm.live = fcl

	// Missing confirm must be rejected.
	if code, _ := call(t, h, "POST", "/api/live/kick-line", map[string]any{"line_id": 1}); code != 400 {
		t.Fatalf("expected 400 without confirm, got %d", code)
	}
	// Confirmed per-line kick succeeds.
	code, out := call(t, h, "POST", "/api/live/kick-line", map[string]any{"line_id": 2, "confirm": true})
	if code != 200 || out["kicked"].(float64) != 1 {
		t.Fatalf("kick-line: %d %v", code, out)
	}
	// Confirmed kick-all (line_id 0) succeeds.
	code, out = call(t, h, "POST", "/api/live/kick-line", map[string]any{"line_id": 0, "confirm": true})
	if code != 200 || out["kicked"].(float64) != 2 {
		t.Fatalf("kick-all: %d %v", code, out)
	}

	// Toggle gs-debug.
	code, out = call(t, h, "POST", "/api/ops/gs-debug", map[string]any{"enabled": true})
	if code != 200 || out["enabled"] != true || !fcl.gsDebug {
		t.Fatalf("gs-debug toggle: %d %v", code, out)
	}

	// Cluster action.
	code, out = call(t, h, "POST", "/api/ops/cluster-action", map[string]any{"action": "top_refresh", "arg": "4"})
	if code != 200 || out["message"] != "ok:top_refresh" {
		t.Fatalf("cluster-action: %d %v", code, out)
	}
	if code, _ = call(t, h, "POST", "/api/ops/cluster-action", map[string]any{"action": "bad"}); code != 400 {
		t.Fatalf("expected 400 for unknown action, got %d", code)
	}

	// Ensure journal captured the actions.
	_, jout := call(t, h, "GET", "/api/journal", nil)
	items := jout["items"].([]any)
	if len(items) < 4 {
		t.Fatalf("expected journal entries, got %v", items)
	}
	_ = uproto.RoleForbid{}
}
