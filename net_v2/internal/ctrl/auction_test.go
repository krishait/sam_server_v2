package ctrl

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/config"
	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/handler"
	"samnet/internal/query"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

type auctionTestEnv struct {
	st      *store.Store
	dbSrv   *gnetsrv.Server
	qEng    *query.Engine
	qSrv    *gnetsrv.Server
	ctrl    *Server
	gate    *crossTestPeer
	gateSID uint32
	line    *crossTestPeer
	stashG  []crossTestFrame
	stashL  []crossTestFrame
}

func encodeAuctionTestProto(m gnetEncoder) []byte {
	w := gnet.NewWriter(64)
	m.Encode(w)
	return w.Bytes()
}

func startAuctionTestEnv(t *testing.T) *auctionTestEnv {
	t.Helper()

	st, err := store.Open(filepath.Join(t.TempDir(), "auction.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	getAddr := func() string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		_ = ln.Close()
		return addr
	}
	dbAddr := getAddr()
	qAddr := getAddr()

	dbCfg := config.Default()
	dbCfg.Listen = dbAddr
	dbCfg.ClusterID = 1
	dbH := handler.New(dbCfg, st)
	dbSrv := &gnetsrv.Server{Disp: dbH, MaxFrame: dbCfg.MaxFrameBytes}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dbSrv.Close() })

	qEng := query.NewEngine(18)
	qEng.SetItemNames(map[uint32]string{
		20010: "Aegis Sword",
		20011: "Solar Shield",
	})
	qH := query.NewHandler(qEng)
	qSrv := &gnetsrv.Server{Disp: qH, MaxFrame: dbCfg.MaxFrameBytes}
	if err := qSrv.Listen(qAddr); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { qSrv.Close() })

	cCfg := Config{
		ClusterID:  1,
		GameID:     1,
		CtrlListen: "127.0.0.1:0",
		LineListen: "127.0.0.1:0",
		DBAddr:     dbAddr,
		QueryAddr:  qAddr,
		TCPNoDelay: true,
	}
	srv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		stMap := qEng.Stats()
		ready, _ := stMap["ready"].(bool)
		if srv.db.Connected() && srv.query.Connected() && ready {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !srv.db.Connected() || !srv.query.Connected() {
		t.Fatalf("ctrl failed to connect db=%v query=%v", srv.db.Connected(), srv.query.Connected())
	}
	if ready, _ := qEng.Stats()["ready"].(bool); !ready {
		t.Fatalf("query engine failed to become ready")
	}

	gate := dialCrossTestPeer(t, srv.gates.Addr().String())
	_ = waitCrossProto(t, gate, uproto.TypeConfigGate)
	_ = gate.pc.SendProto(uproto.TypeConfigGateRe, &uproto.ConfigGateRe{GateVersion: 17859})

	line := dialCrossTestPeer(t, srv.lines.Addr().String())
	_ = line.pc.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{
		ID:                1,
		PlayerLimit:       3000,
		DataDataVersion:   229089,
		DataStructVersion: 1,
		TaskDataVersion:   231332,
		TaskStructVersion: 101,
	})
	_ = waitCrossProto(t, line, uproto.TypeLineRegister)

	waitDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(waitDeadline) {
		if srv.gates.Count() > 0 && srv.lines.Count() > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	var gateSID uint32
	srv.gates.mu.RLock()
	for sid := range srv.gates.gates {
		gateSID = sid
		break
	}
	srv.gates.mu.RUnlock()
	if gateSID == 0 {
		t.Fatalf("missing registered gate peer")
	}
	srv.gates.BindGateID(1, gateSID)

	return &auctionTestEnv{
		st:      st,
		dbSrv:   dbSrv,
		qEng:    qEng,
		qSrv:    qSrv,
		ctrl:    srv,
		gate:    gate,
		gateSID: gateSID,
		line:    line,
	}
}

func (e *auctionTestEnv) waitGate(t *testing.T, wantID uint32) crossTestFrame {
	t.Helper()
	return waitStashedFrame(t, e.gate, &e.stashG, wantID)
}

func (e *auctionTestEnv) waitLine(t *testing.T, wantID uint32) crossTestFrame {
	t.Helper()
	return waitStashedFrame(t, e.line, &e.stashL, wantID)
}

func waitStashedFrame(t *testing.T, p *crossTestPeer, stash *[]crossTestFrame, wantID uint32) crossTestFrame {
	t.Helper()
	for i, fr := range *stash {
		if fr.typeID == wantID {
			*stash = append((*stash)[:i], (*stash)[i+1:]...)
			return fr
		}
	}
	deadline := time.After(4 * time.Second)
	for {
		select {
		case fr := <-p.ch:
			if fr.typeID == wantID {
				return fr
			}
			*stash = append(*stash, fr)
		case <-deadline:
			t.Fatalf("timed out waiting for proto %d (stashed=%d)", wantID, len(*stash))
			return crossTestFrame{}
		}
	}
}

func seedAuctionRole(t *testing.T, e *auctionTestEnv, roleID int64, aid []byte, name string, cashAdd int32, money int64, bagItems []uproto.RoleItem) {
	t.Helper()
	if err := e.st.WriteTx(func(tx *store.Tx) error {
		acc := &uproto.Account{
			Accountname: aid,
			Rolelist:    []int64{roleID},
			CashAdd:     cashAdd,
			Status:      1,
		}
		rb := &uproto.RoleBase{
			Const0:       1,
			Id:           roleID,
			Name:         uproto.EncodeUTF16LE(name),
			Accountid:    aid,
			Gender:       1,
			Status:       uproto.BaseStatusDefault,
			SrcClusterId: 1,
		}
		rd := &uproto.RoleDetail{
			Const0: 1,
			Id:     roleID,
			Prof:   2,
			Level:  60,
		}
		bag := &uproto.RoleBag{
			NormalCapacity:  24,
			EquipCapacity:   12,
			ServantCapacity: 12,
			Money:           money,
			NormalBackpack:  bagItems,
		}
		if err := tx.Put("account", uproto.KeyOctets(aid), encodeAuctionTestProto(acc)); err != nil {
			return err
		}
		if err := tx.Put("base", uproto.KeyI64(roleID), encodeAuctionTestProto(rb)); err != nil {
			return err
		}
		if err := tx.Put("detail", uproto.KeyI64(roleID), encodeAuctionTestProto(rd)); err != nil {
			return err
		}
		return tx.Put("bag", uproto.KeyI64(roleID), encodeAuctionTestProto(bag))
	}); err != nil {
		t.Fatal(err)
	}

	c := e.ctrl.ensureCachedRole(roleID)
	if c == nil {
		t.Fatalf("ensureCachedRole(%d) returned nil", roleID)
	}
	e.ctrl.roles.SetOnline(&OnlineRole{
		RoleID:     roleID,
		AccountID:  aid,
		AccountKey: string(aid),
		GateSID:    e.gateSID,
		GateID:     1,
		UclientSid: uint32(roleID),
		LineID:     1,
		Name:       uproto.EncodeUTF16LE(name),
		Level:      60,
		VipLevel:   2,
		Gender:     1,
		Prof:       2,
	})
	e.ctrl.acct.AttachRole(aid, e.gateSID, uint32(roleID), roleID)
}

func TestAuctionHouseE2E(t *testing.T) {
	env := startAuctionTestEnv(t)

	sellerID := int64(1001)
	sellerAID := []byte("acc_seller")
	buyerID := int64(1002)
	buyerAID := []byte("acc_buyer")

	sellerBag := uproto.RoleBag{
		NormalCapacity:  24,
		EquipCapacity:   12,
		ServantCapacity: 12,
		Money:           100000,
		NormalBackpack: []uproto.RoleItem{
			{Id: 20010, Location: 0, Pos: 0, TotalCount: 5, MaxCount: 99, Data: []byte{1, 2}},
			{Id: 20011, Location: 0, Pos: 1, TotalCount: 1, MaxCount: 1, Data: []byte{3}},
		},
	}
	seedAuctionRole(t, env, sellerID, sellerAID, "SellerOne", 5000, sellerBag.Money, sellerBag.NormalBackpack)
	seedAuctionRole(t, env, buyerID, buyerAID, "BuyerTwo", 5000, 10000, nil)

	// 1. Open auction #1: split stack (2 of 5) with relative EndTime=3600 and Cost=100.
	_ = env.line.pc.SendProto(uproto.TypeGAuctionOpen, &uproto.GAuctionOpen{
		Roleid:     sellerID,
		UclientSid: uint32(sellerID),
		VipLevel:   2,
		Info: uproto.AuctionInfo{
			Roleid:       sellerID,
			ItemId:       20010,
			ItemLocation: 0,
			ItemPos:      0,
			EndTime:      3600,
			Price:        500,
			Count:        2,
			Cost:         100,
		},
		Vdata: uproto.VitalRoleData{
			Accountid: sellerAID,
			CashTotal: 5000,
			Bag:       sellerBag,
		},
	})

	vsync1 := env.waitLine(t, uproto.TypeVDataEndSync)
	var vd1 uproto.VDataEndSync
	if err := decodeProto(vsync1.payload, &vd1); err != nil {
		t.Fatal(err)
	}
	if vd1.Retcode != 0 || vd1.Vdata.Bag.Money != 99900 {
		t.Fatalf("open1 VDataEndSync ret=%d money=%d, want 0 and 99900", vd1.Retcode, vd1.Vdata.Bag.Money)
	}
	if len(vd1.Vdata.Bag.NormalBackpack) != 1 || vd1.Vdata.Bag.NormalBackpack[0].TotalCount != 3 {
		t.Fatalf("open1 delta item=%+v, want TotalCount=3", vd1.Vdata.Bag.NormalBackpack)
	}

	openReFr1 := env.waitGate(t, uproto.TypeAuctionOpenRe)
	var openRe1 uproto.AuctionOpenRe
	if err := decodeProto(openReFr1.payload, &openRe1); err != nil {
		t.Fatal(err)
	}
	if openRe1.Retcode != 0 || openRe1.AuctionDetail.Info.AuctionId == 0 {
		t.Fatalf("openRe1=%+v", openRe1)
	}
	auc1 := openRe1.AuctionDetail.Info.AuctionId
	if openRe1.AuctionDetail.Info.EndTime <= time.Now().Unix()+1800 {
		t.Fatalf("relative EndTime not normalized: %d", openRe1.AuctionDetail.Info.EndTime)
	}

	// Update sellerBag snapshot and open auction #2 (full stack count=1).
	sellerBag.Money = 99900
	sellerBag.NormalBackpack[0].TotalCount = 3
	_ = env.line.pc.SendProto(uproto.TypeGAuctionOpen, &uproto.GAuctionOpen{
		Roleid:     sellerID,
		UclientSid: uint32(sellerID),
		Info: uproto.AuctionInfo{
			Roleid:       sellerID,
			ItemId:       20011,
			ItemLocation: 0,
			ItemPos:      1,
			EndTime:      7200,
			Price:        700,
			Count:        1,
			Cost:         50,
		},
		Vdata: uproto.VitalRoleData{
			Accountid: sellerAID,
			CashTotal: 5000,
			Bag:       sellerBag,
		},
	})
	vsync2 := env.waitLine(t, uproto.TypeVDataEndSync)
	var vd2 uproto.VDataEndSync
	_ = decodeProto(vsync2.payload, &vd2)
	if vd2.Retcode != 0 || len(vd2.Vdata.Bag.NormalBackpack) != 1 || vd2.Vdata.Bag.NormalBackpack[0].TotalCount != 0 {
		t.Fatalf("open2 expected delta TotalCount=0 removal, got %+v", vd2.Vdata.Bag.NormalBackpack)
	}
	openReFr2 := env.waitGate(t, uproto.TypeAuctionOpenRe)
	var openRe2 uproto.AuctionOpenRe
	_ = decodeProto(openReFr2.payload, &openRe2)
	if openRe2.Retcode != 0 || openRe2.AuctionDetail.Info.AuctionId == 0 {
		t.Fatalf("openRe2=%+v", openRe2)
	}
	auc2 := openRe2.AuctionDetail.Info.AuctionId

	// Wait briefly until Query has processed both QueryAuctionOpen frames.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cnt, _ := env.qEng.Stats()["auctions_count"].(int)
		if cnt == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// 2. AuctionListWithFilters: item search ("Aegis") + seller search ("Seller").
	_ = env.gate.pc.SendProto(uproto.TypeAuctionListWithFilters, &uproto.AuctionListWithFilters{
		Roleid:           buyerID,
		UclientSid:       uint32(buyerID),
		Begin:            0,
		FilterMask:       0x01,
		FilterNamesubstr: uproto.EncodeUTF16LE("Aegis"),
	})
	listItemFr := env.waitGate(t, uproto.TypeAuctionListWithFiltersRe)
	var listItem uproto.AuctionListWithFiltersRe
	if err := decodeProto(listItemFr.payload, &listItem); err != nil {
		t.Fatal(err)
	}
	if listItem.Begin != 0 || listItem.Total != 1 || len(listItem.AuctionDetails) != 1 || listItem.AuctionDetails[0].Info.AuctionId != auc1 {
		t.Fatalf("item search=%+v, want 1 match (%d)", listItem, auc1)
	}

	_ = env.gate.pc.SendProto(uproto.TypeAuctionListWithFilters, &uproto.AuctionListWithFilters{
		Roleid:           buyerID,
		UclientSid:       uint32(buyerID),
		Begin:            0,
		FilterMask:       0x80,
		FilterNamesubstr: uproto.EncodeUTF16LE("Seller"),
	})
	listSellerFr := env.waitGate(t, uproto.TypeAuctionListWithFiltersRe)
	var listSeller uproto.AuctionListWithFiltersRe
	if err := decodeProto(listSellerFr.payload, &listSeller); err != nil {
		t.Fatal(err)
	}
	if listSeller.Begin != 0 || listSeller.Total != 1 || len(listSeller.AuctionDetails) != 2 {
		t.Fatalf("seller search=%+v, want 2 matches", listSeller)
	}

	// 3. AuctionGet and AuctionGetItem.
	_ = env.gate.pc.SendProto(uproto.TypeAuctionGet, &uproto.AuctionGet{
		Roleid:     buyerID,
		UclientSid: uint32(buyerID),
		AuctionId:  int64(auc1),
	})
	getReFr := env.waitGate(t, uproto.TypeAuctionGetRe)
	var getRe uproto.AuctionGetRe
	_ = decodeProto(getReFr.payload, &getRe)
	if getRe.Retcode != 0 || getRe.AuctionDetail.Info.AuctionId != auc1 {
		t.Fatalf("AuctionGetRe=%+v", getRe)
	}

	_ = env.gate.pc.SendProto(uproto.TypeAuctionGetItem, &uproto.AuctionGetItem{
		Roleid:     buyerID,
		UclientSid: uint32(buyerID),
		Ids:        []int64{int64(auc1), int64(auc2)},
	})
	getItemsFr := env.waitGate(t, uproto.TypeAuctionGetItemRe)
	var getItemsRe uproto.AuctionGetItemRe
	_ = decodeProto(getItemsFr.payload, &getItemsRe)
	if getItemsRe.Retcode != 0 || len(getItemsRe.AuctionDetails) != 2 {
		t.Fatalf("AuctionGetItemRe=%+v", getItemsRe)
	}

	// 4. Close auction #1 -> mail visible in AuctionOpenSelfShop, hidden in GetMailList.
	_ = env.gate.pc.SendProto(uproto.TypeAuctionClose, &uproto.AuctionClose{
		Roleid:     sellerID,
		AuctionId:  auc1,
		UclientSid: uint32(sellerID),
	})
	closeFr := env.waitGate(t, uproto.TypeAuctionCloseRe)
	var closeRe uproto.AuctionCloseRe
	_ = decodeProto(closeFr.payload, &closeRe)
	if closeRe.Retcode != 0 || closeRe.MailId == 0 {
		t.Fatalf("AuctionCloseRe=%+v", closeRe)
	}

	_ = env.gate.pc.SendProto(uproto.TypeAuctionOpenSelfShop, &uproto.AuctionOpenSelfShop{
		Roleid:     sellerID,
		UclientSid: uint32(sellerID),
	})
	shopFr := env.waitGate(t, uproto.TypeAuctionOpenSelfShopRe)
	var shopRe uproto.AuctionOpenSelfShopRe
	_ = decodeProto(shopFr.payload, &shopRe)
	if shopRe.Retcode != 0 || len(shopRe.AuctionDetails) != 1 || len(shopRe.AuctionMails) != 1 {
		t.Fatalf("SelfShop after close=%+v", shopRe)
	}

	_ = env.gate.pc.SendProto(uproto.TypeGetMailList, &uproto.GetMailList{
		Roleid:     sellerID,
		UclientSid: uint32(sellerID),
	})
	mailListFr := env.waitGate(t, uproto.TypeGetMailListRe)
	var mailListRe uproto.GetMailListRe
	_ = decodeProto(mailListFr.payload, &mailListRe)
	if len(mailListRe.MailList) != 0 {
		t.Fatalf("seller normal GetMailList leaked auction mail: %+v", mailListRe.MailList)
	}

	// 5. GAuctionReOpen on the closed mail at price 600.
	closedMailID := shopRe.AuctionMails[0].Header.Id
	_ = env.line.pc.SendProto(uproto.TypeGAuctionReOpen, &uproto.GAuctionReOpen{
		Roleid:     sellerID,
		UclientSid: uint32(sellerID),
		MailId:     closedMailID,
		ItemId:     20010,
		ItemCount:  2,
		Price:      600,
		EndTime:    3600,
		Cost:       0,
		Vdata: uproto.VitalRoleData{
			Accountid: sellerAID,
			CashTotal: 5000,
			Bag:       uproto.RoleBag{NormalCapacity: 24, Money: 99900},
		},
	})
	vsyncReopen := env.waitLine(t, uproto.TypeVDataEndSync)
	var vdReopen uproto.VDataEndSync
	_ = decodeProto(vsyncReopen.payload, &vdReopen)
	if vdReopen.Retcode != 0 {
		t.Fatalf("ReOpen VDataEndSync ret=%d", vdReopen.Retcode)
	}
	reopenFr := env.waitGate(t, uproto.TypeAuctionReOpenRe)
	var reopenRe uproto.AuctionReOpenRe
	_ = decodeProto(reopenFr.payload, &reopenRe)
	if reopenRe.Retcode != 0 || reopenRe.AuctionDetail.Info.AuctionId == 0 {
		t.Fatalf("AuctionReOpenRe=%+v", reopenRe)
	}
	auc3 := reopenRe.AuctionDetail.Info.AuctionId

	// 6. GAuctionBid by Buyer on auc3 (count=2 * unitPrice=600 = 1200, tax 5% = 60, seller AttachBindCash=1140).
	_ = env.line.pc.SendProto(uproto.TypeGAuctionBid, &uproto.GAuctionBid{
		Roleid:     buyerID,
		UclientSid: uint32(buyerID),
		AuctionId:  auc3,
		Vdata: uproto.VitalRoleData{
			Accountid: buyerAID,
			CashTotal: 5000,
			CashUsed:  0,
		},
	})
	vsyncBid := env.waitLine(t, uproto.TypeVDataEndSync)
	var vdBid uproto.VDataEndSync
	_ = decodeProto(vsyncBid.payload, &vdBid)
	if vdBid.Retcode != 0 || vdBid.Vdata.CashTotal != 3800 || vdBid.Vdata.CashUsed != 0 || vdBid.Vdata.Bag.BindCash != 0 {
		t.Fatalf("Bid VDataEndSync=%+v, want CashTotal=3800 CashUsed=0 BindCash=0", vdBid)
	}
	bidReFr := env.waitGate(t, uproto.TypeAuctionBidRe)
	var bidRe uproto.AuctionBidRe
	_ = decodeProto(bidReFr.payload, &bidRe)
	if bidRe.Retcode != 0 || bidRe.Info.AuctionId != auc3 {
		t.Fatalf("AuctionBidRe=%+v", bidRe)
	}
	_ = env.waitGate(t, uproto.TypeAuctionNotify)

	_ = env.gate.pc.SendProto(uproto.TypeGetMailList, &uproto.GetMailList{
		Roleid:     buyerID,
		UclientSid: uint32(buyerID),
	})
	buyerMailListFr := env.waitGate(t, uproto.TypeGetMailListRe)
	var buyerMailList uproto.GetMailListRe
	_ = decodeProto(buyerMailListFr.payload, &buyerMailList)
	if len(buyerMailList.MailList) != 1 || buyerMailList.MailList[0].Sender != 5405 || buyerMailList.MailList[0].Attribute != 0x03 {
		t.Fatalf("buyer GetMailList=%+v, want 1 purchase mail from 5405 with attr 0x03", buyerMailList.MailList)
	}

	// Seller collects blue diamonds (AttachBindCash=1140) from AuctionOpenSelfShop via GGetAuctionMailAttach.
	_ = env.gate.pc.SendProto(uproto.TypeAuctionOpenSelfShop, &uproto.AuctionOpenSelfShop{
		Roleid:     sellerID,
		UclientSid: uint32(sellerID),
	})
	shopSoldFr := env.waitGate(t, uproto.TypeAuctionOpenSelfShopRe)
	var shopSold uproto.AuctionOpenSelfShopRe
	_ = decodeProto(shopSoldFr.payload, &shopSold)
	if len(shopSold.AuctionMails) != 1 || shopSold.AuctionMails[0].AttachBindCash != 1140 || shopSold.AuctionMails[0].AttachCash != 0 || shopSold.AuctionMails[0].Header.Attribute != 0x09 {
		t.Fatalf("seller sold mail=%+v, want AttachBindCash=1140 AttachCash=0 Attr=0x09", shopSold.AuctionMails)
	}
	soldMailID := shopSold.AuctionMails[0].Header.Id

	_ = env.line.pc.SendProto(uproto.TypeGGetAuctionMailAttach, &uproto.GGetAuctionMailAttach{
		Roleid:     sellerID,
		UclientSid: uint32(sellerID),
		MailId:     soldMailID,
		Vdata: uproto.VitalRoleData{
			Accountid: sellerAID,
			CashTotal: 5000,
			Bag:       uproto.RoleBag{NormalCapacity: 24, Money: 99900},
		},
	})
	vsyncAttach := env.waitLine(t, uproto.TypeVDataEndSync)
	var vdAttach uproto.VDataEndSync
	_ = decodeProto(vsyncAttach.payload, &vdAttach)
	if vdAttach.Retcode != 0 || vdAttach.Vdata.Bag.BindCash != 1140 || vdAttach.Vdata.CashTotal != 5000 {
		t.Fatalf("GetAuctionMailAttach VDataEndSync=%+v, want BindCash=1140 CashTotal=5000", vdAttach)
	}
	attachReFr := env.waitGate(t, uproto.TypeGetAuctionMailAttachRe)
	var attachRe uproto.GetAuctionMailAttachRe
	_ = decodeProto(attachReFr.payload, &attachRe)
	if attachRe.Retcode != 0 || attachRe.HaveCash != 1 {
		t.Fatalf("GetAuctionMailAttachRe=%+v", attachRe)
	}

	// 7. GUnlockAuctionBar (u=0, b=1 -> cost 170 cash).
	_ = env.line.pc.SendProto(uproto.TypeGUnlockAuctionBar, &uproto.GUnlockAuctionBar{
		Roleid:     buyerID,
		UclientSid: uint32(buyerID),
		Bars:       1,
		Vdata: uproto.VitalRoleData{
			Accountid: buyerAID,
		},
	})
	vsyncUnlock := env.waitLine(t, uproto.TypeVDataEndSync)
	var vdUnlock uproto.VDataEndSync
	_ = decodeProto(vsyncUnlock.payload, &vdUnlock)
	if vdUnlock.Retcode != 0 || vdUnlock.Vdata.CashTotal != 3630 || vdUnlock.Vdata.CashUsed != 0 {
		t.Fatalf("Unlock VDataEndSync=%+v, want CashTotal=3630 CashUsed=0", vdUnlock)
	}
	unlockReFr := env.waitGate(t, uproto.TypeUnlockAuctionBarRe)
	var unlockRe uproto.UnlockAuctionBarRe
	_ = decodeProto(unlockReFr.payload, &unlockRe)
	if unlockRe.Retcode != 0 || unlockRe.AuctionBarUnlocked != 1 {
		t.Fatalf("UnlockAuctionBarRe=%+v", unlockRe)
	}

	// 8. CheckTimeouts expires auction #2 and sends item mail + AuctionNotify.
	env.ctrl.auctions.mu.Lock()
	d2 := env.ctrl.auctions.auctions[auc2]
	d2.Info.EndTime = time.Now().Unix() - 10
	env.ctrl.auctions.auctions[auc2] = d2
	env.ctrl.auctions.mu.Unlock()

	env.ctrl.auctions.CheckTimeouts(time.Now())
	_ = env.waitGate(t, uproto.TypeAuctionNotify)

	_ = env.gate.pc.SendProto(uproto.TypeAuctionOpenSelfShop, &uproto.AuctionOpenSelfShop{
		Roleid:     sellerID,
		UclientSid: uint32(sellerID),
	})
	shopTimeoutFr := env.waitGate(t, uproto.TypeAuctionOpenSelfShopRe)
	var shopTimeout uproto.AuctionOpenSelfShopRe
	_ = decodeProto(shopTimeoutFr.payload, &shopTimeout)
	if len(shopTimeout.AuctionDetails) != 0 || len(shopTimeout.AuctionMails) != 1 || shopTimeout.AuctionMails[0].Header.Sender != 4 {
		t.Fatalf("after timeout SelfShop=%+v", shopTimeout)
	}

	// 9. Assert unknown_ids is completely empty.
	unknowns := env.ctrl.Stats()["unknown_ids"].(map[uint32]uint64)
	if len(unknowns) != 0 {
		t.Fatalf("expected empty unknown_ids, got %v", unknowns)
	}
}

func TestAuctionPaginationAndUnlockFormula(t *testing.T) {
	if got := unlockBarCost(0, 1); got != 170 {
		t.Fatalf("unlockBarCost(0, 1) = %d, want 170", got)
	}
	if got := unlockBarCost(1, 2); got != (190 + 210) {
		t.Fatalf("unlockBarCost(1, 2) = %d, want 400", got)
	}
	if got := unlockBarCost(0, 3); got != (170 + 190 + 210) {
		t.Fatalf("unlockBarCost(0, 3) = %d, want 570", got)
	}

	items := make([]uproto.AuctionDetail, 20)
	for i := range items {
		items[i] = uproto.AuctionDetail{Info: uproto.AuctionInfo{AuctionId: uint32(i + 1)}}
	}
	p0, totalPages := paginateAuctions(items, 0)
	if totalPages != 2 || len(p0) != 18 || p0[17].Info.AuctionId != 18 {
		t.Fatalf("page 0: len=%d total=%d", len(p0), totalPages)
	}
	p1, totalPages := paginateAuctions(items, 1)
	if totalPages != 2 || len(p1) != 2 || p1[0].Info.AuctionId != 19 || p1[1].Info.AuctionId != 20 {
		t.Fatalf("page 1: len=%d total=%d first=%d", len(p1), totalPages, p1[0].Info.AuctionId)
	}
}

// TestAuctionSellerRoom: lots and the auction's own mails share the places.
func TestAuctionSellerRoom(t *testing.T) {
	env := startAuctionTestEnv(t)
	const id = int64(1001)
	aid := []byte("acc_seller")
	bag := uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48, Money: 1000,
		NormalBackpack: []uproto.RoleItem{{Id: 20010, TotalCount: 50, MaxCount: 99}}}
	seedAuctionRole(t, env, id, aid, "SellerOne", 0, bag.Money, bag.NormalBackpack)
	open := func(price uint32) (int32, uint32) {
		t.Helper()
		_ = env.line.pc.SendProto(uproto.TypeGAuctionOpen, &uproto.GAuctionOpen{Roleid: id, UclientSid: 1,
			Info:  uproto.AuctionInfo{ItemId: 20010, EndTime: 259200, Price: price, Count: 2},
			Vdata: uproto.VitalRoleData{Accountid: aid, Bag: bag}})
		var v uproto.VDataEndSync
		var re uproto.AuctionOpenRe
		if decodeProto(env.waitLine(t, uproto.TypeVDataEndSync).payload, &v) != nil || decodeProto(env.waitGate(t, uproto.TypeAuctionOpenRe).payload, &re) != nil || uint32(v.Retcode) != re.Retcode {
			t.Fatalf("answers %+v %+v", v, re)
		}
		return v.Retcode, re.AuctionDetail.Info.AuctionId
	}
	if code, _ := open(1_500_000_000); code != uproto.ErrAuctionBidPriceInvalid { // 3 billion for both
		t.Fatalf("too dear: %d", code)
	}
	var last uint32
	for i := 0; i < baseAuctionBars; i++ {
		code, lot := open(10)
		if code != 0 {
			t.Fatalf("lot %d: %d", i, code)
		}
		last = lot
	}
	if code, _ := open(10); code != uproto.ErrAuctionSellTicketFull {
		t.Fatalf("lot over the places: %d", code)
	}
	_ = env.gate.pc.SendProto(uproto.TypeAuctionClose, &uproto.AuctionClose{Roleid: id, AuctionId: last, UclientSid: 1})
	var off uproto.AuctionCloseRe
	if decodeProto(env.waitGate(t, uproto.TypeAuctionCloseRe).payload, &off) != nil || off.Retcode != 0 {
		t.Fatalf("taken off %+v", off)
	}
	if code, _ := open(10); code != uproto.ErrAuctionReceivingRoomFull { // its place waits for the mail
		t.Fatalf("lot while a mail waits: %d", code)
	}
	_ = env.line.pc.SendProto(uproto.TypeGAuctionReOpen, &uproto.GAuctionReOpen{Roleid: id, UclientSid: 1, MailId: off.MailId,
		ItemId: 20010, ItemCount: 2, Price: 10, EndTime: 259200, Vdata: uproto.VitalRoleData{Accountid: aid, Bag: bag}})
	var re uproto.AuctionReOpenRe
	if decodeProto(env.waitGate(t, uproto.TypeAuctionReOpenRe).payload, &re) != nil || re.Retcode != 0 {
		t.Fatalf("again %+v", re)
	}
}

func TestAuctionConfigRealData(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{ext: newExtManagers(nil)}
	s.setElements(el)
	m := newAuctionManager(s)
	if a, b, c := m.auctionTax(0), m.auctionTax(5), m.auctionTax(20); a != 0.1 || b != 0.07 || c != 0.05 || m.barsMax() != 30 {
		t.Fatalf("tax %v %v %v, places %d", a, b, c, m.barsMax())
	}
}

func TestAuctionDailyLimitSwitch(t *testing.T) {
	env := startAuctionTestEnv(t)
	const sellerID, buyerID = int64(5001), int64(5002)
	sellerAID, buyerAID := []byte("acc_lim_s"), []byte("acc_lim_b")
	seedAuctionRole(t, env, sellerID, sellerAID, "LimSeller", 10000, 0, []uproto.RoleItem{
		{Id: 20010, Location: 0, Pos: 0, TotalCount: 10, MaxCount: 99},
	})
	seedAuctionRole(t, env, buyerID, buyerAID, "LimBuyer", 0, 5000, nil)

	env.ctrl.cfg.AuctionLimitSwitch = true
	env.ctrl.cfg.AuctionDailyOpenLimit = 1
	env.ctrl.cfg.AuctionDailyBidLimit = 1

	bag := uproto.RoleBag{NormalCapacity: 24, Money: 10000, NormalBackpack: []uproto.RoleItem{
		{Id: 20010, Location: 0, Pos: 0, TotalCount: 10, MaxCount: 99},
	}}
	openLot := func() (uint32, uint32) {
		_ = env.line.pc.SendProto(uproto.TypeGAuctionOpen, &uproto.GAuctionOpen{
			Roleid: sellerID, UclientSid: 1,
			Info:  uproto.AuctionInfo{ItemId: 20010, Count: 1, Price: 100, EndTime: 259200},
			Vdata: uproto.VitalRoleData{Accountid: sellerAID, Bag: bag},
		})
		_ = env.waitLine(t, uproto.TypeVDataEndSync)
		var re uproto.AuctionOpenRe
		_ = decodeProto(env.waitGate(t, uproto.TypeAuctionOpenRe).payload, &re)
		return re.Retcode, re.AuctionDetail.Info.AuctionId
	}

	code, aucID := openLot()
	if code != 0 || aucID == 0 {
		t.Fatalf("first open failed: code=%d id=%d", code, aucID)
	}
	if code2, _ := openLot(); code2 != uint32(retcodeForbidTrade) {
		t.Fatalf("second open over limit: got %d, want %d", code2, retcodeForbidTrade)
	}

	// Switch off allows unlimited opens again.
	env.ctrl.cfg.AuctionLimitSwitch = false
	if code3, _ := openLot(); code3 != 0 {
		t.Fatalf("open with switch off failed: %d", code3)
	}

	// Re-enable switch and test daily bid limit.
	env.ctrl.cfg.AuctionLimitSwitch = true
	if !env.ctrl.auctions.allowDailyBid(buyerID) {
		t.Fatal("buyer should be allowed first bid")
	}
	env.ctrl.auctions.recordDailyBid(buyerID)
	if env.ctrl.auctions.allowDailyBid(buyerID) {
		t.Fatal("buyer should be blocked on second bid when limit=1")
	}
}
