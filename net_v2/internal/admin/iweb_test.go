package admin

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// fakeIWEBLive adds the IWEB calls to the panel's fake ctrl.
type fakeIWEBLive struct {
	*fakeLive
	listen      string
	baseData    string
	mails       []int64
	accForbid   map[string][]uproto.RoleForbid
	accApplied  map[string][]uproto.RoleForbid
	onlineCount int
}

func (f *fakeIWEBLive) NotifyNewMail(id int64, _ uint16) { f.mails = append(f.mails, id) }
func (f *fakeIWEBLive) AdminApplyAccountForbid(a string, l []uproto.RoleForbid) {
	if f.accApplied == nil {
		f.accApplied = map[string][]uproto.RoleForbid{}
	}
	f.accApplied[a] = l
}
func (f *fakeIWEBLive) SetAccountForbid(a string, l []uproto.RoleForbid) {
	if f.accForbid == nil {
		f.accForbid = map[string][]uproto.RoleForbid{}
	}
	f.accForbid[a] = l
}
func (f *fakeIWEBLive) RoleLine(id int64) int32 {
	if id == 65538 {
		return 1
	}
	return 0
}
func (f *fakeIWEBLive) OnlineCount() int { return f.onlineCount }
func (f *fakeIWEBLive) IWEBSettings() (string, string, string, int32, int32) {
	return f.listen, f.baseData, "", 2, 520038
}

// writeTestDataBase writes a data_base.bytes with item 5001 (type 62, stack 999),
// equipment 7 (type 51, stack 1), taskdice 5002 (type 59, stack 20), mount equip 5003 (type 99, stack 5),
// equipsoul 3021 (type 129, stack 50), medal 3791 (type 150, stack 9999), and servant equip 4230 (type 156, stack 10).
func writeTestDataBase(t *testing.T, path string) {
	t.Helper()
	rec := func(id uint32, size, pileOff int, pile uint32) []byte {
		raw := make([]byte, size)
		binary.LittleEndian.PutUint32(raw, id)
		binary.LittleEndian.PutUint32(raw[pileOff:], pile)
		var b bytes.Buffer
		zw := zlib.NewWriter(&b)
		_, _ = zw.Write(raw)
		_ = zw.Close()
		return b.Bytes()
	}
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, [2]uint32{1, 229089})
	for dt := 1; dt <= 156; dt++ {
		var id uint32
		var blob []byte
		size := 4
		switch dt {
		case 51:
			id, size, blob = 7, 272, rec(7, 272, 0xf0, 1)
		case 59:
			id, size, blob = 5002, 460, rec(5002, 460, 0x1ac, 20)
		case 62:
			id, size, blob = 5001, 56, rec(5001, 56, 0x18, 999)
		case 99:
			id, size, blob = 5003, 112, rec(5003, 112, 0x50, 5)
		case 129:
			id, size, blob = 3021, 132, rec(3021, 132, 0x64, 50)
		case 150:
			id, size, blob = 3791, 108, rec(3791, 108, 0x4c, 9999)
		case 156:
			id, size, blob = 4230, 112, rec(4230, 112, 0x50, 10)
		}
		if blob == nil {
			_ = binary.Write(&out, binary.LittleEndian, []int32{0, int32(size)})
			continue
		}
		_ = binary.Write(&out, binary.LittleEndian, []int32{1, int32(size)})
		_ = binary.Write(&out, binary.LittleEndian, id)
		_ = binary.Write(&out, binary.LittleEndian, uint16(len(blob)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(blob)))
		out.Write(blob)
	}
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func startTestIWEB(t *testing.T) (*IWEB, *fakeIWEBLive, *store.Store) {
	t.Helper()
	adm, _, fl, st := liveTestAdmin(t)
	dbPath := filepath.Join(t.TempDir(), "data_base.bytes")
	writeTestDataBase(t, dbPath)
	live := &fakeIWEBLive{fakeLive: fl, listen: "127.0.0.1:0", baseData: dbPath, onlineCount: 7}
	adm.live = live
	w, err := adm.StartIWEB(live)
	if err != nil || w == nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(w.Close)
	return w, live, st
}

type iwebClient struct {
	t *testing.T
	c net.Conn
}

func dialIWEB(t *testing.T, w *IWEB) *iwebClient {
	c, err := net.Dial("tcp", w.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return &iwebClient{t: t, c: c}
}

// cmd sends <root cmd_data=... a="..."></root> like Iweb.php::command and reads one reply.
func (k *iwebClient) cmd(cmd string, attrs ...string) string {
	xml := `<root cmd_data="` + cmd + `"`
	for i := 0; i+1 < len(attrs); i += 2 {
		xml += ` ` + attrs[i] + `="` + strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;").Replace(attrs[i+1]) + `"`
	}
	xml += `></root>`
	var h [4]byte
	binary.LittleEndian.PutUint32(h[:], uint32(len(xml)))
	if _, err := k.c.Write(append(h[:], xml...)); err != nil {
		k.t.Fatal(err)
	}
	return k.read()
}

func (k *iwebClient) read() string {
	_ = k.c.SetReadDeadline(time.Now().Add(3 * time.Second))
	var h [4]byte
	if _, err := io.ReadFull(k.c, h[:]); err != nil {
		k.t.Fatalf("read: %v", err)
	}
	b := make([]byte, binary.LittleEndian.Uint32(h[:]))
	if _, err := io.ReadFull(k.c, b); err != nil {
		k.t.Fatalf("read body: %v", err)
	}
	return string(b)
}

func mustHave(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Fatalf("reply %q has no %q", got, p)
		}
	}
}

func TestIWEBMailToPlayer(t *testing.T) {
	w, live, st := startTestIWEB(t)
	k := dialIWEB(t, w)

	// As Iweb.php::mail: item + resources, two answers.
	r1 := k.cmd("MailToPlayer", "title", "Нагорода", "context", "Дякуємо!", "playerid", "65538",
		"itemid", "5001", "itemnum", "50", "exp", "0", "money", "1000", "bindcash", "20", "cash", "5",
		"reputation_id", "0", "reputation", "0", "attachvipexp", "0")
	mustHave(t, r1, `cmd_data="MailToPlayer"`, `return="true"`)
	mustHave(t, k.read(), `return="true"`)
	if len(live.mails) != 1 || live.mails[0] != 65538 {
		t.Fatalf("new mail notice: %v", live.mails)
	}
	var mb uproto.MailBox
	_ = st.ReadTx(func(tx *store.Tx) error {
		raw, _, _ := tx.Get("mailbox", uproto.KeyI64(65538))
		return decodeMsg(raw, &mb)
	})
	if len(mb.SysMails) != 1 {
		t.Fatalf("mails: %+v", mb)
	}
	m := mb.SysMails[0]
	if uproto.DecodeUTF16LE(m.Header.Title) != "Нагорода" || uproto.DecodeUTF16LE(m.Context) != "Дякуємо!" ||
		m.AttachMoney != 1000 || m.AttachBindCash != 20 || m.AttachCash != 5 || len(m.AttachObjs) != 1 {
		t.Fatalf("mail: %+v", m)
	}
	it := m.AttachObjs[0]
	if it.Id != 5001 || it.TotalCount != 50 || it.MaxCount != 999 || it.Location != 0 || it.Proctype != 0x20000010 {
		t.Fatalf("item: %+v", it)
	}

	// Item without resources (Iweb.php::mailItem); equipment goes to bag 1.
	k.cmd("MailToPlayer", "title", "t", "context", "c", "playerid", "65538", "itemid", "7", "itemnum", "1")
	mustHave(t, k.read(), `return="true"`)

	// Essence types 59, 99, 129, 150, 156 must resolve Location and PileMax properly.
	checks := []struct {
		id      string
		qty     string
		wantID  int32
		wantLoc int32
		wantMax int32
	}{
		{"3791", "99", 3791, 1, 9999}, // DT 150 MEDAL_ESSENCE
		{"3021", "10", 3021, 1, 50},   // DT 129 EQUIPSOUL_ESSENCE
		{"4230", "3", 4230, 2, 10},    // DT 156 SERVANT_EQUIP_ESSENCE
		{"5002", "5", 5002, 0, 20},    // DT 59 TASKDICE_ESSENCE
		{"5003", "2", 5003, 0, 5},     // DT 99 MOUNT_EQUIP_ESSENCE
	}
	for _, tc := range checks {
		mustHave(t, k.cmd("MailToPlayer", "title", "t", "context", "c", "playerid", "65538", "itemid", tc.id, "itemnum", tc.qty), `return="true"`)
		mustHave(t, k.read(), `return="true"`)
		var latestMB uproto.MailBox
		_ = st.ReadTx(func(tx *store.Tx) error {
			raw, _, _ := tx.Get("mailbox", uproto.KeyI64(65538))
			return decodeMsg(raw, &latestMB)
		})
		last := latestMB.SysMails[len(latestMB.SysMails)-1]
		if len(last.AttachObjs) != 1 || last.AttachObjs[0].Id != tc.wantID ||
			last.AttachObjs[0].Location != tc.wantLoc || last.AttachObjs[0].MaxCount != tc.wantMax {
			t.Fatalf("item %s attachment mismatch: got %+v (want id=%d loc=%d max=%d)",
				tc.id, last.AttachObjs, tc.wantID, tc.wantLoc, tc.wantMax)
		}
	}

	// Unknown item: refused at once, nothing stored.
	mustHave(t, k.cmd("MailToPlayer", "title", "t", "context", "c", "playerid", "65538", "itemid", "999999", "itemnum", "1"),
		`return="false"`, `desc="invalid item"`)

	// No such role: accepted, then the real answer says no.
	mustHave(t, k.cmd("MailToPlayer", "title", "t", "context", "c", "playerid", "70000", "itemid", "-1", "itemnum", "0"), `return="true"`)
	mustHave(t, k.read(), `return="false"`)

	// Mailbox limit 200.
	_ = st.WriteTx(func(tx *store.Tx) error {
		mb.SysMails = make([]uproto.Mail, iwebMailboxLimit)
		return tx.Put("mailbox", uproto.KeyI64(65538), encodeMsg(&mb))
	})
	k.cmd("MailToPlayer", "title", "t", "context", "c", "playerid", "65538", "itemid", "-1", "itemnum", "0", "money", "1")
	mustHave(t, k.read(), `return="false"`, `mbox full`)
}

func TestIWEBCharacters(t *testing.T) {
	w, _, _ := startTestIWEB(t)
	k := dialIWEB(t, w)

	r := k.cmd("GetChar", "charid", "65538")
	mustHave(t, r, `return="true"`, `accountid="acc1"`, `charid="65538"`, `name="HeroOne"`, `lineid="1"`, `level="50"`,
		`isdel="否"`, `cash="500"`, `money="1234"`)
	// The site reads every attribute with this regex.
	if n := len(regexp.MustCompile(`(\w+)\s*=\s*"([^"]*)"`).FindAllString(r, -1)); n < 15 {
		t.Fatalf("too few attributes (%d): %s", n, r)
	}
	mustHave(t, k.cmd("GetChar", "charid", "70000"), `return="false"`)

	r = k.cmd("GetAccCharList", "account_id", "acc1")
	rows := regexp.MustCompile(`角色ID:(\d+)\s+角色名称:(.*?)\s+角色等级:(\d+)`).FindAllStringSubmatch(r, -1)
	if len(rows) != 1 || rows[0][1] != "65538" || rows[0][2] != "HeroOne" || rows[0][3] != "50" {
		t.Fatalf("char list: %s", r)
	}
	mustHave(t, k.cmd("GetAccID", "charid", "65538"), `accid="acc1"`, `charname="HeroOne"`)
	mustHave(t, k.cmd("GetAccID", "charname", "HeroOne"), `accid="acc1"`, `charid="65538"`)
	mustHave(t, k.cmd("AllLineRoleNum"), `rolecount="7"`)
	mustHave(t, k.cmd("LineInfo", "line", "1"), `return="true"`, `rolecount="1"`, `forbid="否"`)
	mustHave(t, k.cmd("LineInfo", "line", "9"), `return="false"`, `desc="invalid line"`)
	mustHave(t, k.cmd("GetServerInfo"), `cluster_id="2"`, `game_id="520038"`)
	mustHave(t, k.cmd("NoSuchCmd"), `return="false"`)
}

func TestIWEBRoleBans(t *testing.T) {
	w, live, _ := startTestIWEB(t)
	k := dialIWEB(t, w)

	mustHave(t, k.cmd("GetRoleForbidChat", "roleid", "65538"), `return="false"`, `未找到相关记录`)
	mustHave(t, k.cmd("AddForbidTalk", "roleid", "65538", "forbidtime", "600", "desc", "спам", "notifytouser", "1"), `return="true"`)
	if l := live.applied[65538]; len(l) != 1 || l[0].Type != ctrl.ForbidTalk || l[0].Time != 600 {
		t.Fatalf("applied to ctrl: %+v", live.applied)
	}
	r := k.cmd("GetRoleForbidChat", "roleid", "65538")
	mustHave(t, r, `return="true"`, `lasttime="10"`, `desc="спам"`)
	mustHave(t, k.cmd("GetRoleForbidLogin", "roleid", "65538"), `return="false"`)

	mustHave(t, k.cmd("AddForbidLogin", "roleid", "65538", "forbidtime", "3600", "desc", "чіт", "notifytouser", "1"), `return="true"`)
	mustHave(t, k.cmd("AddForbidLogin", "roleid", "65538", "forbidtime", "0", "desc", "x"), `return="false"`)
	mustHave(t, k.cmd("AddForbidLogin", "roleid", "70000", "forbidtime", "60", "desc", "x"), `return="false"`)

	// Ban list as banList() in Iweb.php parses it.
	r = k.cmd("QueryForbidRoles", "page", "0")
	mustHave(t, r, `total="1"`)
	chunks := strings.Split(r, `roleid="`)
	if len(chunks) != 2 || !regexp.MustCompile(`^65538count="`).MatchString(chunks[1]) {
		t.Fatalf("ban list rows: %s", r)
	}
	if n := len(regexp.MustCompile(`\btime="(\d+)"\s+create_time="(\d+)"`).FindAllString(chunks[1], -1)); n != 2 {
		t.Fatalf("ban list has %d bans: %s", n, r)
	}

	mustHave(t, k.cmd("DelForbidTalk", "roleid", "65538"), `return="true"`)
	mustHave(t, k.cmd("GetRoleForbidChat", "roleid", "65538"), `return="false"`)
	mustHave(t, k.cmd("GetRoleForbidLogin", "roleid", "65538"), `return="true"`)
	mustHave(t, k.cmd("DelForbidLogin", "roleid", "65538"), `return="true"`)
	mustHave(t, k.cmd("QueryForbidRoles", "page", "0"), `total="0"`)
}

func TestIWEBAccountBans(t *testing.T) {
	w, live, st := startTestIWEB(t)
	k := dialIWEB(t, w)

	mustHave(t, k.cmd("AddForbidAccount", "account", "acc1", "forbidtime", "86400", "desc", "мульти", "notifytouser", "1"), `return="true"`)
	mustHave(t, k.cmd("AddForbidAccountTrade", "account", "acc1"), `return="true"`)
	if l := live.accApplied["acc1"]; len(l) != 2 {
		t.Fatalf("ctrl got %+v", live.accApplied)
	}
	var acc uproto.Account
	_ = st.ReadTx(func(tx *store.Tx) error {
		raw, _, _ := tx.Get("account", uproto.KeyOctets([]byte("acc1")))
		return decodeMsg(raw, &acc)
	})
	if len(acc.Forbid) != 2 {
		t.Fatalf("account forbid: %+v", acc.Forbid)
	}
	r := k.cmd("QueryForbidAccounts", "page", "0")
	mustHave(t, r, `total="1"`, `accountid="acc1count="2`, `time="100000000"`)

	// A restart hands the stored bans to ctrl again.
	live.accForbid = nil
	w.loadAccountForbids()
	if len(live.accForbid["acc1"]) != 2 {
		t.Fatalf("reload: %+v", live.accForbid)
	}

	mustHave(t, k.cmd("DelForbidAccount", "account", "acc1"), `return="true"`)
	mustHave(t, k.cmd("DelForbidAccountTrade", "account", "acc1"), `return="true"`)
	if l := live.accApplied["acc1"]; len(l) != 0 {
		t.Fatalf("still banned in ctrl: %+v", l)
	}
	mustHave(t, k.cmd("QueryForbidAccounts", "page", "0"), `total="0"`)
}

func TestIWEBAnnouncements(t *testing.T) {
	w, live, _ := startTestIWEB(t)
	k := dialIWEB(t, w)

	mustHave(t, k.cmd("Bull", "text", "Рестарт о 18:00"), `return="true"`)
	if len(live.announced) != 1 {
		t.Fatalf("bull: %v", live.announced)
	}
	now := time.Now().Unix()
	mustHave(t, k.cmd("LoopBull", "text", "Подія", "starttime", itoa(now+100), "endtime", itoa(now+400), "interval", "100"), `return="true"`)
	mustHave(t, k.cmd("LoopBull", "text", "x", "starttime", "10", "endtime", "5", "interval", "10"), `return="false"`)

	w.runLoopBulls(now + 50) // not yet
	w.runLoopBulls(now + 100)
	w.runLoopBulls(now + 150) // between repeats
	w.runLoopBulls(now + 200)
	if len(live.announced) != 3 {
		t.Fatalf("loop sent %d: %v", len(live.announced), live.announced)
	}
	mustHave(t, k.cmd("StopLoopBull"), `return="true"`)
	w.runLoopBulls(now + 300)
	if len(live.announced) != 3 {
		t.Fatal("sent after StopLoopBull")
	}
}

func TestLoadItemTableRealDataBase(t *testing.T) {
	p := os.Getenv("SAM_DATA_BASE")
	if p == "" {
		t.Skip("set SAM_DATA_BASE to a real data_base.bytes")
	}
	tab, err := ctrl.LoadItemTable(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("items: %d; 5=%+v 3=%+v 1378=%+v 1=%+v", len(tab), tab[5], tab[3], tab[1378], tab[1])
	if tab[3].PileMax != 999 || tab[1378].Location != 2 || tab[1].Location != 1 {
		t.Fatalf("unexpected: 3=%+v 1378=%+v 1=%+v", tab[3], tab[1378], tab[1])
	}
}

func TestLoadHintsOriginalFile(t *testing.T) {
	h := defaultHints()
	h["Prof/Mage"] = ""
	h["Role/RoleID"] = "x"
	if err := loadHints("testdata/hint_text.xml", h); err != nil {
		t.Fatal(err)
	}
	if h["Gender/Male"] != "男" || h["Prof/Mage"] != "法师" || h["Role/RoleID"] != "角色ID:" || h["YesOrNo/Yes"] != "是" {
		t.Fatalf("hints: %v", h)
	}
}
