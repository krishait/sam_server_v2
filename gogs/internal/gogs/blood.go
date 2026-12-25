package gogs

import (
	"cmp"
	"encoding/binary"
	"log"
	"maps"
	"math"
	"math/rand"
	"slices"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// blood.go: the blood arena (platform type 4, gs BloodManager, BloodWorldImpl,
// BloodPlayerImpl, client UEBloodArenaMan; DYNAMIC_INSTANCE_CONFIG type 10 with
// a BLOOD_CONFIG: 9681).
//
// The own ctrl brings three players together and asks for the arena with the
// rpc InstanceCreate (From 1, platform 4); Param has the defenders, 45 random
// ranks of the ranked arena (InfoForPVPLadder). The three fight eight sections
// of three defenders each, one tick a second:
//
//	prepare (15 s or until everybody is there; who is missing is named and the
//	arena closes) -> start (5 s, blood_start, the defenders appear, everybody
//	is sealed) -> open (until the defenders or the players are dead) -> choose
//	(25 s or until all are ready: a buff for tokens and crystals) -> start ...
//	-> finish (sealed, blood_result) -> closing (20 s, everybody goes home).
//
// The fights and the choosing have last_seconds together. 9681 is open on
// Tuesday, Thursday and Saturday from 05:00 to midnight (instance_time.go).
//
// A defender is a monster with the looks and the skills of the player at that
// rank (ladder.go shadowOf) or of the robot, but its HP, damage and defense are
// those of one of the three, times the percents of the section
// (ObjectInterface::SetOverrideMaxHp ...). The first defender goes by the first
// of the players by role id, and so on.
//
// A passed section gives tokens by how many are alive, HP back, the dead come
// back to life; its award once a day (PlayerBlood keeps the sections, growthhost
// call 22). blood_wipeout and the reset of the day are run by growthhost, too.
//
// The price of a buff is the one of the config; gs takes what the client says.

const (
	platformBlood  = 4
	instTypeBlood  = 10
	bloodWorldType = 8 // gs.conf type, WorldType of the messages

	bloodChoose     = 2 // battleField.status between battleStart and battleOpen
	bloodChooseSecs = 25
	bloodFoes       = 3 // of a section; the packets have places for three players, too
	bloodOffers     = 4 // cumulative buffs to choose from, and one of the others

	bloodSealBuff = 0x357
	bloodRestBuff = 0x358 // with the award of a section

	cashBuyBlood = 0x34 // CASH_CHANGE_REASON
)

// bloodOpenBuffs is what a player gets when a section opens (message 0xbc).
var bloodOpenBuffs = []uint16{ladderBuffAtk, 0x1c, 0x34b, 0x1a, 0x34c, 0x1b, 0x1d, 0x34e, 0x29e, 0x34d}

// bloodCfg is BLOOD_CONFIG with its BLOOD_SECTION_CONFIGs.
type bloodCfg struct {
	id, cashPerToken    int32
	reviveHP, recoverHP int32     // percent, after a section
	fighters            [6]uint32 // the copies of players by profession
	robots              map[uint32]uint32
	robotIDs            []uint32
	sections            []*bloodSection
}

type bloodSection struct {
	tokens       [bloodFoes]int32 // by how many are alive
	dmg, def, hp int32            // percent
	awards       []bloodAward
	buffs, once  []bloodBuff // the ones that add up; the ones for one section
}

type bloodAward struct{ kind, item, num int32 } // kind 0 item, 1 money

type bloodBuff struct{ id, weight, price int32 }

// bloodCfgOf is the blood arena of an instance template (nil: none).
func (s *Server) bloodCfgOf(t *instTempl) *bloodCfg {
	e := s.elements()
	if e == nil || t == nil || t.typ != instTypeBlood || t.mapTid <= 0 {
		return nil
	}
	if v, ok := s.battles.Load(-t.id); ok {
		return v.(*bloodCfg)
	}
	c := bloodCfgFrom(e, t.id)
	s.battles.Store(-t.id, c)
	return c
}

func bloodCfgFrom(e *gamedata.Elements, tid int32) *bloodCfg {
	for _, id := range e.IDs(e.Schema.DataType("BLOOD_CONFIG")) {
		r, err := e.GetByName("BLOOD_CONFIG", id)
		if err != nil || len(r.Raw) < 448 || int32(le32(r.Raw, 8)) != tid {
			continue
		}
		g := func(off int) int32 { return int32(le32(r.Raw, off)) }
		c := &bloodCfg{id: int32(id), cashPerToken: g(12), reviveHP: g(16), recoverHP: g(20), robots: map[uint32]uint32{}}
		for i := range c.fighters {
			c.fighters[i] = uint32(g(24 + 4*i))
		}
		for i := range 30 {
			if shadow, npc := uint32(g(48+4*i)), uint32(g(168+4*i)); shadow != 0 && npc != 0 {
				c.robots[shadow] = npc
				c.robotIDs = append(c.robotIDs, shadow)
			}
		}
		for i := range min(int(g(412)), 8) {
			sec := bloodSectionFrom(e, uint32(g(416+4*i)))
			if sec == nil {
				return nil
			}
			c.sections = append(c.sections, sec)
		}
		if len(c.sections) == 0 || len(c.robotIDs) == 0 {
			return nil
		}
		return c
	}
	return nil
}

func bloodSectionFrom(e *gamedata.Elements, id uint32) *bloodSection {
	r, err := e.GetByName("BLOOD_SECTION_CONFIG", id)
	if err != nil || len(r.Raw) < 336 {
		return nil
	}
	g := func(off int) int32 { return int32(le32(r.Raw, off)) }
	c := &bloodSection{tokens: [bloodFoes]int32{g(8), g(12), g(16)}, dmg: g(20), def: g(24), hp: g(28)}
	for i := range min(int(g(36)), 4) {
		o := 40 + 12*i
		c.awards = append(c.awards, bloodAward{g(o), g(o + 4), g(o + 8)})
	}
	buffs := func(n, off int) (l []bloodBuff) {
		for i := range min(n, 10) {
			o := off + 12*i
			if b := (bloodBuff{g(o), g(o + 4), g(o + 8)}); b.id > 0 && b.weight > 0 {
				l = append(l, b)
			}
		}
		return l
	}
	c.buffs, c.once = buffs(int(g(88)), 96), buffs(int(g(92)), 216)
	return c
}

// fightStats are the values of a player the defenders are made of
// (Game::QueryObject), or those of a defender.
type fightStats struct{ hp, high, low, def, fight int32 }

// statsOf reads them from an active_prop.
func statsOf(props []byte) fightStats {
	if len(props) != growPropSize {
		return fightStats{}
	}
	g := func(off int) int32 { return int32(le32(props, off)) }
	return fightStats{hp: g(404), low: g(640), high: g(644), def: g(648)}
}

func percent(v int64, per int32) int32 {
	return int32(min(max(v*int64(per)/100, 0), math.MaxInt32))
}

// power is what a defender of the section has against such a player.
func (c *bloodSection) power(p fightStats) fightStats {
	return fightStats{hp: max(percent(int64(p.hp), c.hp), 1), high: p.def + percent(int64(p.high-p.def), c.dmg),
		low: p.def + percent(int64(p.low-p.def), c.dmg), def: percent(int64(p.def), c.def), fight: c.fight(p)}
}

// fight is the fight value the client shows for it.
func (c *bloodSection) fight(p fightStats) int32 {
	more := func(v, per int32, k float64) float64 { return float64(int64(per-100)*int64(v)) / 100 * k }
	return int32(max(float64(p.fight)+more(p.high, c.dmg, 5)+more(p.def, c.def, 15)+more(p.hp, c.hp, 0.3), 0))
}

// offer is GenRandomBuff: four different buffs that add up and one of the
// others, by weight.
func (c *bloodSection) offer() (o [bloodOffers + 1]bloodBuff) {
	pick := func(l []bloodBuff, to []bloodBuff) {
		l = slices.Clone(l)
		for i := range to {
			sum := int32(0)
			for _, b := range l {
				sum += b.weight
			}
			if sum <= 0 {
				return
			}
			k, at := rand.Int31n(sum), 0
			for k >= l[at].weight {
				k -= l[at].weight
				at++
			}
			to[i] = l[at]
			l = slices.Delete(l, at, at+1)
		}
	}
	pick(c.buffs, o[:bloodOffers])
	pick(c.once, o[bloodOffers:])
	return o
}

// bloodFight is the BloodWorldImpl part of a battleField. Guarded by instState.mu.
type bloodFight struct {
	cfg       *bloodCfg
	defenders []uproto.InfoForPVPLadder // three of each section
	copies    []*shadowOf               // of the players among them, as growthhost makes them
	section   int                       // the one that is or was fought, from 1
	passed    int
	left      int // seconds
	foes      map[int64]*bloodFoe
	ready     map[int64]bool
}

type bloodFoe struct {
	i    int // in defenders
	tid  uint32
	dead bool
}

// bloodPlayer is its player_blood_info; the kills and deaths are in battlePlayer.
type bloodPlayer struct {
	stats  fightStats
	tokens int32
	pass   int64 // bits of the sections
	offer  [bloodOffers + 1]bloodBuff
	bought int  // the last section a buff was bought for
	fell   bool // in this section, a new login does not change it
}

// bloodTempls is every blood arena this line can make.
func (s *Server) bloodTempls() []*instTempl {
	if s.growth == nil { // the copies of the players and the awards
		return nil
	}
	return s.instTempls(func(t *instTempl) bool { return s.bloodCfgOf(t) != nil })
}

// bloodDefenders reads what ctrl sends: a compact count and the infos. Robots
// take the places of the ones that are missing (SetDefenderWithoutDB).
func (c *bloodCfg) bloodDefenders(param []byte) []uproto.InfoForPVPLadder {
	need := bloodFoes * len(c.sections)
	var l []uproto.InfoForPVPLadder
	if r := gnet.NewReader(param); len(param) > 0 {
		for n := r.CompactUint(); n > 0 && len(l) < need && r.Err() == nil; n-- {
			var i uproto.InfoForPVPLadder
			if i.Decode(r) != nil {
				break
			}
			if ladderRobot(i.Roleid) || i.Level > 0 {
				l = append(l, i)
			}
		}
	}
	for n := len(l); len(l) < need; {
		l = append(l, uproto.InfoForPVPLadder{Roleid: int64(ladderNpcFlag+len(l)-n)<<32 | int64(c.robotIDs[rand.Intn(len(c.robotIDs))])})
	}
	return l
}

// monster is the NPC of a defender.
func (c *bloodCfg) monster(d *uproto.InfoForPVPLadder) uint32 {
	if ladderRobot(d.Roleid) {
		if tid := c.robots[uint32(uint64(d.Roleid))]; tid != 0 {
			return tid
		}
		return c.robots[c.robotIDs[0]]
	}
	i := int(d.Prof) - 1
	if i < 0 || i >= len(c.fighters) {
		i = 1
	}
	return c.fighters[i]
}

// bloodCreate is BloodManager::CreateInstanceInGS; 0 = not possible.
func (s *Server) bloodCreate(m *uproto.InstanceCreateReq) uint32 {
	t := s.instTemplOf(m.TID)
	cfg := s.bloodCfgOf(t)
	if s.npcs == nil || s.growth == nil || cfg == nil || len(m.RoleList) == 0 {
		log.Printf("gogs: blood arena: no such arena %d here", m.TID)
		return 0
	}
	f := newBattleField(&battleCfg{id: t.id, prepare: t.prepare}, int(t.maxTeam), [2][]uproto.InstanceRoleInfo{m.RoleList})
	slices.Sort(f.order)
	b := &bloodFight{cfg: cfg, defenders: cfg.bloodDefenders(m.Param), left: int(t.lastSecs), ready: map[int64]bool{}}
	b.copies = make([]*shadowOf, len(b.defenders))
	f.blood, f.teams = b, [2]int64{m.TeamID}
	id := s.battleMake(t, f)
	if id == 0 {
		return 0
	}
	go s.bloodCopies(f)
	s.count("blood.created")
	log.Printf("gogs: blood arena: instance %d (tid %d, map %d), team %d, %d players", id, t.id, t.mapTid, m.TeamID, len(f.order))
	return id
}

// bloodCopies makes the copies of the players among the defenders, in the order
// they are needed.
func (s *Server) bloodCopies(f *battleField) {
	b, st := f.blood, s.instSt()
	for i := range b.defenders {
		if ladderRobot(b.defenders[i].Roleid) {
			continue
		}
		sh, err := s.shadowFrom(&b.defenders[i])
		if err != nil {
			log.Printf("gogs: blood arena: defender %d: %v", b.defenders[i].Roleid, err)
		}
		st.mu.Lock()
		b.copies[i] = sh
		over := f.status >= battleDone
		st.mu.Unlock()
		if over {
			return
		}
	}
}

// ---- going in ----

// bloodEntry is GetEntryPosition: of the players (0) or the defenders (1).
func (s *Server) bloodEntry(inst *instWorld, side int) (x, y, z float32, dir uint8, ok bool) {
	n := s.npcs
	n.mu.Lock()
	defer n.mu.Unlock()
	iw := n.insts[inst.key]
	if iw == nil {
		return 0, 0, 0, 0, false
	}
	at, dir, ok := iw.entry, iw.entryDir, iw.hasEntry
	if side == 1 {
		at, dir, ok = iw.foe, iw.foeDir, iw.hasFoe
	}
	return at[0] + rand.Float32()*2, at[1], at[2] + rand.Float32()*2, dir, ok
}

// bloodLogin is the part of instLogin for it (BloodPlayerImpl::PlayerEnterWorld).
func (s *Server) bloodLogin(p *Player, inst *instWorld) {
	st := s.instSt()
	st.mu.Lock()
	b := inst.battle.players[p.RoleID]
	first := !b.entered
	b.entered = true
	st.mu.Unlock()
	if x, y, z, dir, ok := s.bloodEntry(inst, 0); ok {
		p.X, p.Y, p.Z, p.Dir = x, y, z, dir
	}
	s.instTeamEnter(inst, p.RoleID)
	if !first {
		return
	}
	p.info.Detail.Hp, p.info.Detail.Mp = 0, 0
	if inst.t.firstTask != 0 {
		go s.instGiveTasks(p, inst.t.firstTask)
	}
	s.count("blood.entered")
}

// bloodEnter: the player is in skillhost now (after ADD_PLAYER).
func (s *Server) bloodEnter(p *Player, f *battleField) {
	stats := s.growStats(p)
	st := s.instSt()
	st.mu.Lock()
	b := &f.players[p.RoleID].blood
	if b.stats.hp == 0 {
		b.stats = stats
	}
	wait, choose := f.status < battleOpen, f.status == bloodChoose
	seal := wait || f.status == battleDone || b.fell // who fell and came back by a new login waits for the next section
	var msg map[string]any
	if choose {
		msg = f.bloodChooseMsg(p.RoleID)
	}
	st.mu.Unlock()
	if seal {
		s.skillBuff(p.RoleID, bloodSealBuff, 0)
	}
	if wait {
		s.skillBuff(p.RoleID, ladderBuffAtk, 0)
	}
	if msg != nil {
		s.sendCmd(p, "blood_buff_choose", msg)
	}
}

// ---- the fight ----

// bloodHere is who is in the arena, and how many of them are alive.
func (s *Server) bloodHere(inst *instWorld) (here []*Player, alive int) {
	st := s.instSt()
	st.mu.Lock()
	fell := map[int64]bool{}
	for role, pl := range inst.players {
		if pl.told && pl.leaving == 0 {
			fell[role] = inst.battle.players[role].blood.fell
		}
	}
	st.mu.Unlock()
	for _, role := range inst.battle.order {
		out, ok := fell[role]
		if p := s.world.Get(role); ok && p != nil {
			here = append(here, p)
			alive += b2i(!out && !s.isDead(p))
		}
	}
	return here, alive
}

func (b *bloodFight) foesDown() bool {
	for _, foe := range b.foes {
		if !foe.dead {
			return false
		}
	}
	return true
}

func (b *bloodFight) allReady(here []*Player) bool {
	for _, p := range here {
		if !b.ready[p.RoleID] {
			return false
		}
	}
	return true
}

// bloodTick is BloodWorldImpl::RunTick and BloodPlayerImpl::OnHeartbeat.
func (s *Server) bloodTick(inst *instWorld) {
	f, b := inst.battle, inst.battle.blood
	here, alive := s.bloodHere(inst)
	st := s.instSt()
	st.mu.Lock()
	was := f.status
	next, passed := was, false
	var absent []any
	f.timeout--
	switch was {
	case battlePrepare:
		if len(here) >= len(f.order) {
			next = battleStart
		} else if f.timeout <= 0 { // OnPlayerNotEnough
			for _, role := range f.order {
				if name := f.players[role].info.Name; !slices.ContainsFunc(here, func(p *Player) bool { return p.RoleID == role }) {
					absent = append(absent, map[string]any{"name_len": len(name), "name": name})
				}
			}
			f.close(inst)
		}
	case bloodChoose:
		if b.left--; b.left <= 0 {
			next = battleDone
		} else if f.timeout <= 0 || b.allReady(here) {
			next = battleStart
		}
	case battleStart:
		if f.timeout <= 0 {
			next = battleOpen
		}
	case battleOpen:
		b.left--
		switch {
		case alive == 0 || b.left <= 0:
			next = battleDone
		case b.foesDown():
			passed, next = true, bloodChoose
			if b.passed = b.section; b.section >= len(b.cfg.sections) {
				next = battleDone
			}
		}
	case battleDone:
		if f.timeout <= 0 {
			f.close(inst)
		}
	}
	if len(inst.players) > 0 {
		f.empty = 0
	} else if was == battleDone {
		if f.empty++; f.empty >= battleEmptySecs {
			f.close(inst)
		}
	}
	st.mu.Unlock()
	for _, p := range here {
		if absent != nil {
			s.sendCmd(p, "blood_player_not_login", map[string]any{"player_count": len(absent), "items": absent})
		}
		if passed {
			s.bloodPassed(p, inst, alive)
		}
	}
	if next != was {
		s.bloodStatus(inst, next, here)
	}
	s.bloodHome(inst)
}

// bloodStatus is SetPrepare2, SetPrepare3, SetOpen and SetFinish.
func (s *Server) bloodStatus(inst *instWorld, to int, here []*Player) {
	f, b := inst.battle, inst.battle.blood
	st := s.instSt()
	if to == battleStart && !s.bloodDefend(inst) {
		log.Printf("gogs: blood arena %d: no defenders for section %d", inst.id, b.section+1)
		to = battleDone
	}
	st.mu.Lock()
	f.status = to
	msgs := map[int64]map[string]any{}
	var msg map[string]any
	var foes []int64
	name := ""
	switch to {
	case battleStart:
		f.timeout = battleStartSecs
		name, msg = "blood_start", f.bloodStartMsg()
	case battleOpen:
		if b.section++; b.section == 1 {
			inst.opened = time.Now()
		}
		clear(b.ready)
	case bloodChoose:
		f.timeout, name = bloodChooseSecs, "blood_buff_choose"
		for _, p := range here {
			f.players[p.RoleID].blood.offer = b.cfg.sections[b.section].offer()
			msgs[p.RoleID] = f.bloodChooseMsg(p.RoleID)
		}
	case battleDone:
		f.timeout, name = battleFinishMore+int(max(inst.t.finishSecs, 0)), "blood_result"
		inst.status, msg = instStatusFinish, f.bloodResultMsg()
	}
	for id, foe := range b.foes {
		if !foe.dead {
			foes = append(foes, id)
		}
	}
	section, passed := b.section, b.passed
	st.mu.Unlock()
	for _, id := range foes {
		switch to {
		case battleOpen:
			s.skillBuff(id, bloodSealBuff, 1)
		case battleDone:
			s.skillBuff(id, bloodSealBuff, 0)
		}
	}
	for _, p := range here {
		switch to {
		case battleOpen:
			s.skillBuff(p.RoleID, bloodSealBuff, 1)
			for _, id := range bloodOpenBuffs {
				s.skillBuff(p.RoleID, id, 0)
			}
		case battleDone:
			s.skillBuff(p.RoleID, bloodSealBuff, 0)
		}
		if m := msgs[p.RoleID]; m != nil {
			s.sendCmd(p, name, m)
		} else if msg != nil {
			s.sendCmd(p, name, msg)
		}
	}
	if to == battleOpen {
		s.count("blood.section")
	} else if to == battleDone {
		s.count("blood.finished")
		log.Printf("gogs: blood arena %d finished in section %d, %d passed", inst.id, section, passed)
	}
}

// bloodHome sends the players home at the end (OnHeartbeat) and closes the arena.
func (s *Server) bloodHome(inst *instWorld) {
	f, b := inst.battle, inst.battle.blood
	st := s.instSt()
	st.mu.Lock()
	var out []instOut
	for role, pl := range inst.players {
		o := instOut{reason: pl.reason}
		start := func(secs int, reason int32) {
			pl.kick, pl.reason, o.count, o.reason = secs, reason, int32(secs), reason
			if o.notify = secs > 0; !o.notify {
				o.kick, pl.kick = true, -1
			}
		}
		switch {
		case pl.leaving > 0:
			if pl.leaving++; pl.leaving > instLeaveRetry {
				pl.leaving, o.kick = 0, true
			}
		case f.status == battleDone && !pl.resultOK:
			pl.resultOK = true
			reason := int32(battleLost)
			if b.passed >= len(b.cfg.sections) {
				reason = battleWon
			}
			secs := int(inst.t.finishSecs)
			if secs >= f.timeout {
				secs = f.timeout - battleFinishMore
			}
			start(secs, reason)
		case f.status == battleClosing && !pl.closeOK:
			pl.closeOK = true
			start(5, battleOver)
		case pl.kick > 0:
			if pl.kick--; pl.kick == 0 {
				o.kick, pl.kick = true, -1
			}
		}
		if f.status == battleClosing && f.timeout <= 10 && pl.leaving == 0 {
			o.kick = true
		}
		if o.kick {
			pl.leaving = 1
		}
		if o.p = s.world.Get(role); o.p != nil {
			out = append(out, o)
		}
	}
	closing := f.status == battleClosing && !inst.closeTold
	inst.closeTold = inst.closeTold || closing
	closeNow := f.status == battleClosing && (f.timeout <= 0 && len(inst.players) == 0 || f.timeout <= -instLeaveRetry)
	st.mu.Unlock()
	if closing {
		s.instTeamInfo(inst, teamInstClosed)
	}
	for _, o := range out {
		if o.notify {
			s.invSend(o.p, newPkt(s2cInstLeaveTime).i32(o.count).i32(o.reason))
		}
		if o.kick {
			s.instKickout(o.p, inst, o.reason)
		}
	}
	if closeNow {
		s.instClose(inst)
	}
}

// bloodDefend is CreateDefender: the three of the next section.
func (s *Server) bloodDefend(inst *instWorld) bool {
	f, b := inst.battle, inst.battle.blood
	st := s.instSt()
	st.mu.Lock()
	sec := b.cfg.sections[b.section]
	from := bloodFoes * b.section
	var powers [bloodFoes]fightStats
	var copies [bloodFoes]*shadowOf
	for i := range powers {
		powers[i] = sec.power(f.rival(i))
		copies[i] = b.copies[from+i]
	}
	st.mu.Unlock()
	foes := map[int64]*bloodFoe{}
	n := s.npcs
	for i := range powers {
		x, y, z, dir, ok := s.bloodEntry(inst, 1)
		if !ok {
			return false
		}
		tid := b.cfg.monster(&b.defenders[from+i])
		n.mu.Lock()
		o := n.fighterAt(n.world(inst.key), tid, copies[i], [3]float32{x, y, z}, dir, &powers[i])
		n.mu.Unlock()
		if o == nil {
			return false
		}
		foes[o.ID] = &bloodFoe{i: from + i, tid: tid}
	}
	st.mu.Lock()
	b.foes = foes
	st.mu.Unlock()
	s.npcFlush()
	s.regCasters(slices.Collect(maps.Keys(foes))) // the players stand still, but their values and the seal are to be seen
	return true
}

// bloodNPC: a defender is known to skillhost. Caller holds n.mu.
func (n *npcSystem) bloodNPC(o *NPC) {
	id, key := o.ID, o.World
	n.act(func(s *Server) {
		inst := s.instOfKey(key)
		if inst == nil || inst.battle == nil {
			return
		}
		st := s.instSt()
		st.mu.Lock()
		seal := inst.battle.status != battleOpen
		st.mu.Unlock()
		if seal {
			s.skillBuff(id, bloodSealBuff, 0)
		}
		s.skillBuff(id, ladderBuffDef, 0)
	})
}

// rival is whose values defender i of a section gets.
func (f *battleField) rival(i int) fightStats {
	return f.players[f.order[i%len(f.order)]].blood.stats
}

// bloodPassed is DoBloodAward: tokens, HP, the seals until the next section, and
// the award of the day.
func (s *Server) bloodPassed(p *Player, inst *instWorld, alive int) {
	f, b := inst.battle, inst.battle.blood
	st := s.instSt()
	st.mu.Lock()
	section := b.section
	sec := b.cfg.sections[section-1]
	me := &f.players[p.RoleID].blood
	me.tokens += sec.tokens[min(max(alive, 1), len(sec.tokens))-1]
	me.pass |= 1 << (section - 1)
	fell := me.fell
	me.fell = false
	st.mu.Unlock()
	s.bloodRecover(p, inst, fell)
	s.skillBuff(p.RoleID, bloodSealBuff, 0)
	s.skillBuff(p.RoleID, bloodRestBuff, 0)
	for _, x := range sec.once {
		s.skillBuff(p.RoleID, uint16(x.id), 1)
	}
	w := (&skillW{}).u8(22).i32(inst.t.id).i32(int32(section)).u8(uint8(len(sec.awards)))
	for _, a := range sec.awards {
		w.i32(a.kind).i32(a.item).i32(a.num)
	}
	s.count("blood.passed")
	go func() { // growthhost takes its time
		log.Printf("gogs: blood arena %d: role %d passed section %d, award given: %v", inst.id, p.RoleID, section, s.ladderCall(p, "the award of the blood arena", w) == 1)
	}()
}

// bloodRecover is BloodSectionRecover: back to the entry, the dead alive, the
// others with some of their HP back.
func (s *Server) bloodRecover(p *Player, inst *instWorld, fell bool) {
	x, y, z, dir, ok := s.bloodEntry(inst, 0)
	a, known := s.combat.actor(p.RoleID)
	if !ok || !known {
		return
	}
	c := inst.battle.blood.cfg
	ratio := float32(c.reviveHP) / 100
	if a.dead {
		s.reviveAt(p, x, y, z, ratio, 0)
		return
	}
	if !fell && a.maxHP > 0 {
		ratio = min(float32(a.hp)/float32(a.maxHP)+float32(c.recoverHP)/100, 1)
	}
	s.combat.link.send(0x09, (&skillW{}).i64(p.RoleID).f32(ratio).u8(1))
	s.jumpTo(p, inst.key, x, y, z, dir)
}

// bloodFoeDied is OnNPCKilled.
func (s *Server) bloodFoeDied(world int32, id, killer int64) {
	inst := s.instOfKey(world)
	if inst == nil || inst.battle == nil || inst.battle.blood == nil {
		return
	}
	f, b := inst.battle, inst.battle.blood
	role := s.npcs.masterID(killer)
	st := s.instSt()
	st.mu.Lock()
	foe := b.foes[id]
	if foe == nil || foe.dead {
		st.mu.Unlock()
		return
	}
	foe.dead = true
	var msg map[string]any
	if k := f.players[role]; k != nil && f.status == battleOpen {
		k.npcKills++
		msg = map[string]any{}
		b.foeFields(foe, msg, "")
		k.bloodFields(msg, "_2")
	}
	st.mu.Unlock()
	s.count("blood.foe_dead")
	s.bloodTell(inst, "blood_kill_info", msg)
}

// bloodFell is OnPlayerKilled: a player is dead until the section is over.
func (s *Server) bloodFell(p *Player, inst *instWorld, killer int64) {
	f, b := inst.battle, inst.battle.blood
	st := s.instSt()
	st.mu.Lock()
	inst.dying[p.RoleID]++
	v := f.players[p.RoleID]
	if f.status != battleOpen {
		st.mu.Unlock()
		return
	}
	v.deaths++
	v.blood.fell = true
	foe := b.foes[killer]
	if foe == nil { // the packet needs one, and the client shows the death only with it
		for _, x := range b.foes {
			if foe == nil || cmp.Or(b2i(x.dead)-b2i(foe.dead), x.i-foe.i) < 0 {
				foe = x
			}
		}
	}
	var msg map[string]any
	if foe != nil {
		msg = map[string]any{}
		v.bloodFields(msg, "")
		b.foeFields(foe, msg, "_2")
	}
	st.mu.Unlock()
	s.count("blood.fallen")
	s.bloodTell(inst, "blood_kill_info", msg)
}

func (s *Server) bloodTell(inst *instWorld, name string, msg map[string]any) {
	if msg == nil {
		return
	}
	for _, role := range inst.battle.order {
		if in, _ := s.battleOf(role); in == inst {
			if p := s.world.Get(role); p != nil {
				s.sendCmd(p, name, msg)
			}
		}
	}
}

// ---- the buffs ----

// handleBloodCmd: blood_ready and blood_buff_buy {i32 buff, u32 cost}.
func (s *Server) handleBloodCmd(p *Player, name string, data []byte) bool {
	switch name {
	case "blood_ready":
		if _, f := s.battleOf(p.RoleID); f != nil && f.blood != nil {
			st := s.instSt()
			st.mu.Lock()
			f.blood.ready[p.RoleID] = true
			st.mu.Unlock()
		}
	case "blood_buff_buy":
		if _, f := s.battleOf(p.RoleID); len(data) >= 6 && f != nil && f.blood != nil {
			s.bloodBuy(p, f, int32(binary.LittleEndian.Uint32(data[2:])))
		}
	default:
		return false
	}
	return true
}

// bloodBuy is BloodBuffBuy: one buff for each section, for tokens, the rest of
// the price for crystals.
func (s *Server) bloodBuy(p *Player, f *battleField, id int32) {
	b, st := f.blood, s.instSt()
	st.mu.Lock()
	me := &f.players[p.RoleID].blood
	i := slices.IndexFunc(me.offer[:], func(x bloodBuff) bool { return x.id == id })
	section, was := b.section+1, me.bought
	ok := id > 0 && i >= 0 && was < section && (f.status == bloodChoose || f.status == battleStart)
	var tokens, cash int32
	if ok {
		tokens = min(me.tokens, me.offer[i].price)
		cash = (me.offer[i].price - tokens) * b.cfg.cashPerToken
		me.tokens -= tokens
		me.bought = section
	}
	st.mu.Unlock()
	if ok && cash > 0 && !s.useBothCash(p, cash, cashReason{typ: cashBuyBlood, id: int64(section), num: 1}) {
		ok = false
		st.mu.Lock()
		me.tokens += tokens
		me.bought = was
		st.mu.Unlock()
	}
	if ok {
		s.skillBuff(p.RoleID, uint16(id), 0)
		s.count("blood.buff")
		log.Printf("gogs: blood arena: role %d buys the buff %d for section %d: %d tokens, %d crystals", p.RoleID, id, section, tokens, cash)
	}
	st.mu.Lock()
	left := me.tokens
	st.mu.Unlock()
	s.sendCmd(p, "blood_buff_buy_re", map[string]any{"buffId": id, "coinleft": left, "isSucceed": b2i(ok)})
}

// ---- packets ----

func (p *battlePlayer) bloodFields(m map[string]any, suffix string) {
	i := &p.info
	m["roleid"+suffix], m["name_len"+suffix] = i.Roleid, len(i.Name)
	if suffix == "" {
		m["name"] = i.Name
	} else {
		m["array2"] = i.Name
	}
	m["faction"+suffix], m["prof"+suffix], m["gender"+suffix] = 0, i.Prof, i.Gender
}

// foeFields: the client finds the name by the template.
func (b *bloodFight) foeFields(foe *bloodFoe, m map[string]any, suffix string) {
	d := &b.defenders[foe.i]
	m["roleid"+suffix], m["name_len"+suffix] = int64(ladderNpcFlag)<<32|int64(foe.tid), b2i(!ladderRobot(d.Roleid))
	m["faction"+suffix], m["prof"+suffix], m["gender"+suffix] = 1, d.Prof, d.Gender
}

// bloodFoesMsg is the list of the defenders of the next section.
func (f *battleField) bloodFoesMsg(suffix string) (l []any) {
	b := f.blood
	for i := range bloodFoes {
		d := &b.defenders[bloodFoes*b.section+i]
		m := map[string]any{"roleid" + suffix: d.Roleid, "isplayer": 0, "prof" + suffix: d.Prof, "gender" + suffix: d.Gender,
			"fight_value": b.cfg.sections[b.section].fight(f.rival(i))}
		if !ladderRobot(d.Roleid) {
			m["roleid"+suffix], m["isplayer"] = int64(b.cfg.monster(d)), 1
		}
		l = append(l, m)
	}
	return l
}

// bloodThree makes the list of the players; the client reads three always.
func (f *battleField) bloodThree(more func(m map[string]any, p *battlePlayer)) (l []any) {
	for i := range bloodFoes {
		m := map[string]any{}
		if i < len(f.order) {
			p := f.players[f.order[i]]
			m["roleid"], m["name_len"], m["name"], m["level"] = p.info.Roleid, len(p.info.Name), p.info.Name, p.info.Level
			m["prof"], m["gender"] = p.info.Prof, p.info.Gender
			if more != nil {
				more(m, p)
			}
		}
		l = append(l, m)
	}
	return l
}

func (f *battleField) bloodStartMsg() map[string]any {
	return map[string]any{"count_down": battleStartSecs, "playerinfo": f.bloodThree(nil), "npcinfo": f.bloodFoesMsg("_2")}
}

func (f *battleField) bloodResultMsg() map[string]any {
	return map[string]any{"pass": f.blood.passed, "info": f.bloodThree(func(m map[string]any, p *battlePlayer) {
		m["pass_2"], m["kill_npc_num"], m["death_num"] = p.blood.pass, b255(p.npcKills), b255(p.deaths)
	})}
}

// bloodChooseMsg is SendBuffInfo.
func (f *battleField) bloodChooseMsg(role int64) map[string]any {
	b, me := f.blood, &f.players[role].blood
	if me.offer[0].id == 0 { // was not here when the choosing began
		me.offer = b.cfg.sections[b.section].offer()
	}
	var l []any
	for _, x := range me.offer[:bloodOffers] {
		l = append(l, map[string]any{"id": x.id, "price": x.price})
	}
	x := me.offer[bloodOffers]
	return map[string]any{"next_section": b.section + 1, "pass": me.pass, "npc": f.bloodFoesMsg(""), "buff_cumulative": l,
		"buff_non_cumulative": []any{map[string]any{"id_2": x.id, "price_2": x.price}}, "token": me.tokens,
		"time_out": max(f.timeout, 0), "ready": b2i(b.ready[role])}
}
