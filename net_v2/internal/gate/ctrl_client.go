package gate

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

var (
	errCtrlDisconnected = errors.New("gate: ctrl client disconnected")
	errRPCTimeout       = errors.New("gate: ctrl rpc timeout")
)

const defaultRPCTimeout = 20 * time.Second

type pendingRPC struct {
	typeID uint32
	cb     func(res []byte, err error)
	timer  *time.Timer
}

type proxyEntry struct {
	ctrlXID  uint32
	typeID   uint32
	expireAt time.Time
}

// CtrlClient manages the TCP connection from a Gate instance to Ctrl,
// handling automatic reconnection, RPC correlation, ProxyRpc relaying, and stats.
type CtrlClient struct {
	gateID int
	addr   string
	noDel  bool
	srv    *GateServer

	wmu        sync.Mutex
	conn       net.Conn
	connected  atomic.Bool
	reconnects atomic.Uint64

	nextXID atomic.Uint32

	pmu     sync.Mutex
	pending map[uint32]*pendingRPC
	proxy   map[uint32]proxyEntry

	statsMu  sync.Mutex
	counts   map[uint32]uint64
	unknowns map[uint32]uint64

	stopCh chan struct{}
	wg     sync.WaitGroup
}

// NewCtrlClient creates a CtrlClient bound to srv. Call Start() to connect.
func NewCtrlClient(cfg InstanceConfig, srv *GateServer) *CtrlClient {
	c := &CtrlClient{
		gateID:   cfg.ID,
		addr:     cfg.CtrlAddr,
		noDel:    cfg.TCPNoDelay,
		srv:      srv,
		pending:  make(map[uint32]*pendingRPC),
		proxy:    make(map[uint32]proxyEntry),
		counts:   make(map[uint32]uint64),
		unknowns: make(map[uint32]uint64),
		stopCh:   make(chan struct{}),
	}
	c.nextXID.Store(1)
	return c
}

// Start begins the background connect/read loop.
func (c *CtrlClient) Start() {
	c.wg.Add(1)
	go c.runLoop()
}

// Close stops reconnecting, closes the active Ctrl socket, and cancels pending RPCs.
func (c *CtrlClient) Close() {
	select {
	case <-c.stopCh:
	default:
		close(c.stopCh)
	}
	c.closeConn()
	c.failAllPending(errCtrlDisconnected)
	c.wg.Wait()
}

// Connected reports whether the TCP link to Ctrl is currently up.
func (c *CtrlClient) Connected() bool {
	return c.connected.Load()
}

func (c *CtrlClient) closeConn() {
	c.wmu.Lock()
	conn := c.conn
	c.conn = nil
	c.wmu.Unlock()
	c.connected.Store(false)
	if conn != nil {
		_ = conn.Close()
	}
}

func (c *CtrlClient) runLoop() {
	defer c.wg.Done()
	for {
		select {
		case <-c.stopCh:
			return
		default:
		}

		dialer := net.Dialer{Timeout: 5 * time.Second}
		conn, err := dialer.Dial("tcp", c.addr)
		if err != nil {
			log.Printf("gate[%d] ctrl dial %s failed: %v", c.gateID, c.addr, err)
			c.waitRetry(3 * time.Second)
			continue
		}
		if tc, ok := conn.(*net.TCPConn); ok && c.noDel {
			_ = tc.SetNoDelay(true)
		}

		c.wmu.Lock()
		c.conn = conn
		c.wmu.Unlock()
		c.connected.Store(true)
		c.reconnects.Add(1)
		log.Printf("gate[%d] ctrl connected: %s", c.gateID, c.addr)

		c.readLoop(conn)
		c.closeConn()
		c.failAllPending(errCtrlDisconnected)
		c.waitRetry(3 * time.Second)
	}
}

func (c *CtrlClient) waitRetry(d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-c.stopCh:
	case <-t.C:
	}
}

func (c *CtrlClient) readLoop(conn net.Conn) {
	var buf []byte
	tmp := make([]byte, 32*1024)
	for {
		n, err := conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				typeID, payload, consumed, frameErr := tryDecodeFrame(buf)
				if frameErr != nil {
					log.Printf("gate[%d] ctrl frame error: %v", c.gateID, frameErr)
					return
				}
				if consumed == 0 {
					break
				}
				buf = buf[consumed:]
				c.handleFrame(typeID, payload)
			}
			if len(buf) == 0 && cap(buf) > 128*1024 {
				buf = nil
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				log.Printf("gate[%d] ctrl read error: %v", c.gateID, err)
			}
			return
		}
	}
}

func (c *CtrlClient) allocXID() uint32 {
	for {
		x := c.nextXID.Add(1) & 0x7fffffff
		if x != 0 {
			return x
		}
	}
}

// SendFrame sends a raw GNET protocol frame to Ctrl.
func (c *CtrlClient) SendFrame(typeID uint32, payload []byte) error {
	raw := encodeFrame(typeID, payload)
	c.wmu.Lock()
	conn := c.conn
	if conn == nil {
		c.wmu.Unlock()
		return errCtrlDisconnected
	}
	err := writeAll(conn, raw)
	c.wmu.Unlock()
	if err != nil {
		c.closeConn()
	}
	return err
}

// SendProto encodes msg and sends it to Ctrl.
func (c *CtrlClient) SendProto(typeID uint32, msg gnetEncoder) error {
	w := gnet.NewWriter(64)
	msg.Encode(w)
	return c.SendFrame(typeID, w.Bytes())
}

// CallRPC invokes an async RPC against Ctrl, invoking cb once when a response arrives or times out.
func (c *CtrlClient) CallRPC(typeID uint32, arg gnetEncoder, timeout time.Duration, cb func(res []byte, err error)) {
	if timeout <= 0 {
		timeout = defaultRPCTimeout
	}
	xid := c.allocXID()
	w := gnet.NewWriter(64)
	w.U32(xid | gnet.RPCRequestBit)
	if arg != nil {
		arg.Encode(w)
	}

	p := &pendingRPC{
		typeID: typeID,
		cb:     cb,
	}
	p.timer = time.AfterFunc(timeout, func() {
		c.pmu.Lock()
		cur, ok := c.pending[xid]
		if ok && cur == p {
			delete(c.pending, xid)
		} else {
			ok = false
		}
		c.pmu.Unlock()
		if ok && cb != nil {
			cb(nil, errRPCTimeout)
		}
	})

	c.pmu.Lock()
	c.pending[xid] = p
	c.pmu.Unlock()

	if err := c.SendFrame(typeID, w.Bytes()); err != nil {
		c.pmu.Lock()
		cur, ok := c.pending[xid]
		if ok && cur == p {
			delete(c.pending, xid)
		} else {
			ok = false
		}
		c.pmu.Unlock()
		if ok {
			p.timer.Stop()
			if cb != nil {
				cb(nil, err)
			}
		}
	}
}

func (c *CtrlClient) failAllPending(err error) {
	c.pmu.Lock()
	pend := c.pending
	c.pending = make(map[uint32]*pendingRPC)
	c.proxy = make(map[uint32]proxyEntry)
	c.pmu.Unlock()

	for _, p := range pend {
		p.timer.Stop()
		if p.cb != nil {
			p.cb(nil, err)
		}
	}
}

func (c *CtrlClient) recordCount(typeID uint32) {
	c.statsMu.Lock()
	c.counts[typeID]++
	c.statsMu.Unlock()
}

func (c *CtrlClient) recordUnknown(typeID uint32) {
	c.statsMu.Lock()
	c.unknowns[typeID]++
	c.statsMu.Unlock()
}

// RelayProxyResponse forwards a client's response for a ProxyRpc back to Ctrl.
func (c *CtrlClient) RelayProxyResponse(typeID uint32, rawPayload []byte) bool {
	if len(rawPayload) < 4 {
		return false
	}
	xid := binary.BigEndian.Uint32(rawPayload[:4])
	if (xid & gnet.RPCRequestBit) != 0 {
		return false
	}
	c.pmu.Lock()
	entry, ok := c.proxy[xid]
	if ok {
		delete(c.proxy, xid)
	}
	c.pmu.Unlock()
	if !ok {
		return false
	}
	out := make([]byte, len(rawPayload))
	copy(out, rawPayload)
	binary.BigEndian.PutUint32(out[:4], entry.ctrlXID&0x7fffffff)
	_ = c.SendFrame(typeID, out)
	return true
}

func (c *CtrlClient) handleFrame(typeID uint32, payload []byte) {
	c.recordCount(typeID)

	if isProxyRPC(typeID) {
		c.handleProxyRPCFromCtrl(typeID, payload)
		return
	}

	if isCtrlRPC(typeID) {
		if len(payload) < 4 {
			log.Printf("gate[%d] short rpc frame id=%d len=%d", c.gateID, typeID, len(payload))
			return
		}
		rawXID := binary.BigEndian.Uint32(payload[:4])
		body := payload[4:]
		if (rawXID & gnet.RPCRequestBit) == 0 {
			c.pmu.Lock()
			p, ok := c.pending[rawXID]
			if ok {
				delete(c.pending, rawXID)
			}
			c.pmu.Unlock()
			if ok {
				p.timer.Stop()
				if p.cb != nil {
					p.cb(body, nil)
				}
			}
			return
		}
		// Incoming RPC request from ctrl (rare; handle cleanly if received).
		log.Printf("gate[%d] unexpected ctrl->gate rpc req id=%d xid=0x%x", c.gateID, typeID, rawXID)
		return
	}

	c.srv.HandleCtrlProtocol(typeID, payload)
}

func isCtrlRPC(typeID uint32) bool {
	switch typeID {
	case uproto.TypeAccountLogin,
		uproto.TypeMatrixPasswd,
		uproto.TypeGetLinePlayerLimit,
		uproto.TypeCommonAuth,
		uproto.TypeLineShopOrderID,
		uproto.TypePlayerIdentityMatch:
		return true
	default:
		return false
	}
}

func isProxyRPC(typeID uint32) bool {
	switch typeID {
	case uproto.TypeTeamApplyRqst,
		uproto.TypeTeamInviteRqst,
		uproto.TypeTeamInviteNotify,
		uproto.TypeGetEngagedNotify,
		uproto.TypeGetMarriedNotify:
		return true
	default:
		return false
	}
}

func (c *CtrlClient) handleProxyRPCFromCtrl(typeID uint32, payload []byte) {
	if len(payload) < 4 {
		return
	}
	ctrlXID := binary.BigEndian.Uint32(payload[:4])
	if (ctrlXID & gnet.RPCRequestBit) == 0 {
		return
	}
	arg := payload[4:]
	targetSID, hasResp, err := extractProxyTargetSID(typeID, arg)
	if err != nil {
		log.Printf("gate[%d] proxy rpc id=%d decode failed: %v", c.gateID, typeID, err)
		return
	}

	proxyXID := c.allocXID()
	now := time.Now()
	c.pmu.Lock()
	for k, v := range c.proxy {
		if now.After(v.expireAt) {
			delete(c.proxy, k)
		}
	}
	if hasResp {
		c.proxy[proxyXID] = proxyEntry{
			ctrlXID:  ctrlXID & 0x7fffffff,
			typeID:   typeID,
			expireAt: now.Add(30 * time.Second),
		}
	}
	c.pmu.Unlock()

	fwd := make([]byte, len(payload))
	copy(fwd, payload)
	binary.BigEndian.PutUint32(fwd[:4], proxyXID|gnet.RPCRequestBit)

	if !c.srv.SendToSession(targetSID, typeID, fwd) {
		if hasResp {
			c.pmu.Lock()
			delete(c.proxy, proxyXID)
			c.pmu.Unlock()
			w := gnet.NewWriter(8)
			w.U32(ctrlXID & 0x7fffffff)
			w.I32(-1) // retcode = ERR_COMMUNICATION / fail
			_ = c.SendFrame(typeID, w.Bytes())
		}
	}
}

func extractProxyTargetSID(typeID uint32, arg []byte) (sid uint32, hasResp bool, err error) {
	r := gnet.NewReader(arg)
	switch typeID {
	case uproto.TypeTeamApplyRqst, uproto.TypeTeamInviteRqst:
		// (int64, Octets, uint8, uint8, int32, uint32 uclient_sid)
		_ = r.I64()
		_ = r.Octets()
		_ = r.U8()
		_ = r.U8()
		_ = r.I32()
		sid = r.U32()
		return sid, true, r.Err()
	case uproto.TypeTeamInviteNotify:
		// (int64, int64, int64, Octets, uint32 uclient_sid)
		_ = r.I64()
		_ = r.I64()
		_ = r.I64()
		_ = r.Octets()
		sid = r.U32()
		return sid, true, r.Err()
	case uproto.TypeGetEngagedNotify, uproto.TypeGetMarriedNotify:
		// (int64, int64, uint32 uclient_sid)
		_ = r.I64()
		_ = r.I64()
		sid = r.U32()
		return sid, false, r.Err()
	default:
		return 0, false, fmt.Errorf("unknown proxy rpc %d", typeID)
	}
}
