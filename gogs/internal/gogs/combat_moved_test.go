package gogs

import (
	"sync/atomic"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// stepTo is the C2S player_move of a client.
func stepTo(t *testing.T, s *Server, p *Player, x, y, z float32) {
	t.Helper()
	v := s.world.snap(p)
	data, err := s.spec.Encode(gsproto.C2S, "player_move", map[string]any{"info": map[string]any{"pos_x": x, "pos_y": y, "pos_z": z,
		"world_tid": s.mapTid(v.WorldTid), "flags": 0, "use_time": 100, "speed": 0, "face_dir": 0}})
	if err != nil {
		t.Fatal(err)
	}
	s.handleC2S(&uproto.C2SLineData{Roleid: p.RoleID, UclientSid: p.UclientSid, Data: data})
}

// TestWhirlwindWalks: the whirl of the warrior (skill 23) goes on while he
// walks and hits who he comes to, not who stood around the place of the cast.
func TestWhirlwindWalks(t *testing.T) {
	hits := make(chan [2]int64, 1000)
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		switch m.Name {
		case "object_be_attacked":
			a, _ := m.Fields.Int("attacker")
			b, _ := m.Fields.Int("victim")
			hits <- [2]int64{a, b}
		}
	}, nil)
	n := s.npcs
	n.mu.Lock()
	var mon *NPC
	for _, o := range n.world(2).npcs {
		if o.cb.raw != nil && n.hittable(o) && o.sm == nil && !o.Service && (mon == nil || o.MaxHP > mon.MaxHP) {
			mon = o
		}
	}
	mon.mv.on = false
	mx, my, mz, id := mon.X, mon.Y, mon.Z, mon.ID
	n.mu.Unlock()

	const role = int64(3921)
	p := &Player{RoleID: role, Prof: 1, Level: 60, WorldTid: 2, X: mx + 14, Y: my, Z: mz, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60}
	p.info.Detail.SkillData = []byte{2, 1, 0, 23, 0, 1}
	s.world.add(p)
	s.world.markReady(p)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(role); return ok && a.known && a.maxHP > 0 })
	s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(23)}, {K: "target_id", V: int64(0)},
		{K: "pos_x", V: mx + 14}, {K: "pos_y", V: my}, {K: "pos_z", V: mz}, {K: "param", V: int8(0)}})
	count := func() (k int) {
		for {
			select {
			case h := <-hits:
				if h == [2]int64{role, id} {
					k++
				}
			default:
				return
			}
		}
	}
	time.Sleep(300 * time.Millisecond)
	if k := count(); k != 0 {
		t.Fatalf("%d hits from 14 m", k)
	}
	start := time.Now()
	for d := float32(13); d >= 1; d-- {
		stepTo(t, s, p, mx+d, my, mz)
		time.Sleep(60 * time.Millisecond)
	}
	time.Sleep(1500 * time.Millisecond)
	k := count()
	t.Logf("%d hits, %v after the start", k, time.Since(start).Round(time.Millisecond))
	if k < 2 {
		t.Errorf("%d hits near the monster", k)
	}
}

// TestPurgatoryBalls: the hidden monster 4898 of the purgatory leaves a ball
// that heals (4959) and one for the attack (4967); a player who walks over
// them gets their buffs without any skill of his own.
func TestPurgatoryBalls(t *testing.T) {
	type ball struct {
		tid     int64
		x, y, z float32
	}
	balls := make(chan ball, 100)
	var buffs atomic.Int32
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		if m.Name == "object_buff_notify" && actor == 3922 {
			buffs.Add(1)
		}
	}, nil)
	orig := s.combat.link.onEv
	s.combat.link.onEv = func(e skillEvent) {
		if e.op == 0x9A && len(e.body) > 16 {
			if m := s.spec.Decode(gsproto.S2C, e.body[16:]); m != nil && m.Name == "subobject_enter_world" {
				v, _ := m.Fields.Get("info")
				f, _ := v.(gsproto.Obj)
				tid, _ := f.Int("tid")
				balls <- ball{tid, fval(f, "x"), fval(f, "y"), fval(f, "z")}
			}
		}
		orig(e)
	}
	n := s.npcs
	n.mu.Lock()
	w := n.world(9)
	var o *NPC
	for _, x := range w.npcs {
		if x.TID == 4898 {
			o = x
		} else {
			x.mv.on = false
		}
	}
	x, y, z, id := o.X, o.Y, o.Z, o.ID
	n.mu.Unlock()
	p := exclusivePlayer(s, 3922, 80, 9, x+20, y, z)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(3922); return ok && a.known && a.maxHP > 0 })
	s.syncNPCs(p)
	s.combat.link.send(0x0B, (&skillW{}).i64(id).i64(id).i32(674).i32(1))
	for i := 0; i < 2; i++ {
		var b ball
		select {
		case b = <-balls:
		case <-time.After(5 * time.Second):
			t.Fatal("no ball")
		}
		if b.tid != 4959 && b.tid != 4967 {
			t.Fatalf("ball %d", b.tid)
		}
		was := buffs.Load()
		stepTo(t, s, p, b.x+1, b.y, b.z)
		waitFor(t, "the buff of the ball", func() bool { return buffs.Load() > was })
		stepTo(t, s, p, x+20, y, z)
	}
}
