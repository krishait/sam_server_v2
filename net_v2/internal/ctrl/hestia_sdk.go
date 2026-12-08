package ctrl

// hestia_sdk.go (2026-12-08): the hestia / billing ("SDK") protocols of the
// original ctrl that net_v2 did not handle yet, ported from the disassembly:
//
//   - hestia rewards: HestiaAwardNotify 1713 (PostOffice::SendHestiaTemplateMail),
//     KakaoAwardNotify 1712 and AccountInviteAward 1708 (SendTemplateMail),
//     HestiaAwardCashAndVIP 1716 (to gamedb);
//   - account sync to hestia: SyncAccountInfo 1702 (RoleInfoManager::SyncToHestia
//     on create 3, login 2, rename / level up 0; DelToHestia 1 on final delete);
//   - returning-player binding: HestiaVerifyRole 3057/3058, PlayerBindAwardNotify
//     3059, PlayerBindTryAward 3060, PlayerBindClear 3061, PlayerBoundClear 3062,
//     PlayerSendIntegral 3063, Integral2Partner 3064, DebugGetBindInfo 3066,
//     GetRoleBindInfo_Re 3068;
//   - billing: UseGiftCard 500/501, SyncFunctionSwitch 502;
//   - gamedb notices: DelRoleNotify 219, PayActivityNotify 230,
//     DBCallSendTemplateMail 231.

import (
	"encoding/binary"
	"log"
	"sync"

	"samnet/internal/uproto"
)

const (
	hestiaOptUpdate = 0 // DBRenameRole / level up
	hestiaOptDelete = 1 // DelToHestia
	hestiaOptLogin  = 2 // PlayerLogin
	hestiaOptCreate = 3 // DBCreateRole

	accountInviteAwardMailTid = 10449 // AccountInviteAward::Handle SendTemplateMail

	giftCardRetOffline = 37  // UseGiftCard: role not online
	giftCardRetBilling = 509 // UseGiftCard: billing not reachable

	verifyRoleSameAccount = 1252 // HestiaVerifyRole: bind and bound role share the account
	verifyRoleDBFailed    = 1253 // HestiaVerifyRole: role not cached and gamedb unreachable

	// funcSwitchGroup is gamesys.conf func_switch_group of the original ctrl.
	funcSwitchGroup = "FUNCTION_GROUP"
)

type hestiaSDKState struct {
	mu       sync.Mutex
	provider map[string][]byte // account -> provider_key (AccountLogin)
	levels   map[int64]uint8   // role -> level last seen (SyncRoleData level-up check)
	funcMask int64             // mask from billing's SyncFunctionSwitch
	maskSet  bool
}

func (h *hestiaSDKState) init() {
	if h.provider == nil {
		h.provider = make(map[string][]byte)
		h.levels = make(map[int64]uint8)
	}
}

// hestiaRememberProvider keeps AccountInfo::provider_key (sent to hestia).
func (s *Server) hestiaRememberProvider(aid, key []byte) {
	h := &s.ext.hestiaSDK
	h.mu.Lock()
	h.init()
	if len(key) > 0 {
		h.provider[string(aid)] = append([]byte(nil), key...)
	}
	h.mu.Unlock()
}

func (s *Server) hestiaProvider(aid []byte) []byte {
	h := &s.ext.hestiaSDK
	h.mu.Lock()
	defer h.mu.Unlock()
	h.init()
	return h.provider[string(aid)]
}

// funcMask is CtrlServer::func_mask: config value until billing sends a
// function switch group.
func (s *Server) funcMask() int64 {
	if s.ext == nil {
		return s.cfg.FuncMask
	}
	h := &s.ext.hestiaSDK
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.maskSet {
		return h.funcMask
	}
	return s.cfg.FuncMask
}

func (s *Server) hestiaUp() bool { return s.hestia != nil && s.hestia.Connected() }

// hestiaSyncRole is RoleInfoManager::SyncToHestia. Central servers do not sync.
func (s *Server) hestiaSyncRole(roleID int64, option int32) {
	if s.cfg.CentralCS || !s.hestiaUp() {
		return
	}
	msg := uproto.SyncAccountInfo{ClusterId: s.cfg.ClusterID, Option: option}
	s.roles.mu.RLock()
	c := s.roles.cached[roleID]
	if c == nil {
		s.roles.mu.RUnlock()
		return
	}
	msg.Accountid = append([]byte(nil), c.AccountID...)
	if len(msg.Accountid) == 0 {
		if o := s.roles.online[roleID]; o != nil {
			msg.Accountid = append([]byte(nil), o.AccountID...)
		}
	}
	ri := &msg.Roleinfo
	ri.Roleid = roleID
	ri.Name = append([]byte(nil), c.Info.Name...)
	ri.Gender = c.Info.Gender
	ri.Prof = c.Info.Prof
	ri.Level = c.Info.Level
	if o := s.roles.online[roleID]; o != nil && o.Level > 0 {
		ri.Level = o.Level
	}
	if uint8(c.Info.Status)&1 != 0 {
		ri.Status |= 1
	}
	s.roles.mu.RUnlock()
	if len(msg.Accountid) == 0 { // first login: the role is not online yet
		if pend, ok := s.roles.PeekPending(roleID); ok {
			msg.Accountid = append([]byte(nil), pend.AccountID...)
		}
	}
	msg.ProviderKey = s.hestiaProvider(msg.Accountid)

	h := &s.ext.hestiaSDK
	h.mu.Lock()
	h.init()
	h.levels[roleID] = ri.Level
	h.mu.Unlock()
	if err := s.hestia.SendProto(uproto.TypeSyncAccountInfo, &msg); err != nil {
		log.Printf("ctrl[hestia] SyncAccountInfo role=%d option=%d: %v", roleID, option, err)
	}
}

// hestiaOnRoleData is the level-up part of SyncRoleData::Handle: a higher
// level than the role had is synced to hestia (option 0).
func (s *Server) hestiaOnRoleData(msg *uproto.SyncRoleData) {
	h := &s.ext.hestiaSDK
	h.mu.Lock()
	h.init()
	old, known := h.levels[msg.Roleid]
	h.levels[msg.Roleid] = msg.Level
	h.mu.Unlock()
	if known && msg.Level > old {
		s.hestiaSyncRole(msg.Roleid, hestiaOptUpdate)
	}
}

func (s *Server) hestiaForgetRole(roleID int64) {
	h := &s.ext.hestiaSDK
	h.mu.Lock()
	if h.levels != nil {
		delete(h.levels, roleID)
	}
	h.mu.Unlock()
}

// --- hestia -> ctrl ---

// hestiaSDKHestiaFrame handles the hestia protocols above. Returns false for others.
func (s *Server) hestiaSDKHestiaFrame(typeID uint32, body []byte) bool {
	switch typeID {
	case uproto.TypeHestiaAwardNotify:
		var msg uproto.HestiaAwardNotify
		if decodeProto(body, &msg) != nil {
			return true
		}
		log.Printf("ctrl[hestia] HestiaAwardNotify role=%d mail_tid=%d item=%d x%d money=%d bind_cash=%d exp=%d cash=%d",
			msg.Roleid, msg.MailTid, msg.AttachItemTid, msg.AttachItemNum, msg.AttachMoney, msg.AttachBindCash, msg.AttachExp, msg.AttachCash)
		if !s.sendHestiaTemplateMail(&msg) {
			log.Printf("ctrl[hestia] HestiaAwardNotify role=%d: template mail %d not sent", msg.Roleid, msg.MailTid)
		}
	case uproto.TypeKakaoAwardNotify:
		var msg uproto.KakaoAwardNotify
		if decodeProto(body, &msg) != nil {
			return true
		}
		s.sendTemplateMail(msg.Roleid, msg.AwardMailTid, nil, 0, 0, 1)
	case uproto.TypeAccountInviteAward:
		var msg uproto.AccountInviteAward
		if decodeProto(body, &msg) != nil {
			return true
		}
		log.Printf("ctrl[hestia] AccountInviteAward role=%d account=%q", msg.Roleid, printableSafe(msg.Accountid))
		s.sendTemplateMail(msg.Roleid, accountInviteAwardMailTid, ucs2(string(msg.Accountid)), 0, 0, 1)
	case uproto.TypeHestiaAwardCashAndVIP, uproto.TypeHestiaVerifyRole, uproto.TypeIntegral2Partner,
		uproto.TypePlayerBindAwardNotify, uproto.TypeDebugGetBindInfo, uproto.TypeGetRoleBindInfoRe:
		go s.hestiaBindFrame(typeID, body)
	default:
		return false
	}
	return true
}

// hestiaBindFrame handles the hestia frames that may need gamedb.
func (s *Server) hestiaBindFrame(typeID uint32, body []byte) {
	switch typeID {
	case uproto.TypeHestiaAwardCashAndVIP: // HestiaAwardCashAndVIP::Handle -> gamedb
		s.forwardToDB(typeID, body)
	case uproto.TypeHestiaVerifyRole:
		s.handleHestiaVerifyRole(body)
	case uproto.TypeIntegral2Partner: // bound role online -> its line, else gamedb
		var msg uproto.Integral2Partner
		if decodeProto(body, &msg) != nil {
			return
		}
		if o, ok := s.roles.GetOnline(msg.BoundRid); ok && o.LineID > 0 {
			_ = s.lines.SendProtoToLine(o.LineID, typeID, &msg)
			return
		}
		s.forwardToDB(typeID, body)
	case uproto.TypePlayerBindAwardNotify: // online only, to the role's line
		var msg uproto.PlayerBindAwardNotify
		if decodeProto(body, &msg) != nil {
			return
		}
		log.Printf("ctrl[hestia] PlayerBindAwardNotify role=%d is_bind=%v num=%d act=%d", msg.Roleid, msg.IsBind, msg.Num, msg.ActId)
		if o, ok := s.roles.GetOnline(msg.Roleid); ok && o.LineID > 0 {
			_ = s.lines.SendProtoToLine(o.LineID, typeID, &msg)
		}
	case uproto.TypeDebugGetBindInfo:
		s.handleDebugGetBindInfo(body)
	case uproto.TypeGetRoleBindInfoRe: // to the client, uclient_sid = the role's
		if len(body) < 12 {
			return
		}
		roleID := int64(binary.BigEndian.Uint64(body))
		o, ok := s.roles.GetOnline(roleID)
		if !ok || o.GateSID == 0 {
			return
		}
		out := append([]byte(nil), body...)
		binary.BigEndian.PutUint32(out[len(out)-4:], o.UclientSid)
		_ = s.gates.SendToGate(o.GateSID, typeID, out)
	}
}

func (s *Server) forwardToDB(typeID uint32, body []byte) bool {
	if s.db == nil {
		return false
	}
	if err := s.db.SendFrame(typeID, body); err != nil {
		log.Printf("ctrl[hestia] proto %d to db: %v", typeID, err)
		return false
	}
	return true
}

// handleHestiaVerifyRole is HestiaVerifyRole::Handle: a cached bound role is
// checked here, else gamedb answers (HestiaVerifyRole_Re through ctrl).
func (s *Server) handleHestiaVerifyRole(body []byte) {
	var msg uproto.HestiaVerifyRole
	if decodeProto(body, &msg) != nil {
		return
	}
	log.Printf("ctrl[hestia] HestiaVerifyRole bind_aid=%q bind_rid=%d bound_rid=%d",
		printableSafe(msg.BindAid), msg.BindRid, msg.BoundRid)
	re := uproto.HestiaVerifyRoleRe{BindRid: msg.BindRid, BoundRid: msg.BoundRid}
	s.roles.mu.RLock()
	c := s.roles.cached[msg.BoundRid]
	var boundAid []byte
	if c != nil {
		boundAid = append([]byte(nil), c.AccountID...)
	}
	s.roles.mu.RUnlock()
	switch {
	case c == nil:
		if s.forwardToDB(uproto.TypeHestiaVerifyRole, body) {
			return
		}
		re.Retcode = verifyRoleDBFailed
	case string(boundAid) == string(msg.BindAid):
		re.Retcode = verifyRoleSameAccount
	default:
		re.BindAct, re.BoundAct = msg.BindAct, msg.BoundAct
		re.BindAid, re.BoundAid = msg.BindAid, boundAid
	}
	if s.hestiaUp() {
		_ = s.hestia.SendProto(uproto.TypeHestiaVerifyRoleRe, &re)
	}
}

// handleDebugGetBindInfo is DebugGetBindInfo::Handle: hestia first, then
// gamedb, then the result is only logged.
func (s *Server) handleDebugGetBindInfo(body []byte) {
	var msg uproto.DebugGetBindInfo
	if decodeProto(body, &msg) != nil {
		return
	}
	switch {
	case !msg.HestiaCheck:
		if s.hestiaUp() {
			_ = s.hestia.SendFrame(uproto.TypeDebugGetBindInfo, body)
		}
	case !msg.DbCheck:
		s.forwardToDB(uproto.TypeDebugGetBindInfo, body)
	default:
		log.Printf("ctrl[hestia] DebugGetBindInfo role=%d gs=%d/%d hestia=%d/%d db=%d/%d",
			msg.Roleid, msg.GsBind, msg.GsBound, msg.HestiaBind, msg.HestiaBound, msg.DbBind, msg.DbBound)
	}
}

// sendHestiaTemplateMail is PostOffice::SendHestiaTemplateMail: the template
// mail with its item replaced by the given one and money / bind cash / exp /
// cash overridden when positive.
func (s *Server) sendHestiaTemplateMail(msg *uproto.HestiaAwardNotify) bool {
	m, ok := s.buildTemplateMail(msg.Roleid, msg.MailTid, nil, 0, 0, 1)
	if !ok {
		return false
	}
	if msg.AttachItemTid > 0 && msg.AttachItemNum != 0 {
		it, err := s.AdminWholeServerMailItem(msg.AttachItemTid, msg.AttachItemNum)
		if err != nil {
			it = uproto.RoleItem{Id: msg.AttachItemTid, TotalCount: msg.AttachItemNum}
		}
		it.Pos = 0
		it.Proctype |= 0x10
		m.AttachObjs = []uproto.RoleItem{it}
		m.Header.Attribute |= 0x02
	}
	if msg.AttachMoney > 0 {
		m.AttachMoney = int64(msg.AttachMoney)
		m.Header.Attribute |= 0x04
	}
	if msg.AttachBindCash > 0 {
		m.AttachBindCash = int64(msg.AttachBindCash)
		m.Header.Attribute |= 0x08
	}
	if msg.AttachExp > 0 {
		m.AttachExp = int64(msg.AttachExp)
		m.Header.Attribute |= 0x10
	}
	if msg.AttachCash > 0 {
		m.AttachCash = int64(msg.AttachCash)
		m.Header.Attribute |= 0x20
	}
	m.Header.Attribute |= 0x01
	s.postOffice.HandleSystemSendMail(encodeMsgLocal(&uproto.SystemSendMail{Mail: m}))
	return true
}

// --- GS -> ctrl ---

// hestiaSDKLineFrame handles the GS protocols above. Returns false for others.
func (s *Server) hestiaSDKLineFrame(p *PeerConn, typeID uint32, body []byte) bool {
	switch typeID {
	case uproto.TypeUseGiftCard:
		var lineID int32
		if p != nil && s.lines != nil {
			lineID = s.lines.LineIDForPeer(p)
		}
		go s.handleUseGiftCard(lineID, body)
	case uproto.TypePlayerBindClear, uproto.TypePlayerBoundClear, uproto.TypePlayerSendIntegral:
		// forwarded to hestia unchanged
		if !s.hestiaUp() || s.hestia.SendFrame(typeID, body) != nil {
			log.Printf("ctrl[hestia] proto %d not sent: hestia not connected", typeID)
		}
	case uproto.TypeDebugGetBindInfo:
		go s.handleDebugGetBindInfo(body)
	default:
		return false
	}
	return true
}

// handleUseGiftCard is UseGiftCard::Handle: the online role's account,
// cluster and login IP are filled in and the card goes to billing; the answer
// (UseGiftCard_Re) comes back to the line in line_sid.
func (s *Server) handleUseGiftCard(lineID int32, body []byte) {
	var msg uproto.UseGiftCard
	if decodeProto(body, &msg) != nil {
		return
	}
	log.Printf("ctrl[billing] UseGiftCard role=%d channel=%d card=%q", msg.Roleid, msg.ChannelId, printableSafe(msg.CardNum))
	fail := func(ret int32) {
		_ = s.lines.SendProtoToLine(lineID, uproto.TypeUseGiftCardRe, &uproto.UseGiftCardRe{
			Retcode: ret, Roleid: msg.Roleid, CardNum: msg.CardNum,
		})
	}
	o, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		fail(giftCardRetOffline)
		return
	}
	msg.Accountid = append([]byte(nil), o.AccountID...)
	msg.ClusterId = s.cfg.ClusterID
	if a := s.acct.Get(o.AccountID); a != nil {
		msg.LoginIp = a.LoginIP
	}
	msg.LineSid = uint32(lineID)
	if s.billing == nil || !s.billing.Connected() || s.billing.SendProto(uproto.TypeUseGiftCard, &msg) != nil {
		fail(giftCardRetBilling)
	}
}

// --- billing -> ctrl ---

// hestiaSDKBillingFrame handles UseGiftCard_Re and SyncFunctionSwitch.
func (s *Server) hestiaSDKBillingFrame(typeID uint32, body []byte) bool {
	switch typeID {
	case uproto.TypeUseGiftCardRe:
		var msg uproto.UseGiftCardRe
		if decodeProto(body, &msg) != nil {
			return true
		}
		log.Printf("ctrl[billing] UseGiftCard_Re role=%d ret=%d type=%d", msg.Roleid, msg.Retcode, msg.CardType)
		if !s.lines.SendProtoToLine(int32(msg.LineSid), typeID, &msg) {
			if o, ok := s.roles.GetOnline(msg.Roleid); ok && o.LineID > 0 {
				_ = s.lines.SendProtoToLine(o.LineID, typeID, &msg)
			}
		}
	case uproto.TypeSyncFunctionSwitch:
		var msg uproto.SyncFunctionSwitch
		if decodeProto(body, &msg) != nil {
			return true
		}
		s.onRecvFunctionSwitchList(msg.FuncSwitchOs)
	default:
		return false
	}
	return true
}

// onRecvFunctionSwitchList is CtrlServer::OnRecvFunctionSwitchList: the
// group of this server (func_switch_group) becomes the function mask
// (bit id set for each entry with state 1); a change is announced to gates
// and lines.
func (s *Server) onRecvFunctionSwitchList(raw []byte) {
	groups, err := uproto.DecodeFuncSwitchGroups(raw)
	if err != nil {
		log.Printf("ctrl[billing] SyncFunctionSwitch: bad data (%d bytes): %v", len(raw), err)
		return
	}
	group := s.cfg.FuncSwitchGroup
	if group == "" {
		group = funcSwitchGroup
	}
	list, ok := groups[group]
	if !ok {
		log.Printf("ctrl[billing] cannot find function group %s", group)
		return
	}
	var mask int64
	for _, p := range list {
		if p.On == 1 && p.ID >= 0 && p.ID < 64 {
			mask |= 1 << uint(p.ID)
		}
	}
	old := s.funcMask()
	h := &s.ext.hestiaSDK
	h.mu.Lock()
	h.funcMask, h.maskSet = mask, true
	h.mu.Unlock()
	if mask == old {
		return
	}
	log.Printf("ctrl[billing] function mask %#x -> %#x", old, mask)
	if s.gates != nil {
		s.gates.BroadcastProto(uproto.TypeAnnounceServerAttr, &uproto.AnnounceServerAttribute{Attr: s.serverAttr(), FuncMask: mask})
	}
	if s.lines != nil {
		s.lines.BroadcastProto(uproto.TypeFunctionSwitchNotify, &uproto.FunctionSwitchNotify{FuncMask: mask}, 0)
	}
}

// --- gamedb -> ctrl ---

// hestiaSDKDBFrame handles the gamedb protocols above. Returns false for others.
func (s *Server) hestiaSDKDBFrame(typeID uint32, body []byte) bool {
	switch typeID {
	case uproto.TypeHestiaVerifyRoleRe: // HestiaVerifyRole_Re::Handle -> hestia
		if s.hestiaUp() {
			_ = s.hestia.SendFrame(typeID, body)
		}
	case uproto.TypePlayerBindTryAward: // online -> line
		var msg uproto.PlayerBindTryAward
		if decodeProto(body, &msg) != nil {
			return true
		}
		if o, ok := s.roles.GetOnline(msg.Roleid); ok && o.LineID > 0 {
			_ = s.lines.SendProtoToLine(o.LineID, typeID, &msg)
		}
	case uproto.TypeDebugGetBindInfo:
		go s.handleDebugGetBindInfo(body)
	case uproto.TypePayActivityNotify: // PayActivityNotify::Handle: online -> line
		var msg uproto.PayActivityNotify
		if decodeProto(body, &msg) != nil {
			return true
		}
		if o, ok := s.roles.GetOnline(msg.Roleid); ok && o.LineID > 0 {
			_ = s.lines.SendProtoToLine(o.LineID, typeID, &msg)
		}
	case uproto.TypeDBCallSendTemplateMail:
		var msg uproto.DBCallSendTemplateMail
		if decodeProto(body, &msg) != nil {
			return true
		}
		go func() {
			for _, rid := range msg.PlayerList {
				s.sendTemplateMail(rid, msg.MailTid, nil, 0, 0, 1)
			}
		}()
	case uproto.TypeDelRoleNotify:
		var msg uproto.DelRoleNotify
		if decodeProto(body, &msg) != nil {
			return true
		}
		go s.onDelRoleNotify(&msg)
	default:
		return false
	}
	return true
}

// onDelRoleNotify is DelRoleNotify::Handle (role deleted for good).
func (s *Server) onDelRoleNotify(msg *uproto.DelRoleNotify) {
	log.Printf("ctrl roles: DelRoleNotify role=%d account=%q league=%d", msg.Roleid, printableSafe(msg.Accountid), msg.LeagueId)
	s.roles.mu.Lock()
	delete(s.roles.cached, msg.Roleid)
	s.roles.mu.Unlock()
	s.hestiaForgetRole(msg.Roleid)
	if s.acct.Get(msg.Accountid) != nil {
		if !s.cfg.CentralCS && s.hestiaUp() {
			_ = s.hestia.SendProto(uproto.TypeSyncAccountInfo, &uproto.SyncAccountInfo{
				Accountid:   msg.Accountid,
				ProviderKey: s.hestiaProvider(msg.Accountid),
				ClusterId:   s.cfg.ClusterID,
				Option:      hestiaOptDelete,
				Roleinfo:    uproto.RoleHestiaBriefInfo{Roleid: msg.Roleid},
			})
		}
		s.acct.removeRoleSlot(msg.Accountid, msg.Roleid)
	}
	if s.pvpLadder != nil {
		s.pvpLadder.OnDeleteRole(msg.Roleid)
	}
	if s.tops != nil {
		s.tops.OnDeleteRole(msg.Roleid)
	}
	if msg.LeagueId > 0 && s.leagues != nil {
		s.leagueDeleteMember(msg.LeagueId, msg.Roleid)
	}
}

// leagueDeleteMember is LeagueManager::OnDeleteMember for a deleted role.
func (s *Server) leagueDeleteMember(leagueID, roleID int64) {
	li, ok := s.leagues.Get(leagueID)
	if !ok {
		return
	}
	idx := -1
	for i := range li.Members {
		if li.Members[i].Roleid == roleID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	if li.Members[idx].Caste >= leagueCasteChairman {
		log.Printf("ctrl[league] deleted role %d is the chairman of league %d: left in place", roleID, leagueID)
		return
	}
	li.Members = append(li.Members[:idx], li.Members[idx+1:]...)
	normalizeLeagueInfo(&li)
	changes := []uproto.LeagueCasteChange{{Roleid: roleID, NewCaste: 0}}
	if ret := s.persistLeagueImmUpdate(0, 0, li, roleID, changes); ret != uint32(uproto.ErrSuccess) {
		log.Printf("ctrl[league] deleted role %d not removed from league %d: ret=%d", roleID, leagueID, int32(ret))
		return
	}
	s.leagues.Put(li)
	if s.tops != nil {
		s.tops.UpdateLeagueTop(s, li)
	}
}

func (m *AccountManager) removeRoleSlot(aid []byte, roleID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a := m.byID[string(aid)]; a != nil {
		for i, rid := range a.RoleSlots {
			if rid == roleID {
				a.RoleSlots[i] = 0
			}
		}
	}
}
