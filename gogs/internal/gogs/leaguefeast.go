package gogs

import (
	"log"
)

// leaguefeast.go (2026-12-24): the banquet of a guild (gs LeagueBanquet,
// LeagueBanquetEventRegion), Saturday and Sunday 19:30-20:00.
//
//   - The table of a guild (leaguemine.go) switches the controller of a region of
//     type 4 on: only that guild may be there. The region gives its skill buff
//     (region.go) and every 15 seconds the experience of quest 706.
//   - A member donates 18 crystals (bound ones first), once or as often as he
//     likes: the banquet is one level higher for 18 (at most 100) and the quest
//     gives 1% more for each level above the first; half as much again when the
//     guild owns the map. The donor gets reputation and 1750 experience.
//   - Everybody there sees the crystals of the banquet and the donors (168).

const (
	s2cFeastInfo = 168
	feastDonors  = 50
	cdFeast      = 100000 // common data 0: 100000 + region = {i64 guild, i32 cash}

	cashFeast       = 26 // CASH_CHANGE_REASON
	expReasonDonate = 0x17

	errFeastPlace = 102
	errFeastLevel = 101
	errFeastCash  = 29
)

type warFeast struct {
	owner  int64
	luxury bool // the guild owns the map
	cash   int32
	gave   map[int64]int32
	top    []warScore // the donors, who gave most first
	dirty  bool
	last   *pktW
	beat   int
}

func (f *warFeast) level(c *warConf) int32 { return f.cash/c.feastCash + 1 }

// factor is what LeagueBanquet::OnReceiveTaskExp multiplies with.
func (f *warFeast) factor(c *warConf) float32 {
	v := float32(f.level(c)-1)*c.feastRatio + 1
	if f.luxury {
		v *= 1 + c.feastLuxury
	}
	return v
}

func (f *warFeast) packet() *pktW {
	w := newPkt(s2cFeastInfo).i32(f.cash).u16(uint16(len(f.top)))
	for _, x := range f.top {
		w.i64(x.id).i32(x.v)
	}
	return w
}

// feastBegin is LeagueBanquetEventRegion::OnActivate. Caller holds n.mu.
func (n *npcSystem) feastBegin(w *npcWorld, r *regionState, league int64) {
	f := &warFeast{owner: league, gave: map[int64]int32{}, dirty: true}
	r.feast = f
	if league == 0 {
		return
	}
	world, region := w.tid, r.g.id
	n.act(func(s *Server) {
		own := s.mapOwner(s.mapTid(world)) == league
		n.mu.Lock()
		f.luxury = own
		n.mu.Unlock()
		log.Printf("gogs: banquet of guild %d on map %d region %d, owner of the map: %v", league, s.mapTid(world), region, own)
		s.count("feast.begin")
	})
}

func (n *npcSystem) feastEnter(r *regionState, role int64, wp *warPlayer) {
	n.warTell(newPkt(s2cLeagueExp).u8(1).i64(wp.feastExp), role)
	n.warTell(r.feast.last, role)
	r.feast.dirty = true
}

func (n *npcSystem) feastBeat(r *regionState) {
	f := r.feast
	if f.beat%5 == 0 && f.dirty {
		f.dirty, f.last = false, f.packet()
		n.warTell(f.last, n.warWho(r, 0)...)
	}
	f.beat++
}

// feastDonate is C2S league_banquet_donate.
func (s *Server) feastDonate(p *Player) {
	n := s.npcs
	n.mu.Lock()
	c := n.warConf()
	at := func() (*regionState, int32) {
		wp := n.wars[p.RoleID]
		if wp == nil || wp.feast == nil || !wp.feast.on || wp.feast.feast.owner != wp.league {
			return nil, errFeastPlace
		}
		if wp.feast.feast.level(c) >= c.feastMax {
			return nil, errFeastLevel
		}
		return wp.feast, 0
	}
	r, code := at()
	n.mu.Unlock()
	if code == 0 && !s.useBothCash(p, c.feastCash, cashReason{typ: cashFeast, id: int64(r.g.id)}) {
		code = errFeastCash
	}
	if code != 0 {
		s.errorMessage(p, code)
		return
	}
	n.mu.Lock()
	f := r.feast
	f.cash += c.feastCash // paid: it counts, even if the last level came meanwhile
	f.gave[p.RoleID] += c.feastCash
	f.top = rankPut(f.top, p.RoleID, f.gave[p.RoleID], feastDonors)
	f.dirty = true
	owner, cash := f.owner, f.cash
	n.mu.Unlock()
	s.userData(cdFeast+r.g.id, (&skillW{}).i64(owner).i32(cash).b)
	s.repuAdd(p, c.feastRepu, c.feastRepuNum)
	s.repuAdd(p, 60, c.feastRepuNum)
	if s.combat != nil {
		s.combat.link.send(0x1B, (&skillW{}).i64(p.RoleID).i64(c.feastExp).u8(expReasonDonate).i32(r.g.id))
	}
	s.count("feast.donate")
	log.Printf("gogs: role %d gave %d crystals to the banquet of guild %d (%d)", p.RoleID, c.feastCash, owner, cash)
}
