package gogs

import (
	"encoding/binary"
	"os"
	"slices"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

const (
	warTestRegion = 3291 // map 2, controller 256
	warTestFeast  = 3305 // map 2, controller 268
)

// warBench has the packets of the players by role and id.
type warBench struct {
	s    *Server
	sent map[int64]map[uint16][][]byte
}

func newWarBench(s *Server) *warBench {
	b := &warBench{s: s, sent: map[int64]map[uint16][][]byte{}}
	s.bags.out = func(p *Player, d []byte) {
		if b.sent[p.RoleID] == nil {
			b.sent[p.RoleID] = map[uint16][][]byte{}
		}
		id := binary.LittleEndian.Uint16(d)
		b.sent[p.RoleID][id] = append(b.sent[p.RoleID][id], d[2:])
	}
	return b
}

func (b *warBench) beat(n int) {
	for ; n > 0; n-- {
		b.s.regionBeat()
		b.s.npcFlush()
	}
}

// got takes the packets of a kind a player got.
func (b *warBench) got(role int64, id uint16) [][]byte {
	l := b.sent[role][id]
	delete(b.sent[role], id)
	return l
}

func (b *warBench) turn(cid int32, on bool, league int64) {
	n := b.s.npcs
	n.mu.Lock()
	n.activeSpawnBy(n.world(2), cid, on, league)
	n.mu.Unlock()
	b.s.npcFlush()
}

// region is a region of map 2 and a point in it.
func (b *warBench) region(t *testing.T, id int32) (*regionState, float32, float32) {
	t.Helper()
	n := b.s.npcs
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, r := range n.world(2).regions {
		if r.g.id == id {
			x, z := r.g.pos[0], r.g.pos[2]
			if r.g.shape == 2 {
				x, z = 0, 0
				for _, q := range r.g.poly {
					x, z = x+q[0]/float32(len(r.g.poly)), z+q[1]/float32(len(r.g.poly))
				}
			}
			if !r.g.inside(x, 0, z) {
				t.Fatalf("region %d does not hold its middle", id)
			}
			return r, x, z
		}
	}
	t.Fatalf("no region %d", id)
	return nil, 0, 0
}

func warFrame(role int64, what uint8, arg int64, v int32) *skillR {
	return &skillR{b: (&skillW{}).i64(role).u8(what).i64(arg).i32(v).b}
}

var warTime = time.Date(2026, 12, 26, 20, 10, 0, 0, time.Local) // a Saturday

func TestLeagueTime(t *testing.T) {
	at := func(day, h, m, sec int) time.Time { return time.Date(2026, 12, day, h, m, sec, 0, time.Local) }
	const start, end, sat, satEnd, sun, sunEnd = -15465216, -15454976, 101916160, 101974016, 118693376, 118751232
	for _, c := range []struct {
		now  time.Time
		a, b int32
		want bool
	}{{at(24, 20, 5, 0), start, end, true}, {at(24, 20, 4, 59), start, end, false}, {at(26, 20, 45, 1), start, end, true}, {at(26, 20, 45, 2), start, end, false},
		{at(26, 19, 30, 0), sat, satEnd, true}, {at(27, 19, 30, 0), sat, satEnd, false}, {at(27, 19, 45, 0), sun, sunEnd, true}, {at(26, 19, 45, 0), sun, sunEnd, false},
		{at(26, 19, 45, 0), 0, 0, false}} {
		if got := leagueTime(c.now, c.a, c.b); got != c.want {
			t.Errorf("%v in %#x-%#x: %v", c.now, uint32(c.a), uint32(c.b), got)
		}
	}
	l := []warScore{}
	for _, x := range []warScore{{1, 5}, {2, 7}, {3, 5}, {4, 1}, {1, 7}} {
		l = rankPut(l, x.id, x.v, 3)
	}
	if !slices.Equal(l, []warScore{{2, 7}, {1, 7}, {3, 5}}) {
		t.Fatalf("order %v", l)
	}
}

// TestLeagueWarZone: who counts, the points of the guilds, the lists and the end
// of a war, without skillhost.
func TestLeagueWarZone(t *testing.T) {
	s := exclusiveServer(t, "")
	b := newWarBench(s)
	frames := ctrlFrames(t, s)
	n := s.npcs
	n.clock = func() time.Time { return warTime }
	r, x, z := b.region(t, warTestRegion)
	type fighter struct {
		role, league int64
		rank         uint8
	}
	who := []fighter{{1, 501, 1}, {2, 501, 1}, {3, 502, 5}, {4, 503, 1}, {5, 501, 0}, {6, 0, 0}}
	ps := map[int64]*Player{}
	buff := func(role int64, v uint8) {
		n.mu.Lock()
		if n.quests == nil {
			n.quests = map[int64]map[int32]uint8{}
		}
		if n.quests[role] == nil {
			n.quests[role] = map[int32]uint8{}
		}
		n.quests[role][warSkillBuff|regionAskBuff] = v
		n.mu.Unlock()
	}
	for _, f := range who {
		p := exclusivePlayer(s, f.role, 60, 2, x, 0, z)
		p.Name = utf16le("R" + string(rune('0'+f.role)))
		p.info.LeagueId, p.info.LeagueCaste = f.league, f.rank
		ps[f.role] = p
	}
	b.beat(1)
	if l := b.got(1, s2cRegionInfo); len(l) != 1 || int32(le32(l[0], 0)) != 2 || slices.Contains(l[0][6:], byte(warTestRegion&0xff)) && len(l[0]) > 6 && int32(le32(l[0], 6)) == warTestRegion {
		t.Fatalf("regions of the map: %v", l)
	}
	if len(b.got(1, s2cSceneInfo)) != 1 {
		t.Fatal("no scene_info")
	}
	b.turn(256, true, 0)
	if l := b.got(1, s2cRegionChange); len(l) != 1 || l[0][4] != 1 || int32(le32(l[0], 7)) != warTestRegion {
		t.Fatalf("region on: %v", l)
	}
	if l := frames(uproto.TypeGActiveLeagueWarMap); len(l) != 1 || l[0][len(l[0])-1] != 1 {
		t.Fatalf("988: %v", l)
	}
	b.beat(1)
	if len(r.inside) != 0 {
		t.Fatalf("inside without the buff: %v", r.inside)
	}
	for _, f := range who {
		buff(f.role, 2)
	}
	b.beat(1)
	if len(r.inside) != 4 || r.inside[5] || r.inside[6] {
		t.Fatalf("inside: %v", r.inside)
	}
	if len(b.got(1, s2cLeagueExp)) != 1 || len(b.got(1, s2cWarSelf)) != 1 {
		t.Fatal("no packets at the start")
	}
	if !s.inWar(1) || s.inWar(5) {
		t.Fatal("in the war")
	}
	b.beat(6)
	b.got(1, s2cWarTop)
	s.onWar(warFrame(1, warEvKill, 3, 0)) // no flag, no point
	s.onWar(warFrame(1, warEvKill, 3, 1))
	s.onWar(warFrame(2, warEvScore, 0, 60))
	s.onWar(warFrame(3, warEvScore, 0, 5))
	s.world.move(ps[4], 2, x+3000, 0, z, 0)
	s.onWar(warFrame(4, warEvScore, 0, 100)) // not in the zone
	s.onWar(warFrame(1, warEvKill, 4, 1))    // the victim is not
	s.world.move(ps[4], 2, x, 0, z, 0)
	b.beat(2)
	if l := b.got(2, s2cWarSelf); len(l) != 2 || le32(l[1], 0) != 501 || le32(l[1], 8) != 61 {
		t.Fatalf("points of the guild: %v", l)
	}
	b.beat(5)
	if l := b.got(3, s2cWarTop); len(l) == 0 || len(l[len(l)-1]) != 2+2*12 || le32(l[len(l)-1], 10) != 61 || le32(l[len(l)-1], 22) != 5 {
		t.Fatalf("the first guilds: %v", l)
	}
	ask := (&skillW{}).u16(130).i64(501).b
	s.handleWarCmd(ps[1], "get_league_killer_top_list", ask)
	if l := b.got(1, s2cWarKillers); len(l) != 1 || len(l[0]) != 12 {
		t.Fatalf("killers before they are made: %v", l)
	}
	b.beat(20)
	s.handleWarCmd(ps[1], "get_league_killer_top_list", ask)
	l := b.got(1, s2cWarKillers)
	if len(l) != 1 {
		t.Fatal("no list of killers")
	}
	m := s.spec.Decode(gsproto.S2C, append([]byte{s2cWarKillers, 0}, l[0]...))
	list, _ := m.Fields.Get("killerInfos")
	if ks, _ := list.([]any); len(ks) != 2 {
		t.Fatalf("killers: %v", m.Fields)
	} else {
		role, _ := ks[0].(gsproto.Obj).Int("roleId")
		kills, _ := ks[1].(gsproto.Obj).Int("kills")
		if role != 2 || kills != 2 {
			t.Fatalf("killers: %v", m.Fields)
		}
	}
	// the experience of the quest
	s.warExp(1, 705, 1000)
	s.warExp(1, 706, 7)
	s.warExp(5, 705, 1000)

	b.turn(256, false, 0)
	res := b.got(1, s2cWarResult)
	if len(res) != 1 || le32(res[0], 0) != 501 || le32(res[0], 8) != 1000 || le32(res[0], 16) != 1 || le32(res[0], 20) != 6000 {
		t.Fatalf("result: %v", res)
	}
	if res = b.got(3, s2cWarResult); len(res) != 1 || le32(res[0], 0) != 501 || le32(res[0], 16) != 5 || le32(res[0], 20) != 0 {
		t.Fatalf("result of the second: %v", res)
	}
	if len(b.got(5, s2cWarResult)) != 0 || s.mapOwner(2) != 501 || s.mapOwner(3) != 501 {
		t.Fatalf("owner %d %d", s.mapOwner(2), s.mapOwner(3))
	}
	var sc uproto.GLeagueFreeWarScore
	if l := frames(uproto.TypeGLeagueFreeWarScore); len(l) != 1 || sc.Decode(gnet.NewReader(l[0])) != nil || len(sc.LeagueScores) != 2 || sc.LeagueScores[0].Score != 61 {
		t.Fatalf("2015: %v", l)
	}
	if l := frames(uproto.TypeCommonDataSync); len(l) != 1 {
		t.Fatalf("owner told to ctrl: %d", len(l))
	}
	b.beat(1)
	if len(r.inside) != 0 || s.inWar(1) {
		t.Fatal("still in the war")
	}
	// the next war starts at nothing
	b.turn(256, true, 0)
	if len(r.war.score)+len(r.war.killers) != 0 {
		t.Fatal("old points")
	}
}

// TestLeagueFeast: the banquet, the donations and what they do.
func TestLeagueFeast(t *testing.T) {
	s := exclusiveServer(t, "")
	b := newWarBench(s)
	frames := ctrlFrames(t, s)
	n := s.npcs
	n.clock = func() time.Time { return warTime.Add(-30 * time.Minute) }
	r, x, z := b.region(t, warTestFeast)
	member, guest := exclusivePlayer(s, 1, 60, 2, x, 0, z), exclusivePlayer(s, 2, 60, 2, x, 0, z)
	member.info.LeagueId, guest.info.LeagueId = 501, 502
	key := (&skillW{}).u32(1).i32(cdMapOwner + 2).i32(2).u32(3).u8(5).raw([]byte("1f5")).b
	s.onCommonData(&uproto.CommonDataSync{Data: key})
	donate := func() { s.handleWarCmd(member, "league_banquet_donate", []byte{124, 0}) }
	code := func() int64 {
		t.Helper()
		b.got(1, s2cErrorMessage)
		donate()
		e := b.got(1, s2cErrorMessage)
		if len(e) != 1 {
			t.Fatalf("errors %v", e)
		}
		return int64(le32(e[0], 0))
	}
	if c := code(); c != errFeastPlace {
		t.Fatalf("donated nowhere: %d", c)
	}
	b.turn(268, true, 501)
	b.beat(1)
	if !r.inside[1] || r.inside[2] || !r.feast.luxury {
		t.Fatalf("guests %v, owner of the map %v", r.inside, r.feast.luxury)
	}
	if c := code(); c != errFeastCash {
		t.Fatalf("donated without crystals: %d", c)
	}
	bag := s.bagOf(member)
	bag.mu.Lock()
	bag.cash, bag.bindCash = 3000, 10
	bag.mu.Unlock()
	donate()
	if bag.cash != 2992 || bag.bindCash != 0 {
		t.Fatalf("crystals %d %d", bag.cash, bag.bindCash)
	}
	donate()
	c := n.warConf()
	if r.feast.level(c) != 3 || r.feast.factor(c) < 1.529 || r.feast.factor(c) > 1.531 {
		t.Fatalf("level %d, %v", r.feast.level(c), r.feast.factor(c))
	}
	if l := frames(uproto.TypeCommonDataSync); len(l) != 2 {
		t.Fatalf("told to ctrl: %d", len(l))
	}
	b.beat(6)
	l := b.got(1, s2cFeastInfo)
	if last := l[len(l)-1]; len(last) != 6+12 || le32(last, 0) != 36 || le32(last, 6) != 1 || le32(last, 14) != 36 {
		t.Fatalf("banquet info %v", last)
	}
	n.mu.Lock()
	told := n.wars[1].sent
	n.mu.Unlock()
	if told.task != 706 || told.owner != 0 {
		t.Fatalf("skillhost: %+v", told)
	}
	before := s.Stats()["war.quest"]
	b.beat(30)
	if got := s.Stats()["war.quest"] - before; got != 2 {
		t.Fatalf("quest 706 %d times in 30 s", got)
	}
	r.feast.cash = 18 * 99
	if c := code(); c != errFeastLevel {
		t.Fatalf("level 100: %d", c)
	}
	b.turn(268, false, 0)
	b.beat(1)
	if len(r.inside) != 0 || n.wars[1].sent.task != 0 {
		t.Fatal("the banquet goes on")
	}
	// the owner of map 2 in a dungeon of it and elsewhere
	if v := s.landOf(2) + s.landOf(17); v != 0 || s.landOf(52) != 52 {
		t.Fatal("the land of a map")
	}
}

// TestLeagueWarSkillhost: two guilds in the zone of map 2 with the real
// skillhost: the quest gives the buff only while the zone is on, they fight in
// the normal mode without a mark, a protection or a PK value, points come from
// the flag and from a skill, the end takes the buff.
func TestLeagueWarSkillhost(t *testing.T) {
	if os.Getenv("GOGS_SKILLHOST") == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	s, _, a, c, n, hit := pvpBench(t, 1041, 1042, 40)
	s.npcs.clock = func() time.Time { return warTime }
	b := &warBench{s: s}
	r, x, z := b.region(t, warTestRegion)
	beat := func(k int) {
		for ; k > 0; k-- {
			b.beat(1)
			time.Sleep(100 * time.Millisecond)
		}
	}
	for i, p := range []*Player{a, c} {
		s.leagueSync(&uproto.LeagueSync{Roleid: p.RoleID, LeagueId: 501 + int64(i), Rank: 1, LeagueLevel: 1})
		s.world.move(p, 2, x+float32(i)*2, 0, z, 0)
		s.combat.sendPos(p.RoleID, 2, x+float32(i)*2, 0, z, 0)
	}
	s.regionAll()
	mode := func(p *Player, bit uint64) bool { return s.modeOf(p.RoleID)&bit != 0 }
	quest := func(p *Player) {
		s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(677).i64(0).b, 0, 0, 0, 0, 0, 0)
		time.Sleep(300 * time.Millisecond)
	}
	quest(a)
	if mode(a, modeWarFight) {
		t.Fatal("a fighter before the war")
	}
	b.turn(256, true, 0)
	quest(a)
	quest(c)
	if !mode(a, modeWarFight) || !mode(c, modeWarFight) {
		t.Fatal("quest 677 did not give the buff")
	}
	beat(4)
	if len(r.inside) != 2 {
		t.Fatalf("in the zone: %v", r.inside)
	}
	s.skillBuff(a.RoleID, 376, 0) // ModifyLeagueWarScore, as a mine casts it
	waitFor(t, "points of a skill", func() bool { return s.Stats()["war.score"] > 0 })
	s.npcs.mu.Lock()
	points := r.war.score[501]
	s.npcs.mu.Unlock()
	s.skillBuff(c.RoleID, 590, 0)
	waitFor(t, "the flag", func() bool { return mode(c, modeWarScore) })
	for i := 0; i < 30 && !s.isDead(c); i++ {
		hit(a, c)
	}
	if !s.isDead(c) {
		t.Fatalf("the enemy lives, %d hits, %d errors", n("object_be_attacked"), n("error_message"))
	}
	waitFor(t, "the kill", func() bool { return s.Stats()["war.kill"] == 1 })
	s.npcs.mu.Lock()
	got := r.war.score[501]
	s.npcs.mu.Unlock()
	if points <= 0 || got != points+1 {
		t.Fatalf("%d points of the skill, %d after the kill", points, got)
	}
	if s.pkBits(a)&stateInvader != 0 || pkLevel(s.detailOf(a).PkValue) != 0 {
		t.Fatalf("marks %#x, PK value %d", s.pkBits(a), s.detailOf(a).PkValue)
	}
	b.turn(256, false, 0)
	waitFor(t, "the buff is gone", func() bool { return !mode(a, modeWarFight) })
	if s.mapOwner(2) != 501 {
		t.Fatalf("map 2 belongs to %d", s.mapOwner(2))
	}
	// the owner of the map: 10% on top of a kill, the banquet: on its quest
	exp := func(p *Player, task uint32) int64 {
		t.Helper()
		d := s.Stats()["reward.exp"]
		was := s.world.snap(p).Exp
		s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(task).i64(0).b, 0, 0, 0, 0, 0, 0)
		waitFor(t, "experience", func() bool { return s.Stats()["reward.exp"] > d })
		return s.world.snap(p).Exp - was
	}
	one := exp(a, 706)
	s.combat.link.send(0x2B, warTold{task: 706, feast: 0.5}.frame(a.RoleID, false))
	if more := exp(a, 706); one <= 0 || more != one*3/2 {
		t.Fatalf("quest 706: %d, at a banquet %d", one, more)
	}
	// two of a kind, the second for the owner of the map
	s.resurrect(c, false)
	waitFor(t, "alive", func() bool { return !s.isDead(c) })
	nn := s.npcs
	nn.mu.Lock()
	kinds := map[uint32][]*NPC{}
	var pair []*NPC
	worth := func(o *NPC) float64 { e, _ := npcExp(o.cb.raw); return float64(e) / float64(o.MaxHP) }
	for _, o := range nn.world(2).npcs {
		if e, _ := npcExp(o.cb.raw); e >= 20 && o.Level <= 40 && o.MaxHP > 0 {
			kinds[o.TID] = append(kinds[o.TID], o)
			if l := kinds[o.TID]; len(l) == 2 && (pair == nil || worth(o) > worth(pair[0])) {
				pair = l
			}
		}
	}
	for _, o := range pair {
		o.mv.on = false
	}
	nn.mu.Unlock()
	if pair == nil {
		t.Fatal("no two monsters of a kind")
	}
	var gain [2]int64
	for i, o := range pair {
		if i == 1 {
			s.combat.link.send(0x2B, warTold{owner: mapOwnerBonus}.frame(c.RoleID, false))
		}
		s.world.move(c, 2, o.X+1, o.Y, o.Z, 0)
		s.combat.sendPos(c.RoleID, 2, o.X+1, o.Y, o.Z, 0)
		s.refreshNPCs(c)
		time.Sleep(200 * time.Millisecond)
		was, d := s.world.snap(c).Exp, s.Stats()["combat.npc_dead"]
		s.handleCombatCmd(c, "select_target", gsproto.Obj{{K: "id", V: o.ID}})
		for end := time.Now().Add(20 * time.Second); s.Stats()["combat.npc_dead"] == d && time.Now().Before(end); {
			for _, id := range []uint16{53, 54, 1731, 1732} {
				s.handleCombatCmd(c, "cast_skill", gsproto.Obj{{K: "skill_id", V: id}, {K: "target_id", V: o.ID},
					{K: "pos_x", V: o.X}, {K: "pos_y", V: o.Y}, {K: "pos_z", V: o.Z}, {K: "param", V: int8(0)}})
				time.Sleep(300 * time.Millisecond)
			}
		}
		waitFor(t, "experience of a monster", func() bool { return s.world.snap(c).Exp != was })
		gain[i] = s.world.snap(c).Exp - was
	}
	t.Logf("monster %d: %d experience, %d for the owner of the map", pair[0].TID, gain[0], gain[1])
	if gain[0] < 20 || gain[1] < gain[0]*108/100 || gain[1] > gain[0]*112/100 {
		t.Fatal("not a tenth more")
	}
}

func TestMapOwnersGrowReqEncode(t *testing.T) {
	s := New(DefaultConfig())
	put := func(key int32, hexID string) {
		v := []byte(hexID)
		w := (&skillW{}).u32(1).i32(key).i32(cdOpSet).u32(uint32(len(v))).u8(cdTypeRaw).raw(v)
		s.onCommonData(&uproto.CommonDataSync{Data: w.b})
	}
	put(cdMapOwner+2, "1f5")  // 501
	put(cdMapOwner+12, "309") // 777
	owners := s.allMapOwners()
	if owners[2] != 501 || owners[3] != 501 || owners[10] != 777 || owners[12] != 777 {
		t.Fatalf("unexpected allMapOwners: %v", owners)
	}
	req := &growReq{role: &roleData{Id: 42}, mapOwners: encodeMapOwners(owners)}
	raw := req.encode()
	r := &skillR{b: raw}
	_ = r.i64()
	_ = r.i32()
	_ = r.f32()
	_ = r.f32()
	_ = r.f32()
	fl := r.u32()
	if fl&growMapOwners == 0 {
		t.Fatalf("growMapOwners flag missing: %#x", fl)
	}
	cnt := int(r.u16())
	if cnt != 4 {
		t.Fatalf("expected 4 map owner entries, got %d", cnt)
	}
	got := map[int32]int64{}
	var prev int32
	for i := 0; i < cnt; i++ {
		k := r.i32()
		v := r.i64()
		if i > 0 && k <= prev {
			t.Fatalf("map owners not sorted: %d after %d", k, prev)
		}
		prev = k
		got[k] = v
	}
	if got[2] != 501 || got[3] != 501 || got[10] != 777 || got[12] != 777 {
		t.Fatalf("decoded map owners mismatch: %v", got)
	}
}

func TestLeagueWarHideNPCsAndEndGap(t *testing.T) {
	s := exclusiveServer(t, "")
	b := newWarBench(s)
	n := s.npcs
	// 20:45:03 is past the 20:45:02 leagueTime cutoff while the war region is still on.
	endGap := time.Date(2026, 12, 26, 20, 45, 3, 0, time.Local)
	n.clock = func() time.Time { return warTime }

	// Verify NPC_CONFIG with id_src_monster == 0 falls back to monster 389.
	n.mu.Lock()
	var zeroSrcNPC uint32
	if n.elems != nil {
		_ = n.elems.Each(n.elems.Schema.DataType("NPC_CONFIG"), func(r *gamedata.Record) bool {
			if src, err := r.Int("id_src_monster"); err == nil && src == 0 {
				zeroSrcNPC = uint32(recInt(r, "id"))
				return false
			}
			return true
		})
	}
	if zeroSrcNPC != 0 {
		tm := n.tmpl(zeroSrcNPC, true)
		tm389 := n.tmpl(389, false)
		if tm.level != tm389.level || tm.faction != tm389.faction {
			n.mu.Unlock()
			t.Fatalf("NPC_CONFIG %d with id_src_monster=0 did not fall back to 389: got lvl=%d fac=%d want lvl=%d fac=%d",
				zeroSrcNPC, tm.level, tm.faction, tm389.level, tm389.faction)
		}
	}
	w := n.world(2)
	hidden := &NPC{ID: npcID(2, 999001), TID: 5475, World: 2, X: 0, Y: 0, Z: 0, Faction: monsterFaction, MaxHP: 100, hideInWar: true,
		cb: npcCombat{hp: 100, raw: make([]byte, 240)}}
	binary.LittleEndian.PutUint32(hidden.cb.raw[232:], 1)
	kept := &NPC{ID: npcID(2, 999002), TID: 5476, World: 2, X: 0, Y: 0, Z: 0, Faction: monsterFaction, MaxHP: 100, hideInWar: false,
		cb: npcCombat{hp: 100, raw: make([]byte, 240)}}
	binary.LittleEndian.PutUint32(kept.cb.raw[232:], 1)
	hidden.mv = npcMover{on: true, rng: 4, speed: 2, homeX: 0, homeZ: 0, rest: 1, cruising: true}
	n.place(w, hidden)
	n.place(w, kept)
	n.mu.Unlock()

	r, rx, rz := b.region(t, warTestRegion)
	n.mu.Lock()
	hidden.X, hidden.Z, hidden.mv.homeX, hidden.mv.homeZ = rx, rz, rx, rz
	kept.X, kept.Z = rx, rz
	n.mu.Unlock()
	p1 := exclusivePlayer(s, 101, 60, 2, rx, 0, rz)
	p1.info.LeagueId, p1.info.LeagueCaste = 701, 5
	p2 := exclusivePlayer(s, 102, 60, 2, rx, 0, rz)
	p2.info.LeagueId, p2.info.LeagueCaste = 702, 5
	if s.combat == nil {
		s.cfg.SkillHost = "127.0.0.1:1" // nobody there: only the actors are used
		s.combat = newCombat(s)
	}
	s.combat.mu.Lock()
	s.combat.actors[101] = &combatActor{known: true, mode: modeWarFight}
	s.combat.actors[102] = &combatActor{known: true, mode: modeWarFight}
	s.combat.mu.Unlock()

	// Before war: both visible and hittable.
	entered, _ := n.view(101, 2, rx, rz)
	var seenHidden, seenKept bool
	for _, o := range entered {
		if o.ID == hidden.ID {
			seenHidden = true
		}
		if o.ID == kept.ID {
			seenKept = true
		}
	}
	if !seenHidden || !seenKept {
		t.Fatalf("before war: seenHidden=%v seenKept=%v", seenHidden, seenKept)
	}

	// Activate war region: hidden NPC disappears from seen, is not hittable, skipped by moveTick/aiTick.
	b.turn(256, true, 0)
	n.mu.Lock()
	stillSeenHidden := n.seen[101][hidden.ID]
	stillSeenKept := n.seen[101][kept.ID]
	hitHidden := n.hittable(hidden)
	hitKept := n.hittable(kept)
	n.mu.Unlock()
	if stillSeenHidden || !stillSeenKept || hitHidden || !hitKept || !w.warActive {
		t.Fatalf("during war: warActive=%v seenHidden=%v seenKept=%v hitHidden=%v hitKept=%v",
			w.warActive, stillSeenHidden, stillSeenKept, hitHidden, hitKept)
	}
	if msgs := n.moveTick(); len(msgs[101]) != 0 {
		t.Fatalf("hidden NPC moved during war: %v", msgs[101])
	}

	// Put p1 & p2 in war, record points, then move p2 outside the zone (still on map 2).
	n.mu.Lock()
	n.quests = map[int64]map[int32]uint8{
		101: {warSkillBuff | regionAskBuff: 1},
		102: {warSkillBuff | regionAskBuff: 1},
	}
	n.mu.Unlock()
	b.beat(1)
	s.onWar(warFrame(101, warEvScore, 0, 12))
	s.onWar(warFrame(102, warEvScore, 0, 7))
	s.warExp(101, 705, 500)
	s.world.move(p2, 2, rx+500, 0, rz+500, 0)
	b.beat(1)

	// Advance past leagueTime (20:45:03) and run warCleanBeat beats while region is still ON.
	n.clock = func() time.Time { return endGap }
	b.beat(warCleanBeat + 1)
	n.mu.Lock()
	wp1 := n.wars[101]
	stillInWar := wp1 != nil && wp1.war == r && wp1.points[r.g.id] == 12
	n.mu.Unlock()
	if !stillInWar {
		t.Fatalf("warClean ran while war region was still on: %+v", wp1)
	}

	// Turn off war region: both p1 (inside) and p2 (left region, still on map 2) receive s2cWarResult (164).
	b.turn(256, false, 0)
	if res := b.got(101, s2cWarResult); len(res) != 1 || le32(res[0], 0) != 701 || le32(res[0], 8) != 500 || le32(res[0], 16) != 12 {
		t.Fatalf("p1 war result mismatch: %v", res)
	}
	if res := b.got(102, s2cWarResult); len(res) != 1 || le32(res[0], 0) != 701 || le32(res[0], 16) != 7 {
		t.Fatalf("p2 (outside region, same map) war result mismatch: %v", res)
	}
	if w.warActive || !n.hittable(hidden) {
		t.Fatalf("after war: warActive=%v hitHidden=%v", w.warActive, n.hittable(hidden))
	}
	n.view(101, 2, rx, rz)
	if n.get(101, hidden.ID) == nil { // shown by the turn or by the view
		t.Fatal("hidden NPC did not reappear after war ended")
	}
	if s.inWar(101) || s.inWar(102) {
		t.Fatal("players still marked inWar after war finished")
	}
}
