package uproto

import (
	"errors"

	"samnet/internal/gnet"
)

var errShortVec = errors.New("uproto: vector longer than remaining data")

// Protocols used by the ctrl game managers added on 2026-12-06 (flowers, guild
// sacrifice help, house info). Field layout from ctrl_spec.json (original ctrl DWARF).
const (
	TypeSendFlowers        uint32 = 153
	TypeSendFlowersRe      uint32 = 155
	TypeReceiveFlowers     uint32 = 156
	TypeSyncSendFlowerInfo uint32 = 157
	TypeHelpSacrifice      uint32 = 989
	TypeHelpSacrificeRe    uint32 = 990
	TypeGHelpSacrifice     uint32 = 991
	TypeGHelpSacrificeRe   uint32 = 992
	TypeSyncHouseInfo      uint32 = 1501
	TypeHomeInfoChange     uint32 = 1506
	TypeGHouseInfoGet      uint32 = 1529
	TypeGHouseInfoGetRe    uint32 = 1530
)

// SendFlowers (153, GS -> ctrl).
type SendFlowers struct {
	Roleid       int64
	Target       int64
	CostItems    int32
	CostCash     int32
	RecvMoney    int32
	SendFlowers  int32
	ItemId       int32
	ItemLocation int32
	Vdata        VitalRoleData
}

func (m *SendFlowers) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.Target)
	w.I32(m.CostItems)
	w.I32(m.CostCash)
	w.I32(m.RecvMoney)
	w.I32(m.SendFlowers)
	w.I32(m.ItemId)
	w.I32(m.ItemLocation)
	m.Vdata.Encode(w)
}

func (m *SendFlowers) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Target = r.I64()
	m.CostItems = r.I32()
	m.CostCash = r.I32()
	m.RecvMoney = r.I32()
	m.SendFlowers = r.I32()
	m.ItemId = r.I32()
	m.ItemLocation = r.I32()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

// SendFlowersRe (155, ctrl -> gate and GS).
type SendFlowersRe struct {
	Retcode     int32
	Roleid      int64
	SendFlowers int32
	Money       int32
	Name        []byte
	UclientSid  uint32
}

func (m *SendFlowersRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I32(m.SendFlowers)
	w.I32(m.Money)
	w.Octets(m.Name)
	w.U32(m.UclientSid)
}

func (m *SendFlowersRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.SendFlowers = r.I32()
	m.Money = r.I32()
	m.Name = r.Octets()
	m.UclientSid = r.U32()
	return r.Err()
}

// ReceiveFlowers (156, ctrl -> target's GS line).
type ReceiveFlowers struct {
	Roleid      int64
	SendRoleid  int64
	SendName    []byte
	RecvFlowers int32
	Flowers     int32
}

func (m *ReceiveFlowers) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.SendRoleid)
	w.Octets(m.SendName)
	w.I32(m.RecvFlowers)
	w.I32(m.Flowers)
}

func (m *ReceiveFlowers) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.SendRoleid = r.I64()
	m.SendName = r.Octets()
	m.RecvFlowers = r.I32()
	m.Flowers = r.I32()
	return r.Err()
}

// SyncSendFlowerInfo (157, ctrl -> sender's GS line).
type SyncSendFlowerInfo struct {
	Roleid   int64
	Flowers  int32
	CostCash int32
}

func (m *SyncSendFlowerInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Flowers)
	w.I32(m.CostCash)
}

func (m *SyncSendFlowerInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Flowers = r.I32()
	m.CostCash = r.I32()
	return r.Err()
}

// HelpSacrifice (989, client -> ctrl through gate).
type HelpSacrifice struct {
	Roleid    int64
	TargetRid int64
	Token     int32
	AltarId   uint8
	OnlyQuery uint8
}

func (m *HelpSacrifice) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.TargetRid)
	w.I32(m.Token)
	w.U8(m.AltarId)
	w.U8(m.OnlyQuery)
}

func (m *HelpSacrifice) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.TargetRid = r.I64()
	m.Token = r.I32()
	m.AltarId = r.U8()
	m.OnlyQuery = r.U8()
	return r.Err()
}

// HelpSacrificeRe (990, ctrl -> client).
type HelpSacrificeRe struct {
	Retcode      int32
	Roleid       int64
	TargetRid    int64
	UclientSid   uint32
	Token        int32
	AltarId      uint8
	SacrificeTid int32
}

func (m *HelpSacrificeRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I64(m.TargetRid)
	w.U32(m.UclientSid)
	w.I32(m.Token)
	w.U8(m.AltarId)
	w.I32(m.SacrificeTid)
}

func (m *HelpSacrificeRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.TargetRid = r.I64()
	m.UclientSid = r.U32()
	m.Token = r.I32()
	m.AltarId = r.U8()
	m.SacrificeTid = r.I32()
	return r.Err()
}

// GHelpSacrifice (991, ctrl -> helper's GS line).
type GHelpSacrifice struct {
	Roleid       int64
	TargetRid    int64
	SacrificeTid int32
	Token        int32
	AltarId      uint8
}

func (m *GHelpSacrifice) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.TargetRid)
	w.I32(m.SacrificeTid)
	w.I32(m.Token)
	w.U8(m.AltarId)
}

func (m *GHelpSacrifice) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.TargetRid = r.I64()
	m.SacrificeTid = r.I32()
	m.Token = r.I32()
	m.AltarId = r.U8()
	return r.Err()
}

// GHelpSacrificeRe (992, GS -> ctrl).
type GHelpSacrificeRe struct {
	Retcode      int32
	Roleid       int64
	TargetRid    int64
	SacrificeTid int32
	Token        int32
	AltarId      uint8
}

func (m *GHelpSacrificeRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I64(m.TargetRid)
	w.I32(m.SacrificeTid)
	w.I32(m.Token)
	w.U8(m.AltarId)
}

func (m *GHelpSacrificeRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.TargetRid = r.I64()
	m.SacrificeTid = r.I32()
	m.Token = r.I32()
	m.AltarId = r.U8()
	return r.Err()
}

// HomeInfoChange (1506, ctrl -> GS: a house changed owner/state).
type HomeInfoChange struct {
	WorldId int32
	HouseId int32
	OwnerId int64
}

func (m *HomeInfoChange) Encode(w *gnet.Writer) {
	w.I32(m.WorldId)
	w.I32(m.HouseId)
	w.I64(m.OwnerId)
}

func (m *HomeInfoChange) Decode(r *gnet.Reader) error {
	m.WorldId = r.I32()
	m.HouseId = r.I32()
	m.OwnerId = r.I64()
	return r.Err()
}

// GHouseInfoGet (1529, GS -> ctrl).
type GHouseInfoGet struct {
	Roleid   int64
	IsGetAll uint8
	WorldId  int32
	HouseId  int32
}

func (m *GHouseInfoGet) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.IsGetAll)
	w.I32(m.WorldId)
	w.I32(m.HouseId)
}

func (m *GHouseInfoGet) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.IsGetAll = r.U8()
	m.WorldId = r.I32()
	m.HouseId = r.I32()
	return r.Err()
}

// GHouseInfoGetRe (1530, ctrl -> GS). Parallel vectors, one entry per house.
type GHouseInfoGetRe struct {
	Retcode         int32
	Roleid          int64
	IsGetAll        uint8
	Size            int32
	WorldId         []int32
	HouseId         []int32
	HouseStatu      []int32
	Price           []int32
	OwnerName       [][]byte
	Tid             []uint32
	HouseType       []int32
	OwnerId         []int64
	AuctionOverTime []int32
}

func encI32Vec(w *gnet.Writer, v []int32) {
	w.CompactUint(uint32(len(v)))
	for _, x := range v {
		w.I32(x)
	}
}

func decI32Vec(r *gnet.Reader) []int32 {
	n := r.CompactUint()
	if r.Err() != nil || int(n) > r.Remaining()/4 {
		r.SetErr(errShortVec)
		return nil
	}
	out := make([]int32, n)
	for i := range out {
		out[i] = r.I32()
	}
	return out
}

func (m *GHouseInfoGetRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U8(m.IsGetAll)
	w.I32(m.Size)
	encI32Vec(w, m.WorldId)
	encI32Vec(w, m.HouseId)
	encI32Vec(w, m.HouseStatu)
	encI32Vec(w, m.Price)
	w.CompactUint(uint32(len(m.OwnerName)))
	for _, n := range m.OwnerName {
		w.Octets(n)
	}
	w.CompactUint(uint32(len(m.Tid)))
	for _, x := range m.Tid {
		w.U32(x)
	}
	encI32Vec(w, m.HouseType)
	w.CompactUint(uint32(len(m.OwnerId)))
	for _, x := range m.OwnerId {
		w.I64(x)
	}
	encI32Vec(w, m.AuctionOverTime)
}

func (m *GHouseInfoGetRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.IsGetAll = r.U8()
	m.Size = r.I32()
	m.WorldId = decI32Vec(r)
	m.HouseId = decI32Vec(r)
	m.HouseStatu = decI32Vec(r)
	m.Price = decI32Vec(r)
	n := r.CompactUint()
	if r.Err() != nil || int(n) > r.Remaining() {
		r.SetErr(errShortVec)
		return r.Err()
	}
	m.OwnerName = make([][]byte, n)
	for i := range m.OwnerName {
		m.OwnerName[i] = r.Octets()
	}
	n = r.CompactUint()
	if r.Err() != nil || int(n) > r.Remaining()/4 {
		r.SetErr(errShortVec)
		return r.Err()
	}
	m.Tid = make([]uint32, n)
	for i := range m.Tid {
		m.Tid[i] = r.U32()
	}
	m.HouseType = decI32Vec(r)
	n = r.CompactUint()
	if r.Err() != nil || int(n) > r.Remaining()/8 {
		r.SetErr(errShortVec)
		return r.Err()
	}
	m.OwnerId = make([]int64, n)
	for i := range m.OwnerId {
		m.OwnerId[i] = r.I64()
	}
	m.AuctionOverTime = decI32Vec(r)
	return r.Err()
}

// SyncHouseInfo (1501, ctrl -> home GS line): houses of one home world.
// WorldIdAndSize = big-endian int32 world id + int32 house count.
type SyncHouseInfo struct {
	WorldIdAndSize  []byte
	HouseInfoVector []HouseInfo
}

func (m *SyncHouseInfo) Encode(w *gnet.Writer) {
	w.Octets(m.WorldIdAndSize)
	w.CompactUint(uint32(len(m.HouseInfoVector)))
	for i := range m.HouseInfoVector {
		m.HouseInfoVector[i].Encode(w)
	}
}

func (m *SyncHouseInfo) Decode(r *gnet.Reader) error {
	m.WorldIdAndSize = r.Octets()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		return errShortVec
	}
	m.HouseInfoVector = make([]HouseInfo, n)
	for i := range m.HouseInfoVector {
		if err := m.HouseInfoVector[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}
