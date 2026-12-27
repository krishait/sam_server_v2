package gogs

// Mounts: getting on and off (C2S player_mount 110).
//
// Original gs (player.cpp, player_misc.cpp):
//   - The role keeps PlayerMount in RoleDetail.MountData (PlayerMount::Save,
//     raw_wrapper, little endian): i32 version (1), i32 current mount, i32
//     switch mount, i16 count, count x {i32 id, i32 level, i32 blessing,
//     8 x i8 sublevels}, i16 count, count x {i32 id, i64 time} (time-limited).
//   - Entering the world, PlayerImpl::TryDoMount rides the saved current
//     mount again (DoMount(current, 1, false)).
//   - PlayerController::CommandHandler player_mount -> DoMount(tid, oper, true):
//     oper 0 gets off (BuffMan::RemoveBuff of the MountBuff), 1 gets on (tid 0
//     = the switch mount; PlayerMount::CanMount: an owned mount), 2 only sets
//     the switch mount (SetSwitchMount + SendAllMountInfo).
//   - MountBuff::OnAttach -> ActiveMountState(id, level, false, 1, active):
//     object state 0x2000, riding id/level/type 1 and Dispatcher::
//     player_mounting(id, level, 1, active) to the player and everyone around.
//     MountBuff::OnDetach -> DeactiveMountState: player_mounting(0, 0, 0, active).
//   - Object info (self_info / player_info infoState) carries state 0x2000 with
//     ridingLvl, idRiding, ridingType.
//
// The mount speed: mount_speed.go.

import (
	"encoding/binary"
	"encoding/xml"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"samnet/internal/gamedata"
	"samnet/internal/gsproto"
)

const stateRiding = 0x2000 // object state: on a mount

type mountItem struct {
	id       int32
	level    int32
	blessing int32
	star     [8]byte
}

type mountTimed struct {
	id     int32
	expire int64
}

type mountData struct {
	ok      bool
	current int32
	switch_ int32
	items   []mountItem
	timed   []mountTimed
}

// parseMountData reads PlayerMount::Save; ok false when it does not fit.
func parseMountData(b []byte) mountData {
	var d mountData
	off := 0
	i32 := func() (int32, bool) {
		if off+4 > len(b) {
			return 0, false
		}
		v := int32(binary.LittleEndian.Uint32(b[off:]))
		off += 4
		return v, true
	}
	i16 := func() (int, bool) {
		if off+2 > len(b) {
			return 0, false
		}
		v := int(int16(binary.LittleEndian.Uint16(b[off:])))
		off += 2
		return v, true
	}
	ver, ok := i32()
	if !ok || ver != 1 {
		return d
	}
	if d.current, ok = i32(); !ok {
		return d
	}
	if d.switch_, ok = i32(); !ok {
		return d
	}
	n, ok := i16()
	if !ok || n < 0 {
		return d
	}
	for i := 0; i < n; i++ {
		id, ok1 := i32()
		lvl, ok2 := i32()
		bless, ok3 := i32()
		if !ok1 || !ok2 || !ok3 || off+8 > len(b) {
			return d
		}
		var star [8]byte
		copy(star[:], b[off:off+8])
		off += 8 // sublevels
		d.items = append(d.items, mountItem{id: id, level: lvl, blessing: bless, star: star})
	}
	if n, ok = i16(); ok && n > 0 {
		for i := 0; i < n && off+12 <= len(b); i++ {
			id, _ := i32()
			exp := int64(binary.LittleEndian.Uint64(b[off:]))
			off += 8
			d.timed = append(d.timed, mountTimed{id: id, expire: exp})
		}
	}
	d.ok = true
	return d
}

// levelAt returns the level of an owned mount at unix time now; ok false if
// the role does not have it or a time-limited mount has expired.
func (d *mountData) levelAt(tid int32, now int64) (int32, bool) {
	for _, it := range d.items {
		if it.id == tid {
			return it.level, true
		}
	}
	for _, t := range d.timed {
		if t.id == tid && (t.expire == 0 || t.expire > now) {
			return 0, true
		}
	}
	return 0, false
}

// level of an owned mount; ok false if the role does not have it or it expired.
func (d *mountData) level(tid int32) (int32, bool) {
	return d.levelAt(tid, time.Now().Unix())
}

type mountState struct {
	data  mountData
	id    int32 // riding now (0 = on foot)
	level int32
	cur   []byte // last properties from skillhost (mount_speed.go)
}

type mountTable struct {
	mu         sync.Mutex
	m          map[int64]*mountState
	forbidOnce sync.Once
	forbid     map[int32]bool // worlds with forbidride="1" in InstanceInfoConfig.xml
}

// forbidRide reports whether mounts are forbidden in worldTid.
func (s *Server) forbidRide(worldTid int32) bool {
	t := &s.mounts
	t.forbidOnce.Do(func() {
		if s.cfg.GSConf == "" {
			return
		}
		conf, err := gamedata.LoadConf(s.cfg.GSConf)
		if err != nil {
			log.Printf("gogs: forbidride config: %v", err)
			return
		}
		m, err := loadForbidRide(instanceXMLPath(s.cfg, conf.Get("Script", "scene_xml_cfg")))
		if err != nil {
			log.Printf("gogs: forbidride xml: %v", err)
			return
		}
		t.forbid = m
	})
	return t.forbid[worldTid]
}

// loadForbidRide reads <Instance id="..." forbidride="1"> from InstanceInfoConfig.xml.
func loadForbidRide(path string) (map[int32]bool, error) {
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
	out := map[int32]bool{}
	d := xml.NewDecoder(strings.NewReader(string(b)))
	d.Strict = false
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		e, ok := tok.(xml.StartElement)
		if !ok || e.Name.Local != "Instance" {
			continue
		}
		id, forbid := 0, false
		for _, a := range e.Attr {
			switch a.Name.Local {
			case "id":
				id, _ = strconv.Atoi(strings.TrimSpace(a.Value))
			case "forbidride":
				v, _ := strconv.Atoi(strings.TrimSpace(a.Value))
				forbid = v != 0
			}
		}
		if id > 0 && forbid {
			out[int32(id)] = true
		}
	}
}

// mountOf returns the role's mount state, made from MountData the first time
// (TryDoMount: the saved current mount is ridden again).
func (s *Server) mountOf(p *Player) *mountState {
	t := &s.mounts
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[int64]*mountState{}
	}
	if m := t.m[p.RoleID]; m != nil {
		return m
	}
	m := &mountState{}
	if p.info != nil {
		m.data = parseMountData(s.detailOf(p).MountData)
	}
	if m.data.current != 0 && !s.forbidRide(s.mapTid(s.world.snap(p).WorldTid)) {
		if lvl, ok := m.data.level(m.data.current); ok {
			m.id, m.level = m.data.current, lvl
		}
	}
	if !p.left() {
		t.m[p.RoleID] = m
	}
	return m
}

func (s *Server) mountLeave(roleID int64) {
	s.mounts.mu.Lock()
	delete(s.mounts.m, roleID)
	s.mounts.mu.Unlock()
}

// riding returns the mount the role rides now (0 = none).
func (s *Server) riding(p *Player) (id, level int32) {
	m := s.mountOf(p)
	s.mounts.mu.Lock()
	defer s.mounts.mu.Unlock()
	return m.id, m.level
}

// addMountState adds state 0x2000 and the riding fields to an infoState map.
func (s *Server) addMountState(p *Player, st map[string]any) map[string]any {
	id, lvl := s.riding(p)
	if id == 0 {
		return st
	}
	v, _ := st["state"].(uint64)
	st["state"] = v | stateRiding
	st["ridingLvl"], st["idRiding"], st["ridingType"] = int8(lvl), id, int8(1)
	return st
}

// otherState is infoState in player_info for the others.
func (s *Server) otherState(p *Player) map[string]any {
	return s.addAppearState(p, map[string]any{"state": uint64(0)})
}

// handleMountCmd takes player_mount; false = not a mount command.
func (s *Server) handleMountCmd(p *Player, name string, f gsproto.Obj) bool {
	if name != "player_mount" {
		return false
	}
	tid, _ := f.Int("mount_tid")
	oper, _ := f.Int("oper")
	m := s.mountOf(p)
	dead := s.isDead(p)
	forbid := s.shapeForbidsMount(p.RoleID)
	fighting := s.fighting(p)
	flying := s.flightOf(p.RoleID) != nil
	worldForbid := s.forbidRide(s.mapTid(s.world.snap(p).WorldTid))
	bound := s.bindOf(p.RoleID).typ
	if oper == 1 && (bound != 0 || s.cruising(p.RoleID)) { // PlayerImpl::DoMount: not in a hug, on a shared mount, in a parade
		s.count("mount.refused")
		s.errMsg(p, errMountBound)
		return true
	}
	s.mounts.mu.Lock()
	var send, sendInfo bool
	var id, lvl, curID, swID int32
	var items []mountItem
	switch oper {
	case 0: // get off
		if m.id != 0 {
			m.id, m.level = 0, 0
			send = true
		}
	case 1: // get on
		t := int32(tid)
		if t == 0 {
			t = m.data.switch_
		}
		// PlayerImpl::IsForbidMount: not in a shape of type 1 (shape.go), combat, flight, or forbidride world
		if l, ok := m.data.level(t); ok && t != 0 && !dead && !forbid && !fighting && !flying && !worldForbid {
			m.id, m.level = t, l
			id, lvl, send = t, l, true
		}
	case 2: // switch mount
		if _, ok := m.data.level(int32(tid)); ok || tid == 0 {
			m.data.switch_ = int32(tid)
			curID, swID = m.id, m.data.switch_
			items = append([]mountItem(nil), m.data.items...)
			sendInfo = true
		}
	}
	s.mounts.mu.Unlock()
	s.count("mount." + map[bool]string{true: "ok", false: "refused"}[send || sendInfo])
	if send {
		if id == 0 && bound == bindOwner {
			s.bindLeave(p) // bind.go: his guests get off too
		}
		s.sendMounting(p, id, lvl)
	}
	if sendInfo {
		s.sendMountInfo(p, curID, swID, items)
	}
	return true
}

// sendMountInfo sends S2C mount_info (225) after changing the switch mount.
func (s *Server) sendMountInfo(p *Player, curID, swID int32, items []mountItem) {
	attrs := make([]any, len(items))
	for i, it := range items {
		star := it.star
		attrs[i] = map[string]any{
			"mountID":    it.id,
			"mountLevel": uint8(it.level),
			"mountStar":  star[:],
			"bless":      it.blessing,
		}
	}
	s.sendCmd(p, "mount_info", map[string]any{
		"tid":        curID,
		"switch_tid": swID,
		"readnext":   uint8(0),
		"num":        int16(len(items)),
		"attrs":      attrs,
	})
}

// sendMounting: player_mounting to the player and everyone around, then the
// properties with or without the mount speed.
func (s *Server) sendMounting(p *Player, id, lvl int32) {
	var typ int8
	if id != 0 {
		typ = 1
	}
	pkt := map[string]any{"tid": p.RoleID, "mountID": id, "level": uint8(lvl), "type": uint8(typ), "active": uint8(1)}
	s.sendCmd(p, "player_mounting", pkt)
	for _, o := range s.world.watchers(p) {
		s.sendCmd(o, "player_mounting", pkt)
	}
	s.mountResendProps(p) // mount_speed.go
}

// mountOff gets the player off its mount (gs BuffMan::RemoveBuff of the
// MountBuff, id 3), as a transformation from skills and a fight do.
func (s *Server) mountOff(p *Player) {
	m := s.mountOf(p)
	s.mounts.mu.Lock()
	was := m.id != 0
	m.id, m.level = 0, 0
	s.mounts.mu.Unlock()
	if was {
		if s.bindOf(p.RoleID).typ == bindOwner {
			s.bindLeave(p)
		}
		s.count("mount.off")
		s.sendMounting(p, 0, 0)
	}
}

func (s *Server) isDead(p *Player) bool {
	if s.combat == nil {
		return false
	}
	a, ok := s.combat.actor(p.RoleID)
	return ok && a.dead
}

// expireTimedMounts checks timed mounts when growthhost is disabled and sends
// system mail 6989 (mailMountExpired) with the mount tid as the title param.
func (s *Server) expireTimedMounts(p *Player, nowUnix int64) {
	m := s.mountOf(p)
	var expired []int32
	dismount := false
	s.mounts.mu.Lock()
	for i := range m.data.timed {
		t := &m.data.timed[i]
		if t.expire > 0 && t.expire <= nowUnix {
			t.expire = 0
			expired = append(expired, t.id)
			if m.id == t.id {
				m.id, m.level = 0, 0
				dismount = true
			}
		}
	}
	s.mounts.mu.Unlock()
	if dismount {
		if s.bindOf(p.RoleID).typ == bindOwner {
			s.bindLeave(p)
		}
		s.sendMounting(p, 0, 0)
	}
	for _, tid := range expired {
		_ = s.sendSysMail(sysMail{role: p.RoleID, tid: mailMountExpired, title: strconv.Itoa(int(tid))})
	}
}

// mountSave writes the current mount into MountData for PutRole (offset 4,
// PlayerMount::_current_mount), so the C++ lines ride it again.
func (s *Server) mountSave(p *Player, b []byte) []byte {
	s.mounts.mu.Lock()
	defer s.mounts.mu.Unlock()
	m := s.mounts.m[p.RoleID]
	if m == nil || !m.data.ok || len(b) < 12 {
		return b
	}
	out := append([]byte(nil), b...)
	binary.LittleEndian.PutUint32(out[4:], uint32(m.id))
	binary.LittleEndian.PutUint32(out[8:], uint32(m.data.switch_))
	return out
}
