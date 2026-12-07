package ctrl

import (
	"os"
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func TestPvpLadderRobotRows(t *testing.T) {
	stages := []pvpLadderStage{
		{rankLimit: 2, shadowID: 501, prof: 1, level: 90, fightValue: 900000, gender: 1},
		{rankLimit: 5, shadowID: 502, prof: 3, level: 60, fightValue: 300000, gender: 0},
	}
	items := pvpLadderRobots(stages)
	if len(items) != 5 {
		t.Fatalf("robots = %d, want 5", len(items))
	}
	if items[0].Roleid != int64(pvpLadderNpcFlag)<<32+501 || items[2].Roleid != int64(pvpLadderNpcFlag+2)<<32+502 {
		t.Fatalf("robot ids %x %x", items[0].Roleid, items[2].Roleid)
	}
	for _, it := range items {
		if !isPvpLadderNpc(it.Roleid) {
			t.Fatalf("%x not an npc id", it.Roleid)
		}
	}
	if isPvpLadderNpc(65539) {
		t.Fatal("player id taken as npc")
	}
	r := gnet.NewReader(items[3].Extdata)
	if lv, fv, g := r.U8(), r.U32(), r.U8(); lv != 60 || fv != 300000 || g != 0 || items[3].Prof != 3 {
		t.Fatalf("brief %d %d %d prof %d", lv, fv, g, items[3].Prof)
	}
}

func TestPvpLadderSeedKeepsPlayersBelowRobots(t *testing.T) {
	p := os.Getenv("GAMEDATA_BASE")
	if p == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(p)
	if err != nil {
		t.Fatal(err)
	}
	stages, err := pvpLadderStagesFrom(el)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{ext: &extManagers{}}
	s.setElements(el)
	pm := newPvpLadderManager()
	pm.table.Items = []uproto.TopItem{{Roleid: 65539}, {Roleid: 327683}}
	pm.seedRobots(s)
	n := len(pm.table.Items)
	if n < 3 || pm.table.Items[n-2].Roleid != 65539 || pm.table.Items[n-1].Roleid != 327683 || !isPvpLadderNpc(pm.table.Items[0].Roleid) {
		t.Fatalf("seeded table: %d items, tail %v", n, pm.table.Items[n-2:])
	}
	before := n
	pm.seedRobots(s) // second load: already has robots
	if len(pm.table.Items) != before {
		t.Fatal("seeded twice")
	}
	t.Logf("stages=%d last rank_limit=%d first shadow=%d fv=%d, table=%d",
		len(stages), stages[len(stages)-1].rankLimit, stages[0].shadowID, stages[0].fightValue, n)
}
