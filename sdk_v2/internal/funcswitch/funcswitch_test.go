package funcswitch

import (
	"strings"
	"testing"

	"samsdk/internal/gnet"
)

// The layout of the old billing's funcswitch.xml (comments in GBK).
const sample = "<?xml version=\"1.0\" ?>\n<FunctionCtrl>\n<!-- \xc4\xac\xc8\xcf default -->\n" +
	"<FunctionGroup name=\"default\">\n" +
	"\t<function name=\"CashConfirm\" tag=\"0\">\t0\t</function>\n" +
	"\t<function name=\"GiftCard\" tag=\"1\">\t1\t</function>\n" +
	"\t<function name=\"Battle\" tag=\"2\">\t1\t</function>\n" +
	"\t<function name=\"OpenSpread\" tag=\"16\">\t1\t</function>\n" +
	"</FunctionGroup>\n" +
	"<FunctionGroup name=\"Androd\">\n" +
	"\t<function name=\"OpenSpread\" tag=\"16\"> 0 </function>\n" +
	"\t<function name=\"CashConfirm\" tag=\"0\"> 1 </function>\n" +
	"</FunctionGroup>\n</FunctionCtrl>\n"

func TestParseFillsDefaults(t *testing.T) {
	s, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	a := s.Groups["Androd"]
	want := []Pair{{0, 1}, {1, 1}, {2, 1}, {16, 0}}
	if len(a) != len(want) {
		t.Fatalf("Androd = %v", a)
	}
	for i := range want {
		if a[i] != want[i] {
			t.Fatalf("Androd = %v, want %v", a, want)
		}
	}
	if m, ok := s.Mask("default"); !ok || m != 0x10006 {
		t.Fatalf("default mask %#x %v", m, ok)
	}
	if m, _ := s.Mask("Androd"); m != 0x7 {
		t.Fatalf("Androd mask %#x", m)
	}
	if _, ok := s.Mask("FUNCTION_GROUP"); ok {
		t.Fatal("unknown group found")
	}
}

// Encode is CompactUint(groups) + per group (by name) Octets(name),
// CompactUint(n), n x (i32 tag, i32 value); it is what ctrl decodes.
func TestEncodeLayout(t *testing.T) {
	s, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	r := gnet.NewReader(s.Encode())
	if n := r.CompactUint(); n != 2 {
		t.Fatalf("groups %d", n)
	}
	got := map[string][]Pair{}
	order := []string{}
	for i := 0; i < 2; i++ {
		name := string(r.Octets())
		order = append(order, name)
		cnt := r.CompactUint()
		for j := uint32(0); j < cnt; j++ {
			got[name] = append(got[name], Pair{r.I32(), r.I32()})
		}
	}
	if r.Err() != nil || order[0] != "Androd" || order[1] != "default" || len(got["default"]) != 4 || got["Androd"][3] != (Pair{16, 0}) {
		t.Fatalf("decoded %v %v err=%v", order, got, r.Err())
	}
}

func TestParseErrors(t *testing.T) {
	grp := func(name, body string) string {
		return `<FunctionGroup name="` + name + `">` + body + `</FunctionGroup>`
	}
	fn := func(name, tag, v string) string {
		return `<function name="` + name + `" tag="` + tag + `">` + v + `</function>`
	}
	cases := map[string]string{
		"no default value":    grp("default", fn("A", "0", "1")) + grp("X", fn("B", "1", "1")),
		"duplicated function": grp("default", fn("A", "0", "1")+fn("A", "1", "1")),
		"duplicated tag":      grp("default", fn("A", "0", "1")+fn("B", "0", "1")),
		"mismatched tag":      grp("default", fn("A", "0", "1")) + grp("X", fn("A", "3", "1")),
		"value not found":     grp("default", fn("A", "0", "  ")),
		"is not support":      grp("default", fn("A", "0", "2")),
		"`tag` attribute":     grp("default", `<function name="A">1</function>`),
		"group `name`":        `<FunctionGroup>` + fn("A", "0", "1") + `</FunctionGroup>`,
	}
	for want, body := range cases {
		_, err := Parse([]byte("<FunctionCtrl>" + body + "</FunctionCtrl>"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v", want, err)
		}
	}
	if _, err := Parse(nil); err == nil {
		t.Error("empty file accepted")
	}
}
