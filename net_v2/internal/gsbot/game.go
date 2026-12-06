package gsbot

import (
	"fmt"
	"sync"

	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// game.go (2026-12-06, net_v2 section 4): game actions on top of Send and a
// small world model fed from gs commands (self info, objects around, moves,
// inventory), so scripts and tests can check what gs answers.

// Object is something gs showed around the bot.
type Object struct {
	ID      int64
	TID     uint32 // NPC / matter template, 0 for players
	Kind    string // "npc", "player", "matter"
	X, Y, Z float32
	Level   int64
}

// Self is what gs told about the bot's own role.
type Self struct {
	ID      int64
	X, Y, Z float32
	Level   int64
	Prof    int64
	Known   bool
}

// State is the bot's view of the world; read it with Snapshot.
type State struct {
	mu        sync.Mutex
	self      Self
	objects   map[int64]*Object
	inventory map[int64][]byte // location -> raw content of self_inventory_data
	counts    map[string]int   // S2C command name -> times seen
	chats     []string
}

func newState() *State {
	return &State{objects: map[int64]*Object{}, inventory: map[int64][]byte{}, counts: map[string]int{}}
}

// StateSnapshot is a copy of State.
type StateSnapshot struct {
	Self      Self
	Objects   []Object
	Inventory map[int64]int // location -> content bytes
	Counts    map[string]int
	Chats     []string
}

// Track makes Run keep b.State up to date; next is still called for every command.
func (b *Bot) Track() *State {
	if b.state == nil {
		b.state = newState()
	}
	next := b.OnS2C
	b.OnS2C = func(m *gsproto.Msg) {
		b.state.apply(m)
		if next != nil {
			next(m)
		}
	}
	prevFrame := b.OnFrame
	b.OnFrame = func(typeID uint32, payload []byte) {
		b.state.applyFrame(typeID, payload)
		if prevFrame != nil {
			prevFrame(typeID, payload)
		}
	}
	return b.state
}

// Snapshot copies the state.
func (s *State) Snapshot() StateSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := StateSnapshot{Self: s.self, Inventory: map[int64]int{}, Counts: map[string]int{}, Chats: append([]string(nil), s.chats...)}
	for _, o := range s.objects {
		out.Objects = append(out.Objects, *o)
	}
	for k, v := range s.inventory {
		out.Inventory[k] = len(v)
	}
	for k, v := range s.counts {
		out.Counts[k] = v
	}
	return out
}

func f32(o gsproto.Obj, name string) float32 {
	v, ok := o.Get(name)
	if !ok {
		return 0
	}
	switch x := v.(type) {
	case float32:
		return x
	case float64:
		return float32(x)
	}
	if n, ok := o.Int(name); ok {
		return float32(n)
	}
	return 0
}

func (s *State) apply(m *gsproto.Msg) {
	if m == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[m.Name]++
	f := m.Fields
	switch m.Name {
	case "self_info":
		s.self.Known = true
		if id, ok := f.Int("cid"); ok {
			s.self.ID = id
		}
		s.self.X, s.self.Y, s.self.Z = f32(f, "x"), f32(f, "y"), f32(f, "z")
		s.self.Level, _ = f.Int("level")
		s.self.Prof, _ = f.Int("prof")
	case "self_info_00": // level / hp / mp only
		if lvl, ok := f.Int("level"); ok {
			s.self.Level = lvl
		}
	case "object_notify_pos":
		s.self.X, s.self.Y, s.self.Z = f32(f, "x"), f32(f, "y"), f32(f, "z")
	case "npc_enter_world", "npc_enter_slice", "npc_info_00":
		id, _ := f.Int("nid")
		tid, _ := f.Int("tid")
		lvl, _ := f.Int("level")
		s.objects[id] = &Object{ID: id, TID: uint32(tid), Kind: "npc", X: f32(f, "x"), Y: f32(f, "y"), Z: f32(f, "z"), Level: lvl}
	case "player_enter_world", "player_enter_slice", "player_info_00":
		id, _ := f.Int("cid")
		lvl, _ := f.Int("level")
		if id != 0 && id != s.self.ID {
			s.objects[id] = &Object{ID: id, Kind: "player", X: f32(f, "x"), Y: f32(f, "y"), Z: f32(f, "z"), Level: lvl}
		}
	case "matter_enter_world":
		id, _ := f.Int("mid")
		if id == 0 {
			id, _ = f.Int("id")
		}
		tid, _ := f.Int("tid")
		s.objects[id] = &Object{ID: id, TID: uint32(tid), Kind: "matter", X: f32(f, "x"), Y: f32(f, "y"), Z: f32(f, "z")}
	case "object_move", "object_stop_move":
		id, ok := f.Int("id")
		if !ok {
			id, _ = f.Int("idObj")
		}
		if o := s.objects[id]; o != nil {
			o.X, o.Y, o.Z = f32(f, "x"), f32(f, "y"), f32(f, "z")
		} else if id == s.self.ID {
			s.self.X, s.self.Y, s.self.Z = f32(f, "x"), f32(f, "y"), f32(f, "z")
		}
	case "object_leave_slice", "object_leave_world", "object_disappear", "object_is_invalid":
		if id, ok := f.Int("id"); ok {
			delete(s.objects, id)
		}
	case "self_inventory_data", "self_inventory_detail_data":
		loc, _ := f.Int("location")
		if v, ok := f.Get("content"); ok {
			switch c := v.(type) {
			case gsproto.Hex:
				s.inventory[loc] = append([]byte(nil), c...)
			case []byte:
				s.inventory[loc] = append([]byte(nil), c...)
			}
		} else {
			s.inventory[loc] = nil
		}
	}
}

func (s *State) applyFrame(typeID uint32, payload []byte) {
	if typeID != uproto.TypeChatBroadCast && typeID != uproto.TypeWorldChat {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[fmt.Sprintf("frame_%d", typeID)]++
	if len(s.chats) < 200 {
		s.chats = append(s.chats, fmt.Sprintf("%d:%d bytes", typeID, len(payload)))
	}
}

// --- actions (C2S layouts from gs_spec.json) ---

// Move sends player_move to (x, y, z) in world worldTid (use_time ms, speed in cm/s as the client).
func (b *Bot) Move(x, y, z float32, worldTid int32, useTime, speed uint16, faceDir uint8) error {
	return b.Send("player_move", map[string]any{"info": map[string]any{
		"pos_x": x, "pos_y": y, "pos_z": z, "world_tid": worldTid,
		"flags": 0, "use_time": useTime, "speed": speed, "face_dir": faceDir,
	}})
}

// SelectTarget selects an object.
func (b *Bot) SelectTarget(id int64) error { return b.Send("select_target", map[string]any{"id": id}) }

// Hello greets an NPC (opens its services).
func (b *Bot) Hello(npcID int64) error { return b.Send("service_hello", map[string]any{"id": npcID}) }

// CastSkill casts a skill on a target at the bot's position.
func (b *Bot) CastSkill(skillID uint16, target int64, x, y, z float32) error {
	return b.Send("cast_skill", map[string]any{
		"skill_id": skillID, "target_id": target, "pos_x": x, "pos_y": y, "pos_z": z,
		"dir_x": 0, "dir_y": 0, "dir_z": 1, "param": 0,
	})
}

// Pickup picks up a matter (dropped item).
func (b *Bot) Pickup(matterID int64, tid uint16) error {
	return b.Send("pickup_matter", map[string]any{"mid": matterID, "tid": tid})
}

// GetInventory asks for one bag (0 normal, 1 equipment, 2 servant ...).
func (b *Bot) GetInventory(location uint8) error {
	return b.Send("get_inventory_data", map[string]any{"location": location})
}

// SelfProperty asks gs for the role's properties.
func (b *Bot) SelfProperty() error { return b.Send("self_get_property", nil) }

// QueryNPCs asks gs about NPCs by id.
func (b *Bot) QueryNPCs(ids ...int64) error {
	arr := make([]any, len(ids))
	for i, id := range ids {
		arr[i] = id
	}
	return b.Send("query_npc_info", map[string]any{"count": len(ids), "id": arr})
}

// Chat sends a public chat line through the gate (channel 1 world ...; text is
// sent UTF-16LE as the client does).
func (b *Bot) Chat(channel uint8, text string) error {
	return b.SendProto(uproto.TypePublicChat, &uproto.PublicChat{
		Channel: channel, Roleid: b.RoleID, Msg: uproto.EncodeUTF16LE(text),
	})
}

// State returns the tracked world state (Track is called on first use).
func (b *Bot) State() *State {
	if b.state == nil {
		return b.Track()
	}
	return b.state
}
