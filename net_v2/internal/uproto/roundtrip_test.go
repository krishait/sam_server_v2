package uproto_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
	"samnet/internal/wdb"
)

type codec interface {
	Decode(r *gnet.Reader) error
	Encode(w *gnet.Writer)
}

func testTableRoundTrip(t *testing.T, dir, table string, skipZeroKey bool, newVal func() codec) int {
	t.Helper()
	td, err := wdb.ReadTable(filepath.Join(dir, table))
	if err != nil {
		t.Fatalf("ReadTable(%s): %v", table, err)
	}
	tested := 0
	for idx, rec := range td.Records {
		if skipZeroKey && len(rec.Key) == 8 && binary.BigEndian.Uint64(rec.Key) == 0 {
			continue
		}
		if skipZeroKey && len(rec.Key) == 4 && binary.BigEndian.Uint32(rec.Key) == 0 {
			continue
		}
		v := newVal()
		r := gnet.NewReader(rec.RawValue)
		if err := v.Decode(r); err != nil {
			t.Fatalf("%s rec[%d] key=%x Decode error: %v (raw len=%d head=%x)", table, idx, rec.Key, err, len(rec.RawValue), rec.RawValue[:min(32, len(rec.RawValue))])
		}
		if r.Remaining() != 0 {
			t.Fatalf("%s rec[%d] key=%x unparsed tail=%d (raw len=%d)", table, idx, rec.Key, r.Remaining(), len(rec.RawValue))
		}
		w := gnet.NewWriter(len(rec.RawValue))
		v.Encode(w)
		if !bytes.Equal(rec.RawValue, w.Bytes()) {
			t.Fatalf("%s rec[%d] key=%x roundtrip mismatch: raw len=%d enc len=%d", table, idx, rec.Key, len(rec.RawValue), w.Len())
		}
		tested++
	}
	return tested
}

func TestDBF1RoundTrip(t *testing.T) {
	dir := `c:\sam\server\export\dbf\dbf1\dbdata`
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("dbf1 not present: %v", err)
	}

	cases := []struct {
		table       string
		skipZeroKey bool
		factory     func() codec
	}{
		{"account", false, func() codec { return &uproto.Account{} }},
		{"base", true, func() codec { return &uproto.RoleBase{} }},
		{"detail", true, func() codec { return &uproto.RoleDetail{} }},
		{"bag", true, func() codec { return &uproto.RoleBag{} }},
		{"task", true, func() codec { return &uproto.RoleTask{} }},
		{"friends", true, func() codec { return &uproto.FriendList{} }},
		{"mailbox", true, func() codec { return &uproto.MailBox{} }},
		{"league", true, func() codec { return &uproto.LeagueInfo{} }},
		{"couple", true, func() codec { return &uproto.CoupleMember{} }},
		{"house", true, func() codec { return &uproto.HouseInfo{} }},
		{"homeinstance", true, func() codec { return &uproto.HomeInstance{} }},
		{"roledel", false, func() codec { return &uproto.RoleDelInfo{} }},
		{"rolerename", false, func() codec { return &uproto.RoleRenameInfo{} }},
		{"tower", false, func() codec { return &uproto.TowerData{} }},
		{"camp", false, func() codec { return &uproto.CampInfo{} }},
		{"spread", false, func() codec { return &uproto.Spread{} }},
		{"auctionrelation", false, func() codec { return &uproto.AuctionRelation{} }},
		{"intimetop", false, func() codec { return &uproto.TopTable{} }},
	}

	totalTested := 0
	for _, tc := range cases {
		n := testTableRoundTrip(t, dir, tc.table, tc.skipZeroKey, tc.factory)
		t.Logf("%-16s: %5d records verified byte-for-byte", tc.table, n)
		totalTested += n
	}
	if totalTested == 0 {
		t.Fatalf("no records tested")
	}
}
