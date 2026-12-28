package gogs

import (
	"net"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"samnet/internal/uproto"
)

// liveRun is one player in one instance copy with a real skillhost: the
// scripts, their skills and the quests of the instance work together.
type liveRun struct {
	p       *Player
	inst    *instWorld
	w       *npcWorld
	known   map[int64]time.Time
	kills   int
	used    int
	won     time.Duration
	lastAct time.Time
}

// liveInstServer has a link to ctrl, the real skillhost and moving monsters.
func liveInstServer(t *testing.T) *Server {
	t.Helper()
	bin, gs := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN")
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || conf == "" || data == "" {
		t.Skip("GOGS_SKILLHOST / GOGS_GS_BIN / GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	addr := freeAddr(t)
	args := []string{"-listen", addr, "-gs", gs}
	if os.Getenv("GOGS_SKILLHOST_V") != "" {
		args = append(args, "-v")
	}
	cmd := exec.Command(bin, args...)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	cfg := DefaultConfig()
	cfg.CtrlAddr = ln.Addr().String()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost = conf, data, os.Getenv("GOGS_GS_EXT"), addr
	s := New(cfg)
	if s.combat == nil {
		t.Fatal("combat off")
	}
	s.ctrl.start()
	t.Cleanup(s.ctrl.close)
	fc := acceptCtrl(t, ln)
	t.Cleanup(func() { _ = fc.conn.Close() })
	time.Sleep(3 * time.Second)
	s.combat.start()
	t.Cleanup(s.combat.close)
	t.Cleanup(s.stopTaskBeat)
	s.startNPCMoves()
	t.Cleanup(s.stopNPCMoves)
	waitFor(t, "skillhost link", s.combat.link.up)
	return s
}

// TestInstanceQuestWaves: dungeons whose next wave or boss waits for a quest
// (PutStageValue, SetMonsterController) or a script skill get to their win
// monster. GOGS_INST_LIVE=ids plays others and only reports.
func TestInstanceQuestWaves(t *testing.T) {
	ids, limit := []int32{63, 992, 10847}, 90*time.Second
	report := false
	if v := os.Getenv("GOGS_INST_LIVE"); v != "" {
		report, ids, limit = true, nil, 100*time.Second
		for _, w := range strings.Split(v, ",") {
			n, _ := strconv.Atoi(w)
			ids = append(ids, int32(n))
		}
	}
	s := liveInstServer(t)

	var runs []*liveRun
	for i, id := range ids {
		tm := s.instTemplOf(id)
		if tm == nil {
			t.Logf("%d: no template", id)
			continue
		}
		r := &liveRun{known: map[int64]time.Time{}, lastAct: time.Now()}
		const lvl = 150 // lives long enough
		p := &Player{RoleID: 7000 + int64(i), Prof: 1, Level: lvl, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: lvl, WorldTid: 2, CampIndex: 255}
		p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
		p.info.CreateTime = int32(time.Now().Unix())
		s.world.add(p)
		s.hostInstance(p, tm, 0, []*Player{p})
		s.world.remove(p.RoleID)
		st := s.instSt()
		st.mu.Lock()
		for _, in := range st.byID {
			if _, ok := in.pending[p.RoleID]; ok {
				r.inst = in
			}
		}
		st.mu.Unlock()
		if r.inst == nil || !s.instLogin(p, r.inst.id, instLoginType, 0) {
			t.Fatalf("instance %d not made", id)
		}
		s.world.add(p)
		s.world.markReady(p)
		s.combatEnter(p)
		s.instEnter(p)
		r.p = p
		s.npcs.mu.Lock()
		r.w = s.npcs.worlds[r.inst.key]
		s.npcs.mu.Unlock()
		runs = append(runs, r)
	}
	time.Sleep(3 * time.Second) // the scripts set their scene data
	start := time.Now()
	for done := 0; time.Since(start) < limit && done < len(runs); time.Sleep(500 * time.Millisecond) {
		done = 0
		for _, r := range runs {
			if r.won > 0 {
				done++
				continue
			}
			r.play(s, start)
		}
	}
	for _, r := range runs {
		s.npcs.mu.Lock()
		left := map[uint32]int{}
		for _, o := range r.w.npcs {
			if !o.cb.dead {
				left[o.TID]++
			}
		}
		var on []int
		for cid, sc := range r.w.ctrls {
			if sc.active {
				on = append(on, int(cid))
			}
		}
		sort.Ints(on)
		scene := map[int32]int32{}
		for k, v := range s.npcs.ext.scene[r.inst.key] {
			scene[k] = v
		}
		s.npcs.mu.Unlock()
		res := "WON"
		if r.won == 0 {
			res = "not won"
		}
		t.Logf("live %d: %s type %d map %d win %d tasks %d %d: %v kills %d used %d left %v on %v scene %v", r.inst.t.id, res, r.inst.t.typ, r.inst.t.mapTid,
			r.inst.t.winTid, r.inst.t.firstTask, r.inst.t.autoTask, r.won.Round(time.Second), r.kills, r.used, left, on, scene)
		if r.won == 0 && !report {
			t.Errorf("instance %d: the win monster %d was not beaten", r.inst.t.id, r.inst.t.winTid)
		}
	}
	t.Logf("stats %v", s.Stats())
}

// play is half a second of a player who kills what is near; monsters with a
// script live 18 s after they were met.
func (r *liveRun) play(s *Server, start time.Time) {
	n, role := s.npcs, r.p.RoleID
	now := time.Now()
	v := s.world.snap(r.p)
	n.mu.Lock()
	var best *NPC
	bd := float32(1e9)
	for _, o := range r.w.npcs {
		if o.cb.dead || o.noHit || o.sm != nil || len(o.cb.raw) == 0 {
			continue
		}
		if d := dist2D(o.X, o.Z, v.X, v.Z); d < bd {
			best, bd = o, d
		}
	}
	var x, y, z float32
	var id int64
	var tid uint32
	var lvl uint8
	die := false
	if best != nil {
		x, y, z, id, tid, lvl = best.X, best.Y, best.Z, best.ID, best.TID, best.Level
		if n.addAggro(best, role, 100, now) || best.ai != nil {
			if r.known[id].IsZero() {
				r.known[id] = now
			}
			// one that just appeared has its script from the next beat on
			die = best.sc == nil && int32(le32(best.cb.raw, 300)) >= 0 || now.Sub(r.known[id]) > 25*time.Second
		}
	}
	var goal *regionState
	if best == nil {
		for _, g := range r.w.regions {
			if g.on && !g.history[role] && len(g.g.enter) > 0 && g.g.enter[0].typ == regionEvCtrl {
				goal = g
			}
		}
	}
	n.mu.Unlock()
	s.npcFlush()
	switch {
	case best != nil:
		r.move(s, x, y, z)
		if die {
			r.kills++
			s.taskEvent(r.p, tevKill, (&skillW{}).u32(tid).u32(uint32(lvl)).b)
			s.npcDie(id, role)
			if int32(tid) == r.inst.t.winTid {
				r.won = time.Since(start)
			}
		}
	case goal != nil:
		r.move(s, goal.g.pos[0], (goal.g.low+goal.g.high)/2, goal.g.pos[2])
	default:
		rs := s.rewardSt()
		rs.mu.Lock()
		var m *matter
		for _, o := range rs.matters {
			if o.world == r.inst.key && o.mine != nil && !o.gone && now.Sub(o.mine.born) > time.Second && (m == nil || o.id < m.id) {
				m = o
			}
		}
		rs.mu.Unlock()
		if m != nil {
			r.move(s, m.x, m.y, m.z)
			r.used++
			s.taskEvent(r.p, tevMining, (&skillW{}).u32(m.mine.tid).b)
			s.mineDeeds(m)
			s.mineGone(m)
		}
	}
	s.combat.mu.Lock()
	if a := s.combat.actors[role]; a != nil {
		a.dead = false // a boss may kill him: he fights on
	}
	s.combat.mu.Unlock()
	s.combat.link.send(0x09, (&skillW{}).i64(role).f32(1)) // full HP
}

func (r *liveRun) move(s *Server, x, y, z float32) {
	s.applyDiff(r.p, s.world.move(r.p, r.p.WorldTid, x, y, z, 0), nil)
	s.combat.sendPos(r.p.RoleID, r.p.WorldTid, x, y, z, 0)
	s.refreshNPCs(r.p)
}
