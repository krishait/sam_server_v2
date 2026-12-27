package gogs

import "testing"

// TestHeirloomWaves: "Наследие небожителей" (instance 4825, map 131). Its
// script (policy139.lua) gives no height for the monsters of a wave: they must
// stand on the ground, not four metres under it, and run to the player behind
// the line at z = 151. Later waves come at up to five places.
func TestHeirloomWaves(t *testing.T) {
	s := waveServer(t)
	r := newWaveRun(s, 4825, instKeyBase+3)
	if r == nil {
		t.Fatal("no instance 4825")
	}
	defer r.close()
	n := r.n
	mob := func(o *NPC) bool { return o.TID == 4837 || o.TID == 4841 || o.TID == 4842 }
	wave := func() (out []*NPC) {
		n.mu.Lock() // the bodies go by a timer
		defer n.mu.Unlock()
		for _, o := range r.w.npcs {
			if mob(o) && !o.cb.dead {
				out = append(out, o)
			}
		}
		return
	}
	over := false
	for i := 0; i < 240 && !over; i++ { // the slowest kind makes half a metre a second
		r.now = r.now.Add(npcHeartbeat)
		n.view(r.role, r.key, r.pl.x, r.pl.z)
		n.mu.Lock()
		for _, o := range r.w.npcs {
			o.cb.reg = true
		}
		n.mu.Unlock()
		n.aiTick(r.people(), r.now)
		s.npcFlush()
		for _, o := range wave() {
			if h, ok := r.w.terrain.HeightAt(o.X, o.Z); !ok || o.Y < h-0.1 || o.Y > h+0.1 {
				t.Fatalf("monster %d at %.1f %.1f %.1f, the ground is %.1f", o.TID, o.X, o.Y, o.Z, h)
			}
			over = over || o.Z > 151
		}
	}
	if !over {
		t.Fatal("the monster of the first wave did not cross the line")
	}
	places := map[int]bool{}
	for i := 0; i < 400; i++ {
		seen := map[int64]bool{}
		for _, o := range wave() {
			seen[o.ID] = true
		}
		r.step()
		for _, o := range wave() {
			if !seen[o.ID] {
				places[int(o.X)] = true
			}
		}
	}
	if len(places) != 5 {
		t.Fatalf("the waves came at %v", places)
	}
}
