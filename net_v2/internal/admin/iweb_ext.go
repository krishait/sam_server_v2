package admin

// The rest of the original IWEB commands (2026-12-08). Ported from the
// original ctrl (IWEBReq*::common_unmarshal / Process / Reply) and gamedb
// (DBIWEBRequest::Handle_IWEBReqQueryDeductRoleItem):
//
//   ForbidNpc (npcid), ForbidTask (taskid)       GMSetUrgencyGameData to GS
//   FuncSwitch (func, switch), GetFuncSwitch     ctrl func mask
//   NewActivityAlgorithm (algorithm)             GMSetActivityAlgorithm
//   SetFightValueActThreshold (fight_value)      GMSetFightValueActThreshold
//   SwitchWorldCtrl (line_id, world_tid, ctrl_id, active)
//   ForbidC2SProto / EnableC2SProto (proto)      gates drop a client protocol
//   ForbidC2SCmd / EnableC2SCmd (cmd)            gates drop a gs command id
//   QueryMailWholeServer, StopMailWholeServer    whole-server mail
//   SetForbidInfo (forbid_trade_cash_sell)       DBSetForbidInfo
//   QueryChargeAndVipLevel (account_id)          cash_add + VIP level
//   DeductRoleAward (roleid, cash, bind_cash, money, item_info)
//   AddTimeMail (MailToPlayer + time), DelTimeMail (index), QueryTimeMail
//   ConfirmServerInfo (cluster_id, game_id)
//   ModifyAuctionLimit, SetPlayerLimit: values kept
//   ForbidAccountTradeSwitch (auto_forbid, auto_permit): automatic same-IP
//     trade ban switches, see ctrl/forbid_trade_auto.go
//   ShutDownServer (left_time, forbid_login, interval): countdown, see
//     ctrl/iweb_ext2.go (samnet itself does not exit)
//   SetMailAttachLimit: the original does nothing and sends NO reply.
//
// QueryRoleInfo (iweb.go) now works like the original too: refused for a
// role in game ("player online!"), item_info="tid,num;..." is answered with
// the counts the role has in the bag of each item.

import (
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"samnet/internal/store"
	"samnet/internal/uproto"
)

const (
	metaIWEBTimeMails  = "iweb.time_mails"
	iwebNotFound       = "未找到相关记录" // IWebCallBack::OnCallback, any DB error
	iwebPlayerOnline   = "player online!"
	deductRetNotEnough = 55 // gamedb retcode 0x37
)

// iwebCtrlExt is implemented by ctrl.Server (ctrl/iweb_ext2.go).
type iwebCtrlExt interface {
	IWEBForbidNpcTask(typ uint32, id int64)
	IWEBSetFuncSwitch(bit int, on bool) error
	IWEBFuncMask() int64
	IWEBSetActivityAlgorithm(isNew bool)
	IWEBSetFightValueThreshold(v int32)
	IWEBSwitchWorldCtrl(line, worldTid, ctrlID int32, active bool) bool
	IWEBSetAuctionLimit(accPrice, onePrice, limitNum, limitTime int32)
	IWEBSetTradeSwitch(autoForbid, autoPermit bool)
	IWEBSetPlayerLimit(maxPlayer, vipMax, relogin int64)
	IWEBStartShutdown(left, forbidLogin, interval int32, hint string)
	IWEBVipLevel(value int32) (int32, bool)
}

// c2sForbidder is gate.Manager (gate/forbid_c2s.go).
type c2sForbidder interface {
	SetForbidC2SProto(id uint32, forbid bool)
	SetForbidC2SCmd(id int32, forbid bool)
}

// iwebAdminExt keeps the time mails (IWEBManager's vector of
// IWEBReqAddTimeMail). The original keeps them in memory only; here they are
// also saved in the DB meta table so a restart does not lose them.
type iwebAdminExt struct {
	mu    sync.Mutex
	once  sync.Once
	mails []iwebTimeMail
}

type iwebTimeMail struct {
	Time  int64             `json:"time"`
	Attrs map[string]string `json:"attrs"`
}

func (w *IWEB) ctrlExt() (iwebCtrlExt, bool) {
	c, ok := w.live.(iwebCtrlExt)
	return c, ok
}

// startExt loads saved time mails and starts their timer (StartIWEB).
func (w *IWEB) startExt() {
	w.ext.once.Do(func() {
		if v, err := w.a.readMeta(metaIWEBTimeMails); err == nil && v != "" {
			var l []iwebTimeMail
			if json.Unmarshal([]byte(v), &l) == nil {
				w.ext.mails = l
				log.Printf("samnet[iweb] %d time mails loaded", len(l))
			}
		}
		w.wg.Add(1)
		go w.timeMailTicker()
	})
}

func (w *IWEB) timeMailTicker() {
	defer w.wg.Done()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-w.stop:
			return
		case now := <-t.C:
			w.runTimeMails(now.Unix())
		}
	}
}

// runTimeMails is the time-mail part of IWEBManager::Update: every mail
// whose time has come is sent (IWEBReqAddTimeMail::SendMail = MailToPlayer).
func (w *IWEB) runTimeMails(now int64) {
	w.ext.mu.Lock()
	var due []iwebTimeMail
	keep := w.ext.mails[:0]
	for _, m := range w.ext.mails {
		if m.Time <= now {
			due = append(due, m)
		} else {
			keep = append(keep, m)
		}
	}
	w.ext.mails = keep
	if len(due) > 0 {
		w.saveTimeMailsLocked()
	}
	w.ext.mu.Unlock()
	for _, m := range due {
		log.Printf("samnet[iweb] time mail %q to %s", m.Attrs["title"], m.Attrs["playerid"])
		w.mailToPlayer(m.Attrs, func(b []byte) {
			if strings.Contains(string(b), `return="false"`) {
				log.Printf("samnet[iweb] time mail: %s", b)
			}
		})
	}
}

func (w *IWEB) saveTimeMailsLocked() {
	b, _ := json.Marshal(w.ext.mails)
	if err := w.a.store.WriteTx(func(tx *store.Tx) error { return tx.SetMeta(metaIWEBTimeMails, string(b)) }); err != nil {
		log.Printf("samnet[iweb] save time mails: %v", err)
	}
}

// dispatchExt handles the commands of this file; false = unknown command.
func (w *IWEB) dispatchExt(cmd string, at map[string]string, send func([]byte)) bool {
	num := func(k string) int64 { v, _ := attrInt(at, k); return v }
	c, hasCtrl := w.ctrlExt()
	needCtrl := func() bool {
		if !hasCtrl {
			send(replyFail(cmd, "ctrl is not running"))
		}
		return hasCtrl
	}
	switch cmd {
	case "ForbidNpc", "ForbidTask":
		if !needCtrl() {
			return true
		}
		if cmd == "ForbidNpc" {
			c.IWEBForbidNpcTask(1, int64(int32(num("npcid"))))
		} else {
			c.IWEBForbidNpcTask(2, int64(int32(num("taskid"))))
		}
		send(replyOK(cmd))
	case "FuncSwitch":
		if !needCtrl() {
			return true
		}
		if err := c.IWEBSetFuncSwitch(int(num("func")), num("switch") != 0); err != nil {
			send(replyFail(cmd, err.Error()))
			return true
		}
		send(replyOK(cmd))
	case "GetFuncSwitch":
		if !needCtrl() {
			return true
		}
		send(replyOK(cmd, kv{"func_forbid_mask", strconv.FormatInt(c.IWEBFuncMask(), 10)}))
	case "NewActivityAlgorithm":
		if !needCtrl() {
			return true
		}
		c.IWEBSetActivityAlgorithm(int32(num("algorithm")) > 0)
		send(replyOK(cmd))
	case "SetFightValueActThreshold":
		if !needCtrl() {
			return true
		}
		c.IWEBSetFightValueThreshold(int32(num("fight_value")))
		send(replyOK(cmd))
	case "SwitchWorldCtrl":
		if !needCtrl() {
			return true
		}
		c.IWEBSwitchWorldCtrl(int32(num("line_id")), int32(num("world_tid")), int32(num("ctrl_id")), num("active") != 0)
		send(replyOK(cmd))
	case "ForbidC2SProto", "EnableC2SProto", "ForbidC2SCmd", "EnableC2SCmd":
		send(w.c2sSwitch(cmd, at))
	case "QueryMailWholeServer":
		state := "0"
		if ext, ok := w.live.(iwebMailExt); ok && ext.IWEBWholeServerMailRunning() {
			state = "1"
		}
		send(replyOK(cmd, kv{"state", state}))
	case "StopMailWholeServer":
		if o, ok := w.live.(interface{ AdminStopMailWholeServer() bool }); ok {
			o.AdminStopMailWholeServer()
		}
		send(replyOK(cmd))
	case "SetForbidInfo":
		o, ok := w.live.(interface{ AdminSetForbidInfo(cashSell uint32) error })
		if !ok {
			send(replyFail(cmd, "ctrl is not running"))
			return true
		}
		if err := o.AdminSetForbidInfo(uint32(num("forbid_trade_cash_sell"))); err != nil {
			send(replyFail(cmd, iwebNotFound))
			return true
		}
		send(replyOK(cmd))
	case "QueryChargeAndVipLevel":
		send(w.queryChargeAndVip(at))
	case "DeductRoleAward":
		send(w.queryDeductRole(cmd, at, true))
	case "AddTimeMail":
		send(w.addTimeMail(at))
	case "DelTimeMail":
		idx := num("index")
		w.ext.mu.Lock()
		if idx >= 0 && idx < int64(len(w.ext.mails)) {
			w.ext.mails = append(w.ext.mails[:idx], w.ext.mails[idx+1:]...)
			w.saveTimeMailsLocked()
		}
		w.ext.mu.Unlock()
		send(replyOK(cmd))
	case "QueryTimeMail":
		send(w.queryTimeMail())
	case "ConfirmServerInfo":
		if int32(num("cluster_id")) != w.clusterID || int32(num("game_id")) != w.gameID {
			send(replyFail(cmd, "server info error"))
			return true
		}
		send(replyOK(cmd))
	case "ModifyAuctionLimit":
		if !needCtrl() {
			return true
		}
		c.IWEBSetAuctionLimit(int32(num("accpricelimit")), int32(num("onepricelimit")), int32(num("limit_num")), int32(num("limit_time")))
		send(replyOK(cmd))
	case "ForbidAccountTradeSwitch":
		if !needCtrl() {
			return true
		}
		c.IWEBSetTradeSwitch(num("auto_forbid") > 0, num("auto_permit") > 0) // atoi > 0 as the original
		send(replyOK(cmd))
	case "SetPlayerLimit":
		if !needCtrl() {
			return true
		}
		c.IWEBSetPlayerLimit(num("max_player_num"), num("vip_player_max"), num("relogin_player_max"))
		send(replyOK(cmd))
	case "ShutDownServer":
		if !needCtrl() {
			return true
		}
		c.IWEBStartShutdown(int32(num("left_time")), int32(num("forbid_login")), int32(num("interval")), w.hints["ShutDownServerHint"])
		send(replyOK(cmd))
	case "SetMailAttachLimit":
		// IWEBReqSetMailAttachLimit::Process is empty: no reply.
	default:
		return false
	}
	return true
}

// c2sSwitch: the original ctrl sends DebugCommand 2000 "forbid_c2s_proto%d"
// etc. to every gate and answers OK.
func (w *IWEB) c2sSwitch(cmd string, at map[string]string) []byte {
	g, ok := w.a.gate.(c2sForbidder)
	if !ok || w.a.gate == nil {
		return replyFail(cmd, "gate is not running in this process")
	}
	forbid := strings.HasPrefix(cmd, "Forbid")
	if strings.HasSuffix(cmd, "Proto") {
		id, _ := attrInt(at, "proto")
		g.SetForbidC2SProto(uint32(id), forbid)
		log.Printf("samnet[iweb] gates: client protocol %d forbidden=%v", id, forbid)
	} else {
		id, _ := attrInt(at, "cmd")
		g.SetForbidC2SCmd(int32(id), forbid)
		log.Printf("samnet[iweb] gates: gs command %d forbidden=%v", id, forbid)
	}
	return replyOK(cmd)
}

// queryChargeAndVip: DBQueryCharge (account cash_add) + GetVipLevel(cash_add).
func (w *IWEB) queryChargeAndVip(at map[string]string) []byte {
	const cmd = "QueryChargeAndVipLevel"
	acc := strings.TrimSpace(at["account_id"])
	var cashAdd int32
	_ = w.a.store.ReadTx(func(tx *store.Tx) error {
		if raw, ok, _ := tx.Get("account", uproto.KeyOctets([]byte(acc))); ok {
			var a uproto.Account
			if decodeMsg(raw, &a) == nil {
				cashAdd = a.CashAdd
			}
		}
		return nil
	})
	var vip int32
	if c, ok := w.ctrlExt(); ok {
		vip, _ = c.IWEBVipLevel(cashAdd)
	}
	return replyOK(cmd, kv{"charge_amount", itoa(cashAdd)}, kv{"vip_level", itoa(vip)})
}

// --- QueryRoleInfo / DeductRoleAward ---

type iwebItemReq struct {
	id, num  int32
	location int32
}

// parseItemInfo reads item_info "tid,num;tid,num" (IWEBReqQueryRoleInfo::
// common_unmarshal); the bag comes from the item table (GetLocation, 3 when
// the item is unknown: such items are skipped by gamedb).
func (w *IWEB) parseItemInfo(s string) []iwebItemReq {
	var out []iwebItemReq
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		f := strings.SplitN(part, ",", 2)
		id, _ := strconv.Atoi(strings.TrimSpace(f[0]))
		n := 0
		if len(f) == 2 {
			n, _ = strconv.Atoi(strings.TrimSpace(f[1]))
		}
		loc := int32(3)
		if info, ok := w.items[int32(id)]; ok {
			loc = info.Location
		}
		out = append(out, iwebItemReq{id: int32(id), num: int32(n), location: loc})
	}
	return out
}

func bagList(bag *uproto.RoleBag, loc int32) *[]uproto.RoleItem {
	switch loc {
	case 0:
		return &bag.NormalBackpack
	case 1:
		return &bag.EquipBackpack
	case 2:
		return &bag.ServantBackpack
	}
	return nil
}

func (w *IWEB) roleInGame(roleID int64) bool {
	if rt, ok := w.a.roleTools(); ok {
		st := rt.AdminRoleState(roleID)
		return st.Online || st.Pending
	}
	return w.live.RoleLine(roleID) != 0
}

// queryDeductRole is IWEBReqQueryRoleInfo (deduct false, op_type 0) and
// IWEBReqDeductRoleAward (deduct true, op_type 1) with gamedb's
// Handle_IWEBReqQueryDeductRoleItem.
func (w *IWEB) queryDeductRole(cmd string, at map[string]string, deduct bool) []byte {
	roleID, _ := attrInt(at, "roleid")
	if w.roleInGame(roleID) {
		return replyFail(cmd, iwebPlayerOnline)
	}
	cash := int32(attrInt32(at, "cash"))
	bindCash := int32(attrInt32(at, "bind_cash"))
	money := int64(attrInt32(at, "money")) // atoi in the original
	items := w.parseItemInfo(at["item_info"])
	if deduct {
		if _, err := w.a.autoBackup("iweb_deduct"); err != nil {
			log.Printf("samnet[iweb] DeductRoleAward: backup failed: %v", err)
			return replyFail(cmd, iwebNotFound)
		}
	}
	var ret int32
	var reply []byte
	err := w.a.store.WriteTx(func(tx *store.Tx) error {
		key := uproto.KeyI64(roleID)
		var base uproto.RoleBase
		raw, ok, err := tx.Get("base", key)
		if err != nil || !ok || decodeMsg(raw, &base) != nil {
			ret = -1
			return nil
		}
		var bag uproto.RoleBag
		if raw, ok, _ := tx.Get("bag", key); !ok || decodeMsg(raw, &bag) != nil {
			ret = -1
			return nil
		}
		var acc uproto.Account
		accKey := uproto.KeyOctets(base.Accountid)
		if raw, ok, _ := tx.Get("account", accKey); !ok || decodeMsg(raw, &acc) != nil {
			ret = -1
			return nil
		}
		have := accountCash(&acc)
		if !deduct {
			var b strings.Builder
			for _, it := range items {
				l := bagList(&bag, it.location)
				if l == nil {
					continue
				}
				var n int32
				for _, x := range *l {
					if x.Id == it.id {
						n += x.TotalCount
					}
				}
				fmt.Fprintf(&b, "%d,%d;", it.id, n)
			}
			reply = replyOK(cmd, kv{"cash", strconv.FormatUint(uint64(uint32(have)), 10)},
				kv{"bind_cash", itoa(bag.BindCash)}, kv{"money", itoa(bag.Money)}, kv{"item_info", b.String()})
			return nil
		}
		// op_type 1: check everything first, write only when all is there.
		if cash > have || acc.CashAdd+acc.CashSell < cash {
			log.Printf("samnet[iweb] DeductRoleAward: cash not enough. roleid=%d, cash=%d, cost=%d", roleID, have, cash)
			ret = deductRetNotEnough
			return nil
		}
		if bag.Money < money {
			log.Printf("samnet[iweb] DeductRoleAward: money not enough. roleid=%d, money=%d, cost=%d", roleID, bag.Money, money)
			ret = deductRetNotEnough
			return nil
		}
		if bag.BindCash < bindCash {
			log.Printf("samnet[iweb] DeductRoleAward: bind cash not enough. roleid=%d, bind cash=%d, cost=%d", roleID, bag.BindCash, bindCash)
			ret = deductRetNotEnough
			return nil
		}
		for _, it := range items {
			l := bagList(&bag, it.location)
			if l == nil {
				continue
			}
			need := it.num
			kept := (*l)[:0]
			for _, x := range *l {
				if need > 0 && x.Id == it.id {
					if x.TotalCount <= need {
						need -= x.TotalCount
						continue // stack used up
					}
					x.TotalCount -= need
					need = 0
				}
				kept = append(kept, x)
			}
			*l = kept
			if need != 0 {
				log.Printf("samnet[iweb] DeductRoleAward: item not enough. roleid=%d, itemid=%d, cost=%d", roleID, it.id, it.num)
				ret = deductRetNotEnough
				return nil
			}
		}
		if cash != 0 {
			acc.CashAdd -= cash
			if acc.CashAdd < 0 {
				acc.CashSell += acc.CashAdd
				acc.CashAdd = 0
			}
			if err := tx.Put("account", accKey, encodeMsg(&acc)); err != nil {
				return err
			}
		}
		bag.BindCash -= bindCash
		bag.Money -= money
		if err := tx.Put("bag", key, encodeMsg(&bag)); err != nil {
			return err
		}
		log.Printf("samnet[iweb] DeductRoleAward roleid=%d: cash -%d, bind_cash -%d, money -%d, items %s", roleID, cash, bindCash, money, at["item_info"])
		reply = replyOK(cmd)
		return nil
	})
	if err != nil || ret != 0 || reply == nil {
		if err != nil {
			log.Printf("samnet[iweb] %s roleid=%d: %v", cmd, roleID, err)
		}
		return replyFail(cmd, iwebNotFound)
	}
	return reply
}

// attrInt32 is atoi(): the leading number, 0 when there is none.
func attrInt32(at map[string]string, k string) int64 {
	s := strings.TrimSpace(at[k])
	end := 0
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || end == 0 && (s[end] == '-' || s[end] == '+')) {
		end++
	}
	v, _ := strconv.ParseInt(s[:end], 10, 32)
	return v
}

// --- time mails ---

func (w *IWEB) addTimeMail(at map[string]string) []byte {
	const cmd = "AddTimeMail"
	t, _ := attrInt(at, "time")
	if t < time.Now().Unix() {
		return replyFail(cmd, "time out")
	}
	attrs := make(map[string]string, len(at))
	for k, v := range at {
		attrs[k] = v
	}
	attrs["cmd_data"] = "MailToPlayer"
	w.ext.mu.Lock()
	w.ext.mails = append(w.ext.mails, iwebTimeMail{Time: t, Attrs: attrs})
	w.saveTimeMailsLocked()
	w.ext.mu.Unlock()
	return replyOK(cmd)
}

// queryTimeMail is IWEBReqQueryTimeMail::Reply: count="N" desc="...". The
// original writes the fields of each mail with no separators at all; here
// each mail is "index|time|title|mailtid|itemid|itemnum|bindcash|money|exp|
// cash|attachvipexp|players;" so the list can be read.
func (w *IWEB) queryTimeMail() []byte {
	w.ext.mu.Lock()
	defer w.ext.mu.Unlock()
	var b strings.Builder
	for i, m := range w.ext.mails {
		a := m.Attrs
		players := len(iwebPlayerIDs(a["playerid"]))
		vip := "0"
		if n, _ := attrInt(a, "attachvipexp"); n != 0 {
			vip = "1"
		}
		fmt.Fprintf(&b, "%d|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%d;", i, fmtTime(int32(m.Time)),
			strings.NewReplacer("|", " ", ";", " ").Replace(a["title"]),
			numOr0(a["mailtid"]), numOr0(a["itemid"]), numOr0(a["itemnum"]), numOr0(a["bindcash"]),
			numOr0(a["money"]), numOr0(a["exp"]), numOr0(a["cash"]), vip, players)
	}
	return replyOK("QueryTimeMail", kv{"count", itoa(len(w.ext.mails))}, kv{"desc", b.String()})
}

func numOr0(s string) string {
	if v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
		return strconv.FormatInt(v, 10)
	}
	return "0"
}
