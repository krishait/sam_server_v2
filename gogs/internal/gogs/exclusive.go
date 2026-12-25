package gogs

import (
	"maps"
	"time"
)

// exclusive.go: the NPCs of a story step that only one player sees.
//
// Original gs: an area of objgen.bytes with the Exclusive flag belongs to no
// controller and is never filled for the map (SpawnerManager::InsertSpawner
// keeps it by its id). An event region with event 9 lists such areas. When a
// player who meets the region's condition (in the data always "has quest N")
// walks in, EventRegion::OnAttach copies each area for him alone
// (BaseSpawner::SetExclusiveOwner, BeginSpawn); when he walks out, dies, leaves
// the map or the condition ends, OnDetach clears them. The NPCs have the
// exclusive owner type 2 (NPCSpawner::CreateMobBase): nobody else sees them,
// hits them or is hit by them.
//
// The quests live in skillhost. Each beat gogs asks it (op 0x23) about the
// quests of the regions a player stands in; an answer (frame 0x9E) that differs
// from the last one runs the regions at once, so the NPCs come with the quest.

const (
	questHas  = 1 // TaskInterface::HasTask
	questDone = 2 // TaskInterface::IsFinishedSuccess
)

// hiddenFrom: the NPC is there for another player.
func (o *NPC) hiddenFrom(role int64) bool { return o.owner != 0 && o.owner != role }

// questIs is the quest condition of EventRegion::IsEventReqSuc: state 0 done, 1
// taken, 2 neither. An answer that is not here yet is no. Caller holds n.mu.
func (n *npcSystem) questIs(role int64, quest, state int32) bool {
	v, ok := n.quests[role][quest]
	switch {
	case !ok:
		return false
	case state == 0:
		return v&questDone != 0
	case state == 1:
		return v&questHas != 0
	case state == 2:
		return v&(questHas|questDone) == 0
	}
	return false
}

// questsAsked drops what is known of the quests nobody asks about any more: it
// would be old when the player comes back. Caller holds n.mu.
func (n *npcSystem) questsAsked(ask map[int64][]int32) {
	for role, known := range n.quests {
		want := map[int32]bool{}
		for _, q := range ask[role] {
			want[q] = true
		}
		maps.DeleteFunc(known, func(q int32, _ uint8) bool { return !want[q] })
		if len(known) == 0 {
			delete(n.quests, role)
		}
	}
}

// askQuests is op 0x23 {i64 role, u16 n, n x i32 quest}.
func (s *Server) askQuests(ask map[int64][]int32) {
	if len(ask) == 0 || !s.taskOn() {
		return
	}
	for role, l := range ask {
		w := (&skillW{}).i64(role).u16(uint16(len(l)))
		for _, q := range l {
			w.i32(q)
		}
		s.combat.link.send(0x23, w)
	}
}

// onQuestStates is frame 0x9E {i64 role, u16 n, n x {i32 quest, u8 state}}.
func (s *Server) onQuestStates(r *skillR) {
	role, num := r.i64(), int(r.u16())
	n := s.npcs
	if r.bad || n == nil {
		return
	}
	changed := false
	n.mu.Lock()
	for ; num > 0; num-- {
		q, v := r.i32(), r.u8()
		if r.bad {
			break
		}
		s.questAnswered(role, q, v) // couple.go
		if old, ok := n.quests[role][q]; ok && old == v {
			continue
		}
		if n.quests == nil {
			n.quests = map[int64]map[int32]uint8{}
		}
		if n.quests[role] == nil {
			n.quests[role] = map[int32]uint8{}
		}
		n.quests[role][q], changed = v, true
	}
	n.mu.Unlock()
	if changed {
		n.regionTick(s.aiPeople())
		s.npcFlush()
	}
}

// aloneBegin is the event 9 of a region the player came into. Caller holds n.mu.
func (n *npcSystem) aloneBegin(w *npcWorld, r *regionState, role int64) {
	for _, e := range r.g.enter {
		if e.typ != regionEvNPCs {
			continue
		}
		for _, id := range e.ids {
			a := w.alone[id]
			if a == nil {
				continue
			}
			sa := &spawnArea{a: a, dir: dirByte(a.Dir), on: true, epoch: 1, owner: role}
			r.alone[role] = append(r.alone[role], sa)
			n.fillArea(w, sa, false)
		}
	}
}

// aloneEnd clears what the region made for a player. Caller holds n.mu.
func (n *npcSystem) aloneEnd(w *npcWorld, r *regionState, role int64) {
	l := r.alone[role]
	if len(l) == 0 {
		return
	}
	delete(r.alone, role)
	gone := map[*spawnArea]bool{}
	for _, sa := range l {
		sa.on, gone[sa] = false, true
	}
	n.clearAreas(w, gone)
}

// ---- the ground under a jump ----

const posWait = time.Second

// validPos is World::GetValidPos: the highest floor at x, z (terrain, bridges,
// houses), asked from skillhost (op 0x24 {i64 id, i32 world, x, y, z}, frame
// 0x9F {i64 id, y}). f gets y; the terrain when no answer comes.
func (s *Server) validPos(world int32, x, y, z float32, f func(y float32)) {
	if h, ok := s.npcs.groundY(world, x, z); ok {
		y = h
	}
	if s.combat == nil || !s.combat.link.up() {
		f(y)
		return
	}
	s.combat.ensureWorldMap(world)
	s.posMu.Lock()
	if s.posAsks == nil {
		s.posAsks = map[int64]func(float32){}
	}
	s.posNext++
	id := s.posNext
	s.posAsks[id] = f
	s.posMu.Unlock()
	s.combat.link.send(0x24, (&skillW{}).i64(id).i32(world).f32(x).f32(y).f32(z))
	time.AfterFunc(posWait, func() { s.posAnswer(id, y) })
}

func (s *Server) posAnswer(id int64, y float32) {
	s.posMu.Lock()
	f := s.posAsks[id]
	delete(s.posAsks, id)
	s.posMu.Unlock()
	if f != nil {
		f(y)
	}
}

// onValidPos is frame 0x9F.
func (s *Server) onValidPos(r *skillR) {
	id, y := r.i64(), r.f32()
	if !r.bad {
		s.posAnswer(id, y)
	}
}
