package gogs

import (
	"sync/atomic"
	"testing"
)

// What still runs for a player who left must not keep his old state: the next
// login on the line would take the old bag for its own and lose what the role
// got on another line or server since.
func TestLeftPlayerKeepsNothing(t *testing.T) {
	s := New(Config{})
	p := &Player{RoleID: 7, gone: new(atomic.Bool), info: &roleData{Id: 7}}
	s.world.add(p)
	touch := func() {
		s.bagOf(p)
		s.growOf(p)
		s.exchRole(p)
		s.instLimitOf(p)
		s.instGradeOf(p, 1)
		s.mountOf(p)
		s.taskRole(p)
		mz := s.mazeSt()
		mz.mu.Lock()
		mz.of(p)
		mz.mu.Unlock()
	}
	kept := func() (n int) {
		return len(s.bags.m) + len(s.grown.m) + len(s.exchSt().roles) + len(s.instSt().limits) + len(s.instSt().grades) + len(s.mounts.m) +
			len(s.taskSt().roles) + len(s.mazeSt().roles)
	}
	touch()
	if n := kept(); n != 8 {
		t.Fatalf("%d states of a player who is here", n)
	}
	s.leave(p.RoleID)
	touch()
	if n := kept(); n != 0 || !p.left() {
		t.Fatalf("%d states of a player who left", n)
	}
}
