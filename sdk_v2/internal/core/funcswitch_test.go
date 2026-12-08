package core

import (
	"os"
	"path/filepath"
	"testing"

	"samsdk/internal/config"
	"samsdk/internal/gnet"
	"samsdk/internal/goods"
	"samsdk/internal/store"
)

type fsSession struct{ frames [][]byte }

func (f *fsSession) Send(ptype uint32, payload []byte) error {
	if ptype == gnet.TypeSyncFunctionSwitch {
		f.frames = append(f.frames, payload)
	}
	return nil
}
func (f *fsSession) Close()       {}
func (f *fsSession) Peer() string { return "test" }

const fsXML = `<FunctionCtrl><FunctionGroup name="default">` +
	`<function name="A" tag="0"> 1 </function><function name="B" tag="3"> 0 </function>` +
	`</FunctionGroup></FunctionCtrl>`

// A ctrl gets the group map after AnnounceBillClusterid; a changed file is
// sent again to every ctrl on reload; a broken file keeps the old list.
func TestFuncSwitchSentToCtrl(t *testing.T) {
	dir := t.TempDir()
	xmlPath := filepath.Join(dir, "funcswitch.xml")
	if err := os.WriteFile(xmlPath, []byte(fsXML), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.FuncSwitchXML = xmlPath
	cfg.SendFuncSwitch = true
	st, err := store.Open(filepath.Join(dir, "billing.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	b := New(cfg, st, goods.NewCatalog(filepath.Join(dir, "Charge.xml")))

	s := &fsSession{}
	if err := b.Attach(gnet.AnnounceBillClusterid{ClusterID: 3}, s); err != nil {
		t.Fatal(err)
	}
	decode := func(p []byte) map[string][][2]int32 {
		t.Helper()
		outer := gnet.NewReader(p)
		r := gnet.NewReader(outer.Octets())
		out := map[string][][2]int32{}
		n := r.CompactUint()
		for i := uint32(0); i < n; i++ {
			name := string(r.Octets())
			c := r.CompactUint()
			for j := uint32(0); j < c; j++ {
				out[name] = append(out[name], [2]int32{r.I32(), r.I32()})
			}
		}
		if outer.Err() != nil || r.Err() != nil {
			t.Fatalf("decode: %v %v", outer.Err(), r.Err())
		}
		return out
	}
	if len(s.frames) != 1 {
		t.Fatalf("frames %d", len(s.frames))
	}
	if g := decode(s.frames[0]); len(g) != 1 || len(g["default"]) != 2 || g["default"][1] != [2]int32{3, 0} {
		t.Fatalf("groups %v", g)
	}

	b.ReloadFuncSwitch() // unchanged: nothing sent
	_ = os.WriteFile(xmlPath, []byte("<FunctionCtrl><FunctionGroup>"), 0o644)
	b.ReloadFuncSwitch() // broken: old list kept, nothing sent
	if len(s.frames) != 1 {
		t.Fatalf("frames after unchanged/broken reload %d", len(s.frames))
	}
	_ = os.WriteFile(xmlPath, []byte(`<FunctionCtrl><FunctionGroup name="default"><function name="A" tag="0">0</function></FunctionGroup></FunctionCtrl>`), 0o644)
	b.ReloadFuncSwitch()
	if len(s.frames) != 2 {
		t.Fatalf("frames after reload %d", len(s.frames))
	}
	if g := decode(s.frames[1]); g["default"][0] != [2]int32{0, 0} {
		t.Fatalf("reloaded groups %v", g)
	}

	cfg.SendFuncSwitch = false
	s2 := &fsSession{}
	_ = b.Attach(gnet.AnnounceBillClusterid{ClusterID: 4}, s2)
	if len(s2.frames) != 0 {
		t.Fatal("sent with send_funcswitch off")
	}
}
