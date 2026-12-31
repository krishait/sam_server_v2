package gogs

import (
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// mail.go: the mailbox on this line and the mails the line itself sends
// (gs DWARF + disassembly).
//
//   - The client talks about mail only through its line: C2S mail_op (58)
//     {u32 protocol id, u32 length (<= 0x1000), the protocol}. gs
//     (PlayerImpl::ForwardMailSysOP) checks that the role in it is the
//     player's own, puts the player's session into it and passes it to ctrl:
//     GetMailList 402, GetMail 404, DeleteMail 408, BlockPlayerMail 429; the
//     answers go from ctrl straight to the client. Anything wrong is
//     error_message 3.
//   - Attachments (GetMailAttach 406, GetAllMailAttach 424, sent on as
//     GGetAllMailAttach 426) and a player's own mail (PlayerSendMail 412) carry
//     VitalRoleData: money, cash and all bags as the line has them. The DB puts
//     the attachments into that bag, saves it together with the mailbox and
//     answers VDataEndSync (82) with the money and the changed slots only;
//     experience and reputation come before it as GetExpFromMail (423).
//   - gs locks the player for the answer (SyncLockPlayer, state "wait vsync",
//     45 s) and writes the slots over its own. Here the player goes on: what
//     the answer changed against the bag that was sent is added to the bag as
//     it is by then (applyVData). What a request pays with (the item and the
//     fee of a mail to a player, auction.go) leaves the bag at once and comes
//     back when the request is refused (syncHold). A second request waits for nothing, it is
//     refused (3); a role leaving the line is saved after the answer, else its
//     save would undo it.
//   - Mails of the line (UENET::SendSystemMail -> SystemSendMail 416): sender =
//     SYSTEM_MAIL_CONFIG id, sender type 3, no text (the client takes it from
//     the config). Quest mails (TaskInterface::SendSystemMail -> DeliverMail)
//     have the config's items (made in skillhost, bound), money, bind cash and
//     exp. What does not fit into a full backpack (PlayerImpl::ObtainItem) and
//     a rare item (quality > 3) nobody picked up before it vanished
//     (ItemMatterImpl) go as mail 5107.
//   - Items sent by the site, IWEB and events have proc 0x20000000 (NeedInit:
//     only tid and count are real); gs makes them when it reads them from the
//     DB (MakeItemEntry). skillhost does it here (op 0x1A), for mail and for
//     the bags at login.
//
// Not done: the mails of expired mounts and wings and of the returning
// players' activity.

const (
	tevMail = 22 // tasks.h TEV_MAIL: u32 mail

	mailMaxOp      = 0x1000 // mail_op length limit
	mailBagFull      = 5107 // 0x13f3: the item did not fit into the backpack
	mailMountExpired = 6989 // 0x1b4d: timed mount expired (PlayerMount::OnHeartbeat)
	mailWingExpired  = 6990 // 0x1b4e: timed wing expired (PlayerWing::OnHeartbeat)
	mailMaxItems     = 5
	mailSender     = 3 // sender type: system
	mailMaxTitle   = 0x40
	mailMaxText    = 0x190
	mailRare       = 3 // ItemMatterImpl: quality above it is mailed
	mailExpReason  = 0x16
	mailNoTrade    = 0x12 | 0x40 | 0x40000000 // Item::NoMail, IsAutoDel, IsLimitedItem
	syncTimeout    = 45 * time.Second         // PlayerVSyncTxn::SetTimeOut
	syncLeaveLimit = 15 * time.Second         // ctrl gives its DB call 10 s

	mailUnread = 0x01
	mailObj    = 0x02
	mailMoney  = 0x04
	mailBind   = 0x08
	mailExp    = 0x10
	mailCash   = 0x20
)

// vsync is a request with VitalRoleData that ctrl has not answered yet.
type vsync struct {
	p    *Player
	what string
	hold *syncHold
	sent uproto.VitalRoleData
	at   time.Time
	done chan struct{}
}

// syncHold is what a request pays with: it leaves the bag when the request goes
// out, so it can not be used twice while ctrl works on it.
type syncHold struct {
	loc   uint8
	idx   int
	tid   int32
	n     int64 // of the item in slot idx; 0: no item
	money int64
	cash  bool // the DB takes cash or bind cash, how much is known only there

	it *invItem // taken
}

type mailState struct {
	mu       sync.Mutex
	pend     map[int64]*vsync
	leaving  map[int64]bool                     // no new requests: the role is being saved
	saving   map[int64]chan struct{}            // autosave.go: new requests wait
	applying map[int64]*vsync                   // answered, the bag is being changed
	out      func(*uproto.SystemSendMail) error // tests: capture the mails of the line
}

// protoMsg is a protocol both ways.
type protoMsg interface {
	Encode(*gnet.Writer)
	Decode(*gnet.Reader) error
}

func (s *Server) handleMailCmd(p *Player, name string, data []byte) bool {
	if name != "mail_op" {
		return false
	}
	if len(data) < 10 || le32(data, 6) > mailMaxOp || int(le32(data, 6)) != len(data)-10 || !s.mailOp(p, le32(data, 2), data[10:]) {
		s.invError(p)
	}
	return true
}

// mailOp is UENET::ForwardMailSysOP; false: error 3.
func (s *Server) mailOp(p *Player, typ uint32, body []byte) bool {
	parse := func(m protoMsg) bool { return m.Decode(gnet.NewReader(body)) == nil }
	pass := func(m protoMsg, role *int64, sid *uint32) bool {
		if !parse(m) || *role != p.RoleID {
			return false
		}
		*sid = p.UclientSid
		return s.ctrl.send(typ, m) == nil
	}
	ok := false
	switch typ {
	case uproto.TypeGetMailList:
		m := &uproto.GetMailList{}
		ok = pass(m, &m.Roleid, &m.UclientSid)
	case uproto.TypeGetMail:
		m := &uproto.GetMail{}
		ok = pass(m, &m.Roleid, &m.UclientSid)
	case uproto.TypeDeleteMail:
		m := &uproto.DeleteMail{}
		ok = pass(m, &m.Roleid, &m.UclientSid)
	case uproto.TypeBlockPlayerMail:
		m := &uproto.BlockPlayerMail{}
		ok = pass(m, &m.Roleid, &m.UclientSid)
	case uproto.TypeGetMailAttach:
		// the client's VitalRoleData is empty; it is replaced here
		m := &uproto.GetMailAttach{}
		ok = parse(m) && m.Roleid == p.RoleID && s.syncStart(p, "mail attachments", nil, func(v uproto.VitalRoleData) error {
			m.UclientSid, m.Vdata = p.UclientSid, v
			return s.ctrl.send(typ, m)
		})
	case uproto.TypeGetAllMailAttach:
		m := &uproto.GetAllMailAttach{}
		ok = parse(m) && m.Roleid == p.RoleID && s.mailTakeAll(p)
	case uproto.TypePlayerSendMail:
		m := &uproto.PlayerSendMail{}
		ok = parse(m) && m.Roleid == p.RoleID && s.playerMail(p, m)
	}
	if ok {
		s.count("mail.op")
	} else {
		s.count("mail.op_refused")
	}
	return ok
}

// mailTakeAll is Handle_GetAllMailAttach.
func (s *Server) mailTakeAll(p *Player) bool {
	return s.syncStart(p, "all mail attachments", nil, func(v uproto.VitalRoleData) error {
		return s.ctrl.send(uproto.TypeGGetAllMailAttach, &uproto.GGetAllMailAttach{Roleid: p.RoleID, UclientSid: p.UclientSid, Vdata: v})
	})
}

// playerMail is Handle_PlayerSendMail: a mail to another player.
func (s *Server) playerMail(p *Player, m *uproto.PlayerSendMail) bool {
	if m.Receiver == m.Roleid || len(m.Title) > mailMaxTitle || len(m.Context) > mailMaxText {
		return false
	}
	hold := &syncHold{money: s.mailFee()}
	b := s.bagOf(p)
	b.mu.Lock()
	ok := b.money >= hold.money
	if n := int64(m.AttachObjNum); ok && n > 0 { // CheckItemTrade
		var it *invItem
		if m.Location >= invNormal && m.Location <= invServant {
			it = b.inv[m.Location].item(int(m.AttachObjPos))
			hold.loc, hold.idx, hold.n = uint8(m.Location), int(m.AttachObjPos), n
		}
		ok = it != nil && it.count >= n && !(it.noSplit() && it.count != n) && uint32(it.proc)&mailNoTrade == 0
		if ok {
			hold.tid = it.tid
		}
	}
	b.mu.Unlock()
	return ok && s.syncStart(p, "a mail to a player", hold, func(v uproto.VitalRoleData) error {
		w := gnet.NewWriter(1024)
		v.Encode(w)
		m.UclientSid, m.Vdata = p.UclientSid, w.Bytes()
		return s.ctrl.send(uproto.TypePlayerSendMail, m)
	})
}

// mailFee is get_mail_fee: SPECIAL_ID_CONFIG send_mail_cost_money.
func (s *Server) mailFee() (fee int64) {
	if el := s.elements(); el != nil {
		_ = el.Each(el.Schema.DataType("SPECIAL_ID_CONFIG"), func(r *gamedata.Record) bool {
			fee = recInt(r, "send_mail_cost_money")
			return false
		})
	}
	return fee
}

// onMailCtrl takes the mail protocols of ctrl.
func (s *Server) onMailCtrl(typ uint32, payload []byte) bool {
	r := gnet.NewReader(payload)
	switch typ {
	case uproto.TypeVDataEndSync:
		var m uproto.VDataEndSync
		if m.Decode(r) == nil {
			s.syncEnd(&m)
		}
	case uproto.TypeAcceptChargeAwardRe: // charge_award.go
		var m uproto.AcceptChargeAwardRe
		if m.Decode(r) == nil {
			s.chargeAwardRe(&m)
		}
	case uproto.TypeGetExpFromMail:
		var m uproto.GetExpFromMail
		if m.Decode(r) == nil {
			s.mailExp(&m)
		}
	case uproto.TypeGetAllMailAttach: // the gate's way of "take all" (C++ gs ignores it)
		var m uproto.GetAllMailAttach
		if m.Decode(r) == nil {
			if p := s.world.Get(m.Roleid); p != nil {
				s.mailTakeAll(p)
			}
		}
	default:
		return false
	}
	return true
}

// mailExp is player_get_exp_from_mail.
func (s *Server) mailExp(m *uproto.GetExpFromMail) {
	role := m.MailId.Roleid
	p := s.world.Get(role)
	if p == nil {
		log.Printf("gogs: role %d is gone, exp %d of mail %d lost", role, m.Exp, m.MailId.MailId)
		s.count("mail.exp_lost")
		return
	}
	if m.Exp > 0 {
		if s.combat != nil && s.combat.link.up() {
			s.combat.link.send(0x1B, (&skillW{}).i64(role).i64(m.Exp).u8(mailExpReason).i32(int32(m.MailId.MailId)))
		} else {
			log.Printf("gogs: role %d: no skillhost, exp %d of mail %d lost", role, m.Exp, m.MailId.MailId)
			s.count("mail.exp_lost")
		}
	}
	if m.AddCashReputation > 0 {
		s.repuAdd(p, repuVip, m.AddCashReputation)
	}
	for _, r := range m.Reputations {
		if r.ReputationId > 0 {
			s.repuAdd(p, int(r.ReputationId), r.Reputation)
		}
	}
	s.count("mail.exp")
}

// ---- the bag in the DB and here ----

// vitalData is UENET::GetVitalRoleData.
func (s *Server) vitalData(p *Player) uproto.VitalRoleData {
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	var v uproto.VitalRoleData
	if p.info != nil {
		v.Accountid = append([]byte(nil), p.info.Accountid...)
		v.CashUsed, v.CashSerial = p.info.CashUsed+b.cashUsed, p.info.CashSerial+b.cashOps
		v.Bag = p.info.Bag
	}
	v.CashTotal = b.cashTotal
	b.saveCounter++
	b.store(&v.Bag)
	v.Bag.DbSaveCounter = b.saveCounter
	return v
}

// syncStart sends a request with the player's VitalRoleData; false: refused
// (another one is not answered, dead, leaving, hold is not there) or not sent.
func (s *Server) syncStart(p *Player, what string, hold *syncHold, send func(uproto.VitalRoleData) error) bool {
	if s.isDead(p) {
		return false
	}
	ms := s.saveLock(p.RoleID)
	if old := ms.pend[p.RoleID]; ms.leaving[p.RoleID] || old != nil && time.Since(old.at) < syncTimeout {
		ms.mu.Unlock()
		return false
	} else if old != nil {
		s.syncLost(old)
		delete(ms.pend, p.RoleID)
		close(old.done)
	}
	y := &vsync{p: p, what: what, hold: hold, at: time.Now(), done: make(chan struct{})}
	if ms.pend == nil {
		ms.pend = map[int64]*vsync{}
	}
	y.sent = s.vitalData(p) // before the request: its answer may be here at once
	if hold != nil && !s.holdTake(p, hold) {
		ms.mu.Unlock()
		return false
	}
	ms.pend[p.RoleID] = y
	ms.mu.Unlock()
	if err := send(y.sent); err != nil {
		log.Printf("gogs: role %d: %s not sent: %v", p.RoleID, what, err)
		if s.syncTake(p.RoleID, y) != nil {
			s.holdBack(p, hold)
		}
		return false
	}
	return true
}

// syncTake removes and returns the waiting request (only y when given).
func (s *Server) syncTake(role int64, y *vsync) *vsync {
	ms := &s.mail
	ms.mu.Lock()
	defer ms.mu.Unlock()
	cur := ms.pend[role]
	if cur == nil || y != nil && cur != y {
		return nil
	}
	delete(ms.pend, role)
	return cur
}

// syncEnd is VDataEndSync::Handle -> VSyncComplete / player_cancel_sync.
func (s *Server) syncEnd(m *uproto.VDataEndSync) {
	ms := &s.mail
	ms.mu.Lock()
	y := ms.pend[m.Roleid]
	if y != nil {
		delete(ms.pend, m.Roleid)
		if ms.applying == nil {
			ms.applying = map[int64]*vsync{}
		}
		ms.applying[m.Roleid] = y
	}
	ms.mu.Unlock()
	if y == nil {
		log.Printf("gogs: role %d: VDataEndSync (%d) nobody waits for", m.Roleid, m.Retcode)
		s.count("mail.sync_late")
		return
	}
	defer func() {
		ms.mu.Lock()
		if ms.applying[m.Roleid] == y {
			delete(ms.applying, m.Roleid)
		}
		ms.mu.Unlock()
		close(y.done)
	}()
	if m.Retcode != uproto.ErrSuccess {
		log.Printf("gogs: role %d: %s refused, %d", m.Roleid, y.what, m.Retcode)
		s.count("mail.sync_refused")
		s.holdBack(y.p, y.hold)
		return
	}
	s.applyVData(y.p, y.hold, &y.sent, &m.Vdata)
	s.count("mail.sync")
}

// syncClose waits for the answer of a role that leaves the line and refuses
// new requests until syncOpen.
func (s *Server) syncClose(role int64) {
	ms := s.saveLock(role)
	if ms.leaving == nil {
		ms.leaving = map[int64]bool{}
	}
	ms.leaving[role] = true
	y := ms.pend[role]
	if y == nil {
		y = ms.applying[role]
	}
	ms.mu.Unlock()
	if y == nil {
		return
	}
	t := time.NewTimer(time.Until(y.at.Add(syncLeaveLimit)))
	defer t.Stop()
	select {
	case <-y.done:
	case <-t.C:
		if s.syncTake(role, y) != nil {
			s.syncLost(y)
		}
	}
}

func (s *Server) syncOpen(role int64) {
	s.mail.mu.Lock()
	delete(s.mail.leaving, role)
	s.mail.mu.Unlock()
}

// syncLost: ctrl did not answer. What the request paid with does not come
// back, the DB may have taken it.
func (s *Server) syncLost(y *vsync) {
	s.count("mail.sync_lost")
	h := y.hold
	if h == nil {
		log.Printf("gogs: role %d: no answer to %s", y.p.RoleID, y.what)
		return
	}
	b := s.bagOf(y.p)
	b.mu.Lock()
	b.cashHeld = b.cashHeld && !h.cash
	b.mu.Unlock()
	log.Printf("gogs: role %d: no answer to %s, %d of item %d and %d money went with it", y.p.RoleID, y.what, h.n, h.tid, h.money)
}

// holdTake takes what a request pays with out of the bag; false: not there.
func (s *Server) holdTake(p *Player, h *syncHold) bool {
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.money < h.money {
		return false
	}
	if h.n > 0 {
		if h.loc > invServant {
			return false
		}
		it := b.inv[h.loc].item(h.idx)
		if it == nil || it.tid != h.tid || it.count < h.n {
			return false
		}
		h.it = it.clone()
		h.it.count, h.it.mall = h.n, min(it.mall, h.n)
		b.inv[h.loc].takeAt(h.idx, h.tid, h.n)
	}
	b.money -= h.money
	b.cashHeld = b.cashHeld || h.cash
	b.dirty = true
	return true
}

// holdBack: the request was refused.
func (s *Server) holdBack(p *Player, h *syncHold) {
	if h == nil {
		return
	}
	b := s.bagOf(p)
	b.mu.Lock()
	b.money = min(b.money+h.money, moneyCapacity)
	b.cashHeld = b.cashHeld && !h.cash
	if h.it != nil {
		for _, idx := range b.inv[h.loc].putAt(h.idx, h.it) {
			s.sendItemInfo(p, b, int(h.loc), idx)
		}
	}
	b.dirty = true
	s.sendMoney(p, b)
	b.mu.Unlock()
	if h.it != nil && h.it.count > 0 {
		s.mailItem(p.RoleID, h.it, "no place any more")
	}
}

// heldOut takes h out of the bag that was sent: the bag here has given it.
func (h *syncHold) heldOut(sent *uproto.VitalRoleData) {
	sent.Bag.Money -= h.money
	if h.n == 0 {
		return
	}
	list := [3][]uproto.RoleItem{sent.Bag.NormalBackpack, sent.Bag.EquipBackpack, sent.Bag.ServantBackpack}[h.loc]
	for i := range list {
		if list[i].Pos == int32(h.idx) && list[i].Id == h.tid {
			list[i].TotalCount -= int32(h.n)
			return
		}
	}
}

// applyVData adds what the DB changed (got against sent) to the bag as it is
// now, and shows it: self_item_info per slot, money, cash.
func (s *Server) applyVData(p *Player, h *syncHold, sent, got *uproto.VitalRoleData) {
	type slotRef struct {
		loc uint8
		idx int
	}
	b := s.bagOf(p)
	var touched []slotRef
	touch := func(loc uint8, idx int) {
		for _, t := range touched {
			if t.loc == loc && t.idx == idx {
				return
			}
		}
		touched = append(touched, slotRef{loc, idx})
	}
	var left []*invItem
	sentMoney := sent.Bag.Money
	b.mu.Lock()
	if got.Bag.DbSaveCounter > b.saveCounter {
		b.saveCounter = got.Bag.DbSaveCounter
	}
	if h != nil {
		h.heldOut(sent)
		if h.n > 0 {
			touch(h.loc, h.idx)
		}
		b.cashHeld = b.cashHeld && !h.cash
	}
	b.money = max(0, min(b.money+got.Bag.Money-sent.Bag.Money, moneyCapacity))
	b.bindCash = int32(max(0, min(int64(b.bindCash)+int64(got.Bag.BindCash)-int64(sent.Bag.BindCash), bindCashCapacity)))
	cashAdd := got.CashTotal - b.cashTotal
	if h == nil || !h.cash || got.CashTotal == sent.CashTotal { // only grows (cash.go)
		cashAdd = max(0, cashAdd)
	}
	b.cashTotal += cashAdd
	b.cash += cashAdd
	old := [3][]uproto.RoleItem{sent.Bag.NormalBackpack, sent.Bag.EquipBackpack, sent.Bag.ServantBackpack}
	now := [3][]uproto.RoleItem{got.Bag.NormalBackpack, got.Bag.EquipBackpack, got.Bag.ServantBackpack}
	for loc := uint8(invNormal); loc <= invServant; loc++ {
		v := b.inv[loc]
		for i := range now[loc] {
			ri := &now[loc][i]
			n, mall := int64(ri.TotalCount), int64(ri.MallCount)
			for j := range old[loc] {
				o := &old[loc][j]
				if o.Pos != ri.Pos {
					continue
				}
				if o.Id == ri.Id {
					n, mall = n-int64(o.TotalCount), mall-int64(o.MallCount)
				} else if idx := v.takeAt(int(o.Pos), o.Id, int64(o.TotalCount)); idx >= 0 {
					touch(loc, idx)
				}
			}
			if n < 0 {
				if idx := v.takeAt(int(ri.Pos), ri.Id, -n); idx >= 0 {
					touch(loc, idx)
				}
				continue
			}
			it := s.makeItem(ri)
			if n == 0 || it == nil {
				continue
			}
			if t := s.tmpl(ri.Id); t != nil && t.pile > 0 {
				it.pile = t.pile
			}
			it.count, it.mall = n, max(0, min(mall, n))
			for _, idx := range v.putAt(int(ri.Pos), it) {
				touch(loc, idx)
			}
			if it.count > 0 {
				left = append(left, it)
			}
		}
	}
	b.dirty = true
	cash := b.cash
	for _, t := range touched {
		s.sendItemInfo(p, b, int(t.loc), t.idx)
	}
	s.sendMoney(p, b)
	s.invSend(p, newPkt(s2cBindCash).i32(b.bindCash).i32(0).i32(0).i32(0))
	b.mu.Unlock()
	if cashAdd != 0 {
		s.invSend(p, newPkt(s2cPlayerCash).i32(cash))
	}
	for _, it := range left { // the place was taken meanwhile
		s.mailItem(p.RoleID, it, "no place any more")
	}
	log.Printf("gogs: role %d: DB changed %d slots, money %+d, bind cash %+d, cash %+d", p.RoleID, len(touched),
		got.Bag.Money-sentMoney, got.Bag.BindCash-sent.Bag.BindCash, cashAdd)
	for _, t := range touched {
		s.makeStored(p, t.loc, t.idx)
	}
}

// takeAt takes n of tid from slot idx (as far as they are there); -1: nothing.
func (v *inventory) takeAt(idx int, tid int32, n int64) int {
	it := v.item(idx)
	if it == nil || it.tid != tid {
		return -1
	}
	it.count -= n
	it.mall = max(0, min(it.mall, it.count))
	if it.count <= 0 {
		v.slots[idx] = nil
	}
	return idx
}

// putAt puts an item into slot idx, what does not fit there onto its stacks
// and into empty slots. it.count is what is left; it returns the slots.
func (v *inventory) putAt(idx int, it *invItem) (slots []int) {
	pile := max(it.pile, 1)
	put := func(i int) {
		o, n := v.slots[i], int64(0)
		if o == nil {
			n = min(it.count, pile)
			c := it.clone()
			c.count, c.mall = n, min(it.mall, n)
			v.slots[i] = c
		} else if !o.noPiled() && canPileTogether(o, it) {
			n = min(it.count, o.pile-o.count)
			o.count += n
			o.mall += min(it.mall, n)
		}
		if n > 0 {
			it.count -= n
			it.mall -= min(it.mall, n)
			slots = append(slots, i)
		}
	}
	if idx >= 0 && idx < len(v.slots) {
		put(idx)
	}
	for _, empty := range []bool{false, true} {
		for i := 0; i < len(v.slots) && it.count > 0; i++ {
			if (v.slots[i] == nil) == empty {
				put(i)
			}
		}
	}
	return slots
}

// ---- items that are not made yet ----

// needsInit: Item::NeedInit, kept as stored until skillhost makes it.
func (it *invItem) needsInit() bool { return it != nil && it.raw && it.proc&procNeedInit != 0 }

// makeStored asks skillhost for the real item of a slot (op 0x1A).
func (s *Server) makeStored(p *Player, loc uint8, idx int) {
	if s.combat == nil || !s.combat.link.up() {
		return
	}
	b := s.bagOf(p)
	b.mu.Lock()
	it := b.inv[loc].item(idx)
	if !it.needsInit() || s.tmpl(it.tid) == nil {
		b.mu.Unlock()
		return
	}
	w := (&skillW{}).i64(p.RoleID).u8(loc)
	putSkillItem(w, it, idx)
	b.mu.Unlock()
	s.combat.link.send(0x1A, w)
}

// makeAllStored: the same for the bags as they came from the DB.
func (s *Server) makeAllStored(p *Player) {
	if s.combat == nil || !s.combat.link.up() {
		return
	}
	b := s.bagOf(p)
	for loc := uint8(invNormal); loc <= invServant; loc++ {
		for i := 0; i < b.inv[loc].size(); i++ {
			s.makeStored(p, loc, i)
		}
	}
}

// onItemMade is 0x9B: the made item takes the place of the stored one.
func (s *Server) onItemMade(r *skillR) {
	role, loc, ok, tid := r.i64(), r.u8(), r.u8(), r.i32()
	ri := uproto.RoleItem{Id: r.i32(), Location: r.i32(), Pos: r.i32()}
	r.off -= 12
	it := s.getSkillItem(r)
	if r.bad || loc > invServant {
		return
	}
	if ok == 0 || it == nil {
		log.Printf("gogs: role %d: item %d could not be made, kept as stored", role, tid)
		s.count("mail.item_bad")
		return
	}
	p := s.world.Get(role)
	if p == nil {
		return
	}
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	v := b.inv[loc]
	idx := int(ri.Pos)
	if o := v.item(idx); !o.needsInit() || o.tid != tid { // moved meanwhile
		idx = -1
		for i, o := range v.slots {
			if o.needsInit() && o.tid == tid {
				idx = i
				break
			}
		}
		if idx < 0 {
			return
		}
	}
	o := v.slots[idx]
	it.count = o.count // as it is now (split or used meanwhile)
	if it.pile > 0 {
		it.count = min(it.count, it.pile)
	}
	it.mall, it.guid = min(o.mall, it.count), o.guid
	v.slots[idx] = it
	b.dirty = true
	s.sendItemInfo(p, b, int(loc), idx)
	s.count("mail.item_made")
}

// ---- mails of the line ----

// isPlayerID is IsPlayerID.
func isPlayerID(id int64) bool { return id > 0 && uint64(id)>>56 == 0 }

type sysMail struct {
	role  int64
	tid   int32 // SYSTEM_MAIL_CONFIG
	items []*invItem
	money int64
	bind  int64
	exp   int64
	title string // optional parameter string encoded as UTF-16LE into Header.Title
}

var errMailItems = errors.New("too many items")

// sendSysMail is UENET::SendSystemMail (without a title: the client shows the
// texts of the config; with a title: parameter string for {0} formatting).
func (s *Server) sendSysMail(m sysMail) error {
	if len(m.items) > mailMaxItems {
		return errMailItems
	}
	v := uproto.Mail{Header: uproto.MailHeader{Sender: int64(m.tid), SenderType: mailSender, Receiver: m.role, Attribute: mailUnread},
		AttachMoney: max(m.money, 0), AttachBindCash: max(m.bind, 0), AttachExp: max(m.exp, 0)}
	if m.title != "" {
		v.Header.Title = uproto.EncodeUTF16LE(m.title)
	}
	for _, it := range m.items {
		v.AttachObjs = append(v.AttachObjs, it.dbItem(-1))
	}
	for _, a := range []struct {
		on  bool
		bit uint8
	}{{len(v.AttachObjs) > 0, mailObj}, {v.AttachMoney > 0, mailMoney}, {v.AttachBindCash > 0, mailBind}, {v.AttachExp > 0, mailExp}} {
		if a.on {
			v.Header.Attribute |= a.bit
		}
	}
	send := s.mail.out
	if send == nil {
		send = func(m *uproto.SystemSendMail) error { return s.ctrl.send(uproto.TypeSystemSendMail, m) }
	}
	err := send(&uproto.SystemSendMail{Mail: v})
	if err == nil {
		s.count("mail.sent")
	}
	return err
}

// mailItem sends an item that found no place (ObtainItem, ItemMatterImpl::SendMail).
func (s *Server) mailItem(role int64, it *invItem, why string) {
	it.mall = 0
	if err := s.sendSysMail(sysMail{role: role, tid: mailBagFull, items: []*invItem{it}}); err != nil {
		log.Printf("gogs: role %d: item %d x%d lost (%s), mail not sent: %v", role, it.tid, it.count, why, err)
		s.count("mail.item_lost")
		return
	}
	log.Printf("gogs: role %d: item %d x%d sent by mail (%s)", role, it.tid, it.count, why)
	s.count("mail.item_sent")
}

// deliverMail is PlayerImpl::DeliverMail(mail) from the Go side: skillhost
// makes the items and answers like a quest does (questMail).
func (s *Server) deliverMail(p *Player, mail int32) {
	s.taskEvent(p, tevMail, (&skillW{}).i32(mail).b)
}

// questMail is PlayerImpl::DeliverMail(mail): the items come from skillhost.
func (s *Server) questMail(role int64, tid int32, items []*invItem) {
	m := sysMail{role: role, tid: tid, items: items}
	if el := s.elements(); el != nil {
		if r, err := el.GetByName("SYSTEM_MAIL_CONFIG", uint32(tid)); err == nil {
			m.money, m.bind, m.exp = recInt(r, "money"), recInt(r, "bind_cash"), recInt(r, "exp")
		}
	}
	if err := s.sendSysMail(m); err != nil {
		log.Printf("gogs: role %d: quest mail %d with %d items lost: %v", role, tid, len(items), err)
		s.count("mail.quest_lost")
		return
	}
	log.Printf("gogs: role %d: quest mail %d, %d items, money %d, bind cash %d, exp %d", role, tid, len(items), m.money, m.bind, m.exp)
	s.count("mail.quest_sent")
}

// ---- boss damage-rank award mails (DAMAGE_AWARD_CONFIG) ----

type damageAwardTier struct {
	rankMax int32
	items   [2][2]int32
}

// parseDamageAward reads DAMAGE_AWARD_CONFIG raw bytes:
// @8 award_mail_tid, @12 + 20*i {rank_max, item0_tid, item0_cnt, item1_tid, item1_cnt}.
func parseDamageAward(raw []byte) (mailTid int32, tiers []damageAwardTier) {
	if len(raw) < 332 {
		return 0, nil
	}
	mailTid = int32(le32(raw, 8))
	for i := 0; i < 16; i++ {
		off := 12 + 20*i
		rm := int32(le32(raw, off))
		if rm <= 0 {
			break
		}
		tiers = append(tiers, damageAwardTier{
			rankMax: rm,
			items: [2][2]int32{
				{int32(le32(raw, off+4)), int32(le32(raw, off+8))},
				{int32(le32(raw, off+12)), int32(le32(raw, off+16))},
			},
		})
	}
	return mailTid, tiers
}

// dispatchDamageAward mails DAMAGE_AWARD_CONFIG rewards to players ranked by
// descending damage dealt to a boss.
func (s *Server) dispatchDamageAward(awardID int32, dmg map[int64]int64) {
	el := s.elements()
	if el == nil || awardID <= 0 || len(dmg) == 0 {
		return
	}
	r, err := el.GetByName("DAMAGE_AWARD_CONFIG", uint32(awardID))
	if err != nil || r == nil {
		return
	}
	mailTid, tiers := parseDamageAward(r.Raw)
	if mailTid <= 0 || len(tiers) == 0 {
		return
	}
	type entry struct {
		role int64
		dmg  int64
	}
	var list []entry
	for role, d := range dmg {
		if d > 0 && isPlayerID(role) {
			list = append(list, entry{role: role, dmg: d})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].dmg != list[j].dmg {
			return list[i].dmg > list[j].dmg
		}
		return list[i].role < list[j].role
	})
	for i, e := range list {
		rank := int32(i + 1)
		var tier *damageAwardTier
		for k := range tiers {
			if rank <= tiers[k].rankMax {
				tier = &tiers[k]
				break
			}
		}
		if tier == nil {
			continue
		}
		m := sysMail{role: e.role, tid: mailTid, title: fmt.Sprintf("%d,%d", e.dmg, rank)} // {0} damage, {1} place
		for _, pair := range tier.items {
			tid, cnt := pair[0], pair[1]
			if cnt <= 0 {
				continue
			}
			if tid == -2 {
				m.money += int64(cnt)
				continue
			}
			if tid <= 0 {
				continue
			}
			pile := int64(1)
			if t := s.tmpl(tid); t != nil && t.pile > 0 {
				pile = t.pile
			}
			loc := int32(s.bagLocOf(tid))
			for rem := int64(cnt); rem > 0 && len(m.items) < mailMaxItems; {
				stack := min(rem, pile)
				m.items = append(m.items, &invItem{
					tid:      tid,
					count:    stack,
					pile:     pile,
					proc:     procNeedInit | procBind2,
					raw:      true,
					location: loc,
				})
				rem -= stack
			}
		}
		if len(m.items) > 0 || m.money > 0 {
			if err := s.sendSysMail(m); err == nil {
				s.count("mail.damage_award")
			} else {
				log.Printf("gogs: damage award %d mail %d to role %d failed: %v", awardID, mailTid, e.role, err)
			}
		}
	}
}
