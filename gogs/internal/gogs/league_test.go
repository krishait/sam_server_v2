package gogs

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func leagueOpCmd(typ uint32, w *gnet.Writer) []byte {
	return newPkt(63).u32(typ).u32(uint32(w.Len())).raw(w.Bytes()).b
}

// TestLeagueEndToEnd: a guild is made for money, gets another name for
// crystals, with the real ctrl and database of net_v2.
func TestLeagueEndToEnd(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const a, z = int64(65537), int64(131073)
	seedRole(t, st, "bot1", a, "Alpha", 1, 100, 100)
	seedRole(t, st, "bot2", z, "Beta", 1, 100, 100)
	if err := st.WriteTx(func(tx *store.Tx) error {
		raw, ok, err := tx.Get("account", uproto.KeyOctets([]byte("bot1")))
		if err != nil || !ok {
			t.Fatal("no account", err)
		}
		var acc uproto.Account
		if err := acc.Decode(gnet.NewReader(raw)); err != nil {
			return err
		}
		acc.CashAdd = 1000
		if err := tx.Put("account", uproto.KeyOctets([]byte("bot1")), enc(&acc)); err != nil {
			return err
		}
		return tx.Put("bag", uproto.KeyI64(a), enc(&uproto.RoleBag{Money: 30000, NormalCapacity: 48, EquipCapacity: 48, ServantCapacity: 48}))
	}); err != nil {
		t.Fatal(err)
	}
	testCtrlData = os.Getenv("GAMEDATA_BASE")
	defer func() { testCtrlData = "" }()
	line, enter := startTestLine(t, st, nil)
	line.league.once.Do(func() { line.league.money = 20000 })
	b1, s1 := enter("bot1", a)
	defer b1.Close()
	b2, s2 := enter("bot2", z)
	defer b2.Close()
	waitFor(t, "self_info", func() bool { return s1.Snapshot().Self.Known && s2.Snapshot().Self.Known })
	guild := func(role int64) (int64, uint8) {
		p := line.World().Get(role)
		line.world.mu.Lock()
		defer line.world.mu.Unlock()
		return p.info.LeagueId, p.info.LeagueCaste
	}
	op := func(b interface{ SendRaw([]byte) error }, typ uint32, fill func(w *gnet.Writer)) {
		t.Helper()
		w := gnet.NewWriter(64)
		fill(w)
		if err := b.SendRaw(leagueOpCmd(typ, w)); err != nil {
			t.Fatal(err)
		}
	}
	has := func(money int64, cash int32) {
		t.Helper()
		b := line.bagOf(line.World().Get(a))
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.money != money || b.cash != cash || b.cashHeld {
			t.Fatalf("money %d crystals %d held %v, want %d %d", b.money, b.cash, b.cashHeld, money, cash)
		}
	}
	create := func(role int64, cost uint8, name string) func(w *gnet.Writer) {
		return func(w *gnet.Writer) { w.I64(role); w.U32(0); w.U8(cost); w.Octets(wide(name)) }
	}
	op(b1, typeCreateLeague, create(z, 0, "Dawn")) // for another player
	waitFor(t, "a refusal", func() bool { return line.Stats()["league.op_refused"] == 1 })
	op(b1, typeCreateLeague, create(a, 0, "Dawn"))
	waitFor(t, "a guild", func() bool { l, c := guild(a); return l != 0 && c == 5 && line.mail.idle(a) })
	has(10000, 1000)
	waitFor(t, "league_info_notify", func() bool { return s2.Snapshot().Counts["league_info_notify"] > 0 })
	op(b2, typeCreateLeague, create(z, 0, "Dusk")) // no money
	waitFor(t, "a refusal", func() bool { return line.Stats()["mail.sync_refused"] == 1 && line.mail.idle(z) })
	if l, _ := guild(z); l != 0 {
		t.Fatal("a guild for nothing")
	}
	op(b1, uproto.TypeLeagueRename, func(w *gnet.Writer) { w.Octets(wide("Noon")) })
	waitFor(t, "a new name", func() bool {
		return line.Stats()["ctrl.SyncRenameLeagueInfo"] == 1 || line.Stats()["mail.sync"] == 2 && line.mail.idle(a)
	})
	has(10000, 12)
	op(b1, uproto.TypeLeagueRename, func(w *gnet.Writer) { w.Octets(wide("Night")) }) // no crystals
	waitFor(t, "a refusal", func() bool { return line.Stats()["mail.sync_refused"] == 2 && line.mail.idle(a) })
	has(10000, 12)
	// it wins map 2 (leaguewar.go): ctrl reads the owner and tells the members
	l, _ := guild(a)
	was := line.Stats()["league.sync"]
	line.userData(cdMapOwner+2, []byte(fmt.Sprintf("%x", uint64(l))))
	for end := time.Now().Add(12 * time.Second); line.Stats()["league.sync"] == was; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("ctrl does not know the owner of the map")
		}
	}
	if line.mapOwner(2) != l || line.mapOwner(3) != l || line.mapOwner(6) != 0 {
		t.Fatal("owner on the line")
	}
}

// TestLeagueSync: joining, a rank and leaving in the original code: the guild
// skills, the part of the contribution that is lost.
func TestLeagueSync(t *testing.T) {
	s, sent := growServer(t)
	p := growPlayer(s, 1301, 100)
	rep := make([]byte, 264)
	binary.LittleEndian.PutUint32(rep, 1)
	d := s.detailOf(p)
	d.ReputationData = rep
	s.growEnter(p)
	repu := func(id int) uint32 {
		t := s.taskRole(p)
		st := s.taskSt()
		st.mu.Lock()
		defer st.mu.Unlock()
		return binary.LittleEndian.Uint32(t.repu[id*4:])
	}
	sync := func(league int64, rank, level uint8, param uint32) string {
		t.Helper()
		*sent = nil
		was := string(s.detailOf(p).SkillData)
		s.leagueSync(&uproto.LeagueSync{Roleid: p.RoleID, LeagueId: league, Rank: rank, LeagueLevel: level, Param: param})
		if p.info.LeagueId != league || p.info.LeagueCaste != rank {
			t.Fatalf("guild %d rank %d", p.info.LeagueId, p.info.LeagueCaste)
		}
		t.Logf("guild %d rank %d level %d (%d): fight %d skills changed %v contribution %d %d, packets %v", league, rank, level, param,
			s.detailOf(p).FightValue, was != string(s.detailOf(p).SkillData), repu(60), repu(61), *sent)
		return was
	}
	sync(0, 0, 0, 4)
	sync(777, 1, 3, 0)
	sync(777, 5, 3, 0)
	s.repuAdd(p, 60, 1000)
	s.repuAdd(p, 61, 1000)
	sync(0, 0, 0, 2)
	if a, b := repu(60), repu(61); a >= 1000 || b >= 1000 || a+b == 0 {
		t.Fatalf("contribution %d %d after leaving", a, b)
	}
}

// TestLeagueSkillhost: the skills of the guild work in fights, the item for the
// rank arrives.
func TestLeagueSkillhost(t *testing.T) {
	s, k := growSkillServer(t)
	p := growPlayer(s, 1302, 100)
	s.world.markReady(p)
	s.growEnter(p)
	s.combatEnter(p)
	k.sameProps(t, s, p, "enter")
	s.leagueSync(&uproto.LeagueSync{Roleid: p.RoleID, LeagueId: 777, Rank: 5, LeagueLevel: 9})
	k.sameProps(t, s, p, "in a guild")
	s.leagueSync(&uproto.LeagueSync{Roleid: p.RoleID, LeagueId: 777, Rank: 1, LeagueLevel: 9, Param: 4})
	k.sameProps(t, s, p, "a lower rank")
	bag := func() (n int64) {
		b := s.bagOf(p)
		b.mu.Lock()
		defer b.mu.Unlock()
		for _, v := range b.inv {
			for _, it := range v.slots {
				if it != nil {
					n += it.count
				}
			}
		}
		return
	}
	// the reward goes by the rank at the start of the day: PlayerLeagueSkill
	// _caste_cur_day, _league_cur_day
	s.grown.mu.Lock()
	d := append([]byte(nil), s.grown.m[p.RoleID].detail.LeagueSkillData...)
	d[7] = 1
	binary.LittleEndian.PutUint64(d[8:], 777)
	s.grown.m[p.RoleID].detail.LeagueSkillData = d
	s.grown.mu.Unlock()
	before := bag()
	s.growCmd(p, "gain_league_skill_item", []byte{144, 0}, 0)
	s.leagueItemRe(&uproto.CommonCommand{Cmd: commonLeagueItem, P1_64: p.RoleID, P2_64: 777, P1: 1})
	m := s.spec.Decode(gsproto.S2C, k.get("gain_league_skill_item_re"))
	if res, _ := m.Fields.Int("res"); res != 0 || bag() <= before {
		t.Fatalf("result %d, items %d -> %d", res, before, bag())
	}
	// a skill of the guild for its contribution (reputation 60)
	st := s.taskSt()
	r := s.taskRole(p)
	st.mu.Lock()
	r.repu = make([]byte, 264)
	binary.LittleEndian.PutUint32(r.repu[60*4:], 100000)
	binary.LittleEndian.PutUint32(r.repu[61*4:], 100000)
	st.mu.Unlock()
	b := s.bagOf(p)
	b.mu.Lock()
	b.money = 1 << 30
	b.mu.Unlock()
	learned := func() int { k.mu.Lock(); defer k.mu.Unlock(); return k.n["learn_skill"] }
	n := learned()
	s.handleLearnCmd(p, "learn_skill", []byte{50, 0, 0x25, 0x05, 0, 0})
	if learned() != n+1 {
		t.Fatalf("learned %d", learned()-n)
	}
	t.Logf("learned: %+v", s.spec.Decode(gsproto.S2C, k.get("learn_skill")).Fields)
	k.sameProps(t, s, p, "a skill of level 2")
	s.leagueSync(&uproto.LeagueSync{Roleid: p.RoleID, Param: 1})
	k.sameProps(t, s, p, "out of it")
}
