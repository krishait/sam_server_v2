package ctrl

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// iweb_ext2.go (2026-12-08): what the rest of the original IWEB commands
// need from ctrl (internal/admin/iweb_ext.go calls these through an
// optional interface). Facts from the original ctrl:
//
//   - ForbidNpc / ForbidTask: GMSetUrgencyGameData {type 1 / 2, op 1,
//     id, 0} broadcast to every GS. There is no "allow" command.
//   - FuncSwitch: CtrlServer::SetFuncSwitch(func, switch): switch != 0 sets
//     bit 1<<func of func_mask, 0 clears it; when the mask changed,
//     RawBroadcastStatus (gates) + FunctionSwitchNotify (GS).
//   - NewActivityAlgorithm: GMSetActivityAlgorithm {is_new = algorithm > 0}
//     to every GS; SetFightValueActThreshold: GMSetFightValueActThreshold.
//   - SwitchWorldCtrl: GMSwitchWorldCtrl {world_tid, ctrl_id, active} to the
//     GS of line_id only (always answered OK).
//   - ModifyAuctionLimit / SetPlayerLimit only set values of managers that
//     net_v2 does not have (auction role price limits, login queue); they are
//     kept and shown. ForbidAccountTradeSwitch sets the automatic same-IP
//     trade ban switches (ForbidAccountTrade::SetForbidSwitch /
//     SetPermitSwitch, forbid_trade_auto.go) and is kept and shown too.
//   - ShutDownServer: GMRestartServer: every `interval` s left_time drops by
//     interval; while > 0 players get the ShutDownServerHint (sprintf with
//     seconds left), logins are closed when left <= forbid_login or
//     left <= 10; at 0 logins close and GMShutDownServer goes to the GS
//     lines. The original then waits for the GS to save, tells gamedb and
//     exits; samnet does NOT exit (it also holds DB, gates and the admin):
//     logins stay closed until samnet is restarted.

const (
	typeGMSwitchWorldCtrl           uint32 = 1064
	typeGMSetActivityAlgorithm      uint32 = 1072
	typeGMSetFightValueActThreshold uint32 = 1076

	urgencyForbidNpc  uint32 = 1
	urgencyForbidTask uint32 = 2

	// AccountLogin retcode when logins are closed (CheckLoginCondition).
	loginRetGlobalForbid int32 = 5
)

type gmSwitchWorldCtrl struct {
	WorldTid int32
	CtrlID   int32
	Active   uint8
}

func (m *gmSwitchWorldCtrl) Encode(w *gnet.Writer) {
	w.I32(m.WorldTid)
	w.I32(m.CtrlID)
	w.U8(m.Active)
}

type gmSetActivityAlgorithm struct{ IsNew uint8 }

func (m *gmSetActivityAlgorithm) Encode(w *gnet.Writer) { w.U8(m.IsNew) }

type gmSetFightValueActThreshold struct{ FightValue int32 }

func (m *gmSetFightValueActThreshold) Encode(w *gnet.Writer) { w.I32(m.FightValue) }

// iwebExtState is kept in extManagers.iwebExt; the zero value is ready.
type iwebExtState struct {
	mu sync.Mutex

	forbidNpc  []int64
	forbidTask []int64

	activitySet   bool
	activityNew   bool
	fightValueSet bool
	fightValue    int32

	auctionSet                          bool
	accPrice, onePrice, limitNum, limit int32

	tradeSwitchSet          bool
	autoForbid, autoPermit  bool
	playerLimitSet          bool
	maxPlayer, vipMax, relg int64

	loginClosed bool
	shutdown    *shutdownTask
}

type shutdownTask struct {
	left, forbidLogin, interval int32
	started                     time.Time
	gsAnnounced                 bool
	done                        bool
}

// IWEBForbidNpcTask is IWEBReqForbidNpc (typ 1) / IWEBReqForbidTask (typ 2).
func (s *Server) IWEBForbidNpcTask(typ uint32, id int64) {
	st := &s.ext.iwebExt
	st.mu.Lock()
	if typ == urgencyForbidNpc {
		st.forbidNpc = appendUniq(st.forbidNpc, id)
	} else {
		st.forbidTask = appendUniq(st.forbidTask, id)
	}
	st.mu.Unlock()
	log.Printf("ctrl[iweb] GMSetUrgencyGameData type=%d op=1 id=%d", typ, id)
	if s.lines != nil {
		s.lines.BroadcastProto(typeGMSetUrgencyGameData, &gmSetUrgencyGameData{Type: typ, Op: 1, Line: id}, 0)
	}
}

func appendUniq(l []int64, v int64) []int64 {
	for _, x := range l {
		if x == v {
			return l
		}
	}
	return append(l, v)
}

// IWEBSetFuncSwitch is CtrlServer::SetFuncSwitch(func, switch).
func (s *Server) IWEBSetFuncSwitch(bit int, on bool) error {
	if bit < 0 || bit > 63 {
		return errors.New("func switch err")
	}
	old := s.funcMask()
	mask := old
	if on {
		mask |= 1 << uint(bit)
	} else {
		mask &^= 1 << uint(bit)
	}
	h := &s.ext.hestiaSDK
	h.mu.Lock()
	h.funcMask, h.maskSet = mask, true
	h.mu.Unlock()
	if mask == old {
		return nil
	}
	log.Printf("ctrl[iweb] FuncSwitch func=%d switch=%v: mask %#x -> %#x", bit, on, old, mask)
	s.rawBroadcastStatus()
	if s.lines != nil {
		s.lines.BroadcastProto(uproto.TypeFunctionSwitchNotify, &uproto.FunctionSwitchNotify{FuncMask: mask}, 0)
	}
	return nil
}

// IWEBFuncMask is CtrlServer func_mask (GetFuncSwitch).
func (s *Server) IWEBFuncMask() int64 { return s.funcMask() }

// IWEBSetActivityAlgorithm is IWEBReqNewActivityAlgorithm.
func (s *Server) IWEBSetActivityAlgorithm(isNew bool) {
	st := &s.ext.iwebExt
	st.mu.Lock()
	st.activitySet, st.activityNew = true, isNew
	st.mu.Unlock()
	v := uint8(0)
	if isNew {
		v = 1
	}
	if s.lines != nil {
		s.lines.BroadcastProto(typeGMSetActivityAlgorithm, &gmSetActivityAlgorithm{IsNew: v}, 0)
	}
}

// IWEBSetFightValueThreshold is IWEBReqSetFightValueActThreshold.
func (s *Server) IWEBSetFightValueThreshold(v int32) {
	st := &s.ext.iwebExt
	st.mu.Lock()
	st.fightValueSet, st.fightValue = true, v
	st.mu.Unlock()
	if s.lines != nil {
		s.lines.BroadcastProto(typeGMSetFightValueActThreshold, &gmSetFightValueActThreshold{FightValue: v}, 0)
	}
}

// IWEBSwitchWorldCtrl is IWEBReqSwitchWorldCtrl (to one line). False when the
// line is not connected (the original answers OK anyway).
func (s *Server) IWEBSwitchWorldCtrl(line, worldTid, ctrlID int32, active bool) bool {
	a := uint8(0)
	if active {
		a = 1
	}
	if s.lines == nil {
		return false
	}
	ok := s.lines.SendProtoToLine(line, typeGMSwitchWorldCtrl, &gmSwitchWorldCtrl{WorldTid: worldTid, CtrlID: ctrlID, Active: a})
	log.Printf("ctrl[iweb] GMSwitchWorldCtrl line=%d world=%d ctrl=%d active=%d sent=%v", line, worldTid, ctrlID, a, ok)
	return ok
}

// IWEBSetAuctionLimit keeps ModifyAuctionLimit's values (AuctionMarket
// SetPriceLimit / SetAuctionLimit; net_v2 has no auction role limits).
func (s *Server) IWEBSetAuctionLimit(accPrice, onePrice, limitNum, limitTime int32) {
	st := &s.ext.iwebExt
	st.mu.Lock()
	st.auctionSet = true
	st.accPrice, st.onePrice, st.limitNum, st.limit = accPrice, onePrice, limitNum, limitTime
	st.mu.Unlock()
}

// IWEBSetTradeSwitch is ForbidAccountTradeSwitch: it sets the automatic
// trade ban switches at runtime (until restart, as the original) and keeps
// the flags for IWEBExtView.
func (s *Server) IWEBSetTradeSwitch(autoForbid, autoPermit bool) {
	st := &s.ext.iwebExt
	st.mu.Lock()
	st.tradeSwitchSet, st.autoForbid, st.autoPermit = true, autoForbid, autoPermit
	st.mu.Unlock()
	s.autoTrade().setSwitches(autoForbid, autoPermit)
}

// IWEBSetPlayerLimit keeps SetPlayerLimit's values (AccountManager limits).
func (s *Server) IWEBSetPlayerLimit(maxPlayer, vipMax, relogin int64) {
	st := &s.ext.iwebExt
	st.mu.Lock()
	st.playerLimitSet, st.maxPlayer, st.vipMax, st.relg = true, maxPlayer, vipMax, relogin
	st.mu.Unlock()
}

// loginClosedGlobal is ForbidAccountLogin::IsLoginAllowedGlobal() == false.
func (s *Server) loginClosedGlobal() bool {
	if s.ext == nil {
		return false
	}
	st := &s.ext.iwebExt
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.loginClosed
}

// IWEBStartShutdown is GMRestartServer::StartTask. hint is the
// ShutDownServerHint format (one %d = seconds left). A running countdown is
// left as it is (as the original).
func (s *Server) IWEBStartShutdown(left, forbidLogin, interval int32, hint string) {
	if interval <= 0 {
		interval = 1
	}
	st := &s.ext.iwebExt
	st.mu.Lock()
	if st.shutdown != nil && !st.shutdown.done {
		st.mu.Unlock()
		log.Printf("ctrl[iweb] ShutDownServer: countdown already running")
		return
	}
	t := &shutdownTask{left: left, forbidLogin: forbidLogin, interval: interval, started: time.Now()}
	st.shutdown = t
	st.mu.Unlock()
	log.Printf("ctrl[iweb] ShutDownServer: left=%d s forbid_login=%d interval=%d", left, forbidLogin, interval)
	go s.shutdownLoop(t, hint)
}

func (s *Server) shutdownLoop(t *shutdownTask, hint string) {
	st := &s.ext.iwebExt
	tick := time.Duration(t.interval) * time.Second
	for {
		time.Sleep(tick)
		st.mu.Lock()
		t.left -= t.interval
		left := t.left
		if left > 0 {
			if left <= t.forbidLogin || left <= 10 {
				st.loginClosed = true
			}
			st.mu.Unlock()
			if s.gates != nil && s.gates.Count() > 0 {
				_, _ = s.AdminAnnounce(shutdownHintText(hint, left), 1, 0)
			}
			continue
		}
		st.loginClosed = true
		t.gsAnnounced, t.done = true, true
		st.mu.Unlock()
		log.Printf("ctrl[iweb] ShutDownServer: announce game server (GMShutDownServer to %d lines); logins stay closed until samnet restarts", s.lineCount())
		if s.lines != nil {
			s.lines.BroadcastProto(uproto.TypeGMShutDownServer, &uproto.GMShutDownServer{LeftTime: 0}, 0)
		}
		return
	}
}

func (s *Server) lineCount() int {
	if s.lines == nil {
		return 0
	}
	return s.lines.Count()
}

// shutdownHintText fills the hint's first %d (sprintf in AnnounceClient).
func shutdownHintText(hint string, left int32) string {
	if hint == "" {
		hint = "$keySHUT_DOWN_BROADCAST$param%d"
	}
	if strings.Contains(hint, "%d") {
		return strings.Replace(hint, "%d", fmt.Sprint(left), 1)
	}
	return hint
}

// IWEBExtView reports the values set through these commands (admin, tests).
func (s *Server) IWEBExtView() map[string]any {
	st := &s.ext.iwebExt
	st.mu.Lock()
	defer st.mu.Unlock()
	out := map[string]any{
		"func_mask":       fmt.Sprintf("%#x", s.funcMask()),
		"forbid_npc":      append([]int64(nil), st.forbidNpc...),
		"forbid_task":     append([]int64(nil), st.forbidTask...),
		"login_closed":    st.loginClosed,
		"activity_set":    st.activitySet,
		"activity_new":    st.activityNew,
		"fight_value_set": st.fightValueSet,
		"fight_value":     st.fightValue,
	}
	if st.auctionSet {
		out["auction_limit"] = map[string]int32{"accpricelimit": st.accPrice, "onepricelimit": st.onePrice, "limit_num": st.limitNum, "limit_time": st.limit}
	}
	if st.tradeSwitchSet {
		out["trade_switch"] = map[string]bool{"auto_forbid": st.autoForbid, "auto_permit": st.autoPermit}
	}
	out["auto_trade"] = s.autoTradeView() // forbid_trade_auto.go
	if st.playerLimitSet {
		out["player_limit"] = map[string]int64{"max_player_num": st.maxPlayer, "vip_player_max": st.vipMax, "relogin_player_max": st.relg}
	}
	if t := st.shutdown; t != nil {
		out["shutdown"] = map[string]any{"left": t.left, "forbid_login": t.forbidLogin, "interval": t.interval, "done": t.done,
			"started": t.started.Format("2006-01-02 15:04:05")}
	}
	return out
}

// IWEBVipLevel is QueueManager::GetVipLevel(cash_add) (QueryChargeAndVipLevel):
// VIP_CONFIG need_charge of levels 1..20; the first level whose need is above
// the value ends the search. False when data_base is not readable.
func (s *Server) IWEBVipLevel(value int32) (int32, bool) {
	el, err := s.elements()
	if err != nil {
		return 0, false
	}
	_, vc := spreadTemplates(el)
	return vipLevelOf(vc.CashAddRequired, value), true
}

func vipLevelOf(need []uint32, value int32) int32 {
	if value <= 0 {
		return 0
	}
	for i := 1; i < 21; i++ {
		n := int32(0)
		if i < len(need) {
			n = int32(need[i])
		}
		if n > value {
			return min(20, int32(i-1))
		}
	}
	return 20
}
