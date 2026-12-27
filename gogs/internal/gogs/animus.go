package gogs

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// animus.go: the active Animus (general growth pack) whose aura the others
// see. The C++ gs has no such command, gsext adds it:
//
//	C2S 242 active_general_growth {u8 type, i32 lib, i32 pack, i64 role}
//	  type 0 put off, 1 put on, 2 the own one (after login and world change),
//	  3 that of another player
//	S2C 382 {u8 type, u8 result, i64 role, i32 lib, i32 pack}
//	  result 0 ok, 1 the pack is not active for good, 2 bad request
//
// The choice is kept where gsext keeps it, so that the C++ lines see it too:
// Redis "sam:animus:<role>" = "lib pack" (REDIS_HOST, REDIS_PORT, REDIS_PASS,
// REDIS_PREFIX, REDIS_DISABLE=1) and a file <role> in the shared folder.

const s2cAnimus = 382

type animusState struct {
	mu    sync.Mutex
	m     map[int64][2]int32
	conn  net.Conn
	r     *bufio.Reader
	retry time.Time // Redis is away
}

func (s *Server) handleAnimusCmd(p *Player, name string, data []byte) bool {
	if name != "use_item_with_arg" || !s.gsextOn("animus") { // the name of 242 in gs, which does nothing with it
		return false
	}
	if len(data) != 19 {
		s.animusSend(p, 0xff, 2, p.RoleID, [2]int32{})
		return true
	}
	typ, v, target := data[2], [2]int32{int32(le32(data, 3)), int32(le32(data, 7))}, (&skillR{b: data, off: 11}).i64()
	st := &s.animus
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.m == nil {
		st.m = map[int64][2]int32{}
	}
	switch typ {
	case 0, 1:
		if typ == 0 {
			v = [2]int32{}
		} else if on, _ := s.animusActive(p, v); !on {
			s.animusSend(p, typ, 1, p.RoleID, st.m[p.RoleID])
			log.Printf("gogs: role %d animus %d/%d refused", p.RoleID, v[0], v[1])
			return true
		}
		s.animusSave(p.RoleID, v)
		s.animusShow(p, typ, v)
		log.Printf("gogs: role %d animus %d/%d", p.RoleID, v[0], v[1])
	case 2:
		v = s.animusLoad(p.RoleID)
		if v[1] != 0 {
			if on, known := s.animusActive(p, v); known && !on {
				v = [2]int32{}
				s.animusSave(p.RoleID, v)
			}
		}
		st.m[p.RoleID] = v
		if v[1] == 0 {
			s.animusSend(p, typ, 0, p.RoleID, v)
		} else {
			s.animusShow(p, typ, v)
		}
	case 3:
		if target == 0 {
			return true
		}
		v, ok := st.m[target]
		if !ok {
			v = s.animusLoad(target)
			st.m[target] = v
		}
		if v[1] != 0 {
			s.animusSend(p, typ, 0, target, v)
		}
	default:
		s.animusSend(p, typ, 2, p.RoleID, [2]int32{})
	}
	return true
}

func (s *Server) animusSend(to *Player, typ, result uint8, role int64, v [2]int32) {
	s.invSend(to, newPkt(s2cAnimus).u8(typ).u8(result).i64(role).i32(v[0]).i32(v[1]))
}

func (s *Server) animusShow(p *Player, typ uint8, v [2]int32) {
	s.animusSend(p, typ, 0, p.RoleID, v)
	for _, o := range s.world.watchers(p) {
		s.animusSend(o, typ, 0, p.RoleID, v)
	}
}

// animusActive: the pack is one of the library and active for good
// (PlayerGeneralGrowth::IsActivedForever, runCall 10). known is false when
// growthhost gave no answer: then a kept choice must not be dropped.
func (s *Server) animusActive(p *Player, v [2]int32) (on, known bool) {
	e := s.elements()
	if s.growth == nil || e == nil {
		return false, false
	}
	if v[0] <= 0 || v[1] <= 0 {
		return false, true
	}
	lib, err := e.GetByName("GENERAL_GROWTH_LIB_CONFIG", uint32(v[0]))
	if err != nil || lib == nil {
		return false, true
	}
	in := false
	for o := 12; o < 12+60*4 && o+4 <= len(lib.Raw); o += 4 {
		in = in || int32(le32(lib.Raw, o)) == v[1]
	}
	if !in {
		return false, true
	}
	r := s.growOf(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	a := s.growRunLocked(p, r, "animus", 0, growStep{kind: 1, data: (&skillW{}).u8(10).i32(v[1]).b})
	if a == nil || len(a.results) == 0 {
		return false, false
	}
	return a.results[0] == 1, true // the facts of the quests come after it
}

// ---- storage

func (s *Server) animusSave(role int64, v [2]int32) {
	s.animus.m[role] = v
	key := animusEnv("REDIS_PREFIX", "sam:animus:") + strconv.FormatInt(role, 10)
	path := filepath.Join(s.gsextSt().dir, strconv.FormatInt(role, 10))
	if v[1] == 0 {
		_, _ = s.animus.redis("DEL", key)
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			log.Printf("gogs: animus: %v", err)
		}
		return
	}
	_, _ = s.animus.redis("SET", key, fmt.Sprintf("%d %d", v[0], v[1]))
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	tmp := fmt.Sprintf("%s.tmp%d", path, os.Getpid())
	err := os.WriteFile(tmp, []byte(fmt.Sprintf("%d %d\n", v[0], v[1])), 0o644)
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		log.Printf("gogs: animus: %v", err)
	}
}

func (s *Server) animusLoad(role int64) [2]int32 {
	key := animusEnv("REDIS_PREFIX", "sam:animus:") + strconv.FormatInt(role, 10)
	if a, err := s.animus.redis("GET", key); err == nil && a != "" {
		return animusParse(a)
	}
	b, _ := os.ReadFile(filepath.Join(s.gsextSt().dir, strconv.FormatInt(role, 10)))
	return animusParse(string(b))
}

func animusParse(t string) (v [2]int32) {
	if _, err := fmt.Sscan(t, &v[0], &v[1]); err != nil {
		return [2]int32{}
	}
	return v
}

func animusEnv(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// redis runs one command; "" = no value. st.mu is held.
func (st *animusState) redis(args ...string) (string, error) {
	if v := os.Getenv("REDIS_DISABLE"); v == "1" || strings.EqualFold(v, "true") {
		return "", net.ErrClosed
	}
	const wait = 200 * time.Millisecond
	if st.conn == nil {
		if time.Now().Before(st.retry) {
			return "", net.ErrClosed
		}
		c, err := net.DialTimeout("tcp", net.JoinHostPort(animusEnv("REDIS_HOST", "127.0.0.1"), animusEnv("REDIS_PORT", "6379")), wait)
		if err != nil {
			st.retry = time.Now().Add(30 * time.Second)
			return "", err
		}
		st.conn, st.r = c, bufio.NewReader(c)
		if pass := os.Getenv("REDIS_PASS"); pass != "" {
			if _, err := st.redisDo(wait, "AUTH", pass); err != nil {
				log.Printf("gogs: animus: redis: %v", err)
				st.retry = time.Now().Add(30 * time.Second)
				return "", err
			}
		}
	}
	return st.redisDo(wait, args...)
}

func (st *animusState) redisDo(wait time.Duration, args ...string) (val string, err error) {
	defer func() {
		if err != nil && st.conn != nil {
			_ = st.conn.Close()
			st.conn = nil
		}
	}()
	_ = st.conn.SetDeadline(time.Now().Add(wait))
	var w strings.Builder
	fmt.Fprintf(&w, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&w, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err = io.WriteString(st.conn, w.String()); err != nil {
		return "", err
	}
	l, err := st.r.ReadString('\n')
	if err != nil {
		return "", err
	}
	l = strings.TrimRight(l, "\r\n")
	switch {
	case l == "" || l[0] == '-':
		return "", fmt.Errorf("answer %q", l)
	case l[0] != '$':
		return "", nil
	}
	n, err := strconv.Atoi(l[1:])
	if err != nil || n < 0 {
		return "", err
	}
	b := make([]byte, n+2)
	if _, err = io.ReadFull(st.r, b); err != nil {
		return "", err
	}
	return string(b[:n]), nil
}
