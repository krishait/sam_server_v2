package ctrl

import (
	"bytes"
	"log"
	"sort"
	"sync"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// Tower (Endless illusion / HundredTower) first-clear records, ported from the
// original ctrl `UENET::TowerManager`:
//
//   - On DB connect the whole table is loaded with DBGetTowerInfo (1134); records
//     with layer 1..500 and difficulty 0/1 are cached as maps[diff][layer].
//   - GS asks for a layer's record with CommonCommand cmd 21 (g2c_req_tower:
//     p1_64=roleid, p2_64=diff, p1=layer, p2=opaque) and gets CommonCommand
//     cmd 23 back on the role's line with data = roleid i64, gender u8, prof u8,
//     name octets, pass_time i32, diff u8 (zeros when the layer has no record).
//   - GS reports a clear with CommonCommand cmd 22 (g2c_update_tower:
//     p1_64=roleid, p2_64=diff, p1=layer, p2=pass_time). A new layer, or a faster
//     pass_time than the cached one, replaces the record and is saved with
//     DBPutTowerData (1135). Gender/prof/name come from the online role.
//   - Rename / profession change rewrite the cached records of that role.
const (
	towerMaxLayer     int32 = 500
	towerDiffCount          = 2
	commonCmdReqTower int32 = 21
	commonCmdUpdTower int32 = 22
	commonCmdTowerRe  int32 = 23
)

// TowerManager caches the tower first-clear records.
type TowerManager struct {
	srv *Server

	mu     sync.RWMutex
	layers [towerDiffCount]map[int32]uproto.TowerData
	loaded bool
}

func newTowerManager(srv *Server) *TowerManager {
	m := &TowerManager{srv: srv}
	for i := range m.layers {
		m.layers[i] = make(map[int32]uproto.TowerData)
	}
	return m
}

func towerArgsValid(diff uint8, layer int32) bool {
	return layer > 0 && layer <= towerMaxLayer && int(diff) < towerDiffCount
}

func cloneTowerData(td uproto.TowerData) uproto.TowerData {
	td.RoleName = bytes.Clone(td.RoleName)
	return td
}

// LoadFromDB fetches all records (original TowerManager::Init + Load). Existing
// cache entries win, like std::map::insert in the original.
func (m *TowerManager) LoadFromDB() {
	if m == nil || m.srv == nil || m.srv.db == nil {
		return
	}
	resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBGetTowerInfo, &uproto.DBGetTowerInfoReq{}, 10*time.Second)
	if err != nil {
		log.Printf("ctrl[tower] DBGetTowerInfo failed: %v", err)
		return
	}
	var res uproto.DBGetTowerInfoRes
	if err := decodeProto(resBytes, &res); err != nil {
		log.Printf("ctrl[tower] DBGetTowerInfo decode: %v", err)
		return
	}
	if res.Retcode != uproto.ErrSuccess {
		log.Printf("ctrl[tower] DBGetTowerInfo retcode=%d", res.Retcode)
		return
	}
	m.Load(res.Info)
}

// Load puts DB records into the cache.
func (m *TowerManager) Load(list []uproto.TowerData) {
	m.mu.Lock()
	for _, td := range list {
		if !towerArgsValid(td.Diffcult, td.Layer) {
			continue
		}
		if _, ok := m.layers[td.Diffcult][td.Layer]; ok {
			continue
		}
		m.layers[td.Diffcult][td.Layer] = cloneTowerData(td)
	}
	m.loaded = true
	n0, n1 := len(m.layers[0]), len(m.layers[1])
	m.mu.Unlock()
	log.Printf("ctrl[tower] loaded records normal=%d hard=%d", n0, n1)
}

// Get returns the cached record of a layer.
func (m *TowerManager) Get(diff uint8, layer int32) (uproto.TowerData, bool) {
	if m == nil || !towerArgsValid(diff, layer) {
		return uproto.TowerData{}, false
	}
	m.mu.RLock()
	td, ok := m.layers[diff][layer]
	m.mu.RUnlock()
	if ok {
		td = cloneTowerData(td)
	}
	return td, ok
}

// encodeTowerRecord builds the CommonCommand 23 data block (original SendData).
func encodeTowerRecord(td uproto.TowerData, diff uint8) []byte {
	w := gnet.NewWriter(64)
	w.I64(td.Roleid)
	w.U8(td.Gender)
	w.U8(td.Prof)
	w.Octets(td.RoleName)
	w.I32(td.PassTime)
	w.U8(diff)
	return w.Bytes()
}

// SendData answers g2c_req_tower: the record of (diff, layer) goes to the GS
// line of the online role as CommonCommand 23.
func (m *TowerManager) SendData(roleID int64, diff uint8, layer, p2 int32) {
	if m == nil || !towerArgsValid(diff, layer) {
		return
	}
	online, ok := m.srv.roles.GetOnline(roleID)
	if !ok || online.LineID <= 0 {
		return
	}
	td, _ := m.Get(diff, layer)
	m.srv.lines.SendProtoToLine(online.LineID, uproto.TypeCommonCommand, &uproto.CommonCommand{
		Cmd:   commonCmdTowerRe,
		P1_64: roleID,
		P2_64: 0,
		P1:    layer,
		P2:    p2,
		Data:  encodeTowerRecord(td, diff),
	})
}

// UpdateShotTime handles g2c_update_tower. Returns true when the record changed.
func (m *TowerManager) UpdateShotTime(diff uint8, layer int32, roleID int64, gender, prof uint8, name []byte, passTime int32) bool {
	if m == nil || !towerArgsValid(diff, layer) || roleID <= 0 || passTime <= 0 {
		return false
	}
	m.mu.Lock()
	cur, ok := m.layers[diff][layer]
	if ok && cur.PassTime <= passTime {
		m.mu.Unlock()
		return false
	}
	td := uproto.TowerData{
		Layer:    layer,
		Roleid:   roleID,
		Gender:   gender,
		Prof:     prof,
		RoleName: bytes.Clone(name),
		PassTime: passTime,
		Diffcult: diff,
	}
	if ok {
		// Original only overwrites these fields and keeps the reserved ones.
		td.Reserved0, td.Reserved1, td.Reserved2, td.Reserved3 = cur.Reserved0, cur.Reserved1, cur.Reserved2, cur.Reserved3
	}
	m.layers[diff][layer] = td
	m.mu.Unlock()
	m.put(td)
	return true
}

func (m *TowerManager) put(td uproto.TowerData) {
	if m.srv == nil || m.srv.db == nil || !m.srv.db.Connected() {
		log.Printf("ctrl[tower] DBPutTowerData layer=%d diff=%d role=%d not saved: db not connected", td.Layer, td.Diffcult, td.Roleid)
		return
	}
	go func(td uproto.TowerData) {
		resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBPutTowerData, &uproto.DBPutTowerDataReq{Data: td}, 10*time.Second)
		if err != nil {
			log.Printf("ctrl[tower] DBPutTowerData layer=%d diff=%d: %v", td.Layer, td.Diffcult, err)
			return
		}
		var res uproto.DBPutTowerDataRes
		if decodeProto(resBytes, &res) == nil && res.Retcode != uproto.ErrSuccess {
			log.Printf("ctrl[tower] DBPutTowerData layer=%d diff=%d retcode=%d", td.Layer, td.Diffcult, res.Retcode)
		}
	}(cloneTowerData(td))
}

// OnRoleChanged rewrites name/prof of the role's cached records (original
// OnRenameRole / OnSwitchProf). Pass nil name or prof<0 to keep a field.
func (m *TowerManager) OnRoleChanged(roleID int64, name []byte, prof int) {
	if m == nil || roleID <= 0 {
		return
	}
	var changed []uproto.TowerData
	m.mu.Lock()
	for d := range m.layers {
		for layer, td := range m.layers[d] {
			if td.Roleid != roleID {
				continue
			}
			upd := false
			if name != nil && !bytes.Equal(td.RoleName, name) {
				td.RoleName = bytes.Clone(name)
				upd = true
			}
			if prof >= 0 && td.Prof != uint8(prof) {
				td.Prof = uint8(prof)
				upd = true
			}
			if upd {
				m.layers[d][layer] = td
				changed = append(changed, td)
			}
		}
	}
	m.mu.Unlock()
	for _, td := range changed {
		m.put(td)
	}
}

// HandleCommonCommand processes GS CommonCommand 21/22. Returns false for other commands.
func (m *TowerManager) HandleCommonCommand(msg *uproto.CommonCommand) bool {
	if m == nil || msg == nil {
		return false
	}
	switch msg.Cmd {
	case commonCmdReqTower:
		m.SendData(msg.P1_64, uint8(msg.P2_64), msg.P1, msg.P2)
		return true
	case commonCmdUpdTower:
		online, ok := m.srv.roles.GetOnline(msg.P1_64)
		if !ok {
			return true
		}
		m.UpdateShotTime(uint8(msg.P2_64), msg.P1, msg.P1_64, online.Gender, online.Prof, online.Name, msg.P2)
		return true
	}
	return false
}

// TowerRecordView is one record in the admin view.
type TowerRecordView struct {
	Diff     uint8  `json:"diff"`
	Layer    int32  `json:"layer"`
	RoleID   int64  `json:"roleid"`
	Name     string `json:"name"`
	Gender   uint8  `json:"gender"`
	Prof     uint8  `json:"prof"`
	PassTime int32  `json:"pass_time"`
}

// Snapshot returns all cached records sorted by difficulty and layer.
func (m *TowerManager) Snapshot() []TowerRecordView {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	out := make([]TowerRecordView, 0, len(m.layers[0])+len(m.layers[1]))
	for d := range m.layers {
		for _, td := range m.layers[d] {
			out = append(out, TowerRecordView{
				Diff: uint8(d), Layer: td.Layer, RoleID: td.Roleid, Name: uproto.DecodeUTF16LE(td.RoleName),
				Gender: td.Gender, Prof: td.Prof, PassTime: td.PassTime,
			})
		}
	}
	m.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Diff != out[j].Diff {
			return out[i].Diff < out[j].Diff
		}
		return out[i].Layer < out[j].Layer
	})
	return out
}

// Count returns the number of cached records.
func (m *TowerManager) Count() int {
	if m == nil {
		return 0
	}
	m.mu.RLock()
	n := len(m.layers[0]) + len(m.layers[1])
	m.mu.RUnlock()
	return n
}
