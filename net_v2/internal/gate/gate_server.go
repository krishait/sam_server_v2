package gate

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gslog"
	"samnet/internal/uproto"
)

const maxFrameBytes = 16 * 1024 * 1024

type gnetEncoder interface {
	Encode(*gnet.Writer)
}

// ClientSession represents one connected game client session on a GateServer.
type ClientSession struct {
	sid      uint32
	conn     net.Conn
	clientIP int32

	wmu    sync.Mutex
	ocrypt *CompressARCFour
	closed atomic.Bool

	icryptMu sync.Mutex
	icrypt   *ARCFour

	mu              sync.Mutex
	state           StateID
	stateEnteredAt  time.Time
	lastRecvAt      time.Time
	aliveUntil      time.Time
	readyCloseAt    time.Time
	ignore          bool
	challenge       []byte
	response        []byte
	icryptKey       []byte
	accountID       []byte
	accountName     []byte
	channelID       int32
	mac             []byte
	device          []byte
	osInfo          []byte
	deviceToken     []byte
	appID           []byte
	providerType    []byte
	providerKey     []byte
	token           []byte
	loginTime       time.Time
	roleID          int64
	lineID          int32
	inGame          bool
	status          int
	isGM            bool
	privileges      []uint8
	forbidChatUntil time.Time
	forbidChatInfo  uproto.RoleForbid
}

// RoleData mirrors UENET::RoleData tracked by GateServer::roleinfomap.
type RoleData struct {
	SID       uint32
	AccountID []byte
	RoleID    int64
	LineID    int32
	Status    int // 3 = ready game, 5 = online in world
}

// ServerAttribute mirrors GateServer's cached attribute + feature bitmask from Ctrl.
type ServerAttribute struct {
	Attr     uint32
	FuncMask int64
}

// GateServer implements one GNET GateServer instance, handling client TCP connections,
// asymmetric HMAC-MD5 + ARCFour/CompressARCFour crypto, session state machine, and routing.
type GateServer struct {
	cfg  InstanceConfig
	ctrl *CtrlClient
	line *LineServer

	ln            net.Listener
	nextSID       atomic.Uint32
	totalSessions atomic.Uint64
	stopCh        chan struct{}
	wg            sync.WaitGroup

	mu           sync.RWMutex
	sessions     map[uint32]*ClientSession
	halfLoginSet map[uint32]bool
	roleMap      map[int64]*RoleData
	forbidC2S    map[uint32]bool
	forbidC2SCmd map[int32]bool

	blockDebugCmds atomic.Bool // admin_inject.go: drop players' gs debug commands

	attrMu     sync.RWMutex
	serverAttr ServerAttribute
	debugMode  atomic.Bool
	gameID     atomic.Int32
	clusterID  atomic.Int32

	statsMu  sync.Mutex
	counts   map[uint32]uint64
	unknowns map[uint32]uint64

	// rec journals gs commands (LineData); nil = off.
	rec *gslog.Recorder
}

// NewGateServer wires together one GateServer, its CtrlClient, and its LineServer.
func NewGateServer(cfg InstanceConfig) *GateServer {
	g := &GateServer{
		cfg:          cfg,
		stopCh:       make(chan struct{}),
		sessions:     make(map[uint32]*ClientSession),
		halfLoginSet: make(map[uint32]bool),
		roleMap:      make(map[int64]*RoleData),
		forbidC2S:    make(map[uint32]bool),
		forbidC2SCmd: make(map[int32]bool),
		counts:       make(map[uint32]uint64),
		unknowns:     make(map[uint32]uint64),
	}
	g.nextSID.Store(uint32(cfg.ID)*1000 + 1)
	g.ctrl = NewCtrlClient(cfg, g)
	g.line = NewLineServer(cfg, g)
	return g
}

// Start opens the LineServer, starts CtrlClient, opens the client GateServer listener,
// and launches the 5-second timeout reaper.
func (g *GateServer) Start() error {
	if err := g.line.Start(); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", g.cfg.GateListen)
	if err != nil {
		g.line.Close()
		return err
	}
	g.ln = ln
	g.ctrl.Start()

	log.Printf("gate[%d] client listening on %s (ctrl=%s line=%s)",
		g.cfg.ID, ln.Addr().String(), g.cfg.CtrlAddr, g.line.Addr().String())

	g.wg.Add(2)
	go g.acceptLoop()
	go g.reaperLoop()
	return nil
}

// Close shuts down the client listener, all active client sessions, CtrlClient, and LineServer.
func (g *GateServer) Close() {
	select {
	case <-g.stopCh:
	default:
		close(g.stopCh)
	}
	if g.ln != nil {
		_ = g.ln.Close()
	}

	g.mu.RLock()
	conns := make([]*ClientSession, 0, len(g.sessions))
	for _, s := range g.sessions {
		conns = append(conns, s)
	}
	g.mu.RUnlock()
	for _, s := range conns {
		s.closeConn()
	}

	g.ctrl.Close()
	g.line.Close()
	g.wg.Wait()
}

// ClientAddr returns the listening address for game clients.
func (g *GateServer) ClientAddr() net.Addr {
	if g.ln == nil {
		return nil
	}
	return g.ln.Addr()
}

// LineAddr returns the listening address for GameServer lines.
func (g *GateServer) LineAddr() net.Addr {
	return g.line.Addr()
}

// Ctrl returns the underlying CtrlClient (primarily for tests/diagnostics).
func (g *GateServer) Ctrl() *CtrlClient { return g.ctrl }

// Line returns the underlying LineServer (primarily for tests/diagnostics).
func (g *GateServer) Line() *LineServer { return g.line }

// IsDebugMode reports the DebugMode flag received from Ctrl ConfigGate.
func (g *GateServer) IsDebugMode() bool {
	return g.debugMode.Load()
}

// SetServerAttr updates ServerAttribute (thread-safe).
func (g *GateServer) SetServerAttr(attr uint32, funcMask int64) {
	g.attrMu.Lock()
	g.serverAttr = ServerAttribute{Attr: attr, FuncMask: funcMask}
	g.attrMu.Unlock()
}

// GetServerAttr reads ServerAttribute (thread-safe).
func (g *GateServer) GetServerAttr() ServerAttribute {
	g.attrMu.RLock()
	a := g.serverAttr
	g.attrMu.RUnlock()
	return a
}

func (g *GateServer) acceptLoop() {
	defer g.wg.Done()
	for {
		conn, err := g.ln.Accept()
		if err != nil {
			select {
			case <-g.stopCh:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Printf("gate[%d] accept error: %v", g.cfg.ID, err)
			continue
		}
		if tc, ok := conn.(*net.TCPConn); ok && g.cfg.TCPNoDelay {
			_ = tc.SetNoDelay(true)
		}
		sid := g.nextSID.Add(1)
		if sid == 0 {
			sid = g.nextSID.Add(1)
		}
		g.totalSessions.Add(1)
		g.wg.Add(1)
		go g.serveClient(sid, conn)
	}
}

func (g *GateServer) serveClient(sid uint32, conn net.Conn) {
	defer g.wg.Done()
	defer conn.Close()

	clientIP := ipv4ToInt32(conn.RemoteAddr())
	now := time.Now()
	sess := &ClientSession{
		sid:            sid,
		conn:           conn,
		clientIP:       clientIP,
		state:          StateConnected,
		stateEnteredAt: now,
		lastRecvAt:     now,
	}

	g.mu.Lock()
	g.sessions[sid] = sess
	g.mu.Unlock()

	g.onAddSession(sess)

	var buf []byte
	tmp := make([]byte, 32*1024)
	for {
		n, err := conn.Read(tmp)
		if n > 0 {
			chunk := tmp[:n]
			sess.icryptMu.Lock()
			ic := sess.icrypt
			if ic != nil {
				ic.XORKeyStream(chunk, chunk)
			}
			sess.icryptMu.Unlock()

			buf = append(buf, chunk...)
			for {
				typeID, payload, consumed, frameErr := tryDecodeFrame(buf)
				if frameErr != nil {
					log.Printf("gate[%d] client sid=%d frame error: %v", g.cfg.ID, sid, frameErr)
					g.onDelSession(sess)
					return
				}
				if consumed == 0 {
					break
				}
				buf = buf[consumed:]
				sess.mu.Lock()
				sess.lastRecvAt = time.Now()
				sess.mu.Unlock()
				g.recordCount(typeID)
				if !g.handleClientFrame(sess, typeID, payload) {
					g.onDelSession(sess)
					return
				}
			}
			if len(buf) == 0 && cap(buf) > 128*1024 {
				buf = nil
			}
		}
		if err != nil {
			g.onDelSession(sess)
			return
		}
	}
}

func (g *GateServer) onAddSession(sess *ClientSession) {
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	sa := g.GetServerAttr()
	binary.LittleEndian.PutUint32(nonce[:4], sa.Attr)

	sess.mu.Lock()
	sess.challenge = nonce
	sess.state = StateConnected
	sess.stateEnteredAt = time.Now()
	sess.mu.Unlock()

	now := time.Now()
	_, utcOffSec := now.Zone()
	lv := g.line.Versions()
	ch := &uproto.Challenge{
		Nonce:             nonce,
		ServerTime:        int32(now.Unix()),
		TimezoneBias:      int32(-utcOffSec / 60),
		Version:           int32(g.cfg.ClientVersion),
		DataDataVersion:   lv.DataDataVersion,
		DataStructVersion: lv.DataStructVersion,
		TaskDataVersion:   lv.TaskDataVersion,
		TaskStructVersion: lv.TaskStructVersion,
		FuncMask:          sa.FuncMask,
	}
	w := gnet.NewWriter(64)
	ch.Encode(w)
	_ = sess.SendFrame(uproto.TypeChallenge, w.Bytes())
}

func (g *GateServer) onDelSession(sess *ClientSession) {
	if !sess.closed.CompareAndSwap(false, true) {
		return
	}
	sess.closeConn()

	sess.mu.Lock()
	aid := append([]byte(nil), sess.accountID...)
	roleID := sess.roleID
	sess.roleID = 0
	sess.lineID = 0
	sess.inGame = false
	sess.status = 0
	sess.mu.Unlock()

	g.mu.Lock()
	delete(g.sessions, sess.sid)
	delete(g.halfLoginSet, sess.sid)
	if roleID != 0 {
		if rd, ok := g.roleMap[roleID]; ok && rd.SID == sess.sid {
			delete(g.roleMap, roleID)
		}
	}
	g.mu.Unlock()

	if len(aid) > 0 && g.ctrl != nil {
		_ = g.ctrl.SendProto(uproto.TypeStatusAnnounce, &uproto.StatusAnnounce{
			Accountid:  aid,
			UclientSid: sess.sid,
			Status:     0,
		})
	}
}

func (g *GateServer) reaperLoop() {
	defer g.wg.Done()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()

	for {
		select {
		case <-g.stopCh:
			return
		case now := <-tick.C:
			g.checkSessionTimeouts(now)
		}
	}
}

func (g *GateServer) checkSessionTimeouts(now time.Time) {
	type closeItem struct {
		sid    uint32
		reason string
	}
	var toClose []closeItem

	g.mu.RLock()
	for sid, sess := range g.sessions {
		sess.mu.Lock()
		expired := false
		reason := ""
		if !sess.readyCloseAt.IsZero() && !now.Before(sess.readyCloseAt) {
			expired = true
			reason = "ready_close"
		} else if !sess.aliveUntil.IsZero() && !now.Before(sess.aliveUntil) {
			expired = true
			reason = "alive_timeout"
		} else {
			ref := sess.stateEnteredAt
			if sess.state == StateDataExchgServer || sess.state == StateSelectRole {
				if !sess.lastRecvAt.IsZero() {
					ref = sess.lastRecvAt
				}
			}
			if td := StateTimeout(sess.state); td > 0 && !ref.IsZero() && now.Sub(ref) >= td {
				expired = true
				reason = "state_timeout"
			}
		}
		sess.mu.Unlock()
		if expired {
			toClose = append(toClose, closeItem{sid: sid, reason: reason})
		}
	}
	g.mu.RUnlock()

	for _, it := range toClose {
		g.CloseSession(it.sid, it.reason)
	}
}

// ScheduleLineDisconnectCleanup waits delay and closes any client sessions still attached
// to disconnected lineID unless they logged out or moved to another line.
func (g *GateServer) ScheduleLineDisconnectCleanup(lineID int32, delay time.Duration) {
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-g.stopCh:
		return
	case <-t.C:
	}

	var victims []uint32
	g.mu.RLock()
	for _, rd := range g.roleMap {
		if rd.LineID == lineID {
			victims = append(victims, rd.SID)
		}
	}
	g.mu.RUnlock()

	for _, sid := range victims {
		g.CloseSession(sid, "line disconnected timeout")
	}
}

// SendFrame encodes and writes one protocol frame to the client, encrypting+compressing if OCrypt is active.
func (s *ClientSession) SendFrame(typeID uint32, payload []byte) error {
	if s.closed.Load() {
		return net.ErrClosed
	}
	raw := encodeFrame(typeID, payload)
	s.wmu.Lock()
	if s.ocrypt != nil {
		wire := s.ocrypt.Encrypt(raw)
		if len(wire) == 0 {
			s.wmu.Unlock()
			return nil
		}
		err := writeAll(s.conn, wire)
		s.wmu.Unlock()
		if err != nil {
			s.closeConn()
		}
		return err
	}
	err := writeAll(s.conn, raw)
	s.wmu.Unlock()
	if err != nil {
		s.closeConn()
	}
	return err
}

// SendProto encodes msg and sends it to the client session.
func (s *ClientSession) SendProto(typeID uint32, msg gnetEncoder) error {
	w := gnet.NewWriter(64)
	msg.Encode(w)
	return s.SendFrame(typeID, w.Bytes())
}

// SetOCrypt installs CompressARCFour under the outbound write mutex.
func (s *ClientSession) SetOCrypt(oc *CompressARCFour) {
	s.wmu.Lock()
	s.ocrypt = oc
	s.wmu.Unlock()
}

func (s *ClientSession) closeConn() {
	_ = s.conn.Close()
}

func (s *ClientSession) changeState(st StateID) {
	s.mu.Lock()
	s.state = st
	s.stateEnteredAt = time.Now()
	s.mu.Unlock()
}

func (g *GateServer) getSession(sid uint32) *ClientSession {
	g.mu.RLock()
	s := g.sessions[sid]
	g.mu.RUnlock()
	return s
}

// SendToSession sends a frame to an active client session, returning true on success.
func (g *GateServer) SendToSession(sid uint32, typeID uint32, payload []byte) bool {
	s := g.getSession(sid)
	if s == nil {
		return false
	}
	return s.SendFrame(typeID, payload) == nil
}

// CloseSession closes the client socket for sid (triggering OnDelSession cleanup).
func (g *GateServer) CloseSession(sid uint32, reason string) {
	s := g.getSession(sid)
	if s == nil {
		return
	}
	s.mu.Lock()
	roleID := s.roleID
	st := s.state
	s.mu.Unlock()
	log.Printf("gate[%d] CloseSession sid=%d role=%d state=%d reason=%s", g.cfg.ID, sid, roleID, st, reason)
	s.closeConn()
}

// SessionError sends ErrorInfo(errcode, msg) and marks the session ready to close.
func (g *GateServer) SessionError(sid uint32, errcode int32, msg string) {
	s := g.getSession(sid)
	if s == nil {
		return
	}
	_ = s.SendProto(uproto.TypeErrorInfo, &uproto.ErrorInfo{
		Errcode: errcode,
		Info:    []byte(msg),
	})
	s.mu.Lock()
	s.state = StateToDisconnect
	s.stateEnteredAt = time.Now()
	s.readyCloseAt = time.Now().Add(5 * time.Second)
	s.ignore = true
	s.mu.Unlock()
}

// SendErrorInfo sends ErrorInfo to a client without changing disconnect state.
func (g *GateServer) SendErrorInfo(sid uint32, errcode int32, msg string) {
	s := g.getSession(sid)
	if s == nil {
		return
	}
	_ = s.SendProto(uproto.TypeErrorInfo, &uproto.ErrorInfo{
		Errcode: errcode,
		Info:    []byte(msg),
	})
}

// SetAliveTime extends a client's inactivity deadline.
func (g *GateServer) SetAliveTime(sid uint32, sec int) {
	s := g.getSession(sid)
	if s == nil {
		return
	}
	s.mu.Lock()
	s.aliveUntil = time.Now().Add(time.Duration(sec) * time.Second)
	s.mu.Unlock()
}

// SetReadyCloseTime schedules an idle close deadline.
func (g *GateServer) SetReadyCloseTime(sid uint32, sec int) {
	s := g.getSession(sid)
	if s == nil {
		return
	}
	s.mu.Lock()
	s.readyCloseAt = time.Now().Add(time.Duration(sec) * time.Second)
	s.mu.Unlock()
}

// ValidSid checks whether sid is active.
func (g *GateServer) ValidSid(sid uint32) bool {
	return g.getSession(sid) != nil
}

// ValidAccount verifies sid is active and owns aid.
func (g *GateServer) ValidAccount(sid uint32, aid []byte) bool {
	s := g.getSession(sid)
	if s == nil {
		return false
	}
	s.mu.Lock()
	match := len(s.accountID) > 0 && string(s.accountID) == string(aid)
	s.mu.Unlock()
	return match
}

// ValidRole verifies sid exists and has roleID active.
func (g *GateServer) ValidRole(sid uint32, roleID int64) bool {
	if roleID <= 0 {
		return false
	}
	s := g.getSession(sid)
	if s == nil {
		return false
	}
	s.mu.Lock()
	match := s.roleID == roleID
	s.mu.Unlock()
	return match
}

// IsRoleOnGame checks whether roleID is online in the role map.
func (g *GateServer) IsRoleOnGame(roleID int64) bool {
	g.mu.RLock()
	_, ok := g.roleMap[roleID]
	g.mu.RUnlock()
	return ok
}

// RoleLogin attaches roleID & lineID to sid in both ClientSession and roleMap.
func (g *GateServer) RoleLogin(sid uint32, roleID int64, lineID int32) {
	s := g.getSession(sid)
	if s == nil {
		return
	}
	s.mu.Lock()
	aid := append([]byte(nil), s.accountID...)
	s.roleID = roleID
	s.lineID = lineID
	s.inGame = true
	s.status = 3
	s.state = StateReadyGame
	s.stateEnteredAt = time.Now()
	s.ignore = false
	s.mu.Unlock()

	g.mu.Lock()
	g.roleMap[roleID] = &RoleData{
		SID:       sid,
		AccountID: aid,
		RoleID:    roleID,
		LineID:    lineID,
		Status:    3,
	}
	g.mu.Unlock()
}

// RoleLogout detaches roleID from sid and roleMap.
func (g *GateServer) RoleLogout(sid uint32, roleID int64) {
	s := g.getSession(sid)
	if s != nil {
		s.mu.Lock()
		if s.roleID == roleID {
			s.roleID = 0
			s.lineID = 0
			s.inGame = false
			s.status = 0
		}
		s.mu.Unlock()
	}

	g.mu.Lock()
	if rd, ok := g.roleMap[roleID]; ok && rd.SID == sid {
		delete(g.roleMap, roleID)
	}
	g.mu.Unlock()
}

func (g *GateServer) recordCount(typeID uint32) {
	g.statsMu.Lock()
	g.counts[typeID]++
	g.statsMu.Unlock()
}

func (g *GateServer) recordUnknown(typeID uint32) {
	g.statsMu.Lock()
	g.unknowns[typeID]++
	g.statsMu.Unlock()
}

// Stats returns metrics for this single GateServer + LineServer + CtrlClient.
func (g *GateServer) Stats() map[string]any {
	g.mu.RLock()
	activeClients := len(g.sessions)
	onlineRoles := len(g.roleMap)
	halfLogin := len(g.halfLoginSet)
	g.mu.RUnlock()

	return map[string]any{
		"id":              g.cfg.ID,
		"gate_listen":     g.cfg.GateListen,
		"line_listen":     g.cfg.LineListen,
		"ctrl_addr":       g.cfg.CtrlAddr,
		"ctrl_connected":  g.ctrl.Connected(),
		"ctrl_reconnects": g.ctrl.reconnects.Load(),
		"lines_connected": g.line.LineCount(),
		"line_ids":        g.line.LineIDs(),
		"active_clients":  activeClients,
		"online_roles":    onlineRoles,
		"half_login":      halfLogin,
		"total_sessions":  g.totalSessions.Load(),
	}
}

func ipv4ToInt32(addr net.Addr) int32 {
	ta, ok := addr.(*net.TCPAddr)
	if !ok || ta == nil {
		return 0
	}
	ip4 := ta.IP.To4()
	if ip4 == nil {
		return 0
	}
	return int32(binary.BigEndian.Uint32(ip4))
}

func encodeFrame(typeID uint32, payload []byte) []byte {
	w := gnet.NewWriter(len(payload) + 10)
	w.CompactUint(typeID)
	w.CompactUint(uint32(len(payload)))
	w.Raw(payload)
	return w.Bytes()
}

func tryDecodeFrame(buf []byte) (typeID uint32, payload []byte, consumed int, err error) {
	if len(buf) == 0 {
		return 0, nil, 0, nil
	}
	r := gnet.NewReader(buf)
	tid := r.CompactUint()
	plen := r.CompactUint()
	if r.Err() != nil {
		if errors.Is(r.Err(), gnet.ErrShort) {
			return 0, nil, 0, nil
		}
		return 0, nil, 0, r.Err()
	}
	if plen > maxFrameBytes {
		return 0, nil, 0, gnet.ErrFrameTooLarge
	}
	hdr := r.Offset()
	need := hdr + int(plen)
	if len(buf) < need {
		return 0, nil, 0, nil
	}
	p := make([]byte, int(plen))
	copy(p, buf[hdr:need])
	return tid, p, need, nil
}

func writeAll(conn net.Conn, data []byte) error {
	for len(data) > 0 {
		n, err := conn.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}
