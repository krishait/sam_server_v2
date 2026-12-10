package ctrl

// Offline robot ("离线挂机", offline hosting), ported from the original ctrl:
//
// gs PlayerController::CommandHandler starts PlayerAI (robot mode) and sends
// CommonCommand 6 {p1_64 role, p2_64 0}; PlayerAI::OnHeartbeat sends
// CommonCommand 6 {p1_64 role, p2_64 1} when the hosting time (reputation 55)
// runs out ("leave_robot_mode").
//
// ctrl g2c_offline_robot:
//   - p2 0: AccountLogout(acc, false, 2): RoleInfo+0x58 (robot) = 1; the role
//     leaves its team view (TeamPlatformDisband + TeamManager::RoleOffline
//     mode 3) or its instance queues. Account and role stay online.
//   - p2 1: KickoutAccount(account, sid, cause 33).Handle: kick to the gate,
//     then AccountLogout(acc, true, 0): PlayerOffline reason 1 to the line.
//
// AccountLogout with force false (StatusAnnounce = client gone, gate link
// lost) returns early for a robot role on a non central ctrl, so the role
// keeps playing in gs without a client. A new login of the account kicks it
// (handleAccountLogin), and LineServer::OnDelSession kicks the robots of a
// lost line (DelDisconnectOfflineRobot, cause 2).
//
// Go: OnlineRole.Robot is the flag. A robot whose client is gone keeps its
// AccountSession and OnlineRole with GateSID 0 (no gate link has sid 0), so
// gate cleanups skip it and messages to it are dropped.

import (
	"log"

	"samnet/internal/uproto"
)

const (
	commonCmdOfflineRobot = 6

	kickCauseRobotEnd     = 33 // 0x21: g2c_offline_robot p2 1
	kickCauseRobotLineOff = 2  // DelDisconnectOfflineRobot
	robotDetachedGateSID  = 0

	// kickCauseOtherDevice is the cause the C++ ctrl puts in KickoutAccount
	// when the account logs in again (AccountLogin::TryLogin, QueueManager,
	// KickoutRemoteAccount::Handle): 0x21 = NET_ERROR.ERR_KICKOUT, which the
	// client shows as "logged in on another device" and does not reconnect.
	kickCauseOtherDevice = 33
)

// ccOfflineRobot is g2c_offline_robot.
func (s *Server) ccOfflineRobot(msg *uproto.CommonCommand) {
	roleID := msg.P1_64
	o, ok := s.roles.GetOnline(roleID)
	if !ok {
		return
	}
	s.roles.mu.RLock()
	aid := o.AccountID
	s.roles.mu.RUnlock()
	if len(aid) > 0 && s.acct.Get(aid) == nil {
		return // original: role without AccountInfo
	}
	switch msg.P2_64 {
	case 0:
		s.robotStart(roleID)
	case 1:
		if s.robotKickout(roleID, kickCauseRobotEnd) {
			log.Printf("ctrl[robot] role=%d offline hosting ended: account kicked (cause %d)", roleID, kickCauseRobotEnd)
		}
	}
}

// robotStart is AccountLogout(acc, false, 2).
func (s *Server) robotStart(roleID int64) {
	if s.cfg.CentralCS {
		// Original: reason 2 on the central ctrl falls through to a normal
		// logout; the client disconnect that follows does the same here.
		return
	}
	s.roles.mu.Lock()
	o := s.roles.online[roleID]
	if o != nil {
		o.Robot = true
	}
	s.roles.mu.Unlock()
	if o == nil {
		return
	}
	var teamID int64
	if s.teams != nil {
		teamID = s.teams.TeamIDOf(roleID)
	}
	s.homeLeaveQueues(roleID) // TeamPlatformDisband / ClearPlayerAllInstanceEnroll
	if teamID != 0 {
		s.teams.OnRoleOfflineMode(roleID, TeamOfflineCross) // RoleOffline(team, role, 3)
	}
	log.Printf("ctrl[robot] role=%d offline hosting on (team %d)", roleID, teamID)
}

// isRobotRole reports whether the online role is in offline hosting.
func (s *Server) isRobotRole(roleID int64) bool {
	s.roles.mu.RLock()
	defer s.roles.mu.RUnlock()
	o := s.roles.online[roleID]
	return o != nil && o.Robot
}

// robotKeepOnStatusAnnounce is the early return of AccountLogout(acc, false)
// for a robot: the client is gone (StatusAnnounce status 0) but the role keeps
// playing in gs. Returns true when the announce was consumed.
func (s *Server) robotKeepOnStatusAnnounce(aid []byte, gateSID, uclientSID uint32) bool {
	if s.cfg.CentralCS {
		return false
	}
	sess := s.acct.Get(aid)
	if sess == nil || sess.GateSID != gateSID || sess.UclientSid != uclientSID || sess.RoleID <= 0 {
		return false
	}
	if !s.robotDetach(sess.RoleID, gateSID, uclientSID) {
		return false
	}
	log.Printf("ctrl[robot] role=%d client gone, offline hosting keeps it in gs", sess.RoleID)
	return true
}

// robotKeepOnStatusSync is PlayerStatusSync::Handle (ctrl 0x4fa184) for a
// robot: the original calls AccountLogout(acc, false, 0) when the role is
// online on the same gate id / uclient sid, and that returns early for a
// robot, so nothing goes to gs. The gate sends this PlayerStatusSync for every
// gs PlayerHeartBeat of a role whose client session is gone; forwarding it to
// the line made gs run player_not_online and drop the robot, so friends saw it
// offline instead of with the robot mark (line -1).
func (s *Server) robotKeepOnStatusSync(roleID int64, gateID int32, uclientSID uint32) bool {
	if s.cfg.CentralCS {
		return false
	}
	s.roles.mu.RLock()
	defer s.roles.mu.RUnlock()
	o := s.roles.online[roleID]
	return o != nil && o.Robot && o.GateID == gateID && o.UclientSid == uclientSID
}

// robotDetach moves a robot role and its account session off the gate link.
func (s *Server) robotDetach(roleID int64, gateSID, uclientSID uint32) bool {
	s.roles.mu.Lock()
	o := s.roles.online[roleID]
	if o == nil || !o.Robot || o.GateSID != gateSID || o.UclientSid != uclientSID {
		s.roles.mu.Unlock()
		return false
	}
	o.GateSID = robotDetachedGateSID
	aid := o.AccountID
	s.roles.mu.Unlock()
	s.acct.mu.Lock()
	if a := s.acct.byID[string(aid)]; a != nil && a.GateSID == gateSID && a.UclientSid == uclientSID {
		a.GateSID = robotDetachedGateSID
	}
	s.acct.mu.Unlock()
	return true
}

// robotDetachGate is DisconnectGateAccounts for robots: they stay in gs.
func (s *Server) robotDetachGate(gateSID uint32) {
	if s.cfg.CentralCS || gateSID == robotDetachedGateSID {
		return
	}
	type key struct {
		role int64
		usid uint32
	}
	var robots []key
	s.roles.mu.RLock()
	for id, o := range s.roles.online {
		if o.Robot && o.GateSID == gateSID {
			robots = append(robots, key{id, o.UclientSid})
		}
	}
	s.roles.mu.RUnlock()
	for _, r := range robots {
		if s.robotDetach(r.role, gateSID, r.usid) {
			log.Printf("ctrl[robot] role=%d gate link lost, offline hosting keeps it in gs", r.role)
		}
	}
}

// robotKickLine is DelDisconnectOfflineRobot(line): robots of a lost gs line
// are kicked (cause 2) before the line cleanup drops its roles.
func (s *Server) robotKickLine(lineID int32) {
	var ids []int64
	s.roles.mu.RLock()
	for id, o := range s.roles.online {
		if o.Robot && o.LineID == lineID {
			ids = append(ids, id)
		}
	}
	s.roles.mu.RUnlock()
	for _, id := range ids {
		if s.robotKickout(id, kickCauseRobotLineOff) {
			log.Printf("ctrl[robot] role=%d kicked: gs line %d lost", id, lineID)
		}
	}
}

// robotKickout is KickoutAccount::Handle on ctrl for the role's account:
// KickoutAccount to the gate when the client is still there, then a forced
// logout (PlayerOffline reason 1 to the line, offline pending until gs
// answers).
func (s *Server) robotKickout(roleID int64, cause int32) bool {
	removed, ok := s.roles.RemoveOnlineIf(roleID, func(*OnlineRole) bool { return true })
	if !ok {
		return false
	}
	if len(removed.AccountID) > 0 {
		s.acct.RemoveIfMatch(removed.AccountID, removed.GateSID, removed.UclientSid)
	}
	s.finalizeRoleOffline(removed, 1, true)
	if removed.GateSID != robotDetachedGateSID {
		_ = s.gates.SendProtoToGate(removed.GateSID, uproto.TypeKickoutAccount, &uproto.KickoutAccount{
			Accountid:  removed.AccountID,
			UclientSid: removed.UclientSid,
			Cause:      cause,
		})
	}
	return true
}

// friendLine is the line id shown in friend / enemy / temp friend lists and
// GetExtraInfo: -1 for a role in offline hosting (GetFriends, AddEnemy,
// AddTempFriend, AddOnlineFrined, AddFriendResponse, GetExtraInfo,
// GetEnemyList, GetTempFriends check RoleInfo+0x58).
func (s *Server) friendLine(o *OnlineRole) int32 {
	s.roles.mu.RLock()
	defer s.roles.mu.RUnlock()
	if o.Robot {
		return -1
	}
	return o.LineID
}
