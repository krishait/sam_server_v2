package ctrl

import (
	"bytes"
	"log"
	"slices"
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

// WorldCountForLine returns the number of registered worlds hosted on lineID.
func (wm *WorldManager) WorldCountForLine(lineID int32) int {
	if wm == nil || lineID <= 0 {
		return 0
	}
	wm.mu.RLock()
	n := 0
	for k := range wm.entries {
		if k.lineID == lineID {
			n++
		}
	}
	wm.mu.RUnlock()
	return n
}

// ChooseLine selects the target GS line for (worldTid, curLine, dstLine, force).
// dstLine > 0 is honoured when that line hosts the world (or, with force, when
// the line is connected); otherwise the line is picked like the original
// WorldManager::ChooseLine (see chooseWorldLine).
func (wm *WorldManager) ChooseLine(lines *LineHub, worldTid, curLine, dstLine int32, force bool) int32 {
	return wm.ChooseLineForTeam(lines, worldTid, nil, curLine, dstLine, force)
}

// ChooseLineForTeam is ChooseLine with the original team weighting: teamCount(line)
// returns how many members of the player's team are on that line (nil = no team).
func (wm *WorldManager) ChooseLineForTeam(lines *LineHub, worldTid int32, teamCount func(lineID int32) int, curLine, dstLine int32, force bool) int32 {
	wm.mu.RLock()
	known := false
	hasDst := false
	for _, e := range wm.entries {
		if e.worldTid == worldTid {
			known = true
			if dstLine > 0 && e.lineID == dstLine {
				hasDst = true
			}
		}
	}
	wm.mu.RUnlock()

	if dstLine > 0 {
		if hasDst {
			return dstLine
		}
		if force && lines != nil && lines.PickLine(dstLine) == dstLine {
			return dstLine
		}
	}
	if known {
		// The world is registered: the original returns -1 (no switch) when every
		// line hosting it is hidden, full or line 9. Do not fall back to a line
		// that does not host the world, or the player bounces back after loading.
		return wm.chooseWorldLine(lines, worldTid, teamCount, curLine, force)
	}
	if lines != nil {
		if dstLine > 0 && lines.PickLine(dstLine) == dstLine {
			return dstLine
		}
		return lines.PickLine(curLine)
	}
	return 0
}

// Score weights of the original UENET::WorldManager::ChooseLine (ctrl 0x698784).
const (
	chooseLineTeamWeight  = 400000 // per team member already on that line
	chooseLineQuietBonus  = 200000 // line under 20% of its player limit
	chooseLineWorldFree   = 100000 // minus 100 per percent of the world's capacity in use
	chooseLineSkippedLine = 9      // line 9 is never picked by load balancing
)

// chooseWorldLine ports the original WorldManager::ChooseLine:
//   - without force, the current line wins if it hosts the world;
//   - line 9, hidden lines (attr 1) and full lines are skipped;
//   - score = 400000*team members on the line, plus 200000 if the line is under
//     20%, plus 100000 - 100*world fill %, plus world priority; highest wins;
//   - the chosen world's player count is increased by one (the original adds the
//     caller's count so back-to-back picks spread out before the next WorldRegister).
//
// Returns 0 when no line qualifies (the original returns -1).
func (wm *WorldManager) chooseWorldLine(lines *LineHub, worldTid int32, teamCount func(lineID int32) int, curLine int32, force bool) int32 {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	var keys []worldSlotKey
	for k, e := range wm.entries {
		if e.worldTid == worldTid {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].lineID < keys[j].lineID })

	best := int64(-1)
	var chosen *worldSlotKey
	for i := range keys {
		k := keys[i]
		e := wm.entries[k]
		if !force && curLine > 0 && e.lineID == curLine {
			chosen = &keys[i]
			break
		}
		if e.lineID == chooseLineSkippedLine {
			continue
		}
		var cur, limit int32
		if lines != nil {
			c, l, hidden, ok := lines.LineLoad(e.lineID)
			if !ok || hidden || c >= l {
				continue
			}
			cur, limit = c, l
		}
		score := int64(0)
		if teamCount != nil {
			score += int64(teamCount(e.lineID)) * chooseLineTeamWeight
		}
		if lines != nil && cur*10 < limit*2 {
			score += chooseLineQuietBonus
		}
		if e.maxPlayers > 0 {
			score += chooseLineWorldFree - 100*int64(e.playerCount*100/e.maxPlayers)
		} else {
			score += chooseLineWorldFree
		}
		score += int64(e.priority)
		if score > best {
			best = score
			chosen = &keys[i]
		}
	}
	if chosen == nil {
		return 0
	}
	e := wm.entries[*chosen]
	e.playerCount++
	wm.entries[*chosen] = e
	return e.lineID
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
	resume    map[int64]resumeInstance // role -> instance to go back into (instance_resume.go)
}

func newInstanceManager() *InstanceManager {
	return &InstanceManager{
		templates: make(map[int32]uproto.InstanceOpenInfo),
		tidLines:  make(map[int32][]int32),
		active:    make(map[uint32]*activeInstance),
		resume:    make(map[int64]resumeInstance),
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
	for role, r := range im.resume {
		if r.line == lineID {
			delete(im.resume, role)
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

// Hosts tells whether the line registered the instance template.
func (im *InstanceManager) Hosts(tid, line int32) bool {
	im.mu.RLock()
	defer im.mu.RUnlock()
	return line > 0 && slices.Contains(im.tidLines[tid], line)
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
	for role, r := range im.resume {
		if r.inst == instID {
			delete(im.resume, role)
		}
	}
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
	// Original ctrl: a positive dst_line is used as is; otherwise ChooseLine
	// picks a line hosting the world (team-aware). The switch is sent with
	// reason 4 so the GS logs the player in at the given world/position;
	// reason 0 made the GS load the DB position and bounce the player back.
	var targetLine int32
	if msg.DstLineID > 0 && s.lines.PickLine(msg.DstLineID) == msg.DstLineID {
		targetLine = msg.DstLineID
	} else {
		targetLine = s.worlds.ChooseLineForTeam(s.lines, msg.WorldTid, s.teamLineCounter(msg.Roleid), curLineID, 0, msg.ForceChooseLine != 0)
	}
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

	reason := int32(changeLineReasonWorld)
	var uclientSID uint32
	var fromWorld int32
	var fromPos uproto.UCoordinate
	if online, ok := s.roles.GetOnline(msg.Roleid); ok {
		uclientSID = online.UclientSid
		if online.OldPos.valid {
			fromWorld = online.OldPos.worldTid
			fromPos = uproto.UCoordinate{X: online.OldPos.x, Y: online.OldPos.y, Z: online.OldPos.z}
		}
	}
	if s.chaosMaze != nil && s.chaosMaze.IsChaosMaze(msg.WorldTid) {
		reason = changeLineReasonChaosMaze
		s.chaosMaze.PlayerEnter(msg.Roleid, msg.WorldTid, curLineID, fromWorld, fromPos)
	}
	_ = p.SendProto(uproto.TypePlayerChangeLine, &uproto.PlayerChangeLine{
		Roleid:     msg.Roleid,
		UclientSid: uclientSID,
		LineID:     targetLine,
		WorldPos:   msg.WorldPos,
		WorldTid:   msg.WorldTid,
		Reason:     reason,
	})
}

// changeLineReasonWorld is the PlayerChangeLine / PlayerLogin login_type for a
// general-world change: GS do_login case 4 uses the given world and position.
const (
	changeLineReasonWorld          = 4
	changeLineReasonChaosMazeLeave = 31
	changeLineReasonChaosMaze      = 33
)

// teamLineCounter returns a per-line team member counter for ChooseLine, or nil
// when the role has no team.
func (s *Server) teamLineCounter(roleID int64) func(lineID int32) int {
	if s.teams == nil {
		return nil
	}
	teamID := s.teams.TeamIDOf(roleID)
	if teamID == 0 {
		return nil
	}
	counts := make(map[int32]int)
	for _, mid := range s.teams.MemberIDs(teamID) {
		if mid == roleID {
			continue
		}
		if o, ok := s.roles.GetOnline(mid); ok && o.LineID > 0 {
			counts[o.LineID]++
		}
	}
	return func(lineID int32) int { return counts[lineID] }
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
		// Original: an invalid target line is replaced by ChooseLine (no force).
		targetLine = s.worlds.ChooseLineForTeam(s.lines, msg.WorldTid, s.teamLineCounter(msg.Roleid), oldLine, 0, false)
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

	var teamID int64
	if s.teams != nil {
		teamID = s.teams.TeamIDOf(msg.Roleid)
	}
	var chName, devModel, extra []byte
	var auth []uint8
	if len(aid) > 0 {
		chName, devModel, auth, extra = s.acct.LoginExtras(aid)
	}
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
		// The GS team instance heartbeat kicks a player whose team id does not
		// match the instance team, so the team must ride along on every switch.
		TeamID:      teamID,
		ChannelName: chName,
		DeviceModel: devModel,
		Auth:        auth,
		ExtraInfo:   extra,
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

	if !s.pvpLadderInstanceParam(&msg, sendToCreatorLine) { // pvpladder_instance.go
		return
	}

	targetLine, worldTid := s.insts.PickHostLine(msg.TID, s.lines)
	if msg.From == 1 && msg.PlatformType == PlatformTypeTeam && !s.cfg.CentralCS && len(msg.RoleList) > 0 { // platform_home.go
		if o, ok := s.roles.GetOnline(msg.RoleList[0].Roleid); ok && s.insts.Hosts(msg.TID, o.LineID) {
			targetLine = o.LineID
		}
	}
	if msg.WorldType == pvpLadderInstanceWorldType && s.insts.Hosts(msg.TID, creatorLineID) {
		targetLine = creatorLineID // the player stays on his line
	}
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
	if msg.From == 1 && msg.TeamID > 0 && s.teams != nil && s.teams.IsPlatformTeam(msg.TeamID) {
		// platform team (blood): members join the team and enter (team_platform.go)
		if re.Retcode == 0 && re.InstanceID > 0 {
			s.teams.OnPlatformInstanceCreate(msg.TeamID, targetLine, re.InstanceID, msg.TID)
		} else {
			s.teams.DropPlatformTeam(msg.TeamID)
		}
		return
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
		// Player-created instances follow the original OnInstanceCreate: only team
		// instance types notify the other members, and a template with Mode != 0
		// asks them first (InstanceCreate_Re to the member, the GS shows the enter
		// prompt) instead of pulling them in. System-created ones (From != 0, e.g.
		// matches) keep moving every listed role.
		askMembers := false
		if msg.From == 0 {
			if !isTeamInstanceType(wType) || msg.TeamID <= 0 {
				memberIDs = nil
			}
			askMembers = hasTempl && templ.Mode != 0
		}
		for _, mid := range memberIDs {
			if mid <= 0 || (msg.From == 0 && mid == msg.Roleid) {
				continue
			}
			mo, mOnline := s.roles.GetOnline(mid)
			if !mOnline || mo.LineID <= 0 {
				continue
			}
			if askMembers {
				mre := *re
				mre.NotifierID = mid
				_ = s.lines.SendProtoToLine(mo.LineID, uproto.TypeInstanceCreateRe, &mre)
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

// isTeamInstanceType reports the instance types whose creation is shared with
// the creator's team in the original ctrl (team dungeon variants 1, 6, 10).
func isTeamInstanceType(t int32) bool {
	return t == 1 || t == 6 || t == 10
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
	s.platform.clearEnroll(msg.Roleid)
	if msg.InstanceID >= gogsInstanceBase { // instance_resume.go
		s.insts.noteResume(msg.Roleid, resumeInstance{inst: msg.InstanceID, tid: msg.TID, line: targetLine, team: msg.TeamID})
	}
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
	if s.cfg.CentralCS {
		s.campInstDecRole(msg.Roleid)
		if s.centralHandleInstanceLeave(msg.Roleid, msg.InstanceID) {
			return
		}
	}
	s.insts.dropResume(msg.Roleid, msg.InstanceID) // instance_resume.go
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
		s.centralOnInstanceClosed(msg.InstanceID) // central_instances.go
		s.campInstOnClose(msg.InstanceID)         // central_camp_instance.go
		s.platformTeamInstanceGone(msg.InstanceID) // team_platform.go
		s.insts.RemoveActive(msg.InstanceID)
		s.homeOnInstanceGone(msg.InstanceID) // home_instance.go
	}
}

func (s *Server) handleInstanceStatusSync(body []byte) {
	var msg uproto.InstanceStatusSync
	if decodeProto(body, &msg) == nil && msg.Status == 0 && msg.InstanceID > 0 {
		s.centralOnInstanceClosed(msg.InstanceID) // central_instances.go
		s.campInstOnClose(msg.InstanceID)         // central_camp_instance.go
		s.platformTeamInstanceGone(msg.InstanceID) // team_platform.go
		s.insts.RemoveActive(msg.InstanceID)
		s.homeOnInstanceGone(msg.InstanceID) // home_instance.go
	}
}
