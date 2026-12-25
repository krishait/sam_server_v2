package gogs

import (
	"log"
	"math"
	"math/rand"
	"slices"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// battle.go: battlefields (platform type 2, gs BattleManager, BattleWorldImpl,
// BattlePlayerImpl; DYNAMIC_INSTANCE_CONFIG type 7 with a BATTLE_FIELD_CONFIG).
//
// The central ctrl matches two sides and asks a line of the cross server with
// the rpc InstanceCreate (From 1, platform 2, RoleList and RoleList2); the
// players come with login type 12, only who is on a list may enter. The battle,
// one tick a second:
//
//	prepare (prepare time of the template, or until both sides are complete;
//	everybody is sealed) -> start (5 s, battle_start) -> open (last_seconds, or
//	until a side has win_score) -> finish (sealed again, battle_result and the
//	awards) -> closing (20 s, everybody goes home) -> closed.
//
// A side is a faction: 0x10 and 0x20, enemies of each other and of the
// monsters of the other side; skillhost (side.cpp) and the monsters go by it
// instead of the PK rules. Points: killed players, their hurters (assists),
// monsters and mines of the config; for the table and the awards the damage of
// the config's monsters counts too. Players far below the others get the
// values of a standard level when the levels differ by more than level_diff.
//
// The score is told by battle_brief_info when it changed, battle_kill_info for
// a kill; get_battle_info gives the table.
//
// The arena three against three is the same with other rules, see arena.go.
//
// The chaos war and the transformation battle, everybody against everybody, too,
// see chaos.go and birth.go. The blood arena, three players against monsters,
// uses the instance part of it, see blood.go.
//
// Not here: battles started by the scripts of a scene.

const (
	platformBattle  = 2
	loginBattle     = 12
	instTypeBattle  = 7
	battleWorldType = 5 // gs.conf type, WorldType of the messages

	battlePrepare = 0
	battleStart   = 1
	battleOpen    = 3
	battleDone    = 4
	battleClosing = 5

	battleStartSecs = 5
	battleEmptySecs = 60
	battleWon       = 2 // instance_leave_time_notify reasons
	battleLost      = 3
	battleOver      = 4
	battleExpReason = 9 // PlayerImpl::ReceiveInstExp

	stateBattleAtk = 0x400 // Object state: the side the client shows
	stateBattleDef = 0x800

	errBattleBatch = 0x19d
	errBattleLevel = 0x19e // below the level of the batch

	battleStdTable = 11898 // STANDARD_LEVEL_PROP_CONFIG in use
)

var battleFactions = [2]uint32{0x10, 0x20}

// battleCfg is BATTLE_FIELD_CONFIG and what the template adds.
type battleCfg struct {
	id, prepare, win       int32
	kill, killSide         int32
	assist, assistSide     int32
	mobs                   [4]battleMob
	mines                  [4]battleMine
	exp                    int64
	expFix                 []float32 // by level - 1
	winExp, loseExp        float32
	winItem, loseItem      float32
	item                   int32
	awards                 [5][2]int32 // {up to this rank, number}
	batch                  [4]float32
	batchLevel             [4]int32
	stdDiff, stdNum        int32
	std                    []battleStd // by level - 1
	itemID, itemNum, vital int32       // the price of the first enter
}

type battleMob struct {
	tid           int32
	coef          float32
	score, toSide int32
}

type battleMine struct{ tid, score, toSide int32 }

type battleStd struct{ attack, defend, hp, hit, miss int32 }

// battleCfgOf is the battlefield of an instance template (nil: none).
func (s *Server) battleCfgOf(t *instTempl) *battleCfg {
	e := s.elements()
	if e == nil || t == nil || t.typ != instTypeBattle {
		return nil
	}
	if v, ok := s.battles.Load(t.id); ok {
		return v.(*battleCfg)
	}
	c := battleCfgFrom(e, t)
	s.battles.Store(t.id, c)
	return c
}

func battleCfgFrom(e *gamedata.Elements, t *instTempl) *battleCfg {
	for _, id := range e.IDs(e.Schema.DataType("BATTLE_FIELD_CONFIG")) {
		r, err := e.GetByName("BATTLE_FIELD_CONFIG", id)
		if err != nil || len(r.Raw) < 248 || int32(le32(r.Raw, 8)) != t.id {
			continue
		}
		g := func(off int) int32 { return int32(le32(r.Raw, off)) }
		f := func(off int) float32 { return math.Float32frombits(le32(r.Raw, off)) }
		c := &battleCfg{id: int32(id), prepare: t.prepare, win: g(12), kill: g(16), killSide: g(20), assist: g(24), assistSide: g(28),
			exp: int64(le32(r.Raw, 144)) | int64(le32(r.Raw, 148))<<32, winExp: f(156), loseExp: f(160), winItem: f(164), loseItem: f(168),
			item: g(172), itemID: t.itemID, itemNum: t.itemCost, vital: t.vital}
		if t.itemNeed <= 0 {
			c.itemID = 0
		}
		for i := range c.mobs {
			o := 32 + 16*i
			c.mobs[i] = battleMob{g(o), f(o + 4), g(o + 8), g(o + 12)}
		}
		for i := range c.mines {
			o := 96 + 12*i
			c.mines[i] = battleMine{g(o), g(o + 4), g(o + 8)}
		}
		for i := range c.awards {
			c.awards[i] = [2]int32{g(176 + 8*i), g(180 + 8*i)}
		}
		for i := range c.batch {
			c.batchLevel[i], c.batch[i] = g(216+8*i), f(220+8*i)
		}
		if x, err := e.GetByName("TASK_FIX_CONFIG", le32(r.Raw, 152)); err == nil {
			for o := 8; o+4 <= len(x.Raw) && len(c.expFix) < 200; o += 4 {
				c.expFix = append(c.expFix, math.Float32frombits(le32(x.Raw, o)))
			}
		}
		if x, err := e.GetByName("STANDARD_LEVEL_PROP_CONFIG", battleStdTable); err == nil && len(x.Raw) >= 20 {
			c.stdDiff, c.stdNum = int32(le32(x.Raw, 8)), int32(le32(x.Raw, 12))
			for o := 20; o+24 <= len(x.Raw) && len(c.std) < 89; o += 24 {
				v := func(i int) int32 { return int32(le32(x.Raw, o+4*i)) }
				c.std = append(c.std, battleStd{v(1), v(2), v(3), v(4), v(5)})
			}
		}
		return c
	}
	return nil
}

// standard is BattleWorldImpl::CalcStandardLevel: the average of the highest
// levels when they differ too much, else 0.
func (c *battleCfg) standard(levels []int32) int32 {
	if len(levels) == 0 || c.stdNum <= 0 {
		return 0
	}
	l := slices.Clone(levels)
	slices.Sort(l)
	slices.Reverse(l)
	if l[0]-l[len(l)-1] <= c.stdDiff {
		return 0
	}
	l = l[:min(int(c.stdNum), len(l))]
	sum := int32(0)
	for _, v := range l {
		sum += v
	}
	if v := sum / int32(len(l)); v >= 1 && int(v) <= len(c.std) {
		return v
	}
	return 0
}

func (c *battleCfg) batchOf(register int8) float32 {
	if register < 0 || int(register) >= len(c.batch) {
		register = 0
	}
	return c.batch[register]
}

// awardNum is GetAwardNum.
func (c *battleCfg) awardNum(rank int) int32 {
	for _, a := range c.awards {
		if int(a[0]) >= rank {
			return a[1]
		}
	}
	return 0
}

// battleField is the BattleWorldImpl part of an instance. Guarded by instState.mu.
type battleField struct {
	cfg      *battleCfg
	members  int // of a full side
	status   int
	timeout  int
	empty    int
	level    int32 // standard level, 0: none
	win      int   // the side that won, -1 not yet
	scores   [2]int32
	kills    [2]int32
	changes  int
	players  map[int64]*battlePlayer
	order    []int64 // as ctrl listed them
	rankings []int64 // after the end

	arena bool        // arena.go
	chaos *chaosCfg   // chaos.go, nil: no chaos war
	birth *birthCfg   // birth.go, nil: no transformation battle
	blood *bloodFight // blood.go, nil: no blood arena
	teams [2]int64    // the platform teams of its sides
}

type battlePlayer struct {
	info     uproto.InstanceRoleInfo
	side     int
	entered  bool
	paid     bool
	score    int32
	mines    int32
	kills    int32
	npcKills int32
	deaths   int32
	mobDmg   [4]int64
	dmg      int64          // done to players
	hurtBy   map[int64]bool // since the last revival
	told     int            // changes the client knows
	rank     int
	exp      int64
	items    int32

	place   uint8 // chaos.go: 0 in the war, chaosOut, else the place
	seat    int   // its marker
	awarded bool

	blood bloodPlayer // blood.go
}

func newBattleField(cfg *battleCfg, members int, sides [2][]uproto.InstanceRoleInfo) *battleField {
	f := &battleField{cfg: cfg, members: members, timeout: int(cfg.prepare), win: -1, players: map[int64]*battlePlayer{}, changes: 1}
	var levels []int32
	for side, l := range sides {
		for _, r := range l {
			if f.players[r.Roleid] != nil {
				continue
			}
			f.players[r.Roleid] = &battlePlayer{info: r, side: side, hurtBy: map[int64]bool{}}
			f.order = append(f.order, r.Roleid)
			levels = append(levels, int32(r.Level))
		}
	}
	f.level = cfg.standard(levels)
	return f
}

// total is what the table shows and the ranking goes by.
func (f *battleField) total(p *battlePlayer) int32 {
	n := p.score
	for i, d := range p.mobDmg {
		n += int32(float32(d) * f.cfg.mobs[i].coef)
	}
	return n
}

func (f *battleField) add(p *battlePlayer, score, toSide int32) {
	p.score += score
	f.scores[p.side] += toSide
	f.changes++
}

// killed is OnPlayerKilled and OnPlayerAssist. Reports both when it was a
// player of the battle who did it.
func (f *battleField) killed(killer, victim int64) (k, v *battlePlayer) {
	if v = f.players[victim]; v == nil || f.status != battleOpen {
		return nil, nil
	}
	v.deaths++
	f.changes++
	if k = f.players[killer]; k == v {
		k = nil
	}
	if k != nil {
		k.kills++
		f.kills[k.side]++
		f.add(k, f.cfg.kill, f.cfg.killSide)
	}
	for role := range v.hurtBy {
		if a := f.players[role]; a != nil && a != k && a != v {
			f.add(a, f.cfg.assist, f.cfg.assistSide)
		}
	}
	clear(v.hurtBy)
	if k == nil {
		return nil, nil
	}
	return k, v
}

func (f *battleField) npcKilled(role int64, tid uint32) {
	p := f.players[role]
	if p == nil || f.status != battleOpen {
		return
	}
	for _, m := range f.cfg.mobs {
		if m.tid != 0 && uint32(m.tid) == tid {
			p.npcKills++
			f.add(p, m.score, m.toSide)
			return
		}
	}
}

func (f *battleField) npcHurt(role int64, tid uint32, dmg int32) {
	p := f.players[role]
	if p == nil || f.status != battleOpen {
		return
	}
	for i, m := range f.cfg.mobs {
		if m.tid != 0 && uint32(m.tid) == tid {
			p.mobDmg[i] += int64(dmg)
			f.changes++
			return
		}
	}
}

func (f *battleField) hurt(role, victim int64, dmg int32) {
	p, v := f.players[role], f.players[victim]
	if p == nil || v == nil || p == v || f.status != battleOpen {
		return
	}
	p.dmg += int64(dmg)
	v.hurtBy[role] = true
	f.changes++
}

func (f *battleField) mined(role int64, tid uint32) {
	p := f.players[role]
	if p == nil || f.status != battleOpen {
		return
	}
	for _, m := range f.cfg.mines {
		if m.tid != 0 && uint32(m.tid) == tid {
			p.mines++
			f.add(p, m.score, m.toSide)
			return
		}
	}
}

// decide is CalculateResult and CalculateAward.
func (f *battleField) decide() {
	switch {
	case f.scores[0] != f.scores[1]:
		f.win = b2i(f.scores[1] > f.scores[0])
	default:
		f.win = b2i(f.kills[1] > f.kills[0])
	}
	f.rankings = slices.Clone(f.order)
	slices.SortStableFunc(f.rankings, func(a, b int64) int { return int(f.total(f.players[b])) - int(f.total(f.players[a])) })
	c := f.cfg
	for i, role := range f.rankings {
		p := f.players[role]
		p.rank = i + 1
		if f.total(p) <= 0 {
			continue
		}
		expCoef, itemCoef := c.loseExp, c.loseItem
		if p.side == f.win {
			expCoef, itemCoef = c.winExp, c.winItem
		}
		fix, batch := float32(1), c.batchOf(p.info.RandomRegister)
		if l := int(p.info.Level); l >= 1 && l <= len(c.expFix) {
			fix = c.expFix[l-1]
		}
		p.exp = int64(float32(c.exp) * fix * batch * expCoef)
		if c.item > 0 {
			p.items = int32(float32(c.awardNum(p.rank)) * batch * itemCoef)
		}
	}
}

// ---- packets ----

func (p *battlePlayer) fields() map[string]any {
	i := &p.info
	return map[string]any{"roleId": i.Roleid, "name": i.Name, "battle_faction": p.side, "level": i.Level, "prof": i.Prof,
		"gender": i.Gender, "src_serverId": i.SrcClusterID}
}

func (f *battleField) startMsg() map[string]any {
	var l []any
	for _, role := range f.order {
		l = append(l, f.players[role].fields())
	}
	return map[string]any{"count_down": battleStartSecs, "items": l}
}

func b255(n int32) uint8 { return uint8(min(max(n, 0), 255)) }

// resultMsg is battle_result: the table, win_faction -1 while they fight.
func (f *battleField) resultMsg() map[string]any {
	order := f.rankings
	if order == nil {
		order = f.order
	}
	var l []any
	for _, role := range order {
		p := f.players[role]
		m := p.fields()
		m["rank"], m["score"], m["mine_num"], m["kill_player_num"] = b255(int32(p.rank)), f.total(p), b255(p.mines), b255(p.kills)
		m["kill_npc_num"], m["death_num"], m["damage"], m["exp"], m["item_num"] = b255(p.npcKills), b255(p.deaths), p.dmg, p.exp, p.items
		l = append(l, m)
	}
	return map[string]any{"win_faction": f.win, "items": l}
}

func (f *battleField) briefMsg(p *battlePlayer) map[string]any {
	var sides []any
	for i := range f.scores {
		sides = append(sides, map[string]any{"battle_faction": i, "kill_player_num_2": f.kills[i], "scores": f.scores[i]})
	}
	return map[string]any{"myFaction": p.side, "score": f.total(p), "mine_num": b255(p.mines), "kill_player_num": b255(p.kills),
		"kill_npc_num": b255(p.npcKills), "death_num": b255(p.deaths), "info": sides}
}

func battleKillMsg(k, v *battlePlayer) map[string]any {
	return map[string]any{
		"roleId": v.info.Roleid, "faction": v.side, "name": v.info.Name, "level": v.info.Level, "prof": v.info.Prof,
		"gender": v.info.Gender, "src_cluster_id": v.info.SrcClusterID,
		"roleId_2": k.info.Roleid, "faction_2": k.side, "array2": k.info.Name, "level_2": k.info.Level, "prof_2": k.info.Prof,
		"gender_2": k.info.Gender, "src_cluster_id_2": k.info.SrcClusterID}
}

// ---- making it, going in ----

// battleTempls is every battlefield this line can make.
func (s *Server) battleTempls() []*instTempl {
	return s.instTempls(func(t *instTempl) bool { return t.mapTid > 0 && s.battleCfgOf(t) != nil })
}

// battleCreate is BattleManager::CreateBattle; 0 = not possible.
func (s *Server) battleCreate(m *uproto.InstanceCreateReq) uint32 {
	t := s.instTemplOf(m.TID)
	cfg := s.battleCfgOf(t)
	if s.npcs == nil || cfg == nil || len(m.RoleList)+len(m.RoleList2) == 0 {
		log.Printf("gogs: battle %d: no battlefield %d here", m.CreatorID, m.TID)
		return 0
	}
	f := newBattleField(cfg, int(t.maxTeam), [2][]uproto.InstanceRoleInfo{m.RoleList, m.RoleList2})
	id := s.battleMake(t, f)
	if id == 0 {
		return 0
	}
	s.count("battle.created")
	log.Printf("gogs: battle %d: instance %d (tid %d, map %d), %d against %d, standard level %d", m.CreatorID, id, t.id,
		t.mapTid, len(m.RoleList), len(m.RoleList2), f.level)
	return id
}

// battleMake makes the instance of a battle; 0 = no room.
func (s *Server) battleMake(t *instTempl, f *battleField) uint32 {
	inst := s.instMake(t, 0, len(f.order), 0, 0, nil, func(inst *instWorld) {
		inst.battle = f
		for _, role := range f.order {
			inst.orig[role] = true
			if p := s.world.Get(role); p != nil {
				v := s.world.snap(p)
				inst.pending[role] = place{v.WorldTid, v.X, v.Y, v.Z, v.Dir}
			}
		}
	})
	if inst == nil {
		return 0
	}
	s.instTeamInfo(inst, teamInstOpen) // the teams of an arena
	return inst.id
}

func (s *Server) battleOf(role int64) (*instWorld, *battleField) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.in[role]; inst != nil && inst.battle != nil {
		return inst, inst.battle
	}
	return nil, nil
}

// battleEntry is the place of a side, some metres around its marker.
func (s *Server) battleEntry(inst *instWorld, side int) (float32, float32, float32, uint8, bool) {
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
	return at[0] + rand.Float32()*4, at[1], at[2] + rand.Float32()*4, dir, ok
}

// battleLogin is the part of instLogin for a battle: the side, its place, full
// HP and the price (BattlePlayerImpl::PlayerEnterWorld).
func (s *Server) battleLogin(p *Player, inst *instWorld) {
	if inst.battle.chaos != nil {
		s.chaosLogin(p, inst)
		return
	}
	if inst.battle.birth != nil {
		s.birthLogin(p, inst)
		return
	}
	if inst.battle.blood != nil {
		s.bloodLogin(p, inst)
		return
	}
	st := s.instSt()
	st.mu.Lock()
	b := inst.battle.players[p.RoleID]
	pay := !b.paid
	b.paid, b.entered, b.told = true, true, 0
	inst.battle.changes++
	coef := inst.battle.cfg.batchOf(b.info.RandomRegister)
	st.mu.Unlock()
	if x, y, z, dir, ok := s.battleEntry(inst, b.side); ok {
		p.X, p.Y, p.Z, p.Dir = x, y, z, dir
	}
	p.info.Detail.Hp, p.info.Detail.Mp = 0, 0
	s.npcs.setSide(p.RoleID, battleFactions[b.side])
	s.instTeamEnter(inst, p.RoleID)
	if !pay {
		return
	}
	if inst.battle.arena {
		p.info.Detail.ArenaData = arenaAdd(p.info.Detail.ArenaData, arenaDayAll, arenaWeekAll)
		if inst.t.firstTask != 0 {
			go s.instGiveTasks(p, inst.t.firstTask)
		}
		s.count("arena.entered")
		return
	}
	if code := s.battlePay(p, inst.battle.cfg, coef); code != 0 {
		st.mu.Lock()
		if pl := inst.players[p.RoleID]; pl != nil {
			pl.enterErr, pl.reason = code, -1
		}
		st.mu.Unlock()
		return
	}
	if inst.t.firstTask != 0 || inst.t.autoTask != 0 {
		go s.instGiveTasks(p, inst.t.firstTask, inst.t.autoTask)
	}
	s.count("battle.entered")
}

// battleCheck is the battlefield part of InstanceTemplateManager::CheckPersonal:
// the batch the player registers for, then the item or the vitality.
func (s *Server) battleCheck(p *Player, t *instTempl, batch int8) int32 {
	c := s.battleCfgOf(t)
	if c == nil {
		return errInstNoTemplate
	}
	if batch < 0 || int(batch) >= len(c.batch) {
		return errBattleBatch
	}
	if int32(p.Level) < c.batchLevel[batch] {
		return errBattleLevel
	}
	if n := int64(float32(t.itemNeed) * c.batch[batch]); t.itemID > 0 && t.itemNeed > 0 {
		b := s.bagOf(p)
		b.mu.Lock()
		have := b.itemCount(t.itemID)
		b.mu.Unlock()
		if have >= n {
			return 0
		}
	}
	if n := int32(float32(t.vital) * c.batch[batch]); n > 0 && !s.vitalEnough(p, n) {
		return errInstVital
	}
	return 0
}

// battlePay takes the item, or the vitality when the player has too few of it.
func (s *Server) battlePay(p *Player, c *battleCfg, coef float32) int32 {
	if n := int64(float32(c.itemNum) * coef); c.itemID > 0 && n > 0 {
		b := s.bagOf(p)
		b.mu.Lock()
		have := b.itemCount(c.itemID)
		b.mu.Unlock()
		if have >= n {
			s.takeItem(p, c.itemID, n, dropTypeUse, int64(c.id))
			return 0
		}
	}
	if n := int32(float32(c.vital) * coef); n > 0 {
		if !s.vitalEnough(p, n) {
			return errInstVital
		}
		s.vitalSpend(p, n)
	}
	return 0
}

// battleEnter: the player is in skillhost now (after ADD_PLAYER).
func (s *Server) battleEnter(p *Player) {
	inst, f := s.battleOf(p.RoleID)
	if f == nil {
		return
	}
	if f.blood != nil {
		s.bloodEnter(p, f)
		return
	}
	st := s.instSt()
	st.mu.Lock()
	b := f.players[p.RoleID]
	pl := inst.players[p.RoleID]
	first := pl != nil && !pl.told
	alone := f.chaos != nil || f.birth != nil
	seal := f.birth == nil && (f.status < battleOpen || f.status >= battleDone && !alone)
	side := battleFactions[b.side]
	var v battleStd
	if f.level > 0 {
		v = f.cfg.std[f.level-1]
	}
	st.mu.Unlock()
	if alone {
		s.chaosSide(p.RoleID, first)
	} else {
		n := s.npcs
		n.mu.Lock()
		enemies := n.factionEnemies(side)
		n.mu.Unlock()
		s.combat.link.send(0x29, (&skillW{}).i64(p.RoleID).u32(side).u32(enemies).i32(v.attack).i32(v.defend).i32(v.hp).
			i32(v.hit).i32(v.miss).u8(uint8(b2i(first))))
	}
	if seal {
		s.skillBuff(p.RoleID, ladderSealBuff, 0)
	}
}

// battleState is the side for the state flags of a player.
func (s *Server) battleState(role int64) uint64 {
	switch s.npcs.factionOf(role) {
	case battleFactions[0], campFaction(0): // camp.go
		return stateBattleAtk
	case battleFactions[1], campFaction(1):
		return stateBattleDef
	}
	return 0
}

// ---- the battle ----

// battleTick is BattleWorldImpl::RunTick and BattlePlayerImpl::OnHeartbeat.
func (s *Server) battleTick(inst *instWorld) {
	f := inst.battle
	var over bool
	var winner int64 // of a chaos war
	var alive [2]int
	var teams map[int64]int64
	more, emptySecs := battleFinishMore, battleEmptySecs
	if f.arena {
		over, alive, teams = s.arenaTick(inst)
		more, emptySecs = arenaFinishMore, arenaEmptySecs
	}
	st := s.instSt()
	st.mu.Lock()
	was := f.status
	if was == battlePrepare {
		in := 0
		for _, b := range f.players {
			in += b2i(b.entered)
		}
		if in >= f.full() {
			f.timeout = 0
		}
	}
	f.timeout--
	switch was {
	case battlePrepare:
		if f.timeout <= 0 {
			f.status, f.timeout = battleStart, battleStartSecs
		}
	case battleStart:
		if f.timeout <= 0 {
			f.status, f.timeout = battleOpen, int(inst.t.lastSecs)
			inst.opened = time.Now()
		}
	case battleOpen:
		switch {
		case f.chaos != nil:
			over = len(inst.players) == 1
		case f.birth != nil: // the time ends it
		case !f.arena:
			over = max(f.scores[0], f.scores[1]) >= f.cfg.win
		}
		if f.timeout <= 0 || over {
			switch {
			case f.chaos != nil:
				winner = f.chaosWinner(inst)
			case f.birth != nil:
				f.birthDecide(inst)
			case f.arena:
				f.arenaDecide(alive)
			default:
				f.decide()
			}
			f.changes++
			f.status, f.timeout = battleDone, more+int(max(inst.t.finishSecs, 0))
			inst.status = instStatusFinish
		}
	case battleDone:
		if f.timeout <= 0 {
			f.close(inst)
		}
	}
	if len(inst.players) > 0 {
		f.empty = 0
	} else if f.status == battleOpen || f.status == battleDone {
		if f.empty++; f.empty >= emptySecs {
			f.close(inst)
		}
	}
	var out []instOut
	briefs := map[int64]map[string]any{}
	for role, pl := range inst.players {
		b := f.players[role]
		o := instOut{reason: pl.reason}
		switch {
		case f.arena && pl.leaving == 0 && pl.teamBeat(teams[role] == f.teams[b.side], &o): // instance_team.go
		case pl.leaving > 0:
			if pl.leaving++; pl.leaving > instLeaveRetry {
				pl.leaving, o.kick = 0, true
			}
		case f.status == battleDone && !pl.resultOK:
			pl.resultOK = true
			switch {
			case b.side == f.win || role == winner || b.awarded && f.birth != nil:
				pl.reason = battleWon
			case f.chaos == nil && f.birth == nil:
				pl.reason = battleLost
			}
			if pl.kick = int(inst.t.finishSecs); pl.kick >= f.timeout {
				pl.kick = f.timeout - more
			}
			if pl.kick > 0 {
				o.notify, o.count = true, int32(pl.kick)
			} else {
				o.kick, pl.kick = true, -1
			}
			o.reason = pl.reason
		case f.status == battleClosing && !pl.closeOK:
			pl.closeOK = true
			pl.kick, pl.reason = 5, battleOver
			o.notify, o.count, o.reason = true, 5, pl.reason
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
		if f.birth != nil {
			if pl.told && f.birthTold(b) {
				briefs[role] = f.birthInfoMsg()
			}
		} else if b.told != f.changes && pl.told && !f.arena && f.chaos == nil {
			b.told = f.changes
			briefs[role] = f.briefMsg(b)
		}
		if o.p = s.world.Get(role); o.p != nil {
			out = append(out, o)
		}
	}
	closeNow := f.status == battleClosing && (f.timeout <= 0 && len(inst.players) == 0 || f.timeout <= -instLeaveRetry)
	now := f.status
	var msg map[string]any
	start, result, brief := "battle_start", "battle_result", "battle_brief_info"
	switch {
	case now == was:
	case now == battleStart && f.birth != nil:
		msg = f.birthStartMsg()
	case now == battleStart:
		msg = f.startMsg()
	case now == battleDone && f.arena:
		msg = f.arenaResultMsg()
	case now == battleDone && f.birth != nil:
		msg = f.birthResultMsg()
	case now == battleDone && f.chaos != nil: // only who is left hears of it
	case now == battleDone:
		msg = f.resultMsg()
	}
	if f.arena {
		start, result = "arena_start", "arena_result"
	} else if f.chaos != nil {
		start = "chaos_war_start"
	} else if f.birth != nil {
		start, result, brief = "each_birth_inst_start", "each_birth_inst_result", "each_birth_inst_info"
	}
	closing := now == battleClosing && !inst.closeTold
	inst.closeTold = inst.closeTold || closing
	st.mu.Unlock()
	if closing {
		s.instTeamInfo(inst, teamInstClosed)
	}
	for _, o := range out {
		role := o.p.RoleID
		if now != was {
			switch now {
			case battleStart:
				s.sendCmd(o.p, start, msg)
			case battleOpen:
				if f.birth == nil {
					s.skillBuff(role, ladderSealBuff, 1)
				}
			case battleDone:
				if f.chaos != nil {
					if role == winner {
						go s.chaosAward(o.p, inst, 1, false)
					}
					break
				}
				if f.birth != nil {
					s.sendCmd(o.p, result, msg)
					s.birthAward(o.p, f)
					break
				}
				s.skillBuff(role, ladderSealBuff, 0)
				s.sendCmd(o.p, result, msg)
				if !f.arena {
					s.battleAward(o.p, f)
				} else if f.players[role].side == f.win {
					s.arenaWon(o.p)
				}
			}
		}
		if m := briefs[role]; m != nil {
			s.sendCmd(o.p, brief, m)
		}
		if o.notify {
			s.invSend(o.p, newPkt(s2cInstLeaveTime).i32(o.count).i32(o.reason))
		}
		if o.kick {
			s.instKickout(o.p, inst, o.reason)
		}
	}
	if now != was && now == battleDone && f.chaos != nil {
		s.count("chaos.finished")
		log.Printf("gogs: chaos war %d (tid %d) finished: role %d is the last one", inst.id, inst.t.id, winner)
	} else if now != was && now == battleDone {
		s.count("battle.finished")
		log.Printf("gogs: battle instance %d (tid %d) finished: side %d won, points %d : %d, alive %v", inst.id, inst.t.id, f.win,
			f.scores[0], f.scores[1], alive)
	}
	if closeNow {
		s.instClose(inst)
	}
}

// close is SetReadyClose. Caller holds instState.mu.
func (f *battleField) close(inst *instWorld) {
	if f.status == battleClosing {
		return
	}
	f.status, f.timeout = battleClosing, instClosingSecs
	inst.readyClose()
}

// battleAward gives the player what the end brought, exp and item.
func (s *Server) battleAward(p *Player, f *battleField) {
	st := s.instSt()
	st.mu.Lock()
	b := *f.players[p.RoleID]
	st.mu.Unlock()
	if b.items > 0 {
		s.taskEvent(p, tevDeliver, (&skillW{}).u32(uint32(f.cfg.item)).u32(uint32(b.items)).u8(1).b)
	}
	if b.exp > 0 && s.combat != nil && s.combat.link.up() {
		s.combat.link.send(0x1B, (&skillW{}).i64(p.RoleID).i64(b.exp).u8(battleExpReason).i32(s.instTidOf(p)))
	}
	s.count("battle.awarded")
	log.Printf("gogs: battle: role %d: rank %d, exp %d, item %d x %d", p.RoleID, b.rank, b.exp, f.cfg.item, b.items)
}

// instTidOf is the template of the instance the player is in.
func (s *Server) instTidOf(p *Player) int32 {
	if inst := s.instOfKey(s.world.snap(p).WorldTid); inst != nil {
		return inst.t.id
	}
	return 0
}

// battleInfo is C2S get_battle_info.
func (s *Server) battleInfo(p *Player) {
	_, f := s.battleOf(p.RoleID)
	if f == nil || f.arena || f.chaos != nil || f.birth != nil || f.blood != nil {
		return
	}
	st := s.instSt()
	st.mu.Lock()
	m := f.resultMsg()
	st.mu.Unlock()
	s.sendCmd(p, "battle_result", m)
}

// masterID is who gets what id does: a summon's master.
func (n *npcSystem) masterID(id int64) int64 {
	if n == nil || !isNPCID(id) {
		return id
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, o := n.find(id); o != nil && o.sm != nil {
		return o.sm.master
	}
	return id
}

// battleHurt: attacker took dmg HP of id (OnPlayerHurt, OnNPCHurt).
func (s *Server) battleHurt(attacker, id int64, dmg int32) {
	if !s.npcs.anySide() {
		return
	}
	role := s.npcs.masterID(attacker)
	_, f := s.battleOf(role)
	if f == nil {
		return
	}
	var tid uint32
	if isNPCID(id) {
		if tid = s.npcs.tidOf(id); tid == 0 {
			return
		}
	}
	st := s.instSt()
	st.mu.Lock()
	if tid != 0 {
		f.npcHurt(role, tid, dmg)
	} else {
		f.hurt(role, id, dmg)
	}
	st.mu.Unlock()
}

// tidOf is the template of a monster that is nobody's summon.
func (n *npcSystem) tidOf(id int64) uint32 {
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, o := n.find(id); o != nil && o.sm == nil {
		return o.TID
	}
	return 0
}

// battleKilled: a player of a battle is dead. false: not in a battle.
func (s *Server) battleKilled(p *Player, killer int64) bool {
	inst, f := s.battleOf(p.RoleID)
	if f == nil {
		return false
	}
	if f.blood != nil {
		s.bloodFell(p, inst, killer)
		return true
	}
	role := s.npcs.masterID(killer)
	st := s.instSt()
	if f.chaos != nil {
		st.mu.Lock()
		inst.dying[p.RoleID]++
		st.mu.Unlock()
		s.chaosFell(p, inst, role, false)
		return true
	}
	st.mu.Lock()
	k, v := f.killed(role, p.RoleID)
	var msg map[string]any
	if k != nil {
		if msg = battleKillMsg(k, v); f.birth != nil {
			msg = birthKillMsg(k, v)
		}
	}
	inst.dying[p.RoleID]++
	var to []int64
	for r := range inst.players {
		to = append(to, r)
	}
	st.mu.Unlock()
	if msg != nil {
		s.count("battle.kills")
		name := "battle_kill_info"
		if f.arena {
			name = "arena_kill_info"
		} else if f.birth != nil {
			name = "each_birth_inst_kill_info"
		}
		for _, r := range to {
			if o := s.world.Get(r); o != nil {
				s.sendCmd(o, name, msg)
			}
		}
	}
	return true
}

// battleNPCKilled is OnNPCKilled.
func (s *Server) battleNPCKilled(killer int64, tid uint32) {
	if !s.npcs.anySide() {
		return
	}
	role := s.npcs.masterID(killer)
	if _, f := s.battleOf(role); f != nil {
		st := s.instSt()
		st.mu.Lock()
		f.npcKilled(role, tid)
		st.mu.Unlock()
	}
}

// battleMined is OnMined.
func (s *Server) battleMined(p *Player, tid uint32) {
	if _, f := s.battleOf(p.RoleID); f != nil {
		st := s.instSt()
		st.mu.Lock()
		f.mined(p.RoleID, tid)
		st.mu.Unlock()
	}
}

// battleRevive is where a dead player of a battle comes back: the place of
// its side.
func (s *Server) battleRevive(role int64) (x, y, z float32, ok bool) {
	inst, f := s.battleOf(role)
	if f == nil {
		return 0, 0, 0, false
	}
	st := s.instSt()
	st.mu.Lock()
	b := f.players[role]
	clear(b.hurtBy)
	side, seat := b.side, b.seat
	st.mu.Unlock()
	if f.birth != nil {
		x, y, z, _, ok = s.chaosEntry(inst, seat)
		return x, y, z, ok
	}
	x, y, z, _, ok = s.battleEntry(inst, side)
	return x, y, z, ok
}

// battleDecided: the result is known, the player leaves with full HP (always
// out of a chaos war, a transformation battle and a blood arena).
func (s *Server) battleDecided(role int64) bool {
	_, f := s.battleOf(role)
	if f == nil {
		return false
	}
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return f.status >= battleDone || f.chaos != nil || f.birth != nil || f.blood != nil
}

// full is how many must be there for the start before the time.
func (f *battleField) full() int {
	if f.chaos != nil || f.birth != nil {
		return max(f.members, len(f.order))
	}
	return 2 * f.members
}

// battleFatal: nobody comes back to life there (IsNoResurrectWorld).
func (s *Server) battleFatal(role int64) bool {
	_, f := s.battleOf(role)
	return f != nil && (f.arena || f.chaos != nil || f.blood != nil)
}

// ---- the faction of a player ----

func (n *npcSystem) setSide(role int64, faction uint32) {
	if n == nil {
		return
	}
	if faction == 0 {
		if _, had := n.sides.LoadAndDelete(role); had {
			n.sided.Add(-1)
		}
		return
	}
	if _, had := n.sides.Swap(role, faction); !had {
		n.sided.Add(1)
	}
}

// anySide: somebody is in a battle.
func (n *npcSystem) anySide() bool { return n != nil && n.sided.Load() > 0 }

// factionOf is PlayerImpl::GetFaction.
func (n *npcSystem) factionOf(role int64) uint32 {
	if n.anySide() {
		if v, ok := n.sides.Load(role); ok {
			return v.(uint32)
		}
	}
	return playerFaction
}

// fights: the monster takes this player (or the master of this summon) for
// an enemy. Caller holds n.mu.
func (n *npcSystem) fights(o *NPC, id int64) bool {
	if isNPCID(id) {
		if _, t := n.find(id); t != nil && t.sm != nil {
			id = t.sm.master
		}
	}
	return n.factionEnemies(o.Faction)&n.factionOf(id) != 0 && n.shares(o, id)
}
