package gate

import (
	"errors"
	"io"
	"log"
	"net"
	"sort"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

type lineConn struct {
	sid         uint32
	lineID      int32
	attr        uint32
	playerLimit uint32
	info        uproto.LineInfo
	conn        net.Conn
	wmu         sync.Mutex
}

// LineVersions stores the dataset/task version numbers negotiated with Ctrl and GS lines.
type LineVersions struct {
	DataDataVersion   int32
	DataStructVersion int32
	TaskDataVersion   int32
	TaskStructVersion int32
}

// LineServer accepts TCP connections from GameServer line processes (`gs` / `ext1..N`),
// tracks registered lines and load limits, and routes C2S/S2C LineData & chat multicast.
type LineServer struct {
	gateID int
	addr   string
	noDel  bool
	srv    *GateServer

	ln      net.Listener
	nextSID atomic.Uint32
	stopCh  chan struct{}
	wg      sync.WaitGroup

	mu            sync.RWMutex
	lines         map[int32]*lineConn
	lineListCache []uproto.LineInfo
	versions      LineVersions

	statsMu  sync.Mutex
	counts   map[uint32]uint64
	unknowns map[uint32]uint64
}

// NewLineServer creates a LineServer listener bound to srv.
func NewLineServer(cfg InstanceConfig, srv *GateServer) *LineServer {
	l := &LineServer{
		gateID:   cfg.ID,
		addr:     cfg.LineListen,
		noDel:    cfg.TCPNoDelay,
		srv:      srv,
		stopCh:   make(chan struct{}),
		lines:    make(map[int32]*lineConn),
		counts:   make(map[uint32]uint64),
		unknowns: make(map[uint32]uint64),
	}
	l.nextSID.Store(1)
	return l
}

// Start opens the LineServer TCP listener.
func (l *LineServer) Start() error {
	ln, err := net.Listen("tcp", l.addr)
	if err != nil {
		return err
	}
	l.ln = ln
	log.Printf("gate[%d] line listening on %s", l.gateID, ln.Addr().String())
	l.wg.Add(2)
	go l.acceptLoop()
	go l.refreshLimitsLoop()
	return nil
}

func (l *LineServer) refreshLimitsLoop() {
	defer l.wg.Done()
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-l.stopCh:
			return
		case <-t.C:
			l.RequestLineLimits()
		}
	}
}

// Addr returns the listening address (useful with :0 in tests).
func (l *LineServer) Addr() net.Addr {
	if l.ln == nil {
		return nil
	}
	return l.ln.Addr()
}

// Close stops accepting and closes all line sockets.
func (l *LineServer) Close() {
	select {
	case <-l.stopCh:
	default:
		close(l.stopCh)
	}
	if l.ln != nil {
		_ = l.ln.Close()
	}
	l.mu.Lock()
	conns := make([]*lineConn, 0, len(l.lines))
	for _, lc := range l.lines {
		conns = append(conns, lc)
	}
	l.lines = make(map[int32]*lineConn)
	l.lineListCache = nil
	l.mu.Unlock()

	for _, lc := range conns {
		_ = lc.conn.Close()
	}
	l.wg.Wait()
}

// SetVersions updates expected data/task versions from ConfigGate.
func (l *LineServer) SetVersions(v LineVersions) {
	l.mu.Lock()
	l.versions = v
	l.mu.Unlock()
}

// Versions returns a snapshot of the configured data/task versions.
func (l *LineServer) Versions() LineVersions {
	l.mu.RLock()
	v := l.versions
	l.mu.RUnlock()
	return v
}

// LineIDs returns sorted registered line IDs for diagnostics/stats.
func (l *LineServer) LineIDs() []int32 {
	l.mu.RLock()
	out := make([]int32, 0, len(l.lines))
	for id := range l.lines {
		out = append(out, id)
	}
	l.mu.RUnlock()
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j-1] > out[j]; j-- {
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}

// LineCount returns the number of active connected game lines.
func (l *LineServer) LineCount() int {
	l.mu.RLock()
	n := len(l.lines)
	l.mu.RUnlock()
	return n
}

func (l *LineServer) acceptLoop() {
	defer l.wg.Done()
	for {
		conn, err := l.ln.Accept()
		if err != nil {
			select {
			case <-l.stopCh:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Printf("gate[%d] line accept error: %v", l.gateID, err)
			continue
		}
		if tc, ok := conn.(*net.TCPConn); ok && l.noDel {
			_ = tc.SetNoDelay(true)
		}
		sid := l.nextSID.Add(1)
		l.wg.Add(1)
		go l.serveConn(sid, conn)
	}
}

func (l *LineServer) serveConn(sid uint32, conn net.Conn) {
	defer l.wg.Done()
	defer conn.Close()

	var regLineID int32
	var registered bool
	var buf []byte
	tmp := make([]byte, 32*1024)

	for {
		n, err := conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				typeID, payload, consumed, frameErr := tryDecodeFrame(buf)
				if frameErr != nil {
					log.Printf("gate[%d] line(%d) frame error: %v", l.gateID, regLineID, frameErr)
					return
				}
				if consumed == 0 {
					break
				}
				buf = buf[consumed:]
				l.recordCount(typeID)

				if typeID == uproto.TypeLineRegister {
					lid, keep := l.handleLineRegister(sid, conn, payload)
					if !keep {
						return
					}
					if !registered {
						regLineID = lid
						registered = true
					}
					continue
				}
				l.handleLineProtocol(typeID, payload)
			}
			if len(buf) == 0 && cap(buf) > 128*1024 {
				buf = nil
			}
		}
		if err != nil {
			if registered {
				l.onLineDisconnect(regLineID, sid)
			}
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				log.Printf("gate[%d] line(%d) read error: %v", l.gateID, regLineID, err)
			}
			return
		}
	}
}

func (l *LineServer) onLineDisconnect(lineID int32, sid uint32) {
	l.mu.Lock()
	cur, ok := l.lines[lineID]
	if ok && cur.sid == sid {
		delete(l.lines, lineID)
	}
	// Remove from cache too so CheckLineLimit reflects unavailability.
	filtered := l.lineListCache[:0]
	for _, li := range l.lineListCache {
		if li.ID != lineID {
			filtered = append(filtered, li)
		}
	}
	l.lineListCache = filtered
	l.mu.Unlock()

	log.Printf("gate[%d] line %d disconnected, scheduling 15s player cleanup", l.gateID, lineID)
	go l.srv.ScheduleLineDisconnectCleanup(lineID, 15*time.Second)
}

func (l *LineServer) handleLineRegister(sid uint32, conn net.Conn, payload []byte) (int32, bool) {
	var req uproto.LineRegister
	if err := req.Decode(gnet.NewReader(payload)); err != nil {
		log.Printf("gate[%d] LineRegister decode error: %v", l.gateID, err)
		return 0, false
	}

	lineID := req.ID
	l.mu.Lock()
	if _, dup := l.lines[lineID]; dup {
		l.mu.Unlock()
		log.Printf("gate[%d] duplicate LineRegister id=%d", l.gateID, lineID)
		return lineID, false
	}
	exp := l.versions
	debug := l.srv.IsDebugMode()
	if !debug {
		if (exp.DataDataVersion > 0 && req.DataDataVersion != exp.DataDataVersion) ||
			(exp.DataStructVersion > 0 && req.DataStructVersion != exp.DataStructVersion) ||
			(exp.TaskDataVersion > 0 && req.TaskDataVersion != exp.TaskDataVersion) ||
			(exp.TaskStructVersion > 0 && req.TaskStructVersion != exp.TaskStructVersion) {
			l.mu.Unlock()
			log.Printf("gate[%d] LineRegister id=%d version mismatch", l.gateID, lineID)
			return lineID, false
		}
	}

	info := req.LineInfo
	info.Name = toUTF16LEName(req.LineInfo.Name)
	lc := &lineConn{
		sid:         sid,
		lineID:      lineID,
		attr:        req.Attr,
		playerLimit: req.PlayerLimit,
		info:        info,
		conn:        conn,
	}
	l.lines[lineID] = lc
	// Also seed lineListCache if not hidden so GetLineList works immediately even before ctrl answers GetLinePlayerLimit.
	if req.Attr != 1 {
		found := false
		for i := range l.lineListCache {
			if l.lineListCache[i].ID == lineID {
				l.lineListCache[i] = info
				found = true
				break
			}
		}
		if !found {
			l.lineListCache = append(l.lineListCache, info)
			sort.Slice(l.lineListCache, func(i, j int) bool {
				return l.lineListCache[i].ID < l.lineListCache[j].ID
			})
		}
	}
	l.mu.Unlock()

	log.Printf("gate[%d] LineRegister id=%d attr=%d namesize=%d load=%d",
		l.gateID, lineID, req.Attr, len(req.LineInfo.Name), req.LineInfo.Load)

	// Echo LineRegister back with gate ID (mirrors C++ LineRegister::Handle).
	req.ID = int32(l.gateID)
	w := gnet.NewWriter(64)
	req.Encode(w)
	_ = l.sendLine(lc, uproto.TypeLineRegister, w.Bytes())

	// Refresh authoritative line limits from Ctrl if connected.
	l.RequestLineLimits()
	return lineID, true
}

// toUTF16LEName matches CharsetConverter::conv_charset_g2u behavior for ASCII/UTF-8 line names
// while avoiding external iconv dependencies.
func toUTF16LEName(src []byte) []byte {
	if len(src) == 0 {
		return nil
	}
	// If already looks like ASCII/UTF-16LE (even length, every odd byte is 0 and first byte >= 0x20), keep as-is.
	if len(src)%2 == 0 && len(src) >= 2 && src[0] >= 0x20 && src[1] == 0 {
		return append([]byte(nil), src...)
	}
	if utf8.Valid(src) {
		out := make([]byte, 0, len(src)*2)
		for _, r := range string(src) {
			if r <= 0xFFFF {
				out = append(out, byte(r), byte(r>>8))
			}
		}
		return out
	}
	out := make([]byte, 0, len(src)*2)
	for _, b := range src {
		out = append(out, b, 0)
	}
	return out
}

func (l *LineServer) sendLine(lc *lineConn, typeID uint32, payload []byte) error {
	raw := encodeFrame(typeID, payload)
	lc.wmu.Lock()
	err := writeAll(lc.conn, raw)
	lc.wmu.Unlock()
	if err != nil {
		_ = lc.conn.Close()
	}
	return err
}

// DispatchProtocol forwards a raw GNET protocol frame to the given line ID.
func (l *LineServer) DispatchProtocol(lineID int32, typeID uint32, payload []byte) bool {
	l.mu.RLock()
	lc := l.lines[lineID]
	l.mu.RUnlock()
	if lc == nil {
		return false
	}
	return l.sendLine(lc, typeID, payload) == nil
}

// DispatchProto encodes msg and sends it to the given line ID.
func (l *LineServer) DispatchProto(lineID int32, typeID uint32, msg gnetEncoder) bool {
	w := gnet.NewWriter(64)
	msg.Encode(w)
	return l.DispatchProtocol(lineID, typeID, w.Bytes())
}

// RequestLineLimits asynchronously requests GetLinePlayerLimit RPC (14) from Ctrl.
func (l *LineServer) RequestLineLimits() {
	if l.srv == nil || l.srv.ctrl == nil || !l.srv.ctrl.Connected() {
		return
	}
	req := &uproto.GetLinePlayerLimitReq{GateID: int32(l.gateID)}
	l.srv.ctrl.CallRPC(uproto.TypeGetLinePlayerLimit, req, 10*time.Second, func(resBytes []byte, err error) {
		if err != nil {
			return
		}
		var res uproto.GetLinePlayerLimitRes
		if decErr := res.Decode(gnet.NewReader(resBytes)); decErr != nil {
			return
		}
		l.SetLineLimits(res.Limits)
	})
}

// SetLineLimits updates lineListCache from Ctrl's GetLinePlayerLimit response,
// matching C++ LineServer::SetLineLimits exact math and visibility filtering.
func (l *LineServer) SetLineLimits(limits []uproto.LinePlayerLimit) {
	l.mu.Lock()
	defer l.mu.Unlock()

	cache := make([]uproto.LineInfo, 0, len(l.lines))
	seen := make(map[int32]bool, len(limits))
	for _, lim := range limits {
		lc, ok := l.lines[lim.LineID]
		if !ok || lc.attr == 1 {
			continue
		}
		seen[lim.LineID] = true
		info := lc.info
		if lim.CurNum < lim.MaxNum && lim.MaxNum > 0 {
			info.Load = int32((float32(lim.CurNum) * 100.0) / float32(lim.MaxNum))
		} else {
			info.Load = 100
		}
		cache = append(cache, info)
	}
	// Preserve locally connected non-hidden GS lines that have not yet appeared in Ctrl's limit list
	// (e.g. Gate LineRegister completed milliseconds before Ctrl LineRegister).
	for lineID, lc := range l.lines {
		if seen[lineID] || lc.attr == 1 {
			continue
		}
		info := lc.info
		info.Load = 0
		cache = append(cache, info)
	}
	sort.Slice(cache, func(i, j int) bool {
		return cache[i].ID < cache[j].ID
	})
	l.lineListCache = cache
}

// GetLineList returns a copy of the cached non-hidden LineInfo slice.
// If the cache is empty, it triggers a background GetLinePlayerLimit RPC refresh.
func (l *LineServer) GetLineList() []uproto.LineInfo {
	l.mu.RLock()
	out := make([]uproto.LineInfo, len(l.lineListCache))
	copy(out, l.lineListCache)
	l.mu.RUnlock()
	if len(out) == 0 {
		l.RequestLineLimits()
	}
	return out
}

// CheckLineLimit matches C++ LineServer::CheckLineLimit return codes:
// 0 = OK (or lineID==0 auto-select), -1 = empty line cache (triggers refresh),
// -2 = line not found, 1 = line full (load > 99).
func (l *LineServer) CheckLineLimit(lineID int32) int {
	if lineID == 0 {
		return 0
	}
	l.mu.RLock()
	if len(l.lineListCache) == 0 {
		l.mu.RUnlock()
		l.RequestLineLimits()
		return -1
	}
	for _, li := range l.lineListCache {
		if li.ID == lineID {
			load := li.Load
			l.mu.RUnlock()
			if load > 99 {
				return 1
			}
			return 0
		}
	}
	l.mu.RUnlock()
	return -2
}

func (l *LineServer) handleLineProtocol(typeID uint32, payload []byte) {
	r := gnet.NewReader(payload)
	switch typeID {
	case uproto.TypeS2CLineData:
		roleID := r.I64()
		uclientSID := r.U32()
		data := r.Octets()
		if r.Err() != nil {
			return
		}
		if l.srv.ValidRole(uclientSID, roleID) {
			l.srv.rec.S2C(l.gateID, roleID, uclientSID, data)
			w := gnet.NewWriter(len(data) + 8)
			(&uproto.LineData{Data: data}).Encode(w)
			l.srv.SendToSession(uclientSID, uproto.TypeLineData, w.Bytes())
		}

	case uproto.TypeS2CMulticast:
		var m uproto.S2CMulticast
		if err := m.Decode(r); err != nil {
			return
		}
		w := gnet.NewWriter(len(m.Data) + 8)
		(&uproto.LineData{Data: m.Data}).Encode(w)
		ldBytes := w.Bytes()
		if l.srv.rec != nil {
			roles := make([]int64, len(m.Playerlist))
			for i, p := range m.Playerlist {
				roles[i] = p.Roleid
			}
			l.srv.rec.Multicast(l.gateID, roles, m.Data)
		}
		for _, p := range m.Playerlist {
			l.srv.SendToSession(p.UclientSid, uproto.TypeLineData, ldBytes)
		}

	case uproto.TypeS2CBroadcast:
		// 17-byte no-op in C++ gate.
		return

	case uproto.TypeMultiSendProtocol:
		var m uproto.MultiSendProtocol
		if err := m.Decode(r); err != nil {
			return
		}
		if ptype, pdata, ok := unwrapInnerFrame(m.Proto); ok {
			for _, p := range m.Playerlist {
				if l.srv.ValidRole(p.UclientSid, p.Roleid) {
					l.srv.SendToSession(p.UclientSid, ptype, pdata)
				}
			}
		}

	case uproto.TypeChatMultiCast:
		var m uproto.ChatMultiCast
		if err := m.Decode(r); err != nil {
			return
		}
		msg := &uproto.ChatMessage{
			Channel:   m.Channel,
			Emotion:   m.Emotion,
			SrcVip:    m.SrcVip,
			SrcRoleid: m.SrcRoleid,
			Msg:       m.Msg,
			Data:      m.Data,
		}
		w := gnet.NewWriter(len(m.Msg) + len(m.Data) + 24)
		msg.Encode(w)
		msgBytes := w.Bytes()
		for _, p := range m.Playerlist {
			if l.srv.ValidRole(p.UclientSid, p.Roleid) {
				l.srv.SendToSession(p.UclientSid, uproto.TypeChatMessage, msgBytes)
			}
		}

	case uproto.TypeChatSingleCast:
		var m uproto.ChatSingleCast
		if err := m.Decode(r); err != nil {
			return
		}
		if l.srv.ValidRole(m.DstUclientSid, m.DstRoleid) {
			msg := &uproto.ChatMessage{
				Channel:   m.Channel,
				Emotion:   m.Emotion,
				SrcVip:    m.SrcVip,
				SrcRoleid: m.SrcRoleid,
				Msg:       m.Msg,
				Data:      m.Data,
			}
			w := gnet.NewWriter(len(m.Msg) + len(m.Data) + 24)
			msg.Encode(w)
			l.srv.SendToSession(m.DstUclientSid, uproto.TypeChatMessage, w.Bytes())
		}

	case uproto.TypePlayerHeartBeat:
		var m uproto.PlayerHeartBeat
		if err := m.Decode(r); err != nil {
			return
		}
		if !l.srv.ValidRole(m.UclientSid, m.Roleid) {
			syncMsg := &uproto.PlayerStatusSync{
				Roleid:     m.Roleid,
				GateID:     int32(l.gateID),
				UclientSid: m.UclientSid,
				Status:     0,
			}
			_ = l.srv.ctrl.SendProto(uproto.TypePlayerStatusSync, syncMsg)
		}

	case uproto.TypeDisconnectPlayer:
		var m uproto.DisconnectPlayer
		if err := m.Decode(r); err != nil {
			return
		}
		if l.srv.ValidRole(m.UclientSid, m.Roleid) {
			l.srv.CloseSession(m.UclientSid, "DisconnectPlayer")
		}

	case uproto.TypeKeepAlive:
		return

	case uproto.TypeGetRoleBindInfoRe:
		// First two fields in GetRoleBindInfo_Re are roleid(i64) + uclient_sid(u32).
		roleID := r.I64()
		uclientSID := r.U32()
		if r.Err() == nil && l.srv.ValidRole(uclientSID, roleID) {
			l.srv.SendToSession(uclientSID, typeID, payload)
		}

	default:
		l.recordUnknown(typeID)
		log.Printf("gate[%d] unknown line->gate protocol id=%d len=%d", l.gateID, typeID, len(payload))
	}
}

func (l *LineServer) recordCount(typeID uint32) {
	l.statsMu.Lock()
	l.counts[typeID]++
	l.statsMu.Unlock()
}

func (l *LineServer) recordUnknown(typeID uint32) {
	l.statsMu.Lock()
	l.unknowns[typeID]++
	l.statsMu.Unlock()
}
