package gate

// IWEB ForbidC2SProto / EnableC2SProto / ForbidC2SCmd / EnableC2SCmd
// (2026-12-08). The original ctrl sends the gates DebugCommand tid 2000 with
// the text "forbid_c2s_proto<id>", "enable_c2s_proto<id>",
// "forbid_c2s_cmd<id>" or "enable_c2s_cmd<id>"; the gate then drops that
// client protocol id, or that gs command id (first u16 of LineData). The
// gates of this process already have both lists (forbidC2S,
// forbidC2SCmd, checked in handleClientFrame / handleClientLineData); these
// methods fill them. Kept in memory only, as in the original gate.

import "sort"

// SetForbidC2SProto drops (forbid) or lets through a client protocol id.
func (m *Manager) SetForbidC2SProto(id uint32, forbid bool) {
	if m == nil {
		return
	}
	for _, g := range m.servers {
		g.mu.Lock()
		if forbid {
			g.forbidC2S[id] = true
		} else {
			delete(g.forbidC2S, id)
		}
		g.mu.Unlock()
	}
}

// SetForbidC2SCmd drops (forbid) or lets through a gs command id sent by
// players in LineData.
func (m *Manager) SetForbidC2SCmd(id int32, forbid bool) {
	if m == nil {
		return
	}
	for _, g := range m.servers {
		g.mu.Lock()
		if forbid {
			g.forbidC2SCmd[id] = true
		} else {
			delete(g.forbidC2SCmd, id)
		}
		g.mu.Unlock()
	}
}

// ForbiddenC2S lists the dropped protocol ids and gs command ids.
func (m *Manager) ForbiddenC2S() (protos []uint32, cmds []int32) {
	if m == nil || len(m.servers) == 0 {
		return nil, nil
	}
	g := m.servers[0]
	g.mu.RLock()
	for id := range g.forbidC2S {
		protos = append(protos, id)
	}
	for id := range g.forbidC2SCmd {
		cmds = append(cmds, id)
	}
	g.mu.RUnlock()
	sort.Slice(protos, func(i, j int) bool { return protos[i] < protos[j] })
	sort.Slice(cmds, func(i, j int) bool { return cmds[i] < cmds[j] })
	return protos, cmds
}
