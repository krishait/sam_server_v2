package gogs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// link.go (2026-12-06, net_v2 section 4): one outgoing GNET connection of the
// Go gs (to ctrl LineHub, gate LineServer or db), with reconnect and RPC.
// The original gs is a client of all three: it dials them, not the other way.

type encoder interface{ Encode(*gnet.Writer) }

var errLinkDown = errors.New("gogs: link not connected")

const maxFrame = 16 << 20

type rpcWait struct {
	ch chan []byte
}

type link struct {
	name string
	addr string

	onConnect func(*link)
	onFrame   func(l *link, typeID uint32, payload []byte)

	mu      sync.Mutex
	conn    net.Conn
	wmu     sync.Mutex
	up      atomic.Bool
	xid     atomic.Uint32
	pmu     sync.Mutex
	pending map[uint32]*rpcWait

	stop chan struct{}
	wg   sync.WaitGroup
}

func newLink(name, addr string, onConnect func(*link), onFrame func(*link, uint32, []byte)) *link {
	return &link{name: name, addr: addr, onConnect: onConnect, onFrame: onFrame,
		pending: map[uint32]*rpcWait{}, stop: make(chan struct{})}
}

func (l *link) start() {
	l.wg.Add(1)
	go l.loop()
}

func (l *link) close() {
	select {
	case <-l.stop:
		return
	default:
	}
	close(l.stop)
	l.mu.Lock()
	if l.conn != nil {
		_ = l.conn.Close()
	}
	l.mu.Unlock()
	l.wg.Wait()
}

func (l *link) connected() bool { return l.up.Load() }

func (l *link) loop() {
	defer l.wg.Done()
	for {
		select {
		case <-l.stop:
			return
		default:
		}
		conn, err := net.DialTimeout("tcp", l.addr, 3*time.Second)
		if err != nil {
			if !l.wait(3 * time.Second) {
				return
			}
			continue
		}
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		l.mu.Lock()
		l.conn = conn
		l.mu.Unlock()
		l.up.Store(true)
		log.Printf("gogs[%s] connected to %s", l.name, l.addr)
		if l.onConnect != nil {
			go l.onConnect(l)
		}
		l.read(conn)
		l.up.Store(false)
		l.mu.Lock()
		l.conn = nil
		l.mu.Unlock()
		l.failPending()
		log.Printf("gogs[%s] disconnected from %s", l.name, l.addr)
		if !l.wait(3 * time.Second) {
			return
		}
	}
}

func (l *link) wait(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-l.stop:
		return false
	case <-t.C:
		return true
	}
}

func (l *link) read(conn net.Conn) {
	defer conn.Close()
	var buf []byte
	tmp := make([]byte, 64*1024)
	for {
		n, err := conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				typeID, payload, used, ok, ferr := gnet.PeekFrame(buf, maxFrame)
				if ferr != nil {
					log.Printf("gogs[%s] frame error: %v", l.name, ferr)
					return
				}
				if !ok {
					break
				}
				p := append([]byte(nil), payload...)
				buf = buf[used:]
				l.dispatch(typeID, p)
			}
		}
		if err != nil {
			return
		}
	}
}

func (l *link) dispatch(typeID uint32, payload []byte) {
	if uproto.IsRPC(typeID) && len(payload) >= 4 {
		raw := binary.BigEndian.Uint32(payload)
		if raw&gnet.RPCRequestBit == 0 {
			l.pmu.Lock()
			w := l.pending[raw]
			delete(l.pending, raw)
			l.pmu.Unlock()
			if w != nil {
				w.ch <- payload[4:]
			}
			return
		}
	}
	if l.onFrame != nil {
		l.onFrame(l, typeID, payload)
	}
}

func (l *link) failPending() {
	l.pmu.Lock()
	p := l.pending
	l.pending = map[uint32]*rpcWait{}
	l.pmu.Unlock()
	for _, w := range p {
		close(w.ch)
	}
}

func (l *link) sendFrame(typeID uint32, payload []byte) error {
	l.mu.Lock()
	c := l.conn
	l.mu.Unlock()
	if c == nil {
		return errLinkDown
	}
	fr := gnet.Frame(typeID, payload)
	l.wmu.Lock()
	defer l.wmu.Unlock()
	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := c.Write(fr)
	return err
}

func (l *link) send(typeID uint32, m encoder) error {
	w := gnet.NewWriter(64)
	m.Encode(w)
	return l.sendFrame(typeID, w.Bytes())
}

// call sends an RPC and waits for its result body.
func (l *link) call(typeID uint32, arg encoder, timeout time.Duration) ([]byte, error) {
	xid := l.xid.Add(1) & 0x7fffffff
	w := &rpcWait{ch: make(chan []byte, 1)}
	l.pmu.Lock()
	l.pending[xid] = w
	l.pmu.Unlock()
	body := gnet.NewWriter(64)
	arg.Encode(body)
	if err := l.sendFrame(typeID, gnet.RPCPayload(xid|gnet.RPCRequestBit, body.Bytes())); err != nil {
		l.pmu.Lock()
		delete(l.pending, xid)
		l.pmu.Unlock()
		return nil, err
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case res, ok := <-w.ch:
		if !ok {
			return nil, errLinkDown
		}
		return res, nil
	case <-t.C:
		l.pmu.Lock()
		delete(l.pending, xid)
		l.pmu.Unlock()
		return nil, fmt.Errorf("gogs[%s] rpc %d timeout", l.name, typeID)
	}
}
