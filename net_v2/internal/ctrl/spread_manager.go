package ctrl

import (
	"bytes"
	"log"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// SpreadManager is the port of the original ctrl SpreadManager / SpreadInfo
// (2026-12-06). One entry per online (or recently online) role R:
// spread_id = R, Leader = who invited R, Followers = whom R invited.
//
//   - login: DBSpreadGet(R) when not cached; otherwise mark online and refresh
//     R's level in the leader's cached entry (DBSpreadChg when it changed);
//   - GetSpreadInfo (client): GetSpreadInfo_Re with the leader's live data
//     (DBSpreadChg when leader data changed) and the online member list;
//   - SyncRoleData: DBSpreadChg(R, level, prof, gender) for R's leader list;
//   - BindSpreadCode (GS): 207 when inviting oneself, else forwarded to DB;
//     BindSpreadCode_Re (DB): back to the GS line, leader's cache gets the follower;
//   - ticker: DBSpreadTimeout for expired followers, eviction of offline entries;
//   - DBSpreadVipNotify / DBNotifySpreadAward from DB.
type SpreadManager struct {
	srv   *Server
	mu    sync.Mutex
	infos map[int64]*spreadEntry
}

type spreadEntry struct {
	id        int64
	leader    uproto.SpreadMember
	followers []uproto.SpreadMember
	capacity  uint8
	online    bool
	lastUse   time.Time
}

const (
	spreadRetNone         int32 = 211 // 0xd3, no spread record (DB error)
	spreadRetBindSelf     int32 = 207 // 0xcf
	spreadRetDBSendFail   int32 = 2
	spreadEvictAfter            = 30 * time.Minute
	spreadDefaultCapacity uint8 = 10
)

func newSpreadManager(s *Server) *SpreadManager {
	return &SpreadManager{srv: s, infos: make(map[int64]*spreadEntry)}
}

func (e *spreadEntry) fill(sp *uproto.Spread) {
	e.leader = sp.Leader
	e.followers = append([]uproto.SpreadMember(nil), sp.Followers...)
	e.capacity = sp.FollowersCapacity
}

func (e *spreadEntry) follower(roleID int64) *uproto.SpreadMember {
	for i := range e.followers {
		if e.followers[i].Roleid == roleID {
			return &e.followers[i]
		}
	}
	return nil
}

// load is DBSpreadGet + OnSpreadLoad. reply != nil answers a GetSpreadInfo.
func (m *SpreadManager) load(roleID int64, online bool, reply func(*uproto.GetSpreadInfoRe)) {
	s := m.srv
	if s.db == nil {
		return
	}
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBSpreadGet, &uproto.DBSpreadGetReq{Roleid: roleID}, 10*time.Second)
	if err != nil {
		log.Printf("ctrl[spread] DBSpreadGet role=%d: %v", roleID, err)
		return
	}
	var res uproto.DBSpreadGetRes
	if decodeProto(resBytes, &res) != nil {
		return
	}
	code := int32(res.Retcode)
	if code != uproto.ErrSuccess && code != uproto.ErrDBNotFound {
		if reply != nil {
			reply(&uproto.GetSpreadInfoRe{Retcode: spreadRetNone})
		}
		return
	}
	m.mu.Lock()
	e := m.infos[roleID]
	if e == nil {
		e = &spreadEntry{id: roleID}
		m.infos[roleID] = e
	}
	if code == uproto.ErrSuccess {
		e.fill(&res.Spread)
	}
	if online {
		e.online = true
	}
	e.lastUse = time.Now()
	m.mu.Unlock()
	if reply != nil {
		re := m.buildInfo(roleID)
		reply(re)
	}
}

// OnLogin is SpreadManager::OnLogin.
func (m *SpreadManager) OnLogin(roleID int64) {
	if m == nil || roleID <= 0 {
		return
	}
	m.mu.Lock()
	e := m.infos[roleID]
	if e != nil {
		e.online = true
		e.lastUse = time.Now()
	}
	var leaderID int64
	if e != nil {
		leaderID = e.leader.Roleid
	}
	m.mu.Unlock()
	if e == nil {
		go m.load(roleID, true, nil)
		return
	}
	if leaderID > 0 {
		m.refreshInLeader(roleID, leaderID, true)
	}
}

// OnLogout is SpreadManager::OnLogout.
func (m *SpreadManager) OnLogout(roleID int64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if e := m.infos[roleID]; e != nil {
		e.online = false
		e.lastUse = time.Now()
	}
	m.mu.Unlock()
}

// refreshInLeader updates R's level/prof/gender in the cached entry of R's
// leader (SpreadInfo::InfoChange). sendChg sends DBSpreadChg when the level
// changed (login path of the original).
func (m *SpreadManager) refreshInLeader(roleID, leaderID int64, sendChg bool) {
	s := m.srv
	o, ok := s.roles.GetOnline(roleID)
	if !ok {
		return
	}
	m.mu.Lock()
	changed := false
	if le := m.infos[leaderID]; le != nil {
		if f := le.follower(roleID); f != nil {
			if f.Level != o.Level {
				changed = true
			}
			f.Level, f.Prof, f.Gender = o.Level, o.Prof, o.Gender
		}
	}
	m.mu.Unlock()
	if sendChg && changed && s.db != nil {
		_ = s.db.SendProto(uproto.TypeDBSpreadChg, &uproto.DBSpreadChg{
			Roleid: roleID, Level: int8(o.Level), Prof: o.Prof, Gender: o.Gender,
		})
	}
}

// OnRoleDataSync is SpreadManager::OnRoleDataSync (GS SyncRoleData).
func (m *SpreadManager) OnRoleDataSync(roleID int64, level, prof, gender uint8) {
	if m == nil {
		return
	}
	m.mu.Lock()
	e := m.infos[roleID]
	var leaderID int64
	if e != nil {
		leaderID = e.leader.Roleid
	}
	m.mu.Unlock()
	if leaderID <= 0 {
		return
	}
	if m.srv.db != nil {
		_ = m.srv.db.SendProto(uproto.TypeDBSpreadChg, &uproto.DBSpreadChg{
			Roleid: roleID, Level: int8(level), Prof: prof, Gender: gender,
		})
	}
	m.mu.Lock()
	if le := m.infos[leaderID]; le != nil {
		if f := le.follower(roleID); f != nil {
			f.Level, f.Prof, f.Gender = level, prof, gender
		}
	}
	m.mu.Unlock()
}

func spreadMemberInfo(sm *uproto.SpreadMember) uproto.SpreadMemberInfo {
	return uproto.SpreadMemberInfo{
		Roleid: sm.Roleid, Name: sm.Name, Level: sm.Level, VipLevel: uint32(sm.VipLevel),
		Timeout: uint32(sm.Timeout), AwardStatus: uint64(sm.AwardStatus), Prof: sm.Prof, Gender: sm.Gender,
	}
}

// buildInfo is SpreadInfo::GetSpreadInfo.
func (m *SpreadManager) buildInfo(roleID int64) *uproto.GetSpreadInfoRe {
	s := m.srv
	m.mu.Lock()
	e := m.infos[roleID]
	if e == nil {
		m.mu.Unlock()
		return &uproto.GetSpreadInfoRe{Retcode: spreadRetNone}
	}
	e.lastUse = time.Now()
	leaderID := e.leader.Roleid
	m.mu.Unlock()

	// Refresh the leader's data from the online leader.
	var chg *uproto.DBSpreadChg
	if leaderID > 0 {
		if lo, ok := s.roles.GetOnline(leaderID); ok {
			m.mu.Lock()
			l := &e.leader
			if l.Level != lo.Level || l.VipLevel != int32(lo.VipLevel) || !bytes.Equal(l.Name, lo.Name) ||
				l.Prof != lo.Prof || l.Gender != lo.Gender {
				l.Level, l.VipLevel, l.Name, l.Prof, l.Gender = lo.Level, int32(lo.VipLevel), bytes.Clone(lo.Name), lo.Prof, lo.Gender
				chg = &uproto.DBSpreadChg{Roleid: roleID, Level: int8(lo.Level), VipLevel: int8(lo.VipLevel),
					LeaderName: bytes.Clone(lo.Name), LeaderId: leaderID, Prof: lo.Prof, Gender: lo.Gender}
			}
			m.mu.Unlock()
		}
	}
	if chg != nil && s.db != nil {
		_ = s.db.SendProto(uproto.TypeDBSpreadChg, chg)
	}

	m.mu.Lock()
	re := &uproto.GetSpreadInfoRe{Retcode: 0}
	capacity := e.capacity
	if capacity == 0 {
		capacity = spreadDefaultCapacity
	}
	re.Info.FollowersCapacity = capacity
	if leaderID > 0 {
		re.Info.Leader = spreadMemberInfo(&e.leader)
	}
	followers := append([]uproto.SpreadMember(nil), e.followers...)
	m.mu.Unlock()
	for i := range followers {
		re.Info.Followers = append(re.Info.Followers, spreadMemberInfo(&followers[i]))
		if _, ok := s.roles.GetOnline(followers[i].Roleid); ok {
			re.OnlineMembers = append(re.OnlineMembers, followers[i].Roleid)
		}
	}
	if leaderID > 0 {
		if _, ok := s.roles.GetOnline(leaderID); ok {
			re.OnlineMembers = append(re.OnlineMembers, leaderID)
		}
	}
	return re
}

// HandleGetSpreadInfo is GetSpreadInfo::Handle (client via gate).
func (m *SpreadManager) HandleGetSpreadInfo(p *PeerConn, body []byte) {
	var msg uproto.GetSpreadInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	s := m.srv
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok || s.cfg.CentralCS {
		return
	}
	send := func(re *uproto.GetSpreadInfoRe) {
		re.UclientSid = online.UclientSid
		_ = p.SendProto(uproto.TypeGetSpreadInfoRe, re)
	}
	m.mu.Lock()
	_, cached := m.infos[msg.Roleid]
	m.mu.Unlock()
	if !cached {
		go m.load(msg.Roleid, true, send)
		return
	}
	send(m.buildInfo(msg.Roleid))
}

// HandleBindSpreadCode is the ctrl side of BindSpreadCode (GS -> ctrl -> DB).
func (m *SpreadManager) HandleBindSpreadCode(p *PeerConn, body []byte) {
	var msg uproto.BindSpreadCode
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	s := m.srv
	if msg.LineSid == 0 && p != nil {
		msg.LineSid = uint32(s.lines.LineIDForPeer(p))
	}
	fail := func(code int32) {
		if p != nil {
			_ = p.SendProto(uproto.TypeBindSpreadCodeRe, &uproto.BindSpreadCodeRe{Retcode: code, Roleid: msg.Roleid, LineSid: msg.LineSid})
		}
	}
	if msg.Roleid == msg.LeaderRoleid {
		fail(spreadRetBindSelf)
		return
	}
	if s.db == nil || s.db.SendProto(uproto.TypeBindSpreadCode, &msg) != nil {
		fail(spreadRetDBSendFail)
	}
}

// HandleBindSpreadCodeRe is BindSpreadCode_Re from DB.
func (m *SpreadManager) HandleBindSpreadCodeRe(body []byte) {
	var msg uproto.BindSpreadCodeRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	s := m.srv
	// Back to the follower's GS line (LineSid carries the line id).
	if o, ok := s.roles.GetOnline(msg.Roleid); ok && o.LineID > 0 {
		_ = s.lines.SendProtoToLine(o.LineID, uproto.TypeBindSpreadCodeRe, &msg)
	} else if msg.LineSid > 0 {
		_ = s.lines.SendProtoToLine(int32(msg.LineSid), uproto.TypeBindSpreadCodeRe, &msg)
	}
	if msg.Retcode != 0 {
		return
	}
	m.mu.Lock()
	if le := m.infos[msg.LeaderInfo.Roleid]; le != nil && le.follower(msg.Roleid) == nil {
		le.followers = append(le.followers, msg.FollowerInfo)
	}
	if fe := m.infos[msg.Roleid]; fe != nil {
		fe.leader = msg.LeaderInfo
	}
	m.mu.Unlock()
}

// HandleSpreadTimeoutRe is DBSpreadTimeout_Re (SpreadManager::RemoveFollower).
func (m *SpreadManager) HandleSpreadTimeoutRe(body []byte) {
	var msg uproto.DBSpreadTimeoutRe
	if decodeProto(body, &msg) != nil || msg.Retcode != 0 {
		return
	}
	m.removeFollower(msg.SpreadId, msg.FollowerRoleid)
}

func (m *SpreadManager) removeFollower(spreadID, follower int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.infos[spreadID]; e != nil {
		kept := e.followers[:0]
		for _, f := range e.followers {
			if f.Roleid != follower {
				kept = append(kept, f)
			}
		}
		e.followers = kept
	}
	if fe := m.infos[follower]; fe != nil && fe.leader.Roleid == spreadID {
		fe.leader = uproto.SpreadMember{}
	}
}

// HandleVipNotify is DBSpreadVipNotify (SpreadInfo::VipLevelNotify).
func (m *SpreadManager) HandleVipNotify(body []byte) {
	var msg uproto.DBSpreadVipNotify
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if le := m.infos[msg.LeaderRoleid]; le != nil {
		if f := le.follower(msg.Roleid); f != nil {
			f.VipLevel = int32(msg.VipLevel)
			f.AwardStatus = msg.AwardStatus
			if len(msg.Name) > 0 {
				f.Name = msg.Name
			}
		}
	}
}

// HandleNotifyAward is DBNotifySpreadAward: a spread award mail was stored.
func (m *SpreadManager) HandleNotifyAward(body []byte) {
	var msg uproto.DBNotifySpreadAward
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	m.srv.NotifyNewMail(msg.Header.Receiver, msg.Header.Id)
}

// Tick expires followers (DBSpreadTimeout) and evicts unused offline entries.
func (m *SpreadManager) Tick(now time.Time) {
	if m == nil {
		return
	}
	type exp struct{ id, follower int64 }
	var expired []exp
	nowSec := int32(now.Unix())
	m.mu.Lock()
	for id, e := range m.infos {
		for _, f := range e.followers {
			if f.Timeout > 0 && f.Timeout <= nowSec {
				expired = append(expired, exp{id, f.Roleid})
			}
		}
		if !e.online && now.Sub(e.lastUse) > spreadEvictAfter {
			delete(m.infos, id)
		}
	}
	m.mu.Unlock()
	if len(expired) == 0 || m.srv.db == nil {
		return
	}
	for _, x := range expired {
		_ = m.srv.db.SendProto(uproto.TypeDBSpreadTimeout, &uproto.DBSpreadTimeout{SpreadId: x.id, FollowerRoleid: x.follower})
	}
}

// Count is the number of cached spread entries.
func (m *SpreadManager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.infos)
}
