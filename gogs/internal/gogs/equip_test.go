package gogs

import (
	"encoding/binary"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// TestEquipPropPacket: self_get_ext_property as gs writes it decodes with
// the client layout.
func TestEquipPropPacket(t *testing.T) {
	cur := make([]byte, 364)
	binary.LittleEndian.PutUint32(cur[0:], 1234)     // max hp
	binary.LittleEndian.PutUint32(cur[0xec:], 77)    // damage low
	binary.LittleEndian.PutUint32(cur[0x15c:], 5150) // attack_resist
	w := extPropPacket(cur, true)
	if len(w.b) != 2+321 {
		t.Fatalf("size %d", len(w.b))
	}
	s := New(DefaultConfig())
	m := s.spec.Decode(gsproto.S2C, w.b)
	if m.Name != "self_get_ext_property" {
		t.Fatalf("decoded as %q", m.Name)
	}
	for k, want := range map[string]int64{"diffTip": 1, "maxHp": 1234, "dmgLow": 77, "attack_resist": 5150} {
		if v, ok := m.Fields.Int(k); !ok || v != want {
			t.Fatalf("%s = %v, want %d (%v)", k, v, want, m.Fields)
		}
	}
}

// TestEquipLocal: without skillhost the equip swap follows the gs checks
// (locations, empty slot, equip_mask) and swaps.
func TestEquipLocal(t *testing.T) {
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" || data == "" {
		t.Skip("GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf = conf, data, os.Getenv("GOGS_GS_EXT")
	s := New(cfg)
	tid, slot := equipCandidate(t, s)
	var got []string
	s.bags.out = func(p *Player, pkt []byte) { got = append(got, s.spec.Decode(gsproto.S2C, pkt).Name) }
	p := &Player{RoleID: 1002, Prof: 3, Gender: 1, Level: 30, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Bag.EquipCapacity = 48
	p.info.Bag.EquipBackpack = []uproto.RoleItem{{Id: tid, Pos: 2, TotalCount: 1, MaxCount: 1, Proctype: procNeedInit}}
	s.world.add(p)
	swap := func(l1, l2 uint8, i1, i2 uint16) {
		got = nil
		d := binary.LittleEndian.AppendUint16(nil, 16)
		d = append(d, l1, l2)
		d = binary.LittleEndian.AppendUint16(d, i1)
		d = binary.LittleEndian.AppendUint16(d, i2)
		s.handleInvCmd(p, "swap_item", d)
	}
	swap(invNormal, invEquipment, 2, uint16(slot))
	if len(got) != 3 || got[0] != "error_message" {
		t.Fatalf("normal bag -> equipment: %v", got)
	}
	swap(invEquipBack, invEquipment, 3, uint16(slot)) // empty slot
	if len(got) != 3 || got[0] != "error_message" {
		t.Fatalf("empty slot: %v", got)
	}
	swap(invEquipBack, invEquipment, 2, uint16((slot+1)%10)) // wrong slot
	if len(got) != 3 || got[0] != "error_message" {
		t.Fatalf("wrong slot: %v", got)
	}
	swap(invEquipment, invEquipBack, uint16(slot), 2)
	// swap_item, self_item_info x2, equipment_info_changed, then both slots
	// unlocked (PlayerController::UnLockInventoryHandler)
	if len(got) != 6 || got[0] != "swap_item" || got[1] != "self_item_info" || got[4] != "unlock_inventory_slot" || got[5] != "unlock_inventory_slot" {
		t.Fatalf("equip: %v", got)
	}
	b := s.bagOf(p)
	if it := b.inv[invEquipment].item(slot); it == nil || it.tid != tid || b.inv[invEquipBack].item(2) != nil || !b.dirty {
		t.Fatalf("bag after equip: %+v", b.inv[invEquipment].slots)
	}
	// taking off: gs refuses (empty backpack slot)
	swap(invEquipment, invEquipBack, uint16(slot), 2)
	if got[0] != "error_message" {
		t.Fatalf("take off: %v", got)
	}
}

// equipCandidate is an equipment template a level 30 female of prof 3 can wear.
func equipCandidate(t *testing.T, s *Server) (int32, int) {
	if m := s.equipMask(10); m != 0 {
		for i := 0; i < 10; i++ {
			if m&(1<<i) != 0 {
				return 10, i
			}
		}
	}
	t.Skip("no equipment template 10 in this data")
	return 0, 0
}

// TestEquipSkillhost: with skillhost (see TestCombatSkillhost; GOGS_GS_BIN
// must be the gs next to its gs.conf and config/) the gs item system
// computes the properties: max HP grows after the equip, the item comes
// back generated (NeedInit) and equipment_info_changed goes out.
func TestEquipSkillhost(t *testing.T) {
	bin, gs := os.Getenv("GOGS_SKILLHOST"), os.Getenv("GOGS_GS_BIN")
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || gs == "" || conf == "" || data == "" {
		t.Skip("GOGS_SKILLHOST / GOGS_GS_BIN / GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	addr := freeAddr(t)
	cmd := exec.Command(bin, "-listen", addr, "-gs", gs)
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
	tid, slot := equipCandidate(t, s)
	var mu sync.Mutex
	got := map[string]int{}
	var props [][]byte
	s.bags.out = func(p *Player, pkt []byte) {
		m := s.spec.Decode(gsproto.S2C, pkt)
		mu.Lock()
		got[m.Name]++
		if m.Name == "self_get_ext_property" {
			props = append(props, pkt)
		}
		mu.Unlock()
	}
	time.Sleep(2 * time.Second) // skillhost loads the gs data
	s.combat.start()
	defer s.combat.close()
	waitFor(t, "skillhost link", s.combat.link.up)
	time.Sleep(200 * time.Millisecond) // a new link registers the players of the world: not this one twice

	p := &Player{RoleID: 1003, Prof: 3, Gender: 1, Level: 30, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 3, Level: 30}
	p.info.Bag.EquipCapacity = 48
	p.info.Bag.EquipBackpack = []uproto.RoleItem{{Id: tid, Pos: 4, TotalCount: 1, MaxCount: 1, Proctype: procNeedInit, Guid: 77},
		{Id: tid, Pos: 5, TotalCount: 1, MaxCount: 1, Proctype: procNeedInit, Guid: 78}}
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	maxHP := func() int32 {
		mu.Lock()
		defer mu.Unlock()
		if len(props) == 0 {
			return 0
		}
		return int32(binary.LittleEndian.Uint32(props[len(props)-1][3:]))
	}
	waitFor(t, "properties on enter", func() bool { return maxHP() > 0 })
	hp0 := maxHP()
	mu.Lock()
	if props[0][2] != 0 {
		t.Fatalf("enter: diff tip %d", props[0][2])
	}
	// base speeds come from the gs PlayerTemplate (prof_data run_speed); 0
	// makes the client run on the spot
	if v, _ := s.spec.Decode(gsproto.S2C, props[0]).Fields.Get("runSpeed"); v == nil || v.(float64) <= 0 {
		t.Fatalf("enter: run speed %v", v)
	}
	mu.Unlock()

	d := binary.LittleEndian.AppendUint16(nil, 16)
	d = append(d, invEquipBack, invEquipment)
	d = binary.LittleEndian.AppendUint16(d, 4)
	d = binary.LittleEndian.AppendUint16(d, uint16(slot))
	s.handleInvCmd(p, "swap_item", d)
	waitFor(t, "properties after equip", func() bool { mu.Lock(); defer mu.Unlock(); return len(props) >= 2 })
	hp1 := maxHP()
	mu.Lock()
	t.Logf("max hp %d -> %d; packets %v", hp0, hp1, got)
	if got["swap_item"] != 1 || got["equipment_info_changed"] != 1 || got["self_item_info"] < 2 || props[1][2] != 1 {
		t.Fatalf("packets %v", got)
	}
	mu.Unlock()
	b := s.bagOf(p)
	b.mu.Lock()
	it := b.inv[invEquipment].item(slot)
	if it == nil || it.tid != tid || it.raw || len(it.data) == 0 || b.inv[invEquipBack].item(4) != nil {
		b.mu.Unlock()
		t.Fatalf("equipment slot %d after equip: %+v", slot, it)
	}
	b.mu.Unlock()
	if hp1 <= hp0 {
		t.Fatalf("max hp did not grow: %d -> %d", hp0, hp1)
	}
	if a, _ := s.combat.actor(p.RoleID); a.maxHP != hp1 {
		t.Fatalf("combat max hp %d, properties %d", a.maxHP, hp1)
	}

	// self_get_property (33) answers with the same values and the diff tip
	s.handleInvCmd(p, "self_get_property", binary.LittleEndian.AppendUint16(nil, 33))
	waitFor(t, "self_get_property", func() bool { mu.Lock(); defer mu.Unlock(); return len(props) >= 3 })
	if maxHP() != hp1 {
		t.Fatalf("self_get_property max hp %d", maxHP())
	}

	// a second one into the same slot: the worn one goes back to the bag
	// (CheckCandDoEquipTransfer + TransferEnhanceAndGem)
	b.mu.Lock()
	first := b.inv[invEquipment].item(slot)
	b.mu.Unlock()
	d = binary.LittleEndian.AppendUint16(nil, 16)
	d = append(d, invEquipBack, invEquipment)
	d = binary.LittleEndian.AppendUint16(d, 5)
	d = binary.LittleEndian.AppendUint16(d, uint16(slot))
	s.handleInvCmd(p, "swap_item", d)
	waitFor(t, "second equip", func() bool { mu.Lock(); defer mu.Unlock(); return len(props) >= 4 })
	b.mu.Lock()
	back, now := b.inv[invEquipBack].item(5), b.inv[invEquipment].item(slot)
	b.mu.Unlock()
	if back == nil || back.guid != first.guid || now == nil || now.guid != 78 || maxHP() != hp1 {
		t.Fatalf("second equip: bag %+v, worn %+v, max hp %d", back, now, maxHP())
	}
	t.Logf("second equip: worn proc %#x, back in bag proc %#x", now.proc, back.proc)

	// re-registration (skillhost reconnect) keeps the equipment properties
	s.combatEnter(p)
	waitFor(t, "properties again", func() bool { mu.Lock(); defer mu.Unlock(); return len(props) >= 5 })
	if maxHP() != hp1 {
		t.Fatalf("after re-registration max hp %d, want %d", maxHP(), hp1)
	}
}
