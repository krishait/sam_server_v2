package ctrl

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"samnet/internal/uproto"
)

type autoTradeHarness struct {
	s     *Server
	mu    sync.Mutex
	sends []autoTradeSend
	now   time.Time
}

type autoTradeSend struct {
	aid  string
	ban  uproto.RoleForbid
	list []uproto.RoleForbid
}

func newAutoTradeHarness(t *testing.T, cfg Config) *autoTradeHarness {
	t.Helper()
	h := &autoTradeHarness{now: time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)}
	h.s = NewServer(cfg, NewPermissiveAuthChecker())
	at := h.s.autoTrade()
	at.now = func() time.Time { return h.now }
	at.sendDB = func(aid []byte, list []uproto.RoleForbid, done func(bool)) {
		f, _ := findForbidType(list, ForbidTrade)
		h.mu.Lock()
		h.sends = append(h.sends, autoTradeSend{aid: string(aid), ban: f, list: list})
		h.mu.Unlock()
		done(true) // DB answers OK at once
	}
	return h
}

func findForbidType(list []uproto.RoleForbid, typ uint8) (uproto.RoleForbid, bool) {
	for _, f := range list {
		if f.Type == typ {
			return f, true
		}
	}
	return uproto.RoleForbid{}, false
}

// login puts an account with one online role on ip.
func (h *autoTradeHarness) login(i int, ip int32) (aid string, role int64) {
	aid = fmt.Sprintf("acc%03d", i)
	role = int64(1000 + i)
	sess := &AccountSession{AccountID: []byte(aid), AccountKey: aid, GateSID: 1, UclientSid: uint32(i), LoginIP: ip, RoleID: role}
	h.s.acct.Put(sess)
	h.s.autoTradeOnLogin(sess)
	h.s.roles.SetOnline(&OnlineRole{RoleID: role, AccountID: []byte(aid), AccountKey: aid, GateSID: 1, UclientSid: uint32(i)})
	return aid, role
}

func (h *autoTradeHarness) sync(role int64, activity int32, vip, click uint8) {
	h.s.handleSyncRoleData(encodeMsgForTest(&uproto.SyncRoleData{Roleid: role, Level: 30, VipLevel: vip, Activity: activity, ClickPunish: click}))
}

func (h *autoTradeHarness) sent() []autoTradeSend {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]autoTradeSend(nil), h.sends...)
}

func autoTradeCfg(on bool, max uint32) Config {
	cfg := DefaultConfig()
	cfg.ForbidTradeSwitch = on
	cfg.SameIPAccountMax = max
	return cfg
}

func TestAutoTradeSwitchOffNoBan(t *testing.T) {
	h := newAutoTradeHarness(t, autoTradeCfg(false, 3))
	for i := 1; i <= 6; i++ {
		_, r := h.login(i, 0x0a000001)
		h.sync(r, -1, 0, 1)
	}
	if n := len(h.sent()); n != 0 {
		t.Fatalf("switch off: %d DB bans sent, want 0", n)
	}
	if v := h.s.autoTradeView(); v["ip_groups"] != 0 {
		t.Fatalf("switch off: IP groups kept: %v", v)
	}
}

func TestAutoTradeSameIPBan(t *testing.T) {
	h := newAutoTradeHarness(t, autoTradeCfg(true, 3))
	const ip = 0x0a000002
	a1, r1 := h.login(1, ip)
	a2, r2 := h.login(2, ip)
	_, rVip := h.login(3, ip)
	_, rAct := h.login(4, ip)
	aOther, rOther := h.login(5, 0x0a000003) // another IP

	h.sync(r1, -1, 0, 0)
	h.sync(r2, -1, 0, 0)
	h.sync(rVip, -1, 2, 0)   // vip level > 0: ignored
	h.sync(rAct, 0, 0, 0)    // activity >= 0: ignored
	h.sync(rOther, -1, 0, 0) // alone on its IP
	if n := len(h.sent()); n != 0 {
		t.Fatalf("2 accounts < max 3: %d bans", n)
	}
	a6, r6 := h.login(6, ip)
	h.sync(r6, -5, 0, 0) // third counted account: group full
	got := map[string]autoTradeSend{}
	for _, x := range h.sent() {
		got[x.aid] = x
	}
	if len(got) != 3 {
		t.Fatalf("bans = %v, want acc001, acc002, acc006", got)
	}
	for _, a := range []string{a1, a2, a6} {
		x, ok := got[a]
		if !ok {
			t.Fatalf("%s not banned: %v", a, got)
		}
		if x.ban.Type != ForbidTrade || x.ban.Time != autoTradeBanSeconds || x.ban.CreateTime != int32(h.now.Unix()) {
			t.Fatalf("%s ban = %+v", a, x.ban)
		}
		if !h.s.accountTradeForbidden([]byte(a)) {
			t.Fatalf("%s: trade ban not applied in ctrl", a)
		}
	}
	if h.s.accountTradeForbidden([]byte(aOther)) {
		t.Fatal("account on another IP banned")
	}
	// After DB confirmed, the banned accounts are not banned again.
	h.sync(r1, -1, 0, 0)
	if n := len(h.sent()); n != 3 {
		t.Fatalf("banned again: %d sends", n)
	}
	// Logout drops the account from its IP group.
	h.s.acct.RemoveIfMatch([]byte(a6), 1, 6)
	if total, _, _ := h.s.autoTrade().ipInfo(ip); total != 2 {
		t.Fatalf("after logout group size = %d, want 2", total)
	}
}

func TestAutoTradeLoginWithBanCountsAndKeepsOthers(t *testing.T) {
	h := newAutoTradeHarness(t, autoTradeCfg(true, 2))
	const ip = 0x0a000004
	// acc001 already has a running trade ban when it logs in.
	h.s.SetAccountForbid("acc001", []uproto.RoleForbid{{Type: ForbidTrade, Time: 3600, CreateTime: int32(time.Now().Unix())}})
	h.login(1, ip)
	a2, r2 := h.login(2, ip)
	h.sync(r2, -1, 0, 0) // banned set 1 + other set 1 = 2 >= max
	s := h.sent()
	if len(s) != 1 || s[0].aid != a2 {
		t.Fatalf("sends = %+v, want only acc002", s)
	}
}

func TestAutoTradeNoForbidHours(t *testing.T) {
	cfg := autoTradeCfg(true, 2)
	cfg.NoAutoForbidTradeStartHour, cfg.NoAutoForbidTradeEndHour = 20, 23
	h := newAutoTradeHarness(t, cfg)
	h.now = time.Date(2026, 12, 10, 21, 30, 0, 0, time.Local)
	_, r1 := h.login(1, 7)
	_, r2 := h.login(2, 7)
	h.sync(r1, -1, 0, 0)
	h.sync(r2, -1, 0, 0)
	if n := len(h.sent()); n != 0 {
		t.Fatalf("inside 20..23: %d bans", n)
	}
	h.now = time.Date(2026, 12, 11, 0, 10, 0, 0, time.Local)
	h.sync(r2, -1, 0, 0)
	if n := len(h.sent()); n != 2 {
		t.Fatalf("outside window: %d bans, want 2", n)
	}

	at := h.s.autoTrade()
	for _, c := range []struct {
		start, end, hour int
		want             bool
	}{{20, 23, 19, true}, {20, 23, 20, false}, {20, 23, 23, false}, {22, 2, 23, false}, {22, 2, 1, false}, {22, 2, 3, true}, {5, 0, 5, true}} {
		at.noStartHour, at.noEndHour = c.start, c.end
		at.now = func() time.Time { return time.Date(2026, 1, 1, c.hour, 0, 0, 0, time.Local) }
		if got := at.canAutoForbid(); got != c.want {
			t.Fatalf("window %d..%d hour %d: %v", c.start, c.end, c.hour, got)
		}
	}
}

func TestAutoTradeClickPunish(t *testing.T) {
	h := newAutoTradeHarness(t, autoTradeCfg(true, 100))
	const ip = 9
	var roles []int64
	for i := 1; i <= 5; i++ {
		_, r := h.login(i, ip)
		roles = append(roles, r)
		h.sync(r, -1, 0, 0)
	}
	if n := len(h.sent()); n != 0 {
		t.Fatalf("no click punish: %d bans", n)
	}
	h.sync(roles[4], -1, 0, 1) // 5 accounts > 4
	s := h.sent()
	if len(s) != 1 || s[0].aid != "acc005" || s[0].ban.Time != autoTradeBanSeconds {
		t.Fatalf("click punish sends = %+v", s)
	}
}

func TestAutoTradeIWEBSwitch(t *testing.T) {
	h := newAutoTradeHarness(t, autoTradeCfg(false, 2))
	_, r1 := h.login(1, 11)
	_, r2 := h.login(2, 11)
	h.sync(r1, -1, 0, 0)
	h.sync(r2, -1, 0, 0)
	if n := len(h.sent()); n != 0 {
		t.Fatalf("config off: %d bans", n)
	}
	// IWEB ForbidAccountTradeSwitch auto_forbid=1 auto_permit=0 turns it on.
	h.s.IWEBSetTradeSwitch(true, false)
	h.sync(r1, -1, 0, 0)
	h.sync(r2, -1, 0, 0)
	if n := len(h.sent()); n != 2 {
		t.Fatalf("after IWEB on: %d bans, want 2", n)
	}
	if v := h.s.IWEBExtView()["auto_trade"].(map[string]any); v["forbid_trade_switch"] != true || v["auto_permit"] != false {
		t.Fatalf("view = %v", v)
	}
	// auto_forbid=0 auto_permit=1: the next sync lifts the ban (time 1).
	h.s.IWEBSetTradeSwitch(false, true)
	h.sync(r1, -1, 0, 0)
	s := h.sent()
	if len(s) != 3 || s[2].aid != "acc001" || s[2].ban.Time != autoTradeLiftSeconds {
		t.Fatalf("permit sends = %+v", s)
	}
	if h.s.accountTradeForbidden([]byte("acc001")) {
		t.Fatal("acc001 still trade banned after permit")
	}
	if total, _, _ := h.s.autoTrade().ipInfo(11); total != 1 {
		t.Fatalf("group after unban = %d, want 1 (acc002)", total)
	}
	// Both off: nothing happens.
	h.s.IWEBSetTradeSwitch(false, false)
	h.sync(r2, -1, 0, 0)
	if n := len(h.sent()); n != 3 {
		t.Fatalf("both off: %d sends", n)
	}
}

func TestAutoTradeLegacyBanLifted(t *testing.T) {
	h := newAutoTradeHarness(t, autoTradeCfg(false, 50))
	// a ban created before 2016-05-18 that is still running
	h.s.SetAccountForbid("acc001", []uproto.RoleForbid{{Type: ForbidTrade, Time: 2000000000, CreateTime: autoTradeLegacyCreate}})
	_, r := h.login(1, 12)
	h.sync(r, 0, 0, 0)
	s := h.sent()
	if len(s) != 1 || s[0].ban.Time != autoTradeLiftSeconds {
		t.Fatalf("legacy ban: %+v", s)
	}
}

func TestAutoTradeConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) Config {
		p := filepath.Join(dir, "gamesys.conf")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadConfig(p)
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	cfg := write("[CtrlServer]\r\nport = 1\r\n")
	if cfg.ForbidTradeSwitch || cfg.SameIPAccountMax != 0 || cfg.NoAutoForbidTradeEndHour != 0 {
		t.Fatalf("missing [AntiCheat]: %+v", cfg)
	}
	if at := newAutoTradeForbid(cfg); at.forbidSwitch || at.permitSwitch || at.sameIPMax != 50 || !at.canAutoForbid() {
		t.Fatalf("defaults: %+v", at)
	}
	cfg = write("[AntiCheat]\r\nsame_ip_account_max        = 10\r\nforbid_trade_switch\t   = 1\r\nno_auto_forbid_trade_start_hour = 20\r\nno_auto_forbid_trade_end_hour   = 23\r\n")
	if !cfg.ForbidTradeSwitch || cfg.SameIPAccountMax != 10 || cfg.NoAutoForbidTradeStartHour != 20 || cfg.NoAutoForbidTradeEndHour != 23 {
		t.Fatalf("shipped [AntiCheat]: %+v", cfg)
	}
	cfg = write("[AntiCheat]\r\nforbid_trade_switch = 0\r\nsame_ip_account_max = 0\r\n")
	if cfg.ForbidTradeSwitch || newAutoTradeForbid(cfg).sameIPMax != 50 {
		t.Fatalf("switch 0 / max 0: %+v", cfg)
	}
}
