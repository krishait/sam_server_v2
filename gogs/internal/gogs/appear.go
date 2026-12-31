package gogs

import (
	"encoding/binary"

	"samnet/internal/uproto"
)

// appear.go: player appearance in self_info/player_info and queries of other
// players' info and equipped visuals (get_others_equipment, query_player_info).

const (
	s2cEquipData = 88

	stateDead   = uint64(1)
	stateLeague = uint64(0x100000)
	stateTitle  = uint64(0x200000)
	stateSpouse   = uint64(0x400000)
	stateHorcrux  = uint64(0x20)
	stateServant  = uint64(0x4000000000)
	stateWing     = uint64(0x1000000)
	stateVipTitle = uint64(0x2000000000000000)

	playerInfoBatch = 32
)

func (s *Server) equipCRC(roleID int64) uint16 {
	st := s.equipSt()
	st.mu.Lock()
	crc := st.crc[roleID]
	st.mu.Unlock()
	return crc
}

func (s *Server) equipVisual(p *Player) (crc uint16, effect uint8, weapon uint32) {
	crc = s.equipCRC(p.RoleID)
	b := s.bagOf(p)
	b.mu.Lock()
	effect = b.effect
	if w := b.inv[invEquipment].item(0); w != nil {
		weapon = uint32(w.tid)
	}
	b.mu.Unlock()
	return crc, effect, weapon
}

func (s *Server) addAppearState(p *Player, st map[string]any) map[string]any {
	v, _ := st["state"].(uint64)
	if s.isDead(p) {
		v |= stateDead
	}
	v |= s.sealOf(p.RoleID) // buff.go
	v |= s.modeOf(p.RoleID) // sneak.go
	if v&modeDying != 0 {
		st["idDoctorPlayer"] = s.doctorOf(p.RoleID) // cure.go
	}
	v = addShapeState(st, v, s.shapeOf(p.RoleID))
	v |= s.teamBits(p.RoleID) // team.go
	v = s.addFlightState(st, v, p.RoleID)
	v = s.addCartState(st, v, p.RoleID) // cart.go
	v = s.addBindState(st, v, p.RoleID) // bind.go
	v |= s.pkBits(p)                    // pvp.go
	v |= s.battleState(p.RoleID)
	if s.vipTitleVisible(p.RoleID) {
		if lv, _ := s.vipOf(p); lv > 0 {
			v |= stateVipTitle
			st["vipLv"] = uint8(lv)
		}
	}
	if info := p.info; info != nil {
		d := s.detailOf(p) // growth_role.go
		if info.LeagueId != 0 {
			v |= stateLeague
			st["idLeague"] = info.LeagueId
			st["caste"] = int8(info.LeagueCaste)
		}
		if d.CurTitle != 0 {
			v |= stateTitle
			st["show_title"] = int32(d.CurTitle)
		}
		if c := s.coupleOf(p); c.spouse != 0 { // couple.go
			v |= stateSpouse
			st["idSpouse"] = c.spouse
		}
		if d.WingId != 0 {
			v |= stateWing
			st["wingId"] = int32(d.WingId)
		}
		if id := horcruxOf(d); id > 0 {
			v |= stateHorcrux
			st["horcruxId"] = uint32(id)
		}
		if id := servantShapeOf(d); id > 0 {
			v |= stateServant
			st["servantId"] = uint32(id)
		}
	}
	st["state"] = v
	return s.addMountState(p, st)
}

// servantShapeOf is the active spirit (ServantManager +0xf0, its skill button
// too): ServantManager::Save writes it last. The client takes the spirit off
// at every entry of a world when this state is missing.
func servantShapeOf(d *uproto.RoleDetail) int32 {
	b := d.ServantData
	if len(b) < 5 || b[0] > 4 {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(b[len(b)-4:]))
}

// horcruxOf is the current soul weapon: PlayerHorcrux::Save {i32 1, i32 current, ...}.
func horcruxOf(d *uproto.RoleDetail) int32 {
	b := d.HorcruxData
	if len(b) < 8 || binary.LittleEndian.Uint32(b) != 1 {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(b[4:]))
}

// militaryRankOf decodes PlayerMilitaryRank::Save {i32 1, i32 big_rank, i32 small_level, ...}.
func militaryRankOf(d *uproto.RoleDetail) (big, small int32) {
	b := d.MilitaryRankData
	if len(b) < 12 || binary.LittleEndian.Uint32(b) != 1 {
		return 0, 0
	}
	return int32(binary.LittleEndian.Uint32(b[4:])), int32(binary.LittleEndian.Uint32(b[8:]))
}

func parseQueryIDs(data []byte) []int64 {
	if len(data) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint16(data[2:4]))
	maxN := (len(data) - 4) / 8
	if n > maxN {
		n = maxN
	}
	if n <= 0 {
		return nil
	}
	out := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		off := 4 + 8*i
		out = append(out, int64(binary.LittleEndian.Uint64(data[off:off+8])))
	}
	return out
}

func (s *Server) handleGetOthersEquip(p *Player, data []byte) {
	vP := s.world.snap(p)
	for _, id := range parseQueryIDs(data) {
		o := s.world.Get(id)
		if o == nil || s.world.snap(o).WorldTid != vP.WorldTid {
			continue
		}
		crc, effect, weapon := s.equipVisual(o)
		s.invSend(p, newPkt(s2cEquipData).u16(crc).i64(o.RoleID).u8(effect).u32(weapon))
		s.count("s2c.equipment_data")
	}
}

func (s *Server) handleQueryPlayerInfo(p *Player, data []byte) {
	vP := s.world.snap(p)
	ids := parseQueryIDs(data)
	if len(ids) == 0 {
		return
	}
	seen := make(map[int64]bool, len(ids))
	var list []*Player
	for _, id := range ids {
		if id == p.RoleID || seen[id] {
			continue
		}
		seen[id] = true
		o := s.world.Get(id)
		if o == nil || s.world.snap(o).WorldTid != vP.WorldTid || s.world.isSneak(o) { // gs skips the invisible (sneak.go)
			continue
		}
		list = append(list, o)
	}
	for len(list) > 0 {
		k := len(list)
		if k > playerInfoBatch {
			k = playerInfoBatch
		}
		arr := make([]any, k)
		for i, o := range list[:k] {
			arr[i] = map[string]any{"infoList": s.playerInfo(o)}
		}
		s.sendCmd(p, "player_info_list", map[string]any{"count": int32(k), "infoList": arr})
		list = list[k:]
	}
}

func (s *Server) applyAppearFields(pp *Player, dst map[string]any) {
	var info *uproto.GameRoleInfo
	if pp != nil {
		info = pp.info
	}
	if info == nil {
		return
	}
	d := s.detailOf(pp) // growth_role.go
	dst["branch"] = effectiveBranch(d.Branch)
	dst["pkLevel"] = pkLevel(d.PkValue)
	dst["skinId"] = d.SkinId
	c := s.coupleOf(pp)
	dst["spouseId"] = c.spouse
	dst["marry_status"] = uint8(c.status)
	big, small := militaryRankOf(d)
	dst["title_big_level"] = big
	dst["title_small_level"] = small
}
