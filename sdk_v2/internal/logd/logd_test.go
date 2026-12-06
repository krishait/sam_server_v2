package logd

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"samsdk/internal/gnet"
)

func frame(pt uint32, prio int32, msg, host, svc string) []byte {
	var w gnet.Writer
	w.I32(prio)
	w.Octets([]byte(msg))
	w.Octets([]byte(host))
	w.Octets([]byte(svc))
	return gnet.Frame(pt, w.Bytes())
}

func TestReceiveWriteSearch(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.LogPath = dir
	cfg.Retention.MinFreeMB = 0
	spam := NewSpamCounter()
	w := NewWriter(cfg, spam)
	s := &Server{W: w, MaxFrame: 1 << 20}
	if err := s.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := net.Dial("tcp", s.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	var all []byte
	all = append(all, frame(TypeRemoteLog, 6, "role 4097 login", "vps", "gs01")...)
	all = append(all, frame(TypeRemoteLog, 10, "chat: hello from 4097", "vps", "gs01")...)
	all = append(all, frame(TypeRemoteLog, 3, "something failed\n", "vps", "ctrl")...)
	all = append(all, frame(TypeRemoteLog, 7, "debug noise", "vps", "gs01")...) // below threshold info
	all = append(all, frame(TypeStatInfo, 8, "online=12", "vps", "gs01")...)
	for i := 0; i < 100; i++ {
		all = append(all, frame(TypeRemoteLog, 5, "percent_fight_value role "+string(rune('0'+i%10))+" 123", "vps", "gs01")...)
	}
	// send in small pieces to exercise partial frames
	for i := 0; i < len(all); i += 7 {
		j := min(i+7, len(all))
		c.Write(all[i:j])
	}
	c.Close()
	deadline := time.Now().Add(3 * time.Second)
	for w.Stats.Received.Load() < 105 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	w.Flush()
	day := time.Now().Format("2006-01-02")
	read := func(n string) string { b, _ := os.ReadFile(filepath.Join(dir, day, n)); return string(b) }
	if !strings.Contains(read("info.log"), " vps gs01: info : role 4097 login\n") {
		t.Fatalf("info.log: %q", read("info.log"))
	}
	if !strings.Contains(read("chat.log"), "hello from 4097") || !strings.Contains(read("err.log"), "ctrl: err : something failed\n") {
		t.Fatal("chat/err missing")
	}
	if strings.Contains(read("trace.log"), "debug noise") {
		t.Fatal("debug written below threshold")
	}
	if !strings.Contains(read("stat.log"), "online=12") || strings.Count(read("formatlog.log"), "\n") != 100 {
		t.Fatal("stat/formatlog")
	}
	res, err := Search(context.Background(), dir, SearchReq{Day: day, Query: "4097", Limit: 10, Tail: true})
	if err != nil || len(res.Hits) != 2 {
		t.Fatalf("search %v %+v", err, res)
	}
	top := spam.Top(1)
	if len(top) != 1 || top[0].Count != 100 || top[0].Pattern != "percent_fight_value role # #" {
		t.Fatalf("spam %+v", top)
	}
}

func TestMaintain(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.LogPath = dir
	cfg.Retention.MinFreeMB = 0
	cfg.Retention.KeepDays = 5
	cfg.Retention.CompressAfterDays = 1
	mk := func(daysAgo int) string {
		d := time.Now().AddDate(0, 0, -daysAgo).Format("2006-01-02")
		os.MkdirAll(filepath.Join(dir, d), 0o755)
		os.WriteFile(filepath.Join(dir, d, "chat.log"), []byte(strings.Repeat("line 4097\n", 1000)), 0o644)
		return d
	}
	today, yest, old := mk(0), mk(1), mk(10)
	w := NewWriter(cfg, nil)
	w.Maintain()
	if _, err := os.Stat(filepath.Join(dir, old)); !os.IsNotExist(err) {
		t.Fatal("old day kept")
	}
	if _, err := os.Stat(filepath.Join(dir, yest, "chat.log.gz")); err != nil {
		t.Fatal("yesterday not compressed")
	}
	if _, err := os.Stat(filepath.Join(dir, today, "chat.log")); err != nil {
		t.Fatal("today touched")
	}
	res, err := Search(context.Background(), dir, SearchReq{Day: yest, Query: "4097", Limit: 5, Tail: true})
	if err != nil || len(res.Hits) != 5 || !res.Truncated {
		t.Fatalf("gz search %v %+v", err, res)
	}
	if _, err := Search(context.Background(), dir, SearchReq{Day: yest, Files: []string{"../x"}}); err == nil {
		t.Fatal("path traversal allowed")
	}
}

func TestSizeCap(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.LogPath = dir
	cfg.Retention.MinFreeMB = 0
	cfg.Retention.MaxFileMBPerDay = 1
	w := NewWriter(cfg, nil)
	big := strings.Repeat("x", 1000)
	for i := 0; i < 2000; i++ {
		w.Write(6, big, "h", "gs")
	}
	w.Flush()
	st, _ := os.Stat(filepath.Join(dir, time.Now().Format("2006-01-02"), "info.log"))
	if st.Size() > 1<<20+500 || w.Stats.Dropped.Load() == 0 {
		t.Fatalf("size %d dropped %d", st.Size(), w.Stats.Dropped.Load())
	}
}
