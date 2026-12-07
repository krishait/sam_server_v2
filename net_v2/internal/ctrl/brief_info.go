package ctrl

import (
	"bytes"

	"samnet/internal/gnet"
)

// GetPlayerBriefInfo (133, client -> ctrl) / GetPlayerBriefInfo_Re (134).
// Field layout from ctrl_spec.json (original ctrl DWARF). The client asks for
// name/gender/prof/branch/level of a list of roles (friends, home visitors...).
const (
	typeGetPlayerBriefInfo   uint32 = 133
	typeGetPlayerBriefInfoRe uint32 = 134
	briefInfoMaxRoles               = 200
)

type getPlayerBriefInfo struct {
	Roleid     int64
	UclientSid uint32
	PlayerList []int64
	Reason     int32
}

func (m *getPlayerBriefInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.PlayerList)))
	for _, id := range m.PlayerList {
		w.I64(id)
	}
	w.I32(m.Reason)
}

func (m *getPlayerBriefInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n)*8 > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.PlayerList = make([]int64, n)
	for i := range m.PlayerList {
		m.PlayerList[i] = r.I64()
	}
	m.Reason = r.I32()
	return r.Err()
}

type playerBriefInfo struct {
	Roleid int64
	Name   []byte
	Gender uint8
	Prof   uint8
	Branch uint8
	Level  uint8
}

type getPlayerBriefInfoRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	PlayerList []playerBriefInfo
	Reason     int32
}

func (m *getPlayerBriefInfoRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.PlayerList)))
	for i := range m.PlayerList {
		p := &m.PlayerList[i]
		w.I64(p.Roleid)
		w.Octets(p.Name)
		w.U8(p.Gender)
		w.U8(p.Prof)
		w.U8(p.Branch)
		w.U8(p.Level)
	}
	w.I32(m.Reason)
}

func (m *getPlayerBriefInfoRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.PlayerList = make([]playerBriefInfo, n)
	for i := range m.PlayerList {
		p := &m.PlayerList[i]
		p.Roleid = r.I64()
		p.Name = r.Octets()
		p.Gender, p.Prof, p.Branch, p.Level = r.U8(), r.U8(), r.U8(), r.U8()
	}
	m.Reason = r.I32()
	return r.Err()
}

// handleGetPlayerBriefInfo is GetPlayerBriefInfo::Handle: every listed role
// found in the role cache (or loaded from the DB, as the original GetRoleBase
// fallback does) is answered in one GetPlayerBriefInfo_Re; unknown roles are
// skipped.
func (s *Server) handleGetPlayerBriefInfo(p *PeerConn, body []byte) {
	var msg getPlayerBriefInfo
	if decodeProto(body, &msg) != nil {
		return
	}
	re := &getPlayerBriefInfoRe{Roleid: msg.Roleid, UclientSid: msg.UclientSid, Reason: msg.Reason}
	for i, id := range msg.PlayerList {
		if i >= briefInfoMaxRoles {
			break
		}
		if id <= 0 {
			continue
		}
		c := s.ensureCachedRole(id)
		if c == nil {
			continue
		}
		re.PlayerList = append(re.PlayerList, playerBriefInfo{Roleid: id, Name: bytes.Clone(c.Info.Name),
			Gender: c.Info.Gender, Prof: c.Info.Prof, Branch: c.Info.Branch, Level: c.Info.Level})
	}
	_ = p.SendProto(typeGetPlayerBriefInfoRe, re)
}
