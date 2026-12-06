package gamedata

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// gs.conf / ext*.conf: INI files, "#" comments, "key = value" (values may
// contain ";" lists, so ";" is not a comment).

// Conf is a parsed INI file: section -> key -> value (keys keep their case;
// look-ups are case-insensitive).
type Conf struct {
	Sections map[string]map[string]string
	Order    []string
}

// LoadConf reads gs.conf or extN.conf.
func LoadConf(path string) (*Conf, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c := &Conf{Sections: map[string]map[string]string{}}
	sec := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			sec = strings.TrimSpace(line[1 : len(line)-1])
			if _, ok := c.Sections[sec]; !ok {
				c.Sections[sec] = map[string]string{}
				c.Order = append(c.Order, sec)
			}
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if c.Sections[sec] == nil {
			c.Sections[sec] = map[string]string{}
			c.Order = append(c.Order, sec)
		}
		if i := strings.Index(v, "#"); i >= 0 {
			v = v[:i]
		}
		c.Sections[sec][strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return c, sc.Err()
}

// Get returns a value ("" when missing).
func (c *Conf) Get(section, key string) string {
	for s, kv := range c.Sections {
		if !strings.EqualFold(s, section) {
			continue
		}
		for k, v := range kv {
			if strings.EqualFold(k, key) {
				return v
			}
		}
	}
	return ""
}

// Int returns a value as int (def when missing or bad).
func (c *Conf) Int(section, key string, def int) int {
	if n, err := strconv.Atoi(c.Get(section, key)); err == nil {
		return n
	}
	return def
}

// IntList splits a list value on ";", "," and spaces ("02;03;04;" or "19 20 21").
func (c *Conf) IntList(section, key string) []int {
	v := c.Get(section, key)
	var out []int
	for _, f := range strings.FieldsFunc(v, func(r rune) bool { return r == ';' || r == ',' || r == ' ' || r == '\t' }) {
		if n, err := strconv.Atoi(f); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// WorldConfig is the [WorldConfig] section of an ext*.conf (one gs line).
type WorldConfig struct {
	AllWorlds     []int
	GeneralWorlds []int
	HomeWorlds    []int
	ChaosMaze     []int
	Disabled      []int // [SpawnController] disable
}

// LineWorlds reads the world lists of an ext*.conf.
func (c *Conf) LineWorlds() WorldConfig {
	return WorldConfig{
		AllWorlds:     c.IntList("WorldConfig", "all_worlds"),
		GeneralWorlds: c.IntList("WorldConfig", "general_worlds"),
		HomeWorlds:    c.IntList("WorldConfig", "home_worlds"),
		ChaosMaze:     c.IntList("WorldConfig", "chaos_maze"),
		Disabled:      c.IntList("SpawnController", "disable"),
	}
}
