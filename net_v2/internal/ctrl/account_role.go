package ctrl

import (
	"bytes"
	"fmt"
	"log"
	"math/rand/v2"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// AccountSession represents one logged-in client account connected through a Gate.
type AccountSession struct {
	AccountID    []byte
	AccountKey   string
	AccountName  []byte
	IcryptKey    []byte
	OcryptKey    []byte
	GateSID      uint32
	GateID       int32
	UclientSid   uint32
	RoleID       int64
	ChannelID    int32
	LoginIP      int32
	RemoteIP     int32 // Peer cluster's wire-order IP from SendDataAndIdentity (preserved on flag=2 return).
	LoginTime    int32
	SrcClusterID int32
	RemoteState  uint8 // 0 = local, 1 = changing cross, 2 = on remote cluster
	CrossFlag    uint8 // pending cross transfer flag (1 = to central, 2 = back home)
	DeviceUniqid []byte
	IsGM         uint8
	RoleSlots    []int64
	// Fields of the gate's last PlayerLogin, resent to the GS on line/world
	// switches like the original ctrl (UserInfo keeps them for the session).
	ChannelName []byte
	DeviceModel []byte
	Auth        []uint8
	ExtraInfo   []byte
}

// CachedRole caches NetRoleInfo + FriendList + MessageBoard + PvPLadderRecord loaded via GetRoleInfo.
type CachedRole struct {
	Info         uproto.NetRoleInfo
	Friends      uproto.FriendList
	MessageBoard uproto.MessageBoard
	AccountID    []byte
	PvpRecord    uproto.PlayerPvpLadderRecord
}

type oldPosInfo struct {
	valid    bool
	lineID   int32
	worldTid int32
	x        float32
	y        float32
	z        float32
}

// OnlineRole tracks an in-game role mapped to its Gate session and active GS Line.
type OnlineRole struct {
	RoleID        int64
	AccountID     []byte
	AccountKey    string
	GateSID       uint32
	GateID        int32
	UclientSid    uint32
	LineID        int32
	Name          []byte
	Level         uint8
	VipLevel      uint8
	Gender        uint8
	Prof          uint8
	OldPos        oldPosInfo
	CurInstanceID uint32
	CentralTeamID int64
	Robot         bool // offline hosting (RoleInfo+0x58), offline_robot.go
	ReturnStatus  int32
}

// PendingLogin tracks a PlayerLogin / PlayerReLogin / line-switch waiting for PlayerLogin_Re from GS.
type PendingLogin struct {
	RoleID        int64
	AccountID     []byte
	GateSID       uint32
	GateID        int32
	UclientSid    uint32
	LineID        int32
	IsSwitch      bool
	OldLineID     int32
	SwitchReason  int32
	SwitchAuxData []byte
	Flag          uint8
	SrcClusterID  int32
	CentralTeamID int64
}

const defaultOfflineWaitTTL = 20 * time.Second

type offlineWaitEntry struct {
	AccountKey string
	RoleID     int64
	LineID     int32
	ExpireAt   time.Time
	done       chan struct{}
	doneOnce   sync.Once
}

func (e *offlineWaitEntry) closeDone() {
	if e != nil {
		e.doneOnce.Do(func() {
			close(e.done)
		})
	}
}

// AccountManager manages active client accounts by accountID.
type AccountManager struct {
	mu          sync.RWMutex
	byID        map[string]*AccountSession
	offlineWait map[string]*offlineWaitEntry
	// onErase runs (outside the lock) for a session that leaves the manager
	// or is replaced by a login from another IP (AccountManager::EraseAccount
	// -> EraseAccountTrade, forbid_trade_auto.go).
	onErase func(*AccountSession)
}

func (m *AccountManager) erased(list ...*AccountSession) {
	if m.onErase == nil {
		return
	}
	for _, s := range list {
		if s != nil {
			m.onErase(s)
		}
	}
}

func newAccountManager() *AccountManager {
	return &AccountManager{
		byID:        make(map[string]*AccountSession),
		offlineWait: make(map[string]*offlineWaitEntry),
	}
}

// MarkOfflinePending records that an account's role has been sent PlayerOffline
// and is waiting for GS's PlayerOffline_Re acknowledgement (ForbiddenAccounts).
func (m *AccountManager) MarkOfflinePending(aid []byte, roleID int64, lineID int32, ttl time.Duration) {
	if len(aid) == 0 {
		return
	}
	if ttl <= 0 {
		ttl = defaultOfflineWaitTTL
	}
	key := string(aid)
	entry := &offlineWaitEntry{
		AccountKey: key,
		RoleID:     roleID,
		LineID:     lineID,
		ExpireAt:   time.Now().Add(ttl),
		done:       make(chan struct{}),
	}
	m.mu.Lock()
	prev := m.offlineWait[key]
	m.offlineWait[key] = entry
	m.mu.Unlock()
	prev.closeDone()
}

// IsOfflinePending reports whether aid is still waiting for GS PlayerOffline_Re.
func (m *AccountManager) IsOfflinePending(aid []byte, now time.Time) bool {
	if len(aid) == 0 {
		return false
	}
	key := string(aid)
	m.mu.Lock()
	e := m.offlineWait[key]
	if e == nil {
		m.mu.Unlock()
		return false
	}
	if !now.Before(e.ExpireAt) {
		delete(m.offlineWait, key)
		m.mu.Unlock()
		e.closeDone()
		return false
	}
	m.mu.Unlock()
	return true
}

// WaitOfflineClear waits up to maxWait for any pending offline acknowledgement
// on aid to clear. Returns true once clear, or false if still pending.
func (m *AccountManager) WaitOfflineClear(aid []byte, maxWait time.Duration) bool {
	if len(aid) == 0 {
		return true
	}
	key := string(aid)
	now := time.Now()
	m.mu.Lock()
	e := m.offlineWait[key]
	if e != nil && !now.Before(e.ExpireAt) {
		delete(m.offlineWait, key)
		m.mu.Unlock()
		e.closeDone()
		return true
	}
	var ch <-chan struct{}
	var waitFor time.Duration
	if e != nil {
		ch = e.done
		waitFor = time.Until(e.ExpireAt)
		if maxWait > 0 && (waitFor <= 0 || maxWait < waitFor) {
			waitFor = maxWait
		}
	}
	m.mu.Unlock()
	if ch == nil {
		return true
	}
	if waitFor > 0 {
		timer := time.NewTimer(waitFor)
		defer timer.Stop()
		select {
		case <-ch:
		case <-timer.C:
		}
	}
	return !m.IsOfflinePending(aid, time.Now())
}

// ClearOfflinePendingByRole clears any offline-pending entry matching roleID
// (and lineID when known) upon receiving PlayerOffline_Re from GS.
func (m *AccountManager) ClearOfflinePendingByRole(roleID int64, lineID int32) bool {
	var cleared []*offlineWaitEntry
	m.mu.Lock()
	for k, e := range m.offlineWait {
		if e.RoleID == roleID && (lineID <= 0 || e.LineID <= 0 || e.LineID == lineID) {
			delete(m.offlineWait, k)
			cleared = append(cleared, e)
		}
	}
	m.mu.Unlock()
	for _, e := range cleared {
		e.closeDone()
	}
	return len(cleared) > 0
}

// ClearOfflinePendingByLine clears all offline-pending entries targeting lineID
// when that GS line disconnects.
func (m *AccountManager) ClearOfflinePendingByLine(lineID int32) {
	if lineID <= 0 {
		return
	}
	var cleared []*offlineWaitEntry
	m.mu.Lock()
	for k, e := range m.offlineWait {
		if e.LineID == lineID {
			delete(m.offlineWait, k)
			cleared = append(cleared, e)
		}
	}
	m.mu.Unlock()
	for _, e := range cleared {
		e.closeDone()
	}
}

func (m *AccountManager) Get(aid []byte) *AccountSession {
	m.mu.RLock()
	s := m.byID[string(aid)]
	m.mu.RUnlock()
	return s
}

// SetLoginExtras stores the gate PlayerLogin fields that are resent on switches.
func (m *AccountManager) SetLoginExtras(aid, channelName, deviceModel []byte, auth []uint8, extraInfo []byte) {
	m.mu.Lock()
	if sess := m.byID[string(aid)]; sess != nil {
		sess.ChannelName = bytes.Clone(channelName)
		sess.DeviceModel = bytes.Clone(deviceModel)
		sess.Auth = bytes.Clone(auth)
		sess.ExtraInfo = bytes.Clone(extraInfo)
	}
	m.mu.Unlock()
}

// LoginExtras returns copies of the fields stored by SetLoginExtras.
func (m *AccountManager) LoginExtras(aid []byte) (channelName, deviceModel []byte, auth []uint8, extraInfo []byte) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if sess := m.byID[string(aid)]; sess != nil {
		return bytes.Clone(sess.ChannelName), bytes.Clone(sess.DeviceModel), bytes.Clone(sess.Auth), bytes.Clone(sess.ExtraInfo)
	}
	return nil, nil, nil, nil
}

func (m *AccountManager) Count() int {
	m.mu.RLock()
	n := len(m.byID)
	m.mu.RUnlock()
	return n
}

func (m *AccountManager) Put(sess *AccountSession) *AccountSession {
	m.mu.Lock()
	old := m.byID[sess.AccountKey]
	m.byID[sess.AccountKey] = sess
	m.mu.Unlock()
	if old != nil && old != sess && old.LoginIP != sess.LoginIP {
		m.erased(old)
	}
	return old
}

func (m *AccountManager) FindByRoleID(roleID int64) *AccountSession {
	if roleID <= 0 {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, s := range m.byID {
		if s.RoleID == roleID {
			return s
		}
		for _, slot := range s.RoleSlots {
			if slot == roleID {
				return s
			}
		}
	}
	return nil
}

func (m *AccountManager) SetRemoteState(aid []byte, state uint8) {
	m.mu.Lock()
	if s := m.byID[string(aid)]; s != nil {
		s.RemoteState = state
	}
	m.mu.Unlock()
}

func (m *AccountManager) SetRoleSlots(aid []byte, slots []int64) {
	m.mu.Lock()
	if s := m.byID[string(aid)]; s != nil {
		s.RoleSlots = append([]int64(nil), slots...)
	}
	m.mu.Unlock()
}

func (m *AccountManager) AppendRoleSlot(aid []byte, roleID int64) {
	m.mu.Lock()
	if s := m.byID[string(aid)]; s != nil {
		for _, id := range s.RoleSlots {
			if id == roleID {
				m.mu.Unlock()
				return
			}
		}
		s.RoleSlots = append(s.RoleSlots, roleID)
	}
	m.mu.Unlock()
}

func (m *AccountManager) AttachRole(aid []byte, gateSID uint32, uclientSID uint32, roleID int64) {
	m.mu.Lock()
	if s := m.byID[string(aid)]; s != nil && s.GateSID == gateSID && s.UclientSid == uclientSID {
		s.RoleID = roleID
	}
	m.mu.Unlock()
}

func (m *AccountManager) RemoveIfMatch(aid []byte, gateSID, uclientSID uint32) (*AccountSession, bool) {
	key := string(aid)
	m.mu.Lock()
	s := m.byID[key]
	if s != nil && s.GateSID == gateSID && s.UclientSid == uclientSID {
		delete(m.byID, key)
		m.mu.Unlock()
		m.erased(s)
		return s, true
	}
	m.mu.Unlock()
	return nil, false
}

func (m *AccountManager) PopByGateSID(gateSID uint32) []*AccountSession {
	m.mu.Lock()
	var removed []*AccountSession
	for k, s := range m.byID {
		if s.GateSID == gateSID {
			removed = append(removed, s)
			delete(m.byID, k)
		}
	}
	m.mu.Unlock()
	m.erased(removed...)
	return removed
}

// RoleInfoManager manages cached role profiles, pending logins, and online roles.
type RoleInfoManager struct {
	mu      sync.RWMutex
	cached  map[int64]*CachedRole
	online  map[int64]*OnlineRole
	pending map[int64]*PendingLogin
}

func newRoleInfoManager() *RoleInfoManager {
	return &RoleInfoManager{
		cached:  make(map[int64]*CachedRole),
		online:  make(map[int64]*OnlineRole),
		pending: make(map[int64]*PendingLogin),
	}
}

func (r *RoleInfoManager) SetCached(roleID int64, info uproto.NetRoleInfo, friends uproto.FriendList, mb uproto.MessageBoard, aid []byte) {
	r.mu.Lock()
	cp := &CachedRole{
		Info:         info,
		Friends:      friends,
		MessageBoard: mb,
		AccountID:    bytes.Clone(aid),
	}
	if prev := r.cached[roleID]; prev != nil {
		if len(cp.AccountID) == 0 {
			cp.AccountID = prev.AccountID
		}
		cp.PvpRecord = prev.PvpRecord
	}
	r.cached[roleID] = cp
	r.mu.Unlock()
}

func cloneFriendList(fl uproto.FriendList) uproto.FriendList {
	out := fl
	if len(fl.Friends) > 0 {
		out.Friends = append([]uproto.FriendInfo(nil), fl.Friends...)
	}
	if len(fl.Tempfriends) > 0 {
		out.Tempfriends = append([]uproto.TempFriendInfo(nil), fl.Tempfriends...)
	}
	if len(fl.Blacklist) > 0 {
		out.Blacklist = append([]uproto.BlackInfo(nil), fl.Blacklist...)
	}
	if len(fl.Enemylist) > 0 {
		out.Enemylist = append([]uproto.EnemyInfo(nil), fl.Enemylist...)
	}
	return out
}

func cloneMessageBoard(mb uproto.MessageBoard) uproto.MessageBoard {
	out := mb
	if len(mb.Messagequeues) > 0 {
		out.Messagequeues = make([]uproto.MessageQueue, len(mb.Messagequeues))
		for i, q := range mb.Messagequeues {
			out.Messagequeues[i] = q
			if len(q.Messages) > 0 {
				out.Messagequeues[i].Messages = append([]uproto.MessageInfo(nil), q.Messages...)
			}
		}
	}
	return out
}

func (r *RoleInfoManager) GetFriendsCopy(roleID int64) (uproto.FriendList, bool) {
	r.mu.RLock()
	c := r.cached[roleID]
	if c == nil {
		r.mu.RUnlock()
		return uproto.FriendList{}, false
	}
	fl := cloneFriendList(c.Friends)
	r.mu.RUnlock()
	return fl, true
}

func (r *RoleInfoManager) UpdateFriends(roleID int64, fn func(*uproto.FriendList)) bool {
	r.mu.Lock()
	c := r.cached[roleID]
	if c == nil {
		r.mu.Unlock()
		return false
	}
	fn(&c.Friends)
	r.mu.Unlock()
	return true
}

func (r *RoleInfoManager) GetMessageBoardCopy(roleID int64) (uproto.MessageBoard, bool) {
	r.mu.RLock()
	c := r.cached[roleID]
	if c == nil {
		r.mu.RUnlock()
		return uproto.MessageBoard{}, false
	}
	mb := cloneMessageBoard(c.MessageBoard)
	r.mu.RUnlock()
	return mb, true
}

func (r *RoleInfoManager) UpdateMessageBoard(roleID int64, fn func(*uproto.MessageBoard)) bool {
	r.mu.Lock()
	c := r.cached[roleID]
	if c == nil {
		r.mu.Unlock()
		return false
	}
	fn(&c.MessageBoard)
	r.mu.Unlock()
	return true
}

func (r *RoleInfoManager) AllOnline() []*OnlineRole {
	r.mu.RLock()
	out := make([]*OnlineRole, 0, len(r.online))
	for _, o := range r.online {
		out = append(out, o)
	}
	r.mu.RUnlock()
	return out
}

func (r *RoleInfoManager) UpdatePvpRecord(roleID int64, rec uproto.PlayerPvpLadderRecord) {
	r.mu.Lock()
	if c := r.cached[roleID]; c != nil {
		c.PvpRecord = rec
	}
	r.mu.Unlock()
}

func (r *RoleInfoManager) GetCached(roleID int64) (*CachedRole, bool) {
	r.mu.RLock()
	c, ok := r.cached[roleID]
	r.mu.RUnlock()
	return c, ok
}

func (r *RoleInfoManager) UpdateGameConfig(roleID int64, cfg []byte) {
	r.mu.Lock()
	if c := r.cached[roleID]; c != nil {
		c.Info.GameConfig = bytes.Clone(cfg)
	}
	r.mu.Unlock()
}

func (r *RoleInfoManager) UpdateDeleteState(roleID int64, status int8, delTime int32) {
	r.mu.Lock()
	if c := r.cached[roleID]; c != nil {
		c.Info.Status = status
		c.Info.DeleteTime = delTime
	}
	r.mu.Unlock()
}

func (r *RoleInfoManager) SetLeague(roleID, leagueID int64, caste uint8) {
	r.mu.Lock()
	if c := r.cached[roleID]; c != nil {
		c.Info.LeagueId = leagueID
		c.Info.LeagueCaste = caste
	}
	r.mu.Unlock()
}

// SetAuctionBarUnlocked updates the cached unlocked extra auction slot count.
func (r *RoleInfoManager) SetAuctionBarUnlocked(roleID int64, bars uint8) {
	r.mu.Lock()
	if c := r.cached[roleID]; c != nil {
		c.Info.AuctionBarUnlocked = bars
	}
	r.mu.Unlock()
}

// SetMarryInfo updates the cached MarryId and SpouseId for roleID.
func (r *RoleInfoManager) SetMarryInfo(roleID, marryID, spouseID int64) {
	r.mu.Lock()
	if c := r.cached[roleID]; c != nil {
		c.Info.MarryId = marryID
		c.Info.SpouseId = spouseID
	}
	r.mu.Unlock()
}

func (r *RoleInfoManager) SetPending(pl *PendingLogin) {
	r.mu.Lock()
	r.pending[pl.RoleID] = pl
	r.mu.Unlock()
}

func (r *RoleInfoManager) PopPending(roleID int64) (*PendingLogin, bool) {
	r.mu.Lock()
	p, ok := r.pending[roleID]
	if ok {
		delete(r.pending, roleID)
	}
	r.mu.Unlock()
	return p, ok
}

// PeekPending returns the pending login of a role without removing it.
func (r *RoleInfoManager) PeekPending(roleID int64) (*PendingLogin, bool) {
	r.mu.Lock()
	p, ok := r.pending[roleID]
	r.mu.Unlock()
	return p, ok
}

// RemoveOnlineIf removes the online role only when remove(o) reports true.
// remove runs under the role lock and must not call back into RoleInfoManager
// methods that take r.mu.
func (r *RoleInfoManager) RemoveOnlineIf(roleID int64, remove func(o *OnlineRole) bool) (*OnlineRole, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o := r.online[roleID]
	if o == nil || !remove(o) {
		return nil, false
	}
	delete(r.online, roleID)
	return o, true
}

// SetReturnStatus updates the debug return-player status on an online role.
func (r *RoleInfoManager) SetReturnStatus(roleID int64, status int32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	o := r.online[roleID]
	if o == nil {
		return false
	}
	o.ReturnStatus = status
	return true
}

// GetReturnStatus returns the debug return-player status for an online role.
func (r *RoleInfoManager) GetReturnStatus(roleID int64) (int32, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	o := r.online[roleID]
	if o == nil {
		return 0, false
	}
	return o.ReturnStatus, true
}

func (r *RoleInfoManager) SetOnline(o *OnlineRole) {
	r.mu.Lock()
	r.online[o.RoleID] = o
	r.mu.Unlock()
}

func (r *RoleInfoManager) GetOnline(roleID int64) (*OnlineRole, bool) {
	r.mu.RLock()
	o, ok := r.online[roleID]
	r.mu.RUnlock()
	return o, ok
}

func (r *RoleInfoManager) TakeCentralTeamID(roleID int64) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	o := r.online[roleID]
	if o == nil || o.CentralTeamID <= 0 {
		return 0
	}
	tid := o.CentralTeamID
	o.CentralTeamID = 0
	return tid
}

func (r *RoleInfoManager) FindOnlineByName(name []byte) (*OnlineRole, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, o := range r.online {
		if bytes.Equal(o.Name, name) {
			return o, true
		}
	}
	return nil, false
}

func (r *RoleInfoManager) FindOnlineByAccount(aid []byte) (*OnlineRole, bool) {
	key := string(aid)
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, o := range r.online {
		if o.AccountKey == key {
			return o, true
		}
	}
	return nil, false
}

func (r *RoleInfoManager) UpdateOnlineLine(roleID, lineID int64) {
	r.mu.Lock()
	if o := r.online[roleID]; o != nil {
		o.LineID = int32(lineID)
	}
	r.mu.Unlock()
}

func (r *RoleInfoManager) OnRenameRole(roleID int64, newName []byte, renameTime uint16) {
	r.mu.Lock()
	if o := r.online[roleID]; o != nil {
		o.Name = bytes.Clone(newName)
	}
	if c := r.cached[roleID]; c != nil {
		c.Info.Name = bytes.Clone(newName)
		c.Info.RenameTime = renameTime
	}
	r.mu.Unlock()
}

func (r *RoleInfoManager) SetOldPos(roleID int64, pos oldPosInfo, instID uint32) {
	r.mu.Lock()
	if o := r.online[roleID]; o != nil {
		if pos.valid {
			o.OldPos = pos
		}
		o.CurInstanceID = instID
	}
	r.mu.Unlock()
}

func (r *RoleInfoManager) SetCurInstanceID(roleID int64, instID uint32) {
	r.mu.Lock()
	if o := r.online[roleID]; o != nil {
		o.CurInstanceID = instID
	}
	r.mu.Unlock()
}

func (r *RoleInfoManager) ClearOldPos(roleID int64) {
	r.mu.Lock()
	if o := r.online[roleID]; o != nil {
		o.OldPos = oldPosInfo{}
		o.CurInstanceID = 0
	}
	r.mu.Unlock()
}

func (r *RoleInfoManager) GetOldPos(roleID int64) (oldPosInfo, bool) {
	r.mu.RLock()
	var pos oldPosInfo
	var ok bool
	if o := r.online[roleID]; o != nil && o.OldPos.valid {
		pos = o.OldPos
		ok = true
	}
	r.mu.RUnlock()
	return pos, ok
}

func (r *RoleInfoManager) RemoveOnline(roleID int64) (*OnlineRole, bool) {
	r.mu.Lock()
	o, ok := r.online[roleID]
	if ok {
		delete(r.online, roleID)
	}
	r.mu.Unlock()
	return o, ok
}

func (r *RoleInfoManager) OnlineCount() int32 {
	r.mu.RLock()
	n := int32(len(r.online))
	r.mu.RUnlock()
	return n
}

func (r *RoleInfoManager) PopOnlineByGateSID(gateSID uint32) []*OnlineRole {
	r.mu.Lock()
	var removed []*OnlineRole
	for id, o := range r.online {
		if o.GateSID == gateSID {
			removed = append(removed, o)
			delete(r.online, id)
		}
	}
	for id, pl := range r.pending {
		if pl.GateSID == gateSID {
			delete(r.pending, id)
		}
	}
	r.mu.Unlock()
	return removed
}

func (r *RoleInfoManager) PopOnlineByLine(lineID int32) []*OnlineRole {
	r.mu.Lock()
	var removed []*OnlineRole
	for id, o := range r.online {
		if o.LineID == lineID {
			removed = append(removed, o)
			delete(r.online, id)
		}
	}
	for id, pl := range r.pending {
		if pl.LineID == lineID {
			delete(r.pending, id)
		}
	}
	r.mu.Unlock()
	return removed
}

func (s *Server) broadcastOnlineNum() {
	n := s.roles.OnlineCount()
	s.lines.BroadcastProto(uproto.TypePlayerOnlineNumNotify, &uproto.PlayerOnlineNumNotify{OnlineNumber: n}, 0)
	s.broadcastStatus() // server load + status log (server_status.go)
}

// --- Auth RPCs from Gate ---

func (s *Server) handleCommonAuth(p *PeerConn, xid uint32, body []byte) {
	var req uproto.CommonAuthReq
	if err := decodeProto(body, &req); err != nil {
		s.authFail.Add(1)
		_ = p.SendRPCResponse(uproto.TypeCommonAuth, xid, &uproto.CommonAuthRes{Retcode: -1})
		return
	}
	if !s.cfg.ChannelAllowed(req.ChannelID) {
		s.authFail.Add(1)
		log.Printf("ctrl[auth] CommonAuth rejected channel=%d uid=%q", req.ChannelID, printableSafe(req.UID))
		_ = p.SendRPCResponse(uproto.TypeCommonAuth, xid, &uproto.CommonAuthRes{Retcode: -1})
		return
	}
	allow, _ := s.auth.VerifyCommonAuth(req.UID, req.Token, time.Now())
	if !allow {
		s.authFail.Add(1)
		_ = p.SendRPCResponse(uproto.TypeCommonAuth, xid, &uproto.CommonAuthRes{Retcode: -1})
		return
	}
	s.authOK.Add(1)
	_ = p.SendRPCResponse(uproto.TypeCommonAuth, xid, &uproto.CommonAuthRes{
		Retcode:   0,
		Accountid: req.UID,
	})
}

func (s *Server) handleMatrixPasswd(p *PeerConn, xid uint32, body []byte) {
	var req uproto.MatrixPasswdReq
	if err := decodeProto(body, &req); err != nil {
		s.authFail.Add(1)
		_ = p.SendRPCResponse(uproto.TypeMatrixPasswd, xid, &uproto.MatrixPasswdRes{Retcode: -1})
		return
	}
	if !s.auth.AllowMatrix() {
		s.authFail.Add(1)
		log.Printf("ctrl[auth] MatrixPasswd rejected (allow_matrix=0) name=%q", printableSafe(req.Accountname))
		_ = p.SendRPCResponse(uproto.TypeMatrixPasswd, xid, &uproto.MatrixPasswdRes{Retcode: -1})
		return
	}
	s.authOK.Add(1)
	_ = p.SendRPCResponse(uproto.TypeMatrixPasswd, xid, &uproto.MatrixPasswdRes{
		Retcode:   0,
		Accountid: req.Accountname,
	})
}

func (s *Server) handleAccountLogin(p *PeerConn, xid uint32, body []byte) {
	var req uproto.AccountLoginReq
	if err := decodeProto(body, &req); err != nil {
		_ = p.SendRPCResponse(uproto.TypeAccountLogin, xid, &uproto.AccountLoginRes{Retcode: -1})
		return
	}
	if !s.cfg.ChannelAllowed(req.ChannelID) {
		_ = p.SendRPCResponse(uproto.TypeAccountLogin, xid, &uproto.AccountLoginRes{Retcode: -1})
		return
	}
	if s.loginClosedGlobal() { // iweb_ext2.go: ShutDownServer countdown
		_ = p.SendRPCResponse(uproto.TypeAccountLogin, xid, &uproto.AccountLoginRes{Retcode: loginRetGlobalForbid})
		return
	}
	s.hestiaRememberProvider(req.Accountid, req.ProviderKey) // hestia_sdk.go
	if s.acct.IsOfflinePending(req.Accountid, time.Now()) {
		log.Printf("ctrl[auth] AccountLogin rejected (offline pending) account=%q", printableSafe(req.Accountid))
		_ = p.SendRPCResponse(uproto.TypeAccountLogin, xid, &uproto.AccountLoginRes{Retcode: 12})
		return
	}

	sess := &AccountSession{
		AccountID:    bytes.Clone(req.Accountid),
		AccountKey:   string(req.Accountid),
		AccountName:  bytes.Clone(req.Accountname),
		IcryptKey:    bytes.Clone(req.IcryptKey),
		OcryptKey:    bytes.Clone(req.OcryptKey),
		GateSID:      p.sid,
		UclientSid:   req.UclientSid,
		ChannelID:    req.ChannelID,
		LoginIP:      req.LoginIP,
		LoginTime:    int32(time.Now().Unix()),
		SrcClusterID: s.cfg.ClusterID,
		DeviceUniqid: bytes.Clone(req.DeviceUniqid),
	}

	old := s.acct.Put(sess)
	s.autoTradeOnLogin(sess) // forbid_trade_auto.go (GetAccount::CheckAccountForbid)
	if old != nil && !s.cfg.CentralCS && old.RemoteState == 2 && s.cross != nil {
		s.cross.KickRemoteOrUnfreeze(old.AccountID, old.RoleID)
	}
	if old != nil && (old.GateSID != p.sid || old.UclientSid != req.UclientSid) {
		_ = s.gates.SendProtoToGate(old.GateSID, uproto.TypeKickoutAccount, &uproto.KickoutAccount{
			Accountid:  old.AccountID,
			UclientSid: old.UclientSid,
			Cause:      kickCauseOtherDevice,
		})
		if old.RoleID > 0 {
			if online, ok := s.roles.RemoveOnlineIf(old.RoleID, func(o *OnlineRole) bool {
				return o.GateSID == old.GateSID && o.UclientSid == old.UclientSid
			}); ok {
				s.finalizeRoleOffline(online, kickCauseOtherDevice, true)
			}
		}
	}

	_ = p.SendRPCResponse(uproto.TypeAccountLogin, xid, &uproto.AccountLoginRes{
		Retcode: 0,
		IsGM:    sess.IsGM,
	})
	_ = p.SendProto(uproto.TypeOnlineAnnounce, &uproto.OnlineAnnounce{
		Accountid:  req.Accountid,
		UclientSid: req.UclientSid,
		ClusterID:  s.cfg.ClusterID,
	})
}

func (s *Server) handleGetLinePlayerLimit(p *PeerConn, xid uint32, body []byte) {
	var req uproto.GetLinePlayerLimitReq
	if err := decodeProto(body, &req); err == nil && req.GateID > 0 {
		s.gates.BindGateID(req.GateID, p.sid)
	}
	_ = p.SendRPCResponse(uproto.TypeGetLinePlayerLimit, xid, &uproto.GetLinePlayerLimitRes{
		Limits: s.lines.Limits(),
	})
}

// --- Role list & CRUD ---

func (s *Server) handleRoleList(p *PeerConn, body []byte) {
	var req uproto.RoleList
	if err := decodeProto(body, &req); err != nil {
		return
	}

	var slots []int64
	startIdx := int(req.Handle) + 1
	if req.Handle == -1 {
		startIdx = 0
		resBytes, err := s.db.CallRPCSync(uproto.TypeGetAccount, &uproto.GetAccountReq{
			Key: uproto.AccountID{Id: req.Accountid},
		}, 10*time.Second)
		if err == nil {
			var accRes uproto.GetAccountRes
			if decodeProto(resBytes, &accRes) == nil && accRes.Retcode == uproto.ErrSuccess {
				slots = accRes.Value.Rolelist
			}
		}
		s.acct.SetRoleSlots(req.Accountid, slots)
	} else {
		if sess := s.acct.Get(req.Accountid); sess != nil {
			slots = sess.RoleSlots
		}
		if len(slots) == 0 {
			resBytes, err := s.db.CallRPCSync(uproto.TypeGetAccount, &uproto.GetAccountReq{
				Key: uproto.AccountID{Id: req.Accountid},
			}, 10*time.Second)
			if err == nil {
				var accRes uproto.GetAccountRes
				if decodeProto(resBytes, &accRes) == nil && accRes.Retcode == uproto.ErrSuccess {
					slots = accRes.Value.Rolelist
					s.acct.SetRoleSlots(req.Accountid, slots)
				}
			}
		}
	}

	for idx := startIdx; idx < len(slots); idx++ {
		rid := slots[idx]
		if rid <= 0 {
			continue
		}
		resBytes, err := s.db.CallRPCSync(uproto.TypeGetRoleInfo, &uproto.RoleId{Id: rid}, 10*time.Second)
		if err != nil {
			continue
		}
		var infoRes uproto.GetRoleInfoRes
		if decodeProto(resBytes, &infoRes) != nil || infoRes.Retcode != uproto.ErrSuccess {
			continue
		}
		if uint8(infoRes.Value.Status)&uproto.BaseStatusDeleted != 0 {
			go s.deleteRoleFinal(rid) // background_ext.go (GetRoleInfo::HandleRoleList -> DBDeleteRole)
			continue
		}
		s.roles.SetCached(rid, infoRes.Value, infoRes.Friends, infoRes.MessageBoard, req.Accountid)
		s.roles.UpdatePvpRecord(rid, infoRes.PvpladderRecord)
		_ = p.SendProto(uproto.TypeRoleListRe, &uproto.RoleListRe{
			Result:     uproto.ErrSuccess,
			Handle:     int32(idx),
			Accountid:  req.Accountid,
			UclientSid: req.UclientSid,
			Roleinfo:   infoRes.Value,
		})
		return
	}

	_ = p.SendProto(uproto.TypeRoleListRe, &uproto.RoleListRe{
		Result:     uproto.ErrSuccess,
		Handle:     -1,
		Accountid:  req.Accountid,
		UclientSid: req.UclientSid,
	})
}

func (s *Server) handleCreateRole(p *PeerConn, body []byte) {
	var msg uproto.CreateRoleMsg
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	sess := s.acct.Get(msg.Accountid)
	var chID int32
	var dev []byte
	if sess != nil {
		chID = sess.ChannelID
		dev = sess.DeviceUniqid
	}
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBCreateRole, &uproto.DBCreateRoleReq{
		Accountid:    msg.Accountid,
		UclientId:    int32(msg.UclientSid),
		ChannelId:    chID,
		DeviceUniqid: dev,
		Roleinfo:     msg.Roleinfo,
	}, 10*time.Second)
	if err != nil {
		_ = p.SendProto(uproto.TypeCreateRoleRe, &uproto.CreateRoleReFull{
			Result:     uproto.ErrCommunication,
			UclientSid: msg.UclientSid,
		})
		return
	}
	var dbRes uproto.DBCreateRoleRes
	if decodeProto(resBytes, &dbRes) != nil {
		_ = p.SendProto(uproto.TypeCreateRoleRe, &uproto.CreateRoleReFull{
			Result:     uproto.ErrDBDecode,
			UclientSid: msg.UclientSid,
		})
		return
	}
	if dbRes.Retcode == uproto.ErrSuccess {
		s.roles.SetCached(dbRes.Roleid, dbRes.Roleinfo, uproto.FriendList{}, uproto.MessageBoard{}, msg.Accountid)
		s.acct.AppendRoleSlot(msg.Accountid, dbRes.Roleid)
		go s.hestiaSyncRole(dbRes.Roleid, hestiaOptCreate) // hestia_sdk.go
	}
	_ = p.SendProto(uproto.TypeCreateRoleRe, &uproto.CreateRoleReFull{
		Result:     dbRes.Retcode,
		Roleid:     dbRes.Roleid,
		UclientSid: msg.UclientSid,
		Roleinfo:   dbRes.Roleinfo,
	})
}

func (s *Server) handleDeleteRole(p *PeerConn, body []byte) {
	var msg uproto.DeleteRole
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBMarkRoleToDel, &uproto.RoleId{Id: msg.Roleid}, 10*time.Second)
	if err != nil {
		_ = p.SendProto(uproto.TypeDeleteRoleRe, &uproto.DeleteRoleRe{
			Result:     uproto.ErrCommunication,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
		})
		return
	}
	var dbRes uproto.DBMarkRoleToDelRes
	if decodeProto(resBytes, &dbRes) != nil {
		_ = p.SendProto(uproto.TypeDeleteRoleRe, &uproto.DeleteRoleRe{
			Result:     uproto.ErrDBDecode,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
		})
		return
	}
	if dbRes.Retcode == uproto.ErrSuccess {
		s.roles.UpdateDeleteState(msg.Roleid, int8(uproto.BaseStatusDeleting), dbRes.DeleteTime)
	}
	_ = p.SendProto(uproto.TypeDeleteRoleRe, &uproto.DeleteRoleRe{
		Result:     dbRes.Retcode,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		DeleteTime: dbRes.DeleteTime,
	})
}

func (s *Server) handleUndoDeleteRole(p *PeerConn, body []byte) {
	var msg uproto.UndoDeleteRole
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBUndoDeleteRole, &uproto.RoleId{Id: msg.Roleid}, 10*time.Second)
	if err != nil {
		_ = p.SendProto(uproto.TypeUndoDeleteRoleRe, &uproto.UndoDeleteRoleRe{
			Result:     uproto.ErrCommunication,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
		})
		return
	}
	var dbRes uproto.RpcRetcode
	if decodeProto(resBytes, &dbRes) != nil {
		_ = p.SendProto(uproto.TypeUndoDeleteRoleRe, &uproto.UndoDeleteRoleRe{
			Result:     uproto.ErrDBDecode,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
		})
		return
	}
	if dbRes.Retcode == uproto.ErrSuccess {
		s.roles.UpdateDeleteState(msg.Roleid, int8(uproto.BaseStatusDefault), 0)
	}
	_ = p.SendProto(uproto.TypeUndoDeleteRoleRe, &uproto.UndoDeleteRoleRe{
		Result:     dbRes.Retcode,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	})
}

// --- World entry / login / logout / status ---

func (s *Server) ensureCachedRole(roleID int64) *CachedRole {
	if c, ok := s.roles.GetCached(roleID); ok {
		return c
	}
	resBytes, err := s.db.CallRPCSync(uproto.TypeGetRoleInfo, &uproto.RoleId{Id: roleID}, 10*time.Second)
	if err != nil {
		return nil
	}
	var infoRes uproto.GetRoleInfoRes
	if decodeProto(resBytes, &infoRes) != nil || infoRes.Retcode != uproto.ErrSuccess {
		return nil
	}
	s.roles.SetCached(roleID, infoRes.Value, infoRes.Friends, infoRes.MessageBoard, nil)
	s.roles.UpdatePvpRecord(roleID, infoRes.PvpladderRecord)
	c, _ := s.roles.GetCached(roleID)
	return c
}

func (s *Server) handlePlayerLogin(p *PeerConn, body []byte) {
	var msg uproto.PlayerLogin
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	s.gates.BindGateID(msg.GateID, p.sid)

	c := s.ensureCachedRole(msg.Roleid)
	var aid []byte
	if c != nil {
		aid = c.AccountID
		if msg.WorldTid == 0 {
			msg.WorldTid = c.Info.WorldTid
			msg.X = c.Info.Posx
			msg.Y = c.Info.Posy
			msg.Z = c.Info.Posz
		}
	}
	var sess *AccountSession
	if len(aid) > 0 {
		sess = s.acct.Get(aid)
	}
	if sess == nil {
		sess = s.acct.FindByRoleID(msg.Roleid)
		if sess != nil && len(aid) == 0 {
			aid = bytes.Clone(sess.AccountID)
		}
	}
	if len(aid) > 0 && s.acct.IsOfflinePending(aid, time.Now()) {
		if !s.acct.WaitOfflineClear(aid, 5*time.Second) {
			log.Printf("ctrl[login] PlayerLogin role=%d refused: previous offline still pending", msg.Roleid)
			_ = p.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
				Result:     12,
				Roleid:     msg.Roleid,
				UclientSid: msg.UclientSid,
				GateID:     msg.GateID,
			})
			return
		}
	}

	// Login ban (type 100) of the role or of its account (IWEB AddForbidAccount):
	// tell the client why and close the session.
	var forbids []uproto.RoleForbid
	if c != nil {
		forbids = append(forbids, c.Info.Forbid...)
	}
	forbids = append(forbids, s.accountForbidList(aid)...)
	if len(forbids) > 0 {
		if f, banned := activeForbid(forbids, ForbidLogin, time.Now().Unix()); banned {
			log.Printf("ctrl[login] role=%d refused: login ban, %ds left", msg.Roleid, f.Time)
			_ = p.SendProto(uproto.TypeAnnounceForbidInfo, &uproto.AnnounceForbidInfo{
				AccountID:  aid,
				UclientSid: msg.UclientSid,
				Forbid:     f,
				Disconnect: 1,
			})
			return
		}
	}

	lineID := msg.LineID
	if lineID <= 0 && len(s.cfg.DefaultLoginLines) > 0 {
		lineID = s.lines.PickLoginLine(0, s.cfg.DefaultLoginLines)
	}
	if lineID <= 0 && msg.WorldTid > 0 {
		lineID = s.worlds.ChooseLine(s.lines, msg.WorldTid, 0, 0, false)
	}
	if lineID <= 0 || !s.lines.HasLine(lineID) {
		lineID = s.lines.PickLoginLine(msg.LineID, s.cfg.DefaultLoginLines)
	}
	if lineID <= 0 {
		_ = p.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
			Result:     -1,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
			GateID:     msg.GateID,
		})
		return
	}

	var srcCluster int32
	if sess != nil {
		srcCluster = sess.SrcClusterID
		if msg.Flag == 0 && sess.CrossFlag != 0 {
			msg.Flag = sess.CrossFlag
		}
		if msg.ChannelID == 0 && sess.ChannelID != 0 {
			msg.ChannelID = sess.ChannelID
		}
		if msg.LoginIP == 0 && sess.LoginIP != 0 {
			msg.LoginIP = sess.LoginIP
		}
		s.acct.SetLoginExtras(sess.AccountID, msg.ChannelName, msg.DeviceModel, msg.Auth, msg.ExtraInfo)
	}

	var centralTeamID int64
	if s.cfg.CentralCS && (msg.Flag == 1 || msg.Flag == 3) {
		rt, state := s.lookupCentralLoginRoute(msg.Roleid)
		switch state {
		case routeFound:
			lineID = rt.LineID
			msg.LoginType = rt.LoginType
			msg.WorldTid = int32(rt.InstID)
			centralTeamID = rt.TeamID
			if centralTeamID > 0 {
				msg.TeamID = centralTeamID
			}
		default:
			s.campInstDecRole(msg.Roleid)
			if srcCluster > 0 && len(aid) > 0 {
				s.sendToClusterOrCross(srcCluster, uproto.TypeRemoteLoginQuery, &uproto.RemoteLoginQuery{
					Retcode:   28,
					Roleid:    msg.Roleid,
					Accountid: aid,
					Flag:      msg.Flag,
				})
			}
			_ = p.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
				Result:     28,
				Roleid:     msg.Roleid,
				UclientSid: msg.UclientSid,
				GateID:     msg.GateID,
			})
			return
		}
	}
	if msg.TeamID == 0 && s.teams != nil {
		msg.TeamID = s.teams.TeamIDOf(msg.Roleid)
	}
	if line := s.resumeInstanceLogin(&msg); line > 0 { // instance_resume.go
		lineID = line
	}

	s.roles.SetPending(&PendingLogin{
		RoleID:        msg.Roleid,
		AccountID:     aid,
		GateSID:       p.sid,
		GateID:        msg.GateID,
		UclientSid:    msg.UclientSid,
		LineID:        lineID,
		Flag:          msg.Flag,
		SrcClusterID:  srcCluster,
		CentralTeamID: centralTeamID,
	})

	msg.LineID = lineID
	if !s.lines.SendProtoToLine(lineID, uproto.TypePlayerLogin, &msg) {
		s.roles.PopPending(msg.Roleid)
		if s.cfg.CentralCS && msg.LoginType == loginTypeCamp {
			s.campInstDecRole(msg.Roleid)
		}
		_ = p.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
			Result:     -1,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
			GateID:     msg.GateID,
		})
		return
	}
	go s.hestiaSyncRole(msg.Roleid, hestiaOptLogin) // hestia_sdk.go
}

func (s *Server) handlePlayerReLogin(p *PeerConn, body []byte) {
	var msg uproto.PlayerReLogin
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	s.gates.BindGateID(msg.GateID, p.sid)

	lineID := s.lines.PickLoginLine(msg.LineID, s.cfg.DefaultLoginLines)
	if lineID <= 0 {
		_ = p.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
			Result:     -1,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
			GateID:     msg.GateID,
		})
		return
	}

	var aid []byte
	if c := s.ensureCachedRole(msg.Roleid); c != nil {
		aid = c.AccountID
	}
	if len(aid) == 0 {
		if sess := s.acct.FindByRoleID(msg.Roleid); sess != nil {
			aid = bytes.Clone(sess.AccountID)
		}
	}
	if len(aid) > 0 && s.acct.IsOfflinePending(aid, time.Now()) {
		if !s.acct.WaitOfflineClear(aid, 5*time.Second) {
			log.Printf("ctrl[login] PlayerReLogin role=%d refused: previous offline still pending", msg.Roleid)
			_ = p.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
				Result:     12,
				Roleid:     msg.Roleid,
				UclientSid: msg.UclientSid,
				GateID:     msg.GateID,
			})
			return
		}
	}
	s.roles.SetPending(&PendingLogin{
		RoleID:     msg.Roleid,
		AccountID:  aid,
		GateSID:    p.sid,
		GateID:     msg.GateID,
		UclientSid: msg.UclientSid,
		LineID:     lineID,
	})

	msg.LineID = lineID
	if online, ok := s.roles.GetOnline(msg.Roleid); ok && online.LineID > 0 {
		var worldTid int32
		if c, ok := s.roles.GetCached(msg.Roleid); ok {
			worldTid = c.Info.WorldTid
		}
		if !s.lines.SendProtoToLine(online.LineID, uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
			LineID:     lineID,
			WorldTid:   worldTid,
			Reason:     0,
		}) {
			s.roles.PopPending(msg.Roleid)
			_ = p.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
				Result:     -1,
				Roleid:     msg.Roleid,
				UclientSid: msg.UclientSid,
				GateID:     msg.GateID,
			})
		}
		return
	}
	if !s.lines.SendProtoToLine(lineID, uproto.TypePlayerLogin, &uproto.PlayerLogin{
		Roleid:     msg.Roleid,
		LineID:     lineID,
		GateID:     msg.GateID,
		UclientSid: msg.UclientSid,
	}) {
		s.roles.PopPending(msg.Roleid)
		_ = p.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
			Result:     -1,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
			GateID:     msg.GateID,
		})
	}
}

func (s *Server) handlePlayerLoginRe(_ *PeerConn, lineID int32, body []byte) {
	var msg uproto.PlayerLoginRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	pend, hasPend := s.roles.PopPending(msg.Roleid)
	var gateSID uint32
	var gateID = msg.GateID
	var aid []byte
	if hasPend {
		gateSID = pend.GateSID
		if gateID <= 0 {
			gateID = pend.GateID
		}
		aid = pend.AccountID
	} else if gp := s.gates.GetByGateID(msg.GateID); gp != nil {
		gateSID = gp.sid
	}

	useLine := msg.SrcLineID
	if useLine <= 0 && lineID > 0 {
		useLine = lineID
	}
	msg.SrcLineID = useLine
	if len(aid) == 0 {
		if c, ok := s.roles.GetCached(msg.Roleid); ok {
			aid = c.AccountID
		}
	}

	if msg.Result != 0 {
		log.Printf("ctrl[login] PlayerLoginRe failed role=%d result=%d line=%d switch=%v",
			msg.Roleid, msg.Result, useLine, hasPend && pend.IsSwitch)
		if s.cfg.CentralCS && (!hasPend || !pend.IsSwitch) {
			s.campInstDecRole(msg.Roleid)
		}
	}

	if hasPend && pend.IsSwitch {
		if msg.Result == 0 {
			if pend.OldLineID > 0 && pend.OldLineID != useLine {
				s.lines.AddPlayer(pend.OldLineID, -1)
				s.lines.AddPlayer(useLine, 1)
			}
			s.roles.mu.Lock()
			if o := s.roles.online[msg.Roleid]; o != nil {
				o.LineID = useLine
				o.Level = msg.Level
				o.VipLevel = msg.VipLevel
				o.Gender = msg.Gender
				o.Prof = msg.Prof
			}
			s.roles.mu.Unlock()
			s.broadcastOnlineNum()
			if s.teams != nil {
				s.teams.OnRoleLineChanged(msg.Roleid, useLine)
			}
		}
		re := &uproto.PlayerChangeLineRe{
			Retcode:    msg.Result,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
			LineID:     useLine,
			WorldPos:   uproto.UCoordinate{X: msg.X, Y: msg.Y, Z: msg.Z},
			WorldTid:   msg.WorldTid,
			Reason:     0,
			AuxData:    nil,
		}
		if gateSID != 0 {
			_ = s.gates.SendProtoToGate(gateSID, uproto.TypePlayerChangeLineRe, re)
		} else if gateID > 0 {
			_ = s.gates.SendProtoToGateID(gateID, uproto.TypePlayerChangeLineRe, re)
		}
		return
	}

	if msg.Result == 0 {
		var name []byte
		if c, ok := s.roles.GetCached(msg.Roleid); ok {
			name = bytes.Clone(c.Info.Name)
		}
		var centralTeamID int64
		if hasPend && pend != nil {
			centralTeamID = pend.CentralTeamID
		}
		s.roles.SetOnline(&OnlineRole{
			RoleID:        msg.Roleid,
			AccountID:     aid,
			AccountKey:    string(aid),
			GateSID:       gateSID,
			GateID:        gateID,
			UclientSid:    msg.UclientSid,
			LineID:        useLine,
			Name:          name,
			Level:         msg.Level,
			VipLevel:      msg.VipLevel,
			Gender:        msg.Gender,
			Prof:          msg.Prof,
			CentralTeamID: centralTeamID,
		})
		s.acct.AttachRole(aid, gateSID, msg.UclientSid, msg.Roleid)
		if sess := s.acct.Get(aid); sess != nil {
			s.acct.mu.Lock()
			sess.CrossFlag = 0
			s.acct.mu.Unlock()
		}
		if s.cfg.CentralCS && hasPend && (pend.Flag == 1 || pend.Flag == 3) && pend.SrcClusterID > 0 {
			s.sendToClusterOrCross(pend.SrcClusterID, uproto.TypeRemoteLoginQuery, &uproto.RemoteLoginQuery{
				Retcode:   0,
				Roleid:    msg.Roleid,
				Accountid: aid,
				Flag:      pend.Flag,
			})
		}
		s.lines.AddPlayer(useLine, 1)
		s.broadcastOnlineNum()
		if s.camp != nil {
			s.camp.DoCampSync(msg.Roleid)
		}
	} else if s.cfg.CentralCS && hasPend && (pend.Flag == 1 || pend.Flag == 3) && pend.SrcClusterID > 0 {
		s.sendToClusterOrCross(pend.SrcClusterID, uproto.TypeRemoteLoginQuery, &uproto.RemoteLoginQuery{
			Retcode:   msg.Result,
			Roleid:    msg.Roleid,
			Accountid: aid,
			Flag:      pend.Flag,
		})
	}

	if gateSID != 0 {
		_ = s.gates.SendProtoToGate(gateSID, uproto.TypePlayerLoginRe, &msg)
	} else if gateID > 0 {
		_ = s.gates.SendProtoToGateID(gateID, uproto.TypePlayerLoginRe, &msg)
	}
}

func (s *Server) handleEnterWorld(p *PeerConn, body []byte) {
	var msg uproto.EnterWorld
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	s.gates.BindGateID(msg.GateID, p.sid)

	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return
	}
	if c, hasC := s.roles.GetCached(msg.Roleid); hasC && c.Info.RenameTime == 0 {
		go s.sendRandomRoleNames(p, online.Gender, msg.UclientSid)
	}
	_ = s.lines.SendProtoToLine(online.LineID, uproto.TypeSetOfflineTime, &uproto.SetOfflineTime{
		Roleid: msg.Roleid,
		Time:   0,
	})
	_ = s.lines.SendProtoToLine(online.LineID, uproto.TypeEnterWorldEx, &msg)
	// Chat ban (type 101) goes to the gate, which drops the player's chat until it ends.
	talk, _ := activeForbid(s.roleForbidList(msg.Roleid), ForbidTalk, time.Now().Unix())
	_ = p.SendProto(uproto.TypePlayerStatusNotify, &uproto.PlayerStatusNotify{
		Accountid:  online.AccountID,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
		Flag:       1,
		Forbidchat: talk,
	})
	if s.postOffice != nil {
		go s.postOffice.CheckMailOnLogin(msg.Roleid, p.sid, msg.UclientSid)
	}
	go s.onRoleLeagueOnline(msg.Roleid)
	if s.teams != nil {
		if tid := s.roles.TakeCentralTeamID(msg.Roleid); tid > 0 {
			s.teams.JoinCentralPlatformTeam(tid, online)
		} else {
			s.teams.OnRoleEnterWorld(msg.Roleid)
		}
	}
	if s.social != nil {
		go s.social.OnRoleEnterWorld(msg.Roleid)
	}
	if s.auctions != nil {
		go s.auctions.OnRoleEnterWorld(msg.Roleid)
	}
	if s.couples != nil && !s.cfg.CentralCS {
		go s.couples.OnRoleEnterWorld(msg.Roleid)
	}
}

func (s *Server) finalizeRoleOfflineCore(online *OnlineRole, reason int32, markPending bool) {
	if online == nil {
		return
	}
	aid := online.AccountID
	if len(aid) == 0 {
		if c, ok := s.roles.GetCached(online.RoleID); ok {
			aid = c.AccountID
		}
	}
	s.onRoleLeagueOffline(online.RoleID)
	if s.teams != nil {
		s.teams.OnRoleOffline(online.RoleID)
	}
	if s.platform != nil {
		s.platform.OnPlayerLogout(online.RoleID, aid)
	}
	if s.chaosMaze != nil {
		s.chaosMaze.OnPlayerLogout(online.RoleID)
	}
	if s.cfg.CentralCS {
		s.campInstDecRole(online.RoleID)
		if s.cross != nil {
			s.cross.OnCrossDisconnect(online.RoleID, aid, true)
		}
	}
	s.lines.AddPlayer(online.LineID, -1)
	sent := false
	if online.LineID > 0 {
		sent = s.lines.SendProtoToLine(online.LineID, uproto.TypePlayerOffline, &uproto.PlayerOffline{
			Roleid:     online.RoleID,
			Reason:     reason,
			GateID:     online.GateID,
			UclientSid: online.UclientSid,
		})
	}
	if !sent && s.cross != nil {
		s.cross.onLineSaved(online.RoleID)
	}
	if markPending && sent && len(aid) > 0 {
		s.acct.MarkOfflinePending(aid, online.RoleID, online.LineID, defaultOfflineWaitTTL)
	}
}

func (s *Server) finalizeRoleOffline(online *OnlineRole, reason int32, markPending bool) {
	s.finalizeRoleOfflineCore(online, reason, markPending)
	s.broadcastOnlineNum()
}

func (s *Server) handleStatusAnnounce(p *PeerConn, body []byte) {
	var msg uproto.StatusAnnounce
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.Status != 0 {
		return
	}
	if s.robotKeepOnStatusAnnounce(msg.Accountid, p.sid, msg.UclientSid) { // offline_robot.go
		return
	}
	sess, removed := s.acct.RemoveIfMatch(msg.Accountid, p.sid, msg.UclientSid)
	if !removed || sess == nil || sess.RoleID <= 0 {
		return
	}
	if online, ok := s.roles.RemoveOnlineIf(sess.RoleID, func(o *OnlineRole) bool {
		return o.GateSID == p.sid && o.UclientSid == msg.UclientSid
	}); ok {
		s.finalizeRoleOffline(online, 0, true)
	}
}

func (s *Server) handlePlayerLogoutFromGate(p *PeerConn, body []byte) {
	var msg uproto.PlayerLogout
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	s.gates.BindGateID(msg.GateID, p.sid)
	if online, ok := s.roles.RemoveOnlineIf(msg.Roleid, func(o *OnlineRole) bool {
		return o.GateSID == p.sid && o.UclientSid == msg.UclientSid
	}); ok {
		if len(online.AccountID) > 0 {
			s.acct.AttachRole(online.AccountID, online.GateSID, online.UclientSid, 0)
		}
		s.finalizeRoleOffline(online, 0, true)
		return
	}
	if _, stillOnline := s.roles.GetOnline(msg.Roleid); !stillOnline {
		_ = p.SendFrame(uproto.TypePlayerLogout, body)
	}
}

func (s *Server) handleSyncRoleData(body []byte) {
	var msg uproto.SyncRoleData
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if s.platform != nil {
		s.platform.arenaOnSyncRoleData(msg.Roleid, msg.WorldType) // platform_arena.go
	}
	s.autoTradeOnSyncRoleData(&msg) // forbid_trade_auto.go (same-IP trade ban)
	var name []byte
	var gender uint8
	s.roles.mu.Lock()
	if o := s.roles.online[msg.Roleid]; o != nil {
		o.Prof = msg.Prof
		o.Level = msg.Level
		o.VipLevel = msg.VipLevel
		if len(msg.ExtraInfo) > 0 { // {u8 gender, u16 ...}; may change with the profession
			o.Gender = msg.ExtraInfo[0]
		}
		name = bytes.Clone(o.Name)
		gender = o.Gender
	}
	if c := s.roles.cached[msg.Roleid]; c != nil {
		c.Info.Prof = msg.Prof
		c.Info.Branch = msg.Branch
		c.Info.Level = msg.Level
		if len(msg.ExtraInfo) > 0 {
			c.Info.Gender = msg.ExtraInfo[0]
		}
		c.Info.WorldTid = msg.WorldTid
		c.Info.LeagueContribution = msg.Contribution
		c.Info.LeagueContributionTotal = msg.ContributionTotal
		if len(name) == 0 {
			name = bytes.Clone(c.Info.Name)
		}
		gender = c.Info.Gender
	}
	s.roles.mu.Unlock()
	if s.tops != nil {
		s.tops.UpdateRoleMeta(msg.Roleid, name, msg.Prof, gender, msg.VipLevel)
	}
	if s.pvpLadder != nil {
		s.pvpLadder.UpdateRoleMeta(msg.Roleid, name, msg.Prof, gender, msg.VipLevel, 0)
	}
	if s.teams != nil {
		var lid int64
		if c, ok := s.roles.GetCached(msg.Roleid); ok {
			lid = c.Info.LeagueId
		}
		s.teams.OnRoleSyncData(msg.Roleid, msg.Prof, msg.Level, lid)
	}
	s.onExtRoleDataSync(&msg, gender) // managers_ext.go
}

func (s *Server) handlePlayerLogoutFromLine(p *PeerConn, body []byte) {
	var msg uproto.PlayerLogout
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var fromLine int32
	if p != nil {
		fromLine = s.lines.LineIDForPeer(p)
	}
	pend, _ := s.roles.PeekPending(msg.Roleid)
	online, ok := s.roles.RemoveOnlineIf(msg.Roleid, func(o *OnlineRole) bool {
		return !isStaleLineLogout(o, pend, &msg, fromLine)
	})
	if !ok {
		if o, on := s.roles.GetOnline(msg.Roleid); on {
			// The role already lives on another line (finished or running line
			// switch): this logout is the old GS letting the role go. Forwarding
			// it to the gate would drop the client and force a reconnect.
			log.Printf("ctrl[login] ignore stale PlayerLogout role=%d from line=%d (role on line=%d gate=%d usid=%d, msg gate=%d usid=%d)",
				msg.Roleid, fromLine, o.LineID, o.GateID, o.UclientSid, msg.GateID, msg.UclientSid)
			return
		}
	}
	if ok {
		s.onRoleLeagueOffline(msg.Roleid)
		if s.teams != nil {
			// Original: a GS logout keeps the team leader (RoleOffline mode 0);
			// leadership moves only when the account/gate disconnects.
			s.teams.OnRoleOfflineMode(msg.Roleid, TeamOfflineKeepLeader)
		}
		if s.platform != nil {
			s.platform.OnPlayerLogout(msg.Roleid, online.AccountID)
		}
		if s.cfg.CentralCS {
			s.campInstDecRole(msg.Roleid)
			if s.cross != nil {
				s.cross.OnCrossDisconnect(msg.Roleid, online.AccountID, false)
			}
		}
		s.lines.AddPlayer(online.LineID, -1)
		if len(online.AccountID) > 0 {
			s.acct.AttachRole(online.AccountID, online.GateSID, online.UclientSid, 0)
		}
		s.broadcastOnlineNum()
		_ = s.gates.SendToGate(online.GateSID, uproto.TypePlayerLogout, body)
		return
	}
	if msg.GateID > 0 {
		_ = s.gates.SendFrameToGateID(msg.GateID, uproto.TypePlayerLogout, body)
	}
}

// isStaleLineEvent reports an offline/logout/disconnect frame from a GS that
// no longer owns the role: a different line than the role's current one, a line
// switch away from that line in progress, or a gate session that does not
// match (original UserInfo gate/usid check).
func isStaleLineEvent(o *OnlineRole, pend *PendingLogin, gateID int32, uclientSid uint32, fromLine int32) bool {
	if gateID > 0 && o.GateID > 0 && gateID != o.GateID {
		return true
	}
	if uclientSid != 0 && o.UclientSid != 0 && uclientSid != o.UclientSid {
		return true
	}
	if fromLine > 0 && o.LineID > 0 && fromLine != o.LineID {
		return true
	}
	if pend != nil && pend.IsSwitch && fromLine > 0 && pend.LineID != fromLine {
		return true
	}
	return false
}

func isStaleLineLogout(o *OnlineRole, pend *PendingLogin, msg *uproto.PlayerLogout, fromLine int32) bool {
	return isStaleLineEvent(o, pend, msg.GateID, msg.UclientSid, fromLine)
}

func (s *Server) handleDisconnectPlayerFromLine(p *PeerConn, body []byte) {
	var msg uproto.DisconnectPlayer
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var fromLine int32
	if p != nil {
		fromLine = s.lines.LineIDForPeer(p)
	}
	if fromLine <= 0 {
		fromLine = msg.LineID
	}
	pend, _ := s.roles.PeekPending(msg.Roleid)
	online, ok := s.roles.RemoveOnlineIf(msg.Roleid, func(o *OnlineRole) bool {
		return !isStaleLineEvent(o, pend, msg.GateID, msg.UclientSid, fromLine)
	})
	if !ok {
		if o, on := s.roles.GetOnline(msg.Roleid); on {
			log.Printf("ctrl[login] ignore stale DisconnectPlayer role=%d from line=%d (role on line=%d gate=%d usid=%d, msg gate=%d usid=%d)",
				msg.Roleid, fromLine, o.LineID, o.GateID, o.UclientSid, msg.GateID, msg.UclientSid)
			return
		}
	}
	if ok {
		s.onRoleLeagueOffline(msg.Roleid)
		if s.teams != nil {
			s.teams.OnRoleOffline(msg.Roleid)
		}
		if s.platform != nil {
			s.platform.OnPlayerLogout(msg.Roleid, online.AccountID)
		}
		if s.cfg.CentralCS {
			s.campInstDecRole(msg.Roleid)
			if s.cross != nil {
				s.cross.OnCrossDisconnect(msg.Roleid, online.AccountID, false)
			}
		}
		s.lines.AddPlayer(online.LineID, -1)
		if len(online.AccountID) > 0 {
			s.acct.AttachRole(online.AccountID, online.GateSID, online.UclientSid, 0)
		}
		s.broadcastOnlineNum()
		_ = s.gates.SendToGate(online.GateSID, uproto.TypeDisconnectPlayer, body)
		return
	}
	if msg.GateID > 0 {
		_ = s.gates.SendFrameToGateID(msg.GateID, uproto.TypeDisconnectPlayer, body)
	}
}

func (s *Server) handlePlayerStatusSyncFromGate(p *PeerConn, body []byte) {
	var msg uproto.PlayerStatusSync
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	s.gates.BindGateID(msg.GateID, p.sid)
	if s.robotKeepOnStatusSync(msg.Roleid, msg.GateID, msg.UclientSid) { // offline_robot.go
		return
	}
	targetLine := msg.LineID
	if online, ok := s.roles.GetOnline(msg.Roleid); ok && online.LineID > 0 {
		targetLine = online.LineID
	}
	if targetLine > 0 {
		_ = s.lines.SendToLine(targetLine, uproto.TypePlayerStatusSync, body)
	}
}

func (s *Server) handlePlayerStatusSyncFromLine(p *PeerConn, body []byte) {
	var msg uproto.PlayerStatusSync
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var fromLine int32
	if p != nil {
		fromLine = s.lines.LineIDForPeer(p)
	}
	if fromLine <= 0 {
		fromLine = msg.LineID
	}
	if msg.Status == 0 {
		if s.robotKeepOnStatusSync(msg.Roleid, msg.GateID, msg.UclientSid) { // offline_robot.go
			return
		}
		pend, _ := s.roles.PeekPending(msg.Roleid)
		online, ok := s.roles.RemoveOnlineIf(msg.Roleid, func(o *OnlineRole) bool {
			return !isStaleLineEvent(o, pend, msg.GateID, msg.UclientSid, fromLine)
		})
		if !ok {
			if o, on := s.roles.GetOnline(msg.Roleid); on {
				log.Printf("ctrl[login] ignore stale PlayerStatusSync(0) role=%d from line=%d (role on line=%d gate=%d usid=%d, msg gate=%d usid=%d)",
					msg.Roleid, fromLine, o.LineID, o.GateID, o.UclientSid, msg.GateID, msg.UclientSid)
				return
			}
		}
		if ok {
			s.onRoleLeagueOffline(msg.Roleid)
			if s.teams != nil {
				s.teams.OnRoleOffline(msg.Roleid)
			}
			if s.platform != nil {
				s.platform.OnPlayerLogout(msg.Roleid, online.AccountID)
			}
			if s.cfg.CentralCS && s.cross != nil {
				s.cross.OnCrossDisconnect(msg.Roleid, online.AccountID, false)
			}
			s.lines.AddPlayer(online.LineID, -1)
			if len(online.AccountID) > 0 {
				s.acct.AttachRole(online.AccountID, online.GateSID, online.UclientSid, 0)
			}
			s.broadcastOnlineNum()
			_ = s.gates.SendToGate(online.GateSID, uproto.TypePlayerStatusSync, body)
			return
		}
	}
	if online, ok := s.roles.GetOnline(msg.Roleid); ok {
		_ = s.gates.SendToGate(online.GateSID, uproto.TypePlayerStatusSync, body)
		return
	}
	if msg.GateID > 0 {
		_ = s.gates.SendFrameToGateID(msg.GateID, uproto.TypePlayerStatusSync, body)
	}
}

func (s *Server) handlePlayerOfflineRe(p *PeerConn, body []byte) {
	var msg uproto.PlayerOfflineRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var fromLine int32
	if p != nil {
		fromLine = s.lines.LineIDForPeer(p)
	}
	cleared := s.acct.ClearOfflinePendingByRole(msg.Roleid, fromLine)
	if s.cross != nil {
		s.cross.onLineSaved(msg.Roleid)
	}
	log.Printf("ctrl[login] PlayerOfflineRe role=%d result=%d reason=%d line=%d cleared_pending=%v",
		msg.Roleid, msg.Result, msg.Reason, fromLine, cleared)
}

// --- Profile / social info queries ---

func (s *Server) handleGetGameConfig(p *PeerConn, body []byte) {
	var msg uproto.GetGameConfig
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var gc []byte
	ret := int32(uproto.ErrSuccess)
	if c := s.ensureCachedRole(msg.Roleid); c != nil {
		gc = c.Info.GameConfig
	} else {
		ret = uproto.ErrDBNotFound
	}
	_ = p.SendProto(uproto.TypeGetGameConfigRe, &uproto.GetGameConfigRe{
		Result:     ret,
		Roleid:     msg.Roleid,
		GameConfig: gc,
		UclientSid: msg.UclientSid,
	})
}

func (s *Server) handleSetGameConfig(p *PeerConn, body []byte) {
	var msg uproto.SetGameConfig
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	resBytes, err := s.db.CallRPCSync(uproto.TypeUpdateRoleBase, &uproto.UpdateRoleBaseReq{
		Roleid: msg.Roleid,
		Data:   msg.GameConfig,
	}, 10*time.Second)
	ret := int32(uproto.ErrCommunication)
	if err == nil {
		var rpcRes uproto.RpcRetcode
		if decodeProto(resBytes, &rpcRes) == nil {
			ret = rpcRes.Retcode
		}
	}
	if ret == uproto.ErrSuccess {
		s.roles.UpdateGameConfig(msg.Roleid, msg.GameConfig)
	}
	_ = p.SendProto(uproto.TypeSetGameConfigRe, &uproto.SetGameConfigRe{
		Result:     ret,
		Roleid:     msg.Roleid,
		UclientSid: msg.UclientSid,
	})
}

func (s *Server) handleGetPlayerBaseInfo(p *PeerConn, body []byte) {
	var msg uproto.GetPlayerBaseInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	for _, pid := range msg.Playerlist {
		c := s.ensureCachedRole(pid)
		if c == nil {
			_ = p.SendProto(uproto.TypeGetPlayerBaseInfoRe, &uproto.GetPlayerBaseInfoRe{
				Retcode:    uproto.ErrDBNotFound,
				Roleid:     msg.Roleid,
				UclientSid: msg.UclientSid,
				Player:     uproto.ElsePlayerBaseInfo{ID: pid},
			})
			continue
		}
		_ = p.SendProto(uproto.TypeGetPlayerBaseInfoRe, &uproto.GetPlayerBaseInfoRe{
			Retcode:    uproto.ErrSuccess,
			Roleid:     msg.Roleid,
			UclientSid: msg.UclientSid,
			Player: uproto.ElsePlayerBaseInfo{
				Version:    1,
				ID:         c.Info.Id,
				Accountid:  c.AccountID,
				Name:       c.Info.Name,
				RenameTime: c.Info.RenameTime,
				Gender:     c.Info.Gender,
				Prof:       c.Info.Prof,
				Branch:     c.Info.Branch,
				SkinID:     c.Info.SkinId,
				Weapon:     c.Info.Weapon,
				SpouseID:   c.Info.SpouseId,
				LeagueID:   c.Info.LeagueId,
			},
		})
	}
}

func (s *Server) onGateDisconnectedCleanup(gateSID uint32) {
	s.robotDetachGate(gateSID) // offline_robot.go: robots stay in gs
	s.acct.PopByGateSID(gateSID)
	removedRoles := s.roles.PopOnlineByGateSID(gateSID)
	if len(removedRoles) == 0 {
		return
	}
	for _, online := range removedRoles {
		s.finalizeRoleOfflineCore(online, 0, true)
	}
	s.broadcastOnlineNum()
}

func (s *Server) onLineDisconnectedCleanup(lineID int32) {
	s.acct.ClearOfflinePendingByLine(lineID)
	if s.worlds != nil {
		s.worlds.RemoveLine(lineID)
	}
	if s.insts != nil {
		s.insts.RemoveLine(lineID)
	}
	s.centralOnLineDisconnect(lineID)
	s.campInstOnLineDisconnect(lineID)
	if s.chaosMaze != nil {
		s.chaosMaze.RemoveLine(lineID)
	}
	if s.teams != nil {
		s.teams.OnLineDisconnect(lineID)
	}
	removed := s.roles.PopOnlineByLine(lineID)
	if len(removed) == 0 {
		return
	}
	for _, online := range removed {
		if len(online.AccountID) > 0 {
			s.acct.AttachRole(online.AccountID, online.GateSID, online.UclientSid, 0)
		}
	}
	s.broadcastOnlineNum()
}

func (s *Server) handleRenameRole(p *PeerConn, body []byte) {
	var msg uproto.RenameRole
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		_ = p.SendProto(uproto.TypeVDataEndSync, &uproto.VDataEndSync{
			TID:     0,
			Retcode: uproto.ErrGeneral,
			Roleid:  msg.Roleid,
			Vdata:   msg.Vdata,
		})
		return
	}
	oldName := bytes.Clone(online.Name)
	if len(oldName) == 0 {
		if c := s.ensureCachedRole(msg.Roleid); c != nil {
			oldName = bytes.Clone(c.Info.Name)
		}
	}

	if len(msg.NewName) < 2 || len(msg.NewName)%2 != 0 || len(msg.NewName) > 40 || bytes.Equal(msg.NewName, oldName) {
		_ = s.gates.SendProtoToGate(online.GateSID, uproto.TypeRenameRoleRe, &uproto.RenameRoleRe{
			Retcode:    uproto.ErrRoleDupliName,
			Roleid:     msg.Roleid,
			NewName:    msg.NewName,
			UclientSid: online.UclientSid,
		})
		_ = p.SendProto(uproto.TypeVDataEndSync, &uproto.VDataEndSync{
			TID:     0,
			Retcode: uproto.ErrRoleDupliName,
			Roleid:  msg.Roleid,
			Vdata:   msg.Vdata,
		})
		return
	}

	res := uproto.DBRenameRoleRes{
		Retcode: uproto.ErrCommunication,
		Vdata:   msg.Vdata,
	}
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBRenameRole, &uproto.DBRenameRoleReq{
		Roleid:       msg.Roleid,
		OldName:      oldName,
		NewName:      msg.NewName,
		Cash:         msg.Cash,
		ItemTid:      msg.ItemTid,
		ItemLocation: msg.ItemLocation,
		RandomName:   msg.RandomName,
		Vdata:        msg.Vdata,
	}, 10*time.Second)
	if err == nil {
		var rpcRes uproto.DBRenameRoleRes
		if decodeProto(resBytes, &rpcRes) == nil {
			res = rpcRes
		}
	}

	_ = p.SendProto(uproto.TypeVDataEndSync, &uproto.VDataEndSync{
		TID:     0,
		Retcode: res.Retcode,
		Roleid:  msg.Roleid,
		Vdata:   res.Vdata,
	})
	_ = s.gates.SendProtoToGate(online.GateSID, uproto.TypeRenameRoleRe, &uproto.RenameRoleRe{
		Retcode:    res.Retcode,
		Roleid:     msg.Roleid,
		NewName:    msg.NewName,
		UclientSid: online.UclientSid,
	})
	log.Printf("ctrl[rename] role=%d ret=%d rename_time=%d", msg.Roleid, res.Retcode, res.RenameTime)
	if res.Retcode == uproto.ErrSuccess {
		s.roles.OnRenameRole(msg.Roleid, msg.NewName, res.RenameTime)
		go s.hestiaSyncRole(msg.Roleid, hestiaOptUpdate) // hestia_sdk.go
		if s.tops != nil {
			s.tops.OnRenameRole(msg.Roleid, msg.NewName)
		}
		if s.pvpLadder != nil {
			s.pvpLadder.OnRenameRole(msg.Roleid, msg.NewName)
		}
		if s.couples != nil {
			go s.couples.OnRenameRole(msg.Roleid, msg.NewName)
		}
		s.onExtRenameRole(msg.Roleid, msg.NewName) // managers_ext.go
		_ = p.SendProto(uproto.TypeSyncRenameRoleInfo, &uproto.SyncRenameRoleInfo{
			Roleid:     msg.Roleid,
			OldName:    oldName,
			NewName:    msg.NewName,
			RenameTime: res.RenameTime,
			CostCash:   res.CostCash,
		})
	}
}

var (
	maleNameRoots   = []string{"Ares", "Drago", "Kai", "Leon", "Mars", "Orion", "Ragnar", "Sol", "Titan", "Eldar", "Zeus", "Lucius"}
	femaleNameRoots = []string{"Aurora", "Aria", "Venus", "Iris", "Kali", "Lyra", "Mira", "Nova", "Selena", "Freya", "Alice", "Yuna"}
	nameSuffixes    = []string{"", "on", "is", "ar", "el", "ir", "in", "o", "a", "u", "ey", "an"}
)

func (s *Server) sendRandomRoleNames(p *PeerConn, gender uint8, uclientSID uint32) {
	if p == nil {
		return
	}
	roots := maleNameRoots
	if gender != 0 {
		roots = femaleNameRoots
	}
	cands := make([][]byte, 0, 10)
	seen := make(map[string]struct{}, 10)
	fromFile := s.cfg.MaleNames
	if gender != 0 {
		fromFile = s.cfg.FemaleNames
	}
	for _, name := range pickNames(fromFile, 10) {
		seen[name] = struct{}{}
		cands = append(cands, uproto.EncodeUTF16LE(name))
	}
	for len(cands) < 10 && len(fromFile) == 0 {
		root := roots[rand.IntN(len(roots))]
		suf := nameSuffixes[rand.IntN(len(nameSuffixes))]
		num := rand.IntN(900) + 100
		candidate := fmt.Sprintf("%s%s%d", root, suf, num)
		if _, exists := seen[candidate]; exists {
			continue
		}
		seen[candidate] = struct{}{}
		cands = append(cands, uproto.EncodeUTF16LE(candidate))
	}

	selected := cands
	if s.db != nil {
		if resBytes, err := s.db.CallRPCSync(uproto.TypeDBCheckRandomRoleName, &uproto.DBCheckRandomRoleNameReq{Names: cands}, 5*time.Second); err == nil {
			var res uproto.DBCheckRandomRoleNameRes
			if decodeProto(resBytes, &res) == nil && len(res.Indexes) > 0 {
				avail := make([][]byte, 0, len(res.Indexes))
				for _, idx := range res.Indexes {
					if idx >= 0 && int(idx) < len(cands) {
						avail = append(avail, cands[idx])
					}
				}
				if len(avail) > 0 {
					selected = avail
				}
			}
		}
	}

	out := make([]uproto.RandomRoleName, len(selected))
	for i, b := range selected {
		out[i] = uproto.RandomRoleName{Name: b}
	}
	_ = p.SendProto(uproto.TypeGetRandomRoleNameRe, &uproto.GetRandomRoleNameRe{
		Names:      out,
		UclientSid: uclientSID,
	})
}

func (s *Server) handleGetRandomRoleName(p *PeerConn, body []byte) {
	var msg uproto.GetRandomRoleName
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	log.Printf("ctrl[randname] role=%d gender=%d count=%d", msg.Roleid, msg.Gender, 10)
	s.sendRandomRoleNames(p, msg.Gender, msg.UclientSid)
}
