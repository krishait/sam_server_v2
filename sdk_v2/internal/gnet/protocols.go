package gnet

// Protocol type ids, as registered by the original billing binary (stubs.cxx) and ctrl/db.
const (
	TypeUseGiftCard           = 500
	TypeUseGiftCardRe         = 501
	TypeSyncFunctionSwitch    = 502
	TypeBilling2GameDB        = 503 // rpc billing -> ctrl (unused)
	TypeAnnounceBillClusterid = 504
	TypeAddCash               = 505
	TypeAddCashRe             = 506
	TypeBillingAdmin          = 507 // rpc from the Chinese web tool (not supported)
	TypeLineShopOrderID       = 510 // rpc (LINE, not supported)
	TypeBilling2Ctrl          = 511 // rpc billing -> ctrl (unused)
	TypeBillingCharge         = 1714
)

// Field order on the wire = declaration order of the original classes (checked against their serialize()).

type AnnounceBillClusterid struct {
	ClusterID     int32
	AllowChannels []int32
	DenyChannels  []int32
}

func DecodeAnnounce(b []byte) (AnnounceBillClusterid, error) {
	r := NewReader(b)
	v := AnnounceBillClusterid{ClusterID: r.I32(), AllowChannels: r.IntVector(), DenyChannels: r.IntVector()}
	return v, r.Err()
}

func (v AnnounceBillClusterid) Encode() []byte {
	var w Writer
	w.I32(v.ClusterID)
	w.IntVector(v.AllowChannels)
	w.IntVector(v.DenyChannels)
	return w.Bytes()
}

type AddCash struct {
	AccountID     []byte
	ClusterID     int32
	SN            int32
	GoodsType     int32
	ActivityTID   int32
	ActivityIdx   int32
	Cash          int32
	Cents         int32
	Force         int32
	ChannelID     int32
	OrderID       []byte
	RoleID        int64
	PaidTimestamp int64
	Level         int16
}

func (v AddCash) Encode() []byte {
	var w Writer
	w.Octets(v.AccountID)
	w.I32(v.ClusterID)
	w.I32(v.SN)
	w.I32(v.GoodsType)
	w.I32(v.ActivityTID)
	w.I32(v.ActivityIdx)
	w.I32(v.Cash)
	w.I32(v.Cents)
	w.I32(v.Force)
	w.I32(v.ChannelID)
	w.Octets(v.OrderID)
	w.I64(v.RoleID)
	w.I64(v.PaidTimestamp)
	w.I16(v.Level)
	return w.Bytes()
}

func DecodeAddCash(b []byte) (AddCash, error) {
	r := NewReader(b)
	v := AddCash{AccountID: r.Octets(), ClusterID: r.I32(), SN: r.I32(), GoodsType: r.I32(), ActivityTID: r.I32(),
		ActivityIdx: r.I32(), Cash: r.I32(), Cents: r.I32(), Force: r.I32(), ChannelID: r.I32(), OrderID: r.Octets(),
		RoleID: r.I64(), PaidTimestamp: r.I64(), Level: r.I16()}
	return v, r.Err()
}

type AddCashRe struct {
	RetCode        int32
	AccountID      []byte
	ClusterID      int32
	SN             int32
	WantSN         int32
	ChannelID      int32
	LastAckOrderID []byte
	Cents          int32
	BIInfo         []byte
}

func DecodeAddCashRe(b []byte) (AddCashRe, error) {
	r := NewReader(b)
	v := AddCashRe{RetCode: r.I32(), AccountID: r.Octets(), ClusterID: r.I32(), SN: r.I32(), WantSN: r.I32(),
		ChannelID: r.I32(), LastAckOrderID: r.Octets(), Cents: r.I32(), BIInfo: r.Octets()}
	return v, r.Err()
}

func (v AddCashRe) Encode() []byte {
	var w Writer
	w.I32(v.RetCode)
	w.Octets(v.AccountID)
	w.I32(v.ClusterID)
	w.I32(v.SN)
	w.I32(v.WantSN)
	w.I32(v.ChannelID)
	w.Octets(v.LastAckOrderID)
	w.I32(v.Cents)
	w.Octets(v.BIInfo)
	return w.Bytes()
}

type SyncFunctionSwitch struct{ Data []byte }

func (v SyncFunctionSwitch) Encode() []byte {
	var w Writer
	w.Octets(v.Data)
	return w.Bytes()
}

type UseGiftCard struct {
	RoleID    int64
	AccountID []byte
	ClusterID int32
	ChannelID int32
	CardNum   []byte
	LoginIP   int32
	LineSID   uint32
}

func DecodeUseGiftCard(b []byte) (UseGiftCard, error) {
	r := NewReader(b)
	v := UseGiftCard{RoleID: r.I64(), AccountID: r.Octets(), ClusterID: r.I32(), ChannelID: r.I32(), CardNum: r.Octets(),
		LoginIP: r.I32(), LineSID: r.U32()}
	return v, r.Err()
}

func (v UseGiftCard) Encode() []byte {
	var w Writer
	w.I64(v.RoleID)
	w.Octets(v.AccountID)
	w.I32(v.ClusterID)
	w.I32(v.ChannelID)
	w.Octets(v.CardNum)
	w.I32(v.LoginIP)
	w.U32(v.LineSID)
	return w.Bytes()
}

type UseGiftCardRe struct {
	RetCode   int32
	RoleID    int64
	AccountID []byte
	ClusterID int32
	ChannelID int32
	CardNum   []byte
	CardType  int32
	CardPType int32
	Attribute int32
	LineSID   uint32
}

func (v UseGiftCardRe) Encode() []byte {
	var w Writer
	w.I32(v.RetCode)
	w.I64(v.RoleID)
	w.Octets(v.AccountID)
	w.I32(v.ClusterID)
	w.I32(v.ChannelID)
	w.Octets(v.CardNum)
	w.I32(v.CardType)
	w.I32(v.CardPType)
	w.I32(v.Attribute)
	w.U32(v.LineSID)
	return w.Bytes()
}

// BillingCharge (rpc 1714): ctrl asks billing to grant a pack by goods id.
type BillingChargeReq struct {
	AccountID    []byte
	RoleID       int64
	ClusterID    int32
	GoodsID      []byte
	ChannelID    int32
	GameID       int32
	OrderID      []byte
	PlatformType int32
}

// RPC payload: uint32 xid (bit 31 set = request), then the argument or the result.
const RPCRequestBit = 0x80000000

func DecodeBillingChargeReq(b []byte) (xid uint32, v BillingChargeReq, err error) {
	r := NewReader(b)
	xid = r.U32()
	v = BillingChargeReq{AccountID: r.Octets(), RoleID: r.I64(), ClusterID: r.I32(), GoodsID: r.Octets(), ChannelID: r.I32(),
		GameID: r.I32(), OrderID: r.Octets(), PlatformType: r.I32()}
	return xid, v, r.Err()
}

func (v BillingChargeReq) Encode(xid uint32) []byte {
	var w Writer
	w.U32(xid | RPCRequestBit)
	w.Octets(v.AccountID)
	w.I64(v.RoleID)
	w.I32(v.ClusterID)
	w.Octets(v.GoodsID)
	w.I32(v.ChannelID)
	w.I32(v.GameID)
	w.Octets(v.OrderID)
	w.I32(v.PlatformType)
	return w.Bytes()
}

// EncodeRPCRetcode builds a response whose result is a single int retcode (BillingChargeRes and similar).
func EncodeRPCRetcode(xid uint32, retcode int32) []byte {
	var w Writer
	w.U32(xid &^ RPCRequestBit)
	w.I32(retcode)
	return w.Bytes()
}
