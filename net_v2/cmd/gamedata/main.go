// Command gamedata prints gs game data as JSON (net_v2 section 4).
//
//	gamedata -base data_base.bytes -types                 list data types with counts
//	gamedata -base data_base.bytes -dt MONSTER_CONFIG -id 23112
//	gamedata -base data_base.bytes -dt 51 -ids            ids of a data type
//	gamedata -base data_base.bytes -find 23112            data types holding an id
//	gamedata -objgen config/j17/objgen.bytes
//	gamedata -conf game/ext1.conf
//	gamedata -tasks config/tasks.bytes
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"samnet/internal/gamedata"
)

func main() {
	base := flag.String("base", "", "data_base.bytes")
	dt := flag.String("dt", "", "data type name (MONSTER_CONFIG) or number")
	id := flag.Uint("id", 0, "record id")
	ids := flag.Bool("ids", false, "list record ids of -dt")
	types := flag.Bool("types", false, "list data types")
	find := flag.Uint("find", 0, "data types that hold this id")
	objgen := flag.String("objgen", "", "objgen.bytes of a map")
	conf := flag.String("conf", "", "gs.conf / extN.conf")
	tasks := flag.String("tasks", "", "tasks.bytes (header)")
	flag.Parse()

	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	fail := func(err error) {
		fmt.Fprintln(os.Stderr, "gamedata:", err)
		os.Exit(1)
	}
	switch {
	case *objgen != "":
		g, err := gamedata.LoadObjGen(*objgen)
		if g == nil {
			fail(err)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "gamedata: warning:", err)
		}
		_ = out.Encode(g)
		return
	case *conf != "":
		c, err := gamedata.LoadConf(*conf)
		if err != nil {
			fail(err)
		}
		_ = out.Encode(map[string]any{"sections": c.Sections, "worlds": c.LineWorlds()})
		return
	case *tasks != "":
		h, err := gamedata.LoadTasksHeader(*tasks)
		if err != nil {
			fail(err)
		}
		_ = out.Encode(h)
		return
	}
	if *base == "" {
		flag.Usage()
		os.Exit(2)
	}
	e, err := gamedata.LoadElements(*base)
	if err != nil {
		fail(err)
	}
	switch {
	case *types:
		type row struct {
			DT    int    `json:"dt"`
			Name  string `json:"name"`
			Count int    `json:"count"`
		}
		var rows []row
		for _, d := range e.DataTypes() {
			rows = append(rows, row{d, e.Schema.DataTypeName(d), e.Count(d)})
		}
		_ = out.Encode(rows)
	case *find != 0:
		var names []string
		for _, d := range e.TypesOf(uint32(*find)) {
			names = append(names, fmt.Sprintf("%d %s", d, e.Schema.DataTypeName(d)))
		}
		_ = out.Encode(names)
	case *dt != "" && *ids:
		d := e.Schema.DataType(*dt)
		_ = out.Encode(e.IDs(d))
	case *dt != "" && *id != 0:
		r, err := e.GetByName(*dt, uint32(*id))
		if err != nil {
			fail(err)
		}
		_ = out.Encode(map[string]any{"dt": r.DT, "type": r.Type, "id": r.ID, "fields": r.Map()})
	default:
		flag.Usage()
		os.Exit(2)
	}
}
