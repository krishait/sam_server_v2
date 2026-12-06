// Package wdb reads UENET::DBIMPL (`dbdata/*` and `dblogs/*`) files in strict read-only mode.
package wdb

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"samnet/internal/gnet"
)

const PageSize = 4096

// Record holds one decoded (key, value) pair from a WDB table.
type Record struct {
	Key        []byte
	RawValue   []byte // Unwrapped (decompressed) OctetsStream payload
	Compressed bool
}

type TableData struct {
	Name            string
	Pages           int
	MaxPageIdx      uint32
	RootIndexIdx    uint32
	FreePageList    uint32
	LoggerLastCheck uint32
	LoggerID        uint32
	LoggerSerial    uint32
	Records         []Record
}

type WALInfo struct {
	Name        string
	Size        int64
	Pages       uint32
	LogTS       uint32
	CheckResult uint32
}

// CheckWAL inspects the sibling `dblogs/` directory (if present) next to `dbdataDir`.
func CheckWAL(dbdataDir string) ([]WALInfo, error) {
	dblogsDir := filepath.Join(filepath.Dir(dbdataDir), "dblogs")
	entries, err := os.ReadDir(dblogsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []WALInfo
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		p := filepath.Join(dblogsDir, ent.Name())
		st, err := ent.Info()
		if err != nil {
			return nil, err
		}
		if st.Size() < 48 {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		var hdr [48]byte
		_, rerr := f.Read(hdr[:])
		_ = f.Close()
		if rerr != nil {
			return nil, rerr
		}
		out = append(out, WALInfo{
			Name:        ent.Name(),
			Size:        st.Size(),
			Pages:       binary.LittleEndian.Uint32(hdr[4:8]),
			LogTS:       binary.LittleEndian.Uint32(hdr[40:44]),
			CheckResult: binary.LittleEndian.Uint32(hdr[44:48]),
		})
	}
	return out, nil
}

// ReadTable reads a single UENET::DBIMPL table file (`dbdata/<table>`) read-only and unwraps all values.
func ReadTable(path string) (*TableData, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < PageSize || len(data)%PageSize != 0 {
		return nil, fmt.Errorf("wdb %s: invalid size %d (must be non-zero multiple of %d)", path, len(data), PageSize)
	}
	numPages := len(data) / PageSize
	page := func(idx uint32) ([]byte, error) {
		if int(idx) >= numPages {
			return nil, fmt.Errorf("wdb %s: page %d out of range [0..%d)", filepath.Base(path), idx, numPages)
		}
		off := int(idx) * PageSize
		return data[off : off+PageSize], nil
	}

	p0, err := page(0)
	if err != nil {
		return nil, err
	}
	td := &TableData{
		Name:            filepath.Base(path),
		Pages:           numPages,
		FreePageList:    binary.LittleEndian.Uint32(p0[0:4]),
		MaxPageIdx:      binary.LittleEndian.Uint32(p0[4:8]),
		RootIndexIdx:    binary.LittleEndian.Uint32(p0[8:12]),
		LoggerLastCheck: binary.LittleEndian.Uint32(p0[12:16]),
		LoggerID:        binary.LittleEndian.Uint32(p0[24:28]),
		LoggerSerial:    binary.LittleEndian.Uint32(p0[28:32]),
	}

	extractRecord := func(pg uint32, pos uint16) (Record, error) {
		var rec Record
		var chunks [][]byte
		totalPayload := 0
		curPg, curPos := pg, pos
		hops := 0
		for {
			hops++
			if hops > numPages {
				return rec, fmt.Errorf("wdb %s: cyclic data_hdr chain at page %d pos %d", td.Name, curPg, curPos)
			}
			p, perr := page(curPg)
			if perr != nil {
				return rec, perr
			}
			if int(curPos)+12 > PageSize {
				return rec, fmt.Errorf("wdb %s: data_hdr out of bounds page=%d pos=%d", td.Name, curPg, curPos)
			}
			nextPg := binary.LittleEndian.Uint32(p[curPos : curPos+4])
			nextPos := binary.LittleEndian.Uint16(p[curPos+4 : curPos+6])
			sliceSize := binary.LittleEndian.Uint16(p[curPos+10 : curPos+12])
			if int(curPos)+12+int(sliceSize) > PageSize {
				return rec, fmt.Errorf("wdb %s: slice out of bounds page=%d pos=%d size=%d", td.Name, curPg, curPos, sliceSize)
			}
			chunks = append(chunks, p[int(curPos)+12:int(curPos)+12+int(sliceSize)])
			totalPayload += int(sliceSize)
			if nextPg == 0 {
				break
			}
			curPg, curPos = nextPg, nextPos
		}

		buf := make([]byte, 0, totalPayload)
		for _, ch := range chunks {
			buf = append(buf, ch...)
		}
		if len(buf) < 8 {
			return rec, fmt.Errorf("wdb %s: truncated record buf len=%d", td.Name, len(buf))
		}
		recTotal := binary.LittleEndian.Uint32(buf[0:4])
		keyLen := binary.LittleEndian.Uint32(buf[4:8])
		if int(recTotal) != len(buf) || 8+int(keyLen) > len(buf) {
			return rec, fmt.Errorf("wdb %s: record header mismatch total=%d keyLen=%d buf=%d", td.Name, recTotal, keyLen, len(buf))
		}
		key := make([]byte, keyLen)
		copy(key, buf[8:8+keyLen])
		wrappedVal := buf[8+keyLen : recTotal]
		rawVal, comp, err := gnet.UnwrapDBValue(wrappedVal)
		if err != nil {
			return rec, fmt.Errorf("wdb %s: %w", td.Name, err)
		}
		return Record{
			Key:        key,
			RawValue:   rawVal,
			Compressed: comp,
		}, nil
	}

	if td.RootIndexIdx != 0 {
		visited := make([]bool, numPages)
		var walk func(pidx uint32) error
		walk = func(pidx uint32) error {
			if int(pidx) >= numPages {
				return fmt.Errorf("wdb %s: index page %d out of range", td.Name, pidx)
			}
			if visited[pidx] {
				return fmt.Errorf("wdb %s: cycle on index page %d", td.Name, pidx)
			}
			visited[pidx] = true
			p, perr := page(pidx)
			if perr != nil {
				return perr
			}
			lPos := binary.LittleEndian.Uint16(p[0xFE0+10 : 0xFE0+12])
			rPos := binary.LittleEndian.Uint16(p[0xFE0+12 : 0xFE0+14])
			if rPos < lPos || int(rPos)*16 > 0xFE0 {
				return fmt.Errorf("wdb %s: bad index bounds l=%d r=%d on page %d", td.Name, lPos, rPos, pidx)
			}
			for i := lPos; i < rPos; i++ {
				off := int(i) * 16
				childIdx := binary.LittleEndian.Uint32(p[off : off+4])
				valPg := binary.LittleEndian.Uint32(p[off+4 : off+8])
				valPos := binary.LittleEndian.Uint16(p[off+14 : off+16])
				if childIdx != 0 {
					if err := walk(childIdx); err != nil {
						return err
					}
				}
				rec, rerr := extractRecord(valPg, valPos)
				if rerr != nil {
					return rerr
				}
				td.Records = append(td.Records, rec)
			}
			rChild := binary.LittleEndian.Uint32(p[int(rPos)*16 : int(rPos)*16+4])
			if rChild != 0 {
				if err := walk(rChild); err != nil {
					return err
				}
			}
			return nil
		}
		if err := walk(td.RootIndexIdx); err != nil {
			return nil, err
		}
	}

	return td, nil
}

// ReadAllTables reads all regular table files in `dbdataDir` sorted by name.
func ReadAllTables(dbdataDir string) ([]*TableData, error) {
	entries, err := os.ReadDir(dbdataDir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	out := make([]*TableData, 0, len(names))
	for _, nm := range names {
		td, err := ReadTable(filepath.Join(dbdataDir, nm))
		if err != nil {
			return nil, err
		}
		out = append(out, td)
	}
	return out, nil
}
