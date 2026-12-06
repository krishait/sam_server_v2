// Package logx: one-line timestamped log with size-based rotation (billing.log, billing.log.1 ...).
package logx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Logger struct {
	mu    sync.Mutex
	path  string
	max   int64
	keep  int
	f     *os.File
	size  int64
	debug bool
	echo  io.Writer
}

var std = &Logger{echo: os.Stderr}

// Setup opens the log file. echo=true also writes to stderr (useful under systemd / in a terminal).
func Setup(path string, maxMB, keep int, debug, echo bool) error {
	l := &Logger{path: path, max: int64(maxMB) << 20, keep: keep, debug: debug}
	if echo {
		l.echo = os.Stderr
	}
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		if err := l.open(); err != nil {
			return err
		}
	}
	std = l
	return nil
}

func (l *Logger) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return err
	}
	st, _ := f.Stat()
	l.f, l.size = f, st.Size()
	return nil
}

func (l *Logger) rotate() {
	l.f.Close()
	for i := l.keep - 1; i >= 1; i-- {
		_ = os.Rename(fmt.Sprintf("%s.%d", l.path, i), fmt.Sprintf("%s.%d", l.path, i+1))
	}
	_ = os.Rename(l.path, l.path+".1")
	if err := l.open(); err != nil {
		l.f = nil
	}
}

func (l *Logger) write(level, format string, args ...any) {
	line := time.Now().Format("2006-01-02 15:04:05") + " " + level + " " + fmt.Sprintf(format, args...) + "\n"
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.echo != nil {
		io.WriteString(l.echo, line)
	}
	if l.f == nil {
		return
	}
	n, _ := io.WriteString(l.f, line)
	l.size += int64(n)
	if l.max > 0 && l.size > l.max {
		l.rotate()
	}
}

func Info(format string, args ...any)  { std.write("INFO ", format, args...) }
func Warn(format string, args ...any)  { std.write("WARN ", format, args...) }
func Error(format string, args ...any) { std.write("ERROR", format, args...) }
func Debug(format string, args ...any) {
	if std.debug {
		std.write("DEBUG", format, args...)
	}
}

// Reopen closes and reopens the file (after external logrotate).
func Reopen() {
	std.mu.Lock()
	defer std.mu.Unlock()
	if std.f != nil {
		std.f.Close()
		_ = std.open()
	}
}
