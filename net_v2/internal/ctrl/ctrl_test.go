package ctrl

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"samnet/internal/config"
	"samnet/internal/gate"
	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/handler"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

func makeSignedToken(secret, uid string, exp int64, nonce string) []byte {
	hdr := fmt.Sprintf("%08x%-8.8s", uint32(exp), nonce)
	msg := uid + "|" + hdr
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(msg))
	sum := mac.Sum(nil)
	return []byte(hdr + hex.EncodeToString(sum[:24]))
}

func TestCtrlExtTokenVerification(t *testing.T) {
	dir := t.TempDir()
	secret := "test_hmac_secret_key_for_unit_test"

	enforceConf := filepath.Join(dir, "enforce.conf")
	if err := os.WriteFile(enforceConf, []byte("secret="+secret+"\nmode=enforce\nallow_matrix=0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ac, err := LoadCtrlExt(enforceConf)
	if err != nil {
		t.Fatalf("LoadCtrlExt: %v", err)
	}
	if ac.AllowMatrix() {
		t.Fatalf("AllowMatrix() = true, want false")
	}

	now := time.Unix(1_700_000_000, 0)
	goodTok := makeSignedToken(secret, "user123", now.Unix()+3600, "abcd1234")
	if allow, reason := ac.VerifyCommonAuth([]byte("user123"), goodTok, now); !allow {
		t.Fatalf("valid token rejected: %s", reason)
	}

	// Wrong UID
	if allow, _ := ac.VerifyCommonAuth([]byte("other_user"), goodTok, now); allow {
		t.Fatalf("mismatched uid unexpectedly allowed")
	}

	// Tampered MAC
	tampered := append([]byte(nil), goodTok...)
	if tampered[63] == 'a' {
		tampered[63] = 'b'
	} else {
		tampered[63] = 'a'
	}
	if allow, _ := ac.VerifyCommonAuth([]byte("user123"), tampered, now); allow {
		t.Fatalf("tampered token unexpectedly allowed")
	}

	// Expired token
	expiredTok := makeSignedToken(secret, "user123", now.Unix()-10, "abcd1234")
	if allow, _ := ac.VerifyCommonAuth([]byte("user123"), expiredTok, now); allow {
		t.Fatalf("expired token unexpectedly allowed")
	}

	// Legacy mode=log allows bad token and allow_matrix=1 permits MatrixPasswd
	logConf := filepath.Join(dir, "log.conf")
	if err := os.WriteFile(logConf, []byte("secret="+secret+"\nmode=log\nallow_matrix=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	acLog, err := LoadCtrlExt(logConf)
	if err != nil {
		t.Fatal(err)
	}
	if !acLog.AllowMatrix() {
		t.Fatalf("AllowMatrix() = false in mode=log/allow_matrix=1")
	}
	if allow, _ := acLog.VerifyCommonAuth([]byte("user123"), []byte("bad"), now); !allow {
		t.Fatalf("mode=log should allow invalid token with warning")
	}
}

func buildCDStream(entries []struct {
	key int32
	op  int32
	val cdValue
}) []byte {
	var out []byte
	var u4 [4]byte
	binary.LittleEndian.PutUint32(u4[:], uint32(len(entries)))
	out = append(out, u4[:]...)
	for _, e := range entries {
		binary.LittleEndian.PutUint32(u4[:], uint32(e.key))
		out = append(out, u4[:]...)
		binary.LittleEndian.PutUint32(u4[:], uint32(e.op))
		out = append(out, u4[:]...)
		out = append(out, encodeCDValue(e.val)...)
	}
	return out
}

func intCDVal(v int32) cdValue {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(v))
	return cdValue{typ: cdValInt, data: b[:]}
}

func TestCommonDataSyncAndPersist(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "cd.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	dbCfg := config.Default()
	dbH := handler.New(dbCfg, st)
	dbLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dbAddr := dbLn.Addr().String()
	_ = dbLn.Close()

	dbSrv := &gnetsrv.Server{Disp: dbH, MaxFrame: 16 << 20}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	defer dbSrv.Close()

	cCfg := DefaultConfig()
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = dbAddr
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = ""
	cCfg.HestiaAddr = ""

	srv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !srv.db.Connected() {
		time.Sleep(15 * time.Millisecond)
	}
	if !srv.db.Connected() {
		t.Fatal("ctrl failed to connect to db")
	}

	// Set key=10 to 100 in persistent DataType 1, then Add 25, then Inc -> 126.
	req1 := &uproto.CommonDataChangeReq{
		SessionKey: 1,
		DataType:   1,
		Data: buildCDStream([]struct {
			key int32
			op  int32
			val cdValue
		}{{key: 10, op: cdOpSet, val: intCDVal(100)}}),
	}
	res1 := srv.commonData.HandleChange(0, req1)
	if res1.Result != 0 {
		t.Fatalf("HandleChange set failed: %+v", res1)
	}

	req2 := &uproto.CommonDataChangeReq{
		SessionKey: 2,
		DataType:   1,
		Data: buildCDStream([]struct {
			key int32
			op  int32
			val cdValue
		}{
			{key: 10, op: cdOpAdd, val: intCDVal(25)},
			{key: 10, op: cdOpInc, val: intCDVal(0)},
		}),
	}
	res2 := srv.commonData.HandleChange(0, req2)
	if res2.Result != 0 {
		t.Fatalf("HandleChange add/inc failed: %+v", res2)
	}

	// Reload into a fresh CommonDataMan from DB and verify key 10 == 126.
	time.Sleep(50 * time.Millisecond)
	fresh := NewServer(cCfg, NewPermissiveAuthChecker())
	fresh.db = srv.db
	fresh.commonData.LoadFromDB()

	fresh.commonData.mu.RLock()
	gotVal, ok := fresh.commonData.spaces[1][10]
	fresh.commonData.mu.RUnlock()
	if !ok || gotVal.typ != cdValInt || len(gotVal.data) != 4 {
		t.Fatalf("reloaded CommonData[1][10] missing/bad: %+v ok=%v", gotVal, ok)
	}
	if v := int32(binary.LittleEndian.Uint32(gotVal.data)); v != 126 {
		t.Fatalf("reloaded CommonData[1][10] = %d, want 126", v)
	}
}

type testClientConn struct {
	conn   net.Conn
	icrypt *gate.ARCFour
	ocrypt *gate.MPPCDecompressor
	orc4   *gate.ARCFour
	rawBuf []byte
	decBuf []byte
}

func (c *testClientConn) sendPlain(typeID uint32, msg gnetEncoder) error {
	w := gnet.NewWriter(64)
	if msg != nil {
		msg.Encode(w)
	}
	return writeAll(c.conn, encodeFrame(typeID, w.Bytes()))
}

func (c *testClientConn) sendEncryptedProto(typeID uint32, msg gnetEncoder) error {
	w := gnet.NewWriter(64)
	if msg != nil {
		msg.Encode(w)
	}
	raw := encodeFrame(typeID, w.Bytes())
	enc := make([]byte, len(raw))
	c.icrypt.XORKeyStream(enc, raw)
	return writeAll(c.conn, enc)
}

func (c *testClientConn) recvPlain(timeout time.Duration) (uint32, []byte, error) {
	_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
	tmp := make([]byte, 4096)
	for {
		tid, p, n, err := tryDecodeFrame(c.rawBuf)
		if err != nil {
			return 0, nil, err
		}
		if n > 0 {
			c.rawBuf = c.rawBuf[n:]
			return tid, p, nil
		}
		k, err := c.conn.Read(tmp)
		if err != nil {
			return 0, nil, err
		}
		c.rawBuf = append(c.rawBuf, tmp[:k]...)
	}
}

func (c *testClientConn) recvEncrypted(timeout time.Duration) (uint32, []byte, error) {
	_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
	tmp := make([]byte, 4096)
	for {
		tid, p, n, err := tryDecodeFrame(c.decBuf)
		if err != nil {
			return 0, nil, err
		}
		if n > 0 {
			c.decBuf = c.decBuf[n:]
			return tid, p, nil
		}
		var chunk []byte
		if len(c.rawBuf) > 0 {
			chunk = c.rawBuf
			c.rawBuf = nil
		} else {
			k, err := c.conn.Read(tmp)
			if err != nil {
				return 0, nil, err
			}
			chunk = tmp[:k]
		}
		decRC4 := make([]byte, len(chunk))
		c.orc4.XORKeyStream(decRC4, chunk)
		plain := c.ocrypt.Update(decRC4)
		c.decBuf = append(c.decBuf, plain...)
	}
}

func encodeMsgForTest(m gnetEncoder) []byte {
	w := gnet.NewWriter(64)
	m.Encode(w)
	return w.Bytes()
}

func TestFullStackClientGateCtrlDBGS(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "full.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	const (
		testUID    = "uid_ctrl_full"
		testRoleID = int64(100001)
		testSecret = "full_stack_hmac_secret"
	)

	// Seed Account + Role + Unread Mail in SQLite store.
	now := int32(time.Now().Unix())
	err = st.WriteTx(func(tx *store.Tx) error {
		acc := uproto.Account{
			Rolelist:   []int64{testRoleID},
			CreateTime: now,
		}
		if err := tx.Put("account", uproto.KeyOctets([]byte(testUID)), encodeMsgForTest(&acc)); err != nil {
			return err
		}
		rb := uproto.RoleBase{
			Const0:     1,
			Id:         testRoleID,
			Name:       uproto.EncodeUTF16LE("CtrlHero"),
			Accountid:  []byte(testUID),
			Gender:     0,
			CreateTime: now,
			RenameTime: 1,
			Status:     uproto.BaseStatusDefault,
		}
		if err := tx.Put("base", uproto.KeyI64(testRoleID), encodeMsgForTest(&rb)); err != nil {
			return err
		}
		rd := uproto.RoleDetail{
			Const0:   1,
			Id:       testRoleID,
			Prof:     1,
			Level:    14,
			WorldTid: 1,
			Posx:     10.5,
			Posy:     20.5,
			Posz:     30.5,
		}
		if err := tx.Put("detail", uproto.KeyI64(testRoleID), encodeMsgForTest(&rd)); err != nil {
			return err
		}
		var bag uproto.RoleBag
		if err := tx.Put("bag", uproto.KeyI64(testRoleID), encodeMsgForTest(&bag)); err != nil {
			return err
		}
		var fl uproto.FriendList
		if err := tx.Put("friends", uproto.KeyI64(testRoleID), encodeMsgForTest(&fl)); err != nil {
			return err
		}
		mb := uproto.MailBox{
			Timestamp: int64(now),
			SysMails: []uproto.Mail{{
				Header: uproto.MailHeader{
					Id:         1001,
					SenderType: 2,
					Receiver:   int64(now) + 86400,
					Title:      uproto.EncodeUTF16LE("Welcome"),
					SendTime:   now,
					Attribute:  0x01, // unread
					SenderName: uproto.EncodeUTF16LE("System"),
				},
				Context: uproto.EncodeUTF16LE("Go Ctrl Stack Live!"),
			}},
		}
		return tx.Put("mailbox", uproto.KeyI64(testRoleID), encodeMsgForTest(&mb))
	})
	if err != nil {
		t.Fatalf("seed db: %v", err)
	}

	// 1. Start DB gnetsrv.
	dbLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dbAddr := dbLn.Addr().String()
	_ = dbLn.Close()
	dbSrv := &gnetsrv.Server{Disp: handler.New(config.Default(), st), MaxFrame: 16 << 20}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	defer dbSrv.Close()

	// 2. Start Ctrl with enforce ctrlext.
	extConf := filepath.Join(dir, "ctrlext.conf")
	if err := os.WriteFile(extConf, []byte("secret="+testSecret+"\nmode=enforce\nallow_matrix=0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ac, err := LoadCtrlExt(extConf)
	if err != nil {
		t.Fatal(err)
	}
	cCfg := DefaultConfig()
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = dbAddr
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = ""
	cCfg.HestiaAddr = ""
	ctrlSrv := NewServer(cCfg, ac)
	if err := ctrlSrv.Start(); err != nil {
		t.Fatal(err)
	}
	defer ctrlSrv.Close()

	// 3. Start GateServer #5 connected to Ctrl.
	gateSrv := gate.NewGateServer(gate.InstanceConfig{
		ID:                5,
		GateListen:        "127.0.0.1:0",
		LineListen:        "127.0.0.1:0",
		CtrlAddr:          ctrlSrv.gates.Addr().String(),
		MaxAccounts:       3000,
		HalfLoginAccounts: 6000,
		ClientVersion:     210,
		TCPNoDelay:        true,
	})
	if err := gateSrv.Start(); err != nil {
		t.Fatal(err)
	}
	defer gateSrv.Close()

	// Wait until Gate connected to Ctrl and Ctrl connected to DB.
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if ctrlSrv.gates.Count() == 1 && ctrlSrv.db.Connected() {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if ctrlSrv.gates.Count() != 1 || !ctrlSrv.db.Connected() {
		t.Fatalf("ctrl not ready: gates=%d db=%v", ctrlSrv.gates.Count(), ctrlSrv.db.Connected())
	}

	// 4. Connect mock GS line #5 to BOTH Ctrl and Gate.
	gsCtrlRaw, err := net.Dial("tcp", ctrlSrv.lines.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gsCtrlRaw.Close()
	gsCtrl := newPeerConn("mock-gs-ctrl", 1, gsCtrlRaw)

	gsGateRaw, err := net.Dial("tcp", gateSrv.LineAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gsGateRaw.Close()
	gsGate := newPeerConn("mock-gs-gate", 1, gsGateRaw)

	reg := &uproto.LineRegister{
		ID:                5,
		Attr:              0,
		PlayerLimit:       1000,
		LineInfo:          uproto.LineInfo{ID: 5, Name: []byte("S5A")},
		DataDataVersion:   cCfg.DataDataVersion,
		DataStructVersion: cCfg.DataStructVersion,
		TaskDataVersion:   cCfg.TaskDataVersion,
		TaskStructVersion: cCfg.TaskStructVersion,
	}
	_ = gsCtrl.SendProto(uproto.TypeLineRegister, reg)
	_ = gsGate.SendProto(uproto.TypeLineRegister, reg)

	// GS Ctrl goroutine handles PlayerLogin -> replies PlayerLogin_Re and captures EnterWorld.
	enterWorldSeen := make(chan int64, 1)
	var uclientSID atomic.Uint32
	go readPeerFrames(gsCtrl, func(tid uint32, payload []byte) {
		switch tid {
		case uproto.TypePlayerLogin:
			var pl uproto.PlayerLogin
			if decodeProto(payload, &pl) == nil {
				uclientSID.Store(pl.UclientSid)
				_ = gsCtrl.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
					Result:     0,
					Roleid:     pl.Roleid,
					SrcLineID:  0, // Real GS sends 0; Ctrl must rewrite to lineID (5)
					UclientSid: pl.UclientSid,
					Prof:       1,
					Level:      14,
					WorldTid:   1,
					X:          10.5,
					Y:          20.5,
					Z:          30.5,
					GateID:     pl.GateID,
				})
			}
		case uproto.TypeEnterWorldEx:
			var ew uproto.EnterWorld
			if decodeProto(payload, &ew) == nil {
				enterWorldSeen <- ew.Roleid
			}
		}
	})

	// Wait until line 5 is registered on both Ctrl and Gate.
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if ctrlSrv.lines.Count() == 1 && len(gateSrv.Line().GetLineList()) == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if ctrlSrv.lines.Count() != 1 || len(gateSrv.Line().GetLineList()) != 1 {
		t.Fatalf("line 5 not registered: ctrl=%d gate=%d", ctrlSrv.lines.Count(), len(gateSrv.Line().GetLineList()))
	}

	// 5. Connect encrypted Game Client -> Challenge -> CommonResponse -> KeyExchange.
	cliRaw, err := net.Dial("tcp", gateSrv.ClientAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer cliRaw.Close()
	cli := &testClientConn{conn: cliRaw, ocrypt: gate.NewMPPCDecompressor()}

	tid, _, err := cli.recvPlain(3 * time.Second)
	if err != nil || tid != uproto.TypeChallenge {
		t.Fatalf("expected Challenge, got %d err=%v", tid, err)
	}
	tok := makeSignedToken(testSecret, testUID, time.Now().Unix()+3600, "deadbeef")
	if err := cli.sendPlain(uproto.TypeCommonResponse, &uproto.CommonResponse{
		ChannelID: 1,
		UID:       []byte(testUID),
		Token:     tok,
		Device:    []byte("TestBrowser"),
		Mac:       []byte{1, 2, 3, 4, 5, 6},
	}); err != nil {
		t.Fatal(err)
	}

	tid, p, err := cli.recvPlain(3 * time.Second)
	if err != nil || tid != uproto.TypeKeyExchange {
		t.Fatalf("expected KeyExchange, got %d err=%v", tid, err)
	}
	var kx uproto.KeyExchange
	if err := kx.Decode(gnet.NewReader(p)); err != nil {
		t.Fatal(err)
	}
	cli.icrypt, _ = gate.NewARCFour(gate.HMACMD5(nil, kx.Nonce))
	cliNonce := []byte("0123456789abcdef")
	cli.orc4, _ = gate.NewARCFour(gate.HMACMD5(nil, cliNonce))
	if err := cli.sendEncryptedProto(uproto.TypeKeyExchange, &uproto.KeyExchange{Nonce: cliNonce}); err != nil {
		t.Fatal(err)
	}

	// Expect LineList + OnlineAnnounce.
	seenLineList, seenOnline := false, false
	for !seenLineList || !seenOnline {
		tid, _, err := cli.recvEncrypted(3 * time.Second)
		if err != nil {
			t.Fatalf("handshake recv failed: %v", err)
		}
		if tid == uproto.TypeLineList {
			seenLineList = true
		} else if tid == uproto.TypeOnlineAnnounce {
			seenOnline = true
		}
	}
	_ = cli.sendEncryptedProto(uproto.TypeLineListRe, nil)

	// 6. RoleList(-1) -> slot 0 -> RoleList(0) -> Handle=-1.
	if err := cli.sendEncryptedProto(uproto.TypeRoleList, &uproto.RoleList{Accountid: []byte(testUID), Handle: -1}); err != nil {
		t.Fatal(err)
	}
	tid, p, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || tid != uproto.TypeRoleListRe {
		t.Fatalf("expected RoleList_Re #1, got %d err=%v", tid, err)
	}
	var rl1 uproto.RoleListRe
	if err := decodeProto(p, &rl1); err != nil || rl1.Handle != 0 || rl1.Roleinfo.Id != testRoleID {
		t.Fatalf("unexpected RoleList_Re #1: %+v err=%v", rl1, err)
	}
	if err := cli.sendEncryptedProto(uproto.TypeRoleList, &uproto.RoleList{Accountid: []byte(testUID), Handle: 0}); err != nil {
		t.Fatal(err)
	}
	tid, p, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || tid != uproto.TypeRoleListRe {
		t.Fatalf("expected RoleList_Re #2, got %d err=%v", tid, err)
	}
	var rl2 uproto.RoleListRe
	if err := decodeProto(p, &rl2); err != nil || rl2.Handle != -1 {
		t.Fatalf("expected Handle=-1, got %+v err=%v", rl2, err)
	}

	// 7. SelectRole -> SelectRole_Re -> EnterWorld -> AnnounceNewMail.
	if err := cli.sendEncryptedProto(uproto.TypeSelectRole, &uproto.SelectRole{Roleid: testRoleID, LineID: 5}); err != nil {
		t.Fatal(err)
	}
	tid, p, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || tid != uproto.TypeSelectRoleRe {
		t.Fatalf("expected SelectRole_Re, got %d err=%v", tid, err)
	}
	var sr uproto.SelectRoleRe
	if err := decodeProto(p, &sr); err != nil || sr.Result != 0 || sr.LineID != 5 {
		t.Fatalf("bad SelectRole_Re: %+v err=%v", sr, err)
	}
	if err := cli.sendEncryptedProto(uproto.TypeEnterWorld, &uproto.EnterWorld{Roleid: testRoleID}); err != nil {
		t.Fatal(err)
	}
	select {
	case rid := <-enterWorldSeen:
		if rid != testRoleID {
			t.Fatalf("GS EnterWorld role=%d, want %d", rid, testRoleID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("GS EnterWorld timeout")
	}

	// Expect AnnounceNewMail(unread=1).
	tid, p, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || tid != uproto.TypeAnnounceNewMail {
		t.Fatalf("expected AnnounceNewMail, got %d err=%v", tid, err)
	}
	var anm uproto.AnnounceNewMail
	if err := decodeProto(p, &anm); err != nil || anm.UnreadCount != 1 {
		t.Fatalf("bad AnnounceNewMail: %+v err=%v", anm, err)
	}

	// 8. Client CheckNewMail -> AnnounceNewMail, and GS GetMailList -> client GetMailList_Re.
	if err := cli.sendEncryptedProto(uproto.TypeCheckNewMail, &uproto.CheckNewMail{Roleid: testRoleID}); err != nil {
		t.Fatal(err)
	}
	tid, p, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || tid != uproto.TypeAnnounceNewMail {
		t.Fatalf("expected CheckNewMail->AnnounceNewMail, got %d err=%v", tid, err)
	}
	if err := gsCtrl.SendProto(uproto.TypeGetMailList, &uproto.GetMailList{Roleid: testRoleID, UclientSid: uclientSID.Load()}); err != nil {
		t.Fatal(err)
	}
	tid, p, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || tid != uproto.TypeGetMailListRe {
		t.Fatalf("expected GetMailList_Re, got %d err=%v", tid, err)
	}
	var ml uproto.GetMailListRe
	if err := decodeProto(p, &ml); err != nil || ml.Retcode != 0 || len(ml.MailList) != 1 {
		t.Fatalf("bad GetMailList_Re: %+v err=%v", ml, err)
	}

	// 9. ChatBroadCast of a line (gogs chat.go) -> WorldChat with the name of the sender.
	if err := gsCtrl.SendProto(uproto.TypeChatBroadCast, &uproto.ChatBroadCast{
		Channel:   1,
		SrcRoleid: testRoleID,
		Msg:       uproto.EncodeUTF16LE("Hello Go Ctrl!"),
	}); err != nil {
		t.Fatal(err)
	}
	tid, p, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || tid != uproto.TypeWorldChat {
		t.Fatalf("expected WorldChat, got %d err=%v", tid, err)
	}
	var wc uproto.WorldChat
	if err := decodeProto(p, &wc); err != nil || wc.Roleid != testRoleID || len(wc.Name) == 0 || uproto.DecodeUTF16LE(wc.Msg) != "Hello Go Ctrl!" {
		t.Fatalf("bad WorldChat: %+v err=%v", wc, err)
	}

	// a win in the lucky draw ("role" 3) goes to the clients as it is (ChatMessage).
	if err := gsCtrl.SendProto(uproto.TypeChatBroadCast, &uproto.ChatBroadCast{Channel: 7, SrcRoleid: 3, Data: []byte{1, 2, 3, 4}}); err != nil {
		t.Fatal(err)
	}
	tid, p, err = cli.recvEncrypted(3 * time.Second)
	var cb uproto.ChatBroadCast
	if err != nil || tid != uproto.TypeChatMessage || decodeProto(p, &cb) != nil || cb.SrcRoleid != 3 || cb.Channel != 7 || len(cb.Data) != 4 {
		t.Fatalf("expected ChatMessage, got %d %+v err=%v", tid, cb, err)
	}

	// 10. Verify full map/line switch roundtrip: GS PlayerChangeLine_Re -> Ctrl PlayerLogin -> Gate StateReadyGame -> client EnterWorld -> GS EnterWorldEx.
	_ = gsCtrl.SendProto(uproto.TypeWorldRegister, &uproto.WorldRegister{LineID: 5, WorldTid: 2, MaxPlayerCount: 1000})
	time.Sleep(20 * time.Millisecond)
	_ = gsCtrl.SendProto(uproto.TypePlayerChangeLineRe, &uproto.PlayerChangeLineRe{
		Retcode:    0,
		Roleid:     testRoleID,
		UclientSid: uclientSID.Load(),
		LineID:     5,
		WorldTid:   2,
	})
	tid, p, err = cli.recvEncrypted(3 * time.Second)
	if err != nil || tid != uproto.TypePlayerChangeLineRe {
		t.Fatalf("expected PlayerChangeLine_Re, got %d err=%v", tid, err)
	}
	var pclRe uproto.PlayerChangeLineRe
	if err := decodeProto(p, &pclRe); err != nil || pclRe.Retcode != 0 || pclRe.LineID != 5 {
		t.Fatalf("bad PlayerChangeLine_Re: %+v err=%v", pclRe, err)
	}
	if err := cli.sendEncryptedProto(uproto.TypeEnterWorld, &uproto.EnterWorld{Roleid: testRoleID}); err != nil {
		t.Fatal(err)
	}
	select {
	case rid := <-enterWorldSeen:
		if rid != testRoleID {
			t.Fatalf("post-switch GS EnterWorldEx role=%d, want %d", rid, testRoleID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("post-switch GS EnterWorldEx timeout")
	}
	// Drain AnnounceNewMail triggered by post-switch EnterWorld.
	_, _, _ = cli.recvEncrypted(2 * time.Second)

	// Verify Stats.
	stMap := ctrlSrv.Stats()
	if stMap["online_roles"].(int32) != 1 || stMap["gates_connected"].(int) != 1 || stMap["lines_connected"].(int) != 1 {
		t.Fatalf("unexpected ctrl stats: %+v", stMap)
	}
	if unk := stMap["unknown_ids"].(map[uint32]uint64); len(unk) != 0 {
		t.Fatalf("expected 0 unknown_ids, got %+v", unk)
	}
}

func TestRenameRoleAndRandomName(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "rename.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	const (
		uid       = "uid_rename"
		roleID    = int64(200001)
		takenID   = int64(200002)
		clientSID = uint32(777)
	)
	anonName := uproto.EncodeUTF16LE("Аноним")
	takenName := uproto.EncodeUTF16LE("TakenHero")
	newName := uproto.EncodeUTF16LE("NewHeroName")

	now := int32(time.Now().Unix())
	err = st.WriteTx(func(tx *store.Tx) error {
		if err := tx.Put("account", uproto.KeyOctets([]byte(uid)), encodeMsgForTest(&uproto.Account{
			Rolelist:   []int64{roleID},
			CreateTime: now,
		})); err != nil {
			return err
		}
		if err := tx.Put("base", uproto.KeyI64(roleID), encodeMsgForTest(&uproto.RoleBase{
			Const0:     1,
			Id:         roleID,
			Name:       anonName,
			Accountid:  []byte(uid),
			CreateTime: now,
			Status:     uproto.BaseStatusDefault,
		})); err != nil {
			return err
		}
		if err := tx.Put("detail", uproto.KeyI64(roleID), encodeMsgForTest(&uproto.RoleDetail{
			Const0: 1,
			Id:     roleID,
			Level:  5,
			Prof:   2,
		})); err != nil {
			return err
		}
		return tx.Put("rolename", uproto.KeyOctets(takenName), uproto.KeyI64(takenID))
	})
	if err != nil {
		t.Fatal(err)
	}

	dbLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dbAddr := dbLn.Addr().String()
	_ = dbLn.Close()
	dbSrv := &gnetsrv.Server{Disp: handler.New(config.Default(), st), MaxFrame: 16 << 20}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	defer dbSrv.Close()

	cCfg := DefaultConfig()
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = dbAddr
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = ""
	cCfg.HestiaAddr = ""
	ctrlSrv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := ctrlSrv.Start(); err != nil {
		t.Fatal(err)
	}
	defer ctrlSrv.Close()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !ctrlSrv.db.Connected() {
		time.Sleep(15 * time.Millisecond)
	}
	if !ctrlSrv.db.Connected() {
		t.Fatal("ctrl failed to connect to db")
	}

	gateRaw, err := net.Dial("tcp", ctrlSrv.gates.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gateRaw.Close()
	gateConn := newPeerConn("mock-gate", 1, gateRaw)

	gsRaw, err := net.Dial("tcp", ctrlSrv.lines.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gsRaw.Close()
	gsConn := newPeerConn("mock-gs", 1, gsRaw)

	randNameCh := make(chan uproto.GetRandomRoleNameRe, 4)
	renameReCh := make(chan uproto.RenameRoleRe, 4)
	go readPeerFrames(gateConn, func(tid uint32, payload []byte) {
		switch tid {
		case uproto.TypeGetRandomRoleNameRe:
			var m uproto.GetRandomRoleNameRe
			if decodeProto(payload, &m) == nil {
				randNameCh <- m
			}
		case uproto.TypeRenameRoleRe:
			var m uproto.RenameRoleRe
			if decodeProto(payload, &m) == nil {
				renameReCh <- m
			}
		}
	})

	vdataCh := make(chan uproto.VDataEndSync, 4)
	syncRenameCh := make(chan uproto.SyncRenameRoleInfo, 4)
	go readPeerFrames(gsConn, func(tid uint32, payload []byte) {
		switch tid {
		case uproto.TypeVDataEndSync:
			var m uproto.VDataEndSync
			if decodeProto(payload, &m) == nil {
				vdataCh <- m
			}
		case uproto.TypeSyncRenameRoleInfo:
			var m uproto.SyncRenameRoleInfo
			if decodeProto(payload, &m) == nil {
				syncRenameCh <- m
			}
		}
	})

	_ = gsConn.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{ID: 1, PlayerLimit: 1000})
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && (ctrlSrv.gates.Count() == 0 || ctrlSrv.lines.Count() == 0) {
		time.Sleep(15 * time.Millisecond)
	}
	if ctrlSrv.gates.Count() == 0 || ctrlSrv.lines.Count() == 0 {
		t.Fatal("gate/line did not register")
	}

	// Register online role + cached profile via ensureCachedRole.
	gatePeer := ctrlSrv.gates.GetByGateID(0)
	if gatePeer == nil {
		// Get any connected gate SID from GateHub.
		ctrlSrv.gates.mu.RLock()
		for _, p := range ctrlSrv.gates.gates {
			gatePeer = p
			break
		}
		ctrlSrv.gates.mu.RUnlock()
	}
	if gatePeer == nil {
		t.Fatal("missing gate peer")
	}
	ctrlSrv.gates.BindGateID(1, gatePeer.sid)
	c := ctrlSrv.ensureCachedRole(roleID)
	if c == nil || !bytes.Equal(c.Info.Name, anonName) {
		t.Fatalf("unexpected cached role: %+v", c)
	}
	ctrlSrv.roles.SetOnline(&OnlineRole{
		RoleID:     roleID,
		AccountID:  []byte(uid),
		AccountKey: uid,
		GateSID:    gatePeer.sid,
		GateID:     1,
		UclientSid: clientSID,
		LineID:     1,
		Name:       bytes.Clone(anonName),
		Gender:     1,
	})

	// 1. GetRandomRoleName -> GetRandomRoleNameRe
	_ = gateConn.SendProto(uproto.TypeGetRandomRoleName, &uproto.GetRandomRoleName{
		Roleid:     roleID,
		Gender:     1,
		UclientSid: clientSID,
	})
	select {
	case m := <-randNameCh:
		if m.UclientSid != clientSID || len(m.Names) == 0 {
			t.Fatalf("unexpected GetRandomRoleNameRe: %+v", m)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("GetRandomRoleNameRe timeout")
	}

	// 2. RenameRole valid -> VDataEndSync + RenameRole_Re + SyncRenameRoleInfo
	_ = gsConn.SendProto(uproto.TypeRenameRole, &uproto.RenameRole{
		Roleid:  roleID,
		NewName: newName,
		Vdata:   uproto.VitalRoleData{Accountid: []byte(uid), CashTotal: 100},
	})
	select {
	case v := <-vdataCh:
		if v.Retcode != 0 || v.Roleid != roleID || v.Vdata.CashTotal != 100 {
			t.Fatalf("unexpected VDataEndSync: %+v", v)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("VDataEndSync timeout")
	}
	select {
	case r := <-renameReCh:
		if r.Retcode != 0 || r.Roleid != roleID || r.UclientSid != clientSID || !bytes.Equal(r.NewName, newName) {
			t.Fatalf("unexpected RenameRoleRe: %+v", r)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("RenameRoleRe timeout")
	}
	select {
	case s := <-syncRenameCh:
		if s.Roleid != roleID || !bytes.Equal(s.OldName, anonName) || !bytes.Equal(s.NewName, newName) || s.RenameTime != 1 {
			t.Fatalf("unexpected SyncRenameRoleInfo: %+v", s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SyncRenameRoleInfo timeout")
	}
	if o, ok := ctrlSrv.roles.GetOnline(roleID); !ok || !bytes.Equal(o.Name, newName) {
		t.Fatalf("online name not updated: %+v", o)
	}
	if cc, ok := ctrlSrv.roles.GetCached(roleID); !ok || !bytes.Equal(cc.Info.Name, newName) || cc.Info.RenameTime != 1 {
		t.Fatalf("cached role not updated: %+v", cc)
	}

	// 3. RenameRole duplicate -> ErrRoleDupliName on both VDataEndSync and RenameRole_Re
	_ = gsConn.SendProto(uproto.TypeRenameRole, &uproto.RenameRole{
		Roleid:  roleID,
		NewName: takenName,
		Vdata:   uproto.VitalRoleData{Accountid: []byte(uid)},
	})
	select {
	case v := <-vdataCh:
		if v.Retcode != uproto.ErrRoleDupliName {
			t.Fatalf("expected ErrRoleDupliName on VDataEndSync, got %d", v.Retcode)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("duplicate VDataEndSync timeout")
	}
	select {
	case r := <-renameReCh:
		if r.Retcode != uproto.ErrRoleDupliName {
			t.Fatalf("expected ErrRoleDupliName on RenameRoleRe, got %d", r.Retcode)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("duplicate RenameRoleRe timeout")
	}
}

func TestInstanceCreateEnterLeaveFlow(t *testing.T) {
	cCfg := DefaultConfig()
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = "127.0.0.1:1"
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = ""
	cCfg.HestiaAddr = ""
	ctrlSrv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := ctrlSrv.Start(); err != nil {
		t.Fatal(err)
	}
	defer ctrlSrv.Close()

	gateRaw, err := net.Dial("tcp", ctrlSrv.gates.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gateRaw.Close()
	gateConn := newPeerConn("mock-gate", 1, gateRaw)

	gs1Raw, err := net.Dial("tcp", ctrlSrv.lines.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gs1Raw.Close()
	gs1 := newPeerConn("mock-gs1", 1, gs1Raw)

	gs2Raw, err := net.Dial("tcp", ctrlSrv.lines.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gs2Raw.Close()
	gs2 := newPeerConn("mock-gs2", 1, gs2Raw)

	gatePCLCh := make(chan uproto.PlayerChangeLineRe, 4)
	go readPeerFrames(gateConn, func(tid uint32, payload []byte) {
		if tid == uproto.TypePlayerChangeLineRe {
			var m uproto.PlayerChangeLineRe
			if decodeProto(payload, &m) == nil {
				gatePCLCh <- m
			}
		}
	})

	gs1InstReCh := make(chan uproto.InstanceCreateRe, 4)
	gs1PCLCh := make(chan uproto.PlayerChangeLine, 4)
	go readPeerFrames(gs1, func(tid uint32, payload []byte) {
		switch tid {
		case uproto.TypeInstanceCreateRe:
			var m uproto.InstanceCreateRe
			if decodeProto(payload, &m) == nil {
				gs1InstReCh <- m
			}
		case uproto.TypePlayerChangeLine:
			var m uproto.PlayerChangeLine
			if decodeProto(payload, &m) == nil {
				gs1PCLCh <- m
			}
		}
	})

	gs2LoginCh := make(chan uproto.PlayerLogin, 4)
	gs2PCLCh := make(chan uproto.PlayerChangeLine, 4)
	go readPeerFrames(gs2, func(tid uint32, payload []byte) {
		if uproto.IsRPC(tid) && len(payload) >= 4 {
			rawXID := binary.BigEndian.Uint32(payload[:4])
			if tid == uproto.TypeInstanceCreate {
				var req uproto.InstanceCreateReq
				if decodeProto(payload[4:], &req) == nil {
					_ = gs2.SendRPCResponse(tid, rawXID, &uproto.InstanceCreateRes{
						Retcode:    0,
						InstanceID: 7777,
					})
				}
			}
			return
		}
		switch tid {
		case uproto.TypePlayerLogin:
			var pl uproto.PlayerLogin
			if decodeProto(payload, &pl) == nil {
				gs2LoginCh <- pl
			}
		case uproto.TypePlayerChangeLine:
			var pcl uproto.PlayerChangeLine
			if decodeProto(payload, &pcl) == nil {
				gs2PCLCh <- pcl
			}
		}
	})

	_ = gs1.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{ID: 1, PlayerLimit: 1000})
	_ = gs2.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{ID: 2, PlayerLimit: 1000})

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && (ctrlSrv.gates.Count() == 0 || ctrlSrv.lines.Count() < 2) {
		time.Sleep(15 * time.Millisecond)
	}
	if ctrlSrv.gates.Count() == 0 || ctrlSrv.lines.Count() < 2 {
		t.Fatal("gates or lines did not connect")
	}

	_ = gs1.SendProto(uproto.TypeWorldRegister, &uproto.WorldRegister{LineID: 1, WorldTid: 101, MaxPlayerCount: 1000})
	_ = gs2.SendProto(uproto.TypeInstanceServerRegister, &uproto.InstanceServerRegister{
		LineID:   2,
		OpenList: []uproto.InstanceOpenInfo{{TID: 5001, WorldTID: 5001, InstanceType: 1}},
	})
	time.Sleep(30 * time.Millisecond)

	var gatePeer *PeerConn
	ctrlSrv.gates.mu.RLock()
	for _, p := range ctrlSrv.gates.gates {
		gatePeer = p
		break
	}
	ctrlSrv.gates.mu.RUnlock()
	ctrlSrv.gates.BindGateID(1, gatePeer.sid)

	const (
		roleID    = int64(2001)
		clientSID = uint32(888)
	)
	ctrlSrv.roles.SetOnline(&OnlineRole{
		RoleID:     roleID,
		AccountID:  []byte("uid_inst"),
		AccountKey: "uid_inst",
		GateSID:    gatePeer.sid,
		GateID:     1,
		UclientSid: clientSID,
		LineID:     1,
	})

	// 1. GS1 sends InstanceCreateRequest -> Ctrl calls GS2 InstanceCreate RPC -> sends InstanceCreateRe AND PlayerChangeLine to GS1.
	_ = gs1.SendProto(uproto.TypeInstanceCreateRequest, &uproto.InstanceCreateRequest{
		From:   0,
		TID:    5001,
		Roleid: roleID,
	})
	select {
	case re := <-gs1InstReCh:
		if re.Retcode != 0 || re.InstanceID != 7777 || re.LineID != 2 {
			t.Fatalf("unexpected InstanceCreateRe: %+v", re)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("InstanceCreateRe timeout")
	}
	select {
	case pcl := <-gs1PCLCh:
		if pcl.LineID != 2 || pcl.WorldPos.WorldID != 7777 || pcl.WorldTid != 5001 || pcl.Reason != 10 {
			t.Fatalf("unexpected PlayerChangeLine on create: %+v", pcl)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("PlayerChangeLine on create timeout")
	}

	// 2. GS1 confirms PlayerChangeLine_Re(Reason=10, WorldPos.WorldID=7777, AuxData=(101, 10, 20, 30)).
	auxW := gnet.NewWriter(16)
	auxW.I32(101)
	auxW.F32(10)
	auxW.F32(20)
	auxW.F32(30)
	_ = gs1.SendProto(uproto.TypePlayerChangeLineRe, &uproto.PlayerChangeLineRe{
		Retcode:    0,
		Roleid:     roleID,
		UclientSid: clientSID,
		LineID:     2,
		WorldPos:   uproto.UCoordinate{WorldID: 7777},
		WorldTid:   5001,
		Reason:     10,
		AuxData:    auxW.Bytes(),
	})
	select {
	case pl := <-gs2LoginCh:
		if pl.LoginType != 10 || pl.WorldTid != 7777 || len(pl.ExtraInfo) != 0 {
			t.Fatalf("unexpected PlayerLogin on instance switch: %+v", pl)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("GS2 PlayerLogin timeout")
	}

	// 3. GS2 replies PlayerLogin_Re -> Gate receives PlayerChangeLine_Re(Reason=0, AuxData=nil).
	_ = gs2.SendProto(uproto.TypePlayerLoginRe, &uproto.PlayerLoginRe{
		Result:     0,
		Roleid:     roleID,
		SrcLineID:  2,
		UclientSid: clientSID,
		WorldTid:   7777,
		X:          1,
		Y:          2,
		Z:          3,
		GateID:     1,
	})
	select {
	case m := <-gatePCLCh:
		if m.Retcode != 0 || m.LineID != 2 || m.Reason != 0 || len(m.AuxData) != 0 {
			t.Fatalf("unexpected Gate PlayerChangeLineRe: %+v", m)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Gate PlayerChangeLineRe timeout")
	}

	// 4. GS2 sends InstanceLeave(WorldTid=0) -> Ctrl restores saved OldPos -> sends PlayerChangeLine(Reason=11, LineID=1, WorldTid=101, (10,20,30)).
	_ = gs2.SendProto(uproto.TypeInstanceLeave, &uproto.InstanceLeave{
		Roleid:     roleID,
		LineID:     2,
		InstanceID: 7777,
		WorldTid:   0,
	})
	select {
	case pcl := <-gs2PCLCh:
		if pcl.LineID != 1 || pcl.Reason != 11 || pcl.WorldTid != 101 || pcl.WorldPos.WorldID != 0 || pcl.WorldPos.X != 10 || pcl.WorldPos.Y != 20 || pcl.WorldPos.Z != 30 {
			t.Fatalf("unexpected PlayerChangeLine on InstanceLeave: %+v", pcl)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("GS2 PlayerChangeLine on InstanceLeave timeout")
	}
}

func TestCreateLeagueListAndSpreadInfo(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	const (
		uid        = "uid_league"
		roleID     = int64(300001)
		clientSID  = uint32(999)
		leagueName = "AegisGuild"
	)
	roleName := uproto.EncodeUTF16LE("GuildLeader")
	leagueNameUTF16 := uproto.EncodeUTF16LE(leagueName)
	now := int32(time.Now().Unix())

	err = st.WriteTx(func(tx *store.Tx) error {
		if err := tx.Put("account", uproto.KeyOctets([]byte(uid)), encodeMsgForTest(&uproto.Account{
			Rolelist:   []int64{roleID},
			CreateTime: now,
		})); err != nil {
			return err
		}
		if err := tx.Put("base", uproto.KeyI64(roleID), encodeMsgForTest(&uproto.RoleBase{
			Const0:     1,
			Id:         roleID,
			Name:       roleName,
			Accountid:  []byte(uid),
			CreateTime: now,
			Status:     uproto.BaseStatusDefault,
		})); err != nil {
			return err
		}
		return tx.Put("detail", uproto.KeyI64(roleID), encodeMsgForTest(&uproto.RoleDetail{
			Const0: 1,
			Id:     roleID,
			Level:  25,
			Prof:   3,
		}))
	})
	if err != nil {
		t.Fatal(err)
	}

	dbLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dbAddr := dbLn.Addr().String()
	_ = dbLn.Close()
	dbSrv := &gnetsrv.Server{Disp: handler.New(config.Default(), st), MaxFrame: 16 << 20}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	defer dbSrv.Close()

	cCfg := DefaultConfig()
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = dbAddr
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = ""
	cCfg.HestiaAddr = ""
	ctrlSrv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := ctrlSrv.Start(); err != nil {
		t.Fatal(err)
	}
	defer ctrlSrv.Close()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !ctrlSrv.db.Connected() {
		time.Sleep(15 * time.Millisecond)
	}
	if !ctrlSrv.db.Connected() {
		t.Fatal("ctrl failed to connect to db")
	}

	gateRaw, err := net.Dial("tcp", ctrlSrv.gates.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gateRaw.Close()
	gateConn := newPeerConn("mock-gate", 1, gateRaw)

	gsRaw, err := net.Dial("tcp", ctrlSrv.lines.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gsRaw.Close()
	gsConn := newPeerConn("mock-gs", 1, gsRaw)

	createReCh := make(chan uproto.CreateLeagueRe, 4)
	listReCh := make(chan uproto.GetLeagueBasicInfoListRe, 4)
	spreadReCh := make(chan uproto.GetSpreadInfoRe, 4)
	go readPeerFrames(gateConn, func(tid uint32, payload []byte) {
		switch tid {
		case uproto.TypeCreateLeagueRe:
			var m uproto.CreateLeagueRe
			if decodeProto(payload, &m) == nil {
				createReCh <- m
			}
		case uproto.TypeGetLeagueBasicInfoListRe:
			var m uproto.GetLeagueBasicInfoListRe
			if decodeProto(payload, &m) == nil {
				listReCh <- m
			}
		case uproto.TypeGetSpreadInfoRe:
			var m uproto.GetSpreadInfoRe
			if decodeProto(payload, &m) == nil {
				spreadReCh <- m
			}
		}
	})

	vdataCh := make(chan uproto.VDataEndSync, 4)
	leagueSyncCh := make(chan uproto.LeagueSync, 4)
	syncCreateCh := make(chan uproto.SyncCreateLeagueInfo, 4)
	go readPeerFrames(gsConn, func(tid uint32, payload []byte) {
		switch tid {
		case uproto.TypeVDataEndSync:
			var m uproto.VDataEndSync
			if decodeProto(payload, &m) == nil {
				vdataCh <- m
			}
		case uproto.TypeLeagueSync:
			var m uproto.LeagueSync
			if decodeProto(payload, &m) == nil {
				leagueSyncCh <- m
			}
		case uproto.TypeSyncCreateLeagueInfo:
			var m uproto.SyncCreateLeagueInfo
			if decodeProto(payload, &m) == nil {
				syncCreateCh <- m
			}
		}
	})

	_ = gsConn.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{ID: 1, PlayerLimit: 1000})
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && (ctrlSrv.gates.Count() == 0 || ctrlSrv.lines.Count() == 0) {
		time.Sleep(15 * time.Millisecond)
	}
	if ctrlSrv.gates.Count() == 0 || ctrlSrv.lines.Count() == 0 {
		t.Fatal("gate/line did not register")
	}

	var gatePeer *PeerConn
	ctrlSrv.gates.mu.RLock()
	for _, p := range ctrlSrv.gates.gates {
		gatePeer = p
		break
	}
	ctrlSrv.gates.mu.RUnlock()
	ctrlSrv.gates.BindGateID(1, gatePeer.sid)

	ctrlSrv.roles.SetOnline(&OnlineRole{
		RoleID:     roleID,
		AccountID:  []byte(uid),
		AccountKey: uid,
		GateSID:    gatePeer.sid,
		GateID:     1,
		UclientSid: clientSID,
		LineID:     1,
		Name:       bytes.Clone(roleName),
		Level:      25,
		Prof:       3,
	})

	// 1. GPlayerCreateLeague -> LeagueSync, VDataEndSync, SyncCreateLeagueInfo, CreateLeague_Re.
	_ = gsConn.SendProto(uproto.TypeGPlayerCreateLeague, &uproto.GPlayerCreateLeague{
		Roleid:     roleID,
		UclientSid: clientSID,
		CostType:   0,
		LeagueName: leagueNameUTF16,
		Vdata:      uproto.VitalRoleData{Accountid: []byte(uid), CashTotal: 500},
	})

	var createdLeagueID int64
	select {
	case m := <-leagueSyncCh:
		if m.Roleid != roleID || m.LeagueId <= 0 || m.Rank != leagueCasteChairman {
			t.Fatalf("unexpected LeagueSync: %+v", m)
		}
		createdLeagueID = m.LeagueId
	case <-time.After(3 * time.Second):
		t.Fatal("LeagueSync timeout")
	}
	select {
	case v := <-vdataCh:
		if v.Retcode != 0 || v.Roleid != roleID || v.Vdata.CashTotal != 0 { // the DB's account, not what the line sent
			t.Fatalf("unexpected VDataEndSync: %+v", v)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("VDataEndSync timeout")
	}
	select {
	case sc := <-syncCreateCh:
		if sc.Roleid != roleID {
			t.Fatalf("unexpected SyncCreateLeagueInfo: %+v", sc)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SyncCreateLeagueInfo timeout")
	}
	select {
	case re := <-createReCh:
		if re.Retcode != 0 || re.Roleid != roleID || re.UclientSid != clientSID ||
			re.LeagueInfo.LeagueId != createdLeagueID || len(re.LeagueInfo.Members) != 1 ||
			re.LeagueInfo.Members[0].Caste != leagueCasteChairman {
			t.Fatalf("unexpected CreateLeagueRe: %+v", re)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("CreateLeagueRe timeout")
	}

	// 2. Duplicate GPlayerCreateLeague must still release VDataEndSync and return error on CreateLeague_Re.
	_ = gsConn.SendProto(uproto.TypeGPlayerCreateLeague, &uproto.GPlayerCreateLeague{
		Roleid:     roleID,
		UclientSid: clientSID,
		LeagueName: leagueNameUTF16,
		Vdata:      uproto.VitalRoleData{Accountid: []byte(uid)},
	})
	select {
	case v := <-vdataCh:
		if v.Retcode == 0 {
			t.Fatalf("expected non-zero VDataEndSync on duplicate league, got %+v", v)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("duplicate VDataEndSync timeout")
	}
	select {
	case re := <-createReCh:
		if re.Retcode == 0 {
			t.Fatalf("expected non-zero CreateLeagueRe on duplicate league, got %+v", re)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("duplicate CreateLeagueRe timeout")
	}

	// 3. GetLeagueBasicInfoList -> GetLeagueBasicInfoList_Re
	_ = gateConn.SendProto(uproto.TypeGetLeagueBasicInfoList, &uproto.GetLeagueBasicInfoList{
		Roleid:     roleID,
		UclientSid: clientSID,
		PageNum:    0,
	})
	select {
	case lre := <-listReCh:
		if lre.Roleid != roleID || lre.UclientSid != clientSID || lre.PageTotal != 1 || len(lre.Leagues) != 1 {
			t.Fatalf("unexpected GetLeagueBasicInfoListRe: %+v", lre)
		}
		if lre.Leagues[0].LeagueId != createdLeagueID || !bytes.Equal(lre.Leagues[0].LeagueName, leagueNameUTF16) || !bytes.Equal(lre.Leagues[0].ChairmanName, roleName) {
			t.Fatalf("unexpected league entry: %+v", lre.Leagues[0])
		}
	case <-time.After(3 * time.Second):
		t.Fatal("GetLeagueBasicInfoListRe timeout")
	}

	// 4. GetSpreadInfo -> GetSpreadInfo_Re
	_ = gateConn.SendProto(uproto.TypeGetSpreadInfo, &uproto.GetSpreadInfo{
		Roleid: roleID,
	})
	select {
	case sre := <-spreadReCh:
		if sre.Retcode != 0 || sre.UclientSid != clientSID {
			t.Fatalf("unexpected GetSpreadInfoRe: %+v", sre)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("GetSpreadInfoRe timeout")
	}

	if unk := ctrlSrv.Stats()["unknown_ids"].(map[uint32]uint64); len(unk) != 0 {
		t.Fatalf("expected 0 unknown_ids, got %+v", unk)
	}
}

func TestLeagueFullLifecycle(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "league_life.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	const (
		uidLeader    = "uid_lead"
		leaderID     = int64(400001)
		leaderSID    = uint32(101)
		uidApplicant = "uid_app"
		appID        = int64(400002)
		appSID       = uint32(102)
		legacyID     = int64(65539)
	)
	leaderName := uproto.EncodeUTF16LE("LeaderOne")
	appName := uproto.EncodeUTF16LE("ApplicantTwo")
	legacyName := uproto.EncodeUTF16LE("LegacyGuild")
	newGuildName := uproto.EncodeUTF16LE("DawnWatch")
	now := int32(time.Now().Unix())

	// Seed two roles and one legacy unnormalized league record (empty Reputation/BossInfos/Rights).
	err = st.WriteTx(func(tx *store.Tx) error {
		for _, r := range []struct {
			uid  string
			id   int64
			name []byte
			lvl  uint8
		}{
			{uidLeader, leaderID, leaderName, 30},
			{uidApplicant, appID, appName, 20},
		} {
			if err := tx.Put("account", uproto.KeyOctets([]byte(r.uid)), encodeMsgForTest(&uproto.Account{
				Rolelist:   []int64{r.id},
				CreateTime: now,
			})); err != nil {
				return err
			}
			if err := tx.Put("base", uproto.KeyI64(r.id), encodeMsgForTest(&uproto.RoleBase{
				Const0:     1,
				Id:         r.id,
				Name:       r.name,
				Accountid:  []byte(r.uid),
				CreateTime: now,
				Status:     uproto.BaseStatusDefault,
			})); err != nil {
				return err
			}
			if err := tx.Put("detail", uproto.KeyI64(r.id), encodeMsgForTest(&uproto.RoleDetail{
				Const0: 1,
				Id:     r.id,
				Level:  r.lvl,
				Prof:   2,
			})); err != nil {
				return err
			}
		}
		if err := tx.Put("leaguename", uproto.KeyOctets(legacyName), uproto.KeyI64(legacyID)); err != nil {
			return err
		}
		return tx.Put("league", uproto.KeyI64(legacyID), encodeMsgForTest(&uproto.LeagueInfo{
			LeagueId:   legacyID,
			LeagueName: legacyName,
			Level:      1,
			ChairmanId: 999999,
			Members: []uproto.LeagueMemberInfo{{
				Roleid: 999999,
				Caste:  5,
				Level:  10,
			}},
		}))
	})
	if err != nil {
		t.Fatal(err)
	}

	dbLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dbAddr := dbLn.Addr().String()
	_ = dbLn.Close()
	dbSrv := &gnetsrv.Server{Disp: handler.New(config.Default(), st), MaxFrame: 16 << 20}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	defer dbSrv.Close()

	cCfg := DefaultConfig()
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = dbAddr
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = ""
	cCfg.HestiaAddr = ""
	ctrlSrv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := ctrlSrv.Start(); err != nil {
		t.Fatal(err)
	}
	defer ctrlSrv.Close()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !ctrlSrv.db.Connected() {
		time.Sleep(15 * time.Millisecond)
	}
	if !ctrlSrv.db.Connected() {
		t.Fatal("ctrl failed to connect to db")
	}

	// Wait briefly for LoadFromDB to upgrade legacy guild 65539.
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := ctrlSrv.leagues.Get(legacyID); ok {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	gateRaw, err := net.Dial("tcp", ctrlSrv.gates.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gateRaw.Close()
	gateConn := newPeerConn("mock-gate", 1, gateRaw)

	gsRaw, err := net.Dial("tcp", ctrlSrv.lines.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gsRaw.Close()
	gsConn := newPeerConn("mock-gs", 1, gsRaw)

	createReCh := make(chan uproto.CreateLeagueRe, 4)
	leagueGetReCh := make(chan uproto.LeagueGetRe, 4)
	briefReCh := make(chan uproto.GetLeagueBriefInfoRe, 4)
	membersReCh := make(chan uproto.GetLeagueMemberInfoRe, 4)
	applyListReCh := make(chan uproto.GetLeagueApplyListRe, 4)
	simpleReCh := make(chan struct {
		tid uint32
		m   uproto.LeagueSimpleRe
	}, 16)
	autoJoinReCh := make(chan uproto.SetAutoJoinLeagueCfgRe, 4)
	applyJoinReCh := make(chan uproto.ApplyJoinLeagueRe, 4)
	auditReCh := make(chan uproto.LeagueAuditApplyRe, 4)
	joinResCh := make(chan uproto.JoinLeagueResult, 4)
	addMemberCh := make(chan uproto.LeagueAddMember, 4)
	commReCh := make(chan uproto.LeagueCommissionRe, 4)
	multiCh := make(chan uproto.MultiSendProtocol, 16)
	renameReCh := make(chan uproto.LeagueRenameRe, 4)
	syncNameCh := make(chan uproto.SyncLeagueName, 4)
	chatMultiCh := make(chan uproto.ChatMultiCast, 4)
	impeachReCh := make(chan uproto.LeagueImpeachApplyRe, 4)

	go readPeerFrames(gateConn, func(tid uint32, payload []byte) {
		switch tid {
		case uproto.TypeCreateLeagueRe:
			var m uproto.CreateLeagueRe
			if decodeProto(payload, &m) == nil {
				createReCh <- m
			}
		case uproto.TypeLeagueGetRe:
			var m uproto.LeagueGetRe
			if decodeProto(payload, &m) == nil {
				leagueGetReCh <- m
			}
		case uproto.TypeGetLeagueBriefInfoRe:
			var m uproto.GetLeagueBriefInfoRe
			if decodeProto(payload, &m) == nil {
				briefReCh <- m
			}
		case uproto.TypeGetLeagueMemberInfoRe:
			var m uproto.GetLeagueMemberInfoRe
			if decodeProto(payload, &m) == nil {
				membersReCh <- m
			}
		case uproto.TypeGetLeagueApplyListRe:
			var m uproto.GetLeagueApplyListRe
			if decodeProto(payload, &m) == nil {
				applyListReCh <- m
			}
		case uproto.TypeModifyLeagueAnnounceRe, uproto.TypeDismissLeagueRe,
			uproto.TypeUndoDismissLeagueRe, uproto.TypeWithdrawLeagueRe:
			var m uproto.LeagueSimpleRe
			if decodeProto(payload, &m) == nil {
				simpleReCh <- struct {
					tid uint32
					m   uproto.LeagueSimpleRe
				}{tid, m}
			}
		case uproto.TypeSetAutoJoinLeagueCfgRe:
			var m uproto.SetAutoJoinLeagueCfgRe
			if decodeProto(payload, &m) == nil {
				autoJoinReCh <- m
			}
		case uproto.TypeApplyJoinLeagueRe:
			var m uproto.ApplyJoinLeagueRe
			if decodeProto(payload, &m) == nil {
				applyJoinReCh <- m
			}
		case uproto.TypeLeagueAuditApplyRe:
			var m uproto.LeagueAuditApplyRe
			if decodeProto(payload, &m) == nil {
				auditReCh <- m
			}
		case uproto.TypeJoinLeagueResult:
			var m uproto.JoinLeagueResult
			if decodeProto(payload, &m) == nil {
				joinResCh <- m
			}
		case uproto.TypeLeagueAddMember:
			var m uproto.LeagueAddMember
			if decodeProto(payload, &m) == nil {
				addMemberCh <- m
			}
		case uproto.TypeLeagueCommissionRe:
			var m uproto.LeagueCommissionRe
			if decodeProto(payload, &m) == nil {
				commReCh <- m
			}
		case uproto.TypeMultiSendProtocol:
			var m uproto.MultiSendProtocol
			if decodeProto(payload, &m) == nil {
				multiCh <- m
			}
		case uproto.TypeLeagueRenameRe:
			var m uproto.LeagueRenameRe
			if decodeProto(payload, &m) == nil {
				renameReCh <- m
			}
		case uproto.TypeSyncLeagueName:
			var m uproto.SyncLeagueName
			if decodeProto(payload, &m) == nil {
				syncNameCh <- m
			}
		case uproto.TypeChatMultiCast:
			var m uproto.ChatMultiCast
			if decodeProto(payload, &m) == nil {
				chatMultiCh <- m
			}
		case uproto.TypeLeagueImpeachApplyRe:
			var m uproto.LeagueImpeachApplyRe
			if decodeProto(payload, &m) == nil {
				impeachReCh <- m
			}
		}
	})

	vdataCh := make(chan uproto.VDataEndSync, 4)
	leagueSyncCh := make(chan uproto.LeagueSync, 16)
	syncRepCh := make(chan uproto.LeagueSyncReputation, 16)
	syncRenameInfoCh := make(chan uproto.SyncRenameLeagueInfo, 4)
	cmdCh := make(chan uproto.CommonCommand, 4)
	badGSRepNotify := make(chan struct{}, 1)
	go readPeerFrames(gsConn, func(tid uint32, payload []byte) {
		switch tid {
		case uproto.TypeVDataEndSync:
			var m uproto.VDataEndSync
			if decodeProto(payload, &m) == nil {
				vdataCh <- m
			}
		case uproto.TypeLeagueSync:
			var m uproto.LeagueSync
			if decodeProto(payload, &m) == nil {
				leagueSyncCh <- m
			}
		case uproto.TypeLeagueSyncReputation:
			var m uproto.LeagueSyncReputation
			if decodeProto(payload, &m) == nil {
				syncRepCh <- m
			}
		case uproto.TypeSyncRenameLeagueInfo:
			var m uproto.SyncRenameLeagueInfo
			if decodeProto(payload, &m) == nil {
				syncRenameInfoCh <- m
			}
		case uproto.TypeCommonCommand:
			var m uproto.CommonCommand
			if decodeProto(payload, &m) == nil && m.Cmd != commonCmdOpenWorlds { // skip the home open world list (home_manager.go)
				cmdCh <- m
			}
		case uproto.TypeLeagueReputationNotify:
			select {
			case badGSRepNotify <- struct{}{}:
			default:
			}
		}
	})

	_ = gsConn.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{ID: 1, PlayerLimit: 1000})
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && (ctrlSrv.gates.Count() == 0 || ctrlSrv.lines.Count() == 0) {
		time.Sleep(15 * time.Millisecond)
	}
	var gatePeer *PeerConn
	ctrlSrv.gates.mu.RLock()
	for _, p := range ctrlSrv.gates.gates {
		gatePeer = p
		break
	}
	ctrlSrv.gates.mu.RUnlock()
	ctrlSrv.gates.BindGateID(1, gatePeer.sid)

	// 1. Verify legacy guild 65539 loaded and upgraded cleanly via LeagueGet.
	_ = gateConn.SendProto(uproto.TypeLeagueGet, &uproto.LeagueGet{
		Roleid:     999999,
		UclientSid: 55,
	})
	select {
	case lg := <-leagueGetReCh:
		if lg.Retcode != 0 || lg.LeagueInfo.LeagueId != legacyID ||
			len(lg.LeagueInfo.Reputation) != 24 || len(lg.LeagueInfo.IncReputation) != 24 ||
			len(lg.LeagueInfo.BossInfos) != 3 || len(lg.LeagueInfo.UpdateBossInfoTime) != 4 ||
			len(lg.LeagueInfo.Rights) != 6 || len(lg.LeagueInfo.Members) != 1 {
			t.Fatalf("legacy LeagueGet not normalized properly: %+v", lg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("legacy LeagueGet timeout")
	}

	// Put leader and applicant online.
	ctrlSrv.roles.SetOnline(&OnlineRole{
		RoleID: leaderID, AccountID: []byte(uidLeader), AccountKey: uidLeader,
		GateSID: gatePeer.sid, GateID: 1, UclientSid: leaderSID, LineID: 1,
		Name: bytes.Clone(leaderName), Level: 30, Prof: 2,
	})
	ctrlSrv.roles.SetOnline(&OnlineRole{
		RoleID: appID, AccountID: []byte(uidApplicant), AccountKey: uidApplicant,
		GateSID: gatePeer.sid, GateID: 1, UclientSid: appSID, LineID: 1,
		Name: bytes.Clone(appName), Level: 20, Prof: 2,
	})

	// 2. Leader creates DawnWatch guild -> verify normalized CreateLeague_Re.
	_ = gsConn.SendProto(uproto.TypeGPlayerCreateLeague, &uproto.GPlayerCreateLeague{
		Roleid:     leaderID,
		UclientSid: leaderSID,
		LeagueName: newGuildName,
		Vdata:      uproto.VitalRoleData{Accountid: []byte(uidLeader)},
	})
	<-vdataCh
	<-leagueSyncCh
	cre := <-createReCh
	if cre.Retcode != 0 || len(cre.LeagueInfo.Reputation) != 24 || len(cre.LeagueInfo.Rights) != 6 || len(cre.LeagueInfo.BossInfos) != 3 {
		t.Fatalf("CreateLeagueRe missing normalized fields: %+v", cre)
	}
	guildID := cre.LeagueInfo.LeagueId

	// 3. LeagueGet + GetLeagueBriefInfo + GetLeagueMemberInfo.
	_ = gateConn.SendProto(uproto.TypeLeagueGet, &uproto.LeagueGet{Roleid: leaderID, UclientSid: leaderSID})
	lg := <-leagueGetReCh
	if lg.Retcode != 0 || lg.LeagueInfo.LeagueId != guildID || len(lg.LeagueInfo.Members) != 1 || lg.LeagueInfo.Members[0].Caste != 5 {
		t.Fatalf("unexpected LeagueGetRe: %+v", lg)
	}

	_ = gateConn.SendProto(uproto.TypeGetLeagueBriefInfo, &uproto.GetLeagueBriefInfo{Roleid: appID, UclientSid: appSID, LeagueId: guildID})
	br := <-briefReCh
	if br.LeagueInfo.LeagueId != guildID || !bytes.Equal(br.LeagueInfo.LeagueName, newGuildName) || br.LeagueInfo.Level != 1 {
		t.Fatalf("unexpected GetLeagueBriefInfoRe: %+v", br)
	}

	// 4. Modify announce -> MultiSendProtocol wrapping LeagueBroadcast(8) + auto-join cfg (off, so apply goes to queue).
	ann := uproto.EncodeUTF16LE("Welcome to DawnWatch!")
	_ = gateConn.SendProto(uproto.TypeModifyLeagueAnnounce, &uproto.ModifyLeagueAnnounce{Roleid: leaderID, UclientSid: leaderSID, LeagueAnnounce: ann})
	sr := <-simpleReCh
	if sr.tid != uproto.TypeModifyLeagueAnnounceRe || sr.m.Retcode != 0 {
		t.Fatalf("ModifyLeagueAnnounce failed: %+v", sr)
	}
	var gotAnnBroadcast bool
	for deadline := time.Now().Add(2 * time.Second); !gotAnnBroadcast && time.Now().Before(deadline); {
		select {
		case mp := <-multiCh:
			mr := gnet.NewReader(mp.Proto)
			if tid := mr.CompactUint(); tid == uproto.TypeLeagueBroadcast {
				var lb uproto.LeagueBroadcast
				if decodeProto(mr.Octets(), &lb) == nil && lb.MsgInfo.Category == 8 {
					gotAnnBroadcast = true
				}
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !gotAnnBroadcast {
		t.Fatal("expected MultiSendProtocol wrapping LeagueBroadcast(Category=8) on ModifyLeagueAnnounce")
	}
	_ = gateConn.SendProto(uproto.TypeSetAutoJoinLeagueCfg, &uproto.SetAutoJoinLeagueCfg{Roleid: leaderID, UclientSid: leaderSID, AutoJoinSwitch: 0, LevelMin: 15})
	aj := <-autoJoinReCh
	if aj.Retcode != 0 {
		t.Fatalf("SetAutoJoinLeagueCfg failed: %+v", aj)
	}

	// 5. Applicant applies -> leader inspects apply list -> leader approves.
	_ = gateConn.SendProto(uproto.TypeApplyJoinLeague, &uproto.ApplyJoinLeague{Roleid: appID, UclientSid: appSID, LeagueId: guildID})
	ajr := <-applyJoinReCh
	if ajr.Retcode != 0 || ajr.LeagueId != guildID {
		t.Fatalf("ApplyJoinLeague failed: %+v", ajr)
	}
	_ = gateConn.SendProto(uproto.TypeGetLeagueApplyList, &uproto.GetLeagueApplyList{Roleid: leaderID, UclientSid: leaderSID, PageNum: 0})
	al := <-applyListReCh
	if al.Retcode != 0 || len(al.ApplyInfos) != 1 || al.ApplyInfos[0].Roleid != appID {
		t.Fatalf("unexpected GetLeagueApplyListRe: %+v", al)
	}
	_ = gateConn.SendProto(uproto.TypeLeagueAuditApply, &uproto.LeagueAuditApply{Roleid: leaderID, UclientSid: leaderSID, ApplyPlayerId: appID, BAgree: 1})
	au := <-auditReCh
	if au.Retcode != 0 || au.ApplyPlayerId != appID {
		t.Fatalf("LeagueAuditApply failed: %+v", au)
	}
	if jr := <-joinResCh; jr.Roleid != appID || jr.BAgree != 1 {
		t.Fatalf("unexpected JoinLeagueResult: %+v", jr)
	}
	if am := <-addMemberCh; am.Roleid != leaderID || am.MemberInfo.Roleid != appID {
		t.Fatalf("unexpected LeagueAddMember: %+v", am)
	}
	if ls := <-leagueSyncCh; ls.Roleid != appID || ls.LeagueId != guildID || ls.Rank != 1 {
		t.Fatalf("unexpected applicant LeagueSync: %+v", ls)
	}

	// Verify GetLeagueMemberInfo shows both members (roleID=0 for full list).
	_ = gateConn.SendProto(uproto.TypeGetLeagueMemberInfo, &uproto.GetLeagueMemberInfo{Roleid: leaderID, UclientSid: leaderSID, Page: 0})
	mr := <-membersReCh
	if mr.PageTotal != 1 || len(mr.Members) != 2 {
		t.Fatalf("expected 2 members in GetLeagueMemberInfoRe, got %+v", mr)
	}

	// 6. Commission applicant to caste 3 -> Withdraw applicant -> verify DB RoleBase.LeagueId cleared to 0 & GS gets LeagueSync(0).
	_ = gateConn.SendProto(uproto.TypeLeagueCommission, &uproto.LeagueCommission{Roleid: leaderID, UclientSid: leaderSID, TargetPlayerId: appID, Caste: 3})
	if cr := <-commReCh; cr.Retcode != 0 || cr.Caste != 3 {
		t.Fatalf("LeagueCommission failed: %+v", cr)
	}
	if ls := <-leagueSyncCh; ls.Roleid != appID || ls.Rank != 3 {
		t.Fatalf("commission LeagueSync unexpected: %+v", ls)
	}

	_ = gateConn.SendProto(uproto.TypeWithdrawLeague, &uproto.LeagueSimpleReq{Roleid: appID, UclientSid: appSID})
	if wr := <-simpleReCh; wr.tid != uproto.TypeWithdrawLeagueRe || wr.m.Retcode != 0 {
		t.Fatalf("WithdrawLeague failed: %+v", wr)
	}
	if ls := <-leagueSyncCh; ls.Roleid != appID || ls.LeagueId != 0 || ls.Rank != 0 || ls.Param != leagueSyncWithdrew {
		t.Fatalf("withdraw LeagueSync unexpected: %+v", ls)
	}
	// Check RoleBase in BoltDB has LeagueId == 0.
	_ = st.ReadTx(func(tx *store.Tx) error {
		raw, ok, _ := tx.Get("base", uproto.KeyI64(appID))
		if !ok {
			t.Fatal("missing applicant base in db")
		}
		var rb uproto.RoleBase
		if err := decodeProto(raw, &rb); err != nil || rb.LeagueId != 0 || rb.LeagueCaste != 0 {
			t.Fatalf("expected DB RoleBase LeagueId=0 after withdraw, got %+v err=%v", rb, err)
		}
		return nil
	})

	// 7. Dismiss + UndoDismiss + GLeagueModifyReputation.
	_ = gateConn.SendProto(uproto.TypeDismissLeague, &uproto.LeagueSimpleReq{Roleid: leaderID, UclientSid: leaderSID})
	if dr := <-simpleReCh; dr.tid != uproto.TypeDismissLeagueRe || dr.m.Retcode != 0 {
		t.Fatalf("DismissLeague failed: %+v", dr)
	}
	_ = gateConn.SendProto(uproto.TypeUndoDismissLeague, &uproto.LeagueSimpleReq{Roleid: leaderID, UclientSid: leaderSID})
	if ur := <-simpleReCh; ur.tid != uproto.TypeUndoDismissLeagueRe || ur.m.Retcode != 0 {
		t.Fatalf("UndoDismissLeague failed: %+v", ur)
	}
	_ = gsConn.SendProto(uproto.TypeGLeagueModifyReputation, &uproto.GLeagueModifyReputation{
		LeagueId: guildID, ReputationId: 0, ReputationValue: 250, Category: 0, Setted: 0,
	})
	var gotGSRep bool
	for deadline := time.Now().Add(3 * time.Second); !gotGSRep && time.Now().Before(deadline); {
		select {
		case srp := <-syncRepCh:
			for _, ent := range srp.List {
				if ent.Leagueid == guildID && len(ent.Reputation) == 24 && int32(binary.BigEndian.Uint32(ent.Reputation[8:12])) == 250 {
					gotGSRep = true
				}
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !gotGSRep {
		t.Fatal("GS did not receive LeagueSyncReputation(965) with updated reputation=250")
	}
	var gotGateRep bool
	for deadline := time.Now().Add(3 * time.Second); !gotGateRep && time.Now().Before(deadline); {
		select {
		case mp := <-multiCh:
			mr := gnet.NewReader(mp.Proto)
			if tid := mr.CompactUint(); tid == uproto.TypeLeagueReputationNotify {
				var rn uproto.LeagueReputationNotify
				if decodeProto(mr.Octets(), &rn) == nil && rn.LeagueId == guildID && len(rn.Reputation) == 24 &&
					int32(binary.BigEndian.Uint32(rn.Reputation[8:12])) == 250 {
					gotGateRep = true
				}
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !gotGateRep {
		t.Fatal("Gate did not receive MultiSendProtocol(LeagueReputationNotify) for reputation=250")
	}

	// 8. GPlayerLeagueRename (valid + duplicate) -> DBOpLeague swaps leaguename + SyncLeagueName + SyncRenameLeagueInfo + LeagueRename_Re + VDataEndSync.
	renamedGuild := uproto.EncodeUTF16LE("SunsetWatch")
	_ = gsConn.SendProto(uproto.TypeGPlayerLeagueRename, &uproto.GPlayerLeagueRename{
		Roleid: leaderID, UclientSid: leaderSID, LeagueName: renamedGuild,
		Vdata: uproto.VitalRoleData{Accountid: []byte(uidLeader), CashTotal: 777},
	})
	if v := <-vdataCh; v.Retcode != 0 || v.Vdata.CashTotal != 0 {
		t.Fatalf("unexpected VDataEndSync on rename: %+v", v)
	}
	if sn := <-syncNameCh; sn.Leagueid != guildID || !bytes.Equal(sn.LeagueName, renamedGuild) {
		t.Fatalf("unexpected SyncLeagueName: %+v", sn)
	}
	if sri := <-syncRenameInfoCh; sri.Roleid != leaderID || !bytes.Equal(sri.NewName, renamedGuild) {
		t.Fatalf("unexpected SyncRenameLeagueInfo: %+v", sri)
	}
	if rr := <-renameReCh; rr.Retcode != 0 || rr.Roleid != leaderID || rr.UclientSid != leaderSID {
		t.Fatalf("unexpected LeagueRenameRe: %+v", rr)
	}

	// Duplicate rename against LegacyGuild must fail with ErrRoleDupliName and release VDataEndSync.
	_ = gsConn.SendProto(uproto.TypeGPlayerLeagueRename, &uproto.GPlayerLeagueRename{
		Roleid: leaderID, UclientSid: leaderSID, LeagueName: legacyName,
		Vdata: uproto.VitalRoleData{Accountid: []byte(uidLeader)},
	})
	if v := <-vdataCh; v.Retcode != uproto.ErrRoleDupliName {
		t.Fatalf("expected ErrRoleDupliName on duplicate league rename VDataEndSync, got %d", v.Retcode)
	}
	if rr := <-renameReCh; rr.Retcode != uproto.ErrRoleDupliName {
		t.Fatalf("expected ErrRoleDupliName on duplicate LeagueRenameRe, got %d", rr.Retcode)
	}

	// 9. Guild Skill Item CommonCommand(Cmd=5) -> decrements chairman's SkillInfo item_count and replies Cmd=5, P2=0.
	_ = gsConn.SendProto(uproto.TypeCommonCommand, &uproto.CommonCommand{
		Cmd: 5, P1_64: leaderID, P2_64: guildID, P1: int32(leagueCasteChairman), P2: 0,
	})
	if cc := <-cmdCh; cc.Cmd != 5 || cc.P1_64 != leaderID || cc.P2 != 0 {
		t.Fatalf("unexpected CommonCommand skill item reply: %+v", cc)
	}

	// 10. LeagueChat (110) -> ChatMultiCast (105) + LeagueImpeachApply (1151) -> LeagueImpeachApply_Re (1152).
	_ = gateConn.SendProto(uproto.TypeLeagueChat, &uproto.LeagueChat{
		Channel: 2, Roleid: leaderID, LeagueId: guildID, Msg: uproto.EncodeUTF16LE("hello guild"),
	})
	if cm := <-chatMultiCh; cm.SrcRoleid != leaderID || len(cm.Playerlist) != 1 || cm.Playerlist[0].Roleid != leaderID {
		t.Fatalf("unexpected ChatMultiCast from LeagueChat: %+v", cm)
	}
	_ = gateConn.SendProto(uproto.TypeLeagueImpeachApply, &uproto.LeagueImpeachApply{Roleid: leaderID, Option: 0})
	if ir := <-impeachReCh; ir.Retcode != 0 || ir.Roleid != leaderID || ir.UclientSid != leaderSID {
		t.Fatalf("unexpected LeagueImpeachApplyRe: %+v", ir)
	}

	select {
	case <-badGSRepNotify:
		t.Fatal("GS must never receive LeagueReputationNotify (966)")
	default:
	}

	// 11. A dismissed guild is deleted when its seven days are over.
	_ = gateConn.SendProto(uproto.TypeDismissLeague, &uproto.LeagueSimpleReq{Roleid: leaderID, UclientSid: leaderSID})
	if dr := <-simpleReCh; dr.m.Retcode != 0 {
		t.Fatalf("DismissLeague failed: %+v", dr)
	}
	ctrlSrv.dismissDueLeagues(time.Now().Add(6 * 24 * time.Hour))
	if _, ok := ctrlSrv.leagues.Get(guildID); !ok {
		t.Fatal("the guild is gone too early")
	}
	ctrlSrv.dismissDueLeagues(time.Now().Add(7*24*time.Hour + time.Minute))
	if _, ok := ctrlSrv.leagues.Get(guildID); ok {
		t.Fatal("the guild is still there")
	}
	for deadline := time.After(3 * time.Second); ; {
		var ls uproto.LeagueSync
		select {
		case ls = <-leagueSyncCh:
		case <-deadline:
			t.Fatal("no LeagueSync for the leader")
		}
		if ls.Roleid == leaderID && ls.LeagueId == 0 {
			if ls.Param != leagueSyncExpelled {
				t.Fatalf("LeagueSync %+v", ls)
			}
			break
		}
	}
	_ = st.ReadTx(func(tx *store.Tx) error {
		if _, ok, _ := tx.Get("league", uproto.KeyI64(guildID)); ok {
			t.Error("the guild is still in the database")
		}
		return nil
	})
}

func TestRankingsAndPvpLadder(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "rank_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := int32(time.Now().Unix())
	uid1, uid2 := "rank_u1", "rank_u2"
	r1ID, r2ID := int64(10001), int64(10002)
	r1Name := uproto.EncodeUTF16LE("AlphaKnight")
	r2Name := uproto.EncodeUTF16LE("BetaMage")
	guildID := int64(65539)
	guildName := uproto.EncodeUTF16LE("StarOrder")

	tower1 := make([]byte, 21)
	binary.LittleEndian.PutUint32(tower1[13:17], 8)
	binary.LittleEndian.PutUint32(tower1[17:21], 45)
	mil1 := make([]byte, 12)
	binary.LittleEndian.PutUint32(mil1[0:4], 900)
	binary.LittleEndian.PutUint32(mil1[4:8], 3)
	binary.LittleEndian.PutUint32(mil1[8:12], 2)

	rep := make([]byte, 24)
	binary.BigEndian.PutUint32(rep[4:8], 4)
	binary.BigEndian.PutUint32(rep[12:16], 420) // reputation[1]

	err = st.WriteTx(func(tx *store.Tx) error {
		for _, r := range []struct {
			uid  string
			id   int64
			name []byte
			lvl  uint8
			prof uint8
			fv   uint32
		}{
			{uid1, r1ID, r1Name, 45, 1, 50000},
			{uid2, r2ID, r2Name, 50, 2, 75000},
		} {
			if err := tx.Put("account", uproto.KeyOctets([]byte(r.uid)), encodeMsgForTest(&uproto.Account{
				Rolelist:   []int64{r.id},
				CreateTime: now,
			})); err != nil {
				return err
			}
			if err := tx.Put("base", uproto.KeyI64(r.id), encodeMsgForTest(&uproto.RoleBase{
				Const0:     1,
				Id:         r.id,
				Name:       r.name,
				Accountid:  []byte(r.uid),
				CreateTime: now,
				LeagueId:   guildID,
				Status:     uproto.BaseStatusDefault,
			})); err != nil {
				return err
			}
			det := &uproto.RoleDetail{
				Const0:     1,
				Id:         r.id,
				Level:      r.lvl,
				Prof:       r.prof,
				Exp:        99999,
				FightValue: r.fv,
				PkValue:    3700,
			}
			if r.id == r1ID {
				det.TowerData = tower1
				det.MilitaryRankData = mil1
			}
			if err := tx.Put("detail", uproto.KeyI64(r.id), encodeMsgForTest(det)); err != nil {
				return err
			}
		}
		if err := tx.Put("leaguename", uproto.KeyOctets(guildName), uproto.KeyI64(guildID)); err != nil {
			return err
		}
		return tx.Put("league", uproto.KeyI64(guildID), encodeMsgForTest(&uproto.LeagueInfo{
			LeagueId:   guildID,
			LeagueName: guildName,
			Level:      3,
			ChairmanId: r1ID,
			Reputation: rep,
			Members: []uproto.LeagueMemberInfo{{
				Roleid: r1ID,
				Name:   r1Name,
				Caste:  5,
				Level:  45,
			}},
		}))
	})
	if err != nil {
		t.Fatal(err)
	}

	dbLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dbAddr := dbLn.Addr().String()
	_ = dbLn.Close()
	dbSrv := &gnetsrv.Server{Disp: handler.New(config.Default(), st), MaxFrame: 16 << 20}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	defer dbSrv.Close()

	cCfg := DefaultConfig()
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = dbAddr
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = ""
	cCfg.HestiaAddr = ""
	ctrlSrv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := ctrlSrv.Start(); err != nil {
		t.Fatal(err)
	}
	defer ctrlSrv.Close()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		ctrlSrv.tops.mu.RLock()
		loaded := ctrlSrv.tops.loaded
		ctrlSrv.tops.mu.RUnlock()
		ctrlSrv.pvpLadder.mu.RLock() // the ladder loads in parallel (slower since the home load at DB connect)
		ladder := len(ctrlSrv.pvpLadder.table.Items) > 0
		ctrlSrv.pvpLadder.mu.RUnlock()
		if _, ok := ctrlSrv.leagues.Get(guildID); ok && loaded && ladder {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	gateRaw, err := net.Dial("tcp", ctrlSrv.gates.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gateRaw.Close()
	gateConn := newPeerConn("mock-gate", 1, gateRaw)

	gsRaw, err := net.Dial("tcp", ctrlSrv.lines.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gsRaw.Close()
	gsConn := newPeerConn("mock-gs", 1, gsRaw)

	topReCh := make(chan uproto.GetIntimeTopRe, 16)
	pvpSpecCh := make(chan uproto.GetPvpTopSpecRe, 8)
	pvpRecCh := make(chan uproto.GetPvpladderRecordRe, 8)
	pvpEvCh := make(chan uproto.PvpLadderEventNotify, 8)
	go readPeerFrames(gateConn, func(tid uint32, payload []byte) {
		switch tid {
		case uproto.TypeGetIntimeTopRe:
			var m uproto.GetIntimeTopRe
			if decodeProto(payload, &m) == nil {
				topReCh <- m
			}
		case uproto.TypeGetPvpTopSpecRe:
			var m uproto.GetPvpTopSpecRe
			if decodeProto(payload, &m) == nil {
				pvpSpecCh <- m
			}
		case uproto.TypeGetPvpladderRecordRe:
			var m uproto.GetPvpladderRecordRe
			if decodeProto(payload, &m) == nil {
				pvpRecCh <- m
			}
		case uproto.TypePvpLadderEventNotify:
			var m uproto.PvpLadderEventNotify
			if decodeProto(payload, &m) == nil {
				pvpEvCh <- m
			}
		}
	})

	go readPeerFrames(gsConn, func(tid uint32, payload []byte) {
		if uproto.IsRPC(tid) && len(payload) >= 4 {
			rawXID := binary.BigEndian.Uint32(payload[:4])
			if (rawXID & gnet.RPCRequestBit) == 0 {
				gsConn.resolveRPC(rawXID, payload[4:])
			}
		}
	})

	_ = gateConn.SendProto(uproto.TypeConfigGateRe, &uproto.ConfigGateRe{GateVersion: 17859})
	_ = gsConn.SendProto(uproto.TypeLineRegister, &uproto.LineRegister{ID: 1, Attr: 0, PlayerLimit: 3000})
	var gatePeer *PeerConn
	for deadline := time.Now().Add(2 * time.Second); gatePeer == nil && time.Now().Before(deadline); {
		ctrlSrv.gates.mu.RLock()
		for _, p := range ctrlSrv.gates.gates {
			gatePeer = p
			break
		}
		ctrlSrv.gates.mu.RUnlock()
		time.Sleep(10 * time.Millisecond)
	}
	if gatePeer == nil {
		t.Fatal("gatePeer not registered")
	}

	// Mark both roles online on gate 1 / line 1.
	ctrlSrv.acct.Put(&AccountSession{AccountID: []byte(uid1), AccountKey: uid1, GateSID: gatePeer.sid, GateID: 1, UclientSid: 101})
	ctrlSrv.acct.Put(&AccountSession{AccountID: []byte(uid2), AccountKey: uid2, GateSID: gatePeer.sid, GateID: 1, UclientSid: 102})
	ctrlSrv.roles.SetOnline(&OnlineRole{RoleID: r1ID, AccountID: []byte(uid1), AccountKey: uid1, GateSID: gatePeer.sid, GateID: 1, UclientSid: 101, LineID: 1, Name: r1Name, Level: 45, VipLevel: 2, Prof: 1})
	ctrlSrv.roles.SetOnline(&OnlineRole{RoleID: r2ID, AccountID: []byte(uid2), AccountKey: uid2, GateSID: gatePeer.sid, GateID: 1, UclientSid: 102, LineID: 1, Name: r2Name, Level: 50, VipLevel: 4, Prof: 2})

	// Trigger DB GetRole(DataMask=0x08) for both roles -> handler emits DBUpdateTopInfo (866) to ctrl.
	dbClient := newReconnectClient("test-db", dbAddr, true, nil, nil, nil)
	dbClient.Start()
	defer dbClient.Close()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline) && !dbClient.Connected(); {
		time.Sleep(15 * time.Millisecond)
	}
	for _, rid := range []int64{r1ID, r2ID} {
		if _, err := dbClient.CallRPCSync(uproto.TypeGetRole, &uproto.GetRoleReq{Key: uproto.RoleId{Id: rid}, DataMask: 0x08}, 3*time.Second); err != nil {
			t.Fatalf("GetRole(%d) failed: %v", rid, err)
		}
	}

	// Wait until both roles are reflected in level ranking (TID=1).
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		_ = gateConn.SendProto(uproto.TypeGetIntimeTop, &uproto.GetIntimeTop{Roleid: r1ID, TID: 1, PageID: 0, UclientSid: 101})
		select {
		case re := <-topReCh:
			if re.TID == 1 && len(re.Items) == 2 && re.MaxSize == 2 {
				goto topsReady
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Fatal("timed out waiting for DBUpdateTopInfo to populate IntimeTop TID=1")
topsReady:

	queryTop := func(roleID int64, tid, page int32, sid uint32) uproto.GetIntimeTopRe {
		t.Helper()
		_ = gateConn.SendProto(uproto.TypeGetIntimeTop, &uproto.GetIntimeTop{Roleid: roleID, TID: tid, PageID: page, UclientSid: sid})
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			select {
			case re := <-topReCh:
				if re.TID == tid && re.PageID == page {
					return re
				}
			case <-time.After(50 * time.Millisecond):
			}
		}
		t.Fatalf("timeout waiting GetIntimeTop_Re tid=%d", tid)
		return uproto.GetIntimeTopRe{}
	}

	// 1. Level ranking (TID=1): r2 (lvl 50) #1, r1 (lvl 45) #2.
	t1 := queryTop(r1ID, 1, 0, 101)
	if t1.SelfRank != 2 || t1.Items[0].Roleid != r2ID || t1.Items[1].Roleid != r1ID {
		t.Fatalf("unexpected TID=1 ranking: %+v", t1)
	}
	// 2. FightValue ranking (TID=2) & snapshot ranking (TID=2002): r2 (75000) #1, r1 (50000) #2.
	t2 := queryTop(r2ID, 2, 0, 102)
	if t2.SelfRank != 1 || t2.Items[0].Value != 75000 {
		t.Fatalf("unexpected TID=2 ranking: %+v", t2)
	}
	tSnap := queryTop(r1ID, 2002, 0, 101)
	if len(tSnap.Items) != 2 || tSnap.SelfRank != 2 {
		t.Fatalf("unexpected snapshot TID=2002: %+v", tSnap)
	}
	// 3. Tower ranking for prof 1 (TID=19) and Military ranking (TID=27).
	tTower := queryTop(r1ID, 19, 0, 101)
	if len(tTower.Items) != 1 || tTower.Items[0].Value != 8 || tTower.Items[0].Value2 != -45 {
		t.Fatalf("unexpected tower TID=19: %+v", tTower)
	}
	tMil := queryTop(r1ID, 27, 0, 101)
	if len(tMil.Items) != 1 || tMil.Items[0].Value != 900 || tMil.Items[0].Show1 != 3 || tMil.Items[0].Show2 != 2 {
		t.Fatalf("unexpected military TID=27: %+v", tMil)
	}
	// 4. League ranking (TID=101): StarOrder with level=3, repu=420, members=1.
	tGuild := queryTop(r1ID, 101, 0, 101)
	if tGuild.SelfRank != 1 || len(tGuild.Items) != 1 || tGuild.Items[0].Value != 3 || tGuild.Items[0].Value2 != 420 || tGuild.Items[0].Show1 != 1 {
		t.Fatalf("unexpected guild TID=101: %+v", tGuild)
	}

	// 5. GetSnapshotForTitle RPC (mask=0x04) returns non-empty snapshot tables.
	snapBody, err := gsConn.CallRPCSync(uproto.TypeGetSnapshotForTitle, &uproto.GetSnapshotForTitleReq{TopTypeMask: 0x04}, 2*time.Second)
	if err != nil {
		t.Fatalf("GetSnapshotForTitle RPC failed: %v", err)
	}
	var snapRes uproto.GetSnapshotForTitleRes
	if err := decodeProto(snapBody, &snapRes); err != nil || snapRes.Retcode != 0 || len(snapRes.Tables) == 0 {
		t.Fatalf("unexpected GetSnapshotForTitleRes: %+v err=%v", snapRes, err)
	}

	// 6. PvPLadder: Cmd=12 -> GetPvpTopSpec_Re (859), then r2 beats r1 (Cmd=10, result=0), verify rank swap + DB record.
	var data12 [8]byte
	binary.LittleEndian.PutUint64(data12[:], uint64(r2ID))
	_ = gsConn.SendProto(uproto.TypePVPLadderCommand, &uproto.PVPLadderCommand{Command: 12, Data: data12[:]})
	select {
	case spec := <-pvpSpecCh:
		if spec.Roleid != r2ID || spec.SelfRank != 2 || len(spec.PosList) == 0 || spec.Items[0].Roleid != r1ID {
			t.Fatalf("unexpected initial GetPvpTopSpecRe: %+v", spec)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting GetPvpTopSpecRe")
	}

	var data10 [24]byte
	binary.LittleEndian.PutUint64(data10[0:8], uint64(r2ID))
	binary.LittleEndian.PutUint64(data10[8:16], uint64(r1ID))
	binary.LittleEndian.PutUint32(data10[16:20], 0) // attacker win
	_ = gsConn.SendProto(uproto.TypePVPLadderCommand, &uproto.PVPLadderCommand{Command: 10, Data: data10[:]})
	select {
	case ev := <-pvpEvCh:
		if ev.Attacker != r2ID || ev.Defender != r1ID || ev.AttackerNewRank != 1 || ev.DefenderNewRank != 2 {
			t.Fatalf("unexpected PvpLadderEventNotify: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting PvpLadderEventNotify")
	}

	tPvp := queryTop(r2ID, 8001, 0, 102)
	if tPvp.SelfRank != 1 || len(tPvp.Items) != 2 || tPvp.Items[0].Roleid != r2ID || tPvp.Items[1].Roleid != r1ID {
		t.Fatalf("unexpected PvPLadder TID=8001 after swap: %+v", tPvp)
	}

	_ = gateConn.SendProto(uproto.TypeGetPvpladderRecord, &uproto.GetPvpladderRecord{Roleid: r2ID, UclientSid: 102})
	select {
	case rec := <-pvpRecCh:
		if rec.Roleid != r2ID || rec.Combo != 1 || len(rec.Events) != 1 || rec.Events[0].Newrank != 1 {
			t.Fatalf("unexpected GetPvpladderRecordRe: %+v", rec)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting GetPvpladderRecordRe")
	}
}

func TestGameConfigRoundtrip(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "gamecfg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	roleID := int64(500001)
	if err := st.WriteTx(func(tx *store.Tx) error {
		return tx.Put("base", uproto.KeyI64(roleID), encodeMsgForTest(&uproto.RoleBase{
			Const0: 1, Id: roleID, Name: uproto.EncodeUTF16LE("CfgBot"), Accountid: []byte("acc_cfg"),
			Status: uproto.BaseStatusDefault,
		}))
	}); err != nil {
		t.Fatal(err)
	}
	dbLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dbAddr := dbLn.Addr().String()
	_ = dbLn.Close()
	dbSrv := &gnetsrv.Server{Disp: handler.New(config.Default(), st), MaxFrame: 16 << 20}
	if err := dbSrv.Listen(dbAddr); err != nil {
		t.Fatal(err)
	}
	defer dbSrv.Close()

	cCfg := DefaultConfig()
	cCfg.CtrlListen = "127.0.0.1:0"
	cCfg.LineListen = "127.0.0.1:0"
	cCfg.DBAddr = dbAddr
	cCfg.QueryAddr = ""
	cCfg.BillingAddr = ""
	cCfg.HestiaAddr = ""
	ctrlSrv := NewServer(cCfg, NewPermissiveAuthChecker())
	if err := ctrlSrv.Start(); err != nil {
		t.Fatal(err)
	}
	defer ctrlSrv.Close()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !ctrlSrv.db.Connected() {
		time.Sleep(15 * time.Millisecond)
	}
	if !ctrlSrv.db.Connected() {
		t.Fatal("ctrl failed to connect to db")
	}

	gateRaw, err := net.Dial("tcp", ctrlSrv.gates.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer gateRaw.Close()
	gateConn := newPeerConn("mock-gate", 1, gateRaw)
	setCh := make(chan uproto.SetGameConfigRe, 2)
	getCh := make(chan uproto.GetGameConfigRe, 2)
	go readPeerFrames(gateConn, func(tid uint32, payload []byte) {
		switch tid {
		case uproto.TypeSetGameConfigRe:
			var m uproto.SetGameConfigRe
			if decodeProto(payload, &m) == nil {
				setCh <- m
			}
		case uproto.TypeGetGameConfigRe:
			var m uproto.GetGameConfigRe
			if decodeProto(payload, &m) == nil {
				getCh <- m
			}
		}
	})

	want := []byte{0x12, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0xaa, 0x55}
	_ = gateConn.SendProto(uproto.TypeSetGameConfig, &uproto.SetGameConfig{Roleid: roleID, GameConfig: want, UclientSid: 9})
	select {
	case sr := <-setCh:
		if sr.Result != uproto.ErrSuccess || sr.Roleid != roleID {
			t.Fatalf("SetGameConfig_Re unexpected: %+v", sr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SetGameConfig_Re timeout")
	}

	// Clear cache to verify persistence in DB as well.
	ctrlSrv.roles.mu.Lock()
	delete(ctrlSrv.roles.cached, roleID)
	ctrlSrv.roles.mu.Unlock()

	_ = gateConn.SendProto(uproto.TypeGetGameConfig, &uproto.GetGameConfig{Roleid: roleID, UclientSid: 10})
	select {
	case gr := <-getCh:
		if gr.Result != uproto.ErrSuccess || !bytes.Equal(gr.GameConfig, want) {
			t.Fatalf("GetGameConfig_Re mismatch: ret=%d got=%x want=%x", gr.Result, gr.GameConfig, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("GetGameConfig_Re timeout")
	}
}
