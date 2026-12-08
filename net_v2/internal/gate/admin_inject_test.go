package gate

import "testing"

func TestIsGSDebugCmd(t *testing.T) {
	for _, c := range []int32{10, 11, 331, 1000, 1001, 2008, 5010, 60021} {
		if !isGSDebugCmd(c) {
			t.Errorf("%d should be a debug command", c)
		}
	}
	for _, c := range []int32{0, 1, 9, 12, 240, 242, 319, 330, 332, 347, 970} {
		if isGSDebugCmd(c) {
			t.Errorf("%d is a regular command", c)
		}
	}
}
