package gogs

// Strength of single monsters, set by the owner of the server: boss_tune.yaml
// in the data folder (gs_data_root, next to data_base.bytes). Not in the C++
// gs. An entry replaces the values of MONSTER_CONFIG for one monster, on one
// map or on all; what it leaves out stays. Copies of dungeons are not touched:
// their monsters follow the level and the difficulty (npc_level.go).
//
// HP is an int32 for the client and libskill, and the strongest players have
// 850 times the HP of the weakest, so three limits work in percent (skillhost,
// op 0x33): max_hit is the largest part of the full HP of the monster one hit
// may take; player_min and player_max say how much of the full HP of a player
// one of its hits takes.

import (
	"bytes"
	"errors"
	"io"
	"log"
	"math"
	"os"

	"gopkg.in/yaml.v3"
)

const bossTuneFile = "boss_tune.yaml"

// bossTune is one entry; a nil value keeps the one of the monster.
type bossTune struct {
	Map     int32   `yaml:"map"` // 0: every map
	ID      uint32  `yaml:"id"`
	Name    string  `yaml:"name"` // for the reader of the file
	HP      *int32  `yaml:"hp"`
	Damage  *int32  `yaml:"damage"`
	Defense *int32  `yaml:"defense"`
	Regen   *int32  `yaml:"regen"`   // HP a second
	MaxHit  float64 `yaml:"max_hit"` // percent of the full HP, 0: no limit

	PlayerMin float64 `yaml:"player_min"` // percent of the full HP of the player it hits, 0: no limit
	PlayerMax float64 `yaml:"player_max"`
}

type tuneKey struct {
	world int32
	tid   uint32
}

// loadBossTune reads the file; a missing one is no error. Entries that make
// no sense are left out and named in the log.
func loadBossTune(path string, known func(tid uint32) bool) map[tuneKey]*bossTune {
	b, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("gogs: %s: %v", bossTuneFile, err)
		}
		return nil
	}
	var f struct {
		Bosses []*bossTune `yaml:"bosses"`
	}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		log.Printf("gogs: %s is not used: %v", bossTuneFile, err)
		return nil
	}
	out := map[tuneKey]*bossTune{}
	for i, e := range f.Bosses {
		if why := e.wrong(known); why != "" {
			log.Printf("gogs: %s: entry %d left out: %s", bossTuneFile, i+1, why)
			continue
		}
		out[tuneKey{e.Map, e.ID}] = e
	}
	log.Printf("gogs: %s: %d monsters", bossTuneFile, len(out))
	return out
}

func (e *bossTune) wrong(known func(tid uint32) bool) string {
	percent := func(v float64) bool { return v >= 0 && v <= 100 } // not NaN
	below := func(v *int32, min int32) bool { return v != nil && *v < min }
	switch {
	case e == nil:
		return "empty"
	case e.ID == 0 || !known(e.ID):
		return "no such monster id"
	case e.Map < 0:
		return "map below 0"
	case below(e.HP, 1):
		return "hp below 1"
	case below(e.Damage, 0) || below(e.Defense, 0) || below(e.Regen, 0):
		return "a value below 0"
	case !percent(e.MaxHit) || !percent(e.PlayerMin) || !percent(e.PlayerMax):
		return "max_hit, player_min and player_max are percentages, 0 to 100"
	case e.PlayerMax > 0 && e.PlayerMin > e.PlayerMax:
		return "player_min above player_max"
	}
	return ""
}

// tuneOf is the entry of a monster in a world, nil: none. Caller holds n.mu.
func (n *npcSystem) tuneOf(w *npcWorld, tid uint32) *bossTune {
	if w == nil || w.inst != nil || len(n.tunes) == 0 {
		return nil
	}
	if e := n.tunes[tuneKey{w.tid, tid}]; e != nil {
		return e
	}
	return n.tunes[tuneKey{0, tid}]
}

// apply returns the template and a changed copy of the record (raw may be nil).
func (e *bossTune) apply(t npcTmpl, raw []byte) (npcTmpl, []byte) {
	if e.HP != nil {
		t.hp = *e.HP
	}
	if len(raw) < monEnhanceEnd {
		return t, raw
	}
	out := append([]byte(nil), raw...)
	set := func(off int, v *int32) {
		if v != nil {
			put32(out, off, uint32(*v))
		}
	}
	if e.HP != nil {
		set(monHP, e.HP)
		putF(out, monHPFactor, 1)
		put32(out, monHPMin, 0)
	}
	set(monDmgLow, e.Damage)
	set(monDmgHigh, e.Damage)
	set(monDef, e.Defense)
	set(monHPGen, e.Regen)
	return t, out
}

// maxHit is the most HP one hit takes from a monster with this full HP, 0: no
// limit.
func (e *bossTune) maxHit(maxHP int32) int32 {
	if e == nil || e.MaxHit <= 0 {
		return 0
	}
	return int32(max(math.Ceil(float64(maxHP)*e.MaxHit/100), 1))
}

// tuneMsgs are the ops 0x33 {i64 id, i32 most HP a hit takes, f32 player_min,
// f32 player_max} of these monsters; they go after ADD_NPC.
func (n *npcSystem) tuneMsgs(ids []int64) (out []*skillW) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.tunes) == 0 {
		return nil
	}
	for _, id := range ids {
		w, o := n.find(id)
		if o == nil {
			continue
		}
		e := n.tuneOf(w, o.TID)
		if e == nil || e.MaxHit == 0 && e.PlayerMin == 0 && e.PlayerMax == 0 {
			continue
		}
		out = append(out, (&skillW{}).i64(id).i32(e.maxHit(o.MaxHP)).f32(float32(e.PlayerMin)).f32(float32(e.PlayerMax)))
	}
	return out
}
