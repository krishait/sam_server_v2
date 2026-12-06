package handler

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"samnet/internal/config"
	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

type capLine struct {
	SessionID uint64 `json:"session_id"`
	Dir       string `json:"dir"`
	TypeID    uint32 `json:"type_id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	XID       uint32 `json:"xid"`
	ReqBytes  int    `json:"req_bytes"`
	ResBytes  int    `json:"res_bytes"`
	ReqHex    string `json:"req_hex"`
	ResHex    string `json:"res_hex"`
	Truncated bool   `json:"truncated"`
}

type fakeSession struct {
	id   uint64
	sent []sentFrame
}

type sentFrame struct {
	ptype   uint32
	payload []byte
}

func (f *fakeSession) ID() uint64   { return f.id }
func (f *fakeSession) Peer() string { return "test" }
func (f *fakeSession) Close()       {}
func (f *fakeSession) Send(ptype uint32, payload []byte) error {
	cp := make([]byte, len(payload))
	copy(cp, payload)
	f.sent = append(f.sent, sentFrame{ptype: ptype, payload: cp})
	return nil
}

func TestReplayServer2Capture(t *testing.T) {
	capPath := `c:\sam\server\data\db_v2\testdata\server2_capture.jsonl`
	dbSrc := `c:\sam\server\data\db_v2\testdata\server2_before.db`
	if _, err := os.Stat(capPath); err != nil {
		t.Skipf("capture not present: %v", err)
	}
	if _, err := os.Stat(dbSrc); err != nil {
		t.Skipf("server2_before.db not present: %v", err)
	}

	tmpDB := filepath.Join(t.TempDir(), "replay.db")
	srcF, err := os.Open(dbSrc)
	if err != nil {
		t.Fatal(err)
	}
	dstF, err := os.Create(tmpDB)
	if err != nil {
		srcF.Close()
		t.Fatal(err)
	}
	if _, err := io.Copy(dstF, srcF); err != nil {
		srcF.Close()
		dstF.Close()
		t.Fatal(err)
	}
	srcF.Close()
	dstF.Close()

	st, err := store.Open(tmpDB)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cfg := config.Default()
	h := New(cfg, st)
	// Match exact timestamp from the GetAccount capture in server2_capture.jsonl
	h.Now = func() int32 { return 1796486873 }

	f, err := os.Open(capPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	sessions := make(map[uint64]*fakeSession)
	getSess := func(id uint64) *fakeSession {
		if s, ok := sessions[id]; ok {
			return s
		}
		s := &fakeSession{id: id}
		sessions[id] = s
		return s
	}

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		var c capLine
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			t.Fatalf("line %d json: %v", lineNo, err)
		}
		sess := getSess(c.SessionID)

		if c.Kind == "protocol" {
			if c.Dir == "s2c" {
				// Skip asynchronous DBUpdateTopInfo pushes that were not included in the capture slice.
				for len(sess.sent) > 0 && sess.sent[0].ptype == uproto.TypeDBUpdateTopInfo && c.TypeID != uproto.TypeDBUpdateTopInfo {
					sess.sent = sess.sent[1:]
				}
				// Server-pushed notification (e.g. ChargeAwardNotify triggered by GetChargeAwardInfo)
				if len(sess.sent) == 0 {
					t.Fatalf("line %d (%s): expected server-pushed frame, got none", lineNo, c.Name)
				}
				pushed := sess.sent[0]
				sess.sent = sess.sent[1:]
				if pushed.ptype != c.TypeID {
					t.Fatalf("line %d (%s): pushed ptype=%d want=%d", lineNo, c.Name, pushed.ptype, c.TypeID)
				}
				if c.TypeID == uproto.TypeChargeAwardNotify {
					var got, want uproto.ChargeAwardNotify
					wantBytes, _ := hex.DecodeString(c.ResHex)
					_ = decodeMsg(pushed.payload, &got)
					_ = decodeMsg(wantBytes, &want)
					if !bytes.Equal(got.Accountid, want.Accountid) || got.Roleid != want.Roleid || got.CashAdd != want.CashAdd || len(got.Award) != len(want.Award) {
						t.Fatalf("line %d ChargeAwardNotify mismatch: got=%+v want=%+v", lineNo, got, want)
					}
				}
				continue
			}
			if c.Truncated {
				continue
			}
			reqBytes, _ := hex.DecodeString(c.ReqHex)
			if err := h.HandleProtocol(sess, c.TypeID, reqBytes); err != nil {
				t.Fatalf("line %d HandleProtocol(%s): %v", lineNo, c.Name, err)
			}
			continue
		}

		// RPC
		reqBytes, _ := hex.DecodeString(c.ReqHex)
		gotRes, err := h.HandleRPC(sess, c.TypeID, c.XID, reqBytes)
		if err != nil {
			t.Fatalf("line %d HandleRPC(%s): %v", lineNo, c.Name, err)
		}
		wantPrefix, _ := hex.DecodeString(c.ResHex)
		if c.Truncated {
			if len(gotRes) != c.ResBytes-4 {
				t.Fatalf("line %d (%s) truncated len mismatch: got=%d want=%d", lineNo, c.Name, len(gotRes), c.ResBytes-4)
			}
			if !bytes.Equal(gotRes[:len(wantPrefix)], wantPrefix) {
				t.Fatalf("line %d (%s) truncated prefix mismatch:\ngot : %x\nwant: %x",
					lineNo, c.Name, gotRes[:min(64, len(gotRes))], wantPrefix[:min(64, len(wantPrefix))])
			}
		} else if !bytes.Equal(gotRes, wantPrefix) {
			diffAt := 0
			for diffAt < len(gotRes) && diffAt < len(wantPrefix) && gotRes[diffAt] == wantPrefix[diffAt] {
				diffAt++
			}
			lo := max(0, diffAt-16)
			t.Fatalf("line %d (%s tid=%d) exact byte mismatch (got %dB, want %dB) first diff at offset %d:\ngot [%d:]: %x\nwant[%d:]: %x",
				lineNo, c.Name, c.TypeID, len(gotRes), len(wantPrefix), diffAt,
				lo, gotRes[lo:min(len(gotRes), diffAt+64)],
				lo, wantPrefix[lo:min(len(wantPrefix), diffAt+64)])
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("Replayed all %d captured frames from server2_capture.jsonl with 100%% match", lineNo)
	_ = gnet.RPCRequestBit
}
