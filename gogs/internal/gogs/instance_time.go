package gogs

// Opening times of instances: InstanceTemplateManager::CheckTime. The record
// has up to 4 slots at 0x1bc, 52 bytes each: type, start and end (BaseDataTm);
// the first slot gives the type, slots of another type are not used. A closed
// instance is refused with 0x186, after the checks of the player or the team.

import "time"

const errInstClosedTime = 0x186

var instNow = time.Now // a test sets the clock

// baseTm is BaseDataTm; wday 1..7, 7 is Sunday.
type baseTm struct{ year, mon, day, hour, min, wday int32 }

type instOpenSlot struct{ start, end baseTm }

// instOpenTimes reads the slots of DYNAMIC_INSTANCE_CONFIG.
func instOpenTimes(size int, g func(off int) int32) (typ int32, slots []instOpenSlot) {
	tm := func(o int) baseTm {
		return baseTm{g(o), g(o + 4), g(o + 8), g(o + 12), g(o + 16), g(o + 20)}
	}
	for i := 0; i < 4; i++ {
		o := 0x1bc + 52*i
		if o+52 > size {
			break
		}
		t := g(o)
		if t == 0 || (len(slots) > 0 && t != typ) {
			continue
		}
		typ = t
		slots = append(slots, instOpenSlot{tm(o + 4), tm(o + 28)})
	}
	return typ, slots
}

func (t *instTempl) isOpen(now time.Time) bool {
	if len(t.open) == 0 {
		return true
	}
	for _, o := range t.open {
		if judgeTime(t.openType, o.start, o.end, now) {
			return true
		}
	}
	return false
}

// judgeTime is BaseDataTm::JudgeTimeDate: 1 dates, 2 days of the month, 3 days
// of the week, 4 hours of the day. The minutes of both ends are open.
func judgeTime(typ int32, start, end baseTm, now time.Time) bool {
	wday := int32(now.Weekday())
	if wday == 0 {
		wday = 7
	}
	cur := baseTm{int32(now.Year()), int32(now.Month()), int32(now.Day()), int32(now.Hour()), int32(now.Minute()), wday}
	clock := func(a baseTm) int64 { return int64(a.hour)*60 + int64(a.min) }
	date := func(a baseTm) int64 {
		return ((int64(a.year)*16+int64(a.mon))*64+int64(a.day))*4096 + clock(a)
	}
	between := func(f func(baseTm) int64) bool { return f(start) <= f(cur) && f(cur) <= f(end) }
	switch typ {
	case 1:
		return between(date)
	case 2:
		// a day the month does not have is its last day
		last := now.AddDate(0, 0, 1).Day() == 1
		return between(func(a baseTm) int64 {
			if last && a.day > cur.day {
				a.day = cur.day
			}
			return int64(a.day)*4096 + clock(a)
		})
	case 3:
		return between(func(a baseTm) int64 { return int64(a.wday)*4096 + clock(a) })
	case 4:
		if date(start) <= date(end) {
			return between(clock)
		}
		return clock(start) <= clock(cur) || clock(cur) <= clock(end) // over midnight
	}
	return false
}
