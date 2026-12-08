package admin

// Switch for players' gs debug commands. With gs debug mode on, every player
// can send debug commands (ids 10, 11, 331 and 1000+, e.g. "trans"). The
// gates of this process can drop them while the admin panel keeps using them
// (its commands go straight to the line, past this check). The choice is kept
// in the DB meta table and applied again at start.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"samnet/internal/store"
)

const metaBlockDebugCmds = "admin.gate_block_debug_cmds"

// DebugCmdBlocker is the gate switch (gate.Manager).
type DebugCmdBlocker interface {
	SetBlockDebugCmds(on bool)
	BlockDebugCmds() bool
}

func (a *Admin) debugBlocker() (DebugCmdBlocker, bool) {
	if a.gate == nil {
		return nil, false
	}
	b, ok := a.gate.(DebugCmdBlocker)
	return b, ok
}

// applySavedDebugBlock puts the saved switch on the gates (called by SetGate).
func (a *Admin) applySavedDebugBlock() {
	b, ok := a.debugBlocker()
	if !ok || a.store == nil {
		return
	}
	v, err := a.readMeta(metaBlockDebugCmds)
	if err != nil {
		log.Printf("admin: read %s: %v", metaBlockDebugCmds, err)
		return
	}
	on := v == "1"
	b.SetBlockDebugCmds(on)
	if on {
		log.Printf("admin: players' gs debug commands are blocked on the gates")
	}
}

func (a *Admin) readMeta(k string) (string, error) {
	var v string
	err := a.store.ReadTx(func(tx *store.Tx) error {
		return tx.DBTx().QueryRow(`SELECT v FROM meta WHERE k = ?`, k).Scan(&v)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (a *Admin) handleGateDebug(w http.ResponseWriter, r *http.Request) {
	b, ok := a.debugBlocker()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, "gate не запущений у цьому процесі")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{"block": b.BlockDebugCmds()})
		return
	}
	if !needPost(w, r) {
		return
	}
	var body struct {
		Block bool `json:"block"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	v := "0"
	if body.Block {
		v = "1"
	}
	if err := a.store.WriteTx(func(tx *store.Tx) error { return tx.SetMeta(metaBlockDebugCmds, v) }); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	b.SetBlockDebugCmds(body.Block)
	log.Printf("admin: players' gs debug commands blocked=%v", body.Block)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "block": body.Block})
}
