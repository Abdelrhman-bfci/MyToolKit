package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// startLog notes how long each part of opening the app took, one line for each
// start, in start-times.log beside the settings. It holds nothing but times.
type startLog struct {
	began time.Time // when Windows created the process
	mu    sync.Mutex
	line  string
	done  bool
}

func newStartLog() *startLog {
	l := &startLog{began: time.Now()}
	var made, exit, kernel, user syscall.Filetime
	if h, err := syscall.GetCurrentProcess(); err == nil && syscall.GetProcessTimes(h, &made, &exit, &kernel, &user) == nil {
		l.began = time.Unix(0, made.Nanoseconds())
	}
	l.mark("program runs")
	return l
}

func (l *startLog) mark(what string) { l.markAt(what, float64(time.Now().UnixMilli())) }

// markAt notes a time given in milliseconds since 1970.
func (l *startLog) markAt(what string, ms float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.done {
		l.line += fmt.Sprintf("  %s %.1f s", what, time.UnixMilli(int64(ms)).Sub(l.began).Seconds())
	}
}

func (l *startLog) write(dir string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return
	}
	l.done = true
	p := filepath.Join(dir, "start-times.log")
	old, _ := os.ReadFile(p)
	if len(old) > 20000 {
		old = nil
	}
	exe, _ := os.Executable()
	os.WriteFile(p, append(old, fmt.Sprintf("%s  %s%s\n", l.began.Format("2006-01-02 15:04:05"), filepath.Base(exe), l.line)...), 0o600)
}
