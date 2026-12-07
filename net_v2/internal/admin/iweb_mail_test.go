package admin

import (
	"path/filepath"
	"sync"
	"testing"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

// fakeIWEBMailLive adds the optional mail calls (ctrl/iweb_mail_ext.go).
type fakeIWEBMailLive struct {
	*fakeIWEBLive
	mu       sync.Mutex
	whole    []uproto.Mail
	lmin     uint8
	lmax     uint8
	recent   []int64
	templTid int32
	forbid   map[int32]bool
}

func (f *fakeIWEBMailLive) IWEBTemplateMail(tid int32, m *uproto.Mail) bool {
	f.templTid = tid
	if tid != 10720 {
		return false
	}
	m.AttachObjs = append(m.AttachObjs, uproto.RoleItem{Id: 5001, TotalCount: 3, Proctype: 0x20000010})
	m.AttachMoney = 77
	return true
}
func (f *fakeIWEBMailLive) IWEBRecentRoles() []int64         { return f.recent }
func (f *fakeIWEBMailLive) IWEBWholeServerMailRunning() bool { return false }
func (f *fakeIWEBMailLive) AdminSendMailWholeServer(m uproto.Mail, lmin, lmax uint8) error {
	f.mu.Lock()
	f.whole = append(f.whole, m)
	f.lmin, f.lmax = lmin, lmax
	f.mu.Unlock()
	return nil
}

func (f *fakeIWEBMailLive) IWEBSetLineForbid(line int32, forbid bool) {
	f.mu.Lock()
	if f.forbid == nil {
		f.forbid = map[int32]bool{}
	}
	f.forbid[line] = forbid
	f.mu.Unlock()
}
func (f *fakeIWEBMailLive) IWEBLineForbidden(line int32) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.forbid[line]
}

func lastSysMail(t *testing.T, st *store.Store, role int64) (uproto.Mail, int) {
	t.Helper()
	var mb uproto.MailBox
	_ = st.ReadTx(func(tx *store.Tx) error {
		raw, _, _ := tx.Get("mailbox", uproto.KeyI64(role))
		return decodeMsg(raw, &mb)
	})
	if len(mb.SysMails) == 0 {
		return uproto.Mail{}, 0
	}
	return mb.SysMails[len(mb.SysMails)-1], len(mb.SysMails)
}

func TestIWEBMailToPlayerExtras(t *testing.T) {
	adm, _, fl, st := liveTestAdmin(t)
	dbPath := filepath.Join(t.TempDir(), "data_base.bytes")
	writeTestDataBase(t, dbPath)
	live := &fakeIWEBMailLive{fakeIWEBLive: &fakeIWEBLive{fakeLive: fl, listen: "127.0.0.1:0", baseData: dbPath}, recent: []int64{65538}}
	adm.live = live
	w, err := adm.StartIWEB(live)
	if err != nil || w == nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(w.Close)
	k := dialIWEB(t, w)

	// reputation: exp 0 -> id<<32|value, attribute 0x40
	mustHave(t, k.cmd("MailToPlayer", "title", "t", "context", "c", "playerid", "65538",
		"reputation_id", "7", "reputation", "30", "exp", "0"), `return="true"`)
	mustHave(t, k.read(), `return="true"`)
	m, n := lastSysMail(t, st, 65538)
	if m.AttachExp != 7<<32|30 || m.Header.Attribute&0x40 == 0 || m.Header.Attribute&0x10 != 0 {
		t.Fatalf("reputation mail %+v", m.Header)
	}

	// role list: accepted, then one answer per role
	mustHave(t, k.cmd("MailToPlayer", "title", "t", "context", "c", "playerid", "65538,70000", "money", "5"), `return="true"`)
	mustHave(t, k.read(), `return="true"`)
	mustHave(t, k.read(), `return="false"`, `invalid char`)
	if _, n2 := lastSysMail(t, st, 65538); n2 != n+1 {
		t.Fatalf("list mail count %d -> %d", n, n2)
	}

	// mailtid: template attachments, own item ignored
	mustHave(t, k.cmd("MailToPlayer", "title", "Сезон", "context", "c", "playerid", "65538", "mailtid", "10720",
		"itemid", "7", "itemnum", "1"), `return="true"`)
	mustHave(t, k.read(), `return="true"`)
	m, _ = lastSysMail(t, st, 65538)
	if live.templTid != 10720 || m.AttachMoney != 77 || len(m.AttachObjs) != 1 || m.AttachObjs[0].Id != 5001 ||
		uproto.DecodeUTF16LE(m.Header.Title) != "Сезон" {
		t.Fatalf("template mail %+v", m)
	}

	// -2: whole server, item id/count = level range
	mustHave(t, k.cmd("MailToPlayer", "title", "t", "context", "c", "playerid", "-2", "itemid", "30", "itemnum", "60", "money", "9"), `return="true"`)
	mustHave(t, k.read(), `return="true"`)
	live.mu.Lock()
	if len(live.whole) != 1 || live.lmin != 30 || live.lmax != 60 || len(live.whole[0].AttachObjs) != 0 || live.whole[0].AttachMoney != 9 {
		t.Fatalf("whole server %+v %d-%d", live.whole, live.lmin, live.lmax)
	}
	live.mu.Unlock()

	// -3: recently online roles
	mustHave(t, k.cmd("MailToPlayer", "title", "t", "context", "c", "playerid", "-3", "money", "11"), `return="true"`)
	mustHave(t, k.read(), `return="true"`)
	if m, _ = lastSysMail(t, st, 65538); m.AttachMoney != 11 {
		t.Fatalf("recent mail %+v", m)
	}

	// ForbidLine / AllowLine
	mustHave(t, k.cmd("ForbidLine", "line", "1"), `return="true"`)
	if !live.IWEBLineForbidden(1) {
		t.Fatal("line 1 not forbidden")
	}
	mustHave(t, k.cmd("AllowLine", "line", "1"), `return="true"`)
	if live.IWEBLineForbidden(1) {
		t.Fatal("line 1 still forbidden")
	}
}
