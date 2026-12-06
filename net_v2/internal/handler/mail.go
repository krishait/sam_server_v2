package handler

import (
	"encoding/binary"
	"time"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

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
				Receiver:   int64(now) + 30*86400, // SysMails store expiry unix timestamp in Receiver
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
		if len(m.AttachObjs) > 0 || money > 0 || bindCash > 0 || cash > 0 {
			m.Header.Attribute |= 0x02 // has attachment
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
	m.Header.Attribute &^= 0x02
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
	res := uproto.DBSendMailRes{Retcode: uproto.ErrDBNotFound, Vdata: req.Vdata}
	now := h.Now()

	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		recvID := req.Mail.Header.Receiver
		if recvID == 0 && len(req.ReceiverName) > 0 {
			if rRaw, ok, _ := tx.Get("rolename", uproto.KeyOctets(req.ReceiverName)); ok && len(rRaw) == 8 {
				recvID = int64(binary.BigEndian.Uint64(rRaw))
			}
		}
		if recvID == 0 {
			return nil
		}
		recvKey := uproto.KeyI64(recvID)
		if _, ok, _ := tx.Get("base", recvKey); !ok {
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

		m := req.Mail
		if m.Header.SendTime == 0 {
			m.Header.SendTime = now
		}
		if m.Header.SenderType != 0 {
			m.Header.Id = nextFreeSysMailID(&mb)
			m.Header.Receiver = int64(now) + 30*86400
			mb.SysMails = append(mb.SysMails, m)
		} else {
			m.Header.Id = nextFreeMailID(&mb)
			m.Header.Receiver = recvID
			mb.Mails = append(mb.Mails, m)
		}
		mailID := m.Header.Id
		mb.Timestamp = int64(now)

		if err := tx.Put("mailbox", recvKey, encodeMsg(&mb)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		if m.Header.Sender > 0 {
			_ = applyVitalRoleData(tx, m.Header.Sender, &req.Vdata)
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
		// Mark read if unread bit was set
		if m.Header.Attribute&0x01 != 0 {
			m.Header.Attribute &^= 0x01
			_ = tx.Put("mailbox", key, encodeMsg(&mb))
		}
		res.Retcode = uint8(uproto.ErrSuccess)
		res.Mail = *m
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBGetMailAttach(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBGetMailAttachReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetMailAttachRes{Retcode: uproto.ErrDBNotFound, Vdata: req.Vdata}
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
		res.Exp = m.AttachExp
		if m.AttachCash > 0 && len(req.Vdata.Accountid) > 0 {
			accKey := uproto.KeyOctets(req.Vdata.Accountid)
			if aRaw, ok, _ := tx.Get("account", accKey); ok {
				var acc uproto.Account
				if decodeMsg(aRaw, &acc) == nil {
					acc.CashMisc += int32(m.AttachCash)
					_ = tx.Put("account", accKey, encodeMsg(&acc))
				}
			}
		}
		clearMailAttachments(m)
		mb.Timestamp = int64(h.Now())
		if err := tx.Put("mailbox", key, encodeMsg(&mb)); err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return err
		}
		_ = applyVitalRoleData(tx, req.MailId.Roleid, &req.Vdata)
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
	res := uproto.DBGetAllMailAttachRes{Retcode: uproto.ErrSuccess, Vdata: req.Vdata}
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
		claimSlice := func(mails []uproto.Mail, isSys bool) {
			for i := range mails {
				m := &mails[i]
				hasAttach := len(m.AttachObjs) > 0 || m.AttachMoney > 0 || m.AttachBindCash > 0 || m.AttachExp > 0 || m.AttachCash > 0
				if hasAttach {
					res.Exp += m.AttachExp
					totalCash += m.AttachCash
					res.MailIds = append(res.MailIds, m.Header.Id)
					if isSys {
						res.GmMailHeaders = append(res.GmMailHeaders, m.Header)
					}
					clearMailAttachments(m)
					m.Header.Attribute &^= 0x01
				}
			}
		}
		claimSlice(mb.Mails, false)
		claimSlice(mb.SysMails, true)
		if totalCash > 0 && len(req.Vdata.Accountid) > 0 {
			accKey := uproto.KeyOctets(req.Vdata.Accountid)
			if aRaw, ok, _ := tx.Get("account", accKey); ok {
				var acc uproto.Account
				if decodeMsg(aRaw, &acc) == nil {
					acc.CashMisc += int32(totalCash)
					_ = tx.Put("account", accKey, encodeMsg(&acc))
				}
			}
		}
		if len(res.MailIds) > 0 {
			mb.Timestamp = int64(h.Now())
			_ = tx.Put("mailbox", key, encodeMsg(&mb))
		}
		_ = applyVitalRoleData(tx, req.Roleid, &req.Vdata)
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
		m.Header.Receiver = int64(now) + 30*86400
		if m.Header.SendTime == 0 {
			m.Header.SendTime = now
		}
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
				m.Header.Receiver = int64(now) + 30*86400
				if m.Header.SendTime == 0 {
					m.Header.SendTime = now
				}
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
