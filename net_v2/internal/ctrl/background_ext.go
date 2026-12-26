package ctrl

import (
	"log"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// background_ext.go (2026-12-06, net_v2 section 2): ctrl background work that
// the Go ctrl did not do yet.
//
//   - Role deletion: RoleInfoManager::OnDBConnect loads the deleted / renamed
//     role lists (DBRoleDelInfoLoad, DBRoleRenameInfoLoad, paged by Handle);
//     GetRoleInfo::HandleRoleList removes a role whose status has the deleted
//     bit (DBDeleteRole). The original gamedb ran the wait-delete timer itself;
//     net_v2 DB has no timer, so ctrl asks DB every hour for roles whose
//     wait time is over and deletes them (status must still be "deleting").
//   - Red packets: RedPacketManager::Update erases timed-out packets and sends
//     their ids to DB (DBDeleteRedPacket, at most 999 a call). Go ctrl only
//     marked them expired, so the DB table kept growing.
//   - Top-up awards: AcceptChargeAward (GS) -> DBAcceptChargeAward ->
//     VDataEndSync + AcceptChargeAward_Re to GS (DBAcceptChargeAward::DoResponse).

const (
	roleDeleteInterval   = time.Hour
	roleDeleteFirstDelay = time.Minute
	redPacketDeleteDelay = time.Minute // let DBRedPacketExpire land first
	redPacketDeleteBatch = 999
)

type bgState struct {
	mu sync.Mutex

	dbUpAt         time.Time
	lastRoleDelRun time.Time
	roleDelRunning bool
	deletedRoles   map[int64]struct{}  // del_roles
	renamedRoles   map[int64][]byte    // rename_roles
	deletedCount   int                 // roles deleted by ctrl since start
	lastRoleDelErr string
	pendingDue     int

	rpQueue []queuedRedPacketDel
	rpSent  int

	items ItemTable // admin whole-server mail items (admin_ops.go)
}

type queuedRedPacketDel struct {
	id uint32
	at time.Time
}

func newBgState() *bgState {
	return &bgState{deletedRoles: map[int64]struct{}{}, renamedRoles: map[int64][]byte{}}
}

// onBgDBConnect: load the deleted / renamed role lists and plan the first
// deletion pass.
func (s *Server) onBgDBConnect() {
	b := s.ext.bg
	b.mu.Lock()
	b.dbUpAt = time.Now()
	b.mu.Unlock()
	go s.loadRoleDelRenameInfo()
	go s.LoadForbidsFromDB()
}

// onBgTick runs every 30 s.
func (s *Server) onBgTick(now time.Time) {
	b := s.ext.bg
	b.mu.Lock()
	runDel := !b.roleDelRunning && !b.dbUpAt.IsZero() && now.Sub(b.dbUpAt) >= roleDeleteFirstDelay &&
		now.Sub(b.lastRoleDelRun) >= roleDeleteInterval
	if runDel {
		b.roleDelRunning = true
		b.lastRoleDelRun = now
	}
	b.mu.Unlock()
	if runDel {
		go func() {
			s.processDueRoleDeletes(now)
			b.mu.Lock()
			b.roleDelRunning = false
			b.mu.Unlock()
		}()
	}
	go s.flushRedPacketDeletes(now)
}

// --- deleted / renamed roles ---

func (s *Server) loadRoleDelRenameInfo() {
	if s.db == nil || !s.db.Connected() {
		return
	}
	del := map[int64]struct{}{}
	var handle []byte
	for i := 0; i < forbidPageLimit; i++ {
		raw, err := s.db.CallRPCSync(uproto.TypeDBRoleDelInfoLoad, &uproto.DBRoleDelInfoLoadReq{Handle: handle}, 30*time.Second)
		if err != nil {
			break
		}
		var res uproto.DBRoleDelInfoLoadRes
		if decodeProto(raw, &res) != nil || res.Retcode != uproto.ErrSuccess {
			break
		}
		for _, r := range res.Roles {
			if r.Timestamp == 0 { // entries of the merge tool; wait-delete entries carry their due time
				del[r.Roleid] = struct{}{}
			}
		}
		if len(res.Handle) == 0 || string(res.Handle) == string(handle) {
			break
		}
		handle = res.Handle
	}
	ren := map[int64][]byte{}
	handle = nil
	for i := 0; i < forbidPageLimit; i++ {
		raw, err := s.db.CallRPCSync(uproto.TypeDBRoleRenameInfoLoad, &uproto.DBRoleRenameInfoLoadReq{Handle: handle}, 30*time.Second)
		if err != nil {
			break
		}
		var res uproto.DBRoleRenameInfoLoadRes
		if decodeProto(raw, &res) != nil || res.Retcode != uproto.ErrSuccess {
			break
		}
		for _, r := range res.Roles {
			ren[r.Roleid] = append([]byte(nil), r.Rolename...)
		}
		if len(res.Handle) == 0 || string(res.Handle) == string(handle) {
			break
		}
		handle = res.Handle
	}
	b := s.ext.bg
	b.mu.Lock()
	for id := range del {
		b.deletedRoles[id] = struct{}{}
	}
	b.renamedRoles = ren
	b.mu.Unlock()
	log.Printf("ctrl roles: %d deleted, %d renamed role records loaded", len(del), len(ren))
}

// IsRoleDeleted / RenamedRoleName are RoleInfoManager::IsDeleted /
// FindRenamedRole (the original uses them to fix friend lists).
func (s *Server) IsRoleDeleted(roleID int64) bool {
	b := s.ext.bg
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.deletedRoles[roleID]
	return ok
}

func (s *Server) RenamedRoleName(roleID int64) ([]byte, bool) {
	b := s.ext.bg
	b.mu.Lock()
	defer b.mu.Unlock()
	n, ok := b.renamedRoles[roleID]
	return n, ok
}

// processDueRoleDeletes deletes roles whose wait-delete time is over.
func (s *Server) processDueRoleDeletes(now time.Time) {
	if s.db == nil || !s.db.Connected() {
		return
	}
	var due []int64
	var handle []byte
	for i := 0; i < forbidPageLimit; i++ {
		raw, err := s.db.CallRPCSync(uproto.TypeDBRoleDelInfoLoad, &uproto.DBRoleDelInfoLoadReq{Handle: handle}, 30*time.Second)
		if err != nil {
			s.setRoleDelErr(err.Error())
			return
		}
		var res uproto.DBRoleDelInfoLoadRes
		if decodeProto(raw, &res) != nil || res.Retcode != uproto.ErrSuccess {
			break
		}
		for _, r := range res.Roles {
			if r.Timestamp > 0 && int64(r.Timestamp) <= now.Unix() {
				due = append(due, r.Roleid)
			}
		}
		if len(res.Handle) == 0 || string(res.Handle) == string(handle) {
			break
		}
		handle = res.Handle
	}
	b := s.ext.bg
	b.mu.Lock()
	b.pendingDue = len(due)
	b.mu.Unlock()
	for _, rid := range due {
		if _, online := s.roles.GetOnline(rid); online {
			continue
		}
		// Only a role still marked "deleting" (undo removes the wait entry,
		// but check anyway: DBDeleteRole itself does not).
		raw, err := s.db.CallRPCSync(uproto.TypeGetRoleInfo, &uproto.RoleId{Id: rid}, 10*time.Second)
		if err != nil {
			continue
		}
		var info uproto.GetRoleInfoRes
		if decodeProto(raw, &info) != nil || info.Retcode != uproto.ErrSuccess {
			continue
		}
		st := uint8(info.Value.Status)
		if st != uproto.BaseStatusDeleting && st != uproto.BaseStatusDeleted {
			continue
		}
		s.deleteRoleFinal(rid)
	}
}

func (s *Server) setRoleDelErr(e string) {
	b := s.ext.bg
	b.mu.Lock()
	b.lastRoleDelErr = e
	b.mu.Unlock()
}

// deleteRoleFinal removes a role from DB for good (DBDeleteRole) and from ctrl.
func (s *Server) deleteRoleFinal(roleID int64) bool {
	if s.db == nil || !s.db.Connected() {
		return false
	}
	raw, err := s.db.CallRPCSync(uproto.TypeDBDeleteRole, &uproto.DBDeleteRoleReq{Roleid: roleID}, 15*time.Second)
	if err != nil {
		s.setRoleDelErr(err.Error())
		return false
	}
	var res uproto.DBDeleteRoleRes
	if decodeProto(raw, &res) != nil || res.Retcode != uproto.ErrSuccess {
		return false
	}
	s.onDelRoleNotify(&uproto.DelRoleNotify{Roleid: roleID, Accountid: res.Accountid, Rolelist: res.Rolelist,
		LeagueId: res.LeagueId, Sectmaster: res.Sectmaster, Rolename: res.Rolename}) // hestia_sdk.go (DelRoleNotify)
	b := s.ext.bg
	b.mu.Lock()
	b.deletedRoles[roleID] = struct{}{}
	b.deletedCount++
	b.mu.Unlock()
	log.Printf("ctrl roles: role %d (%s) of account %q deleted for good", roleID, uproto.DecodeUTF16LE(res.Rolename), res.Accountid)
	return true
}

// --- red packets ---

// queueRedPacketDelete is called by RedPacketManager.CleanupExpired with the
// ids it just expired.
func (s *Server) queueRedPacketDelete(ids []uint32) {
	if len(ids) == 0 || s.ext == nil || s.ext.bg == nil {
		return
	}
	b := s.ext.bg
	now := time.Now()
	b.mu.Lock()
	for _, id := range ids {
		b.rpQueue = append(b.rpQueue, queuedRedPacketDel{id: id, at: now})
	}
	b.mu.Unlock()
}

func (s *Server) flushRedPacketDeletes(now time.Time) {
	if s.db == nil || !s.db.Connected() {
		return
	}
	b := s.ext.bg
	b.mu.Lock()
	var ids []uint32
	keep := b.rpQueue[:0]
	for _, q := range b.rpQueue {
		if now.Sub(q.at) >= redPacketDeleteDelay && len(ids) < redPacketDeleteBatch {
			ids = append(ids, q.id)
		} else {
			keep = append(keep, q)
		}
	}
	b.rpQueue = keep
	b.mu.Unlock()
	if len(ids) == 0 {
		return
	}
	if _, err := s.db.CallRPCSync(uproto.TypeDBDeleteRedPacket, &uproto.DBDeleteRedPacketReq{Del: ids}, 15*time.Second); err != nil {
		s.queueRedPacketDelete(ids) // retry next tick
		return
	}
	b.mu.Lock()
	b.rpSent += len(ids)
	b.mu.Unlock()
}

// --- top-up awards ---

// handleAcceptChargeAward is AcceptChargeAward::Handle + DBAcceptChargeAward::DoResponse.
func (s *Server) handleAcceptChargeAward(p *PeerConn, payload []byte) {
	var msg uproto.AcceptChargeAward
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	reply := func(code int32, vd uproto.VitalRoleData) {
		if p == nil {
			return
		}
		_ = p.SendProto(uproto.TypeVDataEndSync, &uproto.VDataEndSync{Retcode: code, Roleid: msg.Roleid, Vdata: vd})
		_ = p.SendProto(uproto.TypeAcceptChargeAwardRe, &uproto.AcceptChargeAwardRe{
			Retcode: code, Roleid: msg.Roleid, ActivityTid: msg.ActivityTid, Mask: msg.Mask,
			AwardMoney: msg.AwardMoney, AwardBindCash: msg.AwardBindCash, AwardObjects: msg.AwardObjects,
		})
	}
	o, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		reply(uproto.ErrInvalidRole, uproto.VitalRoleData{})
		return
	}
	if s.db == nil || !s.db.Connected() {
		reply(uproto.ErrCommunication, uproto.VitalRoleData{})
		return
	}
	raw, err := s.db.CallRPCSync(uproto.TypeDBAcceptChargeAward, &uproto.DBAcceptChargeAwardReq{
		Accountid: o.AccountID, Roleid: msg.Roleid, ActivityTid: msg.ActivityTid, Mask: msg.Mask,
		AwardMoney: msg.AwardMoney, AwardBindCash: msg.AwardBindCash, AwardObjects: msg.AwardObjects, Vdata: msg.Vdata,
	}, 15*time.Second)
	if err != nil {
		reply(uproto.ErrCommunication, uproto.VitalRoleData{})
		return
	}
	var res uproto.DBAcceptChargeAwardRes
	if err := decodeProto(raw, &res); err != nil {
		reply(uproto.ErrDBDecode, uproto.VitalRoleData{})
		return
	}
	reply(res.Retcode, res.Vdata)
}

// AdminBackgroundView reports the background work for the panel.
func (s *Server) AdminBackgroundView() map[string]any {
	b := s.ext.bg
	b.mu.Lock()
	defer b.mu.Unlock()
	last := ""
	if !b.lastRoleDelRun.IsZero() {
		last = b.lastRoleDelRun.Format("2006-01-02 15:04:05")
	}
	out := map[string]any{
		"role_delete_last_run":  last,
		"role_delete_due":       b.pendingDue,
		"roles_deleted":         b.deletedCount,
		"role_delete_error":     b.lastRoleDelErr,
		"deleted_role_records":  len(b.deletedRoles),
		"renamed_role_records":  len(b.renamedRoles),
		"redpacket_queue":       len(b.rpQueue),
		"redpackets_deleted":    b.rpSent,
		"gs_debug_commands":     s.GSDebugCommandsEnabled(),
		"central_cs":            s.cfg.CentralCS,
		"pvp_daily_award_debug": s.pvpLadder != nil && s.pvpLadder.DailyAwardDebugEnabled(),
	}
	if s.camp != nil {
		out["camp_week_offset"] = s.camp.WeekOffset()
		out["camp_end_week"] = s.camp.EndWeek()
	}
	return out
}
