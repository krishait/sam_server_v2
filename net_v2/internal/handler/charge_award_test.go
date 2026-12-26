package handler

import (
	"strings"
	"testing"
	"time"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

func chargeTempl(rows ...string) string {
	names := "id\tname\tpre_activity_id\tinvisible_server_list\topen_time_type\ttime_begin\ttime_end\tdelay\tperiod\taward_cond\taward_cond_param1\taward_cond_param2\tthreshold_list\taward_price_list"
	return "INT\n" + names + "\n" + strings.ReplaceAll(strings.Join(rows, "\n"), " ", "\t") + "\n"
}

func (p *payTestHandler) award(tid int32) *uproto.ChargeAwardInfo {
	_, acc := p.records()
	for i := range acc.ChargeAward {
		if acc.ChargeAward[i].Tid == tid {
			return &acc.ChargeAward[i]
		}
	}
	return nil
}

func TestChargeAwardCount(t *testing.T) {
	p := newPayTest(t, chargeTempl(
		"1 First 0 0 0 0 0 0 0 1 0 0 10,100 0,0",
		"2 After 1 0 0 0 0 0 0 1 0 0 10 0",
		"3 Sum 0 0 0 0 0 0 0 2 0 0 100,300,500 0,0,0",
		"4 Day 0 0 0 0 0 0 0 2 1 0 100,300 0,0",
		"5 Exact 0 0 0 0 0 0 0 2 0 1 60,120 0,0",
		"6 Steps 0 0 0 0 0 0 0 31 0 0 1,2,3 50,60,70",
		"7 Over 0 0 1 2019/01/01-00:00:00 2020/01/01-00:00:00 0 0 2 0 0 1 0",
		"8 New 0 0 3 0 0 0 24 2 0 0 1 0",
	))
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local)
	p.h.Now = func() int32 { return int32(at.Unix()) }
	seedCreate := func(when time.Time) {
		if err := p.st.WriteTx(func(tx *store.Tx) error {
			rb := roleBase(tx, 100001)
			rb.CreateTime = int32(when.Unix())
			return tx.Put("base", uproto.KeyI64(100001), encodeMsg(rb))
		}); err != nil {
			t.Fatal(err)
		}
	}
	seedCreate(at.Add(-time.Hour))
	want := func(tid, value, idx, mask int32) {
		t.Helper()
		ca := p.award(tid)
		if mask < 0 {
			if ca != nil {
				t.Fatalf("activity %d: %+v, want none", tid, ca)
			}
			return
		}
		if ca == nil || ca.AwardValue != value || ca.AwardIdx != idx || ca.AwardMask != mask {
			t.Fatalf("activity %d: %+v, want value %d step %d mask %b", tid, ca, value, idx, mask)
		}
	}
	p.buy(1, 0, 0, 60)
	want(1, 60, 0, 1)
	want(2, 0, 0, -1) // the first activity came with this top-up
	want(3, 60, -1, 0)
	want(4, 60, -1, 0)
	want(5, 60, 0, 1)
	want(6, 60, 0, 1)
	want(7, 0, 0, -1)
	want(8, 60, 0, 1)
	if ca := p.award(8); ca.Roleid != 100001 {
		t.Fatalf("award of a new role: %+v", ca)
	}
	p.buy(1, 0, 0, 300)
	want(1, 60, 0, 1)
	want(2, 300, 0, 1)
	want(3, 360, 1, 3)
	want(4, 360, 1, 3)
	want(5, 60, 0, 1)
	want(6, 60, 0, 1) // one step a day
	at = at.AddDate(0, 0, 1)
	p.buy(1, 0, 0, 100)
	want(3, 460, 1, 3)
	want(4, 100, 0, 1) // a new day
	want(6, 100, 1, 3)
	want(8, 0, 0, -1) // the role is older than a day
	at = at.AddDate(0, 0, 2)
	p.buy(1, 0, 0, 55)
	want(6, 55, 0, 1) // a missed day: from the first step
}

func TestChargeAwardTake(t *testing.T) {
	p := newPayTest(t, chargeTempl("3 Sum 0 0 0 0 0 0 0 2 0 0 100,300,500 0,0,0"))
	p.buy(1, 0, 0, 350)
	vd := uproto.VitalRoleData{Accountid: []byte("acc_mail"), Bag: uproto.RoleBag{Money: 7, NormalCapacity: 2, EquipCapacity: 2, ServantCapacity: 2,
		NormalBackpack: []uproto.RoleItem{{Id: 5, Pos: 0, TotalCount: 1, MaxCount: 1}}}}
	take := func(mask int32, objs ...uproto.AwardObject) *uproto.DBAcceptChargeAwardRes {
		t.Helper()
		p.sess.sent = nil
		raw, err := p.h.onDBAcceptChargeAward(p.sess, 0, encodeMsg(&uproto.DBAcceptChargeAwardReq{Accountid: []byte("acc_mail"), Roleid: 100001,
			ActivityTid: 3, Mask: mask, AwardMoney: 50, AwardBindCash: 9, AwardObjects: objs, Vdata: vd}))
		if err != nil {
			t.Fatal(err)
		}
		var res uproto.DBAcceptChargeAwardRes
		if err := decodeMsg(raw, &res); err != nil {
			t.Fatal(err)
		}
		if len(p.sess.sent) != 1 || p.sess.sent[0].ptype != uproto.TypeChargeAwardNotify {
			t.Fatalf("sent %v", p.sess.sent)
		}
		return &res
	}
	if res := take(4, uproto.AwardObject{Tid: 8, Count: 1}); res.Retcode != errNoChargeAward {
		t.Fatalf("a step not reached: %+v", res)
	}
	if res := take(1, uproto.AwardObject{Tid: 8, Count: 1}, uproto.AwardObject{Tid: 9, Count: 1}); res.Retcode != errMailBagFullNormal || p.award(3).AwardMask != 3 {
		t.Fatalf("a full bag: %+v", res)
	}
	res := take(1, uproto.AwardObject{Tid: 8, Count: 20})
	if b := res.Vdata.Bag; res.Retcode != 0 || b.Money != 57 || b.BindCash != 9 || len(b.NormalBackpack) != 1 || b.NormalBackpack[0].Id != 8 ||
		b.NormalBackpack[0].Pos != 1 || b.NormalBackpack[0].TotalCount != 20 || b.NormalBackpack[0].Proctype != awardItemProc {
		t.Fatalf("taken: %+v", res)
	}
	if p.award(3).AwardMask != 2 {
		t.Fatalf("left %+v", p.award(3))
	}
	if res := take(1); res.Retcode != errNoChargeAward {
		t.Fatalf("taken twice: %+v", res)
	}
}

func TestPayWeekBegin(t *testing.T) {
	mon := time.Date(2026, 12, 7, 5, 0, 0, 0, time.Local).Unix()
	for _, h := range []int64{0, 24, 6*24 + 18, 7*24 - 1} {
		if got := payWeekBegin(mon + h*3600); got != mon {
			t.Errorf("%d h: %d, want %d", h, got, mon)
		}
	}
	if got := payWeekBegin(mon - 3600); got != mon-7*86400 {
		t.Errorf("monday 04:00: %d", got)
	}
}

func TestChargeAwardFirstExactMail(t *testing.T) {
	p := newPayTest(t, chargeTempl("371 FirstCharge6Yuan 0 0 0 0 0 0 0 1 1 6395 70 0"))
	if _, _, mail := p.buy(1, 0, 0, 50); mail != nil {
		t.Fatalf("non-exact amount sent mail: %+v", mail)
	}
	_, _, mail := p.buy(1, 0, 0, 70)
	if mail == nil || mail.MailTid != 6395 || len(mail.PlayerList) != 1 || mail.PlayerList[0] != 100001 {
		t.Fatalf("exact first charge mail unexpected: %+v", mail)
	}
	if _, _, mail := p.buy(1, 0, 0, 70); mail != nil {
		t.Fatalf("second exact charge sent duplicate mail: %+v", mail)
	}
}
