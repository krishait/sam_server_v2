package gsproto

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"unicode/utf16"
)

// Encode builds a command (u16 id + fields) from named values.
//
// Scalars come from vals[name] (missing = 0). A struct field takes a
// map[string]any. An array takes []any (elements are maps, or plain values
// when the element is a single scalar). Bytes take []byte, a string (text
// fields) or a hex string. A count field that is missing from vals is set to
// the length of the array that uses it.
func (s *Spec) Encode(d Dir, name string, vals map[string]any) ([]byte, error) {
	c := s.ByName(d, name)
	if c == nil {
		return nil, fmt.Errorf("gsproto: unknown %s command %q", d, name)
	}
	return c.Encode(vals)
}

// Encode builds this command from named values (see Spec.Encode).
func (c *Cmd) Encode(vals map[string]any) ([]byte, error) {
	if !c.Known() {
		return nil, fmt.Errorf("gsproto: layout of %s %s is unknown", c.Dir, c.Name)
	}
	w := &writer{b: binary.LittleEndian.AppendUint16(nil, c.ID)}
	if err := w.nodes(c.Fields, vals, newScope(nil)); err != nil {
		return nil, fmt.Errorf("gsproto: %s %s: %w", c.Dir, c.Name, err)
	}
	return w.b, nil
}

type writer struct{ b []byte }

func (w *writer) nodes(ns []*Node, vals map[string]any, sc *scope) error {
	// counts that are referenced by arrays/bytes in this list
	lens := map[string]int{}
	for _, n := range ns {
		if (n.T == "array" || n.T == "bytes") && n.countRef != "" && n.countRef != "@rest" {
			lens[n.countRef] = encLen(n, vals[n.N])
		}
	}
	for _, n := range ns {
		v := vals[n.N]
		switch n.T {
		case "struct":
			m, _ := v.(map[string]any)
			if m == nil {
				m = map[string]any{}
			}
			if err := w.nodes(n.Fields, m, sc); err != nil {
				return err
			}
		case "bytes":
			b, err := encBytes(v, n.Text)
			if err != nil {
				return fmt.Errorf("%s: %w", n.N, err)
			}
			if n.countRef == "" && len(b) != n.countN {
				nb := make([]byte, n.countN)
				copy(nb, b)
				b = nb
			}
			w.b = append(w.b, b...)
		case "array":
			arr, _ := v.([]any)
			want := len(arr)
			if n.countRef == "" {
				want = n.countN
			}
			for i := 0; i < want; i++ {
				var e any
				if i < len(arr) {
					e = arr[i]
				}
				if len(n.Elem) == 1 && scalarSize(n.Elem[0].T) > 0 {
					if err := w.scalar(n.Elem[0].T, e); err != nil {
						return fmt.Errorf("%s[%d]: %w", n.N, i, err)
					}
					continue
				}
				m, _ := e.(map[string]any)
				if m == nil {
					m = map[string]any{}
				}
				if err := w.nodes(n.Elem, m, newScope(sc)); err != nil {
					return err
				}
			}
		case "if":
			ok, known := evalCond(n.Cond, sc)
			if !known {
				return fmt.Errorf("cannot evaluate condition on %q", n.Cond.V)
			}
			br := n.Else
			if ok {
				br = n.Then
			}
			if err := w.nodes(br, vals, sc); err != nil {
				return err
			}
		case "switch":
			items, known := pickCase(n, sc)
			if !known {
				return fmt.Errorf("cannot evaluate switch on %q", n.On)
			}
			if err := w.nodes(items, vals, sc); err != nil {
				return err
			}
		default:
			if v == nil {
				if l, ok := lens[n.N]; ok {
					v = int64(l)
				} else if n.Const != nil {
					v = *n.Const
				}
			}
			if err := w.scalar(n.T, v); err != nil {
				return fmt.Errorf("%s: %w", n.N, err)
			}
			iv, _ := toInt(v)
			sc.set(n.N, iv)
		}
	}
	return nil
}

func encLen(n *Node, v any) int {
	if n.T == "bytes" {
		b, _ := encBytes(v, n.Text)
		return len(b)
	}
	a, _ := v.([]any)
	return len(a)
}

func encBytes(v any, text string) ([]byte, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case []byte:
		return x, nil
	case Hex:
		return x, nil
	case string:
		switch text {
		case "utf16":
			u := utf16.Encode([]rune(x))
			b := make([]byte, 0, len(u)*2)
			for _, c := range u {
				b = binary.LittleEndian.AppendUint16(b, c)
			}
			return b, nil
		case "utf8", "ascii":
			return []byte(x), nil
		}
		return hex.DecodeString(x)
	}
	return nil, fmt.Errorf("bad bytes value %T", v)
}

func (w *writer) scalar(t string, v any) error {
	if v == nil {
		v = int64(0)
	}
	switch t {
	case "f32", "f64":
		f, ok := toFloat(v)
		if !ok {
			return fmt.Errorf("want number, got %T", v)
		}
		if t == "f32" {
			w.b = binary.LittleEndian.AppendUint32(w.b, math.Float32bits(float32(f)))
		} else {
			w.b = binary.LittleEndian.AppendUint64(w.b, math.Float64bits(f))
		}
		return nil
	}
	var u uint64
	if x, ok := v.(uint64); ok {
		u = x
	} else {
		i, ok := toInt(v)
		if !ok {
			return fmt.Errorf("want integer, got %T", v)
		}
		u = uint64(i)
	}
	switch scalarSize(t) {
	case 1:
		w.b = append(w.b, byte(u))
	case 2:
		w.b = binary.LittleEndian.AppendUint16(w.b, uint16(u))
	case 4:
		w.b = binary.LittleEndian.AppendUint32(w.b, uint32(u))
	case 8:
		w.b = binary.LittleEndian.AppendUint64(w.b, u)
	default:
		return fmt.Errorf("unsupported type %s", t)
	}
	return nil
}
