package gogs

import (
	"log"
	"math"
	"os"
)

// npc_path.go (2026-12-22): monsters that walk a route.
//
// Original gs (PathManager::Init, BasePatrolAgent, PatrolTask,
// NPCPatrolSession): bezier.bytes of the map has the routes, cubic Bezier
// segments between points; gs cuts them into way points. The generator (or
// AIOBJ:ChangePath, trigger op switch_path) names the route, what happens at
// its end (0 stop there, 1 back the same way, 2 start over) and the speed (0
// walk, 1 run). The monster walks while it does not fight and goes on after
// the fight. At the end of a route of kind 0 the script gets OnEventPathEnd.

type npcPath struct {
	id   int32
	loop int
	run  bool
	pts  [][3]float32
	next int
	back bool
	done bool
}

const pathStep = 1.0 // metres between way points

// loadPaths reads the routes of a map (BezierMan::Load).
func (n *npcSystem) loadPaths(w *npcWorld, file string) {
	w.paths = map[int32][][3]float32{}
	w.flights = map[int32][]pathSample{} // pathmove.go
	b, err := os.ReadFile(file)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("gogs: world %d paths: %v", w.tid, err)
		}
		return
	}
	r := &regionReader{b: b}
	ver, cnt := r.i32(), r.i32()
	if ver < 1 || ver > 4 {
		log.Printf("gogs: world %d paths: version %d", w.tid, ver)
		return
	}
	vec := func() [3]float32 { return [3]float32{r.f32(), r.f32(), r.f32()} }
	couple := parseCouple(n.elems) // couple.go
	for ; cnt > 0 && !r.bad; cnt-- {
		id := r.i32()
		r.text()
		r.skip(4)
		if ver > 1 {
			r.skip(5)
		}
		r.skip(10) // two ints, moves of players (never set), parade
		if ver > 3 {
			r.skip(1)
		}
		var pts [][3]float32
		for k := r.i32(); k > 0 && !r.bad; k-- {
			pts = append(pts, vec())
			r.skip(16) // direction, radius
			if ver > 2 {
				r.skip(4)
			}
		}
		var out [][3]float32
		var segs []bezSeg
		for k := r.i32(); k > 0 && !r.bad; k-- {
			c1, c2 := vec(), vec()
			head, tail, length := int(r.i32()), int(r.i32()), r.f32()
			if head < 0 || tail < 0 || head >= len(pts) || tail >= len(pts) {
				continue
			}
			out = append(out, bezier(pts[head], c1, c2, pts[tail], length, len(out) == 0)...)
			segs = append(segs, bezSeg{pts[head], c1, c2, pts[tail], length})
		}
		if ver > 1 {
			if l := readFlight(r); len(l) > 1 && !r.bad { // only routes of players have them
				w.flights[id] = l
			}
			r.skip(24 * int(max(r.i32(), 0)))
		}
		if !r.bad && len(out) > 0 {
			w.paths[id] = out
			if couple != nil && id == couple.route {
				w.parade = paradeWay(segs, couple.speed) // cruise.go
			}
		}
	}
	if r.bad {
		log.Printf("gogs: world %d paths: file cut off", w.tid)
	}
}

// bezier cuts one segment into points about pathStep apart.
func bezier(a, c1, c2, b [3]float32, length float32, first bool) [][3]float32 {
	k := int(math.Ceil(float64(length / pathStep)))
	k = min(max(k, 1), 1000)
	var out [][3]float32
	for i := 0; i <= k; i++ {
		if i == 0 && !first {
			continue
		}
		t := float32(i) / float32(k)
		u := 1 - t
		var p [3]float32
		for j := range p {
			p[j] = u*u*u*a[j] + 3*u*u*t*c1[j] + 3*u*t*t*c2[j] + t*t*t*b[j]
		}
		out = append(out, p)
	}
	return out
}

// setPath is AIPolicy::ChangePath: id 0 takes the route away. Caller holds n.mu.
func (n *npcSystem) setPath(w *npcWorld, o *NPC, id int32, loop int, run bool) {
	o.path = nil
	pts := w.paths[id]
	if id <= 0 || len(pts) == 0 {
		return
	}
	if loop < 0 || loop > 2 {
		loop = 0
	}
	o.path = &npcPath{id: id, loop: loop, run: run, pts: pts}
	o.mv.cruising, o.mv.rest = false, 0
}

// walking: the NPC is on a route now.
func (o *NPC) walking() bool { return o.path != nil && !o.path.done && o.ai == nil }

func (p *npcPath) advance() {
	last := len(p.pts) - 1
	switch p.loop {
	case 0:
		if p.next++; p.next > last {
			p.next, p.done = last, true
		}
	case 1:
		if p.back {
			if p.next--; p.next < 0 {
				p.next, p.back = 0, false
			}
		} else if p.next++; p.next > last {
			p.next, p.back = last, true
		}
	default:
		if p.next++; p.next > last {
			p.next = 0
		}
	}
}

// pathBeat walks one second along the route. Caller holds n.mu.
func (n *npcSystem) pathBeat(w *npcWorld, o *NPC) []npcMoveMsg {
	p, m := o.path, &o.mv
	speed := m.speed
	if p.run {
		if v := npcAIParamsOf(o.cb.raw).run; v > 0 {
			speed = v
		}
	}
	if o.cb.dead || speed <= 0 || o.cb.seal&(sealRoot|sealIdle) != 0 || (o.sc != nil && o.sc.task != nil) {
		if m.moved {
			return []npcMoveMsg{n.stopMsg(o)}
		}
		return nil
	}
	left := speed
	x, y, z := o.X, o.Y, o.Z
	fx, fz := x, z
	for i := 0; left > 0 && !p.done && i <= len(p.pts)*2; i++ {
		t := p.pts[p.next]
		d := dist2D(x, z, t[0], t[2])
		if d > left {
			k := left / d
			x, y, z = x+(t[0]-x)*k, y+(t[1]-y)*k, z+(t[2]-z)*k
			break
		}
		x, y, z = t[0], t[1], t[2]
		left -= d
		p.advance()
	}
	n.setNPCPos(w, o, x, z)
	o.Y = y // the route lies on the ground
	if dx, dz := x-fx, z-fz; dx != 0 || dz != 0 {
		o.Dir = dirByte([3]float32{dx, 0, dz})
	}
	m.homeX, m.homeZ = x, z
	if p.done {
		msg := n.stopMsg(o)
		msg.speed = speedFixed(speed)
		n.scriptEvent(w, o, "OnEventPathEnd", int64(p.id)) // mobscript.go
		return []npcMoveMsg{msg}
	}
	msg := npcMoveMsg{id: o.ID, x: x, y: y, z: z, speed: speedFixed(speed), dir: o.Dir, useTime: 1000}
	if !m.moved {
		msg.useTime, msg.flags = 0, moveFlagFirst
	}
	m.moved = true
	return []npcMoveMsg{msg}
}
