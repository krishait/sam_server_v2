package handler

import (
	"encoding/binary"
	"testing"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

// TestGetInfoForBlood: only the wanted ranks, in their order; players with what
// their copies are made of, robots with profession and gender.
func TestGetInfoForBlood(t *testing.T) {
	h, st := openCrossTestHandler(t)
	seedCrossRole(t, st, []byte("uid_bl"), 70001, "Blood", 0)
	robot := int64(0x1000005)<<32 + 2604
	call := func(ranks ...uint32) uproto.DBGetInfoForBloodRes {
		t.Helper()
		w := binary.LittleEndian.AppendUint32(nil, uint32(len(ranks)))
		for _, r := range ranks {
			w = binary.LittleEndian.AppendUint32(w, r)
		}
		out, err := h.onDBGetInfoForBlood(nil, 0, encodeMsg(&uproto.DBGetInfoForBloodReq{Topid: 8001, OnDbconnect: true, Randomid: w}))
		if err != nil {
			t.Fatal(err)
		}
		var res uproto.DBGetInfoForBloodRes
		if err := decodeMsg(out, &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := call(0); res.Retcode != uproto.ErrDBNotFound {
		t.Errorf("without a ladder: %d", res.Retcode)
	}
	if err := st.WriteTx(func(tx *store.Tx) error {
		return tx.Put("intimetop", uproto.KeyI32(8001), encodeMsg(&uproto.TopTable{Id: 8001, Items: []uproto.TopItem{
			{Roleid: robot, Prof: 4, Gender: 1}, {Roleid: robot + 1<<32, Prof: 2}, {Roleid: 70001, Prof: 3}}}))
	}); err != nil {
		t.Fatal(err)
	}
	res := call(2, 0, 90)
	if res.Retcode != uproto.ErrSuccess || len(res.Infos) != 2 {
		t.Fatalf("%d, %d infos", res.Retcode, len(res.Infos))
	}
	if p := res.Infos[0]; p.Roleid != 70001 || p.Level != 75 || p.Prof != 3 || len(p.RoleName) == 0 {
		t.Errorf("player: %+v", p)
	}
	if r := res.Infos[1]; r.Roleid != robot || r.Prof != 4 || r.Gender != 1 {
		t.Errorf("robot: %+v", r)
	}
}
