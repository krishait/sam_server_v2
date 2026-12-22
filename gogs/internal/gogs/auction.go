package gogs

// auction.go: the auction house on this line (gs DWARF + disassembly).
//
//   - Looking through the auction, the own stall and taking a lot off go from
//     the client over the gate to ctrl. What changes the bag goes through the
//     line: C2S auction_op (60) {u32 protocol id, u32 length (<= 0x1000), the
//     protocol} (PlayerImpl::AuctionOp -> UENET::ForwardAuctionSysOP):
//     AuctionOpen 1000, AuctionBid 1006, AuctionReOpen 1031,
//     GetAuctionMailAttach 1034 and UnlockAuctionBar 1044. The role in it must
//     be the player's own; anything wrong is error_message 3.
//   - gs takes little from the client: it writes a new protocol for ctrl
//     (GAuctionOpen 1027, GAuctionBid 1028, GAuctionReOpen 1032,
//     GGetAuctionMailAttach 1036, GUnlockAuctionBar 1045) with VitalRoleData.
//     The DB does the deal with that bag and answers VDataEndSync, see mail.go;
//     the client's own answer (*_Re) comes from ctrl.
//   - A lot stands for 3 days. The price per piece lies between
//     auction_price_min and auction_price_max of the item (0 and 0: not for
//     sale). The fee is SPECIAL_ID_CONFIG auction_deposit_fee by quality, per
//     piece, in money, and is not given back.
//   - The seller gets bind cash less the tax (VIP_CONFIG auction_tax, ctrl) by
//     mail, the buyer pays cash and gets the item by mail, bound.
//   - gs does not look at bound items and items about to expire: the DB refuses
//     them (0x141, 0x142), and the client shows why.
//   - Unlike gs the player is not locked for the answer. The item and the fee
//     leave the bag with the request (syncHold); while cash is being paid
//     nothing else can spend it.
//
// The same five protocols can come to gs through an NPC service
// (auction_service_executor); this client never uses it.

import (
	"fmt"
	"math"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

const (
	auctionMaxOp      = 0x1000
	auctionTime       = 3 * 24 * 3600 // the time a lot stands; ctrl adds it to now
	auctionDefaultFee = 10            // get_auctionopen_fee without a config
)

func (s *Server) handleAuctionCmd(p *Player, name string, data []byte) bool {
	if name != "auction_op" {
		return false
	}
	if len(data) < 10 || le32(data, 6) > auctionMaxOp || int(le32(data, 6)) != len(data)-10 {
		s.invError(p)
	} else if s.auctionOp(p, le32(data, 2), data[10:]) {
		s.count("auction.op")
	} else {
		s.count("auction.op_refused")
		s.invError(p)
	}
	return true
}

// auctionOp is UENET::ForwardAuctionSysOP; false: error 3.
func (s *Server) auctionOp(p *Player, typ uint32, body []byte) bool {
	parse := func(m protoMsg) bool { return m.Decode(gnet.NewReader(body)) == nil }
	role, sid := p.RoleID, p.UclientSid
	switch typ {
	case uproto.TypeAuctionOpen:
		var m uproto.AuctionOpen
		return parse(&m) && m.Roleid == role && s.auctionOpen(p, &m.Info)
	case uproto.TypeAuctionBid:
		var m uproto.AuctionBid
		return parse(&m) && m.Roleid == role && s.syncStart(p, "an auction bid", &syncHold{cash: true}, func(v uproto.VitalRoleData) error {
			return s.ctrl.send(uproto.TypeGAuctionBid, &uproto.GAuctionBid{Roleid: role, UclientSid: sid, AuctionId: m.AuctionId, Vdata: v})
		})
	case uproto.TypeAuctionReOpen:
		var m uproto.AuctionReOpen
		return parse(&m) && m.Roleid == role && s.auctionReOpen(p, &m)
	case uproto.TypeGetAuctionMailAttach:
		var m uproto.GetAuctionMailAttach
		return parse(&m) && m.Roleid == role && s.syncStart(p, "an auction mail", nil, func(v uproto.VitalRoleData) error {
			return s.ctrl.send(uproto.TypeGGetAuctionMailAttach, &uproto.GGetAuctionMailAttach{Roleid: role, UclientSid: sid, MailId: m.MailId, Vdata: v})
		})
	case uproto.TypeUnlockAuctionBar:
		var m uproto.UnlockAuctionBar
		return parse(&m) && m.Roleid == role && s.syncStart(p, "auction places", &syncHold{cash: true}, func(v uproto.VitalRoleData) error {
			return s.ctrl.send(uproto.TypeGUnlockAuctionBar, &uproto.GUnlockAuctionBar{Roleid: role, UclientSid: sid, Bars: m.Bars, Vdata: v})
		})
	}
	return false
}

// auctionOpen is Handle_AuctionOpen.
func (s *Server) auctionOpen(p *Player, in *uproto.AuctionInfo) bool {
	fee, ok := s.auctionCost(int32(in.ItemId), in.Count, in.Price)
	if !ok || in.ItemLocation < invNormal || in.ItemLocation > invServant || in.ItemPos > 0xffff {
		return false
	}
	hold := &syncHold{loc: uint8(in.ItemLocation), idx: int(in.ItemPos), tid: int32(in.ItemId), n: int64(in.Count), money: int64(fee)}
	return s.syncStart(p, "an auction lot", hold, func(v uproto.VitalRoleData) error {
		return s.ctrl.send(uproto.TypeGAuctionOpen, &uproto.GAuctionOpen{Roleid: p.RoleID, UclientSid: p.UclientSid, Vdata: v,
			Info: uproto.AuctionInfo{Roleid: p.RoleID, ItemId: in.ItemId, ItemLocation: in.ItemLocation, ItemPos: in.ItemPos,
				EndTime: auctionTime, Price: in.Price, Count: in.Count, Cost: fee}}) // ctrl puts the seller's name in
	})
}

// auctionReOpen is Handle_AuctionReOpen: a lot nobody bought goes up again
// from its mail. gs does not look at the price here.
func (s *Server) auctionReOpen(p *Player, in *uproto.AuctionReOpen) bool {
	fee, ok := s.auctionCost(int32(in.ItemId), in.ItemCount, in.Price)
	return ok && s.syncStart(p, "an auction lot again", &syncHold{money: int64(fee)}, func(v uproto.VitalRoleData) error {
		return s.ctrl.send(uproto.TypeGAuctionReOpen, &uproto.GAuctionReOpen{Roleid: p.RoleID, UclientSid: p.UclientSid,
			MailId: in.MailId, ItemId: in.ItemId, ItemCount: in.ItemCount, Price: in.Price, EndTime: auctionTime, Cost: fee, Vdata: v})
	})
}

// auctionCost checks the price of a piece (get_auction_price_min_max) and
// gives the fee of the lot (get_auctionopen_fee x count).
func (s *Server) auctionCost(tid int32, count, price uint32) (uint32, bool) {
	t := s.tmpl(tid)
	if t == nil || count == 0 || count > math.MaxInt32 || price == 0 || price < t.aucLo || price > t.aucHi {
		return 0, false
	}
	fee := uint64(auctionDefaultFee)
	if el := s.elements(); el != nil {
		_ = el.Each(el.Schema.DataType("SPECIAL_ID_CONFIG"), func(r *gamedata.Record) bool {
			if t.qual >= 0 && t.qual <= 7 {
				if v := recInt(r, fmt.Sprintf("auction_deposit_fee[%d]", t.qual)); v >= 0 {
					fee = uint64(v)
				}
			}
			return false
		})
	}
	fee *= uint64(count)
	return uint32(fee), fee <= moneyCapacity
}
