package gogs

import (
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func topTable(id int32, roles ...int64) uproto.TopTable {
	t := uproto.TopTable{Id: id}
	for i, r := range roles {
		t.Items = append(t.Items, uproto.TopItem{Roleid: r, Value: int64(1000 - i)})
	}
	return t
}

func roleRange(from, to int64) (l []int64) {
	for ; from <= to; from++ {
		l = append(l, from)
	}
	return l
}

// TestTopScripts: the same titles as the program config/toplist of the
// original gives for these tables (its output of 2026-12-26).
func TestTopScripts(t *testing.T) {
	dir := os.Getenv("GOGS_GS_DATA")
	if dir == "" {
		t.Skip("GOGS_GS_DATA not set")
	}
	got, err := runTopScripts(dir, map[int32][]int64{2001: roleRange(101, 112), 2002: {103, 101, 102}, 2012: roleRange(104, 111),
		2014: roleRange(201, 214), 6013: {101, 300, 301, 302}, 2023: {301, 302}})
	if err != nil {
		t.Fatal(err)
	}
	want := `107 21 39
207 78
300 71
203 77
102 20 2
106 21 38
206 78
103 20 1
101 19 2 70
202 77
208 78
205 78
105 21 38
302 72 91
201 76
301 71 90
108 21 39
204 78
209 78
104 21 37
110 21 39
210 78
111 39
109 21 39`
	lines := strings.Split(want, "\n")
	if len(got) != len(lines) {
		t.Errorf("%d roles, want %d: %v", len(got), len(lines), got)
	}
	for _, l := range lines {
		var role int64
		f := strings.Fields(l)
		_, _ = fmt.Sscan(f[0], &role)
		if s := strings.Trim(fmt.Sprint(got[role]), "[]"); s != strings.Join(f[1:], " ") {
			t.Errorf("role %d: %s, want %s", role, s, strings.Join(f[1:], " "))
		}
	}
}

func TestRunTopScriptsLargeRoleIDs(t *testing.T) {
	dir := `../../../gogs_server/config`
	if _, err := os.Stat(dir + "/top_table.lua"); err != nil {
		t.Skip("gogs_server/config/top_table.lua not available")
	}
	start := time.Now()
	got, err := runTopScripts(dir, map[int32][]int64{
		2001: {13041664, 16711680, 119209984},
		2002: {16711680, 13041664, 119209984},
	})
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("runTopScripts took %v, expected <1s", elapsed)
	}
	if !slices.Contains(got[13041664], 19) || !slices.Contains(got[13041664], 2) {
		t.Fatalf("role 13041664 titles = %v, want 19 and 2", got[13041664])
	}
	if !slices.Contains(got[16711680], 20) || !slices.Contains(got[16711680], 1) {
		t.Fatalf("role 16711680 titles = %v, want 20 and 1", got[16711680])
	}
	if !slices.Contains(got[119209984], 20) || !slices.Contains(got[119209984], 2) {
		t.Fatalf("role 119209984 titles = %v, want 20 and 2", got[119209984])
	}
}

func TestServerStage(t *testing.T) {
	conf := []serverStage{{topN: 10, average: 10}, {50, 50, 30, 39, 0.2}, {50, 60, 30, 49, 0.5}, {50, 70, 30, 59, 1}, {}}
	n := func(num int, level int64) (l []int64) {
		for ; num > 0; num-- {
			l = append(l, level)
		}
		return l
	}
	for _, c := range []struct {
		levels []int64
		was    int32
		want   int32
	}{
		{nil, 0, 0}, {n(50, 49), 0, 0}, {n(50, 50), 0, 1}, {n(49, 50), 0, 0}, {n(100, 65), 0, 2},
		{n(25, 120), 0, 2}, {n(5, 80), 2, 2}, {n(60, 71), 1, 3}, {n(60, 71), 9, 9},
	} {
		if got := stageAt(conf, c.levels, c.was); got != c.want {
			t.Errorf("%d levels from %d: %d, want %d", len(c.levels), c.was, got, c.want)
		}
	}
	cfg := DefaultConfig()
	if cfg.GSConf, cfg.GSDataRoot = os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA"); cfg.GSConf == "" || cfg.GSDataRoot == "" {
		t.Skip("GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	s := New(cfg)
	l := s.serverStages()
	if len(l) != serverStages || l[1] != (serverStage{50, 50, 30, 39, 0.2}) || l[8] != (serverStage{50, 95, 30, 89, 2.5}) || l[9].topN != 0 {
		t.Fatalf("SERVER_PROGRESS_CONFIG: %+v", l)
	}
	for _, c := range []struct {
		stage int32
		level uint8
		want  float32
	}{{0, 35, 1}, {1, 29, 1}, {1, 30, 1.2}, {1, 39, 1.2}, {1, 40, 1}, {4, 60, 2.5}, {9, 60, 1}} {
		s.tops.stage = c.stage
		if got := s.stageRatio(c.level); got != c.want {
			t.Errorf("stage %d, level %d: x%g, want x%g", c.stage, c.level, got, c.want)
		}
	}
	s.tops.stage = 0
	frames := ctrlFrames(t, s)
	tb := uproto.TopTable{Id: topLevels}
	for i := int64(1); i <= 60; i++ {
		tb.Items = append(tb.Items, uproto.TopItem{Roleid: i, Value: 62})
	}
	s.topsTake(topHourly, []uproto.TopTable{tb})
	if s.stageNow() != 2 {
		t.Fatalf("level of the server %d", s.stageNow())
	}
	sent := frames(uproto.TypeCommonDataSync)
	if len(sent) != 1 {
		t.Fatalf("%d messages about it", len(sent))
	}
	var m uproto.CommonDataSync
	if err := m.Decode(gnet.NewReader(sent[0])); err != nil || len(m.Data) != 21 || le32(m.Data, 4) != cdServerStage || le32(m.Data, 17) != 2 {
		t.Fatalf("%x %v", m.Data, err)
	}
	for num, want := range map[int]float64{10: 62, 100: 62} { // 60 players only
		if v, ok := s.topLevel(num); !ok || v != want {
			t.Errorf("GetLevelTop(%d) = %g %v", num, v, ok)
		}
	}
	s.topsTake(topHourly, nil) // it never falls
	if _, ok := s.topLevel(10); ok || s.stageNow() != 2 {
		t.Fatalf("without tables: level %d", s.stageNow())
	}
	s.onCommonData(&uproto.CommonDataSync{Data: (&skillW{}).u32(1).i32(cdServerStage).i32(2).u32(4).u8(1).i32(5).b}) // from another line
	if s.stageNow() != 5 {
		t.Fatalf("level from ctrl: %d", s.stageNow())
	}
}

// TestTopTitles: the player code of gs gives and takes titles and chat skins.
func TestTopTitles(t *testing.T) {
	s, _ := growServer(t)
	type pkt struct {
		id   uint16
		data []byte
	}
	var out []pkt
	s.bags.out = func(p *Player, b []byte) {
		if p.RoleID == 1001 {
			out = append(out, pkt{binary.LittleEndian.Uint16(b), append([]byte(nil), b...)})
		}
	}
	p := growPlayer(s, 1001, 60)
	s.growEnter(p)
	skins := func() (l []int32) { // PlayerChatSkin::Save: u8 version, i32 the one used, i32 n, n x {i32 skin, i32 until}
		b := s.detailOf(p).ChatSkinData
		for i := 9; i+8 <= len(b); i += 8 {
			l = append(l, int32(le32(b, i)))
		}
		return l
	}
	got := func(ids ...uint16) (l []string) {
		for _, x := range out {
			if slices.Contains(ids, x.id) {
				l = append(l, fmt.Sprintf("%d:%d", x.id, int32(le32(x.data, 2))))
			}
		}
		slices.Sort(l)
		out = nil
		return l
	}
	is := func(what string, a, b any) {
		t.Helper()
		if fmt.Sprint(a) != fmt.Sprint(b) {
			t.Fatalf("%s: %v, want %v", what, a, b)
		}
	}
	take := func(tables ...uproto.TopTable) { s.topsTake(topHourly|topWeekly, tables) }
	titles := func() []int32 {
		l := slices.Clone(topTitlesOf(s.detailOf(p).TitleData))
		slices.Sort(l)
		return l
	}
	is("titles at first", titles(), "[]")
	base, had := s.detailOf(p).FightValue, skins()
	out = nil

	take(topTable(2002, 1001, 1002), topTable(2001, 7, 1001), topTable(6013, 9))
	is("titles", titles(), "[1 20]")
	is("packets", got(134, 135), "[134:1 134:20]")
	is("skins", skins(), append(slices.Clone(had), 12802))
	(&growBench{t: t, s: s, p: p, got: &[]string{}}).cmd("select_title", int8(0), int32(1))
	is("title shown", s.detailOf(p).CurTitle, 1)
	fight := s.detailOf(p).FightValue
	t.Logf("fight value %d -> %d", base, fight)
	if fight <= base {
		t.Fatal("the titles add no fight value")
	}
	s.growCall(p, "test", growStep{})
	is("nothing new", got(134, 135, 336), "[]")

	take(topTable(2002, 1002, 1001), topTable(2001, 7, 1001))
	is("titles of the second one", titles(), "[2 20]")
	is("title shown by the second one", s.detailOf(p).CurTitle, 0)
	is("packets of the second one", got(134, 135), "[134:2 135:1]")
	is("the skin is gone", skins(), had)

	// comes again: ctrl has no tables yet, then others
	s.tops.gen = 0
	p.info.Detail = *s.detailOf(p)
	s.growLeave(p.RoleID)
	s.growEnter(p)
	is("saved titles", titles(), "[2 20]")
	s.tops.gen, s.tops.titles = 5, map[int64][]int32{1001: {20, 21}}
	s.growLeave(p.RoleID)
	s.growEnter(p)
	is("titles after the entry", titles(), "[20 21]")

	take()
	is("no place any more", titles(), "[]")
	is("their packets", got(134, 135), "[135:20 135:21]")
	is("fight value without titles", s.detailOf(p).FightValue, base)

	// the level of the server is saved with the role and gives more exp
	s.stageSet(4)
	s.growCall(p, "test", growStep{})
	is("saved level of the server", s.detailOf(p).ServerStage, 4)
}

// TestStageExp: the bonus for the level of the server and the buffs for exp in
// skillhost (PlayerImpl::IncExp).
func TestStageExp(t *testing.T) {
	got := make(chan int32, 100)
	s := startSkillhostTest(t, nil, func(e skillEvent) {
		if e.op == 0x8D {
			r := &skillR{b: e.body}
			r.i64()
			got <- r.i32()
		}
	})
	p := &Player{RoleID: 3301, Prof: 1, Level: 60, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60}
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	exp := func(what string, want int32, reason uint8, tail ...byte) {
		t.Helper()
		s.combat.link.send(0x1B, (&skillW{}).i64(p.RoleID).i64(1000).u8(reason).i32(0).raw(tail))
		select {
		case v := <-got:
			if v != want {
				t.Errorf("%s: %d exp, want %d", what, v, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%s: no exp", what)
		}
	}
	exp("at first", 1000, 9)
	s.stageSet(2) // levels 30 to 49
	exp("above the levels with the bonus", 1000, 9)
	s.stageSet(4) // levels 30 to 69: 1.5 more
	exp("with the bonus", 2500, 9)
	exp("with the bonus in it already", 1000, 9, 1)
	exp("with a reason that has no bonus", 1000, 0x16)
	s.combat.link.send(0x27, (&skillW{}).i64(p.RoleID).u16(1698).u8(1)) // the buff 924: 0.5 more
	exp("with the buff", 3750, 9)
	exp("with the buff, the bonus in it already", 1500, 9, 1)
	s.combatEnter(p) // added again without buffs
	exp("without the buff", 2500, 9)
}

// TestTopsLive: ctrl gives the tables, the first of the level list gets his
// title with the packet, and the entry tells him the level of the server.
func TestTopsLive(t *testing.T) {
	gh := os.Getenv("GOGS_GROWTHHOST")
	if gh == "" {
		t.Skip("GOGS_GROWTHHOST not set")
	}
	base := platformLine(t)
	st, detail := platformStore(t)
	const he, she = int64(65537), int64(65538)
	platformRole(t, st, detail, "bot1", he, "Alpha")
	platformRole(t, st, detail, "bot2", she, "Beta")
	detail(he, func(d *uproto.RoleDetail) { d.Level = 61 })
	detail(she, func(d *uproto.RoleDetail) { d.Level = 60 })
	line, enter := startTestLine(t, st, func(c *Config) { base(c); c.GrowthHost = gh })
	line.commonData(cdServerStage, cdTypeInt, []byte{3, 0, 0, 0})
	b1, s1 := enter("bot1", he)
	b2, s2 := enter("bot2", she)
	defer func() { b1.Close(); b2.Close() }()
	waitFor(t, "both here", func() bool { return s1.Snapshot().Self.Known && s2.Snapshot().Self.Known })
	line.topsAsk(line.ctrl, topHourly) // as at the full hour
	title := func(role, title int64) bool {
		p := line.world.Get(role)
		return p != nil && slices.Contains(topTitlesOf(line.detailOf(p).TitleData), int32(title))
	}
	waitFor(t, "the titles for the level", func() bool { return title(he, 19) && title(she, 20) })
	waitFor(t, "their packets", func() bool {
		return s1.Snapshot().Counts["player_add_title"] > 0 && s2.Snapshot().Counts["player_add_title"] > 0
	})
	if v, ok := line.topLevel(10); !ok || v != 60 {
		t.Errorf("average level %g %v", v, ok)
	}
	line.stageSet(4)
	waitFor(t, "the new level of the server", func() bool { return s1.Snapshot().Counts["server_stage_chg"] == 1 })
}
