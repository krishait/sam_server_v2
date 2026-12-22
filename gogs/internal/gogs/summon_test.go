package gogs

import (
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestSummonSkillhost: the light dancer's rune skill 702 summons NPC 8487
// (pack 8488: follows the master, attacks what it attacks, 15 s) next to the
// player; the client gets it with its master; it hits the monster the
// master fights and goes when its time is up. Pack 8039 (war machine shape,
// aggressive 8037 at the master's level) finds a monster by itself and the
// monster fights it back; the summons go when the master leaves.
func TestSummonSkillhost(t *testing.T) {
	var mu sync.Mutex
	infos := map[int64]gsproto.Obj{} // summon id -> npc info the player got
	gone := map[int64]bool{}
	hits := map[[2]int64]int{} // attacker, target
	onMsg := func(m *gsproto.Msg) {
		switch m.Name {
		case "npc_info_list":
			v, _ := m.Fields.Get("infoList")
			l, _ := v.([]any)
			for _, e := range l {
				o, _ := e.(gsproto.Obj)
				iv, _ := o.Get("infoList")
				info, _ := iv.(gsproto.Obj)
				if id, ok := info.Int("nid"); ok {
					if mst, ok := info.Int("idSummonedMaster"); ok && mst != 0 {
						infos[id] = info
					}
				}
			}
		case "object_disappear":
			id, _ := m.Fields.Int("idObj")
			gone[id] = true
		case "object_be_attacked":
			a, _ := m.Fields.Int("attacker")
			b, _ := m.Fields.Int("victim")
			hits[[2]int64{a, b}]++
		}
	}
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		mu.Lock()
		defer mu.Unlock()
		onMsg(m)
	}, nil)
	take := testGateCollect(t, s)
	aiStop := make(chan struct{})
	defer close(aiStop)
	s.startNPCAI(aiStop)
	stopPoll := make(chan struct{})
	defer close(stopPoll)
	go func() {
		for {
			select {
			case <-stopPoll:
				return
			case <-time.After(50 * time.Millisecond):
			}
			for _, g := range take() {
				mu.Lock()
				onMsg(g.m)
				mu.Unlock()
			}
		}
	}()
	n := s.npcs
	n.mu.Lock()
	var mon *NPC
	for _, o := range n.world(2).npcs {
		if o.cb.raw != nil && n.hittable(o) && o.sm == nil && !o.Service && o.MaxHP < 50000 && (mon == nil || o.MaxHP > mon.MaxHP) {
			mon = o
		}
	}
	mon.mv.on = false
	mx, my, mz, monID := mon.X, mon.Y, mon.Z, mon.ID
	n.mu.Unlock()

	const id = int64(3601)
	p := &Player{RoleID: id, Prof: 4, Level: 60, WorldTid: 2, X: mx + 2, Y: my, Z: mz, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 4, Level: 60, Branch: 1}
	p.info.Detail.SkillData = []byte{2, 1, 0, 702 & 0xff, 702 >> 8, 1}
	s.world.add(p)
	s.world.markReady(p)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(id); return ok && a.known && a.maxHP > 0 })
	s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: monID}})
	s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(702)}, {K: "target_id", V: monID},
		{K: "pos_x", V: mx}, {K: "pos_y", V: my}, {K: "pos_z", V: mz}, {K: "param", V: int8(0)}})
	summons := func() []*NPC {
		n.mu.Lock()
		defer n.mu.Unlock()
		return n.summonsOf(id)
	}
	waitFor(t, "summon of skill 702", func() bool { return len(summons()) > 0 })
	sm := summons()[0]
	n.mu.Lock()
	tid, until, lvl := sm.TID, sm.sm.until, sm.Level
	n.mu.Unlock()
	if tid != 8487 || until.Sub(time.Now()) < 13*time.Second || until.Sub(time.Now()) > 15*time.Second {
		t.Fatalf("summon tid %d level %d, %v left", tid, lvl, time.Until(until))
	}
	waitFor(t, "npc info with the master", func() bool { mu.Lock(); defer mu.Unlock(); _, ok := infos[sm.ID]; return ok })
	mu.Lock()
	st, _ := infos[sm.ID].Int("state")
	pk, _ := infos[sm.ID].Int("tidSummonPack")
	mu.Unlock()
	if uint64(st)&stateSummon == 0 || pk != 8488 {
		t.Fatalf("summon info state %x pack %d", st, pk)
	}
	// the master fights the monster: the summon attacks it too
	n.mu.Lock()
	n.summonFollowAggro(id, monID, time.Now())
	n.mu.Unlock()
	waitFor(t, "summon attacks the monster", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return hits[[2]int64{sm.ID, monID}] > 0
	})
	// its time is up
	n.mu.Lock()
	sm.sm.until = time.Now()
	n.mu.Unlock()
	waitFor(t, "summon gone after its time", func() bool { mu.Lock(); defer mu.Unlock(); return gone[sm.ID] })
	if len(summons()) != 0 {
		t.Fatal("summon still there")
	}

	// pack 8039: aggressive 8037 at the master's level, fought back
	s.onSummon(&skillR{b: (&skillW{}).i64(id).u32(8039).u8(0).f32(0).f32(0).f32(0).b})
	waitFor(t, "war machine summon", func() bool { return len(summons()) == 1 })
	wm := summons()[0]
	n.mu.Lock()
	wtid, wlvl := wm.TID, wm.Level
	n.mu.Unlock()
	if wtid != 8037 || wlvl != 60 {
		t.Fatalf("war machine summon tid %d level %d", wtid, wlvl)
	}
	// its attack 1036 runs about 8 s after the cast starts (libskill):
	// keep it longer than its 10 s so the monster can answer
	n.mu.Lock()
	wm.sm.until = time.Now().Add(time.Minute)
	n.mu.Unlock()
	waitLong(t, 15*time.Second, "aggressive summon attacks a monster", func() bool {
		mu.Lock()
		defer mu.Unlock()
		for k := range hits {
			if k[0] == wm.ID {
				return true
			}
		}
		return false
	})
	waitLong(t, 15*time.Second, "a monster fights the summon back", func() bool {
		mu.Lock()
		defer mu.Unlock()
		for k := range hits {
			if k[1] == wm.ID && isNPCID(k[0]) {
				return true
			}
		}
		return false
	})
	s.summonLeave(id)
	if len(summons()) != 0 {
		t.Fatal("summons stay after the master left")
	}
}

func waitLong(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timeout waiting for %s", what)
}
