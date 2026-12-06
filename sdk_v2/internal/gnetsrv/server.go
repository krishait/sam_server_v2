// Package gnetsrv is the TCP listener ctrl connects to ([BillingClient] in gamesys.conf, port 10001).
package gnetsrv

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"samsdk/internal/core"
	"samsdk/internal/gnet"
	"samsdk/internal/logx"
)

type Server struct {
	B        *core.Billing
	MaxFrame uint32
	ln       net.Listener
	wg       sync.WaitGroup
	mu       sync.Mutex
	conns    map[*conn]struct{}
}

type conn struct {
	c    net.Conn
	peer string
	wmu  sync.Mutex
	once sync.Once
}

func (c *conn) Send(ptype uint32, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.c.SetWriteDeadline(time.Now().Add(15 * time.Second))
	_, err := c.c.Write(gnet.Frame(ptype, payload))
	return err
}

func (c *conn) Close()       { c.once.Do(func() { c.c.Close() }) }
func (c *conn) Peer() string { return c.peer }

func (s *Server) Listen(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.ln = ln
	s.conns = map[*conn]struct{}{}
	logx.Info("GNET listening on %s (ctrl BillingClient)", addr)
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
			logx.Error("gnet accept: %v", err)
			time.Sleep(time.Second)
			continue
		}
		if tc, ok := c.(*net.TCPConn); ok {
			_ = tc.SetKeepAlive(true)
			_ = tc.SetKeepAlivePeriod(60 * time.Second)
			_ = tc.SetNoDelay(true)
		}
		cc := &conn{c: c, peer: c.RemoteAddr().String()}
		s.mu.Lock()
		s.conns[cc] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go s.serve(cc)
	}
}

func (s *Server) Close() {
	if s.ln != nil {
		s.ln.Close()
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
			logx.Error("gnet session %s panic: %v", c.peer, r)
		}
		s.B.Detach(c)
		c.Close()
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
	}()
	logx.Info("gnet connection from %s", c.peer)
	buf := make([]byte, 0, 64<<10)
	tmp := make([]byte, 32<<10)
	for {
		n, err := c.c.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				ptype, payload, used, ok, perr := gnet.PeekFrame(buf, s.MaxFrame)
				if perr != nil {
					logx.Error("gnet %s: bad frame: %v (closing)", c.peer, perr)
					return
				}
				if !ok {
					break
				}
				s.handle(c, ptype, payload)
				buf = buf[used:]
			}
			if len(buf) == 0 && cap(buf) > 1<<20 {
				buf = make([]byte, 0, 64<<10)
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				logx.Warn("gnet %s: %v", c.peer, err)
			}
			return
		}
	}
}

func (s *Server) handle(c *conn, ptype uint32, p []byte) {
	logx.Debug("gnet %s <- type %d (%d bytes)", c.peer, ptype, len(p))
	switch ptype {
	case gnet.TypeAnnounceBillClusterid:
		a, err := gnet.DecodeAnnounce(p)
		if err != nil {
			logx.Error("AnnounceBillClusterid from %s: %v", c.peer, err)
			return
		}
		if err := s.B.Attach(a, c); err != nil {
			logx.Error("refusing %s: %v", c.peer, err)
			c.Close()
		}
	case gnet.TypeAddCashRe:
		re, err := gnet.DecodeAddCashRe(p)
		if err != nil {
			logx.Error("AddCash_Re from %s: %v", c.peer, err)
			return
		}
		s.B.OnAddCashRe(c, re)
	case gnet.TypeUseGiftCard:
		req, err := gnet.DecodeUseGiftCard(p)
		if err != nil {
			logx.Error("UseGiftCard from %s: %v", c.peer, err)
			return
		}
		re := s.B.OnUseGiftCard(c, req)
		if err := c.Send(gnet.TypeUseGiftCardRe, re.Encode()); err != nil {
			logx.Warn("UseGiftCard_Re to %s: %v", c.peer, err)
		}
	case gnet.TypeBillingCharge:
		xid, req, err := gnet.DecodeBillingChargeReq(p)
		if err != nil {
			logx.Error("BillingCharge from %s: %v", c.peer, err)
			return
		}
		if xid&gnet.RPCRequestBit == 0 {
			return // a response: we never send this rpc
		}
		ret := s.B.OnBillingCharge(c, req)
		_ = c.Send(gnet.TypeBillingCharge, gnet.EncodeRPCRetcode(xid, ret))
	case gnet.TypeBilling2GameDB, gnet.TypeBilling2Ctrl:
		// responses to rpcs the old billing could send; this service never sends them
	case gnet.TypeBillingAdmin, gnet.TypeLineShopOrderID:
		logx.Warn("unsupported rpc type %d from %s ignored (%d bytes)", ptype, c.peer, len(p))
	default:
		logx.Warn("unknown protocol type %d from %s ignored (%d bytes)", ptype, c.peer, len(p))
	}
}
