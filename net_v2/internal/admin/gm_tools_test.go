package admin

import (
	"encoding/binary"
	"testing"

	"samnet/internal/ctrl"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func TestGMCommandBytes(t *testing.T) {
	b := gmCommand(1987, []int32{-5})
	if len(b) != 6 || binary.LittleEndian.Uint16(b) != 1987 || int32(binary.LittleEndian.Uint32(b[2:])) != -5 {
		t.Fatalf("%x", b)
	}
	if b := gmCommand(1004, nil); len(b) != 2 {
		t.Fatalf("no args: %x", b)
	}
}

func TestCheckGMReq(t *testing.T) {
	bad := []gmReq{
		{RoleID: 0, Cmd: 1987, Args: []int32{1}},
		{RoleID: 1, Cmd: 10, Args: nil},                  // regular command, not GM
		{RoleID: 1, Cmd: 1987, Args: nil},                // preset needs 1 number
		{RoleID: 1, Cmd: 10808, Args: []int32{100, 200}}, // > 50 ids
		{RoleID: 1, Cmd: 2003, Args: []int32{0}},         // no levels
		{RoleID: 1, Cmd: 5000, Args: make([]int32, 11)},  // too many numbers
		{RoleID: 1, Cmd: 10810, Args: []int32{0, 0, 0}},  // no item id
	}
	for i, r := range bad {
		if checkGMReq(r) == nil {
			t.Fatalf("case %d accepted: %+v", i, r)
		}
	}
	if err := checkGMReq(gmReq{RoleID: 1, Cmd: 5000, Args: []int32{1, 2}}); err != nil {
		t.Fatalf("free command: %v", err)
	}
	if err := checkGMReq(gmReq{RoleID: 1, Cmd: 10808, Args: []int32{100, 150}}); err != nil {
		t.Fatalf("item range: %v", err)
	}
}

func TestGMCommandOnlineOnly(t *testing.T) {
	_, h, fr, fg, _, _ := roleToolsAdmin(t)
	if code, _ := call(t, h, "POST", "/api/roletools/gm", map[string]any{"role_id": 65538, "cmd": 1987, "args": []int{500}}); code != 409 {
		t.Fatalf("offline: %d", code)
	}
	fr.states[65538] = ctrl.AdminRoleState{Online: true, LineID: 2}
	code, out := call(t, h, "POST", "/api/roletools/gm", map[string]any{"role_id": 65538, "cmd": 1987, "args": []int{500}})
	if code != 200 || out["ok"] != true {
		t.Fatalf("online: %d %v", code, out)
	}
	if fg.role != 65538 || len(fg.data) != 6 || binary.LittleEndian.Uint16(fg.data) != 1987 || binary.LittleEndian.Uint32(fg.data[2:]) != 500 {
		t.Fatalf("gate got %d %x", fg.role, fg.data)
	}
	code, out = call(t, h, "GET", "/api/roletools/gm", nil)
	if code != 200 || len(out["presets"].([]any)) != len(gmPresets) {
		t.Fatalf("presets: %d %v", code, out)
	}
}

type fakeItemLive struct {
	*fakeRoleTools
	notified []int64
}

func (f *fakeItemLive) AdminWholeServerMailItem(id, count int32) (uproto.RoleItem, error) {
	return uproto.RoleItem{Id: id, TotalCount: count, MaxCount: 99}, nil
}
func (f *fakeItemLive) NotifyNewMail(roleID int64, _ uint16) { f.notified = append(f.notified, roleID) }

func TestItemMail(t *testing.T) {
	adm, h, fr, _, st, _ := roleToolsAdmin(t)
	fl := &fakeItemLive{fakeRoleTools: fr}
	adm.live = fl
	code, out := call(t, h, "POST", "/api/roletools/item-mail", map[string]any{"role_id": 65538, "item_id": 4221, "count": 7})
	if code != 200 {
		t.Fatalf("item mail: %d %v", code, out)
	}
	if len(fl.notified) != 1 || fl.notified[0] != 65538 {
		t.Fatalf("notify: %v", fl.notified)
	}
	var mb uproto.MailBox
	if err := st.ReadTx(func(tx *store.Tx) error {
		raw, _, err := tx.Get("mailbox", uproto.KeyI64(65538))
		if err != nil {
			return err
		}
		return decodeMsg(raw, &mb)
	}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range append(mb.Mails, mb.SysMails...) {
		for _, it := range m.AttachObjs {
			if it.Id == 4221 && it.TotalCount == 7 {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("item not in mailbox: %+v", mb)
	}
	if code, _ := call(t, h, "POST", "/api/roletools/item-mail", map[string]any{"role_id": 65538, "item_id": 0, "count": 7}); code != 400 {
		t.Fatalf("no item id: %d", code)
	}
}
