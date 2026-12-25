package gogs

import (
	"bytes"
	"fmt"
	"log"
	"sync"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// league.go: what a line does for guilds. Members, ranks, the list and the
// chat go between the client, the gate and ctrl; the line has
//   - C2S league_op 63 {u32 type, u32 n, protocol} (UENET::ForwardLeagueOP):
//     a new guild and a new name of it, paid in the database (mail.go
//     syncStart);
//   - LeagueSync of ctrl: the player joined, left, got another rank, the guild
//     another level, or he came to the line (param 4). PlayerImpl::
//     UpdateLeagueInfo runs in growthhost: the skills of the guild, the loss of
//     contribution on leaving (param 1 and 2), the fight value, what the others
//     see, the quests;
//   - the item of the guild for the rank (gain_league_skill_item 144): the
//     player code in growthhost asks ctrl with CommonCommand 5 and gives the
//     item when the answer comes;
//   - LeagueSyncReputation: the reputations of all guilds;
//   - quests of a member that give the guild points or money (45 of them):
//     PlayerImpl::OI_ModifyLeagueReputation, ctrl adds and saves it.

const (
	typeCreateLeague = 0x384 // CreateLeague of the client, inside league_op

	growLeague       = 12 // runCall of growthhost.cpp
	growLeagueItem   = 13
	growToCtrl       = 9 // growPacket.to: a CommonCommand
	commonLeagueItem = 5
	s2cLeagueInfo    = 242 // league_info_notify

	leagueCostMoney = 0 // CreateLeague.cost_type; 1: crystals
	maxLeagueOp     = 4096
)

type leagueState struct { // LEAGUE_CONFIG
	once     sync.Once
	money    int64           // create_require_money
	skills   map[uint16]bool // league_skill
	skillMax [20]uint8       // level_skill_level_max: by the level of the guild

	mu   sync.Mutex
	repu [2]map[int64][]byte // guild -> its reputations: all, and of this week
}

func (s *Server) leagueConf() *leagueState {
	s.league.once.Do(func() {
		if el := s.elements(); el != nil {
			_ = el.Each(el.Schema.DataType("LEAGUE_CONFIG"), func(r *gamedata.Record) bool {
				s.league.money = recInt(r, "create_require_money")
				s.league.skills = map[uint16]bool{}
				for i := range 7 {
					s.league.skills[uint16(recInt(r, fmt.Sprintf("league_skill[%d].skill_id", i)))] = true
				}
				for i := range s.league.skillMax {
					s.league.skillMax[i] = uint8(recInt(r, fmt.Sprintf("level_skill_level_max[%d]", i)))
				}
				return false
			})
		}
	})
	return &s.league
}

// leagueTail is the end of the properties for skillhost: u8 rank, u8 the
// highest level of a skill of the guild, u8 1: the guild owns a map. The skills
// of the guild work by them. LeagueSkillData (PlayerLeagueSkill::Load): u8
// version, u8 item taken, u8 its rank, u8 owns a map, u8 level, ...
func (s *Server) leagueTail(p *Player, d *uproto.RoleDetail, w *skillW) {
	if p.info == nil {
		w.u8(0).u8(0).u8(0)
		return
	}
	var top, owner uint8
	if d := d.LeagueSkillData; len(d) >= 5 && p.info.LeagueId != 0 {
		owner = d[3]
		if n := int(d[4]); n >= 1 && n <= len(s.leagueConf().skillMax) {
			top = s.leagueConf().skillMax[n-1]
		}
	}
	w.u8(p.info.LeagueCaste).u8(top).u8(owner)
}

// leagueSkill: the skills of the guild are learned in growthhost, for the
// contribution.
func (s *Server) leagueSkill(id uint16) bool { return s.growth != nil && s.leagueConf().skills[id] }

func (s *Server) handleLeagueCmd(p *Player, name string, data []byte) bool {
	if name != "league_op" {
		return false
	}
	if len(data) < 10 || le32(data, 6) > maxLeagueOp || int(le32(data, 6)) != len(data)-10 || !s.leagueOp(p, le32(data, 2), data[10:]) {
		s.count("league.op_refused")
		s.invError(p)
	}
	return true
}

// leagueOp is UENET::ForwardLeagueOP; false: error 3.
func (s *Server) leagueOp(p *Player, typ uint32, body []byte) bool {
	r := gnet.NewReader(body)
	switch typ {
	case typeCreateLeague:
		role, _, cost, name := r.I64(), r.U32(), r.U8(), r.Octets()
		if r.Err() != nil || role != p.RoleID {
			return false
		}
		hold := &syncHold{cash: cost != leagueCostMoney}
		if b := s.bagOf(p); cost == leagueCostMoney {
			b.mu.Lock()
			if n := s.leagueConf().money; b.money >= n { // else the database says it to the client
				hold.money = n
			}
			b.mu.Unlock()
		}
		return s.syncStart(p, "a new guild", hold, func(v uproto.VitalRoleData) error {
			return s.ctrl.send(uproto.TypeGPlayerCreateLeague, &uproto.GPlayerCreateLeague{Roleid: p.RoleID, UclientSid: p.UclientSid,
				CostType: cost, LeagueName: name, Vdata: v})
		})
	case uproto.TypeLeagueRename:
		name := r.Octets()
		if r.Err() != nil {
			return false
		}
		return s.syncStart(p, "a new name of the guild", &syncHold{cash: true}, func(v uproto.VitalRoleData) error {
			return s.ctrl.send(uproto.TypeGPlayerLeagueRename, &uproto.GPlayerLeagueRename{Roleid: p.RoleID, UclientSid: p.UclientSid,
				LeagueName: name, Vdata: v})
		})
	}
	return false
}

// onLeagueCtrl takes the guild protocols of ctrl.
func (s *Server) onLeagueCtrl(typ uint32, payload []byte) bool {
	r := gnet.NewReader(payload)
	switch typ {
	case uproto.TypeLeagueSync:
		var m uproto.LeagueSync
		if m.Decode(r) == nil {
			go s.leagueSync(&m)
		}
	case uproto.TypeSyncCreateLeagueInfo:
		var m uproto.SyncCreateLeagueInfo
		if m.Decode(r) == nil {
			s.leaguePaid(m.Roleid, m.CostCash)
		}
	case uproto.TypeSyncRenameLeagueInfo:
		var m uproto.SyncRenameLeagueInfo
		if m.Decode(r) == nil {
			s.leaguePaid(m.Roleid, m.CostCash)
		}
	case uproto.TypeLeagueSyncReputation:
		var m uproto.LeagueSyncReputation
		if m.Decode(r) == nil && (m.Category == 0 || m.Category == 1) {
			s.league.mu.Lock()
			if s.league.repu[m.Category] == nil {
				s.league.repu[m.Category] = map[int64][]byte{}
			}
			for _, e := range m.List {
				s.league.repu[m.Category][e.Leagueid] = append([]byte(nil), e.Reputation...)
			}
			s.league.mu.Unlock()
		}
	default:
		return false
	}
	return true
}

// leagueRepuAdd is PlayerImpl::OI_ModifyLeagueReputation of the total (category 0).
func (s *Server) leagueRepuAdd(p *Player, id, delta int32) {
	s.world.mu.Lock()
	var league int64
	if p.info != nil {
		league = p.info.LeagueId
	}
	s.world.mu.Unlock()
	if league == 0 || delta == 0 || s.ctrl == nil {
		return
	}
	_ = s.ctrl.send(uproto.TypeGLeagueModifyReputation, &uproto.GLeagueModifyReputation{LeagueId: league, ReputationId: id, ReputationValue: delta})
	s.count("league.quest_repu")
	log.Printf("gogs: role %d: guild %d reputation %d %+d for a quest", p.RoleID, league, id, delta)
}

func (s *Server) leaguePaid(role int64, cash int32) {
	if p := s.world.Get(role); p != nil {
		s.growSpent(p, cash)
	}
}

// leagueSync is player_league_notify.
func (s *Server) leagueSync(m *uproto.LeagueSync) {
	p := s.world.Get(m.Roleid)
	if p == nil || p.info == nil {
		return
	}
	s.world.mu.Lock()
	was, rank := p.info.LeagueId, p.info.LeagueCaste
	if s.growth == nil {
		p.info.LeagueId, p.info.LeagueCaste = m.LeagueId, m.Rank
	}
	s.world.mu.Unlock()
	log.Printf("gogs: role %d: guild %d rank %d -> guild %d rank %d level %d (%d)", p.RoleID, was, rank, m.LeagueId, m.Rank, m.LeagueLevel, m.Param)
	s.count("league.sync")
	step := growStep{kind: 1, data: (&skillW{}).u8(growLeague).i32(int32(m.Param)).i64(m.LeagueId).u8(m.Rank).u8(m.LeagueLevel).b}
	s.growCall(p, "the guild", step)
	note := newPkt(s2cLeagueInfo).i64(p.RoleID).i64(m.LeagueId).u8(m.Rank).b
	s.sendRaw(p, note)
	for _, o := range s.world.watchers(p) {
		s.sendRaw(o, note)
	}
}

// leagueTake takes the guild of the player from an answer of growthhost. skills:
// the skills of the guild do something else now.
func (s *Server) leagueTake(p *Player, before, after *roleData) (skills bool) {
	owner := func(v *roleData) []byte { // a map of its own, the level
		if d := v.Detail.LeagueSkillData; len(d) >= 5 {
			return d[3:5]
		}
		return nil
	}
	if before.LeagueId == after.LeagueId && before.LeagueCaste == after.LeagueCaste {
		return !bytes.Equal(owner(before), owner(after))
	}
	s.world.mu.Lock()
	p.info.LeagueId, p.info.LeagueCaste, p.info.LeagueJoinTime = after.LeagueId, after.LeagueCaste, after.LeagueJoinTime
	s.world.mu.Unlock()
	s.pkSend(p, false) // pvp.go: members do not fight each other
	return true
}

// leagueItemRe is c2g_gain_league_skill_item_res.
func (s *Server) leagueItemRe(m *uproto.CommonCommand) {
	if p := s.world.Get(m.P1_64); p != nil {
		s.growCall(p, "the item of the guild", growStep{kind: 1, data: (&skillW{}).u8(growLeagueItem).i32(m.P2).b})
	}
}

// growToCtrl passes on a GMSV::SendCommonCommand of the player code.
func (s *Server) growToCtrl(b []byte) {
	r := &skillR{b: b}
	m := &uproto.CommonCommand{Cmd: r.i32(), P1_64: r.i64(), P2_64: r.i64(), P1: r.i32(), P2: r.i32()}
	if r.bad || m.Cmd != commonLeagueItem {
		log.Printf("gogs: common command %d of growthhost is not sent", m.Cmd)
		return
	}
	_ = s.ctrl.send(uproto.TypeCommonCommand, m)
}
