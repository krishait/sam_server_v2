package query

import (
	"sort"
	"strings"
	"sync"

	"samnet/internal/uproto"
)

type Engine struct {
	mu                 sync.RWMutex
	pageSize           int
	ready              bool
	auctions           map[uint32]uproto.AuctionDetail
	itemNames          map[uint32]string
	itemNamesLow       map[uint32]string
	itemMeta           map[uint32]ItemMeta
	sellerNames        map[int64]string
	onePriceLimitRoles map[int64]bool
	accPriceLimitRoles map[int64]bool
}

func NewEngine(pageSize int) *Engine {
	if pageSize <= 0 {
		pageSize = 18
	}
	return &Engine{
		pageSize:           pageSize,
		auctions:           make(map[uint32]uproto.AuctionDetail),
		itemNames:          make(map[uint32]string),
		itemNamesLow:       make(map[uint32]string),
		itemMeta:           make(map[uint32]ItemMeta),
		sellerNames:        make(map[int64]string),
		onePriceLimitRoles: make(map[int64]bool),
		accPriceLimitRoles: make(map[int64]bool),
	}
}

func (e *Engine) SetItemNames(m map[uint32]string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.itemNames = make(map[uint32]string, len(m))
	e.itemNamesLow = make(map[uint32]string, len(m))
	for id, nm := range m {
		e.itemNames[id] = nm
		e.itemNamesLow[id] = strings.ToLower(nm)
	}
}

func (e *Engine) SetItemMeta(m map[uint32]ItemMeta) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.itemMeta = m
}

func (e *Engine) InitAuctionObjs(list []uproto.AuctionDetail, finished bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := range list {
		d := list[i]
		e.auctions[d.Info.AuctionId] = d
		if len(d.Info.RoleName) > 0 {
			e.sellerNames[d.Info.Roleid] = uproto.DecodeUTF16LE(d.Info.RoleName)
		}
	}
	if finished {
		e.ready = true
	}
}

func (e *Engine) AddAuction(d uproto.AuctionDetail) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.auctions[d.Info.AuctionId] = d
	if len(d.Info.RoleName) > 0 {
		e.sellerNames[d.Info.Roleid] = uproto.DecodeUTF16LE(d.Info.RoleName)
	}
}

func (e *Engine) RmvAuction(d uproto.AuctionDetail) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.auctions, d.Info.AuctionId)
}

func (e *Engine) ClearAccLimit() {
	e.mu.Lock()
	defer e.mu.Unlock()
	clear(e.accPriceLimitRoles)
}

func (e *Engine) UpdateRoleLimits(roles []int64, opType uint8) {
	e.mu.Lock()
	defer e.mu.Unlock()
	switch opType {
	case 0:
		for _, r := range roles {
			e.accPriceLimitRoles[r] = true
		}
	case 1:
		for _, r := range roles {
			e.onePriceLimitRoles[r] = true
		}
	case 2:
		for _, r := range roles {
			delete(e.onePriceLimitRoles, r)
		}
	}
}

func (e *Engine) isLimitRoleLocked(rid int64) bool {
	return e.onePriceLimitRoles[rid] || e.accPriceLimitRoles[rid]
}

func (e *Engine) filterMatchLocked(d *uproto.AuctionDetail, substrLow string, fi uproto.AuctionFilterInfo, roleSet map[int64]bool) bool {
	if len(roleSet) > 0 && !roleSet[d.Info.Roleid] {
		return false
	}
	if substrLow != "" {
		nm := e.itemNamesLow[d.Info.ItemId]
		if !strings.Contains(nm, substrLow) {
			return false
		}
	}
	if meta, ok := e.itemMeta[d.Info.ItemId]; ok {
		if fi.ItemLevelU > 0 && (meta.UseLevel < uint16(fi.ItemLevelL) || meta.UseLevel > uint16(fi.ItemLevelU)) {
			return false
		}
		if fi.ItemQualityU > 0 && (meta.Quality < fi.ItemQualityL || meta.Quality > fi.ItemQualityU) {
			return false
		}
		if fi.ItemClass0 != 0 && fi.ItemClass0 != 255 && meta.Class0 != fi.ItemClass0 {
			return false
		}
		if fi.ItemClass1 != 0 && fi.ItemClass1 != 255 && meta.Class1 != fi.ItemClass1 {
			return false
		}
		if fi.ItemClass2 != 0 && fi.ItemClass2 != 255 && meta.Class2 != fi.ItemClass2 {
			return false
		}
	}
	return true
}

func cmpUint(a, b uint32, mode uint8) int {
	if a == b {
		return 0
	}
	// mode == 1: ascending; mode == 2 (or else): descending
	if mode == 1 {
		if a < b {
			return -1
		}
		return 1
	}
	if a > b {
		return -1
	}
	return 1
}

func (e *Engine) sortAuctionsLocked(list []uproto.AuctionDetail, st uproto.AuctionSortType, prio uint8) {
	if st.PriceSort == 0 && st.QualitySort == 0 && st.LevelSort == 0 {
		sort.Slice(list, func(i, j int) bool {
			return list[i].Info.AuctionId < list[j].Info.AuctionId
		})
		return
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := &list[i], &list[j]
		ma := e.itemMeta[a.Info.ItemId]
		mb := e.itemMeta[b.Info.ItemId]
		checkPrice := func() int {
			if st.PriceSort == 0 {
				return 0
			}
			return cmpUint(a.Info.Price, b.Info.Price, st.PriceSort)
		}
		checkQuality := func() int {
			if st.QualitySort == 0 {
				return 0
			}
			return cmpUint(uint32(ma.Quality), uint32(mb.Quality), st.QualitySort)
		}
		checkLevel := func() int {
			if st.LevelSort == 0 {
				return 0
			}
			return cmpUint(uint32(ma.UseLevel), uint32(mb.UseLevel), st.LevelSort)
		}
		var order [3]func() int
		switch prio {
		case 1:
			order = [3]func() int{checkQuality, checkLevel, checkPrice}
		case 2:
			order = [3]func() int{checkLevel, checkQuality, checkPrice}
		default:
			order = [3]func() int{checkPrice, checkQuality, checkLevel}
		}
		for _, fn := range order {
			if c := fn(); c != 0 {
				return c < 0
			}
		}
		return a.Info.AuctionId < b.Info.AuctionId
	})
}

// QueryAuctions handles normal list (and item search filter_mask & 0x01) returning sorted matching auctions + page slice.
func (e *Engine) QueryAuctions(req *uproto.QueryAuctionListWithFilters) (ids []uint32, details []uproto.AuctionDetail, total int) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	substrLow := strings.ToLower(strings.TrimSpace(uproto.DecodeUTF16LE(req.FilterNamesubstr)))
	var roleSet map[int64]bool
	if len(req.FilterRoles) > 0 {
		roleSet = make(map[int64]bool, len(req.FilterRoles))
		for _, r := range req.FilterRoles {
			roleSet[r] = true
		}
	}

	matched := make([]uproto.AuctionDetail, 0, len(e.auctions))
	for _, d := range e.auctions {
		if e.isLimitRoleLocked(d.Info.Roleid) {
			continue
		}
		if e.filterMatchLocked(&d, substrLow, req.FilterInfo, roleSet) {
			matched = append(matched, d)
		}
	}
	e.sortAuctionsLocked(matched, req.SortType, req.SortPriority)
	total = len(matched)

	begin := int(req.Begin)
	if begin < 0 || begin >= total {
		return nil, nil, total
	}
	end := min(total, begin+e.pageSize)
	page := matched[begin:end]
	ids = make([]uint32, len(page))
	for i := range page {
		ids[i] = page[i].Info.AuctionId
	}
	return ids, page, total
}

// QuerySellers handles seller-name search (filter_mask & 0x80) returning matching seller role IDs.
func (e *Engine) QuerySellers(req *uproto.QueryAuctionListWithFilters) (ids []int64, total int) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	substrLow := strings.ToLower(strings.TrimSpace(uproto.DecodeUTF16LE(req.FilterNamesubstr)))
	seen := make(map[int64]bool)
	for _, d := range e.auctions {
		if e.isLimitRoleLocked(d.Info.Roleid) || seen[d.Info.Roleid] {
			continue
		}
		sName := strings.ToLower(e.sellerNames[d.Info.Roleid])
		if substrLow == "" || strings.Contains(sName, substrLow) {
			seen[d.Info.Roleid] = true
			ids = append(ids, d.Info.Roleid)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	total = len(ids)
	begin := int(req.Begin)
	if begin < 0 || begin >= total {
		return nil, total
	}
	end := min(total, begin+e.pageSize)
	return ids[begin:end], total
}

func (e *Engine) Stats() map[string]any {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return map[string]any{
		"ready":                 e.ready,
		"auctions_count":        len(e.auctions),
		"loaded_item_names":     len(e.itemNames),
		"loaded_item_meta":      len(e.itemMeta),
		"one_price_limit_roles": len(e.onePriceLimitRoles),
		"acc_price_limit_roles": len(e.accPriceLimitRoles),
	}
}
