package ctrl

// CommonCommand (gs -> ctrl) ids the other files do not handle, ported from
// the original UENET::CommonCommand::Handle table (ctrl 0xe106e0):
//
//	2  g2c_remote_message:   forward the command to the line of role p1_64
//	6  g2c_offline_robot:    offline hosting on / ended (offline_robot.go)
//	24 g2c_enter_chaos_maze: send role p1_64 to the chaos maze gate world
//
// Ids 1 (call_teammate) and 3 (player_low_vital_notify) have empty handlers
// in the original.

import (
	"log"

	"samnet/internal/uproto"
)

const (
	commonCmdRemoteMessage  = 2
	commonCmdEnterChaosMaze = 24

	chaosMazeRetClosed            = 1263 // 0x4ef: ChaosMazeEnter_Re when the maze is not open
	changeLineReasonChaosMazeGate = 30   // PlayerChangeLine reason of g2c_enter_chaos_maze
)

// handleCommonCmdExt consumes the CommonCommand ids above.
func (s *Server) handleCommonCmdExt(msg *uproto.CommonCommand) bool {
	switch msg.Cmd {
	case commonCmdRemoteMessage:
		s.ccRemoteMessage(msg)
		return true
	case commonCmdEnterChaosMaze:
		s.ccEnterChaosMaze(msg.P1_64)
		return true
	case commonCmdOfflineRobot:
		s.ccOfflineRobot(msg)
		return true
	}
	return false
}

// ccRemoteMessage is g2c_remote_message: the command goes as is (cmd 2) to
// the line the target role is on; nothing happens when it is offline.
func (s *Server) ccRemoteMessage(msg *uproto.CommonCommand) {
	o, ok := s.roles.GetOnline(msg.P1_64)
	if !ok || o.LineID <= 0 {
		return
	}
	fwd := *msg
	fwd.Cmd = commonCmdRemoteMessage
	_ = s.lines.SendProtoToLine(o.LineID, uproto.TypeCommonCommand, &fwd)
}

// ccEnterChaosMaze is g2c_enter_chaos_maze:
//   - maze not open (status != 0): ChaosMazeEnter_Re retcode 1263 to the line;
//   - no gate world registered: nothing;
//   - otherwise the role leaves its team platform / instance queues, a line
//     hosting the gate world is chosen (team aware, forced), the role is
//     recorded as entering and gets PlayerChangeLine reason 30 to the gate.
func (s *Server) ccEnterChaosMaze(roleID int64) {
	m := s.chaosMaze
	if m == nil || roleID <= 0 {
		return
	}
	o, online := s.roles.GetOnline(roleID)
	if m.Status() != 0 {
		if online && o.LineID > 0 {
			_ = s.lines.SendProtoToLine(o.LineID, uproto.TypeChaosMazeEnterRe, &uproto.ChaosMazeEnterRe{Roleid: roleID, Retcode: chaosMazeRetClosed})
		}
		return
	}
	m.mu.RLock()
	gate := m.gateWorldTID
	m.mu.RUnlock()
	if gate == 0 || !online || o.LineID <= 0 {
		return
	}
	s.homeLeaveQueues(roleID) // TeamPlatformDisband / ClearPlayerAllInstanceEnroll
	line := s.worlds.ChooseLineForTeam(s.lines, gate, s.teamLineCounter(roleID), o.LineID, 0, true)
	if line <= 0 {
		log.Printf("ctrl[chaos] enter role=%d: no line hosts gate world %d", roleID, gate)
		return
	}
	var fromWorld int32
	var fromPos uproto.UCoordinate
	s.roles.mu.RLock()
	if o.OldPos.valid {
		fromWorld = o.OldPos.worldTid
		fromPos = uproto.UCoordinate{X: o.OldPos.x, Y: o.OldPos.y, Z: o.OldPos.z}
	}
	usid, curLine := o.UclientSid, o.LineID
	s.roles.mu.RUnlock()
	m.PlayerEnter(roleID, gate, curLine, fromWorld, fromPos)
	_ = s.lines.SendProtoToLine(curLine, uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
		Roleid:     roleID,
		UclientSid: usid,
		LineID:     line,
		WorldTid:   gate,
		Reason:     changeLineReasonChaosMazeGate,
	})
	log.Printf("ctrl[chaos] enter role=%d gate world %d -> line %d", roleID, gate, line)
}
