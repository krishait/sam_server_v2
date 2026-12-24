package gogs

import (
	"os"
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestBirthRules: the points, the ranks and their awards, who starts and what
// the client hears.
func TestBirthRules(t *testing.T) {
	var l []uproto.InstanceRoleInfo
	for id := int64(1); id <= 5; id++ {
		l = append(l, uproto.InstanceRoleInfo{Roleid: id, Name: []byte{65, 0}, Level: 60})
	}
	f := newBattleField(&battleCfg{id: birthTestTid, prepare: 5, kill: 1}, 10, [2][]uproto.InstanceRoleInfo{l})
	f.birth = &birthCfg{kill: 1, awards: [5]chaosAward{{1, 0, 2166, 30}, {3, 0, 2166, 20}, {6, 0, 2166, 15}}}
	if f.full() != 10 || f.loginType() != loginBirth {
		t.Errorf("starts with %d, login %d", f.full(), f.loginType())
	}
	f.status = battleOpen
	f.killed(3, 2)
	f.killed(3, 1)
	f.killed(4, 3)
	f.killed(0, 4) // nobody's kill
	if a, b := f.players[3], f.players[4]; a.score != 2 || a.kills != 2 || a.deaths != 1 || b.score != 1 || b.deaths != 1 {
		t.Errorf("%+v, %+v", a, b)
	}

	b := f.players[1]
	if !f.birthTold(b) || f.birthTold(b) {
		t.Error("who comes in late gets the table once")
	}
	f.status = battlePrepare
	if f.birthTold(f.players[2]) {
		t.Error("the table before the start")
	}

	inst := &instWorld{players: map[int64]*instPlayer{1: {}, 2: {}, 3: {}, 5: {}}, battle: f} // 4 has left
	f.birthDecide(inst)
	for i, want := range []struct {
		role  int64
		items int32
		there bool
	}{{3, 30, true}, {4, 20, false}, {1, 20, true}, {2, 15, true}, {5, 15, true}} {
		b := f.players[f.rankings[i]]
		if f.rankings[i] != want.role || b.rank != i+1 || b.items != want.items || b.awarded != want.there {
			t.Errorf("rank %d: role %d %+v, want %+v", i+1, f.rankings[i], b, want)
		}
	}

	spec := gsproto.Default()
	const who = 8 + 4 + 2 + 3 + 4 // with a name of one letter
	for _, c := range []struct {
		name string
		m    map[string]any
		want int
	}{
		{"each_birth_inst_start", f.birthStartMsg(), 2 + 4 + 1 + 5*who},
		{"each_birth_inst_info", f.birthInfoMsg(), 2 + 1 + 5*(who+6)},
		{"each_birth_inst_result", f.birthResultMsg(), 2 + 1 + 5*(who+11)},
		{"each_birth_inst_kill_info", birthKillMsg(f.players[3], f.players[1]), 2 + 2*who},
	} {
		b, err := spec.Encode(gsproto.S2C, c.name, c.m)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(b) != c.want {
			t.Errorf("%s: %d bytes, want %d", c.name, len(b), c.want)
		}
	}
}

// TestBirthConfig reads the battle of the original data.
func TestBirthConfig(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	e, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	c := birthCfgFrom(e, birthTestTid)
	if c == nil || c.id != 13810 || c.kill != 1 {
		t.Fatalf("%+v", c)
	}
	for rank, want := range map[int]int32{0: 0, 1: 30, 2: 20, 3: 20, 4: 15, 6: 15, 7: 10, 9: 10, 10: 5, 11: 0} {
		if a := c.award(rank); a.num2 != want || want > 0 && a.item2 != 2166 {
			t.Errorf("rank %d: %+v", rank, a)
		}
	}
	if birthCfgFrom(e, chaosTestTid) != nil {
		t.Error("the chaos war has one too")
	}
}
