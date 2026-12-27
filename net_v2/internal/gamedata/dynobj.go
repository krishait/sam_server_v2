package gamedata

import (
	"os"
)

// dynobjgen.bytes: the dynamic objects of one map: collision walls and gates
// that a spawn controller puts there and takes away (gs ObjGenMan::LoadDynObj,
// SpawnerManager::LoadDynObj).

// DynObj is one dynamic object. The client has its model and its shape by TID.
type DynObj struct {
	TID      uint32
	CtrlID   int32 // controller record id (0 = always there)
	Convex   int32 // shape for the collisions of the server
	Pos, Dir [3]float32
	OnGround bool // the client puts it on the ground (position type 0)
	Scale    float32
	Global   bool // everybody on the map sees it, not only who is near
}

// LoadDynObj reads a map's dynobjgen.bytes.
func LoadDynObj(path string) ([]DynObj, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseDynObj(b)
}

// ParseDynObj parses dynobjgen.bytes content. An object that is cut off is not
// returned.
func ParseDynObj(b []byte) ([]DynObj, error) {
	r := &rd{b: b}
	ver, n := r.u32(), r.i32()
	text := func() {
		if l := int(r.i32()); l < 0 || !r.need(l) {
			r.need(len(r.b) + 1)
		} else {
			r.o += l
		}
	}
	var out []DynObj
	for ; n > 0 && r.err == nil; n-- {
		o := DynObj{TID: r.u32()}
		text() // name
		r.i32()
		text() // model
		text() // shape
		o.Convex, o.CtrlID = r.i32(), r.i32()
		o.Pos, o.Dir = r.vec(), r.vec()
		o.OnGround, o.Scale = r.i32() == 0, r.f32()
		if ver > 1 && r.need(1) {
			o.Global = r.b[r.o] != 0
			r.o++
		}
		if r.err == nil {
			out = append(out, o)
		}
	}
	return out, r.err
}
