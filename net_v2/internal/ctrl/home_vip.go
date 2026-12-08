package ctrl

import (
	"log"

	"samnet/internal/uproto"
)

// home_vip.go (2026-12-08): CtrlVipLevelChange (RPC 1546, gamedb -> ctrl),
// CtrlVipLevelChange::DoRequest of the original ctrl. gamedb calls it after
// a top-up with the role's new VIP level; when the role owns a house (statu 2)
// with a lower level, the level goes up and the house is synced to the home
// line, and the answer names the house. A house locked by a running DB update
// (House byte 0 in the original, homeExtra.locked here) answers 0x125 without
// a house; any other case answers 0 with -1/-1.

const homeVipRetLocked int32 = 0x125

// homeVipLevelChange applies the request to the house cache.
func (s *Server) homeVipLevelChange(req uproto.CtrlVipLevelChangeReq) uproto.CtrlVipLevelChangeRes {
	res := uproto.CtrlVipLevelChangeRes{WorldId: -1, HouseId: -1}
	m := s.ext.house
	if m == nil {
		return res
	}
	m.mu.Lock()
	k, own := m.ownerIndex(req.Roleid)
	if !own {
		m.mu.Unlock()
		return res
	}
	hi := m.houses[k]
	if hi.VipLevel >= req.VipLevel {
		m.mu.Unlock()
		return res
	}
	if m.hx().locked[k] {
		m.mu.Unlock()
		res.Retcode = homeVipRetLocked
		return res
	}
	hi.VipLevel = req.VipLevel
	m.houses[k] = hi
	m.mu.Unlock()
	m.syncSingle(k)
	res.WorldId, res.HouseId = k.world, k.id
	return res
}

// handleDBRPCExt answers the RPCs gamedb calls on ctrl (server.go onDBRPC).
func (s *Server) handleDBRPCExt(p *PeerConn, typeID, xid uint32, body []byte) bool {
	if typeID != uproto.TypeCtrlVipLevelChange {
		return false
	}
	var req uproto.CtrlVipLevelChangeReq
	if err := decodeProto(body, &req); err != nil {
		log.Printf("ctrl[home] CtrlVipLevelChange decode: %v", err)
		return true
	}
	res := s.homeVipLevelChange(req)
	log.Printf("ctrl[home] CtrlVipLevelChange role=%d vip=%d -> ret=%d world=%d house=%d",
		req.Roleid, req.VipLevel, res.Retcode, res.WorldId, res.HouseId)
	if p != nil {
		if err := p.SendRPCResponse(typeID, xid, &res); err != nil {
			log.Printf("ctrl[home] CtrlVipLevelChange reply: %v", err)
		}
	}
	return true
}
