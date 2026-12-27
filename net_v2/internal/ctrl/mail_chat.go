package ctrl

import (
	"bytes"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

const errMailBadWord int32 = 0x1d // 29: forbidden word in mail title/content

// PostOffice routes all mail protocols between Gate, GS, and DB.
type PostOffice struct {
	srv      *Server
	mu       sync.RWMutex
	badWords []string
}

func newPostOffice(srv *Server) *PostOffice {
	po := &PostOffice{srv: srv}
	if srv != nil && srv.cfg.MailBadWordsFile != "" {
		raw, err := os.ReadFile(srv.cfg.MailBadWordsFile)
		if err != nil {
			log.Printf("ctrl[mail] warning reading bad_words_file %q: %v", srv.cfg.MailBadWordsFile, err)
		} else {
			po.SetBadWords(strings.Split(string(raw), "\n"))
		}
	}
	return po
}

// SetBadWords configures case-insensitive forbidden substrings for player mail.
func (po *PostOffice) SetBadWords(words []string) {
	var clean []string
	for _, w := range words {
		w = strings.TrimSpace(w)
		if w == "" || strings.HasPrefix(w, "#") {
			continue
		}
		clean = append(clean, strings.ToLower(w))
	}
	po.mu.Lock()
	po.badWords = clean
	po.mu.Unlock()
}

func (po *PostOffice) hasBadWord(rawUTF16 []byte) bool {
	if len(rawUTF16) == 0 {
		return false
	}
	po.mu.RLock()
	words := po.badWords
	po.mu.RUnlock()
	if len(words) == 0 {
		return false
	}
	text := strings.ToLower(uproto.DecodeUTF16LE(rawUTF16))
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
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
		if syncRetcode == uproto.ErrSuccess && (dbRes.Exp > 0 || dbRes.AddCashReputation > 0 || dbRes.ReputationInfo.ReputationId != 0 || dbRes.ReputationInfo.Reputation != 0) {
			var reps []uproto.ReputationInfo
			if dbRes.ReputationInfo.ReputationId != 0 || dbRes.ReputationInfo.Reputation != 0 {
				reps = []uproto.ReputationInfo{dbRes.ReputationInfo}
			}
			_ = p.SendProto(uproto.TypeGetExpFromMail, &uproto.GetExpFromMail{
				MailId:            uproto.MailID{Roleid: msg.Roleid, MailId: msg.MailID},
				Exp:               dbRes.Exp,
				AddCashReputation: dbRes.AddCashReputation, // VIP experience, not the role's level
				Reputations:       reps,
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
				if dbRes.Exp > 0 || dbRes.AddCashReputation > 0 || len(dbRes.Reputations) > 0 {
					_ = p.SendProto(uproto.TypeGetExpFromMail, &uproto.GetExpFromMail{
						MailId:            uproto.MailID{Roleid: msg.Roleid, MailId: 0},
						Exp:               dbRes.Exp,
						AddCashReputation: dbRes.AddCashReputation,
						Reputations:       dbRes.Reputations,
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

	const errMailAttachLevel int32 = 0x1af // 431: level too low to mail an item
	refuse := func(code int32) {
		re := &uproto.PlayerSendMailRe{Retcode: code, Roleid: msg.Roleid, UclientSid: msg.UclientSid,
			Receiver: msg.Receiver, AttachObjNum: msg.AttachObjNum, AttachObjPos: msg.AttachObjPos}
		if fromLine {
			po.sendVDataEndSync(p, msg.Roleid, code, uproto.VitalRoleData{})
			po.sendGateOnly(msg.Roleid, uproto.TypePlayerSendMailRe, re)
		} else {
			po.replyGate(p, msg.Roleid, uproto.TypePlayerSendMailRe, re)
		}
	}
	if msg.AttachObjNum != 0 {
		if po.roleLevel(msg.Roleid) <= 4 {
			refuse(errMailAttachLevel)
			return
		}
		if po.srv.playerMailTradeForbidden(msg.Roleid) { // forbid_manager.go
			refuse(retcodeForbidTrade)
			return
		}
		if !fromLine { // only a line sends the bag
			refuse(uproto.ErrDBVerifyFailed)
			return
		}
	}
	const errMailSendSelf int32 = 0x12f // 303: cannot send mail to self
	const errMailNonFriendLen int32 = 0x2b
	const maxNonFriendMailBytes = 40 // 20 UTF-16LE chars
	if (msg.Receiver > 0 && msg.Receiver == msg.Roleid) ||
		(len(senderName) > 0 && len(msg.ReceiverName) > 0 && bytes.Equal(senderName, msg.ReceiverName)) {
		refuse(errMailSendSelf)
		return
	}
	if len(msg.Context) > maxNonFriendMailBytes && !po.isFriend(msg.Roleid, msg.Receiver, msg.ReceiverName) {
		refuse(errMailNonFriendLen)
		return
	}
	if po.hasBadWord(msg.Title) || po.hasBadWord(msg.Context) {
		refuse(errMailBadWord)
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
	if msg.AttachObjNum != 0 { // MakeMail names the place, db takes the item out of Vdata
		dbReq.Mail.Header.Attribute |= 0x02
		dbReq.Mail.AttachObjs = []uproto.RoleItem{{Location: msg.Location, Pos: msg.AttachObjPos, TotalCount: msg.AttachObjNum}}
	}
	if fromLine {
		dbReq.Cost = po.mailCost()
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

func (po *PostOffice) isFriend(senderID, receiverID int64, receiverName []byte) bool {
	fl, ok := po.srv.roles.GetFriendsCopy(senderID)
	if !ok {
		return false
	}
	for _, f := range fl.Friends {
		if (receiverID > 0 && f.Roleid == receiverID) ||
			(len(receiverName) > 0 && bytes.Equal(f.Name, receiverName)) {
			return true
		}
	}
	return false
}

// mailCost is PostOffice::GetSendMailCostMoney: what a mail to a player costs.
func (po *PostOffice) mailCost() (cost int32) {
	el, err := po.srv.elements()
	if err != nil {
		return 0
	}
	eachRecord(el, "SPECIAL_ID_CONFIG", func(r *gamedata.Record) { cost = recInt(r, "send_mail_cost_money") })
	return max(0, cost)
}

// systemMailAttr is what SystemSendMail::Handle marks: unread and the kinds of
// attachments. The client shows "take" only by these bits, and a gs line
// leaves them empty.
func systemMailAttr(m *uproto.SystemSendMail) uint8 {
	a, v := uint8(0x01), &m.Mail
	if len(v.AttachObjs) > 0 {
		a |= 0x02
	}
	if v.AttachMoney != 0 {
		a |= 0x04
	}
	if v.AttachBindCash != 0 {
		a |= 0x08
	}
	if v.AttachExp != 0 && v.Header.Attribute&0x40 == 0 { // 0x40: reputation in AttachExp
		a |= 0x10
	}
	if m.ForceAttachCash == 1 && v.AttachCash != 0 {
		a |= 0x20
	}
	return a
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
	msg.Mail.Header.Attribute |= systemMailAttr(&msg)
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
	if s.handlePublicLeagueChat(&msg) { // channel 4: guild members only (social_ext.go)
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

// chatCrossChannel is the chat of all servers (UENetDef.ChatChannel.CROSS).
const chatCrossChannel = 10

// handleLineChatBroadCast is ChatBroadCast::Handle for a message of a line. The
// words of a player go to the clients as WorldChat with the name, as they may
// not know the role; what a player writes to all servers goes to the central
// ctrl too, with u8 length + name in front of the data. NPCs and system
// messages (role below 16) go on as they are.
func (s *Server) handleLineChatBroadCast(body []byte) {
	var msg uproto.ChatBroadCast
	if decodeProto(body, &msg) != nil {
		return
	}
	name := s.chatName(msg.SrcRoleid)
	if len(name) == 0 {
		s.gates.BroadcastFrame(uproto.TypeChatBroadCast, body)
		return
	}
	s.castPlayerChat(&msg, name, msg.Data)
	if msg.Channel != chatCrossChannel || len(name) > 255 {
		return
	}
	msg.Data = append(append([]byte{uint8(len(name))}, name...), msg.Data...)
	if s.cfg.CentralCS {
		s.relayChatToClusters(nil, encodeMsgLocal(&msg))
	} else if s.CanCross() {
		_ = s.central.SendProto(uproto.TypeChatBroadCast, &msg)
	}
}

// handleCrossChatBroadCast shows a message of another cluster.
func (s *Server) handleCrossChatBroadCast(body []byte) {
	var msg uproto.ChatBroadCast
	if decodeProto(body, &msg) != nil {
		return
	}
	if msg.Channel == chatCrossChannel && msg.SrcRoleid >= 16 && len(msg.Data) > 0 {
		if n := int(msg.Data[0]); n > 0 && len(msg.Data) > n {
			s.castPlayerChat(&msg, msg.Data[1:1+n], msg.Data[1+n:])
			return
		}
	}
	s.gates.BroadcastFrame(uproto.TypeChatBroadCast, body)
}

// relayChatToClusters gives a message to every cluster but the one it is from
// (central ctrl only).
func (s *Server) relayChatToClusters(from *PeerConn, body []byte) {
	if !s.cfg.CentralCS || s.centralHub == nil {
		return
	}
	var cid int32
	if from != nil {
		cid = s.centralHub.ClusterIDForPeer(from)
	}
	s.centralHub.mu.RLock()
	defer s.centralHub.mu.RUnlock()
	for ocid, info := range s.centralHub.byCluster {
		if ocid != cid && info.Peer != nil {
			_ = info.Peer.SendFrame(uproto.TypeChatBroadCast, body)
		}
	}
}

func (s *Server) castPlayerChat(msg *uproto.ChatBroadCast, name, data []byte) {
	s.gates.BroadcastProto(uproto.TypeWorldChat, &uproto.WorldChat{Channel: msg.Channel, Emotion: msg.Emotion, SrcVip: msg.SrcVip,
		Roleid: msg.SrcRoleid, Name: name, Msg: msg.Msg, Data: data})
}

// chatName is the name of a player, nil for the rest.
func (s *Server) chatName(roleID int64) []byte {
	if roleID < 16 {
		return nil
	}
	if o, ok := s.roles.GetOnline(roleID); ok && len(o.Name) > 0 {
		return o.Name
	}
	if c, ok := s.roles.GetCached(roleID); ok {
		return c.Info.Name
	}
	return nil
}

func (s *Server) handleGetChargeAwardInfo(body []byte) {
	_ = s.db.SendFrame(uproto.TypeGetChargeAwardInfo, body)
}

func (s *Server) handleChargeAwardNotify(body []byte) {
	var notify uproto.ChargeAwardNotify
	if err := decodeProto(body, &notify); err != nil {
		return
	}
	// ChargeAwardNotify::Handle: an online role gets it with its uclient_sid
	// (gamedb sends 0 after AddCash); nobody online -> dropped (the original
	// never broadcasts it).
	if notify.Roleid > 0 {
		if online, ok := s.roles.GetOnline(notify.Roleid); ok {
			if online.GateSID == 0 { // offline robot: no client
				return
			}
			if notify.UclientSid == 0 && online.UclientSid != 0 {
				notify.UclientSid = online.UclientSid
				body = encodeMsgLocal(&notify)
			}
			_ = s.gates.SendToGate(online.GateSID, uproto.TypeChargeAwardNotify, body)
			return
		}
	}
	if len(notify.Accountid) > 0 {
		if sess := s.acct.Get(notify.Accountid); sess != nil && sess.GateSID != 0 && notify.UclientSid != 0 {
			_ = s.gates.SendToGate(sess.GateSID, uproto.TypeChargeAwardNotify, body)
		}
	}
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
	s.handleLeagueActivityGet(p, body) // league_activity.go
}

func (s *Server) handleGetAllMapOwnerLeague(p *PeerConn, body []byte) {
	s.handleAllMapOwnerLeague(p, body) // league_activity.go
}

func (s *Server) handleGetLeagueActivityCfg(p *PeerConn, body []byte) {
	s.handleLeagueActivityCfg(p, body) // league_activity.go
}
