package ctrl

import (
	"encoding/binary"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func TestIWEBExtVipLevel(t *testing.T) {
	need := []uint32{0, 10, 100, 1000}
	for _, c := range []struct{ v, want int32 }{{0, 0}, {-5, 0}, {9, 0}, {10, 1}, {99, 1}, {100, 2}, {5000, 20}} {
		if got := vipLevelOf(need, c.v); got != c.want {
			t.Fatalf("vipLevelOf(%d) = %d, want %d", c.v, got, c.want)
		}
	}
	full := make([]uint32, 21)
	for i := range full {
		full[i] = uint32(i * 100)
	}
	if got := vipLevelOf(full, 450); got != 4 {
		t.Fatalf("vip 450 = %d", got)
	}
}

func TestIWEBExtLineProtocols(t *testing.T) {
	ds := startDualClusterStack(t, 1, false, "")
	s := ds.ctrl

	s.IWEBForbidNpcTask(urgencyForbidNpc, 4242)
	fr := waitCrossProto(t, ds.line, typeGMSetUrgencyGameData)
	if len(fr.payload) != 24 || binary.BigEndian.Uint32(fr.payload) != 1 || binary.BigEndian.Uint32(fr.payload[4:]) != 1 ||
		binary.BigEndian.Uint64(fr.payload[8:]) != 4242 {
		t.Fatalf("forbid npc % x", fr.payload)
	}
	s.IWEBForbidNpcTask(urgencyForbidTask, 77)
	fr = waitCrossProto(t, ds.line, typeGMSetUrgencyGameData)
	if binary.BigEndian.Uint32(fr.payload) != 2 || binary.BigEndian.Uint64(fr.payload[8:]) != 77 {
		t.Fatalf("forbid task % x", fr.payload)
	}

	s.IWEBSetActivityAlgorithm(true)
	fr = waitCrossProto(t, ds.line, typeGMSetActivityAlgorithm)
	if len(fr.payload) != 1 || fr.payload[0] != 1 {
		t.Fatalf("activity % x", fr.payload)
	}
	s.IWEBSetFightValueThreshold(123456)
	fr = waitCrossProto(t, ds.line, typeGMSetFightValueActThreshold)
	if len(fr.payload) != 4 || binary.BigEndian.Uint32(fr.payload) != 123456 {
		t.Fatalf("fight value % x", fr.payload)
	}
	if !s.IWEBSwitchWorldCtrl(1, 9, 5, true) {
		t.Fatal("switch world ctrl not sent to line 1")
	}
	fr = waitCrossProto(t, ds.line, typeGMSwitchWorldCtrl)
	if len(fr.payload) != 9 || binary.BigEndian.Uint32(fr.payload) != 9 || binary.BigEndian.Uint32(fr.payload[4:]) != 5 || fr.payload[8] != 1 {
		t.Fatalf("switch world ctrl % x", fr.payload)
	}
	if s.IWEBSwitchWorldCtrl(42, 9, 5, true) {
		t.Fatal("unknown line reported as sent")
	}

	// FuncSwitch: set and clear one bit; GS gets FunctionSwitchNotify.
	old := s.IWEBFuncMask()
	bit := 40
	if err := s.IWEBSetFuncSwitch(bit, true); err != nil {
		t.Fatal(err)
	}
	fr = waitCrossProto(t, ds.line, uproto.TypeFunctionSwitchNotify)
	var fn uproto.FunctionSwitchNotify
	if err := fn.Decode(gnet.NewReader(fr.payload)); err != nil || fn.FuncMask != old|1<<40 || s.IWEBFuncMask() != old|1<<40 {
		t.Fatalf("func switch on: %v %#x", err, fn.FuncMask)
	}
	if err := s.IWEBSetFuncSwitch(bit, false); err != nil || s.IWEBFuncMask() != old&^(1<<40) {
		t.Fatalf("func switch off: %v %#x", err, s.IWEBFuncMask())
	}
	if s.IWEBSetFuncSwitch(64, true) == nil {
		t.Fatal("bit 64 accepted")
	}

	s.IWEBSetAuctionLimit(1, 2, 3, 4)
	s.IWEBSetTradeSwitch(true, false)
	s.IWEBSetPlayerLimit(100, 10, 5)
	v := s.IWEBExtView()
	if v["auction_limit"] == nil || v["trade_switch"] == nil || v["player_limit"] == nil {
		t.Fatalf("view %v", v)
	}
}

func TestIWEBExtShutdownCountdown(t *testing.T) {
	ds := startDualClusterStack(t, 1, false, "")
	s := ds.ctrl
	if s.loginClosedGlobal() {
		t.Fatal("logins closed at start")
	}
	s.IWEBStartShutdown(2, 0, 1, "")
	// After 1 s: 1 s left -> announcement, logins closed (left <= 10).
	fr := waitCrossProto(t, ds.gate, uproto.TypeChatBroadCast)
	var cb uproto.ChatBroadCast
	if err := cb.Decode(gnet.NewReader(fr.payload)); err != nil || uproto.DecodeUTF16LE(cb.Msg) != "$keySHUT_DOWN_BROADCAST$param1" {
		t.Fatalf("hint: %v %q", err, uproto.DecodeUTF16LE(cb.Msg))
	}
	if !s.loginClosedGlobal() {
		t.Fatal("logins still open at 1 s left")
	}
	res, err := ds.gate.pc.CallRPCSync(uproto.TypeAccountLogin, &uproto.AccountLoginReq{Accountid: []byte("late"), UclientSid: 9, ChannelID: 1}, 4*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var lr uproto.AccountLoginRes
	if err := lr.Decode(gnet.NewReader(res)); err != nil || lr.Retcode != loginRetGlobalForbid {
		t.Fatalf("login while closing: %v %+v", err, lr)
	}
	// At 0: GMShutDownServer to the lines.
	_ = waitCrossProto(t, ds.line, uproto.TypeGMShutDownServer)
	if v := s.IWEBExtView()["shutdown"].(map[string]any); v["done"] != true {
		t.Fatalf("shutdown view %v", v)
	}
}

func TestShutdownHintText(t *testing.T) {
	if got := shutdownHintText("Сервер закриється через %d с", 30); got != "Сервер закриється через 30 с" {
		t.Fatal(got)
	}
	if got := shutdownHintText("без числа", 30); got != "без числа" {
		t.Fatal(got)
	}
}
