package gogs

import (
	"encoding/binary"
	"log"
	"time"

	"samnet/internal/gamedata"
)

// entry.go: the two packets the client needs to finish entering the world.
//
// world_status (1) {i8 type, i32, i32, i64, i64} is the last thing
// PlayerDispatcher::enter_region sends. The client creates the main HUD only
// in its handler (UEGSCmdMisc.On_GSCmd_WORLD_STATUS -> CreateMainUI), so
// without it the player stands in the world with no interface at all.
//
// player_skin_data (207) {u16 count, {u16 skin, i64 end_time}[count]} is the
// last thing the gs get_all_data handler sends. The client takes it as "all
// data is here" (UEHostPlayer.OnAllDataReady); until then it answers every
// self_info with another get_all_data. The gs does not send self_info in
// reply to get_all_data, and neither may gogs: that made an endless loop.

const (
	worldTypeGeneral = 1  // gs.conf World_* type of the normal locations
	worldTypeMaze    = 16 // chaos maze; its world_status has no parameters either

	skinRecordSize = 10 // u16 id, i64 end_time
	skinHeadSize   = 3  // u8 version, i16 count
	skinForever    = -1
)

type skinInfo struct {
	id  uint16
	end int64 // unix seconds, -1 = forever
}

// worldStatusType is the gs.conf type of the world. The instance types carry
// template, timer and death count of an instance world. gogs has none of
// those, so such a world is reported as a general one (no dungeon).
func (s *Server) worldStatusType(world int32) int {
	if s.trans != nil && s.trans.types[world] == worldTypeMaze {
		return worldTypeMaze
	}
	return worldTypeGeneral
}

func (s *Server) sendWorldStatus(p *Player) {
	if st, ok := s.instWorldStatus(p, s.world.snap(p).WorldTid); ok { // instance.go
		s.sendCmd(p, "world_status", st)
		return
	}
	s.sendCmd(p, "world_status", map[string]any{"worldType": s.worldStatusType(s.world.snap(p).WorldTid),
		"param1": 0, "param2": 0, "param3": 0, "param4": 0})
}

// parseSkins is PlayerEquipSkin::Init: skins out of RoleDetail.SkinData,
// without the expired ones. Data too short for one record means a role that
// never had skins and gives the profession's default one forever (0 = none
// known). Data of a wrong length gives no skins, as in the gs.
func parseSkins(data []byte, defaultSkin uint16, now int64) []skinInfo {
	if len(data) < skinRecordSize {
		if defaultSkin == 0 {
			return nil
		}
		return []skinInfo{{id: defaultSkin, end: skinForever}}
	}
	n := int(int16(binary.LittleEndian.Uint16(data[1:])))
	if n*skinRecordSize+skinHeadSize != len(data) {
		return nil
	}
	var out []skinInfo
	for b := data[skinHeadSize:]; len(b) > 0; b = b[skinRecordSize:] {
		k := skinInfo{id: binary.LittleEndian.Uint16(b), end: int64(binary.LittleEndian.Uint64(b[2:]))}
		if k.end == skinForever || k.end > now {
			out = append(out, k)
		}
	}
	return out
}

// loadDefaultSkins is PlayerTemplate::GetDefaultSkin for every profession
// (prof_data default_skin_id, see skill_data.go); nil without game data.
func loadDefaultSkins(el *gamedata.Elements) map[int]uint16 {
	imgs, err := profImages(el)
	if err != nil {
		log.Printf("gogs: default skins unknown: %v", err)
		return nil
	}
	out := map[int]uint16{}
	for prof, d := range imgs {
		out[prof] = binary.LittleEndian.Uint16(d[2254:])
	}
	return out
}

// sendSkins must stay the last packet of the get_all_data answer. It is sent
// even with no skins, because the client waits for it.
func (s *Server) sendSkins(p *Player) {
	var data []byte
	if p.info != nil {
		data = p.info.Detail.SkinData
	}
	s.sendCmd(p, "player_skin_data", skinFields(parseSkins(data, s.defaultSkins[int(p.Prof)], time.Now().Unix())))
}

// skinFields are the gsproto values of player_skin_data; the spec has every
// record as a struct skinInfo inside the array skinInfo.
func skinFields(skins []skinInfo) map[string]any {
	list := []any{}
	for _, k := range skins {
		list = append(list, map[string]any{"skinInfo": map[string]any{"unlock_skin_id": k.id, "end_time": k.end}})
	}
	return map[string]any{"count": len(list), "skinInfo": list}
}
