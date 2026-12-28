package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
)

// A stop that says the memory was saved keeps that promise whatever could be written to
// vm.json, and whenever boatd ends. What it cannot keep it does not promise.

// fullDisk makes every vm.json write fail while on is true.
func fullDisk(m *Manager, on *atomic.Bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	real := m.saveState
	m.saveState = func(dir string, v VM) error {
		if on.Load() {
			return &os.PathError{Op: "write", Path: "vm.json", Err: syscall.ENOSPC}
		}
		return real(dir, v)
	}
}

// fillsAtInstall: the disk is full from the moment the saved state is to be renamed.
func fillsAtInstall(m *Manager) {
	var full atomic.Bool
	fullDisk(m, &full)
	m.rename = func(from, to string) error {
		if filepath.Base(from) == snapState {
			full.Store(true)
		}
		if full.Load() {
			return syscall.ENOSPC
		}
		return os.Rename(from, to)
	}
}

func TestStopWhoseMemoryCannotBePutInPlaceKeepsTheGuest(t *testing.T) {
	m, h, v := runningVM(t, nil)
	ctx := context.Background()
	fillsAtInstall(m)
	var ae *apiErr
	x, err := m.Stop(ctx, v.ID, "")
	if !errors.As(err, &ae) || ae.code != http.StatusInsufficientStorage || !strings.Contains(err.Error(), "not put in place") {
		t.Fatalf("%+v %v", x, err)
	}
	if x, _ = m.get(v.ID); x.State != Running || x.PID != v.PID || !h.Alive(v.PID, v.ID) || h.fc(v.PID).isPaused() || x.SnapPending {
		t.Fatalf("the guest does not go on: %+v", x)
	}
	if exists(filepath.Join(m.root(v.ID), snapState)) || exists(filepath.Join(m.root(v.ID), vmstate)) {
		t.Fatal("the guest runs on, and its old state is still there")
	}
	// It moved on: a boatd that finds it dead must not go back to that dump.
	m.closeWatches()
	killAll(h)
	m2 := nextBoatd(t, m, h)
	keepsData(t, m2, v.ID)
	if loads, boots := h.loads(v.ID); loads != 0 || boots != 2 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
}

// Even if the file of such a dump could not be removed.
func TestStateOfARefusedStopIsNeverLoaded(t *testing.T) {
	for _, vmmLives := range []bool{true, false} {
		m, h, v := runningVM(t, nil)
		fillsAtInstall(m)
		if _, err := m.Stop(context.Background(), v.ID, ""); err == nil {
			t.Fatal("the stop went through")
		}
		if err := os.WriteFile(filepath.Join(m.root(v.ID), snapState), []byte("stale"), 0o600); err != nil {
			t.Fatal(err)
		}
		m.closeWatches()
		if !vmmLives {
			killAll(h)
		}
		m2 := nextBoatd(t, m, h)
		keepsData(t, m2, v.ID)
		if loads, _ := h.loads(v.ID); loads != 0 || exists(filepath.Join(m2.root(v.ID), snapState)) {
			t.Fatalf("vmm lives %t: %d loads", vmmLives, loads)
		}
	}
}

// A TTL and boatd's shutdown end the VM in any case. They keep the memory for as long as
// this boatd lives, and say that it may go with it.
func TestForcedEndOnAFullDiskSaysWhatItCannotKeep(t *testing.T) {
	for _, reason := range []string{"ttl", shutdownReason} {
		m, h, v := runningVM(t, nil)
		fillsAtInstall(m)
		x, err := m.Stop(context.Background(), v.ID, reason)
		if err == nil || x.State != Stopped || !x.SnapPending || !strings.Contains(x.Error, "is lost if boatd restarts") {
			t.Fatalf("%s: %+v %v", reason, x, err)
		}
		m.closeWatches()
		m2 := nextBoatd(t, m, h)
		if x, _ := m2.get(v.ID); x.State != Stopped || x.HasSnapshot || x.SnapPending || !strings.Contains(x.Error, "boots from the disk") {
			t.Fatalf("%s: lost without a word: %+v", reason, x)
		}
		keepsData(t, m2, v.ID)
	}
}

// The rename takes no space, so it can work where vm.json cannot be written at all: the
// record on disk still says running.
func TestSavedMemorySurvivesAStopThatWasNeverRecorded(t *testing.T) {
	for _, reason := range []string{"", "ttl", shutdownReason} {
		m, h, v := runningVM(t, nil)
		var full atomic.Bool
		full.Store(true)
		fullDisk(m, &full)
		if x, err := m.Stop(context.Background(), v.ID, reason); err != nil || !x.HasSnapshot {
			t.Fatalf("%s: %+v %v", reason, x, err)
		}
		m.waitSnapSyncs(context.Background())
		m.closeWatches()
		if got := onDisk(t, m, v.ID); got.State != Running {
			t.Fatalf("test proves nothing: %s was recorded", got.State)
		}
		m2 := nextBoatd(t, m, h)
		if x, _ := m2.get(v.ID); x.State != Stopped || !x.HasSnapshot || x.ResumeOnBoot || x.Error != "" {
			t.Fatalf("%s: %+v", reason, x)
		}
		keepsData(t, m2, v.ID)
		if loads, boots := h.loads(v.ID); loads != 1 || boots != 1 {
			t.Fatalf("%s: %d loads, %d boots", reason, loads, boots)
		}
		noLeaks(t, m2, h)
	}
}

// killedInStop ends boatd at a stage of a stop.
func killedInStop(t *testing.T, m *Manager, id, at string) {
	t.Helper()
	there, finished := make(chan struct{}), make(chan error, 1)
	go func() {
		finished <- atStages(func(ctx context.Context) error { _, err := m.Stop(ctx, id, ""); return err }, func(_ int, name string) {
			if name == at {
				close(there)
				select {}
			}
		})
	}()
	select {
	case <-there:
	case err := <-finished:
		t.Fatalf("the stop has no stage %s: %v", at, err)
	}
	m.closeWatches()
}

// From the moment the dump is in place it is the VM's memory: whether its VMM still lives,
// whatever the record says. After a host crash it is not, since nobody had synced it.
func TestBoatdKilledInAStopKeepsACompleteDump(t *testing.T) {
	for _, c := range []struct {
		at                       string
		unrecorded, died, reboot bool
	}{
		{at: "stop.save"}, {at: "stop.save", died: true}, {at: "stop.save", unrecorded: true}, {at: "stop.save", unrecorded: true, died: true},
		{at: "stop.kill"}, {at: "stop.kill", unrecorded: true}, {at: "stop.install"},
		{at: "stop.save", died: true, reboot: true}, {at: "stop.kill", reboot: true}, {at: "stop.kill", unrecorded: true, reboot: true},
	} {
		m, h, id := stoppedVM(t, nil)
		eventually(t, "the first stop to be durable", func() bool { return onDisk(t, m, id).SnapSynced })
		keepsData(t, m, id) // and a second run, whose record still has snap_synced
		var full atomic.Bool
		full.Store(c.unrecorded)
		fullDisk(m, &full)
		killedInStop(t, m, id, c.at)
		if c.died {
			killAll(h)
		}
		if c.reboot {
			anotherBoot(t, m)
		}
		m2 := nextBoatd(t, m, h)
		if v, _ := m2.get(id); v.State != Stopped || v.HasSnapshot == c.reboot || (v.Error != "") != c.reboot {
			t.Fatalf("%+v: %+v", c, v)
		}
		keepsData(t, m2, id)
		if loads, boots := h.loads(id); loads != map[bool]int{false: 2, true: 1}[c.reboot] || boots != map[bool]int{false: 1, true: 2}[c.reboot] {
			t.Fatalf("%+v: %d loads, %d boots", c, loads, boots)
		}
		noLeaks(t, m2, h)
	}
}

// boatd restarts before the background fsync is done. The page cache still has the files.
func TestUnsyncedMemorySurvivesABoatdRestartOnly(t *testing.T) {
	for _, rebooted := range []bool{false, true} {
		m, h, v := runningVM(t, nil)
		m.fsyncSnapFile = func(string) (os.FileInfo, error) { return nil, errors.New("not yet") }
		if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
			t.Fatal(err)
		}
		m.waitSnapSyncs(context.Background())
		m.closeWatches()
		if got := onDisk(t, m, v.ID); !got.HasSnapshot || got.SnapSynced {
			t.Fatalf("test proves nothing: %+v", got)
		}
		if rebooted {
			anotherBoot(t, m)
		}
		m2 := nextBoatd(t, m, h)
		if !rebooted {
			eventually(t, "the memory to be durable", func() bool { return onDisk(t, m2, v.ID).SnapSynced })
		}
		keepsData(t, m2, v.ID)
		if loads, _ := h.loads(v.ID); (loads == 1) == rebooted {
			t.Fatalf("rebooted=%t: %d loads", rebooted, loads)
		}
	}
}

// snap_synced is about the last stop's files, not about those that an interrupted one left.
func TestDeadStateIsNotSynced(t *testing.T) {
	m, _, id := stoppedVM(t, nil)
	v, _ := m.get(id)
	v.State, v.SnapSynced, v.SnapPending = Stopping, true, true
	v.HasSnapshot = false // since the start
	if nv, err := m.deadState(v, false); err != nil || !nv.HasSnapshot || nv.SnapSynced || nv.SnapPending {
		t.Fatalf("%+v %v", nv, err)
	}
}

// noMark: the load mark cannot be written, and there is none.
func noMark(t *testing.T, m *Manager, id string) (restore func()) {
	t.Helper()
	mark := filepath.Join(m.vmDir(id), loadMark)
	os.Remove(mark)
	if err := os.Symlink(filepath.Join(t.TempDir(), "no", "dir"), mark); err != nil {
		t.Fatal(err)
	}
	return func() { os.Remove(mark) }
}

// A VMM is only told to load a state that is marked, or that no later start can find.
func TestStateThatCanBeNeitherMarkedNorMovedIsNotLoaded(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	restore := noMark(t, m, id)
	m.rename = func(from, to string) error { return syscall.ENOSPC }
	if v, err := m.Start(context.Background(), id, nil); err == nil || !strings.Contains(err.Error(), "neither marked as loaded nor moved") || !strings.Contains(err.Error(), "memory is intact") {
		t.Fatalf("%+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 0 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	restore()
	m.rename = nil
	keepsData(t, m, id)
	if loads, boots := h.loads(id); loads != 1 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	noLeaks(t, m, h)
}

// A mark that a full disk cut short is about the last run's state, not about the next stop's.
func TestTornLoadMarkDoesNotCostTheNextMemory(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	keepsData(t, m, id)
	if err := os.WriteFile(filepath.Join(m.vmDir(id), loadMark), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Stop(context.Background(), id, ""); err != nil {
		t.Fatal(err)
	}
	keepsData(t, m, id)
	if loads, boots := h.loads(id); loads != 2 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
}

// A VMM that lives says that the host did not go down, whatever host-boot says. Its guest is
// adopted and runs on, so the state beside it must be gone before.
func TestAdoptedGuestLeavesNoUnmarkedState(t *testing.T) {
	m, h, v := runningVM(t, nil)
	var full atomic.Bool
	full.Store(true)
	fullDisk(m, &full)
	killedInStop(t, m, v.ID, "stop.save")
	anotherBoot(t, m)
	h.set(func() { h.hangOps = map[string]bool{"health": true} }) // the next boatd is still on its trial when it dies
	m2 := nextBoatd(t, m, h)
	if x, _ := m2.get(v.ID); x.State != Running || exists(filepath.Join(m2.root(v.ID), vmstate)) {
		t.Fatalf("%+v", x)
	}
	m2.closeWatches()
	killAll(h)
	h.set(func() { h.hangOps = nil })
	m3 := nextBoatd(t, m2, h)
	keepsData(t, m3, v.ID)
	if loads, boots := h.loads(v.ID); loads != 0 || boots != 2 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
}

// A whole mark outlives the next stop: after a host crash it is what tells an old state apart.
func TestWholeLoadMarkOutlivesTheNextStop(t *testing.T) {
	m, _, id := stoppedVM(t, nil)
	keepsData(t, m, id)
	mark := filepath.Join(m.vmDir(id), loadMark)
	before, err := os.ReadFile(mark)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Stop(context.Background(), id, ""); err != nil {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(mark); err != nil || string(after) != string(before) {
		t.Fatalf("%q, was %q: %v", after, before, err)
	}
}
