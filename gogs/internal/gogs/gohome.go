package gogs

// gohome.go: C2S gohome (4), the button "back to town" of the settings; the
// client counts 5 s before it sends it.
//
// gs: refused on the cross server (error 3) -> PlayerImpl::GoHome: cooldown 15
// (error 0xa while it runs), 30 min, then World::GetGoHomePos and a LongJump;
// error 0x4e when the world has no such place. The place:
//   - general worlds: landing point 0 of world 4, on the island of the new
//     players (world 7) a fixed point of that island;
//   - a dungeon: its place of revival, the player stays inside;
//   - arenas, battlefields, homes and other copies: none.
//
// gs starts the cooldown before it looks for the place; here a refusal costs
// nothing.

import (
	"log"
	"time"

	"samnet/internal/gamedata"
)

const (
	cdGoHome       = 15 // client CT_BACK_TOWN
	goHomeCool     = 30 * time.Minute
	goHomeWorld    = 4
	goHomeNewWorld = 7
	errGoHomeCool  = 0xa
	errGoHomePlace = 0x4e
)

// goHomePos is World::GetGoHomePos.
func (s *Server) goHomePos(p *Player) (at place, ok bool) {
	v := s.world.snap(p)
	if inst := s.instOfKey(v.WorldTid); inst != nil {
		if inst.ladder != nil || inst.battle != nil || inst.camp != nil || inst.home != nil {
			return at, false
		}
		x, y, z, ok := s.instRebornPos(v.WorldTid, v.X, v.Z)
		return place{v.WorldTid, x, y, z, v.Dir}, ok
	}
	if v.WorldTid == goHomeNewWorld {
		return place{goHomeNewWorld, -91, 0.0022, 105, v.Dir}, true
	}
	if s.trans == nil {
		return at, false
	}
	tp, ok := gamedata.FindTransPoint(s.trans.points, goHomeWorld, 0)
	return place{goHomeWorld, tp.X, tp.Y, tp.Z, v.Dir}, ok
}

func (s *Server) goHome(p *Player) {
	refuse := func(code int32) {
		s.count("gohome.refused")
		s.errMsg(p, code)
	}
	if s.centralLine() {
		refuse(3)
		return
	}
	if s.combatCooldowns(p)[cdGoHome].at.After(time.Now()) {
		refuse(errGoHomeCool)
		return
	}
	if s.cmazeHeld(p) { // chaosmaze.go
		return
	}
	to, ok := s.goHomePos(p)
	if !ok || s.isDead(p) || s.flightOf(p.RoleID) != nil || s.cruising(p.RoleID) {
		refuse(errGoHomePlace)
		return
	}
	ms := int32(goHomeCool / time.Millisecond)
	if s.combat != nil {
		s.combat.recordCooldown(p.RoleID, cdGoHome, ms, time.Now())
	}
	s.sendCmd(p, "set_cooldown", map[string]any{"idx": int16(cdGoHome), "cdTime": ms})
	s.bindLeave(p)
	log.Printf("gogs: role %d goes back to town, world %d (%.1f, %.1f, %.1f)", p.RoleID, to.world, to.x, to.y, to.z)
	s.count("gohome.ok")
	was := s.world.snap(p).WorldTid
	s.validPos(to.world, to.x, to.y, to.z, func(y float32) { // exclusive.go
		if s.world.Get(p.RoleID) == p && s.world.snap(p).WorldTid == was {
			s.jumpTo(p, to.world, to.x, y, to.z, to.dir)
		}
	})
}
