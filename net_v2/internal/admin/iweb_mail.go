package admin

import (
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"samnet/internal/handler"
	"samnet/internal/uproto"
)

// iweb_mail.go (2026-12-07): IWEB MailToPlayer as in the original ctrl
// (IWEBReqMailToPlayer::common_unmarshal / Process / SendMailWholeServer,
// GMMailCallback::ConstructMail):
//
//   - playerid is a comma list of up to 1200 roles; one mail per role, one
//     "accepted" answer, then one answer per role (mailbox full, no role ...).
//   - playerid -1: whole server; -2: whole server, the single item's id and
//     count are the level range (min, max); -3: roles online now or within
//     the last hour.
//   - mailtid: SYSTEM_MAIL_CONFIG template (items, money, bind cash, exp)
//     with the request's title and text; the other attachments are ignored.
//   - reputation_id + reputation (when exp is 0): AttachExp = id<<32 | value,
//     attribute 0x40; the DB hands it to GS as ReputationInfo.
//   - attachvipexp is read but, as in the original, only used by time mails.

const iwebMailMaxPlayers = 1200

// iwebMailExt is implemented by ctrl.Server (ctrl/iweb_mail_ext.go,
// wholeserver_mail.go).
type iwebMailExt interface {
	IWEBTemplateMail(tid int32, m *uproto.Mail) bool
	IWEBRecentRoles() []int64
	IWEBWholeServerMailRunning() bool
	AdminSendMailWholeServer(m uproto.Mail, lmin, lmax uint8) error
}

func iwebPlayerIDs(v string) []int64 {
	var out []int64
	seen := map[int64]bool{}
	for _, p := range strings.Split(v, ",") {
		if len(out) >= iwebMailMaxPlayers {
			break
		}
		id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
		if err != nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// buildMail is GMMailCallback::ConstructMail (receiver filled by delivery).
func (w *IWEB) buildMail(at map[string]string, rawItem bool) (uproto.Mail, string) {
	num := func(k string) int64 { v, _ := attrInt(at, k); return v }
	m := uproto.Mail{
		Header: uproto.MailHeader{
			SenderType: 2,
			Title:      uproto.EncodeUTF16LE(at["title"]),
			SenderName: uproto.EncodeUTF16LE(iwebMailSender),
		},
		Context: uproto.EncodeUTF16LE(at["context"]),
	}
	if tid := num("mailtid"); tid != 0 {
		ext, ok := w.live.(iwebMailExt)
		if !ok || !ext.IWEBTemplateMail(int32(tid), &m) {
			log.Printf("samnet[iweb] MailToPlayer: mail template %d not found, sending title and text only", tid)
		}
		return m, ""
	}
	itemID, itemNum := num("itemid"), num("itemnum")
	if itemID > 0 && itemNum > 0 {
		if itemNum > 1<<30 {
			return m, "invalid itemnum"
		}
		if rawItem { // -2: level range, not a real item
			m.AttachObjs = []uproto.RoleItem{{Id: int32(itemID), TotalCount: int32(itemNum)}}
		} else {
			it, found := w.items.MailItem(int32(itemID), int32(itemNum))
			if !found {
				return m, "invalid item"
			}
			m.AttachObjs = []uproto.RoleItem{it}
		}
	}
	if v := num("money"); v > 0 {
		m.AttachMoney = v
	}
	if v := num("bindcash"); v > 0 {
		m.AttachBindCash = v
	}
	if v := num("exp"); v > 0 {
		m.AttachExp = v
	}
	if v := num("cash"); v > 0 {
		m.AttachCash = v
	}
	if rep := num("reputation"); m.AttachExp == 0 && rep > 0 {
		m.AttachExp = num("reputation_id")<<32 | int64(uint32(rep))
		m.Header.Attribute |= 0x40
	}
	return m, ""
}

func (w *IWEB) mailToPlayer(at map[string]string, send func([]byte)) {
	const cmd = "MailToPlayer"
	ids := iwebPlayerIDs(at["playerid"])
	if len(ids) == 0 {
		send(replyFail(cmd, "invalid playerid"))
		return
	}
	if len(ids) == 1 && ids[0] >= -3 && ids[0] <= -1 {
		w.mailSpecial(ids[0], at, send)
		return
	}
	for _, id := range ids {
		if id <= 0 {
			send(replyFail(cmd, "invalid playerid"))
			return
		}
	}
	m, bad := w.buildMail(at, false)
	if bad != "" {
		send(replyFail(cmd, bad))
		return
	}
	// First answer: accepted (as the original after it sent DBSendMail).
	send(replyOK(cmd))
	for _, id := range ids {
		send(w.deliverOne(id, m))
	}
}

func (w *IWEB) deliverOne(roleID int64, m uproto.Mail) []byte {
	const cmd = "MailToPlayer"
	mailID, err := handler.DeliverMail(w.a.store, roleID, m, iwebMailboxLimit)
	switch {
	case err == nil:
		w.live.NotifyNewMail(roleID, mailID)
		return replyOK(cmd)
	case errors.Is(err, handler.ErrMailboxFull):
		return replyFail(cmd, "mbox full")
	case errors.Is(err, handler.ErrNoRole):
		return replyFail(cmd, "invalid char")
	default:
		log.Printf("samnet[iweb] MailToPlayer role=%d: %v", roleID, err)
		return replyFail(cmd, "timeout")
	}
}

// mailSpecial: playerid -1 / -2 (whole server) and -3 (recently online).
func (w *IWEB) mailSpecial(target int64, at map[string]string, send func([]byte)) {
	const cmd = "MailToPlayer"
	ext, ok := w.live.(iwebMailExt)
	if !ok {
		send(replyFail(cmd, "not supported"))
		return
	}
	m, bad := w.buildMail(at, target == -2)
	if bad != "" {
		send(replyFail(cmd, bad))
		return
	}
	if target == -3 {
		roles := ext.IWEBRecentRoles()
		send(replyOK(cmd))
		n := 0
		for _, id := range roles {
			if _, err := handler.DeliverMail(w.a.store, id, m, iwebMailboxLimit); err == nil {
				n++
			}
		}
		log.Printf("samnet[iweb] MailToPlayer -3: %d of %d recent roles", n, len(roles))
		send(replyOK(cmd))
		return
	}
	var lmin, lmax uint8
	if target == -2 && len(m.AttachObjs) == 1 {
		lmin, lmax = uint8(m.AttachObjs[0].Id), uint8(m.AttachObjs[0].TotalCount)
		m.AttachObjs = nil
	}
	if ext.IWEBWholeServerMailRunning() {
		send(replyFail(cmd, "whole server mail running"))
		return
	}
	if err := ext.AdminSendMailWholeServer(m, lmin, lmax); err != nil {
		send(replyFail(cmd, err.Error()))
		return
	}
	send(replyOK(cmd))
	go func() { // second answer when the DB finished (GMSendMailWholeServer_Re)
		deadline := time.Now().Add(2 * time.Hour)
		for ext.IWEBWholeServerMailRunning() && time.Now().Before(deadline) {
			time.Sleep(2 * time.Second)
		}
		send(replyOK(cmd))
	}()
}

// --- ForbidLine / AllowLine ---

type iwebLineExt interface {
	IWEBSetLineForbid(line int32, forbid bool)
	IWEBLineForbidden(line int32) bool
}

// lineSwitch is IWEBReqForbidLine / IWEBReqAllowLine: GMSetUrgencyGameData
// {99, 1 forbid / 2 allow, line} to every GS.
func (w *IWEB) lineSwitch(cmd string, at map[string]string) []byte {
	line, ok := attrInt(at, "line")
	if !ok {
		return replyFail(cmd, "invalid line")
	}
	ext, ok := w.live.(iwebLineExt)
	if !ok {
		return replyFail(cmd, "not supported")
	}
	ext.IWEBSetLineForbid(int32(line), cmd == "ForbidLine")
	return replyOK(cmd)
}

func (w *IWEB) lineForbidden(line int32) bool {
	if ext, ok := w.live.(iwebLineExt); ok {
		return ext.IWEBLineForbidden(line)
	}
	return false
}
