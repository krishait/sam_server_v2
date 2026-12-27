package gogs

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
)

// fakeRedis knows SET, GET, DEL.
func fakeRedis(t *testing.T) (m map[string]string, mu *sync.Mutex) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port)
	m, mu = map[string]string{}, &sync.Mutex{}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				r := bufio.NewReader(c)
				line := func() string { l, _ := r.ReadString('\n'); return strings.TrimSpace(l) }
				for {
					l := line()
					if l == "" {
						return
					}
					n, _ := strconv.Atoi(l[1:])
					a := make([]string, n)
					for i := range a {
						k, _ := strconv.Atoi(line()[1:])
						b := make([]byte, k+2)
						_, _ = io.ReadFull(r, b)
						a[i] = string(b[:k])
					}
					mu.Lock()
					switch v, ok := m[a[1]]; {
					case a[0] == "SET":
						m[a[1]] = a[2]
						_, _ = io.WriteString(c, "+OK\r\n")
					case a[0] == "DEL":
						delete(m, a[1])
						_, _ = io.WriteString(c, ":1\r\n")
					case ok:
						_, _ = io.WriteString(c, "$"+strconv.Itoa(len(v))+"\r\n"+v+"\r\n")
					default:
						_, _ = io.WriteString(c, "$-1\r\n")
					}
					mu.Unlock()
				}
			}()
		}
	}()
	return m, mu
}

func animusCmd(typ uint8, lib, pack int32, role int64) []byte {
	return (&pktW{}).u16(242).u8(typ).i32(lib).i32(pack).i64(role).b
}

// TestGrowAnimus: an animus is raised until it is active for good, put on,
// seen by the others, kept in Redis and in the file, put off.
func TestGrowAnimus(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GSEXT_DIR", dir)
	db, mu := fakeRedis(t)
	s, got := growServer(t)
	p, q := growPlayer(s, 1061, 150), growPlayer(s, 1062, 20)
	s.world.markReady(p)
	s.world.markReady(q)
	s.applyDiff(p, s.world.move(p, p.WorldTid, 100, 0, 100, 0), nil)
	s.applyDiff(q, s.world.move(q, q.WorldTid, 101, 0, 101, 0), nil)
	g := &growBench{t, s, p, got, nil}
	s.growEnter(p)
	b := s.bagOf(p)
	b.mu.Lock()
	b.money = 1 << 40
	b.mu.Unlock()

	var lib, pack int32
find:
	for _, r := range []*gamedata.Record{g.conf("GENERAL_GROWTH_LIB_CONFIG", 23201)} { // Animus
		for o := 12; o < 12+240; o += 4 {
			pc := g.conf("GENERAL_GROWTH_PACK_CONFIG", i32of(r, o))
			if pc == nil {
				continue
			}
			for i := 0; i < 12; i++ {
				g.clear()
				g.giveAll(r, pc)
				for op := int8(0); op < 4; op++ {
					g.quiet("general_growth_op", op, int32(r.ID), int32(pc.ID))
				}
			}
			if on, _ := s.animusActive(p, [2]int32{int32(r.ID), int32(pc.ID)}); on {
				lib, pack = int32(r.ID), int32(pc.ID)
				break find
			}
		}
	}
	if pack == 0 {
		t.Fatal("no pack became active")
	}
	t.Logf("library %d pack %d", lib, pack)

	type seen struct {
		role   int64
		fields string
	}
	var out []seen
	s.bags.out = func(p *Player, pkt []byte) {
		if binary.LittleEndian.Uint16(pkt) == s2cAnimus {
			m := s.spec.Decode(gsproto.S2C, pkt)
			typ, _ := m.Fields.Int("type")
			out = append(out, seen{p.RoleID, strconv.FormatInt(typ, 10) + " " + strconv.Itoa(int(pkt[3])) + " " + strconv.Itoa(int(le32(pkt, 16)))})
		}
	}
	want := func(what string, l ...seen) {
		t.Helper()
		if len(out) != len(l) {
			t.Fatalf("%s: %v, want %v", what, out, l)
		}
		for i := range l {
			if out[i] != l[i] {
				t.Fatalf("%s: %v, want %v", what, out, l)
			}
		}
		out = nil
	}
	do := func(p *Player, typ uint8, lib, pack int32, role int64) {
		t.Helper()
		if !s.handleAnimusCmd(p, "use_item_with_arg", animusCmd(typ, lib, pack, role)) {
			t.Fatal("not handled")
		}
	}
	id := strconv.Itoa(int(pack))
	do(p, 1, lib, pack+100000, 0)
	want("a foreign pack", seen{p.RoleID, "1 1 0"})
	do(q, 1, lib, pack, 0)
	want("not raised", seen{q.RoleID, "1 1 0"})
	do(p, 1, lib, pack, 0)
	want("on", seen{p.RoleID, "1 0 " + id}, seen{q.RoleID, "1 0 " + id})
	do(q, 3, 0, 0, p.RoleID)
	want("the other's", seen{q.RoleID, "3 0 " + id})
	mu.Lock()
	v := db["sam:animus:1061"]
	mu.Unlock()
	f, _ := os.ReadFile(filepath.Join(dir, "1061"))
	if text := strconv.Itoa(int(lib)) + " " + id; v != text || strings.TrimSpace(string(f)) != text {
		t.Fatalf("kept %q and %q", v, f)
	}
	s.animus.m = nil // another line, or after a restart
	do(q, 3, 0, 0, p.RoleID)
	want("from Redis", seen{q.RoleID, "3 0 " + id})
	do(p, 2, 0, 0, 0)
	want("the own one", seen{p.RoleID, "2 0 " + id}, seen{q.RoleID, "2 0 " + id})
	// quests that ask for a value of the growth systems: their answers come
	// with every request to growthhost
	gr := s.growOf(p)
	gr.mu.Lock()
	gr.facts = append(gr.facts, &growFact{name: "_ZN13TaskInterface10GetWingNumEv"}, &growFact{name: "_ZNK13TaskInterface11GetMountNumEv"})
	gr.mu.Unlock()
	do(p, 1, lib, pack, 0)
	want("on, with quests", seen{p.RoleID, "1 0 " + id}, seen{q.RoleID, "1 0 " + id})
	do(p, 2, 0, 0, 0)
	want("the own one, with quests", seen{p.RoleID, "2 0 " + id}, seen{q.RoleID, "2 0 " + id})
	h := s.growth // growthhost gives no answer: the choice stays
	s.growth = nil
	do(p, 2, 0, 0, 0)
	want("without growthhost", seen{p.RoleID, "2 0 " + id}, seen{q.RoleID, "2 0 " + id})
	s.growth = h
	do(p, 0, 0, 0, 0)
	want("off", seen{p.RoleID, "0 0 0"}, seen{q.RoleID, "0 0 0"})
	mu.Lock()
	n := len(db)
	mu.Unlock()
	if _, err := os.Stat(filepath.Join(dir, "1061")); n != 0 || err == nil {
		t.Fatalf("still kept: %d, %v", n, err)
	}
	do(q, 3, 0, 0, p.RoleID)
	want("nothing on")
}

func TestGsextSwitches(t *testing.T) {
	dir, game := t.TempDir(), t.TempDir()
	t.Setenv("GSEXT_DIR", dir)
	write := func(d, v string) {
		if err := os.WriteFile(filepath.Join(d, "gsext.conf"), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(dir, "# all\nall = off\nanimus = on\ntower_exp: on\n")
	write(game, "tower_exp = off # here\n")
	check := func(env string, animus, tower, other bool) {
		t.Helper()
		t.Setenv("GSEXT_PATCHES", env)
		s := &Server{cfg: Config{GSConf: filepath.Join(game, "gs.conf")}}
		if a, b, c := s.gsextOn("animus"), s.gsextOn("tower_exp"), s.gsextOn("crest2000"); a != animus || b != tower || c != other {
			t.Errorf("%q: %v %v %v", env, a, b, c)
		}
	}
	check("", true, false, false)
	check("tower_exp,-animus", false, true, false)
	check("all,-tower_exp", true, false, true)
	check("none", false, false, false)
}
