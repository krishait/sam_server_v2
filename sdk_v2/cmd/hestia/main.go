// hestia v2: stand-in for SDK/hestia. ctrl's [HestiaClient] connects to 127.0.0.1:34567 and reports role and
// recharge events. This service accepts the connection, decodes every message and records it as JSON lines
// (events/events-YYYY-MM-DD.jsonl), so we can see what the game really sends. It sends nothing back to ctrl.
package main

import (
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"samsdk/internal/gnet"
	"samsdk/internal/hestia"
	"samsdk/internal/logx"
)

var version = "dev"

// pusher forwards SyncAccountInfo / SyncAddCashInfo to the site (nil = -push-url not set).
var (
	pusher   *hestia.Pusher
	pushStop chan struct{}
	pushDone chan struct{}
)

//go:embed page.html
var pageHTML []byte

type conn struct {
	peer    string
	cluster int32
	since   int64
	c       net.Conn
	wmu     sync.Mutex
}

func (x *conn) send(t uint32, payload []byte) error {
	x.wmu.Lock()
	defer x.wmu.Unlock()
	_ = x.c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := x.c.Write(gnet.Frame(t, payload))
	return err
}

// award sends HestiaAwardNotify (1713) to the ctrl of a cluster: ctrl mails the role a template mail with attachments.
type award struct {
	Cluster  int32 `json:"cluster"`
	RoleID   int64 `json:"roleid"`
	MailTID  int32 `json:"mail_tid"`
	ItemTID  int32 `json:"item_tid"`
	ItemNum  int32 `json:"item_num"`
	Money    int32 `json:"money"`
	BindCash int32 `json:"bind_cash"`
	Exp      int32 `json:"exp"`
	Cash     int32 `json:"cash"`
}

func sendAward(a award) error {
	mu.Lock()
	var target *conn
	for c := range conns {
		if c.cluster == a.Cluster {
			target = c
		}
	}
	mu.Unlock()
	if target == nil {
		return fmt.Errorf("ctrl of cluster %d is not connected", a.Cluster)
	}
	var w gnet.Writer
	w.I64(a.RoleID)
	w.I32(a.MailTID)
	w.I32(a.ItemTID)
	w.I32(a.ItemNum)
	w.I32(a.Money)
	w.I32(a.BindCash)
	w.I32(a.Exp)
	w.I32(a.Cash)
	return target.send(1713, w.Bytes())
}

var (
	mu    sync.Mutex
	conns = map[*conn]struct{}{}
)

func main() {
	listen := flag.String("listen", "127.0.0.1:34567", "address ctrl's [HestiaClient] connects to")
	logFile := flag.String("log", "./hestia.log", "log file")
	eventsDir := flag.String("events", "./events", "folder for events-YYYY-MM-DD.jsonl")
	keep := flag.Int("keep-days", 14, "days of event files to keep")
	raw := flag.Int("raw", 512, "bytes of each raw message kept as hex in the event file (0 = none)")
	status := flag.String("status", "127.0.0.1:34568", "status page address (JSON summary), empty = off")
	webUser := flag.String("user", "admin", "status page user")
	webPass := flag.String("password", os.Getenv("HESTIA_PASSWORD"), "status page password (or HESTIA_PASSWORD); empty = no login (page is on 127.0.0.1 only)")
	allowAward := flag.Bool("allow-award", false, "enable POST /award on the status address (sends a reward mail through ctrl)")
	debug := flag.Bool("debug", false, "also log every message to the log file")
	pushURL := flag.String("push-url", os.Getenv("HESTIA_PUSH_URL"), "site endpoint for live events, e.g. https://site/api/game/events, or HESTIA_PUSH_URL (empty = off)")
	pushSecret := flag.String("push-secret", os.Getenv("HESTIA_PUSH_SECRET"), "site config 'api' secret (or HESTIA_PUSH_SECRET), the same as the role export uses")
	pushEvery := flag.Duration("push-interval", 10*time.Second, "how often queued events are sent to the site")
	flag.Parse()
	if err := logx.Setup(*logFile, 5, 3, *debug, false); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	rec := hestia.NewRecorder(*eventsDir, *keep, *raw)
	if *pushURL != "" {
		if len(*pushSecret) < 32 {
			logx.Error("-push-url needs the site's api secret (-push-secret or HESTIA_PUSH_SECRET, 32+ chars); pushing is off")
		} else {
			pusher = hestia.NewPusher(*pushURL, *pushSecret, *pushEvery)
			pushStop = make(chan struct{})
			pushDone = make(chan struct{})
			go func() { pusher.Run(pushStop); close(pushDone) }()
			logx.Info("forwarding logins, levels and top-up totals to %s every %s", *pushURL, *pushEvery)
		}
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		logx.Error("listen %s: %v", *listen, err)
		os.Exit(1)
	}
	logx.Info("hestia v2 %s listening on %s, recording events to %s", version, *listen, *eventsDir)
	if *status != "" {
		go func() {
			mux := http.NewServeMux()
			mux.HandleFunc("POST /award", func(w http.ResponseWriter, r *http.Request) {
				if !*allowAward {
					http.Error(w, "award is disabled (start with -allow-award)", http.StatusForbidden)
					return
				}
				if r.Header.Get("X-Requested-With") == "" {
					http.Error(w, "missing X-Requested-With", http.StatusForbidden)
					return
				}
				var a award
				if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&a); err != nil || a.RoleID <= 0 {
					http.Error(w, "bad request: need cluster, roleid, mail_tid and attachments", http.StatusBadRequest)
					return
				}
				if err := sendAward(a); err != nil {
					http.Error(w, err.Error(), http.StatusServiceUnavailable)
					return
				}
				b, _ := json.Marshal(a)
				logx.Info("award sent to ctrl: %s (from %s)", b, r.RemoteAddr)
				w.Write([]byte("sent\n"))
			})
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.Header.Get("Accept"), "text/html") {
					http.Redirect(w, r, "/page", http.StatusFound)
					return
				}
				mu.Lock()
				type cv struct {
					peer    string
					cluster int32
					since   int64
				}
				cl := []cv{}
				for c := range conns {
					cl = append(cl, cv{c.peer, c.cluster, c.since})
				}
				mu.Unlock()
				sort.Slice(cl, func(i, j int) bool { return cl[i].cluster < cl[j].cluster })
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				enc := json.NewEncoder(w)
				enc.SetIndent("", "  ")
				type c struct {
					Peer    string `json:"peer"`
					Cluster int32  `json:"cluster"`
					Since   string `json:"since"`
				}
				var out []c
				for _, x := range cl {
					out = append(out, c{x.peer, x.cluster, time.Unix(x.since, 0).Format("2006-01-02 15:04:05")})
				}
				res := map[string]any{"version": version, "connections": out, "messages": rec.Summary()}
				if pusher != nil {
					res["push"] = pusher.Status()
				}
				enc.Encode(res)
			})
			mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("X-Frame-Options", "DENY")
				w.Write(pageHTML)
			})
			mux.HandleFunc("GET /api/recent", func(w http.ResponseWriter, r *http.Request) {
				n := 300
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				json.NewEncoder(w).Encode(map[string]any{"events": rec.Recent(n), "award_enabled": *allowAward})
			})
			var h http.Handler = mux
			if *webPass != "" {
				h = basicAuth(mux, *webUser, *webPass)
			}
			if err := http.ListenAndServe(*status, h); err != nil {
				logx.Error("status page %s: %v", *status, err)
			}
		}()
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				time.Sleep(time.Second)
				continue
			}
			go serve(c, rec, *debug)
		}
	}()
	go func() {
		t := time.NewTicker(time.Second)
		h := time.NewTicker(time.Hour)
		for {
			select {
			case <-t.C:
				rec.Flush()
			case <-h.C:
				summary(rec)
			}
		}
	}()
	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	ln.Close()
	summary(rec)
	if pusher != nil {
		close(pushStop)
		select {
		case <-pushDone:
		case <-time.After(15 * time.Second):
		}
	}
	rec.Close()
	logx.Info("stopped")
}

func basicAuth(next http.Handler, user, pass string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(u), []byte(user)) != 1 || subtle.ConstantTimeCompare([]byte(p), []byte(pass)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="hestia"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func serve(c net.Conn, rec *hestia.Recorder, debug bool) {
	defer c.Close()
	st := &conn{peer: c.RemoteAddr().String(), cluster: -1, since: time.Now().Unix(), c: c}
	mu.Lock()
	conns[st] = struct{}{}
	mu.Unlock()
	defer func() {
		mu.Lock()
		delete(conns, st)
		mu.Unlock()
	}()
	logx.Info("connection from %s", st.peer)
	buf := make([]byte, 0, 64<<10)
	tmp := make([]byte, 32<<10)
	for {
		n, err := c.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				pt, p, used, ok, perr := gnet.PeekFrame(buf, 16<<20)
				if perr != nil {
					logx.Warn("%s: not a GNET stream (%v), closing", st.peer, perr)
					return
				}
				if !ok {
					break
				}
				ev := rec.Record(st.peer, st.cluster, pt, p)
				if pusher != nil {
					if it, ok := hestia.ItemFrom(ev, time.Now()); ok {
						pusher.Add(it)
					}
				}
				if pt == 1701 && ev.Error == "" {
					if v, ok := ev.Fields["cluster_id"].(int32); ok {
						st.cluster = v
						logx.Info("%s is cluster %d", st.peer, v)
					}
				}
				if ev.Error != "" || ev.Leftover != 0 {
					logx.Warn("%s: %s (%d bytes) decoded with problems: error=%q leftover=%d", st.peer, ev.Name, ev.Size, ev.Error, ev.Leftover)
				}
				if debug {
					b, _ := json.Marshal(ev.Fields)
					logx.Debug("%s cluster %d: %s %s", st.peer, st.cluster, ev.Name, b)
				}
				buf = buf[used:]
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				logx.Warn("%s: %v", st.peer, err)
			}
			logx.Info("%s (cluster %d) disconnected", st.peer, st.cluster)
			return
		}
	}
}

func summary(rec *hestia.Recorder) {
	c := rec.TakeCounts()
	if len(c) == 0 {
		return
	}
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s := ""
	for _, k := range keys {
		s += fmt.Sprintf(" %s=%d", k, c[k])
	}
	logx.Info("messages in the last hour:%s", s)
}
