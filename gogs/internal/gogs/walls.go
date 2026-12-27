package gogs

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"samnet/internal/gamedata"
)

// walls.go: the dynamic objects of a map (gs DynObjectSpawner, DynMatterImpl).
//
// dynobjgen.bytes of a map lists walls and gates: the fence around the place
// where the camps wait for the war, the barriers of the guild wars, the doors
// of the dungeons. Each belongs to a spawn controller like a mine area, so the
// scripts of the bosses and the regions put them there and take them away with
// ActiveSpawner; without a controller they always stand. For the client one is
// a matter of the type 1: it has the model and the shape by the id and stops
// its player there itself.
//
// Different from gs: the server has no collision with them, so monsters and
// the skills that carry a player go through.

const matterStateWall = 1

// loadWalls reads the dynamic objects of a map. Caller holds n.mu.
func (n *npcSystem) loadWalls(dir string) []gamedata.DynObj {
	l, err := gamedata.LoadDynObj(filepath.Join(dir, "dynobjgen.bytes"))
	if err != nil && !os.IsNotExist(err) && len(l) > 0 {
		log.Printf("gogs: %s (partly read): %v", filepath.Join(dir, "dynobjgen.bytes"), err)
	}
	return l
}

// addWall is DynObjectSpawner::CreateMines.
func (s *Server) addWall(world int32, a *spawnMine) {
	o := a.wall
	s.addMine(&matter{world: world, x: o.Pos[0], y: o.Pos[1], z: o.Pos[2], dir: dirByte(o.Dir),
		mine: &mineObj{tid: o.TID, area: a, born: time.Now()}})
	s.count("wall.spawned")
}

// wall is the dynamic object, nil for a mine.
func (m *mineObj) wall() *gamedata.DynObj {
	if m == nil || m.area == nil {
		return nil
	}
	return m.area.wall
}

// seenFar: the whole map sees it (Matter 0xc8, World::InsertMatter).
func (m *mineObj) seenFar() bool {
	o := m.wall()
	return o != nil && o.Global
}

// playersIn lists the ready players of a world.
func (w *World) playersIn(world int32) (out []*Player) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.players {
		if p.ready && p.WorldTid == world {
			out = append(out, p)
		}
	}
	return out
}
