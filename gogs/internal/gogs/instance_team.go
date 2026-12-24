package gogs

import (
	"log"
	"time"

	"samnet/internal/uproto"
)

// instance_team.go: instances of a team (type 1), hosted by gogs like the
// personal ones (instance.go).
//
// Creating, InstanceTemplateManager::CheckTeam (strict in all the data):
//   - in no team 0x17e, not the leader 0x17f, the team has an instance 0x183
//   - the team (offline members too) smaller than min_team_members or bigger
//     than the max (0: 5): 0x180 {min}; a member on another line 0x181
//   - each member: dead or not in the world 0x17d, not in the leader's world or
//     50 m or more away 0x182, then CheckPersonal (instCheck)
//   - instance_create_result (100) {code, tid, role} to the leader; the same
//     goes to the whole team as a chat message of the system role 7 (TeamChat
//     120, Msg {i32 code, i64 role, i32, i32}).
// Then every member is moved in (InstanceEnter to ctrl for each).
//
// ctrl hears of the instance (InstanceWorldImpl): GInstanceTeamInfo (659) oper
// 1 when it is made, 2 when it is closing; TeamInstanceEnter / Leave (661,
// 662) for each player. ctrl passes TeamInstanceInfo (616) to every line and
// shows it in the team panel; from there a member comes back in with
// instance_enter_req, and the leader may give the instance up when nobody is
// inside (GTeamInstanceReset 617 -> _Re 618: -1 another team, -2 players
// inside, -3 not open).
//
// Inside:
//   - only those it was made for: anybody else gets instance_enter_result
//     0x17c and goes out; 0x185 when it is over already
//   - team_ig_player_imp::OnHeartbeat: a player who left the team is told
//     after 5 s (instance_leave_time_notify {30, 1}) and sent out 30 s later;
//     back in the team in time: {-1, 0}
//   - empty (typ1Empty): it closes at once when all the original players left
//     it by themselves, else after 10 s, but not in its first 60 s
//   - its monsters are stronger by the template's ratios for the number of
//     members (InstanceManager::InitWorld, NPCSpawner::CreateMobBase); a
//     player alone gets the ratios of one member.

const (
	errInstNotOriginal = 0x17c
	errInstNotLeader   = 0x17f
	errInstTeamSize    = 0x180
	errInstTeamLine    = 0x181
	errInstTeamFar     = 0x182
	errInstTeamHas     = 0x183
	errInstInside      = 0x188

	teamInstOpen   = 1 // oper of GInstanceTeamInfo and TeamInstanceInfo
	teamInstClosed = 2

	instTeamDist2     = 2500 // 50 m
	instEmptySecs     = 10
	instOpenProtect   = 60 * time.Second
	instNoTeamBeats   = 5
	instNoTeamKick    = 30
	instNoTeamReason  = 1
	systemMsgInstance = 7 // the "role" of the chat message
	chatChannelTeam   = 2
)

// teamInst is what TeamInstanceInfo tells of a team's instance.
type teamInst struct {
	id   uint32
	line int32
}

// mobRatio is the ratio for a team of n (InitWorld: types other than 1 take
// the first one, and only types 1 and 12 use them).
func (t *instTempl) mobRatio(n int) mobRatio {
	switch t.typ {
	case 1:
		return t.ratios[min(max(n-1, 0), len(t.ratios)-1)]
	case instTypeTower:
		return t.ratios[0]
	}
	return mobRatio{1, 1, 1, 1}
}

// apply is the rest of CreateMobBase on the extend_prop of a monster (the max
// HP comes from npcWorld.mobHP).
func (r mobRatio) apply(ext []byte) {
	for _, f := range []struct {
		off   int
		ratio float32
	}{{236, r.dmg}, {240, r.dmg}, {244, r.def}, {8, r.bp}, {32, r.bp}, {36, r.bp}} {
		put32(ext, f.off, uint32(int32(float32(int32(le32(ext, f.off)))*f.ratio)))
	}
}

// teamInstOf is TeamManager::GetTeamInstanceID with its line.
func (s *Server) teamInstOf(team int64) teamInst {
	if team == 0 {
		return teamInst{}
	}
	st := s.teamSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.inst[team]
}

func (s *Server) onTeamInstanceInfo(m *uproto.TeamInstanceInfo) {
	st := s.teamSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if m.Oper == 0 || m.Oper == teamInstClosed { // older net_v2 ctrl cleared with 0
		if st.inst[m.TeamID].id == m.InstanceID {
			delete(st.inst, m.TeamID)
		}
		return
	}
	st.inst[m.TeamID] = teamInst{id: m.InstanceID, line: m.LineID}
}

// ---- creating ----

type instRefusal struct {
	code   int32
	role   int64
	p1, p2 int32
}

// teamCheck is CheckTeam; members are the team's players, p first.
func (s *Server) teamCheck(p *Player, t *instTempl) ([]*Player, instRefusal) {
	no := func(code int32) ([]*Player, instRefusal) { return nil, instRefusal{code: code} }
	st := s.teamSt()
	st.mu.Lock()
	team := st.of[p.RoleID]
	leader, size, has := st.leader[team], st.size[team], st.inst[team].id != 0
	st.mu.Unlock()
	if team == 0 {
		return no(errInstNoTeam)
	}
	if leader != p.RoleID {
		return no(errInstNotLeader)
	}
	if has {
		return no(errInstTeamHas)
	}
	mates := s.teamMates(p.RoleID)
	size = max(size, len(mates)) // ctrl told no size since this line started
	if size < int(t.minTeam) || size > int(t.maxTeam) {
		return nil, instRefusal{code: errInstTeamSize, p1: t.minTeam}
	}
	if len(mates) < size {
		return no(errInstTeamLine)
	}
	members := []*Player{p}
	for _, id := range mates {
		if id == p.RoleID {
			continue
		}
		m := s.world.Get(id)
		if m == nil {
			return nil, instRefusal{code: errInstNotUnique, role: id}
		}
		members = append(members, m)
	}
	at := s.world.snap(p)
	for _, m := range members {
		if !s.world.isReady(m) || s.isDead(m) {
			return nil, instRefusal{code: errInstNotUnique, role: m.RoleID}
		}
		v := s.world.snap(m)
		dx, dy, dz := v.X-at.X, v.Y-at.Y, v.Z-at.Z
		if v.WorldTid != at.WorldTid || dx*dx+dy*dy+dz*dz >= instTeamDist2 {
			return nil, instRefusal{code: errInstTeamFar, role: m.RoleID}
		}
		if code := s.instCheck(m, t, false); code != 0 {
			r := instRefusal{code: code, role: m.RoleID}
			if code == errInstItem {
				r.p1, r.p2 = t.itemID, t.itemNeed
			}
			return nil, r
		}
	}
	return members, instRefusal{}
}

// createTeamInstance is the team path of RequestCreateInstance.
func (s *Server) createTeamInstance(p *Player, t *instTempl) {
	team := s.teamOf(p.RoleID)
	members, no := s.teamCheck(p, t)
	if no.code != 0 {
		s.count("instance.refused")
		s.invSend(p, newPkt(s2cInstCreateResult).i32(no.code).u32(uint32(t.id)).i64(no.role))
		if team != 0 && s.ctrl != nil { // MyBroadcastMsg
			_ = s.ctrl.send(uproto.TypeTeamChat, &uproto.TeamChat{Channel: chatChannelTeam, SrcRoleid: systemMsgInstance,
				TeamID: team, Msg: (&skillW{}).i32(no.code).i64(no.role).i32(no.p1).i32(no.p2).b})
		}
		return
	}
	if !t.isOpen(instNow()) { // instance_time.go: told to the leader only
		s.count("instance.refused")
		s.instCreateResult(p, errInstClosedTime, t.id)
		return
	}
	if s.cfg.InstancesViaGS {
		s.requestCreateViaGS(p, t.id, team, members)
		return
	}
	s.hostInstance(p, t, team, members)
}

// ---- what ctrl is told ----

// instTeamInfo is GMSV::SendInstanceTeamInfo of OnCreate / OnReadyClose. The
// line keeps it at once too, ctrl's TeamInstanceInfo says the same later.
func (s *Server) instTeamInfo(inst *instWorld, oper uint8) {
	for _, team := range inst.teamIDs() {
		if team == 0 || s.ctrl == nil {
			continue
		}
		m := &uproto.GInstanceTeamInfo{TeamID: team, InstanceID: inst.id, Oper: oper}
		if oper == teamInstOpen {
			m.TemplID = inst.t.id
		}
		s.onTeamInstanceInfo(&uproto.TeamInstanceInfo{TeamID: team, LineID: s.cfg.LineID, InstanceID: inst.id, Oper: oper})
		if err := s.ctrl.send(uproto.TypeGInstanceTeamInfo, m); err != nil {
			log.Printf("gogs: instance %d: GInstanceTeamInfo: %v", inst.id, err)
		}
	}
}

// teamIDs are the teams an instance was made for: one, or two in an arena.
func (inst *instWorld) teamIDs() []int64 {
	if inst.battle != nil {
		return inst.battle.teams[:]
	}
	return []int64{inst.team}
}

// teamFor is the one of them the role belongs to.
func (inst *instWorld) teamFor(role int64) int64 {
	if inst.battle != nil {
		if b := inst.battle.players[role]; b != nil {
			return inst.battle.teams[b.side]
		}
	}
	return inst.team
}

func (s *Server) instTeamEnter(inst *instWorld, role int64) {
	team := inst.teamFor(role)
	if team == 0 || s.ctrl == nil {
		return
	}
	_ = s.ctrl.send(uproto.TypeTeamInstanceEnter, &uproto.TeamInstanceEnter{Roleid: role, TeamID: team, InstanceID: inst.id})
}

func (s *Server) instTeamLeave(inst *instWorld, role int64) {
	team := inst.teamFor(role)
	if team == 0 || s.ctrl == nil {
		return
	}
	_ = s.ctrl.send(uproto.TypeTeamInstanceLeave, &uproto.TeamInstanceLeave{Roleid: role, TeamID: team, InstanceID: inst.id})
}

// onTeamInstanceReset is InstanceWorldImpl's answer to GTeamInstanceReset.
func (s *Server) onTeamInstanceReset(m *uproto.GTeamInstanceReset) {
	re := &uproto.GTeamInstanceResetRe{Roleid: m.Roleid, TeamID: m.TeamID, LineID: m.LineID, InstanceID: m.InstanceID}
	st := s.instSt()
	st.mu.Lock()
	inst := st.byID[m.InstanceID]
	switch {
	case inst == nil: // gone already (this line restarted): ctrl may forget it
	case inst.team != m.TeamID:
		re.Retcode = -1
	case len(inst.players) > 0:
		re.Retcode = -2
	case inst.status != instStatusOpen:
		re.Retcode = -3
	default:
		inst.readyClose()
	}
	st.mu.Unlock()
	if inst == nil {
		s.onTeamInstanceInfo(&uproto.TeamInstanceInfo{TeamID: m.TeamID, InstanceID: m.InstanceID, Oper: teamInstClosed})
	}
	s.count("instance.team_reset")
	_ = s.ctrl.send(uproto.TypeGTeamInstanceResetRe, re)
}

// ---- inside ----

// teamEnterErr is InstanceWorldImpl::PlayerCanEnter and IsOriginalPlayer for a
// team's instance. Caller holds st.mu.
func (inst *instWorld) teamEnterErr(role int64) int32 {
	switch {
	case inst.team == 0:
		return 0
	case inst.status != instStatusOpen:
		return errInstNoInst
	case !inst.orig[role]:
		return errInstNotOriginal
	}
	return 0
}

// instTeams are the teams of the players inside (nil: not a team's instance).
func (s *Server) instTeams(inst *instWorld) map[int64]int64 {
	if inst.team == 0 {
		return nil
	}
	st := s.instSt()
	st.mu.Lock()
	out := make(map[int64]int64, len(inst.players))
	for role := range inst.players {
		out[role] = 0
	}
	st.mu.Unlock()
	for role := range out {
		out[role] = s.teamOf(role)
	}
	return out
}

// teamBeat is the team part of team_ig_player_imp::OnHeartbeat; true: o has a
// notice or the kick for the player.
func (pl *instPlayer) teamBeat(member bool, o *instOut) bool {
	if member {
		pl.noTeam = 0
		if pl.teamKick == 0 {
			return false
		}
		pl.teamKick = 0
		o.notify, o.count, o.reason = true, -1, 0
		return true
	}
	pl.noTeam++
	switch {
	case pl.noTeam < instNoTeamBeats:
		return false
	case pl.noTeam == instNoTeamBeats:
		pl.teamKick = instNoTeamKick
		o.notify, o.count, o.reason = true, instNoTeamKick, instNoTeamReason
		return true
	case pl.teamKick > 0:
		pl.teamKick--
		if pl.teamKick == 0 {
			o.kick, o.reason = true, instNoTeamReason
			return true
		}
	}
	return false
}

// typ1Empty is a second of a type 1 instance without players
// (InstanceWorldImpl::RunTick). Caller holds st.mu.
func (inst *instWorld) typ1Empty(age time.Duration) {
	inst.empty++
	all := len(inst.left) >= len(inst.orig)
	if inst.status == instStatusOpen {
		if !all && (inst.empty < instEmptySecs || age < instOpenProtect) {
			return
		}
		inst.result = instResultEmpty
	} else if inst.empty < instEmptySecs {
		return
	}
	inst.readyClose()
	inst.timeout = 0
}
