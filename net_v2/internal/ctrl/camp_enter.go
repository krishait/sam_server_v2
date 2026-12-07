package ctrl

import (
	"bytes"
	"log"
	"time"

	"samnet/internal/uproto"
)

// commonCmdEnterCampInst is g2c_enter_camp_instance (GS -> ctrl): {p1_64 role, p1 camp}.
const commonCmdEnterCampInst int32 = 20

// sendPlayerEnterCamp is CampManager::SendPlayerEnterCamp: the GS asks to take
// the player into the camp battle map. The source ctrl only forwards
// PlayerEnterCamp to the central ctrl (CampInstanceManager there picks or
// creates the camp instance and answers PlayerEnterCamp_Re, then moves the
// player across with ChangeCS). Without a central link the original just logs.
func (s *Server) sendPlayerEnterCamp(roleID int64, campID uint8) {
	o, ok := s.roles.GetOnline(roleID)
	if !ok {
		return
	}
	if s.central == nil || !s.CanCross() {
		log.Printf("ctrl[camp] enter camp role=%d camp=%d: no central link", roleID, campID)
		return
	}
	if campID != 1 && campID != 2 {
		return
	}
	msg := &uproto.PlayerEnterCamp{
		Roleid:    roleID,
		Camp:      campID,
		ClusterID: s.cfg.ClusterID,
		Accountid: bytes.Clone(o.AccountID),
		Level:     o.Level,
	}
	s.roles.mu.RLock()
	if c := s.roles.cached[roleID]; c != nil {
		msg.FightValue = uint32(c.Info.FightValue)
		if len(msg.Accountid) == 0 {
			msg.Accountid = bytes.Clone(c.AccountID)
		}
	}
	s.roles.mu.RUnlock()
	log.Printf("ctrl[camp] enter camp role=%d camp=%d -> central", roleID, campID)
	_ = s.central.SendProto(uproto.TypePlayerEnterCamp, msg)
}

// leagueBoom is League::GetBoom: the summed fight value of members above level
// 49 that were active in the last 14 days (0x127500 s). The central uses it
// to balance the two camps.
func (c *CampManager) leagueBoom(li uproto.LeagueInfo) int32 {
	now := time.Now().Unix()
	var sum uint32
	for _, m := range li.Members {
		if m.Level <= 49 {
			continue
		}
		online := false
		if c.srv != nil && c.srv.roles != nil {
			_, online = c.srv.roles.GetOnline(m.Roleid)
		}
		if !online && now-m.OfflineTime > 0x127500 {
			continue
		}
		sum += m.FightValue
	}
	return int32(sum)
}
