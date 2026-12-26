package handler

import (
	"log"
	"math"
	"sort"
	"time"

	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// charge_award.go (2026-12-23): awards for top-ups, as the original gamedb
// counts them (dbmanager.hpp OnChargeActivity, RefreshChargeAward,
// DBAcceptChargeAward). An account keeps one ChargeAwardInfo per activity;
// AwardMask are the steps that wait to be taken, the client shows them.
//
// Activities (act_templ.txt) by award_cond:
//   - 1: the first top-up. param1 0: the highest step it reaches; param1 1:
//     the step of exactly this sum, sent by mail (mail not ported). With
//     pre_activity_id only after that activity gave something.
//   - 2: the sum of the top-ups (param1 0 of the whole activity, 1 of a day,
//     2 of a week); param2 1: each single top-up of exactly the sum of a step.
//   - 31: one step a day, when the sum of the day (param2 0) or one top-up
//     (param2 1) reaches its price. param1 0: a missed day starts it again.
//   - 3: nothing.
//
// Before this net_v2 only noted the activity the billing named, gave every
// award a line asked for without looking at it and put no items into the bag.

const (
	chargeCondFirst = 1
	chargeCondSum   = 2
	chargeCondDays  = 31

	errNoChargeAward int32 = 0x1ae
	errStaleBag      int32 = 0x37
	awardItemProc    int32 = 0x20000010 // bound, the line makes the item
	maxAwardMoney          = 2_000_000_000
	openTypeRole           = 3 // open_time_type: counts from the creation of the role
	daySeconds             = 86400
	chargeMaxSteps         = 32 // steps in a mask
)

func isChargeCond(c int32) bool {
	return c == chargeCondFirst || c == chargeCondSum || c == chargeCondDays
}

// roleBase of a role; empty when there is none.
func roleBase(tx *store.Tx, roleID int64) *uproto.RoleBase {
	rb := &uproto.RoleBase{}
	if raw, ok, _ := tx.Get("base", uproto.KeyI64(roleID)); !ok || decodeMsg(raw, rb) != nil {
		return &uproto.RoleBase{}
	}
	return rb
}

// chargeTempls are the activities in the order of their ids.
func (h *Handler) chargeTempls() []*actTempl {
	var l []*actTempl
	for _, t := range h.actTempls() {
		if isChargeCond(t.Cond) {
			l = append(l, t)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].ID < l[j].ID })
	return l
}

// payWeekBegin is CheckTimeHelper::GetWeekBegin: Monday 05:00.
func payWeekBegin(t int64) int64 {
	d := payDailyBegin(t)
	wd := (int64(time.Unix(d, 0).Weekday()) + 6) % 7 // Monday 0
	return payDailyBegin(d + daySeconds/2 - wd*daySeconds)
}

// chargeOver is QueryChargeAward: the sum of the last day or week is over.
func chargeOver(t *actTempl, ca *uproto.ChargeAwardInfo, now int64) bool {
	if t.Cond != chargeCondSum {
		return false
	}
	switch t.Param1 {
	case 1:
		return payDailyBegin(now) > payDailyBegin(int64(ca.LastAwardTime))
	case 2:
		return payWeekBegin(now) > payWeekBegin(int64(ca.LastAwardTime))
	}
	return false
}

// refreshChargeAward drops the awards of activities that are over. True:
// something changed.
func (h *Handler) refreshChargeAward(acc *uproto.Account, aid []byte, rb *uproto.RoleBase) bool {
	now := h.Now()
	today := payDailyBegin(int64(now))
	changed := false
	templs := h.actTempls()
	keep := acc.ChargeAward[:0:0]
	for _, ca := range acc.ChargeAward {
		t := templs[ca.Tid]
		if t == nil || !isChargeCond(t.Cond) {
			keep = append(keep, ca)
			continue
		}
		if h.actExpired(t, 0, 0, 0, now) || ca.Roleid == rb.Id && h.actExpired(t, rb.CreateTime, 0, 0, now) || chargeOver(t, &ca, int64(now)) {
			log.Printf("remove charge award: aid=%s, roleid=%d, tid=%d", aid, rb.Id, ca.Tid)
			changed = true
			continue
		}
		if t.Cond == chargeCondDays && ca.LastAwardTime != 0 {
			last := payDailyBegin(int64(ca.LastAwardTime))
			was := ca
			switch {
			case last+2*daySeconds <= today && t.Param1 == 0: // a day was missed: from the first step
				ca.AwardQualification, ca.AwardValue, ca.AwardIdx, ca.AwardMask, ca.LastAwardTime = 0, 0, -1, 0, 0
			case last+daySeconds <= today: // a new day
				ca.AwardQualification, ca.AwardValue = 0, 0
			}
			changed = changed || ca != was
		}
		keep = append(keep, ca)
	}
	acc.ChargeAward = keep
	return changed
}

// chargeStep is LocateAward: the highest step n reaches, -1 none.
func (t *actTempl) chargeStep(n int32) int32 {
	for i := len(t.Thresholds) - 1; i >= 0; i-- {
		if t.Thresholds[i] <= n {
			return int32(i)
		}
	}
	return -1
}

// chargeExact is LocateAward2: the step of exactly n, -1 none.
func (t *actTempl) chargeExact(n int32) int32 {
	for i, v := range t.Thresholds {
		if v == n {
			return int32(i)
		}
	}
	return -1
}

// onChargeAward counts a top-up for one activity. False: it gives nothing.
// The second return value is a template mail id to send (cond 1, param1 1).
func onChargeAward(t *actTempl, ca *uproto.ChargeAwardInfo, cash, now int32) (bool, int32) {
	switch t.Cond {
	case chargeCondFirst:
		if ca.LastAwardTime != 0 {
			return false, 0
		}
		switch t.Param1 {
		case 0:
			i := t.chargeStep(cash)
			if i < 0 {
				return false, 0
			}
			ca.AwardValue, ca.AwardIdx, ca.AwardMask, ca.LastAwardTime = cash, i, ca.AwardMask|1<<i, now
			return true, 0
		case 1:
			i := t.chargeExact(cash)
			if i < 0 {
				return false, 0
			}
			ca.AwardValue, ca.AwardIdx, ca.AwardMask, ca.LastAwardTime = cash, i, 0, now
			return true, t.Param2
		}
	case chargeCondSum:
		switch t.Param2 {
		case 0:
			sum := int32(min(int64(ca.AwardValue)+int64(cash), math.MaxInt32))
			for top := t.chargeStep(sum); ca.AwardIdx < top; {
				ca.AwardIdx++
				ca.AwardMask |= 1 << ca.AwardIdx
			}
			ca.AwardValue, ca.LastAwardTime = sum, now
			return true, 0
		case 1:
			if i := t.chargeExact(cash); i >= 0 {
				ca.AwardValue, ca.AwardIdx, ca.AwardMask, ca.LastAwardTime = cash, i, ca.AwardMask|1<<i, now
			}
			return true, 0
		}
	case chargeCondDays:
		if t.Param2 != 0 && t.Param2 != 1 {
			return false, 0
		}
		if ca.AwardQualification != 0 { // the step of today is there
			return true, 0
		}
		i := ca.AwardIdx + 1
		if int(i) >= len(t.Thresholds) || int(i) >= len(t.Prices) {
			return t.Param2 == 0, 0
		}
		sum := cash
		if t.Param2 == 0 {
			sum = int32(min(int64(ca.AwardValue)+int64(cash), math.MaxInt32))
			ca.AwardValue = sum
		}
		if t.Prices[i] <= sum {
			ca.AwardQualification, ca.AwardValue = 1, sum
			ca.AwardIdx, ca.AwardMask, ca.LastAwardTime = i, ca.AwardMask|1<<i, now
		}
		return true, 0
	}
	return false, 0
}

// onChargeActivity counts a top-up of cash for every open activity and returns
// any template mail IDs that should be sent after the transaction commits.
func (h *Handler) onChargeActivity(acc *uproto.Account, aid []byte, rb *uproto.RoleBase, cash int32) []int32 {
	h.refreshChargeAward(acc, aid, rb)
	if cash <= 0 {
		return nil
	}
	now := h.Now()
	before := map[int32]bool{} // activities that gave something before this top-up
	for _, ca := range acc.ChargeAward {
		before[ca.Tid] = true
	}
	var mails []int32
	for _, t := range h.chargeTempls() {
		if len(t.Thresholds) > chargeMaxSteps || h.actExpired(t, rb.CreateTime, 0, 0, now) {
			continue
		}
		own := -1
		for i := range acc.ChargeAward {
			if ca := &acc.ChargeAward[i]; ca.Tid == t.ID && (t.OpenTimeType != openTypeRole || ca.Roleid == rb.Id) {
				own = i
				break
			}
		}
		if own >= 0 {
			ok, mailTid := onChargeAward(t, &acc.ChargeAward[own], cash, now)
			if ok {
				log.Printf("charge award: aid=%s, roleid=%d, tid=%d, %+v", aid, rb.Id, t.ID, acc.ChargeAward[own])
			}
			if mailTid > 0 {
				mails = append(mails, mailTid)
			}
			continue
		}
		if t.Cond == chargeCondFirst && t.PreActivity != 0 && !before[t.PreActivity] {
			continue
		}
		ca := uproto.ChargeAwardInfo{Tid: t.ID, AwardIdx: -1}
		if t.OpenTimeType == openTypeRole {
			if rb.Id <= 0 {
				log.Printf("charge award: aid=%s, tid=%d: no role", aid, t.ID)
				continue
			}
			ca.Roleid = rb.Id
		}
		ok, mailTid := onChargeAward(t, &ca, cash, now)
		if ok {
			acc.ChargeAward = append(acc.ChargeAward, ca)
			log.Printf("charge award: aid=%s, roleid=%d, tid=%d, new %+v", aid, rb.Id, t.ID, ca)
		}
		if mailTid > 0 {
			mails = append(mails, mailTid)
		}
	}
	return mails
}

// onDBAcceptChargeAward is DBAcceptChargeAward::DoRequest: the line asks for
// steps of an activity; what they give comes with the request.
func (h *Handler) onDBAcceptChargeAward(s gnetsrv.Session, _ uint32, body []byte) ([]byte, error) {
	var req uproto.DBAcceptChargeAwardReq
	if err := decodeMsg(body, &req); err != nil {
		return nil, err
	}
	res := uproto.DBAcceptChargeAwardRes{Retcode: errNoChargeAward, Vdata: emptyDeltaVdata(&req.Vdata)}
	var notify *uproto.ChargeAwardNotify
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		accKey := uproto.KeyOctets(req.Accountid)
		raw, ok, err := tx.Get("account", accKey)
		if err != nil || !ok {
			res.Retcode = uproto.ErrDBNotFound
			return nil
		}
		var acc uproto.Account
		if decodeMsg(raw, &acc) != nil {
			res.Retcode = uproto.ErrDBDecode
			return nil
		}
		rb := roleBase(tx, req.Roleid)
		changed := h.refreshChargeAward(&acc, req.Accountid, rb)
		var ca *uproto.ChargeAwardInfo
		for i := range acc.ChargeAward {
			if x := &acc.ChargeAward[i]; x.Tid == req.ActivityTid && (x.Roleid <= 0 || x.Roleid == req.Roleid) {
				ca = x
				break
			}
		}
		vd := &req.Vdata
		switch {
		case !homeBagTimestampOK(tx, req.Roleid, vd):
			res.Retcode = errStaleBag
		case req.Mask == 0 || ca == nil || ca.AwardMask&req.Mask != req.Mask:
			res.Retcode = errNoChargeAward
		default:
			var items []uproto.RoleItem
			for _, x := range req.AwardObjects {
				if x.Count > 0 {
					items = append(items, uproto.RoleItem{Id: x.Tid, Location: x.Location, Pos: -1, TotalCount: x.Count, Proctype: awardItemProc})
				}
			}
			if fits, loc := insertMailItemsIntoBag(&vd.Bag, &res.Vdata.Bag, items); !fits {
				res.Retcode = mailBagFullRetcode(loc)
				res.Vdata = emptyDeltaVdata(vd)
				break
			}
			if req.AwardMoney > 0 {
				vd.Bag.Money = min(vd.Bag.Money+req.AwardMoney, max(vd.Bag.Money, maxAwardMoney))
			}
			if req.AwardBindCash > 0 {
				vd.Bag.BindCash = int32(min(int64(vd.Bag.BindCash)+int64(req.AwardBindCash), maxAwardMoney))
			}
			syncAccountCashUsed(&acc, vd)
			ca.AwardMask &^= req.Mask
			changed = true
			if err := tx.Put("bag", uproto.KeyI64(req.Roleid), encodeMsg(&vd.Bag)); err != nil {
				return err
			}
			res.Vdata.Bag.Money, res.Vdata.Bag.BindCash = vd.Bag.Money, vd.Bag.BindCash
			res.Vdata.CashTotal, res.Vdata.CashUsed, res.Vdata.CashSerial = accountCashTotal(&acc), acc.CashUsed, acc.CashSerial
			res.Retcode = uproto.ErrSuccess
			log.Printf("charge award taken: aid=%s, roleid=%d, tid=%d, mask=%d, money %d, bind cash %d, items %v",
				req.Accountid, req.Roleid, req.ActivityTid, req.Mask, req.AwardMoney, req.AwardBindCash, req.AwardObjects)
		}
		if changed {
			if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
				return err
			}
		}
		notify = chargeAwardNotify(&acc, req.Accountid, req.Roleid)
		return nil
	})
	if err != nil {
		res.Retcode, res.Vdata, notify = uproto.ErrDBUnknown, emptyDeltaVdata(&req.Vdata), nil
	}
	if res.Retcode != uproto.ErrSuccess {
		log.Printf("charge award refused: aid=%s, roleid=%d, tid=%d, mask=%d: %d", req.Accountid, req.Roleid, req.ActivityTid, req.Mask, res.Retcode)
	}
	if notify != nil && s != nil {
		_ = s.Send(uproto.TypeChargeAwardNotify, encodeMsg(notify)) // SendChargeAwardNotify
	}
	return encodeMsg(&res), nil
}
