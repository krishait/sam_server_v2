package handler

import (
	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func (h *Handler) registerSocialMin() {
	h.rpcHandlers[uproto.TypeDBGetMailList] = h.onDBGetMailList
	h.rpcHandlers[uproto.TypeDBSpreadGet] = h.onDBSpreadGet
}

func (h *Handler) onDBGetMailList(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.RoleId
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBGetMailListRes{Retcode: uproto.ErrSuccess}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("mailbox", uproto.KeyI64(req.Id))
		if err != nil {
			res.Retcode = uproto.ErrDBUnknown
			return nil
		}
		if !ok {
			return nil
		}
		var mb uproto.MailBox
		if err := decodeMsg(v, &mb); err != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		for i := range mb.Mails {
			hdr := mb.Mails[i].Header
			normalizeMailHeaderTime(&hdr)
			res.MailList = append(res.MailList, hdr)
		}
		for i := range mb.SysMails {
			hdr := mb.SysMails[i].Header
			if isSellerAuctionMail(hdr) {
				continue
			}
			normalizeMailHeaderTime(&hdr)
			res.MailList = append(res.MailList, hdr)
		}
		return nil
	})
	return encodeMsg(&res), nil
}

func (h *Handler) onDBSpreadGet(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBSpreadGetReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBSpreadGetRes{Retcode: uint32(uproto.ErrDBNotFound)}
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		v, ok, err := tx.Get("spread", uproto.KeyI64(req.Roleid))
		if err != nil {
			res.Retcode = uint32(uproto.ErrDBUnknown)
			return nil
		}
		if !ok {
			return nil
		}
		if err := decodeMsg(v, &res.Spread); err != nil {
			res.Retcode = uint32(uproto.ErrDBDecode)
			return nil
		}
		res.Retcode = uint32(uproto.ErrSuccess)
		return nil
	})
	return encodeMsg(&res), nil
}
