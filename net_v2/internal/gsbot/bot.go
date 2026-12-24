// Package gsbot is a headless game client: it logs in through the gate like
// the real client (Challenge -> CommonResponse -> KeyExchange -> RoleList ->
// SelectRole -> EnterWorld) and then talks to gs with LineData commands built
// from gs_spec.json. Used for regression checks, load tests and replaying
// recorded sessions on a test server.
package gsbot

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"samnet/internal/gate"
	"samnet/internal/gnet"
	"samnet/internal/gsproto"
	"samnet/internal/uproto"
)

// Config describes one bot account.
type Config struct {
	Addr      string // gate address host:port
	UID       string // account (CommonResponse uid)
	Token     string // login token as the client sends it (site-signed when ctrlext enforces it)
	ChannelID int32
	Device    string
	Mac       []byte
	Timeout   time.Duration // per step, default 10s
	Logf      func(format string, args ...any)
}

// Bot is one connected client.
type Bot struct {
	cfg  Config
	conn net.Conn
	spec *gsproto.Spec

	wmu    sync.Mutex
	icrypt *gate.ARCFour // C2S stream cipher

	orc4   *gate.ARCFour
	ocrypt *gate.MPPCDecompressor
	rawBuf []byte
	decBuf []byte
	plain  bool // before KeyExchange frames are not encrypted

	Lines  []uproto.LineInfo
	Roles  []uproto.NetRoleInfo
	RoleID int64
	LineID int32
	World  uproto.SelectRoleRe

	// OnS2C is called for every gs command received in Run.
	OnS2C func(m *gsproto.Msg)
	// OnFrame is called for every other gate frame received in Run.
	OnFrame func(typeID uint32, payload []byte)

	state *State // game.go Track

	icKey, ocKey []byte // of the login, ChangeServer
	flag         uint8  // of ChangeCS: 1 into the cross server, 2 back
}

// Frame is one gate protocol frame.
type Frame struct {
	Type    uint32
	Payload []byte
}

// Dial connects to the gate.
func Dial(cfg Config) (*Bot, error) {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.Device == "" {
		cfg.Device = "gsbot"
	}
	if len(cfg.Mac) == 0 {
		cfg.Mac = make([]byte, 6)
		_, _ = rand.Read(cfg.Mac)
		cfg.Mac[0] = 0x02
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	c, err := net.DialTimeout("tcp", cfg.Addr, cfg.Timeout)
	if err != nil {
		return nil, err
	}
	return &Bot{cfg: cfg, conn: c, spec: gsproto.Default(), ocrypt: gate.NewMPPCDecompressor(), plain: true}, nil
}

// Close drops the connection.
func (b *Bot) Close() error { return b.conn.Close() }

func frame(typeID uint32, payload []byte) []byte {
	w := gnet.NewWriter(len(payload) + 10)
	w.CompactUint(typeID)
	w.CompactUint(uint32(len(payload)))
	w.Raw(payload)
	return w.Bytes()
}

func decodeFrame(buf []byte) (Frame, int, error) {
	if len(buf) == 0 {
		return Frame{}, 0, nil
	}
	r := gnet.NewReader(buf)
	t := r.CompactUint()
	n := r.CompactUint()
	if r.Err() != nil {
		if errors.Is(r.Err(), gnet.ErrShort) {
			return Frame{}, 0, nil
		}
		return Frame{}, 0, r.Err()
	}
	if n > 16<<20 {
		return Frame{}, 0, gnet.ErrFrameTooLarge
	}
	h := r.Offset()
	if len(buf) < h+int(n) {
		return Frame{}, 0, nil
	}
	return Frame{Type: t, Payload: append([]byte(nil), buf[h:h+int(n)]...)}, h + int(n), nil
}

// SendProto sends a gate protocol (encrypted after the key exchange).
func (b *Bot) SendProto(typeID uint32, msg interface{ Encode(*gnet.Writer) }) error {
	w := gnet.NewWriter(64)
	if msg != nil {
		msg.Encode(w)
	}
	return b.SendFrame(typeID, w.Bytes())
}

// SendFrame sends a raw gate frame.
func (b *Bot) SendFrame(typeID uint32, payload []byte) error {
	raw := frame(typeID, payload)
	b.wmu.Lock()
	defer b.wmu.Unlock()
	if b.icrypt != nil {
		enc := make([]byte, len(raw))
		b.icrypt.XORKeyStream(enc, raw)
		raw = enc
	}
	_ = b.conn.SetWriteDeadline(time.Now().Add(b.cfg.Timeout))
	_, err := b.conn.Write(raw)
	return err
}

// Recv reads the next gate frame (deadline 0 = no deadline).
func (b *Bot) Recv(deadline time.Duration) (Frame, error) {
	if deadline > 0 {
		_ = b.conn.SetReadDeadline(time.Now().Add(deadline))
	} else {
		_ = b.conn.SetReadDeadline(time.Time{})
	}
	tmp := make([]byte, 32*1024)
	for {
		if b.plain {
			f, n, err := decodeFrame(b.rawBuf)
			if err != nil {
				return Frame{}, err
			}
			if n > 0 {
				b.rawBuf = b.rawBuf[n:]
				return f, nil
			}
		} else {
			f, n, err := decodeFrame(b.decBuf)
			if err != nil {
				return Frame{}, err
			}
			if n > 0 {
				b.decBuf = b.decBuf[n:]
				return f, nil
			}
			if len(b.rawBuf) > 0 { // bytes read before the switch to encryption
				b.feed(b.rawBuf)
				b.rawBuf = nil
				continue
			}
		}
		k, err := b.conn.Read(tmp)
		if err != nil {
			return Frame{}, err
		}
		if b.plain {
			b.rawBuf = append(b.rawBuf, tmp[:k]...)
		} else {
			b.feed(tmp[:k])
		}
	}
}

func (b *Bot) feed(chunk []byte) {
	dec := make([]byte, len(chunk))
	b.orc4.XORKeyStream(dec, chunk)
	b.decBuf = append(b.decBuf, b.ocrypt.Update(dec)...)
}

// expect reads frames until one of the wanted types arrives (others are
// passed to OnFrame). ErrorInfo aborts.
func (b *Bot) expect(want ...uint32) (Frame, error) {
	deadline := time.Now().Add(b.cfg.Timeout)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return Frame{}, fmt.Errorf("timeout waiting for %v", want)
		}
		f, err := b.Recv(left)
		if err != nil {
			return Frame{}, fmt.Errorf("waiting for %v: %w", want, err)
		}
		for _, t := range want {
			if f.Type == t {
				return f, nil
			}
		}
		if f.Type == uproto.TypeErrorInfo {
			var e uproto.ErrorInfo
			_ = e.Decode(gnet.NewReader(f.Payload))
			return f, fmt.Errorf("gate error %d: %s", e.Errcode, e.Info)
		}
		b.cfg.Logf("skip frame %d (%s) while waiting for %v", f.Type, uproto.NameByID(f.Type), want)
		if b.OnFrame != nil {
			b.OnFrame(f.Type, f.Payload)
		}
	}
}

// Login performs the handshake and reads the role list.
func (b *Bot) Login() error {
	f, err := b.expect(uproto.TypeChallenge)
	if err != nil {
		return err
	}
	var ch uproto.Challenge
	if err := ch.Decode(gnet.NewReader(f.Payload)); err != nil {
		return err
	}
	b.cfg.Logf("challenge: version=%d", ch.Version)
	if err := b.SendProto(uproto.TypeCommonResponse, &uproto.CommonResponse{
		ChannelID: b.cfg.ChannelID,
		UID:       []byte(b.cfg.UID),
		Token:     []byte(b.cfg.Token),
		Device:    []byte(b.cfg.Device),
		Mac:       b.cfg.Mac,
	}); err != nil {
		return err
	}
	f, err = b.expect(uproto.TypeKeyExchange)
	if err != nil {
		return err
	}
	var kx uproto.KeyExchange
	if err := kx.Decode(gnet.NewReader(f.Payload)); err != nil {
		return err
	}
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	b.icKey, b.ocKey = gate.HMACMD5(nil, kx.Nonce), gate.HMACMD5(nil, nonce)
	ic, err := gate.NewARCFour(b.icKey)
	if err != nil {
		return err
	}
	oc, err := gate.NewARCFour(b.ocKey)
	if err != nil {
		return err
	}
	b.wmu.Lock()
	b.icrypt = ic
	b.wmu.Unlock()
	b.orc4 = oc
	b.plain = false
	if err := b.SendProto(uproto.TypeKeyExchange, &uproto.KeyExchange{Nonce: nonce}); err != nil {
		return err
	}
	f, err = b.expect(uproto.TypeLineList)
	if err != nil {
		return err
	}
	var ll uproto.LineList
	if err := ll.Decode(gnet.NewReader(f.Payload)); err != nil {
		return err
	}
	b.Lines = ll.Linelist
	if _, err := b.expect(uproto.TypeOnlineAnnounce); err != nil {
		return err
	}
	if err := b.SendFrame(uproto.TypeLineListRe, []byte{0}); err != nil {
		return err
	}
	handle := int32(0)
	for i := 0; i < 64; i++ {
		if err := b.SendProto(uproto.TypeRoleList, &uproto.RoleList{Accountid: []byte(b.cfg.UID), Handle: handle}); err != nil {
			return err
		}
		f, err := b.expect(uproto.TypeRoleListRe)
		if err != nil {
			return err
		}
		var rl uproto.RoleListRe
		if err := rl.Decode(gnet.NewReader(f.Payload)); err != nil {
			return fmt.Errorf("RoleList_Re: %w", err)
		}
		if rl.Result != 0 {
			return fmt.Errorf("RoleList_Re result %d", rl.Result)
		}
		if rl.Handle < 0 {
			break
		}
		if rl.Roleinfo.Id != 0 {
			b.Roles = append(b.Roles, rl.Roleinfo)
		}
		handle = rl.Handle + 1
	}
	b.cfg.Logf("logged in: %d lines, %d roles", len(b.Lines), len(b.Roles))
	return nil
}

// ChangeServer follows ChangeCS_Re to a gate of the other server: the way of a
// matched team into the cross server (flag 1) and back (2). The keys of the
// login stay, KeyReestablish takes the place of the handshake. The caller
// closes the old connection.
func (b *Bot) ChangeServer(addr string, re *uproto.ChangeCSRe, srcCluster int32) (*Bot, error) {
	cfg := b.cfg
	cfg.Addr = addr
	n, err := Dial(cfg)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Bot, error) {
		n.Close()
		return nil, err
	}
	n.icKey, n.ocKey = b.icKey, b.ocKey
	if _, err := n.expect(uproto.TypeChallenge); err != nil {
		return fail(err)
	}
	if err := n.SendProto(uproto.TypeKeyReestablish, &uproto.KeyReestablish{Accountid: re.Accountid, Roleid: re.Roleid, Flag: re.Flag,
		PlatformType: re.PlatformType, SrcClusterID: srcCluster, Random: re.Random}); err != nil {
		return fail(err)
	}
	ic, err := gate.NewARCFour(n.icKey)
	if err != nil {
		return fail(err)
	}
	oc, err := gate.NewARCFour(n.ocKey)
	if err != nil {
		return fail(err)
	}
	n.wmu.Lock()
	n.icrypt = ic
	n.wmu.Unlock()
	n.orc4 = oc
	n.plain = false
	if _, err := n.expect(uproto.TypeOnlineAnnounce); err != nil {
		return fail(err)
	}
	n.flag = re.Flag
	return n, n.EnterWorld(re.Roleid, 0)
}

// EnterWorld selects a role (0 = first) on a line (0 = first) and enters the world.
func (b *Bot) EnterWorld(roleID int64, lineID int32) error {
	if roleID == 0 {
		if len(b.Roles) == 0 {
			return errors.New("account has no roles")
		}
		roleID = b.Roles[0].Id
	}
	if lineID == 0 && len(b.Lines) > 0 {
		lineID = b.Lines[0].ID
	}
	if err := b.SendProto(uproto.TypeSelectRole, &uproto.SelectRole{Roleid: roleID, LineID: lineID, Flag: b.flag}); err != nil {
		return err
	}
	f, err := b.expect(uproto.TypeSelectRoleRe)
	if err != nil {
		return err
	}
	if err := b.World.Decode(gnet.NewReader(f.Payload)); err != nil {
		return err
	}
	if b.World.Result != 0 {
		return fmt.Errorf("SelectRole_Re result %d", b.World.Result)
	}
	b.RoleID, b.LineID = roleID, b.World.LineID
	if b.LineID == 0 {
		b.LineID = lineID
	}
	b.cfg.Logf("role %d selected: world %d line %d pos %.1f %.1f %.1f", roleID, b.World.WorldTid, b.LineID, b.World.X, b.World.Y, b.World.Z)
	return b.SendProto(uproto.TypeEnterWorld, &uproto.EnterWorld{Roleid: roleID})
}

// Send builds a gs command from spec names (see gsproto.Spec.Encode) and sends it.
func (b *Bot) Send(name string, vals map[string]any) error {
	data, err := b.spec.Encode(gsproto.C2S, name, vals)
	if err != nil {
		return err
	}
	return b.SendRaw(data)
}

// SendRaw sends raw gs command bytes (u16 id + fields).
func (b *Bot) SendRaw(data []byte) error {
	return b.SendProto(uproto.TypeLineData, &uproto.LineData{Data: data})
}

// CreateRole creates a new character on this account (prof 1..6, gender 0..1).
func (b *Bot) CreateRole(prof, gender uint8) (uproto.NetRoleInfo, error) {
	if err := b.SendProto(uproto.TypeCreateRole, &uproto.CreateRoleMsg{
		Accountid: []byte(b.cfg.UID),
		Roleinfo:  uproto.CreateRoleInfo{Prof: prof, Gender: gender},
	}); err != nil {
		return uproto.NetRoleInfo{}, err
	}
	f, err := b.expect(uproto.TypeCreateRoleRe)
	if err != nil {
		return uproto.NetRoleInfo{}, err
	}
	var re uproto.CreateRoleReFull
	if err := re.Decode(gnet.NewReader(f.Payload)); err != nil {
		return uproto.NetRoleInfo{}, fmt.Errorf("CreateRole_Re: %w", err)
	}
	if re.Result != 0 {
		return uproto.NetRoleInfo{}, fmt.Errorf("CreateRole_Re result %d", re.Result)
	}
	b.Roles = append(b.Roles, re.Roleinfo)
	return re.Roleinfo, nil
}

// RequestChangeLine asks the gate/ctrl to switch the active character to lineID.
func (b *Bot) RequestChangeLine(lineID int32) error {
	return b.SendProto(uproto.TypeReLogin, &uproto.ReLogin{Roleid: b.RoleID, LineID: lineID})
}

// ConfirmEnterWorld sends EnterWorld for the currently selected role (e.g. after a line switch).
func (b *Bot) ConfirmEnterWorld() error {
	return b.SendProto(uproto.TypeEnterWorld, &uproto.EnterWorld{Roleid: b.RoleID})
}

func encodeSubOp(cmd uint16, typ uint32, msg interface{ Encode(*gnet.Writer) }) []byte {
	w := gnet.NewWriter(64)
	if msg != nil {
		msg.Encode(w)
	}
	body := w.Bytes()
	out := make([]byte, 0, 10+len(body))
	out = binary.LittleEndian.AppendUint16(out, cmd)
	out = binary.LittleEndian.AppendUint32(out, typ)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(body)))
	return append(out, body...)
}

// MailOp sends C2S mail_op (cmd 58) wrapping a GNET mail protocol.
func (b *Bot) MailOp(typ uint32, msg interface{ Encode(*gnet.Writer) }) error {
	return b.SendRaw(encodeSubOp(58, typ, msg))
}

// AuctionOp sends C2S auction_op (cmd 60) wrapping a GNET auction protocol.
func (b *Bot) AuctionOp(typ uint32, msg interface{ Encode(*gnet.Writer) }) error {
	return b.SendRaw(encodeSubOp(60, typ, msg))
}

// Logout sends C2S logout (logout_type 0).
func (b *Bot) Logout() error {
	return b.Send("logout", map[string]any{"logout_type": 0})
}

// Ping sends a keep-alive.
func (b *Bot) Ping() error {
	return b.SendProto(uproto.TypePingCounter, &uproto.PingCounter{Counter: float32(time.Now().UnixMilli() % 100000)})
}

// Run reads frames until ctx ends or the connection drops, decoding gs
// commands and pinging every 15 seconds.
func (b *Bot) Run(ctx context.Context) error {
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				_ = b.conn.SetReadDeadline(time.Now())
				return
			case <-t.C:
				_ = b.Ping()
			}
		}
	}()
	for {
		f, err := b.Recv(0)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if f.Type == uproto.TypeLineData {
			var ld uproto.LineData
			if ld.Decode(gnet.NewReader(f.Payload)) == nil && b.OnS2C != nil {
				b.OnS2C(b.spec.Decode(gsproto.S2C, ld.Data))
			}
			continue
		}
		if b.OnFrame != nil {
			b.OnFrame(f.Type, f.Payload)
		}
	}
}
