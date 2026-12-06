package gate

import (
	"bytes"
	"encoding/hex"
	"math/rand"
	"testing"
)

func TestHMACMD5AndARCFour(t *testing.T) {
	// RFC 2104 known vector: key = 16 bytes of 0x0b, data = "Hi There" -> 9294727a3638bb1c13f48ef8158bfc9d
	key := bytes.Repeat([]byte{0x0b}, 16)
	got := HMACMD5(key, []byte("Hi There"))
	want, _ := hex.DecodeString("9294727a3638bb1c13f48ef8158bfc9d")
	if !bytes.Equal(got, want) {
		t.Fatalf("HMACMD5 mismatch: got %x want %x", got, want)
	}

	// Empty key HMAC-MD5 (used in CommonResponse login!)
	gotEmpty := HMACMD5(nil, []byte{1, 2, 3, 4})
	if len(gotEmpty) != 16 {
		t.Fatalf("expected 16 bytes, got %d", len(gotEmpty))
	}

	// ARCFour RFC 6229 / classic vector: Key = "Key", Plaintext = "Plaintext" -> BBF316E8D940AF0AD3
	rc, err := NewARCFour([]byte("Key"))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, len("Plaintext"))
	rc.XORKeyStream(out, []byte("Plaintext"))
	wantRC4, _ := hex.DecodeString("bbf316e8d940af0ad3")
	if !bytes.Equal(out, wantRC4) {
		t.Fatalf("ARCFour mismatch: got %x want %x", out, wantRC4)
	}
}

func TestMPPCRoundTripAndWindowWrap(t *testing.T) {
	comp := NewMPPCCompressor()
	dec := NewMPPCDecompressor()

	cases := [][]byte{
		[]byte("A"),
		[]byte("Hello, GNET Gate World! Hello, GNET Gate World!"),
		bytes.Repeat([]byte("ABCDEF0123456789\x80\xff\xaa"), 30),
	}
	// Pseudo-random incompressible bytes (with high-bit bytes >= 0x80)
	rng := rand.New(rand.NewSource(42))
	rnd := make([]byte, 512)
	_, _ = rng.Read(rnd)
	cases = append(cases, rnd)

	for i, pt := range cases {
		cbytes := comp.Final(pt)
		dbytes := dec.Update(cbytes)
		if !bytes.Equal(dbytes, pt) {
			t.Fatalf("case %d round-trip mismatch: got len=%d want len=%d", i, len(dbytes), len(pt))
		}
	}

	// Stream 150 consecutive Final() calls totaling > 24 KB (3 full 8192-byte window wraps!)
	for i := 0; i < 150; i++ {
		sz := 100 + (i*37)%180
		pt := make([]byte, sz)
		for j := range pt {
			if j%5 == 0 {
				pt[j] = byte((i + j) | 0x80)
			} else {
				pt[j] = byte('a' + (j+i)%16)
			}
		}
		cbytes := comp.Final(pt)
		dbytes := dec.Update(cbytes)
		if !bytes.Equal(dbytes, pt) {
			t.Fatalf("stream step %d mismatch: got %x want %x", i, dbytes[:min(16, len(dbytes))], pt[:min(16, len(pt))])
		}
	}
}

func TestCompressARCFourStream(t *testing.T) {
	key := HMACMD5([]byte{}, []byte("server-nonce-16b"))
	enc, err := NewCompressARCFour(key)
	if err != nil {
		t.Fatal(err)
	}
	rcDec, err := NewARCFour(key)
	if err != nil {
		t.Fatal(err)
	}
	mppcDec := NewMPPCDecompressor()

	for step := 0; step < 50; step++ {
		msg := bytes.Repeat([]byte{byte(step), 0x80 | byte(step), 'x', 'y', 'z'}, 20+step)
		wire := enc.Encrypt(msg)
		decRC4 := make([]byte, len(wire))
		rcDec.XORKeyStream(decRC4, wire)
		plain := mppcDec.Update(decRC4)
		if !bytes.Equal(plain, msg) {
			t.Fatalf("CompressARCFour step %d mismatch", step)
		}
	}
}
