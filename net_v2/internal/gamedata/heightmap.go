package gamedata

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
)

// heightmap.bytes: terrain heights of one map (gs Terrain::Init /
// Terrain::GetPosHeight, 2026-12-08).
//
// Layout (little endian): u32 version, i32 rows, i32 cols, f32 (unused by
// gs), f32 grid size, i32 vertex count, then (cols+1)*(rows+1) f32 heights,
// row by row from the north edge. The map is centred on 0,0: the first
// vertex is at x = -cols*grid/2, z = +rows*grid/2.

// Heightmap is a loaded heightmap.bytes.
type Heightmap struct {
	NX, NZ  int // vertices per row / rows of vertices
	Grid    float32
	OX, OZ  float32 // x of the first column, z of the first row
	Heights []float32
	gridInv float32
}

// LoadHeightmap reads a map's heightmap.bytes.
func LoadHeightmap(path string) (*Heightmap, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseHeightmap(b)
}

// ParseHeightmap parses heightmap.bytes content.
func ParseHeightmap(b []byte) (*Heightmap, error) {
	if len(b) < 24 {
		return nil, fmt.Errorf("heightmap: %d bytes", len(b))
	}
	u := func(o int) uint32 { return binary.LittleEndian.Uint32(b[o:]) }
	rows, cols := int(int32(u(4))), int(int32(u(8)))
	grid := math.Float32frombits(u(16))
	n := int(int32(u(20)))
	if rows <= 0 || cols <= 0 || grid <= 0 {
		return nil, fmt.Errorf("heightmap: rows %d cols %d grid %v", rows, cols, grid)
	}
	h := &Heightmap{NX: cols + 1, NZ: rows + 1, Grid: grid, gridInv: 1 / grid}
	h.OX = float32(1-h.NX) * grid * 0.5
	h.OZ = float32(h.NZ-1) * grid * 0.5
	if n != h.NX*h.NZ || len(b) < 24+4*n {
		return nil, fmt.Errorf("heightmap: %d heights for %dx%d, %d bytes", n, h.NX, h.NZ, len(b))
	}
	h.Heights = make([]float32, n)
	for i := range h.Heights {
		h.Heights[i] = math.Float32frombits(u(24 + 4*i))
	}
	return h, nil
}

// HeightAt is the terrain height at x, z (false outside the map). The cell
// is split into two triangles along its diagonal, as in the gs.
func (h *Heightmap) HeightAt(x, z float32) (float32, bool) {
	if h == nil {
		return 0, false
	}
	fx := (x - h.OX) * h.gridInv
	fz := (h.OZ - z) * h.gridInv
	ix, iz := int(fx), int(fz)
	if fx < 0 || fz < 0 || ix >= h.NX-1 || iz >= h.NZ-1 {
		return 0, false
	}
	dx, dz := fx-float32(ix), fz-float32(iz)
	at := func(cx, cz int) float32 { return h.Heights[cz*h.NX+cx] }
	h00, h10, h01, h11 := at(ix, iz), at(ix+1, iz), at(ix, iz+1), at(ix+1, iz+1)
	if dz > dx {
		return h00 + (h11-h01)*dx + (h01-h00)*dz, true
	}
	return h00 + (h10-h00)*dx + (h11-h10)*dz, true
}
