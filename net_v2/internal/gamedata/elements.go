// Package gamedata reads the gs game data files from Go: data_base.bytes
// (elements data, all DATA_TYPE records with field names from the gs DWARF),
// map object generators (objgen.bytes), gs.conf / ext*.conf and the
// tasks.bytes header. net_v2 section 4 (2026-12-06).
package gamedata

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
)

//go:embed schema.json
var schemaJSON []byte

// Field is one member of a data struct (from `ptype /o`, see tools/gamedata/gen_schema.py).
type Field struct {
	Name   string  `json:"name"`
	Off    int     `json:"off"`
	Size   int     `json:"size"`
	Type   string  `json:"type"`
	Dims   []int   `json:"dims,omitempty"`
	Fields []Field `json:"fields,omitempty"`
}

// Struct is a data struct layout.
type Struct struct {
	Size   int     `json:"size"`
	Fields []Field `json:"fields"`
	Scalar bool    `json:"scalar,omitempty"` // enum or type gdb could not expand
}

// Schema lists DATA_TYPE names in enum order (data type 1 = DataTypes[0]) and the struct layouts.
type Schema struct {
	DataTypes []string          `json:"data_types"`
	Structs   map[string]Struct `json:"structs"`
}

var (
	schemaOnce sync.Once
	schema     *Schema
	schemaErr  error
)

// DefaultSchema returns the schema built from the server2 gs (embedded).
func DefaultSchema() (*Schema, error) {
	schemaOnce.Do(func() {
		var s Schema
		if err := json.Unmarshal(schemaJSON, &s); err != nil {
			schemaErr = err
			return
		}
		schema = &s
	})
	return schema, schemaErr
}

// DataTypeName returns the struct name of data type dt (1-based), "" when unknown.
func (s *Schema) DataTypeName(dt int) string {
	if dt < 1 || dt > len(s.DataTypes) {
		return ""
	}
	return s.DataTypes[dt-1]
}

// DataType returns the data type number of a struct name (EQUIPMENT_ESSENCE -> 51), 0 when unknown.
func (s *Schema) DataType(name string) int {
	name = strings.TrimPrefix(strings.ToUpper(name), "DT_")
	for i, n := range s.DataTypes {
		if n == name {
			return i + 1
		}
	}
	if n, err := strconv.Atoi(name); err == nil && n >= 1 && n <= len(s.DataTypes) {
		return n
	}
	return 0
}

// Elements is a loaded data_base.bytes.
type Elements struct {
	Schema    *Schema
	Header    [2]uint32 // struct version, data version
	sections  map[int]*section
	byID      map[uint32][]int // id -> data types that have it
	inflateMu sync.Mutex
}

type section struct {
	dt      int
	recSize uint32
	ids     []uint32
	blobs   [][]byte // compressed
	cache   map[int][]byte
}

// Record is one decoded data record.
type Record struct {
	DT   int
	Type string
	ID   uint32
	Raw  []byte
	st   *Struct
	s    *Schema
}

// LoadElements reads data_base.bytes: 8 byte header, then one section per
// data type: count, record size, count x (id u32, len u16), blob size, zlib records.
func LoadElements(path string) (*Elements, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseElements(b)
}

// ParseElements parses data_base.bytes content.
func ParseElements(b []byte) (*Elements, error) {
	s, err := DefaultSchema()
	if err != nil {
		return nil, err
	}
	if len(b) < 8 {
		return nil, errors.New("data_base: too short")
	}
	e := &Elements{Schema: s, sections: map[int]*section{}, byID: map[uint32][]int{}}
	e.Header[0] = binary.LittleEndian.Uint32(b)
	e.Header[1] = binary.LittleEndian.Uint32(b[4:])
	o, dt := 8, 1
	for o+8 <= len(b) {
		n := int(binary.LittleEndian.Uint32(b[o:]))
		rs := binary.LittleEndian.Uint32(b[o+4:])
		if n > 1000000 || o+8+6*n > len(b) {
			break
		}
		o += 8
		if n > 0 {
			if o+6*n+4 > len(b) {
				return nil, fmt.Errorf("data_base: section %d index cut off", dt)
			}
			idx := o
			o += 6 * n
			blob := int(binary.LittleEndian.Uint32(b[o:]))
			o += 4
			if o+blob > len(b) {
				return nil, fmt.Errorf("data_base: section %d cut off", dt)
			}
			sec := &section{dt: dt, recSize: rs, ids: make([]uint32, n), blobs: make([][]byte, n), cache: map[int][]byte{}}
			p := o
			for i := 0; i < n; i++ {
				id := binary.LittleEndian.Uint32(b[idx+6*i:])
				l := int(binary.LittleEndian.Uint16(b[idx+6*i+4:]))
				if p+l > o+blob {
					return nil, fmt.Errorf("data_base: record %d of section %d cut off", id, dt)
				}
				sec.ids[i] = id
				sec.blobs[i] = b[p : p+l]
				e.byID[id] = append(e.byID[id], dt)
				p += l
			}
			e.sections[dt] = sec
			o += blob
		}
		dt++
	}
	if len(e.sections) == 0 {
		return nil, errors.New("data_base: no sections")
	}
	return e, nil
}

// DataTypes returns the non-empty data types, sorted.
func (e *Elements) DataTypes() []int {
	out := make([]int, 0, len(e.sections))
	for dt := range e.sections {
		out = append(out, dt)
	}
	sort.Ints(out)
	return out
}

// Count returns the number of records of a data type.
func (e *Elements) Count(dt int) int {
	if s := e.sections[dt]; s != nil {
		return len(s.ids)
	}
	return 0
}

// IDs returns the record ids of a data type in file order.
func (e *Elements) IDs(dt int) []uint32 {
	if s := e.sections[dt]; s != nil {
		return append([]uint32(nil), s.ids...)
	}
	return nil
}

// TypesOf returns the data types that hold a record with this id
// (ids are shared between a few config types).
func (e *Elements) TypesOf(id uint32) []int { return append([]int(nil), e.byID[id]...) }

// Get returns record id of data type dt.
func (e *Elements) Get(dt int, id uint32) (*Record, error) {
	s := e.sections[dt]
	if s == nil {
		return nil, fmt.Errorf("data type %d is empty", dt)
	}
	for i, x := range s.ids {
		if x == id {
			raw, err := e.inflate(s, i)
			if err != nil {
				return nil, err
			}
			return e.record(dt, id, raw), nil
		}
	}
	return nil, fmt.Errorf("record %d not in data type %d", id, dt)
}

// GetByName is Get with the struct name ("MONSTER_CONFIG") or "DT_MONSTER_CONFIG".
func (e *Elements) GetByName(typ string, id uint32) (*Record, error) {
	dt := e.Schema.DataType(typ)
	if dt == 0 {
		return nil, fmt.Errorf("unknown data type %q", typ)
	}
	return e.Get(dt, id)
}

// Each calls fn for every record of a data type until fn returns false.
func (e *Elements) Each(dt int, fn func(*Record) bool) error {
	s := e.sections[dt]
	if s == nil {
		return nil
	}
	for i, id := range s.ids {
		raw, err := e.inflate(s, i)
		if err != nil {
			return err
		}
		if !fn(e.record(dt, id, raw)) {
			return nil
		}
	}
	return nil
}

func (e *Elements) record(dt int, id uint32, raw []byte) *Record {
	r := &Record{DT: dt, ID: id, Raw: raw, s: e.Schema, Type: e.Schema.DataTypeName(dt)}
	if st, ok := e.Schema.Structs[r.Type]; ok {
		r.st = &st
	}
	return r
}

func (e *Elements) inflate(s *section, i int) ([]byte, error) {
	e.inflateMu.Lock()
	defer e.inflateMu.Unlock()
	if raw, ok := s.cache[i]; ok {
		return raw, nil
	}
	zr, err := zlib.NewReader(bytes.NewReader(s.blobs[i]))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(zr)
	_ = zr.Close()
	if err != nil {
		return nil, err
	}
	s.cache[i] = raw
	return raw, nil
}

// --- field access ---

// Value is a decoded leaf value.
type Value struct {
	Path  string
	Type  string
	Int   int64
	Float float64
	Str   string
	IsF   bool
	IsStr bool
}

// leaf describes where a resolved path points.
type leaf struct {
	off  int
	size int
	typ  string
	dims []int // remaining dimensions (for a whole char/namechar array)
}

// resolve finds a field path like "item_common.pile_num_max" or
// "id_prop_storage[2]" or "addons[1].id".
func (r *Record) resolve(path string) (leaf, error) {
	if r.st == nil {
		return leaf{}, fmt.Errorf("no layout for data type %d", r.DT)
	}
	fields := r.st.Fields
	base := 0
	parts := strings.Split(path, ".")
	for pi, part := range parts {
		name, idx := part, []int(nil)
		if k := strings.IndexByte(part, '['); k >= 0 {
			name = part[:k]
			for _, s := range strings.Split(strings.TrimSuffix(part[k+1:], "]"), "][") {
				n, err := strconv.Atoi(s)
				if err != nil {
					return leaf{}, fmt.Errorf("bad index in %q", part)
				}
				idx = append(idx, n)
			}
		}
		var f *Field
		for i := range fields {
			if fields[i].Name == name {
				f = &fields[i]
				break
			}
		}
		if f == nil {
			return leaf{}, fmt.Errorf("no field %q in %s", name, r.Type)
		}
		elem := f.Size
		total := 1
		for _, d := range f.Dims {
			total *= d
		}
		if total > 0 {
			elem = f.Size / total
		}
		off := base + f.Off
		if len(idx) > len(f.Dims) {
			return leaf{}, fmt.Errorf("too many indexes for %q", name)
		}
		for d := range idx {
			if idx[d] < 0 || idx[d] >= f.Dims[d] {
				return leaf{}, fmt.Errorf("index %d out of range for %q", idx[d], name)
			}
		}
		// row-major offset
		mul := elem
		for d := len(f.Dims) - 1; d >= 0; d-- {
			if d < len(idx) {
				off += idx[d] * mul
			}
			mul *= f.Dims[d]
		}
		rest := f.Dims[len(idx):]
		size := elem
		for _, d := range rest {
			size *= d
		}
		children := f.Fields
		if len(children) == 0 {
			if st, ok := r.s.Structs[f.Type]; ok && !st.Scalar && len(st.Fields) > 0 {
				children = st.Fields
			}
		}
		if pi == len(parts)-1 {
			return leaf{off: off, size: size, typ: f.Type, dims: rest}, nil
		}
		if len(children) == 0 || len(rest) > 0 {
			return leaf{}, fmt.Errorf("%q is not a struct", part)
		}
		fields = children
		// ptype /o prints the fields of an inline struct in the frame of the
		// enclosing struct, except for an array of inline structs, whose fields
		// are relative to the element; fields of a named type are relative.
		if len(f.Fields) > 0 && len(f.Dims) == 0 {
			base = off - f.Off
		} else {
			base = off
		}
	}
	return leaf{}, errors.New("empty path")
}

// Int reads an integer field.
func (r *Record) Int(path string) (int64, error) {
	l, err := r.resolve(path)
	if err != nil {
		return 0, err
	}
	if l.off+l.size > len(r.Raw) {
		return 0, fmt.Errorf("%s: outside record", path)
	}
	b := r.Raw[l.off:]
	signed := !strings.HasPrefix(l.typ, "unsigned") && l.typ != "namechar" && !strings.HasPrefix(l.typ, "uint")
	switch l.size {
	case 1:
		if signed {
			return int64(int8(b[0])), nil
		}
		return int64(b[0]), nil
	case 2:
		v := binary.LittleEndian.Uint16(b)
		if signed {
			return int64(int16(v)), nil
		}
		return int64(v), nil
	case 4:
		if l.typ == "float" {
			return int64(math.Float32frombits(binary.LittleEndian.Uint32(b))), nil
		}
		v := binary.LittleEndian.Uint32(b)
		if signed {
			return int64(int32(v)), nil
		}
		return int64(v), nil
	case 8:
		if l.typ == "double" {
			return int64(math.Float64frombits(binary.LittleEndian.Uint64(b))), nil
		}
		return int64(binary.LittleEndian.Uint64(b)), nil
	}
	return 0, fmt.Errorf("%s: %d bytes is not a number", path, l.size)
}

// Float reads a float field (integers are converted).
func (r *Record) Float(path string) (float64, error) {
	l, err := r.resolve(path)
	if err != nil {
		return 0, err
	}
	if l.off+l.size > len(r.Raw) {
		return 0, fmt.Errorf("%s: outside record", path)
	}
	switch {
	case l.typ == "float" && l.size == 4:
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(r.Raw[l.off:]))), nil
	case l.typ == "double" && l.size == 8:
		return math.Float64frombits(binary.LittleEndian.Uint64(r.Raw[l.off:])), nil
	}
	v, err := r.Int(path)
	return float64(v), err
}

// Str reads a namechar (UTF-16) or char array field.
func (r *Record) Str(path string) (string, error) {
	l, err := r.resolve(path)
	if err != nil {
		return "", err
	}
	if l.off+l.size > len(r.Raw) {
		return "", fmt.Errorf("%s: outside record", path)
	}
	b := r.Raw[l.off : l.off+l.size]
	if l.typ == "char" {
		if i := bytes.IndexByte(b, 0); i >= 0 {
			b = b[:i]
		}
		return string(b), nil
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u)), nil
}

// Map decodes the whole record into a nested map (arrays as slices); zero
// values are kept so the shape matches the struct.
func (r *Record) Map() map[string]any {
	if r.st == nil {
		return map[string]any{"_raw_len": len(r.Raw)}
	}
	return decodeFields(r.s, r.Raw, r.st.Fields, 0)
}

func decodeFields(s *Schema, raw []byte, fields []Field, base int) map[string]any {
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		off := base + f.Off
		out[f.Name] = decodeField(s, raw, f, off)
	}
	return out
}

func decodeField(s *Schema, raw []byte, f Field, off int) any {
	total := 1
	for _, d := range f.Dims {
		total *= d
	}
	elem := f.Size
	if total > 0 && len(f.Dims) > 0 {
		elem = f.Size / total
	}
	one := func(o int) any {
		if len(f.Fields) > 0 {
			// inline nested struct: child offsets are absolute for element 0
			return decodeFields(s, raw, f.Fields, o-f.Off)
		}
		if st, ok := s.Structs[f.Type]; ok && !st.Scalar && len(st.Fields) > 0 {
			return decodeFields(s, raw, st.Fields, o)
		}
		return scalar(raw, o, elem, f.Type)
	}
	if len(f.Dims) == 0 {
		return one(off)
	}
	if (f.Type == "namechar" || f.Type == "char") && len(f.Dims) == 1 {
		end := off + f.Size
		if end > len(raw) {
			return nil
		}
		b := raw[off:end]
		if f.Type == "char" {
			if i := bytes.IndexByte(b, 0); i >= 0 {
				b = b[:i]
			}
			return string(b)
		}
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			c := binary.LittleEndian.Uint16(b[i:])
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		return string(utf16.Decode(u))
	}
	// flatten multi-dim arrays row-major into nested slices
	var build func(d, o int) any
	build = func(d, o int) any {
		n := f.Dims[d]
		stride := elem
		for _, x := range f.Dims[d+1:] {
			stride *= x
		}
		arr := make([]any, n)
		for i := 0; i < n; i++ {
			if d == len(f.Dims)-1 {
				arr[i] = one(o + i*stride)
			} else {
				arr[i] = build(d+1, o+i*stride)
			}
		}
		return arr
	}
	return build(0, off)
}

func scalar(raw []byte, off, size int, typ string) any {
	if off < 0 || off+size > len(raw) {
		return nil
	}
	b := raw[off:]
	signed := !strings.HasPrefix(typ, "unsigned") && typ != "namechar" && !strings.HasPrefix(typ, "uint")
	switch size {
	case 1:
		if signed {
			return int8(b[0])
		}
		return b[0]
	case 2:
		v := binary.LittleEndian.Uint16(b)
		if signed {
			return int16(v)
		}
		return v
	case 4:
		if typ == "float" {
			f := math.Float32frombits(binary.LittleEndian.Uint32(b))
			if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
				return nil
			}
			return f
		}
		v := binary.LittleEndian.Uint32(b)
		if signed {
			return int32(v)
		}
		return v
	case 8:
		if typ == "double" {
			return math.Float64frombits(binary.LittleEndian.Uint64(b))
		}
		v := binary.LittleEndian.Uint64(b)
		if signed {
			return int64(v)
		}
		return v
	}
	return fmt.Sprintf("%x", b[:size])
}
