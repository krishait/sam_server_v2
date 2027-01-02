package gogs

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// growServer is a server with a real growthhost (GOGS_GROWTHHOST) and no
// skillhost; got collects the packets of the clients.
func growServer(t *testing.T) (*Server, *[]string) {
	bin, conf, data := os.Getenv("GOGS_GROWTHHOST"), os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || conf == "" || data == "" {
		t.Skip("GOGS_GROWTHHOST / GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.GrowthHost = conf, data, os.Getenv("GOGS_GS_EXT"), bin
	s := New(cfg)
	if s.growth == nil {
		t.Fatal("no growthhost")
	}
	t.Cleanup(s.growth.close)
	got := &[]string{}
	s.bags.out = func(p *Player, pkt []byte) {
		*got = append(*got, fmt.Sprintf("%d:%s", binary.LittleEndian.Uint16(pkt), s.spec.Decode(gsproto.S2C, pkt).Name))
	}
	return s, got
}

func growPlayer(s *Server, id int64, level uint8) *Player {
	p := &Player{RoleID: id, Prof: 1, Level: level, WorldTid: 2, info: &roleData{Id: id}, visible: map[int64]bool{}}
	d := &p.info.Detail
	d.Id, d.Prof, d.Level, d.WorldTid, d.CampIndex, d.Hp, d.Branch = id, 1, level, 2, 255, 1000, 1
	p.info.Bag = uproto.RoleBag{Money: 5000000, NormalCapacity: 60, EquipCapacity: 60, ServantCapacity: 60}
	p.info.CashTotal = 100000
	s.world.add(p)
	return p
}

func TestGrowEnter(t *testing.T) {
	s, _ := growServer(t)
	p := growPlayer(s, 1001, 60)
	s.growEnter(p)
	d := s.detailOf(p)
	t.Logf("fight %d, extra %d", d.FightValue, len(s.growOf(p).extra))
	var l []string
	for _, x := range s.growOf(p).entry {
		l = append(l, fmt.Sprintf("%d:%s(%d)", binary.LittleEndian.Uint16(x.data), s.spec.Decode(gsproto.S2C, x.data).Name, len(x.data)))
	}
	t.Log(l)
	if d.FightValue == 0 {
		t.Fatal("no fight value")
	}
}

// c2sBytes builds a client command of the spec with every number = v.
func c2sBytes(t *testing.T, s *Server, name string, v byte) []byte {
	for id, c := range s.spec.RawC2S {
		if c.Name == name {
			n, _ := strconv.Atoi(id)
			d := binary.LittleEndian.AppendUint16(nil, uint16(n))
			for i := 0; i < c.Size-2; i++ {
				if i == 0 || v == 0 {
					d = append(d, v)
				} else {
					d = append(d, 0)
				}
			}
			return d
		}
	}
	t.Fatalf("no command %s", name)
	return nil
}

// TestGrowNoCrash: every progression command with empty and small arguments
// leaves growthhost alive.
func TestGrowNoCrash(t *testing.T) {
	s, got := growServer(t)
	p := growPlayer(s, 1002, 80)
	s.growEnter(p)
	var names []string
	for n := range growCommands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for _, v := range []byte{0, 1} {
			*got = nil
			a := s.growRun(p, n, growCommands[n], growStep{data: c2sBytes(t, s, n, v)})
			if a == nil {
				t.Errorf("%s(%d): no answer", n, v)
				continue
			}
			var l []string
			for _, x := range a.packets {
				m := s.spec.Decode(gsproto.S2C, x.data)
				l = append(l, fmt.Sprintf("%s%v", m.Name, m.Fields))
			}
			t.Logf("%s(%d): %d, %.300v", n, v, a.result, fmt.Sprint(l))
		}
	}
}

// giveAll gives the items the records name (any field that is an item id).
func (g *growBench) giveAll(l ...*gamedata.Record) {
	seen := map[int32]bool{}
	for _, r := range l {
		for o := 4; r != nil && o+4 <= len(r.Raw); o += 4 {
			id := i32of(r, o)
			if tm := g.s.tmpl(id); id > 100 && !seen[id] && tm != nil {
				seen[id] = true
				g.give(id, min(999, 2*int32(tm.pile)))
			}
		}
	}
}

func (g *growBench) loc(tid int32) int {
	switch g.s.tmpl(tid).dt {
	case 51, 60, 76, 129, 150:
		return invEquipBack
	case 75, 156:
		return invServant
	}
	return invNormal
}

// quiet runs a command without a log line.
func (g *growBench) quiet(name string, args ...any) string {
	d := c2sBytes(g.t, g.s, name, 0)[:2]
	for _, a := range args {
		d, _ = binary.Append(d, binary.LittleEndian, a)
	}
	g.seen()
	g.s.handleGrowCmd(g.p, name, d)
	return fmt.Sprintf("%s%v %d: %.300v", name, args, g.fight(), g.seen())
}

func (g *growBench) conf(typ string, id int32) *gamedata.Record {
	r, _ := g.s.elements().GetByName(typ, uint32(id))
	return r
}

func (g *growBench) clear() {
	b := g.s.bagOf(g.p)
	b.mu.Lock()
	for _, l := range []int{invNormal, invEquipBack, invServant} {
		for i := range b.inv[l].slots {
			b.inv[l].slots[i] = nil
		}
	}
	b.mu.Unlock()
}

// more: the systems all leaves out.
func (g *growBench) more(check func(what string)) {
	t := g.t
	step := func(what string, f func()) {
		t.Helper()
		g.clear()
		was := g.fight()
		f()
		t.Logf("== %s: fight %d -> %d", what, was, g.fight())
		check(what)
	}
	step("growth", func() {
		for _, r := range g.each("GENERAL_GROWTH_LIB_CONFIG") {
			g.clear()
			g.giveAll(r)
			for o := 4; o+4 <= len(r.Raw) && o < 400; o += 4 {
				if p := g.conf("GENERAL_GROWTH_PACK_CONFIG", i32of(r, o)); p != nil {
					g.giveAll(p)
					for op := int8(0); op < 4; op++ {
						g.cmd("general_growth_op", op, int32(r.ID), i32of(r, o))
					}
					break
				}
			}
		}
	})
	step("mount equipment", func() {
		id := g.topMount()
		g.clear()
		for _, r := range g.each("MOUNT_EQUIP_ESSENCE") {
			if i32of(r, 60) > 0 {
				continue
			}
			g.clear()
			i := g.give(int32(r.ID), 1)
			was := g.fight()
			for slot := int32(0); slot < 5 && g.fight() == was; slot++ {
				g.cmd("mount_equip_op", id, uint8(g.loc(int32(r.ID))), uint16(i), slot)
			}
			if g.fight() != was {
				g.giveAll(g.each("MOUNT_EQUIP_UPGRADE_CONFIG")...)
				g.giveAll(g.each("MOUNT_EQUIP_SLOT_UPGRADE_CONFIG")...)
				for slot := range int32(2) {
					g.cmd("mount_equip_upgrade", id, slot)
					g.cmd("mount_equip_slot_cultivate", id, slot)
				}
				i := g.give(int32(r.ID), 1)
				g.cmd("mount_equip_empower", uint8(g.loc(int32(r.ID))), int32(1), int32(i))
				g.cmd("mount_unload_equip", id, int32(0))
				break
			}
		}
	})
	step("servant levels", func() {
		var food []int32
		cc := g.each("SERVANT_COMMON_CONFIG")[0]
		for o := 4; o+4 <= len(cc.Raw); o += 4 {
			if id := i32of(cc, o); id > 100 && g.s.tmpl(id) != nil {
				food = append(food, id)
			}
		}
		t.Log("food", food)
		aw := g.each("AWAKE_LUCKY_CONFIG")[0]
		t.Log("awake", aw.ID)
		for k := range 5 {
			id := i32of(aw, 12+12*k)
			c := g.conf("SERVANT_CONFIG", id)
			if c == nil {
				continue
			}
			t.Logf("servant %d level %d star %d", id, i32of(aw, 16+12*k), i32of(aw, 20+12*k))
			g.clear()
			g.giveAll(cc)
			g.give(i32of(c, 24), 5000)
			for range 10 {
				g.quiet("player_upgrade_servant", id)
			}
			for range 4 {
				for _, f := range food {
					g.quiet("player_feed_servant", id, f, int16(20))
				}
			}
			if k == 0 {
				g.cmd("player_summon_servant", uint8(1), id, uint8(0))
			}
		}
		g.clear()
		g.giveAll(aw)
		g.cmd("awake_lucky", int32(aw.ID))
		g.cmd("awake_star", int32(aw.ID))
		g.cmd("awake_advance", int32(aw.ID))
		sv := i32of(aw, 12)
		for _, r := range g.each("SERVANT_EQUIP_ESSENCE") {
			if i32of(r, 60) > 0 {
				continue
			}
			g.clear()
			g.giveAll(g.conf("SERVANT_EQUIP_UPGRADE_CONFIG", i32of(r, 48)))
			i := g.give(int32(r.ID), 1)
			was := g.fight()
			slot := i32of(r, 8)
			g.cmd("servant_equip_op", int32(2), sv, slot, uint16(i), int32(0), int32(0))
			g.cmd("servant_equip_op", int32(1), sv, slot, uint16(0), int32(0), int32(0))
			if g.fight() == was {
				t.Error("servant equipment: the fight value stays")
			}
			g.cmd("servant_equip_op", int32(3), sv, slot, uint16(0), int32(0), int32(0))
			break
		}
	})
	step("soul lattice", func() {
		l := g.each("SOUL_LATTICE_CONFIG")[0]
		h := g.conf("HORCRUX_CONFIG", i32of(l, 8))
		id := int32(h.ID)
		need := []*gamedata.Record{h, l}
		for o := 172; o < 332; o += 8 {
			need = append(need, g.conf("HORCRUX_STAGE_CONFIG", i32of(h, o)))
		}
		last := ""
		for i := range 3000 {
			if i%40 == 0 {
				g.clear()
				g.giveAll(need...)
			}
			if i == 0 {
				g.cmd("horcrux_unlock", id)
			}
			a := g.quiet("horcrux_train", id)
			b := g.quiet("horcrux_upgrade", id)
			if i%300 == 0 {
				t.Log(i, a, b)
			}
			if strings.Contains(a, "error_message") && b == last {
				t.Log(i, a, b)
				break
			}
			last = b
		}
		g.clear()
		g.giveAll(l)
		for node := int32(1); node < 4; node++ {
			g.cmd("soul_lattice_unlock", id, node)
		}
		g.cmd("soul_lattice_upgrade", id, int32(1))
		g.cmd("soul_lattice_baptize", id, int32(1), int32(0), int32(0), int32(0), int32(0))
	})
	step("runes", func() {
		g.cmd("switch_branch", uint8(2))
		g.cmd("switch_branch", uint8(1))
		g.cmd("activate_rune_skill", uint8(1), uint8(0), uint16(1))
	})
	step("clothes", func() {
		for _, r := range g.each("EQUIP_APPEARANCE_CONFIG") {
			if g.s.tmpl(i32of(r, 0x34)) == nil || i32of(r, 0x40) <= 0 {
				continue
			}
			g.clear()
			g.give(i32of(r, 0x34), i32of(r, 0x40))
			g.cmd("player_unlock_skin", uint16(r.ID), uint8(2), uint8(2))
			g.cmd("player_switch_skin", uint16(r.ID))
			if g.s.detailOf(g.p).SkinId != uint16(r.ID) {
				t.Errorf("skin %d, want %d", g.s.detailOf(g.p).SkinId, r.ID)
			}
			break
		}
	})
	step("skins", func() {
		for _, r := range g.each("CHAT_SKIN_CONFIG")[:2] {
			g.giveAll(r)
			g.cmd("chat_skin_use_item", int32(r.ID))
			g.cmd("use_chat_skin", int32(r.ID))
		}
		for l := uint8(1); l < 3; l++ {
			g.cmd("player_unlock_effect_lvl", l)
			g.cmd("player_switch_effect_lvl", l)
		}
	})
}

type growBench struct {
	t   *testing.T
	s   *Server
	p   *Player
	got *[]string
	mu  *sync.Mutex // guards got, nil: nobody else writes it
}

// seen takes what the client got since the last call.
func (g *growBench) seen() string {
	if g.mu != nil {
		g.mu.Lock()
		defer g.mu.Unlock()
	}
	l := fmt.Sprint(*g.got)
	*g.got = nil
	return l
}

// give puts items into the bag their template belongs to.
func (g *growBench) give(tid int32, n int32) int {
	g.t.Helper()
	b := g.s.bagOf(g.p)
	b.mu.Lock()
	defer b.mu.Unlock()
	tm := g.s.tmpl(tid)
	if tm == nil {
		g.t.Fatalf("no item %d", tid)
	}
	loc := invNormal
	switch tm.dt { // helper::getlocation
	case 51, 60, 76, 129, 150:
		loc = invEquipBack
	case 75, 156:
		loc = invServant
	}
	idx := -1
	for ; n > 0; n -= int32(tm.pile) {
		it := g.s.makeItem(&uproto.RoleItem{Id: tid, TotalCount: min(n, int32(tm.pile)), MaxCount: int32(tm.pile), Proctype: procNeedInit, Guid: int64(tid)<<8 + int64(n)})
		for i, x := range b.inv[loc].slots {
			if x == nil {
				b.inv[loc].slots[i] = it
				if idx < 0 {
					idx = i
				}
				break
			}
		}
	}
	return idx
}

func (g *growBench) cmd(name string, args ...any) string {
	g.t.Helper()
	d := c2sBytes(g.t, g.s, name, 0)[:2]
	for _, a := range args {
		d, _ = binary.Append(d, binary.LittleEndian, a)
	}
	g.seen()
	was := g.s.detailOf(g.p).FightValue
	if !g.s.handleGrowCmd(g.p, name, d) {
		g.t.Fatalf("%s not handled", name)
	}
	r := fmt.Sprintf("fight %d -> %d: %.600v", was, g.s.detailOf(g.p).FightValue, g.seen())
	g.t.Logf("%s%v: %s", name, args, r)
	return r
}

func (g *growBench) rec(typ string, ok func(r *gamedata.Record) bool) *gamedata.Record {
	g.t.Helper()
	e := g.s.elements()
	var f *gamedata.Record
	_ = e.Each(e.Schema.DataType(typ), func(r *gamedata.Record) bool {
		if ok(r) {
			f = r
			return false
		}
		return true
	})
	if f == nil {
		g.t.Fatalf("no %s for the test", typ)
	}
	return f
}

func i32of(r *gamedata.Record, off int) int32 { return int32(le32(r.Raw, off)) }

// weapon gives the player one that every equipment system takes.
func (g *growBench) weapon() int32 {
	b := g.s.bagOf(g.p)
	for _, r := range g.each("EQUIPMENT_ESSENCE") {
		if i32of(r, 12) != 1 || i32of(r, 56) > int32(g.p.Level) || i32of(r, 152) == 0 || i32of(r, 160) == 0 || i32of(r, 216) == 0 || i32of(r, 200) == 0 || i32of(r, 204) == 0 || i32of(r, 220) == 0 {
			continue
		}
		was := g.fight()
		b.mu.Lock()
		b.inv[invEquipment].slots[0] = g.s.makeItem(&uproto.RoleItem{Id: int32(r.ID), TotalCount: 1, MaxCount: 1, Proctype: procNeedInit, Guid: 1})
		b.mu.Unlock()
		a := g.s.growRun(g.p, "weapon", growEntry|growProps)
		if a != nil && g.fight() > was {
			g.s.growAfter(g.p, g.s.growOf(g.p), a)
			return int32(r.ID)
		}
		b.mu.Lock()
		b.inv[invEquipment].slots[0] = nil
		b.mu.Unlock()
	}
	g.t.Fatal("no weapon")
	return 0
}

// each returns the records of a type.
func (g *growBench) each(typ string) (l []*gamedata.Record) {
	e := g.s.elements()
	_ = e.Each(e.Schema.DataType(typ), func(r *gamedata.Record) bool { l = append(l, r); return true })
	return l
}

func (g *growBench) fight() uint32 { return g.s.detailOf(g.p).FightValue }

// all uses every progression system with real items, one after the other;
// check is called after each.
func (g *growBench) all(check func(what string)) {
	t, s := g.t, g.s
	clear := func() {
		b := s.bagOf(g.p)
		b.mu.Lock()
		for _, l := range []int{invNormal, invEquipBack, invServant} {
			for i := range b.inv[l].slots {
				b.inv[l].slots[i] = nil
			}
		}
		b.mu.Unlock()
	}
	step := func(what string, f func()) {
		t.Helper()
		clear()
		was := g.fight()
		f()
		if g.fight() == was {
			t.Errorf("%s: the fight value stays %d", what, was)
		}
		check(what)
	}
	weapon := g.weapon()
	eq, _ := s.elements().GetByName("EQUIPMENT_ESSENCE", uint32(weapon))
	t.Logf("weapon %d: %d gem slots, soul stars %d, upgrade %d, casting %d, advance %d", weapon, i32of(eq, 152), i32of(eq, 216), i32of(eq, 200), i32of(eq, 204), i32of(eq, 220))
	check("weapon")
	step("mount", func() {
		for _, r := range g.each("MOUNT_CONFIG") {
			if i32of(r, 48) <= 0 || i32of(r, 68) != 0 || i32of(r, 104) != 0 || i32of(r, 108) != 0 || i32of(r, 124) != 0 || i32of(r, 148) <= 0 || s.tmpl(i32of(r, 48)) == nil {
				continue
			}
			g.give(i32of(r, 48), 100)
			g.cmd("mount_unlock", int32(r.ID))
			g.cmd("mount_train", int32(r.ID))
			g.cmd("mount_train", int32(r.ID))
			return
		}
	})
	step("wing", func() {
		for _, r := range g.each("WING_CONFIG") {
			if i32of(r, 20) != 0 || i32of(r, 12) != 0 || i32of(r, 28) != 0 || i32of(r, 60) != 0 {
				continue
			}
			st, _ := s.elements().GetByName("WING_STAGE_CONFIG", uint32(i32of(r, 40)))
			for o := 8; st != nil && o < 60; o += 4 {
				if tm := s.tmpl(i32of(st, o)); tm != nil && i32of(st, o) > 100 {
					g.give(i32of(st, o), 100)
				}
			}
			was := g.fight()
			g.cmd("wing_unlock", int32(r.ID))
			g.cmd("wing_train", int32(r.ID), int8(0))
			g.cmd("player_wing", int32(r.ID), int8(1))
			if g.fight() != was {
				return
			}
			clear()
		}
	})
	step("servant", func() {
		for _, r := range g.each("SERVANT_CONFIG") {
			if i32of(r, 20) > 80 || s.tmpl(i32of(r, 24)) == nil {
				continue
			}
			was := g.fight()
			g.give(i32of(r, 24), 900)
			g.cmd("player_upgrade_servant", int32(r.ID))
			g.cmd("player_upgrade_servant", int32(r.ID))
			g.cmd("player_feed_servant", int32(r.ID), i32of(r, 24), int16(5))
			g.cmd("player_unlock_summon_location")
			g.cmd("player_summon_servant", uint8(1), int32(r.ID), uint8(0))
			if g.fight() != was {
				return
			}
			clear()
		}
	})
	step("horcrux", func() {
		for _, r := range g.each("HORCRUX_CONFIG") {
			if i32of(r, 132) != 0 || i32of(r, 136) != 0 || s.tmpl(i32of(r, 112)) == nil {
				continue
			}
			g.give(i32of(r, 112), i32of(r, 116))
			g.cmd("horcrux_unlock", int32(r.ID))
			st, _ := s.elements().GetByName("HORCRUX_STAGE_CONFIG", uint32(i32of(r, 172)))
			g.give(i32of(st, 12), 200)
			g.cmd("horcrux_train", int32(r.ID))
			g.cmd("player_horcrux", int32(r.ID), int8(1))
			break
		}
	})
	if weapon != 0 {
		step("equip soul", func() {
			for _, r := range g.each("EQUIPSOUL_ESSENCE") {
				if i32of(r, 8)&1 == 0 {
					continue
				}
				i := g.give(int32(r.ID), 1)
				was := g.fight()
				g.cmd("equipsoul_inlay", uint8(3), uint16(0), uint16(i), int32(r.ID))
				if g.fight() != was {
					break
				}
				clear()
			}
		})
		step("gem", func() {
			for _, r := range g.each("GEM_ESSENCE") {
				if i32of(r, 8)&1 == 0 || i32of(r, 16) != 1 {
					continue
				}
				i := g.give(int32(r.ID), 1)
				was := g.fight()
				for slot := int8(0); slot < int8(i32of(eq, 152)) && g.fight() == was; slot++ {
					g.cmd("gem_inlay", uint8(3), uint16(0), uint16(i), slot)
				}
				if g.fight() != was {
					break
				}
				clear()
			}
		})
	}
	step("equipment", func() {
		conf := func(typ string, id int32) *gamedata.Record {
			r, err := s.elements().GetByName(typ, uint32(id))
			if err != nil {
				t.Fatal(typ, id, err)
			}
			return r
		}
		up, cast := conf("UPGRADE_EQUIP_CONFIG", i32of(eq, 200)), conf("CASTING_EQUIP_CONFIG", i32of(eq, 204))
		for o := 8; o < 200; o += 8 {
			if s.tmpl(i32of(up, o)) != nil {
				g.give(i32of(up, o), i32of(up, o+4)*2)
			}
		}
		for o := 8; o < 32; o += 8 {
			if s.tmpl(i32of(cast, o)) != nil {
				g.give(i32of(cast, o), i32of(cast, o+4)*3)
			}
		}
		g.cmd("upgrade_equip", uint8(3), uint16(0), weapon)
		g.cmd("casting_equip", uint8(3), uint16(0), weapon, uint8(0))
		g.cmd("confirm_casting_equip", uint8(3), uint16(0), weapon, uint8(1))
		clear()
		for _, id := range []int32{i32of(eq, 208)} {
			if s.tmpl(id) != nil {
				g.give(id, 900)
			}
		}
		g.cmd("equip_train", uint8(3), uint16(0), weapon)
		g.cmd("equip_advance", uint8(3), uint16(0), weapon)
	})
	step("military rank", func() {
		g.cmd("military_rank_upgrade")
		g.cmd("military_rank_unlock_medal", int32(0), int32(0))
	})
	step("medal", func() {
		for _, r := range g.each("MEDAL_ESSENCE") {
			i := g.give(int32(r.ID), 1)
			was := g.fight()
			g.cmd("inlay_medal", int32(i), int32(0), int32(0))
			if g.fight() != was {
				return
			}
			clear()
		}
	})
	step("title", func() {
		for _, r := range g.each("TITLE_PROP_CONFIG") {
			if i32of(r, 16) == 0 || i32of(r, 12) != 0 {
				continue
			}
			was := g.fight()
			g.s.growRun(g.p, "title", 0, growCallStep("_ZN13TaskInterface12GiveOneTitleEi", int64(i32of(r, 8)), 0, 0))
			g.cmd("select_title", int8(0), i32of(r, 8))
			if g.fight() != was {
				return
			}
		}
	})
	step("blood perfusion", func() {
		c := g.each("BLOOD_PERFUSION_CONFIG")[0]
		for o := 32; o < 136; o += 52 { // the first branch's items
			g.give(i32of(c, o), i32of(c, o+48)*3)
		}
		for i := 0; i < 2; i++ {
			g.cmd("blood_perfusion_op", int32(2), int32(0)) // fuse, then perfuse
			g.cmd("blood_perfusion_op", int32(3), int32(0))
		}
	})
}

func TestGrowSystems(t *testing.T) {
	s, got := growServer(t)
	p := growPlayer(s, 1003, 150)
	g := &growBench{t, s, p, got, nil}
	s.bags.out = func(p *Player, pkt []byte) {
		m := s.spec.Decode(gsproto.S2C, pkt)
		*got = append(*got, fmt.Sprintf("%s%.150v", m.Name, fmt.Sprint(m.Fields)))
	}
	p.info.Detail.ReputationData = make([]byte, 264)
	binary.LittleEndian.PutUint32(p.info.Detail.ReputationData[49*4:], 1<<30) // exploit for the military ranks
	s.growEnter(p)
	b := s.bagOf(p)
	b.mu.Lock()
	b.money = 1 << 30
	b.mu.Unlock()
	g.all(func(string) {})
}

// startSkillhost runs the real skillhost for s, like TestEquipSkillhost.
func growSkillServer(t *testing.T, taps ...func(*Server, *growPkts, skillEvent)) (*Server, *growPkts) {
	bin, gs := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN")
	gh, conf, data := os.Getenv("GOGS_GROWTHHOST"), os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || gh == "" || conf == "" || data == "" {
		t.Skip("GOGS_SKILLHOST / GOGS_GROWTHHOST / GOGS_GS_BIN / GOGS_GS_CONF / GOGS_GS_DATA not set")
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
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost, cfg.GrowthHost = conf, data, os.Getenv("GOGS_GS_EXT"), addr, gh
	s := New(cfg)
	k := &growPkts{last: map[string][]byte{}, n: map[string]int{}}
	s.bags.out = func(p *Player, pkt []byte) {
		m := s.spec.Decode(gsproto.S2C, pkt)
		k.mu.Lock()
		k.last[m.Name] = append([]byte(nil), pkt...)
		k.n[m.Name]++
		if k.trace {
			k.log = append(k.log, fmt.Sprintf("%s%.150v", m.Name, fmt.Sprint(m.Fields)))
		}
		k.mu.Unlock()
	}
	for _, tap := range taps {
		next := s.combat.link.onEv
		s.combat.link.onEv = func(e skillEvent) {
			tap(s, k, e)
			next(e)
		}
	}
	time.Sleep(2 * time.Second) // skillhost loads the gs data
	s.combat.start()
	t.Cleanup(func() { s.combat.close(); s.growth.close(); _ = cmd.Process.Kill(); _ = cmd.Wait() })
	waitFor(t, "skillhost link", s.combat.link.up)
	time.Sleep(200 * time.Millisecond)
	return s, k
}

type growPkts struct {
	mu    sync.Mutex
	last  map[string][]byte
	n     map[string]int
	trace bool
	log   []string
}

func (k *growPkts) get(name string) []byte {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.last[name]
}

// sameProps compares self_get_ext_property of skillhost with the one gs makes
// for the same role in growthhost.
func (k *growPkts) sameProps(t *testing.T, s *Server, p *Player, when string) {
	t.Helper()
	time.Sleep(700 * time.Millisecond)
	a := s.growRun(p, "props", 0, growStep{data: []byte{33, 0}})
	var want []byte
	for _, x := range a.packets {
		if binary.LittleEndian.Uint16(x.data) == s2cSelfExtProp {
			want = x.data
		}
	}
	have := k.get("self_get_ext_property")
	w, h := s.spec.Decode(gsproto.S2C, want).Fields, s.spec.Decode(gsproto.S2C, have).Fields
	bad := 0
	for i := range w {
		if w[i].K != "diffTip" && fmt.Sprint(w[i].V) != fmt.Sprint(h[i].V) {
			t.Errorf("%s: %s: gs %v, skillhost %v", when, w[i].K, w[i].V, h[i].V)
			bad++
		}
	}
	hp, _ := h.Int("maxHp")
	t.Logf("%s: %d differences, max hp %d, fight value %d", when, bad, hp, s.detailOf(p).FightValue)
	if bad > 0 {
		t.Logf("properties: %v", s.growOf(p).extra)
	}
}

func TestGrowSkillhost(t *testing.T) {
	s, k := growSkillServer(t)
	p := growPlayer(s, 1004, 150)
	p.info.Detail.ReputationData = make([]byte, 264)
	binary.LittleEndian.PutUint32(p.info.Detail.ReputationData[49*4:], 1<<30)
	g := &growBench{t, s, p, &k.log, &k.mu}
	s.world.markReady(p)
	s.growEnter(p)
	s.combatEnter(p)
	b := s.bagOf(p)
	b.mu.Lock()
	b.money = 1 << 30
	b.mu.Unlock()
	k.sameProps(t, s, p, "enter")
	k.mu.Lock()
	k.trace = true
	k.mu.Unlock()
	g.all(func(what string) { k.sameProps(t, s, p, what) })
}

func (g *growBench) bag() string {
	b := g.s.bagOf(g.p)
	b.mu.Lock()
	defer b.mu.Unlock()
	r := ""
	for l := range b.inv {
		if b.inv[l] == nil {
			continue
		}
		for i, x := range b.inv[l].slots {
			if x != nil {
				r += fmt.Sprintf(" %d/%d: %d x%d", l, i, x.tid, x.count)
			}
		}
	}
	return r
}

// TestGrowVitality: instances cost vitality, without it the player stays out;
// it comes back with time.
func TestGrowVitality(t *testing.T) {
	s, _ := growServer(t)
	var tm *instTempl
	for id := int32(1); id < 20000 && tm == nil; id++ {
		if x := s.instTemplOf(id); x != nil && x.vital > 0 && x.itemNeed == 0 && x.premise[0][0] == 0 && x.maxLvl >= 60 && x.typ != instTypeTower && len(x.open) == 0 && x.minLvl <= 60 {
			tm = x
		}
	}
	if tm == nil {
		t.Fatal("no instance that costs vitality")
	}
	p := growPlayer(s, 1010, 60)
	s.world.markReady(p)
	n := map[string]int{}
	s.bags.out = func(p *Player, pkt []byte) { n[s.spec.Decode(gsproto.S2C, pkt).Name]++ }
	s.growEnter(p)
	full, ok := s.vitalOf(p)
	if !ok || full < tm.vital {
		t.Fatalf("vitality %d %v", full, ok)
	}
	if e := s.instFirstEnter(p, &instWorld{t: tm}); e != 0 {
		t.Fatalf("enter: %#x", e)
	}
	if v, _ := s.vitalOf(p); v != full-tm.vital || n["vital_info"] == 0 {
		t.Fatalf("instance %d costs %d: vitality %d -> %d, packets %v", tm.id, tm.vital, full, v, n)
	}
	for v, _ := s.vitalOf(p); v >= tm.vital; v, _ = s.vitalOf(p) {
		s.vitalSpend(p, tm.vital)
	}
	if s.vitalEnough(p, tm.vital) || s.instCheck(p, tm, false) != errInstVital {
		t.Fatalf("the player may enter without vitality: %#x", s.instCheck(p, tm, false))
	}
	r := s.growOf(p)
	r.mu.Lock()
	t.Logf("%x", r.detail.VitalData)
	for o := 8; o+4 <= len(r.detail.VitalData); o += 4 { // the time of the last point
		if d := time.Now().Unix() - int64(le32(r.detail.VitalData, o)); d >= 0 && d < 3600 {
			binary.LittleEndian.PutUint32(r.detail.VitalData[o:], uint32(time.Now().Unix()-36000))
		}
	}
	r.mu.Unlock()
	if !s.vitalEnough(p, tm.vital) {
		v, _ := s.vitalOf(p)
		t.Fatalf("vitality after 10 hours: %d", v)
	}
	v, _ := s.vitalOf(p)
	s.bagOf(p).cash = 100000
	s.handleGrowCmd(p, "pay_add_vital", []byte{48, 0, 0})
	w, _ := s.vitalOf(p)
	t.Logf("instance %d costs %d; vitality %d at the start, %d after 10 hours, %d after buying, packets %v", tm.id, tm.vital, full, v, w, n)
	if w <= v {
		t.Fatal("buying gives nothing")
	}
}

func TestGrowMore(t *testing.T) {
	s, got := growServer(t)
	p := growPlayer(s, 1005, 150)
	p.info.Bag.NormalCapacity, p.info.Bag.EquipCapacity, p.info.Bag.ServantCapacity = 200, 200, 200
	g := &growBench{t, s, p, got, nil}
	s.bags.out = func(p *Player, pkt []byte) {
		m := s.spec.Decode(gsproto.S2C, pkt)
		if !strings.HasPrefix(m.Name, "item") && !strings.HasPrefix(m.Name, "inv") {
			*got = append(*got, fmt.Sprintf("%s%.150v", m.Name, fmt.Sprint(m.Fields)))
		}
	}
	p.info.Detail.ReputationData = make([]byte, 264)
	for i := range 66 {
		binary.LittleEndian.PutUint32(p.info.Detail.ReputationData[i*4:], 1<<30)
	}
	s.growEnter(p)
	b := s.bagOf(p)
	b.mu.Lock()
	b.money = 1 << 30
	b.mu.Unlock()
	g.weapon()
	g.more(func(string) {})
}

// TestGrowSkillhostMore: TestGrowSkillhost for the systems of more.
func TestGrowSkillhostMore(t *testing.T) {
	s, k := growSkillServer(t)
	p := growPlayer(s, 1007, 150)
	p.info.Bag.NormalCapacity, p.info.Bag.EquipCapacity, p.info.Bag.ServantCapacity = 200, 200, 200
	g := &growBench{t, s, p, &k.log, &k.mu}
	s.world.markReady(p)
	s.growEnter(p)
	s.combatEnter(p)
	b := s.bagOf(p)
	b.mu.Lock()
	b.money = 1 << 30
	b.mu.Unlock()
	g.weapon()
	k.sameProps(t, s, p, "weapon")
	k.mu.Lock()
	k.trace = true
	k.mu.Unlock()
	g.more(func(what string) { k.sameProps(t, s, p, what) })
}

// TestGrowAwards: the activity awards (levels, logins, crystals spent, the
// scratch lottery) and the instances done at once.
func TestGrowAwards(t *testing.T) {
	s, got := growServer(t)
	p := growPlayer(s, 1007, 90)
	g := &growBench{t, s, p, got, nil}
	s.bags.out = func(p *Player, pkt []byte) {
		m := s.spec.Decode(gsproto.S2C, pkt)
		*got = append(*got, fmt.Sprintf("%s%.150v", m.Name, fmt.Sprint(m.Fields)))
	}
	items := func() (n int) {
		b := s.bagOf(p)
		b.mu.Lock()
		defer b.mu.Unlock()
		for l := range b.inv {
			for _, it := range b.inv[l].slots {
				if it != nil {
					n += int(it.count)
				}
			}
		}
		return n
	}
	s.growEnter(p)
	refused := func(what string, id, mask int32) {
		t.Helper()
		n := items()
		g.cmd("accept_activity_award", id, mask)
		if items() != n {
			t.Errorf("%s: items %d -> %d, want a refusal", what, n, items())
		}
	}
	taken := func(what string, id, mask int32) {
		t.Helper()
		b := s.bagOf(p)
		n, m := items(), b.money+int64(b.bindCash)
		g.cmd("accept_activity_award", id, mask)
		if items() == n && b.money+int64(b.bindCash) == m {
			t.Errorf("%s: nothing came", what)
		}
		refused(what+" twice", id, mask)
	}
	taken("level 10", 3, 1)
	taken("first login", 3121, 1)
	refused("second login", 3121, 2)
	refused("600 crystals before", 3123, 1)
	if !s.useCash(p, 700, cashReason{typ: cashTask}) {
		t.Fatal("no crystals")
	}
	time.Sleep(500 * time.Millisecond)
	taken("600 crystals", 3123, 1)
	s.onPayActivity(&uproto.PayActivityNotify{Roleid: p.RoleID, ActivityTid: 14, RecordTime: int32(time.Now().Unix())})
	t.Log(*got)
	*got = nil
	g.cmd("pay_activity_award", int32(3120), int32(23))

	// an altar: takes its item, the quests give the award
	g.clear()
	for _, r := range g.each("SACRIFICE_CONFIG") {
		if s.bagOf(p).inv[invNormal].used() < 55 {
			g.give(i32of(r, 8), i32of(r, 12))
		}
	}
	if a := s.growRun(p, "sacrifice", 0, growStep{data: binary.LittleEndian.AppendUint32([]byte{86, 0}, 1)}); a == nil || len(a.tasks) == 0 {
		t.Errorf("sacrifice: %+v", a)
	} else {
		t.Logf("sacrifice: %v", a.tasks)
	}

	// an instance done at once
	g.clear()
	g.give(i32of(g.each("SPECIAL_ID_CONFIG")[0], 364), 50) // instance_wipeout_tid
	done := 0
	for _, r := range g.each("COPY_WIPEOUT_CONFIG") {
		inst := i32of(r, 8)
		gr := s.instSt().gradesOf(p)
		gr.m[inst], gr.mod = 5, true
		was, vital := items(), s.detailOf(p).VitalData
		g.cmd("instance_wipeout", int32(r.ID), uint8(1))
		if n := s.instLimitOf(p).get(inst); n > 0 && items() != was {
			t.Logf("instance %d: items %d -> %d, vitality %d -> %d, visits %d", inst, was, items(), le32(vital, 4), le32(s.detailOf(p).VitalData, 4), n)
			if done++; done == 2 {
				return
			}
		}
	}
	t.Errorf("%d instances done at once, want 2", done)
}

// TestGrowCompensate: exp for the time away, once for each time.
func TestGrowCompensate(t *testing.T) {
	s, got := growServer(t)
	p := growPlayer(s, 1008, 60)
	g := &growBench{t, s, p, got, nil}
	s.bags.out = func(p *Player, pkt []byte) {
		m := s.spec.Decode(gsproto.S2C, pkt)
		*got = append(*got, fmt.Sprintf("%s%.250v", m.Name, fmt.Sprint(m.Fields)))
	}
	d := &p.info.Detail
	d.UpdateTime = int32(time.Now().Unix() - 3*86400)
	d.ReputationData = make([]byte, 264)
	binary.LittleEndian.PutUint32(d.ReputationData[52*4:], 5000) // effort
	s.growEnter(p)
	left := func() uint64 { return binary.LittleEndian.Uint64(s.detailOf(p).CompensateExpData[9:]) }
	if left() == 0 {
		t.Fatal("no exp for three days away")
	}
	was := left()
	*got = nil
	s.growAllData(p)
	for _, l := range *got {
		if strings.HasPrefix(l, "compensate_exp_info") {
			t.Log(l)
		}
		if strings.HasPrefix(l, "self_inventory") { // the bags come from invAllData, and the client cannot read the short form (75)
			t.Errorf("a bag from growthhost: %.80s", l)
		}
	}
	s.growExpGain(p, 500)
	s.growCall(p, "heartbeat", growStep{})
	if n := binary.LittleEndian.Uint64(s.detailOf(p).CompensateExpData[1:]); n != 500 {
		t.Errorf("today's exp %d, want 500", n)
	}
	if left() != was {
		t.Errorf("exp for the time away %d -> %d", was, left())
	}
	g.cmd("gain_compensate_exp", uint8(2)) // for crystals
	if left() != 0 {
		t.Errorf("%d left after taking it", left())
	}
	if l := g.quiet("gain_compensate_exp", uint8(2)); !strings.HasSuffix(l, ": []") {
		t.Errorf("taken twice: %s", l)
	}
}

// TestGrowRest: the steps that need a long way before them: the training of
// equipment up to the next advance, the effect level by the sum of
// enhancements and gems, the mount crests by the thousand and their upgrade.
func TestGrowRest(t *testing.T) {
	s, got := growServer(t)
	p := growPlayer(s, 1041, 150)
	p.info.Bag.NormalCapacity, p.info.Bag.EquipCapacity, p.info.Bag.ServantCapacity = 200, 200, 200
	g := &growBench{t, s, p, got, nil}
	s.bags.out = func(p *Player, pkt []byte) {
		m := s.spec.Decode(gsproto.S2C, pkt)
		if !strings.HasPrefix(m.Name, "self_item") {
			*got = append(*got, fmt.Sprintf("%s%.150v", m.Name, fmt.Sprint(m.Fields)))
		}
	}
	s.growEnter(p)
	b := s.bagOf(p)
	b.mu.Lock()
	b.money = 1 << 40
	b.mu.Unlock()
	weapon := g.weapon()

	was, done := g.fight(), false
	for i := 0; i < 400 && !done; i++ {
		if i%50 == 0 {
			g.clear()
			g.giveAll(g.each("EQUIP_TRAIN_CONFIG")...)
		}
		if a := g.quiet("equip_train", uint8(3), uint16(0), weapon); i < 3 || i > 395 {
			t.Log(a)
		} else if !strings.Contains(a, "error_message") {
			continue
		}
		a := g.quiet("equip_advance", uint8(3), uint16(0), weapon)
		if done = !strings.Contains(a, "error_message"); done || i < 3 {
			t.Log(i, a)
		}
	}
	if !done || g.fight() <= was {
		t.Errorf("equipment not advanced, fight %d -> %d", was, g.fight())
	}

	// the crests: 2000 at once (crest2000 of gsext), then the crest on the mount goes up
	id := g.topMount()
	crest := g.rec("MOUNT_EQUIP_ESSENCE", func(r *gamedata.Record) bool {
		return i32of(r, 12) == 1 && i32of(r, 56) > 0 && i32of(r, 60) == 0 && i32of(r, 24) <= int32(p.Level)
	})
	g.clear()
	i := g.give(int32(crest.ID), 1)
	g.cmd("mount_equip_op", id, uint8(g.loc(int32(crest.ID))), uint16(i), int32(0))
	i = g.give(int32(crest.ID), 2100)
	l := make([]uint16, 2000)
	for k := range l {
		l[k] = uint16(i)
	}
	g.cmd("mount_equip_empower", uint8(g.loc(int32(crest.ID))), int32(len(l)), l)
	was = g.fight()
	g.cmd("mount_equip_upgrade", id, int32(0))
	if g.fight() <= was {
		t.Errorf("crest not upgraded, fight %d -> %d", was, g.fight())
	}
}

// topMount: a mount at the top stage, every slot for equipment is open.
func (g *growBench) topMount() int32 {
	var mount *gamedata.Record
	for _, r := range g.each("MOUNT_CONFIG") {
		if i32of(r, 48) > 0 && i32of(r, 68) == 0 && i32of(r, 104) == 0 && i32of(r, 108) == 0 && i32of(r, 124) == 0 && i32of(r, 148) > 0 && g.s.tmpl(i32of(r, 48)) != nil {
			mount = r
			break
		}
	}
	id := int32(mount.ID)
	need := []*gamedata.Record{mount}
	for o := 148; o < 308; o += 8 {
		need = append(need, g.conf("MOUNT_STAGE_CONFIG", i32of(mount, o)))
	}
	for i := range 4000 {
		if i%40 == 0 {
			g.clear()
			g.giveAll(need...)
		}
		if i == 0 {
			g.quiet("mount_unlock", id)
		}
		if a := g.quiet("mount_train", id) + g.quiet("mount_upgrade", id); strings.Count(a, "error_message") == 2 && strings.Contains(a, "message 115") {
			break // the top stage with every star
		}
	}
	return id
}

func TestGrowBaseClearsVIPAndReputation(t *testing.T) {
	d := uproto.RoleDetail{
		VipData:           []byte{1, 2, 3},
		ReputationData:    []byte{4, 5, 6},
		IncReputationData: []byte{7, 8, 9},
		TitleData:         []byte{10, 11, 12},
		CurTitle:          73,
	}
	growBase(&d)
	if len(d.VipData) != 0 || len(d.ReputationData) != 0 || len(d.IncReputationData) != 0 ||
		len(d.TitleData) != 0 || d.CurTitle != 0 {
		t.Fatalf("growBase left VIP/reputation/title fields: vip=%v repu=%v inc=%v title=%v cur=%d",
			d.VipData, d.ReputationData, d.IncReputationData, d.TitleData, d.CurTitle)
	}
}

func TestGrowVIPNewRolePositiveHP(t *testing.T) {
	s, _ := growServer(t)
	p := growPlayer(s, 119537664, 2)
	p.Prof = 4
	p.info.Detail.Prof = 4
	p.info.CashAdd = 1773400
	p.info.CashTotal = 5200253
	s.growEnter(p)
	extra := s.growOf(p).extra
	var hpOff, dmgOff int32
	for _, x := range extra {
		switch x.off {
		case 1152:
			hpOff = int32(x.v)
		case 1400:
			dmgOff = int32(x.v)
		}
	}
	if hpOff <= 0 || dmgOff <= 0 {
		t.Fatalf("VIP new role got non-positive growExtra: enh1_hp=%d enh1_dmg=%d (extra=%v)", hpOff, dmgOff, extra)
	}
}

func TestGrowOwnPartsInitializesEmptySkillData(t *testing.T) {
	s := New(DefaultConfig())
	p := &Player{RoleID: 42, Prof: 4, Level: 2, info: &roleData{}, visible: map[int64]bool{}}
	initSkills := []byte{2, 1, 0, 59, 0, 1}

	sent := &roleData{}
	a := &growAns{
		before: roleData{Detail: uproto.RoleDetail{SkillData: append([]byte(nil), initSkills...)}},
		after:  roleData{Detail: uproto.RoleDetail{SkillData: append([]byte(nil), initSkills...)}},
	}
	s.growOwnParts(p, sent, a)
	if !a.skills {
		t.Fatal("expected a.skills = true when sent SkillData was empty and growthhost initialized it")
	}
	if got := s.skillData(p); !bytes.Equal(got, initSkills) {
		t.Fatalf("skillData = %x, want %x", got, initSkills)
	}

	sentNonEmpty := &roleData{Detail: uproto.RoleDetail{SkillData: append([]byte(nil), initSkills...)}}
	a2 := &growAns{
		before: roleData{Detail: uproto.RoleDetail{SkillData: append([]byte(nil), initSkills...)}},
		after:  roleData{Detail: uproto.RoleDetail{SkillData: append([]byte(nil), initSkills...)}},
	}
	s.growOwnParts(p, sentNonEmpty, a2)
	if a2.skills {
		t.Fatal("expected a2.skills = false when sent, before, and after SkillData are identical and non-empty")
	}
}
