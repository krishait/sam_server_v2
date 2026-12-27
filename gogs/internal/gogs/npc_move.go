package gogs

import (
	"math"
	"time"
)

// npc_move.go (2026-12-09, step 2 of NPCs and monsters): NPCs and monsters
// wander around their spawn point, like the C++ gs idle AI.
//
// Original gs (AIPolicy, RestTask, NPCCruiseSession, Controller):
//
//   - NPCTemplateManager::Load: patrol_mode = MONSTER_CONFIG patroll_mode != 0,
//     patrol_range = patroll_range when above 0.1, else 4 (a service NPC
//     takes the monster of NPC_CONFIG id_src_monster). Only NPCs with
//     patrol_mode wander; the rest stand still until a fight.
//   - AIPolicy::HaveRest, every AI heartbeat (1 s) with no task: only while
//     the NPC is watched by players (NPC idle_timer > 0) NPCAIWrapper::CanRest
//     turns cruise_timer = (cruise_timer - 1) & 31 and allows a rest when it
//     is 0 or 15, so about every 16 s. RestTask lives 16 heartbeats.
//   - RestTask::Execute starts NPCCruiseSession to a random point of the box
//     spawn point +- patrol_range (CruiseAgent::StartRamble, whole metres,
//     a navmesh point); the session runs every 20 ticks (1 s) and moves
//     walk_speed metres along the path (MoveOneStep). When it ends there is
//     a 10% chance of another cruise, otherwise the rest task ends.
//   - Every step is Controller::MoveTo(pos, speed, 0, ...): NPCDispatcher::move
//     broadcasts object_move {id, pos, flags, use_time = ms since the last
//     move, speed = speed * 256 + 0.5, dir}; the first move of a run has
//     use_time 0 and flag 0x10. At the goal Controller::StopMove sends
//     object_move again with flag 0x20.
//
// gogs has no navmesh: the height is the terrain height (heightmap.bytes)
// plus the generator offset for NPCs placed on the terrain, otherwise the
// spawn height. Routes: npc_path.go.

const (
	npcHeartbeat     = time.Second
	npcRestBeats     = 16  // RestTask counter
	npcCruiseSteps   = 8   // NPCCruiseSession::SetTarget(.., 8, range)
	npcRecruiseProb  = 0.1 // RestTask::OnSessionEnd
	moveFlagFirst    = 0x10
	moveFlagStop     = 0x20
	npcDefaultPatrol = 4
)

// npcMover is the movement state of one NPC.
type npcMover struct {
	on       bool    // patrol_mode
	rng      float32 // patrol_range
	speed    float32 // walk_speed
	terrain  bool    // y follows the terrain
	offset   float32 // generator fOffsetTrn
	homeX    float32 // spawn point (NPCAIWrapper::GetPatrolPos)
	homeZ    float32
	timer    uint8 // cruise_timer
	rest     int   // heartbeats left of the rest task, 0 = no task
	cruising bool
	tx, tz   float32 // cruise goal
	steps    int     // steps of this cruise
	moved    bool    // a move was sent since the last stop (use_time)
}

// npcMoveMsg is one object_move of an NPC.
type npcMoveMsg struct {
	id      int64
	x, y, z float32
	flags   uint16
	useTime uint16
	speed   int16
	dir     uint8
}

func (t *npcTmpl) setMove(mode int64, rng, speed float64) {
	t.patrol = mode != 0
	t.patrolRange = float32(rng)
	if rng <= 0.1 {
		t.patrolRange = npcDefaultPatrol
	}
	t.walkSpeed = float32(speed)
}

// initMover fills a new NPC's movement state. Caller holds n.mu.
func (n *npcSystem) initMover(o *NPC, t npcTmpl, onTerrain bool, offset float32) {
	o.mv = npcMover{on: t.patrol && t.walkSpeed > 0, rng: t.patrolRange, speed: t.walkSpeed,
		terrain: onTerrain, offset: offset, homeX: o.X, homeZ: o.Z, timer: uint8(n.rnd.Intn(32))}
}

// moveTick is one AI heartbeat of every NPC of the loaded worlds. It returns
// the object_move commands by the roles that see the NPC.
func (n *npcSystem) moveTick() map[int64][]npcMoveMsg {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	watched := map[int64]bool{}
	for _, ids := range n.seen {
		for id := range ids {
			watched[id] = true
		}
	}
	moved := map[int64][]npcMoveMsg{}
	for _, w := range n.worlds {
		for _, o := range w.npcs {
			if n.warHidden(w, o) {
				continue
			}
			if o.walking() { // npc_path.go
				if msgs := n.pathBeat(w, o); len(msgs) > 0 {
					moved[o.ID] = msgs
				}
				continue
			}
			if !o.mv.on || o.ai != nil { // fighting: npc_ai.go
				continue
			}
			if msgs := n.npcBeat(w, o, watched[o.ID]); len(msgs) > 0 {
				moved[o.ID] = msgs
			}
		}
	}
	if len(moved) == 0 {
		return nil
	}
	out := map[int64][]npcMoveMsg{}
	for role, ids := range n.seen {
		for id := range ids {
			if m, ok := moved[id]; ok {
				out[role] = append(out[role], m...)
			}
		}
	}
	return out
}

// npcBeat is one heartbeat of one wandering NPC. Caller holds n.mu.
func (n *npcSystem) npcBeat(w *npcWorld, o *NPC, watched bool) []npcMoveMsg {
	m := &o.mv
	var out []npcMoveMsg
	if m.rest == 0 {
		if !watched {
			return nil
		}
		m.timer = (m.timer - 1) & 31 // NPCAIWrapper::CanRest
		if m.timer != 0 && m.timer != 15 {
			return nil
		}
		m.rest = npcRestBeats
		n.startCruise(o)
	}
	if m.cruising {
		out = append(out, n.cruiseStep(w, o)...)
		if !m.cruising { // the cruise ended: another one or the end of the rest
			if n.rnd.Float64() < npcRecruiseProb {
				n.startCruise(o)
			} else {
				m.rest = 0
				return out
			}
		}
	}
	m.rest--
	if m.rest <= 0 { // RestTask ran out
		m.rest = 0
		if m.cruising {
			m.cruising = false
			out = append(out, n.stopMsg(o))
		}
	}
	return out
}

// startCruise picks the goal: a whole-metre point of spawn +- patrol_range.
func (n *npcSystem) startCruise(o *NPC) {
	m := &o.mv
	r := int(m.rng)
	if r < 1 {
		r = 1
	}
	m.tx = float32(math.Floor(float64(m.homeX))) - float32(r) + float32(n.rnd.Intn(2*r+1))
	m.tz = float32(math.Floor(float64(m.homeZ))) - float32(r) + float32(n.rnd.Intn(2*r+1))
	m.cruising, m.steps = true, 0
}

// cruiseStep moves walk_speed metres to the goal (NPCCruiseSession::Run).
func (n *npcSystem) cruiseStep(w *npcWorld, o *NPC) []npcMoveMsg {
	m := &o.mv
	dx, dz := m.tx-o.X, m.tz-o.Z
	dist := float32(math.Hypot(float64(dx), float64(dz)))
	if dist < 0.0316 { // already there (moved^2 < 0.001)
		m.cruising = false
		if m.moved {
			return []npcMoveMsg{n.stopMsg(o)}
		}
		return nil
	}
	step := m.speed
	arrive := step >= dist
	if arrive {
		step = dist
	}
	n.setNPCPos(w, o, o.X+dx/dist*step, o.Z+dz/dist*step)
	o.Dir = dirByte([3]float32{dx, 0, dz})
	m.steps++
	if arrive || m.steps >= npcCruiseSteps {
		m.cruising = false
		return []npcMoveMsg{n.stopMsg(o)}
	}
	msg := npcMoveMsg{id: o.ID, x: o.X, y: o.Y, z: o.Z, speed: speedFixed(m.speed), dir: o.Dir, useTime: 1000}
	if !m.moved {
		msg.useTime, msg.flags = 0, moveFlagFirst
	}
	m.moved = true
	return []npcMoveMsg{msg}
}

// stopMsg is Controller::StopMove: object_move with flag 0x20.
func (n *npcSystem) stopMsg(o *NPC) npcMoveMsg {
	msg := npcMoveMsg{id: o.ID, x: o.X, y: o.Y, z: o.Z, flags: moveFlagStop, speed: speedFixed(o.mv.speed), dir: o.Dir}
	if o.mv.moved {
		msg.useTime = 1000
	}
	o.mv.moved = false
	return msg
}

// setNPCPos moves an NPC (height from the terrain) and keeps its grid cell.
func (n *npcSystem) setNPCPos(w *npcWorld, o *NPC, x, z float32) {
	o.X, o.Z = x, z
	if o.mv.terrain {
		if h, ok := w.terrain.HeightAt(x, z); ok {
			o.Y = h + o.mv.offset
		}
	}
	k := cellKey{world: w.tid, cx: int32(math.Floor(float64(x / n.radius))), cz: int32(math.Floor(float64(z / n.radius)))}
	if k == o.cell {
		return
	}
	old := w.cells[o.cell]
	for i, v := range old {
		if v == o {
			w.cells[o.cell] = append(old[:i:i], old[i+1:]...)
			break
		}
	}
	o.cell = k
	w.cells[k] = append(w.cells[k], o)
}

func speedFixed(v float32) int16 { return int16(v*256 + 0.5) }

// startNPCMoves runs the NPC heartbeat until stopNPCMoves.
func (s *Server) startNPCMoves() {
	if s.npcs == nil || s.npcs.stop != nil {
		return
	}
	stop := make(chan struct{})
	s.npcs.stop = stop
	s.startNPCAI(stop) // npc_ai.go
	go func() {
		t := time.NewTicker(npcHeartbeat)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				s.npcMoveBeat()
			}
		}
	}()
}

func (s *Server) stopNPCMoves() {
	if s.npcs != nil && s.npcs.stop != nil {
		close(s.npcs.stop)
		s.npcs.stop = nil
	}
}

// npcMoveBeat sends the moves of one heartbeat.
func (s *Server) npcMoveBeat() {
	s.npcs.spawnBeat(s.npcs.now()) // spawner.go
	s.regionBeat()                 // region.go
	s.flightBeat(time.Now())       // pathmove.go
	s.cruiseBeat(time.Now())       // cruise.go
	s.bindBeat(time.Now())         // bind.go
	s.sceneBeat()                  // commander.go
	s.cmazeBeat(time.Now())         // chaosmaze.go
	defer s.npcFlush()
	for role, msgs := range s.npcs.moveTick() {
		p := s.world.Get(role)
		if p == nil {
			continue
		}
		for _, m := range msgs {
			s.sendCmd(p, "object_move", map[string]any{"id": m.id, "x": m.x, "y": m.y, "z": m.z,
				"flags": m.flags, "use_time": m.useTime, "speed": m.speed, "face_dir": m.dir})
		}
		s.count("npc.moves")
	}
}
