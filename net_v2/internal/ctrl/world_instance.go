package ctrl

import (
	"bytes"
	"log"
	"sort"
	"sync"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

type worldSlotKey struct {
	lineID   int32
	worldTid int32
}

type worldEntry struct {
	lineID        int32
	worldTid      int32
	worldType     int32
	worldID       int32
	priority      int32
	playerCount   int32
	maxPlayers    int32
}

// WorldManager tracks open worlds across all connected GS lines (`WorldRegister`).
type WorldManager struct {
	mu      sync.RWMutex
	entries map[worldSlotKey]worldEntry
}

func newWorldManager() *WorldManager {
	return &WorldManager{
		entries: make(map[worldSlotKey]worldEntry),
	}
}

func (wm *WorldManager) Register(msg *uproto.WorldRegister) {
	if msg.LineID <= 0 || msg.WorldTid <= 0 {
		return
	}
	wm.mu.Lock()
	wm.entries[worldSlotKey{lineID: msg.LineID, worldTid: msg.WorldTid}] = worldEntry{
		lineID:      msg.LineID,
		worldTid:    msg.WorldTid,
		worldType:   msg.WorldType,
		worldID:     msg.WorldID,
		priority:    msg.WorldPriority,
		playerCount: msg.PlayerCount,
		maxPlayers:  msg.MaxPlayerCount,
	}
	wm.mu.Unlock()
}

func (wm *WorldManager) RemoveLine(lineID int32) {
	wm.mu.Lock()
	for k := range wm.entries {
		if k.lineID == lineID {
			delete(wm.entries, k)
		}
	}
	wm.mu.Unlock()
}

// ChooseLine selects the target GS line for (worldTid, curLine, dstLine, force).
func (wm *WorldManager) ChooseLine(lines *LineHub, worldTid, curLine, dstLine int32, force bool) int32 {
	wm.mu.RLock()
	var cands []worldEntry
	for _, e := range wm.entries {
		if e.worldTid == worldTid {
			cands = append(cands, e)
		}
	}
	wm.mu.RUnlock()

	hasLine := func(lid int32) bool {
		if lid <= 0 {
			return false
		}
		for _, c := range cands {
			if c.lineID == lid {
				return true
			}
		}
		return false
	}

	if dstLine > 0 {
		if hasLine(dstLine) {
			return dstLine
		}
		if force && lines != nil && lines.PickLine(dstLine) == dstLine {
			return dstLine
		}
	}
	if !force && curLine > 0 && hasLine(curLine) {
		return curLine
	}
	if len(cands) > 0 {
		sort.Slice(cands, func(i, j int) bool {
			if cands[i].priority != cands[j].priority {
				return cands[i].priority > cands[j].priority
			}
			if cands[i].playerCount != cands[j].playerCount {
				return cands[i].playerCount < cands[j].playerCount
			}
			return cands[i].lineID < cands[j].lineID
		})
		for _, c := range cands {
			if lines == nil || lines.PickLine(c.lineID) == c.lineID {
				return c.lineID
			}
		}
	}
	if lines != nil {
		if dstLine > 0 && lines.PickLine(dstLine) == dstLine {
			return dstLine
		}
		return lines.PickLine(curLine)
	}
	return 0
}

type activeInstance struct {
	instanceID uint32
	tid        int32
	worldTid   int32
	worldType  int32
	lineID     int32
	creatorID  int64
	teamID     int64
}

// InstanceManager tracks registered instance templates per line and active instances.
type InstanceManager struct {
	mu        sync.RWMutex
	templates map[int32]uproto.InstanceOpenInfo
	tidLines  map[int32][]int32
	active    map[uint32]*activeInstance
}

func newInstanceManager() *InstanceManager {
	return &InstanceManager{
		templates: make(map[int32]uproto.InstanceOpenInfo),
		tidLines:  make(map[int32][]int32),
		active:    make(map[uint32]*activeInstance),
	}
}

func (im *InstanceManager) RegisterServer(lineID int32, openList []uproto.InstanceOpenInfo) {
	if lineID <= 0 {
		return
	}
	im.mu.Lock()
	defer im.mu.Unlock()
	for tid, list := range im.tidLines {
		kept := list[:0]
		for _, id := range list {
			if id != lineID {
				kept = append(kept, id)
			}
		}
		im.tidLines[tid] = kept
	}
	for _, info := range openList {
		im.templates[info.TID] = info
		im.tidLines[info.TID] = append(im.tidLines[info.TID], lineID)
	}
}

func (im *InstanceManager) RemoveLine(lineID int32) {
	im.mu.Lock()
	for tid, list := range im.tidLines {
		kept := list[:0]
		for _, id := range list {
			if id != lineID {
				kept = append(kept, id)
			}
		}
		im.tidLines[tid] = kept
	}
	for instID, inst := range im.active {
		if inst.lineID == lineID {
			delete(im.active, instID)
		}
	}
	im.mu.Unlock()
}

func (im *InstanceManager) GetTemplate(tid int32) (uproto.InstanceOpenInfo, bool) {
	im.mu.RLock()
	info, ok := im.templates[tid]
	im.mu.RUnlock()
	return info, ok
}

func (im *InstanceManager) PickHostLine(tid int32, lines *LineHub) (int32, int32) {
	im.mu.RLock()
	list := append([]int32(nil), im.tidLines[tid]...)
	templ := im.templates[tid]
	im.mu.RUnlock()

	sort.Slice(list, func(i, j int) bool { return list[i] < list[j] })
	for _, lid := range list {
		if lines == nil || lines.PickLine(lid) == lid {
			worldTid := templ.WorldTID
			if worldTid <= 0 {
				worldTid = tid
			}
			return lid, worldTid
		}
	}
	if lines != nil {
		return lines.PickLine(0), templ.WorldTID
	}
	return 0, templ.WorldTID
}

func (im *InstanceManager) PutActive(inst *activeInstance) {
	im.mu.Lock()
	im.active[inst.instanceID] = inst
	im.mu.Unlock()
}

func (im *InstanceManager) GetActive(instID uint32) (*activeInstance, bool) {
	im.mu.RLock()
	inst, ok := im.active[instID]
	im.mu.RUnlock()
	return inst, ok
}

func (im *InstanceManager) RemoveActive(instID uint32) {
	im.mu.Lock()
	delete(im.active, instID)
	im.mu.Unlock()
}

// --- Map / Line / Instance handlers on Server ---

func (s *Server) handleWorldRegister(body []byte) {
	var msg uproto.WorldRegister
	if decodeProto(body, &msg) == nil {
		s.worlds.Register(&msg)
	}
}

func (s *Server) handleInstanceServerRegister(body []byte) {
	var msg uproto.InstanceServerRegister
	if decodeProto(body, &msg) == nil {
		s.insts.RegisterServer(msg.LineID, msg.OpenList)
	}
}

func (s *Server) handlePlayerChangeWorld(p *PeerConn, curLineID int32, body []byte) {
	var msg uproto.PlayerChangeWorld
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	if curLineID <= 0 {
		if online, ok := s.roles.GetOnline(msg.Roleid); ok {
			curLineID = online.LineID
		}
	}
	targetLine := s.worlds.ChooseLine(s.lines, msg.WorldTid, curLineID, msg.DstLineID, msg.ForceChooseLine != 0)
	if targetLine <= 0 {
		log.Printf("ctrl[world] PlayerChangeWorld no target line role=%d world=%d", msg.Roleid, msg.WorldTid)
		return
	}
	if targetLine == curLineID && curLineID > 0 {
		_ = p.SendProto(uproto.TypePlayerChangeWorldRe, &uproto.PlayerChangeWorldRe{
			Roleid:   msg.Roleid,
			WorldTid: msg.WorldTid,
			WorldPos: msg.WorldPos,
		})
		return
	}

	var uclientSID uint32
	if online, ok := s.roles.GetOnline(msg.Roleid); ok {
		uclientSID = online.UclientSid
	}
	_ = p.SendProto(uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
		Roleid:     msg.Roleid,
		UclientSid: uclientSID,
		LineID:     targetLine,
		WorldPos:   msg.WorldPos,
		WorldTid:   msg.WorldTid,
		Reason:     0,
	})
}

func (s *Server) handlePlayerChangeLineRe(p *PeerConn, body []byte) {
	var msg uproto.PlayerChangeLineRe
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	online, hasOnline := s.roles.GetOnline(msg.Roleid)
	var gateSID uint32
	var gateID int32
	var aid []byte
	var oldLine int32
	var uclientSID = msg.UclientSid
	if hasOnline {
		gateSID = online.GateSID
		gateID = online.GateID
		aid = online.AccountID
		oldLine = online.LineID
		if uclientSID == 0 {
			uclientSID = online.UclientSid
		}
	} else {
		oldLine = s.lines.LineIDForPeer(p)
	}

	sendErr := func(ret int32) {
		msg.Retcode = ret
		if gateSID != 0 {
			_ = s.gates.SendProtoToGate(gateSID, uproto.TypePlayerChangeLineRe, &msg)
		} else if gateID > 0 {
			_ = s.gates.SendProtoToGateID(gateID, uproto.TypePlayerChangeLineRe, &msg)
		}
	}

	if msg.Retcode != 0 {
		sendErr(msg.Retcode)
		return
	}

	targetLine := msg.LineID
	if targetLine <= 0 || s.lines.PickLine(targetLine) != targetLine {
		targetLine = s.worlds.ChooseLine(s.lines, msg.WorldTid, 0, msg.LineID, true)
	}
	if targetLine <= 0 {
		sendErr(-1)
		return
	}

	var chID int32
	var loginIP int32
	var dev []byte
	if len(aid) > 0 {
		if sess := s.acct.Get(aid); sess != nil {
			chID = sess.ChannelID
			loginIP = sess.LoginIP
			dev = bytes.Clone(sess.DeviceUniqid)
			if gateSID == 0 {
				gateSID = sess.GateSID
			}
			if gateID <= 0 {
				gateID = sess.GateID
			}
		}
	}

	loginType := uint8(msg.Reason)
	loginWorldTid := msg.WorldTid
	switch msg.Reason {
	case 2, 5, 8, 10, 12, 14, 16, 19, 23, 25, 29:
		loginWorldTid = int32(msg.WorldPos.WorldID)
		r := gnet.NewReader(msg.AuxData)
		oldWorldTid := r.I32()
		ox := r.F32()
		oy := r.F32()
		oz := r.F32()
		if r.Err() == nil && oldWorldTid > 0 {
			s.roles.SetOldPos(msg.Roleid, oldPosInfo{
				valid:    true,
				lineID:   oldLine,
				worldTid: oldWorldTid,
				x:        ox,
				y:        oy,
				z:        oz,
			}, msg.WorldPos.WorldID)
		} else {
			s.roles.SetCurInstanceID(msg.Roleid, msg.WorldPos.WorldID)
		}
	case 3, 7, 9, 11, 13, 15, 17, 20, 22, 24, 26, 31:
		s.roles.ClearOldPos(msg.Roleid)
	case 21:
		r := gnet.NewReader(msg.AuxData)
		oldWorldTid := r.I32()
		ox := r.F32()
		oy := r.F32()
		oz := r.F32()
		if r.Err() == nil && oldWorldTid > 0 {
			s.roles.SetOldPos(msg.Roleid, oldPosInfo{
				valid:    true,
				lineID:   oldLine,
				worldTid: oldWorldTid,
				x:        ox,
				y:        oy,
				z:        oz,
			}, 0)
		} else {
			s.roles.SetCurInstanceID(msg.Roleid, 0)
		}
	case 30:
		r := gnet.NewReader(msg.AuxData)
		oldWorldTid := r.I32()
		ox := r.F32()
		oy := r.F32()
		oz := r.F32()
		if r.Err() == nil && oldWorldTid > 0 {
			s.roles.SetOldPos(msg.Roleid, oldPosInfo{
				valid:    true,
				lineID:   oldLine,
				worldTid: oldWorldTid,
				x:        ox,
				y:        oy,
				z:        oz,
			}, msg.WorldPos.WorldID)
		}
	case 4, 33:
		s.roles.SetCurInstanceID(msg.Roleid, 0)
	default:
		loginType = 0
		s.roles.SetCurInstanceID(msg.Roleid, 0)
	}

	s.roles.SetPending(&PendingLogin{
		RoleID:        msg.Roleid,
		AccountID:     aid,
		GateSID:       gateSID,
		GateID:        gateID,
		UclientSid:    uclientSID,
		LineID:        targetLine,
		IsSwitch:      true,
		OldLineID:     oldLine,
		SwitchReason:  msg.Reason,
		SwitchAuxData: bytes.Clone(msg.AuxData),
	})

	pl := &uproto.PlayerLogin{
		Roleid:       msg.Roleid,
		LineID:       targetLine,
		GateID:       gateID,
		UclientSid:   uclientSID,
		LoginIP:      loginIP,
		LoginType:    loginType,
		Flag:         0,
		WorldTid:     loginWorldTid,
		X:            msg.WorldPos.X,
		Y:            msg.WorldPos.Y,
		Z:            msg.WorldPos.Z,
		ChannelID:    chID,
		DeviceUniqid: dev,
	}
	if !s.lines.SendProtoToLine(targetLine, uproto.TypePlayerLogin, pl) {
		s.roles.PopPending(msg.Roleid)
		sendErr(-1)
	}
}

func (s *Server) handleInstanceCreateRequest(p *PeerConn, body []byte) {
	var msg uproto.InstanceCreateRequest
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	online, hasOnline := s.roles.GetOnline(msg.Roleid)
	var creatorLineID int32
	var uclientSID uint32
	if hasOnline {
		creatorLineID = online.LineID
		uclientSID = online.UclientSid
	}
	sendToCreatorLine := func(typeID uint32, m gnetEncoder) {
		if creatorLineID > 0 {
			if gp := s.lines.PeerForLine(creatorLineID); gp != nil {
				_ = gp.SendProto(typeID, m)
				return
			}
		}
		if p != nil {
			_ = p.SendProto(typeID, m)
		}
	}

	targetLine, worldTid := s.insts.PickHostLine(msg.TID, s.lines)
	if targetLine <= 0 {
		if msg.From == 0 && msg.Roleid > 0 {
			sendToCreatorLine(uproto.TypeInstanceCreateRe, &uproto.InstanceCreateRe{
				Retcode:    -1,
				TID:        msg.TID,
				CreatorID:  msg.Roleid,
				TeamID:     msg.TeamID,
				NotifierID: msg.Roleid,
			})
		}
		return
	}
	rpcReq := &uproto.InstanceCreateReq{
		From:          msg.From,
		PlatformType:  msg.PlatformType,
		WorldType:     msg.WorldType,
		TID:           msg.TID,
		CreatorID:     msg.Roleid,
		TeamID:        msg.TeamID,
		RoleList:      msg.RoleList,
		TeamID2:       msg.TeamID2,
		RoleList2:     msg.RoleList2,
		Param:         msg.Param,
		RealCreatorID: msg.RealCreatorID,
	}
	peer := s.lines.PeerForLine(targetLine)
	if peer == nil {
		if msg.From == 0 && msg.Roleid > 0 {
			sendToCreatorLine(uproto.TypeInstanceCreateRe, &uproto.InstanceCreateRe{
				Retcode:    -1,
				TID:        msg.TID,
				CreatorID:  msg.Roleid,
				TeamID:     msg.TeamID,
				NotifierID: msg.Roleid,
			})
		}
		return
	}
	resBytes, err := peer.CallRPCSync(uproto.TypeInstanceCreate, rpcReq, 10*time.Second)
	re := &uproto.InstanceCreateRe{
		Retcode:    -1,
		TID:        msg.TID,
		CreatorID:  msg.Roleid,
		TeamID:     msg.TeamID,
		LineID:     targetLine,
		NotifierID: msg.Roleid,
	}
	templ, hasTempl := s.insts.GetTemplate(msg.TID)
	wType := msg.WorldType
	if hasTempl && templ.InstanceType != 0 {
		wType = templ.InstanceType
	}
	if err == nil {
		var res uproto.InstanceCreateRes
		if decodeProto(resBytes, &res) == nil {
			re.Retcode = res.Retcode
			re.InstanceID = res.InstanceID
			if res.Retcode == 0 && res.InstanceID > 0 {
				if worldTid <= 0 {
					worldTid = msg.TID
				}
				s.insts.PutActive(&activeInstance{
					instanceID: res.InstanceID,
					tid:        msg.TID,
					worldTid:   worldTid,
					worldType:  wType,
					lineID:     targetLine,
					creatorID:  msg.Roleid,
					teamID:     msg.TeamID,
				})
			}
		}
	}
	log.Printf("ctrl[inst] create from=%d wt=%d tid=%d role=%d team=%d roles=%d -> line=%d ret=%d inst=%d",
		msg.From, msg.WorldType, msg.TID, msg.Roleid, msg.TeamID, len(msg.RoleList), targetLine, re.Retcode, re.InstanceID)
	if msg.From == 0 && msg.Roleid > 0 {
		sendToCreatorLine(uproto.TypeInstanceCreateRe, re)
	}
	if re.Retcode == 0 && re.InstanceID > 0 {
		reason := int32(10)
		if (hasTempl && templ.InstanceType == 5) || msg.WorldType == 5 {
			reason = 16
		}
		if msg.From == 0 && msg.Roleid > 0 {
			sendToCreatorLine(uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
				Roleid:     msg.Roleid,
				UclientSid: uclientSID,
				LineID:     targetLine,
				WorldPos:   uproto.UCoordinate{WorldID: re.InstanceID},
				WorldTid:   msg.TID,
				Reason:     reason,
			})
		}
		var memberIDs []int64
		if len(msg.RoleList) > 0 {
			memberIDs = make([]int64, 0, len(msg.RoleList))
			for _, mem := range msg.RoleList {
				memberIDs = append(memberIDs, mem.Roleid)
			}
		} else if msg.TeamID > 0 && s.teams != nil {
			memberIDs = s.teams.MemberIDs(msg.TeamID)
		}
		for _, mid := range memberIDs {
			if mid <= 0 || (msg.From == 0 && mid == msg.Roleid) {
				continue
			}
			mo, mOnline := s.roles.GetOnline(mid)
			if !mOnline || mo.LineID <= 0 {
				continue
			}
			_ = s.lines.SendProtoToLine(mo.LineID, uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
				Roleid:     mid,
				UclientSid: mo.UclientSid,
				LineID:     targetLine,
				WorldPos:   uproto.UCoordinate{WorldID: re.InstanceID},
				WorldTid:   msg.TID,
				Reason:     reason,
			})
		}
	}
}

func (s *Server) handleInstanceEnter(p *PeerConn, body []byte) {
	var msg uproto.InstanceEnter
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	online, hasOnline := s.roles.GetOnline(msg.Roleid)
	var curLineID int32
	var uclientSID uint32
	if hasOnline {
		curLineID = online.LineID
		uclientSID = online.UclientSid
	}
	sendToCurLine := func(typeID uint32, m gnetEncoder) {
		if curLineID > 0 {
			if gp := s.lines.PeerForLine(curLineID); gp != nil {
				_ = gp.SendProto(typeID, m)
				return
			}
		}
		if p != nil {
			_ = p.SendProto(typeID, m)
		}
	}
	targetLine := msg.LineID
	if inst, ok := s.insts.GetActive(msg.InstanceID); ok {
		targetLine = inst.lineID
	} else if targetLine <= 0 {
		targetLine, _ = s.insts.PickHostLine(msg.TID, s.lines)
	}
	if targetLine <= 0 || !s.lines.HasLine(targetLine) {
		sendToCurLine(uproto.TypeInstanceEnterRe, &uproto.InstanceEnterRe{
			Retcode: -1,
			Roleid:  msg.Roleid,
			TID:     msg.TID,
		})
		return
	}
	log.Printf("ctrl[inst] enter role=%d tid=%d inst=%d -> line=%d", msg.Roleid, msg.TID, msg.InstanceID, targetLine)
	sendToCurLine(uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
		Roleid:     msg.Roleid,
		UclientSid: uclientSID,
		LineID:     targetLine,
		WorldPos:   uproto.UCoordinate{WorldID: msg.InstanceID},
		WorldTid:   0,
		Reason:     10,
	})
}

func (s *Server) handleInstanceLeave(p *PeerConn, body []byte) {
	var msg uproto.InstanceLeave
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	online, hasOnline := s.roles.GetOnline(msg.Roleid)
	var curLineID int32
	var uclientSID uint32
	if hasOnline {
		curLineID = online.LineID
		uclientSID = online.UclientSid
	}
	sendToCurLine := func(typeID uint32, m gnetEncoder) {
		if curLineID > 0 {
			if gp := s.lines.PeerForLine(curLineID); gp != nil {
				_ = gp.SendProto(typeID, m)
				return
			}
		}
		if p != nil {
			_ = p.SendProto(typeID, m)
		}
	}

	if msg.WorldTid > 0 {
		targetLine := s.worlds.ChooseLine(s.lines, msg.WorldTid, 0, msg.TargetLineID, false)
		if targetLine <= 0 {
			targetLine = s.lines.PickLine(msg.TargetLineID)
		}
		if targetLine <= 0 {
			return
		}
		s.roles.ClearOldPos(msg.Roleid)
		log.Printf("ctrl[inst] leave role=%d inst=%d dst_world=%d -> line=%d", msg.Roleid, msg.InstanceID, msg.WorldTid, targetLine)
		sendToCurLine(uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
			Roleid:     msg.Roleid,
			UclientSid: uclientSID,
			LineID:     targetLine,
			WorldPos:   uproto.UCoordinate{WorldID: 0, X: msg.Posx, Y: msg.Posy, Z: msg.Posz},
			WorldTid:   msg.WorldTid,
			Reason:     11,
		})
		return
	}

	if oldPos, ok := s.roles.GetOldPos(msg.Roleid); ok && oldPos.valid {
		var targetLine int32
		if oldPos.lineID > 0 && s.lines.HasLine(oldPos.lineID) {
			targetLine = oldPos.lineID
		} else {
			targetLine = s.worlds.ChooseLine(s.lines, oldPos.worldTid, 0, oldPos.lineID, false)
		}
		if targetLine <= 0 {
			targetLine = s.lines.PickLine(0)
		}
		if targetLine <= 0 {
			return
		}
		s.roles.ClearOldPos(msg.Roleid)
		log.Printf("ctrl[inst] leave role=%d inst=%d dst_world=%d -> line=%d", msg.Roleid, msg.InstanceID, oldPos.worldTid, targetLine)
		sendToCurLine(uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
			Roleid:     msg.Roleid,
			UclientSid: uclientSID,
			LineID:     targetLine,
			WorldPos:   uproto.UCoordinate{WorldID: 0, X: oldPos.x, Y: oldPos.y, Z: oldPos.z},
			WorldTid:   oldPos.worldTid,
			Reason:     11,
		})
	}
}

func (s *Server) handleInstanceDestroy(body []byte) {
	var msg uproto.InstanceDestroy
	if decodeProto(body, &msg) == nil && msg.InstanceID > 0 {
		s.insts.RemoveActive(msg.InstanceID)
	}
}

func (s *Server) handleInstanceStatusSync(body []byte) {
	var msg uproto.InstanceStatusSync
	if decodeProto(body, &msg) == nil && msg.Status == 0 && msg.InstanceID > 0 {
		s.insts.RemoveActive(msg.InstanceID)
	}
}
