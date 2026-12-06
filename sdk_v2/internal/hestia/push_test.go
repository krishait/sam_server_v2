package hestia

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestItemFromAndPush(t *testing.T) {
	login := Event{Type: 1702, Cluster: 1, Fields: map[string]any{"accountid": "abc123", "option": int32(2),
		"roleinfo": map[string]any{"roleid": int64(21757952), "name": map[string]string{"utf16": "Тестер"}, "level": uint8(57), "prof": uint8(3), "gender": uint8(1)}}}
	cash := Event{Type: 1703, Cluster: 1, Fields: map[string]any{"accountid": "abc123", "add_cash": int32(15000), "vip_level": int32(3)}}
	now := time.Unix(1764580000, 0)
	a, ok := ItemFrom(login, now)
	if !ok || a.K != "role" || a.RoleID != 21757952 || a.Name != "Тестер" || a.Level != 57 || a.Opt != 2 || a.Gender != 1 {
		t.Fatalf("login: %+v %v", a, ok)
	}
	b, ok := ItemFrom(cash, now)
	if !ok || b.K != "cash" || b.Total != 15000 || b.VIP != 3 {
		t.Fatalf("cash: %+v", b)
	}
	if _, ok := ItemFrom(Event{Type: 1706, Cluster: 1, Fields: map[string]any{"accountid": "x"}}, now); ok {
		t.Fatal("invite request must not be forwarded")
	}
	if _, ok := ItemFrom(Event{Type: 1702, Cluster: -1, Fields: login.Fields}, now); ok {
		t.Fatal("unknown cluster must not be forwarded")
	}

	secret := "0123456789abcdef0123456789abcdef"
	var mu sync.Mutex
	var got []Item
	fail := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m := hmac.New(sha256.New, []byte(secret))
		m.Write([]byte(r.Header.Get("X-Timestamp") + "\n"))
		m.Write(body)
		if hex.EncodeToString(m.Sum(nil)) != r.Header.Get("X-Signature") {
			w.WriteHeader(403)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if fail {
			w.WriteHeader(500)
			return
		}
		var in struct{ Events []Item }
		json.Unmarshal(body, &in)
		got = append(got, in.Events...)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	p := NewPusher(srv.URL, secret, time.Hour)
	p.Batch = 1
	p.Add(a)
	p.Add(b)
	if err := p.Flush(); err == nil || p.Status().Queued != 2 {
		t.Fatalf("failed post must keep the queue: %v %+v", err, p.Status())
	}
	mu.Lock()
	fail = false
	mu.Unlock()
	if err := p.Flush(); err != nil {
		t.Fatal(err)
	}
	if st := p.Status(); st.Queued != 0 || st.Sent != 2 || len(got) != 2 || got[0].RoleID != 21757952 || got[1].Total != 15000 {
		t.Fatalf("%+v %+v", st, got)
	}
	p.MaxQueue = 3
	for i := 0; i < 5; i++ {
		p.Add(a)
	}
	if st := p.Status(); st.Queued != 3 || st.Dropped != 2 {
		t.Fatalf("queue cap: %+v", st)
	}
}
