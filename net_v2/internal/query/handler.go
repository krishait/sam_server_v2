package query

import (
	"log"

	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/uproto"
)

type Handler struct {
	Eng *Engine
}

func NewHandler(eng *Engine) *Handler {
	return &Handler{Eng: eng}
}

func encodeMsg(m interface{ Encode(*gnet.Writer) }) []byte {
	w := gnet.NewWriter(64)
	m.Encode(w)
	return w.Bytes()
}

func decodeMsg(b []byte, m interface{ Decode(*gnet.Reader) error }) error {
	return m.Decode(gnet.NewReader(b))
}

func (h *Handler) HandleProtocol(s gnetsrv.Session, ptype uint32, payload []byte) error {
	switch ptype {
	case uproto.TypeQueryAuctionOpen:
		var p uproto.QueryAuctionOpen
		if err := decodeMsg(payload, &p); err != nil {
			return err
		}
		h.Eng.AddAuction(p.AuctionDetail)
		return nil

	case uproto.TypeQueryAuctionClose:
		var p uproto.QueryAuctionClose
		if err := decodeMsg(payload, &p); err != nil {
			return err
		}
		h.Eng.RmvAuction(p.AuctionDetail)
		return nil

	case uproto.TypeQueryAuctionListRe:
		var p uproto.QueryAuctionListRe
		if err := decodeMsg(payload, &p); err != nil {
			return err
		}
		finished := len(p.AuctionList) == 0 || p.NextAuctionId == 0 || p.NextAuctionId == ^uint32(0)
		h.Eng.InitAuctionObjs(p.AuctionList, finished)
		return nil

	case uproto.TypeQueryAuctionClearRoleLimit:
		var p uproto.QueryAuctionClearRoleLimit
		if err := decodeMsg(payload, &p); err != nil {
			return err
		}
		h.Eng.ClearAccLimit()
		return nil

	case uproto.TypeQueryAuctionRoleLimitList:
		var p uproto.QueryAuctionRoleLimitList
		if err := decodeMsg(payload, &p); err != nil {
			return err
		}
		h.Eng.UpdateRoleLimits(p.RoleList, p.OpType)
		return nil

	case uproto.TypeQueryAuctionListWithFilters:
		var p uproto.QueryAuctionListWithFilters
		if err := decodeMsg(payload, &p); err != nil {
			return err
		}
		if (p.FilterMask & 0x80) != 0 {
			ids, total := h.Eng.QuerySellers(&p)
			res := uproto.AuctionRoleListRe{
				Roleid:     p.Roleid,
				UclientSid: p.UclientSid,
				Begin:      int32(p.Begin),
				Total:      int32(total),
				Ids:        ids,
			}
			return s.Send(uproto.TypeAuctionRoleListRe, encodeMsg(&res))
		}
		ids, _, total := h.Eng.QueryAuctions(&p)
		res := uproto.AuctionListRe{
			Roleid:     p.Roleid,
			UclientSid: p.UclientSid,
			Begin:      int32(p.Begin),
			Total:      int32(total),
			Ids:        ids,
		}
		return s.Send(uproto.TypeAuctionListRe, encodeMsg(&res))

	case uproto.TypeAuctionListWithFilters:
		var p uproto.AuctionListWithFilters
		if err := decodeMsg(payload, &p); err != nil {
			return err
		}
		q := uproto.QueryAuctionListWithFilters{
			Roleid:           p.Roleid,
			UclientSid:       p.UclientSid,
			Begin:            p.Begin,
			FilterMask:       p.FilterMask,
			FilterNamesubstr: p.FilterNamesubstr,
			FilterInfo:       p.FilterInfo,
			SortType:         p.SortType,
			SortPriority:     p.SortPriority,
		}
		_, details, total := h.Eng.QueryAuctions(&q)
		res := uproto.AuctionListWithFiltersRe{
			Retcode:        0,
			Roleid:         p.Roleid,
			UclientSid:     p.UclientSid,
			Begin:          p.Begin,
			Total:          uint32(total),
			AuctionDetails: details,
		}
		return s.Send(uproto.TypeAuctionListWithFiltersRe, encodeMsg(&res))

	case uproto.TypeGMShutDownServer:
		var p uproto.GMShutDownServer
		if err := decodeMsg(payload, &p); err == nil {
			log.Printf("query: GMShutDownServer left_time=%d", p.LeftTime)
		}
		return nil

	default:
		log.Printf("query: UNHANDLED protocol %d (%s), %d bytes", ptype, uproto.NameByID(ptype), len(payload))
		return nil
	}
}

func (h *Handler) HandleRPC(_ gnetsrv.Session, ptype uint32, _ uint32, _ []byte) ([]byte, error) {
	log.Printf("query: unexpected RPC %d (%s)", ptype, uproto.NameByID(ptype))
	return nil, nil
}

func (h *Handler) OnDisconnect(s gnetsrv.Session) {
	log.Printf("query: session %d (%s) disconnected", s.ID(), s.Peer())
}
