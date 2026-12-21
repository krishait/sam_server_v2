package gogs

// Back into an instance after a lost connection (DYNAMIC_INSTANCE_CONFIG
// 0x168). ctrl (PlayerLogin::DoLogin) sends a role whose instance is still
// open to its line with login type 0x12 (its own instance) or 1 (its team's),
// the world is the instance id; gs do_login takes it to the place where it was.
//
// An empty instance waits for that (InstanceWorldImpl::RunTick, once a
// second): a personal one 90 s when the template allows the way back, else 1 s;
// a team's one see typ1Empty. Leaving it or logging out (not a lost connection)
// is InsertInitativeLeavePlayer: a personal instance then closes at once.

import "samnet/internal/uproto"

const (
	loginResumeTeam   = 1
	loginResumeSingle = 0x12
	instResumeSecs    = 90
)

func instResumeLogin(loginType uint8) bool {
	return loginType == loginResumeTeam || loginType == loginResumeSingle
}

// instDrop notes, before leave, that the client of a role went away.
func (s *Server) instDrop(role int64, logout bool) {
	p := s.world.Get(role)
	if p == nil {
		return
	}
	v := s.world.snap(p)
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	inst := st.in[role]
	if inst == nil {
		return
	}
	pl := inst.players[role]
	if pl == nil || pl.leaving > 0 || pl.enterErr != 0 || v.WorldTid != inst.key {
		return
	}
	inst.last[role] = place{v.WorldTid, v.X, v.Y, v.Z, v.Dir}
	if logout && inst.orig[role] {
		inst.left[role] = true
	}
}

// mayResume: the checks of do_login. Caller holds st.mu.
func (inst *instWorld) mayResume(role, team int64) bool {
	if !inst.t.resume || !inst.orig[role] {
		return false
	}
	return inst.team == 0 || inst.team == team
}

// personalEmpty: a second without players in a personal instance. Caller holds
// st.mu.
func (inst *instWorld) personalEmpty() {
	inst.empty++
	if inst.status == instStatusOpen {
		if len(inst.left) == 0 && inst.t.resume && inst.empty < instResumeSecs {
			return
		}
		inst.result = instResultEmpty
	}
	inst.readyClose()
	inst.timeout = 0
}

// instWayBack: ctrl keeps the place before the instance only as long as the
// role is online, so after a new login gogs tells where to go.
func (s *Server) instWayBack(role int64, inst *instWorld, m *uproto.InstanceLeave) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if pl := inst.players[role]; pl != nil && pl.resumed && pl.back.world > 0 {
		m.TargetLineID = s.cfg.LineID
		m.WorldTid, m.Posx, m.Posy, m.Posz = pl.back.world, pl.back.x, pl.back.y, pl.back.z
	}
}
