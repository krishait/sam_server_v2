package ctrl

import (
	"testing"

	"samnet/internal/uproto"
)

func TestAdminWorldsAndRoleState(t *testing.T) {
	s := &Server{worlds: newWorldManager(), roles: newRoleInfoManager()}
	s.worlds.Register(&uproto.WorldRegister{LineID: 2, WorldTid: 9, PlayerCount: 3})
	s.worlds.Register(&uproto.WorldRegister{LineID: 1, WorldTid: 9, PlayerCount: 1})
	s.worlds.Register(&uproto.WorldRegister{LineID: 1, WorldTid: 1, WorldType: 0})
	w := s.AdminWorlds()
	if len(w) != 2 || w[0].WorldTid != 1 || w[1].WorldTid != 9 || len(w[1].Lines) != 2 || w[1].Lines[0] != 1 || w[1].Players != 4 {
		t.Fatalf("worlds %+v", w)
	}

	if st := s.AdminRoleState(5); st.Online || st.Pending {
		t.Fatalf("offline %+v", st)
	}
	s.roles.SetOnline(&OnlineRole{RoleID: 5, LineID: 2, GateID: 1})
	if st := s.AdminRoleState(5); !st.Online || st.LineID != 2 || st.GateID != 1 {
		t.Fatalf("online %+v", st)
	}
	s.roles.SetPending(&PendingLogin{RoleID: 6})
	if st := s.AdminRoleState(6); !st.Pending || st.Online {
		t.Fatalf("pending %+v", st)
	}
}
