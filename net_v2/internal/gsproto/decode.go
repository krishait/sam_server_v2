package gsproto

import (
	"encoding/binary"
	"fmt"
	"math"
	"unicode/utf16"
)

// Msg is a decoded gs command.
type Msg struct {
	Dir    string `json:"dir"`
	ID     uint16 `json:"id"`
	Name   string `json:"name,omitempty"`
	Len    int    `json:"len"`
	Known  bool   `json:"known"`
	Fields Obj    `json:"fields,omitempty"`
	Rest   Hex    `json:"rest,omitempty"` // bytes not covered by the layout
	Err    string `json:"err,omitempty"`
}

// MaxArray bounds a single decoded array (protects against garbage counts).
const MaxArray = 1 << 16

// Decode decodes one command (data = u16 id + fields) with the default spec.
func Decode(d Dir, data []byte) *Msg { return Default().Decode(d, data) }

// Decode decodes one command (data = u16 id + fields).
func (s *Spec) Decode(d Dir, data []byte) *Msg {
	m := &Msg{Dir: d.String(), Len: len(data)}
	if len(data) < 2 {
		m.Err = "short command"
		m.Rest = Hex(data)
		return m
	}
	m.ID = binary.LittleEndian.Uint16(data)
	c := s.Cmd(d, m.ID)
	if c != nil {
		m.Name = c.Name
	}
	if !c.Known() {
		if len(data) > 2 {
			m.Rest = Hex(data[2:])
		}
		return m
	}
	m.Known = true
	r := &reader{b: data, p: 2}
	obj, err := r.nodes(c.Fields, newScope(nil))
	m.Fields = obj
	if err != nil {
		m.Err = err.Error()
	}
	if r.p < len(data) {
		m.Rest = Hex(data[r.p:])
		if m.Err == "" {
			m.Err = fmt.Sprintf("%d trailing bytes", len(data)-r.p)
		}
	}
	return m
}

type reader struct {
	b []byte
	p int
}

type stopErr struct{ msg string }

func (e stopErr) Error() string { return e.msg }

func (r *reader) need(n int, field string) error {
	if n < 0 || r.p+n > len(r.b) {
		return stopErr{fmt.Sprintf("short data at %s (need %d, have %d)", field, n, len(r.b)-r.p)}
	}
	return nil
}

func (r *reader) scalar(t, field string) (any, int64, error) {
	sz := scalarSize(t)
	if sz == 0 {
		return nil, 0, stopErr{"unsupported type " + t + " at " + field}
	}
	if err := r.need(sz, field); err != nil {
		return nil, 0, err
	}
	b := r.b[r.p : r.p+sz]
	r.p += sz
	switch t {
	case "u8":
		return int64(b[0]), int64(b[0]), nil
	case "i8":
		return int64(int8(b[0])), int64(int8(b[0])), nil
	case "u16":
		v := int64(binary.LittleEndian.Uint16(b))
		return v, v, nil
	case "i16":
		v := int64(int16(binary.LittleEndian.Uint16(b)))
		return v, v, nil
	case "u32":
		v := int64(binary.LittleEndian.Uint32(b))
		return v, v, nil
	case "i32":
		v := int64(int32(binary.LittleEndian.Uint32(b)))
		return v, v, nil
	case "u64":
		v := binary.LittleEndian.Uint64(b)
		return v, int64(v), nil
	case "i64":
		v := int64(binary.LittleEndian.Uint64(b))
		return v, v, nil
	case "f32":
		f := math.Float32frombits(binary.LittleEndian.Uint32(b))
		return roundF(float64(f)), int64(f), nil
	case "f64":
		f := math.Float64frombits(binary.LittleEndian.Uint64(b))
		return f, int64(f), nil
	}
	return nil, 0, nil
}

func roundF(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return math.Round(f*1e4) / 1e4
}

func scalarSize(t string) int {
	switch t {
	case "u8", "i8":
		return 1
	case "u16", "i16":
		return 2
	case "u32", "i32", "f32":
		return 4
	case "u64", "i64", "f64":
		return 8
	}
	return 0
}

func (r *reader) count(n *Node, sc *scope, elemMin int) (int, error) {
	switch {
	case n.countRef == "@rest":
		if elemMin <= 0 {
			elemMin = 1
		}
		return (len(r.b) - r.p) / elemMin, nil
	case n.countRef != "":
		v, ok := sc.get(n.countRef)
		if !ok {
			return 0, stopErr{"unknown count " + n.countRef + " for " + n.N}
		}
		if v < 0 || v > MaxArray || (elemMin > 0 && int(v)*elemMin > len(r.b)-r.p) {
			return 0, stopErr{fmt.Sprintf("bad count %s=%d for %s", n.countRef, v, n.N)}
		}
		return int(v), nil
	default:
		return n.countN, nil
	}
}

func (r *reader) nodes(ns []*Node, sc *scope) (Obj, error) {
	var out Obj
	for _, n := range ns {
		switch n.T {
		case "struct":
			sub, err := r.nodes(n.Fields, sc) // struct fields stay visible (taskBase.reason)
			out = append(out, KV{n.N, sub})
			if err != nil {
				return out, err
			}
		case "bytes":
			cnt, err := r.count(n, sc, 1)
			if err != nil {
				return out, err
			}
			if err := r.need(cnt, n.N); err != nil {
				return out, err
			}
			b := r.b[r.p : r.p+cnt]
			r.p += cnt
			out = append(out, KV{n.N, bytesValue(b, n.Text)})
		case "array":
			cnt, err := r.count(n, sc, minSize(n.Elem))
			if err != nil {
				return out, err
			}
			arr := make([]any, 0, cnt)
			for i := 0; i < cnt; i++ {
				esc := newScope(sc)
				if len(n.Elem) == 1 && scalarSize(n.Elem[0].T) > 0 {
					v, iv, err := r.scalar(n.Elem[0].T, n.N)
					if err != nil {
						out = append(out, KV{n.N, arr})
						return out, err
					}
					_ = iv
					arr = append(arr, v)
					continue
				}
				e, err := r.nodes(n.Elem, esc)
				arr = append(arr, e)
				if err != nil {
					out = append(out, KV{n.N, arr})
					return out, err
				}
			}
			out = append(out, KV{n.N, arr})
		case "if":
			ok, known := evalCond(n.Cond, sc)
			if !known {
				return out, stopErr{"cannot evaluate condition"}
			}
			branch := n.Else
			if ok {
				branch = n.Then
			}
			sub, err := r.nodes(branch, sc)
			out = append(out, sub...)
			if err != nil {
				return out, err
			}
		case "switch":
			items, known := pickCase(n, sc)
			if !known {
				return out, stopErr{"cannot evaluate switch on " + n.On}
			}
			sub, err := r.nodes(items, sc)
			out = append(out, sub...)
			if err != nil {
				return out, err
			}
		default:
			v, iv, err := r.scalar(n.T, n.N)
			if err != nil {
				return out, err
			}
			sc.set(n.N, iv)
			out = append(out, KV{n.N, v})
		}
	}
	return out, nil
}

// minSize is the smallest possible encoded size of a list of nodes.
func minSize(ns []*Node) int {
	t := 0
	for _, n := range ns {
		if s := scalarSize(n.T); s > 0 {
			t += s
		} else if n.T == "struct" {
			t += minSize(n.Fields)
		} else if (n.T == "array" || n.T == "bytes") && n.countRef == "" {
			if n.T == "bytes" {
				t += n.countN
			} else {
				t += n.countN * minSize(n.Elem)
			}
		}
	}
	return t
}

func bytesValue(b []byte, text string) any {
	switch text {
	case "utf16":
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			c := binary.LittleEndian.Uint16(b[i:])
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		return string(utf16.Decode(u))
	case "utf8", "ascii":
		for i, c := range b {
			if c == 0 {
				b = b[:i]
				break
			}
		}
		return string(b)
	}
	return Hex(append([]byte(nil), b...))
}
