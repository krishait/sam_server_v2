package ctrl

import (
	"log"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// blood_platform.go (2026-12-07): the «Кров» queue of the original ctrl
// (BloodManager + BloodInstance, platform type 4), local to the server.
//
//   - template: the DYNAMIC_INSTANCE_CONFIG record with type 10 in
//     data_base.bytes (BloodManager::LoadTemplate): instance tid, team size
//     (max_team_members), difficulty, minimum level;
//   - PlatformRegister (type 4): BloodManager::PlayerRegister checks (390 no
//     template, 115 already queued, 124 not in a normal world, 117 team
//     mismatch, 116 no team / not the leader, 121 member offline), then
//     GPlatformRegisterJudge to every member's GS line;
//   - all judges passed: PlatformRegister_Re 0 to the members and the group
//     joins the FIFO queue (OnRegisterGSJudgeRe -> TeamJoin);
//   - TryConstructTeam: groups are packed in queue order into a temp team of
//     exactly max_team_members ([TeamPlatform] blood_member_count, not in the
//     original, makes it smaller for tests); a full temp team becomes a wait team and every
//     member gets PlatformTeamInvite (ConstructWaitTeam);
//   - all accepted: InstanceCreateRequest {from 1, platform 4, world type 8,
//     tid, members} with the defender list (DBGetInfoForBlood) as param
//     (PlatformCreateInstance, house_blood_ext.go). A refusal or the timeout drops the refuser's
//     group; the other groups go back to the queue head.
//
// The packed players become one platform team (team_platform.go). The hours of
// the template (9681: Tuesday, Thursday and Saturday from 05:00 to midnight)
// are checked by the line that judges.

const (
	bloodInstanceType   int32 = 10 // DYNAMIC_INSTANCE_CONFIG.type of the blood instance
	bloodWorldType      int32 = 8
	bloodInviteTimeout        = 30 * time.Second
	bloodRetClosed      int32 = 390 // 0x186
	bloodRetQueued      int32 = 115 // 0x73
	bloodRetNotNormal   int32 = 124 // 0x7c
	bloodRetTeamDiffer  int32 = 117 // 0x75
	bloodRetNoTeam      int32 = 116 // 0x74
	bloodRetMemberState int32 = 121 // 0x79
)

type bloodTemplate struct {
	tid         int32
	maxMembers  int
	difficulty  int32
	minLevel    int32
	notFullOpen bool
}

type bloodGroup struct {
	regID   int32
	leader  int64
	teamID  int64
	members []uproto.PlatformMemberInfo
}

type bloodPending struct {
	group  *bloodGroup
	ok     map[int64]bool
	req    uproto.PlatformRegister
	expire time.Time
}

type bloodWait struct {
	id       int64
	groups   []*bloodGroup
	accepted map[int64]bool
	deadline time.Time
}

type bloodQueue struct {
	mu       sync.Mutex
	loaded   bool
	templ    *bloodTemplate
	pending  map[int32]*bloodPending
	queue    []*bloodGroup
	waits    map[int64]*bloodWait
	roleWait map[int64]int64
	nextWait int64
	created  int
}

func newBloodQueue() *bloodQueue {
	return &bloodQueue{pending: map[int32]*bloodPending{}, waits: map[int64]*bloodWait{}, roleWait: map[int64]int64{}, nextWait: 1}
}

// bloodTemplateFrom is BloodManager::LoadTemplate.
func bloodTemplateFrom(el *gamedata.Elements) *bloodTemplate {
	var t *bloodTemplate
	eachRecord(el, "DYNAMIC_INSTANCE_CONFIG", func(r *gamedata.Record) {
		if t != nil || recInt(r, "type") != bloodInstanceType {
			return
		}
		t = &bloodTemplate{tid: int32(r.ID), maxMembers: int(recInt(r, "max_team_members")),
			difficulty: recInt(r, "difficulty"), minLevel: recInt(r, "min_player_level"),
			notFullOpen: recInt(r, "not_full_enter") != 0}
		if t.maxMembers <= 0 {
			t.maxMembers = 1
		}
	})
	return t
}

func (s *Server) bloodQ() *bloodQueue { return s.ext.bloodQ }

// bloodTemplate loads the template once from data_base.bytes.
func (s *Server) bloodTemplate() *bloodTemplate {
	q := s.bloodQ()
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.loaded {
		q.loaded = true
		if el, err := s.elements(); err == nil {
			q.templ = bloodTemplateFrom(el)
		}
		if n := s.cfg.BloodMemberCount; q.templ != nil && n > 0 && n < q.templ.maxMembers {
			q.templ.maxMembers = n
		}
		if q.templ != nil {
			log.Printf("ctrl[blood] template tid=%d team=%d difficulty=%d min_level=%d", q.templ.tid, q.templ.maxMembers, q.templ.difficulty, q.templ.minLevel)
		} else {
			log.Printf("ctrl[blood] no blood instance template (DYNAMIC_INSTANCE_CONFIG type 10) in data_base")
		}
	}
	return q.templ
}

func (q *bloodQueue) queuedLocked(roleID int64) bool {
	for _, p := range q.pending {
		for _, m := range p.group.members {
			if m.Roleid == roleID {
				return true
			}
		}
	}
	for _, g := range q.queue {
		for _, m := range g.members {
			if m.Roleid == roleID {
				return true
			}
		}
	}
	_, w := q.roleWait[roleID]
	return w
}

// bloodHandleRegister is BloodManager::PlayerRegister. Returns false when the
// register is not for the local blood queue (central ctrl keeps the old path).
func (s *Server) bloodHandleRegister(p *PeerConn, msg *uproto.PlatformRegister) bool {
	if msg.PlatformType != PlatformTypeBlood || s.cfg.CentralCS {
		return false
	}
	re := &uproto.PlatformRegisterRe{Roleid: msg.Roleid, PlatformType: msg.PlatformType, TID: msg.TID, PoolID: msg.PoolID,
		TeamID: msg.TeamID, ClusterID: s.cfg.ClusterID, RandomRegister: msg.RandomRegister, UclientSid: msg.UclientSid}
	reply := func(code int32) {
		re.Retcode = code
		re.ErrRole = msg.Roleid
		if p != nil {
			_ = p.SendProto(uproto.TypePlatformRegisterRe, re)
		}
	}
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return true // original: log only
	}
	t := s.bloodTemplate()
	if t == nil {
		reply(bloodRetClosed)
		return true
	}
	re.TID = t.tid
	q := s.bloodQ()
	q.mu.Lock()
	queued := q.queuedLocked(msg.Roleid)
	q.mu.Unlock()
	if queued {
		reply(bloodRetQueued)
		return true
	}
	if online.CurInstanceID != 0 {
		reply(bloodRetNotNormal)
		return true
	}
	teamID := int64(0)
	if s.teams != nil {
		teamID = s.teams.TeamIDOf(msg.Roleid)
	}
	if teamID != msg.TeamID {
		reply(bloodRetTeamDiffer)
		return true
	}
	ids := []int64{msg.Roleid}
	if msg.TeamID > 0 {
		if !s.teams.IsLeader(msg.TeamID, msg.Roleid) {
			reply(bloodRetNoTeam)
			return true
		}
		ids = s.teams.MemberIDs(msg.TeamID)
		if len(ids) == 0 {
			reply(bloodRetNoTeam)
			return true
		}
	}
	g := &bloodGroup{leader: msg.Roleid, teamID: msg.TeamID}
	for _, id := range ids {
		o, on := s.roles.GetOnline(id)
		if !on || o.LineID <= 0 {
			re.Retcode, re.ErrRole = bloodRetMemberState, id
			s.bloodRegisterRe(ids, re)
			return true
		}
		mem := uproto.PlatformMemberInfo{Roleid: id, GateSid: o.GateSID, UclientSid: o.UclientSid, ClusterID: s.cfg.ClusterID, RandomRegister: msg.RandomRegister}
		s.platform.fillMemberMeta(&mem)
		g.members = append(g.members, mem)
	}
	g.regID = s.platform.nextRegID.Add(1)
	q.mu.Lock()
	q.pending[g.regID] = &bloodPending{group: g, ok: map[int64]bool{}, req: *msg, expire: time.Now().Add(30 * time.Second)}
	q.mu.Unlock()
	for _, mem := range g.members {
		if o, on := s.roles.GetOnline(mem.Roleid); on {
			_ = s.lines.SendProtoToLine(o.LineID, uproto.TypeGPlatformRegisterJudge, &uproto.GPlatformRegisterJudge{
				Roleid: mem.Roleid, RegID: g.regID, PlatformType: PlatformTypeBlood, TID: t.tid, RandomRegister: msg.RandomRegister})
		}
	}
	return true
}

// bloodRegisterRe answers every member with his own id and session: the gate
// drops an answer whose role is not the one of the session.
func (s *Server) bloodRegisterRe(ids []int64, re *uproto.PlatformRegisterRe) {
	for _, id := range ids {
		if o, ok := s.roles.GetOnline(id); ok && o.GateSID != 0 {
			r := *re
			r.Roleid, r.UclientSid = id, o.UclientSid
			_ = s.gates.SendProtoToGate(o.GateSID, uproto.TypePlatformRegisterRe, &r)
		}
	}
}

func groupIDs(g *bloodGroup) []int64 {
	ids := make([]int64, 0, len(g.members))
	for _, m := range g.members {
		ids = append(ids, m.Roleid)
	}
	return ids
}

// bloodHandleJudgeRe is BloodManager::OnRegisterGSJudgeRe. False if regID is not a blood register.
func (s *Server) bloodHandleJudgeRe(msg *uproto.GPlatformRegisterJudgeRe) bool {
	q := s.bloodQ()
	q.mu.Lock()
	pd := q.pending[msg.RegID]
	if pd == nil {
		q.mu.Unlock()
		return false
	}
	g := pd.group
	re := &uproto.PlatformRegisterRe{Roleid: g.leader, PlatformType: PlatformTypeBlood, TID: msg.TID, TeamID: g.teamID,
		ClusterID: s.cfg.ClusterID, RandomRegister: pd.req.RandomRegister, UclientSid: pd.req.UclientSid}
	if msg.Retcode != 0 {
		delete(q.pending, msg.RegID)
		q.mu.Unlock()
		re.Retcode, re.ErrRole = msg.Retcode, msg.Roleid
		s.bloodRegisterRe(groupIDs(g), re)
		return true
	}
	pd.ok[msg.Roleid] = true
	if len(pd.ok) < len(g.members) {
		q.mu.Unlock()
		return true
	}
	delete(q.pending, msg.RegID)
	q.queue = append(q.queue, g)
	q.mu.Unlock()
	re.MemberList = g.members
	s.bloodRegisterRe(groupIDs(g), re)
	s.bloodTryConstruct()
	return true
}

// bloodTryConstruct is BloodInstance::TryConstructTeam + ConstructWaitTeam.
func (s *Server) bloodTryConstruct() {
	t := s.bloodTemplate()
	if t == nil {
		return
	}
	q := s.bloodQ()
	for {
		q.mu.Lock()
		var picked []int
		n := 0
		for i, g := range q.queue {
			if n+len(g.members) > t.maxMembers {
				continue
			}
			picked = append(picked, i)
			n += len(g.members)
			if n == t.maxMembers {
				break
			}
		}
		if n < t.maxMembers {
			q.mu.Unlock()
			return
		}
		w := &bloodWait{id: q.nextWait, accepted: map[int64]bool{}, deadline: time.Now().Add(bloodInviteTimeout)}
		q.nextWait++
		var rest []*bloodGroup
		pi := 0
		for i, g := range q.queue {
			if pi < len(picked) && picked[pi] == i {
				w.groups = append(w.groups, g)
				pi++
				continue
			}
			rest = append(rest, g)
		}
		q.queue = rest
		q.waits[w.id] = w
		all := waitMembers(w)
		for _, m := range all {
			q.roleWait[m.Roleid] = w.id
		}
		q.mu.Unlock()
		for _, m := range all {
			if o, ok := s.roles.GetOnline(m.Roleid); ok && o.GateSID != 0 {
				_ = s.gates.SendProtoToGate(o.GateSID, uproto.TypePlatformTeamInvite, &uproto.PlatformTeamInvite{
					Roleid: m.Roleid, PlatformType: PlatformTypeBlood, TID: t.tid, WaitTeamID: w.id,
					Timeout: int32(bloodInviteTimeout / time.Second), MemberList: all, UclientSid: o.UclientSid})
			}
		}
	}
}

func waitMembers(w *bloodWait) []uproto.PlatformMemberInfo {
	var all []uproto.PlatformMemberInfo
	for _, g := range w.groups {
		all = append(all, g.members...)
	}
	return all
}

// bloodHandleInviteRe handles PlatformTeamInvite_Re for blood wait teams.
func (s *Server) bloodHandleInviteRe(msg *uproto.PlatformTeamInviteRe) bool {
	if msg.PlatformType != PlatformTypeBlood || s.cfg.CentralCS {
		return false
	}
	q := s.bloodQ()
	q.mu.Lock()
	w := q.waits[msg.WaitTeamID]
	if w == nil {
		if id := q.roleWait[msg.Roleid]; id != 0 {
			w = q.waits[id]
		}
	}
	if w == nil {
		q.mu.Unlock()
		return true
	}
	if msg.Retcode != 0 {
		q.mu.Unlock()
		s.bloodBreakWait(w, map[int64]bool{msg.Roleid: true})
		return true
	}
	w.accepted[msg.Roleid] = true
	all := waitMembers(w)
	var acc, wait []uproto.PlatformMemberInfo
	for _, m := range all {
		if w.accepted[m.Roleid] {
			acc = append(acc, m)
		} else {
			wait = append(wait, m)
		}
	}
	done := len(wait) == 0
	if done {
		delete(q.waits, w.id)
		for _, m := range all {
			delete(q.roleWait, m.Roleid)
		}
	}
	tid := int32(0)
	if q.templ != nil {
		tid = q.templ.tid
	}
	q.mu.Unlock()
	for _, m := range all {
		if o, ok := s.roles.GetOnline(m.Roleid); ok && o.GateSID != 0 {
			_ = s.gates.SendProtoToGate(o.GateSID, uproto.TypePlatformTeamInviteStatus, &uproto.PlatformTeamInviteStatusNotify{
				Roleid: m.Roleid, PlatformType: PlatformTypeBlood, TID: tid, WaitTeamID: w.id,
				AcceptList: acc, WaitList: wait, GateSid: o.GateSID, UclientSid: o.UclientSid})
		}
	}
	if done {
		s.bloodCreateInstance(tid, all)
	}
	return true
}

// bloodBreakWait drops the groups of the given roles from a wait team and
// puts the other groups back at the queue head (OnWaitTeamTimeOut / refusal).
func (s *Server) bloodBreakWait(w *bloodWait, drop map[int64]bool) {
	q := s.bloodQ()
	q.mu.Lock()
	if q.waits[w.id] != w {
		q.mu.Unlock()
		return
	}
	delete(q.waits, w.id)
	var back []*bloodGroup
	for _, g := range w.groups {
		bad := false
		for _, m := range g.members {
			delete(q.roleWait, m.Roleid)
			bad = bad || drop[m.Roleid]
		}
		if !bad {
			back = append(back, g)
		}
	}
	q.queue = append(back, q.queue...)
	tid := int32(0)
	if q.templ != nil {
		tid = q.templ.tid
	}
	q.mu.Unlock()
	var rejector int64
	for id := range drop {
		rejector = id
	}
	for _, m := range waitMembers(w) {
		if o, ok := s.roles.GetOnline(m.Roleid); ok && o.GateSID != 0 {
			_ = s.gates.SendProtoToGate(o.GateSID, uproto.TypePlatformTeamInviteReject, &uproto.PlatformTeamInviteRejectNotify{
				Roleid: m.Roleid, RejectorID: rejector, PlatformType: PlatformTypeBlood, TID: tid, WaitTeamID: w.id,
				GateSid: o.GateSID, UclientSid: o.UclientSid})
		}
	}
	s.bloodTryConstruct()
}

// bloodCreateInstance is BloodInstance::PlatformCreateInstance.
func (s *Server) bloodCreateInstance(tid int32, members []uproto.PlatformMemberInfo) {
	req := &uproto.InstanceCreateRequest{From: 1, PlatformType: PlatformTypeBlood, WorldType: bloodWorldType, TID: tid}
	for _, m := range members {
		req.RoleList = append(req.RoleList, uproto.InstanceRoleInfo{Accountid: m.Accountid, Roleid: m.Roleid, Name: m.Name,
			Level: m.Level, Prof: m.Prof, Gender: m.Gender, SrcClusterID: m.ClusterID, RandomRegister: m.RandomRegister})
	}
	if s.teams != nil { // TeamManager::CreatePlatformTeam (team_platform.go), roleid 0
		req.TeamID = s.teams.CreatePlatformTeam(members)
	}
	if def := s.ext.blood.Defenders(); len(def) > 0 {
		w := gnet.NewWriter(1024)
		w.CompactUint(uint32(len(def)))
		for i := range def {
			def[i].Encode(w)
		}
		req.Param = w.Bytes()
	}
	q := s.bloodQ()
	q.mu.Lock()
	q.created++
	q.mu.Unlock()
	log.Printf("ctrl[blood] create instance tid=%d members=%d defenders=%v", tid, len(members), len(req.Param) > 0)
	go s.handleInstanceCreateRequest(nil, encodeMsgLocal(req))
}

// bloodRemoveRole takes a role out of the blood queue (cancel / logout).
// Returns true when the role was queued.
func (s *Server) bloodRemoveRole(roleID int64) bool {
	q := s.bloodQ()
	q.mu.Lock()
	found := false
	for id, p := range q.pending {
		for _, m := range p.group.members {
			if m.Roleid == roleID {
				delete(q.pending, id)
				found = true
			}
		}
	}
	for i := 0; i < len(q.queue) && !found; i++ {
		g := q.queue[i]
		for j, m := range g.members {
			if m.Roleid != roleID {
				continue
			}
			g.members = append(append([]uproto.PlatformMemberInfo(nil), g.members[:j]...), g.members[j+1:]...)
			if len(g.members) == 0 {
				q.queue = append(append([]*bloodGroup(nil), q.queue[:i]...), q.queue[i+1:]...)
			}
			found = true
			break
		}
	}
	var w *bloodWait
	if id := q.roleWait[roleID]; id != 0 {
		w = q.waits[id]
		found = true
	}
	q.mu.Unlock()
	if w != nil {
		s.bloodBreakWait(w, map[int64]bool{roleID: true})
	}
	return found
}

// bloodTick expires judges and wait teams (OnWaitTeamTimeOut).
func (s *Server) bloodTick(now time.Time) {
	q := s.bloodQ()
	q.mu.Lock()
	for id, p := range q.pending {
		if now.After(p.expire) {
			delete(q.pending, id)
		}
	}
	type late struct {
		w    *bloodWait
		drop map[int64]bool
	}
	var lates []late
	for _, w := range q.waits {
		if now.After(w.deadline) {
			drop := map[int64]bool{}
			for _, m := range waitMembers(w) {
				if !w.accepted[m.Roleid] {
					drop[m.Roleid] = true
				}
			}
			lates = append(lates, late{w, drop})
		}
	}
	q.mu.Unlock()
	for _, l := range lates {
		s.bloodBreakWait(l.w, l.drop)
	}
}

// BloodQueueView is for the admin panel.
type BloodQueueView struct {
	TemplateTID int32 `json:"template_tid"`
	TeamSize    int   `json:"team_size"`
	Queued      int   `json:"queued"`
	Waiting     int   `json:"waiting"`
	Created     int   `json:"created"`
}

// AdminBloodQueue is the blood queue state.
func (s *Server) AdminBloodQueue() BloodQueueView {
	q := s.bloodQ()
	q.mu.Lock()
	defer q.mu.Unlock()
	v := BloodQueueView{Waiting: len(q.roleWait), Created: q.created}
	if q.templ != nil {
		v.TemplateTID, v.TeamSize = q.templ.tid, q.templ.maxMembers
	}
	for _, g := range q.queue {
		v.Queued += len(g.members)
	}
	return v
}
