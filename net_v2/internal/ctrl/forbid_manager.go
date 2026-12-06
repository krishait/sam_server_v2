package ctrl

import (
	"bytes"
	"errors"
	"log"
	"sort"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// forbid_manager.go (2026-12-06, net_v2 section 2) ports the original
// ForbidManager: bans are loaded from DB when the DB link comes up
// (DBQueryForbidAccounts / DBQueryForbidRoles with paging, as
// ForbidManager::Initialize + DoResponse), the admin adds and removes account
// bans through DB (DBAddForbidAccount, IWEBReqAdd/DelForbidAccount) and sets
// the cash-trade switch (DBSetForbidInfo). Account trade bans (type 102) are
// checked where the original checks ForbidAccountTrade: player mail with an
// attachment, auction open/bid/re-open and flowers (retcode 370).
//
// Account bans live in accountForbids (iweb_support.go); this file adds the
// role ban map for roles that are not in the role cache.

const forbidPageLimit = 10000 // safety stop for DB paging

type forbidState struct {
	mu        sync.RWMutex
	roles     map[int64][]uproto.RoleForbid
	loadedAt  time.Time
	accounts  int
	roleCount int
	lastErr   string
	cashSell  int64 // -1 = never set from the panel
}

func newForbidState() *forbidState {
	return &forbidState{roles: map[int64][]uproto.RoleForbid{}, cashSell: -1}
}

// mergeForbid replaces the ban of the same type or appends it
// (DBIWEBRequest::PutRoleForbidMerge).
func mergeForbid(list []uproto.RoleForbid, f uproto.RoleForbid) []uproto.RoleForbid {
	out := make([]uproto.RoleForbid, 0, len(list)+1)
	done := false
	for _, x := range list {
		if x.Type == f.Type {
			if !done {
				out = append(out, f)
				done = true
			}
			continue
		}
		out = append(out, x)
	}
	if !done {
		out = append(out, f)
	}
	return out
}

func removeForbidType(list []uproto.RoleForbid, typ uint8) []uproto.RoleForbid {
	out := make([]uproto.RoleForbid, 0, len(list))
	for _, x := range list {
		if x.Type != typ {
			out = append(out, x)
		}
	}
	return out
}

// LoadForbidsFromDB pages all account and role bans from DB.
func (s *Server) LoadForbidsFromDB() {
	if s.db == nil || !s.db.Connected() {
		return
	}
	fs := s.ext.forbid
	accounts, roles := 0, 0
	var firstErr error

	var next []byte
	for i := 0; i < forbidPageLimit; i++ {
		raw, err := s.db.CallRPCSync(uproto.TypeDBQueryForbidAccounts, &uproto.DBQueryForbidAccountsReq{AccountId: next}, 30*time.Second)
		if err != nil {
			firstErr = err
			break
		}
		var res uproto.DBQueryForbidAccountsRes
		if err := decodeProto(raw, &res); err != nil {
			firstErr = err
			break
		}
		if res.Retcode != uproto.ErrSuccess {
			break // empty table answers ErrGeneral
		}
		for _, a := range res.ForbidAccounts {
			if len(a.AccountId) == 0 || len(a.Value) == 0 {
				continue
			}
			list := s.accountForbidList(a.AccountId)
			for _, f := range a.Value {
				list = mergeForbid(list, f)
			}
			s.SetAccountForbid(string(a.AccountId), list)
			accounts++
		}
		if len(res.NextAccountId) == 0 || bytes.Equal(res.NextAccountId, next) {
			break
		}
		next = res.NextAccountId
	}

	loaded := map[int64][]uproto.RoleForbid{}
	var nextRole int64
	for i := 0; i < forbidPageLimit; i++ {
		raw, err := s.db.CallRPCSync(uproto.TypeDBQueryForbidRoles, &uproto.DBQueryForbidRolesReq{Roleid: nextRole}, 30*time.Second)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			break
		}
		var res uproto.DBQueryForbidRolesRes
		if err := decodeProto(raw, &res); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			break
		}
		if res.Retcode != uproto.ErrSuccess {
			break
		}
		for _, r := range res.ForbidRoles {
			list := loaded[r.Roleid]
			for _, f := range r.Value {
				list = mergeForbid(list, f)
			}
			loaded[r.Roleid] = list
		}
		if res.NextRoleId == 0 || res.NextRoleId == nextRole {
			break
		}
		nextRole = res.NextRoleId
	}
	roles = len(loaded)

	fs.mu.Lock()
	fs.roles = loaded
	fs.loadedAt = time.Now()
	fs.accounts = accounts
	fs.roleCount = roles
	fs.lastErr = ""
	if firstErr != nil {
		fs.lastErr = firstErr.Error()
	}
	fs.mu.Unlock()
	log.Printf("ctrl forbid: loaded %d account bans, %d role bans (err=%v)", accounts, roles, firstErr)
}

// loadedRoleForbids returns the bans loaded from DB for a role that is not in
// the role cache (admin_live.go roleForbidList falls back to it).
func (s *Server) loadedRoleForbids(roleID int64) []uproto.RoleForbid {
	if s.ext == nil || s.ext.forbid == nil {
		return nil
	}
	fs := s.ext.forbid
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	return append([]uproto.RoleForbid(nil), fs.roles[roleID]...)
}

// SetLoadedRoleForbids keeps the DB-loaded role ban map in step when the admin
// saves a role's bans.
func (s *Server) setLoadedRoleForbids(roleID int64, list []uproto.RoleForbid) {
	if s.ext == nil || s.ext.forbid == nil {
		return
	}
	fs := s.ext.forbid
	fs.mu.Lock()
	if len(list) == 0 {
		delete(fs.roles, roleID)
	} else {
		fs.roles[roleID] = append([]uproto.RoleForbid(nil), list...)
	}
	fs.mu.Unlock()
}

// ErrDBDown is returned by admin actions that need the DB link.
var ErrDBDown = errors.New("DB не підключена")

// AdminForbidAccount adds (seconds > 0) or removes (seconds <= 0) one ban type
// of an account through DB (DBAddForbidAccount, or DBAddForbidAccountTrade
// for type 102 as the original IWEB trade requests) and applies it in ctrl.
func (s *Server) AdminForbidAccount(accountID string, typ uint8, seconds int32, reason string) ([]uproto.RoleForbid, error) {
	if accountID == "" {
		return nil, errors.New("порожній акаунт")
	}
	if s.db == nil || !s.db.Connected() {
		return nil, ErrDBDown
	}
	list := s.accountForbidList([]byte(accountID))
	if seconds > 0 {
		list = mergeForbid(list, uproto.RoleForbid{
			Type:       typ,
			Time:       seconds,
			CreateTime: int32(time.Now().Unix()),
			Reason:     uproto.EncodeUTF16LE(reason),
		})
	} else {
		list = removeForbidType(list, typ)
	}
	accs := []uproto.AccountID{{Id: []byte(accountID)}}
	var raw []byte
	var err error
	if typ == ForbidTrade {
		raw, err = s.db.CallRPCSync(uproto.TypeDBAddForbidAccountTrade, &uproto.DBAddForbidAccountTradeReq{Accounts: accs, Value: list}, 15*time.Second)
		if err == nil {
			var res uproto.DBAddForbidAccountTradeRes
			if derr := decodeProto(raw, &res); derr != nil {
				err = derr
			} else if res.Retcode != uproto.ErrSuccess {
				err = errors.New("DB відповіла помилкою")
			}
		}
	} else {
		raw, err = s.db.CallRPCSync(uproto.TypeDBAddForbidAccount, &uproto.DBAddForbidAccountReq{Accounts: accs, Value: list}, 15*time.Second)
		if err == nil {
			var res uproto.DBAddForbidAccountRes
			if derr := decodeProto(raw, &res); derr != nil {
				err = derr
			} else if res.Retcode != uproto.ErrSuccess {
				err = errors.New("DB відповіла помилкою")
			}
		}
	}
	if err != nil {
		return nil, err
	}
	s.AdminApplyAccountForbid(accountID, list)
	return list, nil
}

// AdminSetForbidInfo sets the cash-trade switch in DB (IWEBReqSetForbidInfo).
func (s *Server) AdminSetForbidInfo(cashSell uint32) error {
	if s.db == nil || !s.db.Connected() {
		return ErrDBDown
	}
	raw, err := s.db.CallRPCSync(uproto.TypeDBSetForbidInfo, &uproto.DBSetForbidInfoReq{ForbidTradeCashSell: cashSell}, 10*time.Second)
	if err != nil {
		return err
	}
	var res uproto.DBSetForbidInfoRes
	if err := decodeProto(raw, &res); err != nil {
		return err
	}
	if res.Retcode != uproto.ErrSuccess {
		return errors.New("DB відповіла помилкою")
	}
	s.ext.forbid.mu.Lock()
	s.ext.forbid.cashSell = int64(cashSell)
	s.ext.forbid.mu.Unlock()
	return nil
}

// AdminForbidView lists the account bans ctrl holds and the load status.
func (s *Server) AdminForbidView() map[string]any {
	now := time.Now().Unix()
	type row struct {
		Account string `json:"account"`
		Type    uint8  `json:"type"`
		Left    int32  `json:"left"`
		Created int32  `json:"created"`
		Reason  string `json:"reason"`
	}
	var rows []row
	af := s.accForbids()
	af.mu.RLock()
	for acc, list := range af.byID {
		for _, f := range list {
			left := ForbidLeft(f, now)
			if left <= 0 {
				continue
			}
			rows = append(rows, row{Account: acc, Type: f.Type, Left: left, Created: f.CreateTime, Reason: uproto.DecodeUTF16LE(f.Reason)})
		}
	}
	af.mu.RUnlock()
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Account != rows[j].Account {
			return rows[i].Account < rows[j].Account
		}
		return rows[i].Type < rows[j].Type
	})
	fs := s.ext.forbid
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	loaded := ""
	if !fs.loadedAt.IsZero() {
		loaded = fs.loadedAt.Format("2006-01-02 15:04:05")
	}
	return map[string]any{
		"accounts":      rows,
		"loaded_at":     loaded,
		"loaded_acc":    fs.accounts,
		"loaded_roles":  fs.roleCount,
		"load_error":    fs.lastErr,
		"cash_sell":     fs.cashSell,
		"db_connected":  s.db != nil && s.db.Connected(),
	}
}

// playerMailTradeForbidden: PlayerSendMail::Handle refuses mail with an
// attachment (HasAttach = attach_obj_num != 0) when the account has a trade ban.
func (s *Server) playerMailTradeForbidden(roleID int64) bool {
	o, ok := s.roles.GetOnline(roleID)
	if !ok {
		return false
	}
	return s.accountTradeForbidden(o.AccountID)
}
