// End-to-end test: real GNET listener + notify handler, and a fake ctrl/gamedb that applies AddCash with the same
// sn rule as the game (apply only when sn == last+1, otherwise retcode -19 with want_sn = last+1).
package e2e

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"samsdk/internal/config"
	"samsdk/internal/core"
	"samsdk/internal/gnet"
	"samsdk/internal/gnetsrv"
	"samsdk/internal/goods"
	"samsdk/internal/notify"
	"samsdk/internal/store"
)

const chargeXML = `<?xml version="1.0" encoding="utf-8"?>
<root>
<item itemID="d1" itemName="600" itemPrice="4.99" itemType="1" itemSubType="0" itemLeafType="0" cashAdd="600" itemCurrency="USD"/>
<item itemID="f1" itemName="pack" itemPrice="0.99" itemType="0" itemSubType="5" itemLeafType="2" cashAdd="0" itemCurrency="USD"/>
</root>`

type fakeGame struct {
	t        *testing.T
	conn     net.Conn
	mu       sync.Mutex
	last     map[string]int32
	applied  map[string]int // order id -> times applied
	dropAcks int            // drop this many acks (answers lost)
}

func (g *fakeGame) run(cluster int32) {
	_, _ = g.conn.Write(gnet.Frame(gnet.TypeAnnounceBillClusterid, gnet.AnnounceBillClusterid{ClusterID: cluster}.Encode()))
	buf := []byte{}
	tmp := make([]byte, 4096)
	for {
		n, err := g.conn.Read(tmp)
		if err != nil {
			return
		}
		buf = append(buf, tmp[:n]...)
		for {
			pt, p, used, ok, err := gnet.PeekFrame(buf, 1<<20)
			if err != nil {
				g.t.Errorf("fake game: %v", err)
				return
			}
			if !ok {
				break
			}
			if pt == gnet.TypeAddCash {
				g.onAddCash(p)
			}
			buf = buf[used:]
		}
	}
}

func (g *fakeGame) onAddCash(p []byte) {
	a, err := gnet.DecodeAddCash(p)
	if err != nil {
		g.t.Errorf("decode AddCash: %v", err)
		return
	}
	g.mu.Lock()
	acc := string(a.AccountID)
	last := g.last[acc]
	re := gnet.AddCashRe{AccountID: a.AccountID, ClusterID: a.ClusterID, SN: a.SN, ChannelID: a.ChannelID, Cents: a.Cents}
	if a.SN-last == 1 {
		g.last[acc] = a.SN
		g.applied[string(a.OrderID)]++
		re.WantSN = a.SN + 1
		re.LastAckOrderID = a.OrderID
	} else {
		re.RetCode = -19
		re.WantSN = last + 1
	}
	drop := g.dropAcks > 0 && re.RetCode == 0
	if drop {
		g.dropAcks--
	}
	g.mu.Unlock()
	if !drop {
		_, _ = g.conn.Write(gnet.Frame(gnet.TypeAddCashRe, re.Encode()))
	}
}

func setup(t *testing.T, game *fakeGame) (*core.Billing, *httptest.Server, func()) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Charge.xml"), []byte(chargeXML), 0o644)
	cfg := config.Default()
	cfg.GNet.Listen = "127.0.0.1:0"
	cfg.DB = filepath.Join(dir, "billing.db")
	cfg.ChargeXML = filepath.Join(dir, "Charge.xml")
	cfg.Clusters = map[int32]string{1: "Lumina"}
	cfg.Delivery.RetrySeconds = 1
	cfg.Delivery.MaxAttempts = 3
	cfg.Notify.AllowIPs = []string{"127.0.0.1"}
	st, err := store.Open(cfg.DB)
	if err != nil {
		t.Fatal(err)
	}
	cat := goods.NewCatalog(cfg.ChargeXML)
	if _, _, err := cat.Reload(); err != nil {
		t.Fatal(err)
	}
	b := core.New(cfg, st, cat)
	gs := &gnetsrv.Server{B: b, MaxFrame: 1 << 20}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	if err := gs.Listen(addr); err != nil {
		t.Fatal(err)
	}
	go b.Run()
	nh, _ := notify.New(b, cfg)
	hs := httptest.NewServer(nh.Server().Handler)
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	game.t, game.conn = t, c
	go game.run(1)
	waitFor(t, "ctrl attach", func() bool { return len(b.Clusters()) == 1 && b.Clusters()[0].Connected })
	return b, hs, func() { c.Close(); hs.Close(); b.Stop(); gs.Close(); st.Close() }
}

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if f() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func post(t *testing.T, base string, v url.Values) string {
	r, err := http.PostForm(base+"/longtu/chargenotify", v)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return string(b)
}

func order(bill, uid, goods string) url.Values {
	return url.Values{"gameid": {"1"}, "channelid": {"0"}, "serverid": {"1"}, "playerid": {"4097"}, "uid": {uid},
		"billno": {bill}, "goodsid": {goods}, "money": {"4.99"}, "payext": {""}}
}

func status(b *core.Billing, bill string) string {
	o, err := b.Store.OrderByOrderID(bill)
	if err != nil {
		return "missing"
	}
	return o.Status
}

func TestDeliveryWithExistingGameCounter(t *testing.T) {
	game := &fakeGame{last: map[string]int32{"acc1": 52}, applied: map[string]int{}}
	b, hs, done := setup(t, game)
	defer done()

	if got := post(t, hs.URL, order("b1", "acc1", "d1")); got != "{\"code\":100,\"msg\":\"SUCCESS\"}\n" {
		t.Fatalf("notify answer %q", got)
	}
	if got := post(t, hs.URL, order("b1", "acc1", "d1")); !strings.Contains(got, `"code":5`) {
		t.Fatalf("duplicate answer %q", got)
	}
	if got := post(t, hs.URL, order("b9", "acc1", "nope")); !strings.Contains(got, `"code":3`) {
		t.Fatalf("bad goods answer %q", got)
	}
	post(t, hs.URL, order("b2", "acc1", "f1"))
	post(t, hs.URL, order("b3", "acc1", "d1"))
	waitFor(t, "3 delivered", func() bool {
		return status(b, "b1") == "delivered" && status(b, "b2") == "delivered" && status(b, "b3") == "delivered"
	})
	game.mu.Lock()
	defer game.mu.Unlock()
	if game.last["acc1"] != 55 || game.applied["b1"] != 1 || game.applied["b2"] != 1 || game.applied["b3"] != 1 {
		t.Fatalf("game state %v %v", game.last, game.applied)
	}
	o, _ := b.Store.OrderByOrderID("b2")
	if o.ActivityTID != 5 || o.ActivityIdx != 2 || o.GoodsType != 0 {
		t.Fatalf("activity pack fields %+v", o)
	}
}

func TestLostAckIsNotAppliedTwice(t *testing.T) {
	game := &fakeGame{last: map[string]int32{}, applied: map[string]int{}, dropAcks: 1}
	b, hs, done := setup(t, game)
	defer done()
	post(t, hs.URL, order("x1", "acc2", "d1"))
	waitFor(t, "delivered after lost ack", func() bool { return status(b, "x1") == "delivered" })
	game.mu.Lock()
	defer game.mu.Unlock()
	if game.applied["x1"] != 1 {
		t.Fatalf("applied %d times", game.applied["x1"])
	}
}

func TestGameBehindNeedsAttentionThenResync(t *testing.T) {
	game := &fakeGame{last: map[string]int32{"acc3": 10}, applied: map[string]int{}}
	b, hs, done := setup(t, game)
	defer done()
	post(t, hs.URL, order("r1", "acc3", "d1"))
	waitFor(t, "r1", func() bool { return status(b, "r1") == "delivered" })
	// game DB restored to an older copy
	game.mu.Lock()
	game.last["acc3"] = 5
	game.mu.Unlock()
	post(t, hs.URL, order("r2", "acc3", "d1"))
	waitFor(t, "attention", func() bool { return status(b, "r2") == "attention" })
	o, _ := b.Store.OrderByOrderID("r2")
	if err := b.AdminResync(o.ID, "test"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "r2 after resync", func() bool { return status(b, "r2") == "delivered" })
	game.mu.Lock()
	defer game.mu.Unlock()
	if game.last["acc3"] != 6 || game.applied["r2"] != 1 {
		t.Fatalf("game %v %v", game.last, game.applied)
	}
}

func TestNotifyRefusesForeignIP(t *testing.T) {
	cfg := config.Default()
	cfg.Notify.AllowIPs = []string{"10.1.2.3"}
	h, err := notify.New(nil, cfg)
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(h.Server().Handler)
	defer hs.Close()
	r, _ := http.PostForm(hs.URL+"/longtu/chargenotify", order("z", "a", "d1"))
	if r.StatusCode != 403 {
		t.Fatalf("status %d", r.StatusCode)
	}
	r, _ = http.Get(hs.URL + "/webtool/BGTXNReq_GeneryOrder")
	if r.StatusCode != 404 {
		t.Fatalf("webtool status %d", r.StatusCode)
	}
	_ = fmt.Sprint()
}
