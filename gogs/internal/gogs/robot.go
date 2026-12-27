package gogs

// robot.go: offline hosting, the button in the settings that lets the
// character fight on while the player is away.
//
// C2S offline_robot (91) {i8 skills, i8 revive, i8 clear fatigue}, gs
// PlayerController::CommandHandler: not in a dungeon (error 0x4f3), not on the
// cross server (3), nothing while he is bound to another player; without
// minutes left offline_robot_re (282) 0x9d. The minutes are reputation 55.
// Then PlayerAI::OnBegin, CommonCommand 6 to ctrl {role, 0} (ctrl keeps the
// role in the game when the client goes, net_v2 offline_robot.go) and
// offline_robot_re 0; the client leaves by itself.
//
// PlayerAI::OnHeartbeat, once a second:
//   - every 60 s one minute less; at 0 CommonCommand 6 {role, 1}: ctrl throws
//     the role out;
//   - dead: with the setting he revives for free at the place of revival and
//     runs back, otherwise he lies there until the time is over;
//   - fatigue 2000 with VIP above 5 and the setting: clear_fatigue;
//   - a target: the nearest monster in sight he may attack, lost when dead or
//     125 m away; more than 35 m from where he was left he goes back first;
//   - SelectSkill: the lucky skill of the companions, the skill buttons 4 to 1
//     and the basic attack, those the player switched on; a button goes on
//     with the next skill of its row when it is pressed again within 5 s;
//   - too far: PlayerFollowTargetSession, a step every half a second, given up
//     after 5 s without a cast; ten beats without a cast: back to his place;
//   - on the way back longer than 30 s, or no way: he is put there.
//
// Not as gs: he attacks no players (gs does it in the PK mode for everybody),
// he is not immune on the way back, and a
// monster he could not reach is left alone for a minute.

import (
	"encoding/binary"
	"log"
	"math"
	"sync"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

const (
	repuRobot          = 55 // minutes left
	commonOfflineRobot = 6  // CommonCommand, line -> ctrl
	errRobotDungeon    = 0x4f3
	errRobotNoTime     = 0x9d
	robotStep          = 500 * time.Millisecond
	robotLeash         = 35  // m from his place
	robotLose          = 125 // m to a target
	robotChain         = 5 * time.Second
	robotChaseBeats    = 5
	robotTries         = 10
	robotHomeBeats     = 30
	robotSkip          = time.Minute
	robotFatigue       = 2000
	robotVip           = 5
)

type robot struct {
	role            int64
	skills          uint8 // bit k: button k (0 the basic attack, 5 the lucky skill)
	revive, fatigue bool

	mu     sync.Mutex
	home   place
	beats  int
	rows   [6][]int32 // the skills of a button in their order
	chain  [6]int
	until  [6]time.Time
	target int64
	mode   int // robotFight ..
	inMode int // beats in this mode
	tries  int // beats without a cast
	died   bool
	asked  time.Time           // skillhost picks a skill since then
	skip   map[int64]time.Time // monsters he cannot reach, until then
	sent   []int               // which button each skill of the question belongs to
	near   float32
	way    [][3]float32
	moving bool
}

const (
	robotFight = iota
	robotChase
	robotBack
)

type robotSt struct {
	mu sync.Mutex
	m  map[int64]*robot
}

func (s *Server) robotOf(role int64) *robot {
	s.robots.mu.Lock()
	defer s.robots.mu.Unlock()
	return s.robots.m[role]
}

func (s *Server) robotStart(p *Player, skills uint8, revive, fatigue bool) {
	v := s.world.snap(p)
	switch {
	case s.instOfKey(v.WorldTid) != nil:
		s.errMsg(p, errRobotDungeon)
		return
	case s.centralLine() || s.combat == nil || s.npcs == nil:
		s.errMsg(p, 3)
		return
	case s.bindOf(p.RoleID).typ != 0 || s.flightOf(p.RoleID) != nil || s.cruising(p.RoleID):
		return
	case s.repuOf(p, repuRobot) <= 0:
		s.sendCmd(p, "offline_robot_re", map[string]any{"retcode": int32(errRobotNoTime)})
		return
	}
	r := &robot{role: p.RoleID, skills: skills | 1, revive: revive, fatigue: fatigue, home: place{v.WorldTid, v.X, v.Y, v.Z, v.Dir}}
	r.rows = s.robotRows(p)
	s.robots.mu.Lock()
	if s.robots.m == nil {
		s.robots.m = map[int64]*robot{}
	}
	s.robots.m[p.RoleID] = r
	s.robots.mu.Unlock()
	log.Printf("gogs: role %d fights on by itself, %d minutes left, skills %06b, world %d (%.1f, %.1f)", p.RoleID, s.repuOf(p, repuRobot), r.skills, v.WorldTid, v.X, v.Z)
	s.count("robot.start")
	s.gatherStop(p.RoleID, "robot")
	s.mountOff(p)
	_ = s.ctrl.send(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonOfflineRobot, P1_64: p.RoleID})
	s.sendCmd(p, "offline_robot_re", map[string]any{"retcode": int32(0)})
	go s.robotRun(p, r)
}

// robotRows is PlayerTemplate::GetProfSkillSet with the rows he chose
// (PlayerBranchSketch) and ServantManager::GetCurLuckSkillID.
func (s *Server) robotRows(p *Player) (rows [6][]int32) {
	a := s.growRun(p, "robot: his skills", 0, growStep{kind: 1, data: []byte{15, 1}})
	if a == nil {
		return
	}
	for _, x := range a.packets {
		if x.to != growPortrait {
			continue
		}
		r := &skillR{b: x.data}
		for k := range 5 {
			r.u8() // level
			row := (k + 1) % 5
			for range int(r.u8()) {
				if id := int32(r.u16()); id > 0 {
					rows[row] = append(rows[row], id)
				}
			}
		}
		if luck := int32(r.u16()); luck > 0 && !r.bad {
			rows[5] = []int32{luck}
		}
	}
	return
}

// robotRun beats until the role leaves the line or begins anew.
func (s *Server) robotRun(p *Player, r *robot) {
	t := time.NewTicker(robotStep)
	defer t.Stop()
	for n := 1; ; n++ {
		<-t.C
		if s.robotOf(p.RoleID) != r || p.left() || s.world.Get(p.RoleID) != p {
			return
		}
		if n%2 == 0 {
			s.robotBeat(p, r, time.Now())
		}
		s.robotMove(p, r)
	}
}

func (s *Server) robotDrop(role int64) {
	s.robots.mu.Lock()
	delete(s.robots.m, role)
	s.robots.mu.Unlock()
}

// robotBeat is PlayerAI::OnHeartbeat.
func (s *Server) robotBeat(p *Player, r *robot, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.beats++
	if r.beats%60 == 0 {
		left := s.repuOf(p, repuRobot)
		if left > 0 {
			left--
			s.repuAdd(p, repuRobot, -1)
		}
		if left <= 0 {
			log.Printf("gogs: role %d: no time left to fight by itself", r.role)
			s.count("robot.end")
			s.robotDrop(r.role)
			_ = s.ctrl.send(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonOfflineRobot, P1_64: r.role, P2_64: 1})
			return
		}
	}
	if s.isDead(p) {
		r.way, r.moving, r.target = nil, false, 0
		if r.revive {
			s.resurrect(p, true) // not before its time
			if !s.isDead(p) {
				r.died = true
				s.robotReturn(p, r)
			}
		}
		return
	}
	if r.fatigue && r.beats%10 == 0 {
		go s.robotFatigue(p)
	}
	at := s.world.snap(p)
	if at.WorldTid != r.home.world { // a quest or a script took him away
		r.home = place{at.WorldTid, at.X, at.Y, at.Z, at.Dir}
		r.mode, r.way, r.target = robotFight, nil, 0
	}
	r.inMode++
	if r.mode == robotBack {
		if r.moving && r.inMode < robotHomeBeats || r.died && r.moving {
			return
		}
		if dist2D(at.X, at.Z, r.home.x, r.home.z) > 3 {
			if r.inMode < robotHomeBeats {
				return // he waits there, then he is put back
			}
			s.jumpTo(p, r.home.world, r.home.x, r.home.y, r.home.z, r.home.dir)
			s.count("robot.put_back")
		}
		r.mode, r.inMode, r.way, r.moving, r.died, r.tries = robotFight, 0, nil, false, false, 0
	}
	t, ok := s.npcs.robotSees(r.role, r.target)
	if !ok || dist2D(at.X, at.Z, t.X, t.Z) > robotLose {
		r.target, r.mode, r.way = 0, robotFight, nil
		if dist2D(at.X, at.Z, r.home.x, r.home.z) > robotLeash {
			s.robotReturn(p, r)
			return
		}
		if t, ok = s.npcs.robotTarget(r.role, at, func(id int64) bool { return now.Before(r.skip[id]) }); !ok {
			if s.combat.targetOf(r.role) != 0 {
				s.combat.setTarget(r.role, 0)
			}
			return
		}
		r.target, r.tries = t.ID, 0
		s.combat.setTarget(r.role, t.ID)
	}
	if r.mode == robotChase && r.inMode >= robotChaseBeats {
		r.tries++
		if r.tries >= robotTries/robotChaseBeats {
			if r.skip == nil {
				r.skip = map[int64]time.Time{}
			}
			r.skip[r.target] = now.Add(robotSkip)
			s.robotReturn(p, r)
			return
		}
		r.mode, r.way = robotFight, nil
	}
	if now.Sub(r.asked) > 3*time.Second {
		s.robotAsk(p, r, now)
	}
}

// robotAsk is PlayerAI::SetCandidateSkills; skillhost does the rest.
func (s *Server) robotAsk(p *Player, r *robot, now time.Time) {
	w := (&skillW{}).i64(r.role).i64(r.target).u8(uint8(b2i(r.mode == robotChase)))
	r.sent = r.sent[:0]
	for k := 5; k >= 0; k-- {
		row := r.rows[k]
		if len(row) == 0 || r.skills>>k&1 == 0 {
			continue
		}
		n := 0
		if now.Before(r.until[k]) && r.chain[k]+1 < len(row) {
			n = r.chain[k] + 1
		}
		w.u16(uint16(row[n]))
		r.sent = append(r.sent, k<<8|n)
	}
	s.syncNPCs(p)
	r.asked = now
	s.combat.link.send(0x30, w)
}

// robotCast is the answer: which skill of the question he cast.
func (s *Server) robotCast(role, target int64, what uint8, near float32) {
	p, r := s.world.Get(role), s.robotOf(role)
	if p == nil || r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = time.Time{}
	if target != r.target || r.mode == robotBack || what == 0xfe {
		return
	}
	if int(what) < len(r.sent) {
		k, n := r.sent[what]>>8, r.sent[what]&0xff
		r.chain[k], r.until[k] = n, time.Now().Add(robotChain)
		r.mode, r.inMode, r.tries, r.way = robotFight, 0, 0, nil
		s.combat.mu.Lock()
		if a := s.combat.actors[role]; a != nil {
			a.castAt = time.Now()
		}
		s.combat.mu.Unlock()
		s.count("robot.cast")
		return
	}
	if r.mode == robotChase {
		return
	}
	if near <= 0 {
		s.robotReturn(p, r)
		return
	}
	at := s.world.snap(p)
	t, ok := s.npcs.robotSees(role, target)
	if !ok || dist2D(at.X, at.Z, t.X, t.Z) <= near { // only waits for his skills
		return
	}
	r.near, r.mode, r.inMode = near, robotChase, 0
	s.robotAskWay(role, t.X, t.Y, t.Z)
}

func (s *Server) robotAskWay(role int64, x, y, z float32) {
	s.combat.link.send(0x31, (&skillW{}).i64(role).f32(x).f32(y).f32(z))
}

func (s *Server) robotWay(role int64, way [][3]float32) {
	if r := s.robotOf(role); r != nil {
		r.mu.Lock()
		if r.mode != robotFight {
			r.way, r.moving = way, len(way) > 0
		}
		r.mu.Unlock()
	}
}

// robotReturn is PlayerAI::ReturnHome.
func (s *Server) robotReturn(p *Player, r *robot) {
	r.mode, r.inMode, r.target, r.near = robotBack, 0, 0, 1
	r.way, r.moving = nil, true // until the way comes
	s.combat.setTarget(r.role, 0)
	s.robotAskWay(r.role, r.home.x, r.home.y, r.home.z)
}

// robotMove goes half a second along the way.
func (s *Server) robotMove(p *Player, r *robot) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := s.combat.actor(r.role)
	if !ok || a.dead || len(r.way) == 0 || a.seal&(sealRoot|sealIdle) != 0 {
		return
	}
	at := s.world.snap(p)
	run := a.run
	if run <= 0 {
		run = 5
	}
	left := run * float32(robotStep) / float32(time.Second)
	x, y, z := at.X, at.Y, at.Z
	var stop [2]float32
	if r.mode == robotChase {
		t, ok := s.npcs.robotSees(r.role, r.target)
		if !ok {
			r.way, r.moving = nil, false
			return
		}
		stop = [2]float32{t.X, t.Z}
	}
	near := func() bool {
		return r.mode == robotChase && dist2D(x, z, stop[0], stop[1]) <= r.near*0.8
	}
	dir := at.Dir
	for left > 0.01 && len(r.way) > 0 && !near() {
		c := r.way[0]
		d := dist2D(x, z, c[0], c[2])
		if d < 0.05 {
			r.way = r.way[1:]
			continue
		}
		step := min(left, d, 0.5)
		dir = dirByte([3]float32{c[0] - x, 0, c[2] - z})
		x, y, z = x+(c[0]-x)/d*step, y+(c[1]-y)/d*step, z+(c[2]-z)/d*step
		left -= step
	}
	flags := 0
	if len(r.way) == 0 || near() {
		r.way, r.moving, flags = nil, false, moveFlagStop
	}
	if h, ok := s.npcs.groundY(s.mapTid(at.WorldTid), x, z); ok && math.Abs(float64(h-y)) < 2 {
		y = h
	}
	d := s.world.move(p, at.WorldTid, x, y, z, dir)
	step := map[string]any{"id": r.role, "x": x, "y": y, "z": z, "flags": flags,
		"use_time": int64(robotStep / time.Millisecond), "speed": speedFixed(run), "face_dir": dir}
	s.applyDiff(p, d, step)
	s.refreshNPCs(p)
	s.combatMoved(p)
}

// robotFatigue: PlayerVital::Save is i32 2, three i32, f32 fatigue.
func (s *Server) robotFatigue(p *Player) {
	b := s.detailOf(p).VitalData
	if len(b) < 20 || math.Float32frombits(binary.LittleEndian.Uint32(b[16:])) < robotFatigue {
		return
	}
	if lv, _ := s.vipOf(p); lv <= robotVip {
		return
	}
	if pkt, err := s.spec.Encode(gsproto.C2S, "clear_fatigue", nil); err == nil {
		s.handleGrowCmd(p, "clear_fatigue", pkt)
	}
}

// targetOf: what a role has selected.
func (c *combatSys) targetOf(role int64) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.targets[role]
}

// robotSees: the target is still there to be attacked.
func (n *npcSystem) robotSees(role, id int64) (o NPC, ok bool) {
	if id == 0 {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, t := n.find(id); t != nil && n.robotFoe(role, t) {
		return *t, true
	}
	return
}

func (n *npcSystem) robotFoe(role int64, o *NPC) bool {
	return !o.Service && !o.cb.dead && !o.noHit && o.sm == nil && (o.owner == 0 || o.owner == role) && n.hittable(o)
}

// robotTarget is PlayerAI::DetermineTarget (target_collector): the nearest one.
func (n *npcSystem) robotTarget(role int64, at Player, skip func(int64) bool) (o NPC, ok bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	best := float32(math.MaxFloat32)
	for _, t := range n.around(n.world(at.WorldTid), at.X, at.Z) {
		if d := dist2D(at.X, at.Z, t.X, t.Z); d < best && !skip(t.ID) && n.robotFoe(role, t) {
			best, o, ok = d, *t, true
		}
	}
	return
}
