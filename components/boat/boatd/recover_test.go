package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// boatd restarted while a dump kept Firecracker from answering for longer than one try:
// the adopted VM must not stay paused while it is listed as running.
func TestUnpauseTriesUntilTheVMRuns(t *testing.T) {
	oldRetries, oldWait := resumeRetries, unpauseWait
	resumeRetries, unpauseWait = nil, 0 // every refusal ends a try
	t.Cleanup(func() { resumeRetries, unpauseWait = oldRetries, oldWait })
	m, h := newTestManager(t, nil)
	v := mustCreate(t, m, CreateReq{Team: "t"})
	m.closeWatches()
	f := h.fc(v.PID)
	f.mu.Lock()
	f.paused = true // left paused for a dump by the boatd that died
	f.mu.Unlock()
	h.mu.Lock()
	h.failResume = 3
	h.mu.Unlock()
	m2, err := newManager(m.cfg, h.run, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m2.closeWatches)
	eventually(t, "the adopted VM to run", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return !f.paused })
	if x, _ := m2.get(v.ID); x.State != Running || x.PID != v.PID {
		t.Fatalf("%+v", x)
	}
	h.mu.Lock()
	left := h.failResume
	h.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d refusals left", left)
	}
}

// firecracker.pid lies in the jail: a compromised VMM can put anything there. It must not
// keep boatd from starting, nor name a process to kill from outside.
func TestReconcileIgnoresPlantedPidFile(t *testing.T) {
	for name, plant := range map[string]func(path, outside string) error{
		"fifo":    func(p, _ string) error { return syscall.Mkfifo(p, 0o666) },
		"symlink": func(p, outside string) error { return os.Symlink(outside, p) },
		"large": func(p, _ string) error {
			f, err := os.Create(p)
			if err != nil {
				return err
			}
			defer f.Close()
			return f.Truncate(1 << 30)
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, h, id := stoppedVM(t, nil)
			m.closeWatches()
			v, _ := m.get(id)
			os.Remove(filepath.Join(m.root(id), apiSock))
			pid, _, err := h.Start(v, m.root(id), 0, 0) // a process that a followed link would name
			if err != nil {
				t.Fatal(err)
			}
			path, outside := filepath.Join(m.root(id), "firecracker.pid"), filepath.Join(m.cfg.StateDir, "outside")
			if err := os.Rename(path, outside); err != nil {
				t.Fatal(err)
			}
			if err := plant(path, outside); err != nil {
				t.Fatal(err)
			}
			type result struct {
				m   *Manager
				err error
			}
			done := make(chan result, 1)
			go func() { m2, err := newManager(m.cfg, h.run, h); done <- result{m2, err} }()
			select {
			case r := <-done:
				if r.err != nil {
					t.Fatal(r.err)
				}
				t.Cleanup(r.m.closeWatches)
			case <-time.After(20 * time.Second):
				t.Fatal("boatd does not start")
			}
			if !h.Alive(pid, id) {
				t.Fatal("a process was killed because of the planted file")
			}
		})
	}
}

func TestReadPidFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pid")
	for text, want := range map[string]int{"42": 42, "42\n": 42, "": 0, "-1": 0, "x": 0, strings.Repeat("0", 40) + "42": 0} {
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readPidFile(p); got != want {
			t.Errorf("%q: %d, want %d", text, got, want)
		}
	}
}
