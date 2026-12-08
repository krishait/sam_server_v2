package handler

import (
	"testing"

	"samnet/internal/uproto"
)

// Robots of the pvp ladder have no role record; the original gamedb still
// answers retcode 0 (empty info), otherwise the gs fails the fight with -1.
func TestGetInfoForPVPLadderRobotAndPlayer(t *testing.T) {
	h, st := openCrossTestHandler(t)
	seedCrossRole(t, st, []byte("uid_pl"), 70001, "Ladder", 0)

	call := func(id int64) uproto.GetInfoForPVPLadderRes {
		out, err := h.onGetInfoForPVPLadder(nil, 0, encodeMsg(&uproto.GetInfoForPVPLadderReq{Roleid: id}))
		if err != nil {
			t.Fatal(err)
		}
		var res uproto.GetInfoForPVPLadderRes
		if err := decodeMsg(out, &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	robot := call(int64(0x1000005)<<32 + 2604)
	if robot.Retcode != uproto.ErrSuccess || robot.Value.Roleid != 0 {
		t.Fatalf("robot: %+v", robot)
	}
	pl := call(70001)
	if pl.Retcode != uproto.ErrSuccess || pl.Value.Roleid != 70001 || pl.Value.Level != 75 || pl.Value.Prof != 3 {
		t.Fatalf("player: ret=%d id=%d lv=%d", pl.Retcode, pl.Value.Roleid, pl.Value.Level)
	}
}
