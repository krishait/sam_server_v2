package gogs

import (
	"encoding/binary"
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
func (s *Server) logout(p *Player) { s.logoutWith(p, 1) }

// logoutWith is PlayerImpl::PlayerLogout(typ): saves the role outside an
// instance, notifies instDrop, leaves the world, and sends PlayerLogout to ctrl.
// Result 0 returns the client to role select; Result 1 closes the session.
func (s *Server) logoutWith(p *Player, typ int32) {
	at := s.savePlace(p)
	m := &uproto.PlayerLogout{Result: typ, Roleid: p.RoleID, GateID: p.GateID, UclientSid: p.UclientSid,
		WorldTid: s.mapTid(at.world), X: at.x, Y: at.y, Z: at.z}
	go func() {
		s.instDrop(p.RoleID, true)
		s.leave(p.RoleID)
		if err := s.ctrl.send(uproto.TypePlayerLogout, m); err != nil {
			log.Printf("gogs: role %d: logout not sent: %v", p.RoleID, err)
		}
	}()
}

// handleLogout is C2S logout (id 0, 4 bytes: u16 cmd + i16 logout_type).
func (s *Server) handleLogout(p *Player, data []byte) {
	if len(data) != 4 || s.centralLine() {
		s.errMsg(p, 3)
		return
	}
	typ := int32(int16(binary.LittleEndian.Uint16(data[2:])))
	if typ < 0 || s.fighting(p) {
		s.errMsg(p, 5)
		return
	}
	log.Printf("gogs: role %d logout (type %d)", p.RoleID, typ)
	s.logoutWith(p, typ)
}
