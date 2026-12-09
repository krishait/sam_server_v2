package gogs

import (
	"math"
	"time"
)

// npc_ai.go (2026-12-09): monsters fight back. A monster hurt by a player,
// or an aggressive monster that sees one, takes the player into its aggro
// list, runs to it and hits it with its normal attack skill through
// skillhost (libskill, like the players' skills). When nobody is left to
// fight it runs back to where the fight began and has full HP again.
//
// Original gs (NPCTemplateManager::Load, AggroPolicy, NPCAIWrapper,
// MeleeTask / RangeTask, NPCSkillSession):
//
//   - Template: aggressive_mode (MONSTER_CONFIG @240), sight_range (@228,
//     NPCAI::GetSightRange: how far an aggressive monster finds enemies),
//     aggro_range (@260, NPCAIWrapper::GetIgnoreRange), attack_follow_range
//     (@264, NPCAIWrapper::GetAggroFollowRange), run_speed (@296),
//     attack_player (@1048: 0 = never attacks players), normal_attack[0] =
//     id_normal_attack (@704) at level 1 with the perform times
//     diverse_pray_time (@708, ObjectInterface::GetDiversePrayTime; a time
//     of 0 makes libskill refuse the attack), passive_skill (@1028, level @1032)
//     learned by the spawner (NpcLearnSkill).
//   - A hit adds the damage to the attacker's rage (ActiveImpl::AddNPCAggro,
//     AggroList::AddRage); the target is the first of the aggro list.
//     AggroPolicy::OnHeartbeat: when the first one has not hit for aggro_time
//     seconds (@268, 0 = never) it is taken off the list (RemoveFirst); a
//     hit from it starts the time again (RefreshTimer).
//   - MeleeTask::Execute, every AI beat: a target that is gone, in another
//     world or at aggro_range or further from the monster is taken off the
//     aggro list (RemoveAggroEntry); when the monster is further than
//     attack_follow_range from where the fight began (AIPolicy::GetLastPos)
//     the fight ends. Otherwise TryNormalAttack in range
//     (ActiveImpl::NPCSkillRange = SkillInterface::NpcCastRange(skill, 1)
//     plus the bodies), else TryChaseTarget at run speed.
//   - The attack is NPCSkillSession::StartSession: CastInstantSkill for an
//     instant skill, else ActiveImpl::StartSkill (PrepareSkill +
//     StartSkill); the cooldown and the cast time are libskill's.
//   - With no aggro left the monster goes back (NPCAIWrapper::ReturnHome)
//     and its idle AI (wandering) goes on.
//
// gogs has no body sizes: a target within the skill range + npcAIReach is
// in range. The return gives full HP at once (skillhost op 0x09 ratio 1).

const (
	npcAIBeat         = 500 * time.Millisecond
	npcAIReach        = 1.0 // added to the skill range (bodies)
	npcAIDefaultRange = 3   // until skillhost tells the skill range
	npcAIDefaultLeash = 40  // aggro_range / attack_follow_range of 0
	npcAIHomeClose    = 0.5
)

// npcAI is the fight state of one monster (NPC.ai, nil when idle).
// Guarded by npcSystem.mu.
type npcAI struct {
	aggro     map[int64]int32 // role -> rage
	order     []int64         // roles in the order they hit first
	lastX     float32         // where the fight began (AIPolicy::GetLastPos)
	lastY     float32
	lastZ     float32
	returning bool
	moved     bool      // a move was sent since the last stop
	target    int64     // current target
	until     time.Time // aggro_time of the current target runs out
}

// npcAIParams are the MONSTER_CONFIG values the fight needs.
type npcAIParams struct {
	aggressive bool
	attacks    bool // attack_player and a normal attack skill
	sight      float32
	ignore     float32 // aggro_range
	follow     float32 // attack_follow_range
	run        float32
	aggroTime  time.Duration
	atk        int32
	passive    int32
	passiveLvl int32
}

func npcAIParamsOf(raw []byte) npcAIParams {
	if len(raw) < 1052 {
		return npcAIParams{}
	}
	f := func(off int) float32 { return math.Float32frombits(le32(raw, off)) }
	p := npcAIParams{aggressive: le32(raw, 240) != 0, sight: f(228), ignore: f(260), follow: f(264), run: f(296),
		aggroTime: time.Duration(f(268) * float32(time.Second)),
		atk:       int32(le32(raw, 704)), passive: int32(le32(raw, 1028)), passiveLvl: int32(le32(raw, 1032))}
	p.attacks = raw[1048] != 0 && p.atk > 0
	if p.ignore <= 0 {
		p.ignore = npcAIDefaultLeash
	}
	if p.follow <= 0 {
		p.follow = npcAIDefaultLeash
	}
	return p
}

// npcAddTail is what ADD_NPC carries after the base props: normal attack,
// passive skill and its level, diverse_pray_time[4] (@708: the perform
// times of the normal attack, gs NPCImpl::GetDiversePrayTime).
func npcAddTail(w *skillW, raw []byte) {
	p := npcAIParamsOf(raw)
	atk := p.atk
	if !p.attacks {
		atk = 0
	}
	w.i32(atk).i32(p.passive).i32(p.passiveLvl)
	for i := 0; i < 4; i++ {
		v := int32(0)
		if len(raw) >= 724 {
			v = int32(le32(raw, 708+4*i))
		}
		w.i32(v)
	}
}

// npcHurt: a player hit a monster for dmg (skillhost 0x83).
func (s *Server) npcHurt(id, role int64, dmg int32) {
	n := s.npcs
	if n == nil {
		return
	}
	if dmg < 1 {
		dmg = 1
	}
	n.mu.Lock()
	_, o := n.find(id)
	if o != nil && !o.cb.dead {
		n.addAggro(o, role, dmg, time.Now())
	}
	n.mu.Unlock()
}

// addAggro puts rage on a role; the first one starts the fight. Caller
// holds n.mu.
func (n *npcSystem) addAggro(o *NPC, role int64, rage int32, now time.Time) bool {
	p := npcAIParamsOf(o.cb.raw)
	if !p.attacks {
		return false
	}
	if o.ai == nil {
		o.ai = &npcAI{aggro: map[int64]int32{}, lastX: o.X, lastY: o.Y, lastZ: o.Z, moved: o.mv.moved}
		o.mv.cruising, o.mv.rest = false, 0
	}
	if o.ai.returning {
		return false
	}
	if _, ok := o.ai.aggro[role]; !ok {
		o.ai.order = append(o.ai.order, role)
	}
	o.ai.aggro[role] += rage
	if o.ai.target == 0 || o.ai.target == role { // AggroPolicy::RefreshTimer
		o.ai.target = role
		o.ai.until = now.Add(p.aggroTime)
	}
	return true
}

func (n *npcSystem) setAtkRange(id int64, r float32) {
	if n == nil {
		return
	}
	n.mu.Lock()
	if _, o := n.find(id); o != nil {
		o.cb.atkRange = r
	}
	n.mu.Unlock()
}

// npcAIPlayer is what the AI beat knows of a player.
type npcAIPlayer struct {
	world   int32
	x, y, z float32
}

// npcAIOut is what one AI beat sends.
type npcAIOut struct {
	moves   map[int64][]npcMoveMsg // role -> object_move
	pos     []*skillW              // POS (0x05) to skillhost
	attacks [][2]int64             // npc, target (0x0A)
	healed  []int64                // back home: full HP (0x09)
	needReg []int64                // roles whose monsters must be registered first
}

// startNPCAI runs the fight beat until stop is closed.
func (s *Server) startNPCAI(stop chan struct{}) {
	go func() {
		t := time.NewTicker(npcAIBeat)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				s.npcAIBeat()
			}
		}
	}()
}

func (s *Server) npcAIBeat() {
	c := s.combat
	if c == nil || s.npcs == nil || !c.link.up() {
		return
	}
	players := map[int64]npcAIPlayer{}
	for _, v := range s.world.Players() {
		p := s.world.Get(v.RoleID)
		if p == nil || !s.world.isReady(p) {
			continue
		}
		if a, ok := c.actor(v.RoleID); ok && a.dead {
			continue
		}
		players[v.RoleID] = npcAIPlayer{world: v.WorldTid, x: v.X, y: v.Y, z: v.Z}
	}
	out := s.npcs.aiTick(players, time.Now())
	for _, role := range out.needReg {
		if p := s.world.Get(role); p != nil {
			s.syncNPCs(p)
		}
	}
	for _, w := range out.pos {
		c.link.send(0x05, w)
	}
	for _, a := range out.attacks {
		c.link.send(0x0A, (&skillW{}).i64(a[0]).i64(a[1]))
	}
	for _, id := range out.healed {
		c.link.send(0x09, (&skillW{}).i64(id).f32(1))
	}
	for role, msgs := range out.moves {
		p := s.world.Get(role)
		if p == nil {
			continue
		}
		for _, m := range msgs {
			s.sendCmd(p, "object_move", map[string]any{"id": m.id, "x": m.x, "y": m.y, "z": m.z,
				"flags": m.flags, "use_time": m.useTime, "speed": m.speed, "face_dir": m.dir})
		}
	}
	if len(out.attacks) > 0 {
		s.count("npc.attacks")
	}
}

// aiTick is one fight beat of every monster.
func (n *npcSystem) aiTick(players map[int64]npcAIPlayer, now time.Time) npcAIOut {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := npcAIOut{moves: map[int64][]npcMoveMsg{}}
	watchers := map[int64][]int64{}
	for role, ids := range n.seen {
		if _, ok := players[role]; !ok {
			continue
		}
		for id := range ids {
			watchers[id] = append(watchers[id], role)
		}
	}
	needReg := map[int64]bool{}
	for _, w := range n.worlds {
		for _, o := range w.npcs {
			if o.cb.dead || o.cb.raw == nil {
				o.ai = nil
				continue
			}
			if o.ai == nil {
				n.aggressive(o, watchers[o.ID], players, now)
				if o.ai == nil {
					continue
				}
			}
			var msgs []npcMoveMsg
			before := [4]float32{o.X, o.Y, o.Z, float32(o.Dir)}
			msgs = n.fightBeat(w, o, players, now, &out, needReg)
			if len(msgs) > 0 {
				for _, role := range watchers[o.ID] {
					out.moves[role] = append(out.moves[role], msgs...)
				}
			}
			if o.cb.reg && before != [4]float32{o.X, o.Y, o.Z, float32(o.Dir)} {
				out.pos = append(out.pos, (&skillW{}).i64(o.ID).i32(o.World).f32(o.X).f32(o.Y).f32(o.Z).u8(o.Dir))
				o.cb.world, o.cb.x, o.cb.y, o.cb.z, o.cb.dir = o.World, o.X, o.Y, o.Z, o.Dir
			}
		}
	}
	for role := range needReg {
		out.needReg = append(out.needReg, role)
	}
	return out
}

// aggressive: an aggressive monster takes a player it sees (sight_range).
// Caller holds n.mu.
func (n *npcSystem) aggressive(o *NPC, roles []int64, players map[int64]npcAIPlayer, now time.Time) {
	p := npcAIParamsOf(o.cb.raw)
	if !p.aggressive || !p.attacks || p.sight <= 0 {
		return
	}
	best, bestD := int64(0), float32(0)
	for _, role := range roles {
		pl := players[role]
		if pl.world != o.World {
			continue
		}
		d := dist2D(o.X, o.Z, pl.x, pl.z)
		if d <= p.sight && (best == 0 || d < bestD) {
			best, bestD = role, d
		}
	}
	if best != 0 {
		n.addAggro(o, best, 1, now)
	}
}

// fightBeat is MeleeTask::Execute for one monster. Caller holds n.mu.
func (n *npcSystem) fightBeat(w *npcWorld, o *NPC, players map[int64]npcAIPlayer, now time.Time, out *npcAIOut, needReg map[int64]bool) []npcMoveMsg {
	ai := o.ai
	p := npcAIParamsOf(o.cb.raw)
	if ai.returning {
		return n.goHome(w, o, p, out)
	}
	if dist2D(o.X, o.Z, ai.lastX, ai.lastZ) > p.follow { // too far from where the fight began
		return n.startHome(w, o, p, out)
	}
	if ai.target != 0 && p.aggroTime > 0 && now.After(ai.until) { // AggroPolicy::OnHeartbeat
		delete(ai.aggro, ai.target)
		ai.target = 0
		ai.until = now.Add(p.aggroTime)
	}
	// the target: most rage among the ones still here
	var target int64
	var rage int32
	for _, role := range ai.order {
		r, ok := ai.aggro[role]
		if !ok {
			continue
		}
		pl, here := players[role]
		if !here || pl.world != o.World || dist2D(o.X, o.Z, pl.x, pl.z) >= p.ignore {
			delete(ai.aggro, role)
			continue
		}
		if target == 0 || r > rage {
			target, rage = role, r
		}
	}
	ai.order = ai.order[:0]
	for role := range ai.aggro {
		ai.order = append(ai.order, role)
	}
	if target == 0 {
		return n.startHome(w, o, p, out)
	}
	if target != ai.target {
		ai.target = target
		ai.until = now.Add(p.aggroTime)
	}
	if !o.cb.reg {
		needReg[target] = true
		return nil
	}
	pl := players[target]
	rng := o.cb.atkRange
	if rng <= 0 {
		rng = npcAIDefaultRange
	}
	d := dist2D(o.X, o.Z, pl.x, pl.z)
	if d <= rng+npcAIReach {
		var msgs []npcMoveMsg
		o.Dir = dirByte([3]float32{pl.x - o.X, 0, pl.z - o.Z})
		if ai.moved {
			msgs = append(msgs, n.aiStop(o, p))
		}
		out.attacks = append(out.attacks, [2]int64{o.ID, target})
		return msgs
	}
	if p.run <= 0 { // cannot move: waits for the target to come near
		return nil
	}
	stopAt := rng * 0.8
	if stopAt < 0.8 {
		stopAt = 0.8
	}
	return n.aiStep(w, o, p, pl.x, pl.z, d-stopAt)
}

// startHome ends the fight: NPCAIWrapper::ReturnHome to the fight's start.
func (n *npcSystem) startHome(w *npcWorld, o *NPC, p npcAIParams, out *npcAIOut) []npcMoveMsg {
	o.ai.returning = true
	o.ai.aggro, o.ai.order, o.ai.target = map[int64]int32{}, nil, 0
	return n.goHome(w, o, p, out)
}

func (n *npcSystem) goHome(w *npcWorld, o *NPC, p npcAIParams, out *npcAIOut) []npcMoveMsg {
	ai := o.ai
	d := dist2D(o.X, o.Z, ai.lastX, ai.lastZ)
	if d > npcAIHomeClose && p.run > 0 {
		return n.aiStep(w, o, p, ai.lastX, ai.lastZ, d)
	}
	var msgs []npcMoveMsg
	if d > npcAIHomeClose { // cannot run: put it back
		n.setNPCPos(w, o, ai.lastX, ai.lastZ)
		o.Y = ai.lastY
	}
	if ai.moved {
		msgs = append(msgs, n.aiStop(o, p))
	}
	o.mv.moved = false
	o.ai = nil
	if o.cb.reg {
		out.healed = append(out.healed, o.ID)
	}
	return msgs
}

// aiStep runs up to `want` metres towards x, z (TryChaseTarget / ReturnHome).
func (n *npcSystem) aiStep(w *npcWorld, o *NPC, p npcAIParams, x, z, want float32) []npcMoveMsg {
	ai := o.ai
	dx, dz := x-o.X, z-o.Z
	d := float32(math.Hypot(float64(dx), float64(dz)))
	if d < 0.01 || want <= 0 {
		return nil
	}
	step := p.run * float32(npcAIBeat) / float32(time.Second)
	if step > want {
		step = want
	}
	n.setNPCPos(w, o, o.X+dx/d*step, o.Z+dz/d*step)
	o.Dir = dirByte([3]float32{dx, 0, dz})
	msg := npcMoveMsg{id: o.ID, x: o.X, y: o.Y, z: o.Z, speed: speedFixed(p.run), dir: o.Dir,
		useTime: uint16(npcAIBeat / time.Millisecond)}
	if !ai.moved {
		msg.useTime, msg.flags = 0, moveFlagFirst
	}
	ai.moved = true
	return []npcMoveMsg{msg}
}

func (n *npcSystem) aiStop(o *NPC, p npcAIParams) npcMoveMsg {
	o.ai.moved = false
	return npcMoveMsg{id: o.ID, x: o.X, y: o.Y, z: o.Z, flags: moveFlagStop, speed: speedFixed(p.run), dir: o.Dir,
		useTime: uint16(npcAIBeat / time.Millisecond)}
}

func dist2D(x1, z1, x2, z2 float32) float32 {
	return float32(math.Hypot(float64(x2-x1), float64(z2-z1)))
}
