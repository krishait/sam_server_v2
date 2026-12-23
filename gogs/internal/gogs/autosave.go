package gogs

import (
	"log"
	"math/rand"
	"sync"
	"time"
)

// autosave.go: PlayerImpl::AutoSaveData. gs writes a role to the DB every
// 200..217 heartbeats, not only when it leaves, so a crash costs a few minutes.
// Everything of the role goes in one PutRole: a quest and its reward can not be
// saved apart from each other.
//
// Not while the DB works on the bag of the role (mail.go syncStart): the bag
// written now would undo what the DB just did. The other way round syncStart
// waits for a save that is on its way.
//
// Unlike gs a line that is stopped (SIGTERM) saves its players first: gs is
// stopped by ctrl, which logs them out before.

const (
	autosaveMin    = 200 * time.Second
	autosaveSpread = 18 // more seconds, random
	closeSaveLimit = 8 * time.Second
)

func (s *Server) autosaveSoon() time.Time {
	return time.Now().Add(autosaveMin + time.Duration(rand.Intn(autosaveSpread))*time.Second)
}

func (s *Server) autosaveTicker() {
	if s.db == nil || !s.cfg.SaveRoles || s.saveStop != nil {
		return
	}
	s.saveStop = make(chan struct{})
	go func(stop chan struct{}) {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-t.C:
				s.autosave(now)
			}
		}
	}(s.saveStop)
}

// autosave starts the saves that are due.
func (s *Server) autosave(now time.Time) {
	for _, v := range s.world.Players() {
		p := s.world.Get(v.RoleID)
		if p == nil || p.info == nil || !s.world.isReady(p) {
			continue
		}
		s.world.mu.Lock()
		due := !p.saveAt.IsZero() && !now.Before(p.saveAt)
		if due || p.saveAt.IsZero() {
			p.saveAt = s.autosaveSoon()
		}
		s.world.mu.Unlock()
		if !due {
			continue
		}
		done := s.saveBegin(p.RoleID)
		if done == nil { // CanSave says no: again in a moment
			s.world.mu.Lock()
			p.saveAt = now.Add(time.Second)
			s.world.mu.Unlock()
			continue
		}
		go func() {
			defer done()
			if err := s.putRole(p); err != nil {
				log.Printf("gogs: autosave role=%d: %v", p.RoleID, err)
				s.count("save.failed")
				return
			}
			s.count("save.auto")
		}()
	}
}

// saveBegin keeps new requests for the bag waiting until the returned function
// is called; nil: the DB works on the bag, or the role is leaving.
func (s *Server) saveBegin(role int64) func() {
	ms := &s.mail
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if ms.pend[role] != nil || ms.applying[role] != nil || ms.leaving[role] || ms.saving[role] != nil {
		return nil
	}
	if ms.saving == nil {
		ms.saving = map[int64]chan struct{}{}
	}
	ch := make(chan struct{})
	ms.saving[role] = ch
	return func() {
		ms.mu.Lock()
		delete(ms.saving, role)
		ms.mu.Unlock()
		close(ch)
	}
}

// saveLock locks the requests of the bags when no autosave of the role is on
// its way (its DB call has a time limit).
func (s *Server) saveLock(role int64) *mailState {
	ms := &s.mail
	for {
		ms.mu.Lock()
		ch := ms.saving[role]
		if ch == nil {
			return ms
		}
		ms.mu.Unlock()
		<-ch
	}
}

// saveAll is for a line that stops: every role leaves and is saved.
func (s *Server) saveAll() {
	if s.db == nil || !s.cfg.SaveRoles || !s.db.connected() {
		return
	}
	l := s.world.Players()
	if len(l) == 0 {
		return
	}
	var wg sync.WaitGroup
	for _, v := range l {
		wg.Add(1)
		go func(role int64) {
			defer wg.Done()
			s.leave(role)
		}(v.RoleID)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		log.Printf("gogs: stopping, %d roles saved", len(l))
	case <-time.After(closeSaveLimit):
		log.Printf("gogs: stopping, not all of %d roles saved in %v", len(l), closeSaveLimit)
	}
}
