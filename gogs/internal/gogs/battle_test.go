package gogs

import (
	"os"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

func testBattle(c *battleCfg, levels ...uint8) *battleField {
	var sides [2][]uproto.InstanceRoleInfo
	for i, l := range levels {
		sides[i%2] = append(sides[i%2], uproto.InstanceRoleInfo{Roleid: int64(i + 1), Level: l})
	}
	f := newBattleField(c, 2, sides)
	f.status = battleOpen
	return f
}

func testBattleCfg() *battleCfg {
	return &battleCfg{win: 500, kill: 10, killSide: 12, assist: 1, assistSide: 2, mobs: [4]battleMob{{tid: 100, coef: 0.01, score: 50, toSide: 40}},
		mines: [4]battleMine{{200, 3, 4}}, exp: 1000, expFix: []float32{2, 3}, winExp: 1.5, loseExp: 1, winItem: 2, loseItem: 1,
		item: 7, awards: [5][2]int32{{1, 10}, {3, 4}}, batch: [4]float32{1, 1.5}, stdDiff: 5, stdNum: 2, std: make([]battleStd, 89)}
}

// The points of kills, assists, monsters and mines, and who wins.
func TestBattleScore(t *testing.T) {
	f := testBattle(testBattleCfg(), 1, 2, 1, 2) // 1 and 3 against 2 and 4
	f.hurt(1, 2, 30)
	f.hurt(3, 2, 20)
	f.hurt(2, 2, 20)
	k, v := f.killed(1, 2)
	if k != f.players[1] || v != f.players[2] || v.deaths != 1 || k.kills != 1 || k.score != 10 || k.dmg != 30 {
		t.Fatalf("kill: %+v %+v", k, v)
	}
	if p := f.players[3]; p.score != 1 || len(v.hurtBy) != 0 || f.scores != [2]int32{14, 0} || f.kills != [2]int32{1, 0} {
		t.Fatalf("assist: %+v, %v", p, f.scores)
	}
	if k, _ := f.killed(1<<56, 2); k != nil || f.players[2].deaths != 2 || f.scores != [2]int32{14, 0} {
		t.Fatal("killed by a monster")
	}
	f.npcHurt(4, 100, 1000)
	f.npcHurt(4, 101, 1000)
	f.npcKilled(4, 100)
	f.npcKilled(4, 101)
	f.mined(4, 200)
	if p := f.players[4]; p.score != 53 || f.total(p) != 63 || p.npcKills != 1 || p.mines != 1 || f.scores != [2]int32{14, 44} {
		t.Fatalf("monster and mine: %+v, %v", p, f.scores)
	}
	if m := f.resultMsg(); m["win_faction"] != -1 {
		t.Fatalf("a winner before the end: %v", m)
	}
	f.decide()
	want := map[int64][3]int64{4: {1, 4500, 20}, 1: {2, 2000, 4}, 3: {3, 2000, 4}, 2: {4, 0, 0}} // rank, exp, items
	for role, w := range want {
		if p := f.players[role]; f.win != 1 || int64(p.rank) != w[0] || p.exp != w[1] || int64(p.items) != w[2] {
			t.Errorf("role %d: rank %d exp %d items %d, want %v (won: %d)", role, p.rank, p.exp, p.items, w, f.win)
		}
	}
	f.status = battleDone
	if f.killed(1, 2); f.players[2].deaths != 2 {
		t.Error("points after the end")
	}

	f = testBattle(testBattleCfg(), 1, 1) // even: the kills, then side 0
	if f.decide(); f.win != 0 {
		t.Errorf("even: side %d", f.win)
	}
	if f.kills[1] = 1; true {
		f.decide()
	}
	if f.win != 1 {
		t.Errorf("more kills: side %d", f.win)
	}
}

func TestBattleStandardLevel(t *testing.T) {
	c := testBattleCfg()
	for _, x := range []struct {
		levels []int32
		want   int32
	}{{[]int32{60, 55}, 0}, {[]int32{40, 60, 57}, 58}, {[]int32{100, 99, 10}, 0}, {nil, 0}} {
		if got := c.standard(x.levels); got != x.want {
			t.Errorf("%v: %d, want %d", x.levels, got, x.want)
		}
	}
	if c.batchOf(1) != 1.5 || c.batchOf(-1) != 1 || c.awardNum(2) != 4 || c.awardNum(4) != 0 {
		t.Error("batch or award")
	}
}

// The battlefields of the original data.
func TestBattleConfig(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	e, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	c := battleCfgFrom(e, &instTempl{id: 6779, typ: instTypeBattle})
	if c == nil || c.id != 6899 || c.win != 500 || c.kill != 10 || c.mobs[0].tid != 6831 || c.mobs[0].score != 50 || c.mines[0].tid != 6893 ||
		c.exp != 200 || c.item != 2085 || c.awards[0] != [2]int32{1, 640} || c.batch[1] != 1.5 || len(c.expFix) != 200 || c.expFix[59] != 1600 {
		t.Fatalf("%+v", c)
	}
	if c.stdDiff != 5 || c.stdNum != 5 || len(c.std) != 89 || c.std[59].hp <= c.std[20].hp || c.std[59].attack <= 0 {
		t.Fatalf("standard levels: %d %d %d %+v", c.stdDiff, c.stdNum, len(c.std), c.std[59])
	}
	if battleCfgFrom(e, &instTempl{id: 1, typ: instTypeBattle}) != nil {
		t.Fatal("a battlefield that is none")
	}
}

// TestBattleSides: with the real skillhost the players of two sides hit each
// other in the normal mode without a mark, those of one side do not.
func TestBattleSides(t *testing.T) {
	s, _, a, b, n, hit := pvpBench(t, 1031, 1032, 40)
	side := func(p *Player, f, enemies uint32, hp int32, heal uint8) {
		s.combat.link.send(0x29, (&skillW{}).i64(p.RoleID).u32(f).u32(enemies).i32(0).i32(0).i32(hp).i32(0).i32(0).u8(heal))
		time.Sleep(200 * time.Millisecond)
	}
	own, _ := s.combat.actor(b.RoleID)
	side(a, 0x10, 0x20, 0, 1)
	side(b, 0x10, 0x20, 0, 1)
	if h := hit(a, b); h != 0 {
		t.Fatalf("%d hits on the own side", h)
	}
	side(b, 0x20, 0x10, own.maxHP*40, 1)
	x, _ := s.combat.actor(b.RoleID)
	if x.maxHP < own.maxHP*40 || x.hp != x.maxHP {
		t.Fatalf("standard level: HP %d of %d, own %d", x.hp, x.maxHP, own.maxHP)
	}
	for i := 0; hit(a, b) == 0; i++ {
		if i == 6 {
			t.Fatal("no hit on the other side")
		}
	}
	if s.pkBits(a) != 0 || pkLevel(s.detailOf(a).PkValue) != 0 {
		t.Fatalf("PK marks %#x", s.pkBits(a))
	}
	side(b, 0, 0, 0, 1)
	if x, _ = s.combat.actor(b.RoleID); x.maxHP != own.maxHP {
		t.Fatalf("back to the own HP: %d, was %d", x.maxHP, own.maxHP)
	}
	if h := hit(a, b); h != 0 {
		t.Fatalf("%d hits after the battle", h)
	}
	_ = n
}
