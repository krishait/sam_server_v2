package handler

import (
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// Mail from player to player (original db DBSendMail::DoRequest, sender type 0):
// the item leaves the bag of the sender together with the fee, in the same
// transaction that puts the mail into the mailbox.

const (
	errMailBoxFull     int32 = 0x132 // 306: no free mail id for the receiver
	errMailInactive    int32 = 0x130 // 304: receiver mailbox & login inactive > 30 days
	errMailBlacklisted int32 = 0x152 // 338: the receiver has blocked the sender
	errMailItemBound   int32 = 0x153 // 339: the item cannot be mailed

	maxPlayerMails   = 100 // MailHelper::AllocMailID, sender type 0
	maxSysMails      = 99
	mailInactiveSecs = 30 * 86400

	itemBound        = 0x10
	itemNoMail       = 0x12 // bound in one of the two ways
	itemNoSplitProct = -0x80000000
)

func blacklisted(tx *store.Tx, roleID, target int64) bool {
	raw, ok, _ := tx.Get("friends", uproto.KeyI64(roleID))
	if !ok {
		return false
	}
	var fl uproto.FriendList
	if decodeMsg(raw, &fl) != nil {
		return false
	}
	for i := range fl.Blacklist {
		if fl.Blacklist[i].Roleid == target {
			return true
		}
	}
	return false
}

func playerMails(mb *uproto.MailBox) (n int) {
	for i := range mb.Mails {
		if mb.Mails[i].Header.SenderType == 0 {
			n++
		}
	}
	return n
}

// payPlayerMail takes the fee and the attached items out of req.Vdata, writes
// the changed slots to delta and puts the real items into the mail (the
// request only names place, position and count). A refusal leaves nothing to
// save: the caller drops the request.
func payPlayerMail(tx *store.Tx, req *uproto.DBSendMailReq, delta *uproto.VitalRoleData) int32 {
	bag := &req.Vdata.Bag
	asked := req.Mail.AttachObjs
	req.Mail.AttachObjs = nil
	attached := req.Mail.Header.Attribute&mailAttrAttachObj != 0
	req.Mail.Header.Attribute &^= mailAttrAttachObj
	if req.Cost <= 0 && !attached {
		return uproto.ErrSuccess
	}
	if req.Cost < 0 || !homeBagTimestampOK(tx, req.Mail.Header.Sender, &req.Vdata) || bag.Money < int64(req.Cost) {
		return uproto.ErrDBVerifyFailed
	}
	if attached {
		for _, a := range asked {
			list, changed := backpackForLocation(bag, a.Location), backpackForLocation(&delta.Bag, a.Location)
			if list == nil {
				return uproto.ErrDBVerifyFailed
			}
			at := -1
			for i := range *list {
				if (*list)[i].Pos == a.Pos {
					at = i
					break
				}
			}
			if at < 0 || a.TotalCount <= 0 || a.TotalCount > (*list)[at].TotalCount {
				return uproto.ErrDBVerifyFailed
			}
			src := &(*list)[at]
			if src.Proctype&itemNoMail != 0 || src.Proctype&itemNoSplitProct != 0 && a.TotalCount != src.TotalCount {
				return errMailItemBound
			}
			it := cloneRoleItem(*src)
			it.Location, it.TotalCount = a.Location, a.TotalCount
			it.MallCount = max(0, min(it.MallCount, a.TotalCount))
			it.Proctype |= itemBound // the receiver cannot pass it on
			req.Mail.AttachObjs = append(req.Mail.AttachObjs, it)

			src.TotalCount -= it.TotalCount
			src.MallCount = max(0, src.MallCount-it.MallCount)
			upsertDeltaItem(changed, cloneRoleItem(*src))
			if src.TotalCount == 0 {
				*list = append((*list)[:at], (*list)[at+1:]...)
			}
		}
		if len(req.Mail.AttachObjs) == 0 {
			return uproto.ErrDBVerifyFailed
		}
		req.Mail.Header.Attribute |= mailAttrAttachObj
	}
	bag.Money -= int64(req.Cost)
	delta.Bag.Money = bag.Money
	delta.Bag.BindCash = bag.BindCash
	delta.Bag.DbSaveCounter = bag.DbSaveCounter
	return uproto.ErrSuccess
}
