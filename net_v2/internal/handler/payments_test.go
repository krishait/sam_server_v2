package handler

import (
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

type payBench struct {
	t    *testing.T
	st   *store.Store
	role int64
	acc  string
}

func (p payBench) get(tbl string, key []byte, v interface{ Decode(*gnet.Reader) error }) {
	p.t.Helper()
	if err := p.st.ReadTx(func(tx *store.Tx) error {
		raw, ok, err := tx.Get(tbl, key)
		if err != nil || !ok {
			p.t.Fatalf("no %s: %v", tbl, err)
		}
		return decodeMsg(raw, v)
	}); err != nil {
		p.t.Fatal(err)
	}
}

func (p payBench) put(tbl string, key []byte, v interface{ Encode(*gnet.Writer) }) {
	p.t.Helper()
	if err := p.st.WriteTx(func(tx *store.Tx) error { return tx.Put(tbl, key, encodeMsg(v)) }); err != nil {
		p.t.Fatal(err)
	}
}

func (p payBench) cash() int32 {
	var a uproto.Account
	p.get("account", uproto.KeyOctets([]byte(p.acc)), &a)
	return accountCashTotal(&a) - a.CashUsed
}

func (p payBench) bag() (b uproto.RoleBag) {
	p.get("bag", uproto.KeyI64(p.role), &b)
	return b
}

// vdata is what a line sends: the stored bag and the account.
func (p payBench) vdata() uproto.VitalRoleData {
	var a uproto.Account
	p.get("account", uproto.KeyOctets([]byte(p.acc)), &a)
	return uproto.VitalRoleData{Accountid: []byte(p.acc), CashTotal: accountCashTotal(&a), CashUsed: a.CashUsed, CashSerial: a.CashSerial, Bag: p.bag()}
}

// TestPayments: flowers, a new name and a guild cost what the line or ctrl
// says, and a refusal leaves everything as it was.
func TestPayments(t *testing.T) {
	const alice, bob = int64(100001), int64(100002)
	st, h, sess := openMailTestHandler(t)
	seedRoleForWaveB(t, st, alice, "acc_alice", "Alice")
	seedRoleForWaveB(t, st, bob, "acc_bob", "Bob")
	p := payBench{t, st, alice, "acc_alice"}
	acc := uproto.Account{CashAdd: 3000}
	p.put("account", uproto.KeyOctets([]byte(p.acc)), &acc)
	p.put("bag", uproto.KeyI64(alice), &uproto.RoleBag{NormalCapacity: 48, Money: 25_000, BindCash: 100, DbSaveCounter: 5,
		NormalBackpack: []uproto.RoleItem{{Id: 2075, Pos: 1, TotalCount: 6, MaxCount: 99}, {Id: 2075, Pos: 4, TotalCount: 4, MaxCount: 99},
			{Id: 2114, Pos: 7, TotalCount: 1, MaxCount: 9}}})
	call := func(typ uint32, req interface{ Encode(*gnet.Writer) }, res interface{ Decode(*gnet.Reader) error }) {
		t.Helper()
		raw, err := h.HandleRPC(sess, typ, 1, encodeMsg(req))
		if err != nil || decodeMsg(raw, res) != nil {
			t.Fatal(typ, err)
		}
	}
	left := func(money int64, cash int32, stacks int) {
		t.Helper()
		if b := p.bag(); b.Money != money || p.cash() != cash || len(b.NormalBackpack) != stacks || b.BindCash != 100 {
			t.Fatalf("money %d cash %d bag %+v, want %d %d %d", b.Money, p.cash(), b, money, cash, stacks)
		}
	}
	flowers := func(items, cash, n int32) (r uproto.DBSendFlowersRes) {
		t.Helper()
		call(uproto.TypeDBSendFlowers, &uproto.DBSendFlowersReq{Roleid: alice, Target: bob, CostItems: items, CostCash: cash,
			RecvMoney: n * 10, SendFlowers: n, ItemId: 2075, TopUpdateTime: 1, Vdata: p.vdata()}, &r)
		return r
	}
	if r := flowers(11, 0, 11); r.Retcode != uproto.ErrDBVerifyFailed {
		t.Fatalf("more flowers than there are: %d", r.Retcode)
	}
	if r := flowers(1, 3001, 99); r.Retcode != uproto.ErrDBVerifyFailed {
		t.Fatalf("more crystals than there are: %d", r.Retcode)
	}
	left(25_000, 3000, 3)
	r := flowers(9, 0, 9) // two stacks
	if d := r.Vdata.Bag; r.Retcode != 0 || r.Flowers != 9 || r.TopUpdateCashFlowers != 0 || len(d.NormalBackpack) != 2 ||
		d.NormalBackpack[0].TotalCount != 0 || d.NormalBackpack[1].TotalCount != 1 || d.Money != 25_090 {
		t.Fatalf("flowers %+v", r)
	}
	left(25_090, 3000, 2)
	if r = flowers(1, 280, 99); r.Retcode != 0 || r.Flowers != 108 || r.TopUpdateFlowers != 108 || r.TopUpdateCashFlowers != 98 || r.Vdata.CashTotal-r.Vdata.CashUsed != 2720 {
		t.Fatalf("flowers for crystals %+v", r)
	}
	left(26_080, 2720, 1)

	name := "Alice"
	rename := func(to string, want int32) (r uproto.DBRenameRoleRes) {
		t.Helper()
		call(uproto.TypeDBRenameRole, &uproto.DBRenameRoleReq{Roleid: alice, OldName: uproto.EncodeUTF16LE(name), NewName: uproto.EncodeUTF16LE(to),
			Cash: 588, ItemTid: 2114, Vdata: p.vdata()}, &r)
		if r.Retcode != want {
			t.Fatalf("%s -> %s: %d, want %d", name, to, r.Retcode, want)
		}
		if want == 0 {
			name = to
		}
		return r
	}
	rename("Ann", 0) // the first one is free
	left(26_080, 2720, 1)
	rename("Bob", uproto.ErrRoleDupliName)
	if r := rename("Anna", 0); r.CostCash != 0 || r.RenameTime != 2 { // the item
		t.Fatalf("%+v", r)
	}
	left(26_080, 2720, 0)
	if r := rename("Annie", 0); r.CostCash != 588 {
		t.Fatalf("%+v", r)
	}
	left(26_080, 2132, 0)

	league := func(name string, kind uint8, cost int64) (r uproto.DBCreateLeagueRes) {
		t.Helper()
		call(uproto.TypeDBCreateLeague, &uproto.DBCreateLeagueReq{Roleid: alice, CostType: kind, CostAmount: cost,
			LeagueInfo: uproto.LeagueInfo{LeagueName: uproto.EncodeUTF16LE(name)}, Vdata: p.vdata()}, &r)
		return r
	}
	if r := league("Rich", 0, 30_000); r.Retcode != errLeagueMoney {
		t.Fatalf("a guild without money: %d", r.Retcode)
	}
	if r := league("Rich", 1, 3000); r.Retcode != uint32(uproto.ErrDBVerifyFailed) {
		t.Fatalf("a guild without crystals: %d", r.Retcode)
	}
	left(26_080, 2132, 0)
	li := league("Sun", 0, 20_000)
	if li.Retcode != 0 || li.Vdata.Bag.Money != 6080 {
		t.Fatalf("guild %+v", li)
	}
	left(6080, 2132, 0)
	if r := league("Moon", 0, 0); r.Retcode != errRoleInLeague {
		t.Fatalf("a second guild: %d", r.Retcode)
	}
	op := func(name string, cost int64) (r uproto.DBOpLeagueRes) {
		t.Helper()
		info := li.LeagueInfo
		info.LeagueName = uproto.EncodeUTF16LE(name)
		call(uproto.TypeDBOpLeague, &uproto.DBOpLeagueReq{Roleid: alice, Leagueid: info.LeagueId, Category: leagueOpRename, Param: cost, LeagueInfo: info, Vdata: p.vdata()}, &r)
		return r
	}
	if r := op("Moon", 5000); r.Retcode != uproto.ErrDBVerifyFailed {
		t.Fatalf("a guild name without crystals: %d", r.Retcode)
	}
	left(6080, 2132, 0)
	if r := op("Moon", 988); r.Retcode != 0 || r.Vdata.Bag.BindCash != 0 {
		t.Fatalf("a guild name: %+v", r)
	}
	if b := p.bag(); b.BindCash != 0 || p.cash() != 2132-888 {
		t.Fatalf("bound crystals first: %d %d", b.BindCash, p.cash())
	}
}
