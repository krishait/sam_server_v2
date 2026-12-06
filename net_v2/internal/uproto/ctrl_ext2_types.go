package uproto

import "samnet/internal/gnet"

// Protocols used by net_v2 section 2 (2026-12-06). Layout from the original
// ctrl DWARF (gdb ptype UENET::AcceptChargeAward / AcceptChargeAward_Re).
const (
	TypeAcceptChargeAward   uint32 = 227 // GS -> ctrl
	TypeAcceptChargeAwardRe uint32 = 228 // ctrl -> GS
)

// AcceptChargeAward (227): GS asks ctrl to store a top-up award as taken.
type AcceptChargeAward struct {
	Roleid        int64
	ActivityTid   int32
	Mask          int32
	AwardMoney    int64
	AwardBindCash int32
	AwardObjects  []AwardObject
	Vdata         VitalRoleData
}

func (m *AcceptChargeAward) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.ActivityTid)
	w.I32(m.Mask)
	w.I64(m.AwardMoney)
	w.I32(m.AwardBindCash)
	w.CompactUint(uint32(len(m.AwardObjects)))
	for i := range m.AwardObjects {
		m.AwardObjects[i].Encode(w)
	}
	m.Vdata.Encode(w)
}

func (m *AcceptChargeAward) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.ActivityTid = r.I32()
	m.Mask = r.I32()
	m.AwardMoney = r.I64()
	m.AwardBindCash = r.I32()
	n := int(r.CompactUint())
	if n > r.Remaining() {
		return errShortVec
	}
	m.AwardObjects = make([]AwardObject, n)
	for i := range m.AwardObjects {
		if err := m.AwardObjects[i].Decode(r); err != nil {
			return err
		}
	}
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

// AcceptChargeAwardRe (228): ctrl answers GS after DBAcceptChargeAward.
type AcceptChargeAwardRe struct {
	Retcode       int32
	Roleid        int64
	ActivityTid   int32
	Mask          int32
	AwardMoney    int64
	AwardBindCash int32
	AwardObjects  []AwardObject
}

func (m *AcceptChargeAwardRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I32(m.ActivityTid)
	w.I32(m.Mask)
	w.I64(m.AwardMoney)
	w.I32(m.AwardBindCash)
	w.CompactUint(uint32(len(m.AwardObjects)))
	for i := range m.AwardObjects {
		m.AwardObjects[i].Encode(w)
	}
}

func (m *AcceptChargeAwardRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.ActivityTid = r.I32()
	m.Mask = r.I32()
	m.AwardMoney = r.I64()
	m.AwardBindCash = r.I32()
	n := int(r.CompactUint())
	if n > r.Remaining() {
		return errShortVec
	}
	m.AwardObjects = make([]AwardObject, n)
	for i := range m.AwardObjects {
		if err := m.AwardObjects[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}
