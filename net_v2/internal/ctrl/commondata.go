package ctrl

import (
	"bytes"
	"encoding/binary"
	"log"
	"math"
	"sort"
	"sync"
	"time"

	"samnet/internal/uproto"
)

const (
	cdValChar   uint8 = 0
	cdValShort  uint8 = 1
	cdValInt    uint8 = 2
	cdValFloat  uint8 = 3
	cdValDouble uint8 = 4
	cdValOctets uint8 = 5
)

const (
	cdOpInc  int32 = 0
	cdOpDec  int32 = 1
	cdOpSet  int32 = 2
	cdOpAdd  int32 = 3
	cdOpSub  int32 = 4
	cdOpSwap int32 = 5
)

type cdValue struct {
	typ  uint8
	data []byte
}

func decodeCDValue(b []byte) (cdValue, int, bool) {
	if len(b) < 5 {
		return cdValue{}, 0, false
	}
	sz := int(binary.LittleEndian.Uint32(b[0:4]))
	typ := b[4]
	if sz < 0 || 5+sz > len(b) {
		return cdValue{}, 0, false
	}
	cp := make([]byte, sz)
	copy(cp, b[5:5+sz])
	return cdValue{typ: typ, data: cp}, 5 + sz, true
}

func encodeCDValue(v cdValue) []byte {
	out := make([]byte, 5+len(v.data))
	binary.LittleEndian.PutUint32(out[0:4], uint32(len(v.data)))
	out[4] = v.typ
	copy(out[5:], v.data)
	return out
}

func defaultValueForType(t uint8) cdValue {
	switch t {
	case cdValChar:
		return cdValue{typ: t, data: []byte{0}}
	case cdValShort:
		return cdValue{typ: t, data: []byte{0, 0}}
	case cdValInt, cdValFloat:
		return cdValue{typ: t, data: []byte{0, 0, 0, 0}}
	case cdValDouble:
		return cdValue{typ: t, data: []byte{0, 0, 0, 0, 0, 0, 0, 0}}
	default:
		return cdValue{typ: cdValOctets}
	}
}

func operateCDValue(cur *cdValue, op int32, arg cdValue) {
	if cur.data == nil && op != cdOpSet && op != cdOpSwap {
		*cur = defaultValueForType(arg.typ)
	}
	if cur.typ != arg.typ && (op == cdOpSet || cur.data == nil) {
		*cur = defaultValueForType(arg.typ)
	}

	switch op {
	case cdOpSet:
		*cur = cdValue{typ: arg.typ, data: bytes.Clone(arg.data)}
	case cdOpSwap:
		*cur = cdValue{typ: arg.typ, data: bytes.Clone(arg.data)}
	case cdOpInc, cdOpDec:
		delta := int64(1)
		if op == cdOpDec {
			delta = -1
		}
		applyScalarDelta(cur, delta)
	case cdOpAdd:
		applyScalarValueOp(cur, arg, 1)
	case cdOpSub:
		applyScalarValueOp(cur, arg, -1)
	default:
		*cur = cdValue{typ: arg.typ, data: bytes.Clone(arg.data)}
	}
}

func applyScalarDelta(v *cdValue, delta int64) {
	switch v.typ {
	case cdValChar:
		if len(v.data) >= 1 {
			v.data[0] = byte(int8(v.data[0]) + int8(delta))
		}
	case cdValShort:
		if len(v.data) >= 2 {
			cur := int16(binary.LittleEndian.Uint16(v.data))
			binary.LittleEndian.PutUint16(v.data, uint16(cur+int16(delta)))
		}
	case cdValInt:
		if len(v.data) >= 4 {
			cur := int32(binary.LittleEndian.Uint32(v.data))
			binary.LittleEndian.PutUint32(v.data, uint32(cur+int32(delta)))
		}
	case cdValFloat:
		if len(v.data) >= 4 {
			cur := math.Float32frombits(binary.LittleEndian.Uint32(v.data))
			binary.LittleEndian.PutUint32(v.data, math.Float32bits(cur+float32(delta)))
		}
	case cdValDouble:
		if len(v.data) >= 8 {
			cur := math.Float64frombits(binary.LittleEndian.Uint64(v.data))
			binary.LittleEndian.PutUint64(v.data, math.Float64bits(cur+float64(delta)))
		}
	}
}

func applyScalarValueOp(cur *cdValue, arg cdValue, sign int) {
	switch cur.typ {
	case cdValChar:
		if len(cur.data) >= 1 && len(arg.data) >= 1 {
			c := int8(cur.data[0])
			a := int8(arg.data[0]) * int8(sign)
			cur.data[0] = byte(c + a)
		}
	case cdValShort:
		if len(cur.data) >= 2 && len(arg.data) >= 2 {
			c := int16(binary.LittleEndian.Uint16(cur.data))
			a := int16(binary.LittleEndian.Uint16(arg.data)) * int16(sign)
			binary.LittleEndian.PutUint16(cur.data, uint16(c+a))
		}
	case cdValInt:
		if len(cur.data) >= 4 && len(arg.data) >= 4 {
			c := int32(binary.LittleEndian.Uint32(cur.data))
			a := int32(binary.LittleEndian.Uint32(arg.data)) * int32(sign)
			binary.LittleEndian.PutUint32(cur.data, uint32(c+a))
		}
	case cdValFloat:
		if len(cur.data) >= 4 && len(arg.data) >= 4 {
			c := math.Float32frombits(binary.LittleEndian.Uint32(cur.data))
			a := math.Float32frombits(binary.LittleEndian.Uint32(arg.data)) * float32(sign)
			binary.LittleEndian.PutUint32(cur.data, math.Float32bits(c+a))
		}
	case cdValDouble:
		if len(cur.data) >= 8 && len(arg.data) >= 8 {
			c := math.Float64frombits(binary.LittleEndian.Uint64(cur.data))
			a := math.Float64frombits(binary.LittleEndian.Uint64(arg.data)) * float64(sign)
			binary.LittleEndian.PutUint64(cur.data, math.Float64bits(c+a))
		}
	}
}

// CommonDataMan replicates C++ CommonDataMan: loads common data spaces from DB,
// syncs spaces to newly connected GS lines, applies incremental updates, and persists to DB.
type CommonDataMan struct {
	srv    *Server
	mu     sync.RWMutex
	spaces map[int32]map[int32]cdValue
}

func newCommonDataMan(srv *Server) *CommonDataMan {
	return &CommonDataMan{
		srv:    srv,
		spaces: make(map[int32]map[int32]cdValue),
	}
}

// LoadFromDB fetches all common data pages via DBGetCommonData (224).
func (m *CommonDataMan) LoadFromDB() {
	var handle []byte
	total := 0
	for {
		resBytes, err := m.srv.db.CallRPCSync(uproto.TypeDBGetCommonData, &uproto.DBGetCommonDataReq{Handle: handle}, 10*time.Second)
		if err != nil {
			log.Printf("ctrl[commondata] DBGetCommonData failed: %v", err)
			return
		}
		var res uproto.DBGetCommonDataRes
		if err := decodeProto(resBytes, &res); err != nil {
			log.Printf("ctrl[commondata] DBGetCommonData decode failed: %v", err)
			return
		}
		if res.Retcode != 0 && int32(res.Retcode) != uproto.ErrDBNotFound {
			log.Printf("ctrl[commondata] DBGetCommonData retcode=%d", res.Retcode)
			return
		}
		m.mu.Lock()
		for _, item := range res.Data {
			v, _, ok := decodeCDValue(item.Value)
			if !ok {
				continue
			}
			sp := m.spaces[item.Scole]
			if sp == nil {
				sp = make(map[int32]cdValue)
				m.spaces[item.Scole] = sp
			}
			sp[item.Key] = v
			total++
		}
		m.mu.Unlock()
		if len(res.Handle) == 0 {
			break
		}
		handle = res.Handle
	}
	log.Printf("ctrl[commondata] loaded %d keys across %d spaces from DB", total, m.SpaceCount())
	if m.srv != nil && m.srv.lines != nil {
		for _, p := range m.srv.lines.Peers() {
			m.SyncToLine(p)
		}
	}
}

func (m *CommonDataMan) SpaceCount() int {
	m.mu.RLock()
	n := len(m.spaces)
	m.mu.RUnlock()
	return n
}

// SyncToLine pushes all non-empty CommonData spaces to a newly connected GS line.
func (m *CommonDataMan) SyncToLine(p *PeerConn) {
	type snapshot struct {
		dataType int32
		stream   []byte
	}
	var snaps []snapshot

	m.mu.RLock()
	types := make([]int32, 0, len(m.spaces))
	for dt := range m.spaces {
		types = append(types, dt)
	}
	sort.Slice(types, func(i, j int) bool { return types[i] < types[j] })
	for _, dt := range types {
		sp := m.spaces[dt]
		if len(sp) == 0 {
			continue
		}
		keys := make([]int32, 0, len(sp))
		for k := range sp {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })

		var buf []byte
		var u4 [4]byte
		binary.LittleEndian.PutUint32(u4[:], uint32(len(keys)))
		buf = append(buf, u4[:]...)
		for _, k := range keys {
			binary.LittleEndian.PutUint32(u4[:], uint32(k))
			buf = append(buf, u4[:]...)
			binary.LittleEndian.PutUint32(u4[:], uint32(cdOpSet))
			buf = append(buf, u4[:]...)
			buf = append(buf, encodeCDValue(sp[k])...)
		}
		snaps = append(snaps, snapshot{dataType: dt, stream: buf})
	}
	m.mu.RUnlock()

	for _, s := range snaps {
		_ = p.SendProto(uproto.TypeCommonDataSync, &uproto.CommonDataSync{
			SessionKey: 0,
			DataType:   s.dataType,
			Data:       s.stream,
		})
	}
}

// HandleSync applies a CommonDataSync transaction stream from a GS line and broadcasts deltas.
func (m *CommonDataMan) HandleSync(srcLineSID uint32, msg *uproto.CommonDataSync) {
	if len(msg.Data) < 4 {
		return
	}
	outStream, changed := m.applyStream(msg.DataType, msg.Data)
	if len(outStream) > 0 {
		m.srv.lines.BroadcastProto(uproto.TypeCommonDataSync, &uproto.CommonDataSync{
			SessionKey: msg.SessionKey,
			DataType:   msg.DataType,
			Data:       outStream,
		}, srcLineSID)
	}
	if len(changed) > 0 && m.srv.db.Connected() {
		go m.persistKeys(msg.DataType, changed)
	}
}

// HandleChange applies a CommonDataChange RPC (222) and returns CommonDataChangeRes.
func (m *CommonDataMan) HandleChange(srcLineSID uint32, req *uproto.CommonDataChangeReq) *uproto.CommonDataChangeRes {
	outStream, changed := m.applyStream(req.DataType, req.Data)
	if len(outStream) > 0 {
		m.srv.lines.BroadcastProto(uproto.TypeCommonDataSync, &uproto.CommonDataSync{
			SessionKey: req.SessionKey,
			DataType:   req.DataType,
			Data:       outStream,
		}, srcLineSID)
	}
	if len(changed) > 0 && m.srv.db.Connected() {
		go m.persistKeys(req.DataType, changed)
	}
	return &uproto.CommonDataChangeRes{
		SessionKey: req.SessionKey,
		Result:     0,
		Data:       outStream,
	}
}

type changedEntry struct {
	key int32
	val cdValue
}

func (m *CommonDataMan) applyStream(dataType int32, stream []byte) (outStream []byte, changed []changedEntry) {
	if len(stream) < 4 {
		return nil, nil
	}
	cnt := int(binary.LittleEndian.Uint32(stream[0:4]))
	pos := 4

	type rawAction struct {
		key int32
		op  int32
		arg cdValue
	}
	var actions []rawAction
	for i := 0; i < cnt && pos+8 <= len(stream); i++ {
		k := int32(binary.LittleEndian.Uint32(stream[pos : pos+4]))
		op := int32(binary.LittleEndian.Uint32(stream[pos+4 : pos+8]))
		pos += 8
		arg, n, ok := decodeCDValue(stream[pos:])
		if !ok {
			return nil, nil
		}
		pos += n
		actions = append(actions, rawAction{key: k, op: op, arg: arg})
	}
	if len(actions) == 0 {
		return nil, nil
	}
	needDB := true
	if pos+4 <= len(stream) {
		flags := binary.LittleEndian.Uint32(stream[pos : pos+4])
		needDB = (flags & 0x2) != 0
	}

	m.mu.Lock()
	sp := m.spaces[dataType]
	if sp == nil {
		sp = make(map[int32]cdValue)
		m.spaces[dataType] = sp
	}
	var u4 [4]byte
	binary.LittleEndian.PutUint32(u4[:], uint32(len(actions)))
	outStream = append(outStream, u4[:]...)
	for _, a := range actions {
		cur := sp[a.key]
		operateCDValue(&cur, a.op, a.arg)
		sp[a.key] = cur

		binary.LittleEndian.PutUint32(u4[:], uint32(a.key))
		outStream = append(outStream, u4[:]...)
		binary.LittleEndian.PutUint32(u4[:], uint32(cdOpSet))
		outStream = append(outStream, u4[:]...)
		outStream = append(outStream, encodeCDValue(cur)...)

		if needDB {
			changed = append(changed, changedEntry{key: a.key, val: cur})
		}
	}
	m.mu.Unlock()
	return outStream, changed
}

func (m *CommonDataMan) persistKeys(dataType int32, changed []changedEntry) {
	items := make([]uproto.GCommonData, 0, len(changed))
	for _, c := range changed {
		items = append(items, uproto.GCommonData{
			Scole: dataType,
			Key:   c.key,
			Value: encodeCDValue(c.val),
		})
	}
	_, err := m.srv.db.CallRPCSync(uproto.TypeDBPutCommonData, &uproto.DBPutCommonDataReq{Data: items}, 10*time.Second)
	if err != nil {
		log.Printf("ctrl[commondata] DBPutCommonData failed: %v", err)
	}
}
