package uproto

import "samnet/internal/gnet"

// Gate / Ctrl / Line protocol & RPC IDs extracted from DWARF debug info of `gate`.
const (
	TypeChallenge             uint32 = 1
	TypeResponse              uint32 = 2
	TypeKeyExchange           uint32 = 3
	TypeOnlineAnnounce        uint32 = 4
	TypeAccountLogin          uint32 = 5 // RPC
	TypeRoleList              uint32 = 6
	TypeRoleListRe            uint32 = 7
	TypeSelectRole            uint32 = 8
	TypeSelectRoleRe          uint32 = 9
	TypeStatusAnnounce        uint32 = 10
	TypeMatrixPasswd          uint32 = 11 // RPC
	TypeLineList              uint32 = 12
	TypeLineListRe            uint32 = 13
	TypeGetLinePlayerLimit    uint32 = 14 // RPC
	TypePlayerLogin           uint32 = 16
	TypePlayerLoginRe         uint32 = 17
	TypeEnterWorld            uint32 = 18
	TypeKickoutAccount        uint32 = 20
	TypePlayerLogout          uint32 = 23
	TypePlayerStatusSync      uint32 = 24
	TypeCreateRole            uint32 = 25
	TypeCreateRoleRe          uint32 = 26
	TypeDeleteRole            uint32 = 27
	TypeDeleteRoleRe          uint32 = 28
	TypeUndoDeleteRole        uint32 = 29
	TypeUndoDeleteRoleRe      uint32 = 30
	TypeReLogin               uint32 = 31
	TypePlayerReLogin         uint32 = 32
	TypeGetLineList           uint32 = 33
	TypeCommonResponse        uint32 = 37
	TypeCommonAuth            uint32 = 38 // RPC
	TypeAnnounceServerAttr    uint32 = 84
	TypeConfigGate            uint32 = 85
	TypeLineRegister          uint32 = 94
	TypeErrorInfo             uint32 = 95
	TypeKeepAlive             uint32 = 97
	TypeS2CLineData           uint32 = 98
	TypeC2SLineData           uint32 = 99
	TypeLineData              uint32 = 100
	TypeS2CMulticast          uint32 = 101
	TypeS2CBroadcast          uint32 = 102
	TypeMultiSendProtocol     uint32 = 103
	TypeBroadcastProtocol     uint32 = 104
	TypeChatMultiCast         uint32 = 105
	TypeChatSingleCast        uint32 = 106
	TypeChatBroadCast         uint32 = 108
	TypePrivateChat           uint32 = 111
	TypeWorldChat             uint32 = 112
	TypeChatMessage           uint32 = 113
	TypePublicChat            uint32 = 114
	TypeConfigGateRe          uint32 = 115
	TypePingCounter           uint32 = 116
	TypePublicChatRe          uint32 = 117
	TypePlayerHeartBeat       uint32 = 135
	TypePlayerChangeLineRe    uint32 = 141
	TypeDisconnectPlayer      uint32 = 144
	TypePlayerStatusNotify    uint32 = 146
	TypeRenameRoleRe          uint32 = 148
	TypeAnnounceForbidInfo    uint32 = 152
	TypeGetLineShopOrderID    uint32 = 508
	TypeLineShopOrderID       uint32 = 510 // RPC
	TypeGetLineShopOrderIDRe  uint32 = 511
	TypeTeamApplyRqst         uint32 = 605 // ProxyRpc
	TypeTeamInviteRqst        uint32 = 606 // ProxyRpc
	TypeTeamInviteNotify      uint32 = 607 // ProxyRpc
	TypeTeamListNotify        uint32 = 609
	TypeChangeCSRe            uint32 = 755
	TypeKeyReestablish        uint32 = 756
	TypeGetEngagedNotify      uint32 = 872 // ProxyRpc
	TypeGetMarriedNotify      uint32 = 884 // ProxyRpc
	TypeTokenRefresh          uint32 = 899
	TypeSyncLeagueName        uint32 = 973
	TypeClientLogReport       uint32 = 996
	TypeDebugCommand          uint32 = 999
	TypeEnterReturnServerRe   uint32 = 3052
	TypeGetRoleBindInfo       uint32 = 3067
	TypeGetRoleBindInfoRe     uint32 = 3068
)

func init() {
	gateProtos := []ProtoInfo{
		{ID: TypeChallenge, Name: "Challenge", Kind: "protocol"},
		{ID: TypeResponse, Name: "Response", Kind: "protocol"},
		{ID: TypeKeyExchange, Name: "KeyExchange", Kind: "protocol"},
		{ID: TypeOnlineAnnounce, Name: "OnlineAnnounce", Kind: "protocol"},
		{ID: TypeAccountLogin, Name: "AccountLogin", Kind: "rpc", ArgType: "AccountLoginReq", ResType: "AccountLoginRes"},
		{ID: TypeRoleList, Name: "RoleList", Kind: "protocol"},
		{ID: TypeRoleListRe, Name: "RoleList_Re", Kind: "protocol"},
		{ID: TypeSelectRole, Name: "SelectRole", Kind: "protocol"},
		{ID: TypeSelectRoleRe, Name: "SelectRole_Re", Kind: "protocol"},
		{ID: TypeStatusAnnounce, Name: "StatusAnnounce", Kind: "protocol"},
		{ID: TypeMatrixPasswd, Name: "MatrixPasswd", Kind: "rpc", ArgType: "MatrixPasswdReq", ResType: "MatrixPasswdRes"},
		{ID: TypeLineList, Name: "LineList", Kind: "protocol"},
		{ID: TypeLineListRe, Name: "LineList_Re", Kind: "protocol"},
		{ID: TypeGetLinePlayerLimit, Name: "GetLinePlayerLimit", Kind: "rpc", ArgType: "GetLinePlayerLimitReq", ResType: "GetLinePlayerLimitRes"},
		{ID: TypePlayerLogin, Name: "PlayerLogin", Kind: "protocol"},
		{ID: TypePlayerLoginRe, Name: "PlayerLogin_Re", Kind: "protocol"},
		{ID: TypeEnterWorld, Name: "EnterWorld", Kind: "protocol"},
		{ID: TypeKickoutAccount, Name: "KickoutAccount", Kind: "protocol"},
		{ID: TypePlayerLogout, Name: "PlayerLogout", Kind: "protocol"},
		{ID: TypePlayerStatusSync, Name: "PlayerStatusSync", Kind: "protocol"},
		{ID: TypeCreateRole, Name: "CreateRole", Kind: "protocol"},
		{ID: TypeCreateRoleRe, Name: "CreateRole_Re", Kind: "protocol"},
		{ID: TypeDeleteRole, Name: "DeleteRole", Kind: "protocol"},
		{ID: TypeDeleteRoleRe, Name: "DeleteRole_Re", Kind: "protocol"},
		{ID: TypeUndoDeleteRole, Name: "UndoDeleteRole", Kind: "protocol"},
		{ID: TypeUndoDeleteRoleRe, Name: "UndoDeleteRole_Re", Kind: "protocol"},
		{ID: TypeReLogin, Name: "ReLogin", Kind: "protocol"},
		{ID: TypePlayerReLogin, Name: "PlayerReLogin", Kind: "protocol"},
		{ID: TypeGetLineList, Name: "GetLineList", Kind: "protocol"},
		{ID: TypeCommonResponse, Name: "CommonResponse", Kind: "protocol"},
		{ID: TypeCommonAuth, Name: "CommonAuth", Kind: "rpc", ArgType: "CommonAuthReq", ResType: "CommonAuthRes"},
		{ID: TypeAnnounceServerAttr, Name: "AnnounceServerAttribute", Kind: "protocol"},
		{ID: TypeConfigGate, Name: "ConfigGate", Kind: "protocol"},
		{ID: TypeLineRegister, Name: "LineRegister", Kind: "protocol"},
		{ID: TypeErrorInfo, Name: "ErrorInfo", Kind: "protocol"},
		{ID: TypeKeepAlive, Name: "KeepAlive", Kind: "protocol"},
		{ID: TypeS2CLineData, Name: "S2CLineData", Kind: "protocol"},
		{ID: TypeC2SLineData, Name: "C2SLineData", Kind: "protocol"},
		{ID: TypeLineData, Name: "LineData", Kind: "protocol"},
		{ID: TypeS2CMulticast, Name: "S2CMulticast", Kind: "protocol"},
		{ID: TypeS2CBroadcast, Name: "S2CBroadcast", Kind: "protocol"},
		{ID: TypeMultiSendProtocol, Name: "MultiSendProtocol", Kind: "protocol"},
		{ID: TypeBroadcastProtocol, Name: "BroadcastProtocol", Kind: "protocol"},
		{ID: TypeChatMultiCast, Name: "ChatMultiCast", Kind: "protocol"},
		{ID: TypeChatSingleCast, Name: "ChatSingleCast", Kind: "protocol"},
		{ID: TypeChatBroadCast, Name: "ChatBroadCast", Kind: "protocol"},
		{ID: TypePrivateChat, Name: "PrivateChat", Kind: "protocol"},
		{ID: TypeWorldChat, Name: "WorldChat", Kind: "protocol"},
		{ID: TypeChatMessage, Name: "ChatMessage", Kind: "protocol"},
		{ID: TypePublicChat, Name: "PublicChat", Kind: "protocol"},
		{ID: TypeConfigGateRe, Name: "ConfigGate_Re", Kind: "protocol"},
		{ID: TypePingCounter, Name: "PingCounter", Kind: "protocol"},
		{ID: TypePublicChatRe, Name: "PublicChat_Re", Kind: "protocol"},
		{ID: TypePlayerHeartBeat, Name: "PlayerHeartBeat", Kind: "protocol"},
		{ID: TypePlayerChangeLineRe, Name: "PlayerChangeLine_Re", Kind: "protocol"},
		{ID: TypeDisconnectPlayer, Name: "DisconnectPlayer", Kind: "protocol"},
		{ID: TypePlayerStatusNotify, Name: "PlayerStatusNotify", Kind: "protocol"},
		{ID: TypeRenameRoleRe, Name: "RenameRole_Re", Kind: "protocol"},
		{ID: TypeAnnounceForbidInfo, Name: "AnnounceForbidInfo", Kind: "protocol"},
		{ID: TypeGetLineShopOrderID, Name: "GetLineShopOrderID", Kind: "protocol"},
		{ID: TypeLineShopOrderID, Name: "LineShopOrderID", Kind: "rpc", ArgType: "LineShopOrderIDReq", ResType: "LineShopOrderIDRes"},
		{ID: TypeGetLineShopOrderIDRe, Name: "GetLineShopOrderID_Re", Kind: "protocol"},
		{ID: TypeTeamApplyRqst, Name: "TeamApplyRqst", Kind: "proxy_rpc"},
		{ID: TypeTeamInviteRqst, Name: "TeamInviteRqst", Kind: "proxy_rpc"},
		{ID: TypeTeamInviteNotify, Name: "TeamInviteNotify", Kind: "proxy_rpc"},
		{ID: TypeTeamListNotify, Name: "TeamListNotify", Kind: "protocol"},
		{ID: TypeChangeCSRe, Name: "ChangeCS_Re", Kind: "protocol"},
		{ID: TypeKeyReestablish, Name: "KeyReestablish", Kind: "protocol"},
		{ID: TypeGetEngagedNotify, Name: "GetEngagedNotify", Kind: "proxy_rpc"},
		{ID: TypeGetMarriedNotify, Name: "GetMarriedNotify", Kind: "proxy_rpc"},
		{ID: TypeTokenRefresh, Name: "TokenRefresh", Kind: "protocol"},
		{ID: TypeSyncLeagueName, Name: "SyncLeagueName", Kind: "protocol"},
		{ID: TypeClientLogReport, Name: "ClientLogReport", Kind: "protocol"},
		{ID: TypeDebugCommand, Name: "DebugCommand", Kind: "protocol"},
		{ID: TypeEnterReturnServerRe, Name: "EnterReturnServer_Re", Kind: "protocol"},
		{ID: TypeGetRoleBindInfo, Name: "GetRoleBindInfo", Kind: "protocol"},
		{ID: TypeGetRoleBindInfoRe, Name: "GetRoleBindInfo_Re", Kind: "protocol"},
	}
	for _, p := range gateProtos {
		if _, exists := Registry[p.ID]; !exists {
			Registry[p.ID] = p
		}
	}
}

type Challenge struct {
	Nonce             []byte
	ServerTime        int32
	TimezoneBias      int32
	Version           int32
	DataDataVersion   int32
	DataStructVersion int32
	TaskDataVersion   int32
	TaskStructVersion int32
	FuncMask          int64
}

func (m *Challenge) Encode(w *gnet.Writer) {
	w.Octets(m.Nonce)
	w.I32(m.ServerTime)
	w.I32(m.TimezoneBias)
	w.I32(m.Version)
	w.I32(m.DataDataVersion)
	w.I32(m.DataStructVersion)
	w.I32(m.TaskDataVersion)
	w.I32(m.TaskStructVersion)
	w.I64(m.FuncMask)
}

func (m *Challenge) Decode(r *gnet.Reader) error {
	m.Nonce = r.Octets()
	m.ServerTime = r.I32()
	m.TimezoneBias = r.I32()
	m.Version = r.I32()
	m.DataDataVersion = r.I32()
	m.DataStructVersion = r.I32()
	m.TaskDataVersion = r.I32()
	m.TaskStructVersion = r.I32()
	m.FuncMask = r.I64()
	return r.Err()
}

type Response struct {
	Accountname []byte
	Response    []byte
	Mac         []byte
}

func (m *Response) Encode(w *gnet.Writer) {
	w.Octets(m.Accountname)
	w.Octets(m.Response)
	w.Octets(m.Mac)
}

func (m *Response) Decode(r *gnet.Reader) error {
	m.Accountname = r.Octets()
	m.Response = r.Octets()
	m.Mac = r.Octets()
	return r.Err()
}

type CommonResponse struct {
	ChannelID    int32
	UID          []byte
	Token        []byte
	Device       []byte
	OSInfo       []byte
	Mac          []byte
	DeviceToken  []byte
	AppID        []byte
	ProviderType []byte
	ProviderKey  []byte
	TimeStamp    []byte
}

func (m *CommonResponse) Encode(w *gnet.Writer) {
	w.I32(m.ChannelID)
	w.Octets(m.UID)
	w.Octets(m.Token)
	w.Octets(m.Device)
	w.Octets(m.OSInfo)
	w.Octets(m.Mac)
	w.Octets(m.DeviceToken)
	w.Octets(m.AppID)
	w.Octets(m.ProviderType)
	w.Octets(m.ProviderKey)
	w.Octets(m.TimeStamp)
}

func (m *CommonResponse) Decode(r *gnet.Reader) error {
	m.ChannelID = r.I32()
	m.UID = r.Octets()
	m.Token = r.Octets()
	m.Device = r.Octets()
	m.OSInfo = r.Octets()
	m.Mac = r.Octets()
	m.DeviceToken = r.Octets()
	m.AppID = r.Octets()
	m.ProviderType = r.Octets()
	m.ProviderKey = r.Octets()
	m.TimeStamp = r.Octets()
	return r.Err()
}

type KeyExchange struct {
	Nonce []byte
}

func (m *KeyExchange) Encode(w *gnet.Writer) { w.Octets(m.Nonce) }
func (m *KeyExchange) Decode(r *gnet.Reader) error {
	m.Nonce = r.Octets()
	return r.Err()
}

type KeyReestablish struct {
	Accountid    []byte
	Roleid       int64
	Flag         uint8
	PlatformType int32
	SrcClusterID int32
	Random       []byte
}

func (m *KeyReestablish) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.PlatformType)
	w.I32(m.SrcClusterID)
	w.Octets(m.Random)
}

func (m *KeyReestablish) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.PlatformType = r.I32()
	m.SrcClusterID = r.I32()
	m.Random = r.Octets()
	return r.Err()
}

type CommonAuthReq struct {
	ChannelID int32
	UID       []byte
	Token     []byte
	AppID     []byte
	ExtInfo   []byte
}

func (m *CommonAuthReq) Encode(w *gnet.Writer) {
	w.I32(m.ChannelID)
	w.Octets(m.UID)
	w.Octets(m.Token)
	w.Octets(m.AppID)
	w.Octets(m.ExtInfo)
}

func (m *CommonAuthReq) Decode(r *gnet.Reader) error {
	m.ChannelID = r.I32()
	m.UID = r.Octets()
	m.Token = r.Octets()
	m.AppID = r.Octets()
	m.ExtInfo = r.Octets()
	return r.Err()
}

type CommonAuthRes struct {
	Retcode   int32
	Accountid []byte
}

func (m *CommonAuthRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.Octets(m.Accountid)
}

func (m *CommonAuthRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Accountid = r.Octets()
	return r.Err()
}

type MatrixPasswdReq struct {
	Accountname []byte
	Challenge   []byte
	LoginIP     int32
}

func (m *MatrixPasswdReq) Encode(w *gnet.Writer) {
	w.Octets(m.Accountname)
	w.Octets(m.Challenge)
	w.I32(m.LoginIP)
}

func (m *MatrixPasswdReq) Decode(r *gnet.Reader) error {
	m.Accountname = r.Octets()
	m.Challenge = r.Octets()
	m.LoginIP = r.I32()
	return r.Err()
}

type MatrixPasswdRes struct {
	Retcode   int32
	Accountid []byte
	Algorithm int32
	Response  []byte
	Matrix    []byte
}

func (m *MatrixPasswdRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.Octets(m.Accountid)
	w.I32(m.Algorithm)
	w.Octets(m.Response)
	w.Octets(m.Matrix)
}

func (m *MatrixPasswdRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Accountid = r.Octets()
	m.Algorithm = r.I32()
	m.Response = r.Octets()
	m.Matrix = r.Octets()
	return r.Err()
}

type AccountLoginReq struct {
	Accountid    []byte
	UclientSid   uint32
	LoginIP      int32
	DeviceUniqid []byte
	Accountname  []byte
	IcryptKey    []byte
	OcryptKey    []byte
	ChannelID    int32
	Device       []byte
	OSType       []byte
	AppID        []byte
	Token        []byte
	ProviderType []byte
	ProviderKey  []byte
	ExtraInfo    []byte
}

func (m *AccountLoginReq) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.U32(m.UclientSid)
	w.I32(m.LoginIP)
	w.Octets(m.DeviceUniqid)
	w.Octets(m.Accountname)
	w.Octets(m.IcryptKey)
	w.Octets(m.OcryptKey)
	w.I32(m.ChannelID)
	w.Octets(m.Device)
	w.Octets(m.OSType)
	w.Octets(m.AppID)
	w.Octets(m.Token)
	w.Octets(m.ProviderType)
	w.Octets(m.ProviderKey)
	w.Octets(m.ExtraInfo)
}

func (m *AccountLoginReq) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.UclientSid = r.U32()
	m.LoginIP = r.I32()
	m.DeviceUniqid = r.Octets()
	m.Accountname = r.Octets()
	m.IcryptKey = r.Octets()
	m.OcryptKey = r.Octets()
	m.ChannelID = r.I32()
	m.Device = r.Octets()
	m.OSType = r.Octets()
	m.AppID = r.Octets()
	m.Token = r.Octets()
	m.ProviderType = r.Octets()
	m.ProviderKey = r.Octets()
	m.ExtraInfo = r.Octets()
	return r.Err()
}

type AccountLoginRes struct {
	Retcode int32
	IsGM    uint8
}

func (m *AccountLoginRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.U8(m.IsGM)
}

func (m *AccountLoginRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.IsGM = r.U8()
	return r.Err()
}

type OnlineAnnounce struct {
	Accountid  []byte
	UclientSid uint32
	ClusterID  int32
}

func (m *OnlineAnnounce) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.U32(m.UclientSid)
	w.I32(m.ClusterID)
}

func (m *OnlineAnnounce) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.UclientSid = r.U32()
	m.ClusterID = r.I32()
	return r.Err()
}

type StatusAnnounce struct {
	Accountid  []byte
	UclientSid uint32
	Status     uint8
}

func (m *StatusAnnounce) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.U32(m.UclientSid)
	w.U8(m.Status)
}

func (m *StatusAnnounce) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.UclientSid = r.U32()
	m.Status = r.U8()
	return r.Err()
}

type KickoutAccount struct {
	Accountid  []byte
	UclientSid uint32
	Cause      int32
}

func (m *KickoutAccount) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.U32(m.UclientSid)
	w.I32(m.Cause)
}

func (m *KickoutAccount) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.UclientSid = r.U32()
	m.Cause = r.I32()
	return r.Err()
}

type ErrorInfo struct {
	Errcode int32
	Info    []byte
}

func (m *ErrorInfo) Encode(w *gnet.Writer) {
	w.I32(m.Errcode)
	w.Octets(m.Info)
}

func (m *ErrorInfo) Decode(r *gnet.Reader) error {
	m.Errcode = r.I32()
	m.Info = r.Octets()
	return r.Err()
}

type KeepAlive struct {
	Code uint8
}

func (m *KeepAlive) Encode(w *gnet.Writer) { w.U8(m.Code) }
func (m *KeepAlive) Decode(r *gnet.Reader) error {
	m.Code = r.U8()
	return r.Err()
}

type PingCounter struct {
	Counter float32
}

func (m *PingCounter) Encode(w *gnet.Writer) { w.F32(m.Counter) }
func (m *PingCounter) Decode(r *gnet.Reader) error {
	m.Counter = r.F32()
	return r.Err()
}

type ConfigGate struct {
	DebugMode         uint8
	GameID            int32
	ClusterID         int32
	DataDataVersion   int32
	DataStructVersion int32
	TaskDataVersion   int32
	TaskStructVersion int32
}

func (m *ConfigGate) Encode(w *gnet.Writer) {
	w.U8(m.DebugMode)
	w.I32(m.GameID)
	w.I32(m.ClusterID)
	w.I32(m.DataDataVersion)
	w.I32(m.DataStructVersion)
	w.I32(m.TaskDataVersion)
	w.I32(m.TaskStructVersion)
}

func (m *ConfigGate) Decode(r *gnet.Reader) error {
	m.DebugMode = r.U8()
	m.GameID = r.I32()
	m.ClusterID = r.I32()
	m.DataDataVersion = r.I32()
	m.DataStructVersion = r.I32()
	m.TaskDataVersion = r.I32()
	m.TaskStructVersion = r.I32()
	return r.Err()
}

type ConfigGateRe struct {
	GateVersion int32
}

func (m *ConfigGateRe) Encode(w *gnet.Writer) { w.I32(m.GateVersion) }
func (m *ConfigGateRe) Decode(r *gnet.Reader) error {
	m.GateVersion = r.I32()
	return r.Err()
}

type AnnounceServerAttribute struct {
	Attr     uint32
	FuncMask int64
}

func (m *AnnounceServerAttribute) Encode(w *gnet.Writer) {
	w.U32(m.Attr)
	w.I64(m.FuncMask)
}

func (m *AnnounceServerAttribute) Decode(r *gnet.Reader) error {
	m.Attr = r.U32()
	m.FuncMask = r.I64()
	return r.Err()
}

type LineInfo struct {
	ID   int32
	Name []byte
	Load int32
}

func (m *LineInfo) Encode(w *gnet.Writer) {
	w.I32(m.ID)
	w.Octets(m.Name)
	w.I32(m.Load)
}

func (m *LineInfo) Decode(r *gnet.Reader) error {
	m.ID = r.I32()
	m.Name = r.Octets()
	m.Load = r.I32()
	return r.Err()
}

type LineList struct {
	Linelist []LineInfo
}

func (m *LineList) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.Linelist)))
	for i := range m.Linelist {
		m.Linelist[i].Encode(w)
	}
}

func (m *LineList) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Linelist = make([]LineInfo, n)
	for i := range m.Linelist {
		if err := m.Linelist[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type LineRegister struct {
	ID                int32
	Attr              uint32
	PlayerLimit       uint32
	LineInfo          LineInfo
	DataDataVersion   int32
	DataStructVersion int32
	TaskDataVersion   int32
	TaskStructVersion int32
}

func (m *LineRegister) Encode(w *gnet.Writer) {
	w.I32(m.ID)
	w.U32(m.Attr)
	w.U32(m.PlayerLimit)
	m.LineInfo.Encode(w)
	w.I32(m.DataDataVersion)
	w.I32(m.DataStructVersion)
	w.I32(m.TaskDataVersion)
	w.I32(m.TaskStructVersion)
}

func (m *LineRegister) Decode(r *gnet.Reader) error {
	m.ID = r.I32()
	m.Attr = r.U32()
	m.PlayerLimit = r.U32()
	if err := m.LineInfo.Decode(r); err != nil {
		return err
	}
	m.DataDataVersion = r.I32()
	m.DataStructVersion = r.I32()
	m.TaskDataVersion = r.I32()
	m.TaskStructVersion = r.I32()
	return r.Err()
}

type GetLinePlayerLimitReq struct {
	GateID int32
}

func (m *GetLinePlayerLimitReq) Encode(w *gnet.Writer) { w.I32(m.GateID) }
func (m *GetLinePlayerLimitReq) Decode(r *gnet.Reader) error {
	m.GateID = r.I32()
	return r.Err()
}

type LinePlayerLimit struct {
	LineID int32
	CurNum int32
	MaxNum int32
}

func (m *LinePlayerLimit) Encode(w *gnet.Writer) {
	w.I32(m.LineID)
	w.I32(m.CurNum)
	w.I32(m.MaxNum)
}

func (m *LinePlayerLimit) Decode(r *gnet.Reader) error {
	m.LineID = r.I32()
	m.CurNum = r.I32()
	m.MaxNum = r.I32()
	return r.Err()
}

type GetLinePlayerLimitRes struct {
	Limits []LinePlayerLimit
}

func (m *GetLinePlayerLimitRes) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.Limits)))
	for i := range m.Limits {
		m.Limits[i].Encode(w)
	}
}

func (m *GetLinePlayerLimitRes) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Limits = make([]LinePlayerLimit, n)
	for i := range m.Limits {
		if err := m.Limits[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type RoleList struct {
	Accountid  []byte
	UclientSid uint32
	Handle     int32
}

func (m *RoleList) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.U32(m.UclientSid)
	w.I32(m.Handle)
}

func (m *RoleList) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.UclientSid = r.U32()
	m.Handle = r.I32()
	return r.Err()
}

type SelectRole struct {
	Roleid int64
	LineID int32
	Flag   uint8
}

func (m *SelectRole) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.LineID)
	w.U8(m.Flag)
}

func (m *SelectRole) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.LineID = r.I32()
	m.Flag = r.U8()
	return r.Err()
}

type SelectRoleRe struct {
	Result   int32
	WorldTid int32
	X        float32
	Y        float32
	Z        float32
	LineID   int32
}

func (m *SelectRoleRe) Encode(w *gnet.Writer) {
	w.I32(m.Result)
	w.I32(m.WorldTid)
	w.F32(m.X)
	w.F32(m.Y)
	w.F32(m.Z)
	w.I32(m.LineID)
}

func (m *SelectRoleRe) Decode(r *gnet.Reader) error {
	m.Result = r.I32()
	m.WorldTid = r.I32()
	m.X = r.F32()
	m.Y = r.F32()
	m.Z = r.F32()
	m.LineID = r.I32()
	return r.Err()
}

type PlayerLogin struct {
	Roleid       int64
	LineID       int32
	GateID       int32
	UclientSid   uint32
	LoginIP      int32
	LoginType    uint8
	Flag         uint8
	TeamID       int64
	WorldTid     int32
	X            float32
	Y            float32
	Z            float32
	ChannelID    int32
	DeviceUniqid []byte
	ChannelName  []byte
	DeviceModel  []byte
	Auth         []uint8
	ExtraInfo    []byte
}

func (m *PlayerLogin) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.LineID)
	w.I32(m.GateID)
	w.U32(m.UclientSid)
	w.I32(m.LoginIP)
	w.U8(m.LoginType)
	w.U8(m.Flag)
	w.I64(m.TeamID)
	w.I32(m.WorldTid)
	w.F32(m.X)
	w.F32(m.Y)
	w.F32(m.Z)
	w.I32(m.ChannelID)
	w.Octets(m.DeviceUniqid)
	w.Octets(m.ChannelName)
	w.Octets(m.DeviceModel)
	w.CompactUint(uint32(len(m.Auth)))
	for _, b := range m.Auth {
		w.U8(b)
	}
	w.Octets(m.ExtraInfo)
}

func (m *PlayerLogin) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.LineID = r.I32()
	m.GateID = r.I32()
	m.UclientSid = r.U32()
	m.LoginIP = r.I32()
	m.LoginType = r.U8()
	m.Flag = r.U8()
	m.TeamID = r.I64()
	m.WorldTid = r.I32()
	m.X = r.F32()
	m.Y = r.F32()
	m.Z = r.F32()
	m.ChannelID = r.I32()
	m.DeviceUniqid = r.Octets()
	m.ChannelName = r.Octets()
	m.DeviceModel = r.Octets()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Auth = make([]uint8, n)
	for i := range m.Auth {
		m.Auth[i] = r.U8()
	}
	m.ExtraInfo = r.Octets()
	return r.Err()
}

type PlayerLoginRe struct {
	Result                  int32
	Roleid                  int64
	SrcLineID               int32
	UclientSid              uint32
	Gender                  uint8
	Prof                    uint8
	Branch                  uint8
	Level                   uint8
	LeagueID                int64
	LeagueJoinTime          int32
	LeagueContribution      uint32
	LeagueContributionTotal uint32
	VipLevel                uint8
	WorldTid                int32
	WorldType               int32
	X                       float32
	Y                       float32
	Z                       float32
	Flag                    uint8
	GateID                  int32
}

func (m *PlayerLoginRe) Encode(w *gnet.Writer) {
	w.I32(m.Result)
	w.I64(m.Roleid)
	w.I32(m.SrcLineID)
	w.U32(m.UclientSid)
	w.U8(m.Gender)
	w.U8(m.Prof)
	w.U8(m.Branch)
	w.U8(m.Level)
	w.I64(m.LeagueID)
	w.I32(m.LeagueJoinTime)
	w.U32(m.LeagueContribution)
	w.U32(m.LeagueContributionTotal)
	w.U8(m.VipLevel)
	w.I32(m.WorldTid)
	w.I32(m.WorldType)
	w.F32(m.X)
	w.F32(m.Y)
	w.F32(m.Z)
	w.U8(m.Flag)
	w.I32(m.GateID)
}

func (m *PlayerLoginRe) Decode(r *gnet.Reader) error {
	m.Result = r.I32()
	m.Roleid = r.I64()
	m.SrcLineID = r.I32()
	m.UclientSid = r.U32()
	m.Gender = r.U8()
	m.Prof = r.U8()
	m.Branch = r.U8()
	m.Level = r.U8()
	m.LeagueID = r.I64()
	m.LeagueJoinTime = r.I32()
	m.LeagueContribution = r.U32()
	m.LeagueContributionTotal = r.U32()
	m.VipLevel = r.U8()
	m.WorldTid = r.I32()
	m.WorldType = r.I32()
	m.X = r.F32()
	m.Y = r.F32()
	m.Z = r.F32()
	m.Flag = r.U8()
	m.GateID = r.I32()
	return r.Err()
}

type EnterWorld struct {
	Roleid     int64
	GateID     int32
	UclientSid uint32
}

func (m *EnterWorld) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.GateID)
	w.U32(m.UclientSid)
}

func (m *EnterWorld) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.GateID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type PlayerLogout struct {
	Result     int32
	Roleid     int64
	GateID     int32
	UclientSid uint32
	WorldTid   int32
	X          float32
	Y          float32
	Z          float32
}

func (m *PlayerLogout) Encode(w *gnet.Writer) {
	w.I32(m.Result)
	w.I64(m.Roleid)
	w.I32(m.GateID)
	w.U32(m.UclientSid)
	w.I32(m.WorldTid)
	w.F32(m.X)
	w.F32(m.Y)
	w.F32(m.Z)
}

func (m *PlayerLogout) Decode(r *gnet.Reader) error {
	m.Result = r.I32()
	m.Roleid = r.I64()
	m.GateID = r.I32()
	m.UclientSid = r.U32()
	m.WorldTid = r.I32()
	m.X = r.F32()
	m.Y = r.F32()
	m.Z = r.F32()
	return r.Err()
}

type PlayerStatusSync struct {
	Roleid     int64
	GateID     int32
	Status     int32
	LineID     int32
	UclientSid uint32
}

func (m *PlayerStatusSync) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.GateID)
	w.I32(m.Status)
	w.I32(m.LineID)
	w.U32(m.UclientSid)
}

func (m *PlayerStatusSync) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.GateID = r.I32()
	m.Status = r.I32()
	m.LineID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type PlayerHeartBeat struct {
	Roleid     int64
	GateID     int32
	UclientSid uint32
}

func (m *PlayerHeartBeat) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.GateID)
	w.U32(m.UclientSid)
}

func (m *PlayerHeartBeat) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.GateID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type DisconnectPlayer struct {
	Roleid     int64
	GateID     int32
	UclientSid uint32
	LineID     int32
	WorldTid   int32
	X          float32
	Y          float32
	Z          float32
}

func (m *DisconnectPlayer) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.GateID)
	w.U32(m.UclientSid)
	w.I32(m.LineID)
	w.I32(m.WorldTid)
	w.F32(m.X)
	w.F32(m.Y)
	w.F32(m.Z)
}

func (m *DisconnectPlayer) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.GateID = r.I32()
	m.UclientSid = r.U32()
	m.LineID = r.I32()
	m.WorldTid = r.I32()
	m.X = r.F32()
	m.Y = r.F32()
	m.Z = r.F32()
	return r.Err()
}

type ReLogin struct {
	Roleid int64
	LineID int32
}

func (m *ReLogin) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.LineID)
}

func (m *ReLogin) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.LineID = r.I32()
	return r.Err()
}

type PlayerReLogin struct {
	Roleid     int64
	LineID     int32
	GateID     int32
	UclientSid uint32
}

func (m *PlayerReLogin) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.LineID)
	w.I32(m.GateID)
	w.U32(m.UclientSid)
}

func (m *PlayerReLogin) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.LineID = r.I32()
	m.GateID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type UCoordinate struct {
	WorldID uint32
	X       float32
	Y       float32
	Z       float32
}

func (m *UCoordinate) Encode(w *gnet.Writer) {
	w.U32(m.WorldID)
	w.F32(m.X)
	w.F32(m.Y)
	w.F32(m.Z)
}

func (m *UCoordinate) Decode(r *gnet.Reader) error {
	m.WorldID = r.U32()
	m.X = r.F32()
	m.Y = r.F32()
	m.Z = r.F32()
	return r.Err()
}

type PlayerChangeLineRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	LineID     int32
	WorldPos   UCoordinate
	WorldTid   int32
	Reason     int32
	AuxData    []byte
}

func (m *PlayerChangeLineRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I32(m.LineID)
	m.WorldPos.Encode(w)
	w.I32(m.WorldTid)
	w.I32(m.Reason)
	w.Octets(m.AuxData)
}

func (m *PlayerChangeLineRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.LineID = r.I32()
	if err := m.WorldPos.Decode(r); err != nil {
		return err
	}
	m.WorldTid = r.I32()
	m.Reason = r.I32()
	m.AuxData = r.Octets()
	return r.Err()
}

type CreateRoleRe struct {
	Result     int32
	Roleid     int64
	UclientSid uint32
	Roleinfo   NetRoleInfo
}

func (m *CreateRoleRe) DecodeHeader(r *gnet.Reader) error {
	m.Result = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type DeleteRoleRe struct {
	Result     int32
	Roleid     int64
	UclientSid uint32
	DeleteTime int32
}

func (m *DeleteRoleRe) Encode(w *gnet.Writer) {
	w.I32(m.Result)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I32(m.DeleteTime)
}

func (m *DeleteRoleRe) Decode(r *gnet.Reader) error {
	m.Result = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.DeleteTime = r.I32()
	return r.Err()
}

type UndoDeleteRoleRe struct {
	Result     int32
	Roleid     int64
	UclientSid uint32
}

func (m *UndoDeleteRoleRe) Encode(w *gnet.Writer) {
	w.I32(m.Result)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *UndoDeleteRoleRe) Decode(r *gnet.Reader) error {
	m.Result = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type LineData struct {
	Data []byte
}

func (m *LineData) Encode(w *gnet.Writer) { w.Octets(m.Data) }
func (m *LineData) Decode(r *gnet.Reader) error {
	m.Data = r.Octets()
	return r.Err()
}

type C2SLineData struct {
	Roleid     int64
	UclientSid uint32
	Data       []byte
}

func (m *C2SLineData) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.Octets(m.Data)
}

func (m *C2SLineData) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Data = r.Octets()
	return r.Err()
}

type S2CLineData = C2SLineData

type Player struct {
	Roleid     int64
	UclientSid uint32
}

func (m *Player) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *Player) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type S2CMulticast struct {
	Data       []byte
	Playerlist []Player
}

func (m *S2CMulticast) Encode(w *gnet.Writer) {
	w.Octets(m.Data)
	w.CompactUint(uint32(len(m.Playerlist)))
	for i := range m.Playerlist {
		m.Playerlist[i].Encode(w)
	}
}

func (m *S2CMulticast) Decode(r *gnet.Reader) error {
	m.Data = r.Octets()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Playerlist = make([]Player, n)
	for i := range m.Playerlist {
		if err := m.Playerlist[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type MultiSendProtocol struct {
	Playerlist []Player
	Proto      []byte
}

func (m *MultiSendProtocol) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.Playerlist)))
	for i := range m.Playerlist {
		m.Playerlist[i].Encode(w)
	}
	w.Octets(m.Proto)
}

func (m *MultiSendProtocol) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Playerlist = make([]Player, n)
	for i := range m.Playerlist {
		if err := m.Playerlist[i].Decode(r); err != nil {
			return err
		}
	}
	m.Proto = r.Octets()
	return r.Err()
}

type BroadcastProtocol struct {
	Proto []byte
}

func (m *BroadcastProtocol) Encode(w *gnet.Writer) { w.Octets(m.Proto) }
func (m *BroadcastProtocol) Decode(r *gnet.Reader) error {
	m.Proto = r.Octets()
	return r.Err()
}

type PublicChat struct {
	Channel    uint8
	Emotion    uint8
	SrcVip     uint8
	Roleid     int64
	UclientSid uint32
	Msg        []byte
	Data       []byte
}

func (m *PublicChat) Encode(w *gnet.Writer) {
	w.U8(m.Channel)
	w.U8(m.Emotion)
	w.U8(m.SrcVip)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.Octets(m.Msg)
	w.Octets(m.Data)
}

func (m *PublicChat) Decode(r *gnet.Reader) error {
	m.Channel = r.U8()
	m.Emotion = r.U8()
	m.SrcVip = r.U8()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Msg = r.Octets()
	m.Data = r.Octets()
	return r.Err()
}

type PublicChatRe struct {
	Retcode int32
	Roleid  int64
	Channel uint8
}

func (m *PublicChatRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U8(m.Channel)
}

func (m *PublicChatRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.Channel = r.U8()
	return r.Err()
}

type PrivateChat struct {
	Emotion   uint8
	SrcVip    uint8
	SrcName   []byte
	SrcRoleid int64
	DstName   []byte
	DstRoleid int64
	Msg       []byte
	Data      []byte
}

func (m *PrivateChat) Encode(w *gnet.Writer) {
	w.U8(m.Emotion)
	w.U8(m.SrcVip)
	w.Octets(m.SrcName)
	w.I64(m.SrcRoleid)
	w.Octets(m.DstName)
	w.I64(m.DstRoleid)
	w.Octets(m.Msg)
	w.Octets(m.Data)
}

func (m *PrivateChat) Decode(r *gnet.Reader) error {
	m.Emotion = r.U8()
	m.SrcVip = r.U8()
	m.SrcName = r.Octets()
	m.SrcRoleid = r.I64()
	m.DstName = r.Octets()
	m.DstRoleid = r.I64()
	m.Msg = r.Octets()
	m.Data = r.Octets()
	return r.Err()
}

type WorldChat struct {
	Channel uint8
	Emotion uint8
	SrcVip  uint8
	Roleid  int64
	Name    []byte
	Msg     []byte
	Data    []byte
}

func (m *WorldChat) Encode(w *gnet.Writer) {
	w.U8(m.Channel)
	w.U8(m.Emotion)
	w.U8(m.SrcVip)
	w.I64(m.Roleid)
	w.Octets(m.Name)
	w.Octets(m.Msg)
	w.Octets(m.Data)
}

func (m *WorldChat) Decode(r *gnet.Reader) error {
	m.Channel = r.U8()
	m.Emotion = r.U8()
	m.SrcVip = r.U8()
	m.Roleid = r.I64()
	m.Name = r.Octets()
	m.Msg = r.Octets()
	m.Data = r.Octets()
	return r.Err()
}

type ChatMessage struct {
	Channel   uint8
	Emotion   uint8
	SrcVip    uint8
	SrcRoleid int64
	Msg       []byte
	Data      []byte
}

func (m *ChatMessage) Encode(w *gnet.Writer) {
	w.U8(m.Channel)
	w.U8(m.Emotion)
	w.U8(m.SrcVip)
	w.I64(m.SrcRoleid)
	w.Octets(m.Msg)
	w.Octets(m.Data)
}

func (m *ChatMessage) Decode(r *gnet.Reader) error {
	m.Channel = r.U8()
	m.Emotion = r.U8()
	m.SrcVip = r.U8()
	m.SrcRoleid = r.I64()
	m.Msg = r.Octets()
	m.Data = r.Octets()
	return r.Err()
}

type ChatMultiCast struct {
	Playerlist []Player
	Channel    uint8
	Emotion    uint8
	SrcVip     uint8
	SrcRoleid  int64
	Msg        []byte
	Data       []byte
}

func (m *ChatMultiCast) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.Playerlist)))
	for i := range m.Playerlist {
		m.Playerlist[i].Encode(w)
	}
	w.U8(m.Channel)
	w.U8(m.Emotion)
	w.U8(m.SrcVip)
	w.I64(m.SrcRoleid)
	w.Octets(m.Msg)
	w.Octets(m.Data)
}

func (m *ChatMultiCast) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Playerlist = make([]Player, n)
	for i := range m.Playerlist {
		if err := m.Playerlist[i].Decode(r); err != nil {
			return err
		}
	}
	m.Channel = r.U8()
	m.Emotion = r.U8()
	m.SrcVip = r.U8()
	m.SrcRoleid = r.I64()
	m.Msg = r.Octets()
	m.Data = r.Octets()
	return r.Err()
}

type ChatSingleCast struct {
	Channel       uint8
	Emotion       uint8
	SrcVip        uint8
	SrcRoleid     int64
	DstRoleid     int64
	DstUclientSid uint32
	Msg           []byte
	Data          []byte
}

func (m *ChatSingleCast) Encode(w *gnet.Writer) {
	w.U8(m.Channel)
	w.U8(m.Emotion)
	w.U8(m.SrcVip)
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.DstUclientSid)
	w.Octets(m.Msg)
	w.Octets(m.Data)
}

func (m *ChatSingleCast) Decode(r *gnet.Reader) error {
	m.Channel = r.U8()
	m.Emotion = r.U8()
	m.SrcVip = r.U8()
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.DstUclientSid = r.U32()
	m.Msg = r.Octets()
	m.Data = r.Octets()
	return r.Err()
}

type AnnounceForbidInfo struct {
	AccountID  []byte
	UclientSid uint32
	Forbid     RoleForbid
	Disconnect int8
}

func (m *AnnounceForbidInfo) Encode(w *gnet.Writer) {
	w.Octets(m.AccountID)
	w.U32(m.UclientSid)
	m.Forbid.Encode(w)
	w.U8(uint8(m.Disconnect))
}

func (m *AnnounceForbidInfo) Decode(r *gnet.Reader) error {
	m.AccountID = r.Octets()
	m.UclientSid = r.U32()
	if err := m.Forbid.Decode(r); err != nil {
		return err
	}
	m.Disconnect = int8(r.U8())
	return r.Err()
}

type PlayerStatusNotify struct {
	Accountid  []byte
	Roleid     int64
	UclientSid uint32
	Flag       uint32
	Forbidchat RoleForbid
}

func (m *PlayerStatusNotify) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.Flag)
	m.Forbidchat.Encode(w)
}

func (m *PlayerStatusNotify) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Flag = r.U32()
	if err := m.Forbidchat.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type GetLineShopOrderID struct {
	Accountid []byte
	Roleid    int64
	GameID    int32
	ChannelID int32
	ClusterID int32
	GoodsID   []byte
}

func (m *GetLineShopOrderID) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.I32(m.GameID)
	w.I32(m.ChannelID)
	w.I32(m.ClusterID)
	w.Octets(m.GoodsID)
}

func (m *GetLineShopOrderID) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.GameID = r.I32()
	m.ChannelID = r.I32()
	m.ClusterID = r.I32()
	m.GoodsID = r.Octets()
	return r.Err()
}

type LineShopOrderIDReq = GetLineShopOrderID

type LineShopOrderIDRes struct {
	Retcode int32
	OrderID []byte
}

func (m *LineShopOrderIDRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.Octets(m.OrderID)
}

func (m *LineShopOrderIDRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.OrderID = r.Octets()
	return r.Err()
}

type GetLineShopOrderIDRe struct {
	Retcode   int32
	Accountid []byte
	Roleid    int64
	GoodsID   []byte
	OrderID   []byte
}

func (m *GetLineShopOrderIDRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.Octets(m.GoodsID)
	w.Octets(m.OrderID)
}

func (m *GetLineShopOrderIDRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.GoodsID = r.Octets()
	m.OrderID = r.Octets()
	return r.Err()
}
