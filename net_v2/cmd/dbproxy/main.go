// Command dbproxy is a transparent TCP proxy between ctrl/gs and the legacy `db` service.
// It forwards all bytes unmodified while teeing GNET frames to a JSONL capture file and exposing /stats.
package main

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

type CaptureEntry struct {
	TS        string `json:"ts"`
	SessionID uint64 `json:"session_id"`
	Peer      string `json:"peer"`
	Dir       string `json:"dir"`
	TypeID    uint32 `json:"type_id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	XID       uint32 `json:"xid,omitempty"`
	LatencyUS int64  `json:"latency_us,omitempty"`
	ReqBytes  int    `json:"req_bytes,omitempty"`
	ResBytes  int    `json:"res_bytes,omitempty"`
	ReqHex    string `json:"req_hex,omitempty"`
	ResHex    string `json:"res_hex,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

type ProtoStat struct {
	TypeID     uint32 `json:"type_id"`
	Name       string `json:"name"`
	Count      uint64 `json:"count"`
	TotalBytes uint64 `json:"total_bytes"`
	MaxLatUS   int64  `json:"max_lat_us"`
	AvgLatUS   int64  `json:"avg_lat_us"`
	sumLatUS   int64
}

type Proxy struct {
	upstreamAddr  string
	maxFrame      uint32
	maxPayloadLog int

	nextSessID atomic.Uint64
	activeSess atomic.Int64

	logMu sync.Mutex
	logW  *bufio.Writer
	logF  *os.File

	statMu   sync.Mutex
	stats    map[uint32]*ProtoStat
	unknowns map[uint32]uint64
}

func NewProxy(upstreamAddr, outPath string, maxFrame uint32, maxPayloadLog int) (*Proxy, error) {
	if outPath != "" {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return nil, err
		}
		p := &Proxy{
			upstreamAddr:  upstreamAddr,
			maxFrame:      maxFrame,
			maxPayloadLog: maxPayloadLog,
			logF:          f,
			logW:          bufio.NewWriterSize(f, 64<<10),
			stats:         make(map[uint32]*ProtoStat),
			unknowns:      make(map[uint32]uint64),
		}
		go p.flushLoop()
		return p, nil
	}
	return &Proxy{
		upstreamAddr:  upstreamAddr,
		maxFrame:      maxFrame,
		maxPayloadLog: maxPayloadLog,
		stats:         make(map[uint32]*ProtoStat),
		unknowns:      make(map[uint32]uint64),
	}, nil
}

func (p *Proxy) flushLoop() {
	t := time.NewTicker(1 * time.Second)
	defer t.Stop()
	for range t.C {
		p.logMu.Lock()
		if p.logW != nil {
			_ = p.logW.Flush()
		}
		p.logMu.Unlock()
	}
}

func (p *Proxy) Close() {
	p.logMu.Lock()
	defer p.logMu.Unlock()
	if p.logW != nil {
		_ = p.logW.Flush()
	}
	if p.logF != nil {
		_ = p.logF.Close()
	}
}

func (p *Proxy) writeEntry(e CaptureEntry) {
	if p.logW == nil {
		return
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	p.logMu.Lock()
	_, _ = p.logW.Write(b)
	_ = p.logW.WriteByte('\n')
	p.logMu.Unlock()
}

func (p *Proxy) recordStat(ptype uint32, bytesLen int, latUS int64) {
	p.statMu.Lock()
	defer p.statMu.Unlock()
	nm := uproto.NameByID(ptype)
	if nm == "" {
		nm = "UNKNOWN"
		p.unknowns[ptype]++
	}
	st, ok := p.stats[ptype]
	if !ok {
		st = &ProtoStat{TypeID: ptype, Name: nm}
		p.stats[ptype] = st
	}
	st.Count++
	st.TotalBytes += uint64(bytesLen)
	if latUS > 0 {
		st.sumLatUS += latUS
		if latUS > st.MaxLatUS {
			st.MaxLatUS = latUS
		}
		st.AvgLatUS = st.sumLatUS / int64(st.Count)
	}
}

func (p *Proxy) encodeHex(b []byte) (string, bool) {
	if p.maxPayloadLog > 0 && len(b) > p.maxPayloadLog {
		return hex.EncodeToString(b[:p.maxPayloadLog]), true
	}
	return hex.EncodeToString(b), false
}

type pendingRPC struct {
	ts       time.Time
	typeID   uint32
	reqBytes int
	reqHex   string
	trunc    bool
}

func (p *Proxy) HandleConn(cli net.Conn) {
	sid := p.nextSessID.Add(1)
	peer := cli.RemoteAddr().String()
	p.activeSess.Add(1)
	defer p.activeSess.Add(-1)

	up, err := net.DialTimeout("tcp", p.upstreamAddr, 5*time.Second)
	if err != nil {
		log.Printf("[sess %d] dial upstream %s failed: %v", sid, p.upstreamAddr, err)
		_ = cli.Close()
		return
	}
	log.Printf("[sess %d] %s -> %s connected", sid, peer, p.upstreamAddr)

	type streamChunk struct {
		dir  string
		data []byte
	}
	pending := make(map[uint64]pendingRPC) // key: (uint64(typeID)<<32) | uint64(xid)
	evCh := make(chan streamChunk, 1024)
	var parserWG sync.WaitGroup
	parserWG.Add(1)

	go func() {
		defer parserWG.Done()
		var c2sBuf, s2cBuf []byte
		for ev := range evCh {
			var buf *[]byte
			if ev.dir == "c2s" {
				buf = &c2sBuf
			} else {
				buf = &s2cBuf
			}
			*buf = append(*buf, ev.data...)
			for {
				ptype, payload, used, ok, perr := gnet.PeekFrame(*buf, p.maxFrame)
				if perr != nil {
					log.Printf("[sess %d %s] PeekFrame error: %v", sid, ev.dir, perr)
					*buf = nil
					break
				}
				if !ok {
					break
				}
				nm := uproto.NameByID(ptype)
				if nm == "" {
					nm = "UNKNOWN"
				}
				if uproto.IsRPC(ptype) {
					xid, isReq, body, xerr := gnet.DecodeRPCXID(payload)
					if xerr == nil {
						key := (uint64(ptype) << 32) | uint64(xid)
						if isReq {
							h, tr := p.encodeHex(body)
							pending[key] = pendingRPC{
								ts:       time.Now(),
								typeID:   ptype,
								reqBytes: len(payload),
								reqHex:   h,
								trunc:    tr,
							}
						} else {
							req, found := pending[key]
							if found {
								delete(pending, key)
							}
							resHex, tr := p.encodeHex(body)
							var latUS int64
							if found {
								latUS = time.Since(req.ts).Microseconds()
							}
							p.recordStat(ptype, req.reqBytes+len(payload), latUS)
							p.writeEntry(CaptureEntry{
								TS:        time.Now().UTC().Format(time.RFC3339Nano),
								SessionID: sid,
								Peer:      peer,
								Dir:       "rpc",
								TypeID:    ptype,
								Name:      nm,
								Kind:      "rpc",
								XID:       xid,
								LatencyUS: latUS,
								ReqBytes:  req.reqBytes,
								ResBytes:  len(payload),
								ReqHex:    req.reqHex,
								ResHex:    resHex,
								Truncated: req.trunc || tr,
							})
						}
					}
				} else {
					h, tr := p.encodeHex(payload)
					p.recordStat(ptype, len(payload), 0)
					entry := CaptureEntry{
						TS:        time.Now().UTC().Format(time.RFC3339Nano),
						SessionID: sid,
						Peer:      peer,
						Dir:       ev.dir,
						TypeID:    ptype,
						Name:      nm,
						Kind:      "protocol",
						Truncated: tr,
					}
					if ev.dir == "c2s" {
						entry.ReqBytes = len(payload)
						entry.ReqHex = h
					} else {
						entry.ResBytes = len(payload)
						entry.ResHex = h
					}
					p.writeEntry(entry)
				}
				*buf = (*buf)[used:]
			}
			if len(*buf) == 0 && cap(*buf) > 1<<20 {
				*buf = nil
			}
		}
	}()

	pump := func(dir string, dst net.Conn, src net.Conn) {
		buf := make([]byte, 32<<10)
		for {
			n, rerr := src.Read(buf)
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				select {
				case evCh <- streamChunk{dir: dir, data: cp}:
				default:
					// Never block forwarding if capture consumer lags
				}
				if _, werr := dst.Write(buf[:n]); werr != nil {
					return
				}
			}
			if rerr != nil {
				if !errors.Is(rerr, io.EOF) && !errors.Is(rerr, net.ErrClosed) {
					log.Printf("[sess %d] pump err: %v", sid, rerr)
				}
				return
			}
		}
	}

	var pumpWG sync.WaitGroup
	pumpWG.Add(2)
	go func() {
		defer pumpWG.Done()
		pump("c2s", up, cli)
		_ = up.Close()
		_ = cli.Close()
	}()
	go func() {
		defer pumpWG.Done()
		pump("s2c", cli, up)
		_ = cli.Close()
		_ = up.Close()
	}()
	pumpWG.Wait()
	close(evCh)
	parserWG.Wait()
	log.Printf("[sess %d] closed", sid)
}

func (p *Proxy) ServeStats(addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		p.statMu.Lock()
		list := make([]ProtoStat, 0, len(p.stats))
		for _, s := range p.stats {
			list = append(list, *s)
		}
		unk := make(map[uint32]uint64, len(p.unknowns))
		for k, v := range p.unknowns {
			unk[k] = v
		}
		p.statMu.Unlock()

		sort.Slice(list, func(i, j int) bool { return list[i].Count > list[j].Count })
		resp := map[string]any{
			"active_sessions": p.activeSess.Load(),
			"total_sessions":  p.nextSessID.Load(),
			"protocols":       list,
			"unknown_ids":     unk,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	srv := &http.Server{Addr: addr, Handler: mux}
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("stats server error: %v", err)
	}
}

func main() {
	listenAddr := flag.String("listen", "127.0.0.1:31400", "Listen TCP address for ctrl/gs")
	upstreamAddr := flag.String("upstream", "127.0.0.1:31401", "Upstream legacy db address")
	outPath := flag.String("out", "captures/server2.jsonl", "Output JSONL capture file")
	statsAddr := flag.String("stats", "127.0.0.1:31409", "HTTP /stats address (empty to disable)")
	maxFrame := flag.Uint("max-frame", 16<<20, "Max GNET frame size")
	maxPayloadLog := flag.Int("max-payload-log", 65536, "Max payload bytes to hex-encode per line (0=unlimited)")
	flag.Parse()

	p, err := NewProxy(*upstreamAddr, *outPath, uint32(*maxFrame), *maxPayloadLog)
	if err != nil {
		log.Fatalf("NewProxy: %v", err)
	}
	defer p.Close()

	if *statsAddr != "" {
		go p.ServeStats(*statsAddr)
		log.Printf("dbproxy stats listening on http://%s/stats", *statsAddr)
	}

	ln, err := net.Listen("tcp", *listenAddr)
	if err != nil {
		log.Fatalf("Listen(%s): %v", *listenAddr, err)
	}
	log.Printf("dbproxy listening on %s -> %s (capture: %s)", *listenAddr, *upstreamAddr, *outPath)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		_ = ln.Close()
	}()

	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				break
			}
			log.Printf("Accept: %v", err)
			continue
		}
		if tc, ok := c.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		go p.HandleConn(c)
	}
}
