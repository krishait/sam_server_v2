package uproto

import "samnet/internal/gnet"

// Query protocol IDs extracted from DWARF debug info of `query`.
const (
	TypeAuctionListWithFilters      uint32 = 1013
	TypeAuctionListWithFiltersRe    uint32 = 1014
	TypeQueryAuctionOpen            uint32 = 1015
	TypeQueryAuctionClose           uint32 = 1016
	TypeQueryAuctionList            uint32 = 1017
	TypeQueryAuctionListRe          uint32 = 1020
	TypeAuctionListRe               uint32 = 1022
	TypeAuctionRoleListRe           uint32 = 1029
	TypeQueryAuctionClearRoleLimit  uint32 = 1040
	TypeQueryAuctionRoleLimitList   uint32 = 1041
	TypeQueryAuctionListWithFilters uint32 = 1043
)

func init() {
	queryProtos := []ProtoInfo{
		{ID: TypeAuctionListWithFilters, Name: "AuctionListWithFilters", Kind: "protocol"},
		{ID: TypeAuctionListWithFiltersRe, Name: "AuctionListWithFilters_Re", Kind: "protocol"},
		{ID: TypeQueryAuctionOpen, Name: "QueryAuctionOpen", Kind: "protocol"},
		{ID: TypeQueryAuctionClose, Name: "QueryAuctionClose", Kind: "protocol"},
		{ID: TypeQueryAuctionList, Name: "QueryAuctionList", Kind: "protocol"},
		{ID: TypeQueryAuctionListRe, Name: "QueryAuctionList_Re", Kind: "protocol"},
		{ID: TypeAuctionListRe, Name: "AuctionList_Re", Kind: "protocol"},
		{ID: TypeAuctionRoleListRe, Name: "AuctionRoleList_Re", Kind: "protocol"},
		{ID: TypeQueryAuctionClearRoleLimit, Name: "QueryAuctionClearRoleLimit", Kind: "protocol"},
		{ID: TypeQueryAuctionRoleLimitList, Name: "QueryAuctionRoleLimitList", Kind: "protocol"},
		{ID: TypeQueryAuctionListWithFilters, Name: "QueryAuctionListWithFilters", Kind: "protocol"},
	}
	for _, p := range queryProtos {
		Registry[p.ID] = p
	}
}

type AuctionFilterInfo struct {
	ItemLevelL   uint8
	ItemLevelU   uint8
	ItemQualityL uint8
	ItemQualityU uint8
	ItemClass0   uint8
	ItemClass1   uint8
	ItemClass2   uint8
}

func (m *AuctionFilterInfo) Encode(w *gnet.Writer) {
	w.U8(m.ItemLevelL)
	w.U8(m.ItemLevelU)
	w.U8(m.ItemQualityL)
	w.U8(m.ItemQualityU)
	w.U8(m.ItemClass0)
	w.U8(m.ItemClass1)
	w.U8(m.ItemClass2)
}

func (m *AuctionFilterInfo) Decode(r *gnet.Reader) error {
	m.ItemLevelL = r.U8()
	m.ItemLevelU = r.U8()
	m.ItemQualityL = r.U8()
	m.ItemQualityU = r.U8()
	m.ItemClass0 = r.U8()
	m.ItemClass1 = r.U8()
	m.ItemClass2 = r.U8()
	return r.Err()
}

type AuctionSortType struct {
	PriceSort   uint8
	QualitySort uint8
	LevelSort   uint8
}

func (m *AuctionSortType) Encode(w *gnet.Writer) {
	w.U8(m.PriceSort)
	w.U8(m.QualitySort)
	w.U8(m.LevelSort)
}

func (m *AuctionSortType) Decode(r *gnet.Reader) error {
	m.PriceSort = r.U8()
	m.QualitySort = r.U8()
	m.LevelSort = r.U8()
	return r.Err()
}

type AuctionListWithFilters struct {
	Roleid           int64
	UclientSid       uint32
	Begin            uint32
	FilterMask       uint32
	FilterNamesubstr []byte
	FilterInfo       AuctionFilterInfo
	SortType         AuctionSortType
	SortPriority     uint8
}

func (m *AuctionListWithFilters) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.Begin)
	w.U32(m.FilterMask)
	w.Octets(m.FilterNamesubstr)
	m.FilterInfo.Encode(w)
	m.SortType.Encode(w)
	w.U8(m.SortPriority)
}

func (m *AuctionListWithFilters) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Begin = r.U32()
	m.FilterMask = r.U32()
	m.FilterNamesubstr = r.Octets()
	if err := m.FilterInfo.Decode(r); err != nil {
		return err
	}
	if err := m.SortType.Decode(r); err != nil {
		return err
	}
	m.SortPriority = r.U8()
	return r.Err()
}

type AuctionListWithFiltersRe struct {
	Retcode        uint32
	Roleid         int64
	UclientSid     uint32
	Begin          uint32
	Total          uint32
	AuctionDetails []AuctionDetail
}

func (m *AuctionListWithFiltersRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.Begin)
	w.U32(m.Total)
	w.CompactUint(uint32(len(m.AuctionDetails)))
	for i := range m.AuctionDetails {
		m.AuctionDetails[i].Encode(w)
	}
}

func (m *AuctionListWithFiltersRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Begin = r.U32()
	m.Total = r.U32()
	n := int(r.CompactUint())
	if r.Err() != nil {
		return r.Err()
	}
	m.AuctionDetails = make([]AuctionDetail, n)
	for i := 0; i < n; i++ {
		if err := m.AuctionDetails[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type QueryAuctionOpen struct {
	AuctionDetail AuctionDetail
}

func (m *QueryAuctionOpen) Encode(w *gnet.Writer) { m.AuctionDetail.Encode(w) }
func (m *QueryAuctionOpen) Decode(r *gnet.Reader) error {
	return m.AuctionDetail.Decode(r)
}

type QueryAuctionClose struct {
	AuctionDetail AuctionDetail
}

func (m *QueryAuctionClose) Encode(w *gnet.Writer) { m.AuctionDetail.Encode(w) }
func (m *QueryAuctionClose) Decode(r *gnet.Reader) error {
	return m.AuctionDetail.Decode(r)
}

type QueryAuctionList struct {
	AuctionId uint32
}

func (m *QueryAuctionList) Encode(w *gnet.Writer) { w.U32(m.AuctionId) }
func (m *QueryAuctionList) Decode(r *gnet.Reader) error {
	m.AuctionId = r.U32()
	return r.Err()
}

type QueryAuctionListRe struct {
	AuctionList   []AuctionDetail
	NextAuctionId uint32
}

func (m *QueryAuctionListRe) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.AuctionList)))
	for i := range m.AuctionList {
		m.AuctionList[i].Encode(w)
	}
	w.U32(m.NextAuctionId)
}

func (m *QueryAuctionListRe) Decode(r *gnet.Reader) error {
	n := int(r.CompactUint())
	if r.Err() != nil {
		return r.Err()
	}
	m.AuctionList = make([]AuctionDetail, n)
	for i := 0; i < n; i++ {
		if err := m.AuctionList[i].Decode(r); err != nil {
			return err
		}
	}
	m.NextAuctionId = r.U32()
	return r.Err()
}

type AuctionListRe struct {
	Roleid     int64
	UclientSid uint32
	Begin      int32
	Total      int32
	Ids        []uint32
}

func (m *AuctionListRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I32(m.Begin)
	w.I32(m.Total)
	w.CompactUint(uint32(len(m.Ids)))
	for _, id := range m.Ids {
		w.U32(id)
	}
}

func (m *AuctionListRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Begin = r.I32()
	m.Total = r.I32()
	n := int(r.CompactUint())
	if r.Err() != nil {
		return r.Err()
	}
	m.Ids = make([]uint32, n)
	for i := 0; i < n; i++ {
		m.Ids[i] = r.U32()
	}
	return r.Err()
}

type AuctionRoleListRe struct {
	Roleid     int64
	UclientSid uint32
	Begin      int32
	Total      int32
	Ids        []int64
}

func (m *AuctionRoleListRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I32(m.Begin)
	w.I32(m.Total)
	w.CompactUint(uint32(len(m.Ids)))
	for _, id := range m.Ids {
		w.I64(id)
	}
}

func (m *AuctionRoleListRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Begin = r.I32()
	m.Total = r.I32()
	n := int(r.CompactUint())
	if r.Err() != nil {
		return r.Err()
	}
	m.Ids = make([]int64, n)
	for i := 0; i < n; i++ {
		m.Ids[i] = r.I64()
	}
	return r.Err()
}

type QueryAuctionClearRoleLimit struct {
	Reserved int64
}

func (m *QueryAuctionClearRoleLimit) Encode(w *gnet.Writer) { w.I64(m.Reserved) }
func (m *QueryAuctionClearRoleLimit) Decode(r *gnet.Reader) error {
	m.Reserved = r.I64()
	return r.Err()
}

type QueryAuctionRoleLimitList struct {
	RoleList []int64
	OpType   uint8
}

func (m *QueryAuctionRoleLimitList) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.RoleList)))
	for _, id := range m.RoleList {
		w.I64(id)
	}
	w.U8(m.OpType)
}

func (m *QueryAuctionRoleLimitList) Decode(r *gnet.Reader) error {
	n := int(r.CompactUint())
	if r.Err() != nil {
		return r.Err()
	}
	m.RoleList = make([]int64, n)
	for i := 0; i < n; i++ {
		m.RoleList[i] = r.I64()
	}
	m.OpType = r.U8()
	return r.Err()
}

type QueryAuctionListWithFilters struct {
	Roleid           int64
	UclientSid       uint32
	Begin            uint32
	FilterMask       uint32
	FilterNamesubstr []byte
	FilterInfo       AuctionFilterInfo
	SortType         AuctionSortType
	SortPriority     uint8
	FilterRoles      []int64
}

func (m *QueryAuctionListWithFilters) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.Begin)
	w.U32(m.FilterMask)
	w.Octets(m.FilterNamesubstr)
	m.FilterInfo.Encode(w)
	m.SortType.Encode(w)
	w.U8(m.SortPriority)
	w.CompactUint(uint32(len(m.FilterRoles)))
	for _, id := range m.FilterRoles {
		w.I64(id)
	}
}

func (m *QueryAuctionListWithFilters) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Begin = r.U32()
	m.FilterMask = r.U32()
	m.FilterNamesubstr = r.Octets()
	if err := m.FilterInfo.Decode(r); err != nil {
		return err
	}
	if err := m.SortType.Decode(r); err != nil {
		return err
	}
	m.SortPriority = r.U8()
	n := int(r.CompactUint())
	if r.Err() != nil {
		return r.Err()
	}
	m.FilterRoles = make([]int64, n)
	for i := 0; i < n; i++ {
		m.FilterRoles[i] = r.I64()
	}
	return r.Err()
}
