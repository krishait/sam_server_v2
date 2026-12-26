package ctrl

// Live controls for the web admin panel: who is online, kick, chat
// announcements, and applying role bans/mutes to players already in game.
// Bans themselves are stored by the admin in RoleBase.Forbid; ctrl enforces
// them at login (type 100) and passes chat bans (type 101) to the gate.

import (
	"errors"
	"fmt"
	"net"
	"sort"
	"time"

	"samnet/internal/uproto"
)

// Forbid types as in the original ctrl (enum UENET::FORBID).
const (
	ForbidLogin uint8 = 100
	ForbidTalk  uint8 = 101
	ForbidTrade uint8 = 102
)

// Chat channels as the client knows them (UENetDef.ChatChannel).
const (
	ChatChannelBroadcast uint8 = 6
	ChatChannelSystem    uint8 = 7
)

// ForbidLeft returns the seconds left of a ban, 0 when it has ended.
func ForbidLeft(f uproto.RoleForbid, now int64) int32 {
	end := int64(f.CreateTime) + int64(f.Time)
	if f.Time <= 0 || end <= now {
		return 0
	}
	left := end - now
	if left > 1<<30 {
		left = 1 << 30
	}
	return int32(left)
}

// activeForbid finds the active ban of one type; Time is replaced by the seconds left.
func activeForbid(list []uproto.RoleForbid, typ uint8, now int64) (uproto.RoleForbid, bool) {
	for _, f := range list {
		if f.Type != typ {
			continue
		}
		if left := ForbidLeft(f, now); left > 0 {
			f.Time = left
			return f, true
		}
	}
	return uproto.RoleForbid{}, false
}

// AdminOnlineRole is one player in game, as the panel shows it.
type AdminOnlineRole struct {
	RoleID    int64  `json:"role_id"`
	AccountID string `json:"account_id"`
	Name      string `json:"name"`
	Level     int    `json:"level"`
	Vip       int    `json:"vip"`
	Prof      int    `json:"prof"`
	LineID    int32  `json:"line_id"`
	GateID    int32  `json:"gate_id"`
	IP        string `json:"ip"`
	LoginTime int32  `json:"login_time"`
	Instance  uint32 `json:"instance,omitempty"`
}

// AdminLine is one gs line.
type AdminLine struct {
	LineID  int32 `json:"line_id"`
	Players int32 `json:"players"`
	Limit   int32 `json:"limit"`
	Worlds  int   `json:"worlds,omitempty"`
}

func ipString(v int32) string {
	if v == 0 {
		return ""
	}
	u := uint32(v)
	// The gate packs the IPv4 address big-endian (gate_server.go).
	return net.IPv4(byte(u>>24), byte(u>>16), byte(u>>8), byte(u)).String()
}

// AdminOnline lists the players in game, sorted by line then name.
func (s *Server) AdminOnline() []AdminOnlineRole {
	list := s.roles.AllOnline()
	out := make([]AdminOnlineRole, 0, len(list))
	s.roles.mu.RLock()
	for _, o := range list {
		out = append(out, AdminOnlineRole{
			RoleID:    o.RoleID,
			AccountID: string(o.AccountID),
			Name:      uproto.DecodeUTF16LE(o.Name),
			Level:     int(o.Level),
			Vip:       int(o.VipLevel),
			Prof:      int(o.Prof),
			LineID:    o.LineID,
			GateID:    o.GateID,
			Instance:  o.CurInstanceID,
		})
	}
	s.roles.mu.RUnlock()
	for i := range out {
		if sess := s.acct.Get([]byte(out[i].AccountID)); sess != nil {
			out[i].IP = ipString(sess.LoginIP)
			out[i].LoginTime = sess.LoginTime
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LineID != out[j].LineID {
			return out[i].LineID < out[j].LineID
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// AdminLines lists the connected gs lines with player counts.
func (s *Server) AdminLines() []AdminLine {
	lim := s.lines.Limits()
	out := make([]AdminLine, 0, len(lim))
	for _, l := range lim {
		worlds := 0
		if s.worlds != nil {
			worlds = s.worlds.WorldCountForLine(l.LineID)
		}
		out = append(out, AdminLine{LineID: l.LineID, Players: l.CurNum, Limit: l.MaxNum, Worlds: worlds})
	}
	return out
}

// AdminServices reports the links ctrl keeps.
func (s *Server) AdminServices() map[string]any {
	conn := func(c *ReconnectClient) any {
		if c == nil {
			return "off"
		}
		return c.Connected()
	}
	return map[string]any{
		"db":         conn(s.db),
		"billing":    conn(s.billing),
		"hestia":     conn(s.hestia),
		"central":    conn(s.central),
		"gates":      s.gates.Count(),
		"lines":      s.AdminLines(),
		"online":     s.roles.OnlineCount(),
		"robots":     s.robotCount(), // offline robots (server_status.go)
		"cluster":    s.cfg.ClusterID,
		"gs_debug":   s.GSDebugCommandsEnabled(),
		"central_cs": s.cfg.CentralCS,
	}
}

// AdminKickLine disconnects all online roles on lineID (or all lines when lineID == 0).
func (s *Server) AdminKickLine(lineID int32) (int, error) {
	list := s.roles.AllOnline()
	var targets []int64
	for _, o := range list {
		if lineID == 0 || o.LineID == lineID {
			targets = append(targets, o.RoleID)
		}
	}
	kicked := 0
	for _, id := range targets {
		err := s.AdminKick(id)
		if err == nil {
			kicked++
		} else if !errors.Is(err, errNotOnline) {
			return kicked, err
		}
	}
	return kicked, nil
}

var errNotOnline = errors.New("персонаж не в грі")

// AdminKick disconnects an online role (cause 33 = ERR_KICKOUT: the client shows its "logged in on another device"
// dialog and does not reconnect; it has no text of its own for a GM kick),
// clears it synchronously from ctrl, notifies its GS line via PlayerOffline, and
// blocks premature reconnects until GS acknowledges with PlayerOffline_Re.
func (s *Server) AdminKick(roleID int64) error {
	o, ok := s.roles.GetOnline(roleID)
	if !ok {
		return errNotOnline
	}
	if s.isRobotRole(roleID) { // offline_robot.go: may have no client
		if !s.robotKickout(roleID, kickCauseOtherDevice) {
			return errNotOnline
		}
		return nil
	}
	if s.gates.Get(o.GateSID) == nil {
		return fmt.Errorf("gate для персонажа %d недоступний", roleID)
	}
	removed, ok := s.roles.RemoveOnlineIf(roleID, func(cur *OnlineRole) bool {
		return cur.GateSID == o.GateSID && cur.UclientSid == o.UclientSid
	})
	if !ok {
		return errNotOnline
	}
	if len(removed.AccountID) > 0 {
		s.acct.RemoveIfMatch(removed.AccountID, removed.GateSID, removed.UclientSid)
	}
	// Mark offline-pending and kick GS BEFORE notifying the gate so a fast
	// auto-reconnect cannot race ahead of PlayerOffline_Re.
	s.finalizeRoleOffline(removed, kickCauseOtherDevice, true)
	if !s.gates.SendProtoToGate(removed.GateSID, uproto.TypeKickoutAccount, &uproto.KickoutAccount{
		Accountid:  removed.AccountID,
		UclientSid: removed.UclientSid,
		Cause:      kickCauseOtherDevice,
	}) {
		return fmt.Errorf("gate для персонажа %d недоступний", roleID)
	}
	return nil
}

// AdminAnnounce sends a chat line from "system" to everyone, or to one line
// (lineID > 0). Returns how many players it was addressed to.
func (s *Server) AdminAnnounce(text string, channel uint8, lineID int32) (int, error) {
	if text == "" {
		return 0, errors.New("порожній текст")
	}
	if channel == 0 {
		channel = ChatChannelSystem
	}
	msg := uproto.EncodeUTF16LE(text)
	if lineID <= 0 {
		if s.gates.Count() == 0 {
			return 0, errors.New("немає підключених gate")
		}
		s.gates.BroadcastProto(uproto.TypeChatBroadCast, &uproto.ChatBroadCast{
			Channel: channel,
			Msg:     msg,
		})
		return int(s.roles.OnlineCount()), nil
	}
	byGate := map[uint32][]uproto.Player{}
	for _, o := range s.roles.AllOnline() {
		if o.LineID == lineID {
			byGate[o.GateSID] = append(byGate[o.GateSID], uproto.Player{Roleid: o.RoleID, UclientSid: o.UclientSid})
		}
	}
	n := 0
	for gsid, players := range byGate {
		if s.gates.SendProtoToGate(gsid, uproto.TypeChatMultiCast, &uproto.ChatMultiCast{
			Playerlist: players,
			Channel:    channel,
			Msg:        msg,
		}) {
			n += len(players)
		}
	}
	return n, nil
}

// AdminApplyForbid is called after the admin saved a role's ban list. It
// refreshes ctrl's cached copy and applies the bans to a player in game:
// a login ban disconnects with a notice, a chat ban (or its removal) goes to the gate.
func (s *Server) AdminApplyForbid(roleID int64, list []uproto.RoleForbid) {
	s.roles.mu.Lock()
	if c := s.roles.cached[roleID]; c != nil {
		c.Info.Forbid = append([]uproto.RoleForbid(nil), list...)
	}
	s.roles.mu.Unlock()
	s.setLoadedRoleForbids(roleID, list) // forbid_manager.go

	o, ok := s.roles.GetOnline(roleID)
	if !ok {
		return
	}
	now := time.Now().Unix()
	if f, banned := activeForbid(list, ForbidLogin, now); banned {
		s.gates.SendProtoToGate(o.GateSID, uproto.TypeAnnounceForbidInfo, &uproto.AnnounceForbidInfo{
			AccountID:  o.AccountID,
			UclientSid: o.UclientSid,
			Forbid:     f,
			Disconnect: 1,
		})
		return
	}
	talk, muted := activeForbid(list, ForbidTalk, now)
	if !muted {
		talk = uproto.RoleForbid{Type: ForbidTalk} // Time 0 lifts the mute in the gate
	}
	s.gates.SendProtoToGate(o.GateSID, uproto.TypePlayerStatusNotify, &uproto.PlayerStatusNotify{
		Accountid:  o.AccountID,
		Roleid:     roleID,
		UclientSid: o.UclientSid,
		Flag:       1,
		Forbidchat: talk,
	})
}

// roleForbidList returns the cached ban list of a role.
func (s *Server) roleForbidList(roleID int64) []uproto.RoleForbid {
	s.roles.mu.RLock()
	defer s.roles.mu.RUnlock()
	if c := s.roles.cached[roleID]; c != nil {
		return append([]uproto.RoleForbid(nil), c.Info.Forbid...)
	}
	return s.loadedRoleForbids(roleID) // forbid_manager.go
}
