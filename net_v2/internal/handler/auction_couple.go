package handler

import (
	"encoding/binary"
	"math"
	"sort"
	"sync/atomic"

	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

const (
	mailSenderTypeAuction    uint8 = 1
	mailSenderAuctionClose   int64 = 3
	mailSenderAuctionTimeout int64 = 4
	mailSenderAuctionSeller  int64 = 5
	mailSenderAuctionBuyer   int64 = 5405

	auctionDBListBatch = 200

	itemNoAuction       = 0x210 // bound
	auctionLotSec int64 = 259200

	coupleCooldownSec int64 = 72 * 3600 // COUPLE_CONFIG of the game; DBTemplRegister brings it (couple.go)
)

var (
	nextAuctionID atomic.Uint32
	nextCoupleID  atomic.Int64
)

func (h *Handler) registerAuctionCouple() {
	h.rpcHandlers[uproto.TypeDBAuctionOpen] = h.onDBAuctionOpen
	h.rpcHandlers[uproto.TypeDBAuctionList] = h.onDBAuctionList
	h.rpcHandlers[uproto.TypeDBAuctionBid] = h.onDBAuctionBid
	h.rpcHandlers[uproto.TypeDBAuctionClose] = h.onDBAuctionClose
	h.rpcHandlers[uproto.TypeDBAuctionTimeout] = h.onDBAuctionTimeout
	h.rpcHandlers[uproto.TypeDBGetAuctionMail] = h.onDBGetAuctionMail
	h.rpcHandlers[uproto.TypeDBAuctionReOpen] = h.onDBAuctionReOpen
	h.rpcHandlers[uproto.TypeDBGetAuctionMailAttach] = h.onDBGetAuctionMailAttach
	h.rpcHandlers[uproto.TypeDBAddAuctionRelation] = h.onDBAddAuctionRelation
	h.rpcHandlers[uproto.TypeDBUnlockAuctionBar] = h.onDBUnlockAuctionBar
	h.rpcHandlers[uproto.TypeDBPutCouples] = h.onDBPutCouples
	h.rpcHandlers[uproto.TypeDBGetCoupleData] = h.onDBGetCoupleData
	h.rpcHandlers[uproto.TypeDBSelectWedding] = h.onDBSelectWedding
	h.rpcHandlers[uproto.TypeDBWeddingInvitation] = h.onDBWeddingInvitation
}

func isSellerAuctionMail(h uproto.MailHeader) bool {
	return h.SenderType == mailSenderTypeAuction && h.Sender != mailSenderAuctionBuyer
}

// marshalAuctionMailTitle encodes binary AUCTION_MAIL_TITLE expected by client UEMailMan.UnMarshAuctionTitle.
func marshalAuctionMailTitle(auctionID, soldItemID, count uint32, ts int64, price uint32, extra []byte) []byte {
	w := gnet.NewWriter(32 + len(extra))
	w.U32(auctionID)
	w.U32(soldItemID)
	w.U32(count)
	w.I64(ts)
	w.U32(price)
	w.Octets(extra)
	return w.Bytes()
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

func backpackForLocation(bag *uproto.RoleBag, loc int32) *[]uproto.RoleItem {
	switch loc {
	case 0:
		return &bag.NormalBackpack
	case 1:
		return &bag.EquipBackpack
	case 2:
		return &bag.ServantBackpack
	default:
		return nil
	}
}

func (h *Handler) onDBAuctionOpen(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAuctionOpenReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAuctionOpenRes{
		Retcode: uint32(uproto.ErrDBUnknown),
		Vdata:   emptyDeltaVdata(&req.Vdata),
	}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		info := req.AuctionInfo
		if info.Roleid == 0 {
			info.Roleid = req.Roleid
		}
		if len(info.RoleName) == 0 && req.Roleid > 0 {
			if bRaw, ok, _ := tx.Get("base", uproto.KeyI64(req.Roleid)); ok {
				var rb uproto.RoleBase
				if decodeMsg(bRaw, &rb) == nil {
					info.RoleName = rb.Name
				}
			}
		}
		if info.EndTime <= 0 {
			info.EndTime = int64(now) + 24*3600
		}

		var item uproto.RoleItem
		hasBagOrCost := req.Vdata.Bag.NormalCapacity > 0 ||
			len(req.Vdata.Bag.NormalBackpack) > 0 ||
			len(req.Vdata.Bag.EquipBackpack) > 0 ||
			len(req.Vdata.Bag.ServantBackpack) > 0 ||
			info.Cost > 0

		if hasBagOrCost {
			if !homeBagTimestampOK(tx, req.Roleid, &req.Vdata) {
				res.Retcode = uint32(uproto.ErrDBVerifyFailed)
				return nil
			}
			if req.Vdata.Bag.Money < int64(info.Cost) {
				res.Retcode = uint32(uproto.ErrAuctionMoneyNotEnough)
				return nil
			}
			list := backpackForLocation(&req.Vdata.Bag, info.ItemLocation)
			foundIdx := -1
			if list != nil {
				for i := range *list {
					it := &(*list)[i]
					if uint32(it.Pos) == info.ItemPos && uint32(it.Id) == info.ItemId {
						foundIdx = i
						break
					}
				}
			}
			if foundIdx < 0 {
				res.Retcode = uint32(uproto.ErrAuctionItemNotFound)
				return nil
			}
			src := &(*list)[foundIdx]
			cnt := int32(info.Count)
			if cnt <= 0 || src.TotalCount < cnt || src.Proctype&itemNoAuction != 0 {
				res.Retcode = uint32(uproto.ErrAuctionItemInvalid)
				return nil
			}
			if src.ExpireDate > 0 && int64(src.ExpireDate) < int64(now)+auctionLotSec { // it must outlive the lot
				res.Retcode = uint32(uproto.ErrAuctionItemExpireDate)
				return nil
			}

			item = cloneRoleItem(*src)
			item.TotalCount = cnt
			if item.MallCount > cnt {
				item.MallCount = cnt
			}
			if item.MallCount < 0 {
				item.MallCount = 0
			}

			src.TotalCount -= cnt
			if src.MallCount > src.TotalCount {
				src.MallCount = src.TotalCount
			}
			deltaItem := cloneRoleItem(*src)
			if deltaItem.TotalCount <= 0 {
				deltaItem.TotalCount = 0
				*list = append((*list)[:foundIdx], (*list)[foundIdx+1:]...)
			}
			if deltaList := backpackForLocation(&res.Vdata.Bag, info.ItemLocation); deltaList != nil {
				upsertDeltaItem(deltaList, deltaItem)
			}

			req.Vdata.Bag.Money -= int64(info.Cost)
			res.Vdata.Bag.Money = req.Vdata.Bag.Money
			res.Vdata.Bag.DbSaveCounter = req.Vdata.Bag.DbSaveCounter
			if err := applyVitalRoleData(tx, req.Roleid, &req.Vdata); err != nil {
				res.Retcode = uint32(uproto.ErrDBUnknown)
				return err
			}
		} else {
			if list := backpackForLocation(&req.Vdata.Bag, info.ItemLocation); list != nil {
				for _, it := range *list {
					if uint32(it.Pos) == info.ItemPos && uint32(it.Id) == info.ItemId {
						item = cloneRoleItem(it)
						break
					}
				}
			}
		}

		aid := info.AuctionId
		if aid == 0 {
			aid = allocAuctionID(tx)
		}
		info.AuctionId = aid
		detail := uproto.AuctionDetail{Info: info, Item: item}
		if err := tx.Put("auction", uproto.KeyI32(int32(aid)), encodeMsg(&detail)); err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return err
		}
		res.Retcode = uint32(uproto.ErrSuccess)
		res.AuctionDetail = detail
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBAuctionList(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAuctionListReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAuctionListRes{Retcode: uint32(uproto.ErrSuccess)}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		var all []uproto.AuctionDetail
		_ = tx.Walk("auction", func(k, v []byte) error {
			if len(k) != 4 {
				return nil
			}
			var detail uproto.AuctionDetail
			if decodeMsg(v, &detail) == nil && detail.Info.AuctionId > req.AuctionId {
				all = append(all, detail)
			}
			return nil
		})
		sort.Slice(all, func(i, j int) bool {
			return all[i].Info.AuctionId < all[j].Info.AuctionId
		})
		if len(all) > auctionDBListBatch {
			res.AuctionDetails = all[:auctionDBListBatch]
			res.NextAuctionId = res.AuctionDetails[len(res.AuctionDetails)-1].Info.AuctionId
		} else {
			res.AuctionDetails = all
			res.NextAuctionId = 0
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBAuctionBid(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAuctionBidReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAuctionBidRes{
		Retcode:    uint32(uproto.ErrAuctionNotFound),
		BuyerVdata: emptyDeltaVdata(&req.Vdata),
	}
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
		if req.Roleid == sellerID {
			res.Retcode = uint32(uproto.ErrAuctionBidderIsSeller)
			return nil
		}

		count := detail.Item.TotalCount
		if count <= 0 {
			count = int32(detail.Info.Count)
		}
		if count <= 0 {
			count = 1
		}
		price := int64(detail.Info.Price) * int64(count)
		if price > math.MaxInt32 {
			res.Retcode = uint32(uproto.ErrAuctionBidNoEnoughMoney)
			return nil
		}
		totalPrice := int32(price)
		if len(req.Vdata.Accountid) > 0 {
			if !homeBagTimestampOK(tx, req.Roleid, &req.Vdata) {
				res.Retcode = uint32(uproto.ErrDBVerifyFailed)
				return nil
			}
			avail := req.Vdata.CashTotal - req.Vdata.CashUsed
			if avail < totalPrice {
				res.Retcode = uint32(uproto.ErrAuctionBidNoEnoughMoney)
				return nil
			}
			accKey := uproto.KeyOctets(req.Vdata.Accountid)
			aRaw, ok, _ := tx.Get("account", accKey)
			var acc uproto.Account
			if !ok || decodeMsg(aRaw, &acc) != nil {
				res.Retcode = uint32(uproto.ErrDBDecode)
				return nil
			}
			syncAccountCashUsed(&acc, &req.Vdata)
			if accountCashTotal(&acc)-acc.CashUsed < totalPrice {
				res.Retcode = uint32(uproto.ErrAuctionBidNoEnoughMoney)
				return nil
			}
			acc.CashBuy += totalPrice
			if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
				res.Retcode = uint32(uproto.ErrDBUnknown)
				return err
			}
			res.BuyerVdata.CashTotal = accountCashTotal(&acc)
			res.BuyerVdata.CashUsed = acc.CashUsed
			res.BuyerVdata.CashSerial = acc.CashSerial
			res.BuyerVdata.Bag.DbSaveCounter = req.Vdata.Bag.DbSaveCounter
			if req.Vdata.Bag.NormalCapacity > 0 || len(req.Vdata.Bag.NormalBackpack) > 0 || req.Vdata.Bag.Money > 0 || req.Vdata.Bag.BindCash > 0 {
				_ = tx.Put("bag", uproto.KeyI64(req.Roleid), encodeMsg(&req.Vdata.Bag))
			}
		}

		tax := int32(float32(totalPrice) * detail.Info.AuctionTax)
		if tax < 0 {
			tax = 0
		}
		sellerBindCash := totalPrice - tax
		if sellerBindCash < 0 {
			sellerBindCash = 0
		}

		title := marshalAuctionMailTitle(
			detail.Info.AuctionId,
			detail.Info.ItemId,
			uint32(count),
			int64(now),
			detail.Info.Price,
			nil,
		)

		deliverTo := func(rid, senderID int64, items []uproto.RoleItem, bindCash int64) uproto.MailHeader {
			k := uproto.KeyI64(rid)
			var mb uproto.MailBox
			if mRaw, ok, _ := tx.Get("mailbox", k); ok {
				_ = decodeMsg(mRaw, &mb)
			}
			mid := nextFreeSysMailID(&mb)
			attr := mailAttrUnread
			if len(items) > 0 {
				attr |= mailAttrAttachObj
			}
			if bindCash > 0 {
				attr |= mailAttrAttachBindCash
			}
			m := uproto.Mail{
				Header: uproto.MailHeader{
					Id:         mid,
					Sender:     senderID,
					SenderType: mailSenderTypeAuction,
					Receiver:   int64(now),
					Title:      title,
					SendTime:   now,
					Attribute:  attr,
				},
				AttachObjs:     items,
				AttachBindCash: bindCash,
			}
			mb.SysMails = append(mb.SysMails, m)
			mb.Timestamp = int64(now)
			_ = tx.Put("mailbox", k, encodeMsg(&mb))
			return m.Header
		}

		var items []uproto.RoleItem
		if detail.Item.Id != 0 {
			detail.Item.Proctype |= itemBound // bought once, not sold on
			items = []uproto.RoleItem{detail.Item}
		}
		res.BuyerMailHeader = deliverTo(req.Roleid, mailSenderAuctionBuyer, items, 0)
		res.SellerMailHeader = deliverTo(sellerID, mailSenderAuctionSeller, nil, int64(sellerBindCash))
		_ = tx.Delete("auction", aKey)

		res.Retcode = uint32(uproto.ErrSuccess)
		res.SellerId = sellerID
		res.TotalCash = sellerBindCash
		res.Tax = tax
		res.SellItemCount = int16(count)
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) closeOrTimeoutAuction(tx *store.Tx, reqRoleID int64, auctionID uint32, senderID int64, now int32) (uint32, uproto.MailHeader) {
	aKey := uproto.KeyI32(int32(auctionID))
	raw, ok, _ := tx.Get("auction", aKey)
	if !ok {
		return uint32(uproto.ErrAuctionNotFound), uproto.MailHeader{}
	}
	var detail uproto.AuctionDetail
	if decodeMsg(raw, &detail) != nil {
		return uint32(uproto.ErrDBDecode), uproto.MailHeader{}
	}
	if reqRoleID > 0 && detail.Info.Roleid != reqRoleID {
		return uint32(uproto.ErrAuctionCloseMustBySeller), uproto.MailHeader{}
	}
	var hdr uproto.MailHeader
	if detail.Item.Id != 0 && detail.Info.Roleid > 0 {
		k := uproto.KeyI64(detail.Info.Roleid)
		var mb uproto.MailBox
		if mRaw, ok, _ := tx.Get("mailbox", k); ok {
			_ = decodeMsg(mRaw, &mb)
		}
		mid := nextFreeSysMailID(&mb)
		title := marshalAuctionMailTitle(
			detail.Info.AuctionId,
			detail.Info.ItemId,
			detail.Info.Count,
			int64(now),
			detail.Info.Price,
			nil,
		)
		m := uproto.Mail{
			Header: uproto.MailHeader{
				Id:         mid,
				Sender:     senderID,
				SenderType: mailSenderTypeAuction,
				Receiver:   int64(now),
				Title:      title,
				SendTime:   now,
				Attribute:  mailAttrUnread | mailAttrAttachObj,
			},
			AttachObjs: []uproto.RoleItem{detail.Item},
		}
		mb.SysMails = append(mb.SysMails, m)
		mb.Timestamp = int64(now)
		_ = tx.Put("mailbox", k, encodeMsg(&mb))
		hdr = m.Header
	}
	_ = tx.Delete("auction", aKey)
	return uint32(uproto.ErrSuccess), hdr
}

func (h *Handler) onDBAuctionClose(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAuctionCloseReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAuctionCloseRes{Retcode: uint32(uproto.ErrAuctionNotFound)}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		ret, hdr := h.closeOrTimeoutAuction(tx, req.Roleid, req.AuctionId, mailSenderAuctionClose, now)
		res.Retcode = ret
		res.InformSeller = hdr
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBAuctionTimeout(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAuctionTimeoutReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAuctionTimeoutRes{Retcode: uint32(uproto.ErrAuctionNotFound), AuctionId: req.AuctionId}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		ret, hdr := h.closeOrTimeoutAuction(tx, 0, req.AuctionId, mailSenderAuctionTimeout, now)
		res.Retcode = ret
		res.InformSeller = hdr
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
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.Roleid)
		mRaw, ok, _ := tx.Get("mailbox", key)
		if !ok {
			return nil
		}
		var mb uproto.MailBox
		if decodeMsg(mRaw, &mb) != nil {
			res.Retcode = uint32(uproto.ErrDBDecode)
			return nil
		}
		changed := false
		kept := mb.SysMails[:0]
		for i := range mb.SysMails {
			m := mb.SysMails[i]
			if isSellerAuctionMail(m.Header) {
				if (m.Header.Sender == mailSenderAuctionClose || m.Header.Sender == mailSenderAuctionTimeout) && len(m.AttachObjs) == 0 {
					changed = true
					continue
				}
				normalizeMailHeaderTime(&m.Header)
				res.AuctionMails = append(res.AuctionMails, m)
			}
			kept = append(kept, mb.SysMails[i])
		}
		if changed {
			mb.SysMails = kept
			_ = tx.Put("mailbox", key, encodeMsg(&mb))
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBAuctionReOpen(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAuctionReOpenReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAuctionReOpenRes{
		Retcode: uint32(uproto.ErrDBNotFound),
		Vdata:   emptyDeltaVdata(&req.Vdata),
	}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.Roleid)
		mRaw, ok, _ := tx.Get("mailbox", key)
		if !ok {
			return nil
		}
		var mb uproto.MailBox
		if decodeMsg(mRaw, &mb) != nil {
			res.Retcode = uint32(uproto.ErrDBDecode)
			return nil
		}

		mailIdx := -1
		for i := range mb.SysMails {
			if mb.SysMails[i].Header.Id == req.MailId && isSellerAuctionMail(mb.SysMails[i].Header) {
				mailIdx = i
				break
			}
		}
		if mailIdx < 0 || len(mb.SysMails[mailIdx].AttachObjs) == 0 {
			res.Retcode = uint32(uproto.ErrAuctionItemNotFound)
			return nil
		}

		item := cloneRoleItem(mb.SysMails[mailIdx].AttachObjs[0])
		if uint32(item.Id) != req.ItemId || uint32(item.TotalCount) != req.ItemCount {
			res.Retcode = uint32(uproto.ErrAuctionItemInvalid)
			return nil
		}
		if req.Vdata.Bag.NormalCapacity > 0 || req.Cost > 0 {
			if !homeBagTimestampOK(tx, req.Roleid, &req.Vdata) {
				res.Retcode = uint32(uproto.ErrDBVerifyFailed)
				return nil
			}
			if req.Vdata.Bag.Money < int64(req.Cost) {
				res.Retcode = uint32(uproto.ErrAuctionMoneyNotEnough)
				return nil
			}
			req.Vdata.Bag.Money -= int64(req.Cost)
			res.Vdata.Bag.Money = req.Vdata.Bag.Money
			res.Vdata.Bag.DbSaveCounter = req.Vdata.Bag.DbSaveCounter
			if err := applyVitalRoleData(tx, req.Roleid, &req.Vdata); err != nil {
				res.Retcode = uint32(uproto.ErrDBUnknown)
				return err
			}
		}

		mb.SysMails = append(mb.SysMails[:mailIdx], mb.SysMails[mailIdx+1:]...)
		mb.Timestamp = int64(now)
		if err := tx.Put("mailbox", key, encodeMsg(&mb)); err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return err
		}

		var roleName []byte
		if bRaw, ok, _ := tx.Get("base", key); ok {
			var rb uproto.RoleBase
			if decodeMsg(bRaw, &rb) == nil {
				roleName = rb.Name
			}
		}

		aid := req.AuctionId
		if aid == 0 {
			aid = allocAuctionID(tx)
		}
		endTime := req.EndTime
		if endTime <= 0 {
			endTime = int64(now) + 24*3600
		}
		detail := uproto.AuctionDetail{
			Info: uproto.AuctionInfo{
				AuctionId:    aid,
				Roleid:       req.Roleid,
				ItemId:       req.ItemId,
				ItemLocation: item.Location,
				ItemPos:      uint32(item.Pos),
				EndTime:      endTime,
				Price:        req.Price,
				Count:        uint32(item.TotalCount),
				Cost:         req.Cost,
				RoleName:     roleName,
				AuctionTax:   req.AuctionTax,
			},
			Item: item,
		}
		if err := tx.Put("auction", uproto.KeyI32(int32(aid)), encodeMsg(&detail)); err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return err
		}
		res.Retcode = uint32(uproto.ErrSuccess)
		res.AuctionDetail = detail
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetAuctionMailAttach(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetAuctionMailAttachReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetAuctionMailAttachRes{
		Retcode: uint32(uproto.ErrDBNotFound),
		MailId:  req.MailId,
		Vdata:   emptyDeltaVdata(&req.Vdata),
	}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.Roleid)
		raw, ok, err := tx.Get("mailbox", key)
		if err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return nil
		}
		if !ok {
			return nil
		}
		var mb uproto.MailBox
		if decodeMsg(raw, &mb) != nil {
			res.Retcode = uint32(uproto.ErrDBDecode)
			return nil
		}

		mailIdx := -1
		for i := range mb.SysMails {
			if mb.SysMails[i].Header.Id == req.MailId && isSellerAuctionMail(mb.SysMails[i].Header) {
				mailIdx = i
				break
			}
		}
		if mailIdx < 0 {
			return nil
		}
		if !homeBagTimestampOK(tx, req.Roleid, &req.Vdata) {
			res.Retcode = uint32(uproto.ErrDBVerifyFailed)
			return nil
		}
		m := mb.SysMails[mailIdx]

		if len(m.AttachObjs) > 0 {
			if inserted, fullLoc := insertMailItemsIntoBag(&req.Vdata.Bag, &res.Vdata.Bag, m.AttachObjs); !inserted {
				res.Retcode = uint32(mailBagFullRetcode(fullLoc))
				res.Vdata = emptyDeltaVdata(&req.Vdata)
				return nil
			}
		}

		req.Vdata.Bag.Money += m.AttachMoney
		req.Vdata.Bag.BindCash = addBindCashClamped(req.Vdata.Bag.BindCash, m.AttachBindCash)
		res.Vdata.Bag.Money = req.Vdata.Bag.Money
		res.Vdata.Bag.BindCash = req.Vdata.Bag.BindCash
		res.Vdata.Bag.DbSaveCounter = req.Vdata.Bag.DbSaveCounter
		if m.AttachCash > 0 || m.AttachBindCash > 0 {
			res.HaveCash = 1
		}

		mb.SysMails = append(mb.SysMails[:mailIdx], mb.SysMails[mailIdx+1:]...)
		mb.Timestamp = int64(now)
		if err := tx.Put("mailbox", key, encodeMsg(&mb)); err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return err
		}
		if err := applyVitalRoleData(tx, req.Roleid, &req.Vdata); err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return err
		}
		creditMailCashAndFillVdata(tx, req.Vdata.Accountid, m.AttachCash, &res.Vdata)
		res.Retcode = uint32(uproto.ErrSuccess)
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBAddAuctionRelation(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAddAuctionRelationReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAddAuctionRelationRes{
		Retcode:  uint32(uproto.ErrSuccess),
		Relation: req.Relation,
	}
	if err := h.Store.WriteTx(func(tx *store.Tx) error {
		return tx.Put("auctionrelation", uproto.KeyI64(req.Roleid), encodeMsg(&req.Relation))
	}); err != nil {
		res.Retcode = uint32(uproto.ErrDBUnknown)
	}
	return encodeMsg(&res), nil
}

func (h *Handler) onDBUnlockAuctionBar(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBUnlockAuctionBarReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBUnlockAuctionBarRes{
		Retcode: uint32(uproto.ErrDBNotFound),
		Vdata:   emptyDeltaVdata(&req.Vdata),
	}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.Roleid)
		bRaw, ok, _ := tx.Get("base", key)
		if !ok {
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) != nil {
			res.Retcode = uint32(uproto.ErrDBDecode)
			return nil
		}
		if !homeBagTimestampOK(tx, req.Roleid, &req.Vdata) {
			res.Retcode = uint32(uproto.ErrDBVerifyFailed)
			return nil
		}
		aid := req.Vdata.Accountid
		if len(aid) == 0 {
			aid = rb.Accountid
		}
		rem := int32(req.Costs)
		if req.Vdata.Bag.BindCash > 0 && rem > 0 {
			useBind := min(req.Vdata.Bag.BindCash, rem)
			req.Vdata.Bag.BindCash -= useBind
			rem -= useBind
		}
		if rem > 0 && len(aid) > 0 {
			accKey := uproto.KeyOctets(aid)
			aRaw, ok, _ := tx.Get("account", accKey)
			if !ok {
				res.Retcode = uint32(uproto.ErrDBNotFound)
				return nil
			}
			var acc uproto.Account
			if decodeMsg(aRaw, &acc) != nil {
				res.Retcode = uint32(uproto.ErrDBDecode)
				return nil
			}
			syncAccountCashUsed(&acc, &req.Vdata)
			if accountCashTotal(&acc)-acc.CashUsed < rem {
				res.Retcode = uint32(uproto.ErrAuctionMoneyNotEnough)
				return nil
			}
			acc.CashMisc += rem
			if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
				res.Retcode = uint32(uproto.ErrDBUnknown)
				return err
			}
			res.Vdata.CashTotal = accountCashTotal(&acc)
			res.Vdata.CashUsed = acc.CashUsed
			res.Vdata.CashSerial = acc.CashSerial
		}

		rb.AuctionBarUnlocked += req.Bars
		if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return err
		}
		res.Vdata.Bag.BindCash = req.Vdata.Bag.BindCash
		res.Vdata.Bag.Money = req.Vdata.Bag.Money
		res.Vdata.Bag.DbSaveCounter = req.Vdata.Bag.DbSaveCounter
		if req.Vdata.Bag.NormalCapacity > 0 || len(req.Vdata.Bag.NormalBackpack) > 0 || req.Vdata.Bag.Money > 0 || req.Vdata.Bag.BindCash > 0 {
			_ = tx.Put("bag", key, encodeMsg(&req.Vdata.Bag))
		}
		res.Retcode = uint32(uproto.ErrSuccess)
		return nil
	})
	return encodeMsg(&res), nil
}

func deductGoldOrBindCash(tx *store.Tx, roleID int64, vd, delta *uproto.VitalRoleData, cost int32, includeBindCash bool) int32 {
	if cost <= 0 {
		return uproto.ErrSuccess
	}
	rem := cost
	if includeBindCash && vd.Bag.BindCash > 0 {
		useBind := min(vd.Bag.BindCash, rem)
		vd.Bag.BindCash -= useBind
		rem -= useBind
	}
	if rem <= 0 {
		return uproto.ErrSuccess
	}
	aid := vd.Accountid
	if len(aid) == 0 && roleID > 0 {
		if bRaw, ok, _ := tx.Get("base", uproto.KeyI64(roleID)); ok {
			var rb uproto.RoleBase
			if decodeMsg(bRaw, &rb) == nil {
				aid = rb.Accountid
			}
		}
	}
	if len(aid) == 0 {
		return uproto.ErrDBNotFound
	}
	accKey := uproto.KeyOctets(aid)
	aRaw, ok, _ := tx.Get("account", accKey)
	if !ok {
		return uproto.ErrDBNotFound
	}
	var acc uproto.Account
	if decodeMsg(aRaw, &acc) != nil {
		return uproto.ErrDBDecode
	}
	syncAccountCashUsed(&acc, vd)
	if accountCashTotal(&acc)-acc.CashUsed < rem {
		return uproto.ErrGeneral
	}
	acc.CashMisc += rem
	if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
		return uproto.ErrDBUnknown
	}
	delta.CashTotal = accountCashTotal(&acc)
	delta.CashUsed = acc.CashUsed
	delta.CashSerial = acc.CashSerial
	return uproto.ErrSuccess
}

func allocCoupleID(tx *store.Tx) int64 {
	var maxID int64
	_ = tx.Walk("couple", func(k, _ []byte) error {
		if len(k) == 8 {
			id := int64(binary.BigEndian.Uint64(k))
			if id > maxID {
				maxID = id
			}
		}
		return nil
	})
	cand := nextCoupleID.Add(1)
	if cand <= maxID {
		cand = maxID + 1
		nextCoupleID.Store(cand)
	}
	return cand
}

func readRoleCoupleSnapshot(tx *store.Tx, roleID int64) (name []byte, level, prof, gender uint8) {
	if roleID <= 0 {
		return nil, 0, 0, 0
	}
	key := uproto.KeyI64(roleID)
	if bRaw, ok, _ := tx.Get("base", key); ok {
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) == nil {
			name = append([]byte(nil), rb.Name...)
			gender = rb.Gender
		}
	}
	if dRaw, ok, _ := tx.Get("detail", key); ok {
		var rd uproto.RoleDetail
		if decodeMsg(dRaw, &rd) == nil {
			level = rd.Level
			prof = rd.Prof
		}
	}
	return name, level, prof, gender
}

func updateRoleCoupleFields(tx *store.Tx, roleID, marryID, spouseID int64, marryStatus int8) {
	if roleID <= 0 {
		return
	}
	key := uproto.KeyI64(roleID)
	bRaw, ok, _ := tx.Get("base", key)
	if !ok {
		return
	}
	var rb uproto.RoleBase
	if decodeMsg(bRaw, &rb) != nil {
		return
	}
	rb.MarryId = marryID
	rb.SpouseId = spouseID
	rb.MarryStatus = marryStatus
	_ = tx.Put("base", key, encodeMsg(&rb))
}

func (h *Handler) onDBPutCouples(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBPutCouplesReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBPutCouplesRes{Retcode: uproto.ErrSuccess}
	now := h.Now()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		mid := req.MarryId
		if mid == 0 && req.Handle == 0 && req.Husband != 0 {
			mid = req.Husband
		}
		var cm uproto.CoupleMember
		if mid > 0 {
			if raw, ok, _ := tx.Get("couple", uproto.KeyI64(mid)); ok {
				if decodeMsg(raw, &cm) != nil {
					res.Retcode = uproto.ErrDBDecode
					return nil
				}
			}
		}

		switch req.Handle {
		case 1: // Engage
			for _, rid := range []int64{req.Husband, req.Wife} {
				if rid <= 0 {
					continue
				}
				if bRaw, ok, _ := tx.Get("base", uproto.KeyI64(rid)); ok {
					var rb uproto.RoleBase
					if decodeMsg(bRaw, &rb) == nil && rb.MarryId > 0 && rb.MarryStatus != 0 {
						res.Retcode = uproto.ErrMarryStatus
						return nil
					}
				}
			}
			if mid <= 0 {
				mid = allocCoupleID(tx)
			}
			hName, hLvl, hProf, hGender := readRoleCoupleSnapshot(tx, req.Husband)
			wName, wLvl, wProf, wGender := readRoleCoupleSnapshot(tx, req.Wife)
			cm = uproto.CoupleMember{
				MarryId:       mid,
				Husband:       req.Husband,
				Wife:          req.Wife,
				WeddingIndex:  -1,
				MarryStatus:   1,
				HusbandLevel:  hLvl,
				WifeLevel:     wLvl,
				HusbandProf:   hProf,
				WifeProf:      wProf,
				HusbandName:   hName,
				WifeName:      wName,
				HusbandGender: hGender,
				WifeGender:    wGender,
				Intimacy:      req.Intimacy,
			}
			if err := tx.Put("couple", uproto.KeyI64(mid), encodeMsg(&cm)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
			updateRoleCoupleFields(tx, req.Husband, mid, req.Wife, 1)
			updateRoleCoupleFields(tx, req.Wife, mid, req.Husband, 1)

		case 2: // RemoveEngagement (sponsor)
			if cm.MarryId == 0 {
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			if cm.MarryStatus != 1 {
				res.Retcode = uproto.ErrMarryStatus
				return nil
			}
			sponsor := req.Husband
			if sponsor == 0 {
				sponsor = req.Wife
			}
			cm.MarryStatus = 2
			cm.RemoveEngSponser = sponsor
			cm.RemoveEngTimeout = int64(now) + h.coupleTimeout(false)
			if err := tx.Put("couple", uproto.KeyI64(mid), encodeMsg(&cm)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
			updateRoleCoupleFields(tx, cm.Husband, mid, cm.Wife, 2)
			updateRoleCoupleFields(tx, cm.Wife, mid, cm.Husband, 2)

		case 3: // RecoverEngagement
			if cm.MarryId == 0 {
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			if cm.MarryStatus != 2 {
				res.Retcode = uproto.ErrMarryStatus
				return nil
			}
			cm.MarryStatus = 1
			cm.RemoveEngSponser = 0
			cm.RemoveEngTimeout = 0
			if err := tx.Put("couple", uproto.KeyI64(mid), encodeMsg(&cm)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
			updateRoleCoupleFields(tx, cm.Husband, mid, cm.Wife, 1)
			updateRoleCoupleFields(tx, cm.Wife, mid, cm.Husband, 1)

		case 4: // ConfirmRemoveEngagement
			if cm.MarryId == 0 {
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			cm.MarryStatus = 0
			cm.RemoveEngSponser = 0
			cm.RemoveEngTimeout = 0
			_ = tx.Delete("couple", uproto.KeyI64(mid))
			updateRoleCoupleFields(tx, cm.Husband, 0, 0, 0)
			updateRoleCoupleFields(tx, cm.Wife, 0, 0, 0)

		case 7: // Marry
			if cm.MarryId == 0 {
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			if cm.MarryStatus != 1 && cm.MarryStatus != 2 {
				res.Retcode = uproto.ErrMarryStatus
				return nil
			}
			if cm.WeddingIndex < 0 { // no wedding chosen
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			cm.MarryStatus = 3
			cm.Intimacy = h.weddingIntimacy(cm.WeddingIndex) // the first intimacy
			cm.RemoveEngSponser = 0
			cm.RemoveEngTimeout = 0
			if err := tx.Put("couple", uproto.KeyI64(mid), encodeMsg(&cm)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
			updateRoleCoupleFields(tx, cm.Husband, mid, cm.Wife, 3)
			updateRoleCoupleFields(tx, cm.Wife, mid, cm.Husband, 3)

		case 8: // LevelChg
			if cm.MarryId == 0 {
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			if req.Husband != 0 && req.Husband == cm.Husband {
				cm.HusbandLevel = req.Level
			}
			if req.Wife != 0 && req.Wife == cm.Wife {
				cm.WifeLevel = req.Level
			} else if req.Husband != 0 && req.Husband == cm.Wife {
				cm.WifeLevel = req.Level
			}
			if err := tx.Put("couple", uproto.KeyI64(mid), encodeMsg(&cm)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}

		case 9: // NameChg
			if cm.MarryId == 0 {
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			if req.Husband != 0 && req.Husband == cm.Husband {
				cm.HusbandName = append([]byte(nil), req.Name...)
			}
			if req.Wife != 0 && req.Wife == cm.Wife {
				cm.WifeName = append([]byte(nil), req.Name...)
			} else if req.Husband != 0 && req.Husband == cm.Wife {
				cm.WifeName = append([]byte(nil), req.Name...)
			}
			if err := tx.Put("couple", uproto.KeyI64(mid), encodeMsg(&cm)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}

		case 10: // Divorce (sponsor)
			if cm.MarryId == 0 {
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			if cm.MarryStatus != 3 {
				res.Retcode = uproto.ErrMarryStatus
				return nil
			}
			sponsor := req.Husband
			if sponsor == 0 {
				sponsor = req.Wife
			}
			cm.MarryStatus = 4
			cm.DivorceSponser = sponsor
			cm.DivorceTimeout = int64(now) + h.coupleTimeout(true)
			if err := tx.Put("couple", uproto.KeyI64(mid), encodeMsg(&cm)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
			updateRoleCoupleFields(tx, cm.Husband, mid, cm.Wife, 4)
			updateRoleCoupleFields(tx, cm.Wife, mid, cm.Husband, 4)

		case 11: // RecoverMarry
			if cm.MarryId == 0 {
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			if cm.MarryStatus != 4 {
				res.Retcode = uproto.ErrMarryStatus
				return nil
			}
			cm.MarryStatus = 3
			cm.DivorceSponser = 0
			cm.DivorceTimeout = 0
			if err := tx.Put("couple", uproto.KeyI64(mid), encodeMsg(&cm)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
			updateRoleCoupleFields(tx, cm.Husband, mid, cm.Wife, 3)
			updateRoleCoupleFields(tx, cm.Wife, mid, cm.Husband, 3)

		case 12: // ConfirmDivorce
			if cm.MarryId == 0 {
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			cm.MarryStatus = 0
			cm.DivorceSponser = 0
			cm.DivorceTimeout = 0
			_ = tx.Delete("couple", uproto.KeyI64(mid))
			updateRoleCoupleFields(tx, cm.Husband, 0, 0, 0)
			updateRoleCoupleFields(tx, cm.Wife, 0, 0, 0)

		case 15: // ProfChange
			if cm.MarryId == 0 {
				res.Retcode = uproto.ErrMarryID
				return nil
			}
			if req.Husband != 0 && req.Husband == cm.Husband {
				cm.HusbandProf = req.Prof
			}
			if req.Wife != 0 && req.Wife == cm.Wife {
				cm.WifeProf = req.Prof
			} else if req.Husband != 0 && req.Husband == cm.Wife {
				cm.WifeProf = req.Prof
			}
			if err := tx.Put("couple", uproto.KeyI64(mid), encodeMsg(&cm)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}

		default: // 0 or intimacy update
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
			if err := tx.Put("couple", uproto.KeyI64(mid), encodeMsg(&cm)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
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
	res := uproto.DBSelectWeddingRes{
		Retcode: uproto.ErrMarryID,
		Vdata:   emptyDeltaVdata(&req.Vdata),
	}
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
		if req.CostNum > 0 {
			switch req.CostType {
			case 1: // Gold (Money)
				if req.Vdata.Bag.Money < int64(req.CostNum) {
					res.Retcode = uproto.ErrGeneral
					return nil
				}
				req.Vdata.Bag.Money -= int64(req.CostNum)
			case 2: // BindCash first, then Gold diamonds
				if rc := deductGoldOrBindCash(tx, req.Roleid, &req.Vdata, &res.Vdata, req.CostNum, true); rc != uproto.ErrSuccess {
					res.Retcode = rc
					return nil
				}
			default: // Gold diamonds
				if rc := deductGoldOrBindCash(tx, req.Roleid, &req.Vdata, &res.Vdata, req.CostNum, false); rc != uproto.ErrSuccess {
					res.Retcode = rc
					return nil
				}
			}
		}
		cm.WeddingIndex = req.Index
		if err := tx.Put("couple", key, encodeMsg(&cm)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		if hasVitalBagData(&req.Vdata.Bag) {
			_ = applyVitalRoleData(tx, req.Roleid, &req.Vdata)
		}
		res.Vdata.Bag.BindCash = req.Vdata.Bag.BindCash
		res.Vdata.Bag.Money = req.Vdata.Bag.Money
		res.Vdata.Bag.DbSaveCounter = req.Vdata.Bag.DbSaveCounter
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
	res := uproto.DBWeddingInvitationRes{
		Retcode: uproto.ErrMarryID,
		Vdata:   emptyDeltaVdata(&req.Vdata),
	}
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
		// The first invitation of each of the two is free.
		var first int32
		if req.Roleid == cm.Husband {
			if cm.HusbandFirst == 0 {
				first, cm.HusbandFirst = 1, 1
			}
			cm.HusbandTime = req.Time
		} else if req.Roleid == cm.Wife {
			if cm.WifeFirst == 0 {
				first, cm.WifeFirst = 1, 1
			}
			cm.WifeTime = req.Time
		} else {
			return nil
		}
		if req.CostNum > 0 && first == 0 {
			if rc := deductGoldOrBindCash(tx, req.Roleid, &req.Vdata, &res.Vdata, req.CostNum, true); rc != uproto.ErrSuccess {
				res.Retcode = rc
				return nil
			}
		}
		headers, err := h.inviteGuests(tx, &req, &cm) // couple.go
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		res.Headers = headers
		if err := tx.Put("couple", key, encodeMsg(&cm)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		if hasVitalBagData(&req.Vdata.Bag) {
			_ = applyVitalRoleData(tx, req.Roleid, &req.Vdata)
		}
		res.Vdata.Bag.BindCash = req.Vdata.Bag.BindCash
		res.Vdata.Bag.Money = req.Vdata.Bag.Money
		res.Vdata.Bag.DbSaveCounter = req.Vdata.Bag.DbSaveCounter
		res.First = first
		res.Retcode = uproto.ErrSuccess
		res.Member = cm
		return nil
	})
	return encodeMsg(&res), nil
}
