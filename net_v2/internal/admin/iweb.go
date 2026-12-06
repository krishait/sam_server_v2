package admin

// IWEB: the XML-over-TCP admin port of the original ctrl ([IWEBManager] in
// ctrl gamesys.conf, 21800 / 31800). The site (sam_v3 src/Game/Iweb.php) uses
// it for mail with items, character lookup, bans, announcements and line info.
//
// Wire format: uint32 little-endian length + XML.
//   request:  <root cmd_data="Cmd" attr="..."></root>
//   reply:    <cmd_command cmd_data="Cmd" return="true" attr="..." />
//             <cmd_command cmd_data="Cmd" return="false" desc="why" />
// MailToPlayer answers twice: return="true" when accepted, then the result
// (return="true", or return="false" desc="mbox full").
//
// The handlers work on the same SQLite store as the db service and use ctrl
// for players in game, as the admin panel does.

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"samnet/internal/ctrl"
	"samnet/internal/gnet"
	"samnet/internal/handler"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// IWEBLive is what the IWEB port needs from ctrl.
type IWEBLive interface {
	Live
	NotifyNewMail(roleID int64, mailID uint16)
	AdminApplyAccountForbid(accountID string, list []uproto.RoleForbid)
	SetAccountForbid(accountID string, list []uproto.RoleForbid)
	RoleLine(roleID int64) int32
	OnlineCount() int
	IWEBSettings() (listen, baseData, hintFile string, clusterID, gameID int32)
}

const (
	iwebMaxFrame     = 1 << 20
	iwebMailboxLimit = 200
	iwebPageSize     = 50
	iwebMailSender   = "奖品" // the sender name the original ctrl puts on IWEB mail
	iwebTimeFormat   = "2006-01-02 15:04:05"
)

// IWEB is a running IWEB listener.
type IWEB struct {
	a         *Admin
	live      IWEBLive
	items     ctrl.ItemTable
	hints     map[string]string
	clusterID int32
	gameID    int32
	ln        net.Listener

	loopMu sync.Mutex
	loops  []*loopBull
	stop   chan struct{}
	wg     sync.WaitGroup
}

type loopBull struct {
	text     string
	start    int64
	end      int64
	interval int64
	next     int64
}

// StartIWEB opens the IWEB port from ctrl's config. It returns nil, nil when
// ctrl has no [IWEBManager] port.
func (a *Admin) StartIWEB(live IWEBLive) (*IWEB, error) {
	listen, baseData, hintFile, clusterID, gameID := live.IWEBSettings()
	if listen == "" {
		return nil, nil
	}
	if a.store == nil {
		return nil, errors.New("iweb: no db store in this process")
	}
	if a.live == nil {
		a.SetLive(live)
	}
	w := &IWEB{a: a, live: live, hints: defaultHints(), clusterID: clusterID, gameID: gameID, stop: make(chan struct{})}
	if baseData != "" {
		t, err := ctrl.LoadItemTable(baseData)
		if err != nil {
			log.Printf("samnet[iweb] WARNING: items from %s not loaded (%v); mail items will be refused", baseData, err)
		} else {
			w.items = t
		}
	}
	if hintFile != "" {
		if err := loadHints(hintFile, w.hints); err != nil {
			log.Printf("samnet[iweb] hint file %s: %v (using defaults)", hintFile, err)
		}
	}
	w.loadAccountForbids()
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, fmt.Errorf("iweb listen %s: %w", listen, err)
	}
	w.ln = ln
	w.wg.Add(2)
	go w.acceptLoop()
	go w.loopBullTicker()
	log.Printf("samnet[iweb] listening on %s (items=%d)", ln.Addr(), len(w.items))
	return w, nil
}

// Addr is the listen address.
func (w *IWEB) Addr() net.Addr { return w.ln.Addr() }

// Close stops the listener.
func (w *IWEB) Close() {
	select {
	case <-w.stop:
		return
	default:
	}
	close(w.stop)
	_ = w.ln.Close()
	w.wg.Wait()
}

func (w *IWEB) acceptLoop() {
	defer w.wg.Done()
	for {
		c, err := w.ln.Accept()
		if err != nil {
			select {
			case <-w.stop:
				return
			default:
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go w.serve(c)
	}
}

func (w *IWEB) serve(c net.Conn) {
	defer c.Close()
	peer := c.RemoteAddr().String()
	for {
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Minute))
		var hdr [4]byte
		if _, err := io.ReadFull(c, hdr[:]); err != nil {
			return
		}
		n := binary.LittleEndian.Uint32(hdr[:])
		if n == 0 || n > iwebMaxFrame {
			log.Printf("samnet[iweb] %s: bad frame length %d", peer, n)
			return
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(c, buf); err != nil {
			return
		}
		cmd, attrs, err := parseIWEB(buf)
		if err != nil {
			log.Printf("samnet[iweb] %s: %v", peer, err)
			return // the original drops the session on a parse error
		}
		send := func(b []byte) {
			_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
			var h [4]byte
			binary.LittleEndian.PutUint32(h[:], uint32(len(b)))
			_, _ = c.Write(append(h[:], b...))
		}
		log.Printf("samnet[iweb] %s cmd=%s", peer, cmd)
		w.dispatch(cmd, attrs, send)
	}
}

// parseIWEB reads the root element's attributes.
func parseIWEB(b []byte) (string, map[string]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = false
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", nil, fmt.Errorf("xml parse error: %v", err)
		}
		if se, ok := tok.(xml.StartElement); ok {
			attrs := map[string]string{}
			for _, a := range se.Attr {
				attrs[a.Name.Local] = a.Value
			}
			cmd := strings.TrimSpace(attrs["cmd_data"])
			if cmd == "" {
				return "", nil, errors.New("cannot find cmd_data")
			}
			return cmd, attrs, nil
		}
	}
}

// --- replies ---

type kv struct{ k, v string }

func xmlEsc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return strings.ReplaceAll(b.String(), "&#xA;", "\n")
}

func replyOK(cmd string, attrs ...kv) []byte {
	var b strings.Builder
	b.WriteString(`<cmd_command cmd_data="`)
	b.WriteString(xmlEsc(cmd))
	b.WriteString(`" return="true" `)
	for _, a := range attrs {
		b.WriteString(a.k)
		b.WriteString(`="`)
		b.WriteString(xmlEsc(a.v))
		b.WriteString(`" `)
	}
	b.WriteString(`/>`)
	return []byte(b.String())
}

func replyFail(cmd, desc string) []byte {
	return []byte(`<cmd_command cmd_data="` + xmlEsc(cmd) + `" return="false" desc="` + xmlEsc(desc) + `" />`)
}

func itoa[T ~int | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32](v T) string {
	return strconv.FormatInt(int64(v), 10)
}

func fmtTime(t int32) string {
	if t <= 0 {
		return ""
	}
	return time.Unix(int64(t), 0).Format(iwebTimeFormat)
}

func attrInt(attrs map[string]string, key string) (int64, bool) {
	v, err := strconv.ParseInt(strings.TrimSpace(attrs[key]), 10, 64)
	return v, err == nil
}

// --- dispatch ---

func (w *IWEB) dispatch(cmd string, at map[string]string, send func([]byte)) {
	switch cmd {
	case "MailToPlayer":
		w.mailToPlayer(at, send)
	case "GetChar":
		send(w.getChar(at))
	case "GetAccCharList":
		send(w.getAccCharList(at))
	case "GetAccID":
		send(w.getAccID(at))
	case "AllLineRoleNum":
		send(replyOK(cmd, kv{"rolecount", itoa(w.live.OnlineCount())}))
	case "LineInfo":
		send(w.lineInfo(at))
	case "AddForbidTalk", "AddForbidLogin":
		send(w.addRoleForbid(cmd, at))
	case "DelForbidTalk", "DelForbidLogin":
		send(w.delRoleForbid(cmd, at))
	case "GetRoleForbidChat", "GetRoleForbidLogin":
		send(w.getRoleForbid(cmd, at))
	case "AddForbidAccount", "AddForbidAccountTrade":
		send(w.addAccountForbid(cmd, at))
	case "DelForbidAccount", "DelForbidAccountTrade":
		send(w.delAccountForbid(cmd, at))
	case "QueryForbidRoles":
		send(w.queryForbidRoles(at))
	case "QueryForbidAccounts":
		send(w.queryForbidAccounts(at))
	case "Bull":
		send(w.bull(at))
	case "LoopBull":
		send(w.addLoopBull(at))
	case "StopLoopBull":
		w.loopMu.Lock()
		w.loops = nil
		w.loopMu.Unlock()
		send(replyOK(cmd))
	case "QueryRoleInfo":
		send(w.queryRoleInfo(at))
	case "GetServerInfo":
		send(replyOK(cmd, kv{"cluster_id", itoa(w.clusterID)}, kv{"game_id", itoa(w.gameID)}))
	default:
		log.Printf("samnet[iweb] unknown command %q", cmd)
		send(replyFail(cmd, "unknown command"))
	}
}

// --- mail ---

func (w *IWEB) mailToPlayer(at map[string]string, send func([]byte)) {
	const cmd = "MailToPlayer"
	roleID, ok := attrInt(at, "playerid")
	if !ok || roleID <= 0 {
		send(replyFail(cmd, "invalid playerid"))
		return
	}
	num := func(k string) int64 { v, _ := attrInt(at, k); return v }
	itemID, itemNum := num("itemid"), num("itemnum")
	m := uproto.Mail{
		Header: uproto.MailHeader{
			SenderType: 2,
			Title:      uproto.EncodeUTF16LE(at["title"]),
			SenderName: uproto.EncodeUTF16LE(iwebMailSender),
		},
		Context: uproto.EncodeUTF16LE(at["context"]),
	}
	if itemID > 0 && itemNum > 0 {
		if itemNum > 1<<30 {
			send(replyFail(cmd, "invalid itemnum"))
			return
		}
		it, found := w.items.MailItem(int32(itemID), int32(itemNum))
		if !found {
			send(replyFail(cmd, "invalid item"))
			return
		}
		m.AttachObjs = []uproto.RoleItem{it}
	}
	if v := num("money"); v > 0 {
		m.AttachMoney = v
	}
	if v := num("bindcash"); v > 0 {
		m.AttachBindCash = v
	}
	if v := num("cash"); v > 0 {
		m.AttachCash = v
	}
	if v := num("exp"); v > 0 {
		m.AttachExp = v
	}
	if num("reputation") > 0 || num("attachvipexp") > 0 {
		log.Printf("samnet[iweb] MailToPlayer role=%d: reputation/attachvipexp are not supported, ignored", roleID)
	}
	// First answer: accepted (as the original after it sent DBSendMail).
	send(replyOK(cmd))
	mailID, err := handler.DeliverMail(w.a.store, roleID, m, iwebMailboxLimit)
	switch {
	case err == nil:
		w.live.NotifyNewMail(roleID, mailID)
		send(replyOK(cmd))
	case errors.Is(err, handler.ErrMailboxFull):
		send(replyFail(cmd, "mbox full"))
	case errors.Is(err, handler.ErrNoRole):
		send(replyFail(cmd, "invalid char"))
	default:
		log.Printf("samnet[iweb] MailToPlayer role=%d: %v", roleID, err)
		send(replyFail(cmd, "timeout"))
	}
}

// --- characters ---

type roleRecord struct {
	base   uproto.RoleBase
	detail uproto.RoleDetail
	bag    uproto.RoleBag
	acc    uproto.Account
}

func (w *IWEB) loadRole(roleID int64) (*roleRecord, bool) {
	var r roleRecord
	found := false
	_ = w.a.store.ReadTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(roleID)
		raw, ok, err := tx.Get("base", key)
		if err != nil || !ok || decodeMsg(raw, &r.base) != nil {
			return nil
		}
		found = true
		if raw, ok, _ := tx.Get("detail", key); ok {
			_ = decodeMsg(raw, &r.detail)
		}
		if raw, ok, _ := tx.Get("bag", key); ok {
			_ = decodeMsg(raw, &r.bag)
		}
		if len(r.base.Accountid) > 0 {
			if raw, ok, _ := tx.Get("account", uproto.KeyOctets(r.base.Accountid)); ok {
				_ = decodeMsg(raw, &r.acc)
			}
		}
		return nil
	})
	return &r, found
}

func (w *IWEB) roleIDByName(name string) (int64, bool) {
	var id int64
	_ = w.a.store.ReadTx(func(tx *store.Tx) error {
		if raw, ok, _ := tx.Get("rolename", uproto.KeyOctets(uproto.EncodeUTF16LE(name))); ok && len(raw) == 8 {
			id = int64(binary.BigEndian.Uint64(raw))
		}
		return nil
	})
	return id, id > 0
}

func accountCash(a *uproto.Account) int32 {
	return a.CashAdd - a.CashBuy + a.CashSell - a.CashMisc - a.CashUsed
}

func yesNo(w *IWEB, b bool) string {
	if b {
		return w.hints["YesOrNo/Yes"]
	}
	return w.hints["YesOrNo/No"]
}

func (w *IWEB) profName(p uint8) string {
	names := []string{"Warrior", "Demon", "Mage", "Dancer", "Archer"}
	if int(p) < len(names) {
		if v := w.hints["Prof/"+names[p]]; v != "" {
			return v
		}
	}
	return itoa(p)
}

func (w *IWEB) getChar(at map[string]string) []byte {
	const cmd = "GetChar"
	roleID, ok := attrInt(at, "charid")
	if !ok || roleID <= 0 {
		return replyFail(cmd, "invalid char")
	}
	r, found := w.loadRole(roleID)
	if !found {
		return replyFail(cmd, "invalid char")
	}
	isDel := r.base.Status == uproto.BaseStatusDeleting || r.base.DeleteTime > 0
	return replyOK(cmd,
		kv{"accountid", string(r.base.Accountid)},
		kv{"charid", itoa(r.base.Id)},
		kv{"name", uproto.DecodeUTF16LE(r.base.Name)},
		kv{"lineid", itoa(w.live.RoleLine(roleID))},
		kv{"level", itoa(r.detail.Level)},
		kv{"profession", w.profName(uint8(r.detail.Prof))},
		kv{"isdel", yesNo(w, isDel)},
		kv{"registertime", fmtTime(r.base.CreateTime)},
		kv{"lastlogintime", fmtTime(r.base.LastLoginTime)},
		kv{"deltime", fmtTime(r.base.DeleteTime)},
		kv{"cash", itoa(accountCash(&r.acc))},
		kv{"bindcash", itoa(r.bag.BindCash)},
		kv{"money", itoa(r.bag.Money)},
	)
}

func (w *IWEB) accountRoles(accountID string) []int64 {
	var ids []int64
	seen := map[int64]bool{}
	_ = w.a.store.ReadTx(func(tx *store.Tx) error {
		if raw, ok, _ := tx.Get("account", uproto.KeyOctets([]byte(accountID))); ok {
			var acc uproto.Account
			if decodeMsg(raw, &acc) == nil {
				for _, id := range acc.Rolelist {
					if id > 0 && !seen[id] {
						seen[id] = true
						ids = append(ids, id)
					}
				}
			}
		}
		rows, err := tx.DBTx().Query(`SELECT role_id FROM idx_roles WHERE account_id=? AND role_id >= 65536`, accountID)
		if err != nil {
			return nil
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		return nil
	})
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func (w *IWEB) getAccCharList(at map[string]string) []byte {
	const cmd = "GetAccCharList"
	aid := strings.TrimSpace(at["account_id"])
	if aid == "" {
		return replyFail(cmd, "invalid account")
	}
	var lines []string
	for _, id := range w.accountRoles(aid) {
		r, ok := w.loadRole(id)
		if !ok || string(r.base.Accountid) != aid {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s%d %s%s %s%d",
			w.hints["Role/RoleID"], id,
			w.hints["Role/RoleName"], uproto.DecodeUTF16LE(r.base.Name),
			w.hints["Role/RoleLevel"], r.detail.Level))
	}
	return replyOK(cmd, kv{"desc", strings.Join(lines, "\n")})
}

func (w *IWEB) getAccID(at map[string]string) []byte {
	const cmd = "GetAccID"
	roleID, _ := attrInt(at, "charid")
	if roleID <= 0 {
		if name := strings.TrimSpace(at["charname"]); name != "" {
			roleID, _ = w.roleIDByName(name)
		}
	}
	if roleID <= 0 {
		return replyFail(cmd, "invalid char")
	}
	r, ok := w.loadRole(roleID)
	if !ok {
		return replyFail(cmd, "invalid char")
	}
	return []byte(`<cmd_command cmd_data="GetAccID" return="true" accid="` + xmlEsc(string(r.base.Accountid)) +
		`" charid="` + itoa(r.base.Id) + `" charname="` + xmlEsc(uproto.DecodeUTF16LE(r.base.Name)) + `" />`)
}

func (w *IWEB) queryRoleInfo(at map[string]string) []byte {
	const cmd = "QueryRoleInfo"
	roleID, _ := attrInt(at, "roleid")
	r, ok := w.loadRole(roleID)
	if roleID <= 0 || !ok {
		return replyFail(cmd, "invalid char")
	}
	return []byte(`<cmd_command cmd_data="QueryRoleInfo" return="true" cash="` + itoa(accountCash(&r.acc)) +
		`" bind_cash="` + itoa(r.bag.BindCash) + `" money="` + itoa(r.bag.Money) + `" item_info="" />`)
}

func (w *IWEB) lineInfo(at map[string]string) []byte {
	const cmd = "LineInfo"
	line, _ := attrInt(at, "line")
	for _, l := range w.live.AdminLines() {
		if int64(l.LineID) == line {
			return replyOK(cmd,
				kv{"line", itoa(l.LineID)},
				kv{"max_player_num", itoa(l.Limit)},
				kv{"rolecount", itoa(l.Players)},
				kv{"forbid", yesNo(w, false)}, // net_v2 has no ForbidLine yet: lines are always open
			)
		}
	}
	return replyFail(cmd, "invalid line")
}

// --- announcements ---

func (w *IWEB) bull(at map[string]string) []byte {
	text := strings.TrimSpace(at["text"])
	if _, err := w.live.AdminAnnounce(text, ctrl.ChatChannelSystem, 0); err != nil {
		return replyFail("Bull", err.Error())
	}
	return replyOK("Bull")
}

func (w *IWEB) addLoopBull(at map[string]string) []byte {
	const cmd = "LoopBull"
	text := strings.TrimSpace(at["text"])
	start, _ := attrInt(at, "starttime")
	end, _ := attrInt(at, "endtime")
	interval, _ := attrInt(at, "interval")
	if text == "" || end <= start || interval <= 0 {
		return replyFail(cmd, "invalid param")
	}
	w.loopMu.Lock()
	w.loops = append(w.loops, &loopBull{text: text, start: start, end: end, interval: interval, next: start})
	w.loopMu.Unlock()
	return replyOK(cmd)
}

func (w *IWEB) loopBullTicker() {
	defer w.wg.Done()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-w.stop:
			return
		case now := <-t.C:
			w.runLoopBulls(now.Unix())
		}
	}
}

func (w *IWEB) runLoopBulls(now int64) {
	var due []string
	w.loopMu.Lock()
	kept := w.loops[:0]
	for _, l := range w.loops {
		if now > l.end {
			continue
		}
		if now >= l.next {
			due = append(due, l.text)
			for l.next <= now {
				l.next += l.interval
			}
		}
		kept = append(kept, l)
	}
	w.loops = kept
	w.loopMu.Unlock()
	for _, text := range due {
		if _, err := w.live.AdminAnnounce(text, ctrl.ChatChannelSystem, 0); err != nil {
			log.Printf("samnet[iweb] LoopBull: %v", err)
		}
	}
}

// --- role bans ---

func forbidTypeOf(cmd string) uint8 {
	switch cmd {
	case "AddForbidTalk", "DelForbidTalk", "GetRoleForbidChat":
		return ctrl.ForbidTalk
	case "AddForbidAccountTrade", "DelForbidAccountTrade":
		return ctrl.ForbidTrade
	}
	return ctrl.ForbidLogin
}

func (w *IWEB) addRoleForbid(cmd string, at map[string]string) []byte {
	roleID, _ := attrInt(at, "roleid")
	secs, _ := attrInt(at, "forbidtime")
	if roleID <= 0 {
		return replyFail(cmd, "invalid roleid")
	}
	if secs <= 0 {
		return replyFail(cmd, "invalid forbidtime")
	}
	if _, err := w.a.setRoleForbid(roleID, true, forbidReq{Type: forbidTypeOf(cmd), Seconds: secs, Reason: at["desc"]}); err != nil {
		return replyFail(cmd, err.Error())
	}
	w.a.iwebJournal(cmd, fmt.Sprintf("роль %d", roleID), fmt.Sprintf("%d с, %s", secs, at["desc"]))
	return replyOK(cmd)
}

func (w *IWEB) delRoleForbid(cmd string, at map[string]string) []byte {
	roleID, _ := attrInt(at, "roleid")
	if roleID <= 0 {
		return replyFail(cmd, "invalid roleid")
	}
	if _, err := w.a.setRoleForbid(roleID, false, forbidReq{Type: forbidTypeOf(cmd)}); err != nil {
		return replyFail(cmd, err.Error())
	}
	w.a.iwebJournal(cmd, fmt.Sprintf("роль %d", roleID), "")
	return replyOK(cmd)
}

func (w *IWEB) getRoleForbid(cmd string, at map[string]string) []byte {
	roleID, _ := attrInt(at, "roleid")
	r, ok := w.loadRole(roleID)
	if roleID <= 0 || !ok {
		return replyFail(cmd, "未找到相关记录")
	}
	now := time.Now().Unix()
	for _, f := range r.base.Forbid {
		if f.Type != forbidTypeOf(cmd) {
			continue
		}
		left := ctrl.ForbidLeft(f, now)
		if left <= 0 {
			continue
		}
		return []byte(`<cmd_command cmd_data="` + cmd + `" return="true" begintime="` + fmtTime(f.CreateTime) +
			`" lasttime="` + itoa((left+59)/60) + `" desc="` + xmlEsc(uproto.DecodeUTF16LE(f.Reason)) + `" />`)
	}
	return replyFail(cmd, "未找到相关记录")
}

// --- account bans ---

// setAccountForbid adds or removes one ban type of an account. It is kept in
// Account.Forbid (and the accountforbid index) and in ctrl, which refuses the
// account's roles at login while a login ban (100) is active.
func (a *Admin) setAccountForbid(accountID string, ban bool, typ uint8, secs int64, reason string) ([]uproto.RoleForbid, error) {
	if secs > permanentSeconds {
		secs = permanentSeconds
	}
	now := time.Now().Unix()
	key := uproto.KeyOctets([]byte(accountID))
	var list []uproto.RoleForbid
	err := a.store.WriteTx(func(tx *store.Tx) error {
		var acc uproto.Account
		raw, haveAcc, err := tx.Get("account", key)
		if err != nil {
			return err
		}
		if haveAcc {
			if err := decodeMsg(raw, &acc); err != nil {
				return err
			}
		} else if fr, ok, _ := tx.Get("accountforbid", key); ok {
			var f uproto.RoleForbid
			if decodeMsg(fr, &f) == nil {
				acc.Forbid = []uproto.RoleForbid{f}
			}
		}
		kept := make([]uproto.RoleForbid, 0, len(acc.Forbid)+1)
		for _, f := range acc.Forbid {
			if ctrl.ForbidLeft(f, now) == 0 || f.Type == typ {
				continue
			}
			kept = append(kept, f)
		}
		if ban {
			kept = append(kept, uproto.RoleForbid{Type: typ, Time: int32(secs), CreateTime: int32(now), Reason: uproto.EncodeUTF16LE(reason)})
		}
		list = kept
		if len(kept) == 0 {
			_ = tx.Delete("accountforbid", key)
		} else {
			idx := kept[0]
			for _, f := range kept {
				if f.Type == ctrl.ForbidLogin {
					idx = f
				}
			}
			if err := tx.Put("accountforbid", key, encodeMsg(&idx)); err != nil {
				return err
			}
		}
		if haveAcc {
			acc.Forbid = kept
			return tx.Put("account", key, encodeMsg(&acc))
		}
		return nil
	})
	return list, err
}

func (w *IWEB) addAccountForbid(cmd string, at map[string]string) []byte {
	aid := strings.TrimSpace(at["account"])
	if aid == "" {
		return replyFail(cmd, "invalid account")
	}
	typ := forbidTypeOf(cmd)
	secs, _ := attrInt(at, "forbidtime")
	if typ == ctrl.ForbidTrade {
		secs = 100000000 // a trade ban has no end; this is what the original reports
	} else if secs <= 0 {
		return replyFail(cmd, "invalid forbidtime")
	}
	list, err := w.a.setAccountForbid(aid, true, typ, secs, at["desc"])
	if err != nil {
		return replyFail(cmd, err.Error())
	}
	w.live.AdminApplyAccountForbid(aid, list)
	w.a.iwebJournal(cmd, "акаунт "+aid, fmt.Sprintf("%d с, %s", secs, at["desc"]))
	return replyOK(cmd)
}

func (w *IWEB) delAccountForbid(cmd string, at map[string]string) []byte {
	aid := strings.TrimSpace(at["account"])
	if aid == "" {
		return replyFail(cmd, "invalid account")
	}
	list, err := w.a.setAccountForbid(aid, false, forbidTypeOf(cmd), 0, "")
	if err != nil {
		return replyFail(cmd, err.Error())
	}
	w.live.AdminApplyAccountForbid(aid, list)
	w.a.iwebJournal(cmd, "акаунт "+aid, "")
	return replyOK(cmd)
}

// loadAccountForbids hands the stored account bans to ctrl at start.
func (w *IWEB) loadAccountForbids() {
	now := time.Now().Unix()
	n := 0
	_ = w.a.store.ReadTx(func(tx *store.Tx) error {
		var keys [][]byte
		_ = tx.Walk("accountforbid", func(k, _ []byte) error {
			keys = append(keys, append([]byte(nil), k...))
			return nil
		})
		for _, k := range keys {
			list := w.accountForbidsTx(tx, k)
			active := list[:0]
			for _, f := range list {
				if ctrl.ForbidLeft(f, now) > 0 {
					active = append(active, f)
				}
			}
			if len(active) > 0 {
				w.live.SetAccountForbid(octetsKey(k), active)
				n++
			}
		}
		return nil
	})
	if n > 0 {
		log.Printf("samnet[iweb] %d accounts with active bans", n)
	}
}

func (w *IWEB) accountForbidsTx(tx *store.Tx, key []byte) []uproto.RoleForbid {
	if raw, ok, _ := tx.Get("account", key); ok {
		var acc uproto.Account
		if decodeMsg(raw, &acc) == nil && len(acc.Forbid) > 0 {
			return acc.Forbid
		}
	}
	if raw, ok, _ := tx.Get("accountforbid", key); ok {
		var f uproto.RoleForbid
		if decodeMsg(raw, &f) == nil {
			return []uproto.RoleForbid{f}
		}
	}
	return nil
}

// octetsKey turns a KeyOctets table key back into the account id.
func octetsKey(k []byte) string {
	r := gnet.NewReader(k)
	if v := r.Octets(); r.Err() == nil {
		return string(v)
	}
	return string(k)
}

// --- ban lists ---

// forbidRows renders rows the way the original does (its quoting is broken,
// the site parses it with regexes): id="Xcount="Ntype="" time="S" create_time="T" reason="" real_reason="" | ... ||
func forbidRows(idKey string, ids []string, lists [][]uproto.RoleForbid, now int64) string {
	var b strings.Builder
	for i, id := range ids {
		active := make([]uproto.RoleForbid, 0, len(lists[i]))
		for _, f := range lists[i] {
			if ctrl.ForbidLeft(f, now) > 0 {
				active = append(active, f)
			}
		}
		fmt.Fprintf(&b, `%s="%scount="%d`, idKey, id, len(active))
		for _, f := range active {
			fmt.Fprintf(&b, `type="%d" time="%d" create_time="%d" reason="%s" real_reason="%s" | `,
				f.Type, f.Time, f.CreateTime, xmlEsc(uproto.DecodeUTF16LE(f.Reason)), xmlEsc(uproto.DecodeUTF16LE(f.RealReason)))
		}
		b.WriteString("|| ")
	}
	return b.String()
}

func pageOf(at map[string]string, total int) (int, int, int) {
	page, _ := attrInt(at, "page")
	if page < 0 {
		page = 0
	}
	from := int(page) * iwebPageSize
	if from > total {
		from = total
	}
	to := from + iwebPageSize
	if to > total {
		to = total
	}
	return int(page), from, to
}

func (w *IWEB) queryForbidRoles(at map[string]string) []byte {
	now := time.Now().Unix()
	var ids []string
	var lists [][]uproto.RoleForbid
	_ = w.a.store.ReadTx(func(tx *store.Tx) error {
		var keys [][]byte
		_ = tx.Walk("roleforbid", func(k, _ []byte) error {
			keys = append(keys, append([]byte(nil), k...))
			return nil
		})
		for _, k := range keys {
			raw, ok, _ := tx.Get("base", k)
			if !ok {
				continue
			}
			var rb uproto.RoleBase
			if decodeMsg(raw, &rb) != nil {
				continue
			}
			if len(forbidView(rb.Forbid)) == 0 {
				continue
			}
			ids = append(ids, itoa(rb.Id))
			lists = append(lists, rb.Forbid)
		}
		return nil
	})
	page, from, to := pageOf(at, len(ids))
	return []byte(`<cmd_command cmd_data="QueryForbidRoles" return="true" page="` + itoa(page) + `" total="` + itoa(len(ids)) +
		`" desc="` + forbidRows("roleid", ids[from:to], lists[from:to], now) + `" />`)
}

func (w *IWEB) queryForbidAccounts(at map[string]string) []byte {
	now := time.Now().Unix()
	var ids []string
	var lists [][]uproto.RoleForbid
	_ = w.a.store.ReadTx(func(tx *store.Tx) error {
		var keys [][]byte
		_ = tx.Walk("accountforbid", func(k, _ []byte) error {
			keys = append(keys, append([]byte(nil), k...))
			return nil
		})
		for _, k := range keys {
			list := w.accountForbidsTx(tx, k)
			if len(forbidView(list)) == 0 {
				continue
			}
			ids = append(ids, octetsKey(k))
			lists = append(lists, list)
		}
		return nil
	})
	page, from, to := pageOf(at, len(ids))
	return []byte(`<cmd_command cmd_data="QueryForbidAccounts" return="true" page="` + itoa(page) + `" total="` + itoa(len(ids)) +
		`" desc="` + forbidRows("accountid", ids[from:to], lists[from:to], now) + `" />`)
}

// --- journal ---

func (a *Admin) iwebJournal(action, target, detail string) {
	if a.store == nil {
		return
	}
	if err := a.store.AddJournal(store.JournalRow{Actor: "iweb (сайт)", Action: "IWEB " + action, Target: target, Details: detail, OK: true}); err != nil {
		log.Printf("samnet[iweb] journal: %v", err)
	}
}

// --- hint texts (Iweb_Config hint_text_file) ---

func defaultHints() map[string]string {
	return map[string]string{
		"Gender/Male": "男", "Gender/Female": "女",
		"YesOrNo/Yes": "是", "YesOrNo/No": "否",
		"Role/RoleID": "角色ID:", "Role/RoleName": "角色名称:", "Role/RoleLevel": "角色等级:",
		"Prof/Warrior": "战士", "Prof/Demon": "狩魔", "Prof/Mage": "法师", "Prof/Dancer": "舞娘", "Prof/Archer": "游侠",
	}
}

// loadHints reads hint_text.xml of the original ctrl:
// <iweb><Section><Name><Simplified_Chinese><Hint text="..."/></Simplified_Chinese>...</Name></Section></iweb>.
// Only Simplified_Chinese (or a Hint right under Name) is used, as in the original.
func loadHints(path string, dst map[string]string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = false
	var stack []string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "Hint" {
				// stack: iweb, Section, Name[, Language]
				var key string
				switch {
				case len(stack) == 3:
					key = stack[1] + "/" + stack[2]
				case len(stack) == 4 && stack[3] == "Simplified_Chinese":
					key = stack[1] + "/" + stack[2]
				}
				if key != "" {
					for _, a := range t.Attr {
						if a.Name.Local == "text" && a.Value != "" {
							dst[key] = a.Value
						}
					}
				}
			}
			stack = append(stack, t.Name.Local)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
}
