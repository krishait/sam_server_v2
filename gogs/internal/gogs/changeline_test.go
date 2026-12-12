package gogs

import (
	"net"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func TestLoginPlace(t *testing.T) {
	d := &uproto.RoleDetail{WorldTid: 3, Posx: 50, Posy: 12, Posz: 60}
	for _, c := range []struct {
		name    string
		m       uproto.PlayerLogin
		world   int32
		x, y, z float32
	}{
		{"fresh login", uproto.PlayerLogin{}, 3, 50, 12, 60},
		{"manual switch: type 0 with ctrl world and empty pos", uproto.PlayerLogin{WorldTid: 3}, 3, 50, 12, 60},
		{"type 0 ignores ctrl pos", uproto.PlayerLogin{WorldTid: 7, X: 1, Y: 2, Z: 3}, 3, 50, 12, 60},
		{"world change", uproto.PlayerLogin{LoginType: 4, WorldTid: 7, X: 1, Y: 2, Z: 3}, 7, 1, 2, 3},
		{"world change, same world, no height", uproto.PlayerLogin{LoginType: 4, WorldTid: 3, X: 70, Z: 80}, 3, 70, 12, 80},
		{"world change, empty pos, same world", uproto.PlayerLogin{LoginType: 4, WorldTid: 3}, 3, 50, 12, 60},
	} {
		w, x, y, z, from := loginPlace(d, &c.m)
		if w != c.world || x != c.x || y != c.y || z != c.z {
			t.Errorf("%s: got %d (%v %v %v) from %s", c.name, w, x, y, z, from)
		}
	}
}

func TestChangeLineReplyAux(t *testing.T) {
	p := &Player{RoleID: 9, WorldTid: 3, X: 1, Y: 2, Z: 3}
	re := changeLineReply(&uproto.PlayerChangeLine{Roleid: 9, LineID: 2, Reason: 0}, p)
	if len(re.AuxData) != 0 || re.LineID != 2 || re.Retcode != 0 {
		t.Fatalf("reason 0: %+v", re)
	}
	re = changeLineReply(&uproto.PlayerChangeLine{Roleid: 9, LineID: 2, Reason: 5, WorldTid: 400,
		WorldPos: uproto.UCoordinate{WorldID: 77, X: 5}}, p)
	r := gnet.NewReader(re.AuxData)
	if wt, x, y, z := r.I32(), r.F32(), r.F32(), r.F32(); r.Err() != nil || wt != 3 || x != 1 || y != 2 || z != 3 {
		t.Fatalf("aux: %d %v %v %v %v", wt, x, y, z, r.Err())
	}
	if re.WorldTid != 400 || re.WorldPos.WorldID != 77 || re.WorldPos.X != 5 {
		t.Fatalf("echo: %+v", re)
	}
}

// TestChangeLineOut: ctrl's PlayerChangeLine takes the player off the line
// and gets PlayerChangeLine_Re back.
func TestChangeLineOut(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg := DefaultConfig()
	cfg.CtrlAddr = ln.Addr().String()
	s := New(cfg)
	s.Start()
	defer s.Close()
	_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second))
	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var buf []byte
	next := func() (uint32, []byte) {
		tmp := make([]byte, 4096)
		for {
			if typeID, payload, used, ok, ferr := gnet.PeekFrame(buf, maxFrame); ferr != nil {
				t.Fatal(ferr)
			} else if ok {
				buf = buf[used:]
				return typeID, payload
			}
			_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			n, err := conn.Read(tmp)
			if err != nil {
				t.Fatal(err)
			}
			buf = append(buf, tmp[:n]...)
		}
	}
	if typeID, _ := next(); typeID != uproto.TypeLineRegister {
		t.Fatalf("first frame %d", typeID)
	}
	s.world.add(&Player{RoleID: 65537, UclientSid: 44, WorldTid: 3, X: 1, Y: 2, Z: 3})
	w := gnet.NewWriter(64)
	(&uproto.PlayerChangeLine{Roleid: 65537, LineID: 1, WorldTid: 3}).Encode(w)
	if _, err := conn.Write(gnet.Frame(uproto.TypePlayerChangeLine, w.Bytes())); err != nil {
		t.Fatal(err)
	}
	typeID, payload := next()
	if typeID != uproto.TypePlayerChangeLineRe {
		t.Fatalf("reply type %d", typeID)
	}
	var re uproto.PlayerChangeLineRe
	if err := re.Decode(gnet.NewReader(payload)); err != nil {
		t.Fatal(err)
	}
	if re.Retcode != 0 || re.Roleid != 65537 || re.LineID != 1 || re.UclientSid != 44 || re.WorldTid != 3 {
		t.Fatalf("reply %+v", re)
	}
	if s.world.Get(65537) != nil {
		t.Fatal("player still on the line")
	}
}
