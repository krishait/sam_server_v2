package gogs

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// TestLuckyDrawNews: a rare prize of the lucky draw is told to everybody
// (PlayerImpl::DoLuckyDrawBroadCast): ChatBroadCast from "role" 3
// (MSG_LUCKY_DRAW of the client) on the channel 7, data {i32 text, i32 item, i32 kind, name of
// the player with its i32 size, the item}.
func TestLuckyDrawNews(t *testing.T) {
	s, got := growServer(t)
	frames := ctrlFrames(t, s)
	p := growPlayer(s, 1801, 80)
	p.Name = utf16le("Щасливчик")
	s.growEnter(p)
	g := &growBench{t: t, s: s, p: p, got: got}
	texts := map[int32]bool{}
	for _, r := range g.each("LUCKY_DRAW_CONFIG") {
		for o := 0; o+4 <= len(r.Raw); o += 4 {
			texts[i32of(r, o)] = true
		}
	}
	for try := 0; try < 5; try++ {
		for _, fund := range []uint8{1, 2, 5, 8} {
			g.clear()
			p.info.CashTotal = 1000000
			g.quiet("lucky_draw", fund, uint8(1))
			time.Sleep(5 * time.Millisecond)
			for _, b := range frames(uproto.TypeChatBroadCast) {
				var m uproto.ChatBroadCast
				if err := m.Decode(gnet.NewReader(b)); err != nil {
					t.Fatal(err)
				}
				name := p.Name
				if m.SrcRoleid != 3 || m.Channel != 7 || len(m.Data) < 16+len(name) || !texts[int32(le32(m.Data, 0))] {
					t.Fatalf("message %+v", m)
				}
				if !bytes.Equal(m.Data[12:16+len(name)], append(binary.LittleEndian.AppendUint32(nil, uint32(len(name))), name...)) {
					t.Fatalf("name % x", m.Data[12:])
				}
				if s.tmpl(int32(le32(m.Data, 4))) == nil {
					t.Fatalf("no item %d", le32(m.Data, 4))
				}
				t.Logf("try %d fund %d: channel %d text %d item %d kind %d, %d bytes: % x", try, fund, m.Channel, le32(m.Data, 0), le32(m.Data, 4), le32(m.Data, 8), len(m.Data), m.Data[12:min(len(m.Data), 50)])
				return
			}
		}
	}
	t.Fatal("no news of a prize")
}
