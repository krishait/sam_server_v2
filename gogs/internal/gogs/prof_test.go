package gogs

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// TestGrowSwitchProf: another profession with the gear and the skills turned
// into its own.
func TestGrowSwitchProf(t *testing.T) {
	s, got := growServer(t)
	p := growPlayer(s, 1401, 90)
	g := &growBench{t, s, p, got, nil}
	s.bags.out = func(p *Player, pkt []byte) {
		m := s.spec.Decode(gsproto.S2C, pkt)
		*got = append(*got, fmt.Sprintf("%s%.150v", m.Name, fmt.Sprint(m.Fields)))
	}
	s.growEnter(p)
	weapon := g.weapon()
	skills := append([]byte(nil), s.detailOf(p).SkillData...)
	if a := g.cmd("switch_prof", uint8(3), uint8(2), uint8(1)); !strings.Contains(a, "message 288") || p.Prof != 1 {
		t.Fatal("without the item")
	}
	g.give(3025, 1)
	if a := g.cmd("switch_prof", uint8(2), uint8(1), uint8(1)); !strings.Contains(a, "message 292") || p.Prof != 1 {
		t.Fatal("a gender the profession does not have")
	}
	a := g.cmd("switch_prof", uint8(3), uint8(2), uint8(1))
	b := s.bagOf(p)
	b.mu.Lock()
	now := b.inv[invEquipment].slots[0]
	b.mu.Unlock()
	if !strings.Contains(a, "switch_prof_re") || p.Prof != 3 || p.Gender != 1 || p.info.Gender != 1 || now == nil || now.tid == weapon {
		t.Fatalf("prof %d gender %d weapon %d -> %+v", p.Prof, p.Gender, weapon, now)
	}
	b.mu.Lock()
	_, _, _, left := b.findItem(3025)
	b.mu.Unlock()
	if left != 0 {
		t.Fatal("the item is still there")
	}
	var v roleData
	v.Detail.SkillData = skills
	s.skillSave(p, &v)
	if bytes.Equal(v.Detail.SkillData, skills) || s.detailOf(p).Branch != 2 {
		t.Fatalf("skills not taken over, branch %d", s.detailOf(p).Branch)
	}
}

// TestSwitchProfEndToEnd: the new profession and gender reach the database
// and the list of roles, and the player is sent back to it.
func TestSwitchProfEndToEnd(t *testing.T) {
	bin, conf, data := os.Getenv("GOGS_GROWTHHOST"), os.Getenv("GOGS_GS_CONF"), os.Getenv("GOGS_GS_DATA")
	if bin == "" || conf == "" || data == "" {
		t.Skip("GOGS_GROWTHHOST / GOGS_GS_CONF / GOGS_GS_DATA not set")
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const a = int64(65537)
	seedRole(t, st, "bot1", a, "Alpha", 1, 100, 100)
	if err := st.WriteTx(func(tx *store.Tx) error {
		return tx.Put("bag", uproto.KeyI64(a), enc(&uproto.RoleBag{NormalCapacity: 60, EquipCapacity: 60, ServantCapacity: 60}))
	}); err != nil {
		t.Fatal(err)
	}
	line, enter := startTestLine(t, st, func(cfg *Config) {
		cfg.GSConf, cfg.GSDataRoot, cfg.GSExtConf, cfg.GrowthHost = conf, data, os.Getenv("GOGS_GS_EXT"), bin
	})
	var out atomic.Int32
	b1, s1 := enter("bot1", a, func(typ uint32, _ []byte) {
		if typ == uproto.TypePlayerLogout {
			out.Add(1)
		}
	})
	defer b1.Close()
	waitFor(t, "self_info", func() bool { return s1.Snapshot().Self.Known })
	p := line.World().Get(a)
	line.world.setLevelExp(p, 90, 0)
	g := &growBench{t: t, s: line, p: p}
	g.give(3025, 1)
	if err := b1.SendRaw(newPkt(197).u8(3).u8(2).u8(0).b); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the logout", func() bool { return out.Load() > 0 && line.World().Get(a) == nil })
	read := func() (base uproto.RoleBase, d uproto.RoleDetail) {
		_ = st.ReadTx(func(tx *store.Tx) error {
			if raw, ok, err := tx.Get("base", uproto.KeyI64(a)); err == nil && ok {
				_ = base.Decode(gnet.NewReader(raw))
			}
			if raw, ok, err := tx.Get("detail", uproto.KeyI64(a)); err == nil && ok {
				_ = d.Decode(gnet.NewReader(raw))
			}
			return nil
		})
		return
	}
	waitFor(t, "the role saved", func() bool { b, d := read(); return b.Gender == 0 && d.Prof == 3 && d.Branch == 2 })
}

func TestC2SLogout(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const a = int64(65538)
	seedRole(t, st, "bot1", a, "LogoutTest", 1, 50, 50)
	line, enter := startTestLine(t, st, nil)

	var gotResult atomic.Int32
	gotResult.Store(-1)
	b1, s1 := enter("bot1", a, func(typ uint32, body []byte) {
		if typ == uproto.TypePlayerLogout {
			var m uproto.PlayerLogout
			if err := m.Decode(gnet.NewReader(body)); err == nil {
				gotResult.Store(m.Result)
			}
		}
	})
	defer b1.Close()
	waitFor(t, "self_info", func() bool { return s1.Snapshot().Self.Known })

	p := line.World().Get(a)
	if p == nil {
		t.Fatal("player not in world")
	}

	// Capture error_msg codes for bad length (!= 4 -> 3) and negative type (-1 -> 5).
	var mu sync.Mutex
	var errs []int32
	prevOut := line.bags.out
	line.bags.out = func(_ *Player, pkt []byte) {
		if len(pkt) >= 6 && binary.LittleEndian.Uint16(pkt[:2]) == s2cErrorMessage {
			mu.Lock()
			errs = append(errs, int32(binary.LittleEndian.Uint32(pkt[2:6])))
			mu.Unlock()
		}
	}
	line.handleLogout(p, newPkt(0).b)             // len 2 != 4 -> error 3
	line.handleLogout(p, newPkt(0).u16(0xffff).b) // logout_type -1 -> error 5
	line.bags.out = prevOut

	mu.Lock()
	gotErrs := append([]int32(nil), errs...)
	mu.Unlock()
	if len(gotErrs) != 2 || gotErrs[0] != 3 || gotErrs[1] != 5 {
		t.Fatalf("expected error codes [3 5], got %v", gotErrs)
	}

	// Valid switch-character logout (logout_type = 0) via C2S packet.
	if err := b1.SendRaw(newPkt(0).u16(0).b); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "logout result 0", func() bool { return gotResult.Load() == 0 && line.World().Get(a) == nil })
}
