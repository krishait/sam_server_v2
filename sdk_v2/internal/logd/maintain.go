package logd

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"samsdk/internal/logx"
)

type DayInfo struct {
	Day   string     `json:"day"`
	Bytes int64      `json:"bytes"`
	Files []FileInfo `json:"files"`
}

type FileInfo struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

func isDay(s string) bool {
	_, err := time.ParseInLocation("2006-01-02", s, time.Local)
	return err == nil
}

// Days lists day folders, newest first.
func Days(root string) []DayInfo {
	ents, _ := os.ReadDir(root)
	var out []DayInfo
	for _, e := range ents {
		if !e.IsDir() || !isDay(e.Name()) {
			continue
		}
		d := DayInfo{Day: e.Name()}
		fs, _ := os.ReadDir(filepath.Join(root, e.Name()))
		for _, f := range fs {
			if f.IsDir() {
				continue
			}
			if inf, err := f.Info(); err == nil {
				d.Files = append(d.Files, FileInfo{Name: f.Name(), Bytes: inf.Size()})
				d.Bytes += inf.Size()
			}
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day > out[j].Day })
	return out
}

// Maintain runs every few minutes: free-space guard, compression, retention.
func (w *Writer) Maintain() {
	root := w.root()
	_ = os.MkdirAll(root, 0o755)
	if free, err := FreeMB(root); err == nil {
		low := w.cfg.Retention.MinFreeMB > 0 && free < int64(w.cfg.Retention.MinFreeMB)
		if low != w.Stats.LowDisk.Load() {
			if low {
				logx.Error("free disk space %d MB < min_free_mb %d: only err/chat/formatlog are written now", free, w.cfg.Retention.MinFreeMB)
			} else {
				logx.Info("free disk space %d MB: writing all logs again", free)
			}
			w.Stats.LowDisk.Store(low)
		}
	}
	today := time.Now().Format("2006-01-02")
	days := Days(root)
	// keep_days
	if k := w.cfg.Retention.KeepDays; k > 0 {
		cut := time.Now().AddDate(0, 0, -k).Format("2006-01-02")
		for _, d := range days {
			if d.Day < cut {
				w.removeDay(root, d.Day, "older than keep_days")
			}
		}
		days = Days(root)
	}
	// compression of finished days
	if c := w.cfg.Retention.CompressAfterDays; c > 0 {
		cut := time.Now().AddDate(0, 0, -c+1).Format("2006-01-02")
		for _, d := range days {
			if d.Day >= cut || d.Day == today {
				continue
			}
			for _, f := range d.Files {
				if filepath.Ext(f.Name) == ".log" {
					gzipFile(filepath.Join(root, d.Day, f.Name))
				}
			}
		}
		days = Days(root)
	}
	// total size cap: oldest days first, never today
	if m := int64(w.cfg.Retention.MaxTotalMB) << 20; m > 0 {
		var total int64
		for _, d := range days {
			total += d.Bytes
		}
		for i := len(days) - 1; i >= 0 && total > m; i-- {
			if days[i].Day == today {
				break
			}
			w.removeDay(root, days[i].Day, "max_total_mb reached")
			total -= days[i].Bytes
		}
	}
}

func (w *Writer) removeDay(root, day, why string) {
	if !isDay(day) {
		return
	}
	if err := os.RemoveAll(filepath.Join(root, day)); err != nil {
		logx.Error("remove %s: %v", day, err)
		return
	}
	logx.Info("removed logs of %s (%s)", day, why)
}

func gzipFile(p string) {
	in, err := os.Open(p)
	if err != nil {
		return
	}
	defer in.Close()
	tmp := p + ".gz.tmp"
	out, err := os.Create(tmp)
	if err != nil {
		logx.Error("gzip %s: %v", p, err)
		return
	}
	zw := gzip.NewWriter(out)
	_, err = io.Copy(zw, in)
	if err == nil {
		err = zw.Close()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		logx.Error("gzip %s: %v", p, err)
		return
	}
	if err := os.Rename(tmp, p+".gz"); err == nil {
		os.Remove(p)
	}
}
