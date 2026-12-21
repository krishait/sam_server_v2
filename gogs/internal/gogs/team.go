package gogs

import (
	"sync"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// team.go: teams (groups) on the line.
//
// The team itself (invite, apply, leave, leader, the member list the client
// shows) is ctrl's (net_v2 ctrl team_manager.go). Original gs, per line:
//   - ctrl broadcasts TeamStatus (615 {team, leader, role, type, status,
//     size, extra}) to every line: team_status -> TeamManager::PlayerJoinTeam
//     (0 create, 1 join), PlayerLeaveTeam (2), DisbandTeam (3), ChangeLeader
//     (4). PlayerLogin carries the team of a role that comes in.
//   - player_team::HandleTeamManOperationMsg: object state 0x10000 in team,
//     0x20000 leader (player_info / self_info state), and player_in_team
//     (112 {id, u8 in team + leader}) to the player and the players around
//     when one of the two changes.
//   - player_team::OnHeartbeat (every second) -> TeamManager::OnPlayerSyncData:
//     when the member's data changed (Team::member_node_t::Refresh: combat,
//     HP, MP, max HP/MP, world, position, ...) or it just joined,
//     GMSV::SendTeamMemberInfo = GTeamMemberInfo (621) to ctrl, which passes
//     it to the members (the HP bars and places of the team panel).
//   - C2S team_get_teammate_pos (47, up to 4 ids): teammate_pos (113 {team,
//     id, pos, world}) for each member gs has data of (members on this line).
//   - libskill: IsInTeam and TeamEnchant (skills on the team, skillhost op
//     0x17 gives skillhost the team of a player).
//   - the team's instance: TeamInstanceInfo (616), GTeamInstanceReset (617)
//     (instance_team.go).
// Experience, drops and quests shared by the team: skillhost. Not here yet:
// pickup notes (GTeamPickup), wallow / PK level (0).

const (
	stateTeam       = uint64(0x10000) // gs object state: in a team
	stateTeamLeader = uint64(0x20000) // gs object state: team leader

	teamStatusCreate   = 0
	teamStatusJoin     = 1
	teamStatusLeave    = 2
	teamStatusDismiss  = 3
	teamStatusAbdicate = 4

	teamBeat     = time.Second      // player_team::OnHeartbeat
	combatWindow = 10 * time.Second // gs combat timer (10 heartbeats after a hit)
)

type teamState struct {
	mu     sync.Mutex
	of     map[int64]int64                 // local role -> team
	leader map[int64]int64                 // team -> leader (all teams ctrl told about)
	size   map[int64]int                   // team -> member count, offline ones too
	inst   map[int64]teamInst              // team -> its instance (instance_team.go)
	shown  map[int64]uint8                 // local role -> player_in_team value last sent
	sent   map[int64]uproto.TeamMemberInfo // last GTeamMemberInfo of a local role
	force  map[int64]bool                  // send GTeamMemberInfo at the next beat
	stop   chan struct{}

	queue   []*uproto.TeamStatus // from ctrl, not handled yet
	working bool
}

func (s *Server) teamSt() *teamState {
	s.teamOnce.Do(func() {
		s.team = &teamState{of: map[int64]int64{}, leader: map[int64]int64{}, size: map[int64]int{},
			inst: map[int64]teamInst{}, shown: map[int64]uint8{},
			sent: map[int64]uproto.TeamMemberInfo{}, force: map[int64]bool{}}
	})
	return s.team
}

// teamOf is the role's team (0 none).
func (s *Server) teamOf(role int64) int64 {
	st := s.teamSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.of[role]
}

// teamBits is the role's team state (stateTeam, stateTeamLeader).
func (s *Server) teamBits(role int64) uint64 {
	st := s.teamSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return teamBitsLocked(st, role)
}

func teamBitsLocked(st *teamState, role int64) uint64 {
	t := st.of[role]
	if t == 0 {
		return 0
	}
	if st.leader[t] == role {
		return stateTeam | stateTeamLeader
	}
	return stateTeam
}

// teamMates are the local members of the role's team, the role too.
func (s *Server) teamMates(role int64) []int64 {
	st := s.teamSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	t := st.of[role]
	if t == 0 {
		return nil
	}
	var out []int64
	for r, rt := range st.of {
		if rt == t {
			out = append(out, r)
		}
	}
	return out
}

// teamLogin: PlayerLogin carries the role's team.
func (s *Server) teamLogin(role, team int64) {
	st := s.teamSt()
	st.mu.Lock()
	if team != 0 {
		st.of[role] = team
		st.force[role] = true
	} else {
		delete(st.of, role)
	}
	delete(st.shown, role)
	delete(st.sent, role)
	st.mu.Unlock()
	if team != 0 {
		s.startTeamBeat()
	}
}

// teamEnter: the client entered the world (self_info carried the state).
func (s *Server) teamEnter(p *Player) {
	st := s.teamSt()
	st.mu.Lock()
	st.shown[p.RoleID] = teamShown(teamBitsLocked(st, p.RoleID))
	st.mu.Unlock()
}

// teamLeave: the role left the line (ctrl keeps the team).
func (s *Server) teamLeave(role int64) {
	st := s.teamSt()
	st.mu.Lock()
	delete(st.of, role)
	delete(st.shown, role)
	delete(st.sent, role)
	delete(st.force, role)
	st.mu.Unlock()
}

func teamShown(bits uint64) uint8 {
	v := uint8(0)
	if bits&stateTeam != 0 {
		v++
	}
	if bits&stateTeamLeader != 0 {
		v++
	}
	return v
}

// onTeamStatus is ctrl TeamStatus (615).
func (s *Server) onTeamStatus(m *uproto.TeamStatus) {
	st := s.teamSt()
	st.mu.Lock()
	touched := map[int64]bool{}
	before := map[int64]int64{} // team of the local roles before
	for r, t := range st.of {
		if t == m.TeamID || r == m.Roleid {
			before[r] = t
		}
	}
	old := st.leader[m.TeamID]
	st.size[m.TeamID] = int(m.MemberSize)
	switch m.Status {
	case teamStatusCreate, teamStatusJoin:
		st.leader[m.TeamID] = m.LeaderID
		if s.world.Get(m.Roleid) != nil {
			if st.of[m.Roleid] != m.TeamID {
				st.force[m.Roleid] = true
			}
			st.of[m.Roleid] = m.TeamID
			touched[m.Roleid] = true
		}
	case teamStatusLeave:
		if st.of[m.Roleid] == m.TeamID {
			delete(st.of, m.Roleid)
			delete(st.sent, m.Roleid)
			delete(st.force, m.Roleid)
			touched[m.Roleid] = true
		}
		st.leader[m.TeamID] = m.LeaderID
	case teamStatusDismiss:
		for r, t := range st.of {
			if t == m.TeamID {
				delete(st.of, r)
				delete(st.sent, r)
				delete(st.force, r)
				touched[r] = true
			}
		}
		delete(st.leader, m.TeamID)
		delete(st.size, m.TeamID)
		delete(st.inst, m.TeamID)
	case teamStatusAbdicate:
		st.leader[m.TeamID] = m.LeaderID
	}
	if old != st.leader[m.TeamID] {
		touched[old] = true
		touched[st.leader[m.TeamID]] = true
	}
	type change struct {
		role  int64
		team  int64
		shown uint8
		skill bool // the team changed: tell skillhost
		show  bool // in team / leader changed: player_in_team
	}
	var out []change
	for r := range touched {
		if r == 0 || s.world.Get(r) == nil {
			continue
		}
		v := teamShown(teamBitsLocked(st, r))
		last, seen := st.shown[r]
		c := change{role: r, team: st.of[r], shown: v, skill: before[r] != st.of[r], show: (seen && last != v) || (!seen && v != 0)}
		if !c.skill && !c.show {
			continue
		}
		st.shown[r] = v
		out = append(out, c)
	}
	st.mu.Unlock()
	s.count("team.status")
	for _, c := range out {
		p := s.world.Get(c.role)
		if p == nil {
			continue
		}
		if c.skill && s.combat != nil {
			s.combat.link.send(0x17, (&skillW{}).i64(c.role).i64(c.team))
		}
		if !c.show || !s.world.isReady(p) {
			continue // self_info carries the state
		}
		if pkt, err := s.spec.Encode(gsproto.S2C, "player_in_team", map[string]any{"id": c.role, "state": c.shown}); err == nil {
			s.deliverS2C(combatAround, c.role, pkt)
		}
	}
	if len(out) > 0 {
		s.startTeamBeat()
	}
}

// queueTeamStatus handles the TeamStatus of ctrl in their order (create, then
// join: the member count must be the last one), off the ctrl read loop.
func (s *Server) queueTeamStatus(m *uproto.TeamStatus) {
	st := s.teamSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	st.queue = append(st.queue, m)
	if st.working {
		return
	}
	st.working = true
	go func() {
		for {
			st.mu.Lock()
			if len(st.queue) == 0 {
				st.working = false
				st.mu.Unlock()
				return
			}
			next := st.queue[0]
			st.queue = st.queue[1:]
			st.mu.Unlock()
			s.onTeamStatus(next)
		}
	}()
}

// onTeamCtrl takes the team protocols of ctrl; false = not one.
func (s *Server) onTeamCtrl(typeID uint32, payload []byte) bool {
	switch typeID {
	case uproto.TypeTeamStatus:
		var m uproto.TeamStatus
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.queueTeamStatus(&m)
		}
		return true
	case uproto.TypeTeamInstanceInfo: // instance_team.go
		var m uproto.TeamInstanceInfo
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.onTeamInstanceInfo(&m)
		}
		return true
	case uproto.TypeGTeamInstanceReset:
		var m uproto.GTeamInstanceReset
		if m.Decode(gnet.NewReader(payload)) == nil {
			go s.onTeamInstanceReset(&m)
		}
		return true
	}
	return false
}

// ---- GTeamMemberInfo every second ----

func (s *Server) startTeamBeat() {
	st := s.teamSt()
	st.mu.Lock()
	if st.stop != nil {
		st.mu.Unlock()
		return
	}
	st.stop = make(chan struct{})
	stop := st.stop
	st.mu.Unlock()
	go func() {
		t := time.NewTicker(teamBeat)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				s.teamTick()
			}
		}
	}()
}

func (s *Server) stopTeamBeat() {
	if s.team == nil {
		return
	}
	st := s.team
	st.mu.Lock()
	if st.stop != nil {
		close(st.stop)
		st.stop = nil
	}
	st.mu.Unlock()
}

// teamMemberInfo is what gs Team::member_node_t keeps of a member.
func (s *Server) teamMemberInfo(p *Player, now time.Time) uproto.TeamMemberInfo {
	v := s.world.snap(p)
	info := uproto.TeamMemberInfo{Roleid: p.RoleID, WorldTid: s.mapTid(v.WorldTid), PosX: v.X, PosY: v.Y, PosZ: v.Z}
	if s.combat != nil {
		if a, ok := s.combat.actor(p.RoleID); ok && a.known {
			info.HP, info.MaxHP, info.MP, info.MaxMP = a.hp, a.maxHP, a.mp, a.maxMP
			if !a.combatAt.IsZero() && now.Sub(a.combatAt) < combatWindow {
				info.CombatState = 1
			}
		}
	}
	return info
}

// teamTick: player_team::OnHeartbeat of every local member.
func (s *Server) teamTick() {
	st := s.teamSt()
	st.mu.Lock()
	roles := make(map[int64]int64, len(st.of))
	for r, t := range st.of {
		roles[r] = t
	}
	st.mu.Unlock()
	now := time.Now()
	for r, t := range roles {
		p := s.world.Get(r)
		if p == nil || !s.world.isReady(p) {
			continue
		}
		info := s.teamMemberInfo(p, now)
		st.mu.Lock()
		if st.of[r] != t {
			st.mu.Unlock()
			continue
		}
		last, had := st.sent[r]
		send := st.force[r] || !had || last != info
		if send {
			st.sent[r] = info
			delete(st.force, r)
		}
		st.mu.Unlock()
		if send {
			_ = s.ctrl.send(uproto.TypeGTeamMemberInfo, &uproto.GTeamMemberInfo{TeamID: t, Roleid: r, Info: info})
			s.count("team.member_info")
		}
	}
}

// ---- client commands ----

// handleTeamCmd: team_get_teammate_pos (47); false = not a team command.
func (s *Server) handleTeamCmd(p *Player, name string, data []byte) bool {
	if name != "team_get_teammate_pos" {
		return false
	}
	// PlayerController::CommandHandler: at most 4 ids (size <= 0x24), only in a team
	if len(data) > 0x24 || len(data) < 4 {
		return true
	}
	t := s.teamOf(p.RoleID)
	if t == 0 {
		return true
	}
	for _, id := range parseQueryIDs(data) {
		if s.teamOf(id) != t { // player_team::GetMemberPos: members gs has data of
			continue
		}
		o := s.world.Get(id)
		if o == nil {
			continue
		}
		v := s.world.snap(o)
		world := v.WorldTid // the world's tag: an instance's id
		if inst := s.instOfKey(v.WorldTid); inst != nil {
			world = int32(inst.id)
		}
		s.sendCmd(p, "teammate_pos", map[string]any{"team_id": t, "id": id, "x": v.X, "y": v.Y, "z": v.Z, "inst_id": world})
	}
	return true
}
