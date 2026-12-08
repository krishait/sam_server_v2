// Guild activity protocols (ctrl/league_activity.go), field order from the
// original ctrl DWARF (ctrl_spec.json, 2026-12-08).
package uproto

import "samnet/internal/gnet"

const (
	TypeGLeagueModifyTaskCounter uint32 = 968  // GS -> ctrl, original Handle is a no-op
	TypeSetLeagueActivity        uint32 = 978  // client -> ctrl
	TypeSetLeagueActivityRe      uint32 = 979  // ctrl -> client
	TypeGetLeagueWarMapList      uint32 = 986  // client -> ctrl
	TypeGetLeagueWarMapListRe    uint32 = 987  // ctrl -> client
	TypeGActiveLeagueWarMap      uint32 = 988  // GS -> ctrl
	TypeGLeagueBossStatus        uint32 = 2014 // GS -> ctrl
	TypeGLeagueFreeWarScore      uint32 = 2015 // GS -> ctrl
)

func init() {
	for _, p := range []ProtoInfo{
		{ID: TypeGLeagueModifyTaskCounter, Name: "GLeagueModifyTaskCounter", Kind: "protocol"},
		{ID: TypeSetLeagueActivity, Name: "SetLeagueActivity", Kind: "protocol"},
		{ID: TypeSetLeagueActivityRe, Name: "SetLeagueActivity_Re", Kind: "protocol"},
		{ID: TypeGetLeagueWarMapList, Name: "GetLeagueWarMapList", Kind: "protocol"},
		{ID: TypeGetLeagueWarMapListRe, Name: "GetLeagueWarMapList_Re", Kind: "protocol"},
		{ID: TypeGActiveLeagueWarMap, Name: "GActiveLeagueWarMap", Kind: "protocol"},
		{ID: TypeGLeagueBossStatus, Name: "GLeagueBossStatus", Kind: "protocol"},
		{ID: TypeGLeagueFreeWarScore, Name: "GLeagueFreeWarScore", Kind: "protocol"},
	} {
		if _, exists := Registry[p.ID]; !exists {
			Registry[p.ID] = p
		}
	}
}

// SetLeagueActivity (978)
type SetLeagueActivity struct {
	Roleid       int64
	UclientSid   uint32
	ActivityType uint8
	LineID       uint32
	MapID        uint32
}

func (m *SetLeagueActivity) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.ActivityType)
	w.U32(m.LineID)
	w.U32(m.MapID)
}

func (m *SetLeagueActivity) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.ActivityType = r.U8()
	m.LineID = r.U32()
	m.MapID = r.U32()
	return r.Err()
}

// SetLeagueActivityRe (979)
type SetLeagueActivityRe struct {
	Retcode      int32
	Roleid       int64
	UclientSid   uint32
	ActivityType uint8
}

func (m *SetLeagueActivityRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.ActivityType)
}

func (m *SetLeagueActivityRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.ActivityType = r.U8()
	return r.Err()
}

// GetLeagueWarMapList (986)
type GetLeagueWarMapList struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetLeagueWarMapList) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetLeagueWarMapList) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

// GetLeagueWarMapListRe (987)
type GetLeagueWarMapListRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	MapsTid    []int32
}

func (m *GetLeagueWarMapListRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.MapsTid)))
	for _, v := range m.MapsTid {
		w.I32(v)
	}
}

func (m *GetLeagueWarMapListRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() == nil && int(n) <= r.Remaining()/4 {
		m.MapsTid = make([]int32, n)
		for i := range m.MapsTid {
			m.MapsTid[i] = r.I32()
		}
	}
	return r.Err()
}

// GActiveLeagueWarMap (988)
type GActiveLeagueWarMap struct {
	WorldTid int32
	Active   uint8
}

func (m *GActiveLeagueWarMap) Encode(w *gnet.Writer) {
	w.I32(m.WorldTid)
	w.U8(m.Active)
}

func (m *GActiveLeagueWarMap) Decode(r *gnet.Reader) error {
	m.WorldTid = r.I32()
	m.Active = r.U8()
	return r.Err()
}

// GLeagueBossStatus (2014)
type GLeagueBossStatus struct {
	LeagueID   int64
	Roleid     int64
	BossStatus uint8
	LineID     int32
	MapTid     int32
	BossTid    int32
	PosX       float32
	PosY       float32
	PosZ       float32
	NpcTid     int32
}

func (m *GLeagueBossStatus) Encode(w *gnet.Writer) {
	w.I64(m.LeagueID)
	w.I64(m.Roleid)
	w.U8(m.BossStatus)
	w.I32(m.LineID)
	w.I32(m.MapTid)
	w.I32(m.BossTid)
	w.F32(m.PosX)
	w.F32(m.PosY)
	w.F32(m.PosZ)
	w.I32(m.NpcTid)
}

func (m *GLeagueBossStatus) Decode(r *gnet.Reader) error {
	m.LeagueID = r.I64()
	m.Roleid = r.I64()
	m.BossStatus = r.U8()
	m.LineID = r.I32()
	m.MapTid = r.I32()
	m.BossTid = r.I32()
	m.PosX = r.F32()
	m.PosY = r.F32()
	m.PosZ = r.F32()
	m.NpcTid = r.I32()
	return r.Err()
}

// LeagueFreeWarScore is one entry of GLeagueFreeWarScore.
type LeagueFreeWarScore struct {
	LeagueID int64
	Score    int32
}

// GLeagueFreeWarScore (2015)
type GLeagueFreeWarScore struct {
	LeagueScores []LeagueFreeWarScore
}

func (m *GLeagueFreeWarScore) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.LeagueScores)))
	for _, v := range m.LeagueScores {
		w.I64(v.LeagueID)
		w.I32(v.Score)
	}
}

func (m *GLeagueFreeWarScore) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() == nil && int(n) <= r.Remaining()/12 {
		m.LeagueScores = make([]LeagueFreeWarScore, n)
		for i := range m.LeagueScores {
			m.LeagueScores[i].LeagueID = r.I64()
			m.LeagueScores[i].Score = r.I32()
		}
	}
	return r.Err()
}
