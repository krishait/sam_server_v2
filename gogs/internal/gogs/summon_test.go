package gogs

import (
	"encoding/binary"
	"math/rand"
	"os"
	"sync"
	"testing"
	"time"

	"samnet/internal/gamedata"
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
		n.mu.Lock() // the master hits harder, the monsters would stay on him
		for _, o := range n.world(2).npcs {
			if o.ai != nil && o.ai.aggro[wm.ID] > 0 {
				delete(o.ai.aggro, id)
			}
		}
		n.mu.Unlock()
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

func TestSummonInheritMaskEncodeAndHPUpdate(t *testing.T) {
	raw := make([]byte, 1200)
	w := &npcWorld{tid: 2, npcs: map[int64]*NPC{}, cells: map[cellKey][]*NPC{}}
	n := &npcSystem{
		worlds: map[int32]*npcWorld{2: w},
		insts:  map[int32]*npcInstWorld{},
		rnd:    rand.New(rand.NewSource(1)),
	}
	id := npcID(2, summonIndexBase+1)
	o := &NPC{
		ID: id, TID: 100, World: 2, Level: 10, MaxHP: 1000, Strong: 1,
		cb: npcCombat{hp: 1000, raw: raw},
		sm: &npcSummon{master: 42, killToMaster: true, attackable: true, inheritMask: 0x00080 | 0x00030},
	}
	w.npcs[id] = o

	msg := n.regMsg(o).b
	// Tail layout: master (8) + flags (1) + inheritMask (4) = 13 bytes.
	if len(msg) < 13 {
		t.Fatalf("regMsg too short: %d", len(msg))
	}
	tail := msg[len(msg)-13:]
	if gotMaster := int64(binary.LittleEndian.Uint64(tail[0:8])); gotMaster != 42 {
		t.Fatalf("master=%d, want 42", gotMaster)
	}
	if gotFlags := tail[8]; gotFlags != (1 | 16) {
		t.Fatalf("flags=%d, want %d", gotFlags, 1|16)
	}
	if gotMask := binary.LittleEndian.Uint32(tail[9:13]); gotMask != 0xb0 {
		t.Fatalf("inheritMask=0x%x, want 0xb0", gotMask)
	}

	// Without inheritMask: no bit 4 and no trailing uint32.
	o.sm.inheritMask = 0
	msgNoMask := n.regMsg(o).b
	if len(msgNoMask) != len(msg)-4 {
		t.Fatalf("regMsg without mask len=%d, want %d", len(msgNoMask), len(msg)-4)
	}
	if gotFlags := msgNoMask[len(msgNoMask)-1]; gotFlags != 1 {
		t.Fatalf("flags without mask=%d, want 1", gotFlags)
	}

	// setHP updates both cb.hp and MaxHP when maxHP > 0 (inherited max_hp from skillhost).
	n.setHP(id, 5000, 5000)
	if o.cb.hp != 5000 || o.MaxHP != 5000 {
		t.Fatalf("after setHP: hp=%d maxHP=%d, want 5000/5000", o.cb.hp, o.MaxHP)
	}
	if cur := n.curHP(o); cur != 5000 {
		t.Fatalf("curHP=%d, want 5000", cur)
	}
}

func TestVictimCreateMinorsNPCAndPlayer(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatalf("LoadElements: %v", err)
	}
	w := &npcWorld{tid: 2, npcs: map[int64]*NPC{}, cells: map[cellKey][]*NPC{}}
	n := &npcSystem{
		elems:  el,
		worlds: map[int32]*npcWorld{2: w},
		insts:  map[int32]*npcInstWorld{},
		tmpls:  map[uint32]npcTmpl{},
		seen:   map[int64]map[int64]bool{},
		rnd:    rand.New(rand.NewSource(7)),
	}
	s := New(DefaultConfig())
	s.npcs = n

	// Verify summonCfg parses inheritMask from offset 116 on a real record and find one that spawns.
	var cfg summonCfg
	var found bool
	var withMask bool
	dt := el.Schema.DataType("SUMMON_MONSTER_NPC_PACK_CONFIG")
	for _, id := range el.IDs(dt) {
		c, ok := n.summonCfg(id)
		if !ok || c.num <= 0 || c.pack <= 0 {
			continue
		}
		if r, err := el.Get(dt, id); err == nil && len(r.Raw) >= 120 {
			wantMask := binary.LittleEndian.Uint32(r.Raw[116:])
			if c.inheritMask != wantMask {
				t.Fatalf("pack %d inheritMask=0x%x, want 0x%x", id, c.inheritMask, wantMask)
			}
			if wantMask != 0 {
				withMask = true
			}
		}
		if pr, err := el.GetByName("MONSTER_NPC_PACK_CONFIG", uint32(c.pack)); err == nil && len(pr.Raw) >= 76 {
			// Pick a pack with guaranteed active_rate == 1 and valid monster id at slot 0.
			mid := binary.LittleEndian.Uint32(pr.Raw[12:])
			if mid > 0 && n.tmpl(mid, false).ok && !found {
				if _, err := el.GetByName("MONSTER_CONFIG", mid); err == nil && n.summonMax(c.category) > 0 {
					cfg = c
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("no usable SUMMON_MONSTER_NPC_PACK_CONFIG found in data_base.bytes")
	}
	t.Logf("using pack %d (num=%d, inheritMask=0x%x, anyWithMask=%v)", cfg.id, cfg.num, cfg.inheritMask, withMask)

	// NPC victim triggers VictimCreateMinors (0x99 with npc master, atPos=1, radius=3.0).
	npcIDVal := npcID(2, 10)
	victim := &NPC{ID: npcIDVal, TID: 1, World: 2, X: 100, Y: 10, Z: 100, Level: 20, MaxHP: 1000, Strong: 1}
	w.npcs[npcIDVal] = victim
	s.onSummon(&skillR{b: (&skillW{}).i64(npcIDVal).u32(uint32(cfg.id)).u8(1).f32(100).f32(10).f32(100).f32(3.0).b})
	if got := s.Stats()["npc.summoned"]; got != 1 {
		t.Fatalf("after NPC VictimCreateMinors: npc.summoned=%d, want 1", got)
	}
	if len(w.npcs) <= 1 {
		t.Fatal("expected NPC VictimCreateMinors to spawn minion(s)")
	}

	// Player victim triggers VictimCreateMinors (0x99 with player master, atPos=1, radius=2.0).
	p := &Player{RoleID: 9001, WorldTid: 2, Level: 50, X: 200, Y: 10, Z: 200, visible: map[int64]bool{}}
	s.world.add(p)
	s.onSummon(&skillR{b: (&skillW{}).i64(p.RoleID).u32(uint32(cfg.id)).u8(1).f32(200).f32(10).f32(200).f32(2.0).b})
	n.mu.Lock()
	sms := n.summonsOf(p.RoleID)
	n.mu.Unlock()
	if len(sms) == 0 {
		t.Fatal("expected player VictimCreateMinors to spawn summon(s)")
	}
	if sms[0].sm.master != p.RoleID || sms[0].sm.inheritMask != cfg.inheritMask {
		t.Fatalf("player summon mismatch: master=%d mask=0x%x, want master=%d mask=0x%x",
			sms[0].sm.master, sms[0].sm.inheritMask, p.RoleID, cfg.inheritMask)
	}
}
