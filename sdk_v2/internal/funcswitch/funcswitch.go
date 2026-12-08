// Package funcswitch reads funcswitch.xml the way the old C++ billing did
// (FunctionSwitch::LoadFromFile) and builds the SyncFunctionSwitch payload.
//
// File layout:
//
//	<FunctionCtrl>
//	  <FunctionGroup name="default">
//	    <function name="CashConfirm" tag="0"> 0 </function>
//	    ...
//	  </FunctionGroup>
//	  <FunctionGroup name="Androd"> ... </FunctionGroup>
//	</FunctionCtrl>
//
// Every function must have a value in the "default" group; another group
// that leaves a function out gets the default value. A function keeps one tag
// in every group. Values are 0 or 1.
//
// The payload is the OctetsStream of map<string, vector<pair<int,int>>>:
// CompactUint(groups), then per group (sorted by name, like std::map)
// Octets(name), CompactUint(n), n x (int32 tag, int32 value), sorted by tag.
// ctrl takes the group named by gamesys.conf [CtrlServer] func_switch_group
// and sets bit `tag` of the function mask for each value 1.
package funcswitch

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"samsdk/internal/gnet"
)

// DefaultGroup holds the value of every function.
const DefaultGroup = "default"

// Pair is one function of a group.
type Pair struct {
	Tag   int32
	Value int32
}

// Set is a loaded funcswitch.xml.
type Set struct {
	Groups map[string][]Pair // sorted by tag, defaults filled in
	Names  map[int32]string  // tag -> function name
}

type xmlFunction struct {
	Name  *string `xml:"name,attr"`
	Tag   *string `xml:"tag,attr"`
	Value string  `xml:",chardata"`
}

type xmlGroup struct {
	Name      *string       `xml:"name,attr"`
	Functions []xmlFunction `xml:"function"`
}

type xmlRoot struct {
	Groups []xmlGroup `xml:"FunctionGroup"`
}

// comments may hold GBK text, which encoding/xml would refuse.
var reComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// LoadFile reads and checks a funcswitch.xml.
func LoadFile(path string) (*Set, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load file `%s` failed: %v", path, err)
	}
	return Parse(raw)
}

// Parse checks a funcswitch.xml held in memory.
func Parse(raw []byte) (*Set, error) {
	raw = reComment.ReplaceAll(raw, nil)
	d := xml.NewDecoder(bytes.NewReader(raw))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var root xmlRoot
	if err := d.Decode(&root); err != nil {
		if err == io.EOF {
			return nil, fmt.Errorf("root element not found")
		}
		return nil, err
	}

	s := &Set{Groups: map[string][]Pair{}, Names: map[int32]string{}}
	tagOf := map[string]int32{} // function name -> tag, the same in every group
	prevGroup := ""
	for _, g := range root.Groups {
		if g.Name == nil {
			return nil, fmt.Errorf("can't find group `name` attribute, prev group:%s", prevGroup)
		}
		gname := *g.Name
		prevGroup = gname
		if _, dup := s.Groups[gname]; dup {
			return nil, fmt.Errorf("group %s: duplicated group", gname)
		}
		seenName := map[string]bool{}
		seenTag := map[int32]bool{}
		list := []Pair{}
		prevFunc := ""
		for _, f := range g.Functions {
			if f.Name == nil {
				return nil, fmt.Errorf("group %s: can't find function `name` attribute, prev func:%s", gname, prevFunc)
			}
			fname := *f.Name
			prevFunc = fname
			if seenName[fname] {
				return nil, fmt.Errorf("group %s:duplicated function %s", gname, fname)
			}
			seenName[fname] = true
			if f.Tag == nil {
				return nil, fmt.Errorf("group %s:can't find `tag` attribute in function %s", gname, fname)
			}
			t, err := strconv.ParseInt(strings.TrimSpace(*f.Tag), 10, 32)
			if err != nil || t < 0 {
				return nil, fmt.Errorf("group %s:bad tag `%s` in function %s", gname, *f.Tag, fname)
			}
			tag := int32(t)
			if seenTag[tag] {
				return nil, fmt.Errorf("group %s:duplicated tag `%d` in function %s", gname, tag, fname)
			}
			seenTag[tag] = true
			if old, ok := tagOf[fname]; ok && old != tag {
				return nil, fmt.Errorf("group %s:mismatched tag `%d` of function %s (elsewhere %d)", gname, tag, fname, old)
			}
			if other, ok := s.Names[tag]; ok && other != fname {
				return nil, fmt.Errorf("group %s:mismatched tag `%d`: function %s, elsewhere %s", gname, tag, fname, other)
			}
			tagOf[fname], s.Names[tag] = tag, fname
			v := strings.TrimSpace(f.Value)
			if v == "" {
				return nil, fmt.Errorf("group %s:value not found in function %s", gname, fname)
			}
			if v != "0" && v != "1" {
				return nil, fmt.Errorf("group %s:value `%s` is not support in function %s", gname, v, fname)
			}
			list = append(list, Pair{Tag: tag, Value: int32(v[0] - '0')})
		}
		s.Groups[gname] = list
	}

	def, ok := s.Groups[DefaultGroup]
	if len(tagOf) > 0 && (!ok || len(def) != len(tagOf)) {
		return nil, fmt.Errorf("%s: one or more functions have no default value", DefaultGroup)
	}
	for name, list := range s.Groups {
		have := map[int32]bool{}
		for _, p := range list {
			have[p.Tag] = true
		}
		for _, p := range def {
			if !have[p.Tag] {
				list = append(list, p)
			}
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Tag < list[j].Tag })
		s.Groups[name] = list
	}
	return s, nil
}

// Encode is the OctetsStream of map<string, vector<pair<int,int>>>, the
// content of SyncFunctionSwitch.
func (s *Set) Encode() []byte {
	names := make([]string, 0, len(s.Groups))
	for n := range s.Groups {
		names = append(names, n)
	}
	sort.Strings(names)
	var w gnet.Writer
	w.CompactUint(uint32(len(names)))
	for _, n := range names {
		w.Octets([]byte(n))
		list := s.Groups[n]
		w.CompactUint(uint32(len(list)))
		for _, p := range list {
			w.I32(p.Tag)
			w.I32(p.Value)
		}
	}
	return w.Bytes()
}

// Mask is the function mask ctrl builds from one group (bit tag for value 1).
func (s *Set) Mask(group string) (int64, bool) {
	list, ok := s.Groups[group]
	if !ok {
		return 0, false
	}
	var m int64
	for _, p := range list {
		if p.Value == 1 && p.Tag >= 0 && p.Tag < 64 {
			m |= 1 << uint(p.Tag)
		}
	}
	return m, true
}
