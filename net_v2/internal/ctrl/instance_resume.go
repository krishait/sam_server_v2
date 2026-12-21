package ctrl

import (
	"encoding/binary"
	"log"
	"sync"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// Back into an instance after a lost connection, as the original
// PlayerLogin::DoLogin: GetSingleInstance (login type 0x12) or GetTeamInstance
// (login type 1) when the template allows it (DYNAMIC_INSTANCE_CONFIG 0x168);
// the world of the login is the instance id. Only for instances a line hosts
// itself (gogs): for them the line tells the way out after such a login, for
// the C++ gs the place before the instance is gone with the online role.
const (
	loginTypeResumeTeam   uint8 = 1
	loginTypeResumeSingle uint8 = 0x12

	gogsInstanceBase uint32 = 0x60000000 // gogs instIDBase
)

type resumeInstance struct {
	inst uint32
	tid  int32
	line int32
	team int64
}

func (im *InstanceManager) noteResume(role int64, r resumeInstance) {
	im.mu.Lock()
	im.resume[role] = r
	im.mu.Unlock()
}

func (im *InstanceManager) dropResume(role int64, inst uint32) {
	im.mu.Lock()
	if r, ok := im.resume[role]; ok && (inst == 0 || r.inst == inst) {
		delete(im.resume, role)
	}
	im.mu.Unlock()
}

func (im *InstanceManager) resumeOf(role int64) (resumeInstance, bool) {
	im.mu.RLock()
	defer im.mu.RUnlock()
	r, ok := im.resume[role]
	return r, ok
}

// resumeTemplates holds the instance templates with a way back.
type resumeTemplates struct {
	once sync.Once
	tids map[int32]bool
}

func (t *resumeTemplates) allows(s *Server, tid int32) bool {
	t.once.Do(func() {
		if t.tids != nil || s.cfg.BaseDataPath == "" {
			return
		}
		el, err := s.elements()
		if err != nil {
			return
		}
		tids := map[int32]bool{}
		eachRecord(el, "DYNAMIC_INSTANCE_CONFIG", func(r *gamedata.Record) {
			if len(r.Raw) >= 0x16c && binary.LittleEndian.Uint32(r.Raw[0x168:]) != 0 {
				tids[int32(r.ID)] = true
			}
		})
		t.tids = tids
	})
	return t.tids[tid]
}

// resumeInstanceLogin turns a plain login into one into the role's instance;
// the result is the line of the instance, 0 when there is none.
func (s *Server) resumeInstanceLogin(msg *uproto.PlayerLogin) int32 {
	if msg.LoginType != 0 || s.cfg.CentralCS || msg.Flag != 0 {
		return 0
	}
	r, ok := s.insts.resumeOf(msg.Roleid)
	if !ok || !s.lines.HasLine(r.line) || !s.resumeTpl.allows(s, r.tid) {
		return 0
	}
	if r.team != 0 && r.team != msg.TeamID {
		return 0
	}
	msg.LoginType = loginTypeResumeSingle
	if r.team != 0 {
		msg.LoginType = loginTypeResumeTeam
	}
	msg.WorldTid = int32(r.inst)
	log.Printf("ctrl[inst] login role=%d back into inst=%d (tid=%d) on line=%d", msg.Roleid, r.inst, r.tid, r.line)
	return r.line
}
