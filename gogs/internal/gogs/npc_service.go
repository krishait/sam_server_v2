package gogs

// npc_service.go: talking to service NPCs (quests stage 2, 2026-12-17).
//
// gs (PlayerImpl, ServiceNPC, NG_ELEMNET_SERVICE):
//   - C2S service_hello (5) {i64 npc} -> PlayerImpl::SayHelloToNPC -> MSG 0x192
//     to the NPC; a service NPC (service on, not an enemy faction) answers MSG
//     0x193 and the player keeps the provider (npc id, its position, league)
//     and gets npc_greeting (single data 1016) {i64 npc}.
//   - C2S service_serve (7) {i32 type, u32 len, content} ->
//     PlayerImpl::SendServiceRequest: CanUseService (a provider, within 10 m
//     of where it was greeted, same world) -> the executor of the type.
//     Type 7 task_out (13 bytes: u8 flag, u32 task, i32 param, ...) ->
//     OnTaskCheckAndDeliver(task, npc); type 6 task_in (8 bytes: u32 task,
//     ...) -> OnTaskCheckAward(task, npc). A refused request gives
//     error_message 0x182.
//   - The NPC's own task list (task_out/task_in provider data) is not checked
//     here: in this data_base only 5 NPC_CONFIG records have task services and
//     libtask checks the quest's own conditions. Most quests are taken and
//     handed in through task_notify (task.go: ManualTrig, AutoDelv,
//     CheckAwardDirect).
//   - NPC trade services 2 (purchase) and 3 (buy_back) are in npc_trade.go;
//     legacy vendor service 1 has no data in data_base.bytes and is refused.
//     Other service types (teleports, ...) are not on this line yet:
//     counted and ignored. service_get_content (6) likewise.

import (
	"encoding/binary"
	"log"
)

const (
	s2cNPCGreeting    = 1016  // single data header npc_greeting
	serviceTaskIn     = 6     // task_in_executor
	serviceTaskOut    = 7     // task_out_executor
	serviceRange2     = 100.0 // PlayerImpl::CanUseService: 10 m from the greeting place
	errServiceRefused = 0x182
)

type npcProvider struct {
	id      int64
	tid     uint32
	world   int32
	x, y, z float32
}

func (s *Server) errorMessage(p *Player, code int32) {
	s.invSend(p, newPkt(s2cErrorMessage).i32(code).u8(0))
}

// handleServiceCmd: service_hello, service_get_content, service_serve.
func (s *Server) handleServiceCmd(p *Player, name string, data []byte) bool {
	switch name {
	case "service_hello":
		if len(data) != 10 {
			s.invError(p)
			return true
		}
		s.serviceHello(p, int64(binary.LittleEndian.Uint64(data[2:])))
	case "service_get_content":
		s.count("service.content_skipped")
	case "service_serve":
		if len(data) < 10 {
			s.invError(p)
			return true
		}
		typ := int32(binary.LittleEndian.Uint32(data[2:]))
		n := binary.LittleEndian.Uint32(data[6:])
		if uint32(len(data)-10) != n {
			s.invError(p)
			return true
		}
		s.serviceServe(p, typ, data[10:])
	default:
		return false
	}
	return true
}

func (s *Server) serviceHello(p *Player, id int64) {
	if s.npcs == nil {
		return
	}
	v := s.world.snap(p)
	n := s.npcs
	n.mu.Lock()
	_, o := n.find(id)
	ok := o != nil && o.Service && !o.cb.dead && o.World == v.WorldTid
	var pr npcProvider
	if ok {
		pr = npcProvider{id: o.ID, tid: o.TID, world: o.World, x: o.X, y: o.Y, z: o.Z}
		dx, dz := o.X-v.X, o.Z-v.Z
		ok = dx*dx+dz*dz <= serviceRange2*4 // the client greets from a little further than it serves
	}
	n.mu.Unlock()
	if !ok {
		s.count("service.hello_refused")
		return
	}
	st := s.taskSt()
	st.mu.Lock()
	if st.providers == nil {
		st.providers = map[int64]npcProvider{}
	}
	st.providers[p.RoleID] = pr
	st.mu.Unlock()
	s.invSend(p, newPkt(s2cNPCGreeting).i64(id))
	s.count("service.hello")
}

// provider is CanUseService: the greeted NPC, within 10 m, same world.
func (s *Server) provider(p *Player) (npcProvider, bool) {
	st := s.taskSt()
	st.mu.Lock()
	pr, ok := st.providers[p.RoleID]
	st.mu.Unlock()
	if !ok {
		return pr, false
	}
	v := s.world.snap(p)
	dx, dy, dz := pr.x-v.X, pr.y-v.Y, pr.z-v.Z
	return pr, v.WorldTid == pr.world && dx*dx+dy*dy+dz*dz <= serviceRange2
}

func (s *Server) serviceServe(p *Player, typ int32, content []byte) {
	pr, ok := s.provider(p)
	if !ok {
		s.count("service.no_provider")
		return
	}
	switch typ {
	case serviceVendor:
		s.errorMessage(p, errServiceRefused)
		s.count("service.vendor_refused")
	case servicePurchase:
		s.servicePurchase(p, content)
	case serviceBuyBack:
		s.serviceBuyBack(p, content)
	case serviceTaskOut:
		if len(content) != 13 || content[0] != 0 { // flag 1: storage quests, not here
			s.errorMessage(p, errServiceRefused)
			return
		}
		task := binary.LittleEndian.Uint32(content[1:])
		s.taskEventNPC(p, tevCheckDeliver, (&skillW{}).u32(task).i64(pr.id).b, pr.id, pr.tid, pr.world, pr.x, pr.y, pr.z)
		s.count("service.task_out")
	case serviceTaskIn:
		if len(content) != 8 {
			s.errorMessage(p, errServiceRefused)
			return
		}
		task := binary.LittleEndian.Uint32(content)
		s.taskEventNPC(p, tevCheckAward, (&skillW{}).u32(task).i64(pr.id).b, pr.id, pr.tid, pr.world, pr.x, pr.y, pr.z)
		s.count("service.task_in")
	default:
		log.Printf("gogs: role %d service %d at NPC %d not on this line", p.RoleID, typ, pr.tid)
		s.count("service.skipped")
	}
}
