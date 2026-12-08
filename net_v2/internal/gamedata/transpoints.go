package gamedata

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf16"
)

// InstanceInfoConfig.xml (gs.conf [Script] scene_xml_cfg): the client scene
// list. The gs reads only the <transPoint> landing points of each
// <Instance id="world tid"> (XMLConfigMan::world_transpoint_map), which the
// C2S transport command names by world and transpoint id.

// TransPoint is one landing point of a world.
type TransPoint struct {
	ID      int32
	X, Y, Z float32
	Radius  float32
}

// LoadTransPoints reads InstanceInfoConfig.xml: world tid -> landing points.
func LoadTransPoints(path string) (map[int32][]TransPoint, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseTransPoints(b)
}

// ParseTransPoints parses the file (UTF-16 with a BOM, as shipped, or UTF-8).
func ParseTransPoints(b []byte) (map[int32][]TransPoint, error) {
	text := decodeXMLText(b)
	var doc struct {
		Instances []struct {
			ID     string `xml:"id,attr"`
			Points []struct {
				ID     string `xml:"id,attr"`
				X      string `xml:"posX,attr"`
				Y      string `xml:"posY,attr"`
				Z      string `xml:"posZ,attr"`
				Radius string `xml:"radius,attr"`
			} `xml:"transPoint"`
		} `xml:"Instance"`
	}
	d := xml.NewDecoder(strings.NewReader(text))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil } // already decoded
	if err := d.Decode(&doc); err != nil {
		return nil, fmt.Errorf("InstanceInfoConfig: %w", err)
	}
	out := map[int32][]TransPoint{}
	for _, in := range doc.Instances {
		world, err := strconv.Atoi(strings.TrimSpace(in.ID))
		if err != nil {
			continue
		}
		for _, p := range in.Points {
			id, err := strconv.Atoi(strings.TrimSpace(p.ID))
			if err != nil {
				continue
			}
			out[int32(world)] = append(out[int32(world)], TransPoint{ID: int32(id),
				X: xmlFloat(p.X), Y: xmlFloat(p.Y), Z: xmlFloat(p.Z), Radius: xmlFloat(p.Radius)})
		}
	}
	return out, nil
}

// FindTransPoint is XMLConfigMan::GetTransPoints: the point with that id.
func FindTransPoint(m map[int32][]TransPoint, world, id int32) (TransPoint, bool) {
	for _, p := range m[world] {
		if p.ID == id {
			return p, true
		}
	}
	return TransPoint{}, false
}

func xmlFloat(s string) float32 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 32)
	return float32(f)
}

// decodeXMLText turns UTF-16 (LE/BE with a BOM) or UTF-8 bytes into text.
func decodeXMLText(b []byte) string {
	if len(b) >= 2 && (b[0] == 0xff && b[1] == 0xfe || b[0] == 0xfe && b[1] == 0xff) {
		le := b[0] == 0xff
		b = b[2:]
		u := make([]uint16, len(b)/2)
		for i := range u {
			if le {
				u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
			} else {
				u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
			}
		}
		return string(utf16.Decode(u))
	}
	return string(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}))
}
