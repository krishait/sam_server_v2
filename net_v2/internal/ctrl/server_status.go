package ctrl

import (
	"fmt"
	"log"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// server_status.go (2026-12-08): CtrlServer::BroadcastStatus /
// RawBroadcastStatus of the original ctrl.
//
//   - load = online * 200 / fake_max_player_num ([CtrlServer], read by the
//     original into AccountManager::SetPlayerLimit), at most 200; with no
//     fake_max_player_num the original divides by 0 and gets 0, so does this.
//   - ServerAttr: the load is the low byte of AnnounceServerAttribute.Attr
//     (the gate puts Attr into the Challenge nonce for the client).
//   - BroadcastStatus runs on logins / logouts at most every 10 s:
//     AnnounceServerAttribute to all gates + PlayerOnlineNumNotify to lines
//     (net_v2 sends the latter on every change, broadcastOnlineNum), and logs "online, fakemax, robotnum (offline robots), load, attr, mask,
//     group". net_v2 logs only when one of the numbers changed and sends a
//     late update when the last change fell inside the 10 s window.

const serverStatusInterval = 10 * time.Second

type serverStatusState struct {
	mu        sync.Mutex
	last      time.Time
	scheduled bool
	attr      uint32
	logged    string
}

// robotCount is AccountManager::GetRobotPlayerNumber (online offline robots).
func (s *Server) robotCount() int {
	s.roles.mu.RLock()
	defer s.roles.mu.RUnlock()
	n := 0
	for _, o := range s.roles.online {
		if o.Robot {
			n++
		}
	}
	return n
}

// onlineAccounts is AccountManager::GetAccountSize (robots included).
func (s *Server) onlineAccounts() int {
	if s.acct == nil {
		return 0
	}
	return s.acct.Count()
}

// serverLoad is the load byte of RawBroadcastStatus.
func serverLoad(online int64, fakeMax int64) uint8 {
	if fakeMax <= 0 || online <= 0 {
		return 0
	}
	load := float64(online*200) / float64(fakeMax)
	if load > 200 {
		return 200
	}
	return uint8(load)
}

// serverAttr is ServerAttr::GetAttr (only the load is set in net_v2).
func (s *Server) serverAttr() uint32 {
	return uint32(serverLoad(int64(s.onlineAccounts()), int64(s.cfg.FakeMaxPlayerNum)))
}

// rawBroadcastStatus is RawBroadcastStatus.
func (s *Server) rawBroadcastStatus() {
	online := s.onlineAccounts()
	attr := s.serverAttr()
	mask := s.funcMask()
	if s.gates != nil {
		s.gates.BroadcastProto(uproto.TypeAnnounceServerAttr, &uproto.AnnounceServerAttribute{Attr: attr, FuncMask: mask})
	}
	line := fmt.Sprintf("online=%d, fakemax=%d, robotnum=%d, load=%d, attr=%d, mask=%#x, group=%s",
		online, s.cfg.FakeMaxPlayerNum, s.robotCount(), attr&0xff, attr, mask, s.funcSwitchGroupName())
	if s.ext == nil {
		return
	}
	st := &s.ext.status
	st.mu.Lock()
	changed := line != st.logged
	st.attr, st.logged = attr, line
	st.mu.Unlock()
	if changed {
		log.Printf("ctrl status %s", line)
	}
}

// broadcastStatus is BroadcastStatus (at most every 10 s).
func (s *Server) broadcastStatus() {
	if s.ext == nil {
		return
	}
	st := &s.ext.status
	st.mu.Lock()
	wait := serverStatusInterval - time.Since(st.last)
	if wait > 0 {
		if !st.scheduled {
			st.scheduled = true
			time.AfterFunc(wait, func() {
				st.mu.Lock()
				st.scheduled = false
				st.mu.Unlock()
				s.broadcastStatus()
			})
		}
		st.mu.Unlock()
		return
	}
	st.last = time.Now()
	st.mu.Unlock()
	s.rawBroadcastStatus()
	// PlayerOnlineNumNotify: broadcastOnlineNum already sends it on every change.
}

func (s *Server) funcSwitchGroupName() string {
	if s.cfg.FuncSwitchGroup != "" {
		return s.cfg.FuncSwitchGroup
	}
	return funcSwitchGroup
}
