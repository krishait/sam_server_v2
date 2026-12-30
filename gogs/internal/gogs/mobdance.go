package gogs

import "math"

// mobdance.go: AIOBJ:StartMoveWhileSkilling (NPCMoveWhileSkilling), how the
// fighters of policy200.lua move: they keep between min and max metres of the
// target and change their place there now and then. Unlike gs they stand still
// while a skill runs, and go straight instead of along the navigation mesh.
type mobDance struct {
	min, max       float32
	target         int64
	inside, sealed float64 // chance of a step in range each beat; when the target cannot act
}

// danceBeat is NPCMoveWhileSkilling::Run (GetTargetposByLogic). Caller holds n.mu.
func (n *npcSystem) danceBeat(w *npcWorld, o *NPC, m *mobDance, players map[int64]npcAIPlayer, p npcAIParams) []npcMoveMsg {
	id := m.target
	var tx, tz float32
	if pl, ok := players[id]; ok && pl.world == o.World {
		tx, tz = pl.x, pl.z
	} else if a, ok := n.actorInfo(id); ok && !a.dead && a.world == o.World {
		tx, tz = a.x, a.z
	} else {
		id = o.ai.target
		pl, ok := players[id]
		if !ok || pl.world != o.World {
			return nil
		}
		tx, tz = pl.x, pl.z
	}
	around := func() (x, z float32) {
		r := float64(m.min + n.rnd.Float32()*(m.max-m.min))
		a := float64(n.rnd.Intn(360)) * math.Pi / 180
		return tx + float32(r*math.Cos(a)), tz + float32(r*math.Sin(a))
	}
	d := dist2D(o.X, o.Z, tx, tz)
	helpless := false
	if v, ok := n.actorInfo(id); ok {
		helpless = v.seal&(sealSilent|sealIdle) != 0
	}
	var x, z float32
	switch {
	case helpless && n.rnd.Float64() <= m.sealed:
		x, z = around()
	case d > m.max: // to the middle of the range
		k := (d - (m.max+m.min)/2) / d
		x, z = o.X+(tx-o.X)*k, o.Z+(tz-o.Z)*k
	case d < 0.01:
		x, z = around()
	case d < m.min:
		x, z = o.X+(o.X-tx)*m.min/d, o.Z+(o.Z-tz)*m.min/d
	case n.rnd.Float64() <= m.inside:
		x, z = around()
	default:
		if o.ai.moved {
			return []npcMoveMsg{n.aiStop(o, p)}
		}
		return nil
	}
	return n.aiStep(w, o, p, x, z, dist2D(o.X, o.Z, x, z))
}
