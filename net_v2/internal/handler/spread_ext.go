package handler

import (
	"bytes"
	"time"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// Spread (invite / "promotion") records, original gamedb layout (2026-12-06):
// table "spread" is keyed by roleid R and holds Spread{Leader = the member who
// invited R (Roleid 0 when R was not invited), Followers = members R invited}.
// RoleBase.SpreadStatus bit 1 = has followers, bit 2 = bound to a leader.
//
// The earlier handlers stored the leader itself in Leader and never answered
// BindSpreadCode; ctrl's SpreadManager needs the original layout and the
// BindSpreadCode_Re reply.

const (
	spreadRetSameAccount   int32 = 207 // 0xcf
	spreadRetNotFound      int32 = 208 // 0xd0 (also: already a follower of this leader)
	spreadRetFull          int32 = 209 // 0xd1
	spreadRetFail          int32 = 210 // 0xd2
	spreadRetCycle         int32 = 214 // 0xd6 (leader is the follower's own follower / already bound)
	spreadRetLevelTooHigh  int32 = 215 // 0xd7
	spreadDefaultFollowers       = 10
)

func spreadMemberFromRole(tx *store.Tx, roleID int64) (uproto.SpreadMember, uproto.RoleBase, bool) {
	var rb uproto.RoleBase
	raw, ok, _ := tx.Get("base", uproto.KeyI64(roleID))
	if !ok || decodeMsg(raw, &rb) != nil {
		return uproto.SpreadMember{}, rb, false
	}
	m := uproto.SpreadMember{Roleid: roleID, Name: rb.Name, Gender: rb.Gender}
	if dRaw, ok, _ := tx.Get("detail", uproto.KeyI64(roleID)); ok {
		var rd uproto.RoleDetail
		if decodeMsg(dRaw, &rd) == nil {
			m.Level = rd.Level
			m.Prof = rd.Prof
		}
	}
	return m, rb, true
}

func getSpread(tx *store.Tx, roleID int64) uproto.Spread {
	var sp uproto.Spread
	if raw, ok, _ := tx.Get("spread", uproto.KeyI64(roleID)); ok {
		_ = decodeMsg(raw, &sp)
	}
	return sp
}

// bindSpreadCode is BindSpreadCode::Handle of the original gamedb (core checks).
func (h *Handler) bindSpreadCode(s gnetsrv.Session, p *uproto.BindSpreadCode) error {
	h.mu.Lock()
	cfg := h.spreadCfg
	h.mu.Unlock()
	re := uproto.BindSpreadCodeRe{Retcode: spreadRetFail, Roleid: p.Roleid, LineSid: p.LineSid}
	_ = h.Store.WriteTx(func(tx *store.Tx) error {
		if p.Roleid == p.LeaderRoleid {
			re.Retcode = spreadRetSameAccount
			return nil
		}
		fm, fb, ok := spreadMemberFromRole(tx, p.Roleid)
		if !ok {
			re.Retcode = spreadRetNotFound
			return nil
		}
		lm, lb, ok := spreadMemberFromRole(tx, p.LeaderRoleid)
		if !ok {
			re.Retcode = spreadRetNotFound
			return nil
		}
		fsp := getSpread(tx, p.Roleid)
		if fsp.Leader.Roleid != 0 || fb.SpreadStatus&2 != 0 {
			re.Retcode = spreadRetCycle
			return nil
		}
		for i := range fsp.Followers {
			if fsp.Followers[i].Roleid == p.LeaderRoleid {
				re.Retcode = spreadRetCycle
				return nil
			}
		}
		if cfg.FollowerLevelMax > 0 && int32(fm.Level) > cfg.FollowerLevelMax {
			re.Retcode = spreadRetLevelTooHigh
			return nil
		}
		if len(fb.Accountid) > 0 && bytes.Equal(fb.Accountid, lb.Accountid) {
			re.Retcode = spreadRetSameAccount
			return nil
		}
		lsp := getSpread(tx, p.LeaderRoleid)
		for i := range lsp.Followers {
			if lsp.Followers[i].Roleid == p.Roleid {
				re.Retcode = spreadRetNotFound
				return nil
			}
		}
		maxF := int(cfg.FollowerCountMax)
		if maxF <= 0 {
			maxF = spreadDefaultFollowers
		}
		if len(lsp.Followers) >= maxF {
			re.Retcode = spreadRetFull
			return nil
		}
		if cfg.SpreadLivingDays > 0 {
			fm.Timeout = int32(time.Now().Unix() + int64(cfg.SpreadLivingDays)*86400)
		}
		lsp.Followers = append(lsp.Followers, fm)
		lsp.FollowersCapacity = uint8(maxF)
		fsp.Leader = lm
		if fsp.FollowersCapacity == 0 {
			fsp.FollowersCapacity = uint8(maxF)
		}
		fb.SpreadStatus |= 2
		lb.SpreadStatus |= 1
		if err := tx.Put("spread", uproto.KeyI64(p.LeaderRoleid), encodeMsg(&lsp)); err != nil {
			return err
		}
		if err := tx.Put("spread", uproto.KeyI64(p.Roleid), encodeMsg(&fsp)); err != nil {
			return err
		}
		if err := tx.Put("base", uproto.KeyI64(p.Roleid), encodeMsg(&fb)); err != nil {
			return err
		}
		if err := tx.Put("base", uproto.KeyI64(p.LeaderRoleid), encodeMsg(&lb)); err != nil {
			return err
		}
		re.Retcode = 0
		re.LeaderInfo = lm
		re.FollowerInfo = fm
		return nil
	})
	if s == nil {
		return nil
	}
	return s.Send(uproto.TypeBindSpreadCodeRe, encodeMsg(&re))
}

// spreadChg is DBSpreadChg of the original layout:
//   - LeaderId != 0: refresh the Leader entry stored in R's own record
//     (ctrl sends the leader's current level/vip/name/prof/gender);
//   - LeaderId == 0: refresh R's entry in the follower list of R's leader.
func (h *Handler) spreadChg(p *uproto.DBSpreadChg) error {
	return h.Store.WriteTx(func(tx *store.Tx) error {
		own := getSpread(tx, p.Roleid)
		if p.LeaderId != 0 {
			if own.Leader.Roleid != p.LeaderId {
				return nil
			}
			own.Leader.Level = uint8(p.Level)
			own.Leader.VipLevel = int32(p.VipLevel)
			if len(p.LeaderName) > 0 {
				own.Leader.Name = p.LeaderName
			}
			own.Leader.Prof = p.Prof
			own.Leader.Gender = p.Gender
			return tx.Put("spread", uproto.KeyI64(p.Roleid), encodeMsg(&own))
		}
		if own.Leader.Roleid == 0 {
			return nil
		}
		lsp := getSpread(tx, own.Leader.Roleid)
		for i := range lsp.Followers {
			if lsp.Followers[i].Roleid == p.Roleid {
				lsp.Followers[i].Level = uint8(p.Level)
				if p.VipLevel != 0 {
					lsp.Followers[i].VipLevel = int32(p.VipLevel)
				}
				lsp.Followers[i].Prof = p.Prof
				lsp.Followers[i].Gender = p.Gender
				return tx.Put("spread", uproto.KeyI64(own.Leader.Roleid), encodeMsg(&lsp))
			}
		}
		return nil
	})
}

// spreadTimeout removes an expired follower from the leader's record, clears
// the follower's leader entry and answers DBSpreadTimeout_Re.
func (h *Handler) spreadTimeout(s gnetsrv.Session, p *uproto.DBSpreadTimeout) error {
	re := uproto.DBSpreadTimeoutRe{Retcode: 0, SpreadId: p.SpreadId, FollowerRoleid: p.FollowerRoleid}
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		lsp := getSpread(tx, p.SpreadId)
		kept := lsp.Followers[:0]
		for i := range lsp.Followers {
			if lsp.Followers[i].Roleid != p.FollowerRoleid {
				kept = append(kept, lsp.Followers[i])
			}
		}
		lsp.Followers = kept
		if err := tx.Put("spread", uproto.KeyI64(p.SpreadId), encodeMsg(&lsp)); err != nil {
			return err
		}
		fsp := getSpread(tx, p.FollowerRoleid)
		if fsp.Leader.Roleid == p.SpreadId {
			fsp.Leader = uproto.SpreadMember{}
			if err := tx.Put("spread", uproto.KeyI64(p.FollowerRoleid), encodeMsg(&fsp)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		re.Retcode = spreadRetFail
	}
	if s != nil {
		_ = s.Send(uproto.TypeDBSpreadTimeoutRe, encodeMsg(&re))
	}
	return nil
}

func (h *Handler) onBindSpreadCodeExt(s gnetsrv.Session, payload []byte) error {
	var p uproto.BindSpreadCode
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	return h.bindSpreadCode(s, &p)
}

func (h *Handler) onDBSpreadChgExt(_ gnetsrv.Session, payload []byte) error {
	var p uproto.DBSpreadChg
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	return h.spreadChg(&p)
}

func (h *Handler) onDBSpreadTimeoutExt(s gnetsrv.Session, payload []byte) error {
	var p uproto.DBSpreadTimeout
	if err := decodeMsg(payload, &p); err != nil {
		return err
	}
	return h.spreadTimeout(s, &p)
}
