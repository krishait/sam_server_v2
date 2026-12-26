// e2etest runs automated smoke and end-to-end checks directly against a live
// samnet + gogs + skillhost (+ optional C++ gs) server stack.
//
// Usage:
//
//	e2etest -mode smoke
//	e2etest -mode full -gate 127.0.0.1:29000 -admin http://127.0.0.1:21403 -cross-admin http://127.0.0.1:11403
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsbot"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

type cfg struct {
	gateAddr   string
	adminURL   string
	crossURL   string
	uid1       string
	uid2       string
	goLine     int32
	goLine2    int32
	cppLine    int32
	mode       string
	testItem   int32
	timeout    time.Duration
	verbose    bool
	httpClient *http.Client
}

type capturedFrame struct {
	typeID  uint32
	payload []byte
}

type liveBot struct {
	uid    string
	bot    *gsbot.Bot
	state  *gsbot.State
	cancel context.CancelFunc
	done   chan error

	mu      sync.Mutex
	s2c     []*gsproto.Msg
	frames  []capturedFrame
	notify  chan struct{}
	closed  bool
	verbose bool
}

func newLiveBot(uid string, b *gsbot.Bot, verbose bool) *liveBot {
	lb := &liveBot{
		uid:     uid,
		bot:     b,
		state:   b.Track(),
		notify:  make(chan struct{}),
		done:    make(chan error, 1),
		verbose: verbose,
	}
	prevS2C := b.OnS2C
	b.OnS2C = func(m *gsproto.Msg) {
		if prevS2C != nil {
			prevS2C(m)
		}
		lb.mu.Lock()
		lb.s2c = append(lb.s2c, m)
		ch := lb.notify
		lb.notify = make(chan struct{})
		lb.mu.Unlock()
		close(ch)
	}
	prevFrame := b.OnFrame
	b.OnFrame = func(typeID uint32, payload []byte) {
		if prevFrame != nil {
			prevFrame(typeID, payload)
		}
		if typeID == uproto.TypePingCounter {
			return
		}
		cp := append([]byte(nil), payload...)
		lb.mu.Lock()
		lb.frames = append(lb.frames, capturedFrame{typeID: typeID, payload: cp})
		ch := lb.notify
		lb.notify = make(chan struct{})
		lb.mu.Unlock()
		close(ch)
	}
	return lb
}

func (lb *liveBot) startRun() {
	ctx, cancel := context.WithCancel(context.Background())
	lb.cancel = cancel
	go func() {
		err := lb.bot.Run(ctx)
		lb.done <- err
		lb.mu.Lock()
		lb.closed = true
		ch := lb.notify
		lb.notify = make(chan struct{})
		lb.mu.Unlock()
		close(ch)
	}()
}

func (lb *liveBot) marks() (int, int) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	return len(lb.s2c), len(lb.frames)
}

func (lb *liveBot) waitS2CFrom(start int, timeout time.Duration, names ...string) (*gsproto.Msg, error) {
	deadline := time.Now().Add(timeout)
	idx := start
	for {
		lb.mu.Lock()
		for idx < len(lb.s2c) {
			m := lb.s2c[idx]
			idx++
			if slices.Contains(names, m.Name) {
				lb.mu.Unlock()
				return m, nil
			}
		}
		ch := lb.notify
		closed := lb.closed
		lb.mu.Unlock()
		if closed {
			return nil, fmt.Errorf("connection closed waiting for s2c %v", names)
		}
		left := time.Until(deadline)
		if left <= 0 {
			return nil, fmt.Errorf("timeout after %v waiting for s2c %v", timeout, names)
		}
		select {
		case <-ch:
		case <-time.After(left):
		}
	}
}

func (lb *liveBot) waitFrameFrom(start int, timeout time.Duration, types ...uint32) (capturedFrame, error) {
	deadline := time.Now().Add(timeout)
	idx := start
	for {
		lb.mu.Lock()
		for idx < len(lb.frames) {
			f := lb.frames[idx]
			idx++
			if f.typeID == uproto.TypeErrorInfo {
				var e uproto.ErrorInfo
				_ = e.Decode(gnet.NewReader(f.payload))
				lb.mu.Unlock()
				return f, fmt.Errorf("gate error %d: %s", e.Errcode, e.Info)
			}
			if slices.Contains(types, f.typeID) {
				lb.mu.Unlock()
				return f, nil
			}
		}
		ch := lb.notify
		closed := lb.closed
		lb.mu.Unlock()
		if closed {
			return capturedFrame{}, fmt.Errorf("connection closed waiting for frame %v", types)
		}
		left := time.Until(deadline)
		if left <= 0 {
			return capturedFrame{}, fmt.Errorf("timeout after %v waiting for frame %v", timeout, types)
		}
		select {
		case <-ch:
		case <-time.After(left):
		}
	}
}

func (lb *liveBot) waitNoError(startFrame int, d time.Duration) error {
	deadline := time.Now().Add(d)
	idx := startFrame
	for {
		lb.mu.Lock()
		for idx < len(lb.frames) {
			f := lb.frames[idx]
			idx++
			if f.typeID == uproto.TypeErrorInfo {
				var e uproto.ErrorInfo
				_ = e.Decode(gnet.NewReader(f.payload))
				lb.mu.Unlock()
				return fmt.Errorf("gate error %d: %s", e.Errcode, e.Info)
			}
		}
		ch := lb.notify
		closed := lb.closed
		lb.mu.Unlock()
		if closed {
			return errors.New("connection closed unexpectedly")
		}
		left := time.Until(deadline)
		if left <= 0 {
			return nil
		}
		select {
		case <-ch:
		case <-time.After(left):
		}
	}
}

func (lb *liveBot) switchLine(targetLine int32, timeout time.Duration) error {
	sMark, fMark := lb.marks()
	if err := lb.bot.RequestChangeLine(targetLine); err != nil {
		return fmt.Errorf("RequestChangeLine(%d): %w", targetLine, err)
	}
	f, err := lb.waitFrameFrom(fMark, timeout, uproto.TypePlayerChangeLineRe, uproto.TypeSelectRoleRe)
	if err != nil {
		return fmt.Errorf("waiting switch ack to line %d: %w", targetLine, err)
	}
	switch f.typeID {
	case uproto.TypePlayerChangeLineRe:
		var re uproto.PlayerChangeLineRe
		if err := re.Decode(gnet.NewReader(f.payload)); err != nil {
			return fmt.Errorf("decode PlayerChangeLine_Re: %w", err)
		}
		if re.Retcode != 0 {
			return fmt.Errorf("PlayerChangeLine_Re retcode=%d", re.Retcode)
		}
		lb.bot.LineID = re.LineID
	case uproto.TypeSelectRoleRe:
		var re uproto.SelectRoleRe
		if err := re.Decode(gnet.NewReader(f.payload)); err != nil {
			return fmt.Errorf("decode SelectRole_Re: %w", err)
		}
		if re.Result != 0 {
			return fmt.Errorf("SelectRole_Re result=%d", re.Result)
		}
		lb.bot.LineID = re.LineID
	}
	if err := lb.bot.ConfirmEnterWorld(); err != nil {
		return fmt.Errorf("ConfirmEnterWorld(line %d): %w", targetLine, err)
	}
	// Wait for self_info WITHOUT sending get_all_data first (matches WebGL client).
	m, err := lb.waitS2CFrom(sMark, timeout, "self_info")
	if err != nil {
		return fmt.Errorf("waiting self_info on line %d: %w", targetLine, err)
	}
	if cid, ok := m.Fields.Int("cid"); !ok || cid != lb.bot.RoleID {
		return fmt.Errorf("self_info cid mismatch on line %d: got %v want %d", targetLine, cid, lb.bot.RoleID)
	}
	if err := lb.bot.Send("get_all_data", map[string]any{"detail_inv": int8(1), "detail_equip": int8(1), "detail_task": int8(1)}); err != nil {
		return fmt.Errorf("get_all_data(line %d): %w", targetLine, err)
	}
	return nil
}

func (lb *liveBot) cleanLogout() {
	if lb == nil || lb.bot == nil {
		return
	}
	_ = lb.bot.Logout()
	time.Sleep(300 * time.Millisecond)
	if lb.cancel != nil {
		lb.cancel()
	}
	_ = lb.bot.Close()
}

func connectAndEnter(c *cfg, uid string, lineID int32) (*liveBot, error) {
	logf := func(string, ...any) {}
	if c.verbose {
		logf = func(format string, args ...any) {
			log.Printf("[%s] "+format, append([]any{uid}, args...)...)
		}
	}
	b, err := gsbot.Dial(gsbot.Config{
		Addr:      c.gateAddr,
		UID:       uid,
		Token:     "e2etest",
		ChannelID: 1,
		Timeout:   c.timeout,
		Logf:      logf,
	})
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", c.gateAddr, err)
	}
	if err := b.Login(); err != nil {
		_ = b.Close()
		return nil, fmt.Errorf("login: %w", err)
	}
	if len(b.Roles) == 0 {
		if _, err := b.CreateRole(1, 0); err != nil {
			_ = b.Close()
			return nil, fmt.Errorf("create role: %w", err)
		}
	}
	lb := newLiveBot(uid, b, c.verbose)
	if err := b.EnterWorld(b.Roles[0].Id, lineID); err != nil {
		_ = b.Close()
		return nil, fmt.Errorf("enter world line %d: %w", lineID, err)
	}
	lb.startRun()
	// Wait for self_info WITHOUT sending get_all_data first (matches WebGL client:
	// UEHostPlayer.InitFirst waits for self_info before sending get_all_data).
	m, err := lb.waitS2CFrom(0, c.timeout, "self_info")
	if err != nil {
		lb.cleanLogout()
		return nil, fmt.Errorf("waiting initial self_info on line %d: %w", lineID, err)
	}
	cid, _ := m.Fields.Int("cid")
	lvl, _ := m.Fields.Int("level")
	if cid != b.RoleID || lvl < 1 {
		lb.cleanLogout()
		return nil, fmt.Errorf("unexpected self_info: cid=%d (want %d) level=%d", cid, b.RoleID, lvl)
	}
	if err := b.Send("get_all_data", map[string]any{"detail_inv": int8(1), "detail_equip": int8(1), "detail_task": int8(1)}); err != nil {
		lb.cleanLogout()
		return nil, fmt.Errorf("get_all_data on line %d: %w", lineID, err)
	}
	return lb, nil
}

// --- Admin HTTP helpers ---

type healthResp struct {
	OK bool `json:"ok"`
}

type onlineRole struct {
	RoleID    int64  `json:"role_id"`
	AccountID string `json:"account_id"`
	LineID    int32  `json:"line_id"`
}

type lineEntry struct {
	LineID int32 `json:"line_id"`
	Limit  int32 `json:"limit"`
}

type servicesInfo struct {
	Billing bool        `json:"billing"`
	Central any         `json:"central"`
	DB      bool        `json:"db"`
	Gates   int         `json:"gates"`
	Hestia  bool        `json:"hestia"`
	Lines   []lineEntry `json:"lines"`
}

type onlineResp struct {
	Total    int          `json:"total"`
	Online   []onlineRole `json:"online"`
	Services servicesInfo `json:"services"`
}

type opsStateResp struct {
	OK     bool `json:"ok"`
	Forbid struct {
		DBConnected bool `json:"db_connected"`
	} `json:"forbid"`
}

type itemMailResp struct {
	OK     bool   `json:"ok"`
	MailID uint16 `json:"mail_id"`
	Count  int32  `json:"count"`
	Error  string `json:"error"`
}

func (c *cfg) getJSON(fullURL string, dst any) error {
	resp, err := c.httpClient.Get(fullURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s -> HTTP %d: %s", fullURL, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, dst)
}

func (c *cfg) postJSON(fullURL string, reqBody, dst any) error {
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Post(fullURL, "application/json", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("POST %s -> HTTP %d: %s", fullURL, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if dst != nil {
		return json.Unmarshal(body, dst)
	}
	return nil
}

func (c *cfg) findOnline(uid string) (onlineRole, bool, error) {
	var r onlineResp
	u := strings.TrimRight(c.adminURL, "/") + "/api/live/online?q=" + url.QueryEscape(uid)
	if err := c.getJSON(u, &r); err != nil {
		return onlineRole{}, false, err
	}
	for _, o := range r.Online {
		if o.AccountID == uid {
			return o, true, nil
		}
	}
	return onlineRole{}, false, nil
}

func (c *cfg) waitOnlineOnLine(uid string, lineID int32, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		o, ok, err := c.findOnline(uid)
		if err != nil {
			return err
		}
		if ok && o.LineID == lineID {
			return nil
		}
		if time.Now().After(deadline) {
			if !ok {
				return fmt.Errorf("%s not found in /api/live/online (expected line %d)", uid, lineID)
			}
			return fmt.Errorf("%s on line %d, expected line %d", uid, o.LineID, lineID)
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func hasLine(lines []lineEntry, id int32) bool {
	for _, l := range lines {
		if l.LineID == id {
			return true
		}
	}
	return false
}

// --- Runner ---

type runner struct {
	passed int
	failed int
}

func (r *runner) run(name string, fn func() error) bool {
	start := time.Now()
	err := fn()
	dur := time.Since(start).Round(time.Millisecond)
	if err != nil {
		r.failed++
		fmt.Printf("[FAIL] %-30s (%v) %v\n", name, dur, err)
		return false
	}
	r.passed++
	fmt.Printf("[PASS] %-30s (%v)\n", name, dur)
	return true
}

func main() {
	c := &cfg{}
	flag.StringVar(&c.gateAddr, "gate", "127.0.0.1:29000", "gate TCP address")
	flag.StringVar(&c.adminURL, "admin", "http://127.0.0.1:21403", "server1 samnet admin URL")
	flag.StringVar(&c.crossURL, "cross-admin", "http://127.0.0.1:11403", "cross samnet admin URL (empty = skip)")
	flag.StringVar(&c.uid1, "uid1", "e2e_bot_alpha", "primary test account uid")
	flag.StringVar(&c.uid2, "uid2", "e2e_bot_beta", "secondary test account uid")
	goLine := flag.Int("go-line", 2, "primary Go gs line id")
	goLine2 := flag.Int("go-line2", 3, "secondary Go gs line id")
	cppLine := flag.Int("cpp-line", 1, "C++ gs line id")
	flag.StringVar(&c.mode, "mode", "full", "test mode: smoke or full")
	testItem := flag.Int("test-item", 2079, "item id for admin item-mail test (0 = skip)")
	flag.DurationVar(&c.timeout, "timeout", 12*time.Second, "per-step timeout")
	flag.BoolVar(&c.verbose, "v", false, "verbose gsbot logging")
	flag.Parse()

	c.goLine = int32(*goLine)
	c.goLine2 = int32(*goLine2)
	c.cppLine = int32(*cppLine)
	c.testItem = int32(*testItem)
	c.httpClient = &http.Client{Timeout: c.timeout}

	if c.mode != "smoke" && c.mode != "full" {
		fmt.Fprintf(os.Stderr, "invalid -mode %q (expected smoke or full)\n", c.mode)
		os.Exit(2)
	}

	fmt.Printf("=== e2etest mode=%s gate=%s admin=%s go=%d/%d cpp=%d ===\n",
		c.mode, c.gateAddr, c.adminURL, c.goLine, c.goLine2, c.cppLine)

	var r runner
	var bot1, bot2 *liveBot
	defer func() {
		if bot2 != nil {
			bot2.cleanLogout()
		}
		if bot1 != nil {
			bot1.cleanLogout()
		}
	}()

	// 1. server1 admin health
	r.run("admin_health_server1", func() error {
		var h healthResp
		if err := c.getJSON(strings.TrimRight(c.adminURL, "/")+"/health", &h); err != nil {
			return err
		}
		if !h.OK {
			return errors.New("/health returned ok=false")
		}
		var on onlineResp
		if err := c.getJSON(strings.TrimRight(c.adminURL, "/")+"/api/live/online", &on); err != nil {
			return err
		}
		sv := on.Services
		if !sv.DB || !sv.Billing || !sv.Hestia {
			return fmt.Errorf("services unhealthy: db=%v billing=%v hestia=%v", sv.DB, sv.Billing, sv.Hestia)
		}
		if central, ok := sv.Central.(bool); !ok || !central {
			return fmt.Errorf("central not connected: %v", sv.Central)
		}
		if sv.Gates != 6 {
			return fmt.Errorf("expected 6 gates, got %d", sv.Gates)
		}
		if !hasLine(sv.Lines, c.goLine) || !hasLine(sv.Lines, c.cppLine) {
			return fmt.Errorf("missing expected lines (%d, %d) in %+v", c.goLine, c.cppLine, sv.Lines)
		}
		var ops opsStateResp
		if err := c.getJSON(strings.TrimRight(c.adminURL, "/")+"/api/ops/state", &ops); err != nil {
			return err
		}
		if !ops.OK || !ops.Forbid.DBConnected {
			return fmt.Errorf("ops state unhealthy: %+v", ops)
		}
		return nil
	})

	// 2. cross admin health
	if c.crossURL != "" {
		r.run("admin_health_cross", func() error {
			var h healthResp
			if err := c.getJSON(strings.TrimRight(c.crossURL, "/")+"/health", &h); err != nil {
				return err
			}
			if !h.OK {
				return errors.New("cross /health returned ok=false")
			}
			var on onlineResp
			if err := c.getJSON(strings.TrimRight(c.crossURL, "/")+"/api/live/online", &on); err != nil {
				return err
			}
			if !on.Services.DB || on.Services.Gates != 6 {
				return fmt.Errorf("cross services unhealthy: %+v", on.Services)
			}
			if !hasLine(on.Services.Lines, 1) {
				return fmt.Errorf("cross line 1 missing in %+v", on.Services.Lines)
			}
			return nil
		})
	}

	// 3. Go line login + skillhost/inventory/property check
	okGo := r.run("go_line_login_and_skillhost", func() error {
		var err error
		bot1, err = connectAndEnter(c, c.uid1, c.goLine)
		if err != nil {
			return err
		}
		sMark, _ := bot1.marks()
		if err := bot1.bot.GetInventory(0); err != nil {
			return err
		}
		if err := bot1.bot.SelfProperty(); err != nil {
			return err
		}
		if _, err := bot1.waitS2CFrom(sMark, c.timeout, "self_inventory_data", "self_inventory_detail_data"); err != nil {
			return fmt.Errorf("inventory response: %w", err)
		}
		if _, err := bot1.waitS2CFrom(sMark, c.timeout, "self_get_property", "player_property", "self_info_00"); err != nil {
			// Fall back to checking whether self_info already proved skillhost initialized stats
			snap := bot1.state.Snapshot()
			if !snap.Self.Known {
				return fmt.Errorf("property response: %w", err)
			}
		}
		return c.waitOnlineOnLine(c.uid1, c.goLine, c.timeout)
	})

	// 4. C++ line login (via switch from Go line if bot1 is up)
	if okGo {
		r.run("cpp_line_login", func() error {
			if err := bot1.switchLine(c.cppLine, c.timeout); err != nil {
				return err
			}
			return c.waitOnlineOnLine(c.uid1, c.cppLine, c.timeout)
		})
	} else {
		time.Sleep(1500 * time.Millisecond)
		r.run("cpp_line_login", func() error {
			lb, err := connectAndEnter(c, c.uid1, c.cppLine)
			if err != nil {
				return err
			}
			bot1 = lb
			return c.waitOnlineOnLine(c.uid1, c.cppLine, c.timeout)
		})
	}

	if c.mode == "smoke" {
		if bot1 != nil {
			bot1.cleanLogout()
			bot1 = nil
		}
		fmt.Printf("=== summary: %d passed, %d failed ===\n", r.passed, r.failed)
		if r.failed > 0 {
			os.Exit(1)
		}
		return
	}

	// --- Full mode checks ---

	// 5. Line switch roundtrip (cpp -> go1 -> go2 -> cpp -> go1)
	r.run("line_switch_roundtrip", func() error {
		if bot1 == nil {
			return errors.New("bot1 not connected")
		}
		hops := []int32{c.goLine, c.goLine2, c.cppLine, c.goLine}
		for _, h := range hops {
			if err := bot1.switchLine(h, c.timeout); err != nil {
				return fmt.Errorf("hop to line %d: %w", h, err)
			}
			if err := c.waitOnlineOnLine(c.uid1, h, c.timeout); err != nil {
				return fmt.Errorf("online check line %d: %w", h, err)
			}
		}
		return nil
	})

	// 6. Two bots visibility and movement on Go line
	r.run("two_bots_visibility_and_move", func() error {
		if bot1 == nil {
			return errors.New("bot1 not connected")
		}
		var err error
		bot2, err = connectAndEnter(c, c.uid2, c.goLine)
		if err != nil {
			return err
		}
		if err := c.waitOnlineOnLine(c.uid2, c.goLine, c.timeout); err != nil {
			return err
		}
		_, fMark := bot1.marks()
		s1 := bot1.state.Snapshot().Self
		s2 := bot2.state.Snapshot().Self
		if err := bot1.bot.Move(s1.X+1.0, s1.Y, s1.Z, bot1.bot.World.WorldTid, 500, 500, 0); err != nil {
			return err
		}
		if err := bot1.waitNoError(fMark, 800*time.Millisecond); err != nil {
			return err
		}
		// If both bots are in the same world and within 50m, assert mutual visibility.
		dx := float64(s1.X - s2.X)
		dz := float64(s1.Z - s2.Z)
		if bot1.bot.World.WorldTid == bot2.bot.World.WorldTid && math.Hypot(dx, dz) <= 50 {
			deadline := time.Now().Add(4 * time.Second)
			for {
				seen := false
				for _, o := range bot1.state.Snapshot().Objects {
					if o.ID == bot2.bot.RoleID {
						seen = true
						break
					}
				}
				if !seen {
					for _, o := range bot2.state.Snapshot().Objects {
						if o.ID == bot1.bot.RoleID {
							seen = true
							break
						}
					}
				}
				if seen {
					break
				}
				if time.Now().After(deadline) {
					return fmt.Errorf("bots in same world (%d) within %.1fm did not see each other", bot1.bot.World.WorldTid, math.Hypot(dx, dz))
				}
				time.Sleep(150 * time.Millisecond)
			}
		}
		return nil
	})

	// 7. Chat send without gate error
	r.run("chat_and_online_presence", func() error {
		if bot1 == nil {
			return errors.New("bot1 not connected")
		}
		_, fMark := bot1.marks()
		if err := bot1.bot.Chat(0, "e2e ping"); err != nil {
			return err
		}
		return bot1.waitNoError(fMark, 600*time.Millisecond)
	})

	// 8. Mail end-to-end on Go line (item-mail -> list -> read -> claim -> delete)
	r.run("mail_e2e_on_go_line", func() error {
		if bot1 == nil {
			return errors.New("bot1 not connected")
		}
		if c.testItem <= 0 {
			return nil
		}
		var im itemMailResp
		req := map[string]any{
			"role_id": bot1.bot.RoleID,
			"item_id": c.testItem,
			"count":   1,
			"title":   "E2E Mail Test",
			"body":    "automated check",
		}
		if err := c.postJSON(strings.TrimRight(c.adminURL, "/")+"/api/roletools/item-mail", req, &im); err != nil {
			return err
		}
		if !im.OK || im.MailID == 0 {
			return fmt.Errorf("item-mail failed: %+v", im)
		}

		// List
		_, fMark := bot1.marks()
		if err := bot1.bot.MailOp(uproto.TypeGetMailList, &uproto.GetMailList{Roleid: bot1.bot.RoleID}); err != nil {
			return err
		}
		f, err := bot1.waitFrameFrom(fMark, c.timeout, uproto.TypeGetMailListRe)
		if err != nil {
			return fmt.Errorf("GetMailList_Re: %w", err)
		}
		var listRe uproto.GetMailListRe
		if err := listRe.Decode(gnet.NewReader(f.payload)); err != nil {
			return fmt.Errorf("decode GetMailList_Re: %w", err)
		}
		if listRe.Retcode != 0 {
			return fmt.Errorf("GetMailList_Re retcode=%d", listRe.Retcode)
		}
		found := false
		for _, h := range listRe.MailList {
			if h.Id == im.MailID {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("mail %d not present in mailbox list (%d mails)", im.MailID, len(listRe.MailList))
		}

		// Read
		_, fMark = bot1.marks()
		if err := bot1.bot.MailOp(uproto.TypeGetMail, &uproto.GetMail{Roleid: bot1.bot.RoleID, MailID: im.MailID}); err != nil {
			return err
		}
		f, err = bot1.waitFrameFrom(fMark, c.timeout, uproto.TypeGetMailRe)
		if err != nil {
			return fmt.Errorf("GetMail_Re: %w", err)
		}
		var getRe uproto.GetMailRe
		if err := getRe.Decode(gnet.NewReader(f.payload)); err != nil {
			return fmt.Errorf("decode GetMail_Re: %w", err)
		}
		if getRe.Retcode != 0 || len(getRe.Mail.AttachObjs) != 1 {
			return fmt.Errorf("unexpected GetMail_Re retcode=%d objs=%d", getRe.Retcode, len(getRe.Mail.AttachObjs))
		}

		// Claim attachment (exercises gogs <-> ctrl <-> db VDataEndSync)
		_, fMark = bot1.marks()
		if err := bot1.bot.MailOp(uproto.TypeGetMailAttach, &uproto.GetMailAttach{Roleid: bot1.bot.RoleID, MailID: im.MailID}); err != nil {
			return err
		}
		f, err = bot1.waitFrameFrom(fMark, c.timeout, uproto.TypeGetMailAttachRe)
		if err != nil {
			return fmt.Errorf("GetMailAttach_Re: %w", err)
		}
		var attRe uproto.GetMailAttachRe
		if err := attRe.Decode(gnet.NewReader(f.payload)); err != nil {
			return fmt.Errorf("decode GetMailAttach_Re: %w", err)
		}
		if attRe.Retcode != 0 {
			return fmt.Errorf("GetMailAttach_Re retcode=%d", attRe.Retcode)
		}

		// Delete mail to keep mailbox clean
		_, fMark = bot1.marks()
		if err := bot1.bot.MailOp(uproto.TypeDeleteMail, &uproto.DeleteMail{Roleid: bot1.bot.RoleID, MailID: im.MailID}); err != nil {
			return err
		}
		f, err = bot1.waitFrameFrom(fMark, c.timeout, uproto.TypeDeleteMailRe)
		if err != nil {
			return fmt.Errorf("DeleteMail_Re: %w", err)
		}
		var delRe uproto.DeleteMailRe
		if err := delRe.Decode(gnet.NewReader(f.payload)); err != nil {
			return fmt.Errorf("decode DeleteMail_Re: %w", err)
		}
		if delRe.Retcode != 0 {
			return fmt.Errorf("DeleteMail_Re retcode=%d", delRe.Retcode)
		}
		return nil
	})

	// 9. Auction list & self shop on Go line
	r.run("auction_e2e_on_go_line", func() error {
		if bot1 == nil {
			return errors.New("bot1 not connected")
		}
		_, fMark := bot1.marks()
		if err := bot1.bot.SendProto(uproto.TypeAuctionListWithFilters, &uproto.AuctionListWithFilters{Roleid: bot1.bot.RoleID, Begin: 0}); err != nil {
			return err
		}
		f, err := bot1.waitFrameFrom(fMark, c.timeout, uproto.TypeAuctionListWithFiltersRe)
		if err != nil {
			return fmt.Errorf("AuctionListWithFilters_Re: %w", err)
		}
		var alRe uproto.AuctionListWithFiltersRe
		if err := alRe.Decode(gnet.NewReader(f.payload)); err != nil {
			return fmt.Errorf("decode AuctionListWithFilters_Re: %w", err)
		}
		if alRe.Retcode != 0 {
			return fmt.Errorf("AuctionListWithFilters_Re retcode=%d", alRe.Retcode)
		}

		_, fMark = bot1.marks()
		if err := bot1.bot.SendProto(uproto.TypeAuctionOpenSelfShop, &uproto.AuctionOpenSelfShop{Roleid: bot1.bot.RoleID}); err != nil {
			return err
		}
		f, err = bot1.waitFrameFrom(fMark, c.timeout, uproto.TypeAuctionOpenSelfShopRe)
		if err != nil {
			return fmt.Errorf("AuctionOpenSelfShop_Re: %w", err)
		}
		var ssRe uproto.AuctionOpenSelfShopRe
		if err := ssRe.Decode(gnet.NewReader(f.payload)); err != nil {
			return fmt.Errorf("decode AuctionOpenSelfShop_Re: %w", err)
		}
		if ssRe.Retcode != 0 {
			return fmt.Errorf("AuctionOpenSelfShop_Re retcode=%d", ssRe.Retcode)
		}
		return nil
	})

	// 10. Go line skills & NPC target selection
	r.run("go_line_skills_and_npc_select", func() error {
		if bot1 == nil {
			return errors.New("bot1 not connected")
		}
		if bot1.state.Snapshot().Counts["skill_data"] == 0 {
			return errors.New("bot1 did not receive skill_data on Go line")
		}
		var npcID int64
		bot1.mu.Lock()
		for _, m := range bot1.s2c {
			if m.Name != "npc_info_list" {
				continue
			}
			for _, f := range m.Fields {
				if f.K != "infoList" {
					continue
				}
				arr, ok := f.V.([]any)
				if !ok {
					continue
				}
				for _, elem := range arr {
					obj, ok := elem.(gsproto.Obj)
					if !ok {
						continue
					}
					for _, ef := range obj {
						if ef.K == "infoList" {
							if inner, ok := ef.V.(gsproto.Obj); ok {
								if id, ok := inner.Int("nid"); ok && id != 0 {
									npcID = id
									break
								}
							}
						}
					}
					if npcID != 0 {
						break
					}
				}
				if npcID != 0 {
					break
				}
			}
			if npcID != 0 {
				break
			}
		}
		bot1.mu.Unlock()
		if npcID == 0 {
			return nil // skill_data verified; no NPC currently in view radius
		}
		sMark, _ := bot1.marks()
		if err := bot1.bot.Send("select_target", map[string]any{"id": npcID}); err != nil {
			return fmt.Errorf("select_target(%d): %w", npcID, err)
		}
		if _, err := bot1.waitS2CFrom(sMark, c.timeout, "npc_info_00", "select_target"); err != nil {
			return fmt.Errorf("waiting select_target reply for npc %d: %w", npcID, err)
		}
		return nil
	})

	// 11. Go line quest data & mount_info response on oper 2
	r.run("go_line_quests_and_mount_info", func() error {
		if bot1 == nil {
			return errors.New("bot1 not connected")
		}
		if bot1.state.Snapshot().Counts["task_data"] == 0 {
			if _, err := bot1.waitS2CFrom(0, c.timeout, "task_data"); err != nil {
				return errors.New("bot1 did not receive task_data on Go line")
			}
		}
		sMark, _ := bot1.marks()
		if err := bot1.bot.Send("player_mount", map[string]any{"mount_tid": int32(0), "oper": int8(2)}); err != nil {
			return fmt.Errorf("player_mount(oper=2): %w", err)
		}
		if _, err := bot1.waitS2CFrom(sMark, c.timeout, "mount_info"); err != nil {
			return fmt.Errorf("waiting mount_info: %w", err)
		}
		return nil
	})

	// 12. Clean logout cleanup
	r.run("clean_logout_cleanup", func() error {
		if bot2 != nil {
			bot2.cleanLogout()
			bot2 = nil
		}
		if bot1 != nil {
			bot1.cleanLogout()
			bot1 = nil
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			_, ok1, err := c.findOnline(c.uid1)
			if err != nil {
				return err
			}
			_, ok2, err := c.findOnline(c.uid2)
			if err != nil {
				return err
			}
			if !ok1 && !ok2 {
				return nil
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("bots still online after logout: %s=%v %s=%v", c.uid1, ok1, c.uid2, ok2)
			}
			time.Sleep(200 * time.Millisecond)
		}
	})

	fmt.Printf("=== summary: %d passed, %d failed ===\n", r.passed, r.failed)
	if r.failed > 0 {
		os.Exit(1)
	}
}
