package gate

// Admin panel helper: send a gs command (LineData) on behalf of an online
// player, exactly as if the player's client had sent it through this gate.
//
// The C++ gs (handle_user_cmd) accepts a player command only from the gate
// link and client sid the player logged in with, so ctrl cannot send it on
// its own connection: it has to go out through the player's gate session.

import (
	"errors"
	"fmt"

	"samnet/internal/uproto"
)

// ErrRoleNotOnGate is returned when no gate instance of this process has the
// role in game.
var ErrRoleNotOnGate = errors.New("персонажа немає в грі на жодному gate цього процесу")

// AdminInjectLineData sends data (u16 LE command id + fields) to the gs line
// of roleID's session. It returns the gate id and the line the command went to.
func (m *Manager) AdminInjectLineData(roleID int64, data []byte) (int, int32, error) {
	if m == nil {
		return 0, 0, ErrRoleNotOnGate
	}
	if len(data) < 2 {
		return 0, 0, fmt.Errorf("порожня команда")
	}
	for _, g := range m.servers {
		gateID, lineID, err := g.adminInjectLineData(roleID, data)
		if errors.Is(err, ErrRoleNotOnGate) {
			continue
		}
		return gateID, lineID, err
	}
	return 0, 0, ErrRoleNotOnGate
}

func (g *GateServer) adminInjectLineData(roleID int64, data []byte) (int, int32, error) {
	g.mu.RLock()
	rd, ok := g.roleMap[roleID]
	var sid uint32
	if ok {
		sid = rd.SID
	}
	g.mu.RUnlock()
	if !ok {
		return 0, 0, ErrRoleNotOnGate
	}
	sess := g.getSession(sid)
	if sess == nil {
		return 0, 0, ErrRoleNotOnGate
	}
	sess.mu.Lock()
	curRole, lineID, inGame := sess.roleID, sess.lineID, sess.inGame
	sess.mu.Unlock()
	if curRole != roleID || !inGame {
		return 0, 0, ErrRoleNotOnGate
	}
	if lineID == 0 {
		return g.cfg.ID, 0, fmt.Errorf("персонаж саме переходить між лініями, спробуйте ще раз")
	}
	g.rec.C2S(g.cfg.ID, roleID, sid, lineID, data, false)
	if !g.line.DispatchProto(lineID, uproto.TypeC2SLineData, &uproto.C2SLineData{
		Roleid:     roleID,
		UclientSid: sid,
		Data:       data,
	}) {
		return g.cfg.ID, lineID, fmt.Errorf("лінія %d не підключена до gate %d", lineID, g.cfg.ID)
	}
	return g.cfg.ID, lineID, nil
}

// isGSDebugCmd reports whether a player command id is a gs debug command.
// In the C++ gs, C2S ids 10, 11 and 331 go to the DebugHandler executor
// (PlayerCommandHandler::InitCommandList) and every id from 1000 up goes to
// PlayerController::DebugCommandHandler via GMCommandHandler (ids > 317 past
// the command table, gs debug mode on). The regular ids end at 347, plus 970
// (league_rename), which stays allowed.
func isGSDebugCmd(cmd int32) bool {
	return cmd == 10 || cmd == 11 || cmd == 331 || cmd >= 1000
}

// SetBlockDebugCmds turns on or off dropping gs debug commands sent by
// players. Commands sent by the admin panel (AdminInjectLineData) are never
// blocked.
func (m *Manager) SetBlockDebugCmds(on bool) {
	if m == nil {
		return
	}
	for _, g := range m.servers {
		g.blockDebugCmds.Store(on)
	}
}

// BlockDebugCmds reports whether players' gs debug commands are dropped.
func (m *Manager) BlockDebugCmds() bool {
	if m == nil || len(m.servers) == 0 {
		return false
	}
	return m.servers[0].blockDebugCmds.Load()
}
