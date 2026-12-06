package ctrl

import (
	"errors"
	"time"

	"samnet/internal/uproto"
)

// admin_ops.go (2026-12-06): the panel's "Операції" page calls these, next to
// AdminForbidAccount / AdminSetForbidInfo (forbid_manager.go) and the
// whole-server mail (wholeserver_mail.go).

// AdminDebugCommand sends DBDebugCommand to DB and returns its answer. The
// original gamedb acts only on cmd 1001 (debug AddCash with 3 ints in
// context); net_v2 DB logs the command and echoes the context.
func (s *Server) AdminDebugCommand(roleID int64, cmd int32, ctx []byte) (int32, []byte, error) {
	if s.db == nil || !s.db.Connected() {
		return 0, nil, ErrDBDown
	}
	raw, err := s.db.CallRPCSync(uproto.TypeDBDebugCommand, &uproto.DBDebugCommandReq{Roleid: roleID, Cmd: cmd, Context: ctx}, 15*time.Second)
	if err != nil {
		return 0, nil, err
	}
	var res uproto.DBDebugCommandRes
	if err := decodeProto(raw, &res); err != nil {
		return 0, nil, err
	}
	return res.Retcode, res.Context, nil
}

// AdminWholeServerMailItem builds a mail item from data_base.bytes (same rules
// as IWEB MailToPlayer); the table is loaded on first use.
func (s *Server) AdminWholeServerMailItem(id, count int32) (uproto.RoleItem, error) {
	b := s.ext.bg
	b.mu.Lock()
	if b.items == nil && s.cfg.BaseDataPath != "" {
		if t, err := LoadItemTable(s.cfg.BaseDataPath); err == nil {
			b.items = t
		}
	}
	t := b.items
	b.mu.Unlock()
	if t == nil {
		return uproto.RoleItem{}, errors.New("таблиця предметів (base_data у gamesys.conf ctrl) не завантажена")
	}
	it, ok := t.MailItem(id, count)
	if !ok {
		return uproto.RoleItem{}, errors.New("предмет не знайдено")
	}
	return it, nil
}
