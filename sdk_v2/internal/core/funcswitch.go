package core

import (
	"sync"

	"samsdk/internal/funcswitch"
	"samsdk/internal/gnet"
	"samsdk/internal/logx"
)

// funcswitch.go: SyncFunctionSwitch (502) to ctrl, as the old billing's
// BillingServer::loadFunctionSwitch: funcswitch.xml becomes the group map
// (internal/funcswitch) that every ctrl gets after AnnounceBillClusterid and
// again after a reload (SIGHUP/SIGUSR1). Only with send_funcswitch: true.

type funcSwitchState struct {
	mu      sync.Mutex
	loaded  bool
	payload []byte // SyncFunctionSwitch body, nil when the file failed
}

var funcSwitchByBilling sync.Map // *Billing -> *funcSwitchState

func (b *Billing) fsState() *funcSwitchState {
	v, _ := funcSwitchByBilling.LoadOrStore(b, &funcSwitchState{})
	return v.(*funcSwitchState)
}

// loadFuncSwitch reads funcswitch.xml; a bad file keeps the previous list.
func (b *Billing) loadFuncSwitch() (changed bool) {
	st := b.fsState()
	path := b.Cfg.Rel(b.Cfg.FuncSwitchXML)
	set, err := funcswitch.LoadFile(path)
	st.mu.Lock()
	defer st.mu.Unlock()
	st.loaded = true
	if err != nil {
		logx.Error("BillingServer::loadFunctionSwitch, failed, %v (previous list kept)", err)
		return false
	}
	p := gnet.SyncFunctionSwitch{Data: set.Encode()}.Encode()
	changed = string(p) != string(st.payload)
	st.payload = p
	logx.Info("funcswitch: %s loaded, %d groups, %d functions", path, len(set.Groups), len(set.Names))
	return changed
}

// sendFuncSwitch sends the list to one ctrl (after it announced itself).
func (b *Billing) sendFuncSwitch(s Session) {
	if !b.Cfg.SendFuncSwitch {
		return
	}
	st := b.fsState()
	st.mu.Lock()
	loaded := st.loaded
	st.mu.Unlock()
	if !loaded {
		b.loadFuncSwitch()
	}
	st.mu.Lock()
	p := st.payload
	st.mu.Unlock()
	if p == nil {
		return
	}
	if err := s.Send(gnet.TypeSyncFunctionSwitch, p); err != nil {
		logx.Warn("funcswitch: send to %s: %v", s.Peer(), err)
	}
}

// ReloadFuncSwitch rereads funcswitch.xml and, when it changed, sends it to
// every connected ctrl (loadFunctionSwitch(true)).
func (b *Billing) ReloadFuncSwitch() {
	if !b.Cfg.SendFuncSwitch || !b.loadFuncSwitch() {
		return
	}
	b.mu.Lock()
	sessions := make([]Session, 0, len(b.clusters))
	for _, cc := range b.clusters {
		sessions = append(sessions, cc.sess)
	}
	b.mu.Unlock()
	logx.Info("BillingServer::loadFunctionSwitch, broadcast size=%d", len(sessions))
	for _, s := range sessions {
		b.sendFuncSwitch(s)
	}
}
