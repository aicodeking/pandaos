package main

import (
	"encoding/binary"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	utmpRecordSize  = 384
	utmpUserProcess = 7
)

var (
	activityMu sync.Mutex
	lastActive = time.Now()
	running    int
	utmpPaths  = []string{"/run/utmp", "/var/run/utmp"}
	devRoot    = "/dev"
)

func touch(delta int) {
	activityMu.Lock()
	lastActive = time.Now()
	running += delta
	activityMu.Unlock()
}

// ttyPath is the device a utmp line names, or "" for anything outside devRoot. utmp is
// writable by login programs, so its lines are not trusted.
func ttyPath(line string) string {
	if line == "" || strings.ContainsAny(line, "\\\x00") || !filepath.IsLocal(line) || filepath.Clean(line) != line {
		return ""
	}
	root, err := filepath.EvalSymlinks(devRoot)
	if err != nil {
		return ""
	}
	real, err := filepath.EvalSymlinks(filepath.Join(root, line))
	if err != nil || !strings.HasPrefix(real, strings.TrimSuffix(root, "/")+"/") {
		return ""
	}
	return real
}

// utmpIdle is the least idle time over the terminals of logged-in users.
func utmpIdle(now time.Time) (least time.Duration, ok bool) {
	var data []byte
	for _, p := range utmpPaths {
		var err error
		if data, err = os.ReadFile(p); err == nil {
			break
		}
	}
	for ; len(data) >= utmpRecordSize; data = data[utmpRecordSize:] {
		if binary.LittleEndian.Uint16(data) != utmpUserProcess {
			continue
		}
		line, _, _ := strings.Cut(string(data[8:40]), "\x00")
		path := ttyPath(strings.TrimSpace(line))
		if path == "" {
			continue
		}
		st, err := os.Stat(path)
		if err != nil {
			continue
		}
		if idle := max(0, now.Sub(st.ModTime())); !ok || idle < least {
			least, ok = idle, true
		}
	}
	return least, ok
}

func idleSeconds() float64 {
	activityMu.Lock()
	idle, busy := time.Since(lastActive), running > 0
	activityMu.Unlock()
	if busy {
		return 0
	}
	if u, ok := utmpIdle(time.Now()); ok {
		idle = min(idle, u)
	}
	return round1(idle)
}

func round1(d time.Duration) float64 { return math.Round(d.Seconds()*10) / 10 }

func opHealth(_ request, send sendFunc) error {
	return send(object{"ok": true, "trusted_root_exec": true, "uptime": round1(time.Since(started)),
		"idle_s": idleSeconds(), "version": version})
}

func opSync(req request, send sendFunc) error {
	syscall.Sync()                  // every mounted filesystem; boatd calls this before pause
	if req["drop_caches"] == true { // clean page cache: free pages stay out of a snapshot
		if err := os.WriteFile("/proc/sys/vm/drop_caches", []byte("1"), 0); err != nil {
			logf("drop_caches: %v", err)
		}
	}
	return send(object{"ok": true})
}

func opSetClock(req request, send sendFunc) error {
	ns, ok := strictInt(req["unix_ns"])
	if !ok || ns <= 0 {
		return &opError{"unix_ns must be a positive integer", codeInvalid}
	}
	ts := syscall.NsecToTimespec(ns)
	const clockRealtime = 0
	if _, _, e := syscall.Syscall(syscall.SYS_CLOCK_SETTIME, clockRealtime, uintptr(unsafe.Pointer(&ts)), 0); e != 0 {
		return failf("", "set_clock: %s", pyOSError(&fs.PathError{Err: e}))
	}
	return send(object{"ok": true})
}

func opShutdown(_ request, send sendFunc) error {
	time.AfterFunc(500*time.Millisecond, func() { // the reply goes out first
		syscall.Sync()
		// Firecracker has no ACPI poweroff; a reboot (reboot=k) makes it exit.
		succeeds("systemctl", "reboot")
	})
	return send(object{"ok": true})
}
