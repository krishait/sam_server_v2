package gamedata

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestHeightmap(t *testing.T) {
	// 2x2 cells of 4 m: x -4..4, z 4..-4; heights rise by 1 per vertex to the east.
	b := make([]byte, 0, 24+9*4)
	for _, v := range []uint32{1, 2, 2, math.Float32bits(16), math.Float32bits(4), 9} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(col)+10*float32(row)))
		}
	}
	h, err := ParseHeightmap(b)
	if err != nil {
		t.Fatal(err)
	}
	if h.OX != -4 || h.OZ != 4 || h.NX != 3 {
		t.Fatalf("origin %v %v nx %d", h.OX, h.OZ, h.NX)
	}
	for _, c := range []struct{ x, z, want float32 }{
		{-4, 4, 0}, {-2, 4, 0.5}, {0, 0, 11}, {-4, 0, 10}, {2, -2, 16.5}, {3.9, 3.9, 2.225},
	} {
		got, ok := h.HeightAt(c.x, c.z)
		if !ok || math.Abs(float64(got-c.want)) > 1e-3 {
			t.Errorf("height at %v,%v = %v %v, want %v", c.x, c.z, got, ok, c.want)
		}
	}
	if _, ok := h.HeightAt(5, 0); ok {
		t.Error("outside the map")
	}
}

// TestHeightmapReal checks a map's heightmap against its objgen points when
// GAMEDATA_MAP points to a map folder (config/j7).
func TestHeightmapReal(t *testing.T) {
	dir := os.Getenv("GAMEDATA_MAP")
	if dir == "" {
		t.Skip("GAMEDATA_MAP not set")
	}
	h, err := LoadHeightmap(filepath.Join(dir, "heightmap.bytes"))
	if err != nil {
		t.Fatal(err)
	}
	g, err := LoadObjGen(filepath.Join(dir, "objgen.bytes"))
	if err != nil {
		t.Fatal(err)
	}
	bad := 0
	for _, a := range g.Areas {
		if y, ok := h.HeightAt(a.Pos[0], a.Pos[2]); !ok || math.Abs(float64(y-a.Pos[1])) > 1 {
			bad++
		}
	}
	if bad*10 > len(g.Areas) {
		t.Fatalf("%d of %d spawn points are more than 1 m off the terrain", bad, len(g.Areas))
	}
}
