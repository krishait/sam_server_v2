package ctrl

import (
	"errors"
	"log"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// wholeserver_mail.go (2026-12-06, net_v2 section 2): mail to every role of
// the server. The original IWEBReqMailToPlayer::SendMailWholeServer refuses a
// second send while one runs (IWEBManager::IsSendMailWholeServer), sends the
// mail to DB, announces new mail to online players on GMSendMailWholeServer_Re
// (PostOffice::AddNewMail) and clears the flag when DB reports the end;
// IWEBReqStopMailWholeServer sends DBStopMailWholeServer.
//
// net_v2 DB delivers whole-server mail page by page (DBSendMailWholeServer,
// 200 roles a page, NextRoleid), so ctrl drives the pages here, can stop
// between pages and shows progress in the panel.

const wholeServerMailPageTimeout = 2 * time.Minute

type wholeServerMail struct {
	mu       sync.Mutex
	running  bool
	stopReq  bool
	title    string
	started  time.Time
	finished time.Time
	sent     int
	notified int
	pages    int
	lastErr  string
	stopped  bool
}

// ErrWholeServerMailBusy: a whole-server mail is still being sent.
var ErrWholeServerMailBusy = errors.New("розсилка всьому серверу вже йде")

// AdminSendMailWholeServer starts sending mail m to every role (level range
// lmin..lmax when not 0). It returns at once; progress is in AdminWholeServerMailView.
func (s *Server) AdminSendMailWholeServer(m uproto.Mail, lmin, lmax uint8) error {
	if s.db == nil || !s.db.Connected() {
		return ErrDBDown
	}
	if s.cfg.CentralCS {
		return errors.New("на центральному сервері розсилка вимкнена (як в оригіналі)")
	}
	w := s.ext.wsMail
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return ErrWholeServerMailBusy
	}
	w.running, w.stopReq, w.stopped = true, false, false
	w.title, w.started, w.finished = uproto.DecodeUTF16LE(m.Header.Title), time.Now(), time.Time{}
	w.sent, w.notified, w.pages, w.lastErr = 0, 0, 0, ""
	w.mu.Unlock()

	if m.Header.SenderType == 0 {
		m.Header.SenderType = 2
	}
	if m.Header.SendTime == 0 {
		m.Header.SendTime = int32(time.Now().Unix())
	}
	go s.runWholeServerMail(m, lmin, lmax)
	return nil
}

func (s *Server) runWholeServerMail(m uproto.Mail, lmin, lmax uint8) {
	w := s.ext.wsMail
	var next int64
	var errText string
	stopped := false
	for {
		w.mu.Lock()
		stop := w.stopReq
		w.mu.Unlock()
		if stop {
			stopped = true
			break
		}
		raw, err := s.db.CallRPCSync(uproto.TypeDBSendMailWholeServer, &uproto.DBSendMailWholeServerReq{
			Roleid: next, MailInfo: m, LevelMin: lmin, LevelMax: lmax,
		}, wholeServerMailPageTimeout)
		if err != nil {
			errText = err.Error()
			break
		}
		var res uproto.DBSendMailWholeServerRes
		if err := decodeProto(raw, &res); err != nil {
			errText = err.Error()
			break
		}
		if res.Retcode != uproto.ErrSuccess {
			errText = "DB відповіла помилкою"
			break
		}
		n := s.announceWholeServerMail(res.MailIds)
		w.mu.Lock()
		w.pages++
		w.sent += len(res.MailIds)
		w.notified += n
		w.mu.Unlock()
		if res.NextRoleid == 0 || res.NextRoleid <= next {
			break
		}
		next = res.NextRoleid
	}
	if stopped && s.db != nil && s.db.Connected() {
		_, _ = s.db.CallRPCSync(uproto.TypeDBStopMailWholeServer, &uproto.DBStopMailWholeServerReq{}, 10*time.Second)
	}
	w.mu.Lock()
	w.running = false
	w.finished = time.Now()
	w.lastErr = errText
	w.stopped = stopped
	sent := w.sent
	w.mu.Unlock()
	log.Printf("ctrl whole-server mail %q: sent %d, stopped=%v err=%q", w.title, sent, stopped, errText)
}

// announceWholeServerMail tells online receivers about their new mail
// (GMSendMailWholeServer_Re::Handle -> PostOffice::AddNewMail).
func (s *Server) announceWholeServerMail(ids []uproto.MailID) int {
	n := 0
	for _, id := range ids {
		if _, ok := s.roles.GetOnline(id.Roleid); ok {
			s.NotifyNewMail(id.Roleid, id.MailId)
			n++
		}
	}
	return n
}

// handleGMSendMailWholeServerRe handles the DB answer of the original protocol
// path (GMSendMailWholeServer), should a DB send it.
func (s *Server) handleGMSendMailWholeServerRe(payload []byte) {
	var msg uproto.GMSendMailWholeServerRe
	if err := decodeProto(payload, &msg); err != nil {
		return
	}
	s.announceWholeServerMail(msg.MailIds)
}

// AdminStopMailWholeServer asks the running whole-server mail to stop after
// the current page.
func (s *Server) AdminStopMailWholeServer() bool {
	w := s.ext.wsMail
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running {
		return false
	}
	w.stopReq = true
	return true
}

// AdminWholeServerMailView reports the current or last whole-server mail.
func (s *Server) AdminWholeServerMailView() map[string]any {
	w := s.ext.wsMail
	w.mu.Lock()
	defer w.mu.Unlock()
	ts := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.Format("2006-01-02 15:04:05")
	}
	return map[string]any{
		"running":  w.running,
		"stopping": w.running && w.stopReq,
		"stopped":  w.stopped,
		"title":    w.title,
		"started":  ts(w.started),
		"finished": ts(w.finished),
		"sent":     w.sent,
		"notified": w.notified,
		"pages":    w.pages,
		"error":    w.lastErr,
	}
}
