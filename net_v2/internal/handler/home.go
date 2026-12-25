package handler

import (
	"encoding/binary"
	"math"
	"sort"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// home.go (2026-12-07): the home ("Садиба") RPCs of the original gamedb.
// Tables: "house" key = world_id<<32 | house_id (two big-endian int32,
// HouseInfo), "homeinstance" key = owner roleid (HomeInstance).
// The livable value and comfort level use the home part of DBTemplRegister
// that ctrl sends at connect (DBManager::GetHouseLivablePoint,
// GetIndoorLivablePoint, GetComfortCoefficient, CalcLivableValue).

const (
	homeRetNotFound int32 = 51 // 0x33
)

func houseKey(world, id int32) []byte {
	k := make([]byte, 8)
	binary.BigEndian.PutUint32(k[0:4], uint32(world))
	binary.BigEndian.PutUint32(k[4:8], uint32(id))
	return k
}

func getHouse(tx *store.Tx, world, id int32) (uproto.HouseInfo, bool) {
	var hi uproto.HouseInfo
	raw, ok, err := tx.Get("house", houseKey(world, id))
	if err != nil || !ok || decodeMsg(raw, &hi) != nil {
		return hi, false
	}
	return hi, true
}

func putHouse(tx *store.Tx, world int32, hi *uproto.HouseInfo) error {
	return tx.Put("house", houseKey(world, hi.Id), encodeMsg(hi))
}

func getHomeInstance(tx *store.Tx, roleID int64) (uproto.HomeInstance, bool) {
	var hi uproto.HomeInstance
	raw, ok, err := tx.Get("homeinstance", uproto.KeyI64(roleID))
	if err != nil || !ok || decodeMsg(raw, &hi) != nil {
		return hi, false
	}
	return hi, true
}

func putHomeInstance(tx *store.Tx, roleID int64, hi *uproto.HomeInstance) error {
	return tx.Put("homeinstance", uproto.KeyI64(roleID), encodeMsg(hi))
}

// homeCalc is the DBManager view of the home template.
type homeCalc struct {
	landmark  map[int32]uproto.LandMarkInfo
	indoor    []uproto.IndoorConfig
	livable   map[int32]int32 // furniture tid -> livable
	area      map[int32]int32 // furniture tid -> put area
	suites    []uproto.Pair_uint32_FurnitureSuiteConfig
	comfort   []uproto.HomeComfortConfig // ascending condition
	livableLv []uproto.Pair_int32_LivableConfig
	storeMax  int32
}

// roleHomeState fills the home part of GetRole: the livable value (quests,
// vitality of the furniture), whether there is a maid and whether the
// upkeep of the home is not paid.
func roleHomeState(tx *store.Tx, roleID int64, g *uproto.GameRoleInfo) {
	hi, ok := getHomeInstance(tx, roleID)
	if !ok {
		return
	}
	if len(hi.MaidInfoMap) > 0 {
		g.IsHaveMaid = 1
	}
	if house, ok := getHouse(tx, hi.WorldId, hi.HouseId); ok {
		g.Livable = house.LivableValue
		if house.MaintainStatu == 1 {
			g.IsHomeFrozen = 1
		}
	}
}

// renameHouseOwner writes the new name of the role on its house.
func renameHouseOwner(tx *store.Tx, roleID int64, name []byte) error {
	hi, ok := getHomeInstance(tx, roleID)
	if !ok {
		return nil
	}
	house, ok := getHouse(tx, hi.WorldId, hi.HouseId)
	if !ok || house.OwnerId != roleID {
		return nil
	}
	house.OwnerName = name
	return putHouse(tx, hi.WorldId, &house)
}

func (h *Handler) homeCalc() *homeCalc {
	h.mu.RLock()
	t := h.homeTempl
	h.mu.RUnlock()
	c := &homeCalc{landmark: map[int32]uproto.LandMarkInfo{}, livable: map[int32]int32{}, area: map[int32]int32{},
		indoor: t.IndoorConfigVector, suites: t.FurnitureSuiteMap, livableLv: t.LivableConfigMap, storeMax: t.HomeOwnerStoreLimit}
	for _, p := range t.LandmarkInfoMap {
		c.landmark[p.Key] = p.Val
	}
	for _, p := range t.FurnitureConfigMap {
		c.livable[int32(p.Key)] = p.Val.Livable
		c.area[int32(p.Key)] = int32(p.Val.Putarea)
	}
	seen := map[float32]bool{}
	for _, cc := range t.ComfortConfigVector {
		if !seen[cc.Condition] { // std::map insert keeps the first
			seen[cc.Condition] = true
			c.comfort = append(c.comfort, cc)
		}
	}
	sort.SliceStable(c.comfort, func(i, j int) bool { return c.comfort[i].Condition < c.comfort[j].Condition })
	return c
}

// houseLivablePoint is DBManager::GetHouseLivablePoint.
func (c *homeCalc) houseLivablePoint(houseID int32) float32 {
	if houseID == -1 {
		return 0
	}
	if houseID > 19 {
		houseID = -1
	}
	if lm, ok := c.landmark[houseID]; ok {
		return float32(lm.LivablePoint)
	}
	return 0
}

func (c *homeCalc) indoorConfig(homeType int32) *uproto.IndoorConfig {
	if homeType < 0 || int(homeType) >= len(c.indoor) {
		return nil
	}
	return &c.indoor[homeType]
}

// comfortCoefficient is DBManager::GetComfortCoefficient.
func (c *homeCalc) comfortCoefficient(ratio float32, level *int32) float32 {
	coef := float32(1)
	for i, cc := range c.comfort {
		if !(ratio > cc.Condition || math.Abs(float64(ratio-cc.Condition)) < 1e-6) {
			break
		}
		coef = cc.Coefficient
		*level = int32(i)
	}
	return coef
}

// calcLivableValue is CalcLivableValue(HomeInstance const&, int& comfort_level).
func (c *homeCalc) calcLivableValue(hi *uproto.HomeInstance, level *int32) float32 {
	livable := int32(c.houseLivablePoint(hi.HouseId))
	in := c.indoorConfig(hi.HomeType)
	if in != nil {
		livable = int32(float32(livable) + float32(in.LivablePoint))
	}
	if in == nil || in.Area == 0 {
		return 0
	}
	placed := map[int32]bool{}
	var areaSum float32
	for _, p := range hi.FurnitureInfoMap {
		if p.Val.Statu != 1 {
			continue
		}
		livable += c.livable[p.Val.Tid]
		placed[p.Val.Tid] = true
		areaSum += float32(c.area[p.Val.Tid])
	}
	coef := c.comfortCoefficient(areaSum/float32(in.Area), level)
	for _, s := range c.suites {
		n := 0
		for _, tid := range s.Val.Tids {
			if placed[int32(tid)] {
				n++
			}
		}
		if n <= len(s.Val.AddonLivable) && n > 1 {
			livable += int32(s.Val.AddonLivable[n-1])
		}
	}
	return float32(livable) * coef
}

// onDBHomeInstanceInfoGet is DBHomeInstanceInfoGet::DoRequest: the owner's
// home instance (furniture with tid 0 is dropped and saved back), owner name
// and gender, livable value and the mine count (house gift map 3 - 4).
func (h *Handler) onDBHomeInstanceInfoGet(_ gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBHomeInstanceInfoGetReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBHomeInstanceInfoGetRes{Retcode: homeRetNotFound}
	calc := h.homeCalc()
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		hi, ok := getHomeInstance(tx, req.Roleid)
		if !ok {
			return nil
		}
		house, _ := getHouse(tx, hi.WorldId, hi.HouseId)
		dirty := false
		kept := hi.FurnitureInfoMap[:0]
		for _, p := range hi.FurnitureInfoMap {
			if p.Val.Tid == 0 {
				dirty = true
				continue
			}
			kept = append(kept, p)
		}
		hi.FurnitureInfoMap = kept
		res.Info = hi
		if hi.InstanceStatu == 1 {
			res.Retcode = homeRetNotFound
			return nil
		}
		if dirty {
			if err := putHomeInstance(tx, req.Roleid, &hi); err != nil {
				res.Retcode = uproto.ErrDBUnknown
				return nil
			}
		}
		if raw, ok, _ := tx.Get("base", uproto.KeyI64(req.Roleid)); ok {
			var rb uproto.RoleBase
			if decodeMsg(raw, &rb) == nil {
				res.Gender = int32(rb.Gender)
				res.OwnerName = rb.Name
			}
		}
		var lv int32
		res.LivableValue = calc.calcLivableValue(&hi, &lv)
		res.MineCount = giftValue(house.GiftbagInfoMap, 3) - giftValue(house.GiftbagInfoMap, 4)
		if res.MineCount < 0 {
			res.MineCount = 0
		}
		res.Retcode = uproto.ErrSuccess
		return nil
	})
	return encodeMsg(&res), nil
}

func giftValue(m []uproto.Pair_int32_int32, key int32) int32 {
	for _, p := range m {
		if p.Key == key {
			return p.Val
		}
	}
	return 0
}

func setGiftValue(m *[]uproto.Pair_int32_int32, key, val int32) {
	for i := range *m {
		if (*m)[i].Key == key {
			(*m)[i].Val = val
			return
		}
	}
	*m = append(*m, uproto.Pair_int32_int32{Key: key, Val: val})
	sort.Slice(*m, func(i, j int) bool { return (*m)[i].Key < (*m)[j].Key })
}
