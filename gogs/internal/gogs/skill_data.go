package gogs

import (
	"encoding/binary"
	"fmt"
	"math"

	"samnet/internal/gamedata"
)

// skill_data.go: what skillhost needs from data_base, built the way the
// original gs builds it.
//
// Professions: gs PlayerTemplate::_LoadDataFromDataMan fills one 3788-byte
// prof_data per profession from CHARACTER_PROF_CONFIG (the record named by
// SPECIAL_ID_CONFIG character_prof_conf_id[prof]). libskill reads the skill
// part of it (qte, passive, innate, blood skills) and skillhost runs gs
// PlayerTemplate::_BuildPlayerProp on the property part. Profession skill
// sets from the profession xml (branch_prof_skills, rune skills) are not
// filled yet.
//
// Monsters: gs NPCTemplateManager::Load copies MONSTER_CONFIG into the
// template, NPCTemplate::BuildBaseProp turns it into the base extend_prop
// (364 bytes); skillhost then runs gs property_policy on it.

const (
	profDataSize   = 3788
	extendPropSize = 364
	profRecordSize = 348 // CHARACTER_PROF_CONFIG data[6] entry
)

func le32(b []byte, off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }

func put32(b []byte, off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }

func putF(b []byte, off int, v float32) { put32(b, off, math.Float32bits(v)) }

// profConfigIDs is SPECIAL_ID_CONFIG character_prof_conf_id (index = prof).
func profConfigIDs(el *gamedata.Elements) []uint32 {
	dt := el.Schema.DataType("SPECIAL_ID_CONFIG")
	var ids []uint32
	if dt <= 0 {
		return nil
	}
	_ = el.Each(dt, func(r *gamedata.Record) bool {
		for i := 0; i < 7; i++ {
			v, _ := r.Int(fmt.Sprintf("character_prof_conf_id[%d]", i))
			ids = append(ids, uint32(v))
		}
		return false
	})
	return ids
}

// buildProfData is one gs PlayerTemplate::prof_data.
func buildProfData(prof int, c []byte) []byte {
	d := make([]byte, profDataSize)
	cp := func(dst, src int) { copy(d[dst:dst+4], c[src:src+4]) }
	put32(d, 0, 1)            // active
	put32(d, 4, uint32(prof)) // prof_id
	put32(d, 2148, 1)         // faction
	cp(2156, 12)              // attack_skill <- attack_skill_id
	// base[6] at 12, lvlup[6] at 1068 (176 bytes each), base_level[6] at 2124
	// prop_data: base_level hp mp xp hit evade dmg_low dmg_high def crit_rate
	// crit_dmg impair_crit_rate impair_crit_dmg master[15] resist[15] fightvalue
	order := []int{4, 8, 12, 28, 32, 16, 20, 24, 36, 40, 44, 48} // config offsets for hp..impair_crit_dmg
	for i := 0; i < 6; i++ {
		src := 28 + i*profRecordSize
		cp(2124+i*4, src) // require_level
		for _, part := range []struct{ dst, add int }{{12 + i*176, 0}, {1068 + i*176, 172}} {
			for k, o := range order {
				cp(part.dst+4+k*4, src+part.add+o)
			}
			for j := 0; j < 15; j++ {
				cp(part.dst+52+j*4, src+part.add+52+j*4)   // master
				cp(part.dst+112+j*4, src+part.add+112+j*4) // resist
			}
			cp(part.dst+172, src+part.add+172) // fightvalue
		}
	}
	for i := 0; i < 2; i++ {
		cp(2208+i*4, 2144+i*4) // hp_gen
		cp(2216+i*4, 2152+i*4) // mp_gen[0]
		cp(2232+i*4, 2160+i*4) // xp_gen
	}
	cp(2180, 2124)                               // dmg_ratio <- damage_rate
	cp(2184, 2116)                               // pierce
	cp(2188, 2124)                               // direct_dmg_rate <- damage_rate (as gs does)
	putF(d, 2192, float32(int32(le32(c, 2136)))) // heal_addon <- cure_fix
	cp(2196, 2140)                               // heal_rate <- cure_rate
	putF(d, 2172, float32(int32(le32(c, 16))))   // attack_range
	cp(2176, 20)                                 // unarmed_normal_atk
	// qte: [0] = qte_enter_skill_id, [1..5] = qte_stage[0..4].trigger_skill_id
	binary.LittleEndian.PutUint16(d[2240:], uint16(le32(c, 2184)))
	for i := 1; i < 6; i++ {
		v := uint16(le32(c, 2192+96+(i-1)*104))
		binary.LittleEndian.PutUint16(d[2240+i*2:], v)
		if v != 0 {
			binary.LittleEndian.PutUint16(d[2252:], v) // last_qte_skill_id
		}
	}
	binary.LittleEndian.PutUint16(d[2254:], uint16(le32(c, 2840))) // default_skin_id
	copy(d[3336:3536], c[2844:3044])                               // passive_skills[10]
	copy(d[3536:3556], c[3044:3064])                               // innate: gs copies the int[5] raw
	for i := 0; i < 20; i++ {                                      // blood_skills[20]
		if int32(le32(c, 3072+i*12)) > 0 {
			copy(d[3548+i*12:3560+i*12], c[3072+i*12:3084+i*12])
		}
	}
	return d
}

// profImages builds the prof_data of professions 1..6.
func profImages(el *gamedata.Elements) (map[int][]byte, error) {
	ids := profConfigIDs(el)
	if len(ids) < 7 {
		return nil, fmt.Errorf("SPECIAL_ID_CONFIG character_prof_conf_id missing")
	}
	out := map[int][]byte{}
	for prof := 1; prof <= 6; prof++ {
		r, err := el.GetByName("CHARACTER_PROF_CONFIG", ids[prof])
		if err != nil {
			return nil, fmt.Errorf("prof %d: CHARACTER_PROF_CONFIG %d: %w", prof, ids[prof], err)
		}
		if len(r.Raw) < 3312 {
			return nil, fmt.Errorf("prof %d: CHARACTER_PROF_CONFIG record too short", prof)
		}
		out[prof] = buildProfData(prof, r.Raw)
	}
	return out, nil
}

// npcBaseProp is NPCTemplate::BuildBaseProp for a MONSTER_CONFIG record: the
// base extend_prop and the max hp.
func npcBaseProp(m []byte) []byte {
	e := make([]byte, extendPropSize)
	cp := func(dst, src int) { copy(e[dst:dst+4], m[src:src+4]) }
	f2i := func(dst, src int) {
		put32(e, dst, uint32(int32(math.Float32frombits(le32(m, src)))))
	}
	hp := int32(le32(m, 504))
	if min := int32(le32(m, 512)); hp < min { // hp_min
		hp = min
	}
	put32(e, 0, uint32(hp))
	cp(4, 516)  // max_mp[0] <- mp
	cp(8, 520)  // max_mp[1] <- bp
	cp(16, 760) // hp_gen[0]
	cp(24, 764) // mp_gen[0][0]
	cp(32, 768) // mp_gen[1][0] <- bp_gen
	cp(36, 768)
	cp(228, 528) // hit
	cp(232, 532) // evade
	cp(236, 544) // dmg_low <- min_dmg
	cp(240, 548) // dmg_high <- max_dmg
	cp(244, 552) // def
	for j := 0; j < 15; j++ {
		f2i(92+j*4, 584+j*4)  // master <- prop_master (float -> int)
		f2i(152+j*4, 644+j*4) // resist <- prop_resist
	}
	cp(256, 556)                               // dmg_ratio <- damage_rate
	f2i(260, 568)                              // crit_rate
	putF(e, 264, float32(int32(le32(m, 576)))) // crit_dmg_ratio <- extra_crit_damage
	f2i(268, 572)                              // impair_crit_rate <- anti_crit_rate
	putF(e, 272, float32(int32(le32(m, 580)))) // impair_crit_dmg_ratio <- extra_crit_defance
	f2i(276, 536)                              // pierce
	f2i(280, 540)                              // direct_dmg_rate
	f2i(348, 560)                              // attack_resist <- phy_anti_rate
	cp(360, 564)                               // pierce_resist_rate <- magic_anti_rate
	cp(212, 292)                               // walk_speed
	cp(216, 296)                               // run_speed
	cp(220, 296)                               // mount_speed
	cp(224, 296)                               // fly_speed
	return e
}
