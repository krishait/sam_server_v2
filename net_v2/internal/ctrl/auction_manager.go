package ctrl

import (
	"bytes"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

const (
	auctionsPerQuery       uint32  = 18
	baseAuctionBars                = 16
	maxExtraAuctionBars            = 34            // without data_base; auction_bars_max is 30
	maxAuctionPrice                = 2_000_000_000 // of a whole lot: the DB counts in int32
	defaultAuctionDuration int64   = 259200        // 72h in seconds
	defaultAuctionTax      float32 = 0.05
	auctionRPCTimeout              = 10 * time.Second
	auctionSyncBatch               = 200
)

// AuctionManager coordinates in-memory auction listings, DB persistence,
// Query search synchronization, GS VitalRoleData transactions, and expiry sweeps.
type AuctionManager struct {
	srv *Server

	mu                sync.RWMutex
	loaded            bool
	auctions          map[uint32]uproto.AuctionDetail
	byRole            map[int64]map[uint32]struct{}
	expiring          map[uint32]bool
	pendingSellerPage map[int64]uint32
	// lots opened and closed while LoadFromDB reads the others; nil: not loading
	loadAdded   map[uint32]uproto.AuctionDetail
	loadRemoved map[uint32]bool

	// daily trade limit tracking (AuctionLimitSwitch)
	dailyKey  int
	dailyOpen map[int64]int
	dailyBid  map[int64]int
}

func newAuctionManager(srv *Server) *AuctionManager {
	return &AuctionManager{
		srv:               srv,
		auctions:          make(map[uint32]uproto.AuctionDetail),
		byRole:            make(map[int64]map[uint32]struct{}),
		expiring:          make(map[uint32]bool),
		pendingSellerPage: make(map[int64]uint32),
		dailyOpen:         make(map[int64]int),
		dailyBid:          make(map[int64]int),
	}
}

func (m *AuctionManager) resetDailyLocked(now time.Time) {
	key := now.Year()*10000 + int(now.Month())*100 + now.Day()
	if m.dailyKey != key {
		m.dailyKey = key
		m.dailyOpen = make(map[int64]int)
		m.dailyBid = make(map[int64]int)
	}
}

func (m *AuctionManager) allowDailyOpen(roleID int64) bool {
	if !m.srv.cfg.AuctionLimitSwitch || m.srv.cfg.AuctionDailyOpenLimit <= 0 {
		return true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resetDailyLocked(time.Now())
	return m.dailyOpen[roleID] < m.srv.cfg.AuctionDailyOpenLimit
}

func (m *AuctionManager) recordDailyOpen(roleID int64) {
	if !m.srv.cfg.AuctionLimitSwitch || m.srv.cfg.AuctionDailyOpenLimit <= 0 {
		return
	}
	m.mu.Lock()
	m.resetDailyLocked(time.Now())
	m.dailyOpen[roleID]++
	m.mu.Unlock()
}

func (m *AuctionManager) allowDailyBid(roleID int64) bool {
	if !m.srv.cfg.AuctionLimitSwitch || m.srv.cfg.AuctionDailyBidLimit <= 0 {
		return true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resetDailyLocked(time.Now())
	return m.dailyBid[roleID] < m.srv.cfg.AuctionDailyBidLimit
}

func (m *AuctionManager) recordDailyBid(roleID int64) {
	if !m.srv.cfg.AuctionLimitSwitch || m.srv.cfg.AuctionDailyBidLimit <= 0 {
		return
	}
	m.mu.Lock()
	m.resetDailyLocked(time.Now())
	m.dailyBid[roleID]++
	m.mu.Unlock()
}

// Count returns the number of active cached auctions.
func (m *AuctionManager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.auctions)
}

func unlockBarCost(curUnlocked, bars uint8) uint32 {
	u := uint32(curUnlocked)
	b := uint32(bars)
	return b * (20*(2*u+b-1) + 340) / 2
}

// auctionTax is AuctionMarket::GetAuctionTax: VIP_CONFIG auction_tax of the
// seller's VIP level, the share the client shows too.
func (m *AuctionManager) auctionTax(vip int) float32 {
	tax := defaultAuctionTax
	el, err := m.srv.elements()
	if err != nil {
		return tax
	}
	if vip < 0 || vip > 20 {
		return 0
	}
	eachRecord(el, "VIP_CONFIG", func(r *gamedata.Record) {
		if v, err := r.Float(fmt.Sprintf("level_conf[%d].auction_tax", vip)); err == nil && v >= 0 && v < 1 {
			tax = float32(v)
		}
	})
	return tax
}

// barsMax is AuctionMarket::GetAuctionBarsMax: how many places can be unlocked.
func (m *AuctionManager) barsMax() int {
	n := maxExtraAuctionBars
	if el, err := m.srv.elements(); err == nil {
		eachRecord(el, "SPECIAL_ID_CONFIG", func(r *gamedata.Record) {
			if v := recInt(r, "auction_bars_max"); v > 0 {
				n = int(v)
			}
		})
	}
	return n
}

// sellerRoom: the lots of a seller and what waits in the auction's own mails
// (sold, taken off, not sold) share the places, so there is always room for
// what comes back. again: a lot goes up from such a mail.
func (m *AuctionManager) sellerRoom(roleID int64, again bool) bool {
	raw, err := m.srv.db.CallRPCSync(uproto.TypeDBGetAuctionMail, &uproto.DBGetAuctionMailReq{Roleid: roleID}, auctionRPCTimeout)
	var res uproto.DBGetAuctionMailRes
	if err != nil || decodeProto(raw, &res) != nil || res.Retcode != uint32(uproto.ErrSuccess) {
		return false
	}
	used := m.roleListingCount(roleID) + len(res.AuctionMails)
	if again {
		used--
	}
	return used < baseAuctionBars+int(m.unlockedBarsForRole(roleID))
}

func normalizeAuctionEndTime(raw, now int64) int64 {
	if raw <= 0 {
		return now + defaultAuctionDuration
	}
	if raw < 1_000_000_000 {
		return now + raw
	}
	return raw
}

func (m *AuctionManager) sendVDataEndSync(p *PeerConn, roleID int64, retcode int32, vdata uproto.VitalRoleData) {
	msg := &uproto.VDataEndSync{
		TID:     0,
		Retcode: retcode,
		Roleid:  roleID,
		Vdata:   vdata,
	}
	if p != nil {
		_ = p.SendProto(uproto.TypeVDataEndSync, msg)
		return
	}
	if online, ok := m.srv.roles.GetOnline(roleID); ok && online.LineID > 0 {
		_ = m.srv.lines.SendProtoToLine(online.LineID, uproto.TypeVDataEndSync, msg)
	}
}

func (m *AuctionManager) replyGate(p *PeerConn, roleID int64, typeID uint32, msg gnetEncoder) {
	if online, ok := m.srv.roles.GetOnline(roleID); ok && online.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(online.GateSID, typeID, msg)
		return
	}
	if p != nil {
		_ = p.SendProto(typeID, msg)
	}
}

func (m *AuctionManager) sendGateIfOnline(roleID int64, typeID uint32, msg gnetEncoder) {
	if online, ok := m.srv.roles.GetOnline(roleID); ok && online.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(online.GateSID, typeID, msg)
	}
}

func (m *AuctionManager) notifySellerAuction(sellerID int64) {
	if sellerID <= 0 {
		return
	}
	if online, ok := m.srv.roles.GetOnline(sellerID); ok && online.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeAuctionNotify, &uproto.AuctionNotify{
			Roleid:     sellerID,
			UclientSid: online.UclientSid,
		})
	}
}

func (m *AuctionManager) notifyBuyerNewMail(buyerID int64, hdr uproto.MailHeader) {
	if buyerID <= 0 || hdr.Id == 0 {
		return
	}
	if online, ok := m.srv.roles.GetOnline(buyerID); ok && online.GateSID != 0 {
		if m.srv.postOffice != nil {
			go m.srv.postOffice.announceUnreadToGate(online.GateSID, online.RoleID, online.UclientSid)
			return
		}
		_ = m.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeAnnounceNewMail, &uproto.AnnounceNewMail{
			Roleid:      online.RoleID,
			UclientSid:  online.UclientSid,
			UnreadCount: 1,
			MailIDs:     []uint16{hdr.Id},
		})
	}
}

func (m *AuctionManager) unlockedBarsForRole(roleID int64) uint8 {
	if c, ok := m.srv.roles.GetCached(roleID); ok && c != nil {
		return c.Info.AuctionBarUnlocked
	}
	if c := m.srv.ensureCachedRole(roleID); c != nil {
		return c.Info.AuctionBarUnlocked
	}
	return 0
}

func (m *AuctionManager) addLocal(d uproto.AuctionDetail) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.addLocalLocked(d)
}

func (m *AuctionManager) addLocalLocked(d uproto.AuctionDetail) {
	id := d.Info.AuctionId
	if prev, ok := m.auctions[id]; ok && prev.Info.Roleid != d.Info.Roleid {
		if set := m.byRole[prev.Info.Roleid]; set != nil {
			delete(set, id)
		}
	}
	m.auctions[id] = d
	if m.loadAdded != nil {
		m.loadAdded[id] = d
	}
	set := m.byRole[d.Info.Roleid]
	if set == nil {
		set = make(map[uint32]struct{})
		m.byRole[d.Info.Roleid] = set
	}
	set[id] = struct{}{}
}

func (m *AuctionManager) removeLocal(id uint32) (uproto.AuctionDetail, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loadAdded != nil {
		delete(m.loadAdded, id)
		m.loadRemoved[id] = true
	}
	d, ok := m.auctions[id]
	if !ok {
		return uproto.AuctionDetail{}, false
	}
	delete(m.auctions, id)
	if set := m.byRole[d.Info.Roleid]; set != nil {
		delete(set, id)
		if len(set) == 0 {
			delete(m.byRole, d.Info.Roleid)
		}
	}
	return d, true
}

func (m *AuctionManager) getLocal(id uint32) (uproto.AuctionDetail, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.auctions[id]
	return d, ok
}

func (m *AuctionManager) listByRole(roleID int64) []uproto.AuctionDetail {
	m.mu.RLock()
	set := m.byRole[roleID]
	out := make([]uproto.AuctionDetail, 0, len(set))
	for id := range set {
		if d, ok := m.auctions[id]; ok {
			out = append(out, d)
		}
	}
	m.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		return out[i].Info.AuctionId < out[j].Info.AuctionId
	})
	return out
}

func (m *AuctionManager) roleListingCount(roleID int64) int {
	m.mu.RLock()
	n := len(m.byRole[roleID])
	m.mu.RUnlock()
	return n
}

func (m *AuctionManager) snapshotAllSorted() []uproto.AuctionDetail {
	m.mu.RLock()
	out := make([]uproto.AuctionDetail, 0, len(m.auctions))
	for _, d := range m.auctions {
		out = append(out, d)
	}
	m.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		return out[i].Info.AuctionId < out[j].Info.AuctionId
	})
	return out
}

// LoadFromDB fetches all active auctions from DB via DBAuctionList RPCs and pushes them to Query.
func (m *AuctionManager) LoadFromDB() {
	if m.srv.db == nil || !m.srv.db.Connected() {
		return
	}
	m.mu.Lock()
	m.loadAdded, m.loadRemoved = map[uint32]uproto.AuctionDetail{}, map[uint32]bool{}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.loadAdded, m.loadRemoved = nil, nil
		m.mu.Unlock()
	}()
	collected := make([]uproto.AuctionDetail, 0)
	cursor := uint32(0)
	for {
		resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBAuctionList, &uproto.DBAuctionListReq{
			AuctionId: cursor,
		}, auctionRPCTimeout)
		if err != nil {
			log.Printf("ctrl[Auction]: DBAuctionList failed: %v", err)
			return
		}
		var res uproto.DBAuctionListRes
		if err := decodeProto(resBytes, &res); err != nil {
			log.Printf("ctrl[Auction]: decode DBAuctionListRes failed: %v", err)
			return
		}
		collected = append(collected, res.AuctionDetails...)
		if res.NextAuctionId == 0 || len(res.AuctionDetails) == 0 || res.NextAuctionId == cursor {
			break
		}
		cursor = res.NextAuctionId
	}

	m.mu.Lock()
	m.auctions = make(map[uint32]uproto.AuctionDetail, len(collected))
	m.byRole = make(map[int64]map[uint32]struct{})
	added := m.loadAdded
	m.loadAdded = nil
	for i := range collected {
		if !m.loadRemoved[collected[i].Info.AuctionId] {
			m.addLocalLocked(collected[i])
		}
	}
	for _, d := range added {
		m.addLocalLocked(d)
	}
	m.loaded = true
	m.mu.Unlock()

	log.Printf("ctrl[Auction]: loaded %d active auctions from DB", len(collected))
	m.SyncAllToQuery()
}

// SyncAllToQuery streams the cached auctions to Query in batches via QueryAuctionList_Re (1020).
func (m *AuctionManager) SyncAllToQuery() {
	if m.srv.query == nil || !m.srv.query.Connected() {
		return
	}
	all := m.snapshotAllSorted()
	if len(all) == 0 {
		_ = m.srv.query.SendProto(uproto.TypeQueryAuctionListRe, &uproto.QueryAuctionListRe{
			AuctionList:   nil,
			NextAuctionId: 0,
		})
		return
	}
	for start := 0; start < len(all); start += auctionSyncBatch {
		end := start + auctionSyncBatch
		if end > len(all) {
			end = len(all)
		}
		batch := all[start:end]
		nextID := uint32(0)
		if end < len(all) {
			nextID = batch[len(batch)-1].Info.AuctionId
		}
		_ = m.srv.query.SendProto(uproto.TypeQueryAuctionListRe, &uproto.QueryAuctionListRe{
			AuctionList:   batch,
			NextAuctionId: nextID,
		})
	}
}

// HandleQueryAuctionList handles QueryAuctionList (1017) by resyncing all auctions to Query.
func (m *AuctionManager) HandleQueryAuctionList(_ []byte) {
	go m.SyncAllToQuery()
}

// OnRoleEnterWorld checks if the logging-in player has pending seller auction mails and sends AuctionNotify.
func (m *AuctionManager) OnRoleEnterWorld(roleID int64) {
	if m.srv.db == nil || !m.srv.db.Connected() {
		return
	}
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBGetAuctionMail, &uproto.DBGetAuctionMailReq{
		Roleid: roleID,
	}, auctionRPCTimeout)
	if err != nil {
		return
	}
	var res uproto.DBGetAuctionMailRes
	if decodeProto(resBytes, &res) == nil && res.Retcode == uint32(uproto.ErrSuccess) && len(res.AuctionMails) > 0 {
		m.notifySellerAuction(roleID)
	}
}

// CheckTimeouts expires overdue listings via DBAuctionTimeout and syncs removals to Query.
func (m *AuctionManager) CheckTimeouts(now time.Time) {
	if m.srv.db == nil || !m.srv.db.Connected() {
		return
	}
	nowSec := now.Unix()

	m.mu.Lock()
	var expiredIDs []uint32
	for id, d := range m.auctions {
		if d.Info.EndTime > 0 && d.Info.EndTime <= nowSec && !m.expiring[id] {
			m.expiring[id] = true
			expiredIDs = append(expiredIDs, id)
		}
	}
	m.mu.Unlock()

	for _, id := range expiredIDs {
		resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBAuctionTimeout, &uproto.DBAuctionTimeoutReq{
			AuctionId: id,
		}, auctionRPCTimeout)
		if err == nil {
			var res uproto.DBAuctionTimeoutRes
			if decodeProto(resBytes, &res) == nil &&
				(res.Retcode == uint32(uproto.ErrSuccess) || res.Retcode == uint32(uproto.ErrAuctionNotFound)) {
				removed, wasLocal := m.removeLocal(id)
				if wasLocal && m.srv.query != nil && m.srv.query.Connected() {
					_ = m.srv.query.SendProto(uproto.TypeQueryAuctionClose, &uproto.QueryAuctionClose{
						AuctionDetail: removed,
					})
				}
				if res.InformSeller.Id != 0 && removed.Info.Roleid > 0 {
					m.notifySellerAuction(removed.Info.Roleid)
				}
			}
		}
		m.mu.Lock()
		delete(m.expiring, id)
		m.mu.Unlock()
	}
}

func (m *AuctionManager) syncQueryOpen(d uproto.AuctionDetail) {
	if m.srv.query != nil && m.srv.query.Connected() {
		_ = m.srv.query.SendProto(uproto.TypeQueryAuctionOpen, &uproto.QueryAuctionOpen{
			AuctionDetail: d,
		})
	}
}

func (m *AuctionManager) syncQueryClose(d uproto.AuctionDetail) {
	if m.srv.query != nil && m.srv.query.Connected() {
		_ = m.srv.query.SendProto(uproto.TypeQueryAuctionClose, &uproto.QueryAuctionClose{
			AuctionDetail: d,
		})
	}
}

func (m *AuctionManager) checkSellerSlotsAvailable(roleID int64) bool {
	unlocked := m.unlockedBarsForRole(roleID)
	limit := baseAuctionBars + int(unlocked)
	return m.roleListingCount(roleID) < limit
}

// HandleGAuctionOpen handles GAuctionOpen (1027) from GS, persisting in DB and syncing to Query.
func (m *AuctionManager) HandleGAuctionOpen(p *PeerConn, payload []byte) {
	var msg uproto.GAuctionOpen
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	fail := func(code int32) {
		m.sendVDataEndSync(p, msg.Roleid, code, uproto.VitalRoleData{})
		m.sendGateIfOnline(msg.Roleid, uproto.TypeAuctionOpenRe, &uproto.AuctionOpenRe{
			Retcode:    uint32(code),
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
		})
	}

	online, ok := m.srv.roles.GetOnline(msg.Roleid)
	if !ok {
		fail(uproto.ErrInvalidRole)
		return
	}
	if m.srv.accountTradeForbidden(online.AccountID) { // forbid_manager.go: account trade ban
		fail(retcodeForbidTrade)
		return
	}
	if !m.allowDailyOpen(msg.Roleid) {
		fail(retcodeForbidTrade)
		return
	}
	if msg.Info.Price == 0 || uint64(msg.Info.Price)*uint64(msg.Info.Count) > maxAuctionPrice {
		fail(uproto.ErrAuctionBidPriceInvalid)
		return
	}
	if !m.checkSellerSlotsAvailable(msg.Roleid) {
		fail(uproto.ErrAuctionSellTicketFull)
		return
	}
	if !m.sellerRoom(msg.Roleid, false) {
		fail(uproto.ErrAuctionReceivingRoomFull)
		return
	}

	info := msg.Info
	info.Roleid = msg.Roleid
	if len(info.RoleName) == 0 {
		if len(online.Name) > 0 {
			info.RoleName = bytes.Clone(online.Name)
		} else if c := m.srv.ensureCachedRole(msg.Roleid); c != nil && len(c.Info.Name) > 0 {
			info.RoleName = bytes.Clone(c.Info.Name)
		}
	}
	info.EndTime = normalizeAuctionEndTime(info.EndTime, time.Now().Unix())
	info.AuctionTax = m.auctionTax(int(online.VipLevel))

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBAuctionOpen, &uproto.DBAuctionOpenReq{
		Roleid:      msg.Roleid,
		AuctionInfo: info,
		Vdata:       msg.Vdata,
	}, auctionRPCTimeout)
	if err != nil {
		fail(uproto.ErrCommunication)
		return
	}
	var res uproto.DBAuctionOpenRes
	if err := decodeProto(resBytes, &res); err != nil {
		fail(uproto.ErrDBDecode)
		return
	}
	if res.Retcode != uint32(uproto.ErrSuccess) {
		fail(int32(res.Retcode))
		return
	}

	m.addLocal(res.AuctionDetail)
	m.recordDailyOpen(msg.Roleid)
	m.syncQueryOpen(res.AuctionDetail)
	m.sendVDataEndSync(p, msg.Roleid, uproto.ErrSuccess, res.Vdata)
	m.sendGateIfOnline(msg.Roleid, uproto.TypeAuctionOpenRe, &uproto.AuctionOpenRe{
		Retcode:       uint32(uproto.ErrSuccess),
		Roleid:        msg.Roleid,
		UclientSid:    msg.UclientSid,
		AuctionDetail: res.AuctionDetail,
	})
}

// HandleGAuctionBid handles GAuctionBid (1028) from GS, completing buyout in DB and notifying buyer & seller.
func (m *AuctionManager) HandleGAuctionBid(p *PeerConn, payload []byte) {
	var msg uproto.GAuctionBid
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	fail := func(code int32, info uproto.AuctionInfo) {
		m.sendVDataEndSync(p, msg.Roleid, code, uproto.VitalRoleData{})
		m.sendGateIfOnline(msg.Roleid, uproto.TypeAuctionBidRe, &uproto.AuctionBidRe{
			Retcode:    uint16(code),
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
			Info:       info,
		})
	}

	online, ok := m.srv.roles.GetOnline(msg.Roleid)
	if !ok {
		fail(uproto.ErrInvalidRole, uproto.AuctionInfo{})
		return
	}
	if m.srv.accountTradeForbidden(online.AccountID) { // forbid_manager.go: account trade ban
		fail(retcodeForbidTrade, uproto.AuctionInfo{})
		return
	}
	if !m.allowDailyBid(msg.Roleid) {
		fail(retcodeForbidTrade, uproto.AuctionInfo{})
		return
	}
	detail, found := m.getLocal(msg.AuctionId)
	if !found {
		fail(uproto.ErrAuctionNotFound, uproto.AuctionInfo{})
		return
	}
	if detail.Info.Roleid == msg.Roleid {
		fail(uproto.ErrAuctionBidderIsSeller, detail.Info)
		return
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBAuctionBid, &uproto.DBAuctionBidReq{
		Roleid:    msg.Roleid,
		AuctionId: msg.AuctionId,
		VipLevel:  online.VipLevel,
		Vdata:     msg.Vdata,
	}, auctionRPCTimeout)
	if err != nil {
		fail(uproto.ErrCommunication, detail.Info)
		return
	}
	var res uproto.DBAuctionBidRes
	if err := decodeProto(resBytes, &res); err != nil {
		fail(uproto.ErrDBDecode, detail.Info)
		return
	}
	if res.Retcode != uint32(uproto.ErrSuccess) {
		fail(int32(res.Retcode), detail.Info)
		return
	}

	removed, wasLocal := m.removeLocal(msg.AuctionId)
	if wasLocal {
		m.syncQueryClose(removed)
	} else {
		m.syncQueryClose(detail)
	}

	m.recordDailyBid(msg.Roleid)
	m.sendVDataEndSync(p, msg.Roleid, uproto.ErrSuccess, res.BuyerVdata)
	m.sendGateIfOnline(msg.Roleid, uproto.TypeAuctionBidRe, &uproto.AuctionBidRe{
		Retcode:    uint16(uproto.ErrSuccess),
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		Info:       detail.Info,
	})
	m.notifyBuyerNewMail(msg.Roleid, res.BuyerMailHeader)
	m.notifySellerAuction(res.SellerId)
}

// HandleGAuctionReOpen handles GAuctionReOpen (1032) from GS, relisting an item from a seller mail.
func (m *AuctionManager) HandleGAuctionReOpen(p *PeerConn, payload []byte) {
	var msg uproto.GAuctionReOpen
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	fail := func(code int32) {
		m.sendVDataEndSync(p, msg.Roleid, code, uproto.VitalRoleData{})
		m.sendGateIfOnline(msg.Roleid, uproto.TypeAuctionReOpenRe, &uproto.AuctionReOpenRe{
			Retcode:    uint32(code),
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
			MailId:     msg.MailId,
		})
	}

	o, ok := m.srv.roles.GetOnline(msg.Roleid)
	if !ok {
		fail(uproto.ErrInvalidRole)
		return
	}
	if m.srv.accountTradeForbidden(o.AccountID) { // forbid_manager.go: account trade ban
		fail(retcodeForbidTrade)
		return
	}
	if !m.allowDailyOpen(msg.Roleid) {
		fail(retcodeForbidTrade)
		return
	}
	if msg.Price == 0 || uint64(msg.Price)*uint64(msg.ItemCount) > maxAuctionPrice {
		fail(uproto.ErrAuctionBidPriceInvalid)
		return
	}
	if !m.checkSellerSlotsAvailable(msg.Roleid) {
		fail(uproto.ErrAuctionSellTicketFull)
		return
	}
	if !m.sellerRoom(msg.Roleid, true) {
		fail(uproto.ErrAuctionReceivingRoomFull)
		return
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBAuctionReOpen, &uproto.DBAuctionReOpenReq{
		Roleid:     msg.Roleid,
		AuctionId:  0,
		MailId:     msg.MailId,
		ItemId:     msg.ItemId,
		ItemCount:  msg.ItemCount,
		Price:      msg.Price,
		EndTime:    normalizeAuctionEndTime(msg.EndTime, time.Now().Unix()),
		Cost:       msg.Cost,
		AuctionTax: m.auctionTax(int(o.VipLevel)),
		Vdata:      msg.Vdata,
	}, auctionRPCTimeout)
	if err != nil {
		fail(uproto.ErrCommunication)
		return
	}
	var res uproto.DBAuctionReOpenRes
	if err := decodeProto(resBytes, &res); err != nil {
		fail(uproto.ErrDBDecode)
		return
	}
	if res.Retcode != uint32(uproto.ErrSuccess) {
		fail(int32(res.Retcode))
		return
	}

	m.addLocal(res.AuctionDetail)
	m.recordDailyOpen(msg.Roleid)
	m.syncQueryOpen(res.AuctionDetail)
	m.sendVDataEndSync(p, msg.Roleid, uproto.ErrSuccess, res.Vdata)
	m.sendGateIfOnline(msg.Roleid, uproto.TypeAuctionReOpenRe, &uproto.AuctionReOpenRe{
		Retcode:       uint32(uproto.ErrSuccess),
		Roleid:        msg.Roleid,
		UclientSid:    msg.UclientSid,
		MailId:        msg.MailId,
		AuctionDetail: res.AuctionDetail,
	})
}

// HandleGGetAuctionMailAttach handles GGetAuctionMailAttach (1036) from GS.
func (m *AuctionManager) HandleGGetAuctionMailAttach(p *PeerConn, payload []byte) {
	var msg uproto.GGetAuctionMailAttach
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	fail := func(code int32) {
		m.sendVDataEndSync(p, msg.Roleid, code, uproto.VitalRoleData{})
		m.sendGateIfOnline(msg.Roleid, uproto.TypeGetAuctionMailAttachRe, &uproto.GetAuctionMailAttachRe{
			Retcode:    uint32(code),
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
			MailId:     msg.MailId,
		})
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBGetAuctionMailAttach, &uproto.DBGetAuctionMailAttachReq{
		Roleid: msg.Roleid,
		MailId: msg.MailId,
		Vdata:  msg.Vdata,
	}, auctionRPCTimeout)
	if err != nil {
		fail(uproto.ErrCommunication)
		return
	}
	var res uproto.DBGetAuctionMailAttachRes
	if err := decodeProto(resBytes, &res); err != nil {
		fail(uproto.ErrDBDecode)
		return
	}
	if res.Retcode != uint32(uproto.ErrSuccess) {
		fail(int32(res.Retcode))
		return
	}

	m.sendVDataEndSync(p, msg.Roleid, uproto.ErrSuccess, res.Vdata)
	m.sendGateIfOnline(msg.Roleid, uproto.TypeGetAuctionMailAttachRe, &uproto.GetAuctionMailAttachRe{
		Retcode:    uint32(uproto.ErrSuccess),
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		MailId:     res.MailId,
		HaveCash:   res.HaveCash,
	})
}

// HandleGUnlockAuctionBar handles GUnlockAuctionBar (1045) from GS using the legacy arithmetic cost progression.
func (m *AuctionManager) HandleGUnlockAuctionBar(p *PeerConn, payload []byte) {
	var msg uproto.GUnlockAuctionBar
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	curUnlocked := m.unlockedBarsForRole(msg.Roleid)
	fail := func(code int32) {
		m.sendVDataEndSync(p, msg.Roleid, code, uproto.VitalRoleData{})
		m.sendGateIfOnline(msg.Roleid, uproto.TypeUnlockAuctionBarRe, &uproto.UnlockAuctionBarRe{
			Retcode:            uint32(code),
			Roleid:             msg.Roleid,
			UclientSid:         msg.UclientSid,
			AuctionBarUnlocked: curUnlocked,
		})
	}

	if msg.Bars == 0 || int(curUnlocked)+int(msg.Bars) > m.barsMax() {
		fail(uproto.ErrAuctionSellTicketFull)
		return
	}

	cost := unlockBarCost(curUnlocked, msg.Bars)
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBUnlockAuctionBar, &uproto.DBUnlockAuctionBarReq{
		Roleid: msg.Roleid,
		Bars:   msg.Bars,
		Costs:  cost,
		Vdata:  msg.Vdata,
	}, auctionRPCTimeout)
	if err != nil {
		fail(uproto.ErrCommunication)
		return
	}
	var res uproto.DBUnlockAuctionBarRes
	if err := decodeProto(resBytes, &res); err != nil {
		fail(uproto.ErrDBDecode)
		return
	}
	if res.Retcode != uint32(uproto.ErrSuccess) {
		fail(int32(res.Retcode))
		return
	}

	newUnlocked := curUnlocked + msg.Bars
	m.srv.roles.SetAuctionBarUnlocked(msg.Roleid, newUnlocked)
	m.sendVDataEndSync(p, msg.Roleid, uproto.ErrSuccess, res.Vdata)
	m.sendGateIfOnline(msg.Roleid, uproto.TypeUnlockAuctionBarRe, &uproto.UnlockAuctionBarRe{
		Retcode:            uint32(uproto.ErrSuccess),
		Roleid:             msg.Roleid,
		UclientSid:         msg.UclientSid,
		AuctionBarUnlocked: newUnlocked,
	})
}

// HandleAuctionOpenSelfShop handles AuctionOpenSelfShop (1025) from Gate.
func (m *AuctionManager) HandleAuctionOpenSelfShop(p *PeerConn, payload []byte) {
	var msg uproto.AuctionOpenSelfShop
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBGetAuctionMail, &uproto.DBGetAuctionMailReq{
		Roleid: msg.Roleid,
	}, auctionRPCTimeout)
	var dbRes uproto.DBGetAuctionMailRes
	if err != nil {
		dbRes.Retcode = uint32(uproto.ErrCommunication)
	} else if decodeProto(resBytes, &dbRes) != nil {
		dbRes.Retcode = uint32(uproto.ErrDBDecode)
	}

	unlocked := m.unlockedBarsForRole(msg.Roleid)
	m.replyGate(p, msg.Roleid, uproto.TypeAuctionOpenSelfShopRe, &uproto.AuctionOpenSelfShopRe{
		Retcode:            dbRes.Retcode,
		Roleid:             msg.Roleid,
		UclientSid:         msg.UclientSid,
		AuctionDetails:     m.listByRole(msg.Roleid),
		AuctionMails:       dbRes.AuctionMails,
		AuctionBarUnlocked: unlocked,
	})
}

// HandleAuctionClose handles AuctionClose (1018) from Gate.
func (m *AuctionManager) HandleAuctionClose(p *PeerConn, payload []byte) {
	var msg uproto.AuctionClose
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	re := &uproto.AuctionCloseRe{
		Retcode:    uint16(uproto.ErrCommunication),
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		AuctionId:  msg.AuctionId,
	}
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBAuctionClose, &uproto.DBAuctionCloseReq{
		Roleid:    msg.Roleid,
		AuctionId: msg.AuctionId,
	}, auctionRPCTimeout)
	if err == nil {
		var dbRes uproto.DBAuctionCloseRes
		if decodeProto(resBytes, &dbRes) != nil {
			re.Retcode = uint16(uproto.ErrDBDecode)
		} else {
			re.Retcode = uint16(dbRes.Retcode)
			re.MailId = dbRes.InformSeller.Id
			if dbRes.Retcode == uint32(uproto.ErrSuccess) {
				if removed, ok := m.removeLocal(msg.AuctionId); ok {
					m.syncQueryClose(removed)
				} else {
					m.syncQueryClose(uproto.AuctionDetail{Info: uproto.AuctionInfo{AuctionId: msg.AuctionId}})
				}
			}
		}
	}
	m.replyGate(p, msg.Roleid, uproto.TypeAuctionCloseRe, re)
}

// HandleAuctionGet handles AuctionGet (1004) from Gate.
func (m *AuctionManager) HandleAuctionGet(p *PeerConn, payload []byte) {
	var msg uproto.AuctionGet
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	re := &uproto.AuctionGetRe{
		Retcode:    uint32(uproto.ErrAuctionNotFound),
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	}
	if d, ok := m.getLocal(uint32(msg.AuctionId)); ok {
		re.Retcode = uint32(uproto.ErrSuccess)
		re.AuctionDetail = d
	}
	m.replyGate(p, msg.Roleid, uproto.TypeAuctionGetRe, re)
}

// HandleAuctionGetItem handles AuctionGetItem (1002) from Gate.
func (m *AuctionManager) HandleAuctionGetItem(p *PeerConn, payload []byte) {
	var msg uproto.AuctionGetItem
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	details := make([]uproto.AuctionDetail, 0, len(msg.Ids))
	m.mu.RLock()
	for _, id := range msg.Ids {
		if d, ok := m.auctions[uint32(id)]; ok {
			details = append(details, d)
		}
	}
	m.mu.RUnlock()
	m.replyGate(p, msg.Roleid, uproto.TypeAuctionGetItemRe, &uproto.AuctionGetItemRe{
		Retcode:        uint32(uproto.ErrSuccess),
		Roleid:         msg.Roleid,
		UclientSid:     msg.UclientSid,
		AuctionDetails: details,
	})
}

func paginateAuctions(all []uproto.AuctionDetail, pageIdx uint32) ([]uproto.AuctionDetail, uint32) {
	total := uint32(len(all))
	if total == 0 {
		return nil, 0
	}
	totalPages := (total + auctionsPerQuery - 1) / auctionsPerQuery
	start := pageIdx * auctionsPerQuery
	if start >= total {
		return nil, totalPages
	}
	end := start + auctionsPerQuery
	if end > total {
		end = total
	}
	return all[start:end], totalPages
}

// HandleAuctionList handles AuctionList (1021) from Gate using 0-based page pagination.
func (m *AuctionManager) HandleAuctionList(p *PeerConn, payload []byte) {
	var msg uproto.AuctionList
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	page, totalPages := paginateAuctions(m.snapshotAllSorted(), msg.Begin)
	m.replyGate(p, msg.Roleid, uproto.TypeAuctionListWithFiltersRe, &uproto.AuctionListWithFiltersRe{
		Retcode:        uint32(uproto.ErrSuccess),
		Roleid:         msg.Roleid,
		UclientSid:     msg.UclientSid,
		Begin:          msg.Begin,
		Total:          totalPages,
		AuctionDetails: page,
	})
}

// HandleAuctionListWithFilters handles AuctionListWithFilters (1013) from Gate,
// converting client 0-based page indices into Query offsets and routing via Query when connected.
func (m *AuctionManager) HandleAuctionListWithFilters(p *PeerConn, payload []byte) {
	var msg uproto.AuctionListWithFilters
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	if m.srv.query != nil && m.srv.query.Connected() {
		queryBegin := msg.Begin * auctionsPerQuery
		if (msg.FilterMask & 0x80) != 0 {
			m.mu.Lock()
			m.pendingSellerPage[msg.Roleid] = msg.Begin
			m.mu.Unlock()
			queryBegin = 0
		}
		if err := m.srv.query.SendProto(uproto.TypeQueryAuctionListWithFilters, &uproto.QueryAuctionListWithFilters{
			Roleid:           msg.Roleid,
			UclientSid:       msg.UclientSid,
			Begin:            queryBegin,
			FilterMask:       msg.FilterMask,
			FilterNamesubstr: msg.FilterNamesubstr,
			FilterInfo:       msg.FilterInfo,
			SortType:         msg.SortType,
			SortPriority:     msg.SortPriority,
		}); err == nil {
			return
		}
	}

	// Fallback when Query is disconnected: filter locally by seller name if seller-search bit set.
	all := m.snapshotAllSorted()
	if (msg.FilterMask & 0x80) != 0 {
		sub := strings.ToLower(strings.TrimSpace(uproto.DecodeUTF16LE(msg.FilterNamesubstr)))
		if sub != "" {
			filtered := all[:0]
			for _, d := range all {
				if strings.Contains(strings.ToLower(uproto.DecodeUTF16LE(d.Info.RoleName)), sub) {
					filtered = append(filtered, d)
				}
			}
			all = filtered
		}
	}
	page, totalPages := paginateAuctions(all, msg.Begin)
	m.replyGate(p, msg.Roleid, uproto.TypeAuctionListWithFiltersRe, &uproto.AuctionListWithFiltersRe{
		Retcode:        uint32(uproto.ErrSuccess),
		Roleid:         msg.Roleid,
		UclientSid:     msg.UclientSid,
		Begin:          msg.Begin,
		Total:          totalPages,
		AuctionDetails: page,
	})
}

// HandleQueryAuctionListReFromQuery handles AuctionListRe (1022) from Query.
func (m *AuctionManager) HandleQueryAuctionListReFromQuery(payload []byte) {
	var msg uproto.AuctionListRe
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	details := make([]uproto.AuctionDetail, 0, len(msg.Ids))
	m.mu.RLock()
	for _, id := range msg.Ids {
		if d, ok := m.auctions[id]; ok {
			details = append(details, d)
		}
	}
	m.mu.RUnlock()

	curPage := uint32(0)
	if msg.Begin > 0 {
		curPage = uint32(msg.Begin) / auctionsPerQuery
	}
	totalPages := uint32(0)
	if msg.Total > 0 {
		totalPages = (uint32(msg.Total) + auctionsPerQuery - 1) / auctionsPerQuery
	}
	m.sendGateIfOnline(msg.Roleid, uproto.TypeAuctionListWithFiltersRe, &uproto.AuctionListWithFiltersRe{
		Retcode:        uint32(uproto.ErrSuccess),
		Roleid:         msg.Roleid,
		UclientSid:     msg.UclientSid,
		Begin:          curPage,
		Total:          totalPages,
		AuctionDetails: details,
	})
}

// HandleQueryAuctionRoleListRe handles AuctionRoleListRe (1029) from Query for seller searches.
func (m *AuctionManager) HandleQueryAuctionRoleListRe(payload []byte) {
	var msg uproto.AuctionRoleListRe
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	m.mu.Lock()
	curPage := m.pendingSellerPage[msg.Roleid]
	delete(m.pendingSellerPage, msg.Roleid)
	m.mu.Unlock()

	sellerSet := make(map[int64]bool, len(msg.Ids))
	for _, sid := range msg.Ids {
		sellerSet[sid] = true
	}

	var matched []uproto.AuctionDetail
	m.mu.RLock()
	for sid := range sellerSet {
		for aid := range m.byRole[sid] {
			if d, ok := m.auctions[aid]; ok {
				matched = append(matched, d)
			}
		}
	}
	m.mu.RUnlock()

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Info.AuctionId < matched[j].Info.AuctionId
	})
	page, totalPages := paginateAuctions(matched, curPage)
	m.sendGateIfOnline(msg.Roleid, uproto.TypeAuctionListWithFiltersRe, &uproto.AuctionListWithFiltersRe{
		Retcode:        uint32(uproto.ErrSuccess),
		Roleid:         msg.Roleid,
		UclientSid:     msg.UclientSid,
		Begin:          curPage,
		Total:          totalPages,
		AuctionDetails: page,
	})
}

// HandleQueryAuctionListWithFiltersRe handles direct AuctionListWithFiltersRe (1014) responses from Query.
func (m *AuctionManager) HandleQueryAuctionListWithFiltersRe(payload []byte) {
	var msg uproto.AuctionListWithFiltersRe
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	curPage := msg.Begin / auctionsPerQuery
	totalPages := uint32(0)
	if msg.Total > 0 {
		totalPages = (msg.Total + auctionsPerQuery - 1) / auctionsPerQuery
	}
	msg.Begin = curPage
	msg.Total = totalPages
	m.sendGateIfOnline(msg.Roleid, uproto.TypeAuctionListWithFiltersRe, &msg)
}
