package ctrl

import (
	"bytes"
	"log"
	"sync"
	"time"
	"unicode/utf16"

	"samnet/internal/uproto"
)

// small_protos.go ports the small client/GS protocols that net_v2 ctrl did
// not handle yet (2026-12-08), from the original ctrl Handle functions:
//
//   - SetChatEmotion (107, GS): RoleInfo emotion, used by PrivateChat.
//   - WorldChatReport (118) / _Re (119): report a world chat spammer.
//   - GetClusterRoleList (833) / _Re (834): forwarded to hestia.
//   - InviteAccountFriend (1704) / _Re (1705): forwarded to hestia, invite mail.
//   - PlayerBindPartner (3055, GS) / _Re (3056): forwarded to hestia.
//   - QueryRemotePlayer (RPC 2000, GS): look at a player on another line or
//     offline (QueryRemotePlayer::DoRequest + OfflineObservation::Handle).
//
// Not ported because the original handlers do nothing: GetPlayerIDByName
// (136), SyncSkillInfo (1801) and MonsterChat (109, builds a PublicChat and
// drops it). Client OfflineObservation (2010) is dropped by the gate in the
// original too; in ctrl that name is only the internal step of RPC 2000.

const (
	worldChatReportCooldown = 120 // RoleInfo::OnWorldChatReport: now - last > 119

	errWorldChatRoleOffline   int32 = 0x25 // 37: reporter not online
	errWorldChatReportTooFast int32 = 0x5b // 91: one report per 120 s

	errInviteAccountMismatch int32 = 0xa   // 10
	errInviteNoDestAccount   int32 = 0x229 // 553
	errInviteHestiaDown      int32 = 0x9a  // 154

	errBindPartnerNotReturn  int32 = 0x4e2 // 1250: only returning players
	errBindPartnerHestiaDown int32 = 0x4e5 // 1253

	queryRemoteOffline  int32 = 0x25 // 37: target offline, data from the DB
	queryRemoteNotFound int32 = 0x26 // 38: no such role (or level <= 1 online)

	inviteFriendMailTid = 10449 // InviteAccountFriend_Re::Handle SendTemplateMail
)

// smallProtoState is the per-role data the original keeps in RoleInfo.
type smallProtoState struct {
	mu      sync.Mutex
	emotion map[int64]uint8          // RoleInfo+0x40
	reports map[int64]*chatReportRec // RoleInfo+0x278..0x2b4
}

type chatReportRec struct {
	lastReport    int64 // +0x2b4: last report made by this role
	reportedDay   int32 // +0x288: times reported today
	lastReported  int64 // +0x28c
	reportedTotal int32 // +0x278
}

func (st *smallProtoState) setEmotion(roleID int64, e uint8) {
	st.mu.Lock()
	if st.emotion == nil {
		st.emotion = make(map[int64]uint8)
	}
	st.emotion[roleID] = e
	st.mu.Unlock()
}

func (st *smallProtoState) getEmotion(roleID int64) (uint8, bool) {
	st.mu.Lock()
	e, ok := st.emotion[roleID]
	st.mu.Unlock()
	return e, ok
}

func (st *smallProtoState) rec(roleID int64) *chatReportRec {
	if st.reports == nil {
		st.reports = make(map[int64]*chatReportRec)
	}
	r := st.reports[roleID]
	if r == nil {
		r = &chatReportRec{}
		st.reports[roleID] = r
	}
	return r
}

// smallGateFrame handles the client protocols above. Returns false for others.
func (s *Server) smallGateFrame(p *PeerConn, typeID uint32, body []byte) bool {
	switch typeID {
	case uproto.TypeWorldChatReport:
		go s.handleWorldChatReport(p, body)
	case uproto.TypeGetClusterRoleList:
		s.handleGetClusterRoleList(body)
	case uproto.TypeInviteAccountFriend:
		s.handleInviteAccountFriend(body)
	default:
		return s.leagueActGateFrame(p, typeID, body) // league_activity.go
	}
	return true
}

// smallLineFrame handles the GS protocols above. Returns false for others.
func (s *Server) smallLineFrame(p *PeerConn, typeID uint32, body []byte) bool {
	switch typeID {
	case uproto.TypeSetChatEmotion:
		var msg uproto.SetChatEmotion
		if decodeProto(body, &msg) != nil {
			return true
		}
		if _, ok := s.roles.GetOnline(msg.Roleid); !ok {
			log.Printf("ctrl[chat] SetChatEmotion role=%d not online", msg.Roleid)
			return true
		}
		s.ext.small.setEmotion(msg.Roleid, msg.Emotion)
	case uproto.TypePlayerBindPartner:
		s.handlePlayerBindPartner(body)
	case uproto.TypePlayerBindPartnerRe: // refused by the line, goes to the client the same way
		return s.smallHestiaFrame(typeID, body)
	default:
		if s.hestiaSDKLineFrame(p, typeID, body) { // hestia_sdk.go
			return true
		}
		return s.leagueActLineFrame(typeID, body) // league_activity.go
	}
	return true
}

// smallHestiaFrame relays hestia answers. Returns false for others.
func (s *Server) smallHestiaFrame(typeID uint32, body []byte) bool {
	switch typeID {
	case uproto.TypeGetClusterRoleListRe:
		var msg uproto.GetClusterRoleListRe
		if decodeProto(body, &msg) != nil {
			return true
		}
		log.Printf("ctrl[hestia] GetClusterRoleList_Re role=%d sid=%d", msg.Roleid, msg.UclientSid)
		if o, ok := s.roles.GetOnline(msg.Roleid); ok && o.GateSID != 0 {
			_ = s.gates.SendProtoToGate(o.GateSID, typeID, &msg)
		}
	case uproto.TypeInviteAccountFriendRe:
		go s.handleInviteAccountFriendRe(body)
	case uproto.TypePlayerBindPartnerRe:
		var msg uproto.PlayerBindPartnerRe
		if decodeProto(body, &msg) != nil {
			return true
		}
		log.Printf("ctrl[hestia] PlayerBindPartner_Re ret=%d bind=%d bound=%d", msg.Retcode, msg.BindRid, msg.BoundRid)
		if o, ok := s.roles.GetOnline(msg.BindRid); ok && o.GateSID != 0 {
			_ = s.gates.SendProtoToGate(o.GateSID, typeID, &msg)
		}
	default:
		return s.hestiaSDKHestiaFrame(typeID, body) // hestia_sdk.go
	}
	return true
}

// privateChatEmotion is the PrivateChat::Handle step msg.emotion = src
// RoleInfo emotion (as set by SetChatEmotion).
func (s *Server) privateChatEmotion(msg *uproto.PrivateChat) {
	if e, ok := s.ext.small.getEmotion(msg.SrcRoleid); ok {
		msg.Emotion = e
	}
}

// handleWorldChatReport is WorldChatReport::Handle. The reported role must be
// online (else no answer); a successful report puts the reported role on the
// reporter's black list and counts the report on the reported role. The
// original also runs RoleInfo::CheckChatForbid there, but its auto mute needs
// the similar-message counter of RoleInfo::OnWorldChat, which nothing calls,
// so it never fires; it is left out.
func (s *Server) handleWorldChatReport(p *PeerConn, body []byte) {
	var msg uproto.WorldChatReport
	if decodeProto(body, &msg) != nil || s.cfg.CentralCS {
		return
	}
	if _, ok := s.roles.GetOnline(msg.DstRoleid); !ok {
		return
	}
	re := &uproto.WorldChatReportRe{SrcRoleid: msg.SrcRoleid, DstRoleid: msg.DstRoleid, UclientSid: msg.UclientSid}
	if _, ok := s.roles.GetOnline(msg.SrcRoleid); !ok {
		re.Retcode = errWorldChatRoleOffline
		_ = p.SendProto(uproto.TypeWorldChatReportRe, re)
		return
	}
	now := time.Now().Unix()
	st := &s.ext.small
	st.mu.Lock()
	src := st.rec(msg.SrcRoleid)
	if now-src.lastReport < worldChatReportCooldown {
		re.Retcode = errWorldChatReportTooFast
	} else {
		src.lastReport = now
	}
	var day, total int32
	if re.Retcode == 0 {
		dst := st.rec(msg.DstRoleid)
		if !sameDay(dst.lastReported, now) {
			dst.reportedDay = 0 // ResetWorldChatRecord
			dst.reportedTotal++
		}
		dst.reportedDay++
		dst.lastReported = now
		dst.reportedTotal++
		day, total = dst.reportedDay, dst.reportedTotal
	}
	st.mu.Unlock()
	if re.Retcode == 0 {
		if _, ret := s.social.addToBlackListCore(msg.SrcRoleid, msg.DstRoleid); ret != uproto.ErrSuccess && ret != uproto.ErrFSDuplicate {
			log.Printf("ctrl[chat] WorldChatReport black list src=%d dst=%d ret=%d", msg.SrcRoleid, msg.DstRoleid, ret)
		}
		log.Printf("ctrl[chat] WorldChatReport src=%d dst=%d reported_today=%d total=%d", msg.SrcRoleid, msg.DstRoleid, day, total)
	}
	_ = p.SendProto(uproto.TypeWorldChatReportRe, re)
}

// sameDay is CheckTimeHelper::CheckCanDailyUpdate inverted (local day).
func sameDay(a, b int64) bool {
	if a == 0 {
		return false
	}
	ta, tb := time.Unix(a, 0), time.Unix(b, 0)
	return ta.YearDay() == tb.YearDay() && ta.Year() == tb.Year()
}

// handleGetClusterRoleList is GetClusterRoleList::Handle: forwarded to hestia
// for an online role.
func (s *Server) handleGetClusterRoleList(body []byte) {
	var msg uproto.GetClusterRoleList
	if decodeProto(body, &msg) != nil || s.cfg.CentralCS {
		return
	}
	if _, ok := s.roles.GetOnline(msg.Roleid); !ok {
		return
	}
	log.Printf("ctrl[hestia] GetClusterRoleList role=%d sid=%d", msg.Roleid, msg.UclientSid)
	if s.hestia != nil {
		_ = s.hestia.SendProto(uproto.TypeGetClusterRoleList, &msg)
	}
}

// handleInviteAccountFriend is InviteAccountFriend::Handle.
func (s *Server) handleInviteAccountFriend(body []byte) {
	var msg uproto.InviteAccountFriend
	if decodeProto(body, &msg) != nil || s.cfg.CentralCS {
		return
	}
	log.Printf("ctrl[hestia] InviteAccountFriend role=%d dest_aid=%q", msg.Roleid, msg.DestAid)
	o, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	fail := func(ret int32) {
		_ = s.gates.SendProtoToGate(o.GateSID, uproto.TypeInviteAccountFriendRe, &uproto.InviteAccountFriendRe{
			Retcode: ret, Roleid: msg.Roleid, DestAid: msg.DestAid, UclientSid: o.UclientSid,
		})
	}
	switch {
	case !bytes.Equal(msg.SrcAid, o.AccountID):
		fail(errInviteAccountMismatch)
	case len(msg.DestAid) == 0:
		fail(errInviteNoDestAccount)
	case s.hestia == nil || s.hestia.SendProto(uproto.TypeInviteAccountFriend, &msg) != nil:
		fail(errInviteHestiaDown)
	}
}

// handleInviteAccountFriendRe is InviteAccountFriend_Re::Handle: on success
// the inviter gets template mail 10449 titled with the invited account; the
// answer goes to the inviter's client either way.
func (s *Server) handleInviteAccountFriendRe(body []byte) {
	var msg uproto.InviteAccountFriendRe
	if decodeProto(body, &msg) != nil {
		return
	}
	log.Printf("ctrl[hestia] InviteAccountFriend_Re ret=%d role=%d dest_aid=%q", msg.Retcode, msg.Roleid, msg.DestAid)
	if msg.Retcode == 0 {
		s.sendTemplateMail(msg.Roleid, inviteFriendMailTid, ucs2(string(msg.DestAid)), 0, 0, 1)
	}
	if o, ok := s.roles.GetOnline(msg.Roleid); ok && o.GateSID != 0 {
		msg.UclientSid = o.UclientSid
		msg.GateId = uint32(o.GateID)
		_ = s.gates.SendProtoToGate(o.GateSID, uproto.TypeInviteAccountFriendRe, &msg)
	}
}

// ucs2 is CharsetConverter::conv_charset_g2u for ASCII text (UTF-16LE).
func ucs2(v string) []byte {
	u := utf16.Encode([]rune(v))
	out := make([]byte, 0, 2*len(u))
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

// handlePlayerBindPartner is PlayerBindPartner::Handle: only returning
// players may bind; bind_aid is the role's account, then hestia decides.
func (s *Server) handlePlayerBindPartner(body []byte) {
	var msg uproto.PlayerBindPartner
	if decodeProto(body, &msg) != nil {
		return
	}
	log.Printf("ctrl[hestia] PlayerBindPartner bind=%d bound=%d bind_act=%d bound_act=%d", msg.BindRid, msg.BoundRid, msg.BindAct, msg.BoundAct)
	o, ok := s.roles.GetOnline(msg.BindRid)
	if !ok {
		return
	}
	fail := func(ret int32) {
		_ = s.gates.SendProtoToGate(o.GateSID, uproto.TypePlayerBindPartnerRe, &uproto.PlayerBindPartnerRe{
			Retcode: ret, BindRid: msg.BindRid, BoundRid: msg.BoundRid,
		})
	}
	c, _ := s.roles.GetCached(msg.BindRid)
	if c == nil || c.Info.IsReturnRole == 0 {
		fail(errBindPartnerNotReturn)
		return
	}
	msg.BindAid = bytes.Clone(o.AccountID)
	if s.hestia == nil || s.hestia.SendProto(uproto.TypePlayerBindPartner, &msg) != nil {
		fail(errBindPartnerHestiaDown)
	}
}

// handleQueryRemotePlayer answers RPC QueryRemotePlayer (2000) from a GS:
// online target -> retcode 0 with its gate, line position and team; online
// below level 2 -> 38; offline -> 37 with the RoleBase data (equipment,
// offline property) from the DB, as OfflineObservation::Handle fills it after
// GetRoleBase; unknown role -> 38.
func (s *Server) handleQueryRemotePlayer(p *PeerConn, xid uint32, body []byte) {
	res := &uproto.QueryRemotePlayerRes{Retcode: -1}
	var req uproto.QueryRemotePlayerReq
	if decodeProto(body, &req) != nil {
		_ = p.SendRPCResponse(uproto.TypeQueryRemotePlayer, xid, res)
		return
	}
	defer func() {
		log.Printf("ctrl[observe] QueryRemotePlayer target=%d observer=%d ret=%d", req.Roleid, req.Observer, res.Retcode)
		_ = p.SendRPCResponse(uproto.TypeQueryRemotePlayer, xid, res)
	}()
	c, _ := s.roles.GetCached(req.Roleid)
	if o, ok := s.roles.GetOnline(req.Roleid); ok {
		level := o.Level
		if c != nil && c.Info.Level > level {
			level = c.Info.Level
		}
		if level <= 1 {
			res.Retcode = queryRemoteNotFound
			return
		}
		res.Retcode = 0
		res.GateId = uint32(o.GateID)
		res.UclientSid = o.UclientSid
		res.Name = bytes.Clone(o.Name)
		res.Level = level
		res.Prof = o.Prof
		res.Gender = o.Gender
		res.TeamId = s.teams.TeamIDOf(req.Roleid)
		if c != nil {
			res.WorldTid, res.X, res.Y, res.Z = c.Info.WorldTid, c.Info.Posx, c.Info.Posy, c.Info.Posz
			if len(res.Name) == 0 {
				res.Name = bytes.Clone(c.Info.Name)
			}
		}
		return
	}

	res.Retcode = queryRemoteOffline
	if obs, ok := s.roles.GetOnline(req.Observer); ok {
		res.GateId = uint32(obs.GateID)
		res.UclientSid = obs.UclientSid
	}
	raw, err := s.db.CallRPCSync(uproto.TypeGetRoleBase, &uproto.RoleId{Id: req.Roleid}, 10*time.Second)
	var rb uproto.RoleBaseRes
	if err != nil || decodeProto(raw, &rb) != nil || rb.Retcode != uproto.ErrSuccess {
		res.Retcode = queryRemoteNotFound
		return
	}
	res.Name = rb.Value.Name
	res.Level = rb.Level
	res.Prof = rb.Prof
	res.Gender = rb.Value.Gender
	res.SkinId = rb.SkinId
	res.EffectLevel = rb.EffectLevel
	res.FightValue = rb.FightValue
	res.Equipment = rb.Equipment
	res.LeagueId = rb.Value.LeagueId
	res.OfflineProperty = rb.OfflineProperty
	res.OfflineFightvalue = rb.OfflineFightvalue
	if c != nil {
		res.TeamId = c.Info.TeamId
		res.WorldTid, res.X, res.Y, res.Z = c.Info.WorldTid, c.Info.Posx, c.Info.Posy, c.Info.Posz
	}
}
