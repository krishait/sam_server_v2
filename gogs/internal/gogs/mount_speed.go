package gogs

// Mount speed in the player properties.
//
// gs PlayerImpl::DoMount makes a MountBuff with speed[0] = MOUNT_STAGE_CONFIG
// speed of the mount's stage (MOUNT_CONFIG stages[level-1].stage_id, level
// at least 1); MountBuff::OnAttach -> ObjectInterface::EnhanceMountSpeed adds
// it to the enhanced mount speed (active_prop +0x524) and the properties are
// rebuilt, OnDetach takes it away. The base mount speed of a profession is
// only 0.1, so without this the client rides on the spot. The mount is kept
// by gogs (mount.go), so gogs adds the speed to extend_prop mount_speed
// (+220) of the properties skillhost sends, and sends them again when the
// player gets on or off.

import (
	"encoding/binary"
	"math"
)

const curMountSpeedOff = 220 // extend_prop mount_speed

// mountStageSpeed is the MountBuff speed of mount id at level (0 = none).
func (s *Server) mountStageSpeed(id, level int32) float32 {
	el := s.elements()
	if el == nil || id <= 0 {
		return 0
	}
	if level <= 0 {
		level = 1 // PlayerMount::MountLevel <= 0 -> 1
	}
	if level > 20 {
		return 0
	}
	mc, err := el.Get(el.Schema.DataType("MOUNT_CONFIG"), uint32(id))
	if err != nil || mc == nil || 148+8*int(level) > len(mc.Raw) {
		return 0
	}
	stage := binary.LittleEndian.Uint32(mc.Raw[148+8*int(level-1):])
	sc, err := el.Get(el.Schema.DataType("MOUNT_STAGE_CONFIG"), stage)
	if err != nil || sc == nil || len(sc.Raw) < 12 {
		return 0
	}
	return math.Float32frombits(binary.LittleEndian.Uint32(sc.Raw[8:]))
}

// mountProps keeps the properties skillhost sent for the role and returns a
// copy with the mount speed of the mount ridden now.
func (s *Server) mountProps(p *Player, cur []byte) []byte {
	m := s.mountOf(p)
	s.mounts.mu.Lock()
	m.cur = append(m.cur[:0], cur...)
	id, lvl := m.id, m.level
	s.mounts.mu.Unlock()
	out := append([]byte(nil), cur...)
	if sp := s.mountStageSpeed(id, lvl); sp != 0 && len(out) >= curMountSpeedOff+4 {
		v := math.Float32frombits(binary.LittleEndian.Uint32(out[curMountSpeedOff:])) + sp
		binary.LittleEndian.PutUint32(out[curMountSpeedOff:], math.Float32bits(v))
	}
	return out
}

// mountResendProps sends the kept properties again after getting on or off.
func (s *Server) mountResendProps(p *Player) {
	m := s.mountOf(p)
	s.mounts.mu.Lock()
	cur := append([]byte(nil), m.cur...)
	s.mounts.mu.Unlock()
	if len(cur) < 364 {
		return
	}
	s.invSend(p, extPropPacket(s.mountProps(p, cur), false))
}
