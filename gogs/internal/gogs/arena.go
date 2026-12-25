package gogs

import (
	"encoding/binary"
	"log"

	"samnet/internal/uproto"
)

// arena.go: the arena three against three (platform type 1, gs ArenaManager,
// ArenaWorldImpl, ArenaPlayerImpl; DYNAMIC_INSTANCE_CONFIG type 6).
//
// It is a battle (battle.go) with other rules: a battleField with arena set.
// The central ctrl makes two platform teams, asks for the instance with the
// rpc InstanceCreate (From 1, platform 1, both teams) and lets the players in
// with login type 6. Against a battlefield:
//
//   - no points, no price, no exp: the fight ends when nobody of a side is
//     alive (or there), else at the end of last_seconds, then the side with
//     more damage done to players wins;
//   - nobody comes back to life, neither for free nor for crystals;
//   - no leaving by the button; who is not in the team of the side any more
//     is sent home (5 s, then a count of 30 s);
//   - an empty arena closes after 10 s.
//
// What a player has done today and this week is PlayerArena, 11 int32 in
// RoleDetail.ArenaData: every first enter counts as a fight, the end counts
// the wins. The ticket (pay_arena_ticket), the bought second go
// (reset_arena_record) and the new day are run by growthhost. The own ctrl
// decides about the registration by these numbers, so it gets them with
// SyncArenaData whenever they are new; it sends the awards by mail when the
// player is back (net_v2 arena_award.go).

const (
	platformArena    = 1
	instTypeArena    = 6
	arenaWorldType   = 4 // gs.conf type, WorldType of the messages
	arenaSide        = 3
	arenaEmptySecs   = 10
	arenaFinishMore  = 3 // seconds after count_down_on_finish
	battleFinishMore = 5 // the same on a battlefield

	arenaDataSize = 44 // PlayerArena: version, status, then
	arenaDayWin   = 8
	arenaDayAll   = 12
	arenaWeekWin  = 16
	arenaWeekAll  = 20
)

// arenaCreate is ArenaManager::CreateInstanceInGS; 0 = not possible.
func (s *Server) arenaCreate(m *uproto.InstanceCreateReq) uint32 {
	t := s.instTemplOf(m.TID)
	if s.npcs == nil || !t.isArena() || len(m.RoleList)+len(m.RoleList2) == 0 {
		log.Printf("gogs: arena: no arena %d here", m.TID)
		return 0
	}
	f := newBattleField(&battleCfg{id: t.id, prepare: t.prepare}, arenaSide, [2][]uproto.InstanceRoleInfo{m.RoleList, m.RoleList2})
	f.arena, f.teams = true, [2]int64{m.TeamID, m.TeamID2}
	id := s.battleMake(t, f)
	if id == 0 {
		return 0
	}
	s.count("arena.created")
	log.Printf("gogs: arena: instance %d (tid %d, map %d), team %d (%d) against team %d (%d)", id, t.id, t.mapTid,
		m.TeamID, len(m.RoleList), m.TeamID2, len(m.RoleList2))
	return id
}

func (t *instTempl) isArena() bool { return t != nil && t.typ == instTypeArena && t.mapTid > 0 }

// arenaTempls is every arena this line can make.
func (s *Server) arenaTempls() []*instTempl { return s.instTempls((*instTempl).isArena) }

// loginType is the PlayerLogin type ctrl lets the players of a battle in with.
func (f *battleField) loginType() uint8 {
	if f.arena {
		return loginPlatformCross
	}
	if f.blood != nil {
		return loginPlatformHome
	}
	if f.chaos != nil {
		return loginChaos
	}
	if f.birth != nil {
		return loginBirth
	}
	return loginBattle
}

// arenaOf is the arena the role is in.
func (s *Server) arenaOf(role int64) (*instWorld, *battleField) {
	if inst, f := s.battleOf(role); f != nil && f.arena {
		return inst, f
	}
	return nil, nil
}

// arenaAlive counts the players of the sides who are here and alive.
func (s *Server) arenaAlive(inst *instWorld) (alive [2]int) {
	st := s.instSt()
	st.mu.Lock()
	sides := make(map[int64]int, len(inst.players))
	for role := range inst.players {
		sides[role] = inst.battle.players[role].side
	}
	st.mu.Unlock()
	for role, side := range sides {
		if p := s.world.Get(role); p != nil && !s.isDead(p) {
			alive[side]++
		}
	}
	return alive
}

// arenaDecide is ArenaWorldImpl::CalculateResult.
func (f *battleField) arenaDecide(alive [2]int) {
	switch {
	case alive[1] == 0:
		f.win = 0
	case alive[0] == 0:
		f.win = 1
	default:
		var dmg [2]int64
		for _, p := range f.players {
			dmg[p.side] += p.dmg
		}
		f.win = b2i(dmg[0] < dmg[1])
	}
}

// arenaResultMsg is arena_result (BroadCastBattleResult).
func (f *battleField) arenaResultMsg() map[string]any {
	var l []any
	for _, role := range f.order {
		p := f.players[role]
		m := p.fields()
		m["kill_num"], m["damage"] = b255(p.kills), p.dmg
		l = append(l, m)
	}
	return map[string]any{"win_faction": f.win, "items": l}
}

// arenaLeft is the time world_status shows.
func (f *battleField) arenaLeft(t *instTempl) int {
	switch f.status {
	case battlePrepare:
		return f.timeout + int(t.lastSecs) + battleStartSecs
	case battleStart:
		return f.timeout + int(t.lastSecs)
	case battleOpen:
		return f.timeout
	}
	return 0
}

// ---- PlayerArena ----

// arenaAdd is the record with one more at the given places.
func arenaAdd(b []byte, at ...int) []byte {
	out := make([]byte, arenaDataSize)
	if len(b) >= arenaDataSize {
		copy(out, b)
	} else {
		binary.LittleEndian.PutUint32(out, 1) // version
	}
	for _, o := range at {
		binary.LittleEndian.PutUint32(out[o:], binary.LittleEndian.Uint32(out[o:])+1)
	}
	return out
}

// arenaWon: IncDayWinTimes and IncWeekWinTimes at the end of the fight.
func (s *Server) arenaWon(p *Player) {
	s.growEdit(p, "ArenaData", func(d *uproto.RoleDetail) { d.ArenaData = arenaAdd(d.ArenaData, arenaDayWin, arenaWeekWin) })
	s.count("arena.won")
}

// arenaSync is PlayerImpl::SendSyncArenaData when the record is new to ctrl.
// Caller holds r.mu.
func (s *Server) arenaSync(p *Player, r *growRole) {
	b := s.detailOf(p).ArenaData
	if len(b) < arenaDataSize || s.ctrl == nil || string(b) == r.arena {
		return
	}
	if err := s.ctrl.send(uproto.TypeSyncArenaData, &uproto.SyncArenaData{Roleid: p.RoleID, ArenaData: b}); err != nil {
		log.Printf("gogs: role %d: SyncArenaData: %v", p.RoleID, err)
		return
	}
	r.arena = string(b)
	s.count("arena.synced")
}

// arenaTick is what the arena does before the common part of battleTick: the
// end of the fight, and the players who are out of their team.
func (s *Server) arenaTick(inst *instWorld) (over bool, alive [2]int, teams map[int64]int64) {
	f := inst.battle
	st := s.instSt()
	st.mu.Lock()
	open := f.status == battleOpen
	teams = make(map[int64]int64, len(inst.players))
	for role := range inst.players {
		teams[role] = 0
	}
	st.mu.Unlock()
	for role := range teams {
		teams[role] = s.teamOf(role)
	}
	if open {
		alive = s.arenaAlive(inst)
		over = alive[0] == 0 || alive[1] == 0
	}
	return over, alive, teams
}
