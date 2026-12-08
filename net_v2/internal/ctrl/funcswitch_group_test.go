package ctrl

import (
	"testing"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// [CtrlServer] func_switch_group picks the funcswitch.xml group; without it
// the original gamesys.conf value FUNCTION_GROUP is used.
func TestFuncSwitchGroupFromConfig(t *testing.T) {
	ds := startDualClusterStack(t, 2, false, "")
	ds.ctrl.cfg.FuncSwitchGroup = "Androd"
	data := uproto.EncodeFuncSwitchGroups(map[string][]uproto.FuncSwitchPair{
		"default":       {{ID: 1, On: 1}},
		"Androd":        {{ID: 2, On: 1}, {ID: 4, On: 1}, {ID: 6, On: 0}},
		funcSwitchGroup: {{ID: 9, On: 1}},
	})
	ds.ctrl.onRecvFunctionSwitchList(data)
	waitProtoMatching(t, ds.line, uproto.TypeFunctionSwitchNotify, func(b []byte) bool {
		var fs uproto.FunctionSwitchNotify
		return fs.Decode(gnet.NewReader(b)) == nil && fs.FuncMask == 0x14
	})
	// a group the list does not hold leaves the mask as it is
	ds.ctrl.cfg.FuncSwitchGroup = "nope"
	ds.ctrl.onRecvFunctionSwitchList(data)
	if m := ds.ctrl.funcMask(); m != 0x14 {
		t.Fatalf("mask %#x", m)
	}
}
