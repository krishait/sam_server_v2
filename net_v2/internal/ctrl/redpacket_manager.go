package ctrl

import (
	"bytes"
	"encoding/binary"
	"log"
	"math/rand/v2"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

const (
	redPacketTypeWorld  uint32 = 0x10000000 // also the upper 4 bits of an id
	redPacketTypeLeague uint32 = 0x20000000

	redPacketChannelWorld  uint8 = 1
	redPacketChannelLeague uint8 = 4

	redPacketTTLSec int64 = 24 * 3600
)

// redPacketConf is REDPACKET_CONFIG as far as ctrl looks at it (gs checks the
// level of the player, the amount and the number).
type redPacketConf struct {
	hours                       int32 // exist_limit
	prop, propValue             int32 // world: one prop for so many crystals
	leagueProp, leaguePropValue int32
	leagueLevel, leagueOnline   int32
	sendDays, recvDays          int32 // days in the guild
	refundMail                  int64
}

func (m *RedPacketManager) config() *redPacketConf {
	m.confOnce.Do(func() {
		el, err := m.srv.elements()
		if err != nil {
			return
		}
		eachRecord(el, "REDPACKET_CONFIG", func(r *gamedata.Record) {
			c := &m.conf
			c.hours = recInt(r, "exist_limit")
			c.leagueLevel, c.leagueOnline = recInt(r, "min_league_level"), recInt(r, "league_member_online")
			c.sendDays, c.recvDays = recInt(r, "send_min_join_days"), recInt(r, "receive_min_join_days")
			c.refundMail = int64(recInt(r, "mail_sender"))
			raw := r.Raw // two pairs prop_id, prop_value of the same names
			at := func(off int) int32 { return int32(binary.LittleEndian.Uint32(raw[off:])) }
			if len(raw) >= 0x40 {
				c.prop, c.propValue, c.leagueProp, c.leaguePropValue = at(0x20), at(0x24), at(0x38), at(0x3c)
			}
		})
	})
	return &m.conf
}

func daysSince(sec, now int64) int32 {
	day := func(s int64) int64 {
		y, m, d := time.Unix(s, 0).Date()
		return time.Date(y, m, d, 12, 0, 0, 0, time.UTC).Unix() / 86400
	}
	return int32(day(now) - day(sec))
}

// joinedLongEnough: the days count only once the server is open that long.
func (m *RedPacketManager) joinedLongEnough(li *uproto.LeagueInfo, member int, days int32) bool {
	open, ok := m.srv.serverOpenTime()
	if days == 0 || !ok || member < 0 || member >= len(li.Members) || daysSince(open, m.nowFunc()) <= days {
		return true
	}
	return daysSince(li.Members[member].LeagueJoinTime, m.nowFunc()) >= days
}

// checkSend is WorldRedPacketOp / LeagueRedPacketOp::CheckCanSend: 0 or an
// error; the prop that may pay goes into the content.
func (m *RedPacketManager) checkSend(c *uproto.RedPacketContent, sender *uproto.RedPacketSenderInfo) int32 {
	conf := m.config()
	switch c.Type {
	case redPacketTypeWorld:
		if c.UseProp && conf.prop != 0 {
			c.PropId, c.PropValue = conf.prop, conf.propValue
		}
	case redPacketTypeLeague:
		li, member, ok := m.srv.resolveRoleLeague(sender.Roleid)
		if !ok {
			return uproto.ErrRedPacketNoLeague
		}
		if int32(li.Level) < conf.leagueLevel {
			return uproto.ErrRedPacketLeagueLevel
		}
		if !m.joinedLongEnough(&li, member, conf.sendDays) {
			return uproto.ErrRedPacketSendJoinDays
		}
		var online int32
		for i := range li.Members {
			if _, on := m.srv.roles.GetOnline(li.Members[i].Roleid); on {
				online++
			}
		}
		if online < conf.leagueOnline {
			return uproto.ErrRedPacketLeagueOnline
		}
		if c.UseProp && conf.leagueProp != 0 {
			c.PropId, c.PropValue = conf.leagueProp, conf.leaguePropValue
		}
	default:
		return uproto.ErrRedPacketType
	}
	return 0
}

// RedPacketManager manages world and league red packets (`3001..3014`).
type RedPacketManager struct {
	srv *Server

	mu      sync.RWMutex
	packets map[uint32]*uproto.RedPacketInfo
	loaded  bool
	nowFunc func() int64

	confOnce sync.Once
	conf     redPacketConf
}

func newRedPacketManager(srv *Server) *RedPacketManager {
	return &RedPacketManager{
		srv:     srv,
		packets: make(map[uint32]*uproto.RedPacketInfo),
		nowFunc: func() int64 { return time.Now().Unix() },
	}
}

func cloneRedPacketInfo(src *uproto.RedPacketInfo) uproto.RedPacketInfo {
	cp := *src
	cp.Sender.Name = bytes.Clone(src.Sender.Name)
	cp.LuckiestReceiver.Name = bytes.Clone(src.LuckiestReceiver.Name)
	if len(src.ReceiverList) > 0 {
		cp.ReceiverList = make([]uproto.RedPacketReceiverInfo, len(src.ReceiverList))
		for i := range src.ReceiverList {
			cp.ReceiverList[i] = src.ReceiverList[i]
			cp.ReceiverList[i].Name = bytes.Clone(src.ReceiverList[i].Name)
		}
	}
	if len(src.ReceiverSet) > 0 {
		cp.ReceiverSet = append([]int64(nil), src.ReceiverSet...)
	}
	return cp
}

// Count returns the number of active cached red packets.
func (m *RedPacketManager) Count() int {
	m.mu.RLock()
	n := len(m.packets)
	m.mu.RUnlock()
	return n
}

// LoadFromDB loads all active red packets from gamedb on DB connect.
func (m *RedPacketManager) LoadFromDB() {
	if m.srv.db == nil || !m.srv.db.Connected() {
		return
	}
	loaded := make(map[uint32]*uproto.RedPacketInfo)
	var nextID uint32
	for {
		resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBLoadRedPacket, &uproto.DBLoadRedPacketReq{
			NextId: nextID,
		}, 10*time.Second)
		if err != nil {
			log.Printf("ctrl[redpacket] DBLoadRedPacket(next=%d) error: %v", nextID, err)
			return
		}
		var res uproto.DBLoadRedPacketRes
		if err := decodeProto(resBytes, &res); err != nil {
			log.Printf("ctrl[redpacket] DBLoadRedPacket decode error: %v", err)
			return
		}
		for i := range res.PacketList {
			if res.PacketList[i].Expire == 0 {
				cp := cloneRedPacketInfo(&res.PacketList[i])
				loaded[cp.Id] = &cp
			}
		}
		if res.NextId == 0 || res.NextId <= nextID {
			break
		}
		nextID = res.NextId
	}

	m.mu.Lock()
	for id, rp := range loaded {
		m.packets[id] = rp
	}
	m.loaded = true
	m.mu.Unlock()
	log.Printf("ctrl[redpacket] loaded %d active red packets from DB", len(loaded))
}

func (m *RedPacketManager) sendVDataEndSync(p *PeerConn, roleID int64, retcode int32, vdata uproto.VitalRoleData) {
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
	if online, ok := m.srv.roles.GetOnline(roleID); ok && online.LineID > 0 {
		_ = m.srv.lines.SendProtoToLine(online.LineID, uproto.TypeVDataEndSync, msg)
	}
}

func wrapInnerFrame(typeID uint32, msg gnetEncoder) []byte {
	bw := gnet.NewWriter(64)
	msg.Encode(bw)
	body := bw.Bytes()
	iw := gnet.NewWriter(len(body) + 10)
	iw.CompactUint(typeID)
	iw.Octets(body)
	return iw.Bytes()
}

func (m *RedPacketManager) senderInfoForRole(roleID int64) uproto.RedPacketSenderInfo {
	info := uproto.RedPacketSenderInfo{Roleid: roleID}
	if online, ok := m.srv.roles.GetOnline(roleID); ok {
		info.Name = bytes.Clone(online.Name)
		info.Prof = online.Prof
		info.Gender = online.Gender
	}
	if c := m.srv.ensureCachedRole(roleID); c != nil {
		if len(info.Name) == 0 {
			info.Name = bytes.Clone(c.Info.Name)
		}
		if info.Prof == 0 {
			info.Prof = c.Info.Prof
		}
		if info.Gender == 0 {
			info.Gender = c.Info.Gender
		}
		info.Leagueid = c.Info.LeagueId
	}
	if info.Leagueid == 0 && m.srv.leagues != nil {
		if li, _, ok := m.srv.resolveRoleLeague(roleID); ok {
			info.Leagueid = li.LeagueId
		}
	}
	return info
}

func (m *RedPacketManager) broadcastRefresh(rp *uproto.RedPacketInfo) {
	brief := uproto.RedPacketBriefEntry{
		ID:          rp.Id,
		SenderID:    rp.Sender.Roleid,
		SenderName:  bytes.Clone(rp.Sender.Name),
		TotalAmount: rp.TotalAmount,
	}
	if rp.Type == redPacketTypeLeague {
		inner := wrapInnerFrame(uproto.TypeRefreshRedPacket, &uproto.RefreshRedPacket{
			Channel:     redPacketChannelLeague,
			PacketBrief: brief,
		})
		if m.srv.leagues == nil || rp.Sender.Leagueid == 0 {
			return
		}
		li, ok := m.srv.leagues.Get(rp.Sender.Leagueid)
		if !ok {
			return
		}
		byGate := make(map[uint32][]uproto.Player)
		for i := range li.Members {
			if online, okO := m.srv.roles.GetOnline(li.Members[i].Roleid); okO && online.GateSID != 0 {
				byGate[online.GateSID] = append(byGate[online.GateSID], uproto.Player{
					Roleid:     online.RoleID,
					UclientSid: online.UclientSid,
				})
			}
		}
		for gateSID, players := range byGate {
			_ = m.srv.gates.SendProtoToGate(gateSID, uproto.TypeMultiSendProtocol, &uproto.MultiSendProtocol{
				Playerlist: players,
				Proto:      inner,
			})
		}
		return
	}

	inner := wrapInnerFrame(uproto.TypeRefreshRedPacket, &uproto.RefreshRedPacket{
		Channel:     redPacketChannelWorld,
		PacketBrief: brief,
	})
	m.srv.gates.BroadcastProto(uproto.TypeBroadcastProtocol, &uproto.BroadcastProtocol{
		Proto: inner,
	})
}

// HandlePlayerSendRedPacket handles GS->Ctrl PlayerSendRedPacket (3001). Run in a goroutine.
func (m *RedPacketManager) HandlePlayerSendRedPacket(linePeer *PeerConn, body []byte) {
	var msg uproto.PlayerSendRedPacket
	if err := decodeProto(body, &msg); err != nil {
		return
	}

	replyErr := func(rc int32, vd uproto.VitalRoleData) {
		m.sendVDataEndSync(linePeer, msg.SenderId, rc, vd)
		_ = linePeer.SendProto(uproto.TypePlayerSendRedPacketRe, &uproto.PlayerSendRedPacketRe{
			Retcode:    rc,
			PacketType: msg.PacketContent.Type,
			SenderId:   msg.SenderId,
		})
	}

	if msg.PacketContent.TotalNum <= 0 || msg.PacketContent.TotalAmount < msg.PacketContent.TotalNum {
		replyErr(uproto.ErrGeneral, msg.Vdata)
		return
	}

	sender := m.senderInfoForRole(msg.SenderId)
	if rc := m.checkSend(&msg.PacketContent, &sender); rc != 0 {
		replyErr(rc, msg.Vdata)
		return
	}
	if m.srv.db == nil || !m.srv.db.Connected() {
		replyErr(uproto.ErrCommunication, msg.Vdata)
		return
	}

	content := msg.PacketContent
	if content.SendTime == 0 {
		content.SendTime = int32(m.nowFunc())
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBSendRedPacket, &uproto.DBSendRedPacketReq{
		IsRetry:       0,
		Sender:        sender,
		PacketContent: content,
		Vdata:         msg.Vdata,
	}, 10*time.Second)
	if err != nil {
		replyErr(uproto.ErrCommunication, msg.Vdata)
		return
	}
	var res uproto.DBSendRedPacketRes
	if err := decodeProto(resBytes, &res); err != nil {
		replyErr(uproto.ErrDBDecode, msg.Vdata)
		return
	}

	m.sendVDataEndSync(linePeer, msg.SenderId, res.Retcode, res.Vdata)
	_ = linePeer.SendProto(uproto.TypePlayerSendRedPacketRe, &uproto.PlayerSendRedPacketRe{
		Retcode:    res.Retcode,
		PacketId:   res.Redpacket.Id,
		PacketType: res.Redpacket.Type,
		SenderId:   msg.SenderId,
		SendAmount: res.Redpacket.TotalAmount,
	})
	if res.Retcode == uproto.ErrSuccess && res.Redpacket.Id != 0 {
		cp := cloneRedPacketInfo(&res.Redpacket)
		m.mu.Lock()
		m.packets[cp.Id] = &cp
		m.mu.Unlock()
		m.broadcastRefresh(&cp)
	}
}

func distributeRedPacketAmount(remainAmt, remainNum int32) int32 {
	if remainNum <= 1 {
		return remainAmt
	}
	maxAmt := remainAmt - (remainNum - 1)
	twiceAvg := (remainAmt / remainNum) * 2
	if twiceAvg < maxAmt {
		maxAmt = twiceAvg
	}
	if maxAmt <= 1 {
		return 1
	}
	return 1 + rand.Int32N(maxAmt)
}

// HandlePlayerReceiveRedPacket handles GS->Ctrl PlayerReceiveRedPacket (3004). Run in a goroutine.
func (m *RedPacketManager) HandlePlayerReceiveRedPacket(linePeer *PeerConn, body []byte) {
	var msg uproto.PlayerReceiveRedPacket
	if err := decodeProto(body, &msg); err != nil {
		return
	}

	replyErr := func(rc int32, status int32) {
		m.sendVDataEndSync(linePeer, msg.ReceiverId, rc, msg.Vdata)
		_ = linePeer.SendProto(uproto.TypePlayerReceiveRedPacketRe, &uproto.PlayerReceiveRedPacketRe{
			Retcode:      rc,
			ReceiverId:   msg.ReceiverId,
			PacketId:     msg.PacketId,
			PacketStatus: status,
		})
	}

	m.mu.RLock()
	rp, ok := m.packets[msg.PacketId]
	var guild int64
	if ok && rp.Type == redPacketTypeLeague {
		guild = rp.Sender.Leagueid
	}
	m.mu.RUnlock()
	if guild != 0 {
		li, member, in := m.srv.resolveRoleLeague(msg.ReceiverId)
		if !in || li.LeagueId != guild {
			replyErr(uproto.ErrRedPacketOtherLeague, 0)
			return
		}
		if !m.joinedLongEnough(&li, member, m.config().recvDays) {
			replyErr(uproto.ErrRedPacketRecvJoinDays, 0)
			return
		}
	}

	var preAmount int32
	m.mu.RLock()
	rp, ok = m.packets[msg.PacketId]
	if ok {
		if rp.Expire != 0 {
			m.mu.RUnlock()
			replyErr(uproto.ErrRedPacketNotFound, 2)
			return
		}
		for _, rid := range rp.ReceiverSet {
			if rid == msg.ReceiverId {
				m.mu.RUnlock()
				replyErr(uproto.ErrRedPacketAlreadyReceived, 1)
				return
			}
		}
		if rp.RemainNum <= 0 || rp.RemainAmount <= 0 {
			m.mu.RUnlock()
			replyErr(uproto.ErrRedPacketEmpty, 2)
			return
		}
		preAmount = distributeRedPacketAmount(rp.RemainAmount, rp.RemainNum)
	}
	m.mu.RUnlock()
	if !ok {
		replyErr(uproto.ErrRedPacketNotFound, 2)
		return
	}

	if m.srv.db == nil || !m.srv.db.Connected() {
		replyErr(uproto.ErrCommunication, 0)
		return
	}

	var recvName []byte
	if online, on := m.srv.roles.GetOnline(msg.ReceiverId); on {
		recvName = bytes.Clone(online.Name)
	} else if c := m.srv.ensureCachedRole(msg.ReceiverId); c != nil {
		recvName = bytes.Clone(c.Info.Name)
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBReceiveRedPacket, &uproto.DBReceiveRedPacketReq{
		IsRetry:  0,
		PacketId: msg.PacketId,
		Receiver: uproto.RedPacketReceiverInfo{
			Roleid: msg.ReceiverId,
			Name:   recvName,
			Amount: preAmount,
		},
		Vdata: msg.Vdata,
	}, 10*time.Second)
	if err != nil {
		replyErr(uproto.ErrCommunication, 0)
		return
	}
	var res uproto.DBReceiveRedPacketRes
	if err := decodeProto(resBytes, &res); err != nil {
		replyErr(uproto.ErrDBDecode, 0)
		return
	}

	m.sendVDataEndSync(linePeer, msg.ReceiverId, res.Retcode, res.Vdata)

	var status int32
	if res.Redpacket.Id != 0 {
		cp := cloneRedPacketInfo(&res.Redpacket)
		m.mu.Lock()
		m.packets[cp.Id] = &cp
		m.mu.Unlock()
		if res.Retcode == uproto.ErrRedPacketAlreadyReceived {
			status = 1
		} else if cp.RemainNum <= 0 || cp.RemainAmount <= 0 {
			status = 2
		}
	} else if res.Retcode != uproto.ErrSuccess {
		status = 2
	}

	_ = linePeer.SendProto(uproto.TypePlayerReceiveRedPacketRe, &uproto.PlayerReceiveRedPacketRe{
		Retcode:        res.Retcode,
		ReceiverId:     msg.ReceiverId,
		PacketId:       msg.PacketId,
		ReceivedAmount: res.Receiver.Amount,
		PacketStatus:   status,
	})
}

// HandleQueryRedPacketBrief handles Gate->Ctrl QueryRedPacketBrief (3007).
func (m *RedPacketManager) HandleQueryRedPacketBrief(gatePeer *PeerConn, body []byte) {
	var msg uproto.QueryRedPacketBrief
	if err := decodeProto(body, &msg); err != nil {
		return
	}

	var leagueID int64
	if c := m.srv.ensureCachedRole(msg.Roleid); c != nil {
		leagueID = c.Info.LeagueId
	}
	if leagueID == 0 && m.srv.leagues != nil {
		if li, _, ok := m.srv.resolveRoleLeague(msg.Roleid); ok {
			leagueID = li.LeagueId
		}
	}

	m.mu.RLock()
	var list []uproto.RedPacketBriefEntry
	for _, rp := range m.packets {
		if rp.Expire != 0 || rp.RemainNum <= 0 || rp.RemainAmount <= 0 {
			continue
		}
		received := false
		for _, rid := range rp.ReceiverSet {
			if rid == msg.Roleid {
				received = true
				break
			}
		}
		if received {
			continue
		}
		switch kind := uint32(msg.PacketType) << 24; {
		case kind == redPacketTypeWorld || msg.PacketType == redPacketChannelWorld:
			if rp.Type != redPacketTypeWorld {
				continue
			}
		case kind == redPacketTypeLeague || msg.PacketType == redPacketChannelLeague:
			if rp.Type != redPacketTypeLeague || leagueID == 0 || rp.Sender.Leagueid != leagueID {
				continue
			}
		case kind == 0:
			if rp.Type == redPacketTypeLeague && (leagueID == 0 || rp.Sender.Leagueid != leagueID) {
				continue
			}
		default:
			continue
		}
		list = append(list, uproto.RedPacketBriefEntry{
			ID:          rp.Id,
			SenderID:    rp.Sender.Roleid,
			SenderName:  bytes.Clone(rp.Sender.Name),
			TotalAmount: rp.TotalAmount,
		})
	}
	m.mu.RUnlock()

	_ = gatePeer.SendProto(uproto.TypeQueryRedPacketBriefRe, &uproto.QueryRedPacketBriefRe{
		Roleid:        msg.Roleid,
		RedpacketList: list,
	})
}

// HandleQueryRedPacketDetail handles Gate->Ctrl QueryRedPacketDetail (3009).
func (m *RedPacketManager) HandleQueryRedPacketDetail(gatePeer *PeerConn, body []byte) {
	var msg uproto.QueryRedPacketDetail
	if err := decodeProto(body, &msg); err != nil {
		return
	}

	detail := uproto.RedPacketDetail{Id: msg.PacketId}
	m.mu.RLock()
	if rp, ok := m.packets[msg.PacketId]; ok {
		receivedNum := rp.TotalNum - rp.RemainNum
		if receivedNum < 0 {
			receivedNum = 0
		}
		detail = uproto.RedPacketDetail{
			Id:               rp.Id,
			Sender:           rp.Sender,
			TotalNum:         rp.TotalNum,
			ReceivedNum:      receivedNum,
			LuckiestReceiver: rp.LuckiestReceiver,
			ReceiverList:     append([]uproto.RedPacketReceiverInfo(nil), rp.ReceiverList...),
		}
		detail.Sender.Name = bytes.Clone(rp.Sender.Name)
		detail.LuckiestReceiver.Name = bytes.Clone(rp.LuckiestReceiver.Name)
		for i := range detail.ReceiverList {
			detail.ReceiverList[i].Name = bytes.Clone(detail.ReceiverList[i].Name)
		}
	}
	m.mu.RUnlock()

	_ = gatePeer.SendProto(uproto.TypeQueryRedPacketDetailRe, &uproto.QueryRedPacketDetailRe{
		Roleid:       msg.Roleid,
		PacketDetail: detail,
	})
}

// CleanupExpired marks red packets past 24h TTL as expired in memory and DB.
func (m *RedPacketManager) CleanupExpired(now time.Time) {
	if m.srv.db == nil || !m.srv.db.Connected() {
		return
	}
	nowUnix, ttl := now.Unix(), redPacketTTLSec
	if h := m.config().hours; h > 0 {
		ttl = int64(h) * 3600
	}
	var expired []uint32
	var refund []uproto.RedPacketInfo

	m.mu.Lock()
	for id, rp := range m.packets {
		if rp.Expire != 0 || (rp.SendTime > 0 && nowUnix-int64(rp.SendTime) >= ttl) {
			if rp.Expire == 0 && rp.RemainCash > 0 {
				refund = append(refund, *rp)
			}
			rp.Expire = 1
			delete(m.packets, id)
			expired = append(expired, id)
		}
	}
	m.mu.Unlock()

	for _, id := range expired {
		_ = m.srv.db.SendProto(uproto.TypeDBRedPacketExpire, &uproto.DBRedPacketExpire{Id: id})
	}
	for i := range refund { // SendRefundTask: what nobody took goes back as bound crystals
		m.refund(&refund[i], now)
	}
	m.srv.queueRedPacketDelete(expired) // background_ext.go: DBDeleteRedPacket a minute later
}

func (m *RedPacketManager) refund(rp *uproto.RedPacketInfo, now time.Time) {
	mail := uproto.SystemSendMail{}
	mail.Mail.Header = uproto.MailHeader{Sender: m.config().refundMail, SenderType: 3, Receiver: rp.Sender.Roleid, SendTime: int32(now.Unix())}
	mail.Mail.AttachBindCash = int64(rp.RemainCash)
	log.Printf("ctrl[redpacket] %d of role %d is over: %d crystals go back", rp.Id, rp.Sender.Roleid, rp.RemainCash)
	m.srv.postOffice.HandleSystemSendMail(encodeMsgLocal(&mail))
}
