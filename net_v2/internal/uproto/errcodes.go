package uproto

import (
	"encoding/binary"
	"unicode/utf16"

	"samnet/internal/gnet"
)

// Verified error and status constants from DWARF debug info of `db`.
const (
	ErrSuccess                  int32 = 0
	ErrGeneral                  int32 = -1
	ErrImpossible               int32 = -2
	ErrTimeout                  int32 = 1
	ErrCommunication            int32 = 2
	ErrDBGetRoleInfo            int32 = 20
	ErrCreateRole               int32 = 30
	ErrDeleteRole               int32 = 31
	ErrUndoDelRole              int32 = 32
	ErrRoleList                 int32 = 35
	ErrRoleForbid               int32 = 36
	ErrInvalidRole              int32 = 38
	ErrRoleDupliName            int32 = 40
	ErrDeleteRoleLeagueChairman int32 = 41
	ErrDBDecode                 int32 = 50
	ErrDBNotFound               int32 = 51
	ErrDBNullKey                int32 = 52
	ErrDBDuplicateRecord        int32 = 53
	ErrDBNoSpace                int32 = 54
	ErrDBVerifyFailed           int32 = 55
	ErrDBUnknown                int32 = 56
	ErrDBAgain                  int32 = 57
	ErrDBDisconnect             int32 = 58
	ErrDBOverwrite              int32 = 59
	ErrDataNotFind              int32 = 60

	ErrFSUsageExhaust   int32 = 200
	ErrFSNotInitialized int32 = 201
	ErrFSNoSpace        int32 = 202
	ErrFSNoFound        int32 = 203
	ErrFSErrParam       int32 = 204
	ErrFSDuplicate      int32 = 205
	ErrFSTargetOffline  int32 = 206

	ErrASMailboxFull              int32 = 310
	ErrASItemInv                  int32 = 311
	ErrASMarketUnopen             int32 = 312
	ErrASIdExhaust                int32 = 313
	ErrASAttendOvf                int32 = 314
	ErrASBidLowBid                int32 = 315
	ErrASBidNotFound              int32 = 316
	ErrASBidBinSuccess            int32 = 317
	ErrASBidUnredeemable          int32 = 318
	ErrASBidInvalidPrice          int32 = 319
	ErrAuctionItemNotFound        int32 = 320
	ErrAuctionItemInvalid         int32 = 321
	ErrAuctionItemExpireDate      int32 = 322
	ErrAuctionCannotAffordDeposit int32 = 323
	ErrAuctionItemCannotSplit     int32 = 324
	ErrAuctionNotFound            int32 = 325
	ErrAuctionBidderIsSeller      int32 = 326
	ErrAuctionBidPriceInvalid     int32 = 327
	ErrAuctionMarketNotOpen       int32 = 328
	ErrAuctionExitForbid          int32 = 329
	ErrAuctionCloseMustBySeller   int32 = 330
	ErrAuctionBidNoEnoughMoney    int32 = 331
	ErrAuctionReceivingRoomFull   int32 = 332
	ErrAuctionSellTicketFull      int32 = 333
	ErrAuctionMoneyNotEnough      int32 = 334
	ErrAuctionSameAccount         int32 = 335
	ErrAuctionSellerMailboxFull   int32 = 336
	ErrAuctionBuyerMailboxFull    int32 = 337

	// Marriage / Couple errors
	ErrEngagementRefuse           int32 = 450
	ErrMarryID                    int32 = 451
	ErrEngageRoleNotExist         int32 = 452
	ErrEngageRecoverTimeout       int32 = 453
	ErrRemoveEngagementNotTimeout int32 = 454
	ErrRemoveEngagementFailed     int32 = 455
	ErrMarryOpCD                  int32 = 456
	ErrTargetMarryOpCD            int32 = 457
	ErrMarryStatus                int32 = 458
	ErrNotRemoveEngSponsor        int32 = 459
	ErrMarryRefuse                int32 = 460
	ErrNotDivorceSponsor          int32 = 461
	ErrEngageRecoverMarry         int32 = 462
	ErrDivorceNotTimeout          int32 = 463
	ErrDivorceFailed              int32 = 464
	ErrSelfMarryOpCD              int32 = 465
	ErrNoSelectWedding            int32 = 467

	// RedPacket errors
	ErrRedPacketNoLeague        int32 = 0x450 // the sender has no guild
	ErrRedPacketLeagueLevel     int32 = 0x451
	ErrRedPacketLeagueOnline    int32 = 0x452
	ErrRedPacketSendJoinDays    int32 = 0x453
	ErrRedPacketRecvJoinDays    int32 = 0x454
	ErrRedPacketNoCash          int32 = 0x455
	ErrRedPacketType            int32 = 0x457
	ErrRedPacketOtherLeague     int32 = 0x45c
	ErrRedPacketNotFound        int32 = 0x45d // or its time is over
	ErrRedPacketEmpty           int32 = 0x45e
	ErrRedPacketAlreadyReceived int32 = 0x461

	// Camp / Faction errors
	ErrCampNoPermission  int32 = 0xe2  // 226
	ErrCampNotInLeague   int32 = 0x212 // 530
	ErrCampAlreadyJoined int32 = 0x213 // 531

	BaseStatusDefault  uint8 = 1
	BaseStatusDeleting uint8 = 2
	BaseStatusDeleted  uint8 = 4
	BaseStatusFrozen   uint8 = 32
)

// DefaultRoleTable maps (prof-1)*2 + gender -> template roleid in base/detail/bag/task.
var DefaultRoleTable = [12]int64{
	16, 32, // prof 1 (male=16, female=32)
	17, -1, // prof 2
	18, 34, // prof 3
	-1, 35, // prof 4
	20, 36, // prof 5
	-1, 37, // prof 6
}

func KeyI32(v int32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(v))
	return b[:]
}

func KeyI64(v int64) []byte {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(v))
	return b[:]
}

func KeyPairI32(hi, lo int32) []byte {
	var b [8]byte
	binary.BigEndian.PutUint32(b[0:4], uint32(hi))
	binary.BigEndian.PutUint32(b[4:8], uint32(lo))
	return b[:]
}

func KeyOctets(raw []byte) []byte {
	w := gnet.NewWriter(len(raw) + 5)
	w.Octets(raw)
	return w.Bytes()
}

func DecodeUTF16LE(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	u16 := make([]uint16, len(b)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(b[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}

func EncodeUTF16LE(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	b := make([]byte, len(u16)*2)
	for i, c := range u16 {
		binary.LittleEndian.PutUint16(b[i*2:i*2+2], c)
	}
	return b
}
