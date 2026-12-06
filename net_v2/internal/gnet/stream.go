// Package gnet implements the big-endian binary wire format used by SAM (db, ctrl, gs),
// including CompactUINT length prefixes, Octets, RPC framing, and DBEnv zlib envelopes.
package gnet

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"math"
)

var (
	ErrShort         = errors.New("gnet: stream too short")
	ErrFrameTooLarge = errors.New("gnet: frame too large")
	ErrBadEnvelope   = errors.New("gnet: bad db value envelope")
)

const RPCRequestBit uint32 = 0x80000000

// Writer encodes big-endian GNET primitives and Octets.
type Writer struct {
	b []byte
}

func NewWriter(capHint int) *Writer {
	if capHint <= 0 {
		return &Writer{}
	}
	return &Writer{b: make([]byte, 0, capHint)}
}

func (w *Writer) Bytes() []byte { return w.b }
func (w *Writer) Len() int      { return len(w.b) }
func (w *Writer) Reset()        { w.b = w.b[:0] }

func (w *Writer) Bool(v bool) {
	if v {
		w.b = append(w.b, 1)
	} else {
		w.b = append(w.b, 0)
	}
}
func (w *Writer) I8(v int8)    { w.b = append(w.b, byte(v)) }
func (w *Writer) U8(v uint8)   { w.b = append(w.b, v) }
func (w *Writer) U16(v uint16) { w.b = binary.BigEndian.AppendUint16(w.b, v) }
func (w *Writer) I16(v int16)  { w.U16(uint16(v)) }
func (w *Writer) U32(v uint32) { w.b = binary.BigEndian.AppendUint32(w.b, v) }
func (w *Writer) I32(v int32)  { w.U32(uint32(v)) }
func (w *Writer) U64(v uint64) { w.b = binary.BigEndian.AppendUint64(w.b, v) }
func (w *Writer) I64(v int64)  { w.U64(uint64(v)) }
func (w *Writer) F32(v float32) {
	w.U32(math.Float32bits(v))
}
func (w *Writer) F64(v float64) {
	w.U64(math.Float64bits(v))
}

func (w *Writer) CompactUint(v uint32) {
	switch {
	case v < 0x80:
		w.U8(uint8(v))
	case v < 0x4000:
		w.U16(uint16(v) | 0x8000)
	case v < 0x20000000:
		w.U32(v | 0xC0000000)
	default:
		w.U8(0xE0)
		w.U32(v)
	}
}

func (w *Writer) Octets(p []byte) {
	w.CompactUint(uint32(len(p)))
	w.b = append(w.b, p...)
}

func (w *Writer) String(s string) {
	w.CompactUint(uint32(len(s)))
	w.b = append(w.b, s...)
}

func (w *Writer) Raw(p []byte) {
	w.b = append(w.b, p...)
}

// Reader decodes big-endian GNET primitives and Octets.
// The first error sticks; check Err() after decoding.
type Reader struct {
	b   []byte
	p   int
	err error
}

func NewReader(b []byte) *Reader { return &Reader{b: b} }

func (r *Reader) Err() error { return r.err }
func (r *Reader) SetErr(e error) {
	if r.err == nil {
		r.err = e
	}
}
func (r *Reader) Remaining() int { return len(r.b) - r.p }
func (r *Reader) Offset() int    { return r.p }
func (r *Reader) Rest() []byte   { return r.b[r.p:] }

func (r *Reader) need(n int) bool {
	if r.err != nil {
		return false
	}
	if n < 0 || r.p+n > len(r.b) {
		r.err = ErrShort
		return false
	}
	return true
}

func (r *Reader) U8() uint8 {
	if !r.need(1) {
		return 0
	}
	v := r.b[r.p]
	r.p++
	return v
}

func (r *Reader) I8() int8   { return int8(r.U8()) }
func (r *Reader) Bool() bool { return r.U8() != 0 }

func (r *Reader) U16() uint16 {
	if !r.need(2) {
		return 0
	}
	v := binary.BigEndian.Uint16(r.b[r.p:])
	r.p += 2
	return v
}

func (r *Reader) I16() int16 { return int16(r.U16()) }

func (r *Reader) U32() uint32 {
	if !r.need(4) {
		return 0
	}
	v := binary.BigEndian.Uint32(r.b[r.p:])
	r.p += 4
	return v
}

func (r *Reader) I32() int32 { return int32(r.U32()) }

func (r *Reader) U64() uint64 {
	if !r.need(8) {
		return 0
	}
	v := binary.BigEndian.Uint64(r.b[r.p:])
	r.p += 8
	return v
}

func (r *Reader) I64() int64   { return int64(r.U64()) }
func (r *Reader) F32() float32 { return math.Float32frombits(r.U32()) }
func (r *Reader) F64() float64 { return math.Float64frombits(r.U64()) }

func (r *Reader) CompactUint() uint32 {
	if !r.need(1) {
		return 0
	}
	c := r.b[r.p]
	switch c & 0xE0 {
	case 0xE0:
		r.p++
		return r.U32()
	case 0xC0:
		return r.U32() & 0x3FFFFFFF
	case 0xA0, 0x80:
		return uint32(r.U16() & 0x7FFF)
	default:
		r.p++
		return uint32(c)
	}
}

func (r *Reader) Octets() []byte {
	n := int(r.CompactUint())
	if !r.need(n) {
		return nil
	}
	v := make([]byte, n)
	copy(v, r.b[r.p:r.p+n])
	r.p += n
	return v
}

func (r *Reader) String() string {
	n := int(r.CompactUint())
	if !r.need(n) {
		return ""
	}
	s := string(r.b[r.p : r.p+n])
	r.p += n
	return s
}

// PeekFrame inspects buf for one complete GNET protocol frame: CompactUINT(type) || CompactUINT(size) || payload.
func PeekFrame(buf []byte, maxSize uint32) (ptype uint32, payload []byte, used int, ok bool, err error) {
	r := NewReader(buf)
	ptype = r.CompactUint()
	size := r.CompactUint()
	if r.err != nil {
		return 0, nil, 0, false, nil
	}
	if maxSize > 0 && size > maxSize {
		return 0, nil, 0, false, ErrFrameTooLarge
	}
	if r.Remaining() < int(size) {
		return 0, nil, 0, false, nil
	}
	start := r.p
	return ptype, buf[start : start+int(size)], start + int(size), true, nil
}

// Frame builds a GNET protocol frame.
func Frame(ptype uint32, payload []byte) []byte {
	w := NewWriter(len(payload) + 10)
	w.CompactUint(ptype)
	w.Octets(payload)
	return w.Bytes()
}

// RPCPayload builds an RPC payload prefixed by xid (request bit preserved as given).
func RPCPayload(xid uint32, body []byte) []byte {
	w := NewWriter(4 + len(body))
	w.U32(xid)
	w.Raw(body)
	return w.Bytes()
}

// DecodeRPCXID splits the 4-byte xid header from an RPC payload.
func DecodeRPCXID(b []byte) (xid uint32, isReq bool, rest []byte, err error) {
	if len(b) < 4 {
		return 0, false, nil, ErrShort
	}
	raw := binary.BigEndian.Uint32(b[:4])
	return raw &^ RPCRequestBit, (raw & RPCRequestBit) != 0, b[4:], nil
}

// UnwrapDBValue strips the DBEnv::Compressor two-CompactUINT envelope and decompresses zlib payloads.
func UnwrapDBValue(b []byte) (raw []byte, compressed bool, err error) {
	r := NewReader(b)
	uLen := r.CompactUint()
	cLen := r.CompactUint()
	if r.err != nil {
		return nil, false, ErrBadEnvelope
	}
	if uint32(r.Remaining()) != cLen {
		return nil, false, ErrBadEnvelope
	}
	payload := b[r.p : r.p+int(cLen)]
	if cLen < uLen {
		zr, zerr := zlib.NewReader(bytes.NewReader(payload))
		if zerr != nil {
			return nil, false, zerr
		}
		defer zr.Close()
		out := make([]byte, uLen)
		if _, rerr := io.ReadFull(zr, out); rerr != nil {
			return nil, false, rerr
		}
		return out, true, nil
	}
	if cLen != uLen {
		return nil, false, ErrBadEnvelope
	}
	out := make([]byte, len(payload))
	copy(out, payload)
	return out, false, nil
}

// WrapDBValue wraps raw bytes with the DBEnv::Compressor envelope, compressing if smaller and compress==true.
func WrapDBValue(raw []byte, compress bool) ([]byte, error) {
	uLen := uint32(len(raw))
	payload := raw
	if compress && len(raw) > 16 {
		var zbuf bytes.Buffer
		zw := zlib.NewWriter(&zbuf)
		if _, err := zw.Write(raw); err != nil {
			return nil, err
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		if zbuf.Len() < len(raw) {
			payload = zbuf.Bytes()
		}
	}
	w := NewWriter(10 + len(payload))
	w.CompactUint(uLen)
	w.CompactUint(uint32(len(payload)))
	w.Raw(payload)
	return w.Bytes(), nil
}
