package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A VMM or a pager may end by itself, during a stop or while the VM runs: the VM is then
// stopped, and its record says what was lost.

const lostPrograms = "running in the vm are lost"

func lostIn(t *testing.T, m *Manager, h *fakeHost, v VM) {
	t.Helper()
	x, _ := m.get(v.ID)
	if x.State != Stopped || x.PID != 0 || x.HasSnapshot || hasMemory(m, v.ID) || !strings.Contains(x.Error, lostPrograms) {
		t.Fatalf("%+v", x)
	}
	if x, err := m.Start(context.Background(), v.ID, nil); err != nil || !x.AgentReady || x.Error != "" {
		t.Fatalf("start: %+v %v", x, err)
	}
	keepsData(t, m, v.ID)
	noLeaks(t, m, h)
}

func noResumeRetries(t *testing.T) {
	old := resumeRetries
	resumeRetries = nil
	t.Cleanup(func() { resumeRetries = old })
}

func TestStopOfAVMWhoseVMMDiesDuringTheDump(t *testing.T) {
	noResumeRetries(t)
	for _, reason := range []string{"", "ttl", shutdownReason} {
		t.Run(reason, func(t *testing.T) {
			m, h, v := runningVM(t, nil)
			h.set(func() { h.onSnap, h.failSnap = dies, 1 })
			x, err := m.Stop(context.Background(), v.ID, reason)
			h.set(func() { h.onSnap = nil })
			if err != nil || x.State != Stopped {
				t.Fatalf("%+v %v", x, err)
			}
			lostIn(t, m, h, v)
		})
	}
}

// Firecracker's API goes a moment before its process does.
func TestStopOfAVMWhoseVMMIsStillExiting(t *testing.T) {
	noResumeRetries(t)
	for _, reason := range []string{"ttl", shutdownReason} {
		t.Run(reason, func(t *testing.T) {
			m, h, v := runningVM(t, nil)
			h.set(func() {
				h.failSnap = 1
				h.onSnap = func(f *fakeFC) { // the process ends with the guest's shutdown op, after the dump has failed
					f.mu.Lock()
					defer f.mu.Unlock()
					f.lns[0].Close()
				}
			})
			x, err := m.Stop(context.Background(), v.ID, reason)
			h.set(func() { h.onSnap = nil })
			if err != nil || x.State != Stopped {
				t.Fatalf("%+v %v", x, err)
			}
			lostIn(t, m, h, v)
		})
	}
}

func TestStopOfAPausedVMWhoseVMMDied(t *testing.T) {
	noResumeRetries(t)
	m, h, v := runningVM(t, nil)
	h.set(func() { h.failSnap, h.failResume = 1, 1 })
	if _, err := m.Stop(context.Background(), v.ID, ""); err == nil || !strings.Contains(err.Error(), "stop it again") {
		t.Fatalf("a stop whose VMM lives: %v", err)
	}
	if x, _ := m.get(v.ID); x.State != Stopping || !h.Alive(v.PID, v.ID) {
		t.Fatalf("the live guest went: %+v", x)
	}
	h.Kill(v.PID)
	if x, err := m.Stop(context.Background(), v.ID, ""); err != nil || x.State != Stopped {
		t.Fatalf("%+v %v", x, err)
	}
	lostIn(t, m, h, v)
}

func TestAnUnexpectedEndIsRecorded(t *testing.T) {
	const run, bye = "x [anonymous-instance:main] Running Firecracker v1.17.0\n", "x [anonymous-instance:main] Firecracker exiting successfully. exit_code=0\n"
	for name, c := range map[string]struct {
		log, want string
		end       func(*fakeHost, int)
	}{
		"vmm":            {run, "firecracker ended unexpectedly", (*fakeHost).Kill},
		"vmm, 2nd run":   {run + bye + run, "firecracker ended unexpectedly", (*fakeHost).Kill},
		"pager":          {run, "its memory pager ended", func(h *fakeHost, vmm int) { h.Kill(h.pagerOf(vmm)) }},
		"guest shutdown": {run + bye, "", (*fakeHost).Kill},
	} {
		t.Run(name, func(t *testing.T) {
			m, h, v := pagedVM(t)
			if err := os.WriteFile(filepath.Join(m.vmDir(v.ID), "firecracker.log"), []byte(c.log), 0o600); err != nil {
				t.Fatal(err)
			}
			c.end(h, v.PID)
			eventually(t, "the VM to be stopped", func() bool { x, _ := m.get(v.ID); return x.State == Stopped })
			x, _ := m.get(v.ID)
			if c.want == "" && x.Error != "" || c.want != "" && !(strings.Contains(x.Error, c.want) && strings.Contains(x.Error, lostPrograms)) {
				t.Fatalf("error %q, want %q", x.Error, c.want)
			}
		})
	}
}

// The pager died while boatd was down.
func TestAPagerFoundDeadIsRecorded(t *testing.T) {
	m, h, v := pagedVM(t)
	m.closeWatches()
	h.Kill(h.pagerOf(v.PID))
	m2 := nextBoatd(t, m, h)
	if x, _ := m2.get(v.ID); x.State != Stopped || !strings.Contains(x.Error, "its memory pager ended") {
		t.Fatalf("%+v", x)
	}
}

// boatd of before need_identity prepared this copy: it is still its source.
func TestReleaseOfAnOlderBoatdsCopySetsItsIdentity(t *testing.T) {
	m, h, p := runningVM(t, nil)
	c, err := m.fork(context.Background(), p.ID, "", "", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.update(c.ID, "", func(x *VM) { x.NeedIdentity = false }); err != nil {
		t.Fatal(err)
	}
	m.closeWatches()
	if rec, err := os.ReadFile(filepath.Join(m.vmDir(c.ID), "vm.json")); err != nil || strings.Contains(string(rec), "need_identity") {
		t.Fatalf("%v %s", err, rec)
	}
	m2 := nextBoatd(t, m, h)
	if x, err := m2.releaseCopy(context.Background(), c.ID, nil, false); err != nil || !x.AgentReady || x.NeedIdentity {
		t.Fatalf("%+v %v", x, err)
	}
	if n := len(h.fcOf(t, m2, c.ID).idents); n != 1 {
		t.Fatalf("%d set_identity, want 1", n)
	}
}

func TestHostBootIsReplacedNotRewritten(t *testing.T) {
	m, _ := newTestManager(t, nil)
	path := filepath.Join(m.cfg.StateDir, hostBoot)
	other := path + ".old" // the same filesystem
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	m.noteHostBoot()
	if now, err := os.Stat(path); err != nil || !os.SameFile(before, now) || !now.ModTime().Equal(before.ModTime()) {
		t.Fatalf("an unchanged file was written: %v %v", now, err)
	}
	if err := os.WriteFile(path, []byte("an older boot"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(m.cfg.StateDir, 0o500); err != nil { // no room for a new file
		t.Fatal(err)
	}
	m.noteHostBoot()
	if err := os.Chmod(m.cfg.StateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); os.Getuid() != 0 && string(b) != "an older boot" {
		t.Fatalf("a write that failed left %q", b)
	}
	m.noteHostBoot()
	if b, _ := os.ReadFile(other); string(b) != "an older boot" { // the old file itself was never touched
		t.Fatalf("written in place: %q", b)
	}
	if m.hostRebooted() {
		t.Fatal("the boot was not noted")
	}
}
