package ctrl

import (
	"fmt"
	"sync"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// iweb_mail_ext.go (2026-12-07): what IWEB MailToPlayer needs from ctrl
// beyond plain mail (internal/admin/iweb.go uses these through an optional
// interface):
//
//   - IWEBTemplateMail: mailtid = SYSTEM_MAIL_CONFIG template
//     (GMMailCallback::ConstructMail): template items (location 3 skipped,
//     proctype 0x20000010), money, bind cash, exp. No multiplier.
//   - IWEBRecentRoles: playerid -3 = RoleInfoManager::GetRolesOnlineRecently,
//     roles online now or logged out less than an hour ago.
//   - IWEBWholeServerMailRunning: playerid -1/-2 go through
//     AdminSendMailWholeServer (wholeserver_mail.go).

const iwebRecentWindow = 3600 // seconds, GetRolesOnlineRecently

type recentOffline struct {
	mu          sync.Mutex
	when        map[int64]int64
	forbidLines map[int32]bool // ForbidLine
}

func newRecentOffline() *recentOffline { return &recentOffline{when: make(map[int64]int64)} }

// iwebNoteOffline remembers when a role went offline (RoleInfo +0x34).
func (s *Server) iwebNoteOffline(roleID int64) {
	r := s.ext.recentOff
	if r == nil || roleID <= 0 {
		return
	}
	now := time.Now().Unix()
	r.mu.Lock()
	r.when[roleID] = now
	if len(r.when) > 4096 {
		for id, t := range r.when {
			if now-t >= iwebRecentWindow {
				delete(r.when, id)
			}
		}
	}
	r.mu.Unlock()
}

// IWEBRecentRoles lists roles online now or offline for less than an hour.
func (s *Server) IWEBRecentRoles() []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, o := range s.roles.AllOnline() {
		if !seen[o.RoleID] {
			seen[o.RoleID] = true
			out = append(out, o.RoleID)
		}
	}
	if r := s.ext.recentOff; r != nil {
		now := time.Now().Unix()
		r.mu.Lock()
		for id, t := range r.when {
			if now-t < iwebRecentWindow && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		r.mu.Unlock()
	}
	return out
}

// IWEBTemplateMail fills m from SYSTEM_MAIL_CONFIG tid. False when the
// template is unknown (the original still sends title and text then).
func (s *Server) IWEBTemplateMail(tid int32, m *uproto.Mail) bool {
	el, err := s.elements()
	if err != nil || tid <= 0 {
		return false
	}
	r, err := el.GetByName("SYSTEM_MAIL_CONFIG", uint32(tid))
	if err != nil {
		return false
	}
	for i := 0; i < 5; i++ {
		id := recInt(r, fmt.Sprintf("items[%d].item_tid", i))
		cnt := recInt(r, fmt.Sprintf("items[%d].item_count", i))
		if id <= 0 || cnt == 0 {
			continue
		}
		it, err := s.AdminWholeServerMailItem(id, cnt)
		if err != nil {
			it = uproto.RoleItem{Id: id, TotalCount: cnt, Location: itemLocationOf(el, id), Proctype: 0x20000010}
		}
		if it.Location == 3 {
			continue
		}
		m.AttachObjs = append(m.AttachObjs, it)
	}
	if v := recInt(r, "money"); v > 0 {
		m.AttachMoney = int64(v)
	}
	if v := recInt(r, "bind_cash"); v > 0 {
		m.AttachBindCash = int64(v)
	}
	if v := recInt(r, "exp"); v > 0 {
		m.AttachExp = int64(v)
	}
	return true
}

// IWEBWholeServerMailRunning is IWEBManager::IsSendMailWholeServer.
func (s *Server) IWEBWholeServerMailRunning() bool {
	w := s.ext.wsMail
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.running
}

// --- ForbidLine / AllowLine (IWEBReqForbidLine / IWEBReqAllowLine) ---

// typeGMSetUrgencyGameData is GMSetUrgencyGameData (1052), ctrl -> every GS.
const typeGMSetUrgencyGameData uint32 = 1052

// gmSetUrgencyGameData: type 99 = line switch, op 1 forbid / 2 allow.
type gmSetUrgencyGameData struct {
	Type uint32
	Op   uint32
	Line int64
	Arg  int64
}

func (m *gmSetUrgencyGameData) Encode(w *gnet.Writer) {
	w.U32(m.Type)
	w.U32(m.Op)
	w.I64(m.Line)
	w.I64(m.Arg)
}

// IWEBSetLineForbid broadcasts the line switch to every GS (as the original)
// and remembers it for LineInfo.
func (s *Server) IWEBSetLineForbid(line int32, forbid bool) {
	op := uint32(2)
	if forbid {
		op = 1
	}
	r := s.ext.recentOff
	r.mu.Lock()
	if r.forbidLines == nil {
		r.forbidLines = map[int32]bool{}
	}
	if forbid {
		r.forbidLines[line] = true
	} else {
		delete(r.forbidLines, line)
	}
	r.mu.Unlock()
	if s.lines != nil {
		s.lines.BroadcastProto(typeGMSetUrgencyGameData, &gmSetUrgencyGameData{Type: 99, Op: op, Line: int64(line)}, 0)
	}
}

// IWEBLineForbidden: was the line closed with ForbidLine (since ctrl start).
func (s *Server) IWEBLineForbidden(line int32) bool {
	r := s.ext.recentOff
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.forbidLines[line]
}
