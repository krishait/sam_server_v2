package ctrl

// DebugCommand (999, gs -> ctrl), ported from the original
// UENET::DebugCommand::Handle. gs sends it from PlayerController::
// DebugCommandHandler (gs debug mode): client debug command 11 {u16 11,
// i16 tid, text} forwards "text" with that tid; 331 sends tid 9999; 60013
// sends "%d". Fields: {i64 roleid, i32 tid, octets data (ASCII args)}.
//
// Original tids:
//
//	230  "type-pool"  debug PlatformRegister (type <= 5)       not ported
//	231  "tid"        TeamPlatform cancel (reason 0x87)        not ported
//	232               TeamPlatform player logout               ported
//	500               ArenaManager::DebugFreshSnapshot         central only, not ported
//	501, 502          broadcast to gates (gate drops 999)      no-op
//	600               PvpLadderMgr::EnableDailyAwardDebug      not ported
//	601               IntimeTopMgr::FreshIntimeTop(0)          not ported
//	1001 "a-b-c"      DBDebugCommand 1001 {i32 a, b, c} to DB  ported
//	1002 "camp"       guild joins camp without checks          not ported
//	1003 "n"          camp week debug offset                   not ported
//	1004              CentralCampManager::OpenServerClearCamp  central only, not ported
//	1005              CampManager::Reward (weekly camp reward) ported
//	1006 "camp-role"  Camp::AddFreeRole                        not ported
//	1007 "a-b"        CampInstanceManager::OnCampInstanceClose central only, not ported
//	60013 "n"         RoleInfo::DebugSetReturnStatus           not ported
//
// Any player can trigger these while gs debug is on, so the Go ctrl runs them
// only with [CtrlServer] gs_debug_commands = 1 (default off); every command
// is logged either way.

import (
	"fmt"
	"log"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

const (
	gsDebugPlatformLogout = 232
	gsDebugDBCommand      = 1001
	gsDebugCampReward     = 1005
)

func (s *Server) handleGSDebugCommand(p *PeerConn, body []byte) {
	var msg uproto.DBDebugCommandReq // same layout: i64 roleid, i32 tid, octets data
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var line int32
	if p != nil {
		line = s.lines.LineIDForPeer(p)
	}
	log.Printf("ctrl[debug] gs line %d DebugCommand role=%d tid=%d data=%s", line, msg.Roleid, msg.Cmd, printableSafe(msg.Context))
	if !s.cfg.GSDebugCommands {
		log.Printf("ctrl[debug] ignored: [CtrlServer] gs_debug_commands is off")
		return
	}
	switch msg.Cmd {
	case gsDebugPlatformLogout:
		if s.platform != nil {
			s.platform.OnPlayerLogout(msg.Roleid, nil)
		}
	case gsDebugDBCommand:
		ctx, ok := gsDebugDBContext(msg.Context)
		if !ok {
			log.Printf("ctrl[debug] tid 1001: want \"a-b-c\", got %s", printableSafe(msg.Context))
			return
		}
		go func(roleID int64) {
			code, _, err := s.AdminDebugCommand(roleID, gsDebugDBCommand, ctx)
			log.Printf("ctrl[debug] DBDebugCommand 1001 role=%d: retcode %d err %v", roleID, code, err)
		}(msg.Roleid)
	case gsDebugCampReward:
		if s.cfg.CentralCS {
			log.Printf("ctrl[debug] tid 1005: camp reward runs on game server ctrls only")
			return
		}
		go s.campReward()
	default:
		log.Printf("ctrl[debug] tid %d is not supported by the Go ctrl", msg.Cmd)
	}
}

// gsDebugDBContext is the 1001 payload: OctetsStream {i32 a, i32 b, i32 c}
// from "a-b-c" (sscanf "%d-%d-%d" must read 3), zeros when the text is empty.
func gsDebugDBContext(data []byte) ([]byte, bool) {
	var a, b, c int32
	if len(data) > 0 {
		if n, _ := fmt.Sscanf(string(data), "%d-%d-%d", &a, &b, &c); n != 3 {
			return nil, false
		}
	}
	w := gnet.NewWriter(12)
	w.I32(a)
	w.I32(b)
	w.I32(c)
	return w.Bytes(), true
}
