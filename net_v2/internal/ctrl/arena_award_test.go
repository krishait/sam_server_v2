package ctrl

import (
	"encoding/binary"
	"os"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

func arenaRecord(status, win, total int32) []byte {
	b := make([]byte, 44)
	for i, v := range []int32{1, status, win, total, win, total} {
		binary.LittleEndian.PutUint32(b[4*i:], uint32(v))
	}
	return b
}

// TestArenaAward: the mail at once when the go is over, else at award_time.
func TestArenaAward(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	tm, err := arenaAwardFrom(el)
	if err != nil || tm.at != 23*3600 || tm.mail != 4594 {
		t.Fatalf("template: %+v %v", tm, err)
	}
	for kind := range tm.awards {
		for win, l := range tm.awards[kind] {
			t.Logf("ticket %d, %d wins: %v", kind+1, win, l)
			if win > 0 && l[0].num <= tm.awards[kind][win-1][0].num {
				t.Errorf("%d wins bring no more than %d", win, win-1)
			}
		}
	}
	s := NewServer(Config{ClusterID: 2, BaseDataPath: path}, nil)
	var got []uproto.Mail
	s.arena.awards.sent = func(_ int64, m *uproto.Mail) { got = append(got, *m) }
	at := func(h int) time.Time { return time.Date(2026, 12, 24, h, 5, 0, 0, time.Local) }

	s.arenaOnReturn(7, arenaRecord(1, 1, 1)) // goes on
	s.arenaOnReturn(8, arenaRecord(2, 4, 5))
	s.arenaAwardTick(at(21))
	if len(got) != 0 {
		t.Fatalf("mail too early: %+v", got)
	}
	s.arenaOnReturn(8, arenaRecord(2, 5, 6)) // over
	if len(got) != 1 || got[0].Header.Receiver != 8 || uproto.DecodeUTF16LE(got[0].Header.Title) != "5" || len(got[0].AttachObjs) != 2 {
		t.Fatalf("five wins: %+v", got)
	}
	w := tm.awards[1][5]
	for i, o := range got[0].AttachObjs {
		if o.Id != w[i].id || o.TotalCount != w[i].num || o.Location == 0 && o.MaxCount == 0 {
			t.Errorf("item %d: %+v, want %v", i, o, w[i])
		}
	}
	s.arenaAwardTick(at(23))
	s.arenaAwardTick(at(23))
	if len(got) != 2 || got[1].Header.Receiver != 7 || got[1].AttachObjs[0].TotalCount != tm.awards[0][1][0].num {
		t.Fatalf("at the time of the awards: %+v", got)
	}
	s.arenaOnReturn(9, arenaRecord(1, 0, 3)) // three times beaten: the smallest award
	if len(got) != 3 || got[2].AttachObjs[0].TotalCount != tm.awards[0][0][0].num {
		t.Fatalf("no wins: %+v", got)
	}
	s.arenaOnReturn(9, arenaRecord(0, 0, 3)) // no ticket
	s.arenaOnReturn(9, nil)
	if len(got) != 3 {
		t.Fatalf("mail without a ticket: %+v", got)
	}
}
