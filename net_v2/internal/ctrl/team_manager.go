package ctrl

import (
	"bytes"
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

const (
	MaxTeamMembers = 5

	ErrTeamSuccess           int32 = 0
	ErrTeamTargetOffline     int32 = 37  // 0x25
	ErrTeamFull              int32 = 100 // 0x64
	ErrTeamAlreadyInTeam     int32 = 101 // 0x65
	ErrTeamRejected          int32 = 102 // 0x66
	ErrTeamInviteTimeout     int32 = 103 // 0x67
	ErrTeamApplyTimeout      int32 = 104 // 0x68
	ErrTeamNotFound          int32 = 105 // 0x69
	ErrTeamResetNotLeader    int32 = 108 // 0x6c
	ErrTeamResetNoInstance   int32 = 109 // 0x6d
	ErrTeamResetMemberInInst int32 = 110 // 0x6e
)

const (
	TeamStatusCreate   uint8 = 0
	TeamStatusJoin     uint8 = 1
	TeamStatusLeave    uint8 = 2
	TeamStatusDismiss  uint8 = 3
	TeamStatusAbdicate uint8 = 4
)

const teamOfflineExpire = 5 * time.Minute

// TeamInfo holds live runtime state for one active party.
type TeamInfo struct {
	ID              int64
	LeaderID        int64
	TeamType        uint8 // 0 = normal, 1 = platform
	Members         []int64
	MemberSnapshots map[int64]uproto.TeamMember
	MemberStatus    map[int64]uproto.TeamMemberInfo
	OfflineSince    map[int64]time.Time
	InstLineID      int32
	InstID          uint32
	InstTemplID     int32
	InstTaskID      uint32
	InstMembers     map[int64]bool
	PlatformMembers []int64 // packed players of a platform team (team_platform.go)
}

func (t *TeamInfo) hasMember(roleID int64) bool {
	for _, id := range t.Members {
		if id == roleID {
			return true
		}
	}
	return false
}

// TeamManager manages runtime parties, invites/applies, instances, pickup, and team chat.
type TeamManager struct {
	srv      *Server
	mu       sync.RWMutex
	teams    map[int64]*TeamInfo
	roleTeam map[int64]int64
	nextSeq  atomic.Int64
}

func newTeamManager(srv *Server) *TeamManager {
	return &TeamManager{
		srv:      srv,
		teams:    make(map[int64]*TeamInfo),
		roleTeam: make(map[int64]int64),
	}
}

func (tm *TeamManager) allocTeamIDLocked() int64 {
	cid := int64(tm.srv.cfg.ClusterID)
	if cid <= 0 {
		cid = 1
	}
	base := cid * 100000000
	for {
		seq := tm.nextSeq.Add(1)
		id := base + seq
		if _, exists := tm.teams[id]; !exists {
			return id
		}
	}
}

func (tm *TeamManager) TeamCount() int {
	tm.mu.RLock()
	n := len(tm.teams)
	tm.mu.RUnlock()
	return n
}

func (tm *TeamManager) TeamIDOf(roleID int64) int64 {
	tm.mu.RLock()
	tid := tm.roleTeam[roleID]
	tm.mu.RUnlock()
	return tid
}

func (tm *TeamManager) IsLeader(teamID, roleID int64) bool {
	tm.mu.RLock()
	t := tm.teams[teamID]
	ok := t != nil && t.LeaderID == roleID
	tm.mu.RUnlock()
	return ok
}

func (tm *TeamManager) IsTeammate(r1, r2 int64) bool {
	if r1 <= 0 || r2 <= 0 {
		return false
	}
	tm.mu.RLock()
	t1 := tm.roleTeam[r1]
	t2 := tm.roleTeam[r2]
	tm.mu.RUnlock()
	return t1 != 0 && t1 == t2
}

func (tm *TeamManager) MemberIDs(teamID int64) []int64 {
	tm.mu.RLock()
	t := tm.teams[teamID]
	var out []int64
	if t != nil {
		out = append([]int64(nil), t.Members...)
	}
	tm.mu.RUnlock()
	return out
}

func (tm *TeamManager) buildMemberSnapshot(roleID int64, online *OnlineRole) uproto.TeamMember {
	mem := uproto.TeamMember{
		Roleid: roleID,
		Weapon: uproto.RoleItem{Location: -1, Pos: -1},
		LineID: teamLineOffline,
	}
	if c, ok := tm.srv.roles.GetCached(roleID); ok {
		mem.Name = bytes.Clone(c.Info.Name)
		mem.Gender = c.Info.Gender
		mem.Prof = c.Info.Prof
		mem.Level = c.Info.Level
		mem.SkinID = c.Info.SkinId
		mem.Weapon = c.Info.Weapon
		mem.LeagueID = c.Info.LeagueId
	}
	if online == nil {
		online, _ = tm.srv.roles.GetOnline(roleID)
	}
	if online != nil {
		if len(online.Name) > 0 {
			mem.Name = bytes.Clone(online.Name)
		}
		mem.Gender = online.Gender
		mem.Prof = online.Prof
		mem.Level = online.Level
		if online.LineID > 0 {
			mem.LineID = online.LineID
		}
	}
	return mem
}

func (tm *TeamManager) refreshSnapshotsLocked(t *TeamInfo) []uproto.TeamMember {
	members := make([]uproto.TeamMember, 0, len(t.Members))
	for _, id := range t.Members {
		online, isOn := tm.srv.roles.GetOnline(id)
		var snap uproto.TeamMember
		if isOn {
			snap = tm.buildMemberSnapshot(id, online)
		} else if existing, ok := t.MemberSnapshots[id]; ok {
			snap = existing
			if snap.LineID != teamLineAway {
				snap.LineID = teamLineOffline
			}
		} else {
			snap = tm.buildMemberSnapshot(id, nil)
		}
		t.MemberSnapshots[id] = snap
		members = append(members, snap)
	}
	return members
}

func (tm *TeamManager) sendListToRole(t *TeamInfo, members []uproto.TeamMember, online *OnlineRole) {
	if online == nil || online.GateSID == 0 {
		return
	}
	_ = tm.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeTeamListNotify, &uproto.TeamListNotify{
		TeamID:     t.ID,
		LeaderID:   t.LeaderID,
		TeamType:   t.TeamType,
		Members:    members,
		UclientSid: online.UclientSid,
	})
	if len(t.MemberStatus) > 0 {
		infos := make([]uproto.TeamMemberInfo, 0, len(t.Members))
		for _, id := range t.Members {
			if st, ok := t.MemberStatus[id]; ok {
				infos = append(infos, st)
			}
		}
		if len(infos) > 0 {
			_ = tm.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeTeamMemberInfoNotify, &uproto.TeamMemberInfoNotify{
				TeamID:     t.ID,
				Infos:      infos,
				UclientSid: online.UclientSid,
			})
		}
	}
	if t.InstID > 0 && t.InstLineID > 0 {
		_ = tm.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeTeamInstanceNotify, &uproto.TeamInstanceNotify{
			TeamID:     t.ID,
			LineID:     t.InstLineID,
			InstanceID: t.InstID,
			TemplID:    t.InstTemplID,
			TaskID:     t.InstTaskID,
			UclientSid: online.UclientSid,
		})
	}
}

func (tm *TeamManager) collectOnlineTargets(memberIDs []int64, excludeRoleID int64) []*OnlineRole {
	targets := make([]*OnlineRole, 0, len(memberIDs))
	for _, id := range memberIDs {
		if id == excludeRoleID {
			continue
		}
		if o, ok := tm.srv.roles.GetOnline(id); ok && o.GateSID != 0 {
			targets = append(targets, o)
		}
	}
	return targets
}

func (tm *TeamManager) broadcastLineTeamStatus(teamID, leaderID, roleID int64, teamType, status, memberSize uint8, extra int32) {
	tm.srv.lines.BroadcastProto(uproto.TypeTeamStatus, &uproto.TeamStatus{
		TeamID:     teamID,
		LeaderID:   leaderID,
		Roleid:     roleID,
		TeamType:   teamType,
		Status:     status,
		MemberSize: memberSize,
		Extra:      extra,
	}, 0)
}

func (tm *TeamManager) sendTeamApplyRe(p *PeerConn, retcode int32, applyerID, destRoleID int64, usid uint32) {
	if online, ok := tm.srv.roles.GetOnline(applyerID); ok && online.GateSID != 0 {
		_ = tm.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeTeamApplyRe, &uproto.TeamApplyRe{
			Retcode:    retcode,
			ApplyerID:  applyerID,
			DestRoleID: destRoleID,
			UclientSid: online.UclientSid,
		})
		return
	}
	if p != nil && usid != 0 {
		_ = p.SendProto(uproto.TypeTeamApplyRe, &uproto.TeamApplyRe{
			Retcode:    retcode,
			ApplyerID:  applyerID,
			DestRoleID: destRoleID,
			UclientSid: usid,
		})
	}
}

func (tm *TeamManager) sendTeamInviteRe(p *PeerConn, retcode int32, inviterID, inviteeID int64) {
	if online, ok := tm.srv.roles.GetOnline(inviterID); ok && online.GateSID != 0 {
		_ = tm.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeTeamInviteRe, &uproto.TeamInviteRe{
			Retcode:    retcode,
			InviteeID:  inviteeID,
			UclientSid: online.UclientSid,
		})
		return
	}
	if p != nil {
		_ = p.SendProto(uproto.TypeTeamInviteRe, &uproto.TeamInviteRe{
			Retcode:   retcode,
			InviteeID: inviteeID,
		})
	}
}

// HandleTeamApply processes C2S TeamApply (601). Must be called from a goroutine.
func (tm *TeamManager) HandleTeamApply(p *PeerConn, body []byte) {
	var msg uproto.TeamApply
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	tm.applyToTeam(p, msg.ApplyerID, msg.DestRoleID)
}

func (tm *TeamManager) applyToTeam(p *PeerConn, applyerID, destRoleID int64) {
	applyer, ok := tm.srv.roles.GetOnline(applyerID)
	if !ok {
		return
	}
	tm.mu.RLock()
	if tm.roleTeam[applyerID] != 0 {
		tm.mu.RUnlock()
		tm.sendTeamApplyRe(p, ErrTeamAlreadyInTeam, applyerID, destRoleID, applyer.UclientSid)
		return
	}
	destTeamID := tm.roleTeam[destRoleID]
	t := tm.teams[destTeamID]
	if t == nil {
		tm.mu.RUnlock()
		tm.sendTeamApplyRe(p, ErrTeamNotFound, applyerID, destRoleID, applyer.UclientSid)
		return
	}
	if len(t.Members) >= MaxTeamMembers {
		tm.mu.RUnlock()
		tm.sendTeamApplyRe(p, ErrTeamFull, applyerID, destRoleID, applyer.UclientSid)
		return
	}
	leaderID := t.LeaderID
	tm.mu.RUnlock()

	leader, ok := tm.srv.roles.GetOnline(leaderID)
	if !ok || leader.GateSID == 0 {
		tm.sendTeamApplyRe(p, ErrTeamTargetOffline, applyerID, destRoleID, applyer.UclientSid)
		return
	}
	leaderGate := tm.srv.gates.Get(leader.GateSID)
	if leaderGate == nil {
		tm.sendTeamApplyRe(p, ErrTeamTargetOffline, applyerID, destRoleID, applyer.UclientSid)
		return
	}

	req := &uproto.TeamApplyRqstReq{
		ApplyerID:  applyerID,
		Name:       bytes.Clone(applyer.Name),
		Prof:       applyer.Prof,
		Level:      applyer.Level,
		LineID:     applyer.LineID,
		UclientSid: leader.UclientSid,
	}
	resBytes, err := leaderGate.CallRPCSync(uproto.TypeTeamApplyRqst, req, 25*time.Second)
	if err != nil {
		rc := ErrTeamRejected
		if errors.Is(err, errRPCTimeout) {
			rc = ErrTeamApplyTimeout
		}
		tm.sendTeamApplyRe(p, rc, applyerID, destRoleID, applyer.UclientSid)
		return
	}
	var rpcRes uproto.TeamApplyRqstRes
	if decodeProto(resBytes, &rpcRes) != nil {
		tm.sendTeamApplyRe(p, ErrTeamRejected, applyerID, destRoleID, applyer.UclientSid)
		return
	}
	if rpcRes.Retcode != 0 {
		tm.sendTeamApplyRe(p, ErrTeamRejected, applyerID, destRoleID, applyer.UclientSid)
		return
	}

	tm.finishJoinTeam(p, destTeamID, applyerID, destRoleID, true)
}

// HandleTeamInvite processes C2S TeamInvite (603). Must be called from a goroutine.
func (tm *TeamManager) HandleTeamInvite(p *PeerConn, body []byte) {
	var msg uproto.TeamInvite
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.InviterID == msg.InviteeID {
		return
	}
	inviter, ok := tm.srv.roles.GetOnline(msg.InviterID)
	if !ok {
		return
	}
	invitee, ok := tm.srv.roles.GetOnline(msg.InviteeID)
	if !ok || invitee.GateSID == 0 {
		tm.sendTeamInviteRe(p, ErrTeamTargetOffline, msg.InviterID, msg.InviteeID)
		return
	}

	tm.mu.RLock()
	inviterTeamID := tm.roleTeam[msg.InviterID]
	inviteeTeamID := tm.roleTeam[msg.InviteeID]
	var inviterTeam *TeamInfo
	if inviterTeamID != 0 {
		inviterTeam = tm.teams[inviterTeamID]
	}
	var teamFull bool
	var leaderID int64
	if inviterTeam != nil {
		teamFull = len(inviterTeam.Members) >= MaxTeamMembers
		leaderID = inviterTeam.LeaderID
	}
	tm.mu.RUnlock()

	if inviterTeam == nil && inviteeTeamID != 0 {
		tm.applyToTeam(p, msg.InviterID, msg.InviteeID)
		return
	}
	if inviteeTeamID != 0 {
		tm.sendTeamInviteRe(p, ErrTeamAlreadyInTeam, msg.InviterID, msg.InviteeID)
		return
	}
	if inviterTeam != nil && teamFull {
		tm.sendTeamInviteRe(p, ErrTeamFull, msg.InviterID, msg.InviteeID)
		return
	}

	// Non-leader inviting another player must first get approval from the leader.
	if inviterTeam != nil && leaderID != msg.InviterID {
		leader, lOK := tm.srv.roles.GetOnline(leaderID)
		if !lOK || leader.GateSID == 0 {
			tm.sendTeamInviteRe(p, ErrTeamTargetOffline, msg.InviterID, msg.InviteeID)
			return
		}
		leaderGate := tm.srv.gates.Get(leader.GateSID)
		if leaderGate == nil {
			tm.sendTeamInviteRe(p, ErrTeamTargetOffline, msg.InviterID, msg.InviteeID)
			return
		}
		nResBytes, err := leaderGate.CallRPCSync(uproto.TypeTeamInviteNotify, &uproto.TeamInviteNotifyReq{
			TeamID:      inviterTeamID,
			InviterID:   msg.InviterID,
			InviteeID:   msg.InviteeID,
			InviteeName: bytes.Clone(invitee.Name),
			UclientSid:  leader.UclientSid,
		}, 25*time.Second)
		if err != nil {
			rc := ErrTeamRejected
			if errors.Is(err, errRPCTimeout) {
				rc = ErrTeamInviteTimeout
			}
			tm.sendTeamInviteRe(p, rc, msg.InviterID, msg.InviteeID)
			return
		}
		var nRes uproto.TeamInviteNotifyRes
		if decodeProto(nResBytes, &nRes) != nil || nRes.Retcode != 0 {
			tm.sendTeamInviteRe(p, ErrTeamRejected, msg.InviterID, msg.InviteeID)
			return
		}
		if curInviter, on := tm.srv.roles.GetOnline(msg.InviterID); on && curInviter.GateSID != 0 {
			nw := gnet.NewWriter(16)
			nw.U8(1)
			nw.I64(msg.InviteeID)
			_ = tm.srv.gates.SendProtoToGate(curInviter.GateSID, uproto.TypeTeamMessageNotify, &uproto.TeamMessageNotify{
				Channel:     2,
				MessageType: 3,
				Data:        nw.Bytes(),
				UclientSid:  curInviter.UclientSid,
			})
		}
	}

	inviteeGate := tm.srv.gates.Get(invitee.GateSID)
	if inviteeGate == nil {
		tm.sendTeamInviteRe(p, ErrTeamTargetOffline, msg.InviterID, msg.InviteeID)
		return
	}
	resBytes, err := inviteeGate.CallRPCSync(uproto.TypeTeamInviteRqst, &uproto.TeamInviteRqstReq{
		InviterID:  msg.InviterID,
		Name:       bytes.Clone(inviter.Name),
		Prof:       inviter.Prof,
		Level:      inviter.Level,
		LineID:     inviter.LineID,
		UclientSid: invitee.UclientSid,
	}, 25*time.Second)
	if err != nil {
		rc := ErrTeamRejected
		if errors.Is(err, errRPCTimeout) {
			rc = ErrTeamInviteTimeout
		}
		tm.sendTeamInviteRe(p, rc, msg.InviterID, msg.InviteeID)
		return
	}
	var rpcRes uproto.TeamInviteRqstRes
	if decodeProto(resBytes, &rpcRes) != nil || rpcRes.Retcode != 0 {
		tm.sendTeamInviteRe(p, ErrTeamRejected, msg.InviterID, msg.InviteeID)
		return
	}

	tm.finishInviteAccept(p, msg.InviterID, msg.InviteeID)
}

func (tm *TeamManager) finishInviteAccept(p *PeerConn, inviterID, inviteeID int64) {
	inviter, ok1 := tm.srv.roles.GetOnline(inviterID)
	invitee, ok2 := tm.srv.roles.GetOnline(inviteeID)
	if !ok1 || !ok2 {
		if ok1 {
			tm.sendTeamInviteRe(p, ErrTeamTargetOffline, inviterID, inviteeID)
		}
		return
	}

	tm.mu.Lock()
	if tm.roleTeam[inviteeID] != 0 {
		tm.mu.Unlock()
		tm.sendTeamInviteRe(p, ErrTeamAlreadyInTeam, inviterID, inviteeID)
		return
	}
	inviterTID := tm.roleTeam[inviterID]
	t := tm.teams[inviterTID]
	if t == nil {
		teamID := tm.allocTeamIDLocked()
		t = &TeamInfo{
			ID:              teamID,
			LeaderID:        inviterID,
			TeamType:        0,
			Members:         []int64{inviterID, inviteeID},
			MemberSnapshots: make(map[int64]uproto.TeamMember),
			MemberStatus:    make(map[int64]uproto.TeamMemberInfo),
			OfflineSince:    make(map[int64]time.Time),
			InstMembers:     make(map[int64]bool),
		}
		tm.teams[teamID] = t
		tm.roleTeam[inviterID] = teamID
		tm.roleTeam[inviteeID] = teamID
		members := tm.refreshSnapshotsLocked(t)
		tm.mu.Unlock()

		tm.sendListToRole(t, members, inviter)
		tm.sendListToRole(t, members, invitee)
		tm.broadcastLineTeamStatus(t.ID, t.LeaderID, inviterID, t.TeamType, TeamStatusCreate, uint8(len(members)), inviter.LineID)
		tm.broadcastLineTeamStatus(t.ID, t.LeaderID, inviteeID, t.TeamType, TeamStatusJoin, uint8(len(members)), invitee.LineID)
		tm.sendTeamInviteRe(p, ErrTeamSuccess, inviterID, inviteeID)
		_ = tm.srv.gates.SendProtoToGate(invitee.GateSID, uproto.TypeTeamInviteRe, &uproto.TeamInviteRe{
			Retcode:    ErrTeamSuccess,
			InviteeID:  inviteeID,
			UclientSid: invitee.UclientSid,
		})
		return
	}
	tm.mu.Unlock()

	if tm.finishJoinTeam(p, inviterTID, inviteeID, inviterID, false) {
		tm.sendTeamInviteRe(p, ErrTeamSuccess, inviterID, inviteeID)
		_ = tm.srv.gates.SendProtoToGate(invitee.GateSID, uproto.TypeTeamInviteRe, &uproto.TeamInviteRe{
			Retcode:    ErrTeamSuccess,
			InviteeID:  inviteeID,
			UclientSid: invitee.UclientSid,
		})
	} else {
		tm.sendTeamInviteRe(p, ErrTeamFull, inviterID, inviteeID)
	}
}

func (tm *TeamManager) finishJoinTeam(p *PeerConn, teamID, joinerID, destRoleID int64, isApply bool) bool {
	joiner, ok := tm.srv.roles.GetOnline(joinerID)
	if !ok {
		return false
	}

	tm.mu.Lock()
	if tm.roleTeam[joinerID] != 0 {
		tm.mu.Unlock()
		if isApply {
			tm.sendTeamApplyRe(p, ErrTeamAlreadyInTeam, joinerID, destRoleID, joiner.UclientSid)
		}
		return false
	}
	t := tm.teams[teamID]
	if t == nil {
		tm.mu.Unlock()
		if isApply {
			tm.sendTeamApplyRe(p, ErrTeamNotFound, joinerID, destRoleID, joiner.UclientSid)
		}
		return false
	}
	if len(t.Members) >= MaxTeamMembers {
		tm.mu.Unlock()
		if isApply {
			tm.sendTeamApplyRe(p, ErrTeamFull, joinerID, destRoleID, joiner.UclientSid)
		}
		return false
	}

	t.Members = append(t.Members, joinerID)
	delete(t.OfflineSince, joinerID)
	tm.roleTeam[joinerID] = t.ID
	members := tm.refreshSnapshotsLocked(t)
	joinSnap := t.MemberSnapshots[joinerID]
	otherIDs := make([]int64, 0, len(t.Members)-1)
	for _, id := range t.Members {
		if id != joinerID {
			otherIDs = append(otherIDs, id)
		}
	}
	leaderID := t.LeaderID
	teamType := t.TeamType
	instLine := t.InstLineID
	instID := t.InstID
	tm.mu.Unlock()

	tm.sendListToRole(t, members, joiner)
	for _, o := range tm.collectOnlineTargets(otherIDs, 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamJoinMember, &uproto.TeamJoinMember{
			TeamID:     teamID,
			Member:     joinSnap,
			UclientSid: o.UclientSid,
		})
	}
	tm.broadcastLineTeamStatus(teamID, leaderID, joinerID, teamType, TeamStatusJoin, uint8(len(members)), joiner.LineID)
	if instID > 0 && instLine > 0 {
		_ = tm.srv.lines.SendProtoToLine(instLine, uproto.TypeTeamInstanceInfo, &uproto.TeamInstanceInfo{
			TeamID:     teamID,
			LineID:     instLine,
			InstanceID: instID,
			Oper:       1,
		})
	}
	if isApply {
		tm.sendTeamApplyRe(p, ErrTeamSuccess, joinerID, destRoleID, joiner.UclientSid)
	}
	return true
}

// HandleTeamLeave processes C2S TeamLeave (611): leave, kick, or disband.
func (tm *TeamManager) HandleTeamLeave(p *PeerConn, body []byte) {
	var msg uproto.TeamLeave
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	tm.mu.Lock()
	teamID := tm.roleTeam[msg.Roleid]
	t := tm.teams[teamID]
	if t == nil {
		tm.mu.Unlock()
		return
	}

	leaverID := msg.Roleid
	reason := int32(0)
	if msg.DestRoleID > 0 && msg.DestRoleID != msg.Roleid {
		if t.LeaderID != msg.Roleid || !t.hasMember(msg.DestRoleID) {
			tm.mu.Unlock()
			return
		}
		leaverID = msg.DestRoleID
		reason = 1 // kicked
	} else if msg.Reason == 2 && t.LeaderID == msg.Roleid {
		tm.dismissLocked(t, 2)
		tm.mu.Unlock()
		return
	}

	if len(t.Members) <= 2 {
		tm.dismissLocked(t, 2)
		tm.mu.Unlock()
		return
	}
	tm.removeMemberLocked(t, leaverID, reason)
	tm.mu.Unlock()
}

func (tm *TeamManager) dismissLocked(t *TeamInfo, reason int32) {
	oldLeader := t.LeaderID
	allIDs := append([]int64(nil), t.Members...)
	for _, id := range allIDs {
		delete(tm.roleTeam, id)
	}
	delete(tm.teams, t.ID)

	targets := tm.collectOnlineTargets(allIDs, 0)
	teamID := t.ID
	teamType := t.TeamType

	for _, o := range targets {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamLeaveRe, &uproto.TeamLeaveRe{
			Retcode:     ErrTeamSuccess,
			TeamID:      teamID,
			LeaverID:    oldLeader,
			NewLeaderID: oldLeader,
			Reason:      reason,
			UclientSid:  o.UclientSid,
		})
	}
	tm.broadcastLineTeamStatus(teamID, oldLeader, 0, teamType, TeamStatusDismiss, 0, 0)
	if tm.srv.platform != nil {
		for _, id := range allIDs {
			tm.srv.platform.OnTeamDismissedOrLeft(id, teamID)
		}
	}
}

func (tm *TeamManager) removeMemberLocked(t *TeamInfo, leaverID int64, reason int32) {
	kept := t.Members[:0]
	for _, id := range t.Members {
		if id != leaverID {
			kept = append(kept, id)
		}
	}
	t.Members = kept
	delete(t.MemberSnapshots, leaverID)
	delete(t.MemberStatus, leaverID)
	delete(t.OfflineSince, leaverID)
	delete(t.InstMembers, leaverID)
	delete(tm.roleTeam, leaverID)
	t.removePlatformMember(leaverID) // team_platform.go

	oldLeader := t.LeaderID
	leaderChanged := false
	if leaverID == t.LeaderID && len(t.Members) > 0 {
		newLeader := t.Members[0]
		for _, id := range t.Members {
			if _, on := tm.srv.roles.GetOnline(id); on {
				newLeader = id
				break
			}
		}
		if newLeader != t.LeaderID {
			t.LeaderID = newLeader
			leaderChanged = true
		}
	}

	notifyIDs := append([]int64(nil), t.Members...)
	notifyIDs = append(notifyIDs, leaverID)
	targets := tm.collectOnlineTargets(notifyIDs, 0)
	for _, o := range targets {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamLeaveRe, &uproto.TeamLeaveRe{
			Retcode:     ErrTeamSuccess,
			TeamID:      t.ID,
			LeaverID:    leaverID,
			NewLeaderID: t.LeaderID,
			Reason:      reason,
			UclientSid:  o.UclientSid,
		})
	}
	tm.broadcastLineTeamStatus(t.ID, t.LeaderID, leaverID, t.TeamType, TeamStatusLeave, uint8(len(t.Members)), 0)
	if leaderChanged {
		for _, o := range tm.collectOnlineTargets(t.Members, 0) {
			_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamAbdicateRe, &uproto.TeamAbdicateRe{
				Retcode:     ErrTeamSuccess,
				TeamID:      t.ID,
				OldLeaderID: oldLeader,
				NewLeaderID: t.LeaderID,
				UclientSid:  o.UclientSid,
			})
		}
		tm.broadcastLineTeamStatus(t.ID, t.LeaderID, t.LeaderID, t.TeamType, TeamStatusAbdicate, uint8(len(t.Members)), 0)
	}
	if tm.srv.platform != nil {
		tm.srv.platform.OnTeamDismissedOrLeft(leaverID, t.ID)
	}
}

// HandleTeamAbdicate processes C2S TeamAbdicate (619).
func (tm *TeamManager) HandleTeamAbdicate(p *PeerConn, body []byte) {
	var msg uproto.TeamAbdicate
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.CandidateID <= 0 || msg.CandidateID == msg.Roleid {
		return
	}
	if _, ok := tm.srv.roles.GetOnline(msg.CandidateID); !ok {
		return
	}
	tm.mu.Lock()
	t := tm.teams[tm.roleTeam[msg.Roleid]]
	if t == nil || t.LeaderID != msg.Roleid || !t.hasMember(msg.CandidateID) {
		tm.mu.Unlock()
		return
	}
	oldLeader := t.LeaderID
	t.LeaderID = msg.CandidateID
	members := append([]int64(nil), t.Members...)
	teamID := t.ID
	teamType := t.TeamType
	tm.mu.Unlock()

	for _, o := range tm.collectOnlineTargets(members, 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamAbdicateRe, &uproto.TeamAbdicateRe{
			Retcode:     ErrTeamSuccess,
			TeamID:      teamID,
			OldLeaderID: oldLeader,
			NewLeaderID: msg.CandidateID,
			UclientSid:  o.UclientSid,
		})
	}
	tm.broadcastLineTeamStatus(teamID, msg.CandidateID, msg.CandidateID, teamType, TeamStatusAbdicate, uint8(len(members)), 0)
	if tm.srv.platform != nil {
		tm.srv.platform.arenaOnTeamChangeLeader(teamID, oldLeader, msg.CandidateID) // platform_arena.go
	}
}

// HandleTeamInstanceReset processes C2S TeamInstanceReset (613).
func (tm *TeamManager) HandleTeamInstanceReset(p *PeerConn, body []byte) {
	var msg uproto.TeamInstanceReset
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	online, hasOnline := tm.srv.roles.GetOnline(msg.Roleid)
	replyErr := func(rc int32) {
		if hasOnline && online.GateSID != 0 {
			_ = tm.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeTeamInstanceResetRe, &uproto.TeamInstanceResetRe{
				Retcode:    rc,
				Roleid:     msg.Roleid,
				UclientSid: online.UclientSid,
			})
		} else if p != nil {
			_ = p.SendProto(uproto.TypeTeamInstanceResetRe, &uproto.TeamInstanceResetRe{
				Retcode: rc,
				Roleid:  msg.Roleid,
			})
		}
	}

	tm.mu.RLock()
	t := tm.teams[tm.roleTeam[msg.Roleid]]
	if t == nil || t.LeaderID != msg.Roleid {
		tm.mu.RUnlock()
		replyErr(ErrTeamResetNotLeader)
		return
	}
	if t.InstID == 0 || t.InstLineID <= 0 {
		tm.mu.RUnlock()
		replyErr(ErrTeamResetNoInstance)
		return
	}
	if len(t.InstMembers) > 0 {
		tm.mu.RUnlock()
		replyErr(ErrTeamResetMemberInInst)
		return
	}
	teamID := t.ID
	lineID := t.InstLineID
	instID := t.InstID
	tm.mu.RUnlock()

	if !tm.srv.lines.SendProtoToLine(lineID, uproto.TypeGTeamInstanceReset, &uproto.GTeamInstanceReset{
		TeamID:     teamID,
		Roleid:     msg.Roleid,
		LineID:     lineID,
		InstanceID: instID,
	}) {
		replyErr(ErrTeamResetNoInstance)
	}
}

// HandleGTeamInstanceResetRe processes GS GTeamInstanceReset_Re (618).
func (tm *TeamManager) HandleGTeamInstanceResetRe(body []byte) {
	var msg uproto.GTeamInstanceResetRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var notifyIDs []int64
	if msg.Retcode == 0 {
		tm.mu.Lock()
		t := tm.teams[msg.TeamID]
		if t != nil && (msg.InstanceID == 0 || t.InstID == msg.InstanceID) {
			t.InstLineID = 0
			t.InstID = 0
			t.InstTemplID = 0
			t.InstTaskID = 0
			clear(t.InstMembers)
			notifyIDs = append([]int64(nil), t.Members...)
		}
		tm.mu.Unlock()
	}
	if len(notifyIDs) > 0 {
		tm.srv.lines.BroadcastProto(uproto.TypeTeamInstanceInfo, &uproto.TeamInstanceInfo{
			TeamID:     msg.TeamID,
			LineID:     msg.LineID,
			InstanceID: msg.InstanceID,
			Oper:       teamInstOperClose,
		}, 0)
		for _, o := range tm.collectOnlineTargets(notifyIDs, 0) {
			_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamInstanceNotify, &uproto.TeamInstanceNotify{
				TeamID:     msg.TeamID,
				LineID:     0,
				InstanceID: 0,
				TemplID:    0,
				UclientSid: o.UclientSid,
			})
		}
	}
	if online, ok := tm.srv.roles.GetOnline(msg.Roleid); ok && online.GateSID != 0 {
		_ = tm.srv.gates.SendProtoToGate(online.GateSID, uproto.TypeTeamInstanceResetRe, &uproto.TeamInstanceResetRe{
			Retcode:    msg.Retcode,
			Roleid:     msg.Roleid,
			UclientSid: online.UclientSid,
		})
	}
}

// HandleGTeamMemberInfo processes GS GTeamMemberInfo (621).
func (tm *TeamManager) HandleGTeamMemberInfo(body []byte) {
	var msg uproto.GTeamMemberInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	tm.mu.Lock()
	t := tm.teams[msg.TeamID]
	if t == nil {
		t = tm.teams[tm.roleTeam[msg.Roleid]]
	}
	var memberIDs []int64
	var teamID int64
	if t != nil {
		teamID = t.ID
		t.MemberStatus[msg.Roleid] = msg.Info
		memberIDs = append([]int64(nil), t.Members...)
	}
	tm.mu.Unlock()
	if len(memberIDs) == 0 {
		return
	}
	infos := []uproto.TeamMemberInfo{msg.Info}
	for _, o := range tm.collectOnlineTargets(memberIDs, 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamMemberInfoNotify, &uproto.TeamMemberInfoNotify{
			TeamID:     teamID,
			Infos:      infos,
			UclientSid: o.UclientSid,
		})
	}
}

// Oper of GInstanceTeamInfo / TeamInstanceInfo as the GS uses it: 1 (and 3) the
// team has this instance, 2 the instance closed. A GS ignores 0.
const (
	teamInstOperNone  uint8 = 0
	teamInstOperOpen  uint8 = 1
	teamInstOperClose uint8 = 2
)

// HandleGInstanceTeamInfo processes GS GInstanceTeamInfo (659).
func (tm *TeamManager) HandleGInstanceTeamInfo(lineID int32, body []byte) {
	var msg uproto.GInstanceTeamInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	tm.mu.Lock()
	t := tm.teams[msg.TeamID]
	var memberIDs []int64
	var instLine int32
	var instID uint32
	var templID int32
	stale := false
	if t != nil {
		if msg.Oper != teamInstOperNone && msg.Oper != teamInstOperClose {
			t.InstLineID = lineID
			t.InstID = msg.InstanceID
			t.InstTemplID = msg.TemplID
		} else if t.InstID == msg.InstanceID || msg.InstanceID == 0 {
			t.InstLineID = 0
			t.InstID = 0
			t.InstTemplID = 0
			t.InstTaskID = 0
			clear(t.InstMembers)
		} else {
			stale = true // an older instance closed: the team already has another one
		}
		instLine = t.InstLineID
		instID = t.InstID
		templID = t.InstTemplID
		memberIDs = append([]int64(nil), t.Members...)
	}
	tm.mu.Unlock()
	if stale {
		return
	}

	tm.srv.lines.BroadcastProto(uproto.TypeTeamInstanceInfo, &uproto.TeamInstanceInfo{
		TeamID:     msg.TeamID,
		LineID:     lineID,
		InstanceID: msg.InstanceID,
		Oper:       msg.Oper,
	}, 0)
	for _, o := range tm.collectOnlineTargets(memberIDs, 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamInstanceNotify, &uproto.TeamInstanceNotify{
			TeamID:     msg.TeamID,
			LineID:     instLine,
			InstanceID: instID,
			TemplID:    templID,
			UclientSid: o.UclientSid,
		})
	}
}

// HandleTeamInstanceEnter tracks members entering a team instance (661).
func (tm *TeamManager) HandleTeamInstanceEnter(body []byte) {
	var msg uproto.TeamInstanceEnter
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	tm.mu.Lock()
	if t := tm.teams[msg.TeamID]; t != nil {
		t.InstMembers[msg.Roleid] = true
	}
	tm.mu.Unlock()
}

// HandleTeamInstanceLeave tracks members leaving a team instance (662).
func (tm *TeamManager) HandleTeamInstanceLeave(body []byte) {
	var msg uproto.TeamInstanceLeave
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	tm.mu.Lock()
	if t := tm.teams[msg.TeamID]; t != nil {
		delete(t.InstMembers, msg.Roleid)
	}
	tm.mu.Unlock()
}

// HandleGTeamPickup forwards GS loot drop notices (625 -> 624) to team recipients.
func (tm *TeamManager) HandleGTeamPickup(body []byte) {
	var msg uproto.GTeamPickup
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	targets := msg.NotifyRoles
	if len(targets) == 0 {
		targets = tm.MemberIDs(msg.TeamID)
	}
	for _, o := range tm.collectOnlineTargets(targets, 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamPickup, &uproto.TeamPickup{
			TeamID:     msg.TeamID,
			Roleid:     msg.Roleid,
			ItemTID:    msg.ItemTID,
			Count:      msg.Count,
			UclientSid: o.UclientSid,
		})
	}
}

// HandleGTeamNotifyAddVital forwards GS vital notices (627 -> 629) to teammates.
func (tm *TeamManager) HandleGTeamNotifyAddVital(body []byte) {
	var msg uproto.GTeamNotifyAddVital
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	teamID := tm.TeamIDOf(msg.Roleid)
	if teamID == 0 {
		return
	}
	for _, o := range tm.collectOnlineTargets(tm.MemberIDs(teamID), 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamNotifyAddVital, &uproto.TeamNotifyAddVital{
			TeamID:     teamID,
			Roleid:     msg.Roleid,
			Flag:       msg.Flag,
			Vital:      msg.Vital,
			Cost:       msg.Cost,
			UclientSid: o.UclientSid,
		})
	}
}

// HandleGTeamNotifyResetInstanceTimes forwards GS instance reset count notices (628 -> 630).
func (tm *TeamManager) HandleGTeamNotifyResetInstanceTimes(body []byte) {
	var msg uproto.GTeamNotifyResetInstanceTimes
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	teamID := tm.TeamIDOf(msg.Roleid)
	if teamID == 0 {
		return
	}
	for _, o := range tm.collectOnlineTargets(tm.MemberIDs(teamID), 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamNotifyResetInstanceTimes, &uproto.TeamNotifyResetInstanceTimes{
			TeamID:     teamID,
			Roleid:     msg.Roleid,
			TIDs:       msg.TIDs,
			Cost:       msg.Cost,
			UclientSid: o.UclientSid,
		})
	}
}

// HandleTeamChat routes GS TeamChat (120) via Gate ChatMultiCast (109).
func (tm *TeamManager) HandleTeamChat(body []byte) {
	var msg uproto.TeamChat
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	teamID := msg.TeamID
	if teamID == 0 {
		teamID = tm.TeamIDOf(msg.SrcRoleid)
	}
	if teamID == 0 {
		return
	}
	tm.multicastChat(teamID, msg.Channel, msg.Emotion, msg.SrcVip, msg.SrcRoleid, msg.Msg, msg.Data)
}

// HandlePublicTeamChat routes PublicChat channel 2 via Gate ChatMultiCast (109).
func (tm *TeamManager) HandlePublicTeamChat(msg *uproto.PublicChat) {
	teamID := tm.TeamIDOf(msg.Roleid)
	if teamID == 0 {
		return
	}
	vip := msg.SrcVip
	if o, ok := tm.srv.roles.GetOnline(msg.Roleid); ok && o.VipLevel > vip {
		vip = o.VipLevel
	}
	tm.multicastChat(teamID, msg.Channel, msg.Emotion, vip, msg.Roleid, msg.Msg, msg.Data)
}

func (tm *TeamManager) multicastChat(teamID int64, channel, emotion, vip uint8, srcRoleID int64, msgText, data []byte) {
	byGate := make(map[uint32][]uproto.Player)
	for _, o := range tm.collectOnlineTargets(tm.MemberIDs(teamID), 0) {
		byGate[o.GateSID] = append(byGate[o.GateSID], uproto.Player{
			Roleid:     o.RoleID,
			UclientSid: o.UclientSid,
		})
	}
	for gateSID, plist := range byGate {
		_ = tm.srv.gates.SendProtoToGate(gateSID, uproto.TypeChatMultiCast, &uproto.ChatMultiCast{
			Playerlist: plist,
			Channel:    channel,
			Emotion:    emotion,
			SrcVip:     vip,
			SrcRoleid:  srcRoleID,
			Msg:        msgText,
			Data:       data,
		})
	}
}

// --- Role / Line lifecycle hooks ---

// OnRoleEnterWorld syncs team state to a reconnecting/logging-in role and notifies teammates & GS lines.
func (tm *TeamManager) OnRoleEnterWorld(roleID int64) {
	online, ok := tm.srv.roles.GetOnline(roleID)
	if !ok {
		return
	}
	tm.mu.Lock()
	t := tm.teams[tm.roleTeam[roleID]]
	if t == nil {
		tm.mu.Unlock()
		return
	}
	delete(t.OfflineSince, roleID)
	members := tm.refreshSnapshotsLocked(t)
	otherIDs := make([]int64, 0, len(t.Members)-1)
	for _, id := range t.Members {
		if id != roleID {
			otherIDs = append(otherIDs, id)
		}
	}
	teamID := t.ID
	leaderID := t.LeaderID
	teamType := t.TeamType
	instLine := t.InstLineID
	instID := t.InstID
	tm.mu.Unlock()

	tm.sendListToRole(t, members, online)
	for _, o := range tm.collectOnlineTargets(otherIDs, 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamLineNotify, &uproto.TeamLineNotify{
			TeamID:     teamID,
			Roleid:     roleID,
			LineID:     online.LineID,
			UclientSid: o.UclientSid,
		})
	}
	tm.broadcastLineTeamStatus(teamID, leaderID, roleID, teamType, TeamStatusJoin, uint8(len(members)), online.LineID)
	if instID > 0 && instLine > 0 {
		_ = tm.srv.lines.SendProtoToLine(instLine, uproto.TypeTeamInstanceInfo, &uproto.TeamInstanceInfo{
			TeamID:     teamID,
			LineID:     instLine,
			InstanceID: instID,
			Oper:       teamInstOperOpen,
		})
	}
}

// OnRoleLineChanged notifies teammates when a member switches lines.
func (tm *TeamManager) OnRoleLineChanged(roleID int64, newLineID int32) {
	tm.mu.Lock()
	t := tm.teams[tm.roleTeam[roleID]]
	if t == nil {
		tm.mu.Unlock()
		return
	}
	if snap, ok := t.MemberSnapshots[roleID]; ok {
		snap.LineID = newLineID
		t.MemberSnapshots[roleID] = snap
	}
	otherIDs := make([]int64, 0, len(t.Members)-1)
	for _, id := range t.Members {
		if id != roleID {
			otherIDs = append(otherIDs, id)
		}
	}
	teamID := t.ID
	tm.mu.Unlock()

	for _, o := range tm.collectOnlineTargets(otherIDs, 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamLineNotify, &uproto.TeamLineNotify{
			TeamID:     teamID,
			Roleid:     roleID,
			LineID:     newLineID,
			UclientSid: o.UclientSid,
		})
	}
}

// OnRoleSyncData broadcasts prof/level/league updates (623) to teammates.
func (tm *TeamManager) OnRoleSyncData(roleID int64, prof, level uint8, leagueID int64) {
	tm.mu.Lock()
	t := tm.teams[tm.roleTeam[roleID]]
	if t == nil {
		tm.mu.Unlock()
		return
	}
	if snap, ok := t.MemberSnapshots[roleID]; ok {
		snap.Prof = prof
		snap.Level = level
		snap.LeagueID = leagueID
		t.MemberSnapshots[roleID] = snap
	}
	memberIDs := append([]int64(nil), t.Members...)
	tm.mu.Unlock()

	for _, o := range tm.collectOnlineTargets(memberIDs, 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamMemberNotify, &uproto.TeamMemberNotify{
			Roleid:     roleID,
			Prof:       prof,
			Level:      level,
			LeagueID:   leagueID,
			UclientSid: o.UclientSid,
		})
	}
}

// Team member line ids shown to the client (original TeamInfo::RoleOffline).
// The client draws line 0 as offline and line -1 as "Опека" (robot/guard), so
// -1 is only used for a member who left for another cluster.
const (
	teamLineOffline int32 = 0
	teamLineAway    int32 = -1
)

// Offline modes of the original TeamInfo::RoleOffline.
const (
	// TeamOfflineKeepLeader: the GS logged the role out (line 0), leader stays.
	TeamOfflineKeepLeader = 0
	// TeamOfflineChangeLeader: the account/gate is gone (line 0) and a leader
	// passes leadership to the next online member.
	TeamOfflineChangeLeader = 1
	// TeamOfflineCross: the role moved to another cluster (line -1).
	TeamOfflineCross = 3
)

// OnRoleOffline marks a member offline (line 0), leaves instance, and auto-abdicates if leader.
func (tm *TeamManager) OnRoleOffline(roleID int64) {
	tm.OnRoleOfflineMode(roleID, TeamOfflineChangeLeader)
}

// OnRoleOfflineMode is OnRoleOffline with the original offline mode.
func (tm *TeamManager) OnRoleOfflineMode(roleID int64, mode int) {
	if roleID <= 0 {
		return
	}
	tm.mu.Lock()
	t := tm.teams[tm.roleTeam[roleID]]
	if t == nil {
		tm.mu.Unlock()
		return
	}
	offLine := teamLineOffline
	if mode == TeamOfflineCross {
		offLine = teamLineAway
	}
	t.OfflineSince[roleID] = time.Now()
	delete(t.InstMembers, roleID)
	if snap, ok := t.MemberSnapshots[roleID]; ok {
		snap.LineID = offLine
		t.MemberSnapshots[roleID] = snap
	}
	otherIDs := make([]int64, 0, len(t.Members)-1)
	for _, id := range t.Members {
		if id != roleID {
			otherIDs = append(otherIDs, id)
		}
	}
	oldLeader := t.LeaderID
	newLeader := oldLeader
	leaderChanged := false
	if roleID == t.LeaderID && mode != TeamOfflineKeepLeader {
		for _, id := range otherIDs {
			if _, on := tm.srv.roles.GetOnline(id); on {
				t.LeaderID = id
				newLeader = id
				leaderChanged = true
				break
			}
		}
	}
	teamID := t.ID
	teamType := t.TeamType
	memberCount := uint8(len(t.Members))
	tm.mu.Unlock()

	for _, o := range tm.collectOnlineTargets(otherIDs, 0) {
		_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamLineNotify, &uproto.TeamLineNotify{
			TeamID:     teamID,
			Roleid:     roleID,
			LineID:     offLine,
			UclientSid: o.UclientSid,
		})
		if leaderChanged {
			_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamAbdicateRe, &uproto.TeamAbdicateRe{
				Retcode:     ErrTeamSuccess,
				TeamID:      teamID,
				OldLeaderID: oldLeader,
				NewLeaderID: newLeader,
				UclientSid:  o.UclientSid,
			})
		}
	}
	if leaderChanged {
		tm.broadcastLineTeamStatus(teamID, newLeader, newLeader, teamType, TeamStatusAbdicate, memberCount, 0)
	}
}

// OnLineDisconnect clears team instance pointers hosted on disconnected GS lineID.
func (tm *TeamManager) OnLineDisconnect(lineID int32) {
	if lineID <= 0 {
		return
	}
	type cleared struct {
		teamID    int64
		instID    uint32
		memberIDs []int64
	}
	var items []cleared

	tm.mu.Lock()
	for _, t := range tm.teams {
		if t.InstLineID == lineID && t.InstID > 0 {
			items = append(items, cleared{
				teamID:    t.ID,
				instID:    t.InstID,
				memberIDs: append([]int64(nil), t.Members...),
			})
			t.InstLineID = 0
			t.InstID = 0
			t.InstTemplID = 0
			t.InstTaskID = 0
			clear(t.InstMembers)
		}
	}
	tm.mu.Unlock()

	for _, it := range items {
		tm.srv.lines.BroadcastProto(uproto.TypeTeamInstanceInfo, &uproto.TeamInstanceInfo{
			TeamID:     it.teamID,
			LineID:     lineID,
			InstanceID: it.instID,
			Oper:       teamInstOperClose,
		}, 0)
		for _, o := range tm.collectOnlineTargets(it.memberIDs, 0) {
			_ = tm.srv.gates.SendProtoToGate(o.GateSID, uproto.TypeTeamInstanceNotify, &uproto.TeamInstanceNotify{
				TeamID:     it.teamID,
				LineID:     0,
				InstanceID: 0,
				TemplID:    0,
				UclientSid: o.UclientSid,
			})
		}
	}
}

// CleanupStale removes members offline past teamOfflineExpire (dismissing <2-member teams).
func (tm *TeamManager) CleanupStale(now time.Time) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	teamIDs := make([]int64, 0, len(tm.teams))
	for id := range tm.teams {
		teamIDs = append(teamIDs, id)
	}
	for _, tid := range teamIDs {
		t := tm.teams[tid]
		if t == nil {
			continue
		}
		var expired []int64
		for id, since := range t.OfflineSince {
			if _, on := tm.srv.roles.GetOnline(id); on {
				delete(t.OfflineSince, id)
				continue
			}
			if now.Sub(since) >= teamOfflineExpire {
				expired = append(expired, id)
			}
		}
		for _, id := range expired {
			if len(t.Members) <= 2 {
				tm.dismissLocked(t, 2)
				break
			}
			tm.removeMemberLocked(t, id, 0)
		}
	}
	if len(teamIDs) > 0 {
		log.Printf("ctrl[team] cleanup sweep checked=%d active=%d", len(teamIDs), len(tm.teams))
	}
}
