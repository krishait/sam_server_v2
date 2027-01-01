package gogs

import (
	"bufio"
	"encoding/binary"
	"io"
	"log"
	"math"
	"net"
	"sync"
	"time"
)

// skill_link.go: the connection to skillhost (net_v2/tools/skillhost), the
// C++ process that runs the original libskill.so for this line. gogs stays
// pure Go; skillhost is a separate Linux process on the same machine.
//
// Frames both ways: u32 length (of op + payload), u8 op, payload; little
// endian. gogs -> skillhost: 1 hello (prof_data images), 2 add player,
// 3 add NPC, 4 remove, 5 position, 6 target, 7 cast_skill, 8
// cast_instant_skill, 9 set hp (revive). skillhost -> gogs: 0x81 hello ok,
// 0x82 S2C packet (mode 0 around the actor, 1 the actor only, 2 around but
// not the actor), 0x83 hp, 0x84 death, 0x85 player props.

const skillProto = 1

type skillEvent struct {
	op   byte
	body []byte
}

type skillLink struct {
	addr   string
	mu     sync.Mutex
	conn   net.Conn
	closed bool
	onUp   func()             // connected (send hello)
	onEv   func(e skillEvent) // one frame from skillhost
}

func (l *skillLink) start() {
	go func() {
		backoff := time.Second
		for {
			l.mu.Lock()
			closed := l.closed
			l.mu.Unlock()
			if closed {
				return
			}
			c, err := net.DialTimeout("tcp", l.addr, 3*time.Second)
			if err != nil {
				time.Sleep(backoff)
				backoff = min(backoff*2, 2*time.Second) // a line without it has no combat
				continue
			}
			backoff = time.Second
			l.mu.Lock()
			l.conn = c
			l.mu.Unlock()
			log.Printf("gogs: skillhost %s connected", l.addr)
			if l.onUp != nil {
				l.onUp()
			}
			l.readLoop(c)
			l.mu.Lock()
			l.conn = nil
			l.mu.Unlock()
			log.Printf("gogs: skillhost %s disconnected", l.addr)
		}
	}()
}

func (l *skillLink) readLoop(c net.Conn) {
	r := bufio.NewReaderSize(c, 1<<16)
	var hdr [5]byte
	for {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			_ = c.Close()
			return
		}
		n := binary.LittleEndian.Uint32(hdr[:4])
		if n == 0 || n > 64<<20 {
			_ = c.Close()
			return
		}
		body := make([]byte, n-1)
		if _, err := io.ReadFull(r, body); err != nil {
			_ = c.Close()
			return
		}
		if l.onEv != nil {
			l.onEv(skillEvent{op: hdr[4], body: body})
		}
	}
}

func (l *skillLink) close() {
	l.mu.Lock()
	l.closed = true
	if l.conn != nil {
		_ = l.conn.Close()
	}
	l.mu.Unlock()
}

func (l *skillLink) up() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.conn != nil
}

func (l *skillLink) send(op byte, w *skillW) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn == nil {
		return
	}
	b := make([]byte, 5, 5+len(w.b))
	binary.LittleEndian.PutUint32(b, uint32(len(w.b)+1))
	b[4] = op
	b = append(b, w.b...)
	_ = l.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := l.conn.Write(b); err != nil {
		_ = l.conn.Close()
	}
}

// skillW builds a request payload.
type skillW struct{ b []byte }

func (w *skillW) u8(v uint8) *skillW   { w.b = append(w.b, v); return w }
func (w *skillW) u16(v uint16) *skillW { w.b = binary.LittleEndian.AppendUint16(w.b, v); return w }
func (w *skillW) u32(v uint32) *skillW { w.b = binary.LittleEndian.AppendUint32(w.b, v); return w }
func (w *skillW) i32(v int32) *skillW  { return w.u32(uint32(v)) }
func (w *skillW) i64(v int64) *skillW {
	w.b = binary.LittleEndian.AppendUint64(w.b, uint64(v))
	return w
}
func (w *skillW) f32(v float32) *skillW {
	return w.u32(math.Float32bits(v))
}
func (w *skillW) raw(p []byte) *skillW { w.b = append(w.b, p...); return w }

// skillR reads an event payload.
type skillR struct {
	b   []byte
	off int
	bad bool
}

func (r *skillR) need(n int) bool {
	if r.off+n > len(r.b) {
		r.bad = true
		return false
	}
	return true
}
func (r *skillR) u8() uint8 {
	if !r.need(1) {
		return 0
	}
	r.off++
	return r.b[r.off-1]
}
func (r *skillR) u32() uint32 {
	if !r.need(4) {
		return 0
	}
	r.off += 4
	return binary.LittleEndian.Uint32(r.b[r.off-4:])
}
func (r *skillR) i32() int32 { return int32(r.u32()) }
func (r *skillR) i64() int64 {
	if !r.need(8) {
		return 0
	}
	r.off += 8
	return int64(binary.LittleEndian.Uint64(r.b[r.off-8:]))
}
func (r *skillR) u64() uint64  { return uint64(r.i64()) }
func (r *skillR) f32() float32 { return math.Float32frombits(r.u32()) }
func (r *skillR) bytes(n int) []byte {
	if !r.need(n) {
		return nil
	}
	r.off += n
	return r.b[r.off-n : r.off]
}
