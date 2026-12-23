package gogs

import (
	"log"
	"math"
	"math/rand"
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

// ---- what a killed player loses

const (
	dropTypeDeath = 4     // player_drop_item
	islandItem    = 0x688 // WorldExtraDropItemOnDeath
	islandWorld   = 0x11
)

// pkDrop: a player killed by another one drops something for the killer:
// PlayerImpl::DropItemOnDeath (with a PK value: a tenth of one stack of a
// random backpack, unbound and of a kind that may drop) and
// WorldExtraDropItemOnDeath (purgatory island and world 17: item 1672, by the
// levels of the two).
func (s *Server) pkDrop(p *Player, killer int64) {
	k := s.world.Get(killer)
	if k == nil || k == p {
		return
	}
	b := s.bagOf(p)
	may := func(it *invItem) bool { return it != nil && it.count > 0 && it.proc&procBind2 == 0 }
	if pkValue(s.detailOf(p).PkValue) > 0 {
		loc := uint8(rand.Intn(3))
		b.mu.Lock()
		var l []int
		for i, it := range b.inv[loc].slots {
			if may(it) && it.proc&procDeathDrop != 0 {
				l = append(l, i)
			}
		}
		b.mu.Unlock()
		if len(l) > 0 {
			i := l[rand.Intn(len(l))]
			s.pkDropItem(p, killer, loc, i, func(n int64) int64 { return int64(float32(n)*0.1 + 1) })
		}
	}
	world := s.mapTid(s.world.snap(p).WorldTid)
	if world != 9 && world != 0x34 && world != 0x35 && world != islandWorld {
		return
	}
	part, d := float32(0), int(k.Level)-int(p.Level)
	switch {
	case d < -100 || d >= 20:
	case d < -10:
		part = 0.2
	case d < 0:
		part = 0.15
	case d < 10:
		part = 0.1
	default:
		part = 0.05
	}
	b.mu.Lock()
	left := int64(math.Ceil(float64(float32(b.itemCount(islandItem)) * part)))
	slots := len(b.inv[invNormal].slots)
	b.mu.Unlock()
	for i := 0; i < slots && left > 0; i++ {
		b.mu.Lock()
		it := b.inv[invNormal].slots[i]
		ok := may(it) && it.tid == islandItem
		b.mu.Unlock()
		if ok {
			left -= s.pkDropItem(p, killer, invNormal, i, func(n int64) int64 { return min(n, left) })
		}
	}
}

// pkDropItem is PlayerImpl::ItemDropOnDeath: how many of a slot go to the
// ground.
func (s *Server) pkDropItem(p *Player, killer int64, loc uint8, idx int, count func(have int64) int64) int64 {
	b := s.bagOf(p)
	b.mu.Lock()
	it := b.inv[loc].slots[idx]
	if it == nil {
		b.mu.Unlock()
		return 0
	}
	n := min(count(it.count), it.count)
	out := it.clone()
	out.count, out.mall = n, 0
	it.count -= n
	it.mall = min(it.mall, it.count)
	if it.count == 0 {
		b.inv[loc].slots[idx] = nil
	}
	b.dirty = true
	b.mu.Unlock()
	s.invSend(p, newPkt(s2cDropItem).u8(loc).u16(uint16(idx)).u16(uint16(n)).i32(out.tid).u8(dropTypeDeath).i64(0))
	m := &matter{owner: killer, item: out, loc: loc, delay: time.Second}
	v := s.world.snap(p)
	m.world, m.x, m.y, m.z = v.WorldTid, v.X, v.Y, v.Z
	if t := s.tmpl(out.tid); t != nil {
		m.quality = uint8(t.qual)
		if t.qual >= 2 && t.qual <= 5 {
			m.delay = max(time.Duration(s.bags.pick[min(t.qual, 4)-2])*time.Second, time.Second)
		}
	}
	s.addMatter(m)
	log.Printf("gogs: role %d killed by %d drops %d of item %d", p.RoleID, killer, n, out.tid)
	s.count("pk.drop")
	return n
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
