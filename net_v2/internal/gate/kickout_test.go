package gate

import (
	"net"
	"testing"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

func kickoutPayload(aid string, sid uint32, cause int32) []byte {
	w := gnet.NewWriter(32)
	(&uproto.KickoutAccount{Accountid: []byte(aid), UclientSid: sid, Cause: cause}).Encode(w)
	return w.Bytes()
}

func newKickTestSession(t *testing.T, srv *GateServer, sid uint32, aid string) net.Conn {
	t.Helper()
	c1, c2 := net.Pipe()
	t.Cleanup(func() { _ = c1.Close(); _ = c2.Close() })
	sess := &ClientSession{
		sid:            sid,
		conn:           c1,
		state:          StateDataExchgServer,
		stateEnteredAt: time.Now(),
		lastRecvAt:     time.Now(),
		accountID:      []byte(aid),
	}
	srv.mu.Lock()
	srv.sessions[sid] = sess
	srv.mu.Unlock()
	return c2
}

// A login of the account on another device: the old client must get
// ErrorInfo(33 = ERR_KICKOUT, "logged in on another device") and the socket
// must stay open (ToDisconnect, ready-close in 5 s) so the client reads it
// instead of seeing a broken link and auto-reconnecting.
func TestKickoutAccountSendsErrorInfoBeforeClose(t *testing.T) {
	srv := NewGateServer(InstanceConfig{ID: 1})
	peer := newKickTestSession(t, srv, 201, "acc_kick")

	go srv.HandleCtrlProtocol(uproto.TypeKickoutAccount, kickoutPayload("acc_kick", 201, 33))

	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 256)
	n, err := peer.Read(buf)
	if err != nil {
		t.Fatalf("no ErrorInfo for the kicked client: %v", err)
	}
	typeID, payload, _, err := tryDecodeFrame(buf[:n])
	if err != nil || typeID != uproto.TypeErrorInfo {
		t.Fatalf("want ErrorInfo frame, got type=%d err=%v", typeID, err)
	}
	var ei uproto.ErrorInfo
	if err := ei.Decode(gnet.NewReader(payload)); err != nil || ei.Errcode != 33 {
		t.Fatalf("ErrorInfo: %+v err=%v", ei, err)
	}

	// Still open right after the kick.
	_ = peer.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if _, err := peer.Read(buf); err == nil {
		t.Fatal("unexpected extra data")
	} else if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
		t.Fatalf("socket closed right after the kick: %v", err)
	}
	sess := srv.getSession(201)
	sess.mu.Lock()
	st, rc := sess.state, sess.readyCloseAt
	sess.mu.Unlock()
	if st != StateToDisconnect || rc.IsZero() {
		t.Fatalf("want ToDisconnect with ready-close, got state=%v readyClose=%v", st, rc)
	}

	// The ready-close timer then drops it.
	srv.checkSessionTimeouts(time.Now().Add(6 * time.Second))
	_ = peer.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, err := peer.Read(buf); err == nil {
		t.Fatal("session still open after ready-close")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("session not closed after ready-close")
	}
}

// Cause 0 closes at once without ErrorInfo (C++ CloseSession path).
func TestKickoutAccountCauseZeroClosesAtOnce(t *testing.T) {
	srv := NewGateServer(InstanceConfig{ID: 1})
	peer := newKickTestSession(t, srv, 202, "acc_zero")
	srv.HandleCtrlProtocol(uproto.TypeKickoutAccount, kickoutPayload("acc_zero", 202, 0))
	_ = peer.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	buf := make([]byte, 64)
	if _, err := peer.Read(buf); err == nil {
		t.Fatal("cause 0 must not send anything")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("cause 0 must close the session")
	}
}
