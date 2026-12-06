// Package admin is billing's own management page and JSON API (127.0.0.1:10003 by default, Basic auth).
package admin

import (
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"samsdk/internal/config"
	"samsdk/internal/core"
	"samsdk/internal/logx"
	"samsdk/internal/store"
)

//go:embed ui.html
var uiHTML []byte

var Version = "dev"

type API struct {
	B   *core.Billing
	Cfg *config.Config
}

func (a *API) Server() *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", a.health)
	mux.HandleFunc("GET /metrics", a.auth(a.metrics))
	mux.HandleFunc("GET /{$}", a.auth(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'")
		w.Write(uiHTML)
	}))
	mux.HandleFunc("GET /api/status", a.auth(a.status))
	mux.HandleFunc("GET /api/orders", a.auth(a.orders))
	mux.HandleFunc("GET /api/orders/{id}", a.auth(a.order))
	mux.HandleFunc("POST /api/orders/{id}/{action}", a.auth(a.orderAction))
	mux.HandleFunc("POST /api/grant", a.auth(a.grant))
	mux.HandleFunc("GET /api/goods", a.auth(a.goods))
	mux.HandleFunc("POST /api/reload", a.auth(a.reload))
	mux.HandleFunc("GET /api/accounts", a.auth(a.accounts))
	mux.HandleFunc("POST /api/accounts/resync", a.auth(a.accountResync))
	mux.HandleFunc("GET /api/audit", a.auth(a.audit))
	mux.HandleFunc("POST /api/backup", a.auth(a.backup))
	mux.HandleFunc("GET /api/giftcards", a.auth(a.giftcards))
	mux.HandleFunc("POST /api/giftcards", a.auth(a.giftcardAdd))
	mux.HandleFunc("POST /api/giftcards/delete", a.auth(a.giftcardDelete))
	return &http.Server{Addr: a.Cfg.Admin.Listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second}
}

func (a *API) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(u), []byte(a.Cfg.Admin.User)) != 1 ||
			subtle.ConstantTimeCompare([]byte(p), []byte(a.Cfg.Admin.Password)) != 1 {
			if ok {
				logx.Warn("admin: bad login %q from %s", u, r.RemoteAddr)
				time.Sleep(500 * time.Millisecond)
			}
			w.Header().Set("WWW-Authenticate", `Basic realm="billing"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		// Changes need a header a cross-site form cannot send (CSRF guard; the page and billingctl send it).
		if r.Method == http.MethodPost && r.Header.Get("X-Requested-With") == "" {
			http.Error(w, "missing X-Requested-With", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func actor(r *http.Request) string {
	u, _, _ := r.BasicAuth()
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if via := r.Header.Get("X-Actor"); via != "" {
		return u + "/" + via + "@" + host
	}
	return u + "@" + host
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func readBody(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	return json.NewDecoder(r.Body).Decode(v)
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	if err := a.B.Store.DB.Ping(); err != nil {
		fail(w, http.StatusServiceUnavailable, err)
		return
	}
	connected := 0
	for _, c := range a.B.Clusters() {
		if c.Connected {
			connected++
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "ctrl_connected": connected})
}

func (a *API) status(w http.ResponseWriter, r *http.Request) {
	c, err := a.B.Store.Counts()
	if err != nil {
		fail(w, 500, err)
		return
	}
	cl := a.B.Clusters()
	sort.Slice(cl, func(i, j int) bool { return cl[i].ID < cl[j].ID })
	writeJSON(w, 200, map[string]any{
		"version": Version, "started": a.B.Started.Unix(), "now": time.Now().Unix(), "clusters": cl, "counts": c,
		"goods": len(a.B.Goods.List()), "giftcards_enabled": a.Cfg.GiftCards.Enabled, "go": runtime.Version(),
		"listen": map[string]string{"gnet": a.Cfg.GNet.Listen, "notify": a.Cfg.Notify.Listen, "admin": a.Cfg.Admin.Listen},
		"notify_allow_ips": a.Cfg.Notify.AllowIPs, "notify_signed": a.Cfg.Notify.HMACSecret != "",
	})
}

func (a *API) metrics(w http.ResponseWriter, r *http.Request) {
	c, err := a.B.Store.Counts()
	if err != nil {
		fail(w, 500, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	for _, st := range []string{store.Pending, store.Sent, store.Delivered, store.Attention, store.Cancelled} {
		fmt.Fprintf(w, "billing_orders{status=%q} %d\n", st, c.ByStatus[st])
	}
	if c.OldestPending > 0 {
		fmt.Fprintf(w, "billing_oldest_undelivered_seconds %d\n", time.Now().Unix()-c.OldestPending)
	} else {
		fmt.Fprintf(w, "billing_oldest_undelivered_seconds 0\n")
	}
	for _, cl := range a.B.Clusters() {
		v := 0
		if cl.Connected {
			v = 1
		}
		fmt.Fprintf(w, "billing_ctrl_connected{cluster=\"%d\"} %d\n", cl.ID, v)
	}
}

func (a *API) orders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cl, _ := strconv.Atoi(q.Get("cluster"))
	lim, _ := strconv.Atoi(q.Get("limit"))
	off, _ := strconv.Atoi(q.Get("offset"))
	list, total, err := a.B.Store.Orders(store.OrderFilter{Status: q.Get("status"), Cluster: int32(cl), Query: q.Get("q"), Limit: lim, Offset: off})
	if err != nil {
		fail(w, 500, err)
		return
	}
	if list == nil {
		list = []store.Order{}
	}
	writeJSON(w, 200, map[string]any{"orders": list, "total": total})
}

func (a *API) orderID(r *http.Request) (int64, error) {
	s := r.PathValue("id")
	if id, err := strconv.ParseInt(s, 10, 64); err == nil {
		return id, nil
	}
	o, err := a.B.Store.OrderByOrderID(s) // a billno works too
	return o.ID, err
}

func (a *API) order(w http.ResponseWriter, r *http.Request) {
	id, err := a.orderID(r)
	if err != nil {
		fail(w, 404, fmt.Errorf("order not found"))
		return
	}
	o, err := a.B.Store.Order(id)
	if err != nil {
		fail(w, 404, fmt.Errorf("order not found"))
		return
	}
	acc, _ := a.B.Store.Account(o.Account, o.Target)
	writeJSON(w, 200, map[string]any{"order": o, "account": acc})
}

func (a *API) orderAction(w http.ResponseWriter, r *http.Request) {
	id, err := a.orderID(r)
	if err != nil {
		fail(w, 404, fmt.Errorf("order not found"))
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = readBody(r, &body)
	who := actor(r)
	switch r.PathValue("action") {
	case "retry":
		err = a.B.AdminRetry(id, who)
	case "resync":
		err = a.B.AdminResync(id, who)
	case "cancel":
		if strings.TrimSpace(body.Reason) == "" {
			err = fmt.Errorf("a reason is required")
		} else {
			err = a.B.AdminCancel(id, who, body.Reason)
		}
	case "mark-delivered":
		if strings.TrimSpace(body.Reason) == "" {
			err = fmt.Errorf("a reason is required")
		} else {
			err = a.B.AdminMarkDelivered(id, who, body.Reason)
		}
	default:
		fail(w, 404, fmt.Errorf("unknown action"))
		return
	}
	if err != nil {
		fail(w, 400, err)
		return
	}
	logx.Info("admin %s: %s order id=%d", who, r.PathValue("action"), id)
	o, _ := a.B.Store.Order(id)
	writeJSON(w, 200, map[string]any{"ok": true, "order": o})
}

func (a *API) grant(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Account string `json:"account"`
		RoleID  int64  `json:"role_id"`
		Cluster int32  `json:"cluster"`
		GoodsID string `json:"goods_id"`
		Note    string `json:"note"`
	}
	if err := readBody(r, &body); err != nil {
		fail(w, 400, err)
		return
	}
	if strings.TrimSpace(body.Note) == "" {
		fail(w, 400, fmt.Errorf("a note (reason) is required"))
		return
	}
	o, err := a.B.AdminGrant(actor(r), strings.TrimSpace(body.Account), body.RoleID, body.Cluster, strings.TrimSpace(body.GoodsID), body.Note)
	if err != nil {
		fail(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "order": o})
}

func (a *API) goods(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"goods": a.B.Goods.List(), "file": a.Cfg.Rel(a.Cfg.ChargeXML)})
}

func (a *API) reload(w http.ResponseWriter, r *http.Request) {
	n, warns, err := a.B.Goods.Reload()
	if err != nil {
		logx.Error("Charge.xml reload refused (%v); keeping the previous list", err)
		fail(w, 400, fmt.Errorf("Charge.xml not loaded, previous list kept: %v", err))
		return
	}
	a.B.Store.Audit(actor(r), "reload", fmt.Sprintf("Charge.xml: %d goods", n))
	logx.Info("Charge.xml reloaded by %s: %d goods", actor(r), n)
	writeJSON(w, 200, map[string]any{"ok": true, "goods": n, "warnings": warns})
}

func (a *API) accounts(w http.ResponseWriter, r *http.Request) {
	list, err := a.B.Store.Accounts(strings.TrimSpace(r.URL.Query().Get("q")), 200)
	if err != nil {
		fail(w, 500, err)
		return
	}
	if list == nil {
		list = []store.Account{}
	}
	writeJSON(w, 200, map[string]any{"accounts": list})
}

func (a *API) accountResync(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Account string `json:"account"`
		Cluster int32  `json:"cluster"`
	}
	if err := readBody(r, &body); err != nil || body.Account == "" {
		fail(w, 400, fmt.Errorf("account and cluster are required"))
		return
	}
	acc, err := a.B.Store.Account(body.Account, body.Cluster)
	if err == nil {
		err = a.B.Store.SetAccount(body.Account, body.Cluster, acc.LastSN, false)
	}
	if err != nil {
		fail(w, 500, err)
		return
	}
	a.B.Store.Audit(actor(r), "account-resync", fmt.Sprintf("account %s cluster %d (last_sn was %d)", body.Account, body.Cluster, acc.LastSN))
	a.B.Kick()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *API) audit(w http.ResponseWriter, r *http.Request) {
	list, err := a.B.Store.AuditLog(300)
	if err != nil {
		fail(w, 500, err)
		return
	}
	if list == nil {
		list = []store.AuditEntry{}
	}
	writeJSON(w, 200, map[string]any{"audit": list})
}

// BackupDir is where admin-requested and daily backups go.
func BackupDir(cfg *config.Config) string {
	return filepath.Join(filepath.Dir(cfg.Rel(cfg.DB)), "backups")
}

// MakeBackup writes data/backups/billing-YYYYmmdd-HHMMSS.db and keeps the newest `keep` files.
func MakeBackup(st *store.Store, cfg *config.Config, keep int) (string, error) {
	dir := BackupDir(cfg)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "billing-"+time.Now().Format("20060102-150405")+".db")
	if err := st.Backup(path); err != nil {
		return "", err
	}
	files, _ := filepath.Glob(filepath.Join(dir, "billing-*.db"))
	sort.Strings(files)
	for len(files) > keep && keep > 0 {
		_ = os.Remove(files[0])
		files = files[1:]
	}
	return path, nil
}

func (a *API) backup(w http.ResponseWriter, r *http.Request) {
	path, err := MakeBackup(a.B.Store, a.Cfg, 30)
	if err != nil {
		fail(w, 500, err)
		return
	}
	a.B.Store.Audit(actor(r), "backup", path)
	writeJSON(w, 200, map[string]any{"ok": true, "file": path})
}

func (a *API) giftcards(w http.ResponseWriter, r *http.Request) {
	list, err := a.B.Store.GiftCards(500)
	if err != nil {
		fail(w, 500, err)
		return
	}
	if list == nil {
		list = []store.GiftCard{}
	}
	writeJSON(w, 200, map[string]any{"enabled": a.Cfg.GiftCards.Enabled, "giftcards": list})
}

func (a *API) giftcardAdd(w http.ResponseWriter, r *http.Request) {
	var g store.GiftCard
	if err := readBody(r, &g); err != nil {
		fail(w, 400, err)
		return
	}
	g.Card = strings.TrimSpace(g.Card)
	if g.Card == "" || len(g.Card) > 64 {
		fail(w, 400, fmt.Errorf("card code is required (max 64 chars)"))
		return
	}
	if err := a.B.Store.AddGiftCard(g); err != nil {
		fail(w, 400, err)
		return
	}
	a.B.Store.Audit(actor(r), "giftcard-add", fmt.Sprintf("%s type %d uses %d", g.Card, g.CardType, g.MaxUses))
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *API) giftcardDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Card string `json:"card"`
	}
	if err := readBody(r, &body); err != nil || body.Card == "" {
		fail(w, 400, fmt.Errorf("card is required"))
		return
	}
	if err := a.B.Store.DeleteGiftCard(body.Card); err != nil {
		fail(w, 500, err)
		return
	}
	a.B.Store.Audit(actor(r), "giftcard-delete", body.Card)
	writeJSON(w, 200, map[string]any{"ok": true})
}
