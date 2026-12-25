package ctrl

import (
	"os"
	"testing"
	"time"

	"samnet/internal/uproto"
)

func TestTopMaskAt(t *testing.T) {
	at := func(day, h, min int) time.Time { return time.Date(2026, 12, day, h, min, 0, 0, time.Local) }
	for _, c := range []struct {
		t    time.Time
		want int32
	}{{at(28, 4, 59), 4}, {at(28, 5, 0), 0x1c}, {at(28, 6, 0), 4}, {at(29, 5, 30), 0xc}, {at(27, 5, 0), 0xc}} { // the 28th is a Monday
		if got := topMaskAt(c.t); got != c.want {
			t.Errorf("%v: mask %#x, want %#x", c.t, got, c.want)
		}
	}
	if topHour(at(28, 5, 1)) != topHour(at(28, 5, 59)) || topHour(at(28, 5, 59)) == topHour(at(28, 6, 0)) || topHour(at(28, 5, 0)) == topHour(at(29, 5, 0)) {
		t.Error("topHour does not tell the hours apart")
	}
}

func TestTopSnapshots(t *testing.T) {
	s := NewServer(Config{ClusterID: 2}, nil)
	m := s.tops
	put := func(tid int32, role, v int64) { m.TryUpdateIntimeTop(tid, role, v, 0, 0, 0, nil, 1, 0, 0, nil) }
	ids := func(tid int32) (l []int64) {
		for _, it := range m.snapshotTables[tid].Items {
			l = append(l, it.Roleid, int64(it.Oldrank))
		}
		return
	}
	is := func(what string, got []int64, want ...int64) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: %v, want %v", what, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: %v, want %v", what, got, want)
			}
		}
	}
	if r := m.GetSnapshotForTitle(4); r.Retcode != 1 || len(r.Tables) != 0 {
		t.Fatalf("before the load: %+v", r)
	}
	m.loaded = true
	put(1, 7, 50)
	put(1, 8, 40)
	put(12, 7, 5)
	is("before the first snapshot", ids(2001), 7, 1, 8, 2)
	m.RefreshSnapshots(s, 4)
	is("the first snapshot has no old places", ids(2001), 7, 0, 8, 0)
	is("murders", ids(2012), 7, 0)
	if tb := m.intimeTables[12]; len(tb.Items) != 0 {
		t.Fatalf("the murders go on after the snapshot: %+v", tb)
	}
	put(1, 8, 60)
	put(1, 9, 55)
	is("live changes wait for the next hour", ids(2001), 7, 0, 8, 0)
	m.RefreshSnapshots(s, 4)
	is("the next snapshot", ids(2001), 8, 2, 9, 0, 7, 1)
	is("an hour without murders", ids(2012))
	put(12, 9, 1)
	is("an empty snapshot is one too", ids(2012))

	r := m.GetSnapshotForTitle(4)
	if r.Retcode != 0 || len(r.Tables) != 1 || r.Tables[0].Id != 2001 || len(r.Tables[0].Items) != 3 {
		t.Fatalf("tables for the line: %+v", r)
	}
	if r := m.GetSnapshotForTitle(0); r.Retcode != 1 {
		t.Fatalf("mask 0: %+v", r)
	}
}

func TestWeeklyFlowers(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	s := NewServer(Config{ClusterID: 2, BaseDataPath: path}, nil)
	m := s.tops
	var got []uproto.Mail
	m.awardSent = func(mail *uproto.Mail) { got = append(got, *mail) }
	m.loaded = true
	for i := int64(1); i <= 102; i++ {
		m.TryUpdateIntimeTop(flowersTopID, i, 1000-i, i, 0, 0, uproto.EncodeUTF16LE("Ann"), 1, 1, 0, nil)
	}
	now := time.Now()
	m.missedWeek(s, now)
	if len(got) != 0 {
		t.Fatalf("a fresh table was closed: %d mails", len(got))
	}
	m.RefreshSnapshots(s, 4)
	if len(m.intimeTables[flowersTopID].Items) != 102 || len(got) != 0 {
		t.Fatal("the hourly snapshot touched the flowers")
	}
	m.intimeTables[flowersTopID].ClearTime = campWeekBegin(now.Unix()) - 1 // off on Monday at 5:00
	m.missedWeek(s, now)
	if tb := m.intimeTables[flowersTopID]; len(tb.Items) != 0 || tb.ClearTime != campWeekBegin(now.Unix()) {
		t.Fatalf("the flowers after the week: %d roles, clear time %d", len(tb.Items), tb.ClearTime)
	}
	if len(got) != 100 {
		t.Fatalf("%d award mails", len(got))
	}
	for _, c := range []struct {
		rank int
		cash int64
	}{{1, 2000}, {2, 1600}, {10, 900}, {24, 200}, {30, 150}, {31, 100}, {50, 100}, {51, 50}, {100, 50}} {
		h := got[c.rank-1]
		if h.Header.Receiver != int64(c.rank) || h.AttachBindCash != c.cash+int64(c.rank) || h.Header.Sender != 6450 {
			t.Errorf("place %d: %+v, want %d crystals and %d for the flowers", c.rank, h, c.cash, c.rank)
		}
	}
	if n := uproto.DecodeUTF16LE(got[9].Header.Title); n != "Ann,10" {
		t.Errorf("title %q", n)
	}
	m.missedWeek(s, now)
	if len(got) != 100 {
		t.Error("the week was closed twice")
	}
	if len(m.snapshotTables[weeklyFlowersTopID].Items) != 102 {
		t.Error("no table of the last week")
	}
}
