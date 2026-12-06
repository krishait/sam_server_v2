// Package gnet implements the binary wire format the SAM server binaries (ctrl, db, gs) use:
// big-endian integers, CompactUINT lengths and Octets (length-prefixed byte strings).
package gnet

import (
	"encoding/binary"
	"errors"
)

var ErrShort = errors.New("gnet: stream too short")

// Writer builds a payload.
type Writer struct{ b []byte }

func (w *Writer) Bytes() []byte { return w.b }
func (w *Writer) Len() int      { return len(w.b) }

func (w *Writer) U8(v uint8)   { w.b = append(w.b, v) }
func (w *Writer) U16(v uint16) { w.b = binary.BigEndian.AppendUint16(w.b, v) }
func (w *Writer) U32(v uint32) { w.b = binary.BigEndian.AppendUint32(w.b, v) }
func (w *Writer) I16(v int16)  { w.U16(uint16(v)) }
func (w *Writer) I32(v int32)  { w.U32(uint32(v)) }
func (w *Writer) I64(v int64)  { w.b = binary.BigEndian.AppendUint64(w.b, uint64(v)) }

// CompactUint writes the variable-length unsigned int used for sizes and protocol types.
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

// Octets writes a CompactUINT length followed by the bytes.
func (w *Writer) Octets(p []byte) {
	w.CompactUint(uint32(len(p)))
	w.b = append(w.b, p...)
}

func (w *Writer) IntVector(v []int32) {
	w.CompactUint(uint32(len(v)))
	for _, x := range v {
		w.I32(x)
	}
}

// Reader reads a payload. The first error sticks; check Err() at the end.
type Reader struct {
	b   []byte
	p   int
	err error
}

func NewReader(b []byte) *Reader { return &Reader{b: b} }

func (r *Reader) Err() error    { return r.err }
func (r *Reader) Remaining() int { return len(r.b) - r.p }

func (r *Reader) need(n int) bool {
	if r.err != nil {
		return false
	}
	if r.p+n > len(r.b) {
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

func (r *Reader) U16() uint16 {
	if !r.need(2) {
		return 0
	}
	v := binary.BigEndian.Uint16(r.b[r.p:])
	r.p += 2
	return v
}

func (r *Reader) U32() uint32 {
	if !r.need(4) {
		return 0
	}
	v := binary.BigEndian.Uint32(r.b[r.p:])
	r.p += 4
	return v
}

func (r *Reader) I16() int16 { return int16(r.U16()) }
func (r *Reader) I32() int32 { return int32(r.U32()) }

func (r *Reader) I64() int64 {
	if !r.need(8) {
		return 0
	}
	v := binary.BigEndian.Uint64(r.b[r.p:])
	r.p += 8
	return int64(v)
}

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

func (r *Reader) IntVector() []int32 {
	n := int(r.CompactUint())
	if n > r.Remaining()/4 {
		r.err = ErrShort
		return nil
	}
	v := make([]int32, n)
	for i := range v {
		v[i] = r.I32()
	}
	return v
}

// PeekFrame reports a complete frame at the start of buf: protocol type, payload, total bytes used.
// ok=false means more bytes are needed. err means the stream is corrupt.
func PeekFrame(buf []byte, maxSize uint32) (ptype uint32, payload []byte, used int, ok bool, err error) {
	r := NewReader(buf)
	ptype = r.CompactUint()
	size := r.CompactUint()
	if r.err != nil {
		return 0, nil, 0, false, nil
	}
	if size > maxSize {
		return 0, nil, 0, false, errors.New("gnet: frame too large")
	}
	if r.Remaining() < int(size) {
		return 0, nil, 0, false, nil
	}
	start := r.p
	return ptype, buf[start : start+int(size)], start + int(size), true, nil
}

// Frame encodes one protocol: CompactUINT type, CompactUINT size, payload.
func Frame(ptype uint32, payload []byte) []byte {
	var w Writer
	w.CompactUint(ptype)
	w.Octets(payload)
	return w.Bytes()
}
