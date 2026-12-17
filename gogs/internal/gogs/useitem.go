package gogs

// useitem.go: using items from the backpack (2026-12-17).
//
// In this gs only one item kind can be used: TASKDICE_ESSENCE (324 items,
// boxes, scrolls, gift packs; all consume_after_use). The other item bodies
// (equipment, souls, medals, materials...) keep ItemBody::OnUse, which
// refuses. gs C2S use_item (232) {u8 where, u16 index, i32 tid}:
// PlayerImpl::PlayerUseItem: backpack, index in range, the tid matches,
// Item::CanUse; otherwise nothing is sent. TaskDiceItem:
//   - IsItemCanUse: cooldown 27 (error 0xa); every quest of task_lists must
//     pass TaskInterface::CheckCanDeliverTask(task, true) (error 0x11)
//   - OnUse: cooldown again, RandSelect over the 32 probabilities (r in
//     [0,1): first i with p >= r, else r -= p; none = 0),
//     OnTaskCheckAndDeliver(task, 0) (error 0x11), SetCoolDown(27, 1000 ms)
//     + set_cooldown, return consume_after_use
//   - PlayerImpl::UseItem: DecAmount, player_use_item (1025) to the player,
//     player_drop_item {where, index, count, tid, 6, 0}.
// The quest part runs in skillhost (quest event 13, answer action 12).

import (
	"encoding/binary"
	"log"
	"math/rand/v2"
	"strconv"
	"time"
)

const (
	dtTaskDice         = 59 // TASKDICE_ESSENCE
	tevUseItem         = 13
	tactUseItem        = 12
	tactCreateInstance = 13 // instance.go
	cdTaskDice         = 27 // cooldown id, 1000 ms
	s2cSetCooldown     = 54
	s2cPlayerUseItem   = 1025
	dropTypeUse        = 6
	errUseCooling      = 0xa
)

type taskDice struct {
	tasks   []uint32
	prob    []float32
	consume bool
}

// diceOf reads TASKDICE_ESSENCE of tid (nil if it is not one).
func (s *Server) diceOf(tid int32) *taskDice {
	e := s.elements()
	if e == nil {
		return nil
	}
	r, err := e.Get(dtTaskDice, uint32(tid))
	if err != nil || r == nil {
		return nil
	}
	d := &taskDice{consume: recInt(r, "consume_after_use") != 0}
	for i := 0; i < 32; i++ {
		id := recInt(r, "task_lists["+strconv.Itoa(i)+"].id")
		p, _ := r.Float("task_lists[" + strconv.Itoa(i) + "].probability")
		d.tasks = append(d.tasks, uint32(id))
		d.prob = append(d.prob, float32(p))
	}
	return d
}

// randSelect is UEBASE::RandSelect.
func randSelect(prob []float32, r float32) int {
	for i, p := range prob {
		if p >= r {
			return i
		}
		r -= p
	}
	return 0
}

func (s *Server) handleUseItemCmd(p *Player, name string, data []byte) bool {
	if name != "use_item" {
		return false
	}
	if len(data) != 9 {
		s.invError(p)
		return true
	}
	where, idx := data[2], binary.LittleEndian.Uint16(data[3:])
	tid := int32(binary.LittleEndian.Uint32(data[5:]))
	if where > invServant || tid == -1 {
		return true
	}
	b := s.bagOf(p)
	b.mu.Lock()
	it := b.inv[where].item(int(idx))
	ok := it != nil && it.tid == tid && it.count > 0
	b.mu.Unlock()
	if !ok {
		return true
	}
	d := s.diceOf(tid)
	if d == nil || !s.taskOn() {
		s.count("use_item.not_usable") // ItemBody::OnUse refuses, gs sends nothing
		return true
	}
	ts := s.taskSt()
	ts.mu.Lock()
	tr := ts.roles[p.RoleID]
	loaded := tr != nil && tr.status == 1
	ts.mu.Unlock()
	if !loaded {
		return true
	}
	b.mu.Lock()
	can := b.coolDown(cdTaskDice, time.Second)
	b.mu.Unlock()
	if !can {
		s.errorMessage(p, errUseCooling)
		return true
	}
	chosen := d.tasks[randSelect(d.prob, rand.Float32())]
	w := (&skillW{}).u8(where).u16(idx).u32(uint32(tid)).u32(chosen).u8(uint8(len(d.tasks)))
	for _, t := range d.tasks {
		w.u32(t)
	}
	s.taskEvent(p, tevUseItem, w.b)
	s.count("use_item.sent")
	return true
}

// onUseItem is quest action 12: the answer of skillhost.
func (s *Server) onUseItem(p *Player, where uint8, idx uint16, tid int32, res int32) {
	b := s.bagOf(p)
	if res != 0 {
		b.mu.Lock()
		delete(b.cd, cdTaskDice) // gs sets the cooldown only after a use
		b.mu.Unlock()
		s.errorMessage(p, res)
		s.count("use_item.refused")
		return
	}
	s.invSend(p, newPkt(s2cSetCooldown).u16(cdTaskDice).i32(1000))
	count := int64(0)
	if d := s.diceOf(tid); d != nil && d.consume {
		count = 1
	}
	if count > 0 && where <= invServant {
		// the item at index (a quest can move or take items meanwhile:
		// then another stack of the same tid)
		b.mu.Lock()
		v := b.inv[where]
		at := int(idx)
		if it := v.item(at); it == nil || it.tid != tid {
			at = -1
			for i, it := range v.slots {
				if it != nil && it.tid == tid {
					at = i
					break
				}
			}
		}
		if at >= 0 {
			it := v.slots[at]
			it.count--
			if it.mall > it.count {
				it.mall = it.count
			}
			if it.count == 0 {
				v.slots[at] = nil
			}
			b.dirty = true
		}
		b.mu.Unlock()
		if at < 0 {
			log.Printf("gogs: role %d used item %d: not in the bag any more", p.RoleID, tid)
			count = 0
		} else {
			idx = uint16(at)
		}
	}
	s.invSend(p, newPkt(s2cPlayerUseItem).u8(0).u16(uint16(where)).i32(int32(idx)).u16(uint16(tid)))
	if count > 0 {
		s.invSend(p, newPkt(s2cDropItem).u8(where).u16(idx).u16(uint16(count)).i32(tid).u8(dropTypeUse).i64(0))
	}
	s.count("use_item.used")
}
