package gogs

import (
	"log"
	"time"

	"samnet/internal/gamedata"
)

// Rage, invulnerability and the guard bar of a boss with the button series
// (QTE) of the player who breaks it. skillhost (fury.cpp) does the fighting
// part; here are the numbers of the game data and what the clients see: rage
// in self_info_00 / player_info_00, the guard in npc_info_00 (bp, maxBp).

// furyState is what skillhost said last (0xA5).
type furyState struct {
	cur, max int32 // a player's rage, a monster's guard
	raging   bool
}

func (f furyState) rage(m map[string]any) {
	m["rage"], m["max_rage"], m["rage_state"] = f.cur, f.max, b2i(f.raging)
}

func (f furyState) guard(m map[string]any) map[string]any {
	m["bp"], m["maxBp"] = f.cur, f.max
	return m
}

func playerInfo00(id int64, level any, a combatActor) map[string]any {
	m := map[string]any{"idPlayer": id, "sLevel": level, "hp": a.hp, "maxHp": a.maxHP, "mp": a.mp, "maxMp": a.maxMP}
	a.fury.rage(m)
	return m
}

type furyCfg struct {
	maxRage, decRage int32
	qte              [7]int64 // by profession: the best level of the series
}

const (
	profQteStages    = 2192 // CHARACTER_PROF_CONFIG qte_stage[6]: 6 buttons, trigger skill, value per level
	profQteStageSize = 104
	qtePerfect       = 2 // the client: 0.5, 1 or 2 times the value per level
)

func (f *furyCfg) load(el *gamedata.Elements) {
	_ = el.Each(el.Schema.DataType("SPECIAL_ID_CONFIG"), func(r *gamedata.Record) bool {
		f.maxRage, f.decRage = int32(recInt(r, "init_max_rage")), int32(recInt(r, "dec_rage"))
		return false
	})
	for prof, id := range profConfigIDs(el) {
		if prof == 0 || prof >= len(f.qte) {
			continue
		}
		r, err := el.GetByName("CHARACTER_PROF_CONFIG", id)
		if err != nil {
			continue
		}
		for i := 0; i < 6; i++ {
			at := profQteStages + i*profQteStageSize
			if len(r.Raw) >= at+profQteStageSize && le32(r.Raw, at+96) != 0 {
				f.qte[prof] = max(f.qte[prof], qtePerfect*int64(int32(le32(r.Raw, at+100))))
			}
		}
	}
	log.Printf("gogs: rage up to %d, %d a second", f.maxRage, f.decRage)
}

// qteLevel is the level cast_skill asks for in the series: how well the
// buttons were hit. gs takes any; here not above what the client can reach.
func (c *combatSys) qteLevel(prof uint8, param int64) int64 {
	param = int64(uint8(param))
	if int(prof) >= len(c.fury.qte) {
		return 0
	}
	return min(param, c.fury.qte[prof], 255)
}

// onFury is skillhost event 0xA5 {i64 id, i32 value, i32 max, u8 raging, u8 show}.
func (s *Server) onFury(r *skillR) {
	id, cur, top, raging, show := r.i64(), r.i32(), r.i32(), r.u8() != 0, r.u8() != 0
	if r.bad {
		return
	}
	c := s.combat
	c.mu.Lock()
	a := c.actors[id]
	if a != nil {
		a.fury = furyState{cur: cur, max: top, raging: raging}
	}
	show = show && a != nil && a.known
	c.mu.Unlock()
	if show {
		s.onHP(id)
	}
}

// onImmune is skillhost event 0xA6 {i64 id, i32 seconds, 0: over}, for the
// scripts (AIOBJ:GetInvincibleBuffInfo).
func (s *Server) onImmune(r *skillR) {
	id, secs := r.i64(), r.i32()
	n := s.npcs
	if r.bad || n == nil || n.ext == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if secs <= 0 {
		delete(n.ext.immune, id)
		return
	}
	if n.ext.immune == nil {
		n.ext.immune = map[int64]time.Time{}
	}
	n.ext.immune[id] = n.now().Add(time.Duration(secs) * time.Second)
}

// immuneLeft is how many seconds he is still invulnerable. Caller holds n.mu.
func (e *npcExt) immuneLeft(id int64, now time.Time) int {
	left := e.immune[id].Sub(now)
	if left <= 0 {
		return 0
	}
	return int((left + time.Second - 1) / time.Second)
}
