package gogs

// chaosmaze.go: the Chaos Maze (chaos_maze_manager, chaos_maze_world_imp,
// ChaosMazePlayerImpl): five maps of gs.conf type 16 one above the other,
// level 70+, without teams. The first two are peaceful, in the others everybody
// may be attacked. The lines host different floors (chaos_maze of ext*.conf).
//
//   - CHAOSMAZE_CONFIG: per floor the map, 1 peaceful / 0 PK, up to 8 ways on
//     {map, weight} and up to 8 ways after a death {map, weight}. The first
//     floor is the gate; its line registers it in ctrl (ChaosMazeRegister).
//   - The main control monster 14446 of every floor (policy84.lua) sets scene
//     data 101: 1 on Tuesday, Thursday and Sunday at 21:00, 0 at 22:00.
//     HeartbeatSendVar: 1 opens the floor (status 0), 0 starts the end (2: five
//     seconds), then it closes (1) and everybody has to leave. The gate line
//     tells ctrl the status (SyncChaosMazeStatus).
//   - C2S chaosmaze_enter (216): not in a dungeon (0x4f0), not in a team
//     (0x4f1), CommonCommand 24 to ctrl. ctrl answers ChaosMazeEnter_Re 0x4ef
//     when it is closed, else PlayerChangeLine 30 to the gate's line.
//   - He comes to a random one of the born places (role_in_war 9 markers).
//   - The portals are mines with is_chaosmaze_trans: RandomTrans draws a way
//     on. After a death GetDeadTrans draws a way back, whatever the revival.
//     A floor of another line goes through ctrl (PlayerChangeWorld).
//   - C2S chaosmaze_leave (220), logging out and the end send ChaosMazeLeave;
//     ctrl sends him back with PlayerChangeLine 31. Any other jump out of the
//     maze is refused (0x4f2).
//
// Not as gs: the role is always saved with its place outside (Player.mazeBack),
// so after a lost connection or a restart he stands where he came from. gogs
// checks the level too. The gate's line sends the status as soon as ctrl is
// there, because ctrl begins with "open". Who comes to a closed floor is sent
// back.

import (
	"log"
	"math"
	"math/rand"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

const (
	cmazeSceneVar     = 101
	cmazeOpen         = 0
	cmazeClosed       = 1
	cmazeClosing      = 2
	cmazeCloseSecs    = 5
	cmazeLeaveAgain   = 10 * time.Second
	commonEnterMaze   = 24
	loginMazeGate     = 30
	loginMazeFloor    = 33
	errMazeInInst     = 0x4f0
	errMazeInTeam     = 0x4f1
	errMazeJump       = 0x4f2
	errMazeLevel      = 14
	cmazeFloorSize    = 144
	cmazeFloorsOffset = 12
)

type cmazeWay struct {
	tid  int32
	prob float32
}

type cmazeFloor struct {
	on, dead []cmazeWay
}

type cmazeConf struct {
	gate     int32
	floors   map[int32]*cmazeFloor
	levelMin uint8
}

// cmazeHall is a floor hosted here (ChaosMazeWorldImpl).
type cmazeHall struct {
	status int32
	secs   int
	last   int32 // scene data 101
	seen   bool
}

type chaosMazeSt struct {
	once sync.Once
	conf *cmazeConf
	mu   sync.Mutex
	here map[int32]*cmazeHall
	sent map[int64]time.Time // told to leave
	next time.Time
}

func loadMazeConf(e *gamedata.Elements) *cmazeConf {
	var c *cmazeConf
	_ = e.Each(e.Schema.DataType("CHAOSMAZE_CONFIG"), func(r *gamedata.Record) bool {
		if len(r.Raw) < cmazeFloorsOffset+8*cmazeFloorSize+4 {
			return true
		}
		c = &cmazeConf{floors: map[int32]*cmazeFloor{}, levelMin: uint8(le32(r.Raw, cmazeFloorsOffset+8*cmazeFloorSize))}
		ways := func(off int) (l []cmazeWay) {
			for k := range min(int(le32(r.Raw, off)), 8) {
				if tid := int32(le32(r.Raw, off+4+8*k)); tid != 0 {
					l = append(l, cmazeWay{tid, math.Float32frombits(le32(r.Raw, off+8+8*k))})
				}
			}
			return
		}
		for i := range min(int(le32(r.Raw, 8)), 8) {
			o := cmazeFloorsOffset + i*cmazeFloorSize
			tid := int32(le32(r.Raw, o))
			if tid == 0 {
				continue
			}
			if c.gate == 0 {
				c.gate = tid
			}
			c.floors[tid] = &cmazeFloor{on: ways(o + 8), dead: ways(o + 76)}
		}
		return false
	})
	return c
}

// cmazeSt loads the floors of this line the first time.
func (s *Server) cmazeSt() *chaosMazeSt {
	st := &s.chaosMaze
	st.once.Do(func() {
		st.here, st.sent = map[int32]*cmazeHall{}, map[int64]time.Time{}
		e := s.elements()
		if e == nil || s.npcs == nil || s.cfg.GSExtConf == "" || s.centralLine() {
			return
		}
		ext, err := gamedata.LoadConf(s.cfg.GSExtConf)
		if err != nil {
			return
		}
		if st.conf = loadMazeConf(e); st.conf == nil {
			return
		}
		for _, w := range ext.LineWorlds().ChaosMaze {
			if tid := int32(w); st.conf.floors[tid] != nil && s.trans != nil && s.trans.types[tid] == worldTypeMaze {
				st.here[tid] = &cmazeHall{status: cmazeClosed}
				s.npcs.mu.Lock()
				s.npcs.world(tid) // its control monster opens it
				s.npcs.mu.Unlock()
			}
		}
	})
	return st
}

func (s *Server) inMaze(world int32) bool {
	return s.trans != nil && s.trans.types[world] == worldTypeMaze
}

// cmazeUp registers the floors in ctrl (OnCtrlConnected).
func (s *Server) cmazeUp(l *link) {
	st := s.cmazeSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	for tid := range st.here {
		n := int32(s.world.Count())
		_ = l.send(uproto.TypeWorldRegister, &uproto.WorldRegister{LineID: s.cfg.LineID, WorldType: worldTypeMaze, WorldID: tid, WorldTid: tid,
			MaxPlayerCount: 100, LinePlayerCount: n, LineMaxPlayerCount: int32(s.cfg.PlayerLimit)})
		if tid == st.conf.gate {
			_ = l.send(uproto.TypeChaosMazeRegister, &uproto.ChaosMazeRegister{LineID: s.cfg.LineID, WorldType: worldTypeMaze, WorldID: tid, WorldTID: tid,
				MaxPlayerCount: 100, LinePlayerCount: n, LineMaxPlayerCount: int32(s.cfg.PlayerLimit)})
		}
	}
	if h := st.gateHall(); h != nil {
		_ = l.send(uproto.TypeSyncChaosMazeStatus, &uproto.SyncChaosMazeStatus{Status: h.status})
	}
}

func (st *chaosMazeSt) gateHall() *cmazeHall {
	if st.conf == nil {
		return nil
	}
	return st.here[st.conf.gate]
}

// cmazeBeat is ChaosMazeWorldImpl::RunTick, once a second.
func (s *Server) cmazeBeat(now time.Time) {
	st := s.cmazeSt()
	if len(st.here) == 0 {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if now.Before(st.next) {
		return
	}
	st.next = now.Add(900 * time.Millisecond)
	for tid, h := range st.here {
		was := h.status
		if v := s.sceneData(tid, cmazeSceneVar); v != h.last {
			h.last = v
			switch v {
			case 0:
				h.status, h.secs = cmazeClosing, cmazeCloseSecs
			case 1:
				h.status = cmazeOpen
			default:
				h.status = cmazeClosed
			}
		} else if h.status == cmazeClosing {
			if h.secs--; h.secs <= 0 {
				h.status = cmazeClosed
			}
		}
		if h.status == was {
			continue
		}
		log.Printf("gogs: chaos maze, floor %d: status %d", tid, h.status)
		if tid == st.conf.gate {
			_ = s.ctrl.send(uproto.TypeSyncChaosMazeStatus, &uproto.SyncChaosMazeStatus{Status: h.status})
		}
	}
	for role, at := range st.sent {
		if now.Sub(at) > cmazeLeaveAgain {
			delete(st.sent, role)
		}
	}
	for _, v := range s.world.Players() {
		if h := st.here[v.WorldTid]; h != nil && h.status == cmazeClosed && st.sent[v.RoleID].IsZero() {
			if p := s.world.Get(v.RoleID); p != nil && s.world.isReady(p) {
				st.sent[v.RoleID] = now
				go s.cmazeLeave(p)
			}
		}
	}
}

// cmazeEnter is PlayerImpl::EnterChaosMaze.
func (s *Server) cmazeEnter(p *Player) {
	refuse := func(code int32) {
		s.count("chaosmaze.refused")
		s.errMsg(p, code)
	}
	v := s.world.snap(p)
	switch c := s.cmazeSt().conf; {
	case s.centralLine():
		refuse(3)
	case s.instOfKey(v.WorldTid) != nil || s.inMaze(v.WorldTid):
		refuse(errMazeInInst)
	case s.teamOf(p.RoleID) != 0:
		refuse(errMazeInTeam)
	case c != nil && v.Level < c.levelMin:
		refuse(errMazeLevel)
	case s.isDead(p) || s.fighting(p) || s.flightOf(p.RoleID) != nil || s.cruising(p.RoleID):
		refuse(3)
	default:
		s.count("chaosmaze.enter")
		_ = s.ctrl.send(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonEnterMaze, P1_64: p.RoleID})
	}
}

// cmazeLeave is ChaosMazePlayerImpl::LeaveChaosMaze.
func (s *Server) cmazeLeave(p *Player) {
	if !s.inMaze(s.world.snap(p).WorldTid) {
		s.count("chaosmaze.refused")
		return
	}
	s.count("chaosmaze.leave")
	_ = s.ctrl.send(uproto.TypeChaosMazeLeave, &uproto.ChaosMazeLeave{Roleid: p.RoleID})
}

// cmazeHeld: he may not jump out of the maze (ChaosMazePlayerImpl::LongJump).
func (s *Server) cmazeHeld(p *Player) bool {
	if !s.inMaze(s.world.snap(p).WorldTid) {
		return false
	}
	s.count("chaosmaze.held")
	s.errMsg(p, errMazeJump)
	return true
}

// cmazeEntry is ChaosMazeWorldImpl::GetEntryPosition; false: not a floor of
// this line or closed.
func (s *Server) cmazeEntry(tid int32) (place, bool) {
	st := s.cmazeSt()
	st.mu.Lock()
	h := st.here[tid]
	open := h != nil && h.status != cmazeClosed
	st.mu.Unlock()
	if !open {
		return place{}, false
	}
	n := s.npcs
	n.mu.Lock()
	defer n.mu.Unlock()
	l := n.world(tid).entries
	if len(l) == 0 {
		return place{}, false
	}
	return l[rand.Intn(len(l))], true
}

// cmazeLogin puts one who comes in at a born place and keeps his place outside.
func (s *Server) cmazeLogin(p *Player, d *uproto.RoleDetail, typ uint8) (from string) {
	back := place{d.WorldTid, d.Posx, d.Posy, d.Posz, d.Dir}
	if d.WorldTid <= 0 || s.inMaze(d.WorldTid) { // saved in the maze by the C++ gs
		back = place{newbieWorldTid, newbiePosX, newbiePosY, newbiePosZ, 0}
		if tp, ok := gamedata.FindTransPoint(s.trans.points, goHomeWorld, 0); ok {
			back = place{goHomeWorld, tp.X, tp.Y, tp.Z, 0}
		}
	}
	if at, ok := s.cmazeEntry(p.WorldTid); ok && typ != 0 {
		p.WorldTid, p.X, p.Y, p.Z, p.Dir, p.mazeBack = at.world, at.x, at.y, at.z, at.dir, &back
		s.count("chaosmaze.in")
		return "chaos maze"
	}
	p.WorldTid, p.X, p.Y, p.Z, p.Dir = back.world, back.x, back.y, back.z, back.dir
	return "outside of the chaos maze"
}

func drawWay(l []cmazeWay) int32 {
	var sum float32
	for _, w := range l {
		sum += w.prob
	}
	x := rand.Float32() * sum
	for _, w := range l {
		if x -= w.prob; x < 0 {
			return w.tid
		}
	}
	if len(l) > 0 {
		return l[len(l)-1].tid
	}
	return 0
}

// cmazeMove: to a floor on this line at once, else over ctrl.
func (s *Server) cmazeMove(p *Player, tid int32) {
	from := s.world.snap(p).WorldTid
	at, ok := s.cmazeEntry(tid)
	log.Printf("gogs: role %d goes from floor %d of the chaos maze to %d, here %v", p.RoleID, from, tid, ok)
	s.count("chaosmaze.move")
	if !ok {
		_ = s.ctrl.send(uproto.TypePlayerChangeWorld, &uproto.PlayerChangeWorld{Roleid: p.RoleID, WorldTid: tid})
		return
	}
	s.jumpTo(p, tid, at.x, at.y, at.z, at.dir)
	if from != tid {
		s.sendWorldStatus(p)
		s.regionBeat()
		s.npcFlush()
	}
}

// cmazePortal is ChaosMazePlayerImpl::RandomTrans.
func (s *Server) cmazePortal(p *Player) {
	if c := s.cmazeSt().conf; c != nil {
		if f := c.floors[s.world.snap(p).WorldTid]; f != nil && len(f.on) > 0 {
			s.cmazeMove(p, drawWay(f.on))
		}
	}
}

// cmazeRevive is ChaosMazePlayerImpl::Resurrect: false = not in the maze.
func (s *Server) cmazeRevive(p *Player, ratio float32, typ int) bool {
	c, v := s.cmazeSt().conf, s.world.snap(p)
	if c == nil || c.floors[v.WorldTid] == nil || len(c.floors[v.WorldTid].dead) == 0 {
		return false
	}
	s.reviveAt(p, v.X, v.Y, v.Z, ratio, typ)
	s.cmazeMove(p, drawWay(c.floors[v.WorldTid].dead))
	return true
}
