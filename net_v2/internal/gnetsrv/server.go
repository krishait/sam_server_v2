// Package gnetsrv implements the multi-session TCP GNET server for db_v2.
package gnetsrv

import (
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

// Session represents a connected ctrl or gs client.
type Session interface {
	ID() uint64
	Peer() string
	Send(ptype uint32, payload []byte) error
	Close()
}

// Dispatcher handles decoded GNET protocol and RPC frames.
type Dispatcher interface {
	HandleProtocol(s Session, ptype uint32, payload []byte) error
	HandleRPC(s Session, ptype uint32, xid uint32, arg []byte) (res []byte, err error)
	OnDisconnect(s Session)
}

type ProtoMetric struct {
	TypeID   uint32 `json:"type_id"`
	Name     string `json:"name"`
	Count    uint64 `json:"count"`
	Errors   uint64 `json:"errors"`
	AvgLatUS int64  `json:"avg_lat_us"`
	MaxLatUS int64  `json:"max_lat_us"`
	sumLatUS int64
}

type Server struct {
	Disp     Dispatcher
	MaxFrame uint32

	ln         net.Listener
	wg         sync.WaitGroup
	nextSessID atomic.Uint64

	mu    sync.Mutex
	conns map[*conn]struct{}

	statMu   sync.Mutex
	metrics  map[uint32]*ProtoMetric
	unknowns map[uint32]uint64
}

type conn struct {
	id   uint64
	c    net.Conn
	peer string
	wmu  sync.Mutex
	once sync.Once
}

func (c *conn) ID() uint64   { return c.id }
func (c *conn) Peer() string { return c.peer }

func (c *conn) Send(ptype uint32, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.c.SetWriteDeadline(time.Now().Add(15 * time.Second))
	_, err := c.c.Write(gnet.Frame(ptype, payload))
	return err
}

func (c *conn) Close() { c.once.Do(func() { _ = c.c.Close() }) }

func (s *Server) Listen(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.ln = ln
	s.conns = make(map[*conn]struct{})
	s.metrics = make(map[uint32]*ProtoMetric)
	s.unknowns = make(map[uint32]uint64)
	if s.MaxFrame == 0 {
		s.MaxFrame = 16 << 20
	}
	log.Printf("GNET DBServer listening on %s", addr)
	go s.accept()
	return nil
}

func (s *Server) accept() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Printf("gnet accept: %v", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if tc, ok := c.(*net.TCPConn); ok {
			_ = tc.SetKeepAlive(true)
			_ = tc.SetKeepAlivePeriod(60 * time.Second)
			_ = tc.SetNoDelay(true)
		}
		cc := &conn{
			id:   s.nextSessID.Add(1),
			c:    c,
			peer: c.RemoteAddr().String(),
		}
		s.mu.Lock()
		s.conns[cc] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go s.serve(cc)
	}
}

func (s *Server) Close() {
	if s.ln != nil {
		_ = s.ln.Close()
	}
	s.mu.Lock()
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Server) serve(c *conn) {
	defer s.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("gnet session %d (%s) panic: %v", c.id, c.peer, r)
		}
		if s.Disp != nil {
			s.Disp.OnDisconnect(c)
		}
		c.Close()
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
		log.Printf("gnet session %d (%s) disconnected", c.id, c.peer)
	}()

	log.Printf("gnet session %d connected from %s", c.id, c.peer)
	buf := make([]byte, 0, 64<<10)
	tmp := make([]byte, 32<<10)
	for {
		n, err := c.c.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				ptype, payload, used, ok, perr := gnet.PeekFrame(buf, s.MaxFrame)
				if perr != nil {
					log.Printf("gnet session %d (%s) bad frame: %v", c.id, c.peer, perr)
					return
				}
				if !ok {
					break
				}
				// Copy payload so buf slice reuse is safe if dispatched async
				cp := make([]byte, len(payload))
				copy(cp, payload)
				s.dispatchFrame(c, ptype, cp)
				buf = buf[used:]
			}
			if len(buf) == 0 && cap(buf) > 1<<20 {
				buf = make([]byte, 0, 64<<10)
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				log.Printf("gnet session %d (%s) read err: %v", c.id, c.peer, err)
			}
			return
		}
	}
}

func (s *Server) dispatchFrame(c *conn, ptype uint32, payload []byte) {
	t0 := time.Now()
	var herr error
	if uproto.IsRPC(ptype) {
		xid, isReq, body, xerr := gnet.DecodeRPCXID(payload)
		if xerr != nil {
			herr = xerr
		} else if !isReq {
			if rh, ok := s.Disp.(RPCResponseHandler); ok { // rpc_response.go
				rh.HandleRPCResponse(c, ptype, xid, body)
			}
			return
		} else {
			res, err := s.Disp.HandleRPC(c, ptype, xid, body)
			if err != nil {
				herr = err
			} else if res != nil {
				if serr := c.Send(ptype, gnet.RPCPayload(xid, res)); serr != nil {
					log.Printf("gnet session %d send rpc %d failed: %v", c.id, ptype, serr)
				}
			}
		}
	} else {
		herr = s.Disp.HandleProtocol(c, ptype, payload)
	}
	lat := time.Since(t0).Microseconds()
	s.recordMetric(ptype, lat, herr != nil)
	if herr != nil {
		log.Printf("gnet session %d ptype=%d (%s) err: %v", c.id, ptype, uproto.NameByID(ptype), herr)
	}
}

func (s *Server) recordMetric(ptype uint32, latUS int64, isErr bool) {
	s.statMu.Lock()
	defer s.statMu.Unlock()
	nm := uproto.NameByID(ptype)
	if nm == "" {
		nm = "UNKNOWN"
		s.unknowns[ptype]++
	}
	m, ok := s.metrics[ptype]
	if !ok {
		m = &ProtoMetric{TypeID: ptype, Name: nm}
		s.metrics[ptype] = m
	}
	m.Count++
	if isErr {
		m.Errors++
	}
	m.sumLatUS += latUS
	if latUS > m.MaxLatUS {
		m.MaxLatUS = latUS
	}
	m.AvgLatUS = m.sumLatUS / int64(m.Count)
}

func (s *Server) Stats() map[string]any {
	s.mu.Lock()
	active := len(s.conns)
	s.mu.Unlock()

	s.statMu.Lock()
	list := make([]ProtoMetric, 0, len(s.metrics))
	for _, m := range s.metrics {
		list = append(list, *m)
	}
	unk := make(map[uint32]uint64, len(s.unknowns))
	for k, v := range s.unknowns {
		unk[k] = v
	}
	s.statMu.Unlock()

	sort.Slice(list, func(i, j int) bool { return list[i].Count > list[j].Count })
	return map[string]any{
		"active_sessions": active,
		"total_sessions":  s.nextSessID.Load(),
		"protocols":       list,
		"unknown_ids":     unk,
	}
}
