package gogs

import (
	"encoding/binary"
	"fmt"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/handler"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// mailOpCmd is C2S mail_op with a protocol in it.
func mailOpCmd(typ uint32, m interface{ Encode(*gnet.Writer) }) []byte {
	body := enc(m)
	d := binary.LittleEndian.AppendUint16(nil, 58)
	d = binary.LittleEndian.AppendUint32(d, typ)
	d = binary.LittleEndian.AppendUint32(d, uint32(len(body)))
	return append(d, body...)
}

// TestMailEndToEnd: db, ctrl and gate as they run, the Go gs as the line. The
// client reads its mailbox through mail_op, takes attachments into the bag of
// the line, gets the line's own mails, and the role saved at logout keeps it.
func TestMailEndToEnd(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const role = int64(65537)
	const friend = int64(131073)
	seedRole(t, st, "bot1", role, "Alpha", 1, 100, 100)
	seedRole(t, st, "bot2", friend, "Beta", 1, 100, 100)
	get := func(tbl string, v interface{ Decode(*gnet.Reader) error }) {
		t.Helper()
		if err := st.ReadTx(func(tx *store.Tx) error {
			raw, ok, err := tx.Get(tbl, uproto.KeyI64(role))
			if err != nil || !ok {
				return err
			}
			return v.Decode(gnet.NewReader(raw))
		}); err != nil {
			t.Fatal(err)
		}
	}
	bag := uproto.RoleBag{Money: 1000, BindCash: 10, NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48,
		NormalBackpack: []uproto.RoleItem{{Id: 700, Pos: 0, TotalCount: 5, MaxCount: 10}, {Id: 701, Pos: 1, TotalCount: 1, MaxCount: 1}}}
	if err := st.WriteTx(func(tx *store.Tx) error { return tx.Put("bag", uproto.KeyI64(role), enc(&bag)) }); err != nil {
		t.Fatal(err)
	}
	m1, err := handler.DeliverSystemMail(st, role, "GM", "one", "body", 500, 15, 0, []uproto.RoleItem{{Id: 700, TotalCount: 8, MaxCount: 10}})
	if err != nil {
		t.Fatal(err)
	}

	line, enter := startTestLine(t, st, nil)
	line.bagInit()
	line.bags.mu.Lock()
	line.bags.tmpls[700], line.bags.tmpls[701] = &itemTmpl{pile: 10}, &itemTmpl{pile: 1}
	line.bags.mu.Unlock()
	var mu sync.Mutex
	frames := map[uint32][][]byte{}
	b1, s1 := enter("bot1", role, func(typ uint32, payload []byte) {
		mu.Lock()
		frames[typ] = append(frames[typ], append([]byte(nil), payload...))
		mu.Unlock()
	})
	defer b1.Close()
	waitFor(t, "self_info", func() bool { return s1.Snapshot().Self.Known })
	op := func(typ uint32, m interface{ Encode(*gnet.Writer) }) {
		t.Helper()
		if err := b1.SendRaw(mailOpCmd(typ, m)); err != nil {
			t.Fatal(err)
		}
	}
	answer := func(typ uint32, m interface{ Decode(*gnet.Reader) error }) {
		t.Helper()
		waitFor(t, fmt.Sprintf("answer %d", typ), func() bool { mu.Lock(); defer mu.Unlock(); return len(frames[typ]) > 0 })
		mu.Lock()
		defer mu.Unlock()
		if err := m.Decode(gnet.NewReader(frames[typ][0])); err != nil {
			t.Fatal(err)
		}
		frames[typ] = nil
	}

	// the list and the text
	op(uproto.TypeGetMailList, &uproto.GetMailList{Roleid: role})
	var list uproto.GetMailListRe
	answer(uproto.TypeGetMailListRe, &list)
	if list.Retcode != 0 || len(list.MailList) != 1 || list.MailList[0].Id != m1 {
		t.Fatalf("list %+v", list)
	}
	op(uproto.TypeGetMail, &uproto.GetMail{Roleid: role, MailID: m1})
	var one uproto.GetMailRe
	answer(uproto.TypeGetMailRe, &one)
	if one.Retcode != 0 || one.Mail.AttachMoney != 500 || len(one.Mail.AttachObjs) != 1 {
		t.Fatalf("mail %+v", one)
	}
	// another role's mailbox: error 3
	op(uproto.TypeGetMailList, &uproto.GetMailList{Roleid: role + 1})
	waitFor(t, "error", func() bool { return s1.Snapshot().Counts["error_message"] == 1 })

	// one mail: 8 of item 700 onto the 5, the rest into the first empty slot
	op(uproto.TypeGetMailAttach, &uproto.GetMailAttach{Roleid: role, MailID: m1})
	var at uproto.GetMailAttachRe
	answer(uproto.TypeGetMailAttachRe, &at)
	if at.Retcode != 0 {
		t.Fatalf("attach %+v", at)
	}
	waitFor(t, "bag on the line", func() bool { return line.Stats()["mail.sync"] == 1 })
	p := line.World().Get(role)
	b := line.bagOf(p)
	check := func(money int64, bind int32, slots ...int64) {
		t.Helper()
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.money != money || b.bindCash != bind {
			t.Fatalf("money %d bind cash %d, want %d %d", b.money, b.bindCash, money, bind)
		}
		for i, n := range slots {
			var have int64
			if it := b.inv[invNormal].item(i); it != nil {
				have = it.count
			}
			if have != n {
				t.Fatalf("slot %d: %d, want %d", i, have, n)
			}
		}
	}
	check(1500, 25, 10, 1, 3, 0)
	// a second time there is nothing in it
	op(uproto.TypeGetMailAttach, &uproto.GetMailAttach{Roleid: role, MailID: m1})
	answer(uproto.TypeGetMailAttachRe, &at)
	waitFor(t, "second answer", func() bool { return line.Stats()["mail.sync"]+line.Stats()["mail.sync_refused"] == 2 })
	check(1500, 25, 10, 1, 3, 0)

	// the line's own mail: marked as one with an item, then "take all"
	line.mailItem(role, &invItem{tid: 701, count: 1, pile: 1, proc: procBind2}, "test")
	var mb uproto.MailBox
	waitFor(t, "mail in the mailbox", func() bool { mb = uproto.MailBox{}; get("mailbox", &mb); return len(mb.SysMails) == 2 })
	h := mb.SysMails[1].Header
	if h.Sender != mailBagFull || h.SenderType != mailSender || h.Attribute != mailUnread|mailObj {
		t.Fatalf("header %+v", h)
	}
	op(uproto.TypeGetAllMailAttach, &uproto.GetAllMailAttach{Roleid: role})
	var all uproto.GetAllMailAttachRe
	answer(uproto.TypeGetAllMailAttachRe, &all)
	if all.Retcode != 0 || len(all.MailIDs) != 1 {
		t.Fatalf("all %+v", all)
	}
	waitFor(t, "third answer", func() bool { return line.Stats()["mail.sync"] >= 2 && line.mail.idle(role) })
	check(1500, 25, 10, 1, 3, 1)

	op(uproto.TypeDeleteMail, &uproto.DeleteMail{Roleid: role, MailID: m1})
	var del uproto.DeleteMailRe
	answer(uproto.TypeDeleteMailRe, &del)
	if del.Retcode != 0 || del.MailID != m1 {
		t.Fatalf("delete %+v", del)
	}

	// items to another player, by the typed name: a part of a pile, a whole slot
	gift := func(pos, n int32) {
		t.Helper()
		op(uproto.TypePlayerSendMail, &uproto.PlayerSendMail{Roleid: role, Receiver: -1, ReceiverName: uproto.EncodeUTF16LE("Beta"),
			Context: uproto.EncodeUTF16LE("for you"), AttachObjPos: pos, AttachObjNum: n})
		var re uproto.PlayerSendMailRe
		answer(uproto.TypePlayerSendMailRe, &re)
		if re.Retcode != 0 || re.Receiver != friend || re.AttachObjNum != n || re.AttachObjPos != pos {
			t.Fatalf("gift %+v", re)
		}
		waitFor(t, "the answer of the DB", func() bool { return line.mail.idle(role) })
	}
	gift(0, 2)
	check(1500, 25, 8, 1, 3, 1)
	gift(1, 1)
	check(1500, 25, 8, 0, 3, 1)
	var fb uproto.MailBox
	if err := st.ReadTx(func(tx *store.Tx) error {
		raw, _, err := tx.Get("mailbox", uproto.KeyI64(friend))
		if err != nil {
			return err
		}
		return fb.Decode(gnet.NewReader(raw))
	}); err != nil {
		t.Fatal(err)
	}
	if len(fb.Mails) != 2 || len(fb.Mails[0].AttachObjs) != 1 || len(fb.Mails[1].AttachObjs) != 1 {
		t.Fatalf("mails of the friend: %+v", fb.Mails)
	}
	if a, b := fb.Mails[0].AttachObjs[0], fb.Mails[1].AttachObjs[0]; a.Id != 700 || a.TotalCount != 2 || b.Id != 701 || b.TotalCount != 1 {
		t.Fatalf("items of the friend: %+v %+v", a, b)
	}

	// attachments asked for right before the logout are saved too
	if _, err := handler.DeliverSystemMail(st, role, "GM", "two", "body", 70, 0, 0, []uproto.RoleItem{{Id: 700, TotalCount: 4, MaxCount: 10}}); err != nil {
		t.Fatal(err)
	}
	if !line.mailTakeAll(p) {
		t.Fatal("take all refused")
	}
	if line.mailTakeAll(p) && line.Stats()["mail.sync"] < 3 {
		t.Fatal("a second request before the answer")
	}
	line.leave(role)
	var saved uproto.RoleBag
	get("bag", &saved)
	n := int32(0)
	for _, it := range saved.NormalBackpack {
		if it.Id == 700 {
			n += it.TotalCount
		}
	}
	if saved.Money != 1570 || saved.BindCash != 25 || n != 15 || len(saved.NormalBackpack) != 3 {
		t.Fatalf("saved money %d bind cash %d item 700 x%d, %d slots", saved.Money, saved.BindCash, n, len(saved.NormalBackpack))
	}
}

func (ms *mailState) idle(role int64) bool {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	return ms.pend[role] == nil
}

// TestApplyVData: the answer is added to a bag that changed while it was on
// its way: used and moved items, spent money, a slot taken meanwhile.
func TestApplyVData(t *testing.T) {
	s, sent := invTestServer(t, map[int32]*itemTmpl{500: {pile: 99}, 501: {pile: 1}, 502: {pile: 20}})
	p := invPlayer(s, 7, uproto.RoleBag{Money: 1000, BindCash: 50, NormalCapacity: 48,
		NormalBackpack: []uproto.RoleItem{ri(500, 0, 10), ri(502, 3, 6)}})
	v := s.vitalData(p)
	if v.Bag.Money != 1000 || len(v.Bag.NormalBackpack) != 2 || v.CashTotal != 500 || v.CashUsed != 120 {
		t.Fatalf("vital data %+v", v)
	}
	b := s.bagOf(p)
	// meanwhile: 4 of item 500 used, 300 spent, slot 1 taken, crystals charged
	b.inv[invNormal].slots[0].count = 6
	b.inv[invNormal].slots[1] = &invItem{tid: 501, count: 1, pile: 1}
	b.money, b.cash, b.cashTotal = 700, 480, 600

	got := uproto.VitalRoleData{CashTotal: 650, CashUsed: 120}
	got.Bag = uproto.RoleBag{Money: 1200, BindCash: 40, NormalBackpack: []uproto.RoleItem{ri(500, 0, 15), ri(501, 1, 1), ri(502, 3, 4), ri(502, 2, 45)}}
	s.applyVData(p, nil, &v, &got)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.money != 900 || b.bindCash != 40 || b.cash != 530 || b.cashTotal != 650 {
		t.Fatalf("money %d bind cash %d cash %d of %d", b.money, b.bindCash, b.cash, b.cashTotal)
	}
	want := map[int][2]int64{0: {500, 11}, 1: {501, 1}, 2: {501, 1}, 3: {502, 20}, 4: {502, 20}, 5: {502, 9}}
	for i, it := range b.inv[invNormal].slots {
		w, ok := want[i]
		if (it != nil) != ok || ok && (int64(it.tid) != w[0] || it.count != w[1]) {
			t.Fatalf("slot %d: %+v, want %v", i, it, w)
		}
	}
	if len(pktsOf(*sent, s2cSelfItemInfo)) != 5 || len(pktsOf(*sent, s2cOwnMoney)) != 1 || !b.dirty {
		t.Fatalf("shown: %d slots, %d money", len(pktsOf(*sent, s2cSelfItemInfo)), len(pktsOf(*sent, s2cOwnMoney)))
	}
}

// TestMailOpRefused: what gs answers with error 3 (no ctrl here: a request
// that cannot be sent leaves no lock behind).
func TestMailOpRefused(t *testing.T) {
	s, sent := invTestServer(t, map[int32]*itemTmpl{500: {pile: 99}})
	bag := uproto.RoleBag{NormalCapacity: 48, NormalBackpack: []uproto.RoleItem{ri(500, 0, 10)}}
	p := invPlayer(s, 7, bag)
	bad := mailOpCmd(uproto.TypeGetMail, &uproto.GetMail{Roleid: 7, MailID: 1})
	n := 0
	for _, d := range [][]byte{
		bad[:9],                // no header
		bad[:len(bad)-1],       // shorter than it says
		append(bad[:10:10], 1), // the same, no content
		mailOpCmd(999, &uproto.GetMail{Roleid: 7}),
		mailOpCmd(uproto.TypeGetMail, &uproto.GetMail{Roleid: 8}),
		mailOpCmd(uproto.TypePlayerSendMail, &uproto.PlayerSendMail{Roleid: 7, Receiver: 7}),
		mailOpCmd(uproto.TypePlayerSendMail, &uproto.PlayerSendMail{Roleid: 7, Receiver: 8, AttachObjPos: 0, AttachObjNum: 1}), // bound
		mailOpCmd(uproto.TypeGetMailAttach, &uproto.GetMailAttach{Roleid: 7, MailID: 1}),                                       // ctrl is not there
	} {
		n++
		if !s.handleMailCmd(p, "mail_op", d) {
			t.Fatal("not handled")
		}
		if e := pktsOf(*sent, s2cErrorMessage); len(e) != n || le32(e[n-1], 2) != errInvCommand {
			t.Fatalf("request %d: %d errors", n, len(e))
		}
	}
	if !s.mail.idle(7) {
		t.Fatal("still waiting for an answer")
	}
	// an answer nobody asked for changes nothing
	s.syncEnd(&uproto.VDataEndSync{Roleid: 7, Vdata: uproto.VitalRoleData{Bag: uproto.RoleBag{Money: 5000}}})
	if s.bagOf(p).money != 0 {
		t.Fatal("money from a late answer")
	}
	// a role that leaves gets no new request; the wait ends without an answer
	s.mail.pend = map[int64]*vsync{7: {p: p, at: time.Now().Add(-syncLeaveLimit + 50*time.Millisecond), done: make(chan struct{})}}
	s.syncClose(7)
	if !s.mail.idle(7) || s.syncStart(p, "x", nil, func(uproto.VitalRoleData) error { return nil }) {
		t.Fatal("request while leaving")
	}
	s.syncOpen(7)
	if !s.syncStart(p, "x", nil, func(uproto.VitalRoleData) error { return nil }) {
		t.Fatal("refused after the role is saved")
	}
}

// TestMailSkillhost: the items of a quest mail are made by the gs code, a
// stored item that is not made yet (NeedInit, as the site sends them) becomes
// a real one, the exp of a mail goes the way of gs.
func TestMailSkillhost(t *testing.T) {
	var l pktLog
	s := startSkillhostTest(t, func(int64, *gsproto.Msg) {}, nil)
	defer s.stopTaskBeat()
	l.hook(s)
	mails := make(chan *uproto.SystemSendMail, 4)
	s.mail.out = func(m *uproto.SystemSendMail) error { mails <- m; return nil }
	p := &Player{RoleID: 1011, Prof: 1, Level: 30, WorldTid: 1, X: 100, Z: 100, info: &roleData{}, visible: map[int64]bool{}}
	p.info.Detail = uproto.RoleDetail{Prof: 1, Level: 30, WorldTid: 1, CampIndex: 255}
	p.info.Bag = uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48,
		EquipBackpack: []uproto.RoleItem{{Id: 10, Location: 1, Pos: 5, TotalCount: 1, MaxCount: 1, Proctype: 0x20000010, Guid: 77}}}
	s.world.add(p)
	s.world.markReady(p)
	s.combatEnter(p)
	s.makeAllStored(p)
	waitFor(t, "quests loaded", func() bool { return s.Stats()["task.loaded"] > 0 })

	b := s.bagOf(p)
	waitFor(t, "stored item made", func() bool { return s.Stats()["mail.item_made"] == 1 })
	b.mu.Lock()
	it := b.inv[invEquipBack].item(5)
	b.mu.Unlock()
	if it == nil || it.raw || it.tid != 10 || it.proc&procNeedInit != 0 || it.proc&procBind2 == 0 || len(it.data) == 0 || it.guid != 77 {
		t.Fatalf("made item %+v", it)
	}

	recv := func(sender int64) *uproto.SystemSendMail { // a quest of the level may send its own
		t.Helper()
		for end := time.After(5 * time.Second); ; {
			select {
			case m := <-mails:
				if int64(m.Mail.Header.Sender) == sender {
					return m
				}
			case <-end:
				t.Fatal("no mail")
				return nil
			}
		}
	}
	s.deliverMail(p, 9455) // 3 items, 30000 money, 200 bind cash
	m := recv(9455).Mail
	if m.Header.Sender != 9455 || m.Header.Receiver != 1011 || m.Header.Attribute != mailUnread|mailObj|mailMoney|mailBind ||
		m.AttachMoney != 30000 || m.AttachBindCash != 200 || len(m.AttachObjs) != 3 {
		t.Fatalf("mail %+v", m)
	}
	if o := m.AttachObjs[0]; o.Id != 1394 || o.TotalCount != 5 || o.Pos != -1 || o.Proctype&procBind2 == 0 || o.MaxCount < 5 {
		t.Fatalf("item %+v", o)
	}

	// a quest item that does not fit
	b.mu.Lock()
	for i := range b.inv[invNormal].slots {
		b.inv[invNormal].slots[i] = &invItem{tid: 1, count: 1, pile: 1, proc: -1}
	}
	b.mu.Unlock()
	s.taskEvent(p, tevDeliver, (&skillW{}).u32(1394).u32(2).u8(1).b)
	m = recv(mailBagFull).Mail
	if m.Header.Sender != mailBagFull || len(m.AttachObjs) != 1 || m.AttachObjs[0].Id != 1394 || m.AttachObjs[0].TotalCount != 2 {
		t.Fatalf("overflow mail %+v", m)
	}

	l.reset()
	s.mailExp(&uproto.GetExpFromMail{MailId: uproto.MailID{Roleid: 1011, MailId: 4}, Exp: 321, Reputations: []uproto.ReputationInfo{{ReputationId: 58, Reputation: 9}}})
	waitFor(t, "exp", func() bool { return l.count("receive_exp") == 1 && l.count("player_change_reputation") == 1 })
	x, _, _ := l.find("receive_exp")
	if v, _ := x.Int("exp"); v != 321 {
		t.Fatalf("receive_exp %+v", x)
	}
	if s.repuOf(p, 58) != 9 {
		t.Fatalf("reputation %d", s.repuOf(p, 58))
	}
}

func TestDamageAwardConfigAndDispatch(t *testing.T) {
	basePath := filepath.Join("..", "..", "..", "gogs_server", "config", "data_base.bytes")
	el, err := gamedata.LoadElements(basePath)
	if err != nil {
		t.Fatalf("LoadElements: %v", err)
	}
	check := func(id uint32, wantMail int32, tierIdx int, wantRank, wantTid, wantCnt int32) {
		t.Helper()
		r, err := el.GetByName("DAMAGE_AWARD_CONFIG", id)
		if err != nil || r == nil {
			t.Fatalf("DAMAGE_AWARD_CONFIG %d missing: %v", id, err)
		}
		mailTid, tiers := parseDamageAward(r.Raw)
		if mailTid != wantMail {
			t.Fatalf("%d mailTid=%d, want %d", id, mailTid, wantMail)
		}
		if len(tiers) <= tierIdx || tiers[tierIdx].rankMax != wantRank ||
			tiers[tierIdx].items[0][0] != wantTid || tiers[tierIdx].items[0][1] != wantCnt {
			t.Fatalf("%d tier[%d]=%+v, want rank=%d item=%dx%d", id, tierIdx, tiers[tierIdx], wantRank, wantTid, wantCnt)
		}
	}
	check(6578, 6246, 0, 1, 1890, 360)
	check(6579, 6580, 0, 1, 2074, 5)
	check(24030, 24033, 4, 100, -2, 10000)

	// Verify second item on 6578 tier 0.
	r6578, _ := el.GetByName("DAMAGE_AWARD_CONFIG", 6578)
	_, tiers6578 := parseDamageAward(r6578.Raw)
	if tiers6578[0].items[1] != [2]int32{1891, 30} {
		t.Fatalf("6578 tier[0].items[1] = %v, want [1891 30]", tiers6578[0].items[1])
	}

	// Verify dispatchDamageAward ranking, tie-break, item & money mail attachments.
	s := New(DefaultConfig())
	s.npcs = &npcSystem{elems: el, worlds: map[int32]*npcWorld{}}
	s.bagInit()
	var sent []*uproto.SystemSendMail
	s.mail.out = func(m *uproto.SystemSendMail) error {
		sent = append(sent, m)
		return nil
	}
	// Tie between role 20 and role 10 at 500 dmg -> role 10 gets rank 1 (lower ID first), role 20 gets rank 2.
	s.dispatchDamageAward(6578, map[int64]int64{20: 500, 10: 500})
	if len(sent) != 2 {
		t.Fatalf("expected 2 mails for 6578, got %d", len(sent))
	}
	if sent[0].Mail.Header.Receiver != 10 || sent[0].Mail.Header.Sender != 6246 || len(sent[0].Mail.AttachObjs) == 0 {
		t.Fatalf("rank 1 mail unexpected: %+v", sent[0].Mail)
	}
	// the parameters of the text: damage, place
	for i, want := range []string{"500,1", "500,2"} {
		if got := uproto.DecodeUTF16LE(sent[i].Mail.Header.Title); got != want {
			t.Fatalf("mail %d says %q, want %q", i, got, want)
		}
	}
	if sent[1].Mail.Header.Receiver != 20 || sent[1].Mail.Header.Sender != 6246 {
		t.Fatalf("rank 2 mail unexpected: %+v", sent[1].Mail)
	}
	// Money award on 24030 (rank 1 fits tier 4? No, rank 1 fits tier 0; verify tier 4 mail for rank 50).
	sent = nil
	dmgMap := map[int64]int64{}
	for i := int64(1); i <= 25; i++ {
		dmgMap[i] = 1000 - i
	}
	s.dispatchDamageAward(24030, dmgMap)
	if len(sent) != 25 || sent[24].Mail.Header.Receiver != 25 || sent[24].Mail.AttachMoney != 10000 {
		t.Fatalf("24030 money mail rank 25 unexpected: len=%d last=%+v", len(sent), sent[len(sent)-1].Mail)
	}
	// Verify goHome clears o.cb.dmg.
	o := &NPC{ID: npcID(2, 1), TID: 5, World: 2}
	o.cb = npcCombat{raw: testMonsterRaw(false, 20, 999, 999, 4, 3), dmg: map[int64]int64{10: 500}}
	o.ai = &npcAI{aggro: map[int64]int32{}, returning: true}
	n := testAIWorld(o)
	n.mu.Lock()
	var out npcAIOut
	n.goHome(n.world(2), o, npcAIParamsOf(o.cb.raw), &out)
	n.mu.Unlock()
	if o.cb.dmg != nil {
		t.Fatalf("goHome did not clear dmg: %v", o.cb.dmg)
	}
}

func TestExpiredMountMailAndGrowSysMail(t *testing.T) {
	s := New(DefaultConfig())
	s.bagInit()
	var sent []*uproto.SystemSendMail
	s.mail.out = func(m *uproto.SystemSendMail) error {
		sent = append(sent, m)
		return nil
	}
	p := &Player{RoleID: 901, WorldTid: 2, info: &roleData{}, visible: map[int64]bool{}}
	s.world.add(p)
	s.world.markReady(p)
	m := s.mountOf(p)
	s.mounts.mu.Lock()
	m.data = mountData{ok: true, timed: []mountTimed{{id: 1001, expire: 100}}}
	m.id, m.level = 1001, 0
	s.mounts.mu.Unlock()

	s.expireTimedMounts(p, 200)
	if len(sent) != 1 || sent[0].Mail.Header.Sender != mailMountExpired ||
		string(sent[0].Mail.Header.Title) != string(uproto.EncodeUTF16LE("1001")) {
		t.Fatalf("unexpected expired mount mail: %+v", sent)
	}
	s.mounts.mu.Lock()
	riding := m.id
	s.mounts.mu.Unlock()
	if riding != 0 {
		t.Fatalf("expected player dismounted after mount expiry, still riding %d", riding)
	}
	// Second sweep must not duplicate the mail.
	s.expireTimedMounts(p, 201)
	if len(sent) != 1 {
		t.Fatalf("expected no duplicate expired mount mail, got %d", len(sent))
	}

	// Verify growthhost SystemSendMail (e.g. wing expired 6990) is forwarded cleanly.
	sent = nil
	wm := &uproto.SystemSendMail{Mail: uproto.Mail{Header: uproto.MailHeader{
		Sender: mailWingExpired, SenderType: mailSender, Receiver: 901, Attribute: mailUnread,
		Title: uproto.EncodeUTF16LE("2002"),
	}}}
	frame := binary.LittleEndian.AppendUint32(nil, uproto.TypeSystemSendMail)
	frame = append(frame, enc(wm)...)
	s.growToCtrlProto(frame)
	if len(sent) != 1 || sent[0].Mail.Header.Sender != mailWingExpired ||
		string(sent[0].Mail.Header.Title) != string(uproto.EncodeUTF16LE("2002")) {
		t.Fatalf("unexpected forwarded wing mail: %+v", sent)
	}
}

func TestDbSaveCounterAndPutRoleMask(t *testing.T) {
	s, _ := invTestServer(t, map[int32]*itemTmpl{500: {pile: 99}})
	s.cfg.SaveTasks = true
	p := invPlayer(s, 42, uproto.RoleBag{
		DbSaveCounter:  9686,
		Money:          1000,
		NormalCapacity: 48,
	})
	v1 := s.vitalData(p)
	if v1.Bag.DbSaveCounter != 9687 {
		t.Fatalf("vitalData #1 DbSaveCounter = %d, want 9687", v1.Bag.DbSaveCounter)
	}
	v2 := s.vitalData(p)
	if v2.Bag.DbSaveCounter != 9688 {
		t.Fatalf("vitalData #2 DbSaveCounter = %d, want 9688", v2.Bag.DbSaveCounter)
	}
	got := v2
	got.Bag.DbSaveCounter = 9695
	s.applyVData(p, nil, &v2, &got)
	rv := s.roleValue(p, false)
	if rv.DataMask&0x01 == 0 || rv.Bag.DbSaveCounter != 9696 {
		t.Fatalf("dirty roleValue mask=%#x counter=%d, want mask&1!=0 counter=9696", rv.DataMask, rv.Bag.DbSaveCounter)
	}

	// Clean player keeps its loaded DbSaveCounter and does not set bag bit.
	clean := invPlayer(s, 43, uproto.RoleBag{DbSaveCounter: 500, NormalCapacity: 48})
	_ = s.bagOf(clean)
	cv := s.roleValue(clean, false)
	if cv.DataMask&0x01 != 0 || cv.Bag.DbSaveCounter != 500 {
		t.Fatalf("clean roleValue mask=%#x counter=%d, want mask&1==0 counter=500", cv.DataMask, cv.Bag.DbSaveCounter)
	}

	// Verify putRole puts v.DataMask onto PutRoleReq.DataMask (0x01 bag + 0x02 task).
	st := s.taskSt()
	st.mu.Lock()
	st.roles[p.RoleID] = &roleTasks{status: 1, changed: true, data: []byte{1, 2, 3}}
	st.mu.Unlock()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	reqCh := make(chan uproto.PutRoleReq, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var buf []byte
		tmp := make([]byte, 64*1024)
		for {
			n, err := conn.Read(tmp)
			if n > 0 {
				buf = append(buf, tmp[:n]...)
				if typeID, payload, _, ok, ferr := gnet.PeekFrame(buf, maxFrame); ferr == nil && ok {
					if typeID == uproto.TypePutRole && len(payload) >= 4 {
						xid := binary.BigEndian.Uint32(payload) & ^gnet.RPCRequestBit
						var req uproto.PutRoleReq
						if derr := req.Decode(gnet.NewReader(payload[4:])); derr == nil {
							reqCh <- req
						}
						res := enc(&uproto.RpcRetcode{Retcode: 0})
						_, _ = conn.Write(gnet.Frame(uproto.TypePutRole, gnet.RPCPayload(xid, res)))
					}
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	s.db = newLink("db", ln.Addr().String(), nil, nil)
	s.db.start()
	defer s.db.close()
	deadline := time.Now().Add(2 * time.Second)
	for !s.db.up.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.putRole(p); err != nil {
		t.Fatalf("putRole: %v", err)
	}
	select {
	case req := <-reqCh:
		if req.DataMask != 0x03 || req.Value.DataMask != 0x03 {
			t.Fatalf("PutRoleReq.DataMask=%#x Value.DataMask=%#x, want 0x3/0x3", req.DataMask, req.Value.DataMask)
		}
		if req.Value.Bag.DbSaveCounter != 9697 {
			t.Fatalf("PutRoleReq DbSaveCounter=%d, want 9697", req.Value.Bag.DbSaveCounter)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for PutRoleReq")
	}
}
