package gogs

import (
	"log"
	"time"
	"unicode/utf16"

	"samnet/internal/uproto"
)

// cruise.go: the parade of a wedding on map 4.
//
// Original gs (form_marriage_relation, CoupleCruiseBuff, SinglePath): ctrl says
// that the two are married (FormMarriageRelation). For cruise_duration seconds
// both have a buff that takes them along the route of COUPLE_CONFIG, one way
// point a second; the client drives the car along the same route by itself from
// StartTime on. Then they stand at the two places of the config. One who comes
// back during the parade takes his seat again. The number of the wedding and
// the two go into the scene data 11-13 of the map: policy157.lua makes the
// guests' chests and fireworks of it for half an hour.

const (
	stateParade    = uint64(0x800000000)
	paradeLeastWay = 5 * time.Second // PlayerImpl::OnMarryInfoNotify: less than that is not worth it
)

// bezSeg is a cubic segment of a route.
type bezSeg struct {
	a, c1, c2, b [3]float32
	length       float32
}

func (g *bezSeg) at(t float32) (p [3]float32) {
	u := 1 - t
	for j := range p {
		p[j] = u*u*u*g.a[j] + 3*u*u*t*g.c1[j] + 3*u*t*t*g.c2[j] + t*t*t*g.b[j]
	}
	return
}

// paradeWay is where the car is at every second of the route (BezierWalker:
// a segment takes length / speed, its parameter goes evenly).
func paradeWay(segs []bezSeg, speed float32) [][3]float32 {
	if speed <= 0 || len(segs) == 0 {
		return nil
	}
	var out [][3]float32
	next, from := 0, 0 // ms
	for i := range segs {
		dur := int(segs[i].length * 1000 / speed)
		for ; dur > 0 && next < from+dur; next += 1000 {
			out = append(out, segs[i].at(float32(next-from)/float32(dur)))
		}
		from += dur
	}
	return append(out, segs[len(segs)-1].b)
}

// cruisePair is the last wedding of the line (Game::_cruise_couple).
type cruisePair struct {
	husband, wife int64
	start, end    time.Time
	index         int32
}

type cruise struct {
	world      int32
	start, end time.Time
	index      int32
	spouse     int64
	step       int
}

func (s *Server) cruising(role int64) bool {
	s.couples.cruiseMu.Lock()
	defer s.couples.cruiseMu.Unlock()
	return s.couples.cruises[role] != nil
}

// paradeRoute is the way of the car in a world.
func (s *Server) paradeRoute(world int32) [][3]float32 {
	n := s.npcs
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if w := n.world(world); w != nil {
		return w.parade
	}
	return nil
}

// weddingStart is form_marriage_relation.
func (s *Server) weddingStart(m *uproto.FormMarriageRelation) {
	conf := s.coupleConf()
	he, she := s.world.Get(m.Roleid), s.world.Get(m.SpouseId)
	if conf == nil || he == nil || she == nil || s.isDead(he) || s.isDead(she) {
		return
	}
	now := time.Now()
	name := func(p *Player) string {
		s.world.mu.Lock()
		defer s.world.mu.Unlock()
		return roleName(p.Name)
	}
	pair := cruisePair{husband: m.Roleid, wife: m.SpouseId, start: now, end: now.Add(conf.cruise), index: m.WeddingIndex}
	t := &s.couples
	t.cruiseMu.Lock()
	t.pair = pair
	t.cruiseMu.Unlock()
	world := s.world.snap(he).WorldTid
	log.Printf("gogs: roles %d and %d are married (wedding %d, world %d)", m.Roleid, m.SpouseId, m.WeddingIndex, world)
	s.count("couple.married")
	for _, p := range []*Player{he, she} {
		s.couples.mu.Lock()
		c := s.coupleRole(p)
		c.id, c.status, c.wedding = m.MarryId, m.MarryStatus, m.WeddingIndex
		if c.spouse = m.SpouseId; p == she {
			c.spouse = m.Roleid
		}
		s.couples.mu.Unlock()
	}
	s.coupleShow(he, m.Roleid, m.SpouseId, int32(m.MarryStatus))
	s.cruiseStart(he, &pair)
	s.cruiseStart(she, &pair)
	if n := s.npcs; n != nil {
		names := [2]string{name(she), name(he)} // in this order in gs
		n.mu.Lock()
		n.ext.wedding = names
		n.setScene(world, sceneWedding, m.WeddingIndex+1)
		n.setScene(world, sceneWeddingRole, int32(uint32(m.Roleid)))
		n.setScene(world, sceneWeddingWife, int32(uint32(m.SpouseId)))
		n.mu.Unlock()
		s.npcFlush()
	}
}

func roleName(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return string(utf16.Decode(u))
}

// cruiseStart is CoupleCruiseBuff::OnAttach.
func (s *Server) cruiseStart(p *Player, pair *cruisePair) {
	v := s.world.snap(p)
	way := s.paradeRoute(v.WorldTid)
	s.bindLeave(p)
	s.flightCancel(p)
	s.mountOff(p)
	s.gatherStop(p.RoleID, "parade")
	if len(way) == 0 {
		return
	}
	c := &cruise{world: v.WorldTid, start: pair.start, end: pair.end, index: pair.index, spouse: pair.husband}
	if p.RoleID == pair.husband {
		c.spouse = pair.wife
	}
	c.step = min(max(int(time.Since(pair.start)/time.Second), 0), len(way)-1)
	t := &s.couples
	t.cruiseMu.Lock()
	if t.cruises == nil {
		t.cruises = map[int64]*cruise{}
	}
	t.cruises[p.RoleID] = c
	t.cruiseMu.Unlock()
	at := way[c.step]
	s.cruiseMove(p, c, at, v.Dir)
	s.cruiseSend(p, c, "player_cruise_start", map[string]any{"StartTime": pair.start.Unix(), "x": at[0], "y": at[1], "z": at[2], "WeddingIndex": c.index})
	s.count("cruise.start")
}

// cruiseMove puts the player at a point of the route: the car takes him there
// on every client, so nobody is told of the step itself.
func (s *Server) cruiseMove(p *Player, c *cruise, at [3]float32, dir uint8) {
	s.applyDiff(p, s.world.move(p, c.world, at[0], at[1], at[2], dir), nil)
	s.refreshNPCs(p)
	s.combatMoved(p)
}

// cruiseSend names him and her: the client seats them by that.
func (s *Server) cruiseSend(p *Player, c *cruise, cmd string, m map[string]any) {
	m["GroomId"], m["BrideId"] = p.RoleID, c.spouse
	if p.Gender == 1 {
		m["GroomId"], m["BrideId"] = c.spouse, p.RoleID
	}
	s.sendCmd(p, cmd, m)
	for _, o := range s.world.watchers(p) {
		s.sendCmd(o, cmd, m)
	}
}

// cruiseBack: one of the pair comes into the world during the parade.
func (s *Server) cruiseBack(p *Player, c coupleState) {
	conf := s.coupleConf()
	t := &s.couples
	t.cruiseMu.Lock()
	pair, on := t.pair, t.cruises[p.RoleID] != nil
	t.cruiseMu.Unlock()
	if conf == nil || on || p.RoleID != pair.husband && p.RoleID != pair.wife || time.Until(pair.end) < paradeLeastWay || c.status < marryMarried {
		return
	}
	if world := s.world.snap(p).WorldTid; s.mapTid(world) == conf.world && s.sceneData(world, sceneWedding) > 0 {
		s.cruiseStart(p, &pair)
	}
}

func (s *Server) cruiseDrop(role int64, c *cruise) bool {
	t := &s.couples
	t.cruiseMu.Lock()
	defer t.cruiseMu.Unlock()
	if t.cruises[role] != c {
		return false
	}
	delete(t.cruises, role)
	return true
}

// cruiseLeave: he leaves the line, the parade goes on without him.
func (s *Server) cruiseLeave(p *Player) {
	t := &s.couples
	t.cruiseMu.Lock()
	c := t.cruises[p.RoleID]
	delete(t.cruises, p.RoleID)
	t.cruiseMu.Unlock()
	if c == nil {
		return
	}
	s.cruiseSend(p, c, "player_cruise_end", map[string]any{})
	if conf := s.coupleConf(); conf != nil && s.world.snap(p).WorldTid == c.world { // saved on the ground
		at := conf.ends[b2i(p.Gender == 1)]
		s.world.move(p, c.world, at[0], at[1], at[2], s.world.snap(p).Dir)
	}
}

// cruiseEnd is CoupleCruiseBuff::OnDetach.
func (s *Server) cruiseEnd(p *Player, c *cruise) {
	if !s.cruiseDrop(p.RoleID, c) {
		return
	}
	s.cruiseSend(p, c, "player_cruise_end", map[string]any{})
	if conf := s.coupleConf(); conf != nil && s.world.snap(p).WorldTid == c.world {
		at := conf.ends[b2i(p.Gender == 1)]
		s.jumpTo(p, c.world, at[0], at[1], at[2], s.world.snap(p).Dir)
	}
	s.count("cruise.end")
}

// cruiseBeat is CoupleCruiseBuff::Heartbeat, once a second.
func (s *Server) cruiseBeat(now time.Time) {
	t := &s.couples
	t.cruiseMu.Lock()
	all := make(map[int64]*cruise, len(t.cruises))
	for role, c := range t.cruises {
		all[role] = c
	}
	t.cruiseMu.Unlock()
	for role, c := range all {
		p := s.world.Get(role)
		if p == nil {
			s.cruiseDrop(role, c)
			continue
		}
		way := s.paradeRoute(c.world)
		v := s.world.snap(p)
		if v.WorldTid != c.world || s.isDead(p) || !now.Before(c.end) || len(way) == 0 {
			s.cruiseEnd(p, c)
			continue
		}
		last := len(way) - 1
		if c.step >= last {
			continue
		}
		c.step = min(max(int(now.Sub(c.start)/time.Second), c.step+1), last)
		at := way[c.step]
		s.cruiseMove(p, c, at, v.Dir)
		s.cruiseSend(p, c, "player_cruise_pos", map[string]any{"FormGroom": uint8(b2i(p.Gender != 1)), "StartTime": c.start.Unix(), "stop_move": uint8(b2i(c.step == last)),
			"x": at[0], "y": at[1], "z": at[2], "WeddingIndex": c.index})
	}
}
