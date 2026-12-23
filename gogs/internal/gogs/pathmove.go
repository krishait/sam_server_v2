package gogs

import (
	"log"
	"math"
	"time"

	"samnet/internal/gsproto"
)

// pathmove.go: flights of a player along a route (a wyvern, a boat, a wind).
//
// Original gs (TaskInterface::ForceMove, PlayerImpl::StartPathMove,
// PlayerPathMove): a quest names a NAVIGATE_MOVE_CONFIG record; its segment has
// a route of bezier.bytes with sample points and their times. The client flies
// by itself, sends its places (player_move) and tells every sample point it
// passed (pathmove_checkpoint) and the end (pathmove_segment_end); the server
// tells the others (player_pathmove_start / _segment_end, state 0x8000000000 in
// the player's info) and watches the time: 5 s without the next point and the
// flight is over, the player stands at its end. One who leaves the game in the
// air comes back at the beginning. No quest can be handed in meanwhile.
//
// Every record of the data has one segment without a buff, a QTE or a place for
// a failure, so those parts of PlayerPathMove are not here, nor is the check
// that the client is not faster than the route.

const (
	stateFlight = uint64(0x8000000000)

	flightStartFar = 6    // metres: put at the beginning of the route
	flightEndFar   = 4    // metres: put at the end
	flightPointFar = 60   // metres to a sample point that counts
	flightLate     = 5000 // ms
)

// pathSample is a sample point of a route (MotionPath).
type pathSample struct {
	pos [3]float32
	at  float32 // seconds from the start
}

type flight struct {
	id    int32
	world int32
	pts   []pathSample
	stay  int32 // ms at the end
	point int   // the last sample point passed
	since time.Time
}

// flightRoute reads a NAVIGATE_MOVE_CONFIG record: the map, the route and the
// stay at its end.
func (n *npcSystem) flightRoute(id int32) (mapTid, route, stay int32) {
	if n == nil || n.elems == nil {
		return 0, 0, 0
	}
	r, err := n.elems.GetByName("NAVIGATE_MOVE_CONFIG", uint32(id))
	if err != nil || len(r.Raw) < 212 {
		return 0, 0, 0
	}
	return int32(le32(r.Raw, 28)), int32(le32(r.Raw, 8)), int32(le32(r.Raw, 16))
}

func (f *flight) far(p Player, i int, m float64) bool {
	a := f.pts[i].pos
	dx, dy, dz := float64(p.X-a[0]), float64(p.Y-a[1]), float64(p.Z-a[2])
	return dx*dx+dy*dy+dz*dz > m*m
}

// due is how long the way to the next sample point takes.
func (f *flight) due() time.Duration {
	if f.point+1 < len(f.pts) {
		return time.Duration(float64(f.pts[f.point+1].at-f.pts[f.point].at) * float64(time.Second))
	}
	return time.Duration(f.stay) * time.Millisecond
}

func (s *Server) flightOf(role int64) *flight {
	s.flightMu.Lock()
	defer s.flightMu.Unlock()
	return s.flights[role]
}

// flightStart is PlayerImpl::StartPathMove.
func (s *Server) flightStart(p *Player, id int32) {
	n := s.npcs
	if n == nil || s.isDead(p) {
		return
	}
	v := s.world.snap(p)
	mapTid, route, stay := n.flightRoute(id)
	n.mu.Lock()
	var pts []pathSample
	if w := n.world(v.WorldTid); w != nil {
		pts = w.flights[route]
	}
	n.mu.Unlock()
	if len(pts) < 2 || s.mapTid(v.WorldTid) != mapTid {
		log.Printf("gogs: role %d flight %d (route %d of map %d) refused in world %d", p.RoleID, id, route, mapTid, v.WorldTid)
		s.count("flight.refused")
		return
	}
	if s.flightOf(p.RoleID) != nil {
		s.flightCancel(p)
		v = s.world.snap(p)
	}
	f := &flight{id: id, world: v.WorldTid, pts: pts, stay: stay, since: time.Now()}
	if a := pts[0].pos; f.far(v, 0, flightStartFar) {
		s.jumpTo(p, v.WorldTid, a[0], a[1], a[2], v.Dir)
	}
	s.mountOff(p)
	s.flightMu.Lock()
	if s.flights == nil {
		s.flights = map[int64]*flight{}
	}
	s.flights[p.RoleID] = f
	s.flightMu.Unlock()
	s.flightTell(p.RoleID, true)
	s.flightSend(p, "player_pathmove_start", id, true)
	s.count("flight.start")
}

// flightTell: no quest is handed in on the way (PlayerImpl::IsDeliverLegal).
// skillhost op 0x26 {i64 role, u8 on}.
func (s *Server) flightTell(role int64, on bool) {
	if s.combat != nil {
		s.combat.link.send(0x26, (&skillW{}).i64(role).u8(uint8(b2i(on))))
	}
}

func (s *Server) flightSend(p *Player, cmd string, id int32, self bool) {
	m := map[string]any{"pid": p.RoleID, "path_tid": uint32(id), "path_segment": int32(0)}
	if self {
		s.sendCmd(p, cmd, m)
	}
	for _, o := range s.world.watchers(p) {
		s.sendCmd(o, cmd, m)
	}
}

// flightDrop takes the flight f away; false when it is already over.
func (s *Server) flightDrop(role int64, f *flight) bool {
	s.flightMu.Lock()
	defer s.flightMu.Unlock()
	if f == nil || s.flights[role] != f {
		return false
	}
	delete(s.flights, role)
	return true
}

// flightEnd is PlayerPathMove::End. self: the client does not know it yet.
func (s *Server) flightEnd(p *Player, f *flight, self bool) {
	if !s.flightDrop(p.RoleID, f) {
		return
	}
	s.flightTell(p.RoleID, false)
	s.flightSend(p, "player_pathmove_segment_end", f.id, self)
	last := len(f.pts) - 1
	if v := s.world.snap(p); v.WorldTid == f.world && f.far(v, last, flightEndFar) {
		a := f.pts[last].pos
		s.jumpTo(p, f.world, a[0], a[1], a[2], v.Dir)
	}
	s.count("flight.end")
}

// flightCancel is PlayerPathMove::Cancel: back to the beginning.
func (s *Server) flightCancel(p *Player) {
	f := s.flightOf(p.RoleID)
	if !s.flightDrop(p.RoleID, f) {
		return
	}
	a, v := f.pts[0].pos, s.world.snap(p)
	if v.WorldTid == f.world {
		s.jumpTo(p, f.world, a[0], a[1], a[2], v.Dir)
	}
	s.flightTell(p.RoleID, false)
	s.flightSend(p, "player_pathmove_segment_end", f.id, true)
}

// flightPlace: a role saved in the air is saved where the flight began (gs
// cancels the flight of one who leaves).
func (s *Server) flightPlace(role int64, at *place) {
	if f := s.flightOf(role); f != nil && at.world == f.world {
		at.x, at.y, at.z = f.pts[0].pos[0], f.pts[0].pos[1], f.pts[0].pos[2]
	}
}

func (s *Server) flightLeave(role int64) {
	s.flightMu.Lock()
	defer s.flightMu.Unlock()
	delete(s.flights, role)
}

// flightBeat is PlayerPathMove::OnHeartbeat, once a second.
func (s *Server) flightBeat(now time.Time) {
	s.flightMu.Lock()
	all := make(map[int64]*flight, len(s.flights))
	for role, f := range s.flights {
		all[role] = f
	}
	late := func(f *flight) bool { return now.Sub(f.since)-f.due() > flightLate*time.Millisecond }
	over := map[int64]bool{}
	for role, f := range all {
		over[role] = late(f)
	}
	s.flightMu.Unlock()
	for role, f := range all {
		p := s.world.Get(role)
		switch {
		case p == nil:
			s.flightDrop(role, f)
		case s.world.snap(p).WorldTid != f.world || s.isDead(p): // __Abort
			if s.flightDrop(role, f) {
				s.flightTell(role, false)
				s.flightSend(p, "player_pathmove_segment_end", f.id, true)
			}
		case over[role]: // __CheckCripple
			s.count("flight.late")
			s.flightEnd(p, f, true)
		}
	}
}

func (s *Server) handleFlightCmd(p *Player, name string, m gsproto.Obj) bool {
	switch name {
	case "pathmove_checkpoint": // PlayerPathMove::CmdUpdateCheckPoint
		i, _ := m.Int("checkpoint")
		v := s.world.snap(p)
		s.flightMu.Lock()
		if f := s.flights[p.RoleID]; f != nil && int(i) == f.point+1 && int(i) < len(f.pts) && !f.far(v, int(i), flightPointFar) {
			f.point, f.since = int(i), time.Now()
		}
		s.flightMu.Unlock()
	case "pathmove_segment_end": // CmdSegmentEnd
		seg, _ := m.Int("path_segment")
		f := s.flightOf(p.RoleID)
		if f == nil || seg != 0 {
			return true
		}
		last := len(f.pts) - 1
		s.flightMu.Lock()
		at := f.point
		s.flightMu.Unlock()
		if at == last || at == last-1 && !f.far(s.world.snap(p), last, flightEndFar) {
			s.flightEnd(p, f, false)
		}
	case "pathmove_qte": // no route has one
	default:
		return false
	}
	return true
}

// addFlightState is the part of S2C MakePlayerState.
func (s *Server) addFlightState(st map[string]any, v uint64, role int64) uint64 {
	if f := s.flightOf(role); f != nil {
		v |= stateFlight
		st["tidPathMove"], st["pathMoveSeg"] = uint32(f.id), int8(0)
	}
	return v
}

// readFlight reads the sample points of a route.
func readFlight(r *regionReader) []pathSample {
	var out []pathSample
	for k := r.i32(); k > 0 && !r.bad; k-- {
		p := pathSample{pos: [3]float32{r.f32(), r.f32(), r.f32()}, at: r.f32()}
		r.skip(4)
		if math.IsNaN(float64(p.at)) {
			r.bad = true
		}
		out = append(out, p)
	}
	return out
}
