package gogs

import (
	"os"
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

const bloodTestTid = 9681

func bloodTestCfg(t *testing.T) *bloodCfg {
	t.Helper()
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	e, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	c := bloodCfgFrom(e, bloodTestTid)
	if c == nil {
		t.Fatal("no blood arena")
	}
	return c
}

func TestBloodConfig(t *testing.T) {
	c := bloodTestCfg(t)
	if c.cashPerToken != 20 || c.reviveHP != 10 || c.recoverHP != 10 || c.fighters != [6]uint32{9774, 9776, 9775, 9777, 9778, 14516} ||
		len(c.sections) != 8 || len(c.robots) != 30 || c.robots[2604] != 9945 || c.robots[2633] != 9974 {
		t.Errorf("%+v", c)
	}
	first, last := c.sections[0], c.sections[7]
	if first.tokens != [3]int32{2, 4, 6} || first.dmg != 50 || first.def != 100 || first.hp != 70 || last.dmg != 280 || last.hp != 300 {
		t.Errorf("sections %+v, %+v", first, last)
	}
	if len(first.awards) != 2 || first.awards[0] != (bloodAward{0, 2526, 10}) || len(last.awards) != 3 || last.awards[2] != (bloodAward{1, 1874, 16000}) {
		t.Errorf("awards %v, %v", first.awards, last.awards)
	}
	if len(first.buffs) != 8 || first.buffs[0] != (bloodBuff{853, 5, 4}) || len(first.once) != 3 || first.once[0] != (bloodBuff{800, 12, 5}) {
		t.Errorf("buffs %v, %v", first.buffs, first.once)
	}
	p := fightStats{hp: 10000, high: 1500, low: 1000, def: 500, fight: 20000}
	if v := first.power(p); v != (fightStats{hp: 7000, high: 1000, low: 750, def: 500, fight: 20000 - 3750 - 900}) {
		t.Errorf("section 1: %+v", v)
	}
	if v := last.power(p); v != (fightStats{hp: 30000, high: 3300, low: 1900, def: 500, fight: 20000 + 13500 + 6000}) {
		t.Errorf("section 8: %+v", v)
	}
	if v := last.power(fightStats{hp: 1 << 30}); v.hp <= 0 {
		t.Errorf("overflow: %+v", v)
	}
	seen := map[int32]int{}
	for range 300 {
		o := first.offer()
		for i, b := range o {
			seen[b.id]++
			for _, x := range o[:i] {
				if b.id == 0 || x.id == b.id {
					t.Fatalf("offer %v", o)
				}
			}
		}
	}
	if len(seen) != 11 || seen[801] < 70 || seen[801] > 170 {
		t.Errorf("offered %v", seen)
	}
}

func TestBloodDefenders(t *testing.T) {
	c := bloodTestCfg(t)
	w := gnet.NewWriter(64)
	w.CompactUint(3)
	for _, i := range []uproto.InfoForPVPLadder{{Roleid: 70001, Level: 60, Prof: 6}, {Roleid: 70002}, {Roleid: ladderNpcFlag<<32 | 2604, Prof: 1}} {
		i.Encode(w)
	}
	l := c.bloodDefenders(w.Bytes())
	if len(l) != 24 || l[0].Roleid != 70001 || l[1].Prof != 1 { // the one without a record is left out
		t.Fatalf("%d: %+v", len(l), l[:2])
	}
	if a, b := c.monster(&l[0]), c.monster(&l[1]); a != 14516 || b != 9945 {
		t.Errorf("monsters %d, %d", a, b)
	}
	for _, d := range l[2:] {
		if !ladderRobot(d.Roleid) || c.monster(&d) < 9945 || c.monster(&d) > 9974 {
			t.Errorf("robot %#x: %d", d.Roleid, c.monster(&d))
		}
	}
	if l = c.bloodDefenders(nil); len(l) != 24 {
		t.Errorf("without a list: %d", len(l))
	}
}
