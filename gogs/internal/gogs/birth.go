package gogs

import (
	"log"
	"math/rand"
	"slices"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// birth.go: the transformation battle (platform type 5, gs EachBirthManager,
// EachBirthWorldImpl, EachBirthPlayerImpl, client PLAYER_TRANSFORM_INST;
// DYNAMIC_INSTANCE_CONFIG type 13 with an EACH_BIRTH_CONFIG: 13807).
//
// It is a battle (battle.go) with other rules: a battleField with birth set and
// all the players on one list. The central ctrl asks for it with the rpc
// InstanceCreate (From 1, platform 5) and lets the players in with login type
// 29. Everybody fights everybody, as in the chaos war (chaos.go), but:
//
//   - a death is no end: the player comes back at his own marker after the wait,
//     or for the price where he fell;
//   - a kill gives points; at the end of last_seconds the players are ranked by
//     them, the item of the rank goes to everybody who is still there;
//   - the leave button works; a lost connection is a death nobody caused;
//   - nobody is under a seal, neither before the start nor after the end.
//
// The rest is on the map: monsters with the script policy79.lua transform
// everybody at once every minute, throw balls and raise obstacles
// (mobscript.go; the transformation itself is a buff, shape.go).
//
// each_birth_inst_start names the players, each_birth_inst_kill_info tells a
// kill to all, each_birth_inst_info gives the table to who comes in late,
// each_birth_inst_result the ranks. gs sends one more packet with the result's
// id to everybody who got an award; the client would read it as a table of
// garbage, so it is not sent here.
//
// daily_limit of the template is never counted for it in gs: the client closes
// the registration by the state of the quest 2578, which the first enter gives.

const (
	platformBirth  = 5
	loginBirth     = 29
	instTypeBirth  = 13
	birthWorldType = 10 // gs.conf type, WorldType of the messages
)

// birthCfg is EACH_BIRTH_CONFIG.
type birthCfg struct {
	id, kill, item int32
	awards         [5]chaosAward
}

// birthCfgOf is the transformation battle of an instance template (nil: none).
func (s *Server) birthCfgOf(t *instTempl) *birthCfg {
	e := s.elements()
	if e == nil || t == nil || t.typ != instTypeBirth || t.mapTid <= 0 {
		return nil
	}
	if v, ok := s.battles.Load(-t.id); ok {
		return v.(*birthCfg)
	}
	c := birthCfgFrom(e, t.id)
	s.battles.Store(-t.id, c)
	return c
}

func birthCfgFrom(e *gamedata.Elements, tid int32) *birthCfg {
	for _, id := range e.IDs(e.Schema.DataType("EACH_BIRTH_CONFIG")) {
		r, err := e.GetByName("EACH_BIRTH_CONFIG", id)
		if err != nil || len(r.Raw) < 104 || int32(le32(r.Raw, 8)) != tid {
			continue
		}
		g := func(off int) int32 { return int32(le32(r.Raw, off)) }
		c := &birthCfg{id: int32(id), kill: g(12), item: g(16)}
		for i := range c.awards {
			o := 24 + 16*i
			c.awards[i] = chaosAward{g(o), g(o + 4), g(o + 8), g(o + 12)}
		}
		return c
	}
	return nil
}

// award is EachBirthTemplate::GetAwardIdx.
func (c *birthCfg) award(rank int) chaosAward {
	for _, a := range c.awards {
		if rank > 0 && int(a.upTo) >= rank {
			return a
		}
	}
	return chaosAward{}
}

// birthTempls is every transformation battle this line can make.
func (s *Server) birthTempls() []*instTempl {
	return s.instTempls(func(t *instTempl) bool { return s.birthCfgOf(t) != nil })
}

// birthCreate is EachBirthManager::CreateInstanceInGS; 0 = not possible.
func (s *Server) birthCreate(m *uproto.InstanceCreateReq) uint32 {
	t := s.instTemplOf(m.TID)
	cfg := s.birthCfgOf(t)
	if s.npcs == nil || cfg == nil || len(m.RoleList) == 0 {
		log.Printf("gogs: transformation battle %d: no such battle %d here", m.CreatorID, m.TID)
		return 0
	}
	f := newBattleField(&battleCfg{id: t.id, prepare: t.prepare, kill: cfg.kill}, int(t.maxTeam), [2][]uproto.InstanceRoleInfo{m.RoleList})
	f.birth = cfg
	for i, k := range rand.Perm(len(f.order)) { // InitFaction: markers by chance
		f.players[f.order[i]].seat = k
	}
	id := s.battleMake(t, f)
	if id == 0 {
		return 0
	}
	s.count("birth.created")
	log.Printf("gogs: transformation battle %d: instance %d (tid %d, map %d), %d players", m.CreatorID, id, t.id, t.mapTid, len(f.order))
	return id
}

// birthLogin is the part of instLogin for it (EachBirthPlayerImpl::PlayerEnterWorld).
func (s *Server) birthLogin(p *Player, inst *instWorld) {
	st := s.instSt()
	st.mu.Lock()
	b := inst.battle.players[p.RoleID]
	first, seat := !b.entered, b.seat
	b.entered, b.told = true, 0
	st.mu.Unlock()
	if x, y, z, dir, ok := s.chaosEntry(inst, seat); ok {
		p.X, p.Y, p.Z, p.Dir = x, y, z, dir
	}
	p.info.Detail.Hp, p.info.Detail.Mp = 0, 0
	tasks := []int32{inst.t.autoTask}
	if first {
		tasks = []int32{inst.t.firstTask, inst.t.autoTask}
	}
	go s.instGiveTasks(p, tasks...)
	s.count("birth.entered")
}

// birthLost is OnDisconnect: a death nobody caused.
func (s *Server) birthLost(p *Player, inst *instWorld) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if pl := inst.players[p.RoleID]; pl != nil && pl.leaving == 0 {
		inst.battle.killed(0, p.RoleID)
	}
}

// birthDecide is CalculateAward: the ranks, and what everybody gets who is there.
func (f *battleField) birthDecide(inst *instWorld) {
	f.rankings = slices.Clone(f.order)
	slices.SortFunc(f.rankings, func(a, b int64) int {
		if d := int(f.players[b].score) - int(f.players[a].score); d != 0 {
			return d
		}
		return int(min(max(a-b, -1), 1))
	})
	for i, role := range f.rankings {
		b := f.players[role]
		b.rank = i + 1
		b.items = f.birth.award(b.rank).num2 // of who has left too: the table shows it
		b.awarded = inst.players[role] != nil
	}
}

// birthAward is DoEachBirthAward.
func (s *Server) birthAward(p *Player, f *battleField) {
	st := s.instSt()
	st.mu.Lock()
	b := *f.players[p.RoleID]
	st.mu.Unlock()
	if !b.awarded {
		return
	}
	a := f.birth.award(b.rank)
	for _, it := range [2][2]int32{{f.birth.item, a.num}, {a.item2, a.num2}} {
		if it[0] > 0 && it[1] > 0 {
			s.taskEvent(p, tevDeliver, (&skillW{}).u32(uint32(it[0])).u32(uint32(it[1])).u8(1).b)
		}
	}
	s.count("birth.awarded")
	log.Printf("gogs: transformation battle: role %d: rank %d, %d points, item %d x %d", p.RoleID, b.rank, b.score, a.item2, a.num2)
}

// ---- packets ----

// birthFields is what all of its packets have about a player.
func (p *battlePlayer) birthFields() map[string]any {
	i := &p.info
	return map[string]any{"roleId": i.Roleid, "name_len": len(i.Name), "name": i.Name, "level": i.Level, "prof": i.Prof,
		"gender": i.Gender, "src_cluster_id": i.SrcClusterID}
}

// birthTable makes the list of the players, by rank when there is one.
func (f *battleField) birthTable(more func(m map[string]any, b *battlePlayer)) map[string]any {
	order := f.rankings
	if order == nil {
		order = f.order
	}
	var l []any
	for _, role := range order {
		m := f.players[role].birthFields()
		if more != nil {
			more(m, f.players[role])
		}
		l = append(l, map[string]any{"playerInfos": m})
	}
	return map[string]any{"player_count": len(l), "playerInfos": l}
}

func (f *battleField) birthStartMsg() map[string]any {
	m := f.birthTable(nil)
	m["count_down"] = battleStartSecs
	return m
}

func birthScore(m map[string]any, b *battlePlayer) {
	m["score"], m["kill_player_num"], m["death_num"] = b.score, b255(b.kills), b255(b.deaths)
}

func (f *battleField) birthInfoMsg() map[string]any { return f.birthTable(birthScore) }

func (f *battleField) birthResultMsg() map[string]any {
	return f.birthTable(func(m map[string]any, b *battlePlayer) {
		birthScore(m, b)
		m["rank"], m["item_num"] = b255(int32(b.rank)), b.items
	})
}

func birthKillMsg(k, v *battlePlayer) map[string]any {
	return map[string]any{"victim": v.birthFields(), "killer": k.birthFields()}
}

// birthTold reports whether the player gets the table now: once after he came
// in, when it has begun without him. Caller holds instState.mu.
func (f *battleField) birthTold(b *battlePlayer) bool {
	if b.told != 0 {
		return false
	}
	b.told = 1
	return f.status == battleStart || f.status == battleOpen
}
