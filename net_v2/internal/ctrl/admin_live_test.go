package ctrl

import (
	"testing"

	"samnet/internal/uproto"
)

func TestActiveForbid(t *testing.T) {
	now := int64(1_000_000)
	list := []uproto.RoleForbid{
		{Type: ForbidTalk, CreateTime: int32(now - 100), Time: 50},   // ended
		{Type: ForbidLogin, CreateTime: int32(now - 100), Time: 400}, // 300 s left
	}
	if _, ok := activeForbid(list, ForbidTalk, now); ok {
		t.Fatal("ended mute must not count")
	}
	f, ok := activeForbid(list, ForbidLogin, now)
	if !ok || f.Time != 300 {
		t.Fatalf("login ban: %+v %v", f, ok)
	}
	if ForbidLeft(uproto.RoleForbid{Time: 0, CreateTime: int32(now)}, now) != 0 {
		t.Fatal("zero time is no ban")
	}
}

func TestIPString(t *testing.T) {
	// gate packs 194.163.190.47 big-endian
	u := uint32(194)<<24 | uint32(163)<<16 | uint32(190)<<8 | 47
	v := int32(u)
	if got := ipString(v); got != "194.163.190.47" {
		t.Fatalf("ip: %s", got)
	}
}

func TestAdminAnnounceNeedsGate(t *testing.T) {
	cfg := DefaultConfig()
	s := NewServer(cfg, NewPermissiveAuthChecker())
	if _, err := s.AdminAnnounce("hi", 0, 0); err == nil {
		t.Fatal("expected error without gates")
	}
	if err := s.AdminKick(123); err == nil {
		t.Fatal("expected error for offline role")
	}
}
