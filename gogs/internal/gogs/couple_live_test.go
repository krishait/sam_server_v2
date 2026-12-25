package gogs

import (
	"encoding/binary"
	"os"
	"slices"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsbot"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// TestCoupleLive goes the whole way with ctrl, the DB and a gate: engagement,
// the choice of a wedding and a better one, an invitation, the marriage with
// its quest and clothes, the jump to the other one, a new login, the divorce.
func TestCoupleLive(t *testing.T) {
	gh := os.Getenv("GOGS_GROWTHHOST")
	if gh == "" {
		t.Skip("GOGS_GROWTHHOST not set")
	}
	base := platformLine(t)
	st, detail := platformStore(t)
	const he, she = int64(65537), int64(65538)
	platformRole(t, st, detail, "bot1", he, "Alpha")
	platformRole(t, st, detail, "bot2", she, "Beta")
	for _, id := range []int64{he, she} {
		detail(id, func(d *uproto.RoleDetail) {
			d.WorldTid, d.Posx, d.Posy, d.Posz = 4, -39.3, 14.62, 206.3
		})
	}
	if err := st.WriteTx(func(tx *store.Tx) error {
		var acc uproto.Account
		var rb uproto.RoleBase
		raw, _, _ := tx.Get("account", uproto.KeyOctets([]byte("bot1")))
		_ = acc.Decode(gnet.NewReader(raw))
		acc.CashAdd = 10000
		raw, _, _ = tx.Get("base", uproto.KeyI64(he))
		_ = rb.Decode(gnet.NewReader(raw))
		rb.Gender = 0
		suit := uproto.RoleItem{Id: 2180, Pos: 1, TotalCount: 80, MaxCount: 999} // for the wedding clothes
		bag := uproto.RoleBag{Money: 1000, BindCash: 600, NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48,
			NormalBackpack: []uproto.RoleItem{{Id: 2174, Pos: 0, TotalCount: 2, MaxCount: 10}, suit}}
		for _, x := range []struct {
			tbl string
			key []byte
			val []byte
		}{{"account", uproto.KeyOctets([]byte("bot1")), enc(&acc)}, {"base", uproto.KeyI64(he), enc(&rb)}, {"bag", uproto.KeyI64(he), enc(&bag)},
			{"bag", uproto.KeyI64(she), enc(&uproto.RoleBag{NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48, NormalBackpack: []uproto.RoleItem{suit}})}} {
			if err := tx.Put(x.tbl, x.key, x.val); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	line, enter := startTestLine(t, st, func(c *Config) { base(c); c.GrowthHost, c.SaveTasks = gh, true })
	yes := func(b **gsbot.Bot) func(uint32, []byte) {
		return func(typ uint32, body []byte) {
			if (typ == uproto.TypeGetEngagedNotify || typ == uproto.TypeGetMarriedNotify) && len(body) > 4 {
				yes := gnet.RPCPayload(binary.BigEndian.Uint32(body)&^gnet.RPCRequestBit, make([]byte, 4))
				go func() { _ = (*b).SendFrame(typ, yes) }()
			}
		}
	}
	var b1, b2 *gsbot.Bot
	b1, s1 := enter("bot1", he, yes(&b1))
	b2, s2 := enter("bot2", she, yes(&b2))
	defer func() { b1.Close(); b2.Close() }()
	waitFor(t, "both here", func() bool { return s1.Snapshot().Self.Known && s2.Snapshot().Self.Known })
	p1, p2 := line.world.Get(he), line.world.Get(she)
	grown := func(p *Player) bool {
		r := line.growOf(p)
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.in
	}
	waitFor(t, "growth", func() bool { return grown(p1) && grown(p2) })
	send := func(b *gsbot.Bot, name string, v map[string]any) {
		t.Helper()
		if err := b.Send(name, v); err != nil {
			t.Fatal(err)
		}
	}
	couple := func(role int64) coupleState { return line.coupleOf(line.world.Get(role)) }

	send(b1, "get_engaged", map[string]any{"target": she})
	waitFor(t, "the engagement", func() bool { return couple(he).status == 1 && couple(she).status == 1 })
	if c := couple(she); c.spouse != he || c.id == 0 || c.wedding != -1 || line.itemCount(p1, 2174) != 1 {
		t.Fatalf("%+v, %d rings left", c, line.itemCount(p1, 2174))
	}

	cash := func() (int32, int32) {
		b := line.bagOf(line.world.Get(he))
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.cash, b.bindCash
	}
	send(b1, "select_wedding", map[string]any{"flag": 1, "type": -1, "index": 0})
	waitFor(t, "the wedding", func() bool { return couple(he).wedding == 0 && couple(she).wedding == 0 })
	if c, b := cash(); c != 8000 || b != 0 { // 2600: the 600 bound ones first
		t.Fatalf("%d crystals, %d bound", c, b)
	}
	refused := line.Stats()["couple.refused"]
	send(b1, "select_wedding", map[string]any{"flag": 1, "type": 0, "index": 0})
	waitFor(t, "a refusal", func() bool { return line.Stats()["couple.refused"] > refused })
	send(b1, "select_wedding", map[string]any{"flag": 1, "type": 0, "index": 1})
	waitFor(t, "the better wedding", func() bool { return couple(she).wedding == 1 })
	waitFor(t, "the price", func() bool { c, _ := cash(); return c == 3800 })
	inv := gnet.NewWriter(128)
	(&uproto.WeddingInvitation{Roleid: he, Title: uproto.EncodeUTF16LE("Come"), Context: uproto.EncodeUTF16LE("To us"), Time: time.Now().Unix(), Flag: 1}).Encode(inv)
	for _, paid := range []int{0, 1} {
		n := line.Stats()["couple.invitation"]
		send(b1, "wedding_invitation", map[string]any{"is_first": paid, "wedding_index": 1, "len": len(inv.Bytes()), "content": inv.Bytes()})
		waitFor(t, "the invitation", func() bool { return line.Stats()["couple.invitation"] > n })
		waitFor(t, "its answer", func() bool { line.mail.mu.Lock(); defer line.mail.mu.Unlock(); return line.mail.pend[he] == nil })
	}
	waitFor(t, "the price of the second invitation", func() bool { c, _ := cash(); return c == 3700 })

	refused = line.Stats()["couple.refused"]
	send(b1, "get_married", map[string]any{"target": she}) // no quest yet
	waitFor(t, "a refusal without the quest", func() bool { return line.Stats()["couple.refused"] > refused })
	line.taskEventNPC(p1, tevCheckDeliver, (&skillW{}).u32(1842).i64(0).b, 0, 0, 0, 0, 0, 0)
	waitFor(t, "the quest", func() bool {
		got := make(chan uint8, 1)
		line.questAsk(he, 1842, func(v uint8) { got <- v })
		return <-got == questHas
	})
	refused = line.Stats()["couple.refused"]
	send(b1, "get_married", map[string]any{"target": she})
	waitFor(t, "a refusal without the clothes", func() bool { return line.Stats()["couple.refused"] > refused })
	for _, b := range []*gsbot.Bot{b1, b2} {
		send(b, "player_unlock_skin", map[string]any{"skin_id": 8170, "unlock_type": 2, "limit_type": 2})
		send(b, "player_switch_skin", map[string]any{"skin_id": 8170})
	}
	waitFor(t, "the clothes", func() bool { return line.detailOf(p1).SkinId == 8170 && line.detailOf(p2).SkinId == 8170 })
	send(b1, "get_married", map[string]any{"target": she})
	waitFor(t, "the marriage", func() bool { return couple(he).status == marryMarried && couple(she).status == marryMarried })
	waitFor(t, "the parade", func() bool { return line.cruising(he) && line.cruising(she) })
	waitFor(t, "the intimacy", func() bool { return couple(he).intimacy == 601 && couple(he).skill == 2 && couple(she).skill == 2 })
	waitFor(t, "the car", func() bool { return s2.Snapshot().Counts["player_cruise_pos"] > 2 })
	has := func(role int64) bool {
		return slices.Contains(parseTitles(line.detailOf(line.world.Get(role)).TitleData), 84)
	}
	waitFor(t, "the titles", func() bool { return has(he) && has(she) })
	waitFor(t, "the title packets", func() bool {
		return s1.Snapshot().Counts["player_add_title"] == 1 && s2.Snapshot().Counts["player_add_title"] == 1
	})
	if n := s2.Snapshot().Counts["player_extra_skill"]; n == 0 {
		t.Fatal("no skill of the couple")
	}
	if line.sceneData(4, sceneWedding) != 2 {
		t.Fatalf("scene data %d", line.sceneData(4, sceneWedding))
	}
	line.cruiseBeat(line.couples.pair.end)
	if line.cruising(he) || line.cruising(she) {
		t.Fatal("still in the car")
	}

	// the jump to the other one, once in 20 minutes at this stage
	line.jumpTo(p2, 10, -106, 0, 54, 0)
	send(b1, "goto_couple", nil)
	waitFor(t, "the jump", func() bool { v := line.world.snap(p1); return v.WorldTid == 10 && v.X == -106 })
	waitFor(t, "the cooldown", func() bool { return s1.Snapshot().Counts["set_cooldown"] > 0 })
	refused = line.Stats()["couple.refused"]
	send(b1, "goto_couple", nil)
	waitFor(t, "too early", func() bool { return line.Stats()["couple.refused"] > refused })

	b1.Close()
	waitFor(t, "he has left", func() bool { return line.world.Get(he) == nil })
	b1, s1 = enter("bot1", he)
	waitFor(t, "he is back", func() bool { p := line.world.Get(he); return p != nil && couple(he).skill == 2 })
	waitFor(t, "the cooldown at the entry", func() bool { return s1.Snapshot().Counts["cooldown_data"] > 0 })
	if left := time.Until(couple(he).gotoAt); left < 19*time.Minute || left > 20*time.Minute {
		t.Fatalf("%v left", left)
	}
	waitFor(t, "the title at the entry", func() bool { return has(he) })

	// quests add to the intimacy, the third stage begins at 2001
	line.intimacyAdd(line.world.Get(he), 1400)
	waitFor(t, "more intimacy", func() bool {
		return couple(he).intimacy == 2001 && couple(she).intimacy == 2001 && couple(she).skill == 3
	})

	if err := b1.SendProto(uproto.TypeDivorce, &uproto.Divorce{Roleid: he}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "he asks for the divorce", func() bool { return couple(she).status == 4 && couple(she).skill == 3 })
	if err := b2.SendProto(uproto.TypeDivorce, &uproto.Divorce{Roleid: she, Flag: 2}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the divorce", func() bool {
		return couple(he) == couple(she) && couple(he).id == 0 && couple(he).skill == 0 || couple(he).id == 0 && couple(she).id == 0
	})
	waitFor(t, "no titles", func() bool { return !has(he) && !has(she) })
	waitFor(t, "their packets", func() bool {
		return s1.Snapshot().Counts["player_del_title"] == 1 && s2.Snapshot().Counts["player_del_title"] == 1
	})
	if couple(he).skill != 0 || couple(she).skill != 0 {
		t.Fatal("the skill stays")
	}
}
