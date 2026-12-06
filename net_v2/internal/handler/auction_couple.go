package handler

import (
	"encoding/binary"
	"sync/atomic"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

var nextAuctionID atomic.Uint32

func (h *Handler) registerAuctionCouple() {
	h.rpcHandlers[uproto.TypeDBAuctionOpen] = h.onDBAuctionOpen
	h.rpcHandlers[uproto.TypeDBAuctionBid] = h.onDBAuctionBid
	h.rpcHandlers[uproto.TypeDBAuctionClose] = h.onDBAuctionClose
	h.rpcHandlers[uproto.TypeDBAuctionTimeout] = h.onDBAuctionTimeout
	h.rpcHandlers[uproto.TypeDBGetAuctionMail] = h.onDBGetAuctionMail
	h.rpcHandlers[uproto.TypeDBPutCouples] = h.onDBPutCouples
	h.rpcHandlers[uproto.TypeDBGetCoupleData] = h.onDBGetCoupleData
	h.rpcHandlers[uproto.TypeDBSelectWedding] = h.onDBSelectWedding
	h.rpcHandlers[uproto.TypeDBWeddingInvitation] = h.onDBWeddingInvitation
}

func allocAuctionID(tx *store.Tx) uint32 {
	var maxID uint32
	_ = tx.Walk("auction", func(k, _ []byte) error {
		if len(k) == 4 {
			id := binary.BigEndian.Uint32(k)
			if id > maxID {
				maxID = id
			}
		}
		return nil
	})
	cand := nextAuctionID.Add(1)
	if cand <= maxID {
		cand = maxID + 1
		nextAuctionID.Store(cand)
	}
	if cand == 0 {
		cand = 1
		nextAuctionID.Store(1)
	}
	return cand
}

func (h *Handler) onDBAuctionOpen(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAuctionOpenReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAuctionOpenRes{Retcode: uint32(uproto.ErrDBUnknown), Vdata: req.Vdata}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		aid := req.AuctionInfo.AuctionId
		if aid == 0 {
			aid = allocAuctionID(tx)
		}
		info := req.AuctionInfo
		info.AuctionId = aid
		if info.Roleid == 0 {
			info.Roleid = req.Roleid
		}
		var item uproto.RoleItem
		for _, it := range req.Vdata.Bag.NormalBackpack {
			if it.Location == info.ItemLocation && uint32(it.Pos) == info.ItemPos && uint32(it.Id) == info.ItemId {
				item = it
				break
			}
		}
		if item.Id == 0 {
			for _, it := range req.Vdata.Bag.EquipBackpack {
				if it.Location == info.ItemLocation && uint32(it.Pos) == info.ItemPos && uint32(it.Id) == info.ItemId {
					item = it
					break
				}
			}
		}
		detail := uproto.AuctionDetail{Info: info, Item: item}
		if err := tx.Put("auction", uproto.KeyI32(int32(aid)), encodeMsg(&detail)); err != nil {
			return err
		}
		_ = applyVitalRoleData(tx, req.Roleid, &req.Vdata)
		res.Retcode = uint32(uproto.ErrSuccess)
		res.AuctionDetail = detail
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBAuctionBid(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAuctionBidReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAuctionBidRes{Retcode: uint32(uproto.ErrDBNotFound), BuyerVdata: req.Vdata}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		aKey := uproto.KeyI32(int32(req.AuctionId))
		raw, ok, _ := tx.Get("auction", aKey)
		if !ok {
			return nil
		}
		var detail uproto.AuctionDetail
		if decodeMsg(raw, &detail) != nil {
			res.Retcode = uint32(uproto.ErrDBDecode)
			return nil
		}
		sellerID := detail.Info.Roleid
		price := int32(detail.Info.Price)
		tax := int32(float32(price) * detail.Info.AuctionTax)
		if tax < 0 {
			tax = 0
		}
		sellerCash := price - tax
		if sellerCash < 0 {
			sellerCash = 0
		}

		// Deliver purchased item to buyer mailbox & sale proceeds to seller mailbox
		deliverTo := func(rid int64, title string, items []uproto.RoleItem, cash int64) uproto.MailHeader {
			k := uproto.KeyI64(rid)
			var mb uproto.MailBox
			if mRaw, ok, _ := tx.Get("mailbox", k); ok {
				_ = decodeMsg(mRaw, &mb)
			}
			mid := nextFreeSysMailID(&mb)
			m := uproto.Mail{
				Header: uproto.MailHeader{
					Id:         mid,
					SenderType: 2,
					Receiver:   int64(now) + 30*86400,
					Title:      uproto.EncodeUTF16LE(title),
					SendTime:   now,
					Attribute:  0x03,
				},
				AttachObjs: items,
				AttachCash: cash,
			}
			mb.SysMails = append(mb.SysMails, m)
			mb.Timestamp = int64(now)
			_ = tx.Put("mailbox", k, encodeMsg(&mb))
			return m.Header
		}

		var items []uproto.RoleItem
		if detail.Item.Id != 0 {
			items = []uproto.RoleItem{detail.Item}
		}
		res.BuyerMailHeader = deliverTo(req.Roleid, "Auction Purchase", items, 0)
		res.SellerMailHeader = deliverTo(sellerID, "Auction Sold", nil, int64(sellerCash))
		_ = tx.Delete("auction", aKey)
		_ = applyVitalRoleData(tx, req.Roleid, &req.Vdata)

		res.Retcode = uint32(uproto.ErrSuccess)
		res.SellerId = sellerID
		res.TotalCash = price
		res.Tax = tax
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBAuctionClose(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAuctionCloseReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAuctionCloseRes{Retcode: uint32(uproto.ErrDBNotFound)}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		aKey := uproto.KeyI32(int32(req.AuctionId))
		raw, ok, _ := tx.Get("auction", aKey)
		if !ok {
			return nil
		}
		var detail uproto.AuctionDetail
		if decodeMsg(raw, &detail) != nil {
			res.Retcode = uint32(uproto.ErrDBDecode)
			return nil
		}
		if req.Roleid > 0 && detail.Info.Roleid != req.Roleid {
			res.Retcode = uint32(uproto.ErrInvalidRole)
			return nil
		}
		if detail.Item.Id != 0 && detail.Info.Roleid > 0 {
			k := uproto.KeyI64(detail.Info.Roleid)
			var mb uproto.MailBox
			if mRaw, ok, _ := tx.Get("mailbox", k); ok {
				_ = decodeMsg(mRaw, &mb)
			}
			mid := nextFreeSysMailID(&mb)
			m := uproto.Mail{
				Header: uproto.MailHeader{
					Id:         mid,
					SenderType: 2,
					Receiver:   int64(now) + 30*86400,
					Title:      uproto.EncodeUTF16LE("Auction Cancelled"),
					SendTime:   now,
					Attribute:  0x03,
				},
				AttachObjs: []uproto.RoleItem{detail.Item},
			}
			mb.SysMails = append(mb.SysMails, m)
			_ = tx.Put("mailbox", k, encodeMsg(&mb))
			res.InformSeller = m.Header
		}
		_ = tx.Delete("auction", aKey)
		res.Retcode = uint32(uproto.ErrSuccess)
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBAuctionTimeout(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAuctionTimeoutReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAuctionTimeoutRes{Retcode: uint32(uproto.ErrDBNotFound), AuctionId: req.AuctionId}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		aKey := uproto.KeyI32(int32(req.AuctionId))
		raw, ok, _ := tx.Get("auction", aKey)
		if !ok {
			return nil
		}
		var detail uproto.AuctionDetail
		if decodeMsg(raw, &detail) != nil {
			res.Retcode = uint32(uproto.ErrDBDecode)
			return nil
		}
		if detail.Item.Id != 0 && detail.Info.Roleid > 0 {
			k := uproto.KeyI64(detail.Info.Roleid)
			var mb uproto.MailBox
			if mRaw, ok, _ := tx.Get("mailbox", k); ok {
				_ = decodeMsg(mRaw, &mb)
			}
			mid := nextFreeSysMailID(&mb)
			m := uproto.Mail{
				Header: uproto.MailHeader{
					Id:         mid,
					SenderType: 2,
					Receiver:   int64(now) + 30*86400,
					Title:      uproto.EncodeUTF16LE("Auction Expired"),
					SendTime:   now,
					Attribute:  0x03,
				},
				AttachObjs: []uproto.RoleItem{detail.Item},
			}
			mb.SysMails = append(mb.SysMails, m)
			_ = tx.Put("mailbox", k, encodeMsg(&mb))
			res.InformSeller = m.Header
		}
		_ = tx.Delete("auction", aKey)
		res.Retcode = uint32(uproto.ErrSuccess)
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetAuctionMail(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetAuctionMailReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetAuctionMailRes{Retcode: uint32(uproto.ErrSuccess)}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		if mRaw, ok, _ := tx.Get("mailbox", uproto.KeyI64(req.Roleid)); ok {
			var mb uproto.MailBox
			if decodeMsg(mRaw, &mb) == nil {
				for i := range mb.SysMails {
					if mb.SysMails[i].Header.SenderType == 2 {
						res.AuctionMails = append(res.AuctionMails, mb.SysMails[i])
					}
				}
			}
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBPutCouples(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutCouplesReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBPutCouplesRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		mid := req.MarryId
		if mid == 0 && req.Husband != 0 {
			mid = req.Husband
		}
		key := uproto.KeyI64(mid)
		var cm uproto.CoupleMember
		if raw, ok, _ := tx.Get("couple", key); ok {
			_ = decodeMsg(raw, &cm)
		}
		cm.MarryId = mid
		if req.Husband != 0 {
			cm.Husband = req.Husband
		}
		if req.Wife != 0 {
			cm.Wife = req.Wife
		}
		if req.Intimacy != 0 {
			cm.Intimacy = req.Intimacy
		}
		if err := tx.Put("couple", key, encodeMsg(&cm)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		res.Member = cm
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetCoupleData(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetCoupleDataReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetCoupleDataRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		raw, ok, err := tx.Get("couple", uproto.KeyI64(req.MarryId))
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return nil
		}
		if !ok {
			return nil
		}
		if decodeMsg(raw, &res.Member) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBSelectWedding(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSelectWeddingReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBSelectWeddingRes{Retcode: uproto.ErrDBNotFound, Vdata: req.Vdata}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.MarryId)
		raw, ok, _ := tx.Get("couple", key)
		if !ok {
			return nil
		}
		var cm uproto.CoupleMember
		if decodeMsg(raw, &cm) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		cm.WeddingIndex = req.Index
		if err := tx.Put("couple", key, encodeMsg(&cm)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		_ = applyVitalRoleData(tx, req.Roleid, &req.Vdata)
		res.Retcode = uproto.ErrSuccess
		res.Member = cm
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBWeddingInvitation(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBWeddingInvitationReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBWeddingInvitationRes{Retcode: uproto.ErrDBNotFound, Vdata: req.Vdata}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.MarryId)
		raw, ok, _ := tx.Get("couple", key)
		if !ok {
			return nil
		}
		var cm uproto.CoupleMember
		if decodeMsg(raw, &cm) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		_ = applyVitalRoleData(tx, req.Roleid, &req.Vdata)
		res.Retcode = uproto.ErrSuccess
		res.Member = cm
		return nil
	})
	return encodeMsg(&res), nil
}
