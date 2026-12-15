package ctrl

import (
	"encoding/binary"
	"errors"
	"io"
	"log"
	"net"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

const (
	maxFrameBytes     = 16 * 1024 * 1024
	defaultRPCTimeout = 20 * time.Second
)

var (
	errDisconnected = errors.New("ctrl: peer disconnected")
	errRPCTimeout   = errors.New("ctrl: rpc timeout")
)

type gnetEncoder interface {
	Encode(*gnet.Writer)
}

type pendingRPC struct {
	cb    func(res []byte, err error)
	timer *time.Timer
}

// PeerConn represents an active plaintext GNET TCP connection (to a Gate, GS Line, DB, Query, etc.)
// with thread-safe framing and bidirectional RPC correlation.
type PeerConn struct {
	name string
	sid  uint32
	conn net.Conn

	wmu    sync.Mutex
	closed atomic.Bool

	pmu     sync.Mutex
	pending map[uint32]*pendingRPC
	nextXID atomic.Uint32
}

func newPeerConn(name string, sid uint32, conn net.Conn) *PeerConn {
	p := &PeerConn{
		name:    name,
		sid:     sid,
		conn:    conn,
		pending: make(map[uint32]*pendingRPC),
	}
	p.nextXID.Store(1)
	return p
}

// Close closes the underlying socket and fails any pending RPCs.
func (p *PeerConn) Close() {
	if !p.closed.CompareAndSwap(false, true) {
		return
	}
	_ = p.conn.Close()
	p.failAllPending(errDisconnected)
}

func (p *PeerConn) allocXID() uint32 {
	for {
		x := p.nextXID.Add(1) & 0x7fffffff
		if x != 0 {
			return x
		}
	}
}

// SendFrame writes one raw GNET frame (`CompactUint(typeID) + CompactUint(len) + payload`).
func (p *PeerConn) SendFrame(typeID uint32, payload []byte) error {
	if p.closed.Load() {
		return errDisconnected
	}
	raw := encodeFrame(typeID, payload)
	p.wmu.Lock()
	err := writeAll(p.conn, raw)
	p.wmu.Unlock()
	if err != nil {
		p.Close()
	}
	return err
}

// SendProto encodes msg and writes it as a GNET frame.
func (p *PeerConn) SendProto(typeID uint32, msg gnetEncoder) error {
	w := gnet.NewWriter(64)
	if msg != nil {
		msg.Encode(w)
	}
	return p.SendFrame(typeID, w.Bytes())
}

// SendRPCResponse writes an RPC response frame preserving client XID (high bit cleared).
func (p *PeerConn) SendRPCResponse(typeID uint32, reqXID uint32, res gnetEncoder) error {
	w := gnet.NewWriter(64)
	w.U32(reqXID & 0x7fffffff)
	if res != nil {
		res.Encode(w)
	}
	return p.SendFrame(typeID, w.Bytes())
}

// SendRPCResponseRaw writes pre-encoded response bytes preserving client XID (high bit cleared).
func (p *PeerConn) SendRPCResponseRaw(typeID uint32, reqXID uint32, resBody []byte) error {
	w := gnet.NewWriter(len(resBody) + 4)
	w.U32(reqXID & 0x7fffffff)
	w.Raw(resBody)
	return p.SendFrame(typeID, w.Bytes())
}

// CallRPC invokes an async RPC with high-bit XID and runs cb on response or timeout.
func (p *PeerConn) CallRPC(typeID uint32, arg gnetEncoder, timeout time.Duration, cb func(res []byte, err error)) {
	if timeout <= 0 {
		timeout = defaultRPCTimeout
	}
	xid := p.allocXID()
	w := gnet.NewWriter(64)
	w.U32(xid | gnet.RPCRequestBit)
	if arg != nil {
		arg.Encode(w)
	}

	pr := &pendingRPC{cb: cb}
	pr.timer = time.AfterFunc(timeout, func() {
		p.pmu.Lock()
		cur, ok := p.pending[xid]
		if ok && cur == pr {
			delete(p.pending, xid)
		} else {
			ok = false
		}
		p.pmu.Unlock()
		if ok && cb != nil {
			cb(nil, errRPCTimeout)
		}
	})

	p.pmu.Lock()
	p.pending[xid] = pr
	p.pmu.Unlock()

	if err := p.SendFrame(typeID, w.Bytes()); err != nil {
		p.pmu.Lock()
		cur, ok := p.pending[xid]
		if ok && cur == pr {
			delete(p.pending, xid)
		} else {
			ok = false
		}
		p.pmu.Unlock()
		if ok {
			pr.timer.Stop()
			if cb != nil {
				cb(nil, err)
			}
		}
	}
}

// CallRPCSync executes a blocking RPC call with a timeout and returns decoded response bytes.
func (p *PeerConn) CallRPCSync(typeID uint32, arg gnetEncoder, timeout time.Duration) ([]byte, error) {
	if timeout <= 0 {
		timeout = defaultRPCTimeout
	}
	type rpcResult struct {
		res []byte
		err error
	}
	ch := make(chan rpcResult, 1)
	p.CallRPC(typeID, arg, timeout, func(res []byte, err error) {
		ch <- rpcResult{res: res, err: err}
	})
	r := <-ch
	return r.res, r.err
}

func (p *PeerConn) resolveRPC(rawXID uint32, body []byte) bool {
	if (rawXID & gnet.RPCRequestBit) != 0 {
		return false
	}
	xid := rawXID & 0x7fffffff
	p.pmu.Lock()
	pr, ok := p.pending[xid]
	if ok {
		delete(p.pending, xid)
	}
	p.pmu.Unlock()
	if ok {
		pr.timer.Stop()
		if pr.cb != nil {
			pr.cb(body, nil)
		}
	}
	return true
}

func (p *PeerConn) failAllPending(err error) {
	p.pmu.Lock()
	pend := p.pending
	p.pending = make(map[uint32]*pendingRPC)
	p.pmu.Unlock()
	for _, pr := range pend {
		pr.timer.Stop()
		if pr.cb != nil {
			pr.cb(nil, err)
		}
	}
}

func readPeerFrames(p *PeerConn, onFrame func(typeID uint32, payload []byte)) {
	defer p.Close()
	var buf []byte
	tmp := make([]byte, 32*1024)
	for {
		n, err := p.conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				typeID, payload, consumed, frameErr := tryDecodeFrame(buf)
				if frameErr != nil {
					log.Printf("ctrl[%s] sid=%d frame error: %v", p.name, p.sid, frameErr)
					return
				}
				if consumed == 0 {
					break
				}
				buf = buf[consumed:]
				onFrame(typeID, payload)
			}
			if len(buf) == 0 && cap(buf) > 128*1024 {
				buf = nil
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) && !p.closed.Load() {
				log.Printf("ctrl[%s] sid=%d read error: %v", p.name, p.sid, err)
			}
			return
		}
	}
}

// ReconnectClient maintains an auto-reconnecting outbound GNET TCP connection.
type ReconnectClient struct {
	name      string
	addr      string
	noDelay   bool
	connected atomic.Bool

	mu           sync.RWMutex
	cur          *PeerConn
	nextSID      atomic.Uint32
	onConnect    func(*PeerConn)
	onDisconnect func()
	onProtocol   func(*PeerConn, uint32, []byte)
	onRPCReq     func(*PeerConn, uint32, uint32, []byte)

	stopCh chan struct{}
	wg     sync.WaitGroup
}

func newReconnectClient(name, addr string, noDelay bool, onConnect func(*PeerConn), onProtocol func(*PeerConn, uint32, []byte), onRPCReq func(*PeerConn, uint32, uint32, []byte)) *ReconnectClient {
	return &ReconnectClient{
		name:       name,
		addr:       addr,
		noDelay:    noDelay,
		onConnect:  onConnect,
		onProtocol: onProtocol,
		onRPCReq:   onRPCReq,
		stopCh:     make(chan struct{}),
	}
}

func (c *ReconnectClient) Start() {
	if c.addr == "" {
		return
	}
	c.wg.Add(1)
	go c.loop()
}

func (c *ReconnectClient) Close() {
	select {
	case <-c.stopCh:
	default:
		close(c.stopCh)
	}
	c.mu.RLock()
	p := c.cur
	c.mu.RUnlock()
	if p != nil {
		p.Close()
	}
	c.wg.Wait()
}

func (c *ReconnectClient) Connected() bool { return c.connected.Load() }

func (c *ReconnectClient) SetOnDisconnect(fn func()) {
	c.mu.Lock()
	c.onDisconnect = fn
	c.mu.Unlock()
}

func (c *ReconnectClient) Peer() *PeerConn {
	c.mu.RLock()
	p := c.cur
	c.mu.RUnlock()
	return p
}

func (c *ReconnectClient) SendFrame(typeID uint32, payload []byte) error {
	p := c.Peer()
	if p == nil {
		return errDisconnected
	}
	return p.SendFrame(typeID, payload)
}

func (c *ReconnectClient) SendProto(typeID uint32, msg gnetEncoder) error {
	p := c.Peer()
	if p == nil {
		return errDisconnected
	}
	return p.SendProto(typeID, msg)
}

func (c *ReconnectClient) CallRPC(typeID uint32, arg gnetEncoder, timeout time.Duration, cb func(res []byte, err error)) {
	p := c.Peer()
	if p == nil {
		if cb != nil {
			cb(nil, errDisconnected)
		}
		return
	}
	p.CallRPC(typeID, arg, timeout, cb)
}

func (c *ReconnectClient) CallRPCSync(typeID uint32, arg gnetEncoder, timeout time.Duration) ([]byte, error) {
	p := c.Peer()
	if p == nil {
		return nil, errDisconnected
	}
	return p.CallRPCSync(typeID, arg, timeout)
}

func (c *ReconnectClient) loop() {
	defer c.wg.Done()
	for {
		select {
		case <-c.stopCh:
			return
		default:
		}
		dialer := net.Dialer{Timeout: 3 * time.Second}
		conn, err := dialer.Dial("tcp", c.addr)
		if err != nil {
			c.waitRetry(3 * time.Second)
			continue
		}
		if tc, ok := conn.(*net.TCPConn); ok && c.noDelay {
			_ = tc.SetNoDelay(true)
		}
		sid := c.nextSID.Add(1)
		p := newPeerConn(c.name, sid, conn)
		c.mu.Lock()
		c.cur = p
		c.mu.Unlock()
		c.connected.Store(true)
		log.Printf("ctrl[%s] connected to %s (sid=%d)", c.name, c.addr, sid)
		if c.onConnect != nil {
			go c.onConnect(p)
		}
		readPeerFrames(p, func(typeID uint32, payload []byte) {
			if uproto.IsRPC(typeID) && len(payload) >= 4 {
				rawXID := binary.BigEndian.Uint32(payload[:4])
				if (rawXID & gnet.RPCRequestBit) == 0 {
					p.resolveRPC(rawXID, payload[4:])
					return
				}
				if c.onRPCReq != nil {
					go c.onRPCReq(p, typeID, rawXID, payload[4:])
				}
				return
			}
			if c.onProtocol != nil {
				c.onProtocol(p, typeID, payload)
			}
		})
		c.connected.Store(false)
		c.mu.Lock()
		if c.cur == p {
			c.cur = nil
		}
		onDisc := c.onDisconnect
		c.mu.Unlock()
		if onDisc != nil {
			onDisc()
		}
		c.waitRetry(3 * time.Second)
	}
}

func (c *ReconnectClient) waitRetry(d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-c.stopCh:
	case <-t.C:
	}
}

// lineEntry stores one registered GS line connection and its load metrics.
type lineEntry struct {
	lineID      int32
	attr        uint32
	playerLimit int32
	curPlayers  atomic.Int32
	peer        *PeerConn
}

// GateHub accepts connections from Gate instances (CtrlServer on 0.0.0.0:31100).
type GateHub struct {
	addr    string
	noDelay bool
	srv     *Server

	ln      net.Listener
	nextSID  atomic.Uint32
	mu       sync.RWMutex
	gates    map[uint32]*PeerConn
	byGateID map[int32]uint32
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

func newGateHub(addr string, noDelay bool, srv *Server) *GateHub {
	h := &GateHub{
		addr:     addr,
		noDelay:  noDelay,
		srv:      srv,
		gates:    make(map[uint32]*PeerConn),
		byGateID: make(map[int32]uint32),
		stopCh:   make(chan struct{}),
	}
	h.nextSID.Store(1)
	return h
}

func (h *GateHub) Start() error {
	ln, err := net.Listen("tcp", h.addr)
	if err != nil {
		return err
	}
	h.ln = ln
	log.Printf("ctrl[GateHub] listening on %s", ln.Addr().String())
	h.wg.Add(1)
	go h.acceptLoop()
	return nil
}

func (h *GateHub) Addr() net.Addr {
	if h.ln == nil {
		return nil
	}
	return h.ln.Addr()
}

func (h *GateHub) Close() {
	select {
	case <-h.stopCh:
	default:
		close(h.stopCh)
	}
	if h.ln != nil {
		_ = h.ln.Close()
	}
	h.mu.Lock()
	peers := make([]*PeerConn, 0, len(h.gates))
	for _, p := range h.gates {
		peers = append(peers, p)
	}
	h.gates = make(map[uint32]*PeerConn)
	h.mu.Unlock()
	for _, p := range peers {
		p.Close()
	}
	h.wg.Wait()
}

func (h *GateHub) acceptLoop() {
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
		p := newPeerConn("gate", sid, conn)
		h.mu.Lock()
		h.gates[sid] = p
		h.mu.Unlock()
		h.wg.Add(1)
		go h.serveGate(p)
	}
}

func (h *GateHub) serveGate(p *PeerConn) {
	defer h.wg.Done()
	h.srv.onGateConnect(p)
	readPeerFrames(p, func(typeID uint32, payload []byte) {
		h.srv.onGateFrame(p, typeID, payload)
	})
	h.mu.Lock()
	delete(h.gates, p.sid)
	for gid, sid := range h.byGateID {
		if sid == p.sid {
			delete(h.byGateID, gid)
		}
	}
	h.mu.Unlock()
	h.srv.onGateDisconnect(p.sid)
}

func (h *GateHub) BindGateID(gateID int32, sid uint32) {
	if gateID <= 0 || sid == 0 {
		return
	}
	h.mu.Lock()
	h.byGateID[gateID] = sid
	h.mu.Unlock()
}

func (h *GateHub) GetByGateID(gateID int32) *PeerConn {
	h.mu.RLock()
	sid := h.byGateID[gateID]
	p := h.gates[sid]
	h.mu.RUnlock()
	return p
}

func (h *GateHub) GateIDForSID(sid uint32) int32 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for gid, s := range h.byGateID {
		if s == sid {
			return gid
		}
	}
	return int32(sid)
}

func (h *GateHub) SendFrameToGateID(gateID int32, typeID uint32, payload []byte) bool {
	p := h.GetByGateID(gateID)
	if p == nil {
		return false
	}
	return p.SendFrame(typeID, payload) == nil
}

func (h *GateHub) SendProtoToGateID(gateID int32, typeID uint32, msg gnetEncoder) bool {
	p := h.GetByGateID(gateID)
	if p == nil {
		return false
	}
	return p.SendProto(typeID, msg) == nil
}

func (h *GateHub) Count() int {
	h.mu.RLock()
	n := len(h.gates)
	h.mu.RUnlock()
	return n
}

func (h *GateHub) Get(sid uint32) *PeerConn {
	h.mu.RLock()
	p := h.gates[sid]
	h.mu.RUnlock()
	return p
}

func (h *GateHub) SendToGate(sid uint32, typeID uint32, payload []byte) bool {
	p := h.Get(sid)
	if p == nil {
		return false
	}
	return p.SendFrame(typeID, payload) == nil
}

func (h *GateHub) SendProtoToGate(sid uint32, typeID uint32, msg gnetEncoder) bool {
	p := h.Get(sid)
	if p == nil {
		return false
	}
	return p.SendProto(typeID, msg) == nil
}

func (h *GateHub) BroadcastFrame(typeID uint32, payload []byte) {
	h.mu.RLock()
	peers := make([]*PeerConn, 0, len(h.gates))
	for _, p := range h.gates {
		peers = append(peers, p)
	}
	h.mu.RUnlock()
	for _, p := range peers {
		_ = p.SendFrame(typeID, payload)
	}
}

func (h *GateHub) BroadcastProto(typeID uint32, msg gnetEncoder) {
	w := gnet.NewWriter(64)
	msg.Encode(w)
	h.BroadcastFrame(typeID, w.Bytes())
}

// LineHub accepts GameServer (`gs` / `ext1..5`) connections (LineServer on 127.0.0.1:31300).
type LineHub struct {
	addr    string
	noDelay bool
	srv     *Server

	ln      net.Listener
	nextSID atomic.Uint32
	mu      sync.RWMutex
	bySID   map[uint32]*PeerConn
	byLine  map[int32]*lineEntry
	stopCh  chan struct{}
	wg      sync.WaitGroup
}

func newLineHub(addr string, noDelay bool, srv *Server) *LineHub {
	h := &LineHub{
		addr:    addr,
		noDelay: noDelay,
		srv:     srv,
		bySID:   make(map[uint32]*PeerConn),
		byLine:  make(map[int32]*lineEntry),
		stopCh:  make(chan struct{}),
	}
	h.nextSID.Store(1)
	return h
}

func (h *LineHub) Start() error {
	ln, err := net.Listen("tcp", h.addr)
	if err != nil {
		return err
	}
	h.ln = ln
	log.Printf("ctrl[LineHub] listening on %s", ln.Addr().String())
	h.wg.Add(1)
	go h.acceptLoop()
	return nil
}

func (h *LineHub) Addr() net.Addr {
	if h.ln == nil {
		return nil
	}
	return h.ln.Addr()
}

func (h *LineHub) Close() {
	select {
	case <-h.stopCh:
	default:
		close(h.stopCh)
	}
	if h.ln != nil {
		_ = h.ln.Close()
	}
	h.mu.Lock()
	peers := make([]*PeerConn, 0, len(h.bySID))
	for _, p := range h.bySID {
		peers = append(peers, p)
	}
	h.bySID = make(map[uint32]*PeerConn)
	h.byLine = make(map[int32]*lineEntry)
	h.mu.Unlock()
	for _, p := range peers {
		p.Close()
	}
	h.wg.Wait()
}

func (h *LineHub) acceptLoop() {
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
		p := newPeerConn("line", sid, conn)
		h.mu.Lock()
		h.bySID[sid] = p
		h.mu.Unlock()
		h.wg.Add(1)
		go h.serveLine(p)
	}
}

func (h *LineHub) serveLine(p *PeerConn) {
	defer h.wg.Done()
	h.srv.onLineConnect(p)
	readPeerFrames(p, func(typeID uint32, payload []byte) {
		h.srv.onLineFrame(p, typeID, payload)
	})
	var removedLineID int32
	h.mu.Lock()
	delete(h.bySID, p.sid)
	for lid, le := range h.byLine {
		if le.peer == p {
			removedLineID = lid
			delete(h.byLine, lid)
			break
		}
	}
	h.mu.Unlock()
	if removedLineID != 0 {
		h.srv.onLineDisconnect(removedLineID)
	}
}

func (h *LineHub) RegisterLine(p *PeerConn, lineID int32, attr, playerLimit uint32) bool {
	h.mu.Lock()
	if _, exists := h.byLine[lineID]; exists {
		h.mu.Unlock()
		return false
	}
	lim := int32(playerLimit)
	if lim <= 0 {
		lim = 1000
	}
	h.byLine[lineID] = &lineEntry{
		lineID:      lineID,
		attr:        attr,
		playerLimit: lim,
		peer:        p,
	}
	h.mu.Unlock()
	return true
}

func (h *LineHub) LineIDForPeer(p *PeerConn) int32 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for lid, le := range h.byLine {
		if le.peer == p {
			return lid
		}
	}
	return 0
}

func (h *LineHub) HasLine(lineID int32) bool {
	return h.PeerForLine(lineID) != nil
}

func (h *LineHub) PeerForLine(lineID int32) *PeerConn {
	h.mu.RLock()
	le := h.byLine[lineID]
	h.mu.RUnlock()
	if le == nil {
		return nil
	}
	return le.peer
}

func (h *LineHub) SendToLine(lineID int32, typeID uint32, payload []byte) bool {
	h.mu.RLock()
	le := h.byLine[lineID]
	h.mu.RUnlock()
	if le == nil {
		return false
	}
	return le.peer.SendFrame(typeID, payload) == nil
}

func (h *LineHub) SendProtoToLine(lineID int32, typeID uint32, msg gnetEncoder) bool {
	h.mu.RLock()
	le := h.byLine[lineID]
	h.mu.RUnlock()
	if le == nil {
		return false
	}
	return le.peer.SendProto(typeID, msg) == nil
}

func (h *LineHub) BroadcastProto(typeID uint32, msg gnetEncoder, exceptSID uint32) {
	w := gnet.NewWriter(64)
	msg.Encode(w)
	data := w.Bytes()

	h.mu.RLock()
	peers := make([]*PeerConn, 0, len(h.byLine))
	for _, le := range h.byLine {
		if le.peer.sid != exceptSID {
			peers = append(peers, le.peer)
		}
	}
	h.mu.RUnlock()
	for _, p := range peers {
		_ = p.SendFrame(typeID, data)
	}
}

func (h *LineHub) AddPlayer(lineID int32, delta int32) {
	h.mu.RLock()
	le := h.byLine[lineID]
	h.mu.RUnlock()
	if le == nil {
		return
	}
	for {
		cur := le.curPlayers.Load()
		next := cur + delta
		if next < 0 {
			next = 0
		}
		if le.curPlayers.CompareAndSwap(cur, next) {
			return
		}
	}
}

// LineLoad reports a line's player count, limit and hidden flag (attr 1),
// like the original LineServer::GetLinePlayerCount / IsHide used by ChooseLine.
func (h *LineHub) LineLoad(lineID int32) (cur, limit int32, hidden, ok bool) {
	h.mu.RLock()
	le := h.byLine[lineID]
	h.mu.RUnlock()
	if le == nil || le.peer == nil {
		return 0, 0, false, false
	}
	return le.curPlayers.Load(), le.playerLimit, le.attr == 1, true
}

// PickLine validates requested lineID (or picks the least-loaded normal line when requested == 0).
func (h *LineHub) PickLine(requested int32) int32 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if requested > 0 {
		if le, ok := h.byLine[requested]; ok && le != nil {
			return requested
		}
		return 0
	}
	var bestID int32
	var bestCount int32 = 1<<30 - 1
	for lid, le := range h.byLine {
		if le.attr == 1 {
			continue
		}
		cnt := le.curPlayers.Load()
		if cnt < bestCount || (cnt == bestCount && (bestID == 0 || lid < bestID)) {
			bestID = lid
			bestCount = cnt
		}
	}
	if bestID == 0 {
		for lid := range h.byLine {
			if bestID == 0 || lid < bestID {
				bestID = lid
			}
		}
	}
	return bestID
}

// PickLoginLine selects the target line for a login/relogin request.
// When requested == 0 and preferred is non-empty, it prefers the least-loaded
// registered, visible, non-full line in preferred before falling back to PickLine(0).
func (h *LineHub) PickLoginLine(requested int32, preferred []int32) int32 {
	if requested > 0 || len(preferred) == 0 {
		return h.PickLine(requested)
	}
	h.mu.RLock()
	var bestID int32
	var bestCount int32 = 1<<30 - 1
	for _, lid := range preferred {
		le := h.byLine[lid]
		if le == nil || le.peer == nil || le.attr == 1 {
			continue
		}
		cnt := le.curPlayers.Load()
		if le.playerLimit > 0 && cnt >= le.playerLimit {
			continue
		}
		if cnt < bestCount || (cnt == bestCount && (bestID == 0 || lid < bestID)) {
			bestID = lid
			bestCount = cnt
		}
	}
	h.mu.RUnlock()
	if bestID > 0 {
		return bestID
	}
	return h.PickLine(0)
}

func (h *LineHub) Limits() []uproto.LinePlayerLimit {
	h.mu.RLock()
	out := make([]uproto.LinePlayerLimit, 0, len(h.byLine))
	for _, le := range h.byLine {
		out = append(out, uproto.LinePlayerLimit{
			LineID: le.lineID,
			CurNum: le.curPlayers.Load(),
			MaxNum: le.playerLimit,
		})
	}
	h.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].LineID < out[j].LineID })
	return out
}

func (h *LineHub) LineIDs() []int32 {
	h.mu.RLock()
	out := make([]int32, 0, len(h.byLine))
	for id := range h.byLine {
		out = append(out, id)
	}
	h.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (h *LineHub) Count() int {
	h.mu.RLock()
	n := len(h.byLine)
	h.mu.RUnlock()
	return n
}

func (h *LineHub) Peers() []*PeerConn {
	h.mu.RLock()
	peers := make([]*PeerConn, 0, len(h.byLine))
	for _, le := range h.byLine {
		peers = append(peers, le.peer)
	}
	h.mu.RUnlock()
	return peers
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
