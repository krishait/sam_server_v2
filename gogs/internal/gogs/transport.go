package gogs

import (
	"log"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// transport.go: moving between locations (worlds) on this line, like the
// C++ gs PlayerImpl::Transport for C2S transport {target_world_tid,
// transpoint_id} (world map dialog and auto move to another location):
//
//  1. the landing point = XMLConfigMan::GetTransPoints(world, id), exact id,
//     from InstanceInfoConfig.xml (gs.conf [Script] scene_xml_cfg);
//  2. pos = point + dir_to_vector3(Rand(0, 255)) * radius, y + 0.05;
//  3. the world template (gs.conf World_* type) must be 1 (general world);
//  4. LongJump: the gs finds the general world on its own line and does
//     World::PlaneSwitch; the client gets object_notify_pos with the new
//     world as inst_id and loads its scene. The height of the point is not
//     used: SwitchPlayerFrom and LongJump put the player on the floor there
//     (World::PlayerGetValidPos). The points of the XML are flat circles, on a
//     slope half of the circle is in the ground and the client gets stuck.
//
// Any failure answers transport_re 0x17, success transport_re 0. gogs hosts
// every type 1 world of gs.conf, so it never asks ctrl for another line.

const (
	transportFail  = 0x17
	transportLiftY = 0.05 // gs constant at 0xaedda4
	notifyTeleport = 1    // object_notify_pos reason TELEPORT
)

type transportSys struct {
	mu     sync.Mutex
	types  map[int32]int // world tid -> gs.conf World_* type
	points map[int32][]gamedata.TransPoint
	rnd    *rand.Rand
}

// newTransport reads gs.conf and InstanceInfoConfig.xml; nil when gs_conf
// is not set or the files are missing (transport is then refused).
func newTransport(cfg Config) *transportSys {
	if cfg.GSConf == "" {
		return nil
	}
	t, err := loadTransport(cfg)
	if err != nil {
		log.Printf("gogs: transport between locations off: %v", err)
		return nil
	}
	return t
}

func loadTransport(cfg Config) (*transportSys, error) {
	conf, err := gamedata.LoadConf(cfg.GSConf)
	if err != nil {
		return nil, err
	}
	t := &transportSys{types: map[int32]int{}, rnd: rand.New(rand.NewSource(rand.Int63()))}
	for _, sec := range conf.Order {
		if !strings.HasPrefix(strings.ToLower(sec), "world_") {
			continue
		}
		for _, tid := range confWorlds(conf, sec) {
			t.types[tid] = conf.Int(sec, "type", 0)
		}
	}
	path := instanceXMLPath(cfg, conf.Get("Script", "scene_xml_cfg"))
	if t.points, err = gamedata.LoadTransPoints(path); err != nil {
		return nil, err
	}
	n := 0
	for _, v := range t.points {
		n += len(v)
	}
	log.Printf("gogs: transport: %d worlds in gs.conf, %d landing points in %s", len(t.types), n, path)
	return t, nil
}

// instanceXMLPath finds InstanceInfoConfig.xml: scene_xml_cfg relative to
// gs.conf (game/config is a link to ../config on the server), else in
// gs_data_root, else ../config next to gs.conf.
func instanceXMLPath(cfg Config, scene string) string {
	dir := filepath.Dir(cfg.GSConf)
	var tries []string
	if scene != "" {
		if filepath.IsAbs(scene) {
			tries = append(tries, scene)
		} else {
			tries = append(tries, filepath.Join(dir, scene))
		}
	}
	base := "InstanceInfoConfig.xml"
	if scene != "" {
		base = filepath.Base(scene)
	}
	if cfg.GSDataRoot != "" {
		tries = append(tries, filepath.Join(cfg.GSDataRoot, base))
	}
	tries = append(tries, filepath.Join(dir, "..", "config", base))
	for _, p := range tries {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() > 0 {
			return p
		}
	}
	return tries[0]
}

// target works out the landing position; ok = false is transport_re 0x17.
func (t *transportSys) target(world, id int32) (x, y, z float32, ok bool) {
	if t == nil || world <= 0 {
		return 0, 0, 0, false
	}
	tp, found := gamedata.FindTransPoint(t.points, world, id)
	if !found || t.types[world] != 1 {
		return 0, 0, 0, false
	}
	t.mu.Lock()
	b := t.rnd.Intn(256)
	t.mu.Unlock()
	a := float64(b) * math.Pi / 128 // dir_to_vector3: the inverse of dirByte
	x = tp.X + float32(math.Cos(a))*tp.Radius
	z = tp.Z + float32(math.Sin(a))*tp.Radius
	return x, tp.Y + transportLiftY, z, true
}

// handleTransport is C2S transport.
func (s *Server) handleTransport(p *Player, f gsproto.Obj) {
	world, _ := f.Int("target_world_tid")
	id, _ := f.Int("transpoint_id")
	x, y, z, ok := s.trans.target(int32(world), int32(id))
	if s.cmazeHeld(p) { // chaosmaze.go
		return
	}
	home, _ := s.homeOf(p.RoleID)                                    // home_world.go: HomePlayerImpl::LongJump
	if s.instOfKey(s.world.snap(p).WorldTid) != nil && home == nil { // instance.go: InstancePlayerImpl::LongJump
		ok = false
	}
	if ok && !s.homeOpen(int32(world)) { // home.go
		s.count("transport.refused")
		s.errMsg(p, errHomeWorld)
		return
	}
	if ok && s.homeJump(p, place{int32(world), x, y, z, 0}) {
		s.count("transport.ok")
		s.sendCmd(p, "transport_re", map[string]any{"ret": 0})
		return
	}
	if ok && homeMap(int32(world)) && s.cfg.LineID != homeLine {
		s.count("transport.ok")
		s.sendCmd(p, "transport_re", map[string]any{"ret": 0})
		s.homeAsk(uproto.TypePlayerChangeWorld, &uproto.PlayerChangeWorld{Roleid: p.RoleID, DstLineID: homeLine, WorldTid: int32(world),
			WorldPos: uproto.UCoordinate{X: x, Y: y, Z: z}})
		return
	}
	if !ok {
		log.Printf("gogs: role %d transport to world %d point %d refused", p.RoleID, world, id)
		s.count("transport.refused")
		s.sendCmd(p, "transport_re", map[string]any{"ret": transportFail})
		return
	}
	was := s.world.snap(p).WorldTid
	s.validPos(int32(world), x, y, z, func(y float32) { // exclusive.go
		if s.world.Get(p.RoleID) != p || s.world.snap(p).WorldTid != was {
			return // he left meanwhile
		}
		s.transported(p, int32(world), int32(id), x, y, z)
	})
}

func (s *Server) transported(p *Player, world, id int32, x, y, z float32) {
	old := s.world.snap(p)
	d := s.world.move(p, world, x, y, z, old.Dir)
	log.Printf("gogs: role %d transport world %d -> %d point %d (%.1f, %.1f, %.1f)", p.RoleID, old.WorldTid, world, id, x, y, z)
	s.count("transport.ok")
	s.sendCmd(p, "transport_re", map[string]any{"ret": 0})
	s.sendCmd(p, "object_notify_pos", map[string]any{"x": x, "y": y, "z": z, "dir": old.Dir,
		"inst_id": world, "reason": notifyTeleport})
	s.applyDiff(p, d, nil)
	if old.WorldTid != world {
		s.npcs.forget(p.RoleID) // the client dropped every object with the old scene
	}
	s.refreshNPCs(p)
	s.combatMoved(p)
	if old.WorldTid != world {
		s.regionBeat()
		s.npcFlush()
	}
}
