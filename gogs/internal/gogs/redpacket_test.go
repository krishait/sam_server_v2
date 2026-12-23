package gogs

import (
	"path/filepath"
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// TestRedPacketEndToEnd: a red packet for all with the real ctrl, database and
// gate of net_v2: the sender pays, the others share it.
func TestRedPacketEndToEnd(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const a, z = int64(65537), int64(131073)
	seedRole(t, st, "bot1", a, "Alpha", 1, 100, 100)
	seedRole(t, st, "bot2", z, "Beta", 1, 100, 100)
	if err := st.WriteTx(func(tx *store.Tx) error {
		raw, _, err := tx.Get("account", uproto.KeyOctets([]byte("bot1")))
		var acc uproto.Account
		if err != nil || acc.Decode(gnet.NewReader(raw)) != nil {
			t.Fatal("no account", err)
		}
		acc.CashAdd = 1000
		return tx.Put("account", uproto.KeyOctets([]byte("bot1")), enc(&acc))
	}); err != nil {
		t.Fatal(err)
	}
	line, enter := startTestLine(t, st, nil)
	line.redPacket.once.Do(func() {
		c := &line.redPacket
		c.ok, c.minNum, c.maxNum, c.minAmount, c.maxAmount = true, 2, 20, 100, 1000
	})
	b1, s1 := enter("bot1", a)
	defer b1.Close()
	b2, s2 := enter("bot2", z)
	defer b2.Close()
	waitFor(t, "self_info", func() bool { return s1.Snapshot().Self.Known && s2.Snapshot().Self.Known })
	cash := func(role int64) (int32, int32) {
		b := line.bagOf(line.World().Get(role))
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.cash, b.bindCash
	}
	var id uint32
	send := func(amount, num int32) {
		t.Helper()
		if err := b1.SendRaw(newPkt(200).u8(0x10).i32(amount).i32(num).u8(0).b); err != nil {
			t.Fatal(err)
		}
	}
	send(5000, 5)
	waitFor(t, "too much refused", func() bool { return s1.Snapshot().Counts["player_send_redpacket_re"] == 1 })
	send(300, 2)
	waitFor(t, "a packet", func() bool {
		_ = st.ReadTx(func(tx *store.Tx) error {
			return tx.Walk("redpacket", func(_, v []byte) error {
				var rp uproto.RedPacketInfo
				if rp.Decode(gnet.NewReader(v)) == nil {
					id = rp.Id
				}
				return nil
			})
		})
		return s1.Snapshot().Counts["player_send_redpacket_re"] == 2 && id != 0 && line.mail.idle(a)
	})
	if c, _ := cash(a); c != 700 || id>>28 != 1 {
		t.Fatalf("crystals %d, want 700; packet %#x", c, id)
	}
	take := func(b interface{ SendRaw([]byte) error }) {
		t.Helper()
		if err := b.SendRaw(newPkt(201).u32(id).b); err != nil {
			t.Fatal(err)
		}
	}
	take(b2)
	waitFor(t, "a share", func() bool { _, n := cash(z); return n > 0 && line.mail.idle(z) })
	_, share := cash(z)
	take(b2) // once only
	waitFor(t, "a second refused", func() bool {
		return s2.Snapshot().Counts["player_receive_redpacket_re"] == 2 && line.mail.idle(z)
	})
	take(b1)
	waitFor(t, "the last share", func() bool { _, n := cash(a); return n > 0 })
	_, rest := cash(a)
	if _, again := cash(z); again != share || share+rest != 300 {
		t.Fatalf("shares %d (%d) and %d of 300", share, again, rest)
	}
}

// TestGrowCtrlProtos: what the player code sends to ctrl by itself and the
func TestGrowCtrlProtos(t *testing.T) {
	s, k := growSkillServer(t)
	p := growPlayer(s, 1310, 20) // the code of a friend is only for low levels
	s.world.markReady(p)
	s.growEnter(p)
	out := func(name string, body []byte) (l []growPacket) {
		t.Helper()
		a := s.growRun(p, name, growCommands[name], growStep{data: body})
		if a == nil {
			t.Fatal("no answer")
		}
		for _, x := range a.packets {
			if x.to == growCtrlProto {
				l = append(l, x)
			}
		}
		if len(l) != 1 {
			t.Fatalf("%s: %+v", name, a.packets)
		}
		return
	}
	var card uproto.UseGiftCard
	x := out("use_gift_card", newPkt(80).u32(6).raw([]byte("ABC123")).b)[0].data
	if err := card.Decode(gnet.NewReader(x[4:])); err != nil || le32(x, 0) != uproto.TypeUseGiftCard || card.Roleid != p.RoleID || string(card.CardNum) != "ABC123" {
		t.Fatalf("%v %+v", err, card)
	}
	var spread uproto.BindSpreadCode
	x = out("bind_spread_code", newPkt(84).u32(5).raw([]byte("70001")).b)[0].data
	if err := spread.Decode(gnet.NewReader(x[4:])); err != nil || le32(x, 0) != uproto.TypeBindSpreadCode || spread.Roleid != p.RoleID || spread.LeaderRoleid != 70001 {
		t.Fatalf("%v %+v", err, spread)
	}
	w := gnet.NewWriter(64)
	(&uproto.UseGiftCardRe{Retcode: 302, Roleid: p.RoleID, CardNum: []byte("ABC123")}).Encode(w)
	if !s.onRedPacketCtrl(uproto.TypeUseGiftCardRe, w.Bytes()) {
		t.Fatal("not taken")
	}
	waitFor(t, "an error message", func() bool { return len(k.get("error_message")) > 0 })
	m := s.spec.Decode(gsproto.S2C, k.get("error_message"))
	if n, _ := m.Fields.Int("message"); n != 2 {
		t.Fatalf("%+v", m.Fields)
	}
	w = gnet.NewWriter(64) // the friend is there: the gift
	(&uproto.BindSpreadCodeRe{Roleid: p.RoleID, LeaderInfo: uproto.SpreadMember{Name: wide("Leader")}}).Encode(w)
	s.onRedPacketCtrl(uproto.TypeBindSpreadCodeRe, w.Bytes())
	waitFor(t, "the gift", func() bool {
		b := s.bagOf(p)
		b.mu.Lock()
		defer b.mu.Unlock()
		for l := range b.inv {
			for _, it := range b.inv[l].slots {
				if it != nil {
					return true
				}
			}
		}
		return false
	})
}
