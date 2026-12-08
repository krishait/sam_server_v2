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
