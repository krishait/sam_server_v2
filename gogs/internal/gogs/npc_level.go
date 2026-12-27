package gogs

// Monsters of an instance: its level and its difficulty.
//
//   - Level (InstanceWorldImpl::CalculateInstanceLevelOnCreate,
//     DYNAMIC_INSTANCE_CONFIG level_mode): 1 the average of the members within
//     the level limits, weighted by LEVEL_ADAPT_WEIGHT_CONFIG; 2 the level of
//     the owner; else, or with no weight, the template's level.
//   - NPCTemplate::BuildBasePropWithLevel, for a monster with
//     is_level_selfadaptive: its level is the instance's one plus
//     level_selfadaptive_range (1..200), and what its record leaves at 0 comes
//     from the monster of that level (COMMON_MONSTER_CONFIG).
//   - NPCSpawner::CreateMobBase: the enhance entry of the difficulty (2 is the
//     first one) adds damage, defense, HP, BP, level and exp. The drop and the
//     money use the difficulty in skillhost (reward.cpp).
//
// The result is a copy of the MONSTER_CONFIG record, so all that reads the
// record of a monster takes it.
//   - In a fight of the oracle maze (maze.go) all of this starts from the
//     props of the floor's monster (GetApocalypseMonsterID) for every monster;
//     what is not a prop (skills, AI, drops, look) stays its own.

import (
	"encoding/binary"
	"math"

	"samnet/internal/gamedata"
)

// offsets in MONSTER_CONFIG
const (
	monLevel      = 112
	monAdaptive   = 116
	monAdaptRange = 120
	monExpMode    = 160
	monWalkSpeed  = 292
	monExpFactor  = 492
	monHP         = 504
	monHPFactor   = 508
	monHPMin      = 512
	monMP         = 516
	monBP         = 520
	monExp        = 524
	monDmgLow     = 544
	monDmgHigh    = 548
	monDef        = 552
	monResistEnd  = 704 // prop_master, prop_resist: 584..704
	monHPGen      = 760
	monBPGen      = 768
	monEnhance    = 1160 // 3 x 44: on, damage, defense, HP, BP, BP gen, level, money min, max, exp, HP layers
	monEnhanceLen = 44
	monEnhanceEnd = monEnhance + 3*monEnhanceLen
)

const levelTableLen = 200 // LEVEL_ADAPT_WEIGHT_CONFIG, COMMON_MONSTER_CONFIG

type instMob struct {
	tmpl npcTmpl
	raw  []byte
}

// levelTable is the record of a table with one int per level; gs keeps the
// last record it loads.
func levelTable(e *gamedata.Elements, name string) []byte {
	if e == nil {
		return nil
	}
	var raw []byte
	_ = e.Each(e.Schema.DataType(name), func(r *gamedata.Record) bool {
		if len(r.Raw) >= 8+4*levelTableLen {
			raw = r.Raw
		}
		return true
	})
	return raw
}

// levelValue is the entry of a level (1..200), 0 outside.
func levelValue(table []byte, level int32) int32 {
	if table == nil || level < 1 || level > levelTableLen {
		return 0
	}
	return int32(le32(table, 8+4*int(level-1)))
}

func (s *Server) instLevel(t *instTempl, members []*Player) int32 {
	levels := make([]int32, 0, len(members)) // the owner is the first
	for _, m := range members {
		levels = append(levels, int32(s.world.snap(m).Level))
	}
	return s.instMobLevel(t, levels)
}

func (s *Server) instMobLevel(t *instTempl, levels []int32) int32 {
	var weights []byte
	if t.levelMode == 1 {
		weights = levelTable(s.elements(), "LEVEL_ADAPT_WEIGHT_CONFIG")
	}
	return t.mobLevel(levels, weights)
}

func (t *instTempl) mobLevel(levels []int32, weights []byte) int32 {
	switch t.levelMode {
	case 1:
		sum, all := int32(0), int32(0)
		for _, l := range levels {
			if l >= t.minLvl && l <= t.maxLvl {
				w := levelValue(weights, l)
				sum += l * w
				all += w
			}
		}
		if all > 0 {
			return int32(float64(sum)/float64(all) + 0.5)
		}
	case 2:
		if len(levels) > 0 {
			return levels[0]
		}
	}
	return t.level
}

// instMob is the template and the record of a monster in a world: its own
// ones outside of instances. raw may be nil when only the template is needed.
// Caller holds n.mu.
func (n *npcSystem) instMob(w *npcWorld, tid uint32, t npcTmpl, raw []byte) (npcTmpl, []byte) {
	iw := w.inst
	if e := n.tuneOf(w, tid); e != nil && t.ok {
		return e.apply(t, raw) // bosstune.go
	}
	if iw == nil || !t.ok || n.elems == nil {
		return t, raw
	}
	m, ok := iw.mobs[tid]
	if !ok {
		if r, err := n.elems.GetByName("MONSTER_CONFIG", tid); err == nil {
			m = n.buildInstMob(iw, t, r.Raw)
		}
		if iw.mobs == nil {
			iw.mobs = map[uint32]*instMob{}
		}
		iw.mobs[tid] = m
	}
	if m == nil {
		return t, raw
	}
	return m.tmpl, m.raw
}

// buildInstMob returns nil when the instance changes nothing.
func (n *npcSystem) buildInstMob(iw *npcInstWorld, t npcTmpl, raw []byte) *instMob {
	if len(raw) < monEnhanceEnd {
		return nil
	}
	base := raw // the record the props come from
	if iw.mazeMob != 0 {
		r, err := n.elems.GetByName("MONSTER_CONFIG", iw.mazeMob)
		if err != nil || len(r.Raw) < monEnhanceEnd {
			return nil
		}
		base = r.Raw
	}
	adaptive := iw.level > 0 && le32(base, monAdaptive) != 0
	var enh []byte
	if i := int(iw.difficulty) - 2; i >= 0 && i < 3 {
		if e := raw[monEnhance+i*monEnhanceLen:][:monEnhanceLen]; le32(e, 0) != 0 {
			enh = e
		}
	}
	if !adaptive && enh == nil && iw.mazeMob == 0 {
		return nil
	}
	out := append([]byte(nil), raw...)
	level, hp := int32(t.level), t.hp
	if iw.mazeMob != 0 {
		level = int32(le32(base, monLevel))
		copy(out[monWalkSpeed:monWalkSpeed+8], base[monWalkSpeed:]) // walk, run
		copy(out[monHP:monResistEnd], base[monHP:])
		copy(out[monHPGen:monHPGen+12], base[monHPGen:]) // HP, MP, BP
		hp = max(int32(float32(int32(le32(base, monHP)))*math.Float32frombits(le32(base, monHPFactor))), int32(le32(base, monHPMin)))
		t.walkSpeed = math.Float32frombits(le32(base, monWalkSpeed))
	}
	if adaptive {
		level = min(max(int32(le32(base, monAdaptRange))+iw.level, 1), levelTableLen)
		if n.mobLevels == nil {
			n.mobLevels = levelTable(n.elems, "COMMON_MONSTER_CONFIG")
		}
		r, err := n.elems.GetByName("MONSTER_CONFIG", uint32(levelValue(n.mobLevels, level)))
		if err != nil || len(r.Raw) < monEnhanceEnd {
			return nil
		}
		hp = adaptRaw(out, r.Raw)
	}
	exp, _ := npcExp(out)
	if iw.mazeMob != 0 {
		exp, _ = npcExp(base)
		putF(out, monExpFactor, float32(exp)/100) // for exp mode 2, else set below
	}
	if enh != nil {
		add := func(off, field int) { put32(out, off, le32(out, off)+le32(enh, field)) }
		add(monDmgLow, 4)
		add(monDmgHigh, 4)
		add(monDef, 8)
		hp += int32(le32(enh, 12))
		add(monBP, 16)
		add(monBPGen, 20)
		level = int32(uint8(level + int32(le32(enh, 24))))
		if le32(raw, monExpMode) != 2 && !adaptive {
			exp += int64(int32(le32(enh, 36)))
		}
	}
	put32(out, monLevel, uint32(level))
	put32(out, monHP, uint32(hp))
	putF(out, monHPFactor, 1)
	put32(out, monHPMin, 0)
	if le32(raw, monExpMode) != 2 { // 2: 100 * exp_factor (npcExp)
		put32(out, monExp, uint32(int32(exp)))
		putF(out, monExpFactor, 1)
	}
	t.level, t.hp = uint8(level), hp
	return &instMob{tmpl: t, raw: out}
}

// adaptRaw fills what a level adaptive monster leaves at 0 from the monster of
// its level and returns the max HP.
func adaptRaw(out, src []byte) int32 {
	fill := func(off int) {
		if v := binary.LittleEndian.Uint32(out[off:]); v&0x7fffffff == 0 { // int 0, float 0 or -0
			copy(out[off:off+4], src[off:off+4])
		}
	}
	fill(monHP)
	fill(monHPFactor)
	hp := max(int32(float32(int32(le32(out, monHP)))*math.Float32frombits(le32(out, monHPFactor))), int32(le32(out, monHPMin)))
	for off := monMP; off < monResistEnd; off += 4 { // mp .. prop_resist, all of them props
		fill(off)
	}
	return hp
}
