package gamedata

import (
	"encoding/binary"
	"errors"
	"os"
)

// TasksHeader is the start of tasks.bytes: version 101, data version and the
// counts of tasks, bounty targets, treasure targets and position orders.
// The task records themselves are a variable-length stream written by
// libtask _SLBIN (not decoded here yet).
type TasksHeader struct {
	Version         uint32
	DataVersion     uint32
	Tasks           int32
	BountyTargets   int32
	TreasureTargets int32
	PosOrder        int32
}

// LoadTasksHeader reads the header of tasks.bytes.
func LoadTasksHeader(path string) (TasksHeader, error) {
	f, err := os.Open(path)
	if err != nil {
		return TasksHeader{}, err
	}
	defer f.Close()
	var b [24]byte
	if _, err := f.Read(b[:]); err != nil {
		return TasksHeader{}, err
	}
	h := TasksHeader{
		Version:         binary.LittleEndian.Uint32(b[0:]),
		DataVersion:     binary.LittleEndian.Uint32(b[4:]),
		Tasks:           int32(binary.LittleEndian.Uint32(b[8:])),
		BountyTargets:   int32(binary.LittleEndian.Uint32(b[12:])),
		TreasureTargets: int32(binary.LittleEndian.Uint32(b[16:])),
		PosOrder:        int32(binary.LittleEndian.Uint32(b[20:])),
	}
	if h.Tasks < 0 || h.Tasks > 1000000 {
		return h, errors.New("tasks.bytes: bad header")
	}
	return h, nil
}
