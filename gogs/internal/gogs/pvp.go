package gogs

import (
	"log"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// pvp.go: fights between players. The rules of a hit are in skillhost
// (pvp.cpp); the chosen mode and the PK value belong to the role and are
// changed by the player code of gs in growthhost (player_set_force_attack,
// reset_pkvalue, PlayerPK::OnKillPlayer, 6 points less each second).

const (
	statePvpCombat = uint64(0x10)
	stateInvader   = uint64(0x40)
	statePkLevel   = uint64(0x80)

	pkPoint = 3600 // PlayerPK::PointToValue

	pkEvState = 1 // skillhost 0x9D
	pkEvKill  = 2
)

type pkMark struct {
	bits  uint64
	until time.Time // the invader mark
}

type pkState struct {
	mu sync.Mutex
	m  map[int64]pkMark
}

// pkKey is what skillhost has to know of the role.
type pkKey struct {
	mode  uint8
	value int32
}

func pkValue(points uint32) int32 {
	if int32(points) <= 0 {
		return 0
	}
	return int32((points + pkPoint - 1) / pkPoint)
}

func pkOf(d *uproto.RoleDetail) pkKey { return pkKey{d.SkillForceAttack, pkValue(d.PkValue)} }

// pkLevel is PlayerPK::GetLevel.
func pkLevel(points uint32) uint8 {
	v := pkValue(points)
	for l, top := range []int32{0, 1, 4, 10, 15, 20} {
		if v <= top {
			return uint8(l)
		}
	}
	return 6
}

func (s *Server) pkMarkOf(role int64) pkMark {
	s.pk.mu.Lock()
	defer s.pk.mu.Unlock()
	return s.pk.m[role]
}

// pkBits are the marks in the state of the role other clients get.
func (s *Server) pkBits(p *Player) uint64 {
	v := s.pkMarkOf(p.RoleID).bits
	if p.info != nil && pkLevel(s.detailOf(p).PkValue) > 0 {
		v |= statePkLevel
	}
	return v
}

// pkSend is skillhost op 0x20 {i64 role, i8 mode, i32 PK value, i64 league,
// i32 seconds left as an invader, u8 1: just came to the line}.
func (s *Server) pkSend(p *Player, came bool) {
	if s.combat == nil || p.info == nil || !s.combat.link.up() {
		return
	}
	d := s.detailOf(p)
	k := pkOf(d)
	left := int32(0)
	if came {
		left = int32(d.InvaderCounter)
	} else if m := s.pkMarkOf(p.RoleID); m.bits&stateInvader != 0 {
		left = int32(time.Until(m.until) / time.Second)
	}
	s.combat.link.send(0x20, (&skillW{}).i64(p.RoleID).u8(k.mode).i32(k.value).i64(p.info.LeagueId).i32(left).u8(uint8(b2i(came))))
}

// onPK is skillhost frame 0x9D {i64 role, u8 what, i64 arg, i32 value}.
func (s *Server) onPK(r *skillR) {
	role, what, arg, v := r.i64(), r.u8(), r.i64(), r.i32()
	if r.bad {
		return
	}
	p := s.world.Get(role)
	if p == nil {
		return
	}
	switch what {
	case pkEvState: // arg: the marks, v: seconds left as an invader
		s.pk.mu.Lock()
		if arg == 0 {
			delete(s.pk.m, role)
		} else {
			if s.pk.m == nil {
				s.pk.m = map[int64]pkMark{}
			}
			s.pk.m[role] = pkMark{uint64(arg), time.Now().Add(time.Duration(v) * time.Second)}
		}
		s.pk.mu.Unlock()
	case pkEvKill: // killed arg, a player without a mark; v: its PK value
		log.Printf("gogs: role %d killed the player %d, its PK value grows", role, arg)
		s.growCall(p, "PK kill", growStep{kind: 1, data: (&skillW{}).u8(4).i32(v).b})
	}
}

// pkKilled: a player killed another one (PlayerImpl::OnDeath): the killer
// goes to the enemies of the friend list.
func (s *Server) pkKilled(p *Player, killer int64) {
	if killer == 0 || killer == p.RoleID || isNPCID(killer) || s.world.Get(killer) == nil {
		return
	}
	if err := s.ctrl.send(uproto.TypeAddEnemy, &uproto.AddEnemy{SrcRoleid: p.RoleID, DstRoleid: killer}); err != nil {
		log.Printf("gogs: enemy %d of role %d: %v", killer, p.RoleID, err)
	}
}

func (s *Server) pkSave(p *Player, v *roleData) {
	left := time.Duration(0)
	if m := s.pkMarkOf(p.RoleID); m.bits&stateInvader != 0 {
		left = max(time.Until(m.until), 0)
	}
	v.Detail.InvaderCounter = uint32(left / time.Second)
}

func (s *Server) pkLeave(role int64) {
	s.pk.mu.Lock()
	delete(s.pk.m, role)
	s.pk.mu.Unlock()
}
