package ctrl

import (
	"log"
	"time"

	"samnet/internal/uproto"
)

// team_platform.go (2026-12-07): platform teams of the original ctrl
// TeamManager (CreatePlatformTeam, OnPlatformInstanceCreate, SetTeamType,
// RemovePlatformMember), used by the blood queue (blood_platform.go).
//
//   - CreatePlatformTeam: a new team of type 1 whose leader is the first
//     packed player; the packed players are its platform members, nobody is a
//     team member yet (roles keep their normal teams).
//   - The instance is created with that team id (InstanceCreateRequest
//     {from 1, platform 4, world type 8, roleid 0, team}). When it is up
//     (InstanceManager::OnInstanceCreate -> TeamInfo::OnPlatformInstanceCreate)
//     the team gets the instance, every online platform member leaves its
//     old team (reason 3), joins the platform team and gets PlayerChangeLine
//     reason 5 into the instance.
//   - Instance closed (InstanceServer::InstanceClose -> SetTeamType(team, 0)):
//     the team turns into a normal team, the platform list is cleared and the
//     members get TeamListNotify again.
//
// Central (cross-server) platform teams (ChangeCS, OnLogin on the central
// ctrl) are not handled here.

const (
	teamTypePlatform        uint8 = 1
	teamLeaveReasonPlatform int32 = 3
	platformEnterReason     int32 = 5 // PlayerChangeLine reason of a platform instance
)

// CreatePlatformTeam is TeamManager::CreatePlatformTeam.
func (tm *TeamManager) CreatePlatformTeam(members []uproto.PlatformMemberInfo) int64 {
	if len(members) == 0 {
		return 0
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	t := &TeamInfo{
		ID:              tm.allocTeamIDLocked(),
		LeaderID:        members[0].Roleid,
		TeamType:        teamTypePlatform,
		MemberSnapshots: make(map[int64]uproto.TeamMember),
		MemberStatus:    make(map[int64]uproto.TeamMemberInfo),
		OfflineSince:    make(map[int64]time.Time),
		InstMembers:     make(map[int64]bool),
	}
	for _, m := range members {
		t.PlatformMembers = append(t.PlatformMembers, m.Roleid)
	}
	tm.teams[t.ID] = t
	log.Printf("ctrl[team] platform team %d leader=%d members=%v", t.ID, t.LeaderID, t.PlatformMembers)
	return t.ID
}

// IsPlatformTeam reports a team of type 1 with platform members.
func (tm *TeamManager) IsPlatformTeam(teamID int64) bool {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	t := tm.teams[teamID]
	return t != nil && t.TeamType == teamTypePlatform && len(t.PlatformMembers) > 0
}

// DropPlatformTeam removes a platform team nobody joined (instance creation
// failed).
func (tm *TeamManager) DropPlatformTeam(teamID int64) {
	tm.mu.Lock()
	if t := tm.teams[teamID]; t != nil && t.TeamType == teamTypePlatform && len(t.Members) == 0 {
		delete(tm.teams, teamID)
	}
	tm.mu.Unlock()
}

// OnPlatformInstanceCreate is TeamManager / TeamInfo::OnPlatformInstanceCreate.
func (tm *TeamManager) OnPlatformInstanceCreate(teamID int64, lineID int32, instID uint32, tid int32) {
	tm.mu.Lock()
	t := tm.teams[teamID]
	if t == nil {
		tm.mu.Unlock()
		return
	}
	t.InstLineID, t.InstID, t.InstTemplID = lineID, instID, tid
	ids := append([]int64(nil), t.PlatformMembers...)
	tm.mu.Unlock()

	for _, id := range ids {
		o, ok := tm.srv.roles.GetOnline(id)
		if !ok {
			continue
		}
		tm.leaveForPlatform(id, teamID)
		tm.joinPlatformTeam(teamID, o)
		if o.LineID > 0 {
			if instID >= gogsInstanceBase { // instance_resume.go
				tm.srv.insts.noteResume(id, resumeInstance{inst: instID, tid: tid, line: lineID, team: teamID})
			}
			_ = tm.srv.lines.SendProtoToLine(o.LineID, uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
				Roleid:     id,
				UclientSid: o.UclientSid,
				LineID:     lineID,
				WorldPos:   uproto.UCoordinate{WorldID: instID},
				WorldTid:   tid,
				Reason:     platformEnterReason,
			})
		}
	}
}

// SetPlatformInstance updates the hosted instance coordinates on an existing
// platform team created for a central Arena match before players arrive.
func (tm *TeamManager) SetPlatformInstance(teamID int64, lineID int32, instID uint32, tid int32) {
	tm.mu.Lock()
	if t := tm.teams[teamID]; t != nil {
		t.InstLineID, t.InstID, t.InstTemplID = lineID, instID, tid
	}
	tm.mu.Unlock()
}

// JoinCentralPlatformTeam attaches a player arriving on centralcs=1 to their
// pre-allocated Arena platform team on login without issuing PlayerChangeLine.
func (tm *TeamManager) JoinCentralPlatformTeam(teamID int64, joiner *OnlineRole) {
	if teamID <= 0 || joiner == nil {
		return
	}
	tm.leaveForPlatform(joiner.RoleID, teamID)
	tm.joinPlatformTeam(teamID, joiner)
}

// leaveForPlatform is TeamManager::OnLeave(role, old team, role, 3).
func (tm *TeamManager) leaveForPlatform(roleID, platformTeam int64) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	old := tm.teams[tm.roleTeam[roleID]]
	if old == nil || old.ID == platformTeam {
		return
	}
	if old.TeamType == teamTypePlatform {
		old.removePlatformMember(roleID)
		if len(old.PlatformMembers) == 0 {
			tm.dismissLocked(old, 2)
			return
		}
		tm.removeMemberLocked(old, roleID, teamLeaveReasonPlatform)
		return
	}
	if len(old.Members) <= 2 {
		tm.dismissLocked(old, 2)
		return
	}
	tm.removeMemberLocked(old, roleID, teamLeaveReasonPlatform)
}

// joinPlatformTeam is TeamInfo::AddMember for a platform member.
func (tm *TeamManager) joinPlatformTeam(teamID int64, joiner *OnlineRole) {
	tm.mu.Lock()
	t := tm.teams[teamID]
	if t == nil || t.hasMember(joiner.RoleID) || tm.roleTeam[joiner.RoleID] != 0 {
		tm.mu.Unlock()
		return
	}
	status := TeamStatusJoin
	if len(t.Members) == 0 {
		status = TeamStatusCreate
	}
	t.Members = append(t.Members, joiner.RoleID)
	delete(t.OfflineSince, joiner.RoleID)
	tm.roleTeam[joiner.RoleID] = t.ID
	members := tm.refreshSnapshotsLocked(t)
	joinSnap := t.MemberSnapshots[joiner.RoleID]
	others := make([]int64, 0, len(t.Members))
	for _, id := range t.Members {
		if id != joiner.RoleID {
			others = append(others, id)
		}
	}
	leaderID, teamType, instLine, instID := t.LeaderID, t.TeamType, t.InstLineID, t.InstID
	tm.mu.Unlock()

	tm.sendListToRole(t, members, joiner)
	for _, o := range tm.collectOnlineTargets(others, 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamJoinMember, &uproto.TeamJoinMember{
			TeamID: teamID, Member: joinSnap, UclientSid: o.UclientSid})
	}
	tm.broadcastLineTeamStatus(teamID, leaderID, joiner.RoleID, teamType, status, uint8(len(members)), joiner.LineID)
	if instID > 0 && instLine > 0 {
		_ = tm.srv.lines.SendProtoToLine(instLine, uproto.TypeTeamInstanceInfo, &uproto.TeamInstanceInfo{
			TeamID: teamID, LineID: instLine, InstanceID: instID, Oper: 1})
	}
}

// SetTeamType is TeamManager / TeamInfo::SetTeamType: a platform team that
// loses its instance becomes a normal team.
func (tm *TeamManager) SetTeamType(teamID int64, teamType uint8) {
	tm.mu.Lock()
	t := tm.teams[teamID]
	if t == nil || t.TeamType == teamType {
		tm.mu.Unlock()
		return
	}
	if t.TeamType == teamTypePlatform {
		t.PlatformMembers = nil
	}
	t.TeamType = teamType
	if len(t.Members) == 0 {
		delete(tm.teams, teamID)
		tm.mu.Unlock()
		return
	}
	members := tm.refreshSnapshotsLocked(t)
	targets := tm.collectOnlineTargets(t.Members, 0)
	tm.mu.Unlock()
	for _, o := range targets {
		tm.sendListToRole(t, members, o)
	}
}

// removePlatformMember is TeamManager::RemovePlatformMember (a member
// leaving the team).
func (t *TeamInfo) removePlatformMember(roleID int64) {
	for i, id := range t.PlatformMembers {
		if id == roleID {
			t.PlatformMembers = append(t.PlatformMembers[:i], t.PlatformMembers[i+1:]...)
			return
		}
	}
}

// platformTeamInstanceGone is the SetTeamType(team, 0) of
// InstanceServer::InstanceClose for the team of a closed instance.
func (s *Server) platformTeamInstanceGone(instID uint32) {
	if s.teams == nil {
		return
	}
	if a, ok := s.insts.GetActive(instID); ok && a.teamID > 0 {
		s.teams.SetTeamType(a.teamID, 0)
	}
}
