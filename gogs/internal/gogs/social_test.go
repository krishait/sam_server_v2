package gogs

import (
	"bytes"
	"encoding/binary"
	"math"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func wide(s string) (out []byte) {
	for _, c := range s {
		out = append(out, byte(c), 0)
	}
	return
}

// TestSocialEndToEnd: a new name and flowers with the real ctrl, database and
// gate of net_v2.
func TestSocialEndToEnd(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const a, z = int64(65537), int64(131073)
	seedRole(t, st, "bot1", a, "Alpha", 1, 100, 100)
	seedRole(t, st, "bot2", z, "Beta", 1, 100, 100)
	if err := st.WriteTx(func(tx *store.Tx) error {
		raw, ok, err := tx.Get("account", uproto.KeyOctets([]byte("bot1")))
		if err != nil || !ok {
			t.Fatal("no account", err)
		}
		var acc uproto.Account
		if err := acc.Decode(gnet.NewReader(raw)); err != nil {
			return err
		}
		acc.CashAdd = 1000
		if err := tx.Put("account", uproto.KeyOctets([]byte("bot1")), enc(&acc)); err != nil {
			return err
		}
		return tx.Put("bag", uproto.KeyI64(a), enc(&uproto.RoleBag{Money: 1000, NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48,
			NormalBackpack: []uproto.RoleItem{{Id: 2114, Pos: 0, TotalCount: 1, MaxCount: 10}, {Id: 2075, Pos: 1, TotalCount: 2, MaxCount: 10},
				{Id: 2075, Pos: 3, TotalCount: 4, MaxCount: 10}}}))
	}); err != nil {
		t.Fatal(err)
	}
	line, enter := startTestLine(t, st, nil)
	line.social.once.Do(func() {
		c := &line.social
		c.renameCash, c.renameItem, c.flowerItem, c.flowerCash, c.flowerMoney = 588, 2114, 2075, 3, 258
		c.flowers = map[int32]float64{1: 1, 9: 1, 99: 0.95}
	})
	line.bagInit()
	line.bags.mu.Lock()
	line.bags.tmpls[2114], line.bags.tmpls[2075] = &itemTmpl{pile: 10}, &itemTmpl{pile: 10}
	line.bags.mu.Unlock()
	b1, s1 := enter("bot1", a)
	defer b1.Close()
	b2, s2 := enter("bot2", z)
	defer b2.Close()
	waitFor(t, "self_info", func() bool { return s1.Snapshot().Self.Known && s2.Snapshot().Self.Known })
	waitFor(t, "both see each other", func() bool { return len(line.world.watchers(line.World().Get(a))) == 1 })

	counter := func(name string) int64 {
		line.smu.Lock()
		defer line.smu.Unlock()
		return int64(line.stats[name])
	}
	rename := func(name string) {
		t.Helper()
		n := wide(name)
		if err := b1.SendRaw(newPkt(57).u8(0).u32(uint32(len(n))).raw(n).b); err != nil {
			t.Fatal(err)
		}
	}
	is := func(name string, times uint16) {
		t.Helper()
		p := line.World().Get(a)
		waitFor(t, "the name "+name, func() bool {
			line.world.mu.Lock()
			defer line.world.mu.Unlock()
			return bytes.Equal(p.Name, wide(name)) && p.info.RenameTime == times && line.mail.idle(a)
		})
	}
	has := func(money int64, cash int32, items ...int64) {
		t.Helper()
		b := line.bagOf(line.World().Get(a))
		b.mu.Lock()
		defer b.mu.Unlock()
		for i, tid := range []int32{2114, 2075} {
			if _, _, _, all := b.findItem(tid); all != items[i] {
				t.Fatalf("%d of item %d, want %d", all, tid, items[i])
			}
		}
		if b.money != money || b.cash != cash || b.cashHeld {
			t.Fatalf("money %d crystals %d held %v, want %d %d", b.money, b.cash, b.cashHeld, money, cash)
		}
	}
	rename("First")
	is("First", 1)
	has(1000, 1000, 1, 6)
	waitFor(t, "player_rename for the others", func() bool { return s2.Snapshot().Counts["player_rename"] == 1 })
	rename("Beta") // taken: the item comes back
	waitFor(t, "a refusal", func() bool { return counter("mail.sync_refused") == 1 && line.mail.idle(a) })
	is("First", 1)
	has(1000, 1000, 1, 6)
	rename("Second")
	is("Second", 2)
	has(1000, 1000, 0, 6)
	rename("Third")
	is("Third", 3)
	has(1000, 412, 0, 6)

	flowers := func(n int32) {
		t.Helper()
		if err := b1.SendRaw(newPkt(126).i64(z).i32(n).b); err != nil {
			t.Fatal(err)
		}
	}
	flowers(9) // 6 from both piles, 3 for crystals
	waitFor(t, "flowers", func() bool { return counter("social.flowers") == 1 && line.mail.idle(a) })
	has(1000+9*258, 403, 0, 0)
	waitFor(t, "receive_flowers", func() bool { return s2.Snapshot().Counts["receive_flowers"] == 1 })
	flowers(5) // no such bunch
	waitFor(t, "a refusal", func() bool { return counter("social.flowers_refused") == 1 })
	flowers(99) // 283 crystals
	waitFor(t, "flowers", func() bool { return counter("social.flowers") == 2 && line.mail.idle(a) })
	has(1000+108*258, 120, 0, 0)
	flowers(99)
	waitFor(t, "a refusal", func() bool { return counter("social.flowers_refused") == 2 })

	b1.Close()
	waitFor(t, "bot1 left", func() bool { return line.World().Get(a) == nil })
	if err := st.ReadTx(func(tx *store.Tx) error { // the line saved the role with the new name and what is left
		raw, _, err := tx.Get("bag", uproto.KeyI64(a))
		if err != nil {
			return err
		}
		var bag uproto.RoleBag
		if err := bag.Decode(gnet.NewReader(raw)); err != nil {
			return err
		}
		if bag.Money != 1000+108*258 || len(bag.NormalBackpack) != 0 {
			t.Errorf("saved %+v", bag)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestSocialLook: the packets about another player, with the original code.
func TestSocialLook(t *testing.T) {
	s, _ := growServer(t)
	a, b := growPlayer(s, 1201, 100), growPlayer(s, 1202, 60)
	s.growEnter(a)
	s.growEnter(b)
	for i, p := range []*Player{a, b} {
		r := s.growRun(p, "a look", 0, growStep{kind: 1, data: (&skillW{}).u8(growLook).i32(int32(i)).b})
		if r == nil {
			t.Fatal("no answer")
		}
		got := map[string]gsproto.Obj{}
		for _, x := range r.packets {
			m := s.spec.Decode(gsproto.S2C, x.data)
			if lookPackets[m.Name] {
				got[m.Name] = m.Fields
			}
		}
		t.Logf("%v", got)
		if want := 1 + 3*i; len(got) != want {
			t.Fatalf("%d packets, want %d", len(got), want)
		}
		if id, _ := got["send_detail_fightvalue"].Int("player_id"); id != p.RoleID {
			t.Fatalf("fight values of %d", id)
		}
		if i == 1 {
			if hp, _ := got["player_property"].Int("maxHp"); hp <= 0 {
				t.Fatal("no properties")
			}
		}
	}
}

// TestQuickGoto: the item first, then crystals, nothing for a refused jump.
func TestQuickGoto(t *testing.T) {
	s, sent := invTestServer(t, map[int32]*itemTmpl{2159: {pile: 99}})
	s.trans = &transportSys{types: map[int32]int{2: 1, 5: 1, 1011: 2}}
	s.social.once.Do(func() { s.social.quickGotoCash, s.social.quickGotoIt = 5, 2159 })
	p := invPlayer(s, 7, uproto.RoleBag{BindCash: 3, NormalCapacity: 48, NormalBackpack: []uproto.RoleItem{ri(2159, 0, 1)}})
	b := s.bagOf(p)
	jump := func(world, line int32, x float32, code uint32) {
		t.Helper()
		*sent = nil
		if !s.handleSocialCmd(p, "quick_goto", newPkt(101).i32(0).i32(world).i32(line).f32bits(x).f32bits(1).f32bits(2).b) {
			t.Fatal("not handled")
		}
		e := pktsOf(*sent, s2cErrorMessage)
		if code == 0 && len(e) > 0 || code != 0 && (len(e) != 1 || binary.LittleEndian.Uint32(e[0][2:]) != code) {
			t.Fatalf("errors %x, want %x", e, code)
		}
	}
	jump(1011, 0, 10, errQuickGotoPlace)
	jump(0, 0, 10, errQuickGotoPlace)
	jump(5, 0, float32(math.NaN()), errQuickGotoPlace)
	cash := b.cash
	jump(5, 0, 10, 0)
	if v := s.world.snap(p); v.WorldTid != 5 || v.X != 10 || b.inv[invNormal].item(0) != nil || b.cash != cash || b.bindCash != 3 {
		t.Fatalf("%+v cash %d bind %d", v, b.cash, b.bindCash)
	}
	jump(2, s.cfg.LineID, 20, 0)
	if v := s.world.snap(p); v.WorldTid != 2 || v.X != 20 || b.cash != cash-2 || b.bindCash != 0 {
		t.Fatalf("%+v cash %d bind %d", v, b.cash, b.bindCash)
	}
	jump(-1, s.cfg.LineID, 30, 0) // the client's "this map"
	if v := s.world.snap(p); v.WorldTid != 2 || v.X != 30 || b.cash != cash-7 {
		t.Fatalf("%+v cash %d", v, b.cash)
	}
	b.cash = 4
	jump(5, 0, 10, errQuickGotoCash)
}

func TestLookAtRemote(t *testing.T) {
	setup := func(t *testing.T, reply func(req *uproto.QueryRemotePlayerReq) *uproto.QueryRemotePlayerRes) (*Server, *Player, chan uproto.CommonCommand, func(wait time.Duration) [][]byte) {
		t.Helper()
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })

		c1, c2 := net.Pipe()
		t.Cleanup(func() { c1.Close(); c2.Close() })

		cfg := DefaultConfig()
		cfg.LineID = 6
		cfg.CtrlAddr = ln.Addr().String()
		s := New(cfg)
		s.bagInit()
		gl := newLink("gate1", "", nil, nil)
		gl.conn = c1
		gl.up.Store(true)
		s.gmu.Lock()
		s.gates = []*link{gl}
		s.gateIDs[gl] = 3
		s.gmu.Unlock()

		var mu sync.Mutex
		var pkts [][]byte
		s.bags.out = func(_ *Player, b []byte) {
			mu.Lock()
			pkts = append(pkts, append([]byte(nil), b...))
			mu.Unlock()
		}
		go func() {
			var buf []byte
			tmp := make([]byte, 64*1024)
			for {
				n, err := c2.Read(tmp)
				if n > 0 {
					buf = append(buf, tmp[:n]...)
					for {
						typeID, payload, used, ok, ferr := gnet.PeekFrame(buf, maxFrame)
						if ferr != nil || !ok {
							break
						}
						buf = buf[used:]
						if typeID == uproto.TypeS2CLineData {
							var m uproto.C2SLineData
							if m.Decode(gnet.NewReader(payload)) == nil {
								mu.Lock()
								pkts = append(pkts, append([]byte(nil), m.Data...))
								mu.Unlock()
							}
						}
					}
				}
				if err != nil {
					return
				}
			}
		}()

		s.ctrl = newLink("ctrl", cfg.CtrlAddr, nil, nil)
		s.ctrl.start()
		t.Cleanup(func() { s.ctrl.close() })
		conn, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		deadline := time.Now().Add(2 * time.Second)
		for !s.ctrl.up.Load() && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}

		ccCh := make(chan uproto.CommonCommand, 8)
		go func() {
			var rbuf []byte
			var tmp [16 * 1024]byte
			for {
				n, err := conn.Read(tmp[:])
				if n > 0 {
					rbuf = append(rbuf, tmp[:n]...)
					for {
						typ, payload, used, ok, ferr := gnet.PeekFrame(rbuf, maxFrame)
						if ferr != nil || !ok {
							break
						}
						rbuf = rbuf[used:]
						switch typ {
						case uproto.TypeQueryRemotePlayer:
							if len(payload) >= 4 {
								xid := binary.BigEndian.Uint32(payload) &^ gnet.RPCRequestBit
								var req uproto.QueryRemotePlayerReq
								if req.Decode(gnet.NewReader(payload[4:])) == nil {
									res := reply(&req)
									_, _ = conn.Write(gnet.Frame(uproto.TypeQueryRemotePlayer, gnet.RPCPayload(xid, enc(res))))
								}
							}
						case uproto.TypeCommonCommand:
							var cc uproto.CommonCommand
							if cc.Decode(gnet.NewReader(payload)) == nil {
								ccCh <- cc
							}
						}
					}
				}
				if err != nil {
					return
				}
			}
		}()

		p := &Player{RoleID: 131072, GateID: 3, UclientSid: 77, Prof: 1, Level: 100, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
		s.world.add(p)

		getPkts := func(wait time.Duration) [][]byte {
			time.Sleep(wait)
			mu.Lock()
			defer mu.Unlock()
			out := make([][]byte, len(pkts))
			copy(out, pkts)
			return out
		}
		return s, p, ccCh, getPkts
	}

	t.Run("online_other_line", func(t *testing.T) {
		s, p, ccCh, _ := setup(t, func(req *uproto.QueryRemotePlayerReq) *uproto.QueryRemotePlayerRes {
			return &uproto.QueryRemotePlayerRes{Retcode: 0}
		})
		s.lookAt(p, 999999)
		wantIDs := []int32{0x20, 0x86, 0x8f, 0xca}
		got := make([]int32, 0, 4)
		for i := 0; i < 4; i++ {
			var cc uproto.CommonCommand
			select {
			case cc = <-ccCh:
			case <-time.After(2 * time.Second):
				t.Fatalf("timed out waiting for CommonCommand #%d", i)
			}
			if cc.Cmd != commonRemoteMessage || cc.P1_64 != 999999 || cc.P2_64 != p.RoleID || len(cc.Data) != 8 {
				t.Fatalf("unexpected CommonCommand: %+v", cc)
			}
			if g, sid := int32(le32(cc.Data, 0)), le32(cc.Data, 4); g != p.GateID || sid != p.UclientSid {
				t.Fatalf("addr = (%d, %d), want (%d, %d)", g, sid, p.GateID, p.UclientSid)
			}
			got = append(got, cc.P1)
		}
		for i := range wantIDs {
			if got[i] != wantIDs[i] {
				t.Fatalf("msgIDs = %x, want %x", got, wantIDs)
			}
		}
	})

	t.Run("offline", func(t *testing.T) {
		offProp := make([]byte, 324)
		binary.LittleEndian.PutUint32(offProp[0:], 123456) // maxHp
		offFV := make([]byte, offlineFightInts*4)
		binary.LittleEndian.PutUint32(offFV[0:], 99999)
		s, p, _, getPkts := setup(t, func(req *uproto.QueryRemotePlayerReq) *uproto.QueryRemotePlayerRes {
			return &uproto.QueryRemotePlayerRes{
				Retcode:           queryRemoteOffline,
				Prof:              2,
				Level:             95,
				SkinId:            42,
				FightValue:        8765432,
				LeagueId:          555,
				OfflineProperty:   offProp,
				OfflineFightvalue: offFV,
				Equipment: []uproto.RoleItem{
					{Id: 12345, Pos: 0, TotalCount: 1, Proctype: 1, Data: []byte{1, 2, 3, 4}},
				},
			}
		})
		s.lookAt(p, 888888)
		waitFor(t, "4 offline packets", func() bool { return len(getPkts(0)) == 4 })
		got := map[string]gsproto.Obj{}
		for _, pkt := range getPkts(0) {
			m := s.spec.Decode(gsproto.S2C, pkt)
			if m.Err != "" || !lookPackets[m.Name] {
				t.Fatalf("unexpected/bad packet %q err=%q (len=%d)", m.Name, m.Err, len(pkt))
			}
			got[m.Name] = m.Fields
		}
		if len(got) != 4 {
			t.Fatalf("got %d packets, want 4", len(got))
		}
		if hp, _ := got["player_property"].Int("maxHp"); hp != 123456 {
			t.Fatalf("maxHp = %d, want 123456", hp)
		}
		if id, _ := got["player_equip_detail"].Int("id"); id != 888888 {
			t.Fatalf("equip id = %d, want 888888", id)
		}
		if id, _ := got["send_detail_fightvalue"].Int("player_id"); id != 888888 {
			t.Fatalf("fightvalue player_id = %d, want 888888", id)
		}
	})

	t.Run("not_found", func(t *testing.T) {
		s, p, _, getPkts := setup(t, func(req *uproto.QueryRemotePlayerReq) *uproto.QueryRemotePlayerRes {
			return &uproto.QueryRemotePlayerRes{Retcode: 0x26}
		})
		s.lookAt(p, 777777)
		waitFor(t, "error_msg", func() bool { return len(pktsOf(getPkts(0), s2cErrorMessage)) == 1 })
		e := pktsOf(getPkts(0), s2cErrorMessage)[0]
		if code := binary.LittleEndian.Uint32(e[2:]); code != errObserveNotFound {
			t.Fatalf("error code = %#x, want %#x", code, errObserveNotFound)
		}
	})
}
