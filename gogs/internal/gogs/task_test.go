package gogs

import (
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestTaskNotifySize: task_notify must be the command and 5 bytes (gs
// task_notify_base::get_size), else ErrorCommand(3).
func TestTaskNotifySize(t *testing.T) {
	s := New(DefaultConfig())
	var l pktLog
	l.hook(s)
	p := &Player{RoleID: 7, info: &roleData{}, visible: map[int64]bool{}}
	s.world.add(p)
	if !s.handleTaskCmd(p, "task_notify", []byte{55, 0, 1, 2}) {
		t.Fatal("not handled")
	}
	if l.count("error_message") != 1 {
		t.Fatalf("short task_notify: no error_message")
	}
	if s.handleTaskCmd(p, "other", nil) {
		t.Fatal("other command taken")
	}
}

// TestTaskActions: 0x90 actions change the bag and send the gs packets;
// data is kept for the save, which only happens with save_tasks.
func TestTaskActions(t *testing.T) {
	s := New(DefaultConfig())
	var l pktLog
	l.hook(s)
	p := &Player{RoleID: 9, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, Money: 100, NormalBackpack: []uproto.RoleItem{{Id: 500, Pos: 3, TotalCount: 4, MaxCount: 10}}}
	s.world.add(p)
	st := s.taskSt()
	st.roles[9] = &roleTasks{status: 1}
	w := &skillW{}
	w.i64(9).u16(4)
	w.u8(tactMoney).i64(50).u32(7)
	w.u8(tactMoney).i64(-30).u32(7)
	w.u8(tactTakeItem).u32(500).u32(3).u32(7)
	w.u8(tactData).u32(3).raw([]byte{1, 2, 3})
	s.onTaskActions(&skillR{b: w.b})
	b := s.bagOf(p)
	if b.money != 120 {
		t.Fatalf("money %d", b.money)
	}
	if it := b.inv[invNormal].item(3); it == nil || it.count != 1 {
		t.Fatalf("item %+v", it)
	}
	m, _, ok := l.find("deliver_money")
	if !ok {
		t.Fatal("no deliver_money")
	}
	wantInts(t, "deliver_money", m, map[string]int64{"amount": 50, "curMoney": 150, "reason": 4})
	m, _, ok = l.find("spend_money")
	if !ok {
		t.Fatal("no spend_money")
	}
	wantInts(t, "spend_money", m, map[string]int64{"cost": 30})
	m, _, ok = l.find("player_drop_item")
	if !ok {
		t.Fatal("no player_drop_item")
	}
	wantInts(t, "player_drop_item", m, map[string]int64{"where": 0, "index": 3, "count": 3, "tid": 500, "drop_type": 2, "drop_param": 7})
	var v roleData
	s.taskSave(p, &v)
	if v.DataMask&0x02 != 0 {
		t.Fatal("saved without save_tasks")
	}
	s.cfg.SaveTasks = true
	s.taskSave(p, &v)
	if v.DataMask&0x02 == 0 || len(v.Task.TaskData) != 3 {
		t.Fatalf("not saved: mask %x data %v", v.DataMask, v.Task.TaskData)
	}
}

// TestTaskSkillhost: a new role's quests load in skillhost (libtask), the
// enter-world quests come, task_data answers get_all_data, heartbeats run.
func TestTaskSkillhost(t *testing.T) {
	bin, gs := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN")
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || conf == "" || data == "" {
		t.Skip("GOGS_SKILLHOST / GOGS_GS_BIN / GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	addr := freeAddr(t)
	args := []string{"-listen", addr, "-gs", gs}
	if os.Getenv("GOGS_SKILLHOST_V") != "" {
		args = append(args, "-v")
	}
	cmd := exec.Command(bin, args...)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.SkillHost = conf, data, os.Getenv("GOGS_GS_EXT"), addr
	s := New(cfg)
	if s.combat == nil {
		t.Fatal("combat off")
	}
	var l pktLog
	l.hook(s)
	var mu sync.Mutex
	var s2c []*gsproto.Msg
	orig := s.combat.link.onEv
	s.combat.link.onEv = func(e skillEvent) {
		if e.op == 0x82 {
			r := &skillR{b: e.body}
			r.u8()
			r.i64()
			m := s.spec.Decode(gsproto.S2C, r.bytes(int(r.u32())))
			mu.Lock()
			s2c = append(s2c, m)
			mu.Unlock()
		}
		orig(e)
	}
	got := func(name string) *gsproto.Msg {
		mu.Lock()
		defer mu.Unlock()
		for _, m := range s2c {
			if m.Name == name {
				return m
			}
		}
		return nil
	}
	time.Sleep(3 * time.Second) // skillhost loads the gs data and the quests
	s.combat.start()
	defer s.combat.close()
	defer s.stopTaskBeat()
	waitFor(t, "skillhost link", s.combat.link.up)

	p := &Player{RoleID: 1005, Prof: 1, Level: 1, WorldTid: 1, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 1}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	p.info.CreateTime = int32(time.Now().Unix())
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	waitFor(t, "quests loaded", func() bool {
		return s.Stats()["task.loaded"] > 0 || s.Stats()["task.bad_data"] > 0 || s.Stats()["task.no_quests"] > 0
	})
	if s.Stats()["task.loaded"] == 0 {
		t.Fatalf("quests not loaded: %v", s.Stats())
	}
	time.Sleep(3 * time.Second) // enter world + heartbeats
	s.taskAllData(p, []byte{8, 0, 1, 1, 1})
	waitFor(t, "task_data", func() bool { return got("task_data") != nil })
	td := got("task_data")
	n, _ := td.Fields.Int("num")
	if v, ok := td.Fields.Get("infoTask"); ok {
		var ids []int64
		for _, e := range v.([]any) {
			if o, ok := e.(gsproto.Obj); ok && len(ids) < 40 {
				if in, ok := o.Get("infoTask"); ok {
					if io, ok := in.(gsproto.Obj); ok {
						id, _ := io.Int("taskTID")
						ids = append(ids, id)
					}
				}
			}
		}
		t.Logf("first active quests %v", ids)
	}
	st := s.taskSt()
	st.mu.Lock()
	size := len(st.roles[1005].data)
	st.mu.Unlock()
	t.Logf("task_data: %d active quests; quest data %d bytes; var data packets %d; stats %v", n, size, func() int {
		mu.Lock()
		defer mu.Unlock()
		c := 0
		for _, m := range s2c {
			if m.Name == "task_var_data" {
				c++
			}
		}
		return c
	}(), s.Stats())
	if s.Stats()["task.data"] == 0 {
		t.Fatal("no quest data came back")
	}

	// npc_service.go: greet a service NPC of world 2, then ask it for a quest
	// and hand one in (the events reach libtask; whether the quest is given
	// depends on its conditions)
	ns := s.npcs
	ns.mu.Lock()
	var npc *NPC
	for _, o := range ns.world(2).npcs {
		if o.Service {
			npc = o
			break
		}
	}
	var nid int64
	var nx, ny, nz float32
	if npc != nil {
		nid, nx, ny, nz = npc.ID, npc.X, npc.Y, npc.Z
	}
	ns.mu.Unlock()
	if npc == nil {
		t.Fatal("no service NPC in world 2")
	}
	hello := newPkt(5).i64(nid).b
	s.handleServiceCmd(p, "service_hello", hello)
	if s.Stats()["service.hello"] != 0 {
		t.Fatalf("greeted from another world")
	}
	s.world.mu.Lock()
	p.WorldTid, p.X, p.Y, p.Z = 2, nx+2, ny, nz
	s.world.mu.Unlock()
	s.handleServiceCmd(p, "service_hello", hello)
	if s.Stats()["service.hello"] != 1 {
		t.Fatalf("no greeting: %v", s.Stats())
	}
	out := newPkt(7).i32(serviceTaskOut).u32(13).u8(0).u32(253).i32(0).i32(0).b
	s.handleServiceCmd(p, "service_serve", out)
	in := newPkt(7).i32(serviceTaskIn).u32(8).u32(253).i32(0).b
	s.handleServiceCmd(p, "service_serve", in)
	time.Sleep(time.Second)
	if s.Stats()["service.task_out"] != 1 || s.Stats()["service.task_in"] != 1 {
		t.Fatalf("services: %v", s.Stats())
	}
	t.Logf("after NPC services: %v", s.Stats())
}
