package gogs

import (
	"encoding/binary"
	"log"
	"slices"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// ladder.go: the ranked arena one against one (pvp ladder): the player fights
// a monster with the properties, skills and looks of the player (or the robot)
// at a rank of the ladder. ctrl keeps the ladder (net_v2 PvpLadderManager).
//
//	C2S create_instance (tid 1447, defender, rank) -> InstanceCreateRequest
//	-> ctrl checks the rank and asks a line that registered the template
//	(InstanceServerRegister) with the rpc InstanceCreate -> the line makes the
//	arena (PLWorldManager::CreateLadderSceneStep1 / 2) -> ctrl moves the player.
//
// PLWorldImpl: prepare (30 s or until the client says enter_pvpladder_combat)
// -> open (60 s) -> finish (5 s, 7 with a new best rank) -> closing. The copy
// of a player is monster 4633.. (is_player_shadow 1..6, script policy200.lua)
// with the active_prop, the skills and the branch skills of the player, worked
// out by growthhost from InfoForPVPLadder of the database. A robot is the
// monster shadow_id of PVPLADDER_CONFIG as it is.
//
// Not here: itemforbid and buffforbid of contestforbid.txt.

const (
	growPortrait = 12 // growPacket.to: 5 x {u8 level, u8 n, n x u16 skill}, u16 luck skill, u8 level

	ladderInstTid   = 1447 // PLWorldManager::PVPLadderTempeleteID
	ladderMapTid    = 126
	ladderWorldType = 3 // gs.conf type, WorldType of the messages
	instTypeLadder  = 5 // DYNAMIC_INSTANCE_CONFIG type
	loginLadder     = 16

	ladderEntryAtk = 1444 // the NPCs of the map that mark the places
	ladderEntryDef = 2579

	ladderPrepare = 0
	ladderOpen    = 1
	ladderFinish  = 2
	ladderClosing = 3

	ladderPrepareSecs = 30
	ladderOpenSecs    = 60
	ladderFinishSecs  = 5
	ladderRecordSecs  = 7 // a new best rank
	ladderCloseSecs   = 3

	ladderNpcFlag = 0x1000000 // IsNPCID: a robot's id, the monster in the low half

	errLadderSelf   = 8
	ladderSealBuff  = 0xb0 // nobody moves or is hurt before it starts
	ladderOpenBuff  = 0x13 // buff id the attacker must not have while it is open
	ladderBuffAtk   = 0x196
	ladderBuffDef   = 0x1ad
	ladderStateName = 0x80000000000 // Object state: the name follows

	ladderCmdResult = 0xa // PVPLadderCommand
	ladderCmdData   = 0xc
)

var ladderShadows = [6]uint32{4633, 4634, 4635, 4636, 4637, 14515} // by profession

// ladderFight is the PLWorldImpl part of an instance. Guarded by instState.mu.
type ladderFight struct {
	attacker, defender int64
	rank, highRank     int32 // of the defender; best rank of the attacker so far
	status, timeout    int
	result             int // 0 won, 1 lost, -1 not known yet
	npc                int64
	done               bool // reward and result given
	finished           int  // seconds since the end
}

// shadowOf is what makes a monster the copy of a player.
type shadowOf struct {
	role         int64
	name         []byte // UTF-16
	prof, gender uint8
	skin         uint16
	weapon       int32
	props        []byte
	skills       []byte
	buttons      []shadowButton // GetPortraitSkillInfo
	luck         int32
	luckLevel    int32
}

type shadowButton struct {
	level  int32
	skills []int32
}

func ladderRobot(role int64) bool { return (role>>32)&ladderNpcFlag != 0 }

// ladderRegister tells ctrl that this line hosts the arena, the dungeons of
// matched teams, the battlefields and the homes.
func (s *Server) ladderRegister(l *link) {
	open := append(s.platformHosts(), s.homeHosts()...) // platform.go, home_world.go
	if s.growth != nil && s.npcs != nil && s.instTemplOf(ladderInstTid) != nil {
		open = append(open, uproto.InstanceOpenInfo{TID: ladderInstTid, WorldTID: ladderMapTid, InstanceType: instTypeLadder})
	}
	if len(open) > 0 {
		if l.send(uproto.TypeInstanceServerRegister, &uproto.InstanceServerRegister{LineID: s.cfg.LineID, OpenList: open}) == nil {
			log.Printf("gogs: %d dungeons, battlefields and homes registered in ctrl", len(open))
			s.count("instance.registered")
		}
	}
}

// ---- the challenge ----

// ladderChallenge is PLWorldManager::RequestCreateInstance: create_instance
// {i32 tid, i64 defender, i64 rank}.
func (s *Server) ladderChallenge(p *Player, data []byte) {
	defender, rank := int64(binary.LittleEndian.Uint64(data[6:])), int32(binary.LittleEndian.Uint32(data[14:]))
	refuse := func(code int32) {
		s.count("ladder.refused")
		s.instCreateResult(p, code, ladderInstTid)
	}
	if s.growth == nil || s.ctrl == nil {
		refuse(errInstNoTemplate)
		return
	}
	if s.instOfKey(s.world.snap(p).WorldTid) != nil {
		refuse(errInstNotUnique)
		return
	}
	if defender == p.RoleID {
		refuse(errLadderSelf)
		return
	}
	if code := s.ladderCall(p, "pvp ladder: may challenge", (&skillW{}).u8(18)); code != 0 {
		refuse(code)
		return
	}
	at := s.world.snap(p)
	req := &uproto.InstanceCreateRequest{PlatformType: -1, WorldType: ladderWorldType, TID: ladderInstTid, Roleid: p.RoleID,
		TeamID:   s.teamOf(p.RoleID),
		RoleList: []uproto.InstanceRoleInfo{{Roleid: p.RoleID, Level: at.Level, Prof: at.Prof}},
		Param:    (&skillW{}).i64(defender).i32(rank).b}
	if err := s.ctrl.send(uproto.TypeInstanceCreateRequest, req); err != nil {
		refuse(-1)
		return
	}
	s.count("ladder.challenge")
}

// ladderCall runs a call of growthhost (growthhost.cpp runCall) and gives its
// result back; 3 when it could not run.
func (s *Server) ladderCall(p *Player, what string, w *skillW) int32 {
	r := s.growOf(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	a := s.growRunLocked(p, r, what, growProps, growStep{kind: 1, data: w.b})
	if a == nil {
		return 3
	}
	s.growSend(p, a.packets)
	s.growAfter(p, r, a)
	if len(a.results) == 0 {
		return 3
	}
	return a.results[0]
}

// onInstanceCreateRPC is the rpc InstanceCreate of ctrl.
func (s *Server) onInstanceCreateRPC(payload []byte) {
	if len(payload) < 4 {
		return
	}
	xid := binary.BigEndian.Uint32(payload) &^ gnet.RPCRequestBit
	var m uproto.InstanceCreateReq
	res := uproto.InstanceCreateRes{Retcode: -1}
	err := m.Decode(gnet.NewReader(payload[4:]))
	if err == nil && m.From == 1 && m.PlatformType == platformTeam {
		if id := s.platformCreate(&m); id != 0 { // platform.go
			res.Retcode, res.InstanceID = 0, id
		}
	} else if err == nil && m.From == 1 && m.PlatformType == platformBattle {
		if id := s.battleCreate(&m); id != 0 { // battle.go
			res.Retcode, res.InstanceID = 0, id
		}
	} else if err == nil && m.From == 1 && m.PlatformType == platformArena {
		if id := s.arenaCreate(&m); id != 0 { // arena.go
			res.Retcode, res.InstanceID = 0, id
		}
	} else if err == nil && m.From == 1 && m.PlatformType == platformChaos {
		if id := s.chaosCreate(&m); id != 0 { // chaos.go
			res.Retcode, res.InstanceID = 0, id
		}
	} else if err == nil && m.From == 1 && m.PlatformType == platformBirth {
		if id := s.birthCreate(&m); id != 0 { // birth.go
			res.Retcode, res.InstanceID = 0, id
		}
	} else if err == nil && m.From == 1 && m.PlatformType == platformBlood {
		if id := s.bloodCreate(&m); id != 0 { // blood.go
			res.Retcode, res.InstanceID = 0, id
		}
	} else if err == nil && m.From == campCreator && m.PlatformType == platformCamp {
		if id := s.campCreate(&m); id != 0 { // camp.go
			res.Retcode, res.InstanceID = 0, id
		}
	} else if err == nil && m.From == homeCreator && m.TID == homeTempl {
		if id, err := s.homeCreate(&m); err != nil { // home_world.go
			log.Printf("gogs: home of role %d: %v", m.CreatorID, err)
		} else {
			res.Retcode, res.InstanceID = 0, id
		}
	} else if err == nil && m.TID == ladderInstTid {
		if id, err := s.ladderCreate(&m); err != nil {
			log.Printf("gogs: pvp ladder: role %d: %v", m.CreatorID, err)
		} else {
			res.Retcode, res.InstanceID = 0, id
		}
	} else if err == nil && m.From == 0 {
		if id := s.rpcCreateInstance(&m); id != 0 {
			res.Retcode, res.InstanceID = 0, id
		}
	}
	w := gnet.NewWriter(16)
	res.Encode(w)
	_ = s.ctrl.sendFrame(uproto.TypeInstanceCreate, gnet.RPCPayload(xid, w.Bytes()))
}

// ladderCreate is PLWorldManager::CreateLadderSceneStep1 and Step2.
func (s *Server) ladderCreate(m *uproto.InstanceCreateReq) (uint32, error) {
	r := gnet.NewReader(m.Param)
	f := &ladderFight{attacker: m.CreatorID, defender: r.I64(), rank: r.I32(), highRank: r.I32(),
		timeout: ladderPrepareSecs, result: -1}
	name := r.Octets()
	if r.Err() != nil {
		return 0, r.Err()
	}
	t := s.instTemplOf(ladderInstTid)
	if t == nil {
		return 0, errNoLadder
	}
	var sh *shadowOf
	tid := uint32(uint64(f.defender) & 0xffffffff)
	if !ladderRobot(f.defender) {
		var err error
		if sh, err = s.ladderShadow(f.defender); err != nil {
			return 0, err
		}
		sh.name = name
		if len(sh.name) > 255 {
			sh.name = sh.name[:254]
		}
		i := int(sh.prof) - 1
		if i < 0 || i >= len(ladderShadows) {
			i = 1
		}
		tid = ladderShadows[i]
	}
	st := s.instSt()
	st.mu.Lock()
	key := st.freeKey()
	if key == 0 {
		st.mu.Unlock()
		return 0, errNoLadder
	}
	st.serial++
	inst := &instWorld{id: instIDBase + st.serial, key: key, t: t, status: instStatusOpen, opened: time.Now(),
		entered: map[int64]bool{}, pending: map[int64]place{}, players: map[int64]*instPlayer{},
		dying: map[int64]int{}, damage: map[int64]int64{}, stop: make(chan struct{}),
		orig: map[int64]bool{f.attacker: true}, left: map[int64]bool{}, last: map[int64]place{}, ladder: f}
	if p := s.world.Get(f.attacker); p != nil {
		v := s.world.snap(p)
		inst.pending[f.attacker] = place{v.WorldTid, v.X, v.Y, v.Z, v.Dir}
	}
	st.byID[inst.id], st.byKey[key] = inst, inst
	st.mu.Unlock()

	n := s.npcs
	n.mu.Lock()
	one := mobRatio{1, 1, 1, 1}
	n.insts[key] = &npcInstWorld{mapTid: t.mapTid, bornTid: ladderEntryAtk, rebornTid: -1, ladder: true, ratio: one,
		difficulty: 1, members: 1}
	w := n.world(key)
	o := n.ladderFighter(w, tid, sh)
	if o != nil {
		f.npc = o.ID
	}
	ok := o != nil && w.inst.hasEntry
	n.mu.Unlock()
	if !ok {
		log.Printf("gogs: pvp ladder: map %d: entry %v, monster %d %v", t.mapTid, w.inst.hasEntry, tid, o != nil)
		s.instClose(inst)
		return 0, errNoLadder
	}
	go s.instRun(inst)
	s.count("ladder.created")
	log.Printf("gogs: pvp ladder: role %d against %d at rank %d (instance %d, key %d, monster %d)", f.attacker, f.defender, f.rank, inst.id, key, tid)
	return inst.id, nil
}

type ladderError string

func (e ladderError) Error() string { return string(e) }

const errNoLadder = ladderError("the arena cannot be made")

// freeKey is a world key for a new copy (0: none left). Caller holds st.mu.
func (st *instState) freeKey() int32 {
	for i := int32(0); i < instKeySlots; i++ {
		k := instKeyBase + (st.slot+i)%instKeySlots
		if st.byKey[k] == nil {
			st.slot = (st.slot + i + 1) % instKeySlots
			return k
		}
	}
	return 0
}

// ladderFighter puts the opponent on its place. Caller holds n.mu.
func (n *npcSystem) ladderFighter(w *npcWorld, tid uint32, sh *shadowOf) *NPC {
	if !w.inst.hasFoe {
		return nil
	}
	return n.fighterAt(w, tid, sh, w.inst.foe, w.inst.foeDir, nil)
}

// fighterAt puts a monster into an arena: tid as it is, the copy of a player
// (sh), with other values (power, blood.go). nil: no such monster. Caller holds n.mu.
func (n *npcSystem) fighterAt(w *npcWorld, tid uint32, sh *shadowOf, at [3]float32, dir uint8, power *fightStats) *NPC {
	t := n.tmpl(tid, false)
	if !t.ok {
		return nil
	}
	w.index = w.index%(summonIndexBase-1) + 1
	o := &NPC{ID: npcID(w.tid, w.index), TID: tid, World: w.tid, X: at[0], Y: at[1], Z: at[2], Dir: dir,
		Seed: uint16(n.rnd.Intn(1 << 16)), Level: t.level, Faction: t.faction, MaxHP: t.hp, Strong: 1, born: n.now(), shadow: sh, power: power}
	n.initMover(o, t, false, 0)
	o.cb = n.spawnInfo(nil, gamedata.NPCGen{TID: tid}, t, w.index)
	if o.cb.raw == nil {
		return nil
	}
	if sh != nil {
		o.MaxHP, o.Level = int32(le32(sh.props, 404)), sh.props[0]
	}
	if power != nil {
		o.MaxHP = power.hp
	}
	o.cb.hp = o.MaxHP
	n.place(w, o)
	return o
}

// ladderShadow asks the database for the defender and growthhost for his
// properties (PlayerImpl::LoadFromPvpLadderData).
func (s *Server) ladderShadow(role int64) (*shadowOf, error) {
	if s.db == nil {
		return nil, errNoLadder
	}
	b, err := s.db.call(uproto.TypeGetInfoForPVPLadder, &uproto.GetInfoForPVPLadderReq{Roleid: role, LineId: s.cfg.LineID}, s.cfg.RPCTimeout)
	if err != nil {
		return nil, err
	}
	var res uproto.GetInfoForPVPLadderRes
	if err := res.Decode(gnet.NewReader(b)); err != nil {
		return nil, err
	}
	return s.shadowFrom(&res.Value)
}

func (s *Server) shadowFrom(i *uproto.InfoForPVPLadder) (*shadowOf, error) {
	if i.Level == 0 || i.Prof == 0 {
		return nil, ladderError("the defender has no role record")
	}
	v := &roleData{Id: i.Roleid, Gender: i.Gender, Rolename: i.RoleName}
	d := &v.Detail
	d.Id, d.Level, d.Prof, d.Branch, d.SkinId, d.WorldTid, d.Hp, d.CampIndex = i.Roleid, i.Level, i.Prof, i.Branch, i.SkinId, 1, 1, 255
	d.SkillData, d.BranchSketchData, d.MountData, d.WingData = i.Skills, i.BranchSketchData, i.MountData, i.WingData
	d.ServantData, d.MountEquip, d.HorcruxData = i.ServantData, i.MountEquip, i.HorcruxData
	v.Bag.Equipment = i.Equipment
	a, err := s.growth.call(&growReq{role: v, world: 1, flags: growProps, what: "pvp ladder: the defender",
		steps: []growStep{{kind: 1, data: []byte{15}}}})
	if err != nil {
		return nil, err
	}
	if len(a.props) != growPropSize {
		return nil, ladderError("no properties of the defender")
	}
	sh := &shadowOf{role: i.Roleid, prof: i.Prof, gender: i.Gender, skin: i.SkinId, weapon: -1, props: a.props, skills: a.after.Detail.SkillData}
	for _, it := range i.Equipment {
		if it.Pos == 0 {
			sh.weapon = it.Id
		}
	}
	for _, x := range a.packets {
		if x.to != growPortrait {
			continue
		}
		r := &skillR{b: x.data}
		for range 5 {
			b := shadowButton{level: int32(r.u8())}
			for range int(r.u8()) {
				b.skills = append(b.skills, int32(r.u16()))
			}
			sh.buttons = append(sh.buttons, b)
		}
		sh.luck, sh.luckLevel = int32(r.u16()), int32(r.u8())
		if r.bad {
			return nil, ladderError("bad skills of the defender")
		}
	}
	return sh, nil
}

// skillList: all skills the script may use.
func (sh *shadowOf) skillList() (l []int32) {
	for _, b := range sh.buttons {
		l = append(l, b.skills...)
	}
	if sh.luck > 0 {
		l = append(l, sh.luck)
	}
	slices.Sort(l)
	return slices.Compact(l)
}

// ---- the fight ----

func (s *Server) ladderOf(role int64) (*instWorld, *ladderFight) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.in[role]; inst != nil && inst.ladder != nil {
		return inst, inst.ladder
	}
	return nil, nil
}

func (s *Server) handleLadderCmd(p *Player, name string, data []byte) bool {
	switch name {
	case "query_pvpladder_data": // SendClientChallengeData, and the ladder from ctrl
		if s.growth == nil {
			s.count("growth.off")
			return true
		}
		s.ladderCall(p, "pvp ladder: data", (&skillW{}).u8(19))
		s.ladderCommand(ladderCmdData, (&skillW{}).i64(p.RoleID))
	case "enter_pvpladder_combat":
		if inst, f := s.ladderOf(p.RoleID); f != nil {
			s.ladderStatus(inst, ladderPrepare, ladderOpen, -1)
		}
	case "pvpladder_leave":
		st := s.instSt()
		st.mu.Lock()
		inst := st.in[p.RoleID]
		ok := inst != nil && inst.ladder != nil && inst.ladder.status >= ladderFinish // CanNormalLeave
		if ok {
			if pl := inst.players[p.RoleID]; pl != nil {
				pl.leaving = 1
			}
		}
		st.mu.Unlock()
		if ok {
			s.ladderLeave(p, inst)
		}
	case "query_portrait_info":
		if len(data) >= 10 {
			s.portraitInfo(p, int64(binary.LittleEndian.Uint64(data[2:])))
		}
	default:
		return false
	}
	return true
}

func (s *Server) ladderCommand(cmd int32, w *skillW) {
	if s.ctrl != nil {
		_ = s.ctrl.send(uproto.TypePVPLadderCommand, &uproto.PVPLadderCommand{Command: cmd, Data: w.b})
	}
}

// portraitInfo is NPCDispatcher::query_portrait_info.
func (s *Server) portraitInfo(p *Player, id int64) {
	o := s.npcs.get(p.RoleID, id)
	if o == nil || o.shadow == nil {
		return
	}
	sh := o.shadow
	s.sendCmd(p, "player_portrait_info", map[string]any{"npcid": o.ID, "roleid": sh.role, "scale": float32(1),
		"prof": sh.prof, "gender": sh.gender, "skin_id": sh.skin, "weapon_tid": sh.weapon})
}

// skillBuff: skillhost op 0x22 {i64 id, u16 skill, u8 what} adds (0) or takes
// off (1) a skill buff, or takes off a buff by its id (2), of a player or an NPC.
func (s *Server) skillBuff(id int64, skill uint16, what uint8) {
	if s.combat != nil {
		s.combat.link.send(0x22, (&skillW{}).i64(id).u16(skill).u8(what))
	}
}

// ladderEnter: PLPlayerImpl::PlayerEnterWorld, after ADD_PLAYER.
func (s *Server) ladderEnter(p *Player) {
	inst, f := s.ladderOf(p.RoleID)
	if f == nil {
		return
	}
	st := s.instSt()
	st.mu.Lock()
	pl := inst.players[p.RoleID]
	pay := pl != nil && !pl.told
	if pay {
		pl.told = true
	}
	seal := f.status == ladderPrepare
	st.mu.Unlock()
	if seal {
		s.skillBuff(p.RoleID, ladderSealBuff, 0)
	}
	s.skillBuff(p.RoleID, ladderBuffAtk, 0)
	if pay { // DoChallengeCost
		go s.growCall(p, "pvp ladder: a try", growStep{kind: 1, data: []byte{17}})
	}
}

// ladderNPC: the opponent is known to skillhost.
func (n *npcSystem) ladderNPC(o *NPC) {
	id, key := o.ID, o.World
	n.act(func(s *Server) {
		if _, f := s.ladderByKey(key); f != nil {
			s.instSt().mu.Lock()
			seal := f.status == ladderPrepare
			s.instSt().mu.Unlock()
			if seal {
				s.skillBuff(id, ladderSealBuff, 0)
			}
		}
		s.skillBuff(id, ladderBuffDef, 0)
	})
}

func (s *Server) ladderByKey(key int32) (*instWorld, *ladderFight) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.byKey[key]; inst != nil && inst.ladder != nil {
		return inst, inst.ladder
	}
	return nil, nil
}

// ladderStatus is PLWorldImpl::ChangeStatus from status was to to. result: 0
// the attacker won, 1 lost, -1 as it is.
func (s *Server) ladderStatus(inst *instWorld, was, to, result int) {
	f := inst.ladder
	st := s.instSt()
	st.mu.Lock()
	if f.status != was || to <= was || inst.status >= instStatusClosing {
		st.mu.Unlock()
		return
	}
	f.status = to
	if result >= 0 {
		f.result = result
	}
	switch to {
	case ladderOpen:
		f.timeout = ladderOpenSecs
	case ladderFinish:
		if f.result < 0 {
			f.result = 1
		}
		inst.status, inst.result = instStatusFinish, instResultFail
		if f.result == 0 {
			inst.result = instResultWin
		}
		if f.timeout = ladderFinishSecs; f.result == 0 && f.rank < f.highRank {
			f.timeout = ladderRecordSecs
		}
	}
	npc := f.npc
	st.mu.Unlock()
	switch to {
	case ladderOpen:
		s.skillBuff(npc, ladderSealBuff, 1)
		if p := s.world.Get(f.attacker); p != nil {
			s.skillBuff(p.RoleID, ladderSealBuff, 1)
			s.skillBuff(p.RoleID, ladderOpenBuff, 2)
			s.sendCmd(p, "pvpladder_combat_open", map[string]any{"open_duration": ladderOpenSecs})
		}
	case ladderFinish: // MSG 0x2d: the opponent goes away
		n := s.npcs
		n.mu.Lock()
		if w, o := n.find(npc); o != nil && !o.cb.dead {
			n.removeLocked(w, o)
		}
		n.mu.Unlock()
		s.npcFlush()
	}
}

// ladderTick is PLWorldImpl::RunTick and PLPlayerImpl::OnHeartbeat, once a second.
func (s *Server) ladderTick(inst *instWorld) {
	f := inst.ladder
	st := s.instSt()
	st.mu.Lock()
	status := f.status
	f.timeout--
	over := f.timeout <= 0
	if status == ladderFinish {
		f.finished++
	}
	reward := status == ladderFinish && f.finished >= 2
	here := inst.players[f.attacker]
	leave := false
	if status == ladderClosing && here != nil {
		if here.leaving++; here.leaving == 1 || here.leaving%instLeaveRetry == 0 {
			leave = true
		}
	}
	if len(inst.players) == 0 && len(inst.entered) == 0 { // the line switch failed
		if inst.noEntry++; inst.noEntry >= instNoEntrySecs {
			status, over = ladderClosing, true
		}
	}
	st.mu.Unlock()
	p := s.world.Get(f.attacker)
	if reward && p != nil {
		s.ladderDone(p, inst)
	}
	if leave && p != nil {
		s.ladderLeave(p, inst)
	}
	if !over {
		return
	}
	switch status {
	case ladderPrepare:
		s.ladderStatus(inst, ladderPrepare, ladderOpen, -1)
	case ladderOpen:
		s.ladderStatus(inst, ladderOpen, ladderFinish, -1)
	case ladderFinish:
		st.mu.Lock()
		f.status, f.timeout = ladderClosing, ladderCloseSecs
		st.mu.Unlock()
	case ladderClosing:
		st.mu.Lock()
		stay := len(inst.players) > 0 && f.timeout > -30
		st.mu.Unlock()
		if !stay {
			s.instClose(inst)
		}
	}
}

// ladderDone is PLPlayerImpl::OnFinish: the reward and the result for ctrl.
func (s *Server) ladderDone(p *Player, inst *instWorld) {
	f := inst.ladder
	st := s.instSt()
	st.mu.Lock()
	if f.done || p.RoleID != f.attacker {
		st.mu.Unlock()
		return
	}
	f.done = true
	if f.result < 0 {
		f.result = 1
	}
	result, left := f.result, max(f.timeout, 0)
	st.mu.Unlock()
	s.ladderCall(p, "pvp ladder: the reward", (&skillW{}).u8(16).i32(f.rank).u8(uint8(b2i(result == 0))).i32(int32(left)).i32(f.highRank))
	s.ladderCommand(ladderCmdResult, (&skillW{}).i64(f.attacker).i64(f.defender).i32(int32(result)).i32(1))
	s.count("ladder.finished")
	log.Printf("gogs: pvp ladder: role %d against %d at rank %d: result %d", f.attacker, f.defender, f.rank, result)
}

// ladderLeave is PLPlayerImpl::Out.
func (s *Server) ladderLeave(p *Player, inst *instWorld) {
	s.ladderDone(p, inst)
	s.instKickout(p, inst, 0)
}

// ladderOut: the player goes away from the line or out of the arena
// (OnPlayerDisconnect, OnPlayerLeave, PlayerLeaveWorld): who leaves a fight
// has lost it.
func (s *Server) ladderOut(p *Player) {
	inst, f := s.ladderOf(p.RoleID)
	if f == nil {
		return
	}
	s.ladderStatus(inst, ladderPrepare, ladderFinish, 1)
	s.ladderStatus(inst, ladderOpen, ladderFinish, 1)
	s.ladderDone(p, inst)
}

// ladderDied: one of the two is dead (PLWorldImpl::OnPlayerDeath, OnNPCDeath).
func (s *Server) ladderDied(key int32, player bool) {
	if inst, f := s.ladderByKey(key); f != nil {
		s.ladderStatus(inst, ladderOpen, ladderFinish, b2i(player))
	}
}
