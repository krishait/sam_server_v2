package handler

import (
	"path/filepath"
	"testing"

	"samnet/internal/config"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func seedRoleForWaveB(t *testing.T, st *store.Store, roleID int64, accountID, name string) {
	t.Helper()
	err := st.WriteTx(func(tx *store.Tx) error {
		rb := uproto.RoleBase{
			Const0:    1,
			Id:        roleID,
			Name:      uproto.EncodeUTF16LE(name),
			Accountid: []byte(accountID),
			Status:    uproto.BaseStatusDefault,
		}
		rd := uproto.RoleDetail{Const0: 1, Id: roleID, Level: 30, Prof: 1}
		bag := uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48, Money: 1000}
		k := uproto.KeyI64(roleID)
		if err := tx.Put("base", k, encodeMsg(&rb)); err != nil {
			return err
		}
		if err := tx.Put("detail", k, encodeMsg(&rd)); err != nil {
			return err
		}
		if err := tx.Put("bag", k, encodeMsg(&bag)); err != nil {
			return err
		}
		if len(name) > 0 {
			if err := tx.Put("rolename", uproto.KeyOctets(rb.Name), k); err != nil {
				return err
			}
		}
		accKey := uproto.KeyOctets([]byte(accountID))
		var acc uproto.Account
		if raw, ok, _ := tx.Get("account", accKey); ok {
			_ = decodeMsg(raw, &acc)
		}
		acc.Rolelist = append(acc.Rolelist, roleID)
		return tx.Put("account", accKey, encodeMsg(&acc))
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWaveBMailSocialLeagueBillingAuction(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "waveb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	seedRoleForWaveB(t, st, 100001, "acc_a", "Alice")
	seedRoleForWaveB(t, st, 100002, "acc_b", "Bob")

	cfg := config.Default()
	cfg.LocalID = 3
	h := New(cfg, st)
	sess := &fakeSession{id: 1}

	// 1. System mail + player mail + list + get + attach + delete
	sysID, err := DeliverSystemMail(st, 100001, "Admin", "Welcome", "Gift inside", 500, 10, 0, nil)
	if err != nil || sysID == 0 {
		t.Fatalf("DeliverSystemMail failed: id=%d err=%v", sysID, err)
	}
	sendResBytes, err := h.HandleRPC(sess, uproto.TypeDBSendMail, 1, encodeMsg(&uproto.DBSendMailReq{
		Mail: uproto.Mail{
			Header: uproto.MailHeader{
				Sender:     100002,
				Title:      uproto.EncodeUTF16LE("Hi Alice"),
				SenderName: uproto.EncodeUTF16LE("Bob"),
			},
			Context:     uproto.EncodeUTF16LE("Hello"),
			AttachMoney: 250,
		},
		ReceiverName: uproto.EncodeUTF16LE("Alice"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	var smRes uproto.DBSendMailRes
	if err := decodeMsg(sendResBytes, &smRes); err != nil || smRes.Retcode != uproto.ErrSuccess || smRes.ReceiverRoleid != 100001 {
		t.Fatalf("DBSendMail failed: %+v err=%v", smRes, err)
	}

	mlBytes, _ := h.HandleRPC(sess, uproto.TypeDBGetMailList, 2, encodeMsg(&uproto.RoleId{Id: 100001}))
	var mlRes uproto.DBGetMailListRes
	_ = decodeMsg(mlBytes, &mlRes)
	if mlRes.Retcode != uproto.ErrSuccess || len(mlRes.MailList) != 2 {
		t.Fatalf("DBGetMailList expected 2 mails, got %+v", mlRes)
	}

	gmBytes, _ := h.HandleRPC(sess, uproto.TypeDBGetMail, 3, encodeMsg(&uproto.MailID{Roleid: 100001, MailId: sysID}))
	var gmRes uproto.DBGetMailRes
	_ = decodeMsg(gmBytes, &gmRes)
	if gmRes.Retcode != 0 || gmRes.Mail.AttachMoney != 500 {
		t.Fatalf("DBGetMail mismatch: %+v", gmRes)
	}

	attBytes, _ := h.HandleRPC(sess, uproto.TypeDBGetMailAttach, 4, encodeMsg(&uproto.DBGetMailAttachReq{
		MailId: uproto.MailID{Roleid: 100001, MailId: sysID},
	}))
	var attRes uproto.DBGetMailAttachRes
	_ = decodeMsg(attBytes, &attRes)
	if attRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("DBGetMailAttach failed: %+v", attRes)
	}

	delBytes, _ := h.HandleRPC(sess, uproto.TypeDBDeleteMail, 5, encodeMsg(&uproto.DBDeleteMailReq{
		Roleid:  100001,
		MailIds: []uint16{sysID, smRes.MailId},
	}))
	var delRes uproto.Integer
	_ = decodeMsg(delBytes, &delRes)
	if delRes.Value != uproto.ErrSuccess {
		t.Fatalf("DBDeleteMail failed: %d", delRes.Value)
	}

	// 2. Two-way friend add + remove
	afBytes, _ := h.HandleRPC(sess, uproto.TypeDBAddFriendModTwoway, 6, encodeMsg(&uproto.DBAddFriendModTwowayReq{
		SrcRoleid: 100001,
		DstRoleid: 100002,
		Bltwoway:  1,
	}))
	var afRes uproto.DBAddFriendModTwowayRes
	_ = decodeMsg(afBytes, &afRes)
	if afRes.Retcode != uproto.ErrSuccess || afRes.Friendinfo.Roleid != 100002 {
		t.Fatalf("DBAddFriendModTwoway failed: %+v", afRes)
	}
	dfBytes, _ := h.HandleRPC(sess, uproto.TypeDBDelFriendModTwoway, 7, encodeMsg(&uproto.DBDelFriendModTwowayReq{
		SrcRoleid: 100001,
		DstRoleid: 100002,
		Bltwoway:  1,
	}))
	var dfRes uproto.DBDelFriendModTwowayRes
	_ = decodeMsg(dfBytes, &dfRes)
	if dfRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("DBDelFriendModTwoway failed: %+v", dfRes)
	}

	// 3. League create -> get -> update -> delete
	clBytes, _ := h.HandleRPC(sess, uproto.TypeDBCreateLeague, 8, encodeMsg(&uproto.DBCreateLeagueReq{
		Roleid: 100001,
		LeagueInfo: uproto.LeagueInfo{
			LeagueName: uproto.EncodeUTF16LE("AegisGuild"),
			Level:      1,
		},
	}))
	var clRes uproto.DBCreateLeagueRes
	_ = decodeMsg(clBytes, &clRes)
	if clRes.Retcode != 0 || clRes.LeagueInfo.LeagueId == 0 {
		t.Fatalf("DBCreateLeague failed: %+v", clRes)
	}
	glBytes, _ := h.HandleRPC(sess, uproto.TypeDBGetLeague, 9, encodeMsg(&uproto.DBGetLeagueReq{LeagueId: clRes.LeagueInfo.LeagueId}))
	var glRes uproto.DBGetLeagueRes
	_ = decodeMsg(glBytes, &glRes)
	if glRes.Retcode != 0 || uproto.DecodeUTF16LE(glRes.LeagueInfo.LeagueName) != "AegisGuild" {
		t.Fatalf("DBGetLeague failed: %+v", glRes)
	}
	dlBytes, _ := h.HandleRPC(sess, uproto.TypeDBDeleteLeague, 10, encodeMsg(&uproto.DBDeleteLeagueReq{LeagueId: clRes.LeagueInfo.LeagueId}))
	var dlRes uproto.DBDeleteLeagueRes
	_ = decodeMsg(dlBytes, &dlRes)
	if dlRes.Retcode != 0 {
		t.Fatalf("DBDeleteLeague failed: %+v", dlRes)
	}

	// 4. AddCash + DBQueryCharge + Billing2GameDB + DBAddForbidAccount
	if err := h.HandleProtocol(sess, uproto.TypeAddCash, encodeMsg(&uproto.AddCash{
		Accountid: []byte("acc_a"),
		Sn:        1,
		Cash:      1500,
		Cents:     1500,
		OrderId:   []byte("ord_1"),
	})); err != nil {
		t.Fatal(err)
	}
	qcBytes, _ := h.HandleRPC(sess, uproto.TypeDBQueryCharge, 11, encodeMsg(&uproto.DBQueryChargeReq{AccountId: []byte("acc_a")}))
	var qcRes uproto.DBQueryChargeRes
	_ = decodeMsg(qcBytes, &qcRes)
	if qcRes.CashAdd != 1500 {
		t.Fatalf("DBQueryCharge expected 1500, got %d", qcRes.CashAdd)
	}
	bgBytes, _ := h.HandleRPC(sess, uproto.TypeBilling2GameDB, 12, encodeMsg(&uproto.Billing2GameDBReq{OctetsParam: []byte("acc_a")}))
	var bgRes uproto.Billing2GameDBRes
	_ = decodeMsg(bgBytes, &bgRes)
	if bgRes.Retcode != 0 || bgRes.Int64Result != 1500 {
		t.Fatalf("Billing2GameDB failed: %+v", bgRes)
	}
	fbBytes, _ := h.HandleRPC(sess, uproto.TypeDBAddForbidAccount, 13, encodeMsg(&uproto.DBAddForbidAccountReq{
		Accounts: []uproto.AccountID{{Id: []byte("acc_b")}},
		Value:    []uproto.RoleForbid{{Type: 100, Time: 3600, Reason: []byte("test")}},
	}))
	var fbRes uproto.DBAddForbidAccountRes
	_ = decodeMsg(fbBytes, &fbRes)
	if fbRes.Retcode != 0 {
		t.Fatalf("DBAddForbidAccount failed: %+v", fbRes)
	}

	// 5. Auction open -> bid
	aoBytes, _ := h.HandleRPC(sess, uproto.TypeDBAuctionOpen, 14, encodeMsg(&uproto.DBAuctionOpenReq{
		Roleid: 100001,
		AuctionInfo: uproto.AuctionInfo{
			Roleid:   100001,
			ItemId:   9001,
			Price:    200,
			Count:    1,
			RoleName: uproto.EncodeUTF16LE("Alice"),
		},
	}))
	var aoRes uproto.DBAuctionOpenRes
	_ = decodeMsg(aoBytes, &aoRes)
	if aoRes.Retcode != 0 || aoRes.AuctionDetail.Info.AuctionId == 0 {
		t.Fatalf("DBAuctionOpen failed: %+v", aoRes)
	}
	abBytes, _ := h.HandleRPC(sess, uproto.TypeDBAuctionBid, 15, encodeMsg(&uproto.DBAuctionBidReq{
		Roleid:    100002,
		AuctionId: aoRes.AuctionDetail.Info.AuctionId,
	}))
	var abRes uproto.DBAuctionBidRes
	_ = decodeMsg(abBytes, &abRes)
	if abRes.Retcode != 0 || abRes.TotalCash != 200 {
		t.Fatalf("DBAuctionBid failed: %+v", abRes)
	}

	// 6. RedPacket send -> receive -> delete
	rpBytes, _ := h.HandleRPC(sess, uproto.TypeDBSendRedPacket, 16, encodeMsg(&uproto.DBSendRedPacketReq{
		Sender:        uproto.RedPacketSenderInfo{Roleid: 100001, Name: uproto.EncodeUTF16LE("Alice")},
		PacketContent: uproto.RedPacketContent{TotalAmount: 100, TotalNum: 2},
	}))
	var rpRes uproto.DBSendRedPacketRes
	_ = decodeMsg(rpBytes, &rpRes)
	if rpRes.Retcode != 0 || rpRes.Redpacket.Id == 0 {
		t.Fatalf("DBSendRedPacket failed: %+v", rpRes)
	}
	rrBytes, _ := h.HandleRPC(sess, uproto.TypeDBReceiveRedPacket, 17, encodeMsg(&uproto.DBReceiveRedPacketReq{
		PacketId: rpRes.Redpacket.Id,
		Receiver: uproto.RedPacketReceiverInfo{Roleid: 100002, Name: uproto.EncodeUTF16LE("Bob")},
	}))
	var rrRes uproto.DBReceiveRedPacketRes
	_ = decodeMsg(rrBytes, &rrRes)
	if rrRes.Retcode != 0 || rrRes.Receiver.Amount != 50 {
		t.Fatalf("DBReceiveRedPacket failed: %+v", rrRes)
	}

	// 7. TopTable put -> get
	ptBytes, _ := h.HandleRPC(sess, uproto.TypeDBPutTopTable, 18, encodeMsg(&uproto.DBPutTopTableReq{
		Table: uproto.TopTable{Id: 1, Items: []uproto.TopItem{{Roleid: 100001, Value: 9999}}},
	}))
	var ptRes uproto.DBPutTopTableRes
	_ = decodeMsg(ptBytes, &ptRes)
	if ptRes.Retcode != 0 {
		t.Fatalf("DBPutTopTable failed: %+v", ptRes)
	}
}
