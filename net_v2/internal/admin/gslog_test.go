package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"samnet/internal/config"
	"samnet/internal/gslog"
	"samnet/internal/gsproto"
)

func TestGSLogAPI(t *testing.T) {
	rec, err := gslog.Open(gslog.Config{Path: filepath.Join(t.TempDir(), "gslog.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := gsproto.Default().Encode(gsproto.C2S, "cast_skill", map[string]any{"skill_id": 1234, "target_id": 99})
	rec.C2S(1, 5000, 3, 2, b, false)
	rec.Close() // flush
	rec, err = gslog.Open(gslog.Config{Path: rec.Stats()["path"].(string)})
	if err != nil {
		t.Fatal(err)
	}
	defer rec.Close()

	adm := New(config.Default(), nil, nil)
	adm.SetGSLog(rec)
	h := adm.Handler()
	get := func(url string) map[string]any {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", url, w.Code, w.Body.String())
		}
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		return m
	}
	m := get("/api/gslog?role=5000&cmd=cast_skill")
	rows := m["rows"].([]any)
	if len(rows) != 1 || !strings.Contains(mustJSON(rows[0]), `"skill_id":1234`) {
		t.Fatalf("rows %s", mustJSON(rows))
	}
	m = get("/api/gsdecode?dir=c2s&hex=0100")
	if !strings.Contains(mustJSON(m), "player_move") {
		t.Fatalf("decode %s", mustJSON(m))
	}
	if len(get("/api/gsspec")["cmds"].([]any)) < 500 {
		t.Fatal("spec list too short")
	}
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
