// Package notify is the HTTP endpoint the site posts paid orders to (port 10002, /longtu/chargenotify).
// The request fields and the JSON answer are the same as the old billing, so the site needs no change.
package notify

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"samsdk/internal/config"
	"samsdk/internal/core"
	"samsdk/internal/logx"
)

type Handler struct {
	B     *core.Billing
	Cfg   *config.Config
	allow []*net.IPNet
}

func New(b *core.Billing, cfg *config.Config) (*Handler, error) {
	h := &Handler{B: b, Cfg: cfg}
	for _, s := range cfg.Notify.AllowIPs {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !strings.Contains(s, "/") {
			if strings.Contains(s, ":") {
				s += "/128"
			} else {
				s += "/32"
			}
		}
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			return nil, errors.New("notify.allow_ips: bad entry " + s)
		}
		h.allow = append(h.allow, n)
	}
	return h, nil
}

func (h *Handler) Server() *http.Server {
	mux := http.NewServeMux()
	for _, p := range h.Cfg.Notify.Paths {
		mux.HandleFunc(p, h.chargeNotify)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		logx.Warn("notify: %s %s from %s: unknown path", r.Method, r.URL.Path, r.RemoteAddr)
		http.NotFound(w, r)
	})
	return &http.Server{Addr: h.Cfg.Notify.Listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 20 * time.Second, WriteTimeout: 20 * time.Second, MaxHeaderBytes: 32 << 10}
}

func (h *Handler) allowed(ip net.IP) bool {
	if len(h.allow) == 0 {
		return true
	}
	for _, n := range h.allow {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func reply(w http.ResponseWriter, code int) {
	w.Header().Set("Content-Type", "application/json")
	// jsoncpp FastWriter output of the old billing: keys sorted, newline at the end.
	b, _ := json.Marshal(struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}{code, core.CodeText[code]})
	w.Write(append(b, '\n'))
}

// Sign computes the optional request signature: hex HMAC-SHA256 over "k=v&k=v" of all fields except sign, keys sorted.
func Sign(secret string, form map[string][]string) string {
	keys := make([]string, 0, len(form))
	for k := range form {
		if k != "sign" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte('&')
		}
		sb.WriteString(k + "=" + firstOf(form[k]))
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(sb.String()))
	return hex.EncodeToString(m.Sum(nil))
}

func firstOf(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

func (h *Handler) chargeNotify(w http.ResponseWriter, r *http.Request) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	if ip == nil || !h.allowed(ip) {
		logx.Warn("notify: refused %s %s from %s (not in notify.allow_ips)", r.Method, r.URL.Path, r.RemoteAddr)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		logx.Warn("notify: bad form from %s: %v", host, err)
		reply(w, core.CodeRequestInvalid)
		return
	}
	f := r.Form
	logx.Info("notify from %s: billno=%s uid=%s serverid=%s playerid=%s goodsid=%s money=%s channelid=%s gameid=%s",
		host, f.Get("billno"), f.Get("uid"), f.Get("serverid"), f.Get("playerid"), f.Get("goodsid"), f.Get("money"),
		f.Get("channelid"), f.Get("gameid"))
	if s := h.Cfg.Notify.HMACSecret; s != "" {
		if !hmac.Equal([]byte(strings.ToLower(f.Get("sign"))), []byte(Sign(s, f))) {
			logx.Warn("notify: bad signature for billno=%s from %s", f.Get("billno"), host)
			reply(w, core.CodeSignature)
			return
		}
	}
	num := func(k string, req bool) (int64, bool) {
		s := strings.TrimSpace(f.Get(k))
		if s == "" {
			return 0, !req
		}
		v, err := strconv.ParseInt(s, 10, 64)
		return v, err == nil
	}
	cluster, ok1 := num("serverid", true)
	role, ok2 := num("playerid", false)
	channel, ok3 := num("channelid", false)
	game, ok4 := num("gameid", false)
	if !ok1 || !ok2 || !ok3 || !ok4 || cluster > math.MaxInt32 || cluster < math.MinInt32 {
		reply(w, core.CodeRequestInvalid)
		return
	}
	money, err := strconv.ParseFloat(strings.TrimSpace(f.Get("money")), 64)
	if err != nil || money*100 > math.MaxInt32 {
		reply(w, core.CodeMoneyInvalid)
		return
	}
	cents := int32(math.Round(money * 100))
	if cents <= 0 {
		reply(w, core.CodeMoneyInvalid)
		return
	}
	note := ""
	if ext := f.Get("payext"); ext != "" {
		if len(ext) > 512 {
			ext = ext[:512]
		}
		note = "payext=" + ext
	}
	code, o, err := h.B.Accept(core.NewOrder{OrderID: strings.TrimSpace(f.Get("billno")), Account: strings.TrimSpace(f.Get("uid")),
		Cluster: int32(cluster), Channel: int32(channel), GameID: int32(game), RoleID: role, GoodsID: strings.TrimSpace(f.Get("goodsid")),
		Cents: cents, Source: "http", PeerIP: host, Note: note})
	if code == core.CodeOrderInvalid && o.ID != 0 {
		logx.Info("notify: billno=%s already accepted (id=%d, %s)", o.OrderID, o.ID, o.Status)
	} else if code != core.CodeSuccess {
		logx.Warn("notify: billno=%s refused: %s (%v)", f.Get("billno"), core.CodeText[code], err)
	}
	reply(w, code)
}
