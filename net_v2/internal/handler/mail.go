package handler

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"time"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

const (
	mailAttrUnread         uint8 = 0x01
	mailAttrAttachObj      uint8 = 0x02
	mailAttrAttachMoney    uint8 = 0x04
	mailAttrAttachBindCash uint8 = 0x08
	mailAttrAttachExp      uint8 = 0x10
	mailAttrAttachCash     uint8 = 0x20
	mailAttrAttachRep      uint8 = 0x40
	mailAttrAttachAll      uint8 = 0x7e

	errMailBagFullNormal  int32 = 0x133 // 307: normal bag full
	errMailBagFullEquip   int32 = 0x134 // 308: equip bag full
	errMailBagFullServant int32 = 0x135 // 309: servant bag full
)

func mailBagFullRetcode(loc int32) int32 {
	if loc >= 0 && loc <= 2 {
		return errMailBagFullNormal + loc
	}
	return errMailBagFullNormal
}

func (h *Handler) registerMail() {
	h.rpcHandlers[uproto.TypeDBSendMail] = h.onDBSendMail
	h.rpcHandlers[uproto.TypeDBDeleteMail] = h.onDBDeleteMail
	h.rpcHandlers[uproto.TypeDBGetMail] = h.onDBGetMail
	h.rpcHandlers[uproto.TypeDBGetMailAttach] = h.onDBGetMailAttach
	h.rpcHandlers[uproto.TypeDBSetMailAttr] = h.onDBSetMailAttr
	h.rpcHandlers[uproto.TypeDBGetAllMailAttach] = h.onDBGetAllMailAttach
	h.rpcHandlers[uproto.TypeDBBlockPlayerMail] = h.onDBBlockPlayerMail
	h.rpcHandlers[uproto.TypeDBSendMailWholeServer] = h.onDBSendMailWholeServer
	h.protoHandlers[uproto.TypeGMSendMailWholeServer] = h.onGMSendMailWholeServer
	h.rpcHandlers[uproto.TypeDBStopMailWholeServer] = h.onDBStopMailWholeServer
}

// nextFreeMailID allocates an unused 16-bit mail ID in the given MailBox.
func nextFreeMailID(mb *uproto.MailBox) uint16 {
	used := make(map[uint16]struct{}, len(mb.Mails)+len(mb.SysMails))
	var maxID uint16
	for i := range mb.Mails {
		id := mb.Mails[i].Header.Id
		used[id] = struct{}{}
		if id > maxID {
			maxID = id
		}
	}
	for i := range mb.SysMails {
		id := mb.SysMails[i].Header.Id
		used[id] = struct{}{}
		if id > maxID {
			maxID = id
		}
	}
	cand := maxID + 1
	if cand == 0 {
		cand = 1
	}
	for i := 0; i < 65535; i++ {
		if _, ok := used[cand]; !ok && cand != 0 {
			return cand
		}
		cand++
		if cand == 0 {
			cand = 1
		}
	}
	return 1
}

// nextFreeSysMailID allocates an unused system mail ID (>= 1001) in MailBox.
func nextFreeSysMailID(mb *uproto.MailBox) uint16 {
	used := make(map[uint16]struct{}, len(mb.Mails)+len(mb.SysMails))
	var maxID uint16 = 1000
	for i := range mb.Mails {
		used[mb.Mails[i].Header.Id] = struct{}{}
	}
	for i := range mb.SysMails {
		id := mb.SysMails[i].Header.Id
		used[id] = struct{}{}
		if id > maxID {
			maxID = id
		}
	}
	cand := maxID + 1
	if cand < 1001 {
		cand = 1001
	}
	for i := 0; i < 60000; i++ {
		if _, ok := used[cand]; !ok && cand >= 1001 {
			return cand
		}
		cand++
		if cand < 1001 {
			cand = 1001
		}
	}
	return 1001
}

// findMail locates a mail by ID in either SysMails or Mails.
func findMail(mb *uproto.MailBox, id uint16) (*uproto.Mail, bool) {
	for i := range mb.Mails {
		if mb.Mails[i].Header.Id == id {
			return &mb.Mails[i], false
		}
	}
	for i := range mb.SysMails {
		if mb.SysMails[i].Header.Id == id {
			return &mb.SysMails[i], true
		}
	}
	return nil, false
}

// DeliverSystemMail inserts an in-game system mail (with optional attachments) into receiverRoleID's mailbox.
func DeliverSystemMail(st *store.Store, receiverRoleID int64, senderName, title, body string, money, bindCash, cash int64, items []uproto.RoleItem) (uint16, error) {
	var mailID uint16
	now := int32(time.Now().Unix())
	err := st.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(receiverRoleID)
		var mb uproto.MailBox
		if raw, ok, err := tx.Get("mailbox", key); err != nil {
			return err
		} else if ok {
			if err := decodeMsg(raw, &mb); err != nil {
				return err
			}
		}
		mailID = nextFreeSysMailID(&mb)
		m := uproto.Mail{
			Header: uproto.MailHeader{
				Id:         mailID,
				Sender:     0,
				SenderType: 2, // 2 = GM/System text mail
				Receiver:   int64(now),
				Title:      uproto.EncodeUTF16LE(title),
				SendTime:   now,
				Attribute:  1, // bit 0 = unread
				SenderName: uproto.EncodeUTF16LE(senderName),
			},
			Context:        uproto.EncodeUTF16LE(body),
			AttachObjs:     items,
			AttachMoney:    money,
			AttachBindCash: bindCash,
			AttachCash:     cash,
		}
		if len(m.AttachObjs) > 0 {
			m.Header.Attribute |= mailAttrAttachObj
		}
		if money > 0 {
			m.Header.Attribute |= mailAttrAttachMoney
		}
		if bindCash > 0 {
			m.Header.Attribute |= mailAttrAttachBindCash
		}
		if cash > 0 {
			m.Header.Attribute |= mailAttrAttachCash
		}
		mb.SysMails = append(mb.SysMails, m)
		mb.Timestamp = int64(now)
		return tx.Put("mailbox", key, encodeMsg(&mb))
	})
	return mailID, err
}

func clearMailAttachments(m *uproto.Mail) {
	m.AttachObjs = nil
	m.AttachMoney = 0
	m.AttachBindCash = 0
	m.AttachExp = 0
	m.AttachCash = 0
	m.Header.Attribute &^= mailAttrAttachAll
}

func mailHasAttachments(m *uproto.Mail) bool {
	return len(m.AttachObjs) > 0 || m.AttachMoney > 0 || m.AttachBindCash > 0 || m.AttachExp > 0 || m.AttachCash > 0
}

// normalizeMailHeaderTime repairs legacy stored MailHeader.Receiver values
// that held a role ID instead of a receive/read Unix timestamp.
func normalizeMailHeaderTime(hdr *uproto.MailHeader) {
	if hdr.Receiver < 1_000_000_000 && hdr.SendTime > 0 {
		hdr.Receiver = int64(hdr.SendTime)
	}
}

func emptyDeltaVdata(src *uproto.VitalRoleData) uproto.VitalRoleData {
	var acct []byte
	if len(src.Accountid) > 0 {
		acct = append([]byte(nil), src.Accountid...)
	}
	return uproto.VitalRoleData{
		Accountid:  acct,
		CashTotal:  src.CashTotal,
		CashUsed:   src.CashUsed,
		CashSerial: src.CashSerial,
		Bag: uproto.RoleBag{
			Money:    src.Bag.Money,
			BindCash: src.Bag.BindCash,
		},
	}
}

func cloneRoleItems(src []uproto.RoleItem) []uproto.RoleItem {
	if len(src) == 0 {
		return nil
	}
	out := make([]uproto.RoleItem, len(src))
	for i := range src {
		out[i] = src[i]
		if src[i].Data != nil {
			out[i].Data = append([]byte(nil), src[i].Data...)
		}
	}
	return out
}

func cloneRoleItem(it uproto.RoleItem) uproto.RoleItem {
	if it.Data != nil {
		it.Data = append([]byte(nil), it.Data...)
	}
	return it
}

func upsertDeltaItem(list *[]uproto.RoleItem, item uproto.RoleItem) {
	for i := range *list {
		if (*list)[i].Pos == item.Pos {
			(*list)[i] = item
			return
		}
	}
	*list = append(*list, item)
}

func addBindCashClamped(cur int32, add int64) int32 {
	if add <= 0 {
		return cur
	}
	sum := int64(cur) + add
	if sum > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(sum)
}

func creditMailCashAndFillVdata(tx *store.Tx, accID []byte, addCash int64, dst *uproto.VitalRoleData) {
	if len(accID) == 0 {
		return
	}
	accKey := uproto.KeyOctets(accID)
	aRaw, ok, _ := tx.Get("account", accKey)
	if !ok {
		return
	}
	var acc uproto.Account
	if decodeMsg(aRaw, &acc) != nil {
		return
	}
	if addCash > 0 {
		acc.CashSell += int32(addCash)
		_ = tx.Put("account", accKey, encodeMsg(&acc))
	}
	dst.CashTotal = accountCashTotal(&acc)
	dst.CashUsed = acc.CashUsed
	dst.CashSerial = acc.CashSerial
}

type slotDeltaKey struct {
	loc int32
	pos int32
}

// insertMailItemsIntoBag inserts attached items atomically into fullBag (stacking
// matching items up to MaxCount, then allocating free slots in [0, capacity)).
// On success, fullBag is updated, deltaBag receives only newly placed/modified
// slots for VDataEndSync, and (true, -1) is returned. On bag-full, neither bag
// is modified and (false, failedLocation) is returned.
func insertMailItemsIntoBag(fullBag, deltaBag *uproto.RoleBag, items []uproto.RoleItem) (bool, int32) {
	if len(items) == 0 {
		return true, -1
	}
	workNormal := cloneRoleItems(fullBag.NormalBackpack)
	workEquip := cloneRoleItems(fullBag.EquipBackpack)
	workServant := cloneRoleItems(fullBag.ServantBackpack)

	target := func(loc int32) (*[]uproto.RoleItem, *[]uproto.RoleItem, int) {
		switch loc {
		case 0:
			return &workNormal, &deltaBag.NormalBackpack, int(fullBag.NormalCapacity)
		case 1:
			return &workEquip, &deltaBag.EquipBackpack, int(fullBag.EquipCapacity)
		case 2:
			return &workServant, &deltaBag.ServantBackpack, int(fullBag.ServantCapacity)
		default:
			return nil, nil, 0
		}
	}

	deltas := make(map[slotDeltaKey]uproto.RoleItem, len(items))
	var deltaOrder []slotDeltaKey

	recordDelta := func(loc, pos int32, it uproto.RoleItem) {
		k := slotDeltaKey{loc: loc, pos: pos}
		if _, exists := deltas[k]; !exists {
			deltaOrder = append(deltaOrder, k)
		}
		deltas[k] = cloneRoleItem(it)
	}

	for _, rawItem := range items {
		if rawItem.TotalCount <= 0 {
			continue
		}
		workList, _, capacity := target(rawItem.Location)
		if workList == nil {
			continue
		}
		if capacity <= 0 {
			return false, rawItem.Location
		}
		slotIdx := make([]int, capacity)
		for i := range slotIdx {
			slotIdx[i] = -1
		}
		for i := range *workList {
			pos := int((*workList)[i].Pos)
			if pos >= 0 && pos < capacity {
				slotIdx[pos] = i
			}
		}

		remTotal := rawItem.TotalCount
		remMall := rawItem.MallCount
		if remMall < 0 {
			remMall = 0
		} else if remMall > remTotal {
			remMall = remTotal
		}
		maxStack := rawItem.MaxCount
		if maxStack <= 0 {
			// When template stack limit is unknown (MaxCount == 0), place the item in a single slot
			// like legacy DBGetMailAttach::DoRequest so GS MakeItemEntry applies its data_base pile_limit.
			maxStack = rawItem.TotalCount
		}

		// Legacy FetchMailAttach scans slots [0..capacity): stacks into compatible occupied
		// slots and fills empty slots in a single pass. To prefer stacking cleanly before
		// consuming empty slots, first try matching existing stacks if any? Actually scanning
		// occupied stackable slots first prevents splitting across new empty slots unnecessarily,
		// and fallback empty-slot loop guarantees placing any remainder!
		for pos := 0; pos < capacity && remTotal > 0; pos++ {
			idx := slotIdx[pos]
			if idx < 0 {
				continue
			}
			ex := &(*workList)[idx]
			if ex.Id != rawItem.Id || ex.Proctype < 0 || ex.Proctype != rawItem.Proctype ||
				ex.ExpireDate != rawItem.ExpireDate || !bytes.Equal(ex.Data, rawItem.Data) ||
				ex.MaxCount <= 0 || ex.TotalCount >= ex.MaxCount {
				continue
			}
			add := ex.MaxCount - ex.TotalCount
			if remTotal < add {
				add = remTotal
			}
			addMall := remMall
			if addMall > add {
				addMall = add
			}
			if addMall < 0 {
				addMall = 0
			}
			ex.TotalCount += add
			ex.MallCount += addMall
			remTotal -= add
			remMall -= addMall
			recordDelta(rawItem.Location, int32(pos), *ex)
		}

		for pos := 0; pos < capacity && remTotal > 0; pos++ {
			if slotIdx[pos] != -1 {
				continue
			}
			take := maxStack
			if remTotal < take {
				take = remTotal
			}
			takeMall := remMall
			if takeMall > take {
				takeMall = take
			}
			if takeMall < 0 {
				takeMall = 0
			}
			placed := cloneRoleItem(rawItem)
			placed.Pos = int32(pos)
			placed.TotalCount = take
			placed.MallCount = takeMall
			*workList = append(*workList, placed)
			slotIdx[pos] = len(*workList) - 1
			remTotal -= take
			remMall -= takeMall
			recordDelta(rawItem.Location, int32(pos), placed)
		}

		if remTotal > 0 {
			return false, rawItem.Location
		}
	}

	fullBag.NormalBackpack = workNormal
	fullBag.EquipBackpack = workEquip
	fullBag.ServantBackpack = workServant

	for _, k := range deltaOrder {
		_, deltaList, _ := target(k.loc)
		if deltaList != nil {
			upsertDeltaItem(deltaList, deltas[k])
		}
	}
	return true, -1
}

func applyVitalRoleData(tx *store.Tx, roleID int64, v *uproto.VitalRoleData) error {
	if roleID <= 0 || v == nil {
		return nil
	}
	// If bag has valid capacities, persist updated bag back to store.
	if v.Bag.NormalCapacity > 0 || len(v.Bag.NormalBackpack) > 0 || v.Bag.Money > 0 || v.Bag.BindCash > 0 {
		if err := tx.Put("bag", uproto.KeyI64(roleID), encodeMsg(&v.Bag)); err != nil {
			return err
		}
	}
	if len(v.Accountid) > 0 && (v.CashTotal > 0 || v.CashUsed > 0 || v.CashSerial > 0) {
		accKey := uproto.KeyOctets(v.Accountid)
		if aRaw, ok, err := tx.Get("account", accKey); err == nil && ok {
			var acc uproto.Account
			if decodeMsg(aRaw, &acc) == nil {
				acc.CashUsed = v.CashUsed
				acc.CashSerial = v.CashSerial
				_ = tx.Put("account", accKey, encodeMsg(&acc))
			}
		}
	}
	return nil
}

func (h *Handler) onDBSendMail(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSendMailReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBSendMailRes{Retcode: uproto.ErrDBNotFound, Vdata: emptyDeltaVdata(&req.Vdata)}
	now := h.Now()

	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		recvID := req.Mail.Header.Receiver
		if recvID <= 0 && len(req.ReceiverName) > 0 { // the client sends -1 with a typed name
			if rRaw, ok, _ := tx.Get("rolename", uproto.KeyOctets(req.ReceiverName)); ok && len(rRaw) == 8 {
				recvID = int64(binary.BigEndian.Uint64(rRaw))
			}
		}
		if recvID <= 0 {
			res.Retcode = uproto.ErrInvalidRole
			return nil
		}
		recvKey := uproto.KeyI64(recvID)
		baseRaw, ok, _ := tx.Get("base", recvKey)
		if !ok {
			return nil
		}
		player := req.Mail.Header.SenderType == 0 && req.Mail.Header.Sender > 0
		if player && blacklisted(tx, recvID, req.Mail.Header.Sender) {
			res.Retcode = errMailBlacklisted
			return nil
		}

		var mb uproto.MailBox
		if mRaw, ok, err := tx.Get("mailbox", recvKey); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return nil
		} else if ok {
			if decodeMsg(mRaw, &mb) != nil {
				res.Retcode = uproto.ErrDBDecode
				return nil
			}
		}

		if player {
			if mb.Timestamp > 0 && int64(now)-mb.Timestamp > mailInactiveSecs {
				var rb uproto.RoleBase
				if decodeMsg(baseRaw, &rb) == nil && rb.LastLoginTime > 0 && int64(now)-int64(rb.LastLoginTime) > mailInactiveSecs {
					res.Retcode = errMailInactive
					return nil
				}
			}
			if playerMails(&mb) >= maxPlayerMails {
				res.Retcode = errMailBoxFull
				return nil
			}
			if ret := payPlayerMail(tx, &req, &res.Vdata); ret != uproto.ErrSuccess {
				res.Retcode = ret
				res.Vdata = emptyDeltaVdata(&req.Vdata)
				return nil
			}
		}

		m := req.Mail
		if m.Header.SenderType == 0 && m.Header.Sender > 0 && (len(m.Header.SenderName) == 0 || len(m.Header.Title) == 0) {
			if sRaw, ok, _ := tx.Get("base", uproto.KeyI64(m.Header.Sender)); ok {
				var sb uproto.RoleBase
				if decodeMsg(sRaw, &sb) == nil && len(sb.Name) > 0 {
					if len(m.Header.SenderName) == 0 {
						m.Header.SenderName = sb.Name
					}
					if len(m.Header.Title) == 0 {
						m.Header.Title = sb.Name
					}
				}
			}
		}
		if m.Header.SendTime == 0 {
			m.Header.SendTime = now
		}
		// MailHeader.Receiver holds the receive/read Unix timestamp used by the client for expiry.
		m.Header.Receiver = int64(m.Header.SendTime)
		if m.Header.SenderType != 0 {
			for len(mb.SysMails) >= maxSysMails {
				oldest := 0
				for i := 1; i < len(mb.SysMails); i++ {
					if mb.SysMails[i].Header.SendTime < mb.SysMails[oldest].Header.SendTime {
						oldest = i
					}
				}
				mb.SysMails = append(mb.SysMails[:oldest], mb.SysMails[oldest+1:]...)
			}
			m.Header.Id = nextFreeSysMailID(&mb)
			mb.SysMails = append(mb.SysMails, m)
		} else {
			m.Header.Id = nextFreeMailID(&mb)
			mb.Mails = append(mb.Mails, m)
		}
		mailID := m.Header.Id
		mb.Timestamp = int64(now)

		if err := tx.Put("mailbox", recvKey, encodeMsg(&mb)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		if player {
			if err := applyVitalRoleData(tx, m.Header.Sender, &req.Vdata); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				res.Vdata = emptyDeltaVdata(&req.Vdata)
				return err
			}
		}
		res.Retcode = uproto.ErrSuccess
		res.MailId = mailID
		res.ReceiverRoleid = recvID
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBDeleteMail(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBDeleteMailReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.Integer{Value: uproto.ErrSuccess}
	if len(req.MailIds) == 0 {
		return encodeMsg(&res), nil
	}
	delSet := make(map[uint16]struct{}, len(req.MailIds))
	for _, id := range req.MailIds {
		delSet[id] = struct{}{}
	}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.Roleid)
		raw, ok, err := tx.Get("mailbox", key)
		if err != nil {
			res.Value = uproto.ErrDBUnknown
			return nil
		}
		if !ok {
			return nil
		}
		var mb uproto.MailBox
		if decodeMsg(raw, &mb) != nil {
			res.Value = uproto.ErrDBDecode
			return nil
		}
		keptMails := mb.Mails[:0]
		for i := range mb.Mails {
			if _, rm := delSet[mb.Mails[i].Header.Id]; !rm {
				keptMails = append(keptMails, mb.Mails[i])
			}
		}
		mb.Mails = keptMails

		keptSys := mb.SysMails[:0]
		for i := range mb.SysMails {
			if _, rm := delSet[mb.SysMails[i].Header.Id]; !rm {
				keptSys = append(keptSys, mb.SysMails[i])
			}
		}
		mb.SysMails = keptSys
		mb.Timestamp = int64(h.Now())
		if err := tx.Put("mailbox", key, encodeMsg(&mb)); err != nil {
			res.Value = uproto.ErrDBUnknown
			return err
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetMail(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.MailID
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetMailRes{Retcode: uint8(uproto.ErrDBNotFound)}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.Roleid)
		raw, ok, err := tx.Get("mailbox", key)
		if err != nil {
			res.Retcode = uint8(uproto.ErrDBUnknown)
			return nil
		}
		if !ok {
			return nil
		}
		var mb uproto.MailBox
		if decodeMsg(raw, &mb) != nil {
			res.Retcode = uint8(uproto.ErrDBDecode)
			return nil
		}
		m, _ := findMail(&mb, req.MailId)
		if m == nil {
			return nil
		}
		// Mark read and record read timestamp if unread bit was set
		if m.Header.Attribute&mailAttrUnread != 0 {
			m.Header.Attribute &^= mailAttrUnread
			m.Header.Receiver = int64(h.Now())
			mb.Timestamp = m.Header.Receiver
			_ = tx.Put("mailbox", key, encodeMsg(&mb))
		}
		mailCopy := *m
		normalizeMailHeaderTime(&mailCopy.Header)
		res.Retcode = uint8(uproto.ErrSuccess)
		res.Mail = mailCopy
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetMailAttach(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetMailAttachReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetMailAttachRes{Retcode: uproto.ErrDBNotFound, Vdata: emptyDeltaVdata(&req.Vdata)}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.MailId.Roleid)
		raw, ok, err := tx.Get("mailbox", key)
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return nil
		}
		if !ok {
			return nil
		}
		var mb uproto.MailBox
		if decodeMsg(raw, &mb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		m, _ := findMail(&mb, req.MailId.MailId)
		if m == nil {
			return nil
		}
		if len(m.AttachObjs) > 0 {
			if inserted, fullLoc := insertMailItemsIntoBag(&req.Vdata.Bag, &res.Vdata.Bag, m.AttachObjs); !inserted {
				res.Retcode = mailBagFullRetcode(fullLoc)
				res.Vdata = emptyDeltaVdata(&req.Vdata)
				return nil
			}
		}

		req.Vdata.Bag.Money += m.AttachMoney
		req.Vdata.Bag.BindCash = addBindCashClamped(req.Vdata.Bag.BindCash, m.AttachBindCash)
		res.Vdata.Bag.Money = req.Vdata.Bag.Money
		res.Vdata.Bag.BindCash = req.Vdata.Bag.BindCash
		now := int64(h.Now())
		if rep, ok := mailReputation(m); ok { // mail_reputation.go
			res.ReputationInfo = rep
		} else {
			res.Exp = m.AttachExp
		}
		attachCash := m.AttachCash

		clearMailAttachments(m)
		m.Header.Attribute &^= mailAttrUnread
		m.Header.Receiver = now
		res.NewReceiver = now
		mb.Timestamp = now
		if err := tx.Put("mailbox", key, encodeMsg(&mb)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		if err := applyVitalRoleData(tx, req.MailId.Roleid, &req.Vdata); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		creditMailCashAndFillVdata(tx, req.Vdata.Accountid, attachCash, &res.Vdata)
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBSetMailAttr(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSetMailAttrReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBSetMailAttrRes{Retcode: uproto.ErrDBNotFound}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.MailId.Roleid)
		raw, ok, err := tx.Get("mailbox", key)
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return nil
		}
		if !ok {
			return nil
		}
		var mb uproto.MailBox
		if decodeMsg(raw, &mb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		m, _ := findMail(&mb, req.MailId.MailId)
		if m == nil {
			return nil
		}
		bit := uint8(1 << (req.AttrType & 7))
		if req.AttrValue != 0 {
			m.Header.Attribute |= bit
		} else {
			m.Header.Attribute &^= bit
		}
		if err := tx.Put("mailbox", key, encodeMsg(&mb)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetAllMailAttach(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetAllMailAttachReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetAllMailAttachRes{Retcode: uproto.ErrSuccess, Vdata: emptyDeltaVdata(&req.Vdata)}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.Roleid)
		raw, ok, err := tx.Get("mailbox", key)
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return nil
		}
		if !ok {
			return nil
		}
		var mb uproto.MailBox
		if decodeMsg(raw, &mb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		var totalCash int64
		var bagFull bool
		var fullLoc int32
		claimTime := int64(h.Now())
		claimSlice := func(mails []uproto.Mail, isSys bool) {
			for i := range mails {
				m := &mails[i]
				if !mailHasAttachments(m) {
					continue
				}
				if len(m.AttachObjs) > 0 {
					if inserted, loc := insertMailItemsIntoBag(&req.Vdata.Bag, &res.Vdata.Bag, m.AttachObjs); !inserted {
						if !bagFull {
							bagFull = true
							fullLoc = loc
						}
						continue
					}
				}
				req.Vdata.Bag.Money += m.AttachMoney
				req.Vdata.Bag.BindCash = addBindCashClamped(req.Vdata.Bag.BindCash, m.AttachBindCash)
				if rep, ok := mailReputation(m); ok { // mail_reputation.go
					res.Reputations = append(res.Reputations, rep)
				} else {
					res.Exp += m.AttachExp
				}
				totalCash += m.AttachCash
				res.MailIds = append(res.MailIds, m.Header.Id)
				clearMailAttachments(m)
				m.Header.Attribute &^= mailAttrUnread
				m.Header.Receiver = claimTime
				if isSys {
					res.GmMailHeaders = append(res.GmMailHeaders, m.Header)
				}
			}
		}
		claimSlice(mb.Mails, false)
		claimSlice(mb.SysMails, true)

		res.Vdata.Bag.Money = req.Vdata.Bag.Money
		res.Vdata.Bag.BindCash = req.Vdata.Bag.BindCash

		if len(res.MailIds) > 0 {
			mb.Timestamp = int64(h.Now())
			if err := tx.Put("mailbox", key, encodeMsg(&mb)); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
			if err := applyVitalRoleData(tx, req.Roleid, &req.Vdata); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return err
			}
		}
		creditMailCashAndFillVdata(tx, req.Vdata.Accountid, totalCash, &res.Vdata)
		if bagFull {
			res.Retcode = mailBagFullRetcode(fullLoc)
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBBlockPlayerMail(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBBlockPlayerMailReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBBlockPlayerMailRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(req.Roleid)
		raw, ok, err := tx.Get("mailbox", key)
		if err != nil || !ok {
			return nil
		}
		var mb uproto.MailBox
		if decodeMsg(raw, &mb) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		kept := mb.Mails[:0]
		for i := range mb.Mails {
			if mb.Mails[i].Header.Sender == req.TargetRoleid {
				res.MailIds = append(res.MailIds, mb.Mails[i].Header.Id)
			} else {
				kept = append(kept, mb.Mails[i])
			}
		}
		if len(res.MailIds) > 0 {
			mb.Mails = kept
			_ = tx.Put("mailbox", key, encodeMsg(&mb))
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) deliverMailWholeServer(tx *store.Tx, baseMail uproto.Mail, levelMin, levelMax uint8, startRoleID int64, limit int) ([]uproto.MailID, int64, error) {
	var sent []uproto.MailID
	var nextID int64
	now := h.Now()
	err := tx.Walk("base", func(k, v []byte) error {
		if len(k) != 8 {
			return nil
		}
		rid := int64(binary.BigEndian.Uint64(k))
		if rid == 0 || rid < 0x10000 || rid < startRoleID {
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(v, &rb) != nil {
			return nil
		}
		if rb.Status == uproto.BaseStatusDeleted {
			return nil
		}
		if levelMin > 0 || levelMax > 0 {
			var rd uproto.RoleDetail
			if dRaw, ok, _ := tx.Get("detail", k); !ok || decodeMsg(dRaw, &rd) != nil {
				return nil
			}
			if (levelMin > 0 && rd.Level < levelMin) || (levelMax > 0 && rd.Level > levelMax) {
				return nil
			}
		}
		if limit > 0 && len(sent) >= limit {
			if nextID == 0 {
				nextID = rid
			}
			return nil
		}
		var mb uproto.MailBox
		if mRaw, ok, _ := tx.Get("mailbox", k); ok {
			_ = decodeMsg(mRaw, &mb)
		}
		mid := nextFreeSysMailID(&mb)
		m := baseMail
		m.Header.Id = mid
		if m.Header.SenderType == 0 {
			m.Header.SenderType = 2
		}
		if m.Header.SendTime == 0 {
			m.Header.SendTime = now
		}
		m.Header.Receiver = int64(m.Header.SendTime)
		mb.SysMails = append(mb.SysMails, m)
		mb.Timestamp = int64(now)
		if err := tx.Put("mailbox", k, encodeMsg(&mb)); err != nil {
			return err
		}
		sent = append(sent, uproto.MailID{Roleid: rid, MailId: mid})
		return nil
	})
	return sent, nextID, err
}

func (h *Handler) onDBSendMailWholeServer(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSendMailWholeServerReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBSendMailWholeServerRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		sent, nextID, err := h.deliverMailWholeServer(tx, req.MailInfo, req.LevelMin, req.LevelMax, req.Roleid, 200)
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		res.MailIds = sent
		res.NextRoleid = nextID
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onGMSendMailWholeServer(_ gnetsrv.Session, payload []byte) error {
	var p uproto.GMSendMailWholeServer
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	now := h.Now()
	return h.Store.WriteTx(func(tx *store.Tx) error {
		if len(p.Roleids) > 0 {
			for _, rid := range p.Roleids {
				k := uproto.KeyI64(rid)
				var mb uproto.MailBox
				if mRaw, ok, _ := tx.Get("mailbox", k); ok {
					_ = decodeMsg(mRaw, &mb)
				}
				m := p.MailInfo
				m.Header.Id = nextFreeSysMailID(&mb)
				if m.Header.SenderType == 0 {
					m.Header.SenderType = 2
				}
				if m.Header.SendTime == 0 {
					m.Header.SendTime = now
				}
				m.Header.Receiver = int64(m.Header.SendTime)
				mb.SysMails = append(mb.SysMails, m)
				mb.Timestamp = int64(now)
				if err := tx.Put("mailbox", k, encodeMsg(&mb)); err != nil {
					return err
				}
			}
			return nil
		}
		_, _, err := h.deliverMailWholeServer(tx, p.MailInfo, p.LevelMin, p.LevelMax, 0, 0)
		return err
	})
}

func (h *Handler) onDBStopMailWholeServer(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBStopMailWholeServerReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	return encodeMsg(&uproto.DBStopMailWholeServerRes{Retcode: uproto.ErrSuccess}), nil
}

// ErrMailboxFull is returned by DeliverMail when the receiver has too many mails
// (IWEB answers "mbox full" then, as the original).
var ErrMailboxFull = errors.New("mbox full")

// ErrNoRole is returned by DeliverMail when the receiver does not exist.
var ErrNoRole = errors.New("invalid char")

// DeliverMail stores a ready system mail (SenderType != 0) in a role's mailbox.
// limit > 0 refuses when the mailbox already holds that many mails.
// The mail id and send time are set here; attachment flags follow the attachments.
func DeliverMail(st *store.Store, roleID int64, m uproto.Mail, limit int) (uint16, error) {
	var mailID uint16
	now := int32(time.Now().Unix())
	err := st.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(roleID)
		if _, ok, err := tx.Get("base", key); err != nil {
			return err
		} else if !ok {
			return ErrNoRole
		}
		var mb uproto.MailBox
		if raw, ok, err := tx.Get("mailbox", key); err != nil {
			return err
		} else if ok {
			if err := decodeMsg(raw, &mb); err != nil {
				return err
			}
		}
		if limit > 0 && len(mb.Mails)+len(mb.SysMails) >= limit {
			return ErrMailboxFull
		}
		if m.Header.SenderType == 0 {
			m.Header.SenderType = 2
		}
		mailID = nextFreeSysMailID(&mb)
		m.Header.Id = mailID
		m.Header.SendTime = now
		m.Header.Receiver = int64(now)
		rep := m.Header.Attribute & mailAttrAttachRep // IWEB reputation mail (mail_reputation.go)
		m.Header.Attribute = 1 | rep                  // unread
		if len(m.AttachObjs) > 0 {
			m.Header.Attribute |= mailAttrAttachObj
		}
		if m.AttachMoney > 0 {
			m.Header.Attribute |= mailAttrAttachMoney
		}
		if m.AttachBindCash > 0 {
			m.Header.Attribute |= mailAttrAttachBindCash
		}
		if m.AttachExp > 0 && rep == 0 {
			m.Header.Attribute |= mailAttrAttachExp
		}
		if m.AttachCash > 0 {
			m.Header.Attribute |= mailAttrAttachCash
		}
		mb.SysMails = append(mb.SysMails, m)
		mb.Timestamp = int64(now)
		return tx.Put("mailbox", key, encodeMsg(&mb))
	})
	return mailID, err
}
