package gogs

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// TestChaosMaze: the control monster opens and closes the maze by the clock,
// the way in, the portals, a death and the way out.
func TestChaosMaze(t *testing.T) {
	ext := filepath.Join(filepath.Dir(os.Getenv("GOGS_GS_CONF")), "ext3.conf") // floors 21 and 25
	if c, err := gamedata.LoadConf(ext); err != nil || len(c.LineWorlds().ChaosMaze) != 2 {
		t.Skip("no ext3.conf with the floors 21 and 25")
	}
	t.Setenv("GOGS_GS_EXT", ext)
	s := exclusiveServer(t, os.Getenv("GOGS_SKILLHOST"))
	if s.combat == nil {
		t.Skip("GOGS_SKILLHOST not set")
	}
	sent, frames := gateCmds(t, s), ctrlFrames(t, s)
	n := s.npcs
	ahead := time.Until(time.Date(2026, 12, 29, 20, 57, 0, 0, time.Local)) // a Tuesday
	n.mu.Lock()
	n.clock = func() time.Time { return time.Now().Add(ahead) }
	n.mu.Unlock()
	status := func() (l []int32) {
		for _, b := range frames(uproto.TypeSyncChaosMazeStatus) {
			var m uproto.SyncChaosMazeStatus
			if m.Decode(gnet.NewReader(b)) == nil {
				l = append(l, m.Status)
			}
		}
		return
	}
	s.cmazeUp(s.ctrl)
	if l := status(); len(l) != 1 || l[0] != cmazeClosed {
		t.Fatalf("status at the start %v", l)
	}
	if l := frames(uproto.TypeChaosMazeRegister); len(l) != 1 {
		t.Fatalf("%d gates", len(l))
	} else if l = frames(uproto.TypeWorldRegister); len(l) != 2 {
		t.Fatalf("%d floors", len(l))
	}
	c := s.cmazeSt().conf
	if c.gate != 21 || c.levelMin != 70 || len(c.floors) != 5 || len(c.floors[23].on) != 3 || c.floors[23].on[0] != (cmazeWay{24, 0.6}) || c.floors[25].dead[1] != (cmazeWay{23, 0.4}) {
		t.Fatalf("conf %+v", c)
	}

	p := exclusivePlayer(s, 3941, 80, 2, 100, 0, 100)
	s.combatEnter(p)
	waitFor(t, "the player in skillhost", func() bool { a, ok := s.combat.actor(p.RoleID); return ok && a.known })
	cmd := func(id byte) {
		s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, UclientSid: p.UclientSid, Data: []byte{id, 0}})
	}
	cmd(216)
	if l := frames(uproto.TypeCommonCommand); len(l) != 1 {
		t.Fatalf("the way in: %d", len(l))
	}
	s.world.mu.Lock()
	p.Level = 60
	s.world.mu.Unlock()
	cmd(216)
	if l := frames(uproto.TypeCommonCommand); len(l) != 0 || len(sent(20)) != 1 {
		t.Fatal("level 60 comes in")
	}
	p.Level = 80

	// run lets the scripts of the floors think
	run := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("not yet: %s", what)
			}
			n.mu.Lock()
			for _, tid := range []int32{21, 25} {
				for _, o := range n.world(tid).npcs {
					o.awake = time.Now().Add(ahead + time.Minute)
				}
			}
			n.mu.Unlock()
			s.npcAIBeat()
			s.cmazeBeat(time.Now())
			s.npcFlush()
		}
	}
	hall := func(tid int32) int32 {
		st := s.cmazeSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.here[tid].status
	}
	began := time.Now()
	run("six seconds before the hour", func() bool { return time.Since(began) > 6*time.Second })
	if hall(21) != cmazeClosed || hall(25) != cmazeClosed {
		t.Fatal("open too early")
	}
	d := &uproto.RoleDetail{WorldTid: 2, Posx: 100, Posz: 100}
	p.WorldTid = 21
	if from := s.cmazeLogin(p, d, loginMazeGate); p.WorldTid != 2 || p.X != 100 {
		t.Fatalf("closed, but he is at %d (%s)", p.WorldTid, from)
	}
	n.mu.Lock()
	ahead += 5 * time.Minute
	n.mu.Unlock()
	run("open", func() bool { return hall(21) == cmazeOpen && hall(25) == cmazeOpen })
	if l := status(); len(l) != 1 || l[0] != cmazeOpen {
		t.Fatalf("status of the open maze %v", l)
	}

	// in: at a born place, his old place is what is saved
	s.world.mu.Lock()
	p.WorldTid = 21
	s.world.mu.Unlock()
	s.cmazeLogin(p, d, loginMazeGate)
	n.mu.Lock()
	born, away, end := n.world(21).entries, n.world(21).npcs, n.world(25).entries
	n.mu.Unlock()
	t.Logf("born places %d and %d, %d monsters on floor 21", len(born), len(end), len(away))
	isAt := func(l []place) bool {
		v := s.world.snap(p)
		for _, e := range l {
			if v.WorldTid == e.world && v.X == e.x && v.Z == e.z {
				return true
			}
		}
		return false
	}
	if !isAt(born) || len(born) != 13 || len(end) != 8 {
		t.Fatalf("at %+v", s.world.snap(p))
	}
	if at := s.savePlace(p); at.world != 2 || at.x != 100 {
		t.Fatalf("saved at %+v", at)
	}
	s.combat.sendPos(p.RoleID, 21, p.X, p.Y, p.Z, 0)
	s.refreshNPCs(p)
	cmd(4) // back to town
	if e := sent(20); len(e) != 1 {
		t.Fatalf("%d words about the way home", len(e))
	} else if v, _ := e[0].f.Int("message"); v != errMazeJump {
		t.Fatalf("error %d", v)
	}

	// a portal: 0.8 to floor 22 on another line, 0.2 to 21
	var here, there int
	for range 40 {
		s.cmazePortal(p)
		if l := frames(uproto.TypePlayerChangeWorld); len(l) == 1 {
			var m uproto.PlayerChangeWorld
			if m.Decode(gnet.NewReader(l[0])) != nil || m.WorldTid != 22 {
				t.Fatalf("to %+v", m)
			}
			there++
		} else if isAt(born) {
			here++
		}
	}
	if here == 0 || there <= here || here+there != 40 {
		t.Errorf("portal: %d here, %d to the other line", here, there)
	}
	tm := s.mineTmpl(13851)
	if !tm.maze || !tm.multi {
		t.Errorf("the portal is %+v", tm)
	}
	portals := 0
	st := s.rewardSt()
	st.mu.Lock()
	for _, m := range st.matters {
		if m.mine != nil && m.mine.tid == 13851 {
			portals++
		}
	}
	st.mu.Unlock()
	if portals != 4 {
		t.Errorf("%d portals", portals)
	}

	// dead on 25: up again on 24 or 23, both elsewhere
	s.cmazeMove(p, 25)
	if !isAt(end) {
		t.Fatal("not on floor 25")
	}
	s.playerDie(p.RoleID, 1)
	s.combat.mu.Lock()
	s.combat.actors[p.RoleID].reviveWait = 0
	s.combat.mu.Unlock()
	s.resurrect(p, true)
	if l := frames(uproto.TypePlayerChangeWorld); len(l) != 1 || s.isDead(p) {
		t.Fatalf("after the death: %d, dead %v", len(l), s.isDead(p))
	}

	// 22:00: five seconds, then out
	leaves := func() int { return len(frames(uproto.TypeChaosMazeLeave)) }
	cmd(220)
	if leaves() != 1 {
		t.Fatal("he cannot leave")
	}
	n.mu.Lock()
	ahead += time.Hour
	n.mu.Unlock()
	run("closing", func() bool { return hall(21) == cmazeClosing })
	run("closed", func() bool { return hall(21) == cmazeClosed && hall(25) == cmazeClosed })
	if l := status(); len(l) != 2 || l[0] != cmazeClosing || l[1] != cmazeClosed {
		t.Errorf("status at the end %v", l)
	}
	run("sent out", func() bool { return leaves() == 1 })
}
