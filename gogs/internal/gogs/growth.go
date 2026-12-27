package gogs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/uproto"
)

// growth.go: the link to growthhost, a process that runs the player code of
// the original gs (PlayerImpl with its progression systems) without a map and
// without a network. gogs starts it beside itself, hands it a role and a
// client command and gets back the packets for the client, the role as it was
// before and after the command, the properties, the quest events and the log
// lines. What gogs does with that: growth_role.go. Frames: growthhost.cpp.

const (
	growDead    = 1   // the player is dead
	growCombat  = 2   // in a fight
	growAwards  = 4   // with the activity awards (slower)
	growEntry   = 8   // also the packets of entering the world
	growProps   = 16  // also the properties
	growLive    = 32  // go on with the player of the last command if it is still there
	growKeep    = 64  // keep the player for a growLive that may follow
	growFirst     = 128 // the player comes to the line: exp for the time away
	growTops      = 256 // with what the top lists give (top_title.go)
	growMapOwners = 512 // with league map owners for PlayerWipeoutInstance
	growName      = 1024 // with the name, for the messages to everybody
	growServantSkills = 14 // growPacket.to: {u16 n, n x {u16 id, u8 lvl}, u16 m, m x {i32 servant, 6 x i32}}
	growReply     = 3 * time.Second
	growStart   = 60 * time.Second // loading the game data
	growRespawn = 10 * time.Second
	growCrashes = 3 // a command that took the process down so often is refused
)

// growStep is one thing to do with the player: a client command (kind 0, data
// with its id) or a call (kind 1, runCall in growthhost.cpp).
type growStep struct {
	kind uint8
	data []byte
}

type growReq struct {
	role  *roleData
	world int32
	x     float32
	y     float32
	z     float32
	flags     uint32
	tops      []byte // growTop
	mapOwners []byte // encodeMapOwners
	name      []byte // UTF-16LE
	steps     []growStep
	what  string // for the log
}

type growPacket struct {
	to   uint8 // 0 the player, 1 those around, 2 both, growToCtrl
	data []byte
}

type growLog struct {
	level int32
	text  string
}

type growTask struct {
	name    string
	a, b, c uint32
}

type growAns struct {
	result        int32
	before, after roleData
	props         []byte
	packets       []growPacket
	logs          []growLog
	tasks         []growTask
	results       []int32                   // of each step
	charge        *uproto.AcceptChargeAward // a top-up award the DB has to give (charge_award.go)

	equip, skills bool // growth_role.go: the command changed them
	blood         bool // blood_skill.go: and the perfusion
}

type growthHost struct {
	bin, gs, dir string

	mu      sync.Mutex
	cmd     *exec.Cmd
	in      io.WriteCloser
	out     *os.File
	ready   bool
	seq     uint32
	retry   time.Time
	crashes map[string]int
	closed  bool
	stop    chan struct{} // growth_role.go growTicker
}

// newGrowthHost finds growthhost: growth_host of the config, else the file
// beside gogs. nil: not there, the progression systems stay off.
func newGrowthHost(cfg Config) *growthHost {
	bin := cfg.GrowthHost
	if bin == "off" || cfg.GSConf == "" {
		return nil
	}
	if bin == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil
		}
		bin = filepath.Join(filepath.Dir(exe), "growthhost")
	}
	if st, err := os.Stat(bin); err != nil || st.IsDir() {
		log.Printf("gogs: no %s: progression systems, fight value and vitality are off", bin)
		return nil
	}
	dir := filepath.Dir(cfg.GSConf)
	gs := filepath.Join(dir, "gs")
	if _, err := os.Stat(gs); err != nil {
		log.Printf("gogs: no %s for growthhost: progression systems, fight value and vitality are off", gs)
		return nil
	}
	bin, _ = filepath.Abs(bin)
	return &growthHost{bin: bin, gs: gs, dir: dir, crashes: map[string]int{}}
}

// start brings the process up in the background.
func (g *growthHost) start() {
	if g == nil {
		return
	}
	go func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if err := g.upLocked(); err != nil {
			log.Printf("gogs: growthhost: %v", err)
		}
	}()
}

func (g *growthHost) close() {
	if g == nil {
		return
	}
	g.mu.Lock()
	if g.stop != nil && !g.closed {
		close(g.stop)
	}
	g.closed = true
	g.downLocked()
	g.mu.Unlock()
}

func (g *growthHost) downLocked() {
	if g.cmd == nil {
		return
	}
	_ = g.in.Close() // it ends by itself when stdin closes
	_ = g.out.Close()
	cmd := g.cmd
	g.cmd, g.ready = nil, false
	go func() {
		t := time.AfterFunc(2*time.Second, func() { _ = cmd.Process.Kill() })
		_ = cmd.Wait()
		t.Stop()
	}()
}

func (g *growthHost) upLocked() error {
	if g.ready {
		return nil
	}
	if g.closed {
		return errors.New("closed")
	}
	if time.Now().Before(g.retry) {
		return errors.New("not started")
	}
	g.retry = time.Now().Add(growRespawn)
	cmd := exec.Command(g.bin, "-dir", g.dir, "-gs", g.gs)
	cmd.Stderr = growStderr{}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout = w
	t0 := time.Now()
	if err := cmd.Start(); err != nil {
		_, _ = r.Close(), w.Close()
		return err
	}
	_ = w.Close()
	g.cmd, g.in, g.out = cmd, in, r
	// an empty request: answered once the game data is loaded
	if _, err := g.exchangeLocked(0, nil, growStart); err != nil {
		g.downLocked()
		return err
	}
	g.ready = true
	log.Printf("gogs: growthhost is up in %.1f s", time.Since(t0).Seconds())
	return nil
}

// growStderr passes the messages of growthhost on to the log, line by line.
type growStderr struct{}

func (growStderr) Write(b []byte) (int, error) {
	_, _ = log.Writer().Write(b)
	return len(b), nil
}

// exchangeLocked sends one request and reads its answer (after the seq).
func (g *growthHost) exchangeLocked(op uint8, body []byte, wait time.Duration) ([]byte, error) {
	g.seq++
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(body)+5))
	b = binary.LittleEndian.AppendUint32(b, g.seq)
	b = append(append(b, op), body...)
	if _, err := g.in.Write(b); err != nil {
		return nil, err
	}
	_ = g.out.SetReadDeadline(time.Now().Add(wait))
	var hdr [8]byte
	if _, err := io.ReadFull(g.out, hdr[:]); err != nil {
		return nil, err
	}
	n, seq := binary.LittleEndian.Uint32(hdr[:]), binary.LittleEndian.Uint32(hdr[4:])
	if n < 5 || n > 64<<20 || seq != g.seq {
		return nil, fmt.Errorf("bad answer: size %d, seq %d, want %d", n, seq, g.seq)
	}
	res := make([]byte, n-4)
	_, err := io.ReadFull(g.out, res)
	return res, err
}

func encodeMapOwners(m map[int32]int64) []byte {
	if len(m) == 0 {
		return nil
	}
	keys := make([]int32, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	w := (&skillW{}).u16(uint16(len(keys)))
	for _, k := range keys {
		w.i32(k).i64(m[k])
	}
	return w.b
}

func (r *growReq) encode() []byte {
	w := &skillW{}
	fl := r.flags
	if r.tops != nil {
		fl |= growTops
	}
	if len(r.mapOwners) > 0 {
		fl |= growMapOwners
	}
	name := r.name[:min(len(r.name), 255)]
	if len(name) > 0 {
		fl |= growName
	}
	w.i64(r.role.Id).i32(r.world).f32(r.x).f32(r.y).f32(r.z).u32(fl).raw(r.tops).raw(r.mapOwners)
	if len(name) > 0 {
		w.u8(uint8(len(name))).raw(name)
	}
	role := gnet.NewWriter(8192)
	r.role.Encode(role)
	w.u32(uint32(len(role.Bytes()))).raw(role.Bytes()).u16(uint16(len(r.steps)))
	for _, st := range r.steps {
		w.u8(st.kind).u32(uint32(len(st.data))).raw(st.data)
	}
	return w.b
}

var errGrowRefused = errors.New("growthhost refused the role")

func decodeGrowAns(b []byte) (*growAns, error) {
	r := &skillR{b: b}
	if r.u8() == 0 {
		return nil, errGrowRefused
	}
	a := &growAns{result: r.i32()}
	for _, v := range []*roleData{&a.before, &a.after} {
		if err := v.Decode(gnet.NewReader(r.bytes(int(r.u32())))); err != nil {
			return nil, err
		}
	}
	a.props = append([]byte(nil), r.bytes(int(r.u32()))...)
	for i, n := 0, int(r.u16()); i < n && !r.bad; i++ {
		to := r.u8()
		a.packets = append(a.packets, growPacket{to, append([]byte(nil), r.bytes(int(r.u32()))...)})
	}
	for i, n := 0, int(r.u16()); i < n && !r.bad; i++ {
		lv := r.i32()
		a.logs = append(a.logs, growLog{lv, string(r.bytes(int(r.u32())))})
	}
	for i, n := 0, int(r.u16()); i < n && !r.bad; i++ {
		name := string(r.bytes(int(r.u32())))
		a.tasks = append(a.tasks, growTask{name, r.u32(), r.u32(), r.u32()})
	}
	for i, n := 0, int(r.u16()); i < n && !r.bad; i++ {
		a.results = append(a.results, r.i32())
	}
	if r.u8() != 0 {
		c := &uproto.AcceptChargeAward{ActivityTid: r.i32(), Mask: r.i32(), AwardMoney: r.i64(), AwardBindCash: r.i32()}
		for i, n := 0, int(r.u16()); i < n && !r.bad; i++ {
			c.AwardObjects = append(c.AwardObjects, uproto.AwardObject{Tid: r.i32(), Count: r.i32(), Location: r.i32()})
		}
		a.charge = c
	}
	if r.bad {
		return nil, errors.New("short answer")
	}
	return a, nil
}

// up: the process answers.
func (g *growthHost) up() bool {
	if g == nil || !g.mu.TryLock() {
		return g != nil // busy: starting or with another command
	}
	defer g.mu.Unlock()
	return g.ready
}

// call runs a request. It waits for the answer: a command takes a few ms.
func (g *growthHost) call(r *growReq) (*growAns, error) {
	if g == nil {
		return nil, errors.New("no growthhost")
	}
	body := r.encode()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.crashes[r.what] >= growCrashes {
		return nil, fmt.Errorf("%s took growthhost down %d times: off", r.what, growCrashes)
	}
	if err := g.upLocked(); err != nil {
		return nil, err
	}
	res, err := g.exchangeLocked(1, body, growReply)
	if err != nil {
		g.crashes[r.what]++
		g.downLocked()
		g.retry = time.Time{} // up again with the next request
		return nil, fmt.Errorf("%s: %w", r.what, err)
	}
	return decodeGrowAns(res)
}

func f32at(b []byte, off int) float32 { return math.Float32frombits(le32(b, off)) }
