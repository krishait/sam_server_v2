package gogs

import (
	"encoding/binary"
	"math"
	"testing"

	"samnet/internal/gsproto"
)

// The host learns its own death only from player_be_killed (client
// HOST_DIED); player_dead (PLAYER_DIED) is for other players. Without it the
// client never sets the dead state and closes the revive window at once.
func TestDeathPacket(t *testing.T) {
	s := New(DefaultConfig())
	b, err := s.spec.Encode(gsproto.S2C, "player_be_killed", map[string]any{"idKiller": int64(5), "x": float32(1),
		"y": float32(2), "z": float32(3), "autoRevive": 0})
	if err != nil || binary.LittleEndian.Uint16(b) != 23 || len(b) != 2+8+12+1 {
		t.Fatalf("player_be_killed % x, %v", b, err)
	}
}

// gs PlayerController::CommandHandler checks cast_instant_skill size as
// 21 + 8 * target_count (offset 19), not param.
func TestInstantSkillTargets(t *testing.T) {
	s := New(DefaultConfig())
	b := binary.LittleEndian.AppendUint16(nil, 292)
	b = binary.LittleEndian.AppendUint32(b, 1234)
	for i := 0; i < 3; i++ {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(1))
	}
	b = append(b, 0, 1, 3) // force_attack, target_count 1, param 3
	b = binary.LittleEndian.AppendUint64(b, 77)
	m := s.spec.Decode(gsproto.C2S, b)
	v, _ := m.Fields.Get("targets")
	if ids := idList(v); m.Name != "cast_instant_skill" || len(ids) != 1 || ids[0] != 77 {
		t.Fatalf("decoded %s %v", m.Name, m.Fields)
	}
}
