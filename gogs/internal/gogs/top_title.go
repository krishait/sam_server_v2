package gogs

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"

	"samnet/internal/gamedata"
	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// top_title.go: what the top lists of the server give on a line: the titles for
// the places, the chat skins of the first ones and the level of the server.
//
// ctrl takes the tables anew every hour (those of the week on Monday at 5:00)
// and tells the lines with 868; a line asks for them with 867
// (GMSV::FetchWeeklyTop), again every 40 s until it has them.
//
// Titles: config/title_def.lua and config/top_table.lua work out who gets
// which, as the program config/toplist of the original does; a changed script
// counts from the next hour on. The player code of gs in growthhost compares
// them with the titles a player has, gives and takes them with the packets, the
// properties and the fight value (PlayerTitle::OnHeartbeat), and does the same
// with the chat skins (PlayerChatSkin::OnTopList). Until the tables are there
// everybody keeps the titles he was saved with.
//
// Level of the server (Game::UpdateServerProgress): the highest line of
// SERVER_PROGRESS_CONFIG whose average level the first top_n players of the
// server have; missing ones count as 0. It never falls: ctrl keeps it for all
// lines under the key 10200. Players in the level range of the line gain more
// exp from everything but the reasons 0x16 and 0x1a.

const (
	topHourly = 0x04
	topDaily  = 0x08
	topWeekly = 0x10
	topArena  = 0x20

	topAskAgain = 40 * time.Second
	topScript   = 10 * time.Second // the longest run of the title scripts

	topLevels = 2001 // table of the levels

	cdServerStage   = 10200
	serverStages    = 10
	serverStageSize = 68
	maxExpRatio     = 5
)

// chatSkinTops are the tables whose first place has a chat skin of its own
// (CHAT_SKIN_CONFIG with unlock_type 2).
var chatSkinTops = []int32{2002, 6013, 2014, 2015, 2017}

type topState struct {
	mu     sync.Mutex
	want   int32 // groups of tables to ask for
	asking bool
	tables map[int32][]int64         // table -> roles by place
	ranks  map[int32]map[int64]int32 // table -> role -> place, from 1
	levels []int64                   // the levels of table 2001 by place
	titles map[int64][]int32         // role -> titles
	gen    int64                     // when the titles were worked out; 0: not yet
	stage  int32                     // level of the server
	stages []serverStage             // its table
	once   sync.Once                 // stages
	stop   chan struct{}
	wake   chan struct{} // ask again now
	closed sync.Once
}

// serverStage is a line of SERVER_PROGRESS_CONFIG.
type serverStage struct {
	topN, average int32
	from, to      int32 // levels with the bonus
	bonus         float32
}

func (s *Server) serverStages() []serverStage {
	t := &s.tops
	t.once.Do(func() {
		el := s.elements()
		if el == nil {
			return
		}
		dt := el.Schema.DataType("SERVER_PROGRESS_CONFIG")
		_ = el.Each(dt, func(r *gamedata.Record) bool {
			if len(r.Raw) < 8+serverStages*serverStageSize {
				return true
			}
			for i := 0; i < serverStages; i++ {
				b := r.Raw[8+i*serverStageSize:]
				t.stages = append(t.stages, serverStage{int32(le32(b, 0)), int32(le32(b, 4)), int32(le32(b, 8)), int32(le32(b, 12)), f32at(b, 16)})
			}
			return false
		})
	})
	return t.stages
}

func topGroup(table int32) int32 {
	switch {
	case table >= 2000 && table < 3000:
		return topHourly
	case table >= 4000 && table < 5000:
		return topDaily
	case table >= 6000 && table < 7000:
		return topWeekly
	}
	return topArena
}

// topsAsk fetches the groups of tables from ctrl in the background.
func (s *Server) topsAsk(l *link, groups int32) {
	if groups == 0 || l == nil || s.centralLine() {
		return
	}
	t := &s.tops
	t.mu.Lock()
	t.want |= groups
	busy := t.asking
	t.asking = true
	t.mu.Unlock()
	if busy {
		select {
		case t.wake <- struct{}{}:
		default:
		}
		return
	}
	go func() {
		for {
			t.mu.Lock()
			ask := t.want
			t.want = 0
			if ask == 0 {
				t.asking = false
				t.mu.Unlock()
				return
			}
			t.mu.Unlock()
			body, err := l.call(uproto.TypeGetSnapshotForTitle, &uproto.GetSnapshotForTitleReq{TopTypeMask: ask}, s.cfg.RPCTimeout)
			var res uproto.GetSnapshotForTitleRes
			if err == nil {
				err = res.Decode(gnet.NewReader(body))
			}
			if err == nil && res.Retcode == 0 {
				s.topsTake(ask, res.Tables)
				continue
			}
			t.mu.Lock()
			t.want |= ask
			t.mu.Unlock()
			s.count("tops.again")
			select {
			case <-t.stop:
				return
			case <-t.wake:
			case <-time.After(topAskAgain):
			}
		}
	}()
}

// topsTake has the new tables of the groups. The players it changes something
// for hear about it at once, the chat skins of the others are looked at with
// their next heartbeat.
func (s *Server) topsTake(groups int32, tables []uproto.TopTable) {
	t := &s.tops
	t.mu.Lock()
	if t.tables == nil {
		t.tables, t.ranks = map[int32][]int64{}, map[int32]map[int64]int32{}
	}
	first := map[int64]bool{} // had a first place with a chat skin, or has one now
	firsts := func() {
		for _, id := range chatSkinTops {
			if l := t.tables[id]; len(l) > 0 {
				first[l[0]] = true
			}
		}
	}
	firsts()
	for id := range t.tables {
		if topGroup(id)&groups != 0 {
			delete(t.tables, id)
			delete(t.ranks, id)
		}
	}
	if groups&topHourly != 0 {
		t.levels = nil
	}
	for i := range tables {
		tb := &tables[i]
		l, m := make([]int64, len(tb.Items)), make(map[int64]int32, len(tb.Items))
		for k := range tb.Items {
			l[k] = tb.Items[k].Roleid
			if m[l[k]] == 0 {
				m[l[k]] = int32(k + 1)
			}
			if tb.Id == topLevels {
				t.levels = append(t.levels, tb.Items[k].Value)
			}
		}
		t.tables[tb.Id], t.ranks[tb.Id] = l, m
	}
	firsts()
	all := make(map[int32][]int64, len(t.tables))
	for id, l := range t.tables {
		all[id] = l
	}
	t.mu.Unlock()

	titles, err := runTopScripts(s.topScriptDir(), all)
	if err != nil {
		log.Printf("gogs: titles for the top lists: %v", err)
		s.count("tops.script_failed")
	} else {
		t.mu.Lock()
		t.titles = titles
		t.gen = max(time.Now().Unix(), t.gen+1)
		t.mu.Unlock()
		s.count("tops.titles")
		log.Printf("gogs: top lists: %d tables, titles for %d roles", len(all), len(titles))
	}
	s.stageWork()
	if err != nil || s.growth == nil {
		return
	}
	for _, p := range s.world.all() {
		if p.info != nil && (first[p.RoleID] || !sameTitles(s.topTitles(p.RoleID), topTitlesOf(s.detailOf(p).TitleData))) {
			s.growCall(p, "titles of the top lists", growStep{})
		}
	}
}

func (s *Server) topTitles(role int64) []int32 {
	s.tops.mu.Lock()
	defer s.tops.mu.Unlock()
	return s.tops.titles[role]
}

func sameTitles(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for _, id := range a {
		if !slices.Contains(b, id) {
			return false
		}
	}
	return true
}

// topTitlesOf lists the titles of RoleDetail.TitleData that came from the top
// lists: the last ones (task.go parseTitles).
func topTitlesOf(b []byte) []int32 {
	l := parseTitles(b)
	if len(l) == 0 {
		return nil
	}
	return l[min(int(le32(b, 5)), len(l)):]
}

func (s *Server) topScriptDir() string {
	if s.npcs != nil && s.npcs.ext != nil && s.npcs.ext.lib != nil {
		return s.npcs.ext.lib.root
	}
	return filepath.Join(filepath.Dir(s.cfg.GSConf), "config")
}

// runTopScripts runs title_def.lua and top_table.lua: the script finds the
// tables as tab<id>[role] = {val, rank, last_rank, prof_master} and leaves
// person_title[role] = {titles}.
func runTopScripts(dir string, tables map[int32][]int64) (map[int64][]int32, error) {
	lib := newScriptLib(dir, 0) // mobscript.go
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer L.Close()
	ctx, cancel := context.WithTimeout(context.Background(), topScript)
	defer cancel()
	L.SetContext(ctx)
	for name, f := range map[string]lua.LGFunction{lua.BaseLibName: lua.OpenBase, lua.TabLibName: lua.OpenTable,
		lua.StringLibName: lua.OpenString, lua.MathLibName: lua.OpenMath} {
		L.Push(L.NewFunction(f))
		L.Push(lua.LString(name))
		L.Call(1, 0)
	}
	// Remap real role IDs to compact 1-based indices: gopher-lua treats any integer
	// key in [1, MaxArrayIndex=1<<24) as a dense array index and pads tb.array with
	// LNil up to that ID (real roleIDs in 65536..16711680 allocate hundreds of MB per table).
	roleToIdx := map[int64]int{}
	var idxToRole []int64
	compact := func(role int64) int {
		if idx, ok := roleToIdx[role]; ok {
			return idx
		}
		idxToRole = append(idxToRole, role)
		idx := len(idxToRole)
		roleToIdx[role] = idx
		return idx
	}
	for id, l := range tables {
		tb := L.NewTable()
		for k, role := range l {
			ci := compact(role)
			if tb.RawGetInt(ci) != lua.LNil {
				continue
			}
			it := L.NewTable()
			for _, f := range []string{"val", "last_rank", "prof_master"} { // the scripts look at the place only
				it.RawSetString(f, lua.LNumber(0))
			}
			it.RawSetString("rank", lua.LNumber(k+1))
			tb.RawSetInt(ci, it)
		}
		L.SetGlobal(fmt.Sprintf("tab%d", id), tb)
	}
	for _, name := range []string{"title_def.lua", "top_table.lua"} {
		p, err := lib.proto(name)
		if err != nil {
			return nil, err
		}
		L.Push(L.NewFunctionFromProto(p))
		if err := L.PCall(0, 0, nil); err != nil {
			return nil, err
		}
	}
	if err := L.CallByParam(lua.P{Fn: L.GetGlobal("main"), Protect: true}); err != nil {
		return nil, err
	}
	res, ok := L.GetGlobal("person_title").(*lua.LTable)
	if !ok {
		return nil, fmt.Errorf("top_table.lua leaves no person_title")
	}
	titles := map[int64][]int32{}
	res.ForEach(func(k, v lua.LValue) {
		ci, ok := k.(lua.LNumber)
		l, ok2 := v.(*lua.LTable)
		if !ok || !ok2 || l.Len() == 0 {
			return
		}
		idx := int(ci)
		if idx < 1 || idx > len(idxToRole) {
			return
		}
		role := idxToRole[idx-1]
		for i := 1; i <= l.Len(); i++ {
			if id, ok := l.RawGetInt(i).(lua.LNumber); ok && id > 0 && !slices.Contains(titles[role], int32(id)) {
				titles[role] = append(titles[role], int32(id))
			}
		}
	})
	return titles, nil
}

// ---- level of the server

// topLevel is Game::GetLevelTop for the monster scripts: the average level of
// the first num players of the server. Difference: a server with fewer players
// is not taken for a weaker one (the world bosses wait for such an average).
// ok false: no table yet.
func (s *Server) topLevel(num int) (v float64, ok bool) {
	t := &s.tops
	t.mu.Lock()
	defer t.mu.Unlock()
	n := min(num, len(t.levels))
	if n <= 0 {
		return 0, false
	}
	sum := int64(0)
	for _, l := range t.levels[:n] {
		sum += l
	}
	return float64(sum / int64(n)), true
}

// stageAt is the loop of Game::UpdateServerProgress.
func stageAt(conf []serverStage, levels []int64, now int32) int32 {
	stage := now
	for i := int(now); i >= 0 && i < len(conf) && conf[i].topN != 0; i++ {
		sum := int64(0)
		for k := 0; k < int(conf[i].topN) && k < len(levels); k++ {
			sum += levels[k]
		}
		if sum/int64(conf[i].topN) >= int64(conf[i].average) {
			stage = int32(i)
		}
	}
	return stage
}

func (s *Server) stageNow() int32 {
	s.tops.mu.Lock()
	defer s.tops.mu.Unlock()
	return s.tops.stage
}

// stageWork looks at the new table of levels.
func (s *Server) stageWork() {
	conf := s.serverStages()
	t := &s.tops
	t.mu.Lock()
	was := t.stage
	now := stageAt(conf, t.levels, was)
	t.mu.Unlock()
	if now == was || s.centralLine() {
		return
	}
	s.commonData(cdServerStage, cdTypeInt, binary.LittleEndian.AppendUint32(nil, uint32(now))) // leaguewar.go; it comes back through stageSet
}

// stageSet: ctrl or this line has a new level of the server.
func (s *Server) stageSet(v int32) {
	t := &s.tops
	t.mu.Lock()
	same := v == t.stage || v < 0 || v >= serverStages
	if !same {
		t.stage = v
	}
	t.mu.Unlock()
	if same {
		return
	}
	log.Printf("gogs: the server is at level %d now", v)
	s.count("tops.stage")
	if s.centralLine() {
		return
	}
	for _, p := range s.world.all() { // PlayerImpl::OnHeartbeat
		s.sendCmd(p, "server_stage_chg", map[string]any{"new_server_stage": uint8(v), "exp_enhance_ratio": s.stageRatio(s.world.snap(p).Level), "online_change": uint8(1)})
		s.growToSkillhost(p, false, false)
	}
}

func (s *Server) stageLine() serverStage {
	if l, n := s.serverStages(), int(s.stageNow()); n < len(l) && !s.centralLine() {
		return l[n]
	}
	return serverStage{}
}

// stageRatio is PlayerImpl::GetExpEnhanceRatio.
func (s *Server) stageRatio(level uint8) float32 {
	if g := s.stageLine(); g.bonus > 0 && int32(level) >= g.from && int32(level) <= g.to {
		return min(1+g.bonus, maxExpRatio)
	}
	return 1
}

// stageTail is the end of the properties for skillhost: u8 and u8 the levels,
// f32 what they gain more.
func (s *Server) stageTail(w *skillW) {
	g := s.stageLine()
	w.u8(uint8(max(0, min(g.from, 255)))).u8(uint8(max(0, min(g.to, 255)))).f32(max(0, min(g.bonus, maxExpRatio-1)))
}

// ---- growthhost

// growTop is what the player code of gs asks the line about the tops
// (growthhost.cpp): i64 gen, u8 level of the server, u8 1: the chat skins were
// not looked at since these tables came, u16 n, n x i32 the titles now, u16 n,
// n x i32 the titles saved with the role, u16 n, n x {i32 table, i32 place}.
func (s *Server) growTop(p *Player, d *uproto.RoleDetail, r *growRole, quiet bool) ([]byte, int64) {
	t := &s.tops
	stage := s.stageNow()
	t.mu.Lock()
	defer t.mu.Unlock()
	gen := t.gen
	if quiet { // the caller drops the packets: later
		gen = 0
	}
	fresh := uint8(0)
	if gen != r.topGen {
		fresh = 1
	}
	w := (&skillW{}).i64(gen).u8(uint8(stage)).u8(fresh)
	for _, l := range [][]int32{t.titles[p.RoleID], topTitlesOf(d.TitleData)} {
		w.u16(uint16(len(l)))
		for _, id := range l {
			w.i32(id)
		}
	}
	var in []int32
	for id, m := range t.ranks {
		if m[p.RoleID] > 0 {
			in = append(in, id)
		}
	}
	w.u16(uint16(len(in)))
	for _, id := range in {
		w.i32(id).i32(t.ranks[id][p.RoleID])
	}
	return w.b, gen
}

// ---- ctrl

func (s *Server) onTopCtrl(l *link, typ uint32, payload []byte) bool {
	if typ != uproto.TypeTopTableRefreshNotify {
		return false
	}
	var m uproto.TopTableRefreshNotify
	if m.Decode(gnet.NewReader(bytes.Clone(payload))) == nil {
		s.count("ctrl.TopTableRefreshNotify")
		s.topsAsk(l, m.TopTypeMask&(topHourly|topDaily|topWeekly|topArena))
	}
	return true
}
