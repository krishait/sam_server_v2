package ctrl

import (
	"encoding/binary"
	"log"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// couple_templ.go: the parts of CoupleMgr that need data_base (LoadTemplate,
// OnDBConnect) and the level and profession kept with a couple.

// Offsets of COUPLE_CONFIG. The schema has the nested lists at other places,
// so the record is read raw, as in the original ctrl and gs.
const (
	coupleWeddings   = 0x24 // weddings[2]
	coupleWeddingLen = 44
	coupleWeddingNum = 2
	coupleDivorceH   = 0xb4 // hours until the sponsor may end a marriage alone
	coupleRemoveEngH = 0xb8 // the same for an engagement
)

func coupleRecord(el *gamedata.Elements) []byte {
	var raw []byte
	eachRecord(el, "COUPLE_CONFIG", func(r *gamedata.Record) {
		if raw == nil && len(r.Raw) >= coupleRemoveEngH+4 {
			raw = r.Raw
		}
	})
	return raw
}

func rawInt(raw []byte, off int) int32 { return int32(binary.LittleEndian.Uint32(raw[off:])) }

// weddingCost is a wedding of COUPLE_CONFIG by its index.
func (m *CoupleManager) weddingCost(index int32) (WeddingCost, bool) {
	m.templOnce.Do(func() {
		el, err := m.srv.elements()
		if err != nil {
			log.Printf("ctrl[couple] no prices of weddings: %v", err)
			return
		}
		raw := coupleRecord(el)
		if raw == nil {
			log.Printf("ctrl[couple] data_base has no COUPLE_CONFIG")
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		for i := 0; i < coupleWeddingNum; i++ {
			if _, set := m.weddingCosts[int32(i)]; set {
				continue
			}
			at := coupleWeddings + i*coupleWeddingLen
			m.weddingCosts[int32(i)] = WeddingCost{
				InviteCost: rawInt(raw, at+8),
				CostType:   rawInt(raw, at+0x1c), CostNum: rawInt(raw, at+0x20),
				UpgradeType: rawInt(raw, at+0x24), UpgradeNum: rawInt(raw, at+0x28),
			}
		}
	})
	m.mu.RLock()
	defer m.mu.RUnlock()
	c, ok := m.weddingCosts[index]
	return c, ok
}

// coupleDBTemplate is what CoupleMgr::OnDBConnect tells the DB.
func coupleDBTemplate(el *gamedata.Elements) (c uproto.CoupleConfig) {
	raw := coupleRecord(el)
	if raw == nil {
		return c
	}
	for i := 0; i < coupleWeddingNum; i++ {
		c.AwardRepuWedding = append(c.AwardRepuWedding, rawInt(raw, coupleWeddings+i*coupleWeddingLen+0x18))
	}
	c.DivorceTimeout, c.RemoveEngagementTimeout = rawInt(raw, coupleDivorceH), rawInt(raw, coupleRemoveEngH)
	return c
}

// OnRoleDataSync is CoupleMgr::OnRoleDataSync: the level and the profession of
// a role in a couple changed (gs SyncRoleData).
func (m *CoupleManager) OnRoleDataSync(roleID int64, level, prof uint8) {
	if level == 0 || m.srv.db == nil || !m.srv.db.Connected() {
		return
	}
	m.mu.Lock()
	cm := m.byMarryID[m.byRoleID[roleID]]
	if cm == nil || cm.MarryStatus == marryStateSingle {
		m.mu.Unlock()
		return
	}
	marryID, oldLevel, oldProf := cm.MarryId, &cm.WifeLevel, &cm.WifeProf
	if roleID == cm.Husband {
		oldLevel, oldProf = &cm.HusbandLevel, &cm.HusbandProf
	}
	var changed []int32
	if *oldLevel != level {
		*oldLevel, changed = level, append(changed, coupleHandleLevelChg)
	}
	if *oldProf != prof {
		*oldProf, changed = prof, append(changed, coupleHandleProfChange)
	}
	m.mu.Unlock()
	if len(changed) == 0 {
		return
	}
	go func() {
		for _, handle := range changed {
			b, err := m.srv.db.CallRPCSync(uproto.TypeDBPutCouples, &uproto.DBPutCouplesReq{
				MarryId: marryID, Handle: handle, Husband: roleID, Level: level, Prof: prof,
			}, 10*time.Second)
			var res uproto.DBPutCouplesRes
			if err != nil || decodeProto(b, &res) != nil || res.Retcode != uproto.ErrSuccess {
				continue
			}
			m.putCache(res.Member)
			m.syncToBoth(&res.Member, handle)
		}
	}()
}
