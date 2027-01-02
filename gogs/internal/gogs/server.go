// Package gogs is a skeleton of a gs line written in Go (net_v2 section 4).
//
// It speaks the original gs protocols, so it runs beside the original C++ gs
// lines behind the Go ctrl, gate and db: LineRegister to ctrl LineHub and to
// every gate LineServer, PlayerLogin -> GetRole -> PlayerLoginRe, client gs
// commands through C2SLineData / S2CLineData, a grid AOI with player moves,
// and PlayerOffline -> PutRole -> PlayerOfflineRe.
//
// It is a test line, not a game server: no NPCs, items, skills or tasks.
// By default it does not save roles (SaveRoles) and does not announce worlds
// to ctrl (RegisterWorlds), so ctrl never sends world changes of players on
// real lines here. A player who picks this line in the line list gets an
// empty world.
package gogs

import (
	"encoding/binary"
	"fmt"
	"log"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// GateAddr is one gate LineServer.
type GateAddr struct {
	ID   int32  `yaml:"id"`
	Addr string `yaml:"addr"`
}

// Config of the line.
type Config struct {
	LineID      int32      `yaml:"line_id"`
	LineName    string     `yaml:"line_name"`
	PlayerLimit uint32     `yaml:"player_limit"`
	Attr        uint32     `yaml:"attr"` // 1 = hidden (gate refuses to select hidden lines)
	CtrlAddr    string     `yaml:"ctrl_addr"`
	DBAddr      string     `yaml:"db_addr"`
	Gates       []GateAddr `yaml:"gates"`

	DataDataVersion   int32 `yaml:"data_data_version"`
	DataStructVersion int32 `yaml:"data_struct_version"`
	TaskDataVersion   int32 `yaml:"task_data_version"`
	TaskStructVersion int32 `yaml:"task_struct_version"`

	RegisterWorlds bool    `yaml:"register_worlds"` // send WorldRegister for Worlds
	Worlds         []int32 `yaml:"worlds"`
	DefaultWorld   int32   `yaml:"default_world"` // used when the role has no position
	DefaultX       float32 `yaml:"default_x"`
	DefaultY       float32 `yaml:"default_y"`
	DefaultZ       float32 `yaml:"default_z"`
	ViewRadius     float32 `yaml:"view_radius"`
	SaveRoles      bool    `yaml:"save_roles"` // PutRole at logout and every few minutes (autosave.go)
	RPCTimeout     time.Duration

	// npc.go: NPCs and monsters from the original map data (off when empty)
	GSConf     string `yaml:"gs_conf"`      // the C++ gs.conf (worlds, data paths)
	GSExtConf  string `yaml:"gs_ext_conf"`  // extN.conf of this line ([SpawnController] disable)
	GSDataRoot string `yaml:"gs_data_root"` // folder with data_base.bytes and the map folders (default: from gs.conf)

	SkillHost      string `yaml:"skill_host"`       // combat.go: skillhost host:port (empty = no combat)
	GrowthHost     string `yaml:"growth_host"`      // growth.go: the growthhost program (empty = the file beside gogs, "off" = none)
	InstancesViaGS bool   `yaml:"instances_via_gs"` // instance.go: let the C++ gs lines host instances (default: gogs hosts them)
	LogAddr        string `yaml:"log_addr"`         // cash.go: logd host:port for the cash records ("" = off)
	SaveTasks      bool   `yaml:"save_tasks"`       // task.go: write the quest data back (PutRole mask 0x02), on unless the file says false; off: quests, also the ones done on the cross server, are forgotten at logout
}

// DefaultConfig is line 6 with the server 2 versions left to the config file.
func DefaultConfig() Config {
	return Config{LineID: 6, LineName: "Go6", PlayerLimit: 50, DefaultWorld: 1, ViewRadius: 60, RPCTimeout: 10 * time.Second,
		LogAddr: "127.0.0.1:11000", SaveTasks: true}
}

// Server is one Go gs line.
type Server struct {
	cfg Config

	buffSaves     sync.Map // buff.go: role id -> last skillhost BuffMan::Save
	skillSaves    sync.Map // learn.go: role id -> last skillhost SkillInterface::Save
	servantSkills sync.Map // growth_role.go: role id -> []byte (growServantSkills)
	spec       *gsproto.Spec
	world      *World

	logd  *logSys // cash.go (nil = off)
	ctrl  *link
	db    *link
	gates []*link

	gmu     sync.Mutex
	gateIDs map[*link]int32 // gate id from the LineRegister echo

	smu   sync.Mutex
	stats map[string]int

	npcs *npcSystem // npc.go (nil = no NPCs)

	trans *transportSys // transport.go (nil = moves between locations refused)

	defaultSkins map[int]uint16 // entry.go: profession -> default skin

	combat *combatSys // combat.go (nil = no combat)
	mounts mountTable // mount.go
	bags   bagTable   // inventory.go

	equip     *equipState // equip.go
	equipOnce sync.Once

	reward     *rewardState // reward.go
	rewardOnce sync.Once

	tasks      *taskState               // task.go
	campRes    atomic.Pointer[[6]int32] // camp.go: wood, ore and fruit of the two camps
	taskOnce   sync.Once
	saveStop   chan struct{} // autosave.go
	mines      *mineState    // mine.go
	leagueMine leagueMines
	mineOnce   sync.Once
	exch       *exchState // exchange.go
	exchOnce   sync.Once
	shop       *shopData // shop.go
	shopOnce   sync.Once
	inst       *instState // instance.go
	battles    sync.Map   // battle.go: instance tid -> *battleCfg
	instOnce   sync.Once
	maze       *mazeSys // maze.go
	mazeOnce   sync.Once
	team       *teamState // team.go
	teamOnce   sync.Once
	mail       mailState     // mail.go
	growth     *growthHost   // growth.go (nil = off)
	grown      growTable     // growth_role.go
	gsext      gsextState    // gsext.go
	animus     animusState   // animus.go
	duel       duelConf      // duel.go
	chat       chatConf      // chat.go
	social     socialConf    // social.go
	redPacket  redPacketConf // redpacket.go
	league     leagueState   // league.go
	pk         pkState       // pvp.go
	couples    coupleTable   // couple.go, cruise.go, bind.go
	homes      homeSys       // home.go
	tops       topState      // top_title.go

	flightMu  sync.Mutex // pathmove.go
	flights   map[int64]*flight
	flightNow func() time.Time

	posMu   sync.Mutex // exclusive.go: validPos
	posAsks map[int64]func(float32)
	posNext int64
	robots  robotSt // robot.go

	chaosMaze chaosMazeSt // chaosmaze.go
}

// New makes a line; Start connects it.
func New(cfg Config) *Server {
	if cfg.RPCTimeout <= 0 {
		cfg.RPCTimeout = 10 * time.Second
	}
	if cfg.PlayerLimit == 0 {
		cfg.PlayerLimit = 50
	}
	s := &Server{cfg: cfg, spec: gsproto.Default(), world: newWorld(cfg.ViewRadius),
		gateIDs: map[*link]int32{}, stats: map[string]int{}}
	s.logd = newLogSys(cfg)
	s.npcs = newNPCSystem(cfg)
	s.trans = newTransport(cfg)
	if s.npcs != nil {
		s.defaultSkins = loadDefaultSkins(s.npcs.elems)
		if s.npcs.ext != nil {
			s.npcs.ext.homeInfo = s.homeLua
			s.npcs.ext.topLevel = s.topLevel
			s.npcs.ext.serverOpenTime = s.serverOpenTime
		}
	}
	s.tops.stop, s.tops.wake = make(chan struct{}), make(chan struct{}, 1)
	s.combat = newCombat(s)
	s.growth = newGrowthHost(cfg)
	s.ctrl = newLink("ctrl", cfg.CtrlAddr, s.onCtrlConnect, s.onCtrlFrame)
	if cfg.DBAddr != "" {
		s.db = newLink("db", cfg.DBAddr, nil, nil)
	}
	for _, g := range cfg.Gates {
		gl := newLink(fmt.Sprintf("gate%d", g.ID), g.Addr, s.onGateConnect, s.onGateFrame)
		s.gates = append(s.gates, gl)
		s.gateIDs[gl] = g.ID
	}
	return s
}

// Start dials ctrl, db and the gates (and keeps redialing).
func (s *Server) Start() {
	if s.db != nil {
		s.db.start()
	}
	s.logd.start()
	s.ctrl.start()
	for _, g := range s.gates {
		g.start()
	}
	s.startNPCMoves() // npc_move.go
	s.growth.start()  // growth.go
	s.growTicker()    // growth_role.go
	s.combat.start()  // combat.go
	s.autosaveTicker()
}

// Close drops all links.
func (s *Server) Close() {
	if s.saveStop != nil {
		close(s.saveStop)
		s.saveStop = nil
	}
	s.saveAll() // autosave.go
	s.stopNPCMoves()
	s.stopTaskBeat() // task.go
	s.stopTeamBeat() // team.go
	s.tops.closed.Do(func() { close(s.tops.stop) })
	s.combat.close()
	s.growth.close()
	for _, g := range s.gates {
		g.close()
	}
	s.ctrl.close()
	s.logd.close()
	if s.db != nil {
		s.db.close()
	}
}

// World is the line's player set.
func (s *Server) World() *World { return s.world }

// Ready reports whether ctrl, db and every gate are connected.
func (s *Server) Ready() bool {
	if !s.ctrl.connected() || (s.db != nil && !s.db.connected()) {
		return false
	}
	for _, g := range s.gates {
		if !g.connected() {
			return false
		}
	}
	return true
}

// Stats counts protocols and gs commands seen, by name.
func (s *Server) Stats() map[string]int {
	s.smu.Lock()
	defer s.smu.Unlock()
	out := make(map[string]int, len(s.stats))
	for k, v := range s.stats {
		out[k] = v
	}
	return out
}

func (s *Server) count(name string) {
	s.smu.Lock()
	s.stats[name]++
	s.smu.Unlock()
}

func (s *Server) lineRegister() *uproto.LineRegister {
	return &uproto.LineRegister{
		ID:                s.cfg.LineID,
		Attr:              s.cfg.Attr,
		PlayerLimit:       s.cfg.PlayerLimit,
		LineInfo:          uproto.LineInfo{ID: s.cfg.LineID, Name: []byte(s.cfg.LineName)},
		DataDataVersion:   s.cfg.DataDataVersion,
		DataStructVersion: s.cfg.DataStructVersion,
		TaskDataVersion:   s.cfg.TaskDataVersion,
		TaskStructVersion: s.cfg.TaskStructVersion,
	}
}

// ---- ctrl ----

func (s *Server) onCtrlConnect(l *link) {
	_ = l.send(uproto.TypeLineRegister, s.lineRegister())
}

func (s *Server) onCtrlFrame(l *link, typeID uint32, payload []byte) {
	switch typeID {
	case uproto.TypeLineRegister:
		log.Printf("gogs: line %d registered in ctrl", s.cfg.LineID)
		s.count("ctrl.LineRegister")
		go s.ladderRegister(l) // ladder.go, platform.go
		go s.leagueMinesUp()   // leaguemine.go
		go s.campAskScores(l)  // camp.go
		go s.cmazeUp(l)         // chaosmaze.go
		s.topsAsk(l, topHourly|topDaily|topWeekly|topArena)
		if s.cfg.RegisterWorlds {
			for _, w := range s.cfg.Worlds {
				_ = l.send(uproto.TypeWorldRegister, &uproto.WorldRegister{
					LineID: s.cfg.LineID, WorldTid: w, WorldID: w,
					MaxPlayerCount: int32(s.cfg.PlayerLimit), LineMaxPlayerCount: int32(s.cfg.PlayerLimit),
				})
			}
		}
	case uproto.TypeInstanceCreate: // ladder.go
		s.count("ctrl.InstanceCreate")
		go s.onInstanceCreateRPC(payload)
	case uproto.TypeEnterWorldEx:
		var m uproto.EnterWorld
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.count("ctrl.EnterWorldEx")
			if p := s.world.Get(m.Roleid); p != nil && (m.UclientSid == 0 || p.UclientSid == m.UclientSid) {
				go s.enterPlayer(p)
			}
		}
	case uproto.TypePlayerLogin:
		var m uproto.PlayerLogin
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.count("ctrl.PlayerLogin")
			go s.handleLogin(&m)
		}
	case uproto.TypePlayerOffline:
		var m uproto.PlayerOffline
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.count("ctrl.PlayerOffline")
			go func() {
				s.instDrop(m.Roleid, false) // instance_resume.go
				s.leave(m.Roleid)
				_ = s.ctrl.send(uproto.TypePlayerOfflineRe, &uproto.PlayerOfflineRe{Roleid: m.Roleid, Reason: m.Reason})
			}()
		}
	case uproto.TypePlayerLogout:
		var m uproto.PlayerLogout
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.count("ctrl.PlayerLogout")
			go func() {
				s.instDrop(m.Roleid, true)
				s.leave(m.Roleid)
			}()
		}
	case uproto.TypePlayerChangeLine: // changeline.go
		var m uproto.PlayerChangeLine
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.count("ctrl.PlayerChangeLine")
			go s.handleChangeLine(&m)
		}
	case uproto.TypePlayerChangeCS: // platform.go
		var m uproto.PlayerChangeCS
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.count("ctrl.PlayerChangeCS")
			go s.handleChangeCS(&m)
		}
	case uproto.TypePayActivityNotify: // growth_role.go
		var m uproto.PayActivityNotify
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.onPayActivity(&m)
		}
	case uproto.TypeChaosMazeEnterRe: // chaosmaze.go
		var m uproto.ChaosMazeEnterRe
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.count("ctrl.ChaosMazeEnter_Re")
			if p := s.world.Get(m.Roleid); p != nil {
				s.errMsg(p, m.Retcode)
			}
		}
	case uproto.TypeCommonCommand: // tower.go
		var m uproto.CommonCommand
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.count(fmt.Sprintf("ctrl.CommonCommand.%d", m.Cmd))
			s.onCommonCommand(&m)
		}
	case uproto.TypeCommonDataSync: // leaguemine.go
		var m uproto.CommonDataSync
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.onCommonData(&m)
		}
	case uproto.TypeCashNotify: // cash.go
		var m uproto.CashNotify
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.onCashNotify(&m)
		}
	case uproto.TypeKeepAlive:
	default:
		if !s.onInstanceCtrl(typeID, payload) && !s.onPlatformCtrl(typeID, payload) && !s.onTeamCtrl(typeID, payload) && !s.onMailCtrl(typeID, payload) && !s.onSocialCtrl(typeID, payload) && !s.onLeagueCtrl(typeID, payload) && !s.onRedPacketCtrl(typeID, payload) && !s.onCampCtrl(typeID, payload) && !s.onCoupleCtrl(typeID, payload) && !s.onHomeCtrl(typeID, payload) && !s.onTopCtrl(l, typeID, payload) { // instance.go, team.go, mail.go, social.go, league.go, redpacket.go, camp.go, couple.go, home.go, top_title.go
			s.count(fmt.Sprintf("ctrl.%d", typeID))
		}
	}
}

const (
	newbieWorldTid     int32   = 7
	newbiePosX         float32 = 105.0
	newbiePosY         float32 = 0.0022
	newbiePosZ         float32 = -91.0
	maxGeneralWorldTid int32   = 100
)

func (s *Server) handleLogin(m *uproto.PlayerLogin) {
	re := &uproto.PlayerLoginRe{Roleid: m.Roleid, SrcLineID: s.cfg.LineID, UclientSid: m.UclientSid, GateID: m.GateID, Flag: m.Flag}
	if s.world.Get(m.Roleid) != nil {
		s.instDrop(m.Roleid, false)
		s.leave(m.Roleid) // relogin: drop (and save) the old copy before the role is read
	}
	info := s.instTakeHandoff(m.Roleid) // instance.go: a switch into this line keeps the role
	var err error
	if info == nil {
		info, err = s.getRole(m.Roleid)
	}
	if err != nil {
		log.Printf("gogs: login role=%d: %v", m.Roleid, err)
		re.Result = 1
		_ = s.ctrl.send(uproto.TypePlayerLoginRe, re)
		return
	}
	if s.world.Count() >= int(s.cfg.PlayerLimit) && s.world.Get(m.Roleid) == nil {
		re.Result = 2
		_ = s.ctrl.send(uproto.TypePlayerLoginRe, re)
		return
	}
	s.npcs.setSide(m.Roleid, 0) // battle.go
	d := &info.Detail
	p := &Player{gone: new(atomic.Bool), RoleID: m.Roleid, GateID: m.GateID, UclientSid: m.UclientSid, Name: info.Rolename,
		Gender: info.Gender, Prof: d.Prof, Level: d.Level, Exp: d.Exp, info: info, login: *m,
		WorldTid: d.WorldTid, X: d.Posx, Y: d.Posy, Z: d.Posz, Dir: d.Dir}
	var from string // changeline.go: DB place for login type 0, ctrl's otherwise
	p.WorldTid, p.X, p.Y, p.Z, from = loginPlace(d, m)
	if m.LoginType == 0 {
		s.platformForget(m.Roleid) // platform.go: a new login is in no queue
	}
	if m.LoginType == instLoginType || m.LoginType == loginLadder || instResumeLogin(m.LoginType) || instPlatformLogin(m.LoginType) || m.LoginType == loginBattle || m.LoginType == loginChaos || m.LoginType == loginBirth || m.LoginType == loginCamp || m.LoginType == loginHome { // instance.go: the world is an instance id
		if s.instLogin(p, uint32(m.WorldTid), m.LoginType, m.TeamID) {
			from = "instance"
		} else {
			p.WorldTid, p.X, p.Y, p.Z, from = d.WorldTid, d.Posx, d.Posy, d.Posz, "db, instance gone"
		}
	}
	if from != "instance" {
		if p.WorldTid > maxGeneralWorldTid && (s.trans == nil || s.trans.types[p.WorldTid] != worldTypeGeneral) {
			if s.trans == nil || s.trans.types[newbieWorldTid] == worldTypeGeneral {
				p.WorldTid, p.X, p.Y, p.Z = newbieWorldTid, newbiePosX, newbiePosY, newbiePosZ
			} else {
				p.WorldTid, p.X, p.Y, p.Z = s.cfg.DefaultWorld, s.cfg.DefaultX, s.cfg.DefaultY, s.cfg.DefaultZ
			}
			from += ", newbie fallback"
		} else if p.WorldTid == 0 {
			if s.trans != nil && s.trans.types[s.cfg.DefaultWorld] != worldTypeGeneral && s.trans.types[newbieWorldTid] == worldTypeGeneral {
				p.WorldTid, p.X, p.Y, p.Z = newbieWorldTid, newbiePosX, newbiePosY, newbiePosZ
			} else {
				p.WorldTid, p.X, p.Y, p.Z = s.cfg.DefaultWorld, s.cfg.DefaultX, s.cfg.DefaultY, s.cfg.DefaultZ
			}
		}
	}
	if from != "instance" && s.inMaze(p.WorldTid) { // chaosmaze.go
		from = s.cmazeLogin(p, d, m.LoginType)
	}
	// do_player_login (World::PlayerGetValidPos): on the ground, never in it.
	if y, ok := s.npcs.groundY(p.WorldTid, p.X, p.Z); ok && (p.Y == 0 || p.Y < y) {
		p.Y, from = y+transportLiftY, from+", terrain height"
	}
	if p.Level == 0 {
		p.Level = 1
	}
	s.teamLogin(p.RoleID, m.TeamID) // team.go
	s.world.add(p)
	re.Gender, re.Prof, re.Branch, re.Level = p.Gender, p.Prof, d.Branch, p.Level
	re.LeagueID, re.LeagueJoinTime = info.LeagueId, info.LeagueJoinTime
	re.WorldTid, re.X, re.Y, re.Z = s.mapTid(p.WorldTid), p.X, p.Y, p.Z
	log.Printf("gogs: role %d logged in at world %d (%.1f %.1f %.1f) type %d from %s", p.RoleID, p.WorldTid, p.X, p.Y, p.Z, m.LoginType, from)
	_ = s.ctrl.send(uproto.TypePlayerLoginRe, re)
}

// leave removes a player, tells the players around and saves the role.
func (s *Server) leave(roleID int64) {
	s.syncClose(roleID) // mail.go: attachments on their way are saved too
	defer s.syncOpen(roleID)
	if p := s.world.Get(roleID); p != nil { // while the others still see him
		s.bindLeave(p)   // bind.go
		s.cruiseLeave(p) // cruise.go
	}
	p, watchers := s.world.remove(roleID)
	if p == nil {
		return
	}
	for _, o := range watchers {
		s.sendCmd(o, "object_leave_slice", map[string]any{"id": roleID})
	}
	s.npcs.forget(roleID)
	s.ladderOut(p) // ladder.go: before the role is saved
	s.chaosLost(p) // chaos.go, birth.go
	s.mazeOut(p)   // maze.go: needs the HP
	if s.cfg.SaveRoles {
		if err := s.putRole(p); err != nil {
			log.Printf("gogs: save role=%d: %v", roleID, err)
		}
	}
	if p.gone != nil { // world.go: from here on nobody makes the role's state again
		p.gone.Store(true)
	}
	s.combatLeave(roleID) // after putRole: combatKeep and combatSaveCooldowns need the actor
	s.mountLeave(roleID)
	s.invLeave(roleID)
	s.equipLeave(roleID)
	s.rewardLeave(roleID)
	s.buffLeave(roleID)
	s.skillLeave(roleID)
	s.summonLeave(roleID) // summon.go
	s.teamLeave(roleID)   // team.go
	s.pkLeave(roleID)     // pvp.go
	s.flightLeave(roleID) // pathmove.go
	s.coupleLeave(roleID) // couple.go
	s.mineLeave(roleID)   // mine.go
	s.exchLeave(roleID)
	s.instLeave(roleID)
	s.mazeLeave(roleID)
	s.robotDrop(roleID) // robot.go
	s.growLeave(roleID)
	s.taskLeave(roleID)
	log.Printf("gogs: role %d left", roleID)
}

// ---- db ----

type roleData = uproto.GameRoleInfo

func (s *Server) getRole(roleID int64) (*roleData, error) {
	if s.db == nil {
		return nil, fmt.Errorf("no db configured")
	}
	res, err := s.db.call(uproto.TypeGetRole, &uproto.GetRoleReq{Key: uproto.RoleId{Id: roleID}, DataMask: 0x0B, LineId: s.cfg.LineID}, s.cfg.RPCTimeout)
	if err != nil {
		return nil, err
	}
	var r uproto.GetRoleRes
	if err := r.Decode(gnet.NewReader(res)); err != nil {
		return nil, err
	}
	if r.Retcode != 0 {
		return nil, fmt.Errorf("GetRole retcode %d", r.Retcode)
	}
	return &r.Value, nil
}

// putRole saves the role as GetRole returned it with the new position. The
// bag goes only when it changed (inventory.go sets DataMask 0x01); task is
// never sent, so otherwise only base/detail are written.
func (s *Server) putRole(p *Player) error {
	if s.db == nil || p.info == nil {
		return nil
	}
	v := s.roleValue(p, false)
	res, err := s.db.call(uproto.TypePutRole, &uproto.PutRoleReq{
		Key:      uproto.RoleId{Id: p.RoleID},
		DataMask: int32(v.DataMask),
		LineId:   s.cfg.LineID,
		Value:    v,
	}, s.cfg.RPCTimeout)
	if err != nil {
		return err
	}
	var r uproto.RpcRetcode
	if err := r.Decode(gnet.NewReader(res)); err != nil {
		return err
	}
	if r.Retcode != 0 {
		return fmt.Errorf("PutRole retcode %d", r.Retcode)
	}
	return nil
}

// roleValue is the role as the line has it now. all: also what PutRole
// leaves out (quest data without save_tasks, HP), for a line switch into this
// same line (instance.go).
func (s *Server) roleValue(p *Player, all bool) roleData {
	v := *p.info
	v.DataMask = 0
	at := s.savePlace(p)         // instance.go: outside of an instance
	s.flightPlace(p.RoleID, &at) // pathmove.go: where his flight began
	v.Detail.WorldTid, v.Detail.Posx, v.Detail.Posy, v.Detail.Posz, v.Detail.Dir = at.world, at.x, at.y, at.z, at.dir
	s.growSave(p, &v)                                       // growth_role.go: progression systems
	s.pkSave(p, &v)                                         // pvp.go
	v.Detail.MountData = s.mountSave(p, v.Detail.MountData) // mount.go
	s.invSave(p, &v)                                        // inventory.go: bag only when it changed
	s.rewardSave(p, &v)                                     // reward.go: level, exp, stored exp
	s.taskSave(p, &v)                                       // task.go: quest data (save_tasks only)
	s.taskRewardSave(p, &v)                                 // task.go: achievement points, reputation
	s.exchSave(p, &v)                                       // exchange.go: long cooldowns (exchange limits), random stores, midas
	s.instSave(p, &v)                                       // instance.go: instance_limit_data
	s.buffSave(p, &v)                                       // buff.go: buffs (RoleDetail.BuffData)
	s.skillSave(p, &v)                                      // learn.go: skills (RoleDetail.SkillData)
	s.mazeSave(p, &v)                                       // maze.go: apocalypse_maze_data
	s.coupleSave(p, &v)                                     // couple.go: the cooldown of the jump to the other one
	s.combatSaveCooldowns(p, &v)                            // combat.go: active skill cooldowns
	s.combatKeep(p, &v)                                     // combat.go: current HP/MP
	if all {
		s.taskKeep(p, &v) // task.go
	}
	return v
}

// ---- gate ----

func (s *Server) onGateConnect(l *link) {
	_ = l.send(uproto.TypeLineRegister, s.lineRegister())
}

func (s *Server) onGateFrame(l *link, typeID uint32, payload []byte) {
	switch typeID {
	case uproto.TypeLineRegister:
		var m uproto.LineRegister
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.gmu.Lock()
			s.gateIDs[l] = m.ID
			s.gmu.Unlock()
			log.Printf("gogs: line %d registered in gate %d", s.cfg.LineID, m.ID)
			s.count("gate.LineRegister")
		}
	case uproto.TypeC2SLineData:
		var m uproto.C2SLineData
		if m.Decode(gnet.NewReader(payload)) == nil {
			s.handleC2S(&m)
		}
	case uproto.TypeKeepAlive:
	default:
		if s.onChatFrame(typeID, payload) { // chat.go
			return
		}
		s.count(fmt.Sprintf("gate.%d", typeID))
	}
}

func (s *Server) gateFor(gateID int32) *link {
	s.gmu.Lock()
	defer s.gmu.Unlock()
	for l, id := range s.gateIDs {
		if id == gateID {
			return l
		}
	}
	if len(s.gates) == 1 {
		return s.gates[0]
	}
	return nil
}

// sendCmd sends one gs command to a player's client.
func (s *Server) sendCmd(p *Player, name string, vals map[string]any) {
	data, err := s.spec.Encode(gsproto.S2C, name, vals)
	if err != nil {
		log.Printf("gogs: encode %s: %v", name, err)
		return
	}
	g := s.gateFor(p.GateID)
	if g == nil {
		return
	}
	_ = g.send(uproto.TypeS2CLineData, &uproto.C2SLineData{Roleid: p.RoleID, UclientSid: p.UclientSid, Data: data})
	s.count("s2c." + name)
}

func (s *Server) playerInfo(pp *Player) map[string]any {
	p := s.world.snap(pp)
	m := map[string]any{
		"cid":        p.RoleID,
		"x":          p.X,
		"y":          p.Y,
		"z":          p.Z,
		"equipCRC":   s.equipCRC(pp.RoleID),
		"dir":        p.Dir,
		"profession": p.Prof,
		"level":      p.Level,
		"faction":    s.npcs.factionOf(p.RoleID), // battle.go
		"infoState":  s.otherState(pp),           // mount.go / appear.go
	}
	s.applyAppearFields(pp, m)
	if pp.info != nil {
		m["power"] = int32(s.detailOf(pp).FightValue)
	}
	return m
}

func (s *Server) sendSelf(pp *Player) {
	p := s.world.snap(pp)
	m := map[string]any{
		"exp":       p.Exp,
		"cid":       p.RoleID,
		"x":         p.X,
		"y":         p.Y,
		"z":         p.Z,
		"crcE":      s.equipCRC(pp.RoleID),
		"dir":       p.Dir,
		"prof":      p.Prof,
		"level":     p.Level,
		"faction":   s.npcs.factionOf(p.RoleID), // battle.go
		"infoState": s.selfState(pp),

		"exp_enhance_ratio": s.stageRatio(p.Level), // top_title.go
		"server_state":      uint8(s.stageNow()),
	}
	s.applyAppearFields(pp, m)
	s.sendCmd(pp, "self_info", m)
	s.sendCmd(pp, "self_info_00", s.selfInfo00(pp)) // combat.go: HP/MP from skillhost
}

func (s *Server) applyDiff(p *Player, d aoiDiff, move map[string]any) {
	hidden := s.world.isSneak(p) // sneak.go: a sneaking player is not shown to the others
	for _, o := range d.entered {
		if !s.world.isSneak(o) {
			s.sendCmd(p, "player_enter_slice", map[string]any{"info": s.playerInfo(o)})
		}
		if !hidden {
			s.sendCmd(o, "player_enter_slice", map[string]any{"info": s.playerInfo(p)})
		}
	}
	for _, o := range d.left {
		if !s.world.isSneak(o) {
			s.sendCmd(p, "object_leave_slice", map[string]any{"id": o.RoleID})
		}
		if !hidden {
			s.sendCmd(o, "object_leave_slice", map[string]any{"id": p.RoleID})
		}
	}
	if move != nil && !hidden {
		for _, o := range d.stay {
			s.sendCmd(o, "object_move", move)
		}
	}
}

// enterPlayer sends the initial world entry packets (self_info, AOI, NPCs,
// world_status, combat/team/stored items) once per login. Concurrent callers
// (e.g. a C2S command arriving while EnterWorldEx is running) wait until
// initial entry packets have been queued so S2C order is preserved.
func (s *Server) enterPlayer(p *Player) {
	if p == nil {
		return
	}
	d, first, done := s.world.beginEnter(p)
	if !first {
		if done != nil {
			<-done
		}
		return
	}
	defer close(done)
	s.npcs.regionNew(p.RoleID) // region.go
	s.sendSelf(p)
	s.applyDiff(p, d, nil)
	s.refreshNPCs(p)
	s.sendWorldStatus(p) // entry.go: the client creates its HUD on this
	s.growEnter(p)       // growth_role.go: before skillhost, it needs the properties
	s.syncRoleData(p)    // reward.go: report activity and VIP level on login
	s.combatEnter(p)
	s.towerEnter(p)    // tower.go
	s.teamEnter(p)     // team.go
	s.makeAllStored(p) // mail.go
	s.instEnter(p)     // instance.go
}

func (s *Server) handleC2S(m *uproto.C2SLineData) {
	p := s.world.Get(m.Roleid)
	if p == nil || len(m.Data) < 2 {
		return
	}
	if p.UclientSid != m.UclientSid && m.UclientSid != 0 {
		return
	}
	s.enterPlayer(p)
	id := binary.LittleEndian.Uint16(m.Data)
	msg := s.spec.Decode(gsproto.C2S, m.Data)
	name := msg.Name
	if name == "" {
		name = fmt.Sprintf("%d", id)
	}
	s.count("c2s." + name)
	switch name {
	case "logout":
		s.handleLogout(p, m.Data)
	case "player_move":
		if s.carried(p.RoleID) { // bind.go: another one moves him
			return
		}
		info, _ := msg.Fields.Get("info")
		f, _ := info.(gsproto.Obj)
		x, y, z := fval(f, "pos_x"), fval(f, "pos_y"), fval(f, "pos_z")
		world, _ := f.Int("world_tid")
		flags, _ := f.Int("flags")
		useTime, _ := f.Int("use_time")
		speed, _ := f.Int("speed")
		dir, _ := f.Int("face_dir")
		d := s.world.move(p, s.clientWorld(p, int32(world)), x, y, z, uint8(dir)) // instance.go: map tid -> key
		step := map[string]any{"id": p.RoleID, "x": x, "y": y, "z": z,
			"flags": flags, "use_time": useTime, "speed": speed, "face_dir": dir}
		s.applyDiff(p, d, step)
		s.bindFollow(p, step)
		s.refreshNPCs(p)
		s.combatMoved(p)
		s.gatherMoved(p) // mine.go
	case "get_all_data":
		s.invAllData(p, m.Data)  // inventory.go
		s.taskAllData(p, m.Data) // task.go: task_data
		s.shopAllData(p)         // shop.go: VIP, random stores, midas
		s.exchAllData(p)         // exchange.go: long_cooldown_data
		s.coupleAllData(p)       // couple.go: cooldown_data
		s.instAllData(p)         // instance.go: instance times and grades
		s.mazeAllData(p)         // maze.go
		s.growAllData(p)         // growth_role.go
		s.sendSkins(p)           // entry.go: last, the client takes it as "all data is here"
	case "transport":
		s.handleTransport(p, msg.Fields) // transport.go
	case "gohome":
		s.goHome(p) // gohome.go
	case "chaosmaze_enter": // chaosmaze.go
		s.cmazeEnter(p)
	case "chaosmaze_leave":
		s.cmazeLeave(p)
	case "get_others_equipment":
		s.handleGetOthersEquip(p, m.Data) // appear.go
	case "query_player_info":
		s.handleQueryPlayerInfo(p, m.Data) // appear.go
	default:
		if !s.handleTaskCmd(p, name, m.Data) && !s.handleFlightCmd(p, name, msg.Fields) && !s.handleProfCmd(p, name, m.Data) && !s.handleGrowCmd(p, name, m.Data) && !s.handleServiceCmd(p, name, m.Data) && !s.handleMineCmd(p, name, m.Data) && !s.handleExchangeCmd(p, name, m.Data) && !s.handleShopCmd(p, name, m.Data) && !s.handleUseItemCmd(p, name, m.Data) && !s.handleLearnCmd(p, name, m.Data) && !s.handleInstanceCmd(p, name, m.Data) && !s.handleMazeCmd(p, name, m.Data) && !s.handleTowerCmd(p, name, m.Data) && !s.handleDuelCmd(p, name, m.Data) && !s.handleSocialCmd(p, name, m.Data) && !s.handleLeagueCmd(p, name, m.Data) && !s.handleWarCmd(p, name, m.Data) && !s.handleCampCmd(p, name, m.Data) && !s.handleCoupleCmd(p, name, msg.Fields, m.Data) && !s.handleHomeCmd(p, name, m.Data) && !s.handleRedPacketCmd(p, name, m.Data) && !s.handleLadderCmd(p, name, m.Data) && !s.handleBloodCmd(p, name, m.Data) && !s.handleAnimusCmd(p, name, m.Data) && !s.handleTeamCmd(p, name, m.Data) && !s.handleInvCmd(p, name, m.Data) && !s.handleMailCmd(p, name, m.Data) && !s.handleAuctionCmd(p, name, m.Data) && !s.handleMountCmd(p, name, msg.Fields) && !s.handleCombatCmd(p, name, msg.Fields) { // inventory.go, mount.go, combat.go
			s.handleNPCCmd(p, name, msg.Fields) // npc.go
		}
	}
}

func fval(o gsproto.Obj, name string) float32 {
	v, ok := o.Get(name)
	if !ok {
		return 0
	}
	switch t := v.(type) {
	case float32:
		return t
	case float64:
		return float32(t)
	}
	if i, ok := o.Int(name); ok {
		return float32(i)
	}
	return 0
}

// StatusLines is a short text status for logs.
func (s *Server) StatusLines() []string {
	st := s.Stats()
	keys := make([]string, 0, len(st))
	for k := range st {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	nw, nn := s.npcs.Count()
	out := []string{fmt.Sprintf("line %d: ctrl=%v db=%v players=%d npc_worlds=%d npcs=%d", s.cfg.LineID, s.ctrl.connected(), s.db != nil && s.db.connected(), s.world.Count(), nw, nn)}
	for _, k := range keys {
		out = append(out, fmt.Sprintf("  %s: %d", k, st[k]))
	}
	return out
}
