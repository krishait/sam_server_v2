package gogs

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// startSkillhostTest starts skillhost and a gogs server linked to it (the
// GOGS_* variables of TestCombatSkillhost). onPkt sees every S2C packet
// skillhost sends (actor, decoded packet).
func startSkillhostTest(t *testing.T, onPkt func(actor int64, m *gsproto.Msg), onEv func(e skillEvent)) *Server {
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
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost = conf, data, os.Getenv("GOGS_GS_EXT"), addr
	s := New(cfg)
	if s.combat == nil {
		t.Fatal("combat off")
	}
	orig := s.combat.link.onEv
	s.combat.link.onEv = func(e skillEvent) {
		if e.op == 0x82 && onPkt != nil {
			r := &skillR{b: e.body}
			r.u8()
			actor := r.i64()
			pkt := r.bytes(int(r.u32()))
			onPkt(actor, s.spec.Decode(gsproto.S2C, pkt))
		}
		if onEv != nil {
			onEv(e)
		}
		orig(e)
	}
	time.Sleep(300 * time.Millisecond)
	s.combat.start()
	t.Cleanup(s.combat.close)
	waitFor(t, "skillhost link", s.combat.link.up)
	return s
}

// TestBuffSurveySkillhost: every innate skill of professions 1-6 at level
// 60 cast on the caster itself; logs the buffs they give (object_buff_notify).
func TestBuffSurveySkillhost(t *testing.T) {
	if os.Getenv("BUFF_SURVEY") == "" {
		t.Skip("BUFF_SURVEY not set (a survey, about 3 minutes)")
	}
	var mu sync.Mutex
	var skills []int64
	icons := map[int64][]any{}
	got := map[string]int{}
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		mu.Lock()
		defer mu.Unlock()
		got[m.Name]++
		switch m.Name {
		case "skill_data":
			v, _ := m.Fields.Get("items")
			skills = skills[:0]
			for _, it := range v.([]any) {
				if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
					skills = append(skills, id)
				}
			}
		case "object_buff_notify":
			v, _ := m.Fields.Get("buffList")
			if l, ok := v.([]any); ok && len(l) > 0 {
				icons[actor] = l
			}
		}
	}, nil)
	n := s.npcs
	n.mu.Lock()
	var mon *NPC
	for _, o := range n.world(2).npcs {
		if o.cb.raw != nil && (mon == nil || o.MaxHP > mon.MaxHP) {
			mon = o
		}
	}
	mon.mv.on = false
	mx, my, mz, monID := mon.X, mon.Y, mon.Z, mon.ID
	n.mu.Unlock()
	for prof := 1; prof <= 6; prof++ {
		id := int64(2000 + prof)
		p := &Player{RoleID: id, Prof: uint8(prof), Level: 60, WorldTid: 2, X: mx + 1, Y: my, Z: mz, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: uint8(prof), Level: 60}
		if l := os.Getenv("BUFF_SURVEY_SKILLS"); l != "" { // "1,2,7": these skills at level 1
			ids := strings.Split(l, ",")
			b := []byte{2, byte(len(ids)), byte(len(ids) >> 8)}
			for _, v := range ids {
				n, _ := strconv.Atoi(v)
				b = append(b, byte(n), byte(n>>8), 1)
			}
			p.info.Detail.SkillData = b
		}
		mu.Lock()
		skills = nil
		mu.Unlock()
		s.world.add(p)
		s.world.markReady(p)
		s.refreshNPCs(p)
		s.combatEnter(p)
		waitFor(t, "skill_data", func() bool { mu.Lock(); defer mu.Unlock(); return len(skills) > 0 })
		mu.Lock()
		sk := append([]int64(nil), skills...)
		mu.Unlock()
		for _, sid := range sk {
			mu.Lock()
			delete(icons, id)
			mu.Unlock()
			tg := id
			if os.Getenv("BUFF_SURVEY_MON") != "" {
				tg = monID
			}
			s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: tg}})
			s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(sid)}, {K: "target_id", V: tg},
				{K: "pos_x", V: mx}, {K: "pos_y", V: my}, {K: "pos_z", V: mz}, {K: "param", V: int8(0)}})
			time.Sleep(1500 * time.Millisecond)
			s.combat.link.send(0x09, (&skillW{}).i64(monID).f32(1)) // monster back to full HP
			mu.Lock()
			if l := icons[id]; l != nil {
				t.Logf("prof %d skill %d: icons %v", prof, sid, l)
			}
			mu.Unlock()
		}
	}
	mu.Lock()
	t.Logf("packets %v", got)
	mu.Unlock()
}

// TestBuffSkillhost: buffs of skills and of quests are real. A level 60
// warrior with skills 16 (self buff, icon 340), 7, 8 and 19 (buffs on the
// enemy): the icons reach the client (object_buff_notify of the player and,
// selected, of the monster), the self buff ends by itself, a quest buff
// (DeliverBuff through skillhost op 0x15) shows its icon, the seals of the
// enemy buffs reach gogs (0x92).
func TestBuffSkillhost(t *testing.T) {
	var mu sync.Mutex
	icons := map[int64]map[int64]bool{} // actor -> icons now
	notifies := map[int64]int{}
	seals := 0
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		if m.Name != "object_buff_notify" {
			return
		}
		id, _ := m.Fields.Int("id")
		v, _ := m.Fields.Get("buffList")
		cur := map[int64]bool{}
		l, _ := v.([]any)
		for _, e := range l {
			if b, ok := e.(gsproto.Obj).Int("buff"); ok {
				cur[b] = true
			}
		}
		mu.Lock()
		icons[id] = cur
		notifies[id]++
		mu.Unlock()
	}, func(e skillEvent) {
		if e.op == 0x92 {
			mu.Lock()
			seals++
			mu.Unlock()
		}
	})
	n := s.npcs
	n.mu.Lock()
	var mon *NPC
	for _, o := range n.world(2).npcs {
		if o.cb.raw != nil && (mon == nil || o.MaxHP > mon.MaxHP) {
			mon = o
		}
	}
	mon.mv.on = false
	mx, my, mz, monID := mon.X, mon.Y, mon.Z, mon.ID
	n.mu.Unlock()

	const id = int64(3001)
	p := &Player{RoleID: id, Prof: 1, Level: 60, WorldTid: 2, X: mx + 1, Y: my, Z: mz, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60}
	b := []byte{2, 4, 0}
	for _, sk := range []uint16{16, 7, 8, 19} {
		b = append(b, byte(sk), byte(sk>>8), 1)
	}
	p.info.Detail.SkillData = b
	s.world.add(p)
	s.world.markReady(p)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(id); return ok && a.known && a.maxHP > 0 })
	has := func(who, icon int64) func() bool {
		return func() bool { mu.Lock(); defer mu.Unlock(); return icons[who][icon] }
	}
	cast := func(skill uint16, target int64) {
		s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: target}})
		s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: skill}, {K: "target_id", V: target},
			{K: "pos_x", V: mx}, {K: "pos_y", V: my}, {K: "pos_z", V: mz}, {K: "param", V: int8(0)}})
	}

	a0, _ := s.combat.actor(id)
	cast(16, id)
	waitFor(t, "self buff icon 340", has(id, 340))
	time.Sleep(4 * time.Second) // the buff ends by its timer (Buff::SetTimer, about 6 s)
	waitFor(t, "self buff 340 over", func() bool { return !has(id, 340)() })

	for _, sk := range []uint16{7, 8, 19} {
		cast(sk, monID)
		time.Sleep(1500 * time.Millisecond)
		s.combat.link.send(0x09, (&skillW{}).i64(monID).f32(1)) // monster back to full HP
	}
	mu.Lock()
	t.Logf("notifies %v, seal events %d, stats %v", notifies, seals, s.Stats())
	monNotes := notifies[monID]
	mu.Unlock()
	if monNotes == 0 {
		t.Fatal("no object_buff_notify for the selected monster")
	}
	if seals == 0 || s.Stats()["s2c.object_seal_change"] == 0 {
		t.Fatal("no seals from the enemy buffs")
	}

	// the speed while casting comes back (SkillSession::EndSession -> OnSkillEnd)
	time.Sleep(2 * time.Second)
	if a, _ := s.combat.actor(id); a.run != a0.run || a.walk != a0.walk {
		t.Fatalf("speed after the skills: run %v walk %v, before %v %v", a.run, a.walk, a0.run, a0.walk)
	}

	// a seal on the player (as skillhost reports it) is in its state flags
	s.combat.onEvent(skillEvent{op: 0x92, body: (&skillW{}).i64(id).i64(int64(sealIdle | sealSilent)).i64(int64(sealIdle)).u8(1).b})
	if st := s.selfState(p)["state"].(uint64); st&sealMask != sealIdle|sealSilent {
		t.Fatalf("player state with seals 0x%x", st)
	}
	s.combat.onEvent(skillEvent{op: 0x92, body: (&skillW{}).i64(id).i64(0).i64(int64(sealIdle)).u8(0).b})
	if st := s.selfState(p)["state"].(uint64); st&sealMask != 0 {
		t.Fatalf("player state after the seals 0x%x", st)
	}

	// quest buff (TaskInterface::DeliverBuff -> SkillInterface::AddSkillBuff)
	s.combat.link.send(0x15, (&skillW{}).i64(id).u16(340))
	waitFor(t, "quest buff icon 340", has(id, 340))
}
