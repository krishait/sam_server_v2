package gnet

import (
	"bytes"
	"reflect"
	"testing"
)

func TestCompactUint(t *testing.T) {
	cases := map[uint32][]byte{
		0: {0}, 0x7f: {0x7f}, 0x80: {0x80, 0x80}, 0x3fff: {0xbf, 0xff}, 0x4000: {0xc0, 0, 0x40, 0},
		0x1fffffff: {0xdf, 0xff, 0xff, 0xff}, 0x20000000: {0xe0, 0x20, 0, 0, 0},
	}
	for v, want := range cases {
		var w Writer
		w.CompactUint(v)
		if !bytes.Equal(w.Bytes(), want) {
			t.Errorf("encode %#x = % x, want % x", v, w.Bytes(), want)
		}
		if got := NewReader(want).CompactUint(); got != v {
			t.Errorf("decode % x = %#x, want %#x", want, got, v)
		}
	}
}

func TestAddCashRoundTrip(t *testing.T) {
	a := AddCash{AccountID: []byte("12345"), ClusterID: 1, SN: 7, GoodsType: 1, Cash: 600, Cents: 999, Force: 1, ChannelID: 3,
		OrderID: []byte("bill-1"), RoleID: 1 << 40, PaidTimestamp: 1700000000, Level: 0}
	f := Frame(TypeAddCash, a.Encode())
	pt, p, used, ok, err := PeekFrame(f, 1<<20)
	if err != nil || !ok || used != len(f) || pt != TypeAddCash {
		t.Fatalf("peek: %v %v %d %d", err, ok, used, pt)
	}
	b, err := DecodeAddCash(p)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatalf("round trip: %v\n%+v\n%+v", err, a, b)
	}
	// partial frames wait for more bytes
	for i := 0; i < len(f); i++ {
		if _, _, _, ok, err := PeekFrame(f[:i], 1<<20); ok || err != nil {
			t.Fatalf("partial %d: ok=%v err=%v", i, ok, err)
		}
	}
}

func TestRPCRetcode(t *testing.T) {
	r := NewReader(EncodeRPCRetcode(0x80000005, 556))
	if x := r.U32(); x != 5 {
		t.Fatalf("xid %#x", x)
	}
	if v := r.I32(); v != 556 {
		t.Fatalf("ret %d", v)
	}
}
