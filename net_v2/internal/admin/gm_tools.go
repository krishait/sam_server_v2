package admin

// GM tools on the character page: gs debug commands sent to an online
// character through its gate session (as if the player typed them), and an
// item by mail (online or offline).
//
// gs side (PlayerController::DebugCommandHandler, gs debug on): LineData is
// u16 LE command id + i32 LE args; each command checks the exact size. The
// presets below were read from the original gs:
//
//	1987  {amount}           __GainMoney (amount < 0: take, if enough)
//	10829 {amount}           PlayerAddBindCash
//	1985  {amount}           DebugAddCash (cash shown in the mall)
//	2003  {levels}           ReceiveExp of the exp for that many levels (cap lvl 149)
//	2014  {title}            InsertCommonTitle;  2015 {title} RemoveCommonTitle
//	10808 {from, to}         one item of each tid in [from, to), to-from <= 50
//	10810 {tid, sec, bind}   one item, expires after sec (0: never), bind != 0
//	2008  {world, x, z}      trans (role_tools.go)
//	1004                     ResetPKValue;  1980 full HP/MP;  2072 VIP level up
//	1001                     GoHome

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"samnet/internal/handler"
	"samnet/internal/uproto"
)

type gmArg struct {
	Name string `json:"name"`
	Def  int32  `json:"def"`
}

type gmPreset struct {
	Cmd  int32   `json:"cmd"`
	Name string  `json:"name"`
	Args []gmArg `json:"args"`
	Note string  `json:"note,omitempty"`
}

var gmPresets = []gmPreset{
	{1987, "Золото (+ дати, − забрати)", []gmArg{{"сума", 100000}}, ""},
	{10829, "Бонусні алмази (BindCash)", []gmArg{{"сума", 1000}}, ""},
	{1985, "Алмази (cash, debug gs)", []gmArg{{"сума", 1000}}, "gs DebugAddCash: лише для тестів"},
	{2003, "Рівні (досвідом)", []gmArg{{"скільки рівнів", 1}}, "досвід на N рівнів від поточного, до 150"},
	{2014, "Додати титул", []gmArg{{"id титулу", 0}}, ""},
	{2015, "Забрати титул", []gmArg{{"id титулу", 0}}, ""},
	{10810, "Предмет (1 шт., термін, прив'язка)", []gmArg{{"id предмета", 0}, {"термін, с (0 = без)", 0}, {"прив'язати (0/1)", 0}}, "кілька штук: краще поштою нижче"},
	{10808, "Предмети з id від..до (по 1 шт.)", []gmArg{{"від id", 0}, {"до id (не включно)", 0}}, "не більше 50 id за раз"},
	{1004, "Скинути PK", nil, ""},
	{1980, "Повне HP/MP", nil, ""},
	{2072, "VIP +1 рівень", nil, ""},
	{1001, "Додому (місто відродження)", nil, ""},
}

const (
	gmCmdMin  = 241 // ids from 241 go to PlayerController::GMCommandHandler
	gmMaxArgs = 10
)

// gmCommand builds the LineData of a gs debug command.
func gmCommand(cmd int32, args []int32) []byte {
	b := make([]byte, 2+4*len(args))
	binary.LittleEndian.PutUint16(b, uint16(cmd))
	for i, v := range args {
		binary.LittleEndian.PutUint32(b[2+4*i:], uint32(v))
	}
	return b
}

func gmPresetFor(cmd int32) *gmPreset {
	for i := range gmPresets {
		if gmPresets[i].Cmd == cmd {
			return &gmPresets[i]
		}
	}
	return nil
}

func (a *Admin) gmToolRoutes() {
	a.mux.HandleFunc("/api/roletools/gm", a.handleGMCommand)
	a.mux.HandleFunc("/api/roletools/item-mail", a.handleItemMail)
}

type gmReq struct {
	RoleID int64   `json:"role_id"`
	Cmd    int32   `json:"cmd"`
	Args   []int32 `json:"args"`
}

// handleGMCommand: GET lists the presets, POST sends one command.
func (a *Admin) handleGMCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{"presets": gmPresets})
		return
	}
	if !needPost(w, r) {
		return
	}
	var req gmReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := checkGMReq(req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	rt, ok := a.roleTools()
	if !ok || a.gate == nil {
		writeErr(w, http.StatusServiceUnavailable, "ctrl і gate мають працювати в цьому процесі samnet")
		return
	}
	st := rt.AdminRoleState(req.RoleID)
	switch {
	case st.Pending:
		writeErr(w, http.StatusConflict, "персонаж саме входить у гру або переходить між лініями, спробуйте за хвилину")
		return
	case !st.Online:
		writeErr(w, http.StatusConflict, "персонаж не в грі: команди gs працюють лише для персонажа в грі")
		return
	}
	gateID, lineID, err := a.gate.AdminInjectLineData(req.RoleID, gmCommand(req.Cmd, req.Args))
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	name := "довільна"
	if p := gmPresetFor(req.Cmd); p != nil {
		name = p.Name
	}
	log.Printf("admin: gm role=%d cmd=%d (%s) args=%v (gate %d line %d)", req.RoleID, req.Cmd, name, req.Args, gateID, lineID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "gate_id": gateID, "line_id": lineID,
		"note": "команду передано gs; gs виконує її лише з увімкненим debug",
	})
}

func checkGMReq(req gmReq) error {
	if req.RoleID <= 0 {
		return errors.New("потрібен role_id")
	}
	if req.Cmd < gmCmdMin || req.Cmd > 0xffff {
		return fmt.Errorf("id команди має бути від %d до 65535", gmCmdMin)
	}
	if len(req.Args) > gmMaxArgs {
		return fmt.Errorf("не більше %d чисел", gmMaxArgs)
	}
	p := gmPresetFor(req.Cmd)
	if p == nil {
		return nil
	}
	if len(req.Args) != len(p.Args) {
		return fmt.Errorf("«%s» потребує %d чисел", p.Name, len(p.Args))
	}
	switch req.Cmd {
	case 10808:
		if d := req.Args[1] - req.Args[0]; d <= 0 || d > 50 {
			return errors.New("діапазон id: «до» більше за «від», не більше 50")
		}
	case 2003:
		if req.Args[0] <= 0 || req.Args[0] > 150 {
			return errors.New("рівнів: від 1 до 150")
		}
	case 10810, 2014, 2015:
		if req.Args[0] <= 0 {
			return errors.New("потрібен id")
		}
	}
	return nil
}

// --- item by mail ---

type itemMailReq struct {
	RoleID int64  `json:"role_id"`
	ItemID int32  `json:"item_id"`
	Count  int32  `json:"count"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

// itemMailer is what the mail needs from ctrl (OpsCtrl + IWEBLive parts).
type itemMailer interface {
	AdminWholeServerMailItem(id, count int32) (uproto.RoleItem, error)
}

type mailNotifier interface {
	NotifyNewMail(roleID int64, mailID uint16)
}

func (a *Admin) handleItemMail(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	var req itemMailReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.RoleID <= 0 || req.ItemID <= 0 || req.Count <= 0 || req.Count > 1<<30 {
		writeErr(w, http.StatusBadRequest, "потрібні role_id, item_id і кількість > 0")
		return
	}
	im, ok := a.live.(itemMailer)
	if a.live == nil || !ok {
		writeErr(w, http.StatusServiceUnavailable, "ctrl не запущений у цьому процесі: немає таблиці предметів")
		return
	}
	it, err := im.AdminWholeServerMailItem(req.ItemID, req.Count)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		req.Title = "Подарунок від адміністрації"
	}
	m := uproto.Mail{
		Header: uproto.MailHeader{
			SenderType: 2,
			Title:      uproto.EncodeUTF16LE(req.Title),
			SenderName: uproto.EncodeUTF16LE("Адміністрація"),
		},
		Context:    uproto.EncodeUTF16LE(req.Body),
		AttachObjs: []uproto.RoleItem{it},
	}
	mailID, err := handler.DeliverMail(a.store, req.RoleID, m, iwebMailboxLimit)
	switch {
	case errors.Is(err, handler.ErrMailboxFull):
		writeErr(w, http.StatusConflict, "пошта персонажа заповнена")
		return
	case errors.Is(err, handler.ErrNoRole):
		writeErr(w, http.StatusNotFound, "персонажа не знайдено")
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if n, ok := a.live.(mailNotifier); ok {
		n.NotifyNewMail(req.RoleID, mailID)
	}
	log.Printf("admin: item mail role=%d item=%d x%d (got %d) mail #%d", req.RoleID, req.ItemID, req.Count, it.TotalCount, mailID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mail_id": mailID, "count": it.TotalCount})
}
