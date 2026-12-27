package gogs

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/uproto"
)

// world.go: players of the Go gs line and a grid AOI (area of interest).
// Each world tid is its own map; a player sees the players within ViewRadius
// in the same world. The grid cell equals the view radius, so the neighbours
// are always in the 3x3 cells around.

// Player is one role logged in on this line.
type Player struct {
	RoleID     int64
	GateID     int32
	UclientSid uint32
	Name       []byte
	looked     time.Time // social.go
	Gender     uint8
	Prof       uint8
	Level      uint8
	Exp        int64

	WorldTid int32
	X, Y, Z  float32
	Dir      uint8

	login     uproto.PlayerLogin // ctrl's login: IP, channel, device (cash.go records)
	info      *roleData          // what GetRole returned; saved back on logout
	visible   map[int64]bool
	ready     bool          // initial entry started (EnterWorldEx or first C2S)
	enterDone chan struct{} // closed when initial entry packets have been sent
	cell      cellKey
	sneak     bool      // sneak.go: the others do not see the player
	saveAt    time.Time // autosave.go
	gone      *atomic.Bool
	mazeBack  *place // chaosmaze.go: where he was before the maze
}

// left: the player has gone and is saved. What still runs for him in the
// background must not keep state of the role: the next login would take it
// for its own and lose what the role got elsewhere since.
func (p *Player) left() bool { return p.gone != nil && p.gone.Load() }

type cellKey struct {
	world  int32
	cx, cz int32
}

// World holds all players of the line.
type World struct {
	mu      sync.Mutex
	radius  float32
	players map[int64]*Player
	cells   map[cellKey]map[int64]*Player
}

func newWorld(radius float32) *World {
	if radius <= 0 {
		radius = 60
	}
	return &World{radius: radius, players: map[int64]*Player{}, cells: map[cellKey]map[int64]*Player{}}
}

func (w *World) key(world int32, x, z float32) cellKey {
	return cellKey{world: world, cx: int32(math.Floor(float64(x / w.radius))), cz: int32(math.Floor(float64(z / w.radius)))}
}

func (w *World) place(p *Player) {
	k := w.key(p.WorldTid, p.X, p.Z)
	if old, ok := w.cells[p.cell]; ok && p.cell != k {
		delete(old, p.RoleID)
		if len(old) == 0 {
			delete(w.cells, p.cell)
		}
	}
	m := w.cells[k]
	if m == nil {
		m = map[int64]*Player{}
		w.cells[k] = m
	}
	m[p.RoleID] = p
	p.cell = k
}

// neighbours lists the other players p can see. Caller holds w.mu.
func (w *World) neighbours(p *Player) []*Player {
	var out []*Player
	r2 := w.radius * w.radius
	for dx := int32(-1); dx <= 1; dx++ {
		for dz := int32(-1); dz <= 1; dz++ {
			for _, o := range w.cells[cellKey{world: p.WorldTid, cx: p.cell.cx + dx, cz: p.cell.cz + dz}] {
				if o == p {
					continue
				}
				ddx, ddz := o.X-p.X, o.Z-p.Z
				if ddx*ddx+ddz*ddz <= r2 {
					out = append(out, o)
				}
			}
		}
	}
	return out
}

// Get returns a player (nil if not on this line).
func (w *World) Get(roleID int64) *Player {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.players[roleID]
}

// all lists the players on the line.
func (w *World) all() []*Player {
	w.mu.Lock()
	defer w.mu.Unlock()
	l := make([]*Player, 0, len(w.players))
	for _, p := range w.players {
		l = append(l, p)
	}
	return l
}

// Count is the number of players on the line.
func (w *World) Count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.players)
}

// PlayerView is a copy of a player for status pages and tests.
type PlayerView struct {
	RoleID   int64
	WorldTid int32
	X, Y, Z  float32
	Level    uint8
	Visible  int
}

// Players lists the players on the line.
func (w *World) Players() []PlayerView {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]PlayerView, 0, len(w.players))
	for _, p := range w.players {
		out = append(out, PlayerView{RoleID: p.RoleID, WorldTid: p.WorldTid, X: p.X, Y: p.Y, Z: p.Z, Level: p.Level, Visible: len(p.visible)})
	}
	return out
}

// aoiDiff is what a change of position means for the players around.
type aoiDiff struct {
	entered []*Player // now visible to each other
	left    []*Player // no longer visible to each other
	stay    []*Player // still visible (get object_move)
}

// add puts p into the world. The diff is filled only once p is ready.
func (w *World) add(p *Player) {
	w.mu.Lock()
	defer w.mu.Unlock()
	p.visible = map[int64]bool{}
	w.players[p.RoleID] = p
	w.place(p)
}

// remove takes p out and returns the ids of players that saw it.
func (w *World) remove(roleID int64) (*Player, []*Player) {
	w.mu.Lock()
	defer w.mu.Unlock()
	p := w.players[roleID]
	if p == nil {
		return nil, nil
	}
	delete(w.players, roleID)
	if m := w.cells[p.cell]; m != nil {
		delete(m, roleID)
		if len(m) == 0 {
			delete(w.cells, p.cell)
		}
	}
	var watchers []*Player
	for id := range p.visible {
		if o := w.players[id]; o != nil {
			delete(o.visible, roleID)
			if o.ready {
				watchers = append(watchers, o)
			}
		}
	}
	return p, watchers
}

// move updates p's position (and world) and returns who entered, left or
// stayed in view. Only ready players take part in the view.
func (w *World) move(p *Player, world int32, x, y, z float32, dir uint8) aoiDiff {
	w.mu.Lock()
	defer w.mu.Unlock()
	if world != 0 {
		p.WorldTid = world
	}
	p.X, p.Y, p.Z, p.Dir = x, y, z, dir
	w.place(p)
	return w.refresh(p)
}

// markReady makes p take part in the view and returns everyone it now sees.
func (w *World) markReady(p *Player) (aoiDiff, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if p.ready {
		return aoiDiff{}, false
	}
	p.ready = true
	return w.refresh(p), true
}

// beginEnter marks p ready once and returns a channel closed when entry finishes.
func (w *World) beginEnter(p *Player) (aoiDiff, bool, chan struct{}) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if p.ready {
		return aoiDiff{}, false, p.enterDone
	}
	p.ready = true
	p.enterDone = make(chan struct{})
	return w.refresh(p), true, p.enterDone
}

func (w *World) refresh(p *Player) aoiDiff {
	var d aoiDiff
	if !p.ready {
		return d
	}
	now := map[int64]*Player{}
	for _, o := range w.neighbours(p) {
		if o.ready {
			now[o.RoleID] = o
		}
	}
	for id := range p.visible {
		if _, ok := now[id]; !ok {
			delete(p.visible, id)
			if o := w.players[id]; o != nil {
				delete(o.visible, p.RoleID)
				d.left = append(d.left, o)
			}
		}
	}
	for id, o := range now {
		if p.visible[id] {
			d.stay = append(d.stay, o)
			continue
		}
		p.visible[id] = true
		o.visible[p.RoleID] = true
		d.entered = append(d.entered, o)
	}
	return d
}

// snap copies the position fields of p under the lock.
func (w *World) snap(p *Player) Player {
	w.mu.Lock()
	defer w.mu.Unlock()
	return Player{RoleID: p.RoleID, Prof: p.Prof, Level: p.Level, Exp: p.Exp, WorldTid: p.WorldTid, X: p.X, Y: p.Y, Z: p.Z, Dir: p.Dir}
}

// near returns all ready players within ViewRadius of (x, z) in world.
func (w *World) near(world int32, x, z float32) []*Player {
	w.mu.Lock()
	defer w.mu.Unlock()
	k := w.key(world, x, z)
	r2 := w.radius * w.radius
	var out []*Player
	for dx := int32(-1); dx <= 1; dx++ {
		for dz := int32(-1); dz <= 1; dz++ {
			for _, o := range w.cells[cellKey{world: world, cx: k.cx + dx, cz: k.cz + dz}] {
				if !o.ready {
					continue
				}
				ddx, ddz := o.X-x, o.Z-z
				if ddx*ddx+ddz*ddz <= r2 {
					out = append(out, o)
				}
			}
		}
	}
	return out
}
