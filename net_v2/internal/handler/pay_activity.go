package handler

import (
	"bufio"
	"encoding/binary"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

// pay_activity.go (2026-12-08): the "pay activity" part of the original
// gamedb AddCash::Handle (OnPayActivity + PayActivityNotify).
//
// A charge item that names an activity (billing AddCash goods_type 0,
// activity_tid > 0, e.g. com.longtugame.jymf.y1 = MonthlyCard 14,
// com.longtugame.jymf.z1 = WeekCard 32) adds a RoleActivityRecord to the
// role detail, and gamedb tells ctrl PayActivityNotify{roleid, tid, idx,
// record_time}; ctrl passes it to the role's line, gs starts the card task
// and refuses another purchase while the card runs. Before this net_v2 only
// added the topazes, so the task never started and the pack could be bought
// again.
//
// Templates: act_templ.txt of the original gamedb (AwardActivityManager,
// tab file: types row, names row, rows). Fields used here:
// id, open_time_type, time_begin, time_end, delay, period, award_cond,
// award_cond_param1, invisible_server_list, visible_server, visible_role,
// threshold_list. The file is re-read when its mtime changes (the original
// UpdateManager also reloads it).
//
// OnPayActivity(rb, rd, tid, idx, &time):
//   - no template -> "activity not found", nothing;
//   - IsActivityExpire -> "activity is expire", nothing;
//   - award_cond must be 5, 8, 11, 12 or 14 ("activity condition err");
//   - a record with the same tid and idx: cond != 12 -> "activity exist"
//     (bought once), cond 12 keeps the newest record_time;
//   - cond 12 (cards): time = max(last + 30 days (param1 0) or 7 days
//     (param1 != 0), CheckTimeHelper::GetDailyBegin(now)), i.e. a card bought
//     while one runs is queued after it;
//   - cond 11: param1 1 -> template mail threshold_list[idx] through ctrl
//     (DBCallSendTemplateMail), no record; param1 2 -> success, no record;
//   - else a RoleActivityRecord{tid, idx, time} is added.

const (
	payCondOnce1   = 5
	payCondOnce2   = 8
	payCondGift    = 11
	payCondCard    = 12
	payCondOnce3   = 14
	payCardMonth   = 30 * 86400 // 0x278d00
	payCardWeek    = 7 * 86400  // 0x93a80
	actTemplName   = "act_templ.txt"
	actTemplReload = 30 * time.Second
)

// actTempl is the part of AwardActivityTempl the pay activities need.
type actTempl struct {
	ID            int32
	OpenTimeType  int32
	TimeBegin     int32
	TimeEnd       int32
	Delay         int32
	Period        int32
	Cond          int32
	Param1        int32
	Param2        int32
	PreActivity   int32 // pre_activity_id
	VisibleServer int32
	VisibleRole   int32
	Invisible     []int32
	Thresholds    []int32
	Prices        []int32 // award_price_list
}

// isPayCond: award conditions OnPayActivity accepts.
func isPayCond(c int32) bool {
	switch c {
	case payCondOnce1, payCondOnce2, payCondGift, payCondCard, payCondOnce3:
		return true
	}
	return false
}

// builtinActTempl is used only when no act_templ.txt is found, so the two
// card packs still work: MonthlyCard 14 and WeekCard 32 from the original
// act_templ.txt.
var builtinActTempl = map[int32]*actTempl{
	14: {ID: 14, Cond: payCondCard, Param1: 0},
	32: {ID: 32, Cond: payCondCard, Param1: 1},
}

type actTemplCache struct {
	mu      sync.Mutex
	path    string
	mtime   time.Time
	checked time.Time
	templ   map[int32]*actTempl
	warned  bool
}

var actTemplByHandler sync.Map // *Handler -> *actTemplCache

func (h *Handler) actTempls() map[int32]*actTempl {
	v, _ := actTemplByHandler.LoadOrStore(h, &actTemplCache{})
	c := v.(*actTemplCache)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if c.templ != nil && now.Sub(c.checked) < actTemplReload {
		return c.templ
	}
	c.checked = now
	path := h.actTemplPath()
	if path == "" {
		if !c.warned {
			log.Printf("pay activity: %s not found (set act_templ in the db config); only MonthlyCard 14 / WeekCard 32 are known", actTemplName)
			c.warned = true
		}
		c.templ = builtinActTempl
		return c.templ
	}
	st, err := os.Stat(path)
	if err != nil {
		if c.templ == nil {
			c.templ = builtinActTempl
		}
		return c.templ
	}
	if c.templ != nil && path == c.path && st.ModTime().Equal(c.mtime) {
		return c.templ
	}
	m, err := loadActTempl(path)
	if err != nil {
		log.Printf("pay activity: %s: %v", path, err)
		if c.templ == nil {
			c.templ = builtinActTempl
		}
		return c.templ
	}
	log.Printf("pay activity: loaded %d activities from %s", len(m), path)
	c.path, c.mtime, c.templ = path, st.ModTime(), m
	return m
}

// actTemplPath: [db] act_templ, else act_templ.txt next to the data dir, the
// database, the working dir or db/ (the original gamedb reads it from its
// working dir).
func (h *Handler) actTemplPath() string {
	var cands []string
	if h.Cfg.ActTempl != "" {
		cands = append(cands, h.Cfg.ActTempl)
	}
	if h.Cfg.DataDir != "" {
		cands = append(cands, filepath.Join(h.Cfg.DataDir, actTemplName))
	}
	if h.Cfg.DBPath != "" {
		cands = append(cands, filepath.Join(filepath.Dir(h.Cfg.DBPath), actTemplName))
	}
	cands = append(cands, actTemplName, filepath.Join("db", actTemplName), filepath.Join("config", "tab", actTemplName))
	for _, p := range cands {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func loadActTempl(path string) (map[int32]*actTempl, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	var names map[string]int
	line := 0
	out := map[int32]*actTempl{}
	for sc.Scan() {
		line++
		cols := strings.Split(strings.TrimRight(sc.Text(), "\r"), "\t")
		if line == 1 { // types
			continue
		}
		if line == 2 {
			names = map[string]int{}
			for i, n := range cols {
				names[strings.TrimSpace(n)] = i
			}
			continue
		}
		get := func(n string) string {
			if i, ok := names[n]; ok && i < len(cols) {
				return strings.TrimSpace(cols[i])
			}
			return ""
		}
		num := func(n string) int32 {
			v, _ := strconv.Atoi(get(n))
			return int32(v)
		}
		if get("id") == "" {
			continue
		}
		t := &actTempl{
			ID:            num("id"),
			OpenTimeType:  num("open_time_type"),
			TimeBegin:     actTemplTime(get("time_begin")),
			TimeEnd:       actTemplTime(get("time_end")),
			Delay:         num("delay"),
			Period:        num("period"),
			Cond:          num("award_cond"),
			Param1:        num("award_cond_param1"),
			Param2:        num("award_cond_param2"),
			PreActivity:   num("pre_activity_id"),
			VisibleServer: num("visible_server"),
			VisibleRole:   num("visible_role"),
			Invisible:     actTemplInts(get("invisible_server_list")),
			Thresholds:    actTemplInts(get("threshold_list")),
			Prices:        actTemplInts(get("award_price_list")),
		}
		out[t.ID] = t
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// actTemplTime parses "2017/08/11-00:00:00" in server local time
// (AwardActivityManager::make_timestamp); "0" or empty is 0.
func actTemplTime(s string) int32 {
	if s == "" || s == "0" {
		return 0
	}
	for _, layout := range []string{"2006/01/02-15:04:05", "2006/1/2-15:04:05", "2006/01/02-15:04", "2006/1/2-15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return int32(t.Unix())
		}
	}
	v, _ := strconv.Atoi(s)
	return int32(v)
}

func actTemplInts(s string) []int32 {
	var out []int32
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		if v, err := strconv.Atoi(p); err == nil {
			out = append(out, int32(v))
		}
	}
	return out
}

// payDailyBegin is CheckTimeHelper::GetDailyBegin: today 05:00 local
// (yesterday's 05:00 before 05:00).
func payDailyBegin(t int64) int64 {
	tm := time.Unix(t, 0).In(time.Local)
	d := time.Date(tm.Year(), tm.Month(), tm.Day(), 5, 0, 0, 0, time.Local).Unix()
	if tm.Hour() <= 4 {
		d -= 86400
	}
	return d
}

// roleReturnData reads RoleDetail.return_data like the original DataWrapper:
// int32, char (returned role), int32 (return time), little endian.
func roleReturnData(b []byte) (returned int8, returnTime int32) {
	if len(b) >= 5 {
		returned = int8(b[4])
	}
	if len(b) >= 9 {
		returnTime = int32(binary.LittleEndian.Uint32(b[5:9]))
	}
	return
}

// actVisible is CheckActivityVisible. net_v2 is never a "return" server
// (DBServer::IsReturnCS false).
func (h *Handler) actVisible(t *actTempl, returned int8) bool {
	for _, id := range t.Invisible {
		if id == h.Cfg.ClusterID {
			return false
		}
	}
	switch t.VisibleServer {
	case 0, 1:
	default: // 2 = only on a return server
		return false
	}
	switch t.VisibleRole {
	case 0:
	case 1:
		if returned != 0 {
			return false
		}
	case 2:
		if returned == 0 {
			return false
		}
	default:
		return false
	}
	return true
}

// actExpired is IsActivityExpire(templ, role create time, returned, return
// time). open_time_type 2 counts from the DB open time, which net_v2 does
// not keep (0 here; no pay activity of the original table uses it).
func (h *Handler) actExpired(t *actTempl, createTime int32, returned int8, returnTime int32, now int32) bool {
	if !h.actVisible(t, returned) {
		return true
	}
	since := func(base int32) bool {
		if t.Period != 0 && base+t.Period*3600 < now {
			return true
		}
		if t.Delay != 0 && base+t.Delay*3600 > now {
			return true
		}
		return false
	}
	switch t.OpenTimeType {
	case 1:
		return t.TimeBegin > now || t.TimeEnd < now
	case 2:
		return since(0)
	case 3:
		if createTime == 0 {
			return false
		}
		return since(createTime)
	case 5:
		return since(returnTime)
	}
	return false // 0, 4 and unknown types
}

// payActivityResult is what AddCash sends after the transaction.
type payActivityResult struct {
	notify  *uproto.PayActivityNotify
	mailTid int32 // cond 11 / param1 1: DBCallSendTemplateMail
}

// applyPayActivity is OnPayActivity inside the AddCash transaction. It
// changes the detail row only on success.
func (h *Handler) applyPayActivity(tx *store.Tx, p *uproto.AddCash) payActivityResult {
	var res payActivityResult
	t := h.actTempls()[p.ActivityTid]
	if t == nil {
		log.Printf("OnPayActivity, aid=%s, roleid=%d, tid=%d, idx=%d, activity not found", p.Accountid, p.Roleid, p.ActivityTid, p.ActivityIdx)
		return res
	}
	key := uproto.KeyI64(p.Roleid)
	dRaw, ok, err := tx.Get("detail", key)
	if err != nil || !ok {
		log.Printf("OnPayActivity, aid=%s, roleid=%d, tid=%d, idx=%d, role detail not found", p.Accountid, p.Roleid, p.ActivityTid, p.ActivityIdx)
		return res
	}
	var rd uproto.RoleDetail
	if decodeMsg(dRaw, &rd) != nil {
		log.Printf("OnPayActivity, roleid=%d: bad role detail", p.Roleid)
		return res
	}
	var createTime int32
	if bRaw, ok, _ := tx.Get("base", key); ok {
		var rb uproto.RoleBase
		if decodeMsg(bRaw, &rb) == nil {
			createTime = rb.CreateTime
		}
	}
	returned, returnTime := roleReturnData(rd.ReturnData)
	now := h.Now()
	if h.actExpired(t, createTime, returned, returnTime, now) {
		log.Printf("OnPayActivity, aid=%s, roleid=%d, tid=%d, idx=%d, activity is expire", p.Accountid, p.Roleid, p.ActivityTid, p.ActivityIdx)
		return res
	}
	if !isPayCond(t.Cond) {
		log.Printf("OnPayActivity, aid=%s, roleid=%d, tid=%d, idx=%d, cond=%d, activity condition err", p.Accountid, p.Roleid, p.ActivityTid, p.ActivityIdx, t.Cond)
		return res
	}
	daily := int32(payDailyBegin(int64(now)))
	var last int32
	for _, r := range rd.RoleActivityRecord {
		if r.Id != p.ActivityTid || r.Index != p.ActivityIdx {
			continue
		}
		if t.Cond != payCondCard {
			log.Printf("OnPayActivity, aid=%s, roleid=%d, tid=%d, idx=%d, activity exist", p.Accountid, p.Roleid, p.ActivityTid, p.ActivityIdx)
			return res
		}
		if r.RecordTime > last {
			last = r.RecordTime
		}
	}
	var recTime int32
	switch t.Cond {
	case payCondCard:
		span := int32(payCardMonth)
		if t.Param1 != 0 {
			span = payCardWeek
		}
		recTime = daily
		if last+span > daily {
			recTime = last + span
		}
	case payCondGift:
		switch t.Param1 {
		case 1: // SendActivityMail
			if p.ActivityIdx < 0 || int(p.ActivityIdx) >= len(t.Thresholds) {
				log.Printf("SendActivityMail, roleid=%d tid=%d idx=%d", p.Roleid, p.ActivityTid, p.ActivityIdx)
				return res
			}
			res.mailTid = t.Thresholds[p.ActivityIdx]
			return res
		case 2:
			res.notify = &uproto.PayActivityNotify{Roleid: p.Roleid, ActivityTid: p.ActivityTid, ActivityIndex: p.ActivityIdx}
			return res
		}
	}
	rd.RoleActivityRecord = append(rd.RoleActivityRecord, uproto.RoleActivityRecord{Id: p.ActivityTid, Index: p.ActivityIdx, RecordTime: recTime})
	if err := tx.Put("detail", key, encodeMsg(&rd)); err != nil {
		log.Printf("OnPayActivity, roleid=%d: detail not written: %v", p.Roleid, err)
		return res
	}
	log.Printf("pay_activity: aid=%s, roleid=%d, tid=%d, idx=%d, record_time=%d", p.Accountid, p.Roleid, p.ActivityTid, p.ActivityIdx, recTime)
	res.notify = &uproto.PayActivityNotify{Roleid: p.Roleid, ActivityTid: p.ActivityTid, ActivityIndex: p.ActivityIdx, RecordTime: recTime}
	return res
}

// chargeAwardNotify is SendChargeAwardNotify: the account's charge awards
// of this role (or of the whole account) and cash_add.
func chargeAwardNotify(acc *uproto.Account, aid []byte, roleid int64) *uproto.ChargeAwardNotify {
	n := &uproto.ChargeAwardNotify{Accountid: aid, Roleid: roleid, CashAdd: acc.CashAdd}
	for _, ca := range acc.ChargeAward {
		if ca.Roleid == 0 || ca.Roleid == roleid {
			n.Award = append(n.Award, ca)
		}
	}
	return n
}
