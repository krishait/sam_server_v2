package gogs

import (
	"encoding/binary"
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
		if o.cb.raw != nil && n.hittable(o) && (mon == nil || o.MaxHP > mon.MaxHP) {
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
		if o.cb.raw != nil && n.hittable(o) && (mon == nil || o.MaxHP > mon.MaxHP) {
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

// savedBuffs reads RoleDetail.BuffData: buff id -> end time (Buff::Save
// starts with the absolute timeout).
func savedBuffs(b []byte) (map[uint32]int32, bool) {
	if len(b) < 12 || binary.LittleEndian.Uint32(b) != 2 {
		return nil, false
	}
	m := map[uint32]int32{}
	n, off := int(binary.LittleEndian.Uint32(b[8:])), 12
	for i := 0; i < n; i++ {
		if off+12 > len(b) {
			return nil, false
		}
		id, sz := binary.LittleEndian.Uint32(b[off:]), int(binary.LittleEndian.Uint32(b[off+4:]))
		m[id] = int32(binary.LittleEndian.Uint32(b[off+8:]))
		off += 8 + sz
	}
	return m, off == len(b)
}

// TestBuffSaveSkillhost: buffs go into RoleDetail.BuffData and come back.
// Quest buff 602 gives buff 4697 (about an hour, saved: mask 0x100000). The
// set reaches gogs (0x93), PutRole gets it with the save time of now; the
// role comes again after 4000 s offline: the buff is back with the time it
// had left (BuffMan::Load moves its end by the time offline), its icon shown;
// a saved buff already over is dropped.
func TestBuffSaveSkillhost(t *testing.T) {
	var mu sync.Mutex
	var last []byte
	icons := 0
	const id = int64(3201)
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		if m.Name != "object_buff_notify" {
			return
		}
		if who, _ := m.Fields.Int("id"); who != id {
			return
		}
		v, _ := m.Fields.Get("buffList")
		l, _ := v.([]any)
		mu.Lock()
		icons = len(l)
		mu.Unlock()
	}, func(e skillEvent) {
		if e.op == 0x93 {
			r := &skillR{b: e.body}
			if r.i64() == id {
				b := r.bytes(int(r.u32()))
				mu.Lock()
				last = append([]byte(nil), b...)
				mu.Unlock()
			}
		}
	})
	p := &Player{RoleID: id, Prof: 1, Level: 60, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60}
	s.world.add(p)
	s.world.markReady(p)
	saved := func() map[uint32]int32 {
		mu.Lock()
		defer mu.Unlock()
		m, _ := savedBuffs(last)
		return m
	}
	enter := func() {
		mu.Lock()
		last, icons = nil, 0
		mu.Unlock()
		s.combatEnter(p)
		waitFor(t, "buff set (0x93)", func() bool { return saved() != nil })
	}
	enter()
	if m := saved(); len(m) != 0 {
		t.Fatalf("buffs of a new role: %v", m)
	}
	s.combat.link.send(0x15, (&skillW{}).i64(id).u16(602))
	waitFor(t, "buff 4697 saved", func() bool { return saved()[4697] != 0 })
	end := saved()[4697]
	if left := int64(end) - time.Now().Unix(); left < 3000 || left > 3700 {
		t.Fatalf("buff 4697 ends in %d s", left)
	}
	waitFor(t, "buff icon", func() bool { mu.Lock(); defer mu.Unlock(); return icons > 0 })

	var v roleData
	s.buffSave(p, &v)
	if st := int64(binary.LittleEndian.Uint32(v.Detail.BuffData[4:])); st < time.Now().Unix()-2 {
		t.Fatalf("PutRole save time %d", st)
	}
	if m, ok := savedBuffs(v.Detail.BuffData); !ok || m[4697] != end {
		t.Fatalf("PutRole BuffData %v %x", m, v.Detail.BuffData)
	}

	// the role left and comes again later; d: the saved data to change
	again := func(change func(d []byte)) {
		s.combatLeave(id)
		s.buffLeave(id)
		d := append([]byte(nil), v.Detail.BuffData...)
		change(d)
		p.info.Detail.BuffData = d
		time.Sleep(200 * time.Millisecond)
		enter()
	}
	now := time.Now().Unix()
	again(func(d []byte) { binary.LittleEndian.PutUint32(d[4:], uint32(now-4000)) })
	if got := saved()[4697]; got < end+3999 || got > end+4002 {
		t.Fatalf("buff 4697 after 4000 s offline ends at %d, was %d", got, end)
	}
	waitFor(t, "buff icon after the login", func() bool { mu.Lock(); defer mu.Unlock(); return icons > 0 })

	again(func(d []byte) { binary.LittleEndian.PutUint32(d[20:], uint32(time.Now().Unix()-10)) }) // the first buff's end
	if m := saved(); len(m) != 0 {
		t.Fatalf("buffs over still loaded: %v", m)
	}
}

// TestEquipSkillSkillhost: the skill addons of the equipment act on the
// player itself. Item 2125 (slot 1, special addons 7887) teaches skill 1024
// (enhance_skill_learn_addon), a passive skill with buff 4695. Equipped: the
// client gets player_extra_skill 1024; swapped for an item without skills:
// player_extra_skill again (RemoveSkill); logging in with it worn: again
// player_extra_skill 1024 (skill_data leaves the addon skills out, as in gs).
func TestEquipSkillSkillhost(t *testing.T) {
	var mu sync.Mutex
	extra := []int64{}
	var skills []int64
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		mu.Lock()
		defer mu.Unlock()
		switch m.Name {
		case "player_extra_skill":
			id, _ := m.Fields.Int("skill_id")
			extra = append(extra, id)
		case "skill_data":
			v, _ := m.Fields.Get("items")
			skills = []int64{}
			l, _ := v.([]any)
			for _, it := range l {
				if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
					skills = append(skills, id)
				}
			}
		}
	}, nil)
	s.bags.out = func(*Player, []byte) {}
	time.Sleep(2 * time.Second) // skillhost loads the gs data
	const skillItem, learnt = 2125, 1024
	if s.equipMask(skillItem)&2 == 0 {
		t.Skip("no item 2125 for slot 1 in this data")
	}
	// another slot 1 item without special addons
	el := s.elements()
	other := int32(0)
	for _, id := range el.IDs(s.tmpl(skillItem).dt) {
		r, err := el.Get(s.tmpl(skillItem).dt, id)
		if err != nil || id == skillItem || s.equipMask(int32(id))&2 == 0 {
			continue
		}
		lvl, _ := r.Int("require_level")
		spe, _ := r.Int("id_spe_prop_storate")
		g, _ := r.Int("require_gender")
		if lvl <= 60 && spe == 0 && g == 2 {
			other = int32(id)
			break
		}
	}
	if other == 0 {
		t.Skip("no other slot 1 item")
	}
	const id = int64(3301)
	p := &Player{RoleID: id, Prof: 1, Level: 60, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60}
	p.info.Bag.EquipCapacity = 48
	p.info.Bag.EquipBackpack = []uproto.RoleItem{{Id: skillItem, Pos: 4, TotalCount: 1, MaxCount: 1, Proctype: procNeedInit, Guid: 91},
		{Id: other, Pos: 5, TotalCount: 1, MaxCount: 1, Proctype: procNeedInit, Guid: 92}}
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	waitFor(t, "skill_data", func() bool { mu.Lock(); defer mu.Unlock(); return skills != nil })
	equip := func(pos uint16) {
		d := binary.LittleEndian.AppendUint16(nil, 16)
		d = append(d, invEquipBack, invEquipment)
		d = binary.LittleEndian.AppendUint16(d, pos)
		d = binary.LittleEndian.AppendUint16(d, 1)
		s.handleInvCmd(p, "swap_item", d)
	}
	equip(4)
	waitFor(t, "player_extra_skill on equip", func() bool { mu.Lock(); defer mu.Unlock(); return len(extra) >= 1 })
	equip(5)
	waitFor(t, "player_extra_skill on the swap", func() bool { mu.Lock(); defer mu.Unlock(); return len(extra) >= 2 })
	mu.Lock()
	if extra[0] != learnt || extra[1] != learnt {
		t.Fatalf("player_extra_skill %v", extra)
	}
	mu.Unlock()

	// worn at login: the skill is in skill_data
	equip(5) // item 2125 back on
	waitFor(t, "player_extra_skill again", func() bool { mu.Lock(); defer mu.Unlock(); return len(extra) >= 3 })
	b := s.bagOf(p)
	b.mu.Lock()
	worn := b.inv[invEquipment].item(1)
	b.mu.Unlock()
	if worn == nil || worn.tid != skillItem {
		t.Fatalf("worn %+v", worn)
	}
	s.combatEnter(p)
	waitFor(t, "player_extra_skill at login", func() bool { mu.Lock(); defer mu.Unlock(); return len(extra) >= 4 })
	mu.Lock()
	defer mu.Unlock()
	if extra[3] != learnt {
		t.Fatalf("player_extra_skill at login %v", extra)
	}
}

// TestBuffDrop: the instance buffs (mask 0x4010000) leave BuffData, the rest
// stays; data that does not parse stays as it is.
func TestBuffDrop(t *testing.T) {
	entry := func(id, mask uint32) []byte {
		d := make([]byte, 18) // i32 timeout, u8, u8, i32 mask, i64 sender
		binary.LittleEndian.PutUint32(d[6:], mask)
		e := binary.LittleEndian.AppendUint32(nil, id)
		e = binary.LittleEndian.AppendUint32(e, uint32(len(d)))
		return append(e, d...)
	}
	b := binary.LittleEndian.AppendUint32(nil, 2)
	b = binary.LittleEndian.AppendUint32(b, 1797600000)
	b = binary.LittleEndian.AppendUint32(b, 3)
	b = append(b, entry(10, 0x100000)...)
	b = append(b, entry(11, 0x100000|0x10000)...)
	b = append(b, entry(12, 0x4000000|0x100000)...)
	got := buffDrop(b, buffInstanceOnly)
	m, ok := savedBuffs(got)
	if !ok || len(m) != 1 {
		t.Fatalf("after drop %v %x", m, got)
	}
	if _, ok := m[10]; !ok {
		t.Fatalf("buff 10 gone: %v", m)
	}
	bad := append([]byte(nil), b[:len(b)-1]...)
	if r := buffDrop(bad, buffInstanceOnly); len(r) != len(bad) {
		t.Fatal("cut data changed")
	}
}

// TestSkillMoveSkillhost: a skill that moves its caster (ObjectInterface::
// SkillMove; archer skill 448 jumps back from the target) moves the player
// in gogs' world too (event 0x94).
func TestSkillMoveSkillhost(t *testing.T) {
	var mu sync.Mutex
	var skills []int64
	s := startSkillhostTest(t, func(actor int64, m *gsproto.Msg) {
		if m.Name != "skill_data" {
			return
		}
		v, _ := m.Fields.Get("items")
		mu.Lock()
		defer mu.Unlock()
		skills = []int64{}
		l, _ := v.([]any)
		for _, it := range l {
			if id, ok := it.(gsproto.Obj).Int("idSkill"); ok {
				skills = append(skills, id)
			}
		}
	}, nil)
	n := s.npcs
	n.mu.Lock()
	var mon *NPC
	for _, o := range n.world(2).npcs {
		if o.cb.raw != nil && n.hittable(o) && (mon == nil || o.MaxHP > mon.MaxHP) {
			mon = o
		}
	}
	mon.mv.on = false
	mx, my, mz, monID := mon.X, mon.Y, mon.Z, mon.ID
	n.mu.Unlock()

	const id = int64(3401)
	p := &Player{RoleID: id, Prof: 3, Level: 60, WorldTid: 2, X: mx + 3, Y: my, Z: mz, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 3, Level: 60}
	s.world.add(p)
	s.world.markReady(p)
	s.refreshNPCs(p)
	s.combatEnter(p)
	waitFor(t, "skill_data", func() bool { mu.Lock(); defer mu.Unlock(); return len(skills) > 0 })
	mu.Lock()
	has := false
	for _, sk := range skills {
		has = has || sk == 448
	}
	mu.Unlock()
	if !has {
		t.Skip("no skill 448 for an archer at level 60 in this data")
	}
	s.handleCombatCmd(p, "select_target", gsproto.Obj{{K: "id", V: monID}})
	s.handleCombatCmd(p, "cast_skill", gsproto.Obj{{K: "skill_id", V: uint16(448)}, {K: "target_id", V: monID},
		{K: "pos_x", V: mx}, {K: "pos_y", V: my}, {K: "pos_z", V: mz}, {K: "param", V: int8(0)}})
	waitFor(t, "skill move", func() bool { return s.Stats()["combat.skill_moves"] > 0 })
	v := s.world.snap(p)
	if d := (v.X-mx)*(v.X-mx) + (v.Z-mz)*(v.Z-mz); d <= 9.5 {
		t.Fatalf("player at %.1f %.1f, monster %.1f %.1f: not moved away", v.X, v.Z, mx, mz)
	}
	t.Logf("player %.1f %.1f -> %.1f %.1f", mx+3, mz, v.X, v.Z)
}
