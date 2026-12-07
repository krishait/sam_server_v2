package handler

import (
	"testing"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

func TestMailReputationAttach(t *testing.T) {
	st, h, sess := openMailTestHandler(t)
	rep := uproto.Mail{Header: uproto.MailHeader{Attribute: mailAttrAttachRep}, AttachExp: 7<<32 | 30}
	id1, err := DeliverMail(st, 100001, rep, 0)
	if err != nil {
		t.Fatal(err)
	}
	id2, _ := DeliverMail(st, 100001, uproto.Mail{AttachExp: 500}, 0)
	id3, _ := DeliverMail(st, 100001, rep, 0)

	var mb uproto.MailBox
	_ = st.ReadTx(func(tx *store.Tx) error {
		raw, _, _ := tx.Get("mailbox", uproto.KeyI64(100001))
		return decodeMsg(raw, &mb)
	})
	if a := mb.SysMails[0].Header.Attribute; a&mailAttrAttachRep == 0 || a&mailAttrAttachExp != 0 {
		t.Fatalf("reputation mail attribute %#x", a)
	}

	raw, err := h.HandleRPC(sess, uproto.TypeDBGetMailAttach, 40, encodeMsg(&uproto.DBGetMailAttachReq{
		MailId: uproto.MailID{Roleid: 100001, MailId: id1},
		Vdata:  uproto.VitalRoleData{Accountid: []byte("acc_mail"), Bag: uproto.RoleBag{NormalCapacity: 10}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var res uproto.DBGetMailAttachRes
	if decodeMsg(raw, &res) != nil || res.Retcode != 0 || res.Exp != 0 ||
		res.ReputationInfo != (uproto.ReputationInfo{ReputationId: 7, Reputation: 30}) {
		t.Fatalf("single attach %+v", res)
	}

	raw, err = h.HandleRPC(sess, uproto.TypeDBGetAllMailAttach, 41, encodeMsg(&uproto.DBGetAllMailAttachReq{
		Roleid: 100001,
		Vdata:  uproto.VitalRoleData{Accountid: []byte("acc_mail"), Bag: uproto.RoleBag{NormalCapacity: 10}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var all uproto.DBGetAllMailAttachRes
	if decodeMsg(raw, &all) != nil || all.Exp != 500 || len(all.Reputations) != 1 ||
		all.Reputations[0] != (uproto.ReputationInfo{ReputationId: 7, Reputation: 30}) {
		t.Fatalf("all attach %+v (mails %d %d)", all, id2, id3)
	}
}
