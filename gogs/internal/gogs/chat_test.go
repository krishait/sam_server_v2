package gogs

import (
	"bytes"
	"encoding/binary"
	"net"
	"sync"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// multicasts reads what the server gives its gate as ChatMultiCast.
func multicasts(t *testing.T, s *Server) func() []uproto.ChatMultiCast {
	t.Helper()
	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
	l := newLink("gate", "", nil, nil)
	l.conn = c1
	l.up.Store(true)
	s.gates = append(s.gates, l)
	var mu sync.Mutex
	var got []uproto.ChatMultiCast
	go func() {
		var buf []byte
		tmp := make([]byte, 65536)
		for {
			n, err := c2.Read(tmp)
			if err != nil {
				return
			}
			buf = append(buf, tmp[:n]...)
			for {
				typ, payload, used, ok, err := gnet.PeekFrame(buf, maxFrame)
				if err != nil || !ok {
					break
				}
				var m uproto.ChatMultiCast
				if typ == uproto.TypeChatMultiCast && m.Decode(gnet.NewReader(append([]byte(nil), payload...))) == nil {
					mu.Lock()
					got = append(got, m)
					mu.Unlock()
				}
				buf = buf[used:]
			}
		}
	}()
	return func() []uproto.ChatMultiCast {
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		out := got
		got = nil
		return out
	}
}

// TestChat: the way of what a player writes, as the gate gives it to the line.
func TestChat(t *testing.T) {
	s := New(DefaultConfig())
	said, frames := multicasts(t, s), ctrlFrames(t, s)
	add := func(id int64, level uint8, world int32, x float32) *Player {
		p := exclusivePlayer(s, id, level, world, x, 0, 0)
		p.UclientSid = uint32(id)
		return p
	}
	a := add(1001, 41, 2, 0)
	add(1002, 41, 2, 5)
	add(1003, 41, 2, 5000)
	low := add(1004, 19, 2, 9000)
	write := func(p *Player, channel uint8, data []byte) {
		w := gnet.NewWriter(64)
		(&uproto.PublicChat{Channel: channel, Emotion: 2, Roleid: p.RoleID, UclientSid: p.UclientSid, Msg: []byte("hi"), Data: data}).Encode(w)
		s.onGateFrame(nil, uproto.TypePublicChat, w.Bytes())
	}

	// on the spot: he himself and the one next to him
	write(a, chatLocal, nil)
	if m := said(); len(m) != 1 || len(m[0].Playerlist) != 2 || m[0].SrcRoleid != a.RoleID || string(m[0].Msg) != "hi" {
		t.Fatalf("said on the spot: %+v", m)
	}
	// team and guild: ctrl knows them
	for _, ch := range []uint8{chatChannelTeam, chatLeague} {
		write(a, ch, []byte{2, 0, 7, 0, 0, 0})
		l := frames(uproto.TypePublicChat)
		var m uproto.PublicChat
		if len(l) != 1 || m.Decode(gnet.NewReader(l[0])) != nil || m.Channel != ch || !bytes.Equal(m.Data, []byte{2, 0, 7, 0, 0, 0}) {
			t.Fatalf("channel %d: %d frames, %+v", ch, len(l), m)
		}
	}
	// the world, with an item: the others get the item, not its slot
	b := s.bagOf(a)
	b.mu.Lock()
	b.inv[invNormal].slots[3] = &invItem{tid: 2096, count: 1, proc: procBind2, expire: 5, data: []byte{9, 8, 7}}
	b.mu.Unlock()
	write(a, chatWorld, []byte{1, 0, invNormal, 3, 0})
	l := frames(uproto.TypeChatBroadCast)
	var m uproto.ChatBroadCast
	if len(l) != 1 || m.Decode(gnet.NewReader(l[0])) != nil || m.Channel != chatWorld || m.SrcRoleid != a.RoleID {
		t.Fatalf("world: %d frames, %+v", len(l), m)
	}
	want := binary.LittleEndian.AppendUint32([]byte{1, 0}, 2096)
	want = append(want, 5, 0, 0, 0, 1, 0, 0, 0, 3, 0, 9, 8, 7)
	if !bytes.Equal(m.Data, want) {
		t.Fatalf("item % x, want % x", m.Data, want)
	}
	// too low a level; all servers without crystals
	write(low, chatWorld, nil)
	write(a, chatCross, nil)
	if l := frames(uproto.TypeChatBroadCast); len(l) != 0 && s.crossChatCost() > 0 {
		t.Fatal("refused messages went out")
	}
	// a private message
	w := gnet.NewWriter(64)
	(&uproto.PrivateChat{SrcRoleid: a.RoleID, DstRoleid: 1003, Msg: []byte("psst")}).Encode(w)
	s.onGateFrame(nil, uproto.TypePrivateChat, w.Bytes())
	if l := frames(uproto.TypePrivateChat); len(l) != 1 {
		t.Fatalf("%d private messages", len(l))
	}
	// an unknown sender, a wrong session
	n := s.Stats()["chat.public"]
	write(&Player{RoleID: 77}, chatLocal, nil)
	write(&Player{RoleID: a.RoleID, UclientSid: 5}, chatLocal, nil)
	if s.Stats()["chat.public"] != n {
		t.Fatal("somebody else's words went out")
	}
}
