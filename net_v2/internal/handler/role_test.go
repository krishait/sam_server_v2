package handler

import (
	"path/filepath"
	"testing"

	"samnet/internal/config"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func seedTemplateRole(t *testing.T, st *store.Store, roleID int64, prof, gender uint8) {
	t.Helper()
	rb := uproto.RoleBase{Const0: 1, Id: roleID, Gender: gender, Status: uproto.BaseStatusDefault}
	rd := uproto.RoleDetail{Const0: 1, Id: roleID, Prof: prof, Level: 1, Hp: 2500}
	bag := uproto.RoleBag{Money: 100, NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}
	task := uproto.RoleTask{TaskData: []byte{0}}
	key := uproto.KeyI64(roleID)
	if err := st.WriteTx(func(tx *store.Tx) error {
		if err := tx.Put("base", key, encodeMsg(&rb)); err != nil {
			return err
		}
		if err := tx.Put("detail", key, encodeMsg(&rd)); err != nil {
			return err
		}
		if err := tx.Put("bag", key, encodeMsg(&bag)); err != nil {
			return err
		}
		return tx.Put("task", key, encodeMsg(&task))
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRoleCRUDLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "crud.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	seedTemplateRole(t, st, 20, 5, 0)

	cfg := config.Default()
	cfg.LocalID = 3
	h := New(cfg, st)
	h.Now = func() int32 { return 1800000000 }
	sess := &fakeSession{id: 1}

	// 1. Create role
	cReq := uproto.DBCreateRoleReq{
		Accountid: []byte("acc1"),
		Roleinfo:  uproto.CreateRoleInfo{Prof: 5, Gender: 0},
	}
	resBytes, err := h.HandleRPC(sess, uproto.TypeDBCreateRole, 1, encodeMsg(&cReq))
	if err != nil {
		t.Fatal(err)
	}
	var cRes uproto.DBCreateRoleRes
	if err := decodeMsg(resBytes, &cRes); err != nil {
		t.Fatal(err)
	}
	if cRes.Retcode != uproto.ErrSuccess || cRes.Roleid != 65539 {
		t.Fatalf("CreateRole failed: ret=%d roleid=%d", cRes.Retcode, cRes.Roleid)
	}

	// 2. GetRole + PutRole
	grReq := uproto.GetRoleReq{Key: uproto.RoleId{Id: cRes.Roleid}, DataMask: 15}
	grBytes, _ := h.HandleRPC(sess, uproto.TypeGetRole, 3, encodeMsg(&grReq))
	var grRes uproto.GetRoleRes
	if err := decodeMsg(grBytes, &grRes); err != nil || grRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("GetRole failed: ret=%d err=%v", grRes.Retcode, err)
	}
	grRes.Value.Detail.Level = 12
	grRes.Value.Bag.Money = 999
	prReq := uproto.PutRoleReq{Key: uproto.RoleId{Id: cRes.Roleid}, DataMask: 15, Value: grRes.Value}
	prBytes, _ := h.HandleRPC(sess, uproto.TypePutRole, 4, encodeMsg(&prReq))
	var prRes uproto.RpcRetcode
	_ = decodeMsg(prBytes, &prRes)
	if prRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("PutRole failed: ret=%d", prRes.Retcode)
	}

	// Verify persisted Level=12 and Money=999
	grBytes2, _ := h.HandleRPC(sess, uproto.TypeGetRole, 5, encodeMsg(&grReq))
	var grRes2 uproto.GetRoleRes
	_ = decodeMsg(grBytes2, &grRes2)
	if grRes2.Value.Detail.Level != 12 || grRes2.Value.Bag.Money != 999 {
		t.Fatalf("PutRole did not persist: level=%d money=%d", grRes2.Value.Detail.Level, grRes2.Value.Bag.Money)
	}

	// 3. Rename role + duplicate name check
	name2 := uproto.EncodeUTF16LE("HeroTwo")
	rnReq := uproto.DBRenameRoleReq{Roleid: cRes.Roleid, OldName: nil, NewName: name2}
	rnBytes, _ := h.HandleRPC(sess, uproto.TypeDBRenameRole, 6, encodeMsg(&rnReq))
	var rnRes uproto.DBRenameRoleRes
	_ = decodeMsg(rnBytes, &rnRes)
	if rnRes.Retcode != uproto.ErrSuccess || rnRes.RenameTime != 1 {
		t.Fatalf("RenameRole failed: %+v", rnRes)
	}
	dupReq := uproto.DBRenameRoleReq{Roleid: cRes.Roleid, OldName: name2, NewName: name2}
	dupBytes, _ := h.HandleRPC(sess, uproto.TypeDBRenameRole, 61, encodeMsg(&dupReq))
	var dupRes uproto.DBRenameRoleRes
	_ = decodeMsg(dupBytes, &dupRes)
	if dupRes.Retcode != uproto.ErrRoleDupliName {
		t.Fatalf("expected ErrRoleDupliName (%d), got %d", uproto.ErrRoleDupliName, dupRes.Retcode)
	}

	// 4. MarkToDel -> Undo -> Delete
	mdBytes, _ := h.HandleRPC(sess, uproto.TypeDBMarkRoleToDel, 7, encodeMsg(&uproto.RoleId{Id: cRes.Roleid}))
	var mdRes uproto.DBMarkRoleToDelRes
	_ = decodeMsg(mdBytes, &mdRes)
	if mdRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("MarkRoleToDel failed: %d", mdRes.Retcode)
	}
	udBytes, _ := h.HandleRPC(sess, uproto.TypeDBUndoDeleteRole, 8, encodeMsg(&uproto.RoleId{Id: cRes.Roleid}))
	var udRes uproto.RpcRetcode
	_ = decodeMsg(udBytes, &udRes)
	if udRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("UndoDeleteRole failed: %d", udRes.Retcode)
	}
	dlBytes, _ := h.HandleRPC(sess, uproto.TypeDBDeleteRole, 9, encodeMsg(&uproto.DBDeleteRoleReq{Roleid: cRes.Roleid}))
	var dlRes uproto.DBDeleteRoleRes
	_ = decodeMsg(dlBytes, &dlRes)
	if dlRes.Retcode != uproto.ErrSuccess || len(dlRes.Rolelist) != 0 {
		t.Fatalf("DeleteRole failed: %+v", dlRes)
	}
}

func TestPutRoleZeroValueDataMask(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "putrole.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	seedTemplateRole(t, st, 20, 5, 0)

	cfg := config.Default()
	cfg.LocalID = 3
	h := New(cfg, st)
	sess := &fakeSession{id: 1}

	cBytes, err := h.HandleRPC(sess, uproto.TypeDBCreateRole, 1, encodeMsg(&uproto.DBCreateRoleReq{
		Accountid: []byte("acc_put"),
		Roleinfo:  uproto.CreateRoleInfo{Prof: 5, Gender: 0},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var cRes uproto.DBCreateRoleRes
	_ = decodeMsg(cBytes, &cRes)

	grBytes, _ := h.HandleRPC(sess, uproto.TypeGetRole, 2, encodeMsg(&uproto.GetRoleReq{Key: uproto.RoleId{Id: cRes.Roleid}, DataMask: 15}))
	var grRes uproto.GetRoleRes
	_ = decodeMsg(grBytes, &grRes)

	// Mimic real gs: PutRoleReq.DataMask has 0x03 (bag|task), while Value.DataMask is 0 and Value.Detail changes Level.
	grRes.Value.DataMask = 0
	grRes.Value.Detail.Level = 5
	grRes.Value.Bag.Money = 4242
	grRes.Value.Task.TaskData = []byte{0xde, 0xad, 0xbe, 0xef}
	prBytes, err := h.HandleRPC(sess, uproto.TypePutRole, 3, encodeMsg(&uproto.PutRoleReq{
		Key:      uproto.RoleId{Id: cRes.Roleid},
		DataMask: 0x03,
		Value:    grRes.Value,
	}))
	if err != nil {
		t.Fatal(err)
	}
	var prRes uproto.RpcRetcode
	_ = decodeMsg(prBytes, &prRes)
	if prRes.Retcode != uproto.ErrSuccess {
		t.Fatalf("PutRole failed: ret=%d", prRes.Retcode)
	}

	grBytes2, _ := h.HandleRPC(sess, uproto.TypeGetRole, 4, encodeMsg(&uproto.GetRoleReq{Key: uproto.RoleId{Id: cRes.Roleid}, DataMask: 15}))
	var grRes2 uproto.GetRoleRes
	_ = decodeMsg(grBytes2, &grRes2)
	if grRes2.Value.Detail.Level != 5 || grRes2.Value.Bag.Money != 4242 || len(grRes2.Value.Task.TaskData) != 4 {
		t.Fatalf("PutRole did not persist detail/bag/task: level=%d money=%d task=%x",
			grRes2.Value.Detail.Level, grRes2.Value.Bag.Money, grRes2.Value.Task.TaskData)
	}
}
