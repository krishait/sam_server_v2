package ctrl

import (
	"fmt"
	"log"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// camp_reward.go (2026-12-07): camp season end = weekly reward mails and camp
// clearing, ported from the original ctrl:
//
//   - CentralCampManager::Update / WeeklyProcess / ClearCampInfo (central):
//     every Monday 05:00 local time, on odd weeks counted from 2017-05-15,
//     DBClearCentralCampInfo, reset the camps and broadcast SyncClearDBToSrc
//     to every source cluster. On load, camps last updated before this week's
//     begin run the same check at once.
//   - SyncClearDBToSrc::Handle -> CampManager::Reward (source): reward level
//     per camp from the camp scores, Camp::PutRewardRoleInfo (all guild
//     members of the camp's guilds + free roles), CampRewardTask sends up to
//     500 template mails per second (PostOffice::SendTemplateMail), then
//     DBClearCampInfo and CampManager::ClearCampInfo (guild camp ids 0,
//     ClearCampRewardState to online members, default camps) and 217 s later
//     CampClearTopListTask (IntimeTopMgr::ClearCampWarTop = top 18).
//
// A ctrl with neither centralcs nor a CentralCtrlClient keeps its camps
// locally (platform_camp.go), so it runs the weekly check itself and rewards
// directly.

const (
	campRewardBatch  = 500 // CampManager::SendReward: 0x1f3 mails per tick
	campWarTopID     = 18  // IntimeTopMgr::ClearCampWarTop
	campTopClearWait = 217 * time.Second
)

type campRewardRole struct {
	roleID int64
	level  uint8
}

type campRewardState struct {
	mu        sync.Mutex
	rewarding bool                // CampManager +0x448
	lists     [2][]campRewardRole // +0x498 camp 1, +0x4a8 camp 2
	levels    [2]int32            // +0x4b8, +0x4bc
	lastDaily int64               // CentralCampManager +0x40
	started   bool
	now       func() time.Time // tests
	tick      time.Duration    // CampRewardTask period
	topWait   time.Duration    // CampClearTopListTask delay
	doneHook  func()           // tests: called after a reward run ended
	templ     *campRewardTempl // tests: template instead of data_base
	mailHook  func(roleID int64, tid, level, mult int32)
}

func newCampRewardState() *campRewardState {
	return &campRewardState{now: time.Now, tick: time.Second, topWait: campTopClearWait}
}

func (s *Server) campRw() *campRewardState { return s.ext.campRw }

func (st *campRewardState) nowTime() time.Time {
	st.mu.Lock()
	f := st.now
	st.mu.Unlock()
	return f()
}

// campMode: "central" (centralcs), "source" (has a central) or "local".
func (s *Server) campMode() string {
	switch {
	case s.cfg.CentralCS:
		return "central"
	case s.cfg.CentralCtrlAddr != "":
		return "source"
	}
	return "local"
}

// campWeekBegin is CheckTimeHelper::GetWeekBegin: Monday 05:00 local time
// (Monday before 05:00 still belongs to the previous week).
func campWeekBegin(t int64) int64 {
	tm := time.Unix(t, 0).In(time.Local)
	wd := int(tm.Weekday())
	var back int
	switch {
	case wd == 1 && tm.Hour() <= 4:
		back = 7
	case wd == 0:
		back = 6
	default:
		back = wd - 1
	}
	d := time.Date(tm.Year(), tm.Month(), tm.Day(), 5, 0, 0, 0, time.Local)
	return d.Unix() - int64(back)*86400
}

// campWeekDiff is CheckTimeHelper::CheckWeekDiff.
func campWeekDiff(a, b int64) int64 {
	z := time.Unix(0, 0).In(time.Local)
	_, off := z.Zone()
	shift := int64(int(z.Weekday())-1)*86400 + int64(off)
	d := (a+shift)/604800 - (b+shift)/604800
	if d < 0 {
		d = -d
	}
	return d
}

// campDailyBegin is CheckTimeHelper::GetDailyBegin: today 05:00 (yesterday
// before 05:00).
func campDailyBegin(t int64) int64 {
	tm := time.Unix(t, 0).In(time.Local)
	d := time.Date(tm.Year(), tm.Month(), tm.Day(), 5, 0, 0, 0, time.Local).Unix()
	if tm.Hour() <= 4 {
		d -= 86400
	}
	return d
}

// campRewardStart runs once the DB link is up: waits for the camps, does the
// load-time check and starts the 60 s CentralCampManager::Update timer.
func (s *Server) campRewardStart() {
	st := s.campRw()
	if st == nil || s.camp == nil {
		return
	}
	st.mu.Lock()
	if st.started {
		st.mu.Unlock()
		return
	}
	st.started = true
	st.lastDaily = campDailyBegin(time.Now().Unix())
	st.mu.Unlock()
	mode := s.campMode()
	if mode == "source" {
		return // sources only react to SyncClearDBToSrc
	}
	for i := 0; i < 600; i++ {
		s.camp.mu.RLock()
		loaded := s.camp.loaded
		s.camp.mu.RUnlock()
		if loaded {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.campLoadCheck()
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for range t.C {
		s.campWeeklyTick()
	}
}

// campLoadCheck is the end of CentralCampManager::AddCamp: camps saved before
// this week's begin -> WeeklyProcess(true).
func (s *Server) campLoadCheck() {
	var last int32
	s.camp.mu.RLock()
	if s.campMode() == "central" {
		for _, ci := range s.camp.camps {
			if ci.UpdateTime > last {
				last = ci.UpdateTime
			}
		}
	} else {
		for _, ci := range s.camp.localCamps {
			if (len(ci.Leagues) > 0 || len(ci.Roles) > 0 || ci.CampScore > 0) && ci.UpdateTime > last {
				last = ci.UpdateTime
			}
		}
	}
	s.camp.mu.RUnlock()
	if last > 0 && int64(last) < campWeekBegin(s.campRw().nowTime().Unix()) {
		s.campWeeklyProcess(true)
	}
}

// campWeeklyTick is the daily part of CentralCampManager::Update.
func (s *Server) campWeeklyTick() {
	st := s.campRw()
	now := st.nowTime()
	st.mu.Lock()
	if now.Unix()-st.lastDaily <= 86399 {
		st.mu.Unlock()
		return
	}
	st.lastDaily += 86400
	st.mu.Unlock()
	tm := now.In(time.Local)
	if tm.Weekday() == time.Monday && tm.Hour() == 5 {
		s.campWeeklyProcess(false)
	}
}

// campWeeklyProcess is CentralCampManager::WeeklyProcess: -1 before the camp
// epoch, 1 when this is a clearing week (odd week since the epoch), else 0.
func (s *Server) campWeeklyProcess(fromLoad bool) int {
	now := s.campRw().nowTime().Unix()
	if s.camp != nil {
		now += int64(s.camp.WeekOffset()) * 7 * 86400
	}
	wbEpoch := campWeekBegin(campEpoch)
	wbNow := campWeekBegin(now)
	if wbNow < wbEpoch {
		return -1
	}
	if campWeekDiff(wbNow, wbEpoch)&1 == 0 {
		return 0
	}
	log.Printf("ctrl[camp] weekly clear (load=%v, mode=%s)", fromLoad, s.campMode())
	if s.campMode() == "central" {
		go s.campCentralClear()
	} else {
		go s.campReward()
	}
	return 1
}

// campCentralClear: DBClearCentralCampInfo, then CentralCampManager::ClearCampInfo.
func (s *Server) campCentralClear() {
	if s.db != nil {
		var res uproto.DBClearCentralCampInfoRes
		if s.homeDBCall(uproto.TypeDBClearCentralCampInfo, &uproto.DBClearCentralCampInfoReq{}, &res) != 0 || res.Retcode != 0 {
			log.Printf("ctrl[camp] DBClearCentralCampInfo failed (ret %d)", res.Retcode)
			return
		}
	}
	c := s.camp
	c.mu.Lock()
	clear(c.camps)
	clear(c.localCamps)
	clear(c.leagueCamp)
	clear(c.roleCamp)
	clear(c.roleScores)
	now := int32(s.campRw().nowTime().Unix())
	for _, cid := range defaultCampIDs {
		c.camps[cid] = uproto.CentralCampInfo{CampId: cid, UpdateTime: now}
	}
	c.ensureDefaultCampsLocked()
	c.mu.Unlock()
	if s.centralHub != nil {
		s.centralHub.BroadcastClusters(uproto.TypeSyncClearDBToSrc, &uproto.SyncClearDBToSrc{})
		s.centralHub.BroadcastClusters(uproto.TypeSyncCentralCampInfo, &uproto.SyncCentralCampInfo{CampInfos: c.snapshotInfos()})
	}
}

// campHandleSyncClearDBToSrc: central -> source (SyncClearDBToSrc::Handle).
func (s *Server) campHandleSyncClearDBToSrc(payload []byte) {
	var msg uproto.SyncClearDBToSrc
	if decodeProto(payload, &msg) != nil {
		return
	}
	s.campReward()
}

type campRewardTempl struct {
	levels int32    // camp_score_award_tool_num
	mail   [2]int32 // camp_score_award_mail_id[0..1]
}

// campTemplate is CampManager::LoadTemplate (CAMP_BATTLE_CONFIG, first record).
func (s *Server) campTemplate() (campRewardTempl, error) {
	var t campRewardTempl
	if st := s.campRw(); st.templ != nil {
		return *st.templ, nil
	}
	el, err := s.elements()
	if err != nil {
		return t, err
	}
	found := false
	eachRecord(el, "CAMP_BATTLE_CONFIG", func(r *gamedata.Record) {
		if found {
			return
		}
		found = true
		t.levels = recInt(r, "camp_score_award_tool_num")
		t.mail[0] = recInt(r, "camp_score_award_mail_id[0]")
		t.mail[1] = recInt(r, "camp_score_award_mail_id[1]")
	})
	if !found {
		return t, fmt.Errorf("CAMP_BATTLE_CONFIG not found")
	}
	return t, nil
}

// campRewardLevels is the level split of CampManager::Reward.
func campRewardLevels(n int32, s1, s2 uint32) (int32, int32) {
	l1, l2 := int32(1), int32(1)
	switch {
	case s1 == 0 && s2 == 0:
		l1, l2 = n/2, n/2
	case s1 == 0:
		l2 = n - 1
	case s2 == 0:
		l1 = n - 1
	default:
		l1 = int32(float32(n)*(float32(s1)/float32(s1+s2)) + 0.5)
		if l1 == 0 {
			l1 = 1
		}
		l2 = n - l1
	}
	return l1, l2
}

// campRewardRoles is Camp::PutRewardRoleInfo: members of the camp's guilds,
// then the camp's other roles not already listed.
func (s *Server) campRewardRoles(ci uproto.CampInfo) []campRewardRole {
	var out []campRewardRole
	seen := map[int64]bool{}
	for _, lid := range ci.Leagues {
		if s.leagues == nil {
			break
		}
		li, ok := s.leagues.Get(lid)
		if !ok {
			continue
		}
		for _, m := range li.Members {
			out = append(out, campRewardRole{roleID: m.Roleid, level: uint8(m.Level)})
			seen[m.Roleid] = true
		}
	}
	for _, rid := range ci.Roles {
		if seen[rid] {
			continue
		}
		seen[rid] = true
		out = append(out, campRewardRole{roleID: rid, level: s.campRoleLevel(rid)})
	}
	return out
}

func (s *Server) campRoleLevel(roleID int64) uint8 {
	if o, ok := s.roles.GetOnline(roleID); ok && o.Level > 0 {
		return o.Level
	}
	if c, ok := s.roles.GetCached(roleID); ok {
		return c.Info.Level
	}
	return 0
}

// campReward is CampManager::Reward + CampRewardTask + DBClearCampInfo.
func (s *Server) campReward() {
	st := s.campRw()
	tpl, err := s.campTemplate()
	if err != nil {
		log.Printf("ctrl[camp] reward template: %v (no reward mails)", err)
	}
	c := s.camp
	c.mu.RLock()
	c1, c2 := cloneCampInfo(c.localCamps[1]), cloneCampInfo(c.localCamps[2])
	c.mu.RUnlock()
	l1, l2 := campRewardLevels(tpl.levels, c1.CampScore, c2.CampScore)
	r1, r2 := s.campRewardRoles(c1), s.campRewardRoles(c2)
	st.mu.Lock()
	if st.rewarding {
		st.mu.Unlock()
		return
	}
	st.rewarding = true
	st.levels = [2]int32{l1, l2}
	st.lists = [2][]campRewardRole{r1, r2}
	st.mu.Unlock()
	log.Printf("ctrl[camp] reward: camp1 score %d level %d roles %d, camp2 score %d level %d roles %d",
		c1.CampScore, l1, len(r1), c2.CampScore, l2, len(r2))
	for !s.campSendReward(tpl) {
		time.Sleep(st.tick)
	}
	ret := uint32(0)
	if s.db != nil {
		var res uproto.DBClearCampInfoRes
		if s.homeDBCall(uproto.TypeDBClearCampInfo, &uproto.DBClearCampInfoReq{}, &res) != 0 {
			ret = 1
		} else {
			ret = res.Retcode
		}
	}
	if ret == 0 {
		s.campClearLocal()
	} else {
		log.Printf("ctrl[camp] DBClearCampInfo failed (ret %d)", ret)
	}
	st.mu.Lock()
	st.rewarding = false
	hook := st.doneHook
	st.mu.Unlock()
	if hook != nil {
		hook()
	}
}

// campSendReward is CampManager::SendReward: true when both lists are empty.
func (s *Server) campSendReward(tpl campRewardTempl) bool {
	st := s.campRw()
	type job struct {
		r          campRewardRole
		tid, level int32
	}
	var jobs []job
	st.mu.Lock()
	n := 0
	done := true
	for i := 0; i < 2 && done; i++ {
		for len(st.lists[i]) > 0 {
			n++
			if n > campRewardBatch {
				done = false
				break
			}
			jobs = append(jobs, job{st.lists[i][0], tpl.mail[i], st.levels[i]})
			st.lists[i] = st.lists[i][1:]
		}
	}
	hook := st.mailHook
	st.mu.Unlock()
	for _, j := range jobs {
		if hook != nil {
			hook(j.r.roleID, j.tid, int32(j.r.level), j.level)
			continue
		}
		s.sendTemplateMail(j.r.roleID, j.tid, nil, 0, int32(j.r.level), j.level)
	}
	return done
}

// sendTemplateMail is PostOffice::SendTemplateMail + BuildTemplateMail: a
// SYSTEM_MAIL_CONFIG mail, items x mult, exp override (or base_exp scaled by
// TASK_FIX_CONFIG for the role level). Sender = template id, sender type 3.
func (s *Server) sendTemplateMail(roleID int64, tid int32, title []byte, exp, level, mult int32) bool {
	m, ok := s.buildTemplateMail(roleID, tid, title, exp, level, mult)
	if !ok {
		return false
	}
	s.postOffice.HandleSystemSendMail(encodeMsgLocal(&uproto.SystemSendMail{Mail: m}))
	return true
}

// buildTemplateMail is PostOffice::BuildTemplateMail (see sendTemplateMail).
func (s *Server) buildTemplateMail(roleID int64, tid int32, title []byte, exp, level, mult int32) (uproto.Mail, bool) {
	if s.postOffice == nil || roleID <= 0 || tid <= 0 {
		return uproto.Mail{}, false
	}
	el, err := s.elements()
	if err != nil {
		return uproto.Mail{}, false
	}
	r, err := el.GetByName("SYSTEM_MAIL_CONFIG", uint32(tid))
	if err != nil {
		return uproto.Mail{}, false
	}
	m := uproto.Mail{Header: uproto.MailHeader{Sender: int64(tid), SenderType: 3, Receiver: roleID, Title: append([]byte(nil), title...)}}
	for i := 0; i < 5; i++ {
		id := recInt(r, fmt.Sprintf("items[%d].item_tid", i))
		cnt := recInt(r, fmt.Sprintf("items[%d].item_count", i)) * mult
		if id <= 0 || cnt == 0 {
			continue
		}
		it, err := s.AdminWholeServerMailItem(id, cnt)
		if err != nil {
			it = uproto.RoleItem{Id: id, TotalCount: cnt}
		}
		it.Pos = 0
		it.Proctype = 0x10
		m.AttachObjs = append(m.AttachObjs, it)
		m.Header.Attribute |= 0x02
	}
	if v := recInt(r, "money"); v > 0 {
		m.AttachMoney = int64(v)
		m.Header.Attribute |= 0x04
	}
	if v := recInt(r, "bind_cash"); v > 0 {
		m.AttachBindCash = int64(v)
		m.Header.Attribute |= 0x08
	}
	if v := recInt(r, "exp"); v > 0 {
		m.AttachExp = int64(v)
		m.Header.Attribute |= 0x10
	}
	if exp != 0 {
		m.AttachExp = int64(exp)
		m.Header.Attribute |= 0x10
	} else if base, cfg := recInt(r, "base_exp"), recInt(r, "exp_ratio_cfg_id"); base > 0 && cfg > 0 && level > 0 && level <= 200 {
		if fr, err := el.GetByName("TASK_FIX_CONFIG", uint32(cfg)); err == nil {
			f, _ := fr.Float(fmt.Sprintf("task_exp_factor[%d]", level-1))
			m.AttachExp = int64(float32(base) * float32(f))
			m.Header.Attribute |= 0x10
		}
	}
	return m, true
}

// campClearLocal is CampManager::ClearCampInfo (+ Camp::ClearCampInfo).
func (s *Server) campClearLocal() {
	c := s.camp
	c.mu.Lock()
	var leagues, roles []int64
	for _, ci := range c.localCamps {
		leagues = append(leagues, ci.Leagues...)
		roles = append(roles, ci.Roles...)
	}
	clear(c.localCamps)
	clear(c.leagueCamp)
	clear(c.roleCamp)
	clear(c.roleScores)
	clear(c.clearedRewards)
	if !s.cfg.CentralCS {
		clear(c.camps)
	}
	c.ensureDefaultCampsLocked()
	c.mu.Unlock()

	notified := map[int64]bool{}
	notify := func(rid int64) {
		if notified[rid] {
			return
		}
		notified[rid] = true
		if o, ok := s.roles.GetOnline(rid); ok && o.LineID > 0 && s.lines != nil {
			_ = s.lines.SendProtoToLine(o.LineID, uproto.TypeClearCampRewardState, &uproto.ClearCampRewardState{Roleid: rid})
		}
	}
	for _, lid := range leagues {
		if s.leagues == nil {
			break
		}
		li, ok := s.leagues.Get(lid)
		if !ok {
			continue
		}
		if li.CampId != 0 {
			if rc := s.leagues.PersistCampID(s, 0, lid, 0, 0); rc != uint32(uproto.ErrSuccess) {
				s.leagues.SetCampID(lid, 0)
			}
		}
		for _, m := range li.Members {
			notify(m.Roleid)
		}
	}
	for _, rid := range roles {
		notify(rid)
	}
	if s.lines != nil {
		s.lines.BroadcastProto(uproto.TypeAllCampScoreSync, &uproto.AllCampScoreSync{CampScores: c.CampScores()}, 0)
	}
	time.AfterFunc(s.campRw().topWait, s.campClearWarTop)
}

// campClearWarTop is IntimeTopMgr::ClearCampWarTop (only once the tops are loaded).
func (s *Server) campClearWarTop() {
	if s.tops == nil {
		return
	}
	t := s.tops
	t.mu.Lock()
	tbl, ok := t.intimeTables[campWarTopID]
	if !t.loaded || !ok {
		t.mu.Unlock()
		return
	}
	tbl.Items = nil
	tbl.ClearTime = s.campRw().nowTime().Unix()
	t.dirty[campWarTopID] = true
	t.mu.Unlock()
	go t.FlushToDB(s)
}
