package gogs

import (
	"encoding/binary"
	"log"
	"math"
	"slices"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// couple.go: engagement, the choice of a wedding, invitations, marriage, the
// skill and the title of a couple, the jump to the other one (C2S 135-139).
//
// Original gs (PlayerImpl::CheckEngageOp, CheckMarryOp, SelectWedding,
// SendWeddingInvitation, GotoCouple, LoadCoupleSkill, DeliverIntimacy): the
// couple lives in ctrl (CoupleMgr) and the DB. The line checks what only it
// knows (where the two stand, level, clothes, quest, item), passes the request
// to ctrl, is asked once more when the other one has agreed (RPC GetEngage and
// GetMarried, 1 = done) and takes the item. MarryInfoNotify brings the state of
// the couple at every entry into the world and with every change. The numbers
// are COUPLE_CONFIG 8157. The parade: cruise.go. Hugs and shared mounts: bind.go.

const (
	coupleConfigID = 0x1fdd

	marrySingle  = 0
	marryMarried = 3 // 1, 2 engaged; 4 a divorce is asked for, the skill stays

	errCoupleBusy    = 2
	errCoupleLevel   = 0xe
	errCoupleCD      = 0xa
	errCoupleStatus  = 0xd7
	errCoupleGender  = 0xd8
	errCoupleItem    = 0xda
	errWeddingIndex  = 0xde
	errWeddingCash   = 0xdf
	errNotSpouse     = 0xe0
	errInviteIndex   = 0xe1
	errInviteCash    = 0xe2
	errWeddingNow    = 0xe3
	errMarrySkin     = 0xe4
	errCoupleFar     = 0xe5
	cdGotoCouple     = 0x15
	dropTypeEngage   = 0x21
	repuCouple       = 0x38
	marryNear        = 5.0 // squared metres
	taskHugEvent     = "_Z9OnTaskHugP13TaskInterface"
	taskIntimacy     = "_Z21OnTaskRefreshIntimacyP13TaskInterface"
	questAskWait     = 2 * time.Second
	coupleStages     = 5
	sceneWedding     = 11 // 1 + the wedding while the script of the map holds it (policy157.lua)
	sceneWeddingRole = 12
	sceneWeddingWife = 13
)

type weddingConf struct {
	inviteCost      int32
	repu            int32
	costType, cost  int32
	upType, upgrade int32
}

type coupleConf struct {
	engageItem, engageNum int32
	level                 int32
	marryItem, marryNum   int32
	marrySkin             int32
	weddings              [2]weddingConf
	route                 int32         // of the parade
	ends                  [2][3]float32 // where he and she stand after it
	world                 int32
	cruise                time.Duration
	speed                 float32
	skill                 int32
	gotoCD                [coupleStages]int32 // seconds
	stageMin, stageMax    [coupleStages]int32 // intimacy
	quest                 int32
	title                 int32
}

// parseCouple reads COUPLE_CONFIG raw: the schema has its nested lists at
// other places.
func parseCouple(el *gamedata.Elements) *coupleConf {
	if el == nil {
		return nil
	}
	r, err := el.GetByName("COUPLE_CONFIG", coupleConfigID)
	if err != nil || len(r.Raw) < 0x150 {
		return nil
	}
	i := func(off int) int32 { return int32(le32(r.Raw, off)) }
	f := func(off int) float32 { return math.Float32frombits(le32(r.Raw, off)) }
	c := &coupleConf{engageItem: i(0x08), engageNum: i(0x0c), level: i(0x10), marryItem: i(0x14), marryNum: i(0x18), marrySkin: i(0x20),
		route: i(0x7c), world: i(0x98), cruise: time.Duration(i(0x9c)) * time.Second, speed: f(0xa0), skill: i(0xbc), quest: i(0x10c), title: i(0x110)}
	for k := range c.weddings {
		at := 0x24 + 44*k
		c.weddings[k] = weddingConf{inviteCost: i(at + 8), repu: i(at + 0x18), costType: i(at + 0x1c), cost: i(at + 0x20), upType: i(at + 0x24), upgrade: i(at + 0x28)}
	}
	for k := range c.ends {
		at := 0x80 + 12*k
		c.ends[k] = [3]float32{f(at), f(at + 4), f(at + 8)}
	}
	for k := range coupleStages {
		c.gotoCD[k] = i(0xc8 + 12*k)
		c.stageMin[k], c.stageMax[k] = i(0x114+12*k+4), i(0x114+12*k+8)
	}
	return c
}

// stage is the level of the skill for an intimacy, 0: none.
func (c *coupleConf) stage(intimacy int32) int32 {
	if intimacy <= 0 {
		return 0
	}
	for k := coupleStages - 1; k >= 0; k-- {
		if intimacy >= c.stageMin[k] {
			return int32(k + 1)
		}
	}
	return 0
}

// coupleState is what the line knows of a player's couple.
type coupleState struct {
	id       int64 // 0: none
	status   int8
	spouse   int64
	intimacy int32
	wedding  int32 // -1: not chosen
	skill    int32 // the level given now
	gotoAt   time.Time
	gotoMax  int32 // ms
}

type coupleTable struct {
	mu   sync.Mutex
	m    map[int64]*coupleState
	once sync.Once
	conf *coupleConf

	central bool // is_central_server of gs.conf

	askMu sync.Mutex
	asks  map[int64][]*questAsk

	cruiseMu sync.Mutex
	cruises  map[int64]*cruise // cruise.go
	pair     cruisePair

	bindMu sync.Mutex // bind.go
	binds  map[int64]*bindState
	hugs   map[int64]*hugAsk // by both of them
	rides  map[rideKey]*rideAsk
}

func (s *Server) coupleConf() *coupleConf {
	c := &s.couples
	c.once.Do(func() {
		c.conf = parseCouple(s.elements())
		if conf, err := gamedata.LoadConf(s.cfg.GSConf); err == nil {
			c.central = conf.Get("WorldConfig", "is_central_server") == "1"
		}
	})
	return c.conf
}

// centralLine: a line of the cross server, no couple is made or changed there.
func (s *Server) centralLine() bool {
	s.coupleConf()
	return s.couples.central
}

// coupleRole returns the state, made from the role the first time. Caller
// holds s.couples.mu.
func (s *Server) coupleRole(p *Player) *coupleState {
	t := &s.couples
	if c := t.m[p.RoleID]; c != nil {
		return c
	}
	c := &coupleState{wedding: -1}
	if p.info != nil {
		c.id, c.status, c.spouse = p.info.MarryId, p.info.MarryStatus, p.info.SpouseId
		if at, most, ok := readCooldown(p.info.Detail.CooldownData, cdGotoCouple); ok {
			c.gotoAt, c.gotoMax = at, most
		}
	}
	if !p.left() {
		if t.m == nil {
			t.m = map[int64]*coupleState{}
		}
		t.m[p.RoleID] = c
	}
	return c
}

// coupleOf is a copy of the state.
func (s *Server) coupleOf(p *Player) coupleState {
	s.couples.mu.Lock()
	defer s.couples.mu.Unlock()
	return *s.coupleRole(p)
}

func (s *Server) coupleLeave(role int64) {
	s.couples.mu.Lock()
	delete(s.couples.m, role)
	s.couples.mu.Unlock()
}

// ---- cooldowns kept with the role ----

// RoleDetail.CooldownData (cd_manager::Save): i32 -1, i32 n, n x {i32 id, i32
// the second it is ready, i32 microseconds, i32 all of it in ms}.
func cooldownList(b []byte) (n int, ok bool) {
	if len(b) == 0 {
		return 0, true
	}
	if len(b) < 8 || int32(le32(b, 0)) != -1 {
		return 0, false
	}
	n = int(int32(le32(b, 4)))
	return n, n >= 0 && n < 10000 && len(b) == 8+16*n
}

func readCooldown(b []byte, id int32) (at time.Time, most int32, ok bool) {
	n, good := cooldownList(b)
	for i := 0; good && i < n; i++ {
		if e := b[8+16*i:]; int32(le32(e, 0)) == id {
			return time.Unix(int64(int32(le32(e, 4))), int64(int32(le32(e, 8)))*1000), int32(le32(e, 12)), true
		}
	}
	return
}

// readAllCooldowns returns all still-active cooldown entries from CooldownData.
func readAllCooldowns(b []byte) map[int32]skillCD {
	out := map[int32]skillCD{}
	n, good := cooldownList(b)
	if !good {
		return out
	}
	now := time.Now()
	for i := 0; i < n; i++ {
		e := b[8+16*i:]
		id := int32(le32(e, 0))
		at := time.Unix(int64(int32(le32(e, 4))), int64(int32(le32(e, 8)))*1000)
		most := int32(le32(e, 12))
		if at.After(now) {
			out[id] = skillCD{at: at, most: most}
		}
	}
	return out
}

// writeCooldown puts one cooldown into the list, the others stay; without one
// (at in the past) it goes. A list that is not understood stays as it is.
func writeCooldown(b []byte, id int32, at time.Time, most int32) []byte {
	n, ok := cooldownList(b)
	if !ok {
		return b
	}
	out := binary.LittleEndian.AppendUint32(nil, math.MaxUint32)
	out = binary.LittleEndian.AppendUint32(out, 0)
	num := uint32(0)
	for i := 0; i < n; i++ {
		if e := b[8+16*i : 24+16*i]; int32(le32(e, 0)) != id {
			out = append(out, e...)
			num++
		}
	}
	if time.Now().Before(at) {
		for _, v := range []uint32{uint32(id), uint32(at.Unix()), uint32(at.Nanosecond() / 1000), uint32(most)} {
			out = binary.LittleEndian.AppendUint32(out, v)
		}
		num++
	}
	if num == 0 && n == 0 {
		return b
	}
	binary.LittleEndian.PutUint32(out[4:], num)
	return out
}

func (s *Server) coupleSave(p *Player, v *roleData) {
	c := s.coupleOf(p)
	v.MarryId, v.MarryStatus, v.SpouseId = c.id, c.status, c.spouse
	if c.gotoMax > 0 {
		v.Detail.CooldownData = writeCooldown(v.Detail.CooldownData, cdGotoCouple, c.gotoAt, c.gotoMax)
	}
}

// coupleAllData is cooldown_data (53) with get_all_data (merged with combat cooldowns).
func (s *Server) coupleAllData(p *Player) {
	all := s.combatCooldowns(p)
	c := s.coupleOf(p)
	now := time.Now()
	if c.gotoAt.After(now) {
		all[cdGotoCouple] = skillCD{at: c.gotoAt, most: c.gotoMax}
	}
	if len(all) == 0 {
		return
	}
	keys := make([]int32, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var items []any
	for _, k := range keys {
		cd := all[k]
		if left := cd.at.Sub(now); left > 0 {
			items = append(items, map[string]any{"idx": int16(k), "cdTime": int32(left / time.Millisecond), "maxCDTime": cd.most})
		}
	}
	if len(items) > 0 {
		s.sendCmd(p, "cooldown_data", map[string]any{"count": int16(len(items)), "items": items})
	}
}

// ---- commands ----

func (s *Server) handleCoupleCmd(p *Player, name string, f gsproto.Obj, data []byte) bool {
	code := int32(0)
	switch name {
	case "get_engaged":
		target, _ := f.Int("target")
		if code = s.engageCheck(p, target); code == 0 {
			_ = s.ctrl.send(uproto.TypeGetEngagedRequest, &uproto.GetEngagedRequest{Requestor: p.RoleID, Target: target})
			s.count("couple.engage")
		}
	case "get_married":
		target, _ := f.Int("target")
		go s.marryCheck(p, target, func(code int32) {
			if code != 0 {
				s.coupleRefuse(p, name, code)
				return
			}
			_ = s.ctrl.send(uproto.TypeGetMarriedRequest, &uproto.GetMarriedRequest{Requestor: p.RoleID, Target: target})
			s.count("couple.marry")
		})
	case "select_wedding":
		flag, _ := f.Int("flag")
		old, _ := f.Int("type")
		index, _ := f.Int("index")
		code = s.weddingChoose(p, int32(flag), int32(old), int32(index))
	case "wedding_invitation":
		if len(data) < 8 || int(le32(data, 4)) != len(data)-8 {
			s.invError(p)
			return true
		}
		code = s.weddingInvite(p, data[2] == 1, int32(int8(data[3])), data[8:])
	case "goto_couple":
		code = s.gotoCouple(p)
	default:
		return s.handleBindCmd(p, name, f) // bind.go
	}
	if code != 0 {
		s.coupleRefuse(p, name, code)
	}
	return true
}

func (s *Server) coupleRefuse(p *Player, what string, code int32) {
	s.count("couple.refused")
	log.Printf("gogs: role %d: %s refused (%#x)", p.RoleID, what, code)
	s.errMsg(p, code)
}

// engageCheck is PlayerImpl::CheckEngageOp.
func (s *Server) engageCheck(p *Player, target int64) int32 {
	c := s.coupleConf()
	if c == nil || s.centralLine() {
		return errCoupleBusy
	}
	if s.coupleOf(p).id > 0 {
		return errCoupleStatus
	}
	o := s.world.Get(target)
	switch {
	case o == nil || o == p:
		return errCoupleBusy
	case o.Gender == p.Gender:
		return errCoupleGender
	case s.coupleOf(o).id > 0:
		return errCoupleStatus
	case int32(s.world.snap(o).Level) < c.level || int32(s.world.snap(p).Level) < c.level:
		return errCoupleLevel
	case s.itemCount(p, c.engageItem) < int64(c.engageNum):
		return errCoupleItem
	}
	return 0
}

func (s *Server) itemCount(p *Player, tid int32) int64 {
	b := s.bagOf(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	_, _, _, all := b.findItem(tid)
	return all
}

// marryCheck is PlayerImpl::CheckMarryOp; done gets the error (0: may marry).
func (s *Server) marryCheck(p *Player, target int64, done func(code int32)) {
	c := s.coupleConf()
	if c == nil || s.centralLine() {
		done(errCoupleBusy)
		return
	}
	at, me := s.world.snap(p), s.coupleOf(p)
	o := s.world.Get(target)
	code := int32(0)
	switch {
	case s.sceneData(at.WorldTid, sceneWedding) > 0: // another wedding is held here
		code = errWeddingNow
	case me.id <= 0:
		code = errCoupleStatus
	case me.spouse != target:
		code = errNotSpouse
	case o == nil:
		code = errCoupleBusy
	case s.coupleOf(o).id <= 0 || s.mapTid(at.WorldTid) != c.world:
		code = errCoupleStatus
	}
	if code != 0 {
		done(code)
		return
	}
	s.questAsk(p.RoleID, c.quest, func(state uint8) {
		to := s.world.snap(o)
		dx, dy, dz := float64(at.X-to.X), float64(at.Y-to.Y), float64(at.Z-to.Z)
		switch {
		case state&questHas == 0, to.WorldTid != at.WorldTid, dx*dx+dy*dy+dz*dz > marryNear:
			done(errCoupleBusy)
		case int32(s.detailOf(p).SkinId) != c.marrySkin || int32(s.detailOf(o).SkinId) != c.marrySkin:
			done(errMarrySkin)
		default:
			done(0)
		}
	})
}

func (s *Server) sceneData(world, id int32) int32 {
	if s.npcs == nil {
		return 0
	}
	s.npcs.mu.Lock()
	defer s.npcs.mu.Unlock()
	return s.npcs.sceneOf(world)[id]
}

// weddingChoose is PlayerImpl::SelectWedding: a wedding, or a better one for
// the difference. The DB takes the crystals.
func (s *Server) weddingChoose(p *Player, flag, old, index int32) int32 {
	c := s.coupleConf()
	switch {
	case c == nil || s.centralLine():
		return errCoupleBusy
	case s.coupleOf(p).id <= 0:
		return errCoupleStatus
	case flag != 1:
		return 0
	case old >= index || index < 0 || int(index) >= len(c.weddings):
		return errWeddingIndex
	}
	w := c.weddings[index]
	typ, cost := w.upType, w.upgrade
	if old < 0 {
		typ, cost = w.costType, w.cost
	}
	b := s.bagOf(p)
	b.mu.Lock()
	have := int64(b.money)
	switch typ {
	case 2: // bound crystals, then the others
		have = int64(b.cash) + int64(b.bindCash)
	case 3:
		have = int64(b.cash)
	}
	b.mu.Unlock()
	if have < int64(cost) {
		return errWeddingCash
	}
	if !s.syncStart(p, "a wedding", &syncHold{cash: true}, func(v uproto.VitalRoleData) error {
		return s.ctrl.send(uproto.TypeSelectWedding, &uproto.SelectWedding{Roleid: p.RoleID, Index: index, Vdata: v})
	}) {
		return errCoupleBusy
	}
	s.count("couple.wedding")
	return 0
}

// weddingInvite is PlayerImpl::SendWeddingInvitation: b is a WeddingInvitation
// of the client, the line puts the money of the player into it.
func (s *Server) weddingInvite(p *Player, paid bool, index int32, b []byte) int32 {
	c := s.coupleConf()
	switch {
	case c == nil || s.centralLine():
		return errCoupleBusy
	case s.coupleOf(p).id <= 0:
		return errCoupleStatus
	case index < 0 || int(index) >= len(c.weddings):
		return errInviteIndex
	}
	m := &uproto.WeddingInvitation{}
	if m.Decode(gnet.NewReader(b)) != nil {
		return errCoupleBusy
	}
	if paid {
		bag := s.bagOf(p)
		bag.mu.Lock()
		have := bag.cash + bag.bindCash
		bag.mu.Unlock()
		if have < c.weddings[index].inviteCost {
			return errInviteCash
		}
	}
	m.Roleid, m.UclientSid = p.RoleID, p.UclientSid
	if !s.syncStart(p, "wedding invitations", &syncHold{cash: true}, func(v uproto.VitalRoleData) error {
		w := gnet.NewWriter(256)
		v.Encode(w)
		m.Vdata = w.Bytes()
		return s.ctrl.send(uproto.TypeWeddingInvitation, m)
	}) {
		return errCoupleBusy
	}
	s.count("couple.invitation")
	return 0
}

// ---- answers of ctrl ----

func (s *Server) onCoupleCtrl(typ uint32, payload []byte) bool {
	r := gnet.NewReader(payload)
	switch typ {
	case uproto.TypeMarryInfoNotify:
		var m uproto.MarryInfoNotify
		if m.Decode(r) == nil {
			s.marryInfo(&m)
		}
	case uproto.TypeFormMarriageRelation:
		var m uproto.FormMarriageRelation
		if m.Decode(r) == nil {
			s.weddingStart(&m) // cruise.go
		}
	case uproto.TypeGetWeddingIndexRe:
		var m uproto.GetWeddingIndexRe
		if p := (*Player)(nil); m.Decode(r) == nil {
			if p = s.world.Get(m.Roleid); p != nil {
				s.weddingDone(p, m.WeddingIndex)
			}
		}
	case uproto.TypeSyncSelectWedding:
		var m uproto.SyncSelectWedding
		if m.Decode(r) == nil {
			if p := s.world.Get(m.Roleid); p != nil {
				s.growSpent(p, m.Cost)
			}
		}
	case uproto.TypeSyncWeddingInvitation:
		var m uproto.SyncWeddingInvitation
		if m.Decode(r) == nil {
			if p := s.world.Get(m.Roleid); p != nil {
				s.growSpent(p, m.Cost)
			}
		}
	case uproto.TypeGetEngage:
		var m uproto.GetEngageReq
		s.coupleRPC(typ, payload, &m, func(answer func(encoder)) {
			answer(&uproto.GetEngageRes{Retcode: s.engageDo(m.Requestor, m.Target)})
		})
	case uproto.TypeGetMarried:
		var m uproto.GetMarriedReq
		s.coupleRPC(typ, payload, &m, func(answer func(encoder)) {
			p := s.world.Get(m.Requestor)
			if p == nil || s.isDead(p) {
				answer(&uproto.GetMarriedRes{})
				return
			}
			s.marryCheck(p, m.Target, func(code int32) {
				if code != 0 {
					s.coupleRefuse(p, "marriage", code)
				}
				answer(&uproto.GetMarriedRes{Retcode: int32(b2i(code == 0))})
			})
		})
	case uproto.TypeGetCouplePosInfo:
		var m uproto.GetCouplePosInfoReq
		s.coupleRPC(typ, payload, &m, func(answer func(encoder)) { answer(s.couplePos(m.Roleid)) })
	default:
		return false
	}
	return true
}

// coupleRPC answers a call of ctrl.
func (s *Server) coupleRPC(typ uint32, payload []byte, m interface{ Decode(*gnet.Reader) error }, f func(answer func(encoder))) {
	if len(payload) < 4 || m.Decode(gnet.NewReader(payload[4:])) != nil {
		return
	}
	xid := binary.BigEndian.Uint32(payload) &^ gnet.RPCRequestBit
	go f(func(res encoder) {
		w := gnet.NewWriter(32)
		res.Encode(w)
		_ = s.ctrl.sendFrame(typ, gnet.RPCPayload(xid, w.Bytes()))
	})
}

// engageDo is PlayerImpl::EngagedCheck, after the other one said yes: 1 done.
func (s *Server) engageDo(role, target int64) int32 {
	p := s.world.Get(role)
	if p == nil || s.isDead(p) {
		return 0
	}
	if code := s.engageCheck(p, target); code != 0 {
		s.coupleRefuse(p, "engagement", code)
		return 0
	}
	c := s.coupleConf()
	if s.takeItem(p, c.engageItem, int64(c.engageNum), dropTypeEngage, 0) > 0 { // what was missing
		return 0
	}
	s.count("couple.engaged")
	return 1
}

// marryInfo is PlayerImpl::OnMarryInfoNotify.
func (s *Server) marryInfo(m *uproto.MarryInfoNotify) {
	p := s.world.Get(m.Roleid)
	if p == nil {
		return
	}
	if s.centralLine() {
		return
	}
	s.couples.mu.Lock()
	c := s.coupleRole(p)
	old := *c
	c.id, c.status, c.spouse, c.intimacy, c.wedding = m.MarryId, m.MarryStatus, m.SpouseId, m.Intimacy, m.WeddingIndex
	if m.MarryStatus == marrySingle {
		c.id, c.spouse = 0, 0
	}
	now := *c
	s.couples.mu.Unlock()
	s.count("couple.info")
	conf := s.coupleConf()
	if conf == nil {
		return
	}
	if m.Intimacy > 0 && (m.Intimacy != old.intimacy || now.status != old.status) {
		s.growTasks(p, []growTask{{name: taskIntimacy}})
	}
	title := func(has bool) { // PlayerImpl::UpdateCoupleTitle
		if slices.Contains(parseTitles(s.detailOf(p).TitleData), conf.title) != has {
			go s.growCall(p, "the title of a couple", growStep{kind: 1, data: (&skillW{}).u8(23).i32(int32(m.MarryStatus)).b})
		}
	}
	switch m.MarryStatus {
	case marrySingle:
		title(false)
		if old.spouse != 0 || m.SpouseId != 0 {
			s.coupleShow(p, p.RoleID, max(m.SpouseId, old.spouse), marrySingle)
		}
	case marryMarried:
		title(true)
	}
	s.coupleSkill(p, false)
	s.cruiseBack(p, now) // cruise.go
}

// coupleShow is broad_become_couple to the player and everyone around.
func (s *Server) coupleShow(p *Player, husband, wife int64, status int32) {
	m := map[string]any{"husband": husband, "wife": wife, "status": status}
	s.sendCmd(p, "broad_become_couple", m)
	for _, o := range s.world.watchers(p) {
		s.sendCmd(o, "broad_become_couple", m)
	}
}

// coupleSkill is PlayerImpl::LoadCoupleSkill: the skill by the stage of the
// intimacy. again: skillhost has the player anew. Op 0x2D {i64 role, u16
// skill, i32 level, 0: none}.
func (s *Server) coupleSkill(p *Player, again bool) {
	conf := s.coupleConf()
	if conf == nil || s.combat == nil || conf.skill <= 0 {
		return
	}
	s.couples.mu.Lock()
	c := s.coupleRole(p)
	level := int32(0)
	if c.id > 0 && c.status >= marryMarried {
		level = conf.stage(c.intimacy)
	}
	had := c.skill
	c.skill = level
	s.couples.mu.Unlock()
	if again {
		had = 0
	}
	if had != level {
		s.combat.link.send(0x2D, (&skillW{}).i64(p.RoleID).u16(uint16(conf.skill)).i32(level))
	}
}

// weddingDone is PlayerImpl::GetWeddingIndexRe: married, the first reputation.
func (s *Server) weddingDone(p *Player, index int32) {
	conf := s.coupleConf()
	if conf == nil || index < 0 || int(index) >= len(conf.weddings) {
		return
	}
	s.couples.mu.Lock()
	c := s.coupleRole(p)
	c.status, c.wedding = marryMarried, index
	s.couples.mu.Unlock()
	if have := s.repuOf(p, repuCouple); have <= 0 {
		s.repuAdd(p, repuCouple, conf.weddings[index].repu-have)
	}
	s.coupleSkill(p, false)
}

// intimacyAdd is PlayerImpl::DeliverIntimacy: ctrl adds it for both.
func (s *Server) intimacyAdd(p *Player, n int32) {
	conf := s.coupleConf()
	if conf == nil {
		return
	}
	c := s.coupleOf(p)
	if c.id <= 0 || c.status < marryMarried {
		return
	}
	most := conf.stageMax[coupleStages-1]
	if n = min(n, most-c.intimacy); n == 0 {
		return
	}
	_ = s.ctrl.send(uproto.TypeSendCoupleModify, &uproto.SendCoupleModify{Roleid: p.RoleID, Intimacy: c.intimacy, IntimacyInc: n})
	s.count("couple.intimacy")
}

// ---- the jump to the other one ----

// gotoCouple is PlayerImpl::GotoCouple.
func (s *Server) gotoCouple(p *Player) int32 {
	conf := s.coupleConf()
	c := s.coupleOf(p)
	if conf == nil || s.centralLine() || c.id <= 0 || s.flightOf(p.RoleID) != nil || s.cruising(p.RoleID) || s.isDead(p) {
		return 0
	}
	if time.Now().Before(c.gotoAt) {
		return errCoupleCD
	}
	at := s.world.snap(p)
	if !s.plainWorld(at.WorldTid) {
		return errCoupleFar
	}
	if o := s.world.Get(c.spouse); o != nil {
		to := s.world.snap(o)
		if s.flightOf(o.RoleID) != nil || !s.plainWorld(to.WorldTid) {
			return errCoupleFar
		}
		s.gotoStart(p, conf, c.intimacy)
		s.bindLeave(p)
		s.jumpTo(p, to.WorldTid, to.X, to.Y, to.Z, at.Dir)
		s.count("couple.goto")
		return 0
	}
	go func() {
		if code := s.gotoOther(p, conf, c); code != 0 {
			s.coupleRefuse(p, "goto_couple", code)
		}
	}()
	return 0
}

// gotoOther: the other one is on another line, ctrl asks it where.
func (s *Server) gotoOther(p *Player, conf *coupleConf, c coupleState) int32 {
	b, err := s.ctrl.call(uproto.TypeGetCoupleLineInfo, &uproto.GetCoupleLineInfoReq{Roleid: p.RoleID, SpouseId: c.spouse}, s.cfg.RPCTimeout)
	var m uproto.GetCoupleLineInfoRes
	if err != nil || m.Decode(gnet.NewReader(b)) != nil {
		log.Printf("gogs: role %d: where the other one is: %v", p.RoleID, err)
		return errCoupleFar
	}
	if m.Retcode != 0 || m.IsPathMove != 0 || !s.plainWorld(m.WorldTid) || s.world.snap(p).Level < s.mapLevel(m.WorldTid) {
		return errCoupleFar
	}
	if s.world.Get(p.RoleID) != p || !s.plainWorld(s.world.snap(p).WorldTid) || s.isDead(p) {
		return 0
	}
	s.gotoStart(p, conf, c.intimacy)
	s.bindLeave(p)
	if m.LineId == s.cfg.LineID {
		s.jumpTo(p, m.WorldTid, m.X, m.Y, m.Z, s.world.snap(p).Dir)
	} else {
		_ = s.ctrl.send(uproto.TypePlayerChangeWorld, &uproto.PlayerChangeWorld{Roleid: p.RoleID, DstLineID: m.LineId, WorldTid: m.WorldTid,
			WorldPos: uproto.UCoordinate{X: m.X, Y: m.Y, Z: m.Z}})
	}
	s.count("couple.goto_line")
	return 0
}

// gotoStart starts the cooldown: shorter with every stage.
func (s *Server) gotoStart(p *Player, conf *coupleConf, intimacy int32) {
	k := min(max(conf.stage(intimacy)-1, 0), coupleStages-1)
	ms := conf.gotoCD[k] * 1000
	s.couples.mu.Lock()
	c := s.coupleRole(p)
	c.gotoAt, c.gotoMax = time.Now().Add(time.Duration(ms)*time.Millisecond), ms
	s.couples.mu.Unlock()
	s.sendCmd(p, "set_cooldown", map[string]any{"idx": int16(cdGotoCouple), "cdTime": ms})
}

// plainWorld: a map of the general worlds (World::IsNormalWorld).
func (s *Server) plainWorld(world int32) bool {
	return s.instOfKey(world) == nil && s.trans != nil && s.trans.types[world] == 1
}

// couplePos answers GetCouplePosInfo of the other one's line.
func (s *Server) couplePos(role int64) *uproto.GetCouplePosInfoRes {
	p := s.world.Get(role)
	if p == nil {
		return &uproto.GetCouplePosInfoRes{Retcode: 0x25}
	}
	v := s.world.snap(p)
	return &uproto.GetCouplePosInfoRes{WorldTid: s.mapTid(v.WorldTid), X: v.X, Y: v.Y, Z: v.Z, IsPathMove: int8(b2i(s.flightOf(role) != nil))}
}

// ---- a quest asked for at once ----

type questAsk struct {
	quest int32
	f     func(uint8)
}

// questAsk asks skillhost for the state of one quest (op 0x23, exclusive.go);
// f gets 0 when no answer comes.
func (s *Server) questAsk(role int64, quest int32, f func(uint8)) {
	if !s.taskOn() {
		f(0)
		return
	}
	a := &questAsk{quest: quest, f: f}
	t := &s.couples
	t.askMu.Lock()
	if t.asks == nil {
		t.asks = map[int64][]*questAsk{}
	}
	t.asks[role] = append(t.asks[role], a)
	t.askMu.Unlock()
	s.askQuests(map[int64][]int32{role: {quest}})
	time.AfterFunc(questAskWait, func() {
		if s.questTake(role, a) {
			f(0)
		}
	})
}

func (s *Server) questTake(role int64, a *questAsk) bool {
	t := &s.couples
	t.askMu.Lock()
	defer t.askMu.Unlock()
	l := t.asks[role]
	for i, x := range l {
		if x != a {
			continue
		}
		if l = append(l[:i:i], l[i+1:]...); len(l) == 0 {
			delete(t.asks, role)
		} else {
			t.asks[role] = l
		}
		return true
	}
	return false
}

// questAnswered gives an answer to the ones who wait for it.
func (s *Server) questAnswered(role int64, quest int32, state uint8) {
	t := &s.couples
	t.askMu.Lock()
	l := append([]*questAsk(nil), t.asks[role]...)
	t.askMu.Unlock()
	for _, a := range l {
		if a.quest == quest && s.questTake(role, a) {
			go a.f(state)
		}
	}
}
