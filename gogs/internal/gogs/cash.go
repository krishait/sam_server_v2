package gogs

// cash.go: crystals (cash) and bound crystals (bind cash) of a role
// (gs player_mall_info, PlayerImpl::PlayerUseCash / PlayerUseBindCash /
// PlayerUseBothCash / PlayerAddBindCash, 2026-12-22).
//
// Cash belongs to the account: the role has the total ever bought and what it
// used; PutRole writes cash used with the next serial (invSave). Bind cash is
// in the bag. Every change
//   - goes to the client: player_cash (125) {left}, bind cash (124) {left,
//     change, source 1 quest / 2 instance, its id};
//   - is told to the quests when it is spent (quest event 19: libtask
//     OnTaskConsumeCash / OnTaskConsumeBindCash);
//   - is logged to logd as the C++ lines do: cost_cash, cost_bind_cash and
//     gain_bind_cash (Log::FormatLog) and the BI_consume_d, BI_consume and
//     BI_blue_diamond_get records.
// A top-up while the player is here comes from ctrl as CashNotify
// (player_cash_notify): the new total.
//
// Not here: the records for the LINE messenger platform (LineCashLog,
// LineCoinUseNotify), the activity awards for spending
// (PlayerActivityAward::OnCostCash; no activities on this line).

import (
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"samnet/internal/uproto"
)

const (
	tevCash = 19 // tasks.h TEV_CASH: u32 cash spent, u32 bind cash spent

	// CASH_CHANGE_REASON_*
	cashTask      = 8
	cashInstance  = 12
	cashResurrect = 14
	cashExchange  = 34 // the bind cash price (cash too)
	cashExchange2 = 61 // the cash price
	cashMaze      = 62

	bindFromTask     = 1
	bindFromInstance = 2

	bindCashCapacity = 2000000000

	logFormat = 5  // logd: formatlog.log. gs sends 9, which logd_v2 puts into info.log
	logBI     = 20 // logd: bi
	logBIEx   = 21 // logd: bi_ex
)

// cashReasonName is GetCashChangeReason without CASH_CHANGE_REASON_ (used ones).
var cashReasonName = map[int32]string{cashTask: "TASK", cashInstance: "INSTANCE", cashResurrect: "RESURRECT",
	cashExchange: "EXCHANGE_ITEM", cashExchange2: "EXCHANGE_ITEM2", cashMaze: "APOCALYPSE_MAZE",
	cashInstTimes: "BUY_INSTANCE_TIMES", cashMidas: "MIDAS", cashFastShopping: "FAST_SHOPPING", cashPackSize: "SET_INV_SIZE", cashRefreshStore: "REFRESH_STORE",
	cashFeast: "LEAGUE_BANQUET", cashBuyBlood: "BUY_BLOOD_BUF", cashCrossChat: "CROSS_CHAT"}

// cashReason is change_reason: why, and what for (quest, instance, exchange id).
type cashReason struct {
	typ     int32
	id, num int64
}

// useCash is PlayerUseCash. false: not enough.
func (s *Server) useCash(p *Player, n int32, why cashReason) bool {
	b := s.bagOf(p)
	b.mu.Lock()
	if n <= 0 || b.cashHeld || b.cash < n {
		b.mu.Unlock()
		return false
	}
	s.useCashLocked(b, n)
	cur, bind := b.cash, b.bindCash
	b.mu.Unlock()
	s.cashSpent(p, n, 0, cur, bind, why)
	return true
}

func (s *Server) useCashLocked(b *playerBag, n int32) {
	b.cash -= n
	b.cashUsed += n
	b.cashOps++
}

// useBindCash is PlayerUseBindCash. false: not enough.
func (s *Server) useBindCash(p *Player, n int32, why cashReason) bool {
	b := s.bagOf(p)
	b.mu.Lock()
	if n <= 0 || b.cashHeld || b.bindCash < n {
		b.mu.Unlock()
		return false
	}
	b.bindCash -= n
	b.cashOps++
	b.dirty = true
	cur, bind := b.cash, b.bindCash
	b.mu.Unlock()
	s.cashSpent(p, 0, n, cur, bind, why)
	return true
}

// useBothCash is PlayerUseBothCash: bind cash first, then cash. false: not
// enough of both together (or n is not over 0).
func (s *Server) useBothCash(p *Player, n int32, why cashReason) bool {
	b := s.bagOf(p)
	b.mu.Lock()
	if n <= 0 || b.cashHeld || int64(b.cash)+int64(b.bindCash) < int64(n) {
		b.mu.Unlock()
		return false
	}
	bound := min(n, max(b.bindCash, 0))
	cash := n - bound
	if bound > 0 {
		b.bindCash -= bound
		b.cashOps++
		b.dirty = true
	}
	if cash > 0 {
		s.useCashLocked(b, cash)
	}
	cur, bind := b.cash, b.bindCash
	b.mu.Unlock()
	if bound > 0 {
		s.cashSpent(p, 0, bound, cur+cash, bind, why)
	}
	if cash > 0 {
		s.cashSpent(p, cash, 0, cur, bind, why)
	}
	// CosumeLog
	num := max(why.num, 1)
	goods := "CASH_CHANGE_REASON_" + cashReasonName[why.typ]
	now := time.Now()
	s.gameLog(logBI, fmt.Sprintf("BI_consume|%s|consume_timestamp{%d}|consume_sum{%d}|own_after{%d}|goodsid{%s}|goodsprice{%d}|goodsnum{%d}|consume_date{%s}|consume_time{%s}",
		s.biRole(p), now.Unix(), n, cur+bind, goods, int64(n)/num, num, now.Format("2006-01-02"), now.Format("15:04:05")))
	return true
}

// cashSpent tells the client, the quests and the log about one spending of
// cash or bind cash; cur and bind are what is left.
func (s *Server) cashSpent(p *Player, cash, bound, cur, bind int32, why cashReason) {
	name := "cost_cash"
	if cash > 0 {
		s.invSend(p, newPkt(s2cPlayerCash).i32(cur))
	} else {
		name = "cost_bind_cash"
		s.invSend(p, newPkt(s2cBindCash).i32(bind).i32(-bound).i32(0).i32(0))
	}
	if s.taskOn() {
		s.taskEvent(p, tevCash, (&skillW{}).u32(uint32(cash)).u32(uint32(bound)).b)
	}
	s.growSpent(p, cash+bound) // activities with awards for spending
	s.count("cash.spent")
	log.Printf("gogs: role %d spends %d %s (%s %d), left %d cash %d bind cash", p.RoleID, cash+bound, name[5:], cashReasonName[why.typ], why.id, cur, bind)
	s.gameLog(logFormat, fmt.Sprintf("%s:%s:typeinfo=%d:offset=%d:subtypeinfo=%d:subtypeinfo2=%d", name, s.logRole(p, cur, bind), why.typ, cash+bound, why.id, why.num))
	num := max(why.num, 1)
	now := time.Now()
	s.gameLog(logBIEx, fmt.Sprintf("BI_consume_d|%s|consume_timestamp{%d}|consume_sum_b{%d}|own_after_b{%d}|consume_sum_fb{%d}|own_after_fb{%d}|poundage{0}|goodsid{%d}|goodsprice{%d}|goodsnum{%d}|consume_wayid{0}|consume_wayclassid{%d}|consume_date{%s}|consume_time{%s}|extend_1{}|extend_2{}",
		s.biRole(p), now.Unix(), bound, bind, cash, cur, why.id, int64(cash+bound)/num, num, why.typ, now.Format("2006-01-02"), now.Format("15:04:05")))
}

// addBindCash is PlayerAddBindCash; from is bindFromTask or bindFromInstance.
func (s *Server) addBindCash(p *Player, n int32, why cashReason, from int32) {
	b := s.bagOf(p)
	b.mu.Lock()
	if n <= 0 || int64(b.bindCash)+int64(n) > bindCashCapacity {
		b.mu.Unlock()
		return
	}
	b.bindCash += n
	b.cashOps++
	b.dirty = true
	cur, bind := b.cash, b.bindCash
	b.mu.Unlock()
	s.invSend(p, newPkt(s2cBindCash).i32(bind).i32(n).i32(from).i32(int32(why.id)))
	s.count("cash.bind_gained")
	log.Printf("gogs: role %d gets %d bind cash (%s %d), has %d", p.RoleID, n, cashReasonName[why.typ], why.id, bind)
	s.gameLog(logFormat, fmt.Sprintf("gain_bind_cash:%s:typeinfo=%d:offset=%d:subtypeinfo=%d", s.logRole(p, cur, bind), why.typ, n, why.id))
	now := time.Now()
	s.gameLog(logBIEx, fmt.Sprintf("BI_blue_diamond_get|%s|bdiamond_sum{%d}|bdiamond_total{%d}|bdiamond_wayid{%d}|bdiamond_wayclassid{%d}|get_timestamp{%d}|get_date{%s}|get_time{%s}|extend_1{}|extend_2{}",
		s.biRole(p), n, bind, why.typ, why.id, now.Unix(), now.Format("2006-01-02"), now.Format("15:04:05")))
}

// onCashNotify is CashNotify::Handle: the account was topped up.
func (s *Server) onCashNotify(m *uproto.CashNotify) {
	p := s.world.Get(m.Roleid)
	if p == nil || p.info == nil {
		return
	}
	vip, _ := s.vipOf(p)
	b := s.bagOf(p)
	b.mu.Lock()
	add := m.CashTotal - b.cashTotal
	charged := m.CashAdd != b.cashAdd
	b.cashAdd = m.CashAdd
	b.cashTotal = m.CashTotal
	b.cash += add
	cur := b.cash
	b.mu.Unlock()
	if charged { // AccountVipInfo::VipLevelUp
		s.sendVip(p)
		if now, _ := s.vipOf(p); now > vip && s.taskOn() {
			s.taskEvent(p, tevVipUp, nil)
		}
	}
	if add == 0 {
		return
	}
	s.count("cash.notify")
	log.Printf("gogs: role %d cash total %d (%+d), has %d", p.RoleID, m.CashTotal, add, cur)
	s.invSend(p, newPkt(s2cPlayerCash).i32(cur))
}

// ---- records for logd ----

// logRole is GetPlayerBaseLogInfo.
func (s *Server) logRole(p *Player, cash, bind int32) string {
	v := s.world.snap(p)
	var aid []byte
	var league int64
	var fight uint32
	cluster := int32(0)
	if p.info != nil {
		aid, league, cluster = p.info.Accountid, p.info.LeagueId, p.info.SrcClusterId
		fight = s.detailOf(p).FightValue
	}
	return fmt.Sprintf("from=%d:aid=%s:roleid=%d:prof=%d:level=%d:fightvalue=%d:teamid=%d:leagueid=%d:channel_id=%d:channel=%s:mac=%s:os=0:cashadd=0:cash=%d:bind_cash=%d",
		cluster, aid, p.RoleID, v.Prof, v.Level, fight, s.teamOf(p.RoleID), league, p.login.ChannelID, p.login.ChannelName, p.login.DeviceUniqid, cash, bind)
}

// biRole is the head of the BI records.
func (s *Server) biRole(p *Player) string {
	ip := ""
	if u := uint32(p.login.LoginIP); u != 0 { // packed by the gate, big-endian
		ip = net.IPv4(byte(u>>24), byte(u>>16), byte(u>>8), byte(u)).String()
	}
	var aid []byte
	cluster := int32(0)
	if p.info != nil {
		aid, cluster = p.info.Accountid, p.info.SrcClusterId
	}
	vip, _ := s.vipOf(p) // shop.go
	return fmt.Sprintf("IP{%s}|gameid{0}|clientid{%d}|snid{%d}|openid{%s}|roleid{%d}|level{%d}|vip_level{%d}",
		ip, cluster, p.login.ChannelID, aid, p.RoleID, s.world.snap(p).Level, vip)
}

// logSys is the line's client of logd (gs UENET::LogClient): RemoteLog
// {priority, text, host, "gs-<line>"}. Records are dropped while logd is away.
type logSys struct {
	link *link
	ch   chan *uproto.RemoteLog
	stop chan struct{}
	once sync.Once
	host string
	svc  string
}

func newLogSys(cfg Config) *logSys {
	if cfg.LogAddr == "" {
		return nil
	}
	h, _ := os.Hostname()
	return &logSys{link: newLink("logd", cfg.LogAddr, nil, nil), ch: make(chan *uproto.RemoteLog, 1024),
		stop: make(chan struct{}), host: h, svc: fmt.Sprintf("gs-%d", cfg.LineID)}
}

func (l *logSys) start() {
	if l == nil {
		return
	}
	l.link.start()
	go func() {
		for {
			select {
			case m := <-l.ch:
				_ = l.link.send(uproto.TypeRemoteLog, m)
			case <-l.stop:
				return
			}
		}
	}()
}

func (l *logSys) close() {
	if l != nil {
		l.once.Do(func() { close(l.stop) })
		l.link.close()
	}
}

func (s *Server) gameLog(prio int32, text string) {
	l := s.logd
	if l == nil {
		return
	}
	select {
	case l.ch <- &uproto.RemoteLog{Priority: prio, Msg: text, Hostname: l.host, Servicename: l.svc}:
	default: // logd is slow: the game does not wait for it
		s.count("log.dropped")
	}
}
