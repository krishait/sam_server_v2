package gogs

import (
	"encoding/binary"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

type ctrlFrame struct {
	typ  uint32
	body []byte
}

// ctrlFrames gives the line a ctrl link; the test reads what it sends.
func ctrlFrames(t *testing.T, s *Server) func(typ uint32) [][]byte {
	t.Helper()
	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
	l := newLink("ctrl", "", nil, nil)
	l.conn = c1
	l.up.Store(true)
	s.ctrl = l
	var mu sync.Mutex
	var got []ctrlFrame
	go func() {
		var buf []byte
		tmp := make([]byte, 65536)
		for {
			n, err := c2.Read(tmp)
			if err != nil {
				return
			}
			buf = append(buf, tmp[:n]...)
			for {
				typ, payload, used, ok, err := gnet.PeekFrame(buf, maxFrame)
				if err != nil || !ok {
					break
				}
				mu.Lock()
				got = append(got, ctrlFrame{typ, append([]byte(nil), payload...)})
				mu.Unlock()
				buf = buf[used:]
			}
		}
	}()
	return func(typ uint32) [][]byte {
		time.Sleep(100 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		var out [][]byte
		var rest []ctrlFrame
		for _, f := range got {
			if f.typ == typ {
				out = append(out, f.body)
			} else {
				rest = append(rest, f)
			}
		}
		got = rest
		return out
	}
}

func leagueCCs(t *testing.T, bodies [][]byte) []uproto.CommonCommand {
	t.Helper()
	var out []uproto.CommonCommand
	for _, b := range bodies {
		var m uproto.CommonCommand
		if err := m.Decode(gnet.NewReader(b)); err != nil {
			t.Fatal(err)
		}
		if m.Cmd == commonLeagueAct {
			out = append(out, m)
		}
	}
	return out
}

// mineOf is a mine of a template in a world.
func mineOf(t *testing.T, s *Server, world int32, tid uint32) *matter {
	t.Helper()
	st := s.rewardSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, m := range st.matters {
		if m.world == world && m.mine != nil && m.mine.tid == tid && !m.gone {
			return m
		}
	}
	t.Fatalf("no mine %d in world %d", tid, world)
	return nil
}

func gatherAt(s *Server, p *Player, m *matter) {
	s.world.move(p, m.world, m.x, m.y, m.z, 0)
	s.handleMineCmd(p, "gather", gatherCmd(m.id, m.mine.t.task, m.mine.t.task2))
}

// errorsOf reads the codes of error_message (2).
func errorsOf(sent func(uint16) []sentCmd) []int64 {
	var out []int64
	for _, c := range sent(s2cErrorMessage) {
		v, ok := c.f.Int("code")
		if !ok && len(c.f) > 0 {
			v, _ = c.f.Int(c.f[0].K)
		}
		out = append(out, v)
	}
	return out
}

// TestGuildMines: ctrl knows the mines of guilds, who may gather them, the
// banquet comes and the boss of the guild lives and dies.
func TestGuildMines(t *testing.T) {
	s := exclusiveServer(t, "")
	sent := gateCmds(t, s)
	frames := ctrlFrames(t, s)
	s.leagueMinesUp()
	s.npcs.mu.Lock()
	s.npcs.activeSpawn(s.npcs.world(2), 281, true) // the banquet, as policy153.lua opens it
	s.npcs.mu.Unlock()
	s.npcFlush()
	spots := map[int32]int{}
	for _, m := range leagueCCs(t, frames(uproto.TypeCommonCommand)) {
		if m.P1 != 1 || m.P2 != 1 || len(m.Data) != 29 || m.Data[0] == 0 || int32(m.P1_64>>32) != s.cfg.LineID {
			t.Fatalf("%+v", m)
		}
		spots[int32(binary.LittleEndian.Uint32(m.Data[25:]))]++
	}
	if spots[5543] == 0 || spots[7223] == 0 || spots[7224] == 0 {
		t.Fatalf("guild mines told to ctrl: %v", spots)
	}

	const guild = 77
	p := exclusivePlayer(s, 1001, 60, 2, 0, 0, 0)
	try := func(tid uint32, want int64) *matter {
		t.Helper()
		m := mineOf(t, s, 2, tid)
		sent(s2cErrorMessage)
		gatherAt(s, p, m)
		e := errorsOf(sent)
		if want == 0 && len(e) != 0 || want != 0 && (len(e) != 1 || e[0] != want) {
			t.Fatalf("mine %d: errors %v, not %d", tid, e, want)
		}
		return m
	}
	try(5543, errMineNoLeague)
	p.info.LeagueId, p.info.LeagueCaste = guild, 5
	try(5543, errMineOwner)
	key := (&skillW{}).u32(1).i32(cdMapOwner + 3).i32(2).u32(2).u8(0).raw([]byte("4d")).b
	s.onCommonData(&uproto.CommonDataSync{Data: key})
	p.info.LeagueCaste = 1
	try(5543, errMineRank)
	p.info.LeagueCaste = 5

	answer := func(m *matter, ret int32) {
		t.Helper()
		waitFor(t, "ctrl asked", func() bool {
			st := s.mineSt()
			st.mu.Lock()
			defer st.mu.Unlock()
			g := st.gathers[p.RoleID]
			return g != nil && g.asked
		})
		l := leagueCCs(t, frames(uproto.TypeCommonCommand))
		if len(l) != 1 || l[0].P1 != 0 || l[0].P2 != int32(m.mine.tid) || l[0].P1_64 != p.RoleID || l[0].P2_64 != m.id {
			t.Fatalf("question to ctrl: %+v", l)
		}
		l[0].Cmd, l[0].P2 = commonLeagueActRe, ret
		s.onCommonCommand(&l[0])
	}
	count := func(f func(o *NPC) bool) (n int) {
		s.npcs.mu.Lock()
		defer s.npcs.mu.Unlock()
		for _, o := range s.npcs.world(2).npcs {
			n += b2i(f(o))
		}
		return n
	}
	host := func(o *NPC) bool { return o.TID == 5885 }
	m := try(5543, 0)
	before := count(host)
	answer(m, 0)
	waitFor(t, "banquet", func() bool { return count(host) > before })
	l := leagueCCs(t, frames(uproto.TypeCommonCommand))
	if len(l) < 1 || l[0].P1 != 1 || l[0].P2 != 2 || len(l[0].Data) != 20 || int64(binary.LittleEndian.Uint64(l[0].Data)) != guild {
		t.Fatalf("banquet told to ctrl: %+v", l)
	}

	m = try(7223, 0)
	answer(m, 4) // too few points
	if e := errorsOf(sent); len(e) != 1 || e[0] != 132 || s.gatherOf(p.RoleID) != nil || m.mine.busy != 0 {
		t.Fatalf("refused by ctrl: %v", e)
	}
	try(7223, 0)
	answer(m, 0)
	boss := func(o *NPC) bool { return o.call != nil && o.call.league == guild }
	waitFor(t, "boss", func() bool { return count(boss) == 1 })
	status := func() (out []uproto.GLeagueBossStatus) {
		for _, b := range frames(uproto.TypeGLeagueBossStatus) {
			var m uproto.GLeagueBossStatus
			_ = m.Decode(gnet.NewReader(b))
			out = append(out, m)
		}
		return out
	}
	if b := status(); len(b) != 1 || b[0].BossStatus != 1 || b[0].BossTid != 7226 || b[0].LeagueID != guild || b[0].Roleid != p.RoleID || b[0].MapTid != 2 {
		t.Fatalf("boss status %+v", b)
	}
	var id int64
	s.npcs.mu.Lock()
	for _, o := range s.npcs.world(2).npcs {
		if boss(o) {
			id = o.ID
			if o.Level != p.Level || o.MaxHP < 1000000 || o.cb.raw == nil {
				t.Errorf("boss of level %d with %d HP", o.Level, o.MaxHP)
			}
			if in := npcInfo(o); in["idSummonedLeague"] != int64(guild) {
				t.Errorf("npc info %v", in)
			}
		}
	}
	s.npcs.mu.Unlock()
	s.npcDie(id, p.RoleID)
	if b := status(); len(b) != 1 || b[0].BossStatus != 0 || b[0].LeagueID != guild {
		t.Fatalf("boss status at its death %+v", b)
	}
}

// TestMineShared: what many players gather at once, how often, and what ends a
// gathering.
func TestMineShared(t *testing.T) {
	s := exclusiveServer(t, "")
	sent := gateCmds(t, s)
	a, b := exclusivePlayer(s, 1001, 60, 7, 0, 0, 0), exclusivePlayer(s, 1002, 60, 7, 0, 0, 0)
	s.ensureMines(7)
	m := mineOf(t, s, 7, 733) // many players, without end
	gatherAt(s, a, m)
	gatherAt(s, b, m)
	if s.gatherOf(a.RoleID) == nil || s.gatherOf(b.RoleID) == nil {
		t.Fatalf("two players at a shared mine: %v", errorsOf(sent))
	}
	s.gatherHit(a.RoleID) // uninterruptable
	waitFor(t, "both", func() bool { return s.Stats()["mine.gathered"] == 2 })
	if m.gone || m.mine.left < 1000 {
		t.Fatal("a mine without end is gone")
	}

	s.ensureMines(54)
	m = mineOf(t, s, 54, 5401) // one player
	gatherAt(s, a, m)
	if c := sent(s2cMineStatus); len(c) == 0 {
		t.Fatal("no mine_status_notify")
	}
	sent(s2cErrorMessage)
	gatherAt(s, b, m)
	if e := errorsOf(sent); len(e) != 1 || e[0] != errMineBusy {
		t.Fatalf("busy mine: %v", e)
	}
	s.gatherHit(a.RoleID)
	if s.gatherOf(a.RoleID) != nil || len(sent(s2cGatherStop)) == 0 {
		t.Fatal("a hit does not end it")
	}
	gatherAt(s, b, m)
	s.world.move(b, 54, m.x+20, m.y, m.z, 0)
	s.gatherMoved(b)
	if s.gatherOf(b.RoleID) != nil {
		t.Fatal("going away does not end it")
	}
	gatherAt(s, a, m)
	waitFor(t, "gathered", func() bool { return s.Stats()["mine.gathered"] == 3 })
	waitFor(t, "the end of the mine", func() bool {
		st := s.rewardSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		return m.gone
	})
}

// TestMineSkill: a mine of world 54 casts a rune at the player; its buff opens
// a mine that needs it and closes one that forbids it.
func TestMineSkill(t *testing.T) {
	bin := os.Getenv("GOGS_SKILLHOST")
	if bin == "" {
		t.Skip("GOGS_SKILLHOST not set")
	}
	ask := make(buffAsker, 1)
	s := exclusiveServer(t, bin, ask.hook)
	p := exclusivePlayer(s, 1001, 60, 54, 0, 0, 0)
	s.combatEnter(p)
	waitFor(t, "player props", func() bool { a, ok := s.combat.actor(1001); return ok && a.known && a.maxHP > 0 })
	s.ensureMines(54)
	fire := mineOf(t, s, 54, 7985)
	if fire.mine.t.need != 600 {
		t.Fatal("need_buff", fire.mine.t.need)
	}
	fire.mine.t.need = 443 // what the rune 761 of the mine 5401 gives
	gatherAt(s, p, fire)
	waitFor(t, "no buff", func() bool { return s.Stats()["mine.stop.buff"] == 1 })
	gatherAt(s, p, mineOf(t, s, 54, 5401))
	waitFor(t, "gathered", func() bool { return s.Stats()["mine.gathered"] == 1 })
	waitFor(t, "buff", func() bool { return ask.level(t, s, 1001, 443) > 0 })
	// the ore calls the prospecting machine that follows him (cart.go)
	waitFor(t, "the machine", func() bool { return s.otherState(p)["followingId"] == uint32(5536) })
	if s.otherState(p)["state"].(uint64)&stateCart == 0 {
		t.Fatal("no state of the cart")
	}
	fire.mine.t.need, fire.mine.t.excl = 0, 443
	gatherAt(s, p, fire)
	waitFor(t, "forbidden buff", func() bool { return s.Stats()["mine.stop.buff"] == 2 })
	fire.mine.t.need, fire.mine.t.excl = 443, 0
	gatherAt(s, p, fire)
	waitFor(t, "gathered with the buff", func() bool { return s.Stats()["mine.gathered"] == 2 })
}

func TestMineShareInTeam(t *testing.T) {
	raw := make([]byte, 396)
	binary.LittleEndian.PutUint32(raw[336:], 1) // is_share_in_team
	binary.LittleEndian.PutUint32(raw[340:], 3) // player_max_share_num
	tmpl := readMineTmpl(raw)
	if !tmpl.shareInTeam || tmpl.maxShare != 3 {
		t.Fatalf("readMineTmpl share=%v max=%d", tmpl.shareInTeam, tmpl.maxShare)
	}

	s := New(DefaultConfig())
	s.combat = &combatSys{s: s, actors: map[int64]*combatActor{}}
	add := func(id int64, world int32, x, z float32, dead bool) *Player {
		p := &Player{RoleID: id, WorldTid: world, X: x, Z: z, info: &roleData{}, visible: map[int64]bool{}}
		s.world.add(p)
		s.teamSt().mu.Lock()
		s.teamSt().of[id] = 100
		s.teamSt().mu.Unlock()
		if dead {
			s.combat.mu.Lock()
			s.combat.actors[id] = &combatActor{known: true, dead: true}
			s.combat.mu.Unlock()
		}
		return p
	}
	gatherer := add(1, 2, 0, 0, false)
	add(2, 2, 5, 0, false)    // eligible
	add(3, 2, 500, 0, false)  // too far
	add(4, 2, 2, 0, true)     // dead
	add(5, 3, 0, 0, false)    // different world
	add(6, 2, 3, 0, false)    // eligible
	add(7, 2, 4, 0, false)    // eligible, capped out by maxShare=3

	m := &matter{world: 2, x: 0, z: 0, mine: &mineObj{t: tmpl}}
	targets := s.mineShareTargets(gatherer, m)
	if len(targets) != 3 || targets[0].RoleID != 1 || targets[1].RoleID != 2 || targets[2].RoleID != 6 {
		ids := make([]int64, len(targets))
		for i, p := range targets {
			ids[i] = p.RoleID
		}
		t.Fatalf("got share targets %v, want [1 2 6]", ids)
	}

	// Without is_share_in_team only gatherer receives drops.
	m.mine.t.shareInTeam = false
	targets = s.mineShareTargets(gatherer, m)
	if len(targets) != 1 || targets[0].RoleID != 1 {
		t.Fatalf("non-shared mine returned %d targets", len(targets))
	}
}

// TestMineHeight: the sphere of the random teleport (5115) of the Purgatory
// has a fixed place on the ground and a height offset of 1 m (BoxPosGen adds
// it for a point too); the ore lies on the ground.
func TestMineHeight(t *testing.T) {
	s := exclusiveServer(t, "")
	s.ensureMines(9)
	m := mineOf(t, s, 9, 5115)
	h, ok := s.npcs.groundY(9, m.x, m.z)
	if !ok || m.y < h+0.9 || m.y > h+1.1 {
		t.Fatalf("y %.2f, ground %.2f %v", m.y, h, ok)
	}
}
