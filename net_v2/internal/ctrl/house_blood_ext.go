package ctrl

import (
	"encoding/binary"
	"log"
	"sort"
	"sync"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// HouseManager is the DB-backed part of the original ctrl HomeManager
// (2026-12-06): houses are loaded with DBHouseInfoGet when the DB link comes
// up, synced to the home GS line (line 1, original LineRegister ->
// HomeManager::SetHomeLineID when id == 1) as SyncHouseInfo per home world
// 55..60 (houses 0..519), and GHouseInfoGet from GS is answered from the cache.
//
// Not ported (needs the home templates from data_base, i.e. gamedata, and DB
// RPCs the Go db does not have yet): home instance enter/close (CommonCommand
// 7/8/9 -> InstanceManager::EnterHome), auctions, decoration, maids, visitor
// messages, gift bags, mines, livable top. 2026-12-07: Tid / HouseType in
// GHouseInfoGet_Re and the home instance enter/close are in home_instance.go.
type HouseManager struct {
	srv        *Server
	mu         sync.Mutex
	houses     map[houseKey]uproto.HouseInfo
	loaded     bool
	syncedPeer *PeerConn
	extra      *homeExtra // home_manager.go
}

type houseKey struct{ world, id int32 }

const (
	homeLineID         int32 = 1
	homeWorldFirst     int32 = 55
	homeWorldLast      int32 = 60
	homeHousesPerWorld int32 = 520 // original loop 0..0x207
	homeHousesQueryMax int32 = 16  // GHouseInfoGet is_get_all: houses 0..15 per world
)

func newHouseManager(s *Server) *HouseManager {
	return &HouseManager{srv: s, houses: make(map[houseKey]uproto.HouseInfo)}
}

// LoadFromDB is HomeManager::OnDBConnect + InitHouseInfo (cache part).
func (m *HouseManager) LoadFromDB() {
	s := m.srv
	if s.db == nil {
		return
	}
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBHouseInfoGet, &uproto.DBHouseInfoGetReq{}, 20*time.Second)
	if err != nil {
		log.Printf("ctrl[house] DBHouseInfoGet: %v", err)
		return
	}
	var res uproto.DBHouseInfoGetRes
	if err := decodeProto(resBytes, &res); err != nil || (res.Retcode != uproto.ErrSuccess && res.Retcode != uproto.ErrDBNotFound) {
		log.Printf("ctrl[house] DBHouseInfoGet retcode=%d err=%v", res.Retcode, err)
		return
	}
	// world_id_and_size: int32 count, then (int32 world, int32 houses) pairs in
	// the same order as house_info_vector.
	r := gnet.NewReader(res.WorldIdAndSize)
	n := r.I32()
	houses := make(map[houseKey]uproto.HouseInfo, len(res.HouseInfoVector))
	idx := 0
	for i := int32(0); i < n && r.Err() == nil; i++ {
		world := r.I32()
		cnt := r.I32()
		for j := int32(0); j < cnt && idx < len(res.HouseInfoVector); j++ {
			hi := res.HouseInfoVector[idx]
			houses[houseKey{world, hi.Id}] = hi
			idx++
		}
	}
	m.mu.Lock()
	m.houses = houses
	m.loaded = true
	m.syncedPeer = nil
	m.mu.Unlock()
	log.Printf("ctrl[house] loaded %d houses", len(houses))
	m.EnsureSynced()
	m.srv.homeOnLoaded() // home_manager.go: heartbeat, new worlds, open world list
}

// EnsureSynced sends SyncHouseInfo to the home line once per connection.
func (m *HouseManager) EnsureSynced() {
	if m == nil {
		return
	}
	peer := m.srv.lines.PeerForLine(homeLineID)
	m.mu.Lock()
	if !m.loaded || peer == nil || peer == m.syncedPeer {
		m.mu.Unlock()
		return
	}
	m.syncedPeer = peer
	var msgs []*uproto.SyncHouseInfo
	for world := homeWorldFirst; world <= homeWorldLast; world++ {
		msg := &uproto.SyncHouseInfo{}
		for id := int32(0); id < homeHousesPerWorld; id++ {
			if hi, ok := m.houses[houseKey{world, id}]; ok {
				msg.HouseInfoVector = append(msg.HouseInfoVector, hi)
			}
		}
		if len(msg.HouseInfoVector) == 0 {
			continue
		}
		var hdr [8]byte
		binary.BigEndian.PutUint32(hdr[0:4], uint32(world))
		binary.BigEndian.PutUint32(hdr[4:8], uint32(len(msg.HouseInfoVector)))
		msg.WorldIdAndSize = hdr[:]
		msgs = append(msgs, msg)
	}
	m.mu.Unlock()
	for _, msg := range msgs {
		_ = peer.SendProto(uproto.TypeSyncHouseInfo, msg)
	}
}

// appendHouse adds one house; Tid / HouseType come from HOME_CONFIG
// (home_instance.go). False when the house has no config (retcode 485).
func (m *HouseManager) appendHouse(re *uproto.GHouseInfoGetRe, world int32, hi *uproto.HouseInfo) bool {
	cfg, ok := m.srv.homeConfig(hi.Id)
	if !ok {
		re.Retcode = homeRetNoConfig
		return false
	}
	if cfg.houseType < 0 { // no data_base.bytes
		cfg.houseType = hi.HomeType
	}
	re.WorldId = append(re.WorldId, world)
	re.HouseId = append(re.HouseId, hi.Id)
	re.HouseStatu = append(re.HouseStatu, int32(hi.Statu))
	re.Price = append(re.Price, hi.Price)
	re.OwnerName = append(re.OwnerName, hi.OwnerName)
	re.Tid = append(re.Tid, uint32(cfg.tid))
	re.HouseType = append(re.HouseType, cfg.houseType)
	re.OwnerId = append(re.OwnerId, hi.OwnerId)
	re.AuctionOverTime = append(re.AuctionOverTime, hi.AuctionOverTime)
	re.Size++
	return true
}

// HandleGHouseInfoGet is GHouseInfoGet::Handle (GetRe from the house cache).
func (m *HouseManager) HandleGHouseInfoGet(p *PeerConn, body []byte) {
	var msg uproto.GHouseInfoGet
	if err := decodeProto(body, &msg); err != nil {
		return
	}
	re := &uproto.GHouseInfoGetRe{Roleid: msg.Roleid, IsGetAll: msg.IsGetAll}
	m.mu.Lock()
	if msg.IsGetAll != 0 {
	all:
		for world := homeWorldFirst; world <= homeWorldLast; world++ {
			for id := int32(0); id < homeHousesQueryMax; id++ {
				if hi, ok := m.houses[houseKey{world, id}]; ok && !m.appendHouse(re, world, &hi) {
					break all
				}
			}
		}
	} else if hi, ok := m.houses[houseKey{msg.WorldId, msg.HouseId}]; ok {
		m.appendHouse(re, msg.WorldId, &hi)
	}
	m.mu.Unlock()
	if p != nil {
		_ = p.SendProto(uproto.TypeGHouseInfoGetRe, re)
	}
}

// HouseView is a read-only row for the admin panel.
type HouseView struct {
	World     int32  `json:"world"`
	ID        int32  `json:"id"`
	Status    uint8  `json:"status"`
	OwnerID   int64  `json:"owner_id"`
	OwnerName string `json:"owner_name"`
	Price     int32  `json:"price"`
	HomeType  int32  `json:"home_type"`
}

// Snapshot returns the cached houses sorted by world and id.
func (m *HouseManager) Snapshot() []HouseView {
	m.mu.Lock()
	out := make([]HouseView, 0, len(m.houses))
	for k, hi := range m.houses {
		out = append(out, HouseView{World: k.world, ID: k.id, Status: hi.Statu, OwnerID: hi.OwnerId,
			OwnerName: uproto.DecodeUTF16LE(hi.OwnerName), Price: hi.Price, HomeType: hi.HomeType})
	}
	m.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].World != out[j].World {
			return out[i].World < out[j].World
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Count returns the number of cached houses.
func (m *HouseManager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.houses)
}

// BloodManager keeps the DB part of the original BloodManager: the defender
// list (top players of the PvP ladder top) loaded with DBGetInfoForBlood when
// the DB link comes up (original OnDBConnect -> GetInfoForBlood(true)).
// The blood queue / battle itself (BloodInstance: temp teams, wait teams,
// PlatformCreateInstance with defenders) needs the blood instance templates
// from data_base (LoadTemplate) and is not ported yet.
type BloodManager struct {
	srv       *Server
	mu        sync.Mutex
	defenders []uproto.InfoForPVPLadder
	loadedAt  time.Time
}

func newBloodManager(s *Server) *BloodManager { return &BloodManager{srv: s} }

// LoadFromDB is BloodManager::GetInfoForBlood + SetDefender.
func (m *BloodManager) LoadFromDB() {
	s := m.srv
	if s.db == nil {
		return
	}
	resBytes, err := s.db.CallRPCSync(uproto.TypeDBGetInfoForBlood, &uproto.DBGetInfoForBloodReq{
		Topid: pvpLadderTopID, OnDbconnect: true,
	}, 20*time.Second)
	if err != nil {
		log.Printf("ctrl[blood] DBGetInfoForBlood: %v", err)
		return
	}
	var res uproto.DBGetInfoForBloodRes
	if decodeProto(resBytes, &res) != nil {
		return
	}
	m.mu.Lock()
	if res.Retcode == uproto.ErrSuccess {
		m.defenders = res.Infos
	} else {
		m.defenders = nil // original SetDefenderWithoutDB (no ladder top yet)
	}
	m.loadedAt = time.Now()
	m.mu.Unlock()
}

// Defenders returns a copy of the defender list.
func (m *BloodManager) Defenders() []uproto.InfoForPVPLadder {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]uproto.InfoForPVPLadder(nil), m.defenders...)
}
