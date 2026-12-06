package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/config"
	"samnet/internal/ctrl"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

type fakeLive struct {
	online    []ctrl.AdminOnlineRole
	kicked    []int64
	announced []string
	applied   map[int64][]uproto.RoleForbid
	failSend  bool
}

func (f *fakeLive) AdminOnline() []ctrl.AdminOnlineRole { return f.online }
func (f *fakeLive) AdminLines() []ctrl.AdminLine        { return []ctrl.AdminLine{{LineID: 1, Players: 1}} }
func (f *fakeLive) AdminServices() map[string]any       { return map[string]any{"db": true} }
func (f *fakeLive) AdminKick(id int64) error {
	for _, o := range f.online {
		if o.RoleID == id {
			f.kicked = append(f.kicked, id)
			return nil
		}
	}
	return errors.New("not online")
}
func (f *fakeLive) AdminAnnounce(text string, ch uint8, line int32) (int, error) {
	if f.failSend {
		return 0, errors.New("no gates")
	}
	f.announced = append(f.announced, text)
	return len(f.online), nil
}
func (f *fakeLive) AdminApplyForbid(id int64, l []uproto.RoleForbid) {
	if f.applied == nil {
		f.applied = map[int64][]uproto.RoleForbid{}
	}
	f.applied[id] = l
}

func liveTestAdmin(t *testing.T) (*Admin, http.Handler, *fakeLive, *store.Store) {
	t.Helper()
	tmp := t.TempDir()
	db := filepath.Join(tmp, "live.db")
	st := seedAdminTestDB(t, db, 65538, "acc1", "HeroOne")
	t.Cleanup(func() { _ = st.Close() })
	cfg := config.Default()
	cfg.DBPath = db
	cfg.DataDir = tmp
	adm := New(cfg, st, nil)
	fl := &fakeLive{online: []ctrl.AdminOnlineRole{{RoleID: 65538, AccountID: "acc1", Name: "HeroOne", LineID: 1}}}
	adm.live = fl // no scheduler goroutine in tests
	return adm, adm.Handler(), fl, st
}

func call(t *testing.T, h http.Handler, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, url, rd)
	req.SetBasicAuth("artem", "")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out
}

func TestLiveOnlineKickAnnounce(t *testing.T) {
	adm, h, fl, st := liveTestAdmin(t)

	code, out := call(t, h, "GET", "/api/live/online?q=hero", nil)
	if code != 200 || out["total"].(float64) != 1 {
		t.Fatalf("online: %d %v", code, out)
	}
	if code, _ = call(t, h, "POST", "/api/live/kick", map[string]any{"role_id": 65538}); code != 200 || len(fl.kicked) != 1 {
		t.Fatalf("kick: %d %v", code, fl.kicked)
	}
	if code, _ = call(t, h, "POST", "/api/live/kick", map[string]any{"role_id": 99999}); code != 400 {
		t.Fatalf("kick offline should fail, got %d", code)
	}
	if code, out = call(t, h, "POST", "/api/live/announce", map[string]any{"text": "Рестарт о 18:00"}); code != 200 || len(fl.announced) != 1 {
		t.Fatalf("announce now: %d %v", code, out)
	}

	// Scheduled: 3 times every 5 minutes.
	now := time.Now().Unix()
	if code, out = call(t, h, "POST", "/api/live/announce", map[string]any{"text": "Подія!", "at": now + 600, "repeat_min": 5, "times": 3}); code != 200 {
		t.Fatalf("schedule: %d %v", code, out)
	}
	adm.sendDueAnnouncements(now) // not due yet
	if len(fl.announced) != 1 {
		t.Fatal("sent too early")
	}
	adm.sendDueAnnouncements(now + 601)
	list, _ := st.Announcements()
	if len(fl.announced) != 2 || len(list) != 1 || list[0].TimesLeft != 2 || list[0].NextAt != now+900 {
		t.Fatalf("after 1st: sent=%d list=%+v", len(fl.announced), list)
	}
	adm.sendDueAnnouncements(now + 901)
	adm.sendDueAnnouncements(now + 1201)
	list, _ = st.Announcements()
	if len(fl.announced) != 4 || len(list) != 0 {
		t.Fatalf("after all: sent=%d list=%+v", len(fl.announced), list)
	}

	// Journal recorded the kick and the announcements with the actor name.
	_, out = call(t, h, "GET", "/api/journal", nil)
	items := out["items"].([]any)
	if len(items) < 5 {
		t.Fatalf("journal: %v", items)
	}
	last := items[len(items)-1].(map[string]any)
	if last["action"] != "викинути з гри" || last["actor"] != "artem" {
		t.Fatalf("journal first entry: %v", last)
	}
}

func TestLiveForbidMergeAndList(t *testing.T) {
	_, h, fl, _ := liveTestAdmin(t)

	if code, out := call(t, h, "POST", "/api/roles/65538/forbid", map[string]any{"type": 101, "seconds": 3600, "reason": "спам"}); code != 200 {
		t.Fatalf("mute: %d %v", code, out)
	}
	if code, out := call(t, h, "POST", "/api/roles/65538/forbid", map[string]any{"type": 100, "forever": true, "reason": "чіти"}); code != 200 {
		t.Fatalf("ban: %d %v", code, out)
	}
	if got := fl.applied[65538]; len(got) != 2 {
		t.Fatalf("ctrl should get both bans, got %+v", got)
	}
	_, out := call(t, h, "GET", "/api/forbids", nil)
	if out["total"].(float64) != 1 {
		t.Fatalf("forbids: %v", out)
	}
	row := out["items"].([]any)[0].(map[string]any)
	if len(row["forbid"].([]any)) != 2 || row["online"] != true {
		t.Fatalf("forbid row: %v", row)
	}
	// Lift only the mute.
	call(t, h, "POST", "/api/roles/65538/unforbid", map[string]any{"type": 101})
	if got := fl.applied[65538]; len(got) != 1 || got[0].Type != 100 {
		t.Fatalf("after unmute: %+v", got)
	}
	// Account-wide unban removes everything.
	if code, out := call(t, h, "POST", "/api/accounts/acc1/unforbid", map[string]any{}); code != 200 {
		t.Fatalf("account unban: %d %v", code, out)
	}
	if got := fl.applied[65538]; len(got) != 0 {
		t.Fatalf("after account unban: %+v", got)
	}
	_, out = call(t, h, "GET", "/api/forbids", nil)
	if out["total"].(float64) != 0 {
		t.Fatalf("forbids after unban: %v", out)
	}
}

func TestAddCashHistoryEndpoint(t *testing.T) {
	_, h, _, st := liveTestAdmin(t)
	_ = st.LogAddCash(store.AddCashLogRow{AccountID: "acc1", Sn: 1, Cash: 300, OrderID: "6911", CashAddAfter: 800})
	_, out := call(t, h, "GET", "/api/accounts/acc1/addcash", nil)
	items := out["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["order_id"] != "6911" {
		t.Fatalf("addcash: %v", out)
	}
}
