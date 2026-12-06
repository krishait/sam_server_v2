package ctrl

import (
	"bytes"
	"encoding/binary"
	"log"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// Social / guild additions ported from the original ctrl (2026-12-06):
//
//   - SendFlowers (153, GS) -> DBSendFlowers (154) -> VDataEndSync to GS,
//     SendFlowers_Re to gate and GS, flower ranking (intime top 13),
//     SyncSendFlowerInfo for cash flowers, world announce for 99/999 flowers,
//     ReceiveFlowers to the target's line.
//   - Guild sacrifice help: league chat from GS with src roleid 10 registers a
//     sacrifice request (League::InsertForHelpInfo) and appends its token;
//     src roleid 11 appends the helper's name. HelpSacrifice (989, client) locks
//     the request and sends GHelpSacrifice (991) to the helper's GS;
//     GHelpSacrifice_Re (992) finishes it: CommonCommand 4 to the requester's
//     line (or DBSacrificeHelp 993 when offline) and a thank-you system mail.
//   - Guild chat from PublicChat channel 4 goes to guild members only (original
//     PublicChat::Handle -> League::Chat; chat right bit 0 of the caste).

const (
	flowersTopID int32 = 13

	retcodeForbidTrade      int32 = 370 // 0x172
	retcodeNotLeagueMember  int32 = 233 // 0xe9
	retcodeSacrificeInvalid int32 = 275 // 0x113
	retcodeSacrificeLocked  int32 = 278 // 0x116
	retcodeDBSendFail       int32 = 2

	commonCmdLeagueActivity  int32 = 4
	commonCmdHelpSacrificeRe int32 = 23 // g2c_help_sacrifice_re (GS -> ctrl)

	leagueChatSrcSacrifice   int64 = 10
	leagueChatSrcSacrificeOK int64 = 11

	publicChatChannelLeague uint8 = 4

	sacrificeThanksMailID int64 = 7871 // 0x1ebf, mail template id of the original SystemSendMail
	sacrificeLockSeconds  int64 = 10
)

type sacrificeReq struct {
	Token     int32
	AltarID   int32
	Tid       int32
	Timeout   int64
	Locker    int64
	LockStamp int64
}

type leagueSacrifices struct {
	counter int32
	byRole  map[int64]*sacrificeReq
}

// SacrificeHelpManager keeps the open guild sacrifice-help requests (original
// League::m_sacrifice_for_help, offset 0x268 of League).
type SacrificeHelpManager struct {
	mu       sync.Mutex
	byLeague map[int64]*leagueSacrifices
	now      func() int64
}

func newSacrificeHelpManager() *SacrificeHelpManager {
	return &SacrificeHelpManager{byLeague: make(map[int64]*leagueSacrifices), now: func() int64 { return time.Now().Unix() }}
}

// Insert registers (or replaces) roleID's request and returns its token.
func (m *SacrificeHelpManager) Insert(leagueID, roleID int64, altar, tid int32, timeout int64) int32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	ls := m.byLeague[leagueID]
	if ls == nil {
		ls = &leagueSacrifices{byRole: make(map[int64]*sacrificeReq)}
		m.byLeague[leagueID] = ls
	}
	if ls.counter == 0x7fffffff {
		ls.counter = 0
	}
	ls.counter++
	ls.byRole[roleID] = &sacrificeReq{Token: ls.counter, AltarID: altar, Tid: tid, Timeout: timeout}
	return ls.counter
}

// CheckAndSet is League::CheckAndSetForHelp: the request of target with this
// token must exist, not be expired and not be locked by someone else in the
// last 10 s. onlyQuery=false locks it for helper.
func (m *SacrificeHelpManager) CheckAndSet(leagueID int64, onlyQuery bool, helper, target int64, token int32) (altar, tid int32, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ls := m.byLeague[leagueID]
	if ls == nil {
		return 0, 0, false
	}
	r := ls.byRole[target]
	if r == nil || r.Token != token {
		return 0, 0, false
	}
	now := m.now()
	if r.Locker != 0 && r.LockStamp+sacrificeLockSeconds > now {
		return 0, 0, false
	}
	if r.Timeout <= now {
		delete(ls.byRole, target)
		return 0, 0, false
	}
	if !onlyQuery {
		r.Locker = helper
		r.LockStamp = now
	}
	return r.AltarID, r.Tid, true
}

// Done is League::DoForHelp: removes the request when helper still holds it.
func (m *SacrificeHelpManager) Done(leagueID, helper, target int64, token int32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	ls := m.byLeague[leagueID]
	if ls == nil {
		return false
	}
	r := ls.byRole[target]
	if r == nil || r.Token != token || r.Locker != helper {
		return false
	}
	delete(ls.byRole, target)
	return true
}

// Count returns the number of open requests (all guilds).
func (m *SacrificeHelpManager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, ls := range m.byLeague {
		n += len(ls.byRole)
	}
	return n
}

func leagueMember(li *uproto.LeagueInfo, roleID int64) *uproto.LeagueMemberInfo {
	for i := range li.Members {
		if li.Members[i].Roleid == roleID {
			return &li.Members[i]
		}
	}
	return nil
}

// leagueCasteRights returns the rights mask of a caste (0 when not found).
func leagueCasteRights(li *uproto.LeagueInfo, caste uint8) uint64 {
	for i := range li.Rights {
		if li.Rights[i].Caste == caste {
			return uint64(li.Rights[i].Rights)
		}
	}
	return 0
}

// leagueChatRewrite applies the original League::ChatT rules to a guild chat
// message before it is multicast: Emotion becomes the sender's caste, and the
// sacrifice-help system messages (src roleid 10/11) get their extra data.
// It returns false when the message must be dropped.
func (s *Server) leagueChatRewrite(li *uproto.LeagueInfo, srcRoleID int64, emotion *uint8, msg *[]byte) bool {
	if mem := leagueMember(li, srcRoleID); mem != nil {
		*emotion = mem.Caste
	}
	switch srcRoleID {
	case leagueChatSrcSacrifice:
		b := *msg
		if len(b) < 24 {
			return false
		}
		roleID := int64(binary.LittleEndian.Uint64(b[0:8]))
		altar := int32(binary.LittleEndian.Uint32(b[8:12]))
		tid := int32(binary.LittleEndian.Uint32(b[12:16]))
		timeout := int64(binary.LittleEndian.Uint64(b[16:24]))
		token := s.ext.sacrifice.Insert(li.LeagueId, roleID, altar, tid, timeout)
		out := make([]byte, len(b)+4)
		copy(out, b)
		binary.LittleEndian.PutUint32(out[len(b):], uint32(token))
		*msg = out
	case leagueChatSrcSacrificeOK:
		b := *msg
		if len(b) < 24 {
			return false
		}
		helper := int64(binary.LittleEndian.Uint64(b[16:24]))
		var name []byte
		if o, ok := s.roles.GetOnline(helper); ok {
			name = o.Name
		} else if c, ok := s.roles.GetCached(helper); ok {
			name = c.Info.Name
		} else {
			return true
		}
		out := make([]byte, 0, len(b)+4+len(name))
		out = append(out, b...)
		out = binary.LittleEndian.AppendUint32(out, uint32(len(name)))
		out = append(out, name...)
		*msg = out
	}
	return true
}

// handlePublicLeagueChat sends PublicChat channel 4 to the guild (original
// PublicChat::Handle case 4). Returns true when the message was handled.
func (s *Server) handlePublicLeagueChat(msg *uproto.PublicChat) bool {
	if msg.Channel != publicChatChannelLeague {
		return false
	}
	li, _, ok := s.resolveRoleLeague(msg.Roleid)
	if !ok {
		return true
	}
	mem := leagueMember(&li, msg.Roleid)
	if mem == nil || leagueCasteRights(&li, mem.Caste)&1 == 0 {
		return true
	}
	emotion := msg.Emotion
	text := msg.Msg
	if !s.leagueChatRewrite(&li, msg.Roleid, &emotion, &text) {
		return true
	}
	s.multicastLeagueChat(&li, msg.Channel, emotion, msg.SrcVip, msg.Roleid, text, msg.Data)
	return true
}

func (s *Server) multicastLeagueChat(li *uproto.LeagueInfo, channel, emotion, vip uint8, src int64, text, data []byte) {
	byGate := make(map[uint32][]uproto.Player)
	for i := range li.Members {
		if o, ok := s.roles.GetOnline(li.Members[i].Roleid); ok && o.GateSID != 0 {
			byGate[o.GateSID] = append(byGate[o.GateSID], uproto.Player{Roleid: o.RoleID, UclientSid: o.UclientSid})
		}
	}
	for gateSID, players := range byGate {
		_ = s.gates.SendProtoToGate(gateSID, uproto.TypeChatMultiCast, &uproto.ChatMultiCast{
			Playerlist: players,
			Channel:    channel,
			Emotion:    emotion,
			SrcVip:     vip,
			SrcRoleid:  src,
			Msg:        text,
			Data:       data,
		})
	}
}

// --- sacrifice help ---

func (s *Server) sendHelpSacrificeRe(gateSID uint32, re *uproto.HelpSacrificeRe) {
	if gateSID != 0 {
		_ = s.gates.SendProtoToGate(gateSID, uproto.TypeHelpSacrificeRe, re)
	}
}

// handleHelpSacrifice is HelpSacrifice::Handle (client asks to help target's sacrifice).
func (s *Server) handleHelpSacrifice(p *PeerConn, body []byte) {
	var msg uproto.HelpSacrifice
	if decodeProto(body, &msg) != nil || msg.Roleid == msg.TargetRid {
		return
	}
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok || s.cfg.CentralCS {
		return
	}
	reply := func(code int32, altar uint8, tid int32) {
		re := &uproto.HelpSacrificeRe{Retcode: code, Roleid: msg.Roleid, TargetRid: msg.TargetRid,
			UclientSid: online.UclientSid, Token: msg.Token, AltarId: altar, SacrificeTid: tid}
		if p != nil {
			_ = p.SendProto(uproto.TypeHelpSacrificeRe, re)
		} else {
			s.sendHelpSacrificeRe(online.GateSID, re)
		}
	}
	li, _, okL := s.resolveRoleLeague(msg.Roleid)
	if !okL || leagueMember(&li, msg.TargetRid) == nil {
		reply(retcodeNotLeagueMember, msg.AltarId, 0)
		return
	}
	altar, tid, okS := s.ext.sacrifice.CheckAndSet(li.LeagueId, msg.OnlyQuery != 0, msg.Roleid, msg.TargetRid, msg.Token)
	if !okS {
		reply(retcodeSacrificeInvalid, uint8(altar), 0)
		return
	}
	if msg.OnlyQuery == 0 {
		s.lines.SendProtoToLine(online.LineID, uproto.TypeGHelpSacrifice, &uproto.GHelpSacrifice{
			Roleid: msg.Roleid, TargetRid: msg.TargetRid, SacrificeTid: tid, Token: msg.Token, AltarId: uint8(altar),
		})
	}
	// Original answers 0x116 with altar and tid: "request is valid / now locked".
	reply(retcodeSacrificeLocked, uint8(altar), tid)
}

// handleGHelpSacrificeRe is GHelpSacrifice_Re::Handle (helper's GS finished the help).
func (s *Server) handleGHelpSacrificeRe(body []byte) {
	var msg uproto.GHelpSacrificeRe
	if decodeProto(body, &msg) != nil || s.cfg.CentralCS {
		return
	}
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	reply := func(code int32) {
		s.sendHelpSacrificeRe(online.GateSID, &uproto.HelpSacrificeRe{Retcode: code, Roleid: msg.Roleid,
			TargetRid: msg.TargetRid, UclientSid: online.UclientSid})
	}
	if msg.Retcode != 0 {
		reply(msg.Retcode)
		return
	}
	li, _, okL := s.resolveRoleLeague(msg.Roleid)
	if !okL || leagueMember(&li, msg.TargetRid) == nil {
		reply(retcodeNotLeagueMember)
		return
	}
	if !s.ext.sacrifice.Done(li.LeagueId, msg.Roleid, msg.TargetRid, msg.Token) {
		return
	}
	if target, ok := s.roles.GetOnline(msg.TargetRid); ok && target.LineID > 0 {
		s.lines.SendProtoToLine(target.LineID, uproto.TypeCommonCommand, &uproto.CommonCommand{
			Cmd: commonCmdLeagueActivity, P1_64: msg.TargetRid, P2_64: msg.Roleid, P1: int32(msg.AltarId),
		})
	} else {
		go s.callDBSacrificeHelp(msg.TargetRid, msg.Roleid, msg.AltarId)
	}
	reply(0)
	// Thank-you mail to the requester (template 0x1ebf, sender = helper's name).
	if s.postOffice != nil {
		// Original: header.sender=0x1ebf, sender_type=3, receiver=target, title=helper name.
		mail := &uproto.SystemSendMail{Mail: uproto.Mail{Header: uproto.MailHeader{
			Sender: sacrificeThanksMailID, SenderType: 3, Receiver: msg.TargetRid, Title: bytes.Clone(online.Name),
		}}}
		go s.postOffice.HandleSystemSendMail(encodeMsgLocal(mail))
	}
}

// handleHelpSacrificeReCommand is CommonCommand 23 g2c_help_sacrifice_re:
// LeagueManager::OnHelpSacrificeRe (p1_64=target, p2_64=helper, p1=altar).
func (s *Server) handleHelpSacrificeReCommand(msg *uproto.CommonCommand) {
	target, helper, altar := msg.P1_64, msg.P2_64, msg.P1
	if o, ok := s.roles.GetOnline(target); ok && o.LineID > 0 {
		s.lines.SendProtoToLine(o.LineID, uproto.TypeCommonCommand, &uproto.CommonCommand{
			Cmd: commonCmdLeagueActivity, P1_64: target, P2_64: helper, P1: altar,
		})
		return
	}
	go s.callDBSacrificeHelp(target, helper, uint8(altar))
}

// callDBSacrificeHelp stores an offline player's received help (DBSacrificeHelp 993).
func (s *Server) callDBSacrificeHelp(roleID, helper int64, altar uint8) {
	if s.db == nil {
		return
	}
	// Original layout: roleid = helper, target_rid = the player who receives the help.
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBSacrificeHelp, &uproto.DBSacrificeHelpReq{
		Roleid: helper, TargetRid: roleID, AltarId: altar,
	}, 10*time.Second)
	if err != nil {
		log.Printf("ctrl[sacrifice] DBSacrificeHelp role=%d helper=%d: %v", roleID, helper, err)
		return
	}
	var res uproto.DBSacrificeHelpRes
	if decodeProto(resBytes, &res) != nil || res.Retcode != 0 || s.cfg.CentralCS {
		return
	}
	// Original DoResponse: if the player came online meanwhile, tell his GS.
	if o, ok := s.roles.GetOnline(roleID); ok && o.LineID > 0 {
		s.lines.SendProtoToLine(o.LineID, uproto.TypeCommonCommand, &uproto.CommonCommand{
			Cmd: commonCmdLeagueActivity, P1_64: roleID, P2_64: helper, P1: int32(altar),
		})
	}
}

// --- flowers ---

func (s *Server) flowersClearTime() int64 {
	if s.tops == nil {
		return 0
	}
	s.tops.mu.Lock()
	defer s.tops.mu.Unlock()
	if t := s.tops.intimeTables[flowersTopID]; t != nil {
		return t.ClearTime
	}
	return 0
}

func (s *Server) accountTradeForbidden(aid []byte) bool {
	_, ok := activeForbid(s.accountForbidList(aid), ForbidTrade, time.Now().Unix())
	return ok
}

// handleSendFlowers is SendFlowers::Handle (GS asks to give flowers).
func (s *Server) handleSendFlowers(p *PeerConn, body []byte) {
	var msg uproto.SendFlowers
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	endSync := func(code int32, vd uproto.VitalRoleData) {
		if p != nil {
			_ = p.SendProto(uproto.TypeVDataEndSync, &uproto.VDataEndSync{Retcode: code, Roleid: msg.Roleid, Vdata: vd})
		}
	}
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		endSync(-1, uproto.VitalRoleData{})
		return
	}
	fail := func(code int32) {
		_ = s.gates.SendProtoToGate(online.GateSID, uproto.TypeSendFlowersRe, &uproto.SendFlowersRe{
			Retcode: code, Roleid: msg.Roleid, UclientSid: online.UclientSid,
		})
		endSync(code, uproto.VitalRoleData{})
	}
	if s.accountTradeForbidden(online.AccountID) {
		fail(retcodeForbidTrade)
		return
	}
	if s.db == nil || !s.db.Connected() {
		fail(retcodeDBSendFail)
		return
	}
	gateSID, uclientSID := online.GateSID, online.UclientSid
	go func() {
		resBytes, err := s.db.CallRPCSync(uproto.TypeDBSendFlowers, &uproto.DBSendFlowersReq{
			Roleid: msg.Roleid, Target: msg.Target, CostItems: msg.CostItems, CostCash: msg.CostCash,
			RecvMoney: msg.RecvMoney, SendFlowers: msg.SendFlowers, ItemId: msg.ItemId, ItemLocation: msg.ItemLocation,
			TopUpdateTime: s.flowersClearTime(), Vdata: msg.Vdata,
		}, 15*time.Second)
		if err != nil {
			log.Printf("ctrl[flowers] DBSendFlowers role=%d target=%d: %v", msg.Roleid, msg.Target, err)
			fail(retcodeDBSendFail)
			return
		}
		var res uproto.DBSendFlowersRes
		if err := decodeProto(resBytes, &res); err != nil {
			fail(retcodeDBSendFail)
			return
		}
		s.onDBSendFlowersRes(p, gateSID, uclientSID, &msg, &res)
	}()
}

// onDBSendFlowersRes is DBSendFlowers::DoResponse.
func (s *Server) onDBSendFlowersRes(p *PeerConn, gateSID, uclientSID uint32, req *uproto.SendFlowers, res *uproto.DBSendFlowersRes) {
	if p != nil {
		_ = p.SendProto(uproto.TypeVDataEndSync, &uproto.VDataEndSync{Retcode: res.Retcode, Roleid: req.Roleid, Vdata: res.Vdata})
	}
	re := &uproto.SendFlowersRe{Retcode: res.Retcode, Roleid: req.Roleid, SendFlowers: req.SendFlowers,
		Money: req.RecvMoney, Name: res.TargetName, UclientSid: uclientSID}
	_ = s.gates.SendProtoToGate(gateSID, uproto.TypeSendFlowersRe, re)
	if p != nil {
		_ = p.SendProto(uproto.TypeSendFlowersRe, re)
	}
	if res.Retcode != 0 {
		return
	}
	targetLevel := int64(-1)
	var targetVip uint8
	target, targetOnline := s.roles.GetOnline(req.Target)
	if targetOnline {
		targetLevel = int64(target.Level)
		targetVip = target.VipLevel
	} else if c, ok := s.roles.GetCached(req.Target); ok {
		targetLevel = int64(c.Info.Level)
	}
	if s.tops != nil {
		s.tops.TryUpdateIntimeTop(flowersTopID, req.Target, int64(res.TopUpdateFlowers), int64(res.TopUpdateCashFlowers),
			targetLevel, 0, res.TargetName, res.Prof, res.Gender, targetVip, nil)
	}
	var senderName []byte
	if sender, ok := s.roles.GetOnline(req.Roleid); ok {
		senderName = bytes.Clone(sender.Name)
		if req.CostCash > 0 {
			s.lines.SendProtoToLine(sender.LineID, uproto.TypeSyncSendFlowerInfo, &uproto.SyncSendFlowerInfo{
				Roleid: req.Roleid, Flowers: req.SendFlowers, CostCash: req.CostCash,
			})
		}
	} else if c, ok := s.roles.GetCached(req.Roleid); ok {
		senderName = bytes.Clone(c.Info.Name)
	}
	if req.SendFlowers == 99 || req.SendFlowers == 999 {
		data := make([]byte, 0, 12+len(senderName)+len(res.TargetName))
		data = binary.LittleEndian.AppendUint32(data, uint32(len(senderName)))
		data = append(data, senderName...)
		data = binary.LittleEndian.AppendUint32(data, uint32(len(res.TargetName)))
		data = append(data, res.TargetName...)
		data = binary.LittleEndian.AppendUint32(data, uint32(req.SendFlowers))
		s.gates.BroadcastProto(uproto.TypeWorldChat, &uproto.WorldChat{Channel: 7, Roleid: 6, Data: data})
	}
	if targetOnline && target.LineID > 0 {
		s.lines.SendProtoToLine(target.LineID, uproto.TypeReceiveFlowers, &uproto.ReceiveFlowers{
			Roleid: req.Target, SendRoleid: req.Roleid, SendName: senderName,
			RecvFlowers: req.SendFlowers, Flowers: int32(res.Flowers),
		})
	}
}
