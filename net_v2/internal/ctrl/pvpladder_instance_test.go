package ctrl

import (
	"bytes"
	"encoding/binary"
	"testing"

	"samnet/internal/gnet"
)

func TestPvpLadderInstanceData(t *testing.T) {
	robot := int64(0x1000005)<<32 + 2604
	b := pvpLadderInstanceData(robot, 5, 10001, nil)
	r := gnet.NewReader(b)
	if r.I64() != robot || r.I32() != 5 || r.I32() != 10001 || len(r.Octets()) != 0 || r.Err() != nil {
		t.Fatalf("bad stream % x", b)
	}
	// OctetsStream is big-endian, the gs request param is raw little-endian
	if !bytes.Equal(b[:8], binary.BigEndian.AppendUint64(nil, uint64(robot))) {
		t.Fatalf("defender not big-endian: % x", b[:8])
	}
}
