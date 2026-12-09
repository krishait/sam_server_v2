package gogs

import (
	"fmt"
	"strconv"
)

// npc_luatab.go (2026-12-09): reads the plain Lua data files of the
// monster policies (config/script/triggerdata.lua, policydata.lua). They
// are only assignments of tables, numbers and strings:
//
//	TriggerGroup = {}
//	TriggerGroup[86] = { name = "...", Event = {3,0,0,0}, Operation = {[1] = {...},} }
//	PolicyGroup[34]={86,87,88,}
//
// gs runs them in its Lua (CheckTriggerGroupCfg / GetValidTriggerGroupCfg
// in trigger.lua); gogs only needs the values. Strings are kept as bytes
// (the files are GBK).

// luaTable is a Lua table: list part (1, 2, ...), number keys, name keys.
type luaTable struct {
	list  []any
	num   map[int64]any
	named map[string]any
}

// get returns t[i] for a 1-based index from the list or the number keys.
func (t *luaTable) get(i int64) any {
	if t == nil {
		return nil
	}
	if i >= 1 && int(i) <= len(t.list) {
		return t.list[i-1]
	}
	return t.num[i]
}

func (t *luaTable) field(name string) any {
	if t == nil {
		return nil
	}
	return t.named[name]
}

// seq is the table's values in key order 1, 2, ... (list and [n] = keys).
func (t *luaTable) seq() []any {
	if t == nil {
		return nil
	}
	var out []any
	for i := int64(1); ; i++ {
		v := t.get(i)
		if v == nil {
			return out
		}
		out = append(out, v)
	}
}

func luaNum(v any) float64 {
	f, _ := v.(float64)
	return f
}

func luaTab(v any) *luaTable {
	t, _ := v.(*luaTable)
	return t
}

// luaAssign is one `name[key] = value` (key nil for `name = value`).
type luaAssign struct {
	name string
	key  any
	val  any
}

type luaLexer struct {
	s   []byte
	pos int
}

// next returns the next token: punctuation, a name, a number (float64) or a
// string ([]byte). ok is false at the end.
func (l *luaLexer) next() (tok any, ok bool, err error) {
	for {
		for l.pos < len(l.s) && (l.s[l.pos] == ' ' || l.s[l.pos] == '\t' || l.s[l.pos] == '\r' || l.s[l.pos] == '\n') {
			l.pos++
		}
		if l.pos+1 < len(l.s) && l.s[l.pos] == '-' && l.s[l.pos+1] == '-' {
			l.pos += 2
			if l.pos+1 < len(l.s) && l.s[l.pos] == '[' && l.s[l.pos+1] == '[' {
				end := indexFrom(l.s, "]]", l.pos)
				if end < 0 {
					l.pos = len(l.s)
				} else {
					l.pos = end + 2
				}
				continue
			}
			for l.pos < len(l.s) && l.s[l.pos] != '\n' {
				l.pos++
			}
			continue
		}
		break
	}
	if l.pos >= len(l.s) {
		return nil, false, nil
	}
	c := l.s[l.pos]
	switch {
	case c == '{' || c == '}' || c == '[' || c == ']' || c == '=' || c == ',' || c == ';' || c == '(' || c == ')':
		l.pos++
		return string(c), true, nil
	case c == '"' || c == '\'':
		var b []byte
		l.pos++
		for l.pos < len(l.s) && l.s[l.pos] != c {
			if l.s[l.pos] == '\\' && l.pos+1 < len(l.s) {
				l.pos++
			}
			b = append(b, l.s[l.pos])
			l.pos++
		}
		l.pos++
		return b, true, nil
	case c == '-' || c == '.' || (c >= '0' && c <= '9'):
		st := l.pos
		l.pos++
		for l.pos < len(l.s) {
			d := l.s[l.pos]
			if (d >= '0' && d <= '9') || d == '.' || d == 'e' || d == 'E' || d == 'x' || d == 'X' ||
				(d >= 'a' && d <= 'f') || (d >= 'A' && d <= 'F') ||
				((d == '-' || d == '+') && (l.s[l.pos-1] == 'e' || l.s[l.pos-1] == 'E')) {
				l.pos++
				continue
			}
			break
		}
		txt := string(l.s[st:l.pos])
		f, err := strconv.ParseFloat(txt, 64)
		if err != nil {
			if i, err2 := strconv.ParseInt(txt, 0, 64); err2 == nil {
				return float64(i), true, nil
			}
			return nil, false, fmt.Errorf("bad number %q at %d", txt, st)
		}
		return f, true, nil
	case c == '_' || (c|0x20 >= 'a' && c|0x20 <= 'z'):
		st := l.pos
		for l.pos < len(l.s) && (l.s[l.pos] == '_' || l.s[l.pos]|0x20 >= 'a' && l.s[l.pos]|0x20 <= 'z' || l.s[l.pos] >= '0' && l.s[l.pos] <= '9') {
			l.pos++
		}
		return luaName(l.s[st:l.pos]), true, nil
	}
	return nil, false, fmt.Errorf("unexpected %q at %d", c, l.pos)
}

type luaName string

func indexFrom(s []byte, sub string, from int) int {
	for i := from; i+len(sub) <= len(s); i++ {
		if string(s[i:i+len(sub)]) == sub {
			return i
		}
	}
	return -1
}

type luaParser struct {
	l    luaLexer
	peek any
	has  bool
}

func (p *luaParser) tok() (any, error) {
	if p.has {
		p.has = false
		return p.peek, nil
	}
	t, ok, err := p.l.next()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return t, nil
}

func (p *luaParser) unread(t any) { p.peek, p.has = t, true }

func (p *luaParser) expect(s string) error {
	t, err := p.tok()
	if err != nil {
		return err
	}
	if t != s {
		return fmt.Errorf("want %q, got %v at %d", s, t, p.l.pos)
	}
	return nil
}

func (p *luaParser) value() (any, error) {
	t, err := p.tok()
	if err != nil {
		return nil, err
	}
	switch v := t.(type) {
	case float64, []byte:
		return v, nil
	case luaName:
		switch v {
		case "true":
			return float64(1), nil
		case "false", "nil":
			return float64(0), nil
		}
		return nil, fmt.Errorf("name %q as a value at %d", v, p.l.pos)
	case string:
		if v == "{" {
			return p.table()
		}
	}
	return nil, fmt.Errorf("unexpected %v at %d", t, p.l.pos)
}

func (p *luaParser) table() (*luaTable, error) {
	t := &luaTable{num: map[int64]any{}, named: map[string]any{}}
	for {
		tok, err := p.tok()
		if err != nil {
			return nil, err
		}
		switch tok {
		case nil:
			return nil, fmt.Errorf("table not closed")
		case "}":
			return t, nil
		case ",", ";":
			continue
		case "[":
			k, err := p.value()
			if err != nil {
				return nil, err
			}
			if err := p.expect("]"); err != nil {
				return nil, err
			}
			if err := p.expect("="); err != nil {
				return nil, err
			}
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			switch kk := k.(type) {
			case float64:
				t.num[int64(kk)] = v
			case []byte:
				t.named[string(kk)] = v
			}
			continue
		}
		if name, ok := tok.(luaName); ok {
			nt, err := p.tok()
			if err != nil {
				return nil, err
			}
			if nt == "=" {
				v, err := p.value()
				if err != nil {
					return nil, err
				}
				t.named[string(name)] = v
				continue
			}
			p.unread(nt)
		}
		p.unread(tok)
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		t.list = append(t.list, v)
	}
}

// parseLuaAssigns reads the top-level `name = value` / `name[key] = value`
// statements. Function calls (dofile(...)) are skipped.
func parseLuaAssigns(src []byte) ([]luaAssign, error) {
	p := &luaParser{l: luaLexer{s: src}}
	var out []luaAssign
	for {
		t, err := p.tok()
		if err != nil {
			return out, err
		}
		if t == nil {
			return out, nil
		}
		name, ok := t.(luaName)
		if !ok {
			return out, fmt.Errorf("unexpected %v at %d", t, p.l.pos)
		}
		a := luaAssign{name: string(name)}
		t, err = p.tok()
		if err != nil {
			return out, err
		}
		if t == "(" { // a call: skip to the closing parenthesis
			for depth := 1; depth > 0; {
				t, err = p.tok()
				if err != nil || t == nil {
					return out, fmt.Errorf("call not closed")
				}
				if t == "(" {
					depth++
				} else if t == ")" {
					depth--
				}
			}
			continue
		}
		if t == "[" {
			if a.key, err = p.value(); err != nil {
				return out, err
			}
			if err := p.expect("]"); err != nil {
				return out, err
			}
			t, err = p.tok()
			if err != nil {
				return out, err
			}
		}
		if t != "=" {
			return out, fmt.Errorf("want = after %s, got %v at %d", a.name, t, p.l.pos)
		}
		if a.val, err = p.value(); err != nil {
			return out, err
		}
		out = append(out, a)
	}
}
