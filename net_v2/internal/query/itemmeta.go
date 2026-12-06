package query

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// Item meta for auction filters, read from data_base.bytes like the original
// query server (AuctionFilters::Init over the item essence types 51, 60, 62,
// 63, 75, 76, 77; GetItemUseLevel / GetItemQuality / GetItemClass functors).
//
// Offsets inside the inflated essence record (2026-12-06, from query binary):
//
//	use level: type 51 int32 @0x38, other types 0
//	quality:   51 @0xe0, 60 @0xd0, 63 @0x50, 62 @0x08, 75/76/77 @0x0c (int32)
//	class:     three int32 (low byte used) at base, base+4, base+8:
//	           51 @0xfc, 60 @0xec, 63 @0x6c, 62 @0x24, 75/76/77 @0x28
type itemMetaLayout struct {
	useLevel int // -1: none
	quality  int
	class    int
}

var itemMetaLayouts = map[int]itemMetaLayout{
	51: {0x38, 0xe0, 0xfc},
	60: {-1, 0xd0, 0xec},
	62: {-1, 0x08, 0x24},
	63: {-1, 0x50, 0x6c},
	75: {-1, 0x0c, 0x28},
	76: {-1, 0x0c, 0x28},
	77: {-1, 0x0c, 0x28},
}

// Order of the original type map; the first type holding an id wins.
var itemMetaTypeOrder = []int{51, 60, 63, 62, 76, 75, 77}

// LoadItemMeta reads use level, quality and class of every auctionable item
// from data_base.bytes: 8 byte header, then one section per data type (count,
// record size, count x (id u32, len u16), blob size, zlib records).
func LoadItemMeta(path string) (map[uint32]ItemMeta, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	type rec struct {
		id   uint32
		data []byte
	}
	sections := map[int][]rec{}
	o, dt := 8, 1
	for o+8 <= len(b) {
		n := int(binary.LittleEndian.Uint32(b[o:]))
		if n > 200000 || o+8+6*n+4 > len(b) {
			break
		}
		o += 8
		if n > 0 {
			idx := o
			o += 6 * n
			blob := int(binary.LittleEndian.Uint32(b[o:]))
			o += 4
			if o+blob > len(b) {
				return nil, fmt.Errorf("data_base: section %d cut off", dt)
			}
			if _, want := itemMetaLayouts[dt]; want {
				p := o
				list := make([]rec, 0, n)
				for i := 0; i < n; i++ {
					id := binary.LittleEndian.Uint32(b[idx+6*i:])
					l := int(binary.LittleEndian.Uint16(b[idx+6*i+4:]))
					if p+l > o+blob {
						return nil, fmt.Errorf("data_base: record %d of section %d cut off", id, dt)
					}
					list = append(list, rec{id, b[p : p+l]})
					p += l
				}
				sections[dt] = list
			}
			o += blob
		}
		dt++
	}
	if dt <= 1 {
		return nil, errors.New("data_base: no sections")
	}
	out := make(map[uint32]ItemMeta)
	for _, typ := range itemMetaTypeOrder {
		lay := itemMetaLayouts[typ]
		for _, r := range sections[typ] {
			if _, dup := out[r.id]; dup {
				continue
			}
			raw, err := inflateRecord(r.data)
			if err != nil {
				continue
			}
			m := ItemMeta{ID: r.id}
			if lay.useLevel >= 0 {
				m.UseLevel = uint16(le32(raw, lay.useLevel))
			}
			m.Quality = uint8(le32(raw, lay.quality))
			m.Class0 = uint8(le32(raw, lay.class))
			m.Class1 = uint8(le32(raw, lay.class+4))
			m.Class2 = uint8(le32(raw, lay.class+8))
			out[r.id] = m
		}
	}
	return out, nil
}

func le32(b []byte, off int) uint32 {
	if off < 0 || off+4 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint32(b[off:])
}

func inflateRecord(b []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}
