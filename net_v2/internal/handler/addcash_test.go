package handler

import (
	"testing"

	"samnet/internal/uproto"
)

func lastAddCashRe(t *testing.T, s *fakeSession) (uproto.AddCashRe, bool) {
	t.Helper()
	var re uproto.AddCashRe
	gotNotify := false
	found := false
	for _, f := range s.sent {
		switch f.ptype {
		case uproto.TypeAddCashRe:
			re = uproto.AddCashRe{}
			if err := decodeMsg(f.payload, &re); err != nil {
				t.Fatal(err)
			}
			found = true
		case uproto.TypeCashNotify:
			gotNotify = true
		}
	}
	if !found {
		t.Fatal("no AddCash_Re sent")
	}
	s.sent = nil
	return re, gotNotify
}

// Billing v2 probes a new account with sn 0, learns want_sn from -19,
// then resends with that sn. A repeat of a delivered sn must not add cash twice.
func TestAddCashSerialProtocol(t *testing.T) {
	_, h, sess := openMailTestHandler(t)
	send := func(sn, cash int32) {
		if err := h.HandleProtocol(sess, uproto.TypeAddCash, encodeMsg(&uproto.AddCash{
			Accountid: []byte("acc_mail"), Sn: sn, Cash: cash, Cents: cash, OrderId: []byte("o"),
		})); err != nil {
			t.Fatal(err)
		}
	}

	send(0, 100)
	re, notify := lastAddCashRe(t, sess)
	if re.Retcode != errAddCashSN || re.WantSn != 1 || notify {
		t.Fatalf("probe: %+v notify=%v", re, notify)
	}

	send(1, 100)
	re, notify = lastAddCashRe(t, sess)
	if re.Retcode != 0 || re.WantSn != 1 || re.Sn != 1 || !notify {
		t.Fatalf("deliver: %+v notify=%v", re, notify)
	}

	send(1, 100) // duplicate
	re, notify = lastAddCashRe(t, sess)
	if re.Retcode != errAddCashSN || re.WantSn != 2 || notify {
		t.Fatalf("duplicate: %+v notify=%v", re, notify)
	}

	send(2, 50)
	var n uproto.CashNotify
	for _, f := range sess.sent {
		if f.ptype == uproto.TypeCashNotify {
			_ = decodeMsg(f.payload, &n)
		}
	}
	if n.CashAdd != 150 || n.CashDelta != 50 {
		t.Fatalf("notify: %+v", n)
	}
	re, _ = lastAddCashRe(t, sess)
	if re.Retcode != 0 || re.WantSn != 2 {
		t.Fatalf("second: %+v", re)
	}
}

func TestAddCashHistoryLogged(t *testing.T) {
	st, h, sess := openMailTestHandler(t)
	for _, sn := range []int32{0, 1, 1} {
		if err := h.HandleProtocol(sess, uproto.TypeAddCash, encodeMsg(&uproto.AddCash{
			Accountid: []byte("acc_mail"), Sn: sn, Cash: 70, Cents: 70, OrderId: []byte("ord9"),
		})); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := st.AddCashLog("acc_mail", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("want 3 rows, got %d", len(rows))
	}
	// newest first: duplicate (-19), delivered (0), probe (-19)
	if rows[0].Retcode != errAddCashSN || rows[1].Retcode != 0 || rows[1].CashAddAfter != 70 || rows[2].Retcode != errAddCashSN || rows[1].OrderID != "ord9" {
		t.Fatalf("rows: %+v", rows)
	}
}
