package gate

import (
	"fmt"
	"sort"

	"samnet/internal/gslog"
	"samnet/internal/uproto"
)

// Manager runs one or more logical GateServer instances (typically 1..6 from gamesys.conf)
// inside a unified samnet process.
type Manager struct {
	servers []*GateServer
}

// NewManager instantiates and starts every GateServer described in cfgs.
// On any startup error, previously started instances are closed cleanly.
func NewManager(cfgs []InstanceConfig) (*Manager, error) {
	m := &Manager{
		servers: make([]*GateServer, 0, len(cfgs)),
	}
	for _, cfg := range cfgs {
		srv := NewGateServer(cfg)
		if err := srv.Start(); err != nil {
			m.Close()
			return nil, fmt.Errorf("gate[%d] start: %w", cfg.ID, err)
		}
		m.servers = append(m.servers, srv)
	}
	return m, nil
}

// SetRecorder enables the gs command journal on every instance (nil = off).
// Call before players connect.
func (m *Manager) SetRecorder(rec *gslog.Recorder) {
	for _, s := range m.servers {
		s.rec = rec
	}
}

// Close shuts down all managed GateServer instances.
func (m *Manager) Close() {
	for i := len(m.servers) - 1; i >= 0; i-- {
		m.servers[i].Close()
	}
}

// Stats aggregates live operational metrics across all managed GateServer instances
// for Admin /stats reporting.
func (m *Manager) Stats() map[string]any {
	var (
		totalActiveClients int
		totalOnlineRoles   int
		totalHalfLogin     int
		totalSessions      uint64
		ctrlConnected      int
		linesConnected     int
	)

	instances := make([]map[string]any, 0, len(m.servers))
	protoAgg := make(map[uint32]uint64)
	unkAgg := make(map[string]uint64)

	for _, s := range m.servers {
		st := s.Stats()
		instances = append(instances, st)
		if s.ctrl.Connected() {
			ctrlConnected++
		}
		linesConnected += s.line.LineCount()
		totalActiveClients += st["active_clients"].(int)
		totalOnlineRoles += st["online_roles"].(int)
		totalHalfLogin += st["half_login"].(int)
		totalSessions += st["total_sessions"].(uint64)

		s.statsMu.Lock()
		for id, n := range s.counts {
			protoAgg[id] += n
		}
		for id, n := range s.unknowns {
			unkAgg[fmt.Sprintf("c2s:%d", id)] += n
		}
		s.statsMu.Unlock()

		s.ctrl.statsMu.Lock()
		for id, n := range s.ctrl.counts {
			protoAgg[id] += n
		}
		for id, n := range s.ctrl.unknowns {
			unkAgg[fmt.Sprintf("ctrl:%d", id)] += n
		}
		s.ctrl.statsMu.Unlock()

		s.line.statsMu.Lock()
		for id, n := range s.line.counts {
			protoAgg[id] += n
		}
		for id, n := range s.line.unknowns {
			unkAgg[fmt.Sprintf("line:%d", id)] += n
		}
		s.line.statsMu.Unlock()
	}

	type protoStat struct {
		ID    uint32 `json:"id"`
		Name  string `json:"name"`
		Count uint64 `json:"count"`
	}
	topProtos := make([]protoStat, 0, len(protoAgg))
	for id, cnt := range protoAgg {
		topProtos = append(topProtos, protoStat{
			ID:    id,
			Name:  uproto.NameByID(id),
			Count: cnt,
		})
	}
	sort.Slice(topProtos, func(i, j int) bool {
		if topProtos[i].Count == topProtos[j].Count {
			return topProtos[i].ID < topProtos[j].ID
		}
		return topProtos[i].Count > topProtos[j].Count
	})
	if len(topProtos) > 40 {
		topProtos = topProtos[:40]
	}

	return map[string]any{
		"instance_count":  len(m.servers),
		"ctrl_connected":  ctrlConnected,
		"lines_connected": linesConnected,
		"active_clients":  totalActiveClients,
		"online_roles":    totalOnlineRoles,
		"half_login":      totalHalfLogin,
		"total_sessions":  totalSessions,
		"instances":       instances,
		"top_protocols":   topProtos,
		"unknown_ids":     unkAgg,
	}
}
