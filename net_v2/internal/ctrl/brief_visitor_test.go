package ctrl

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"samnet/internal/uproto"
)

// TestBriefInfoAndVisitorMessage: GetPlayerBriefInfo (133) is answered with
// 134, and a visitor message (HomeSetVisitorMessage) is stored and the fresh
// board goes back to the writer (DBHomeVisitorMessageSet::DoResponse).
func TestBriefInfoAndVisitorMessage(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	var roles []int64
	for i := 0; i < 2; i++ {
		aid := []byte(fmt.Sprintf("uid_brief%d", i))
		rid := int64(640001 + i)
		seedCrossTestPlayer(t, ds.st, aid, rid, fmt.Sprintf("Brief%d", i), 2)
		loginTestPlayer(t, ds, aid, rid, uint32(9500+i), nil, nil)
		roles = append(roles, rid)
	}
	owner, guest := roles[0], roles[1]

	_ = ds.gate.pc.SendProto(typeGetPlayerBriefInfo, &getPlayerBriefInfo{Roleid: guest, UclientSid: 9501,
		PlayerList: []int64{owner, 999999999}, Reason: 3})
	fr := waitProtoMatching(t, ds.gate, typeGetPlayerBriefInfoRe, nil)
	var re getPlayerBriefInfoRe
	if err := decodeProto(fr.payload, &re); err != nil {
		t.Fatal(err)
	}
	if re.Roleid != guest || re.UclientSid != 9501 || re.Reason != 3 || len(re.PlayerList) != 1 ||
		re.PlayerList[0].Roleid != owner || string(re.PlayerList[0].Name) == "" {
		t.Fatalf("GetPlayerBriefInfo_Re = %+v", re)
	}

	hm := ds.ctrl.ext.house
	// wait for the DB-connect load, which replaces the house map
	deadline := time.Now().Add(4 * time.Second)
	for {
		hm.mu.Lock()
		loaded := hm.loaded
		hm.mu.Unlock()
		if loaded || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	hm.mu.Lock()
	hm.loaded = true
	hm.houses[houseKey{55, 3}] = uproto.HouseInfo{Id: 3, Statu: 2, OwnerId: owner, Access: 0x1f}
	hm.mu.Unlock()
	_ = ds.gate.pc.SendProto(uproto.TypeHomeSetVisitorMessage, &uproto.HomeSetVisitorMessage{OwnerId: owner, VisitorId: guest,
		Content: uproto.EncodeUTF16LE("hi")})
	fr = waitProtoMatching(t, ds.gate, uproto.TypeHomeGetVisitorMessageRe, nil)
	var vm uproto.HomeGetVisitorMessageRe
	if err := decodeProto(fr.payload, &vm); err != nil {
		t.Fatal(err)
	}
	if vm.UclientSid != 9501 || len(vm.MessageVector) != 1 || vm.MessageVector[0].Roleid != guest {
		t.Fatalf("visitor board = %+v", vm)
	}

	// the owner writes on his own sign; for the client 1 is success, 0 a failure
	for data, want := range map[string]int8{"welcome": 1, strings.Repeat("a", 101): 0} {
		_ = ds.gate.pc.SendProto(uproto.TypeHomeAnnouncementUpdate, &uproto.HomeAnnouncementUpdate{Roleid: owner, Data: uproto.EncodeUTF16LE(data)})
		fr = waitProtoMatching(t, ds.gate, uproto.TypeHomeAnnouncementUpdateRe, nil)
		var ar uproto.HomeAnnouncementUpdateRe
		if err := decodeProto(fr.payload, &ar); err != nil || ar.UclientSid != 9500 || ar.Retcode != want {
			t.Fatalf("sign with %d letters: %+v %v, want %d", len(data), ar, err, want)
		}
	}
	hm.mu.Lock()
	sign := hm.houses[houseKey{55, 3}].Announcement
	hm.mu.Unlock()
	if uproto.DecodeUTF16LE(sign) != "welcome" {
		t.Fatalf("sign %q", sign)
	}
}
