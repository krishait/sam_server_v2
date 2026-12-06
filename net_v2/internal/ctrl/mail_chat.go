package ctrl

import (
	"bytes"
	"time"

	"samnet/internal/uproto"
)

// PostOffice routes all mail protocols between Gate, GS, and DB.
type PostOffice struct {
	srv *Server
}

func newPostOffice(srv *Server) *PostOffice {
	return &PostOffice{srv: srv}
}

func (po *PostOffice) announceUnreadToGate(gateSID uint32, roleID int64, uclientSID uint32) {
	resBytes, err := po.srv.db.CallRPCSync(uproto.TypeDBGetMailList, &uproto.RoleId{Id: roleID}, 10*time.Second)
	if err != nil {
		return
	}
	var dbRes uproto.DBGetMailListRes
	if decodeProto(resBytes, &dbRes) != nil || dbRes.Retcode != uproto.ErrSuccess {
		return
	}
	var unreadIDs []uint16
	for _, h := range dbRes.MailList {
		if h.Attribute&0x01 != 0 {
			unreadIDs = append(unreadIDs, h.Id)
		}
	}
	if len(unreadIDs) > 0 && gateSID != 0 {
		_ = po.srv.gates.SendProtoToGate(gateSID, uproto.TypeAnnounceNewMail, &uproto.AnnounceNewMail{
			Roleid:      roleID,
			UclientSid:  uclientSID,
			UnreadCount: int32(len(unreadIDs)),
			MailIDs:     unreadIDs,
		})
	}
}

func (po *PostOffice) replyGate(p *PeerConn, roleID int64, typeID uint32, msg gnetEncoder) {
	if online, ok := po.srv.roles.GetOnline(roleID); ok && online.GateSID != 0 {
		_ = po.srv.gates.SendProtoToGate(online.GateSID, typeID, msg)
		return
	}
	if p != nil {
		_ = p.SendProto(typeID, msg)
	}
}

func (po *PostOffice) sendGateOnly(roleID int64, typeID uint32, msg gnetEncoder) {
	if online, ok := po.srv.roles.GetOnline(roleID); ok && online.GateSID != 0 {
		_ = po.srv.gates.SendProtoToGate(online.GateSID, typeID, msg)
	}
}

func (po *PostOffice) roleLevel(roleID int64) int32 {
	if online, ok := po.srv.roles.GetOnline(roleID); ok && online.Level > 0 {
		return int32(online.Level)
	}
	if c, ok := po.srv.roles.GetCached(roleID); ok && c.Info.Level > 0 {
		return int32(c.Info.Level)
	}
	return 1
}

func (po *PostOffice) sendVDataEndSync(p *PeerConn, roleID int64, retcode int32, vdata uproto.VitalRoleData) {
	msg := &uproto.VDataEndSync{
		TID:     0,
		Retcode: retcode,
		Roleid:  roleID,
		Vdata:   vdata,
	}
	if p != nil {
		_ = p.SendProto(uproto.TypeVDataEndSync, msg)
		return
	}
	if online, ok := po.srv.roles.GetOnline(roleID); ok && online.LineID > 0 {
		_ = po.srv.lines.SendProtoToLine(online.LineID, uproto.TypeVDataEndSync, msg)
	}
}

func (po *PostOffice) CheckMailOnLogin(roleID int64, gateSID, uclientSID uint32) {
	po.announceUnreadToGate(gateSID, roleID, uclientSID)
}

func (po *PostOffice) HandleCheckNewMail(p *PeerConn, body []byte) {
	var msg uproto.CheckNewMail
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	gateSID := p.sid
	if online, ok := po.srv.roles.GetOnline(msg.Roleid); ok && online.GateSID != 0 {
		gateSID = online.GateSID
	}
	po.announceUnreadToGate(gateSID, msg.Roleid, msg.UclientSid)
}

func (po *PostOffice) HandleGetMailList(p *PeerConn, body []byte) {
	var msg uproto.GetMailList
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	resBytes, err := po.srv.db.CallRPCSync(uproto.TypeDBGetMailList, &uproto.RoleId{Id: msg.Roleid}, 10*time.Second)
	re := &uproto.GetMailListRe{
		Retcode:    uproto.ErrCommunication,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if err == nil {
		var dbRes uproto.DBGetMailListRes
		if decodeProto(resBytes, &dbRes) == nil {
			re.Retcode = dbRes.Retcode
			re.MailList = dbRes.MailList
		} else {
			re.Retcode = uproto.ErrDBDecode
		}
	}
	po.replyGate(p, msg.Roleid, uproto.TypeGetMailListRe, re)
}

func (po *PostOffice) HandleGetMail(p *PeerConn, body []byte) {
	var msg uproto.GetMail
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	resBytes, err := po.srv.db.CallRPCSync(uproto.TypeDBGetMail, &uproto.MailID{
		Roleid: msg.Roleid,
		MailId: msg.MailID,
	}, 10*time.Second)
	re := &uproto.GetMailRe{
		Retcode:    uproto.ErrCommunication,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if err == nil {
		var dbRes uproto.DBGetMailRes
		if decodeProto(resBytes, &dbRes) == nil {
			re.Retcode = int32(dbRes.Retcode)
			re.Mail = dbRes.Mail
		} else {
			re.Retcode = uproto.ErrDBDecode
		}
	}
	po.replyGate(p, msg.Roleid, uproto.TypeGetMailRe, re)
}

func (po *PostOffice) HandleGetMailAttach(p *PeerConn, fromLine bool, body []byte) {
	var msg uproto.GetMailAttach
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	roleLevel := po.roleLevel(msg.Roleid)
	req := &uproto.DBGetMailAttachReq{
		MailId:    uproto.MailID{Roleid: msg.Roleid, MailId: msg.MailID},
		Vdata:     msg.Vdata,
		RoleLevel: roleLevel,
	}

	resBytes, err := po.srv.db.CallRPCSync(uproto.TypeDBGetMailAttach, req, 10*time.Second)
	re := &uproto.GetMailAttachRe{
		Retcode:    uproto.ErrCommunication,
		MailID:     msg.MailID,
		UclientSid: msg.UclientSid,
	}
	syncRetcode := int32(uproto.ErrCommunication)
	var dbRes uproto.DBGetMailAttachRes
	if err == nil {
		if decodeProto(resBytes, &dbRes) == nil {
			syncRetcode = dbRes.Retcode
			re.Retcode = dbRes.Retcode
			re.NewReceiver = dbRes.NewReceiver
		} else {
			syncRetcode = uproto.ErrDBDecode
			re.Retcode = uproto.ErrDBDecode
		}
	}
	if fromLine {
		if syncRetcode == uproto.ErrSuccess && (dbRes.Exp > 0 || dbRes.ReputationInfo.ReputationId != 0 || dbRes.ReputationInfo.Reputation != 0) {
			var reps []uproto.ReputationInfo
			if dbRes.ReputationInfo.ReputationId != 0 || dbRes.ReputationInfo.Reputation != 0 {
				reps = []uproto.ReputationInfo{dbRes.ReputationInfo}
			}
			_ = p.SendProto(uproto.TypeGetExpFromMail, &uproto.GetExpFromMail{
				MailId:      uproto.MailID{Roleid: msg.Roleid, MailId: msg.MailID},
				Exp:         dbRes.Exp,
				RoleLevel:   roleLevel,
				Reputations: reps,
			})
		}
		po.sendVDataEndSync(p, msg.Roleid, syncRetcode, dbRes.Vdata)
		po.sendGateOnly(msg.Roleid, uproto.TypeGetMailAttachRe, re)
		return
	}
	po.replyGate(p, msg.Roleid, uproto.TypeGetMailAttachRe, re)
}

func (po *PostOffice) HandleGetAllMailAttach(p *PeerConn, body []byte) {
	var msg uproto.GetAllMailAttach
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if online, ok := po.srv.roles.GetOnline(msg.Roleid); ok && online.LineID > 0 {
		_ = po.srv.lines.SendProtoToLine(online.LineID, uproto.TypeGetAllMailAttach, &msg)
		return
	}
	po.replyGate(p, msg.Roleid, uproto.TypeGetAllMailAttachRe, &uproto.GetAllMailAttachRe{
		Retcode:    uproto.ErrCommunication,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	})
}

func (po *PostOffice) HandleGGetAllMailAttach(p *PeerConn, body []byte) {
	var msg uproto.GGetAllMailAttach
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	resBytes, err := po.srv.db.CallRPCSync(uproto.TypeDBGetAllMailAttach, &uproto.DBGetAllMailAttachReq{
		Roleid: msg.Roleid,
		Vdata:  msg.Vdata,
	}, 10*time.Second)

	re := &uproto.GetAllMailAttachRe{
		Retcode:    uproto.ErrCommunication,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	syncRetcode := int32(uproto.ErrCommunication)
	var dbRes uproto.DBGetAllMailAttachRes
	var partialOrFullOK bool
	if err == nil {
		if decodeProto(resBytes, &dbRes) == nil {
			re.Retcode = dbRes.Retcode
			re.MailIDs = dbRes.MailIds
			syncRetcode = dbRes.Retcode
			partialOrFullOK = dbRes.Retcode == uproto.ErrSuccess || (dbRes.Retcode > 0x132 && dbRes.Retcode <= 0x135)
			if partialOrFullOK {
				if dbRes.Exp > 0 || len(dbRes.Reputations) > 0 {
					_ = p.SendProto(uproto.TypeGetExpFromMail, &uproto.GetExpFromMail{
						MailId:      uproto.MailID{Roleid: msg.Roleid, MailId: 0},
						Exp:         dbRes.Exp,
						RoleLevel:   po.roleLevel(msg.Roleid),
						Reputations: dbRes.Reputations,
					})
				}
				if syncRetcode > 0x132 && syncRetcode <= 0x135 {
					syncRetcode = uproto.ErrSuccess
				}
			}
		} else {
			syncRetcode = uproto.ErrDBDecode
			re.Retcode = uproto.ErrDBDecode
		}
	}

	po.sendGateOnly(msg.Roleid, uproto.TypeGetAllMailAttachRe, re)
	if partialOrFullOK {
		if listBytes, listErr := po.srv.db.CallRPCSync(uproto.TypeDBGetMailList, &uproto.RoleId{Id: msg.Roleid}, 10*time.Second); listErr == nil {
			var listRes uproto.DBGetMailListRes
			if decodeProto(listBytes, &listRes) == nil && listRes.Retcode == uproto.ErrSuccess {
				po.sendGateOnly(msg.Roleid, uproto.TypeGetMailListRe, &uproto.GetMailListRe{
					Retcode:    uproto.ErrSuccess,
					Roleid:     msg.Roleid,
					UclientSid: msg.UclientSid,
					MailList:   listRes.MailList,
				})
			}
		}
	}
	po.sendVDataEndSync(p, msg.Roleid, syncRetcode, dbRes.Vdata)
}

func (po *PostOffice) HandleDeleteMail(p *PeerConn, body []byte) {
	var msg uproto.DeleteMail
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	resBytes, err := po.srv.db.CallRPCSync(uproto.TypeDBDeleteMail, &uproto.DBDeleteMailReq{
		Roleid:  msg.Roleid,
		MailIds: []uint16{msg.MailID},
		Reason:  0,
	}, 10*time.Second)
	re := &uproto.DeleteMailRe{
		Retcode:    uproto.ErrCommunication,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		MailID:     msg.MailID,
	}
	if err == nil {
		var dbRes uproto.Integer
		if decodeProto(resBytes, &dbRes) == nil {
			re.Retcode = dbRes.Value
		} else {
			re.Retcode = uproto.ErrDBDecode
		}
	}
	po.replyGate(p, msg.Roleid, uproto.TypeDeleteMailRe, re)
}

func (po *PostOffice) HandlePreserveMail(p *PeerConn, body []byte) {
	var msg uproto.PreserveMail
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	resBytes, err := po.srv.db.CallRPCSync(uproto.TypeDBSetMailAttr, &uproto.DBSetMailAttrReq{
		MailId:    uproto.MailID{Roleid: msg.Roleid, MailId: msg.MailID},
		AttrType:  2, // preserve bit
		AttrValue: msg.Preserve,
	}, 10*time.Second)
	re := &uproto.PreserveMailRe{
		Retcode:    uproto.ErrCommunication,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		MailID:     msg.MailID,
		Preserve:   msg.Preserve,
	}
	if err == nil {
		var dbRes uproto.DBSetMailAttrRes
		if decodeProto(resBytes, &dbRes) == nil {
			re.Retcode = dbRes.Retcode
		} else {
			re.Retcode = uproto.ErrDBDecode
		}
	}
	po.replyGate(p, msg.Roleid, uproto.TypePreserveMailRe, re)
}

func (po *PostOffice) HandlePlayerSendMail(p *PeerConn, fromLine bool, body []byte) {
	var msg uproto.PlayerSendMail
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var vd uproto.VitalRoleData
	if len(msg.Vdata) > 0 {
		_ = decodeProto(msg.Vdata, &vd)
	}
	senderName := msg.SenderName
	if online, ok := po.srv.roles.GetOnline(msg.Roleid); ok && len(online.Name) > 0 {
		senderName = online.Name
	} else if c, ok := po.srv.roles.GetCached(msg.Roleid); ok && len(c.Info.Name) > 0 {
		senderName = c.Info.Name
	}

	const errMailSendSelf int32 = 0x12f // 303: cannot send mail to self
	if (msg.Receiver > 0 && msg.Receiver == msg.Roleid) ||
		(len(senderName) > 0 && len(msg.ReceiverName) > 0 && bytes.Equal(senderName, msg.ReceiverName)) {
		re := &uproto.PlayerSendMailRe{
			Retcode:      errMailSendSelf,
			Roleid:       msg.Roleid,
			UclientSid:   msg.UclientSid,
			Receiver:     msg.Receiver,
			AttachObjNum: msg.AttachObjNum,
			AttachObjPos: msg.AttachObjPos,
		}
		if fromLine {
			po.sendVDataEndSync(p, msg.Roleid, errMailSendSelf, uproto.VitalRoleData{})
			po.sendGateOnly(msg.Roleid, uproto.TypePlayerSendMailRe, re)
		} else {
			po.replyGate(p, msg.Roleid, uproto.TypePlayerSendMailRe, re)
		}
		return
	}

	// Legacy PlayerSendMail::MakeMail stores the sender's character name in both
	// Header.Title and Header.SenderName (client sends recipient name in msg.Title).
	headerTitle := msg.Title
	if len(senderName) > 0 {
		headerTitle = senderName
	}
	dbReq := &uproto.DBSendMailReq{
		Mail: uproto.Mail{
			Header: uproto.MailHeader{
				Sender:     msg.Roleid,
				SenderType: 0,
				Receiver:   msg.Receiver,
				Title:      headerTitle,
				SendTime:   int32(time.Now().Unix()),
				Attribute:  0x01,
				SenderName: senderName,
			},
			Context: msg.Context,
		},
		ReceiverName: msg.ReceiverName,
		Vdata:        vd,
	}
	resBytes, err := po.srv.db.CallRPCSync(uproto.TypeDBSendMail, dbReq, 10*time.Second)
	re := &uproto.PlayerSendMailRe{
		Retcode:      uproto.ErrCommunication,
		Roleid:       msg.Roleid,
		UclientSid:   msg.UclientSid,
		Receiver:     msg.Receiver,
		AttachObjNum: msg.AttachObjNum,
		AttachObjPos: msg.AttachObjPos,
	}
	var recvID int64
	var syncVdata uproto.VitalRoleData
	if err == nil {
		var dbRes uproto.DBSendMailRes
		if decodeProto(resBytes, &dbRes) == nil {
			re.Retcode = dbRes.Retcode
			recvID = dbRes.ReceiverRoleid
			syncVdata = dbRes.Vdata
			if recvID > 0 {
				re.Receiver = recvID
			}
		} else {
			re.Retcode = uproto.ErrDBDecode
		}
	}
	if fromLine {
		po.sendVDataEndSync(p, msg.Roleid, re.Retcode, syncVdata)
		po.sendGateOnly(msg.Roleid, uproto.TypePlayerSendMailRe, re)
	} else {
		po.replyGate(p, msg.Roleid, uproto.TypePlayerSendMailRe, re)
	}
	if re.Retcode == uproto.ErrSuccess && recvID > 0 {
		if online, ok := po.srv.roles.GetOnline(recvID); ok {
			go po.announceUnreadToGate(online.GateSID, online.RoleID, online.UclientSid)
		}
	}
}

func (po *PostOffice) HandleSystemSendMail(body []byte) {
	var msg uproto.SystemSendMail
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.Mail.Header.SenderType == 0 {
		msg.Mail.Header.SenderType = 2
	}
	if msg.Mail.Header.SendTime == 0 {
		msg.Mail.Header.SendTime = int32(time.Now().Unix())
	}
	msg.Mail.Header.Attribute |= 0x01
	resBytes, err := po.srv.db.CallRPCSync(uproto.TypeDBSendMail, &uproto.DBSendMailReq{
		Mail: msg.Mail,
	}, 10*time.Second)
	if err != nil {
		return
	}
	var dbRes uproto.DBSendMailRes
	if decodeProto(resBytes, &dbRes) == nil && dbRes.Retcode == uproto.ErrSuccess && dbRes.ReceiverRoleid > 0 {
		if online, ok := po.srv.roles.GetOnline(dbRes.ReceiverRoleid); ok {
			go po.announceUnreadToGate(online.GateSID, online.RoleID, online.UclientSid)
		}
	}
}

// --- Chat & billing/utility routing ---

func (s *Server) handlePublicChat(p *PeerConn, body []byte) {
	var msg uproto.PublicChat
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.Channel == 2 && s.teams != nil {
		s.teams.HandlePublicTeamChat(&msg)
		return
	}
	var name []byte
	vip := msg.SrcVip
	if online, ok := s.roles.GetOnline(msg.Roleid); ok {
		name = online.Name
		if online.VipLevel > vip {
			vip = online.VipLevel
		}
	} else if c, ok := s.roles.GetCached(msg.Roleid); ok {
		name = c.Info.Name
	}

	s.gates.BroadcastProto(uproto.TypeWorldChat, &uproto.WorldChat{
		Channel: msg.Channel,
		Emotion: msg.Emotion,
		SrcVip:  vip,
		Roleid:  msg.Roleid,
		Name:    name,
		Msg:     msg.Msg,
		Data:    msg.Data,
	})
}

func (s *Server) handlePrivateChat(p *PeerConn, body []byte) {
	var msg uproto.PrivateChat
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var target *OnlineRole
	if msg.DstRoleid > 0 {
		target, _ = s.roles.GetOnline(msg.DstRoleid)
	}
	if target == nil && len(msg.DstName) > 0 {
		target, _ = s.roles.FindOnlineByName(msg.DstName)
		if target != nil {
			msg.DstRoleid = target.RoleID
		}
	}
	if target != nil {
		_ = s.gates.SendProtoToGate(target.GateSID, uproto.TypePrivateChat, &msg)
		if target.GateSID != p.sid {
			_ = p.SendProto(uproto.TypePrivateChat, &msg)
		}
		return
	}
	s.gates.BroadcastProto(uproto.TypePrivateChat, &msg)
}

func (s *Server) handleGetChargeAwardInfo(body []byte) {
	_ = s.db.SendFrame(uproto.TypeGetChargeAwardInfo, body)
}

func (s *Server) handleChargeAwardNotify(body []byte) {
	var notify uproto.ChargeAwardNotify
	if err := decodeProto(body, &notify); err != nil {
		return
	}
	if notify.Roleid > 0 {
		if online, ok := s.roles.GetOnline(notify.Roleid); ok {
			_ = s.gates.SendToGate(online.GateSID, uproto.TypeChargeAwardNotify, body)
			return
		}
	}
	if len(notify.Accountid) > 0 {
		if sess := s.acct.Get(notify.Accountid); sess != nil && sess.GateSID != 0 {
			_ = s.gates.SendToGate(sess.GateSID, uproto.TypeChargeAwardNotify, body)
			return
		}
	}
	s.gates.BroadcastFrame(uproto.TypeChargeAwardNotify, body)
}

func (s *Server) handleGetAccountInviteInfo(p *PeerConn, body []byte) {
	var msg uproto.GetAccountInviteInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if s.hestia != nil && s.hestia.Connected() {
		if s.hestia.SendFrame(uproto.TypeGetAccountInviteInfo, body) == nil {
			return
		}
	}
	var uclientSID uint32
	if online, ok := s.roles.GetOnline(msg.Roleid); ok {
		uclientSID = online.UclientSid
	} else if sess := s.acct.Get(msg.Accountid); sess != nil {
		uclientSID = sess.UclientSid
	}
	_ = p.SendProto(uproto.TypeGetAccountInviteInfoRe, &uproto.GetAccountInviteInfoRe{
		Roleid:     msg.Roleid,
		UclientSid: uclientSID,
	})
}

func (s *Server) handleQueryRedPacketBrief(p *PeerConn, body []byte) {
	var msg uproto.QueryRedPacketBrief
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	_ = p.SendProto(uproto.TypeQueryRedPacketBriefRe, &uproto.QueryRedPacketBriefRe{
		Roleid: msg.Roleid,
	})
}

func (po *PostOffice) HandleGetMailAndFriend(p *PeerConn, body []byte) {
	var msg uproto.GetMailAndFriend
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var unreadCount int32
	if resBytes, err := po.srv.db.CallRPCSync(uproto.TypeDBGetMailList, &uproto.RoleId{Id: msg.Roleid}, 10*time.Second); err == nil {
		var dbRes uproto.DBGetMailListRes
		if decodeProto(resBytes, &dbRes) == nil && dbRes.Retcode == uproto.ErrSuccess {
			for _, h := range dbRes.MailList {
				if h.Attribute&0x01 != 0 {
					unreadCount++
				}
			}
		}
	}
	var fl uproto.FriendList
	if c := po.srv.ensureCachedRole(msg.Roleid); c != nil {
		fl = c.Friends
	}
	_ = p.SendProto(uproto.TypeGetMailAndFriendRe, &uproto.GetMailAndFriendRe{
		Retcode:         uproto.ErrSuccess,
		Roleid:          msg.Roleid,
		FriendVer:       msg.FriendVer,
		UnreadMailCount: unreadCount,
		TempFriendCount: int32(len(fl.Tempfriends)),
		BlackCount:      int32(len(fl.Blacklist)),
		Friends:         fl.Friends,
		UclientSid:      msg.UclientSid,
	})
}

func (s *Server) handleQueryNewNotify(p *PeerConn, body []byte) {
	var msg uproto.QueryNewNotify
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	_ = p.SendProto(uproto.TypeQueryNewNotifyRe, &uproto.QueryNewNotifyRe{
		Roleid:     msg.Roleid,
		Flag:       0,
		UclientSid: msg.UclientSid,
	})
}

func (s *Server) handleGetIntimeTop(p *PeerConn, body []byte) {
	if s.tops != nil {
		s.tops.HandleGetIntimeTop(s, p, body)
		return
	}
	var msg uproto.GetIntimeTop
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	_ = p.SendProto(uproto.TypeGetIntimeTopRe, &uproto.GetIntimeTopRe{
		TID:        msg.TID,
		SelfRank:   0,
		UclientSid: msg.UclientSid,
		MaxSize:    0,
		PageID:     msg.PageID,
	})
}

func (s *Server) handleGetLeagueActivity(p *PeerConn, body []byte) {
	var msg uproto.GetLeagueActivity
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	_ = p.SendProto(uproto.TypeGetLeagueActivityRe, &uproto.GetLeagueActivityRe{
		Retcode:      uproto.ErrSuccess,
		Roleid:       msg.Roleid,
		UclientSid:   msg.UclientSid,
		ActivityType: msg.ActivityType,
	})
}

func (s *Server) handleGetAllMapOwnerLeague(p *PeerConn, body []byte) {
	var msg uproto.GetAllMapOwnerLeague
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	_ = p.SendProto(uproto.TypeGetAllMapOwnerLeagueRe, &uproto.GetAllMapOwnerLeagueRe{
		Retcode:    uproto.ErrSuccess,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	})
}

func (s *Server) handleGetLeagueActivityCfg(p *PeerConn, body []byte) {
	var msg uproto.GetLeagueActivityCfg
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	_ = p.SendProto(uproto.TypeGetLeagueActivityCfgRe, &uproto.GetLeagueActivityCfgRe{
		Retcode:    uproto.ErrSuccess,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		ActType:    msg.ActType,
		RemainTime: 0,
	})
}

