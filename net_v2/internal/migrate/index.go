// Package migrate implements index rebuilding, cross-server character transfers,
// and full multi-server database merges for samdb SQLite databases.
package migrate

import (
	"encoding/binary"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

type IndexStats struct {
	Accounts int `json:"accounts"`
	Roles    int `json:"roles"`
	Leagues  int `json:"leagues"`
}

func encodeMsg(m interface{ Encode(*gnet.Writer) }) []byte {
	w := gnet.NewWriter(64)
	m.Encode(w)
	return w.Bytes()
}

func decodeMsg(b []byte, m interface{ Decode(*gnet.Reader) error }) error {
	r := gnet.NewReader(b)
	return m.Decode(r)
}

// RebuildIndexesTx clears and rebuilds idx_accounts, idx_roles, and idx_leagues inside an active WriteTx.
func RebuildIndexesTx(tx *store.Tx) (IndexStats, error) {
	var stats IndexStats
	if err := tx.ClearIndexes(); err != nil {
		return stats, err
	}

	if err := tx.Walk("account", func(k, v []byte) error {
		var acc uproto.Account
		if decodeMsg(v, &acc) != nil {
			return nil
		}
		r := gnet.NewReader(k)
		aid := string(r.Octets())
		if r.Err() != nil {
			return nil
		}
		if err := tx.UpsertAccountIndex(store.AccountIndexRow{
			AccountID: aid,
			RoleCount: len(acc.Rolelist),
			CashAdd:   acc.CashAdd,
			CashUsed:  acc.CashUsed,
			CentsAdd:  int32(acc.CentsAdd),
			AddSerial: acc.AddSerial,
			Status:    int64(acc.Status),
			LoginTime: acc.LoginTime,
		}); err != nil {
			return err
		}
		stats.Accounts++
		return nil
	}); err != nil {
		return stats, err
	}

	if err := tx.Walk("base", func(k, v []byte) error {
		if len(k) != 8 {
			return nil
		}
		rid := int64(binary.BigEndian.Uint64(k))
		if rid <= 0 {
			return nil
		}
		var rb uproto.RoleBase
		if decodeMsg(v, &rb) != nil {
			return nil
		}
		var rd uproto.RoleDetail
		if dRaw, ok, _ := tx.Get("detail", k); ok {
			_ = decodeMsg(dRaw, &rd)
		}
		if err := tx.UpsertRoleIndex(store.RoleIndexRow{
			RoleID:        rb.Id,
			AccountID:     string(rb.Accountid),
			Name:          uproto.DecodeUTF16LE(rb.Name),
			Gender:        int8(rb.Gender),
			Status:        int8(rb.Status),
			Level:         int32(rd.Level),
			Prof:          int32(rd.Prof),
			LeagueID:      rb.LeagueId,
			CreateTime:    rb.CreateTime,
			LastLoginTime: rb.LastLoginTime,
			DeleteTime:    rb.DeleteTime,
		}); err != nil {
			return err
		}
		stats.Roles++
		return nil
	}); err != nil {
		return stats, err
	}

	if err := tx.Walk("league", func(k, v []byte) error {
		if len(k) != 8 {
			return nil
		}
		lid := int64(binary.BigEndian.Uint64(k))
		if lid <= 0 {
			return nil
		}
		var li uproto.LeagueInfo
		if decodeMsg(v, &li) != nil {
			return nil
		}
		if err := tx.UpsertLeagueIndex(store.LeagueIndexRow{
			LeagueID:    li.LeagueId,
			Name:        uproto.DecodeUTF16LE(li.LeagueName),
			Level:       int32(li.Level),
			ChairmanID:  li.ChairmanId,
			MemberCount: len(li.Members),
			CreateTime:  int32(li.CreateTime),
		}); err != nil {
			return err
		}
		stats.Leagues++
		return nil
	}); err != nil {
		return stats, err
	}

	return stats, nil
}

// RebuildIndexes clears and rebuilds all SQLite search indexes from the canonical KV tables.
func RebuildIndexes(st *store.Store) (IndexStats, error) {
	var stats IndexStats
	err := st.WriteTx(func(tx *store.Tx) error {
		var err error
		stats, err = RebuildIndexesTx(tx)
		return err
	})
	return stats, err
}
