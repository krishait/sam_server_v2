package gogs

import (
	"log"

	"samnet/internal/uproto"
)

// prof.go: another profession (C2S switch_prof 197 {u8 prof, u8 branch, u8
// gender}). PlayerImpl::SwitchProf runs in growthhost: it turns the equipment,
// the looks and the skills into those of the new profession and takes the
// item. Then the player leaves to the choice of the role, as in gs
// (PlayerLogout(1)), so that all comes in anew.

const (
	errProfFight    = 0xdb
	errProfInstance = 0x11e
	errProfTeam     = 0x122
)

func (s *Server) handleProfCmd(p *Player, name string, data []byte) bool {
	if name != "switch_prof" {
		return false
	}
	switch {
	case s.growth == nil || p.info == nil:
		s.count("growth.off")
	case s.teamOf(p.RoleID) != 0:
		s.errMsg(p, errProfTeam)
	case s.instOfKey(s.world.snap(p).WorldTid) != nil:
		s.errMsg(p, errProfInstance)
	case s.fighting(p):
		s.errMsg(p, errProfFight)
	default:
		was := p.Prof
		s.growCmd(p, name, data, growCommands[name])
		if p.Prof != was {
			s.syncRoleData(p)
			s.count("prof.switched")
			s.logout(p)
		}
	}
	return true
}

// profTake takes the profession and the gender from an answer of growthhost.
func (s *Server) profTake(p *Player, before, after *roleData) (skills bool) {
	if before.Detail.Prof == after.Detail.Prof && before.Gender == after.Gender {
		return false
	}
	s.world.mu.Lock()
	p.Prof, p.Gender = after.Detail.Prof, after.Gender
	p.info.Gender, p.info.Detail.Prof = after.Gender, after.Detail.Prof
	s.world.mu.Unlock()
	log.Printf("gogs: role %d: profession %d -> %d, gender %d", p.RoleID, before.Detail.Prof, after.Detail.Prof, after.Gender)
	return true
}

// logout is PlayerImpl::Logout(1): the role is saved and the client goes back
// to the choice of the role.
func (s *Server) logout(p *Player) {
	at := s.world.snap(p)
	m := &uproto.PlayerLogout{Result: 1, Roleid: p.RoleID, GateID: p.GateID, UclientSid: p.UclientSid,
		WorldTid: s.mapTid(at.WorldTid), X: at.X, Y: at.Y, Z: at.Z}
	go func() {
		s.leave(p.RoleID)
		if err := s.ctrl.send(uproto.TypePlayerLogout, m); err != nil {
			log.Printf("gogs: role %d: logout not sent: %v", p.RoleID, err)
		}
	}()
}
