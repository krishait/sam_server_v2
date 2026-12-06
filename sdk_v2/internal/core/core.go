// Package core is the order and delivery logic: accept an order, send it to the right ctrl as AddCash,
// and match the game's AddCash_Re.
//
// How the game numbers deliveries (read from gamedb's AddCash::Handle):
// gamedb keeps the last applied serial number (sn) per account and cluster. An AddCash is applied only when
// sn == last + 1; otherwise it answers retcode -19 ("sn exception") with want_sn = last + 1. So billing must
// send one order at a time per account, numbered last + 1.
//
// This service learns "last" from the game itself: the first order of an account it has not seen yet goes out
// as a probe with sn 0, which the game always refuses with want_sn; the order is then re-sent as want_sn.
// No counters have to be copied from the old billing database.
package core

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"samsdk/internal/config"
	"samsdk/internal/gnet"
	"samsdk/internal/goods"
	"samsdk/internal/logx"
	"samsdk/internal/store"
)

const (
	RetSNException int32 = -19 // gamedb: sn != last + 1
	ProbeSN        int32 = 0

	// BillingCharge rpc results, as the old billing answered.
	ChargeOK     int32 = 0
	ChargeFailed int32 = 556
)

// Session is one connected ctrl.
type Session interface {
	Send(ptype uint32, payload []byte) error
	Close()
	Peer() string
}

type clusterConn struct {
	sess  Session
	since time.Time
	allow []int32
	deny  []int32
}

type Billing struct {
	Cfg     *config.Config
	Store   *store.Store
	Goods   *goods.Catalog
	Started time.Time

	mu       sync.Mutex // serialises every queue change
	clusters map[int32]*clusterConn
	kick     chan struct{}
	stop     chan struct{}
}

func New(cfg *config.Config, st *store.Store, cat *goods.Catalog) *Billing {
	return &Billing{Cfg: cfg, Store: st, Goods: cat, Started: time.Now(), clusters: map[int32]*clusterConn{},
		kick: make(chan struct{}, 1), stop: make(chan struct{})}
}

func (b *Billing) retry() time.Duration { return time.Duration(b.Cfg.Delivery.RetrySeconds) * time.Second }

// Run drives deliveries until Stop.
func (b *Billing) Run() {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-b.stop:
			return
		case <-t.C:
		case <-b.kick:
		}
		b.pumpAll()
	}
}

func (b *Billing) Stop() { close(b.stop) }

func (b *Billing) Kick() {
	select {
	case b.kick <- struct{}{}:
	default:
	}
}

func (b *Billing) pumpAll() {
	b.mu.Lock()
	targets := make([]int32, 0, len(b.clusters))
	for c := range b.clusters {
		targets = append(targets, c)
	}
	b.mu.Unlock()
	stale := time.Now().Add(-b.retry()).Unix()
	for _, t := range targets {
		accounts, err := b.Store.AccountsWithWork(t, stale)
		if err != nil {
			logx.Error("queue scan cluster=%d: %v", t, err)
			continue
		}
		for _, a := range accounts {
			b.pump(t, a)
		}
	}
}

// pump sends the queue head of one account if it is due.
func (b *Billing) pump(target int32, account string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	cc := b.clusters[target]
	if cc == nil {
		return
	}
	head, ok, err := b.Store.QueueHead(target, account)
	if err != nil || !ok {
		if err != nil {
			logx.Error("queue head %s/%d: %v", account, target, err)
		}
		return
	}
	now := time.Now()
	var sn int32
	switch head.Status {
	case store.Sent:
		if now.Unix()-head.SentAt < int64(b.Cfg.Delivery.RetrySeconds) {
			return // still waiting for the answer
		}
		sn = head.SN // resend with the same number: the game applies it at most once
		logx.Warn("no answer for order=%s account=%s sn=%d after %ds, resending", head.OrderID, account, sn, now.Unix()-head.SentAt)
	case store.Pending:
		if head.NextTryAt > now.Unix() {
			return
		}
		acc, err := b.Store.Account(account, target)
		if err != nil {
			logx.Error("account %s/%d: %v", account, target, err)
			return
		}
		if acc.Synced {
			sn = acc.LastSN + 1
		} else {
			sn = ProbeSN
		}
	default:
		return
	}
	if err := b.Store.MarkSent(head.ID, sn); err != nil {
		logx.Error("mark sent %s: %v", head.OrderID, err)
		return
	}
	msg := gnet.AddCash{
		AccountID: []byte(head.Account), ClusterID: target, SN: sn, GoodsType: head.GoodsType, ActivityTID: head.ActivityTID,
		ActivityIdx: head.ActivityIdx, Cash: head.Cash, Cents: head.Cents, Force: 1, ChannelID: head.Channel,
		OrderID: []byte(head.OrderID), RoleID: head.RoleID, PaidTimestamp: head.CreatedAt, Level: 0,
	}
	if err := cc.sess.Send(gnet.TypeAddCash, msg.Encode()); err != nil {
		logx.Warn("send AddCash order=%s to cluster %d: %v", head.OrderID, target, err)
		return
	}
	probe := ""
	if sn == ProbeSN {
		probe = " (probe: asking the game for its sn)"
	}
	logx.Info("AddCash sent: order=%s account=%s role=%d cluster=%d sn=%d goods=%s cash=%d cents=%d tid=%d idx=%d%s",
		head.OrderID, head.Account, head.RoleID, target, sn, head.GoodsID, head.Cash, head.Cents, head.ActivityTID, head.ActivityIdx, probe)
}

// ---- ctrl sessions ----

// Attach registers a ctrl after AnnounceBillClusterid. A second ctrl for the same cluster is refused (old behaviour).
func (b *Billing) Attach(a gnet.AnnounceBillClusterid, s Session) error {
	b.mu.Lock()
	if old, ok := b.clusters[a.ClusterID]; ok && old.sess != s {
		b.mu.Unlock()
		return fmt.Errorf("cluster %d is already connected from %s", a.ClusterID, old.sess.Peer())
	}
	b.clusters[a.ClusterID] = &clusterConn{sess: s, since: time.Now(), allow: a.AllowChannels, deny: a.DenyChannels}
	b.mu.Unlock()
	// Whatever was in flight on the old connection is re-sent now (same sn, so never applied twice).
	if _, err := b.Store.DB.Exec(`UPDATE orders SET sent_at = 0 WHERE target = ? AND status = 'sent'`, a.ClusterID); err != nil {
		logx.Error("reset in-flight for cluster %d: %v", a.ClusterID, err)
	}
	if !b.Cfg.KnownCluster(a.ClusterID) {
		logx.Warn("cluster %d announced from %s is not listed in config clusters", a.ClusterID, s.Peer())
	}
	logx.Info("ctrl connected: cluster=%d (%s) from %s allow=%v deny=%v", a.ClusterID, b.Cfg.ClusterName(a.ClusterID), s.Peer(),
		a.AllowChannels, a.DenyChannels)
	if b.Cfg.SendFuncSwitch {
		if data, err := os.ReadFile(b.Cfg.Rel(b.Cfg.FuncSwitchXML)); err == nil {
			_ = s.Send(gnet.TypeSyncFunctionSwitch, gnet.SyncFunctionSwitch{Data: data}.Encode())
		} else {
			logx.Warn("funcswitch: %v", err)
		}
	}
	b.Kick()
	return nil
}

func (b *Billing) Detach(s Session) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, cc := range b.clusters {
		if cc.sess == s {
			delete(b.clusters, id)
			logx.Warn("ctrl disconnected: cluster=%d (%s) %s", id, b.Cfg.ClusterName(id), s.Peer())
		}
	}
}

type ClusterInfo struct {
	ID        int32   `json:"id"`
	Name      string  `json:"name"`
	Connected bool    `json:"connected"`
	Peer      string  `json:"peer,omitempty"`
	Since     int64   `json:"since,omitempty"`
	Allow     []int32 `json:"allow_channels,omitempty"`
	Deny      []int32 `json:"deny_channels,omitempty"`
}

func (b *Billing) Clusters() []ClusterInfo {
	b.mu.Lock()
	defer b.mu.Unlock()
	seen := map[int32]bool{}
	var out []ClusterInfo
	for id, name := range b.Cfg.Clusters {
		ci := ClusterInfo{ID: id, Name: name}
		if cc, ok := b.clusters[id]; ok {
			ci.Connected, ci.Peer, ci.Since, ci.Allow, ci.Deny = true, cc.sess.Peer(), cc.since.Unix(), cc.allow, cc.deny
		}
		seen[id] = true
		out = append(out, ci)
	}
	for id, cc := range b.clusters {
		if !seen[id] {
			out = append(out, ClusterInfo{ID: id, Name: b.Cfg.ClusterName(id), Connected: true, Peer: cc.sess.Peer(),
				Since: cc.since.Unix(), Allow: cc.allow, Deny: cc.deny})
		}
	}
	return out
}

// sessionCluster returns the cluster a session announced, or -1.
func (b *Billing) sessionCluster(s Session) int32 {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, cc := range b.clusters {
		if cc.sess == s {
			return id
		}
	}
	return -1
}

// OnAddCashRe handles the game's answer.
func (b *Billing) OnAddCashRe(s Session, re gnet.AddCashRe) {
	target := b.sessionCluster(s)
	if target < 0 {
		target = re.ClusterID
	}
	account := string(re.AccountID)
	logx.Info("AddCash_Re: cluster=%d account=%s retcode=%d sn=%d want_sn=%d last_order=%s cents=%d",
		target, account, re.RetCode, re.SN, re.WantSN, re.LastAckOrderID, re.Cents)

	b.mu.Lock()
	o, ok, err := b.Store.SentOrderFor(target, account)
	if err != nil || !ok {
		b.mu.Unlock()
		if err != nil {
			logx.Error("ack lookup: %v", err)
		} else {
			logx.Warn("AddCash_Re for account=%s cluster=%d sn=%d matches no order in flight (late duplicate answer?)", account, target, re.SN)
		}
		return
	}
	if re.SN != o.SN {
		b.mu.Unlock()
		logx.Warn("AddCash_Re sn=%d but order %s in flight has sn=%d: ignored", re.SN, o.OrderID, o.SN)
		return
	}
	acc, _ := b.Store.Account(account, target)
	switch {
	case re.RetCode == 0:
		last := o.SN
		if re.WantSN-1 > last {
			last = re.WantSN - 1
		}
		_ = b.Store.MarkDelivered(o.ID, 0, "")
		_ = b.Store.SetAccount(account, target, last, true)
		logx.Info("delivered: order=%s account=%s role=%d goods=%s sn=%d", o.OrderID, account, o.RoleID, o.GoodsID, o.SN)

	case re.RetCode == RetSNException && (o.SN == ProbeSN || !acc.Synced):
		// Probe answered: now we know the game's counter.
		_ = b.Store.SetAccount(account, target, re.WantSN-1, true)
		_ = b.Store.MarkPending(o.ID, re.RetCode, fmt.Sprintf("sn synced with the game: next sn %d", re.WantSN), 0)
		logx.Info("sn synced: account=%s cluster=%d game wants sn=%d, re-sending order=%s", account, target, re.WantSN, o.OrderID)

	case re.RetCode == RetSNException && re.WantSN > o.SN:
		// The game is already past this number: it applied this order earlier and the answer was lost.
		_ = b.Store.MarkDelivered(o.ID, re.RetCode, fmt.Sprintf("already applied in the game (want_sn=%d)", re.WantSN))
		_ = b.Store.SetAccount(account, target, re.WantSN-1, true)
		logx.Warn("order=%s sn=%d was already applied in the game (want_sn=%d): marked delivered", o.OrderID, o.SN, re.WantSN)

	case re.RetCode == RetSNException:
		// The game is behind billing (e.g. game DB restored from a backup). Re-sending would need a new number:
		// left to an admin, who can resync the account (the order is then delivered again).
		msg := fmt.Sprintf("game expects sn %d but billing sent %d: the game is behind (DB restore?). Use 'Resync account' to deliver it again, or cancel.", re.WantSN, o.SN)
		_ = b.Store.MarkAttention(o.ID, re.RetCode, msg)
		logx.Error("order=%s: %s", o.OrderID, msg)

	default:
		msg := fmt.Sprintf("game error %d", re.RetCode)
		if int(o.Attempts) >= b.Cfg.Delivery.MaxAttempts {
			_ = b.Store.MarkAttention(o.ID, re.RetCode, msg+fmt.Sprintf(" (after %d attempts)", o.Attempts))
			logx.Error("order=%s stopped after %d attempts: %s", o.OrderID, o.Attempts, msg)
		} else {
			backoff := int64(b.Cfg.Delivery.RetrySeconds) * int64(min(o.Attempts, 10))
			_ = b.Store.MarkPending(o.ID, re.RetCode, msg, time.Now().Unix()+backoff)
			logx.Warn("order=%s: %s, retry in %ds", o.OrderID, msg, backoff)
		}
	}
	b.mu.Unlock()
	b.pump(target, account)
}

// ---- accepting orders ----

// Notify result codes and messages, the same table as the old billing (g_errid2info); success is sent as 100.
const (
	CodeSuccess        = 100
	CodeRequestInvalid = 1
	CodeSignature      = 2
	CodeGoodsInvalid   = 3
	CodeMoneyInvalid   = 4
	CodeOrderInvalid   = 5 // also: this billno was already accepted
	CodeException      = 6
	CodeClusterError   = 7
	CodePayStatus      = 8
)

var CodeText = map[int]string{
	CodeSuccess: "SUCCESS", CodeRequestInvalid: "REQUEST INVALID", CodeSignature: "SIGNATURE FAILED",
	CodeGoodsInvalid: "GOODSID INVALID", CodeMoneyInvalid: "MONEY INVALID", CodeOrderInvalid: "ORDERID INVALID",
	CodeException: "EXCEPTION ARISED", CodeClusterError: "CLUSTERID ERROR", CodePayStatus: "PAYSTATUS ERROR",
}

type NewOrder struct {
	OrderID  string
	Account  string
	Cluster  int32
	Channel  int32
	GameID   int32
	RoleID   int64
	GoodsID  string
	Cents    int32 // 0 = the pack's price from Charge.xml
	Platform int32
	Source   string
	PeerIP   string
	Note     string
}

// Accept validates and stores an order. Returns a notify code (CodeSuccess on success).
func (b *Billing) Accept(n NewOrder) (int, store.Order, error) {
	if n.OrderID == "" || len(n.OrderID) > 128 {
		return CodeOrderInvalid, store.Order{}, errors.New("bad order id")
	}
	if n.Account == "" || len(n.Account) > 128 {
		return CodeRequestInvalid, store.Order{}, errors.New("bad account")
	}
	it, ok := b.Goods.Get(n.GoodsID)
	if !ok {
		return CodeGoodsInvalid, store.Order{}, fmt.Errorf("unknown goods id %q", n.GoodsID)
	}
	if !b.Cfg.AcceptUnknownClusters && !b.Cfg.KnownCluster(n.Cluster) {
		return CodeClusterError, store.Order{}, fmt.Errorf("unknown cluster %d", n.Cluster)
	}
	cents := n.Cents
	if cents == 0 {
		cents = it.Cents
	} else if cents != it.Cents {
		logx.Warn("order %s: paid %d cents but %s costs %d in Charge.xml (the pack is granted as listed)", n.OrderID, cents, it.ID, it.Cents)
	}
	if cents <= 0 {
		return CodeMoneyInvalid, store.Order{}, errors.New("money <= 0")
	}
	o := store.Order{
		OrderID: n.OrderID, Account: n.Account, Cluster: n.Cluster, Target: b.Cfg.Target(n.Cluster), Channel: n.Channel,
		GameID: n.GameID, RoleID: n.RoleID, GoodsID: it.ID, GoodsType: it.Type, ActivityTID: it.ActivityTID(),
		ActivityIdx: it.ActivityIdx(), Cash: it.Cash, Cents: cents, Platform: n.Platform, Source: n.Source, PeerIP: n.PeerIP,
		Note: n.Note,
	}
	saved, err := b.Store.InsertOrder(&o)
	if errors.Is(err, store.ErrDuplicate) {
		return CodeOrderInvalid, saved, err
	}
	if err != nil {
		return CodeException, store.Order{}, err
	}
	logx.Info("order accepted: id=%d order=%s source=%s ip=%s account=%s role=%d cluster=%d->%d goods=%s cash=%d cents=%d",
		saved.ID, saved.OrderID, saved.Source, saved.PeerIP, saved.Account, saved.RoleID, saved.Cluster, saved.Target,
		saved.GoodsID, saved.Cash, saved.Cents)
	b.Kick()
	return CodeSuccess, saved, nil
}

// OnBillingCharge answers ctrl's BillingCharge rpc (grant a pack by goods id).
func (b *Billing) OnBillingCharge(s Session, req gnet.BillingChargeReq) int32 {
	orderID := string(req.OrderID)
	if orderID == "" {
		orderID = "rpc-" + RandomID()
	}
	code, _, err := b.Accept(NewOrder{OrderID: orderID, Account: string(req.AccountID), Cluster: req.ClusterID,
		Channel: req.ChannelID, GameID: req.GameID, RoleID: req.RoleID, GoodsID: string(req.GoodsID),
		Platform: req.PlatformType, Source: "rpc", PeerIP: s.Peer()})
	if code != CodeSuccess {
		logx.Warn("BillingCharge refused: order=%s goods=%s account=%s: %v", orderID, req.GoodsID, req.AccountID, err)
		return ChargeFailed
	}
	return ChargeOK
}

// OnUseGiftCard answers ctrl's UseGiftCard.
func (b *Billing) OnUseGiftCard(s Session, req gnet.UseGiftCard) gnet.UseGiftCardRe {
	re := gnet.UseGiftCardRe{RoleID: req.RoleID, AccountID: req.AccountID, ClusterID: req.ClusterID, ChannelID: req.ChannelID,
		CardNum: req.CardNum, LineSID: req.LineSID}
	if !b.Cfg.GiftCards.Enabled {
		re.RetCode = store.GiftDisabled
		logx.Info("UseGiftCard (disabled): card=%s role=%d", req.CardNum, req.RoleID)
		return re
	}
	g, code, err := b.Store.UseGiftCard(string(req.CardNum), string(req.AccountID), req.RoleID, req.ClusterID)
	if err != nil {
		logx.Error("UseGiftCard %s: %v", req.CardNum, err)
	}
	re.RetCode, re.CardType, re.CardPType, re.Attribute = code, g.CardType, g.CardPType, g.Attribute
	logx.Info("UseGiftCard: card=%s role=%d account=%s cluster=%d -> %d", req.CardNum, req.RoleID, req.AccountID, req.ClusterID, code)
	return re
}

// ---- admin actions ----

func (b *Billing) AdminRetry(id int64, actor string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	o, err := b.Store.Order(id)
	if err != nil {
		return err
	}
	if o.Status != store.Pending && o.Status != store.Attention && o.Status != store.Sent {
		return fmt.Errorf("order is %s", o.Status)
	}
	if o.Status == store.Sent {
		_, err = b.Store.DB.Exec(`UPDATE orders SET sent_at = 0 WHERE id = ?`, id) // resend now, same sn
	} else {
		err = b.Store.MarkPending(id, o.RetCode, o.LastError, 0)
	}
	if err == nil {
		b.Store.Audit(actor, "retry", fmt.Sprintf("order %s (%s)", o.OrderID, o.Status))
		b.Kick()
	}
	return err
}

// AdminResync forgets the account's sn so the next order probes the game again, then retries the order.
func (b *Billing) AdminResync(id int64, actor string) error {
	b.mu.Lock()
	o, err := b.Store.Order(id)
	if err == nil {
		if o.Status == store.Delivered || o.Status == store.Cancelled {
			err = fmt.Errorf("order is %s", o.Status)
		} else {
			acc, _ := b.Store.Account(o.Account, o.Target)
			err = b.Store.SetAccount(o.Account, o.Target, acc.LastSN, false)
			if err == nil {
				err = b.Store.MarkPending(id, o.RetCode, "account resync requested by "+actor, 0)
			}
		}
	}
	b.mu.Unlock()
	if err == nil {
		b.Store.Audit(actor, "resync", fmt.Sprintf("order %s account %s cluster %d", o.OrderID, o.Account, o.Target))
		b.Kick()
	}
	return err
}

func (b *Billing) AdminCancel(id int64, actor, reason string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	o, err := b.Store.Order(id)
	if err != nil {
		return err
	}
	if o.Status == store.Delivered || o.Status == store.Cancelled {
		return fmt.Errorf("order is %s", o.Status)
	}
	if o.Status == store.Sent {
		return errors.New("order is being delivered right now; wait for the answer or for it to fail")
	}
	if err := b.Store.SetStatus(id, store.Cancelled, "cancelled by "+actor+": "+reason); err != nil {
		return err
	}
	b.Store.Audit(actor, "cancel", fmt.Sprintf("order %s: %s", o.OrderID, reason))
	return nil
}

func (b *Billing) AdminMarkDelivered(id int64, actor, reason string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	o, err := b.Store.Order(id)
	if err != nil {
		return err
	}
	if o.Status == store.Delivered || o.Status == store.Cancelled {
		return fmt.Errorf("order is %s", o.Status)
	}
	if err := b.Store.SetStatus(id, store.Delivered, "marked delivered by "+actor+": "+reason); err != nil {
		return err
	}
	b.Store.Audit(actor, "mark-delivered", fmt.Sprintf("order %s: %s", o.OrderID, reason))
	return nil
}

func (b *Billing) AdminGrant(actor string, account string, role int64, cluster int32, goodsID, note string) (store.Order, error) {
	code, o, err := b.Accept(NewOrder{OrderID: "adm-" + time.Now().Format("20060102150405") + "-" + RandomID()[:8],
		Account: account, Cluster: cluster, RoleID: role, GoodsID: goodsID, Source: "admin", PeerIP: actor, Note: note})
	if code != CodeSuccess {
		return o, fmt.Errorf("%s: %v", CodeText[code], err)
	}
	b.Store.Audit(actor, "grant", fmt.Sprintf("order %s account %s role %d cluster %d goods %s: %s", o.OrderID, account, role, cluster, goodsID, note))
	return o, nil
}

func RandomID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
