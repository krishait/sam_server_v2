package gogs

import (
	"log"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// changeline.go (2026-12-08): line switch out of the Go gs and the entry
// position of a switch in, after the first run on server 2 as line 6.
//
// Original gs (UENET::PlayerChangeLine::Handle -> player_change_line ->
// PlayerImpl::ChangePlayerGameServer -> RoleInfoWriteBack::OnPutRole ->
// GMSV::SendChangeLineRe): the player leaves the world, the role is saved
// and PlayerChangeLine_Re {0, role, sid, line, world_pos, world_tid, reason,
// aux} goes back to ctrl, which then sends PlayerLogin to the new line. The
// world_pos/world_tid are ctrl's own values echoed back (a manual line switch,
// reason 0, carries an empty position). aux = {i32 world_tid, f32 x,y,z} of
// the place the player leaves, written for the instance-enter reasons.
// Without the reply ctrl waits and the client only gets out by reconnecting.
//
// On login the original gs takes the position from the DB for login type 0
// and uses PlayerLogin's world/position only for the other types, fixing the
// height by the terrain (World::PlayerGetValidPos). The Go gs has no terrain,
// so a missing height is taken from the saved role when the world matches.

// changeLineAuxReasons are the PlayerChangeLine reasons whose reply carries
// the old place in aux_data (ctrl reads it for these, see world_instance.go).
var changeLineAuxReasons = map[int32]bool{2: true, 5: true, 8: true, 10: true, 12: true, 14: true,
	16: true, 19: true, 21: true, 23: true, 25: true, 29: true, 30: true}

// changeLineReply builds PlayerChangeLine_Re for a player leaving this line.
func changeLineReply(m *uproto.PlayerChangeLine, p *Player) *uproto.PlayerChangeLineRe {
	if p == nil {
		return changeLineReplyAt(m, nil)
	}
	return changeLineReplyAt(m, &place{p.WorldTid, p.X, p.Y, p.Z, p.Dir})
}

// changeLineReplyAt: the same with the place to write (outside of an instance).
func changeLineReplyAt(m *uproto.PlayerChangeLine, at *place) *uproto.PlayerChangeLineRe {
	re := &uproto.PlayerChangeLineRe{Roleid: m.Roleid, UclientSid: m.UclientSid, LineID: m.LineID,
		WorldPos: m.WorldPos, WorldTid: m.WorldTid, Reason: m.Reason}
	if at != nil && changeLineAuxReasons[m.Reason] {
		w := gnet.NewWriter(16)
		w.I32(at.world)
		w.F32(at.x)
		w.F32(at.y)
		w.F32(at.z)
		re.AuxData = w.Bytes()
	}
	return re
}

// handleChangeLine answers ctrl's PlayerChangeLine: leave (and save when
// save_roles is on), then PlayerChangeLine_Re.
func (s *Server) handleChangeLine(m *uproto.PlayerChangeLine) {
	p := s.world.Get(m.Roleid)
	var at *place
	if p != nil {
		sp := s.savePlace(p) // instance.go: from an instance the way back is written
		at = &sp
	}
	re := changeLineReplyAt(m, at)
	if p == nil {
		log.Printf("gogs: change line role=%d: not on this line", m.Roleid)
	} else {
		if m.UclientSid == 0 {
			re.UclientSid = p.UclientSid
		}
		if m.LineID == s.cfg.LineID { // instance.go: in or out of an instance on this line
			s.ladderOut(p)        // ladder.go
			s.mazeOut(p)          // maze.go
			s.syncClose(p.RoleID) // mail.go
			s.instStashHandoff(p)
		}
		s.leave(m.Roleid)
	}
	log.Printf("gogs: role %d changes line to %d (world %d, reason %d)", m.Roleid, m.LineID, m.WorldTid, m.Reason)
	_ = s.ctrl.send(uproto.TypePlayerChangeLineRe, re)
}

// loginPlace picks where a logging-in player appears: the saved role for
// login type 0 (fresh login and manual line switch), PlayerLogin's place for
// the others. A zero position falls back to the saved one; a zero height
// takes the saved height when the world is the saved world.
func loginPlace(d *uproto.RoleDetail, m *uproto.PlayerLogin) (world int32, x, y, z float32, from string) {
	world, x, y, z, from = d.WorldTid, d.Posx, d.Posy, d.Posz, "db"
	if m.LoginType == 0 || m.WorldTid == 0 {
		return
	}
	if m.X == 0 && m.Y == 0 && m.Z == 0 {
		if m.WorldTid != d.WorldTid {
			world, x, y, z, from = m.WorldTid, 0, 0, 0, "ctrl world, no position"
		}
		return
	}
	world, x, y, z, from = m.WorldTid, m.X, m.Y, m.Z, "ctrl"
	if y == 0 && world == d.WorldTid && d.Posy != 0 {
		y, from = d.Posy, "ctrl, db height"
	}
	return
}
