package gogs

import (
	"log"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// tower.go: the endless illusion (HundredTower). PlayerTower of gs keeps the
// best time of every floor and the hard mode's tries of the day; growthhost
// runs it (open_tower 212, buy_challenge_tower_count 213, runCall 8 and 9),
// here is what its surroundings do:
//   - open_tower_layer 195: ctrl knows the record of a floor (CommonCommand
//     21, answer 23, S2C 334)
//   - a floor won (InstanceWorldImpl::OnNPCDeath -> InstancePlayerImpl msg
//     0x2f): PlayerTower::AddTime, the record goes to ctrl (CommonCommand 22)
//   - exp for the floors passed, each minute and for the time away (up to 12
//     h): gs works it out and drops it, gsext ("tower_exp") gives it.

const (
	commonReqTower = 21
	commonUpdTower = 22
	commonTowerRe  = 23

	s2cTowerLayer = 334

	towerModeHard  = 1 // PlayerTower mode: difficulty - 1
	errTowerTries  = 0x1ac
	expReasonTower = 27

	towerPeriod     = time.Minute
	towerOnlineMax  = 10 // minutes at once when the heartbeat was late
	towerOfflineMax = 12 * time.Hour
)

// towerTimes is PlayerTower::Load: the best times of a mode, the highest
// floor first, and the tries of the hard mode left today.
func towerTimes(b []byte, mode int) (times []int32, tries int32) {
	if len(b) == 0 {
		return nil, 0
	}
	r := &leReader{b: b[1:]}
	list := func() (l []int32) {
		n := r.i32()
		for i := int32(0); i < n && !r.bad; i++ {
			l = append(l, r.i32())
		}
		return l
	}
	switch b[0] {
	case 1:
		if mode == 0 {
			times = list()
		}
	case 2, 3:
		free, bought := r.i32(), r.i32()
		r.i32() // bought today, counts against the limit
		times, tries = list(), free+bought
		if mode == towerModeHard {
			times = list()
			if b[0] == 2 { // the first version of the hard mode: 200 floors lower down were added
				times = append(make([]int32, 200), times...)
			}
		}
	}
	if r.bad {
		return nil, 0
	}
	return times, tries
}

// towerTime is PlayerTower::GetTime: 0 = not passed.
func towerTime(b []byte, mode int, layer int32) int32 {
	l, _ := towerTimes(b, mode)
	if layer <= 0 || int(layer) > len(l) {
		return 0
	}
	return l[len(l)-int(layer)]
}

// towerExpPerMin is what the client shows (GetHundredTowerExpAdd): by the
// highest floor of the normal mode and its time.
func towerExpPerMin(b []byte) (exp int64, layers int32) {
	l, _ := towerTimes(b, 0)
	for i, t := range l {
		if t > 0 {
			layers = int32(len(l) - i)
			v := float32(layers) * 16 * (1 + 0.3*(300-float32(t))/300)
			return max(int64(v), 0), layers
		}
	}
	return 0, 0
}

// towerLayer is InstanceWorldImpl::GetTowerLayer: mode and floor of an
// instance, floor 0 = none.
func (s *Server) towerLayer(t *instTempl) (mode int, layer int32) {
	mode = int(t.difficulty) - 1
	e := s.elements()
	if t.typ != instTypeTower || mode < 0 || mode > 1 || e == nil {
		return mode, 0
	}
	_ = e.Each(e.Schema.DataType("TOWER_CONFIG"), func(r *gamedata.Record) bool {
		if len(r.Raw) < 52 || int(le32(r.Raw, 8)) != mode {
			return true
		}
		for i := 0; 52+16*i+4 <= len(r.Raw); i++ {
			if int32(le32(r.Raw, 52+16*i)) == t.id {
				layer = int32(i + 1)
				return false
			}
		}
		return true
	})
	return mode, layer
}

func (s *Server) towerSend(p *Player, cmd, layer, mode, secs int32) {
	_ = s.ctrl.send(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: cmd, P1_64: p.RoleID, P2_64: int64(mode), P1: layer, P2: secs})
}

// towerWon: the floor is done, secs after the start.
func (s *Server) towerWon(p *Player, t *instTempl, secs int32) {
	mode, layer := s.towerLayer(t)
	if layer == 0 {
		return
	}
	log.Printf("gogs: role %d passed floor %d of the endless illusion, mode %d, %d s", p.RoleID, layer, mode, secs)
	s.count("tower.passed")
	s.towerSend(p, commonUpdTower, layer, int32(mode), secs)
	s.growCall(p, "tower floor", growStep{kind: 1, data: (&skillW{}).u8(8).i32(int32(mode)).i32(layer).i32(secs).b})
}

// towerTry takes a try of the hard mode (InstancePlayerImpl::OnEnterFirstTime).
func (s *Server) towerTry(p *Player, t *instTempl) {
	if t.typ == instTypeTower && t.difficulty == towerModeHard+1 {
		s.growCall(p, "tower try", growStep{kind: 1, data: []byte{9}})
	}
}

// towerTriesLeft is the check of InstanceTemplateManager::CheckPersonal.
func (s *Server) towerTriesLeft(p *Player, t *instTempl) bool {
	if t.typ != instTypeTower || t.difficulty != towerModeHard+1 || s.growth == nil {
		return true
	}
	_, n := towerTimes(s.detailOf(p).TowerData, 0)
	return n > 0
}

func (s *Server) handleTowerCmd(p *Player, name string, data []byte) bool {
	if name != "open_tower_layer" {
		return false
	}
	if len(data) >= 7 { // PlayerImpl::OpenTowerLayer
		mode, layer := int32(data[2]), int32(le32(data, 3))
		s.towerSend(p, commonReqTower, layer, mode, towerTime(s.detailOf(p).TowerData, int(mode), layer))
	}
	return true
}

// onCommonCommand: ctrl -> gs.
func (s *Server) onCommonCommand(m *uproto.CommonCommand) {
	if m.Cmd == commonRemoteMessage { // social.go
		s.onRemoteMessage(m)
		return
	}
	if m.Cmd == commonLeagueItem { // league.go
		s.leagueItemRe(m)
		return
	}
	if m.Cmd == commonLeagueActRe { // leaguemine.go
		s.leagueMineRe(m)
		return
	}
	if m.Cmd != commonTowerRe {
		s.onHomeCommon(m) // home.go
		return
	}
	p := s.world.Get(m.P1_64)
	r := gnet.NewReader(m.Data) // c2g_req_tower
	role, gender, prof, name, secs, mode := r.I64(), r.U8(), r.U8(), r.Octets(), r.I32(), r.U8()
	if p == nil || r.Err() != nil {
		return
	}
	s.invSend(p, newPkt(s2cTowerLayer).u8(mode).i32(m.P1).i32(m.P2).i64(role).u8(gender).u8(prof).i32(secs).u32(uint32(len(name))).raw(name))
}

// ---- exp

// towerEnter gives the exp for the time away.
func (s *Server) towerEnter(p *Player) {
	if p.info == nil || s.growth == nil {
		return
	}
	now := time.Now()
	saved := time.Unix(int64(p.info.Detail.UpdateTime), 0)
	s.grown.mu.Lock()
	if s.grown.tower == nil {
		s.grown.tower = map[int64]time.Time{}
	}
	for id, t := range s.grown.tower {
		if now.Sub(t) > towerOfflineMax {
			delete(s.grown.tower, id)
		}
	}
	from, ok := s.grown.tower[p.RoleID]
	if !ok || saved.Sub(from) > 2*towerPeriod { // was on another line since
		from = saved
	}
	s.grown.tower[p.RoleID] = now
	s.grown.mu.Unlock()
	if p.info.Detail.UpdateTime == 0 {
		return
	}
	away := min(now.Sub(from), towerOfflineMax)
	if per, layers := towerExpPerMin(s.detailOf(p).TowerData); per > 0 && away > 0 {
		s.towerExp(p, int64(float64(per)*away.Seconds()/towerPeriod.Seconds()), layers)
	}
}

// towerBeat gives the exp of each minute on the line.
func (s *Server) towerBeat(p *Player) {
	now := time.Now()
	s.grown.mu.Lock()
	from, ok := s.grown.tower[p.RoleID]
	n := int64(now.Sub(from) / towerPeriod)
	if ok && n > 0 {
		s.grown.tower[p.RoleID] = now
	}
	s.grown.mu.Unlock()
	if !ok || n <= 0 {
		return
	}
	if per, layers := towerExpPerMin(s.detailOf(p).TowerData); per > 0 {
		s.towerExp(p, per*min(n, towerOnlineMax), layers)
	}
}

func (s *Server) towerExp(p *Player, exp int64, layers int32) {
	if exp > 0 && s.gsextOn("tower_exp") && s.combat != nil && s.combat.link.up() { // skillhost 0x1B: PlayerImpl::ReceiveExp
		s.combat.link.send(0x1B, (&skillW{}).i64(p.RoleID).i64(exp).u8(expReasonTower).i32(layers))
		s.count("tower.exp")
	}
}
