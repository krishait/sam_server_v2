package ctrl

import (
	"bytes"
	"sync"
	"time"

	"samnet/internal/uproto"
)

const (
	FriendStAddedByResponder int32 = 0
	FriendStAddedToBlack     int32 = 1
	FriendStOnlineNotice     int32 = 2
	FriendStIsAddRequestor   int32 = 3
	FriendStObserved         int32 = 4

	MsgOrientIn  uint8 = 0
	MsgOrientOut uint8 = 1

	NotifyFlagFriendChat uint32 = 1
	NotifyFlagMail       uint32 = 2

	maxFriends     = 100
	maxTempFriends = 50
	maxBlacklist   = 100
	maxEnemies     = 50
	maxMsgQueueLen = 50
)

// SocialManager coordinates friends, temporary friends, blacklist, enemies,
// player extra info, mail blocking, private chat routing, and message boards.
type SocialManager struct {
	srv       *Server
	mu        sync.Mutex
	friendVer map[int64]int32
}

func newSocialManager(srv *Server) *SocialManager {
	return &SocialManager{
		srv:       srv,
		friendVer: make(map[int64]int32),
	}
}

func (m *SocialManager) bumpFriendVer(roleID int64) int32 {
	m.mu.Lock()
	v := m.friendVer[roleID] + 1
	if v <= 0 {
		v = 1
	}
	m.friendVer[roleID] = v
	m.mu.Unlock()
	return v
}

func (m *SocialManager) nextFriendVerFor(roleID int64, clientVer int32) int32 {
	m.mu.Lock()
	v := m.friendVer[roleID]
	if v <= 0 {
		v = 1
	}
	if v == clientVer {
		v++
		if v <= 0 {
			v = 1
		}
	}
	m.friendVer[roleID] = v
	m.mu.Unlock()
	return v
}

func (m *SocialManager) replyGate(p *PeerConn, roleID int64, typeID uint32, msg gnetEncoder) {
	if online, ok := m.srv.roles.GetOnline(roleID); ok && online.GateSID != 0 {
		_ = m.srv.gates.SendProtoToGate(online.GateSID, typeID, msg)
		return
	}
	if p != nil {
		_ = p.SendProto(typeID, msg)
	}
}

func (m *SocialManager) sendFriendStatus(targetRoleID int64, status int32, srcRoleID int64, name []byte, level, prof, gender uint8) {
	target, ok := m.srv.roles.GetOnline(targetRoleID)
	if !ok || target.GateSID == 0 {
		return
	}
	_ = m.srv.gates.SendProtoToGate(target.GateSID, uproto.TypeFriendStatus, &uproto.FriendStatus{
		Status:     status,
		UclientSid: target.UclientSid,
		Roleid:     srcRoleID,
		Name:       name,
		Level:      level,
		Prof:       prof,
		Gender:     gender,
	})
}

func (m *SocialManager) syncSocialInfoToGS(roleID int64) {
	online, ok := m.srv.roles.GetOnline(roleID)
	if !ok || online.LineID <= 0 {
		return
	}
	fl, ok := m.srv.roles.GetFriendsCopy(roleID)
	if !ok {
		return
	}
	_ = m.srv.lines.SendProtoToLine(online.LineID, uproto.TypeSyncSocialInfo, &uproto.SyncSocialInfo{
		Roleid:    roleID,
		FriendCnt: int32(len(fl.Friends)),
		EnemyCnt:  int32(len(fl.Enemylist)),
	})
}

func (m *SocialManager) roleBrief(roleID int64) (name []byte, level, prof, gender uint8, worldTid int32, lineID int32, online bool) {
	if o, ok := m.srv.roles.GetOnline(roleID); ok {
		online = true
		lineID = m.srv.friendLine(o)
		name = o.Name
		level = o.Level
		prof = o.Prof
		gender = o.Gender
	}
	if c, ok := m.srv.roles.GetCached(roleID); ok {
		worldTid = c.Info.WorldTid
		if len(name) == 0 {
			name = c.Info.Name
		}
		if level == 0 {
			level = c.Info.Level
		}
		if prof == 0 {
			prof = c.Info.Prof
		}
		if gender == 0 {
			gender = c.Info.Gender
		}
	}
	return
}

func (m *SocialManager) enrichFriendInfo(fi *uproto.FriendInfo) {
	if o, ok := m.srv.roles.GetOnline(fi.Roleid); ok {
		fi.Blonline = 1
		fi.LineId = m.srv.friendLine(o)
		if o.Level > 0 {
			fi.Level = o.Level
		}
		if o.Prof > 0 {
			fi.Prof = o.Prof
		}
		fi.Gender = o.Gender
		if len(o.Name) > 0 {
			fi.Name = bytes.Clone(o.Name)
		}
		if c, ok := m.srv.roles.GetCached(fi.Roleid); ok && c.Info.WorldTid > 0 {
			fi.WorldTid = c.Info.WorldTid
		}
		return
	}
	fi.Blonline = 0
	fi.LineId = 0
}

func (m *SocialManager) enrichTempFriendInfo(ti *uproto.TempFriendInfo) {
	if o, ok := m.srv.roles.GetOnline(ti.Roleid); ok {
		ti.Blonline = 1
		ti.LineId = m.srv.friendLine(o)
		if o.Level > 0 {
			ti.Level = o.Level
		}
		if o.Prof > 0 {
			ti.Prof = o.Prof
		}
		ti.Gender = o.Gender
		if len(o.Name) > 0 {
			ti.Name = bytes.Clone(o.Name)
		}
		if c, ok := m.srv.roles.GetCached(ti.Roleid); ok && c.Info.WorldTid > 0 {
			ti.WorldTid = c.Info.WorldTid
		}
		return
	}
	ti.Blonline = 0
	ti.LineId = 0
}

func (m *SocialManager) enrichBlackInfo(bi *uproto.BlackInfo) {
	if o, ok := m.srv.roles.GetOnline(bi.Roleid); ok {
		bi.Blonline = 1
		if o.Level > 0 {
			bi.Level = o.Level
		}
		if o.Prof > 0 {
			bi.Prof = o.Prof
		}
		bi.Gender = o.Gender
		if len(o.Name) > 0 {
			bi.Name = bytes.Clone(o.Name)
		}
		return
	}
	bi.Blonline = 0
}

func (m *SocialManager) enrichEnemyInfo(ei *uproto.EnemyInfo) {
	if o, ok := m.srv.roles.GetOnline(ei.Roleid); ok {
		ei.Blonline = 1
		ei.LineId = m.srv.friendLine(o)
		if o.Level > 0 {
			ei.Level = o.Level
		}
		if o.Prof > 0 {
			ei.Prof = o.Prof
		}
		ei.Gender = o.Gender
		if len(o.Name) > 0 {
			ei.Name = bytes.Clone(o.Name)
		}
		if c, ok := m.srv.roles.GetCached(ei.Roleid); ok && c.Info.WorldTid > 0 {
			ei.WorldTid = c.Info.WorldTid
		}
		return
	}
	ei.Blonline = 0
	ei.LineId = 0
}

func (m *SocialManager) resolveRoleIDByName(name []byte) int64 {
	if len(name) == 0 {
		return 0
	}
	if o, ok := m.srv.roles.FindOnlineByName(name); ok {
		return o.RoleID
	}
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeGetRoleId, &uproto.GetRoleIdReq{Rolename: name}, 10*time.Second)
	if err != nil {
		return 0
	}
	var res uproto.GetRoleIdRes
	if decodeProto(resBytes, &res) != nil || res.Retcode != uproto.ErrSuccess {
		return 0
	}
	return res.Roleid
}

func (m *SocialManager) persistFriendList(roleID int64, fl uproto.FriendList) int32 {
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBPutFriendList, &uproto.DBPutFriendListReq{
		Roleid: roleID,
		Value:  fl,
	}, 10*time.Second)
	if err != nil {
		return uproto.ErrCommunication
	}
	var res uproto.DBPutFriendListRes
	if decodeProto(resBytes, &res) != nil {
		return uproto.ErrDBDecode
	}
	return res.Retcode
}

func (m *SocialManager) persistMessageBoard(roleID int64, mb uproto.MessageBoard) int32 {
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBPutMessageBoard, &uproto.DBPutMessageBoardReq{
		Roleid:       roleID,
		MessageBoard: mb,
	}, 10*time.Second)
	if err != nil {
		return uproto.ErrCommunication
	}
	var res uproto.DBPutMessageBoardRes
	if decodeProto(resBytes, &res) != nil {
		return uproto.ErrDBDecode
	}
	return res.Retcode
}

func friendListHasFriend(fl *uproto.FriendList, roleID int64) (uproto.FriendInfo, bool) {
	for _, f := range fl.Friends {
		if f.Roleid == roleID {
			return f, true
		}
	}
	return uproto.FriendInfo{}, false
}

func friendListHasBlack(fl *uproto.FriendList, roleID int64) bool {
	for _, b := range fl.Blacklist {
		if b.Roleid == roleID {
			return true
		}
	}
	return false
}

func removeFriendInList(fl *uproto.FriendList, targetID int64) {
	out := fl.Friends[:0]
	for _, f := range fl.Friends {
		if f.Roleid != targetID {
			out = append(out, f)
		}
	}
	fl.Friends = out
}

func removeTempInList(fl *uproto.FriendList, targetID int64) bool {
	removed := false
	out := fl.Tempfriends[:0]
	for _, t := range fl.Tempfriends {
		if t.Roleid != targetID {
			out = append(out, t)
		} else {
			removed = true
		}
	}
	fl.Tempfriends = out
	return removed
}

func removeBlackInList(fl *uproto.FriendList, targetID int64) bool {
	removed := false
	out := fl.Blacklist[:0]
	for _, b := range fl.Blacklist {
		if b.Roleid != targetID {
			out = append(out, b)
		} else {
			removed = true
		}
	}
	fl.Blacklist = out
	return removed
}

func removeEnemyInList(fl *uproto.FriendList, targetID int64) bool {
	removed := false
	out := fl.Enemylist[:0]
	for _, e := range fl.Enemylist {
		if e.Roleid != targetID {
			out = append(out, e)
		} else {
			removed = true
		}
	}
	fl.Enemylist = out
	return removed
}

func upsertFriendInList(fl *uproto.FriendList, fi uproto.FriendInfo) {
	for i := range fl.Friends {
		if fl.Friends[i].Roleid == fi.Roleid {
			fl.Friends[i] = fi
			return
		}
	}
	fl.Friends = append(fl.Friends, fi)
}

func upsertBlackInList(fl *uproto.FriendList, bi uproto.BlackInfo) {
	for i := range fl.Blacklist {
		if fl.Blacklist[i].Roleid == bi.Roleid {
			fl.Blacklist[i] = bi
			return
		}
	}
	fl.Blacklist = append(fl.Blacklist, bi)
}

// OnRoleEnterWorld syncs social counts to GS and notifies online friends of login.
func (m *SocialManager) OnRoleEnterWorld(roleID int64) {
	m.srv.ensureCachedRole(roleID)
	m.syncSocialInfoToGS(roleID)

	name, level, prof, gender, _, _, online := m.roleBrief(roleID)
	if !online {
		return
	}
	for _, peer := range m.srv.roles.AllOnline() {
		if peer.RoleID == roleID {
			continue
		}
		fl, ok := m.srv.roles.GetFriendsCopy(peer.RoleID)
		if !ok {
			continue
		}
		if friendListHasBlack(&fl, roleID) {
			continue
		}
		if _, isFriend := friendListHasFriend(&fl, roleID); isFriend {
			m.sendFriendStatus(peer.RoleID, FriendStOnlineNotice, roleID, name, level, prof, gender)
		}
	}
}

// --- Friends (`801..809`, `813`) ---

func (m *SocialManager) HandleAddFriend(p *PeerConn, body []byte) {
	var msg uproto.AddFriend
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	replyErr := func(ret int32) {
		m.replyGate(p, msg.SrcRoleid, uproto.TypeAddFriendRe, &uproto.AddFriendRe{
			Retcode:    ret,
			SrcRoleid:  msg.SrcRoleid,
			UclientSid: msg.UclientSid,
		})
	}

	dstID := msg.DstRoleid
	if dstID <= 0 && len(msg.Name) > 0 {
		dstID = m.resolveRoleIDByName(msg.Name)
	}
	if dstID <= 0 {
		replyErr(uproto.ErrFSNoFound)
		return
	}
	if dstID == msg.SrcRoleid {
		replyErr(uproto.ErrFSErrParam)
		return
	}
	if m.srv.ensureCachedRole(msg.SrcRoleid) == nil {
		replyErr(uproto.ErrFSNotInitialized)
		return
	}
	srcFL, ok := m.srv.roles.GetFriendsCopy(msg.SrcRoleid)
	if !ok {
		replyErr(uproto.ErrFSNotInitialized)
		return
	}
	if _, exists := friendListHasFriend(&srcFL, dstID); exists {
		replyErr(uproto.ErrFSDuplicate)
		return
	}
	if len(srcFL.Friends) >= maxFriends {
		replyErr(uproto.ErrFSNoSpace)
		return
	}

	var bltwoway int8
	var dstBlacklistedSrc bool
	if m.srv.ensureCachedRole(dstID) != nil {
		if dstFL, ok := m.srv.roles.GetFriendsCopy(dstID); ok {
			if _, hasSrc := friendListHasFriend(&dstFL, msg.SrcRoleid); hasSrc {
				bltwoway = 1
			}
			dstBlacklistedSrc = friendListHasBlack(&dstFL, msg.SrcRoleid)
		}
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBAddFriendModTwoway, &uproto.DBAddFriendModTwowayReq{
		SrcRoleid: msg.SrcRoleid,
		DstRoleid: dstID,
		Bltwoway:  bltwoway,
		Name:      msg.Name,
	}, 10*time.Second)
	if err != nil {
		replyErr(uproto.ErrCommunication)
		return
	}
	var dbRes uproto.DBAddFriendModTwowayRes
	if decodeProto(resBytes, &dbRes) != nil {
		replyErr(uproto.ErrDBDecode)
		return
	}
	if dbRes.Retcode != uproto.ErrSuccess {
		if dbRes.Retcode == uproto.ErrDBNotFound {
			replyErr(uproto.ErrFSNoFound)
		} else {
			replyErr(dbRes.Retcode)
		}
		return
	}

	fi := dbRes.Friendinfo
	fi.Bltwoway = bltwoway
	m.srv.roles.UpdateFriends(msg.SrcRoleid, func(fl *uproto.FriendList) {
		upsertFriendInList(fl, fi)
		removeBlackInList(fl, dstID)
		removeTempInList(fl, dstID)
	})
	m.bumpFriendVer(msg.SrcRoleid)

	srcName, srcLvl, srcProf, srcGender, srcWorld, _, _ := m.roleBrief(msg.SrcRoleid)
	if bltwoway != 0 {
		var srcAcc []byte
		if c, ok := m.srv.roles.GetCached(msg.SrcRoleid); ok {
			srcAcc = c.AccountID
		}
		m.srv.roles.UpdateFriends(dstID, func(fl *uproto.FriendList) {
			for i := range fl.Friends {
				if fl.Friends[i].Roleid == msg.SrcRoleid {
					fl.Friends[i].Bltwoway = 1
					return
				}
			}
			upsertFriendInList(fl, uproto.FriendInfo{
				Roleid:    msg.SrcRoleid,
				Bltwoway:  1,
				Level:     srcLvl,
				Prof:      srcProf,
				Name:      srcName,
				Gender:    srcGender,
				WorldTid:  srcWorld,
				Accountid: srcAcc,
			})
		})
		m.bumpFriendVer(dstID)
	}

	m.enrichFriendInfo(&fi)
	m.replyGate(p, msg.SrcRoleid, uproto.TypeAddFriendRe, &uproto.AddFriendRe{
		Retcode:    uproto.ErrSuccess,
		SrcRoleid:  msg.SrcRoleid,
		UclientSid: msg.UclientSid,
		Friendinfo: fi,
	})
	m.syncSocialInfoToGS(msg.SrcRoleid)

	if !dstBlacklistedSrc {
		st := FriendStIsAddRequestor
		if bltwoway != 0 {
			st = FriendStAddedByResponder
		}
		m.sendFriendStatus(dstID, st, msg.SrcRoleid, srcName, srcLvl, srcProf, srcGender)
	}
}

func (m *SocialManager) HandleAddFriendResponse(p *PeerConn, body []byte) {
	var msg uproto.AddFriendResponse
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	replyErr := func(ret int32) {
		m.replyGate(p, msg.SrcRoleid, uproto.TypeAddFriendRe, &uproto.AddFriendRe{
			Retcode:    ret,
			SrcRoleid:  msg.SrcRoleid,
			UclientSid: msg.UclientSid,
		})
	}
	if msg.DstRoleid <= 0 || msg.DstRoleid == msg.SrcRoleid {
		replyErr(uproto.ErrFSErrParam)
		return
	}
	if m.srv.ensureCachedRole(msg.SrcRoleid) == nil {
		replyErr(uproto.ErrFSNotInitialized)
		return
	}
	srcFL, ok := m.srv.roles.GetFriendsCopy(msg.SrcRoleid)
	if !ok {
		replyErr(uproto.ErrFSNotInitialized)
		return
	}
	if existing, exists := friendListHasFriend(&srcFL, msg.DstRoleid); exists && existing.Bltwoway != 0 {
		replyErr(uproto.ErrFSDuplicate)
		return
	}
	if len(srcFL.Friends) >= maxFriends {
		replyErr(uproto.ErrFSNoSpace)
		return
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBAddFriendModTwoway, &uproto.DBAddFriendModTwowayReq{
		SrcRoleid: msg.SrcRoleid,
		DstRoleid: msg.DstRoleid,
		Bltwoway:  1,
	}, 10*time.Second)
	if err != nil {
		replyErr(uproto.ErrCommunication)
		return
	}
	var dbRes uproto.DBAddFriendModTwowayRes
	if decodeProto(resBytes, &dbRes) != nil {
		replyErr(uproto.ErrDBDecode)
		return
	}
	if dbRes.Retcode != uproto.ErrSuccess {
		if dbRes.Retcode == uproto.ErrDBNotFound {
			replyErr(uproto.ErrFSNoFound)
		} else {
			replyErr(dbRes.Retcode)
		}
		return
	}

	fi := dbRes.Friendinfo
	fi.Bltwoway = 1
	m.srv.roles.UpdateFriends(msg.SrcRoleid, func(fl *uproto.FriendList) {
		upsertFriendInList(fl, fi)
		removeBlackInList(fl, msg.DstRoleid)
		removeTempInList(fl, msg.DstRoleid)
	})
	m.bumpFriendVer(msg.SrcRoleid)

	srcName, srcLvl, srcProf, srcGender, srcWorld, _, _ := m.roleBrief(msg.SrcRoleid)
	var srcAcc []byte
	if c, ok := m.srv.roles.GetCached(msg.SrcRoleid); ok {
		srcAcc = c.AccountID
	}
	if m.srv.ensureCachedRole(msg.DstRoleid) != nil {
		m.srv.roles.UpdateFriends(msg.DstRoleid, func(fl *uproto.FriendList) {
			upsertFriendInList(fl, uproto.FriendInfo{
				Roleid:    msg.SrcRoleid,
				Bltwoway:  1,
				Level:     srcLvl,
				Prof:      srcProf,
				Name:      srcName,
				Gender:    srcGender,
				WorldTid:  srcWorld,
				Accountid: srcAcc,
			})
		})
		m.bumpFriendVer(msg.DstRoleid)
	}

	m.enrichFriendInfo(&fi)
	m.replyGate(p, msg.SrcRoleid, uproto.TypeAddFriendRe, &uproto.AddFriendRe{
		Retcode:    uproto.ErrSuccess,
		SrcRoleid:  msg.SrcRoleid,
		UclientSid: msg.UclientSid,
		Friendinfo: fi,
	})
	m.syncSocialInfoToGS(msg.SrcRoleid)
	m.syncSocialInfoToGS(msg.DstRoleid)
	m.sendFriendStatus(msg.DstRoleid, FriendStAddedByResponder, msg.SrcRoleid, srcName, srcLvl, srcProf, srcGender)
}

func (m *SocialManager) HandleDelFriend(p *PeerConn, body []byte) {
	var msg uproto.DelFriend
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	replyErr := func(ret int32) {
		m.replyGate(p, msg.SrcRoleid, uproto.TypeDelFriendRe, &uproto.DelFriendRe{
			Retcode:    ret,
			SrcRoleid:  msg.SrcRoleid,
			DstRoleid:  msg.DstRoleid,
			UclientSid: msg.UclientSid,
		})
	}
	if m.srv.ensureCachedRole(msg.SrcRoleid) == nil {
		replyErr(uproto.ErrFSNotInitialized)
		return
	}
	srcFL, ok := m.srv.roles.GetFriendsCopy(msg.SrcRoleid)
	if !ok {
		replyErr(uproto.ErrFSNotInitialized)
		return
	}
	target, exists := friendListHasFriend(&srcFL, msg.DstRoleid)
	if !exists {
		replyErr(uproto.ErrFSNoFound)
		return
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBDelFriendModTwoway, &uproto.DBDelFriendModTwowayReq{
		SrcRoleid: msg.SrcRoleid,
		DstRoleid: msg.DstRoleid,
		Bltwoway:  target.Bltwoway,
	}, 10*time.Second)
	if err != nil {
		replyErr(uproto.ErrCommunication)
		return
	}
	var dbRes uproto.DBDelFriendModTwowayRes
	if decodeProto(resBytes, &dbRes) != nil {
		replyErr(uproto.ErrDBDecode)
		return
	}
	if dbRes.Retcode != uproto.ErrSuccess {
		replyErr(dbRes.Retcode)
		return
	}

	m.srv.roles.UpdateFriends(msg.SrcRoleid, func(fl *uproto.FriendList) {
		removeFriendInList(fl, msg.DstRoleid)
	})
	m.bumpFriendVer(msg.SrcRoleid)

	if target.Bltwoway != 0 {
		m.srv.roles.UpdateFriends(msg.DstRoleid, func(fl *uproto.FriendList) {
			for i := range fl.Friends {
				if fl.Friends[i].Roleid == msg.SrcRoleid {
					fl.Friends[i].Bltwoway = 0
				}
			}
		})
		m.bumpFriendVer(msg.DstRoleid)
	}

	m.replyGate(p, msg.SrcRoleid, uproto.TypeDelFriendRe, &uproto.DelFriendRe{
		Retcode:    uproto.ErrSuccess,
		SrcRoleid:  msg.SrcRoleid,
		DstRoleid:  msg.DstRoleid,
		UclientSid: msg.UclientSid,
	})
	m.syncSocialInfoToGS(msg.SrcRoleid)
}

func (m *SocialManager) HandleGetFriends(p *PeerConn, body []byte) {
	var msg uproto.GetFriends
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GetFriendsRe{
		Retcode:    uproto.ErrSuccess,
		UclientSid: msg.UclientSid,
	}
	if m.srv.ensureCachedRole(msg.Roleid) != nil {
		if fl, ok := m.srv.roles.GetFriendsCopy(msg.Roleid); ok {
			for i := range fl.Friends {
				m.enrichFriendInfo(&fl.Friends[i])
			}
			re.Value = fl.Friends
		}
	}
	m.replyGate(p, msg.Roleid, uproto.TypeGetFriendsRe, re)
}

// --- TempFriends (`804`, `809`, `822`, `823`, `824`) ---

func (m *SocialManager) HandleAddTempFriend(body []byte) {
	var msg uproto.AddTempFriend
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.SrcRoleid <= 0 || msg.DstRoleid <= 0 || msg.SrcRoleid == msg.DstRoleid {
		return
	}
	if m.srv.ensureCachedRole(msg.SrcRoleid) == nil {
		return
	}
	srcFL, ok := m.srv.roles.GetFriendsCopy(msg.SrcRoleid)
	if !ok {
		return
	}
	if _, isFriend := friendListHasFriend(&srcFL, msg.DstRoleid); isFriend || friendListHasBlack(&srcFL, msg.DstRoleid) {
		return
	}

	m.srv.ensureCachedRole(msg.DstRoleid)
	name, level, prof, gender, worldTid, lineID, online := m.roleBrief(msg.DstRoleid)
	if len(name) == 0 && level == 0 {
		return
	}
	var blon int8
	if online {
		blon = 1
	}
	entry := uproto.TempFriendInfo{
		Roleid:   msg.DstRoleid,
		Blonline: blon,
		Level:    level,
		Prof:     prof,
		Name:     bytes.Clone(name),
		Gender:   gender,
		LineId:   lineID,
		WorldTid: worldTid,
		Time:     int32(time.Now().Unix()),
	}

	m.srv.roles.UpdateFriends(msg.SrcRoleid, func(fl *uproto.FriendList) {
		for i := range fl.Tempfriends {
			if fl.Tempfriends[i].Roleid == msg.DstRoleid {
				fl.Tempfriends[i] = entry
				return
			}
		}
		if len(fl.Tempfriends) >= maxTempFriends {
			oldestIdx := 0
			for i := 1; i < len(fl.Tempfriends); i++ {
				if fl.Tempfriends[i].Time < fl.Tempfriends[oldestIdx].Time {
					oldestIdx = i
				}
			}
			fl.Tempfriends = append(fl.Tempfriends[:oldestIdx], fl.Tempfriends[oldestIdx+1:]...)
		}
		fl.Tempfriends = append(fl.Tempfriends, entry)
	})
	m.bumpFriendVer(msg.SrcRoleid)
	if updated, ok := m.srv.roles.GetFriendsCopy(msg.SrcRoleid); ok {
		m.persistFriendList(msg.SrcRoleid, updated)
	}
}

func (m *SocialManager) HandleGetTempFriends(p *PeerConn, body []byte) {
	var msg uproto.GetTempFriends
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GetTempFriendsRe{
		Retcode:    uproto.ErrSuccess,
		UclientSid: msg.UclientSid,
	}
	if m.srv.ensureCachedRole(msg.Roleid) != nil {
		if fl, ok := m.srv.roles.GetFriendsCopy(msg.Roleid); ok {
			for i := range fl.Tempfriends {
				m.enrichTempFriendInfo(&fl.Tempfriends[i])
			}
			re.Value = fl.Tempfriends
		}
	}
	m.replyGate(p, msg.Roleid, uproto.TypeGetTempFriendsRe, re)
}

func (m *SocialManager) HandleDelTempFriend(p *PeerConn, body []byte) {
	var msg uproto.DelTempFriend
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.DelTempFriendRe{
		Retcode:    uproto.ErrSuccess,
		SrcRoleid:  msg.SrcRoleid,
		DstRoleid:  msg.DstRoleid,
		UclientSid: msg.UclientSid,
	}
	if m.srv.ensureCachedRole(msg.SrcRoleid) == nil {
		re.Retcode = uproto.ErrFSNotInitialized
		m.replyGate(p, msg.SrcRoleid, uproto.TypeDelTempFriendRe, re)
		return
	}
	var removed bool
	m.srv.roles.UpdateFriends(msg.SrcRoleid, func(fl *uproto.FriendList) {
		removed = removeTempInList(fl, msg.DstRoleid)
	})
	if !removed {
		re.Retcode = uproto.ErrFSNoFound
		m.replyGate(p, msg.SrcRoleid, uproto.TypeDelTempFriendRe, re)
		return
	}
	m.bumpFriendVer(msg.SrcRoleid)
	if updated, ok := m.srv.roles.GetFriendsCopy(msg.SrcRoleid); ok {
		if ret := m.persistFriendList(msg.SrcRoleid, updated); ret != uproto.ErrSuccess {
			re.Retcode = ret
		}
	}
	m.replyGate(p, msg.SrcRoleid, uproto.TypeDelTempFriendRe, re)
}

// --- Blacklist & BlockPlayerMail (`814..818`, `828`, `829`, `429`, `430`) ---

func (m *SocialManager) addToBlackListCore(srcID, dstID int64) (uproto.BlackInfo, int32) {
	if dstID <= 0 || dstID == srcID {
		return uproto.BlackInfo{}, uproto.ErrFSErrParam
	}
	if m.srv.ensureCachedRole(srcID) == nil {
		return uproto.BlackInfo{}, uproto.ErrFSNotInitialized
	}
	srcFL, ok := m.srv.roles.GetFriendsCopy(srcID)
	if !ok {
		return uproto.BlackInfo{}, uproto.ErrFSNotInitialized
	}
	if friendListHasBlack(&srcFL, dstID) {
		return uproto.BlackInfo{}, uproto.ErrFSDuplicate
	}
	if len(srcFL.Blacklist) >= maxBlacklist {
		return uproto.BlackInfo{}, uproto.ErrFSNoSpace
	}

	var bltwoway int8
	if f, has := friendListHasFriend(&srcFL, dstID); has {
		bltwoway = f.Bltwoway
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBAddToBlackModTwoway, &uproto.DBAddToBlackModTwowayReq{
		SrcRoleid: srcID,
		DstRoleid: dstID,
		Bltwoway:  bltwoway,
	}, 10*time.Second)
	if err != nil {
		return uproto.BlackInfo{}, uproto.ErrCommunication
	}
	var dbRes uproto.DBAddToBlackModTwowayRes
	if decodeProto(resBytes, &dbRes) != nil {
		return uproto.BlackInfo{}, uproto.ErrDBDecode
	}
	if dbRes.Retcode != uproto.ErrSuccess {
		if dbRes.Retcode == uproto.ErrDBNotFound {
			return uproto.BlackInfo{}, uproto.ErrFSNoFound
		}
		return uproto.BlackInfo{}, dbRes.Retcode
	}

	m.srv.ensureCachedRole(dstID)
	name, level, prof, gender, _, _, online := m.roleBrief(dstID)
	var blon int8
	if online {
		blon = 1
	}
	bi := uproto.BlackInfo{
		Roleid:   dstID,
		Blonline: blon,
		Level:    level,
		Prof:     prof,
		Name:     bytes.Clone(name),
		Gender:   gender,
	}

	m.srv.roles.UpdateFriends(srcID, func(fl *uproto.FriendList) {
		removeFriendInList(fl, dstID)
		removeTempInList(fl, dstID)
		upsertBlackInList(fl, bi)
	})
	m.bumpFriendVer(srcID)
	m.syncSocialInfoToGS(srcID)

	if bltwoway != 0 {
		m.srv.roles.UpdateFriends(dstID, func(fl *uproto.FriendList) {
			removeFriendInList(fl, srcID)
		})
		m.bumpFriendVer(dstID)
		m.syncSocialInfoToGS(dstID)
		srcName, srcLvl, srcProf, srcGender, _, _, _ := m.roleBrief(srcID)
		m.sendFriendStatus(dstID, FriendStAddedToBlack, srcID, srcName, srcLvl, srcProf, srcGender)
	}
	return bi, uproto.ErrSuccess
}

func (m *SocialManager) HandleAddToBlackList(p *PeerConn, body []byte) {
	var msg uproto.AddToBlackList
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	bi, ret := m.addToBlackListCore(msg.SrcRoleid, msg.DstRoleid)
	m.replyGate(p, msg.SrcRoleid, uproto.TypeAddToBlackListRe, &uproto.AddToBlackListRe{
		Retcode:    ret,
		UclientSid: msg.UclientSid,
		Blackinfo:  bi,
	})
}

func (m *SocialManager) HandleDelFromBlackList(p *PeerConn, body []byte) {
	var msg uproto.DelFromBlackList
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.DelFromBlackListRe{
		Retcode:    uproto.ErrSuccess,
		UclientSid: msg.UclientSid,
	}
	if m.srv.ensureCachedRole(msg.SrcRoleid) == nil {
		re.Retcode = uproto.ErrFSNotInitialized
		m.replyGate(p, msg.SrcRoleid, uproto.TypeDelFromBlackListRe, re)
		return
	}
	var removed bool
	m.srv.roles.UpdateFriends(msg.SrcRoleid, func(fl *uproto.FriendList) {
		removed = removeBlackInList(fl, msg.DstRoleid)
	})
	if !removed {
		re.Retcode = uproto.ErrFSNoFound
		m.replyGate(p, msg.SrcRoleid, uproto.TypeDelFromBlackListRe, re)
		return
	}
	m.bumpFriendVer(msg.SrcRoleid)
	if updated, ok := m.srv.roles.GetFriendsCopy(msg.SrcRoleid); ok {
		if ret := m.persistFriendList(msg.SrcRoleid, updated); ret != uproto.ErrSuccess {
			re.Retcode = ret
		}
	}
	m.replyGate(p, msg.SrcRoleid, uproto.TypeDelFromBlackListRe, re)
}

func (m *SocialManager) HandleGetBlackList(p *PeerConn, body []byte) {
	var msg uproto.GetBlackList
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GetBlackListRe{
		Retcode:    uproto.ErrSuccess,
		UclientSid: msg.UclientSid,
	}
	if m.srv.ensureCachedRole(msg.Roleid) != nil {
		if fl, ok := m.srv.roles.GetFriendsCopy(msg.Roleid); ok {
			for i := range fl.Blacklist {
				m.enrichBlackInfo(&fl.Blacklist[i])
			}
			re.Value = fl.Blacklist
		}
	}
	m.replyGate(p, msg.Roleid, uproto.TypeGetBlackListRe, re)
}

func (m *SocialManager) HandleBlockPlayerMail(p *PeerConn, body []byte) {
	var msg uproto.BlockPlayerMail
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.BlockPlayerMailRe{
		Retcode:      uproto.ErrSuccess,
		Roleid:       msg.Roleid,
		TargetRoleid: msg.TargetRoleid,
		UclientSid:   msg.UclientSid,
	}
	if msg.TargetRoleid <= 0 || msg.TargetRoleid == msg.Roleid {
		re.Retcode = uproto.ErrFSErrParam
		m.replyGate(p, msg.Roleid, uproto.TypeBlockPlayerMailRe, re)
		return
	}

	if bi, ret := m.addToBlackListCore(msg.Roleid, msg.TargetRoleid); ret == uproto.ErrSuccess {
		m.replyGate(p, msg.Roleid, uproto.TypeAddToBlackListRe, &uproto.AddToBlackListRe{
			Retcode:    uproto.ErrSuccess,
			UclientSid: msg.UclientSid,
			Blackinfo:  bi,
		})
	} else if ret != uproto.ErrFSDuplicate {
		re.Retcode = ret
		m.replyGate(p, msg.Roleid, uproto.TypeBlockPlayerMailRe, re)
		return
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBBlockPlayerMail, &uproto.DBBlockPlayerMailReq{
		Roleid:       msg.Roleid,
		TargetRoleid: msg.TargetRoleid,
	}, 10*time.Second)
	if err != nil {
		re.Retcode = uproto.ErrCommunication
		m.replyGate(p, msg.Roleid, uproto.TypeBlockPlayerMailRe, re)
		return
	}
	var dbRes uproto.DBBlockPlayerMailRes
	if decodeProto(resBytes, &dbRes) != nil {
		re.Retcode = uproto.ErrDBDecode
	} else {
		re.Retcode = dbRes.Retcode
		re.MailIDs = dbRes.MailIds
	}
	m.replyGate(p, msg.Roleid, uproto.TypeBlockPlayerMailRe, re)
}

// --- Enemies (`819`, `820`, `821`, `830`, `831`) ---

func (m *SocialManager) HandleAddEnemy(body []byte) {
	var msg uproto.AddEnemy
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.SrcRoleid <= 0 || msg.DstRoleid <= 0 || msg.SrcRoleid == msg.DstRoleid {
		return
	}
	if m.srv.ensureCachedRole(msg.SrcRoleid) == nil {
		return
	}
	m.srv.ensureCachedRole(msg.DstRoleid)
	name, level, prof, gender, worldTid, lineID, online := m.roleBrief(msg.DstRoleid)
	if len(name) == 0 && level == 0 {
		return
	}
	var blon int8
	if online {
		blon = 1
	}
	entry := uproto.EnemyInfo{
		Roleid:   msg.DstRoleid,
		Blonline: blon,
		Level:    level,
		Prof:     prof,
		Name:     bytes.Clone(name),
		Gender:   gender,
		LineId:   lineID,
		WorldTid: worldTid,
		Pktime:   int32(time.Now().Unix()),
	}

	m.srv.roles.UpdateFriends(msg.SrcRoleid, func(fl *uproto.FriendList) {
		for i := range fl.Enemylist {
			if fl.Enemylist[i].Roleid == msg.DstRoleid {
				fl.Enemylist[i] = entry
				return
			}
		}
		if len(fl.Enemylist) >= maxEnemies {
			oldestIdx := 0
			for i := 1; i < len(fl.Enemylist); i++ {
				if fl.Enemylist[i].Pktime < fl.Enemylist[oldestIdx].Pktime {
					oldestIdx = i
				}
			}
			fl.Enemylist = append(fl.Enemylist[:oldestIdx], fl.Enemylist[oldestIdx+1:]...)
		}
		fl.Enemylist = append(fl.Enemylist, entry)
	})
	if updated, ok := m.srv.roles.GetFriendsCopy(msg.SrcRoleid); ok {
		m.persistFriendList(msg.SrcRoleid, updated)
	}
	m.syncSocialInfoToGS(msg.SrcRoleid)
}

func (m *SocialManager) HandleDelEnemy(p *PeerConn, body []byte) {
	var msg uproto.DelEnemy
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.DelEnemyRe{
		Retcode:    uproto.ErrSuccess,
		UclientSid: msg.UclientSid,
	}
	if m.srv.ensureCachedRole(msg.SrcRoleid) == nil {
		re.Retcode = uproto.ErrFSNotInitialized
		m.replyGate(p, msg.SrcRoleid, uproto.TypeDelEnemyRe, re)
		return
	}
	var removed bool
	m.srv.roles.UpdateFriends(msg.SrcRoleid, func(fl *uproto.FriendList) {
		removed = removeEnemyInList(fl, msg.DstRoleid)
	})
	if !removed {
		re.Retcode = uproto.ErrFSNoFound
		m.replyGate(p, msg.SrcRoleid, uproto.TypeDelEnemyRe, re)
		return
	}
	if updated, ok := m.srv.roles.GetFriendsCopy(msg.SrcRoleid); ok {
		if ret := m.persistFriendList(msg.SrcRoleid, updated); ret != uproto.ErrSuccess {
			re.Retcode = ret
		}
	}
	m.replyGate(p, msg.SrcRoleid, uproto.TypeDelEnemyRe, re)
	m.syncSocialInfoToGS(msg.SrcRoleid)
}

func (m *SocialManager) HandleGetEnemyList(p *PeerConn, body []byte) {
	var msg uproto.GetEnemyList
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GetEnemyListRe{
		Retcode:    uproto.ErrSuccess,
		UclientSid: msg.UclientSid,
	}
	if m.srv.ensureCachedRole(msg.Roleid) != nil {
		if fl, ok := m.srv.roles.GetFriendsCopy(msg.Roleid); ok {
			for i := range fl.Enemylist {
				m.enrichEnemyInfo(&fl.Enemylist[i])
			}
			re.Value = fl.Enemylist
		}
	}
	m.replyGate(p, msg.Roleid, uproto.TypeGetEnemyListRe, re)
}

// --- ExtraInfo (`825`, `826`) ---

func (m *SocialManager) HandleGetExtraInfo(p *PeerConn, body []byte) {
	var msg uproto.GetExtraInfo
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GetExtraInfoRe{
		Retcode:    uproto.ErrSuccess,
		UclientSid: msg.UclientSid,
	}
	if msg.DstRoleid <= 0 {
		re.Retcode = uproto.ErrFSNoFound
		m.replyGate(p, msg.SrcRoleid, uproto.TypeGetExtraInfoRe, re)
		return
	}

	if o, ok := m.srv.roles.GetOnline(msg.DstRoleid); ok {
		var worldTid int32
		if c, ok := m.srv.roles.GetCached(msg.DstRoleid); ok {
			worldTid = c.Info.WorldTid
		}
		re.Extrainfo = uproto.ExtraInfo{
			Roleid:   msg.DstRoleid,
			Blonline: 1,
			Level:    o.Level,
			Prof:     o.Prof,
			Name:     bytes.Clone(o.Name),
			Gender:   o.Gender,
			LineId:   m.srv.friendLine(o),
			WorldTid: worldTid,
		}
		m.replyGate(p, msg.SrcRoleid, uproto.TypeGetExtraInfoRe, re)
		return
	}

	if c, ok := m.srv.roles.GetCached(msg.DstRoleid); ok {
		re.Extrainfo = uproto.ExtraInfo{
			Roleid:   msg.DstRoleid,
			Blonline: 0,
			Level:    c.Info.Level,
			Prof:     c.Info.Prof,
			Name:     bytes.Clone(c.Info.Name),
			Gender:   c.Info.Gender,
			LineId:   0,
			WorldTid: c.Info.WorldTid,
		}
		m.replyGate(p, msg.SrcRoleid, uproto.TypeGetExtraInfoRe, re)
		return
	}

	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBGetExtraInfoDetail, &uproto.DBGetExtraInfoDetailReq{
		Roleid: msg.DstRoleid,
	}, 10*time.Second)
	if err != nil {
		re.Retcode = uproto.ErrCommunication
		m.replyGate(p, msg.SrcRoleid, uproto.TypeGetExtraInfoRe, re)
		return
	}
	var dbRes uproto.DBGetExtraInfoDetailRes
	if decodeProto(resBytes, &dbRes) != nil {
		re.Retcode = uproto.ErrDBDecode
	} else if dbRes.Retcode != uproto.ErrSuccess {
		if dbRes.Retcode == uproto.ErrDBNotFound {
			re.Retcode = uproto.ErrFSNoFound
		} else {
			re.Retcode = dbRes.Retcode
		}
	} else {
		re.Extrainfo = dbRes.Extrainfo
	}
	m.replyGate(p, msg.SrcRoleid, uproto.TypeGetExtraInfoRe, re)
}

// --- PrivateChat & MessageBoard (`111`, `433..441`) ---

func appendMessageQueue(mb *uproto.MessageBoard, oppositeRoleID int64, mi uproto.MessageInfo) {
	for i := range mb.Messagequeues {
		if mb.Messagequeues[i].Roleid == oppositeRoleID {
			mb.Messagequeues[i].Messages = append(mb.Messagequeues[i].Messages, mi)
			if n := len(mb.Messagequeues[i].Messages); n > maxMsgQueueLen {
				mb.Messagequeues[i].Messages = mb.Messagequeues[i].Messages[n-maxMsgQueueLen:]
			}
			if mi.Status != 0 {
				mb.Messagequeues[i].Status = 1
			}
			return
		}
	}
	var qStatus uint8
	if mi.Status != 0 {
		qStatus = 1
	}
	mb.Messagequeues = append(mb.Messagequeues, uproto.MessageQueue{
		Roleid:   oppositeRoleID,
		Status:   qStatus,
		Messages: []uproto.MessageInfo{mi},
	})
}

func drainQueueMessages(mb *uproto.MessageBoard, oppositeRoleID int64, unreadOnly bool) ([]uproto.MessageInfo, bool) {
	for i := range mb.Messagequeues {
		q := &mb.Messagequeues[i]
		if q.Roleid != oppositeRoleID {
			continue
		}
		var out []uproto.MessageInfo
		changed := q.Status != 0
		q.Status = 0
		for j := range q.Messages {
			wasUnread := q.Messages[j].Status != 0
			if !unreadOnly || wasUnread {
				out = append(out, q.Messages[j])
			}
			if wasUnread {
				q.Messages[j].Status = 0
				changed = true
			}
		}
		return out, changed
	}
	return nil, false
}

func (m *SocialManager) HandlePrivateChat(p *PeerConn, body []byte) {
	var msg uproto.PrivateChat
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if msg.DstRoleid <= 0 && len(msg.DstName) > 0 {
		msg.DstRoleid = m.resolveRoleIDByName(msg.DstName)
	}
	if msg.SrcRoleid <= 0 || msg.DstRoleid <= 0 {
		return
	}

	if o, ok := m.srv.roles.GetOnline(msg.SrcRoleid); ok {
		if len(msg.SrcName) == 0 && len(o.Name) > 0 {
			msg.SrcName = bytes.Clone(o.Name)
		}
		if o.VipLevel > msg.SrcVip {
			msg.SrcVip = o.VipLevel
		}
	} else if c, ok := m.srv.roles.GetCached(msg.SrcRoleid); ok && len(msg.SrcName) == 0 {
		msg.SrcName = bytes.Clone(c.Info.Name)
	}
	m.srv.privateChatEmotion(&msg) // SetChatEmotion (small_protos.go)

	var isTwoWay bool
	if m.srv.ensureCachedRole(msg.DstRoleid) != nil {
		if dstFL, ok := m.srv.roles.GetFriendsCopy(msg.DstRoleid); ok {
			if friendListHasBlack(&dstFL, msg.SrcRoleid) {
				return
			}
			if f, has := friendListHasFriend(&dstFL, msg.SrcRoleid); has && f.Bltwoway != 0 {
				isTwoWay = true
			}
		}
	}
	if !isTwoWay && m.srv.ensureCachedRole(msg.SrcRoleid) != nil {
		if srcFL, ok := m.srv.roles.GetFriendsCopy(msg.SrcRoleid); ok {
			if f, has := friendListHasFriend(&srcFL, msg.DstRoleid); has && f.Bltwoway != 0 {
				isTwoWay = true
			}
		}
	}

	now := time.Now().Unix()

	if m.srv.ensureCachedRole(msg.SrcRoleid) != nil {
		outMsg := uproto.MessageInfo{
			Timestamp:   now,
			Roleid:      msg.DstRoleid,
			Status:      0,
			Orientation: MsgOrientOut,
			SrcVip:      msg.SrcVip,
			Emotion:     msg.Emotion,
			Msg:         bytes.Clone(msg.Msg),
			Data:        bytes.Clone(msg.Data),
		}
		m.srv.roles.UpdateMessageBoard(msg.SrcRoleid, func(mb *uproto.MessageBoard) {
			appendMessageQueue(mb, msg.DstRoleid, outMsg)
		})
		if mb, ok := m.srv.roles.GetMessageBoardCopy(msg.SrcRoleid); ok {
			m.persistMessageBoard(msg.SrcRoleid, mb)
		}
	}

	inMsg := uproto.MessageInfo{
		Timestamp:   now,
		Roleid:      msg.SrcRoleid,
		Status:      1,
		Orientation: MsgOrientIn,
		SrcVip:      msg.SrcVip,
		Emotion:     msg.Emotion,
		Msg:         bytes.Clone(msg.Msg),
		Data:        bytes.Clone(msg.Data),
	}

	if target, online := m.srv.roles.GetOnline(msg.DstRoleid); online && target.GateSID != 0 {
		if !isTwoWay {
			inMsg.Status = 0
		}
		if len(msg.DstName) == 0 && len(target.Name) > 0 {
			msg.DstName = bytes.Clone(target.Name)
		}
		if m.srv.ensureCachedRole(msg.DstRoleid) != nil {
			m.srv.roles.UpdateMessageBoard(msg.DstRoleid, func(mb *uproto.MessageBoard) {
				appendMessageQueue(mb, msg.SrcRoleid, inMsg)
			})
			if mb, ok := m.srv.roles.GetMessageBoardCopy(msg.DstRoleid); ok {
				m.persistMessageBoard(msg.DstRoleid, mb)
			}
		}
		if isTwoWay {
			_ = m.srv.gates.SendProtoToGate(target.GateSID, uproto.TypeNotifyNewMessage, &uproto.NotifyNewMessage{
				Roleid:         msg.DstRoleid,
				OppositeRoleid: msg.SrcRoleid,
				UclientSid:     target.UclientSid,
			})
		} else {
			_ = m.srv.gates.SendProtoToGate(target.GateSID, uproto.TypePrivateChat, &msg)
		}
		return
	}

	// Receiver is offline: persist in DB offline message box and sync cache if loaded.
	if _, cached := m.srv.roles.GetCached(msg.DstRoleid); cached {
		m.srv.roles.UpdateMessageBoard(msg.DstRoleid, func(mb *uproto.MessageBoard) {
			appendMessageQueue(mb, msg.SrcRoleid, inMsg)
		})
	}
	_, _ = m.srv.db.CallRPCSync(uproto.TypeDBPutOfflineMessage, &uproto.DBPutOfflineMessageReq{
		Roleid:         msg.DstRoleid,
		OppositeRoleid: msg.SrcRoleid,
		Message:        inMsg,
	}, 10*time.Second)
}

func (m *SocialManager) HandleGetMessage(p *PeerConn, body []byte) {
	var msg uproto.GetMessage
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GetMessageRe{
		Retcode:        uproto.ErrSuccess,
		Roleid:         msg.Roleid,
		OppositeRoleid: msg.OppositeRoleid,
		UclientSid:     msg.UclientSid,
	}
	if m.srv.ensureCachedRole(msg.Roleid) != nil {
		var changed bool
		m.srv.roles.UpdateMessageBoard(msg.Roleid, func(mb *uproto.MessageBoard) {
			re.Messages, changed = drainQueueMessages(mb, msg.OppositeRoleid, false)
		})
		if changed {
			if mb, ok := m.srv.roles.GetMessageBoardCopy(msg.Roleid); ok {
				m.persistMessageBoard(msg.Roleid, mb)
			}
		}
	}
	m.replyGate(p, msg.Roleid, uproto.TypeGetMessageRe, re)
}

func (m *SocialManager) HandleGetNewMessage(p *PeerConn, body []byte) {
	var msg uproto.GetNewMessage
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GetNewMessageRe{
		Retcode:        uproto.ErrSuccess,
		Roleid:         msg.Roleid,
		OppositeRoleid: msg.OppositeRoleid,
		UclientSid:     msg.UclientSid,
	}
	if m.srv.ensureCachedRole(msg.Roleid) != nil {
		var changed bool
		m.srv.roles.UpdateMessageBoard(msg.Roleid, func(mb *uproto.MessageBoard) {
			re.Messages, changed = drainQueueMessages(mb, msg.OppositeRoleid, true)
		})
		if changed {
			if mb, ok := m.srv.roles.GetMessageBoardCopy(msg.Roleid); ok {
				m.persistMessageBoard(msg.Roleid, mb)
			}
		}
	}
	m.replyGate(p, msg.Roleid, uproto.TypeGetNewMessageRe, re)
}

func (m *SocialManager) HandleGetMailAndFriend(p *PeerConn, body []byte) {
	var msg uproto.GetMailAndFriend
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var unreadCount int32
	if resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBGetMailList, &uproto.RoleId{Id: msg.Roleid}, 10*time.Second); err == nil {
		var dbRes uproto.DBGetMailListRes
		if decodeProto(resBytes, &dbRes) == nil && dbRes.Retcode == uproto.ErrSuccess {
			for _, h := range dbRes.MailList {
				if h.Attribute&0x01 != 0 {
					unreadCount++
				}
			}
		}
	}

	var fl uproto.FriendList
	var previews []uproto.MessageInfo
	if m.srv.ensureCachedRole(msg.Roleid) != nil {
		if copied, ok := m.srv.roles.GetFriendsCopy(msg.Roleid); ok {
			for i := range copied.Friends {
				m.enrichFriendInfo(&copied.Friends[i])
			}
			fl = copied
		}
		if mb, ok := m.srv.roles.GetMessageBoardCopy(msg.Roleid); ok {
			for _, q := range mb.Messagequeues {
				for j := len(q.Messages) - 1; j >= 0; j-- {
					if q.Messages[j].Status != 0 {
						mi := q.Messages[j]
						mi.Roleid = q.Roleid
						previews = append(previews, mi)
						break
					}
				}
			}
		}
	}

	m.replyGate(p, msg.Roleid, uproto.TypeGetMailAndFriendRe, &uproto.GetMailAndFriendRe{
		Retcode:         uproto.ErrSuccess,
		Roleid:          msg.Roleid,
		FriendVer:       m.nextFriendVerFor(msg.Roleid, msg.FriendVer),
		UnreadMailCount: unreadCount,
		TempFriendCount: int32(len(fl.Tempfriends)),
		BlackCount:      int32(len(fl.Blacklist)),
		Friends:         fl.Friends,
		Messages:        previews,
		UclientSid:      msg.UclientSid,
	})
}

func (m *SocialManager) HandleQueryNewNotify(p *PeerConn, body []byte) {
	var msg uproto.QueryNewNotify
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	var flag uint32
	if m.srv.ensureCachedRole(msg.Roleid) != nil {
		if mb, ok := m.srv.roles.GetMessageBoardCopy(msg.Roleid); ok {
			for _, q := range mb.Messagequeues {
				hasUnread := false
				for _, mi := range q.Messages {
					if mi.Status != 0 {
						hasUnread = true
						break
					}
				}
				if hasUnread {
					flag |= NotifyFlagFriendChat
					break
				}
			}
		}
	}
	if resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBGetMailList, &uproto.RoleId{Id: msg.Roleid}, 10*time.Second); err == nil {
		var dbRes uproto.DBGetMailListRes
		if decodeProto(resBytes, &dbRes) == nil && dbRes.Retcode == uproto.ErrSuccess {
			for _, h := range dbRes.MailList {
				if h.Attribute&0x01 != 0 {
					flag |= NotifyFlagMail
					break
				}
			}
		}
	}
	m.replyGate(p, msg.Roleid, uproto.TypeQueryNewNotifyRe, &uproto.QueryNewNotifyRe{
		Roleid:     msg.Roleid,
		Flag:       int32(flag),
		UclientSid: msg.UclientSid,
	})
}
