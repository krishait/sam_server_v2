package gogs

import (
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// TestCash: spending cash and bind cash, a top-up from ctrl, what PutRole
// gets and the records logd gets.
func TestCash(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	recs := make(chan uproto.RemoteLog, 100)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		var buf []byte
		tmp := make([]byte, 4096)
		for {
			n, err := c.Read(tmp)
			buf = append(buf, tmp[:n]...)
			for {
				id, body, used, ok, _ := gnet.PeekFrame(buf, maxFrame)
				if !ok {
					break
				}
				var m uproto.RemoteLog
				if id == uproto.TypeRemoteLog && m.Decode(gnet.NewReader(body)) == nil {
					recs <- m
				}
				buf = buf[used:]
			}
			if err != nil {
				return
			}
		}
	}()
	rec := func(prio int32, parts ...string) {
		t.Helper()
		select {
		case m := <-recs:
			if m.Priority != prio || m.Servicename != "gs-6" {
				t.Fatalf("record %+v, want priority %d", m, prio)
			}
			for _, p := range parts {
				if !strings.Contains(m.Msg, p) {
					t.Fatalf("record %q has no %q", m.Msg, p)
				}
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("no record %v", parts)
		}
	}

	s, sent := invTestServer(t, map[int32]*itemTmpl{100: {pile: 99}})
	s.cfg.LogAddr = ln.Addr().String()
	s.logd = newLogSys(s.cfg)
	s.logd.start()
	defer s.logd.close()
	waitFor(t, "logd", s.logd.link.connected)
	p := invPlayer(s, 7, uproto.RoleBag{BindCash: 30, NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48})
	p.info.CashSerial, p.info.Accountid = 4, []byte("acc7")
	p.login = uproto.PlayerLogin{LoginIP: 0x0a000102, ChannelID: 9}
	last := func(id uint16) []byte {
		t.Helper()
		l := pktsOf(*sent, id)
		if len(l) == 0 {
			t.Fatalf("no S2C %d", id)
		}
		return l[len(l)-1]
	}

	why := cashReason{typ: cashMaze, id: 5}
	if s.useCash(p, 381, why) || s.useBindCash(p, 31, why) || s.useBothCash(p, 411, why) || s.useBothCash(p, 0, why) {
		t.Fatal("spent more than there is")
	}
	if !s.useCash(p, 80, why) { // 380 -> 300
		t.Fatal("useCash")
	}
	if le32(last(s2cPlayerCash), 2) != 300 {
		t.Fatalf("player_cash % x", last(s2cPlayerCash))
	}
	rec(logFormat, "cost_cash:from=", "aid=acc7:roleid=7:", "cash=300:bind_cash=30:typeinfo=62:offset=80:subtypeinfo=5")
	rec(logBIEx, "BI_consume_d|IP{10.0.1.2}", "consume_sum_b{0}|own_after_b{30}|consume_sum_fb{80}|own_after_fb{300}", "snid{9}", "consume_wayclassid{62}")

	if !s.useBothCash(p, 100, cashReason{typ: cashResurrect}) { // 30 bound, 70 cash
		t.Fatal("useBothCash")
	}
	if b := last(s2cBindCash); le32(b, 2) != 0 || int32(le32(b, 6)) != -30 {
		t.Fatalf("bind cash % x", b)
	}
	rec(logFormat, "cost_bind_cash:", "cash=300:bind_cash=0:typeinfo=14:offset=30:")
	rec(logBIEx, "consume_sum_b{30}|own_after_b{0}|consume_sum_fb{0}|own_after_fb{300}")
	rec(logFormat, "cost_cash:", "cash=230:bind_cash=0:typeinfo=14:offset=70:")
	rec(logBIEx, "consume_sum_fb{70}|own_after_fb{230}")
	rec(logBI, "BI_consume|", "consume_sum{100}|own_after{230}|goodsid{CASH_CHANGE_REASON_RESURRECT}")

	s.addBindCash(p, 12, cashReason{typ: cashInstance, id: 63}, bindFromInstance)
	if b := last(s2cBindCash); le32(b, 2) != 12 || le32(b, 6) != 12 || le32(b, 10) != 2 || le32(b, 14) != 63 {
		t.Fatalf("bind cash % x", b)
	}
	rec(logFormat, "gain_bind_cash:", "typeinfo=12:offset=12:subtypeinfo=63")
	rec(logBIEx, "BI_blue_diamond_get|", "bdiamond_sum{12}|bdiamond_total{12}")

	// ctrl: 1000 more bought (twice the same total: once)
	w := gnet.NewWriter(64)
	(&uproto.CashNotify{Roleid: 7, CashTotal: 1500, CashAdd: 1000}).Encode(w)
	for i := 0; i < 2; i++ {
		s.onCtrlFrame(nil, uproto.TypeCashNotify, w.Bytes())
	}
	if binary.LittleEndian.Uint32(last(s2cPlayerCash)[2:]) != 1230 || s.Stats()["cash.notify"] != 1 {
		t.Fatalf("after the top-up % x", last(s2cPlayerCash))
	}

	v := *p.info
	s.invSave(p, &v)
	if v.CashTotal != 1500 || v.CashUsed != 270 || v.CashSerial != 8 || v.Bag.BindCash != 12 {
		t.Fatalf("saved: total %d used %d serial %d bind %d", v.CashTotal, v.CashUsed, v.CashSerial, v.Bag.BindCash)
	}
}

// TestResurrectPay: the item first, then crystals, by the number of deaths.
func TestResurrectPay(t *testing.T) {
	s, sent := invTestServer(t, map[int32]*itemTmpl{100: {pile: 99}})
	s.combat = &combatSys{s: s, link: &skillLink{}, actors: map[int64]*combatActor{},
		revives: []revivePrice{{10, 100, 1, 0.4}, {20, 100, 5, 0.5}}}
	p := invPlayer(s, 8, uproto.RoleBag{BindCash: 5, NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48,
		NormalBackpack: []uproto.RoleItem{ri(100, 0, 1)}})
	b := s.bagOf(p)
	if hp, ok := s.resurrectPay(p, 1); !ok || hp != 0.4 || b.itemCount(100) != 0 || b.cash != 380 {
		t.Fatalf("with the item: %v %v, %d items, cash %d", hp, ok, b.itemCount(100), b.cash)
	}
	if hp, ok := s.resurrectPay(p, 7); !ok || hp != 0.5 || b.bindCash != 0 || b.cash != 365 {
		t.Fatalf("for crystals: %v %v, bind cash %d, cash %d", hp, ok, b.bindCash, b.cash)
	}
	b.cash = 19
	if _, ok := s.resurrectPay(p, 2); ok || b.cash != 19 {
		t.Fatal("revived without crystals")
	}
	if l := pktsOf(*sent, s2cErrorMessage); len(l) != 1 || le32(l[0], 2) != errReviveCash {
		t.Fatalf("errors % x", l)
	}
}
