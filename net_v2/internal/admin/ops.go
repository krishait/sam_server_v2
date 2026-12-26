package admin

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"strings"

	"samnet/internal/uproto"
)

// "Операції" page (2026-12-06, net_v2 section 3): account bans through DB,
// cash-trade switch, whole-server mail with progress / stop, DBDebugCommand
// and the state of ctrl's background work. Separate page (/ops) so index.html
// only gets a nav link. Every POST lands in the admin journal (journal middleware).

//go:embed ui/ops.html
var opsHTML []byte

// OpsCtrl is implemented by *ctrl.Server; the panel type-asserts the Live value.
type OpsCtrl interface {
	AdminForbidView() map[string]any
	AdminForbidAccount(accountID string, typ uint8, seconds int32, reason string) ([]uproto.RoleForbid, error)
	AdminSetForbidInfo(cashSell uint32) error
	AdminSendMailWholeServer(m uproto.Mail, lmin, lmax uint8) error
	AdminStopMailWholeServer() bool
	AdminWholeServerMailView() map[string]any
	AdminWholeServerMailItem(id, count int32) (uproto.RoleItem, error)
	AdminDebugCommand(roleID int64, cmd int32, ctx []byte) (int32, []byte, error)
	AdminBackgroundView() map[string]any
	LoadForbidsFromDB()
}

// ClusterOpsCtrl is an optional extension of OpsCtrl for runtime debug toggles
// and quick cluster maintenance actions.
type ClusterOpsCtrl interface {
	AdminGSDebugEnabled() bool
	AdminSetGSDebug(enabled bool)
	AdminTriggerAction(action, arg string) (string, error)
}

func (a *Admin) opsRoutes() {
	a.mux.HandleFunc("/ops", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(opsHTML)
	})
	a.mux.HandleFunc("/api/ops/state", a.handleOpsState)
	a.mux.HandleFunc("/api/ops/forbid", a.handleOpsForbid)
	a.mux.HandleFunc("/api/ops/forbid/reload", a.handleOpsForbidReload)
	a.mux.HandleFunc("/api/ops/forbidinfo", a.handleOpsForbidInfo)
	a.mux.HandleFunc("/api/ops/wsmail", a.handleOpsWSMail)
	a.mux.HandleFunc("/api/ops/wsmail/stop", a.handleOpsWSMailStop)
	a.mux.HandleFunc("/api/ops/debug", a.handleOpsDebug)
	a.mux.HandleFunc("/api/ops/gs-debug", a.handleOpsGSDebug)
	a.mux.HandleFunc("/api/ops/cluster-action", a.handleOpsClusterAction)
}

func (a *Admin) clusterOpsCtrl(w http.ResponseWriter) (ClusterOpsCtrl, bool) {
	if !a.needLive(w) {
		return nil, false
	}
	co, ok := a.live.(ClusterOpsCtrl)
	if !ok {
		writeErr(w, http.StatusNotImplemented, "ctrl не підтримує дії кластера")
		return nil, false
	}
	return co, true
}

func (a *Admin) handleOpsGSDebug(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	co, ok := a.clusterOpsCtrl(w)
	if !ok {
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	co.AdminSetGSDebug(body.Enabled)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": co.AdminGSDebugEnabled()})
}

func (a *Admin) handleOpsClusterAction(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	co, ok := a.clusterOpsCtrl(w)
	if !ok {
		return
	}
	var body struct {
		Action string `json:"action"`
		Arg    string `json:"arg"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Action) == "" {
		writeErr(w, http.StatusBadRequest, "action required")
		return
	}
	msg, err := co.AdminTriggerAction(strings.TrimSpace(body.Action), body.Arg)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "action": body.Action, "message": msg})
}

func (a *Admin) opsCtrl(w http.ResponseWriter) (OpsCtrl, bool) {
	if !a.needLive(w) {
		return nil, false
	}
	o, ok := a.live.(OpsCtrl)
	if !ok {
		writeErr(w, http.StatusNotImplemented, "ctrl не надає операції")
		return nil, false
	}
	return o, true
}

func (a *Admin) handleOpsState(w http.ResponseWriter, r *http.Request) {
	o, ok := a.opsCtrl(w)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"forbid":     o.AdminForbidView(),
		"wsmail":     o.AdminWholeServerMailView(),
		"background": o.AdminBackgroundView(),
	})
}

func (a *Admin) handleOpsForbid(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	o, ok := a.opsCtrl(w)
	if !ok {
		return
	}
	var body struct {
		Account string `json:"account"`
		Type    uint8  `json:"type"`
		Seconds int64  `json:"seconds"` // <= 0 lifts the ban; -1 from the page = permanent handled there
		Reason  string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Account) == "" {
		writeErr(w, http.StatusBadRequest, "account required")
		return
	}
	switch body.Type {
	case 100, 101, 102, 103:
	default:
		writeErr(w, http.StatusBadRequest, "type: 100 вхід, 101 чат, 102 торгівля, 103 продаж")
		return
	}
	if body.Seconds > permanentSeconds {
		body.Seconds = permanentSeconds
	}
	list, err := o.AdminForbidAccount(strings.TrimSpace(body.Account), body.Type, int32(body.Seconds), body.Reason)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(list)})
}

func (a *Admin) handleOpsForbidReload(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	o, ok := a.opsCtrl(w)
	if !ok {
		return
	}
	o.LoadForbidsFromDB()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "forbid": o.AdminForbidView()})
}

func (a *Admin) handleOpsForbidInfo(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	o, ok := a.opsCtrl(w)
	if !ok {
		return
	}
	var body struct {
		CashSell uint32 `json:"cash_sell"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "cash_sell required")
		return
	}
	if err := o.AdminSetForbidInfo(body.CashSell); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *Admin) handleOpsWSMail(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	o, ok := a.opsCtrl(w)
	if !ok {
		return
	}
	var body struct {
		Title     string `json:"title"`
		Text      string `json:"text"`
		Sender    string `json:"sender"`
		Money     int64  `json:"money"`
		BindCash  int64  `json:"bindcash"`
		Cash      int64  `json:"cash"`
		Exp       int64  `json:"exp"`
		ItemID    int32  `json:"item_id"`
		ItemCount int32  `json:"item_count"`
		LevelMin  uint8  `json:"level_min"`
		LevelMax  uint8  `json:"level_max"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Title) == "" {
		writeErr(w, http.StatusBadRequest, "title required")
		return
	}
	if body.Money < 0 || body.BindCash < 0 || body.Cash < 0 || body.Exp < 0 || body.ItemCount < 0 {
		writeErr(w, http.StatusBadRequest, "від’ємні значення")
		return
	}
	sender := body.Sender
	if sender == "" {
		sender = iwebMailSender
	}
	m := uproto.Mail{
		Header: uproto.MailHeader{
			SenderType: 2,
			Title:      uproto.EncodeUTF16LE(body.Title),
			SenderName: uproto.EncodeUTF16LE(sender),
		},
		Context:        uproto.EncodeUTF16LE(body.Text),
		AttachMoney:    body.Money,
		AttachBindCash: body.BindCash,
		AttachCash:     body.Cash,
		AttachExp:      body.Exp,
	}
	if body.ItemID > 0 && body.ItemCount > 0 {
		it, err := o.AdminWholeServerMailItem(body.ItemID, body.ItemCount)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		m.AttachObjs = []uproto.RoleItem{it}
	}
	if err := o.AdminSendMailWholeServer(m, body.LevelMin, body.LevelMax); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *Admin) handleOpsWSMailStop(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	o, ok := a.opsCtrl(w)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stopping": o.AdminStopMailWholeServer()})
}

func (a *Admin) handleOpsDebug(w http.ResponseWriter, r *http.Request) {
	if !needPost(w, r) {
		return
	}
	o, ok := a.opsCtrl(w)
	if !ok {
		return
	}
	var body struct {
		RoleID  int64  `json:"role_id"`
		Cmd     int32  `json:"cmd"`
		Context string `json:"context"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad body")
		return
	}
	code, ctx, err := o.AdminDebugCommand(body.RoleID, body.Cmd, []byte(body.Context))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "retcode": code, "context": string(ctx)})
}
