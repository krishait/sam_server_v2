package gogs

// reward.go: experience, levels and monster drops.
//
// gs: NPCImpl::OnDeath -> DispatchExp (the damage list shares the monster's
// exp, the top damage owns the drop) -> PlayerImpl::ReceiveExp / IncExp /
// LevelUp, and DropReward -> DropMananger::GenerateRewardForPlayer (drop
// tables, money) -> ItemMatterImpl / MoneyMatterImpl on the ground.
// skillhost does the gs part with the gs tables (damage list, level
// punishment, level up properties, drop tables, generated items) and sends
// 0x8D (exp) and 0x8E (drop); gogs keeps level and exp of the role, sends the
// packets and runs the matters.
//
// Matters: in this gs C2S pickup_matter (22) does nothing; the owner picks a
// matter up by itself once its pick-up delay (heartbeats, 1 s each) has run:
// items by quality (GetPickUpDelaySec: green/blue/rare_drop_show_time, else
// 1), money after money_drop_show_time. A partly picked item (bag full) waits
// one more delay. An item lives 30 heartbeats (_life), then object_disappear;
// money matters have no life in gs, here they get the same 30 s; a rare item
// (quality > 3) goes to its owner by mail then (mail.go). Exp ratios (exp
// items, server stage, double exp) and fatigue are not on this line.

import (
	"encoding/binary"
	"log"
	"math"
	"math/rand"
	"sync"
	"time"

	"samnet/internal/uproto"
)

const (
	s2cMatterInfoList  = 5
	s2cMatterEnter     = 13
	s2cObjectLeave     = 8
	s2cObjectDisappear = 16
	s2cMatterPickup    = 25
	s2cReceiveExp      = 31
	s2cPlayerExp       = 32
	s2cLevelUp         = 33
	s2cPickupMoney     = 78
	s2cPickupItem      = 79

	matterLife      = 30 * time.Second // ItemMatterImpl _life
	matterStateItem = 2                // Matter matter_state
	matterStateMony = 0x10
	procBindOnPick  = 0x100 // Item::NeedBindOnPickup
	expReasonAway   = 0x18  // gain_compensate_exp: not today's exp (IncExp)
	expReasonTask   = 4     // ReceiveTaskExp, the param is the quest
	expReasonKill   = 2     // change_reason 2 (receive_exp reason: x, z follow)
)

type matter struct {
	id       int64
	world    int32
	x, y, z  float32
	dir      uint8
	owner    int64
	money    uint32   // money matter
	item     *invItem // item matter
	quality  uint8    // of the item (ItemMatterImpl): a rare one is mailed when it vanishes
	mailed   bool     // sent by mail like a rare one
	loc      uint8    // backpack of the item (PlayerImpl::GetLocation)
	delay    time.Duration
	deadline time.Time
	seen     map[int64]bool
	gone     bool
	mine     *mineObj // mine.go: a mine (gather point)
}

type rewardState struct {
	mu      sync.Mutex
	exp2    map[int64]int64 // RoleDetail.StoreExp while the role is on the line
	matters map[int64]*matter
	seen    map[int64]map[int64]bool // role -> matters its client has
	serial  uint32
}

func (s *Server) rewardSt() *rewardState {
	s.rewardOnce.Do(func() {
		s.reward = &rewardState{exp2: map[int64]int64{}, matters: map[int64]*matter{}, seen: map[int64]map[int64]bool{}}
	})
	return s.reward
}

// ---- experience ----

func (s *Server) storeExp(p *Player) int64 {
	st := s.rewardSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if v, ok := st.exp2[p.RoleID]; ok {
		return v
	}
	if p.info != nil {
		return p.info.Detail.StoreExp
	}
	return 0
}

// rewardTail is the ADD_PLAYER tail after the equipment: exp, stored exp.
func (s *Server) rewardTail(p *Player, w *skillW) {
	v := s.world.snap(p)
	w.i64(v.Exp).i64(s.storeExp(p))
}

// rewardSave puts level, exp and stored exp into the PutRole value.
const repuActivity = 59 // 0x3b: PlayerAntiCheat::CalcActivity

func (s *Server) activityOf(p *Player) int32 {
	t := s.taskRole(p)
	ts := s.taskSt()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if len(t.repu) >= repuActivity*4+4 {
		return int32(binary.LittleEndian.Uint32(t.repu[repuActivity*4:]))
	}
	return 0
}

func (s *Server) buildSyncRoleData(p *Player) *uproto.SyncRoleData {
	at := s.world.snap(p)
	var extra [3]byte
	extra[0] = p.Gender
	m := &uproto.SyncRoleData{Roleid: p.RoleID, Prof: at.Prof, Level: at.Level, WorldTid: s.mapTid(at.WorldTid), WorldType: 1,
		Activity: s.activityOf(p)}
	if p.info != nil {
		d := s.detailOf(p)
		m.Branch, m.Contribution, m.ContributionTotal = d.Branch, d.LeagueContribution, d.LeagueContributionTotal
		binary.BigEndian.PutUint16(extra[1:], d.SkinId)
	}
	m.ExtraInfo = extra[:]
	if v, _ := s.vipOf(p); v > 0 {
		m.VipLevel = uint8(v)
	}
	return m
}

// syncRoleData is PlayerImpl::SendSyncRoleData.
func (s *Server) syncRoleData(p *Player) {
	if s.ctrl == nil {
		return
	}
	_ = s.ctrl.send(uproto.TypeSyncRoleData, s.buildSyncRoleData(p))
}

func (s *Server) rewardSave(p *Player, v *roleData) {
	v.Detail.Level, v.Detail.Exp = p.Level, p.Exp
	v.Detail.StoreExp = s.storeExp(p)
}

// npcRewardTail is the ADD_NPC tail after the body size: NPCTemplate::
// BuildBaseProp basic exp (MONSTER_CONFIG exp * exp_factor, exp_mode 2: 100 *
// exp_factor) and exp_mode.
func npcRewardTail(w *skillW, raw []byte) {
	exp, mode := npcExp(raw)
	m := uint8(mode) & 0x7f
	if len(raw) >= 140 && le32(raw, 136) != 0 { // boss_type: it has a guard bar (skillhost fury.cpp)
		m |= 0x80
	}
	w.i64(exp).u8(m)
}

func npcExp(raw []byte) (int64, int32) {
	if len(raw) < 528 {
		return 0, 0
	}
	mode := int32(le32(raw, 160))
	factor := math.Float32frombits(le32(raw, 492))
	if mode == 2 {
		return int64(float32(100) * factor), mode
	}
	return int64(float32(int32(le32(raw, 524))) * factor), mode
}

func (w *World) setLevelExp(p *Player, level uint8, exp int64) {
	w.mu.Lock()
	p.Level, p.Exp = level, exp
	w.mu.Unlock()
}

// onExp is the 0x8D event: PlayerImpl::IncExp / IncExp2 / LevelUp packets.
func (s *Server) onExp(r *skillR) {
	role, gained, typ, x, z := r.i64(), r.i32(), r.u8(), r.f32(), r.f32()
	exp, exp2, level, up := r.i64(), r.i64(), r.u8(), r.u8() != 0
	if r.bad {
		return
	}
	reason, param := uint8(expReasonKill), int32(0)
	if len(r.b)-r.off >= 5 { // newer skillhost: receive_exp reason and param (task.go: 4, task id)
		reason, param = r.u8(), r.i32()
	}
	p := s.world.Get(role)
	if p == nil {
		return
	}
	st := s.rewardSt()
	st.mu.Lock()
	st.exp2[role] = exp2
	st.mu.Unlock()
	s.world.setLevelExp(p, level, exp)
	if reason != expReasonAway {
		s.growExpGain(p, int64(gained))
	}
	if reason == expReasonTask {
		s.warExp(role, uint32(param), int64(gained)) // leaguewar.go
	}
	rx := newPkt(s2cReceiveExp).i32(gained).u8(typ).u8(reason).i32(param)
	if reason == expReasonKill {
		rx.f32bits(x).f32bits(z)
	}
	s.invSend(p, rx)
	s.invSend(p, newPkt(s2cPlayerExp).i64(exp).i64(exp2))
	s.count("reward.exp")
	if !up {
		return
	}
	// LevelUp: level_up to the player and around; the properties (0x8C that
	// follows) go as PlayerGetProperty(true); SendSyncRoleData to ctrl
	lu := newPkt(s2cLevelUp).i64(role).u16(uint16(level))
	s.invSend(p, lu)
	for _, o := range s.world.watchers(p) {
		s.invSend(o, lu)
	}
	es := s.equipSt()
	es.mu.Lock()
	es.diff[role] = true
	es.mu.Unlock()
	s.syncRoleData(p)
	s.growSoon(p) // growth_role.go: RefreshFightValue, what the level opens
	log.Printf("gogs: role %d level up to %d", role, level)
	s.count("reward.level_up")
}

func (w *pktW) f32bits(v float32) *pktW { return w.u32(math.Float32bits(v)) }

// ---- drop ----

// dropOffset is DropMananger::GetDropPosOffset(n) + the body size.
func dropOffset(n int, body float32) (size, half float32) {
	switch {
	case n <= 4:
		size = 2
	case n <= 19:
		size = 8
	case n <= 99:
		size = 10
	default:
		size = 12
	}
	return size + body, size*0.5 + body
}

// dropPos is DropMananger::GetDropNewPos: a random place around the corpse
// on the terrain.
func (s *Server) dropPos(world int32, x, y, z float32, n int, body float32) (float32, float32, float32) {
	size, half := dropOffset(n, body)
	nx := x + rand.Float32()*size - half
	nz := z + rand.Float32()*size - half
	ny := y
	if s.npcs != nil {
		if h, ok := s.npcs.groundY(world, nx, nz); ok {
			ny = h
		}
	}
	return nx, ny, nz
}

// onDrop is the 0x8E event: the matters around the dead monster.
func (s *Server) onDrop(r *skillR) {
	_, owner, world := r.i64(), r.i64(), r.i32()
	x, y, z, body := r.f32(), r.f32(), r.f32(), r.f32()
	type mon struct {
		v     uint32
		delay uint8
	}
	var money []mon
	for n := int(r.u16()); n > 0 && !r.bad; n-- {
		money = append(money, mon{r.u32(), r.u8()})
	}
	var list []*matter
	nItems := int(r.u16())
	for i := 0; i < nItems && !r.bad; i++ {
		quality, delay := r.u8(), r.u8()
		mailed := quality&0x80 != 0 // bosstune.go: the reward of a boss is not lost
		it := s.getSkillItem(r)
		if it == nil {
			continue
		}
		m := &matter{world: world, owner: owner, item: it, quality: quality & 0x7f, mailed: mailed, loc: itemLoc(it.location), delay: time.Duration(delay) * time.Second}
		m.x, m.y, m.z = s.dropPos(world, x, y, z, nItems, body)
		list = append(list, m)
	}
	if r.bad {
		return
	}
	for _, mo := range money {
		m := &matter{world: world, owner: owner, money: mo.v, delay: time.Duration(mo.delay) * time.Second}
		m.x, m.y, m.z = s.dropPos(world, x, y, z, len(money), body)
		list = append(list, m)
	}
	for _, m := range list {
		s.addMatter(m)
	}
	s.count("reward.drop")
}

func itemLoc(location int32) uint8 {
	if location == invEquipBack || location == invServant {
		return uint8(location)
	}
	return invNormal
}

// addMatter is CreateItemMatter / CreateMoneyMatter: into the world, seen by
// the players around, picked up by the owner after the delay.
func (s *Server) addMatter(m *matter) {
	st := s.rewardSt()
	st.mu.Lock()
	st.serial++
	m.id = int64(0x02)<<56 | int64(uint16(m.world))<<40 | int64(st.serial&0xffffff) // MERGE_ID<Matter>(MKOBJID)
	m.dir = uint8(rand.Intn(256))
	m.deadline = time.Now().Add(matterLife)
	m.seen = map[int64]bool{}
	st.matters[m.id] = m
	st.mu.Unlock()
	pkt := newPkt(s2cMatterEnter)
	matterInfo(pkt, m)
	for _, p := range s.playersNear(m.world, m.x, m.z) {
		st.mu.Lock()
		if m.gone {
			st.mu.Unlock()
			break
		}
		m.seen[p.RoleID] = true
		if st.seen[p.RoleID] == nil {
			st.seen[p.RoleID] = map[int64]bool{}
		}
		st.seen[p.RoleID][m.id] = true
		st.mu.Unlock()
		s.invSend(p, pkt)
	}
	time.AfterFunc(m.delay, func() { s.matterPickup(m) })
	time.AfterFunc(matterLife, func() { s.matterExpire(m) })
}

// matterInfo is S2C::INFO::matter_info.
func matterInfo(w *pktW, m *matter) {
	if o := m.mine.wall(); o != nil { // walls.go
		w.i64(m.id).u32(o.TID).f32bits(m.x).f32bits(m.y).f32bits(m.z).u8(m.dir).u8(0).f32bits(o.Scale).u8(uint8(b2i(!o.OnGround))).u16(matterStateWall)
		return
	}
	if m.mine != nil { // mine.go: state 0, nothing after it
		w.i64(m.id).u32(m.mine.tid).f32bits(m.x).f32bits(m.y).f32bits(m.z).u8(m.dir).u8(0).f32bits(1).u8(1).u16(0)
		return
	}
	tid, state := uint32(0), uint16(matterStateMony)
	if m.item != nil {
		tid, state = uint32(m.item.tid), matterStateItem
	}
	w.i64(m.id).u32(tid).f32bits(m.x).f32bits(m.y).f32bits(m.z).u8(m.dir).u8(0).f32bits(1).u8(1).u16(state)
	if m.item != nil {
		w.u8(uint8(m.item.count)).u8(0).i64(m.owner) // matter_count, owner_type 0, owner
	} else {
		w.u32(m.money).u8(0).i64(m.owner)
	}
}

// playersNear lists the ready players of a world within the view radius.
func (s *Server) playersNear(world int32, x, z float32) []*Player {
	w := s.world
	w.mu.Lock()
	defer w.mu.Unlock()
	r2 := w.radius * w.radius
	var out []*Player
	for _, p := range w.players {
		dx, dz := p.X-x, p.Z-z
		if p.ready && p.WorldTid == world && dx*dx+dz*dz <= r2 {
			out = append(out, p)
		}
	}
	return out
}

// removeMatter takes a matter away and returns who saw it (nil: already gone).
func (s *Server) removeMatter(m *matter) []int64 {
	st := s.rewardSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if m.gone {
		return nil
	}
	m.gone = true
	delete(st.matters, m.id)
	var out []int64
	for role := range m.seen {
		delete(st.seen[role], m.id)
		out = append(out, role)
	}
	return out
}

func (s *Server) sendToRoles(roles []int64, w *pktW) {
	for _, role := range roles {
		if p := s.world.Get(role); p != nil {
			s.invSend(p, w)
		}
	}
}

// matterExpire: _life ran out (object_disappear).
func (s *Server) matterExpire(m *matter) {
	if roles := s.removeMatter(m); roles != nil {
		s.sendToRoles(roles, newPkt(s2cObjectDisappear).i64(m.id))
		s.count("reward.matter_expired")
		if m.item == nil || m.quality <= mailRare && !m.mailed || !isPlayerID(m.owner) {
			return
		}
		it := m.item.clone()
		if it.proc&procBindOnPick != 0 {
			it.proc |= procBind2
		}
		it.proc = trimBind(it.proc)
		s.mailItem(m.owner, it, "not picked up")
	}
}

// matterPickup is ItemMatterImpl / MoneyMatterImpl::Pickup by the owner and
// PlayerImpl::OnPickupItem / OnPickupMoney.
func (s *Server) matterPickup(m *matter) {
	st := s.rewardSt()
	st.mu.Lock()
	gone := m.gone
	st.mu.Unlock()
	if gone {
		return
	}
	p := s.world.Get(m.owner)
	if p == nil || s.world.snap(p).WorldTid != m.world {
		return // gs sends to a player that is not there: no answer, the matter waits for its end
	}
	b := s.bagOf(p)
	if m.item == nil {
		b.mu.Lock()
		gain := min(int64(m.money), moneyCapacity-b.money) // __GainMoney
		if gain < 0 {
			gain = 0
		}
		b.money += gain
		b.dirty = true
		b.mu.Unlock()
		if roles := s.removeMatter(m); roles != nil {
			s.invSend(p, newPkt(s2cPickupMoney).i64(int64(m.money)))
			s.sendToRoles(roles, newPkt(s2cMatterPickup).i64(m.id).i64(p.RoleID))
		}
		s.count("reward.money_picked")
		return
	}
	it := m.item.clone()
	if it.proc&procBindOnPick != 0 { // Item::NeedBindOnPickup -> Bind
		it.proc |= procBind2
	}
	it.proc = trimBind(it.proc)
	b.mu.Lock()
	v := b.inv[m.loc]
	idx, picked := v.push(it)
	var slot *invItem
	if idx >= 0 {
		slot = v.item(idx)
	}
	if picked > 0 {
		b.dirty = true
	}
	b.mu.Unlock()
	if picked > 0 && slot != nil {
		bind := uint8(0)
		if slot.proc&(procBind1|procBind2) != 0 {
			bind = 1
		}
		s.invSend(p, newPkt(s2cPickupItem).i32(it.tid).i32(it.expire).u16(uint16(picked)).u16(uint16(slot.count)).
			u8(m.loc).u16(uint16(idx)).u8(bind))
		s.count("reward.item_picked")
		s.taskGotItem(p, it.tid) // task.go: OnTaskGetItem
	}
	if picked >= m.item.count {
		if roles := s.removeMatter(m); roles != nil {
			s.sendToRoles(roles, newPkt(s2cMatterPickup).i64(m.id).i64(p.RoleID))
		}
		return
	}
	st.mu.Lock()
	m.item.count -= picked // MSG 0x35: the rest stays, another delay
	st.mu.Unlock()
	time.AfterFunc(m.delay, func() { s.matterPickup(m) })
}

// push is Inventory::Push: onto the stacks of the same item first
// (TryPile), the rest into the first empty slot (FindEmpty). It returns the
// last slot used (-1: none) and how many went in.
func (v *inventory) push(it *invItem) (int, int64) {
	idx, left := -1, it.count
	if it.pile > 1 && it.proc >= 0 {
		for i, o := range v.slots {
			if left == 0 {
				break
			}
			if o == nil || !canPileTogether(o, it) || o.count >= o.pile {
				continue
			}
			n := min(left, o.pile-o.count)
			o.count += n
			left -= n
			idx = i
		}
	}
	if left > 0 {
		for i, o := range v.slots {
			if o == nil {
				n := it.clone()
				n.count, n.mall = left, 0
				v.slots[i] = n
				left, idx = 0, i
				break
			}
		}
	}
	return idx, it.count - left
}

// refreshMatters sends the matters that came into a player's view and takes
// away the ones that left it (with refreshNPCs).
func (s *Server) refreshMatters(p *Player) {
	v := s.world.snap(p)
	w := s.world
	st := s.rewardSt()
	r2 := w.radius * w.radius
	var entered []*matter
	var left []int64
	st.mu.Lock()
	seen := st.seen[p.RoleID]
	for _, m := range st.matters {
		dx, dz := m.x-v.X, m.z-v.Z
		in := m.world == v.WorldTid && (dx*dx+dz*dz <= r2 || m.mine.seenFar())
		switch {
		case in && !seen[m.id]:
			if seen == nil {
				seen = map[int64]bool{}
				st.seen[p.RoleID] = seen
			}
			seen[m.id], m.seen[p.RoleID] = true, true
			entered = append(entered, m)
		case !in && seen[m.id]:
			delete(seen, m.id)
			delete(m.seen, p.RoleID)
			left = append(left, m.id)
		}
	}
	var info *pktW
	if len(entered) > 0 { // slice_send_matter_info
		info = newPkt(s2cMatterInfoList).u32(uint32(len(entered)))
		for _, m := range entered {
			matterInfo(info, m)
		}
	}
	st.mu.Unlock()
	for _, id := range left {
		s.invSend(p, newPkt(s2cObjectLeave).i64(id))
	}
	if info != nil {
		s.invSend(p, info)
	}
}

// rewardLeave forgets a role that left the line.
func (s *Server) rewardLeave(roleID int64) {
	st := s.rewardSt()
	st.mu.Lock()
	delete(st.exp2, roleID)
	for id := range st.seen[roleID] {
		if m := st.matters[id]; m != nil {
			delete(m.seen, roleID)
		}
	}
	delete(st.seen, roleID)
	st.mu.Unlock()
}
