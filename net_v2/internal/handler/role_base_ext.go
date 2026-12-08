package handler

import (
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// fillRoleBaseExtras completes GetRoleBase (202) like the original gamedb
// GetRoleBase::DoRequest: besides the base record it answers prof, branch,
// level, skin, effect level and fight value plus the offline property blobs
// from the detail record, and the equipment from the bag record. ctrl uses
// them to show an offline player (QueryRemotePlayer, ctrl/small_protos.go).
// Missing or broken detail/bag records leave those fields empty.
func fillRoleBaseExtras(tx *store.Tx, roleID int64, res *uproto.RoleBaseRes) {
	key := uproto.KeyI64(roleID)
	if raw, ok, _ := tx.Get("detail", key); ok {
		var rd uproto.RoleDetail
		if decodeMsg(raw, &rd) == nil {
			res.Prof = rd.Prof
			res.Branch = rd.Branch
			res.Level = rd.Level
			res.SkinId = rd.SkinId
			res.EffectLevel = rd.EffectLevel
			res.FightValue = rd.FightValue
			res.OfflineProperty = rd.OfflineProperty
			res.OfflineFightvalue = rd.OfflineFightvalue
		}
	}
	if raw, ok, _ := tx.Get("bag", key); ok {
		var bag uproto.RoleBag
		if decodeMsg(raw, &bag) == nil {
			res.Equipment = bag.Equipment
		}
	}
}
