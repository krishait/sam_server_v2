package ctrl

import (
	"fmt"
	"math/bits"
	"sort"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// home_templ.go (2026-12-07): the home part of DBTemplRegister, built like
// HomeManager::LoadTemplate in the original ctrl from data_base.bytes:
//
//   - IndoorConfigVector: INDOOR_CONFIG (114), exactly 4 records (else the
//     original refuses the templates): type = home_type, weekly maintain
//     money, price, agio rate, livable point, area = indoor_area, Tid = the 7
//     default wall/ceiling/floor/window/door/light/fireplace tids;
//   - LandmarkInfoMap: HOME_CONFIG (103) by house_id: landmark_type,
//     livable_point, weekly_maintain_rate;
//   - LivableConfigMap: HOME_LIVABLE_LEVEL_CONFIG (104) infos[0..9] by index:
//     livable_point, giftbag_refresh_limit;
//   - HomeOwnerStoreLimit: SPECIAL_ID_CONFIG.home_owner_store_limit (default 10);
//   - FurnitureSuiteMap: FURNITURE_SUITE_CONFIG (118) by id, furniture_id[30]
//     and addon_livable[30];
//   - FurnitureConfigMap: FURNITURE_CONFIG (107) by id: livable_value and
//     putarea = bits set in put_mask, 0 for furniture types 1-6, 8, 9 or a
//     non-zero put_type;
//   - ComfortConfigVector: HOME_COMFORT_CONFIG (119) config[0..4] condition,
//     coefficient.

func recF32(r *gamedata.Record, path string) float32 {
	v, _ := r.Float(path)
	return float32(v)
}

func recI64(r *gamedata.Record, path string) int64 {
	v, _ := r.Int(path)
	return v
}

func (s *Server) homeDBTemplate(el *gamedata.Elements) uproto.HomeTemplate {
	var t uproto.HomeTemplate
	if el == nil {
		return t
	}
	var indoor []struct {
		key int32
		cfg uproto.IndoorConfig
	}
	eachRecord(el, "INDOOR_CONFIG", func(r *gamedata.Record) {
		c := uproto.IndoorConfig{Type: recInt(r, "home_type"), WeeklyMaintainMoney: recInt(r, "weekly_maintain_money"),
			Price: recInt(r, "price"), AgioRate: recF32(r, "agio_rate"), LivablePoint: recInt(r, "livable_point"),
			Area: recInt(r, "indoor_area")}
		for _, f := range []string{"default_wall_tid", "defaulf_ceiling_tid", "default_floor_tid", "default_window_tid",
			"default_door_tid", "default_light_tid", "default_fireplace_tid"} {
			c.Tid = append(c.Tid, recInt(r, f))
		}
		indoor = append(indoor, struct {
			key int32
			cfg uproto.IndoorConfig
		}{c.Type, c})
	})
	sort.Slice(indoor, func(i, j int) bool { return indoor[i].key < indoor[j].key }) // std::map<int> order
	for _, in := range indoor {
		t.IndoorConfigVector = append(t.IndoorConfigVector, in.cfg)
	}

	eachRecord(el, "HOME_CONFIG", func(r *gamedata.Record) {
		t.LandmarkInfoMap = append(t.LandmarkInfoMap, uproto.Pair_int32_LandMarkInfo{Key: recInt(r, "house_id"),
			Val: uproto.LandMarkInfo{LandmarkType: recInt(r, "landmark_type"), LivablePoint: recInt(r, "livable_point"),
				WeeklyMaintainRate: recF32(r, "weekly_maintain_rate")}})
	})
	sort.Slice(t.LandmarkInfoMap, func(i, j int) bool { return t.LandmarkInfoMap[i].Key < t.LandmarkInfoMap[j].Key })

	done := false
	eachRecord(el, "HOME_LIVABLE_LEVEL_CONFIG", func(r *gamedata.Record) {
		if done {
			return
		}
		done = true
		for i := 0; i < 10; i++ {
			p := fmt.Sprintf("infos[%d].", i)
			t.LivableConfigMap = append(t.LivableConfigMap, uproto.Pair_int32_LivableConfig{Key: int32(i),
				Val: uproto.LivableConfig{LivablePoint: recInt(r, p+"livable_point"), GiftbagRefreshLimit: recInt(r, p+"giftbag_refresh_limit")}})
		}
	})

	t.HomeOwnerStoreLimit = 10
	eachRecord(el, "SPECIAL_ID_CONFIG", func(r *gamedata.Record) {
		t.HomeOwnerStoreLimit = recInt(r, "home_owner_store_limit")
	})

	eachRecord(el, "FURNITURE_SUITE_CONFIG", func(r *gamedata.Record) {
		var c uproto.FurnitureSuiteConfig
		for i := 0; i < 30; i++ {
			c.Tids = append(c.Tids, uint32(recInt(r, fmt.Sprintf("furniture_id[%d]", i))))
			c.AddonLivable = append(c.AddonLivable, uint32(recInt(r, fmt.Sprintf("addon_livable[%d]", i))))
		}
		t.FurnitureSuiteMap = append(t.FurnitureSuiteMap, uproto.Pair_uint32_FurnitureSuiteConfig{Key: uint32(r.ID), Val: c})
	})
	sort.Slice(t.FurnitureSuiteMap, func(i, j int) bool { return t.FurnitureSuiteMap[i].Key < t.FurnitureSuiteMap[j].Key })

	eachRecord(el, "FURNITURE_CONFIG", func(r *gamedata.Record) {
		c := uproto.FurnitureConfig{Livable: recInt(r, "livable_value")}
		switch recInt(r, "furniture_type") {
		case 1, 2, 3, 4, 5, 6, 8, 9:
		default:
			if recInt(r, "put_type") == 0 {
				c.Putarea = int64(bits.OnesCount64(uint64(recI64(r, "put_mask"))))
			}
		}
		t.FurnitureConfigMap = append(t.FurnitureConfigMap, uproto.Pair_uint32_FurnitureConfig{Key: uint32(r.ID), Val: c})
	})
	sort.Slice(t.FurnitureConfigMap, func(i, j int) bool { return t.FurnitureConfigMap[i].Key < t.FurnitureConfigMap[j].Key })

	done = false
	eachRecord(el, "HOME_COMFORT_CONFIG", func(r *gamedata.Record) {
		if done {
			return
		}
		done = true
		for i := 0; i < 5; i++ {
			p := fmt.Sprintf("config[%d].", i)
			t.ComfortConfigVector = append(t.ComfortConfigVector, uproto.HomeComfortConfig{Condition: recF32(r, p+"condition"), Coefficient: recF32(r, p+"coefficient")})
		}
	})
	if len(t.IndoorConfigVector) != 4 {
		// HomeManager::LoadTemplate fails without exactly 4 indoor configs.
		return uproto.HomeTemplate{}
	}
	return t
}
