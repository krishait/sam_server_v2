package gogs

import (
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/gamedata"
)

// TestServantAssist: the skill of a servant in full equipment (1908 of servant
// 1449): hits may call a helper (skill 1954), how often is the first parameter
// of the servant. The helper knows its servant.
func TestServantAssist(t *testing.T) {
	const role = int64(3934)
	s, p, _, _, cast := furyBench(t, role, 0)
	fight := func(param int32) (n int, servant int32) {
		w := (&skillW{}).i64(p.RoleID).u16(1).u16(1908).u8(1).u16(1).i32(1449)
		for i := 0; i < 6; i++ {
			w.i32(param)
		}
		s.combat.link.send(0x2E, w)
		for i := 0; i < 8 && n == 0; i++ {
			cast(23, 0)
			time.Sleep(time.Second)
			s.npcs.mu.Lock()
			for _, o := range s.npcs.summonsOf(role) {
				n, servant = n+1, o.sm.servant
			}
			s.npcs.mu.Unlock()
		}
		return
	}
	if n, _ := fight(0); n != 0 {
		t.Errorf("%d helpers of a servant without parameters", n)
	}
	if n, servant := fight(100000); n == 0 || servant != 1449 {
		t.Errorf("%d helpers, servant %d", n, servant)
	}
}

// TestServantGear: growthhost tells the parameters of the servants, and the
// assist skill when a summoned one wears all four pieces of equipment.
func TestServantGear(t *testing.T) {
	s, got := growServer(t)
	p := growPlayer(s, 1031, 90)
	g := &growBench{t, s, p, got, nil}
	s.growEnter(p)
	const servant = 1449
	c := g.conf("SERVANT_CONFIG", servant)
	assist := uint16(i32of(c, 0x78))
	told := func() (params []int32, helps bool) {
		v, _ := s.servantSkills.Load(p.RoleID)
		b, _ := v.([]byte)
		if len(b) < 4 {
			return
		}
		n := int(binary.LittleEndian.Uint16(b))
		for i := 0; i < n; i++ {
			helps = helps || binary.LittleEndian.Uint16(b[2+3*i:]) == assist
		}
		b = b[2+3*n:]
		for i := 0; i < int(binary.LittleEndian.Uint16(b)); i++ {
			if r := b[2+28*i:]; le32(r, 0) == servant {
				for k := 1; k <= 6; k++ {
					params = append(params, int32(le32(r, 4*k)))
				}
			}
		}
		return
	}
	g.giveAll(g.each("SERVANT_COMMON_CONFIG")[0])
	g.give(i32of(c, 24), 5000)
	g.quiet("player_upgrade_servant", int32(servant))
	g.quiet("player_summon_servant", uint8(1), int32(servant), uint8(0))
	for slot := int32(0); slot < 4; slot++ {
		if params, helps := told(); helps || params != nil {
			t.Errorf("the assist skill with %d pieces: %v", slot, params)
		}
		r := g.rec("SERVANT_EQUIP_ESSENCE", func(r *gamedata.Record) bool { return i32of(r, 60) == 0 && i32of(r, 8) == slot })
		i := g.give(int32(r.ID), 1)
		g.quiet("servant_equip_op", int32(2), int32(servant), slot, uint16(i), int32(0), int32(0))
	}
	params, helps := told()
	t.Logf("assist skill %d, parameters %v", assist, params)
	if !helps || len(params) != 6 || params[0] <= 0 {
		t.Errorf("full equipment: assist %v, parameters %v", helps, params)
	}
	g.quiet("servant_equip_op", int32(3), int32(servant), int32(0), uint16(0), int32(0), int32(0))
	if params, helps := told(); helps || params != nil {
		t.Errorf("a piece taken off: assist %v, parameters %v", helps, params)
	}
}
