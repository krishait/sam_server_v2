package gogs

import (
	"encoding/binary"
	"log"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// redpacket.go: red packets (C2S player_send_redpacket 200,
// player_receive_redpacket 201), and the protocols of the player code in
// growthhost that go through ctrl: gift cards (use_gift_card 80), the code of
// a friend (bind_spread_code 84), partners (bind_partner 221), chat of the
// guild about a sacrifice (release_sacrifice_help_info 87).
//
// Red packets are paid in the database (net_v2 handler world.go): crystals, or
// props that stand for them. The line checks what PlayerImpl::SendRedPacket
// does and passes the answers on. World and guild packets differ by the type,
// the upper byte: 0x10 and 0x20.

const (
	redPacketWorld  = 0x10000000
	redPacketLeague = 0x20000000

	errRedPacketNoConf = 0x463
	errRedPacketLevel  = 0x462
	errRedPacketMin    = 0x44c
	errRedPacketMax    = 0x44d
	errRedPacketFew    = 0x44e
	errRedPacketMany   = 0x44f
	errRedPacketCash   = 0x455
	errRedPacketType   = 0x457
	errRedPacketBusy   = 0xa

	s2cSendRedPacketRe    = 337
	s2cReceiveRedPacketRe = 338

	growCtrlProto = 10 // growPacket.to: {u32 type, a protocol} for ctrl
	growCtrlIn    = 14 // runCall: a protocol of ctrl for the player code
)

// redPacketConf is REDPACKET_CONFIG.
type redPacketConf struct {
	once                 sync.Once
	ok                   bool
	level                int32
	minNum, maxNum       int32
	minAmount, maxAmount int32
	prop, value          [2]int32 // world, guild: the prop and how many crystals it stands for
}

func (s *Server) redPacketConfig() *redPacketConf {
	c := &s.redPacket
	c.once.Do(func() {
		el := s.elements()
		if el == nil {
			return
		}
		_ = el.Each(el.Schema.DataType("REDPACKET_CONFIG"), func(r *gamedata.Record) bool {
			c.level = int32(recInt(r, "min_player_level"))
			c.minNum, c.maxNum = int32(recInt(r, "min_split_num")), int32(recInt(r, "max_split_num"))
			c.minAmount, c.maxAmount = int32(recInt(r, "min_total_amount")), int32(recInt(r, "max_total_amount"))
			if len(r.Raw) >= 0x40 { // two pairs of the same names
				at := func(off int) int32 { return int32(binary.LittleEndian.Uint32(r.Raw[off:])) }
				c.prop, c.value = [2]int32{at(0x20), at(0x38)}, [2]int32{at(0x24), at(0x3c)}
			}
			c.ok = true
			return false
		})
	})
	return c
}

func (s *Server) handleRedPacketCmd(p *Player, name string, data []byte) bool {
	switch name {
	case "player_send_redpacket":
		if len(data) < 12 {
			s.invError(p)
			return true
		}
		typ, amount := uint32(data[2])<<24, int32(le32(data, 3))
		if code := s.sendRedPacket(p, typ, amount, int32(le32(data, 7)), data[11] != 0); code != 0 {
			s.count("redpacket.refused")
			s.redPacketSent(p, code, 0, typ, amount)
		}
	case "player_receive_redpacket":
		if len(data) < 6 {
			s.invError(p)
			return true
		}
		id := le32(data, 2)
		if !s.syncStart(p, "a red packet", nil, func(v uproto.VitalRoleData) error {
			return s.ctrl.send(uproto.TypePlayerReceiveRedPacket, &uproto.PlayerReceiveRedPacket{ReceiverId: p.RoleID, PacketId: id, Vdata: v})
		}) {
			s.invSend(p, newPkt(s2cReceiveRedPacketRe).i32(errRedPacketBusy).u32(0).i32(0).i32(0))
		}
	default:
		return false
	}
	return true
}

func (s *Server) redPacketSent(p *Player, code int32, id, typ uint32, amount int32) {
	s.invSend(p, newPkt(s2cSendRedPacketRe).i32(code).u32(id).u32(typ).i32(amount))
}

// sendRedPacket is PlayerImpl::SendRedPacket; not 0: the error.
func (s *Server) sendRedPacket(p *Player, typ uint32, amount, num int32, props bool) int32 {
	c := s.redPacketConfig()
	level := int32(s.world.snap(p).Level)
	switch {
	case !c.ok:
		return errRedPacketNoConf
	case amount < c.minAmount:
		return errRedPacketMin
	case amount > c.maxAmount:
		return errRedPacketMax
	case num < c.minNum:
		return errRedPacketFew
	case num > c.maxNum:
		return errRedPacketMany
	case level < c.level:
		return errRedPacketLevel
	case typ != redPacketWorld && typ != redPacketLeague:
		return errRedPacketType
	}
	kind := 0
	if typ == redPacketLeague {
		kind = 1
	}
	need := amount
	b := s.bagOf(p)
	b.mu.Lock()
	cash := b.cash
	if props && c.value[kind] > 0 {
		_, _, _, have := b.findItem(c.prop[kind])
		need = int32(max(0, int64(amount)-have*int64(c.value[kind])))
	}
	b.mu.Unlock()
	if cash < need {
		return errRedPacketCash
	}
	// the props go with the answer of the database
	if !s.syncStart(p, "a red packet", &syncHold{cash: true}, func(v uproto.VitalRoleData) error {
		return s.ctrl.send(uproto.TypePlayerSendRedPacket, &uproto.PlayerSendRedPacket{SenderId: p.RoleID, Vdata: v,
			PacketContent: uproto.RedPacketContent{Type: typ, TotalAmount: amount, TotalNum: num, UseProp: props, SendTime: int32(time.Now().Unix())}})
	}) {
		return errRedPacketBusy
	}
	return 0
}

// growProtos: what the player code may send to ctrl.
var growProtos = map[uint32]string{
	uproto.TypeUseGiftCard: "gift card", uproto.TypeBindSpreadCode: "code of a friend", uproto.TypePlayerBindPartner: "partner",
	uproto.TypePlayerBindPartnerRe: "partner refused", uproto.TypeLeagueChat: "guild chat", uproto.TypeGGetCampInfo: "what the camps have",
	uproto.TypeSystemSendMail: "system mail", uproto.TypeChatBroadCast: "a message for everybody",
}

func (s *Server) growToCtrlProto(b []byte) {
	if len(b) < 4 {
		return
	}
	typ := le32(b, 0)
	if typ == uproto.TypeSyncArenaData {
		return // arena.go sends it when the role was taken over
	}
	what, ok := growProtos[typ]
	if !ok {
		log.Printf("gogs: protocol %d of growthhost is not sent", typ)
		return
	}
	if typ == uproto.TypeSystemSendMail && s.mail.out != nil {
		var m uproto.SystemSendMail
		if m.Decode(gnet.NewReader(b[4:])) == nil {
			_ = s.mail.out(&m)
			s.count("growth.ctrl_out")
		}
		return
	}
	if s.ctrl == nil {
		log.Printf("gogs: %s not sent: no ctrl", what)
		return
	}
	if err := s.ctrl.sendFrame(typ, b[4:]); err != nil {
		log.Printf("gogs: %s not sent: %v", what, err)
		return
	}
	s.count("growth.ctrl_out")
}

// onRedPacketCtrl takes the answers of ctrl.
func (s *Server) onRedPacketCtrl(typ uint32, payload []byte) bool {
	r := gnet.NewReader(payload)
	var role int64
	switch typ {
	case uproto.TypePlayerSendRedPacketRe:
		var m uproto.PlayerSendRedPacketRe
		if m.Decode(r) == nil {
			if p := s.world.Get(m.SenderId); p != nil {
				s.redPacketSent(p, m.Retcode, m.PacketId, m.PacketType, m.SendAmount)
				s.count("redpacket.sent")
			}
		}
		return true
	case uproto.TypePlayerReceiveRedPacketRe:
		var m uproto.PlayerReceiveRedPacketRe
		if m.Decode(r) == nil {
			if p := s.world.Get(m.ReceiverId); p != nil {
				s.invSend(p, newPkt(s2cReceiveRedPacketRe).i32(m.Retcode).u32(m.PacketId).i32(m.ReceivedAmount).i32(m.PacketStatus))
				s.count("redpacket.received")
			}
		}
		return true
	case uproto.TypeUseGiftCardRe:
		var m uproto.UseGiftCardRe
		if m.Decode(r) != nil {
			return true
		}
		role = m.Roleid
	case uproto.TypeBindSpreadCodeRe:
		var m uproto.BindSpreadCodeRe
		if m.Decode(r) != nil {
			return true
		}
		role = m.Roleid
	default:
		return false
	}
	if p := s.world.Get(role); p != nil { // the handler of gs runs in growthhost
		go s.growCtrlMsg(p, typ, payload)
	}
	return true
}

// growCtrlMsg runs the handler of gs for a message of ctrl to the player.
func (s *Server) growCtrlMsg(p *Player, typ uint32, payload []byte) {
	s.count("growth.ctrl_in")
	s.growCall(p, "an answer of ctrl", growStep{kind: 1, data: append((&skillW{}).u8(growCtrlIn).i32(int32(typ)).b, payload...)})
}
