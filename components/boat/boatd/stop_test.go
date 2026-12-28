package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A stop that is cut short must leave a VM that runs, or one that can still be stopped, and
// must not lose memory it has saved.

func (f *fakeFC) isPaused() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.paused
}

func (h *fakeHost) set(f func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f()
}

// runningVM has a file on its disk.
func runningVM(t *testing.T, mod func(*Config)) (*Manager, *fakeHost, VM) {
	t.Helper()
	m, h := newTestManager(t, mod)
	v := mustCreate(t, m, CreateReq{Team: "t"})
	putKeep(t, m, v.ID)
	return m, h, v
}

func TestStopCancelledDuringDumpKeepsTheVMRunning(t *testing.T) {
	for _, reason := range []string{"api", "idle", "ttl"} { // boatd's shutdown cancels the reaper's stops
		t.Run(reason, func(t *testing.T) {
			m, h, v := runningVM(t, nil)
			ctx, hangUp := context.WithCancel(context.Background())
			defer hangUp()
			h.set(func() { h.onSnap = func(*fakeFC) { hangUp() } })
			if _, err := m.Stop(ctx, v.ID, reason); err == nil {
				t.Fatal("a cancelled stop reported success")
			}
			h.set(func() { h.onSnap = nil })
			x, _ := m.get(v.ID)
			if x.State != Running || x.PID != v.PID || !h.Alive(v.PID, v.ID) || h.fc(v.PID).isPaused() {
				t.Fatalf("after a cancelled stop: %+v paused=%t", x, h.fc(v.PID).isPaused())
			}
			if x, err := m.Stop(context.Background(), v.ID, ""); err != nil || x.State != Stopped || !x.HasSnapshot || !hasMemory(m, v.ID) {
				t.Fatalf("the second stop: %+v %v", x, err)
			}
			if x, err := m.Start(context.Background(), v.ID, nil); err != nil || !x.AgentReady {
				t.Fatalf("start: %+v %v", x, err)
			}
			keepsData(t, m, v.ID)
			noLeaks(t, m, h)
		})
	}
}

// Cancelled while it waits for its turn to dump: nothing was paused yet.
func TestStopCancelledWaitingForADumpSlot(t *testing.T) {
	m, h, v := runningVM(t, nil)
	m.dumpSlots = make(chan struct{}, 1)
	m.dumpSlots <- struct{}{}
	ctx, hangUp := context.WithCancel(context.Background())
	hangUp()
	if _, err := m.Stop(ctx, v.ID, ""); err == nil {
		t.Fatal("a cancelled stop reported success")
	}
	if x, _ := m.get(v.ID); x.State != Running || h.fc(v.PID).isPaused() {
		t.Fatalf("%+v", x)
	}
}

// Without a snapshot the guest shuts down by itself, whether or not the client waits.
func TestColdStopOutlivesItsClient(t *testing.T) {
	m, h, v := runningVM(t, nil)
	m.cfg.HugePages = true
	ctx, hangUp := context.WithCancel(context.Background())
	hangUp()
	if x, err := m.Stop(ctx, v.ID, ""); err != nil || x.State != Stopped {
		t.Fatalf("%+v %v", x, err)
	}
	if !h.fc(v.PID).called("agent shutdown") {
		t.Fatal("the guest was killed without a shutdown")
	}
}

// boatd's shutdown waits for a stop in progress and then stops a VM that it left running.
func TestStopAllTakesAVMWhoseIdleStopWasCancelled(t *testing.T) {
	m, h, v := runningVM(t, nil)
	ctx, shutdown := context.WithCancel(context.Background())
	defer shutdown()
	inDump, goOn, idle, all := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	h.set(func() {
		h.onSnap = func(*fakeFC) {
			h.set(func() { h.onSnap = nil })
			shutdown()
			close(inDump)
			<-goOn
		}
	})
	go func() { defer close(idle); m.Stop(ctx, v.ID, "idle") }()
	<-inDump
	go func() { defer close(all); m.stopAll(context.Background(), shutdownReason) }()
	eventually(t, "stopAll to wait for the VM or skip it", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.lockRefs[v.ID] == 2 || isClosed(all)
	})
	close(goOn)
	<-idle
	<-all
	if x, _ := m.get(v.ID); x.State != Stopped || !x.HasSnapshot || !x.ResumeOnBoot {
		t.Fatalf("boatd's shutdown skipped the VM: %+v", x)
	}
}

// A Firecracker that does not resume leaves the VM in Stopping: it can be stopped again.
func TestAStopThatCannotResumeCanBeStoppedAgain(t *testing.T) {
	old := resumeRetries
	resumeRetries = nil
	t.Cleanup(func() { resumeRetries = old })
	for _, force := range []bool{true, false} {
		m, h, v := runningVM(t, nil)
		h.set(func() { h.failSnap, h.failResume = 1, 1 })
		if _, err := m.Stop(context.Background(), v.ID, ""); err == nil || !strings.Contains(err.Error(), "stop it again") {
			t.Fatalf("stop: %v", err)
		}
		if x, _ := m.get(v.ID); x.State != Stopping {
			t.Fatalf("%+v", x)
		}
		x, err := m.stop(context.Background(), v.ID, "", force)
		if err != nil || x.State != Stopped || x.HasSnapshot == force || h.Alive(v.PID, v.ID) {
			t.Fatalf("force=%t: %+v %v", force, x, err)
		}
		if x, err := m.Start(context.Background(), v.ID, nil); err != nil || !x.AgentReady {
			t.Fatalf("force=%t: start: %+v %v", force, x, err)
		}
		keepsData(t, m, v.ID)
		noLeaks(t, m, h)
	}
}

// A stop takes a VM off the network. When the VM stays after all, it gets back what it had
// before the first of the failed stops, and no more.
func TestTheStopThatResumesGivesTheNetworkBack(t *testing.T) {
	for _, mode := range []string{"standalone", "boat-api", "fenced before", "paused before"} {
		t.Run(mode, func(t *testing.T) {
			noResumeRetries(t)
			m, h := newTestManager(t, func(c *Config) { c.StandaloneSSH = mode == "standalone" })
			v := mustCreate(t, m, CreateReq{Team: "t"})
			if mode == "boat-api" || mode == "paused before" {
				if err := os.Rename(filepath.Join(m.root(v.ID), vsockUDS), filepath.Join(m.root(v.ID), "old")); err != nil {
					t.Fatal(err)
				}
				r := sshPolicyRequest{Version: 1, BootEpoch: v.SSHBootEpoch, HelperB64: b64("helper"), Config: sshPolicyConfig{Version: 1,
					URL: "https://api.example/v1/vms/" + v.ID + "/ssh/authorize", Token: "lookup", VMID: v.ID, TeamID: v.Team, BootEpoch: v.SSHBootEpoch, Users: []string{"dev"}}}
				sshPolicyPeer(t, m, v, func(q map[string]any) []map[string]any {
					if q["op"] != "exec" {
						return []map[string]any{{"ok": true}}
					}
					return sshAttest(r)
				})
				if _, err := m.installSSHPolicy(context.Background(), v.ID, r); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "paused before" { // a snapshot whose caller has yet to rotate the token
				if x, _ := m.get(v.ID); m.quarantineSSHPause(x) != nil {
					t.Fatal("no pause fence")
				}
			}
			before, _ := m.get(v.ID)
			if before.SSHPolicyReady == (mode == "fenced before") {
				t.Fatalf("%+v", before)
			}
			h.set(func() { h.failSnap, h.failResume = 3, 2 })
			for range 2 { // both leave it paused
				if _, err := m.Stop(context.Background(), v.ID, ""); err == nil || !strings.Contains(err.Error(), "left paused") {
					t.Fatal(err)
				}
				if x, _ := m.get(v.ID); x.State != Stopping || x.SSHPolicyReady || !m.isQuarantinedInNft(x) {
					t.Fatalf("open while it is paused: %+v", x)
				}
			}
			var ae *apiErr
			if _, err := m.Stop(context.Background(), v.ID, ""); !errors.As(err, &ae) || ae.code != http.StatusInsufficientStorage {
				t.Fatal(err)
			}
			x, _ := m.get(v.ID)
			if x.State != Running || x.SSHPolicyReady != before.SSHPolicyReady || x.sshPauseFenced != before.sshPauseFenced {
				t.Fatalf("%+v", x)
			}
			if m.isQuarantinedInNft(x) == before.SSHPolicyReady || m.isSSHPausedInNft(x) != before.sshPauseFenced {
				t.Fatalf("quarantined %t, ssh paused %t", m.isQuarantinedInNft(x), m.isSSHPausedInNft(x))
			}
		})
	}
}

// failInstall makes the rename of the saved state fail while on is true.
func failInstall(m *Manager, on *bool) {
	m.rename = func(from, to string) error {
		if *on && filepath.Base(from) == snapState {
			return os.ErrPermission
		}
		return os.Rename(from, to)
	}
}

func notInstalled(t *testing.T) (*Manager, *fakeHost, string, *bool) {
	t.Helper()
	m, h, v := runningVM(t, nil)
	on := true
	failInstall(m, &on)
	x, err := m.Stop(context.Background(), v.ID, "ttl") // one that ends the VM whatever happens
	if err == nil || !strings.Contains(err.Error(), "not put in place") {
		t.Fatalf("a stop that lost its memory reported %+v %v", x, err)
	}
	if x, _ = m.get(v.ID); x.State != Stopped || x.HasSnapshot || !strings.Contains(x.Error, "not put in place") {
		t.Fatalf("%+v", x)
	}
	if !exists(filepath.Join(m.root(v.ID), snapState)) || !exists(filepath.Join(m.root(v.ID), memFile)) {
		t.Fatal("the saved memory is gone")
	}
	return m, h, v.ID, &on
}

func TestStopThatCannotInstallItsMemoryKeepsIt(t *testing.T) {
	m, h, id, on := notInstalled(t)
	if _, err := m.Start(context.Background(), id, nil); err == nil || !strings.Contains(err.Error(), "not put in place") {
		t.Fatalf("start: %v", err)
	}
	if loads, boots := h.loads(id); loads != 0 || boots != 1 { // the create's
		t.Fatalf("%d loads, %d boots: a start went on without the saved memory", loads, boots)
	}
	*on = false
	v, err := m.Start(context.Background(), id, nil)
	if err != nil || !v.AgentReady || v.Error != "" {
		t.Fatalf("start: %+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 1 || boots != 1 {
		t.Fatalf("%d loads, %d boots: the memory was not used", loads, boots)
	}
	keepsData(t, m, id)
	if _, err := m.stop(context.Background(), id, "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(context.Background(), id, nil); err != nil {
		t.Fatal(err)
	}
	if loads, boots := h.loads(id); loads != 1 || boots != 2 {
		t.Fatalf("%d loads, %d boots: the same memory ran twice", loads, boots)
	}
	noLeaks(t, m, h)
}

func TestFreshBootDiscardsMemoryThatWasNotInstalled(t *testing.T) {
	m, h, id, _ := notInstalled(t)
	v, err := m.startVM(context.Background(), id, nil, nil, true)
	if err != nil || !v.AgentReady {
		t.Fatalf("%+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 0 || boots != 2 || exists(filepath.Join(m.root(id), snapState)) {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
}

// After a boatd restart the memory is still used, after a host crash it is not, and says so.
func TestMemoryThatWasNotInstalledAcrossRestarts(t *testing.T) {
	for _, rebooted := range []bool{false, true} {
		m, h, id, _ := notInstalled(t)
		m.closeWatches()
		if rebooted {
			os.WriteFile(filepath.Join(m.cfg.StateDir, hostBoot), []byte("another boot"), 0o600)
		}
		m2, err := newManager(m.cfg, h.run, h)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(m2.closeWatches)
		if x, _ := m2.get(id); rebooted && !strings.Contains(x.Error, "not used") {
			t.Fatalf("after a host crash: %+v", x)
		}
		if v, err := m2.Start(context.Background(), id, nil); err != nil || !v.AgentReady {
			t.Fatalf("%+v %v", v, err)
		}
		if loads, _ := h.loads(id); (loads == 1) == rebooted {
			t.Fatalf("rebooted=%t: %d loads", rebooted, loads)
		}
	}
}

// Force-stop and delete get through to a VM whose Firecracker never answers unpause.
func TestStopAndDeleteInterruptUnpause(t *testing.T) {
	oldRetries, oldWait := resumeRetries, unpauseWait
	resumeRetries, unpauseWait = nil, time.Hour // the first try fails, the next never comes
	t.Cleanup(func() { resumeRetries, unpauseWait = oldRetries, oldWait })
	for name, op := range map[string]func(*Manager, string) error{
		"force-stop": func(m *Manager, id string) error { _, err := m.stop(context.Background(), id, "", true); return err },
		"delete":     func(m *Manager, id string) error { _, err := m.Delete(context.Background(), id); return err },
	} {
		t.Run(name, func(t *testing.T) {
			m, h, v := runningVM(t, nil)
			m.closeWatches()
			h.set(func() { h.failResume = 1 << 30 })
			m2, err := newManager(m.cfg, h.run, h)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(m2.closeWatches)
			eventually(t, "the first try", func() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.failResume < 1<<30 })
			done := make(chan error, 1)
			go func() { done <- op(m2, v.ID) }()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(20 * time.Second):
				t.Fatal("it hangs behind unpause")
			}
			if h.Alive(v.PID, v.ID) {
				t.Fatal("the VMM lives on")
			}
		})
	}
}

// A fork, or a VM from a snapshot, holds its source's SSH host keys until set_identity worked.
func TestACopyWithoutItsIdentityDoesNotRun(t *testing.T) {
	m, h, v := runningVM(t, nil)
	h.set(func() { h.failIdent = true })
	c, err := m.Fork(context.Background(), v.ID, "", "", nil)
	if err == nil {
		t.Fatalf("a fork with its parent's identity runs: %+v", c)
	}
	for _, x := range m.list("") {
		if x.ID == v.ID {
			continue
		}
		if x.State != Error || !x.NeedIdentity || !strings.Contains(x.Error, "ssh-keygen") {
			t.Fatalf("%+v", x)
		}
		c = x
	}
	noLeaks(t, m, h)
	if _, err := m.Start(context.Background(), c.ID, nil); err == nil { // a cold boot of the same disk
		t.Fatal("a later start ran it without its identity")
	}
	h.set(func() { h.failIdent = false })
	if x, err := m.Start(context.Background(), c.ID, nil); err != nil || !x.AgentReady || x.NeedIdentity || x.Error != "" {
		t.Fatalf("%+v %v", x, err)
	}
	keepsData(t, m, c.ID)
}
