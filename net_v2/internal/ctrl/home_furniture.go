package ctrl

import (
	"log"
	"sort"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// home_furniture.go (2026-12-08): the furniture checks of the original ctrl
// HomeManager that home_decor.go skipped.
//
//   - FURNITURE_CONFIG (data_base): furniture_type, home_type (mask of the
//     indoor home types the furniture fits), buy_type, livable_point_required.
//     Special furniture = furniture_type 3..9 (IsSpecialFurniture): one of
//     each type is "on" (statu 1) per home.
//   - HomeInstanceInfo cache per owner (HomeManager +0x1d0): furniture by
//     index + the index of the active special furniture by type. Loaded when
//     the home instance is created (GetHomeInstanceInfo from
//     InstanceManager::OnInstanceCreate: DBHomeInstanceInfoGet, FillUpData),
//     dropped when the instance goes away, updated after each successful
//     buy / put / upgrade (UpdateFurnitureInfo / DelFurnitureInfo).
//
// net_v2 deviations: when the cache is missing (ctrl restarted while the home
// instance was open, or after GIndoorUpdate replaced the default special
// furniture) it is loaded on demand instead of being treated as empty, and a
// missing INDOOR_CONFIG gives 485 instead of a crash.

const (
	homeRetFurnNotMatch int32 = 495 // 0x1ef

	homeFurnBuyNeedLivable int32 = 3 // buy_type with livable_point_required
)

type homeFurnCfg struct {
	ftype      int32
	homeMask   int32
	buyType    int32
	livableReq int32
}

type homeFurnCache struct {
	furn    map[int32]uproto.FurnitureInfo
	special map[int32]int32 // furniture_type -> index of the active one
}

func isSpecialFurniture(ftype int32) bool { return ftype >= 3 && ftype <= 9 }

// homeFurnCfg is GetFurnitureConfig.
func (s *Server) homeFurnCfg(tid int32) (homeFurnCfg, bool) {
	d := s.decor()
	d.mu.Lock()
	if d.furnCfg == nil {
		d.mu.Unlock()
		cfg := map[int32]homeFurnCfg{}
		if el, err := s.elements(); err == nil && el != nil {
			eachRecord(el, "FURNITURE_CONFIG", func(r *gamedata.Record) {
				cfg[int32(r.ID)] = homeFurnCfg{ftype: recInt(r, "furniture_type"), homeMask: recInt(r, "home_type"),
					buyType: recInt(r, "buy_type"), livableReq: recInt(r, "livable_point_required")}
			})
			log.Printf("ctrl[home] %d furniture configs", len(cfg))
		} else {
			log.Printf("ctrl[home] no data_base for furniture configs: %v", err)
		}
		d.mu.Lock()
		if d.furnCfg == nil {
			d.furnCfg = cfg
		}
	}
	c, ok := d.furnCfg[tid]
	d.mu.Unlock()
	return c, ok
}

// homeSetFurnCfg is for tests.
func (s *Server) homeSetFurnCfg(cfg map[int32]homeFurnCfg) {
	d := s.decor()
	d.mu.Lock()
	d.furnCfg = cfg
	d.mu.Unlock()
}

// homeFurnFits is the home_type mask check against the house's indoor type.
func homeFurnFits(c homeFurnCfg, indoorHomeType int32) bool {
	return indoorHomeType >= 0 && indoorHomeType < 32 && (c.homeMask>>uint(indoorHomeType))&1 != 0
}

// homeHouseIndoor returns the owner's house and its INDOOR_CONFIG home type.
func (s *Server) homeHouseIndoor(owner int64) (k houseKey, hi uproto.HouseInfo, indoorType int32, hasHouse, hasIndoor bool) {
	m := s.ext.house
	m.mu.Lock()
	defer m.mu.Unlock()
	k, hasHouse = m.ownerIndex(owner)
	if !hasHouse {
		return
	}
	hi = m.houses[k]
	ind, ok := m.indoorCfg(hi.HomeType)
	return k, hi, ind.homeType, true, ok
}

// homeFurnLoad is GetHomeInstanceInfo: LockHomeInstance, DBHomeInstanceInfoGet,
// FillUpData, UnLockHomeInstance.
func (s *Server) homeFurnLoad(owner int64) bool {
	if owner <= 0 || !s.lockHomeInstance(owner) {
		return false
	}
	defer s.unlockHomeInstance(owner)
	var res uproto.DBHomeInstanceInfoGetRes
	if s.homeDBCall(uproto.TypeDBHomeInstanceInfoGet, &uproto.DBHomeInstanceInfoGetReq{Roleid: owner}, &res) != 0 || res.Retcode != 0 {
		log.Printf("ctrl[home] furniture load owner=%d ret=%d", owner, res.Retcode)
		return false
	}
	c := &homeFurnCache{furn: map[int32]uproto.FurnitureInfo{}, special: map[int32]int32{}}
	for _, p := range res.Info.FurnitureInfoMap {
		f := p.Val
		c.furn[f.Index] = f
		if cfg, ok := s.homeFurnCfg(f.Tid); ok && isSpecialFurniture(cfg.ftype) && f.Statu == 1 {
			c.special[cfg.ftype] = f.Index
		}
	}
	d := s.decor()
	d.mu.Lock()
	d.furn[owner] = c
	d.mu.Unlock()
	return true
}

func (s *Server) homeFurnDrop(owner int64) {
	d := s.decor()
	d.mu.Lock()
	delete(d.furn, owner)
	d.mu.Unlock()
}

// homeFurnEnsure loads the cache when it is missing (net_v2 deviation).
func (s *Server) homeFurnEnsure(owner int64) {
	d := s.decor()
	d.mu.Lock()
	_, ok := d.furn[owner]
	d.mu.Unlock()
	if !ok {
		s.homeFurnLoad(owner)
	}
}

// homeFurnUpdate is UpdateFurnitureInfo.
func (s *Server) homeFurnUpdate(owner int64, f uproto.FurnitureInfo) {
	cfg, hasCfg := s.homeFurnCfg(f.Tid)
	d := s.decor()
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.furn[owner]
	if c == nil {
		return
	}
	c.furn[f.Index] = f
	if hasCfg && isSpecialFurniture(cfg.ftype) && f.Statu == 1 {
		if old, ok := c.special[cfg.ftype]; ok && old != f.Index {
			if of, ok := c.furn[old]; ok {
				of.Statu = 0
				c.furn[old] = of
			}
		}
		c.special[cfg.ftype] = f.Index
	}
}

// homeFurnDel is DelFurnitureInfo.
func (s *Server) homeFurnDel(owner int64, index int32) {
	d := s.decor()
	d.mu.Lock()
	defer d.mu.Unlock()
	if c := d.furn[owner]; c != nil {
		delete(c.furn, index)
		for t, i := range c.special {
			if i == index {
				delete(c.special, t)
			}
		}
	}
}

// homeFurnList is GetFurnitureInfo (the whole list, by index).
func (s *Server) homeFurnList(owner int64) ([]uproto.FurnitureInfo, bool) {
	d := s.decor()
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.furn[owner]
	if c == nil {
		return nil, false
	}
	out := make([]uproto.FurnitureInfo, 0, len(c.furn))
	for _, f := range c.furn {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out, true
}

func (s *Server) homeFurnGet(owner int64, index int32) (uproto.FurnitureInfo, bool) {
	d := s.decor()
	d.mu.Lock()
	defer d.mu.Unlock()
	if c := d.furn[owner]; c != nil {
		f, ok := c.furn[index]
		return f, ok
	}
	return uproto.FurnitureInfo{}, false
}

func (s *Server) homeFurnSpecial(owner int64, ftype int32) (int32, bool) {
	d := s.decor()
	d.mu.Lock()
	defer d.mu.Unlock()
	if c := d.furn[owner]; c != nil {
		i, ok := c.special[ftype]
		return i, ok
	}
	return 0, false
}

// homeFurnBuyCheck is the config part of HomeFurnitureBuy::Handle. It returns
// the retcode and SpecialFurnitureIndex (active special furniture of the
// types being bought).
func (s *Server) homeFurnBuyCheck(owner int64, fs []uproto.FurnitureInfo) (int32, []int32) {
	_, hi, indoorType, hasHouse, hasIndoor := s.homeHouseIndoor(owner)
	if !hasHouse {
		return homeRetLocked, nil
	}
	if !hasIndoor {
		return homeRetNoConfig, nil
	}
	cfgs := make([]homeFurnCfg, len(fs))
	for i, f := range fs {
		c, ok := s.homeFurnCfg(f.Tid)
		if !ok || !homeFurnFits(c, indoorType) {
			return homeRetNoConfig, nil
		}
		if c.buyType == homeFurnBuyNeedLivable && float32(c.livableReq) > hi.LivableValue {
			log.Printf("ctrl[home] furniture buy owner=%d tid=%d livable_point not satisfied (%d > %.1f)", owner, f.Tid, c.livableReq, hi.LivableValue)
			return homeRetLocked, nil
		}
		cfgs[i] = c
	}
	s.homeFurnEnsure(owner)
	var special []int32
	for _, c := range cfgs {
		if !isSpecialFurniture(c.ftype) {
			continue
		}
		if idx, ok := s.homeFurnSpecial(owner, c.ftype); ok {
			special = append(special, idx)
		}
	}
	return 0, special
}

// homeFurnPutBuild is the check / list part of HomeFurniturePut::Handle.
// It returns the retcode and the list sent to the DB (the old active special
// furniture of a type is put back first with statu 0).
func (s *Server) homeFurnPutBuild(owner int64, fs []uproto.FurnitureInfo) (int32, []uproto.FurnitureInfo) {
	_, _, indoorType, hasHouse, hasIndoor := s.homeHouseIndoor(owner)
	if !hasHouse {
		return homeRetBadHouse, nil
	}
	if !hasIndoor {
		return homeRetNoConfig, nil
	}
	s.homeFurnEnsure(owner)
	var out []uproto.FurnitureInfo
	for _, f := range fs {
		c, ok := s.homeFurnCfg(f.Tid)
		special := ok && isSpecialFurniture(c.ftype)
		if !ok || !homeFurnFits(c, indoorType) || (special && f.Statu == 0) {
			return homeRetFurnNotMatch, out
		}
		cur, ok := s.homeFurnGet(owner, f.Index)
		if !ok || cur.Tid != f.Tid {
			log.Printf("ctrl[home] furniture put owner=%d index=%d tid=%d not match", owner, f.Index, f.Tid)
			return homeRetFurnNotMatch, out
		}
		if !special {
			out = append(out, f)
			continue
		}
		old, hasOld := s.homeFurnSpecial(owner, c.ftype)
		oldTid := int32(0)
		if hasOld {
			if of, ok := s.homeFurnGet(owner, old); ok {
				oldTid = of.Tid
			}
		}
		switch {
		case oldTid != 0 && f.Index != old:
			out = append(out, uproto.FurnitureInfo{Index: old, Tid: oldTid}, f)
		case oldTid != 0:
			out = append(out, f)
		default:
			log.Printf("ctrl[home] furniture put owner=%d type=%d has no active special furniture", owner, c.ftype)
			out = append(out, f)
		}
	}
	return 0, out
}

// homeFurnUpgradeCheck is the config part of HomeFurnitureUpgrade::Handle.
func (s *Server) homeFurnUpgradeCheck(owner int64, f uproto.FurnitureInfo) int32 {
	_, _, indoorType, hasHouse, hasIndoor := s.homeHouseIndoor(owner)
	if !hasHouse {
		return homeRetLocked
	}
	c, ok := s.homeFurnCfg(f.Tid)
	if !ok || !hasIndoor || !homeFurnFits(c, indoorType) {
		return homeRetNoConfig
	}
	s.homeFurnEnsure(owner)
	return 0
}
