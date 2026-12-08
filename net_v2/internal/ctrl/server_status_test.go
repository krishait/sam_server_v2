package ctrl

import (
	"testing"

	"samnet/internal/uproto"
)

func TestServerLoad(t *testing.T) {
	cases := []struct {
		online, fake int64
		want         uint8
	}{
		{0, 0, 0}, {10, 0, 0}, {0, 100, 0}, {1, 100, 2}, {50, 100, 100}, {99, 100, 198}, {100, 100, 200}, {500, 100, 200},
		{3, 7, 85}, // 600/7 = 85.7 -> 85
	}
	for _, c := range cases {
		if got := serverLoad(c.online, c.fake); got != c.want {
			t.Errorf("serverLoad(%d, %d) = %d, want %d", c.online, c.fake, got, c.want)
		}
	}
}

func TestOfflineRobotFriendLineAndCount(t *testing.T) {
	h := startSwitchHarness(t, 1)
	const roleID int64 = 0x60011
	ccPutOnline(h, roleID, []byte("acc_robot_fl"), 7011, 1)
	o, _ := h.srv.roles.GetOnline(roleID)
	if got := h.srv.friendLine(o); got != 1 {
		t.Fatalf("friend line before hosting = %d", got)
	}
	if n := h.srv.robotCount(); n != 0 {
		t.Fatalf("robots = %d", n)
	}
	_ = h.gs[1].SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonCmdOfflineRobot, P1_64: roleID, P2_64: 0})
	waitUntil(t, "robot flag", func() bool { return h.srv.isRobotRole(roleID) })
	if got := h.srv.friendLine(o); got != -1 {
		t.Fatalf("friend line of a robot = %d", got)
	}
	fi := uproto.FriendInfo{Roleid: roleID}
	h.srv.social.enrichFriendInfo(&fi)
	if fi.Blonline != 1 || fi.LineId != -1 {
		t.Fatalf("friend info of a robot = %+v", fi)
	}
	if n := h.srv.robotCount(); n != 1 {
		t.Fatalf("robots = %d", n)
	}
	if st := h.srv.AdminServices(); st["robots"] != 1 {
		t.Fatalf("admin services = %v", st)
	}
}
