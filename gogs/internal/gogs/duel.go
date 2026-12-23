package gogs

import (
	"encoding/binary"
	"sync"

	"samnet/internal/gamedata"
)

// duel.go: duels of two players (C2S duel_request 89 {i64 target},
// duel_reply 90 {i64 who, i32 param}; param 0: accepted). The whole of
// PlayerDuel is in skillhost (duel.cpp), where the hits, the places and the
// fight states are; it also sends the packets 191..199.

type duelConf struct {
	once        sync.Once
	level, secs int32 // SPECIAL_ID_CONFIG player_duel_level_req, player_duel_max_time
}

func (s *Server) duelConfig() (level, secs int32) {
	c := &s.duel
	c.once.Do(func() {
		c.level, c.secs = 10, 300
		if el := s.elements(); el != nil {
			_ = el.Each(el.Schema.DataType("SPECIAL_ID_CONFIG"), func(r *gamedata.Record) bool {
				if v := recInt(r, "player_duel_level_req"); v > 0 {
					c.level = int32(v)
				}
				if v := recInt(r, "player_duel_max_time"); v > 0 {
					c.secs = int32(v)
				}
				return false
			})
		}
	})
	return c.level, c.secs
}

func (s *Server) handleDuelCmd(p *Player, name string, data []byte) bool {
	what, size := uint8(0), 10
	switch name {
	case "duel_request":
	case "duel_reply":
		what, size = 1, 14
	default:
		return false
	}
	if len(data) < size || s.combat == nil || !s.combat.link.up() {
		return true
	}
	target, param := int64(binary.LittleEndian.Uint64(data[2:])), int32(0)
	if what == 1 {
		param = int32(binary.LittleEndian.Uint32(data[10:]))
	}
	level, secs := s.duelConfig()
	s.combat.link.send(0x21, (&skillW{}).i64(p.RoleID).i64(target).u8(what).i32(param).i32(level).i32(secs))
	return true
}
