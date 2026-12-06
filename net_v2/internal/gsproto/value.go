package gsproto

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
)

// KV is one decoded field.
type KV struct {
	K string
	V any
}

// Obj is an ordered set of decoded fields. It marshals to a JSON object in
// wire order.
type Obj []KV

// Get returns the first field with the given name (searching nested structs
// too) and whether it was found.
func (o Obj) Get(name string) (any, bool) {
	for _, kv := range o {
		if kv.K == name {
			return kv.V, true
		}
	}
	for _, kv := range o {
		if sub, ok := kv.V.(Obj); ok {
			if v, ok := sub.Get(name); ok {
				return v, true
			}
		}
	}
	return nil, false
}

// Int returns a numeric field as int64.
func (o Obj) Int(name string) (int64, bool) {
	v, ok := o.Get(name)
	if !ok {
		return 0, false
	}
	return toInt(v)
}

func (o Obj) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, kv := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(kv.K)
		b.Write(k)
		b.WriteByte(':')
		v, err := json.Marshal(kv.V)
		if err != nil {
			return nil, err
		}
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Hex is a byte slice that marshals to a hex string.
type Hex []byte

func (h Hex) MarshalJSON() ([]byte, error) { return json.Marshal(hex.EncodeToString(h)) }

func toInt(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case uint64:
		return int64(x), true
	case int:
		return int64(x), true
	case int32:
		return int64(x), true
	case uint32:
		return int64(x), true
	case uint16:
		return int64(x), true
	case int16:
		return int64(x), true
	case uint8:
		return int64(x), true
	case int8:
		return int64(x), true
	case float64:
		return int64(x), true
	case float32:
		return int64(x), true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case json.Number:
		i, err := x.Int64()
		return i, err == nil
	}
	return 0, false
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	i, ok := toInt(v)
	return float64(i), ok
}

// scope resolves names used by counts and conditions. Lookups go to the
// parent scopes, like variables in the client's UnMarshal code.
type scope struct {
	parent *scope
	vals   map[string]int64
}

func newScope(p *scope) *scope { return &scope{parent: p, vals: map[string]int64{}} }

func (s *scope) set(k string, v int64) { s.vals[k] = v }

func (s *scope) get(k string) (int64, bool) {
	for c := s; c != nil; c = c.parent {
		if v, ok := c.vals[k]; ok {
			return v, true
		}
	}
	return 0, false
}

const npcMask = 0x7F00000000000000

func evalCond(c *Cond, sc *scope) (bool, bool) {
	if c == nil {
		return false, false
	}
	if c.Always {
		return true, true
	}
	if len(c.Any) > 0 {
		for _, a := range c.Any {
			r, ok := evalCond(a, sc)
			if !ok {
				return false, false
			}
			if r {
				return true, true
			}
		}
		return false, true
	}
	v, ok := sc.get(c.V)
	if !ok {
		return false, false
	}
	if c.Fn != "" {
		var r bool
		switch c.Fn {
		case "IsNPCID":
			r = v > 4096 && v&npcMask == 0x0100000000000000
		case "IsPlayerID":
			r = v > 0 && v&npcMask == 0
		default:
			return false, false
		}
		if c.Not {
			r = !r
		}
		return r, true
	}
	if c.Mask != nil {
		v &= *c.Mask
	}
	var k int64
	if c.K == "true" {
		k = 1
	} else if c.K == "false" || c.K == "null" {
		k = 0
	} else if err := json.Unmarshal([]byte(c.K), &k); err != nil {
		return false, false
	}
	switch c.Op {
	case "==":
		return v == k, true
	case "!=":
		return v != k, true
	case ">":
		return v > k, true
	case "<":
		return v < k, true
	case ">=":
		return v >= k, true
	case "<=":
		return v <= k, true
	}
	return false, false
}

func pickCase(n *Node, sc *scope) ([]*Node, bool) {
	v, ok := sc.get(n.On)
	if !ok {
		return nil, false
	}
	var dflt []*Node
	for _, c := range n.Cases {
		for _, i := range c.ints {
			if i == v {
				return c.Items, true
			}
		}
		if c.isDflt {
			dflt = c.Items
		}
	}
	return dflt, true
}
