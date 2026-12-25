// Package handler implements the GNET RPC and protocol handlers for db_v2.
package handler

import (
	"fmt"
	"log"
	"sync"
	"time"

	"samnet/internal/config"
	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

type ProtoHandler func(s gnetsrv.Session, payload []byte) error
type RPCHandler func(s gnetsrv.Session, xid uint32, body []byte) ([]byte, error)

type Handler struct {
	Cfg   config.Config
	Store *store.Store
	Now   func() int32

	protoHandlers map[uint32]ProtoHandler
	rpcHandlers   map[uint32]RPCHandler

	mu          sync.RWMutex
	ctrlSess    gnetsrv.Session
	clusterID   int32
	gameID      int32
	spreadCfg   uproto.SpreadConfig
	homeTempl   uproto.HomeTemplate
	hasHomeTemp bool
	homeVipCfg  uproto.VIPConfig // DBTemplRegister VIP thresholds (home_rpc.go)
	coupleCfg   uproto.CoupleConfig
}

func New(cfg config.Config, st *store.Store) *Handler {
	h := &Handler{
		Cfg:           cfg,
		Store:         st,
		Now:           func() int32 { return int32(time.Now().Unix()) },
		protoHandlers: make(map[uint32]ProtoHandler),
		rpcHandlers:   make(map[uint32]RPCHandler),
	}
	h.registerBoot()
	h.registerAccount()
	h.registerRole()
	h.registerSocialMin()
	h.registerMail()
	h.registerSocial()
	h.registerBillingGM()
	h.registerLeague()
	h.registerWorld()
	h.registerAuctionCouple()
	h.registerCross()
	h.registerHome() // home_rpc.go (after registerBoot: replaces DBHouseInfoGet)
	return h
}

func (h *Handler) HandleProtocol(s gnetsrv.Session, ptype uint32, payload []byte) error {
	fn, ok := h.protoHandlers[ptype]
	if !ok {
		log.Printf("UNHANDLED protocol %d (%s), %d bytes", ptype, uproto.NameByID(ptype), len(payload))
		return nil
	}
	return fn(s, payload)
}

func (h *Handler) HandleRPC(s gnetsrv.Session, ptype uint32, xid uint32, arg []byte) ([]byte, error) {
	fn, ok := h.rpcHandlers[ptype]
	if !ok {
		return nil, fmt.Errorf("unhandled RPC %d (%s)", ptype, uproto.NameByID(ptype))
	}
	return fn(s, xid, arg)
}

func (h *Handler) OnDisconnect(s gnetsrv.Session) {
	h.mu.Lock()
	if h.ctrlSess == s {
		h.ctrlSess = nil
		log.Printf("ctrl disconnected (session %d)", s.ID())
	}
	h.mu.Unlock()
}

func (h *Handler) Send2Ctrl(ptype uint32, payload []byte) {
	h.mu.RLock()
	cs := h.ctrlSess
	h.mu.RUnlock()
	if cs != nil {
		_ = cs.Send(ptype, payload)
	}
}

func encodeMsg(m interface{ Encode(*gnet.Writer) }) []byte {
	w := gnet.NewWriter(64)
	m.Encode(w)
	return w.Bytes()
}

func decodeMsg(b []byte, m interface{ Decode(*gnet.Reader) error }) error {
	r := gnet.NewReader(b)
	return m.Decode(r)
}
