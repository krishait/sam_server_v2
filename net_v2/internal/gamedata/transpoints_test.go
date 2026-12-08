package gamedata

import (
	"os"
	"testing"
	"unicode/utf16"
)

func utf16le(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := []byte{0xff, 0xfe}
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}

func TestTransPointsUTF16(t *testing.T) {
	src := "<InstanceList>\r\n<Instance id=\"2\" noLoading=\"true\"><path><![CDATA[MapRes&J2]]></path>" +
		"<transPoint id = \"0\" posX = \"-93\" posY = \"3.2\" posZ = \"-138\" radius = \"4\" /></Instance>" +
		"<Instance id=\"17\"><transPoint id=\"1\" posX=\"168.42\" posY=\"3.3\" posZ=\"-0.42\" radius=\"3\"/>" +
		"<transPoint id=\"2\" posX=\"-175.23\" posY=\"3.3\" posZ=\"-6.94\" radius=\"3\"/></Instance>" +
		"<Instance id=\"7\"><path>x</path></Instance></InstanceList>"
	for _, b := range [][]byte{utf16le(src), []byte(src)} {
		m, err := ParseTransPoints(b)
		if err != nil {
			t.Fatal(err)
		}
		if len(m) != 2 || len(m[17]) != 2 || len(m[7]) != 0 {
			t.Fatalf("worlds: %+v", m)
		}
		p, ok := FindTransPoint(m, 2, 0)
		if !ok || p.X != -93 || p.Y != 3.2 || p.Z != -138 || p.Radius != 4 {
			t.Fatalf("2/0: %+v %v", p, ok)
		}
		if p, ok := FindTransPoint(m, 17, 2); !ok || p.X != -175.23 {
			t.Fatalf("17/2: %+v", p)
		}
		if _, ok := FindTransPoint(m, 17, 0); ok {
			t.Fatal("17/0 must not exist (exact id, like the gs)")
		}
	}
}

// GAMEDATA_INSTANCE_XML=.../InstanceInfoConfig.xml
func TestTransPointsReal(t *testing.T) {
	path := os.Getenv("GAMEDATA_INSTANCE_XML")
	if path == "" {
		t.Skip("GAMEDATA_INSTANCE_XML not set")
	}
	m, err := LoadTransPoints(path)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, v := range m {
		n += len(v)
	}
	t.Logf("%d worlds, %d transpoints", len(m), n)
	if len(m) == 0 {
		t.Fatal("no transpoints")
	}
}
