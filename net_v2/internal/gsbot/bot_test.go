package gsbot

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"samnet/internal/gate"
	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// peer is a plain (unencrypted) GNET connection used to mock ctrl and gs.
type peer struct {
	c   net.Conn
	buf []byte
}

func (p *peer) recv(t *testing.T) Frame {
	t.Helper()
	_ = p.c.SetReadDeadline(time.Now().Add(5 * time.Second))
	tmp := make([]byte, 4096)
	for {
		f, n, err := decodeFrame(p.buf)
		if err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			p.buf = p.buf[n:]
			return f
		}
		k, err := p.c.Read(tmp)
		if err != nil {
			t.Fatal(err)
		}
		p.buf = append(p.buf, tmp[:k]...)
	}
}

func (p *peer) expect(t *testing.T, typ uint32) Frame {
	t.Helper()
	for i := 0; i < 20; i++ {
		f := p.recv(t)
		if f.Type == typ {
			return f
		}
	}
	t.Fatalf("type %d not received", typ)
	return Frame{}
}

func (p *peer) send(typ uint32, m interface{ Encode(*gnet.Writer) }) {
	w := gnet.NewWriter(64)
	m.Encode(w)
	p.raw(typ, w.Bytes())
}

func (p *peer) raw(typ uint32, b []byte) { _, _ = p.c.Write(frame(typ, b)) }

func (p *peer) rpcReply(typ uint32, req Frame, m interface{ Encode(*gnet.Writer) }) {
	xid := gnet.NewReader(req.Payload).U32()
	w := gnet.NewWriter(64)
	w.U32(xid & 0x7fffffff)
	m.Encode(w)
	p.raw(typ, w.Bytes())
}

// TestBotAgainstGoGate runs the bot through the real Go gate with a mocked
// ctrl and a mocked gs line: login, role list, enter world, LineData both ways.
func TestBotAgainstGoGate(t *testing.T) {
	ctrlLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ctrlLn.Close()
	ctrlCh := make(chan net.Conn, 1)
	go func() {
		if c, err := ctrlLn.Accept(); err == nil {
			ctrlCh <- c
		}
	}()
	srv := gate.NewGateServer(gate.InstanceConfig{ID: 1, GateListen: "127.0.0.1:0", LineListen: "127.0.0.1:0",
		CtrlAddr: ctrlLn.Addr().String(), MaxAccounts: 100, HalfLoginAccounts: 100, ClientVersion: 210})
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ctrl := &peer{c: <-ctrlCh}
	defer ctrl.c.Close()
	ctrl.send(uproto.TypeConfigGate, &uproto.ConfigGate{DebugMode: 1, GameID: 520038, ClusterID: 2})
	ctrl.expect(t, uproto.TypeConfigGateRe)
	ctrl.send(uproto.TypeAnnounceServerAttr, &uproto.AnnounceServerAttribute{FuncMask: 0x74cfe})

	lc, err := net.Dial("tcp", srv.LineAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer lc.Close()
	line := &peer{c: lc}
	line.send(uproto.TypeLineRegister, &uproto.LineRegister{ID: 1, PlayerLimit: 100, LineInfo: uproto.LineInfo{ID: 1, Name: []byte("L1")}})
	line.expect(t, uproto.TypeLineRegister)
	req := ctrl.expect(t, uproto.TypeGetLinePlayerLimit)
	ctrl.rpcReply(uproto.TypeGetLinePlayerLimit, req, &uproto.GetLinePlayerLimitRes{Limits: []uproto.LinePlayerLimit{{LineID: 1, CurNum: 0, MaxNum: 100}}})
	time.Sleep(100 * time.Millisecond)

	bot, err := Dial(Config{Addr: srv.ClientAddr().String(), UID: "bot1", Token: "t", Timeout: 5 * time.Second, Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	defer bot.Close()

	const roleID int64 = 65539
	ctrlDone := make(chan struct{})
	go func() { // ctrl side of the login
		defer close(ctrlDone)
		f := ctrl.expect(t, uproto.TypeCommonAuth)
		ctrl.rpcReply(uproto.TypeCommonAuth, f, &uproto.CommonAuthRes{Accountid: []byte("bot1")})
		f = ctrl.expect(t, uproto.TypeAccountLogin)
		r := gnet.NewReader(f.Payload)
		_ = r.U32()
		var al uproto.AccountLoginReq
		_ = al.Decode(r)
		ctrl.send(uproto.TypeOnlineAnnounce, &uproto.OnlineAnnounce{Accountid: []byte("bot1"), UclientSid: al.UclientSid, ClusterID: 2})
		ctrl.rpcReply(uproto.TypeAccountLogin, f, &uproto.AccountLoginRes{})
		ctrl.expect(t, uproto.TypeRoleList)
		ctrl.send(uproto.TypeRoleListRe, &uproto.RoleListRe{Handle: 0, Accountid: []byte("bot1"), UclientSid: al.UclientSid,
			Roleinfo: uproto.NetRoleInfo{Id: roleID, Name: []byte("B\x00o\x00t\x00"), Level: 10}})
		ctrl.expect(t, uproto.TypeRoleList)
		ctrl.send(uproto.TypeRoleListRe, &uproto.RoleListRe{Handle: -1, Accountid: []byte("bot1"), UclientSid: al.UclientSid})
		ctrl.expect(t, uproto.TypePlayerLogin)
		ctrl.send(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{Roleid: roleID, SrcLineID: 1, UclientSid: al.UclientSid, WorldTid: 1})
		ctrl.expect(t, uproto.TypeEnterWorld)
	}()

	if err := bot.Login(); err != nil {
		t.Fatal(err)
	}
	if len(bot.Roles) != 1 || bot.Roles[0].Id != roleID {
		t.Fatalf("roles %+v", bot.Roles)
	}
	if err := bot.EnterWorld(0, 0); err != nil {
		t.Fatal(err)
	}
	<-ctrlDone

	got := make(chan *gsproto.Msg, 1)
	bot.OnS2C = func(m *gsproto.Msg) { got <- m }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go bot.Run(ctx)

	if err := bot.Send("cast_skill", map[string]any{"skill_id": 77, "target_id": 1234}); err != nil {
		t.Fatal(err)
	}
	f := line.expect(t, uproto.TypeC2SLineData)
	var c2s uproto.C2SLineData
	if err := c2s.Decode(gnet.NewReader(f.Payload)); err != nil || c2s.Roleid != roleID {
		t.Fatalf("C2SLineData %+v %v", c2s, err)
	}
	m := gsproto.Decode(gsproto.C2S, c2s.Data)
	if v, _ := m.Fields.Int("skill_id"); m.Name != "cast_skill" || v != 77 {
		t.Fatalf("gs got %+v", m)
	}

	data := []byte{1, 0, 5, 0, 0, 0} // s2c 1 = world_status
	line.send(uproto.TypeS2CLineData, &uproto.C2SLineData{Roleid: roleID, UclientSid: c2s.UclientSid, Data: data})
	select {
	case m := <-got:
		if m.ID != 1 {
			t.Fatalf("bot got %+v", m)
		}
		t.Logf("bot received s2c %d %s %v", m.ID, m.Name, m.Fields)
	case <-time.After(5 * time.Second):
		t.Fatal("no S2C at bot")
	}
}

func TestEncodeSubOpAndHelpers(t *testing.T) {
	mailBytes := encodeSubOp(58, uproto.TypeGetMailList, &uproto.GetMailList{Roleid: 12345})
	if len(mailBytes) < 10 || binary.LittleEndian.Uint16(mailBytes[0:2]) != 58 {
		t.Fatalf("bad mail_op cmd header: %x", mailBytes)
	}
	if binary.LittleEndian.Uint32(mailBytes[2:6]) != uproto.TypeGetMailList {
		t.Fatalf("bad mail_op type: %d", binary.LittleEndian.Uint32(mailBytes[2:6]))
	}
	bodyLen := int(binary.LittleEndian.Uint32(mailBytes[6:10]))
	if bodyLen != len(mailBytes)-10 {
		t.Fatalf("bad mail_op length: got %d want %d", bodyLen, len(mailBytes)-10)
	}
	var gm uproto.GetMailList
	if err := gm.Decode(gnet.NewReader(mailBytes[10:])); err != nil || gm.Roleid != 12345 {
		t.Fatalf("mail_op body decode failed: %+v err=%v", gm, err)
	}

	aucBytes := encodeSubOp(60, uproto.TypeAuctionOpen, &uproto.AuctionOpen{Roleid: 777})
	if len(aucBytes) < 10 || binary.LittleEndian.Uint16(aucBytes[0:2]) != 60 {
		t.Fatalf("bad auction_op cmd header: %x", aucBytes)
	}
	if binary.LittleEndian.Uint32(aucBytes[2:6]) != uproto.TypeAuctionOpen {
		t.Fatalf("bad auction_op type: %d", binary.LittleEndian.Uint32(aucBytes[2:6]))
	}
	var ao uproto.AuctionOpen
	if err := ao.Decode(gnet.NewReader(aucBytes[10:])); err != nil || ao.Roleid != 777 {
		t.Fatalf("auction_op body decode failed: %+v err=%v", ao, err)
	}
}
