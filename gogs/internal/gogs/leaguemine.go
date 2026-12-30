package gogs

import (
	"encoding/binary"
	"encoding/xml"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// leaguemine.go: the mines of guilds (MINE_CONFIG is_league_mine): the tables
// of the guild banquet and the altars that call the guild boss.
//
// gs facts (MineSpawner::CreateMine, MineMatterImpl::MessageHandler,
// GatherSession::EndSession, PlayerImpl::HandleC2GLeagueActivity,
// ObjectInterface::CreateMob):
//   - a new mine is told to ctrl: CommonCommand 4 {line << 32 | map, mine, 1, 1,
//     u8 level of the map, i32 level_min, level_max, f32 x y z, i32
//     exclusive_map_id, i32 tid}; one that goes away with p2 0. ctrl picks the
//     banquet place of a guild out of them (net_v2 ctrl league_activity.go);
//   - who gathers it needs a guild (133), a rank of 3, 4 or 5 (99) and, with
//     exclusive_map_id, the guild that owns this map (100);
//   - when the bar is full ctrl decides: CommonCommand 4 {role, mine, 0, tid},
//     answer CommonCommand 3 {role, mine, 0, result}: 0 goes on, the rest frees
//     the mine with an error;
//   - a gathered one: CommonCommand 4 {.., mine, 1, 2, i64 guild, i64 role, i32
//     tid}, then its controllers (the banquet) or its monster pack (the boss);
//   - a monster of a pack with type 3 (@48) is the boss of the guild, with the
//     level of who called it: GLeagueBossStatus 1, and 0 when it dies or its
//     time is up.

const (
	commonLeagueAct   = 4 // g2c_league_activity
	commonLeagueActRe = 3 // c2g_league_activity

	errMineNoLeague = 133
	errMineRank     = 99
	errMineOwner    = 100

	summonLeagueBoss = 3

	cdMapOwner       = 10000  // common data 0: 10000 + map tid = the guild that owns it, hex text
	cdServerOpenTime = 300000 // 0x493e0: Game::ServerOpenTime()
)

// leagueMineErr is the error of a result of ctrl (0: none is shown).
var leagueMineErr = [8]int32{1: 53, 2: errMineNoLeague, 3: 134, 4: 132, 5: 135, 7: 159}

// leagueMaps is Game::MapRelation: the map and its two tiers of the guild war.
var leagueMaps = [9][3]int32{{2, 2, 3}, {3, 2, 3}, {10, 10, 12}, {12, 10, 12}, {8, 8, 11}, {11, 8, 11}, {6, 6, 6}, {9, 52, 9}, {52, 52, 9}}

type leagueMines struct {
	mu       sync.Mutex
	owners   map[int32]int64 // map -> guild
	levels   map[int32]uint8 // XMLConfigMan::GetLevelRequired
	openTime int64           // cdServerOpenTime (300000)
	once     sync.Once
}

// onCommonData is CommonDataSync {u32 n, n x {i32 key, i32 op 2 (set), u32 size,
// u8 type, value}}: only the owners of the maps and the level of the server
// (top_title.go) are needed here.
func (s *Server) onCommonData(m *uproto.CommonDataSync) {
	if m.DataType != 0 || len(m.Data) < 4 {
		return
	}
	stage := int32(-1)
	lm := &s.leagueMine
	lm.mu.Lock()
	defer func() {
		lm.mu.Unlock()
		s.stageSet(stage)
	}()
	d := m.Data[4:]
	for n := le32(m.Data, 0); n > 0 && len(d) >= 13; n-- {
		key, size := int32(le32(d, 0)), int(le32(d, 8))
		if size < 0 || 13+size > len(d) {
			return
		}
		if tid := key - cdMapOwner; tid > 0 && tid < 1000 {
			id, err := strconv.ParseUint(strings.Trim(string(d[13:13+size]), " \x00"), 16, 64)
			if err != nil {
				id = 0
			}
			if lm.owners == nil {
				lm.owners = map[int32]int64{}
			}
			lm.owners[tid] = int64(id)
		}
		if key == cdServerStage && size == 4 {
			stage = int32(le32(d, 13))
		}
		if key == cdServerOpenTime && size == 4 {
			lm.openTime = int64(int32(le32(d, 13)))
		}
		d = d[13+size:]
	}
}

// serverOpenTime is Game::ServerOpenTime (common data 0 key 300000).
func (s *Server) serverOpenTime() int64 {
	lm := &s.leagueMine
	lm.mu.Lock()
	defer lm.mu.Unlock()
	return lm.openTime
}

// mapOwner is Game::GetMapOwnerLeague.
func (s *Server) mapOwner(tid int32) int64 {
	lm := &s.leagueMine
	lm.mu.Lock()
	defer lm.mu.Unlock()
	for _, r := range leagueMaps {
		if r[0] == tid {
			if id := lm.owners[r[2]]; id != 0 {
				return id
			}
			return lm.owners[r[1]]
		}
	}
	return 0
}

// allMapOwners returns mapTid -> owning guild ID for all leagueMaps entries.
func (s *Server) allMapOwners() map[int32]int64 {
	lm := &s.leagueMine
	lm.mu.Lock()
	defer lm.mu.Unlock()
	if len(lm.owners) == 0 {
		return nil
	}
	var out map[int32]int64
	for _, r := range leagueMaps {
		id := lm.owners[r[2]]
		if id == 0 {
			id = lm.owners[r[1]]
		}
		if id != 0 {
			if out == nil {
				out = map[int32]int64{}
			}
			out[r[0]] = id
		}
	}
	return out
}

// mapLevel is needlevel of the map in InstanceInfoConfig.xml.
func (s *Server) mapLevel(tid int32) uint8 {
	lm := &s.leagueMine
	lm.once.Do(func() {
		conf, err := gamedata.LoadConf(s.cfg.GSConf)
		if err == nil {
			lm.levels, err = loadMapLevels(instanceXMLPath(s.cfg, conf.Get("Script", "scene_xml_cfg")))
		}
		if err != nil {
			log.Printf("gogs: levels of the maps: %v", err)
		}
	})
	return lm.levels[tid]
}

func loadMapLevels(path string) (map[int32]uint8, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) >= 2 && b[0] == 0xff && b[1] == 0xfe {
		u := make([]uint16, len(b)/2-1)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[2+2*i:])
		}
		b = []byte(string(utf16.Decode(u)))
	}
	out := map[int32]uint8{}
	d := xml.NewDecoder(strings.NewReader(string(b)))
	d.Strict = false
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	for {
		t, err := d.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		e, ok := t.(xml.StartElement)
		if !ok || e.Name.Local != "Instance" {
			continue
		}
		id, lv := 0, 0
		for _, a := range e.Attr {
			switch a.Name.Local {
			case "id":
				id, _ = strconv.Atoi(a.Value)
			case "needlevel":
				lv, _ = strconv.Atoi(a.Value)
			}
		}
		if lv > 0 && lv < 256 {
			out[int32(id)] = uint8(lv)
		}
	}
}

func (s *Server) leagueCC(p64a, p64b int64, p1, p2 int32, data []byte) {
	if s.ctrl != nil {
		_ = s.ctrl.send(uproto.TypeCommonCommand, &uproto.CommonCommand{Cmd: commonLeagueAct, P1_64: p64a, P2_64: p64b, P1: p1, P2: p2, Data: data})
	}
}

func (s *Server) leaguePlace(world int32) int64 {
	return int64(s.cfg.LineID)<<32 | int64(uint32(s.mapTid(world)))
}

// leagueMineNew / leagueMineGone tell ctrl about a mine of guilds.
func (s *Server) leagueMineNew(m *matter) {
	t := m.mine.t
	if !t.league || s.instOfKey(m.world) != nil {
		return
	}
	d := (&skillW{}).u8(s.mapLevel(m.world)).i32(t.levelMin).i32(t.levelMax).f32(m.x).f32(m.y).f32(m.z).i32(t.exclMap).u32(m.mine.tid).b
	s.leagueCC(s.leaguePlace(m.world), m.id, 1, 1, d)
	s.count("mine.league_new")
}

func (s *Server) leagueMineGone(m *matter) {
	if m.mine.t.league && s.instOfKey(m.world) == nil {
		s.leagueCC(s.leaguePlace(m.world), m.id, 1, 0, nil)
	}
}

// leagueMinesUp: ctrl is there. A line of gs has all its worlds from the start,
// gogs makes a world when a player comes: the ones with such mines are made now.
func (s *Server) leagueMinesUp() {
	if s.npcs == nil || s.trans == nil {
		return
	}
	st := s.rewardSt()
	st.mu.Lock()
	var list []*matter
	for _, m := range st.matters {
		if m.mine != nil && m.mine.t.league && !m.gone {
			list = append(list, m)
		}
	}
	st.mu.Unlock()
	for _, m := range list { // ctrl was away
		s.leagueMineNew(m)
	}
	for tid, typ := range s.trans.types {
		if typ == 1 && s.hasLeagueMine(tid) {
			s.ensureMines(tid)
		}
	}
}

func (s *Server) hasLeagueMine(tid int32) bool {
	g := s.npcs.objGen(tid)
	if g == nil {
		return false
	}
	for i := range g.MineAreas {
		for _, m := range g.MineAreas[i].Mines {
			if s.mineTmpl(uint32(m.Num)).league {
				return true
			}
		}
	}
	return false
}

// leagueMineAsk: the bar of a guild mine is full, ctrl decides.
func (s *Server) leagueMineAsk(p *Player, m *matter) {
	if s.ctrl == nil || !s.ctrl.up.Load() {
		s.gatherStop(p.RoleID, "no ctrl")
		return
	}
	s.leagueCC(p.RoleID, m.id, 0, int32(m.mine.tid), nil)
}

// leagueMineRe is PlayerImpl::HandleC2GLeagueActivity.
func (s *Server) leagueMineRe(m *uproto.CommonCommand) {
	p := s.world.Get(m.P1_64)
	if p == nil || m.P1 != 0 {
		return
	}
	g := s.gatherOf(p.RoleID)
	if g == nil || g.m.id != m.P2_64 || !g.asked {
		return
	}
	if m.P2 != 0 {
		log.Printf("gogs: role %d guild mine %d refused by ctrl: %d", p.RoleID, g.m.mine.tid, m.P2)
		s.gatherStop(p.RoleID, "guild")
		if m.P2 > 0 && int(m.P2) < len(leagueMineErr) && leagueMineErr[m.P2] != 0 {
			s.errorMessage(p, leagueMineErr[m.P2])
		}
		return
	}
	s.gatherDone(p, g)
}

// leagueMined: a guild mine was gathered.
func (s *Server) leagueMined(p *Player, m *matter) {
	s.leagueCC(s.leaguePlace(m.world), m.id, 1, 2, (&skillW{}).i64(p.info.LeagueId).i64(p.RoleID).u32(m.mine.tid).b)
	s.count("mine.league")
}

// bossStatus tells ctrl that the boss of a guild came or went.
func (s *Server) bossStatus(o *NPC, alive bool) {
	if s.ctrl == nil {
		return
	}
	m := &uproto.GLeagueBossStatus{LeagueID: o.call.league, LineID: s.cfg.LineID, MapTid: s.mapTid(o.World), BossTid: int32(o.TID),
		PosX: o.X, PosY: o.Y, PosZ: o.Z, NpcTid: int32(o.TID)}
	if alive {
		m.Roleid, m.BossStatus = o.call.role, 1
	}
	_ = s.ctrl.send(uproto.TypeGLeagueBossStatus, m)
	s.count("mine.league_boss")
	log.Printf("gogs: boss %d of guild %d on map %d: alive %v", o.TID, o.call.league, m.MapTid, alive)
}

// bossGone: caller holds n.mu.
func (n *npcSystem) bossGone(o *NPC) {
	if o.call != nil && o.call.league != 0 && !o.told {
		o.told = true
		n.act(func(s *Server) { s.bossStatus(o, false) })
	}
}

// bossLevel is CreateMobBase with the level of the caller: a monster that
// adapts gets the values of that level.
func (n *npcSystem) bossLevel(tid uint32, t npcTmpl, level uint8) (npcTmpl, []byte) {
	r, err := n.elems.GetByName("MONSTER_CONFIG", tid)
	if err != nil {
		return t, nil
	}
	if m := n.buildInstMob(&npcInstWorld{level: int32(level)}, t, r.Raw); m != nil {
		return m.tmpl, m.raw
	}
	return t, nil
}
