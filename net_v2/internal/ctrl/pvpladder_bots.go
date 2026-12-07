package ctrl

import (
	"fmt"
	"log"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// pvpladder_bots.go (2026-12-07): standard robots of the offline 1v1 arena
// (pvp ladder, top table 8001), ported from the original ctrl
// PvpLadderMgr::LoadTemplate + PvpLadderMgr::LoadFromDB.
//
// LoadTemplate reads the first PVPLADDER_CONFIG record of data_base: 30
// pvpladder_stage rows {rank_limit, daily_award_cash, daily_award_token,
// rise_award_cash_rate, shadow_id, prof, level, fight_value, gender}; each
// rank_limit must be larger than the previous one. When the ladder table from
// the DB is empty, LoadFromDB fills ranks prev_rank_limit+1 .. rank_limit of
// every stage with robots:
//   TopItem{Roleid: (0x1000000+n)<<32 + shadow_id, Prof: prof, Gender: gender,
//           Extdata: PvpLadderBrief{u8 level, u32 fight_value, u8 gender, octets{}}}
// with n counting from 0 over all robots. IsNpcID is (id>>32)&0x1000000.
// The gs builds a robot fighter from shadow_id (it never asks the DB for it).

const (
	pvpLadderStages   = 30
	pvpLadderNpcFlag  = 0x1000000
	pvpLadderCapacity = 10000 // PvpLadderMgr::LadderCapacity
)

type pvpLadderStage struct {
	rankLimit  int32
	shadowID   int32
	prof       int32
	level      int32
	fightValue int32
	gender     int32
}

// isPvpLadderNpc is PvpLadderMgr::IsNpcID.
func isPvpLadderNpc(roleID int64) bool {
	return (roleID>>32)&pvpLadderNpcFlag != 0
}

// pvpLadderStagesFrom is PvpLadderMgr::LoadTemplate.
func pvpLadderStagesFrom(el *gamedata.Elements) ([]pvpLadderStage, error) {
	dt := el.Schema.DataType("PVPLADDER_CONFIG")
	if dt <= 0 {
		return nil, fmt.Errorf("PVPLADDER_CONFIG not in schema")
	}
	var rec *gamedata.Record
	_ = el.Each(dt, func(r *gamedata.Record) bool { rec = r; return false })
	if rec == nil {
		return nil, fmt.Errorf("no PVPLADDER_CONFIG record")
	}
	stages := make([]pvpLadderStage, 0, pvpLadderStages)
	for i := 0; i < pvpLadderStages; i++ {
		p := fmt.Sprintf("pvpladder_stage[%d].", i)
		st := pvpLadderStage{
			rankLimit:  recInt(rec, p+"rank_limit"),
			shadowID:   recInt(rec, p+"shadow_id"),
			prof:       recInt(rec, p+"prof"),
			level:      recInt(rec, p+"level"),
			fightValue: recInt(rec, p+"fight_value"),
			gender:     recInt(rec, p+"gender"),
		}
		if i > 0 && st.rankLimit <= stages[i-1].rankLimit {
			return nil, fmt.Errorf("pvpladder_stage[%d].rank_limit %d not above %d", i, st.rankLimit, stages[i-1].rankLimit)
		}
		stages = append(stages, st)
	}
	return stages, nil
}

func pvpLadderBrief(level uint8, fightValue uint32, gender uint8) []byte {
	w := gnet.NewWriter(16)
	w.U8(level)
	w.U32(fightValue)
	w.U8(gender)
	w.Octets(nil)
	return w.Bytes()
}

// pvpLadderRobots builds the robot rows of PvpLadderMgr::LoadFromDB.
func pvpLadderRobots(stages []pvpLadderStage) []uproto.TopItem {
	var items []uproto.TopItem
	n := int64(pvpLadderNpcFlag)
	prev := int32(0)
	for _, st := range stages {
		for rank := prev + 1; rank <= st.rankLimit && len(items) < pvpLadderCapacity; rank++ {
			items = append(items, uproto.TopItem{
				Roleid:  n<<32 + int64(st.shadowID),
				Prof:    uint8(st.prof),
				Gender:  uint8(st.gender),
				Extdata: pvpLadderBrief(uint8(st.level), uint32(st.fightValue), uint8(st.gender)),
			})
			n++
		}
		prev = st.rankLimit
	}
	return items
}

// seedRobots fills the ladder with the standard robots when it has none.
// The original only does this for an empty table. Earlier Go builds put real
// players into the table without a challenge (UpdateRoleMeta), so a table
// with no robot at all is seeded too: the players keep their order and take
// the bottom ranks, as they never won a place from a robot.
func (pm *PvpLadderManager) seedRobots(s *Server) {
	el, err := s.elements()
	if err != nil {
		log.Printf("ctrl[pvpladder] robots not seeded: %v", err)
		return
	}
	stages, err := pvpLadderStagesFrom(el)
	if err != nil {
		log.Printf("ctrl[pvpladder] robots not seeded: %v", err)
		return
	}
	robots := pvpLadderRobots(stages)
	if len(robots) == 0 {
		return
	}

	pm.mu.Lock()
	for _, it := range pm.table.Items {
		if isPvpLadderNpc(it.Roleid) {
			pm.mu.Unlock()
			return
		}
	}
	players := pm.table.Items
	if len(players) > len(robots) {
		players = players[:len(robots)]
	}
	items := robots
	if len(robots)+len(players) > pvpLadderCapacity {
		items = robots[:pvpLadderCapacity-len(players)]
	}
	items = append(items, players...)
	pm.table.Items = items
	if pm.table.Id == 0 {
		pm.table.Id = pvpLadderTopID
	}
	pm.dirty = true
	pm.mu.Unlock()

	log.Printf("ctrl[pvpladder] seeded %d robots (stages=%d last_rank=%d), %d players moved below them",
		len(items)-len(players), len(stages), stages[len(stages)-1].rankLimit, len(players))
	pm.FlushToDB(s)
}
