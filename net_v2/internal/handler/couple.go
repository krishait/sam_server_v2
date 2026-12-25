package handler

import (
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// Couples: what the DB takes from COUPLE_CONFIG (DBTemplRegister) and the
// guests of a wedding (original db DBWeddingInvitation::DoRequest).

const (
	mailSenderWedding     int64 = 8358 // the sender of the invitations
	mailSenderTypeWedding uint8 = 3

	inviteFriends = 1 // DBWeddingInvitationReq.Flag: 0 both, 1 friends, 2 guild
	inviteLeague  = 2
)

// coupleTimeout is DBManager::GetDivorceDuration / GetRemoveEngagementDuration.
func (h *Handler) coupleTimeout(divorce bool) int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	hours := h.coupleCfg.RemoveEngagementTimeout
	if divorce {
		hours = h.coupleCfg.DivorceTimeout
	}
	if hours <= 0 {
		return coupleCooldownSec
	}
	return int64(hours) * 3600
}

// weddingIntimacy is DBManager::GetAwardRepuWedding: the intimacy a couple
// starts its marriage with.
func (h *Handler) weddingIntimacy(index int32) int32 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if index < 0 || int(index) >= len(h.coupleCfg.AwardRepuWedding) {
		return 0
	}
	return h.coupleCfg.AwardRepuWedding[index]
}

// inviteGuests sends the invitation to the guild and the friends of the role,
// each guest once, not to the couple itself.
func (h *Handler) inviteGuests(tx *store.Tx, req *uproto.DBWeddingInvitationReq, cm *uproto.CoupleMember) ([]uproto.MailHeader, error) {
	key := uproto.KeyI64(req.Roleid)
	var rb uproto.RoleBase
	if raw, ok, _ := tx.Get("base", key); !ok || decodeMsg(raw, &rb) != nil {
		return nil, nil
	}
	var guests []int64
	seen := map[int64]bool{cm.Husband: true, cm.Wife: true}
	add := func(role int64) {
		if role > 0 && !seen[role] {
			seen[role] = true
			guests = append(guests, role)
		}
	}
	if req.Flag != inviteFriends && rb.LeagueId > 0 {
		var li uproto.LeagueInfo
		if raw, ok, _ := tx.Get("league", uproto.KeyI64(rb.LeagueId)); ok && decodeMsg(raw, &li) == nil {
			for i := range li.Members {
				add(li.Members[i].Roleid)
			}
		}
	}
	if req.Flag != inviteLeague {
		var fl uproto.FriendList
		if raw, ok, _ := tx.Get("friends", key); ok && decodeMsg(raw, &fl) == nil {
			for i := range fl.Friends {
				add(fl.Friends[i].Roleid)
			}
		}
	}
	now := h.Now()
	var out []uproto.MailHeader
	for _, role := range guests {
		k := uproto.KeyI64(role)
		if _, ok, _ := tx.Get("base", k); !ok {
			continue
		}
		var mb uproto.MailBox
		if raw, ok, err := tx.Get("mailbox", k); err != nil {
			return nil, err
		} else if ok && decodeMsg(raw, &mb) != nil {
			continue
		}
		m := uproto.Mail{
			Header: uproto.MailHeader{
				Id: nextFreeSysMailID(&mb), Sender: mailSenderWedding, SenderType: mailSenderTypeWedding,
				Receiver: int64(now), Title: req.Title, SendTime: now, Attribute: 1, SenderName: rb.Name,
			},
			Context: req.Content,
		}
		mb.SysMails, mb.Timestamp = append(mb.SysMails, m), int64(now)
		if err := tx.Put("mailbox", k, encodeMsg(&mb)); err != nil {
			return nil, err
		}
		m.Header.Receiver = role // for ctrl: whom to tell
		out = append(out, m.Header)
	}
	return out, nil
}
