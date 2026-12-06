package logd

import (
	"errors"
	"io"
	"net"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"samsdk/internal/gnet"
	"samsdk/internal/logx"
)

const (
	TypeStatInfo  = 41
	TypeRemoteLog = 42
)

type Client struct {
	Peer     string `json:"peer"`
	Host     string `json:"host"`
	Service  string `json:"service"`
	Since    int64  `json:"since"`
	Records  int64  `json:"records"`
	LastSeen int64  `json:"last_seen"`
}

type Server struct {
	W        *Writer
	MaxFrame uint32
	ln       net.Listener
	mu       sync.Mutex
	clients  map[net.Conn]*clientState
	wg       sync.WaitGroup
}

type clientState struct {
	Client
	records atomic.Int64
	last    atomic.Int64
	mu      sync.Mutex
}

func (s *Server) Listen(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.ln = ln
	s.clients = map[net.Conn]*clientState{}
	logx.Info("log server listening on %s", addr)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				logx.Error("accept: %v", err)
				time.Sleep(time.Second)
				continue
			}
			st := &clientState{Client: Client{Peer: c.RemoteAddr().String(), Since: time.Now().Unix()}}
			s.mu.Lock()
			s.clients[c] = st
			s.mu.Unlock()
			s.wg.Add(1)
			go s.serve(c, st)
		}
	}()
	return nil
}

func (s *Server) Close() {
	if s.ln != nil {
		s.ln.Close()
	}
	s.mu.Lock()
	for c := range s.clients {
		c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Server) Clients() []Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Client, 0, len(s.clients))
	for _, st := range s.clients {
		st.mu.Lock()
		c := st.Client
		st.mu.Unlock()
		c.Records, c.LastSeen = st.records.Load(), st.last.Load()
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Service+out[i].Peer < out[j].Service+out[j].Peer })
	return out
}

func (s *Server) serve(c net.Conn, st *clientState) {
	defer s.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			logx.Error("session %s panic: %v", st.Peer, r)
		}
		c.Close()
		s.mu.Lock()
		delete(s.clients, c)
		s.mu.Unlock()
		logx.Info("client gone: %s %s (%d records)", st.Peer, st.Service, st.records.Load())
	}()
	buf := make([]byte, 0, 256<<10)
	tmp := make([]byte, 128<<10)
	for {
		n, err := c.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				pt, p, used, ok, perr := gnet.PeekFrame(buf, s.MaxFrame)
				if perr != nil {
					logx.Error("%s: bad frame (%v), closing", st.Peer, perr)
					return
				}
				if !ok {
					break
				}
				s.handle(st, pt, p)
				buf = buf[used:]
			}
			if len(buf) == 0 && cap(buf) > 4<<20 {
				buf = make([]byte, 0, 256<<10)
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				logx.Warn("%s: %v", st.Peer, err)
			}
			return
		}
	}
}

func (s *Server) handle(st *clientState, pt uint32, p []byte) {
	switch pt {
	case TypeRemoteLog, TypeStatInfo:
		r := gnet.NewReader(p)
		prio := r.I32()
		msg := r.Octets()
		host := r.Octets()
		svc := r.Octets()
		if r.Err() != nil {
			logx.Warn("%s: bad log record type %d: %v", st.Peer, pt, r.Err())
			return
		}
		st.records.Add(1)
		st.last.Store(time.Now().Unix())
		if st.Service == "" {
			st.mu.Lock()
			st.Host, st.Service = string(host), string(svc)
			st.mu.Unlock()
			logx.Info("client %s is %s on %s", st.Peer, svc, host)
		}
		s.W.Write(prio, string(msg), string(host), string(svc))
	default:
		logx.Debug("%s: protocol type %d ignored", st.Peer, pt)
	}
}
