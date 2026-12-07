package ctrl

import (
	"os"
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

func TestIWEBRecentRoles(t *testing.T) {
	ds := startDualClusterStack(t, 1, false, "")
	s := ds.ctrl
	s.iwebNoteOffline(700001)
	s.ext.recentOff.mu.Lock()
	s.ext.recentOff.when[700002] = s.ext.recentOff.when[700001] - iwebRecentWindow - 1
	s.ext.recentOff.mu.Unlock()
	got := s.IWEBRecentRoles()
	if len(got) != 1 || got[0] != 700001 {
		t.Fatalf("recent roles %v", got)
	}
}

func TestIWEBTemplateMailRealData(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{ext: newExtManagers(nil)}
	s.setElements(el)
	var m uproto.Mail
	if !s.IWEBTemplateMail(10720, &m) || len(m.AttachObjs) != 1 || m.AttachObjs[0].Id != 2566 || m.AttachObjs[0].TotalCount != 1 {
		t.Fatalf("template 10720: %+v", m)
	}
	if s.IWEBTemplateMail(1, &uproto.Mail{}) {
		t.Fatal("unknown template accepted")
	}
}

func TestIWEBForbidLine(t *testing.T) {
	ds := startDualClusterStack(t, 1, false, "")
	s := ds.ctrl
	s.IWEBSetLineForbid(3, true)
	fr := waitCrossProto(t, ds.line, typeGMSetUrgencyGameData)
	if len(fr.payload) != 24 || fr.payload[3] != 99 || fr.payload[7] != 1 || fr.payload[15] != 3 {
		t.Fatalf("urgency frame % x", fr.payload)
	}
	if !s.IWEBLineForbidden(3) {
		t.Fatal("line 3 not marked")
	}
	s.IWEBSetLineForbid(3, false)
	fr = waitCrossProto(t, ds.line, typeGMSetUrgencyGameData)
	if fr.payload[7] != 2 || s.IWEBLineForbidden(3) {
		t.Fatalf("allow frame % x", fr.payload)
	}
}
