package gamedata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSchemaHasAllDataTypes(t *testing.T) {
	s, err := DefaultSchema()
	if err != nil {
		t.Fatal(err)
	}
	if s.DataType("EQUIPMENT_ESSENCE") != 51 || s.DataType("DT_MONSTER_CONFIG") != 54 || s.DataTypeName(63) != "GEM_ESSENCE" {
		t.Fatalf("data type numbering changed: %d %d %q", s.DataType("EQUIPMENT_ESSENCE"), s.DataType("DT_MONSTER_CONFIG"), s.DataTypeName(63))
	}
	for _, n := range s.DataTypes {
		if _, ok := s.Structs[n]; !ok {
			t.Errorf("no layout for %s", n)
		}
	}
}

func TestObjGenC1(t *testing.T) {
	g, err := LoadObjGen(filepath.Join("testdata", "c1_objgen.bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Areas) != 35 || len(g.Controllers) != 63 || g.Version != 3 {
		t.Fatalf("areas=%d ctrls=%d ver=%d", len(g.Areas), len(g.Controllers), g.Version)
	}
	if len(g.Areas[0].Gens) == 0 || g.Areas[0].Gens[0].TID == 0 {
		t.Fatalf("first area = %+v", g.Areas[0])
	}
}

func TestExtConf(t *testing.T) {
	c, err := LoadConf(filepath.Join("testdata", "ext1.conf"))
	if err != nil {
		t.Fatal(err)
	}
	w := c.LineWorlds()
	if len(w.HomeWorlds) != 6 || w.HomeWorlds[0] != 55 || len(w.AllWorlds) < 100 || len(w.Disabled) == 0 {
		t.Fatalf("world config = %+v", w)
	}
}

// TestElementsReal runs on a real data_base.bytes when GAMEDATA_BASE points to one.
func TestElementsReal(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	e, err := LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, dt := range e.DataTypes() {
		st := e.Schema.Structs[e.Schema.DataTypeName(dt)]
		_ = e.Each(dt, func(r *Record) bool {
			if len(r.Raw) != st.Size {
				t.Fatalf("dt %d (%s) record %d: %d bytes, struct %d", dt, r.Type, r.ID, len(r.Raw), st.Size)
			}
			id, err := r.Int("id")
			if err != nil || uint32(id) != r.ID {
				t.Fatalf("dt %d record %d: id field %d err %v", dt, r.ID, id, err)
			}
			checked++
			return true
		})
	}
	ids := e.IDs(51)
	if len(ids) == 0 {
		t.Fatal("no equipment")
	}
	r, _ := e.Get(51, ids[0])
	if _, err := r.Int("item_common.pile_num_max"); err != nil {
		t.Fatal(err)
	}
	if m := r.Map(); m["item_common"] == nil {
		t.Fatal("Map() lost nested struct")
	}
	t.Logf("%d records checked", checked)
}
