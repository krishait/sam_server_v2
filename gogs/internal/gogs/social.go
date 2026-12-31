package gogs

import (
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// social.go: a new name (C2S rename_role 57), flowers (send_flowers 126), the
// jump of the map (quick_goto 101) and a look at another player
// (query_other_equip_detail 49).
//
// Name and flowers are paid in the database (net_v2 handler role.go
// payRename, social.go payFlowers): the line only checks the price, holds the
// item and passes the request on, as mail.go does. The gate tells the player
// how it ended.

const (
	errQuickGotoCash  = 0xdc
	errQuickGotoFight = 0xdb
	errQuickGotoPlace = 0xdd
	errQuickGotoSoon  = 0x112 // just revived
	errPlayerNotHere  = 8
	cashQuickGoto     = 0x1e
	dropTypeQuickGoto = 0x17
	s2cPlayerRename   = 128
	s2cReceiveFlowers = 260
	maxNameBytes      = 40 // as ctrl
	taskRenameEvent   = "_Z18OnTaskPlayerRenameP13TaskInterface"
	taskFlowersEvent  = "_Z17OnTaskSendFlowersP13TaskInterfacej"
	homeWorldFirst    = 0x37
	homeWorldLast     = 0x3c
	growLook             = 11 // runCall of growthhost.cpp
	lookEvery            = 500 * time.Millisecond
	commonRemoteMessage  = 2    // g2c_remote_message / c2g_remote_message
	queryRemoteOffline   = 0x25 // 37: target offline, DB data in QueryRemotePlayerRes
	errObserveNotFound   = 0x6d // 109: QueryCallback::OnGetResult on 0x26
	s2cPlayerEquipDetail = 87   // 0x57
	s2cPlayerProperty    = 251  // 0xfb
	s2cDetailFightValue  = 380  // 0x17c
	offlinePropBodyLen   = 325  // 1 byte diffTip + 324 bytes extend_prop
	offlineFightInts     = 74   // 74 x int32 = 296 bytes
	remoteLookEquipMsg   = 0x20 // first of {0x20, 0x86, 0x8f, 0xca}
	quickGotoRevived     = 30 * time.Second
	purgatoryLine     = 2
	homeLine          = 1
)

// socialConf is SPECIAL_ID_CONFIG.
type socialConf struct {
	once                       sync.Once
	renameCash, renameItem     int32
	flowerItem, flowerCash     int32
	flowers                    map[int32]float64 // how many at once -> the discount
	flowerMoney                int64             // for each, to the sender
	quickGotoCash, quickGotoIt int32
}

func (s *Server) socialConfig() *socialConf {
	c := &s.social
	c.once.Do(func() {
		c.flowers = map[int32]float64{}
		el := s.elements()
		if el == nil {
			return
		}
		_ = el.Each(el.Schema.DataType("SPECIAL_ID_CONFIG"), func(r *gamedata.Record) bool {
			c.renameCash, c.renameItem = int32(recInt(r, "rename_role_cash")), int32(recInt(r, "rename_role_item_tid"))
			c.flowerItem, c.flowerCash = int32(recInt(r, "flower_item_id")), int32(recInt(r, "flower_item_cash"))
			c.flowerMoney = recInt(r, "send_flower_recv_money")
			c.quickGotoCash, c.quickGotoIt = int32(recInt(r, "quick_goto_cash")), int32(recInt(r, "quick_goto_item_id"))
			for i := range 4 {
				n := int32(recInt(r, fmt.Sprintf("send_flowers[%d]", i)))
				d, _ := r.Float(fmt.Sprintf("send_flowers_discount[%d]", i))
				if d <= 0 {
					d = 1
				}
				if n > 0 {
					c.flowers[n] = d
				}
			}
			return false
		})
	})
	return c
}

func (s *Server) handleSocialCmd(p *Player, name string, data []byte) bool {
	switch name {
	case "rename_role":
		if len(data) < 7 || int(le32(data, 3)) != len(data)-7 || !s.renameRole(p, int8(data[2]), data[7:]) {
			s.count("social.rename_refused")
			s.invError(p)
		}
	case "send_flowers":
		if len(data) < 14 || !s.sendFlowers(p, int64(le32(data, 2))|int64(le32(data, 6))<<32, int32(le32(data, 10))) {
			s.count("social.flowers_refused")
			s.invError(p)
		}
	case "quick_goto":
		if len(data) >= 26 {
			f := func(at int) float32 { return math.Float32frombits(le32(data, at)) }
			s.quickGoto(p, int32(le32(data, 6)), int32(le32(data, 10)), f(14), f(18), f(22))
		}
	case "query_other_equip_detail":
		if len(data) >= 10 {
			s.lookAt(p, int64(le32(data, 2))|int64(le32(data, 6))<<32)
		}
	default:
		return false
	}
	return true
}

// findItem is PlayerImpl::GetLocation and GetItemCount of the backpacks: the
// backpack, its slot with the most of tid, how many there and in all.
func (b *playerBag) findItem(tid int32) (loc uint8, idx int, there, all int64) {
	idx = -1
	if tid <= 0 {
		return
	}
	for l := uint8(invNormal); l <= invServant; l++ {
		for i, it := range b.inv[l].slots {
			if it == nil || it.tid != tid {
				continue
			}
			if all += it.count; it.count > there {
				loc, idx, there = l, i, it.count
			}
		}
	}
	return
}

// ---- a new name ----

// renameRole: the first new name is free, then the item, else crystals.
func (s *Server) renameRole(p *Player, random int8, name []byte) bool {
	if p.info == nil || len(name) < 2 || len(name) > maxNameBytes || len(name)%2 != 0 {
		return false
	}
	c := s.socialConfig()
	hold := &syncHold{}
	m := &uproto.RenameRole{Roleid: p.RoleID, NewName: append([]byte(nil), name...), RandomName: random, ItemTid: c.renameItem}
	b := s.bagOf(p)
	b.mu.Lock()
	loc, idx, _, all := b.findItem(c.renameItem)
	cash := b.cash
	b.mu.Unlock()
	m.ItemLocation = int32(loc)
	s.world.mu.Lock()
	free := p.info.RenameTime == 0
	s.world.mu.Unlock()
	switch {
	case free:
	case all > 0:
		hold.loc, hold.idx, hold.tid, hold.n = loc, idx, c.renameItem, 1
	case c.renameCash > 0 && cash >= c.renameCash:
		m.Cash, hold.cash = c.renameCash, true
	default:
		return false
	}
	return s.syncStart(p, "a new name", hold, func(v uproto.VitalRoleData) error {
		m.Vdata = v
		return s.ctrl.send(uproto.TypeRenameRole, m)
	})
}

// renamed is PlayerImpl::PlayerRenameRole.
func (s *Server) renamed(m *uproto.SyncRenameRoleInfo) {
	p := s.world.Get(m.Roleid)
	if p == nil || p.info == nil {
		return
	}
	s.world.mu.Lock()
	p.info.RenameTime = m.RenameTime
	p.Name = append([]byte(nil), m.NewName...)
	p.info.Rolename = p.Name
	s.world.mu.Unlock()
	pkt := newPkt(s2cPlayerRename).i64(p.RoleID).u32(uint32(len(m.NewName))).raw(m.NewName).b
	for _, o := range s.world.watchers(p) {
		s.sendRaw(o, pkt)
	}
	s.growTasks(p, []growTask{{name: taskRenameEvent}})
	s.growSpent(p, m.CostCash)
	log.Printf("gogs: role %d has a new name (%d)", p.RoleID, m.RenameTime)
	s.count("social.renamed")
}

// ---- flowers ----

// sendFlowers is PlayerImpl::SendFlowers: flowers of the backpack first, the
// others for crystals.
func (s *Server) sendFlowers(p *Player, target int64, num int32) bool {
	c := s.socialConfig()
	discount, ok := c.flowers[num]
	if !ok || target == p.RoleID || target <= 0 {
		return false
	}
	b := s.bagOf(p)
	b.mu.Lock()
	loc, idx, there, all := b.findItem(c.flowerItem)
	cash, money := b.cash, b.money
	b.mu.Unlock()
	m := &uproto.SendFlowers{Roleid: p.RoleID, Target: target, SendFlowers: num, ItemId: c.flowerItem, ItemLocation: int32(loc),
		CostItems: int32(min(all, int64(num))), RecvMoney: int32(c.flowerMoney) * num}
	hold := &syncHold{}
	if m.CostItems > 0 { // the other piles go with the answer
		hold.loc, hold.idx, hold.tid, hold.n = loc, idx, c.flowerItem, min(there, int64(m.CostItems))
	}
	if less := num - m.CostItems; less > 0 {
		m.CostCash = int32(math.Ceil(float64(less*c.flowerCash) * discount))
		if hold.cash = true; m.CostCash <= 0 || cash < m.CostCash {
			return false
		}
	}
	if money+int64(m.RecvMoney) > moneyCapacity {
		return false
	}
	return s.syncStart(p, "flowers", hold, func(v uproto.VitalRoleData) error {
		m.Vdata = v
		return s.ctrl.send(uproto.TypeSendFlowers, m)
	})
}

// onSocialCtrl takes the answers of ctrl.
func (s *Server) onSocialCtrl(typ uint32, payload []byte) bool {
	r := gnet.NewReader(payload)
	switch typ {
	case uproto.TypeSyncRenameRoleInfo:
		var m uproto.SyncRenameRoleInfo
		if m.Decode(r) == nil {
			s.renamed(&m)
		}
	case uproto.TypeSendFlowersRe:
		var m uproto.SendFlowersRe
		if p := (*Player)(nil); m.Decode(r) == nil && m.Retcode == 0 {
			if p = s.world.Get(m.Roleid); p != nil {
				s.growTasks(p, []growTask{{name: taskFlowersEvent, a: uint32(m.SendFlowers)}})
				s.count("social.flowers")
			}
		}
	case uproto.TypeReceiveFlowers:
		var m uproto.ReceiveFlowers
		if m.Decode(r) == nil {
			if p := s.world.Get(m.Roleid); p != nil {
				s.invSend(p, newPkt(s2cReceiveFlowers).i64(m.SendRoleid).u32(uint32(len(m.SendName))).raw(m.SendName).i32(m.RecvFlowers).i32(m.Flowers))
			}
		}
	case uproto.TypeSyncSendFlowerInfo:
		var m uproto.SyncSendFlowerInfo
		if m.Decode(r) == nil {
			if p := s.world.Get(m.Roleid); p != nil {
				s.growSpent(p, m.CostCash)
			}
		}
	default:
		return false
	}
	return true
}

// ---- the jump of the map ----

// quickGoto is PlayerImpl::PlayerPayQuickGoto: the item after the jump, else
// crystals (bound ones first) before it. Another line than this one: ctrl
// moves the player (PlayerChangeWorld, reason 4). The client sends world -1
// for a place on the map the player is on (UEQuickGoto.QuickGoto).
func (s *Server) quickGoto(p *Player, world, line int32, x, y, z float32) {
	refuse := func(code int32) {
		s.count("social.goto_refused")
		s.errMsg(p, code)
	}
	at := s.world.snap(p)
	if world == -1 {
		world = at.WorldTid
	}
	fin := func(v float32) bool { return !math.IsNaN(float64(v)) && math.Abs(float64(v)) < 1e5 }
	if s.inMaze(at.WorldTid) || s.instOfKey(at.WorldTid) != nil || s.isDead(p) || s.flightOf(p.RoleID) != nil || s.cruising(p.RoleID) || s.trans == nil || s.trans.types[world] != 1 || !fin(x) || !fin(y) || !fin(z) {
		refuse(errQuickGotoPlace)
		return
	}
	if world == at.WorldTid && s.npcs != nil { // World::PosInWorld
		if _, ok := s.npcs.groundY(world, at.X, at.Z); ok {
			if _, ok = s.npcs.groundY(world, x, z); !ok {
				refuse(errQuickGotoPlace)
				return
			}
		}
	}
	if s.revivedNow(p) {
		refuse(errQuickGotoSoon)
		return
	}
	if !s.homeOpen(world) { // home.go
		refuse(errHomeWorld)
		return
	}
	if s.fighting(p) {
		refuse(errQuickGotoFight)
		return
	}
	switch {
	case world == 9 || world == 0x34 || world == 0x35: // IsPurgatoryIsland
		line = purgatoryLine
	case homeMap(world):
		line = homeLine
	}
	if line > 0 && line != s.cfg.LineID {
		if s.quickGotoPay(p) {
			_ = s.ctrl.send(uproto.TypePlayerChangeWorld, &uproto.PlayerChangeWorld{Roleid: p.RoleID, DstLineID: line, WorldTid: world,
				WorldPos: uproto.UCoordinate{X: x, Y: y, Z: z}})
		}
		return
	}
	s.validPos(world, x, y, z, func(y float32) { // exclusive.go
		now := s.world.snap(p)
		if s.world.Get(p.RoleID) != p || now.WorldTid != at.WorldTid || s.isDead(p) {
			refuse(errQuickGotoPlace)
			return
		}
		if s.quickGotoPay(p) {
			log.Printf("gogs: role %d jumps world %d -> %d (%.1f, %.1f, %.1f)", p.RoleID, now.WorldTid, world, x, y, z)
			s.jumpTo(p, world, x, y, z, now.Dir)
		}
	})
}

// revivedNow: PlayerImpl::Resurrect starts a counter of 30 heartbeats.
func (s *Server) revivedNow(p *Player) bool {
	if s.combat == nil {
		return false
	}
	a, ok := s.combat.actor(p.RoleID)
	return ok && time.Since(a.revivedAt) < quickGotoRevived
}

// quickGotoPay takes the item or the crystals of a jump.
func (s *Server) quickGotoPay(p *Player) bool {
	c := s.socialConfig()
	b := s.bagOf(p)
	b.mu.Lock()
	_, _, _, have := b.findItem(c.quickGotoIt)
	b.mu.Unlock()
	if have > 0 {
		s.takeItem(p, c.quickGotoIt, 1, dropTypeQuickGoto, 0)
	} else if c.quickGotoCash <= 0 || !s.useBothCash(p, c.quickGotoCash, cashReason{typ: cashQuickGoto}) {
		s.count("social.goto_refused")
		s.errMsg(p, errQuickGotoCash)
		return false
	}
	s.count("social.goto")
	return true
}

// ---- a look at another player ----

// lookAt: the asker gets his own fight values and the equipment, properties
// and fight values of the other one (locally from growthhost, or via ctrl
// QueryRemotePlayer for another line / offline player).
func (s *Server) lookAt(p *Player, target int64) {
	s.world.mu.Lock()
	early := time.Since(p.looked) < lookEvery
	if !early {
		p.looked = time.Now()
	}
	s.world.mu.Unlock()
	if early {
		return
	}
	if o := s.world.Get(target); o != nil && o.info != nil {
		if s.growth == nil {
			return
		}
		go func() {
			s.lookSend(p, p, 0)
			s.lookSend(p, o, 1)
			s.count("social.look")
		}()
		return
	}
	if s.ctrl == nil {
		s.errMsg(p, errPlayerNotHere)
		return
	}
	gateID := p.GateID
	usid := p.UclientSid
	roleID := p.RoleID
	faction := int32(s.npcs.factionOf(roleID))
	go func() {
		if s.growth != nil {
			s.lookSend(p, p, 0)
		}
		raw, err := s.ctrl.call(uproto.TypeQueryRemotePlayer, &uproto.QueryRemotePlayerReq{Roleid: target, Observer: roleID}, s.cfg.RPCTimeout)
		var res uproto.QueryRemotePlayerRes
		if err != nil || res.Decode(gnet.NewReader(raw)) != nil {
			s.errMsg(p, errObserveNotFound)
			return
		}
		switch res.Retcode {
		case 0:
			var addr [8]byte
			binary.LittleEndian.PutUint32(addr[0:4], uint32(gateID))
			binary.LittleEndian.PutUint32(addr[4:8], usid)
			for _, msgID := range [4]int32{0x20, 0x86, 0x8f, 0xca} {
				_ = s.ctrl.send(uproto.TypeCommonCommand, &uproto.CommonCommand{
					Cmd:   commonRemoteMessage,
					P1_64: target,
					P2_64: roleID,
					P1:    msgID,
					P2:    faction,
					Data:  addr[:],
				})
			}
			s.count("social.look_remote")
		case queryRemoteOffline:
			s.sendOfflineObservation(p, target, &res)
			s.count("social.look_offline")
		default:
			s.errMsg(p, errObserveNotFound)
		}
	}()
}

// sendOfflineObservation sends the 4 inspection packets built from ctrl's
// offline QueryRemotePlayerRes (DB GetRoleBase data).
func (s *Server) sendOfflineObservation(p *Player, target int64, res *uproto.QueryRemotePlayerRes) {
	prop := make([]byte, 1, max(offlinePropBodyLen, 1+len(res.OfflineProperty)))
	prop = append(prop, res.OfflineProperty...)
	if len(prop) < offlinePropBodyLen {
		prop = append(prop, make([]byte, offlinePropBodyLen-len(prop))...)
	}
	s.sendRaw(p, newPkt(s2cPlayerProperty).raw(prop).b)

	infoState := map[string]any{"state": uint64(0)}
	if res.LeagueId != 0 {
		infoState["state"] = stateLeague
		infoState["idLeague"] = res.LeagueId
	}
	info := map[string]any{
		"cid":        target,
		"profession": res.Prof,
		"level":      res.Level,
		"power":      int32(res.FightValue),
		"skinId":     res.SkinId,
		"infoState":  infoState,
	}
	if data, err := s.spec.Encode(gsproto.S2C, "player_base_info", map[string]any{"info": info}); err == nil {
		s.sendRaw(p, data)
	}

	var items []uproto.RoleItem
	for _, it := range res.Equipment {
		if it.Pos >= 0 && it.Pos < 10 {
			items = append(items, it)
		}
	}
	bw := &skillW{}
	bw.u32(uint32(len(items)))
	for _, it := range items {
		bw.i32(it.Pos).u32(uint32(it.Id)).i32(it.ExpireDate).i32(it.Proctype).
			u32(uint32(it.TotalCount)).u16(0).u16(uint16(len(it.Data))).raw(it.Data)
	}
	s.sendRaw(p, newPkt(s2cPlayerEquipDetail).i64(target).u32(uint32(len(bw.b))).raw(bw.b).b)

	fv := res.OfflineFightvalue
	if len(fv) == 0 {
		fv = make([]byte, offlineFightInts*4)
	}
	s.sendRaw(p, newPkt(s2cDetailFightValue).i64(target).raw(fv).b)
}

// onRemoteMessage handles CommonCommand cmd=2 (c2g_remote_message) routed from
// another line via ctrl. growLook(all=1) produces all 4 lookPackets at once,
// so only the first message (0x20) triggers it.
func (s *Server) onRemoteMessage(m *uproto.CommonCommand) {
	if m.P1 != remoteLookEquipMsg || len(m.Data) < 8 {
		return
	}
	o := s.world.Get(m.P1_64)
	if o == nil || o.info == nil || s.growth == nil {
		return
	}
	gateID := int32(le32(m.Data, 0))
	usid := le32(m.Data, 4)
	observer := m.P2_64
	go func() {
		a := s.growRun(o, "remote look", 0, growStep{kind: 1, data: (&skillW{}).u8(growLook).i32(1).b})
		if a == nil {
			return
		}
		for _, x := range a.packets {
			if len(x.data) > 2 && lookPackets[s.spec.Decode(gsproto.S2C, x.data).Name] {
				s.sendRawToGate(gateID, observer, usid, x.data)
			}
		}
		s.count("social.looked_remote")
	}()
}

func (s *Server) sendRawToGate(gateID int32, roleID int64, uclientSid uint32, data []byte) {
	g := s.gateFor(gateID)
	if g == nil {
		return
	}
	_ = g.send(uproto.TypeS2CLineData, &uproto.C2SLineData{Roleid: roleID, UclientSid: uclientSid, Data: data})
}

func (s *Server) lookSend(to, of *Player, all int32) {
	a := s.growRun(of, "a look", 0, growStep{kind: 1, data: (&skillW{}).u8(growLook).i32(all).b})
	if a == nil {
		return
	}
	for _, x := range a.packets {
		if len(x.data) > 2 && lookPackets[s.spec.Decode(gsproto.S2C, x.data).Name] {
			s.sendRaw(to, x.data)
		}
	}
}

var lookPackets = map[string]bool{"player_equip_detail": true, "player_property": true, "player_base_info": true, "send_detail_fightvalue": true}

// jumpTo puts a player at another place of the general worlds of this line.
func (s *Server) jumpTo(p *Player, world int32, x, y, z float32, dir uint8) {
	old := s.world.snap(p)
	d := s.world.move(p, world, x, y, z, dir)
	s.sendCmd(p, "object_notify_pos", map[string]any{"x": x, "y": y, "z": z, "dir": dir, "inst_id": s.mapTid(world), "reason": notifyTeleport})
	if old.WorldTid != world {
		s.applyDiff(p, d, nil)
		s.npcs.forget(p.RoleID) // the client dropped every object with the old scene
	} else { // the ones who still see him: PlayerDispatcher::stop_move
		s.applyDiff(p, d, map[string]any{"id": p.RoleID, "x": x, "y": y, "z": z, "flags": moveFlagStop, "use_time": 0, "speed": 0, "face_dir": dir})
	}
	if s.combat != nil {
		s.combat.sendPos(p.RoleID, world, x, y, z, dir)
	}
	s.refreshNPCs(p)
}

// fighting is ActiveImpl::IsCombatState.
func (s *Server) fighting(p *Player) bool {
	if s.combat == nil {
		return false
	}
	a, ok := s.combat.actor(p.RoleID)
	return ok && !a.dead && time.Since(a.combatAt) < combatWindow
}
