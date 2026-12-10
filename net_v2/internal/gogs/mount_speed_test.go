package gogs

import (
	"encoding/binary"
	"math"
	"os"
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
)

// TestMountSpeed: riding adds the MOUNT_STAGE_CONFIG speed of the mount's
// stage to the mount speed in self_get_ext_property, getting off takes it
// away (gs MountBuff + EnhanceMountSpeed).
func TestMountSpeed(t *testing.T) {
	conf, data := os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if conf == "" || data == "" {
		t.Skip("GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	cfg := DefaultConfig()
	cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf = conf, data, os.Getenv("GOGS_GS_EXT")
	s := New(cfg)
	el := s.elements()
	var mount int32
	var speed float32
	_ = el.Each(el.Schema.DataType("MOUNT_CONFIG"), func(r *gamedata.Record) bool {
		if sp := s.mountStageSpeed(int32(r.ID), 1); sp > 0 {
			mount, speed = int32(r.ID), sp
			return false
		}
		return true
	})
	if mount == 0 {
		t.Fatal("no mount with a stage speed")
	}
	t.Logf("mount %d stage 1 speed %v", mount, speed)
	var last float64
	s.bags.out = func(p *Player, pkt []byte) {
		if m := s.spec.Decode(gsproto.S2C, pkt); m.Name == "self_get_ext_property" {
			v, _ := m.Fields.Get("mountSpeed")
			last = v.(float64)
		}
	}
	p := &Player{RoleID: 1010, Prof: 1, Level: 30, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail.MountData = testMountData(mount, mount, [][2]int32{{mount, 1}}, nil)
	s.world.add(p)
	s.world.markReady(p)
	cur := make([]byte, 364)
	binary.LittleEndian.PutUint32(cur[curMountSpeedOff:], math.Float32bits(0.1))
	s.onProps(&skillR{b: (&skillW{}).i64(p.RoleID).u16(0).raw(cur).b})
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.01 }
	want := float64(float32(0.1) + speed)
	if !near(last, want) {
		t.Fatalf("riding on enter: mount speed %v, want %v", last, want)
	}
	s.handleMountCmd(p, "player_mount", gsproto.Obj{{K: "mount_tid", V: int32(0)}, {K: "oper", V: int8(0)}})
	if !near(last, 0.1) {
		t.Fatalf("off: mount speed %v", last)
	}
	s.handleMountCmd(p, "player_mount", gsproto.Obj{{K: "mount_tid", V: mount}, {K: "oper", V: int8(1)}})
	if !near(last, want) {
		t.Fatalf("on again: mount speed %v, want %v", last, want)
	}
}
