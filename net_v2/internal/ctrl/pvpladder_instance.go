package ctrl

import (
	"encoding/binary"
	"log"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// Offline 1v1 arena (pvp ladder) challenge instance, ported from the original
// PvpLadderMgr::Handle_InstanceCreateRequest, which InstanceManager::CreateInstance
// calls for world type 3 before it asks a gs to create the instance.
//
// The gs sends InstanceCreateRequest.Param = raw (little-endian) {i64 defender,
// i32 rank}. The ctrl checks the challenge and replaces Param in the
// InstanceCreate rpc with OctetsStream {i64 defender, i32 rank, i32 high rank,
// octets defender name}. Without it the gs cannot set up the fight (robots
// have no role record, so the gs takes them from this data).
const (
	pvpLadderInstanceWorldType = 3
	errPvpLadderNotLoaded      = 0x1a9
	errPvpLadderTarget         = 0x1aa
	errPvpLadderOffline        = 0x122
	errPvpLadderLevel          = 0x178
	pvpLadderMinLevel          = 20 // level <= 19 refused
)

// instanceParam returns the InstanceCreate param for a ladder challenge, or a
// non-zero retcode.
func (pm *PvpLadderManager) instanceParam(s *Server, msg *uproto.InstanceCreateRequest) ([]byte, int32) {
	if len(msg.Param) < 12 {
		return nil, errPvpLadderTarget
	}
	defender := int64(binary.LittleEndian.Uint64(msg.Param[0:8]))
	rank := int32(binary.LittleEndian.Uint32(msg.Param[8:12]))
	if defender == msg.Roleid {
		return nil, errPvpLadderTarget
	}
	online, ok := s.roles.GetOnline(msg.Roleid)
	if !ok {
		return nil, errPvpLadderOffline
	}
	if online.Level < pvpLadderMinLevel {
		return nil, errPvpLadderLevel
	}

	pm.mu.RLock()
	total := len(pm.table.Items)
	if total == 0 {
		pm.mu.RUnlock()
		return nil, errPvpLadderNotLoaded
	}
	if rank <= 0 || int(rank) > total || rank > pvpLadderCapacity {
		pm.mu.RUnlock()
		return nil, errPvpLadderTarget
	}
	item := pm.table.Items[rank-1]
	pm.mu.RUnlock()
	if item.Roleid != defender {
		// the list the client saw is stale: send the fresh one
		pm.sendClientData(s, msg.Roleid)
		return nil, errPvpLadderTarget
	}

	highRank := int32(pvpLadderUnranked)
	if c, ok := s.roles.GetCached(msg.Roleid); ok && c.PvpRecord.HighRank > 0 {
		highRank = c.PvpRecord.HighRank
	}
	return pvpLadderInstanceData(defender, rank, highRank, item.Name), 0
}

// pvpLadderInstanceData is what PLWorldManager::CreateInstanceInGS reads:
// OctetsStream >> long >> int >> int >> Octets.
func pvpLadderInstanceData(defender int64, rank, highRank int32, name []byte) []byte {
	w := gnet.NewWriter(32 + len(name))
	w.I64(defender)
	w.I32(rank)
	w.I32(highRank)
	w.Octets(name)
	return w.Bytes()
}

// pvpLadderInstanceParam applies the ladder check to a world type 3 create
// request. It returns false (and has answered the creator) when refused.
func (s *Server) pvpLadderInstanceParam(msg *uproto.InstanceCreateRequest, reply func(uint32, gnetEncoder)) bool {
	if msg.WorldType != pvpLadderInstanceWorldType || s.pvpLadder == nil {
		return true
	}
	param, ret := s.pvpLadder.instanceParam(s, msg)
	log.Printf("ctrl[pvpladder] challenge role=%d tid=%d param=%d bytes -> ret=%d", msg.Roleid, msg.TID, len(msg.Param), ret)
	if ret != 0 {
		if msg.From == 0 && msg.Roleid > 0 {
			reply(uproto.TypeInstanceCreateRe, &uproto.InstanceCreateRe{
				Retcode: ret, TID: msg.TID, CreatorID: msg.Roleid, TeamID: msg.TeamID, NotifierID: msg.Roleid,
			})
		}
		return false
	}
	msg.Param = param
	return true
}
