package gogs

import (
	"fmt"
	"log"
	"maps"
	"math/rand"
	"slices"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// home_world.go: the inside of a home (gs HomeWorldImpl, HomePlayerImpl).
//
// A home is a copy of one of four maps, made when the first visitor or the
// owner comes. ctrl asks the line for it with the rpc InstanceCreate (From 3,
// instance 9608, the owner as creator); the line reads the home from the DB
// (DBHomeInstanceInfoGet) and picks the map by its style. Everybody comes with
// login type 25 and the instance id and goes back with InstanceLeave, or with a
// jump to another map (transport, quests). Dungeons, queues, crystal jumps and
// other homes are refused from inside, as from a dungeon.
//
// Coming in shows 299 (furniture, maids) and who sits where (313).
//
//	begin_decoration    the owner, alone inside (305 {1} else); ctrl then lets
//	                    nobody in, until end_decoration or the owner leaves
//	kickout_vistor      the visitors out, then the same
//	interaction         one of three seats of a piece of furniture; some give
//	                    the owner vitality once a day (growthhost call 24)
//	indoor_update       another style: the owner alone; the open copy stays as
//	                    it is, the next one has the new map
//
// When the last one has left the home waits for 60 s (CommonCommand 8), then
// ctrl is asked (9) and answers with 6: closed (1) or kept, as somebody is on
// the way (0). A close with people inside (the upkeep is not paid)
// takes them out first.
//
// Gifts: what visitors gather lies in the home as mines (CommonCommand 21, at
// the entry DBHomeInstanceInfoGet), each player may take a number of them a
// day. The visitor gets one of three kinds of gift bag on top of the drop of
// the mine, the owner his part of it when he collects (CommonCommand 22), and a
// new one appears in the visitor's own home.
//
// Different from gs: a home that stays open without anybody (ctrl kept it for a
// visitor who never came) starts closing again after a minute, and the copy with
// the old style closes as soon as the last one has left it.

const (
	homeTempl     = 9608 // what ctrl asks for
	homeCreator   = 3    // InstanceCreateReq.From
	loginHome     = 25
	homeWorldType = 7

	homeOpenNow = 0
	homeWaiting = 1 // nobody inside
	homeAsked   = 2 // ctrl decides
	homeForced  = 3 // everybody has to go, then ctrl decides
	homeShut    = 4 // everybody has to go, then it is gone

	homeWaitSecs  = 60
	homeAskSecs   = 10
	homeForceSecs = 5
	homeKickSecs  = 10

	homeSpecialFirst = 3 // furniture kinds of which one is in use (walls, floor)
	homeSpecialLast  = 9
)

// homeTempls are the instances of the four styles (INDOOR_CONFIG home_type).
var homeTempls = [4]int32{homeTempl, 9747, 9748, 9749}

type homeMaid struct{ tid, statu int32 }

type homeSeat struct{ furn, idx int32 }

// homeWorld is what the instance of a home adds. Guarded by instState.mu.
type homeWorld struct {
	owner   int64
	name    []byte
	gender  int32
	livable float32
	sign    int32 // HOME_CONFIG of the house
	style   int32 // INDOOR_CONFIG

	status  int
	timeout int
	idle    int // seconds open with nobody inside

	furn       map[int32]uproto.FurnitureInfo
	maids      map[int32]homeMaid
	seats      map[homeSeat]int64 // who sits there
	decorating bool
	kicked     int  // seconds the visitors have to leave before it starts
	old        bool // he has bought another style
}

// homeOf is the home a player is in.
func (s *Server) homeOf(role int64) (*instWorld, *homeWorld) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.in[role]; inst != nil && inst.home != nil {
		return inst, inst.home
	}
	return nil, nil
}

// homeOfOwner is the open home of a player. Caller holds st.mu.
func (st *instState) homeOfOwner(owner int64) *instWorld {
	for _, inst := range st.byID {
		if inst.home != nil && inst.home.owner == owner && inst.status != instStatusClosed {
			return inst
		}
	}
	return nil
}

func (s *Server) homeByOwner(owner int64) *instWorld {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.homeOfOwner(owner)
}

// homeHosts is what this line registers in ctrl.
func (s *Server) homeHosts() []uproto.InstanceOpenInfo {
	c := s.homeConf()
	if c == nil || c.hosts <= 0 || s.centralLine() {
		return nil
	}
	var out []uproto.InstanceOpenInfo
	for _, tid := range homeTempls {
		if t := s.instTemplOf(tid); t != nil && t.mapTid > 0 {
			out = append(out, uproto.InstanceOpenInfo{TID: t.id, WorldTID: t.mapTid, InstanceType: t.typ, Mode: t.mode})
		}
	}
	return out
}

// homeCreate is HomeWorldManager::CreateHomeInstance.
func (s *Server) homeCreate(m *uproto.InstanceCreateReq) (uint32, error) {
	st := s.instSt()
	c := s.homeConf()
	if c == nil || s.npcs == nil || s.db == nil {
		return 0, fmt.Errorf("homes are not possible here")
	}
	open := int32(0)
	st.mu.Lock()
	old := st.homeOfOwner(m.CreatorID)
	if old != nil && old.home.status != homeShut { // ctrl does not know it any more
		old.home.status, old.home.idle = homeOpenNow, 0
		st.mu.Unlock()
		return old.id, nil
	}
	for _, inst := range st.byID {
		if inst.home != nil {
			open++
		}
	}
	st.mu.Unlock()
	if old != nil {
		return 0, fmt.Errorf("the home is closing")
	}
	if open >= c.hosts {
		return 0, fmt.Errorf("%d homes are open", open)
	}
	b, err := s.db.call(uproto.TypeDBHomeInstanceInfoGet, &uproto.DBHomeInstanceInfoGetReq{Roleid: m.CreatorID}, s.cfg.RPCTimeout)
	if err != nil {
		return 0, err
	}
	var r uproto.DBHomeInstanceInfoGetRes
	if err := r.Decode(gnet.NewReader(b)); err != nil {
		return 0, err
	}
	i := &r.Info
	if r.Retcode != 0 || i.HomeType < 0 || int(i.HomeType) >= len(homeTempls) {
		return 0, fmt.Errorf("DBHomeInstanceInfoGet: %d, style %d", r.Retcode, i.HomeType)
	}
	t := s.instTemplOf(homeTempls[i.HomeType])
	if t == nil || t.mapTid == 0 {
		return 0, fmt.Errorf("no instance %d", homeTempls[i.HomeType])
	}
	sign, ok := c.signs[i.HouseId]
	if !ok {
		sign = c.signs[-1]
	}
	h := &homeWorld{owner: m.CreatorID, name: r.OwnerName, gender: r.Gender, livable: r.LivableValue, sign: sign[0], style: i.HomeConfigTid,
		furn: map[int32]uproto.FurnitureInfo{}, maids: map[int32]homeMaid{}, seats: map[homeSeat]int64{}}
	for _, x := range i.FurnitureInfoMap {
		h.furn[x.Val.Index] = x.Val
	}
	for _, x := range i.MaidInfoMap {
		h.maids[x.Val.Index] = homeMaid{x.Val.Tid, x.Val.Statu}
	}
	h.fixSpecial(c)
	inst := s.instMake(t, 0, 1, 0, 0, nil, func(inst *instWorld) { inst.home, inst.closeTold = h, true })
	if inst == nil {
		return 0, fmt.Errorf("no room for another copy")
	}
	s.homeAddMines(inst, r.MineCount)
	s.count("home.created")
	log.Printf("gogs: home of role %d: instance %d (map %d, key %d), %d pieces of furniture, %d gifts, for role %d", h.owner, inst.id, t.mapTid, inst.key, len(h.furn), r.MineCount, m.RealCreatorID)
	return inst.id, nil
}

// fixSpecial is HomeWorldImpl::FixSpecialFurniture: a wall, floor ... has to be
// in use, the first one that fits else.
func (h *homeWorld) fixSpecial(c *homeConf) {
	style := c.styles[h.style].kind
	for kind := int32(homeSpecialFirst); kind <= homeSpecialLast; kind++ {
		found := int32(-1)
		for idx, f := range h.furn {
			if t := c.furn[f.Tid]; t == nil || t.kind != kind {
				continue
			} else if f.Statu == 1 {
				found = -1
				break
			} else if t.mask>>uint(style)&1 != 0 && (found < 0 || idx < found) {
				found = idx
			}
		}
		if found >= 0 {
			f := h.furn[found]
			f.Statu = 1
			h.furn[found] = f
		}
	}
}

// ---- in and out ----

// homeLogin is the rest of instLogin for a home.
func (s *Server) homeLogin(p *Player, inst *instWorld) {
	st := s.instSt()
	st.mu.Lock()
	h := inst.home
	h.idle = 0
	if h.status == homeWaiting {
		h.status = homeOpenNow
	}
	st.mu.Unlock()
	s.count("home.entered")
}

// homeEnter is HomePlayerImpl::PlayerEnterWorld, for the client.
func (s *Server) homeEnter(p *Player, inst *instWorld) {
	s.homeInside(p, inst)
	st := s.instSt()
	st.mu.Lock()
	var out []*pktW
	for at, role := range inst.home.seats {
		out = append(out, newPkt(s2cHomeSit).i32(at.furn).i32(at.idx).i64(role).u8(1))
	}
	st.mu.Unlock()
	for _, w := range out {
		s.invSend(p, w)
	}
}

// homeInside is SyncFurnitureInfo to the client.
func (s *Server) homeInside(p *Player, inst *instWorld) {
	st := s.instSt()
	st.mu.Lock()
	h := inst.home
	w := newPkt(s2cHomeInside).i32(h.sign).i32(h.style).i64(h.owner).i32(int32(len(h.name))).raw(h.name).i32(h.gender).i32(int32(len(h.furn)))
	for _, idx := range slices.Sorted(maps.Keys(h.furn)) {
		furnitureOut(w, h.furn[idx]).i32(-1)
	}
	w.i32(int32(len(h.maids)))
	active := [2]int32{-1, -1}
	for _, idx := range slices.Sorted(maps.Keys(h.maids)) {
		m := h.maids[idx]
		w.i32(idx).i32(m.tid)
		if m.statu == 1 {
			active = [2]int32{idx, m.tid}
		}
	}
	w.i32(active[0]).i32(active[1])
	st.mu.Unlock()
	s.invSend(p, w)
}

func (s *Server) homeCast(inst *instWorld, w *pktW) {
	st := s.instSt()
	st.mu.Lock()
	var roles []int64
	for role := range inst.players {
		roles = append(roles, role)
	}
	st.mu.Unlock()
	s.sendToRoles(roles, w)
}

// homeOut takes a player out: back to where he came from, or to a place. again:
// ctrl did not do it, it may not know the way back.
func (s *Server) homeOut(p *Player, inst *instWorld, to *place, again bool) {
	st := s.instSt()
	st.mu.Lock()
	pl := inst.players[p.RoleID]
	if pl == nil {
		st.mu.Unlock()
		return
	}
	pl.leaving = 1
	if to != nil {
		pl.to = to
	} else if to = pl.to; to == nil && again {
		to = &pl.back
	}
	m := &uproto.InstanceLeave{Roleid: p.RoleID, LineID: s.cfg.LineID, InstanceID: inst.id}
	if to != nil {
		m.TargetLineID, m.WorldTid, m.Posx, m.Posy, m.Posz = s.cfg.LineID, to.world, to.x, to.y, to.z
		if homeMap(to.world) {
			m.TargetLineID = homeLine
		}
	}
	st.mu.Unlock()
	if s.ctrl != nil {
		_ = s.ctrl.send(uproto.TypeInstanceLeave, m)
	}
	s.count("home.leave")
}

// homeJump: from inside a home to another map; false: he is in no home.
func (s *Server) homeJump(p *Player, to place) bool {
	inst, _ := s.homeOf(p.RoleID)
	if inst == nil || inst.t.mapTid == to.world {
		return false
	}
	log.Printf("gogs: role %d leaves a home for world %d (%.1f, %.1f, %.1f)", p.RoleID, to.world, to.x, to.y, to.z)
	s.homeOut(p, inst, &to, false)
	return true
}

// homeGone: a player is no longer inside (HomeWorldImpl::OnPlayerLeave).
func (s *Server) homeGone(inst *instWorld, role int64) {
	st := s.instSt()
	st.mu.Lock()
	h := inst.home
	up, sat := h.stand(role)
	stop := role == h.owner && h.decorating
	if stop {
		h.decorating = false
	}
	if role == h.owner {
		h.kicked = 0
	}
	empty := len(inst.players) == 0 && h.status == homeOpenNow
	if empty {
		h.status, h.timeout = homeWaiting, homeWaitSecs
		if h.old {
			h.timeout = 1
		}
	}
	st.mu.Unlock()
	if sat {
		s.homeCast(inst, newPkt(s2cHomeSitEnd).i64(role).i32(up.furn).i32(up.idx))
	}
	if stop {
		s.homeCC(uproto.CommonCommand{Cmd: homeToDecorate, P1_64: h.owner})
	}
	if empty {
		s.homeCC(uproto.CommonCommand{Cmd: homeToPreClose, P1_64: h.owner})
	}
}

// homeTick is HomeWorldImpl::RunTick, once a second.
func (s *Server) homeTick(inst *instWorld) {
	st := s.instSt()
	st.mu.Lock()
	h := inst.home
	ask, tell, start, crowd, over := false, false, false, false, false
	switch h.status {
	case homeOpenNow:
		if len(inst.players) > 0 {
			h.idle = 0
		} else if h.idle++; h.idle >= homeWaitSecs {
			h.status, h.timeout, h.idle, tell = homeWaiting, homeWaitSecs, 0, true
		}
	case homeWaiting, homeForced:
		if h.timeout--; h.timeout <= 0 {
			h.status, h.timeout, ask = homeAsked, homeAskSecs, true
		}
	case homeAsked:
		if h.timeout--; h.timeout <= 0 { // no answer
			h.timeout, ask = homeAskSecs, true
		}
	case homeShut:
		h.timeout--
		over = len(inst.players) == 0 || h.timeout <= -instLeaveRetry
	}
	if h.kicked > 0 {
		h.kicked--
		if len(inst.players) == 1 && inst.players[h.owner] != nil {
			h.kicked, start = 0, true
		} else if h.kicked == 0 {
			crowd = true
		}
	}
	type out struct {
		role  int64
		again bool
	}
	var outs []out
	for role, pl := range inst.players {
		switch {
		case pl.leaving > 0:
			if pl.leaving++; pl.leaving > instLeaveRetry {
				outs = append(outs, out{role, true})
			}
		case h.status >= homeAsked || role != h.owner && (h.decorating || h.kicked > 0):
			outs = append(outs, out{role, false})
		}
	}
	st.mu.Unlock()

	for _, o := range outs {
		if p := s.world.Get(o.role); p != nil {
			s.homeOut(p, inst, nil, o.again)
		}
	}
	if tell {
		s.homeCC(uproto.CommonCommand{Cmd: homeToPreClose, P1_64: h.owner})
	}
	if ask {
		s.homeCC(uproto.CommonCommand{Cmd: homeToClose, P1_64: h.owner, P2_64: int64(inst.id)})
	}
	if p := s.world.Get(h.owner); p != nil && start {
		s.homeDecorate(p, false)
	} else if p != nil && crowd {
		s.invSend(p, newPkt(s2cHomeDecorate).i32(1))
	}
	if over {
		s.instClose(inst)
	}
}

// homeStatus is CommonCommand 6: what ctrl decided about a home.
func (s *Server) homeStatus(owner int64, id uint32, flag int32) {
	st := s.instSt()
	st.mu.Lock()
	inst := st.byID[id]
	if inst == nil || inst.home == nil {
		st.mu.Unlock()
		if s.ctrl != nil && flag == 1 { // it is gone already
			_ = s.ctrl.send(uproto.TypeInstanceDestroy, &uproto.InstanceDestroy{LineID: s.cfg.LineID, InstanceID: id})
		}
		return
	}
	defer st.mu.Unlock()
	h := inst.home
	switch {
	case h.status == homeShut:
	case flag == 0:
		h.status, h.idle = homeOpenNow, 0
	case flag == 1:
		h.status, h.timeout = homeShut, homeForceSecs
	case flag == 2:
		h.status, h.timeout = homeForced, homeForceSecs
	}
}

// ---- what is inside ----

// homeFurnitureCame is UpdateHomeFurniture: bought, moved or put away.
func (s *Server) homeFurnitureCame(owner int64, l []uproto.FurnitureInfo) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.homeOfOwner(owner); inst != nil {
		for _, f := range l {
			inst.home.furn[f.Index] = f
		}
	}
}

func (s *Server) homeFurnitureGone(owner int64, idx int32) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.homeOfOwner(owner); inst != nil {
		delete(inst.home.furn, idx)
	}
}

func (s *Server) homeMaidCame(owner int64, m uproto.MaidInfo) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.homeOfOwner(owner); inst != nil {
		inst.home.maids[m.Index] = homeMaid{m.Tid, m.Statu}
	}
}

// homeMaidOn is UpdateMaidInfo: this one works now, the others do not.
func (s *Server) homeMaidOn(owner int64, idx int32) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.homeOfOwner(owner); inst != nil {
		for k, m := range inst.home.maids {
			m.statu = int32(b2i(k == idx))
			inst.home.maids[k] = m
		}
	}
}

func (s *Server) homeLivable(owner int64, v float32) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.homeOfOwner(owner); inst != nil {
		inst.home.livable = v
	}
}

func (s *Server) homeRename(owner int64, name []byte) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.homeOfOwner(owner); inst != nil {
		inst.home.name = append([]byte(nil), name...)
	}
}

// homeDecorate asks ctrl to close the door for decorating; kick: the visitors
// have to leave first.
func (s *Server) homeDecorate(p *Player, kick bool) {
	inst, h := s.homeOf(p.RoleID)
	if inst == nil || h.owner != p.RoleID {
		return
	}
	st := s.instSt()
	st.mu.Lock()
	alone := len(inst.players) == 1
	if kick && !alone {
		h.kicked = homeKickSecs // homeTick
		st.mu.Unlock()
		return
	}
	st.mu.Unlock()
	if !alone {
		s.invSend(p, newPkt(s2cHomeDecorate).i32(1))
		return
	}
	s.homeCC(uproto.CommonCommand{Cmd: homeToDecorate, P1_64: p.RoleID, P1: 1})
	x, y, z, dir := s.instEntry(inst)
	s.jumpTo(p, inst.key, x, y, z, dir)
}

func (s *Server) homeDecorEnd(p *Player) {
	inst, h := s.homeOf(p.RoleID)
	if inst == nil || h.owner != p.RoleID {
		return
	}
	st := s.instSt()
	st.mu.Lock()
	h.decorating = false
	st.mu.Unlock()
	s.homeCC(uproto.CommonCommand{Cmd: homeToDecorate, P1_64: p.RoleID})
}

// homeDecorated is the answer of ctrl.
func (s *Server) homeDecorated(owner int64, ret, flag int32) {
	p := s.world.Get(owner)
	if ret != 0 {
		if p != nil && ret != homeRetLater {
			s.errMsg(p, 3)
		}
		return
	}
	if flag != 1 {
		return
	}
	st := s.instSt()
	st.mu.Lock()
	inst := st.homeOfOwner(owner)
	inside := inst != nil && inst.players[owner] != nil
	if inside {
		inst.home.decorating = true
	}
	st.mu.Unlock()
	if !inside { // gone meanwhile
		s.homeCC(uproto.CommonCommand{Cmd: homeToDecorate, P1_64: owner})
		return
	}
	if p != nil {
		s.invSend(p, newPkt(s2cHomeDecorate).i32(0))
	}
	s.count("home.decorating")
}

// homeRestyle is home_indoor_update.
func (s *Server) homeRestyle(p *Player, kind int32) {
	inst, h := s.homeOf(p.RoleID)
	alone := false
	if inst != nil {
		st := s.instSt()
		st.mu.Lock()
		alone = h.owner == p.RoleID && len(inst.players) == 1
		st.mu.Unlock()
	}
	if !alone {
		s.errMsg(p, errHomeAlone)
		return
	}
	m := &uproto.GIndoorUpdate{Roleid: p.RoleID, HomeType: kind}
	s.homePay(p, "another style of the home", uproto.TypeGIndoorUpdate, func(v uproto.VitalRoleData) encoder { m.Vdata = v; return m })
}

// homeRestyled: the DB has the other style.
func (s *Server) homeRestyled(owner int64) {
	st := s.instSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	if inst := st.homeOfOwner(owner); inst != nil {
		inst.home.old = true
	}
}

// ---- furniture in use ----

// stand frees the seat of a player. Caller holds st.mu.
func (h *homeWorld) stand(role int64) (homeSeat, bool) {
	for at, who := range h.seats {
		if who == role {
			delete(h.seats, at)
			return at, true
		}
	}
	return homeSeat{}, false
}

// homeSit is HomePlayerImpl::BeginInteractive.
func (s *Server) homeSit(p *Player, furn, idx int32) {
	inst, h := s.homeOf(p.RoleID)
	c := s.homeConf()
	if inst == nil || c == nil {
		s.errMsg(p, 3)
		return
	}
	if s.bindOf(p.RoleID).typ != 0 {
		s.errMsg(p, errHomeAction)
		return
	}
	st := s.instSt()
	st.mu.Lock()
	taken := int32(0)
	for at, who := range h.seats {
		if who == p.RoleID {
			st.mu.Unlock()
			return
		}
		if at.furn == furn {
			taken++
		}
	}
	f, ok := h.furn[furn]
	t := c.furn[f.Tid]
	at := homeSeat{furn, idx}
	if _, busy := h.seats[at]; !ok || t == nil || f.Statu == 0 || idx < 0 || idx > 2 || busy || taken >= t.places {
		st.mu.Unlock()
		s.count("home.seat_refused")
		s.errMsg(p, errHomeAction)
		return
	}
	h.seats[at] = p.RoleID
	add := int32(0)
	if l := c.level(h.livable); t.vital != 0 && h.owner == p.RoleID && int(l) < len(c.levels) {
		add = c.levels[l][1]
	}
	st.mu.Unlock()
	s.homeCast(inst, newPkt(s2cHomeSit).i32(furn).i32(idx).i64(p.RoleID).u8(0))
	if add > 0 && s.itemCount(p, homeCoin) >= int64(t.needs) {
		s.growCall(p, "a rest at home", growStep{kind: 1, data: (&skillW{}).u8(growFurnVital).i32(add).i32(t.needs).b})
	}
}

// homeSitEnd is EndInteractive.
func (s *Server) homeSitEnd(p *Player) {
	inst, h := s.homeOf(p.RoleID)
	if inst == nil {
		s.errMsg(p, 3)
		return
	}
	st := s.instSt()
	st.mu.Lock()
	at, ok := h.stand(p.RoleID)
	st.mu.Unlock()
	if !ok {
		s.errMsg(p, errHomeAction)
		return
	}
	s.homeCast(inst, newPkt(s2cHomeSitEnd).i64(p.RoleID).i32(at.furn).i32(at.idx))
}

// ---- gifts for the visitors ----

// homeMines is UpdateIndoorMine: n more, or -n less.
func (s *Server) homeMines(owner int64, n int32) {
	if inst := s.homeByOwner(owner); inst != nil {
		s.homeAddMines(inst, n)
	}
}

func (s *Server) homeAddMines(inst *instWorld, n int32) {
	c := s.homeConf()
	at, ok := c.styles[inst.home.style]
	t := s.mineTmpl(uint32(c.visit.mine))
	if !ok || !t.ok {
		return
	}
	for ; n > 0; n-- {
		m := &matter{world: inst.key, x: at.x + rand.Float32()*at.r, z: at.z + rand.Float32()*at.r, dir: uint8(rand.Intn(256)),
			mine: &mineObj{tid: uint32(c.visit.mine), t: t, born: time.Now(), gift: inst.home.owner}}
		s.addMine(m)
	}
	if n >= 0 {
		return
	}
	st := s.rewardSt()
	st.mu.Lock()
	var l []*matter
	for _, m := range st.matters {
		if n < 0 && m.world == inst.key && m.mine != nil && m.mine.gift != 0 && m.mine.busy == 0 {
			l = append(l, m)
			n++
		}
	}
	st.mu.Unlock()
	for _, m := range l {
		s.mineGone(m)
	}
}

// homeGathered: how many gifts he took today (RoleDetail.HomeVisitData: i32
// version, i32 count; growthhost keeps it and starts it anew each day).
func (s *Server) homeGathered(p *Player) int32 {
	if b := s.detailOf(p).HomeVisitData; len(b) >= 8 {
		return int32(le32(b, 4))
	}
	return 0
}

// homeMayGather is the check of the command gather.
func (s *Server) homeMayGather(p *Player) bool {
	c := s.homeConf()
	return c != nil && s.growth != nil && s.homeGathered(p) < c.visit.perDay
}

// homeGather: a gift was taken; the kind of the bag (GetGiftbag).
func (s *Server) homeGather(p *Player, m *matter) [][2]int32 {
	v := &s.homeConf().visit
	kind, x := 0, rand.Float32()*(v.weight[0]+v.weight[1]+v.weight[2])
	for kind < 2 && x > v.weight[kind] {
		x -= v.weight[kind]
		kind++
	}
	var bag [][2]int32
	for _, it := range v.visitor[kind] {
		if it[0] > 0 && it[1] > 0 {
			bag = append(bag, it)
		}
	}
	owner := m.mine.gift
	s.homeCC(uproto.CommonCommand{Cmd: homeToGathered, P1_64: owner, P2_64: p.RoleID, P1: 1})
	s.homeCC(uproto.CommonCommand{Cmd: homeToGift, P1_64: owner, P1: int32(kind), P2: 1})
	s.homeCC(uproto.CommonCommand{Cmd: homeToMine, P1_64: p.RoleID, P1: 1})
	w := newPkt(s2cHomeGathered).i32(int32(len(bag)))
	for _, it := range bag {
		w.i32(it[0]).i32(it[1])
	}
	s.invSend(p, w.i32(int32(kind)))
	go s.growCall(p, "a gift taken", growStep{kind: 1, data: (&skillW{}).u8(growHomeMine).b})
	log.Printf("gogs: role %d takes a gift of kind %d in the home of role %d", p.RoleID, kind, owner)
	s.count("home.gift_taken")
	return bag
}
