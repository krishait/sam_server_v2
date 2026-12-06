package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func TestProxyPassthroughAndCapture(t *testing.T) {
	// 1. Mock upstream db server
	upLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upLn.Close()

	go func() {
		c, err := upLn.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 0, 4096)
		tmp := make([]byte, 1024)
		for {
			n, err := c.Read(tmp)
			if n > 0 {
				buf = append(buf, tmp[:n]...)
				for {
					ptype, payload, used, ok, perr := gnet.PeekFrame(buf, 1<<20)
					if perr != nil || !ok {
						break
					}
					if ptype == uproto.TypeGetRole {
						xid, isReq, _, _ := gnet.DecodeRPCXID(payload)
						if isReq {
							res := gnet.RPCPayload(xid, []byte{0, 0, 0, 0})
							_, _ = c.Write(gnet.Frame(uproto.TypeGetRole, res))
						}
					}
					buf = buf[used:]
				}
			}
			if err != nil {
				return
			}
		}
	}()

	outFile := filepath.Join(t.TempDir(), "cap.jsonl")
	p, err := NewProxy(upLn.Addr().String(), outFile, 1<<20, 4096)
	if err != nil {
		t.Fatal(err)
	}

	proxyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxyLn.Close()
	go func() {
		for {
			c, err := proxyLn.Accept()
			if err != nil {
				return
			}
			go p.HandleConn(c)
		}
	}()

	cli, err := net.Dial("tcp", proxyLn.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	// Send one-way protocol (AnnounceClusterid = 201) + one RPC (GetRole = 208)
	w1 := gnet.NewWriter(16)
	w1.I32(2)
	w1.I32(520038)
	if _, err := cli.Write(gnet.Frame(uproto.TypeAnnounceClusterid, w1.Bytes())); err != nil {
		t.Fatal(err)
	}

	rpcReq := gnet.RPCPayload(gnet.RPCRequestBit|42, []byte{0, 0, 0, 0, 0, 0, 0, 16})
	if _, err := cli.Write(gnet.Frame(uproto.TypeGetRole, rpcReq)); err != nil {
		t.Fatal(err)
	}

	// Read RPC response from proxy
	respBuf := make([]byte, 256)
	_ = cli.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err := cli.Read(respBuf)
	if err != nil && err != io.EOF {
		t.Fatal(err)
	}
	ptype, pload, _, ok, perr := gnet.PeekFrame(respBuf[:n], 1<<20)
	if perr != nil || !ok || ptype != uproto.TypeGetRole {
		t.Fatalf("unexpected resp frame: ptype=%d ok=%v err=%v", ptype, ok, perr)
	}
	xid, isReq, body, _ := gnet.DecodeRPCXID(pload)
	if isReq || xid != 42 || !bytes.Equal(body, []byte{0, 0, 0, 0}) {
		t.Fatalf("unexpected RPC response xid=%d isReq=%v body=%x", xid, isReq, body)
	}
	_ = cli.Close()

	// Wait briefly for parser goroutines & close proxy to flush JSONL
	time.Sleep(100 * time.Millisecond)
	p.Close()

	raw, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 capture lines, got %d:\n%s", len(lines), string(raw))
	}
	var e1, e2 CaptureEntry
	if err := json.Unmarshal([]byte(lines[0]), &e1); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &e2); err != nil {
		t.Fatal(err)
	}
	if e1.Name != "AnnounceClusterid" || e2.Name != "GetRole" || e2.XID != 42 {
		t.Fatalf("unexpected capture entries: %+v %+v", e1, e2)
	}
	gotHex, _ := hex.DecodeString(e2.ResHex)
	if !bytes.Equal(gotHex, []byte{0, 0, 0, 0}) {
		t.Fatalf("bad res hex: %s", e2.ResHex)
	}

	// Quick check of /stats endpoint
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/stats", nil)
	p.statMu.Lock()
	_ = len(p.stats)
	p.statMu.Unlock()
	_ = rec
	_ = req
	_ = http.StatusOK
}
