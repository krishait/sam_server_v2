package ctrl

import (
	"os"
	"sync"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func TestCampRewardLevels(t *testing.T) {
	cases := []struct {
		n      int32
		s1, s2 uint32
		l1, l2 int32
	}{
		{30, 0, 0, 15, 15},
		{30, 0, 5, 1, 29},
		{30, 5, 0, 29, 1},
		{30, 30, 10, 23, 7},
		{30, 1, 1000, 1, 29},
	}
	for _, c := range cases {
		if l1, l2 := campRewardLevels(c.n, c.s1, c.s2); l1 != c.l1 || l2 != c.l2 {
			t.Fatalf("levels(%d,%d,%d) = %d,%d want %d,%d", c.n, c.s1, c.s2, l1, l2, c.l1, c.l2)
		}
	}
}

func TestCampWeekHelpers(t *testing.T) {
	mon := time.Date(2026, 12, 7, 5, 0, 0, 0, time.Local) // Monday
	if got := campWeekBegin(mon.Unix()); got != mon.Unix() {
		t.Fatalf("week begin of Monday 05:00 = %v", time.Unix(got, 0))
	}
	if got := campWeekBegin(mon.Add(-time.Minute).Unix()); got != mon.AddDate(0, 0, -7).Unix() {
		t.Fatalf("week begin of Monday 04:59 = %v", time.Unix(got, 0))
	}
	if got := campWeekBegin(mon.AddDate(0, 0, 6).Add(18 * time.Hour).Unix()); got != mon.Unix() {
		t.Fatalf("week begin of Sunday 23:00 = %v", time.Unix(got, 0))
	}
	a := campWeekBegin(mon.Unix())
	if d := campWeekDiff(a, a-604800*3); d != 3 {
		t.Fatalf("week diff = %d", d)
	}
}

func TestCampWeeklyRewardAndClear(t *testing.T) {
	ds := startDualClusterStack(t, 1, false, "")
	s := ds.ctrl
	if s.campMode() != "local" {
		t.Fatalf("mode %s", s.campMode())
	}
	leaderID, memberID, freeID := int64(650001), int64(650002), int64(650009)
	ic := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	oc := []byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	seedCrossTestPlayer(t, ds.st, []byte("uid_cr_ldr"), leaderID, "Leader", 1)
	loginTestPlayer(t, ds, []byte("uid_cr_ldr"), leaderID, 5401, ic, oc)
	leagueID := int64(8101)
	seedLeagueForCampTest(t, ds, uproto.LeagueInfo{
		LeagueId: leagueID, LeagueName: uproto.EncodeUTF16LE("CampRw"), Level: 2, ChairmanId: leaderID,
		Members: []uproto.LeagueMemberInfo{
			{Roleid: leaderID, Caste: leagueCasteChairman, Level: 50, Name: uproto.EncodeUTF16LE("Leader")},
			{Roleid: memberID, Caste: leagueCasteMember, Level: 40, Name: uproto.EncodeUTF16LE("Member")},
		},
	})
	_ = ds.gate.pc.SendProto(uproto.TypeJoinCamp, &uproto.JoinCamp{Roleid: leaderID, UclientSid: 5401, CampID: 1})
	fr := waitCrossProto(t, ds.gate, uproto.TypeJoinCampRe)
	var jr uproto.JoinCampRe
	if decodeProto(fr.payload, &jr) != nil || jr.Retcode != 0 {
		t.Fatalf("join %+v", jr)
	}
	// camp 1: 1 (join) + 29, camp 2: 10 with one free role
	_ = ds.line.pc.SendProto(uproto.TypeGAddCampRes, &uproto.GAddCampRes{Roleid: leaderID, CampID: 1, ResType: 1, ResNum: 29})
	_ = ds.line.pc.SendProto(uproto.TypeGAddCampRes, &uproto.GAddCampRes{Roleid: freeID, CampID: 2, ResType: 1, ResNum: 10})
	deadline := time.Now().Add(3 * time.Second)
	for {
		s.camp.mu.RLock()
		ok := s.camp.localCamps[1].CampScore == 30 && s.camp.localCamps[2].CampScore == 10
		s.camp.mu.RUnlock()
		if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("camp scores not applied")
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.camp.mu.Lock()
	c2 := s.camp.localCamps[2]
	c2.Roles = append(c2.Roles, freeID)
	s.camp.localCamps[2] = c2
	s.camp.roleCamp[freeID] = 2
	s.camp.mu.Unlock()

	// camp war top with one entry
	for i := 0; i < 300; i++ {
		s.tops.mu.RLock()
		loaded := s.tops.loaded
		s.tops.mu.RUnlock()
		if loaded {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.tops.TryUpdateIntimeTop(campWarTopID, leaderID, 100, 0, 0, 0, []byte("L"), 0, 0, 0, nil)

	type mail struct {
		role             int64
		tid, level, mult int32
	}
	var mu sync.Mutex
	var mails []mail
	st := s.campRw()
	st.mu.Lock()
	st.templ = &campRewardTempl{levels: 30, mail: [2]int32{9001, 9002}}
	st.mailHook = func(r int64, tid, level, mult int32) {
		mu.Lock()
		mails = append(mails, mail{r, tid, level, mult})
		mu.Unlock()
	}
	st.topWait = 50 * time.Millisecond
	st.tick = time.Millisecond
	st.mu.Unlock()

	s.campReward()

	got := map[int64]mail{}
	for _, m := range mails {
		got[m.role] = m
	}
	if len(mails) != 3 ||
		got[leaderID] != (mail{leaderID, 9001, 50, 23}) ||
		got[memberID] != (mail{memberID, 9001, 40, 23}) ||
		got[freeID].tid != 9002 || got[freeID].mult != 7 {
		t.Fatalf("reward mails %+v", mails)
	}
	if s.camp.GetCampID(leaderID) != 0 || s.camp.GetCampID(freeID) != 0 {
		t.Fatal("camp ids not cleared")
	}
	s.camp.mu.RLock()
	c1 := s.camp.localCamps[1]
	s.camp.mu.RUnlock()
	if c1.CampScore != 0 || len(c1.Leagues) != 0 {
		t.Fatalf("camp 1 after clear %+v", c1)
	}
	if li, _ := s.leagues.Get(leagueID); li.CampId != 0 {
		t.Fatalf("league camp %d", li.CampId)
	}
	var persisted uproto.LeagueInfo
	var campRows int
	_ = ds.st.ReadTx(func(tx *store.Tx) error {
		if v, ok, _ := tx.Get("league", uproto.KeyI64(leagueID)); ok {
			_ = decodeProto(v, &persisted)
		}
		return tx.Walk("camp", func(_, _ []byte) error { campRows++; return nil })
	})
	if persisted.CampId != 0 || campRows != 0 {
		t.Fatalf("db: league camp %d, camp rows %d", persisted.CampId, campRows)
	}
	waitProtoMatching(t, ds.line, uproto.TypeClearCampRewardState, func(b []byte) bool {
		var m uproto.ClearCampRewardState
		return decodeProto(b, &m) == nil && m.Roleid == leaderID
	})
	deadline = time.Now().Add(2 * time.Second)
	for {
		s.tops.mu.RLock()
		n := len(s.tops.intimeTables[campWarTopID].Items)
		s.tops.mu.RUnlock()
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("camp war top not cleared")
		}
		time.Sleep(10 * time.Millisecond)
	}

	// weekly check: odd week since the epoch clears, even week does not
	done := make(chan struct{}, 4)
	st.mu.Lock()
	st.doneHook = func() { done <- struct{}{} }
	st.mu.Unlock()
	wb := campWeekBegin(campEpoch)
	var odd, even int64
	for k := int64(400); odd == 0 || even == 0; k++ {
		t0 := campWeekBegin(wb+k*604800+7200) + 60
		if campWeekDiff(campWeekBegin(t0), wb)&1 == 1 {
			odd = t0
		} else {
			even = t0
		}
	}
	st.mu.Lock()
	st.now = func() time.Time { return time.Unix(even, 0) }
	st.mu.Unlock()
	if r := s.campWeeklyProcess(false); r != 0 {
		t.Fatalf("even week -> %d", r)
	}
	st.mu.Lock()
	st.now = func() time.Time { return time.Unix(odd, 0) }
	st.lastDaily = campDailyBegin(odd) - 86400
	st.mu.Unlock()
	s.campWeeklyTick() // Monday 05:01 of an odd week
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("weekly tick did not reward")
	}
}

func TestCampTemplateRealData(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{ext: &extManagers{campRw: newCampRewardState()}}
	s.setElements(el)
	tpl, err := s.campTemplate()
	if err != nil || tpl.levels <= 0 || tpl.mail[0] <= 0 || tpl.mail[1] <= 0 {
		t.Fatalf("template %+v %v", tpl, err)
	}
	r, err := el.GetByName("SYSTEM_MAIL_CONFIG", uint32(tpl.mail[0]))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("camp template %+v, mail %d item %d x%d", tpl, tpl.mail[0], recInt(r, "items[0].item_tid"), recInt(r, "items[0].item_count"))
}
