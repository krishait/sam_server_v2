package ctrl

import (
	"sort"

	"samnet/internal/uproto"
)

// Read-only snapshots of the ctrl game managers for the web admin
// ("Світ" page: arena, chaos maze, camps, tower, spread / house / blood).
// The admin reaches them through an optional interface, see admin/world_views.go.

type adminTopRow struct {
	Rank    int    `json:"rank"`
	RoleID  int64  `json:"role_id"`
	Name    string `json:"name"`
	Prof    uint8  `json:"prof"`
	Value   int64  `json:"value"`
	Value2  int64  `json:"value2"`
	OldRank int32  `json:"old_rank"`
}

func adminTopRows(t *uproto.TopTable, limit int) []adminTopRow {
	out := make([]adminTopRow, 0, len(t.Items))
	for i := range t.Items {
		if limit > 0 && i >= limit {
			break
		}
		it := &t.Items[i]
		out = append(out, adminTopRow{Rank: i + 1, RoleID: it.Roleid, Name: uproto.DecodeUTF16LE(it.Name),
			Prof: it.Prof, Value: it.Value, Value2: it.Value2, OldRank: it.Oldrank})
	}
	return out
}

// AdminArenaView returns the arena leaderboard and the number of roles with stats.
func (s *Server) AdminArenaView() map[string]any {
	m := s.arena
	if m == nil {
		return map[string]any{"enabled": false}
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return map[string]any{
		"enabled":    true,
		"loaded":     m.loaded,
		"roles":      len(m.roles),
		"top":        adminTopRows(&m.topTable, 100),
		"snapshot":   adminTopRows(&m.snapshotTable, 100),
		"top_time":   m.topTable.Time,
		"clear_time": m.topTable.ClearTime,
	}
}

// AdminChaosMazeView returns the chaos maze registration state.
func (s *Server) AdminChaosMazeView() map[string]any {
	m := s.chaosMaze
	if m == nil {
		return map[string]any{"enabled": false}
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	type layer struct {
		WorldTID int32 `json:"world_tid"`
		LineID   int32 `json:"line_id"`
		Players  int   `json:"players"`
	}
	perWorld := map[int32]int{}
	for _, w := range m.players {
		perWorld[w]++
	}
	layers := make([]layer, 0, len(m.layers))
	for w, l := range m.layers {
		layers = append(layers, layer{WorldTID: w, LineID: l, Players: perWorld[w]})
	}
	sort.Slice(layers, func(i, j int) bool { return layers[i].WorldTID < layers[j].WorldTID })
	return map[string]any{
		"enabled":        true,
		"status":         m.status,
		"gate_world_tid": m.gateWorldTID,
		"gate_line_id":   m.gateLineID,
		"layers":         layers,
		"players":        len(m.players),
	}
}

// AdminCampView returns camp scores (local and central) and membership counts.
func (s *Server) AdminCampView() map[string]any {
	m := s.camp
	if m == nil {
		return map[string]any{"enabled": false}
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	type campRow struct {
		CampID     uint8  `json:"camp_id"`
		Score      uint32 `json:"score"`
		Wood       uint32 `json:"wood"`
		Mine       uint32 `json:"mine"`
		Fruit      uint32 `json:"fruit"`
		Boom       uint32 `json:"boom"`
		Leagues    int    `json:"leagues"`
		Roles      int    `json:"roles"`
		UpdateTime int32  `json:"update_time"`
	}
	local := make([]campRow, 0, len(m.localCamps))
	for id, c := range m.localCamps {
		local = append(local, campRow{CampID: id, Score: c.CampScore, Wood: c.WoodScore, Mine: c.MineScore,
			Fruit: c.FruitScore, Boom: c.Boom, Leagues: len(c.Leagues), Roles: len(c.Roles), UpdateTime: c.UpdateTime})
	}
	central := make([]campRow, 0, len(m.camps))
	for id, c := range m.camps {
		central = append(central, campRow{CampID: id, Score: c.CampScore, Wood: c.WoodScore, Mine: c.MineScore,
			Fruit: c.FruitScore, Boom: c.Boom, UpdateTime: c.UpdateTime})
	}
	sort.Slice(local, func(i, j int) bool { return local[i].CampID < local[j].CampID })
	sort.Slice(central, func(i, j int) bool { return central[i].CampID < central[j].CampID })
	return map[string]any{
		"enabled":        true,
		"loaded":         m.loaded,
		"local":          local,
		"central":        central,
		"league_members": len(m.leagueCamp),
		"role_members":   len(m.roleCamp),
		"battles":        len(m.battleStates),
	}
}

// AdminTowerView returns the tower records (fastest pass per difficulty and layer).
func (s *Server) AdminTowerView() map[string]any {
	if s.ext == nil {
		return map[string]any{"enabled": false}
	}
	return map[string]any{
		"enabled": true,
		"records": s.ext.tower.Snapshot(),
	}
}

// AdminExtView returns counters of the other section-1 managers.
func (s *Server) AdminExtView() map[string]any {
	if s.ext == nil {
		return map[string]any{}
	}
	return map[string]any{
		"spread_cached":      s.ext.spread.Count(),
		"sacrifice_requests": s.ext.sacrifice.Count(),
		"houses":             s.ext.house.Count(),
		"house_list":         s.ext.house.Snapshot(),
		"blood_defenders":    len(s.ext.blood.Defenders()),
	}
}
