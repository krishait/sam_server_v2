package gogs

import (
	"testing"
)

// testMazeConf has the numbers of the real APOCALYPSE_MAZE_CONFIG.
func testMazeConf() *mazeConf {
	c := &mazeConf{blocked: [2]int32{1, 5}, special: [2]int32{1, 5}, other: [2]int32{1, 3}, kinds: [4]int32{2, 2, 2, 5},
		maps: 5, ticket: 4501, prices: []int32{100, 300}, layerDown: 20, blockIDs: []int32{19657},
		jumps: [][3]int32{{0, 20, 1}, {20, 40, 1}, {40, 60, 1}, {60, 80, 1}, {80, 100, 6}}, insts: map[[2]int32][]int32{}}
	for _, k := range []int32{cellFight, cellExit, cellCamp, cellChest, cellShop, cellEvent, cellBoss} {
		for m := int32(0); m < 5; m++ {
			c.insts[[2]int32{k, m}] = []int32{1000*k + 10*m + 1, 1000*k + 10*m + 2}
		}
	}
	return c
}

func TestMazeMap(t *testing.T) {
	c := testMazeConf()
	exits := map[int]bool{}
	for run := 0; run < 5000; run++ {
		m := newMaze()
		m.layer = 1 + int32(run%4)
		m.randomMap(c)
		exit, kinds := -1, map[int32]int{}
		for i, cell := range m.cells {
			kinds[cell.typ]++
			if cell.typ == cellExit {
				exit = i
			}
			if cell.typ != cellStart && cell.inst == 0 {
				t.Fatalf("cell %d of type %d has no instance", i, cell.typ)
			}
			if (cell.pass != 0) != (i == 0) {
				t.Fatalf("cell %d passed %d", i, cell.pass)
			}
		}
		exits[exit] = true
		events := kinds[4] + kinds[5] + kinds[6] + kinds[7]
		if m.cell != 0 || m.cells[0].typ != cellStart || kinds[cellExit] != 1 || events < 1 || events > 5 || kinds[cellBlocked] > 5 {
			t.Fatalf("map %+v", m.cells)
		}
		// the exit can be reached without a blocked cell
		seen, todo := map[int]bool{0: true}, []int{0}
		for len(todo) > 0 {
			i := todo[0]
			todo = todo[1:]
			for _, n := range []int{i - 5, i + 5, i - i%5 + (i%5+4)%5, i - i%5 + (i%5+1)%5} {
				if d := n%5 - i%5; n < 0 || n >= 25 || d > 1 || d < -1 || seen[n] || m.cells[n].typ == cellBlocked {
					continue
				}
				seen[n] = true
				todo = append(todo, n)
			}
		}
		if !seen[exit] {
			t.Fatalf("no way to the exit %d: %+v", exit, m.cells)
		}
	}
	if len(exits) != 3 || !exits[4] || !exits[20] || !exits[24] {
		t.Fatalf("exits %v", exits)
	}

	m := newMaze()
	m.layer = 5
	m.randomMap(c)
	if m.cell != 11 || m.cells[11].typ != cellStart || m.cells[11].pass != 1 || m.cells[12].typ != cellBoss ||
		m.cells[12].inst/1000 != 8 || m.cells[0] != (mazeCell{}) {
		t.Fatalf("boss floor %+v", m)
	}
}

func TestMazeWay(t *testing.T) {
	for run := 0; run < 5000; run++ {
		for _, exit := range []int32{4, 20, 24} {
			way := mazeWay(exit)
			if way[0] != 0 || way[len(way)-1] != exit {
				t.Fatalf("way to %d: %v", exit, way)
			}
			for i := 1; i < len(way); i++ {
				a, b := way[i-1], way[i]
				dr, dc := b/5-a/5, b%5-a%5
				if b < 0 || b > 24 || dr*dr+dc*dc != 1 {
					t.Fatalf("way to %d: %v", exit, way)
				}
			}
		}
	}
}

func TestMazeStateBytes(t *testing.T) {
	m := newMaze()
	if got, ok := parseMaze(nil); !ok || got != m || m.refresh != 1 {
		t.Fatalf("new role: %+v %v", got, ok)
	}
	m.hp, m.layer, m.cell, m.target, m.buys = 1234, 7, 3, 8, 2
	m.addBuff(1267, 25)
	m.addBuff(1268, 5)
	m.addBuff(1267, 25)
	m.cells[24] = mazeCell{2, 4, 19619, 1}
	b := m.bytes()
	if got, ok := parseMaze(b); !ok || got != m || len(b) != 828 || le32(b, 0) != 1 {
		t.Fatalf("%+v\n%+v", m, got)
	}
	if m.buffs[0] != [2]int32{1267, 50} || m.buffs[1] != [2]int32{1268, 5} {
		t.Fatalf("buffs %v", m.buffs[:3])
	}
	if _, ok := parseMaze(b[:100]); ok {
		t.Fatal("cut data was read")
	}
}

func TestMazeMove(t *testing.T) {
	m := newMaze()
	m.layer = 1
	m.cells[0] = mazeCell{typ: cellStart, pass: 1}
	m.cells[5].typ = cellBlocked
	m.cells[2].typ = cellExit
	if c := m.move(1); c != errMazeHP {
		t.Fatalf("no HP: %#x", c)
	}
	m.hp = 100
	for _, bad := range []int32{-1, 25, 2, 6, 5} { // outside, far, far, blocked
		if c := m.move(bad); c != errMazeOp {
			t.Fatalf("cell %d: %#x", bad, c)
		}
	}
	if c := m.move(1); c != 0 || m.target != 1 || m.cell != 0 {
		t.Fatalf("fight cell: %#x %+v", c, m)
	}
	m.cells[1].pass, m.cell = 1, 1
	if c := m.move(0); c != 0 || m.cell != 0 || m.target != 1 {
		t.Fatalf("back to a passed cell: %#x cell %d target %d", c, m.cell, m.target)
	}
}
