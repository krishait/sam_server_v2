package admin

import (
	"encoding/binary"
	"strconv"
	"strings"
	"testing"
	"time"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

// fakeIWEBExtLive: role 65538 is offline unless online is set; it records
// the ctrl calls of iweb_ext.go.
type fakeIWEBExtLive struct {
	*fakeIWEBLive
	online   bool
	calls    []string
	mask     int64
	shutdown string
}

func (f *fakeIWEBExtLive) RoleLine(id int64) int32 {
	if f.online && id == 65538 {
		return 1
	}
	return 0
}
func (f *fakeIWEBExtLive) note(s string) { f.calls = append(f.calls, s) }
func (f *fakeIWEBExtLive) IWEBForbidNpcTask(typ uint32, id int64) {
	f.note("urgency " + strconv.Itoa(int(typ)) + " " + strconv.FormatInt(id, 10))
}
func (f *fakeIWEBExtLive) IWEBSetFuncSwitch(bit int, on bool) error {
	if on {
		f.mask |= 1 << uint(bit)
	} else {
		f.mask &^= 1 << uint(bit)
	}
	return nil
}
func (f *fakeIWEBExtLive) IWEBFuncMask() int64 { return f.mask }
func (f *fakeIWEBExtLive) IWEBSetActivityAlgorithm(isNew bool) {
	f.note("activity " + strconv.FormatBool(isNew))
}
func (f *fakeIWEBExtLive) IWEBSetFightValueThreshold(v int32) {
	f.note("fight " + strconv.Itoa(int(v)))
}
func (f *fakeIWEBExtLive) IWEBSetAuctionLimit(a, b, c, d int32) { f.note("auction") }
func (f *fakeIWEBExtLive) IWEBSetTradeSwitch(a, b bool)         { f.note("trade") }
func (f *fakeIWEBExtLive) IWEBSetPlayerLimit(a, b, c int64)     { f.note("limit") }
func (f *fakeIWEBExtLive) IWEBVipLevel(v int32) (int32, bool)   { return v / 100, true }
func (f *fakeIWEBExtLive) IWEBSwitchWorldCtrl(l, w, c int32, a bool) bool {
	f.note("switch " + strconv.Itoa(int(l)) + " " + strconv.Itoa(int(w)))
	return true
}
func (f *fakeIWEBExtLive) IWEBStartShutdown(left, forbid, interval int32, hint string) {
	f.shutdown = strconv.Itoa(int(left)) + "/" + strconv.Itoa(int(forbid)) + "/" + strconv.Itoa(int(interval)) + " " + hint
}

type fakeC2SGate struct {
	protos map[uint32]bool
	cmds   map[int32]bool
}

func (g *fakeC2SGate) AdminInjectLineData(int64, []byte) (int, int32, error) { return 0, 0, nil }
func (g *fakeC2SGate) SetForbidC2SProto(id uint32, on bool)                  { g.protos[id] = on }
func (g *fakeC2SGate) SetForbidC2SCmd(id int32, on bool)                     { g.cmds[id] = on }

func startTestIWEBExt(t *testing.T) (*IWEB, *fakeIWEBExtLive, *store.Store, *fakeC2SGate) {
	t.Helper()
	w, live, st := startTestIWEB(t)
	w.a.cfg.BackupDir = t.TempDir() // DeductRoleAward makes an auto backup
	fx := &fakeIWEBExtLive{fakeIWEBLive: live}
	w.live = fx
	w.a.live = fx
	g := &fakeC2SGate{protos: map[uint32]bool{}, cmds: map[int32]bool{}}
	w.a.gate = g
	// Bag of 65538: 5001 (normal bag) 30 + 25, equipment 7 (equip bag) x1.
	if err := st.WriteTx(func(tx *store.Tx) error {
		k := uproto.KeyI64(65538)
		raw, _, _ := tx.Get("bag", k)
		var bag uproto.RoleBag
		_ = decodeMsg(raw, &bag)
		bag.BindCash = 300
		bag.NormalBackpack = []uproto.RoleItem{{Id: 5001, Pos: 0, TotalCount: 30}, {Id: 6000, Pos: 1, TotalCount: 2}, {Id: 5001, Pos: 2, TotalCount: 25}}
		bag.EquipBackpack = []uproto.RoleItem{{Id: 7, Location: 1, TotalCount: 1}}
		return tx.Put("bag", k, encodeMsg(&bag))
	}); err != nil {
		t.Fatal(err)
	}
	return w, fx, st, g
}

func readBagAcc(t *testing.T, st *store.Store) (uproto.RoleBag, uproto.Account) {
	t.Helper()
	var bag uproto.RoleBag
	var acc uproto.Account
	_ = st.ReadTx(func(tx *store.Tx) error {
		raw, _, _ := tx.Get("bag", uproto.KeyI64(65538))
		_ = decodeMsg(raw, &bag)
		raw, _, _ = tx.Get("account", uproto.KeyOctets([]byte("acc1")))
		_ = decodeMsg(raw, &acc)
		return nil
	})
	return bag, acc
}

func TestIWEBExtQueryAndDeductRole(t *testing.T) {
	w, fx, st, _ := startTestIWEBExt(t)
	k := dialIWEB(t, w)

	fx.online = true
	mustHave(t, k.cmd("QueryRoleInfo", "roleid", "65538"), `return="false"`, `player online!`)
	mustHave(t, k.cmd("DeductRoleAward", "roleid", "65538", "cash", "1"), `return="false"`, `player online!`)
	fx.online = false

	r := k.cmd("QueryRoleInfo", "roleid", "65538", "item_info", "5001,1;7,1;99999,1")
	mustHave(t, r, `return="true"`, `cash="500"`, `bind_cash="300"`, `money="1234"`, `item_info="5001,55;7,1;"`)
	mustHave(t, k.cmd("QueryRoleInfo", "roleid", "1"), `return="false"`, iwebNotFound)

	// Not enough cash / items: nothing changes.
	mustHave(t, k.cmd("DeductRoleAward", "roleid", "65538", "cash", "600"), `return="false"`, iwebNotFound)
	mustHave(t, k.cmd("DeductRoleAward", "roleid", "65538", "cash", "10", "item_info", "5001,56"), `return="false"`, iwebNotFound)
	bag, acc := readBagAcc(t, st)
	if acc.CashAdd != 500 || len(bag.NormalBackpack) != 3 || bag.Money != 1234 {
		t.Fatalf("changed after refusal: %+v %+v", acc, bag.NormalBackpack)
	}

	// 40 of 5001 (first stack gone, second 15 left), the equipment, cash, money, bind cash.
	r = k.cmd("DeductRoleAward", "roleid", "65538", "cash", "100", "bind_cash", "50", "money", "234", "item_info", "5001,40;7,1")
	mustHave(t, r, `cmd_data="DeductRoleAward"`, `return="true"`)
	bag, acc = readBagAcc(t, st)
	if acc.CashAdd != 400 || bag.Money != 1000 || bag.BindCash != 250 {
		t.Fatalf("after deduct: cash_add %d money %d bind %d", acc.CashAdd, bag.Money, bag.BindCash)
	}
	if len(bag.NormalBackpack) != 2 || bag.NormalBackpack[0].Id != 6000 || bag.NormalBackpack[1].TotalCount != 15 || len(bag.EquipBackpack) != 0 {
		t.Fatalf("bag after deduct: %+v / %+v", bag.NormalBackpack, bag.EquipBackpack)
	}
	// Cash beyond cash_add comes from cash_sell (original order).
	_ = st.WriteTx(func(tx *store.Tx) error {
		acc.CashSell = 50
		return tx.Put("account", uproto.KeyOctets([]byte("acc1")), encodeMsg(&acc))
	})
	mustHave(t, k.cmd("DeductRoleAward", "roleid", "65538", "cash", "420"), `return="true"`)
	_, acc = readBagAcc(t, st)
	if acc.CashAdd != 0 || acc.CashSell != 30 {
		t.Fatalf("cash from sell: %+v", acc)
	}
}

func TestIWEBExtCtrlCommands(t *testing.T) {
	w, fx, _, g := startTestIWEBExt(t)
	k := dialIWEB(t, w)

	mustHave(t, k.cmd("ForbidNpc", "npcid", "4242"), `cmd_data="ForbidNpc"`, `return="true"`)
	mustHave(t, k.cmd("ForbidTask", "taskid", "77"), `return="true"`)
	mustHave(t, k.cmd("FuncSwitch", "func", "3", "switch", "1"), `return="true"`)
	mustHave(t, k.cmd("GetFuncSwitch"), `func_forbid_mask="8"`)
	mustHave(t, k.cmd("NewActivityAlgorithm", "algorithm", "2"), `return="true"`)
	mustHave(t, k.cmd("SetFightValueActThreshold", "fight_value", "9000"), `return="true"`)
	mustHave(t, k.cmd("SwitchWorldCtrl", "line_id", "2", "world_tid", "9", "ctrl_id", "1", "active", "1"), `return="true"`)
	mustHave(t, k.cmd("ModifyAuctionLimit", "accpricelimit", "1", "onepricelimit", "2", "limit_num", "3", "limit_time", "4"), `return="true"`)
	mustHave(t, k.cmd("ForbidAccountTradeSwitch", "auto_forbid", "1", "auto_permit", "0"), `return="true"`)
	mustHave(t, k.cmd("SetPlayerLimit", "max_player_num", "100", "vip_player_max", "10", "relogin_player_max", "5"), `return="true"`)
	mustHave(t, k.cmd("ShutDownServer", "left_time", "300", "forbid_login", "60", "interval", "30"), `return="true"`)
	want := "urgency 1 4242,urgency 2 77,activity true,fight 9000,switch 2 9,auction,trade,limit"
	if got := strings.Join(fx.calls, ","); got != want {
		t.Fatalf("calls %q", got)
	}
	if fx.shutdown != "300/60/30 " {
		t.Fatalf("shutdown %q", fx.shutdown)
	}

	mustHave(t, k.cmd("ForbidC2SProto", "proto", "2010"), `return="true"`)
	mustHave(t, k.cmd("ForbidC2SCmd", "cmd", "331"), `return="true"`)
	mustHave(t, k.cmd("EnableC2SCmd", "cmd", "331"), `return="true"`)
	if !g.protos[2010] || g.cmds[331] {
		t.Fatalf("gate lists %v %v", g.protos, g.cmds)
	}

	mustHave(t, k.cmd("QueryChargeAndVipLevel", "account_id", "acc1"), `charge_amount="500"`, `vip_level="5"`)
	mustHave(t, k.cmd("QueryChargeAndVipLevel", "account_id", "nobody"), `charge_amount="0"`, `vip_level="0"`)
	mustHave(t, k.cmd("ConfirmServerInfo", "cluster_id", "2", "game_id", "520038"), `return="true"`)
	mustHave(t, k.cmd("ConfirmServerInfo", "cluster_id", "3", "game_id", "520038"), `return="false"`, `server info error`)
	mustHave(t, k.cmd("QueryMailWholeServer"), `state="0"`)

	// SetMailAttachLimit has no answer: the next reply is GetServerInfo's.
	xml := `<root cmd_data="SetMailAttachLimit"></root>`
	var h [4]byte
	binary.LittleEndian.PutUint32(h[:], uint32(len(xml)))
	if _, err := k.c.Write(append(h[:], xml...)); err != nil {
		t.Fatal(err)
	}
	mustHave(t, k.cmd("GetServerInfo"), `cmd_data="GetServerInfo"`)
}

func TestIWEBExtTimeMail(t *testing.T) {
	w, fx, st, _ := startTestIWEBExt(t)
	k := dialIWEB(t, w)

	mustHave(t, k.cmd("AddTimeMail", "title", "Old", "playerid", "65538", "time", "1000"), `return="false"`, `time out`)
	at := strconv.FormatInt(time.Now().Unix()+3600, 10)
	mustHave(t, k.cmd("AddTimeMail", "title", "Свято", "context", "Привіт", "playerid", "65538", "money", "77", "time", at), `return="true"`)
	mustHave(t, k.cmd("AddTimeMail", "title", "Друга", "playerid", "65538", "time", at), `return="true"`)
	r := k.cmd("QueryTimeMail")
	mustHave(t, r, `count="2"`, `|Свято|0|0|0|0|77|0|0|0|1;`, `1|`)
	mustHave(t, k.cmd("DelTimeMail", "index", "1"), `return="true"`)
	mustHave(t, k.cmd("DelTimeMail", "index", "9"), `return="true"`)
	mustHave(t, k.cmd("QueryTimeMail"), `count="1"`)

	// Saved in meta: a new IWEB on the same admin would load it.
	if v, _ := w.a.readMeta(metaIWEBTimeMails); !strings.Contains(v, "Свято") {
		t.Fatalf("meta %q", v)
	}

	w.runTimeMails(time.Now().Unix() + 3601)
	if len(fx.mails) != 1 || fx.mails[0] != 65538 {
		t.Fatalf("time mail not delivered: %v", fx.mails)
	}
	var mb uproto.MailBox
	_ = st.ReadTx(func(tx *store.Tx) error {
		raw, _, _ := tx.Get("mailbox", uproto.KeyI64(65538))
		return decodeMsg(raw, &mb)
	})
	if len(mb.SysMails) != 1 || uproto.DecodeUTF16LE(mb.SysMails[0].Header.Title) != "Свято" || mb.SysMails[0].AttachMoney != 77 {
		t.Fatalf("mailbox %+v", mb)
	}
	mustHave(t, k.cmd("QueryTimeMail"), `count="0"`)
	if v, _ := w.a.readMeta(metaIWEBTimeMails); v != "[]" {
		t.Fatalf("meta after send %q", v)
	}
}

func TestIWEBShutDownHintFromFile(t *testing.T) {
	h := defaultHints()
	if err := loadHints("testdata/hint_text.xml", h); err != nil {
		t.Fatal(err)
	}
	if h["ShutDownServerHint"] != "$keySHUT_DOWN_BROADCAST$param%d" || h["Gender/Male"] != "男" {
		t.Fatalf("hints %v", h)
	}
}
