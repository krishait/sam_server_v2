package gogs

// task.go: quests (stage 1, 2026-12-17). The quest logic is the original
// libtask.so of the C++ gs, loaded in skillhost (skillhost/tasks.cpp) with our
// own TaskInterface. gogs keeps the role's quest data (RoleTask.TaskData),
// sends skillhost the events with a snapshot of the player (bags, money,
// equipment, place), and applies what the quests change (actions).
//
// gs facts used here:
//   - get_all_data (8) with detail_task sends task_data (115) =
//     PlayerTaskData::SaveForClient; skillhost builds it (op 0x12).
//   - task_notify (55) must be exactly 7 bytes (task_notify_base::get_size 5
//     + the command), else ErrorCommand(3); the 5 bytes go to OnClientNotify.
//   - kills: OnTaskKillMonster(tid, level) for the owner of the kill (skillhost
//     does it in onKilled); level up: OnTaskPlayerLevelUp (skillhost);
//     pick-up: OnTaskGetItem(tid); heartbeat: TaskInterface::OnHeartbeat once
//     a second; PlayerEnterWorld: GS_OnPlayerEnterWorld.
//   - DeliverItem: generated, bound if asked, into the bag of its type,
//     obtain_item (77); what does not fit goes by mail (mail.go).
//     TakeAwayItem: player_drop_item (85) drop type 2 (task), param task id.
//     DeliverMoney: deliver_money (118) {amount, money, reason 4}; spending:
//     spend_money (84) {cost, reason 0}. Exp: receive_exp reason 4, param
//     task id (reward.go reads the 0x8D tail).
//
// skillhost protocol:
//   0x10 load {i64 role, u32 n, task data, snapshot} -> 0x91 {i64 role, u8 0 no
//        quests in skillhost / 1 loaded / 2 the data did not load}
//   0x11 event {i64 role, snapshot, u8 event, u32 n, args} (tasks.h TaskEv)
//   0x12 task_data {i64 role} -> 0x82 S2C task_data to the player
//   0x13 drop {i64 role}
//   0x90 actions {i64 role, u16 n, actions} (tasks.h TaskAct)
//
// Saving: the quest data goes to the DB (PutRole mask 0x02) only with
// save_tasks: true, and only when skillhost loaded it (status 1) and it
// changed. It is on by default; with false quests run for the session and
// are forgotten.

import (
	"log"
	"sync"
	"time"
)

const (
	tevHeartbeat    = 1
	tevClient       = 2
	tevKill         = 3
	tevGetItem      = 4
	tevLevelUp      = 5
	tevEnterWorld   = 6
	tevCheckDeliver = 7
	tevCheckAward   = 8
	tevGiveUp       = 9
	tevManualTrig   = 10
	tevEnterRegion  = 26
	tevLeaveRegion  = 27

	tactGiveItem  = 1
	tactTakeItem  = 2
	tactMoney     = 3
	tactTransport = 4
	tactData      = 5
	tactTitle     = 6
	tactCash      = 7
	tactMail      = 8
	tactSkill     = 9
	tactRepu      = 10
	tactAchieve   = 11
	tactScene     = 14
	tactCtrl      = 15
	tactMines     = 16
	tactGS        = 17 // growth_role.go
	tactFact      = 18
	tactFlight    = 19
	tactSummon    = 20 // questunit.go
	tactUnsummon  = 21
	tactGuildRepu = 22 // league.go
	tactCampScore = 23 // camp.go
	tactIntimacy  = 24 // couple.go
	tactActive    = 25 // growth_role.go

	s2cObtainItem   = 77
	s2cSpendMoney   = 84
	s2cDeliverMoney = 118
	s2cAchievement  = 137 // player_achievement_point {i64 role, i32 points}
	s2cChangeRepu   = 139 // player_change_reputation {i32 id, i32 value, u8 notify}
	dropTypeTask    = 2
	moneyReasonTask = 4 // change_reason 4
	taskNotifySize  = 7 // u16 command + task_notify_base (5)
	taskBeat        = time.Second
)

type roleTasks struct {
	data    []byte // RoleTask.TaskData as it is now
	status  uint8  // 0x91: 0 none, 1 loaded, 2 bad data
	changed bool   // data changed since GetRole
	entered bool   // GS_OnPlayerEnterWorld sent
	tick    uint32

	// stage 3: RoleDetail values the quests read and change
	achieve   uint32
	fight     uint32
	faction   int32
	repu      []byte // reputation_data (264 bytes, empty for a new role)
	rewardMod bool   // achieve or repu changed: PutRole writes them
}

type taskState struct {
	mu        sync.Mutex
	roles     map[int64]*roleTasks
	providers map[int64]npcProvider // npc_service.go: the NPC each role greeted
	stop      chan struct{}
}

func (s *Server) taskSt() *taskState {
	s.taskOnce.Do(func() { s.tasks = &taskState{roles: map[int64]*roleTasks{}} })
	return s.tasks
}

func (s *Server) taskRole(p *Player) *roleTasks {
	st := s.taskSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	t := st.roles[p.RoleID]
	if t == nil {
		t = &roleTasks{}
		t.faction = -1
		if p.info != nil {
			t.data = append([]byte(nil), p.info.Task.TaskData...)
			d := &p.info.Detail
			t.achieve, t.fight = d.AchievementPoint, d.FightValue
			t.repu = append([]byte(nil), d.ReputationData...)
			if d.CampIndex != 255 {
				t.faction = int32(d.CampIndex)
			}
		}
		if !p.left() {
			st.roles[p.RoleID] = t
		}
	}
	return t
}

func (s *Server) taskOn() bool { return s.combat != nil && s.combat.link.up() }

// taskSnap is the player as TaskInterface sees it (tasks.h TaskSnap).
func (s *Server) taskSnap(p *Player, w *skillW, npc int64, npcTid uint32, npcWorld int32, nx, ny, nz float32) {
	v := s.world.snap(p)
	female, dead := uint8(0), uint8(0)
	if p.Gender == 1 {
		female = 1
	}
	if a, ok := s.combat.actor(p.RoleID); ok && a.dead {
		dead = 1
	}
	var create, rename, caste int32
	var league int64
	couple, bind := s.coupleOf(p), s.bindOf(p.RoleID).typ // couple.go, bind.go
	if p.info != nil {
		create, rename = p.info.CreateTime, int32(p.info.RenameTime)
		league, caste = p.info.LeagueId, int32(p.info.LeagueCaste)
	}
	vip, _ := s.vipOf(p) // shop.go
	b := s.bagOf(p)
	b.mu.Lock()
	w.u8(female).u8(dead).i32(s.mapTid(v.WorldTid)).f32(v.X).f32(v.Y).f32(v.Z).i32(s.cfg.LineID)
	w.i64(b.money).i32(b.cash).i32(b.bindCash).i32(vip)
	w.i32(create).i32(rename).i64(couple.spouse).i32(int32(couple.status)).i64(league).i32(caste)
	n := 0
	for loc := invNormal; loc <= invServant; loc++ {
		n += b.inv[loc].used()
	}
	w.u16(uint16(n))
	for loc := invNormal; loc <= invServant; loc++ {
		for _, it := range b.inv[loc].slots {
			if it != nil {
				w.u32(uint32(it.tid)).u32(uint32(it.count)).u8(uint8(loc))
			}
		}
	}
	eq := b.inv[invEquipment]
	for i := 0; i < invEquipSlots; i++ {
		tid := uint32(0)
		if it := eq.item(i); it != nil {
			tid = uint32(it.tid)
		}
		w.u32(tid)
	}
	b.mu.Unlock()
	titles := parseTitles(s.detailOf(p).TitleData)
	w.u16(uint16(len(titles)))
	for _, id := range titles {
		w.i32(id)
	}
	w.i64(npc).u32(npcTid).i32(npcWorld).f32(nx).f32(ny).f32(nz)
	t := s.taskRole(p)
	st := s.taskSt()
	st.mu.Lock()
	w.u32(t.achieve).u32(t.fight).i32(t.faction).u16(uint16(len(t.repu))).raw(t.repu).i32(couple.intimacy).u8(uint8(bind))
	st.mu.Unlock()
}

// parseTitles lists the titles of RoleDetail.TitleData (PlayerTitle::Save: i32
// version 1, u8, i32 n, i32 m, n + m x {i32 title, i64 time, u8}).
func parseTitles(b []byte) []int32 {
	if len(b) < 13 || le32(b, 0) != 1 {
		return nil
	}
	n := int(le32(b, 5)) + int(le32(b, 9))
	if n < 0 || n > 10000 || len(b) != 13+13*n {
		return nil
	}
	l := make([]int32, n)
	for i := range l {
		l[i] = int32(le32(b, 13+13*i))
	}
	return l
}

// taskLoad is op 0x10, after ADD_PLAYER (also again after a skillhost reconnect).
func (s *Server) taskLoad(p *Player) {
	if s.combat == nil {
		return
	}
	t := s.taskRole(p)
	st := s.taskSt()
	st.mu.Lock()
	data := append([]byte(nil), t.data...)
	st.mu.Unlock()
	w := &skillW{}
	w.i64(p.RoleID).u32(uint32(len(data))).raw(data)
	s.taskSnap(p, w, 0, 0, 0, 0, 0, 0)
	s.combat.link.send(0x10, w)
	s.startTaskBeat()
}

// taskEvent is op 0x11.
func (s *Server) taskEvent(p *Player, ev uint8, args []byte) {
	s.taskEventNPC(p, ev, args, 0, 0, 0, 0, 0, 0)
}

func (s *Server) taskEventNPC(p *Player, ev uint8, args []byte, npc int64, npcTid uint32, npcWorld int32, nx, ny, nz float32) {
	if !s.taskOn() {
		return
	}
	st := s.taskSt()
	st.mu.Lock()
	t := st.roles[p.RoleID]
	ok := t != nil && t.status == 1
	st.mu.Unlock()
	if !ok {
		return
	}
	w := &skillW{}
	w.i64(p.RoleID)
	s.taskSnap(p, w, npc, npcTid, npcWorld, nx, ny, nz)
	w.u8(ev).u32(uint32(len(args))).raw(args)
	s.combat.link.send(0x11, w)
}

// taskRegion sends OnTaskPlayerEnterRegion / OnTaskPlayerLeaveRegion.
func (s *Server) taskRegion(p *Player, regionID int32, enter bool) {
	if p == nil || regionID <= 0 {
		return
	}
	ev := uint8(tevLeaveRegion)
	if enter {
		ev = tevEnterRegion
	}
	s.taskEvent(p, ev, (&skillW{}).u32(uint32(regionID)).b)
}

// taskGotItem: OnTaskGetItem after a pick-up.
func (s *Server) taskGotItem(p *Player, tid int32) {
	s.taskEvent(p, tevGetItem, (&skillW{}).u32(uint32(tid)).b)
}

// taskAllData answers get_all_data detail_task with task_data (115).
func (s *Server) taskAllData(p *Player, data []byte) {
	if len(data) == 5 && data[4] != 0 && s.taskOn() {
		s.combat.link.send(0x12, (&skillW{}).i64(p.RoleID))
	}
}

// handleTaskCmd: C2S task_notify.
func (s *Server) handleTaskCmd(p *Player, name string, data []byte) bool {
	if name != "task_notify" {
		return false
	}
	if len(data) != taskNotifySize {
		s.invError(p)
		return true
	}
	s.count("task.notify")
	s.taskEvent(p, tevClient, (&skillW{}).u32(uint32(len(data)-2)).raw(data[2:]).b)
	return true
}

// taskSave puts the quest data into the PutRole value (save_tasks only).
func (s *Server) taskSave(p *Player, v *roleData) {
	if !s.cfg.SaveTasks {
		return
	}
	st := s.taskSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	t := st.roles[p.RoleID]
	if t == nil || t.status != 1 || !t.changed {
		return
	}
	v.Task.TaskData = append([]byte(nil), t.data...)
	v.DataMask |= 0x02
}

// taskKeep: the quest data for a line switch into this line (instance.go),
// with or without save_tasks.
func (s *Server) taskKeep(p *Player, v *roleData) {
	st := s.taskSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if t := st.roles[p.RoleID]; t != nil && t.status == 1 && len(t.data) > 0 {
		v.Task.TaskData = append([]byte(nil), t.data...)
	}
}

// taskRewardSave puts achievement points and reputation into the PutRole value
// when quests changed them (like money and items, also without save_tasks).
func (s *Server) taskRewardSave(p *Player, v *roleData) {
	st := s.taskSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	t := st.roles[p.RoleID]
	if t == nil || !t.rewardMod {
		return
	}
	v.Detail.AchievementPoint = t.achieve
	v.Detail.ReputationData = append([]byte(nil), t.repu...)
}

// taskRepu: PlayerImpl::ChangeRegionReputation done in skillhost; keep the
// new reputation_data, player_change_reputation (139).
func (s *Server) taskRepu(p *Player, id, v int32, notify uint8, data []byte) {
	t := s.taskRole(p)
	st := s.taskSt()
	st.mu.Lock()
	if len(data) == 264 {
		t.repu = data
	}
	t.rewardMod = true
	st.mu.Unlock()
	s.invSend(p, newPkt(s2cChangeRepu).i32(id).i32(v).u8(notify))
	if id == repuVip { // counts for the VIP level (shop.go)
		s.sendVip(p)
	}
	s.count("task.reputation")
}

// taskAchieve: PlayerImpl::SetAchievementPoint, player_achievement_point (137).
func (s *Server) taskAchieve(p *Player, v uint32) {
	t := s.taskRole(p)
	st := s.taskSt()
	st.mu.Lock()
	t.achieve, t.rewardMod = v, true
	st.mu.Unlock()
	s.invSend(p, newPkt(s2cAchievement).i64(p.RoleID).i32(int32(v)))
	s.count("task.achievement")
}

func (s *Server) taskLeave(roleID int64) {
	st := s.taskSt()
	st.mu.Lock()
	delete(st.roles, roleID)
	delete(st.providers, roleID)
	st.mu.Unlock()
	if s.combat != nil {
		s.combat.link.send(0x13, (&skillW{}).i64(roleID))
	}
}

// startTaskBeat runs TaskInterface::OnHeartbeat once a second for the roles
// with loaded quests.
func (s *Server) startTaskBeat() {
	st := s.taskSt()
	st.mu.Lock()
	if st.stop != nil {
		st.mu.Unlock()
		return
	}
	st.stop = make(chan struct{})
	stop := st.stop
	st.mu.Unlock()
	go func() {
		t := time.NewTicker(taskBeat)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				s.taskBeat()
				s.shopBeat(time.Now()) // shop.go
			}
		}
	}()
}

func (s *Server) stopTaskBeat() {
	if s.tasks == nil {
		return
	}
	st := s.tasks
	st.mu.Lock()
	if st.stop != nil {
		close(st.stop)
		st.stop = nil
	}
	st.mu.Unlock()
}

func (s *Server) taskBeat() {
	st := s.taskSt()
	type beat struct {
		role int64
		tick uint32
	}
	var list []beat
	st.mu.Lock()
	for role, t := range st.roles {
		if t.status == 1 {
			t.tick++
			list = append(list, beat{role, t.tick})
		}
	}
	st.mu.Unlock()
	for _, b := range list {
		if p := s.world.Get(b.role); p != nil {
			s.taskEvent(p, tevHeartbeat, (&skillW{}).u32(b.tick).b)
		}
	}
}

// ---- skillhost events ----

// onTaskLoaded is 0x91.
func (s *Server) onTaskLoaded(r *skillR) {
	role, status := r.i64(), r.u8()
	if r.bad {
		return
	}
	p := s.world.Get(role)
	if p == nil {
		return
	}
	st := s.taskSt()
	st.mu.Lock()
	t := st.roles[role]
	if t == nil {
		st.mu.Unlock()
		return
	}
	t.status = status
	first := status == 1 && !t.entered
	if first {
		t.entered = true
	}
	n := len(t.data)
	st.mu.Unlock()
	switch status {
	case 0:
		s.count("task.no_quests")
	case 2:
		log.Printf("gogs: role %d quest data (%d bytes) did not load in skillhost; quests off, not saved", role, n)
		s.count("task.bad_data")
	default:
		s.count("task.loaded")
		if first {
			s.taskEvent(p, tevEnterWorld, nil)
			s.regionSyncTask(p)
		}
	}
}

// onTaskActions is 0x90.
func (s *Server) onTaskActions(r *skillR) {
	role, n := r.i64(), int(r.u16())
	if r.bad {
		return
	}
	p := s.world.Get(role)
	for i := 0; i < n && !r.bad; i++ {
		switch op := r.u8(); op {
		case tactGiveItem:
			task := r.u32()
			it := s.getSkillItem(r)
			if p != nil && it != nil {
				s.taskGiveItem(p, it, task)
			}
		case tactTakeItem:
			tid, count, task := r.u32(), r.u32(), r.u32()
			if p != nil && !r.bad {
				s.taskTakeItem(p, int32(tid), int64(count), task)
			}
		case tactMoney:
			delta, _ := r.i64(), r.u32()
			if p != nil && !r.bad {
				s.taskMoney(p, delta)
			}
		case tactTransport:
			world, x, y, z, dir := r.i32(), r.f32(), r.f32(), r.f32(), r.u8()
			if p != nil && !r.bad {
				s.taskTransport(p, world, x, y, z, dir)
			}
		case tactData:
			data := append([]byte(nil), r.bytes(int(r.u32()))...)
			if r.bad {
				return
			}
			st := s.taskSt()
			st.mu.Lock()
			if t := st.roles[role]; t != nil {
				t.data, t.changed = data, true
			}
			st.mu.Unlock()
			s.count("task.data")
		case tactTitle:
			id, give := r.i32(), r.u8()
			if p != nil && !r.bad {
				fn := "_ZN13TaskInterface12GiveOneTitleEi"
				if give == 0 {
					fn = "_ZN13TaskInterface13TakeAwayTitleEi"
				}
				go s.growCall(p, "quest title", growCallStep(fn, int64(id), 0, 0))
			}
		case tactCash:
			cash, bind, task := r.i32(), r.i32(), r.u32()
			if p != nil && !r.bad { // cash.go
				s.taskCash(p, cash, bind, task)
			}
		case tactMail:
			id := r.i32()
			var items []*invItem
			for n := int(r.u8()); n > 0 && !r.bad; n-- {
				if it := s.getSkillItem(r); it != nil {
					items = append(items, it)
				}
			}
			if !r.bad {
				s.questMail(role, id, items) // mail.go
			}
		case tactSkill:
			id, lvl := r.u32(), r.u32()
			log.Printf("gogs: role %d quest skill %d level %d not done on this line", role, id, lvl)
			s.count("task.skill_skipped")
		case tactRepu:
			id, v, notify := r.i32(), r.i32(), r.u8()
			data := append([]byte(nil), r.bytes(int(r.u16()))...)
			if p != nil && !r.bad {
				s.taskRepu(p, id, v, notify, data)
			}
		case tactAchieve:
			v := r.u32()
			if p != nil && !r.bad {
				s.taskAchieve(p, v)
			}
		case tactScene: // PutStageValue / ModifyStageValue: scene data of the player's world
			key, v, add := r.i32(), r.i32(), r.u8()
			if p != nil && !r.bad {
				s.taskWorld(p, func(n *npcSystem, w *npcWorld) {
					if add != 0 {
						n.addScene(w.tid, key, v)
					} else {
						n.setScene(w.tid, key, v)
					}
				})
			}
		case tactCtrl: // SetMonsterController (spawner.go)
			cid, on := r.i32(), r.u8()
			if p != nil && !r.bad {
				s.taskWorld(p, func(n *npcSystem, w *npcWorld) { n.activeSpawn(w, cid, on != 0) })
			}
		case tactGS: // a TaskInterface function for growthhost
			name := string(r.bytes(int(r.u8())))
			a, b, c := r.i64(), r.i64(), r.i64()
			if p != nil && !r.bad {
				go s.growCall(p, "quest award", growCallStep(name, a, b, c))
			}
		case tactFact:
			name := string(r.bytes(int(r.u8())))
			a, b := r.i64(), r.i64()
			if p != nil && !r.bad {
				s.taskGrowFact(p, name, a, b)
			}
		case tactMines: // SummonMineNearPlayer (minion.go)
			pack := r.i32()
			if p != nil && !r.bad {
				v := s.world.snap(p)
				s.taskWorld(p, func(n *npcSystem, w *npcWorld) {
					n.createMines(w, minionSrc{x: v.X, y: v.Y, z: v.Z, dir: v.Dir}, pack)
				})
			}
		case tactSummon: // SummonUnit (questunit.go)
			pack, placed, at := r.u32(), r.u8() != 0, r.i32()
			pos, rng, unit := [3]float32{r.f32(), r.f32(), r.f32()}, r.f32(), r.i64()
			if p != nil && !r.bad {
				if !placed {
					s.questSummon(p, pack, nil, 0, unit)
				} else if at == s.mapTid(s.world.snap(p).WorldTid) {
					s.questSummon(p, pack, &pos, rng, unit)
				}
			}
		case tactUnsummon: // UnsummonUnits
			units := make([]int64, r.u16())
			for i := range units {
				units[i] = r.i64()
			}
			if !r.bad {
				s.questUnsummon(units)
			}
		case tactGuildRepu: // DeliverRegionReputation of the guild
			id, v := r.i32(), r.i32()
			if p != nil && !r.bad {
				s.leagueRepuAdd(p, id, v)
			}
		case tactCampScore: // DeliverBattleFieldTaskScore (camp.go)
			what, num := r.i32(), r.i32()
			if p != nil && !r.bad {
				s.campScore(p, what, num)
			}
		case tactIntimacy: // DeliverIntimacy (couple.go)
			num := r.i32()
			if p != nil && !r.bad {
				s.intimacyAdd(p, num)
			}
		case tactActive:
			if task, has := r.u32(), r.u8() != 0; p != nil && !r.bad {
				go s.wipeoutWeek(p, task, has) // growth_role.go
			}
		case tactUseItem: // useitem.go
			where, idx, tid, res := r.u8(), r.u16(), r.i32(), r.i32()
			if p != nil && !r.bad {
				s.onUseItem(p, where, idx, tid, res)
			}
		case tactFlight: // ForceMove (pathmove.go)
			id := r.i32()
			if p != nil && !r.bad {
				s.flightStart(p, id)
			}
		case tactCreateInstance: // instance.go
			tid := r.i32()
			if p != nil && !r.bad {
				go s.requestCreateInstance(p, tid)
			}
		default:
			log.Printf("gogs: role %d unknown quest action %d", role, op)
			return
		}
	}
}

// taskWorld does something to the world of the player.
func (s *Server) taskWorld(p *Player, f func(*npcSystem, *npcWorld)) {
	n := s.npcs
	if n == nil {
		return
	}
	world := s.world.snap(p).WorldTid
	n.mu.Lock()
	if n.ext != nil {
		f(n, n.world(world))
	}
	n.mu.Unlock()
	s.npcFlush()
}

// taskGiveItem is PlayerImpl::DeliverItem: into the bag of its type, obtain_item.
func (s *Server) taskGiveItem(p *Player, it *invItem, task uint32) {
	loc := itemLoc(it.location)
	it.proc = trimBind(it.proc)
	b := s.bagOf(p)
	b.mu.Lock()
	idx, put := b.inv[loc].push(it)
	var slot *invItem
	if idx >= 0 {
		slot = b.inv[loc].item(idx)
	}
	if put > 0 {
		b.dirty = true
	}
	b.mu.Unlock()
	if put > 0 && slot != nil {
		bind := uint8(0)
		if slot.proc&(procBind1|procBind2) != 0 {
			bind = 1
		}
		s.invSend(p, newPkt(s2cObtainItem).u32(uint32(it.tid)).u32(uint32(it.expire)).u16(uint16(put)).
			u16(uint16(slot.count)).u8(loc).u16(uint16(idx)).u8(bind))
		s.count("task.item_given")
	}
	if put < it.count {
		rest := it.clone()
		rest.count -= put
		s.mailItem(p.RoleID, rest, "backpack full") // mail.go
	}
}

// taskTakeItem is TaskInterface::TakeAwayItem: slot by slot from the backpacks.
func (s *Server) taskTakeItem(p *Player, tid int32, count int64, task uint32) {
	if miss := s.takeItem(p, tid, count, dropTypeTask, int64(task)); miss > 0 {
		log.Printf("gogs: role %d quest %d took item %d: %d missing", p.RoleID, task, tid, miss)
	}
	s.count("task.item_taken")
}

// takeItem takes count of tid slot by slot from the backpacks (loc 0..2) and
// sends drop_item {loc, idx, n, tid, type, arg} for each slot. It returns
// what was missing.
func (s *Server) takeItem(p *Player, tid int32, count int64, dropType uint8, arg int64) int64 {
	b := s.bagOf(p)
	type drop struct {
		loc uint8
		idx int
		n   int64
	}
	var drops []drop
	b.mu.Lock()
	for loc := uint8(invNormal); loc <= invServant && count > 0; loc++ {
		v := b.inv[loc]
		for i, it := range v.slots {
			if count == 0 {
				break
			}
			if it == nil || it.tid != tid {
				continue
			}
			n := min(count, it.count)
			it.count -= n
			if it.mall > it.count {
				it.mall = it.count
			}
			if it.count == 0 {
				v.slots[i] = nil
			}
			count -= n
			drops = append(drops, drop{loc, i, n})
		}
	}
	if len(drops) > 0 {
		b.dirty = true
	}
	b.mu.Unlock()
	for _, d := range drops {
		s.invSend(p, newPkt(s2cDropItem).u8(d.loc).u16(uint16(d.idx)).u16(uint16(d.n)).i32(tid).u8(dropType).i64(arg))
	}
	return count
}

// taskMoney: DeliverMoney (gain) or TakeAwayMoney / spending (negative).
func (s *Server) taskMoney(p *Player, delta int64) {
	b := s.bagOf(p)
	b.mu.Lock()
	if delta >= 0 {
		delta = max(0, min(delta, moneyCapacity-b.money)) // __GainMoney
		b.money += delta
	} else {
		delta = -min(-delta, b.money)
		b.money += delta
	}
	cur := b.money
	b.dirty = true
	b.mu.Unlock()
	if delta >= 0 {
		s.invSend(p, newPkt(s2cDeliverMoney).i64(delta).i64(cur).i32(moneyReasonTask))
	} else {
		s.invSend(p, newPkt(s2cSpendMoney).i64(-delta).u8(0))
	}
	s.count("task.money")
}

// taskCash is TaskInterface::UseCash / UseBindCash / DeliverBindCash.
func (s *Server) taskCash(p *Player, cash, bind int32, task uint32) {
	why := cashReason{typ: cashTask, id: int64(task)}
	ok := true
	if cash < 0 {
		ok = s.useCash(p, -cash, why)
	}
	if bind < 0 {
		ok = s.useBindCash(p, -bind, why) && ok
	} else if bind > 0 {
		s.addBindCash(p, bind, why, bindFromTask)
	}
	if !ok {
		log.Printf("gogs: role %d quest %d: not enough for cash %d bind cash %d", p.RoleID, task, cash, bind)
		s.count("task.cash_short")
	}
}

// taskTransport is TaskInterface::TransportTo (a teleport, as transport.go).
func (s *Server) taskTransport(p *Player, world int32, x, y, z float32, dir uint8) {
	old := s.world.snap(p)
	if world <= 0 {
		world = old.WorldTid
	}
	if inst := s.instOfKey(old.WorldTid); inst != nil { // instance.go
		if s.homeJump(p, place{world, x, y, z, dir}) { // home_world.go
			s.count("task.transport")
			return
		}
		if world == old.WorldTid || inst.t.mapTid == world {
			world = old.WorldTid
		} else {
			s.instLeaveTo(p, inst, world, x, y, z)
			return
		}
	}
	was := old.WorldTid
	s.validPos(world, x, y, z, func(y float32) { // exclusive.go: PlayerImpl::LongJump
		if s.world.Get(p.RoleID) == p && s.world.snap(p).WorldTid == was {
			s.taskTransported(p, world, x, y, z, dir)
		}
	})
}

func (s *Server) taskTransported(p *Player, world int32, x, y, z float32, dir uint8) {
	old := s.world.snap(p)
	d := s.world.move(p, world, x, y, z, dir)
	log.Printf("gogs: role %d quest teleport world %d -> %d (%.1f, %.1f, %.1f)", p.RoleID, old.WorldTid, world, x, y, z)
	s.sendCmd(p, "object_notify_pos", map[string]any{"x": x, "y": y, "z": z, "dir": dir,
		"inst_id": s.mapTid(world), "reason": notifyTeleport})
	s.applyDiff(p, d, nil)
	if old.WorldTid != world {
		s.npcs.forget(p.RoleID)
	}
	s.refreshNPCs(p)
	s.combatMoved(p)
	if old.WorldTid != world {
		s.regionBeat()
		s.npcFlush()
	}
	s.count("task.transport")
}
