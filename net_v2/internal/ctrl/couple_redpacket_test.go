package ctrl

import (
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func replyProxyRPCOnPeer(t *testing.T, peer *crossTestPeer, stash *[]crossTestFrame, typeID uint32, retcode int32) {
	t.Helper()
	fr := waitStashedFrame(t, peer, stash, typeID)
	if len(fr.payload) < 4 {
		t.Fatalf("short proxy rpc payload len=%d", len(fr.payload))
	}
	rawXID := binary.BigEndian.Uint32(fr.payload[:4])
	w := gnet.NewWriter(8)
	w.U32(rawXID & 0x7fffffff)
	w.I32(retcode)
	if err := peer.pc.SendFrame(typeID, w.Bytes()); err != nil {
		t.Fatalf("send proxy rpc reply: %v", err)
	}
}

func TestRedPacketEndToEnd(t *testing.T) {
	e := startAuctionTestEnv(t)

	const (
		aliceID int64 = 300001
		bobID   int64 = 300002
		carolID int64 = 300003
		danID   int64 = 300004
	)

	seedAuctionRole(t, e, aliceID, []byte("rp_alice"), "Alice", 5000, 100000, []uproto.RoleItem{
		{Id: 90001, Location: 0, Pos: 0, TotalCount: 5, MaxCount: 99},
	})
	seedAuctionRole(t, e, bobID, []byte("rp_bob"), "Bob", 1000, 50000, nil)
	seedAuctionRole(t, e, carolID, []byte("rp_carol"), "Carol", 1000, 50000, nil)
	seedAuctionRole(t, e, danID, []byte("rp_dan"), "Dan", 1000, 50000, nil)

	// 1. World RedPacket : Alice sends 100 diamonds for 2 receivers.
	_ = e.line.pc.SendProto(uproto.TypePlayerSendRedPacket, &uproto.PlayerSendRedPacket{
		SenderId: aliceID,
		PacketContent: uproto.RedPacketContent{
			Type:        redPacketTypeWorld,
			TotalAmount: 100,
			TotalNum:    2,
			SendTime:    int32(time.Now().Unix()),
		},
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("rp_alice"),
			CashTotal: 5000,
			Bag: uproto.RoleBag{
				NormalCapacity: 24,
				BindCash:       200,
				Money:          100000,
			},
		},
	})

	syncFr := e.waitLine(t, uproto.TypeVDataEndSync)
	var vSync uproto.VDataEndSync
	if err := vSync.Decode(gnet.NewReader(syncFr.payload)); err != nil {
		t.Fatal(err)
	}
	if vSync.Retcode != uproto.ErrSuccess || vSync.Vdata.CashTotal != 4900 {
		t.Fatalf("expected CashTotal=4900 & ErrSuccess on SendRedPacket, got ret=%d cash=%d", vSync.Retcode, vSync.Vdata.CashTotal)
	}

	sendReFr := e.waitLine(t, uproto.TypePlayerSendRedPacketRe)
	var sendRe uproto.PlayerSendRedPacketRe
	if err := sendRe.Decode(gnet.NewReader(sendReFr.payload)); err != nil {
		t.Fatal(err)
	}
	if sendRe.Retcode != uproto.ErrSuccess || sendRe.PacketId == 0 || sendRe.SendAmount != 100 {
		t.Fatalf("unexpected PlayerSendRedPacketRe: %+v", sendRe)
	}
	worldPID := sendRe.PacketId

	// Gate should receive BroadcastProtocol wrapping RefreshRedPacket (Channel=1).
	bcFr := e.waitGate(t, uproto.TypeBroadcastProtocol)
	var bc uproto.BroadcastProtocol
	if err := bc.Decode(gnet.NewReader(bcFr.payload)); err != nil {
		t.Fatal(err)
	}
	ir := gnet.NewReader(bc.Proto)
	if innerID := ir.CompactUint(); innerID != uproto.TypeRefreshRedPacket {
		t.Fatalf("expected inner proto %d, got %d", uproto.TypeRefreshRedPacket, innerID)
	}
	var refresh uproto.RefreshRedPacket
	if err := refresh.Decode(gnet.NewReader(ir.Octets())); err != nil {
		t.Fatal(err)
	}
	if refresh.Channel != 1 || refresh.PacketBrief.ID != worldPID || refresh.PacketBrief.TotalAmount != 100 {
		t.Fatalf("unexpected RefreshRedPacket: %+v", refresh)
	}

	// 2. QueryRedPacketBrief (3007) for Bob returns the world packet.
	_ = e.gate.pc.SendProto(uproto.TypeQueryRedPacketBrief, &uproto.QueryRedPacketBrief{
		Roleid:     bobID,
		PacketType: uint8(redPacketTypeWorld >> 24),
	})
	briefFr := e.waitGate(t, uproto.TypeQueryRedPacketBriefRe)
	var briefRe uproto.QueryRedPacketBriefRe
	if err := briefRe.Decode(gnet.NewReader(briefFr.payload)); err != nil {
		t.Fatal(err)
	}
	if len(briefRe.RedpacketList) != 1 || briefRe.RedpacketList[0].ID != worldPID {
		t.Fatalf("unexpected QueryRedPacketBriefRe: %+v", briefRe)
	}

	// 3. Bob receives world red packet -> gets blue diamonds (BindCash).
	_ = e.line.pc.SendProto(uproto.TypePlayerReceiveRedPacket, &uproto.PlayerReceiveRedPacket{
		ReceiverId: bobID,
		PacketId:   worldPID,
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("rp_bob"),
			CashTotal: 1000,
			Bag: uproto.RoleBag{
				NormalCapacity: 24,
				BindCash:       50,
				Money:          50000,
			},
		},
	})
	recvSyncFr := e.waitLine(t, uproto.TypeVDataEndSync)
	var recvSync uproto.VDataEndSync
	_ = recvSync.Decode(gnet.NewReader(recvSyncFr.payload))
	if recvSync.Retcode != uproto.ErrSuccess || recvSync.Vdata.Bag.BindCash <= 50 {
		t.Fatalf("expected BindCash > 50 on receive, got %+v", recvSync)
	}
	bobGot := recvSync.Vdata.Bag.BindCash - 50

	recvReFr := e.waitLine(t, uproto.TypePlayerReceiveRedPacketRe)
	var recvRe uproto.PlayerReceiveRedPacketRe
	_ = recvRe.Decode(gnet.NewReader(recvReFr.payload))
	if recvRe.Retcode != uproto.ErrSuccess || recvRe.ReceivedAmount != bobGot || recvRe.PacketStatus != 0 {
		t.Fatalf("unexpected PlayerReceiveRedPacketRe for Bob: %+v", recvRe)
	}

	// 4. Duplicate receive by Bob returns ErrRedPacketAlreadyReceived  + VDataEndSync.
	_ = e.line.pc.SendProto(uproto.TypePlayerReceiveRedPacket, &uproto.PlayerReceiveRedPacket{
		ReceiverId: bobID,
		PacketId:   worldPID,
		Vdata:      uproto.VitalRoleData{Accountid: []byte("rp_bob")},
	})
	dupSyncFr := e.waitLine(t, uproto.TypeVDataEndSync)
	var dupSync uproto.VDataEndSync
	_ = dupSync.Decode(gnet.NewReader(dupSyncFr.payload))
	if dupSync.Retcode != uproto.ErrRedPacketAlreadyReceived {
		t.Fatalf("expected ErrRedPacketAlreadyReceived, got %d", dupSync.Retcode)
	}
	dupReFr := e.waitLine(t, uproto.TypePlayerReceiveRedPacketRe)
	var dupRe uproto.PlayerReceiveRedPacketRe
	_ = dupRe.Decode(gnet.NewReader(dupReFr.payload))
	if dupRe.Retcode != uproto.ErrRedPacketAlreadyReceived || dupRe.PacketStatus != 1 {
		t.Fatalf("unexpected duplicate PlayerReceiveRedPacketRe: %+v", dupRe)
	}

	// 5. Carol receives remaining amount -> PacketStatus=2 (empty).
	_ = e.line.pc.SendProto(uproto.TypePlayerReceiveRedPacket, &uproto.PlayerReceiveRedPacket{
		ReceiverId: carolID,
		PacketId:   worldPID,
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("rp_carol"),
			Bag:       uproto.RoleBag{NormalCapacity: 24, BindCash: 0},
		},
	})
	cSyncFr := e.waitLine(t, uproto.TypeVDataEndSync)
	var cSync uproto.VDataEndSync
	_ = cSync.Decode(gnet.NewReader(cSyncFr.payload))
	if cSync.Retcode != uproto.ErrSuccess || bobGot+cSync.Vdata.Bag.BindCash != 100 {
		t.Fatalf("expected total distributed 100, got bob=%d carol=%d", bobGot, cSync.Vdata.Bag.BindCash)
	}
	cReFr := e.waitLine(t, uproto.TypePlayerReceiveRedPacketRe)
	var cRe uproto.PlayerReceiveRedPacketRe
	_ = cRe.Decode(gnet.NewReader(cReFr.payload))
	if cRe.Retcode != uproto.ErrSuccess || cRe.PacketStatus != 2 {
		t.Fatalf("unexpected Carol PlayerReceiveRedPacketRe: %+v", cRe)
	}

	// 6. Dan attempts to claim empty red packet -> ErrRedPacketEmpty .
	_ = e.line.pc.SendProto(uproto.TypePlayerReceiveRedPacket, &uproto.PlayerReceiveRedPacket{
		ReceiverId: danID,
		PacketId:   worldPID,
		Vdata:      uproto.VitalRoleData{Accountid: []byte("rp_dan")},
	})
	dSyncFr := e.waitLine(t, uproto.TypeVDataEndSync)
	var dSync uproto.VDataEndSync
	_ = dSync.Decode(gnet.NewReader(dSyncFr.payload))
	if dSync.Retcode != uproto.ErrRedPacketEmpty {
		t.Fatalf("expected ErrRedPacketEmpty, got %d", dSync.Retcode)
	}
	_ = e.waitLine(t, uproto.TypePlayerReceiveRedPacketRe)

	// 7. QueryRedPacketDetail (3009) reports TotalNum=2, ReceivedNum=2, and 2 receivers.
	_ = e.gate.pc.SendProto(uproto.TypeQueryRedPacketDetail, &uproto.QueryRedPacketDetail{
		Roleid:   aliceID,
		PacketId: worldPID,
	})
	detFr := e.waitGate(t, uproto.TypeQueryRedPacketDetailRe)
	var detRe uproto.QueryRedPacketDetailRe
	if err := detRe.Decode(gnet.NewReader(detFr.payload)); err != nil {
		t.Fatal(err)
	}
	if detRe.PacketDetail.Id != worldPID || detRe.PacketDetail.ReceivedNum != 2 || len(detRe.PacketDetail.ReceiverList) != 2 {
		t.Fatalf("unexpected QueryRedPacketDetailRe: %+v", detRe)
	}

	// 8. League RedPacket with prop cost -> MultiSendProtocol to league members & CleanupExpired.
	e.ctrl.leagues.Put(uproto.LeagueInfo{
		LeagueId:   888,
		LeagueName: uproto.EncodeUTF16LE("AegisGuild"),
		Members: []uproto.LeagueMemberInfo{
			{Roleid: aliceID, Caste: 5},
			{Roleid: bobID, Caste: 1},
		},
	})
	e.ctrl.roles.SetLeague(aliceID, 888, 5)
	e.ctrl.roles.SetLeague(bobID, 888, 1)

	_ = e.line.pc.SendProto(uproto.TypePlayerSendRedPacket, &uproto.PlayerSendRedPacket{
		SenderId: aliceID,
		PacketContent: uproto.RedPacketContent{
			Type:        redPacketTypeLeague,
			TotalAmount: 200,
			TotalNum:    4,
			UseProp:     true,
			PropId:      90001,
			PropValue:   150,
			SendTime:    int32(time.Now().Unix() - 25*3600),
		},
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("rp_alice"),
			Bag: uproto.RoleBag{
				NormalCapacity: 24,
				NormalBackpack: []uproto.RoleItem{
					{Id: 90001, Location: 0, Pos: 0, TotalCount: 5, MaxCount: 99},
				},
			},
		},
	})
	propSyncFr := e.waitLine(t, uproto.TypeVDataEndSync)
	var propSync uproto.VDataEndSync
	_ = propSync.Decode(gnet.NewReader(propSyncFr.payload))
	if propSync.Retcode != uproto.ErrSuccess || len(propSync.Vdata.Bag.NormalBackpack) != 1 || propSync.Vdata.Bag.NormalBackpack[0].TotalCount != 4 {
		t.Fatalf("expected prop deduction to TotalCount=4, got %+v", propSync.Vdata.Bag)
	}
	lSendFr := e.waitLine(t, uproto.TypePlayerSendRedPacketRe)
	var lSendRe uproto.PlayerSendRedPacketRe
	_ = lSendFr
	_ = lSendRe.Decode(gnet.NewReader(lSendFr.payload))

	msFr := e.waitGate(t, uproto.TypeMultiSendProtocol)
	var ms uproto.MultiSendProtocol
	if err := ms.Decode(gnet.NewReader(msFr.payload)); err != nil {
		t.Fatal(err)
	}
	if len(ms.Playerlist) != 2 {
		t.Fatalf("expected 2 league recipients in MultiSendProtocol, got %d", len(ms.Playerlist))
	}

	// QueryRedPacketBrief with PacketType=32 for Bob shows league packet.
	_ = e.gate.pc.SendProto(uproto.TypeQueryRedPacketBrief, &uproto.QueryRedPacketBrief{
		Roleid:     bobID,
		PacketType: uint8(redPacketTypeLeague >> 24),
	})
	lbFr := e.waitGate(t, uproto.TypeQueryRedPacketBriefRe)
	var lbRe uproto.QueryRedPacketBriefRe
	_ = lbRe.Decode(gnet.NewReader(lbFr.payload))
	if len(lbRe.RedpacketList) != 1 || lbRe.RedpacketList[0].ID != lSendRe.PacketId {
		t.Fatalf("expected league packet %d in brief, got %+v", lSendRe.PacketId, lbRe)
	}

	// Expire old packet and verify DBRedPacketExpire persisted Expire=1.
	e.ctrl.redPackets.CleanupExpired(time.Now())
	deadline := time.Now().Add(2 * time.Second)
	var expiredOK bool
	for time.Now().Before(deadline) {
		_ = e.st.ReadTx(func(tx *store.Tx) error {
			if raw, ok, _ := tx.Get("redpacket", uproto.KeyI32(int32(lSendRe.PacketId))); ok {
				var rp uproto.RedPacketInfo
				if decodeProto(raw, &rp) == nil && rp.Expire == 1 {
					expiredOK = true
				}
			}
			return nil
		})
		if expiredOK {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !expiredOK {
		t.Fatalf("expected CleanupExpired to persist Expire=1 in DB")
	}

	// The prop paid 150 of the 200, the other 50 were crystals; nobody took
	// them: they go back by mail.
	var mails uproto.MailBox
	var acc uproto.Account
	_ = e.st.ReadTx(func(tx *store.Tx) error {
		raw, _, _ := tx.Get("mailbox", uproto.KeyI64(aliceID))
		_ = decodeProto(raw, &mails)
		raw, _, _ = tx.Get("account", uproto.KeyOctets([]byte("rp_alice")))
		return decodeProto(raw, &acc)
	})
	if n := len(mails.SysMails); n != 1 || mails.SysMails[0].AttachBindCash != 50 || acc.CashMisc != 150 {
		t.Fatalf("mails %+v, crystals spent %d, want 150", mails.SysMails, acc.CashMisc)
	}

	// 9. Without the crystals no packet.
	_ = e.line.pc.SendProto(uproto.TypePlayerSendRedPacket, &uproto.PlayerSendRedPacket{
		SenderId:      bobID,
		PacketContent: uproto.RedPacketContent{Type: redPacketTypeWorld, TotalAmount: 1000000, TotalNum: 5},
		Vdata:         uproto.VitalRoleData{Accountid: []byte("rp_bob"), Bag: uproto.RoleBag{NormalCapacity: 24}},
	})
	noFr := e.waitLine(t, uproto.TypePlayerSendRedPacketRe)
	var no uproto.PlayerSendRedPacketRe
	if _ = no.Decode(gnet.NewReader(noFr.payload)); no.Retcode != uproto.ErrRedPacketNoCash {
		t.Fatalf("no crystals: %+v", no)
	}

	if unknown := e.ctrl.Stats()["unknown_ids"].(map[uint32]uint64); len(unknown) != 0 {
		t.Fatalf("unexpected unknown_ids in ctrl stats: %+v", unknown)
	}
}

func TestCoupleAndMarriageEndToEnd(t *testing.T) {
	e := startAuctionTestEnv(t)

	const (
		romeoID  int64 = 400001
		julietID int64 = 400002
	)
	seedAuctionRole(t, e, romeoID, []byte("acc_romeo"), "Romeo", 5000, 100000, nil)
	seedAuctionRole(t, e, julietID, []byte("acc_juliet"), "Juliet", 5000, 100000, nil)
	const friendID int64 = 400003 // a friend of Romeo, the guest
	seedAuctionRole(t, e, friendID, []byte("acc_mercutio"), "Mercutio", 0, 0, nil)
	if err := e.st.WriteTx(func(tx *store.Tx) error {
		return tx.Put("friends", uproto.KeyI64(romeoID), encodeAuctionTestProto(&uproto.FriendList{
			Friends: []uproto.FriendInfo{{Roleid: friendID}, {Roleid: julietID}}}))
	}); err != nil {
		t.Fatal(err)
	}

	// Mark Romeo male (Gender=0), Juliet female (Gender=1).
	e.ctrl.roles.mu.Lock()
	e.ctrl.roles.online[romeoID].Gender = 0
	e.ctrl.roles.online[julietID].Gender = 1
	e.ctrl.roles.mu.Unlock()

	fakeNow := time.Now().Unix()
	e.ctrl.couples.nowFunc = func() int64 { return fakeNow }
	e.ctrl.couples.mu.Lock()
	e.ctrl.couples.weddingCosts[1] = WeddingCost{CostType: 3, CostNum: 500, InviteCost: 50}
	e.ctrl.couples.mu.Unlock()

	// 1. Target refuses engagement RPC (872 -> Retcode=1) => ErrEngagementRefuse (450).
	_ = e.line.pc.SendProto(uproto.TypeGetEngagedRequest, &uproto.GetEngagedRequest{
		Requestor: romeoID,
		Target:    julietID,
	})
	replyProxyRPCOnPeer(t, e.gate, &e.stashG, uproto.TypeGetEngagedNotify, 1)
	engRefFr := e.waitGate(t, uproto.TypeGetEngagedResponse)
	var engRef uproto.GetEngagedResponse
	_ = engRef.Decode(gnet.NewReader(engRefFr.payload))
	if engRef.Retcode != uproto.ErrEngagementRefuse {
		t.Fatalf("expected ErrEngagementRefuse (450), got %+v", engRef)
	}

	// 2. Target accepts engagement RPC (872 -> Retcode=0) and GS approves GetEngage (874 -> Retcode=1) => ErrSuccess + MarryInfoNotify + SyncCoupleInfoToClient.
	_ = e.line.pc.SendProto(uproto.TypeGetEngagedRequest, &uproto.GetEngagedRequest{
		Requestor: romeoID,
		Target:    julietID,
	})
	replyProxyRPCOnPeer(t, e.gate, &e.stashG, uproto.TypeGetEngagedNotify, 0)
	replyProxyRPCOnPeer(t, e.line, &e.stashL, uproto.TypeGetEngage, 1)
	engOkFr := e.waitGate(t, uproto.TypeGetEngagedResponse)
	var engOk uproto.GetEngagedResponse
	_ = engOk.Decode(gnet.NewReader(engOkFr.payload))
	if engOk.Retcode != uproto.ErrSuccess {
		t.Fatalf("expected ErrSuccess on engagement, got %+v", engOk)
	}
	mn1 := e.waitLine(t, uproto.TypeMarryInfoNotify)
	var notify1 uproto.MarryInfoNotify
	_ = notify1.Decode(gnet.NewReader(mn1.payload))
	if notify1.MarryStatus != marryStateEngagement || notify1.MarryId == 0 {
		t.Fatalf("expected MarryStatus=1 in MarryInfoNotify, got %+v", notify1)
	}
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify) // spouse notify
	sc1 := e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	var syncC1 uproto.SyncCoupleInfoToClient
	_ = syncC1.Decode(gnet.NewReader(sc1.payload))
	if syncC1.Handle != coupleHandleEngage || syncC1.Member.WeddingIndex != -1 {
		t.Fatalf("unexpected SyncCoupleInfoToClient after engage: %+v", syncC1)
	}
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient) // spouse sync

	// 3. Attempting GetMarried before selecting wedding returns ErrNoSelectWedding (467).
	_ = e.line.pc.SendProto(uproto.TypeGetMarriedRequest, &uproto.GetMarriedRequest{
		Requestor: romeoID,
		Target:    julietID,
	})
	noWedFr := e.waitGate(t, uproto.TypeGetMarriedResponse)
	var noWed uproto.GetMarriedResponse
	_ = noWed.Decode(gnet.NewReader(noWedFr.payload))
	if noWed.Retcode != uproto.ErrNoSelectWedding {
		t.Fatalf("expected ErrNoSelectWedding (467), got %+v", noWed)
	}

	// 4. SelectWedding (880, Index=1) deducts gold diamonds, sends VDataEndSync + SyncSelectWedding + GetWeddingIndex.
	_ = e.line.pc.SendProto(uproto.TypeSelectWedding, &uproto.SelectWedding{
		Roleid: romeoID,
		Index:  1,
		Vdata: uproto.VitalRoleData{
			Accountid: []byte("acc_romeo"),
			CashTotal: 5000,
			Bag:       uproto.RoleBag{NormalCapacity: 24, BindCash: 100},
		},
	})
	swSyncFr := e.waitLine(t, uproto.TypeVDataEndSync)
	var swSync uproto.VDataEndSync
	_ = swSync.Decode(gnet.NewReader(swSyncFr.payload))
	if swSync.Retcode != uproto.ErrSuccess || swSync.Vdata.CashTotal != 4500 {
		t.Fatalf("expected CashTotal=4500 on SelectWedding, got %+v", swSync)
	}
	sswFr := e.waitLine(t, uproto.TypeSyncSelectWedding)
	var ssw uproto.SyncSelectWedding
	_ = ssw.Decode(gnet.NewReader(sswFr.payload))
	if ssw.Roleid != romeoID || ssw.Cost != 500 {
		t.Fatalf("unexpected SyncSelectWedding: %+v", ssw)
	}
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)

	_ = e.line.pc.SendProto(uproto.TypeGetWeddingIndex, &uproto.GetWeddingIndex{Roleid: romeoID})
	wiFr := e.waitLine(t, uproto.TypeGetWeddingIndexRe)
	var wiRe uproto.GetWeddingIndexRe
	_ = wiRe.Decode(gnet.NewReader(wiFr.payload))
	if wiRe.WeddingIndex != 1 {
		t.Fatalf("expected WeddingIndex=1, got %+v", wiRe)
	}

	// 4b. The same wedding again, or one that does not exist, is refused.
	for _, index := range []int32{1, 2} {
		_ = e.line.pc.SendProto(uproto.TypeSelectWedding, &uproto.SelectWedding{Roleid: romeoID, Index: index})
		fr := e.waitLine(t, uproto.TypeVDataEndSync)
		var m uproto.VDataEndSync
		_ = m.Decode(gnet.NewReader(fr.payload))
		if m.Retcode != uproto.ErrNoSelectWedding {
			t.Fatalf("wedding %d chosen again: %+v", index, m)
		}
	}

	// 5. WeddingInvitation (890) with Vdata: the first one is free, the second
	// is paid; the guests get a mail, the spouse does not.
	vdBuf := encodeAuctionTestProto(&uproto.VitalRoleData{
		Accountid: []byte("acc_romeo"),
		CashTotal: 4500,
		Bag:       uproto.RoleBag{NormalCapacity: 24, BindCash: 100},
	})
	for i, left := range []int32{100, 50} {
		_ = e.line.pc.SendProto(uproto.TypeWeddingInvitation, &uproto.WeddingInvitation{
			Roleid:  romeoID,
			Title:   uproto.EncodeUTF16LE("1"),
			Context: uproto.EncodeUTF16LE("Come"),
			Time:    fakeNow + 3600,
			Vdata:   vdBuf,
		})
		invSyncFr := e.waitLine(t, uproto.TypeVDataEndSync)
		var invSync uproto.VDataEndSync
		_ = invSync.Decode(gnet.NewReader(invSyncFr.payload))
		if invSync.Retcode != uproto.ErrSuccess || invSync.Vdata.Bag.BindCash != left {
			t.Fatalf("invitation %d: expected BindCash=%d, got %+v", i+1, left, invSync)
		}
		_ = e.waitLine(t, uproto.TypeSyncWeddingInvitation)
		_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
		_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
		_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
		_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
		var ann uproto.AnnounceNewMail
		_ = ann.Decode(gnet.NewReader(e.waitGate(t, uproto.TypeAnnounceNewMail).payload))
		if ann.Roleid != friendID {
			t.Fatalf("invitation %d announced to %d", i+1, ann.Roleid)
		}
	}
	_ = e.st.ReadTx(func(tx *store.Tx) error {
		var mb uproto.MailBox
		raw, _, _ := tx.Get("mailbox", uproto.KeyI64(friendID))
		_ = decodeProto(raw, &mb)
		if len(mb.SysMails) != 2 || mb.SysMails[0].Header.Sender != 8358 || mb.SysMails[0].Header.SenderType != 3 ||
			string(mb.SysMails[0].Context) != string(uproto.EncodeUTF16LE("Come")) {
			t.Errorf("mails of the guest: %+v", mb.SysMails)
		}
		if _, ok, _ := tx.Get("mailbox", uproto.KeyI64(julietID)); ok {
			t.Error("the bride got an invitation")
		}
		return nil
	})

	// 6. GetMarriedRequest (883) -> RPC accept -> GS GetMarried (885) -> MarryStatus=3 + FormMarriageRelation (886).
	_ = e.line.pc.SendProto(uproto.TypeGetMarriedRequest, &uproto.GetMarriedRequest{
		Requestor: romeoID,
		Target:    julietID,
	})
	replyProxyRPCOnPeer(t, e.gate, &e.stashG, uproto.TypeGetMarriedNotify, 0)
	replyProxyRPCOnPeer(t, e.line, &e.stashL, uproto.TypeGetMarried, 1)
	marFr := e.waitGate(t, uproto.TypeGetMarriedResponse)
	var marRe uproto.GetMarriedResponse
	_ = marRe.Decode(gnet.NewReader(marFr.payload))
	if marRe.Retcode != uproto.ErrSuccess {
		t.Fatalf("expected ErrSuccess on GetMarriedResponse, got %+v", marRe)
	}
	mNotFr := e.waitLine(t, uproto.TypeMarryInfoNotify)
	var mNot uproto.MarryInfoNotify
	_ = mNot.Decode(gnet.NewReader(mNotFr.payload))
	if mNot.MarryStatus != marryStateMarried {
		t.Fatalf("expected MarryStatus=3 after marriage, got %+v", mNot)
	}
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)

	formFr := e.waitLine(t, uproto.TypeFormMarriageRelation)
	var form uproto.FormMarriageRelation
	if err := form.Decode(gnet.NewReader(formFr.payload)); err != nil {
		t.Fatal(err)
	}
	if form.MarryId != mNot.MarryId || form.MarryStatus != marryStateMarried || form.Roleid != romeoID || form.SpouseId != julietID || form.WeddingIndex != 1 {
		t.Fatalf("unexpected FormMarriageRelation: %+v (expected marryID=%d)", form, mNot.MarryId)
	}

	// 6b. GetCoupleLineInfo (895) -> GetCouplePosInfo (896) returns spouse line & coords.
	type lineInfoRes struct {
		bytes []byte
		err   error
	}
	lineInfoCh := make(chan lineInfoRes, 1)
	go func() {
		b, err := e.line.pc.CallRPCSync(uproto.TypeGetCoupleLineInfo, &uproto.GetCoupleLineInfoReq{
			Roleid:   romeoID,
			SpouseId: julietID,
		}, 4*time.Second)
		lineInfoCh <- lineInfoRes{b, err}
	}()
	posReqFr := waitStashedFrame(t, e.line, &e.stashL, uproto.TypeGetCouplePosInfo)
	if len(posReqFr.payload) < 4 {
		t.Fatalf("short GetCouplePosInfo payload")
	}
	posXID := binary.BigEndian.Uint32(posReqFr.payload[:4])
	var posReq uproto.GetCouplePosInfoReq
	if err := posReq.Decode(gnet.NewReader(posReqFr.payload[4:])); err != nil || posReq.Roleid != julietID {
		t.Fatalf("unexpected GetCouplePosInfoReq: %+v err=%v", posReq, err)
	}
	_ = e.line.pc.SendRPCResponse(uproto.TypeGetCouplePosInfo, posXID, &uproto.GetCouplePosInfoRes{
		Retcode:    0,
		WorldTid:   2,
		X:          10.5,
		Y:          20.5,
		Z:          30.5,
		IsPathMove: 1,
	})
	liRes := <-lineInfoCh
	if liRes.err != nil {
		t.Fatalf("GetCoupleLineInfo RPC failed: %v", liRes.err)
	}
	var gotLineInfo uproto.GetCoupleLineInfoRes
	if err := gotLineInfo.Decode(gnet.NewReader(liRes.bytes)); err != nil {
		t.Fatal(err)
	}
	if gotLineInfo.Retcode != 0 || gotLineInfo.LineId != 1 || gotLineInfo.WorldTid != 2 || gotLineInfo.X != 10.5 || gotLineInfo.IsPathMove != 1 {
		t.Fatalf("unexpected GetCoupleLineInfoRes: %+v", gotLineInfo)
	}

	// 7. SendCoupleModify (894) updates Intimacy.
	_ = e.line.pc.SendProto(uproto.TypeSendCoupleModify, &uproto.SendCoupleModify{
		Roleid:      romeoID,
		IntimacyInc: 150,
	})
	intFr := e.waitLine(t, uproto.TypeMarryInfoNotify)
	var intNot uproto.MarryInfoNotify
	_ = intNot.Decode(gnet.NewReader(intFr.payload))
	if intNot.Intimacy != 150 {
		t.Fatalf("expected Intimacy=150, got %+v", intNot)
	}
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)

	// 8. Divorce flow: sponsor -> non-sponsor cancel rejected -> sponsor recover -> re-sponsor -> sponsor confirm before timeout -> partner immediate confirm.
	_ = e.gate.pc.SendProto(uproto.TypeDivorce, &uproto.Divorce{Roleid: romeoID, Flag: 0, UclientSid: uint32(romeoID)})
	div1Fr := e.waitGate(t, uproto.TypeDivorceRe)
	var div1 uproto.DivorceRe
	_ = div1.Decode(gnet.NewReader(div1Fr.payload))
	if div1.Retcode != uproto.ErrSuccess {
		t.Fatalf("expected Divorce sponsor success, got %+v", div1)
	}
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)

	// Non-sponsor attempting to cancel divorce (Flag=1) -> ErrNotDivorceSponsor (461).
	_ = e.gate.pc.SendProto(uproto.TypeDivorce, &uproto.Divorce{Roleid: julietID, Flag: 1, UclientSid: uint32(julietID)})
	divNonSpCancelFr := e.waitGate(t, uproto.TypeDivorceRe)
	var divNonSpCancel uproto.DivorceRe
	_ = divNonSpCancel.Decode(gnet.NewReader(divNonSpCancelFr.payload))
	if divNonSpCancel.Retcode != uproto.ErrNotDivorceSponsor {
		t.Fatalf("expected ErrNotDivorceSponsor (461) on non-sponsor cancel, got %+v", divNonSpCancel)
	}

	_ = e.gate.pc.SendProto(uproto.TypeDivorce, &uproto.Divorce{Roleid: romeoID, Flag: 1, UclientSid: uint32(romeoID)})
	divRecFr := e.waitGate(t, uproto.TypeDivorceRe)
	var divRec uproto.DivorceRe
	_ = divRec.Decode(gnet.NewReader(divRecFr.payload))
	if divRec.Retcode != uproto.ErrSuccess {
		t.Fatalf("expected Divorce recover success, got %+v", divRec)
	}
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)

	// Re-sponsor divorce
	_ = e.gate.pc.SendProto(uproto.TypeDivorce, &uproto.Divorce{Roleid: romeoID, Flag: 0, UclientSid: uint32(romeoID)})
	_ = e.waitGate(t, uproto.TypeDivorceRe)
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)

	// Sponsor confirm before timeout -> ErrDivorceNotTimeout (463)
	_ = e.gate.pc.SendProto(uproto.TypeDivorce, &uproto.Divorce{Roleid: romeoID, Flag: 2, UclientSid: uint32(romeoID)})
	divEarlyFr := e.waitGate(t, uproto.TypeDivorceRe)
	var divEarly uproto.DivorceRe
	_ = divEarly.Decode(gnet.NewReader(divEarlyFr.payload))
	if divEarly.Retcode != uproto.ErrDivorceNotTimeout {
		t.Fatalf("expected ErrDivorceNotTimeout (463), got %+v", divEarly)
	}

	// Other spouse (Juliet) confirms mutual divorce (Flag=2) immediately before the time is out -> MarryStatus=0 & couple removed.
	_ = e.gate.pc.SendProto(uproto.TypeDivorce, &uproto.Divorce{Roleid: julietID, Flag: 2, UclientSid: uint32(julietID)})
	divConfFr := e.waitGate(t, uproto.TypeDivorceRe)
	var divConf uproto.DivorceRe
	_ = divConf.Decode(gnet.NewReader(divConfFr.payload))
	if divConf.Retcode != uproto.ErrSuccess {
		t.Fatalf("expected immediate partner Divorce confirm success, got %+v", divConf)
	}
	confNotFr := e.waitLine(t, uproto.TypeMarryInfoNotify)
	var confNot uproto.MarryInfoNotify
	_ = confNot.Decode(gnet.NewReader(confNotFr.payload))
	if confNot.MarryStatus != marryStateSingle {
		t.Fatalf("expected MarryStatus=0 after confirm divorce, got %+v", confNot)
	}
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	if e.ctrl.couples.Count() != 0 {
		t.Fatalf("expected 0 cached couples after divorce, got %d", e.ctrl.couples.Count())
	}

	// 9. Engage again + RemoveEngagement sponsor -> non-sponsor cancel rejected -> early sponsor confirm rejected -> after the time confirm.
	_ = e.line.pc.SendProto(uproto.TypeGetEngagedRequest, &uproto.GetEngagedRequest{Requestor: romeoID, Target: julietID})
	replyProxyRPCOnPeer(t, e.gate, &e.stashG, uproto.TypeGetEngagedNotify, 0)
	replyProxyRPCOnPeer(t, e.line, &e.stashL, uproto.TypeGetEngage, 1)
	_ = e.waitGate(t, uproto.TypeGetEngagedResponse)
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)

	_ = e.gate.pc.SendProto(uproto.TypeRemoveEngagement, &uproto.RemoveEngagement{Roleid: romeoID, Flag: 0, UclientSid: uint32(romeoID)})
	rmFr := e.waitGate(t, uproto.TypeRemoveEngagementRe)
	var rmRe uproto.RemoveEngagementRe
	_ = rmRe.Decode(gnet.NewReader(rmFr.payload))
	if rmRe.Retcode != uproto.ErrSuccess {
		t.Fatalf("expected RemoveEngagement sponsor success, got %+v", rmRe)
	}
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitLine(t, uproto.TypeMarryInfoNotify)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)
	_ = e.waitGate(t, uproto.TypeSyncCoupleInfoToClient)

	_ = e.gate.pc.SendProto(uproto.TypeRemoveEngagement, &uproto.RemoveEngagement{Roleid: julietID, Flag: 1, UclientSid: uint32(julietID)})
	rmNonSpFr := e.waitGate(t, uproto.TypeRemoveEngagementRe)
	var rmNonSp uproto.RemoveEngagementRe
	_ = rmNonSp.Decode(gnet.NewReader(rmNonSpFr.payload))
	if rmNonSp.Retcode != uproto.ErrNotRemoveEngSponsor {
		t.Fatalf("expected ErrNotRemoveEngSponsor (459) on non-sponsor cancel, got %+v", rmNonSp)
	}

	_ = e.gate.pc.SendProto(uproto.TypeRemoveEngagement, &uproto.RemoveEngagement{Roleid: romeoID, Flag: 2, UclientSid: uint32(romeoID)})
	rmEarlyFr := e.waitGate(t, uproto.TypeRemoveEngagementRe)
	var rmEarly uproto.RemoveEngagementRe
	_ = rmEarly.Decode(gnet.NewReader(rmEarlyFr.payload))
	if rmEarly.Retcode != uproto.ErrRemoveEngagementNotTimeout {
		t.Fatalf("expected ErrRemoveEngagementNotTimeout (454), got %+v", rmEarly)
	}

	fakeNow += 73 * 3600
	_ = e.gate.pc.SendProto(uproto.TypeRemoveEngagement, &uproto.RemoveEngagement{Roleid: romeoID, Flag: 2, UclientSid: uint32(romeoID)})
	rmCFr := e.waitGate(t, uproto.TypeRemoveEngagementRe)
	var rmC uproto.RemoveEngagementRe
	_ = rmC.Decode(gnet.NewReader(rmCFr.payload))
	if rmC.Retcode != uproto.ErrSuccess || e.ctrl.couples.Count() != 0 {
		t.Fatalf("expected RemoveEngagement confirm success & 0 couples, got ret=%+v count=%d", rmC, e.ctrl.couples.Count())
	}

	if unknown := e.ctrl.Stats()["unknown_ids"].(map[uint32]uint64); len(unknown) != 0 {
		t.Fatalf("unexpected unknown_ids in ctrl stats: %+v", unknown)
	}
}

func TestCoupleOnRoleEnterWorldSkippedOnCentralCS(t *testing.T) {
	e := startAuctionTestEnv(t)
	const roleID int64 = 400099
	seedAuctionRole(t, e, roleID, []byte("acc_cross_marry"), "CrossMarried", 0, 0, nil)

	// On CentralCS (cross), OnRoleEnterWorld must NOT send MarryInfoNotify(single).
	e.ctrl.cfg.CentralCS = true
	e.ctrl.couples.OnRoleEnterWorld(roleID)

	timer := time.NewTimer(150 * time.Millisecond)
	defer timer.Stop()
drain:
	for {
		select {
		case fr := <-e.line.ch:
			if fr.typeID == uproto.TypeMarryInfoNotify {
				t.Fatal("unexpected MarryInfoNotify on CentralCS")
			}
			e.stashL = append(e.stashL, fr)
		case <-timer.C:
			break drain
		}
	}

	// On home server (CentralCS=false), uncoupled role still receives MarryInfoNotify(single).
	e.ctrl.cfg.CentralCS = false
	e.ctrl.couples.OnRoleEnterWorld(roleID)
	fr := e.waitLine(t, uproto.TypeMarryInfoNotify)
	var mn uproto.MarryInfoNotify
	if err := mn.Decode(gnet.NewReader(fr.payload)); err != nil {
		t.Fatalf("decode MarryInfoNotify: %v", err)
	}
	if mn.Roleid != roleID || mn.MarryStatus != marryStateSingle {
		t.Fatalf("unexpected MarryInfoNotify on home server: %+v", mn)
	}
}
