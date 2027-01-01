package ctrl

import (
	"bytes"
	"crypto/rand"
	"errors"
	"log"
	"net"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/uproto"
)

// CentralClusterInfo tracks one child server connected to CentralHub (`centralcs=1`).
type CentralClusterInfo struct {
	ClusterID         int32
	GateVersion       int32
	DataDataVersion   int32
	DataStructVersion int32
	TaskDataVersion   int32
	TaskStructVersion int32
	ServerLimit       int32
	ServerCount       int32
	LineStatus        []uproto.LinePlayerLimit
	Peer              *PeerConn
}

// CentralHub accepts connections from normal Ctrl servers when `centralcs=1`.
type CentralHub struct {
	addr    string
	noDelay bool
	srv     *Server

	ln         net.Listener
	nextSID    atomic.Uint32
	mu         sync.RWMutex
	peers      map[uint32]*PeerConn
	byCluster  map[int32]*CentralClusterInfo
	clusterSID map[uint32]int32
	stopCh     chan struct{}
	wg         sync.WaitGroup
}

func newCentralHub(addr string, noDelay bool, srv *Server) *CentralHub {
	h := &CentralHub{
		addr:       addr,
		noDelay:    noDelay,
		srv:        srv,
		peers:      make(map[uint32]*PeerConn),
		byCluster:  make(map[int32]*CentralClusterInfo),
		clusterSID: make(map[uint32]int32),
		stopCh:     make(chan struct{}),
	}
	h.nextSID.Store(1)
	return h
}

func (h *CentralHub) Start() error {
	if h.addr == "" {
		return nil
	}
	ln, err := net.Listen("tcp", h.addr)
	if err != nil {
		return err
	}
	h.ln = ln
	log.Printf("ctrl[CentralHub] listening on %s", ln.Addr().String())
	h.wg.Add(1)
	go h.acceptLoop()
	return nil
}

func (h *CentralHub) Addr() net.Addr {
	if h.ln == nil {
		return nil
	}
	return h.ln.Addr()
}

func (h *CentralHub) Close() {
	select {
	case <-h.stopCh:
	default:
		close(h.stopCh)
	}
	if h.ln != nil {
		_ = h.ln.Close()
	}
	h.mu.Lock()
	peers := make([]*PeerConn, 0, len(h.peers))
	for _, p := range h.peers {
		peers = append(peers, p)
	}
	h.peers = make(map[uint32]*PeerConn)
	h.byCluster = make(map[int32]*CentralClusterInfo)
	h.clusterSID = make(map[uint32]int32)
	h.mu.Unlock()
	for _, p := range peers {
		p.Close()
	}
	h.wg.Wait()
}

func (h *CentralHub) acceptLoop() {
	defer h.wg.Done()
	for {
		conn, err := h.ln.Accept()
		if err != nil {
			select {
			case <-h.stopCh:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if tc, ok := conn.(*net.TCPConn); ok && h.noDelay {
			_ = tc.SetNoDelay(true)
		}
		sid := h.nextSID.Add(1)
		p := newPeerConn("central-srv", sid, conn)
		h.mu.Lock()
		h.peers[sid] = p
		h.mu.Unlock()
		h.wg.Add(1)
		go h.servePeer(p)
	}
}

func (h *CentralHub) servePeer(p *PeerConn) {
	defer h.wg.Done()
	log.Printf("ctrl[CentralHub] cluster peer connected sid=%d (%s)", p.sid, p.conn.RemoteAddr())
	_ = p.SendProto(uproto.TypeLoadExchange, h.srv.buildLoadExchange())

	readPeerFrames(p, func(typeID uint32, payload []byte) {
		h.srv.onCentralServerFrame(p, typeID, payload)
	})

	h.mu.Lock()
	delete(h.peers, p.sid)
	cid, hadCID := h.clusterSID[p.sid]
	if hadCID {
		delete(h.clusterSID, p.sid)
		if info := h.byCluster[cid]; info != nil && info.Peer == p {
			delete(h.byCluster, cid)
		}
	}
	h.mu.Unlock()
	if hadCID {
		log.Printf("ctrl[CentralHub] cluster disconnected cluster_id=%d sid=%d", cid, p.sid)
		h.srv.onClusterDisconnected(cid)
	}
}

func (h *CentralHub) RegisterCluster(p *PeerConn, msg *uproto.LoadExchange) {
	h.mu.Lock()
	if prev := h.byCluster[msg.ClusterID]; prev != nil && prev.Peer != nil && prev.Peer != p {
		delete(h.clusterSID, prev.Peer.sid)
	}
	h.clusterSID[p.sid] = msg.ClusterID
	h.byCluster[msg.ClusterID] = &CentralClusterInfo{
		ClusterID:         msg.ClusterID,
		GateVersion:       msg.GateVersion,
		DataDataVersion:   msg.DataDataVersion,
		DataStructVersion: msg.DataStructVersion,
		TaskDataVersion:   msg.TaskDataVersion,
		TaskStructVersion: msg.TaskStructVersion,
		ServerLimit:       msg.ServerLimit,
		ServerCount:       msg.ServerCount,
		LineStatus:        append([]uproto.LinePlayerLimit(nil), msg.LineStatus...),
		Peer:              p,
	}
	h.mu.Unlock()
}

func (h *CentralHub) ClusterIDForPeer(p *PeerConn) int32 {
	if p == nil {
		return 0
	}
	h.mu.RLock()
	cid := h.clusterSID[p.sid]
	h.mu.RUnlock()
	return cid
}

func (h *CentralHub) SendToCluster(clusterID int32, typeID uint32, msg gnetEncoder) bool {
	h.mu.RLock()
	info := h.byCluster[clusterID]
	var p *PeerConn
	if info != nil {
		p = info.Peer
	}
	h.mu.RUnlock()
	if p == nil {
		return false
	}
	return p.SendProto(typeID, msg) == nil
}

func (h *CentralHub) BroadcastClusters(typeID uint32, msg gnetEncoder) {
	h.mu.RLock()
	peers := make([]*PeerConn, 0, len(h.byCluster))
	for _, info := range h.byCluster {
		if info.Peer != nil {
			peers = append(peers, info.Peer)
		}
	}
	h.mu.RUnlock()
	for _, p := range peers {
		_ = p.SendProto(typeID, msg)
	}
}

func (h *CentralHub) ConnectedClusterIDs() []int32 {
	h.mu.RLock()
	ids := make([]int32, 0, len(h.byCluster))
	for cid := range h.byCluster {
		ids = append(ids, cid)
	}
	h.mu.RUnlock()
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// --- Version tracking & LoadExchange ---

func (s *Server) initVersions() {
	gv := s.cfg.GateVersion
	if gv <= 0 {
		gv = 17859
	}
	s.gateVersion.Store(gv)
	s.dataDataVer.Store(s.cfg.DataDataVersion)
	s.dataStructVer.Store(s.cfg.DataStructVersion)
	s.taskDataVer.Store(s.cfg.TaskDataVersion)
	s.taskStructVer.Store(s.cfg.TaskStructVersion)
}

func (s *Server) updateLineVersions(req *uproto.LineRegister) {
	if req.DataDataVersion != 0 {
		s.dataDataVer.Store(req.DataDataVersion)
	}
	if req.DataStructVersion != 0 {
		s.dataStructVer.Store(req.DataStructVersion)
	}
	if req.TaskDataVersion != 0 {
		s.taskDataVer.Store(req.TaskDataVersion)
	}
	if req.TaskStructVersion != 0 {
		s.taskStructVer.Store(req.TaskStructVersion)
	}
}

func (s *Server) buildLoadExchange() *uproto.LoadExchange {
	limits := s.lines.Limits()
	var srvLimit int32
	for _, l := range limits {
		srvLimit += l.MaxNum
	}
	if srvLimit == 0 {
		srvLimit = s.cfg.MaxPlayerNum
	}
	return &uproto.LoadExchange{
		ClusterID:         s.cfg.ClusterID,
		GateVersion:       s.gateVersion.Load(),
		DataDataVersion:   s.dataDataVer.Load(),
		DataStructVersion: s.dataStructVer.Load(),
		TaskDataVersion:   s.taskDataVer.Load(),
		TaskStructVersion: s.taskStructVer.Load(),
		ServerLimit:       srvLimit,
		ServerCount:       s.roles.OnlineCount(),
		LineStatus:        limits,
	}
}

func (s *Server) versionsCompatible(remote *uproto.LoadExchange) bool {
	if remote == nil {
		return false
	}
	if remote.GateVersion != 0 && s.gateVersion.Load() != 0 && remote.GateVersion != s.gateVersion.Load() {
		return false
	}
	if remote.DataDataVersion != 0 && s.dataDataVer.Load() != 0 && remote.DataDataVersion != s.dataDataVer.Load() {
		return false
	}
	if remote.DataStructVersion != 0 && s.dataStructVer.Load() != 0 && remote.DataStructVersion != s.dataStructVer.Load() {
		return false
	}
	if remote.TaskDataVersion != 0 && s.taskDataVer.Load() != 0 && remote.TaskDataVersion != s.taskDataVer.Load() {
		return false
	}
	if remote.TaskStructVersion != 0 && s.taskStructVer.Load() != 0 && remote.TaskStructVersion != s.taskStructVer.Load() {
		return false
	}
	return true
}

func (s *Server) startCentralLoadLoop() {
	if s.central == nil && s.centralHub == nil {
		return
	}
	s.centralTickerStop = make(chan struct{})
	s.centralTickerWG.Add(1)
	go func() {
		defer s.centralTickerWG.Done()
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.centralTickerStop:
				return
			case <-t.C:
				if s.central != nil && s.central.Connected() {
					_ = s.central.SendProto(uproto.TypeLoadExchange, s.buildLoadExchange())
				}
				if s.centralHub != nil {
					s.centralHub.BroadcastClusters(uproto.TypeLoadExchange, s.buildLoadExchange())
				}
			}
		}
	}()
}

func (s *Server) onCentralConnect(p *PeerConn) {
	log.Printf("ctrl[central] connected to cross %s (cluster=%d)", s.cfg.CentralCtrlAddr, s.cfg.ClusterID)
	_ = p.SendProto(uproto.TypeLoadExchange, s.buildLoadExchange())
	_ = p.SendProto(uproto.TypeInitCentralCampInfo, &uproto.InitCentralCampInfo{
		ClusterID: s.cfg.ClusterID,
	})
}

func (s *Server) onCentralDisconnect() {
	s.canCross.Store(false)
	s.centralClusterID.Store(0)
	if s.platform != nil {
		s.platform.ClearAll()
	}
	if s.cross != nil {
		s.cross.OnCentralDisconnected()
	}
}

func (s *Server) CanCross() bool {
	if s.cfg.CentralCS {
		return true
	}
	return s.central != nil && s.central.Connected() && s.canCross.Load()
}

func (s *Server) onClusterDisconnected(clusterID int32) {
	if s.platform != nil {
		s.platform.RemoveCluster(clusterID)
	}
	if s.cross != nil {
		s.cross.RemoveClusterIdentities(clusterID)
	}
}

func (s *Server) sendToClusterOrCross(clusterID int32, typeID uint32, msg gnetEncoder) bool {
	if s.cfg.CentralCS {
		if s.centralHub == nil {
			return false
		}
		return s.centralHub.SendToCluster(clusterID, typeID, msg)
	}
	if s.central == nil || !s.central.Connected() {
		return false
	}
	return s.central.SendProto(typeID, msg) == nil
}

// --- CrossManager (Transfer State Machine for Flag=1 CS->Central & Flag=2 Central->CS) ---

type PendingCrossTransfer struct {
	AccountID    []byte
	RoleID       int64
	Flag         uint8
	PlatformType int32
	Random       []byte
	GateSID      uint32
	GateID       int32
	UclientSid   uint32
	SrcClusterID int32
	DstClusterID int32
	CreatedAt    time.Time
}

type RemoteIdentity struct {
	AccountID     []byte
	RoleID        int64
	Flag          uint8
	PlatformType  int32
	SrcClusterID  int32
	IP            int32
	IcryptKey     []byte
	OcryptKey     []byte
	AccountName   []byte
	Random        []byte
	DataTimestamp int32
	LoginTime     int32
	AuIsGM        int8
	ChannelID     int32
	ExpiresAt     time.Time
}

type CrossManager struct {
	srv *Server

	mu                  sync.Mutex
	pendingTransfers    map[int64]*PendingCrossTransfer
	pendingIdentities   map[string]*RemoteIdentity
	activeRemoteCluster map[int64]int32 // Cross-side: roleID -> home SrcClusterID
	goingBack           map[int64]*crossGoingBack
}

// crossGoingBack is a role that lost its connection on the cross server: its
// data goes home when the line has saved it.
type crossGoingBack struct {
	saved chan struct{} // the line answered PlayerOffline (or there is no line)
	once  sync.Once
	done  chan struct{} // the data went home
}

func newCrossManager(srv *Server) *CrossManager {
	return &CrossManager{
		srv:                 srv,
		pendingTransfers:    make(map[int64]*PendingCrossTransfer),
		pendingIdentities:   make(map[string]*RemoteIdentity),
		activeRemoteCluster: make(map[int64]int32),
		goingBack:           make(map[int64]*crossGoingBack),
	}
}

func (m *CrossManager) OnCentralDisconnected() {
	m.mu.Lock()
	clear(m.pendingTransfers)
	clear(m.pendingIdentities)
	m.mu.Unlock()
}

func (m *CrossManager) ActiveRemoteCluster(roleID int64) int32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.activeRemoteCluster[roleID]
}

func (m *CrossManager) RemoveClusterIdentities(clusterID int32) {
	m.mu.Lock()
	for k, id := range m.pendingIdentities {
		if id.SrcClusterID == clusterID {
			delete(m.pendingIdentities, k)
		}
	}
	m.mu.Unlock()
}

func (m *CrossManager) InitiateChangeCS(roleID int64, flag uint8, platformType, dstClusterID int32) bool {
	if m.srv.cfg.CentralCS {
		// On Cross: tell source cluster to send player here (Flag=1) OR transfer player on Cross back home (Flag=2).
		if flag == 2 {
			return m.startLocalChangeCS(roleID, flag, platformType, dstClusterID)
		}
		return m.srv.centralHub != nil && m.srv.centralHub.SendToCluster(dstClusterID, uproto.TypeChangeCS, &uproto.ChangeCS{
			Roleid:       roleID,
			Flag:         flag,
			PlatformType: platformType,
			ClusterID:    m.srv.cfg.ClusterID,
		})
	}
	return m.startLocalChangeCS(roleID, flag, platformType, dstClusterID)
}

func (m *CrossManager) HandleChangeCS(p *PeerConn, body []byte) {
	var msg uproto.ChangeCS
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	ok := m.startLocalChangeCS(msg.Roleid, msg.Flag, msg.PlatformType, msg.ClusterID)
	log.Printf("ctrl[cross] ChangeCS role=%d flag=%d platform=%d dst=%d started=%v",
		msg.Roleid, msg.Flag, msg.PlatformType, msg.ClusterID, ok)
}

func (m *CrossManager) startLocalChangeCS(roleID int64, flag uint8, platformType, dstClusterID int32) bool {
	online, ok := m.srv.roles.GetOnline(roleID)
	if !ok || online.LineID <= 0 {
		if !m.srv.cfg.CentralCS {
			_ = m.srv.sendToClusterOrCross(dstClusterID, uproto.TypeChangeCSRe, &uproto.ChangeCSRe{
				Retcode:      159, // ERR_CROSS_OFFLINE
				Roleid:       roleID,
				Flag:         flag,
				PlatformType: platformType,
				DstClusterID: dstClusterID,
			})
		}
		return false
	}

	if dstClusterID == 0 {
		if !m.srv.cfg.CentralCS {
			dstClusterID = m.srv.centralClusterID.Load()
		} else {
			m.mu.Lock()
			dstClusterID = m.activeRemoteCluster[roleID]
			m.mu.Unlock()
		}
	}

	m.mu.Lock()
	m.pendingTransfers[roleID] = &PendingCrossTransfer{
		AccountID:    bytes.Clone(online.AccountID),
		RoleID:       roleID,
		Flag:         flag,
		PlatformType: platformType,
		GateSID:      online.GateSID,
		GateID:       online.GateID,
		UclientSid:   online.UclientSid,
		SrcClusterID: m.srv.cfg.ClusterID,
		DstClusterID: dstClusterID,
		CreatedAt:    time.Now(),
	}
	m.mu.Unlock()

	if !m.srv.lines.SendProtoToLine(online.LineID, uproto.TypePlayerChangeCS, &uproto.PlayerChangeCS{
		Roleid:       roleID,
		Flag:         flag,
		PlatformType: platformType,
		UclientSid:   online.UclientSid,
	}) {
		m.mu.Lock()
		delete(m.pendingTransfers, roleID)
		m.mu.Unlock()
		return false
	}
	return true
}

func (m *CrossManager) HandlePlayerChangeCSRe(body []byte) {
	var msg uproto.PlayerChangeCSRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.mu.Lock()
	pt := m.pendingTransfers[msg.Roleid]
	m.mu.Unlock()

	if msg.Retcode != 0 || pt == nil {
		if pt != nil {
			m.mu.Lock()
			delete(m.pendingTransfers, msg.Roleid)
			m.mu.Unlock()
			_ = m.srv.gates.SendProtoToGate(pt.GateSID, uproto.TypeChangeCSRe, &uproto.ChangeCSRe{
				Retcode:      msg.Retcode,
				Accountid:    pt.AccountID,
				Roleid:       msg.Roleid,
				Flag:         msg.Flag,
				PlatformType: msg.PlatformType,
				DstClusterID: pt.DstClusterID,
				UclientSid:   pt.UclientSid,
			})
		}
		return
	}

	m.srv.platform.clearEnroll(msg.Roleid)
	if m.srv.cfg.CentralCS && msg.Flag == 2 {
		m.srv.campInstDecRole(msg.Roleid)
	}
	if online, ok := m.srv.roles.RemoveOnline(msg.Roleid); ok {
		m.srv.onRoleLeagueOffline(msg.Roleid)
		if m.srv.teams != nil {
			m.srv.teams.OnRoleOfflineMode(msg.Roleid, TeamOfflineCross)
		}
		m.srv.lines.AddPlayer(online.LineID, -1)
		m.srv.broadcastOnlineNum()
	}

	if len(pt.AccountID) == 0 {
		if sess := m.srv.acct.FindByRoleID(msg.Roleid); sess != nil {
			pt.AccountID = bytes.Clone(sess.AccountID)
		}
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBFetchPlayerData, &uproto.DBFetchPlayerDataReq{
		Accountid:    pt.AccountID,
		Roleid:       msg.Roleid,
		Flag:         msg.Flag,
		PlatformType: msg.PlatformType,
	}, 10*time.Second)
	if err != nil {
		m.failTransfer(pt, uproto.ErrCommunication)
		return
	}
	var fetchRes uproto.DBFetchPlayerDataRes
	if decodeProto(resBytes, &fetchRes) != nil || fetchRes.Retcode != uproto.ErrSuccess {
		rc := uproto.ErrCommunication
		if fetchRes.Retcode != 0 {
			rc = fetchRes.Retcode
		}
		m.failTransfer(pt, rc)
		return
	}
	if len(pt.AccountID) == 0 && len(fetchRes.Data.Base.Accountid) > 0 {
		pt.AccountID = bytes.Clone(fetchRes.Data.Base.Accountid)
	}

	rnd := make([]byte, 32)
	_, _ = rand.Read(rnd)
	nowSec := int32(time.Now().Unix())

	var ip int32
	var chID int32
	var isGM int8
	var loginTime = nowSec
	var icKey, ocKey, accName []byte
	if sess := m.srv.acct.Get(pt.AccountID); sess != nil {
		ip = sess.LoginIP
		if msg.Flag == 2 && sess.RemoteIP != 0 {
			ip = sess.RemoteIP
		}
		chID = sess.ChannelID
		isGM = int8(sess.IsGM)
		if sess.LoginTime > 0 {
			loginTime = sess.LoginTime
		}
		icKey = bytes.Clone(sess.IcryptKey)
		ocKey = bytes.Clone(sess.OcryptKey)
		accName = bytes.Clone(sess.AccountName)
	}
	if len(accName) == 0 {
		accName = bytes.Clone(fetchRes.Data.Account.Accountname)
	}

	dstClusterID := pt.DstClusterID
	srcClusterID := m.srv.cfg.ClusterID
	if msg.Flag == 2 {
		// Returning home: resolve home cluster as destination, but keep
		// srcClusterID as this server's ClusterID (100) to match client
		// KeyReestablish.SrcClusterID and C++ DBFetchPlayerData::DoResponse.
		if dstClusterID <= 0 {
			dstClusterID = fetchRes.Data.Base.SrcClusterId
		}
	}

	m.mu.Lock()
	pt.Random = rnd
	pt.DstClusterID = dstClusterID
	m.mu.Unlock()

	pkt := &uproto.SendDataAndIdentity{
		Accountid:     pt.AccountID,
		Roleid:        msg.Roleid,
		Flag:          msg.Flag,
		PlatformType:  msg.PlatformType,
		SrcClusterID:  srcClusterID,
		IP:            ip,
		IcryptKey:     icKey,
		OcryptKey:     ocKey,
		Accountname:   accName,
		Random:        rnd,
		Data:          fetchRes.Data,
		DataTimestamp: fetchRes.Data.Base.DataTimestamp,
		LoginTime:     loginTime,
		AuIsGM:        isGM,
		ChannelID:     chID,
	}
	if !m.srv.sendToClusterOrCross(dstClusterID, uproto.TypeSendDataAndIdentity, pkt) {
		log.Printf("ctrl[cross] SendDataAndIdentity dispatch failed dst=%d role=%d flag=%d", dstClusterID, msg.Roleid, msg.Flag)
		m.failTransfer(pt, uproto.ErrCommunication)
		return
	}
	log.Printf("ctrl[cross] SendDataAndIdentity -> dst=%d role=%d flag=%d data_stamp=%d random=%d",
		dstClusterID, msg.Roleid, msg.Flag, fetchRes.Data.Base.DataTimestamp, len(rnd))
}

func (m *CrossManager) failTransfer(pt *PendingCrossTransfer, retcode int32) {
	m.mu.Lock()
	delete(m.pendingTransfers, pt.RoleID)
	if pt.Flag == 2 {
		delete(m.activeRemoteCluster, pt.RoleID)
	}
	m.mu.Unlock()
	if pt.Flag == 1 {
		_, _ = m.srv.db.CallRPCSync(uproto.TypeDBActivatePlayerData, &uproto.DBActivatePlayerDataReq{Roleid: pt.RoleID}, 5*time.Second)
	} else if pt.Flag == 2 && m.srv.cfg.CentralCS {
		if pt.GateSID != 0 {
			_ = m.srv.gates.SendProtoToGate(pt.GateSID, uproto.TypeKickoutAccount, &uproto.KickoutAccount{
				Accountid:  pt.AccountID,
				UclientSid: pt.UclientSid,
				Cause:      retcode,
			})
		}
		m.srv.acct.RemoveIfMatch(pt.AccountID, pt.GateSID, pt.UclientSid)
		_, _ = m.srv.db.CallRPCSync(uproto.TypeDBDelPlayerData, &uproto.DBDelPlayerDataReq{
			Accountid: pt.AccountID,
			Roleid:    pt.RoleID,
		}, 5*time.Second)
		return
	}
	if pt.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(pt.GateSID, uproto.TypeChangeCSRe, &uproto.ChangeCSRe{
			Retcode:      retcode,
			Accountid:    pt.AccountID,
			Roleid:       pt.RoleID,
			Flag:         pt.Flag,
			PlatformType: pt.PlatformType,
			DstClusterID: pt.DstClusterID,
			UclientSid:   pt.UclientSid,
		})
	}
}

func (m *CrossManager) HandleSendDataAndIdentity(p *PeerConn, body []byte) {
	var msg uproto.SendDataAndIdentity
	if err := decodeProto(body, &msg); err != nil {
		log.Printf("ctrl[cross] SendDataAndIdentity decode err: %v", err)
		return
	}
	replyCluster := msg.SrcClusterID
	if m.srv.cfg.CentralCS && m.srv.centralHub != nil {
		if cid := m.srv.centralHub.ClusterIDForPeer(p); cid > 0 {
			replyCluster = cid
		}
	}
	if m.srv.cfg.CentralCS && msg.Flag == 3 {
		if _, state := m.srv.lookupCentralLoginRoute(msg.Roleid); state != routeFound {
			log.Printf("ctrl[cross] SendDataAndIdentity reject flag=3 role=%d src=%d: no active cross instance (state=%d) -> rc=159",
				msg.Roleid, replyCluster, state)
			if p != nil {
				_ = p.SendProto(uproto.TypeSendDataAndIdentityRe, &uproto.SendDataAndIdentityRe{
					Retcode:      159,
					Accountid:    msg.Accountid,
					Roleid:       msg.Roleid,
					Flag:         msg.Flag,
					PlatformType: msg.PlatformType,
					DstClusterID: m.srv.cfg.ClusterID,
				})
			}
			return
		}
	}

	saveBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBSavePlayerData, &uproto.DBSavePlayerDataReq{
		Accountid:     msg.Accountid,
		Roleid:        msg.Roleid,
		SrcClusterId:  msg.SrcClusterID,
		Data:          msg.Data,
		Flag:          msg.Flag,
		PlatformType:  msg.PlatformType,
		DataTimestamp: msg.DataTimestamp,
	}, 10*time.Second)

	rc := int32(uproto.ErrCommunication)
	if err == nil {
		var saveRes uproto.DBSavePlayerDataRes
		if decodeProto(saveBytes, &saveRes) == nil {
			rc = saveRes.Retcode
		}
	}
	if rc != uproto.ErrSuccess {
		log.Printf("ctrl[cross] HandleSendDataAndIdentity save failed cluster=%d account=%q role=%d flag=%d rc=%d err=%v",
			m.srv.cfg.ClusterID, msg.Accountid, msg.Roleid, msg.Flag, rc, err)
	}

	if rc == uproto.ErrSuccess {
		m.mu.Lock()
		m.pendingIdentities[string(msg.Accountid)] = &RemoteIdentity{
			AccountID:     bytes.Clone(msg.Accountid),
			RoleID:        msg.Roleid,
			Flag:          msg.Flag,
			PlatformType:  msg.PlatformType,
			SrcClusterID:  replyCluster,
			IP:            msg.IP,
			IcryptKey:     bytes.Clone(msg.IcryptKey),
			OcryptKey:     bytes.Clone(msg.OcryptKey),
			AccountName:   bytes.Clone(msg.Accountname),
			Random:        bytes.Clone(msg.Random),
			DataTimestamp: msg.DataTimestamp,
			LoginTime:     msg.LoginTime,
			AuIsGM:        msg.AuIsGM,
			ChannelID:     msg.ChannelID,
			ExpiresAt:     time.Now().Add(2 * time.Minute),
		}
		if m.srv.cfg.CentralCS {
			m.activeRemoteCluster[msg.Roleid] = replyCluster
		}
		m.mu.Unlock()
		if msg.Flag == 2 && msg.PlatformType == PlatformTypeArena {
			m.srv.arenaOnReturn(msg.Roleid, msg.Data.Detail.ArenaData) // arena_award.go
		}
	}

	log.Printf("ctrl[cross] SendDataAndIdentity recv role=%d flag=%d src=%d rc=%d",
		msg.Roleid, msg.Flag, replyCluster, rc)
	re := &uproto.SendDataAndIdentityRe{
		Retcode:      rc,
		Accountid:    msg.Accountid,
		Roleid:       msg.Roleid,
		Flag:         msg.Flag,
		PlatformType: msg.PlatformType,
		DstClusterID: m.srv.cfg.ClusterID,
	}
	if p != nil {
		_ = p.SendProto(uproto.TypeSendDataAndIdentityRe, re)
	}
}

func (m *CrossManager) HandleSendDataAndIdentityRe(body []byte) {
	var msg uproto.SendDataAndIdentityRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.mu.Lock()
	pt := m.pendingTransfers[msg.Roleid]
	delete(m.pendingTransfers, msg.Roleid)
	m.mu.Unlock()
	if pt == nil {
		log.Printf("ctrl[cross] SendDataAndIdentityRe missing pending role=%d flag=%d dst=%d rc=%d",
			msg.Roleid, msg.Flag, msg.DstClusterID, msg.Retcode)
		return
	}
	log.Printf("ctrl[cross] SendDataAndIdentityRe role=%d flag=%d dst=%d rc=%d",
		msg.Roleid, msg.Flag, msg.DstClusterID, msg.Retcode)

	if msg.Retcode != uproto.ErrSuccess {
		m.failTransfer(pt, msg.Retcode)
		return
	}

	if msg.Flag == 1 {
		m.srv.acct.SetRemoteState(pt.AccountID, 2)
	} else if msg.Flag == 2 {
		m.mu.Lock()
		delete(m.activeRemoteCluster, msg.Roleid)
		m.mu.Unlock()
		m.srv.acct.RemoveIfMatch(pt.AccountID, pt.GateSID, pt.UclientSid)
		_, _ = m.srv.db.CallRPCSync(uproto.TypeDBDelPlayerData, &uproto.DBDelPlayerDataReq{
			Accountid: pt.AccountID,
			Roleid:    msg.Roleid,
		}, 5*time.Second)
	}

	dstCluster := msg.DstClusterID
	if dstCluster == 0 {
		dstCluster = pt.DstClusterID
	}
	_ = m.srv.gates.SendProtoToGate(pt.GateSID, uproto.TypeChangeCSRe, &uproto.ChangeCSRe{
		Retcode:      uproto.ErrSuccess,
		Accountid:    pt.AccountID,
		Roleid:       msg.Roleid,
		Flag:         msg.Flag,
		PlatformType: msg.PlatformType,
		Random:       pt.Random,
		DstClusterID: dstCluster,
		UclientSid:   pt.UclientSid,
	})
}

func (m *CrossManager) HandlePlayerIdentityMatch(p *PeerConn, xid uint32, body []byte) {
	var req uproto.PlayerIdentityMatchReq
	if err := decodeProto(body, &req); err != nil {
		_ = p.SendRPCResponse(uproto.TypePlayerIdentityMatch, xid, &uproto.PlayerIdentityMatchRes{Retcode: uproto.ErrCommunication})
		return
	}

	m.mu.Lock()
	ident, hasIdent := m.pendingIdentities[string(req.Accountid)]
	if !hasIdent {
		m.mu.Unlock()
		log.Printf("ctrl[cross] PlayerIdentityMatch missing pendingIdentity account=%q role=%d", req.Accountid, req.Roleid)
		_ = p.SendRPCResponse(uproto.TypePlayerIdentityMatch, xid, &uproto.PlayerIdentityMatchRes{Retcode: uproto.ErrDataNotFind})
		return
	}
	if time.Now().After(ident.ExpiresAt) || ident.RoleID != req.Roleid ||
		(len(ident.Random) > 0 && len(req.Random) > 0 && !bytes.Equal(ident.Random, req.Random)) {
		m.mu.Unlock()
		log.Printf("ctrl[cross] PlayerIdentityMatch mismatch account=%q req_role=%d ident_role=%d expired=%v",
			req.Accountid, req.Roleid, ident.RoleID, time.Now().After(ident.ExpiresAt))
		_ = p.SendRPCResponse(uproto.TypePlayerIdentityMatch, xid, &uproto.PlayerIdentityMatchRes{Retcode: uproto.ErrDataNotFind})
		return
	}
	delete(m.pendingIdentities, string(req.Accountid))
	m.mu.Unlock()

	dbBytes, err := m.srv.db.CallRPCSync(uproto.TypePlayerIdentityMatch, &req, 10*time.Second)
	if err != nil {
		_ = p.SendRPCResponse(uproto.TypePlayerIdentityMatch, xid, &uproto.PlayerIdentityMatchRes{Retcode: uproto.ErrCommunication})
		return
	}
	var res uproto.PlayerIdentityMatchRes
	if decodeProto(dbBytes, &res) != nil || res.Retcode != uproto.ErrSuccess {
		if res.Retcode == 0 {
			res.Retcode = uproto.ErrDBDecode
		}
		_ = p.SendRPCResponse(uproto.TypePlayerIdentityMatch, xid, &res)
		return
	}

	res.IcryptKey = ident.IcryptKey
	res.OcryptKey = ident.OcryptKey
	if len(res.Accountname) == 0 {
		res.Accountname = ident.AccountName
	}
	res.ClusterId = m.srv.cfg.ClusterID

	gateID := m.srv.gates.GateIDForSID(p.sid)
	m.srv.acct.Put(&AccountSession{
		AccountID:    bytes.Clone(req.Accountid),
		AccountKey:   string(req.Accountid),
		AccountName:  bytes.Clone(res.Accountname),
		IcryptKey:    bytes.Clone(ident.IcryptKey),
		OcryptKey:    bytes.Clone(ident.OcryptKey),
		GateSID:      p.sid,
		GateID:       gateID,
		UclientSid:   req.UclientSid,
		RoleID:       req.Roleid,
		ChannelID:    ident.ChannelID,
		LoginIP:      req.Ip,
		RemoteIP:     ident.IP,
		LoginTime:    ident.LoginTime,
		SrcClusterID: ident.SrcClusterID,
		CrossFlag:    ident.Flag,
		IsGM:         uint8(ident.AuIsGM),
	})
	m.srv.roles.SetCached(req.Roleid, res.RoleInfo, res.Friends, uproto.MessageBoard{}, req.Accountid)
	m.srv.roles.UpdatePvpRecord(req.Roleid, res.PvpladderRecord)

	log.Printf("ctrl[cross] PlayerIdentityMatch ok role=%d flag=%d src=%d usid=%d",
		req.Roleid, ident.Flag, ident.SrcClusterID, req.UclientSid)
	_ = p.SendRPCResponse(uproto.TypePlayerIdentityMatch, xid, &res)
}

func (m *CrossManager) HandleRemoteLoginQuery(p *PeerConn, body []byte) {
	var msg uproto.RemoteLoginQuery
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBFreezePlayerData, &uproto.DBFreezePlayerDataReq{
		Roleid:    msg.Roleid,
		Accountid: msg.Accountid,
	}, 5*time.Second)
	rc := int32(uproto.ErrSuccess)
	if err != nil {
		rc = uproto.ErrCommunication
	} else {
		var fRes uproto.DBFreezePlayerDataRes
		if decodeProto(resBytes, &fRes) == nil && fRes.Retcode != uproto.ErrSuccess {
			rc = fRes.Retcode
		}
	}
	log.Printf("ctrl[cross] RemoteLoginQuery role=%d flag=%d rc=%d", msg.Roleid, msg.Flag, rc)
	if rc == uproto.ErrSuccess {
		m.srv.acct.SetRemoteState(msg.Accountid, 2)
	}
	if p != nil {
		_ = p.SendProto(uproto.TypeRemoteLoginQueryRe, &uproto.RemoteLoginQueryRe{
			Retcode:   rc,
			Roleid:    msg.Roleid,
			Accountid: msg.Accountid,
			Flag:      msg.Flag,
		})
	}
}

func (m *CrossManager) HandleRemoteLoginQueryRe(body []byte) {
	var msg uproto.RemoteLoginQueryRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.Retcode != uproto.ErrSuccess {
		log.Printf("ctrl[cross] RemoteLoginQueryRe failed role=%d ret=%d", msg.Roleid, msg.Retcode)
	}
}

func (m *CrossManager) HandleRemoteLogout(body []byte) {
	var msg uproto.RemoteLogout
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	sess := m.srv.acct.Get(msg.Accountid)
	if sess != nil {
		m.srv.acct.SetRemoteState(msg.Accountid, 0)
		if sess.RoleID > 0 {
			_, _ = m.srv.db.CallRPCSync(uproto.TypeDBActivatePlayerData, &uproto.DBActivatePlayerDataReq{Roleid: sess.RoleID}, 5*time.Second)
		}
	}
}

func (m *CrossManager) KickRemoteOrUnfreeze(aid []byte, roleID int64) {
	if m.srv.CanCross() {
		_ = m.srv.sendToClusterOrCross(0, uproto.TypeKickoutRemoteAccount, &uproto.KickoutRemoteAccount{
			Accountid: aid,
			ClusterID: m.srv.cfg.ClusterID,
		})
		return
	}
	if roleID > 0 {
		_, _ = m.srv.db.CallRPCSync(uproto.TypeDBActivatePlayerData, &uproto.DBActivatePlayerDataReq{Roleid: roleID}, 5*time.Second)
	}
}

func (m *CrossManager) HandleKickoutRemoteAccount(p *PeerConn, body []byte) {
	var msg uproto.KickoutRemoteAccount
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	sess := m.srv.acct.Get(msg.Accountid)
	var roleID int64
	var srcCluster = msg.ClusterID
	if sess != nil {
		roleID = sess.RoleID
		if srcCluster <= 0 {
			srcCluster = sess.SrcClusterID
		}
		_ = m.srv.gates.SendProtoToGate(sess.GateSID, uproto.TypeKickoutAccount, &uproto.KickoutAccount{
			Accountid:  sess.AccountID,
			UclientSid: sess.UclientSid,
			Cause:      kickCauseOtherDevice,
		})
	}
	if online, ok := m.srv.roles.FindOnlineByAccount(msg.Accountid); ok {
		roleID = online.RoleID
		if rem, ok2 := m.srv.roles.RemoveOnlineIf(online.RoleID, func(cur *OnlineRole) bool {
			return cur.GateSID == online.GateSID && cur.UclientSid == online.UclientSid
		}); ok2 {
			m.srv.finalizeRoleOffline(rem, kickCauseOtherDevice, true)
		}
	}
	re := func() {
		if p != nil {
			_ = p.SendProto(uproto.TypeKickoutRemoteAccountRe, &uproto.KickoutRemoteAccountRe{
				Retcode:   uproto.ErrSuccess,
				Accountid: msg.Accountid,
			})
		}
	}
	m.mu.Lock()
	back := m.goingBack[roleID]
	m.mu.Unlock()
	if back != nil { // the own server lets the account in only with the new data
		go func() {
			<-back.done
			re()
		}()
		return
	}
	if roleID > 0 && srcCluster > 0 {
		m.sendBackNoIdentity(roleID, msg.Accountid, srcCluster)
	}
	re()
}

func (m *CrossManager) HandleKickoutRemoteAccountRe(body []byte) {
	var msg uproto.KickoutRemoteAccountRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.srv.acct.SetRemoteState(msg.Accountid, 0)
}

// OnCrossDisconnect sends the data of a role that is gone from the cross server
// home. lineSaves: the line has the role still and saves it when it gets
// PlayerOffline; the data waits for its answer (onLineSaved), or what the player
// got since the last save would be lost.
func (m *CrossManager) OnCrossDisconnect(roleID int64, aid []byte, lineSaves bool) {
	if !m.srv.cfg.CentralCS || roleID <= 0 {
		return
	}
	m.mu.Lock()
	_, inTransfer := m.pendingTransfers[roleID]
	srcCluster := m.activeRemoteCluster[roleID]
	if !inTransfer {
		delete(m.activeRemoteCluster, roleID)
	}
	m.mu.Unlock()
	if inTransfer || srcCluster <= 0 {
		return
	}
	b := &crossGoingBack{saved: make(chan struct{}), done: make(chan struct{})}
	m.mu.Lock()
	m.goingBack[roleID] = b
	m.mu.Unlock()
	if !lineSaves {
		m.onLineSaved(roleID)
	}
	go func() {
		t := time.NewTimer(defaultOfflineWaitTTL)
		defer t.Stop()
		select {
		case <-b.saved:
		case <-t.C:
			log.Printf("ctrl[cross] role=%d goes home without an answer of its line", roleID)
		}
		m.sendBackNoIdentity(roleID, aid, srcCluster)
		m.mu.Lock()
		if m.goingBack[roleID] == b {
			delete(m.goingBack, roleID)
		}
		m.mu.Unlock()
		close(b.done)
	}()
}

// onLineSaved: the line has let the role go, its data is in the database.
func (m *CrossManager) onLineSaved(roleID int64) {
	m.mu.Lock()
	b := m.goingBack[roleID]
	m.mu.Unlock()
	if b != nil {
		b.once.Do(func() { close(b.saved) })
	}
}

func (m *CrossManager) sendBackNoIdentity(roleID int64, aid []byte, srcClusterID int32) {
	platform := m.srv.centralPlatformOf(roleID) // the own server gives the award of an arena by it
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBFetchPlayerDataNoIden, &uproto.DBFetchPlayerDataNoIdenReq{
		Accountid: aid,
		Roleid:    roleID,
		Flag:      2,
	}, 10*time.Second)
	if err == nil {
		var fetchRes uproto.DBFetchPlayerDataNoIdenRes
		if decodeProto(resBytes, &fetchRes) == nil && fetchRes.Retcode == uproto.ErrSuccess &&
			len(fetchRes.Data.Base.Name) > 0 && fetchRes.Data.Detail.Level > 0 {
			_ = m.srv.sendToClusterOrCross(srcClusterID, uproto.TypeSendDataNoIdentity, &uproto.SendDataNoIdentity{
				Accountid:     aid,
				Roleid:        roleID,
				Flag:          2,
				PlatformType:  platform,
				SrcClusterID:  srcClusterID,
				Data:          fetchRes.Data,
				DataTimestamp: fetchRes.Data.Base.DataTimestamp,
			})
			return
		}
	}
	_ = m.srv.sendToClusterOrCross(srcClusterID, uproto.TypeUnFreezeRole, &uproto.UnFreezeRole{
		Accountid: aid,
		Roleid:    roleID,
		Flag:      2,
	})
}

func (m *CrossManager) HandleSendDataNoIdentity(p *PeerConn, body []byte) {
	var msg uproto.SendDataNoIdentity
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	saveBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBSavePlayerDataNoIden, &uproto.DBSavePlayerDataNoIdenReq{
		Accountid:     msg.Accountid,
		Roleid:        msg.Roleid,
		SrcClusterId:  msg.SrcClusterID,
		Data:          msg.Data,
		Flag:          msg.Flag,
		PlatformType:  msg.PlatformType,
		DataTimestamp: msg.DataTimestamp,
	}, 10*time.Second)
	rc := int32(uproto.ErrCommunication)
	if err == nil {
		var saveRes uproto.DBSavePlayerDataNoIdenRes
		if decodeProto(saveBytes, &saveRes) == nil {
			rc = saveRes.Retcode
		}
	}
	if rc == uproto.ErrSuccess {
		m.srv.acct.SetRemoteState(msg.Accountid, 0)
		if msg.PlatformType == PlatformTypeArena {
			m.srv.arenaOnReturn(msg.Roleid, msg.Data.Detail.ArenaData) // arena_award.go
		}
	}
	if p != nil {
		_ = p.SendProto(uproto.TypeSendDataNoIdentityRe, &uproto.SendDataNoIdentityRe{
			Retcode:      rc,
			Accountid:    msg.Accountid,
			Roleid:       msg.Roleid,
			Flag:         msg.Flag,
			PlatformType: msg.PlatformType,
			DstClusterID: m.srv.cfg.ClusterID,
		})
	}
}

func (m *CrossManager) HandleSendDataNoIdentityRe(body []byte) {
	var msg uproto.SendDataNoIdentityRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.Retcode == uproto.ErrSuccess {
		_, _ = m.srv.db.CallRPCSync(uproto.TypeDBDelPlayerData, &uproto.DBDelPlayerDataReq{
			Accountid: msg.Accountid,
			Roleid:    msg.Roleid,
		}, 5*time.Second)
	}
}

func (m *CrossManager) HandleUnFreezeRole(body []byte) {
	var msg uproto.UnFreezeRole
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.srv.acct.SetRemoteState(msg.Accountid, 0)
	_, _ = m.srv.db.CallRPCSync(uproto.TypeDBActivatePlayerData, &uproto.DBActivatePlayerDataReq{Roleid: msg.Roleid}, 5*time.Second)
}
