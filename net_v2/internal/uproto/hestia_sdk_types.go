// Hestia / SDK protocols of the original ctrl that ids_gen.go has no types
// for (hestia_sdk.go). Field order from the original ctrl DWARF (ctrl_spec.json).
package uproto

import "samnet/internal/gnet"

const (
	TypeUseGiftCard        uint32 = 500  // GS -> ctrl -> billing
	TypeUseGiftCardRe      uint32 = 501  // billing -> ctrl -> GS
	TypeSyncFunctionSwitch uint32 = 502  // billing -> ctrl
	TypeSyncAccountInfo    uint32 = 1702 // ctrl -> hestia
	TypeAccountInviteAward uint32 = 1708 // hestia -> ctrl
	TypeKakaoAwardNotify   uint32 = 1712 // hestia -> ctrl
	TypeHestiaAwardNotify  uint32 = 1713 // hestia -> ctrl
	TypePlayerSendIntegral uint32 = 3063 // GS -> ctrl -> hestia
)

func init() {
	for _, p := range []ProtoInfo{
		{ID: TypeUseGiftCard, Name: "UseGiftCard", Kind: "protocol"},
		{ID: TypeUseGiftCardRe, Name: "UseGiftCard_Re", Kind: "protocol"},
		{ID: TypeSyncFunctionSwitch, Name: "SyncFunctionSwitch", Kind: "protocol"},
		{ID: TypeSyncAccountInfo, Name: "SyncAccountInfo", Kind: "protocol"},
		{ID: TypeAccountInviteAward, Name: "AccountInviteAward", Kind: "protocol"},
		{ID: TypeKakaoAwardNotify, Name: "KakaoAwardNotify", Kind: "protocol"},
		{ID: TypeHestiaAwardNotify, Name: "HestiaAwardNotify", Kind: "protocol"},
		{ID: TypePlayerSendIntegral, Name: "PlayerSendIntegral", Kind: "protocol"},
	} {
		if _, exists := Registry[p.ID]; !exists {
			Registry[p.ID] = p
		}
	}
}

// UseGiftCard (500)
type UseGiftCard struct {
	Roleid    int64
	Accountid []byte
	ClusterId int32
	ChannelId int32
	CardNum   []byte
	LoginIp   int32
	LineSid   uint32
}

func (m *UseGiftCard) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.Accountid)
	w.I32(m.ClusterId)
	w.I32(m.ChannelId)
	w.Octets(m.CardNum)
	w.I32(m.LoginIp)
	w.U32(m.LineSid)
}

func (m *UseGiftCard) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Accountid = r.Octets()
	m.ClusterId = r.I32()
	m.ChannelId = r.I32()
	m.CardNum = r.Octets()
	m.LoginIp = r.I32()
	m.LineSid = r.U32()
	return r.Err()
}

// UseGiftCardRe (501)
type UseGiftCardRe struct {
	Retcode   int32
	Roleid    int64
	Accountid []byte
	ClusterId int32
	ChannelId int32
	CardNum   []byte
	CardType  int32
	CardPtype int32
	Attribute int32
	LineSid   uint32
}

func (m *UseGiftCardRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.Octets(m.Accountid)
	w.I32(m.ClusterId)
	w.I32(m.ChannelId)
	w.Octets(m.CardNum)
	w.I32(m.CardType)
	w.I32(m.CardPtype)
	w.I32(m.Attribute)
	w.U32(m.LineSid)
}

func (m *UseGiftCardRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.Accountid = r.Octets()
	m.ClusterId = r.I32()
	m.ChannelId = r.I32()
	m.CardNum = r.Octets()
	m.CardType = r.I32()
	m.CardPtype = r.I32()
	m.Attribute = r.I32()
	m.LineSid = r.U32()
	return r.Err()
}

// SyncFunctionSwitch (502): func_switch_os holds an OctetsStream map
// group name -> [(function id, on)].
type SyncFunctionSwitch struct {
	FuncSwitchOs []byte
}

func (m *SyncFunctionSwitch) Encode(w *gnet.Writer) { w.Octets(m.FuncSwitchOs) }
func (m *SyncFunctionSwitch) Decode(r *gnet.Reader) error {
	m.FuncSwitchOs = r.Octets()
	return r.Err()
}

// FuncSwitchPair is one (function id, state) entry of a SyncFunctionSwitch group.
type FuncSwitchPair struct{ ID, On int32 }

// DecodeFuncSwitchGroups parses SyncFunctionSwitch.func_switch_os
// (std::map<std::string, std::vector<std::pair<int,int>>>).
func DecodeFuncSwitchGroups(b []byte) (map[string][]FuncSwitchPair, error) {
	r := gnet.NewReader(b)
	n := r.CompactUint()
	out := make(map[string][]FuncSwitchPair)
	for i := uint32(0); i < n && r.Err() == nil; i++ {
		name := string(r.Octets())
		cnt := r.CompactUint()
		if r.Err() != nil || int(cnt) > r.Remaining()/8 {
			r.SetErr(errShortFuncSwitch)
			break
		}
		v := make([]FuncSwitchPair, 0, cnt)
		for j := uint32(0); j < cnt; j++ {
			v = append(v, FuncSwitchPair{ID: r.I32(), On: r.I32()})
		}
		out[name] = v
	}
	return out, r.Err()
}

// EncodeFuncSwitchGroups is the inverse of DecodeFuncSwitchGroups (tests).
func EncodeFuncSwitchGroups(groups map[string][]FuncSwitchPair) []byte {
	w := gnet.NewWriter(64)
	w.CompactUint(uint32(len(groups)))
	for name, v := range groups {
		w.Octets([]byte(name))
		w.CompactUint(uint32(len(v)))
		for _, p := range v {
			w.I32(p.ID)
			w.I32(p.On)
		}
	}
	return w.Bytes()
}

type funcSwitchErr string

func (e funcSwitchErr) Error() string { return string(e) }

const errShortFuncSwitch = funcSwitchErr("SyncFunctionSwitch: short vector")

// RoleHestiaBriefInfo is the role part of SyncAccountInfo.
type RoleHestiaBriefInfo struct {
	Roleid         int64
	Name           []byte
	Gender         uint8
	Prof           uint8
	Branch         uint8
	Level          uint8
	LastUpdateTime int32
	Status         int32
	LastLoginTime  int32
	AwardMailData  []byte
	Reserve01      int8
	Reserve02      int16
	Reserve1       int32
	Reserve2       int32
	Reserve3       int32
}

func (m *RoleHestiaBriefInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.Name)
	w.U8(m.Gender)
	w.U8(m.Prof)
	w.U8(m.Branch)
	w.U8(m.Level)
	w.I32(m.LastUpdateTime)
	w.I32(m.Status)
	w.I32(m.LastLoginTime)
	w.Octets(m.AwardMailData)
	w.I8(m.Reserve01)
	w.I16(m.Reserve02)
	w.I32(m.Reserve1)
	w.I32(m.Reserve2)
	w.I32(m.Reserve3)
}

func (m *RoleHestiaBriefInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Name = r.Octets()
	m.Gender = r.U8()
	m.Prof = r.U8()
	m.Branch = r.U8()
	m.Level = r.U8()
	m.LastUpdateTime = r.I32()
	m.Status = r.I32()
	m.LastLoginTime = r.I32()
	m.AwardMailData = r.Octets()
	m.Reserve01 = r.I8()
	m.Reserve02 = r.I16()
	m.Reserve1 = r.I32()
	m.Reserve2 = r.I32()
	m.Reserve3 = r.I32()
	return r.Err()
}

// SyncAccountInfo (1702)
type SyncAccountInfo struct {
	Accountid   []byte
	ProviderKey []byte
	ClusterId   int32
	Option      int32
	Roleinfo    RoleHestiaBriefInfo
}

func (m *SyncAccountInfo) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.Octets(m.ProviderKey)
	w.I32(m.ClusterId)
	w.I32(m.Option)
	m.Roleinfo.Encode(w)
}

func (m *SyncAccountInfo) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.ProviderKey = r.Octets()
	m.ClusterId = r.I32()
	m.Option = r.I32()
	return m.Roleinfo.Decode(r)
}

// AccountInviteAward (1708)
type AccountInviteAward struct {
	Roleid    int64
	Accountid []byte
}

func (m *AccountInviteAward) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.Accountid)
}

func (m *AccountInviteAward) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Accountid = r.Octets()
	return r.Err()
}

// KakaoAwardNotify (1712)
type KakaoAwardNotify struct {
	Roleid       int64
	AwardMailTid int32
}

func (m *KakaoAwardNotify) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.AwardMailTid)
}

func (m *KakaoAwardNotify) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.AwardMailTid = r.I32()
	return r.Err()
}

// HestiaAwardNotify (1713)
type HestiaAwardNotify struct {
	Roleid         int64
	MailTid        int32
	AttachItemTid  int32
	AttachItemNum  int32
	AttachMoney    int32
	AttachBindCash int32
	AttachExp      int32
	AttachCash     int32
}

func (m *HestiaAwardNotify) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.MailTid)
	w.I32(m.AttachItemTid)
	w.I32(m.AttachItemNum)
	w.I32(m.AttachMoney)
	w.I32(m.AttachBindCash)
	w.I32(m.AttachExp)
	w.I32(m.AttachCash)
}

func (m *HestiaAwardNotify) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.MailTid = r.I32()
	m.AttachItemTid = r.I32()
	m.AttachItemNum = r.I32()
	m.AttachMoney = r.I32()
	m.AttachBindCash = r.I32()
	m.AttachExp = r.I32()
	m.AttachCash = r.I32()
	return r.Err()
}

// PlayerSendIntegral (3063)
type PlayerSendIntegral struct {
	Roleid int64
	Value  int32
	Reason int32
	Param  int32
}

func (m *PlayerSendIntegral) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Value)
	w.I32(m.Reason)
	w.I32(m.Param)
}

func (m *PlayerSendIntegral) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Value = r.I32()
	m.Reason = r.I32()
	m.Param = r.I32()
	return r.Err()
}
