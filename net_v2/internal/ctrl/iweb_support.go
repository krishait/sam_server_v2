package ctrl

// What the IWEB port (internal/admin/iweb.go) needs from ctrl: the item table
// from data_base.bytes (which bag an item goes to and its stack size, as the
// original IWEBManager::LoadTemplate builds it), account bans, the new-mail
// notice and line info.

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"samnet/internal/uproto"
)

// ItemInfo is what a mail attachment needs to know about an item template.
type ItemInfo struct {
	Location int32 // 0 normal bag, 1 equipment bag, 2 servant bag
	PileMax  int32 // stack size; 0 when data_base has none (as in the original)
}

// ItemTable maps item template ids to bag and stack size.
type ItemTable map[int32]ItemInfo

// Data types of data_base.bytes, numbered like the sections of the file
// (helper::getlocation and itemdataman::get_item_pile_limit in the legacy binaries).
var (
	itemLocation = map[int]int32{51: 1, 60: 1, 76: 1, 129: 1, 150: 1, 75: 2, 156: 2}
	// Byte offset of pile_num_max inside the record of each item essence type.
	itemPileOffset = map[int]int{
		51:  0xf0,
		56:  0x20,
		57:  0x318,
		58:  0x6c,
		59:  0x1ac,
		60:  0xe0,
		61:  0x1c,
		62:  0x18,
		63:  0x60,
		75:  0x1c,
		76:  0x1c,
		77:  0x1c,
		99:  0x50,
		129: 0x64,
		137: 0x94,
		150: 0x4c,
		156: 0x50,
	}
	// Item types are looked up first, so a config record with the same id does not win.
	itemTypesFirst = []int{51, 60, 62, 63, 75, 76, 77, 129, 150, 156, 56, 57, 58, 59, 61, 99, 137}
)

// LoadItemTable reads data_base.bytes: 8 byte header, then one section per data
// type: count, record size, count x (id u32, len u16), blob size, zlib records.
func LoadItemTable(path string) (ItemTable, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	type rec struct {
		id   uint32
		data []byte
	}
	sections := map[int][]rec{}
	o, dt := 8, 1
	for o+8 <= len(b) {
		n := int(binary.LittleEndian.Uint32(b[o:]))
		if n > 200000 || o+8+6*n+4 > len(b) {
			break
		}
		o += 8
		if n > 0 {
			idx := o
			o += 6 * n
			blob := int(binary.LittleEndian.Uint32(b[o:]))
			o += 4
			if o+blob > len(b) {
				return nil, fmt.Errorf("data_base: section %d cut off", dt)
			}
			p := o
			list := make([]rec, 0, n)
			for i := 0; i < n; i++ {
				id := binary.LittleEndian.Uint32(b[idx+6*i:])
				l := int(binary.LittleEndian.Uint16(b[idx+6*i+4:]))
				if p+l > o+blob {
					return nil, fmt.Errorf("data_base: record %d of section %d cut off", id, dt)
				}
				list = append(list, rec{id, b[p : p+l]})
				p += l
			}
			sections[dt] = list
			o += blob
		}
		dt++
	}
	if len(sections) == 0 {
		return nil, errors.New("data_base: no sections")
	}
	t := ItemTable{}
	for _, typ := range itemTypesFirst {
		off, hasPile := itemPileOffset[typ]
		for _, r := range sections[typ] {
			id := int32(r.id)
			if _, dup := t[id]; dup {
				continue
			}
			info := ItemInfo{Location: itemLocation[typ]}
			if hasPile {
				if raw, err := inflate(r.data); err == nil && off+4 <= len(raw) {
					info.PileMax = int32(binary.LittleEndian.Uint32(raw[off:]))
				}
			}
			t[id] = info
		}
	}
	return t, nil
}

func inflate(b []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

// MailItem builds a mail attachment the way GMMailCallback::ConstructMail does.
// ok is false when the item is not in data_base.
func (t ItemTable) MailItem(id, count int32) (uproto.RoleItem, bool) {
	info, ok := t[id]
	if !ok {
		return uproto.RoleItem{}, false
	}
	return uproto.RoleItem{
		Id:         id,
		Location:   info.Location,
		Pos:        0,
		TotalCount: count,
		MaxCount:   info.PileMax,
		Proctype:   0x20000010,
	}, true
}

// --- account bans (IWEB AddForbidAccount) ---

type accountForbids struct {
	mu   sync.RWMutex
	byID map[string][]uproto.RoleForbid
}

func (s *Server) accForbids() *accountForbids {
	s.accForbidOnce.Do(func() { s.accForbid = &accountForbids{byID: map[string][]uproto.RoleForbid{}} })
	return s.accForbid
}

// SetAccountForbid replaces ctrl's copy of an account's bans (login 100, trade 102).
func (s *Server) SetAccountForbid(accountID string, list []uproto.RoleForbid) {
	af := s.accForbids()
	af.mu.Lock()
	if len(list) == 0 {
		delete(af.byID, accountID)
	} else {
		af.byID[accountID] = append([]uproto.RoleForbid(nil), list...)
	}
	af.mu.Unlock()
}

func (s *Server) accountForbidList(accountID []byte) []uproto.RoleForbid {
	if len(accountID) == 0 {
		return nil
	}
	af := s.accForbids()
	af.mu.RLock()
	defer af.mu.RUnlock()
	return af.byID[string(accountID)]
}

// AdminApplyAccountForbid stores the account's bans in ctrl and disconnects
// its player in game when a login ban is active.
func (s *Server) AdminApplyAccountForbid(accountID string, list []uproto.RoleForbid) {
	s.SetAccountForbid(accountID, list)
	f, banned := activeForbid(list, ForbidLogin, time.Now().Unix())
	if !banned {
		return
	}
	for _, o := range s.roles.AllOnline() {
		if string(o.AccountID) != accountID {
			continue
		}
		s.gates.SendProtoToGate(o.GateSID, uproto.TypeAnnounceForbidInfo, &uproto.AnnounceForbidInfo{
			AccountID:  o.AccountID,
			UclientSid: o.UclientSid,
			Forbid:     f,
			Disconnect: 1,
		})
	}
}

// --- mail notice, lines, info ---

// NotifyNewMail tells an online player that a mail arrived.
func (s *Server) NotifyNewMail(roleID int64, mailID uint16) {
	o, ok := s.roles.GetOnline(roleID)
	if !ok || o.GateSID == 0 {
		return
	}
	if s.postOffice != nil {
		go s.postOffice.announceUnreadToGate(o.GateSID, o.RoleID, o.UclientSid)
		return
	}
	_ = s.gates.SendProtoToGate(o.GateSID, uproto.TypeAnnounceNewMail, &uproto.AnnounceNewMail{
		Roleid:      o.RoleID,
		UclientSid:  o.UclientSid,
		UnreadCount: 1,
		MailIDs:     []uint16{mailID},
	})
}

// RoleLine returns the line of an online role, 0 when offline.
func (s *Server) RoleLine(roleID int64) int32 {
	if o, ok := s.roles.GetOnline(roleID); ok {
		return o.LineID
	}
	return 0
}

// OnlineCount is the number of players in game.
func (s *Server) OnlineCount() int { return int(s.roles.OnlineCount()) }

// IWEBSettings returns the IWEB listen address and the files it reads.
func (s *Server) IWEBSettings() (listen, baseData, hintFile string, clusterID, gameID int32) {
	return s.cfg.IWEBListen, s.cfg.BaseDataPath, s.cfg.IWEBHintFile, s.cfg.ClusterID, s.cfg.GameID
}
