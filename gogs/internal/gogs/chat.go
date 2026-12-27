package gogs

import (
	"bytes"
	"encoding/binary"
	"log"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// chat.go: what the players write. The gate gives every PublicChat and
// PrivateChat to the line of the player (PublicChat::Handle, PrivateChat::Handle
// of gs); the line checks it and
//   - sends the team (2), the guild (4), the broadcast (6) and a private message
//     on to ctrl, which knows who gets them;
//   - turns the world (1) and all servers (10) into ChatBroadCast for ctrl
//     (PlayerImpl::SendWorldChat: from level 20, once in 45 - level seconds, at
//     least 5; all servers: SPECIAL_ID_CONFIG cross_chat_cost_cash crystals);
//   - gives what is said on the spot (8), to the own side of a battle (3) and to
//     the whole chaos war (9) to the gates itself (SendNormalChat of the player
//     classes).
//
// The data of a message is {i16 what, 1: {u8 bag, i16 slot} an item to show,
// 2: {i32} the look of the text}; the others get the item itself instead of its
// slot (PlayerImpl::TransformChatData). The sender's name comes from ctrl.

const (
	chatBattle   = 3
	chatLeague   = 4
	chatCast     = 6
	chatLocal    = 8
	chatChaosWar = 9
	chatCross    = 10
	chatVIP      = 14

	chatWorldLevel = 20 // from this level

	cdWorldChat = 2 // cooldown ids
	cdVIPChat   = 4
	cdCrossChat = 22

	errChatCool      = 10
	errChatCash      = 29
	errWorldChatLow  = 121
	errWorldChatCool = 122
	errCrossChatCool = 251

	chatMaxMsg  = 512
	chatMaxData = 1024

	cashCrossChat = 48 // change_reason
)

// onChatFrame takes the chat protocols of a gate; false: another protocol.
func (s *Server) onChatFrame(typ uint32, payload []byte) bool {
	switch typ {
	case uproto.TypePublicChat:
		var m uproto.PublicChat
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.publicChat(&m)
		}
	case uproto.TypePrivateChat:
		var m uproto.PrivateChat
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.privateChat(&m)
		}
	default:
		return false
	}
	return true
}

func (s *Server) privateChat(m *uproto.PrivateChat) {
	p := s.world.Get(m.SrcRoleid)
	if p == nil || s.ctrl == nil || len(m.Msg) > chatMaxMsg {
		return
	}
	m.SrcVip, m.Data = s.chatVip(p), s.chatData(p, m.Data)
	if err := s.ctrl.send(uproto.TypePrivateChat, m); err != nil {
		log.Printf("gogs: private message of role %d: %v", p.RoleID, err)
		return
	}
	s.count("chat.private")
}

func (s *Server) publicChat(m *uproto.PublicChat) {
	p := s.world.Get(m.Roleid)
	if p == nil || m.UclientSid != p.UclientSid || len(m.Msg) > chatMaxMsg {
		return
	}
	m.SrcVip, m.Data = s.chatVip(p), s.chatData(p, m.Data)
	switch m.Channel {
	case chatChannelTeam, chatLeague, chatCast:
		if s.ctrl == nil {
			return
		}
		if err := s.ctrl.send(uproto.TypePublicChat, m); err != nil {
			log.Printf("gogs: chat %d of role %d: %v", m.Channel, p.RoleID, err)
			return
		}
	case chatWorld, chatCross:
		if !s.worldChat(p, m) {
			return
		}
	case chatVIP:
		if !s.chatCool(p, cdVIPChat, 1000, errChatCool) || !s.chatCast(m) {
			return
		}
	case chatBattle, chatLocal, chatChaosWar:
		s.normalChat(p, m)
	default:
		s.count("chat.unknown")
		return
	}
	s.count("chat.public")
}

func (s *Server) chatVip(p *Player) uint8 {
	lv, _ := s.vipOf(p)
	return uint8(min(max(lv, 0), 255))
}

// chatCool starts a cooldown, or says that it has not ended.
func (s *Server) chatCool(p *Player, id, ms, code int32) bool {
	if s.chatCooling(p, id, code) {
		return false
	}
	if s.combat != nil {
		s.combat.recordCooldown(p.RoleID, id, ms, time.Now())
	}
	s.sendCmd(p, "set_cooldown", map[string]any{"idx": int16(id), "cdTime": ms})
	return true
}

func (s *Server) chatCooling(p *Player, id, code int32) bool {
	if !s.combatCooldowns(p)[id].at.After(time.Now()) {
		return false
	}
	s.count("chat.cooling")
	s.errMsg(p, code)
	return true
}

// worldChat is PlayerImpl::SendWorldChat.
func (s *Server) worldChat(p *Player, m *uproto.PublicChat) bool {
	level := int32(s.world.snap(p).Level)
	if level < chatWorldLevel {
		s.errMsg(p, errWorldChatLow)
		return false
	}
	ms := max(45-level, 5) * 1000
	if m.Channel == chatCross {
		// gs starts both cooldowns before it looks at the crystals; here a player
		// without them can still write to the world.
		if s.chatCooling(p, cdCrossChat, errCrossChatCool) || s.chatCooling(p, cdWorldChat, errWorldChatCool) {
			return false
		}
		if cost := s.crossChatCost(); cost > 0 && !s.useCash(p, cost, cashReason{typ: cashCrossChat, id: p.RoleID}) {
			s.errMsg(p, errChatCash)
			return false
		}
		s.chatCool(p, cdCrossChat, ms, errCrossChatCool)
	}
	return s.chatCool(p, cdWorldChat, ms, errWorldChatCool) && s.chatCast(m)
}

type chatConf struct {
	once  sync.Once
	cross int32 // SPECIAL_ID_CONFIG cross_chat_cost_cash
}

func (s *Server) crossChatCost() int32 {
	c := &s.chat
	c.once.Do(func() {
		if el := s.elements(); el != nil {
			_ = el.Each(el.Schema.DataType("SPECIAL_ID_CONFIG"), func(r *gamedata.Record) bool {
				c.cross = int32(recInt(r, "cross_chat_cost_cash"))
				return false
			})
		}
	})
	return c.cross
}

// chatCast is GMSV::BroadChatMsg.
func (s *Server) chatCast(m *uproto.PublicChat) bool {
	if s.ctrl == nil {
		return false
	}
	err := s.ctrl.send(uproto.TypeChatBroadCast, &uproto.ChatBroadCast{Channel: m.Channel, Emotion: m.Emotion, SrcVip: m.SrcVip,
		SrcRoleid: m.Roleid, Msg: m.Msg, Data: m.Data})
	if err != nil {
		log.Printf("gogs: chat %d of role %d: %v", m.Channel, m.Roleid, err)
	}
	return err == nil
}

// normalChat is SendNormalChat: in a copy of a map (a battle, a dungeon) channel
// 3 is the own side and 9 everybody there; the rest is for those around.
func (s *Server) normalChat(p *Player, m *uproto.PublicChat) {
	v := s.world.snap(p)
	inst := s.instOfKey(v.WorldTid) != nil
	var to []*Player
	switch {
	case inst && m.Channel == chatBattle:
		side := s.chatSide(p.RoleID)
		for _, o := range s.world.playersIn(v.WorldTid) {
			if s.chatSide(o.RoleID) == side {
				to = append(to, o)
			}
		}
	case inst && m.Channel == chatChaosWar:
		to = s.world.playersIn(v.WorldTid)
	default:
		to = s.world.near(v.WorldTid, v.X, v.Z)
	}
	byGate := map[*link][]uproto.Player{}
	for _, o := range to {
		if l := s.gateFor(o.GateID); l != nil {
			byGate[l] = append(byGate[l], uproto.Player{Roleid: o.RoleID, UclientSid: o.UclientSid})
		}
	}
	for l, list := range byGate {
		_ = l.send(uproto.TypeChatMultiCast, &uproto.ChatMultiCast{Playerlist: list, Channel: m.Channel, Emotion: m.Emotion,
			SrcVip: m.SrcVip, SrcRoleid: p.RoleID, Msg: m.Msg, Data: m.Data})
	}
}

func (s *Server) chatSide(role int64) uint32 {
	if s.npcs == nil {
		return 0
	}
	return s.npcs.factionOf(role)
}

// chatData is PlayerImpl::TransformChatData: nil if it is wrong or the slot is
// empty.
func (s *Server) chatData(p *Player, in []byte) []byte {
	if len(in) < 2 {
		return nil
	}
	r := bytes.NewReader(in)
	var what int16
	_ = binary.Read(r, binary.LittleEndian, &what)
	w := (&skillW{}).u16(uint16(what))
	if what&1 != 0 {
		var at struct {
			Bag  int8
			Slot int16
		}
		if binary.Read(r, binary.LittleEndian, &at) != nil || at.Bag < 0 || at.Bag > invEquipment || at.Slot < 0 {
			return nil
		}
		b := s.bagOf(p)
		b.mu.Lock()
		it := b.inv[at.Bag].item(int(at.Slot))
		if it != nil {
			w.i32(it.tid).i32(it.expire).i32(it.state()).u16(uint16(len(it.data))).raw(it.data)
		}
		b.mu.Unlock()
		if it == nil {
			return nil
		}
	}
	if what&2 != 0 {
		var look int32
		if binary.Read(r, binary.LittleEndian, &look) != nil {
			return nil
		}
		w.i32(look)
	}
	if len(w.b) > chatMaxData {
		return nil
	}
	return w.b
}
