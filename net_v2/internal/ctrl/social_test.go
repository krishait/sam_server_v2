package ctrl

import (
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func TestSocialFriendsBlacklistEnemiesTempAndChat(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	ic := []byte("0123456789abcdef")
	oc := []byte("fedcba9876543210")

	const (
		aliceID int64  = 4097
		aliceUS uint32 = 2001
		bobID   int64  = 8193
		bobUS   uint32 = 2002
		carolID int64  = 12289
		carolUS uint32 = 2003
		daveID  int64  = 16385 // stays offline for DB / ExtraInfo / offline message tests
	)

	seedCrossTestPlayer(t, ds.st, []byte("uid_s1"), aliceID, "Alice", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_s2"), bobID, "Bob", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_s3"), carolID, "Carol", 2)
	seedCrossTestPlayer(t, ds.st, []byte("uid_s4"), daveID, "Dave", 2)

	loginTestPlayer(t, ds, []byte("uid_s1"), aliceID, aliceUS, ic, oc)
	loginTestPlayer(t, ds, []byte("uid_s2"), bobID, bobUS, ic, oc)

	// 1. AddFriend by name (DstRoleid == 0) -> Alice (4097) adds Bob (8193)
	_ = ds.gate.pc.SendProto(uproto.TypeAddFriend, &uproto.AddFriend{
		SrcRoleid:  aliceID,
		DstRoleid:  0,
		UclientSid: aliceUS,
		Name:       uproto.EncodeUTF16LE("Bob"),
	})

	frAdd := waitCrossProto(t, ds.gate, uproto.TypeAddFriendRe)
	var addRe uproto.AddFriendRe
	if err := addRe.Decode(gnet.NewReader(frAdd.payload)); err != nil {
		t.Fatal(err)
	}
	if addRe.Retcode != uproto.ErrSuccess || addRe.Friendinfo.Roleid != bobID || addRe.Friendinfo.Bltwoway != 0 || addRe.Friendinfo.Blonline != 1 {
		t.Fatalf("unexpected AddFriendRe: %+v", addRe)
	}

	frSync1 := waitCrossProto(t, ds.line, uproto.TypeSyncSocialInfo)
	var sync1 uproto.SyncSocialInfo
	if err := sync1.Decode(gnet.NewReader(frSync1.payload)); err != nil {
		t.Fatal(err)
	}
	if sync1.Roleid != aliceID || sync1.FriendCnt != 1 {
		t.Fatalf("unexpected SyncSocialInfo: %+v", sync1)
	}

	frStReq := waitCrossProto(t, ds.gate, uproto.TypeFriendStatus)
	var stReq uproto.FriendStatus
	if err := stReq.Decode(gnet.NewReader(frStReq.payload)); err != nil {
		t.Fatal(err)
	}
	if stReq.Status != FriendStIsAddRequestor || stReq.UclientSid != bobUS || stReq.Roleid != aliceID {
		t.Fatalf("unexpected FriendStatus requestor: %+v", stReq)
	}

	// Duplicate AddFriend -> ErrFSDuplicate
	_ = ds.gate.pc.SendProto(uproto.TypeAddFriend, &uproto.AddFriend{
		SrcRoleid:  aliceID,
		DstRoleid:  bobID,
		UclientSid: aliceUS,
	})
	frDup := waitCrossProto(t, ds.gate, uproto.TypeAddFriendRe)
	var dupRe uproto.AddFriendRe
	_ = dupRe.Decode(gnet.NewReader(frDup.payload))
	if dupRe.Retcode != uproto.ErrFSDuplicate {
		t.Fatalf("expected ErrFSDuplicate (%d), got %d", uproto.ErrFSDuplicate, dupRe.Retcode)
	}

	// 2. Bob accepts (AddFriendResponse 803) -> both become Bltwoway == 1
	_ = ds.gate.pc.SendProto(uproto.TypeAddFriendResponse, &uproto.AddFriendResponse{
		SrcRoleid:  bobID,
		DstRoleid:  aliceID,
		UclientSid: bobUS,
	})
	frResp := waitCrossProto(t, ds.gate, uproto.TypeAddFriendRe)
	var respRe uproto.AddFriendRe
	if err := respRe.Decode(gnet.NewReader(frResp.payload)); err != nil {
		t.Fatal(err)
	}
	if respRe.Retcode != uproto.ErrSuccess || respRe.Friendinfo.Roleid != aliceID || respRe.Friendinfo.Bltwoway != 1 {
		t.Fatalf("unexpected AddFriendResponse -> AddFriendRe: %+v", respRe)
	}
	_ = waitCrossProto(t, ds.line, uproto.TypeSyncSocialInfo)
	_ = waitCrossProto(t, ds.line, uproto.TypeSyncSocialInfo)

	frStOk := waitCrossProto(t, ds.gate, uproto.TypeFriendStatus)
	var stOk uproto.FriendStatus
	_ = stOk.Decode(gnet.NewReader(frStOk.payload))
	if stOk.Status != FriendStAddedByResponder || stOk.UclientSid != aliceUS || stOk.Roleid != bobID {
		t.Fatalf("unexpected FriendStatus addedByResponder: %+v", stOk)
	}

	// GetFriends returns live online status
	_ = ds.gate.pc.SendProto(uproto.TypeGetFriends, &uproto.GetFriends{Roleid: aliceID, UclientSid: aliceUS})
	frGetF := waitCrossProto(t, ds.gate, uproto.TypeGetFriendsRe)
	var getF uproto.GetFriendsRe
	_ = getF.Decode(gnet.NewReader(frGetF.payload))
	if getF.Retcode != 0 || len(getF.Value) != 1 || getF.Value[0].Roleid != bobID || getF.Value[0].Bltwoway != 1 || getF.Value[0].Blonline != 1 {
		t.Fatalf("unexpected GetFriendsRe: %+v", getF)
	}

	// 3. Carol logs in & becomes friend via EnterWorld online notice check? First let's test PrivateChat (two-way)
	_ = ds.gate.pc.SendProto(uproto.TypePrivateChat, &uproto.PrivateChat{
		Emotion:   1,
		SrcVip:    3,
		SrcRoleid: aliceID,
		DstRoleid: bobID,
		Msg:       uproto.EncodeUTF16LE("hello bob"),
	})
	frNotif := waitCrossProto(t, ds.gate, uproto.TypeNotifyNewMessage)
	var notif uproto.NotifyNewMessage
	if err := notif.Decode(gnet.NewReader(frNotif.payload)); err != nil {
		t.Fatal(err)
	}
	if notif.Roleid != bobID || notif.OppositeRoleid != aliceID || notif.UclientSid != bobUS {
		t.Fatalf("unexpected NotifyNewMessage: %+v", notif)
	}

	// QueryNewNotify -> Flag & NotifyFlagFriendChat != 0
	_ = ds.gate.pc.SendProto(uproto.TypeQueryNewNotify, &uproto.QueryNewNotify{Roleid: bobID, UclientSid: bobUS})
	frQNN := waitCrossProto(t, ds.gate, uproto.TypeQueryNewNotifyRe)
	var qnn uproto.QueryNewNotifyRe
	_ = qnn.Decode(gnet.NewReader(frQNN.payload))
	if uint32(qnn.Flag)&NotifyFlagFriendChat == 0 {
		t.Fatalf("expected NotifyFlagFriendChat in QueryNewNotifyRe, got %+v", qnn)
	}

	// GetMailAndFriend returns FriendVer != clientVer and unread message preview
	_ = ds.gate.pc.SendProto(uproto.TypeGetMailAndFriend, &uproto.GetMailAndFriend{
		Roleid:     bobID,
		FriendVer:  0,
		UclientSid: bobUS,
	})
	frGMF := waitCrossProto(t, ds.gate, uproto.TypeGetMailAndFriendRe)
	var gmf uproto.GetMailAndFriendRe
	if err := gmf.Decode(gnet.NewReader(frGMF.payload)); err != nil {
		t.Fatal(err)
	}
	if gmf.FriendVer == 0 || len(gmf.Friends) != 1 || len(gmf.Messages) != 1 || gmf.Messages[0].Roleid != aliceID {
		t.Fatalf("unexpected GetMailAndFriendRe: %+v", gmf)
	}

	// GetNewMessage drains unread for Bob
	_ = ds.gate.pc.SendProto(uproto.TypeGetNewMessage, &uproto.GetNewMessage{
		Roleid:         bobID,
		OppositeRoleid: aliceID,
		UclientSid:     bobUS,
	})
	frGNM := waitCrossProto(t, ds.gate, uproto.TypeGetNewMessageRe)
	var gnm uproto.GetNewMessageRe
	_ = gnm.Decode(gnet.NewReader(frGNM.payload))
	if len(gnm.Messages) != 1 || gnm.Messages[0].Orientation != MsgOrientIn {
		t.Fatalf("unexpected GetNewMessageRe: %+v", gnm)
	}

	// Alice GetMessage sees her OUT message
	_ = ds.gate.pc.SendProto(uproto.TypeGetMessage, &uproto.GetMessage{
		Roleid:         aliceID,
		OppositeRoleid: bobID,
		UclientSid:     aliceUS,
	})
	frGM := waitCrossProto(t, ds.gate, uproto.TypeGetMessageRe)
	var gm uproto.GetMessageRe
	_ = gm.Decode(gnet.NewReader(frGM.payload))
	if len(gm.Messages) != 1 || gm.Messages[0].Orientation != MsgOrientOut || gm.Messages[0].Roleid != bobID {
		t.Fatalf("unexpected GetMessageRe for Alice: %+v", gm)
	}

	// QueryNewNotify for Bob now has Flag == 0 (messages read)
	_ = ds.gate.pc.SendProto(uproto.TypeQueryNewNotify, &uproto.QueryNewNotify{Roleid: bobID, UclientSid: bobUS})
	frQNN2 := waitCrossProto(t, ds.gate, uproto.TypeQueryNewNotifyRe)
	var qnn2 uproto.QueryNewNotifyRe
	_ = qnn2.Decode(gnet.NewReader(frQNN2.payload))
	if qnn2.Flag != 0 {
		t.Fatalf("expected QueryNewNotifyRe Flag=0 after GetNewMessage, got %+v", qnn2)
	}

	// 4. TempFriend add (GS->Ctrl) / get / del
	_ = ds.line.pc.SendProto(uproto.TypeAddTempFriend, &uproto.AddTempFriend{SrcRoleid: aliceID, DstRoleid: carolID})
	time.Sleep(50 * time.Millisecond)
	_ = ds.gate.pc.SendProto(uproto.TypeGetTempFriends, &uproto.GetTempFriends{Roleid: aliceID, UclientSid: aliceUS})
	frTF := waitCrossProto(t, ds.gate, uproto.TypeGetTempFriendsRe)
	var tfRe uproto.GetTempFriendsRe
	_ = tfRe.Decode(gnet.NewReader(frTF.payload))
	if len(tfRe.Value) != 1 || tfRe.Value[0].Roleid != carolID || tfRe.Value[0].Blonline != 0 {
		t.Fatalf("unexpected GetTempFriendsRe: %+v", tfRe)
	}

	_ = ds.gate.pc.SendProto(uproto.TypeDelTempFriend, &uproto.DelTempFriend{SrcRoleid: aliceID, DstRoleid: carolID, UclientSid: aliceUS})
	frDTF := waitCrossProto(t, ds.gate, uproto.TypeDelTempFriendRe)
	var dtfRe uproto.DelTempFriendRe
	_ = dtfRe.Decode(gnet.NewReader(frDTF.payload))
	if dtfRe.Retcode != 0 || dtfRe.DstRoleid != carolID {
		t.Fatalf("unexpected DelTempFriendRe: %+v", dtfRe)
	}

	// 5. Enemy add (GS->Ctrl) / get / del
	_ = ds.line.pc.SendProto(uproto.TypeAddEnemy, &uproto.AddEnemy{SrcRoleid: aliceID, DstRoleid: daveID})
	frSyncE := waitCrossProto(t, ds.line, uproto.TypeSyncSocialInfo)
	var syncE uproto.SyncSocialInfo
	_ = syncE.Decode(gnet.NewReader(frSyncE.payload))
	if syncE.EnemyCnt != 1 {
		t.Fatalf("expected EnemyCnt=1, got %+v", syncE)
	}
	_ = ds.gate.pc.SendProto(uproto.TypeGetEnemyList, &uproto.GetEnemyList{Roleid: aliceID, UclientSid: aliceUS})
	frEL := waitCrossProto(t, ds.gate, uproto.TypeGetEnemyListRe)
	var elRe uproto.GetEnemyListRe
	_ = elRe.Decode(gnet.NewReader(frEL.payload))
	if len(elRe.Value) != 1 || elRe.Value[0].Roleid != daveID {
		t.Fatalf("unexpected GetEnemyListRe: %+v", elRe)
	}
	_ = ds.gate.pc.SendProto(uproto.TypeDelEnemy, &uproto.DelEnemy{SrcRoleid: aliceID, DstRoleid: daveID, UclientSid: aliceUS})
	frDE := waitCrossProto(t, ds.gate, uproto.TypeDelEnemyRe)
	var deRe uproto.DelEnemyRe
	_ = deRe.Decode(gnet.NewReader(frDE.payload))
	if deRe.Retcode != 0 {
		t.Fatalf("unexpected DelEnemyRe: %+v", deRe)
	}
	_ = waitCrossProto(t, ds.line, uproto.TypeSyncSocialInfo)

	// 6. ExtraInfo for online Bob and uncached offline Dave (DB fallback)
	_ = ds.gate.pc.SendProto(uproto.TypeGetExtraInfo, &uproto.GetExtraInfo{SrcRoleid: aliceID, DstRoleid: bobID, UclientSid: aliceUS})
	frEX1 := waitCrossProto(t, ds.gate, uproto.TypeGetExtraInfoRe)
	var ex1 uproto.GetExtraInfoRe
	_ = ex1.Decode(gnet.NewReader(frEX1.payload))
	if ex1.Retcode != 0 || ex1.Extrainfo.Roleid != bobID || ex1.Extrainfo.Blonline != 1 {
		t.Fatalf("unexpected online ExtraInfo: %+v", ex1)
	}

	_ = ds.gate.pc.SendProto(uproto.TypeGetExtraInfo, &uproto.GetExtraInfo{SrcRoleid: aliceID, DstRoleid: daveID, UclientSid: aliceUS})
	frEX2 := waitCrossProto(t, ds.gate, uproto.TypeGetExtraInfoRe)
	var ex2 uproto.GetExtraInfoRe
	_ = ex2.Decode(gnet.NewReader(frEX2.payload))
	if ex2.Retcode != 0 || ex2.Extrainfo.Roleid != daveID || ex2.Extrainfo.Blonline != 0 {
		t.Fatalf("unexpected DB ExtraInfo: %+v", ex2)
	}

	// 7. DelFriend (Alice removes Bob) -> Bob Bltwoway cleared to 0
	_ = ds.gate.pc.SendProto(uproto.TypeDelFriend, &uproto.DelFriend{SrcRoleid: aliceID, DstRoleid: bobID, UclientSid: aliceUS})
	frDF := waitCrossProto(t, ds.gate, uproto.TypeDelFriendRe)
	var dfRe uproto.DelFriendRe
	_ = dfRe.Decode(gnet.NewReader(frDF.payload))
	if dfRe.Retcode != 0 || dfRe.DstRoleid != bobID {
		t.Fatalf("unexpected DelFriendRe: %+v", dfRe)
	}
	_ = waitCrossProto(t, ds.line, uproto.TypeSyncSocialInfo)
	if bobFL, ok := ds.ctrl.roles.GetFriendsCopy(bobID); !ok || len(bobFL.Friends) != 1 || bobFL.Friends[0].Bltwoway != 0 {
		t.Fatalf("expected Bob Friend[Alice] Bltwoway=0 after DelFriend, got %+v", bobFL.Friends)
	}

	// 8. Re-add Alice -> Bob to make two-way again, then Blacklist Bob (removes from friends & notifies Bob)
	_ = ds.gate.pc.SendProto(uproto.TypeAddFriend, &uproto.AddFriend{SrcRoleid: aliceID, DstRoleid: bobID, UclientSid: aliceUS})
	frReAdd := waitCrossProto(t, ds.gate, uproto.TypeAddFriendRe)
	var reAdd uproto.AddFriendRe
	_ = reAdd.Decode(gnet.NewReader(frReAdd.payload))
	if reAdd.Retcode != 0 || reAdd.Friendinfo.Bltwoway != 1 {
		t.Fatalf("expected Bltwoway=1 on re-add, got %+v", reAdd)
	}
	_ = waitCrossProto(t, ds.line, uproto.TypeSyncSocialInfo)
	_ = waitCrossProto(t, ds.gate, uproto.TypeFriendStatus)

	_ = ds.gate.pc.SendProto(uproto.TypeAddToBlackList, &uproto.AddToBlackList{SrcRoleid: aliceID, DstRoleid: bobID, UclientSid: aliceUS})
	frStBlk := waitCrossProto(t, ds.gate, uproto.TypeFriendStatus)
	var stBlk uproto.FriendStatus
	_ = stBlk.Decode(gnet.NewReader(frStBlk.payload))
	if stBlk.Status != FriendStAddedToBlack {
		t.Fatalf("expected FriendStAddedToBlack, got %+v", stBlk)
	}
	frBL := waitCrossProto(t, ds.gate, uproto.TypeAddToBlackListRe)
	var blRe uproto.AddToBlackListRe
	_ = blRe.Decode(gnet.NewReader(frBL.payload))
	if blRe.Retcode != 0 || blRe.Blackinfo.Roleid != bobID {
		t.Fatalf("unexpected AddToBlackListRe: %+v", blRe)
	}
	_ = waitCrossProto(t, ds.line, uproto.TypeSyncSocialInfo)
	_ = waitCrossProto(t, ds.line, uproto.TypeSyncSocialInfo)

	// Bob sending PrivateChat while blacklisted by Alice is dropped silently
	_ = ds.gate.pc.SendProto(uproto.TypePrivateChat, &uproto.PrivateChat{
		SrcRoleid: bobID,
		DstRoleid: aliceID,
		Msg:       uproto.EncodeUTF16LE("blocked msg"),
	})
	_ = ds.gate.pc.SendProto(uproto.TypeGetBlackList, &uproto.GetBlackList{Roleid: aliceID, UclientSid: aliceUS})
	frGBL := waitCrossProto(t, ds.gate, uproto.TypeGetBlackListRe)
	var gbl uproto.GetBlackListRe
	_ = gbl.Decode(gnet.NewReader(frGBL.payload))
	if len(gbl.Value) != 1 || gbl.Value[0].Roleid != bobID {
		t.Fatalf("unexpected GetBlackListRe: %+v", gbl)
	}

	// DelFromBlackList
	_ = ds.gate.pc.SendProto(uproto.TypeDelFromBlackList, &uproto.DelFromBlackList{SrcRoleid: aliceID, DstRoleid: bobID, UclientSid: aliceUS})
	frDBL := waitCrossProto(t, ds.gate, uproto.TypeDelFromBlackListRe)
	var dbl uproto.DelFromBlackListRe
	_ = dbl.Decode(gnet.NewReader(frDBL.payload))
	if dbl.Retcode != 0 {
		t.Fatalf("unexpected DelFromBlackListRe: %+v", dbl)
	}

	// 9. BlockPlayerMail (429): Carol sends Alice a mail, Alice blocks Carol's mails
	_ = ds.gate.pc.SendProto(uproto.TypePlayerSendMail, &uproto.PlayerSendMail{
		Roleid:       carolID,
		UclientSid:   carolUS,
		Receiver:     aliceID,
		ReceiverName: uproto.EncodeUTF16LE("Alice"),
		Context:      uproto.EncodeUTF16LE("spam"),
	})
	frMailRe := waitCrossProto(t, ds.gate, uproto.TypePlayerSendMailRe)
	var pmRe uproto.PlayerSendMailRe
	_ = pmRe.Decode(gnet.NewReader(frMailRe.payload))
	if pmRe.Retcode != 0 {
		t.Fatalf("PlayerSendMail failed: %+v", pmRe)
	}
	_ = waitCrossProto(t, ds.gate, uproto.TypeAnnounceNewMail)

	_ = ds.gate.pc.SendProto(uproto.TypeBlockPlayerMail, &uproto.BlockPlayerMail{
		Roleid:       aliceID,
		TargetRoleid: carolID,
		UclientSid:   aliceUS,
	})
	frBPM := waitCrossProto(t, ds.gate, uproto.TypeBlockPlayerMailRe)
	var bpm uproto.BlockPlayerMailRe
	_ = bpm.Decode(gnet.NewReader(frBPM.payload))
	if bpm.Retcode != 0 || len(bpm.MailIDs) != 1 || bpm.TargetRoleid != carolID {
		t.Fatalf("unexpected BlockPlayerMailRe: %+v", bpm)
	}

	// 10. Offline PrivateChat -> DBPutOfflineMessage -> survives GetRoleInfo ("messageboard") reload
	_ = ds.gate.pc.SendProto(uproto.TypePrivateChat, &uproto.PrivateChat{
		SrcRoleid: aliceID,
		DstRoleid: carolID,
		Msg:       uproto.EncodeUTF16LE("offline ping"),
	})
	time.Sleep(80 * time.Millisecond)

	// Force-evict Carol from in-memory role cache to verify DB load via GetRoleInfo ("messageboard" bucket)
	ds.ctrl.roles.mu.Lock()
	delete(ds.ctrl.roles.cached, carolID)
	ds.ctrl.roles.mu.Unlock()

	loginTestPlayer(t, ds, []byte("uid_s3"), carolID, carolUS, ic, oc)
	_ = ds.gate.pc.SendProto(uproto.TypeGetMailAndFriend, &uproto.GetMailAndFriend{
		Roleid:     carolID,
		FriendVer:  0,
		UclientSid: carolUS,
	})
	frCGMF := waitCrossProto(t, ds.gate, uproto.TypeGetMailAndFriendRe)
	var cgmf uproto.GetMailAndFriendRe
	_ = cgmf.Decode(gnet.NewReader(frCGMF.payload))
	if len(cgmf.Messages) != 1 || cgmf.Messages[0].Roleid != aliceID {
		t.Fatalf("expected offline message reloaded via GetRoleInfo, got %+v", cgmf.Messages)
	}

	if unknown, ok := ds.ctrl.Stats()["unknown_ids"].(map[uint32]uint64); !ok || len(unknown) != 0 {
		t.Fatalf("expected empty unknown_ids, got %#v", ds.ctrl.Stats()["unknown_ids"])
	}
}
