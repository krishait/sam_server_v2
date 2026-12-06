package gnet

import (
	"bytes"
	"math"
	"testing"
)

func TestPrimitivesAndCompactUint(t *testing.T) {
	w := NewWriter(128)
	w.Bool(true)
	w.I8(-42)
	w.U8(250)
	w.I16(-12345)
	w.U16(65000)
	w.I32(-123456789)
	w.U32(0xDEADBEEF)
	w.I64(-9876543210123)
	w.U64(0xCAFEBABE12345678)
	w.F32(123.5)
	w.F64(-456.75)
	for _, cu := range []uint32{0, 1, 127, 128, 0x3FFF, 0x4000, 0x1FFFFFFF, 0x20000000, 0xFFFFFFFF} {
		w.CompactUint(cu)
	}
	w.Octets([]byte{1, 2, 3, 4})
	w.String("hello")

	r := NewReader(w.Bytes())
	if !r.Bool() || r.I8() != -42 || r.U8() != 250 || r.I16() != -12345 || r.U16() != 65000 {
		t.Fatalf("mismatch in small primitives")
	}
	if r.I32() != -123456789 || r.U32() != 0xDEADBEEF || r.I64() != -9876543210123 || r.U64() != 0xCAFEBABE12345678 {
		t.Fatalf("mismatch in 32/64 primitives")
	}
	if math.Abs(float64(r.F32()-123.5)) > 1e-6 || math.Abs(r.F64()+456.75) > 1e-9 {
		t.Fatalf("mismatch in floats")
	}
	for _, want := range []uint32{0, 1, 127, 128, 0x3FFF, 0x4000, 0x1FFFFFFF, 0x20000000, 0xFFFFFFFF} {
		if got := r.CompactUint(); got != want {
			t.Fatalf("CompactUint got=%d want=%d", got, want)
		}
	}
	if !bytes.Equal(r.Octets(), []byte{1, 2, 3, 4}) || r.String() != "hello" {
		t.Fatalf("mismatch in octets/string")
	}
	if r.Err() != nil || r.Remaining() != 0 {
		t.Fatalf("unexpected err=%v rem=%d", r.Err(), r.Remaining())
	}
}

func TestFrameAndDBEnvelope(t *testing.T) {
	f := Frame(505, []byte("abc"))
	ptype, payload, used, ok, err := PeekFrame(f, 1024)
	if err != nil || !ok || used != len(f) || ptype != 505 || string(payload) != "abc" {
		t.Fatalf("PeekFrame failed: ptype=%d payload=%q used=%d ok=%v err=%v", ptype, payload, used, ok, err)
	}

	raw := bytes.Repeat([]byte("SAMDB_TEST_"), 20)
	wrapped, err := WrapDBValue(raw, true)
	if err != nil {
		t.Fatal(err)
	}
	unwrapped, comp, err := UnwrapDBValue(wrapped)
	if err != nil || !comp || !bytes.Equal(raw, unwrapped) {
		t.Fatalf("UnwrapDBValue failed: comp=%v err=%v", comp, err)
	}
}
