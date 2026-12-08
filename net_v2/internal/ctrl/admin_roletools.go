package ctrl

// Admin panel character tools: what ctrl knows about a role's state and the
// worlds the gs lines have open (WorldRegister), for "move role".

import "sort"

// AdminWorld is one world template open on at least one gs line.
type AdminWorld struct {
	WorldTid  int32   `json:"world_tid"`
	WorldType int32   `json:"world_type"`
	Lines     []int32 `json:"lines"`
	Players   int32   `json:"players"`
}

// AdminWorlds lists the world templates registered by the connected lines,
// sorted by template id.
func (s *Server) AdminWorlds() []AdminWorld {
	byTid := map[int32]*AdminWorld{}
	s.worlds.mu.RLock()
	for _, e := range s.worlds.entries {
		w := byTid[e.worldTid]
		if w == nil {
			w = &AdminWorld{WorldTid: e.worldTid, WorldType: e.worldType}
			byTid[e.worldTid] = w
		}
		w.Lines = append(w.Lines, e.lineID)
		w.Players += e.playerCount
	}
	s.worlds.mu.RUnlock()
	out := make([]AdminWorld, 0, len(byTid))
	for _, w := range byTid {
		sort.Slice(w.Lines, func(i, j int) bool { return w.Lines[i] < w.Lines[j] })
		out = append(out, *w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].WorldTid < out[j].WorldTid })
	return out
}

// AdminRoleState says whether a role is in game (with its line and gate) or
// in the middle of logging in. Offline DB edits are only safe when both are
// false: an online role's data lives in gs and is written back over the DB.
type AdminRoleState struct {
	Online   bool   `json:"online"`
	Pending  bool   `json:"pending"`
	LineID   int32  `json:"line_id"`
	GateID   int32  `json:"gate_id"`
	Instance uint32 `json:"instance,omitempty"`
}

// AdminRoleState reports the role's current state in ctrl.
func (s *Server) AdminRoleState(roleID int64) AdminRoleState {
	var st AdminRoleState
	if o, ok := s.roles.GetOnline(roleID); ok {
		s.roles.mu.RLock()
		st.Online, st.LineID, st.GateID, st.Instance = true, o.LineID, o.GateID, o.CurInstanceID
		s.roles.mu.RUnlock()
	}
	if _, ok := s.roles.PeekPending(roleID); ok {
		st.Pending = true
	}
	return st
}
