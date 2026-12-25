package ctrl

import (
	"fmt"
	"log"
	"time"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// top_schedule.go (2026-12-26): when the snapshot tables are taken, as in the
// timer of the original (IntimeTopMgr::RegisterTimer / Update / FreshIntimeTop):
//
//   - at every full hour the 2001.. tables and the guilds (mask 4);
//   - at 5:00 also the daily group (mask 8; the data has no such table);
//   - on Monday at 5:00 also the weekly flowers 6013 (mask 0x10), and the first
//     hundred get the award mail 6450 (WeeklyFlowersAward).
//
// UpdateSnapshotTable starts the PK table 12 anew after each hourly snapshot
// and the flower table 13 after the weekly one; the clear time of table 13
// tells the DB to count the flowers of a role from 0 (DBSendFlowers).
// The lines hear about new tables with 868 and ask for them with 867: titles,
// chat skins and the server level come from them (gogs top_title.go).
//
// Deliberate difference: when ctrl was off on Monday at 5:00, the weekly part
// runs at the next start (the original waits another week).

const (
	topMaskHourly = 0x04
	topMaskDaily  = 0x08
	topMaskWeekly = 0x10

	topRefreshHour = 5

	pkTopID              = 12
	weeklyFlowersTopID   = 6013
	weeklyFlowersMail    = 6450
	weeklyFlowersPlaces  = 100
	weeklyFlowersMailTyp = 3
)

// weeklyFlowersBonus is what a place brings besides the crystals of the week.
func weeklyFlowersBonus(rank int) int64 {
	first := [...]int64{2000, 1600, 1500, 1400, 1300, 1200, 1100, 1000, 950, 900,
		850, 800, 750, 700, 650, 600, 550, 500, 450, 400,
		350, 300, 250, 200, 150, 150, 150, 150, 150, 150}
	switch {
	case rank < 1 || rank > weeklyFlowersPlaces:
		return 0
	case rank <= len(first):
		return first[rank-1]
	case rank <= 50:
		return 100
	}
	return 50
}

// topHour is the begin of the hour, local time.
func topHour(t time.Time) int64 {
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, time.Local).Unix()
}

// topMaskAt tells which groups are taken in the hour of t.
func topMaskAt(t time.Time) int32 {
	mask := int32(topMaskHourly)
	if t = t.In(time.Local); t.Hour() == topRefreshHour {
		mask |= topMaskDaily
		if t.Weekday() == time.Monday {
			mask |= topMaskWeekly
		}
	}
	return mask
}

func topGroupOf(snapID int32) int32 {
	switch {
	case snapID >= 2000 && snapID <= 2999:
		return topMaskHourly
	case snapID >= 4000 && snapID <= 4999:
		return topMaskDaily
	case snapID >= 6000 && snapID <= 6999:
		return topMaskWeekly
	}
	return 0
}

// RefreshSnapshots copies current realtime rankings into snapshot tables matching topMask
// and notifies connected GS lines via TopTableRefreshNotify (868).
func (m *IntimeTopManager) RefreshSnapshots(s *Server, topMask int32) {
	if topMask == 0 {
		topMask = topMaskHourly
	}
	now := time.Now().Unix()

	m.mu.Lock()
	if !m.loaded {
		m.mu.Unlock()
		return
	}
	for tid, src := range m.intimeTables {
		snapID := snapshotIDForIntime(tid)
		if snapID == 0 || topGroupOf(snapID)&topMask == 0 {
			continue
		}
		last := map[int64]int32{}
		if t := m.snapshotTables[snapID]; t != nil && !m.seededSnap[snapID] {
			for i := range t.Items {
				last[t.Items[i].Roleid] = int32(i + 1)
			}
		}
		cp := cloneTopTable(src)
		cp.Id = snapID
		cp.Time = now
		for i := range cp.Items {
			cp.Items[i].Oldrank = last[cp.Items[i].Roleid]
		}
		m.snapshotTables[snapID] = &cp
		m.taken[snapID] = true
		m.dirty[snapID] = true
		delete(m.seededSnap, snapID)
		switch tid {
		case pkTopID:
			src.Items, src.ClearTime = nil, now
			m.dirty[tid] = true
		case flowersTopID:
			src.Items, src.ClearTime = nil, campWeekBegin(now)
			m.dirty[tid] = true
		}
	}
	m.mu.Unlock()

	m.FlushToDB(s)
	if topMask&topMaskWeekly != 0 {
		m.weeklyFlowersAward(s)
	}
	if s != nil && s.lines != nil && !s.cfg.CentralCS {
		s.lines.BroadcastProto(uproto.TypeTopTableRefreshNotify, &uproto.TopTableRefreshNotify{
			TopTypeMask: topMask,
		}, 0)
	}
}

// missedWeek runs the weekly part when ctrl was off on Monday at 5:00.
func (m *IntimeTopManager) missedWeek(s *Server, now time.Time) {
	m.mu.RLock()
	t := m.intimeTables[flowersTopID]
	late := t != nil && t.ClearTime < campWeekBegin(now.Unix())
	m.mu.RUnlock()
	if late {
		log.Printf("ctrl[top] the flowers of the last week are closed now")
		m.RefreshSnapshots(s, topMaskWeekly)
	}
}

// weeklyFlowersAward is IntimeTopMgr::WeeklyFlowersAward: the crystals for the
// flowers that were paid with crystals, and the bonus of the place.
func (m *IntimeTopManager) weeklyFlowersAward(s *Server) {
	if s == nil {
		return
	}
	m.mu.RLock()
	var items []uproto.TopItem
	if t := m.snapshotTables[weeklyFlowersTopID]; t != nil {
		for i := range t.Items[:min(len(t.Items), weeklyFlowersPlaces)] {
			items = append(items, cloneTopItem(t.Items[i]))
		}
	}
	m.mu.RUnlock()
	if len(items) == 0 {
		return
	}
	el, err := s.elements()
	if err != nil {
		log.Printf("ctrl[top] flowers of the week: %v (no award mails)", err)
		return
	}
	var perFlower int64
	eachRecord(el, "SPECIAL_ID_CONFIG", func(r *gamedata.Record) { perFlower = int64(recInt(r, "recv_flower_recv_cash")) })
	for i := range items {
		it := &items[i]
		rank := i + 1
		mail := uproto.Mail{
			Header: uproto.MailHeader{Sender: weeklyFlowersMail, SenderType: weeklyFlowersMailTyp, Receiver: it.Roleid,
				Title: append(it.Name, uproto.EncodeUTF16LE(fmt.Sprintf(",%d", rank))...), Attribute: 0x08},
			AttachBindCash: perFlower*it.Value2 + weeklyFlowersBonus(rank),
		}
		if m.awardSent != nil {
			m.awardSent(&mail)
		}
		if s.postOffice != nil {
			s.postOffice.HandleSystemSendMail(encodeMsgLocal(&uproto.SystemSendMail{Mail: mail}))
		}
	}
	log.Printf("ctrl[top] flowers of the week: %d award mails", len(items))
}
