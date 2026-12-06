package ctrl

import (
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"samnet/internal/config"
	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/handler"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// fakeBilling plays the billing side: ctrl connects to it, it sends AddCash
// and records what ctrl sends back.
type fakeBilling struct {
	mu   sync.Mutex
	sess gnetsrv.Session
	got  []struct {
		t uint32
		p []byte
	}
}

func (f *fakeBilling) HandleProtocol(s gnetsrv.Session, t uint32, p []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sess = s
	cp := append([]byte(nil), p...)
	f.got = append(f.got, struct {
		t uint32
		p []byte
	}{t, cp})
	return nil
}
func (f *fakeBilling) HandleRPC(gnetsrv.Session, uint32, uint32, []byte) ([]byte, error) {
	return nil, nil
}
func (f *fakeBilling) OnDisconnect(gnetsrv.Session) {}

func (f *fakeBilling) waitRe(t *testing.T) uproto.AddCashRe {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		for i, g := range f.got {
			if g.t == uproto.TypeAddCashRe {
				f.got = append(f.got[:i], f.got[i+1:]...)
				f.mu.Unlock()
				var re uproto.AddCashRe
				if err := re.Decode(gnet.NewReader(g.p)); err != nil {
					t.Fatal(err)
				}
				return re
			}
		}
		f.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no AddCash_Re reached billing")
	return uproto.AddCashRe{}
}

func freeAddr(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := ln.Addr().String()
	_ = ln.Close()
	return a
}

func TestAddCashBillingCtrlDBChain(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "cash.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	dbAddr := freeAddr(t)
	dbSrv := &gnetsrv.Server{Disp: handler.New(config.Default(), st), MaxFrame: 16 << 20}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	defer dbSrv.Close()

	fb := &fakeBilling{}
	billAddr := freeAddr(t)
	billSrv := &gnetsrv.Server{Disp: fb, MaxFrame: 16 << 20}
	if err := billSrv.Listen(billAddr); err != nil {
		t.Fatal(err)
	}
	defer billSrv.Close()

	cCfg := DefaultConfig()
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = dbAddr
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = billAddr
	cCfg.HestiaAddr = ""
	srv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// ctrl announces itself to billing on connect; wait for the session.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		fb.mu.Lock()
		ok := fb.sess != nil
		fb.mu.Unlock()
		if ok && srv.db.Connected() {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	fb.mu.Lock()
	sess := fb.sess
	fb.mu.Unlock()
	if sess == nil || !srv.db.Connected() {
		t.Fatal("ctrl not connected to billing/db")
	}

	send := func(sn int32) {
		if err := sess.Send(uproto.TypeAddCash, encodeMsgForTest(&uproto.AddCash{
			Accountid: []byte("acc_x"), Sn: sn, Cash: 300, Cents: 300, OrderId: []byte("6911"),
		})); err != nil {
			t.Fatal(err)
		}
	}

	send(0) // probe
	if re := fb.waitRe(t); re.Retcode != -19 || re.WantSn != 1 {
		t.Fatalf("probe: %+v", re)
	}
	send(1)
	if re := fb.waitRe(t); re.Retcode != 0 || re.Sn != 1 || re.WantSn != 1 {
		t.Fatalf("deliver: %+v", re)
	}
}
