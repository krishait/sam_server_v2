package gate

import (
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

type testFrame struct {
	typeID  uint32
	payload []byte
}

func readPlainFrame(conn net.Conn, timeout time.Duration) (testFrame, error) {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	var buf []byte
	tmp := make([]byte, 4096)
	for {
		tid, p, n, err := tryDecodeFrame(buf)
		if err != nil {
			return testFrame{}, err
		}
		if n > 0 {
			return testFrame{typeID: tid, payload: p}, nil
		}
		k, err := conn.Read(tmp)
		if err != nil {
			return testFrame{}, err
		}
		buf = append(buf, tmp[:k]...)
	}
}

type encryptedTestClient struct {
	conn   net.Conn
	icrypt *ARCFour          // encrypts C2S (matching server inbound ARCFour)
	ocrypt *MPPCDecompressor // decrypts S2C (matching server outbound CompressARCFour)
	orc4   *ARCFour
	rawBuf []byte
	decBuf []byte
}

func (c *encryptedTestClient) sendPlain(typeID uint32, msg gnetEncoder) error {
	w := gnet.NewWriter(64)
	if msg != nil {
		msg.Encode(w)
	}
	return writeAll(c.conn, encodeFrame(typeID, w.Bytes()))
}

func (c *encryptedTestClient) sendEncrypted(typeID uint32, payload []byte) error {
	raw := encodeFrame(typeID, payload)
	enc := make([]byte, len(raw))
	c.icrypt.XORKeyStream(enc, raw)
	return writeAll(c.conn, enc)
}

func (c *encryptedTestClient) sendEncryptedProto(typeID uint32, msg gnetEncoder) error {
	w := gnet.NewWriter(64)
	if msg != nil {
		msg.Encode(w)
	}
	return c.sendEncrypted(typeID, w.Bytes())
}

func (c *encryptedTestClient) recvPlain(timeout time.Duration) (testFrame, error) {
	_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
	tmp := make([]byte, 4096)
	for {
		tid, p, n, err := tryDecodeFrame(c.rawBuf)
		if err != nil {
			return testFrame{}, err
		}
		if n > 0 {
			c.rawBuf = c.rawBuf[n:]
			return testFrame{typeID: tid, payload: p}, nil
		}
		k, err := c.conn.Read(tmp)
		if err != nil {
			return testFrame{}, err
		}
		c.rawBuf = append(c.rawBuf, tmp[:k]...)
	}
}

func (c *encryptedTestClient) recvEncrypted(timeout time.Duration) (testFrame, error) {
	_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
	tmp := make([]byte, 4096)
	for {
		tid, p, n, err := tryDecodeFrame(c.decBuf)
		if err != nil {
			return testFrame{}, err
		}
		if n > 0 {
			c.decBuf = c.decBuf[n:]
			return testFrame{typeID: tid, payload: p}, nil
		}
		var chunk []byte
		if len(c.rawBuf) > 0 {
			chunk = c.rawBuf
			c.rawBuf = nil
		} else {
			k, err := c.conn.Read(tmp)
			if err != nil {
				return testFrame{}, err
			}
			chunk = tmp[:k]
		}
		decRC4 := make([]byte, len(chunk))
		c.orc4.XORKeyStream(decRC4, chunk)
		plain := c.ocrypt.Update(decRC4)
		c.decBuf = append(c.decBuf, plain...)
	}
}

type mockPeerConn struct {
	mu   sync.Mutex
	conn net.Conn
	buf  []byte
}

func (m *mockPeerConn) recv(timeout time.Duration) (testFrame, error) {
	_ = m.conn.SetReadDeadline(time.Now().Add(timeout))
	tmp := make([]byte, 4096)
	for {
		tid, p, n, err := tryDecodeFrame(m.buf)
		if err != nil {
			return testFrame{}, err
		}
		if n > 0 {
			m.buf = m.buf[n:]
			return testFrame{typeID: tid, payload: p}, nil
		}
		k, err := m.conn.Read(tmp)
		if err != nil {
			return testFrame{}, err
		}
		m.buf = append(m.buf, tmp[:k]...)
	}
}

func (m *mockPeerConn) send(typeID uint32, msg gnetEncoder) error {
	w := gnet.NewWriter(64)
	if msg != nil {
		msg.Encode(w)
	}
	return m.sendRaw(typeID, w.Bytes())
}

func (m *mockPeerConn) sendRaw(typeID uint32, payload []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return writeAll(m.conn, encodeFrame(typeID, payload))
}

func TestLoadConfigAndIDs(t *testing.T) {
	ids, err := ParseGateIDs("")
	if err != nil || len(ids) != 6 || ids[0] != 1 || ids[5] != 6 {
		t.Fatalf("ParseGateIDs default = %v, %v", ids, err)
	}
	dir := t.TempDir()
	confPath := filepath.Join(dir, "gamesys.conf")
	ini := `
; comment
[CtrlClient]
address = 127.0.0.1
port = 31100

[GateServer1]
address = 0.0.0.0
port = 39000
max_accounts = 3000
halflogin_accounts = 6000
client_version = 210

[LineServer1]
address = 0.0.0.0
port = 31301
`
	if err := os.WriteFile(confPath, []byte(ini), 0644); err != nil {
		t.Fatal(err)
	}
	cfgs, err := LoadConfig(confPath, []int{1})
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if len(cfgs) != 1 || cfgs[0].GateListen != "0.0.0.0:39000" || cfgs[0].LineListen != "0.0.0.0:31301" || cfgs[0].CtrlAddr != "127.0.0.1:31100" || cfgs[0].ClientVersion != 210 {
		t.Fatalf("unexpected cfg: %+v", cfgs[0])
	}
}

func TestGateEndToEndFlow(t *testing.T) {
	// 1. Start mock Ctrl TCP listener.
	ctrlLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ctrlLn.Close()

	ctrlAccepted := make(chan *mockPeerConn, 1)
	go func() {
		conn, err := ctrlLn.Accept()
		if err == nil {
			ctrlAccepted <- &mockPeerConn{conn: conn}
		}
	}()

	// 2. Start GateServer (instance 5).
	srv := NewGateServer(InstanceConfig{
		ID:                5,
		GateListen:        "127.0.0.1:0",
		LineListen:        "127.0.0.1:0",
		CtrlAddr:          ctrlLn.Addr().String(),
		MaxAccounts:       3000,
		HalfLoginAccounts: 6000,
		ClientVersion:     210,
		TCPNoDelay:        true,
	})
	if err := srv.Start(); err != nil {
		t.Fatalf("srv.Start: %v", err)
	}
	defer srv.Close()

	var ctrlPeer *mockPeerConn
	select {
	case ctrlPeer = <-ctrlAccepted:
		defer ctrlPeer.conn.Close()
	case <-time.After(3 * time.Second):
		t.Fatal("ctrl accept timeout")
	}

	// 3. Ctrl -> ConfigGate & AnnounceServerAttribute.
	if err := ctrlPeer.send(uproto.TypeConfigGate, &uproto.ConfigGate{
		DebugMode:         1,
		GameID:            520038,
		ClusterID:         2,
		DataDataVersion:   229089,
		DataStructVersion: 1,
		TaskDataVersion:   231332,
		TaskStructVersion: 101,
	}); err != nil {
		t.Fatal(err)
	}
	fr, err := ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeConfigGateRe {
		t.Fatalf("expected ConfigGate_Re, got %+v err=%v", fr.typeID, err)
	}
	var cfgRe uproto.ConfigGateRe
	if err := cfgRe.Decode(gnet.NewReader(fr.payload)); err != nil || cfgRe.GateVersion != 17859 {
		t.Fatalf("bad ConfigGate_Re: %+v err=%v", cfgRe, err)
	}
	_ = ctrlPeer.send(uproto.TypeAnnounceServerAttr, &uproto.AnnounceServerAttribute{Attr: 0, FuncMask: 0x74cfe})

	// 4. Connect mock GameServer line (id=5) and send LineRegister.
	lineConn, err := net.Dial("tcp", srv.LineAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer lineConn.Close()
	linePeer := &mockPeerConn{conn: lineConn}

	if err := linePeer.send(uproto.TypeLineRegister, &uproto.LineRegister{
		ID:          5,
		Attr:        0,
		PlayerLimit: 1000,
		LineInfo:    uproto.LineInfo{ID: 5, Name: []byte("S5A"), Load: 0},
	}); err != nil {
		t.Fatal(err)
	}
	fr, err = linePeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeLineRegister {
		t.Fatalf("expected LineRegister echo, got %d err=%v", fr.typeID, err)
	}
	var lrEcho uproto.LineRegister
	if err := lrEcho.Decode(gnet.NewReader(fr.payload)); err != nil || lrEcho.ID != 5 {
		t.Fatalf("bad LineRegister echo: %+v err=%v", lrEcho, err)
	}

	// Ctrl handles GetLinePlayerLimit RPC issued upon LineRegister.
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeGetLinePlayerLimit {
		t.Fatalf("expected GetLinePlayerLimit RPC, got %d err=%v", fr.typeID, err)
	}
	r := gnet.NewReader(fr.payload)
	rpcXID := r.U32()
	w := gnet.NewWriter(32)
	w.U32(rpcXID & 0x7fffffff)
	(&uproto.GetLinePlayerLimitRes{
		Limits: []uproto.LinePlayerLimit{{LineID: 5, CurNum: 10, MaxNum: 1000}},
	}).Encode(w)
	_ = ctrlPeer.sendRaw(uproto.TypeGetLinePlayerLimit, w.Bytes())

	// Poll briefly until LineList cache reflects load=1.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ll := srv.Line().GetLineList()
		if len(ll) == 1 && ll[0].Load == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if ll := srv.Line().GetLineList(); len(ll) != 1 || ll[0].ID != 5 || ll[0].Load != 1 {
		t.Fatalf("unexpected LineList cache: %+v", ll)
	}
	if rc := srv.Line().CheckLineLimit(5); rc != 0 {
		t.Fatalf("CheckLineLimit(5) = %d, want 0", rc)
	}
	if rc := srv.Line().CheckLineLimit(99); rc != -2 {
		t.Fatalf("CheckLineLimit(99) = %d, want -2", rc)
	}

	// 5. Connect encrypted Game Client and perform Challenge -> CommonResponse -> CommonAuth -> KeyExchange.
	cliConn, err := net.Dial("tcp", srv.ClientAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer cliConn.Close()
	cli := &encryptedTestClient{conn: cliConn, ocrypt: NewMPPCDecompressor()}

	fr, err = cli.recvPlain(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeChallenge {
		t.Fatalf("expected Challenge, got %d err=%v", fr.typeID, err)
	}
	var ch uproto.Challenge
	if err := ch.Decode(gnet.NewReader(fr.payload)); err != nil || ch.Version != 210 || ch.FuncMask != 0x74cfe {
		t.Fatalf("bad Challenge: %+v err=%v", ch, err)
	}

	if err := cli.sendPlain(uproto.TypeCommonResponse, &uproto.CommonResponse{
		ChannelID: 1,
		UID:       []byte("uid_test_1"),
		Token:     []byte("tok"),
		Device:    []byte("Chrome 152"),
		Mac:       []byte{0x27, 0x4b, 0x68, 0x19, 0x2b, 0x05},
	}); err != nil {
		t.Fatal(err)
	}

	// Ctrl answers CommonAuth RPC.
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeCommonAuth {
		t.Fatalf("expected CommonAuth RPC, got %d err=%v", fr.typeID, err)
	}
	r = gnet.NewReader(fr.payload)
	authXID := r.U32()
	w = gnet.NewWriter(32)
	w.U32(authXID & 0x7fffffff)
	(&uproto.CommonAuthRes{Retcode: 0, Accountid: []byte("uid_test_1")}).Encode(w)
	_ = ctrlPeer.sendRaw(uproto.TypeCommonAuth, w.Bytes())

	// Client receives plaintext KeyExchange, installs ARCFour inbound cipher, sends encrypted KeyExchange.
	fr, err = cli.recvPlain(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeKeyExchange {
		t.Fatalf("expected KeyExchange, got %d err=%v", fr.typeID, err)
	}
	var kxSrv uproto.KeyExchange
	if err := kxSrv.Decode(gnet.NewReader(fr.payload)); err != nil {
		t.Fatal(err)
	}
	cli.icrypt, err = NewARCFour(HMACMD5(nil, kxSrv.Nonce))
	if err != nil {
		t.Fatal(err)
	}
	cliNonce := []byte("0123456789abcdef")
	cli.orc4, err = NewARCFour(HMACMD5(nil, cliNonce))
	if err != nil {
		t.Fatal(err)
	}
	if err := cli.sendEncryptedProto(uproto.TypeKeyExchange, &uproto.KeyExchange{Nonce: cliNonce}); err != nil {
		t.Fatal(err)
	}

	// Client receives encrypted+compressed LineList (12).
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeLineList {
		t.Fatalf("expected encrypted LineList, got %d err=%v", fr.typeID, err)
	}
	var ll uproto.LineList
	if err := ll.Decode(gnet.NewReader(fr.payload)); err != nil || len(ll.Linelist) != 1 || ll.Linelist[0].ID != 5 {
		t.Fatalf("bad LineList: %+v err=%v", ll, err)
	}

	// Ctrl receives AccountLogin RPC; simulate OnlineAnnounce arriving BEFORE AccountLoginRes (live server order).
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeAccountLogin {
		t.Fatalf("expected AccountLogin RPC, got %d err=%v", fr.typeID, err)
	}
	r = gnet.NewReader(fr.payload)
	loginXID := r.U32()
	var accLoginReq uproto.AccountLoginReq
	if err := accLoginReq.Decode(r); err != nil {
		t.Fatal(err)
	}
	cliSID := accLoginReq.UclientSid

	_ = ctrlPeer.send(uproto.TypeOnlineAnnounce, &uproto.OnlineAnnounce{
		Accountid:  []byte("uid_test_1"),
		UclientSid: cliSID,
		ClusterID:  2,
	})
	w = gnet.NewWriter(32)
	w.U32(loginXID & 0x7fffffff)
	(&uproto.AccountLoginRes{Retcode: 0}).Encode(w)
	_ = ctrlPeer.sendRaw(uproto.TypeAccountLogin, w.Bytes())

	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeOnlineAnnounce {
		t.Fatalf("expected OnlineAnnounce, got %d err=%v", fr.typeID, err)
	}

	// Allow AccountLoginRes callback to clear halfloginset cleanly.
	time.Sleep(50 * time.Millisecond)

	// Client echoes LineList_Re (13) before RoleList.
	if err := cli.sendEncrypted(uproto.TypeLineListRe, []byte{0}); err != nil {
		t.Fatal(err)
	}

	// 6. Multi-slot RoleList (handle=0 -> handle=1 -> handle=-1) -> SelectRole -> PlayerLogin_Re -> EnterWorld.
	if err := cli.sendEncryptedProto(uproto.TypeRoleList, &uproto.RoleList{Accountid: []byte("uid_test_1"), Handle: 0}); err != nil {
		t.Fatal(err)
	}
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeRoleList {
		t.Fatalf("expected RoleList(0) on ctrl, got %d err=%v", fr.typeID, err)
	}
	w = gnet.NewWriter(32)
	w.I32(0)
	w.I32(0) // handle=0 -> must keep WaitRoleList state
	w.Octets([]byte("uid_test_1"))
	w.U32(cliSID)
	w.Bool(false)
	_ = ctrlPeer.sendRaw(uproto.TypeRoleListRe, w.Bytes())
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeRoleListRe {
		t.Fatalf("expected RoleList_Re(0) on client, got %d err=%v", fr.typeID, err)
	}
	rr := gnet.NewReader(fr.payload)
	_ = rr.I32()
	_ = rr.I32()
	_ = rr.Octets()
	if gotZeroSID := rr.U32(); gotZeroSID != 0 {
		t.Fatalf("RoleList_Re uclient_sid on wire = %d, want 0", gotZeroSID)
	}

	if err := cli.sendEncryptedProto(uproto.TypeRoleList, &uproto.RoleList{Accountid: []byte("uid_test_1"), Handle: 1}); err != nil {
		t.Fatal(err)
	}
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeRoleList {
		t.Fatalf("expected RoleList(1) on ctrl, got %d err=%v", fr.typeID, err)
	}
	w = gnet.NewWriter(32)
	w.I32(0)
	w.I32(-1) // handle=-1 -> transitions to SelectRole
	w.Octets([]byte("uid_test_1"))
	w.U32(cliSID)
	w.Bool(false)
	_ = ctrlPeer.sendRaw(uproto.TypeRoleListRe, w.Bytes())
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeRoleListRe {
		t.Fatalf("expected RoleList_Re(-1) on client, got %d err=%v", fr.typeID, err)
	}

	const roleID int64 = 65539
	_ = cli.sendEncryptedProto(uproto.TypeSelectRole, &uproto.SelectRole{Roleid: roleID, LineID: 5})
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypePlayerLogin {
		t.Fatalf("expected PlayerLogin on ctrl, got %d err=%v", fr.typeID, err)
	}
	_ = ctrlPeer.send(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result:     0,
		Roleid:     roleID,
		SrcLineID:  5,
		UclientSid: cliSID,
		WorldTid:   1,
	})
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeSelectRoleRe {
		t.Fatalf("expected SelectRole_Re on client, got %d err=%v", fr.typeID, err)
	}

	_ = cli.sendEncryptedProto(uproto.TypeEnterWorld, &uproto.EnterWorld{Roleid: roleID})
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeEnterWorld {
		t.Fatalf("expected EnterWorld on ctrl, got %d err=%v", fr.typeID, err)
	}

	// 7. In-world: PingCounter, LineData <-> LineServer, BroadcastProtocol, Generic C2S/S2C, ProxyRpc.
	_ = cli.sendEncryptedProto(uproto.TypePingCounter, &uproto.PingCounter{Counter: 42.5})
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypePingCounter {
		t.Fatalf("expected PingCounter echo, got %d err=%v", fr.typeID, err)
	}

	_ = cli.sendEncryptedProto(uproto.TypeLineData, &uproto.LineData{Data: []byte("hello-gs")})
	fr, err = linePeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeC2SLineData {
		t.Fatalf("expected C2SLineData on line, got %d err=%v", fr.typeID, err)
	}
	var c2sLD uproto.C2SLineData
	if err := c2sLD.Decode(gnet.NewReader(fr.payload)); err != nil || c2sLD.Roleid != roleID || string(c2sLD.Data) != "hello-gs" {
		t.Fatalf("bad C2SLineData: %+v err=%v", c2sLD, err)
	}

	// Admin panel: a gs command injected for the role goes out the same way.
	mgr := &Manager{servers: []*GateServer{srv}}
	if _, _, err := mgr.AdminInjectLineData(roleID+1, []byte{1, 2}); err != ErrRoleNotOnGate {
		t.Fatalf("inject for unknown role: %v", err)
	}
	if gid, lid, err := mgr.AdminInjectLineData(roleID, []byte("admin-cmd")); err != nil || gid != srv.cfg.ID || lid != 5 {
		t.Fatalf("inject: gate %d line %d err %v", gid, lid, err)
	}
	fr, err = linePeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeC2SLineData {
		t.Fatalf("expected injected C2SLineData on line, got %d err=%v", fr.typeID, err)
	}
	c2sLD = uproto.C2SLineData{}
	if err := c2sLD.Decode(gnet.NewReader(fr.payload)); err != nil || c2sLD.Roleid != roleID || c2sLD.UclientSid != cliSID || string(c2sLD.Data) != "admin-cmd" {
		t.Fatalf("bad injected C2SLineData: %+v err=%v", c2sLD, err)
	}

	// With the debug switch on, a player's debug command (2008 "trans") is
	// dropped, a normal command passes, and the admin's own command still goes.
	mgr.SetBlockDebugCmds(true)
	if !mgr.BlockDebugCmds() {
		t.Fatal("switch not on")
	}
	_ = cli.sendEncryptedProto(uproto.TypeLineData, &uproto.LineData{Data: []byte{0xd8, 0x07, 9, 0, 0, 0}})
	_ = cli.sendEncryptedProto(uproto.TypeLineData, &uproto.LineData{Data: []byte{0xca, 0x03, 1}}) // 970 league_rename
	for _, want := range []string{"\xca\x03\x01", "\xd8\x07admin"} {
		if want == "\xd8\x07admin" {
			if _, _, err := mgr.AdminInjectLineData(roleID, []byte(want)); err != nil {
				t.Fatalf("admin inject with block on: %v", err)
			}
		}
		fr, err = linePeer.recv(3 * time.Second)
		if err != nil || fr.typeID != uproto.TypeC2SLineData {
			t.Fatalf("expected C2SLineData, got %d err=%v", fr.typeID, err)
		}
		c2sLD = uproto.C2SLineData{}
		if err := c2sLD.Decode(gnet.NewReader(fr.payload)); err != nil || string(c2sLD.Data) != want {
			t.Fatalf("line got %x, want %x (blocked debug command leaked?)", c2sLD.Data, want)
		}
	}
	mgr.SetBlockDebugCmds(false)

	_ = linePeer.send(uproto.TypeS2CLineData, &uproto.C2SLineData{
		Roleid:     roleID,
		UclientSid: cliSID,
		Data:       []byte("from-gs"),
	})
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeLineData {
		t.Fatalf("expected S2C LineData on client, got %d err=%v", fr.typeID, err)
	}

	// Generic C2S forward (129 GetPlayerBaseInfo): Verify uclient_sid gets patched in-place.
	w = gnet.NewWriter(16)
	w.I64(roleID)
	w.U32(999999) // bogus client-supplied sid
	_ = cli.sendEncrypted(129, w.Bytes())
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != 129 {
		t.Fatalf("expected forwarded 129 on ctrl, got %d err=%v", fr.typeID, err)
	}
	r = gnet.NewReader(fr.payload)
	gotRole := r.I64()
	gotSID := r.U32()
	if gotRole != roleID || gotSID != cliSID {
		t.Fatalf("patched 129 got role=%d sid=%d, want role=%d sid=%d", gotRole, gotSID, roleID, cliSID)
	}

	// ProxyRpc relay (TeamApplyRqst = 605).
	w = gnet.NewWriter(32)
	w.U32(0x80000123) // ctrl XID
	w.I64(roleID)
	w.Octets([]byte("Applicant"))
	w.U8(1)
	w.U8(10)
	w.I32(100)
	w.U32(cliSID)
	_ = ctrlPeer.sendRaw(uproto.TypeTeamApplyRqst, w.Bytes())
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeTeamApplyRqst {
		t.Fatalf("expected ProxyRpc 605 on client, got %d err=%v", fr.typeID, err)
	}
	cliProxyXID := binary.BigEndian.Uint32(fr.payload[:4]) & 0x7fffffff
	w = gnet.NewWriter(8)
	w.U32(cliProxyXID)
	w.I32(0)
	_ = cli.sendEncrypted(uproto.TypeTeamApplyRqst, w.Bytes())
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeTeamApplyRqst {
		t.Fatalf("expected ProxyRpc response on ctrl, got %d err=%v", fr.typeID, err)
	}
	if got := binary.BigEndian.Uint32(fr.payload[:4]); got != 0x00000123 {
		t.Fatalf("restored ctrl XID = 0x%x, want 0x123", got)
	}

	// BroadcastProtocol unwrap.
	inner := encodeFrame(uproto.TypeWorldChat, []byte("payload-world"))
	_ = ctrlPeer.send(uproto.TypeBroadcastProtocol, &uproto.BroadcastProtocol{Proto: inner})
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeWorldChat {
		t.Fatalf("expected unwrapped BroadcastProtocol -> WorldChat, got %d err=%v", fr.typeID, err)
	}

	// ChatBroadCast (108) from ctrl -> ChatMessage (113) to online clients with identical payload.
	chatPayload := []byte("chat-broadcast-payload")
	_ = ctrlPeer.sendRaw(uproto.TypeChatBroadCast, chatPayload)
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeChatMessage || string(fr.payload) != string(chatPayload) {
		t.Fatalf("expected ChatMessage(113) with %q, got id=%d payload=%q err=%v", chatPayload, fr.typeID, fr.payload, err)
	}

	// ChatMultiCast (105) from ctrl -> ChatMessage (113) to targeted online player.
	_ = ctrlPeer.send(uproto.TypeChatMultiCast, &uproto.ChatMultiCast{
		Playerlist: []uproto.Player{{Roleid: roleID, UclientSid: cliSID}},
		Channel:    2,
		SrcRoleid:  roleID,
		Msg:        []byte("guild-msg"),
	})
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeChatMessage {
		t.Fatalf("expected ChatMessage(113) from ChatMultiCast, got id=%d err=%v", fr.typeID, err)
	}
	var cm uproto.ChatMessage
	if err := cm.Decode(gnet.NewReader(fr.payload)); err != nil || string(cm.Msg) != "guild-msg" {
		t.Fatalf("bad ChatMessage decoded: %+v err=%v", cm, err)
	}

	// GetLineList -> must reply with TypeLineList (12), NOT TypeLineListRe (13).
	_ = cli.sendEncryptedProto(uproto.TypeGetLineList, nil)
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeLineList {
		t.Fatalf("expected TypeLineList(12) for GetLineList, got %d err=%v", fr.typeID, err)
	}
	var gotLL uproto.LineList
	if err := gotLL.Decode(gnet.NewReader(fr.payload)); err != nil || len(gotLL.Linelist) != 1 || gotLL.Linelist[0].ID != 5 {
		t.Fatalf("bad GetLineList LineList: %+v err=%v", gotLL, err)
	}

	// PlayerChangeLine_Re(Retcode=0) -> StateReadyGame + ignore=true -> drops stale LineData, allows EnterWorld -> clears ignore.
	_ = ctrlPeer.send(uproto.TypePlayerChangeLineRe, &uproto.PlayerChangeLineRe{
		Retcode:    0,
		Roleid:     roleID,
		UclientSid: cliSID,
		LineID:     5,
		WorldTid:   1,
	})
	fr, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypePlayerChangeLineRe {
		t.Fatalf("expected PlayerChangeLine_Re on client, got %d err=%v", fr.typeID, err)
	}
	// Stale LineData (disallowed in StateReadyGame) must be ignored without closing session.
	_ = cli.sendEncryptedProto(uproto.TypeLineData, &uproto.LineData{Data: []byte("stale")})
	// Allowed EnterWorld in StateReadyGame must transition back to StateDataExchgServer & clear ignore.
	_ = cli.sendEncryptedProto(uproto.TypeEnterWorld, &uproto.EnterWorld{Roleid: roleID})
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeEnterWorld {
		t.Fatalf("expected EnterWorld after PlayerChangeLine_Re, got %d err=%v", fr.typeID, err)
	}
	if sess := srv.getSession(cliSID); sess == nil || sess.state != StateDataExchgServer || sess.ignore {
		t.Fatalf("after EnterWorld post-switch expected StateDataExchgServer & ignore=false, got sess=%+v", sess)
	}

	// 8. Ctrl sends DisconnectPlayer (144) -> Gate closes client session -> StatusAnnounce{Status: 0} on Ctrl.
	_ = ctrlPeer.send(uproto.TypeDisconnectPlayer, &uproto.DisconnectPlayer{
		Roleid:     roleID,
		UclientSid: cliSID,
	})
	fr, err = ctrlPeer.recv(3 * time.Second)
	if err != nil || fr.typeID != uproto.TypeStatusAnnounce {
		t.Fatalf("expected StatusAnnounce after DisconnectPlayer, got %d err=%v", fr.typeID, err)
	}
	var sa uproto.StatusAnnounce
	if err := sa.Decode(gnet.NewReader(fr.payload)); err != nil || sa.Status != 0 || sa.UclientSid != cliSID {
		t.Fatalf("bad StatusAnnounce: %+v err=%v", sa, err)
	}
}

func TestInGameSessionDoesNotExpireAfter120sWhenActive(t *testing.T) {
	srv := NewGateServer(InstanceConfig{ID: 1})
	now := time.Now()

	// 1. Active in-game session (StateDataExchgServer) entered > 5 minutes ago,
	// with recent lastRecvAt & aliveUntil -> must NOT be closed.
	sActive1, sActive2 := net.Pipe()
	defer sActive1.Close()
	defer sActive2.Close()
	sessActive := &ClientSession{
		sid:            101,
		conn:           sActive1,
		state:          StateDataExchgServer,
		stateEnteredAt: now.Add(-5 * time.Minute),
		lastRecvAt:     now.Add(-10 * time.Second),
		aliveUntil:     now.Add(60 * time.Second),
	}

	// 2. Inactive in-game session (lastRecvAt >= 120s) -> must be closed.
	sIdle1, sIdle2 := net.Pipe()
	defer sIdle1.Close()
	defer sIdle2.Close()
	sessIdle := &ClientSession{
		sid:            102,
		conn:           sIdle1,
		state:          StateDataExchgServer,
		stateEnteredAt: now.Add(-5 * time.Minute),
		lastRecvAt:     now.Add(-130 * time.Second),
		aliveUntil:     now.Add(60 * time.Second),
	}

	// 3. Transient handshake session (StateConnected > 60s since stateEnteredAt) even with recent lastRecvAt -> must be closed.
	sHand1, sHand2 := net.Pipe()
	defer sHand1.Close()
	defer sHand2.Close()
	sessHand := &ClientSession{
		sid:            103,
		conn:           sHand1,
		state:          StateConnected,
		stateEnteredAt: now.Add(-65 * time.Second),
		lastRecvAt:     now.Add(-5 * time.Second),
	}

	srv.mu.Lock()
	srv.sessions[sessActive.sid] = sessActive
	srv.sessions[sessIdle.sid] = sessIdle
	srv.sessions[sessHand.sid] = sessHand
	srv.mu.Unlock()

	srv.checkSessionTimeouts(now)

	// Active session's pipe peer must still be open (Read blocks until deadline, not EOF).
	_ = sActive2.SetReadDeadline(time.Now().Add(30 * time.Millisecond))
	buf := make([]byte, 8)
	if _, err := sActive2.Read(buf); err == nil {
		t.Fatal("unexpected data on idle test pipe")
	} else if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
		t.Fatalf("active in-game session unexpectedly closed: %v", err)
	}

	// Idle in-game session and expired handshake session must be closed (immediate EOF).
	for _, tc := range []struct {
		name string
		peer net.Conn
	}{
		{"idle_ingame", sIdle2},
		{"transient_handshake", sHand2},
	} {
		_ = tc.peer.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		if _, err := tc.peer.Read(buf); err == nil {
			t.Fatalf("%s session unexpectedly stayed open", tc.name)
		} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
			t.Fatalf("%s session timed out instead of closing", tc.name)
		}
	}
}

func TestLineServerSetLineLimitsPreservesLocalLines(t *testing.T) {
	ls := NewLineServer(InstanceConfig{ID: 1, LineListen: "127.0.0.1:0"}, nil)
	for _, id := range []int32{1, 2, 3, 4, 5} {
		c1, c2 := net.Pipe()
		t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
		ls.lines[id] = &lineConn{
			lineID:      id,
			playerLimit: 3000,
			info:        uproto.LineInfo{ID: id, Name: uproto.EncodeUTF16LE("L")},
			conn:        c1,
		}
	}

	// Simulate Ctrl missing line 2 during startup race.
	ls.SetLineLimits([]uproto.LinePlayerLimit{
		{LineID: 5, CurNum: 10, MaxNum: 3000},
		{LineID: 1, CurNum: 30, MaxNum: 3000},
		{LineID: 3, CurNum: 0, MaxNum: 3000},
		{LineID: 4, CurNum: 0, MaxNum: 3000},
	})

	got := ls.GetLineList()
	if len(got) != 5 {
		t.Fatalf("len(GetLineList) = %d, want 5: %+v", len(got), got)
	}
	for i, wantID := range []int32{1, 2, 3, 4, 5} {
		if got[i].ID != wantID {
			t.Fatalf("got[%d].ID = %d, want %d", i, got[i].ID, wantID)
		}
	}
}

func TestGateKeyReestablishFlow(t *testing.T) {
	ctrlLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ctrlLn.Close()

	ctrlAcceptErr := make(chan error, 1)
	ctrlPeerCh := make(chan *mockPeerConn, 1)
	go func() {
		conn, err := ctrlLn.Accept()
		if err != nil {
			ctrlAcceptErr <- err
			return
		}
		ctrlPeerCh <- &mockPeerConn{conn: conn}
	}()

	gs := NewGateServer(InstanceConfig{
		ID:            1,
		GateListen:    "127.0.0.1:0",
		LineListen:    "127.0.0.1:0",
		CtrlAddr:      ctrlLn.Addr().String(),
		ClientVersion: 210,
	})
	if err := gs.Start(); err != nil {
		t.Fatal(err)
	}
	defer gs.Close()

	var ctrlPeer *mockPeerConn
	select {
	case err := <-ctrlAcceptErr:
		t.Fatal(err)
	case ctrlPeer = <-ctrlPeerCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for Gate->Ctrl connect")
	}

	// Register one GS line so lineListCache is populated.
	lineConn, err := net.Dial("tcp", gs.LineAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer lineConn.Close()
	linePeer := &mockPeerConn{conn: lineConn}
	if err := linePeer.send(uproto.TypeLineRegister, &uproto.LineRegister{
		ID:          1,
		Attr:        0,
		PlayerLimit: 1000,
		LineInfo:    uproto.LineInfo{ID: 1, Name: uproto.EncodeUTF16LE("Cross1")},
	}); err != nil {
		t.Fatal(err)
	}
	// Consume Ctrl GetLinePlayerLimit RPC issued upon LineRegister and respond.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		fr, err := ctrlPeer.recv(time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if fr.typeID == uproto.TypeGetLinePlayerLimit {
			r := gnet.NewReader(fr.payload)
			rpcXID := r.U32()
			w := gnet.NewWriter(32)
			w.U32(rpcXID & 0x7fffffff)
			(&uproto.GetLinePlayerLimitRes{
				Limits: []uproto.LinePlayerLimit{{LineID: 1, CurNum: 0, MaxNum: 1000}},
			}).Encode(w)
			_ = ctrlPeer.sendRaw(uproto.TypeGetLinePlayerLimit, w.Bytes())
			break
		}
	}

	// Client connects to Gate and receives Challenge (type 1).
	rawClient, err := net.Dial("tcp", gs.ClientAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer rawClient.Close()

	icKey := []byte("0123456789abcdef")
	ocKey := []byte("fedcba9876543210")
	clientIC, err := NewARCFour(icKey)
	if err != nil {
		t.Fatal(err)
	}
	clientORC4, err := NewARCFour(ocKey)
	if err != nil {
		t.Fatal(err)
	}
	cli := &encryptedTestClient{
		conn:   rawClient,
		icrypt: clientIC,
		orc4:   clientORC4,
		ocrypt: NewMPPCDecompressor(),
	}

	chFr, err := cli.recvPlain(3 * time.Second)
	if err != nil || chFr.typeID != uproto.TypeChallenge {
		t.Fatalf("Challenge err=%v tid=%d", err, chFr.typeID)
	}

	// Send KeyReestablish (type 756) while in StateConnected.
	aid := []byte("uid_reest")
	roleID := int64(778899)
	rnd := make([]byte, 32)
	for i := range rnd {
		rnd[i] = byte(i + 1)
	}
	if err := cli.sendPlain(uproto.TypeKeyReestablish, &uproto.KeyReestablish{
		Accountid:    aid,
		Roleid:       roleID,
		Flag:         1,
		PlatformType: 0,
		SrcClusterID: 2,
		Random:       rnd,
	}); err != nil {
		t.Fatal(err)
	}

	// Mock Ctrl handles PlayerIdentityMatch RPC (type 765).
	var matchXid uint32
	for {
		fr, err := ctrlPeer.recv(3 * time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if fr.typeID == uproto.TypePlayerIdentityMatch {
			r := gnet.NewReader(fr.payload)
			matchXid = r.U32()
			var req uproto.PlayerIdentityMatchReq
			if err := req.Decode(r); err != nil {
				t.Fatal(err)
			}
			if string(req.Accountid) != string(aid) || req.Roleid != roleID || len(req.Random) != 32 {
				t.Fatalf("unexpected PlayerIdentityMatchReq: %+v", req)
			}
			w := gnet.NewWriter(128)
			w.U32(matchXid & 0x7fffffff)
			(&uproto.PlayerIdentityMatchRes{
				Retcode:     0,
				IcryptKey:   icKey,
				OcryptKey:   ocKey,
				Accountname: []byte("reest_user"),
				ClusterId:   100,
			}).Encode(w)
			if err := ctrlPeer.sendRaw(uproto.TypePlayerIdentityMatch, w.Bytes()); err != nil {
				t.Fatal(err)
			}
			break
		}
	}

	// Client must receive encrypted OnlineAnnounce (type 4) with ClusterID=100.
	oaFr, err := cli.recvEncrypted(3 * time.Second)
	if err != nil {
		t.Fatalf("recvEncrypted OnlineAnnounce: %v", err)
	}
	if oaFr.typeID != uproto.TypeOnlineAnnounce {
		t.Fatalf("expected OnlineAnnounce (%d), got %d", uproto.TypeOnlineAnnounce, oaFr.typeID)
	}
	var oa uproto.OnlineAnnounce
	if err := oa.Decode(gnet.NewReader(oaFr.payload)); err != nil {
		t.Fatal(err)
	}
	if string(oa.Accountid) != string(aid) || oa.ClusterID != 100 {
		t.Fatalf("unexpected OnlineAnnounce: %+v", oa)
	}

	// Client sends SelectRole (type 8) encrypted under StateKeyReestablished -> Ctrl receives PlayerLogin (type 65).
	if err := cli.sendEncryptedProto(uproto.TypeSelectRole, &uproto.SelectRole{
		Roleid: roleID,
		LineID: 0,
		Flag:   1,
	}); err != nil {
		t.Fatal(err)
	}

	for {
		fr, err := ctrlPeer.recv(3 * time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if fr.typeID == uproto.TypePlayerLogin {
			var pl uproto.PlayerLogin
			if err := pl.Decode(gnet.NewReader(fr.payload)); err != nil {
				t.Fatal(err)
			}
			if pl.Roleid != roleID || pl.Flag != 1 {
				t.Fatalf("unexpected PlayerLogin: %+v", pl)
			}
			break
		}
	}
}

func TestChangeCSReSetsReadyCloseClearsAccountAndStopsBroadcasts(t *testing.T) {
	ctrlLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ctrlLn.Close()

	ctrlAccepted := make(chan *mockPeerConn, 1)
	go func() {
		conn, err := ctrlLn.Accept()
		if err == nil {
			ctrlAccepted <- &mockPeerConn{conn: conn}
		}
	}()

	srv := NewGateServer(InstanceConfig{
		ID:                2,
		GateListen:        "127.0.0.1:0",
		LineListen:        "127.0.0.1:0",
		CtrlAddr:          ctrlLn.Addr().String(),
		MaxAccounts:       3000,
		HalfLoginAccounts: 6000,
		ClientVersion:     210,
		TCPNoDelay:        true,
	})
	if err := srv.Start(); err != nil {
		t.Fatalf("srv.Start: %v", err)
	}
	defer srv.Close()

	var ctrlPeer *mockPeerConn
	select {
	case ctrlPeer = <-ctrlAccepted:
		defer ctrlPeer.conn.Close()
	case <-time.After(3 * time.Second):
		t.Fatal("ctrl accept timeout")
	}

	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	sid := uint32(2002)
	aid := []byte("acc_ccs")
	roleID := int64(4128768)
	sess := &ClientSession{
		sid:            sid,
		conn:           c1,
		state:          StateDataExchgServer,
		stateEnteredAt: time.Now(),
		lastRecvAt:     time.Now(),
		accountID:      aid,
	}
	srv.mu.Lock()
	srv.sessions[sid] = sess
	srv.mu.Unlock()
	srv.RoleLogin(sid, roleID, 1)
	srv.mu.Lock()
	srv.roleMap[roleID].Status = 5
	srv.mu.Unlock()

	w := gnet.NewWriter(64)
	(&uproto.ChangeCSRe{
		Retcode:      0,
		Accountid:    aid,
		Roleid:       roleID,
		Flag:         2,
		PlatformType: 0,
		Random:       []byte("rnd32"),
		DstClusterID: 5,
		UclientSid:   sid,
	}).Encode(w)

	done := make(chan struct{})
	go func() {
		srv.HandleCtrlProtocol(uproto.TypeChangeCSRe, w.Bytes())
		close(done)
	}()

	fr, err := readPlainFrame(c2, 2*time.Second)
	if err != nil {
		t.Fatalf("read ChangeCSRe: %v", err)
	}
	if fr.typeID != uproto.TypeChangeCSRe {
		t.Fatalf("expected TypeChangeCSRe (%d), got %d", uproto.TypeChangeCSRe, fr.typeID)
	}
	<-done

	sess.mu.Lock()
	rcAt := sess.readyCloseAt
	clearedAID := sess.accountID
	stStatus := sess.status
	sess.mu.Unlock()
	if rem := time.Until(rcAt); rem < 25*time.Second || rem > 35*time.Second {
		t.Fatalf("readyCloseAt remaining = %v, want ~30s", rem)
	}
	if len(clearedAID) != 0 {
		t.Fatalf("accountID not cleared after ChangeCSRe(0): %q", clearedAID)
	}
	if stStatus != 3 {
		t.Fatalf("session status = %d, want 3", stStatus)
	}

	srv.mu.RLock()
	rdStatus := srv.roleMap[roleID].Status
	srv.mu.RUnlock()
	if rdStatus != 3 {
		t.Fatalf("roleMap status = %d, want 3 (must not receive world broadcasts)", rdStatus)
	}

	// Closing session must not send StatusAnnounce(0) to ctrl.
	srv.onDelSession(sess)
	for {
		fr, err := ctrlPeer.recv(150 * time.Millisecond)
		if err != nil {
			break // timeout = nothing unexpected sent
		}
		if fr.typeID == uproto.TypeStatusAnnounce {
			t.Fatal("unexpected StatusAnnounce sent after ChangeCSRe(0) disconnect")
		}
	}
}

func TestReadyGameIgnoresPrematureLineData(t *testing.T) {
	ctrlLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ctrlLn.Close()

	ctrlAccepted := make(chan *mockPeerConn, 1)
	go func() {
		conn, err := ctrlLn.Accept()
		if err == nil {
			ctrlAccepted <- &mockPeerConn{conn: conn}
		}
	}()

	srv := NewGateServer(InstanceConfig{
		ID:                2,
		GateListen:        "127.0.0.1:0",
		LineListen:        "127.0.0.1:0",
		CtrlAddr:          ctrlLn.Addr().String(),
		MaxAccounts:       3000,
		HalfLoginAccounts: 6000,
		ClientVersion:     210,
		TCPNoDelay:        true,
	})
	if err := srv.Start(); err != nil {
		t.Fatalf("srv.Start: %v", err)
	}
	defer srv.Close()

	var ctrlPeer *mockPeerConn
	select {
	case ctrlPeer = <-ctrlAccepted:
		defer ctrlPeer.conn.Close()
	case <-time.After(3 * time.Second):
		t.Fatal("ctrl accept timeout")
	}

	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })

	const sid uint32 = 428
	const roleID int64 = 20578304
	sess := &ClientSession{
		sid:            sid,
		conn:           c1,
		state:          StateReadyGame,
		ignore:         false,
		inGame:         true,
		status:         3,
		roleID:         roleID,
		lineID:         1,
		stateEnteredAt: time.Now(),
		lastRecvAt:     time.Now(),
		accountID:      []byte("acc-re"),
	}
	srv.mu.Lock()
	srv.sessions[sid] = sess
	srv.mu.Unlock()

	ldW := gnet.NewWriter(8)
	(&uproto.LineData{Data: []byte{0x0c, 0x00}}).Encode(ldW)
	if ok := srv.handleClientFrame(sess, uproto.TypeLineData, ldW.Bytes()); !ok {
		t.Fatal("premature LineData in StateReadyGame with ignore=false closed the session")
	}

	ewW := gnet.NewWriter(16)
	(&uproto.EnterWorld{Roleid: roleID}).Encode(ewW)
	if ok := srv.handleClientFrame(sess, uproto.TypeEnterWorld, ewW.Bytes()); !ok {
		t.Fatal("EnterWorld after premature LineData failed")
	}
	fr, err := ctrlPeer.recv(2 * time.Second)
	if err != nil || fr.typeID != uproto.TypeEnterWorld {
		t.Fatalf("expected TypeEnterWorld on ctrl, got id=%d err=%v", fr.typeID, err)
	}
	sess.mu.Lock()
	st := sess.state
	sess.mu.Unlock()
	if st != StateDataExchgServer {
		t.Fatalf("state after EnterWorld = %v, want StateDataExchgServer", st)
	}
}
