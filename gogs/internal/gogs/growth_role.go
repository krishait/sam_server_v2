package gogs

import (
	"bytes"
	"encoding/binary"
	"log"
	"math"
	"reflect"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// growth_role.go: progression systems of a role on this line, run by the
// player code of gs in growthhost (growth.go).
//
// A client command goes to growthhost with the role as gogs has it now. What
// comes back is taken over so:
//   - parts of RoleDetail only the progression systems write (mounts, wings,
//     servants, runes, ranks, fight value, vitality ...): the new ones;
//   - what gogs keeps by itself (bags, money, crystals, reputation, long
//     cooldowns, skills, exp): only the change the command made;
//   - the packets go to the client as they are, the log lines to logd, the
//     quest events and the new properties to skillhost.
//
// The bag is locked for the time of the command (a few ms).

// growRole is what growthhost changed on one role.
type growRole struct {
	mu     sync.Mutex // one command at a time
	detail *uproto.RoleDetail
	mod    map[int]bool // fields of detail that go to the DB
	extra  []growProp   // properties from the progression systems, as skillhost has them
	entry  []growPacket // packets of entering the world, sent with get_all_data
	queue  []growStep   // calls that wait for entering the world
	in     bool         // entered
	facts  []*growFact  // what the quests asked for
	beatAt time.Time    // the last heartbeat
	timer  *time.Timer
	equip  bool // changed, and skillhost does not know yet
	skills bool
	blood  bool
	exp    int64      // gained since the last run, for today's exp in CompensateExpData (grown.mu)
	spent  int32      // crystals spent in gogs the activities do not know of (grown.mu)
	arena  string     // ArenaData as ctrl knows it (arena.go)
	stats  fightStats // with everything but the buffs, for blood.go (grown.mu)
	topGen int64      // the top lists its chat skins were looked at with (top_title.go)
}

// growFact is a value of a TaskInterface function the quests in skillhost use.
type growFact struct {
	name string
	a, b int64
	v    int32
	sent bool
}

type growProp struct {
	off uint16 // in active_prop
	v   uint32 // int32 or float32 bits
}

type growTable struct {
	mu sync.Mutex
	m  map[int64]*growRole

	tower map[int64]time.Time // tower.go: until when the exp of the floors was given
}

// growOwn are the parts of RoleDetail gogs keeps by itself.
var growOwn = map[string]bool{
	"Const0": true, "Id": true, "UpdateTime": true, "TodayOnlineTime": true, "Prof": true, "Level": true,
	"Exp": true, "StoreExp": true, "AchievementPoint": true, "Hp": true, "Mp": true, "Xp": true,
	"WorldTid": true, "Posx": true, "Posy": true, "Posz": true, "Dir": true, "TimeUsed": true, "LevelupTimeUsed": true,
	"BuffData": true, "LongCooldownData": true, "CooldownData": true, "SkillData": true, "ReputationData": true,
	"MidasData": true, "RandomStoreData": true, "InstanceLimitData": true, "InstanceData": true,
	"ApocalypseMazeData": true, "TxnMoney": true, "TxnBindCash": true, "LastLoginInfo": true,
}

var growFields = func() []int { // RoleDetail fields taken over whole
	var l []int
	t := reflect.TypeOf(uproto.RoleDetail{})
	for i := 0; i < t.NumField(); i++ {
		if !growOwn[t.Field(i).Name] {
			l = append(l, i)
		}
	}
	return l
}()

func (s *Server) growOf(p *Player) *growRole {
	t := &s.grown
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[int64]*growRole{}
	}
	r := t.m[p.RoleID]
	if r == nil {
		r = &growRole{mod: map[int]bool{}}
		if !p.left() {
			t.m[p.RoleID] = r
		}
	}
	return r
}

func (s *Server) growLeave(roleID int64) {
	s.servantSkills.Delete(roleID)
	s.grown.mu.Lock()
	r := s.grown.m[roleID]
	delete(s.grown.m, roleID)
	s.grown.mu.Unlock()
	if r != nil && r.timer != nil {
		r.timer.Stop()
	}
}

var emptyDetail uproto.RoleDetail

// detailOf is the role's RoleDetail with what the progression systems changed
// here. Read only. Parts gogs keeps by itself (growOwn) are as they came.
func (s *Server) detailOf(p *Player) *uproto.RoleDetail {
	s.grown.mu.Lock()
	defer s.grown.mu.Unlock()
	if r := s.grown.m[p.RoleID]; r != nil && r.detail != nil {
		return r.detail
	}
	if p.info != nil {
		return &p.info.Detail
	}
	return &emptyDetail
}

// growSave puts the changed parts into the PutRole value.
func (s *Server) growSave(p *Player, v *roleData) {
	s.grown.mu.Lock()
	defer s.grown.mu.Unlock()
	r := s.grown.m[p.RoleID]
	if r == nil || r.detail == nil {
		return
	}
	src, dst := reflect.ValueOf(r.detail).Elem(), reflect.ValueOf(&v.Detail).Elem()
	for i := range r.mod {
		dst.Field(i).Set(src.Field(i))
	}
}

// growTake keeps the parts of got that differ from sent. What is empty both
// before and after the command is no part gs saves here: it stays.
func (s *Server) growTake(p *Player, r *growRole, sent, before, got *uproto.RoleDetail) bool {
	old := s.detailOf(p)
	d := *old
	src, was, dst := reflect.ValueOf(got).Elem(), reflect.ValueOf(sent).Elem(), reflect.ValueOf(&d).Elem()
	bef := reflect.ValueOf(before).Elem()
	empty := func(v reflect.Value) bool { return v.IsZero() || v.Kind() == reflect.Slice && v.Len() == 0 }
	s.grown.mu.Lock()
	defer s.grown.mu.Unlock()
	changed := false
	for _, i := range growFields {
		if empty(src.Field(i)) && empty(bef.Field(i)) {
			continue
		}
		if !reflect.DeepEqual(src.Field(i).Interface(), was.Field(i).Interface()) {
			dst.Field(i).Set(src.Field(i))
			r.mod[i] = true
			changed = true
		}
	}
	if changed || r.detail == nil {
		r.detail = &d
	}
	return changed
}

// growEdit changes a part of the role the progression systems keep (a field of
// growFields) from outside of growthhost.
func (s *Server) growEdit(p *Player, field string, fn func(*uproto.RoleDetail)) {
	r := s.growOf(p)
	r.mu.Lock() // not while growthhost works on it
	defer r.mu.Unlock()
	d := *s.detailOf(p)
	fn(&d)
	i, _ := reflect.TypeOf(d).FieldByName(field)
	s.grown.mu.Lock()
	r.detail = &d
	r.mod[i.Index[0]] = true
	s.grown.mu.Unlock()
}

// growRun runs steps on the role and takes the result over. nil: growthhost
// is off or did not answer (the client gets an error message).
func (s *Server) growRun(p *Player, what string, flags uint32, steps ...growStep) *growAns {
	if s.growth == nil || p.info == nil {
		return nil
	}
	r := s.growOf(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	return s.growRunLocked(p, r, what, flags, steps...)
}

func (s *Server) growRunLocked(p *Player, r *growRole, what string, flags uint32, steps ...growStep) *growAns {
	if p.left() {
		return nil
	}
	own := len(steps)
	for _, f := range r.facts {
		steps = append(steps, growCallStep(f.name, f.a, f.b, 0))
	}
	quiet := flags&growEntry != 0 && flags&growFirst == 0 // growSoon drops most packets
	a, sent := s.growAsk(p, r, what, flags|growAwards, quiet, steps)
	if a == nil {
		return nil
	}
	for i, f := range r.facts {
		if own+i < len(a.results) {
			s.growFactSet(p, f, a.results[own+i])
		}
	}
	pk := pkOf(s.detailOf(p))
	s.growTake(p, r, &sent.Detail, &a.before.Detail, &a.after.Detail)
	if pkOf(s.detailOf(p)) != pk {
		s.pkSend(p, false) // pvp.go
	}
	s.arenaSync(p, r) // arena.go
	s.growOwnParts(p, sent, a)
	for _, l := range a.logs {
		s.growLogLine(l)
	}
	s.taskFight(p, s.detailOf(p).FightValue)
	s.growTasks(p, a.tasks)
	r.equip, r.skills, r.blood = r.equip || a.equip, r.skills || a.skills, r.blood || a.blood
	if flags&growProps == 0 && (r.equip || r.skills || r.blood) {
		s.growSoon(p) // this caller has no growAfter
	}
	return a
}

// growAsk makes the request with the bag locked and applies the change of the
// bag, money and crystals.
func (s *Server) growAsk(p *Player, r *growRole, what string, flags uint32, quiet bool, steps []growStep) (*growAns, *roleData) {
	v := s.roleValue(p, true)
	v.Detail.BuffData = nil // they are in skillhost
	t := s.taskRole(p)      // many things are unlocked by finished quests
	s.taskSt().mu.Lock()
	v.Task = uproto.RoleTask{TaskData: append([]byte(nil), t.data...)}
	s.taskSt().mu.Unlock()
	s.growExpToday(p, &v.Detail)
	pos := s.world.snap(p)
	if s.combat != nil {
		if a, ok := s.combat.actor(p.RoleID); ok && a.dead {
			flags |= growDead
		} else if s.fighting(p) {
			flags |= growCombat
		}
	}
	if v.Detail.Hp <= 0 {
		v.Detail.Hp = 1
	}
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cashHeld {
		s.errMsg(p, 3)
		return nil, nil
	}
	b.store(&v.Bag)
	v.CashTotal, v.CashAdd = b.cashTotal, b.cashAdd
	v.CashUsed, v.CashSerial = b.cashTotal-b.cash, p.info.CashSerial+b.cashOps
	tops, gen := s.growTop(p, &v.Detail, r, quiet)
	t0 := time.Now()
	a, err := s.growth.call(&growReq{role: &v, world: s.mapTid(pos.WorldTid), x: pos.X, y: pos.Y, z: pos.Z,
		flags: flags, tops: tops, mapOwners: encodeMapOwners(s.allMapOwners()), name: p.Name, steps: steps, what: what})
	if err != nil {
		log.Printf("gogs: role %d: %s: %v", p.RoleID, what, err)
		s.count("growth.failed")
		if len(steps) > 0 && steps[0].kind == 0 {
			s.errMsg(p, 3)
		}
		return nil, nil
	}
	if d := time.Since(t0); d > 200*time.Millisecond {
		log.Printf("gogs: role %d: %s took %d ms in growthhost", p.RoleID, what, d.Milliseconds())
	}
	s.count("growth.runs")
	if !quiet && len(steps) > 0 && steps[0].beat() {
		r.topGen = gen
	}
	s.growBag(p, b, a)
	if x, y := &a.before.Detail, &a.after.Detail; x.EffectLevel != y.EffectLevel || x.MaxEffectLevel != y.MaxEffectLevel {
		b.effect, b.maxEff = y.EffectLevel, y.MaxEffectLevel
	}
	return a, &v
}

// growBag takes over the change of the bags, the money and the crystals (b
// locked). The client has the packets of gs for it.
func (s *Server) growBag(p *Player, b *playerBag, a *growAns) {
	x, y := &a.before.Bag, &a.after.Bag
	if d := y.Money - x.Money; d != 0 {
		b.money = max(0, min(b.money+d, moneyCapacity))
		b.dirty = true
	}
	if d := y.BindCash - x.BindCash; d != 0 {
		b.bindCash = max(0, b.bindCash+d)
		b.dirty = true
	}
	if d := a.after.CashUsed - a.before.CashUsed; d != 0 {
		b.cash -= d
		b.cashUsed += d
		b.dirty = true
	}
	b.cashOps += a.after.CashSerial - a.before.CashSerial
	sizes := [4][2]uint16{{x.NormalCapacity, y.NormalCapacity}, {x.EquipCapacity, y.EquipCapacity}, {x.ServantCapacity, y.ServantCapacity}}
	was := [4][]uproto.RoleItem{x.NormalBackpack, x.EquipBackpack, x.ServantBackpack, x.Equipment}
	now := [4][]uproto.RoleItem{y.NormalBackpack, y.EquipBackpack, y.ServantBackpack, y.Equipment}
	for loc := range was {
		v := b.inv[loc]
		if n := int(sizes[loc][1]); n > int(sizes[loc][0]) && n > v.size() {
			v.slots = append(v.slots, make([]*invItem, n-v.size())...)
			b.dirty = true
		}
		old := map[int32]*uproto.RoleItem{}
		for i := range was[loc] {
			old[was[loc][i].Pos] = &was[loc][i]
		}
		set := func(pos int32, it *invItem) {
			if pos < 0 || int(pos) >= v.size() {
				if it != nil {
					log.Printf("gogs: role %d: item %d of growthhost outside bag %d (slot %d)", p.RoleID, it.tid, loc, pos)
				}
				return
			}
			v.slots[pos] = it
			b.dirty = true
			if loc == invEquipment {
				a.equip = true
			}
		}
		for i := range now[loc] {
			ri := &now[loc][i]
			o := old[ri.Pos]
			delete(old, ri.Pos)
			if o == nil || !reflect.DeepEqual(o, ri) {
				set(ri.Pos, s.makeItem(ri))
			} else if it := v.item(int(ri.Pos)); it != nil && it.proc&procNeedInit != 0 && ri.Proctype&procNeedInit == 0 {
				set(ri.Pos, s.makeItem(ri)) // gs made its random properties when it loaded the item
				s.sendItemInfo(p, b, loc, int(ri.Pos))
			}
		}
		for pos := range old {
			set(pos, nil)
		}
	}
}

// growOwnParts takes over the change of what gogs keeps by itself outside of
// the bags.
func (s *Server) growOwnParts(p *Player, sent *roleData, a *growAns) {
	a.skills = s.leagueTake(p, &a.before, &a.after) || a.skills // league.go
	a.skills = s.profTake(p, &a.before, &a.after) || a.skills   // prof.go
	x, y := &a.before.Detail, &a.after.Detail
	for _, k := range a.packets {
		if k.to == growServantSkills && len(k.data) >= 2 {
			prev, _ := s.servantSkills.Load(p.RoleID)
			if old, _ := prev.([]byte); !bytes.Equal(old, k.data) {
				s.servantSkills.Store(p.RoleID, append([]byte(nil), k.data...))
				s.sendServantSkills(p)
			}
			continue
		}
		// ReceiveExp: skillhost gives it, with the level up and the packets
		if len(k.data) >= 12 && binary.LittleEndian.Uint16(k.data) == s2cReceiveExp && s.combat != nil && s.combat.link.up() {
			if n := int32(le32(k.data, 2)); n > 0 && k.data[6] == 0 {
				if k.data[7] != expReasonAway {
					s.growExpGain(p, -int64(n)) // counted there already; it comes back as onExp
				}
				s.combat.link.send(0x1B, (&skillW{}).i64(p.RoleID).i64(int64(n)).u8(k.data[7]).i32(int32(le32(k.data, 8))).u8(1)) // the bonus of the server level is in it
			}
		}
	}
	if !reflect.DeepEqual(x.ReputationData, y.ReputationData) || x.AchievementPoint != y.AchievementPoint {
		t := s.taskRole(p)
		st := s.taskSt()
		st.mu.Lock()
		t.repu = append([]byte(nil), y.ReputationData...)
		t.achieve += y.AchievementPoint - x.AchievementPoint
		t.rewardMod = true
		st.mu.Unlock()
	}
	if x.CampIndex != y.CampIndex {
		s.campTask(p, y.CampIndex) // camp.go
	}
	if !reflect.DeepEqual(x.LongCooldownData, y.LongCooldownData) {
		s.exchTakeCD(p, x.LongCooldownData, y.LongCooldownData)
	}
	if !reflect.DeepEqual(x.SkillData, y.SkillData) || (len(sent.Detail.SkillData) == 0 && len(y.SkillData) > 0) {
		s.skillSaves.Store(p.RoleID, append([]byte(nil), y.SkillData...))
		a.skills = true
	}
	a.skills = a.skills || x.Branch != y.Branch
	a.blood = !bloodPlusSame(x.BloodPerfusionData, y.BloodPerfusionData)
	if !reflect.DeepEqual(x.MountData, y.MountData) {
		s.mountTake(p, y.MountData)
	}
	if !reflect.DeepEqual(x.InstanceLimitData, y.InstanceLimitData) {
		s.instTake(p, x.InstanceLimitData, y.InstanceLimitData)
		go s.platformRecheck(p)
	}
}

// growLogLine passes a log line of gs on to logd.
func (s *Server) growLogLine(l growLog) {
	prio := l.level
	if prio == 9 { // FormatLog; logd keeps it as 5 (cash.go)
		prio = 5
	}
	s.gameLog(prio, l.text)
}

// growSend sends the packets to the client and those around.
func (s *Server) growSend(p *Player, l []growPacket) {
	for _, x := range l {
		if len(x.data) < 2 {
			continue
		}
		if x.to == growToCtrl { // league.go
			s.growToCtrl(x.data)
			continue
		}
		if x.to == growCtrlProto { // redpacket.go
			s.growToCtrlProto(x.data)
			continue
		}
		if x.to == growServantSkills {
			continue
		}
		if growSkip[binary.LittleEndian.Uint16(x.data)] {
			continue
		}
		if x.to != 1 {
			s.invSend(p, &pktW{b: x.data})
		}
		if x.to != 0 {
			for _, o := range s.world.watchers(p) {
				s.invSend(o, &pktW{b: x.data})
			}
		}
	}
}

// sendServantSkills sends the role's servant skills and parameters to skillhost (op 0x2E).
func (s *Server) sendServantSkills(p *Player) {
	if s.combat == nil || !s.combat.link.up() || p == nil {
		return
	}
	v, ok := s.servantSkills.Load(p.RoleID)
	if !ok {
		return
	}
	if b, _ := v.([]byte); len(b) >= 2 {
		s.combat.link.send(0x2E, (&skillW{}).i64(p.RoleID).raw(b))
	}
}

// growSkip: packets skillhost makes with the buffs and skills it has.
const (
	s2cCooldownData    = 53
	s2cInvDetailData   = 76
	s2cTaskData        = 115
	s2cFightValue      = 129 // self_fight_value
	s2cBroadFightValue = 130
	s2cPlayerSkinData  = 207
)

var growSkip = map[uint16]bool{
	s2cSelfExtProp: true, // self_get_ext_property
	52:             true, // player_extra_skill
	s2cReceiveExp:  true, // growOwnParts
	32:             true, // player_exp
	33:             true, // level_up
}

// growCallStep calls a TaskInterface function of gs (runCall 5).
func growCallStep(name string, a, b, c int64) growStep {
	return growStep{kind: 1, data: (&skillW{}).u8(5).u8(uint8(len(name))).raw([]byte(name)).i64(a).i64(b).i64(c).b}
}

// growFactSet tells the quests the value when it is new.
func (s *Server) growFactSet(p *Player, f *growFact, v int32) {
	if f.sent && f.v == v {
		return
	}
	f.v, f.sent = v, true
	s.taskEvent(p, tevFact, (&skillW{}).u8(uint8(len(f.name))).raw([]byte(f.name)).i64(f.a).i64(f.b).i32(v).b)
}

// taskGrowFact: a quest asks for a value (TACT_FACT). It is worked out now and
// after every later command of the player.
func (s *Server) taskGrowFact(p *Player, name string, a, b int64) {
	if s.growth == nil {
		return
	}
	go func() {
		r := s.growOf(p)
		r.mu.Lock()
		defer r.mu.Unlock()
		asked := false
		for _, f := range r.facts {
			if f.name == name && f.a == a && f.b == b {
				f.sent, asked = false, true
			}
		}
		if !asked && len(r.facts) < 200 {
			r.facts = append(r.facts, &growFact{name: name, a: a, b: b})
		}
		if r.in {
			s.growRunLocked(p, r, "quest facts", 0)
		}
	}()
}

// growCall runs a call that is no client command; before the player entered
// the world it waits for that.
func (s *Server) growCall(p *Player, what string, step growStep) {
	if s.growth == nil || p == nil || p.info == nil {
		return
	}
	r := s.growOf(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.in {
		r.queue = append(r.queue, step)
		return
	}
	if step.data == nil { // heartbeat
		step = r.growBeatStep()
	}
	if a := s.growRunLocked(p, r, what, growProps, step); a != nil {
		s.growSend(p, a.packets)
		s.growAfter(p, r, a)
	}
}

// growExpGain counts exp for growExpToday.
func (s *Server) growExpGain(p *Player, n int64) {
	if s.growth == nil {
		return
	}
	r := s.growOf(p)
	s.grown.mu.Lock()
	r.exp += n
	s.grown.mu.Unlock()
}

// growExpToday adds the exp gained in gogs to CompensateExpData (i8 version,
// i64 exp of today, ...): the exp for the time away depends on it.
func (s *Server) growExpToday(p *Player, d *uproto.RoleDetail) {
	r := s.growOf(p)
	s.grown.mu.Lock()
	defer s.grown.mu.Unlock()
	b := d.CompensateExpData
	if r.exp <= 0 || len(b) < 17 {
		return
	}
	b = append([]byte(nil), b...)
	binary.LittleEndian.PutUint64(b[1:], binary.LittleEndian.Uint64(b[1:])+uint64(r.exp))
	d.CompensateExpData, r.exp = b, 0
	n := p.info.Detail
	if r.detail != nil {
		n = *r.detail
	}
	n.CompensateExpData = b
	r.detail = &n
	r.mod[growCompensate] = true
}

var growCompensate = func() int {
	f, _ := reflect.TypeOf(uproto.RoleDetail{}).FieldByName("CompensateExpData")
	return f.Index[0]
}()

// growSpent tells the activities (awards for spending) what was paid in gogs;
// growthhost knows what its own commands take. Several at once count as one.
func (s *Server) growSpent(p *Player, n int32) {
	if s.growth == nil || n <= 0 || p.info == nil {
		return
	}
	r := s.growOf(p)
	s.grown.mu.Lock()
	first := r.spent == 0
	r.spent += n
	s.grown.mu.Unlock()
	if first {
		time.AfterFunc(200*time.Millisecond, func() { s.growSpentNow(p, r) })
	}
}

func (s *Server) growSpentNow(p *Player, r *growRole) {
	s.grown.mu.Lock()
	n := r.spent
	r.spent = 0
	s.grown.mu.Unlock()
	if n > 0 {
		s.growCall(p, "crystals spent", growStep{kind: 1, data: (&skillW{}).u8(6).i32(n).b})
	}
}

// onPayActivity is PayActivityNotify::Handle: a card or a gift pack was
// bought on the site.
func (s *Server) onPayActivity(m *uproto.PayActivityNotify) {
	if p := s.world.Get(m.Roleid); p != nil {
		log.Printf("gogs: role %d bought activity %d (%d)", p.RoleID, m.ActivityTid, m.ActivityIndex)
		s.growCall(p, "pay activity", growStep{kind: 1, data: (&skillW{}).u8(7).i32(m.ActivityTid).i32(m.ActivityIndex).i32(m.RecordTime).b})
	}
}

// growTasks passes the quest events of a command to the quests in skillhost
// (tevNamed: u8 n, n bytes the libtask function, u32 a, b, c).
func (s *Server) growTasks(p *Player, l []growTask) {
	for _, t := range l {
		if len(t.name) > 255 {
			continue
		}
		s.taskEvent(p, tevNamed, (&skillW{}).u8(uint8(len(t.name))).raw([]byte(t.name)).u32(t.a).u32(t.b).u32(t.c).b)
	}
}

const (
	tevNamed  = 23
	tevFact   = 24
	tevActive = 25

	errWipeoutQuest = 0xb9
)

// taskFight gives the quests the fight value.
func (s *Server) taskFight(p *Player, v uint32) {
	t := s.taskRole(p)
	st := s.taskSt()
	st.mu.Lock()
	t.fight = v
	st.mu.Unlock()
}

// exchTakeCD takes the long cooldowns growthhost changed.
func (s *Server) exchTakeCD(p *Player, before, after []byte) {
	r := s.exchRole(p)
	x, y := parseLongCD(before), parseLongCD(after)
	st := s.exchSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	for k, e := range y {
		if x[k] != e {
			r.cds[k], r.cdMod = e, true
		}
	}
}

// mountTake takes new mount data; the mount ridden now stays as gogs has it.
func (s *Server) mountTake(p *Player, b []byte) {
	m := s.mountOf(p)
	d := parseMountData(b)
	s.mounts.mu.Lock()
	defer s.mounts.mu.Unlock()
	if !d.ok {
		return
	}
	m.data = d
	if lvl, ok := d.level(m.id); ok && m.id != 0 {
		m.level = lvl
	}
}

// ---- properties

// growBase are the parts of a role that give properties beside the equipment,
// the level, the skills and the buffs.
func growBase(d *uproto.RoleDetail) {
	d.MountData, d.WingData, d.ServantData, d.MountEquip = nil, nil, nil, nil
	d.HorcruxData, d.SoulLatticeData, d.MilitaryRankData, d.GeneralGrowthData = nil, nil, nil, nil
	d.BloodData, d.BloodSkills, d.TitleData, d.CurTitle, d.AwakeLuckyData = nil, nil, nil, 0, nil
	d.SkinData, d.ChatSkinData, d.CardData, d.BloodPerfusionData, d.WingId, d.SkinId = nil, nil, nil, nil, 0, 0
	d.VipData, d.ReputationData, d.IncReputationData = nil, nil, nil
}

const (
	growPropFrom, growPropTo = 768, 4800 // _en_point .. _heal_addon_ratio
	growPropSize             = 4832
	// _en_percent_mount .. _en_military_rank: nothing else writes them
	growPropOnly, growPropOnlyTo = 2760, 4552
)

// growPropKind: 0 not taken over, 1 int, 2 float.
func growPropKind(off int) int {
	switch {
	case off >= 4552 && off < 4576, off >= 4636 && off < 4644: // weapon, attack skill, body
		return 0
	case off >= 4656 && off < 4788, off == 4796, off == 4556: // _break_addon_ratio, _buff_duration_fade_ratio, _heal_addon_ratio
		return 2
	}
	if off < 1920 { // enh_param x3
		o := (off - 768) % 384
		switch o {
		case 220: // mount_speed: mount_speed.go
			return 0
		case 212, 216, 224, 228, 280, 288, 296, 320, 328, 376, 380:
			return 2
		}
		return 1
	}
	if off < 4160 { // scale_enh_param x8
		switch (off - 1920) % 280 {
		case 208:
			return 2
		case 216: // mount_speed
			return 0
		}
	}
	return 1
}

// growExtra is what the progression systems add: with against without.
func growExtra(with, without []byte) []growProp {
	if len(with) != growPropSize || len(without) != growPropSize {
		return nil
	}
	var l []growProp
	for off := growPropFrom; off < growPropTo; off += 4 {
		a, b := le32(with, off), le32(without, off)
		if off >= growPropOnly && off < growPropOnlyTo { // a new role has some of them already (military rank)
			b = 0
		}
		if a == b {
			continue
		}
		switch growPropKind(off) {
		case 1:
			l = append(l, growProp{uint16(off), a - b})
		case 2:
			if d := math.Float32frombits(a) - math.Float32frombits(b); d != 0 {
				l = append(l, growProp{uint16(off), math.Float32bits(d)})
			}
		}
	}
	return l
}

// growProps works out the properties anew. with: active_prop of the role as
// it is. True: they changed.
func (s *Server) growProps(p *Player, r *growRole, with []byte) bool {
	if v := statsOf(with); v.hp > 0 {
		s.grown.mu.Lock()
		r.stats = v
		s.grown.mu.Unlock()
	}
	v := s.roleValue(p, true)
	v.Detail.BuffData = nil
	v.Task = uproto.RoleTask{}
	v.CashAdd, v.CashTotal, v.CashUsed, v.CashSerial = 0, 0, 0, 0
	v.AccountReputation = nil
	growBase(&v.Detail)
	if v.Detail.Hp <= 0 {
		v.Detail.Hp = 1
	}
	b := s.bagOf(p)
	b.mu.Lock()
	b.store(&v.Bag)
	b.mu.Unlock()
	pos := s.world.snap(p)
	a, err := s.growth.call(&growReq{role: &v, world: s.mapTid(pos.WorldTid), x: pos.X, y: pos.Y, z: pos.Z, flags: growProps, what: "properties"})
	if err != nil {
		log.Printf("gogs: role %d: properties: %v", p.RoleID, err)
		return false
	}
	l := growExtra(with, a.props)
	if reflect.DeepEqual(l, r.extra) {
		return false
	}
	s.grown.mu.Lock()
	r.extra = l
	s.grown.mu.Unlock()
	return true
}

// growStats are the values the defenders of the blood arena are made of.
func (s *Server) growStats(p *Player) fightStats {
	r := s.growOf(p)
	s.grown.mu.Lock()
	v := r.stats
	s.grown.mu.Unlock()
	v.fight = int32(s.detailOf(p).FightValue)
	return v
}

func putGrowProps(w *skillW, l []growProp) {
	w.u16(uint16(len(l)))
	for _, x := range l {
		w.u16(x.off).u32(x.v)
	}
}

// growTail is the ADD_PLAYER tail after the branch: the properties of the
// progression systems.
func (s *Server) growTail(p *Player, w *skillW) {
	s.grown.mu.Lock()
	defer s.grown.mu.Unlock()
	var l []growProp
	d := &emptyDetail
	if p.info != nil {
		d = &p.info.Detail
	}
	if r := s.grown.m[p.RoleID]; r != nil {
		l = r.extra
		if r.detail != nil {
			d = r.detail
		}
	}
	putGrowProps(w, l)
	s.leagueTail(p, d, w)                  // league.go
	w.raw(bloodPlus(d.BloodPerfusionData)) // blood_skill.go
	s.stageTail(w)                         // top_title.go
}

// growToSkillhost sends the new state to skillhost: op 0x1F {i64 role, u8
// what (1: equipment as in ADD_PLAYER follows), u16 n, n x {u16 offset, u32
// value} the properties}. New skills or another branch: the player is added
// again, that keeps the fight.
func (s *Server) growToSkillhost(p *Player, equip, skills bool) {
	if s.combat == nil || !s.combat.link.up() {
		return
	}
	st := s.equipSt()
	st.mu.Lock()
	st.diff[p.RoleID] = true // the client shows what changed
	st.mu.Unlock()
	if skills {
		s.combat.addPlayer(p)
		return
	}
	w := (&skillW{}).i64(p.RoleID)
	if equip {
		w.u8(1)
		s.equipTail(p, w)
	} else {
		w.u8(0)
	}
	s.growTail(p, w)
	s.combat.link.send(0x1F, w)
}

// ---- vitality

// vitalOf is the vitality of the role now; ok false: not known (no growthhost).
func (s *Server) vitalOf(p *Player) (n int32, ok bool) {
	if s.growth == nil {
		return 0, false
	}
	b := s.detailOf(p).VitalData // PlayerVital::Save: i32 version, i32 vitality, ...
	if len(b) < 8 {
		return 0, false
	}
	return int32(le32(b, 4)), true
}

// vitalEnough is PlayerVital::IsEnough.
func (s *Server) vitalEnough(p *Player, need int32) bool {
	n, ok := s.vitalOf(p)
	if !ok || n >= need {
		return true
	}
	r := s.growOf(p) // what came back since the last heartbeat counts too
	r.mu.Lock()
	if r.in {
		if a := s.growRunLocked(p, r, "vitality", 0, r.growBeatStep()); a != nil {
			s.growSend(p, a.packets)
		}
	}
	r.mu.Unlock()
	n, _ = s.vitalOf(p)
	return n >= need
}

// vitalSpend takes vitality for an instance (reason 3).
func (s *Server) vitalSpend(p *Player, n int32) {
	if n > 0 {
		s.growCall(p, "vitality", growStep{kind: 1, data: (&skillW{}).u8(2).i32(n).i32(3).b})
		go s.platformRecheck(p) // platform.go
	}
}

// ---- heartbeat

const growBeatEvery = 3 * time.Minute

// growTicker runs the heartbeat of the progression systems for the players on
// the line, one after the other.
func (s *Server) growTicker() {
	if s.growth == nil {
		return
	}
	s.growth.stop = make(chan struct{})
	go func() {
		t := time.NewTicker(growBeatEvery / 60)
		defer t.Stop()
		for n := int64(0); ; n++ {
			select {
			case <-s.growth.stop:
				return
			case <-t.C:
			}
			for _, p := range s.world.all() {
				s.towerBeat(p) // tower.go
				if p.RoleID%60 == n%60 {
					s.growCall(p, "heartbeat", growStep{})
				}
			}
		}
	}()
}

// ---- commands

// growBeatStep is the heartbeat of the progression systems (runCall 1).
func (r *growRole) growBeatStep() growStep {
	now, secs := time.Now(), int32(0)
	if !r.beatAt.IsZero() {
		secs = int32(now.Sub(r.beatAt).Seconds())
	}
	r.beatAt = now
	return growStep{kind: 1, data: (&skillW{}).u8(1).i32(secs).b}
}

func (st growStep) beat() bool { return st.kind == 1 && len(st.data) > 0 && st.data[0] == 1 }

// growCmd runs a client command in growthhost: packets, then the properties.
func (s *Server) growCmd(p *Player, name string, data []byte, flags uint32) {
	r := s.growOf(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	steps := []growStep{{data: data}}
	if name == "blood_perfusion_op" { // blood_skill.go
		steps = []growStep{r.growBeatStep(), steps[0]}
	}
	a := s.growRunLocked(p, r, name, flags|growProps, steps...)
	if a == nil {
		return
	}
	s.growSend(p, a.packets)
	s.growAfter(p, r, a)
	if a.charge != nil {
		s.chargeAward(p, a.charge)
	}
}

func (s *Server) growAfter(p *Player, r *growRole, a *growAns) {
	props := s.growProps(p, r, a.props)
	equip, skills, blood := r.equip, r.skills, r.blood
	r.equip, r.skills, r.blood = false, false, false
	if props || equip || skills || blood {
		s.growToSkillhost(p, equip, skills)
	}
	if skills { // another branch: once more with the role loaded anew, without what the old skills left behind
		s.growSoon(p)
	}
}

// growEnter runs the entering of the world before the player goes to
// skillhost: the daily reset, the fight value, the properties, the packets
// for get_all_data.
func (s *Server) growEnter(p *Player) {
	if s.growth == nil || p.info == nil {
		return
	}
	r := s.growOf(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	s.exchRole(p) // they look at the last daily reset, which growthhost moves on
	s.instLimitOf(p)
	a := s.growRunLocked(p, r, "enter", growFirst|growEntry|growProps, append([]growStep{r.growBeatStep()}, r.queue...)...)
	r.in, r.queue = true, nil
	if a == nil {
		return
	}
	r.entry = a.packets
	var fv []growPacket
	for _, x := range a.packets {
		if len(x.data) >= 2 && binary.LittleEndian.Uint16(x.data) == s2cFightValue {
			fv = append(fv, x)
		}
	}
	if len(fv) > 0 {
		s.growSend(p, fv)
	}
	r.equip, r.skills, r.blood = false, false, false // skillhost gets the player after this
	s.growProps(p, r, a.props)
}

// growAllData sends the data of the progression systems with get_all_data:
// what gs sends when the player enters and what its get_all_data handler
// sends, without what gogs makes by itself.
func (s *Server) growAllData(p *Player) {
	if s.growth == nil {
		return
	}
	r := s.growOf(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	pick := func(l []growPacket, ids map[uint16]bool, want bool) (out []growPacket) {
		for _, x := range l {
			if len(x.data) >= 2 && ids[binary.LittleEndian.Uint16(x.data)] == want {
				out = append(out, x)
			}
		}
		return out
	}
	l := pick(r.entry, growEntryIDs, true)
	r.entry = nil
	if a := s.growRunLocked(p, r, "get_all_data", 0, growStep{data: []byte{8, 0, 0, 0, 0}}); a != nil {
		l = append(l, pick(a.packets, growDataSkip, false)...)
	}
	s.growSend(p, l)
}

// growEntryIDs: packets of entering the world that get_all_data does not repeat.
var growEntryIDs = map[uint16]bool{
	136: true, // player_change_title
	222: true, // vital_info
	261: true, // compensate_exp_info
	262: true, // spare_blood_skills
	327: true, // blood_perfusion_info
	336: true, // chat_skin_re
	341: true, // awake_info_re
	381: true, // self_base_prop
}

// growDataSkip: packets of get_all_data gogs makes by itself.
var growDataSkip = map[uint16]bool{
	s2cInventory: true, s2cInvDetailData: true, s2cCooldownData: true, s2cInstGradesAll: true, s2cInstTimesData: true, s2cTaskData: true,
	s2cBindCash: true, s2cPlayerCash: true, s2cOwnMoney: true, s2cRandomStoreData: true, s2cPlayerSkinData: true,
	s2cVipInfo: true, s2cLongCooldownData: true, s2cExchangeLimitInfo: true, s2cMazeInfo: true,
}

// growSoon works the fight value and the properties out again after a change
// outside of growthhost (equipment, level, skills); several at once count as
// one.
func (s *Server) growSoon(p *Player) {
	if s.growth == nil || p == nil || p.info == nil {
		return
	}
	r := s.growOf(p)
	s.grown.mu.Lock()
	defer s.grown.mu.Unlock()
	if r.timer != nil {
		r.timer.Stop()
	}
	r.timer = time.AfterFunc(300*time.Millisecond, func() {
		if s.world.Get(p.RoleID) != p {
			return
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		a := s.growRunLocked(p, r, "refresh", growEntry|growProps, r.growBeatStep())
		if a == nil {
			return
		}
		var l []growPacket
		for _, x := range a.packets {
			if len(x.data) >= 2 && growRefreshIDs[binary.LittleEndian.Uint16(x.data)] {
				l = append(l, x)
			}
		}
		s.growSend(p, l)
		s.growAfter(p, r, a)
	})
}

// growRefreshIDs: what the client gets from the run after a change made
// outside of growthhost. After a daily reset the systems send their own.
var growRefreshIDs = map[uint16]bool{s2cFightValue: true, s2cBroadFightValue: true, 222: true}

// growCommands: client commands run by growthhost; the value: extra flags.
var growCommands = map[string]uint32{
	"compose_equip": 0, "decompose_equip": 0, "reinforce": 0, "merge_equip": 0, "gem_inlay": 0, "gem_remove": 0, "gem_compose": 0, "gem_convert": 0, "refine_equip": 0, "bind_item": 0, "upgrade_equip": 0, "casting_equip": growKeep, "confirm_casting_equip": growLive, "equipsoul_inlay": 0, "equipsoul_remove": 0, "equipsoul_reinforce": 0, "equipsoul_decompose": 0, "equip_train": 0, "equip_advance": 0,
	"mount_unlock": 0, "mount_train": 0, "mount_upgrade": 0, "mount_time_limet_active": 0, "mount_equip_op": 0, "mount_unload_equip": 0, "mount_equip_empower": 0, "mount_equip_upgrade": 0, "mount_equip_slot_cultivate": 0,
	"wing_unlock": 0, "wing_train": 0, "wing_upgrade": 0, "player_wing": 0, "wing_time_limit_active": 0, "wing_quench": growKeep, "confirm_wing_quench": growLive,
	"horcrux_unlock": 0, "horcrux_train": 0, "horcrux_upgrade": 0, "player_horcrux": 0, "soul_lattice_unlock": 0, "soul_lattice_upgrade": 0, "soul_lattice_baptize": 0,
	"refine_servant": 0, "player_feed_servant": 0, "player_change_servant_shape": 0, "player_summon_servant": 0, "player_unlock_summon_location": 0, "player_upgrade_servant": 0, "active_servant_skill": 0, "servant_equip_op": 0, "servant_equip_decompose": 0,
	"military_rank_upgrade": 0, "military_rank_advance": 0, "military_rank_unlock_medal": 0, "inlay_medal": 0, "unload_medal": 0, "upgrade_medal": 0, "decompose_medal": 0, "select_title": 0, "view_title": 0,
	"activate_rune_skill": 0, "switch_branch": 0, "switch_blood_skill": 0, "blood_perfusion_op": 0, "awake_info": 0, "awake_lucky": 0, "awake_star": 0, "awake_advance": 0, "general_growth_op": 0,
	"player_unlock_skin": 0, "player_switch_skin": 0, "player_unlock_effect_lvl": 0, "player_switch_effect_lvl": 0, "chat_skin": 0, "chat_skin_use_item": 0, "use_chat_skin": 0,
	"accept_activity_award": 0, "pay_activity_award": 0, "clear_open_server_activity": 0, "pay_buy_back_activity": 0, "clear_buy_back_activity": 0, "vip_award_gift": 0,
	"instance_wipeout": 0, "open_tower": 0, "buy_challenge_tower_count": 0, "buy_return_honor": 0,
	"get_sacrifice_data": 0, "sacrifice": 0, "charge_pvpladder_count": 0, "gain_compensate_exp": 0, "get_league_skill_item_info": 0, "gain_league_skill_item": 0, "get_camp_info": 0, "get_camp_reward": 0, "blood_wipeout": 0, "wipeout_week_task": 0, "use_gift_card": 0, "bind_spread_code": 0, "bind_partner": 0, "release_sacrifice_help_info": 0, "player_share": 0, "switch_prof": 0, "pay_arena_ticket": 0, "reset_arena_record": 0,
	"player_set_force_attack": 0, "reset_pkvalue": 0, "pay_add_vital": 0, "clear_fatigue": 0, "query_lucky_draw_data": 0, "lucky_draw": 0, "query_fight_value": 0,
}

// handleGrowCmd: false = not a command of the progression systems.
func (s *Server) handleGrowCmd(p *Player, name string, data []byte) bool {
	fl, ok := growCommands[name]
	if !ok {
		return false
	}
	if s.growth == nil {
		s.count("growth.off")
		return true
	}
	if name == "wipeout_week_task" && len(data) == 6 {
		s.taskEvent(p, tevActive, data[2:]) // the answer is tactActive
		return true
	}
	s.growCmd(p, name, data, fl)
	return true
}

// wipeoutWeek is PlayerWipeoutTask::WipeoutWeekTask: a weekly quest finished by
// the maid of the player's home for some items, up to a number of times that
// grows with the comfort of the home. has: he has the quest (OnTaskForceAward).
func (s *Server) wipeoutWeek(p *Player, task uint32, has bool) {
	if !has {
		s.count("growth.wipeout_no_quest")
		s.errMsg(p, errWipeoutQuest)
		return
	}
	s.growCmd(p, "wipeout_week_task", binary.LittleEndian.AppendUint32([]byte{187, 0}, task), growCommands["wipeout_week_task"])
}
