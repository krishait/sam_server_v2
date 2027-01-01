package gate

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"log"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// handleClientFrame validates state, handles explicit C2S protocols/ProxyRpc responses,
// and falls back to forward_gen's c2sForwardRules. Returns false if the session should close.
func (g *GateServer) handleClientFrame(sess *ClientSession, typeID uint32, payload []byte) bool {
	sess.mu.Lock()
	st := sess.state
	ign := sess.ignore
	sess.mu.Unlock()

	// Client replies to Ctrl->Client ProxyRpcs (typeID matches ProxyRpc set with high bit 0).
	if isProxyRPC(typeID) && len(payload) >= 4 {
		xid := binary.BigEndian.Uint32(payload[:4])
		if (xid & gnet.RPCRequestBit) == 0 {
			g.ctrl.RelayProxyResponse(typeID, payload)
			return true
		}
	}

	g.mu.RLock()
	forbid := g.forbidC2S[typeID]
	g.mu.RUnlock()
	if forbid {
		return true
	}

	if !StateAllows(st, typeID) {
		if ign {
			return true
		}
		if st == StateReadyGame && typeID == uproto.TypeLineData {
			return true
		}
		log.Printf("gate[%d] sid=%d proto %d(%s) disallowed in state %d", g.cfg.ID, sess.sid, typeID, ProtoName(typeID), st)
		return false
	}

	switch typeID {
	case uproto.TypeCommonResponse:
		g.handleCommonResponse(sess, payload)
	case uproto.TypeResponse:
		g.handleResponse(sess, payload)
	case uproto.TypeKeyReestablish:
		g.handleKeyReestablish(sess, payload)
	case uproto.TypeKeyExchange:
		g.handleKeyExchange(sess, payload)
	case uproto.TypeLineListRe:
		// Client ack/no-op in C++ LineList_Re::Handle.
		return true
	case uproto.TypeKeepAlive:
		g.SetAliveTime(sess.sid, 180)
	case uproto.TypePingCounter:
		g.SetAliveTime(sess.sid, 180)
		_ = sess.SendFrame(uproto.TypePingCounter, payload)
	case uproto.TypeGetLineList:
		g.handleGetLineList(sess)
	case uproto.TypeRoleList:
		g.handleRoleList(sess, payload)
	case uproto.TypeCreateRole:
		g.handleCreateRole(sess, payload)
	case uproto.TypeDeleteRole:
		g.handleDeleteRole(sess, payload)
	case uproto.TypeUndoDeleteRole:
		g.handleUndoDeleteRole(sess, payload)
	case uproto.TypeSelectRole:
		g.handleSelectRole(sess, payload)
	case uproto.TypeReLogin:
		g.handleReLogin(sess, payload)
	case uproto.TypeEnterWorld:
		g.handleEnterWorld(sess, payload)
	case uproto.TypePlayerLogout:
		g.handlePlayerLogout(sess, payload)
	case uproto.TypeLineData:
		g.SetAliveTime(sess.sid, 180)
		g.handleClientLineData(sess, payload)
	case uproto.TypePublicChat:
		g.handleClientPublicChat(sess, payload)
	case uproto.TypePrivateChat:
		g.handleClientPrivateChat(sess, payload)
	case uproto.TypeGetLineShopOrderID:
		g.handleGetLineShopOrderID(sess, payload)
	case uproto.TypeGetRoleBindInfo:
		g.handleGetRoleBindInfo(sess, payload)
	case uproto.TypeTokenRefresh:
		_ = g.ctrl.SendFrame(typeID, payload)
	case uproto.TypeClientLogReport:
		// Consumed/logged cleanly without forwarding.
		return true
	case uproto.TypeDebugCommand:
		// No-op in production/C++ unless debugging; drop harmlessly.
		return true
	default:
		rule, ok := c2sForwardRules[typeID]
		if !ok {
			g.recordUnknown(typeID)
			log.Printf("gate[%d] unknown c2s proto id=%d(%s) sid=%d", g.cfg.ID, typeID, ProtoName(typeID), sess.sid)
			return true
		}
		if rule.noop {
			return true
		}
		g.handleGenericC2S(sess, typeID, payload, rule)
	}
	return true
}

// HandleCtrlProtocol processes all non-RPC frames arriving from Ctrl.
func (g *GateServer) HandleCtrlProtocol(typeID uint32, payload []byte) {
	switch typeID {
	case uproto.TypeKeepAlive:
		return

	case uproto.TypeConfigGate:
		var m uproto.ConfigGate
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		g.debugMode.Store(m.DebugMode != 0)
		g.gameID.Store(m.GameID)
		g.clusterID.Store(m.ClusterID)
		g.line.SetVersions(LineVersions{
			DataDataVersion:   m.DataDataVersion,
			DataStructVersion: m.DataStructVersion,
			TaskDataVersion:   m.TaskDataVersion,
			TaskStructVersion: m.TaskStructVersion,
		})
		log.Printf("gate[%d] ConfigGate debug=%d game_id=%d cluster_id=%d dd=%d ds=%d td=%d ts=%d",
			g.cfg.ID, m.DebugMode, m.GameID, m.ClusterID,
			m.DataDataVersion, m.DataStructVersion, m.TaskDataVersion, m.TaskStructVersion)
		_ = g.ctrl.SendProto(uproto.TypeConfigGateRe, &uproto.ConfigGateRe{GateVersion: 17859})

	case uproto.TypeAnnounceServerAttr:
		var m uproto.AnnounceServerAttribute
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		g.SetServerAttr(m.Attr, m.FuncMask)

	case uproto.TypeOnlineAnnounce:
		var m uproto.OnlineAnnounce
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		if !g.ValidAccount(m.UclientSid, m.Accountid) {
			_ = g.ctrl.SendProto(uproto.TypeStatusAnnounce, &uproto.StatusAnnounce{
				Accountid:  m.Accountid,
				UclientSid: m.UclientSid,
				Status:     0,
			})
			return
		}
		if sess := g.getSession(m.UclientSid); sess != nil {
			sess.changeState(StateWaitRoleList)
			_ = sess.SendFrame(typeID, payload)
		}

	case uproto.TypeRoleListRe:
		r := gnet.NewReader(payload)
		_ = r.I32() // result
		handle := r.I32()
		aid := r.Octets()
		sidOff := r.Offset()
		uclientSID := r.U32()
		if r.Err() != nil {
			return
		}
		if !g.ValidAccount(uclientSID, aid) {
			_ = g.ctrl.SendProto(uproto.TypeStatusAnnounce, &uproto.StatusAnnounce{
				Accountid:  aid,
				UclientSid: uclientSID,
				Status:     0,
			})
			return
		}
		sess := g.getSession(uclientSID)
		if sess == nil {
			return
		}
		if handle == -1 {
			sess.changeState(StateSelectRole)
			g.SetAliveTime(uclientSID, 180)
		} else {
			sess.changeState(StateWaitRoleList)
		}
		fwd := make([]byte, len(payload))
		copy(fwd, payload)
		if sidOff+4 <= len(fwd) {
			binary.BigEndian.PutUint32(fwd[sidOff:sidOff+4], 0)
		}
		_ = sess.SendFrame(typeID, fwd)

	case uproto.TypeCreateRoleRe:
		var m uproto.CreateRoleRe
		if err := m.DecodeHeader(gnet.NewReader(payload)); err != nil {
			return
		}
		if !g.ValidSid(m.UclientSid) {
			return
		}
		if sess := g.getSession(m.UclientSid); sess != nil {
			sess.changeState(StateSelectRole)
			_ = sess.SendFrame(typeID, payload)
		}

	case uproto.TypeDeleteRoleRe:
		var m uproto.DeleteRoleRe
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		if sess := g.getSession(m.UclientSid); sess != nil {
			sess.changeState(StateSelectRole)
			_ = sess.SendFrame(typeID, payload)
		}

	case uproto.TypeUndoDeleteRoleRe:
		var m uproto.UndoDeleteRoleRe
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		if !g.ValidSid(m.UclientSid) {
			return
		}
		if sess := g.getSession(m.UclientSid); sess != nil {
			sess.changeState(StateSelectRole)
			_ = sess.SendFrame(typeID, payload)
		}

	case uproto.TypePlayerLoginRe:
		var m uproto.PlayerLoginRe
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		sess := g.getSession(m.UclientSid)
		if sess == nil {
			return
		}
		sr := &uproto.SelectRoleRe{
			Result:   m.Result,
			WorldTid: m.WorldTid,
			X:        m.X,
			Y:        m.Y,
			Z:        m.Z,
			LineID:   m.SrcLineID,
		}
		switch {
		case m.Result == 0x24: // 36 = retryable role select state
			sess.changeState(StateSelectRole)
		case m.Result != 0:
			sess.mu.Lock()
			sess.state = StateToDisconnect
			sess.stateEnteredAt = time.Now()
			sess.readyCloseAt = time.Now().Add(5 * time.Second)
			sess.ignore = true
			sess.mu.Unlock()
		default:
			g.RoleLogin(m.UclientSid, m.Roleid, m.SrcLineID)
		}
		_ = sess.SendProto(uproto.TypeSelectRoleRe, sr)

	case uproto.TypeKickoutAccount:
		var m uproto.KickoutAccount
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		sess := g.getSession(m.UclientSid)
		if sess == nil {
			return
		}
		// KickoutAccount::Handle of the C++ gate: cause 0 closes the session at
		// once; any other cause (for the account still on that sid) goes through
		// SessionError: ErrorInfo(errcode = cause) and the ToDisconnect state,
		// so the socket stays open until the client has read the ErrorInfo and
		// closes itself (or the 5 s ready-close fires). Closing right after the
		// write lost the ErrorInfo (RST on unread input), the client took it for
		// a broken link and auto-reconnected, kicking the other device back:
		// two devices on one account kicked each other in a loop.
		if m.Cause == 0 {
			sess.closeConn()
			return
		}
		if g.ValidAccount(m.UclientSid, m.Accountid) {
			g.SessionError(m.UclientSid, m.Cause, kickoutMessage(m.Cause))
		}

	case uproto.TypePlayerChangeLineRe:
		var m uproto.PlayerChangeLineRe
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		if !g.ValidSid(m.UclientSid) {
			return
		}
		sess := g.getSession(m.UclientSid)
		if sess == nil {
			return
		}
		if m.Retcode == 0 {
			sess.mu.Lock()
			if sess.roleID == m.Roleid {
				sess.lineID = m.LineID
				sess.state = StateReadyGame
				sess.stateEnteredAt = time.Now()
				sess.ignore = true
			}
			sess.mu.Unlock()
			g.mu.Lock()
			if rd, ok := g.roleMap[m.Roleid]; ok && rd.SID == m.UclientSid {
				rd.LineID = m.LineID
			}
			g.mu.Unlock()
			g.SetAliveTime(m.UclientSid, 180)
		} else {
			sess.mu.Lock()
			sess.state = StateDataExchgServer
			sess.stateEnteredAt = time.Now()
			sess.ignore = false
			sess.mu.Unlock()
			g.SetAliveTime(m.UclientSid, 180)
		}
		_ = sess.SendFrame(typeID, payload)

	case uproto.TypePlayerLogout:
		var m uproto.PlayerLogout
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		if !g.ValidRole(m.UclientSid, m.Roleid) {
			return
		}
		g.RoleLogout(m.UclientSid, m.Roleid)
		sess := g.getSession(m.UclientSid)
		if sess == nil {
			return
		}
		_ = sess.SendFrame(typeID, payload)
		if m.Result == 0 {
			g.SetReadyCloseTime(m.UclientSid, 30)
			sess.changeState(StateSelectRole)
		} else if m.Result == 1 {
			sess.mu.Lock()
			sess.ignore = true
			sess.mu.Unlock()
		}

	case uproto.TypePlayerStatusNotify:
		var m uproto.PlayerStatusNotify
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		// Flag 1 carries the chat ban: Time = seconds left. Time <= 0 with a
		// type set lifts it (admin unmute); an empty forbid changes nothing.
		if m.Flag == 1 && (m.Forbidchat.Time > 0 || m.Forbidchat.Type != 0) {
			if sess := g.getSession(m.UclientSid); sess != nil {
				sess.mu.Lock()
				sess.forbidChatInfo = m.Forbidchat
				if m.Forbidchat.Time > 0 {
					sess.forbidChatUntil = time.Now().Add(time.Duration(m.Forbidchat.Time) * time.Second)
				} else {
					sess.forbidChatUntil = time.Time{}
				}
				sess.mu.Unlock()
			}
		}

	case uproto.TypeAnnounceForbidInfo:
		// ctrl tells the player about a ban; Disconnect != 0 closes the session
		// after a short pause so the client can show the notice.
		var m uproto.AnnounceForbidInfo
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		sess := g.getSession(m.UclientSid)
		if sess == nil {
			return
		}
		_ = sess.SendProto(uproto.TypeAnnounceForbidInfo, &m)
		if m.Disconnect != 0 {
			time.AfterFunc(1500*time.Millisecond, sess.closeConn)
		}

	case uproto.TypePrivateChat:
		var m uproto.PrivateChat
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		g.mu.RLock()
		rd := g.roleMap[m.DstRoleid]
		var targetSID uint32
		if rd != nil && rd.Status == 5 {
			targetSID = rd.SID
		}
		g.mu.RUnlock()
		if targetSID != 0 {
			g.SendToSession(targetSID, typeID, payload)
		}

	case uproto.TypeWorldChat:
		g.broadcastOnline(uproto.TypeWorldChat, payload)

	case uproto.TypeChatBroadCast:
		g.broadcastOnline(uproto.TypeChatMessage, payload)

	case uproto.TypeBroadcastProtocol:
		var m uproto.BroadcastProtocol
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		if ptype, pdata, ok := unwrapInnerFrame(m.Proto); ok {
			g.broadcastOnline(ptype, pdata)
		}

	case uproto.TypeMultiSendProtocol:
		var m uproto.MultiSendProtocol
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		if ptype, pdata, ok := unwrapInnerFrame(m.Proto); ok {
			for _, p := range m.Playerlist {
				if g.ValidRole(p.UclientSid, p.Roleid) {
					g.SendToSession(p.UclientSid, ptype, pdata)
				}
			}
		}

	case uproto.TypeRenameRoleRe:
		r := gnet.NewReader(payload)
		_ = r.U32()
		roleID := r.I64()
		_ = r.Octets()
		uclientSID := r.U32()
		if r.Err() == nil && g.IsRoleOnGame(roleID) {
			g.SendToSession(uclientSID, typeID, payload)
		}

	case uproto.TypeSyncLeagueName:
		g.broadcastAllRoles(typeID, payload)

	case uproto.TypeDisconnectPlayer:
		var m uproto.DisconnectPlayer
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		var sid uint32
		if g.ValidRole(m.UclientSid, m.Roleid) {
			sid = m.UclientSid
		} else {
			g.mu.RLock()
			if rd := g.roleMap[m.Roleid]; rd != nil {
				sid = rd.SID
			}
			g.mu.RUnlock()
		}
		if sid != 0 {
			g.CloseSession(sid, "ctrl DisconnectPlayer")
		}

	case uproto.TypeChatMultiCast:
		var m uproto.ChatMultiCast
		if err := m.Decode(gnet.NewReader(payload)); err != nil {
			return
		}
		chat := &uproto.ChatMessage{
			Channel:   m.Channel,
			Emotion:   m.Emotion,
			SrcVip:    m.SrcVip,
			SrcRoleid: m.SrcRoleid,
			Msg:       m.Msg,
			Data:      m.Data,
		}
		w := gnet.NewWriter(len(m.Msg) + len(m.Data) + 24)
		chat.Encode(w)
		chatBytes := w.Bytes()
		for _, p := range m.Playerlist {
			if g.ValidRole(p.UclientSid, p.Roleid) {
				g.SendToSession(p.UclientSid, uproto.TypeChatMessage, chatBytes)
			}
		}

	case uproto.TypeChangeCSRe:
		r := gnet.NewReader(payload)
		retcode := r.I32()
		aid := r.Octets()
		roleID := r.I64()
		_ = r.U8()
		_ = r.U32()
		_ = r.Octets()
		_ = r.U32()
		uclientSID := r.U32()
		if r.Err() == nil && g.ValidAccount(uclientSID, aid) && g.ValidRole(uclientSID, roleID) {
			g.SendToSession(uclientSID, typeID, payload)
			if retcode == 0 {
				g.SetReadyCloseTime(uclientSID, 30)
				if sess := g.getSession(uclientSID); sess != nil {
					sess.mu.Lock()
					sess.status = 3
					sess.accountID = nil
					sess.mu.Unlock()
				}
				g.mu.Lock()
				if rd := g.roleMap[roleID]; rd != nil && rd.SID == uclientSID {
					rd.Status = 3
				}
				g.mu.Unlock()
			}
		}

	case uproto.TypeEnterReturnServerRe:
		r := gnet.NewReader(payload)
		_ = r.U32()
		aid := r.Octets()
		uclientSID := r.U32()
		if r.Err() == nil {
			if !g.ValidAccount(uclientSID, aid) {
				_ = g.ctrl.SendProto(uproto.TypeStatusAnnounce, &uproto.StatusAnnounce{
					Accountid:  aid,
					UclientSid: uclientSID,
					Status:     0,
				})
				return
			}
			if sess := g.getSession(uclientSID); sess != nil {
				sess.changeState(StateWaitRoleList)
				g.SetAliveTime(uclientSID, 120)
				_ = sess.SendFrame(typeID, payload)
			}
		}

	default:
		rule, ok := s2cForwardRules[typeID]
		if !ok {
			g.recordUnknown(typeID)
			log.Printf("gate[%d] unknown ctrl->gate proto id=%d(%s) len=%d", g.cfg.ID, typeID, ProtoName(typeID), len(payload))
			return
		}
		if rule.noop {
			return
		}
		g.handleGenericS2C(typeID, payload, rule)
	}
}

func (g *GateServer) broadcastOnline(typeID uint32, payload []byte) {
	g.mu.RLock()
	targets := make([]uint32, 0, len(g.roleMap))
	for _, rd := range g.roleMap {
		if rd.Status == 5 {
			targets = append(targets, rd.SID)
		}
	}
	g.mu.RUnlock()
	for _, sid := range targets {
		g.SendToSession(sid, typeID, payload)
	}
}

func (g *GateServer) broadcastAllRoles(typeID uint32, payload []byte) {
	g.mu.RLock()
	targets := make([]uint32, 0, len(g.roleMap))
	for _, rd := range g.roleMap {
		targets = append(targets, rd.SID)
	}
	g.mu.RUnlock()
	for _, sid := range targets {
		g.SendToSession(sid, typeID, payload)
	}
}

// --- Explicit C2S handlers ---

func (g *GateServer) handleCommonResponse(sess *ClientSession, payload []byte) {
	var m uproto.CommonResponse
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		sess.closeConn()
		return
	}
	if len(m.UID) == 0 {
		sess.closeConn()
		return
	}

	mac := formatMAC(m.Mac)
	dev := sanitizeToken(m.Device)
	osInfo := sanitizeToken(m.OSInfo)

	sess.mu.Lock()
	sess.channelID = m.ChannelID
	sess.accountID = append([]byte(nil), m.UID...)
	sess.response = nil
	sess.mac = mac
	sess.device = dev
	sess.osInfo = osInfo
	sess.deviceToken = append([]byte(nil), m.DeviceToken...)
	sess.appID = append([]byte(nil), m.AppID...)
	sess.providerType = append([]byte(nil), m.ProviderType...)
	sess.providerKey = append([]byte(nil), m.ProviderKey...)
	sess.token = append([]byte(nil), m.Token...)
	sess.state = StateResponseRecv
	sess.stateEnteredAt = time.Now()
	sess.mu.Unlock()

	g.mu.Lock()
	g.halfLoginSet[sess.sid] = true
	g.mu.Unlock()

	log.Printf("gate[%d] CommonResponse uid=%s channel=%d mac=%s sid=%d",
		g.cfg.ID, string(m.UID), m.ChannelID, string(mac), sess.sid)

	req := &uproto.CommonAuthReq{
		ChannelID: m.ChannelID,
		UID:       m.UID,
		Token:     m.Token,
		AppID:     m.AppID,
		ExtInfo:   m.TimeStamp,
	}
	sid := sess.sid
	g.ctrl.CallRPC(uproto.TypeCommonAuth, req, defaultRPCTimeout, func(resBytes []byte, err error) {
		if err != nil {
			g.SessionError(sid, 12, "CommonAuth timeout/error")
			return
		}
		var res uproto.CommonAuthRes
		if decErr := res.Decode(gnet.NewReader(resBytes)); decErr != nil {
			g.SessionError(sid, 12, "CommonAuth decode error")
			return
		}
		if res.Retcode != 0 {
			code := res.Retcode
			if code == 10 {
				code = 11
			}
			g.SessionError(sid, code, "CommonAuth failed")
			return
		}
		s := g.getSession(sid)
		if s == nil {
			return
		}
		s.mu.Lock()
		if len(res.Accountid) > 0 {
			s.accountID = append([]byte(nil), res.Accountid...)
		}
		respKey := append([]byte(nil), s.response...)
		s.mu.Unlock()
		g.loginSetup(s, respKey)
	})
}

func (g *GateServer) handleResponse(sess *ClientSession, payload []byte) {
	var m uproto.Response
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		sess.closeConn()
		return
	}
	mac := formatMAC(m.Mac)
	sess.mu.Lock()
	sess.accountName = append([]byte(nil), m.Accountname...)
	sess.response = append([]byte(nil), m.Response...)
	sess.mac = mac
	ch := append([]byte(nil), sess.challenge...)
	ip := sess.clientIP
	sess.state = StateResponseRecv
	sess.stateEnteredAt = time.Now()
	sess.mu.Unlock()

	g.mu.Lock()
	g.halfLoginSet[sess.sid] = true
	g.mu.Unlock()

	sid := sess.sid
	req := &uproto.MatrixPasswdReq{
		Accountname: m.Accountname,
		Challenge:   ch,
		LoginIP:     ip,
	}
	g.ctrl.CallRPC(uproto.TypeMatrixPasswd, req, defaultRPCTimeout, func(resBytes []byte, err error) {
		if err != nil {
			g.SessionError(sid, 12, "MatrixPasswd timeout/error")
			return
		}
		var res uproto.MatrixPasswdRes
		if decErr := res.Decode(gnet.NewReader(resBytes)); decErr != nil {
			g.SessionError(sid, 12, "MatrixPasswd decode error")
			return
		}
		if res.Retcode != 0 {
			code := res.Retcode
			if code == 10 {
				code = 11
			}
			g.SessionError(sid, code, "MatrixPasswd failed")
			return
		}
		s := g.getSession(sid)
		if s == nil {
			return
		}
		s.mu.Lock()
		s.accountID = append([]byte(nil), res.Accountid...)
		s.channelID = 10000
		if len(res.Response) > 0 {
			s.response = append([]byte(nil), res.Response...)
		}
		respKey := append([]byte(nil), s.response...)
		s.mu.Unlock()
		g.loginSetup(s, respKey)
	})
}

func (g *GateServer) handleKeyReestablish(sess *ClientSession, payload []byte) {
	var m uproto.KeyReestablish
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		sess.closeConn()
		return
	}
	sess.mu.Lock()
	sess.accountID = append([]byte(nil), m.Accountid...)
	sess.state = StateKeyReestablished
	sess.stateEnteredAt = time.Now()
	ip := sess.clientIP
	sess.mu.Unlock()

	sid := sess.sid
	req := &uproto.PlayerIdentityMatchReq{
		Accountid:    m.Accountid,
		Roleid:       m.Roleid,
		Ip:           ip,
		Flag:         m.Flag,
		PlatformType: m.PlatformType,
		SrcClusterId: m.SrcClusterID,
		Random:       m.Random,
		UclientSid:   sid,
	}
	g.ctrl.CallRPC(uproto.TypePlayerIdentityMatch, req, defaultRPCTimeout, func(resBytes []byte, err error) {
		if err != nil {
			g.SessionError(sid, 12, "PlayerIdentityMatch timeout")
			return
		}
		var res uproto.PlayerIdentityMatchRes
		if decErr := res.Decode(gnet.NewReader(resBytes)); decErr != nil || res.Retcode != 0 {
			sess := g.getSession(sid)
			if sess != nil {
				sess.closeConn()
			}
			return
		}
		s := g.getSession(sid)
		if s == nil {
			return
		}
		ic, err1 := NewARCFour(res.IcryptKey)
		oc, err2 := NewCompressARCFour(res.OcryptKey)
		if err1 != nil || err2 != nil {
			s.closeConn()
			return
		}
		s.icryptMu.Lock()
		s.icrypt = ic
		s.icryptMu.Unlock()
		s.SetOCrypt(oc)
		s.mu.Lock()
		s.accountID = append([]byte(nil), m.Accountid...)
		s.accountName = append([]byte(nil), res.Accountname...)
		s.icryptKey = append([]byte(nil), res.IcryptKey...)
		s.loginTime = time.Now()
		s.mu.Unlock()
		_ = s.SendProto(uproto.TypeOnlineAnnounce, &uproto.OnlineAnnounce{
			Accountid:  m.Accountid,
			UclientSid: sid,
			ClusterID:  res.ClusterId,
		})
		s.changeState(StateKeyReestablished)
	})
}

func (g *GateServer) loginSetup(sess *ClientSession, respKey []byte) {
	serverNonce := make([]byte, 16)
	_, _ = rand.Read(serverNonce)

	icryptKey := HMACMD5(respKey, serverNonce)
	ic, err := NewARCFour(icryptKey)
	if err != nil {
		g.SessionError(sess.sid, 12, "icrypt init failed")
		return
	}

	// Install inbound ARCFour and transition state BEFORE transmitting KeyExchange,
	// because KeyExchange (3) from the client arrives encrypted with this key.
	sess.icryptMu.Lock()
	sess.icrypt = ic
	sess.icryptMu.Unlock()

	sess.mu.Lock()
	sess.icryptKey = append([]byte(nil), icryptKey...)
	sess.loginTime = time.Now()
	sess.state = StateIsecKeySend
	sess.stateEnteredAt = sess.loginTime
	sess.mu.Unlock()

	_ = sess.SendProto(uproto.TypeKeyExchange, &uproto.KeyExchange{Nonce: serverNonce})
}

func (g *GateServer) handleKeyExchange(sess *ClientSession, payload []byte) {
	var m uproto.KeyExchange
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		sess.closeConn()
		return
	}

	sess.mu.Lock()
	respKey := append([]byte(nil), sess.response...)
	icKey := append([]byte(nil), sess.icryptKey...)
	aid := append([]byte(nil), sess.accountID...)
	accName := append([]byte(nil), sess.accountName...)
	chID := sess.channelID
	dev := append([]byte(nil), sess.device...)
	osInfo := append([]byte(nil), sess.osInfo...)
	appID := append([]byte(nil), sess.appID...)
	ip := sess.clientIP
	sess.mu.Unlock()

	ocryptKey := HMACMD5(respKey, m.Nonce)
	oc, err := NewCompressARCFour(ocryptKey)
	if err != nil {
		sess.closeConn()
		return
	}
	sess.SetOCrypt(oc)

	lines := g.line.GetLineList()
	if len(lines) == 0 {
		g.SendErrorInfo(sess.sid, 27, "no lines available")
		g.line.RequestLineLimits()
		return
	}

	// Send LineList (12) encrypted with CompressARCFour, transition to KeyExchgSucc,
	// and issue AccountLogin RPC (5) to Ctrl.
	_ = sess.SendProto(uproto.TypeLineList, &uproto.LineList{Linelist: lines})
	sess.changeState(StateKeyExchgSucc)

	sid := sess.sid
	req := &uproto.AccountLoginReq{
		Accountid:   aid,
		UclientSid:  sid,
		LoginIP:     ip,
		Accountname: accName,
		IcryptKey:   icKey,
		OcryptKey:   ocryptKey,
		ChannelID:   chID,
		Device:      dev,
		OSType:      osInfo,
		AppID:       appID,
	}
	g.ctrl.CallRPC(uproto.TypeAccountLogin, req, defaultRPCTimeout, func(resBytes []byte, err error) {
		if err != nil {
			g.SessionError(sid, 12, "AccountLogin timeout")
			return
		}
		var res uproto.AccountLoginRes
		if decErr := res.Decode(gnet.NewReader(resBytes)); decErr != nil {
			g.SessionError(sid, 12, "AccountLogin decode error")
			return
		}
		if !g.ValidAccount(sid, aid) {
			return
		}
		if res.Retcode != 0 && res.Retcode != 6 && res.Retcode != 14 {
			g.SessionError(sid, res.Retcode, "AccountLogin rejected")
			return
		}
		g.mu.Lock()
		delete(g.halfLoginSet, sid)
		g.mu.Unlock()
		if s := g.getSession(sid); s != nil {
			s.mu.Lock()
			s.isGM = res.IsGM != 0
			s.mu.Unlock()
		}
	})
}

func (g *GateServer) handleGetLineList(sess *ClientSession) {
	sess.mu.Lock()
	ok := sess.roleID > 0
	sess.mu.Unlock()
	if !ok {
		return
	}
	lines := g.line.GetLineList()
	_ = sess.SendProto(uproto.TypeLineList, &uproto.LineList{Linelist: lines})
}

func (g *GateServer) handleRoleList(sess *ClientSession, payload []byte) {
	var m uproto.RoleList
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		return
	}
	if !g.ValidAccount(sess.sid, m.Accountid) {
		return
	}
	m.UclientSid = sess.sid
	sess.changeState(StateRoleListRecv)
	_ = g.ctrl.SendProto(uproto.TypeRoleList, &m)
}

func (g *GateServer) handleCreateRole(sess *ClientSession, payload []byte) {
	r := gnet.NewReader(payload)
	aid := r.Octets()
	_ = r.U32() // uclient_sid
	if r.Err() != nil || !g.ValidAccount(sess.sid, aid) {
		return
	}
	rest := r.Rest()
	w := gnet.NewWriter(len(payload) + 8)
	w.Octets(aid)
	w.U32(sess.sid)
	w.Raw(rest)
	sess.changeState(StateCreateRoleRecv)
	_ = g.ctrl.SendFrame(uproto.TypeCreateRole, w.Bytes())
}

func (g *GateServer) handleDeleteRole(sess *ClientSession, payload []byte) {
	r := gnet.NewReader(payload)
	roleID := r.I64()
	if r.Err() != nil || !g.ValidSid(sess.sid) {
		return
	}
	w := gnet.NewWriter(16)
	w.I64(roleID)
	w.U32(sess.sid)
	sess.changeState(StateDeleteRoleRecv)
	_ = g.ctrl.SendFrame(uproto.TypeDeleteRole, w.Bytes())
}

func (g *GateServer) handleUndoDeleteRole(sess *ClientSession, payload []byte) {
	r := gnet.NewReader(payload)
	roleID := r.I64()
	if r.Err() != nil || !g.ValidSid(sess.sid) {
		return
	}
	w := gnet.NewWriter(16)
	w.I64(roleID)
	w.U32(sess.sid)
	sess.changeState(StateUndoDeleteRoleRecv)
	_ = g.ctrl.SendFrame(uproto.TypeUndoDeleteRole, w.Bytes())
}

func (g *GateServer) handleSelectRole(sess *ClientSession, payload []byte) {
	var m uproto.SelectRole
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		return
	}
	switch g.line.CheckLineLimit(m.LineID) {
	case -1:
		g.SendErrorInfo(sess.sid, 27, "line list not ready")
		return
	case -2:
		g.SendErrorInfo(sess.sid, 26, "line not found")
		return
	case 1:
		g.SendErrorInfo(sess.sid, 25, "line full")
		return
	}

	sess.mu.Lock()
	ip := sess.clientIP
	chID := sess.channelID
	dev := append([]byte(nil), sess.device...)
	sess.state = StateSelectRoleRecv
	sess.stateEnteredAt = time.Now()
	sess.mu.Unlock()

	pl := &uproto.PlayerLogin{
		Roleid:       m.Roleid,
		LineID:       m.LineID,
		GateID:       int32(g.cfg.ID),
		UclientSid:   sess.sid,
		LoginIP:      ip,
		LoginType:    0,
		Flag:         m.Flag,
		ChannelID:    chID,
		DeviceUniqid: dev,
	}
	_ = g.ctrl.SendProto(uproto.TypePlayerLogin, pl)
}

func (g *GateServer) handleReLogin(sess *ClientSession, payload []byte) {
	var m uproto.ReLogin
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		return
	}
	switch g.line.CheckLineLimit(m.LineID) {
	case -1:
		g.SendErrorInfo(sess.sid, 27, "line list not ready")
		return
	case -2:
		g.SendErrorInfo(sess.sid, 26, "line not found")
		return
	case 1:
		g.SendErrorInfo(sess.sid, 25, "line full")
		return
	}

	sess.mu.Lock()
	sess.state = StateSelectRoleRecv
	sess.stateEnteredAt = time.Now()
	sess.ignore = true
	sess.mu.Unlock()

	_ = g.ctrl.SendProto(uproto.TypePlayerReLogin, &uproto.PlayerReLogin{
		Roleid:     m.Roleid,
		LineID:     m.LineID,
		GateID:     int32(g.cfg.ID),
		UclientSid: sess.sid,
	})
}

func (g *GateServer) handleEnterWorld(sess *ClientSession, payload []byte) {
	var m uproto.EnterWorld
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		return
	}
	if !g.ValidRole(sess.sid, m.Roleid) {
		return
	}
	sess.mu.Lock()
	sess.status = 5
	sess.state = StateDataExchgServer
	sess.stateEnteredAt = time.Now()
	sess.ignore = false
	sess.mu.Unlock()

	g.mu.Lock()
	if rd, ok := g.roleMap[m.Roleid]; ok && rd.SID == sess.sid {
		rd.Status = 5
	}
	g.mu.Unlock()

	g.SetAliveTime(sess.sid, 180)
	_ = g.ctrl.SendProto(uproto.TypeEnterWorld, &uproto.EnterWorld{
		Roleid:     m.Roleid,
		GateID:     int32(g.cfg.ID),
		UclientSid: sess.sid,
	})
}

func (g *GateServer) handlePlayerLogout(sess *ClientSession, payload []byte) {
	var m uproto.PlayerLogout
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		return
	}
	if !g.ValidRole(sess.sid, m.Roleid) {
		return
	}
	g.RoleLogout(sess.sid, m.Roleid)
	m.GateID = int32(g.cfg.ID)
	m.UclientSid = sess.sid
	_ = g.ctrl.SendProto(uproto.TypePlayerLogout, &m)

	g.SetReadyCloseTime(sess.sid, 30)
	if m.Result == 1 {
		sess.mu.Lock()
		sess.ignore = true
		sess.mu.Unlock()
	} else {
		sess.changeState(StateSelectRole)
	}
}

func (g *GateServer) handleClientLineData(sess *ClientSession, payload []byte) {
	var m uproto.LineData
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		return
	}
	sess.mu.Lock()
	roleID := sess.roleID
	lineID := sess.lineID
	sess.mu.Unlock()
	if lineID == 0 || roleID <= 0 || len(m.Data) <= 1 {
		return
	}
	// Check first LE/byte command ID if C2S cmd forbid is configured.
	if len(m.Data) >= 2 {
		cmd := int32(binary.LittleEndian.Uint16(m.Data[:2]))
		g.mu.RLock()
		forbid := g.forbidC2SCmd[cmd]
		g.mu.RUnlock()
		if !forbid && g.blockDebugCmds.Load() && isGSDebugCmd(cmd) {
			forbid = true
		}
		g.rec.C2S(g.cfg.ID, roleID, sess.sid, lineID, m.Data, forbid)
		if forbid {
			return
		}
	}
	_ = g.line.DispatchProto(lineID, uproto.TypeC2SLineData, &uproto.C2SLineData{
		Roleid:     roleID,
		UclientSid: sess.sid,
		Data:       m.Data,
	})
}

func (g *GateServer) handleClientPublicChat(sess *ClientSession, payload []byte) {
	var m uproto.PublicChat
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		return
	}
	if len(m.Msg) > 512 || len(m.Data) > 16 {
		return
	}
	sess.mu.Lock()
	roleID := sess.roleID
	lineID := sess.lineID
	aid := append([]byte(nil), sess.accountID...)
	loginTime := sess.loginTime
	forbidUntil := sess.forbidChatUntil
	forbidInfo := sess.forbidChatInfo
	sess.mu.Unlock()

	if roleID <= 0 || m.Roleid != roleID {
		return
	}
	if !forbidUntil.IsZero() && time.Now().Before(forbidUntil) {
		_ = sess.SendProto(uproto.TypeAnnounceForbidInfo, &uproto.AnnounceForbidInfo{
			AccountID:  aid,
			UclientSid: sess.sid,
			Forbid:     forbidInfo,
		})
		return
	}
	m.UclientSid = sess.sid

	switch m.Channel {
	case 1, 10:
		if !loginTime.IsZero() && time.Since(loginTime) < 60*time.Second {
			_ = sess.SendProto(uproto.TypePublicChatRe, &uproto.PublicChatRe{
				Retcode: 90,
				Roleid:  roleID,
				Channel: m.Channel,
			})
			return
		}
		fallthrough
	default: // the line knows what each channel is for and who may use it
		if lineID != 0 {
			g.line.DispatchProto(lineID, uproto.TypePublicChat, &m)
		}
	}
}

func (g *GateServer) handleClientPrivateChat(sess *ClientSession, payload []byte) {
	var m uproto.PrivateChat
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		return
	}
	if len(m.Msg) > 512 || len(m.Data) > 16 {
		return
	}
	sess.mu.Lock()
	roleID := sess.roleID
	lineID := sess.lineID
	aid := append([]byte(nil), sess.accountID...)
	forbidUntil := sess.forbidChatUntil
	forbidInfo := sess.forbidChatInfo
	sess.mu.Unlock()

	if roleID <= 0 || m.SrcRoleid != roleID {
		return
	}
	if !forbidUntil.IsZero() && time.Now().Before(forbidUntil) {
		_ = sess.SendProto(uproto.TypeAnnounceForbidInfo, &uproto.AnnounceForbidInfo{
			AccountID:  aid,
			UclientSid: sess.sid,
			Forbid:     forbidInfo,
		})
		return
	}
	if lineID != 0 {
		g.line.DispatchProto(lineID, uproto.TypePrivateChat, &m)
	}
}

func (g *GateServer) handleGetLineShopOrderID(sess *ClientSession, payload []byte) {
	var m uproto.GetLineShopOrderID
	if err := m.Decode(gnet.NewReader(payload)); err != nil {
		return
	}
	if !g.ValidAccount(sess.sid, m.Accountid) || !g.ValidRole(sess.sid, m.Roleid) {
		return
	}
	sid := sess.sid
	g.ctrl.CallRPC(uproto.TypeLineShopOrderID, &m, defaultRPCTimeout, func(resBytes []byte, err error) {
		re := &uproto.GetLineShopOrderIDRe{
			Retcode:   -1,
			Accountid: m.Accountid,
			Roleid:    m.Roleid,
			GoodsID:   m.GoodsID,
		}
		if err == nil {
			var res uproto.LineShopOrderIDRes
			if decErr := res.Decode(gnet.NewReader(resBytes)); decErr == nil {
				re.Retcode = res.Retcode
				re.OrderID = res.OrderID
			}
		}
		if s := g.getSession(sid); s != nil {
			_ = s.SendProto(uproto.TypeGetLineShopOrderIDRe, re)
		}
	})
}

func (g *GateServer) handleGetRoleBindInfo(sess *ClientSession, payload []byte) {
	sess.mu.Lock()
	lineID := sess.lineID
	roleID := sess.roleID
	sess.mu.Unlock()
	if lineID != 0 && roleID > 0 {
		g.line.DispatchProtocol(lineID, uproto.TypeGetRoleBindInfo, payload)
	}
}

// --- Table-driven wire walker for forward_gen.go ---

type wireScanResult struct {
	roleID     int64
	hasRoleID  bool
	sid        uint64
	hasSID     bool
	sidOffset  int
	sidWidth   int
}

func walkWire(payload []byte, fields []wireField, roleField string) (wireScanResult, error) {
	r := gnet.NewReader(payload)
	var out wireScanResult
	if err := scanFields(r, fields, roleField, &out); err != nil {
		return out, err
	}
	return out, nil
}

func scanFields(r *gnet.Reader, fields []wireField, roleField string, out *wireScanResult) error {
	for _, f := range fields {
		off := r.Offset()
		switch f.kind {
		case wireU8:
			v := r.U8()
			if r.Err() != nil {
				return r.Err()
			}
			if roleField != "" && f.name == roleField {
				out.roleID = int64(v)
				out.hasRoleID = true
			}
		case wireU16:
			v := r.U16()
			if r.Err() != nil {
				return r.Err()
			}
			if roleField != "" && f.name == roleField {
				out.roleID = int64(v)
				out.hasRoleID = true
			}
		case wireU32:
			v := r.U32()
			if r.Err() != nil {
				return r.Err()
			}
			if roleField != "" && f.name == roleField {
				out.roleID = int64(int32(v))
				out.hasRoleID = true
			}
			if f.name == "uclient_sid" || f.name == "dst_uclient_sid" {
				out.sid = uint64(v)
				out.hasSID = true
				out.sidOffset = off
				out.sidWidth = 4
			}
		case wireU64:
			v := r.I64()
			if r.Err() != nil {
				return r.Err()
			}
			if roleField != "" && f.name == roleField {
				out.roleID = v
				out.hasRoleID = true
			}
			if f.name == "uclient_sid" || f.name == "dst_uclient_sid" {
				out.sid = uint64(v)
				out.hasSID = true
				out.sidOffset = off
				out.sidWidth = 8
			}
		case wireF32:
			_ = r.F32()
			if r.Err() != nil {
				return r.Err()
			}
		case wireF64:
			_ = r.F64()
			if r.Err() != nil {
				return r.Err()
			}
		case wireOctets:
			_ = r.Octets()
			if r.Err() != nil {
				return r.Err()
			}
		case wireVec:
			n := r.CompactUint()
			if r.Err() != nil {
				return r.Err()
			}
			for i := uint32(0); i < n; i++ {
				if err := scanFields(r, f.elem, "", out); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("unknown wireKind %d", f.kind)
		}
	}
	return r.Err()
}

func (g *GateServer) handleGenericC2S(sess *ClientSession, typeID uint32, payload []byte, rule c2sForwardRule) {
	if !rule.validRole && !rule.hasSID {
		_ = g.ctrl.SendFrame(typeID, payload)
		return
	}
	res, err := walkWire(payload, rule.wire, rule.roleField)
	if err != nil {
		log.Printf("gate[%d] c2s walkWire id=%d(%s) err=%v", g.cfg.ID, typeID, rule.name, err)
		return
	}
	if rule.validRole && (!res.hasRoleID || !g.ValidRole(sess.sid, res.roleID)) {
		return
	}
	if rule.hasSID && res.hasSID {
		patched := make([]byte, len(payload))
		copy(patched, payload)
		if res.sidWidth == 8 && res.sidOffset+8 <= len(patched) {
			binary.BigEndian.PutUint64(patched[res.sidOffset:res.sidOffset+8], uint64(sess.sid))
		} else if res.sidOffset+4 <= len(patched) {
			binary.BigEndian.PutUint32(patched[res.sidOffset:res.sidOffset+4], sess.sid)
		}
		_ = g.ctrl.SendFrame(typeID, patched)
		return
	}
	_ = g.ctrl.SendFrame(typeID, payload)
}

func (g *GateServer) handleGenericS2C(typeID uint32, payload []byte, rule s2cForwardRule) {
	res, err := walkWire(payload, rule.wire, rule.roleField)
	if err != nil {
		log.Printf("gate[%d] s2c walkWire id=%d(%s) err=%v", g.cfg.ID, typeID, rule.name, err)
		return
	}
	var targetSID uint32
	if rule.byRoleID {
		if !res.hasRoleID {
			return
		}
		g.mu.RLock()
		if rd, ok := g.roleMap[res.roleID]; ok {
			targetSID = rd.SID
		}
		g.mu.RUnlock()
		if targetSID == 0 {
			return
		}
	} else if res.hasSID {
		targetSID = uint32(res.sid)
	} else {
		return
	}

	if rule.validRole && (!res.hasRoleID || !g.ValidRole(targetSID, res.roleID)) {
		return
	}
	if rule.validSID && !g.ValidSid(targetSID) {
		return
	}
	g.SendToSession(targetSID, typeID, payload)
}

// --- Helpers matching C++ GateServer formatting ---

func unwrapInnerFrame(raw []byte) (typeID uint32, payload []byte, ok bool) {
	if len(raw) == 0 {
		return 0, nil, false
	}
	r := gnet.NewReader(raw)
	tid := r.CompactUint()
	data := r.Octets()
	if r.Err() != nil {
		return 0, nil, false
	}
	return tid, data, true
}

func formatMAC(raw []byte) []byte {
	if len(raw) == 6 {
		return []byte(fmt.Sprintf("%02x%02x%02x%02x%02x%02x",
			raw[0], raw[1], raw[2], raw[3], raw[4], raw[5]))
	}
	for _, b := range raw {
		if b < 0x20 || b > 0x7e {
			return nil
		}
	}
	return bytes.Clone(raw)
}

func sanitizeToken(raw []byte) []byte {
	if len(raw) == 0 {
		return nil
	}
	out := make([]byte, len(raw))
	for i, b := range raw {
		if b < 0x20 || b > 0x7e {
			return nil
		}
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
			out[i] = '_'
		} else {
			out[i] = b
		}
	}
	return out
}

// kickoutMessage is the ErrorInfo text KickoutAccount::Handle of the C++ gate
// sends for a cause (its switch; the client shows its own text for the code).
func kickoutMessage(cause int32) string {
	switch cause {
	case -1:
		return "general error."
	case 28:
		return "login failed."
	case 30:
		return "create role failed."
	case 33:
		return "Be kicked out."
	case 35:
		return "Get Role list failed."
	}
	return ""
}
