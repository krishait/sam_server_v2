package gogs

import (
	"os"
	"sync/atomic"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestRobotSkillhost: the character fights on by itself, revives, comes back
// to its place and stops when its minutes are over.
func TestRobotSkillhost(t *testing.T) {
	const role = int64(3931)
	var hits atomic.Int32
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		if m.Name == "object_be_attacked" {
			if a, _ := m.Fields.Int("attacker"); a == role {
				hits.Add(1)
			}
		}
	}, nil)
	cfg := s.cfg
	cfg.GrowthHost = os.Getenv("GOGS_GROWTHHOST")
	if s.growth = newGrowthHost(cfg); s.growth == nil {
		t.Skip("GOGS_GROWTHHOST not set")
	}
	t.Cleanup(s.growth.close)
	sent, frames := gateCmds(t, s), ctrlFrames(t, s)
	n := s.npcs
	n.mu.Lock()
	var mon *NPC
	for _, o := range n.world(2).npcs {
		if o.cb.raw != nil && n.robotFoe(role, o) && (mon == nil || o.MaxHP > mon.MaxHP) {
			mon = o
		}
	}
	mon.mv.on = false
	mx, my, mz, id := mon.X, mon.Y, mon.Z, mon.ID
	n.mu.Unlock()

	p := exclusivePlayer(s, role, 60, 2, mx+12, my, mz)
	p.info.Detail.Level = 60
	p.info.Detail.SkillData = []byte{2, 4, 0, 4, 0, 1, 5, 0, 1, 6, 0, 1, 23, 0, 1}
	p.info.Detail.ReputationData = make([]byte, 264)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(role); return ok && a.known && a.maxHP > 0 })
	begin := func() {
		data, err := s.spec.Encode(gsproto.C2S, "offline_robot", map[string]any{"skills_setting": 0x3f, "auto_resurrect": 1, "auto_clear_fatigue": 1})
		if err != nil {
			t.Fatal(err)
		}
		s.handleC2S(&uproto.C2SLineData{Roleid: role, UclientSid: p.UclientSid, Data: data})
	}
	ccs := func() (l []uproto.CommonCommand) {
		for _, b := range frames(uproto.TypeCommonCommand) {
			var m uproto.CommonCommand
			if m.Decode(gnet.NewReader(b)) == nil && m.Cmd == commonOfflineRobot {
				l = append(l, m)
			}
		}
		return
	}
	casts := func() uint64 {
		s.smu.Lock()
		defer s.smu.Unlock()
		return uint64(s.stats["robot.cast"])
	}
	begin()
	if c := sent(282); len(c) != 1 || s.robotOf(role) != nil {
		t.Fatalf("without minutes: %+v", c)
	} else if v, _ := c[0].f.Int("retcode"); v != errRobotNoTime {
		t.Fatalf("answer %d", v)
	}

	s.repuAdd(p, repuRobot, 2)
	waitFor(t, "two minutes", func() bool { return s.repuOf(p, repuRobot) == 2 })
	begin()
	r := s.robotOf(role)
	if r == nil {
		t.Fatal("not started")
	}
	t.Logf("skills %v", r.rows)
	if len(r.rows[0]) < 2 {
		t.Fatal("no basic attack")
	}
	waitFor(t, "ctrl knows", func() bool { l := ccs(); return len(l) == 1 && l[0].P1_64 == role && l[0].P2_64 == 0 })
	time.Sleep(12 * time.Second)
	v := s.world.snap(p)
	r.mu.Lock()
	t.Logf("%d casts, %d hits, now at %.1f m from the place, mode %d, target %d (first %d)", casts(), hits.Load(), dist2D(v.X, v.Z, mx+12, mz), r.mode, r.target, id)
	r.mu.Unlock()
	if casts() < 5 || hits.Load() < 5 {
		t.Error("he does not fight")
	}

	// dead: he gets up and walks back to his place
	s.world.move(p, 2, mx+30, my, mz, 0)
	s.combatMoved(p)
	s.playerDie(role, id)
	if !s.isDead(p) {
		t.Fatal("not dead")
	}
	s.combat.mu.Lock()
	s.combat.actors[role].reviveWait = 0
	s.combat.mu.Unlock()
	waitFor(t, "alive again", func() bool { return !s.isDead(p) })
	v = s.world.snap(p)
	far := dist2D(v.X, v.Z, mx+12, mz)
	time.Sleep(4 * time.Second)
	was := v
	v = s.world.snap(p)
	now := dist2D(v.X, v.Z, mx+12, mz)
	t.Logf("revived %.1f m from his place, 4 s later %.1f m", far, now)
	if dist2D(v.X, v.Z, was.X, was.Z) < 10 {
		t.Error("he does not walk back")
	}

	// the time is over
	r.mu.Lock()
	r.beats = 118
	r.mu.Unlock()
	s.repuAdd(p, repuRobot, 1-s.repuOf(p, repuRobot))
	waitFor(t, "the end", func() bool { l := ccs(); return len(l) == 1 && l[0].P2_64 == 1 })
	if s.robotOf(role) != nil || s.repuOf(p, repuRobot) != 0 {
		t.Error("goes on")
	}
}
