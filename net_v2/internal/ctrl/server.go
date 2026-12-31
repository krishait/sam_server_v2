package ctrl

import (
	"encoding/binary"
	"log"
	"sort"
	"sync"
	"sync/atomic"
	"time"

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

	gates      *GateHub
	lines      *LineHub
	centralHub *CentralHub
	db         *ReconnectClient
	query      *ReconnectClient
	billing    *ReconnectClient
	hestia     *ReconnectClient
	central    *ReconnectClient

	commonData *CommonDataMan
	postOffice *PostOffice
	acct       *AccountManager
	roles      *RoleInfoManager
	worlds     *WorldManager
	insts      *InstanceManager
	resumeTpl  resumeTemplates // instance_resume.go
	leagues    *LeagueManager
	tops       *IntimeTopManager
	pvpLadder  *PvpLadderManager
	cross      *CrossManager
	platform   *PlatformManager
	camp       *CampManager
	arena      *ArenaManager
	chaosMaze  *ChaosMazeManager
	teams      *TeamManager
	social     *SocialManager
	auctions   *AuctionManager
	redPackets *RedPacketManager
	couples    *CoupleManager
	ext        *extManagers // tower, sacrifice help, spread, house, blood (managers_ext.go)

	accForbid     *accountForbids // IWEB account bans, see iweb_support.go
	accForbidOnce sync.Once

	autoTradeState *autoTradeForbid // same-IP trade ban, forbid_trade_auto.go
	autoTradeOnce  sync.Once

	centralInst     *centralInstManager
	centralInstOnce sync.Once
	campInst        *campInstanceManager
	campInstOnce    sync.Once

	gateVersion      atomic.Int32
	dataDataVer      atomic.Int32
	dataStructVer    atomic.Int32
	taskDataVer      atomic.Int32
	taskStructVer    atomic.Int32
	centralClusterID atomic.Int32
	canCross         atomic.Bool
	gsDebugOn        atomic.Bool

	centralTickerStop chan struct{}
	centralTickerWG   sync.WaitGroup
	teamTickerStop    chan struct{}
	teamTickerWG      sync.WaitGroup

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
	s.initVersions()
	s.gsDebugOn.Store(cfg.GSDebugCommands)
	s.acct.onErase = s.autoTradeOnErase // forbid_trade_auto.go
	s.commonData = newCommonDataMan(s)
	s.postOffice = newPostOffice(s)
	s.cross = newCrossManager(s)
	s.platform = newPlatformManager(s)
	s.camp = newCampManager(s)
	s.arena = newArenaManager(s)
	s.chaosMaze = newChaosMazeManager(s)
	s.teams = newTeamManager(s)
	s.social = newSocialManager(s)
	s.auctions = newAuctionManager(s)
	s.redPackets = newRedPacketManager(s)
	s.couples = newCoupleManager(s)
	s.ext = newExtManagers(s)
	s.gates = newGateHub(cfg.CtrlListen, cfg.TCPNoDelay, s)
	s.lines = newLineHub(cfg.LineListen, cfg.TCPNoDelay, s)
	s.db = newReconnectClient("db", cfg.DBAddr, cfg.TCPNoDelay, s.onDBConnect, s.onDBFrame, s.onDBRPC)
	s.query = newReconnectClient("query", cfg.QueryAddr, cfg.TCPNoDelay, s.onQueryConnect, s.onQueryFrame, nil)
	if cfg.BillingAddr != "" {
		s.billing = newReconnectClient("billing", cfg.BillingAddr, cfg.TCPNoDelay, s.onBillingConnect, s.onBillingFrame, nil)
	}
	if cfg.HestiaAddr != "" {
		s.hestia = newReconnectClient("hestia", cfg.HestiaAddr, cfg.TCPNoDelay, s.onHestiaConnect, s.onHestiaFrame, nil)
	}
	if cfg.CentralCS {
		s.centralHub = newCentralHub(cfg.CentralCtrlListen, cfg.TCPNoDelay, s)
	} else if cfg.CentralCtrlAddr != "" {
		s.central = newReconnectClient("central", cfg.CentralCtrlAddr, cfg.TCPNoDelay, s.onCentralConnect, s.onCentralClientFrame, nil)
		s.central.SetOnDisconnect(s.onCentralDisconnect)
	}
	return s
}

// Start starts outbound links (`DB`, `Query`, optional `Billing`/`Hestia`/`Central`) and listeners (`GateHub`, `LineHub`, optional `CentralHub`).
func (s *Server) Start() error {
	s.db.Start()
	s.query.Start()
	if s.billing != nil {
		s.billing.Start()
	}
	if s.hestia != nil {
		s.hestia.Start()
	}
	if s.central != nil {
		s.central.Start()
		s.startCentralLoadLoop()
	}
	if s.centralHub != nil {
		if err := s.centralHub.Start(); err != nil {
			s.Close()
			return err
		}
		s.startCentralLoadLoop()
	}
	if err := s.gates.Start(); err != nil {
		s.Close()
		return err
	}
	if err := s.lines.Start(); err != nil {
		s.Close()
		return err
	}
	s.startTeamCleanupLoop()
	return nil
}

func (s *Server) startTeamCleanupLoop() {
	if s.teams == nil {
		return
	}
	s.teamTickerStop = make(chan struct{})
	s.teamTickerWG.Add(1)
	go func() {
		defer s.teamTickerWG.Done()
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.teamTickerStop:
				return
			case now := <-t.C:
				s.teams.CleanupStale(now)
				if s.auctions != nil {
					go s.auctions.CheckTimeouts(now)
				}
				if s.redPackets != nil {
					go s.redPackets.CleanupExpired(now)
				}
				s.onExtTick(now) // managers_ext.go
			}
		}
	}()
}

// Close shuts down listeners and outbound clients cleanly.
func (s *Server) Close() {
	if s.teamTickerStop != nil {
		select {
		case <-s.teamTickerStop:
		default:
			close(s.teamTickerStop)
		}
		s.teamTickerWG.Wait()
	}
	if s.centralTickerStop != nil {
		select {
		case <-s.centralTickerStop:
		default:
			close(s.centralTickerStop)
		}
		s.centralTickerWG.Wait()
	}
	if s.tops != nil {
		s.tops.Stop(s)
	}
	if s.pvpLadder != nil {
		s.pvpLadder.FlushToDB(s)
	}
	if s.centralHub != nil {
		s.centralHub.Close()
	}
	if s.central != nil {
		s.central.Close()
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
		Attr:     s.serverAttr(), // server load (server_status.go)
		FuncMask: s.funcMask(),   // hestia_sdk.go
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
		case uproto.TypePlayerIdentityMatch:
			go s.cross.HandlePlayerIdentityMatch(p, rawXID, body)
		default:
			s.recordUnknown("gate-rpc", typeID, len(body))
		}
		return
	}

	switch typeID {
	case uproto.TypeKeepAlive:
		return
	case uproto.TypeConfigGateRe:
		var msg uproto.ConfigGateRe
		if decodeProto(payload, &msg) == nil && msg.GateVersion > 0 {
			s.gateVersion.Store(msg.GateVersion)
		}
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
	case uproto.TypeBlockPlayerMail:
		go s.social.HandleBlockPlayerMail(p, payload)
	case uproto.TypeGetMailAndFriend:
		go s.social.HandleGetMailAndFriend(p, payload)
	case uproto.TypeGetMessage:
		go s.social.HandleGetMessage(p, payload)
	case uproto.TypeGetNewMessage:
		go s.social.HandleGetNewMessage(p, payload)
	case uproto.TypeQueryNewNotify:
		go s.social.HandleQueryNewNotify(p, payload)
	case uproto.TypeAddFriend:
		go s.social.HandleAddFriend(p, payload)
	case uproto.TypeAddFriendResponse:
		go s.social.HandleAddFriendResponse(p, payload)
	case uproto.TypeGetTempFriends:
		go s.social.HandleGetTempFriends(p, payload)
	case uproto.TypeDelFriend:
		go s.social.HandleDelFriend(p, payload)
	case uproto.TypeGetFriends:
		go s.social.HandleGetFriends(p, payload)
	case uproto.TypeAddToBlackList:
		go s.social.HandleAddToBlackList(p, payload)
	case uproto.TypeDelFromBlackList:
		go s.social.HandleDelFromBlackList(p, payload)
	case uproto.TypeDelEnemy:
		go s.social.HandleDelEnemy(p, payload)
	case uproto.TypeDelTempFriend:
		go s.social.HandleDelTempFriend(p, payload)
	case uproto.TypeGetExtraInfo:
		go s.social.HandleGetExtraInfo(p, payload)
	case uproto.TypeGetBlackList:
		go s.social.HandleGetBlackList(p, payload)
	case uproto.TypeGetEnemyList:
		go s.social.HandleGetEnemyList(p, payload)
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
		go s.postOffice.HandlePlayerSendMail(p, false, payload)
	case uproto.TypeGetAllMailAttach:
		go s.postOffice.HandleGetAllMailAttach(p, payload)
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
		go s.social.HandlePrivateChat(p, payload)
	case uproto.TypeGetChargeAwardInfo:
		s.handleGetChargeAwardInfo(payload)
	case uproto.TypeGetAccountInviteInfo:
		s.handleGetAccountInviteInfo(p, payload)
	case uproto.TypeQueryRedPacketBrief:
		if s.redPackets != nil {
			s.redPackets.HandleQueryRedPacketBrief(p, payload)
		}
	case uproto.TypeQueryRedPacketDetail:
		if s.redPackets != nil {
			s.redPackets.HandleQueryRedPacketDetail(p, payload)
		}
	case uproto.TypeRemoveEngagement:
		if s.couples != nil {
			go s.couples.HandleRemoveEngagement(p, payload)
		}
	case uproto.TypeDivorce:
		if s.couples != nil {
			go s.couples.HandleDivorce(p, payload)
		}
	case uproto.TypeGetRandomRoleName:
		go s.handleGetRandomRoleName(p, payload)
	case uproto.TypeTeamApply:
		go s.teams.HandleTeamApply(p, payload)
	case uproto.TypeTeamInvite:
		go s.teams.HandleTeamInvite(p, payload)
	case uproto.TypeTeamLeave:
		s.teams.HandleTeamLeave(p, payload)
	case uproto.TypeTeamAbdicate:
		s.teams.HandleTeamAbdicate(p, payload)
	case uproto.TypeTeamInstanceReset:
		s.teams.HandleTeamInstanceReset(p, payload)
	case uproto.TypePlatformRegister:
		s.platform.HandleRegister(p, payload)
	case uproto.TypePlatformCancel:
		s.platform.HandleCancel(p, payload)
	case uproto.TypePlatformRegisterInfo:
		s.platform.HandleRegisterInfo(p, payload)
	case uproto.TypePlatformTeamInviteRe:
		s.platform.HandleTeamInviteRe(payload)
	case uproto.TypeTokenRefresh:
		return
	case uproto.TypeGetPvpladderRecord:
		if s.pvpLadder != nil {
			go s.pvpLadder.HandleGetPvpladderRecord(s, p, payload)
		}
	case uproto.TypeAuctionOpenSelfShop:
		go s.auctions.HandleAuctionOpenSelfShop(p, payload)
	case uproto.TypeAuctionClose:
		go s.auctions.HandleAuctionClose(p, payload)
	case uproto.TypeAuctionGet:
		s.auctions.HandleAuctionGet(p, payload)
	case uproto.TypeAuctionGetItem:
		s.auctions.HandleAuctionGetItem(p, payload)
	case uproto.TypeAuctionListWithFilters:
		s.auctions.HandleAuctionListWithFilters(p, payload)
	case uproto.TypeAuctionList:
		s.auctions.HandleAuctionList(p, payload)
	case uproto.TypeAuctionOpen,
		uproto.TypeAuctionBid,
		uproto.TypeAuctionReOpen,
		uproto.TypeGetAuctionMailAttach,
		uproto.TypeUnlockAuctionBar:
		s.forwardRoleFrameToLine(typeID, payload)
	case uproto.TypeGetArenaInfo:
		s.arena.HandleGetArenaInfo(p, payload)
	case uproto.TypeJoinCamp:
		go s.camp.HandleJoinCamp(p, payload)
	case uproto.TypeGetAllCampInfo:
		s.camp.HandleGetAllCampInfo(p, payload)
	case uproto.TypeGetCampRoleRank:
		s.camp.HandleGetCampRoleRank(p, payload)
	default:
		if !s.handleExtGateFrame(p, typeID, payload) { // managers_ext.go
			s.recordUnknown("gate", typeID, len(payload))
		}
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
	s.robotKickLine(lineID) // offline_robot.go
	s.onLineDisconnectedCleanup(lineID)
	s.leagueActOnLineDisconnect(lineID) // league_activity.go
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
		case uproto.TypeGetCoupleLineInfo:
			if s.couples != nil {
				go s.couples.HandleGetCoupleLineInfo(p, rawXID, body)
			} else {
				_ = p.SendRPCResponse(typeID, rawXID, &uproto.GetCoupleLineInfoRes{Retcode: 37})
			}
		case uproto.TypeQueryRemotePlayer: // small_protos.go
			go s.handleQueryRemotePlayer(p, rawXID, body)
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
		s.updateLineVersions(&req)
		log.Printf("ctrl[LineHub] registered gs line=%d attr=%d limit=%d dd=%d td=%d",
			req.ID, req.Attr, req.PlayerLimit, req.DataDataVersion, req.TaskDataVersion)
		_ = p.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{ID: 0})
		_ = p.SendProto(uproto.TypeFunctionSwitchNotify, &uproto.FunctionSwitchNotify{FuncMask: s.funcMask()})
		_ = p.SendProto(uproto.TypePlayerOnlineNumNotify, &uproto.PlayerOnlineNumNotify{OnlineNumber: s.roles.OnlineCount()})
		if s.central != nil && s.central.Connected() {
			_ = s.central.SendProto(uproto.TypeLoadExchange, s.buildLoadExchange())
		}
		if s.centralHub != nil {
			s.centralHub.BroadcastClusters(uproto.TypeLoadExchange, s.buildLoadExchange())
		}
		s.homeOnLineConnect(req.ID) // open home worlds, CommonCommand 13 (home_manager.go)
	case uproto.TypeGPlatformRegisterJudgeRe:
		s.platform.HandleGSJudgeRe(payload)
	case uproto.TypeGPlatformRandRegisterJudgeRe:
		s.platform.HandleGSRandJudgeRe(payload)
	case uproto.TypePlatformCancelByGS:
		s.platform.HandleCancelByGS(payload)
	case uproto.TypeTeamChat:
		s.teams.HandleTeamChat(payload)
	case uproto.TypeGTeamInstanceResetRe:
		s.teams.HandleGTeamInstanceResetRe(payload)
	case uproto.TypeGTeamMemberInfo:
		s.teams.HandleGTeamMemberInfo(payload)
	case uproto.TypeGTeamPickup:
		s.teams.HandleGTeamPickup(payload)
	case uproto.TypeGTeamNotifyAddVital:
		s.teams.HandleGTeamNotifyAddVital(payload)
	case uproto.TypeGTeamNotifyResetInstanceTimes:
		s.teams.HandleGTeamNotifyResetInstanceTimes(payload)
	case uproto.TypeGInstanceTeamInfo:
		s.teams.HandleGInstanceTeamInfo(lineID, payload)
	case uproto.TypeTeamInstanceEnter:
		s.teams.HandleTeamInstanceEnter(payload)
	case uproto.TypeTeamInstanceLeave:
		s.teams.HandleTeamInstanceLeave(payload)
	case uproto.TypePlayerChangeCSRe:
		go s.cross.HandlePlayerChangeCSRe(payload)
	case uproto.TypeChangeCS:
		s.cross.HandleChangeCS(p, payload)
	case uproto.TypeJoinCampToCentral:
		go s.camp.HandleJoinCampToCentral(p, payload)
	case uproto.TypePlayerEnterCamp:
		s.camp.HandlePlayerEnterCamp(p, payload)
	case uproto.TypeSyncArenaData:
		s.arena.HandleSyncArenaData(payload)
	case uproto.TypeChaosMazeRegister:
		s.chaosMaze.HandleRegister(payload)
	case uproto.TypeChaosMazeLeave:
		s.chaosMaze.HandleLeave(p, payload)
	case uproto.TypeSyncChaosMazeStatus:
		s.chaosMaze.HandleSyncStatus(payload)
	case uproto.TypeChaosMazeEnterRe:
		s.chaosMaze.HandleEnterRe(payload)
	case uproto.TypeGAddCampRes:
		go s.camp.HandleGAddCampRes(payload)
	case uproto.TypeGGetCampInfo:
		s.camp.HandleGGetCampInfo(p, payload)
	case uproto.TypeGSyncCampInfo:
		s.camp.HandleGSyncCampInfo(payload)
	case uproto.TypeNotifyCampStatus:
		s.camp.HandleNotifyCampStatus(p, payload)
	case uproto.TypeClearCampRewardState:
		s.camp.HandleClearCampRewardState(payload)
	case uproto.TypeGGetAllCampScore:
		s.camp.HandleGGetAllCampScore(p, payload)
	case uproto.TypeLoadExchange:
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
		if !s.homeCommonCommand(p, payload) { // home enter/close 7/8/9 (home_instance.go)
			s.handleCommonCommand(payload)
		}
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
	case uproto.TypeBlockPlayerMail: // the client reaches it only through its line (mail_op)
		go s.social.HandleBlockPlayerMail(p, payload)
	case uproto.TypeSystemSendMail:
		go s.postOffice.HandleSystemSendMail(payload)
	case uproto.TypeGetMailList:
		go s.postOffice.HandleGetMailList(p, payload)
	case uproto.TypeGetMail:
		go s.postOffice.HandleGetMail(p, payload)
	case uproto.TypeGetMailAttach:
		go s.postOffice.HandleGetMailAttach(p, true, payload)
	case uproto.TypeGGetAllMailAttach:
		go s.postOffice.HandleGGetAllMailAttach(p, payload)
	case uproto.TypeDeleteMail:
		go s.postOffice.HandleDeleteMail(p, payload)
	case uproto.TypePreserveMail:
		go s.postOffice.HandlePreserveMail(p, payload)
	case uproto.TypePlayerSendMail:
		go s.postOffice.HandlePlayerSendMail(p, true, payload)
	case uproto.TypePublicChat:
		s.handlePublicChat(p, payload)
	case uproto.TypePrivateChat:
		go s.social.HandlePrivateChat(p, payload)
	case uproto.TypeAddEnemy:
		go s.social.HandleAddEnemy(payload)
	case uproto.TypeAddTempFriend:
		go s.social.HandleAddTempFriend(payload)
	case uproto.TypeGAuctionOpen:
		go s.auctions.HandleGAuctionOpen(p, payload)
	case uproto.TypeGAuctionBid:
		go s.auctions.HandleGAuctionBid(p, payload)
	case uproto.TypeGAuctionReOpen:
		go s.auctions.HandleGAuctionReOpen(p, payload)
	case uproto.TypeGGetAuctionMailAttach:
		go s.auctions.HandleGGetAuctionMailAttach(p, payload)
	case uproto.TypeGUnlockAuctionBar:
		go s.auctions.HandleGUnlockAuctionBar(p, payload)
	case uproto.TypePlayerSendRedPacket:
		if s.redPackets != nil {
			go s.redPackets.HandlePlayerSendRedPacket(p, payload)
		}
	case uproto.TypePlayerReceiveRedPacket:
		if s.redPackets != nil {
			go s.redPackets.HandlePlayerReceiveRedPacket(p, payload)
		}
	case uproto.TypeGetEngagedRequest:
		if s.couples != nil {
			go s.couples.HandleGetEngagedRequest(p, payload)
		}
	case uproto.TypeSelectWedding:
		if s.couples != nil {
			go s.couples.HandleSelectWedding(p, payload)
		}
	case uproto.TypeGetMarriedRequest:
		if s.couples != nil {
			go s.couples.HandleGetMarriedRequest(p, payload)
		}
	case uproto.TypeWeddingInvitation:
		if s.couples != nil {
			go s.couples.HandleWeddingInvitation(p, payload)
		}
	case uproto.TypeGetWeddingIndex:
		if s.couples != nil {
			s.couples.HandleGetWeddingIndex(p, payload)
		}
	case uproto.TypeSendCoupleModify:
		if s.couples != nil {
			go s.couples.HandleSendCoupleModify(p, payload)
		}
	case uproto.TypeChatBroadCast:
		s.handleLineChatBroadCast(payload) // mail_chat.go
	case uproto.TypeWorldChat,
		uproto.TypeBroadcastProtocol, uproto.TypeMultiSendProtocol,
		uproto.TypeChatMultiCast, uproto.TypeChatSingleCast,
		uproto.TypeSyncLeagueName:
		s.gates.BroadcastFrame(typeID, payload)
	default:
		if !s.handleExtLineFrame(p, typeID, payload) { // managers_ext.go
			s.recordUnknown("line", typeID, len(payload))
		}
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
	if s.auctions != nil {
		go s.auctions.LoadFromDB()
	}
	if s.redPackets != nil {
		go s.redPackets.LoadFromDB()
	}
	if s.arena != nil {
		go s.arena.LoadFromDB()
	}
	if s.camp != nil {
		go s.camp.LoadFromDB()
	}
	s.onExtDBConnect() // managers_ext.go
}

func (s *Server) onDBFrame(_ *PeerConn, typeID uint32, payload []byte) {
	s.recordProto(typeID)
	switch typeID {
	case uproto.TypeKeepAlive:
		return
	case uproto.TypeChargeAwardNotify:
		s.handleChargeAwardNotify(payload)
	case uproto.TypeAddCashRe:
		s.handleAddCashRe(payload)
	case uproto.TypeCashNotify:
		s.handleCashNotify(payload)
	case uproto.TypeDBUpdateTopInfo:
		if s.tops != nil {
			go s.tops.HandleDBUpdateTopInfo(s, payload)
		}
	case uproto.TypeDBUpdateIntimeTop:
		if s.tops != nil {
			if cp, ok := s.tops.HandleDBUpdateIntimeTopWithTable(payload); ok && s.arena != nil {
				s.arena.UpdateTopTable(cp)
			}
		}
	default:
		if !s.handleExtDBFrame(typeID, payload) { // managers_ext.go
			s.recordUnknown("db", typeID, len(payload))
		}
	}
}

func (s *Server) onDBRPC(p *PeerConn, typeID uint32, xid uint32, body []byte) {
	s.recordProto(typeID)
	if s.handleDBRPCExt(p, typeID, xid, body) { // home_vip.go
		return
	}
	s.recordUnknown("db-rpc", typeID, len(body))
}

func (s *Server) onQueryConnect(_ *PeerConn) {
	if s.auctions != nil {
		go s.auctions.SyncAllToQuery()
	}
}

func (s *Server) onQueryFrame(_ *PeerConn, typeID uint32, payload []byte) {
	s.recordProto(typeID)
	switch typeID {
	case uproto.TypeKeepAlive:
		return
	case uproto.TypeQueryAuctionList:
		s.auctions.HandleQueryAuctionList(payload)
	case uproto.TypeAuctionListRe:
		s.auctions.HandleQueryAuctionListReFromQuery(payload)
	case uproto.TypeAuctionRoleListRe:
		s.auctions.HandleQueryAuctionRoleListRe(payload)
	case uproto.TypeAuctionListWithFiltersRe:
		s.auctions.HandleQueryAuctionListWithFiltersRe(payload)
	default:
		s.recordUnknown("query", typeID, len(payload))
	}
}

func (s *Server) forwardRoleFrameToLine(typeID uint32, payload []byte) {
	if len(payload) < 8 {
		return
	}
	roleID := int64(binary.BigEndian.Uint64(payload[:8]))
	if online, ok := s.roles.GetOnline(roleID); ok && online.LineID > 0 {
		s.lines.SendToLine(online.LineID, typeID, payload)
	}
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
	switch typeID {
	case uproto.TypeKeepAlive:
		return
	case uproto.TypeAddCash:
		// Like the original ctrl: a top-up from billing goes to gamedb unchanged; gamedb answers AddCash_Re.
		if err := s.db.SendFrame(typeID, payload); err != nil {
			log.Printf("ctrl: AddCash from billing not forwarded to db: %v (billing will retry)", err)
		}
	default:
		if s.hestiaSDKBillingFrame(typeID, payload) { // hestia_sdk.go
			return
		}
		s.recordUnknown("billing", typeID, len(payload))
	}
}

// handleAddCashRe relays gamedb's answer to billing (original AddCash_Re::Handle → BillingClient::SendProtocol).
func (s *Server) handleAddCashRe(payload []byte) {
	if s.billing == nil || !s.billing.Connected() {
		log.Printf("ctrl: AddCash_Re from db dropped: billing not connected (billing will retry the order)")
		return
	}
	if err := s.billing.SendFrame(uproto.TypeAddCashRe, payload); err != nil {
		log.Printf("ctrl: AddCash_Re to billing: %v", err)
	}
}

// handleCashNotify passes gamedb's "topazes added" notice to the GS line of the account's online role, so the
// player sees the new balance without relogging (original CashNotify::Handle → LineServer::DispatchProtocol),
// and tells hestia the account's new recharge total (original AddCashToHestia).
func (s *Server) handleCashNotify(payload []byte) {
	var n uproto.CashNotify
	if err := decodeProto(payload, &n); err != nil {
		return
	}
	online, ok := s.roles.GetOnline(n.Roleid)
	if !ok || string(online.AccountID) != string(n.Accountid) {
		online, ok = s.roles.FindOnlineByAccount(n.Accountid)
	}
	var vip int32
	if ok {
		n.Roleid = online.RoleID
		vip = int32(online.VipLevel)
		if !s.lines.SendProtoToLine(online.LineID, uproto.TypeCashNotify, &n) {
			log.Printf("ctrl: CashNotify for role %d: line %d not connected", online.RoleID, online.LineID)
		}
	}
	if s.hestia != nil && s.hestia.Connected() {
		_ = s.hestia.SendProto(uproto.TypeSyncAddCashInfo, &uproto.SyncAddCashInfo{
			Accountid: n.Accountid,
			ClusterId: s.cfg.ClusterID,
			AddCash:   n.CashAdd,
			VipLevel:  vip,
		})
	}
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
		if s.smallHestiaFrame(typeID, payload) { // small_protos.go
			return
		}
		s.recordUnknown("hestia", typeID, len(payload))
	}
}

func (s *Server) onCentralClientFrame(p *PeerConn, typeID uint32, payload []byte) {
	s.recordProto(typeID)
	if typeID == uproto.TypeLoadExchange {
		var msg uproto.LoadExchange
		if err := decodeProto(payload, &msg); err != nil {
			return
		}
		s.centralClusterID.Store(msg.ClusterID)
		ok := s.versionsCompatible(&msg)
		if !ok && s.cfg.DebugMode {
			log.Printf("ctrl[central] version diff tolerated in debugmode: remote(cluster=%d gv=%d dd=%d ds=%d td=%d ts=%d) local(gv=%d dd=%d ds=%d td=%d ts=%d)",
				msg.ClusterID, msg.GateVersion, msg.DataDataVersion, msg.DataStructVersion, msg.TaskDataVersion, msg.TaskStructVersion,
				s.gateVersion.Load(), s.dataDataVer.Load(), s.dataStructVer.Load(), s.taskDataVer.Load(), s.taskStructVer.Load())
			ok = true
		}
		wasCross := s.canCross.Swap(ok)
		if ok && !wasCross {
			log.Printf("ctrl[central] LoadExchange ready central_cluster=%d dd=%d td=%d",
				msg.ClusterID, msg.DataDataVersion, msg.TaskDataVersion)
			_ = p.SendProto(uproto.TypeLoadExchange, s.buildLoadExchange())
		} else if !ok {
			log.Printf("ctrl[central] version mismatch cluster=%d gv=%d dd=%d td=%d",
				msg.ClusterID, msg.GateVersion, msg.DataDataVersion, msg.TaskDataVersion)
		}
		return
	}
	s.handleCentralCommonFrame("central-client", p, typeID, payload)
}

func (s *Server) onCentralServerFrame(p *PeerConn, typeID uint32, payload []byte) {
	s.recordProto(typeID)
	if typeID == uproto.TypeLoadExchange {
		var msg uproto.LoadExchange
		if err := decodeProto(payload, &msg); err != nil {
			return
		}
		if !s.versionsCompatible(&msg) && !s.cfg.DebugMode {
			log.Printf("ctrl[CentralHub] closing cluster=%d on version mismatch (gv=%d dd=%d td=%d)",
				msg.ClusterID, msg.GateVersion, msg.DataDataVersion, msg.TaskDataVersion)
			p.Close()
			return
		}
		if s.centralHub != nil {
			s.centralHub.RegisterCluster(p, &msg)
		}
		return
	}
	s.handleCentralCommonFrame("central-srv", p, typeID, payload)
}

func (s *Server) handleCentralCommonFrame(src string, p *PeerConn, typeID uint32, payload []byte) {
	switch typeID {
	case uproto.TypeKeepAlive:
		return
	case uproto.TypeChangeCS:
		s.cross.HandleChangeCS(p, payload)
	case uproto.TypeSendDataAndIdentity:
		go s.cross.HandleSendDataAndIdentity(p, payload)
	case uproto.TypeSendDataAndIdentityRe:
		go s.cross.HandleSendDataAndIdentityRe(payload)
	case uproto.TypeRemoteLoginQuery:
		go s.cross.HandleRemoteLoginQuery(p, payload)
	case uproto.TypeRemoteLoginQueryRe:
		s.cross.HandleRemoteLoginQueryRe(payload)
	case uproto.TypeRemoteLogout:
		go s.cross.HandleRemoteLogout(payload)
	case uproto.TypeKickoutRemoteAccount:
		go s.cross.HandleKickoutRemoteAccount(p, payload)
	case uproto.TypeKickoutRemoteAccountRe:
		s.cross.HandleKickoutRemoteAccountRe(payload)
	case uproto.TypeSendDataNoIdentity:
		go s.cross.HandleSendDataNoIdentity(p, payload)
	case uproto.TypeSendDataNoIdentityRe:
		go s.cross.HandleSendDataNoIdentityRe(payload)
	case uproto.TypeUnFreezeRole:
		go s.cross.HandleUnFreezeRole(payload)
	case uproto.TypePlatformMoveToCross:
		s.platform.HandleMoveToCross(p, payload)
	case uproto.TypePlatformRegister: // arena / battle / chaos war from a source cluster (central_platform_register.go)
		s.platform.centralHandleRegister(p, payload)
	case uproto.TypePlatformCancel:
		s.platform.centralHandleCancel(p, payload)
	case uproto.TypePlatformMoveToCrossRe:
		return
	case uproto.TypePlatformRegisterRe: // battlefield / chaos war (platform_battle.go)
		s.platform.battleRegisterReFromCross(payload)
	case uproto.TypePlatformCancelRe:
		s.platform.battleCancelReFromCross(payload)
	case uproto.TypePlatformTeamInvite:
		s.platform.HandleTeamInviteFromCross(payload)
	case uproto.TypePlatformTeamInviteRe:
		s.platform.HandleTeamInviteRe(payload)
	case uproto.TypePlatformTeamInviteStatus:
		s.platform.HandleTeamInviteStatusFromCross(payload)
	case uproto.TypePlatformTeamInviteReject:
		s.platform.HandleTeamInviteRejectFromCross(payload)
	case uproto.TypePlatformDeQueueNotify:
		s.platform.HandleDeQueueNotify(payload)
	case uproto.TypePlatformPlayerLogout:
		s.platform.HandlePlayerLogout(payload)
	case uproto.TypePlatformPlayerLeave:
		s.platform.HandlePlayerLeave(payload)
	case uproto.TypePlatformTeamDisband:
		s.platform.HandleTeamDisband(payload)
	case uproto.TypePlatformTeamChangeLeader:
		return
	case uproto.TypePlatformTeamCancelRe:
		s.platform.HandleTeamCancelRe(payload)
	case uproto.TypeInitCentralCampInfo:
		s.camp.HandleInitCentralCampInfo(p, payload)
	case uproto.TypeInitCentralCampInfoRe:
		go s.camp.HandleInitCentralCampInfoRe(payload)
	case uproto.TypeSyncCentralCampInfo:
		s.camp.HandleSyncCentralCampInfo(payload)
	case uproto.TypeSyncClearDBToSrc:
		go s.campHandleSyncClearDBToSrc(payload) // camp_reward.go
	case uproto.TypeJoinCampToCentral:
		go s.camp.HandleJoinCampToCentral(p, payload)
	case uproto.TypeJoinCampToCentralRe:
		s.camp.HandleJoinCampToCentralRe(payload)
	case uproto.TypePlayerEnterCamp:
		s.camp.HandlePlayerEnterCamp(p, payload)
	case uproto.TypePlayerEnterCampRe:
		s.camp.HandlePlayerEnterCampRe(payload)
	case uproto.TypeChatBroadCast:
		s.relayChatToClusters(p, payload) // mail_chat.go
		s.handleCrossChatBroadCast(payload)
	default:
		s.recordUnknown(src, typeID, len(payload))
	}
}

func (s *Server) handleCommonCommand(body []byte) {
	var msg uproto.CommonCommand
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if s.handleExtCommonCommand(&msg) { // tower 21/22, help sacrifice 23 (managers_ext.go)
		return
	}
	switch msg.Cmd {
	case 0, 2:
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
	centralConn := s.central != nil && s.central.Connected()
	var connectedClusters []int32
	if s.centralHub != nil {
		connectedClusters = s.centralHub.ConnectedClusterIDs()
	}
	var platQueues int
	if s.platform != nil {
		platQueues = s.platform.QueueCount()
	}
	var teamsCount int
	if s.teams != nil {
		teamsCount = s.teams.TeamCount()
	}
	var auctionsCount int
	if s.auctions != nil {
		auctionsCount = s.auctions.Count()
	}
	var redPacketsCount int
	if s.redPackets != nil {
		redPacketsCount = s.redPackets.Count()
	}
	var couplesCount, arenaTracked, chaosLayers, campsLoaded int
	var chaosStatus int32
	if s.couples != nil {
		couplesCount = s.couples.Count()
	}
	if s.arena != nil {
		arenaTracked = s.arena.TrackedRoles()
	}
	if s.chaosMaze != nil {
		chaosLayers = s.chaosMaze.LayerCount()
		chaosStatus = s.chaosMaze.Status()
	}
	if s.camp != nil {
		campsLoaded = s.camp.CampsLoaded()
	}

	return map[string]any{
		"cluster_id":          s.cfg.ClusterID,
		"game_id":             s.cfg.GameID,
		"central_mode":        s.cfg.CentralCS,
		"central_connected":   centralConn,
		"can_cross":           s.CanCross(),
		"central_cluster_id":  s.centralClusterID.Load(),
		"connected_clusters":  connectedClusters,
		"platform_queues":     platQueues,
		"teams_count":         teamsCount,
		"auctions_count":      auctionsCount,
		"redpackets_count":    redPacketsCount,
		"couples_count":       couplesCount,
		"arena_tracked_roles": arenaTracked,
		"chaos_maze_layers":   chaosLayers,
		"chaos_maze_status":   chaosStatus,
		"camps_loaded":        campsLoaded,
		"gates_connected":     s.gates.Count(),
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
