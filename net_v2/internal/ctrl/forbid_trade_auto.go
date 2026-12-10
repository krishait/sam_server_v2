package ctrl

import (
	"log"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// forbid_trade_auto.go (2026-12-10) ports the original ctrl's automatic
// same-IP account trade ban (UENET::ForbidAccountTrade + the anti-cheat part
// of SyncRoleData::Handle + SyncRoleData::ForbidTrade). Facts from the
// original ctrl binary:
//
//   - Config, [AntiCheat] of ctrl gamesys.conf (PostOffice::LoadTemplate):
//     forbid_trade_switch (atoi != 0, missing = 0 = off), same_ip_account_max
//     (used only when != 0, default 50), no_auto_forbid_trade_start_hour /
//     no_auto_forbid_trade_end_hour (atoi, missing = 0).
//   - Per IP the original keeps two account sets: accounts with an active
//     trade ban (type 102) and the others. An account enters the "banned" set
//     at login when its trade ban is still running (GetAccount::
//     CheckAccountForbid) and after DB confirms a ban; the "other" set on
//     SyncRoleData (below). Logout (AccountManager::EraseAccount) and DB
//     confirming an unban remove the account from both sets.
//   - SyncRoleData from GS, role found in ctrl:
//     1. the account has a trade ban created before 2016-05-18 19:59:59
//        (create_time <= 1463601599): ForbidTrade(aid, 1) = lift it;
//     2. switch off and auto_permit on and the account has a trade ban:
//        ForbidTrade(aid, 1);
//     3. account logged in, activity < 0, vip level 0, switch on: the account
//        joins its IP's "other" set; when both sets together hold
//        >= same_ip_account_max accounts, every account of the "other" set
//        without a trade ban gets ForbidTrade(aid, 100000000);
//     4. account logged in, click_punish != 0, activity < 0, vip level 0,
//        switch on, more than 4 accounts on its IP and no trade ban yet:
//        ForbidTrade(own aid, 100000000).
//   - ForbidTrade(aid, t): when t > 1 and the local hour is inside the
//     no-auto window (CheckCanAutoForbidTrade) nothing is done. Otherwise
//     DBAddForbidAccountTrade {aid, RoleForbid{102, t, now}}; on success
//     (DBAddForbidAccountTrade::DoResponse) t != 1 stores the ban and moves
//     the account to the IP's banned set, t == 1 drops the ban and the
//     account from the IP sets.
//   - IWEB ForbidAccountTradeSwitch sets both switches at runtime:
//     auto_forbid = atoi > 0, auto_permit = atoi > 0 (a missing attribute is
//     0). auto_permit starts off; only IWEB sets it.

const (
	autoTradeBanSeconds   int32 = 100000000
	autoTradeLiftSeconds  int32 = 1
	autoTradeLegacyCreate int32 = 0x573cc9bf // 1463601599
	autoTradeClickMinAcc        = 4          // click punish needs > 4 accounts
	defaultSameIPMax            = 50
)

type sameIPAccounts struct {
	banned map[string]struct{} // inserted with flag false (trade ban active)
	other  map[string]struct{} // inserted with flag true (SyncRoleData)
}

func (a *sameIPAccounts) total() int { return len(a.banned) + len(a.other) }

type autoTradeForbid struct {
	mu           sync.Mutex
	forbidSwitch bool
	permitSwitch bool
	sameIPMax    uint32
	noStartHour  int
	noEndHour    int
	byIP         map[int32]*sameIPAccounts

	now    func() time.Time
	sendDB func(aid []byte, list []uproto.RoleForbid, done func(ok bool)) // tests replace it
}

func newAutoTradeForbid(cfg Config) *autoTradeForbid {
	a := &autoTradeForbid{
		forbidSwitch: cfg.ForbidTradeSwitch,
		sameIPMax:    defaultSameIPMax,
		noStartHour:  cfg.NoAutoForbidTradeStartHour,
		noEndHour:    cfg.NoAutoForbidTradeEndHour,
		byIP:         map[int32]*sameIPAccounts{},
		now:          time.Now,
	}
	if cfg.SameIPAccountMax != 0 {
		a.sameIPMax = cfg.SameIPAccountMax
	}
	return a
}

func (s *Server) autoTrade() *autoTradeForbid {
	s.autoTradeOnce.Do(func() {
		if s.autoTradeState == nil {
			s.autoTradeState = newAutoTradeForbid(s.cfg)
		}
	})
	return s.autoTradeState
}

// insert is ForbidAccountTrade::InsertSameIPAccount(ip, aid, flag).
func (a *autoTradeForbid) insert(ip int32, aid string, other bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.byIP[ip]
	if e == nil {
		e = &sameIPAccounts{banned: map[string]struct{}{}, other: map[string]struct{}{}}
		a.byIP[ip] = e
	}
	if other {
		if _, ok := e.banned[aid]; !ok {
			e.other[aid] = struct{}{}
		}
		return
	}
	delete(e.other, aid)
	e.banned[aid] = struct{}{}
}

// del is ForbidAccountTrade::DelSameIPAccount.
func (a *autoTradeForbid) del(ip int32, aid string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.byIP[ip]
	if e == nil {
		return
	}
	delete(e.banned, aid)
	delete(e.other, aid)
	if e.total() == 0 {
		delete(a.byIP, ip)
	}
}

// ipInfo returns the size of the IP group and a copy of its "other" set.
func (a *autoTradeForbid) ipInfo(ip int32) (total int, other []string, ok bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.byIP[ip]
	if e == nil {
		return 0, nil, false
	}
	for aid := range e.other {
		other = append(other, aid)
	}
	return e.total(), other, true
}

func (a *autoTradeForbid) switches() (forbid, permit bool, max uint32) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.forbidSwitch, a.permitSwitch, a.sameIPMax
}

func (a *autoTradeForbid) setSwitches(forbid, permit bool) {
	a.mu.Lock()
	a.forbidSwitch, a.permitSwitch = forbid, permit
	a.mu.Unlock()
	log.Printf("ctrl forbid: ForbidAccountTrade SetForbidSwitch bAutoForbid=%d SetPermitSwitch bAutoPermit=%d", b2i(forbid), b2i(permit))
}

// canAutoForbid is ForbidAccountTrade::CheckCanAutoForbidTrade: false while
// the local hour is inside [start, end] (or the wrapped window when
// start > end); always true when end <= 0.
func (a *autoTradeForbid) canAutoForbid() bool {
	a.mu.Lock()
	start, end := a.noStartHour, a.noEndHour
	a.mu.Unlock()
	if end <= 0 {
		return true
	}
	h := a.now().Hour()
	if start <= end {
		return !(h >= start && h <= end)
	}
	return !(h >= start || h <= end)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// tradeForbidOf is ForbidAccountTrade::GetForbidAccountTrade on ctrl's account
// bans (an active type 102 ban).
func (s *Server) tradeForbidOf(aid []byte) (uproto.RoleForbid, bool) {
	return activeForbid(s.accountForbidList(aid), ForbidTrade, time.Now().Unix())
}

// autoTradeOnLogin is the trade part of GetAccount::CheckAccountForbid: an
// account that logs in with a running trade ban joins its IP's banned set.
func (s *Server) autoTradeOnLogin(sess *AccountSession) {
	if sess == nil {
		return
	}
	if _, ok := s.tradeForbidOf(sess.AccountID); ok {
		s.autoTrade().insert(sess.LoginIP, string(sess.AccountID), false)
	}
}

// autoTradeOnErase is AccountManager::EraseAccountTrade (logout).
func (s *Server) autoTradeOnErase(sess *AccountSession) {
	if sess == nil {
		return
	}
	s.autoTrade().del(sess.LoginIP, string(sess.AccountID))
}

// autoTradeOnSyncRoleData is the anti-cheat part of SyncRoleData::Handle.
func (s *Server) autoTradeOnSyncRoleData(msg *uproto.SyncRoleData) {
	var aid []byte
	if o, ok := s.roles.GetOnline(msg.Roleid); ok {
		aid = o.AccountID
	} else if c, ok := s.roles.GetCached(msg.Roleid); ok {
		aid = c.AccountID
	}
	if len(aid) == 0 {
		return // RoleInfoManager::FindRole failed
	}
	at := s.autoTrade()
	forbidOn, permitOn, sameIPMax := at.switches()

	// 1. bans from before 2016-05-18 are lifted.
	if f, ok := s.tradeForbidOf(aid); ok && f.CreateTime <= autoTradeLegacyCreate {
		s.autoForbidTrade(aid, autoTradeLiftSeconds)
	}
	// 2. auto forbid off, auto permit on: lift the ban.
	if !forbidOn && permitOn {
		if _, ok := s.tradeForbidOf(aid); ok {
			s.autoForbidTrade(aid, autoTradeLiftSeconds)
		}
	}
	sess := s.acct.Get(aid)
	if sess == nil || msg.Activity >= 0 || msg.VipLevel != 0 || !forbidOn {
		return
	}
	ip := sess.LoginIP
	// 3. same IP: ban the whole "other" set when the group is full.
	at.insert(ip, string(sess.AccountID), true)
	if total, other, ok := at.ipInfo(ip); ok && uint64(total) >= uint64(sameIPMax) {
		for _, a := range other {
			if _, banned := s.tradeForbidOf([]byte(a)); !banned {
				s.autoForbidTrade([]byte(a), autoTradeBanSeconds)
			}
		}
	}
	// 4. click punish with more than 4 accounts on the IP.
	if msg.ClickPunish != 0 {
		if total, _, ok := at.ipInfo(ip); ok && total > autoTradeClickMinAcc {
			if _, banned := s.tradeForbidOf(aid); !banned {
				s.autoForbidTrade(aid, autoTradeBanSeconds)
			}
		}
	}
}

// autoForbidTrade is SyncRoleData::ForbidTrade(aid, seconds) together with
// the DBAddForbidAccountTrade answer.
func (s *Server) autoForbidTrade(aid []byte, seconds int32) {
	log.Printf("ctrl forbid: SyncRoleData::ForbidTrade, aid=%s, time=%d", printableSafe(aid), seconds)
	at := s.autoTrade()
	if seconds > 1 && !at.canAutoForbid() {
		log.Printf("ctrl forbid: SyncRoleData, no forbid trade!")
		return
	}
	f := uproto.RoleForbid{Type: ForbidTrade, Time: seconds, CreateTime: int32(at.now().Unix())}
	// The Go DB stores the account's whole ban list, so the request carries
	// the merged list (the original DB merges by type itself).
	list := mergeForbid(s.accountForbidList(aid), f)
	aidCopy := append([]byte(nil), aid...)
	send := at.sendDB
	if send == nil {
		send = s.sendAutoTradeForbidDB
	}
	send(aidCopy, list, func(ok bool) {
		if !ok {
			return
		}
		key := string(aidCopy)
		sess := s.acct.Get(aidCopy)
		if seconds != autoTradeLiftSeconds {
			s.SetAccountForbid(key, list) // SetForbidAccountTrade
			if sess != nil {
				at.insert(sess.LoginIP, key, false)
			}
			return
		}
		s.SetAccountForbid(key, removeForbidType(s.accountForbidList(aidCopy), ForbidTrade)) // RmvForbidAccountTrade
		if sess != nil {
			at.del(sess.LoginIP, key)
		}
	})
}

func (s *Server) sendAutoTradeForbidDB(aid []byte, list []uproto.RoleForbid, done func(ok bool)) {
	if s.db == nil {
		done(false)
		return
	}
	req := &uproto.DBAddForbidAccountTradeReq{Accounts: []uproto.AccountID{{Id: aid}}, Value: list}
	s.db.CallRPC(uproto.TypeDBAddForbidAccountTrade, req, 15*time.Second, func(raw []byte, err error) {
		if err != nil {
			log.Printf("ctrl forbid: auto trade ban aid=%s: %v", printableSafe(aid), err)
			done(false)
			return
		}
		var res uproto.DBAddForbidAccountTradeRes
		if derr := decodeProto(raw, &res); derr != nil || res.Retcode != uproto.ErrSuccess {
			log.Printf("ctrl forbid: auto trade ban aid=%s: retcode=%d err=%v", printableSafe(aid), res.Retcode, derr)
			done(false)
			return
		}
		done(true)
	})
}

// autoTradeView reports the switches and IP groups (IWEBExtView, tests).
func (s *Server) autoTradeView() map[string]any {
	at := s.autoTrade()
	at.mu.Lock()
	defer at.mu.Unlock()
	groups := 0
	largest := 0
	for _, e := range at.byIP {
		groups++
		if n := e.total(); n > largest {
			largest = n
		}
	}
	return map[string]any{
		"forbid_trade_switch":             at.forbidSwitch,
		"auto_permit":                     at.permitSwitch,
		"same_ip_account_max":             at.sameIPMax,
		"no_auto_forbid_trade_start_hour": at.noStartHour,
		"no_auto_forbid_trade_end_hour":   at.noEndHour,
		"ip_groups":                       groups,
		"largest_ip_group":                largest,
	}
}
