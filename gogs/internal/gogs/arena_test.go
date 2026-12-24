package gogs

import (
	"encoding/binary"
	"testing"

	"samnet/internal/uproto"
)

func arenaRec(b []byte) (l [arenaDataSize / 4]int32) {
	for i := range l {
		if len(b) >= 4*i+4 {
			l[i] = int32(binary.LittleEndian.Uint32(b[4*i:]))
		}
	}
	return l
}

// TestArenaRules: who wins, and the record of the player.
func TestArenaRules(t *testing.T) {
	rs := func(ids ...int64) (l []uproto.InstanceRoleInfo) {
		for _, id := range ids {
			l = append(l, uproto.InstanceRoleInfo{Roleid: id})
		}
		return l
	}
	f := newBattleField(&battleCfg{id: 4301, prepare: 15}, arenaSide, [2][]uproto.InstanceRoleInfo{rs(1, 2, 3), rs(4, 5, 6)})
	f.arena = true
	f.players[1].dmg, f.players[5].dmg = 100, 60
	for _, c := range []struct {
		alive [2]int
		more  int64 // damage of the second side
		win   int
	}{
		{[2]int{1, 0}, 100, 0},
		{[2]int{0, 2}, 0, 1},
		{[2]int{0, 0}, 100, 0}, // both dead
		{[2]int{1, 3}, 0, 0},   // the time is over
		{[2]int{3, 1}, 41, 1},
		{[2]int{2, 2}, 40, 0}, // the same damage
	} {
		f.players[6].dmg = c.more
		if f.arenaDecide(c.alive); f.win != c.win {
			t.Errorf("%+v: side %d won", c, f.win)
		}
	}
	rec := arenaAdd(nil, arenaDayAll, arenaWeekAll)
	rec = arenaAdd(rec, arenaDayWin, arenaWeekWin)
	rec = arenaAdd(rec, arenaDayAll, arenaWeekAll)
	if v := arenaRec(rec); v != [11]int32{1, 0, 1, 2, 1, 2} {
		t.Errorf("record %v", v)
	}
	if tm := (&instTempl{lastSecs: 600}); true {
		for st, want := range map[int]int{battlePrepare: 612, battleStart: 607, battleOpen: 7, battleDone: 0} {
			if f.status, f.timeout = st, 7; f.arenaLeft(tm) != want {
				t.Errorf("status %d: %d s left, want %d", st, f.arenaLeft(tm), want)
			}
		}
	}
}
