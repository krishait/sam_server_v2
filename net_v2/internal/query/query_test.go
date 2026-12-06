package query

import (
	"os"
	"testing"

	"samnet/internal/uproto"
)

type fakeSession struct {
	sent []struct {
		ptype uint32
		body  []byte
	}
}

func (f *fakeSession) ID() uint64   { return 1 }
func (f *fakeSession) Peer() string { return "test" }
func (f *fakeSession) Close()       {}
func (f *fakeSession) Send(ptype uint32, payload []byte) error {
	cp := append([]byte(nil), payload...)
	f.sent = append(f.sent, struct {
		ptype uint32
		body  []byte
	}{ptype: ptype, body: cp})
	return nil
}

func TestLoadNameEssence(t *testing.T) {
	p := `c:\sam\server\data\server1\net\query\data_name_essence.bytes`
	if _, err := os.Stat(p); err != nil {
		t.Skip("data_name_essence.bytes not present")
	}
	m, err := LoadNameEssence(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(m) < 5000 {
		t.Fatalf("expected >5000 items, got %d", len(m))
	}
	if m[1] != "gm Necklace" {
		t.Fatalf("expected item[1]=%q, got %q", "gm Necklace", m[1])
	}
	t.Logf("Loaded %d item names from data_name_essence.bytes", len(m))
}

func TestQueryEngineAndHandler(t *testing.T) {
	eng := NewEngine(18)
	eng.SetItemNames(map[uint32]string{
		100: "Dragon Sword",
		200: "Magic Bow",
		300: "Dragon Shield",
	})
	h := NewHandler(eng)
	sess := &fakeSession{}

	initPkt := uproto.QueryAuctionListRe{
		NextAuctionId: 0,
		AuctionList: []uproto.AuctionDetail{
			{Info: uproto.AuctionInfo{AuctionId: 1, Roleid: 1001, ItemId: 100, Price: 500, RoleName: uproto.EncodeUTF16LE("Alice")}},
			{Info: uproto.AuctionInfo{AuctionId: 2, Roleid: 1002, ItemId: 200, Price: 200, RoleName: uproto.EncodeUTF16LE("Bob")}},
		},
	}
	if err := h.HandleProtocol(sess, uproto.TypeQueryAuctionListRe, encodeMsg(&initPkt)); err != nil {
		t.Fatal(err)
	}
	// Open a 3rd auction + close #2
	if err := h.HandleProtocol(sess, uproto.TypeQueryAuctionOpen, encodeMsg(&uproto.QueryAuctionOpen{
		AuctionDetail: uproto.AuctionDetail{Info: uproto.AuctionInfo{AuctionId: 3, Roleid: 1003, ItemId: 300, Price: 150, RoleName: uproto.EncodeUTF16LE("Charlie")}},
	})); err != nil {
		t.Fatal(err)
	}
	if err := h.HandleProtocol(sess, uproto.TypeQueryAuctionClose, encodeMsg(&uproto.QueryAuctionClose{
		AuctionDetail: uproto.AuctionDetail{Info: uproto.AuctionInfo{AuctionId: 2}},
	})); err != nil {
		t.Fatal(err)
	}

	// Name search for "Dragon", price ascending -> [3 (150), 1 (500)]
	q := uproto.QueryAuctionListWithFilters{
		Roleid:           999,
		UclientSid:       7,
		Begin:            0,
		FilterMask:       0x01,
		FilterNamesubstr: uproto.EncodeUTF16LE("Dragon"),
		SortType:         uproto.AuctionSortType{PriceSort: 1},
	}
	if err := h.HandleProtocol(sess, uproto.TypeQueryAuctionListWithFilters, encodeMsg(&q)); err != nil {
		t.Fatal(err)
	}
	if len(sess.sent) != 1 || sess.sent[0].ptype != uproto.TypeAuctionListRe {
		t.Fatalf("expected AuctionListRe, got %+v", sess.sent)
	}
	var out uproto.AuctionListRe
	if err := decodeMsg(sess.sent[0].body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Total != 2 || len(out.Ids) != 2 || out.Ids[0] != 3 || out.Ids[1] != 1 {
		t.Fatalf("unexpected sorted ids: %+v", out)
	}

	// Ban seller 1003 via role limit -> only #1 remains
	if err := h.HandleProtocol(sess, uproto.TypeQueryAuctionRoleLimitList, encodeMsg(&uproto.QueryAuctionRoleLimitList{
		RoleList: []int64{1003},
		OpType:   1,
	})); err != nil {
		t.Fatal(err)
	}
	if err := h.HandleProtocol(sess, uproto.TypeQueryAuctionListWithFilters, encodeMsg(&q)); err != nil {
		t.Fatal(err)
	}
	var out2 uproto.AuctionListRe
	_ = decodeMsg(sess.sent[1].body, &out2)
	if out2.Total != 1 || len(out2.Ids) != 1 || out2.Ids[0] != 1 {
		t.Fatalf("expected only auction 1 after limit, got %+v", out2)
	}

	// Seller search (filter_mask & 0x80) for "Ali" -> role 1001
	qs := uproto.QueryAuctionListWithFilters{
		Roleid:           999,
		UclientSid:       8,
		FilterMask:       0x80,
		FilterNamesubstr: uproto.EncodeUTF16LE("Ali"),
	}
	if err := h.HandleProtocol(sess, uproto.TypeQueryAuctionListWithFilters, encodeMsg(&qs)); err != nil {
		t.Fatal(err)
	}
	if sess.sent[2].ptype != uproto.TypeAuctionRoleListRe {
		t.Fatalf("expected TypeAuctionRoleListRe, got %d", sess.sent[2].ptype)
	}
	var roleOut uproto.AuctionRoleListRe
	_ = decodeMsg(sess.sent[2].body, &roleOut)
	if len(roleOut.Ids) != 1 || roleOut.Ids[0] != 1001 {
		t.Fatalf("expected seller 1001, got %+v", roleOut)
	}
}
