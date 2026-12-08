package handler

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

type payTestHandler struct {
	t    *testing.T
	st   *store.Store
	h    *Handler
	sess *fakeSession
	sn   int32
}

func newPayTest(t *testing.T, templ string) *payTestHandler {
	t.Helper()
	st, h, sess := openMailTestHandler(t)
	path := filepath.Join(t.TempDir(), "act_templ.txt")
	if templ != "" {
		if err := os.WriteFile(path, []byte(templ), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h.Cfg.ActTempl = path
	h.Cfg.DataDir = t.TempDir()
	h.Cfg.DBPath = filepath.Join(t.TempDir(), "x.db")
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local).Unix()
	h.Now = func() int32 { return int32(now) }
	return &payTestHandler{t: t, st: st, h: h, sess: sess}
}

// buy sends one AddCash and returns the PayActivityNotify (nil if none) and
// whether a ChargeAwardNotify went out.
func (p *payTestHandler) buy(goodsType, tid, idx, cash int32) (*uproto.PayActivityNotify, bool, *uproto.DBCallSendTemplateMail) {
	p.t.Helper()
	p.sn++
	p.sess.sent = nil
	if err := p.h.HandleProtocol(p.sess, uproto.TypeAddCash, encodeMsg(&uproto.AddCash{
		Accountid: []byte("acc_mail"), Sn: p.sn, GoodsType: goodsType, ActivityTid: tid, ActivityIdx: idx,
		Cash: cash, OrderId: []byte("o"), Roleid: 100001,
	})); err != nil {
		p.t.Fatal(err)
	}
	var pay *uproto.PayActivityNotify
	var mail *uproto.DBCallSendTemplateMail
	awards := false
	ok := false
	for _, f := range p.sess.sent {
		switch f.ptype {
		case uproto.TypePayActivityNotify:
			pay = &uproto.PayActivityNotify{}
			if err := decodeMsg(f.payload, pay); err != nil {
				p.t.Fatal(err)
			}
		case uproto.TypeChargeAwardNotify:
			awards = true
		case uproto.TypeDBCallSendTemplateMail:
			mail = &uproto.DBCallSendTemplateMail{}
			_ = decodeMsg(f.payload, mail)
		case uproto.TypeAddCashRe:
			var re uproto.AddCashRe
			_ = decodeMsg(f.payload, &re)
			if re.Retcode != uproto.ErrSuccess {
				p.t.Fatalf("AddCash_Re retcode %d", re.Retcode)
			}
			ok = true
		}
	}
	if !ok {
		p.t.Fatal("no AddCash_Re")
	}
	return pay, awards, mail
}

func (p *payTestHandler) records() ([]uproto.RoleActivityRecord, uproto.Account) {
	p.t.Helper()
	var rd uproto.RoleDetail
	var acc uproto.Account
	_ = p.st.ReadTx(func(tx *store.Tx) error {
		if raw, ok, _ := tx.Get("detail", uproto.KeyI64(100001)); ok {
			_ = decodeMsg(raw, &rd)
		}
		if raw, ok, _ := tx.Get("account", uproto.KeyOctets([]byte("acc_mail"))); ok {
			_ = decodeMsg(raw, &acc)
		}
		return nil
	})
	return rd.RoleActivityRecord, acc
}

// Without act_templ.txt the built-in MonthlyCard 14 / WeekCard 32 work:
// a record from today's 05:00, PayActivityNotify, a second card queued
// after the first one, and no charge award entry for a card.
func TestPayActivityCardsBuiltin(t *testing.T) {
	p := newPayTest(t, "")
	day := int32(payDailyBegin(int64(p.h.Now())))

	pay, awards, _ := p.buy(0, 14, 0, 500)
	if pay == nil || pay.Roleid != 100001 || pay.ActivityTid != 14 || pay.ActivityIndex != 0 || pay.RecordTime != day {
		t.Fatalf("month card notify %+v, want time %d", pay, day)
	}
	if !awards {
		t.Fatal("no ChargeAwardNotify after AddCash")
	}
	pay, _, _ = p.buy(0, 14, 0, 500)
	if pay == nil || pay.RecordTime != day+payCardMonth {
		t.Fatalf("second month card %+v, want %d", pay, day+payCardMonth)
	}
	pay, _, _ = p.buy(0, 32, 0, 120)
	if pay == nil || pay.ActivityTid != 32 || pay.RecordTime != day {
		t.Fatalf("week card %+v", pay)
	}
	pay, _, _ = p.buy(0, 32, 0, 120)
	if pay == nil || pay.RecordTime != day+payCardWeek {
		t.Fatalf("second week card %+v", pay)
	}
	recs, acc := p.records()
	if len(recs) != 4 {
		t.Fatalf("records %+v", recs)
	}
	if acc.CashAdd != 1240 {
		t.Fatalf("cash_add %d", acc.CashAdd)
	}
	for _, ca := range acc.ChargeAward {
		if ca.Tid == 14 || ca.Tid == 32 {
			t.Fatalf("card kept as charge award: %+v", acc.ChargeAward)
		}
	}

	// Plain topazes (goods_type 1) never touch the activity records.
	if pay, _, _ := p.buy(1, 97, 0, 7500); pay != nil {
		t.Fatalf("topazes gave %+v", pay)
	}
	// Unknown activity: cash only.
	if pay, _, _ := p.buy(0, 999, 0, 10); pay != nil {
		t.Fatalf("unknown activity gave %+v", pay)
	}
	if recs, _ := p.records(); len(recs) != 4 {
		t.Fatalf("records changed: %+v", recs)
	}
}

const payTestTempl = "INT\tSTRING\tINT\tINT\tSTRING\tINT\tINT\tINT\tSTRING\tSTRING\tINT\tINT\tINT\tINT\tINT\tINT\tARRAY\n" +
	"id\tname\tversion\tpre_activity_id\tinvisible_server_list\tvisible_server\tvisible_role\topen_time_type\ttime_begin\ttime_end\tdelay\tperiod\taward_cond\taward_cond_param1\taward_cond_param2\taward_cond_param3\tthreshold_list\r\n" +
	"14\tMonthlyCard\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t12\t0\t0\t0\t1\r\n" +
	"50\tOnce\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t5\t0\t0\t0\t1\r\n" +
	"63\tOldPack\t0\t0\t0\t0\t0\t1\t2019/01/01-00:00:00\t2020/01/01-00:00:00\t0\t0\t11\t1\t0\t0\t1\r\n" +
	"64\tMailPack\t0\t0\t0\t0\t0\t1\t2026/12/01-05:00:00\t2026/12/31-05:00:00\t0\t0\t11\t1\t0\t0\t10449,10450\r\n" +
	"65\tHidden\t0\t0\t2,7\t0\t0\t0\t0\t0\t0\t0\t5\t0\t0\t0\t1\r\n" +
	"66\tCharge\t0\t0\t0\t0\t0\t0\t0\t0\t0\t0\t1\t0\t0\t0\t1\r\n"

// With act_templ.txt: a one-time pack is refused the second time, an expired
// pack and a pack hidden on this cluster give nothing, cond 11/1 sends the
// template mail, a charge activity is no pay activity.
func TestPayActivityTemplFile(t *testing.T) {
	p := newPayTest(t, payTestTempl)
	p.h.Cfg.ClusterID = 2

	if pay, _, _ := p.buy(0, 50, 0, 10); pay == nil || pay.ActivityTid != 50 || pay.RecordTime != 0 {
		t.Fatalf("once pack %+v", pay)
	}
	if pay, _, _ := p.buy(0, 50, 0, 10); pay != nil {
		t.Fatalf("once pack bought twice: %+v", pay)
	}
	if pay, _, _ := p.buy(0, 50, 1, 10); pay == nil {
		t.Fatal("other index of the once pack refused")
	}
	if pay, _, mail := p.buy(0, 63, 0, 10); pay != nil || mail != nil {
		t.Fatalf("expired pack %+v %+v", pay, mail)
	}
	pay, _, mail := p.buy(0, 64, 1, 10)
	if pay != nil || mail == nil || mail.MailTid != 10450 || len(mail.PlayerList) != 1 || mail.PlayerList[0] != 100001 {
		t.Fatalf("mail pack %+v %+v", pay, mail)
	}
	if pay, _, _ := p.buy(0, 65, 0, 10); pay != nil {
		t.Fatalf("hidden pack %+v", pay)
	}
	if pay, _, _ := p.buy(0, 66, 0, 10); pay != nil {
		t.Fatalf("charge activity %+v", pay)
	}
	recs, acc := p.records()
	if len(recs) != 2 {
		t.Fatalf("records %+v", recs)
	}
	found := false
	for _, ca := range acc.ChargeAward {
		if ca.Tid == 50 {
			t.Fatal("pay activity kept as charge award")
		}
		if ca.Tid == 66 {
			found = true
		}
	}
	if !found {
		t.Fatalf("charge activity 66 missing from charge awards: %+v", acc.ChargeAward)
	}
}

func TestPayDailyBegin(t *testing.T) {
	at := func(h int) int64 { return time.Date(2026, 12, 8, h, 30, 0, 0, time.Local).Unix() }
	five := time.Date(2026, 12, 8, 5, 0, 0, 0, time.Local).Unix()
	if got := payDailyBegin(at(12)); got != five {
		t.Fatalf("12:30 -> %d, want %d", got, five)
	}
	if got := payDailyBegin(at(4)); got != five-86400 {
		t.Fatalf("04:30 -> %d, want %d", got, five-86400)
	}
}
