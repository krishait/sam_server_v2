package ctrl

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"samnet/internal/uproto"
)

// admin_ops.go (2026-12-06): the panel's "Операції" page calls these, next to
// AdminForbidAccount / AdminSetForbidInfo (forbid_manager.go) and the
// whole-server mail (wholeserver_mail.go).

// AdminGSDebugEnabled reports whether GS->ctrl DebugCommand (999) execution is enabled.
func (s *Server) AdminGSDebugEnabled() bool {
	return s.GSDebugCommandsEnabled()
}

// AdminSetGSDebug toggles GS->ctrl DebugCommand (999) execution at runtime.
func (s *Server) AdminSetGSDebug(enabled bool) {
	s.SetGSDebugCommands(enabled)
}

// AdminTriggerAction runs a cluster maintenance or debug action from the admin panel.
func (s *Server) AdminTriggerAction(action, arg string) (string, error) {
	arg = strings.TrimSpace(arg)
	switch action {
	case "top_refresh":
		if s.tops == nil {
			return "", errors.New("top manager unavailable")
		}
		var mask int32
		if arg != "" {
			v, err := strconv.ParseInt(arg, 10, 32)
			if err != nil {
				return "", fmt.Errorf("invalid mask %q", arg)
			}
			mask = int32(v)
		}
		if mask == 0 {
			mask = topMaskHourly
		}
		go s.tops.RefreshSnapshots(s, mask)
		return fmt.Sprintf("top snapshot refresh started (mask=0x%x)", mask), nil
	case "camp_reward":
		if s.cfg.CentralCS {
			return "", errors.New("camp reward runs on game server ctrls only")
		}
		go s.campReward()
		return "camp weekly reward started", nil
	case "camp_central_clear":
		if !s.cfg.CentralCS {
			return "", errors.New("central camp clear runs on central ctrl only")
		}
		go s.campCentralClear()
		return "central camp clear started", nil
	case "arena_snapshot":
		if !s.cfg.CentralCS {
			return "", errors.New("arena snapshot runs on central ctrl only")
		}
		n := s.arena.DebugFreshSnapshot()
		return fmt.Sprintf("arena snapshot 8003 refreshed (%d entries)", n), nil
	case "pvp_award_debug":
		if s.pvpLadder == nil {
			return "", errors.New("pvp ladder manager unavailable")
		}
		var next bool
		switch arg {
		case "0":
			next = false
		case "1":
			next = true
		default:
			next = !s.pvpLadder.DailyAwardDebugEnabled()
		}
		s.pvpLadder.SetDailyAwardDebug(next)
		return fmt.Sprintf("pvp ladder daily award debug=%v", next), nil
	case "camp_week_offset":
		if s.camp == nil {
			return "", errors.New("camp manager unavailable")
		}
		var n int32
		if arg != "" {
			v, err := strconv.ParseInt(arg, 10, 32)
			if err != nil {
				return "", fmt.Errorf("invalid week offset %q", arg)
			}
			n = int32(v)
		}
		s.camp.SetWeekOffset(n)
		return fmt.Sprintf("week_offset=%d, end_week=%d", n, s.camp.EndWeek()), nil
	default:
		return "", fmt.Errorf("unknown cluster action %q", action)
	}
}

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
