package ctrl

import (
	"encoding/binary"
	"fmt"
	"log"
	"sync"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// arena_award.go: the award of the team arena (ArenaManager::OnSavePlayerData,
// Update, SendAwardMail of the original ctrl, own server only).
//
// The role comes back from the central server with platform type 1 and its
// PlayerArena record in RoleDetail.ArenaData. With 5 wins or 3 losses the go of
// the day is over (the arena takes no more registrations, arenaDayLimit) and
// the award mail goes out at once; else the role is remembered and gets the
// mail at award_time (23:00 in the data) for what it has won by then.
//
// The mail: template award_mail_tid, sender type 3, the wins as the title, and
// what ARENA_CONFIG has for 0..5 wins: money_awards for a ticket bought for
// gold (status 1), cash_awards for one bought for crystals (status 2). An entry
// id -2 is money, -1 bind cash, else an item.
//
// As in the original the waiting awards are kept in memory only: a restart of
// ctrl before award_time forgets them. Not here: the weekly mail to the first
// places. The original fills its table only from the "best" results of the
// record, which no code of gs ever writes, so it stays empty there too.

const (
	arenaAwardWins  = 5 // index of the last line of the tables
	arenaAwardBatch = 50
	arenaAwardMoney = -2
	arenaAwardBind  = -1
	arenaAwardProc  = 0x20000000 // gs makes the properties when it takes the item
)

type arenaAwardEntry struct{ id, num int32 }

type arenaAwardTemplate struct {
	at     int32 // second of the day
	mail   int32
	awards [2][arenaAwardWins + 1][2]arenaAwardEntry // by ticket, by wins
}

type arenaTimes struct{ win, total, status int32 }

type arenaAwards struct {
	once  sync.Once
	templ arenaAwardTemplate
	err   error

	mu   sync.Mutex
	wait map[int64]arenaTimes
	sent func(role int64, m *uproto.Mail) // tests
}

// arenaAwardFrom is the award part of ArenaManager::LoadTemplate.
func arenaAwardFrom(el *gamedata.Elements) (arenaAwardTemplate, error) {
	var t arenaAwardTemplate
	var raw []byte
	if dt := el.Schema.DataType("ARENA_CONFIG"); dt > 0 {
		_ = el.Each(dt, func(r *gamedata.Record) bool { raw = r.Raw; return false })
	}
	if len(raw) < 248 {
		return t, fmt.Errorf("arena template not found")
	}
	g := func(off int) int32 { return int32(binary.LittleEndian.Uint32(raw[off:])) }
	t.at, t.mail = weekdayTimeSec(uint32(g(24))), g(28)
	for kind := range t.awards {
		for win := range t.awards[kind] {
			for i := range t.awards[kind][win] {
				off := 56 + kind*96 + win*16 + i*8
				t.awards[kind][win][i] = arenaAwardEntry{g(off), g(off + 4)}
			}
		}
	}
	return t, nil
}

func (s *Server) arenaAwardTempl() (*arenaAwardTemplate, error) {
	a := &s.arena.awards
	a.once.Do(func() {
		el, err := s.elements()
		if err == nil {
			a.templ, err = arenaAwardFrom(el)
		}
		if a.err = err; err != nil {
			log.Printf("ctrl[arena] awards: %v (no award mails)", err)
		}
	})
	return &a.templ, a.err
}

// arenaOnReturn is ArenaManager::OnSavePlayerData: a role is back from an arena
// and saved.
func (s *Server) arenaOnReturn(role int64, b []byte) {
	if s.arena == nil || s.cfg.CentralCS || role <= 0 {
		return
	}
	if len(b) < 44 {
		log.Printf("ctrl[arena] role %d is back without arena data", role)
		return
	}
	g := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
	v := arenaTimes{win: g(8), total: g(12), status: g(4)}
	a := &s.arena.awards
	a.mu.Lock()
	if a.wait == nil {
		a.wait = map[int64]arenaTimes{}
	}
	done := arenaDayLimit(arenaRoleStats{DayWin: v.win, DayTotal: v.total})
	if done {
		delete(a.wait, role)
	} else {
		a.wait[role] = v
	}
	a.mu.Unlock()
	log.Printf("ctrl[arena] role %d is back: %d wins of %d, ticket %d, over %v", role, v.win, v.total, v.status, done)
	if done {
		s.arenaSendAward(role, v)
	}
}

// arenaAwardTick is the award part of ArenaManager::Update.
func (s *Server) arenaAwardTick(now time.Time) {
	if s.arena == nil || s.cfg.CentralCS {
		return
	}
	a := &s.arena.awards
	a.mu.Lock()
	n := len(a.wait)
	a.mu.Unlock()
	if n == 0 {
		return
	}
	t, err := s.arenaAwardTempl()
	if err != nil || int32(now.Hour()*3600+now.Minute()*60+now.Second()) < t.at {
		return
	}
	due := map[int64]arenaTimes{}
	a.mu.Lock()
	for role, v := range a.wait {
		if len(due) >= arenaAwardBatch {
			break
		}
		due[role] = v
		delete(a.wait, role)
	}
	a.mu.Unlock()
	for role, v := range due {
		s.arenaSendAward(role, v)
	}
}

// arenaSendAward is ArenaManager::SendAwardMail.
func (s *Server) arenaSendAward(role int64, v arenaTimes) {
	if v.win < 0 || v.win > arenaAwardWins || (v.status != 1 && v.status != 2) {
		log.Printf("ctrl[arena] award: role %d: %d wins, ticket %d: none", role, v.win, v.status)
		return
	}
	t, err := s.arenaAwardTempl()
	if err != nil || t.mail <= 0 {
		return
	}
	m := uproto.Mail{Header: uproto.MailHeader{Sender: int64(t.mail), SenderType: 3, Receiver: role,
		Title: uproto.EncodeUTF16LE(fmt.Sprint(v.win))}}
	for _, e := range t.awards[v.status-1][v.win] {
		switch {
		case e.id == arenaAwardMoney:
			m.AttachMoney += int64(e.num)
			m.Header.Attribute |= 0x04
		case e.id == arenaAwardBind:
			m.AttachBindCash += int64(e.num)
			m.Header.Attribute |= 0x08
		case e.id > 0 && e.num > 0:
			it, err := s.AdminWholeServerMailItem(e.id, e.num)
			if err != nil {
				it = uproto.RoleItem{Id: e.id, TotalCount: e.num}
				if el, err := s.elements(); err == nil {
					it.Location = itemLocationOf(el, e.id)
				}
			}
			it.Pos, it.Proctype = 0, arenaAwardProc
			m.AttachObjs = append(m.AttachObjs, it)
			m.Header.Attribute |= 0x02
		}
	}
	if s.arena.awards.sent != nil {
		s.arena.awards.sent(role, &m)
	}
	if s.postOffice != nil {
		s.postOffice.HandleSystemSendMail(encodeMsgLocal(&uproto.SystemSendMail{Mail: m}))
	}
	log.Printf("ctrl[arena] award: role %d: %d wins of %d, ticket %d, mail %d with %d items", role, v.win, v.total, v.status, t.mail, len(m.AttachObjs))
}
