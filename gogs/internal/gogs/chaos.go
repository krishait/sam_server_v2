package gogs

import (
	"log"
	"math/rand"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// chaos.go: the chaos war (platform type 3, gs ChaosWarManager,
// ChaosWarWorldImpl, ChaosWarPlayerImpl; DYNAMIC_INSTANCE_CONFIG type 8 with a
// CHAOS_WAR_CONFIG): everybody against everybody until one is left.
//
// It is a battle (battle.go) with other rules: a battleField with chaos set and
// all the players on one list. The central ctrl asks for it with the rpc
// InstanceCreate (From 1, platform 3) and lets the players in with login type
// 23. Against a battlefield:
//
//   - everybody starts at a marker of his own; the first enter costs the item
//     of the template, nobody comes back in;
//   - no sides: skillhost gets a faction whose enemies include itself, the
//     client takes everybody for an enemy on this map anyway;
//   - no revival. Who dies gets the place he has: how many were still in the
//     war, him included (chaos_war_info to all), the award of that place
//     (chaos_war_result) and goes home after 8 s. A lost connection is a death
//     nobody caused, for half of the award;
//   - the war ends when one player is left on the map, he has the first place,
//     or at the end of last_seconds without an award for those who are left;
//   - no leaving by the button.
//
// The first item of the award (chaos_war_item) has a limit for one day. gs
// counts it in RoleDetail.SacrificeData; growthhost runs the original code for
// it and gives the items (call 20).
//
// The rest is on the map: the monster 7265 with the script policy32.lua picks
// the zone that stays safe, opens the mines of the three phases and the zones
// that hurt (spawner.go, mobscript.go). The mines give chaos elements (mine.go):
// a skill cast on the player for each, up to a number; who dies leaves mines
// with all he had.

const (
	platformChaos  = 3
	loginChaos     = 23
	instTypeChaos  = 8
	chaosWorldType = 6 // gs.conf type, WorldType of the messages
	chaosHomeSecs  = 8

	chaosOut = 0xff // battlePlayer.place: not there (yet, or any more)

	// the faction of the players in skillhost: as always for the monsters, and
	// a bit of its own that is its own enemy
	chaosFaction = 1 << 31

	chaosDropRange = 4
)

// chaosCfg is CHAOS_WAR_CONFIG.
type chaosCfg struct {
	id, item int32
	awards   [5]chaosAward
}

type chaosAward struct{ upTo, num, item2, num2 int32 }

// chaosCfgOf is the chaos war of an instance template (nil: none).
func (s *Server) chaosCfgOf(t *instTempl) *chaosCfg {
	e := s.elements()
	if e == nil || t == nil || t.typ != instTypeChaos || t.mapTid <= 0 {
		return nil
	}
	if v, ok := s.battles.Load(-t.id); ok {
		return v.(*chaosCfg)
	}
	c := chaosCfgFrom(e, t.id)
	s.battles.Store(-t.id, c)
	return c
}

func chaosCfgFrom(e *gamedata.Elements, tid int32) *chaosCfg {
	for _, id := range e.IDs(e.Schema.DataType("CHAOS_WAR_CONFIG")) {
		r, err := e.GetByName("CHAOS_WAR_CONFIG", id)
		if err != nil || len(r.Raw) < 100 || int32(le32(r.Raw, 8)) != tid {
			continue
		}
		g := func(off int) int32 { return int32(le32(r.Raw, off)) }
		c := &chaosCfg{id: int32(id), item: g(12)}
		for i := range c.awards {
			o := 20 + 16*i
			c.awards[i] = chaosAward{g(o), g(o + 4), g(o + 8), g(o + 12)}
		}
		return c
	}
	return nil
}

// award is GetAwardIdx and what CalculateAward makes of it.
func (c *chaosCfg) award(place int, half bool) (a chaosAward) {
	for _, a = range c.awards {
		if place > 0 && int(a.upTo) >= place {
			if half {
				a.num, a.num2 = a.num/2, a.num2/2
			}
			return a
		}
	}
	return chaosAward{}
}

// chaosTempls is every chaos war this line can make.
func (s *Server) chaosTempls() []*instTempl {
	return s.instTempls(func(t *instTempl) bool { return s.chaosCfgOf(t) != nil })
}

// chaosCreate is ChaosWarManager::CreateChaosWar; 0 = not possible.
func (s *Server) chaosCreate(m *uproto.InstanceCreateReq) uint32 {
	t := s.instTemplOf(m.TID)
	cfg := s.chaosCfgOf(t)
	if s.npcs == nil || cfg == nil || len(m.RoleList) == 0 {
		log.Printf("gogs: chaos war %d: no chaos war %d here", m.CreatorID, m.TID)
		return 0
	}
	f := newBattleField(&battleCfg{id: t.id, prepare: t.prepare}, int(t.maxTeam), [2][]uproto.InstanceRoleInfo{m.RoleList})
	f.chaos = cfg
	for i, k := range rand.Perm(len(f.order)) { // InitFaction: markers by chance
		f.players[f.order[i]].seat = k
		f.players[f.order[i]].place = chaosOut
	}
	id := s.battleMake(t, f)
	if id == 0 {
		return 0
	}
	st := s.instSt()
	st.mu.Lock()
	inst := st.byID[id]
	st.mu.Unlock()
	if inst != nil {
		s.npcs.mu.Lock()
		if w := s.npcs.worlds[inst.key]; w != nil {
			s.npcs.chaosAwake(w)
		}
		s.npcs.mu.Unlock()
	}
	s.count("chaos.created")
	log.Printf("gogs: chaos war %d: instance %d (tid %d, map %d), %d players", m.CreatorID, id, t.id, t.mapTid, len(f.order))
	return id
}

// chaosAwake keeps the monster with the script of the zones thinking. gs gives a
// monster with nobody near one heartbeat in 30 s, and the timers of a script
// count heartbeats: with few players on this big map the zones would come half
// an hour late or never. Caller holds n.mu.
func (n *npcSystem) chaosAwake(w *npcWorld) {
	for _, o := range w.npcs {
		if n.tmpl(o.TID, false).roleInWar == roleCommander {
			o.awake = n.now().Add(24 * time.Hour)
		}
	}
}

// chaosEntry is the marker of a player (GetEntryPosition).
func (s *Server) chaosEntry(inst *instWorld, seat int) (float32, float32, float32, uint8, bool) {
	n := s.npcs
	n.mu.Lock()
	defer n.mu.Unlock()
	iw := n.insts[inst.key]
	if iw == nil || len(iw.entries) == 0 {
		return 0, 0, 0, 0, false
	}
	// the markers in a random order of this war
	e := iw.entries[rand.New(rand.NewSource(int64(inst.id))).Perm(len(iw.entries))[seat%len(iw.entries)]]
	return e.x, e.y, e.z, e.dir, true
}

// chaosLogin is the part of instLogin for the chaos war
// (ChaosWarPlayerImpl::PlayerEnterWorld).
func (s *Server) chaosLogin(p *Player, inst *instWorld) {
	st := s.instSt()
	t := inst.t
	st.mu.Lock()
	b := inst.battle.players[p.RoleID]
	again := b.entered
	b.entered = true
	if b.place == chaosOut && !again {
		b.place = 0
	}
	if again { // out at once
		pl := inst.players[p.RoleID]
		pl.kick, pl.reason = 1, battleLost
	}
	st.mu.Unlock()
	if x, y, z, dir, ok := s.chaosEntry(inst, b.seat); ok {
		p.X, p.Y, p.Z, p.Dir = x, y, z, dir
	}
	p.info.Detail.Hp, p.info.Detail.Mp = 0, 0
	if again {
		return
	}
	if t.itemID > 0 && t.itemNeed > 0 {
		bag := s.bagOf(p)
		bag.mu.Lock()
		have := bag.itemCount(t.itemID)
		bag.mu.Unlock()
		if have < int64(t.itemNeed) {
			st.mu.Lock()
			if pl := inst.players[p.RoleID]; pl != nil {
				pl.enterErr, pl.reason = errInstItem, -1
			}
			st.mu.Unlock()
			return
		}
		s.takeItem(p, t.itemID, int64(t.itemCost), dropTypeUse, int64(t.id))
	}
	if t.firstTask != 0 {
		go s.instGiveTasks(p, t.firstTask)
	}
	s.count("chaos.entered")
}

// chaosPlace is the place of who goes out now: how many are in, him included.
func (f *battleField) chaosPlace(b *battlePlayer) int {
	n := 0
	for _, o := range f.players {
		n += b2i(o.place == 0)
	}
	b.place = uint8(n)
	return n
}

// chaosGone: the player is not on the map any more (OnPlayerLeave).
func (f *battleField) chaosGone(role int64) {
	if b := f.players[role]; f.chaos != nil && b != nil && b.place == 0 {
		b.place = chaosOut
	}
}

// chaosFell is OnPlayerKilled: a player is out of the war, killed by a player
// (else 0) or, lost, by his connection.
func (s *Server) chaosFell(p *Player, inst *instWorld, killer int64, lost bool) {
	f := inst.battle
	st := s.instSt()
	st.mu.Lock()
	b := f.players[p.RoleID]
	if b == nil || b.place != 0 || b.awarded || f.status >= battleDone || (!lost && f.status != battleOpen) {
		st.mu.Unlock()
		return
	}
	place := f.chaosPlace(b)
	b.awarded = true
	msg := chaosInfoMsg(b, f.players[killer], place)
	var to []int64
	if f.status == battleOpen {
		for r := range inst.players {
			to = append(to, r)
		}
	}
	left := 0
	for _, o := range f.players {
		left += b2i(o.place == 0)
	}
	st.mu.Unlock()
	for _, r := range to {
		if o := s.world.Get(r); o != nil {
			s.sendCmd(o, "chaos_war_info", msg)
		}
	}
	s.count("chaos.fallen")
	log.Printf("gogs: chaos war %d: role %d is out at place %d, killed by %d, connection lost: %v, %d left", inst.id, p.RoleID, place, killer, lost, left)
	s.chaosDrop(p)
	if lost {
		s.chaosAward(p, inst, place, true)
		return
	}
	go func() { // growthhost takes its time
		s.chaosAward(p, inst, place, false)
		st.mu.Lock()
		if pl := inst.players[p.RoleID]; pl != nil && pl.leaving == 0 && pl.kick <= 0 {
			pl.kick, pl.reason, pl.resultOK = chaosHomeSecs, battleLost, true
		}
		st.mu.Unlock()
		s.invSend(p, newPkt(s2cInstLeaveTime).i32(chaosHomeSecs).i32(battleLost))
	}()
}

// chaosLost: the player leaves the line without being sent home
// (ChaosWarPlayerImpl::OnDisconnect). Before the role is saved.
func (s *Server) chaosLost(p *Player) {
	inst, f := s.battleOf(p.RoleID)
	if f != nil && f.birth != nil {
		s.birthLost(p, inst) // birth.go
		return
	}
	if f == nil || f.chaos == nil {
		return
	}
	st := s.instSt()
	st.mu.Lock()
	pl := inst.players[p.RoleID]
	sent := pl == nil || pl.leaving > 0 || pl.enterErr != 0
	st.mu.Unlock()
	if !sent {
		s.chaosFell(p, inst, 0, true)
	}
}

// chaosAward is DoChaosWarAward: the items of the place and what it was.
func (s *Server) chaosAward(p *Player, inst *instWorld, place int, half bool) {
	c := inst.battle.chaos
	a := c.award(place, half)
	got, left := int32(0), int32(0)
	if s.growth != nil && p.info != nil {
		r := s.growOf(p)
		r.mu.Lock()
		if res := s.growRunLocked(p, r, "the award of the chaos war", growProps,
			growStep{kind: 1, data: (&skillW{}).u8(20).i32(c.id).i32(inst.t.id).i32(c.item).i32(a.num).i32(a.item2).i32(a.num2).b},
			growStep{kind: 1, data: (&skillW{}).u8(21).i32(c.id).b}); res != nil && len(res.results) >= 2 {
			got, left = res.results[0], res.results[1]
			s.growSend(p, res.packets)
			s.growAfter(p, r, res)
		}
		r.mu.Unlock()
	}
	s.sendCmd(p, "chaos_war_result", map[string]any{"roleid": p.RoleID, "rank": place, "item_tid1": c.item, "item_num1": got,
		"item_remain_num1": left, "item_tid2": a.item2, "item_num2": a.num2})
	s.count("chaos.awarded")
	log.Printf("gogs: chaos war %d: role %d: place %d, item %d x %d (%d more today), item %d x %d", inst.id, p.RoleID, place,
		c.item, got, left, a.item2, a.num2)
}

// chaosWinner is who is alone on the map; he gets the first place. Caller holds
// instState.mu. 0: nobody.
func (f *battleField) chaosWinner(inst *instWorld) int64 {
	if len(inst.players) != 1 {
		return 0
	}
	for role := range inst.players {
		if b := f.players[role]; b.place == 0 && !b.awarded {
			f.chaosPlace(b)
			b.awarded = true
			return role
		}
	}
	return 0
}

func chaosInfoMsg(v, k *battlePlayer, place int) map[string]any {
	m := v.fields()
	m["rank"], m["roleId_2"] = place, int64(0)
	if k != nil {
		i := &k.info
		m["roleId_2"], m["array2"], m["level_2"], m["prof_2"], m["gender_2"], m["src_serverId_2"] = i.Roleid, i.Name, i.Level, i.Prof, i.Gender, i.SrcClusterID
	}
	return m
}

// chaosSide tells skillhost that everybody is an enemy.
func (s *Server) chaosSide(role int64, first bool) {
	n := s.npcs
	n.mu.Lock()
	enemies := n.factionEnemies(playerFaction)
	n.mu.Unlock()
	s.combat.link.send(0x29, (&skillW{}).i64(role).u32(playerFaction|chaosFaction).u32(enemies|chaosFaction).i32(0).i32(0).i32(0).
		i32(0).i32(0).u8(uint8(b2i(first))))
}

// ---- chaos elements ----

// chaosMine is GetMineTidByChaosTid: the mine that gives an element.
func (s *Server) chaosMine(element uint32) uint32 {
	ms := s.mineSt()
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if ms.chaosMines == nil && s.npcs != nil && s.npcs.elems != nil {
		ms.chaosMines = map[uint32]uint32{}
		e := s.npcs.elems
		for _, id := range e.IDs(e.Schema.DataType("MINE_CONFIG")) {
			if r, err := e.GetByName("MINE_CONFIG", id); err == nil {
				if c := readMineTmpl(r.Raw).chaos; c != 0 && ms.chaosMines[c] == 0 {
					ms.chaosMines[c] = id
				}
			}
		}
	}
	return ms.chaosMines[element]
}

// chaosDrop is DropChaosElement: mines with all the elements the player had.
func (s *Server) chaosDrop(p *Player) {
	ms := s.mineSt()
	ms.mu.Lock()
	had := ms.chaos[p.RoleID]
	delete(ms.chaos, p.RoleID)
	ms.mu.Unlock()
	v := s.world.snap(p)
	for id, num := range had {
		tid := s.chaosMine(id)
		if tid == 0 {
			continue
		}
		t := s.mineTmpl(tid)
		for ; t.ok && num > 0; num-- {
			s.npcs.mu.Lock()
			x, z := s.npcs.near(v.X, v.Z, chaosDropRange)
			s.npcs.mu.Unlock()
			y := v.Y
			if h, ok := s.npcs.groundY(v.WorldTid, x, z); ok {
				y = h
			}
			s.addMine(&matter{world: v.WorldTid, x: x, y: y, z: z, dir: uint8(rand.Intn(256)),
				mine: &mineObj{tid: tid, t: t, born: s.npcs.now()}})
			s.count("chaos.element_dropped")
		}
	}
}
