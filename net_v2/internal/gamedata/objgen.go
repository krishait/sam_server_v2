package gamedata

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
)

// objgen.bytes: monsters, NPCs, mines and spawn controllers of one map
// (gs ObjGenMan::Load; layout as decoded 2026-11-02 for the world bosses).

// ObjGen is a parsed objgen.bytes.
type ObjGen struct {
	Version     uint32
	Counts      [5]int32 // areas, areas2, mine areas, dyn, controllers
	Areas       []NPCArea
	MineAreas   []MineArea
	Controllers []Controller
}

// NPCArea is a monster / NPC spawn area.
type NPCArea struct {
	ID          int32
	Type        int32
	Pos, Dir    [3]float32
	Ext         [3]float32
	GroupType   int32
	AutoRevive  int32
	CtrlID      int32 // controller record id (0 = always on)
	LifeTime    int32
	MaxNum      int32 // total spawn limit, 0 = unlimited
	BufRegion   int32
	Stand       int32
	Patrol      int32
	Exclusive   int32
	AttachID    int32
	Attach      []int32
	Gens        []NPCGen
	SecondGroup bool // from the second area list (Counts[1])
}

// NPCGen is one monster type of an area.
type NPCGen struct {
	TID       uint32
	Num       uint32
	RefreshMs uint32
	Aggr      uint32
	Path      int32
	Loop      int32
	Speed     int32
	DeadTime  int32
	NPCType   int32

	OffsetTerrain float32 // height above the terrain (fOffsetTrn, gs TerrainPosGen)
}

// MineArea is a mine (gather point) area; Raw keeps the 16 header ints.
type MineArea struct {
	Raw        [16]int32
	AutoRevive int32
	CtrlID     int32
	MaxNum     int32 // SetGenLimit: how many it makes in all, 0 = no limit
	ID         int32
	Attach     []int32 // ids of the other areas its mines may stand in
	Place      bool    // only a place for others (attach count < 0): makes nothing itself
	Mines      []Mine
}

// Mine is one mine type of a mine area.
type Mine struct {
	TID     int32
	Num     int32
	Refresh uint32
	Unk     uint32
	F       float32
}

// Controller is a spawn controller (time window switch).
type Controller struct {
	ID, CID              int32
	Name                 string
	Actived, Wait, Stop  int32
	AtInvalid, StInvalid int32
	At, St               [6]int32
	Range, Repeat        int32
}

// LoadObjGen reads a map's objgen.bytes.
func LoadObjGen(path string) (*ObjGen, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseObjGen(b)
}

type rd struct {
	b   []byte
	o   int
	err error
}

func (r *rd) need(n int) bool {
	if r.err != nil {
		return false
	}
	if r.o+n > len(r.b) {
		r.err = fmt.Errorf("objgen: cut off at %d", r.o)
		return false
	}
	return true
}
func (r *rd) i32() int32 {
	if !r.need(4) {
		return 0
	}
	v := int32(binary.LittleEndian.Uint32(r.b[r.o:]))
	r.o += 4
	return v
}
func (r *rd) u32() uint32 { return uint32(r.i32()) }
func (r *rd) f32() float32 {
	return math.Float32frombits(r.u32())
}
func (r *rd) vec() [3]float32 { return [3]float32{r.f32(), r.f32(), r.f32()} }

// ParseObjGen parses objgen.bytes content.
func ParseObjGen(b []byte) (*ObjGen, error) {
	r := &rd{b: b}
	g := &ObjGen{Version: r.u32()}
	for i := range g.Counts {
		g.Counts[i] = r.i32()
	}
	if r.err != nil {
		return nil, r.err
	}
	for loop := 0; loop < 2; loop++ {
		for i := int32(0); i < g.Counts[loop] && r.err == nil; i++ {
			a := NPCArea{SecondGroup: loop == 1}
			if g.Version > 1 {
				a.ID = r.i32()
			}
			a.Type = r.i32()
			numGen := r.i32()
			a.Pos, a.Dir, a.Ext = r.vec(), r.vec(), r.vec()
			a.GroupType, a.AutoRevive, a.CtrlID, a.LifeTime = r.i32(), r.i32(), r.i32(), r.i32()
			a.MaxNum, a.BufRegion, a.Stand, a.Patrol = r.i32(), r.i32(), r.i32(), r.i32()
			attach := int32(0)
			if g.Version > 1 {
				a.Exclusive, a.AttachID, attach = r.i32(), r.i32(), r.i32()
			}
			for j := int32(0); j < attach && r.err == nil; j++ {
				a.Attach = append(a.Attach, r.i32())
			}
			for j := int32(0); j < numGen && r.err == nil; j++ {
				var gen NPCGen
				gen.TID, gen.Num, gen.RefreshMs, gen.Aggr = r.u32(), r.u32(), r.u32(), r.u32()
				gen.OffsetTerrain = r.f32()
				_, _ = r.u32(), r.u32() // 2 x u32
				_, _ = r.u32(), r.u32() // 2 x u32
				gen.Path, gen.Loop, gen.Speed, gen.DeadTime = r.i32(), r.i32(), r.i32(), r.i32()
				gen.NPCType = r.i32()
				a.Gens = append(a.Gens, gen)
			}
			g.Areas = append(g.Areas, a)
		}
	}
	for i := int32(0); i < g.Counts[2] && r.err == nil; i++ {
		var m MineArea
		start := r.o
		for k := range m.Raw {
			m.Raw[k] = r.i32()
		}
		if r.err != nil {
			break
		}
		m.AutoRevive = int32(binary.LittleEndian.Uint32(b[start+0x28:]))
		m.CtrlID = int32(binary.LittleEndian.Uint32(b[start+0x30:]))
		m.MaxNum, m.ID = m.Raw[13], m.Raw[14]
		attach := m.Raw[15]
		m.Place = attach < 0
		for j := int32(0); j < attach && r.err == nil; j++ {
			m.Attach = append(m.Attach, r.i32())
		}
		for j := int32(0); j < m.Raw[0] && r.err == nil; j++ {
			m.Mines = append(m.Mines, Mine{TID: r.i32(), Num: r.i32(), Refresh: r.u32(), Unk: r.u32(), F: r.f32()})
		}
		g.MineAreas = append(g.MineAreas, m)
	}
	for i := int32(0); i < g.Counts[4] && r.err == nil; i++ {
		if !r.need(0xd4) {
			break
		}
		raw := b[r.o : r.o+0xd4]
		r.o += 0xd4
		c := Controller{
			ID:  int32(binary.LittleEndian.Uint32(raw)),
			CID: int32(binary.LittleEndian.Uint32(raw[4:])),
		}
		name := raw[8:0x88]
		if k := bytes.IndexByte(name, 0); k >= 0 {
			name = name[:k]
		}
		c.Name = string(name)
		v := func(o int) int32 { return int32(binary.LittleEndian.Uint32(raw[o:])) }
		c.Actived, c.Wait, c.Stop, c.AtInvalid, c.StInvalid = v(0x88), v(0x8c), v(0x90), v(0x94), v(0x98)
		for k := 0; k < 6; k++ {
			c.At[k], c.St[k] = v(0x9c+4*k), v(0xb4+4*k)
		}
		c.Range, c.Repeat = v(0xcc), v(0xd0)
		g.Controllers = append(g.Controllers, c)
	}
	if r.err != nil {
		return nil, r.err
	}
	if g.Counts[3] != 0 && r.o != len(b) {
		return g, errors.New("objgen: dynamic objects are not decoded")
	}
	if r.o != len(b) {
		return g, fmt.Errorf("objgen: %d bytes left", len(b)-r.o)
	}
	return g, nil
}
