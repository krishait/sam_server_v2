package gogs

import (
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

func towerData(ver byte, free, bought int32, lists ...[]int32) []byte {
	w := (&pktW{}).u8(ver).i32(free).i32(bought).i32(0)
	for _, l := range lists {
		w.i32(int32(len(l)))
		for _, v := range l {
			w.i32(v)
		}
	}
	return w.b
}

func TestTowerTimes(t *testing.T) {
	b := towerData(3, 1, 2, []int32{0, 90, 60, 300}, []int32{0, 0, 77})
	if l, n := towerTimes(b, 0); len(l) != 4 || n != 3 {
		t.Fatal(l, n)
	}
	for _, c := range []struct {
		mode        int
		layer, want int32
	}{{0, 1, 300}, {0, 2, 60}, {0, 3, 90}, {0, 4, 0}, {0, 5, 0}, {0, 0, 0}, {1, 1, 77}, {1, 2, 0}} {
		if got := towerTime(b, c.mode, c.layer); got != c.want {
			t.Errorf("mode %d floor %d: %d, want %d", c.mode, c.layer, got, c.want)
		}
	}
	if e, l := towerExpPerMin(b); l != 3 || e != 58 { // 3*16*(1+0.3*210/300)
		t.Errorf("exp %d for %d floors", e, l)
	}
	if e, _ := towerExpPerMin(b[:20]); e != 0 {
		t.Errorf("exp %d of cut data", e)
	}
	if got := towerTime(towerData(2, 0, 0, []int32{5}, []int32{9, 8}), 1, 1); got != 8 {
		t.Errorf("version 2: %d", got)
	}
}

// TestGrowTower: the real PlayerTower: the floors won one after the other,
// the window, the tries of the hard mode, the record from ctrl.
func TestGrowTower(t *testing.T) {
	s, got := growServer(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	s.cfg.CtrlAddr = ln.Addr().String()
	s.ctrl = newLink("ctrl", s.cfg.CtrlAddr, s.onCtrlConnect, s.onCtrlFrame)
	s.ctrl.start()
	defer s.ctrl.close()
	fc := acceptCtrl(t, ln)
	defer fc.conn.Close()
	p := growPlayer(s, 1051, 90)
	g := &growBench{t, s, p, got, nil}
	s.growEnter(p)
	for !strings.Contains(g.quiet("open_tower", uint8(0)), "tower_re") {
		t.Fatal("no window")
	}

	var floors [2][]*instTempl
	for _, r := range g.each("TOWER_CONFIG") {
		mode := i32of(r, 8)
		for i := range 3 {
			tm := s.instTemplOf(i32of(r, 52+16*i))
			if tm == nil {
				t.Fatalf("mode %d floor %d: no instance", mode, i+1)
			}
			if m, l := s.towerLayer(tm); m != int(mode) || l != int32(i+1) {
				t.Errorf("instance %d is mode %d floor %d, want %d %d", tm.id, m, l, mode, i+1)
			}
			floors[mode] = append(floors[mode], tm)
		}
	}
	common := func() (m uproto.CommonCommand) {
		t.Helper()
		if err := m.Decode(gnet.NewReader(fc.want(uproto.TypeCommonCommand))); err != nil {
			t.Fatal(err)
		}
		return m
	}
	for i, secs := range []int32{200, 100, 40} {
		s.towerWon(p, floors[0][i], secs)
		if m := common(); m.Cmd != 22 || m.P1_64 != p.RoleID || m.P2_64 != 0 || m.P1 != int32(i+1) || m.P2 != secs {
			t.Fatalf("record %+v", m)
		}
	}
	s.towerWon(p, floors[0][0], 250) // slower: the old time stays
	common()
	d := s.detailOf(p).TowerData
	if l, _ := towerTimes(d, 0); len(l) != 3 || l[0] != 40 || l[1] != 100 || l[2] != 200 {
		t.Fatalf("times %v", l)
	}
	if e, l := towerExpPerMin(d); l != 3 || e != 60 { // 48*(1+0.3*260/300)
		t.Errorf("exp %d for %d floors", e, l)
	}

	left := func() int32 { _, n := towerTimes(s.detailOf(p).TowerData, 0); return n }
	n := left()
	if n <= 0 {
		t.Fatalf("%d tries of the hard mode", n)
	}
	for ; n > 0; n-- {
		if !s.towerTriesLeft(p, floors[1][0]) {
			t.Fatalf("refused with %d tries", n)
		}
		s.towerTry(p, floors[1][0])
		if left() != n-1 {
			t.Fatalf("%d tries, want %d", left(), n-1)
		}
	}
	if s.towerTriesLeft(p, floors[1][0]) || !s.towerTriesLeft(p, floors[0][0]) {
		t.Error("the tries are over for the hard mode only")
	}
	t.Log(g.quiet("buy_challenge_tower_count", uint8(1)))

	// the record of floor 2
	*got = nil
	if !s.handleTowerCmd(p, "open_tower_layer", binary.LittleEndian.AppendUint32([]byte{195, 0, 0}, 2)) {
		t.Fatal("not handled")
	}
	if m := common(); m.Cmd != 21 || m.P1 != 2 || m.P2 != 100 {
		t.Fatalf("asked %+v", m)
	}
	w := gnet.NewWriter(64)
	w.I64(77)
	w.U8(1)
	w.U8(3)
	w.Octets(uproto.EncodeUTF16LE("Rec"))
	w.I32(55)
	w.U8(0)
	var last []byte
	s.bags.out = func(p *Player, b []byte) { last = append([]byte(nil), b...) }
	s.onCommonCommand(&uproto.CommonCommand{Cmd: 23, P1_64: p.RoleID, P1: 2, P2: 100, Data: w.Bytes()})
	m := s.spec.Decode(gsproto.S2C, last)
	name, _ := m.Fields.Get("owner_name")
	if v, _ := m.Fields.Int("short_time"); m.Name != "open_tower_layer_re" || v != 55 {
		t.Fatalf("%s %v", m.Name, m.Fields)
	}
	t.Log(m.Name, m.Fields, name)
}

// TestTowerExp: the exp of the floors: the time away once, then each minute.
func TestTowerExp(t *testing.T) {
	s, k := growSkillServer(t)
	p := growPlayer(s, 1052, 60)
	d := &p.info.Detail
	d.TowerData = towerData(3, 0, 0, []int32{300, 300}, nil) // 32 a minute
	d.UpdateTime = int32(time.Now().Add(-10 * time.Minute).Unix())
	s.world.markReady(p)
	s.combatEnter(p)
	time.Sleep(200 * time.Millisecond)
	want := func(what string, n int, exp int64) {
		t.Helper()
		waitFor(t, what, func() bool { k.mu.Lock(); defer k.mu.Unlock(); return k.n["receive_exp"] == n })
		k.mu.Lock()
		defer k.mu.Unlock()
		m := s.spec.Decode(gsproto.S2C, k.last["receive_exp"])
		v, _ := m.Fields.Int("exp")
		r, _ := m.Fields.Int("reason")
		if v < exp || v > exp+2 || r != expReasonTower {
			t.Fatalf("%s: exp %d reason %d, want %d", what, v, r, exp)
		}
	}
	s.towerEnter(p)
	want("10 minutes away", 1, 320)
	s.towerEnter(p) // another world of the line
	s.towerBeat(p)
	s.grown.mu.Lock()
	s.grown.tower[p.RoleID] = time.Now().Add(-121 * time.Second)
	s.grown.mu.Unlock()
	s.towerBeat(p)
	want("2 minutes", 2, 64)
	d.UpdateTime = int32(time.Now().Unix())
	s.grown.mu.Lock()
	s.grown.tower[p.RoleID] = time.Now().Add(-time.Hour) // came back from another line
	s.grown.mu.Unlock()
	s.towerEnter(p)
	time.Sleep(200 * time.Millisecond)
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.n["receive_exp"] != 2 {
		t.Fatalf("exp for the time on another line: %d", k.n["receive_exp"])
	}
}
