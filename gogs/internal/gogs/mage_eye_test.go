package gogs

import (
	"testing"
	"time"
)

// The story of "Глаз мага": quest 2423 makes the instance 12236, its quest
// 2372 calls the bird 12237 (controller 784), and aiscript/policy73.lua ends
// it: the bird flees after 55 s of fight and the control monster 12706 kills
// itself.
const (
	eyeQuest, eyeInst, eyeCtrl = 2423, 12236, 784
	eyeBird, eyeMage, eyeWin   = 12237, 12240, 12706
)

func (r *waveRun) alive(tid uint32) *NPC {
	for _, o := range r.w.npcs {
		if o.TID == tid && !o.cb.dead {
			return o
		}
	}
	return nil
}

// TestMageEyeScript: the instance ends both ways, with the bird killed at
// once and with the bird that lives to its flight.
func TestMageEyeScript(t *testing.T) {
	s := waveServer(t)
	for i, quick := range []bool{true, false} {
		r := newWaveRun(s, eyeInst, instKeyBase+int32(i))
		r.quick = quick
		r.n.mu.Lock()
		r.n.activeSpawn(r.w, eyeCtrl, true)
		r.n.mu.Unlock()
		mage := false
		sec := 0
		for ; sec < 120 && r.n.sceneOf(r.key)[1] < 2; sec++ {
			if o := r.alive(eyeBird); o != nil && !quick {
				o.cb.hp = o.MaxHP // a weak player
			}
			r.step()
			mage = mage || r.alive(eyeMage) != nil
		}
		if r.n.sceneOf(r.key)[1] != 2 || r.alive(eyeBird) != nil || quick != (r.kills == 1) || quick == mage || quick && sec > 30 {
			t.Errorf("quick %v: scene %v after %d s, %d kills, mage %v", quick, r.n.sceneOf(r.key), sec, r.kills, mage)
		}
		for i := 0; i < 20; i++ {
			r.step()
		}
		if r.casts == 0 {
			t.Errorf("quick %v: the control monster did not cast", quick)
		}
		r.close()
	}
}

// questInst gives the quest and takes the player into the instance it makes.
func questInst(t *testing.T, s *Server, role int64, quest uint32, tid int32) *liveRun {
	t.Helper()
	p := exclusivePlayer(s, role, 100, 20, 34, 0, -143)
	loaded := s.Stats()["task.loaded"]
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > loaded })
	s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(quest).i64(0).b, 0, 0, 0, 0, 0, 0)
	r := &liveRun{p: p, known: map[int64]time.Time{}, lastAct: time.Now()}
	waitFor(t, "the quest makes the instance", func() bool {
		st := s.instSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, in := range st.byID {
			if _, ok := in.pending[role]; ok {
				r.inst = in
			}
		}
		return r.inst != nil
	})
	if r.inst.t.id != tid {
		t.Fatalf("quest %d: instance %d", quest, r.inst.t.id)
	}
	if !s.instLogin(p, r.inst.id, instLoginType, 0) {
		t.Fatal("no way in")
	}
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	s.instEnter(p)
	s.npcs.mu.Lock()
	r.w = s.npcs.worlds[r.inst.key]
	s.npcs.mu.Unlock()
	return r
}

// find is a living monster of the copy and whether its script runs.
func (r *liveRun) find(s *Server, tid uint32) (int64, bool) {
	s.npcs.mu.Lock()
	defer s.npcs.mu.Unlock()
	for id, o := range r.w.npcs {
		if o.TID == tid && !o.cb.dead {
			return id, o.sc != nil
		}
	}
	return 0, false
}

func (r *liveRun) result(s *Server) int32 {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return int32(r.inst.result)
}

// TestMageEyeQuest is the whole way with skillhost: the quest makes the
// instance, the bird dies in its first seconds, the instance is won, the
// quest counts it and takes the player to the map 20.
func TestMageEyeQuest(t *testing.T) {
	s := liveInstServer(t)
	r := questInst(t, s, 7100, eyeQuest, eyeInst)
	waitFor(t, "the control monster has its script", func() bool { _, ok := r.find(s, eyeWin); return ok })
	s.npcs.mu.Lock()
	s.npcs.activeSpawn(r.w, eyeCtrl, true) // quest 2372 does it
	s.npcs.mu.Unlock()
	s.npcFlush()
	waitFor(t, "the bird", func() bool { _, ok := r.find(s, eyeBird); return ok })
	id, _ := r.find(s, eyeBird)
	s.npcDie(id, r.p.RoleID)
	start := time.Now()
	for time.Since(start) < 40*time.Second && s.Stats()["task.transport"] == 0 {
		time.Sleep(200 * time.Millisecond)
	}
	if id, _ := r.find(s, eyeWin); id != 0 || r.result(s) != instResultWin {
		t.Errorf("control monster %d, result %d", id, r.result(s))
	}
	if s.Stats()["task.transport"] == 0 {
		t.Error("the quest did not count the instance")
	}
}

// TestNightmareQuests: the two other story instances that end by the suicide
// of an exit monster (policy 241). 2396 "Начало кошмаров": 15 monsters, the
// chief, 20 s at a place. 2419 "Падший герой": 20 s at a place.
func TestNightmareQuests(t *testing.T) {
	s := liveInstServer(t)
	a := questInst(t, s, 7201, 2396, 13706)
	b := questInst(t, s, 7202, 2419, 13748)
	start := time.Now()
	for time.Since(start) < 90*time.Second && (a.result(s) == 0 || b.result(s) == 0) {
		if a.result(s) == 0 {
			if a.kills < 16 {
				a.killNext(s, 13710, 13711, 13712, 13713)
			} else {
				a.move(s, -117, 0, 142)
			}
		}
		if b.result(s) == 0 {
			b.move(s, -14.7, 14.2, -63.4)
		}
		time.Sleep(500 * time.Millisecond)
	}
	if a.result(s) != instResultWin || b.result(s) != instResultWin {
		t.Errorf("after %v: 13706 result %d (%d kills), 13748 result %d", time.Since(start).Round(time.Second), a.result(s), a.kills, b.result(s))
	}
	left := time.Now()
	for time.Since(left) < 15*time.Second && s.Stats()["task.transport"] == 0 {
		time.Sleep(200 * time.Millisecond)
	}
	if s.Stats()["task.transport"] == 0 { // 2396 takes him to the map 20
		t.Error("quest 2396 did not count its instance")
	}
	t.Logf("done after %v", time.Since(start).Round(time.Second))
}

// killNext goes to one of the monsters and kills it.
func (r *liveRun) killNext(s *Server, tids ...uint32) {
	for _, tid := range tids {
		id, _ := r.find(s, tid)
		if id == 0 {
			continue
		}
		s.npcs.mu.Lock()
		_, o := s.npcs.find(id)
		x, y, z, lvl := o.X, o.Y, o.Z, o.Level
		s.npcs.mu.Unlock()
		r.move(s, x, y, z)
		r.kills++
		s.taskEvent(r.p, tevKill, (&skillW{}).u32(tid).u32(uint32(lvl)).b)
		s.npcDie(id, r.p.RoleID)
		return
	}
}
