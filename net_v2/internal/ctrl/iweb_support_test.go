package ctrl

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/uproto"
)

func TestAccountForbidStore(t *testing.T) {
	s := NewServer(DefaultConfig(), nil)
	now := int32(time.Now().Unix())
	s.AdminApplyAccountForbid("acc1", []uproto.RoleForbid{{Type: ForbidLogin, Time: 600, CreateTime: now}})
	if _, ok := activeForbid(s.accountForbidList([]byte("acc1")), ForbidLogin, int64(now)); !ok {
		t.Fatal("login ban not kept")
	}
	if l := s.accountForbidList([]byte("acc2")); len(l) != 0 {
		t.Fatalf("other account banned: %+v", l)
	}
	s.AdminApplyAccountForbid("acc1", nil)
	if l := s.accountForbidList([]byte("acc1")); len(l) != 0 {
		t.Fatalf("ban not lifted: %+v", l)
	}
}

func TestLoadItemTableErrors(t *testing.T) {
	if _, err := LoadItemTable(filepath.Join(t.TempDir(), "missing.bytes")); err == nil {
		t.Fatal("missing file accepted")
	}
	p := filepath.Join(t.TempDir(), "short.bytes")
	_ = os.WriteFile(p, []byte{1, 0, 0, 0, 2, 0, 0, 0}, 0o644)
	if _, err := LoadItemTable(p); err == nil {
		t.Fatal("empty data_base accepted")
	}
	var tab ItemTable
	if _, ok := tab.MailItem(5, 1); ok {
		t.Fatal("nil table gave an item")
	}
}
