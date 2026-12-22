package gogs

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsbot"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// auctionOpCmd is C2S auction_op with a protocol in it.
func auctionOpCmd(typ uint32, m interface{ Encode(*gnet.Writer) }) []byte {
	d := mailOpCmd(typ, m)
	binary.LittleEndian.PutUint16(d, 60)
	return d
}

// frameLog keeps what the client gets.
type frameLog struct {
	mu sync.Mutex
	m  map[uint32][][]byte
}

func (l *frameLog) add(typ uint32, payload []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[uint32][][]byte{}
	}
	l.m[typ] = append(l.m[typ], append([]byte(nil), payload...))
}

func (l *frameLog) take(t *testing.T, typ uint32, m interface{ Decode(*gnet.Reader) error }) {
	t.Helper()
	waitFor(t, fmt.Sprintf("answer %d", typ), func() bool { l.mu.Lock(); defer l.mu.Unlock(); return len(l.m[typ]) > 0 })
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := m.Decode(gnet.NewReader(l.m[typ][0])); err != nil {
		t.Fatal(err)
	}
	l.m[typ] = l.m[typ][1:]
}

// TestAuctionEndToEnd: db, ctrl and gate as they run, the Go gs as the line.
// One player puts a lot up, another buys it, the money and the item come by
// mail; a lot taken off goes up again; a place is unlocked.
func TestAuctionEndToEnd(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const seller, buyer = int64(65537), int64(131073)
	seedRole(t, st, "bot1", seller, "Alpha", 1, 100, 100)
	seedRole(t, st, "bot2", buyer, "Beta", 1, 100, 100)
	read := func(tbl string, key []byte, v interface{ Decode(*gnet.Reader) error }) {
		t.Helper()
		if err := st.ReadTx(func(tx *store.Tx) error {
			raw, ok, err := tx.Get(tbl, key)
			if err != nil || !ok {
				return err
			}
			return v.Decode(gnet.NewReader(raw))
		}); err != nil {
			t.Fatal(err)
		}
	}
	var acc uproto.Account
	read("account", uproto.KeyOctets([]byte("bot2")), &acc)
	acc.CashAdd = 1000
	bag := uproto.RoleBag{Money: 1000, BindCash: 10, NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48,
		NormalBackpack: []uproto.RoleItem{{Id: 700, Pos: 0, TotalCount: 5, MaxCount: 10}, {Id: 701, Pos: 1, TotalCount: 1, MaxCount: 1, Proctype: procBind2}}}
	if err := st.WriteTx(func(tx *store.Tx) error {
		if err := tx.Put("account", uproto.KeyOctets([]byte("bot2")), enc(&acc)); err != nil {
			return err
		}
		if err := tx.Put("bag", uproto.KeyI64(buyer), enc(&uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48})); err != nil {
			return err
		}
		return tx.Put("bag", uproto.KeyI64(seller), enc(&bag))
	}); err != nil {
		t.Fatal(err)
	}

	line, enter := startTestLine(t, st, nil)
	line.bagInit()
	line.bags.mu.Lock()
	line.bags.tmpls[700] = &itemTmpl{pile: 10, aucLo: 100, aucHi: 300}
	line.bags.tmpls[701] = &itemTmpl{pile: 1, aucLo: 100, aucHi: 300}
	line.bags.mu.Unlock()
	var f1, f2 frameLog
	b1, s1 := enter("bot1", seller, f1.add)
	defer b1.Close()
	b2, s2 := enter("bot2", buyer, f2.add)
	defer b2.Close()
	waitFor(t, "self_info", func() bool { return s1.Snapshot().Self.Known && s2.Snapshot().Self.Known })
	op := func(b *gsbot.Bot, typ uint32, m interface{ Encode(*gnet.Writer) }) {
		t.Helper()
		if err := b.SendRaw(auctionOpCmd(typ, m)); err != nil {
			t.Fatal(err)
		}
	}
	idle := func() {
		t.Helper()
		waitFor(t, "the answer of the DB", func() bool { return line.mail.idle(seller) && line.mail.idle(buyer) })
	}
	check := func(role int64, money int64, bind, cash int32, slots ...int64) {
		t.Helper()
		b := line.bagOf(line.World().Get(role))
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.money != money || b.bindCash != bind || b.cash != cash || b.cashHeld {
			t.Fatalf("money %d bind cash %d cash %d held %v, want %d %d %d", b.money, b.bindCash, b.cash, b.cashHeld, money, bind, cash)
		}
		for i, n := range slots {
			var have int64
			if it := b.inv[invNormal].item(i); it != nil {
				have = it.count
			}
			if have != n {
				t.Fatalf("slot %d: %d, want %d", i, have, n)
			}
		}
	}
	lot := func(id, pos, count, price uint32) uproto.AuctionOpenRe {
		t.Helper()
		op(b1, uproto.TypeAuctionOpen, &uproto.AuctionOpen{Roleid: seller, Info: uproto.AuctionInfo{ItemId: id, ItemPos: pos, Count: count, Price: price}})
		var re uproto.AuctionOpenRe
		f1.take(t, uproto.TypeAuctionOpenRe, &re)
		idle()
		return re
	}
	check(seller, 1000, 10, 0, 5, 1)

	// 3 of 5 pieces for 200 each, the fee is 10 a piece
	re := lot(700, 0, 3, 200)
	if d := re.AuctionDetail; re.Retcode != 0 || d.Item.TotalCount != 3 || d.Info.Price != 200 || d.Info.EndTime < time.Now().Unix()+auctionTime-60 ||
		string(d.Info.RoleName) != string(uproto.EncodeUTF16LE("Alpha")) {
		t.Fatalf("lot %+v", re)
	}
	check(seller, 970, 10, 0, 2, 1)
	// a bound item comes back, with the fee
	if re := lot(701, 1, 1, 200); re.Retcode != uint32(uproto.ErrAuctionItemInvalid) {
		t.Fatalf("bound lot %+v", re)
	}
	check(seller, 970, 10, 0, 2, 1)

	// the buyer pays 600 of 1000 crystals and finds the item in the mail, bound
	op(b2, uproto.TypeAuctionBid, &uproto.AuctionBid{Roleid: buyer, AuctionId: re.AuctionDetail.Info.AuctionId})
	var bid uproto.AuctionBidRe
	f2.take(t, uproto.TypeAuctionBidRe, &bid)
	idle()
	if bid.Retcode != 0 {
		t.Fatalf("bid %+v", bid)
	}
	check(buyer, 0, 0, 400)
	var mb uproto.MailBox
	read("mailbox", uproto.KeyI64(buyer), &mb)
	if len(mb.SysMails) != 1 || len(mb.SysMails[0].AttachObjs) != 1 {
		t.Fatalf("mails of the buyer %+v", mb.SysMails)
	}
	if err := b2.SendRaw(mailOpCmd(uproto.TypeGetMailAttach, &uproto.GetMailAttach{Roleid: buyer, MailID: mb.SysMails[0].Header.Id})); err != nil {
		t.Fatal(err)
	}
	var at uproto.GetMailAttachRe
	f2.take(t, uproto.TypeGetMailAttachRe, &at)
	idle()
	check(buyer, 0, 0, 400, 3)
	if it := line.bagOf(line.World().Get(buyer)).inv[invNormal].item(0); it.tid != 700 || it.proc&0x10 == 0 {
		t.Fatalf("bought %+v", it)
	}
	// it is gone for the next one; no crystals are lost
	op(b2, uproto.TypeAuctionBid, &uproto.AuctionBid{Roleid: buyer, AuctionId: re.AuctionDetail.Info.AuctionId})
	f2.take(t, uproto.TypeAuctionBidRe, &bid)
	idle()
	if bid.Retcode != uint16(uproto.ErrAuctionNotFound) {
		t.Fatalf("second bid %+v", bid)
	}
	check(buyer, 0, 0, 400, 3)

	// the seller's 600 less 5 %
	mb = uproto.MailBox{}
	read("mailbox", uproto.KeyI64(seller), &mb)
	if len(mb.SysMails) != 1 {
		t.Fatalf("mails of the seller %+v", mb.SysMails)
	}
	op(b1, uproto.TypeGetAuctionMailAttach, &uproto.GetAuctionMailAttach{Roleid: seller, MailId: mb.SysMails[0].Header.Id})
	var sold uproto.GetAuctionMailAttachRe
	f1.take(t, uproto.TypeGetAuctionMailAttachRe, &sold)
	idle()
	if sold.Retcode != 0 {
		t.Fatalf("sold %+v", sold)
	}
	check(seller, 970, 580, 0, 2, 1)

	// a lot is taken off and goes up again from its mail
	re = lot(700, 0, 2, 100)
	check(seller, 950, 580, 0, 0, 1)
	if err := b1.SendProto(uproto.TypeAuctionClose, &uproto.AuctionClose{Roleid: seller, AuctionId: re.AuctionDetail.Info.AuctionId}); err != nil {
		t.Fatal(err)
	}
	var off uproto.AuctionCloseRe
	f1.take(t, uproto.TypeAuctionCloseRe, &off)
	if off.Retcode != 0 || off.MailId == 0 {
		t.Fatalf("taken off %+v", off)
	}
	op(b1, uproto.TypeAuctionReOpen, &uproto.AuctionReOpen{Roleid: seller, MailId: off.MailId, ItemId: 700, ItemCount: 2, Price: 300})
	var again uproto.AuctionReOpenRe
	f1.take(t, uproto.TypeAuctionReOpenRe, &again)
	idle()
	if again.Retcode != 0 || again.AuctionDetail.Info.Price != 300 || again.AuctionDetail.Item.TotalCount != 2 {
		t.Fatalf("again %+v", again)
	}
	check(seller, 930, 580, 0, 0, 1)

	// a place for 170, bind crystals first; the buyer pays for his with crystals
	op(b1, uproto.TypeUnlockAuctionBar, &uproto.UnlockAuctionBar{Roleid: seller, Bars: 1})
	op(b2, uproto.TypeUnlockAuctionBar, &uproto.UnlockAuctionBar{Roleid: buyer, Bars: 1})
	var ub uproto.UnlockAuctionBarRe
	for _, f := range []*frameLog{&f1, &f2} {
		f.take(t, uproto.TypeUnlockAuctionBarRe, &ub)
		if ub.Retcode != 0 || ub.AuctionBarUnlocked != 1 {
			t.Fatalf("unlocked %+v", ub)
		}
	}
	idle()
	check(seller, 930, 410, 0, 0, 1)
	check(buyer, 0, 0, 230, 3)

	line.leave(seller)
	line.leave(buyer)
	var saved uproto.RoleBag
	read("bag", uproto.KeyI64(seller), &saved)
	if saved.Money != 930 || saved.BindCash != 410 || len(saved.NormalBackpack) != 1 || saved.NormalBackpack[0].Id != 701 {
		t.Fatalf("saved %+v", saved)
	}
	acc = uproto.Account{}
	read("account", uproto.KeyOctets([]byte("bot2")), &acc)
	if left := acc.CashAdd - acc.CashBuy + acc.CashSell - acc.CashMisc - acc.CashUsed; left != 230 {
		t.Fatalf("crystals of the account %d: %+v", left, acc)
	}
}

// TestAuctionRefused: what gs answers with error 3 leaves the bag as it was.
func TestAuctionRefused(t *testing.T) {
	s, sent := invTestServer(t, map[int32]*itemTmpl{500: {pile: 99, aucLo: 10, aucHi: 20}, 501: {pile: 99}})
	p := invPlayer(s, 7, uproto.RoleBag{Money: 1000, NormalCapacity: 48, NormalBackpack: []uproto.RoleItem{ri(500, 0, 10), ri(501, 1, 10)}})
	open := func(role int64, loc int32, id, pos, count, price uint32) []byte {
		return auctionOpCmd(uproto.TypeAuctionOpen, &uproto.AuctionOpen{Roleid: role, Info: uproto.AuctionInfo{ItemId: id, ItemLocation: loc, ItemPos: pos, Count: count, Price: price}})
	}
	good := open(7, 0, 500, 0, 5, 15)
	for i, d := range [][]byte{
		good[:9], good[:len(good)-1], append(good[:len(good):len(good)], 0),
		auctionOpCmd(999, &uproto.AuctionBid{Roleid: 7}),
		auctionOpCmd(uproto.TypeAuctionBid, &uproto.AuctionBid{Roleid: 8}),
		open(8, 0, 500, 0, 5, 15),              // another role
		open(7, 0, 500, 0, 0, 15),              // nothing
		open(7, 0, 500, 0, 11, 15),             // more than there is
		open(7, 0, 500, 0, math.MaxUint32, 15), // a negative count
		open(7, 0, 500, 1, 5, 15),              // another item is there
		open(7, 3, 500, 0, 5, 15),              // not a bag
		open(7, 0, 500, 0x10000, 5, 15),
		open(7, 0, 500, 0, 5, 9),  // too cheap
		open(7, 0, 500, 0, 5, 21), // too dear
		open(7, 0, 501, 1, 5, 0),  // not for sale
		good,                      // ctrl is not there
		auctionOpCmd(uproto.TypeAuctionReOpen, &uproto.AuctionReOpen{Roleid: 7, MailId: 1001, ItemId: 500, ItemCount: 101, Price: 15}), // the fee is over 1000
		auctionOpCmd(uproto.TypeUnlockAuctionBar, &uproto.UnlockAuctionBar{Roleid: 7, Bars: 1}),
	} {
		if !s.handleAuctionCmd(p, "auction_op", d) {
			t.Fatal("not handled")
		}
		if e := pktsOf(*sent, s2cErrorMessage); len(e) != i+1 || le32(e[i], 2) != errInvCommand {
			t.Fatalf("request %d: %d errors", i, len(e))
		}
	}
	b := s.bagOf(p)
	if b.money != 1000 || b.cashHeld || b.inv[invNormal].item(0).count != 10 || !s.mail.idle(7) {
		t.Fatalf("money %d, held %v, slot 0 %+v", b.money, b.cashHeld, b.inv[invNormal].item(0))
	}
}

// TestSyncHold: what a request pays with cannot be used twice, comes back when
// it is refused, and is taken once when it is not.
func TestSyncHold(t *testing.T) {
	s, sent := invTestServer(t, map[int32]*itemTmpl{500: {pile: 99}, 501: {pile: 1}})
	p := invPlayer(s, 7, uproto.RoleBag{Money: 1000, BindCash: 50, NormalCapacity: 48, NormalBackpack: []uproto.RoleItem{ri(500, 0, 10)}})
	b := s.bagOf(p)
	var v uproto.VitalRoleData
	start := func(n int64) bool {
		return s.syncStart(p, "x", &syncHold{tid: 500, n: n, money: 100, cash: true}, func(d uproto.VitalRoleData) error { v = d; return nil })
	}
	if start(11) || !s.mail.idle(7) || b.money != 1000 {
		t.Fatal("more than there is")
	}
	if !start(10) {
		t.Fatal("refused")
	}
	if v.Bag.Money != 1000 || v.Bag.NormalBackpack[0].TotalCount != 10 {
		t.Fatalf("sent %+v", v.Bag)
	}
	if b.money != 900 || b.inv[invNormal].item(0) != nil {
		t.Fatalf("still there: money %d, %+v", b.money, b.inv[invNormal].item(0))
	}
	if s.useCash(p, 1, cashReason{}) || s.useBindCash(p, 1, cashReason{}) || s.useBothCash(p, 1, cashReason{}) {
		t.Fatal("crystals are spent twice")
	}
	// refused: the slot is taken meanwhile, the item goes into another one
	b.inv[invNormal].slots[0] = &invItem{tid: 501, count: 1, pile: 1}
	*sent = nil
	s.syncEnd(&uproto.VDataEndSync{Roleid: 7, Retcode: 55})
	if it := b.inv[invNormal].item(1); b.money != 1000 || it == nil || it.tid != 500 || it.count != 10 || b.cashHeld {
		t.Fatalf("not back: money %d, %+v", b.money, it)
	}
	if len(pktsOf(*sent, s2cSelfItemInfo)) != 1 {
		t.Fatal("the client does not know")
	}
	// done: 4 of 10, 100 money and 200 crystals; the slot is shown once
	h := &syncHold{idx: 1, tid: 500, n: 4, money: 100, cash: true}
	if !s.syncStart(p, "x", h, func(d uproto.VitalRoleData) error { v = d; return nil }) {
		t.Fatal("refused")
	}
	got := uproto.VitalRoleData{CashTotal: v.CashTotal - 200, Bag: uproto.RoleBag{Money: 900, BindCash: 50, NormalBackpack: []uproto.RoleItem{ri(500, 1, 6)}}}
	cash := b.cash
	*sent = nil
	s.syncEnd(&uproto.VDataEndSync{Roleid: 7, Vdata: got})
	if b.money != 900 || b.inv[invNormal].item(1).count != 6 || b.cash != cash-200 || b.cashHeld {
		t.Fatalf("money %d, slot 1 %+v, cash %d of %d", b.money, b.inv[invNormal].item(1), b.cash, cash)
	}
	if len(pktsOf(*sent, s2cSelfItemInfo)) != 1 || len(pktsOf(*sent, s2cPlayerCash)) != 1 {
		t.Fatal("the client does not know")
	}
}

// TestAuctionCostRealData reads price limits and fees of the real data.
func TestAuctionCostRealData(t *testing.T) {
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" {
		t.Skip("GOGS_GS_CONF not set")
	}
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot = conf, data
	s := New(cfg)
	for _, c := range []struct {
		tid               int32
		count, price, fee uint32
		ok                bool
	}{
		{1617, 3, 10, 240, true}, {1617, 1, 9, 0, false}, {1617, 1, 41, 0, false}, // quality 4: 80 a piece
		{1392, 2, 100, 80, true}, {1392, 2, 0, 0, false}, // quality 3: 40
	} {
		if fee, ok := s.auctionCost(c.tid, c.count, c.price); ok != c.ok || ok && fee != c.fee {
			t.Errorf("item %d x%d for %d: fee %d %v, want %d %v", c.tid, c.count, c.price, fee, ok, c.fee, c.ok)
		}
	}
}
