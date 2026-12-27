package gogs

import (
	"fmt"
	"log"
	"slices"
	"sort"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// leaguewar.go (2026-12-24): the war of the guilds for a map (gs LeagueFreeWar,
// LeagueFreeWarEventRegion) and what the owner of a map has of it. The banquet
// is in leaguefeast.go.
//
// Original gs:
//   - a map has a region of type 3 with a controller that the script of a
//     monster switches on (Saturday 20:05-20:45; the purgatory every second
//     Sunday). Who stands there with a rank in a guild and the skill buff 360
//     takes part; the buff comes from a quest (677, 752, ...) that the client
//     asks for when the region is on;
//   - with the buff a player is a "fighter" (object state 0x800000): fighters of
//     two guilds are enemies whatever PK mode they have, and a kill in the zone
//     costs no PK value, drops nothing and makes no enemy (skillhost pvp.cpp);
//   - points: +1 for killing a player with the "scoring" state (0x1000000000000000,
//     who carries the flag), more from the mines of the zone
//     (ObjectInterface::ModifyLeagueWarScore). They count for the player, for his
//     guild and in the list of killers;
//   - every 2nd beat the members see the points of their guild (165) when they
//     changed, every 5th everybody the first five guilds (163), every 20th the
//     lists of killers are made (177, asked with C2S 130);
//   - when the region goes off the first guild owns the map (common data 10000 +
//     map), the players get the result (164) and lose the buff, ctrl gets all
//     points and gives the guilds their KP;
//   - a quest gives experience every 30 minutes (705) while one takes part; the
//     sum of it is shown;
//   - outside 20:05-20:45 the buff is taken off, by a look every 15 seconds.
//
// The owner of a map has 10% more experience from monsters and grades and more
// drops in the dungeons of that map and on the islands of the purgatory
// (PlayerImpl::CheckLeagueWarMapBonus); skillhost knows it by op 0x2B.

const (
	modeWarFight = uint64(0x800000)           // gs object state: takes part in the war of the guilds
	modeWarScore = uint64(0x1000000000000000) // and gives a point to who kills him

	warSkillBuff = 360 // SetLeagueWarFighting (buff 4455)
	warTopGuilds = 5
	warTopKiller = 20
	warCleanBeat = 15 // LeagueActivity::Heartbeat

	s2cWarTop     = 163
	s2cWarResult  = 164
	s2cWarSelf    = 165
	s2cLeagueExp  = 167
	s2cWarKillers = 177

	warEvScore = 1 // skillhost frame 0xA1
	warEvKill  = 2

	mapOwnerBonus = float32(0.1) // MAP_OWNER_BONUS_RATIO
)

// warScore is a guild (or a player) with its points in an ordered list.
type warScore struct {
	id int64
	v  int32
}

// rankPut puts id with v into a list that starts with the most (std::multimap
// with std::greater): behind the ones with as much.
func rankPut(l []warScore, id int64, v int32, most int) []warScore {
	l = slices.DeleteFunc(slices.Clone(l), func(x warScore) bool { return x.id == id })
	i := slices.IndexFunc(l, func(x warScore) bool { return x.v < v })
	if i < 0 {
		i = len(l)
	}
	l = slices.Insert(l, i, warScore{id, v})
	return l[:min(len(l), most)]
}

// warKiller is LeagueFreeWarEventRegion::KillerInfo.
type warKiller struct {
	role         int64
	name         []byte // UTF-16
	prof, gender uint8
	kills, score int32
}

// warZone is what a LeagueFreeWarEventRegion counts.
type warZone struct {
	score   map[int64]int32 // guild -> points
	top     []warScore      // the first five
	dirty   bool            // top is not sent yet
	last    *pktW           // the last 163
	changed map[int64]bool  // guilds whose points are not sent yet
	killers map[int64][]*warKiller
	lists   map[int64][]byte // guild -> its 177
	stale   map[int64]bool   // guilds whose list is old
	members map[int64]int64  // role -> league for participants during this war
	beat    int
}

func newWarZone() *warZone {
	return &warZone{score: map[int64]int32{}, dirty: true, changed: map[int64]bool{}, killers: map[int64][]*warKiller{},
		lists: map[int64][]byte{}, stale: map[int64]bool{}, members: map[int64]int64{}}
}

// add counts kills and points of a player (AddValue, UpdateLeagueKillerTopList).
func (z *warZone) add(league int64, k warKiller) {
	if k.score != 0 {
		z.score[league] += k.score
		z.changed[league] = true
		if top := rankPut(z.top, league, z.score[league], warTopGuilds); !slices.Equal(top, z.top) {
			z.top, z.dirty = top, true
		}
	}
	z.stale[league] = true
	for _, o := range z.killers[league] {
		if o.role == k.role {
			o.kills += k.kills
			o.score += k.score
			return
		}
	}
	z.killers[league] = append(z.killers[league], &k)
}

func (z *warZone) topPacket() *pktW {
	w := newPkt(s2cWarTop).u16(uint16(len(z.top)))
	for _, x := range z.top {
		w.i64(x.id).i32(x.v)
	}
	return w
}

func (z *warZone) killerPacket(league int64) []byte {
	l := slices.Clone(z.killers[league])
	sort.SliceStable(l, func(i, j int) bool { return l[i].score > l[j].score })
	l = l[:min(len(l), warTopKiller)]
	w := newPkt(s2cWarKillers).i64(league).u32(uint32(len(l)))
	for _, k := range l {
		w.i64(k.role).u32(uint32(len(k.name))).raw(k.name).u8(k.prof).u8(k.gender).i32(k.kills).i32(k.score)
	}
	return w.b
}

// kp is the KP the guild gets at the end, as the players are told.
func (z *warZone) kp(c *warConf, league int64) int32 {
	if z.score[league] < c.threshold {
		return 0
	}
	i := slices.IndexFunc(z.top, func(x warScore) bool { return x.id == league })
	if i < 0 || i >= len(c.kp) {
		i = len(c.kp) - 1
	}
	return c.kp[i]
}

// warPlayer is what a player has of the war and the banquet (PlayerImpl:
// LeagueFreeWar and LeagueBanquet); it lives as long as he is on the line.
type warPlayer struct {
	league int64
	war    *regionState    // the zone he takes part in
	exp    int64           // the sum of quest 705
	points map[int32]int32 // region -> his points

	feast    *regionState // the banquet he is at
	feastExp int64        // the sum of quest 706

	beat int
	sent warTold
}

// warTold is what skillhost knows (op 0x2B). The zero value is a player without
// anything.
type warTold struct {
	owner float32 // on top of what a kill gives: his guild owns the map
	task  uint32  // the quest of the banquet and what its experience grows by
	feast float32
}

// ---- LEAGUE_ACTIVITY_CONFIG ----

type warConf struct {
	start, end   int32 // WEEKDAY_TIME
	task         uint32
	every        int // beats
	kp           [4]int32
	threshold    int32
	feastTime    [2][2]int32
	feastTask    uint32
	feastEvery   int
	feastMax     int32 // levels
	feastCash    int32 // for one level
	feastRatio   float32
	feastLuxury  float32
	feastRepu    int
	feastRepuNum int32
	feastExp     int64
}

// warConf: caller holds n.mu.
func (n *npcSystem) warConf() *warConf {
	if n.warCfg != nil {
		return n.warCfg
	}
	c := &warConf{every: 1800, feastEvery: 15, feastCash: 1}
	n.warCfg = c
	if n.elems == nil {
		return c
	}
	_ = n.elems.Each(n.elems.Schema.DataType("LEAGUE_ACTIVITY_CONFIG"), func(r *gamedata.Record) bool {
		i := func(name string) int32 { return int32(recInt(r, name)) }
		f := func(name string) float32 {
			v, _ := r.Float(name)
			return float32(v)
		}
		c.start, c.end = i("freewar_start_time"), i("freewar_end_time")
		c.task, c.every = uint32(i("freewar_exp_task_id")), max(int(i("freewar_exp_task_deliver_interval"))/1000, 1)
		for k := range c.kp {
			c.kp[k] = i(fmt.Sprintf("FreeWarAwardKp[%d]", k))
		}
		c.threshold = i("FreeWarAwardThreshold")
		c.feastTime = [2][2]int32{{i("banquet_start_time"), i("banquet_end_time")}, {i("banquet_start_time_2"), i("banquet_end_time_2")}}
		c.feastTask, c.feastEvery = uint32(i("banquet_task_id")), max(int(i("banquet_task_deliver_interval"))/1000, 1)
		c.feastMax, c.feastCash = i("banquet_level_max"), max(i("banquet_levelup_cash_required"), 1)
		c.feastRatio, c.feastLuxury = f("banquet_levelup_exp_enhance_ratio"), f("luxurious_banquet_exp_enhance_ratio")
		c.feastRepu, c.feastRepuNum = int(i("banquet_donate_reputation_id")), i("banquet_donate_reputation_num")
		c.feastExp = int64(i("banquet_donate_exp"))
		return false
	})
	return c
}

// leagueTime is CheckInActivity: now is between two WEEKDAY_TIMEs (bytes:
// weekday 1-7, -1 every day; hour; minute; second), two seconds longer.
func leagueTime(now time.Time, start, end int32) bool {
	at := func(v int32) (time.Time, bool) {
		if v == 0 {
			return now, false
		}
		wd := int8(v >> 24)
		if today := (int8(now.Weekday()) + 6) % 7; wd > 0 && wd-1 != today {
			return now, false
		}
		return time.Date(now.Year(), now.Month(), now.Day(), int(uint8(v>>16)), int(uint8(v>>8)), int(uint8(v)), 0, now.Location()), true
	}
	a, ok := at(start)
	b, ok2 := at(end)
	return ok && ok2 && !now.Before(a) && now.Before(b.Add(2*time.Second))
}

// ---- the zone ----

// warMeets is the part of IsEventReqSuc that the two kinds of regions add.
func (r *regionState) warMeets(p npcAIPlayer) bool {
	switch {
	case r.war != nil:
		return p.league != 0 && p.rank != 0
	case r.feast != nil:
		return p.league != 0 && p.league == r.feast.owner
	}
	return true
}

func (n *npcSystem) warOf(role int64) *warPlayer {
	wp := n.wars[role]
	if wp == nil {
		wp = &warPlayer{points: map[int32]int32{}}
		if n.wars == nil {
			n.wars = map[int64]*warPlayer{}
		}
		n.wars[role] = wp
	}
	return wp
}

// warTell sends a packet to some players.
func (n *npcSystem) warTell(w *pktW, roles ...int64) {
	if w == nil || len(roles) == 0 {
		return
	}
	n.act(func(s *Server) {
		for _, role := range roles {
			if p := s.world.Get(role); p != nil {
				s.invSend(p, w)
			}
		}
	})
}

// warWho lists the players in a region, of one guild or of all (0).
func (n *npcSystem) warWho(r *regionState, league int64) []int64 {
	var l []int64
	for role := range r.inside {
		if league == 0 || n.warOf(role).league == league {
			l = append(l, role)
		}
	}
	slices.Sort(l)
	return l
}

// warActivate is OnActivate of the three kinds of regions; the state of the region
// is still the old one. Caller holds n.mu.
func (n *npcSystem) warActivate(w *npcWorld, r *regionState, on bool, league int64) {
	switch {
	case r.war != nil:
		if on {
			r.war = newWarZone()
		}
		n.setWarActive(w, r, on)
		world, region := w.tid, r.g.id
		n.act(func(s *Server) {
			tid := s.mapTid(world)
			log.Printf("gogs: war of the guilds on map %d region %d: %v", tid, region, on)
			s.count("war.switch")
			if s.ctrl != nil {
				_ = s.ctrl.send(uproto.TypeGActiveLeagueWarMap, &uproto.GActiveLeagueWarMap{WorldTid: tid, Active: uint8(b2i(on))})
			}
		})
		if !on {
			n.warFinish(w, r)
		}
	case r.feast != nil && on:
		n.feastBegin(w, r, league)
	case r.camp != nil:
		n.campActivate(w, r, on)
	}
}

// setWarActive toggles warActive for world w based on cur transitioning to on,
// hiding or restoring role_in_war == 14 NPCs and monsters. Caller holds n.mu.
func (n *npcSystem) setWarActive(w *npcWorld, cur *regionState, on bool) {
	active := on
	if !active {
		for _, other := range w.regions {
			if other != cur && other.war != nil && other.on {
				active = true
				break
			}
		}
	}
	if w.warActive == active {
		return
	}
	w.warActive = active
	if active {
		var leaveIDs []int64
		for _, o := range w.npcs {
			if !o.hideInWar {
				continue
			}
			o.ai = nil
			leaveIDs = append(leaveIDs, o.ID)
			n.updateHit(o)
		}
		if len(leaveIDs) > 0 {
			byRole := map[int64][]int64{}
			for role, seen := range n.seen {
				for _, id := range leaveIDs {
					if seen[id] {
						delete(seen, id)
						byRole[role] = append(byRole[role], id)
					}
				}
			}
			if len(byRole) > 0 {
				n.act(func(s *Server) {
					for role, ids := range byRole {
						if p := s.world.Get(role); p != nil {
							for _, id := range ids {
								s.sendCmd(p, "object_leave_slice", map[string]any{"id": id})
							}
						}
					}
				})
			}
		}
		return
	}
	for _, o := range w.npcs {
		if o.hideInWar {
			n.updateHit(o)
		}
	}
	n.dirty(w.tid)
}

// warFinish is OnLeagueFreeWarFinish.
func (n *npcSystem) warFinish(w *npcWorld, r *regionState) {
	z, c := r.war, n.warConf()
	var all []uproto.LeagueFreeWarScore
	for id, v := range z.score {
		all = append(all, uproto.LeagueFreeWarScore{LeagueID: id, Score: v})
	}
	slices.SortFunc(all, func(a, b uproto.LeagueFreeWarScore) int { return int(b.Score) - int(a.Score) })
	recips := map[int64]bool{}
	for _, role := range n.warWho(r, 0) {
		recips[role] = true
	}
	for role := range z.members {
		if _, ok := recips[role]; !ok {
			recips[role] = false
		}
	}
	roles := make([]int64, 0, len(recips))
	for role := range recips {
		roles = append(roles, role)
	}
	slices.Sort(roles)
	if len(z.top) > 0 {
		winner, world := z.top[0].id, w.tid
		n.act(func(s *Server) {
			tid := s.mapTid(world)
			log.Printf("gogs: guild %d won map %d with %d points", winner, tid, z.top[0].v)
			s.count("war.won")
			s.userData(cdMapOwner+tid, []byte(fmt.Sprintf("%x", uint64(winner))))
		})
		for _, role := range roles {
			inside := recips[role]
			wp := n.warOf(role)
			lid := wp.league
			if lid == 0 {
				lid = z.members[role]
			}
			pkt := newPkt(s2cWarResult).i64(winner).i64(wp.exp).i32(wp.points[r.g.id]).i32(z.kp(c, lid))
			n.act(func(s *Server) {
				if p := s.world.Get(role); p != nil && (inside || s.world.snap(p).WorldTid == world) {
					s.invSend(p, pkt)
				}
			})
			n.warClean(role, wp)
		}
	} else {
		for _, role := range roles {
			if wp := n.wars[role]; wp != nil {
				n.warClean(role, wp)
			}
		}
	}
	n.act(func(s *Server) {
		if s.ctrl != nil {
			_ = s.ctrl.send(uproto.TypeGLeagueFreeWarScore, &uproto.GLeagueFreeWarScore{LeagueScores: all})
		}
	})
}

// warClean is LeagueFreeWar::DoClean.
func (n *npcSystem) warClean(role int64, wp *warPlayer) {
	wp.war, wp.exp, wp.points = nil, 0, map[int32]int32{}
	n.act(func(s *Server) { s.skillBuff(role, warSkillBuff, 1) })
}

// warEnter / warLeave: LWRegionOnAttach / OnDetach. Caller holds n.mu.
func (n *npcSystem) warEnter(w *npcWorld, r *regionState, role int64, p npcAIPlayer) {
	wp := n.warOf(role)
	switch {
	case r.war != nil:
		wp.league, wp.war = p.league, r
		r.war.members[role] = p.league
		n.warTell(newPkt(s2cLeagueExp).u8(0).i64(wp.exp), role)
		n.warTell(newPkt(s2cWarSelf).i64(p.league).i32(r.war.score[p.league]), role)
		n.warTell(r.war.last, role)
		n.act(func(s *Server) { // SetNoProtect
			if s.combat != nil {
				s.combat.link.send(0x2B, wp.sent.frame(role, true))
			}
			s.count("war.enter")
		})
	case r.feast != nil:
		wp.league, wp.feast = p.league, r
		n.feastEnter(r, role, wp)
	case r.camp != nil:
		n.campCame(w, r, role)
	}
}

func (n *npcSystem) warLeave(r *regionState, role int64) {
	wp := n.warOf(role)
	if wp.war == r {
		wp.war = nil
	}
	if wp.feast == r {
		wp.feast, r.feast.dirty = nil, true
	}
}

func (t warTold) frame(role int64, came bool) *skillW {
	return (&skillW{}).i64(role).u8(uint8(b2i(came))).f32(t.owner).u32(t.task).f32(1 + t.feast)
}

// warAt is World::IsLeagueWarZone: the zone that is on at a place.
func (n *npcSystem) warAt(world int32, x, z float32) *regionState {
	if w := n.worlds[world]; w != nil {
		for _, r := range w.regions {
			if r.war != nil && r.on && r.g.inside(x, 0, z) {
				return r
			}
		}
	}
	return nil
}

// inWar: the player takes part in the war where he stands
// (IsLeagueWarStateActive): what a death costs does not count.
func (s *Server) inWar(role int64) bool {
	if s.npcs == nil {
		return false
	}
	s.npcs.mu.Lock()
	defer s.npcs.mu.Unlock()
	wp := s.npcs.wars[role]
	return wp != nil && wp.war != nil && wp.war.on
}

// onWar is skillhost frame 0xA1 {i64 role, u8 what, i64 arg, i32 value}: points
// from a skill, or a fighter killed another one (arg; value 1: he had the
// scoring state).
func (s *Server) onWar(r *skillR) {
	role, what, arg, v := r.i64(), r.u8(), r.i64(), r.i32()
	p := s.world.Get(role)
	if r.bad || p == nil || p.info == nil || s.npcs == nil {
		return
	}
	k := warKiller{role: role, name: p.Name, prof: p.Prof, gender: p.Gender, score: v}
	at := s.world.snap(p)
	n := s.npcs
	n.mu.Lock()
	defer n.mu.Unlock()
	zone := n.warAt(at.WorldTid, at.X, at.Z)
	if zone == nil {
		return
	}
	if what == warEvKill {
		o := s.world.Get(arg)
		if o == nil {
			return
		}
		if b := s.world.snap(o); n.warAt(b.WorldTid, b.X, b.Z) != zone {
			return
		}
		k.kills = 1
		s.count("war.kill")
	}
	league := s.world.leagueOf(p)
	if league == 0 {
		return
	}
	n.warOf(role).points[zone.g.id] += k.score
	zone.war.members[role] = league
	zone.war.add(league, k)
	s.count("war.score")
}

// leagueOf is the guild of a player.
func (w *World) leagueOf(p *Player) int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if p.info == nil {
		return 0
	}
	return p.info.LeagueId
}

// ---- the beat ----

// warBeat is the heartbeat of the zones, the banquets and LeagueActivity of
// every player.
func (s *Server) warBeat(people map[int64]npcAIPlayer) {
	bonus := map[int64]float32{}
	for role, p := range people {
		if p.league != 0 && s.mapOwner(s.landOf(p.world)) == p.league {
			bonus[role] = mapOwnerBonus
		}
	}
	n := s.npcs
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, w := range n.worlds {
		for _, r := range w.regions {
			if !r.on {
				continue
			}
			if r.war != nil {
				n.warZoneBeat(r)
			}
			if r.feast != nil {
				n.feastBeat(r)
			}
			if r.camp != nil {
				n.campBeat(w, r)
			}
		}
	}
	for role := range n.wars {
		if _, ok := people[role]; !ok {
			delete(n.wars, role)
		}
	}
	now, c := n.now(), n.warConf()
	war := leagueTime(now, c.start, c.end)
	feast := leagueTime(now, c.feastTime[0][0], c.feastTime[0][1]) || leagueTime(now, c.feastTime[1][0], c.feastTime[1][1])
	for role, p := range people {
		n.warPlayerBeat(role, p, bonus[role], war, feast)
	}
}

func (n *npcSystem) warZoneBeat(r *regionState) {
	z := r.war
	if z.beat%5 == 0 && z.dirty {
		z.dirty, z.last = false, z.topPacket()
		n.warTell(z.last, n.warWho(r, 0)...)
	}
	if z.beat%2 == 0 {
		for id := range z.changed {
			n.warTell(newPkt(s2cWarSelf).i64(id).i32(z.score[id]), n.warWho(r, id)...)
		}
		clear(z.changed)
	}
	if z.beat%20 == 0 {
		for id := range z.stale {
			z.lists[id] = z.killerPacket(id)
		}
		clear(z.stale)
	}
	z.beat++
}

// warOpen: a war he took part in has not ended yet; its result still shows his
// points, also when he has left the place. Caller holds n.mu.
func (n *npcSystem) warOpen(world int32, role int64) bool {
	for _, r := range n.world(world).regions {
		if r.on && r.war != nil && r.war.members[role] != 0 {
			return true
		}
	}
	return false
}

// warPlayerBeat: the counter starts with the login, so the quests come at any
// moment of the war.
func (n *npcSystem) warPlayerBeat(role int64, p npcAIPlayer, bonus float32, war, feast bool) {
	wp, c := n.warOf(role), n.warConf()
	fights := p.mode&modeWarFight != 0
	if fights && (p.league == 0 || wp.league != 0 && wp.league != p.league) { // OnLeagueChange
		n.warClean(role, wp)
		fights = false
	}
	wp.league = p.league
	if wp.beat%warCleanBeat == 0 {
		if !war && fights && (wp.war == nil || !wp.war.on) && !n.warOpen(p.world, role) {
			n.warClean(role, wp)
		}
		if !feast {
			wp.feast, wp.feastExp = nil, 0
		}
	}
	quest := func(id uint32) {
		if id == 0 {
			return
		}
		n.act(func(s *Server) {
			if p := s.world.Get(role); p != nil {
				s.taskEvent(p, tevCheckDeliver, (&skillW{}).u32(id).i64(0).b)
				s.count("war.quest")
			}
		})
	}
	told := warTold{owner: bonus}
	if f := wp.feast; f != nil && f.on && f.feast.owner == p.league {
		told.task, told.feast = c.feastTask, f.feast.factor(c)-1
	}
	if told != wp.sent {
		wp.sent = told
		n.act(func(s *Server) {
			if s.combat != nil {
				s.combat.link.send(0x2B, told.frame(role, false))
			}
		})
	}
	if wp.beat > 0 && wp.beat%c.every == 0 && wp.war != nil && wp.war.on {
		quest(c.task)
	}
	if wp.beat > 0 && wp.beat%c.feastEvery == 0 && told.task != 0 {
		quest(told.task)
	}
	wp.beat++
}

// warForget: skillhost has the player anew, without the bonus.
func (n *npcSystem) warForget(role int64) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if wp := n.wars[role]; wp != nil {
		wp.sent = warTold{}
	}
}

// warExp: OnReceiveTaskExp, the sums the client shows.
func (s *Server) warExp(role int64, task uint32, exp int64) {
	n := s.npcs
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	wp, c := n.wars[role], n.warConf()
	switch {
	case wp == nil || task == 0:
	case task == c.task && wp.war != nil:
		wp.exp += exp
	case task == c.feastTask && wp.feast != nil:
		wp.feastExp += exp
	}
}

// ---- the owner of a map ----

// landOf is World::GetInstanceMapTID: the map a dungeon belongs to; an island of
// the purgatory is its own, the other maps are none.
func (s *Server) landOf(world int32) int32 {
	if inst := s.instOfKey(world); inst != nil {
		return inst.t.land
	}
	switch world {
	case 9, 52, 53:
		return world
	}
	return 0
}

// mapBonus is what the guild of a player gives him where he is.
func (s *Server) mapBonus(p *Player) float32 {
	if l := s.world.leagueOf(p); l != 0 && s.mapOwner(s.landOf(s.world.snap(p).WorldTid)) == l {
		return mapOwnerBonus
	}
	return 0
}

// userData is Game::SetUserData: a value all lines share; ctrl keeps it.
func (s *Server) userData(key int32, v []byte) { s.commonData(key, cdTypeRaw, v) }

const (
	cdOpSet   = 2
	cdTypeInt = 1
	cdTypeRaw = 5
)

func (s *Server) commonData(key int32, typ uint8, v []byte) {
	w := (&skillW{}).u32(1).i32(key).i32(cdOpSet).u32(uint32(len(v))).u8(typ).raw(v)
	m := &uproto.CommonDataSync{Data: w.b}
	s.onCommonData(m) // ctrl tells the other lines only
	if s.ctrl != nil {
		_ = s.ctrl.send(uproto.TypeCommonDataSync, m)
	}
}

// ---- C2S ----

func (s *Server) handleWarCmd(p *Player, name string, data []byte) bool {
	if s.npcs == nil {
		return false
	}
	switch name {
	case "get_league_killer_top_list": // {i64 guild}
		if len(data) >= 10 {
			s.warKillers(p, int64(le32(data, 2))|int64(le32(data, 6))<<32)
		}
	case "get_leaguewar_map_list": // the client asks ctrl
		s.warMaps(p)
	case "league_banquet_donate":
		s.feastDonate(p)
	default:
		return false
	}
	return true
}

// warKillers is PlayerImpl::GetLeagueKillerTopList: only for who stands in a zone.
func (s *Server) warKillers(p *Player, league int64) {
	at := s.world.snap(p)
	n := s.npcs
	n.mu.Lock()
	r := n.warAt(at.WorldTid, at.X, at.Z)
	var b []byte
	if r != nil {
		if b = r.war.lists[league]; b == nil {
			b = newPkt(s2cWarKillers).i64(league).u32(0).b
		}
	}
	n.mu.Unlock()
	if b != nil {
		s.invSend(p, &pktW{b: b})
	}
}

func (s *Server) warMaps(p *Player) {
	n := s.npcs
	var l []int32
	n.mu.Lock()
	for tid, w := range n.worlds {
		if slices.ContainsFunc(w.regions, func(r *regionState) bool { return r.war != nil && r.on }) {
			l = append(l, tid)
		}
	}
	n.mu.Unlock()
	slices.Sort(l)
	w := newPkt(173).u16(uint16(len(l)))
	for _, tid := range l {
		w.i32(tid)
	}
	s.invSend(p, w)
}
