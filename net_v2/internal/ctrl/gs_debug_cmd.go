package ctrl

// DebugCommand (999, gs -> ctrl), ported from the original
// UENET::DebugCommand::Handle. gs sends it from PlayerController::
// DebugCommandHandler (gs debug mode): client debug command 11 {u16 11,
// i16 tid, text} forwards "text" with that tid; 331 sends tid 9999; 60013
// sends "%d". Fields: {i64 roleid, i32 tid, octets data (ASCII args)}.
//
// Original tids:
//
//	230  "type-pool"  debug PlatformRegister (type <= 5)       ported
//	231  "tid"        TeamPlatform cancel (reason 0x87)        ported
//	232               TeamPlatform player logout               ported
//	500               ArenaManager::DebugFreshSnapshot         central only, ported
//	501, 502          broadcast to gates (gate drops 999)      no-op
//	600  ["0"|"1"]    PvpLadderMgr::EnableDailyAwardDebug      ported
//	601  ["mask"]     IntimeTopMgr::FreshIntimeTop(mask)       ported
//	1001 "a-b-c"      DBDebugCommand 1001 {i32 a, b, c} to DB  ported
//	1002 "camp"       guild joins camp without checks          ported
//	1003 "n"          camp week debug offset                   ported
//	1004              CentralCampManager::OpenServerClearCamp  central only, ported
//	1005              CampManager::Reward (weekly camp reward) ported
//	1006 "camp-role"  Camp::AddFreeRole                        ported
//	1007 "a-b"        CampInstanceManager::OnCampInstanceClose central only, ported
//	60013 "n"         RoleInfo::DebugSetReturnStatus           ported
//
// Any player can trigger these while gs debug is on, so the Go ctrl runs them
// only when gs_debug_commands is enabled ([CtrlServer] gs_debug_commands = 1
// or toggled at runtime from the admin panel); every command is logged either way.

import (
	"fmt"
	"log"
	"strconv"
	"strings"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

const (
	gsDebugPlatformRegister   = 230
	gsDebugPlatformCancel     = 231
	gsDebugPlatformLogout     = 232
	gsDebugArenaSnapshot      = 500
	gsDebugGateNoop1          = 501
	gsDebugGateNoop2          = 502
	gsDebugPvpDailyAward      = 600
	gsDebugFreshIntimeTop     = 601
	gsDebugDBCommand          = 1001
	gsDebugJoinCamp           = 1002
	gsDebugCampWeekOffset     = 1003
	gsDebugCentralCampClear   = 1004
	gsDebugCampReward         = 1005
	gsDebugCampAddFreeRole    = 1006
	gsDebugCampInstClose      = 1007
	gsDebugSetReturnStatus    = 60013
	gsDebugTeamCancelReason   = 0x87
	gsDebugMaxPlatformType    = 5
)

// GSDebugCommandsEnabled reports whether DebugCommand (999) execution is enabled.
func (s *Server) GSDebugCommandsEnabled() bool {
	if s == nil {
		return false
	}
	return s.gsDebugOn.Load()
}

// SetGSDebugCommands toggles DebugCommand (999) execution at runtime.
func (s *Server) SetGSDebugCommands(enabled bool) {
	if s == nil {
		return
	}
	s.gsDebugOn.Store(enabled)
	log.Printf("ctrl[debug] gs_debug_commands set to %v", enabled)
}

func (s *Server) handleGSDebugCommand(p *PeerConn, body []byte) {
	var msg uproto.DBDebugCommandReq // same layout: i64 roleid, i32 tid, octets data
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var line int32
	if p != nil {
		line = s.lines.LineIDForPeer(p)
	}
	raw := strings.TrimSpace(string(msg.Context))
	log.Printf("ctrl[debug] gs line %d DebugCommand role=%d tid=%d data=%s", line, msg.Roleid, msg.Cmd, printableSafe(msg.Context))
	if !s.GSDebugCommandsEnabled() {
		log.Printf("ctrl[debug] ignored: [CtrlServer] gs_debug_commands is off")
		return
	}
	switch msg.Cmd {
	case gsDebugPlatformRegister:
		var ptype, pool int32
		if n, _ := fmt.Sscanf(raw, "%d-%d", &ptype, &pool); n != 2 || ptype < 0 || ptype > gsDebugMaxPlatformType {
			log.Printf("ctrl[debug] tid 230: want \"type-pool\" with 0<=type<=%d, got %s", gsDebugMaxPlatformType, printableSafe(msg.Context))
			return
		}
		if s.platform == nil || s.roles == nil || s.gates == nil {
			return
		}
		o, ok := s.roles.GetOnline(msg.Roleid)
		if !ok {
			log.Printf("ctrl[debug] tid 230: role %d is offline", msg.Roleid)
			return
		}
		gatePeer := s.gates.Get(o.GateSID)
		if gatePeer == nil {
			log.Printf("ctrl[debug] tid 230: gate %d unavailable for role %d", o.GateSID, msg.Roleid)
			return
		}
		var teamID int64
		if s.teams != nil {
			teamID = s.teams.TeamIDOf(msg.Roleid)
		}
		reg := uproto.PlatformRegister{
			Roleid:       msg.Roleid,
			PlatformType: ptype,
			TID:          pool,
			PoolID:       pool,
			TeamID:       teamID,
			ClusterID:    s.cfg.ClusterID,
			UclientSid:   o.UclientSid,
		}
		s.platform.HandleRegister(gatePeer, encodeMsgLocal(&reg))
	case gsDebugPlatformCancel:
		if s.platform == nil {
			return
		}
		var tid int32
		if raw != "" {
			v, err := strconv.ParseInt(raw, 10, 32)
			if err != nil {
				log.Printf("ctrl[debug] tid 231: want optional \"tid\", got %s", printableSafe(msg.Context))
				return
			}
			tid = int32(v)
		}
		n := s.platform.DebugTeamCancel(msg.Roleid, tid, gsDebugTeamCancelReason)
		log.Printf("ctrl[debug] tid 231: cancelled %d role(s) tid=%d", n, tid)
	case gsDebugPlatformLogout:
		if s.platform != nil {
			s.platform.OnPlayerLogout(msg.Roleid, nil)
		}
	case gsDebugArenaSnapshot:
		if !s.cfg.CentralCS {
			log.Printf("ctrl[debug] tid 500: arena snapshot runs on central ctrl only")
			return
		}
		n := s.arena.DebugFreshSnapshot()
		log.Printf("ctrl[debug] tid 500: refreshed arena snapshot 8003 (%d entries)", n)
	case gsDebugGateNoop1, gsDebugGateNoop2:
		log.Printf("ctrl[debug] tid %d: no-op (gate drops 999)", msg.Cmd)
	case gsDebugPvpDailyAward:
		if s.pvpLadder == nil {
			return
		}
		enable := raw != "0"
		s.pvpLadder.SetDailyAwardDebug(enable)
		log.Printf("ctrl[debug] tid 600: pvp ladder daily award debug=%v", enable)
	case gsDebugFreshIntimeTop:
		if s.tops == nil {
			return
		}
		var mask int32
		if raw != "" {
			v, err := strconv.ParseInt(raw, 10, 32)
			if err != nil {
				log.Printf("ctrl[debug] tid 601: want optional integer mask, got %s", printableSafe(msg.Context))
				return
			}
			mask = int32(v)
		}
		if mask == 0 {
			mask = topMaskHourly
		}
		go s.tops.RefreshSnapshots(s, mask)
		log.Printf("ctrl[debug] tid 601: refreshing intime top snapshots mask=0x%x", mask)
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
	case gsDebugJoinCamp:
		campID, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || (campID != 1 && campID != 2) {
			log.Printf("ctrl[debug] tid 1002: want \"1\" or \"2\", got %s", printableSafe(msg.Context))
			return
		}
		if err := s.camp.DebugJoinCamp(msg.Roleid, uint8(campID)); err != nil {
			log.Printf("ctrl[debug] tid 1002 role=%d camp=%d: %v", msg.Roleid, campID, err)
		}
	case gsDebugCampWeekOffset:
		if s.camp == nil {
			return
		}
		var n int32
		if raw != "" {
			v, err := strconv.ParseInt(raw, 10, 32)
			if err != nil {
				log.Printf("ctrl[debug] tid 1003: want integer offset, got %s", printableSafe(msg.Context))
				return
			}
			n = int32(v)
		}
		s.camp.SetWeekOffset(n)
		log.Printf("ctrl[debug] tid 1003: camp week offset=%d end_week=%d", n, s.camp.EndWeek())
	case gsDebugCentralCampClear:
		if !s.cfg.CentralCS {
			log.Printf("ctrl[debug] tid 1004: central camp clear runs on central ctrl only")
			return
		}
		go s.campCentralClear()
		log.Printf("ctrl[debug] tid 1004: central camp clear started")
	case gsDebugCampReward:
		if s.cfg.CentralCS {
			log.Printf("ctrl[debug] tid 1005: camp reward runs on game server ctrls only")
			return
		}
		go s.campReward()
	case gsDebugCampAddFreeRole:
		var campID int32
		var targetRole int64
		n, _ := fmt.Sscanf(raw, "%d-%d", &campID, &targetRole)
		if n == 1 {
			targetRole = msg.Roleid
		}
		if (n != 1 && n != 2) || (campID != 1 && campID != 2) || targetRole <= 0 {
			log.Printf("ctrl[debug] tid 1006: want \"camp-role\" (or \"camp\"), got %s", printableSafe(msg.Context))
			return
		}
		if err := s.camp.AddFreeRole(uint8(campID), targetRole); err != nil {
			log.Printf("ctrl[debug] tid 1006 camp=%d role=%d: %v", campID, targetRole, err)
		}
	case gsDebugCampInstClose:
		if !s.cfg.CentralCS {
			log.Printf("ctrl[debug] tid 1007: camp instance close runs on central ctrl only")
			return
		}
		var a, b int32
		n, _ := fmt.Sscanf(raw, "%d-%d", &a, &b)
		if n == 2 {
			closed := s.campInstOnCloseOnLine(a, uint32(b))
			log.Printf("ctrl[debug] tid 1007: close line=%d inst=%d found=%v", a, b, closed)
		} else if n == 1 {
			closed := s.campInstOnCloseOnLine(0, uint32(a))
			log.Printf("ctrl[debug] tid 1007: close inst=%d found=%v", a, closed)
		} else {
			log.Printf("ctrl[debug] tid 1007: want \"line-inst\" (or \"inst\"), got %s", printableSafe(msg.Context))
		}
	case gsDebugSetReturnStatus:
		var status int32
		if raw != "" {
			v, err := strconv.ParseInt(raw, 10, 32)
			if err != nil {
				log.Printf("ctrl[debug] tid 60013: want integer status, got %s", printableSafe(msg.Context))
				return
			}
			status = int32(v)
		}
		if s.roles != nil {
			ok := s.roles.SetReturnStatus(msg.Roleid, status)
			log.Printf("ctrl[debug] tid 60013: role=%d return_status=%d updated=%v", msg.Roleid, status, ok)
		}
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
