package ctrl

import (
	"time"
)

// home_top.go (2026-12-07): livable top of the homes, intime top table 17
// (original HomeManager::UpdateHomeLivableTop / IntimeTopMgr::OnDeleteHome).
//
// Item: id = owner, value = livable (truncated), value2 = home type,
// show1 = HOME_CONFIG tid of the house, show2 = world, name / prof / gender of
// the house owner. Ranked by value, then value2 (HomeRankFunc). Updated when
// a house becomes owned, when livable changes (furniture, indoor change,
// debug) and for every owned house once the tops are loaded (InitHouseInfo
// waits for OnTopLoadEnd in the original); removed when the owner loses it.

const homeLivableTopID int32 = 17

// homeLivableTop is UpdateHomeLivableTop(pair, livable) for the house k.
func (s *Server) homeLivableTop(k houseKey, livable float32) {
	if s.tops == nil || k.world < homeWorldFirst || k.world > homeWorldLast || k.id < 0 || k.id >= homeHousesPerWorld {
		return
	}
	m := s.ext.house
	m.mu.Lock()
	hi, ok := m.houses[k]
	m.mu.Unlock()
	if !ok || hi.OwnerId <= 0 {
		return
	}
	cfg, ok := s.homeConfig(k.id)
	if !ok {
		return
	}
	s.tops.TryUpdateIntimeTop(homeLivableTopID, hi.OwnerId, int64(livable), int64(hi.HomeType), int64(cfg.tid), int64(k.world),
		append([]byte(nil), hi.OwnerName...), hi.Prof, hi.Gender, 0, nil)
}

// homeLivableTopOff is IntimeTopMgr::OnDeleteHome.
func (s *Server) homeLivableTopOff(owner int64) {
	if s.tops == nil || owner <= 0 {
		return
	}
	t := s.tops
	t.mu.Lock()
	if removeTopRole(t.intimeTables[homeLivableTopID], owner) {
		t.dirty[homeLivableTopID] = true
	}
	t.mu.Unlock()
}

// homeLivableTopInit puts every owned house into the top once the top tables
// are loaded (they load from the DB at the same time as the houses).
func (s *Server) homeLivableTopInit() {
	if s.tops == nil {
		return
	}
	for i := 0; i < 600; i++ {
		s.tops.mu.Lock()
		loaded := s.tops.loaded
		s.tops.mu.Unlock()
		if loaded {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	m := s.ext.house
	type item struct {
		k       houseKey
		livable float32
	}
	var owned []item
	m.mu.Lock()
	for k, hi := range m.houses {
		if hi.Statu == homeStatuOwned && hi.OwnerId > 0 {
			owned = append(owned, item{k, hi.LivableValue})
		}
	}
	m.mu.Unlock()
	for _, it := range owned {
		s.homeLivableTop(it.k, it.livable)
	}
}
