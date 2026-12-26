package gogs

import (
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

type sentCmd struct {
	role int64
	id   uint16
	f    gsproto.Obj
}

// gateCmds gives the line a gate; the test reads what it sends to the
// clients, by command.
func gateCmds(t *testing.T, s *Server) func(id uint16) []sentCmd {
	t.Helper()
	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
	l := newLink("gate", "", nil, nil)
	l.conn = c1
	l.up.Store(true)
	s.gmu.Lock()
	s.gates = append(s.gates, l)
	s.gmu.Unlock()
	var mu sync.Mutex
	var got []sentCmd
	go func() {
		var buf []byte
		tmp := make([]byte, 65536)
		for {
			n, err := c2.Read(tmp)
			if err != nil {
				return
			}
			buf = append(buf, tmp[:n]...)
			for {
				typeID, payload, used, ok, err := gnet.PeekFrame(buf, maxFrame)
				if err != nil || !ok {
					break
				}
				buf = buf[used:]
				var m uproto.C2SLineData
				if typeID != uproto.TypeS2CLineData || m.Decode(gnet.NewReader(payload)) != nil || len(m.Data) < 2 {
					continue
				}
				d := s.spec.Decode(gsproto.S2C, m.Data)
				mu.Lock()
				got = append(got, sentCmd{m.Roleid, uint16(m.Data[0]) | uint16(m.Data[1])<<8, d.Fields})
				mu.Unlock()
			}
		}
	}()
	return func(id uint16) []sentCmd {
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		var out, rest []sentCmd
		for _, c := range got {
			if c.id == id {
				out = append(out, c)
			} else {
				rest = append(rest, c)
			}
		}
		got = rest
		return out
	}
}

func flightCmd(s *Server, p *Player, name string, vals gsproto.Obj) { s.handleFlightCmd(p, name, vals) }

// TestFlights: every flight of the data, from the start to its end.
func TestFlights(t *testing.T) {
	s := exclusiveServer(t, "")
	clock := time.Now()
	s.flightNow = func() time.Time { return clock }
	sent := gateCmds(t, s)
	p := exclusivePlayer(s, 1001, 60, 6, 0, 0, 0)
	watcher := exclusivePlayer(s, 1002, 60, 6, 0, 0, 0)
	num := 0
	for id := int32(1); id < 12000; id++ {
		mapTid, route, _ := s.npcs.flightRoute(id)
		if route == 0 {
			continue
		}
		num++
		s.npcs.mu.Lock()
		w := s.npcs.world(mapTid)
		var pts []pathSample
		if w != nil {
			pts = w.flights[route]
		}
		s.npcs.mu.Unlock()
		if len(pts) < 2 {
			t.Errorf("flight %d: route %d of map %d has %d points", id, route, mapTid, len(pts))
			continue
		}
		a, b := pts[0].pos, pts[len(pts)-1].pos
		s.jumpTo(p, mapTid, a[0]+30, a[1], a[2], 0)
		s.jumpTo(watcher, mapTid, a[0]+3, a[1], a[2], 0)
		sent(97)
		sent(98)
		s.flightStart(p, id)
		if v := s.world.snap(p); v.X != a[0] || v.Z != a[2] {
			t.Errorf("flight %d: not at its beginning: %v %v", id, v.X, v.Z)
		}
		if c := sent(97); len(c) != 2 {
			t.Fatalf("flight %d: %d start messages", id, len(c))
		} else if x, _ := c[0].f.Int("path_tid"); int32(x) != id {
			t.Fatalf("flight %d: told %v", id, c[0].f)
		}
		st := s.addAppearState(p, map[string]any{"state": uint64(0)})
		if st["state"].(uint64)&stateFlight == 0 || st["tidPathMove"] != uint32(id) {
			t.Fatalf("flight %d: state %v", id, st)
		}
		flightCmd(s, p, "pathmove_segment_end", gsproto.Obj{{K: "path_tid", V: int32(id)}, {K: "path_segment", V: int32(0)}})
		if len(pts) > 2 && s.flightOf(p.RoleID) == nil {
			t.Fatalf("flight %d ended at its beginning", id)
		}
		for i := range pts {
			if f := s.flightOf(p.RoleID); f != nil && i == f.point+1 {
				clock = clock.Add(f.due())
			}
			s.world.move(p, mapTid, pts[i].pos[0], pts[i].pos[1], pts[i].pos[2], 0)
			flightCmd(s, p, "pathmove_checkpoint", gsproto.Obj{{K: "checkpoint", V: int32(i)}})
			if f := s.flightOf(p.RoleID); f == nil || f.point != i {
				t.Fatalf("flight %d: point %d: %+v", id, i, f)
			}
		}
		s.world.move(watcher, mapTid, b[0]+3, b[1], b[2], 0)
		flightCmd(s, p, "pathmove_segment_end", gsproto.Obj{{K: "path_tid", V: int32(id)}, {K: "path_segment", V: int32(0)}})
		if s.flightOf(p.RoleID) != nil {
			t.Fatalf("flight %d does not end", id)
		}
		if c := sent(98); len(c) != 1 || c[0].role != watcher.RoleID {
			t.Fatalf("flight %d: end messages %v", id, c)
		}
	}
	t.Log(num, "flights")
	if num < 25 {
		t.Fatal("flights:", num)
	}

	// a client that says nothing more: 5 s after the time of the next point
	const id = 888
	mapTid, route, _ := s.npcs.flightRoute(id)
	pts := s.npcs.world(mapTid).flights[route]
	a, b := pts[0].pos, pts[len(pts)-1].pos
	s.jumpTo(p, mapTid, a[0], a[1], a[2], 0)
	s.flightStart(p, id)
	sent(98)
	due := s.flightOf(p.RoleID).due()
	now := time.Now()
	s.flightBeat(now.Add(due + 4*time.Second))
	if s.flightOf(p.RoleID) == nil {
		t.Fatal("over too early")
	}
	s.flightBeat(now.Add(due + 6*time.Second))
	if v := s.world.snap(p); s.flightOf(p.RoleID) != nil || v.X != b[0] || v.Z != b[2] {
		t.Fatalf("late flight: %v %v", v.X, v.Z)
	}
	if c := sent(98); len(c) == 0 || c[0].role != p.RoleID {
		t.Fatalf("the client does not know the end: %v", c)
	}

	// saved in the air: the place of the beginning
	s.jumpTo(p, mapTid, a[0], a[1], a[2], 0)
	s.flightStart(p, id)
	s.world.move(p, mapTid, b[0], b[1], b[2], 0)
	if d := s.roleValue(p, false).Detail; d.Posx != a[0] || d.Posz != a[2] {
		t.Fatalf("saved at %v %v", d.Posx, d.Posz)
	}
	// another flight cancels the first; another map ends it without a jump
	s.flightStart(p, id)
	s.jumpTo(p, 1, 0, 0, 0, 0)
	s.flightBeat(time.Now())
	if v := s.world.snap(p); s.flightOf(p.RoleID) != nil || v.WorldTid != 1 || v.X != 0 {
		t.Fatalf("flight on another map: %+v", v)
	}
	// not on a wrong map
	s.flightStart(p, id)
	if s.flightOf(p.RoleID) != nil {
		t.Fatal("a flight of another map")
	}

	// checkpoint sent too fast is rejected
	s.jumpTo(p, mapTid, a[0], a[1], a[2], 0)
	s.flightStart(p, id)
	f := s.flightOf(p.RoleID)
	if f == nil || f.due() < 2*time.Second {
		t.Skip("flight segment too short for speed check")
	}
	fastBefore := s.Stats()["flight.fast"]
	s.world.move(p, mapTid, pts[1].pos[0], pts[1].pos[1], pts[1].pos[2], 0)
	flightCmd(s, p, "pathmove_checkpoint", gsproto.Obj{{K: "checkpoint", V: int32(1)}})
	if s.Stats()["flight.fast"] != fastBefore+1 || s.flightOf(p.RoleID).point != 0 {
		t.Fatalf("fast checkpoint accepted: fast=%d point=%d", s.Stats()["flight.fast"], s.flightOf(p.RoleID).point)
	}
	clock = clock.Add(f.due())
	flightCmd(s, p, "pathmove_checkpoint", gsproto.Obj{{K: "checkpoint", V: int32(1)}})
	if s.flightOf(p.RoleID).point != 1 {
		t.Fatalf("normal checkpoint rejected: point=%d", s.flightOf(p.RoleID).point)
	}
}

// TestFlightQuest: a quest of libtask starts the flight, and others can be
// given on the way.
func TestFlightQuest(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	s := exclusiveServer(t, bin)
	const flight = 6352 // of quest 1108
	mapTid, route, _ := s.npcs.flightRoute(flight)
	s.npcs.mu.Lock()
	pts := s.npcs.world(mapTid).flights[route]
	s.npcs.mu.Unlock()
	p := exclusivePlayer(s, 1001, 80, mapTid, pts[0].pos[0], pts[0].pos[1], pts[0].pos[2])
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(1001); return ok && a.known && a.maxHP > 0 })
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] == 1 })
	give := func(q uint32) { s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(q).i64(0).b, 0, 0, 0, 0, 0, 0) }
	give(1108)
	waitFor(t, "flight", func() bool { return s.flightOf(1001) != nil })

	const quest = 1354 // a story quest of the same map
	has := func() bool {
		give(quest)
		time.Sleep(200 * time.Millisecond)
		for i := 0; i < 20; i++ { // the beat of the regions drops the answer again
			s.askQuests(map[int64][]int32{1001: {quest}})
			time.Sleep(50 * time.Millisecond)
			s.npcs.mu.Lock()
			v := s.npcs.quests[1001][quest]
			s.npcs.mu.Unlock()
			if v != 0 {
				return v == questHas
			}
		}
		return false
	}
	var at [3]float32
	s.npcs.mu.Lock()
	for _, r := range s.npcs.world(mapTid).regions {
		if r.g.req[3] == quest {
			at = [3]float32{r.g.pos[0], r.g.pos[1], r.g.pos[2]}
		}
	}
	s.npcs.mu.Unlock()
	s.world.move(p, mapTid, at[0], at[1], at[2], 0)
	if !has() || s.flightOf(1001) == nil {
		t.Fatal("no quest during the flight")
	}
}
