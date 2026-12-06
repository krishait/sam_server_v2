package ctrl

import (
	"encoding/binary"
	"log"
	"sort"
	"sync"
	"sync/atomic"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func decodeProto(b []byte, m interface{ Decode(*gnet.Reader) error }) error {
	return m.Decode(gnet.NewReader(b))
}

// Server implements the unified Go GNET `ctrl` service (`GateHub`, `LineHub`,
// `DBLink`, `QueryLink`, optional `BillingLink`/`HestiaLink`, `CommonDataMan`,
// `AccountManager`/`RoleInfoManager`, and `PostOffice`).
type Server struct {
	cfg  Config
	auth *AuthChecker

	gates   *GateHub
	lines   *LineHub
	db      *ReconnectClient
	query   *ReconnectClient
	billing *ReconnectClient
	hestia  *ReconnectClient

	commonData *CommonDataMan
	postOffice *PostOffice
	acct       *AccountManager
	roles      *RoleInfoManager
	worlds     *WorldManager
	insts      *InstanceManager
	leagues    *LeagueManager
	tops       *IntimeTopManager
	pvpLadder  *PvpLadderManager

	statsMu     sync.Mutex
	protoCounts map[uint32]uint64
	unknownIDs  map[uint32]uint64
	authOK      atomic.Uint64
	authFail    atomic.Uint64
}

// NewServer constructs a Ctrl Server from cfg and auth checker.
func NewServer(cfg Config, auth *AuthChecker) *Server {
	if auth == nil {
		auth = NewPermissiveAuthChecker()
	}
	s := &Server{
		cfg:         cfg,
		auth:        auth,
		acct:        newAccountManager(),
		roles:       newRoleInfoManager(),
		worlds:      newWorldManager(),
		insts:       newInstanceManager(),
		leagues:     newLeagueManager(),
		tops:        newIntimeTopManager(),
		pvpLadder:   newPvpLadderManager(),
		protoCounts: make(map[uint32]uint64),
		unknownIDs:  make(map[uint32]uint64),
	}
	s.commonData = newCommonDataMan(s)
	s.postOffice = newPostOffice(s)
	s.gates = newGateHub(cfg.CtrlListen, cfg.TCPNoDelay, s)
	s.lines = newLineHub(cfg.LineListen, cfg.TCPNoDelay, s)
	s.db = newReconnectClient("db", cfg.DBAddr, cfg.TCPNoDelay, s.onDBConnect, s.onDBFrame, s.onDBRPC)
	s.query = newReconnectClient("query", cfg.QueryAddr, cfg.TCPNoDelay, nil, s.onQueryFrame, nil)
	if cfg.BillingAddr != "" {
		s.billing = newReconnectClient("billing", cfg.BillingAddr, cfg.TCPNoDelay, s.onBillingConnect, s.onBillingFrame, nil)
	}
	if cfg.HestiaAddr != "" {
		s.hestia = newReconnectClient("hestia", cfg.HestiaAddr, cfg.TCPNoDelay, s.onHestiaConnect, s.onHestiaFrame, nil)
	}
	return s
}

// Start starts outbound links (`DB`, `Query`, optional `Billing`/`Hestia`) and listeners (`GateHub`, `LineHub`).
func (s *Server) Start() error {
	s.db.Start()
	s.query.Start()
	if s.billing != nil {
		s.billing.Start()
	}
	if s.hestia != nil {
		s.hestia.Start()
	}
	if err := s.gates.Start(); err != nil {
		s.Close()
		return err
	}
	if err := s.lines.Start(); err != nil {
		s.Close()
		return err
	}
	return nil
}

// Close shuts down listeners and outbound clients cleanly.
func (s *Server) Close() {
	if s.tops != nil {
		s.tops.Stop(s)
	}
	if s.pvpLadder != nil {
		s.pvpLadder.FlushToDB(s)
	}
	if s.gates != nil {
		s.gates.Close()
	}
	if s.lines != nil {
		s.lines.Close()
	}
	if s.billing != nil {
		s.billing.Close()
	}
	if s.hestia != nil {
		s.hestia.Close()
	}
	if s.query != nil {
		s.query.Close()
	}
	if s.db != nil {
		s.db.Close()
	}
}

func (s *Server) recordProto(id uint32) {
	s.statsMu.Lock()
	s.protoCounts[id]++
	s.statsMu.Unlock()
}

func (s *Server) recordUnknown(src string, id uint32, length int) {
	s.statsMu.Lock()
	s.unknownIDs[id]++
	cnt := s.unknownIDs[id]
	s.statsMu.Unlock()
	if cnt <= 5 || cnt%100 == 0 {
		name := ""
		if p, ok := uproto.Registry[id]; ok {
			name = p.Name
		}
		log.Printf("ctrl[%s] unhandled proto id=%d(%s) len=%d count=%d", src, id, name, length, cnt)
	}
}

// --- Gate callbacks ---

func (s *Server) onGateConnect(p *PeerConn) {
	log.Printf("ctrl[GateHub] gate connected sid=%d (%s)", p.sid, p.conn.RemoteAddr())
	var dbg uint8
	if s.cfg.DebugMode {
		dbg = 1
	}
	_ = p.SendProto(uproto.TypeConfigGate, &uproto.ConfigGate{
		DebugMode:         dbg,
		GameID:            s.cfg.GameID,
		ClusterID:         s.cfg.ClusterID,
		DataDataVersion:   s.cfg.DataDataVersion,
		DataStructVersion: s.cfg.DataStructVersion,
		TaskDataVersion:   s.cfg.TaskDataVersion,
		TaskStructVersion: s.cfg.TaskStructVersion,
	})
	_ = p.SendProto(uproto.TypeAnnounceServerAttr, &uproto.AnnounceServerAttribute{
		Attr:     0,
		FuncMask: s.cfg.FuncMask,
	})
}

func (s *Server) onGateDisconnect(sid uint32) {
	log.Printf("ctrl[GateHub] gate disconnected sid=%d", sid)
	s.onGateDisconnectedCleanup(sid)
}

func (s *Server) onGateFrame(p *PeerConn, typeID uint32, payload []byte) {
	s.recordProto(typeID)

	if uproto.IsRPC(typeID) && len(payload) >= 4 {
		rawXID := binary.BigEndian.Uint32(payload[:4])
		if (rawXID & gnet.RPCRequestBit) == 0 {
			p.resolveRPC(rawXID, payload[4:])
			return
		}
		body := payload[4:]
		switch typeID {
		case uproto.TypeCommonAuth:
			go s.handleCommonAuth(p, rawXID, body)
		case uproto.TypeMatrixPasswd:
			go s.handleMatrixPasswd(p, rawXID, body)
		case uproto.TypeAccountLogin:
			go s.handleAccountLogin(p, rawXID, body)
		case uproto.TypeGetLinePlayerLimit:
			go s.handleGetLinePlayerLimit(p, rawXID, body)
		default:
			s.recordUnknown("gate-rpc", typeID, len(body))
		}
		return
	}

	switch typeID {
	case uproto.TypeKeepAlive, uproto.TypeConfigGateRe:
		return
	case uproto.TypeRoleList:
		go s.handleRoleList(p, payload)
	case uproto.TypeCreateRole:
		go s.handleCreateRole(p, payload)
	case uproto.TypeDeleteRole:
		go s.handleDeleteRole(p, payload)
	case uproto.TypeUndoDeleteRole:
		go s.handleUndoDeleteRole(p, payload)
	case uproto.TypePlayerLogin:
		go s.handlePlayerLogin(p, payload)
	case uproto.TypePlayerReLogin:
		go s.handlePlayerReLogin(p, payload)
	case uproto.TypeEnterWorld:
		s.handleEnterWorld(p, payload)
	case uproto.TypeStatusAnnounce:
		s.handleStatusAnnounce(p, payload)
	case uproto.TypePlayerLogout:
		s.handlePlayerLogoutFromGate(p, payload)
	case uproto.TypePlayerStatusSync:
		s.handlePlayerStatusSyncFromGate(p, payload)
	case uproto.TypeSetGameConfig:
		go s.handleSetGameConfig(p, payload)
	case uproto.TypeGetGameConfig:
		go s.handleGetGameConfig(p, payload)
	case uproto.TypeGetPlayerBaseInfo:
		go s.handleGetPlayerBaseInfo(p, payload)
	case uproto.TypeGetBlackList:
		go s.handleGetBlackList(p, payload)
	case uproto.TypeGetEnemyList:
		go s.handleGetEnemyList(p, payload)
	case uproto.TypeCheckNewMail:
		go s.postOffice.HandleCheckNewMail(p, payload)
	case uproto.TypeGetMailList:
		go s.postOffice.HandleGetMailList(p, payload)
	case uproto.TypeGetMail:
		go s.postOffice.HandleGetMail(p, payload)
	case uproto.TypeGetMailAttach:
		go s.postOffice.HandleGetMailAttach(p, false, payload)
	case uproto.TypeDeleteMail:
		go s.postOffice.HandleDeleteMail(p, payload)
	case uproto.TypePreserveMail:
		go s.postOffice.HandlePreserveMail(p, payload)
	case uproto.TypePlayerSendMail:
		go s.postOffice.HandlePlayerSendMail(p, payload)
	case uproto.TypeGetMailAndFriend:
		go s.postOffice.HandleGetMailAndFriend(p, payload)
	case uproto.TypeQueryNewNotify:
		s.handleQueryNewNotify(p, payload)
	case uproto.TypeGetIntimeTop:
		s.handleGetIntimeTop(p, payload)
	case uproto.TypeGetLeagueActivity:
		s.handleGetLeagueActivity(p, payload)
	case uproto.TypeGetAllMapOwnerLeague:
		s.handleGetAllMapOwnerLeague(p, payload)
	case uproto.TypeGetLeagueActivityCfg:
		s.handleGetLeagueActivityCfg(p, payload)
	case uproto.TypeDismissLeague:
		go s.handleDismissLeague(p, payload)
	case uproto.TypeUndoDismissLeague:
		go s.handleUndoDismissLeague(p, payload)
	case uproto.TypeLeagueInvite:
		go s.handleLeagueInvite(p, payload)
	case uproto.TypeApplyJoinLeague:
		go s.handleApplyJoinLeague(p, payload)
	case uproto.TypeLeagueAuditApply:
		go s.handleLeagueAuditApply(p, payload)
	case uproto.TypeWithdrawLeague:
		go s.handleWithdrawLeague(p, payload)
	case uproto.TypeLeagueResign:
		go s.handleLeagueResign(p, payload)
	case uproto.TypeLeagueDemise:
		go s.handleLeagueDemise(p, payload)
	case uproto.TypeLeagueCommission:
		go s.handleLeagueCommission(p, payload)
	case uproto.TypeLeagueModifyRights:
		go s.handleLeagueModifyRights(p, payload)
	case uproto.TypeLeagueModifyCasteName:
		go s.handleLeagueModifyCasteName(p, payload)
	case uproto.TypeLeagueExpel:
		go s.handleLeagueExpel(p, payload)
	case uproto.TypeLeagueUpgrade:
		go s.handleLeagueUpgrade(p, payload)
	case uproto.TypeGetLeagueBasicInfoList:
		s.handleGetLeagueBasicInfoList(p, payload)
	case uproto.TypeGetLeagueApplyList:
		go s.handleGetLeagueApplyList(p, payload)
	case uproto.TypeAgreeJoinLeague:
		go s.handleAgreeJoinLeague(p, payload)
	case uproto.TypeGetLeagueMemberInfo:
		go s.handleGetLeagueMemberInfo(p, payload)
	case uproto.TypeGetLeagueBriefInfo:
		s.handleGetLeagueBriefInfo(p, payload)
	case uproto.TypeModifyLeagueAnnounce:
		go s.handleModifyLeagueAnnounce(p, payload)
	case uproto.TypeSetAutoJoinLeagueCfg:
		go s.handleSetAutoJoinLeagueCfg(p, payload)
	case uproto.TypeLeagueRefuseAllApply:
		go s.handleLeagueRefuseAllApply(p, payload)
	case uproto.TypeLeagueRename:
		return
	case uproto.TypeLeagueImpeachApply:
		s.handleLeagueImpeachApply(p, payload)
	case uproto.TypeLeagueChat:
		s.handleLeagueChat(payload)
	case uproto.TypeGetSpreadInfo:
		s.handleGetSpreadInfo(p, payload)
	case uproto.TypeLeagueGet:
		go s.handleLeagueGet(p, payload)
	case uproto.TypePublicChat:
		s.handlePublicChat(p, payload)
	case uproto.TypePrivateChat:
		s.handlePrivateChat(p, payload)
	case uproto.TypeGetChargeAwardInfo:
		s.handleGetChargeAwardInfo(payload)
	case uproto.TypeGetAccountInviteInfo:
		s.handleGetAccountInviteInfo(p, payload)
	case uproto.TypeQueryRedPacketBrief:
		s.handleQueryRedPacketBrief(p, payload)
	case uproto.TypeGetRandomRoleName:
		go s.handleGetRandomRoleName(p, payload)
	case uproto.TypePlatformRegister:
		s.handlePlatformRegister(p, payload)
	case uproto.TypePlatformCancel:
		s.handlePlatformCancel(p, payload)
	case uproto.TypePlatformRegisterInfo:
		s.handlePlatformRegisterInfo(p, payload)
	case uproto.TypeTokenRefresh:
		return
	case uproto.TypeGetPvpladderRecord:
		if s.pvpLadder != nil {
			go s.pvpLadder.HandleGetPvpladderRecord(s, p, payload)
		}
	default:
		s.recordUnknown("gate", typeID, len(payload))
	}
}

// --- GS Line callbacks ---

func (s *Server) onLineConnect(p *PeerConn) {
	log.Printf("ctrl[LineHub] gs peer connected sid=%d (%s)", p.sid, p.conn.RemoteAddr())
	s.commonData.SyncToLine(p)
	_ = p.SendProto(uproto.TypeAnnounceClusterid, &uproto.AnnounceClusterid{
		ClusterId: s.cfg.ClusterID,
		GameId:    s.cfg.GameID,
	})
	s.leagues.SyncAllReputationToLine(p)
}

func (s *Server) onLineDisconnect(lineID int32) {
	log.Printf("ctrl[LineHub] gs line disconnected line=%d", lineID)
	s.onLineDisconnectedCleanup(lineID)
}

func (s *Server) onLineFrame(p *PeerConn, typeID uint32, payload []byte) {
	s.recordProto(typeID)

	if uproto.IsRPC(typeID) && len(payload) >= 4 {
		rawXID := binary.BigEndian.Uint32(payload[:4])
		if (rawXID & gnet.RPCRequestBit) == 0 {
			p.resolveRPC(rawXID, payload[4:])
			return
		}
		body := payload[4:]
		switch typeID {
		case uproto.TypeCommonDataChange:
			var req uproto.CommonDataChangeReq
			if err := decodeProto(body, &req); err != nil {
				_ = p.SendRPCResponse(typeID, rawXID, &uproto.CommonDataChangeRes{Result: -1})
				return
			}
			res := s.commonData.HandleChange(p.sid, &req)
			_ = p.SendRPCResponse(typeID, rawXID, res)
		case uproto.TypeGetSnapshotForTitle:
			var req uproto.GetSnapshotForTitleReq
			if decodeProto(body, &req) == nil && s.tops != nil {
				_ = p.SendRPCResponse(typeID, rawXID, s.tops.GetSnapshotForTitle(req.TopTypeMask))
			} else {
				_ = p.SendRPCResponse(typeID, rawXID, &uproto.GetSnapshotForTitleRes{Retcode: 0})
			}
		default:
			s.recordUnknown("line-rpc", typeID, len(body))
		}
		return
	}

	lineID := s.lines.LineIDForPeer(p)
	switch typeID {
	case uproto.TypeKeepAlive:
		return
	case uproto.TypeLineRegister:
		var req uproto.LineRegister
		if err := decodeProto(payload, &req); err != nil {
			return
		}
		if !s.lines.RegisterLine(p, req.ID, req.Attr, req.PlayerLimit) {
			log.Printf("ctrl[LineHub] duplicate LineRegister line=%d rejected", req.ID)
			p.Close()
			return
		}
		log.Printf("ctrl[LineHub] registered gs line=%d attr=%d limit=%d dd=%d td=%d",
			req.ID, req.Attr, req.PlayerLimit, req.DataDataVersion, req.TaskDataVersion)
		_ = p.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{ID: 0})
		_ = p.SendProto(uproto.TypeFunctionSwitchNotify, &uproto.FunctionSwitchNotify{FuncMask: s.cfg.FuncMask})
		_ = p.SendProto(uproto.TypePlayerOnlineNumNotify, &uproto.PlayerOnlineNumNotify{OnlineNumber: s.roles.OnlineCount()})
	case uproto.TypeChaosMazeRegister,
		uproto.TypeSyncArenaData,
		uproto.TypeGGetCampInfo,
		uproto.TypeLoadExchange:
		return
	case uproto.TypeWorldRegister:
		s.handleWorldRegister(payload)
	case uproto.TypeInstanceServerRegister:
		s.handleInstanceServerRegister(payload)
	case uproto.TypePlayerChangeWorld:
		s.handlePlayerChangeWorld(p, lineID, payload)
	case uproto.TypeInstanceCreateRequest:
		go s.handleInstanceCreateRequest(p, payload)
	case uproto.TypeInstanceEnter:
		s.handleInstanceEnter(p, payload)
	case uproto.TypeInstanceLeave:
		s.handleInstanceLeave(p, payload)
	case uproto.TypeInstanceDestroy:
		s.handleInstanceDestroy(payload)
	case uproto.TypeInstanceStatusSync:
		s.handleInstanceStatusSync(payload)
	case uproto.TypeSyncRoleData:
		s.handleSyncRoleData(payload)
	case uproto.TypeRenameRole:
		go s.handleRenameRole(p, payload)
	case uproto.TypeGPlayerCreateLeague:
		go s.handleGPlayerCreateLeague(p, payload)
	case uproto.TypeGPlayerLeagueRename:
		go s.handleGPlayerLeagueRename(p, payload)
	case uproto.TypeLeagueChat:
		s.handleLeagueChat(payload)
	case uproto.TypeGLeagueSync:
		go s.handleGLeagueSync(payload)
	case uproto.TypeGLeagueModifyReputation:
		go s.handleGLeagueModifyReputation(payload)
	case uproto.TypeCommonCommand:
		s.handleCommonCommand(payload)
	case uproto.TypePVPLadderCommand:
		if s.pvpLadder != nil {
			go s.pvpLadder.HandleCommand(s, payload)
		}
	case uproto.TypeSyncCurFightValue:
		if s.pvpLadder != nil {
			go s.pvpLadder.HandleSyncCurFightValue(s, payload)
		}
	case uproto.TypeAddPvpladderChallengeCount:
		if s.pvpLadder != nil {
			s.pvpLadder.HandleAddChallengeCount(payload)
		}
	case uproto.TypeCommonDataSync:
		var msg uproto.CommonDataSync
		if decodeProto(payload, &msg) == nil {
			s.commonData.HandleSync(p.sid, &msg)
		}
	case uproto.TypePlayerLoginRe:
		s.handlePlayerLoginRe(p, lineID, payload)
	case uproto.TypePlayerOfflineRe:
		s.handlePlayerOfflineRe(p, payload)
	case uproto.TypePlayerLogout:
		s.handlePlayerLogoutFromLine(p, payload)
	case uproto.TypePlayerStatusSync:
		s.handlePlayerStatusSyncFromLine(p, payload)
	case uproto.TypeDisconnectPlayer:
		s.handleDisconnectPlayerFromLine(p, payload)
	case uproto.TypePlayerChangeLineRe:
		go s.handlePlayerChangeLineRe(p, payload)
	case uproto.TypeSystemSendMail:
		go s.postOffice.HandleSystemSendMail(payload)
	case uproto.TypeGetMailList:
		go s.postOffice.HandleGetMailList(p, payload)
	case uproto.TypeGetMail:
		go s.postOffice.HandleGetMail(p, payload)
	case uproto.TypeGetMailAttach:
		go s.postOffice.HandleGetMailAttach(p, true, payload)
	case uproto.TypeDeleteMail:
		go s.postOffice.HandleDeleteMail(p, payload)
	case uproto.TypePreserveMail:
		go s.postOffice.HandlePreserveMail(p, payload)
	case uproto.TypePlayerSendMail:
		go s.postOffice.HandlePlayerSendMail(p, payload)
	case uproto.TypePublicChat:
		s.handlePublicChat(p, payload)
	case uproto.TypePrivateChat:
		s.handlePrivateChat(p, payload)
	case uproto.TypeWorldChat, uproto.TypeChatBroadCast,
		uproto.TypeBroadcastProtocol, uproto.TypeMultiSendProtocol,
		uproto.TypeChatMultiCast, uproto.TypeChatSingleCast,
		uproto.TypeSyncLeagueName:
		s.gates.BroadcastFrame(typeID, payload)
	default:
		s.recordUnknown("line", typeID, len(payload))
	}
}

// --- DB / Query / Billing / Hestia callbacks ---

func (s *Server) onDBConnect(p *PeerConn) {
	_ = p.SendProto(uproto.TypeAnnounceClusterid, &uproto.AnnounceClusterid{
		ClusterId: s.cfg.ClusterID,
		GameId:    s.cfg.GameID,
	})
	go s.commonData.LoadFromDB()
	go s.leagues.LoadFromDB(s)
	go s.tops.LoadFromDB(s)
	go s.pvpLadder.LoadFromDB(s)
}

func (s *Server) onDBFrame(_ *PeerConn, typeID uint32, payload []byte) {
	s.recordProto(typeID)
	switch typeID {
	case uproto.TypeKeepAlive:
		return
	case uproto.TypeChargeAwardNotify:
		s.handleChargeAwardNotify(payload)
	case uproto.TypeDBUpdateTopInfo:
		if s.tops != nil {
			go s.tops.HandleDBUpdateTopInfo(s, payload)
		}
	case uproto.TypeDBUpdateIntimeTop:
		if s.tops != nil {
			s.tops.HandleDBUpdateIntimeTop(payload)
		}
	default:
		s.recordUnknown("db", typeID, len(payload))
	}
}

func (s *Server) onDBRPC(_ *PeerConn, typeID uint32, _ uint32, body []byte) {
	s.recordProto(typeID)
	s.recordUnknown("db-rpc", typeID, len(body))
}

func (s *Server) onQueryFrame(_ *PeerConn, typeID uint32, payload []byte) {
	s.recordProto(typeID)
	if typeID == uproto.TypeKeepAlive {
		return
	}
	s.recordUnknown("query", typeID, len(payload))
}

func (s *Server) onBillingConnect(p *PeerConn) {
	allow := make([]int32, 0, len(s.cfg.AllowChannels))
	for ch := range s.cfg.AllowChannels {
		allow = append(allow, ch)
	}
	deny := make([]int32, 0, len(s.cfg.DenyChannels))
	for ch := range s.cfg.DenyChannels {
		deny = append(deny, ch)
	}
	_ = p.SendProto(uproto.TypeAnnounceBillClusterid, &uproto.AnnounceBillClusterid{
		ClusterID:     s.cfg.ClusterID,
		AllowChannels: allow,
		DenyChannels:  deny,
	})
}

func (s *Server) onBillingFrame(_ *PeerConn, typeID uint32, payload []byte) {
	s.recordProto(typeID)
	if typeID == uproto.TypeKeepAlive {
		return
	}
	s.recordUnknown("billing", typeID, len(payload))
}

func (s *Server) onHestiaConnect(p *PeerConn) {
	_ = p.SendProto(uproto.TypeAnnounceHestiaClusterid, &uproto.AnnounceHestiaClusterid{
		ClusterID: s.cfg.ClusterID,
	})
}

func (s *Server) onHestiaFrame(_ *PeerConn, typeID uint32, payload []byte) {
	s.recordProto(typeID)
	switch typeID {
	case uproto.TypeKeepAlive:
		return
	case uproto.TypeGetAccountInviteInfoRe:
		var msg uproto.GetAccountInviteInfoRe
		if decodeProto(payload, &msg) == nil {
			if online, ok := s.roles.GetOnline(msg.Roleid); ok {
				_ = s.gates.SendToGate(online.GateSID, typeID, payload)
				return
			}
		}
		s.gates.BroadcastFrame(typeID, payload)
	default:
		s.recordUnknown("hestia", typeID, len(payload))
	}
}

func (s *Server) handlePlatformRegister(p *PeerConn, body []byte) {
	var msg uproto.PlatformRegister
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	log.Printf("ctrl[platform] register role=%d type=%d tid=%d team=%d rand=%d",
		msg.Roleid, msg.PlatformType, msg.TID, msg.TeamID, msg.RandomRegister)
	_ = p.SendProto(uproto.TypePlatformRegisterRe, &uproto.PlatformRegisterRe{
		Retcode:        0,
		Roleid:         msg.Roleid,
		PlatformType:   msg.PlatformType,
		TID:            msg.TID,
		PoolID:         msg.PoolID,
		TeamID:         msg.TeamID,
		ClusterID:      msg.ClusterID,
		RandomRegister: msg.RandomRegister,
		UclientSid:     msg.UclientSid,
		MemberList:     msg.MemberList,
	})
}

func (s *Server) handlePlatformCancel(p *PeerConn, body []byte) {
	var msg uproto.PlatformCancel
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	_ = p.SendProto(uproto.TypePlatformCancelRe, &uproto.PlatformCancelRe{
		Retcode:      0,
		Roleid:       msg.Roleid,
		PlatformType: msg.PlatformType,
		TID:          msg.TID,
		GateSid:      p.sid,
		UclientSid:   msg.UclientSid,
	})
}

func (s *Server) handlePlatformRegisterInfo(p *PeerConn, body []byte) {
	var msg uproto.PlatformRegisterInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	_ = p.SendProto(uproto.TypePlatformRegisterInfoRe, &uproto.PlatformRegisterInfoRe{
		Roleid:       msg.Roleid,
		PlatformType: msg.PlatformType,
		UclientSid:   msg.UclientSid,
	})
}

func (s *Server) handleCommonCommand(body []byte) {
	var msg uproto.CommonCommand
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	switch msg.Cmd {
	case 0:
		if msg.P1_64 > 0 {
			if online, ok := s.roles.GetOnline(msg.P1_64); ok && online.LineID > 0 {
				_ = s.lines.SendToLine(online.LineID, uproto.TypeCommonCommand, body)
			}
		}
	case 5:
		go s.handleGainLeagueSkillItem(&msg)
	}
}

// Stats returns live diagnostics exposed under `/stats` -> `ctrl`.
func (s *Server) Stats() map[string]any {
	type kv struct {
		ID    uint32 `json:"id"`
		Name  string `json:"name,omitempty"`
		Count uint64 `json:"count"`
	}
	s.statsMu.Lock()
	tops := make([]kv, 0, len(s.protoCounts))
	for id, c := range s.protoCounts {
		name := ""
		if p, ok := uproto.Registry[id]; ok {
			name = p.Name
		}
		tops = append(tops, kv{ID: id, Name: name, Count: c})
	}
	unknowns := make(map[uint32]uint64, len(s.unknownIDs))
	for id, c := range s.unknownIDs {
		unknowns[id] = c
	}
	s.statsMu.Unlock()

	sort.Slice(tops, func(i, j int) bool { return tops[i].Count > tops[j].Count })
	if len(tops) > 20 {
		tops = tops[:20]
	}

	billingConn := s.billing != nil && s.billing.Connected()
	hestiaConn := s.hestia != nil && s.hestia.Connected()

	return map[string]any{
		"cluster_id":         s.cfg.ClusterID,
		"game_id":            s.cfg.GameID,
		"gates_connected":    s.gates.Count(),
		"lines_connected":    s.lines.Count(),
		"line_ids":           s.lines.LineIDs(),
		"db_connected":       s.db.Connected(),
		"query_connected":    s.query.Connected(),
		"billing_connected":  billingConn,
		"hestia_connected":   hestiaConn,
		"common_data_spaces": s.commonData.SpaceCount(),
		"online_accounts":    s.acct.Count(),
		"online_roles":       s.roles.OnlineCount(),
		"auth_ok":            s.authOK.Load(),
		"auth_fail":          s.authFail.Load(),
		"top_protocols":      tops,
		"unknown_ids":        unknowns,
	}
}
