package query

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"samnet/internal/uproto"
)

type ItemMeta struct {
	ID       uint32
	Name     string
	NameLow  string
	UseLevel uint16
	Quality  uint8
	Class0   uint8
	Class1   uint8
	Class2   uint8
}

// QueryConfig holds [queryserver] and [template] settings parsed from query's gamesys.conf.
type QueryConfig struct {
	Listen   string
	DataFile string
	NameFile string
	PageSize int
}

// LoadQueryINI parses [queryserver] and [template] sections from a legacy query gamesys.conf.
func LoadQueryINI(path string) (QueryConfig, error) {
	qc := QueryConfig{
		Listen:   "127.0.0.1:31600",
		PageSize: 18,
	}
	f, err := os.Open(path)
	if err != nil {
		return qc, err
	}
	defer f.Close()

	baseDir := filepath.Dir(path)
	section := ""
	host := "127.0.0.1"
	port := 31600

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.TrimSpace(line[eq+1:])
		switch section {
		case "queryserver":
			switch k {
			case "address":
				host = v
			case "port":
				if p, err := strconv.Atoi(v); err == nil {
					port = p
				}
			}
		case "template":
			switch k {
			case "data_file":
				if filepath.IsAbs(v) {
					qc.DataFile = v
				} else {
					qc.DataFile = filepath.Join(baseDir, v)
				}
			case "name_file":
				if filepath.IsAbs(v) {
					qc.NameFile = v
				} else {
					qc.NameFile = filepath.Join(baseDir, v)
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return qc, err
	}
	qc.Listen = fmt.Sprintf("%s:%d", host, port)
	return qc, nil
}

// LoadNameEssence parses data_name_essence.bytes:
// [4B LE count] followed by count * ([4B LE id][4B LE charLen][charLen*2 UTF-16LE bytes]).
func LoadNameEssence(path string) (map[uint32]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 4 {
		return nil, fmt.Errorf("name_essence file too small (%d bytes)", len(raw))
	}
	count := int(binary.LittleEndian.Uint32(raw[0:4]))
	off := 4
	out := make(map[uint32]string, count)
	for i := 0; i < count && off+8 <= len(raw); i++ {
		id := binary.LittleEndian.Uint32(raw[off : off+4])
		chLen := int(binary.LittleEndian.Uint32(raw[off+4 : off+8]))
		off += 8
		byteLen := chLen * 2
		if byteLen < 0 || off+byteLen > len(raw) {
			break
		}
		name := uproto.DecodeUTF16LE(raw[off : off+byteLen])
		name = strings.TrimRight(name, "\x00")
		out[id] = name
		off += byteLen
	}
	return out, nil
}
