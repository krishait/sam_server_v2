package gogs

import (
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

type gateMsg struct {
	role int64
	m    *gsproto.Msg
}

// testGateCollect: a gate that keeps every S2C the line sends.
func testGateCollect(t *testing.T, s *Server) func() []gateMsg {
	t.Helper()
	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
	l := newLink("gate", "", nil, nil)
	l.conn = c1
	l.up.Store(true)
	s.gates = []*link{l}
	var mu sync.Mutex
	var got []gateMsg
	go func() {
		var buf []byte
		tmp := make([]byte, 65536)
		for {
			n, err := c2.Read(tmp)
			if err != nil {
				return
			}
			buf = append(buf, tmp[:n]...)
			for {
				typeID, payload, used, ok, err := gnet.PeekFrame(buf, maxFrame)
				if err != nil || !ok {
					break
				}
				buf = buf[used:]
				if typeID != uproto.TypeS2CLineData {
					continue
				}
				var m uproto.C2SLineData
				if m.Decode(gnet.NewReader(payload)) != nil {
					continue
				}
				mu.Lock()
				got = append(got, gateMsg{m.Roleid, s.spec.Decode(gsproto.S2C, m.Data)})
				mu.Unlock()
			}
		}
	}()
	return func() []gateMsg {
		mu.Lock()
		defer mu.Unlock()
		out := got
		got = nil
		return out
	}
}

// TestSneakSkillhost: buff 52 (filter Invisible) hides the player from the
// others, also from one who comes into view later; the end of sneak shows it
// again. Buff 357 (filter SetFloat) puts it in the air for everyone around.
func TestSneakSkillhost(t *testing.T) {
	s := startSkillhostTest(t, nil, nil)
	take := testGateCollect(t, s)
	mk := func(id int64, x float32) *Player {
		p := &Player{RoleID: id, Prof: 1, Level: 60, WorldTid: 2, X: x, Z: 100, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60, Branch: 1}
		s.world.add(p)
		d, _ := s.world.markReady(p)
		s.applyDiff(p, d, nil)
		s.combatEnter(p)
		return p
	}
	type pkt struct {
		to   int64
		name string
		id   int64
	}
	var all []pkt
	collect := func() {
		for _, g := range take() {
			id := int64(-1)
			for _, k := range []string{"idObj", "idObject", "playerId", "id"} {
				if v, ok := g.m.Fields.Int(k); ok {
					id = v
					break
				}
			}
			if g.m.Name == "player_enter_slice" {
				if info, ok := g.m.Fields.Get("info"); ok {
					if o, ok := info.(gsproto.Obj); ok {
						id, _ = o.Int("cid")
					}
				}
			}
			all = append(all, pkt{g.role, g.m.Name, id})
		}
	}
	has := func(to int64, name string, id int64) bool {
		for _, p := range all {
			if p.to == to && p.name == name && p.id == id {
				return true
			}
		}
		return false
	}
	waitPkt := func(what string, to int64, name string, id int64) {
		t.Helper()
		waitFor(t, what, func() bool { collect(); return has(to, name, id) })
	}
	a, b := mk(3401, 100), mk(3402, 105)
	time.Sleep(300 * time.Millisecond)
	collect()
	if !has(b.RoleID, "player_enter_slice", a.RoleID) {
		t.Logf("packets %+v", all)
		t.Fatal("players do not see each other")
	}
	all = nil
	s.combat.link.send(0x15, (&skillW{}).i64(a.RoleID).u16(52))
	waitPkt("object_disappear to b", b.RoleID, "object_disappear", a.RoleID)
	waitPkt("object_sneak to a", a.RoleID, "object_sneak", a.RoleID)
	if !s.world.isSneak(a) || s.modeOf(a.RoleID)&modeSneak == 0 || len(s.world.watchers(a)) != 0 {
		t.Fatal("sneak state not kept")
	}
	// a third player comes: a sees it, it does not see a
	all = nil
	c := mk(3403, 103)
	waitPkt("a sees c", a.RoleID, "player_enter_slice", c.RoleID)
	time.Sleep(200 * time.Millisecond)
	collect()
	if has(c.RoleID, "player_enter_slice", a.RoleID) {
		t.Fatal("c sees the sneaking player")
	}
	if !has(c.RoleID, "player_enter_slice", b.RoleID) {
		t.Fatal("c does not see b")
	}
	// a moves: nobody gets it
	all = nil
	d := s.world.move(a, 2, 101, 0, 100, 0)
	s.applyDiff(a, d, map[string]any{"id": a.RoleID, "x": float32(101), "y": float32(0), "z": float32(100), "flags": uint8(0), "use_time": uint16(0), "speed": uint16(0), "face_dir": uint8(0)})
	time.Sleep(200 * time.Millisecond)
	collect()
	for _, p := range all {
		if p.name == "object_move" {
			t.Fatalf("sneaking move sent to %d", p.to)
		}
	}
	// sneak ends (Invisible::UndoEffect -> Sneak(false)): shown again
	all = nil
	s.onObjMode(&skillR{b: (&skillW{}).i64(a.RoleID).u8(1).u8(0).b})
	waitPkt("b sees a again", b.RoleID, "player_enter_slice", a.RoleID)
	waitPkt("c sees a", c.RoleID, "player_enter_slice", a.RoleID)
	waitPkt("object_sneak off to a", a.RoleID, "object_sneak", a.RoleID)
	if s.world.isSneak(a) || len(s.world.watchers(a)) != 2 {
		t.Fatal("still sneaking")
	}
	// float
	all = nil
	s.combat.link.send(0x15, (&skillW{}).i64(b.RoleID).u16(357))
	waitPkt("float to b", b.RoleID, "player_enter_spec_state", b.RoleID)
	waitPkt("float to a", a.RoleID, "player_enter_spec_state", b.RoleID)
	if s.modeOf(b.RoleID)&modeFloat == 0 {
		t.Fatal("float not in the state")
	}
	is, _ := s.playerInfo(b)["infoState"].(map[string]any)
	st, _ := is["state"].(uint64)
	if st&modeFloat == 0 {
		t.Fatalf("player_info state %x without float", st)
	}
}

// TestSneakSurveySkillhost: logs what the buffs with the Invisible and
// SetFloat filters send (SNEAK_SURVEY=1).
func TestSneakSurveySkillhost(t *testing.T) {
	if os.Getenv("SNEAK_SURVEY") == "" {
		t.Skip("SNEAK_SURVEY not set")
	}
	s := startSkillhostTest(t, nil, nil)
	take := testGateCollect(t, s)
	mk := func(id int64, x float32) *Player {
		p := &Player{RoleID: id, Prof: 1, Level: 60, WorldTid: 2, X: x, Z: 100, info: &roleData{}, visible: map[int64]bool{}}
		p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 60, Branch: 1}
		s.world.add(p)
		s.world.markReady(p)
		s.combatEnter(p)
		return p
	}
	a, b := mk(3401, 100), mk(3402, 105)
	_ = b
	time.Sleep(500 * time.Millisecond)
	take()
	for _, buff := range []int{52, 60, 116, 121, 6, 17, 357, 387, 389, 396, 475, 619} {
		s.combat.link.send(0x15, (&skillW{}).i64(a.RoleID).u16(uint16(buff)))
		time.Sleep(time.Second)
		for _, g := range take() {
			if g.m.Name == "object_buff_notify" || g.m.Name == "task_var_data" || g.m.Name == "self_get_ext_property" || g.m.Name == "player_get_ext_property" {
				continue
			}
			t.Logf("buff %d: to %d %s %v", buff, g.role, g.m.Name, g.m.Fields)
		}
		t.Logf("sneak %v mode %x", s.world.isSneak(a), s.modeOf(a.RoleID))
	}
	time.Sleep(3 * time.Second)
	for _, g := range take() {
		if g.m.Name == "object_buff_notify" || g.m.Name == "task_var_data" || g.m.Name == "self_get_ext_property" || g.m.Name == "player_get_ext_property" {
			continue
		}
		t.Logf("later: to %d %s %v", g.role, g.m.Name, g.m.Fields)
	}
	t.Logf("sneak %v mode %x", s.world.isSneak(a), s.modeOf(a.RoleID))
}
