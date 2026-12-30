package gogs

import (
	"math"
	"math/rand"
	"slices"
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
// 2026-12-09 second step (bodies, aggro from skills, help, policies):
//
//   - Body size: gs Object body = MONSTER_CONFIG size (@36, NPCTemplate
//     body_size) * strong factor, players 0. ActiveImpl::NPCSkillRange adds
//     both bodies to the skill range; skillhost gets the body in the ADD_NPC
//     tail (ObjectInterface::GetBodySize / QueryObject for libskill).
//   - Aggro comes from libskill: SkillInterface::BeAttacked (damage) and
//     BeCursed (debuffs) call ObjectInterface::AddAggro on the one hit
//     (skillhost 0x87; NPCImpl::AddNPCAggro, players ignore it),
//     BeBlessed (heals, buffs) calls AddAggroToEnemy on the one helped
//     (0x88; PlayerImpl sends the rage to every NPC that fights the player),
//     Taunt calls BeTaunted (0x89, seconds: the taunter is the target for
//     that long). With an older skillhost the HP drop (0x83) is the aggro.
//   - id_strategy (MONSTER_CONFIG @60): the traps and pillars that never leave
//     their place, see aiNothing and fixed (2026-12-27).
//   - Help: NPCImpl::OnEnterCombat asks for help when MONSTER_CONFIG
//     ask_help_mode (@244) is set: monsters within ask_help_range (@248)
//     that can help (npc_policy.go askHelp) take its aggro. Trigger op 25
//     does the same.
//   - Skills besides the normal attack come from the trigger policy
//     (npc_policy.go): a skill task runs to the skill's range and casts it
//     (skillhost 0x0B, answer 0x8A); the normal attack waits meanwhile.
//
// The return gives full HP at once (skillhost op 0x09 ratio 1).

const (
	npcAIBeat         = 500 * time.Millisecond
	npcAIDefaultRange = 3  // until skillhost tells the skill range
	npcAIDefaultLeash = 40 // aggro_range / attack_follow_range of 0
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
	decayAt   time.Time // aggro_half_decay: next halving time

	started    bool            // policy start-combat triggers ran
	task       *npcSkillTask   // policy skill to cast (SkillTask2)
	next       []*npcSkillTask // the ones after it (AIPolicy::AddTask)
	taunt      int64           // BeTaunted: forced target until tauntUntil
	tauntUntil time.Time
	flee       *[2]float32 // trigger op 10: runs there first
}

// npcSkillTask is SkillTask2: a policy skill on a target.
type npcSkillTask struct {
	skill, level int32
	target       int64
	rng          float32 // skillhost said: range with bodies (0 = not known yet)
	sent         bool    // waiting for skillhost's answer (0x8A)
	at           time.Time
}

// npcAIParams are the MONSTER_CONFIG values the fight needs.
type npcAIParams struct {
	aggressive bool
	attacks    bool // attack_player; without a normal attack (traps, bubbles) it still fights: its policy does the rest
	sight      float32
	ignore     float32 // aggro_range
	follow     float32 // attack_follow_range
	run        float32
	aggroTime  time.Duration
	halfDecay  time.Duration // aggro_half_decay (@272)
	atk        int32
	passive    int32
	passiveLvl int32
	size       float32 // body size before the strong factor
	helpMode   uint32  // ask_help_mode
	helpRange  float32
	strategy   int32 // id_strategy
}

// id_strategy (@60, AIPolicy::AddPrimaryTask): what a monster does by itself in
// a fight. Others than these are in no monster of the data (1 range, 2 magic,
// 3 both, 5 and 8 run away).
const (
	aiMelee     = 0 // runs after the target and hits it
	aiFixMelee  = 4 // hits what is in range, never moves (also 9)
	aiNothing   = 6 // no task at all: only its policy or script acts (traps, pillars of fire)
	aiFixMagic  = 7
	aiFixMelee2 = 9
)

// fixed is AIPolicy::IsFixStrategy: it does not run after anybody, not even
// for a skill of its policy (SkillTask2).
func (p npcAIParams) fixed() bool {
	return p.strategy == aiFixMelee || p.strategy == aiFixMagic || p.strategy == aiFixMelee2
}

func npcAIParamsOf(raw []byte) npcAIParams {
	if len(raw) < 1052 {
		return npcAIParams{}
	}
	f := func(off int) float32 { return math.Float32frombits(le32(raw, off)) }
	p := npcAIParams{aggressive: le32(raw, 240) != 0, sight: f(228), ignore: f(260), follow: f(264), run: f(296),
		aggroTime: time.Duration(f(268) * float32(time.Second)),
		atk:       int32(le32(raw, 704)), passive: int32(le32(raw, 1028)), passiveLvl: int32(le32(raw, 1032)),
		size: f(36), helpMode: le32(raw, 244), helpRange: f(248), strategy: int32(le32(raw, 60))}
	if d := f(272); d > 0 {
		p.halfDecay = time.Duration(d * float32(time.Second))
	}
	p.attacks = raw[1048] != 0
	if p.ignore <= 0 {
		p.ignore = npcAIDefaultLeash
	}
	if p.follow <= 0 {
		p.follow = npcAIDefaultLeash
	}
	return p
}

// npcBody is the gs body size: template size * strong factor.
func npcBody(raw []byte, strong float32) float32 {
	if strong <= 0 {
		strong = 1
	}
	b := npcAIParamsOf(raw).size * strong
	if b < 0 || b != b {
		return 0
	}
	return b
}

// npcAddTail is what ADD_NPC carries after the base props: normal attack,
// passive skill and its level, diverse_pray_time[4] (@708: the perform
// times of the normal attack, gs NPCImpl::GetDiversePrayTime), body size.
func npcAddTail(w *skillW, raw []byte, strong float32) {
	p := npcAIParamsOf(raw)
	w.i32(p.atk).i32(p.passive).i32(p.passiveLvl)
	for i := 0; i < 4; i++ {
		v := int32(0)
		if len(raw) >= 724 {
			v = int32(le32(raw, 708+4*i))
		}
		w.i32(v)
	}
	w.f32(npcBody(raw, strong))
}

// npcHurt: a player hit a monster for dmg (skillhost 0x83). Only with a
// skillhost that does not send AddAggro (0x87).
func (s *Server) npcHurt(id, role int64, dmg int32) {
	n := s.npcs
	if n == nil || (n.ext != nil && n.ext.aggroEv.Load()) {
		return
	}
	if dmg < 1 {
		dmg = 1
	}
	n.mu.Lock()
	_, o := n.find(id)
	if o != nil && !o.cb.dead {
		n.addAggro(o, role, dmg, n.now())
	}
	n.mu.Unlock()
}

// addAggro puts rage on a role; the first one starts the fight. Caller
// holds n.mu.
func (n *npcSystem) addAggro(o *NPC, role int64, rage int32, now time.Time) bool {
	if o.sm != nil { // summon.go: a monster hit the summon
		if _, t := n.find(role); t != nil && t.sm == nil && !t.cb.dead && o.ai != nil && rage > 0 {
			if _, ok := o.ai.aggro[role]; !ok {
				o.ai.order = append(o.ai.order, role)
			}
			o.ai.aggro[role] += rage
		}
		return false
	}
	p := npcAIParamsOf(o.cb.raw)
	if o.cb.dead || !p.attacks && !isNPCID(role) {
		return false
	}
	if !isNPCID(role) && o.hiddenFrom(role) || !n.shares(o, role) { // exclusive.go, questunit.go
		return false
	}
	if isNPCID(role) { // an attackable summon (summon.go) or a monster of the other side (npc_faction.go)
		_, t := n.find(role)
		if t == nil || t.sm != nil && !t.sm.attackable || t.sm == nil && !n.foes(o, t) {
			return false
		}
	}
	if rage <= 0 { // less rage (AggroList::AddRage, at least 1 stays)
		if o.ai != nil {
			if r, ok := o.ai.aggro[role]; ok {
				if r += rage; r < 1 {
					r = 1
				}
				o.ai.aggro[role] = r
			}
		}
		return false
	}
	start := false
	if o.ai == nil {
		if _, t := n.find(role); (t == nil || t.sm != nil) && !n.fights(o, role) { // npc_faction.go, battle.go
			return false
		}
		o.ai = &npcAI{aggro: map[int64]int32{}, lastX: o.X, lastY: o.Y, lastZ: o.Z, moved: o.mv.moved}
		if p.halfDecay > 0 {
			o.ai.decayAt = now.Add(p.halfDecay)
		}
		o.mv.cruising, o.mv.rest = false, 0
		start = true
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
	if start && p.helpMode != 0 { // NPCImpl::OnEnterCombat: ask_help_mode
		w, _ := n.find(o.ID)
		n.askHelp(w, o, 0, p.helpRange, now)
	}
	return true
}

// npcAggro is ObjectInterface::AddAggro on a monster (skillhost 0x87:
// damage and debuffs).
func (s *Server) npcAggro(id, who int64, rage int32) {
	n := s.npcs
	if n == nil {
		return
	}
	if n.ext != nil {
		n.ext.aggroEv.Store(true)
	}
	n.mu.Lock()
	now := n.now()
	if _, o := n.find(id); o != nil {
		n.addAggro(o, who, rage, now)
		if !isNPCID(who) && rage > 0 && o.sm == nil {
			n.summonFollowAggro(who, id, now) // summon.go
		}
	}
	n.mu.Unlock()
}

// npcHealAggro is PlayerImpl::AddAggroToEnemy (skillhost 0x88): who healed
// or helped player; every monster that fights player gets rage on who.
func (s *Server) npcHealAggro(player, who int64, rage int32) {
	n := s.npcs
	if n == nil || isNPCID(who) {
		return
	}
	now := n.now()
	n.mu.Lock()
	for _, w := range n.worlds {
		for _, o := range w.npcs {
			if o.ai == nil || o.ai.returning {
				continue
			}
			if _, ok := o.ai.aggro[player]; ok {
				n.addAggro(o, who, rage, now)
			}
		}
	}
	n.mu.Unlock()
}

// npcTaunt is BeTaunted (skillhost 0x89): who is the target for sec seconds.
func (s *Server) npcTaunt(id, who int64, sec int32) {
	n := s.npcs
	if n == nil || sec <= 0 {
		return
	}
	now := n.now()
	n.mu.Lock()
	if _, o := n.find(id); o != nil && n.addAggro(o, who, 1, now) {
		o.ai.taunt, o.ai.tauntUntil = who, now.Add(time.Duration(sec)*time.Second)
	}
	n.mu.Unlock()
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
	hp      int32
	sneak   bool // sneak.go: aggressive monsters do not find the player

	dead                bool
	prof, gender, level uint8
	mp, maxHP           int32
	body                float32 // summons and monsters

	team   int64 // questunit.go
	league int64 // leaguewar.go: the guild, the rank in it, the marks of the war
	rank   uint8
	mode   uint64
}

// npcAIOut is what one AI beat sends.
type npcAIOut struct {
	moves    map[int64][]npcMoveMsg // role -> object_move
	pos      []*skillW              // POS (0x05) to skillhost
	attacks  [][2]int64             // npc, target (0x0A)
	healed   []int64                // back home: full HP (0x09)
	needReg  []int64                // roles whose monsters must be registered first
	casts    []npcCastReq           // policy skills (0x0B)
	casters  []int64                // of them those skillhost does not know yet
	learns   []npcLearn             // skills of the fighters (0x1E)
	unsummon []int64                // summon.go: summons that go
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
	people := s.aiPeople()
	players := map[int64]npcAIPlayer{}
	for id, p := range people {
		if !p.dead {
			players[id] = p
		}
	}
	if x := s.npcs.ext; x != nil {
		s.npcs.mu.Lock()
		x.people = people
		s.npcs.mu.Unlock()
	}
	defer s.npcFlush()
	out := s.npcs.aiTick(players, s.npcs.now())
	for _, role := range out.needReg {
		if p := s.world.Get(role); p != nil {
			s.syncNPCs(p)
		}
	}
	s.regCasters(out.casters) // npc_combat.go
	for _, w := range out.pos {
		c.link.send(0x05, w)
	}
	for _, a := range out.attacks {
		c.link.send(0x0A, (&skillW{}).i64(a[0]).i64(a[1]))
	}
	for _, id := range out.healed {
		c.link.send(0x09, (&skillW{}).i64(id).f32(1))
	}
	for _, l := range out.learns {
		w := (&skillW{}).i64(l.npc).i32(l.level).i32(int32(len(l.skills)))
		for _, id := range l.skills {
			w.i32(id)
		}
		c.link.send(0x1E, w)
	}
	for _, r := range out.casts {
		c.link.send(0x0B, (&skillW{}).i64(r.npc).i64(r.target).i32(r.skill).i32(r.level))
	}
	for _, id := range out.unsummon { // summon.go
		s.npcRemove(id)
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

// aiPeople is what the AI and the scripts know of the players of the line.
func (s *Server) aiPeople() map[int64]npcAIPlayer {
	out := map[int64]npcAIPlayer{}
	for _, v := range s.world.Players() {
		p := s.world.Get(v.RoleID)
		if p == nil || !s.world.isReady(p) {
			continue
		}
		pl := npcAIPlayer{world: v.WorldTid, x: v.X, y: v.Y, z: v.Z, sneak: s.world.isSneak(p), level: v.Level,
			prof: p.Prof, gender: p.Gender, team: s.teamOf(v.RoleID)}
		if p.info != nil {
			pl.league, pl.rank = p.info.LeagueId, p.info.LeagueCaste
		}
		if s.combat != nil {
			if a, ok := s.combat.actor(v.RoleID); ok {
				pl.hp, pl.maxHP, pl.mp, pl.dead, pl.mode = a.hp, a.maxHP, a.mp, a.dead, a.mode
			}
		}
		out[v.RoleID] = pl
	}
	return out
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
	masters := players
	players = make(map[int64]npcAIPlayer, len(masters))
	for k, v := range masters {
		players[k] = v
	}
	n.summonTargets(players) // summon.go: monsters fight them like players
	n.mobTargets(players)
	near := n.inspired(masters)
	for _, w := range n.worlds {
		for _, o := range w.npcs {
			if n.warHidden(w, o) {
				o.ai = nil
				continue
			}
			if o.cb.dead || o.cb.raw == nil {
				if o.sm == nil {
					o.ai = nil
				}
				continue
			}
			if o.sm != nil { // summon.go
				before := [4]float32{o.X, o.Y, o.Z, float32(o.Dir)}
				if msgs := n.summonBeat(w, o, masters, now, &out); len(msgs) > 0 {
					for _, role := range watchers[o.ID] {
						out.moves[role] = append(out.moves[role], msgs...)
					}
				}
				if o.cb.reg && before != [4]float32{o.X, o.Y, o.Z, float32(o.Dir)} {
					out.pos = append(out.pos, (&skillW{}).i64(o.ID).i32(o.World).f32(o.X).f32(o.Y).f32(o.Z).u8(o.Dir))
					o.cb.world, o.cb.x, o.cb.y, o.cb.z, o.cb.dir = o.World, o.X, o.Y, o.Z, o.Dir
				}
				continue
			}
			if n.callerGone(o) { // questunit.go
				out.unsummon = append(out.unsummon, o.ID)
				continue
			}
			pc := &aiCtx{w: w, o: o, players: players, now: now}
			st := n.polState(pc) // npc_policy.go
			if o.ai == nil {
				n.aggressive(o, watchers[o.ID], players, now)
			}
			if o.ai != nil && !o.ai.started && !o.ai.returning { // AIPolicy::EnableCombat(true)
				o.ai.started = true
				if st != nil {
					n.polFire(pc, st, aiEvStart)
				}
			}
			awake := n.thinks(o, near[w.tid], now)
			if st != nil && awake {
				n.polBeat(pc, st)
			}
			if awake {
				n.guard(w, o, players, now) // camp.go
			}
			sc := n.script(w, o, now) // mobscript.go
			if sc != nil && awake {
				n.scriptBeat(pc, sc)
			}
			if sc != nil && o.cb.reg && !sc.taught {
				sc.taught = true
				if len(sc.learn) > 0 {
					l := npcLearn{npc: o.ID, level: int32(o.Level), skills: sc.learn}
					if le32(o.cb.raw, 64) != 0 && l.level <= 20 { // gs teaches the fighters nothing up to level 20
						l.level = 0
					}
					if o.shadow != nil { // it has the skills of the player
						l.level, l.skills = 0, append(slices.Clone(sc.learn), o.shadow.skillList()...)
					}
					out.learns = append(out.learns, l)
				}
			}
			if w.npcs[o.ID] != o { // it took itself off the map
				continue
			}
			var msgs []npcMoveMsg
			if sc != nil && (o.ai == nil || !o.ai.returning) {
				before := [4]float32{o.X, o.Y, o.Z, float32(o.Dir)}
				busy, ms := n.taskBeat(w, o, sc, now)
				for _, role := range watchers[o.ID] {
					out.moves[role] = append(out.moves[role], ms...)
				}
				if o.cb.reg && before != [4]float32{o.X, o.Y, o.Z, float32(o.Dir)} {
					out.pos = append(out.pos, (&skillW{}).i64(o.ID).i32(o.World).f32(o.X).f32(o.Y).f32(o.Z).u8(o.Dir))
					o.cb.world, o.cb.x, o.cb.y, o.cb.z, o.cb.dir = o.World, o.X, o.Y, o.Z, o.Dir
				}
				if busy {
					continue
				}
			}
			if o.ai == nil {
				continue
			}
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
	n.scriptMsgs()
	for role := range needReg {
		out.needReg = append(out.needReg, role)
	}
	if n.ext != nil {
		for _, r := range n.ext.casts {
			if _, o := n.find(r.npc); o != nil && o.cb.raw != nil && !o.cb.dead {
				if !o.cb.reg {
					out.casters = append(out.casters, r.npc)
				}
				out.casts = append(out.casts, r)
			}
		}
		n.ext.casts = n.ext.casts[:0]
	}
	return out
}

// mobTargets adds the monsters that others fight. Caller holds n.mu.
func (n *npcSystem) mobTargets(players map[int64]npcAIPlayer) {
	for _, w := range n.worlds {
		for _, o := range w.npcs {
			if o.ai == nil || o.sm != nil || o.cb.dead {
				continue
			}
			for id := range o.ai.aggro {
				if _, ok := players[id]; ok || !isNPCID(id) {
					continue
				}
				if t := w.npcs[id]; t != nil && t.sm == nil && n.foes(o, t) {
					players[id] = t.asTarget()
				}
			}
		}
	}
}

// asTarget is a monster that others fight, for the beat.
func (o *NPC) asTarget() npcAIPlayer {
	return npcAIPlayer{world: o.World, x: o.X, y: o.Y, z: o.Z, hp: o.cb.hp, level: o.Level, maxHP: o.MaxHP, body: npcBody(o.cb.raw, o.Strong)}
}

// Which monsters think. gs beats a monster every second only while a player
// was near in the last 20 s (Grid::InspireNPC from the player's heartbeat: the
// slices within mob_probe_range) or its template says is_fast; the others get
// one heartbeat in 30 (Game::Insertor::push_back(NPC)). Their timers count
// heartbeats, so they stand nearly still too.
const (
	aiSliceStep  = 14 // gs.conf slice_step
	aiSliceNear  = 4  // BuildSliceMask of mob_probe_range 50
	aiAwakeTime  = 20 * time.Second
	aiDozeBeat   = 30 * time.Second
	aiFastOffset = 384 // MONSTER_CONFIG is_fast
)

// inspired is the slices the players stand in, by world. Caller holds n.mu.
func (n *npcSystem) inspired(players map[int64]npcAIPlayer) map[int32][][2]int32 {
	if n.ext != nil && n.ext.people != nil { // the dead ones too
		players = n.ext.people
	}
	out := map[int32][][2]int32{}
	for _, p := range players {
		out[p.world] = append(out[p.world], aiSlice(p.x, p.z))
	}
	return out
}

func aiSlice(x, z float32) [2]int32 {
	return [2]int32{int32(math.Floor(float64(x) / aiSliceStep)), int32(math.Floor(float64(z) / aiSliceStep))}
}

// thinks: does its policy or script get this beat? Caller holds n.mu.
func (n *npcSystem) thinks(o *NPC, near [][2]int32, now time.Time) bool {
	if o.ai != nil || len(o.cb.raw) >= aiFastOffset+4 && le32(o.cb.raw, aiFastOffset) == 1 {
		return true
	}
	at := aiSlice(o.X, o.Z)
	for _, p := range near {
		if dx, dz := at[0]-p[0], at[1]-p[1]; max(dx, -dx, dz, -dz) <= aiSliceNear {
			if a := now.Add(aiAwakeTime); a.After(o.awake) {
				o.awake = a
			}
			break
		}
	}
	if o.awake.IsZero() {
		// In gs the first heartbeat of a distant monster comes up to 30 s after
		// it appears; a script that sets the scene data of a dungeon up in Main
		// (policy8.lua) then wipes what a quick group did by then. Here it
		// begins at once, and dozes off at a random moment.
		o.awake = now.Add(aiAwakeTime)
		o.doze = o.awake.Add(time.Duration(rand.Int63n(int64(aiDozeBeat))))
	}
	if now.Before(o.awake) {
		return true
	}
	if now.Before(o.doze) {
		return false
	}
	o.doze = now.Add(aiDozeBeat)
	return true
}

// aggressive: an aggressive monster takes a player it sees (sight_range).
// Caller holds n.mu.
func (n *npcSystem) aggressive(o *NPC, roles []int64, players map[int64]npcAIPlayer, now time.Time) {
	p := npcAIParamsOf(o.cb.raw)
	if !p.aggressive || !p.attacks || p.sight <= 0 || !n.fightsPlayers(o) && !n.anySide() {
		return
	}
	best, bestD := int64(0), float32(0)
	for _, role := range roles {
		pl := players[role]
		if pl.world != o.World || pl.sneak {
			continue
		}
		d := dist2D(o.X, o.Z, pl.x, pl.z)
		if d <= p.sight && (best == 0 || d < bestD) && n.fights(o, role) {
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
	if p.halfDecay > 0 && !ai.decayAt.IsZero() && !now.Before(ai.decayAt) { // aggro_half_decay
		for role, r := range ai.aggro {
			ai.aggro[role] = max(r/2, 1)
		}
		ai.decayAt = now.Add(p.halfDecay)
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
	if ai.taunt != 0 { // BeTaunted
		if _, ok := ai.aggro[ai.taunt]; ok && now.Before(ai.tauntUntil) {
			target = ai.taunt
		} else {
			ai.taunt = 0
		}
	}
	if target == 0 {
		return n.startHome(w, o, p, out)
	}
	if target != ai.target {
		ai.target = target
		ai.until = now.Add(p.aggroTime)
	}
	if isNPCID(target) { // perhaps nobody sees them
		_, t := n.find(target)
		if t == nil { // a script took it off the map in this beat
			delete(ai.aggro, target)
			ai.target = 0
			return nil
		}
		if !o.cb.reg || !t.cb.reg {
			for _, m := range []*NPC{o, t} {
				if !m.cb.reg {
					out.casters = append(out.casters, m.ID)
				}
			}
			return nil
		}
	} else if !o.cb.reg {
		needReg[target] = true
		return nil
	}
	if f := ai.flee; f != nil { // trigger op 10
		if d := dist2D(o.X, o.Z, f[0], f[1]); d > 0.5 && p.run > 0 && o.cb.seal&(sealRoot|sealIdle) == 0 {
			return n.aiStep(w, o, p, f[0], f[1], d)
		}
		ai.flee = nil
	}
	if t := ai.task; t != nil { // policy skill (SkillTask2)
		if t.at.IsZero() { // it waited for another one
			t.at = now
		}
		if now.Sub(t.at) > npcTaskTimeout {
			o.skillDone(t)
		} else if t.sent {
			return nil // skillhost answers (0x8A)
		} else if t.target == o.ID {
			t.sent = true
			out.casts = append(out.casts, npcCastReq{npc: o.ID, target: t.target, skill: t.skill, level: t.level})
			return nil
		} else if tp, ok := players[t.target]; ok {
			d := dist2D(o.X, o.Z, tp.x, tp.z)
			if t.rng <= 0 || d <= t.rng {
				var msgs []npcMoveMsg
				o.Dir = dirByte([3]float32{tp.x - o.X, 0, tp.z - o.Z})
				if ai.moved {
					msgs = append(msgs, n.aiStop(o, p))
				}
				t.sent = true
				out.casts = append(out.casts, npcCastReq{npc: o.ID, target: t.target, skill: t.skill, level: t.level})
				return msgs
			}
			if p.run > 0 && !p.fixed() {
				return n.aiStep(w, o, p, tp.x, tp.z, d-t.rng*0.8)
			}
			o.skillDone(t)
		} else {
			t.sent = true
			out.casts = append(out.casts, npcCastReq{npc: o.ID, target: t.target, skill: t.skill, level: t.level})
			return nil
		}
	}
	pl := players[target]
	if o.sc != nil && o.sc.dance != nil && p.run > 0 {
		return n.danceBeat(w, o, o.sc.dance, players, p)
	}
	if p.strategy == aiNothing { // no MeleeTask: stays where it is and does not turn
		if ai.moved {
			return []npcMoveMsg{n.aiStop(o, p)}
		}
		return nil
	}
	rng := o.cb.atkRange
	if rng <= 0 {
		rng = npcAIDefaultRange
	}
	rng += npcBody(o.cb.raw, o.Strong) + pl.body // NPCSkillRange: + bodies (players 0)
	d := dist2D(o.X, o.Z, pl.x, pl.z)
	if d <= rng {
		var msgs []npcMoveMsg
		o.Dir = dirByte([3]float32{pl.x - o.X, 0, pl.z - o.Z})
		if ai.moved {
			msgs = append(msgs, n.aiStop(o, p))
		}
		if p.atk > 0 {
			out.attacks = append(out.attacks, [2]int64{o.ID, target})
		}
		return msgs
	}
	if p.run <= 0 || p.fixed() { // cannot move: waits for the target to come near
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
	n.updateHit(o)
	o.ai.aggro, o.ai.order, o.ai.target = map[int64]int32{}, nil, 0
	o.ai.task, o.ai.next, o.ai.taunt = nil, nil, 0
	if o.ai.started { // AIPolicy::EnableCombat(false)
		n.polEndCombat(&aiCtx{w: w, o: o, now: n.now()})
	}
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
	n.updateHit(o)
	o.cb.dmg = nil
	if o.cb.reg {
		out.healed = append(out.healed, o.ID)
	}
	return msgs
}

// aiStep runs up to `want` metres towards x, z (TryChaseTarget / ReturnHome).
func (n *npcSystem) aiStep(w *npcWorld, o *NPC, p npcAIParams, x, z, want float32) []npcMoveMsg {
	ai := o.ai
	if o.cb.seal&(sealRoot|sealIdle) != 0 { // buff.go: rooted / idle seal, no moves
		if ai.moved {
			return []npcMoveMsg{n.aiStop(o, p)}
		}
		return nil
	}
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
